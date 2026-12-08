// Package review holds the reviews of tasks by an agent, besides the person who accepts the result. It is the Go
// version of agent_review.py.
//
// The app does not run a reviewer itself. Each person starts their own reviewer in the agent they use (Claude Code,
// Claude Desktop, Codex) and the map serves what it needs over MCP:
//
//   - the queue (list_reviews): tasks whose plan or result no agent has reviewed yet,
//   - the instructions, as MCP prompts (review_task, review_queue; Claude Code shows them as slash commands) and in
//     the answer of get_review_brief for agents without prompts,
//   - submit_review, which keeps the verdict on the task and in its history (event task_agent_review).
//
// Two stages: plan (a task in To do: is it clear, testable and true to the map's assumptions?) and result (a task in
// To review: does the result meet the criterion and the assumptions, with tests and a description of the code
// changes?). A review advises; only a person accepts a result and closes a task.
package review

import (
	"context"
	"sort"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

var (
	Stages   = []string{"plan", "result"}
	Verdicts = []string{"ok", "concerns", "blocking"}
)

const (
	MaxFindings, MaxFinding = 20, 600
	// MaxReviews are kept on a task; the history keeps them all.
	MaxReviews = 10
)

const Common = `You review a task of a project whose map is the source of truth for its assumptions (Tenetmap). You
advise; a person decides. Do not change the task, do not claim it and do not change the map. Read before you judge:
get_task (description, criteria, anchors, history, result, code), get_rules for the project, get_element_context for
each anchor, and check_change with the task's description to find the assumptions it may touch. Write your verdict
in the language the task is written in. Be concrete and short: name the assumption ids, files, tests or sentences
your findings are about, and say what to change. Findings are a list of separate points, most important first.
Verdict: ok (nothing important to fix), concerns (worth fixing, does not stop the work) or blocking (it would be wrong
to go on, e.g. it breaks a binding assumption, or the result does not do what the criterion asks).
Submit with submit_review(project_id, task_id, stage, verdict, summary, findings).`

const Plan = `Stage: plan, before anyone works on the task. Check:
1. The description says what to do and why, clearly enough for an agent that knows only the map and the repository.
2. The acceptance criterion can be checked: a person can tell from a result whether it is met. Missing: concerns.
3. The anchors are the map elements the work belongs to; none is missing or wrong.
4. Nothing in the task contradicts a binding assumption (status active) of the map; quote the assumption.
5. It does not duplicate another task (list_work) and names the tasks it waits for in depends.
6. It is small enough to finish and review in one piece; if not, propose how to split it.`

const Result = `Stage: result, before the person accepts it. The task is in To review. Check:
1. The result does what the description and the acceptance criterion ask; go through the criterion point by point.
2. It keeps the binding assumptions of the map, including ones changed since the work started (rules_drift).
3. Code: the task's code field lists the commits, the pull request and a summary of the changes. If you can read the
   repository, read the diff of those commits and run the tests that cover it; say which tests you ran and how they
   ended. If you cannot, say so and judge from what the assignee reported. A result without any description of what
   changed in the code, for a task that needed code, is concerns.
4. The checklist of the task is ticked, and open questions or mentions on it are answered.
5. What a person must still check by hand before accepting (UI, data, a deployment).`

const Queue = `Work through the review queue: call list_reviews (optionally with project_id), take the items one by one
in the order given and review each as its stage says (get_review_brief gives the instructions of one item). When the
queue is empty, say so and stop.`

// Instructions for reviewing a stage.
func Instructions(stage string) string {
	if stage == "plan" {
		return Common + "\n\n" + Plan
	}
	return Common + "\n\n" + Result
}

func isStage(v any) bool {
	s, ok := v.(string)
	return ok && (s == "plan" || s == "result")
}

func invalid(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Invalidf(i18n.T(ctx, text, params...))
}

// reviewed tells whether the task's current plan or result already has an agent's review.
func reviewed(task py.Dict, stage string) bool {
	reviews := store.Dicts(anyList(task.Value("agent_reviews")))
	for i := len(reviews) - 1; i >= 0; i-- {
		r := reviews[i]
		if r.Value("stage") != stage {
			continue
		}
		if stage == "result" {
			return py.Equal(r.Value("request_id"), task.Value("result_request_id"))
		}
		planned := task.Value("planned_at")
		if !py.Truthy(planned) {
			planned = ""
		}
		return py.Str(r.Value("time")) >= py.Str(planned)
	}
	return false
}

// due is the stage of a task that waits for this reviewer, or "". Nobody reviews their own task.
func due(task py.Dict, actor string) string {
	if task.Value("owner") == actor {
		return ""
	}
	if task.Value("status") == "review" && !reviewed(task, "result") {
		return "result"
	}
	if task.Value("status") == "todo" && task.Value("created_by") != actor && !reviewed(task, "plan") {
		return "plan"
	}
	return ""
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

// QueueFor lists the tasks waiting for a review by this agent: results first (a person waits for them), then plans,
// each in the order of the board. projectID "" covers every project in scope ("": all); stage nil takes both.
func QueueFor(ctx context.Context, projectID, actor string, stage any, scope string) (py.Dict, error) {
	if stage != nil && !isStage(stage) {
		return nil, invalid(ctx, "A review stage is plan or result.")
	}
	ids := []string{projectID}
	if projectID == "" {
		ids = nil
		projects, err := store.Projects(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range projects {
			if scope == "" || p.Value("id") == scope {
				ids = append(ids, store.Str(p, "id"))
			}
		}
	}
	items := []any{}
	for _, pid := range ids {
		data, err := store.MapData(ctx, pid)
		if err != nil {
			return nil, err
		}
		for _, task := range store.Dicts(store.TaskQueue(store.List(data, "tasks"))) {
			d := due(task, actor)
			if d != "" && (stage == nil || stage == d) {
				items = append(items, py.NewDict("project_id", pid, "task_id", task.Value("id"), "label", task.Value("label"),
					"stage", d, "status", task.Value("status"), "owner", task.Value("owner"), "priority", task.Value("priority")))
			}
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].(py.Dict).Value("stage") == "result" && items[j].(py.Dict).Value("stage") != "result"
	})
	var how any = Queue
	if len(items) == 0 {
		how = i18n.T(ctx, "No task waits for a review.")
	}
	return py.NewDict("items", items, "how", how), nil
}

// Brief is what a reviewer needs for one task: the instructions of its stage and the task as team.GetTask gives it,
// within the budget of an answer: the end of its work log leaves room for the instructions.
func Brief(ctx context.Context, projectID string, taskID, actor, stage any) (py.Dict, error) {
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	task, err := store.Task(ctx, data, taskID)
	if err != nil {
		return nil, err
	}
	if !py.Truthy(stage) {
		stage = "plan"
		if task.Value("status") == "review" {
			stage = "result"
		}
	}
	if !isStage(stage) {
		return nil, invalid(ctx, "A review stage is plan or result.")
	}
	result := py.NewDict("stage", stage, "instructions", Instructions(stage.(string)))
	detail, err := team.GetTask(ctx, projectID, taskID, team.TaskRead{Reserve: store.Size(result)})
	if err != nil {
		return nil, err
	}
	for _, k := range detail.Keys() {
		result.Set(k, detail.Value(k))
	}
	return result, nil
}

// Submit keeps an agent's review of a task's plan or result.
func Submit(ctx context.Context, projectID string, taskID, actor, stage, verdict, summary, findings any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if !isStage(stage) {
		return nil, invalid(ctx, "A review stage is plan or result.")
	}
	if v, ok := verdict.(string); !ok || (v != "ok" && v != "concerns" && v != "blocking") {
		return nil, invalid(ctx, "A verdict is ok, concerns or blocking.")
	}
	text, err := store.Text(ctx, summary, "summary", true)
	if err != nil {
		return nil, err
	}
	text = py.Slice(py.Strip(text), 0, 2000)
	if !py.Truthy(findings) {
		findings = []any{}
	}
	list, ok := findings.([]any)
	if ok && len(list) <= MaxFindings {
		for _, item := range list {
			s, isString := item.(string)
			if !isString || py.Strip(s) == "" || py.Len(s) > MaxFinding {
				ok = false
			}
		}
	}
	if !ok || len(list) > MaxFindings {
		return nil, invalid(ctx, "Findings are a list of up to {count} short points.", i18n.P{"count": MaxFindings})
	}
	var result py.Dict
	err = store.Transaction(ctx, true, func(tx *store.Tx) error {
		data, err := store.Project(tx, projectID)
		if err != nil {
			return err
		}
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if py.Equal(task.Value("owner"), actor) {
			return apperr.Forbiddenf(i18n.T(ctx, "The assignee does not review their own task."))
		}
		if stage == "result" && task.Value("status") != "review" {
			return apperr.Conflictf(i18n.T(ctx, "Only a result waiting in To review gets a review of its result."))
		}
		if stage == "plan" && task.Value("status") == "done" {
			return apperr.Conflictf(i18n.T(ctx, "The task is done."))
		}
		// Nobody will carry out a canceled task, so a review of its plan would only add noise to its history.
		if stage == "plan" && task.Value("status") == "canceled" {
			return apperr.Conflictf(i18n.T(ctx, "The task was canceled."))
		}
		stripped := []any{}
		for _, item := range list {
			stripped = append(stripped, py.Strip(item.(string)))
		}
		r := py.NewDict("stage", stage, "reviewer", actor, "verdict", verdict, "summary", text, "findings", stripped,
			"time", store.Now())
		if stage == "result" {
			r.Set("request_id", task.Value("result_request_id"))
		}
		reviews := append(append([]any{}, anyList(task.Value("agent_reviews"))...), r)
		if len(reviews) > MaxReviews {
			reviews = reviews[len(reviews)-MaxReviews:]
		}
		task.Set("agent_reviews", reviews)
		// Not a change of the task itself, so updated_at stays and the owner's open edits do not clash with it.
		fields := []any{"task_id", taskID, "label", task.Value("label")}
		for _, k := range r.Keys() {
			if k != "reviewer" && k != "time" {
				fields = append(fields, k, r.Value(k))
			}
		}
		store.History(data, "task_agent_review", actor, fields...)
		result = r
		return store.Save(tx, data)
	})
	return result, err
}
