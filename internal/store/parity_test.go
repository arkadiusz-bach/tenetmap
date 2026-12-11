package store

// The parity test runs one script of store calls with this package and compares the answers with testdata/expected.txt, which store.py recorded (see paritytest).

import (
	"context"
	"fmt"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
)

func arg(a jsonval.Dict, key string) any { return a.Value(key) }

func str(a jsonval.Dict, key string) string { return jsonval.Str(a.Value(key)) }

func rulesQuery(a jsonval.Dict) RulesQuery {
	return RulesQuery{IDs: arg(a, "ids"), SinceRevision: arg(a, "since_revision"), Query: arg(a, "query"),
		Full: jsonval.Truthy(arg(a, "full"))}
}

func checkArgs(a jsonval.Dict) CheckArgs {
	return CheckArgs{ElementIDs: arg(a, "element_ids"), Limit: arg(a, "limit"), MinScore: arg(a, "min_score"),
		MinTerms: arg(a, "min_terms")}
}

func limitOf(a jsonval.Dict) int {
	if v, ok := jsonval.Int(arg(a, "limit")); ok {
		return int(v)
	}
	return 0
}

func call(ctx context.Context, fn string, a jsonval.Dict) (any, error) {
	switch fn {
	case "projects":
		rows, err := Projects(ctx)
		out := []any{}
		for _, r := range rows {
			out = append(out, r)
		}
		return out, err
	case "map_data":
		return MapData(ctx, str(a, "project_id"))
	case "list_project_diagrams":
		return ListProjectDiagrams(ctx, str(a, "project_id"))
	case "ui_snapshot":
		since, has := a.Get("since")
		text, isString := since.(string)
		if !isString {
			text = "\x00" // str(generation) never equals a value that is not a string
		}
		return UISnapshot(ctx, str(a, "project_id"), text, has && since != nil)
	case "delete_project":
		return DeleteProject(ctx, arg(a, "project_id"), arg(a, "expected_revision"), arg(a, "confirmed_name"))
	case "propose":
		return Propose(ctx, arg(a, "project_id"), arg(a, "base_revision"), arg(a, "operations"), arg(a, "author"),
			arg(a, "reason"), ProposeArgs{ProposalID: arg(a, "proposal_id"), ExpectedVersion: arg(a, "expected_version"),
				ProjectName: arg(a, "project_name"), UI: jsonval.Truthy(arg(a, "ui"))})
	case "decide":
		confirm := true
		if v, ok := a.Get("confirm_rules"); ok {
			confirm = jsonval.Truthy(v)
		}
		feedback, ok := a.Get("feedback")
		if !ok {
			feedback = ""
		}
		return Decide(ctx, arg(a, "id"), arg(a, "version"), arg(a, "action"), arg(a, "reviewer"), feedback, confirm)
	case "proposal":
		return Proposal(ctx, arg(a, "id"), arg(a, "version"), jsonval.Truthy(arg(a, "include_diagram")))
	case "proposals":
		return Proposals(ctx, arg(a, "project_id"))
	case "get_element_context":
		return ElementContext(ctx, str(a, "project_id"), arg(a, "element_id"))
	case "project_rules":
		return ProjectRules(ctx, str(a, "project_id"), rulesQuery(a))
	case "rules_markdown":
		r := a.Value("rules").(jsonval.Dict)
		rules, err := ProjectRules(ctx, str(r, "project_id"), rulesQuery(r))
		if err != nil {
			return nil, err
		}
		return RulesMarkdown(ctx, rules, jsonval.Str(getOr(a, "base_url", "")), limitOf(a)), nil
	case "check_change":
		return CheckChange(ctx, str(a, "project_id"), arg(a, "description"), checkArgs(a))
	case "check_markdown":
		c := a.Value("check").(jsonval.Dict)
		result, err := CheckChange(ctx, str(c, "project_id"), arg(c, "description"), checkArgs(c))
		if err != nil {
			return nil, err
		}
		return CheckMarkdown(ctx, result, jsonval.Str(getOr(a, "base_url", "")), limitOf(a)), nil
	case "get_submap":
		return Submap(ctx, str(a, "project_id"), arg(a, "parent_id"))
	case "list_work":
		return ListWork(ctx, str(a, "project_id"), arg(a, "status"), arg(a, "owner"))
	case "create_task":
		return CreateTask(ctx, str(a, "project_id"), arg(a, "task_id"), arg(a, "label"), arg(a, "author"), NewTask{
			Depends: arg(a, "depends"), Anchors: arg(a, "anchors"), Description: arg(a, "description"),
			Criteria: arg(a, "criteria"), Owner: arg(a, "owner"), Reviewer: arg(a, "reviewer"),
			Priority: arg(a, "priority"), Labels: arg(a, "labels"), Checklist: arg(a, "checklist"),
			Start: arg(a, "start"), Due: arg(a, "due")})
	case "claim_task":
		return ClaimTask(ctx, str(a, "project_id"), arg(a, "task_id"), arg(a, "actor"))
	case "update_task":
		return UpdateTask(ctx, str(a, "project_id"), arg(a, "task_id"), arg(a, "actor"), arg(a, "status"), arg(a, "note"))
	case "comment_task":
		return CommentTask(ctx, str(a, "project_id"), arg(a, "task_id"), arg(a, "actor"), arg(a, "comment"), Comment{
			Kind: arg(a, "kind"), Minutes: arg(a, "minutes"), ReplyTo: arg(a, "reply_to"), Mentions: StrList(arg(a, "mentions"))})
	case "record_result":
		return RecordResult(ctx, str(a, "project_id"), arg(a, "task_id"), arg(a, "actor"), arg(a, "result"),
			arg(a, "request_id"), arg(a, "rules_revision"), arg(a, "code"))
	case "task_queue":
		data, err := MapData(ctx, str(a, "project_id"))
		if err != nil {
			return nil, err
		}
		return TaskQueue(List(data, "tasks")), nil
	case "pull_ref":
		repo, number, ok := PullRefOf(arg(a, "value"))
		if !ok {
			return nil, nil
		}
		return []any{repo, number}, nil
	case "task_pulls":
		return TaskPulls(ctx, arg(a, "values"))
	case "task_labels":
		return TaskLabels(ctx, arg(a, "values"))
	case "task_checklist":
		items, err := TaskChecklist(ctx, arg(a, "items"))
		for _, item := range Dicts(items) {
			item.Set("id", "ID")
		}
		return items, err
	case "code":
		c, err := Code(ctx, arg(a, "value"))
		if c == nil {
			return nil, err
		}
		return c, err
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

func TestStoreParity(t *testing.T) {
	defer Close()
	paritytest.Run(t, "testdata/steps.json", call)
}
