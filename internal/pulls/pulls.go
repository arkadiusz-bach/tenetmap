// Package pulls shows the pull requests of a project's GitHub repositories at its tasks: state, commits, CI and
// reviews. It only reads GitHub. It is the Go version of github_pulls.py.
//
// A project lists its repositories in its settings (package settings). A background worker reads their pull
// requests from GitHub and keeps a copy in the app database, so the interface and agents see at every task the
// pull requests that carry its work. Nothing is written to GitHub: every request is a GET. And what GitHub says
// never changes a task: a merged pull request closes nothing, a person still accepts the result.
//
// A pull request belongs to a task when
//
//   - the task names it: someone pinned it (the task's pulls) or the result gave its address (code.pull_request),
//   - its title or the name of its branch holds the ID of the task, or a line of its description names the task
//     ("Task: T-12" or "Tenetmap: T-12"; MarkWords also knows the Polish word),
//   - its newest commit is one of the commits of the task's result.
//
// The last two apply only to pull requests of people who may push to the repository, because in a public
// repository anyone can open a pull request with any title.
//
// GitHub is polled: the app runs on its owner's machine, where no webhook reaches it. With the project's
// read-only token an unchanged answer costs nothing (a conditional request), so a repository is looked at every
// minute. Without a token only public repositories can be read, and an address gets 60 requests an hour, so the
// worker keeps to a part of them and looks less often.
//
// The token stays in the app database. The API never returns it and nothing logs it.
package pulls

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

const (
	APIVersion = "2026-03-10"
	UserAgent  = "tenetmap"
	Timeout    = 20 * time.Second
	MaxAnswer  = 30_000_000 // bytes; a page of a hundred pull requests is about four megabytes
	// Poll is the seconds between two looks at a repository when a token makes unchanged answers free.
	Poll          = 60.0
	PollAnonymous = 300.0 // without a token every look counts
	// AnonymousHourly are the requests an hour the worker allows itself without a token, of the 60 an address gets.
	AnonymousHourly = 40
	// SettledChecks: finished checks of an open pull request are read this often when reading them costs requests:
	// without a token, or for a commit with more than a hundred check runs.
	SettledChecks = 900.0
	CheckPages    = 3     // pages of a hundred check runs that are read for one commit
	ChecksStart   = 600.0 // a commit without any check is expected to get some for this long
	RetryMissing  = 3600.0
	MaxBackoff    = 3600.0
	FirstPages    = 1 // pages of a hundred pull requests on the first look
	MaxPages      = 10
	KeepDays      = 90 // a closed pull request of no task leaves the copy this long after its last change
	ShownCommits  = 30
	ShownReviews  = 30
	ShownChecks   = 40
	// MarkWords name the tasks of a pull request in a line of its description.
	MarkWords = "tasks?|zadani[ea]|tenetmap"
)

// Trusted are the authors whose pull requests and reviews count in a public repository: they may push to it.
var Trusted = map[string]bool{"OWNER": true, "MEMBER": true, "COLLABORATOR": true}

var (
	tokenRe = regexp.MustCompile(`^[A-Za-z0-9_]{20,255}$`)
	// writeScopes are the scopes of a classic token that let it change something.
	writeScopes = regexp.MustCompile(`^(?:repo|public_repo|workflow|delete_repo|gist|notifications|codespace|project` +
		`|(?:write|admin|delete|manage)[:_].+|user)$`)
	sha = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	// mark is a line of a description that names its tasks, e.g. "Task: T-12" or "Zadania: T-12, T-15". The class
	// after the colon is Python's \S.
	mark      = regexp.MustCompile(`(?im)^[ \t>*-]*(?:` + MarkWords + `)[ \t]*:[ \t]*([^\t\n\v\f\r\x{1c}-\x{1f}\x{85}\p{Z}].*)$`)
	matchable = regexp.MustCompile(`[0-9_.:-]`)
)

// --- small helpers -----------------------------------------------------------------------------------------------

func get(d jsonval.Dict, key string) any {
	if d == nil {
		return nil
	}
	return d.Value(key)
}

