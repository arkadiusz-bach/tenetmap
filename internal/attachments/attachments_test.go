package attachments

// Each test guards one rule of the attachments (TEN-132): the type by content, the name only as a label, the file
// under a UUID, the limits, the checksum, removal, the folder from MAP_ATTACHMENTS_DIR and a restart.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// PNG is the start of a PNG file: enough for the type.
var PNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR-test-picture")

// setup gives a fresh database and attachments folder, and returns the folder.
func setup(t *testing.T) (context.Context, string) {
	t.Helper()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Setenv("MAP_ATTACHMENTS_DIR", "")
	t.Cleanup(store.Close)
	state := t.TempDir()
	folder := Configure(state)
	if folder != filepath.Join(state, "attachments") {
		t.Fatalf("the default folder is %s, not attachments in the state folder", folder)
	}
	if err := CheckWritable(folder); err != nil {
		t.Fatal(err)
	}
	return i18n.With(context.Background(), "en"), folder
}

func TestDetectTakesTheTypeFromTheContent(t *testing.T) {
	cases := []struct {
		content, name, want string
	}{
		{string(PNG), "shot.txt", "image/png"}, // the content decides, not the name
		{"\xff\xd8\xff\xe0JFIF", "photo.png", "image/jpeg"},
		{"GIF89a....", "x", "image/gif"},
		{"RIFF\x10\x00\x00\x00WEBPVP8 ", "x.bin", "image/webp"},
		{"%PDF-1.7\n", "doc", "application/pdf"},
		{"line one\nline two\n", "server.log", "text/plain"},
		{"# Notes\n", "notes.MD", "text/markdown"},
		{`{"a": 1}`, "data.json", "application/json"},
		{"<svg xmlns='http://www.w3.org/2000/svg' onload='alert(1)'/>", "pic.svg", ""}, // scripts run in SVG
		{"<html><script>alert(1)</script></html>", "page.html", ""},
		{"plain text", "run.exe", ""},             // text without the extension of a text file
		{"text\x00with a zero byte", "x.txt", ""}, // binary posing as text
		{"\xff\xfe broken utf-8", "x.txt", ""},
		{"no extension", "README", ""},
	}
	for _, c := range cases {
		if got := Detect([]byte(c.content), c.name); got != c.want {
			t.Errorf("Detect(%q, %q) = %q, want %q", c.content, c.name, got, c.want)
		}
	}
}

func TestCleanNameKeepsOnlyALabel(t *testing.T) {
	long := strings.Repeat("a", 300) + ".png"
	cases := map[string]string{
		"../../etc/passwd":            "passwd",
		`C:\Users\me\shot 1.png`:      "shot 1.png",
		"bad\x00na\nme\t.png":         "badname.png",
		"  spaced.png  ":              "spaced.png",
		"..":                          "file",
		"":                            "file",
		"/":                           "file",
		"Zrzut ekranu 2026-12-11.png": "Zrzut ekranu 2026-12-11.png",
	}
	for in, want := range cases {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
	got := CleanName(long)
	if len([]rune(got)) != MaxNameLength || !strings.HasSuffix(got, ".png") {
		t.Errorf("a long name is cut to %d characters with its extension, got %d: %q", MaxNameLength, len([]rune(got)), got)
	}
}

func TestAddStoresTheFileUnderAUUIDAndTheNameInTheDatabase(t *testing.T) {
	ctx, folder := setup(t)
	added, err := Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "../evil/Zrzut.png", Author: "Anna",
		Content: PNG})
	if err != nil {
		t.Fatal(err)
	}
	id := jsonval.Str(added.Value("id"))
	if !ValidID(id) || id[14] != '7' {
		t.Fatalf("the id %q is not a UUID version 7", id)
	}
	if _, err := os.Stat(filepath.Join(folder, id[:2], id)); err != nil {
		t.Fatalf("the file is not stored under its id: %v", err)
	}
	filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if strings.Contains(d.Name(), "Zrzut") || strings.Contains(d.Name(), "evil") {
			t.Errorf("a name from the client reached the disk: %s", path)
		}
		return nil
	})
	got, err := Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"name": "Zrzut.png", "author": "Anna", "mime": "image/png", "size": int64(len(PNG)),
		"task_id": "t-retry", "url": "/api/attachments/" + id, "markdown": "![Zrzut.png](/api/attachments/" + id + ")"}
	for k, v := range want {
		if got.Value(k) != v {
			t.Errorf("%s = %v, want %v", k, got.Value(k), v)
		}
	}
	if len(jsonval.Str(got.Value("sha256"))) != 64 {
		t.Errorf("no SHA-256 kept: %v", got.Value("sha256"))
	}
	list, err := List(ctx, "orders", "t-retry")
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v %v", list, err)
	}
	if other, _ := List(ctx, "orders", "t-cart"); len(other) != 0 {
		t.Errorf("the attachment of t-retry is listed at t-cart: %v", other)
	}
}

func TestMarkdownLinksAFileThatIsNoPicture(t *testing.T) {
	if got := Markdown("log [1].txt", "x", "text/plain"); got != `[log \[1\].txt](/api/attachments/x)` {
		t.Errorf("Markdown of a text file = %q", got)
	}
	if got := Markdown("a.png", "x", "image/png"); got != "![a.png](/api/attachments/x)" {
		t.Errorf("Markdown of a picture = %q", got)
	}
}

