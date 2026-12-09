// Command tenetmap-logic generates the logic of scenarios (the view Logic of the scenario map) from @logic annotations
// in the code of any language, and checks that the annotations and the stored logic still match the code.
//
//	tenetmap-logic gen   --root [NAME=]DIR … [--include P,…] [--no-tests] [--model UNITS.json] [--out FILE]
//	tenetmap-logic check --root [NAME=]DIR … [--include P,…] [--no-tests] [--model UNITS.json] [--strict] [--json]
//	tenetmap-logic check [--root DIR] [--strict] [--json] FILE …
//	tenetmap-logic check [--root DIR] [--strict] [--json] --staged
//
// gen prints {scenarios: {ID: {lanes, nodes}}, symbols: {Class.method: {file, line}}, defs: …}; the lines are counted
// from the code on each run, defs (with --model) for every code item of the model and its methods, annotated or not.
// check reports the problems of the annotations as file:line:col: level: message (hint), the branches no annotation
// stands for and, with a model, every difference between the logic the model stores and the logic generated now; it
// exits with 1 on an error (with --strict on a warning too). Given files, or --staged (the files of the next commit,
// as git's index holds them), it checks only those, each alone: the grammar, the nesting and the branches, fast
// enough for a pre-commit hook. --json prints the report for agents. The language: docs/logic-annotation-spec.md.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/logicgen"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (args[0] != "gen" && args[0] != "check") {
		fmt.Fprintln(stderr, "usage: tenetmap-logic gen|check --root DIR [--model UNITS.json] [--out FILE] [--strict] [--json] [--staged] [FILE …]")
		return 2
	}
	fs := flag.NewFlagSet("tenetmap-logic "+args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	var roots []string
	fs.Func("root", "the root of the code, the files named relative to it (default .); repeat it, as NAME=DIR, to read "+
		"several repositories together, their files named NAME/…", func(v string) error { roots = append(roots, v); return nil })
	modelPath := fs.String("model", "", "a units model: names the lanes' elements and, for check, stores the logic to compare")
	out := fs.String("out", "", "gen: the output file (default: standard output)")
	strict := fs.Bool("strict", false, "check: fail on warnings too")
	asJSON := fs.Bool("json", false, "check: print the report as JSON {files, errors, warnings, problems: [{file, line, col, level, message, hint}]}")
	staged := fs.Bool("staged", false, "check: only the files staged for the next commit (git diff --cached), as staged")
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
	dirOf := func(root string) string {
		if _, dir, named := strings.Cut(root, "="); named {
			return dir
		}
		return root
	}
	listed := fs.Args()
	if args[0] == "check" && (*staged || len(listed) > 0) {
		if len(roots) > 1 {
			fmt.Fprintln(stderr, "check of files: give one --root")
			return 2
		}
		files, err := changed(dirOf(roots[0]), listed, *staged)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		return print(logicgen.Validate(files), *strict, *asJSON, stdout)
	}
	if len(listed) > 0 {
		fmt.Fprintln(stderr, "gen reads the whole root; files are given to check only")
		return 2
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
			if !logicgen.IsTest(f.Path) {
				kept = append(kept, f)
			}
		}
		files = kept
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var model *logicgen.Model
	var read func(string) ([]byte, error)
	if *modelPath != "" {
		b, err := os.ReadFile(*modelPath)
		if err == nil {
			model, err = logicgen.ParseModel(b)
		}
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", *modelPath, err)
			return 2
		}
		// the lines of every code item of the model and its methods, annotated or not, from the code of the first root
		dir := dirOf(roots[0])
		read = func(file string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, filepath.FromSlash(file))) }
	}
	rep := logicgen.Check(files, model, read)
	if args[0] == "gen" {
		for _, p := range rep.Result.Problems { // those of generating; check reports the rest
			if p.Error {
				fmt.Fprintln(stderr, p)
			}
		}
		res := rep.Result
		res.Problems = nil
		b, _ := json.MarshalIndent(res, "", " ")
		b = append(b, '\n')
		if *out == "" {
			stdout.Write(b)
		} else if err := os.WriteFile(*out, b, 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		return 0
	}
	return print(rep, *strict, *asJSON, stdout)
}

func print(rep logicgen.Report, strict, asJSON bool, w io.Writer) int {
	if asJSON {
		b, _ := json.MarshalIndent(rep, "", " ")
		fmt.Fprintln(w, string(b))
	} else {
		for _, p := range rep.Problems {
			fmt.Fprintln(w, p)
		}
		fmt.Fprintf(w, "%d files, %d scenarios, %d errors, %d warnings\n", rep.Files, rep.Scenarios, rep.Errors, rep.Warnings)
	}
	if rep.Failed(strict) {
		return 1
	}
	return 0
}

// changed reads the files to check alone: those listed (relative to the root or absolute), or with staged the files
// git's index holds for the next commit, as staged. Files without @logic are left out.
func changed(root string, listed []string, staged bool) ([]logicgen.File, error) {
	if !staged {
		var paths []string
		for _, p := range listed {
			if filepath.IsAbs(p) {
				abs, _ := filepath.Abs(root)
				rel, err := filepath.Rel(abs, p)
				if err != nil {
					return nil, err
				}
				p = rel
			}
			paths = append(paths, filepath.ToSlash(filepath.Clean(p)))
		}
		return logicgen.ReadFiles(root, paths)
	}
	git := func(args ...string) ([]byte, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Stderr = os.Stderr
		return cmd.Output()
	}
	top, err := git("rev-parse", "--show-prefix")
	if err != nil {
		return nil, fmt.Errorf("--staged: %s is not in a git repository", root)
	}
	prefix := strings.TrimSpace(string(top))
	names, err := git("diff", "--cached", "--name-only", "--diff-filter=ACMR", "-z", "--relative")
	if err != nil {
		return nil, err
	}
	var files []logicgen.File
	for _, name := range strings.Split(string(names), "\x00") {
		if name == "" {
			continue
		}
		b, err := git("show", ":"+prefix+name)
		if err != nil {
			return nil, err
		}
		if len(b) > logicgen.MaxFileBytes || !bytes.Contains(b, []byte("@logic")) || bytes.IndexByte(b[:min(len(b), 4096)], 0) >= 0 {
			continue
		}
		files = append(files, logicgen.File{Path: name, Text: string(b)})
	}
	return files, nil
}
