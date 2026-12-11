// Package repoexport exports a project as files for a repository: readable Markdown and the canonical project.json.
// It is the Go version of repo_export.py.
//
// project.json is the document of transfer.Export without the export time, so `tenetmap import` restores the
// project from it in a fresh installation. The Markdown files say the same for people and agents who have no
// Tenetmap: the assumptions with their decisions, the map, every task with its log, and the history. The output
// depends only on the project's data, in a fixed order, so two exports of an unchanged project are the same bytes
// and a new export shows in git as a readable diff.
//
// Like transfer it never holds agent connections, tokens or the project's settings.
package repoexport

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/pydiff"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/transfer"
)

const (
	Directory = "docs/export"  // where the files go in a project's repository
	Marker    = "project.json" // a directory with this file holds an earlier export, which a new one may replace
)

// taskOrder is the order of the groups in tasks.md: the work under way first, then what waits, then closed tasks.
var taskOrder = []string{"in_progress", "review", "blocked", "todo", "triage", "backlog", "done", "canceled"}

var taskStatus = map[string]string{"todo": "To do", "in_progress": "In progress", "blocked": "Blocked",
	"review": "To review", "done": "Done", "triage": "Triage", "backlog": "Backlog", "canceled": "Canceled"}

// countedWhenUsed are statuses the README counts only when a task has one, so a project that never used them exports
// the same README as before they existed.
var countedWhenUsed = map[string]bool{"triage": true, "backlog": true, "canceled": true}

var eventText = map[string]string{
	"task_created": "created the task", "task_claimed": "claimed the task", "task_result": "submitted a result",
	"task_accepted": "accepted the result", "task_changes_requested": "requested changes",
	"task_edited": "edited", "task_moved": "moved the task", "task_deleted": "deleted the task",
	"task_restored": "restored the task", "task_checked": "checked a step", "task_status": "changed the status",
	"task_canceled": "canceled the task", "task_reopened": "reopened the task",
	"task_change_proposed": "proposed a change", "task_change_accepted": "accepted a proposed change",
	"task_change_rejected": "rejected a proposed change", "task_agent_review": "reviewed the task",
	"approved": "approved a draft", "rejected": "rejected a draft", "question_asked": "asked a question",
	"question_answered": "answered a question", "question_dismissed": "dismissed a question",
}

// --- small helpers -------------------------------------------------------------------------------------------------

func get(d jsonval.Dict, key string) any {
	if d == nil {
		return nil
	}
	return d.Value(key)
}

func or(d jsonval.Dict, key string, def any) any {
	if d != nil {
		if v, ok := d.Get(key); ok {
			return v
		}
	}
	return def
}

func dict(v any) jsonval.Dict {
	if d, ok := v.(jsonval.Dict); ok && d != nil {
		return d
	}
	return ojson.NewObject()
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

// text is str(value or "").
func text(v any) string {
	if !jsonval.Truthy(v) {
		return ""
	}
	return jsonval.Str(v)
}

func cell(v any) string {
	return strings.ReplaceAll(strings.Join(jsonval.Split(text(v)), " "), "|", "\\|")
}

func block(v any) string { return jsonval.Strip(text(v)) }

func date(v any) string { return strings.ReplaceAll(jsonval.Slice(text(v), 0, 16), "T", " ") }

// lookup is mapping.get(key, default) of a status table, with str() of a value that is not in it.
func lookup(table map[string]string, v any) string {
	if s, ok := v.(string); ok {
		if t, ok := table[s]; ok {
			return t
		}
	}
	return jsonval.Str(v)
}

func index(items []any) *ojson.Object {
	out := ojson.NewObject()
	for _, item := range items {
		d := dict(item)
		out.Set(jsonval.Str(d.Value("id")), d)
	}
	return out
}

func node(nodes *ojson.Object, key any) jsonval.Dict {
	s, ok := key.(string)
	if !ok {
		return nil
	}
	d, _ := nodes.Value(s).(jsonval.Dict)
	return d
}

func finish(lines []string) string {
	return strings.TrimRightFunc(strings.Join(lines, "\n"), jsonval.IsSpace) + "\n"
}

func splitLines(s string) []string {
	parts := pydiff.SplitLinesKeepEnds(s)
	for i, p := range parts {
		if strings.HasSuffix(p, "\r\n") {
			parts[i] = p[:len(p)-2]
			continue
		}
		r, size := utf8.DecodeLastRuneInString(p)
		switch r {
		case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
			parts[i] = p[:len(p)-size]
		}
	}
	return parts
}

var unsafeFileChar = regexp.MustCompile(`[^A-Za-z0-9._-]`)

func fileID(key any) string { return unsafeFileChar.ReplaceAllString(jsonval.Str(key), "_") }

func orderedTasks(tasks []any) []jsonval.Dict {
	order := map[string]int{}
	for i, s := range taskOrder {
		order[s] = i
	}
	out := store.Dicts(tasks)
	out = append([]jsonval.Dict(nil), out...)
	position := func(t jsonval.Dict) int {
		if s, ok := t.Value("status").(string); ok {
			if i, ok := order[s]; ok {
				return i
			}
		}
		return len(order)
	}
	rank := func(t jsonval.Dict) float64 {
		f, _ := jsonval.Number(t.Value("rank"))
		return f
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if position(a) != position(b) {
			return position(a) < position(b)
		}
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		return jsonval.Str(a.Value("id")) < jsonval.Str(b.Value("id"))
	})
	return out
}

// --- the files -----------------------------------------------------------------------------------------------------

// Document is the canonical data file: the transfer document without the time of the export.
func Document(ctx context.Context, projectID string) (jsonval.Dict, error) {
	data, err := transfer.Export(ctx, projectID)
	if err != nil {
		return nil, err
	}
	data.Delete("exported_at")
	return data, nil
}

