package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// staticRoot is a root with a build: the page at web/index.html and the built one in web/assets/.
func staticRoot(t *testing.T) *Server {
	t.Helper()
	root := t.TempDir()
	write := func(name, content string) {
		full := filepath.Join(root, "web", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", `<script type="module" src="/app.js"></script>`)
	write("assets/index.html", `<script type="module" src="/assets/app-ABC.js"></script>`)
	write("assets/app-ABC.js", strings.Repeat("console.log('tenetmap');\n", 200))
	write("assets/chunks/chunk-XYZ.js", "export const x = 1;")
	write("style.css", strings.Repeat("body { margin: 0; }\n", 100))
	return &Server{Root: root}
}

func get(t *testing.T, s *Server, path string, headers map[string]string) (*answer, error) {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	return s.static(r, path)
}

func header(a *answer, name string) string {
	for _, kv := range a.headers {
		if kv[0] == name {
			return kv[1]
		}
	}
	return ""
}

func TestThePageComesFromTheBuildAndIsCheckedEveryTime(t *testing.T) {
	s := staticRoot(t)
	a, err := get(t, s, "/", nil)
	if err != nil || a == nil || !strings.Contains(string(a.body), "/assets/app-ABC.js") {
		t.Fatalf("the page is not the built one: %v %v", a, err)
	}
	if header(a, "Cache-Control") != "no-cache" || header(a, "ETag") == "" {
		t.Fatalf("the page must carry no-cache and an ETag: %v", a.headers)
	}
	again, _ := get(t, s, "/", map[string]string{"If-None-Match": header(a, "ETag")})
	if again.status != 304 || len(again.body) != 0 {
		t.Fatalf("an unchanged page must answer 304 without a body, got %d", again.status)
	}
}

func TestAHashedFileIsKeptForAYearAndCompressed(t *testing.T) {
	s := staticRoot(t)
	a, err := get(t, s, "/assets/app-ABC.js", map[string]string{"Accept-Encoding": "gzip, deflate, br"})
	if err != nil || a == nil {
		t.Fatalf("no answer: %v", err)
	}
	if header(a, "Cache-Control") != "public, max-age=31536000, immutable" || header(a, "Vary") != "Accept-Encoding" {
		t.Fatalf("headers: %v", a.headers)
	}
	if header(a, "Content-Encoding") != "gzip" || a.mime != "text/javascript" {
		t.Fatalf("the script must go out with gzip: %v", a.headers)
	}
	zr, err := gzip.NewReader(bytes.NewReader(a.body))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if !strings.HasPrefix(string(plain), "console.log('tenetmap');") || len(a.body) >= len(plain) {
		t.Fatalf("the compressed body is not the file (%d of %d bytes)", len(a.body), len(plain))
	}
	bare, _ := get(t, s, "/assets/app-ABC.js", map[string]string{"Accept-Encoding": "gzip;q=0, br"})
	if header(bare, "Content-Encoding") != "" || len(bare.body) != len(plain) {
		t.Fatalf("gzip;q=0 must get the plain file")
	}
}

func TestOnlyFilesOfTheBuildAreServed(t *testing.T) {
	s := staticRoot(t)
	for _, path := range []string{"/assets/../style.css", "/assets/missing.js", "/assets/index.html", "/assets//chunks/../app-ABC.js", "/app.js"} {
		if a, err := get(t, s, path, nil); a != nil || err != nil {
			t.Errorf("%s must not be served, got %v %v", path, a, err)
		}
	}
	if a, _ := get(t, s, "/assets/chunks/chunk-XYZ.js", nil); a == nil || a.status != 200 {
		t.Errorf("a chunk of the build must be served")
	}
}

func TestWithoutABuildThePageIsTheSource(t *testing.T) {
	s := staticRoot(t)
	os.RemoveAll(filepath.Join(s.Root, "web", "assets"))
	a, err := get(t, s, "/", nil)
	if err != nil || a == nil || !strings.Contains(string(a.body), `src="/app.js"`) {
		t.Fatalf("without a build the page is web/index.html: %v %v", a, err)
	}
}
