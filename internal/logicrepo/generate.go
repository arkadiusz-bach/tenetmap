package logicrepo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/logicgen"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// Request is one call of logic_generate or logic_check. With a task, each repository of the project is read at the
// task's branch where the task has one there, and at its main branch elsewhere (the rule of joining branches,
// TEN-71). Without one, Repo is read at Ref (default: its main branch) and the other repositories at main. Include
// limits the reading of every repository to some folders; nil takes the include of the project's last run.
type Request struct {
	ProjectID string
	TaskID    any
	Repo, Ref any
	Include   any
	DryRun    bool
	Actor     any
}

// MaxProblems is the most problems an answer lists; the counts cover all of them.
const MaxProblems = 200

// NewReader makes the reader of a project's repositories; tests replace it with one of a fake GitHub.
var NewReader = func(token string) Reader { return NewGitHub(token) }

// Reader reads repositories (GitHub, or a fake one in tests).
type Reader interface {
	DefaultBranch(ctx context.Context, repo string) (string, error)
	Fetch(ctx context.Context, repo, ref string, include []string, want map[string]bool) (*Snapshot, error)
}

var running sync.Map // project → *sync.Mutex: one generation per project at a time

func invalid(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Invalidf(i18n.T(ctx, text, params...))
}

// Source is the repository, the ref and the commit one run read.
type Source struct {
	Repo   string `json:"repo"`
	Ref    string `json:"ref"`
	Commit string `json:"commit,omitempty"`
	Files  int    `json:"files"`
	Task   bool   `json:"task_branch,omitempty"` // the ref is the task's branch
	// Paths are the files with @logic read from this repository, so a line of the logic links to its repository.
	Paths []string `json:"paths,omitempty"`
}

// token is the project's read-only GitHub token, "" without one.
func token(ctx context.Context, projectID string) (string, error) {
	var out string
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		table, err := store.Row(tx, "SELECT name FROM sqlite_master WHERE type='table' AND name='github_access'")
		if err != nil || table == nil {
			return err
		}
		row, err := store.Row(tx, "SELECT token FROM github_access WHERE project_id=?", projectID)
		if err == nil && row != nil {
			out = store.Str(row, "token")
		}
		return err
	})
	return out, err
}

// sources is which repository is read at which ref.
func sources(ctx context.Context, r Request, repos []jsonval.Dict, task jsonval.Dict) ([]Source, error) {
	branches := map[string]string{}
	for _, ref := range store.Dicts(store.List(task, "code_ref")) {
		branches[jsonval.Casefold(store.Str(ref, "repo"))] = store.Str(ref, "branch")
	}
	asked := ""
	if jsonval.Truthy(r.Repo) {
		if asked = store.RepoOf(r.Repo); asked == "" {
			return nil, invalid(ctx, "“{repo}” is not a GitHub repository. Give owner/name or the address from the browser.",
				i18n.P{"repo": jsonval.Slice(jsonval.Str(r.Repo), 0, 120)})
		}
	}
	ref := ""
	if jsonval.Truthy(r.Ref) {
		var err error
		if ref, err = store.Branch(ctx, r.Ref); err != nil {
			return nil, err
		}
		if asked == "" {
			if len(repos) != 1 {
				return nil, invalid(ctx, "Give repo with ref: the project has several repositories.")
			}
			asked = store.Str(repos[0], "repo")
		}
	}
	var out []Source
	found := asked == ""
	for _, repo := range repos {
		name := store.Str(repo, "repo")
		s := Source{Repo: name, Ref: store.Str(repo, "branch")}
		if b := branches[jsonval.Casefold(name)]; b != "" {
			s.Ref, s.Task = b, true
		}
		if jsonval.Casefold(name) == jsonval.Casefold(asked) {
			found = true
			if ref != "" {
				s.Ref, s.Task = ref, false
			}
		}
		out = append(out, s)
	}
	if !found {
		return nil, invalid(ctx, "{repo} is not a repository of this project.", i18n.P{"repo": asked})
	}
	return out, nil
}

func includeOf(ctx context.Context, value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	list, ok := value.([]any)
	if !ok || len(list) > 50 {
		return nil, invalid(ctx, "include is a list of at most 50 folders or files of the repository.")
	}
	var out []string
	for _, v := range list {
		s, ok := v.(string)
		s = strings.Trim(jsonval.Strip(s), "/")
		if !ok || s == "" || len(s) > 300 || strings.Contains(s, "..") || strings.HasPrefix(s, ".") && s != "." {
			return nil, invalid(ctx, "include is a list of at most 50 folders or files of the repository.")
		}
		out = append(out, s)
	}
	return out, nil
}