// Files are every file of the export, as {path relative to docs/export: text}, in a fixed order.
func Files(ctx context.Context, projectID string) (*ojson.Object, error) {
	data, err := Document(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return Render(data), nil
}

// Render writes the files of an export document.
func Render(data jsonval.Dict) *ojson.Object {
	project := dict(data.Value("project"))
	tasks := orderedTasks(list(or(project, "tasks", []any{})))
	out := ojson.NewObject()
	out.Set("README.md", readme(data, tasks))
	out.Set("assumptions.md", assumptions(project))
	out.Set("map.md", mapFile(project))
	systemFiles(out, project)
	out.Set("tasks.md", taskIndex(project, tasks))
	if plan := planFile(project); plan != "" {
		out.Set("plan.md", plan)
	}
	out.Set("history.md", history(data))
	out.Set(Marker, ojson.Dumps(data, 1)+"\n")
	for _, task := range tasks {
		out.Set("tasks/"+fileID(task.Value("id"))+".md", taskFile(project, task))
	}
	for _, n := range projectRules(project) {
		out.Set("assumptions/"+fileID(n.Value("id"))+".md", assumptionFile(project, n))
	}
	// The assumptions of the services come next, the same ones the Export .md of the Assumptions page lists.
	if units := systemModel(project); units != nil {
		for _, s := range servicesOf(units) {
			for _, a := range store.Dicts(list(s.Value("as"))) {
				if id := jsonval.Str(a.Value("id")); jsonval.Truthy(a.Value("id")) {
					if _, taken := out.Get("assumptions/" + fileID(id) + ".md"); !taken {
						out.Set("assumptions/"+fileID(id)+".md", serviceAssumptionFile(s, a, len(functionsOf(units, s)) > 0))
					}
				}
			}
		}
	}
	return out
}

// serviceAssumptionFile is one assumption of a service as a file with front matter, like an assumption of the project:
// its level is service, its element the service's address and its state that of the model (in the code, planned…).
func serviceAssumptionFile(s jsonval.Dict, a jsonval.Dict, hasPage bool) string {
	title := text(a.Value("t"))
	front := []string{"---", "id: " + jsonval.Str(a.Value("id")), "title: " + yamlString(title), "status: accepted",
		"level: service", "element: u-" + jsonval.Str(s.Value("id")), "place: " + yamlString(text(s.Value("n"))),
		"state: " + lookup(stateName, or(a, "v", "zal"))}
	if src := cell(a.Value("src")); src != "" {
		front = append(front, "source: "+yamlString(src))
	}
	page := "../system.md"
	if hasPage {
		page = "../" + serviceFile(s)
	}
	lines := append(front, "---", "", "# "+title, "", "Service ["+text(s.Value("n"))+"]("+page+")", "")
	if d := block(a.Value("d")); d != "" {
		lines = append(lines, headingLevels(d, 2), "")
	}
	if r := block(a.Value("why")); r != "" && !strings.Contains(block(a.Value("d")), r) {
		lines = append(lines, "## Rationale", "", headingLevels(r, 3), "")
	}
	return finish(lines)
}

// projectRules are the assumptions of the project in the order of the map, the same set as assumptions.md.
func projectRules(project jsonval.Dict) []jsonval.Dict {
	nodes := index(list(project.Value("nodes")))
	var out []jsonval.Dict
	for _, rule := range store.Dicts(store.ProjectAssumptions(list(project.Value("nodes")), list(project.Value("edges")))) {
		if n := node(nodes, rule.Value("id")); n != nil {
			out = append(out, n)
		}
	}
	return out
}

// headingLevels moves the headings of a Markdown text so the highest of them gets the given level; fenced code stays.
func headingLevels(markdown string, top int) string {
	lines := splitLines(markdown)
	fence, least := false, 7
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fence = !fence
		} else if level := headingLevel(l); !fence && level > 0 && level < least {
			least = level
		}
	}
	if least == 7 {
		return markdown
	}
	fence = false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fence = !fence
		} else if level := headingLevel(l); !fence && level > 0 {
			lines[i] = strings.Repeat("#", min(6, level-least+top)) + l[level:]
		}
	}
	return strings.Join(lines, "\n")
}

func headingLevel(line string) int {
	n := len(line) - len(strings.TrimLeft(line, "#"))
	if n == 0 || n > 6 || len(line) == n || line[n] != ' ' {
		return 0
	}
	return n
}

// assumptionFile is one assumption as a file with front matter, ready to be committed next to the code: the same text
// on every export of the same revision.
func assumptionFile(project jsonval.Dict, n jsonval.Dict) string {
	nodes := index(list(project.Value("nodes")))
	status := n.Value("status")
	if !jsonval.Truthy(status) {
		status = "accepted"
	}
	front := []string{"---", "id: " + jsonval.Str(n.Value("id")), "title: " + yamlString(text(n.Value("label"))),
		"status: " + jsonval.Str(status), "level: project"}
	if parent := n.Value("parent"); jsonval.Truthy(parent) {
		front = append(front, "element: "+jsonval.Str(parent), "place: "+yamlString(path(nodes, parent)))
	}
	if jsonval.Truthy(n.Value("decided")) {
		front = append(front, "date: "+jsonval.Str(n.Value("decided")))
	}
	if successor := n.Value("superseded_by"); jsonval.Truthy(successor) {
		front = append(front, "superseded_by: "+jsonval.Str(successor))
	}
	front = append(front, "---", "") // no revision: a file changes only when its assumption does
	lines := append(front, "# "+jsonval.Str(n.Value("label")), "")
	if successor := n.Value("superseded_by"); jsonval.Truthy(successor) {
		label := text(or(node(nodes, successor), "label", ""))
		if label == "" {
			label = jsonval.Str(successor)
		}
		lines = append(lines, "Superseded by ["+label+"]("+fileID(successor)+".md).", "")
	}
	if d := block(n.Value("description")); d != "" {
		lines = append(lines, headingLevels(d, 2), "")
	}
	if r := block(n.Value("rationale")); r != "" && !strings.Contains(block(n.Value("description")), r) {
		lines = append(lines, "## Rationale", "", headingLevels(r, 3), "")
	}
	return finish(lines)
}

