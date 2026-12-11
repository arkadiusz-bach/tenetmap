package store

import (
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// A draft takes a short title for the inbox and the head of its page; a new version without one keeps it, and a title
// of more than one line or too long is refused (TEN-125).
func TestADraftKeepsItsShortTitle(t *testing.T) {
	ctx := unitsDB(t)
	projects, err := Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := jsonval.Str(projects[0].Value("id"))
	units := tenetmapUnits(t)
	if _, err := ProposeUnits(ctx, id, units, "agent-a", "why", nil, false, ProposeArgs{Title: "one\ntwo"}); err == nil ||
		!strings.Contains(err.Error(), "title") {
		t.Fatalf("a title of two lines is refused: %v", err)
	}
	if _, err := ProposeUnits(ctx, id, units, "agent-a", "why", nil, false,
		ProposeArgs{Title: strings.Repeat("x", TitleMax+1)}); err == nil {
		t.Fatal("a title that is too long is refused")
	}
	first, err := ProposeUnits(ctx, id, units, "agent-a", "A long reason of the draft.", nil, false,
		ProposeArgs{Title: "  Model of Tenetmap  "})
	if err != nil {
		t.Fatal(err)
	}
	draft := first.Value("proposal").(jsonval.Dict)
	if draft.Value("title") != "Model of Tenetmap" {
		t.Fatalf("the title is kept, trimmed: %v", draft.Value("title"))
	}
	next, err := ProposeUnits(ctx, id, units, "agent-a", "Version 2", nil, false,
		ProposeArgs{ProposalID: draft.Value("id"), ExpectedVersion: draft.Value("version")})
	if err != nil {
		t.Fatal(err)
	}
	if got := next.Value("proposal").(jsonval.Dict).Value("title"); got != "Model of Tenetmap" {
		t.Fatalf("a new version without a title keeps the one before: %v", got)
	}
}
