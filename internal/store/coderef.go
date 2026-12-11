package store

import (
	"context"
	"regexp"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// The code of a task (assumption zs-zadanie-repo-galaz): a task that changes anything in a repository (the code, its
// tests, the documentation in the repository, comments, annotations) names the repository of the project and the
// branch the change is made on, and the result fills in its newest commit. The task keeps it as code_ref, a list
// of {repo, branch, commit} with one entry: one task with code is one repository, one branch and one pull request
// (assumption z-zadanie-jedno-repo); a change across several repositories is a parent task without code with a
// subtask for each. In the other repositories of the project the task's code is their main branch.
//
// A task that changes nothing in a repository (a decision, a review) says so with no_code; then it needs no branch.

// MaxCodeRefs is the most repositories one task names; a project lists at most as many.
const MaxCodeRefs = 20

var (
	repoName   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)
	branchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/+-]{0,199}$`)
	commitSHA  = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	// repoCommit is a line of a result's commits that names its repository: "owner/name@abc1234 Subject".
	repoCommit = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+)@([0-9a-f]{7,40})\b`)
	repoHost   = regexp.MustCompile(`^(https?://)?(www\.)?github\.com/`)
)

// RepoOf is owner/name from a name or from the address of the repository in the browser; "" when it is neither.
func RepoOf(value any) string {
	s, _ := value.(string)
	s = repoHost.ReplaceAllString(jsonval.Strip(s), "")
	s = strings.TrimRight(strings.TrimSuffix(strings.TrimRight(s, "/"), ".git"), "/")
	if !repoName.MatchString(s) {
		return ""
	}
	return s
}

// Branch checks the name of a branch as git takes it: no "..", "@{", spaces or control characters, no part that
// starts with a dot or ends with .lock, nothing at the end but a letter, a digit or one of _ + -.
func Branch(ctx context.Context, value any) (string, error) {
	s, ok := value.(string)
	s = jsonval.Strip(s)
	bad := !ok || !branchName.MatchString(s) || strings.Contains(s, "..") || strings.Contains(s, "//") ||
		strings.HasSuffix(s, "/") || strings.HasSuffix(s, ".") || strings.HasSuffix(s, ".lock")
	for _, part := range strings.Split(s, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			bad = true
		}
	}
	if bad {
		return "", invalid(ctx, "“{branch}” is not a branch name. Give the name of the git branch, e.g. "+
			"claude/logic-from-repo.", i18n.P{"branch": jsonval.Slice(jsonval.Str(value), 0, 120)})
	}
	return s, nil
}

// ProjectRepos are the repositories of a project as its settings list them (settings.Repos), each {repo, branch}
// with the branch the project works on ("" for the repository's default), in the owner's order.
func ProjectRepos(tx *Tx, projectID string) ([]jsonval.Dict, error) {
	table, err := Row(tx, "SELECT name FROM sqlite_master WHERE type='table' AND name='project_repos'")
	if err != nil || table == nil {
		return nil, err
	}
	return Rows(tx, "SELECT repo,branch FROM project_repos WHERE project_id=? ORDER BY position", projectID)
}

// oneRepo refuses a second repository on a task.
func oneRepo(ctx context.Context) error {
	return invalid(ctx, "A task's code is one repository and one branch. A change across several repositories is "+
		"a parent task without code, with one subtask for each repository.")
}