// yamlString quotes a value of the front matter.
func yamlString(s string) string { return ojson.Dumps(s, 0) }

func readme(data jsonval.Dict, tasks []jsonval.Dict) string {
	project := dict(data.Value("project"))
	nodes := store.Dicts(list(project.Value("nodes")))
	var assumptionCount int
	for _, n := range nodes {
		if n.Value("type") == "assumption" {
			assumptionCount++
		}
	}
	counts := map[string]int{}
	for _, t := range tasks {
		if s, ok := t.Value("status").(string); ok {
			counts[s]++
		}
	}
	last := ""
	historyList := list(or(project, "history", []any{}))
	for _, e := range historyList {
		if t := text(get(dict(e), "time")); t > last {
			last = t
		}
	}
	id, name, revision := jsonval.Str(project.Value("id")), jsonval.Str(project.Value("name")), jsonval.Str(project.Value("revision"))
	changed := ""
	if last != "" {
		changed = ", with the last recorded change from " + date(last)
	}
	var statusCounts []string
	for _, s := range taskOrder {
		if countedWhenUsed[s] && counts[s] == 0 {
			continue
		}
		statusCounts = append(statusCounts, fmt.Sprintf("%s %d", strings.ToLower(taskStatus[s]), counts[s]))
	}
	lines := []string{
		"# " + name + ": project export",
		"",
		"An export of the Tenetmap project `" + id + "` at revision " + revision + changed + ". " +
			"The project in Tenetmap is the source of truth: change it there and export it again " +
			"with `tenetmap export --project " + id + " --md " + Directory + "` or **Export** in the project menu. " +
			"Do not edit these files by hand. The export is handed over as a zip or a directory outside git: " +
			"keep `" + Directory + "/` in `.gitignore`, so the project's data does not enter the repository's history.",
		"",
		"| File | What it holds |",
		"|---|---|",
		fmt.Sprintf("| [assumptions.md](assumptions.md) | %d assumptions with their status, rationale and changes |", assumptionCount),
		"| [assumptions/](assumptions/) | each assumption of the project and of its services as its own file with front matter (id, title, status, level, element, place, date; a service's also state and source) |",
		fmt.Sprintf("| [map.md](map.md) | %d elements of the project and %d arrows, as a tree |", len(nodes), len(list(project.Value("edges")))),
	}
	if units := systemModel(project); units != nil {
		lines = append(lines,
			fmt.Sprintf("| [system.md](system.md) | the System: %d services and the exchanges between them, with Mermaid diagrams |",
				len(servicesOf(units))),
			"| [system/](system/) | one page per program: its threads and functions, each with a sequence diagram of its steps |")
	}
	lines = append(lines,
		fmt.Sprintf("| [tasks.md](tasks.md) | %d tasks: ", len(tasks))+strings.Join(statusCounts, ", ")+" |",
		taskFilesRow,
		fmt.Sprintf("| [history.md](history.md) | %d history entries and %d drafts with their review decisions |",
			len(historyList), len(list(data.Value("drafts")))),
		"| ["+Marker+"]("+Marker+") | the canonical data: the whole project for `tenetmap import` |",
		"",
		"## Import the project into your own Tenetmap",
		"",
		"1. Start Tenetmap, e.g. `docker compose up -d` in a checkout of Tenetmap, and open http://127.0.0.1:8765.",
		"2. Unpack the zip you got at the root of the project's repository, so the files land in `"+Directory+"`, "+
			"and run `tenetmap import "+Directory+"` (`curl -fsS http://127.0.0.1:8765/install.sh | sh` installs "+
			"`tenetmap`). `tenetmap import` "+
			"also takes the zip itself. Add `--dry-run` to only check the file, and `--as ID` to import a copy under "+
			"another project ID.",
		"3. Open http://127.0.0.1:8765/?project="+id+". Drafts that waited for review still wait.",
		"",
		"The files hold no tokens, agent connections or project settings. Connect agents of your own with "+
			"`tenetmap connect --project "+id+"` in the project's repository.",
		"",
		"## Where an agent reads the project",
		"",
		"- **Tenetmap first.** An agent reads the assumptions and tasks from Tenetmap: over MCP (`get_rules`, "+
			"`list_work`, `get_task`), and without MCP with `tenetmap rules` or over the HTTP API. With the repository "+
			"connected (`tenetmap connect`) it gets the binding assumptions at the start of each session.",
		"- **This export when Tenetmap is out of reach.** If `"+Directory+"` is there, the agent reads it as a "+
			"read-only copy: [assumptions.md](assumptions.md) first (assumptions with the status *accepted* bind the "+
			"work), then [tasks.md](tasks.md) for what is in progress and what waits, and the file of a task for its "+
			"context and log.",
		"- **The copy can be out of date.** The first line of this file gives the revision of the project and the time of the "+
			"last recorded change. Check with the owner before relying on an old copy.",
		"- **Changes go back to Tenetmap.** The agent does not edit these files. It writes its progress, decisions and "+
			"proposed changes of assumptions or tasks in the commit message or the pull request, so a person or an agent "+
			"with access enters them into Tenetmap.",
		"",
	)
	if holds := planContents(project); holds != "" {
		// The plan follows the task files in the table; a project without planning data keeps its README as it was.
		lines = slices.Insert(lines, slices.Index(lines, taskFilesRow)+1, "| [plan.md](plan.md) | "+holds+" |")
	}
	return strings.Join(lines, "\n")
}

