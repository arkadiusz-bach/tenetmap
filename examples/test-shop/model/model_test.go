package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// units.json is what the builder gives from logic.json: a change of the builder, or of the generated logic, that
// nobody ran the builder after fails here.
func TestUnitsFileIsWhatTheBuilderGives(t *testing.T) {
	t.Chdir(filepath.Join("..", "..", "..")) // the paths of the builder start at the root of the repository
	raw, err := os.ReadFile(generatedFile)
	if err != nil {
		t.Fatal(err)
	}
	logic, err := ojson.Loads(raw)
	if err != nil {
		t.Fatalf("%s: %v", generatedFile, err)
	}
	generated, scenarios = logic.(J), L()
	stored, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	built := strings.Split(ojson.Dumps(build(), 1)+"\n", "\n")
	for i, line := range strings.Split(string(stored), "\n") {
		if i >= len(built) || line != built[i] {
			gives := "nothing more"
			if i < len(built) {
				gives = built[i]
			}
			t.Fatalf("%s:%d is not what the builder gives (go run ./examples/test-shop/model writes the file):\n"+
				"the file    %s\nthe builder %s", out, i+1, line, gives)
		}
	}
	if len(built) != len(strings.Split(string(stored), "\n")) {
		t.Fatalf("%s ends before the model the builder gives does (go run ./examples/test-shop/model writes the file)", out)
	}
}
