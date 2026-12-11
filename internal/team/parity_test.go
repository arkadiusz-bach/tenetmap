package team

// The parity test runs one script of team calls with this package and compares the answers with testdata/expected.txt, which team.py recorded (see paritytest).

import (
	"context"
	"fmt"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func pair(member jsonval.Dict, token string, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	var t any
	if token != "" {
		t = token
	}
	return jsonval.NewDict("member", member, "token", t), nil
}

func or(a jsonval.Dict, key string, def any) any {
	if v, ok := a.Get(key); ok {
		return v
	}
	return def
}

func call(ctx context.Context, fn string, a jsonval.Dict) (any, error) {
	arg := a.Value
	project, _ := arg("project_id").(string)
	switch fn {
	case "members":
		return Members(ctx)
	case "owner_name":
		return OwnerName(ctx)
	case "set_owner":
		return SetOwner(ctx, arg("name"))
	case "add_member":
		return pair(AddMember(ctx, arg("kind"), arg("name"), arg("guardian"), arg("environment"), arg("project_id")))
	case "issue_token":
		return pair(IssueToken(ctx, arg("member_id")))
	case "connection":
		s, _ := arg("token").(string)
		return Connection(ctx, s)
	case "authenticate":
		s, _ := arg("token").(string)
		return Authenticate(ctx, s)
	case "revoke_member":
		return RevokeMember(ctx, arg("member_id"))
	case "restore_member":
		return RestoreMember(ctx, arg("member_id"))
	case "register_builtin":
		return nil, RegisterBuiltin(ctx, jsonval.Str(arg("key")), jsonval.Str(arg("name")), jsonval.Str(arg("token")), jsonval.Truthy(arg("internal")))
	case "member_name":
		kind, _ := arg("kind").(string)
		return MemberName(ctx, arg("name"), kind)
	case "set_board":
		return SetBoard(ctx, project, arg("actor"), arg("wip"), arg("wip_per_owner"))
	case "add_task":
		values := ojson.NewObject()
		for _, k := range a.Keys() {
			switch k {
			case "project_id", "actor", "label", "anchors", "before":
			default:
				values.Set(k, a.Value(k))
			}
		}
		return AddTask(ctx, project, arg("actor"), arg("label"), arg("anchors"), arg("before"), values)
	case "edit_task":
		return EditTask(ctx, project, arg("task_id"), arg("actor"), arg("values"), arg("expected_updated_at"))
	case "move_task":
		return MoveTask(ctx, project, arg("task_id"), arg("actor"), arg("status"), arg("before"), or(a, "feedback", ""),
			arg("duplicate_of"), arg("expected_updated_at"))
	case "review_task":
		return ReviewTask(ctx, project, arg("task_id"), arg("actor"), arg("decision"), or(a, "feedback", ""),
			arg("expected_updated_at"))
	case "delete_task":
		return DeleteTask(ctx, project, arg("task_id"), arg("actor"), arg("expected_updated_at"))
	case "restore_task":
		return RestoreTask(ctx, project, arg("task_id"), arg("actor"))
	case "propose_task_change":
		return ProposeTaskChange(ctx, project, arg("task_id"), arg("actor"), arg("values"), or(a, "reason", ""))
	case "decide_task_change":
		return DecideTaskChange(ctx, project, arg("task_id"), arg("proposal_id"), arg("actor"), jsonval.Truthy(arg("accept")),
			or(a, "note", ""))
	case "link_pull":
		return LinkPull(ctx, project, arg("task_id"), arg("actor"), arg("pull_request"))
	case "add_comment":
		return AddComment(ctx, project, arg("task_id"), arg("actor"), arg("comment"), or(a, "kind", "progress"),
			arg("minutes"), arg("reply_to"))
	case "edit_comment":
		return EditComment(ctx, project, arg("task_id"), arg("comment_id"), arg("actor"), arg("comment"))
	case "delete_comment":
		return DeleteComment(ctx, project, arg("task_id"), arg("comment_id"), arg("actor"))
	case "list_mentions":
		scope, _ := arg("scope").(string)
		return ListMentions(ctx, project, jsonval.Str(arg("name")), jsonval.Truthy(or(a, "open_only", true)), scope)
	case "open_agent_mentions":
		return OpenAgentMentions(ctx, project)
	case "ack_mention":
		return AckMention(ctx, project, arg("task_id"), arg("comment_id"), arg("actor"), or(a, "state", "seen"))
	case "check_item":
		return CheckItem(ctx, project, arg("task_id"), arg("actor"), arg("item_id"), arg("done"), jsonval.Truthy(arg("owner")))
	case "get_task":
		return GetTask(ctx, project, arg("task_id"))
	case "ask_owner":
		return AskOwner(ctx, project, arg("actor"), arg("question"), arg("request_id"), Question{
			ElementID: arg("element_id"), TaskID: arg("task_id"), Options: arg("options"), Context: arg("context")})
	case "list_questions":
		return ListQuestions(ctx, project, arg("status"), arg("asked_by"), arg("element_id"), arg("task_id"))
	case "get_question":
		return GetQuestion(ctx, project, arg("question_id"))
	case "answer_question":
		return AnswerQuestion(ctx, project, arg("question_id"), arg("actor"), arg("decision"), or(a, "text", ""))
	case "draft_rule":
		return DraftRule(ctx, project, arg("question_id"), arg("actor"), arg("text"))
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

func TestTeamParity(t *testing.T) {
	defer store.Close()
	paritytest.Run(t, "testdata/steps.json", call)
}