const taskFilesRow = "| [tasks/](tasks/) | one file per task: description, acceptance criterion, result and the whole log |"

// --- assumptions ---------------------------------------------------------------------------------------------------

func path(nodes *ojson.Object, key any) string {
	var names []string
	seen := map[string]bool{}
	n := node(nodes, key)
	for n != nil && jsonval.Truthy(n.Value("parent")) {
		parent, isString := n.Value("parent").(string)
		if !isString || seen[parent] {
			break
		}
		seen[parent] = true
		n = node(nodes, parent)
		if n != nil {
			names = append(names, jsonval.Str(n.Value("label")))
		}
	}
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}
	return strings.Join(names, " / ")
}

type change struct{ event, change jsonval.Dict }

// changesOf are the approved drafts that changed an element, oldest first.
func changesOf(historyList []any, key any) []change {
	var found []change
	for _, e := range historyList {
		event := dict(e)
		if event.Value("event") != "approved" {
			continue
		}
		for _, c := range list(event.Value("changes")) {
			if jsonval.Equal(get(dict(c), "id"), key) {
				found = append(found, change{event, dict(c)})
				break
			}
		}
	}
	return found
}

func changeKind(c jsonval.Dict) string {
	if c.Value("before") == nil {
		return "added"
	}
	if c.Value("after") == nil {
		return "removed"
	}
	before, after := dict(c.Value("before")), dict(c.Value("after"))
	keys := map[string]bool{}
	for _, k := range before.Keys() {
		keys[k] = true
	}
	for _, k := range after.Keys() {
		keys[k] = true
	}
	var fields []string
	for k := range keys {
		if k != "x" && k != "y" && !jsonval.Equal(before.Value(k), after.Value(k)) {
			fields = append(fields, k)
		}
	}
	if len(fields) == 0 {
		return "moved"
	}
	sort.Strings(fields)
	return "changed " + strings.Join(fields, ", ")
}

func assumptions(project jsonval.Dict) string {
	nodes := index(list(project.Value("nodes")))
	historyList := list(or(project, "history", []any{}))
	groups := ojson.NewObject()
	for _, n := range store.Dicts(list(project.Value("nodes"))) {
		if n.Value("type") == "assumption" {
			k := ojson.DumpsCompact(n.Value("parent"))
			items, _ := groups.Value(k).([]jsonval.Dict)
			groups.Set(k, append(items, n))
		}
	}
	binding, total := 0, 0
	for _, k := range groups.Keys() {
		for _, n := range groups.Value(k).([]jsonval.Dict) {
			total++
			if store.Binding(n) {
				binding++
			}
		}
	}
	lines := []string{"# Assumptions of " + jsonval.Str(project.Value("name")), "",
		fmt.Sprintf("%d of %d assumptions bind the work (status *accepted*). A proposal does not bind yet, ", binding, total) +
			"a superseded assumption no longer does.", ""}
	for _, k := range groups.Keys() {
		items := groups.Value(k).([]jsonval.Dict)
		parent := items[0].Value("parent")
		group := node(nodes, parent)
		title, where := "Without a group", ""
		if group != nil {
			title = jsonval.Str(group.Value("label"))
			where = path(nodes, parent)
		}
		lines = append(lines, "## "+title, "")
		if where != "" {
			lines = append(lines, "In "+where+".", "")
		}
		if group != nil && block(group.Value("description")) != "" {
			lines = append(lines, block(group.Value("description")), "")
		}
		for _, n := range items {
			status := n.Value("status")
			if !jsonval.Truthy(status) {
				status = "accepted"
			}
			head := "`" + jsonval.Str(n.Value("id")) + "` · status: **" + jsonval.Str(status) + "**"
			if jsonval.Truthy(n.Value("decided")) {
				head += " · decided " + jsonval.Str(n.Value("decided"))
			}
			lines = append(lines, `<a id="`+jsonval.Str(n.Value("id"))+`"></a>`, "### "+jsonval.Str(n.Value("label")), "", head, "")
			if successor := n.Value("superseded_by"); jsonval.Truthy(successor) {
				label := text(or(node(nodes, successor), "label", ""))
				if label == "" {
					label = jsonval.Str(successor)
				}
				lines = append(lines, "Superseded by ["+label+"](#"+jsonval.Str(successor)+").", "")
			}
			if block(n.Value("description")) != "" {
				lines = append(lines, headingLevels(block(n.Value("description")), 4), "")
			}
			if block(n.Value("rationale")) != "" {
				lines = append(lines, "**Rationale:** "+block(n.Value("rationale")), "")
			}
			for _, t := range list(n.Value("assumptions")) {
				lines = append(lines, "- "+cell(t))
			}
			if jsonval.Truthy(n.Value("assumptions")) {
				lines = append(lines, "")
			}
			if changes := changesOf(historyList, n.Value("id")); len(changes) > 0 {
				lines = append(lines, "Changes:")
				for _, c := range changes {
					reviewer := c.event.Value("reviewer")
					if !jsonval.Truthy(reviewer) {
						reviewer = or(c.event, "actor", "?")
					}
					lines = append(lines, "- revision "+jsonval.Str(c.event.Value("revision"))+", "+date(c.event.Value("time"))+": "+
						changeKind(c.change)+"; draft by "+jsonval.Str(or(c.event, "author", "?"))+", approved by "+
						jsonval.Str(reviewer)+". "+cell(c.event.Value("reason")))
				}
				lines = append(lines, "")
			}
		}
	}
	return finish(lines)
}

// --- the map -------------------------------------------------------------------------------------------------------

