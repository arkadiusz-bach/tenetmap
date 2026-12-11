// Package server is Tenetmap's local server (server.py): the map interface, its API and the MCP endpoint for
// agents.
package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/agents"
	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/auth"
	"github.com/arkadiusz-bach/tenetmap/internal/hooks"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/inbox"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/logicrepo"
	"github.com/arkadiusz-bach/tenetmap/internal/mcp"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/pulls"
	"github.com/arkadiusz-bach/tenetmap/internal/repoexport"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
	"github.com/arkadiusz-bach/tenetmap/internal/transfer"
)

// Agents are the built-in agent connections, each with a token file in the state directory.
var Agents = [][2]string{
	{"agent", "Codex MCP"},
	{"agent-b", "Claude MCP"},
	{"panel-demo", "Local demo"},
	{"panel-codex", "Codex"},
	{"panel-claude", "Claude"},
}

// Panel maps a provider of the agent panel to its built-in connection.
var Panel = map[string]string{"Local demo": "panel-demo", "Codex": "panel-codex", "Claude": "panel-claude"}

const version = "Tenetmap/0.1"

// Server serves one port. Root holds web/ and scripts/; State the tokens and, unless MAP_DB says otherwise, the
// database.
type Server struct {
	Root, State string
	Port        int
	Origin      string
	Auth        *auth.Service
	AuthConfig  *auth.Config
	cache       staticCache
}

// New is a server for a port; MAP_STATE_DIR names the state directory (Root/.local by default).
func New(root string, port int) *Server {
	root, _ = filepath.Abs(root)
	state := os.Getenv("MAP_STATE_DIR")
	if state == "" {
		state = filepath.Join(root, ".local")
	}
	state, _ = filepath.Abs(state)
	if os.Getenv("MAP_DB") == "" {
		os.Setenv("MAP_DB", filepath.Join(state, "map.sqlite3"))
	}
	store.Root = root
	atlas.SetStateDir(state)
	return &Server{Root: root, State: state, Port: port, Origin: fmt.Sprintf("http://127.0.0.1:%d", port)}
}

// newToken is secrets.token_urlsafe(n) that never starts with "-".
func newToken(n int) string {
	for {
		b := make([]byte, n)
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		if token := base64.RawURLEncoding.EncodeToString(b); !strings.HasPrefix(token, "-") {
			return token
		}
	}
}

func (s *Server) secret(name string) (string, error) {
	data, err := os.ReadFile(filepath.Join(s.State, name+".token"))
	if err != nil {
		return "", err
	}
	return jsonval.Strip(string(data)), nil
}

// Init makes the state directory and the tokens of the built-in agents, and registers them.
func (s *Server) Init(ctx context.Context) error {
	if err := os.MkdirAll(s.State, 0o700); err != nil {
		return err
	}
	for _, agent := range Agents {
		f, err := os.OpenFile(filepath.Join(s.State, agent[0]+".token"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(newToken(27) + "\n")
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	if _, err := store.Projects(ctx); err != nil {
		return err
	}
	for _, agent := range Agents {
		token, err := s.secret(agent[0])
		if err != nil {
			return err
		}
		_, internal := map[string]bool{"panel-demo": true, "panel-codex": true, "panel-claude": true}[agent[0]]
		if err := team.RegisterBuiltin(ctx, agent[0], agent[1], token, internal); err != nil {
			return err
		}
	}
	cfg := auth.ConfigFromEnv(s.Origin)
	if s.AuthConfig != nil {
		cfg = *s.AuthConfig
	}
	authSvc, err := auth.NewService(s.State, cfg)
	if err != nil {
		return err
	}
	s.Auth = authSvc
	return nil
}

// writeSecret replaces a built-in agent's token file atomically, readable only by the server's user.
func (s *Server) writeSecret(name, token string) error {
	temporary := filepath.Join(s.State, name+".token.tmp")
	f, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(token + "\n")
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temporary, filepath.Join(s.State, name+".token"))
}

// unsupported is the error page of Python's http.server for a method it has no handler for.
func unsupported(method string) *answer {
	message := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(
		fmt.Sprintf("Unsupported method (%s)", jsonval.Repr(method))) // html.escape(quote=False)
	page := fmt.Sprintf(`<!DOCTYPE HTML>
<html lang="en">
    <head>
        <meta charset="utf-8">
        <title>Error response</title>
    </head>
    <body>
        <h1>Error response</h1>
        <p>Error code: 501</p>
        <p>Message: %s.</p>
        <p>Error code explanation: 501 - Server does not support this operation.</p>
    </body>
</html>
`, message)
	return &answer{501, []byte(page), "text/html;charset=utf-8", [][2]string{{"Connection", "close"}}, true}
}

// --- answers ---------------------------------------------------------------------------------------------------------

type answer struct {
	status  int
	body    []byte
	mime    string
	headers [][2]string
	bare    bool // only the headers of an error page, as Python's send_error sends them
}

func data(status int, value any, headers ...[2]string) *answer {
	return &answer{status, []byte(ojson.Dumps(value, -1)), "application/json", headers, false}
}

func raw(status int, body []byte, mime string, headers ...[2]string) *answer {
	return &answer{status, body, mime, headers, false}
}

func failure(status int, message string, headers ...[2]string) *answer {
	return data(status, jsonval.NewDict("error", message), headers...)
}

func (a *answer) write(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Server", version)
	h.Set("Content-Type", a.mime)
	if a.status != 304 { // a 304 sends no body, so it names no length
		h.Set("Content-Length", strconv.Itoa(len(a.body)))
	}
	if a.bare {
		for _, kv := range a.headers {
			h.Set(kv[0], kv[1])
		}
		w.WriteHeader(a.status)
		w.Write(a.body)
		return
	}
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; "+
		"frame-ancestors 'none'; base-uri 'none'")
	for _, kv := range a.headers {
		if strings.EqualFold(kv[0], "Set-Cookie") {
			h.Add(kv[0], kv[1])
		} else {
			h.Set(kv[0], kv[1])
		}
	}
	w.WriteHeader(a.status)
	if len(a.body) > 0 {
		w.Write(a.body)
	}
}

// denied is a request the server refuses with 403 (Python's Denied).
type denied struct{ msg string }

func (d denied) Error() string { return d.msg }

// keyError is a missing field or parameter (Python's KeyError): 400 with the name in quotes.
type keyError string

func (k keyError) Error() string { return "'" + string(k) + "'" }

// query is parse_qs of the address: the last non-empty value of each name.
type query map[string]string

func (q query) get(key string) (string, bool) {
	v, ok := q[key]
	return v, ok
}

// must is q[key]: a missing name stops the request with 400.
func (q query) must(key string) string {
	v, ok := q[key]
	if !ok {
		panic(keyError(key))
	}
	return v
}

// opt is q.get(key) as a value: nil when missing.
func (q query) opt(key string) any {
	if v, ok := q[key]; ok {
		return v
	}
	return nil
}

func unquotePlus(s string) string {
	s = strings.ReplaceAll(s, "+", " ")
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s)+0 && isHex(s[i+1]) && i+2 < len(s) && isHex(s[i+2]) {
			v, _ := strconv.ParseUint(s[i+1:i+3], 16, 8)
			b = append(b, byte(v))
			i += 2
			continue
		}
		b = append(b, s[i])
	}
	return strings.ToValidUTF8(string(b), "�")
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func parseQuery(raw string) query {
	q := query{}
	for _, part := range strings.Split(raw, "&") {
		name, value, ok := strings.Cut(part, "=")
		if !ok || value == "" {
			continue // parse_qs leaves out blank values
		}
		q[unquotePlus(name)] = unquotePlus(value)
	}
	return q
}

// field is data[key]: a missing key stops the request with 400.
func field(d jsonval.Dict, key string) any {
	v, ok := d.Get(key)
	if !ok {
		panic(keyError(key))
	}
	return v
}

func getOr(d jsonval.Dict, key string, def any) any {
	if v, ok := d.Get(key); ok {
		return v
	}
	return def
}

// pyInt is int() of a parameter.
func pyInt(text string) int64 {
	n, err := strconv.ParseInt(strings.ReplaceAll(jsonval.Strip(text), "_", ""), 10, 64)
	if err != nil {
		panic(apperr.Invalidf("invalid literal for int() with base 10: " + jsonval.Repr(text)))
	}
	return n
}

func pyFloat(text string) float64 {
	f, err := strconv.ParseFloat(strings.ReplaceAll(jsonval.Strip(text), "_", ""), 64)
	if err != nil || strings.ContainsAny(strings.ToLower(text), "xp") && !strings.Contains(strings.ToLower(text), "inf") {
		panic(apperr.Invalidf("could not convert string to float: " + jsonval.Repr(text)))
	}
	return f
}

