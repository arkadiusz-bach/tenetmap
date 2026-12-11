package team

// Completing an iteration (a cycle of body.cycles). The owner completes one from its last day on (CompleteCycle); the
// server completes an ended one by itself once the next iteration has begun (CloseEndedIterations, which
// StartIterationCloser runs), unless the project keeps its iterations open. Completing carries the unfinished tasks
// over, each with an edit in the history, keeps the facts of the close on the iteration (closed) and sums them up in a
// status update, all in one write and at one time. A completed iteration is frozen (SaveCycle, checkPlan) and never
// current (currentCycle).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// maxSummaryText is the length the text of an iteration's summary stays within: agents read the first 200 characters
// of the latest status update when a session starts (hooks.PlanUpdateChars).
const maxSummaryText = 200

// closerEvery is how often the server looks for ended iterations to complete.
const closerEvery = 10 * time.Minute

var closerOnce sync.Once

// CompleteCycle completes an iteration by hand, on its last day or later (the server's day, Today). values holds
// cycle_id, to and moves. The iteration's unfinished tasks (neither done nor canceled) move to to: an iteration's ID,
// or null to leave them without an iteration (their status stays as it is); without to, to the next iteration
// (nextIteration), or out of any iteration when there is none. moves maps a task's ID to a destination of its own,
// and leaves alone a task that is no unfinished task of the iteration (any more). A destination is never the
// iteration itself, a completed one or one the project does not have. It answers {cycle, moved, update}: the
// completed iteration, the IDs of the tasks that moved and the summary.
func CompleteCycle(ctx context.Context, projectID string, actor any, values jsonval.Dict) (jsonval.Dict, error) {
	by, err := store.Text(ctx, actor, "actor", true)
	if err != nil {
		return nil, err
	}
	if values == nil {
		return nil, invalid(ctx, "Expected a JSON object.")
	}
	key, err := store.ID(ctx, values.Value("cycle_id"))
	if err != nil {
		return nil, err
	}
	to, chosen := values.Get("to")
	if chosen {
		if to, err = destination(ctx, to); err != nil {
			return nil, err
		}
	}
	moves := ojson.NewObject()
	if given := values.Value("moves"); given != nil {
		tasks, ok := given.(jsonval.Dict)
		if !ok {
			return nil, invalid(ctx, "Expected a JSON object.")
		}
		for _, task := range tasks.Keys() {
			target, err := destination(ctx, tasks.Value(task))
			if err != nil {
				return nil, err
			}
			moves.Set(task, target)
		}
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		cycles := store.Dicts(store.List(data, "cycles"))
		at := indexOf(cycles, key)
		if at < 0 {
			return notFound(ctx, "Iteration {id} not found.", i18n.P{"id": key})
		}
		cycle := cycles[at]
		if store.CycleClosed(cycle) {
			return conflict(ctx, "Iteration {number} is completed.", i18n.P{"number": cycle.Value("number")})
		}
		if end := store.Str(cycle, "end"); Today() < end {
			return conflict(ctx, "Iteration {number} can be completed from its last day, {end}.",
				i18n.P{"number": cycle.Value("number"), "end": end})
		}
		if !chosen {
			to = nil
			if next := nextIteration(cycles, cycle); next != nil {
				to = next.Value("id")
			}
		}
		if err := checkDestination(ctx, data, key, to); err != nil {
			return err
		}
		for _, task := range moves.Keys() {
			if err := checkDestination(ctx, data, key, moves.Value(task)); err != nil {
				return err
			}
		}
		author, err := OwnerNameIn(tx)
		if err != nil {
			return err
		}
		moved, update, err := complete(ctx, data, cycle, by, author, false, to, moves)
		if err != nil {
			return err
		}
		result = jsonval.NewDict("cycle", cycle, "moved", moved, "update", update)
		return store.Save(tx, data)
	})
	return result, err
}