func mapFile(project jsonval.Dict) string {
	nodes := index(list(project.Value("nodes")))
	const root = "\x00"
	children := map[string][]jsonval.Dict{}
	for _, n := range store.Dicts(list(project.Value("nodes"))) {
		parent := root
		if p, ok := n.Value("parent").(string); ok && nodes.Value(p) != nil {
			parent = p
		}
		children[parent] = append(children[parent], n)
	}
	outgoing := map[string][]jsonval.Dict{}
	for _, e := range store.Dicts(list(project.Value("edges"))) {
		k := jsonval.Str(e.Value("source"))
		outgoing[k] = append(outgoing[k], e)
	}
	tasksAt := map[string][]jsonval.Dict{}
	for _, t := range orderedTasks(list(or(project, "tasks", []any{}))) {
		for _, a := range list(t.Value("anchors")) {
			k := jsonval.Str(a)
			tasksAt[k] = append(tasksAt[k], t)
		}
	}
	lines := []string{"# Map of " + jsonval.Str(project.Value("name")), "",
		"Revision " + jsonval.Str(project.Value("revision")) + ". Elements nest as in the project; arrows are listed at the element they " +
			"start from. Assumptions are described in [assumptions.md](assumptions.md).", ""}
	seen := map[string]bool{}
	var element func(n jsonval.Dict, depth int)
	element = func(n jsonval.Dict, depth int) {
		id := jsonval.Str(n.Value("id"))
		if seen[id] {
			return
		}
		seen[id] = true
		if n.Value("type") == "assumption" {
			line := strings.Repeat("  ", max(depth-2, 0)) + "- assumption [" + jsonval.Str(n.Value("label")) + "](assumptions.md#" + id +
				") `" + id + "`"
			if jsonval.Truthy(n.Value("status")) {
				line += " (" + jsonval.Str(n.Value("status")) + ")"
			}
			lines = append(lines, line)
			return
		}
		if last := lines[len(lines)-1]; strings.HasPrefix(last, "- ") || strings.HasPrefix(last, "  ") {
			lines = append(lines, "")
		}
		lines = append(lines, `<a id="`+id+`"></a>`, strings.Repeat("#", min(depth, 6))+" "+jsonval.Str(n.Value("label")), "")
		kind := jsonval.Str(n.Value("type"))
		if jsonval.Truthy(n.Value("diagram_kind")) {
			kind += " (" + jsonval.Str(n.Value("diagram_kind")) + ")"
		}
		facts := []string{"`" + id + "`", kind}
		for _, f := range []string{"owner", "actors", "tags"} {
			v := n.Value(f)
			if !jsonval.Truthy(v) {
				continue
			}
			if l, ok := v.([]any); ok {
				parts := make([]string, len(l))
				for i, x := range l {
					parts[i] = jsonval.Str(x)
				}
				facts = append(facts, f+": "+strings.Join(parts, ", "))
			} else {
				facts = append(facts, f+": "+jsonval.Str(v))
			}
		}
		lines = append(lines, strings.Join(facts, " · "), "")
		if block(n.Value("description")) != "" {
			lines = append(lines, block(n.Value("description")), "")
		}
		if jsonval.Truthy(n.Value("assumptions")) {
			lines = append(lines, "Assumptions of this element:")
			for _, t := range list(n.Value("assumptions")) {
				lines = append(lines, "- "+cell(t))
			}
			lines = append(lines, "")
		}
		for _, e := range outgoing[id] {
			target := jsonval.Str(or(node(nodes, e.Value("target")), "label", e.Value("target")))
			var parts []string
			for _, p := range []any{e.Value("label"), e.Value("condition")} {
				if jsonval.Truthy(p) {
					parts = append(parts, cell(p))
				}
			}
			line := "- → [" + target + "](#" + jsonval.Str(e.Value("target")) + ")"
			if len(parts) > 0 {
				line += " (" + strings.Join(parts, ", ") + ")"
			}
			if jsonval.Truthy(e.Value("description")) {
				line += ": " + cell(e.Value("description"))
			}
			lines = append(lines, line)
		}
		if len(outgoing[id]) > 0 {
			lines = append(lines, "")
		}
		for _, t := range tasksAt[id] {
			lines = append(lines, "- task ["+cell(t.Value("label"))+"](tasks/"+fileID(t.Value("id"))+".md) ("+
				lookup(taskStatus, t.Value("status"))+")")
		}
		if len(tasksAt[id]) > 0 {
			lines = append(lines, "")
		}
		for _, child := range children[id] {
			element(child, depth+1)
		}
	}
	for _, n := range children[root] {
		element(n, 2)
	}
	return finish(lines)
}

// --- tasks ---------------------------------------------------------------------------------------------------------

func anchorLinks(nodes *ojson.Object, anchors []any, prefix string) string {
	parts := make([]string, len(anchors))
	for i, a := range anchors {
		label := or(node(nodes, a), "label", a)
		parts[i] = "[" + cell(label) + "](" + prefix + "map.md#" + jsonval.Str(a) + ")"
	}
	return strings.Join(parts, ", ")
}

