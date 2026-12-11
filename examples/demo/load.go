package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The loader. One run makes both projects, sklep-testowy in Polish and test-shop in English, each with its model
// and with the same story told in its language: the people, the repositories, an iteration and a milestone,
// assumptions on three levels, tasks on every column of the board, an approved plan of the Logic, the Logic of two
// branches, a result that waits for review, an agent's question, an agent's draft of the assumptions and a task an
// agent filed. Every text comes from data.json, where the two languages stand side by side.
//
// What a person does in the story goes through the API of the interface, as the owner; what an agent does goes
// through MCP with that agent's token. So the data is made the way the app makes it, and the history says who did
// what.
//
// It is for an instance made for the demo (start.sh beside this file starts one), never for the app you work in: it
// names the owner, adds people and takes new tokens for the two built-in agents. So it first looks at the projects
// of the instance and changes nothing unless the instance is fresh.

const (
	mcpVersion = "2026-07-28"
	// sample is the project a fresh instance starts with (internal/store/demo.json).
	sample = "orders"
)

// app is a running Tenetmap: the API of its interface for the owner, MCP for the agents.
type app struct {
	url string
	// lang is the language of the texts the app writes by itself, such as the reason of a draft.
	lang   string
	tokens map[string]string
	calls  int
	client *http.Client
}

