package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func unitsServer(t *testing.T) (*Server, string) {
	t.Helper()
	store.Close()
	dir := t.TempDir()
	t.Setenv("MAP_STATE_DIR", dir)
	t.Setenv("MAP_DB", filepath.Join(dir, "map.sqlite3"))
	t.Setenv("TENETMAP_GITHUB", "off")
	t.Cleanup(store.Close)
	s := New(dir, 8765)
	if err := s.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	projects, err := store.Projects(context.Background())
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	id, _ := projects[0].Value("id").(string)
	return s, id
}

func call(s *Server, method, path, body string, headers map[string]string) (int, map[string]any) {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r.Host = "127.0.0.1:8765"
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	out := map[string]any{}
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestUnitsRoute(t *testing.T) {
	s, id := unitsServer(t)
	path := "/api/projects/" + id + "/units"
	ui := map[string]string{"Origin": "http://127.0.0.1:8765"}

	code, got := call(s, http.MethodGet, path, "", nil)
	if code != 200 || got["revision"] != float64(0) {
		t.Fatalf("GET of an empty model: %d %v", code, got)
	}
	draft := `{"units":{"services":[{"id":"srv","n":"Server","v":"kod","ref":"main.go:29"}]},"expected_revision":0}`
	code, got = call(s, http.MethodPut, path, draft, ui)
	if proposal, _ := got["proposal"].(map[string]any); code != 200 || proposal["status"] != "pending" || got["source"] == "map" {
		t.Fatalf("PUT from the interface makes a draft of the map: %d %v", code, got)
	}
	model := `{"units":{"services":[{"id":"srv","n":"Server","v":"kod","ref":"main.go:29"}]},"expected_revision":0,"approve":true}`
	code, got = call(s, http.MethodPut, path, model, ui)
	if proposal, _ := got["proposal"].(map[string]any); code != 200 || proposal["status"] != "approved" || got["source"] != "map" {
		t.Fatalf("PUT with approve accepts the draft at once: %d %v", code, got)
	}
	code, got = call(s, http.MethodGet, path, "", nil)
	units, _ := got["units"].(map[string]any)
	if code != 200 || units == nil || len(units["services"].([]any)) != 1 {
		t.Fatalf("GET after PUT: %d %v", code, got)
	}

	// The draft made first still waits; the System view lists it and shows the model it would leave.
	code, got = call(s, http.MethodGet, path+"/drafts", "", nil)
	list, _ := got["drafts"].([]any)
	if code != 200 || len(list) != 1 {
		t.Fatalf("GET of the drafts of the System: %d %v", code, got)
	}
	draftID := list[0].(map[string]any)["id"].(string)
	code, got = call(s, http.MethodGet, path+"?draft="+draftID+"&version=1", "", nil)
	if proposal, _ := got["proposal"].(map[string]any); code != 200 || proposal["id"] != draftID || got["changes"] == nil {
		t.Fatalf("GET of the model of a draft: %d %v", code, got)
	}
	if code, _ = call(s, http.MethodGet, path+"?draft="+draftID+"&version=9", "", nil); code != 400 && code != 404 {
		t.Fatalf("GET of a version the draft does not have: %d", code)
	}
	if code, _ = call(s, http.MethodPost, path+"/drafts", "{}", ui); code != 405 {
		t.Fatalf("POST to the drafts: %d", code)
	}

	// The same writes the rest of the API refuses.
	if code, _ = call(s, http.MethodPut, path, model, nil); code != 403 {
		t.Fatalf("PUT without the interface's Origin: %d", code)
	}
	if code, _ = call(s, http.MethodPut, path, model, map[string]string{"Origin": "http://evil.example"}); code != 403 {
		t.Fatalf("PUT from another site: %d", code)
	}
	agent := map[string]string{"Origin": "http://127.0.0.1:8765", "Authorization": "Bearer x"}
	if code, _ = call(s, http.MethodPut, path, model, agent); code != 403 {
		t.Fatalf("PUT with an agent token: %d", code)
	}
	stale := strings.Replace(model, `"Server"`, `"Server of the map"`, 1)
	if code, _ = call(s, http.MethodPut, path, stale, ui); code != 409 {
		t.Fatalf("PUT with a stale revision: %d", code)
	}
	if code, _ = call(s, http.MethodPost, path, model, ui); code != 405 {
		t.Fatalf("POST to the model: %d", code)
	}
	if code, _ = call(s, http.MethodPut, "/api/state", model, ui); code != 501 {
		t.Fatalf("PUT to another route: %d", code)
	}
	if code, _ = call(s, http.MethodGet, "/api/projects/no-such/units", "", nil); code != 400 && code != 404 {
		t.Fatalf("GET of a missing project: %d", code)
	}
	if _, err := os.Stat(filepath.Join(s.State, "map.sqlite3")); err != nil {
		t.Fatal(err)
	}
}
