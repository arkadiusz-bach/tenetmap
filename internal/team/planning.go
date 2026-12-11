package team

// Planning data of a project: cycles (time boxes of work), milestones, the about card, status updates and saved views
// of the board, and the list of work across projects. Each is a list or an object in the project document, absent
// until first used and removed again with its last item, so a project that never used it looks as before. None of it
// writes events of its own: the History page and the export print an event they do not know by its raw name, so a
// status update carries its author and time itself, and completing an iteration (iterations.go) writes only the task
// edits that carry its unfinished tasks over.

import (
	"context"
	"regexp"
	"sort"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

const (
	MaxCycleName     = 80
	MaxMilestoneName = 120
	MaxAboutSummary  = 280
	MaxAboutIcon     = 8
	MaxViews         = 50
	MaxViewName      = 60
	MaxViewKey       = 40   // group and order of a view
	MaxViewObject    = 4096 // filters and display of a view, as compact JSON
)

var (
	aboutFields = []string{"summary", "description", "lead", "status", "start", "target", "icon", "color"}
	hexColor    = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

func planningID(prefix string) string { return prefix + "-" + store.UUIDHex()[:8] }

// onlyFields tells whether values has no key outside fields.
func onlyFields(values jsonval.Dict, fields ...string) bool {
	for _, k := range values.Keys() {
		if !containsString(fields, k) {
			return false
		}
	}
	return true
}

// indexOf is the position of the item with this ID in a planning list, or -1.
func indexOf(items []jsonval.Dict, id string) int {
	for i, item := range items {
		if store.Str(item, "id") == id {
			return i
		}
	}
	return -1
}

// setList stores a planning list, or removes the key when the list is empty.
func setList(data jsonval.Dict, key string, items []jsonval.Dict) {
	if len(items) == 0 {
		data.Delete(key)
		return
	}
	list := make([]any, len(items))
	for i, item := range items {
		list[i] = item
	}
	data.Set(key, list)
}

// shortText is a stripped text of at most max characters; nil is "".
func shortText(value any, max int) (string, bool) {
	if value == nil {
		return "", true
	}
	s, ok := value.(string)
	s = jsonval.Strip(s)
	return s, ok && jsonval.Len(s) <= max
}

// given is the value values sets for a field, or the current one when values leaves it out.
func given(values, current jsonval.Dict, field string) any {
	if v, ok := values.Get(field); ok {
		return v
	}
	return store.Get(current, field)
}

// planningKey is the optional ID in values that makes a save change an existing item.
func planningKey(ctx context.Context, values jsonval.Dict) (string, error) {
	if v, ok := values.Get("id"); ok && v != nil {
		return store.ID(ctx, v)
	}
	return "", nil
}

// checkPlan keeps a task's cycle and milestone pointing at ones the project has, and keeps tasks out of a completed
// iteration: values may give one only to a task that already carries it (current, nil for a new task), such as a
// done task saved again.
func checkPlan(ctx context.Context, data, current, values jsonval.Dict) error {
	if id := store.Str(values, "cycle"); id != "" {
		cycles := store.Dicts(store.List(data, "cycles"))
		at := indexOf(cycles, id)
		if at < 0 {
			return invalid(ctx, "Iteration {id} not found.", i18n.P{"id": id})
		}
		if store.CycleClosed(cycles[at]) && id != store.Str(current, "cycle") {
			return conflict(ctx, "Iteration {number} is completed.", i18n.P{"number": cycles[at].Value("number")})
		}
	}
	if id := store.Str(values, "milestone"); id != "" && indexOf(store.Dicts(store.List(data, "milestones")), id) < 0 {
		return invalid(ctx, "Milestone {id} not found.", i18n.P{"id": id})
	}
	return nil
}

// --- cycles ----------------------------------------------------------------------------------------------------------

// SaveCycle adds a cycle, or changes the one values names by id: {id, number, name?, start, end}. Cycles never
// overlap. A new one is numbered one after the last number given (board.last_cycle) and after every cycle the
// project has, so a deleted cycle's number never comes back; the number of a cycle never changes. A completed cycle
// (CompleteCycle) never changes either: its report stands as it was at the close.
func SaveCycle(ctx context.Context, projectID string, actor any, values jsonval.Dict) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if values == nil {
		return nil, invalid(ctx, "Expected a JSON object.")
	}
	if !onlyFields(values, "id", "name", "start", "end") {
		return nil, invalid(ctx, "An iteration has the fields id, name, start and end.")
	}
	key, err := planningKey(ctx, values)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		cycles := store.Dicts(store.List(data, "cycles"))
		at := -1
		var current jsonval.Dict
		if key != "" {
			if at = indexOf(cycles, key); at < 0 {
				return notFound(ctx, "Iteration {id} not found.", i18n.P{"id": key})
			}
			current = cycles[at]
			if store.CycleClosed(current) {
				return conflict(ctx, "A completed iteration cannot be changed.")
			}
		}
		name, ok := shortText(given(values, current, "name"), MaxCycleName)
		if !ok {
			return invalid(ctx, "The name of an iteration has at most {count} characters.",
				i18n.P{"count": MaxCycleName})
		}
		start, err := store.TaskDate(ctx, given(values, current, "start"), "start")
		if err != nil {
			return err
		}
		end, err := store.TaskDate(ctx, given(values, current, "end"), "end")
		if err != nil {
			return err
		}
		if start > end {
			return invalid(ctx, "An iteration ends on or after its start.")
		}
		for i, other := range cycles {
			if i != at && start <= store.Str(other, "end") && store.Str(other, "start") <= end {
				return conflict(ctx, "This iteration overlaps iteration {number}.",
					i18n.P{"number": other.Value("number")})
			}
		}
		var cycle jsonval.Dict
		if current != nil {
			cycle = jsonval.NewDict("id", key, "number", current.Value("number"))
		} else {
			// The counter keeps a deleted cycle's number; the highest cycle covers a document from before the
			// counter, and one whose counter fell below a cycle (a hand-edited import).
			number, _ := store.Counter(data, "last_cycle")
			for _, other := range cycles {
				n, _ := jsonval.Int(other.Value("number"))
				number = max(number, n)
			}
			store.SetCounter(data, "last_cycle", number+1)
			cycle = jsonval.NewDict("id", planningID("cy"), "number", number+1)
		}
		if name != "" {
			cycle.Set("name", name)
		}
		cycle.Set("start", start).Set("end", end)
		if at < 0 {
			cycles = append(cycles, cycle)
		} else {
			cycles[at] = cycle
		}
		setList(data, "cycles", cycles)
		result = cycle
		return store.Save(tx, data)
	})
	return result, err
}

