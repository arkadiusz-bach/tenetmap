package ojson

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Loads followed by Dumps must give what Python's json.loads followed by json.dumps gives.
func TestMatchesPythonJSON(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	docs := []string{
		`{"b": 1, "a": [1.0, 1e5, -2e-05, 0.1, 1e16, 1.5e300, 123456789012345678, -0, -0.0, 5E-324, 1e-4, 12345.678e3]}`,
		`{"s": "zażółć\u2028\u0001\t\"\\ 😀 \u007f <&>", "dup": 1, "x": {}, "dup": 2, "l": [], "n": null, "t": true}`,
		`[{"nested": [[], {}, [{}]]}]`, `"x"`, `3`,
	}
	for i := 0; i < 200; i++ {
		f := math.Float64frombits(rng.Uint64())
		if math.IsNaN(f) || math.IsInf(f, 0) {
			continue
		}
		docs = append(docs, fmt.Sprintf(`[%v, %g, %e]`, f, rng.Float64()*math.Pow(10, float64(rng.Intn(40)-20)), rng.NormFloat64()))
	}
	input, _ := json.Marshal(docs)
	script := `
import json, sys
out = []
for d in json.load(sys.stdin):
    v = json.loads(d)
    out.append([json.dumps(v, indent=2, ensure_ascii=False), json.dumps(v, ensure_ascii=False, indent=1), json.dumps(v)])
json.dump(out, sys.stdout)
`
	raw := recorded(t, "testdata/python.json", script, input)
	var want [][3]string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for i, d := range docs {
		v, err := Loads([]byte(d))
		if err != nil {
			t.Fatalf("%s: %v", d, err)
		}
		got := [3]string{Dumps(v, 2), Dumps(v, 1), DumpsASCII(v)}
		for k := range got {
			if got[k] != want[i][k] {
				t.Fatalf("doc %d form %d:\n got %s\nwant %s", i, k, got[k], want[i][k])
			}
		}
	}
}

func TestObjectKeepsOrder(t *testing.T) {
	o := NewObject().Set("b", 1).Set("a", 2).Set("b", 3)
	if Dumps(o, -1) != `{"b": 3, "a": 2}` {
		t.Fatal(Dumps(o, -1))
	}
	o.Delete("b")
	if Dumps(o, -1) != `{"a": 2}` {
		t.Fatal(Dumps(o, -1))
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
