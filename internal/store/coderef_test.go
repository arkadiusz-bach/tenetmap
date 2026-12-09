package store

import (
	"context"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// repos lists repositories for a project as the settings page saves them (package settings, project_repos).
func repos(t *testing.T, ctx context.Context, project string, names ...string) {
	t.Helper()
	err := Transaction(ctx, true, func(tx *Tx) error {
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS project_repos(project_id TEXT NOT NULL, position INTEGER NOT NULL,
            repo TEXT NOT NULL, purpose TEXT NOT NULL DEFAULT '', branch TEXT NOT NULL DEFAULT '',
            PRIMARY KEY(project_id, repo))`); err != nil {
			return err
		}
		for i, n := range names {
			if _, err := tx.Exec("INSERT INTO project_repos VALUES(?,?,?,'','')", project, i, n); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func refused(t *testing.T, err error, part string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), part) {
		t.Fatalf("want an error with %q, got %v", part, err)
	}
}

// In a project with repositories a task is claimed only with its branch, or with no_code; a branch of a foreign
// repository, a bad branch name, or no repository named where the project has several are refused.
func TestATaskThatChangesCodeHasABranch(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	repos(t, ctx, id, "anna/sklep", "anna/web")
	for _, key := range []string{"t-1", "t-2", "t-3"} {
		if _, err := CreateTask(ctx, id, key, "Work "+key, "Owner", NewTask{Anchors: []any{"order"}}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := ClaimTask(ctx, id, "t-1", "agent")
	refused(t, err, "Name the branch")
	_, err = ClaimTask(ctx, id, "t-1", "agent", CodeGiven{Branch: "claude/x"})
	refused(t, err, "give repo too")
	_, err = ClaimTask(ctx, id, "t-1", "agent", CodeGiven{Repo: "obcy/repo", Branch: "claude/x"})
	refused(t, err, "not a repository of this project")
	for _, bad := range []string{"a..b", "-x", "x/", "x.lock", "a b", ".x", "x/.y"} {
		_, err = ClaimTask(ctx, id, "t-1", "agent", CodeGiven{Repo: "anna/sklep", Branch: bad})
		refused(t, err, "is not a branch name")
	}
	_, err = ClaimTask(ctx, id, "t-1", "agent", CodeGiven{Repo: "anna/sklep", Branch: "x", NoCode: true})
	refused(t, err, "either a branch or no_code")
	task, err := ClaimTask(ctx, id, "t-1", "agent", CodeGiven{Repo: "https://github.com/anna/sklep.git", Branch: "claude/x"})
	if err != nil {
		t.Fatal(err)
	}
	if JSON(task.Value("code_ref")) != `[{"repo":"anna/sklep","branch":"claude/x"}]` || task.Value("status") != "in_progress" {
		t.Fatalf("task %s", JSON(task))
	}
	// a second repository joins the first; the same repository again replaces its branch
	task, err = UpdateTask(ctx, id, "t-1", "agent", nil, nil, CodeGiven{Repo: "anna/web", Branch: "claude/x-web"})
	if err != nil {
		t.Fatal(err)
	}
	if JSON(task.Value("code_ref")) != `[{"repo":"anna/sklep","branch":"claude/x"},{"repo":"anna/web","branch":"claude/x-web"}]` {
		t.Fatalf("code_ref %s", JSON(task.Value("code_ref")))
	}
	// the result fills in the commit of each repository
	task, err = RecordResult(ctx, id, "t-1", "agent", "Done", "r-1", nil, py.NewDict("commits",
		[]any{"anna/web@abc1234 Web part", "anna/sklep@def5678 Api part"}))
	if err != nil {
		t.Fatal(err)
	}
	if JSON(task.Value("code_ref")) != `[{"repo":"anna/sklep","branch":"claude/x","commit":"def5678"},`+
		`{"repo":"anna/web","branch":"claude/x-web","commit":"abc1234"}]` {
		t.Fatalf("code_ref %s", JSON(task.Value("code_ref")))
	}

	// no_code: a task that changes nothing in a repository; its result may not have commits
	if _, err := ClaimTask(ctx, id, "t-2", "agent", CodeGiven{NoCode: true}); err != nil {
		t.Fatal(err)
	}
	_, err = RecordResult(ctx, id, "t-2", "agent", "Done", "r-2", nil, py.NewDict("commits", []any{"abc1234 Fix"}))
	refused(t, err, "has no branch")
	if _, err := RecordResult(ctx, id, "t-2", "agent", "Decided", "r-3", nil, nil); err != nil {
		t.Fatal(err)
	}

	// a branch given when the task is created
	task, err = CreateTask(ctx, id, "t-4", "With a branch", "Owner", NewTask{Anchors: []any{"order"},
		Code: CodeGiven{Repo: "anna/web", Branch: "feature/a"}})
	if err != nil || JSON(task.Value("code_ref")) != `[{"repo":"anna/web","branch":"feature/a"}]` {
		t.Fatalf("create: %v %v", err, task)
	}
	if _, err := ClaimTask(ctx, id, "t-4", "agent"); err != nil {
		t.Fatalf("a task with a branch: %v", err)
	}
}

// With one repository the repository may be left out, and the first commit of a result is the branch's newest.
// A project without repositories asks for nothing and takes commits as before.
func TestOneRepositoryAndNone(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	if _, err := CreateTask(ctx, id, "t-1", "Work", "Owner", NewTask{Anchors: []any{"order"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ClaimTask(ctx, id, "t-1", "agent"); err != nil {
		t.Fatalf("no repositories: %v", err)
	}
	if _, err := RecordResult(ctx, id, "t-1", "agent", "Done", "r-1", nil, py.NewDict("commits", []any{"abc1234 Fix"})); err != nil {
		t.Fatalf("no repositories, commits: %v", err)
	}
	_, err := UpdateTask(ctx, id, "t-1", "agent", nil, nil, CodeGiven{Branch: "x"})
	refused(t, err, "lists no repositories")

	repos(t, ctx, id, "anna/sklep")
	if _, err := CreateTask(ctx, id, "t-2", "Work", "Owner", NewTask{Anchors: []any{"order"}}); err != nil {
		t.Fatal(err)
	}
	task, err := ClaimTask(ctx, id, "t-2", "agent", CodeGiven{Branch: "claude/y"})
	if err != nil || JSON(task.Value("code_ref")) != `[{"repo":"anna/sklep","branch":"claude/y"}]` {
		t.Fatalf("one repository: %v %v", err, task)
	}
	task, err = RecordResult(ctx, id, "t-2", "agent", "Done", "r-2", nil, py.NewDict("commits", []any{"0123abcd Fix", "fedc4321 Older"}))
	if err != nil || JSON(task.Value("code_ref")) != `[{"repo":"anna/sklep","branch":"claude/y","commit":"0123abcd"}]` {
		t.Fatalf("commit: %v %v", err, task)
	}
	if _, err := TaskCodeRef(ctx, []any{py.NewDict("repo", "anna/sklep", "branch", "x", "commit", "zzz")}); err == nil {
		t.Fatal("a bad commit was taken")
	}
}
