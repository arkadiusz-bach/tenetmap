// Package agents is the owner's side of the agents the app runs itself: which provider CLIs the server has and
// whether they are signed in (agent_access.py), the panel's planner and assistant (agent_panel.py), and the history
// and usage of the assistant's runs (agent_usage.py).
package agents

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// History and usage of the panel assistant: every Claude or Codex run, when, with which model, how long, how many
// tokens, which steps it took and what it created. Kept in its own table of the app database, created on first use.

const usageSchema = `CREATE TABLE IF NOT EXISTS assistant_runs(
    id TEXT PRIMARY KEY, project_id TEXT, provider TEXT, model TEXT, message TEXT,
    started_at INTEGER, finished_at INTEGER, state TEXT, error TEXT,
    steps TEXT, drafts TEXT, tasks TEXT,
    input_tokens INTEGER, output_tokens INTEGER, cached_tokens INTEGER, cost_usd REAL,
    conversation_id TEXT, events TEXT)`

var (
	usageAdded  = [][2]string{{"conversation_id", "TEXT"}, {"events", "TEXT"}}
	usageFields = []string{"id", "project_id", "provider", "model", "message", "started_at", "finished_at", "state",
		"error", "steps", "drafts", "tasks", "input_tokens", "output_tokens", "cached_tokens", "cost_usd",
		"conversation_id", "events"}
	usageJSON = []string{"steps", "drafts", "tasks"}
)

func usageTable(tx *store.Tx) error {
	if _, err := tx.Exec(usageSchema); err != nil {
		return err
	}
	columns, err := store.Rows(tx, "PRAGMA table_info(assistant_runs)")
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, c := range columns {
		have[jsonval.Str(c.Value("name"))] = true
	}
	for _, a := range usageAdded {
		if !have[a[0]] {
			if _, err := tx.Exec("ALTER TABLE assistant_runs ADD COLUMN " + a[0] + " " + a[1]); err != nil {
				return err
			}
		}
	}
	_, err = tx.Exec("CREATE INDEX IF NOT EXISTS assistant_runs_conversation ON assistant_runs(conversation_id, started_at)")
	return err
}

// usageTx runs fn on the table of runs. The history is not part of the project data, so it never wakes the
// browsers that wait for a change.
func usageTx(ctx context.Context, write bool, fn func(*store.Tx) error) error {
	return store.Quiet(ctx, true, func(tx *store.Tx) error {
		if err := usageTable(tx); err != nil {
			return err
		}
		return fn(tx)
	})
}

func dict(v any) jsonval.Dict {
	d, _ := v.(jsonval.Dict)
	return d
}

func get(d jsonval.Dict, key string) any {
	if d == nil {
		return nil
	}
	return d.Value(key)
}

// pyInt is Python's int() of a value: whole numbers, floats cut to their whole part, booleans and numeric text.
func pyInt(v any) (int64, error) {
	switch t := v.(type) {
	case bool:
		if t {
			return 1, nil
		}
		return 0, nil
	case int64:
		return t, nil
	case int:
		return int64(t), nil
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return 0, apperr.Invalidf("cannot convert float " + jsonval.Float(t) + " to integer")
		}
		return int64(t), nil
	case string:
		n, err := strconv.ParseInt(strings.ReplaceAll(jsonval.Strip(t), "_", ""), 10, 64)
		if err != nil {
			return 0, apperr.Invalidf(fmt.Sprintf("invalid literal for int() with base 10: %s", jsonval.Repr(t)))
		}
		return n, nil
	}
	return 0, apperr.Invalidf(fmt.Sprintf("int() argument must be a string, a bytes-like object or a real number, not '%s'",
		typeName(v)))
}

// pyFloat is Python's float() of a value.
func pyFloat(v any) (float64, error) {
	switch t := v.(type) {
	case bool:
		if t {
			return 1, nil
		}
		return 0, nil
	case int64:
		return float64(t), nil
	case float64:
		return t, nil
	case string:
		f, err := strconv.ParseFloat(strings.ReplaceAll(jsonval.Strip(t), "_", ""), 64)
		if err != nil {
			return 0, apperr.Invalidf("could not convert string to float: " + jsonval.Repr(t))
		}
		return f, nil
	}
	return 0, apperr.Invalidf(fmt.Sprintf("float() argument must be a string or a real number, not '%s'", typeName(v)))
}

func typeName(v any) string {
	switch v.(type) {
	case nil:
		return "NoneType"
	case []any:
		return "list"
	case jsonval.Dict:
		return "dict"
	}
	return fmt.Sprintf("%T", v)
}

func or(v any, def any) any {
	if jsonval.Truthy(v) {
		return v
	}
	return def
}