// TaskCodeRef checks a task's list of code references as given (each {repo, branch, commit?}), without asking
// which repositories the project has (checkCodeRepos does). A repository named twice keeps its last entry; a second
// repository is refused (oneRepo).
func TaskCodeRef(ctx context.Context, value any) ([]any, error) {
	list, ok := value.([]any)
	if !ok || len(list) > MaxCodeRefs {
		return nil, invalid(ctx, "code_ref is a list with one entry {repo, branch, commit}.")
	}
	var out []any
	at := map[string]int{}
	for _, raw := range list {
		d, ok := raw.(jsonval.Dict)
		if ok {
			for _, k := range d.Keys() {
				if k != "repo" && k != "branch" && k != "commit" {
					ok = false
				}
			}
		}
		if !ok {
			return nil, invalid(ctx, "code_ref is a list with one entry {repo, branch, commit}.")
		}
		repo := RepoOf(d.Value("repo"))
		if repo == "" {
			return nil, invalid(ctx, "“{repo}” is not a GitHub repository. Give owner/name or the address from the browser.",
				i18n.P{"repo": jsonval.Slice(jsonval.Str(d.Value("repo")), 0, 120)})
		}
		branch, err := Branch(ctx, d.Value("branch"))
		if err != nil {
			return nil, err
		}
		entry := jsonval.NewDict("repo", repo, "branch", branch)
		if c := d.Value("commit"); jsonval.Truthy(c) {
			s, _ := c.(string)
			if !commitSHA.MatchString(jsonval.Strip(s)) {
				return nil, invalid(ctx, "“{commit}” is not a commit: give its hash (7 to 40 characters 0-9 a-f).",
					i18n.P{"commit": jsonval.Slice(jsonval.Str(c), 0, 60)})
			}
			entry.Set("commit", jsonval.Strip(s))
		}
		key := jsonval.Casefold(repo)
		if i, seen := at[key]; seen {
			out[i] = entry
		} else {
			at[key] = len(out)
			out = append(out, entry)
		}
	}
	if len(out) > 1 {
		return nil, oneRepo(ctx)
	}
	return out, nil
}

// checkCodeRepos refuses a code reference to a repository the project does not list. A project without
// repositories takes none.
func checkCodeRepos(ctx context.Context, repos []jsonval.Dict, refs []any) error {
	known := map[string]bool{}
	var names []string
	for _, r := range repos {
		known[jsonval.Casefold(Str(r, "repo"))] = true
		names = append(names, Str(r, "repo"))
	}
	for _, ref := range Dicts(refs) {
		if !known[jsonval.Casefold(Str(ref, "repo"))] {
			if len(names) == 0 {
				return invalid(ctx, "The project lists no repositories. The owner adds them in the project's settings.")
			}
			return invalid(ctx, "{repo} is not a repository of this project. Its repositories: {repos}.",
				i18n.P{"repo": Str(ref, "repo"), "repos": strings.Join(names, ", ")})
		}
	}
	return nil
}

// CheckCodeRef is checkCodeRepos inside a transaction: every repository of the list must be one of the project's.
func CheckCodeRef(ctx context.Context, tx *Tx, projectID string, refs []any) error {
	repos, err := ProjectRepos(tx, projectID)
	if err != nil {
		return err
	}
	return checkCodeRepos(ctx, repos, refs)
}

// CodeGiven is a repository and branch given with a call (create_task, claim_task, update_task), and no_code for a
// task that changes nothing in a repository. All nil: nothing given.
type CodeGiven struct {
	Repo, Branch, NoCode any
}

func first(c []CodeGiven) CodeGiven {
	if len(c) == 0 {
		return CodeGiven{}
	}
	return c[0]
}

func (c CodeGiven) given() bool { return c.Repo != nil || c.Branch != nil || c.NoCode != nil }

