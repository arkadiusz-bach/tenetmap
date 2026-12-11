package pulls

// fakeGitHub is a stand-in for the GitHub REST API, as far as this package reads it, so no test ever reaches GitHub.
// It keeps repositories with pull requests in memory and answers like GitHub where the integration depends on it:
// lists sorted by the last change, conditional requests (an unchanged answer is 304 and free with a token), limits
// announced in the usual headers, private repositories hidden from strangers, check runs closed to fine-grained
// tokens, and redirects for a renamed repository. It refuses every method but GET and remembers each request, so a
// test can check that nothing else was sent. GET /_control?q={"op": ..., "args": {...}} steers it; those requests
// are not recorded. It answers as the Python stand-in did, down to the bytes, since the expected answers of the
// parity test were recorded against that one.

import (
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

type refused struct {
	status  int
	message string
	headers map[string]string
}

type fakeRepo struct {
	fake     *fakeGitHub
	fullName string
	private  bool
	order    []int64                // the numbers of the pull requests, in the order they were opened
	pulls    map[int64]jsonval.Dict // number -> pull request
	reviews  map[int64][]any        // number -> reviews
	commits  map[int64][]any        // number -> commits
	runs     map[string][]any       // sha -> check runs
	statuses map[string][]any       // sha -> statuses
	flows    map[string][]any       // sha -> workflow runs
}

type fakeToken struct {
	login, kind string
	scopes      []string
	repos       []string // nil: every repository of the owner
}

type fakeRequest struct {
	method, target string
	hasToken       bool
	etag           any
}

type fakeGitHub struct {
	mu         sync.Mutex
	repos      map[string]*fakeRepo
	tokens     map[string]*fakeToken
	moved      map[string][2]any // old full name without case -> new full name, another host?
	requests   []fakeRequest
	used       map[string]int64
	limit      map[string]int64
	retryAfter any
	broken     int64
	clock      int64
	url        string
	server     *httptest.Server
}

func newFakeGitHub() *fakeGitHub {
	f := &fakeGitHub{repos: map[string]*fakeRepo{}, tokens: map[string]*fakeToken{}, moved: map[string][2]any{},
		used: map[string]int64{}, limit: map[string]int64{"": 60}}
	f.server = httptest.NewServer(f)
	f.url = f.server.URL
	return f
}

func (f *fakeGitHub) tick() int64 {
	f.clock++
	return f.clock
}

// now is a time that moves with every change, so that later always sorts after earlier.
func (f *fakeGitHub) now() string {
	return time.Unix(1_780_000_000+f.tick(), 0).UTC().Format("2006-01-02T15:04:05Z")
}

func (f *fakeGitHub) repo(fullName string, private bool) *fakeRepo {
	r := &fakeRepo{fake: f, fullName: fullName, private: private, pulls: map[int64]jsonval.Dict{},
		reviews: map[int64][]any{}, commits: map[int64][]any{}, runs: map[string][]any{},
		statuses: map[string][]any{}, flows: map[string][]any{}}
	f.repos[strings.ToLower(fullName)] = r
	return r
}

func (f *fakeGitHub) rename(old, new string, elsewhere bool) {
	r := f.repos[strings.ToLower(old)]
	delete(f.repos, strings.ToLower(old))
	r.fullName = new
	f.repos[strings.ToLower(new)] = r
	f.moved[strings.ToLower(old)] = [2]any{new, elsewhere}
}

// title is Python's str.title(): a capital at the start of each run of letters.
func title(s string) string {
	var b strings.Builder
	previous := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			if previous {
				b.WriteRune(unicode.ToLower(r))
			} else {
				b.WriteRune(unicode.ToTitle(r))
			}
			previous = true
		} else {
			b.WriteRune(r)
			previous = false
		}
	}
	return b.String()
}

func (r *fakeRepo) sha(text string) string {
	return fmt.Sprintf("%x", sha1.Sum([]byte(fmt.Sprintf("%s %s %d", r.fullName, text, r.fake.tick()))))
}

func (r *fakeRepo) touch(number int64) { r.pulls[number].Set("updated_at", r.fake.now()) }