// CloseEndedIterations completes, in every project that does not keep its iterations open, each ended iteration
// whose next iteration (nextIteration) has begun by today (YYYY-MM-DD), carrying its unfinished tasks into that next
// one. The oldest goes first, so a chain of ended iterations carries its tasks on step by step, and a second run
// finds nothing more. The owner completes them (closed.auto is true), and the summaries are in English, since nobody
// asked in a language. It returns how many iterations it completed, and the failures: a project that fails is left as
// it was and does not stop the others, and each failure names its project ("project orders: …"), joined with
// errors.Join when there are several.
func CloseEndedIterations(ctx context.Context, today string) (int, error) {
	ctx = i18n.With(ctx, "en")
	projects, err := store.Projects(ctx)
	if err != nil {
		return 0, err
	}
	count := 0
	var failures []error
	for _, project := range projects {
		id := store.Str(project, "id")
		n, err := closeEnded(ctx, id, today)
		count += n
		if err != nil {
			failures = append(failures, fmt.Errorf("project %s: %w", id, err))
		}
	}
	return count, errors.Join(failures...)
}

// closeEnded is CloseEndedIterations for one project, in one write; it returns how many iterations it completed.
func closeEnded(ctx context.Context, projectID, today string) (int, error) {
	count := 0
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		if store.KeepIterationsOpen(data) {
			return nil
		}
		cycles := store.Dicts(store.List(data, "cycles"))
		oldestFirst := append([]jsonval.Dict{}, cycles...)
		sort.SliceStable(oldestFirst, func(i, j int) bool {
			return store.Str(oldestFirst[i], "start") < store.Str(oldestFirst[j], "start")
		})
		owner := ""
		for _, cycle := range oldestFirst {
			// An iteration without an ID (a hand-edited database) would take every task without one as its own.
			if store.Str(cycle, "id") == "" || store.CycleClosed(cycle) || store.Str(cycle, "end") >= today {
				continue
			}
			next := nextIteration(cycles, cycle)
			if next == nil || store.Str(next, "start") > today {
				continue
			}
			if owner == "" {
				var err error
				if owner, err = OwnerNameIn(tx); err != nil {
					return err
				}
			}
			if _, _, err := complete(ctx, data, cycle, owner, owner, true, next.Value("id"), nil); err != nil {
				return err
			}
			count++
		}
		if count == 0 {
			return nil
		}
		return store.Save(tx, data)
	})
	if err != nil {
		return 0, err // the write was rolled back
	}
	return count, nil
}

// StartIterationCloser starts, once per process, the loop that completes ended iterations (CloseEndedIterations):
// at once, then every ten minutes, measured against the server's day (Today). Only the server's main starts it.
func StartIterationCloser() {
	closerOnce.Do(func() {
		go func() {
			ctx := context.Background()
			for {
				if _, err := CloseEndedIterations(ctx, Today()); err != nil {
					logFailures(os.Stderr, err)
				}
				time.Sleep(closerEvery)
			}
		}()
	})
}

// logFailures writes the failures of a run of the closer to the server's log, each on a line of its own: err is one
// failure, or several joined (errors.Join).
func logFailures(w io.Writer, err error) {
	failures := []error{err}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		failures = joined.Unwrap()
	}
	for _, failure := range failures {
		fmt.Fprintf(w, "iterations: %v\n", failure)
	}
}

// nextIteration is the iteration that follows cycle: the one not completed with the earliest start after cycle's
// end, or nil. The owner's default destination and the server's both follow this rule. An iteration without an ID
// (a hand-edited database) is never one.
func nextIteration(cycles []jsonval.Dict, cycle jsonval.Dict) jsonval.Dict {
	end := store.Str(cycle, "end")
	var next jsonval.Dict
	for _, other := range cycles {
		start := store.Str(other, "start")
		if store.Str(other, "id") != "" && start > end && !store.CycleClosed(other) &&
			(next == nil || start < store.Str(next, "start")) {
			next = other
		}
	}
	return next
}

// destination is a place for carried tasks as a request gives it: an iteration's ID, or nil for none.
func destination(ctx context.Context, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	id, err := store.ID(ctx, value)
	if err != nil {
		return nil, err
	}
	return id, nil
}

