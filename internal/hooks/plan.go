package hooks

import (
	"context"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

// PlanUpdateChars is the length the plan block cuts the text of the latest status update to.
const PlanUpdateChars = 200

// healthNames are the words the plan block uses for the health of a status update.
var healthNames = map[string]string{
	"on_track":  i18n.N_("on track"),
	"at_risk":   i18n.N_("at risk"),
	"off_track": i18n.N_("off track"),
}

// planBlock is the plan block of the session start for a project: what it works towards now (team.Plan, measured
// against the server's day). It is "" when the project has no cycle now, no milestone ahead and no status update.
func planBlock(ctx context.Context, projectID string) (string, error) {
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return "", err
	}
	return planMarkdown(ctx, team.Plan(data, team.Today())), nil
}

// planMarkdown is the plan block: a line for the current iteration, one for the next milestone and one for the latest
// status update, each only when the plan has it, under a "## Plan" heading; "" without any of them. Every name and
// text is put on one line and cut to the length the app allows for it, so the block stays small.
func planMarkdown(ctx context.Context, plan jsonval.Dict) string {
	var lines []string
	if cycle, ok := plan.Value("current_cycle").(jsonval.Dict); ok {
		days, _ := jsonval.Int(cycle.Value("days_left")) // the app checks a cycle's dates on save and import
		params := i18n.P{"number": cycle.Value("number"), "end": store.Str(cycle, "end"),
			"left": i18n.Nf(ctx, "{count} day left", "{count} days left", days),
			"open": cycle.Value("open"), "done": cycle.Value("done")}
		if name := oneLine(store.Str(cycle, "name"), team.MaxCycleName); name != "" {
			params["name"] = name
			lines = append(lines, i18n.T(ctx,
				`Iteration {number} "{name}" until {end} ({left}): {open} open, {done} done.`, params))
		} else {
			lines = append(lines, i18n.T(ctx,
				"Iteration {number} until {end} ({left}): {open} open, {done} done.", params))
		}
	}
	if milestone, ok := plan.Value("next_milestone").(jsonval.Dict); ok {
		lines = append(lines, i18n.T(ctx, `Next milestone: "{name}" on {target} ({open} open, {done} done).`, i18n.P{
			"name": oneLine(store.Str(milestone, "name"), team.MaxMilestoneName), "target": store.Str(milestone, "target"),
			"open": milestone.Value("open"), "done": milestone.Value("done")}))
	}
	if update, ok := plan.Value("latest_update").(jsonval.Dict); ok {
		health := store.Str(update, "health")
		if name, known := healthNames[health]; known {
			health = i18n.T(ctx, name)
		}
		about := []string{health}
		if day := jsonval.Slice(store.Str(update, "time"), 0, 10); day != "" { // the calendar day of the update
			about = append(about, day)
		}
		if author := oneLine(store.Str(update, "author"), team.MaxMemberName); author != "" {
			about = append(about, author)
		}
		lines = append(lines, i18n.T(ctx, "Latest update ({about}): {text}", i18n.P{"about": strings.Join(about, ", "),
			"text": oneLine(store.Str(update, "text"), PlanUpdateChars)}))
	}
	if len(lines) == 0 {
		return ""
	}
	return i18n.T(ctx, "## Plan") + "\n" + strings.Join(lines, "\n")
}

// oneLine is a text on one line, cut to max characters with "…" when longer.
func oneLine(text string, max int) string {
	text = strings.Join(jsonval.Split(text), " ")
	if jsonval.Len(text) > max {
		return jsonval.Slice(text, 0, max-1) + "…"
	}
	return text
}
