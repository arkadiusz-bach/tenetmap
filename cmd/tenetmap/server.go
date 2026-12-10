package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// Failure is a problem the user can fix; printed without details of the program.
type Failure struct{ msg string }

func (f *Failure) Error() string { return f.msg }

func fail(msg string) error { return &Failure{msg} }

// connError is a failed connection to the server (urllib's URLError and OSError in the Python version).
type connError struct{ err error }

func (e *connError) Error() string { return e.err.Error() }

var plainURL = regexp.MustCompile(`^[A-Za-z0-9.:/_-]+$`)

type Server struct {
	url    string
	origin string
}

// The server is local; never send its traffic through a proxy.
var transport = &http.Transport{Proxy: nil}

func newServer(raw string) (*Server, error) {
	u := strings.TrimRight(raw, "/")
	parts, err := url.Parse(u)
	// The address goes into shell commands in the repository's hook files, so it stays plain.
	if err != nil || (parts.Scheme != "http" && parts.Scheme != "https") || parts.Host == "" || !plainURL.MatchString(u) {
		return nil, fail(tr("Invalid server address: {url}", P{"url": raw}))
	}
	return &Server{url: u, origin: parts.Scheme + "://" + parts.Host}, nil
}

// request returns the status and the parsed answer: a JSON value for JSON, otherwise text. An error
// answer becomes an object with only "error".
func (s *Server) request(path string, body any, headers map[string]string, timeout time.Duration) (int, any, error) {
	method := "GET"
	var reader io.Reader
	if body != nil {
		method = "POST"
		reader = strings.NewReader(ojson.DumpsASCII(body))
	}
	req, err := http.NewRequest(method, s.url+path, reader)
	if err != nil {
		return 0, nil, &connError{err}
	}
	req.Header.Set("Accept-Language", language) // server errors in the language of the messages
	req.Header.Set("User-Agent", "tenetmap-cli")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if apiKey := strings.TrimSpace(os.Getenv("TENETMAP_API_KEY")); apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Transport: transport, Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, &connError{err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, &connError{err}
	}
	if resp.StatusCode >= 400 {
		detail := ""
		if v, err := ojson.Loads(raw); err == nil {
			if o, ok := v.(*ojson.Object); ok {
				detail = pyStr(o.Value("error"))
				if o.Value("error") == nil || detail == "" || detail == "False" {
					detail = ""
				}
			}
		} else {
			detail = truncateRunes(strings.ToValidUTF8(string(raw), "�"), 200)
		}
		return resp.StatusCode, ojson.NewObject().Set("error", detail), nil
	}
	if len(raw) > 0 && strings.Contains(resp.Header.Get("Content-Type"), "json") {
		v, err := ojson.Loads(raw)
		if err != nil {
			return 0, nil, fail(tr("The server answered {status} to {path}: {detail}",
				P{"status": resp.StatusCode, "path": path, "detail": err.Error()}))
		}
		return resp.StatusCode, v, nil
	}
	return resp.StatusCode, strings.ToValidUTF8(string(raw), "�"), nil
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func detailOf(data any) any {
	if o, ok := data.(*ojson.Object); ok {
		return o.Value("error")
	}
	return data
}

func (s *Server) get(path string) (*ojson.Object, error) {
	status, data, err := s.request(path, nil, nil, 10*time.Second)
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, fail(tr("The server answered {status} to {path}: {detail}",
			P{"status": status, "path": path, "detail": detailOf(data)}))
	}
	o, _ := data.(*ojson.Object)
	if o == nil {
		return ojson.NewObject(), nil
	}
	return o, nil
}

// post writes through the local UI API, which accepts writes only with the page's own origin and without
// an Authorization header.
func (s *Server) post(path string, body any, timeout time.Duration) (*ojson.Object, error) {
	status, data, err := s.request(path, body, map[string]string{"Origin": s.origin}, timeout)
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, fail(tr("The server refused {path} ({status}): {detail}",
			P{"path": path, "status": status, "detail": detailOf(data)}))
	}
	o, _ := data.(*ojson.Object)
	if o == nil {
		return ojson.NewObject(), nil
	}
	return o, nil
}

func (s *Server) alive() bool {
	status, _, err := s.request("/healthz", nil, nil, 3*time.Second)
	return err == nil && status == 200
}

// connection is the agent connection these headers authenticate, or nil. It does not mark it as in use.
func (s *Server) connection(headers *ojson.Object) (*ojson.Object, error) {
	status, data, err := s.request("/api/connection", nil, map[string]string{"Authorization": headers.String("Authorization")},
		10*time.Second)
	if err != nil {
		return nil, err
	}
	if o, ok := data.(*ojson.Object); ok && status == 200 {
		return o, nil
	}
	return nil, nil
}

func projectRules(s *Server, project string) (*ojson.Object, error) {
	status, data, err := s.request("/api/rules?project="+quote(project), nil, nil, 10*time.Second)
	if err != nil {
		return nil, err
	}
	o, _ := data.(*ojson.Object)
	if status != 200 || o == nil {
		return nil, fail(tr("The server {server} has no project {project}. The project ID is in the app's address "+
			"after ?project=.", P{"server": s.url, "project": project}))
	}
	return o, nil
}

// quote is Python's urllib.parse.quote with its default safe "/".
func quote(s string) string { return pyQuote(s, "/", false) }

func pyQuote(s, safe string, plus bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_', c == '.', c == '-', c == '~':
			b.WriteByte(c)
		case strings.IndexByte(safe, c) >= 0:
			b.WriteByte(c)
		case c == ' ' && plus:
			b.WriteByte('+')
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// urlencode is Python's urllib.parse.urlencode for string pairs in order.
func urlencode(pairs [][2]string) string {
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = pyQuote(p[0], "", true) + "=" + pyQuote(p[1], "", true)
	}
	return strings.Join(parts, "&")
}
