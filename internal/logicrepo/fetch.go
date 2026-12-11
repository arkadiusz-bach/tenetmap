// Package logicrepo makes the logic of a project's scenarios from the code in its GitHub repositories
// (logic_generate, TEN-71; assumptions zs-repo-tylko-odczyt and zs-logika-z-kodu): it fetches the code of a branch
// or a commit, reads its @logic annotations with internal/logicgen, merges the logic into the project's model,
// checks it and saves it as a draft of the map for a person to approve.
//
// The code is only read. The server asks GitHub for an archive of the commit, unpacks it in memory, keeps the text
// files and reads nothing but their comments and indentation; it never writes the code to disk, builds it or runs
// it. The project's read-only token (the one of pull requests, package pulls) goes only to GitHub's API: the
// archive's own address, on another host, is fetched without it.
package logicrepo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/logicgen"
)

// Limits of one fetch. A repository over them is refused, not read in part, so a draft never stands on half the
// code.
var (
	MaxArchiveBytes  int64 = 300 << 20 // the compressed archive
	MaxUnpackedBytes int64 = 2 << 30   // all the files of the archive, unpacked
	MaxEntries             = 400_000   // files and folders in the archive
	FetchTimeout           = 3 * time.Minute
)

// Snapshot is the code of one repository at one commit: the files with @logic, and the other text files the
// model's code items name (for the lines of their declarations).
type Snapshot struct {
	Repo, Ref, Commit string
	Files             []logicgen.File   // files with @logic, in the order of their paths
	Other             map[string][]byte // text files wanted besides them (Fetch's want)
	Read              int               // text files read
}

// FetchError is a refusal the caller can act on (a repository or ref GitHub does not know, a limit).
type FetchError struct{ Msg string }

func (e *FetchError) Error() string { return e.Msg }

func fetchErr(format string, args ...any) error { return &FetchError{fmt.Sprintf(format, args...)} }

// GitHub reads repositories over GitHub's API. API is the address of the API (TENETMAP_GITHUB_API in tests), Token
// the project's read-only token or "".
type GitHub struct {
	API, Token string
	Client     *http.Client
}

// NewGitHub is a reader of the API at TENETMAP_GITHUB_API, or GitHub's.
func NewGitHub(token string) *GitHub {
	api := os.Getenv("TENETMAP_GITHUB_API")
	if api == "" {
		api = "https://api.github.com"
	}
	return &GitHub{API: strings.TrimRight(api, "/"), Token: token}
}

var (
	shaRe  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	repoRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)
	refRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/+-]{0,199}$`)
)

// noRedirect: every redirect is looked at by hand (archive), so the token never follows one to another host.
func (g *GitHub) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (g *GitHub) request(ctx context.Context, address, accept string, auth bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "tenetmap")
	if auth && g.Token != "" {
		req.Header.Set("Authorization", "Bearer "+g.Token)
	}
	return g.client().Do(req)
}

func refusal(resp *http.Response, what string) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4000))
	msg := strings.TrimSpace(string(body))
	if i := strings.Index(msg, `"message":"`); i >= 0 {
		msg = msg[i+11:]
		if j := strings.Index(msg, `"`); j >= 0 {
			msg = msg[:j]
		}
	}
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusUnprocessableEntity:
		return fetchErr("GitHub does not know %s (%d): check the repository and the branch, and for a private "+
			"repository the project's read-only token.", what, resp.StatusCode)
	case http.StatusUnauthorized:
		return fetchErr("GitHub refused the project's token (401): save a valid read-only token in the project's settings.")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return fetchErr("GitHub refused %s (%d %s): without a token GitHub allows 60 requests an hour.", what,
			resp.StatusCode, msg)
	}
	return fetchErr("GitHub answered %d for %s: %s", resp.StatusCode, what, msg)
}

