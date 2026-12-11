// Package settings holds the settings of a project that are not part of the map: for now the GitHub repositories
// the project works in. It is the Go version of project_settings.py.
//
// A project can span several repositories (the service, its front end, the infrastructure). The list says which
// ones belong to the project and what each one is for, so the owner and agents find the code of the project.
package settings

import (
	"context"
	"regexp"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

var (
	repoRe   = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)
	refRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,99}$`)
	hostRe   = regexp.MustCompile(`^(https?://)?(www\.)?github\.com/`)
	suffixRe = regexp.MustCompile(`(\.git)?/*$`)
)

const (
	MaxRepos   = 20
	MaxPurpose = 200
	schema     = `CREATE TABLE IF NOT EXISTS project_repos(
    project_id TEXT NOT NULL, position INTEGER NOT NULL, repo TEXT NOT NULL,
    purpose TEXT NOT NULL DEFAULT '', branch TEXT NOT NULL DEFAULT '',
    PRIMARY KEY(project_id, repo))`
)

func invalid(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Invalidf(i18n.T(ctx, text, params...))
}

func or(v any) string {
	if !jsonval.Truthy(v) {
		return ""
	}
	return jsonval.Str(v)
}

// RepoName is owner/name from a name or from the address in the browser.
func RepoName(value any) string {
	text := jsonval.Strip(or(value))
	text = hostRe.ReplaceAllString(text, "")
	// re.sub replaces the match at the end and, as Python does, the empty match after it.
	if loc := suffixRe.FindStringIndex(text); loc != nil {
		text = text[:loc[0]]
	}
	return text
}

func clean(ctx context.Context, raw any) (jsonval.Dict, error) {
	entry, ok := raw.(jsonval.Dict)
	if !ok {
		return nil, invalid(ctx, "Each repository is an object with repo, purpose and branch.")
	}
	repo := RepoName(entry.Value("repo"))
	if !repoRe.MatchString(repo) {
		return nil, invalid(ctx, "“{repo}” is not a GitHub repository. Give owner/name or the address from the browser.",
			i18n.P{"repo": jsonval.Slice(or(entry.Value("repo")), 0, 120)})
	}
	purpose := strings.Join(jsonval.Split(or(entry.Value("purpose"))), " ")
	if jsonval.Len(purpose) > MaxPurpose {
		return nil, invalid(ctx, "The purpose of {repo} is longer than {limit} characters.",
			i18n.P{"repo": repo, "limit": MaxPurpose})
	}
	branch := jsonval.Strip(or(entry.Value("branch")))
	if branch != "" && (!refRe.MatchString(branch) || strings.Contains(branch, "..") || strings.HasSuffix(branch, "/") ||
		strings.HasSuffix(branch, ".")) {
		return nil, invalid(ctx, "“{branch}” is not a branch name.", i18n.P{"branch": jsonval.Slice(branch, 0, 120)})
	}
	return jsonval.NewDict("repo", repo, "purpose", purpose, "branch", branch), nil
}

func rows(tx *store.Tx, projectID string) ([]any, error) {
	if _, err := tx.Exec(schema); err != nil {
		return nil, err
	}
	list, err := store.Rows(tx, "SELECT repo,purpose,branch FROM project_repos WHERE project_id=? ORDER BY position", projectID)
	out := []any{}
	for _, r := range list {
		out = append(out, r)
	}
	return out, err
}

// View is the settings of a project as the settings page shows them.
func View(ctx context.Context, projectID any) (jsonval.Dict, error) {
	id, err := store.ID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if _, err := store.MapData(ctx, id); err != nil { // NotFound for a project that does not exist
		return nil, err
	}
	var result jsonval.Dict
	err = store.Transaction(ctx, false, func(tx *store.Tx) error {
		repos, err := rows(tx, id)
		result = jsonval.NewDict("project_id", id, "repos", repos)
		return err
	})
	return result, err
}

// Repos are the repositories of a project, in the owner's order; empty for an unknown project.
func Repos(ctx context.Context, projectID string) ([]any, error) {
	var out []any
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		out, err = rows(tx, projectID)
		return err
	})
	return out, err
}

// Save replaces the list of repositories of a project. The order of the list is the order on the page.
func Save(ctx context.Context, projectID any, data jsonval.Dict) (jsonval.Dict, error) {
	id, err := store.ID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if _, err := store.MapData(ctx, id); err != nil {
		return nil, err
	}
	entries, ok := store.Get(data, "repos").([]any)
	if !ok {
		return nil, invalid(ctx, "Expected a list of repositories.")
	}
	if len(entries) > MaxRepos {
		return nil, invalid(ctx, "A project can list at most {limit} repositories.", i18n.P{"limit": MaxRepos})
	}
	var cleaned []jsonval.Dict
	seen := map[string]bool{}
	for _, raw := range entries {
		entry, err := clean(ctx, raw)
		if err != nil {
			return nil, err
		}
		k := jsonval.Casefold(store.Str(entry, "repo"))
		if seen[k] {
			return nil, invalid(ctx, "{repo} is on the list twice.", i18n.P{"repo": entry.Value("repo")})
		}
		seen[k] = true
		cleaned = append(cleaned, entry)
	}
	var result jsonval.Dict
	err = store.Transaction(ctx, true, func(tx *store.Tx) error {
		if _, err := tx.Exec(schema); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM project_repos WHERE project_id=?", id); err != nil {
			return err
		}
		for i, e := range cleaned {
			if _, err := tx.Exec("INSERT INTO project_repos(project_id,position,repo,purpose,branch) VALUES(?,?,?,?,?)",
				id, int64(i), e.Value("repo"), e.Value("purpose"), e.Value("branch")); err != nil {
				return err
			}
		}
		repos, err := rows(tx, id)
		result = jsonval.NewDict("project_id", id, "repos", repos)
		return err
	})
	return result, err
}

// Forget removes the settings of a deleted project.
func Forget(ctx context.Context, projectID string) error {
	return store.Transaction(ctx, true, func(tx *store.Tx) error {
		if _, err := tx.Exec(schema); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM project_repos WHERE project_id=?", projectID)
		return err
	})
}