// storedEvents are the events for replaying the conversation; tool inputs can be whole maps, so they are left out.
func storedEvents(events []any) string {
	out := make([]any, 0, len(events))
	for _, e := range events {
		d := dict(e)
		c := ojson.NewObject()
		if d != nil {
			for _, k := range d.Keys() {
				if k != "input" && k != "usage" {
					c.Set(k, d.Value(k))
				}
			}
		}
		out = append(out, c)
	}
	return ojson.Dumps(out, -1)
}

// UsageOf sums the token counts and cost the agent reported in its events.
func UsageOf(events []any) (jsonval.Dict, error) {
	var input, output, cached int64
	var cost any
	for _, event := range events {
		usage := dict(get(dict(event), "usage"))
		if usage == nil {
			continue
		}
		// Claude counts prompt text written to its cache separately; it is still fresh input.
		a, err := pyInt(or(usage.Value("input_tokens"), int64(0)))
		if err != nil {
			return nil, err
		}
		b, err := pyInt(or(usage.Value("cache_creation_input_tokens"), int64(0)))
		if err != nil {
			return nil, err
		}
		input += a + b
		o, err := pyInt(or(usage.Value("output_tokens"), int64(0)))
		if err != nil {
			return nil, err
		}
		output += o
		c, err := pyInt(or(or(usage.Value("cache_read_input_tokens"), usage.Value("cached_input_tokens")), int64(0)))
		if err != nil {
			return nil, err
		}
		cached += c
		if v := usage.Value("cost_usd"); v != nil {
			f, err := pyFloat(v)
			if err != nil {
				return nil, err
			}
			total, _ := cost.(float64)
			cost = total + f
		}
	}
	return jsonval.NewDict("input_tokens", input, "output_tokens", output, "cached_tokens", cached, "cost_usd", cost), nil
}

// Record stores a finished run with the steps, drafts and tasks of its events.
func Record(ctx context.Context, run jsonval.Dict, events []any) error {
	type step struct {
		tool any
		ok   any
	}
	var steps []*step
	drafts, tasks := []any{}, []any{}
	var failure any
	for _, e := range events {
		event := dict(e)
		switch get(event, "kind") {
		case "tool":
			steps = append(steps, &step{get(event, "tool"), nil})
		case "tool_result":
			for i := len(steps) - 1; i >= 0; i-- {
				if jsonval.Equal(steps[i].tool, get(event, "tool")) && steps[i].ok == nil {
					steps[i].ok = jsonval.Truthy(get(event, "ok"))
					break
				}
			}
			if jsonval.Truthy(get(event, "draft")) {
				drafts = append(drafts, jsonval.NewDict("id", event.Value("draft"), "version", event.Value("version")))
			}
			if jsonval.Truthy(get(event, "task")) {
				tasks = append(tasks, jsonval.NewDict("id", event.Value("task"), "title", event.Value("title")))
			}
		case "done":
			if !jsonval.Truthy(get(event, "ok")) {
				failure = jsonval.Slice(jsonval.Str(or(get(event, "text"), "")), 0, 500)
			}
		}
	}
	stepList := []any{}
	for _, s := range steps {
		stepList = append(stepList, jsonval.NewDict("tool", s.tool, "ok", s.ok))
	}
	usage, err := UsageOf(events)
	if err != nil {
		return err
	}
	for _, key := range []string{"id", "project_id", "provider", "started_at", "state"} {
		if _, ok := run.Get(key); !ok {
			return apperr.Invalidf("'" + key + "'")
		}
	}
	row := map[string]any{
		"id": run.Value("id"), "project_id": run.Value("project_id"), "provider": run.Value("provider"),
		"model": run.Value("model"), "message": jsonval.Slice(jsonval.Str(or(run.Value("message"), "")), 0, 8000),
		"started_at": run.Value("started_at"), "finished_at": time.Now().Unix(), "state": run.Value("state"),
		"error": failure, "steps": ojson.Dumps(stepList, -1), "drafts": ojson.Dumps(drafts, -1),
		"tasks": ojson.Dumps(tasks, -1), "conversation_id": run.Value("conversation_id"),
		"events": storedEvents(events), "input_tokens": usage.Value("input_tokens"),
		"output_tokens": usage.Value("output_tokens"), "cached_tokens": usage.Value("cached_tokens"),
		"cost_usd": usage.Value("cost_usd"),
	}
	values := make([]any, len(usageFields))
	for i, k := range usageFields {
		values[i] = row[k]
	}
	query := "INSERT OR REPLACE INTO assistant_runs(" + strings.Join(usageFields, ",") + ") VALUES(" +
		strings.TrimSuffix(strings.Repeat("?,", len(usageFields)), ",") + ")"
	return usageTx(ctx, true, func(tx *store.Tx) error {
		_, err := tx.Exec(query, values...)
		return err
	})
}

