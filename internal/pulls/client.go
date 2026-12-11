package pulls

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// GitHubError is a refusal of GitHub. Status 0 means no answer at all (Unreachable) and -1 an answer this code
// could not read.
type GitHubError struct {
	Status      int
	Detail      string
	Unreachable bool
}

func (e *GitHubError) Error() string { return fmt.Sprintf("GitHub %d: %s", e.Status, e.Detail) }

func unreachable(detail string) *GitHubError {
	return &GitHubError{Status: 0, Detail: detail, Unreachable: true}
}

// Paused is a limit that asks for a break until Until (epoch seconds of this machine). Reason is "limit" for
// GitHub's own limit and "budget" for the part of it the worker allows itself without a token.
type Paused struct {
	Until  float64
	Reason string
}

func (p *Paused) Error() string { return p.Reason }

func asPaused(err error) *Paused {
	var p *Paused
	if errors.As(err, &p) {
		return p
	}
	return nil
}

func asGitHub(err error) *GitHubError {
	var e *GitHubError
	if errors.As(err, &e) {
		return e
	}
	return nil
}

// now is time.time(): seconds since the epoch.
func now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

func iso(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func logf(format string, args ...any) {
	fmt.Fprintln(os.Stderr, "github: "+fmt.Sprintf(format, args...))
}

func apiURL() string {
	u := os.Getenv("TENETMAP_GITHUB_API")
	if u == "" {
		u = "https://api.github.com"
	}
	return strings.TrimRight(u, "/")
}

// httpClient follows a redirect only to another path of the same API: GitHub redirects the requests for a renamed
// repository, and the token must not go to any other address.
var httpClient = &http.Client{
	Timeout: Timeout,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		last := via[len(via)-1]
		if req.URL.Scheme != last.URL.Scheme || req.URL.Host != last.URL.Host {
			return http.ErrUseLastResponse
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	},
}

// anonymous are the times this process asked GitHub without a token, within the last hour.
var anonymous struct {
	sync.Mutex
	times []float64
}

type answer struct {
	data        any
	etag        any
	notModified bool
}

// param is one query parameter; the order of a list of them is the order in the address.
type param struct {
	key   string
	value any
}

// Client reads GitHub. It has no way to send anything but a GET.
type Client struct {
	apiURL, token string
	Requests      int
	scopes        []any // scopes of a classic token; nil when GitHub sent none (a fine-grained token)
	limit         []any // remaining, limit, reset of the last answer
}

// NewClient is a client of the API at apiURL, with a token or without one ("").
func NewClient(api, token string) *Client {
	return &Client{apiURL: strings.TrimRight(api, "/"), token: token}
}

func (c *Client) budget() error {
	if c.token != "" {
		return nil
	}
	anonymous.Lock()
	defer anonymous.Unlock()
	t := now()
	for len(anonymous.times) > 0 && anonymous.times[0] <= t-3600 {
		anonymous.times = anonymous.times[1:]
	}
	if len(anonymous.times) >= AnonymousHourly {
		return &Paused{anonymous.times[0] + 3600, "budget"}
	}
	anonymous.times = append(anonymous.times, t)
	return nil
}

func (c *Client) seen(h http.Header) map[string]string {
	headers := map[string]string{}
	for k, vs := range h {
		if len(vs) > 0 {
			headers[strings.ToLower(k)] = vs[len(vs)-1]
		}
	}
	if v, ok := headers["x-oauth-scopes"]; ok {
		var scopes []string
		for _, s := range strings.Split(v, ",") {
			if s = jsonval.Strip(s); s != "" {
				scopes = append(scopes, s)
			}
		}
		sort.Strings(scopes)
		c.scopes = jsonval.Strings(scopes)
		if c.scopes == nil {
			c.scopes = []any{}
		}
	}
	if jsonval.IsDigit(headers["x-ratelimit-remaining"]) && jsonval.IsDigit(headers["x-ratelimit-limit"]) {
		remaining, _ := strconv.ParseInt(headers["x-ratelimit-remaining"], 10, 64)
		limit, _ := strconv.ParseInt(headers["x-ratelimit-limit"], 10, 64)
		var reset any
		if jsonval.IsDigit(headers["x-ratelimit-reset"]) {
			r, _ := strconv.ParseInt(headers["x-ratelimit-reset"], 10, 64)
			reset = r
		}
		c.limit = []any{remaining, limit, reset}
	}
	return headers
}

func encode(params []param) string {
	parts := make([]string, 0, len(params))
	for _, p := range params {
		parts = append(parts, url.QueryEscape(p.key)+"="+url.QueryEscape(jsonval.Str(p.value)))
	}
	return strings.Join(parts, "&")
}

// get is the answer to GET path, with notModified set when GitHub still has what etag named.
func (c *Client) get(path string, params []param, etag string) (*answer, error) {
	if err := c.budget(); err != nil {
		return nil, err
	}
	address := c.apiURL + path
	if len(params) > 0 {
		address += "?" + encode(params)
	}
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		logf("GET %s -> no answer (%s)", path, err)
		return nil, unreachable(err.Error())
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", APIVersion)
	req.Header.Set("User-Agent", UserAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	c.Requests++
	fail := func(err error) (*answer, error) {
		reason := err.Error()
		var ue *url.Error
		if errors.As(err, &ue) {
			reason = ue.Err.Error()
		}
		if reason == "" {
			reason = fmt.Sprintf("%T", err)
		}
		logf("GET %s -> no answer (%s)", path, reason)
		return nil, unreachable(reason)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	seen := c.seen(resp.Header)
	if resp.StatusCode == http.StatusNotModified {
		return &answer{notModified: true}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		refusal := c.refusal(resp, seen)
		detail := "rate limit"
		if g := asGitHub(refusal); g != nil && g.Detail != "" {
			detail = g.Detail
		}
		logf("GET %s -> %d %s", path, resp.StatusCode, detail)
		return nil, refusal
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxAnswer+1))
	if err != nil {
		return fail(err)
	}
	if len(raw) > MaxAnswer {
		return fail(errors.New("the answer is too large"))
	}
	var etagValue any
	if v, ok := seen["etag"]; ok {
		etagValue = v
	}
	if len(raw) == 0 {
		return &answer{etag: etagValue}, nil
	}
	data, err := ojson.LoadsPy(raw)
	if err != nil {
		return fail(err)
	}
	return &answer{data: data, etag: etagValue}, nil
}

func (c *Client) refusal(resp *http.Response, headers map[string]string) error {
	message := ""
	body, err := io.ReadAll(io.LimitReader(resp.Body, 100_000))
	if err == nil {
		if len(body) == 0 {
			body = []byte("{}")
		}
		var v any
		if json.Unmarshal(body, &v) == nil {
			if d, ok := v.(map[string]any); ok && jsonval.Truthy(d["message"]) {
				if s, ok := d["message"].(string); ok {
					message = s
				} else {
					message = ojson.DumpsCompact(d["message"])
				}
			}
		}
	}
	message = jsonval.Slice(strings.Join(jsonval.Split(message), " "), 0, 300)
	if message == "" {
		message = strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode)+" ")
	}
	lower := strings.ToLower(message)
	limited := strings.Contains(lower, "rate limit") || strings.Contains(lower, "abuse")
	_, retry := headers["retry-after"]
	if resp.StatusCode == 429 || (resp.StatusCode == 403 && (limited || retry || headers["x-ratelimit-remaining"] == "0")) {
		t := now()
		if jsonval.IsDigit(headers["retry-after"]) {
			wait, _ := strconv.ParseFloat(headers["retry-after"], 64)
			return &Paused{t + max(5, wait), "limit"}
		}
		if headers["x-ratelimit-remaining"] == "0" && jsonval.IsDigit(headers["x-ratelimit-reset"]) {
			// The reset is on GitHub's clock, so the wait is measured on it as well.
			there := t
			if date, err := http.ParseTime(headers["date"]); err == nil {
				there = float64(date.Unix())
			}
			reset, _ := strconv.ParseFloat(headers["x-ratelimit-reset"], 64)
			return &Paused{t + max(5, reset-there+1), "limit"}
		}
		return &Paused{t + 60, "limit"}
	}
	return &GitHubError{Status: resp.StatusCode, Detail: message}
}

// pages are the items of a paginated list, a hundred a page, from at most limit pages.
func (c *Client) pages(path string, limit int) ([]any, error) {
	items := []any{}
	for page := 1; page <= limit; page++ {
		ans, err := c.get(path, []param{{"per_page", 100}, {"page", page}}, "")
		if err != nil {
			return nil, err
		}
		part, _ := ans.data.([]any)
		items = append(items, part...)
		if len(part) < 100 {
			break
		}
	}
	return items, nil
}
