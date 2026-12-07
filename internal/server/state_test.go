package server

import (
	"net/http"
	"testing"
)

// The state names no project of its own choice. Without a project in the request the answer lists the projects and
// holds none: the app opens the first of the list, so a project that was deleted (once the sample "orders") is never
// asked for by a fixed name.
func TestTheStateWithoutAProjectHoldsNoProject(t *testing.T) {
	s, id := unitsServer(t)

	code, got := call(s, http.MethodGet, "/api/state", "", nil)
	if code != 200 {
		t.Fatalf("the state without a project: %d %v", code, got)
	}
	if got["project"] != nil || got["requested_id"] != "" {
		t.Fatalf("the state without a project chose one: project %v, requested_id %v", got["project"], got["requested_id"])
	}
	projects, _ := got["projects"].([]any)
	first, _ := projects[0].(map[string]any)
	if len(projects) == 0 || first["id"] != id {
		t.Fatalf("the state without a project lists the projects, the first one first: %v", got["projects"])
	}

	code, got = call(s, http.MethodGet, "/api/state?project="+id, "", nil)
	project, _ := got["project"].(map[string]any)
	if code != 200 || project["id"] != id || got["requested_id"] != id {
		t.Fatalf("the state of a named project: %d project %v, requested_id %v", code, project["id"], got["requested_id"])
	}
}
