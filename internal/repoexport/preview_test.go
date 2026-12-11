package repoexport

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func TestPlanShowsTheFilesAWriteWouldChangeAndWritesNothing(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "export")
	first := ojson.NewObject().Set(Marker, "{}\n").Set("README.md", "one\n").Set("tasks/a.md", "a\n")
	if _, err := Write(ctx, dir, first); err != nil {
		t.Fatal(err)
	}
	next := ojson.NewObject().Set(Marker, "{}\n").Set("README.md", "two\n").Set("assumptions/z.md", "z\n")
	plan, err := Plan(ctx, dir, next)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, item := range plan {
		d := item.(jsonval.Dict)
		got[jsonval.Str(d.Value("path"))] = jsonval.Str(d.Value("change"))
	}
	want := map[string]string{"README.md": "changed", "assumptions/z.md": "added", "tasks/a.md": "removed"}
	if len(got) != len(want) {
		t.Fatalf("plan %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("plan %v", got)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "README.md")); string(data) != "one\n" {
		t.Fatal("a plan writes nothing")
	}
	if Fingerprint(first) == Fingerprint(next) || Fingerprint(next) != Fingerprint(next) {
		t.Fatal("the fingerprint follows the contents")
	}
	foreign := t.TempDir()
	os.WriteFile(filepath.Join(foreign, "notes.md"), []byte("mine"), 0o666)
	if _, err := Plan(ctx, foreign, next); err == nil {
		t.Fatal("a directory with other files is refused, as by Write")
	}
}