func usageRow(row jsonval.Dict) (jsonval.Dict, error) {
	row.Delete("events")
	for _, key := range usageJSON {
		text, _ := row.Value(key).(string)
		if text == "" {
			text = "[]"
		}
		value, err := store.Load(text)
		if err != nil {
			return nil, err
		}
		row.Set(key, value)
	}
	started, _ := jsonval.Int(row.Value("started_at"))
	finished := started
	if f, ok := jsonval.Int(row.Value("finished_at")); ok && f != 0 {
		finished = f
	}
	row.Set("duration_s", max(0, finished-started))
	return row, nil
}

func totals(rows []jsonval.Dict) jsonval.Dict {
	var runs, failed, drafts, tasks int64
	sums := map[string]int64{}
	var cost any
	for _, r := range rows {
		runs++
		if r.Value("state") != "done" {
			failed++
		}
		for _, key := range []string{"input_tokens", "output_tokens", "cached_tokens", "duration_s"} {
			n, _ := jsonval.Int(r.Value(key))
			sums[key] += n
		}
		if v, ok := jsonval.Number(r.Value("cost_usd")); ok {
			total, _ := cost.(float64)
			cost = total + v
		}
		drafts += int64(len(r.List("drafts")))
		tasks += int64(len(r.List("tasks")))
	}
	return jsonval.NewDict("runs", runs, "failed", failed, "input_tokens", sums["input_tokens"],
		"output_tokens", sums["output_tokens"], "cached_tokens", sums["cached_tokens"], "cost_usd", cost,
		"drafts", drafts, "tasks", tasks, "duration_s", sums["duration_s"])
}

// History is the latest runs (limit of them, 1 to 500) and the totals of the last day, the last week and each
// provider in the week. now is the current time in epoch seconds (nil for now).
func History(ctx context.Context, limit any, now any) (jsonval.Dict, error) {
	if limit == nil {
		limit = int64(50)
	}
	n, err := pyInt(limit)
	if err != nil {
		return nil, err
	}
	at := time.Now().Unix()
	if jsonval.Truthy(now) {
		if at, err = pyInt(now); err != nil {
			return nil, err
		}
	}
	var recent, week []jsonval.Dict
	err = usageTx(ctx, false, func(tx *store.Tx) error {
		rows, err := store.Rows(tx, "SELECT * FROM assistant_runs ORDER BY started_at DESC LIMIT ?", max(1, min(n, 500)))
		if err != nil {
			return err
		}
		for _, r := range rows {
			item, err := usageRow(r)
			if err != nil {
				return err
			}
			recent = append(recent, item)
		}
		rows, err = store.Rows(tx, "SELECT * FROM assistant_runs WHERE started_at >= ?", at-7*86400)
		if err != nil {
			return err
		}
		for _, r := range rows {
			item, err := usageRow(r)
			if err != nil {
				return err
			}
			week = append(week, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var day []jsonval.Dict
	providers := map[string][]jsonval.Dict{}
	for _, r := range week {
		if s, _ := jsonval.Int(r.Value("started_at")); s >= at-86400 {
			day = append(day, r)
		}
		name := jsonval.Str(r.Value("provider"))
		providers[name] = append(providers[name], r)
	}
	names := make([]string, 0, len(providers))
	for name := range providers {
		names = append(names, name)
	}
	sort.Strings(names)
	byProvider := ojson.NewObject()
	for _, name := range names {
		byProvider.Set(name, totals(providers[name]))
	}
	runs := make([]any, len(recent))
	for i, r := range recent {
		runs[i] = r
	}
	return jsonval.NewDict("runs", runs, "day", totals(day), "week", totals(week), "by_provider", byProvider), nil
}

// Conversation is the finished runs of one panel conversation, oldest first, with their events for replay.
func Conversation(ctx context.Context, conversationID any, limit int64) ([]jsonval.Dict, error) {
	var rows []jsonval.Dict
	err := usageTx(ctx, false, func(tx *store.Tx) error {
		var err error
		rows, err = store.Rows(tx, `SELECT id, provider, model, message, state, started_at, events FROM assistant_runs
                             WHERE conversation_id=? ORDER BY started_at DESC LIMIT ?`, conversationID, limit)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := []jsonval.Dict{}
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		text, _ := r.Value("events").(string)
		if text == "" {
			text = "[]"
		}
		events, err := store.Load(text)
		if err != nil {
			return nil, err
		}
		out = append(out, jsonval.NewDict("id", r.Value("id"), "provider", r.Value("provider"), "model", r.Value("model"),
			"message", r.Value("message"), "state", r.Value("state"), "started_at", r.Value("started_at"),
			"events", events))
	}
	return out, nil
}
