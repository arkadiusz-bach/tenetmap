package pulls

import (
	"context"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// --- what the interface and agents see ---------------------------------------------------------------------------

var checkOrder = map[any]int{"failure": 0, "pending": 1, "success": 2, "skipped": 3}

func checksView(checks jsonval.Dict) jsonval.Dict {
	items := append(append([]any(nil), list(checks.Value("runs"))...), list(checks.Value("statuses"))...)
	count := func(state string) int64 {
		var n int64
		for _, item := range items {
			if get(dict(item), "state") == state {
				n++
			}
		}
		return n
	}
	failed, pending, passed := count("failure"), count("pending"), count("success")+count("skipped")
	state := "none"
	switch {
	case failed > 0:
		state = "failure"
	case pending > 0:
		state = "pending"
	case len(items) > 0:
		state = "success"
	}
	sorted := append([]any(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := dict(sorted[i]), dict(sorted[j])
		if checkOrder[a.Value("state")] != checkOrder[b.Value("state")] {
			return checkOrder[a.Value("state")] < checkOrder[b.Value("state")]
		}
		return jsonval.Casefold(jsonval.Str(a.Value("name"))) < jsonval.Casefold(jsonval.Str(b.Value("name")))
	})
	return jsonval.NewDict("state", state, "passed", passed, "failed", failed, "pending", pending,
		"items", firstN(sorted, ShownChecks))
}

// reviewView is the verdict of the review: each reviewer's last word counts, and one who was asked again is waited
// for.
func reviewView(pull jsonval.Dict, private any) jsonval.Dict {
	details := dict(pull.Value("details"))
	requested := append([]any{}, list(pull.Value("requested"))...)
	last := ojson.NewObject()
	shownReviews := []any{}
	for _, r := range list(details.Value("reviews")) {
		item := dict(r)
		name := item.Value("reviewer")
		state := item.Value("state")
		if !jsonval.Truthy(name) || !(state == "approved" || state == "changes_requested" || state == "commented" || state == "dismissed") {
			continue
		}
		counts := trusted(item, private) && !jsonval.Truthy(item.Value("bot"))
		stale := jsonval.Truthy(pull.Value("head")) && jsonval.Truthy(item.Value("commit")) && !jsonval.Equal(item.Value("commit"), pull.Value("head"))
		shownReviews = append(shownReviews, jsonval.NewDict("reviewer", name, "state", state, "at", item.Value("at"),
			"url", item.Value("url"), "stale", stale, "counts", counts))
		if counts && state != "commented" {
			last.Set(jsonval.Str(name), state)
		}
	}
	isRequested := func(name string) bool {
		for _, r := range requested {
			if r == name {
				return true
			}
		}
		return false
	}
	verdicts := map[any]bool{}
	for _, name := range last.Keys() {
		if s := last.Value(name); !isRequested(name) && s != "dismissed" {
			verdicts[s] = true
		}
	}
	teams := list(pull.Value("teams"))
	state := "none"
	switch {
	case verdicts["changes_requested"]:
		state = "changes_requested"
	case verdicts["approved"]:
		state = "approved"
	case len(requested) > 0 || len(teams) > 0:
		state = "review_requested"
	case len(shownReviews) > 0:
		state = "commented"
	}
	return jsonval.NewDict("state", state, "reviews", lastN(shownReviews, ShownReviews),
		"requested", append(requested, teams...))
}

func pullView(repo string, pull jsonval.Dict, reason any, private any) jsonval.Dict {
	details := dict(pull.Value("details"))
	commits := []any{}
	for _, c := range list(details.Value("commits")) {
		item := dict(c)
		commits = append(commits, jsonval.NewDict("sha", jsonval.Slice(jsonval.Str(item.Value("sha")), 0, 7), "subject",
			item.Value("subject"), "author", item.Value("author"), "at", item.Value("at")))
	}
	return jsonval.NewDict(
		"repo", repo, "number", pull.Value("number"), "url", pull.Value("url"), "title", pull.Value("title"),
		"state", pull.Value("state"), "author", pull.Value("author"), "branch", pull.Value("branch"),
		"base", pull.Value("base"), "head", pull.Value("head"), "created_at", pull.Value("created_at"),
		"updated_at", pull.Value("updated_at"), "merged_at", pull.Value("merged_at"),
		"closed_at", pull.Value("closed_at"), "link", reason, "checks", checksView(dict(details.Value("checks"))),
		"review", reviewView(pull, private), "commits", commits,
		"commit_count", orDefault(details, "commit_count", int64(0)))
}

// unknownView is a pull request a task names that the app cannot show: its repository is not on the project's
// list ("unlisted"), GitHub does not show it ("missing"), or it was not read yet ("waiting").
func unknownView(repo string, n int64, reason, why string) jsonval.Dict {
	return jsonval.NewDict("repo", repo, "number", n, "url", fmt.Sprintf("https://github.com/%s/pull/%d", repo, n),
		"state", "unknown", "unknown", why, "link", reason)
}

func problemText(ctx context.Context, problem jsonval.Dict, repo string, connected bool) string {
	detail := func(def string) any {
		if v := problem.Value("detail"); jsonval.Truthy(v) {
			return v
		}
		return def
	}
	switch problem.Value("code") {
	case "auth":
		return i18n.T(ctx, "GitHub rejected the token of this project. Create a new one and paste it in the project settings.")
	case "not_found":
		if connected {
			return i18n.T(ctx, "GitHub does not show the repository {repo} to this token. Check the name and that the token "+
				"may read it.", i18n.P{"repo": repo})
		}
		return i18n.T(ctx, "GitHub does not show the repository {repo}. Check the name; a private repository needs a "+
			"read-only token in the project settings.", i18n.P{"repo": repo})
	case "forbidden":
		return i18n.T(ctx, "The token may not read the pull requests of {repo}. Give it the permission “Pull requests: "+
			"Read-only”. GitHub's answer: {detail}", i18n.P{"repo": repo, "detail": detail("403")})
	case "moved":
		return i18n.T(ctx, "The repository {repo} has moved. Put its current name in the project settings.", i18n.P{"repo": repo})
	case "network":
		return i18n.T(ctx, "No connection to GitHub ({detail}). The next try comes by itself.", i18n.P{"detail": detail("")})
	case "internal":
		return i18n.T(ctx, "Tenetmap could not read the answer of GitHub for {repo}. The details are in the server log.",
			i18n.P{"repo": repo})
	}
	statusValue := problem.Value("status")
	if !jsonval.Truthy(statusValue) {
		statusValue = ""
	}
	return i18n.T(ctx, "GitHub answered with error {status}: {detail}", i18n.P{"status": statusValue, "detail": detail("")})
}

func repoView(ctx context.Context, repo string, state jsonval.Dict, connected bool) jsonval.Dict {
	view := jsonval.NewDict("repo", repo, "waiting", !jsonval.Truthy(state.Value("synced_at")) && !jsonval.Truthy(state.Value("error")))
	if jsonval.Truthy(state.Value("error")) {
		view.Set("error", problemText(ctx, dict(state.Value("error")), repo, connected))
	}
	if until := state.Value("paused_until"); jsonval.Truthy(until) && jsonval.Str(until) > iso(time.Now()) {
		reason := state.Value("paused_reason")
		if !jsonval.Truthy(reason) {
			reason = "limit"
		}
		update(view, "paused_until", until, "paused_reason", reason)
	}
	return view
}

type loaded struct {
	repos  []string
	access jsonval.Dict
	states *ojson.Object
	cached *cache
}

func load(ctx context.Context, projectID string) (*loaded, error) {
	repos, err := repoNames(ctx, projectID)
	if err != nil {
		return nil, err
	}
	l := &loaded{repos: repos}
	err = store.Quiet(ctx, false, func(tx *store.Tx) error {
		var err error
		if l.access, err = accessRow(tx, projectID); err != nil {
			return err
		}
		if l.states, err = readStates(tx, projectID); err != nil {
			return err
		}
		l.cached, err = readCache(tx, projectID, "")
		return err
	})
	return l, err
}

func taskViews(tasks []jsonval.Dict, l *loaded) *ojson.Object {
	names := map[string]string{}
	for _, repo := range l.repos {
		names[jsonval.Casefold(repo)] = repo
	}
	type typedKey struct {
		task, key string
		number    int64
	}
	typed := map[typedKey]string{}
	for _, task := range tasks {
		for _, n := range namedPulls(task) {
			typed[typedKey{taskID(task), jsonval.Casefold(n.repo), n.number}] = n.repo
		}
	}
	views := ojson.NewObject()
	found := findLinks(tasks, l.cached, l.states)
	for _, id := range found.order {
		for _, item := range found.m[id] {
			pull := l.cached.m[pullKey{item.key, item.number}]
			var view jsonval.Dict
			name, listed := names[item.key]
			switch {
			case !listed:
				repo, ok := typed[typedKey{id, item.key, item.number}]
				if !ok {
					continue // read before its repository left the list
				}
				view = unknownView(repo, item.number, item.reason, "unlisted")
			case pull == nil || jsonval.Truthy(pull.Value("missing")):
				why := "waiting"
				if pull != nil {
					why = "missing"
				}
				view = unknownView(name, item.number, item.reason, why)
			default:
				view = pullView(name, pull, item.reason, get(stateOf(l.states, item.key), "private"))
			}
			existing, _ := views.Value(id).([]any)
			views.Set(id, append(existing, view))
		}
	}
	return views
}

// Summary is the pull requests of every task and the state of each repository, for the interface; nil for a
// project without repositories whose tasks name no pull request.
func Summary(ctx context.Context, projectID string, tasks []any) (jsonval.Dict, error) {
	l, err := load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	views := taskViews(store.Dicts(tasks), l)
	if len(l.repos) == 0 && views.Len() == 0 {
		return nil, nil
	}
	connected := l.access != nil
	repos := []any{}
	for _, repo := range l.repos {
		repos = append(repos, repoView(ctx, repo, stateOf(l.states, jsonval.Casefold(repo)), connected))
	}
	return jsonval.NewDict("tasks", views, "connected", connected, "repos", repos), nil
}

// TaskPulls are the pull requests of one task, for agents: the state without the lists that only people read.
func TaskPulls(ctx context.Context, projectID string, task jsonval.Dict) ([]any, error) {
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	l, err := load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	result := []any{}
	views, _ := taskViews(taskDicts(data.Value("tasks")), l).Value(taskID(task)).([]any)
	for _, v := range views {
		view := v.(jsonval.Dict)
		if view.Value("state") != "unknown" {
			short := ojson.NewObject()
			for _, k := range view.Keys() {
				if k != "commits" {
					short.Set(k, view.Value(k))
				}
			}
			checks := copyDict(dict(view.Value("checks")))
			items := []any{}
			for _, item := range list(checks.Value("items")) {
				if s := get(dict(item), "state"); s == "failure" || s == "pending" {
					items = append(items, item)
				}
			}
			checks.Set("items", items)
			short.Set("checks", checks)
			view = short
		}
		result = append(result, view)
	}
	return result, nil
}

// View is the connection of a project to GitHub as its settings page shows it. Never the token.
func View(ctx context.Context, projectID string) (jsonval.Dict, error) {
	if _, err := store.MapData(ctx, projectID); err != nil { // not found for a project that does not exist
		return nil, err
	}
	l, err := load(ctx, projectID)
	if err != nil {
		return nil, err
	}
	connected := l.access != nil
	var scopes []any
	if connected && jsonval.Truthy(l.access.Value("scopes")) {
		v, err := store.Load(jsonval.Str(l.access.Value("scopes")))
		if err != nil {
			return nil, err
		}
		scopes = list(v)
	}
	canWrite := false
	for _, s := range scopes {
		if writeScopes.MatchString(jsonval.Str(s)) {
			canWrite = true
		}
	}
	listed := []any{}
	for _, repo := range l.repos {
		key := jsonval.Casefold(repo)
		state := stateOf(l.states, key)
		var count int64
		for _, k := range l.cached.keys {
			if k.repo == key && !jsonval.Truthy(l.cached.m[k].Value("missing")) {
				count++
			}
		}
		view := repoView(ctx, repo, state, connected)
		update(view, "synced_at", state.Value("synced_at"), "private", state.Value("private"),
			"checks", orDefault(state, "checks", "runs"), "statuses", orDefault(state, "statuses", "read"), "pulls", count)
		listed = append(listed, view)
	}
	var loginValue, savedAt any
	interval := int64(PollAnonymous)
	if connected {
		loginValue, savedAt, interval = l.access.Value("login"), l.access.Value("saved_at"), int64(Poll)
	}
	// A classic token cannot be limited to reading: say so, the owner may prefer a fine-grained one.
	return jsonval.NewDict("project_id", projectID, "connected", connected, "login", loginValue, "saved_at", savedAt,
		"can_write", canWrite, "interval", interval, "repos", listed), nil
}

// --- the owner's settings ----------------------------------------------------------------------------------------

// restart forgets what depends on the token, so the next look reads everything with the new one.
func restart(tx *store.Tx, projectID string, keys []string) error {
	return ask(tx, projectID, keys, func(state jsonval.Dict) jsonval.Dict {
		kept := ojson.NewObject()
		for _, k := range state.Keys() {
			if k == "watermark" || k == "private" || k == "synced_at" {
				kept.Set(k, state.Value(k))
			}
		}
		return kept
	})
}

func invalid(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Invalidf(i18n.T(ctx, text, params...))
}

// SetToken keeps the read-only token of a project, after GitHub confirmed it. An empty token disconnects.
func SetToken(ctx context.Context, projectID string, token any) (jsonval.Dict, error) {
	if _, err := store.ID(ctx, projectID); err != nil {
		return nil, err
	}
	if _, err := store.MapData(ctx, projectID); err != nil {
		return nil, err
	}
	text := ""
	if s, ok := token.(string); ok {
		text = jsonval.Strip(s)
	}
	repos, err := repoNames(ctx, projectID)
	if err != nil {
		return nil, err
	}
	keys := keysOf(repos)
	if text == "" {
		if err := store.Quiet(ctx, true, func(tx *store.Tx) error {
			if _, err := tx.Exec("PRAGMA secure_delete=ON"); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM github_access WHERE project_id=?", projectID); err != nil {
				return err
			}
			return restart(tx, projectID, keys)
		}); err != nil {
			return nil, err
		}
		store.Checkpoint()
		if err := store.Notify(ctx); err != nil {
			return nil, err
		}
		Wake()
		return View(ctx, projectID)
	}
	if !tokenRe.MatchString(text) {
		return nil, invalid(ctx, "This does not look like a GitHub token. Paste the whole token, without spaces.")
	}
	client := NewClient(apiURL(), text)
	ans, err := client.get("/user", nil, "")
	if err != nil {
		if asPaused(err) != nil {
			return nil, invalid(ctx, "GitHub asks for a break (request limit). Try again in a few minutes.")
		}
		g := asGitHub(err)
		switch {
		case g == nil:
			return nil, err
		case g.Unreachable:
			return nil, invalid(ctx, "No connection to GitHub ({detail}). The token was not saved.", i18n.P{"detail": g.Detail})
		case g.Status == 401:
			return nil, invalid(ctx, "GitHub rejected the token. Create a new one and paste it here.")
		}
		return nil, invalid(ctx, "GitHub answered with error {status}: {detail}", i18n.P{"status": g.Status, "detail": g.Detail})
	}
	var user any
	if !ans.notModified {
		user = ans.data
	}
	name := login(user)
	if name == nil {
		name = ""
	}
	var scopes any
	if client.scopes != nil {
		scopes = store.JSON(client.scopes)
	}
	if err := store.Quiet(ctx, true, func(tx *store.Tx) error {
		if _, err := tx.Exec("PRAGMA secure_delete=ON"); err != nil { // a token this one replaces is overwritten
			return err
		}
		if _, err := tx.Exec(`INSERT INTO github_access(project_id,token,login,scopes,saved_at) VALUES(?,?,?,?,?)
                   ON CONFLICT(project_id) DO UPDATE SET token=excluded.token,login=excluded.login,
                   scopes=excluded.scopes,saved_at=excluded.saved_at`,
			projectID, text, name, scopes, iso(time.Now())); err != nil {
			return err
		}
		return restart(tx, projectID, keys)
	}); err != nil {
		return nil, err
	}
	store.Checkpoint()
	if err := store.Notify(ctx); err != nil {
		return nil, err
	}
	Wake()
	return View(ctx, projectID)
}

