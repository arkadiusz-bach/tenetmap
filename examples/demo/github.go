package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The stand-in for the GitHub API. Tenetmap reads the Logic of a project from its repositories on GitHub
// (internal/logicrepo/fetch.go). The shops of the demo have no repositories there, so this server answers what
// Tenetmap asks, from the code of the two shops in this checkout: the default branch of a repository, the commit of
// a branch and the archive of a commit. data.json names the repositories and their branches: a repository is one
// folder of a shop's code, a branch is that folder with a few edits, as an agent would have pushed them.

// repository is one repository of a shop: its files by their path on every ref (main, a branch or a commit), and
// the commit of each ref.
type repository struct {
	files   map[string]map[string]string
	commits map[string]string
}

// edited is the text of a file on a branch: each edit of this file adds lines before the one line that holds its
// anchor.
func edited(path, text string, edits []J) string {
	for _, edit := range edits {
		if str(edit, "file") != path {
			continue
		}
		anchor := str(edit, "before")
		lines := strings.Split(text, "\n")
		var at []int
		for i, line := range lines {
			if strings.Contains(line, anchor) {
				at = append(at, i)
			}
		}
		if len(at) != 1 {
			fail("%s has %d lines with %q, an edit needs exactly one", path, len(at), anchor)
		}
		text = strings.Join(slices.Insert(lines, at[0], texts(list(edit, "add"))...), "\n")
	}
	return text
}

// folder is the files of one folder of a shop's code, by their path in the repository, with the edits of a branch.
func folder(code, name string, edits []J) map[string]string {
	files := map[string]string{}
	err := filepath.WalkDir(filepath.Join(code, name), func(full string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(code, full)
		if err != nil {
			return err
		}
		path := filepath.ToSlash(rel)
		files[path] = edited(path, string(raw), edits)
		return nil
	})
	if err != nil {
		fail("%v", err)
	}
	for _, edit := range edits {
		if _, ok := files[str(edit, "file")]; !ok {
			fail("an edit names %s, which is not in %s", str(edit, "file"), filepath.Join(code, name))
		}
	}
	return files
}

// commitOf is the commit of a ref: a hash of the repository's name and files, so the same code is the same commit
// on every run, and a branch with an edit is another commit than main.
func commitOf(name string, files map[string]string) string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	listed := make([]any, len(paths))
	for i, path := range paths {
		listed[i] = []any{path, files[path]}
	}
	sum := sha1.Sum([]byte(ojson.DumpsASCII([]any{name, listed})))
	return hex.EncodeToString(sum[:])
}

// repositories is every repository of both shops, by its name, with main and the branches that data.json gives it.
func repositories(root string, data J) (repos map[string]*repository, err error) {
	defer stopped(&err)
	repos = map[string]*repository{}
	for _, lang := range languages {
		d := pick(data, lang).(J)
		code := filepath.Join(root, filepath.FromSlash(str(object(d, "project"), "code")))
		for _, r := range objects(list(d, "repos")) {
			refs := map[string]map[string]string{"main": folder(code, str(r, "folder"), nil)}
			for _, branch := range objects(r.List("branches")) {
				refs[str(branch, "name")] = folder(code, str(r, "folder"), objects(list(branch, "edits")))
			}
			repo := &repository{files: map[string]map[string]string{}, commits: map[string]string{}}
			for ref, files := range refs {
				commit := commitOf(str(r, "name"), files)
				repo.files[ref], repo.files[commit] = files, files
				repo.commits[ref], repo.commits[commit] = commit, commit
			}
			repos[str(r, "name")] = repo
		}
	}
	return repos, nil
}

// branches are the refs of a repository that are not commits: main and its branches, sorted.
func (r *repository) branches() []string {
	var names []string
	for ref, commit := range r.commits {
		if ref != commit {
			names = append(names, ref)
		}
	}
	slices.Sort(names)
	return names
}

// archive is the tar.gz GitHub gives for a commit: one top folder named after the repository and the commit.
func archive(name, commit string, files map[string]string) ([]byte, error) {
	var out bytes.Buffer
	packed := gzip.NewWriter(&out)
	entries := tar.NewWriter(packed)
	top := strings.ReplaceAll(name, "/", "-") + "-" + commit[:7]
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		header := &tar.Header{Name: top + "/" + path, Mode: 0o644, Size: int64(len(files[path])), Typeflag: tar.TypeReg}
		if err := entries.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := io.WriteString(entries, files[path]); err != nil {
			return nil, err
		}
	}
	if err := entries.Close(); err != nil {
		return nil, err
	}
	if err := packed.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// github answers the requests of Tenetmap: /repos/<owner>/<name> and under it /commits/<ref>,
// /compare/<base>...<head>, /tarball/<ref> and /pulls.
type github map[string]*repository

func (g github) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	answer := func(code int, kind string, body []byte) {
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(code)
		w.Write(body)
	}
	notFound := func() { answer(http.StatusNotFound, "application/json", []byte(`{"message":"Not Found"}`)) }
	if r.Method != http.MethodGet {
		answer(http.StatusMethodNotAllowed, "application/json", []byte(`{"message":"Method Not Allowed"}`))
		return
	}
	// The path arrives decoded, so a branch is the rest of it whether its slash was written as %2F or not.
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 || parts[0] != "repos" {
		notFound()
		return
	}
	name := parts[1] + "/" + parts[2]
	repo, ok := g[name]
	if !ok {
		notFound()
		return
	}
	if len(parts) == 3 {
		answer(http.StatusOK, "application/json", []byte(`{"default_branch":"main"}`))
		return
	}
	ref := strings.Join(parts[4:], "/")
	switch {
	case parts[3] == "commits" && len(parts) > 4:
		commit, ok := repo.commits[ref]
		if !ok {
			answer(http.StatusUnprocessableEntity, "application/json", []byte(`{"message":"No commit found for SHA"}`))
			return
		}
		answer(http.StatusOK, "text/plain", []byte(commit))
	case parts[3] == "compare" && strings.Contains(ref, "..."):
		base, head, _ := strings.Cut(ref, "...")
		from, to := repo.commits[base], repo.commits[head]
		if from == "" || to == "" {
			notFound()
			return
		}
		ahead := 0 // every branch is one commit on top of main
		if from != to {
			ahead = 1
		}
		answer(http.StatusOK, "application/json", []byte(fmt.Sprintf(`{"ahead_by": %d}`, ahead)))
	case parts[3] == "tarball" && repo.commits[ref] != "":
		commit := repo.commits[ref]
		packed, err := archive(name, commit, repo.files[commit])
		if err != nil {
			answer(http.StatusInternalServerError, "application/json", []byte(`{"message":"Server Error"}`))
			return
		}
		answer(http.StatusOK, "application/x-gzip", packed)
	case parts[3] == "pulls" && len(parts) == 4:
		answer(http.StatusOK, "application/json", []byte(`[]`)) // the demo has no pull requests
	default:
		notFound()
	}
}

// serveGitHub reads the code of both shops and answers on address until it is stopped. It listens on this machine
// only, unless told otherwise.
func serveGitHub(root, dataFile, address string, out io.Writer) error {
	data, err := readObject(root, dataFile)
	if err != nil {
		return err
	}
	repos, err := repositories(root, data)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(repos))
	for name := range repos {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		fmt.Fprintln(out, name+": "+strings.Join(repos[name].branches(), ", "))
	}
	return http.ListenAndServe(address, github(repos))
}