// applyCode sets what a call gave on a task: a branch replaces the entry of its repository in code_ref (the
// repository may be left out when the project has exactly one; another repository is refused, oneRepo), and no_code
// true marks the task as one that changes nothing in a repository (it cannot have a branch at the same time).
func applyCode(ctx context.Context, tx *Tx, projectID string, task jsonval.Dict, c CodeGiven) error {
	if !c.given() {
		return nil
	}
	noCode := false
	if c.NoCode != nil {
		b, ok := c.NoCode.(bool)
		if !ok {
			return invalid(ctx, "no_code is true or false.")
		}
		noCode = b
	}
	if noCode && (jsonval.Truthy(c.Repo) || jsonval.Truthy(c.Branch)) {
		return invalid(ctx, "Give either a branch or no_code: a task that changes a repository has a branch.")
	}
	if noCode {
		if len(anyList(task.Value("code_ref"))) > 0 {
			return conflict(ctx, "The task already has a branch, so it changes code. Remove its branch first (the "+
				"owner edits code_ref in the task's panel).")
		}
		task.Set("no_code", true)
		return nil
	}
	if c.NoCode != nil && !jsonval.Truthy(c.Repo) && !jsonval.Truthy(c.Branch) {
		task.Delete("no_code")
		return nil
	}
	if !jsonval.Truthy(c.Branch) {
		return invalid(ctx, "Give the branch the task's change is made on (branch), with its repository (repo).")
	}
	branch, err := Branch(ctx, c.Branch)
	if err != nil {
		return err
	}
	repos, err := ProjectRepos(tx, projectID)
	if err != nil {
		return err
	}
	repo := ""
	if jsonval.Truthy(c.Repo) {
		if repo = RepoOf(c.Repo); repo == "" {
			return invalid(ctx, "“{repo}” is not a GitHub repository. Give owner/name or the address from the browser.",
				i18n.P{"repo": jsonval.Slice(jsonval.Str(c.Repo), 0, 120)})
		}
	} else if len(repos) == 1 {
		repo = Str(repos[0], "repo")
	} else if len(repos) == 0 {
		return invalid(ctx, "The project lists no repositories. The owner adds them in the project's settings.")
	} else {
		var names []string
		for _, r := range repos {
			names = append(names, Str(r, "repo"))
		}
		return invalid(ctx, "The project has several repositories; give repo too: {repos}.",
			i18n.P{"repos": strings.Join(names, ", ")})
	}
	entry := jsonval.NewDict("repo", repo, "branch", branch)
	refs := []any{}
	replaced := false
	for _, ref := range Dicts(anyList(task.Value("code_ref"))) {
		if jsonval.Casefold(Str(ref, "repo")) == jsonval.Casefold(repo) {
			if Str(ref, "branch") == branch && Str(ref, "commit") != "" {
				entry.Set("commit", Str(ref, "commit")) // the same branch keeps its newest commit
			}
			refs = append(refs, entry)
			replaced = true
		} else {
			return invalid(ctx, "The task names another repository: {repo}. A task's code is one repository and one "+
				"branch; the owner leaves one in the task's panel, and a change in another repository is a subtask.",
				i18n.P{"repo": Str(ref, "repo")})
		}
	}
	if !replaced {
		refs = append(refs, entry)
	}
	if err := checkCodeRepos(ctx, repos, refs); err != nil {
		return err
	}
	task.Set("code_ref", refs)
	task.Delete("no_code")
	return nil
}

// needsBranch refuses to start a task of a project with repositories when it has neither a branch nor no_code:
// a task that changes code is done on a branch, so that what it changes is easy to see.
func needsBranch(ctx context.Context, tx *Tx, projectID string, task jsonval.Dict) error {
	if len(anyList(task.Value("code_ref"))) > 0 || task.Value("no_code") == true {
		return nil
	}
	repos, err := ProjectRepos(tx, projectID)
	if err != nil || len(repos) == 0 {
		return err
	}
	return invalid(ctx, "Name the branch of this task first. A task that changes anything in a repository (code, "+
		"tests, documentation, comments) has a branch: give repo and branch (claim_task or update_task). A task "+
		"that changes nothing in a repository: give no_code: true.")
}

// commitsToCodeRef fills in the newest commit of each branch of a task from the commits of its result: a line
// "owner/name@sha Subject" for its repository, and with one repository the first line "sha Subject". In a project
// with repositories a result with commits needs a branch; a project that lists none has nothing to name.
func commitsToCodeRef(ctx context.Context, tx *Tx, projectID string, task jsonval.Dict, commits []any) error {
	if len(commits) == 0 {
		return nil
	}
	refs := Dicts(anyList(task.Value("code_ref")))
	if len(refs) == 0 {
		repos, err := ProjectRepos(tx, projectID)
		if err != nil || len(repos) == 0 {
			return err
		}
		return invalid(ctx, "The result has commits, but the task has no branch. Give it first with update_task "+
			"(repo, branch): a task that changes code has a branch.")
	}
	for _, ref := range refs {
		for _, line := range commits {
			s := jsonval.Strip(jsonval.Str(line))
			if m := repoCommit.FindStringSubmatch(s); m != nil {
				if jsonval.Casefold(m[1]) == jsonval.Casefold(Str(ref, "repo")) {
					ref.Set("commit", m[2])
					break
				}
				continue
			}
			if len(refs) == 1 {
				if word := strings.Fields(s); len(word) > 0 && commitSHA.MatchString(word[0]) {
					ref.Set("commit", word[0])
				}
				break
			}
		}
	}
	return nil
}
