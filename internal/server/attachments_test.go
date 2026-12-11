package server

// The routes of the attachments (TEN-132): an upload from the app's own page only, the file served so that nothing in
// it can run, a picture shown in place and every other file downloaded, readable error messages.

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

var png = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR-test-picture")

// send makes a request as the app's page does; origin "" sends none, token an agent's.
func send(t *testing.T, s *Server, method, path string, body []byte, origin, token string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.Host = "127.0.0.1:8899"
	r.Header.Set("Accept-Language", "en")
	r.Header.Set("Content-Type", "application/octet-stream")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func uploadPath(task, name string) string {
	return "/api/attachments?project_id=orders&task_id=" + task + "&name=" + url.QueryEscape(name)
}

func decoded(t *testing.T, w *httptest.ResponseRecorder) jsonval.Dict {
	t.Helper()
	value, err := ojson.LoadsPy(w.Body.Bytes())
	if err != nil {
		t.Fatalf("answered %d with %q", w.Code, w.Body.String())
	}
	return value.(jsonval.Dict)
}

const app = "http://127.0.0.1:8899"

func TestAnUploadedScreenshotIsServedInPlace(t *testing.T) {
	s := newTestServer(t)
	w := send(t, s, "POST", uploadPath("t-retry", "Zrzut ekranu.png"), png, app, "")
	if w.Code != 200 {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	added := decoded(t, w)
	id := jsonval.Str(added.Value("id"))
	if added.Value("author") != "Local reviewer" || added.Value("name") != "Zrzut ekranu.png" ||
		added.Value("markdown") != "![Zrzut ekranu.png](/api/attachments/"+id+")" {
		t.Fatalf("upload answer: %s", ojson.DumpsCompact(added))
	}
	file := send(t, s, "GET", "/api/attachments/"+id, nil, "", "")
	if file.Code != 200 || !bytes.Equal(file.Body.Bytes(), png) {
		t.Fatalf("GET: %d %q", file.Code, file.Body.String())
	}
	h := file.Header()
	want := map[string]string{"Content-Type": "image/png", "X-Content-Type-Options": "nosniff",
		"Content-Security-Policy": "default-src 'none'; sandbox"}
	for k, v := range want {
		if h.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, h.Get(k), v)
		}
	}
	if d := h.Get("Content-Disposition"); !strings.HasPrefix(d, "inline;") || !strings.Contains(d, "filename=") {
		t.Errorf("a picture is not shown in place: %q", d)
	}
	if d := send(t, s, "GET", "/api/attachments/"+id+"?download=1", nil, "", "").Header().Get("Content-Disposition"); !strings.HasPrefix(d, "attachment;") {
		t.Errorf("?download=1 does not download: %q", d)
	}
	list := decoded(t, send(t, s, "GET", "/api/attachments?project_id=orders&task_id=t-retry", nil, "", ""))
	if items := list.Value("items").([]any); len(items) != 1 || items[0].(jsonval.Dict).Value("id") != id {
		t.Fatalf("list: %s", ojson.DumpsCompact(list))
	}
}

func TestAFileThatIsNoPictureIsOnlyDownloaded(t *testing.T) {
	s := newTestServer(t)
	page := []byte("<html><script>alert(1)</script></html>")
	added := decoded(t, send(t, s, "POST", uploadPath("t-retry", "notes.txt"), page, app, ""))
	file := send(t, s, "GET", "/api/attachments/"+jsonval.Str(added.Value("id")), nil, "", "")
	if file.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
		!strings.HasPrefix(file.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("a text file: %v", file.Header())
	}
}

func TestOnlyTheAppsPageUploads(t *testing.T) {
	s := newTestServer(t)
	if w := send(t, s, "POST", uploadPath("t-retry", "a.png"), png, "", ""); w.Code != 403 {
		t.Errorf("an upload without the app's origin: %d", w.Code)
	}
	if w := send(t, s, "POST", uploadPath("t-retry", "a.png"), png, "http://evil.example", ""); w.Code != 403 {
		t.Errorf("an upload from another page: %d", w.Code)
	}
	if w := send(t, s, "POST", uploadPath("t-retry", "a.png"), png, app, agentToken(t, s)); w.Code != 403 {
		t.Errorf("an upload with an agent's token outside MCP: %d", w.Code)
	}
	if w := send(t, s, "PUT", uploadPath("t-retry", "a.png"), png, app, ""); w.Code != 501 {
		t.Errorf("PUT: %d", w.Code)
	}
}

func TestARefusedUploadSaysWhy(t *testing.T) {
	s := newTestServer(t)
	cases := []struct {
		task, name string
		body       []byte
		status     int
		message    string
	}{
		{"t-nope", "a.png", png, 400, "Task t-nope not found."},
		{"t-retry", "x.svg", []byte("<svg/>"), 400, "This type of file cannot be attached."},
		{"t-retry", "big.png", append(append([]byte{}, png...), make([]byte, 10<<20)...), 400, "The file is larger than 10 MB."},
	}
	for _, c := range cases {
		w := send(t, s, "POST", uploadPath(c.task, c.name), c.body, app, "")
		if w.Code != c.status || !strings.HasPrefix(jsonval.Str(decoded(t, w).Value("error")), c.message) {
			t.Errorf("%s: %d %s", c.name, w.Code, w.Body.String())
		}
	}
}

func TestARemovedAttachmentIsGone(t *testing.T) {
	s := newTestServer(t)
	added := decoded(t, send(t, s, "POST", uploadPath("t-retry", "a.png"), png, app, ""))
	id := jsonval.Str(added.Value("id"))
	body := []byte(`{"project_id":"orders","id":"` + id + `"}`)
	r := httptest.NewRequest("POST", "/api/attachments/delete", bytes.NewReader(body))
	r.Host = "127.0.0.1:8899"
	r.Header.Set("Origin", app)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	if got := send(t, s, "GET", "/api/attachments/"+id, nil, "", ""); got.Code != 404 {
		t.Fatalf("a removed attachment is served: %d", got.Code)
	}
}

func TestMCPTakesAScreenshotInBase64(t *testing.T) {
	if mcpBodyLimit() < 10<<20*4/3 {
		t.Fatalf("an MCP request of %d bytes cannot carry a file of 10 MB in base64", mcpBodyLimit())
	}
}