func TestLimitsRefuseAFileWithAClearMessageAndLeaveNoFile(t *testing.T) {
	ctx, folder := setup(t)
	defer func(file, project int64) { MaxFileBytes, MaxProjectBytes = file, project }(MaxFileBytes, MaxProjectBytes)
	MaxFileBytes, MaxProjectBytes = 1<<20, 2<<20
	big := append(append([]byte{}, PNG...), make([]byte, 1<<20)...)
	_, err := Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "big.png", Content: big})
	if !apperr.Is(err, apperr.Invalid) || err.Error() != "The file is larger than 1 MB." {
		t.Fatalf("a file over the limit: %v", err)
	}
	if _, err := Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "empty.png"}); err == nil ||
		err.Error() != "The file is empty." {
		t.Fatalf("an empty file: %v", err)
	}
	_, err = Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "x.svg", Content: []byte("<svg/>")})
	if !apperr.Is(err, apperr.Invalid) || !strings.HasPrefix(err.Error(), "This type of file cannot be attached.") {
		t.Fatalf("an SVG: %v", err)
	}
	almost := append(append([]byte{}, PNG...), make([]byte, 1<<20-len(PNG)-10)...)
	for i := 0; i < 2; i++ {
		if _, err := Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "ok.png", Content: almost}); err != nil {
			t.Fatal(err)
		}
	}
	_, err = Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "third.png", Content: almost})
	if !apperr.Is(err, apperr.Invalid) || !strings.Contains(err.Error(), "would take more than 2 MB") {
		t.Fatalf("the project over its limit: %v", err)
	}
	if _, err := Add(ctx, New{ProjectID: "other", TaskID: "t-1", Name: "ok.png", Content: almost}); err != nil {
		t.Fatalf("the limit of one project stopped another: %v", err)
	}
	files := 0
	filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if !d.IsDir() {
			files++
		}
		return nil
	})
	if files != 3 {
		t.Errorf("refused files left something on the disk: %d files for 3 attachments", files)
	}
}

func TestContentIsCheckedAgainstItsChecksum(t *testing.T) {
	ctx, folder := setup(t)
	added, err := Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "a.png", Content: PNG})
	if err != nil {
		t.Fatal(err)
	}
	id := jsonval.Str(added.Value("id"))
	if content, err := Content(ctx, added); err != nil || string(content) != string(PNG) {
		t.Fatalf("Content: %q %v", content, err)
	}
	if err := os.WriteFile(filepath.Join(folder, id[:2], id), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Content(ctx, added); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("a changed file was served: %v", err)
	}
	os.Remove(filepath.Join(folder, id[:2], id))
	if _, err := Content(ctx, added); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("a missing file: %v", err)
	}
}

func TestDeleteRemovesTheRowAndTheFile(t *testing.T) {
	ctx, folder := setup(t)
	added, err := Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "a.png", Content: PNG})
	if err != nil {
		t.Fatal(err)
	}
	id := jsonval.Str(added.Value("id"))
	if _, err := Delete(ctx, "other", id); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("another project removed the attachment: %v", err)
	}
	if _, err := Delete(ctx, "orders", id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folder, id[:2], id)); !os.IsNotExist(err) {
		t.Errorf("the file stays after removal: %v", err)
	}
	if _, err := Get(ctx, id); !apperr.Is(err, apperr.NotFound) {
		t.Errorf("the row stays after removal: %v", err)
	}
}

func TestAttachmentsOutliveARestart(t *testing.T) {
	ctx, folder := setup(t)
	added, err := Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "a.png", Content: PNG})
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	Use(nil, "")
	Configure(filepath.Dir(folder))
	got, err := Get(ctx, jsonval.Str(added.Value("id")))
	if err != nil {
		t.Fatal(err)
	}
	if content, err := Content(ctx, got); err != nil || string(content) != string(PNG) {
		t.Fatalf("after a restart: %q %v", content, err)
	}
}

func TestTheFolderComesFromMapAttachmentsDir(t *testing.T) {
	own := filepath.Join(t.TempDir(), "files")
	t.Setenv("MAP_ATTACHMENTS_DIR", own)
	if got := Configure(t.TempDir()); got != own || Dir() != own {
		t.Fatalf("MAP_ATTACHMENTS_DIR is %s, the folder is %s", own, got)
	}
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o600)
	if err := CheckWritable(filepath.Join(blocker, "attachments")); err == nil ||
		!strings.Contains(err.Error(), "the attachments folder") {
		t.Fatalf("a folder that cannot be made: %v", err)
	}
}

func TestDeletingAProjectRemovesItsAttachments(t *testing.T) {
	ctx, folder := setup(t)
	added, err := Add(ctx, New{ProjectID: "orders", TaskID: "t-retry", Name: "a.png", Content: PNG})
	if err != nil {
		t.Fatal(err)
	}
	data, err := store.MapData(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.DeleteProject(ctx, "orders", data.Value("revision"), data.Value("name")); err != nil {
		t.Fatal(err)
	}
	id := jsonval.Str(added.Value("id"))
	if _, err := os.Stat(filepath.Join(folder, id[:2], id)); !os.IsNotExist(err) {
		t.Errorf("the file of a removed project stays: %v", err)
	}
	if _, err := Get(ctx, id); !apperr.Is(err, apperr.NotFound) {
		t.Errorf("the row of a removed project stays: %v", err)
	}
}

func TestFolderRefusesIdsThatAreNoUUID(t *testing.T) {
	f := Folder{Dir: t.TempDir()}
	for _, id := range []string{"../x", "a/b", "", "0190a1b2-0000-7000-8000-00000000000Z"} {
		if err := f.Put(id, PNG); err == nil {
			t.Errorf("Put(%q) took an id that is no UUID", id)
		}
	}
}
