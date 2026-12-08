package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// bigScript is a text file well above the compression threshold.
func bigScript(seed string) []byte {
	return []byte(strings.Repeat("console.log('"+seed+"');\n", 400))
}

// writeWeb writes web/<name>; name may name a subfolder (chunks/x.js).
func writeWeb(t *testing.T, s *Server, name string, content []byte) {
	t.Helper()
	full := filepath.Join(s.Root, "web", name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

// fetch sends a GET with the given request headers (name, value pairs) and returns the recorded answer.
func fetch(t *testing.T, s *Server, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	r.Host = "127.0.0.1:8899"
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func gunzip(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Error(err)
		return nil
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Error(err)
	}
	return out
}

func TestStaticFirstAnswer(t *testing.T) {
	s := newTestServer(t)
	content := bigScript("a")
	writeWeb(t, s, "app.js", content)
	w := fetch(t, s, "/app.js")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), content) {
		t.Fatalf("status %d, %d bytes", w.Code, w.Body.Len())
	}
	h := w.Header()
	if h.Get("ETag") == "" || h.Get("Cache-Control") != "no-cache" || h.Get("Vary") != "Accept-Encoding" {
		t.Fatalf("headers %v", h)
	}
	if h.Get("Content-Encoding") != "" {
		t.Fatalf("identity expected, got %v", h)
	}
	for _, name := range []string{"X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options", "Content-Security-Policy"} {
		if h.Get(name) == "" {
			t.Errorf("%s is missing", name)
		}
	}
}

func TestStaticConditionalRequests(t *testing.T) {
	s := newTestServer(t)
	writeWeb(t, s, "app.js", bigScript("a"))
	tag := fetch(t, s, "/app.js").Header().Get("ETag")
	cases := []struct {
		header string
		code   int
	}{
		{tag, 304},
		{`"nope", ` + tag, 304},
		{`"nope"`, 200},
		{"*", 304},
		{"W/" + tag, 304},
		{`W/"nope"`, 200},
	}
	for _, c := range cases {
		w := fetch(t, s, "/app.js", "If-None-Match", c.header)
		if w.Code != c.code {
			t.Errorf("If-None-Match %s: %d, want %d", c.header, w.Code, c.code)
		}
		if c.code == 304 {
			h := w.Header()
			if w.Body.Len() != 0 || h.Get("ETag") != tag || h.Get("Cache-Control") != "no-cache" ||
				h.Get("Vary") != "Accept-Encoding" || h.Get("Content-Length") != "" ||
				h.Get("X-Frame-Options") == "" {
				t.Errorf("304 for %s: body %d, headers %v", c.header, w.Body.Len(), h)
			}
		}
	}
}

func TestStaticGzip(t *testing.T) {
	s := newTestServer(t)
	content := bigScript("a")
	writeWeb(t, s, "app.js", content)
	writeWeb(t, s, "mark.svg", []byte("<svg/>"))
	plain := fetch(t, s, "/app.js")

	w := fetch(t, s, "/app.js", "Accept-Encoding", "gzip, deflate, br")
	h := w.Header()
	if h.Get("Content-Encoding") != "gzip" || h.Get("Vary") != "Accept-Encoding" {
		t.Fatalf("headers %v", h)
	}
	if !bytes.Equal(gunzip(t, w.Body.Bytes()), content) {
		t.Fatal("compressed bytes differ")
	}
	if h.Get("Content-Length") != strconv.Itoa(w.Body.Len()) || w.Body.Len() >= len(content) {
		t.Fatalf("length %s for %d bytes", h.Get("Content-Length"), w.Body.Len())
	}
	if h.Get("ETag") == "" || h.Get("ETag") == plain.Header().Get("ETag") {
		t.Fatalf("tags %q and %q", h.Get("ETag"), plain.Header().Get("ETag"))
	}
	// The compressed tag validates the compressed representation.
	if w2 := fetch(t, s, "/app.js", "Accept-Encoding", "gzip", "If-None-Match", h.Get("ETag")); w2.Code != 304 {
		t.Fatalf("got %d", w2.Code)
	}

	for _, enc := range []string{"", "gzip;q=0", "gzip; q=0.0", "identity", "*, gzip;q=0", "deflate"} {
		w := fetch(t, s, "/app.js", "Accept-Encoding", enc)
		if w.Header().Get("Content-Encoding") != "" || !bytes.Equal(w.Body.Bytes(), content) {
			t.Errorf("Accept-Encoding %q should give identity", enc)
		}
	}
	for _, enc := range []string{"*", "gzip;q=0.5", "br, gzip"} {
		if fetch(t, s, "/app.js", "Accept-Encoding", enc).Header().Get("Content-Encoding") != "gzip" {
			t.Errorf("Accept-Encoding %q should give gzip", enc)
		}
	}

	small := fetch(t, s, "/mark.svg", "Accept-Encoding", "gzip")
	if small.Header().Get("Content-Encoding") != "" || small.Body.String() != "<svg/>" ||
		small.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("small file: %v", small.Header())
	}
	writeWeb(t, s, "style.css", bytes.Repeat([]byte("a"), 1024))
	if fetch(t, s, "/style.css", "Accept-Encoding", "gzip").Header().Get("Content-Encoding") != "" {
		t.Fatal("1 KiB must stay identity")
	}
}

