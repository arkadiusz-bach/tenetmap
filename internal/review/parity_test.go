package review

// The parity test runs one script with this package and compares the answers with testdata/expected.txt, which agent_review.py recorded (see paritytest).

import (
	"context"
	"fmt"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

func call(ctx context.Context, fn string, a py.Dict) (any, error) {
	arg := a.Value
	project, _ := arg("project_id").(string)
	text := func(key string) string { s, _ := arg(key).(string); return s }
	switch fn {
	case "agent_review.queue":
		return QueueFor(ctx, project, text("actor"), arg("stage"), text("scope"))
	case "agent_review.brief":
		return Brief(ctx, project, arg("task_id"), arg("actor"), arg("stage"))
	case "agent_review.submit":
		return Submit(ctx, project, arg("task_id"), arg("actor"), arg("stage"), arg("verdict"), arg("summary"),
			arg("findings"))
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
		return team.MoveTask(ctx, project, arg("task_id"), arg("actor"), arg("status"), arg("before"), "",
			arg("duplicate_of"), arg("expected_updated_at"))
	case "team.get_task":
		return team.GetTask(ctx, project, arg("task_id"), team.TaskRead{})
	case "store.map_data":
		return store.MapData(ctx, project)
	case "store.claim_task":
		return store.ClaimTask(ctx, project, arg("task_id"), arg("actor"))
	case "store.record_result":
		return store.RecordResult(ctx, project, arg("task_id"), arg("actor"), arg("result"), arg("request_id"),
			arg("rules_revision"), arg("code"))
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

func TestReviewParity(t *testing.T) {
	defer store.Close()
	paritytest.Run(t, "testdata/steps.json", call)
}