// DeleteCycle removes a cycle and takes it off the tasks that were in it. It returns the ID and those tasks.
func DeleteCycle(ctx context.Context, projectID string, actor, cycleID any) (jsonval.Dict, error) {
	return deletePlanned(ctx, projectID, actor, cycleID, "cycles", "cycle", i18n.N_("Iteration {id} not found."))
}

// --- milestones ------------------------------------------------------------------------------------------------------

// SaveMilestone adds a milestone, or changes the one values names by id: {id, name, target?, description?}. Names
// are unique in a project, whatever their letter case.
func SaveMilestone(ctx context.Context, projectID string, actor any, values jsonval.Dict) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if values == nil {
		return nil, invalid(ctx, "Expected a JSON object.")
	}
	if !onlyFields(values, "id", "name", "target", "description") {
		return nil, invalid(ctx, "A milestone has the fields id, name, target and description.")
	}
	key, err := planningKey(ctx, values)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		milestones := store.Dicts(store.List(data, "milestones"))
		at := -1
		var current jsonval.Dict
		if key != "" {
			if at = indexOf(milestones, key); at < 0 {
				return notFound(ctx, "Milestone {id} not found.", i18n.P{"id": key})
			}
			current = milestones[at]
		}
		name, ok := shortText(given(values, current, "name"), MaxMilestoneName)
		if !ok || name == "" {
			return invalid(ctx, "A milestone needs a name of at most {count} characters.", i18n.P{"count": MaxMilestoneName})
		}
		milestone := jsonval.NewDict("id", key, "name", name)
		if current == nil {
			milestone.Set("id", planningID("ms"))
		}
		if target := given(values, current, "target"); target != nil && target != "" {
			date, err := store.TaskDate(ctx, target, "target")
			if err != nil {
				return err
			}
			milestone.Set("target", date)
		}
		if description := given(values, current, "description"); description != nil {
			text, err := store.Text(ctx, description, "description", false)
			if err != nil {
				return err
			}
			if text = jsonval.Strip(text); text != "" {
				milestone.Set("description", text)
			}
		}
		for i, other := range milestones {
			if i != at && jsonval.Casefold(store.Str(other, "name")) == jsonval.Casefold(name) {
				return conflict(ctx, "Another milestone has this name.")
			}
		}
		if at < 0 {
			milestones = append(milestones, milestone)
		} else {
			milestones[at] = milestone
		}
		setList(data, "milestones", milestones)
		result = milestone
		return store.Save(tx, data)
	})
	return result, err
}

