package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// osError turns a file error into the text Python gives for an OSError, e.g.
// "[Errno 2] No such file or directory: 'x.json'". The Python version reported such errors with
// the same line as a failed connection, so this one does too.
func osError(err error) error {
	if err == nil {
		return nil
	}
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	var errno syscall.Errno
	path := ""
	if errors.As(err, &pathErr) {
		path = pathErr.Path
	} else if errors.As(err, &linkErr) {
		path = linkErr.Old
	}
	if errors.As(err, &errno) {
		text := errno.Error()
		if text != "" {
			r := []rune(text)
			r[0] = unicode.ToUpper(r[0])
			text = string(r)
		}
		if path != "" {
			return &connError{fmt.Errorf("[Errno %d] %s: %s", int(errno), text, pyRepr(path))}
		}
		return &connError{fmt.Errorf("[Errno %d] %s", int(errno), text)}
	}
	return &connError{err}
}

// pyRepr is Python's repr() of a string, enough for file names.
func pyRepr(s string) string {
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", `\'`) + "'"
}

func repoRoot(directory string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", directory, "rev-parse", "--show-toplevel").Output()
	if err == nil {
		if top := strings.TrimSpace(string(out)); top != "" {
			return top
		}
	}
	return resolve(directory)
}

// universalNewlines reads text as Python's open() does by default: \r\n and \r become \n.
func universalNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// resolve is Path.resolve(): an absolute path with symbolic links resolved as far as they exist.
func resolve(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	// Resolve the part that exists and keep the rest.
	dir, rest := abs, ""
	for dir != filepath.Dir(dir) {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(real, rest)
		}
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = filepath.Dir(dir)
	}
	return abs
}

func homeDir() string {
	if h := os.Getenv("HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}

func configDir() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(homeDir(), ".config")
	}
	return filepath.Join(base, configName)
}

func headersFile(project, client string) string {
	return filepath.Join(configDir(), "headers", project+"--"+client+".json")
}

// headerLineFile holds the same token as a curl header line, which the session hooks send so the server
// knows the agent.
func headerLineFile(project, client string) string {
	return filepath.Join(configDir(), "headers", project+"--"+client+".header")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// readJSON reads an object from a JSON file; a missing file is an empty object.
func readJSON(path string) (*ojson.Object, error) {
	if !exists(path) {
		return ojson.NewObject(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, osError(err)
	}
	text := universalNewlines(string(data))
	if text == "" {
		text = "{}"
	}
	value, err := ojson.Loads([]byte(text))
	if err != nil {
		return nil, fail(tr("{path} is not valid JSON ({error}). Fix it, then run the command again.",
			P{"path": path, "error": err}))
	}
	o, ok := value.(*ojson.Object)
	if !ok {
		return nil, fail(tr("{path} should hold a JSON object.", P{"path": path}))
	}
	return o, nil
}

func writePrivate(path, text string) error {
	// Like Path.mkdir(mode=0o700, parents=True): only the last directory gets 0700.
	dir := filepath.Dir(path)
	if err := os.MkdirAll(filepath.Dir(dir), 0o777); err != nil {
		return osError(err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return osError(err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return osError(err)
	}
	temp := path + ".tmp"
	f, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return osError(err)
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return osError(err)
	}
	if err := f.Close(); err != nil {
		return osError(err)
	}
	return osError(os.Rename(temp, path))
}

func writeFile(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return osError(err)
	}
	temp := path + ".tenetmap-tmp"
	if err := os.WriteFile(temp, []byte(text), 0o666); err != nil {
		return osError(err)
	}
	return osError(os.Rename(temp, path))
}

// readText reads a file as text, or returns ok false when it does not exist.
func readText(path string) (string, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return "", false, osError(err)
	}
	return universalNewlines(string(data)), true, nil
}
