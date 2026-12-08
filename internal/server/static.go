package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// compressAbove is the size up to which a text file is sent as it is: gzip saves little there.
const compressAbove = 1024

// cachePolicy is how long the browser may keep a file of web/ (its Cache-Control). A struct rather than a string, so
// that no other text, such as a content type, can be passed in its place.
type cachePolicy struct{ header string }

var (
	// revalidate is for the entry files (index.html, app.js, …): they keep their names from build to build, so the
	// browser asks before it uses its copy.
	revalidate = cachePolicy{"no-cache"}
	// immutable is for a chunk: its name carries the hash of its content, so a copy of it never goes stale.
	immutable = cachePolicy{"public, max-age=31536000, immutable"}
)

// chunkName is what may follow /chunks/: one path element of letters, digits, ".", "_" and "-" that does not start
// with "." and ends in .js (a chunk esbuild wrote) or .js.LEGAL.txt (its licence notes). No such name leaves
// web/chunks/ or reaches a hidden file there.
var chunkName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*\.js(\.LEGAL\.txt)?$`)

// buildName is a content-hashed file made by esbuild. The index and other fixed names are not immutable.
var buildName = regexp.MustCompile(`^(?:(?:chunks|assets)/)?[A-Za-z0-9_-][A-Za-z0-9._-]*-[A-Z0-9]+\.(?:js|css|svg)(?:\.map|\.LEGAL\.txt)?$`)

var staticEntries = map[string]string{
	"/":                  "index.html",
	"/app.js":            "app.js",
	"/app.js.LEGAL.txt":  "app.js.LEGAL.txt",
	"/app.css":           "app.css",
	"/app.css.LEGAL.txt": "app.css.LEGAL.txt",
	"/style.css":         "style.css",
	"/mark.svg":          "mark.svg",
}

var staticTypes = map[string]string{
	".html": "text/html", ".js": "text/javascript", ".css": "text/css",
	".svg": "image/svg+xml", ".txt": "text/plain", ".map": "application/json",
}

// static serves the current build under /assets/ and keeps the entry and chunk URLs used by older builds.
func (s *Server) static(r *http.Request, urlPath string) (*answer, error) {
	web := filepath.Join(s.Root, "web")
	file, policy := staticEntries[urlPath], revalidate
	if file == "index.html" && regularAsset(web, "assets/index.html") {
		file = "assets/index.html"
	}
	if file == "" {
		switch {
		case strings.HasPrefix(urlPath, "/assets/") && buildName.MatchString(urlPath[len("/assets/"):]):
			file, policy = urlPath[1:], immutable
		case strings.HasPrefix(urlPath, "/chunks/") && chunkName.MatchString(urlPath[len("/chunks/"):]):
			file, policy = urlPath[1:], immutable
		default:
			return nil, nil
		}
	}
	if !regularAsset(web, file) {
		return nil, nil
	}
	a, err := s.staticAnswer(r, file, policy)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil // removed while replacing a build
	}
	return a, err
}

// The build writes regular files and directories. Decline links at each level of its path.
func regularAsset(root, file string) bool {
	parts := strings.Split(file, "/")
	last := len(parts) - 1
	for _, dir := range parts[:last] {
		root = filepath.Join(root, dir)
		info, err := os.Lstat(root)
		if err != nil || !info.IsDir() {
			return false
		}
	}
	info, err := os.Lstat(filepath.Join(root, parts[last]))
	return err == nil && info.Mode().IsRegular()
}

// staticFile is one file of web/ as it is sent: the bytes, the validators and the compressed copy, all derived from
// one read. size and modTime are what the file looked like before that read.
type staticFile struct {
	size    int64
	modTime time.Time
	body    []byte
	tag     string
	zipped  []byte // nil when the file is not worth compressing
	zipTag  string
}

// staticCache keeps the files of web/ in memory, so a 7 MB bundle is neither read nor compressed on every request.
type staticCache struct {
	mu    sync.Mutex
	files map[string]*staticFile
}

// load returns the file at full, read again when its size or modification time changed since the cached copy.
// The lock is held during the read so that concurrent first requests compress the bundle only once.
func (c *staticCache) load(full string, compressible bool) (*staticFile, error) {
	info, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if f := c.files[full]; f != nil && f.size == info.Size() && f.modTime.Equal(info.ModTime()) {
		return f, nil
	}
	body, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	// info was taken before the read: should the file change in between, the next request sees a different
	// modification time and reads it again.
	f := &staticFile{size: info.Size(), modTime: info.ModTime(), body: body, tag: strongTag(body)}
	if compressible && len(body) > compressAbove {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(body)
		if err := zw.Close(); err != nil {
			return nil, err
		}
		if buf.Len() < len(body) {
			f.zipped = buf.Bytes()
			f.zipTag = strongTag(f.zipped)
		}
	}
	if c.files == nil {
		c.files = map[string]*staticFile{}
	}
	c.files[full] = f
	return f, nil
}

func strongTag(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

// staticAnswer answers a request of a file of web/: the browser keeps the file as the policy says (revalidate or
// immutable), a matching If-None-Match gets 304 without a body, and a browser that accepts gzip gets the compressed
// copy of a text file.
func (s *Server) staticAnswer(r *http.Request, file string, policy cachePolicy) (*answer, error) {
	f, err := s.cache.load(filepath.Join(s.Root, "web", file), compressible(file))
	if err != nil {
		return nil, err
	}
	kind := staticTypes[filepath.Ext(file)]
	if kind == "" {
		kind = "text/plain"
	}
	body, tag := f.body, f.tag
	headers := [][2]string{{"Cache-Control", policy.header}, {"Vary", "Accept-Encoding"}}
	if f.zipped != nil && acceptsGzip(r.Header.Get("Accept-Encoding")) {
		body, tag = f.zipped, f.zipTag
		headers = append(headers, [2]string{"Content-Encoding", "gzip"})
	}
	headers = append(headers, [2]string{"ETag", tag})
	if matchesTag(r.Header.Get("If-None-Match"), tag) {
		return &answer{status: 304, mime: kind, headers: headers}, nil
	}
	return raw(200, body, kind, headers...), nil
}

func compressible(file string) bool {
	switch file[strings.LastIndexByte(file, '.')+1:] {
	case "html", "js", "css", "svg", "txt":
		return true
	}
	return false
}

// acceptsGzip reads an Accept-Encoding: gzip is accepted when named or covered by "*", unless its weight is 0.
func acceptsGzip(header string) bool {
	gzipQ, starQ := -1.0, -1.0
	for _, item := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(item, ";")
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "gzip" && name != "*" {
			continue
		}
		q := 1.0
		for _, p := range strings.Split(params, ";") {
			k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "q") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					q = parsed
				} else {
					q = 0
				}
			}
		}
		if name == "gzip" {
			gzipQ = q
		} else {
			starQ = q
		}
	}
	if gzipQ >= 0 {
		return gzipQ > 0
	}
	return starQ > 0
}

// matchesTag is the weak comparison RFC 9110 prescribes for If-None-Match: a W/ prefix is ignored, "*" matches any
// tag.
func matchesTag(header, tag string) bool {
	for _, item := range strings.Split(header, ",") {
		item = strings.TrimSpace(item)
		if item == "*" || strings.TrimPrefix(item, "W/") == tag {
			return true
		}
	}
	return false
}
