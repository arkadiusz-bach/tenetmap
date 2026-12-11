package team

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// Mentions of the same time come newer first: the later entry of the history leads (TEN-150).
func TestNewestFirstPutsTheLaterOfTheSameTimeFirst(t *testing.T) {
	entry := func(id, time string) any { return jsonval.NewDict("comment_id", id, "time", time) }
	items := []any{ // as the history gives them, oldest first
		entry("c1", "2026-12-11T10:00:00.000+00:00"),
		entry("c2", "2026-12-11T10:00:00.001+00:00"),
		entry("c3", "2026-12-11T10:00:00.001+00:00"),
		entry("c4", "2026-12-11T10:00:00.001+00:00"),
		entry("c5", "2026-12-11T10:00:00.002+00:00"),
	}
	newestFirst(items)
	got := ""
	for _, it := range items {
		got += jsonval.Str(it.(jsonval.Dict).Value("comment_id")) + " "
	}
	if want := "c5 c4 c3 c2 c1 "; got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
}