func (a *app) request(method, path string, body any, headers map[string]string) any {
	var sent io.Reader
	if body != nil {
		sent = strings.NewReader(ojson.DumpsASCII(body))
	}
	req, err := http.NewRequest(method, a.url+path, sent)
	if err != nil {
		fail("%s %s: %v", method, path, err)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	req.Header.Set("Accept-Language", a.lang)
	resp, err := a.client.Do(req)
	if err != nil {
		fail("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		fail("%s %s: %v", method, path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		fail("%s %s: HTTP %d %s", method, path, resp.StatusCode, cut(string(raw), 600))
	}
	answer, err := ojson.Loads(raw)
	if err != nil {
		fail("%s %s: the answer is not JSON (%v): %s", method, path, err, cut(string(raw), 200))
	}
	return answer
}

// send is the owner's action in the interface, with what it sends. Origin is what the browser would send from the
// app's own page.
func (a *app) send(method, path string, body any) J {
	headers := map[string]string{"Content-Type": "application/json", "Origin": a.url}
	answer, ok := a.request(method, path, body, headers).(J)
	if !ok || answer == nil {
		fail("%s %s: the answer is not an object", method, path)
	}
	return answer
}

func (a *app) get(path string) J          { return a.send(http.MethodGet, path, nil) }
func (a *app) post(path string, body J) J { return a.send(http.MethodPost, path, body) }
func (a *app) put(path string, body J) J  { return a.send(http.MethodPut, path, body) }

// token is a token of an agent connection. The app shows a token once, so the loader asks for a new one.
func (a *app) token(agent string) string {
	if _, ok := a.tokens[agent]; !ok {
		a.tokens[agent] = str(a.post("/api/members", obj("action", "token", "id", agent)), "token")
	}
	return a.tokens[agent]
}

// mcp is a tool call of an agent over MCP (streamable HTTP, without a session). It gives the tool's answer: the
// JSON value its text holds, or the text.
func (a *app) mcp(agent, tool string, arguments J) any {
	a.calls++
	meta := obj("io.modelcontextprotocol/protocolVersion", mcpVersion,
		"io.modelcontextprotocol/clientCapabilities", obj(),
		"io.modelcontextprotocol/clientInfo", obj("name", "tenetmap-demo", "version", "1"))
	body := obj("jsonrpc", "2.0", "id", a.calls, "method", "tools/call",
		"params", obj("name", tool, "arguments", arguments, "_meta", meta))
	headers := map[string]string{
		"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		"Authorization": "Bearer " + a.token(agent), "MCP-Protocol-Version": mcpVersion,
		"Mcp-Method": "tools/call", "Mcp-Name": tool,
	}
	answer, _ := a.request(http.MethodPost, "/mcp", body, headers).(J)
	if answer == nil {
		fail("%s: the answer is not an object", tool)
	}
	if problem, ok := answer.Get("error"); ok {
		fail("%s: %s", tool, cut(ojson.Dumps(problem, -1), 600))
	}
	result := object(answer, "result")
	content := objects(list(result, "content"))
	if len(content) == 0 {
		fail("%s: an answer without content", tool)
	}
	text := str(content[0], "text")
	if said(result.Value("isError")) {
		fail("%s: %s", tool, cut(text, 600))
	}
	if value, err := ojson.Loads([]byte(text)); err == nil {
		return value
	}
	return text
}

// shop is one of the two shops being loaded: the data in its language, and what the story needs to remember.
type shop struct {
	app   *app
	root  string
	out   io.Writer
	today time.Time
	d     J
	id    string
	// repos are the names of the repositories by their folder in the shop's code.
	repos      map[string]string
	cycle      any
	milestones map[string]any
	requests   int
}

func newShop(a *app, root string, out io.Writer, data J, lang string, today time.Time) *shop {
	d := pick(data, lang).(J)
	s := &shop{app: a, root: root, out: out, today: today, d: d, id: str(object(d, "project"), "id"),
		repos: map[string]string{}, milestones: map[string]any{}}
	for _, r := range objects(list(d, "repos")) {
		s.repos[str(r, "folder")] = str(r, "name")
	}
	return s
}

// --- small helpers

func (s *shop) say(format string, args ...any) {
	fmt.Fprintf(s.out, "  %s: %s\n", s.id, fmt.Sprintf(format, args...))
}

// day is the date so many days after the day of loading (before it, for a negative number).
func (s *shop) day(offset int) string { return s.today.AddDate(0, 0, offset).Format("2006-01-02") }

func (s *shop) agent(who string) J { return object(object(object(s.d, "people"), "agents"), who) }

// person is a name as the app knows it: the owner, a person by name, or an agent by its key in data.json.
func (s *shop) person(who string) string {
	people := object(s.d, "people")
	if who == "owner" {
		return str(people, "owner")
	}
	if agent := object(people, "agents").Object(who); agent != nil {
		return str(agent, "name")
	}
	return who
}

// call is a tool call of one of the agents in this project.
func (s *shop) call(who, tool string, arguments J) any {
	return s.app.mcp(str(s.agent(who), "id"), tool, with(arguments, "project_id", s.id))
}

// answer is a tool call whose answer is an object.
func (s *shop) answer(who, tool string, arguments J) J {
	answer, ok := s.call(who, tool, arguments).(J)
	if !ok || answer == nil {
		fail("%s: the answer is not an object", tool)
	}
	return answer
}

func (s *shop) requestID() string {
	s.requests++
	return fmt.Sprintf("demo-%s-%d", s.id, s.requests)
}

func (s *shop) units() J { return s.app.get("/api/projects/" + s.id + "/units") }

func (s *shop) revision() any { return need(s.units(), "revision") }

// approve is the owner approving a draft; confirm_rules is the separate confirmation a change of assumptions asks
// for.
func (s *shop) approve(draft J) {
	s.app.post("/api/decision", obj("id", need(draft, "id"), "version", need(draft, "version"), "action", "approve",
		"feedback", "", "confirm_rules", true))
}

// waiting are the drafts of a task that wait for a decision.
func (s *shop) waiting(task string) []J {
	state := s.app.get("/api/state?project=" + s.id)
	var pending []J
	for _, p := range objects(list(state, "proposals")) {
		if p.String("project_id") == s.id && p.String("status") == "pending" {
			pending = append(pending, p)
		}
	}
	var drafts []J
	for _, p := range pending {
		if draft := s.app.get("/api/proposal?id=" + str(p, "id")); shown(draft.Value("task_id")) == task {
			drafts = append(drafts, draft)
		}
	}
	return drafts
}

// taskAction is what the owner does with a task on the board.
func (s *shop) taskAction(action, task string, more J) {
	s.app.post("/api/task", with(more, "action", action, "project_id", s.id, "task_id", task))
}

// --- the project

// project makes the project with its model, as load.sh of the shop makes it: a first revision, then the model.
func (s *shop) project() {
	p := object(s.d, "project")
	draft := s.app.post("/api/propose", obj(
		"project_id", s.id, "base_revision", 0, "project_name", str(p, "name"), "reason", str(p, "name"),
		"operations", []any{obj("op", "add", "kind", "node", "id", "system",
			"values", obj("label", "System", "type", "group", "x", 0, "y", 0))}))
	s.approve(draft)
	model, err := readObject(s.root, str(p, "model"))
	if err != nil {
		fail("%v", err)
	}
	s.app.put("/api/projects/"+s.id+"/units", obj("units", model, "reason", str(p, "name"), "approve", true,
		"expected_revision", 1))
	s.app.post("/api/project/meta", obj("project_id", s.id, "action", "options",
		"values", obj("key", str(p, "key"), "triage", true)))
	s.say("project %s, tasks %s-1…", str(p, "name"), str(p, "key"))
}

// planning sets the repositories, the iteration that holds today and the milestones.
func (s *shop) planning() {
	var repos []any
	for _, r := range objects(list(s.d, "repos")) {
		repos = append(repos, obj("repo", str(r, "name"), "purpose", str(r, "purpose"), "branch", ""))
	}
	s.app.post("/api/project/settings", obj("project_id", s.id, "repos", repos))
	iteration := object(s.d, "iteration")
	values := obj("start", s.day(number(iteration, "start")), "end", s.day(number(iteration, "end")))
	saved := s.app.post("/api/project/meta", obj("project_id", s.id, "action", "cycle_save", "values", values))
	s.cycle = need(saved, "id")
	for _, m := range objects(list(s.d, "milestones")) {
		saved := s.app.post("/api/project/meta", obj("project_id", s.id, "action", "milestone_save", "values", obj(
			"name", str(m, "name"), "target", s.day(number(m, "target")), "description", str(m, "description"))))
		s.milestones[str(m, "ref")] = need(saved, "id")
	}
}

// model adds to the shop's model what the demo needs: assumptions of services, and a function whose steps hold the
// assumptions of the third level. The owner writes them, so they are approved at once.
func (s *shop) model() {
	added := object(s.d, "model")
	read := s.units()
	units := object(read, "units")
	for _, change := range objects(list(added, "services")) {
		var service J
		for _, candidate := range objects(list(units, "services")) {
			if candidate.String("id") == str(change, "id") {
				service = candidate
				break
			}
		}
		if service == nil {
			fail("the model of %s has no service %q", s.id, str(change, "id"))
		}
		for _, key := range change.Keys() {
			if key != "id" {
				service.Set(key, change.Value(key))
			}
		}
	}
	units.Set("functions", need(added, "functions"))
	s.app.put("/api/projects/"+s.id+"/units", obj("units", units, "reason", str(added, "reason"), "approve", true,
		"expected_revision", need(read, "revision")))
}

// mainLogic makes the Logic of main, read from the repositories: from now on the app compares branches with it.
func (s *shop) mainLogic() {
	generated(s.app.post("/api/logic", obj("project_id", s.id, "action", "generate")),
		[]string{"applied", "unchanged"}, "the Logic of main of "+s.id)
}

// --- tasks

// bullets are lines as a list of Markdown.
func bullets(lines []any) string {
	out := texts(lines)
	for i, line := range out {
		out[i] = "- " + line
	}
	return strings.Join(out, "\n")
}

func (s *shop) description(t J) string {
	headings := object(s.d, "headings")
	return fmt.Sprintf("**%s**\n\n%s\n\n**%s**\n\n%s", str(headings, "goal"), str(t, "goal"), str(headings, "scope"),
		bullets(list(t, "scope")))
}

// steps are what happens to a task after it is made, by the "do" of a step of its story in data.json.
var steps = map[string]func(s *shop, task string, t, step J){
	"move":         (*shop).move,
	"close":        (*shop).close,
	"claim":        (*shop).claim,
	"comment":      (*shop).comment,
	"assumptions":  (*shop).assumptions,
	"plan":         (*shop).plan,
	"approve":      (*shop).approveWaiting,
	"branch_logic": (*shop).branchLogic,
	"result":       (*shop).result,
	"ask":          (*shop).ask,
	"draft":        (*shop).draft,
}

// task makes a task with its fields, then tells its story step by step.
func (s *shop) task(t J) {
	values := obj("label", str(t, "title"), "anchors", list(t, "anchors"), "description", s.description(t),
		"criteria", bullets(list(t, "criteria")))
	for _, key := range []string{"priority", "labels", "estimate"} {
		if value, ok := t.Get(key); ok {
			values.Set(key, value)
		}
	}
	if _, ok := t.Get("owner"); ok {
		values.Set("owner", s.person(str(t, "owner")))
	}
	if _, ok := t.Get("due"); ok {
		values.Set("due", s.day(number(t, "due")))
	}
	if said(t.Value("repo")) {
		values.Set("repo", s.repo(t)).Set("branch", str(t, "branch"))
	}
	if said(t.Value("no_code")) {
		values.Set("no_code", true)
	}
	var made J
	if said(t.Value("created_by")) { // an agent files it: with triage on, it waits in the inbox for the owner
		made = s.answer(str(t, "created_by"), "create_task", with(values, "request_id", s.requestID()))
	} else {
		if said(t.Value("iteration")) {
			values.Set("cycle", s.cycle)
		}
		if said(t.Value("milestone")) {
			values.Set("milestone", s.milestone(str(t, "milestone")))
		}
		if repo, ok := values.Get("repo"); ok { // the owner's form names the code as a list of repositories
			branch := values.Value("branch")
			values.Delete("repo")
			values.Delete("branch")
			values.Set("code_ref", []any{obj("repo", repo, "branch", branch)})
		}
		status := "todo"
		if _, ok := t.Get("status"); ok {
			status = str(t, "status")
		}
		made = s.app.post("/api/task", with(values, "action", "create", "project_id", s.id, "status", status))
	}
	task := shown(need(made, "id"))
	for _, step := range objects(t.List("then")) {
		do, ok := steps[str(step, "do")]
		if !ok {
			fail("the story of %s has a step %q, which the loader does not know", task, str(step, "do"))
		}
		do(s, task, t, step)
	}
	s.say("%s %s", task, str(t, "title"))
}

// milestone is the ID the app gave a milestone of data.json.
func (s *shop) milestone(ref string) any {
	id, ok := s.milestones[ref]
	if !ok {
		fail("no milestone %q in data.json", ref)
	}
	return id
}

// repo is the name of the repository a task changes.
func (s *shop) repo(t J) string {
	name, ok := s.repos[str(t, "repo")]
	if !ok {
		fail("no repository with the folder %q in data.json", str(t, "repo"))
	}
	return name
}

func (s *shop) move(task string, t, step J) {
	s.taskAction("move", task, obj("status", str(step, "to")))
}

func (s *shop) close(task string, t, step J) {
	s.taskAction("close", task, obj("result", str(step, "result")))
}

func (s *shop) claim(task string, t, step J) {
	code := obj("no_code", true)
	if said(t.Value("repo")) {
		code = obj("repo", s.repo(t), "branch", str(t, "branch"))
	}
	s.call(str(step, "as"), "claim_task", code.Set("task_id", task))
}

func (s *shop) comment(task string, t, step J) {
	kind := "progress"
	if _, ok := step.Get("kind"); ok {
		kind = str(step, "kind")
	}
	entry := obj("task_id", task, "comment", str(step, "text"), "kind", kind)
	if said(step.Value("minutes")) {
		entry.Set("minutes", step.Value("minutes"))
	}
	s.call(str(step, "as"), "comment_task", entry)
}

// assumptions is the owner's draft with the assumptions of the project, in their groups, approved at once.
func (s *shop) assumptions(task string, t, step J) {
	a := object(s.d, "assumptions")
	hub := object(a, "hub")
	operations := []any{node(str(hub, "id"), str(hub, "label"), "group", nil, 3000, 0,
		obj("description", str(hub, "description")))}
	for i, group := range objects(list(a, "groups")) {
		operations = append(operations, node(str(group, "id"), str(group, "label"), "group", str(hub, "id"),
			20+580*i, 90, obj("description", str(group, "description"))))
		for place, item := range objects(list(group, "items")) {
			operations = append(operations, assumption(item, str(group, "id"), place))
		}
	}
	draft := s.app.post("/api/propose", obj("project_id", s.id, "task_id", task, "base_revision", s.revision(),
		"reason", str(a, "reason"), "operations", operations))
	s.approve(draft)
}

// plan is an agent's plan of the Logic: the scenario as it will be after the task, sent as a draft of the model.
func (s *shop) plan(task string, t, step J) {
	read := s.answer(str(step, "as"), "get_units", obj())
	scenarios := list(object(read, "units"), "scenarios")
	var scenario J
	for _, candidate := range objects(scenarios) {
		if candidate.String("id") == str(step, "scenario") {
			scenario = candidate
			break
		}
	}
	if scenario == nil {
		fail("the plan of %s names the scenario %q, which the model does not have", task, str(step, "scenario"))
	}
	logic := object(scenario, "logic")
	for _, change := range objects(list(step, "changes")) {
		nodes, found := addAfter(list(logic, "nodes"), str(change, "after"), need(change, "add"))
		if !found {
			fail("the plan of %s finds no node %q in the Logic of %s", task, str(change, "after"), str(step, "scenario"))
		}
		logic.Set("nodes", nodes)
	}
	s.call(str(step, "as"), "put_units", obj("task_id", task, "units", obj("scenarios", scenarios),
		"expected_revision", need(read, "revision"), "reason", str(step, "reason")))
}

// approveWaiting is the owner approving what waits in the task.
func (s *shop) approveWaiting(task string, t, step J) {
	drafts := s.waiting(task)
	if len(drafts) == 0 {
		fail("nothing waits for a decision in %s", task)
	}
	for _, draft := range drafts {
		s.approve(draft)
	}
}

// branchLogic is the Logic of the task's branch, which the agent asks for after its push: a draft in the task's
// window.
func (s *shop) branchLogic(task string, t, step J) {
	generated(s.call(str(step, "as"), "logic_generate", obj("task_id", task)), []string{"proposed"},
		"the Logic of the branch of "+task)
}

func (s *shop) result(task string, t, step J) {
	code := obj()
	if said(step.Value("summary")) {
		code.Set("summary", str(step, "summary"))
	}
	s.call(str(step, "as"), "record_result", obj("task_id", task, "result", str(step, "text"), "code", code,
		"request_id", s.requestID(), "rules_revision", s.revision()))
}

func (s *shop) ask(task string, t, step J) {
	question := obj("task_id", task, "question", str(step, "question"), "request_id", s.requestID())
	for _, key := range []string{"options", "context"} {
		if said(step.Value(key)) {
			question.Set(key, step.Value(key))
		}
	}
	s.call(str(step, "as"), "ask_owner", question)
}

// draft is an agent's draft of the assumptions: it changes some and adds others, and waits for the owner.
func (s *shop) draft(task string, t, step J) {
	places := map[string]int{} // how many assumptions each group holds
	for _, group := range objects(list(object(s.d, "assumptions"), "groups")) {
		places[str(group, "id")] = len(list(group, "items"))
	}
	var operations []any
	for _, change := range objects(list(step, "changes")) {
		if _, ok := change.Get("update"); ok {
			values := obj()
			for _, key := range change.Keys() {
				if key != "update" {
					values.Set(key, change.Value(key))
				}
			}
			operations = append(operations, obj("op", "update", "kind", "node", "id", str(change, "update"),
				"values", values))
			continue
		}
		item := object(change, "add")
		group := str(item, "group")
		if _, ok := places[group]; !ok {
			fail("the draft of %s adds an assumption to the group %q, which data.json does not have", task, group)
		}
		operations = append(operations, assumption(item, group, places[group]))
		places[group]++
	}
	s.call(str(step, "as"), "propose_map_change", obj("task_id", task, "base_revision", s.revision(),
		"reason", str(step, "reason"), "operations", operations))
}

// with is an object with more keys set, as a copy: a key the object has keeps its place, a new one goes to the end.
func with(o J, kv ...any) J {
	out := obj()
	if o != nil {
		for _, key := range o.Keys() {
			out.Set(key, o.Value(key))
		}
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out.Set(kv[i].(string), kv[i+1])
	}
	return out
}

// node is the operation of a draft that adds a node of the map; parent is the ID of its group, or nil.
func node(id, label, kind string, parent any, x, y int, values J) J {
	return obj("op", "add", "kind", "node", "id", id,
		"values", with(values, "label", label, "type", kind, "parent", parent, "x", x, "y", y))
}

// assumption is an assumption as a node of the map, at its place in its group.
func assumption(item J, group string, place int) J {
	return node(str(item, "id"), str(item, "label"), "assumption", group, 20+260*(place%2), 90+120*(place/2),
		obj("description", str(item, "description"), "rationale", str(item, "rationale")))
}

// addAfter is one change of a plan in the Logic of a scenario: a node added after the node with a label, which is
// looked for in every branch and loop. It gives the nodes with the change, and whether the label was found.
func addAfter(nodes []any, label string, added any) ([]any, bool) {
	for i, item := range nodes {
		n, ok := item.(J)
		if !ok || n == nil {
			continue
		}
		if n.Value("l") == label || n.Value("c") == label {
			return append(append(append([]any{}, nodes[:i+1]...), added), nodes[i+1:]...), true
		}
		inner := []J{n}
		for _, branch := range n.List("br") {
			if b, ok := branch.(J); ok && b != nil {
				inner = append(inner, b)
			}
		}
		for _, holder := range inner {
			if changed, found := addAfter(holder.List("do"), label, added); found {
				holder.Set("do", changed)
				return nodes, true
			}
		}
	}
	return nodes, false
}

// generated stops the story unless a request for the Logic ended as the story needs. The app answers such a request
// also when it made nothing of it: the code has errors in its @logic annotations, or gives the Logic that is
// already there.
func generated(answer any, wanted []string, what string) {
	a, ok := answer.(J)
	if !ok || a == nil {
		heard, plain := answer.(string)
		if !plain {
			heard = ojson.Dumps(answer, -1)
		}
		fail("%s: wanted %s, the app answered %s", what, strings.Join(wanted, " or "), cut(heard, 900))
	}
	for _, status := range wanted {
		if a.String("status") == status {
			return
		}
	}
	// The errors say why nothing was made; the warnings only when there are no errors.
	problems := a.List("problems")
	var errors []any
	for _, p := range problems {
		if problem, ok := p.(J); ok && problem != nil && problem.String("level") == "error" {
			errors = append(errors, p)
		}
	}
	if len(errors) == 0 {
		errors = problems
	}
	heard := []string{a.String("status"), a.String("note")}
	for i, problem := range errors {
		if i == 3 {
			break
		}
		heard = append(heard, ojson.Dumps(problem, -1))
	}
	fail("%s: wanted %s, the app answered %s", what, strings.Join(wanted, " or "), cut(strings.Join(heard, "; "), 900))
}

// load loads both shops into the Tenetmap at url. today is the day the dates of the story are counted from.
func load(root, dataFile, url string, today time.Time, out io.Writer) (err error) {
	defer stopped(&err)
	data, err := readObject(root, dataFile)
	if err != nil {
		return err
	}
	a := &app{url: strings.TrimRight(url, "/"), lang: "en", tokens: map[string]string{},
		client: &http.Client{Timeout: 2 * time.Minute}}
	var others []string
	for _, p := range objects(list(a.get("/api/projects"), "items")) {
		if id := str(p, "id"); id != sample {
			others = append(others, id)
		}
	}
	if len(others) > 0 {
		fail("%s already has the projects %s: the demo needs a fresh instance, and nothing was changed "+
			"(start.sh beside this file starts one)", a.url, strings.Join(others, ", "))
	}
	people := object(data, "people")
	a.post("/api/members", obj("action", "owner", "name", str(people, "owner")))
	humans := texts(list(people, "humans"))
	for _, name := range humans {
		a.post("/api/members", obj("action", "add", "kind", "human", "name", name))
	}
	fmt.Fprintf(out, "people: %s (owner), %s\n", str(people, "owner"), strings.Join(humans, ", "))
	for _, lang := range languages {
		a.lang = lang
		s := newShop(a, root, out, data, lang, today)
		s.project()
		s.planning()
		s.model()
		s.mainLogic()
		for _, t := range objects(list(s.d, "tasks")) {
			s.task(t)
		}
		fmt.Fprintf(out, "%s/?project=%s\n", a.url, s.id)
	}
	return nil
}
