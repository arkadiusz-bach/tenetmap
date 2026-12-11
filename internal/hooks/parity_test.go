package hooks

// The parity test runs one script with this package and compares the answers with testdata/expected.txt, which agent_hooks.py recorded (see paritytest).

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

func call(ctx context.Context, fn string, a jsonval.Dict) (any, error) {
	arg := a.Value
	project, _ := arg("project_id").(string)
	text := func(key string) string { s, _ := arg(key).(string); return s }
	member, _ := arg("member").(jsonval.Dict)
	switch fn {
	case "agent_hooks.session_start":
		return SessionStart(ctx, project, arg("payload"), text("client"), text("base_url"), member)
	case "agent_hooks.prompt":
		return Prompt(ctx, project, arg("payload"), text("client"), text("base_url"), arg("relevant"), member)
	case "agent_hooks.stop":
		return Stop(ctx, project, arg("payload"), text("client"), member)
	case "agent_hooks.sessions":
		limit := 20
		if n, ok := jsonval.Int(arg("limit")); ok {
			limit = int(n)
		}
		return Sessions(ctx, project, limit)
	case "agent_hooks.mentions_markdown":
		return MentionsMarkdown(ctx, project, text("since"))
	case "store.map_data":
		return store.MapData(ctx, project)
	case "store.propose":
		return store.Propose(ctx, arg("project_id"), arg("base_revision"), arg("operations"), arg("author"), arg("reason"),
			store.ProposeArgs{})
	case "store.decide":
		return store.Decide(ctx, arg("id"), arg("version"), arg("action"), arg("reviewer"), "", true)
	case "team.set_owner":
		return team.SetOwner(ctx, arg("name"))
	case "team.add_member":
		m, token, err := team.AddMember(ctx, arg("kind"), arg("name"), arg("guardian"), arg("environment"), arg("project_id"))
		var t any
		if token != "" {
			t = token
		}
		return []any{m, t}, err
	case "team.authenticate":
		return team.Authenticate(ctx, text("token"))
	case "team.add_comment":
		return team.AddComment(ctx, project, arg("task_id"), arg("actor"), arg("comment"), "progress", nil, nil)
	case "team.add_task":
		values := ojson.NewObject()
		values.Set("owner", arg("owner"))
		return team.AddTask(ctx, project, arg("actor"), arg("label"), arg("anchors"), nil, values)
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

func TestHooksParity(t *testing.T) {
	stepClock(t)
	defer store.Close()
	paritytest.Run(t, "testdata/steps.json", call)
}

// stepClock gives each write a time one millisecond after the one before, so the recorded order of the entries of
// the same moment does not hang on the speed of the machine (TEN-150).
func stepClock(t *testing.T) {
	at := time.Now().UTC()
	var mu sync.Mutex
	store.Clock = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		at = at.Add(time.Millisecond)
		return at
	}
	t.Cleanup(func() { store.Clock = time.Now })
}
