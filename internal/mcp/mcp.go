// Package mcp is the stateless MCP Streamable HTTP endpoint; the web server authenticates each POST. It is the Go
// version of mcp_transport.py.
//
// Two protocol eras share the endpoint. A 2025 client (2025-03-26 to 2025-11-25) starts with initialize; a 2026-07-28
// client skips it and names the protocol version, its capabilities and the method in every request (HandleHTTP).
// The server keeps no session state in either era.
//
// spec.json holds the tool schemas and the prompts, as mcp_transport.py builds them; the parity test checks that both
// still agree.
package mcp

import (
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/attachments"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/inbox"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/logicrepo"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/pulls"
	"github.com/arkadiusz-bach/tenetmap/internal/review"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

// Versions are the 2025 protocol versions, negotiated by initialize.
var Versions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

// Modern is stateless: no initialize, the version travels with every request.
const Modern = "2026-07-28"

// Supported are all versions, the newest first.
var Supported = append([]string{Modern}, Versions...)

const meta = "io.modelcontextprotocol/"

// cache are the caching hints that 2026-07-28 requires on server/discover and tools/list. The tool list changes only
// with a new server version, and it comes from an authenticated endpoint, so it is not shared between callers.
func cache() []any { return []any{"ttlMs", int64(60_000), "cacheScope", "private"} }

//go:embed spec.json
var specJSON []byte

// Tools are the tool descriptions with their input schemas; Prompts the instructions an agent's user starts on
// purpose, e.g. as /mcp__tenetmap__review_queue in Claude Code.
var Tools, Prompts []any

var byName = map[string]jsonval.Dict{}

// Aliases are the former names of tools, from when the project was called the map (assumption z-mcp): tools/call
// takes them and runs the tool of the current name, and tools/list shows only the current names.
var Aliases = map[string]string{
	"propose_map_change": "propose_change",
	"get_project_map":    "get_project",
	"get_submap":         "get_project_level",
}

// Canonical is the current name of a tool given by its current or its former name.
func Canonical(name string) string {
	if current, ok := Aliases[name]; ok {
		return current
	}
	return name
}

func init() {
	v, err := ojson.LoadsPy(specJSON)
	if err != nil {
		panic(err)
	}
	spec := v.(jsonval.Dict)
	Tools, Prompts = spec.Value("tools").([]any), spec.Value("prompts").([]any)
	for _, t := range Tools {
		tool := t.(jsonval.Dict)
		byName[tool.Value("name").(string)] = tool
	}
}

// Instructions are what a client gets from initialize and server/discover.
const Instructions = "The project in Tenetmap is the source of truth for project assumptions. Before planning or changing code, " +
	"call get_rules for the project and follow those rules; before a specific change, call check_change " +
	"with a short description to see which rules it may touch. Never change or work around rules silently. " +
	"Discover projects with list_projects and diagrams with list_project_diagrams. Changes of the project go through " +
	"propose_change and human review in the browser. A project moved into the System also has a model by " +
	"services: read it before work on a service. The whole model (get_units) is large, so start from its outline " +
	"(get_units with outline: true), read single elements with get_unit and list_units, and change them with " +
	"propose_unit_change, which sends only the change as a draft of the project for a person to approve; put_units " +
	"replaces the whole model. Its elements have fixed addresses, a task pinned to one has the anchor " +
	"unit:<address>, which get_rules, check_change and get_element_context take like an element id. " +
	"Choose tools according to the user's request. " +
	"Use list_work for questions about tasks. When asked to take on existing work, claim the matching task " +
	"with claim_task before starting, keep its status current with update_task, log each meaningful step " +
	"with comment_task, plan the work into steps with add_checklist_items and tick them with check_item, then submit the result with record_result. " +
	"People and other agents call you with @YourName in task comments: check list_mentions when you " +
	"start, between steps and before you stop, and answer each mention in its thread (comment_task with " +
	"reply_to) or mark it with ack_mention. Submit a result with code (commits, pull request, summary " +
	"of the diff and tests). When asked to review tasks, follow the review_queue prompt or call " +
	"list_reviews; propose better wording of a task with propose_task_change. A new task must be pinned to " +
	"elements of the project (anchors) unless the project allows free tasks; a subtask of an existing task (parent) takes the " +
	"parent's anchors."

// --- arguments ---------------------------------------------------------------------------------------------------

type argError string

func (e argError) Error() string { return string(e) }

func typeOf(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case int64, int:
		return "integer"
	case float64:
		return "float"
	case bool:
		return "boolean"
	case nil:
		return "null"
	case jsonval.Dict:
		return "object"
	case []any:
		return "array"
	}
	return "?"
}