// DeleteMilestone removes a milestone and takes it off its tasks. It returns the ID and those tasks.
func DeleteMilestone(ctx context.Context, projectID string, actor, milestoneID any) (jsonval.Dict, error) {
	return deletePlanned(ctx, projectID, actor, milestoneID, "milestones", "milestone",
		i18n.N_("Milestone {id} not found."))
}

// deletePlanned removes a cycle or a milestone (list, with the task field that points at it), so no task is left
// pointing at it. The tasks keep their updated_at: the owner removed the plan, not the work.
func deletePlanned(ctx context.Context, projectID string, actor, itemID any, list, field, missing string) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	key, err := store.ID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		items := store.Dicts(store.List(data, list))
		at := indexOf(items, key)
		if at < 0 {
			return notFound(ctx, missing, i18n.P{"id": key})
		}
		setList(data, list, append(items[:at:at], items[at+1:]...))
		cleared := []any{}
		for _, task := range store.Dicts(store.List(data, "tasks")) {
			if store.Str(task, field) == key {
				task.Delete(field)
				cleared = append(cleared, task.Value("id"))
			}
		}
		result = jsonval.NewDict("deleted", key, "tasks", cleared)
		return store.Save(tx, data)
	})
	return result, err
}

// --- the about card --------------------------------------------------------------------------------------------------

// SaveAbout changes the project's about card (body.about): summary, description, lead (a member), status (one of
// store.AboutStatuses), start, target, icon and color. A key given as null or empty is removed, the others stay as they
// were; an empty object removes the whole card. It returns the card, {} when there is none.
func SaveAbout(ctx context.Context, projectID string, actor any, values jsonval.Dict) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if values == nil {
		return nil, invalid(ctx, "Expected a JSON object.")
	}
	if !onlyFields(values, aboutFields...) {
		return nil, invalid(ctx, "The about card has the fields summary, description, lead, status, start, target, icon "+
			"and color.")
	}
	// Every value is checked before the transaction: a member's name is read in a transaction of its own.
	changes := ojson.NewObject()
	for _, field := range values.Keys() {
		value := values.Value(field)
		if value == nil || value == "" {
			changes.Set(field, nil)
			continue
		}
		var out any
		var err error
		switch field {
		case "summary":
			s, ok := shortText(value, MaxAboutSummary)
			if !ok {
				err = invalid(ctx, "The summary has at most {count} characters.", i18n.P{"count": MaxAboutSummary})
			}
			out = s
		case "description":
			var s string
			s, err = store.Text(ctx, value, "description", false)
			out = jsonval.Strip(s)
		case "lead":
			out, err = leadName(ctx, value)
		case "status":
			if s, ok := value.(string); ok && containsString(store.AboutStatuses, s) {
				out = s
			} else {
				err = invalid(ctx, "A project status is backlog, planned, started, paused, completed or canceled.")
			}
		case "start", "target":
			out, err = store.TaskDate(ctx, value, field)
		case "icon":
			s, ok := shortText(value, MaxAboutIcon)
			if !ok {
				err = invalid(ctx, "An icon has at most {count} characters.", i18n.P{"count": MaxAboutIcon})
			}
			out = s
		case "color":
			if s, ok := value.(string); ok && hexColor.MatchString(s) {
				out = s
			} else {
				err = invalid(ctx, "A color has the form #rrggbb.")
			}
		}
		if err != nil {
			return nil, err
		}
		if out == "" {
			out = nil
		}
		changes.Set(field, out)
	}
	result := ojson.NewObject()
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		current, _ := data.Value("about").(jsonval.Dict)
		if values.Len() > 0 {
			for _, field := range aboutFields {
				if v := given(changes, current, field); v != nil {
					result.Set(field, v)
				}
			}
		}
		start, target := store.Str(result, "start"), store.Str(result, "target")
		if start != "" && target != "" && start > target {
			return invalid(ctx, "The start cannot come after the target date.")
		}
		if result.Len() == 0 {
			data.Delete("about")
		} else {
			data.Set("about", result)
		}
		return store.Save(tx, data)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// leadName is the exact name of the member who leads the project: the owner or an active member.
