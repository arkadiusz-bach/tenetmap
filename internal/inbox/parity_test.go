package inbox

// The parity test runs one script with the Go packages and compares the answers with testdata/expected.txt, which inbox.py, agent_inbox.py and project_settings.py recorded
// (see paritytest).

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

func call(ctx context.Context, fn string, a jsonval.Dict) (any, error) {
	arg := a.Value
	project, _ := arg("project_id").(string)
	text := func(key string) string { s, _ := arg(key).(string); return s }
	switch fn {
	case "inbox.waiting":
		return Waiting(ctx, text("owner"))
	case "agent_inbox.inbox":
		return Agent(ctx, project, text("name"))
	case "agent_inbox.markdown":
		items, _ := arg("items").([]any)
		return AgentMarkdown(items, text("name"), text("intro")), nil
	case "project_settings.view":
		return settings.View(ctx, arg("project_id"))
	case "project_settings.repos":
		return settings.Repos(ctx, project)
	case "project_settings.save":
		data, _ := arg("data").(jsonval.Dict)
		return settings.Save(ctx, arg("project_id"), data)
	case "project_settings.forget":
		return nil, settings.Forget(ctx, project)
	case "project_settings.repo_name":
		return settings.RepoName(arg("value")), nil
	case "team.set_owner":
		return team.SetOwner(ctx, arg("name"))
	case "team.add_member":
		member, token, err := team.AddMember(ctx, arg("kind"), arg("name"), arg("guardian"), arg("environment"),
			arg("project_id"))
		var t any
		if token != "" {
			t = token
		}
		return []any{member, t}, err
	case "team.add_task":
		values := ojson.NewObject()
		for _, k := range a.Keys() {
			switch k {
			case "project_id", "actor", "label", "anchors", "before":
			default:
				values.Set(k, a.Value(k))
			}
		}
		return team.AddTask(ctx, project, arg("actor"), arg("label"), arg("anchors"), arg("before"), values)
	case "team.move_task":
		return team.MoveTask(ctx, project, arg("task_id"), arg("actor"), arg("status"), arg("before"), arg("feedback"),
			arg("duplicate_of"), arg("expected_updated_at"))
	case "team.edit_task":
		return team.EditTask(ctx, project, arg("task_id"), arg("actor"), arg("values"), arg("expected_updated_at"))
	case "team.propose_task_change":
		return team.ProposeTaskChange(ctx, project, arg("task_id"), arg("actor"), arg("values"), arg("reason"))
	case "team.ask_owner":
		return team.AskOwner(ctx, project, arg("actor"), arg("question"), arg("request_id"), team.Question{
			ElementID: arg("element_id"), TaskID: arg("task_id"), Options: arg("options"), Context: arg("context")})
	case "team.add_comment":
		kind := arg("kind")
		if kind == nil {
			kind = "progress"
		}
		return team.AddComment(ctx, project, arg("task_id"), arg("actor"), arg("comment"), kind, arg("minutes"),
			arg("reply_to"))
	case "store.map_data":
		return store.MapData(ctx, project)
	case "store.propose":
		return store.Propose(ctx, arg("project_id"), arg("base_revision"), arg("operations"), arg("author"), arg("reason"),
			store.ProposeArgs{})
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

func TestInboxAndSettingsParity(t *testing.T) {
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