// Commit is the full hash of the commit a ref (a branch, a tag or a commit) names.
func (g *GitHub) Commit(ctx context.Context, repo, ref string) (string, error) {
	if !repoRe.MatchString(repo) || !refRe.MatchString(ref) || strings.Contains(ref, "..") {
		return "", fetchErr("“%s@%s” is not a repository and a branch or commit.", repo, ref)
	}
	address := g.API + "/repos/" + repo + "/commits/" + url.PathEscape(ref)
	resp, err := g.request(ctx, address, "application/vnd.github.sha", true)
	if err != nil {
		return "", fetchErr("GitHub cannot be reached: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", refusal(resp, repo+"@"+ref)
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	sha := strings.TrimSpace(string(b))
	if !shaRe.MatchString(sha) {
		return "", fetchErr("GitHub gave no commit for %s@%s.", repo, ref)
	}
	return sha, nil
}

// Ahead is how many commits head has that base does not (GitHub's compare): 0 when base holds head.
func (g *GitHub) Ahead(ctx context.Context, repo, base, head string) (int, error) {
	if !repoRe.MatchString(repo) || !shaRe.MatchString(base) || !shaRe.MatchString(head) {
		return 0, fetchErr("“%s” %s...%s cannot be compared.", repo, base, head)
	}
	address := g.API + "/repos/" + repo + "/compare/" + base + "..." + head
	resp, err := g.request(ctx, address, "application/vnd.github+json", true)
	if err != nil {
		return 0, fetchErr("GitHub cannot be reached: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, refusal(resp, repo+" "+base+"..."+head)
	}
	var out struct {
		AheadBy *int `json:"ahead_by"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil || out.AheadBy == nil {
		return 0, fetchErr("GitHub gave no comparison for %s %s...%s.", repo, base, head)
	}
	return *out.AheadBy, nil
}

// DefaultBranch is the branch GitHub opens a repository on.
func (g *GitHub) DefaultBranch(ctx context.Context, repo string) (string, error) {
	resp, err := g.request(ctx, g.API+"/repos/"+repo, "application/vnd.github+json", true)
	if err != nil {
		return "", fetchErr("GitHub cannot be reached: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", refusal(resp, repo)
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	m := regexp.MustCompile(`"default_branch"\s*:\s*"([^"]+)"`).FindSubmatch(b)
	if m == nil {
		return "main", nil
	}
	return string(m[1]), nil
}

// archive opens the tar.gz of a commit. GitHub answers the API with a redirect to codeload, a signed address on
// another host: it is followed without the token.
func (g *GitHub) archive(ctx context.Context, repo, sha string) (io.ReadCloser, error) {
	address := g.API + "/repos/" + repo + "/tarball/" + sha
	api, _ := url.Parse(g.API)
	for hop := 0; hop < 5; hop++ {
		target, _ := url.Parse(address)
		auth := target != nil && api != nil && target.Scheme == api.Scheme && target.Host == api.Host
		resp, err := g.request(ctx, address, "application/vnd.github+json", auth)
		if err != nil {
			return nil, fetchErr("GitHub cannot be reached: %v", err)
		}
		switch resp.StatusCode {
		case http.StatusOK:
			if resp.ContentLength > MaxArchiveBytes {
				resp.Body.Close()
				return nil, fetchErr("The archive of %s@%s has %d bytes, more than the limit %d.", repo, sha[:12],
					resp.ContentLength, MaxArchiveBytes)
			}
			return resp.Body, nil
		case http.StatusFound, http.StatusMovedPermanently, http.StatusSeeOther, http.StatusTemporaryRedirect:
			next, err := target.Parse(resp.Header.Get("Location"))
			resp.Body.Close()
			if err != nil || next.Scheme != "https" && !(next.Scheme == "http" && loopback(next.Hostname())) {
				return nil, fetchErr("GitHub sent the archive of %s to an address that is not https.", repo)
			}
			address = next.String()
		default:
			defer resp.Body.Close()
			return nil, refusal(resp, repo+"@"+sha[:12])
		}
	}
	return nil, fetchErr("Too many redirects for the archive of %s.", repo)
}

// limited counts the compressed bytes read.
type limited struct {
	r io.Reader
	n int64
}

func (l *limited) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	l.n += int64(n)
	if l.n > MaxArchiveBytes {
		return n, fetchErr("The archive is larger than the limit of %d bytes.", MaxArchiveBytes)
	}
	return n, err
}

// Fetch reads the code of a repository at a ref. include limits it to some folders or files (paths from the root
// of the repository, with slashes); test files (logicgen.IsTest) and the folders of dependencies and builds are
// left out. want are paths of other text files to keep (the files of the model's code items).
func (g *GitHub) Fetch(ctx context.Context, repo, ref string, include []string, want map[string]bool) (*Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, FetchTimeout)
	defer cancel()
	sha, err := g.Commit(ctx, repo, ref)
	if err != nil {
		return nil, err
	}
	body, err := g.archive(ctx, repo, sha)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	snap, err := Unpack(&limited{r: body}, include, want)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fetchErr("Reading %s@%s took longer than %s.", repo, ref, FetchTimeout)
		}
		return nil, err
	}
	snap.Repo, snap.Ref, snap.Commit = repo, ref, sha
	return snap, nil
}