// checkDestination refuses to carry the tasks of the iteration from to itself, to an iteration the project does not
// have or to a completed one. Leaving tasks without an iteration (nil) is always possible.
func checkDestination(ctx context.Context, data jsonval.Dict, from string, to any) error {
	id, _ := to.(string)
	if id == "" {
		return nil
	}
	if id == from {
		return invalid(ctx,
			"An iteration carries its unfinished tasks to another iteration or leaves them without an iteration.")
	}
	return checkPlan(ctx, data, nil, jsonval.NewDict("cycle", id))
}

// complete completes cycle, an iteration of data that is not completed yet. Each of its unfinished tasks, in the order
// of the board, moves to moves[its ID] when moves names it and to to otherwise (an iteration's ID, or nil for none),
// through an edit by by marked carried_from. The iteration gets its closed record {at, by, auto, done, done_points,
// canceled, carried: [{task, to}]}: auto tells whether the server completed it rather than a person, done and canceled
// count its finished tasks, done_points sums the estimates of the done ones. The project gets a status update by
// author that sums the close up (closeUpdate). One time stamps all of it. It returns the IDs of the moved tasks and the
// update; the caller saves the document.
func complete(ctx context.Context, data, cycle jsonval.Dict, by, author string, auto bool, to any, moves jsonval.Dict) ([]any, jsonval.Dict, error) {
	now := store.Now()
	id := store.Str(cycle, "id")
	var done, points, canceled int64
	moved, carried := []any{}, []any{}
	for _, task := range store.Dicts(store.TaskQueue(store.List(data, "tasks"))) {
		if store.Str(task, "cycle") != id {
			continue
		}
		switch status := task.Value("status"); {
		case !store.TaskClosed(status):
			target := to
			if taskID := store.Str(task, "id"); store.Has(moves, taskID) {
				target = moves.Value(taskID)
			}
			changed, err := applyEdit(ctx, data, task, by, jsonval.NewDict("cycle", target), "carried_from", id)
			if err != nil {
				return nil, nil, err
			}
			if len(changed) > 0 { // the edit and its event take the time of the close
				task.Set("updated_at", now)
				history := store.List(data, "history")
				history[len(history)-1].(jsonval.Dict).Set("time", now)
			}
			carried = append(carried, jsonval.NewDict("task", task.Value("id"), "to", target))
			moved = append(moved, task.Value("id"))
		case status == "canceled":
			canceled++
		default: // done
			done++
			if estimate, ok := jsonval.Int(task.Value("estimate")); ok {
				points += estimate
			}
		}
	}
	cycle.Set("closed", jsonval.NewDict("at", now, "by", by, "auto", auto, "done", done, "done_points", points,
		"canceled", canceled, "carried", carried))
	update := closeUpdate(ctx, data, cycle, author, now)
	setList(data, "updates", append(store.Dicts(store.List(data, "updates")), update))
	return moved, update, nil
}

// closeUpdate is the status update that sums up the close of cycle (which has its closed record), by author at now:
// {id, health, text, author, time, iteration: {cycle, number, name?, done, done_points, canceled, carried, to, auto}},
// where carried counts the moved tasks and to says how many went where: [{cycle, count}], the iterations in the order
// of their numbers and none (cycle null) last. Health is on_track when nothing was carried over, off_track when
// more than half of the iteration's tasks were, at_risk otherwise. The text is in the language of ctx (closeText).
func closeUpdate(ctx context.Context, data, cycle jsonval.Dict, author, now string) jsonval.Dict {
	closed := cycle.Value("closed").(jsonval.Dict)
	carried := store.Dicts(store.List(closed, "carried"))
	cycles := store.Dicts(store.List(data, "cycles"))
	number := func(id string) int64 {
		if at := indexOf(cycles, id); at >= 0 {
			n, _ := jsonval.Int(cycles[at].Value("number"))
			return n
		}
		return 0
	}
	counts := map[string]int64{} // "" is no iteration
	var places []string
	for _, item := range carried {
		place := store.Str(item, "to")
		if counts[place] == 0 {
			places = append(places, place)
		}
		counts[place]++
	}
	sort.SliceStable(places, func(i, j int) bool {
		if (places[i] == "") != (places[j] == "") {
			return places[j] == "" // no iteration last
		}
		return number(places[i]) < number(places[j])
	})
	to := []any{}
	for _, place := range places {
		var target any
		if place != "" {
			target = place
		}
		to = append(to, jsonval.NewDict("cycle", target, "count", counts[place]))
	}
	record := jsonval.NewDict("cycle", cycle.Value("id"), "number", cycle.Value("number"))
	if name := store.Str(cycle, "name"); name != "" {
		record.Set("name", name)
	}
	for _, field := range []string{"done", "done_points", "canceled"} {
		record.Set(field, closed.Value(field))
	}
	record.Set("carried", int64(len(carried))).Set("to", to).Set("auto", closed.Value("auto"))
	done, _ := jsonval.Int(closed.Value("done"))
	canceled, _ := jsonval.Int(closed.Value("canceled"))
	health := "at_risk"
	if total := done + canceled + int64(len(carried)); len(carried) == 0 {
		health = "on_track"
	} else if 2*int64(len(carried)) > total {
		health = "off_track"
	}
	return jsonval.NewDict("id", planningID("up"), "health", health, "text", closeText(ctx, record, number),
		"author", author, "time", now, "iteration", record)
}