func userType(bot bool) string {
	if bot {
		return "Bot"
	}
	return "User"
}

func (r *fakeRepo) openPull(a jsonval.Dict) int64 {
	str := func(key, def string) string {
		if v, ok := a.Get(key); ok && v != nil {
			return jsonval.Str(v)
		}
		return def
	}
	number, _ := jsonval.Int(a.Value("number"))
	if number == 0 {
		for _, n := range r.order {
			number = max(number, n)
		}
		number++
	}
	titleText := str("title", "")
	now := r.fake.now()
	repoInfo := func() jsonval.Dict { return jsonval.NewDict("full_name", r.fullName, "private", r.private) }
	r.pulls[number] = jsonval.NewDict("number", number, "title", titleText, "body", str("body", ""), "state", "open",
		"draft", jsonval.Truthy(a.Value("draft")), "merged_at", nil, "closed_at", nil, "created_at", now, "updated_at", now,
		"author_association", str("association", "OWNER"),
		"html_url", fmt.Sprintf("https://github.com/%s/pull/%d", r.fullName, number),
		"user", jsonval.NewDict("login", str("author", "anna"), "type", userType(jsonval.Truthy(a.Value("bot")))),
		"requested_reviewers", []any{}, "requested_teams", []any{},
		"head", jsonval.NewDict("ref", str("branch", ""), "sha", nil, "repo", repoInfo()),
		"base", jsonval.NewDict("ref", str("base", "main"), "repo", repoInfo()))
	r.order = append(r.order, number)
	r.reviews[number], r.commits[number] = []any{}, []any{}
	r.push(number, str("message", titleText), "anna")
	return number
}

// push is a new commit on the branch of a pull request; it returns its hash.
func (r *fakeRepo) push(number int64, message, author string) string {
	sha := r.sha(message)
	r.commits[number] = append(r.commits[number], jsonval.NewDict("sha", sha, "author", jsonval.NewDict("login", author),
		"commit", jsonval.NewDict("message", message, "author", jsonval.NewDict("name", title(author), "date", r.fake.now()))))
	r.pulls[number].Value("head").(jsonval.Dict).Set("sha", sha)
	r.touch(number)
	return sha
}

func (r *fakeRepo) review(number int64, login, state, association string, bot bool) {
	pull := r.pulls[number]
	id := int64(1)
	for _, list := range r.reviews {
		id += int64(len(list))
	}
	r.reviews[number] = append(r.reviews[number], jsonval.NewDict("id", id,
		"user", jsonval.NewDict("login", login, "type", userType(bot)), "state", state, "submitted_at", r.fake.now(),
		"commit_id", pull.Value("head").(jsonval.Dict).Value("sha"), "author_association", association,
		"html_url", fmt.Sprintf("%s#pullrequestreview-%d", pull.Value("html_url"), id)))
	kept := []any{}
	for _, item := range pull.Value("requested_reviewers").([]any) {
		if item.(jsonval.Dict).Value("login") != login {
			kept = append(kept, item)
		}
	}
	pull.Set("requested_reviewers", kept)
	r.touch(number)
}

// check is a check run for a commit; a run of the same name replaces the earlier one. CI does not touch updated_at.
func (r *fakeRepo) check(sha, name, status, conclusion string) {
	var result any
	if status == "completed" {
		result = conclusion
	}
	runs := []any{}
	for _, run := range r.runs[sha] {
		if run.(jsonval.Dict).Value("name") != name {
			runs = append(runs, run)
		}
	}
	id := r.fake.tick()
	r.runs[sha] = append(runs, jsonval.NewDict("id", id, "name", name, "status", status, "conclusion", result,
		"html_url", fmt.Sprintf("https://github.com/%s/runs/%d", r.fullName, id)))
	workflowID := int64(0)
	for _, c := range name {
		workflowID += int64(c)
	}
	flows := []any{jsonval.NewDict("id", id, "workflow_id", workflowID, "name", name, "status", status, "head_sha", sha,
		"conclusion", result, "html_url", fmt.Sprintf("https://github.com/%s/actions/runs/%d", r.fullName, id))}
	for _, run := range r.flows[sha] {
		if run.(jsonval.Dict).Value("name") != name {
			flows = append(flows, run)
		}
	}
	r.flows[sha] = flows
}

