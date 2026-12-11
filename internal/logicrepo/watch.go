package logicrepo

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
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

// comparer says how many commits a branch has that main does not (GitHub's compare).
type comparer interface {
	Ahead(ctx context.Context, repo, base, head string) (int, error)
}

// open is whether a task is still open (not done, canceled or deleted).
func open(task jsonval.Dict) bool {
	return task != nil && !jsonval.Truthy(task.Value("deleted_at")) && !store.TaskClosed(task.Value("status"))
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

// AnonymousEvery is how many rounds a project without a GitHub token waits between looks: GitHub answers 60
// requests an hour without one, which the pull requests use too.
const AnonymousEvery = 5

var rounds int

// WatchAll is one round over every project.
func WatchAll(ctx context.Context) error {
	projects, err := store.Projects(ctx)
	if err != nil {
		return err
	}
	rounds++
	for _, p := range projects {
		id := jsonval.Str(p.Value("id"))
		if tok, err := token(ctx, id); err == nil && tok == "" && rounds%AnonymousEvery != 0 {
			continue
		}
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
	targets := []jsonval.Dict{nil}
	for _, task := range store.Dicts(store.List(data, "tasks")) {
		if !open(task) {
			continue
		}
		if len(store.List(task, "code_ref")) > 0 {
			targets = append(targets, task)
		}
	}
	for _, task := range targets[1:] {
		if task.Value("status") == "todo" {
			if moved, err := startPushed(ctx, projectID, reader, heads, repos, task); err == nil && moved {
				done = append(done, "started "+jsonval.Str(task.Value("id")))
			}
		}
	}
	released, err := releasedPins(ctx, projectID, data)
	if err != nil {
		return nil, err
	}
	for _, task := range targets {
		var id any
		if task != nil {
			id = task.Value("id")
		}
		fresh, sig, err := upToDate(ctx, projectID, reader, heads, repos, task)
		if task == nil && released && err == nil {
			fresh, sig = false, "released" // a task whose plan main kept closed: main writes itself without it
		}
		if err != nil || fresh {
			continue // a branch GitHub does not know (deleted after a merge) waits for the task to close
		}
		key := projectID + "\x00" + jsonval.Str(or(id, ""))
		if failing.wait(key, sig) {
			continue
		}
		if _, err := Generate(ctx, Request{ProjectID: projectID, TaskID: id, Actor: WatchActor}, false); err != nil {
			if apperr.Is(err, apperr.Conflict) {
				continue // a generation runs already: the next round looks again
			}
			failing.failed(key, sig)
			fmt.Fprintf(os.Stderr, "logic watch %s %v: %v\n", projectID, or(id, "main"), err)
			continue
		}
		failing.done(key)
		done = append(done, jsonval.Str(or(id, "main")))
	}
	return done, nil
}

// releasedPins says whether a task's plan that main kept when it was last written (pins) belongs to a task that has
// closed since: its code is merged (or it never will be), so main writes itself again without the plan.
func releasedPins(ctx context.Context, projectID string, data jsonval.Dict) (bool, error) {
	main, err := MainLogic(ctx, projectID)
	if err != nil || main == nil {
		return false, err
	}
	for _, raw := range store.List(main, "pins") {
		p, err := store.Proposal(ctx, raw, nil, false)
		if err != nil {
			continue // a draft gone with its project
		}
		if t, err := store.Task(ctx, data, p.Value("task_id")); err != nil || !open(t) {
			return true, nil
		}
	}
	return false, nil
}

func or(v, def any) any {
	if v == nil {
		return def
	}
	return v
}

// upToDate says whether the last generation of a branch (task nil: main) read the commits its refs have now, and
// names those commits. A branch never generated is left to its agent: the first generation is theirs.
func upToDate(ctx context.Context, projectID string, reader Reader, heads committer, repos []jsonval.Dict, task jsonval.Dict) (bool, string, error) {
	srcs, err := sources(ctx, Request{ProjectID: projectID}, repos, task)
	if err != nil {
		return false, "", err
	}
	if task != nil {
		branch := false
		for _, s := range srcs {
			branch = branch || s.Task
		}
		if !branch {
			return true, "", nil // the task has no branch in a repository of the project
		}
	}
	var id any
	if task != nil {
		id = task.Value("id")
	}
	if ran, err := Runs(ctx, projectID, id, 1); err != nil || len(ran) == 0 {
		return true, "", err
	}
	refs := map[string]string{} // repository → the ref read now, and its commit
	commits := map[string]string{}
	sig := ""
	for _, s := range srcs {
		ref := s.Ref
		if ref == "" {
			if ref, err = reader.DefaultBranch(ctx, s.Repo); err != nil {
				return false, "", err
			}
		}
		commit, err := heads.Commit(ctx, s.Repo, ref)
		if err != nil {
			return false, "", err
		}
		key := jsonval.Casefold(s.Repo)
		refs[key], commits[key] = ref, commit
		sig += s.Repo + "@" + commit + " "
	}
	last, err := lastGenerate(ctx, projectID, id, refs)
	if err != nil || last == nil {
		return true, "", err // only generations of other refs: this branch was never generated
	}
	for _, s := range store.Dicts(store.List(last, "sources")) {
		if store.Str(s, "commit") != commits[jsonval.Casefold(store.Str(s, "repo"))] {
			return false, sig, nil
		}
	}
	return true, sig, nil
}

// backoff remembers the generations that failed (a fetch, a broken model, a refused draft), which keep no run: the
// same commits are tried again later and later, new commits at once.
type backoff struct {
	mu sync.Mutex
	m  map[string]failure
}

type failure struct {
	sig   string
	count int
	until time.Time
}

var failing = &backoff{m: map[string]failure{}}

// MaxBackoff is the longest wait before the same commits are generated again after failures.
const MaxBackoff = 6 * time.Hour

func (b *backoff) wait(key, sig string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	f, ok := b.m[key]
	return ok && f.sig == sig && time.Now().Before(f.until)
}

func (b *backoff) failed(key, sig string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	f := b.m[key]
	if f.sig != sig {
		f = failure{sig: sig}
	}
	f.count++
	f.until = time.Now().Add(min(WatchEvery*time.Duration(1<<min(f.count, 8)), MaxBackoff))
	b.m[key] = f
}

func (b *backoff) done(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.m, key)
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

// lastGenerate is the newest generation of main (task nil) or of a task's branch that read the same refs (repository
// → ref), nil without one: a generation of another ref (logic_generate with ref) is not one of this branch.
func lastGenerate(ctx context.Context, projectID string, task any, refs map[string]string) (jsonval.Dict, error) {
	runs, err := Runs(ctx, projectID, task, 50)
	if err != nil {
		return nil, err
	}
	for _, r := range store.Dicts(runs) {
		if r.Value("kind") != "generate" || !jsonval.Equal(r.Value("task_id"), task) {
			continue
		}
		srcs := store.Dicts(store.List(r, "sources"))
		same := len(srcs) == len(refs)
		for _, s := range srcs {
			same = same && refs[jsonval.Casefold(store.Str(s, "repo"))] == store.Str(s, "ref")
		}
		if same {
			return r, nil
		}
	}
	return nil, nil
}

// closeDrafts closes the open drafts of logic of tasks that were closed or deleted.
func closeDrafts(ctx context.Context, projectID string, data jsonval.Dict) ([]string, error) {
	all, err := store.Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var done []string
	for _, p := range store.Dicts(all) {
		status := jsonval.Str(p.Value("status"))
		task := p.Value("task_id")
		if task == nil || p.Value("logic_source") == nil || (status != "pending" && status != "changes_requested") {
			continue
		}
		if t, err := store.Task(ctx, data, task); err == nil && open(t) {
			continue
		}
		note := i18n.T(ctx, "The task was closed: its code is in main now, whose logic is generated again, or it will not be.")
		if _, err := store.Decide(ctx, p.Value("id"), p.Value("version"), "reject", WatchActor, note, false); err != nil {
			fmt.Fprintf(os.Stderr, "logic watch %s: closing the draft of %v: %v\n", projectID, task, err)
			continue // the next round tries again; the branches are looked at all the same
		}
		done = append(done, "closed "+jsonval.Str(task))
	}
	return done, nil
}

// startPushed moves a task in To do to In progress when its branch has commits main has not: the first push to it
// (TEN-103). A branch GitHub does not know yet, or one still at main's commit, leaves the task as it is.
func startPushed(ctx context.Context, projectID string, reader Reader, heads committer, repos []jsonval.Dict, task jsonval.Dict) (bool, error) {
	srcs, err := sources(ctx, Request{ProjectID: projectID}, repos, task)
	if err != nil {
		return false, err
	}
	for _, s := range srcs {
		if !s.Task {
			continue
		}
		commit, err := heads.Commit(ctx, s.Repo, s.Ref)
		if err != nil || commit == "" {
			continue
		}
		def, err := reader.DefaultBranch(ctx, s.Repo)
		if err != nil {
			continue
		}
		mainCommit, err := heads.Commit(ctx, s.Repo, def)
		if err != nil || mainCommit == commit {
			continue
		}
		// a branch made at an older commit of main, with nothing pushed, differs from main too: only commits main
		// does not have are a push
		if cmp, ok := reader.(comparer); ok {
			if ahead, err := cmp.Ahead(ctx, s.Repo, mainCommit, commit); err != nil || ahead == 0 {
				continue
			}
		}
		short := commit
		if len(short) > 7 {
			short = short[:7]
		}
		note := &store.Local{Text: i18n.N_("The first push to the branch {branch} ({repo} @ {commit}) started the work."),
			Params: i18n.P{"branch": s.Ref, "repo": s.Repo, "commit": short}}
		return store.StartPushedTask(ctx, projectID, task.Value("id"), WatchActor, note)
	}
	return false, nil
}