// closeText sums up a close (the iteration record of its update) in one line in the language of ctx, such as
// "Iteration 2 completed: 7 done (29 points), 4 carried over — 3 to Iteration 3, 1 left without an iteration.".
// Points show only when the done tasks have some, and canceled tasks only when there are some. Tasks moved out of any
// iteration are "left without an iteration", never "to the backlog": Backlog is a task status, which the close does
// not change. When the destinations would make the line longer than agents read of it (maxSummaryText), it leaves
// them out. number gives an iteration's number by ID.
func closeText(ctx context.Context, record jsonval.Dict, number func(id string) int64) string {
	done, _ := jsonval.Int(record.Value("done"))
	points, _ := jsonval.Int(record.Value("done_points"))
	canceled, _ := jsonval.Int(record.Value("canceled"))
	carried, _ := jsonval.Int(record.Value("carried"))
	to := store.Dicts(store.List(record, "to"))
	var parts []string
	if points > 0 {
		parts = append(parts, i18n.T(ctx, "{done} done ({points})", i18n.P{"done": done,
			"points": i18n.Nf(ctx, "{count} point", "{count} points", points)}))
	} else {
		parts = append(parts, i18n.T(ctx, "{done} done", i18n.P{"done": done}))
	}
	if canceled > 0 {
		parts = append(parts, i18n.T(ctx, "{canceled} canceled", i18n.P{"canceled": canceled}))
	}
	line := func(last string) string {
		summary := append(parts[:len(parts):len(parts)], last) // a copy: the line may be made twice
		params := i18n.P{"number": record.Value("number"), "summary": strings.Join(summary, ", ")}
		if record.Value("auto") == true {
			return i18n.T(ctx, "Iteration {number} completed automatically: {summary}.", params)
		}
		return i18n.T(ctx, "Iteration {number} completed: {summary}.", params)
	}
	switch {
	case carried == 0:
		return line(i18n.T(ctx, "nothing carried over"))
	case len(to) == 1 && store.Str(to[0], "cycle") == "":
		return line(i18n.T(ctx, "{carried} left without an iteration", i18n.P{"carried": carried}))
	case len(to) == 1:
		return line(i18n.T(ctx, "{carried} carried over to Iteration {number}", i18n.P{"carried": carried,
			"number": number(store.Str(to[0], "cycle"))}))
	}
	var places []string
	for _, place := range to {
		if id := store.Str(place, "cycle"); id != "" {
			places = append(places, i18n.T(ctx, "{tasks} to Iteration {number}", i18n.P{"tasks": place.Value("count"),
				"number": number(id)}))
		} else {
			places = append(places, i18n.T(ctx, "{tasks} left without an iteration",
				i18n.P{"tasks": place.Value("count")}))
		}
	}
	text := line(i18n.T(ctx, "{carried} carried over — {destinations}", i18n.P{"carried": carried,
		"destinations": strings.Join(places, ", ")}))
	if jsonval.Len(text) > maxSummaryText {
		text = line(i18n.T(ctx, "{carried} carried over", i18n.P{"carried": carried}))
	}
	return text
}