// status is a commit status of an older CI integration: success, pending, failure or error.
func (r *fakeRepo) status(sha, context, state string) {
	statuses := []any{}
	for _, item := range r.statuses[sha] {
		if item.(jsonval.Dict).Value("context") != context {
			statuses = append(statuses, item)
		}
	}
	r.statuses[sha] = append(statuses, jsonval.NewDict("context", context, "state", state,
		"target_url", "https://ci.example/"+context))
}

// --- steering ------------------------------------------------------------------------------------------------------

func (f *fakeGitHub) control(op string, a jsonval.Dict) any {
	str := func(key, def string) string {
		if v, ok := a.Get(key); ok && v != nil {
			return jsonval.Str(v)
		}
		return def
	}
	name := str("repo", "")
	number, _ := jsonval.Int(a.Value("number"))
	switch op {
	case "repo":
		f.repo(name, jsonval.Truthy(a.Value("private")))
		return nil
	case "token":
		t := &fakeToken{login: str("login", ""), kind: str("kind", "classic"), scopes: []string{"repo"}}
		if v, ok := a.Get("scopes"); ok {
			t.scopes = []string{}
			for _, s := range v.([]any) {
				t.scopes = append(t.scopes, jsonval.Str(s))
			}
		}
		if v, ok := a.Value("repos").([]any); ok {
			t.repos = []string{}
			for _, s := range v {
				t.repos = append(t.repos, jsonval.Str(s))
			}
		}
		f.tokens[str("token", "")] = t
		return nil
	case "rename":
		f.rename(name, str("new", ""), jsonval.Truthy(a.Value("elsewhere")))
		return nil
	case "set":
		switch str("field", "") {
		case "broken":
			f.broken, _ = jsonval.Int(a.Value("value"))
		case "retry_after":
			f.retryAfter = a.Value("value")
		default:
			panic("the stand-in for GitHub has no field " + str("field", ""))
		}
		return nil
	case "requests":
		start, _ := jsonval.Int(a.Value("start"))
		out := []any{}
		for _, r := range f.requests[min(int(start), len(f.requests)):] {
			out = append(out, []any{r.method, r.target, r.hasToken, r.etag})
		}
		return out
	case "count":
		return int64(len(f.requests))
	}
	target := f.repos[strings.ToLower(name)]
	switch op {
	case "head":
		return target.pulls[number].Value("head").(jsonval.Dict).Value("sha")
	case "request_review":
		reviewers := []any{}
		for _, login := range a.Value("logins").([]any) {
			reviewers = append(reviewers, jsonval.NewDict("login", login))
		}
		target.pulls[number].Set("requested_reviewers", reviewers)
		target.touch(number)
		return nil
	case "check":
		target.check(str("sha", ""), str("name", ""), str("status", "completed"), str("conclusion", "success"))
		return nil
	case "status":
		target.status(str("sha", ""), str("context", ""), str("state", ""))
		return nil
	case "open_pull":
		return target.openPull(a)
	case "push":
		return target.push(number, str("message", ""), str("author", "anna"))
	case "review":
		target.review(number, str("login", ""), str("state", ""), str("association", "COLLABORATOR"),
			jsonval.Truthy(a.Value("bot")))
		return nil
	case "edit":
		for _, k := range a.Keys() {
			if k != "repo" && k != "number" {
				target.pulls[number].Set(k, a.Value(k))
			}
		}
		target.touch(number)
		return nil
	case "merge":
		target.pulls[number].Set("state", "closed").Set("merged_at", f.now()).Set("closed_at", f.now())
		target.touch(number)
		return nil
	case "close":
		target.pulls[number].Set("state", "closed").Set("closed_at", f.now())
		target.touch(number)
		return nil
	}
	panic("the stand-in for GitHub has no operation " + op)
}

// --- answers -------------------------------------------------------------------------------------------------------

var (
	repoPath    = regexp.MustCompile(`^/repos/([^/]+/[^/]+)(/.*)$`)
	pullPath    = regexp.MustCompile(`^/pulls/(\d+)(/reviews|/commits)?$`)
	commitPath  = regexp.MustCompile(`^/commits/([0-9a-f]+)/(check-runs|status)$`)
	notFound    = &refused{404, "Not Found", nil}
	movedTarget = "http://moved.example"
)