func TestStaticRebuiltFileIsNotStale(t *testing.T) {
	s := newTestServer(t)
	writeWeb(t, s, "app.js", bigScript("a"))
	first := fetch(t, s, "/app.js")
	// Same size, later modification time: only the time tells the files apart.
	next := bigScript("b")
	writeWeb(t, s, "app.js", next)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(s.Root, "web", "app.js"), later, later); err != nil {
		t.Fatal(err)
	}
	second := fetch(t, s, "/app.js")
	if !bytes.Equal(second.Body.Bytes(), next) || second.Header().Get("ETag") == first.Header().Get("ETag") {
		t.Fatal("the rebuilt file was not served")
	}
	gz := fetch(t, s, "/app.js", "Accept-Encoding", "gzip")
	if !bytes.Equal(gunzip(t, gz.Body.Bytes()), next) {
		t.Fatal("the compressed copy is stale")
	}
}

func TestStaticSizeChangeWithSameModTimeIsNotStale(t *testing.T) {
	s := newTestServer(t)
	full := filepath.Join(s.Root, "web", "app.js")
	writeWeb(t, s, "app.js", bigScript("a"))
	stamp := time.Now().Add(-time.Hour)
	if err := os.Chtimes(full, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	first := fetch(t, s, "/app.js")
	next := append(bigScript("a"), []byte("// longer\n")...)
	writeWeb(t, s, "app.js", next)
	if err := os.Chtimes(full, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	second := fetch(t, s, "/app.js")
	if !bytes.Equal(second.Body.Bytes(), next) || second.Header().Get("ETag") == first.Header().Get("ETag") {
		t.Fatal("the changed file was not served")
	}
}

func TestAPIKeepsNoStore(t *testing.T) {
	s := newTestServer(t)
	w := fetch(t, s, "/api/state", "Accept-Encoding", "gzip")
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("headers %v", w.Header())
	}
	if w := fetch(t, s, "/nothing-here"); w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("404 headers %v", w.Header())
	}
}

const immutableChunk = "public, max-age=31536000, immutable"