func taskIndex(project jsonval.Dict, tasks []jsonval.Dict) string {
	nodes := index(list(project.Value("nodes")))
	lines := []string{"# Tasks of " + jsonval.Str(project.Value("name")), "",
		"Grouped by status; To do is in the order agents take the work. Each task has its own file with the " +
			"description, the acceptance criterion and the log.", ""}
	for _, status := range taskOrder {
		var group []jsonval.Dict
		for _, t := range tasks {
			if t.Value("status") == status {
				group = append(group, t)
			}
		}
		if len(group) == 0 {
			continue
		}
		lines = append(lines, fmt.Sprintf("## %s (%d)", taskStatus[status], len(group)), "",
			"| Task | Assignee | Priority | Map elements |", "|---|---|---|---|")
		for _, t := range group {
			lines = append(lines, "| ["+cell(t.Value("label"))+"](tasks/"+fileID(t.Value("id"))+".md) `"+jsonval.Str(t.Value("id"))+"` | "+
				cell(text(t.Value("owner")))+" | "+cell(text(t.Value("priority")))+" | "+
				anchorLinks(nodes, list(t.Value("anchors")), "")+" |")
		}
		lines = append(lines, "")
	}
	trash := store.Dicts(list(project.Value("trash")))
	if len(trash) > 0 {
		lines = append(lines, "## Deleted", "", "Kept in the trash for 30 days and in project.json.", "")
		sorted := append([]jsonval.Dict(nil), trash...)
		sort.SliceStable(sorted, func(i, j int) bool { return jsonval.Str(sorted[i].Value("id")) < jsonval.Str(sorted[j].Value("id")) })
		for _, t := range sorted {
			lines = append(lines, "- `"+jsonval.Str(t.Value("id"))+"` "+cell(t.Value("label"))+", deleted by "+
				jsonval.Str(or(t, "deleted_by", "?"))+" on "+date(t.Value("deleted_at")))
		}
		lines = append(lines, "")
	}
	return finish(lines)
}

func taskFile(project jsonval.Dict, task jsonval.Dict) string {
	nodes := index(list(project.Value("nodes")))
	tasks := index(list(or(project, "tasks", []any{})))
	id := jsonval.Str(task.Value("id"))
	lines := []string{"# " + jsonval.Str(task.Value("label")), "", "`" + id + "` · **" + lookup(taskStatus, task.Value("status")) + "**", ""}
	labels := []string{}
	for _, l := range list(task.Value("labels")) {
		labels = append(labels, jsonval.Str(l))
	}
	accepted := ""
	if jsonval.Truthy(task.Value("accepted_by")) {
		accepted = jsonval.Str(task.Value("accepted_by")) + ", " + date(task.Value("accepted_at"))
	}
	canceled := ""
	if jsonval.Truthy(task.Value("canceled_by")) {
		canceled = jsonval.Str(task.Value("canceled_by")) + ", " + date(task.Value("canceled_at"))
	}
	// An estimate of 0 is a real estimate, so it is written as text and only a missing one is left out.
	estimate := ""
	if v := task.Value("estimate"); v != nil {
		estimate = jsonval.Str(v)
	}
	facts := []struct {
		name  string
		value any
	}{{"Assignee", task.Value("owner")}, {"Reviewer", task.Value("reviewer")}, {"Created by", task.Value("created_by")},
		{"Priority", task.Value("priority")}, {"Estimate", estimate}, {"Iteration", cycleOf(project, task)},
		{"Milestone", or(node(index(list(project.Value("milestones"))), task.Value("milestone")), "name",
			task.Value("milestone"))}, {"Labels", strings.Join(labels, ", ")},
		{"Start", task.Value("start")}, {"Due", task.Value("due")}, {"Accepted", accepted}, {"Canceled", canceled}}
	for _, f := range facts {
		if jsonval.Truthy(f.value) {
			lines = append(lines, "- "+f.name+": "+cell(f.value))
		}
	}
	lines = append(lines, "- Map elements: "+anchorLinks(nodes, list(task.Value("anchors")), "../"))
	taskLinks := func(ids []any) string {
		parts := make([]string, len(ids))
		for i, d := range ids {
			label := or(node(tasks, d), "label", d)
			parts[i] = "[" + cell(label) + "](" + fileID(d) + ".md)"
		}
		return strings.Join(parts, ", ")
	}
	if depends := list(task.Value("depends")); len(depends) > 0 {
		lines = append(lines, "- Requires: "+taskLinks(depends))
	}
	if related := list(task.Value("related")); len(related) > 0 {
		lines = append(lines, "- Related: "+taskLinks(related))
	}
	for _, ref := range list(task.Value("code_ref")) {
		r := dict(ref)
		code := cell(or(r, "repo", "")) + " · " + cell(or(r, "branch", ""))
		if c := or(r, "commit", ""); c != "" {
			code += " · " + cell(c)
		}
		lines = append(lines, "- Code: "+code)
	}
	if task.Value("no_code") == true {
		lines = append(lines, "- Code: none (the task changes nothing in a repository)")
	}
	if jsonval.Truthy(task.Value("duplicate_of")) {
		lines = append(lines, "- Duplicate of: "+taskLinks([]any{task.Value("duplicate_of")}))
	}
	lines = append(lines, "")
	for _, s := range []struct{ title, field string }{{"Description", "description"}, {"Acceptance criterion", "criteria"}} {
		if b := block(task.Value(s.field)); b != "" {
			lines = append(lines, "## "+s.title, "", b, "")
		}
	}
	if checklist := list(task.Value("checklist")); len(checklist) > 0 {
		lines = append(lines, "## Steps", "")
		for _, item := range checklist {
			mark := " "
			if jsonval.Truthy(get(dict(item), "done")) {
				mark = "x"
			}
			lines = append(lines, "- ["+mark+"] "+cell(get(dict(item), "text")))
		}
		lines = append(lines, "")
	}
	if b := block(task.Value("result")); b != "" {
		lines = append(lines, "## Result", "", b, "")
	}
	if code := dict(task.Value("code")); code.Len() > 0 {
		lines = append(lines, "## Changes in code", "")
		for _, c := range list(code.Value("commits")) {
			lines = append(lines, "- commit "+cell(c))
		}
		if jsonval.Truthy(code.Value("pull_request")) {
			lines = append(lines, "- pull request "+cell(code.Value("pull_request")))
		}
		if b := block(code.Value("summary")); b != "" {
			lines = append(lines, "", b)
		}
		lines = append(lines, "")
	}
	if b := block(task.Value("review_feedback")); b != "" {
		lines = append(lines, "## Requested changes", "", b, "")
	}
	var log []jsonval.Dict
	for _, e := range list(or(project, "history", []any{})) {
		if jsonval.Equal(get(dict(e), "task_id"), task.Value("id")) {
			log = append(log, dict(e))
		}
	}
	if len(log) > 0 {
		lines = append(lines, "## Log", "")
		for _, e := range log {
			lines = append(append(lines, logEntry(e)...), "")
		}
	}
	return finish(lines)
}

