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
	return callIn(context.Background(), s, method, path, body, headers)
}

// callIn is call with the context of the request: it ends when the client closes the connection.
func callIn(ctx context.Context, s *Server, method, path, body string, headers map[string]string) (int, map[string]any) {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r = r.WithContext(ctx)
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
	draft := `{"units":{"services":[{"id":"srv","n":"Server","v":"kod","ref":"main.go:29"}]},"expected_revision":0,"task_id":"t-retry"}`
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

// The owner changes single elements of the System by hand: the form of the element panel sends the operations of
// the tool propose_unit_change, the server makes a draft of the map, and after the owner approves it the System and
// the history of the element show the change.
func TestUnitChangeRoute(t *testing.T) {
	s, id := unitsServer(t)
	units := "/api/projects/" + id + "/units"
	path := units + "/change"
	ui := map[string]string{"Origin": "http://127.0.0.1:8765"}
	model := `{"units":{"services":[{"id":"srv","n":"Server","k":"usluga","v":"kod","ref":"main.go:29","procs":[{"id":"run","n":"process",` +
		`"threads":[{"id":"main","n":"Main","f":["srv-start"]}]}]}],"functions":[{"id":"srv-start","svc":"srv","th":"main","n":"Start",` +
		`"entry":"main()","v":"kod","goal":"Ready for requests.","steps":[{"n":"Read the settings","d":"Reads the flags.","v":"kod"},` +
		`{"n":"Listen","d":"Opens the port.","v":"kod"}]}]},"expected_revision":0,"approve":true}`
	code, got := call(s, http.MethodPut, units, model, ui)
	if code != 200 || got["source"] != "map" {
		t.Fatalf("the model to change: %d %v", code, got)
	}
	revision := got["revision"]

	change := func(operations string, at any) string {
		rev, _ := json.Marshal(at)
		return `{"expected_revision":` + string(rev) + `,"reason":"Fix the description by hand","task_id":"t-retry","operations":` + operations + `}`
	}
	ops := `[{"op":"update","address":"k-srv-start-1","values":{"d":"Reads the flags and the environment."}},` +
		`{"op":"update","address":"f-srv-start","values":{"entry":"main() in cmd/tenetmap-server","life":"building"}}]`

	// Only the local map interface writes: no Origin, another site and an agent token are refused, GET is no write.
	if code, _ = call(s, http.MethodPost, path, change(ops, revision), nil); code != 403 {
		t.Fatalf("a change without the interface's Origin: %d", code)
	}
	if code, _ = call(s, http.MethodPost, path, change(ops, revision), map[string]string{"Origin": "http://evil.example"}); code != 403 {
		t.Fatalf("a change from another site: %d", code)
	}
	agent := map[string]string{"Origin": "http://127.0.0.1:8765", "Authorization": "Bearer x"}
	if code, _ = call(s, http.MethodPost, path, change(ops, revision), agent); code != 403 {
		t.Fatalf("a change with an agent token: %d", code)
	}
	if code, _ = call(s, http.MethodGet, path, "", nil); code != 405 {
		t.Fatalf("GET of the change route: %d", code)
	}
	// What the tool refuses, the route refuses the same way.
	if code, got = call(s, http.MethodPost, path, `{"reason":"x","operations":`+ops+`}`, ui); code != 400 || !strings.Contains(got["error"].(string), "expected_revision") {
		t.Fatalf("a change without the revision it was read at: %d %v", code, got)
	}
	missing := `[{"op":"update","address":"k-srv-start-9","values":{"d":"x"}}]`
	if code, got = call(s, http.MethodPost, path, change(missing, revision), ui); code != 404 && code != 400 {
		t.Fatalf("a change of an element the model does not have: %d %v", code, got)
	}
	state := `[{"op":"update","address":"f-srv-start","values":{"life":"abandoned"}}]`
	if code, got = call(s, http.MethodPost, path, change(state, revision), ui); code != 400 || !strings.Contains(got["error"].(string), "f-srv-start") {
		t.Fatalf("a life state outside the list: %d %v", code, got)
	}

	// The change is a draft of the map from the interface: it waits, and the System stays as it was.
	code, got = call(s, http.MethodPost, path, change(ops, revision), ui)
	proposal, _ := got["proposal"].(map[string]any)
	if code != 200 || proposal["status"] != "pending" || proposal["id"] == nil {
		t.Fatalf("a change from the interface makes a draft: %d %v", code, got)
	}
	changed := map[string]string{}
	for _, row := range got["changed"].([]any) {
		r := row.(map[string]any)
		fields, _ := json.Marshal(r["fields"])
		changed[r["address"].(string)] = r["change"].(string) + " " + string(fields)
	}
	if len(changed) != 2 || !strings.Contains(changed["k-srv-start-1"], `"description"`) ||
		!strings.Contains(changed["f-srv-start"], `"unit.entry"`) || !strings.Contains(changed["f-srv-start"], `"unit.life"`) {
		t.Fatalf("what the draft changes: %v", changed)
	}
	stepOf := func(got map[string]any) (step, function map[string]any) {
		function = got["units"].(map[string]any)["functions"].([]any)[0].(map[string]any)
		return function["steps"].([]any)[0].(map[string]any), function
	}
	_, got = call(s, http.MethodGet, units, "", nil)
	if step, function := stepOf(got); step["d"] != "Reads the flags." || function["entry"] != "main()" || got["revision"] != revision {
		t.Fatalf("the System before the decision: %v %v", step, function)
	}
	draft := `{"id":"` + proposal["id"].(string) + `","version":1,"action":"approve"}`
	if code, got = call(s, http.MethodPost, "/api/decision", draft, ui); code != 200 {
		t.Fatalf("the owner approves the draft: %d %v", code, got)
	}
	_, got = call(s, http.MethodGet, units, "", nil)
	step, function := stepOf(got)
	if step["d"] != "Reads the flags and the environment." || function["entry"] != "main() in cmd/tenetmap-server" || function["life"] != "building" {
		t.Fatalf("the System after the decision: %v %v", step, function)
	}
	// The history of the element tells about the change.
	code, got = call(s, http.MethodGet, units+"/history?address=k-srv-start-1", "", nil)
	history, _ := json.Marshal(got)
	if code != 200 || !strings.Contains(string(history), "Fix the description by hand") {
		t.Fatalf("the history of the step: %d %s", code, history)
	}
	// A second change written for the old revision meets the approved one: the element moved under it.
	again := `[{"op":"update","address":"k-srv-start-1","values":{"d":"Reads the flags only."}}]`
	if code, got = call(s, http.MethodPost, path, change(again, revision), ui); code != 409 || !strings.Contains(got["error"].(string), "k-srv-start-1") {
		t.Fatalf("a change of an element that changed since it was read: %d %v", code, got)
	}
	// Another element of the same function was not touched, so the old revision still serves it.
	other := `[{"op":"update","address":"k-srv-start-2","values":{"d":"Opens the port and waits."}}]`
	if code, got = call(s, http.MethodPost, path, change(other, revision), ui); code != 200 {
		t.Fatalf("a change of an untouched element at the old revision: %d %v", code, got)
	}
}