func (f *fakeGitHub) findRepo(name string, token *fakeToken, rest string) (*fakeRepo, *refused) {
	key := strings.ToLower(name)
	if moved, ok := f.moved[key]; ok {
		host := f.url
		if moved[1].(bool) {
			host = movedTarget
		}
		return nil, &refused{301, "Moved Permanently", map[string]string{"Location": host + "/repos/" + moved[0].(string) + rest}}
	}
	r := f.repos[key]
	allowed := false
	if token != nil {
		allowed = token.repos == nil
		for _, name := range token.repos {
			allowed = allowed || strings.ToLower(name) == key
		}
	}
	if r == nil || (r.private && !allowed) {
		return nil, notFound
	}
	return r, nil
}

func (f *fakeGitHub) answer(path string, query map[string]string, rawQuery string, token *fakeToken) (any, *refused) {
	if path == "/user" {
		if token == nil {
			return nil, &refused{401, "Requires authentication", nil}
		}
		return jsonval.NewDict("login", token.login, "type", "User"), nil
	}
	m := repoPath.FindStringSubmatch(path)
	if m == nil {
		return nil, notFound
	}
	rest := m[2]
	if rawQuery != "" {
		rest += "?" + rawQuery
	}
	r, refusal := f.findRepo(m[1], token, rest)
	if refusal != nil {
		return nil, refusal
	}
	get := func(key, def string) string {
		if v, ok := query[key]; ok {
			return v
		}
		return def
	}
	page, _ := strconv.Atoi(get("page", "1"))
	perPage, _ := strconv.Atoi(get("per_page", "30"))
	cut := func(items []any) []any {
		from, to := min((page-1)*perPage, len(items)), min(page*perPage, len(items))
		if from < 0 || from > to {
			return []any{}
		}
		return append([]any{}, items[from:to]...)
	}
	switch rest := m[2]; {
	case rest == "/pulls":
		var pulls []jsonval.Dict
		for _, n := range r.order {
			pulls = append(pulls, r.pulls[n])
		}
		sort.SliceStable(pulls, func(i, j int) bool {
			return pulls[i].Value("updated_at").(string) > pulls[j].Value("updated_at").(string)
		})
		state := get("state", "open")
		out := []any{}
		for _, p := range pulls {
			if state == "all" || p.Value("state") == state {
				out = append(out, p)
			}
		}
		return cut(out), nil
	case pullPath.MatchString(rest):
		found := pullPath.FindStringSubmatch(rest)
		number, _ := strconv.ParseInt(found[1], 10, 64)
		pull, ok := r.pulls[number]
		if !ok {
			return nil, notFound
		}
		switch found[2] {
		case "/reviews":
			return cut(r.reviews[number]), nil
		case "/commits":
			return cut(r.commits[number]), nil
		}
		return pull, nil
	case commitPath.MatchString(rest):
		found := commitPath.FindStringSubmatch(rest)
		if found[2] == "status" {
			statuses := r.statuses[found[1]]
			if statuses == nil {
				statuses = []any{}
			}
			states := map[string]bool{}
			for _, s := range statuses {
				states[s.(jsonval.Dict).Value("state").(string)] = true
			}
			state := "pending"
			if states["failure"] || states["error"] {
				state = "failure"
			} else if len(states) == 1 && states["success"] {
				state = "success"
			}
			return jsonval.NewDict("state", state, "statuses", statuses, "total_count", int64(len(statuses))), nil
		}
		if r.private && token != nil && token.kind == "fine" {
			return nil, &refused{403, "Resource not accessible by personal access token", nil}
		}
		runs := r.runs[found[1]]
		if runs == nil {
			runs = []any{}
		}
		return jsonval.NewDict("total_count", int64(len(runs)), "check_runs", cut(runs)), nil
	case rest == "/actions/runs":
		runs := r.flows[get("head_sha", "")]
		if runs == nil {
			runs = []any{}
		}
		return jsonval.NewDict("total_count", int64(len(runs)), "workflow_runs", runs), nil
	}
	return nil, notFound
}