func logEntry(event jsonval.Dict) []string {
	head := "**" + date(event.Value("time")) + " · " + jsonval.Str(or(event, "actor", "?")) + "**"
	kind := event.Value("event")
	if kind == "task_comment" {
		label := event.Value("kind")
		if !jsonval.Truthy(label) {
			label = "comment"
		}
		extra := []string{jsonval.Str(label)}
		if jsonval.Truthy(event.Value("minutes")) {
			extra = append(extra, jsonval.Str(event.Value("minutes"))+" min")
		}
		if jsonval.Truthy(event.Value("reply_to")) {
			extra = append(extra, "reply to "+jsonval.Str(event.Value("reply_to")))
		}
		if jsonval.Truthy(event.Value("edited_at")) {
			extra = append(extra, "edited")
		}
		body := block(event.Value("comment"))
		if jsonval.Truthy(event.Value("deleted_at")) {
			body = "*(deleted)*"
		}
		return []string{head + " · " + strings.Join(extra, ", ") + " · `" + jsonval.Str(or(event, "comment_id", "")) + "`", "", quote(body)}
	}
	detail := lookup(eventText, kind)
	if kind == "task_edited" && jsonval.Truthy(event.Value("fields")) {
		parts := []string{}
		for _, f := range list(event.Value("fields")) {
			parts = append(parts, jsonval.Str(f))
		}
		detail += " " + strings.Join(parts, ", ")
	}
	if (kind == "task_moved" || kind == "task_status") && jsonval.Truthy(event.Value("status")) {
		detail += " to " + lookup(taskStatus, event.Value("status"))
	}
	if kind == "task_reopened" && jsonval.Truthy(event.Value("after")) {
		detail += " to " + lookup(taskStatus, event.Value("after"))
	}
	if kind == "task_canceled" && jsonval.Truthy(event.Value("duplicate_of")) {
		detail += " as a duplicate of `" + jsonval.Str(event.Value("duplicate_of")) + "`"
	}
	if kind == "task_checked" {
		state := "not done"
		if jsonval.Truthy(event.Value("done")) {
			state = "done"
		}
		detail += " (" + state + "): " + cell(event.Value("text"))
	}
	lines := []string{head + " · " + detail}
	for _, f := range []string{"result", "feedback", "reason", "note", "summary"} {
		if b := block(event.Value(f)); b != "" {
			lines = append(lines, "", quote(b))
		}
	}
	if kind == "task_agent_review" && jsonval.Truthy(event.Value("verdict")) {
		lines[0] += ": " + jsonval.Str(event.Value("verdict"))
	}
	return lines
}

func quote(t string) string {
	if t == "" {
		return ">"
	}
	var out []string
	for _, line := range splitLines(t) {
		if line == "" {
			out = append(out, ">")
		} else {
			out = append(out, "> "+line)
		}
	}
	return strings.Join(out, "\n")
}

// --- the plan ------------------------------------------------------------------------------------------------------

// cycleOf names the iteration of a task by its number and name, e.g. "3 (Launch)"; "" for a task without one.
func cycleOf(project, task jsonval.Dict) string {
	id := task.Value("cycle")
	if !jsonval.Truthy(id) {
		return ""
	}
	c := node(index(list(project.Value("cycles"))), id)
	if c == nil {
		return jsonval.Str(id)
	}
	name := jsonval.Str(c.Value("number"))
	if jsonval.Truthy(c.Value("name")) {
		name += " (" + jsonval.Str(c.Value("name")) + ")"
	}
	return name
}

var healthText = map[string]string{"on_track": "on track", "at_risk": "at risk", "off_track": "off track"}

