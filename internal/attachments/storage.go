package attachments

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// Storage keeps the bytes of attachments under their ids. The database keeps everything else (name, type, size,
// author), so another storage (S3, MinIO) only has to implement these three calls.
type Storage interface {
	// Put stores the content under id. An id that is taken is an error: ids are never reused.
	Put(id string, content []byte) error
	// Open reads the content of id.
	Open(id string) (io.ReadCloser, error)
	// Delete removes id; an id that is not there is no error.
	Delete(id string) error
}

// ErrMissing is the content of an attachment that the storage does not have.
var ErrMissing = errors.New("attachment content missing")

// idPattern is the form of an id the server gives (UUID). Only such names reach the file system, so no name from a
// person or an agent can point outside the folder.
var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidID tells whether id has the form of an attachment id.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// Folder is a Storage in a local folder: one file per attachment, named by its id, in a subfolder of the first two
// characters of the id so that no folder grows too large.
type Folder struct{ Dir string }

func (f Folder) path(id string) (string, error) {
	if !ValidID(id) {
		return "", fmt.Errorf("invalid attachment id %q", id)
	}
	return filepath.Join(f.Dir, id[:2], id), nil
}

// Put writes the content to a temporary file and moves it into place, so a crash never leaves half a file under id.
func (f Folder) Put(id string, content []byte) error {
	path, err := f.path(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("attachment %s already exists", id)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".upload-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(content)
	if syncErr := tmp.Sync(); err == nil {
		err = syncErr
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o600)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

func (f Folder) Open(id string) (io.ReadCloser, error) {
	path, err := f.path(id)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrMissing
	}
	return file, err
}

func (f Folder) Delete(id string) error {
	path, err := f.path(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// CheckWritable makes the folder and writes and removes a file in it, so a server that cannot store attachments
// says so when it starts and not at the first upload.
func CheckWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("the attachments folder %s cannot be created: %w", dir, err)
	}
	probe, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return fmt.Errorf("the attachments folder %s is not writable: %w", dir, err)
	}
	probe.Close()
	return os.Remove(probe.Name())
}
