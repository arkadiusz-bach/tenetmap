package logicgen

import (
	"encoding/json"
	"path"
	"sort"
	"strings"
)

// This file is the one entry of the package for every caller: tenetmap-logic on the agent's machine and in a
// pre-commit hook, and the server, which will run the same checks on code it reads from a repository
// (logic_generate, TEN-71). None of it reads the disk: the caller gives the files and the model.

// Model is a units model as the generator reads it: the elements of its code level (which name the lanes), the
// logic each scenario stores, the number of steps of each scenario and its code items with their methods.
type Model struct {
	Elements Elements
	Stored   map[string]json.RawMessage
	Steps    map[string]int
	Code     []CodeItem
}

// ParseModel reads a units model (the answer of get_units, or a units.json).
func ParseModel(b []byte) (*Model, error) {
	els, stored, err := modelOf(b)
	if err != nil {
		return nil, err
	}
	steps, err := stepsOf(b)
	if err != nil {
		return nil, err
	}
	code, err := codeItems(b)
	if err != nil {
		return nil, err
	}
	return &Model{Elements: els, Stored: stored, Steps: steps, Code: code}, nil
}

// Report is the result of a check: the logic generated, every problem found, and how many are errors.
type Report struct {
	Result    Result    `json:"-"`
	Files     int       `json:"files"`
	Scenarios int       `json:"scenarios"`
	Errors    int       `json:"errors"`
	Warnings  int       `json:"warnings"`
	Problems  []Problem `json:"problems"`
}

// Failed tells whether the check fails: on an error, and with strict on a warning too.
func (r Report) Failed(strict bool) bool { return r.Errors > 0 || strict && r.Warnings > 0 }

func report(files int, res Result, probs []Problem) Report {
	// in the order of the files and their lines; the problems of the model, which have no file, last
	sort.SliceStable(probs, func(i, j int) bool {
		a, b := probs[i], probs[j]
		if (a.File == "") != (b.File == "") {
			return b.File == ""
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Col < b.Col
	})
	r := Report{Result: res, Files: files, Scenarios: len(res.Scenarios), Problems: probs}
	if r.Problems == nil {
		r.Problems = []Problem{}
	}
	for _, p := range probs {
		if p.Error {
			r.Errors++
		} else {
			r.Warnings++
		}
	}
	return r
}

// Validate checks each file alone, without the rest of the code: the grammar of every annotation, its nesting
// (orphaned annotations, an else without its if, a catch without a call, empty blocks) and the branches of an
// annotated function that no annotation stands for. It is fast enough to run on the files of a commit.
func Validate(files []File) Report {
	var probs []Problem
	scans := scanAll(files)
	for _, s := range scans {
		probs = append(probs, s.probs...)
	}
	probs = append(probs, unannotated(scans)...)
	return report(len(files), Result{}, probs)
}

// Check generates the logic from all the code of a project and reports everything Validate does, and what needs
// the whole code: calls of functions no annotation declares, functions no scenario reaches, contracts no entry
// takes. With a model it also compares the logic the model stores with the generated one, warns of steps without
// a node, and counts the lines of the model's code items (Result.Defs) from read, which gives a file by its path.
func Check(files []File, m *Model, read func(file string) ([]byte, error)) Report {
	var els Elements
	if m != nil {
		els = m.Elements
	}
	scans := scanAll(files)
	res := generate(scans, els)
	probs := append(append([]Problem{}, res.Problems...), unannotated(scans)...)
	if m != nil {
		if read != nil {
			var p []Problem
			res.Defs, p = DefsFrom(read, m.Code)
			probs = append(probs, p...)
		}
		if m.Stored != nil { // nil: the logic is being generated to replace it (logic_generate), not compared
			probs = append(probs, Drift(res, m.Stored)...)
		}
		probs = append(probs, MissingSteps(res, m.Steps)...)
	}
	return report(len(files), res, probs)
}

// IsTest tells a test file by its name (*_test.*, *.test.*, test_*), which the logic of scenarios leaves out.
func IsTest(file string) bool {
	base := path.Base(file)
	return strings.Contains(base, "_test.") || strings.Contains(base, ".test.") || strings.HasPrefix(base, "test_")
}

// MarshalJSON writes a problem for agents: file, line, col, level, message, hint.
func (p Problem) MarshalJSON() ([]byte, error) {
	type out struct {
		File  string `json:"file,omitempty"`
		Line  int    `json:"line,omitempty"`
		Col   int    `json:"col,omitempty"`
		Level string `json:"level"`
		Msg   string `json:"message"`
		Hint  string `json:"hint,omitempty"`
	}
	return json.Marshal(out{p.File, p.Line, p.Col, p.Level(), p.Msg, p.Hint})
}
