package logicgen

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

// ReadTree reads the text files under root that hold @logic, skipping .git, node_modules and the like. With include
// (paths relative to root, a file or a folder each) it reads only those.
func ReadTree(root string, include ...string) ([]File, error) {
	var files []File
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor", "dist", "build", "__pycache__", ".venv":
				if path != root {
					return filepath.SkipDir
				}
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 2<<20 {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(b), "@logic") || strings.ContainsRune(string(b[:min(len(b), 4096)]), 0) {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if len(include) > 0 {
			in := false
			for _, p := range include {
				p = strings.TrimSuffix(filepath.ToSlash(p), "/")
				if rel == p || strings.HasPrefix(rel, p+"/") {
					in = true
				}
			}
			if !in {
				return nil
			}
		}
		files = append(files, File{Path: rel, Text: string(b)})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, err
}

// model is the part of a units model (get_units) the generator reads: the code level and the stored logic.
type model struct {
	Services []struct {
		ID    string `json:"id"`
		Parts []struct {
			ID   string `json:"id"`
			File string `json:"file"`
			Code []struct {
				ID   string `json:"id"`
				File string `json:"file"`
			} `json:"code"`
		} `json:"parts"`
	} `json:"services"`
	Scenarios []struct {
		ID    string            `json:"id"`
		Logic json.RawMessage   `json:"logic"`
		Steps []json.RawMessage `json:"steps"`
	} `json:"scenarios"`
}

// ReadModel reads a units model: the elements of its code level and the logic each scenario stores.
func ReadModel(path string) (Elements, map[string]json.RawMessage, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var m model
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	els := Elements{}
	for _, s := range m.Services {
		for _, p := range s.Parts {
			for _, c := range p.Code {
				file := c.File
				if file == "" {
					file = p.File
				}
				els[c.ID] = Element{Ref: s.ID + "/" + p.ID + "#" + c.ID, File: file}
			}
		}
	}
	stored := map[string]json.RawMessage{}
	for _, s := range m.Scenarios {
		if len(s.Logic) > 0 && string(s.Logic) != "null" {
			stored[s.ID] = s.Logic
		}
	}
	return els, stored, nil
}

// StepsOf reads how many steps each scenario of a units model has.
func StepsOf(path string) (map[string]int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m model
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := map[string]int{}
	for _, s := range m.Scenarios {
		out[s.ID] = len(s.Steps)
	}
	return out, nil
}

// MissingSteps warns of the steps of a scenario that no node of its generated logic names (s): the logic shows the
// whole scenario, so a step without code of its own (the client's click, the page before the request, the e-mail
// at the end) still needs a node: @logic from <element> for who starts, an act or a call in the code that does it.
func MissingSteps(res Result, steps map[string]int) []Problem {
	var out []Problem
	ids := make([]string, 0, len(res.Scenarios))
	for id := range res.Scenarios {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		n, ok := steps[id]
		if !ok || n == 0 {
			continue
		}
		seen := map[int]bool{}
		var walk func([]Node)
		walk = func(nodes []Node) {
			for _, nd := range nodes {
				for _, s := range nd.S {
					seen[s] = true
				}
				walk(nd.Do)
				for _, b := range nd.Br {
					walk(b.Do)
				}
			}
		}
		walk(res.Scenarios[id].Nodes)
		var missing []string
		for s := 1; s <= n; s++ {
			if !seen[s] {
				missing = append(missing, fmt.Sprint(s))
			}
		}
		if len(missing) > 0 {
			out = append(out, Problem{"", 0, false, fmt.Sprintf("scenario %s: steps %s are in no node of the logic; "+
				"a step without code of its own needs a node too (@logic from for who starts it, an act or a call "+
				"where the code does it)", id, strings.Join(missing, ", "))})
		}
	}
	return out
}

// Drift compares the logic generated now with the logic a model stores and tells each difference, so that check
// fails when the code moved and nobody generated the logic again.
func Drift(res Result, stored map[string]json.RawMessage) []Problem {
	var out []Problem
	ids := make([]string, 0, len(res.Scenarios))
	for id := range res.Scenarios {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		raw, ok := stored[id]
		if !ok {
			out = append(out, Problem{"", 0, true, "scenario " + id + ": the model stores no logic; generate it"})
			continue
		}
		var have, want any
		_ = json.Unmarshal(raw, &have)
		b, _ := json.Marshal(res.Scenarios[id])
		_ = json.Unmarshal(b, &want)
		var diffs []string
		diff("", have, want, &diffs)
		for i, d := range diffs {
			if i == 12 {
				out = append(out, Problem{"", 0, true, fmt.Sprintf("scenario %s: … and %d more differences", id, len(diffs)-i)})
				break
			}
			out = append(out, Problem{"", 0, true, "scenario " + id + ": stored logic is out of date: " + d})
		}
	}
	return out
}

func diff(path string, have, want any, out *[]string) {
	switch w := want.(type) {
	case map[string]any:
		h, ok := have.(map[string]any)
		if !ok {
			*out = append(*out, fmt.Sprintf("%s: %s → %s", path, short(have), short(want)))
			return
		}
		keys := map[string]bool{}
		for k := range w {
			keys[k] = true
		}
		for k := range h {
			keys[k] = true
		}
		names := make([]string, 0, len(keys))
		for k := range keys {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			diff(path+"."+k, h[k], w[k], out)
		}
	case []any:
		h, _ := have.([]any)
		for i := 0; i < max(len(h), len(w)); i++ {
			var hv, wv any
			if i < len(h) {
				hv = h[i]
			}
			if i < len(w) {
				wv = w[i]
			}
			diff(fmt.Sprintf("%s[%d]", path, i), hv, wv, out)
		}
	default:
		if !reflect.DeepEqual(have, want) {
			*out = append(*out, fmt.Sprintf("%s: %s → %s", strings.TrimPrefix(path, "."), short(have), short(want)))
		}
	}
}

func short(v any) string {
	if v == nil {
		return "(none)"
	}
	b, _ := json.Marshal(v)
	if len(b) > 70 {
		return string(b[:67]) + "…"
	}
	return string(b)
}

// Unannotated finds the decisions and loops inside annotated functions that no annotation stands for: a new branch
// the logic does not show yet. It reads only lines and indentation, so it works in any language that indents its
// blocks; a block that only passes an error on (return …err…, raise, throw) is not a branch of the logic, and
// `@logic ignore` on or above a line silences it.
func Unannotated(files []File) []Problem {
	var out []Problem
	for _, f := range files {
		top, all, _ := scan(f)
		lines := strings.Split(strings.ReplaceAll(f.Text, "\r\n", "\n"), "\n")
		anchored := map[int]bool{}
		for _, a := range all {
			anchored[a.Anchor] = true
		}
		for _, fn := range top {
			// partial: a function only some of whose branches belong to scenarios (a dispatcher, a long checker)
			if fn.Kind != "fn" || fn.Anchor == 0 || fn.KV["partial"] == "true" || contains(fn.Words, "partial") {
				continue
			}
			base := indentOf(lines[fn.Anchor-1])
			for i := fn.Anchor; i < len(lines); i++ { // i is the 0-based index of the line after the anchor
				line := lines[i]
				t := strings.TrimSpace(line)
				if t == "" || isComment(line) {
					continue
				}
				if indentOf(line) <= base {
					break
				}
				if anchored[i+1] || !opensBranch(t) || passesOn(lines, i) {
					continue
				}
				out = append(out, Problem{f.Path, i + 1, false, "a branch no @logic annotation stands for (if, loop): " + t})
			}
		}
	}
	return out
}

func opensBranch(t string) bool {
	for _, w := range []string{"if ", "if(", "for ", "for(", "while ", "while(", "switch ", "switch(", "match ", "elif ", "} else if", "else if"} {
		if strings.HasPrefix(t, w) {
			return true
		}
	}
	return false
}

// passesOn tells a block whose body only hands an error on.
func passesOn(lines []string, i int) bool {
	base := indentOf(lines[i])
	body := 0
	for j := i + 1; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if t == "" {
			continue
		}
		if indentOf(lines[j]) <= base {
			break
		}
		body++
		low := strings.ToLower(t)
		if !(strings.HasPrefix(low, "return") && strings.Contains(low, "err") || strings.HasPrefix(low, "raise") ||
			strings.HasPrefix(low, "throw") || low == "continue" || low == "break") {
			return false
		}
	}
	return body > 0
}