func accepts(name, have string) bool {
	switch name {
	case "number":
		return have == "integer" || have == "float"
	}
	return name == have
}

// CheckArguments validates the JSON Schema subset this server uses before dispatch to shared domain rules: type,
// enum, minimum, required and unknown properties, and the items of an array (only a plain "array" type). An object
// schema without properties takes any fields (the model of put_units), and an array without items any items.
func CheckArguments(value any, schema jsonval.Dict, path string) error {
	expected := schema.Value("type")
	var allowed []string
	if list, ok := expected.([]any); ok {
		for _, t := range list {
			allowed = append(allowed, jsonval.Str(t))
		}
	} else {
		allowed = []string{jsonval.Str(expected)}
	}
	have := typeOf(value)
	ok := false
	for _, name := range allowed {
		if accepts(name, have) {
			ok = true
		}
	}
	if !ok {
		return argError(fmt.Sprintf("%s: expected %s", path, strings.Join(allowed, " or ")))
	}
	if enum, has := schema.Get("enum"); has {
		found := false
		var options []string
		for _, item := range enum.([]any) {
			if jsonval.Equal(item, value) {
				found = true
			}
			if item == nil {
				options = append(options, "null")
			} else {
				options = append(options, jsonval.Str(item))
			}
		}
		if !found {
			return argError(fmt.Sprintf("%s: choose one of %s", path, strings.Join(options, ", ")))
		}
	}
	if minimum, has := schema.Get("minimum"); has {
		a, _ := jsonval.Number(value)
		b, _ := jsonval.Number(minimum)
		if a < b {
			return argError(path + ": too small")
		}
	}
	if d, isDict := value.(jsonval.Dict); isDict {
		var missing []string
		required, _ := schema.Value("required").([]any)
		for _, r := range required {
			if _, has := d.Get(r.(string)); !has {
				missing = append(missing, r.(string))
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			return argError(fmt.Sprintf("%s: missing %s", path, strings.Join(missing, ", ")))
		}
		if properties, closed := schema.Value("properties").(jsonval.Dict); closed {
			for _, key := range d.Keys() {
				field, known := properties.Get(key)
				if !known {
					return argError(fmt.Sprintf("%s: unknown property %s", path, key))
				}
				if err := CheckArguments(d.Value(key), field.(jsonval.Dict), path+"."+key); err != nil {
					return err
				}
			}
		}
	}
	if items, typed := schema.Value("items").(jsonval.Dict); expected == "array" && typed {
		for i, field := range value.([]any) {
			if err := CheckArguments(field, items, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

// --- tools -------------------------------------------------------------------------------------------------------

func get(d jsonval.Dict, key string) any {
	if d == nil {
		return nil
	}
	return d.Value(key)
}

func or(d jsonval.Dict, key string, def any) any {
	if v, ok := d.Get(key); ok {
		return v
	}
	return def
}

// ShallowMap is the map of a project, cut at maxDepth levels of nodes (nil: all of it).
func ShallowMap(ctx context.Context, projectID string, maxDepth any) (jsonval.Dict, error) {
	data, err := store.MapData(ctx, projectID)
	if err != nil || maxDepth == nil {
		return data, err
	}
	depth, _ := jsonval.Int(maxDepth)
	children := map[string][]string{}
	const root = "\x00"
	for _, n := range store.Dicts(store.List(data, "nodes")) {
		parent := root
		if p := n.Value("parent"); jsonval.Truthy(p) {
			parent = jsonval.Str(p)
		}
		children[parent] = append(children[parent], jsonval.Str(n.Value("id")))
	}
	frontier := children[root]
	visible := map[string]bool{}
	for level := int64(0); level <= depth; level++ {
		if len(frontier) == 0 {
			break
		}
		var next []string
		for _, id := range frontier {
			visible[id] = true
		}
		for _, parent := range frontier {
			next = append(next, children[parent]...)
		}
		frontier = next
	}
	nodes, edges, tasks := []any{}, []any{}, []any{}
	for _, n := range store.Dicts(store.List(data, "nodes")) {
		if visible[jsonval.Str(n.Value("id"))] {
			nodes = append(nodes, n)
		}
	}
	anchors := map[string]bool{}
	for id := range visible {
		anchors[id] = true
	}
	for _, e := range store.Dicts(store.List(data, "edges")) {
		if visible[jsonval.Str(e.Value("source"))] && visible[jsonval.Str(e.Value("target"))] {
			edges = append(edges, e)
			anchors[jsonval.Str(e.Value("id"))] = true
		}
	}
	for _, t := range store.Dicts(store.List(data, "tasks")) {
		for _, a := range store.List(t, "anchors") {
			if s, ok := a.(string); ok && anchors[s] {
				tasks = append(tasks, t)
				break
			}
		}
	}
	out := ojson.NewObject()
	for _, k := range []string{"id", "project_id", "name", "revision", "project_assumptions", "diagrams", "main_diagram_id"} {
		out.Set(k, data.Value(k))
	}
	return update(out, "nodes", nodes, "edges", edges, "tasks", tasks), nil
}

func update(d jsonval.Dict, pairs ...any) jsonval.Dict {
	for i := 0; i+1 < len(pairs); i += 2 {
		d.Set(pairs[i].(string), pairs[i+1])
	}
	return d
}

func withReviewURL(item jsonval.Dict, baseURL string) jsonval.Dict {
	out := ojson.NewObject()
	for _, k := range item.Keys() {
		out.Set(k, item.Value(k))
	}
	// The link names the project too, so it opens the draft in the right project at once.
	query := url.Values{}
	if project, ok := item.Value("project_id").(string); ok && project != "" {
		query.Set("project", project)
	}
	query.Set("proposal", jsonval.Str(item.Value("id")))
	return out.Set("review_url", strings.TrimRight(baseURL, "/")+"/?"+query.Encode())
}

func forbidden(ctx context.Context, scope string) error {
	return apperr.Forbiddenf(i18n.T(ctx, "This connection has access only to the project {project}.", i18n.P{"project": scope}))
}

// CallTool runs one tool as actor. scope limits an agent connection to one project id ("": any project). With Atlas
// on, the answer also carries what agents and the owner keep about the work (withAtlas).
func CallTool(ctx context.Context, name string, a jsonval.Dict, actor, baseURL, scope string) (any, error) {
	return withAtlas(ctx, name, a, actor, func() (any, error) { return callTool(ctx, name, a, actor, baseURL, scope) })
}

// @logic fn callTool partial
func callTool(ctx context.Context, name string, a jsonval.Dict, actor, baseURL, scope string) (any, error) {
	if scope != "" {
		if p, ok := a.Get("project_id"); ok && p != scope {
			return nil, forbidden(ctx, scope)
		}
	}
	arg := a.Value
	project, _ := arg("project_id").(string)
	switch name {
	case "list_projects":
		items, err := store.Projects(ctx)
		if err != nil {
			return nil, err
		}
		out := []any{}
		for _, item := range items {
			if scope == "" || item.Value("id") == scope {
				out = append(out, item)
			}
		}
		return out, nil
	case "list_project_diagrams":
		return store.ListProjectDiagrams(ctx, project)
	case "get_project":
		return ShallowMap(ctx, project, arg("max_depth"))
	case "get_project_level":
		return store.Submap(ctx, project, arg("parent_id"))
	case "get_rules":
		return store.ProjectRules(ctx, project, store.RulesQuery{IDs: arg("ids"), SinceRevision: arg("since_revision"),
			Query: arg("query"), Full: jsonval.Truthy(arg("full"))})
	case "check_change":
		limit := or(a, "limit", int64(8))
		res, err := store.CheckChange(ctx, project, arg("description"), store.CheckArgs{ElementIDs: arg("element_ids"),
			Limit: limit, MinScore: 0.45, MinTerms: int64(1)})
		if err != nil {
			return nil, err
		}
		enrichCheckChangeWithAtlas(ctx, project, res, a)
		return res, nil
	case "get_units":
		if jsonval.Truthy(arg("outline")) {
			return store.UnitsOutline(ctx, project)
		}
		return store.Units(ctx, project)
	case "list_units":
		return store.ListUnits(ctx, project, store.UnitQuery{Kind: arg("kind"), Under: arg("under"), Life: arg("life"),
			Verification: arg("verification"), Query: arg("query"), Limit: arg("limit"), Cursor: arg("cursor")})
	case "get_unit":
		return store.GetUnit(ctx, project, arg("address"), arg("depth"))
	case "propose_unit_change":
		out, err := store.ProposeUnitChange(ctx, project, actor, store.UnitChange{Operations: arg("operations"),
			Reason: arg("reason"), Expected: arg("expected_revision"), TaskID: arg("task_id"),
			ProposalID: arg("proposal_id"), ExpectedVersion: arg("expected_version"), NeedTask: true, Title: arg("title")})
		if err != nil {
			return nil, err
		}
		return out.Set("proposal", withReviewURL(out.Value("proposal").(jsonval.Dict), baseURL)), nil
	case "put_units":
		// @logic if "check_only?" only=model
		if jsonval.Truthy(arg("check_only")) {
			// @logic call "Sprawdź bez zapisu" -> CheckUnits s=3
			return store.CheckUnits(ctx, project, arg("units"))
		}
		// @logic call "Zapisz jako szkic" -> ProposeUnits s=12 only=model
		// An agent only proposes: a person approves the draft in the task (z-czlowiek-zatwierdza, z-token, T-24).
		return store.ProposeUnits(ctx, project, arg("units"), actor, arg("reason"), arg("expected_revision"), false,
			store.ProposeArgs{TaskID: arg("task_id"), NeedTask: true, Title: arg("title")})
	case "logic_generate", "logic_check":
		out, err := logicrepo.Generate(ctx, logicrepo.Request{ProjectID: project, TaskID: arg("task_id"),
			Repo: arg("repo"), Ref: arg("ref"), Include: arg("include"), DryRun: jsonval.Truthy(arg("dry_run")), Actor: actor},
			name == "logic_check")
		if err != nil {
			return nil, err
		}
		if p, ok := out.Value("proposal").(jsonval.Dict); ok && p != nil {
			p.Set("project_id", project)
			out.Set("proposal", withReviewURL(p, baseURL))
		}
		return out, err
	case "get_units_example":
		return store.UnitsExample(ctx, arg("scenario"))
	case "get_element_context":
		result, err := store.ElementContext(ctx, project, arg("element_id"))
		if err != nil {
			return nil, err
		}
		questions, err := team.ListQuestions(ctx, project, nil, nil, get(result.Value("element").(jsonval.Dict), "id"), nil)
		if err != nil {
			return nil, err
		}
		return result.Set("questions", questions), nil
	case "list_work":
		owner := arg("owner")
		if jsonval.Truthy(arg("mine")) {
			owner = actor
		}
		return store.FilterWork(ctx, project, store.WorkFilter{Status: arg("status"), Owner: owner, Cycle: arg("cycle"),
			Milestone: arg("milestone")})
	case "get_task":
		result, err := team.GetTask(ctx, project, arg("task_id"))
		if err != nil {
			return nil, err
		}
		found, err := pulls.TaskPulls(ctx, project, result.Value("task").(jsonval.Dict))
		if err != nil {
			return nil, err
		}
		if len(found) > 0 {
			result.Set("pull_requests", found)
		}
		files, err := attachments.List(ctx, project, jsonval.Str(result.Value("task").(jsonval.Dict).Value("id")))
		if err != nil {
			return nil, err
		}
		if len(files) > 0 {
			result.Set("attachments", files)
		}
		drafts, err := store.TaskDrafts(ctx, project, result.Value("task").(jsonval.Dict).Value("id"))
		if err != nil {
			return nil, err
		}
		if len(drafts) > 0 {
			for i, draft := range drafts {
				drafts[i] = withReviewURL(draft.(jsonval.Dict), baseURL)
			}
			result.Set("drafts", drafts)
		}
		return withTaskPlan(ctx, project, result, result.Value("task").(jsonval.Dict))
	case "create_task":
		values := map[string]any{}
		for _, field := range []string{"owner", "reviewer"} {
			if v, ok := a.Get(field); ok {
				kind := ""
				if field == "reviewer" {
					kind = "human"
				}
				member, err := team.MemberName(ctx, v, kind)
				if err != nil {
					return nil, err
				}
				values[field] = member
			} else {
				values[field] = nil
			}
		}
		internal, err := team.IsInternal(ctx, actor)
		if err != nil {
			return nil, err
		}
		return store.CreateTask(ctx, project, arg("task_id"), arg("label"), actor, store.NewTask{
			Depends: arg("depends"), Anchors: arg("anchors"), Description: arg("description"), Criteria: arg("criteria"),
			Owner: values["owner"], Reviewer: values["reviewer"], Priority: arg("priority"), Labels: arg("labels"),
			Checklist: arg("checklist"), Start: arg("start"), Due: arg("due"), Parent: arg("parent"),
			RequestID: arg("request_id"), Status: arg("status"), Estimate: arg("estimate"), Related: arg("related"),
			Code: codeGiven(arg), Internal: internal})
	case "claim_task":
		// @logic call "claim_task" -> ClaimTask s=7 only=podjecie
		task, err := store.ClaimTask(ctx, project, arg("task_id"), actor, codeGiven(arg))
		if err != nil {
			return nil, err
		}
		// @logic end ok "zadanie z planem" s=12,13,14 only=podjecie
		return withTaskPlan(ctx, project, task, task)
	case "update_task":
		return store.UpdateTask(ctx, project, arg("task_id"), actor, arg("status"), arg("note"), codeGiven(arg))
	case "list_attachments", "get_attachment", "add_attachment":
		return attachmentTool(ctx, name, a, actor, project)
	case "comment_task":
		return team.AddComment(ctx, project, arg("task_id"), actor, arg("comment"), or(a, "kind", "progress"),
			arg("minutes"), arg("reply_to"))
	case "list_mentions":
		return team.ListMentions(ctx, project, actor, !jsonval.Truthy(arg("all")), scope)
	case "ack_mention":
		return team.AckMention(ctx, project, arg("task_id"), arg("comment_id"), actor, or(a, "state", "seen"))
	case "check_item":
		return team.CheckItem(ctx, project, arg("task_id"), actor, arg("item_id"), arg("done"), false)
	case "add_checklist_items":
		return team.AddChecklistItems(ctx, project, arg("task_id"), actor, arg("items"), false)
	case "link_pull_request":
		task, err := team.LinkPull(ctx, project, arg("task_id"), actor, arg("pull_request"))
		if err != nil {
			return nil, err
		}
		return task, pulls.Look(ctx, project, false)
	case "get_inbox":
		items, err := inbox.Agent(ctx, project, actor)
		if err != nil {
			return nil, err
		}
		plan, err := projectPlan(ctx, project)
		if err != nil {
			return nil, err
		}
		result := jsonval.NewDict("items", items, "instructions", inbox.WorkQueue)
		if plan.Len() > 0 {
			result.Set("plan", plan)
		}
		return result, nil
	case "propose_task_change":
		return team.ProposeTaskChange(ctx, project, arg("task_id"), actor, arg("values"), or(a, "reason", ""))
	case "list_reviews":
		return review.QueueFor(ctx, project, actor, arg("stage"), scope)
	case "get_review_brief":
		res, err := review.Brief(ctx, project, arg("task_id"), actor, arg("stage"))
		if err != nil {
			return nil, err
		}
		enrichReviewBriefWithAtlas(ctx, project, res, a)
		return res, nil
	case "submit_review":
		return review.Submit(ctx, project, arg("task_id"), actor, arg("stage"), arg("verdict"), arg("summary"),
			arg("findings"))
	case "record_result":
		return store.RecordResult(ctx, project, arg("task_id"), actor, arg("result"), arg("request_id"),
			arg("rules_revision"), arg("code"))
	case "ask_owner":
		return team.AskOwner(ctx, project, actor, arg("question"), arg("request_id"), team.Question{
			ElementID: arg("element_id"), TaskID: arg("task_id"), Options: arg("options"), Context: arg("context")})
	case "get_question":
		return team.GetQuestion(ctx, project, arg("question_id"))
	case "list_questions":
		var askedBy any
		if jsonval.Truthy(arg("mine")) {
			askedBy = actor
		}
		return team.ListQuestions(ctx, project, arg("status"), askedBy, nil, nil)
	case "propose_change":
		// @logic call "propose_change" -> Propose s=4 only=szkic
		item, err := store.Propose(ctx, arg("project_id"), arg("base_revision"), arg("operations"), actor, arg("reason"),
			store.ProposeArgs{ProposalID: arg("proposal_id"), ExpectedVersion: arg("expected_version"),
				ProjectName: arg("project_name"), TaskID: arg("task_id"), NeedTask: true, Title: arg("title")})
		if err != nil {
			return nil, err
		}
		// @logic end ok "szkic z adresem recenzji" s=9,10 only=szkic
		return withReviewURL(item, baseURL), nil
	case "get_change_proposal":
		item, err := store.Proposal(ctx, arg("proposal_id"), nil, false)
		if err != nil {
			return nil, err
		}
		if scope != "" && item.Value("project_id") != scope {
			return nil, forbidden(ctx, scope)
		}
		return withReviewURL(item, baseURL), nil
	case "list_change_proposals":
		var p any
		if scope != "" {
			p = scope
		}
		items, err := store.Proposals(ctx, or(a, "project_id", p))
		if err != nil {
			return nil, err
		}
		out := []any{}
		for _, item := range items {
			out = append(out, withReviewURL(item.(jsonval.Dict), baseURL))
		}
		return out, nil
	}
	if out, handled, err := callAtlasTool(ctx, name, a, actor, project, scope); handled {
		return out, err
	}
	return nil, apperr.Invalidf("Unknown tool")
}

// --- prompts -----------------------------------------------------------------------------------------------------

var errUnknownPrompt = errors.New("unknown prompt")

// GetPrompt is one prompt with its arguments filled in.
func GetPrompt(name any, arguments any) (jsonval.Dict, error) {
	args := map[string]string{}
	if d, ok := arguments.(jsonval.Dict); ok && d != nil {
		for _, k := range d.Keys() {
			if v := d.Value(k); v != nil && v != "" {
				args[k] = jsonval.Str(v)
			}
		}
	}
	var text string
	switch name {
	case "review_queue":
		where := ""
		if args["project_id"] != "" {
			where = " in project " + args["project_id"]
		}
		text = review.Queue + "\n\nStart now" + where + ". For each item, use the instructions that " +
			"get_review_brief returns for it."
	case "work_queue":
		if args["project_id"] == "" {
			return nil, argError("work_queue needs project_id")
		}
		text = inbox.WorkQueue + "\n\nProject: " + args["project_id"] + ". Start with get_inbox."
	case "review_task":
		if args["project_id"] == "" || args["task_id"] == "" {
			return nil, argError("review_task needs project_id and task_id")
		}
		stage, has := args["stage"]
		if has && stage != "plan" && stage != "result" {
			return nil, argError("stage is plan or result")
		}
		text = "Review task " + args["task_id"] + " of project " + args["project_id"]
		if has {
			text += ", stage " + stage
		}
		text += ". Call get_review_brief for it and follow the instructions it returns.\n\n" + review.Common
	default:
		return nil, errUnknownPrompt
	}
	var description any
	for _, p := range Prompts {
		if p.(jsonval.Dict).Value("name") == name {
			description = p.(jsonval.Dict).Value("description")
			break
		}
	}
	message := jsonval.NewDict("role", "user", "content", jsonval.NewDict("type", "text", "text", text))
	return jsonval.NewDict("description", description, "messages", []any{message}), nil
}

// --- JSON-RPC ----------------------------------------------------------------------------------------------------

func rpcError(id any, code int, message string, status int) (int, jsonval.Dict) {
	return status, jsonval.NewDict("jsonrpc", "2.0", "id", id, "error", jsonval.NewDict("code", int64(code), "message", message))
}

func validID(v any) bool {
	switch v.(type) {
	case string, int64, int:
		return true
	}
	return false
}

// Handle answers one 2025 JSON-RPC message: the HTTP status and the JSON body (nil for an accepted notification).
// Errors other than the app's own (a broken database) are returned as err.
func Handle(ctx context.Context, message any, actor, baseURL, scope string) (int, jsonval.Dict, error) {
	m, ok := message.(jsonval.Dict)
	if !ok || m == nil || m.Value("jsonrpc") != "2.0" {
		status, body := rpcError(nil, -32600, "Invalid JSON-RPC 2.0 request", 400)
		return status, body, nil
	}
	id := m.Value("id")
	method, isString := m.Value("method").(string)
	_, hasID := m.Get("id")
	if !isString || (hasID && !validID(id)) {
		status, body := rpcError(nil, -32600, "Invalid method or request id", 400)
		return status, body, nil
	}
	if !hasID {
		return 202, nil, nil
	}
	paramsValue := or(m, "params", ojson.NewObject())
	params, ok := paramsValue.(jsonval.Dict)
	if !ok || params == nil {
		status, body := rpcError(id, -32602, "Expected an object for params", 200)
		return status, body, nil
	}
	var result any
	switch method {
	case "initialize":
		requested, ok := params.Value("protocolVersion").(string)
		if !ok {
			status, body := rpcError(id, -32602, "Missing protocolVersion", 200)
			return status, body, nil
		}
		version := Versions[0]
		for _, v := range Versions {
			if v == requested {
				version = requested
			}
		}
		result = jsonval.NewDict("protocolVersion", version,
			"serverInfo", jsonval.NewDict("name", "tenetmap", "title", "Tenetmap", "version", "0.1.0"),
			"capabilities", jsonval.NewDict("tools", ojson.NewObject(), "prompts", ojson.NewObject()),
			"instructions", effectiveInstructions())
	case "ping":
		result = ojson.NewObject()
	case "tools/list":
		result = jsonval.NewDict("tools", Tools)
	case "prompts/list":
		result = jsonval.NewDict("prompts", Prompts)
	case "prompts/get":
		prompt, err := GetPrompt(params.Value("name"), params.Value("arguments"))
		if errors.Is(err, errUnknownPrompt) {
			status, body := rpcError(id, -32602, "Unknown prompt name", 200)
			return status, body, nil
		}
		if err != nil {
			status, body := rpcError(id, -32602, err.Error(), 200)
			return status, body, nil
		}
		result = prompt
	case "tools/call":
		name, ok := params.Value("name").(string)
		name = Canonical(name)
		tool := byName[name]
		if !ok || tool == nil {
			status, body := rpcError(id, -32602, "Unknown tool name", 200)
			return status, body, nil
		}
		arguments := or(params, "arguments", ojson.NewObject())
		err := CheckArguments(arguments, tool.Value("inputSchema").(jsonval.Dict), "arguments")
		var payload any
		if err == nil {
			payload, err = CallTool(ctx, name, arguments.(jsonval.Dict), actor, baseURL, scope)
		}
		var ae *apperr.Error
		var bad argError
		switch {
		case err == nil:
			if blocks, ok := payload.(Content); ok {
				result = jsonval.NewDict("content", []any(blocks))
				break
			}
			result = jsonval.NewDict("content", []any{jsonval.NewDict("type", "text", "text", ojson.Dumps(payload, -1))})
		case errors.As(err, &ae) || errors.As(err, &bad):
			result = jsonval.NewDict("content", []any{jsonval.NewDict("type", "text", "text", err.Error())}, "isError", true)
		default:
			return 0, nil, err
		}
	default:
		status, body := rpcError(id, -32601, "Method not found: "+method, 200)
		return status, body, nil
	}
	return 200, jsonval.NewDict("jsonrpc", "2.0", "id", id, "result", result), nil
}

func header(h http.Header, name string) (string, bool) {
	values, ok := h[http.CanonicalHeaderKey(name)]
	if !ok || len(values) == 0 {
		for k, vs := range h { // a header map built by hand may not be canonical
			if strings.EqualFold(k, name) && len(vs) > 0 {
				return vs[0], true
			}
		}
		return "", false
	}
	return values[0], true
}

var base64Name = regexp.MustCompile(`^=\?base64\?([A-Za-z0-9+/]*=*)\?=$`)

// plainName is Mcp-Name as the client meant it: Base64 in the =?base64?...?= form, plain otherwise; false if it
// cannot be decoded.
func plainName(value string) (string, bool) {
	m := base64Name.FindStringSubmatch(value)
	if m == nil {
		return value, true
	}
	raw, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil || !utf8.Valid(raw) {
		return "", false
	}
	return string(raw), true
}

func modernError(id any, code int, message string, status int, data any) (int, jsonval.Dict) {
	e := jsonval.NewDict("code", int64(code), "message", message)
	if data != nil {
		e.Set("data", data)
	}
	if !validID(id) {
		id = nil
	}
	return status, jsonval.NewDict("jsonrpc", "2.0", "id", id, "error", e)
}

func unsupported(id any, requested string) (int, jsonval.Dict) {
	return modernError(id, -32022, "Unsupported protocol version", 400,
		jsonval.NewDict("supported", jsonval.Strings(Supported), "requested", requested))
}

func supported(v string) bool {
	for _, s := range Supported {
		if s == v {
			return true
		}
	}
	return false
}

// HandleHTTP answers one POST to the MCP endpoint in the protocol era the request uses.
//
// A request whose params._meta names io.modelcontextprotocol/protocolVersion, or whose MCP-Protocol-Version header
// is 2026-07-28, is served by that revision. initialize and every other request keep the 2025 behaviour of Handle. An
// unknown version in the header gets the -32022 error with the supported versions, so a 2026 client can pick one
// instead of guessing.
func HandleHTTP(ctx context.Context, message any, headers http.Header, actor, baseURL, scope string) (int, jsonval.Dict, error) {
	requested, hasRequested := header(headers, "MCP-Protocol-Version")
	m, isDict := message.(jsonval.Dict)
	var id any
	if isDict && m != nil {
		id = m.Value("id")
	}
	if hasRequested && !supported(requested) {
		status, body := unsupported(id, requested)
		return status, body, nil
	}
	if !isDict || m == nil {
		return Handle(ctx, message, actor, baseURL, scope) // rejected there as an invalid request (400)
	}
	params, _ := m.Value("params").(jsonval.Dict)
	metaValue, _ := get(params, "_meta").(jsonval.Dict)
	stamped := false
	if metaValue != nil {
		_, stamped = metaValue.Get(meta + "protocolVersion")
	}
	if (stamped || (hasRequested && requested == Modern)) && m.Value("method") != "initialize" {
		return stateless(ctx, m, headers, requested, hasRequested, actor, baseURL, scope)
	}
	return Handle(ctx, m, actor, baseURL, scope)
}

// server is serverInfo, capabilities and instructions: the same answer a 2025 client gets from initialize.
func server(ctx context.Context, actor, baseURL, scope string) (jsonval.Dict, error) {
	_, body, err := Handle(ctx, jsonval.NewDict("jsonrpc", "2.0", "id", int64(0), "method", "initialize",
		"params", jsonval.NewDict("protocolVersion", Versions[0])), actor, baseURL, scope)
	if err != nil {
		return nil, err
	}
	return body.Value("result").(jsonval.Dict), nil
}

// stateless answers one 2026-07-28 request: it checks _meta and the standard headers against the body first.
func stateless(ctx context.Context, m jsonval.Dict, headers http.Header, requested string, hasRequested bool, actor, baseURL,
	scope string) (int, jsonval.Dict, error) {
	done := func(status int, body jsonval.Dict) (int, jsonval.Dict, error) { return status, body, nil }
	if m.Value("jsonrpc") != "2.0" {
		return done(modernError(nil, -32600, "Invalid JSON-RPC 2.0 request", 400, nil))
	}
	id := m.Value("id")
	method, isString := m.Value("method").(string)
	_, hasID := m.Get("id")
	if !isString || (hasID && !validID(id)) {
		return done(modernError(nil, -32600, "Invalid method or request id", 400, nil))
	}
	if !hasID {
		return 202, nil, nil
	}
	params, _ := or(m, "params", ojson.NewObject()).(jsonval.Dict)
	metaValue, _ := get(params, "_meta").(jsonval.Dict)
	version, ok := get(metaValue, meta+"protocolVersion").(string)
	if metaValue == nil || !ok {
		return done(modernError(id, -32602, "Missing "+meta+"protocolVersion in params._meta", 400, nil))
	}
	if version != Modern {
		return done(unsupported(id, version))
	}
	if _, ok := metaValue.Value(meta + "clientCapabilities").(jsonval.Dict); !ok {
		return done(modernError(id, -32602, "Missing "+meta+"clientCapabilities in params._meta", 400, nil))
	}
	type check struct {
		header   string
		sent     any
		expected any
	}
	optional := func(v string, has bool) any {
		if has {
			return v
		}
		return nil
	}
	methodHeader, hasMethod := header(headers, "Mcp-Method")
	checks := []check{{"MCP-Protocol-Version", optional(requested, hasRequested), version},
		{"Mcp-Method", optional(methodHeader, hasMethod), method}}
	if method == "tools/call" || method == "prompts/get" {
		name, has := header(headers, "Mcp-Name")
		var sent any
		if has {
			plain, ok := plainName(name)
			if !ok {
				return done(modernError(id, -32020, "Header mismatch: Mcp-Name header is not valid Base64", 400, nil))
			}
			sent = plain
		}
		checks = append(checks, check{"Mcp-Name", sent, get(params, "name")})
	}
	for _, c := range checks {
		if c.sent == nil {
			return done(modernError(id, -32020, "Header mismatch: "+c.header+" header is missing", 400, nil))
		}
		if !jsonval.Equal(c.sent, c.expected) {
			return done(modernError(id, -32020, fmt.Sprintf("Header mismatch: %s header value '%s' does not match body value '%s'",
				c.header, jsonval.Str(c.sent), jsonval.Str(c.expected)), 400, nil))
		}
	}
	info, err := server(ctx, actor, baseURL, scope)
	if err != nil {
		return 0, nil, err
	}
	var result jsonval.Dict
	switch method {
	case "server/discover":
		result = jsonval.NewDict("supportedVersions", jsonval.Strings(Supported), "capabilities", info.Value("capabilities"),
			"instructions", info.Value("instructions"))
		update(result, cache()...)
	case "tools/list", "tools/call", "ping", "prompts/list", "prompts/get":
		status, body, err := Handle(ctx, m, actor, baseURL, scope)
		if err != nil {
			return 0, nil, err
		}
		if _, has := body.Get("error"); has {
			return 400, body, nil // invalid params, e.g. an unknown tool
		}
		_ = status
		result = ojson.NewObject()
		inner := body.Value("result").(jsonval.Dict)
		for _, k := range inner.Keys() {
			result.Set(k, inner.Value(k))
		}
		if method == "tools/list" {
			update(result, cache()...)
		}
	default:
		return done(modernError(id, -32601, "Method not found: "+method, 404, nil))
	}
	result.Set("resultType", "complete")
	result.Set("_meta", jsonval.NewDict(meta+"serverInfo", info.Value("serverInfo")))
	return 200, jsonval.NewDict("jsonrpc", "2.0", "id", id, "result", result), nil
}

// codeGiven is the repository and branch of a task's change, or no_code, as a call gave them.
func codeGiven(arg func(string) any) store.CodeGiven {
	return store.CodeGiven{Repo: arg("repo"), Branch: arg("branch"), NoCode: arg("no_code")}
}