// Generate reads the code, makes the logic and, unless r.DryRun, saves it as a draft of the map (a new version of
// the draft of the same task, if one is pending). check makes it a logic_check: the full report, never a draft.
func Generate(ctx context.Context, r Request, check bool) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, r.Actor, "actor", true); err != nil {
		return nil, err
	}
	include, err := includeOf(ctx, r.Include)
	if err != nil {
		return nil, err
	}
	data, err := store.MapData(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	var task jsonval.Dict
	if jsonval.Truthy(r.TaskID) {
		if task, err = store.Task(ctx, data, r.TaskID); err != nil {
			return nil, err
		}
	}
	listed, err := settings.Repos(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	repos := store.Dicts(listed)
	if len(repos) == 0 {
		return nil, invalid(ctx, "The project lists no repositories. The owner adds them in the project's settings.")
	}
	srcs, err := sources(ctx, r, repos, task)
	if err != nil {
		return nil, err
	}
	if include == nil {
		if include, err = lastInclude(ctx, r.ProjectID); err != nil {
			return nil, err
		}
	}
	lock, _ := running.LoadOrStore(r.ProjectID, &sync.Mutex{})
	if !lock.(*sync.Mutex).TryLock() {
		return nil, apperr.Conflictf(i18n.T(ctx, "The logic of this project is being generated already. Try again in a minute."))
	}
	defer lock.(*sync.Mutex).Unlock()
	started := time.Now()

	unitsAnswer, err := store.Units(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	units, _ := unitsAnswer.Value("units").(jsonval.Dict)
	if units == nil || units.Len() == 0 {
		return nil, invalid(ctx, "The project has no model by services yet, so there are no scenarios to give logic to.")
	}
	model, err := logicgen.ParseModel([]byte(store.JSON(units)))
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, c := range model.Code {
		if c.File != "" {
			want[c.File] = true
		}
	}
	tok, err := token(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	reader := NewReader(tok)
	var files []logicgen.File
	other := map[string][]byte{}
	seen := map[string]string{}
	var extra []logicgen.Problem
	for i := range srcs {
		s := &srcs[i]
		if s.Ref == "" {
			if s.Ref, err = reader.DefaultBranch(ctx, s.Repo); err != nil {
				return nil, fetchFailed(ctx, err)
			}
		}
		snap, err := reader.Fetch(ctx, s.Repo, s.Ref, include, want)
		if err != nil {
			return nil, fetchFailed(ctx, err)
		}
		s.Commit, s.Files = snap.Commit, len(snap.Files)
		for _, f := range snap.Files {
			if first, ok := seen[f.Path]; ok {
				extra = append(extra, logicgen.Problem{File: f.Path, Msg: "the file is in " + first + " and in " +
					s.Repo + "; only the one of " + first + " is read"})
				continue
			}
			seen[f.Path] = s.Repo
			s.Paths = append(s.Paths, f.Path)
			files = append(files, f)
		}
		for p, b := range snap.Other {
			if _, ok := other[p]; !ok {
				other[p] = b
			}
		}
	}
	sortFiles(files)
	read := func(file string) ([]byte, error) {
		if b, ok := other[file]; ok {
			return b, nil
		}
		return nil, errors.New("not read")
	}
	// The stored logic is what the generation replaces: its differences are the diff, not problems.
	fresh := *model
	fresh.Stored = nil
	report := logicgen.Check(files, &fresh, read)
	problems := append(report.Problems, extra...)
	merged, changed, unknown, err := Merge(units, report.Result)
	if err != nil {
		return nil, err
	}
	unitsCheck, err := store.CheckUnits(ctx, r.ProjectID, merged)
	if err != nil {
		return nil, err
	}
	out := jsonval.NewDict("project_id", r.ProjectID, "sources", toAny(srcs), "files", int64(report.Files),
		"scenarios", int64(report.Scenarios), "errors", int64(report.Errors), "warnings", int64(report.Warnings+len(extra)))
	if task != nil {
		out.Set("task_id", task.Value("id"))
	}
	shown := problems
	if len(shown) > MaxProblems {
		shown = shown[:MaxProblems]
		out.Set("problems_more", int64(len(problems)-MaxProblems))
	}
	out.Set("problems", toAny(shown))
	out.Set("changed_scenarios", strList(changed))
	if len(unknown) > 0 {
		out.Set("unknown_scenarios", strList(unknown))
		out.Set("unknown_note", i18n.T(ctx, "The code opens these scenarios, which the model does not have: add them to the "+
			"model (propose_unit_change) or correct start= in the code."))
	}
	out.Set("diff", toAny(Diff(units, merged, changed)))
	checkOK := unitsCheck.Value("ok") == true
	out.Set("model_check", jsonval.NewDict("ok", checkOK, "errors", getOr(unitsCheck, "errors", []any{})))
	if check {
		out.Set("logic", logicOf(merged, changed))
	}
	status, note := "checked", ""
	var proposal jsonval.Dict
	switch {
	case check:
	case report.Errors > 0:
		status, note = "failed", i18n.T(ctx, "The code has errors in its @logic annotations: no draft. Correct them and "+
			"generate again.")
	case !checkOK:
		status, note = "failed", i18n.T(ctx, "The merged model breaks the rules of the System (model_check): no draft.")
	case r.DryRun:
		status, note = "dry_run", i18n.T(ctx, "dry_run: nothing was saved.")
	case mainBranch(r, task):
		// The code of main is merged already: its logic is kept as main's and written into the plan without a
		// decision (assumption z-plan-z-zadania). The plan stays only for what the code does not open yet.
		// A scenario an open task's approved plan changes keeps its plan: the planned steps wait for that task's
		// code, and the view Code shows how the plan differs from main.
		opened := codeScenarios(units, report.Result)
		code := store.CopyDict(merged)
		kept, pins, moves, holds, err := keepPlanned(ctx, r.ProjectID, units, merged, opened)
		if err != nil {
			return nil, err
		}
		applied, err := applyMain(ctx, r, merged, unitsAnswer.Value("revision"), srcs, changed)
		if err != nil {
			return nil, err
		}
		// main's logic is kept once the plan took it, so a failed write leaves the previous one to compare with
		if err := saveMain(ctx, r.ProjectID, code, opened, srcs, pins); err != nil {
			return nil, err
		}
		notePlans(ctx, r.ProjectID, srcs, moves, holds)
		if err := moveWaitingPlans(ctx, r.ProjectID, srcs); err != nil {
			fmt.Fprintf(os.Stderr, "moving the waiting plans of %s: %v\n", r.ProjectID, err)
		}
		status, note = "unchanged", i18n.T(ctx, "The logic in the code of main is the same as the plan.")
		if applied {
			status, note = "applied", i18n.T(ctx, "The logic of main was written into the plan: the code is merged, so no "+
				"one decides it.")
		}
		if len(kept) > 0 {
			out.Set("kept_plan", toAny(kept))
			note += " " + i18n.T(ctx, "The plan of {scenarios} stays: it waits for the code of its task.",
				i18n.P{"scenarios": strings.Join(kept, ", ")})
		}
	case len(changed) == 0:
		status, note = "unchanged", i18n.T(ctx, "The logic in the code is the same as the plan: no draft.")
	case task == nil:
		status, note = "checked", i18n.T(ctx, "A generation of another branch without a task makes no draft: every draft "+
			"belongs to a task. Give task_id.")
	default:
		proposal, err = propose(ctx, r, task, merged, unitsAnswer.Value("revision"), srcs, changed)
		if err != nil {
			return nil, err
		}
		status = "proposed"
	}
	if note != "" {
		out.Set("note", note)
	}
	out.Set("status", status)
	if proposal != nil {
		out.Set("proposal", proposal)
	}
	id, err := saveRun(ctx, r, task, srcs, include, out, time.Since(started), check)
	if err != nil {
		return nil, err
	}
	out.Set("run_id", id)
	return out, nil
}

func fetchFailed(ctx context.Context, err error) error {
	var fe *FetchError
	if errors.As(err, &fe) {
		return apperr.Invalidf(fe.Msg)
	}
	return err
}

// propose saves the merged model as a draft of the map. The logic of a task's branch revises the pending draft of
// the same task and author, so the branch keeps one draft whose versions follow its pushes.
func propose(ctx context.Context, r Request, task jsonval.Dict, merged jsonval.Dict, revision any, srcs []Source,
	changed []string) (jsonval.Dict, error) {
	opts := store.ProposeArgs{Fields: jsonval.NewDict("logic_source", toAny(srcs)), Refresh: true}
	label := "main"
	var target any
	if task != nil {
		target = task.Value("id")
		opts.Fields.Set("task_id", target)
		label = jsonval.Str(target)
	}
	// One open draft of logic per branch (a task's, or main): a new generation revises it, whoever made it (TEN-72).
	// A generation of another ref (repo and ref given) is a draft of its own, never main's or a task's.
	if jsonval.Truthy(r.Repo) || jsonval.Truthy(r.Ref) {
		opts.Refresh = false
		opts.Fields.Set("logic_ref", strings.Trim(jsonval.Str(or(r.Repo, ""))+"@"+jsonval.Str(or(r.Ref, "")), "@"))
	} else if p, err := openLogicDraft(ctx, r.ProjectID, target); err != nil {
		return nil, err
	} else {
		if p != nil {
			opts.ProposalID, opts.ExpectedVersion = p.Value("id"), p.Value("version")
		}
		if task != nil {
			base, err := branchBase(ctx, r.ProjectID, p, merged, changed)
			if err != nil {
				return nil, err
			}
			if base != nil {
				opts.Fields.Set("logic_base", base)
			}
		}
	}
	var refs []string
	for _, s := range srcs {
		c := s.Commit
		if len(c) > 7 {
			c = c[:7]
		}
		refs = append(refs, s.Repo+"@"+s.Ref+" ("+c+")")
	}
	reason := i18n.T(ctx, "Logic generated from the code ({source}) for {target}: {scenarios}.", i18n.P{
		"source": strings.Join(refs, ", "), "target": label, "scenarios": strings.Join(changed, ", ")})
	answer, err := store.ProposeUnits(ctx, r.ProjectID, merged, r.Actor, reason, revision, false, opts)
	if err != nil {
		return nil, err
	}
	p, _ := answer.Value("proposal").(jsonval.Dict)
	return p, nil
}

// branchBase is the logic of main a task's branch started from, by scenario, which the places the branch changes are
// counted from (TEN-103): as a pull request is compared with its merge base, not with main as it is now, so that what
// main got since is not taken for a change of the branch. It is main's logic at the branch's first draft, and main's
// logic now once the branch has all main changed since (it was merged with main or rebased on it).
func branchBase(ctx context.Context, projectID string, draft jsonval.Dict, merged jsonval.Dict, changed []string) (jsonval.Dict, error) {
	main, err := store.MainLogic(ctx, projectID)
	if err != nil || main == nil {
		return nil, err // no main yet: the branch is counted from the System
	}
	var old jsonval.Dict
	if draft != nil {
		old, _ = draft.Value("logic_base").(jsonval.Dict)
	}
	branch := logicOf(merged, changed)
	out := ojson.NewObject()
	for _, id := range changed {
		now, has := mainScenario(main, id)
		if !has {
			continue
		}
		base := now
		if old != nil {
			if was, ok := old.Get(id); ok && was != nil && !store.SameLogic(was, now) {
				mine, _ := branch.Get(id)
				// the branch keeps its first base until it holds what main changed since
				if got, conflicts := store.MergeLogic(was, mine, now); len(conflicts) > 0 || !store.SameLogic(got, mine) {
					base = ojson.Clone(was)
				}
			}
		}
		out.Set(id, base)
	}
	return out, nil
}

// openLogicDraft is the newest open (pending, or sent back for changes) draft of logic_generate for a task (nil: for main), nil without one.
func openLogicDraft(ctx context.Context, projectID string, task any) (jsonval.Dict, error) {
	all, err := store.Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, p := range store.Dicts(all) {
		status := p.Value("status")
		if (status == "pending" || status == "changes_requested") && p.Value("logic_source") != nil && p.Value("logic_ref") == nil &&
			((task == nil && p.Value("task_id") == nil) || (task != nil && jsonval.Equal(p.Value("task_id"), task))) {
			return p, nil
		}
	}
	return nil, nil
}

func logicOf(units jsonval.Dict, ids []string) jsonval.Dict {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	out := ojson.NewObject()
	for _, s := range store.Dicts(store.List(units, "scenarios")) {
		if want[store.Str(s, "id")] {
			out.Set(store.Str(s, "id"), s.Value("logic"))
		}
	}
	return out
}

func getOr(d jsonval.Dict, key string, def any) any {
	if v, ok := d.Get(key); ok {
		return v
	}
	return def
}

func strList(l []string) []any {
	out := []any{}
	for _, s := range l {
		out = append(out, s)
	}
	return out
}

// toAny turns a Go value into the JSON values of the app (jsonval.Dict, []any).
func toAny(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	out, err := ojson.LoadsPy(b)
	if err != nil {
		return nil
	}
	if out == nil {
		return []any{}
	}
	return out
}
