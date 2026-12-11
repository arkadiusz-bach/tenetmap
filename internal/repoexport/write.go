package repoexport

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/pydiff"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func sortedNames(contents *ojson.Object) []string {
	names := contents.Keys()
	sort.Strings(names)
	return names
}

// Write writes the files to a directory and removes the files of an earlier export that are gone.
//
// Only a new or empty directory, or one with an earlier export (project.json), is written to, so an export never
// overwrites someone's own files. It returns the paths that changed, in order.
func Write(ctx context.Context, directory string, contents *ojson.Object) ([]any, error) {
	root := directory
	entries, err := os.ReadDir(root)
	exists := err == nil
	if exists && len(entries) > 0 {
		if info, err := os.Stat(filepath.Join(root, Marker)); err != nil || !info.Mode().IsRegular() {
			return nil, apperr.Conflictf(i18n.T(ctx, "{path} already holds other files. Export into an empty directory or "+
				"into an earlier export.", i18n.P{"path": root}))
		}
	}
	old := map[string]bool{}
	if exists {
		filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".md") {
				rel, _ := filepath.Rel(root, path)
				old[filepath.ToSlash(rel)] = true
			}
			return nil
		})
	}
	changed := []any{}
	for _, name := range sortedNames(contents) {
		path := filepath.Join(root, filepath.FromSlash(name))
		data := []byte(contents.Value(name).(string))
		if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, data, 0o666); err != nil {
			return nil, err
		}
		changed = append(changed, name)
	}
	var gone []string
	for name := range old {
		if _, ok := contents.Get(name); !ok {
			gone = append(gone, name)
		}
	}
	sort.Strings(gone)
	for _, name := range gone {
		if strings.Count(name, "/") <= 1 { // README.md and the like, or tasks/<id>.md: what an export writes
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
				return nil, err
			}
			changed = append(changed, name)
		}
	}
	return changed, nil
}

// ZipBytes are the files in a zip whose paths unpack into docs/export at the root of a repository. Fixed dates keep
// the archive the same for the same project.
func ZipBytes(contents *ojson.Object, prefix string) ([]byte, error) {
	if prefix == "" {
		prefix = Directory
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, name := range sortedNames(contents) {
		header := &zip.FileHeader{Name: prefix + "/" + name, Method: zip.Deflate,
			Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)}
		header.CreatorVersion = 3 << 8 // made on Unix, so the attributes are its file mode, as Python writes them
		header.ExternalAttrs = 0o644 << 16
		w, err := archive.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(contents.Value(name).(string))); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// --- the project's repository on this machine ----------------------------------------------------------------------

// SearchRoots are the directories with repositories to look in: TENETMAP_REPOS (separated by the path separator),
// otherwise the directory that holds the server's own checkout when it runs from one. In a container there is none.
func SearchRoots(ownCheckout string) []string {
	if value, ok := os.LookupEnv("TENETMAP_REPOS"); ok {
		var roots []string
		for _, item := range filepath.SplitList(value) {
			if item != "" {
				roots = append(roots, item)
			}
		}
		return roots
	}
	if _, err := os.Stat(filepath.Join(ownCheckout, ".git")); err == nil {
		return []string{filepath.Dir(filepath.Clean(ownCheckout))}
	}
	return nil
}

var (
	remoteURL  = regexp.MustCompile(`(?m)^\s*url\s*=\s*(\S+)`)
	githubRepo = regexp.MustCompile(`github\.com[:/]+([^/\s]+/[^/\s]+?)(?:\.git)?/?$`)
)

// origin are the owner/name of the GitHub remotes of a checkout, read from .git/config without running git.
func origin(path string) map[string]bool {
	found := map[string]bool{}
	text, err := os.ReadFile(filepath.Join(path, ".git", "config"))
	if err != nil {
		return found
	}
	for _, m := range remoteURL.FindAllStringSubmatch(strings.ToValidUTF8(string(text), "�"), -1) {
		if g := githubRepo.FindStringSubmatch(m[1]); g != nil {
			found[jsonval.Casefold(g[1])] = true
		}
	}
	return found
}

// Checkout is a local checkout of one of the project's repositories (Settings of the project), or "".
func Checkout(ctx context.Context, projectID, ownCheckout string) (string, error) {
	entries, err := settings.Repos(ctx, projectID)
	if err != nil || len(entries) == 0 {
		return "", err
	}
	var candidates []string
	for _, root := range SearchRoots(ownCheckout) {
		items, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		var found []string
		for _, item := range items {
			path := filepath.Join(root, item.Name())
			if info, err := os.Stat(filepath.Join(path, ".git")); err == nil && info.IsDir() {
				found = append(found, path)
			}
		}
		sort.Strings(found)
		candidates = append(candidates, found...)
	}
	for _, e := range entries { // the owner's order: the first repository is the main one
		repo := jsonval.Casefold(jsonval.Str(dict(e).Value("repo")))
		for _, path := range candidates {
			if origin(path)[repo] {
				return path, nil
			}
		}
	}
	return "", nil
}

// Plan is what Write would do in a directory, without writing: each file that it would add, change or remove, with a
// unified diff, in the order of Write. The same check of the directory applies.
func Plan(ctx context.Context, directory string, contents *ojson.Object) ([]any, error) {
	entries, err := os.ReadDir(directory)
	exists := err == nil
	if exists && len(entries) > 0 {
		if info, err := os.Stat(filepath.Join(directory, Marker)); err != nil || !info.Mode().IsRegular() {
			return nil, apperr.Conflictf(i18n.T(ctx, "{path} already holds other files. Export into an empty directory or "+
				"into an earlier export.", i18n.P{"path": directory}))
		}
	}
	plan := []any{}
	for _, name := range sortedNames(contents) {
		data := contents.Value(name).(string)
		current, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(name)))
		change, before := "added", ""
		if err == nil {
			if string(current) == data {
				continue
			}
			change, before = "changed", string(current)
		}
		plan = append(plan, jsonval.NewDict("path", name, "change", change, "diff", shortDiff(before, data, name)))
	}
	var gone []string
	if exists {
		filepath.WalkDir(directory, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".md") {
				rel, _ := filepath.Rel(directory, path)
				name := filepath.ToSlash(rel)
				if _, ok := contents.Get(name); !ok && strings.Count(name, "/") <= 1 {
					gone = append(gone, name)
				}
			}
			return nil
		})
	}
	sort.Strings(gone)
	for _, name := range gone {
		current, _ := os.ReadFile(filepath.Join(directory, filepath.FromSlash(name)))
		plan = append(plan, jsonval.NewDict("path", name, "change", "removed", "diff", shortDiff(string(current), "", name)))
	}
	return plan, nil
}

