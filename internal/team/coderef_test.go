package team

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// The owner sets the repository and branch of a task in its panel: only repositories of the project, valid branch
// names, and not together with no_code.
func TestTheOwnerEditsTheCodeOfATask(t *testing.T) {
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	projects, _ := store.Projects(ctx)
	id := jsonval.Str(projects[0].Value("id"))
	if _, err := settings.Save(ctx, id, jsonval.NewDict("repos", []any{jsonval.NewDict("repo", "anna/sklep")})); err != nil {
		t.Fatal(err)
	}
	task, err := AddTask(ctx, id, "Ola", "Rabat", []any{"order"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	edit := func(values jsonval.Dict) (jsonval.Dict, error) {
		current, _ := GetTask(ctx, id, task.Value("id"))
		return EditTask(ctx, id, task.Value("id"), "Ola", values,
			current.Value("task").(jsonval.Dict).Value("updated_at"))
	}
	for _, bad := range []jsonval.Dict{
		jsonval.NewDict("code_ref", []any{jsonval.NewDict("repo", "obcy/repo", "branch", "x")}),
		jsonval.NewDict("code_ref", []any{jsonval.NewDict("repo", "anna/sklep", "branch", "a..b")}),
		jsonval.NewDict("code_ref", []any{jsonval.NewDict("repo", "anna/sklep", "branch", "x")}, "no_code", true),
	} {
		if _, err := edit(bad); err == nil {
			t.Fatalf("taken: %s", store.JSON(bad))
		}
	}
	out, err := edit(jsonval.NewDict("code_ref", []any{jsonval.NewDict("repo", "anna/sklep", "branch", "claude/rabat",
		"commit", "abc1234")}))
	if err != nil || !strings.Contains(store.JSON(out.Value("code_ref")), `"commit":"abc1234"`) {
		t.Fatalf("edit: %v %v", err, out)
	}
	if out, err = edit(jsonval.NewDict("code_ref", []any{})); err != nil || out.Value("code_ref") != nil {
		t.Fatalf("clear: %v %v", err, out)
	}
}