// --- the handler -----------------------------------------------------------------------------------------------------

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := i18n.With(r.Context(), i18n.LanguageOf(r.Header.Get("Cookie"), r.Header.Get("Accept-Language")))
	var a *answer
	switch r.Method {
	case http.MethodGet, http.MethodPost:
		a = s.dispatch(ctx, r, r.Method == http.MethodPost)
	case http.MethodPut:
		// Only the model of services takes PUT; route answers every other path with 405.
		a = s.dispatch(ctx, r, true)
	case http.MethodDelete:
		// The MCP endpoint keeps no sessions to end (2026-07-28 answers GET and DELETE with 405), and the API has
		// no DELETE routes.
		// It is answered before the language of the request is chosen, so always in English.
		a = failure(405, "Unsupported method.", [2]string{"Allow", "GET, POST"})
	default:
		a = unsupported(r.Method)
	}
	a.write(w)
}

func (s *Server) dispatch(ctx context.Context, r *http.Request, post bool) (a *answer) {
	defer func() {
		if v := recover(); v != nil {
			err, ok := v.(error)
			if !ok {
				panic(v)
			}
			a = s.fail(ctx, r, err)
		}
	}()
	result, err := s.route(ctx, r, post)
	if err != nil {
		return s.fail(ctx, r, err)
	}
	return result
}

// errorLog takes what the server reports about requests that went wrong; the tests read it.
var errorLog io.Writer = os.Stderr

// fail answers a request that ended with an error. An error the server did not expect is its own fault: 500, and
// the log gets the request, the error and the stack.
//
// A request the client gave up is not: once the browser leaves a page or an agent stops waiting, the connection
// closes, the context of the request is cancelled and database/sql rolls its transaction back, so the handler ends
// with the cancellation or with what a finished transaction answers. Such a request gets 499 (nobody reads it)
// and no stack. A read leaves no trace at all; a write, or an error that is not the cancellation itself, leaves
// one line, because a write that was given up may not have been saved.
func (s *Server) fail(ctx context.Context, r *http.Request, err error) *answer {
	var d denied
	var k keyError
	var e *apperr.Error
	switch {
	case errors.As(err, &d):
		return failure(403, d.msg)
	case errors.As(err, &k):
		return failure(400, k.Error())
	case errors.As(err, &e):
		return failure(apperr.Status(err), e.Msg)
	}
	var crash runtime.Error // a nil map or an index out of range is a bug of the server whoever waits for the answer
	if ctx.Err() != nil && !errors.As(err, &crash) {
		if r.Method != http.MethodGet || !cancellation(err) {
			fmt.Fprintf(errorLog, "request interrupted: %s %q: %v\n", r.Method, r.URL.Path, err)
		}
		return failure(499, i18n.T(ctx, "The request was interrupted."))
	}
	fmt.Fprintf(errorLog, "server error: %s %q: %v\n%s", r.Method, r.URL.Path, err, debug.Stack())
	return failure(500, i18n.T(ctx, "Server error. The details are in the terminal."))
}

// cancellation tells whether an error is what a cancelled request leaves behind: the cancellation itself, or the
// answer of database/sql and SQLite to work on a transaction that the cancellation has rolled back.
func cancellation(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, sql.ErrTxDone) {
		return true
	}
	var coded interface{ Code() int }
	if errors.As(err, &coded) && coded.Code() == sqliteInterrupt {
		return true
	}
	return strings.Contains(err.Error(), "sql: Rows are closed") // database/sql has no name for this one
}

// sqliteInterrupt is SQLITE_INTERRUPT: the statement was stopped because its context ended.
const sqliteInterrupt = 9

// local refuses requests that do not come from this machine's own address and port when auth is disabled.
// When authentication is enabled (or TENETMAP_PUBLIC_URL / TENETMAP_ALLOWED_ORIGINS is configured),
// remote hosts are allowed and browser Origin headers are checked against allowed origins.
func (s *Server) local(ctx context.Context, r *http.Request) {
	if s.authEnabled() {
		if origin := r.Header.Get("Origin"); origin != "" && !s.validOrigin(r) {
			panic(denied{i18n.T(ctx, "Invalid request origin.")})
		}
		return
	}
	hosts := map[string]bool{fmt.Sprintf("127.0.0.1:%d", s.Port): true, fmt.Sprintf("localhost:%d", s.Port): true}
	origin, hasOrigin := r.Header["Origin"]
	if !hosts[r.Host] || hasOrigin && !hosts[strings.TrimPrefix(origin[0], "http://")] ||
		hasOrigin && !strings.HasPrefix(origin[0], "http://") {
		panic(denied{i18n.T(ctx, "The server accepts only local requests.")})
	}
}

func notFound(err error) bool { return apperr.Is(err, apperr.NotFound) }

// owner is the request has no Authorization header (in local no-auth mode) or is an authenticated browser/API user.
func owner(r *http.Request) bool { return r.Header.Get("Authorization") == "" }

func isPublicAssetPath(path string) bool {
	if path == "/healthz" || path == "/install.sh" || strings.HasPrefix(path, "/locales/") || strings.HasPrefix(path, "/chunks/") || download.MatchString(path) {
		return true
	}
	_, ok := assets[path]
	return ok
}

func (s *Server) route(ctx context.Context, r *http.Request, post bool) (*answer, error) {
	s.local(ctx, r)
	path := r.URL.Path
	q := parseQuery(r.URL.RawQuery)
	if a, err := s.routeAuth(ctx, r, path, q); a != nil || err != nil {
		return a, err
	}
	if strings.HasPrefix(path, "/.well-known/") || path == "/register" || path == "/authorize" || path == "/token" {
		// After a 401 MCP clients look for OAuth. Name the agent token instead of a misleading 403.
		return failure(404, i18n.T(ctx, "Tenetmap does not support OAuth. An MCP client connects with an agent token in "+
			"the Authorization header: run tenetmap connect in the repository or issue a token in the Members view.")), nil
	}
	if path == "/mcp" {
		if r.Method == http.MethodPut {
			return unsupported(r.Method), nil
		}
		return s.mcp(ctx, r, post)
	}
	// When auth is enabled, authenticate all non-public /api/* routes (except /api/connection and /api/hook/* which handle agent auth).
	if s.authEnabled() && !isPublicAssetPath(path) && path != "/api/connection" && !strings.HasPrefix(path, "/api/hook/") {
		principal, err := s.Auth.AuthenticateRequest(ctx, r)
		if err != nil {
			return nil, err
		}
		if principal == nil {
			return failure(401, i18n.T(ctx, "Authentication is required."), [2]string{"WWW-Authenticate", "Bearer"}), nil
		}
		ctx = auth.WithPrincipal(ctx, principal)
	}
	if m := unitsPath.FindStringSubmatch(path); m != nil {
		return s.units(ctx, r, m[1], q)
	}
	if m := unitsMigratePath.FindStringSubmatch(path); m != nil {
		return s.migrateUnits(ctx, r, m[1])
	}
	if m := unitsChangePath.FindStringSubmatch(path); m != nil {
		return s.changeUnits(ctx, r, m[1])
	}
	if m := unitsHistoryPath.FindStringSubmatch(path); m != nil {
		if r.Method != http.MethodGet {
			return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "GET"}), nil
		}
		if err := s.checkProjectAccess(ctx, m[1], false); err != nil {
			return nil, err
		}
		return answerOf(store.UnitHistory(ctx, m[1], q.must("address")))
	}
	if m := projectHistoryPath.FindStringSubmatch(path); m != nil {
		if r.Method != http.MethodGet {
			return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "GET"}), nil
		}
		if err := s.checkProjectAccess(ctx, m[1], false); err != nil {
			return nil, err
		}
		var detail int64
		if v, ok := q.get("revision"); ok {
			detail, _ = strconv.ParseInt(v, 10, 64)
		}
		return answerOf(store.ProjectHistory(ctx, m[1], detail))
	}
	if m := unitsLogicPath.FindStringSubmatch(path); m != nil {
		if r.Method != http.MethodGet {
			return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "GET"}), nil
		}
		if err := s.checkProjectAccess(ctx, m[1], false); err != nil {
			return nil, err
		}
		req := logicrepo.ViewRequest{ProjectID: m[1], Source: "plan"}
		req.Scenario, _ = q.get("scenario")
		if v, ok := q.get("source"); ok {
			req.Source = v
		}
		if v, ok := q.get("task"); ok && v != "" {
			req.Task = v
		}
		if v, ok := q.get("draft"); ok && v != "" {
			req.Draft = v
		}
		if v, ok := q.get("tasks"); ok && v != "" {
			for _, id := range strings.Split(v, ",") {
				if id = strings.TrimSpace(id); id != "" {
					req.Tasks = append(req.Tasks, id)
				}
			}
		}
		if v, ok := q.get("version"); ok && v != "" {
			n, _ := strconv.ParseInt(v, 10, 64) // not a number: version 0, which no draft has
			req.Version = n
		}
		return answerOf(logicrepo.View(ctx, req))
	}
	if m := unitsDraftsPath.FindStringSubmatch(path); m != nil {
		if r.Method != http.MethodGet {
			return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "GET"}), nil
		}
		if err := s.checkProjectAccess(ctx, m[1], false); err != nil {
			return nil, err
		}
		return answerOf(store.UnitsDrafts(ctx, m[1]))
	}
	if r.Method == http.MethodPut { // as before the model of services took PUT
		return unsupported(r.Method), nil
	}
	if !post {
		return s.get(ctx, r, path, q)
	}
	limit := int64(4_000_000)
	if path == "/api/project/import" {
		limit = transfer.MaxBytes
	}
	value, err := body(ctx, r, limit)
	if err != nil {
		return nil, err
	}
	d, ok := value.(jsonval.Dict)
	if !ok {
		return nil, apperr.Invalidf(i18n.T(ctx, "Expected a JSON object."))
	}
	if path == "/api/hook/session-start" || path == "/api/hook/prompt" || path == "/api/hook/stop" {
		return s.hook(ctx, r, path, q, d)
	}
	if s.authEnabled() {
		p := auth.FromContext(ctx)
		if p == nil {
			return failure(401, i18n.T(ctx, "Authentication is required."), [2]string{"WWW-Authenticate", "Bearer"}), nil
		}
		if p.AuthType == "cookie" && !s.validOrigin(r) {
			return nil, denied{i18n.T(ctx, "Invalid request origin.")}
		}
		if p.IsAgent && !p.HasScope("api") {
			return nil, denied{i18n.T(ctx, "This API key does not include API write access.")}
		}
	} else {
		// The loopback UI belongs to the local user. Browser writes must originate from that UI. MCP credentials
		// authorize only /mcp.
		if !owner(r) || r.Header.Get("Origin") != "http://"+r.Host {
			return nil, denied{i18n.T(ctx, "This operation is available from the local app.")}
		}
	}
	return s.post(ctx, path, q, d)
}

