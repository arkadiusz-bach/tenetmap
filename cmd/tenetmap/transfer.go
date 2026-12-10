package main

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func describe(info *ojson.Object) string {
	pending := ""
	if truthy(info.Value("pending")) {
		pending = tr(" (waiting for review: {count})", P{"count": info.Value("pending")})
	}
	params := P{}
	for _, k := range info.Keys() {
		params[k] = info.Value(k)
	}
	params["id"] = info.Value("project_id")
	params["pending"] = pending
	return tr("project “{name}” ({id}), revision {revision}: nodes {nodes}, arrows {edges}, tasks {tasks}, "+
		"drafts {drafts}{pending}, history entries {history}, task results {results}", params)
}

// writeExport writes an export for a repository and removes the files of an earlier one that are gone. Only a
// new or empty directory, or an earlier export (it has project.json), is written to.
func writeExport(directory string, contents *ojson.Object) ([]string, error) {
	root := directory
	if isDir(root) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil, osError(err)
		}
		if len(entries) > 0 && !isFile(filepath.Join(root, "project.json")) {
			return nil, fail(tr("{path} already holds other files. Export into an empty directory or into an earlier "+
				"export.", P{"path": pyPath(root)}))
		}
	}
	old := map[string]bool{}
	if exists(root) {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".md") {
				if rel, err := filepath.Rel(root, path); err == nil {
					old[filepath.ToSlash(rel)] = true
				}
			}
			return nil
		})
	}
	names := contents.Keys()
	sort.Strings(names)
	var changed []string
	for _, name := range names {
		text := pyStr(contents.Value(name))
		parts := strings.Split(filepath.ToSlash(name), "/")
		bad := filepath.IsAbs(name)
		for _, p := range parts {
			if p == ".." {
				bad = true
			}
		}
		if bad {
			return nil, fail(tr("The server sent an invalid file name: {name}", P{"name": name}))
		}
		path := filepath.Join(root, name)
		if isFile(path) {
			if current, _, err := readText(path); err == nil && current == text {
				continue
			}
		}
		if err := writeFile(path, text); err != nil {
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
		if strings.Count(name, "/") <= 1 {
			if err := os.Remove(filepath.Join(root, name)); err != nil {
				return nil, osError(err)
			}
			changed = append(changed, name)
		}
	}
	return changed, nil
}

func exportMarkdown(a *args, s *Server) (int, error) {
	status, answer, err := s.request("/api/project/export/files?project="+quote(a.get("project")), nil, nil, 120*time.Second)
	if err != nil {
		return 0, err
	}
	if status != 200 {
		return 0, fail(tr("The server answered {status}: {detail}", P{"status": status, "detail": detailOf(answer)}))
	}
	files := answer.(*ojson.Object).Object("files")
	if files == nil {
		files = ojson.NewObject()
	}
	changed, err := writeExport(a.get("md"), files)
	if err != nil {
		return 0, err
	}
	fmt.Println(tr("Exported {count} files to {path}; changed: {changed}.",
		P{"count": files.Len(), "path": a.get("md"), "changed": len(changed)}))
	fmt.Println(tr("The files hold no tokens or agent connections. Import them elsewhere with tenetmap import {path}.",
		P{"path": a.get("md")}))
	return 0, nil
}

func export(a *args) (int, error) {
	s, err := newServer(a.get("server"))
	if err != nil {
		return 0, err
	}
	if a.has("md") {
		return exportMarkdown(a, s)
	}
	status, answer, err := s.request("/api/project/export?project="+quote(a.get("project")), nil, nil, 120*time.Second)
	if err != nil {
		return 0, err
	}
	if status != 200 {
		return 0, fail(tr("The server answered {status}: {detail}", P{"status": status, "detail": detailOf(answer)}))
	}
	document := answer.(*ojson.Object)
	project := document.Object("project")
	text := ojson.Dumps(document, 1) + "\n"
	if a.get("output") == "-" {
		fmt.Print(text)
		return 0, nil
	}
	path := a.get("output")
	if path == "" {
		path = fmt.Sprintf("%s-r%s.json", pyStr(project.Value("id")), pyStr(project.Value("revision")))
	}
	if exists(path) && !a.flags["force"] {
		return 0, fail(tr("The file {path} already exists. Give another file in --output or add --force.",
			P{"path": pyPath(path)}))
	}
	if err := writeFile(path, text); err != nil {
		return 0, err
	}
	drafts := document.List("drafts")
	pending := 0
	for _, d := range drafts {
		if o, ok := d.(*ojson.Object); ok && o.Value("status") == "pending" {
			pending++
		}
	}
	info := ojson.NewObject().
		Set("project_id", project.Value("id")).Set("name", project.Value("name")).Set("revision", project.Value("revision")).
		Set("nodes", len(project.List("nodes"))).Set("edges", len(project.List("edges"))).
		Set("tasks", len(project.List("tasks"))).Set("history", len(project.List("history"))).
		Set("drafts", len(drafts)).Set("pending", pending).Set("results", len(document.List("results")))
	fmt.Println(tr("Saved {path}: {summary}.", P{"path": pyPath(path), "summary": describe(info)}))
	fmt.Println(tr("The file holds no tokens or agent connections. Restore it with tenetmap import."))
	return 0, nil
}