// counted is "1 iteration" or "3 iterations".
func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// planContents says what plan.md holds, for the README; "" when the project has no planning data, so the export of
// a project that never planned has neither the file nor the line.
func planContents(project jsonval.Dict) string {
	var parts []string
	if dict(project.Value("about")).Len() > 0 {
		parts = append(parts, "the project's summary")
	}
	for _, p := range []struct{ field, one, many string }{{"updates", "status update", "status updates"},
		{"cycles", "iteration", "iterations"}, {"milestones", "milestone", "milestones"}} {
		if n := len(list(project.Value(p.field))); n > 0 {
			parts = append(parts, counted(n, p.one, p.many))
		}
	}
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// planFile is plan.md: the about card, the status updates (newest first), the iterations and the milestones with the
// number of their tasks. Saved views belong to the interface and stay in project.json only.
func planFile(project jsonval.Dict) string {
	if planContents(project) == "" {
		return ""
	}
	tasks := store.Dicts(list(or(project, "tasks", []any{})))
	tasksIn := func(field string, id any) int {
		n := 0
		for _, t := range tasks {
			if jsonval.Equal(t.Value(field), id) {
				n++
			}
		}
		return n
	}
	lines := []string{"# Plan of " + jsonval.Str(project.Value("name")), ""}
	if about := dict(project.Value("about")); about.Len() > 0 {
		if b := block(about.Value("summary")); b != "" {
			lines = append(lines, b, "")
		}
		var facts []string
		for _, f := range []struct{ name, field string }{{"Status", "status"}, {"Lead", "lead"}, {"Start", "start"},
			{"Target", "target"}} {
			if jsonval.Truthy(about.Value(f.field)) {
				facts = append(facts, "- "+f.name+": "+cell(about.Value(f.field)))
			}
		}
		if len(facts) > 0 {
			lines = append(append(lines, facts...), "")
		}
		if b := block(about.Value("description")); b != "" {
			lines = append(lines, b, "")
		}
	}
	if updates := store.Dicts(list(project.Value("updates"))); len(updates) > 0 {
		lines = append(lines, "## Status updates", "", "Newest first.", "")
		for i := len(updates) - 1; i >= 0; i-- {
			u := updates[i]
			lines = append(lines, "**"+date(u.Value("time"))+" · "+jsonval.Str(or(u, "author", "?"))+" · "+
				lookup(healthText, u.Value("health"))+"**", "", quote(block(u.Value("text"))), "")
		}
	}
	if cycles := store.Dicts(list(project.Value("cycles"))); len(cycles) > 0 {
		lines = append(lines, "## Iterations", "", "| Iteration | Name | Start | End | Tasks |",
			"|---|---|---|---|---|")
		for _, c := range cycles {
			lines = append(lines, fmt.Sprintf("| %s | %s | %s | %s | %d |", cell(c.Value("number")), cell(c.Value("name")),
				cell(c.Value("start")), cell(c.Value("end")), tasksIn("cycle", c.Value("id"))))
		}
		lines = append(lines, "")
	}
	if milestones := store.Dicts(list(project.Value("milestones"))); len(milestones) > 0 {
		lines = append(lines, "## Milestones", "", "| Milestone | Target | Tasks | Description |", "|---|---|---|---|")
		for _, m := range milestones {
			lines = append(lines, fmt.Sprintf("| %s | %s | %d | %s |", cell(m.Value("name")), cell(m.Value("target")),
				tasksIn("milestone", m.Value("id")), cell(m.Value("description"))))
		}
		lines = append(lines, "")
	}
	return finish(lines)
}

// --- history and drafts --------------------------------------------------------------------------------------------

func history(data jsonval.Dict) string {
	project := dict(data.Value("project"))
	lines := []string{"# History of " + jsonval.Str(project.Value("name")), "",
		"Every event of the project, oldest first. The task files show the log of each task in full.", ""}
	for _, e := range list(or(project, "history", []any{})) {
		event := dict(e)
		kind := event.Value("event")
		subject := event.Value("label")
		for _, k := range []string{"task_id", "proposal_id"} {
			if !jsonval.Truthy(subject) {
				subject = event.Value(k)
			}
		}
		if !jsonval.Truthy(subject) {
			subject = ""
		}
		line := "- " + date(event.Value("time")) + " · r" + jsonval.Str(event.Value("revision")) + " · " +
			jsonval.Str(or(event, "actor", "?")) + " · " + lookup(eventText, kind)
		if jsonval.Truthy(event.Value("task_id")) {
			line += " · [" + cell(subject) + "](tasks/" + fileID(event.Value("task_id")) + ".md)"
		} else if jsonval.Truthy(subject) {
			line += " · " + cell(subject)
		}
		lines = append(lines, line)
		if kind == "approved" || kind == "rejected" {
			if block(event.Value("reason")) != "" {
				lines = append(lines, "  - reason: "+cell(event.Value("reason")))
			}
			for _, c := range list(event.Value("changes")) {
				ch := dict(c)
				after := ch.Value("after")
				if !jsonval.Truthy(after) {
					after = ch.Value("before")
				}
				lines = append(lines, "  - "+jsonval.Str(or(ch, "kind", "element"))+" `"+jsonval.Str(ch.Value("id"))+"` "+
					cell(or(dict(after), "label", ""))+": "+changeKind(ch))
			}
		}
	}
	lines = append(lines, "", "## Drafts", "", "Proposed changes of the project, with every version and the review decisions.", "")
	for _, d := range list(data.Value("drafts")) {
		draft := dict(d)
		versions := list(draft.Value("versions"))
		latest := ojson.NewObject()
		if len(versions) > 0 {
			latest = dict(get(dict(versions[len(versions)-1]), "body"))
		}
		title := cell(latest.Value("reason"))
		if title == "" {
			title = jsonval.Str(draft.Value("id"))
		}
		lines = append(lines, "### "+title, "",
			fmt.Sprintf("`%s` · **%s** · %d version(s) · by %s · updated %s", jsonval.Str(draft.Value("id")),
				jsonval.Str(draft.Value("status")), len(versions), jsonval.Str(or(latest, "author", "?")), date(draft.Value("updated"))), "")
		for _, x := range list(draft.Value("decisions")) {
			decision := dict(x)
			line := "- version " + jsonval.Str(decision.Value("number")) + ": " + jsonval.Str(decision.Value("action")) + " by " +
				jsonval.Str(decision.Value("reviewer")) + ", " + date(decision.Value("at"))
			if jsonval.Truthy(decision.Value("feedback")) {
				line += ": " + cell(decision.Value("feedback"))
			}
			lines = append(lines, line)
		}
		if block(draft.Value("feedback")) != "" {
			lines = append(lines, "- feedback: "+cell(draft.Value("feedback")))
		}
		lines = append(lines, "")
	}
	if questions := list(project.Value("questions")); len(questions) > 0 {
		lines = append(lines, "## Questions to the owner", "")
		for _, q := range questions {
			item := dict(q)
			lines = append(lines, "- **"+jsonval.Str(or(item, "status", "?"))+"** · "+jsonval.Str(or(item, "asked_by", "?"))+", "+
				date(item.Value("asked_at"))+": "+cell(item.Value("question")))
			if block(item.Value("answer")) != "" {
				lines = append(lines, "  - answer: "+cell(item.Value("answer")))
			}
		}
		lines = append(lines, "")
	}
	return finish(lines)
}
