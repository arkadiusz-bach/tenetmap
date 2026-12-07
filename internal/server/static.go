package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The files of the interface. The build (scripts/build.mjs) writes web/assets/: scripts and styles named by the hash of
// their content, and index.html pointing at them. A hashed file never changes under its name, so the browser keeps it
// for a year without asking; the page and the few files without a hash (style.css, mark.svg) carry an ETag and are
// checked on every load, which costs an empty 304 when nothing changed. Text files go out compressed with gzip when
// the browser accepts it.

const (
	cacheForever = "public, max-age=31536000, immutable"
	cacheCheck   = "no-cache"
)

// assets are the files at fixed addresses. The page comes from the build when there is one; without a build (the
// tests of the server) it is web/index.html itself.
var assets = map[string]string{
	"/":          "index.html",
	"/style.css": "style.css",
	"/mark.svg":  "mark.svg",
}

var assetTypes = map[string]string{".html": "text/html", ".js": "text/javascript", ".css": "text/css",
	".svg": "image/svg+xml", ".txt": "text/plain", ".map": "application/json"}

// compressible are the types worth sending with gzip.
var compressible = map[string]bool{"text/html": true, "text/javascript": true, "text/css": true, "image/svg+xml": true,
	"text/plain": true}

// static answers a file of web/ (fixed address) or web/assets/ (hashed name), or nil when the path names neither.
func (s *Server) static(r *http.Request, urlPath string) (*answer, error) {
	var full, cache string
	if file, ok := assets[urlPath]; ok {
		full = filepath.Join(s.Root, "web", file)
		if file == "index.html" {
			if built := filepath.Join(s.Root, "web", "assets", "index.html"); exists(built) {
				full = built
			}
		}
		cache = cacheCheck
	} else if strings.HasPrefix(urlPath, "/assets/") {
		clean := path.Clean(urlPath)
		if clean != urlPath || strings.Contains(clean, "..") || path.Base(clean) == "index.html" {
			return nil, nil
		}
		full = filepath.Join(s.Root, "web", filepath.FromSlash(clean[1:]))
		if !exists(full) {
			return nil, nil
		}
		cache = cacheForever
	} else {
		return nil, nil
	}
	file, err := readStatic(full)
	if err != nil {
		return nil, err
	}
	headers := [][2]string{{"Cache-Control", cache}}
	if file.compressed != nil {
		headers = append(headers, [2]string{"Vary", "Accept-Encoding"})
	}
	if cache == cacheCheck {
		headers = append(headers, [2]string{"ETag", file.etag})
		if match := r.Header.Get("If-None-Match"); match != "" && etagMatches(match, file.etag) {
			return raw(304, nil, file.kind, headers...), nil
		}
	}
	if file.compressed != nil && acceptsGzip(r.Header.Get("Accept-Encoding")) {
		return raw(200, file.compressed, file.kind, append(headers, [2]string{"Content-Encoding", "gzip"})...), nil
	}
	return raw(200, file.content, file.kind, headers...), nil
}

type staticFile struct {
	content, compressed []byte
	kind, etag          string
	size                int64
	modified            time.Time
}

// files keeps each file read and compressed once, until it changes on the disk (a new build in a running container).
var files sync.Map // full path -> *staticFile

func readStatic(full string) (*staticFile, error) {
	info, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	if v, ok := files.Load(full); ok {
		f := v.(*staticFile)
		if f.size == info.Size() && f.modified.Equal(info.ModTime()) {
			return f, nil
		}
	}
	content, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	kind := assetTypes[filepath.Ext(full)]
	if kind == "" {
		kind = "text/plain"
	}
	sum := sha256.Sum256(content)
	f := &staticFile{content: content, kind: kind, etag: `"` + hex.EncodeToString(sum[:12]) + `"`, size: info.Size(),
		modified: info.ModTime()}
	if compressible[kind] && len(content) > 512 {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(content)
		zw.Close()
		if buf.Len() < len(content) {
			f.compressed = buf.Bytes()
		}
	}
	files.Store(full, f)
	return f, nil
}

func exists(full string) bool {
	info, err := os.Stat(full)
	return err == nil && !info.IsDir()
}

// acceptsGzip reads Accept-Encoding: gzip is accepted unless it comes with q=0.
func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			q := strings.ReplaceAll(strings.TrimSpace(params), " ", "")
			return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
		}
	}
	return false
}

func etagMatches(header, etag string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimPrefix(strings.TrimSpace(part), "W/")
		if part == etag || part == "*" {
			return true
		}
	}
	return false
}
