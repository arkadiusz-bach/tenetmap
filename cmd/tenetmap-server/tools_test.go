package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// backupNames are the paths in a backup of dir.
func backupNames(t *testing.T, dir string) map[string]string {
	t.Helper()
	var b bytes.Buffer
	if err := writeBackup(dir, &b); err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(&b)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	names := map[string]string{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		content, _ := io.ReadAll(tr)
		names[h.Name] = string(content)
	}
}

// The backup takes the attachments with the databases (TEN-132): inside the state folder as they are, and from a
// folder of their own (MAP_ATTACHMENTS_DIR) as the folder attachments of the state, where a restored server finds them.
func TestTheBackupTakesTheAttachments(t *testing.T) {
	state := t.TempDir()
	os.WriteFile(filepath.Join(state, "agent.token"), []byte("x\n"), 0o600)
	own := t.TempDir()
	os.MkdirAll(filepath.Join(own, "01"), 0o700)
	os.WriteFile(filepath.Join(own, "01", "0193a4b5-0000-7000-8000-000000000001"), []byte("picture"), 0o600)
	t.Setenv("MAP_ATTACHMENTS_DIR", own)
	names := backupNames(t, state)
	if names["./attachments/01/0193a4b5-0000-7000-8000-000000000001"] != "picture" {
		t.Fatalf("the attachments of their own folder are not in the backup: %v", names)
	}
	t.Setenv("MAP_ATTACHMENTS_DIR", filepath.Join(state, "attachments"))
	os.MkdirAll(filepath.Join(state, "attachments", "02"), 0o700)
	os.WriteFile(filepath.Join(state, "attachments", "02", "0193a4b5-0000-7000-8000-000000000002"), []byte("inside"), 0o600)
	names = backupNames(t, state)
	if names["./attachments/02/0193a4b5-0000-7000-8000-000000000002"] != "inside" {
		t.Fatalf("the attachments in the state folder are not in the backup: %v", names)
	}
}