// unitsPath is the address of a project's model of services: GET reads it, PUT replaces it.
var unitsPath = regexp.MustCompile(`^/api/projects/([A-Za-z0-9_.-]+)/units$`)

// unitsLogicPath is the logic of one scenario from a source (?scenario=&source=plan|main|task|draft&task=&draft=
// &version=), with the logic it is compared with: the view Logic with its differences (TEN-72).
var unitsLogicPath = regexp.MustCompile(`^/api/projects/([A-Za-z0-9_.-]+)/units/logic$`)

// unitsDraftsPath lists the open drafts of the map that change the System.
var unitsDraftsPath = regexp.MustCompile(`^/api/projects/([A-Za-z0-9_.-]+)/units/drafts$`)

// unitsMigratePath moves a project into the System (POST, from the local map interface only).
var unitsMigratePath = regexp.MustCompile(`^/api/projects/([A-Za-z0-9_.-]+)/units/migrate$`)

// migrateUnits moves a project into the System: {links: {map element: [System addresses]}, approve, reason,
// units (optional, else the project's model)}. See team.MigrateToSystem.
func (s *Server) checkBrowserWrite(ctx context.Context, r *http.Request, project string) error {
	if s.authEnabled() {
		p := auth.FromContext(ctx)
		if p == nil {
			return apperr.Forbiddenf(i18n.T(ctx, "Authentication is required."))
		}
		if p.AuthType == "cookie" && !s.validOrigin(r) {
			return denied{i18n.T(ctx, "Invalid request origin.")}
		}
		if p.IsAgent && !p.HasScope("api") {
			return denied{i18n.T(ctx, "This API key does not include API write access.")}
		}
		return s.checkProjectAccess(ctx, project, true)
	}
	if !owner(r) || r.Header.Get("Origin") != "http://"+r.Host {
		return denied{i18n.T(ctx, "This operation is available from the local app.")}
	}
	return nil
}

// personOnly refuses a decision that belongs to a person when the request comes with an agent's credentials: an
// agent's API key, a token of an agent connection or an agent's JWT (TEN-89). It matters only with logging in on;
// without it the API takes writes only from the local browser and there is no principal. refusal is the translated
// message of the 403.
func personOnly(ctx context.Context, refusal string) error {
	if p := auth.FromContext(ctx); p != nil && p.IsAgent {
		return denied{refusal}
	}
	return nil
}

func (s *Server) migrateUnits(ctx context.Context, r *http.Request, project string) (*answer, error) {
	if r.Method != http.MethodPost {
		return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "POST"}), nil
	}
	if err := s.checkBrowserWrite(ctx, r, project); err != nil {
		return nil, err
	}
	value, err := body(ctx, r, store.UnitsMaxBytes+500_000)
	if err != nil {
		return nil, err
	}
	d, ok := value.(jsonval.Dict)
	if !ok {
		return nil, apperr.Invalidf(i18n.T(ctx, "Expected a JSON object."))
	}
	links := map[string][]string{}
	if l, ok := d.Value("links").(jsonval.Dict); ok {
		for _, key := range l.Keys() {
			links[key] = store.StrList(l.Value(key))
		}
	}
	reason := d.Value("reason")
	if !jsonval.Truthy(reason) {
		reason = "System"
	}
	if jsonval.Truthy(d.Value("approve")) {
		if err := personOnly(ctx, i18n.T(ctx, "Only a person approves a draft.")); err != nil {
			return nil, err
		}
	}
	return answerOf(team.MigrateToSystem(ctx, project, d.Value("units"), links, ownerName(ctx), reason,
		jsonval.Truthy(d.Value("approve"))))
}

// unitsChangePath takes a change of single elements of the System (POST, from the local map interface only).
var unitsChangePath = regexp.MustCompile(`^/api/projects/([A-Za-z0-9_.-]+)/units/change$`)

// changeUnits is the owner's own hand in the System: the form of an element in the System view sends the operations
// the tool propose_unit_change takes from an agent ({expected_revision, operations, reason[, proposal_id,
// expected_version]}), and the answer is the tool's. The change is a draft of the map, which the view opens for a
// decision; nothing is approved here.
func (s *Server) changeUnits(ctx context.Context, r *http.Request, project string) (*answer, error) {
	if r.Method != http.MethodPost {
		return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "POST"}), nil
	}
	if err := s.checkBrowserWrite(ctx, r, project); err != nil {
		return nil, err
	}
	value, err := body(ctx, r, store.UnitsMaxBytes+500_000)
	if err != nil {
		return nil, err
	}
	d, ok := value.(jsonval.Dict)
	if !ok {
		return nil, apperr.Invalidf(i18n.T(ctx, "Expected a JSON object."))
	}
	return answerOf(store.ProposeUnitChange(ctx, project, ownerName(ctx), store.UnitChange{
		Operations: d.Value("operations"), Reason: d.Value("reason"), Expected: d.Value("expected_revision"),
		ProposalID: d.Value("proposal_id"), ExpectedVersion: d.Value("expected_version"), UI: true,
		TaskID: d.Value("task_id"), NeedTask: true, Title: d.Value("title")}))
}

// projectHistoryPath is the list of approved drafts of a project (?revision=<n> adds the differences of one).
var projectHistoryPath = regexp.MustCompile(`^/api/projects/([A-Za-z0-9_.-]+)/history$`)

// unitsHistoryPath is the history of one element of the System (?address=<address>).
var unitsHistoryPath = regexp.MustCompile(`^/api/projects/([A-Za-z0-9_.-]+)/units/history$`)

// units reads or replaces the model of services of a project (see store/units.go). Reading is open to this
// machine like /api/rules; replacing it, like every other write of the API, only to the local map interface.
// Agents use get_units and put_units (a draft only) over MCP; here approve accepts the owner's new model at once.
// ?draft=<id>&version=<n> reads the model as that draft would leave it.
func (s *Server) units(ctx context.Context, r *http.Request, project string, q query) (*answer, error) {
	switch r.Method {
	case http.MethodGet:
		if err := s.checkProjectAccess(ctx, project, false); err != nil {
			return nil, err
		}
		if draft, ok := q.get("draft"); ok {
			// The model as a version of a draft would leave it (?draft=<id>&version=<n>), with its changes.
			var version any
			if v, ok := q.get("version"); ok {
				n, _ := strconv.ParseInt(v, 10, 64) // not a number: version 0, which no draft has
				version = n
			}
			return answerOf(store.UnitsDraft(ctx, project, draft, version))
		}
		return answerOf(store.Units(ctx, project))
	case http.MethodPut:
		if err := s.checkBrowserWrite(ctx, r, project); err != nil {
			return nil, err
		}
		value, err := body(ctx, r, store.UnitsMaxBytes+100_000)
		if err != nil {
			return nil, err
		}
		d, ok := value.(jsonval.Dict)
		if !ok {
			return nil, apperr.Invalidf(i18n.T(ctx, "Expected a JSON object."))
		}
		if jsonval.Truthy(d.Value("check_only")) {
			return answerOf(store.CheckUnits(ctx, project, d.Value("units")))
		}
		// An agent writes the System as a draft here; approving it at once is a person's decision, as over MCP (T-24).
		if jsonval.Truthy(d.Value("approve")) {
			if err := personOnly(ctx, i18n.T(ctx, "Only a person approves a draft.")); err != nil {
				return nil, err
			}
		}
		return answerOf(store.ProposeUnits(ctx, project, d.Value("units"), ownerName(ctx), d.Value("reason"),
			d.Value("expected_revision"), jsonval.Truthy(d.Value("approve")), store.ProposeArgs{TaskID: d.Value("task_id"), NeedTask: true, Title: d.Value("title")}))
	}
	return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "GET, PUT"}), nil
}

