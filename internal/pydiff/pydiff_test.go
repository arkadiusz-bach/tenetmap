package pydiff

import (
	"encoding/json"
	"math/rand"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The diff must match Python's difflib.unified_diff on random line edits, including long files that switch
// on autojunk. Skipped without python3.
func TestMatchesPythonDifflib(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	words := []string{"{\n", "}\n", "  \"a\": 1,\n", "x\n", "y\n", "\n", "  ]\n", "z", " w\r\n", "q\r"}
	type pair struct{ A, B string }
	var cases []pair
	for i := 0; i < 300; i++ {
		n := rng.Intn(40)
		if i%25 == 0 {
			n = 250 + rng.Intn(200) // long enough for autojunk
		}
		var a strings.Builder
		for j := 0; j < n; j++ {
			a.WriteString(words[rng.Intn(len(words))])
		}
		lines := SplitLinesKeepEnds(a.String())
		var b []string
		for _, l := range lines {
			switch rng.Intn(6) {
			case 0: // delete
			case 1:
				b = append(b, words[rng.Intn(len(words))], l)
			case 2:
				b = append(b, words[rng.Intn(len(words))])
			default:
				b = append(b, l)
			}
		}
		cases = append(cases, pair{a.String(), strings.Join(b, "")})
	}
	input, _ := json.Marshal(cases)
	script := `
import difflib, json, sys
out = []
for c in json.load(sys.stdin):
    a, b = c["A"], c["B"]
    out.append(["".join(difflib.unified_diff(a.splitlines(keepends=True), b.splitlines(keepends=True), "a/f", "b/f")),
                a.splitlines(keepends=True)])
json.dump(out, sys.stdout)
`
	raw := recorded(t, "testdata/python.json", script, input)
	var want [][2]json.RawMessage
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		var diff string
		var split []string
		_ = json.Unmarshal(want[i][0], &diff)
		_ = json.Unmarshal(want[i][1], &split)
		if got := SplitLinesKeepEnds(c.A); strings.Join(got, "|") != strings.Join(split, "|") || len(got) != len(split) {
			t.Fatalf("case %d: splitlines %q, want %q", i, got, split)
		}
		if got := UnifiedDiff(SplitLinesKeepEnds(c.A), SplitLinesKeepEnds(c.B), "a/f", "b/f"); got != diff {
			t.Fatalf("case %d: diff\n%s\nwant\n%s", i, got, diff)
		}
	}
}

// recorded is what Python answered for the script, from file; PARITY_RECORD=1 runs python3 and saves it there.
func recorded(t *testing.T, file, script string, input []byte) []byte {
	t.Helper()
	if os.Getenv("PARITY_RECORD") == "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	cmd := exec.Command("python3", "-c", script)
	cmd.Stdin = strings.NewReader(string(input))
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return raw
}