func TestChunkIsServedAndCachedForGood(t *testing.T) {
	s := newTestServer(t)
	content := bigScript("chunk")
	writeWeb(t, s, "chunks/mermaid.core-KMM35SOG.js", content)
	writeWeb(t, s, "app.js", bigScript("app"))

	w := fetch(t, s, "/chunks/mermaid.core-KMM35SOG.js")
	h := w.Header()
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), content) {
		t.Fatalf("status %d, %d bytes", w.Code, w.Body.Len())
	}
	if h.Get("Cache-Control") != immutableChunk || h.Get("Content-Type") != "text/javascript" ||
		h.Get("ETag") == "" || h.Get("Vary") != "Accept-Encoding" || h.Get("Content-Encoding") != "" {
		t.Fatalf("headers %v", h)
	}
	for _, name := range []string{"X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options", "Content-Security-Policy"} {
		if h.Get(name) == "" {
			t.Errorf("%s is missing", name)
		}
	}

	again := fetch(t, s, "/chunks/mermaid.core-KMM35SOG.js", "If-None-Match", h.Get("ETag"))
	if again.Code != 304 || again.Body.Len() != 0 || again.Header().Get("Cache-Control") != immutableChunk ||
		again.Header().Get("ETag") != h.Get("ETag") {
		t.Fatalf("304 expected: %d, %v", again.Code, again.Header())
	}

	gz := fetch(t, s, "/chunks/mermaid.core-KMM35SOG.js", "Accept-Encoding", "gzip")
	if gz.Header().Get("Content-Encoding") != "gzip" || gz.Header().Get("Cache-Control") != immutableChunk ||
		!bytes.Equal(gunzip(t, gz.Body.Bytes()), content) {
		t.Fatalf("gzip expected: %v", gz.Header())
	}

	// The licence notes of a chunk travel with it, under the chunk's hashed name.
	writeWeb(t, s, "chunks/chunk-CAIDWH6X.js.LEGAL.txt", []byte("Bundled license information"))
	legal := fetch(t, s, "/chunks/chunk-CAIDWH6X.js.LEGAL.txt")
	if legal.Code != 200 || legal.Body.String() != "Bundled license information" ||
		legal.Header().Get("Content-Type") != "text/plain" || legal.Header().Get("Cache-Control") != immutableChunk {
		t.Fatalf("licence notes: %d %v", legal.Code, legal.Header())
	}

	// The entry files keep their names from build to build, so the browser keeps asking for them.
	for _, path := range []string{"/app.js", "/app.js?v=1"} {
		if got := fetch(t, s, path).Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s: Cache-Control %q", path, got)
		}
	}
}

func TestOnlyChunkNamesAreServedFromChunks(t *testing.T) {
	s := newTestServer(t)
	// Each of these files exists, so only the rule on the name can keep it from being served.
	writeWeb(t, s, "app.js", bigScript("app"))
	writeWeb(t, s, "index.html", []byte("<!doctype html>"))
	writeWeb(t, s, "chunks/.hidden.js", []byte("hidden"))
	writeWeb(t, s, "chunks/x.css", []byte("a{}"))
	writeWeb(t, s, "chunks/x.txt", []byte("notes"))
	writeWeb(t, s, "chunks/x.LEGAL.txt", []byte("notes"))
	writeWeb(t, s, "chunks/a/b.js", []byte("nested"))
	writeWeb(t, s, "chunks/c.js", []byte("chunk"))
	unknown := fetch(t, s, "/nothing-here")
	for _, path := range []string{
		"/chunks/../app.js",
		"/chunks/..%2fapp.js",
		"/chunks/%2e%2e%2fapp.js",
		"/chunks/..%2Findex.html",
		"/chunks/%2e%2e/app.js",
		"/chunks/a/b.js",
		"/chunks/a%2fb.js",
		"/chunks/a%5cb.js",
		"/chunks/.hidden.js",
		"/chunks/%2ehidden.js",
		"/chunks/x.css",
		"/chunks/x.txt",
		"/chunks/x.LEGAL.txt",
		"/chunks/c.js/",
		"/chunks/c.js%00",
		"/chunks/c%00.js",
		"/chunks/c.mjs",
		"/chunks/missing.js",
		"/chunks/missing.js.LEGAL.txt",
		"/chunks/",
		"/chunks",
		"/chunks/..",
		"/chunks/.js",
		"/chunks//c.js",
		"/CHUNKS/c.js",
		"//chunks/c.js",
	} {
		w := fetch(t, s, path)
		if w.Code != 404 || w.Header().Get("Cache-Control") != "no-store" || w.Body.String() != unknown.Body.String() {
			t.Errorf("%q: %d, Cache-Control %q, %d bytes", path, w.Code, w.Header().Get("Cache-Control"), w.Body.Len())
		}
	}
	if w := fetch(t, s, "/chunks/c.js"); w.Code != 200 || w.Body.String() != "chunk" {
		t.Fatalf("a chunk of an ordinary name: %d", w.Code)
	}
}