// body is the request's JSON.
func body(ctx context.Context, r *http.Request, limit int64) (any, error) {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		kind = "text/plain"
	}
	if kind != "application/json" {
		return nil, apperr.Invalidf(i18n.T(ctx, "The Content-Type must be application/json."))
	}
	if !(0 < r.ContentLength && r.ContentLength <= limit) {
		return nil, apperr.Invalidf(i18n.T(ctx, "Invalid size of the data."))
	}
	text, err := io.ReadAll(io.LimitReader(r.Body, r.ContentLength))
	if err != nil {
		return nil, err
	}
	value, err := ojson.LoadsPy(text)
	if err != nil {
		return nil, apperr.Invalidf(err.Error())
	}
	return value, nil
}

// @logic fn Server.mcp start=podjecie,model,szkic
func (s *Server) mcp(ctx context.Context, r *http.Request, post bool) (*answer, error) {
	// @logic from agent "POST /mcp claim_task" s=1 only=podjecie
	// @logic from agent "POST /mcp put_units" s=1,10 only=model
	// @logic from agent "POST /mcp propose_map_change" s=1 only=szkic
	if !post { // @logic ignore: 405 for a GET
		return raw(405, nil, "application/json", [2]string{"Allow", "POST"}), nil
	}
	authHdr := r.Header.Get("Authorization")
	var (
		member    jsonval.Dict
		principal *auth.Principal
		actorName string
		scope     string
	)
	// @logic act "Token z nagłówka Authorization" s=1 only=podjecie,szkic
	if strings.HasPrefix(authHdr, "Bearer ") {
		rawTok := strings.TrimSpace(authHdr[7:])
		// 1. Check Agent API key (tm_ak_...) or OAuth2/JWT token when Auth service is initialized.
		if s.Auth != nil && (strings.HasPrefix(rawTok, auth.APIKeyPrefix) || s.authEnabled()) { // @logic ignore: optional multi-mode auth
			var err error
			principal, err = s.Auth.AuthenticateRequest(ctx, r)
			if err != nil {
				return nil, err
			}
		}
		if principal != nil { // @logic ignore: auth principal resolved
			actorName = principal.Name
			scope = principal.ProjectScope
		} else {
			// 2. Fallback to legacy member bearer token (team.Authenticate).
			var err error
			// @logic call "Uwierzytelnij agenta" -> Authenticate s=2 only=podjecie,szkic
			if member, err = team.Authenticate(ctx, rawTok); err != nil {
				return nil, err
			}
			if member != nil { // @logic ignore: legacy agent member resolved
				actorName = jsonval.Str(member.Value("name"))
				scope, _ = member.Value("project_id").(string)
				if s.authEnabled() { // @logic ignore: wrap legacy agent principal when auth enabled
					principal = &auth.Principal{
						Name:         actorName,
						TenantID:     auth.DefaultTenantID,
						TenantRole:   auth.RoleWrite,
						ProjectScope: scope,
						AuthType:     "legacy_agent",
						Provider:     "api_key",
						IsAgent:      true,
						Scopes:       []string{"mcp", "hooks"},
					}
				}
			}
		}
	}
	// @logic if "jest aktywne połączenie?" then=nie else=tak v="Odwołany token" only=podjecie
	if actorName == "" {
		// @logic end err "401 An agent token is required" s=15,16
		return failure(401, i18n.T(ctx, "An agent token is required."), [2]string{"WWW-Authenticate", "Bearer"}), nil
	}
	message, err := body(ctx, r, 4_000_000)
	if err != nil { // @logic ignore: a body that is no JSON gets 400 Parse error
		if apperr.Is(err, apperr.Invalid) { // @logic ignore
			return data(400, jsonval.NewDict("jsonrpc", "2.0", "id", nil,
				"error", jsonval.NewDict("code", int64(-32700), "message", "Parse error"))), nil
		}
		return nil, err
	}
	if principal != nil { // @logic ignore: enforce RBAC scope for authenticated MCP principal
		ctx = auth.WithPrincipal(ctx, principal)
		if err := s.checkMCPToolAccess(ctx, principal, message); err != nil {
			return nil, err
		}
	}
	// The version check is in HandleHTTP: an unknown version gets the JSON-RPC error of 2026-07-28.
	// @logic call "JSON-RPC tools/call" -> HandleHTTP into=callTool s=6 only=podjecie
	// @logic call "callTool(put_units)" -> HandleHTTP into=callTool s=2,11 only=model
	// @logic call "callTool(propose_map_change)" -> HandleHTTP into=callTool s=3 only=szkic
	code, reply, err := mcp.HandleHTTP(ctx, message, r.Header, actorName, s.Origin, scope)
	if err != nil {
		return nil, err
	}
	if reply == nil { // @logic ignore: a notification has no answer
		return raw(code, nil, "application/json"), nil
	}
	return data(code, reply), nil
}

var assets = map[string]string{
	"/":                 "index.html",
	"/app.js":           "app.js",
	"/style.css":        "style.css",
	"/app.css":          "app.css",
	"/mark.svg":         "mark.svg",
	"/app.js.LEGAL.txt": "app.js.LEGAL.txt",
}

var assetTypes = map[string]string{".html": "text/html", ".js": "text/javascript", ".css": "text/css",
	".svg": "image/svg+xml", ".txt": "text/plain"}