func leadName(ctx context.Context, value any) (string, error) {
	owner, err := OwnerName(ctx)
	if err != nil {
		return "", err
	}
	if s, ok := value.(string); ok && jsonval.Casefold(jsonval.Strip(s)) == jsonval.Casefold(owner) {
		return owner, nil
	}
	return MemberName(ctx, value, "")
}

// --- status updates --------------------------------------------------------------------------------------------------

// PostUpdate adds a status update of the project (body.updates, newest last): {id, health, text, author, time}.
func PostUpdate(ctx context.Context, projectID string, actor, health, text any) (jsonval.Dict, error) {
	author, err := store.Text(ctx, actor, "actor", true)
	if err != nil {
		return nil, err
	}
	if s, ok := health.(string); !ok || !containsString(store.UpdateHealth, s) {
		return nil, invalid(ctx, "Health is on_track, at_risk or off_track.")
	}
	body, err := store.Text(ctx, text, "text", true)
	if err != nil {
		return nil, err
	}
	update := jsonval.NewDict("id", planningID("up"), "health", health, "text", jsonval.Strip(body), "author", author,
		"time", store.Now())
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		setList(data, "updates", append(store.Dicts(store.List(data, "updates")), update))
		return store.Save(tx, data)
	})
	if err != nil {
		return nil, err
	}
	return update, nil
}

// DeleteUpdate removes a status update.
func DeleteUpdate(ctx context.Context, projectID string, actor, updateID any) (jsonval.Dict, error) {
	return deleteItem(ctx, projectID, actor, updateID, "updates", i18n.N_("Update {id} not found."))
}

// deleteItem removes the item with this ID from a planning list that nothing else points at.
func deleteItem(ctx context.Context, projectID string, actor, itemID any, list, missing string) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	key, err := store.ID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		items := store.Dicts(store.List(data, list))
		at := indexOf(items, key)
		if at < 0 {
			return notFound(ctx, missing, i18n.P{"id": key})
		}
		setList(data, list, append(items[:at:at], items[at+1:]...))
		return store.Save(tx, data)
	})
	if err != nil {
		return nil, err
	}
	return jsonval.NewDict("deleted", key), nil
}

// --- saved views -----------------------------------------------------------------------------------------------------

