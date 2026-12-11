package main

import (
	"archive/tar"
	"compress/gzip"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// health asks the server on this machine for /healthz: the check of the container, which has no curl.
func health(port string) int {
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, "tenetmap-server health:", err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "tenetmap-server health:", resp.Status)
		return 1
	}
	return 0
}

// backup writes the state folder as a tar.gz to stdout while the server keeps running. Each *.sqlite3 database is
// copied consistently with VACUUM INTO, its -wal, -shm and -journal files are left out; the rest is copied as it is.
func backup(dir string) int {
	if err := writeBackup(dir, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "tenetmap-server backup:", err)
		return 1
	}
	return 0
}

func writeBackup(dir string, out io.Writer) error {
	zw := gzip.NewWriter(out)
	tw := tar.NewWriter(zw)
	root, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(header(".", root, tar.TypeDir, 0)); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		if strings.HasSuffix(name, "-wal") || strings.HasSuffix(name, "-shm") || strings.HasSuffix(name, "-journal") {
			continue
		}
		path := filepath.Join(dir, name)
		if err := add(tw, path, "./"+name); err != nil {
			return err
		}
	}
	if extra := outsideAttachments(dir); extra != "" {
		if err := add(tw, extra, "./attachments"); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return zw.Close()
}

func add(tw *tar.Writer, path, name string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	switch {
	case info.IsDir():
		if err := tw.WriteHeader(header(name, info, tar.TypeDir, 0)); err != nil {
			return err
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := add(tw, filepath.Join(path, e.Name()), name+"/"+e.Name()); err != nil {
				return err
			}
		}
		return nil
	case !info.Mode().IsRegular():
		return nil // sockets, links and the like are not part of the state
	case strings.HasSuffix(name, ".sqlite3"):
		data, err := snapshot(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		h := header(name, info, tar.TypeReg, int64(len(data)))
		h.ModTime = time.Now()
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		_, err = tw.Write(data)
		return err
	default:
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := tw.WriteHeader(header(name, info, tar.TypeReg, info.Size())); err != nil {
			return err
		}
		_, err = io.CopyN(tw, f, info.Size())
		return err
	}
}

// snapshot is a consistent copy of a database, made by SQLite itself into a temporary file.
func snapshot(path string) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "tenetmap-backup-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(10000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	copyPath := filepath.Join(tmp, "copy.sqlite3")
	if _, err := db.Exec("VACUUM INTO ?", copyPath); err != nil {
		return nil, err
	}
	return os.ReadFile(copyPath)
}

func header(name string, info os.FileInfo, kind byte, size int64) *tar.Header {
	h := &tar.Header{Name: name, Typeflag: kind, Mode: int64(info.Mode().Perm()), Size: size, ModTime: info.ModTime(),
		Format: tar.FormatPAX}
	if uid, gid, ok := owner(info); ok {
		h.Uid, h.Gid = uid, gid
		if u, err := user.LookupId(strconv.Itoa(h.Uid)); err == nil {
			h.Uname = u.Username
		}
		if g, err := user.LookupGroupId(strconv.Itoa(h.Gid)); err == nil {
			h.Gname = g.Name
		}
	}
	return h
}

// outsideAttachments is the folder of the attachments (MAP_ATTACHMENTS_DIR) when it lies outside the state folder,
// so the backup takes it too, as the folder attachments of the state; "" when it is inside or not set. Restored, the
// state then holds the attachments where the server looks for them by default.
func outsideAttachments(stateDir string) string {
	folder := os.Getenv("MAP_ATTACHMENTS_DIR")
	if folder == "" {
		return ""
	}
	state, err1 := filepath.Abs(stateDir)
	abs, err2 := filepath.Abs(folder)
	if err1 != nil || err2 != nil {
		return ""
	}
	if rel, err := filepath.Rel(state, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return ""
	}
	if _, err := os.Stat(filepath.Join(state, "attachments")); err == nil {
		return "" // the state has a folder of that name already; it is in the backup as it is
	}
	return abs
}
