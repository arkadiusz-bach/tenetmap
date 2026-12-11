package server

// The owner's artifacts and code anchors, like notes and pages, belong to a project of the map: written for any other
// project they would never be shown anywhere.

import (
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func artifact(pairs ...any) jsonval.Dict {
	return jsonval.NewDict(append([]any{"slug", "report", "kind", "markdown", "title", "Report", "summary", "What we found.",
		"content", jsonval.NewDict("markdown", "# Found")}, pairs...)...)
}

func anchor(pairs ...any) jsonval.Dict {
	return jsonval.NewDict(append([]any{"targetType", "element", "targetId", "payment", "path", "internal/pay.go"},
		pairs...)...)
}

func TestOwnerArtifactsAndAnchorsNeedAProjectOfTheMap(t *testing.T) {
	c := newOwnerClient(t)
	for _, tc := range []struct {
		path string
		body jsonval.Dict
	}{
		{"/api/atlas/artifacts", artifact("projectId", "ghost")},
		{"/api/atlas/artifacts", artifact("projectId", "  ghost ")},
		// encoding/json takes the key in any letter case, the last one of several, so these name the project too.
		{"/api/atlas/artifacts", artifact("ProjectId", "ghost")},
		{"/api/atlas/artifacts", artifact("projectId", "", "PROJECTID", "ghost")},
		{"/api/atlas/anchors", anchor("projectId", "ghost")},
		{"/api/atlas/anchors", anchor("projectId", "ghost\t")},
		{"/api/atlas/anchors", anchor("projectID", "ghost")},
		{"/api/atlas/anchors", anchor("projectId", " ", "Projectid", "ghost")},
		{"/api/atlas/memories", jsonval.NewDict("ProjectId", "ghost", "scope", "long_term", "title", "T", "content", "C")},
	} {
		status, value := c.do("POST", tc.path, tc.body)
		if status != 404 || !strings.Contains(ojson.Dumps(value, -1), "Project ghost not found.") {
			t.Errorf("POST %s %s: expected 404 Project ghost not found., got %d %v", tc.path, ojson.DumpsCompact(tc.body),
				status, value)
		}
	}
	// An empty or blank project is refused by the route itself, as is a key the decoder does not take for projectId.
	for _, tc := range []struct {
		path string
		body jsonval.Dict
	}{
		{"/api/atlas/artifacts", artifact("projectId", "")},
		{"/api/atlas/artifacts", artifact("projectId", "   ")},
		{"/api/atlas/artifacts", artifact()},
		{"/api/atlas/artifacts", artifact("projectıd", "ghost")},
		{"/api/atlas/artifacts", artifact("projectId", "ghost", "PROJECTID", " ")},
		{"/api/atlas/anchors", anchor("projectId", "")},
		{"/api/atlas/anchors", anchor("projectId", " \n ")},
		{"/api/atlas/anchors", anchor()},
	} {
		if status, value := c.do("POST", tc.path, tc.body); status != 400 {
			t.Errorf("POST %s %s: expected 400, got %d %v", tc.path, ojson.DumpsCompact(tc.body), status, value)
		}
	}
	for _, path := range []string{"/api/atlas/artifacts?project=ghost", "/api/atlas/anchors?project=ghost",
		"/api/atlas/artifacts?project=", "/api/atlas/anchors?project=+"} {
		if status, value := c.do("GET", path, nil); status == 200 && len(value.([]any)) != 0 {
			t.Errorf("GET %s: a refused write was kept: %v", path, value)
		}
	}

	// A project of the map takes them, its padded name too, and keeps them under its own ID.
	saved := c.ok("POST", "/api/atlas/artifacts", artifact("projectId", " orders ")).(jsonval.Dict)
	pinned := c.ok("POST", "/api/atlas/anchors", anchor("projectId", "orders")).(jsonval.Dict)
	if saved.Value("projectId") != "orders" || pinned.Value("projectId") != "orders" {
		t.Fatalf("expected both kept for orders, got %v and %v", saved, pinned)
	}
	if list := c.ok("GET", "/api/atlas/artifacts?project=orders", nil).([]any); len(list) != 1 {
		t.Fatalf("expected the artifact of orders, got %v", list)
	}
}