// The build writes chunks as regular files. A link in web/chunks/ (to a file of web/ or outside it) or a folder with
// a chunk's name is not one: it answers the 404 of an unknown path, not the linked file and not a server error.
func TestOnlyRegularFilesAreServedFromChunks(t *testing.T) {
	s := newTestServer(t)
	writeWeb(t, s, "app.js", bigScript("app"))
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	chunks := filepath.Join(s.Root, "web", "chunks")
	writeWeb(t, s, "chunks/c.js", []byte("chunk"))
	for name, target := range map[string]string{"app-link.js": "../app.js", "secret-link.js": outside,
		"chunk-link.js": "c.js", "notes-link.js.LEGAL.txt": outside} {
		if err := os.Symlink(target, filepath.Join(chunks, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(chunks, "folder.js"), 0o755); err != nil {
		t.Fatal(err)
	}
	unknown := fetch(t, s, "/nothing-here")
	for _, name := range []string{"app-link.js", "secret-link.js", "chunk-link.js", "notes-link.js.LEGAL.txt",
		"folder.js"} {
		w := fetch(t, s, "/chunks/"+name)
		if w.Code != 404 || w.Header().Get("Cache-Control") != "no-store" || w.Body.String() != unknown.Body.String() {
			t.Errorf("%s: %d, Cache-Control %q, %d bytes", name, w.Code, w.Header().Get("Cache-Control"), w.Body.Len())
		}
	}
	if w := fetch(t, s, "/chunks/c.js"); w.Code != 200 || w.Body.String() != "chunk" {
		t.Fatalf("the regular file: %d", w.Code)
	}
}

func TestStaticConcurrentRequests(t *testing.T) {
	s := newTestServer(t)
	content := bigScript("c")
	writeWeb(t, s, "app.js", content)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 0 {
				if !bytes.Equal(fetch(t, s, "/app.js").Body.Bytes(), content) {
					t.Error("identity bytes differ")
				}
			} else if !bytes.Equal(gunzip(t, fetch(t, s, "/app.js", "Accept-Encoding", "gzip").Body.Bytes()), content) {
				t.Error("compressed bytes differ")
			}
		}(i)
	}
	wg.Wait()
}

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

func staticGet(t *testing.T, s *Server, path string, headers map[string]string) (*answer, error) {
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
	a, err := staticGet(t, s, "/", nil)
	if err != nil || a == nil || !strings.Contains(string(a.body), "/assets/app-ABC.js") {
		t.Fatalf("the page is not the built one: %v %v", a, err)
	}
	if header(a, "Cache-Control") != "no-cache" || header(a, "ETag") == "" {
		t.Fatalf("the page must carry no-cache and an ETag: %v", a.headers)
	}
	again, _ := staticGet(t, s, "/", map[string]string{"If-None-Match": header(a, "ETag")})
	if again.status != 304 || len(again.body) != 0 {
		t.Fatalf("an unchanged page must answer 304 without a body, got %d", again.status)
	}
}

func TestAHashedFileIsKeptForAYearAndCompressed(t *testing.T) {
	s := staticRoot(t)
	a, err := staticGet(t, s, "/assets/app-ABC.js", map[string]string{"Accept-Encoding": "gzip, deflate, br"})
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
	bare, _ := staticGet(t, s, "/assets/app-ABC.js", map[string]string{"Accept-Encoding": "gzip;q=0, br"})
	if header(bare, "Content-Encoding") != "" || len(bare.body) != len(plain) {
		t.Fatalf("gzip;q=0 must get the plain file")
	}
}

func TestOnlyFilesOfTheBuildAreServed(t *testing.T) {
	s := staticRoot(t)
	for _, path := range []string{"/assets/../style.css", "/assets/missing.js", "/assets/index.html", "/assets//chunks/../app-ABC.js", "/app.js"} {
		if a, err := staticGet(t, s, path, nil); a != nil || err != nil {
			t.Errorf("%s must not be served, got %v %v", path, a, err)
		}
	}
	if a, _ := staticGet(t, s, "/assets/chunks/chunk-XYZ.js", nil); a == nil || a.status != 200 {
		t.Errorf("a chunk of the build must be served")
	}
}

func TestWithoutABuildThePageIsTheSource(t *testing.T) {
	s := staticRoot(t)
	os.RemoveAll(filepath.Join(s.Root, "web", "assets"))
	a, err := staticGet(t, s, "/", nil)
	if err != nil || a == nil || !strings.Contains(string(a.body), `src="/app.js"`) {
		t.Fatalf("without a build the page is web/index.html: %v %v", a, err)
	}
}