// skipDirs are never read: dependencies, builds and version control (as logicgen.ReadTree).
var skipDirs = map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true,
	"__pycache__": true, ".venv": true, ".hg": true, ".svn": true}

// clean is the path of an entry of a GitHub archive without its first folder (owner-name-sha/), or "" for an entry
// that is not a plain path inside the archive.
func clean(name string) string {
	name = strings.TrimPrefix(name, "./")
	i := strings.IndexByte(name, '/')
	if i < 0 {
		return ""
	}
	rel := name[i+1:]
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") || strings.ContainsRune(rel, 0) {
		return ""
	}
	if path.Clean(rel) != rel {
		return ""
	}
	for _, part := range strings.Split(rel, "/") {
		if part == ".." || part == "." || skipDirs[part] {
			return ""
		}
	}
	return rel
}

func included(rel string, include []string) bool {
	if len(include) == 0 {
		return true
	}
	for _, p := range include {
		p = strings.Trim(p, "/")
		if p == "" || rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

var marker = []byte("@logic")

// Unpack reads a tar.gz archive of a repository: only regular files (no links, devices or folders), each of at most
// logicgen.MaxFileBytes and without a NUL byte in its first 4 KiB, all of them together within MaxUnpackedBytes.
func Unpack(r io.Reader, include []string, want map[string]bool) (*Snapshot, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, fetchErr("The archive is not a tar.gz: %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	snap := &Snapshot{Other: map[string][]byte{}}
	var total int64
	entries := 0
	buf := make([]byte, logicgen.MaxFileBytes+1)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var fe *FetchError
			if errors.As(err, &fe) {
				return nil, err
			}
			return nil, fetchErr("The archive is broken: %v", err)
		}
		if entries++; entries > MaxEntries {
			return nil, fetchErr("The archive has more than %d entries.", MaxEntries)
		}
		if h.Typeflag != tar.TypeReg {
			continue // folders, links, the pax header of the commit
		}
		total += h.Size
		if total > MaxUnpackedBytes {
			return nil, fetchErr("The code is larger than %d bytes unpacked.", MaxUnpackedBytes)
		}
		rel := clean(h.Name)
		if rel == "" || h.Size > logicgen.MaxFileBytes {
			continue
		}
		wanted := want[rel]
		if !wanted && (!included(rel, include) || logicgen.IsTest(rel)) {
			continue
		}
		n, err := io.ReadFull(tr, buf[:h.Size])
		if err != nil {
			var fe *FetchError
			if errors.As(err, &fe) {
				return nil, err
			}
			return nil, fetchErr("The archive is broken at %s: %v", rel, err)
		}
		b := buf[:n]
		if bytes.IndexByte(b[:min(len(b), 4096)], 0) >= 0 {
			continue // a binary
		}
		snap.Read++
		if wanted {
			snap.Other[rel] = append([]byte(nil), b...)
		}
		if included(rel, include) && !logicgen.IsTest(rel) && bytes.Contains(b, marker) {
			snap.Files = append(snap.Files, logicgen.File{Path: rel, Text: string(b)})
		}
	}
	sortFiles(snap.Files)
	return snap, nil
}

func sortFiles(files []logicgen.File) {
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
}

// loopback tells a host of this machine, where a test serves a fake GitHub over plain http.
func loopback(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}