func importFile(a *args) (int, error) {
	s, err := newServer(a.get("server"))
	if err != nil {
		return 0, err
	}
	file := a.get("file")
	source := file
	if isDir(source) { // a directory written by tenetmap export --md
		source = filepath.Join(source, "project.json")
	}
	cannotRead := func(err any) error {
		return fail(tr("Cannot read the file {file}: {error}", P{"file": file, "error": err}))
	}
	var text string
	if strings.ToLower(pySuffix(source)) == ".zip" { // the zip of the Export button
		archive, err := zip.OpenReader(source)
		if err != nil {
			if pe, ok := osError(err).(*connError); ok && isPathError(err) {
				return 0, cannotRead(pe.err)
			}
			return 0, cannotRead("File is not a zip file")
		}
		defer archive.Close()
		var names []string
		for _, f := range archive.File {
			parts := strings.Split(f.Name, "/")
			if parts[len(parts)-1] == "project.json" {
				names = append(names, f.Name)
			}
		}
		if len(names) == 0 {
			return 0, fail(tr("The zip {file} holds no project.json.", P{"file": file}))
		}
		sort.Strings(names)
		shortest := names[0]
		for _, n := range names {
			if len([]rune(n)) < len([]rune(shortest)) {
				shortest = n
			}
		}
		for _, f := range archive.File {
			if f.Name == shortest {
				r, err := f.Open()
				if err != nil {
					return 0, cannotRead(err)
				}
				data, err := io.ReadAll(r)
				r.Close()
				if err != nil {
					return 0, cannotRead(err)
				}
				text = string(data)
				break
			}
		}
	} else {
		data, ok, err := readText(source)
		if err != nil {
			return 0, cannotRead(err.(*connError).err)
		}
		if !ok {
			return 0, cannotRead(fmt.Sprintf("[Errno 2] No such file or directory: %s", pyRepr(source)))
		}
		text = data
	}
	document, err := ojson.Loads([]byte(text))
	if err != nil {
		return 0, cannotRead(err)
	}
	var query [][2]string
	if v := a.get("as_id"); v != "" {
		query = append(query, [2]string{"as", v})
	}
	if v := a.get("name"); v != "" {
		query = append(query, [2]string{"name", v})
	}
	if a.flags["dry_run"] {
		query = append(query, [2]string{"dry_run", "1"})
	}
	path := "/api/project/import"
	if len(query) > 0 {
		path += "?" + urlencode(query)
	}
	info, err := s.post(path, document, 300*time.Second)
	if err != nil {
		return 0, err
	}
	if a.flags["dry_run"] {
		fmt.Println(tr("The file is valid. The import would add {summary}. Nothing was saved.", P{"summary": describe(info)}))
		return 0, nil
	}
	fmt.Println(tr("Imported {summary}.", P{"summary": describe(info)}))
	if truthy(info.Value("new_draft_ids")) {
		fmt.Println(tr("This is a copy under a new ID, so its drafts got new IDs, and the history and questions point to " +
			"them."))
	}
	fmt.Println(tr("Project: {url}", P{"url": s.url + "/?project=" + quote(pyStr(info.Value("project_id")))}))
	return 0, nil
}

func isPathError(err error) bool {
	_, ok := err.(*fs.PathError)
	return ok
}

// pySuffix is pathlib's Path.suffix.
func pySuffix(path string) string {
	name := filepath.Base(path)
	if i := strings.LastIndex(name, "."); i > 0 && i < len(name)-1 {
		return name[i:]
	}
	return ""
}

// pyPath is str(Path(path)): repeated slashes and "." parts go, ".." stays.
func pyPath(path string) string {
	if path == "" {
		return "."
	}
	abs := strings.HasPrefix(path, "/")
	var parts []string
	for _, p := range strings.Split(path, "/") {
		if p != "" && p != "." {
			parts = append(parts, p)
		}
	}
	joined := strings.Join(parts, "/")
	if abs {
		if strings.HasPrefix(path, "//") && !strings.HasPrefix(path, "///") {
			return "//" + joined
		}
		return "/" + joined
	}
	if joined == "" {
		return "."
	}
	return joined
}