func (s *Server) get(ctx context.Context, r *http.Request, path string, q query) (*answer, error) {
	ownerOnly := func(message string) *answer {
		if s.authEnabled() {
			p := auth.FromContext(ctx)
			if p == nil {
				return failure(401, i18n.T(ctx, "Authentication is required."))
			}
			if !p.CanRead("") && len(p.ProjectRoles) == 0 {
				return failure(403, i18n.T(ctx, message))
			}
			return nil
		}
		if owner(r) {
			return nil
		}
		return failure(403, i18n.T(ctx, message))
	}
	switch path {
	case "/healthz":
		return data(200, jsonval.NewDict("status", "ok")), nil
	case "/api/hook/status":
		project := q.must("project")
		if err := s.checkProjectAccess(ctx, project, false); err != nil {
			return nil, err
		}
		sessions, err := hooks.Sessions(ctx, project, 20)
		if err != nil {
			return nil, err
		}
		return data(200, jsonval.NewDict("project_id", project, "sessions", sessions)), nil
	case "/api/connection":
		// Which agent connection a token belongs to, for `tenetmap doctor`. Unlike /mcp it does not mark the
		// connection as in use.
		authHdr := r.Header.Get("Authorization")
		if strings.HasPrefix(authHdr, "Bearer ") {
			rawTok := strings.TrimSpace(authHdr[7:])
			if s.Auth != nil && strings.HasPrefix(rawTok, auth.APIKeyPrefix) {
				p, err := s.Auth.AuthenticateAPIKey(ctx, rawTok, auth.ClientIP(r), false)
				if err != nil {
					return nil, err
				}
				if p != nil {
					var proj any
					if p.ProjectScope != "" {
						proj = p.ProjectScope
					}
					return data(200, jsonval.NewDict("id", p.APIKeyID, "name", p.Name, "project_id", proj,
						"tenant_id", p.TenantID, "role", string(p.TenantRole), "auth_type", "api_key")), nil
				}
			}
			member, err := team.Connection(ctx, rawTok)
			if err != nil {
				return nil, err
			}
			if member != nil {
				return data(200, member), nil
			}
		}
		return failure(401, i18n.T(ctx, "The token does not belong to an active agent connection.")), nil
	}
	if strings.HasPrefix(path, "/locales/") && strings.HasSuffix(path, ".json") {
		if text, ok := i18n.Raw[path[len("/locales/"):len(path)-len(".json")]]; ok && path != "/locales/en.json" {
			catalog, err := ojson.LoadsPy(text)
			if err != nil {
				return nil, err
			}
			return data(200, catalog), nil
		}
	}
	if m := download.FindStringSubmatch(path); m != nil {
		return s.program(ctx, m[1])
	}
	switch path {
	case "/install.sh":
		return s.install(), nil
	case "/api/state":
		return s.state(ctx, r, q)
	case "/api/rules":
		return s.rules(ctx, q)
	case "/api/check":
		return s.check(ctx, q)
	case "/api/agents":
		if a := ownerOnly("Only the owner sees the state of agent access."); a != nil {
			return a, nil
		}
		return data(200, agents.Status(ctx)), nil
	case "/api/assistant/conversation":
		if a := ownerOnly("Only the owner sees conversations with the assistant."); a != nil {
			return a, nil
		}
		view, err := agents.ConversationView(ctx, q.opt("id"))
		return answerOf(view, err)
	case "/api/assistant/history":
		if a := ownerOnly("Only the owner sees the history of the assistant."); a != nil {
			return a, nil
		}
		var limit any = int64(50)
		if v, ok := q.get("limit"); ok {
			limit = v
		}
		history, err := agents.History(ctx, limit, nil)
		return answerOf(history, err)
	case "/api/assistant":
		if a := ownerOnly("Only the owner sees conversations with the assistant."); a != nil {
			return a, nil
		}
		var after any = int64(0)
		if v, ok := q.get("after"); ok {
			after = v
		}
		view, err := agents.RunView(ctx, q.opt("id"), after)
		return answerOf(view, err)
	case "/api/agents/login":
		if a := ownerOnly("Only the owner sees the state of agent access."); a != nil {
			return a, nil
		}
		return data(200, agents.LoginState(ctx)), nil
	case "/api/inbox":
		// What waits for the owner in every project, for the "Waiting for you" list in the menu.
		if a := ownerOnly("Only the owner sees what waits for the owner."); a != nil {
			return a, nil
		}
		name := ownerName(ctx)
		waiting, err := inbox.Waiting(ctx, name)
		if err == nil && s.authEnabled() && waiting != nil {
			p := auth.FromContext(ctx)
			if items, ok := waiting.Value("items").([]any); ok {
				waiting.Set("items", s.filterProjectsList(ctx, p, items))
			}
			if counts, ok := waiting.Value("counts").(jsonval.Dict); ok {
				for _, k := range counts.Keys() {
					if !s.Auth.ProjectBelongsToActiveTenant(ctx, p, k) {
						counts.Delete(k)
					}
				}
			}
		}
		return answerOf(waiting, err)
	case "/api/inbox/task":
		// What happened in a task, newest first, for its entry in the inbox (TEN-72): ?project=ID&task=ID.
		if a := ownerOnly("Only the owner sees what waits for the owner."); a != nil {
			return a, nil
		}
		pid := q.must("project")
		if err := s.checkProjectAccess(ctx, pid, false); err != nil {
			return nil, err
		}
		task := q.must("task")
		timeline, err := inbox.TaskTimeline(ctx, pid, task)
		return answerOf(jsonval.NewDict("project_id", pid, "task_id", task, "timeline", timeline), err)
	case "/api/work":
		// Tasks across every project, for the owner's own list: ?assignee=me|NAME, ?created_by=NAME, ?open=1.
		if a := ownerOnly("Only the owner sees the work across projects."); a != nil {
			return a, nil
		}
		assignee, _ := q.get("assignee")
		if assignee == "me" {
			assignee = ownerName(ctx)
		}
		createdBy, _ := q.get("created_by")
		open, _ := q.get("open")
		work, err := team.Work(ctx, assignee, createdBy, open == "1")
		if err == nil && s.authEnabled() && work != nil {
			p := auth.FromContext(ctx)
			if items, ok := work.Value("tasks").([]any); ok {
				work.Set("tasks", s.filterProjectsList(ctx, p, items))
			}
		}
		return answerOf(work, err)
	case "/api/projects":
		// The workspace list for the Projects page: each project with its tasks by status, its plan and what waits for
		// the owner in it.
		if a := ownerOnly("Only the owner sees the list of projects."); a != nil {
			return a, nil
		}
		list, err := inbox.Projects(ctx)
		if err == nil && s.authEnabled() && list != nil {
			p := auth.FromContext(ctx)
			if items, ok := list.Value("projects").([]any); ok {
				list.Set("projects", s.filterProjectsList(ctx, p, items))
			}
		}
		return answerOf(list, err)
	case "/api/project/settings":
		// Repositories and other settings of a project, edited on its settings page.
		if a := ownerOnly("Only the owner sees the settings of a project."); a != nil {
			return a, nil
		}
		pid := q.must("project")
		if err := s.checkProjectAccess(ctx, pid, false); err != nil {
			return nil, err
		}
		view, err := settings.View(ctx, pid)
		return answerOrNotFound(view, err)
	case "/api/logic/runs":
		// The generations of the logic from the code (logic_generate): ?project=ID, optionally &task=ID.
		pid := q.must("project")
		if err := s.checkProjectAccess(ctx, pid, false); err != nil {
			return nil, err
		}
		task, _ := q.get("task")
		var taskID any
		if task != "" {
			taskID = task
		}
		runs, err := logicrepo.Runs(ctx, pid, taskID, 20)
		return answerOf(jsonval.NewDict("project_id", pid, "runs", runs), err)
	case "/api/github":
		// How the project reads its repositories on GitHub: whether a token is set, and what each repository last
		// answered. Never the token.
		if a := ownerOnly("Only the owner sees the settings of a project."); a != nil {
			return a, nil
		}
		pid := q.must("project")
		if err := s.checkProjectAccess(ctx, pid, false); err != nil {
			return nil, err
		}
		view, err := pulls.View(ctx, pid)
		return answerOrNotFound(view, err)
	case "/api/project/export":
		// A whole project with drafts and history, for `tenetmap export`. Agents read the map over MCP.
		if a := ownerOnly("Only the owner can export a project."); a != nil {
			return a, nil
		}
		pid := q.must("project")
		if err := s.checkProjectAccess(ctx, pid, false); err != nil {
			return nil, err
		}
		document, err := transfer.Export(ctx, pid)
		if notFound(err) {
			return failure(404, err.Error()), nil
		}
		if err != nil {
			return nil, err
		}
		project := document.Value("project").(jsonval.Dict)
		disposition := fmt.Sprintf(`attachment; filename="%s-r%s.json"`, jsonval.Str(project.Value("id")),
			jsonval.Str(project.Value("revision")))
		return data(200, document, [2]string{"Content-Disposition", disposition}), nil
	case "/api/project/export/files", "/api/project/export/zip":
		// The export for a repository (docs/export): Markdown and project.json, for `tenetmap export --md` as JSON
		// and for the Export button as a zip.
		if a := ownerOnly("Only the owner can export a project."); a != nil {
			return a, nil
		}
		project := q.must("project")
		if err := s.checkProjectAccess(ctx, project, false); err != nil {
			return nil, err
		}
		contents, err := repoexport.Files(ctx, project)
		if notFound(err) {
			return failure(404, err.Error()), nil
		}
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(path, "/files") {
			return data(200, jsonval.NewDict("project_id", project, "directory", repoexport.Directory, "files", contents)), nil
		}
		zipped, err := repoexport.ZipBytes(contents, "")
		if err != nil {
			return nil, err
		}
		return raw(200, zipped, "application/zip",
			[2]string{"Content-Disposition", fmt.Sprintf(`attachment; filename="%s-export.zip"`, project)}), nil
	case "/api/proposal":
		proposal, err := store.Proposal(ctx, q.must("id"), nil, true)
		if err == nil && s.authEnabled() && proposal != nil {
			if pid := jsonval.Str(proposal.Value("project_id")); pid != "" {
				if pErr := s.checkProjectAccess(ctx, pid, false); pErr != nil {
					return nil, pErr
				}
			}
		}
		return answerOf(proposal, err)
	}
	if strings.HasPrefix(path, "/api/atlas/") {
		if a := ownerOnly("Only the owner can browse the code index and artifacts."); a != nil {
			return a, nil
		}
		if pid, ok := q.get("project"); ok && pid != "" {
			if err := s.checkProjectAccess(ctx, pid, false); err != nil {
				return nil, err
			}
		}
		return s.atlasGet(ctx, path, q)
	}
	if file, ok := assets[path]; ok {
		return s.staticAnswer(r, file, revalidate)
	}
	// The parts of the app that load on demand (Mermaid, the file icons): web/chunks/ as the build wrote it.
	if name, ok := strings.CutPrefix(path, "/chunks/"); ok {
		if a, err := s.chunkAnswer(r, name); a != nil || err != nil {
			return a, err
		}
	}
	return failure(404, i18n.T(ctx, "Resource not found.")), nil
}

func answerOf(value jsonval.Dict, err error) (*answer, error) {
	if err != nil {
		return nil, err
	}
	return data(200, value), nil
}

func answerOrNotFound(value jsonval.Dict, err error) (*answer, error) {
	if notFound(err) {
		return failure(404, err.Error()), nil
	}
	return answerOf(value, err)
}