// Look makes the worker look at the repositories of a project now, e.g. after a pull request was pinned to a task.
// A pause that GitHub asked for still holds.
func Look(ctx context.Context, projectID string, retryDenied bool) error {
	repos, err := repoNames(ctx, projectID)
	if err != nil {
		return err
	}
	due := func(state jsonval.Dict) jsonval.Dict {
		state = copyDict(state)
		if until := state.Value("paused_until"); !(jsonval.Truthy(until) && jsonval.Str(until) > iso(time.Now())) {
			state.Set("next_at", int64(0))
		}
		for _, name := range []string{"checks", "statuses"} {
			if retryDenied && state.Value(name) == "denied" {
				state.Delete(name)
			}
		}
		return state
	}
	if err := store.Quiet(ctx, true, func(tx *store.Tx) error { return ask(tx, projectID, keysOf(repos), due) }); err != nil {
		return err
	}
	Wake()
	return nil
}

// Refresh is the owner asking for a look at GitHub now. What the token was refused before is tried again: the owner
// may have given it more permissions.
func Refresh(ctx context.Context, projectID string) (jsonval.Dict, error) {
	if _, err := store.MapData(ctx, projectID); err != nil {
		return nil, err
	}
	if err := Look(ctx, projectID, true); err != nil {
		return nil, err
	}
	return View(ctx, projectID)
}