// SaveView adds a saved view of the board, or changes the one values names by id: {id, name, layout, group?, order?,
// filters?, display?}. filters and display belong to the interface; the server only keeps them small and flat.
func SaveView(ctx context.Context, projectID string, actor any, values jsonval.Dict) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if values == nil {
		return nil, invalid(ctx, "Expected a JSON object.")
	}
	if !onlyFields(values, "id", "name", "layout", "group", "order", "filters", "display") {
		return nil, invalid(ctx, "A view has the fields id, name, layout, group, order, filters and display.")
	}
	key, err := planningKey(ctx, values)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		views := store.Dicts(store.List(data, "views"))
		at := -1
		var current jsonval.Dict
		if key != "" {
			if at = indexOf(views, key); at < 0 {
				return notFound(ctx, "View {id} not found.", i18n.P{"id": key})
			}
			current = views[at]
		} else if len(views) >= MaxViews {
			return conflict(ctx, "A project keeps at most {count} views.", i18n.P{"count": MaxViews})
		}
		name, ok := shortText(given(values, current, "name"), MaxViewName)
		if !ok || name == "" {
			return invalid(ctx, "A view needs a name of at most {count} characters.", i18n.P{"count": MaxViewName})
		}
		layout, ok := given(values, current, "layout").(string)
		if !ok || !containsString(store.ViewLayouts, layout) {
			return invalid(ctx, "A view is laid out as a board or a list.")
		}
		view := jsonval.NewDict("id", key, "name", name, "layout", layout)
		if current == nil {
			view.Set("id", planningID("v"))
		}
		for _, field := range []string{"group", "order"} {
			text, ok := shortText(given(values, current, field), MaxViewKey)
			if !ok {
				return invalid(ctx, "Group and order are texts of at most {count} characters.", i18n.P{"count": MaxViewKey})
			}
			if text != "" {
				view.Set(field, text)
			}
		}
		for _, field := range []string{"filters", "display"} {
			value := given(values, current, field)
			if value == nil {
				continue
			}
			object, ok := value.(jsonval.Dict)
			if !ok || !flatObject(object) || len(ojson.DumpsCompact(object)) > MaxViewObject {
				return invalid(ctx, "Filters and display settings are objects of texts, numbers, true or false and lists "+
					"of texts, at most 4 KiB each.")
			}
			if object.Len() > 0 {
				view.Set(field, object)
			}
		}
		if at < 0 {
			views = append(views, view)
		} else {
			views[at] = view
		}
		setList(data, "views", views)
		result = view
		return store.Save(tx, data)
	})
	return result, err
}