// @logic fn Server.state start=szkic:2 partial
func (s *Server) state(ctx context.Context, r *http.Request, q query) (*answer, error) {
	// @logic from web/app "GET /api/state (odpytywanie)" s=11 only=szkic
	// Without a project the answer lists the projects and holds none; the app then opens the first of them.
	project, _ := q.get("project")
	since, hasSince := q.get("since")
	if s.authEnabled() && project != "" {
		if err := s.checkProjectAccess(ctx, project, false); err != nil {
			// If the requested project belongs to another tenant or is unauthorized, do not leak it;
			// clear requested project so the UI cleanly selects an accessible project of the active tenant.
			project = ""
			hasSince = false
		}
	}
	snapshot, err := store.UISnapshot(ctx, project, since, hasSince)
	if err != nil {
		return nil, err
	}
	if !jsonval.Truthy(snapshot.Value("unchanged")) {
		members, err := team.Members(ctx)
		if err != nil {
			return nil, err
		}
		me := ownerName(ctx)
		snapshot.Set("members", members)
		snapshot.Set("me", me)
		if s.authEnabled() {
			p := auth.FromContext(ctx)
			if list, ok := snapshot.Value("projects").([]any); ok {
				snapshot.Set("projects", s.filterProjectsList(ctx, p, list))
			}
			if list, ok := snapshot.Value("proposals").([]any); ok {
				snapshot.Set("proposals", s.filterProjectsList(ctx, p, list))
			}
		}
		if p, ok := snapshot.Value("project").(jsonval.Dict); ok && p != nil {
			summary, err := pulls.Summary(ctx, jsonval.Str(p.Value("id")), p.List("tasks"))
			if err != nil {
				return nil, err
			}
			snapshot.Set("pulls", summary)
		}
	}
	providers := []any{"Local demo"}
	for _, name := range []string{"Codex", "Claude"} {
		if agents.Which(strings.ToLower(name)) != "" {
			providers = append(providers, name)
		}
	}
	if s.authEnabled() {
		p := auth.FromContext(ctx)
		snapshot.Set("reviewer", p != nil && p.CanWrite(project))
	} else {
		snapshot.Set("reviewer", owner(r))
	}
	snapshot.Set("providers", providers)
	// @logic act "Szkic w Propozycjach i na pasku szkicu" s=12 only=szkic
	return data(200, snapshot), nil
}

func idList(q query) any {
	text, ok := q.get("ids")
	if !ok {
		return nil
	}
	ids := []any{}
	for _, x := range strings.Split(text, ",") {
		if x != "" {
			ids = append(ids, x)
		}
	}
	return ids
}

// rules are the read-only rules for agent hooks and shells:
// ?project=ID[&ids=a,b][&since=N][&q=text][&full=1][&format=md[&limit=chars]]
func (s *Server) rules(ctx context.Context, q query) (*answer, error) {
	pid := q.must("project")
	if err := s.checkProjectAccess(ctx, pid, false); err != nil {
		return nil, err
	}
	ids := idList(q)
	var since, text any
	if v, ok := q.get("since"); ok {
		since = pyInt(v)
	}
	if v, ok := q.get("q"); ok {
		text = v
	}
	full, _ := q.get("full")
	rules, err := store.ProjectRules(ctx, pid, store.RulesQuery{IDs: ids, SinceRevision: since, Query: text,
		Full: full == "1"})
	if err != nil {
		return nil, err
	}
	count, _ := jsonval.Int(rules.Value("count"))
	removed, _ := rules.Value("removed").([]any)
	headers := [][2]string{{"X-Tenetmap-Revision", jsonval.Str(rules.Value("revision"))},
		{"X-Tenetmap-Count", strconv.FormatInt(count+int64(len(removed)), 10)}}
	if format, _ := q.get("format"); format == "md" {
		limit := 0
		if v, ok := q.get("limit"); ok {
			limit = int(pyInt(v))
		}
		markdown := store.RulesMarkdown(ctx, rules, s.Origin, limit)
		return raw(200, []byte(markdown), "text/markdown; charset=utf-8", headers...), nil
	}
	return data(200, rules, headers...), nil
}

// check is the rules a planned change may touch, for agent hooks and shells:
// ?project=ID&text=planned change[&ids=a,b][&limit=N][&min_score=X][&min_terms=N][&format=md[&chars=N]]
func (s *Server) check(ctx context.Context, q query) (*answer, error) {
	pid := q.must("project")
	if err := s.checkProjectAccess(ctx, pid, false); err != nil {
		return nil, err
	}
	args := store.CheckArgs{ElementIDs: idList(q)}
	if v, ok := q.get("limit"); ok {
		args.Limit = pyInt(v)
	}
	if v, ok := q.get("min_score"); ok {
		args.MinScore = pyFloat(v)
	}
	if v, ok := q.get("min_terms"); ok {
		args.MinTerms = pyInt(v)
	}
	text, _ := q.get("text")
	found, err := store.CheckChange(ctx, pid, text, args)
	if err != nil {
		return nil, err
	}
	headers := [][2]string{{"X-Tenetmap-Revision", jsonval.Str(found.Value("revision"))},
		{"X-Tenetmap-Count", strconv.Itoa(len(found.List("rules")) + len(found.List("element_assumptions")))}}
	if format, _ := q.get("format"); format == "md" {
		chars := 0
		if v, ok := q.get("chars"); ok {
			chars = int(pyInt(v))
		}
		markdown := store.CheckMarkdown(ctx, found, s.Origin, chars)
		return raw(200, []byte(markdown), "text/markdown; charset=utf-8", headers...), nil
	}
	return data(200, found, headers...), nil
}

// hookMember is the agent connection of the hook's token (API key or legacy member token), or nil.
func (s *Server) hookMember(ctx context.Context, r *http.Request) (jsonval.Dict, *auth.Principal, error) {
	authHdr := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHdr, "Bearer ") {
		return nil, nil, nil
	}
	rawTok := strings.TrimSpace(authHdr[7:])
	if s.Auth != nil && (strings.HasPrefix(rawTok, auth.APIKeyPrefix) || s.authEnabled()) {
		p, err := s.Auth.AuthenticateRequest(ctx, r)
		if err != nil {
			return nil, nil, err
		}
		if p != nil {
			var proj any
			if p.ProjectScope != "" {
				proj = p.ProjectScope
			}
			return jsonval.NewDict("id", p.APIKeyID, "name", p.Name, "project_id", proj), p, nil
		}
	}
	m, err := team.Authenticate(ctx, rawTok)
	return m, nil, err
}

// hook answers the session hooks of Claude Code and Codex: the body is the hook's own JSON, the reply its context.
// With the agent's token (tenetmap connect sends it) the reply also says what waits for that agent, so they come
// before the owner's check, which refuses a token; they only read and note sessions.
// @logic fn Server.hook start=szkic:4 partial
func (s *Server) hook(ctx context.Context, r *http.Request, path string, q query, d jsonval.Dict) (*answer, error) {
	// @logic from agent "Inny agent: POST /api/hook/prompt" s=23 only=szkic
	member, principal, err := s.hookMember(ctx, r)
	if err != nil {
		return nil, err
	}
	project := q.must("project")
	if s.authEnabled() {
		if principal == nil {
			if member == nil {
				return failure(401, i18n.T(ctx, "An agent token is required."), [2]string{"WWW-Authenticate", "Bearer"}), nil
			}
		} else {
			if !principal.HasScope("hooks") || !s.Auth.CanAccessProject(ctx, principal, project, false) {
				return nil, denied{i18n.T(ctx, "You do not have access to this project.")}
			}
		}
	} else {
		if r.Header.Get("Origin") != "http://"+r.Host || (!owner(r) && member == nil) {
			return nil, denied{i18n.T(ctx, "This operation is available from the local app.")}
		}
	}
	client, _ := q.get("client")
	var text string
	switch {
	case strings.HasSuffix(path, "session-start"):
		text, err = hooks.SessionStart(ctx, project, d, client, s.Origin, member)
	case strings.HasSuffix(path, "stop"):
		text, err = hooks.Stop(ctx, project, d, client, member)
	default:
		// @logic act "Ostrzeżenie: założenia zmieniły się, pełna treść" s=24 only=szkic
		text, err = hooks.Prompt(ctx, project, d, client, s.Origin, q.opt("relevant"), member)
	}
	if err != nil {
		return nil, err
	}
	return raw(200, []byte(text), "text/plain; charset=utf-8"), nil
}

func projectOf(ctx context.Context, d jsonval.Dict) string {
	id, err := store.ID(ctx, field(d, "project_id"))
	if err != nil {
		panic(err)
	}
	return id
}

func ownerName(ctx context.Context) string {
	if p := auth.FromContext(ctx); p != nil && p.Name != "" {
		return p.Name
	}
	name, err := team.OwnerName(ctx)
	if err != nil {
		panic(err)
	}
	return name
}