// Configure runs the owner's actions on the settings page: token (set or remove) and refresh.
func Configure(ctx context.Context, projectID string, data jsonval.Dict) (jsonval.Dict, error) {
	switch get(data, "action") {
	case "token":
		return SetToken(ctx, projectID, get(data, "token"))
	case "refresh":
		return Refresh(ctx, projectID)
	}
	return nil, invalid(ctx, "Unknown operation on the GitHub connection.")
}

// --- background worker -------------------------------------------------------------------------------------------

var (
	wake      = make(chan struct{}, 1)
	startOnce sync.Once
)

// Wake tells the worker about something it should not wait for: a token, the list of repositories, a pinned pull
// request.
func Wake() {
	select {
	case wake <- struct{}{}:
	default:
	}
}

// RunOnce looks at GitHub for every project and returns the seconds until the next look is due.
func RunOnce(ctx context.Context) (float64, error) {
	soonest := now() + Poll
	projects, err := store.Projects(ctx)
	if err != nil {
		return Poll, err
	}
	for _, project := range projects {
		id := store.Str(project, "id")
		// Without repositories it only drops the copy of those that left the list.
		if _, err := SyncProject(ctx, id, false); err != nil {
			return Poll, err
		}
		var states *ojson.Object
		if err := store.Quiet(ctx, false, func(tx *store.Tx) error {
			var err error
			states, err = readStates(tx, id)
			return err
		}); err != nil {
			return Poll, err
		}
		for _, key := range states.Keys() {
			soonest = min(soonest, number(orDefault(stateOf(states, key), "next_at", 0)))
		}
	}
	return max(5.0, min(Poll, soonest-now())), nil
}

// Start starts the worker of this process, once, unless TENETMAP_GITHUB is "off".
func Start() {
	if os.Getenv("TENETMAP_GITHUB") == "off" {
		return
	}
	startOnce.Do(func() {
		go func() {
			ctx := context.Background()
			for {
				delay, err := RunOnce(ctx)
				if err != nil {
					fmt.Fprintf(os.Stderr, "github: %v\n", err)
					delay = Poll
				}
				select {
				case <-wake:
				case <-time.After(time.Duration(delay * float64(time.Second))):
				}
			}
		}()
	})
}