// lastValues is parse_qs with the last value of each name, which drops empty values.
func lastValues(rawQuery string) map[string]string {
	out := map[string]string{}
	values, _ := url.ParseQuery(rawQuery)
	for k, vs := range values {
		for _, v := range vs {
			if v != "" {
				out[k] = v
			}
		}
	}
	return out
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	status, headers, body := f.handle(req)
	raw := []byte{}
	if body != nil {
		raw = []byte(ojson.DumpsASCII(body))
	}
	for k, v := range headers {
		w.Header().Set(k, v)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
	w.WriteHeader(status)
	w.Write(raw)
}

func (f *fakeGitHub) handle(req *http.Request) (int, map[string]string, any) {
	target := req.URL.RequestURI()
	if req.URL.Path == "/_control" {
		q, err := ojson.LoadsPy([]byte(req.URL.Query().Get("q")))
		if err != nil {
			return 400, nil, jsonval.NewDict("message", err.Error())
		}
		args, _ := q.(jsonval.Dict).Value("args").(jsonval.Dict)
		if args == nil {
			args = ojson.NewObject()
		}
		return 200, nil, jsonval.NewDict("ok", f.control(jsonval.Str(q.(jsonval.Dict).Value("op")), args))
	}
	query := lastValues(req.URL.RawQuery)
	auth := req.Header.Get("Authorization")
	key := ""
	if strings.HasPrefix(auth, "Bearer ") {
		key = auth[7:]
	}
	var etag any
	if values, ok := req.Header["If-None-Match"]; ok && len(values) > 0 {
		etag = values[0]
	}
	f.requests = append(f.requests, fakeRequest{req.Method, target, key != "", etag})
	if req.Method != http.MethodGet {
		return 405, nil, jsonval.NewDict("message", "The stand-in for GitHub is read only.")
	}
	token := f.tokens[key]
	if key != "" && token == nil {
		return 401, nil, jsonval.NewDict("message", "Bad credentials")
	}
	limit, ok := f.limit[key]
	if !ok {
		limit = 60
		if key != "" {
			limit = 5000
		}
	}
	reset := time.Now().Unix() + 1800
	rate := func() map[string]string {
		return map[string]string{"X-RateLimit-Limit": strconv.FormatInt(limit, 10),
			"X-RateLimit-Reset": strconv.FormatInt(reset, 10), "X-RateLimit-Remaining": strconv.FormatInt(max(0, limit-f.used[key]), 10)}
	}
	if f.retryAfter != nil {
		wait := f.retryAfter
		f.retryAfter = nil
		h := rate()
		h["Retry-After"] = jsonval.Str(wait)
		return 403, h, jsonval.NewDict("message", "You have exceeded a secondary rate limit.")
	}
	if f.broken > 0 {
		f.broken--
		return 502, rate(), jsonval.NewDict("message", "Server Error")
	}
	if f.used[key] >= limit {
		return 403, rate(), jsonval.NewDict("message", "API rate limit exceeded")
	}
	extra := map[string]string{}
	if token != nil && token.kind == "classic" {
		extra["X-OAuth-Scopes"] = strings.Join(token.scopes, ", ")
	}
	merge := func(parts ...map[string]string) map[string]string {
		out := map[string]string{}
		for _, p := range parts {
			for k, v := range p {
				out[k] = v
			}
		}
		return out
	}
	body, refusal := f.answer(req.URL.Path, query, req.URL.RawQuery, token)
	if refusal != nil {
		f.used[key]++
		return refusal.status, merge(rate(), extra, refusal.headers), jsonval.NewDict("message", refusal.message)
	}
	raw := ojson.DumpsASCII(body)
	tag := fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(raw+key)))
	tag = tag[:33] + `"`
	if etag == tag {
		if key == "" { // GitHub counts an unchanged answer only for a request without a token
			f.used[key]++
		}
		return 304, merge(rate(), extra, map[string]string{"ETag": tag}), nil
	}
	f.used[key]++
	return 200, merge(rate(), extra, map[string]string{"ETag": tag}), body
}
