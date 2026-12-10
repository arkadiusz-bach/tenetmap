package logicrepo

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// The server keeps the logic of the code fresh by itself (TEN-72), for each project that has generated logic once:
//
//   - a new commit on a task's branch generates the logic of that branch again, so its draft is a preview of the
//     work while the agent pushes, before the pull request;
//   - a new commit on main (a merge) generates main again, so "In the code" is the code of main;
//   - the draft of a task that was closed (done, canceled or deleted) is closed too: its code is in main now, or
//     it will not be.
//
// The owner decides a task's draft once the task waits for review (the inbox shows it then, package inbox).

// WatchActor is the name the server generates and closes drafts under.
const WatchActor = "Tenetmap"

// WatchEvery is how often the server looks at the branches (TENETMAP_LOGIC_WATCH=off turns it off).
var WatchEvery = 2 * time.Minute

// committer is a reader that tells the newest commit of a ref without reading the code (GitHub).
type committer interface {
	Commit(ctx context.Context, repo, ref string) (string, error)
}

// open is whether a task is still open (not done, canceled or deleted).
func open(task py.Dict) bool {
	return task != nil && !py.Truthy(task.Value("deleted_at")) && !store.TaskClosed(task.Value("status"))
}

var watchOnce sync.Once

// StartWatch starts the watcher of this process, once, unless TENETMAP_LOGIC_WATCH or TENETMAP_GITHUB is "off".
func StartWatch() {
	if os.Getenv("TENETMAP_LOGIC_WATCH") == "off" || os.Getenv("TENETMAP_GITHUB") == "off" {
		return
	}
	watchOnce.Do(func() {
		go func() {
			for {
				time.Sleep(WatchEvery)
				if err := WatchAll(context.Background()); err != nil {
					fmt.Fprintf(os.Stderr, "logic watch: %v\n", err)
				}
			}
		}()
	})
}

// WatchAll is one round over every project.
func WatchAll(ctx context.Context) error {
	projects, err := store.Projects(ctx)
	if err != nil {
		return err
	}
	for _, p := range projects {
		id := py.Str(p.Value("id"))
		if _, err := Watch(ctx, id); err != nil {
			fmt.Fprintf(os.Stderr, "logic watch %s: %v\n", id, err)
		}
	}
	return nil
}

// Watch is one round over a project: what it did, as lines ("main", "TEN-7", "closed TEN-7"), for the log and tests.
// A project that never generated logic is left alone.
func Watch(ctx context.Context, projectID string) ([]string, error) {
	ran, err := anyRun(ctx, projectID)
	if err != nil || !ran {
		return nil, err
	}
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var done []string
	closed, err := closeDrafts(ctx, projectID, data)
	if err != nil {
		return nil, err
	}
	done = append(done, closed...)
	listed, err := settings.Repos(ctx, projectID)
	if err != nil {
		return nil, err
	}
	repos := store.Dicts(listed)
	if len(repos) == 0 {
		return done, nil
	}
	tok, err := token(ctx, projectID)
	if err != nil {
		return nil, err
	}
	reader := NewReader(tok)
	heads, ok := reader.(committer)
	if !ok {
		return done, nil
	}
	targets := []py.Dict{nil}
	for _, task := range store.Dicts(store.List(data, "tasks")) {
		if !open(task) {
			continue
		}
		if len(store.List(task, "code_ref")) > 0 {
			targets = append(targets, task)
		}
	}
	for _, task := range targets {
		var id any
		if task != nil {
			id = task.Value("id")
		}
		fresh, err := upToDate(ctx, projectID, reader, heads, repos, task)
		if err != nil || fresh {
			continue // a branch GitHub does not know (deleted after a merge) waits for the task to close
		}
		if _, err := Generate(ctx, Request{ProjectID: projectID, TaskID: id, Actor: WatchActor}, false); err != nil {
			if apperr.Is(err, apperr.Conflict) {
				continue // a generation runs already: the next round looks again
			}
			fmt.Fprintf(os.Stderr, "logic watch %s %v: %v\n", projectID, or(id, "main"), err)
			continue
		}
		done = append(done, py.Str(or(id, "main")))
	}
	return done, nil
}

func or(v, def any) any {
	if v == nil {
		return def
	}
	return v
}

// upToDate says whether the last generation of a branch (task nil: main) read the commits its refs have now.
func upToDate(ctx context.Context, projectID string, reader Reader, heads committer, repos []py.Dict, task py.Dict) (bool, error) {
	srcs, err := sources(ctx, Request{ProjectID: projectID}, repos, task)
	if err != nil {
		return false, err
	}
	if task != nil {
		branch := false
		for _, s := range srcs {
			branch = branch || s.Task
		}
		if !branch {
			return true, nil // the task has no branch in a repository of the project
		}
	}
	var id any
	if task != nil {
		id = task.Value("id")
	}
	last, err := lastGenerate(ctx, projectID, id)
	if err != nil {
		return false, err
	}
	read := map[string]string{}
	if last != nil {
		for _, s := range store.Dicts(store.List(last, "sources")) {
			read[py.Casefold(store.Str(s, "repo"))+"@"+store.Str(s, "ref")] = store.Str(s, "commit")
		}
	}
	fresh := last != nil
	for _, s := range srcs {
		ref := s.Ref
		if ref == "" {
			if ref, err = reader.DefaultBranch(ctx, s.Repo); err != nil {
				return false, err
			}
		}
		commit, err := heads.Commit(ctx, s.Repo, ref)
		if err != nil {
			return false, err
		}
		if read[py.Casefold(s.Repo)+"@"+ref] != commit {
			fresh = false
		}
	}
	return fresh, nil
}

// anyRun says whether the project ever generated logic.
func anyRun(ctx context.Context, projectID string) (bool, error) {
	found := false
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		table, err := store.Row(tx, "SELECT name FROM sqlite_master WHERE type='table' AND name='logic_runs'")
		if err != nil || table == nil {
			return err
		}
		row, err := store.Row(tx, "SELECT id FROM logic_runs WHERE project_id=? AND kind='generate' LIMIT 1", projectID)
		found = row != nil
		return err
	})
	return found, err
}

// lastGenerate is the newest generation of main (task nil) or of a task's branch, nil without one.
func lastGenerate(ctx context.Context, projectID string, task any) (py.Dict, error) {
	run, err := lastRun(ctx, projectID, task)
	if err != nil || run == nil || run.Value("kind") != "generate" {
		return nil, err
	}
	return run, nil
}

// closeDrafts closes the open drafts of logic of tasks that were closed or deleted.
func closeDrafts(ctx context.Context, projectID string, data py.Dict) ([]string, error) {
	all, err := store.Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var done []string
	for _, p := range store.Dicts(all) {
		status := py.Str(p.Value("status"))
		task := p.Value("task_id")
		if task == nil || p.Value("logic_source") == nil || (status != "pending" && status != "changes_requested") {
			continue
		}
		if t, err := store.Task(ctx, data, task); err == nil && open(t) {
			continue
		}
		note := i18n.T(ctx, "The task was closed: its code is in main now, whose logic is generated again, or it will not be.")
		if _, err := store.Decide(ctx, p.Value("id"), p.Value("version"), "reject", WatchActor, note, false); err != nil {
			return done, err
		}
		done = append(done, "closed "+py.Str(task))
	}
	return done, nil
}