// @logic fn Server.post start=szkic:3 partial
func (s *Server) post(ctx context.Context, path string, q query, d jsonval.Dict) (*answer, error) {
	// @logic from owner "Recenzja różnicy; Zatwierdź albo Poproś o poprawki" s=13,14,15,31,32 only=szkic
	if strings.HasPrefix(path, "/api/atlas/") {
		if pid := jsonval.Str(d.Value("project_id")); pid != "" {
			if err := s.checkWriteAccess(ctx, pid); err != nil {
				return nil, err
			}
		} else if pid := jsonval.Str(d.Value("projectId")); pid != "" {
			if err := s.checkWriteAccess(ctx, pid); err != nil {
				return nil, err
			}
		} else if err := s.checkWriteAccess(ctx, ""); err != nil {
			return nil, err
		}
		return s.atlasPost(ctx, path, d)
	}
	var result any
	var err error
	switch path {
	case "/api/decision":
		// Approving, asking for changes on or rejecting a draft is a person's decision, never an agent's (TEN-89).
		if err := personOnly(ctx, i18n.T(ctx, "Only a person decides on a draft.")); err != nil {
			return nil, err
		}
		if s.authEnabled() {
			if prop, pErr := store.Proposal(ctx, field(d, "id"), nil, false); pErr == nil && prop != nil {
				if err := s.checkWriteAccess(ctx, jsonval.Str(prop.Value("project_id"))); err != nil {
					return nil, err
				}
			} else if err := s.checkWriteAccess(ctx, ""); err != nil {
				return nil, err
			}
		}
		// @logic call "POST /api/decision" -> Decide s=16
		result, err = store.Decide(ctx, field(d, "id"), field(d, "version"), field(d, "action"), ownerName(ctx),
			getOr(d, "feedback", ""), d.Value("confirm_rules") == true)
	case "/api/propose":
		pid := jsonval.Str(d.Value("project_id"))
		isNewProject := jsonval.IntOr(d.Value("base_revision"), -1) == 0
		if s.authEnabled() {
			if isNewProject {
				if err := s.checkWriteAccess(ctx, ""); err != nil {
					return nil, err
				}
			} else {
				if err := s.checkWriteAccess(ctx, pid); err != nil {
					return nil, err
				}
			}
		}
		result, err = store.Propose(ctx, field(d, "project_id"), field(d, "base_revision"), field(d, "operations"),
			ownerName(ctx), field(d, "reason"), store.ProposeArgs{ProposalID: d.Value("proposal_id"),
				ExpectedVersion: d.Value("expected_version"), ProjectName: d.Value("project_name"), UI: true,
				TaskID: d.Value("task_id"), NeedTask: true, Title: d.Value("title")})
		if err == nil && isNewProject && s.Auth != nil {
			tid := auth.DefaultTenantID
			if p := auth.FromContext(ctx); p != nil && p.TenantID != "" {
				tid = p.TenantID
			}
			_ = s.Auth.EnsureProjectTenant(ctx, pid, tid)
		}
	case "/api/project/delete":
		if s.authEnabled() {
			if err := s.checkAdminAccess(ctx); err != nil {
				return nil, err
			}
			if err := s.checkProjectAccess(ctx, jsonval.Str(d.Value("project_id")), true); err != nil {
				return nil, err
			}
		}
		project := field(d, "project_id")
		result, err = store.DeleteProject(ctx, project, field(d, "expected_revision"), field(d, "confirmed_name"))
		if err == nil {
			id := jsonval.Str(project)
			if s.Auth != nil {
				_ = s.Auth.ForgetProject(ctx, id)
			}
			if err = settings.Forget(ctx, id); err == nil {
				err = pulls.Forget(ctx, id)
			}
			if err == nil {
				// The project is gone from the map already: Atlas knowledge it could not forget is only logged, since
				// nothing shows the knowledge of a project the map does not have.
				if atlasErr := atlas.ForgetProject(ctx, id); atlasErr != nil {
					fmt.Fprintf(os.Stderr, "atlas: could not forget project %s: %v\n", id, atlasErr)
				}
			}
		}
		if notFound(err) {
			return failure(404, err.Error()), nil
		}
	case "/api/project/import":
		if err := s.checkWriteAccess(ctx, ""); err != nil {
			return nil, err
		}
		// The body is a document from /api/project/export. ?as=ID imports a copy, ?dry_run=1 only checks it.
		dry, _ := q.get("dry_run")
		result, err = transfer.Import(ctx, d, q.opt("as"), q.opt("name"), dry == "1")
		if err == nil && dry != "1" && s.Auth != nil {
			if resDict, ok := result.(jsonval.Dict); ok {
				if importedID := jsonval.Str(resDict.Value("project_id")); importedID != "" {
					tid := auth.DefaultTenantID
					if p := auth.FromContext(ctx); p != nil && p.TenantID != "" {
						tid = p.TenantID
					}
					_ = s.Auth.EnsureProjectTenant(ctx, importedID, tid)
				}
			}
		}
	case "/api/project/export/repository":
		if s.authEnabled() {
			if err := s.checkWriteAccess(ctx, jsonval.Str(d.Value("project_id"))); err != nil {
				return nil, err
			}
		}
		// The Export button: docs/export in the project's repository on this machine, if the server has one.
		// First a preview of the files and their diffs; the save only with the fingerprint of that preview.
		if d.Value("preview") == true {
			result, err = repoexport.PreviewRepository(ctx, field(d, "project_id"), s.Root)
		} else {
			result, err = repoexport.SaveToRepositoryAsPreviewed(ctx, field(d, "project_id"), s.Root, jsonval.Str(getOr(d, "fingerprint", "")))
		}
	case "/api/task":
		if s.authEnabled() {
			if err := s.checkWriteAccess(ctx, jsonval.Str(d.Value("project_id"))); err != nil {
				return nil, err
			}
		}
		result, err = s.task(ctx, d)
	case "/api/project/meta":
		if s.authEnabled() {
			if err := s.checkWriteAccess(ctx, jsonval.Str(d.Value("project_id"))); err != nil {
				return nil, err
			}
		}
		result, err = projectMeta(ctx, d)
	case "/api/members":
		if err := s.checkAdminAccess(ctx); err != nil {
			return nil, err
		}
		result, err = s.members(ctx, d)
	case "/api/logic":
		// The logic of the scenarios from the code on GitHub, as logic_generate and logic_check: action generate
		// (a draft for the owner, or dry_run) or check, with task_id, or repo and ref.
		if s.authEnabled() {
			if err := s.checkWriteAccess(ctx, jsonval.Str(d.Value("project_id"))); err != nil {
				return nil, err
			}
		}
		action := getOr(d, "action", "generate")
		if action != "generate" && action != "check" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Unknown operation on the logic."))
		}
		result, err = logicrepo.Generate(ctx, logicrepo.Request{ProjectID: projectOf(ctx, d), TaskID: d.Value("task_id"),
			Repo: d.Value("repo"), Ref: d.Value("ref"), Include: d.Value("include"), DryRun: d.Value("dry_run") == true,
			Actor: ownerName(ctx)}, action == "check")
	case "/api/question":
		if s.authEnabled() {
			if err := s.checkWriteAccess(ctx, jsonval.Str(d.Value("project_id"))); err != nil {
				return nil, err
			}
		}
		result, err = question(ctx, d)
	case "/api/project/settings":
		if s.authEnabled() {
			if err := s.checkAdminAccess(ctx); err != nil {
				return nil, err
			}
			if err := s.checkProjectAccess(ctx, jsonval.Str(d.Value("project_id")), true); err != nil {
				return nil, err
			}
		}
		result, err = settings.Save(ctx, field(d, "project_id"), d)
		pulls.Wake() // a repository added to the list is read at once
	case "/api/github":
		if s.authEnabled() {
			if err := s.checkAdminAccess(ctx); err != nil {
				return nil, err
			}
			if err := s.checkProjectAccess(ctx, jsonval.Str(d.Value("project_id")), true); err != nil {
				return nil, err
			}
		}
		result, err = pulls.Configure(ctx, jsonval.Str(field(d, "project_id")), d)
		if notFound(err) {
			return failure(404, err.Error()), nil
		}
	case "/api/agents/login":
		if err := s.checkAdminAccess(ctx); err != nil {
			return nil, err
		}
		result, err = agents.StartLogin(ctx, d.Value("provider"))
	case "/api/agents/login/cancel":
		if err := s.checkAdminAccess(ctx); err != nil {
			return nil, err
		}
		result = agents.CancelLogin(ctx)
	case "/api/agents/logout":
		if err := s.checkAdminAccess(ctx); err != nil {
			return nil, err
		}
		result, err = agents.Logout(ctx, d.Value("provider"))
	case "/api/assistant", "/api/plan":
		if err := s.checkWriteAccess(ctx, jsonval.Str(d.Value("project_id"))); err != nil {
			return nil, err
		}
		provider, _ := d.Value("provider").(string)
		key, ok := Panel[provider]
		if !ok {
			return nil, apperr.Invalidf(i18n.T(ctx, "Unknown provider."))
		}
		token, terr := s.secret(key)
		if terr != nil {
			return nil, terr
		}
		if path == "/api/assistant" {
			result, err = agents.StartAssistant(ctx, d, s.Origin, token)
		} else {
			result, err = agents.Plan(ctx, d, s.Origin, token)
		}
	case "/api/assistant/cancel":
		if err := s.checkWriteAccess(ctx, ""); err != nil {
			return nil, err
		}
		result, err = agents.CancelAssistant(ctx, d.Value("id"))
	default:
		return failure(404, i18n.T(ctx, "Operation not found.")), nil
	}
	if err != nil {
		return nil, err
	}
	// @logic end ok "200: nowa rewizja" s=22
	return data(200, result), nil
}

