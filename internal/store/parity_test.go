package store

// The parity test runs one script of store calls with store.py and with this package, each on its own new
// database, and requires the same results and errors, step by step. It needs python3 and the Python sources at the
// root of the repository; without them it is skipped.

import (
	"context"
	"errors"
	"fmt"
	"os"
	osexec "os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

func repoRoot(t *testing.T) string {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "store.py")); err != nil {
		t.Skip("store.py not found")
	}
	if _, err := osexec.LookPath("python3"); err != nil {
		t.Skip("python3 not found")
	}
	return root
}

func resolve(v any, results []py.Dict) any {
	switch x := v.(type) {
	case py.Dict:
		if x.Len() == 1 && Has(x, "$ref") {
			path := x.Value("$ref").([]any)
			step, _ := py.Int(path[0])
			var item any = results[step].Value("ok")
			for _, key := range path[1:] {
				switch k := key.(type) {
				case string:
					d, _ := item.(py.Dict)
					item = Get(d, k)
				default:
					i, _ := py.Int(k)
					list, _ := item.([]any)
					if len(list) == 0 {
						return nil
					}
					if i < 0 {
						i += int64(len(list))
					}
					item = list[i]
				}
			}
			return item
		}
		out := ojson.NewObject()
		for _, k := range x.Keys() {
			out.Set(k, resolve(x.Value(k), results))
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = resolve(y, results)
		}
		return out
	}
	return v
}

func arg(a py.Dict, key string) any { return a.Value(key) }

func str(a py.Dict, key string) string { return py.Str(a.Value(key)) }

func rulesQuery(a py.Dict) RulesQuery {
	return RulesQuery{IDs: arg(a, "ids"), SinceRevision: arg(a, "since_revision"), Query: arg(a, "query"),
		Full: py.Truthy(arg(a, "full"))}
}

func checkArgs(a py.Dict) CheckArgs {
	return CheckArgs{ElementIDs: arg(a, "element_ids"), Limit: arg(a, "limit"), MinScore: arg(a, "min_score"),
		MinTerms: arg(a, "min_terms")}
}

func limitOf(a py.Dict) int {
	if v, ok := py.Int(arg(a, "limit")); ok {
		return int(v)
	}
	return 0
}

func call(ctx context.Context, fn string, a py.Dict) (any, error) {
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
				ProjectName: arg(a, "project_name"), UI: py.Truthy(arg(a, "ui"))})
	case "decide":
		confirm := true
		if v, ok := a.Get("confirm_rules"); ok {
			confirm = py.Truthy(v)
		}
		feedback, ok := a.Get("feedback")
		if !ok {
			feedback = ""
		}
		return Decide(ctx, arg(a, "id"), arg(a, "version"), arg(a, "action"), arg(a, "reviewer"), feedback, confirm)
	case "proposal":
		return Proposal(ctx, arg(a, "id"), arg(a, "version"), py.Truthy(arg(a, "include_diagram")))
	case "proposals":
		return Proposals(ctx, arg(a, "project_id"))
	case "get_element_context":
		return ElementContext(ctx, str(a, "project_id"), arg(a, "element_id"))
	case "project_rules":
		return ProjectRules(ctx, str(a, "project_id"), rulesQuery(a))
	case "rules_markdown":
		r := a.Value("rules").(py.Dict)
		rules, err := ProjectRules(ctx, str(r, "project_id"), rulesQuery(r))
		if err != nil {
			return nil, err
		}
		return RulesMarkdown(ctx, rules, py.Str(getOr(a, "base_url", "")), limitOf(a)), nil
	case "check_change":
		return CheckChange(ctx, str(a, "project_id"), arg(a, "description"), checkArgs(a))
	case "check_markdown":
		c := a.Value("check").(py.Dict)
		result, err := CheckChange(ctx, str(c, "project_id"), arg(c, "description"), checkArgs(c))
		if err != nil {
			return nil, err
		}
		return CheckMarkdown(ctx, result, py.Str(getOr(a, "base_url", "")), limitOf(a)), nil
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

func kindName(err error) string {
	var e *apperr.Error
	if !errors.As(err, &e) {
		return "go:" + err.Error()
	}
	return map[apperr.Kind]string{apperr.Invalid: "invalid", apperr.NotFound: "not_found", apperr.Conflict: "conflict",
		apperr.Forbidden: "forbidden"}[e.Kind]
}

var volatile = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}\+00:00`), "TIME"},
	{regexp.MustCompile(`\b[0-9a-f]{32}\b`), "UUID"},
	{regexp.MustCompile(`\bc-[0-9a-f]{12}\b`), "c-ID"},
	{regexp.MustCompile(`\bi-[0-9a-f]{10}\b`), "i-ID"},
}

func normalize(text string) string {
	for _, v := range volatile {
		text = v.re.ReplaceAllString(text, v.with)
	}
	return text
}

func TestStoreParity(t *testing.T) {
	root := repoRoot(t)
	dir := t.TempDir()
	stepsText, err := os.ReadFile("testdata/steps.json")
	if err != nil {
		t.Fatal(err)
	}

	python := osexec.Command("python3", "testdata/run_store.py", root)
	python.Env = append(os.Environ(), "MAP_DB="+filepath.Join(dir, "python.sqlite3"))
	python.Stdin = strings.NewReader(string(stepsText))
	python.Stderr = os.Stderr
	pyOut, err := python.Output()
	if err != nil {
		t.Fatal(err)
	}
	pyValue, err := ojson.LoadsPy(pyOut)
	if err != nil {
		t.Fatal(err)
	}
	expected := Dicts(pyValue.([]any))

	t.Setenv("MAP_DB", filepath.Join(dir, "go.sqlite3"))
	defer Close()
	stepsValue, err := ojson.LoadsPy(stepsText)
	if err != nil {
		t.Fatal(err)
	}
	var results []py.Dict
	for i, step := range Dicts(stepsValue.([]any)) {
		lang := Str(step, "lang")
		if lang == "" {
			lang = "en"
		}
		ctx := i18n.With(context.Background(), lang)
		args, _ := resolve(getOr(step, "args", ojson.NewObject()), results).(py.Dict)
		value, err := call(ctx, Str(step, "fn"), args)
		var result py.Dict
		if err != nil {
			result = py.NewDict("error", kindName(err), "message", err.Error())
		} else {
			if d, ok := value.(py.Dict); ok && d == nil {
				value = nil
			}
			result = py.NewDict("ok", value)
		}
		results = append(results, result)
		want := normalize(ojson.Dumps(expected[i], 1))
		got := normalize(ojson.Dumps(result, 1))
		if want != got {
			t.Errorf("step %d %s %s:\n%s", i, Str(step, "fn"), ojson.DumpsCompact(step.Value("args")), lineDiff(want, got))
		}
	}
}

// lineDiff shows the first lines where two texts differ.
func lineDiff(want, got string) string {
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y string
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			from := max(0, i-3)
			return fmt.Sprintf("python (line %d):\n%s\ngo:\n%s", i+1, strings.Join(a[from:min(len(a), i+4)], "\n"),
				strings.Join(b[from:min(len(b), i+4)], "\n"))
		}
	}
	return ""
}
