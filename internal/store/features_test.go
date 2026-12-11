package store

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// An old draft of the map can point at an element that is gone; the product functions and the changes of the draft
// still come out instead of a server error (task T-35).
func TestAFeatureWhoseParentIsGoneStaysListed(t *testing.T) {
	nodes := []any{
		jsonval.NewDict("id", "g", "label", "Sharing", "type", "group"),
		jsonval.NewDict("id", "a", "label", "Share a link", "type", "action", "parent", "g"),
		jsonval.NewDict("id", "b", "label", "Orphan", "type", "action", "parent", "removed-group"),
	}
	features := Dicts(productFeatures(nodes))
	if len(features) != 3 {
		t.Fatalf("got %d product functions, want 3", len(features))
	}
	for _, f := range features {
		if Str(f, "id") == "b" && len(f.Value("path").([]any)) != 0 {
			t.Fatalf("the path of an orphan holds %v", f.Value("path"))
		}
	}
	data := jsonval.NewDict("nodes", nodes[:2], "edges", []any{})
	proposed := jsonval.NewDict("nodes", nodes, "edges", []any{})
	change := jsonval.NewDict("kind", "node", "id", "b", "after", nodes[2])
	if out := systemChanges(data, proposed, []jsonval.Dict{change}); out == nil {
		t.Fatal("no changes")
	}
	if IsAssumptionCollection(nil) {
		t.Fatal("nothing is not a collection of assumptions")
	}
}