// flatObject tells whether every value of an object is a text, a number, true or false, or a list of texts.
func flatObject(object jsonval.Dict) bool {
	for _, k := range object.Keys() {
		switch v := object.Value(k).(type) {
		case string, int64, float64, bool:
		case []any:
			for _, item := range v {
				if _, ok := item.(string); !ok {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

// DeleteView removes a saved view.
func DeleteView(ctx context.Context, projectID string, actor, viewID any) (jsonval.Dict, error) {
	return deleteItem(ctx, projectID, actor, viewID, "views", i18n.N_("View {id} not found."))
}

// --- the workspace list ----------------------------------------------------------------------------------------------

// Summary is a project's line in the workspace list: {id, name, key, revision, about?, counts, open, waiting,
// latest_update?, next_milestone?, current_cycle?}. row holds the id, name and revision the project list gives;
// waiting is the number of items the project has in the owner's inbox. counts has the statuses that have tasks, in
// the order of the board, and open counts the tasks neither done nor canceled. next_milestone is the one with the
// earliest target that is today or later, and current_cycle the one that contains today and is not completed. A key
// without a value is left out. The document is only read.
func Summary(row, data jsonval.Dict, waiting int64, today string) jsonval.Dict {
	summary := jsonval.NewDict("id", row.Value("id"), "name", row.Value("name"), "key", store.TaskKey(data),
		"revision", row.Value("revision"))
	if about, ok := data.Value("about").(jsonval.Dict); ok && about.Len() > 0 {
		summary.Set("about", about)
	}
	tasks := map[string]int64{}
	open := int64(0)
	for _, task := range store.Dicts(store.List(data, "tasks")) {
		status := store.Str(task, "status")
		if status == "" {
			status = "todo" // a task from before statuses
		}
		tasks[status]++
		if !store.TaskClosed(status) {
			open++
		}
	}
	counts := ojson.NewObject()
	for _, status := range store.TaskStatusOrder {
		if tasks[status] > 0 {
			counts.Set(status, tasks[status])
		}
	}
	summary.Set("counts", counts).Set("open", open).Set("waiting", waiting)
	if update := latestUpdate(data); update != nil {
		summary.Set("latest_update", pick(update, "id", "health", "text", "author", "time"))
	}
	if next := nextMilestone(data, today); next != nil {
		summary.Set("next_milestone", pick(next, "id", "name", "target"))
	}
	if cycle := currentCycle(data, today); cycle != nil {
		summary.Set("current_cycle", pick(cycle, "id", "number", "name", "start", "end"))
	}
	return summary
}

// --- the plan for agents ---------------------------------------------------------------------------------------------

// MaxPlanUpdate is the length the plan cuts the text of the latest status update to.
const MaxPlanUpdate = 400

// Today is the server's calendar day (YYYY-MM-DD, local time) that the plan agents get and the Projects page are
// measured against, the same day list_work's cycle "current" means. It is a variable so tests can fix the day.
var Today = func() string { return time.Now().Format("2006-01-02") }

// Plan is what the project works towards now, as agents get it: {summary?, current_cycle?: {id, number, name?, start,
// end, days_left, open, done}, next_milestone?: {id, name, target, open, done}, latest_update?: {health, text, author,
// time}}, a key only when it has a value, so a project without a plan gives {}. The cycle and the milestone are the
// ones Summary shows; open and done count their tasks (canceled ones in neither), days_left is 0 on a cycle's last
// day, and the update's text is cut to MaxPlanUpdate characters. today is a YYYY-MM-DD date; the document is only read.
func Plan(data jsonval.Dict, today string) jsonval.Dict {
	plan := ojson.NewObject()
	if about, ok := data.Value("about").(jsonval.Dict); ok {
		if summary := store.Str(about, "summary"); summary != "" {
			plan.Set("summary", summary)
		}
	}
	tasks := store.Dicts(store.List(data, "tasks"))
	if cycle := currentCycle(data, today); cycle != nil {
		item := pick(cycle, "id", "number", "name", "start", "end")
		if days, ok := daysBetween(today, store.Str(cycle, "end")); ok {
			item.Set("days_left", days)
		}
		plan.Set("current_cycle", withProgress(item, tasks, "cycle"))
	}
	if milestone := nextMilestone(data, today); milestone != nil {
		plan.Set("next_milestone", withProgress(pick(milestone, "id", "name", "target"), tasks, "milestone"))
	}
	if update := latestUpdate(data); update != nil {
		item := pick(update, "health", "text", "author", "time")
		if text := store.Str(item, "text"); jsonval.Len(text) > MaxPlanUpdate {
			item.Set("text", jsonval.Slice(text, 0, MaxPlanUpdate-1)+"…")
		}
		plan.Set("latest_update", item)
	}
	return plan
}

// TaskPlan is where a task stands in its project's plan: {cycle?: {id, number, name?, start, end}, milestone?: {id,
// name, target?}} for the cycle and the milestone it carries. An ID the project no longer has gives no key, so a task
// with neither gives {}. The document is only read.
func TaskPlan(data, task jsonval.Dict) jsonval.Dict {
	plan := ojson.NewObject()
	if id := store.Str(task, "cycle"); id != "" {
		cycles := store.Dicts(store.List(data, "cycles"))
		if at := indexOf(cycles, id); at >= 0 {
			plan.Set("cycle", pick(cycles[at], "id", "number", "name", "start", "end"))
		}
	}
	if id := store.Str(task, "milestone"); id != "" {
		milestones := store.Dicts(store.List(data, "milestones"))
		if at := indexOf(milestones, id); at >= 0 {
			plan.Set("milestone", pick(milestones[at], "id", "name", "target"))
		}
	}
	return plan
}

// currentCycle is the cycle whose dates hold today, or nil. Cycles never overlap, so there is at most one; a completed
// one is never current, not even on its last day, since its unfinished work went on elsewhere.
func currentCycle(data jsonval.Dict, today string) jsonval.Dict {
	for _, cycle := range store.Dicts(store.List(data, "cycles")) {
		if store.Str(cycle, "start") <= today && today <= store.Str(cycle, "end") && !store.CycleClosed(cycle) {
			return cycle
		}
	}
	return nil
}

// nextMilestone is the milestone with the earliest target that is today or later (the first of them on a tie), or
// nil. A milestone without a target is never next.
func nextMilestone(data jsonval.Dict, today string) jsonval.Dict {
	var next jsonval.Dict
	for _, milestone := range store.Dicts(store.List(data, "milestones")) {
		if target := store.Str(milestone, "target"); target >= today && (next == nil || target < store.Str(next, "target")) {
			next = milestone
		}
	}
	return next
}

// latestUpdate is the newest status update, or nil: the list keeps them newest last.
func latestUpdate(data jsonval.Dict) jsonval.Dict {
	if updates := store.Dicts(store.List(data, "updates")); len(updates) > 0 {
		return updates[len(updates)-1]
	}
	return nil
}

// withProgress adds to a cycle or a milestone (item, with its id) how many of the tasks that carry it (in field) are
// open and how many done. A canceled task counts in neither, and a task from before statuses is to do.
func withProgress(item jsonval.Dict, tasks []jsonval.Dict, field string) jsonval.Dict {
	open, done := int64(0), int64(0)
	id := store.Str(item, "id")
	for _, task := range tasks {
		if id == "" || store.Str(task, field) != id { // an item without an ID (a raw edit) is carried by no task
			continue
		}
		switch store.Str(task, "status") {
		case "done":
			done++
		case "canceled":
		default:
			open++
		}
	}
	return item.Set("open", open).Set("done", done)
}

// daysBetween is the number of calendar days from one YYYY-MM-DD date to a later one; false when either is not a date.
func daysBetween(from, to string) (int64, bool) {
	a, errA := time.Parse("2006-01-02", from)
	b, errB := time.Parse("2006-01-02", to)
	if errA != nil || errB != nil {
		return 0, false
	}
	return int64(b.Sub(a).Hours() / 24), true
}

// pick is the fields of an item that it has, in this order.
func pick(item jsonval.Dict, fields ...string) jsonval.Dict {
	out := ojson.NewObject()
	for _, field := range fields {
		if v, ok := item.Get(field); ok && v != nil {
			out.Set(field, v)
		}
	}
	return out
}

// --- work across projects --------------------------------------------------------------------------------------------

// Work lists the tasks of every project for the owner's own overview: {"items": [{"project": {id, name, key},
// "task": {…}}]}, the most pressing priority first (none last) and, within one priority, the latest change first.
// assignee and createdBy ("" for anyone) match names in any letter case; open leaves out done and canceled tasks.
// Every project is read in one read transaction, so the list is one state of the workspace.
func Work(ctx context.Context, assignee, createdBy string, open bool) (jsonval.Dict, error) {
	var documents []jsonval.Dict
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		rows, err := store.Rows(tx, "SELECT id FROM projects ORDER BY rowid")
		if err != nil {
			return err
		}
		for _, row := range rows {
			data, err := store.Project(tx, store.Str(row, "id"))
			if err != nil {
				return err
			}
			documents = append(documents, data)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	rank := map[string]int{}
	for i, p := range store.TaskPriorities {
		rank[p] = i
	}
	priority := func(task jsonval.Dict) int {
		if r, ok := rank[store.Str(task, "priority")]; ok {
			return r
		}
		return len(rank)
	}
	type entry struct {
		item jsonval.Dict
		task jsonval.Dict
	}
	var found []entry
	for _, data := range documents {
		project := jsonval.NewDict("id", data.Value("id"), "name", data.Value("name"), "key", store.TaskKey(data))
		for _, task := range store.Dicts(store.TaskQueue(store.List(data, "tasks"))) {
			if assignee != "" && jsonval.Casefold(store.Str(task, "owner")) != jsonval.Casefold(assignee) ||
				createdBy != "" && jsonval.Casefold(store.Str(task, "created_by")) != jsonval.Casefold(createdBy) ||
				open && store.TaskClosed(task.Value("status")) {
				continue
			}
			found = append(found, entry{jsonval.NewDict("project", project, "task", task), task})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i].task, found[j].task
		if priority(a) != priority(b) {
			return priority(a) < priority(b)
		}
		return store.Str(a, "updated_at") > store.Str(b, "updated_at")
	})
	items := make([]any, len(found))
	for i, e := range found {
		items[i] = e.item
	}
	return jsonval.NewDict("items", items), nil
}
