package server

// The owner's memory create names the fields it misses in the reader's language.

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func TestAMemoryWithoutItsFieldsIsRefusedInTheReadersLanguage(t *testing.T) {
	c := newOwnerClient(t)
	post := func(lang string, body jsonval.Dict) (int, string) {
		t.Helper()
		req := httptest.NewRequest("POST", "http://127.0.0.1:8899/api/atlas/memories", strings.NewReader(ojson.Dumps(body, -1)))
		req.Host = "127.0.0.1:8899"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://127.0.0.1:8899")
		req.Header.Set("Accept-Language", lang)
		rec := httptest.NewRecorder()
		c.s.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	for _, tc := range []struct {
		body   jsonval.Dict
		en, pl string
	}{
		{jsonval.NewDict("projectId", "orders", "scope", "long_term", "title", " ", "content", ""),
			"Missing fields of the memory: title, content.", "Brak pól notatki: title, content."},
		{jsonval.NewDict("scope", "long_term", "title", "Kept", "content", "Kept."),
			"Missing fields of the memory: projectId.", "Brak pól notatki: projectId."},
		{jsonval.NewDict("projectId", "orders", "scope", "long_term", "title", "Kept"),
			"Missing fields of the memory: content.", "Brak pól notatki: content."},
		{jsonval.NewDict(), "Missing fields of the memory: projectId, title, content.",
			"Brak pól notatki: projectId, title, content."},
	} {
		for lang, want := range map[string]string{"en": tc.en, "pl": tc.pl} {
			status, body := post(lang, tc.body)
			if status != 400 || body != ojson.Dumps(jsonval.NewDict("error", want), -1) {
				t.Errorf("%s %s: expected 400 %q, got %d %s", lang, ojson.DumpsCompact(tc.body), want, status, body)
			}
		}
	}
	if list := c.ok("GET", "/api/atlas/memories?project=orders&status=all", nil).([]any); len(list) != 0 {
		t.Fatalf("a refused memory was kept: %v", list)
	}
}
