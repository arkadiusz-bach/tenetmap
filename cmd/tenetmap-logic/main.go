// Command tenetmap-logic generates the logic of scenarios (the view Logic of the scenario map) from @logic annotations
// in the code of any language, and checks that the annotations and the stored logic still match the code.
//
//	tenetmap-logic gen   --root [NAME=]DIR … [--include P,…] [--no-tests] [--model UNITS.json] [--out FILE]
//	tenetmap-logic check --root [NAME=]DIR … [--include P,…] [--no-tests] [--model UNITS.json] [--strict]
//
// gen prints {scenarios: {ID: {lanes, nodes}}, symbols: {Class.method: {file, line}}, defs: …}; the lines are counted
// from the code on each run, defs (with --model) for every code item of the model and its methods, annotated or not. check reports the problems of the annotations, the branches no annotation stands for and, with a
// model, every difference between the logic the model stores and the logic generated now; it exits with 1 on an error
// (with --strict on a warning too). The format: docs/logic-from-annotations.md.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/logicgen"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 || (args[0] != "gen" && args[0] != "check") {
		fmt.Fprintln(os.Stderr, "usage: tenetmap-logic gen|check --root DIR [--model UNITS.json] [--out FILE] [--strict]")
		return 2
	}
	fs := flag.NewFlagSet("tenetmap-logic "+args[0], flag.ContinueOnError)
	var roots []string
	fs.Func("root", "the root of the code, the files named relative to it (default .); repeat it, as NAME=DIR, to read "+
		"several repositories together, their files named NAME/…", func(v string) error { roots = append(roots, v); return nil })
	modelPath := fs.String("model", "", "a units model: names the lanes' elements and, for check, stores the logic to compare")
	out := fs.String("out", "", "gen: the output file (default: standard output)")
	strict := fs.Bool("strict", false, "check: fail on warnings too")
	include := fs.String("include", "", "comma-separated files or folders under the root to read (default: all)")
	noTests := fs.Bool("no-tests", false, "skip test files (*_test.*, *.test.*, test_*)")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	var only []string
	for _, p := range strings.Split(*include, ",") {
		if p = strings.TrimSpace(p); p != "" {
			only = append(only, p)
		}
	}
	if len(roots) == 0 {
		roots = []string{"."}
	}
	var files []logicgen.File
	var err error
	for _, r := range roots {
		name, dir, named := strings.Cut(r, "=")
		if !named {
			dir, name = r, ""
		}
		got, e := logicgen.ReadTree(dir, only...)
		if e != nil {
			err = e
		}
		for _, f := range got {
			if name != "" {
				f.Path = name + "/" + f.Path
			}
			files = append(files, f)
		}
	}
	if *noTests {
		kept := files[:0]
		for _, f := range files {
			base := path.Base(f.Path)
			if !strings.Contains(base, "_test.") && !strings.Contains(base, ".test.") && !strings.HasPrefix(base, "test_") {
				kept = append(kept, f)
			}
		}
		files = kept
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	var elements logicgen.Elements
	var stored map[string]json.RawMessage
	if *modelPath != "" {
		if elements, stored, err = logicgen.ReadModel(*modelPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	res := logicgen.Generate(files, elements)
	if *modelPath != "" {
		// the lines of every code item of the model and its methods, annotated or not, from the code of the first root
		items, err := logicgen.ReadCode(*modelPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		_, dir, named := strings.Cut(roots[0], "=")
		if !named {
			dir = roots[0]
		}
		var probs []logicgen.Problem
		res.Defs, probs = logicgen.Defs(dir, items)
		res.Problems = append(res.Problems, probs...)
	}
	if args[0] == "gen" {
		for _, p := range res.Problems {
			if p.Error {
				fmt.Fprintln(os.Stderr, p)
			}
		}
		b, _ := json.MarshalIndent(res, "", " ")
		b = append(b, '\n')
		if *out == "" {
			os.Stdout.Write(b)
		} else if err := os.WriteFile(*out, b, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		return 0
	}
	probs := append(res.Problems, logicgen.Unannotated(files)...)
	if stored != nil {
		probs = append(probs, logicgen.Drift(res, stored)...)
		if steps, err := logicgen.StepsOf(*modelPath); err == nil {
			probs = append(probs, logicgen.MissingSteps(res, steps)...)
		}
	}
	errs, warns := 0, 0
	for _, p := range probs {
		fmt.Println(p)
		if p.Error {
			errs++
		} else {
			warns++
		}
	}
	fmt.Printf("%d files, %d scenarios, %d errors, %d warnings\n", len(files), len(res.Scenarios), errs, warns)
	if errs > 0 || (*strict && warns > 0) {
		return 1
	}
	return 0
}