// diffLimit keeps a preview readable: a longer diff of one file is cut.
const diffLimit = 20000

func shortDiff(before, after, name string) string {
	diff := pydiff.UnifiedDiff(pydiff.SplitLinesKeepEnds(before), pydiff.SplitLinesKeepEnds(after), "a/"+name, "b/"+name)
	if len(diff) > diffLimit {
		cut := strings.LastIndex(diff[:diffLimit], "\n")
		diff = diff[:cut+1] + "…\n"
	}
	return diff
}

// Fingerprint names the contents of an export, so a save can insist on the version its preview showed.
func Fingerprint(contents *ojson.Object) string {
	hash := sha256.New()
	for _, name := range sortedNames(contents) {
		hash.Write([]byte(name + "\x00" + contents.Value(name).(string) + "\x00"))
	}
	return hex.EncodeToString(hash.Sum(nil))[:16]
}

// PreviewRepository is what SaveToRepository would write, with the fingerprint a save has to send back. Without a
// checkout it says so, like SaveToRepository.
func PreviewRepository(ctx context.Context, projectID any, ownCheckout string) (jsonval.Dict, error) {
	id, err := store.ID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	contents, err := Files(ctx, id)
	if err != nil {
		return nil, err
	}
	path, err := Checkout(ctx, id, ownCheckout)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return jsonval.NewDict("saved", false, "reason", i18n.T(ctx, "The server has no checkout of the project's repository, so the "+
			"browser downloads the export.")), nil
	}
	directory := filepath.Join(path, filepath.FromSlash(Directory))
	plan, err := Plan(ctx, directory, contents)
	if err != nil {
		return nil, err
	}
	return jsonval.NewDict("saved", false, "preview", true, "directory", directory, "files", int64(contents.Len()),
		"changes", plan, "fingerprint", Fingerprint(contents)), nil
}

// SaveToRepositoryAsPreviewed writes the export only when it is still the one the preview showed (the fingerprint).
func SaveToRepositoryAsPreviewed(ctx context.Context, projectID any, ownCheckout, fingerprint string) (jsonval.Dict, error) {
	id, err := store.ID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	contents, err := Files(ctx, id)
	if err != nil {
		return nil, err
	}
	if fingerprint == "" || Fingerprint(contents) != fingerprint {
		return nil, apperr.Conflictf(i18n.T(ctx, "The project changed after the preview of the export. Look at the "+
			"changes again before saving."))
	}
	return SaveToRepository(ctx, id, ownCheckout)
}

// SaveToRepository writes the export into docs/export of the project's repository on this machine. Without one,
// saved is false and the browser downloads the zip instead.
func SaveToRepository(ctx context.Context, projectID any, ownCheckout string) (jsonval.Dict, error) {
	id, err := store.ID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	contents, err := Files(ctx, id)
	if err != nil {
		return nil, err
	}
	path, err := Checkout(ctx, id, ownCheckout)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return jsonval.NewDict("saved", false, "reason", i18n.T(ctx, "The server has no checkout of the project's repository, so the "+
			"browser downloads the export.")), nil
	}
	directory := filepath.Join(path, filepath.FromSlash(Directory))
	changed, err := Write(ctx, directory, contents)
	if err != nil {
		return nil, err
	}
	return jsonval.NewDict("saved", true, "directory", directory, "files", int64(contents.Len()), "changed", changed), nil
}