// dict is value as a dict; anything else (None, a missing field) is an empty one, like `value or {}`.
func dict(v any) jsonval.Dict {
	if d, ok := v.(jsonval.Dict); ok && d != nil {
		return d
	}
	return ojson.NewObject()
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func orDefault(d jsonval.Dict, key string, def any) any {
	if d != nil {
		if v, ok := d.Get(key); ok {
			return v
		}
	}
	return def
}

func number(v any) float64 {
	f, _ := jsonval.Number(v)
	return f
}

// copyDict is dict(d): a shallow copy.
func copyDict(d jsonval.Dict) jsonval.Dict {
	out := ojson.NewObject()
	if d != nil {
		for _, k := range d.Keys() {
			out.Set(k, d.Value(k))
		}
	}
	return out
}

func update(d jsonval.Dict, pairs ...any) jsonval.Dict {
	for i := 0; i+1 < len(pairs); i += 2 {
		d.Set(pairs[i].(string), pairs[i+1])
	}
	return d
}

func setdefaultDict(d jsonval.Dict, key string) jsonval.Dict {
	if v, ok := d.Get(key); ok {
		if x, ok := v.(jsonval.Dict); ok && x != nil {
			return x
		}
	}
	x := ojson.NewObject()
	d.Set(key, x)
	return x
}

func lastN(items []any, n int) []any {
	if len(items) > n {
		return items[len(items)-n:]
	}
	return items
}

func firstN(items []any, n int) []any {
	if len(items) > n {
		return items[:n]
	}
	return items
}

// --- what is kept of GitHub's answers ----------------------------------------------------------------------------

// line is one line of a value: whitespace runs made single spaces, cut at limit characters.
func line(v any, limit int) string {
	s := ""
	if jsonval.Truthy(v) {
		s = jsonval.Str(v)
	}
	return jsonval.Slice(strings.Join(jsonval.Split(s), " "), 0, limit)
}

func web(v any) any {
	if s, ok := v.(string); ok && strings.HasPrefix(s, "https://") && jsonval.Len(s) <= 500 {
		return s
	}
	return nil
}

func login(user any) any {
	if l := line(get(dict(user), "login"), 60); l != "" {
		return l
	}
	return nil
}

func compact(v any) (jsonval.Dict, error) {
	item := dict(v)
	n, ok := jsonval.Int(item.Value("number"))
	if !ok {
		return nil, &GitHubError{Status: -1, Detail: "internal"}
	}
	head, base, user := dict(item.Value("head")), dict(item.Value("base")), dict(item.Value("user"))
	state := "open"
	switch {
	case jsonval.Truthy(item.Value("merged_at")):
		state = "merged"
	case item.Value("state") == "closed":
		state = "closed"
	case jsonval.Truthy(item.Value("draft")):
		state = "draft"
	}
	body := ""
	if jsonval.Truthy(item.Value("body")) {
		body = jsonval.Str(item.Value("body"))
	}
	var marks []string
	for _, m := range mark.FindAllStringSubmatch(jsonval.Slice(body, 0, 20000), -1) {
		marks = append(marks, m[1])
	}
	var headSHA any
	if s := head.Value("sha"); jsonval.Truthy(s) && sha.MatchString(jsonval.Str(s)) {
		headSHA = s
	}
	requested := []any{}
	for _, r := range list(item.Value("requested_reviewers")) {
		if name := login(r); name != nil {
			requested = append(requested, name)
		}
	}
	teams := []any{}
	for _, t := range list(item.Value("requested_teams")) {
		team := dict(t)
		name := team.Value("slug")
		if !jsonval.Truthy(name) {
			name = team.Value("name")
		}
		teams = append(teams, line(name, 60))
	}
	updated := item.Value("updated_at")
	if !jsonval.Truthy(updated) {
		updated = ""
	}
	return jsonval.NewDict(
		"number", n, "title", line(item.Value("title"), 300), "url", web(item.Value("html_url")), "state", state,
		"author", login(user), "bot", user.Value("type") == "Bot", "association", item.Value("author_association"),
		"branch", line(head.Value("ref"), 250), "head", headSHA, "base", line(base.Value("ref"), 250),
		"created_at", item.Value("created_at"), "updated_at", updated, "merged_at", item.Value("merged_at"),
		"closed_at", item.Value("closed_at"), "marks", line(strings.Join(marks, " "), 300),
		"requested", firstN(requested, 20), "teams", firstN(teams, 20)), nil
}

func review(v any) jsonval.Dict {
	item := dict(v)
	user := dict(item.Value("user"))
	state := ""
	if jsonval.Truthy(item.Value("state")) {
		state = jsonval.Lower(jsonval.Str(item.Value("state")))
	}
	return jsonval.NewDict("reviewer", login(user), "bot", user.Value("type") == "Bot", "state", state,
		"at", item.Value("submitted_at"), "commit", item.Value("commit_id"), "url", web(item.Value("html_url")),
		"association", item.Value("author_association"))
}

// firstLine is str.splitlines()[0], or "" for an empty text.
func firstLine(s string) string {
	if i := strings.IndexFunc(s, func(r rune) bool {
		switch r {
		case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\x85', ' ', ' ':
			return true
		}
		return false
	}); i >= 0 {
		return s[:i]
	}
	return s
}

func commit(v any) jsonval.Dict {
	item := dict(v)
	c := dict(item.Value("commit"))
	author := dict(c.Value("author"))
	message := ""
	if jsonval.Truthy(c.Value("message")) {
		message = jsonval.Str(c.Value("message"))
	}
	s := ""
	if jsonval.Truthy(item.Value("sha")) {
		s = jsonval.Str(item.Value("sha"))
	}
	who := login(item.Value("author"))
	if who == nil {
		if name := line(author.Value("name"), 60); name != "" {
			who = name
		}
	}
	return jsonval.NewDict("sha", s, "subject", line(firstLine(message), 200), "author", who, "at", author.Value("date"))
}

func runState(status, conclusion any) string {
	if status != "completed" {
		return "pending"
	}
	switch conclusion {
	case "success":
		return "success"
	case "neutral", "skipped", "stale":
		return "skipped"
	}
	return "failure" // failure, timed_out, cancelled, action_required, startup_failure
}

func run(v any) jsonval.Dict {
	item := dict(v)
	name := line(item.Value("name"), 100)
	if name == "" {
		name = "check"
	}
	u := web(item.Value("html_url"))
	if u == nil {
		u = web(item.Value("details_url"))
	}
	return jsonval.NewDict("name", name, "state", runState(item.Value("status"), item.Value("conclusion")), "url", u)
}

func status(v any) jsonval.Dict {
	item := dict(v)
	name := line(item.Value("context"), 100)
	if name == "" {
		name = "status"
	}
	state := "failure"
	switch item.Value("state") {
	case "success":
		state = "success"
	case "pending":
		state = "pending"
	}
	return jsonval.NewDict("name", name, "url", web(item.Value("target_url")), "state", state)
}

// --- which pull request belongs to which task ----------------------------------------------------------------------

// pullKey names a pull request in the copy: the repository's name in lower case and the number.
type pullKey struct {
	repo   string
	number int64
}

// cache is {(repository, number): pull request} in the order it was read.
type cache struct {
	keys []pullKey
	m    map[pullKey]jsonval.Dict
}

func newCache() *cache { return &cache{m: map[pullKey]jsonval.Dict{}} }

func (c *cache) set(k pullKey, v jsonval.Dict) {
	if _, ok := c.m[k]; !ok {
		c.keys = append(c.keys, k)
	}
	c.m[k] = v
}

func isIDChar(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// idFinder is a function that returns the task IDs a text names, without regard to letter case.
func idFinder(taskIDs []string) func(text string) []string {
	byFold := ojson.NewObject()
	for _, id := range taskIDs {
		if jsonval.Len(id) >= 3 && matchable.MatchString(id) {
			k := jsonval.Casefold(id)
			same, _ := byFold.Value(k).([]string)
			byFold.Set(k, append(same, id))
		}
	}
	if byFold.Len() == 0 {
		return func(string) []string { return nil }
	}
	// The longest ID first: "t-12-b" must not be read as "t-12".
	names := byFold.Keys()
	sort.SliceStable(names, func(i, j int) bool { return jsonval.Len(names[i]) > jsonval.Len(names[j]) })
	runeNames := make([][]rune, len(names))
	for i, n := range names {
		runeNames[i] = []rune(n)
	}
	return func(text string) []string {
		var found []string
		r := []rune(text)
		for i := 0; i < len(r); {
			matched := 0
			if i == 0 || !isIDChar(r[i-1]) {
				for _, name := range runeNames {
					end := i + len(name)
					if end <= len(r) && strings.EqualFold(string(r[i:end]), string(name)) &&
						(end == len(r) || !isIDChar(r[end])) {
						matched = len(name)
						break
					}
				}
			}
			if matched == 0 {
				i++
				continue
			}
			text := string(r[i : i+matched])
			i += matched
			same, _ := byFold.Value(jsonval.Casefold(text)).([]string)
			ids := same
			for _, id := range same {
				if id == text {
					ids = []string{text}
					break
				}
			}
			for _, id := range ids {
				if !containsString(found, id) {
					found = append(found, id)
				}
			}
		}
		return found
	}
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// trusted: in a private repository everyone who writes there was let in. In a public one only people who may push
// count.
func trusted(item jsonval.Dict, private any) bool {
	return jsonval.Truthy(private) || Trusted[str(get(item, "association"))]
}

// code is what the result of a task says about its code. An imported project may hold anything here.
func code(task jsonval.Dict) jsonval.Dict {
	if d, ok := get(task, "code").(jsonval.Dict); ok && d != nil {
		return d
	}
	return ojson.NewObject()
}

// resultSHAs are the commits a task's result names, as the beginnings of their hashes.
func resultSHAs(task jsonval.Dict) []string {
	var shas []string
	for _, l := range list(code(task).Value("commits")) {
		s, ok := l.(string)
		if !ok {
			continue
		}
		words := jsonval.Split(s)
		if len(words) > 0 {
			if first := jsonval.Lower(words[0]); sha.MatchString(first) {
				shas = append(shas, first)
			}
		}
	}
	return shas
}

type named struct {
	repo   string
	number int64
	reason string
}

// namedPulls are the pull requests a task names itself, pinned ones first.
func namedPulls(task jsonval.Dict) []named {
	var refs []named
	for _, p := range list(get(task, "pulls")) {
		if repo, n, ok := store.PullRefOf(p); ok {
			refs = append(refs, named{repo, n, "manual"})
		}
	}
	if repo, n, ok := store.PullRefOf(code(task).Value("pull_request")); ok {
		refs = append(refs, named{repo, n, "result"})
	}
	return refs
}

type link struct {
	key    string
	number int64
	reason string
}

// links are the pull requests of every task, the strongest reason first, in the order the tasks got them.
type links struct {
	order []string
	m     map[string][]link
}

func (l *links) add(taskID, key string, n int64, reason string) {
	items, ok := l.m[taskID]
	if !ok {
		l.order = append(l.order, taskID)
	}
	for _, item := range items {
		if item.key == key && item.number == n {
			return
		}
	}
	l.m[taskID] = append(items, link{key, n, reason})
}

func taskID(task jsonval.Dict) string { return jsonval.Str(get(task, "id")) }

func findLinks(tasks []jsonval.Dict, cached *cache, states *ojson.Object) *links {
	result := &links{m: map[string][]link{}}
	for _, task := range tasks {
		for _, n := range namedPulls(task) {
			result.add(taskID(task), jsonval.Casefold(n.repo), n.number, n.reason)
		}
	}
	ids := make([]string, len(tasks))
	for i, task := range tasks {
		ids[i] = taskID(task)
	}
	find := idFinder(ids)
	type prefixes struct {
		id   string
		shas []string
	}
	var shas []prefixes
	for _, task := range tasks {
		if s := resultSHAs(task); len(s) > 0 {
			shas = append(shas, prefixes{taskID(task), s})
		}
	}
	newest := append([]pullKey(nil), cached.keys...)
	updated := func(k pullKey) string {
		v := cached.m[k].Value("updated_at")
		if !jsonval.Truthy(v) {
			return ""
		}
		return jsonval.Str(v)
	}
	sort.SliceStable(newest, func(i, j int) bool { return updated(newest[i]) > updated(newest[j]) })
	for _, k := range newest {
		pull := cached.m[k]
		state, _ := states.Value(k.repo).(jsonval.Dict)
		if jsonval.Truthy(pull.Value("missing")) || !trusted(pull, get(state, "private")) {
			continue
		}
		for _, reason := range []string{"title", "branch", "marks"} {
			text := ""
			if jsonval.Truthy(pull.Value(reason)) {
				text = jsonval.Str(pull.Value(reason))
			}
			shown := reason
			if reason == "marks" {
				shown = "body"
			}
			for _, id := range find(text) {
				result.add(id, k.repo, k.number, shown)
			}
		}
		head, _ := pull.Value("head").(string)
		for _, p := range shas {
			if head == "" {
				continue
			}
			for _, prefix := range p.shas {
				if strings.HasPrefix(head, prefix) {
					result.add(p.id, k.repo, k.number, "commit")
					break
				}
			}
		}
	}
	return result
}

// --- storage -----------------------------------------------------------------------------------------------------

// The copy of GitHub is written in quiet transactions: the worker's bookkeeping does not make every open browser
// reload; a look that changed what people see moves the generation itself (store.Notify).

func accessRow(tx *store.Tx, projectID string) (jsonval.Dict, error) {
	return store.Row(tx, "SELECT token,login,scopes,saved_at FROM github_access WHERE project_id=?", projectID)
}

func readStates(tx *store.Tx, projectID string) (*ojson.Object, error) {
	rows, err := store.Rows(tx, "SELECT repo,state FROM github_repos WHERE project_id=?", projectID)
	if err != nil {
		return nil, err
	}
	states := ojson.NewObject()
	for _, row := range rows {
		state, err := store.LoadDict(store.Str(row, "state"))
		if err != nil {
			return nil, err
		}
		states.Set(store.Str(row, "repo"), state)
	}
	return states, nil
}

func stateOf(states *ojson.Object, key string) jsonval.Dict {
	if d, ok := states.Value(key).(jsonval.Dict); ok && d != nil {
		return d
	}
	return ojson.NewObject()
}

func saveState(tx *store.Tx, projectID, key string, state jsonval.Dict) error {
	_, err := tx.Exec(`INSERT INTO github_repos(project_id,repo,state) VALUES(?,?,?)
               ON CONFLICT(project_id,repo) DO UPDATE SET state=excluded.state`, projectID, key, store.JSON(state))
	return err
}

// readCache is the copy of a project's pull requests, or of one of its repositories (key "" for all).
func readCache(tx *store.Tx, projectID, key string) (*cache, error) {
	query, args := "SELECT repo,number,data FROM github_pulls WHERE project_id=?", []any{projectID}
	if key != "" {
		query += " AND repo=?"
		args = append(args, key)
	}
	rows, err := store.Rows(tx, query, args...)
	if err != nil {
		return nil, err
	}
	c := newCache()
	for _, row := range rows {
		pull, err := store.LoadDict(store.Str(row, "data"))
		if err != nil {
			return nil, err
		}
		n, _ := jsonval.Int(row.Value("number"))
		c.set(pullKey{store.Str(row, "repo"), n}, pull)
	}
	return c, nil
}

// ask rewrites the state of every repository of a project: the ones in keys (those on its list, read or not) and
// the ones that have a state. Each gets "asked" moved: a look that runs right now started before this request, so
// it sees the move and leaves the state alone (SyncProject).
func ask(tx *store.Tx, projectID string, keys []string, change func(jsonval.Dict) jsonval.Dict) error {
	states, err := readStates(tx, projectID)
	if err != nil {
		return err
	}
	var all []string
	for _, k := range append(append([]string(nil), keys...), states.Keys()...) {
		if !containsString(all, k) {
			all = append(all, k)
		}
	}
	for _, key := range all {
		state := stateOf(states, key)
		next := change(state)
		next.Set("asked", jsonval.IntOr(orDefault(state, "asked", int64(0)), 0)+1)
		if err := saveState(tx, projectID, key, next); err != nil {
			return err
		}
	}
	return nil
}

// gone tells whether the project was deleted while a look at GitHub ran. What the look kept of it goes as well.
func gone(tx *store.Tx, projectID string) (bool, error) {
	row, err := store.Row(tx, "SELECT 1 AS found FROM projects WHERE id=?", projectID)
	if err != nil || row != nil {
		return false, err
	}
	for _, table := range []string{"github_repos", "github_pulls"} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE project_id=?", projectID); err != nil {
			return false, err
		}
	}
	return true, nil
}

func savePull(tx *store.Tx, projectID, key string, pull jsonval.Dict) error {
	_, err := tx.Exec(`INSERT INTO github_pulls(project_id,repo,number,data) VALUES(?,?,?,?)
               ON CONFLICT(project_id,repo,number) DO UPDATE SET data=excluded.data`,
		projectID, key, pull.Value("number"), store.JSON(pull))
	return err
}

// Forget removes the token and the copy of a deleted project. The freed pages are overwritten, so the token does
// not stay in the file.
func Forget(ctx context.Context, projectID string) error {
	err := store.Quiet(ctx, true, func(tx *store.Tx) error {
		if _, err := tx.Exec("PRAGMA secure_delete=ON"); err != nil {
			return err
		}
		for _, table := range []string{"github_access", "github_repos", "github_pulls"} {
			if _, err := tx.Exec("DELETE FROM "+table+" WHERE project_id=?", projectID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	store.Checkpoint()
	return nil
}

func repoNames(ctx context.Context, projectID string) ([]string, error) {
	entries, err := settingsRepos(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var repos []string
	for _, e := range entries {
		repos = append(repos, jsonval.Str(get(dict(e), "repo")))
	}
	return repos, nil
}

func keysOf(repos []string) []string {
	keys := make([]string, len(repos))
	for i, r := range repos {
		keys[i] = jsonval.Casefold(r)
	}
	return keys
}

func taskDicts(tasks any) []jsonval.Dict { return store.Dicts(list(tasks)) }

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
