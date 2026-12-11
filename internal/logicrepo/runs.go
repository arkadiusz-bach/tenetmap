package logicrepo

import (
	"context"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// logic_runs keeps every generation and check: what was read (repository, ref, commit of each), with which
// include, what came of it and the draft it made. The table is made when it is first needed, as the settings make
// theirs, so the schema of the database does not change and an older version of the app still opens it.
const runsTable = `CREATE TABLE IF NOT EXISTS logic_runs(
    id INTEGER PRIMARY KEY AUTOINCREMENT, project_id TEXT NOT NULL, task_id TEXT, actor TEXT NOT NULL,
    kind TEXT NOT NULL, status TEXT NOT NULL, sources TEXT NOT NULL, include TEXT NOT NULL DEFAULT '',
    files INTEGER NOT NULL DEFAULT 0, scenarios INTEGER NOT NULL DEFAULT 0, errors INTEGER NOT NULL DEFAULT 0,
    warnings INTEGER NOT NULL DEFAULT 0, changed TEXT NOT NULL DEFAULT '', proposal_id TEXT,
    proposal_version INTEGER, seconds REAL NOT NULL DEFAULT 0, created_at TEXT NOT NULL)`

// MaxRuns is how many runs of a project are kept; older ones go.
const MaxRuns = 500

func saveRun(ctx context.Context, r Request, task jsonval.Dict, srcs []Source, include []string, out jsonval.Dict,
	took time.Duration, check bool) (int64, error) {
	kind := "generate"
	if check {
		kind = "check"
	} else if r.DryRun {
		kind = "dry_run"
	}
	var taskID, proposalID, version any
	if task != nil {
		taskID = task.Value("id")
	}
	if p, ok := out.Value("proposal").(jsonval.Dict); ok && p != nil {
		proposalID, version = p.Value("id"), p.Value("version")
	}
	var id int64
	err := store.Quiet(ctx, true, func(tx *store.Tx) error {
		if _, err := tx.Exec(runsTable); err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO logic_runs(project_id,task_id,actor,kind,status,sources,include,files,
            scenarios,errors,warnings,changed,proposal_id,proposal_version,seconds,created_at)
            VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, r.ProjectID, taskID, r.Actor, kind, out.Value("status"),
			store.JSON(toAny(srcs)), strings.Join(include, ","), out.Value("files"), out.Value("scenarios"),
			out.Value("errors"), out.Value("warnings"), strings.Join(store.StrList(out.Value("changed_scenarios")), ","),
			proposalID, version, took.Seconds(), store.Now())
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		_, err = tx.Exec(`DELETE FROM logic_runs WHERE project_id=? AND id NOT IN
            (SELECT id FROM logic_runs WHERE project_id=? ORDER BY id DESC LIMIT ?)`, r.ProjectID, r.ProjectID, MaxRuns)
		return err
	})
	return id, err
}

// lastInclude is the include of the project's last run that read something, nil without one.
func lastInclude(ctx context.Context, projectID string) ([]string, error) {
	var out []string
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		table, err := store.Row(tx, "SELECT name FROM sqlite_master WHERE type='table' AND name='logic_runs'")
		if err != nil || table == nil {
			return err
		}
		row, err := store.Row(tx, "SELECT include FROM logic_runs WHERE project_id=? ORDER BY id DESC LIMIT 1", projectID)
		if err == nil && row != nil && store.Str(row, "include") != "" {
			out = strings.Split(store.Str(row, "include"), ",")
		}
		return err
	})
	return out, err
}

// Runs lists the newest runs of a project, of one task when taskID is given.
func Runs(ctx context.Context, projectID string, taskID any, limit int) ([]any, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	out := []any{}
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		table, err := store.Row(tx, "SELECT name FROM sqlite_master WHERE type='table' AND name='logic_runs'")
		if err != nil || table == nil {
			return err
		}
		query := "SELECT * FROM logic_runs WHERE project_id=?"
		args := []any{projectID}
		if jsonval.Truthy(taskID) {
			query += " AND task_id=?"
			args = append(args, jsonval.Str(taskID))
		}
		rows, err := store.Rows(tx, query+" ORDER BY id DESC LIMIT ?", append(args, limit)...)
		for _, row := range rows {
			if src, err := store.Load(store.Str(row, "sources")); err == nil {
				row.Set("sources", src)
			}
			out = append(out, row)
		}
		return err
	})
	return out, err
}
