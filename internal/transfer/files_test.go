package transfer

// The export of a project carries the files attached to its tasks, and an import brings them back (TEN-132): a copy
// under another id gets new attachment ids and its texts link them, a damaged file is refused, a failed import leaves
// no file behind.

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/attachments"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

var picture = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR-test-picture")

func filesIn(folder string) int {
	n := 0
	filepath.WalkDir(folder, func(_ string, d fs.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

func withAttachment(t *testing.T) (context.Context, string, jsonval.Dict) {
	t.Helper()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Setenv("MAP_ATTACHMENTS_DIR", "")
	t.Cleanup(store.Close)
	ctx := i18n.With(context.Background(), "en")
	folder := attachments.Configure(t.TempDir())
	added, err := attachments.Add(ctx, attachments.New{ProjectID: "orders", TaskID: "t-retry", Name: "bug.png",
		Author: "Anna", Content: picture})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := team.AddComment(ctx, "orders", "t-retry", owner, "See "+jsonval.Str(added.Value("markdown")), "progress",
		nil, nil); err != nil {
		t.Fatal(err)
	}
	return ctx, folder, added
}

func TestAnExportCarriesTheFilesAndACopyLinksNewIds(t *testing.T) {
	ctx, folder, added := withAttachment(t)
	old := jsonval.Str(added.Value("id"))
	document, err := ExportWithFiles(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	files := document.Value("attachments").([]any)
	if len(files) != 1 || files[0].(jsonval.Dict).Value("id") != old || files[0].(jsonval.Dict).Value("data") == "" {
		t.Fatalf("the export has no file: %v", files)
	}
	plain, err := Export(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	if _, has := plain.Get("attachments"); has {
		t.Fatal("the copy for a repository carries the files")
	}
	summary, err := Import(ctx, ojson.Clone(document), "orders-copy", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Value("attachments") != int64(1) {
		t.Fatalf("summary: %v", summary)
	}
	copied, err := attachments.List(ctx, "orders-copy", "t-retry")
	if err != nil || len(copied) != 1 {
		t.Fatalf("the copy has %d attachments: %v", len(copied), err)
	}
	id := jsonval.Str(copied[0].(jsonval.Dict).Value("id"))
	if id == old {
		t.Fatal("the copy kept the id of the original attachment")
	}
	data, err := store.MapData(ctx, "orders-copy")
	if err != nil {
		t.Fatal(err)
	}
	text := ojson.DumpsCompact(data.Value("history"))
	if !strings.Contains(text, "/api/attachments/"+id) || strings.Contains(text, old) {
		t.Fatal("the comment of the copy does not link its own attachment")
	}
	if content, err := attachments.Content(ctx, copied[0].(jsonval.Dict)); err != nil || string(content) != string(picture) {
		t.Fatalf("the copied file: %q %v", content, err)
	}
	if filesIn(folder) != 2 {
		t.Fatalf("%d files for the original and its copy", filesIn(folder))
	}
}

func TestADamagedFileIsNotImported(t *testing.T) {
	ctx, folder, _ := withAttachment(t)
	document, err := ExportWithFiles(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	document.Value("attachments").([]any)[0].(jsonval.Dict).Set("sha256", strings.Repeat("0", 64))
	if _, err := Import(ctx, document, "orders-copy", nil, false); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("a damaged file was imported: %v", err)
	}
	document.Value("attachments").([]any)[0].(jsonval.Dict).Set("sha256", "").Set("data", "PHN2Zy8+") // <svg/>
	if _, err := Import(ctx, document, "orders-copy", nil, false); err == nil || !strings.Contains(err.Error(), "cannot be imported") {
		t.Fatalf("an SVG was imported: %v", err)
	}
	if filesIn(folder) != 1 {
		t.Fatalf("a refused import left files: %d", filesIn(folder))
	}
}

func TestAFailedImportLeavesNoFile(t *testing.T) {
	ctx, folder, _ := withAttachment(t)
	document, err := ExportWithFiles(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	// The same ids under the original project id in a database that has them: refused, nothing stored.
	data, _ := store.MapData(ctx, "orders")
	if _, err := store.DeleteProject(ctx, "orders", data.Value("revision"), data.Value("name")); err != nil {
		t.Fatal(err)
	}
	if filesIn(folder) != 0 {
		t.Fatal("deleting the project left its file")
	}
	clash, err := attachments.Add(ctx, attachments.New{ProjectID: "other", TaskID: "t-1", Name: "x.png", Content: picture})
	if err != nil {
		t.Fatal(err)
	}
	document.Value("attachments").([]any)[0].(jsonval.Dict).Set("id", clash.Value("id"))
	if _, err := Import(ctx, document, nil, nil, false); err == nil || !strings.Contains(err.Error(), "already belongs") {
		t.Fatalf("an import over a taken attachment id: %v", err)
	}
	if filesIn(folder) != 1 {
		t.Fatalf("a failed import left %d files", filesIn(folder))
	}
	if _, err := attachments.Content(ctx, clash); err != nil {
		t.Fatalf("a failed import removed the file of another project: %v", err)
	}
}
