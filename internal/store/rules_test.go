package store

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// TEN-115: events approved before rule tracking have no rule_changes, and an added element has no "before".
func TestChangedRevisionsAddedElementWithoutRuleChanges(t *testing.T) {
	history := []any{
		jsonval.NewDict("revision", 1, "changes", []any{
			jsonval.NewDict("id", "a1", "after", jsonval.NewDict("id", "a1", "type", "assumption", "label", "Rule")),
		}),
		jsonval.NewDict("revision", 2, "changes", []any{
			jsonval.NewDict("id", "a1", "before", jsonval.NewDict("id", "a1", "type", "assumption", "label", "Rule")),
		}),
	}
	changed, removed := changedRevisions(history)
	if changed["a1"] != 2 {
		t.Fatalf("changed = %v, want a1 at revision 2", changed)
	}
	if _, ok := removed.Get("a1"); !ok {
		t.Fatalf("removed = %v, want a1", removed)
	}
}