// task is the owner's side of tasks: decisions on results, comments and the board's changes.
func (s *Server) task(ctx context.Context, d jsonval.Dict) (any, error) {
	action := d.Value("action")
	me := func() string { return ownerName(ctx) }
	switch action {
	case "review":
		return team.ReviewTask(ctx, projectOf(ctx, d), field(d, "task_id"), me(), field(d, "decision"),
			getOr(d, "feedback", ""), d.Value("expected_updated_at"))
	case "comment":
		return team.AddComment(ctx, projectOf(ctx, d), field(d, "task_id"), me(), field(d, "comment"), "comment", nil,
			d.Value("reply_to"))
	case "edit_comment":
		return team.EditComment(ctx, projectOf(ctx, d), field(d, "task_id"), field(d, "comment_id"), me(),
			field(d, "comment"))
	case "delete_comment":
		return team.DeleteComment(ctx, projectOf(ctx, d), field(d, "task_id"), field(d, "comment_id"), me())
	case "check":
		return team.CheckItem(ctx, projectOf(ctx, d), field(d, "task_id"), me(), field(d, "item_id"), d.Value("done"), true)
	case "add_checklist_items":
		return team.AddChecklistItems(ctx, projectOf(ctx, d), field(d, "task_id"), me(), field(d, "items"), true)
	case "board":
		return team.SetBoard(ctx, projectOf(ctx, d), me(), d.Value("wip"), d.Value("wip_per_owner"))
	case "restore":
		return team.RestoreTask(ctx, projectOf(ctx, d), field(d, "task_id"), me())
	// The owner's board: add, edit, move (to a column or a place in the order) and delete tasks.
	case "create":
		project := projectOf(ctx, d)
		values := ojson.NewObject()
		for _, key := range team.TaskEditFields {
			if v, ok := d.Get(key); ok && key != "label" && key != "anchors" {
				values.Set(key, v)
			}
		}
		// A new task may start in triage or backlog instead of todo; AddTask checks the status.
		if v, ok := d.Get("status"); ok {
			values.Set("status", v)
		}
		task, err := team.AddTask(ctx, project, me(), d.Value("label"), d.Value("anchors"), d.Value("before"), values)
		if err == nil && jsonval.Truthy(task.Value("pulls")) {
			err = pulls.Look(ctx, project, false)
		}
		return task, err
	case "accept_change", "reject_change":
		// A proposed change of a task waits for a person, often because its author may not edit the task (TEN-89).
		if err := personOnly(ctx, i18n.T(ctx, "Only a person decides on a proposed change of a task.")); err != nil {
			return nil, err
		}
		project := projectOf(ctx, d)
		task, err := team.DecideTaskChange(ctx, project, field(d, "task_id"), field(d, "proposal_id"), me(),
			action == "accept_change", getOr(d, "note", ""))
		if err == nil && action == "accept_change" && jsonval.Truthy(task.Value("pulls")) {
			err = pulls.Look(ctx, project, false)
		}
		return task, err
	case "edit":
		project := projectOf(ctx, d)
		task, err := team.EditTask(ctx, project, field(d, "task_id"), me(), d.Value("values"),
			d.Value("expected_updated_at"))
		if values, ok := d.Value("values").(jsonval.Dict); err == nil && ok && jsonval.Truthy(values.Value("pulls")) {
			err = pulls.Look(ctx, project, false) // a pinned pull request shows its state without a wait
		}
		return task, err
	case "move":
		// Canceling closes work that will not be done: a person's decision, as closing and deleting (t-cli-zadania).
		if d.Value("status") == "canceled" {
			if err := personOnly(ctx, i18n.T(ctx, "Only a person cancels a task.")); err != nil {
				return nil, err
			}
		}
		return team.MoveTask(ctx, projectOf(ctx, d), field(d, "task_id"), me(), d.Value("status"), d.Value("before"),
			getOr(d, "feedback", ""), d.Value("duplicate_of"), d.Value("expected_updated_at"))
	case "close":
		// Closing with the owner's own result is a person's decision: never an agent's key, even with API access.
		if err := personOnly(ctx, i18n.T(ctx, "Only a person closes a task with a result.")); err != nil {
			return nil, err
		}
		return team.CloseTask(ctx, projectOf(ctx, d), field(d, "task_id"), me(), getOr(d, "result", ""),
			d.Value("expected_updated_at"))
	case "delete":
		if err := personOnly(ctx, i18n.T(ctx, "Only a person deletes a task.")); err != nil {
			return nil, err
		}
		return team.DeleteTask(ctx, projectOf(ctx, d), field(d, "task_id"), me(), d.Value("expected_updated_at"))
	}
	return nil, apperr.Invalidf(i18n.T(ctx, "Unknown operation on a task."))
}

// projectMeta is the owner's changes to how a project works and is planned: its options (the task key, free tasks,
// triage, keeping iterations open), cycles, milestones, the about card, status updates and saved views. A save takes
// values; a delete takes the ID field named after what it deletes, e.g. cycle_id. cycle_complete takes cycle_id, and
// to and moves when given: an absent to (the next iteration) is not a null one (no iteration).
func projectMeta(ctx context.Context, d jsonval.Dict) (any, error) {
	values, _ := d.Value("values").(jsonval.Dict) // anything else is refused by the function it goes to
	switch d.Value("action") {
	case "options":
		return team.SetProjectOptions(ctx, projectOf(ctx, d), ownerName(ctx), values)
	case "cycle_save":
		return team.SaveCycle(ctx, projectOf(ctx, d), ownerName(ctx), values)
	case "cycle_complete":
		completion := jsonval.NewDict("cycle_id", d.Value("cycle_id"))
		for _, key := range []string{"to", "moves"} {
			if v, given := d.Get(key); given {
				completion.Set(key, v)
			}
		}
		return team.CompleteCycle(ctx, projectOf(ctx, d), ownerName(ctx), completion)
	case "cycle_delete":
		return team.DeleteCycle(ctx, projectOf(ctx, d), ownerName(ctx), d.Value("cycle_id"))
	case "milestone_save":
		return team.SaveMilestone(ctx, projectOf(ctx, d), ownerName(ctx), values)
	case "milestone_delete":
		return team.DeleteMilestone(ctx, projectOf(ctx, d), ownerName(ctx), d.Value("milestone_id"))
	case "about_save":
		return team.SaveAbout(ctx, projectOf(ctx, d), ownerName(ctx), values)
	case "update_post":
		return team.PostUpdate(ctx, projectOf(ctx, d), ownerName(ctx), store.Get(values, "health"),
			store.Get(values, "text"))
	case "update_delete":
		return team.DeleteUpdate(ctx, projectOf(ctx, d), ownerName(ctx), d.Value("update_id"))
	case "view_save":
		return team.SaveView(ctx, projectOf(ctx, d), ownerName(ctx), values)
	case "view_delete":
		return team.DeleteView(ctx, projectOf(ctx, d), ownerName(ctx), d.Value("view_id"))
	}
	return nil, apperr.Invalidf(i18n.T(ctx, "Unknown operation on a project."))
}

// question is the owner's answer to an agent's question, or a draft that adds the answer to the map as an assumption.
func question(ctx context.Context, d jsonval.Dict) (any, error) {
	switch action := d.Value("action"); action {
	case "answer", "dismiss":
		return team.AnswerQuestion(ctx, projectOf(ctx, d), field(d, "question_id"), ownerName(ctx), action,
			getOr(d, "text", ""))
	case "draft_rule":
		return team.DraftRule(ctx, projectOf(ctx, d), field(d, "question_id"), ownerName(ctx), field(d, "text"))
	}
	return nil, apperr.Invalidf(i18n.T(ctx, "Unknown operation on a question."))
}

// members are people and agent connections. A new token appears once, in this response only.
func (s *Server) members(ctx context.Context, d jsonval.Dict) (any, error) {
	withToken := func(member jsonval.Dict, token string, err error) (any, error) {
		if err != nil {
			return nil, err
		}
		var t any
		if token != "" {
			t = token
		}
		return jsonval.NewDict("member", member, "token", t), nil
	}
	switch d.Value("action") {
	case "owner":
		member, err := team.SetOwner(ctx, field(d, "name"))
		if err != nil {
			return nil, err
		}
		return jsonval.NewDict("member", member), nil
	case "add":
		return withToken(team.AddMember(ctx, field(d, "kind"), field(d, "name"), d.Value("guardian"),
			d.Value("environment"), d.Value("project_id")))
	case "token":
		member, token, err := team.IssueToken(ctx, field(d, "id"))
		if err == nil && jsonval.Truthy(member.Value("builtin")) {
			err = s.writeSecret(jsonval.Str(member.Value("id")), token)
		}
		return withToken(member, token, err)
	case "revoke":
		member, err := team.RevokeMember(ctx, field(d, "id"))
		if err != nil {
			return nil, err
		}
		return jsonval.NewDict("member", member), nil
	case "restore":
		member, err := team.RestoreMember(ctx, field(d, "id"))
		if err != nil {
			return nil, err
		}
		return jsonval.NewDict("member", member), nil
	}
	return nil, apperr.Invalidf(i18n.T(ctx, "Unknown operation on members."))
}
