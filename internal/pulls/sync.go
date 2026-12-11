package pulls

import (
	"context"
	"fmt"
	"os"
	"runtime/debug"
	"sort"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

var settingsRepos = settings.Repos

// known are the pull requests of one repository by number, in the order they were read.
type known struct {
	keys []int64
	m    map[int64]jsonval.Dict
}

func (k *known) set(n int64, pull jsonval.Dict) {
	if _, ok := k.m[n]; !ok {
		k.keys = append(k.keys, n)
	}
	k.m[n] = pull
}

// list reads the pull requests that changed since the last look into known.
func listPulls(client *Client, repo string, state jsonval.Dict, pulls *known) error {
	watermark := ""
	if jsonval.Truthy(state.Value("watermark")) {
		watermark = jsonval.Str(state.Value("watermark"))
	}
	etag, newest := state.Value("etag"), watermark
	pages := FirstPages
	if watermark != "" {
		pages = MaxPages
	}
	for page := 1; page <= pages; page++ {
		ask := ""
		if page == 1 && jsonval.Truthy(state.Value("etag")) {
			ask = jsonval.Str(state.Value("etag"))
		}
		ans, err := client.get("/repos/"+repo+"/pulls", []param{{"state", "all"}, {"sort", "updated"},
			{"direction", "desc"}, {"per_page", 100}, {"page", page}}, ask)
		if err != nil {
			return err
		}
		if ans.notModified {
			break
		}
		if page == 1 {
			etag = ans.etag
		}
		items := list(ans.data)
		caughtUp := false
		for _, item := range items {
			pull, err := compact(item)
			if err != nil {
				return err
			}
			updated := jsonval.Str(pull.Value("updated_at"))
			if watermark != "" && updated < watermark {
				caughtUp = true // the list is sorted by the time of the last change: the rest is known
				break
			}
			newest = max(newest, updated)
			if private, ok := get(dict(get(dict(get(dict(item), "base")), "repo")), "private").(bool); ok {
				state.Set("private", private)
			}
			n := jsonval.IntOr(pull.Value("number"), 0)
			merged := ojson.NewObject()
			if old := pulls.m[n]; old != nil {
				for _, k := range old.Keys() {
					if k != "missing" && k != "checked_at" {
						merged.Set(k, old.Value(k))
					}
				}
			}
			for _, k := range pull.Keys() {
				merged.Set(k, pull.Value(k))
			}
			pulls.set(n, merged)
		}
		if caughtUp || len(items) < 100 {
			break
		}
	}
	var mark any
	if newest != "" {
		mark = newest
	}
	update(state, "etag", etag, "watermark", mark)
	return nil
}

// fetchNamed reads the pull requests that tasks name but the list did not bring, e.g. old ones.
func fetchNamed(client *Client, repo string, numbers []int64, pulls *known) error {
	for _, n := range numbers {
		old := pulls.m[n]
		if old != nil && !(jsonval.Truthy(old.Value("missing")) && now()-number(orDefault(old, "checked_at", 0)) >= RetryMissing) {
			continue // known, or GitHub said a while ago that there is no such pull request
		}
		ans, err := client.get(fmt.Sprintf("/repos/%s/pulls/%d", repo, n), nil, "")
		if err != nil {
			if g := asGitHub(err); g != nil && (g.Status == 404 || g.Status == 410) {
				pulls.set(n, jsonval.NewDict("number", n, "missing", true, "checked_at", now()))
				continue
			}
			return err
		}
		pull, err := compact(ans.data)
		if err != nil {
			return err
		}
		pulls.set(n, pull)
	}
	return nil
}

// fatal tells whether an error stops the look: a pause, no answer, a server error or one this code made.
func fatal(err error) bool {
	if asPaused(err) != nil {
		return true
	}
	g := asGitHub(err)
	return g == nil || g.Unreachable || g.Status >= 500
}

// readChecks reads the results of CI for the newest commit of a pull request: check runs and commit statuses.
func readChecks(client *Client, repo string, pull, state jsonval.Dict) error {
	head := jsonval.Str(pull.Value("head"))
	details := setdefaultDict(pull, "details")
	old := dict(details.Value("checks"))
	var checks jsonval.Dict
	if old.Value("for") == head {
		checks = copyDict(old)
	} else {
		checks = jsonval.NewDict("for", head, "since", now())
	}
	if orDefault(state, "checks", "runs") == "runs" {
		path := "/repos/" + repo + "/commits/" + head + "/check-runs"
		// The ETag of the first page says nothing about the pages after it, so a commit with more than a hundred
		// check runs is read whole every time (and less often once they finished: checksDue).
		whole := number(orDefault(checks, "runs_pages", int64(1))) > 1
		etag := ""
		if !whole && jsonval.Truthy(checks.Value("runs_etag")) {
			etag = jsonval.Str(checks.Value("runs_etag"))
		}
		err := func() error {
			ans, err := client.get(path, []param{{"per_page", 100}}, etag)
			if err != nil || ans.notModified {
				return err
			}
			data, page := dict(ans.data), 1
			runs := append([]any(nil), list(data.Value("check_runs"))...)
			for float64(len(runs)) < number(data.Value("total_count")) && page < CheckPages {
				page++
				more, err := client.get(path, []param{{"per_page", 100}, {"page", page}}, "")
				if err != nil {
					return err
				}
				items := list(dict(more.data).Value("check_runs"))
				if len(items) == 0 {
					break
				}
				runs = append(runs, items...)
			}
			shown := make([]any, len(runs))
			for i, r := range runs {
				shown[i] = run(r)
			}
			update(checks, "runs", shown, "runs_etag", ans.etag, "runs_pages", int64(page))
			return nil
		}()
		if err != nil {
			if fatal(err) {
				return err
			}
			if asGitHub(err).Status == 403 && client.token != "" {
				// A fine-grained token cannot read check runs of a private repository. Workflow runs of GitHub
				// Actions say the same about the CI most repositories use.
				state.Set("checks", "actions")
			} else {
				update(checks, "runs", []any{}, "runs_etag", nil) // e.g. a commit that is gone after a forced push
			}
		}
	}
	if state.Value("checks") == "actions" {
		etag := ""
		if jsonval.Truthy(checks.Value("runs_etag")) {
			etag = jsonval.Str(checks.Value("runs_etag"))
		}
		ans, err := client.get("/repos/"+repo+"/actions/runs", []param{{"head_sha", head}, {"per_page", 100}}, etag)
		if err != nil {
			if fatal(err) {
				return err
			}
			if asGitHub(err).Status == 403 {
				state.Set("checks", "denied")
			}
			update(checks, "runs", []any{}, "runs_etag", nil)
		} else if !ans.notModified {
			latest := ojson.NewObject()
			for _, item := range list(dict(ans.data).Value("workflow_runs")) { // newest first
				k := ojson.DumpsCompact(get(dict(item), "workflow_id"))
				if _, ok := latest.Get(k); !ok {
					latest.Set(k, item)
				}
			}
			shown := []any{}
			for _, k := range latest.Keys() {
				shown = append(shown, run(latest.Value(k)))
			}
			update(checks, "runs", shown, "runs_etag", ans.etag)
		}
	}
	if orDefault(state, "statuses", "read") == "read" {
		etag := ""
		if jsonval.Truthy(checks.Value("status_etag")) {
			etag = jsonval.Str(checks.Value("status_etag"))
		}
		ans, err := client.get("/repos/"+repo+"/commits/"+head+"/status", []param{{"per_page", 100}}, etag)
		if err != nil {
			if fatal(err) {
				return err
			}
			if asGitHub(err).Status == 403 && client.token != "" {
				state.Set("statuses", "denied")
			}
			update(checks, "statuses", []any{}, "status_etag", nil)
		} else if !ans.notModified {
			shown := []any{}
			for _, item := range list(dict(ans.data).Value("statuses")) {
				shown = append(shown, status(item))
			}
			update(checks, "statuses", shown, "status_etag", ans.etag)
		}
	}
	s := pull.Value("state")
	update(checks, "at", now(), "closed", s == "merged" || s == "closed")
	details.Set("checks", checks)
	return nil
}

// checksDue tells whether the CI results of a linked pull request should be read in this look.
func checksDue(pull jsonval.Dict, anonymous bool) bool {
	checks := dict(get(dict(pull.Value("details")), "checks"))
	if !jsonval.Truthy(pull.Value("head")) {
		return false
	}
	if !jsonval.Equal(checks.Value("for"), pull.Value("head")) {
		return true
	}
	if s := pull.Value("state"); s == "merged" || s == "closed" {
		return !jsonval.Truthy(checks.Value("closed")) // once more after it closed, then it stays
	}
	if !anonymous && number(orDefault(checks, "runs_pages", int64(1))) == 1 {
		return true // an unchanged answer is free
	}
	state, t := checksView(checks).Value("state"), now()
	running := state == "pending" || (state == "none" && t-number(orDefault(checks, "since", 0)) < ChecksStart)
	return running || t-number(orDefault(checks, "at", 0)) >= SettledChecks
}

// readDetails reads the reviews, commits and CI of a pull request that belongs to a task.
func readDetails(client *Client, repo string, pull, state jsonval.Dict) error {
	details := setdefaultDict(pull, "details")
	n := jsonval.IntOr(pull.Value("number"), 0)
	if !jsonval.Equal(details.Value("reviews_for"), pull.Value("updated_at")) {
		// Any change of a pull request moves its updated_at, most of them leave the reviews as they were.
		path := fmt.Sprintf("/repos/%s/pulls/%d/reviews", repo, n)
		etag := ""
		if jsonval.Truthy(details.Value("reviews_etag")) {
			etag = jsonval.Str(details.Value("reviews_etag"))
		}
		ans, err := client.get(path, []param{{"per_page", 100}, {"page", 1}}, etag)
		if err != nil {
			return err
		}
		if !ans.notModified {
			items, page := append([]any(nil), list(ans.data)...), 1
			for len(items) == 100*page && page < 3 {
				page++
				more, err := client.get(path, []param{{"per_page", 100}, {"page", page}}, "")
				if err != nil {
					return err
				}
				items = append(items, list(more.data)...)
			}
			reviews := []any{}
			for _, item := range items {
				if r := review(item); r.Value("state") != "pending" {
					reviews = append(reviews, r)
				}
			}
			update(details, "reviews", lastN(reviews, ShownReviews), "reviews_etag", ans.etag)
		}
		details.Set("reviews_for", pull.Value("updated_at"))
	}
	if jsonval.Truthy(pull.Value("head")) && !jsonval.Equal(details.Value("commits_for"), pull.Value("head")) {
		items, err := client.pages(fmt.Sprintf("/repos/%s/pulls/%d/commits", repo, n), 3)
		if err != nil {
			return err
		}
		commits := make([]any, len(items))
		for i, item := range items {
			commits[i] = commit(item)
		}
		update(details, "commits", lastN(commits, ShownCommits), "commit_count", int64(len(commits)),
			"commits_for", pull.Value("head"))
	}
	if checksDue(pull, client.token == "") {
		return readChecks(client, repo, pull, state)
	}
	return nil
}

// problem is a refusal as the repository's state keeps it; the text is written when someone looks (problemText).
func problem(err error) jsonval.Dict {
	g := asGitHub(err)
	switch {
	case g.Unreachable:
		return jsonval.NewDict("code", "network", "detail", jsonval.Slice(g.Detail, 0, 200))
	case g.Status == -1:
		return jsonval.NewDict("code", "internal")
	case g.Status == 401:
		return jsonval.NewDict("code", "auth")
	case g.Status == 403 || g.Status == 404 || g.Status == 410 || g.Status == 451:
		c := "not_found"
		if g.Status == 403 {
			c = "forbidden"
		}
		return jsonval.NewDict("code", c, "detail", jsonval.Slice(g.Detail, 0, 200))
	case g.Status == 301 || g.Status == 302 || g.Status == 307 || g.Status == 308:
		return jsonval.NewDict("code", "moved")
	}
	return jsonval.NewDict("code", "github", "status", int64(g.Status), "detail", jsonval.Slice(g.Detail, 0, 200))
}

// shown is what people see of a pull request, as one text: a look that leaves it alone does not reload the
// interface.
func shown(pull jsonval.Dict, private any) string {
	if jsonval.Truthy(pull.Value("missing")) {
		return "missing"
	}
	return store.JSON(pullView("", pull, "", private))
}

// syncRepo is one look at a repository; the state is updated in place. It returns whether what people see
// changed, also when GitHub refused a later request, and the refusal or nil.
func syncRepo(ctx context.Context, projectID, repo string, state jsonval.Dict, client *Client, tasks []jsonval.Dict) (bool, error, error) {
	key := jsonval.Casefold(repo)
	var c *cache
	if err := store.Quiet(ctx, false, func(tx *store.Tx) error {
		var err error
		c, err = readCache(tx, projectID, key)
		return err
	}); err != nil {
		return false, nil, err
	}
	pulls := &known{m: map[int64]jsonval.Dict{}}
	for _, k := range c.keys {
		pulls.set(k.number, c.m[k])
	}
	stored, before := map[int64]string{}, map[int64]string{}
	for _, n := range pulls.keys {
		stored[n] = store.JSON(pulls.m[n])
		before[n] = shown(pulls.m[n], state.Value("private"))
	}
	refusal := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "github: %v\n%s", r, debug.Stack())
				err = &GitHubError{Status: -1, Detail: "internal"}
			}
		}()
		if err := listPulls(client, repo, state, pulls); err != nil {
			return err
		}
		var names []int64
		for _, task := range tasks {
			for _, n := range namedPulls(task) {
				if jsonval.Casefold(n.repo) == key && !containsInt(names, n.number) {
					names = append(names, n.number)
				}
			}
		}
		sort.Slice(names, func(i, j int) bool { return names[i] < names[j] })
		if err := fetchNamed(client, repo, names, pulls); err != nil {
			return err
		}
		cached := newCache()
		for _, n := range pulls.keys {
			cached.set(pullKey{key, n}, pulls.m[n])
		}
		states := ojson.NewObject().Set(key, state)
		found := findLinks(tasks, cached, states)
		var linked []int64
		for _, id := range found.order {
			for _, l := range found.m[id] {
				if l.key == key && !containsInt(linked, l.number) {
					linked = append(linked, l.number)
				}
			}
		}
		sort.Slice(linked, func(i, j int) bool { return linked[i] < linked[j] })
		for _, n := range linked {
			if pull := pulls.m[n]; pull != nil && !jsonval.Truthy(pull.Value("missing")) {
				if err := readDetails(client, repo, pull, state); err != nil {
					return err
				}
			}
		}
		return nil
	}()
	if refusal != nil && asPaused(refusal) == nil && asGitHub(refusal) == nil {
		// An answer this code does not understand must not stop the other repositories.
		fmt.Fprintf(os.Stderr, "github: %v\n", refusal)
		refusal = &GitHubError{Status: -1, Detail: "internal"}
	}
	// What was read before a refusal is kept: the next look continues from it.
	if err := store.Quiet(ctx, true, func(tx *store.Tx) error {
		for _, n := range pulls.keys {
			if store.JSON(pulls.m[n]) != stored[n] || !hasKey(stored, n) {
				if err := savePull(tx, projectID, key, pulls.m[n]); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return false, refusal, err
	}
	changed := len(pulls.keys) != len(before)
	for _, n := range pulls.keys {
		if b, ok := before[n]; !ok || b != shown(pulls.m[n], state.Value("private")) {
			changed = true
		}
	}
	return changed, refusal, nil
}

func hasKey(m map[int64]string, k int64) bool {
	_, ok := m[k]
	return ok
}

func containsInt(list []int64, n int64) bool {
	for _, x := range list {
		if x == n {
			return true
		}
	}
	return false
}

// prune drops the copy of repositories that left the project, and of old closed pull requests of no task.
func prune(ctx context.Context, projectID string, repos []string, tasks []jsonval.Dict) error {
	keys := map[string]bool{}
	for _, r := range repos {
		keys[jsonval.Casefold(r)] = true
	}
	cutoff := iso(time.Now().Add(-KeepDays * 24 * time.Hour))
	return store.Quiet(ctx, true, func(tx *store.Tx) error {
		states, err := readStates(tx, projectID)
		if err != nil {
			return err
		}
		cached, err := readCache(tx, projectID, "")
		if err != nil {
			return err
		}
		found := findLinks(tasks, cached, states)
		linked := map[pullKey]bool{}
		for _, id := range found.order {
			for _, l := range found.m[id] {
				linked[pullKey{l.key, l.number}] = true
			}
		}
		for _, key := range states.Keys() {
			if !keys[key] {
				if _, err := tx.Exec("DELETE FROM github_repos WHERE project_id=? AND repo=?", projectID, key); err != nil {
					return err
				}
			}
		}
		for _, k := range cached.keys {
			pull := cached.m[k]
			s := pull.Value("state")
			updated := ""
			if jsonval.Truthy(pull.Value("updated_at")) {
				updated = jsonval.Str(pull.Value("updated_at"))
			}
			old := (s == "merged" || s == "closed") && updated < cutoff
			if !keys[k.repo] || ((old || jsonval.Truthy(pull.Value("missing"))) && !linked[k]) {
				if _, err := tx.Exec("DELETE FROM github_pulls WHERE project_id=? AND repo=? AND number=?",
					projectID, k.repo, k.number); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

var syncLock sync.Mutex

func stateShown(state jsonval.Dict) string {
	return store.JSON([]any{state.Value("error"), state.Value("paused_until"), state.Value("paused_reason"),
		state.Value("checks"), state.Value("statuses"), jsonval.Truthy(state.Value("synced_at"))})
}

// pause makes every repository of the project wait for a limit, which belongs to the token or to the address: the
// newest refusal says how long. It returns whether that changed what people see.
func pause(tx *store.Tx, projectID string, repos []string, states *ojson.Object, refusal *Paused) (bool, error) {
	until := iso(time.Unix(0, int64(refusal.Until*1e9)))
	changed := false
	for _, repo := range repos {
		key := jsonval.Casefold(repo)
		state := stateOf(states, key)
		changed = changed || !(jsonval.Equal(state.Value("paused_until"), until) && jsonval.Equal(state.Value("paused_reason"), refusal.Reason))
		// A repository that GitHub refuses keeps its own, longer wait.
		longer := 0.0
		if jsonval.Truthy(state.Value("error")) {
			longer = number(orDefault(state, "next_at", 0))
		}
		update(state, "paused_until", until, "paused_reason", refusal.Reason, "next_at", max(longer, refusal.Until))
		if err := saveState(tx, projectID, key, state); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// SyncProject looks at GitHub for a project: every repository whose time has come, or all of them with force. It
// returns the number of requests made.
func SyncProject(ctx context.Context, projectID string, force bool) (int, error) {
	syncLock.Lock()
	defer syncLock.Unlock()
	repos, err := repoNames(ctx, projectID)
	if err != nil {
		return 0, err
	}
	var access jsonval.Dict
	var states *ojson.Object
	if err := store.Quiet(ctx, false, func(tx *store.Tx) error {
		var err error
		if access, err = accessRow(tx, projectID); err != nil {
			return err
		}
		states, err = readStates(tx, projectID)
		return err
	}); err != nil {
		return 0, err
	}
	t := now()
	var due []string
	for _, repo := range repos {
		if force || number(orDefault(stateOf(states, jsonval.Casefold(repo)), "next_at", 0)) <= t {
			due = append(due, repo)
		}
	}
	keys := map[string]bool{}
	for _, k := range keysOf(repos) {
		keys[k] = true
	}
	extra := false
	for _, k := range states.Keys() {
		if !keys[k] {
			extra = true
		}
	}
	if len(due) == 0 && !extra {
		return 0, nil
	}
	data, err := store.MapData(ctx, projectID)
	if apperr.Is(err, apperr.NotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	tasks := taskDicts(data.Value("tasks"))
	client := NewClient(apiURL(), store.Str(access, "token"))
	interval := Poll
	if client.token == "" {
		interval = PollAnonymous
	}
	visible := false
	for _, repo := range due {
		key := jsonval.Casefold(repo)
		state, ok := states.Value(key).(jsonval.Dict)
		if !ok || state == nil {
			state = ojson.NewObject()
			states.Set(key, state)
		}
		before, asked := stateShown(state), jsonval.IntOr(orDefault(state, "asked", int64(0)), 0)
		changed, refusal, err := syncRepo(ctx, projectID, repo, state, client, tasks)
		if err != nil {
			return client.Requests, err
		}
		paused := asPaused(refusal)
		switch {
		case paused != nil:
			// the pause is written below, for every repository of the project
		case refusal != nil:
			failures := jsonval.IntOr(orDefault(state, "failures", int64(0)), 0) + 1
			// A wrong name or a rejected token does not get better by itself: each try comes later.
			wait := interval * float64(int64(1)<<min(failures, 6))
			update(state, "error", problem(refusal), "failures", failures, "next_at", now()+min(MaxBackoff, wait))
		default:
			update(state, "error", nil, "failures", int64(0), "synced_at", iso(time.Now()), "next_at", now()+interval)
			state.Delete("paused_until")
			state.Delete("paused_reason")
		}
		visible = visible || changed
		stop := false
		err = store.Quiet(ctx, true, func(tx *store.Tx) error {
			deleted, err := gone(tx, projectID)
			if err != nil || deleted {
				stop = deleted
				return err
			}
			stored, err := readStates(tx, projectID)
			if err != nil {
				return err
			}
			if jsonval.IntOr(orDefault(stateOf(stored, key), "asked", int64(0)), 0) == asked {
				if err := saveState(tx, projectID, key, state); err != nil {
					return err
				}
				stored.Set(key, state)
				visible = visible || before != stateShown(state)
			}
			// Otherwise someone asked for a look, or changed the token, while this one ran. The state they left
			// stands, and the look they asked for is due now: it has the last word.
			if paused != nil {
				moved, err := pause(tx, projectID, repos, stored, paused)
				visible = visible || moved
				return err
			}
			return nil
		})
		if err != nil {
			return client.Requests, err
		}
		if stop {
			return client.Requests, nil
		}
		if paused != nil {
			break
		}
	}
	if err := prune(ctx, projectID, repos, tasks); err != nil {
		return client.Requests, err
	}
	if visible {
		if err := store.Notify(ctx); err != nil {
			return client.Requests, err
		}
	}
	return client.Requests, nil
}
