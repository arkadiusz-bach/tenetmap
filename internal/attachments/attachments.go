// Package attachments keeps the files that people and agents attach to tasks and comments: screenshots of a problem,
// logs, documents (TEN-132).
//
// An attachment belongs to one task of one project. Its bytes are in a Storage under an id the server gives (UUID
// v7), and the table attachments of map.sqlite3 keeps its name (only a label), type, size, SHA-256, author and time.
// A comment or a description shows an attachment by linking it in its Markdown: ![name](/api/attachments/<id>) for an
// image, [name](/api/attachments/<id>) for another file, as GitHub, Jira and Linear put a pasted screenshot into the
// text.
//
// The server decides the type by the content (the first bytes), never by the name or the type the client names:
// PNG, JPEG, GIF, WebP, PDF and UTF-8 text with the extension of a text file. SVG and HTML are refused, because a
// browser runs the scripts in them.
package attachments

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// Limits of the attachments. Variables, so the tests can make them small.
var (
	MaxFileBytes    int64 = 10 << 20  // one file
	MaxProjectBytes int64 = 500 << 20 // all the files of one project
)

// URLPrefix is the address of an attachment without its id; a text links an attachment as URLPrefix + id.
const URLPrefix = "/api/attachments/"

// MaxNameLength is the longest name kept, in characters.
const MaxNameLength = 200

func init() {
	store.DiscardAttachments = func(ids []string) { Discard(context.Background(), ids) }
}

var (
	mu      sync.RWMutex
	current Storage
	dir     string
)

// Configure sets the folder of the attachments: MAP_ATTACHMENTS_DIR when set, else the folder attachments in the
// state folder. The server calls it once at start.
func Configure(stateDir string) string {
	folder := os.Getenv("MAP_ATTACHMENTS_DIR")
	if folder == "" {
		folder = filepath.Join(stateDir, "attachments")
	}
	if abs, err := filepath.Abs(folder); err == nil {
		folder = abs
	}
	Use(Folder{Dir: folder}, folder)
	return folder
}

// Use sets the storage; folder is its local folder ("" for a storage that has none).
func Use(s Storage, folder string) {
	mu.Lock()
	defer mu.Unlock()
	current, dir = s, folder
}

// Dir is the local folder of the attachments, "" when the storage is not a folder.
func Dir() string {
	mu.RLock()
	defer mu.RUnlock()
	return dir
}

func storage(ctx context.Context) (Storage, error) {
	mu.RLock()
	defer mu.RUnlock()
	if current == nil {
		return nil, errors.New("attachments: no storage configured")
	}
	return current, nil
}

// NewID is a UUID version 7: the time in milliseconds, then random bits (RFC 9562), so ids sort by time.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	var ms [8]byte
	binary.BigEndian.PutUint64(ms[:], uint64(time.Now().UnixMilli()))
	copy(b[:6], ms[2:])
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// textExtensions are the names of text files that may be attached; text without one of them is refused, so a page of
// HTML cannot come in as text.
var textExtensions = map[string]string{
	".txt": "text/plain", ".md": "text/markdown", ".log": "text/plain", ".json": "application/json",
	".csv": "text/csv", ".yaml": "text/plain", ".yml": "text/plain", ".diff": "text/plain", ".patch": "text/plain",
}

// Detect is the type of a file by its content and, for text, the extension of its name. "" means not allowed.
func Detect(content []byte, name string) string {
	switch {
	case bytes.HasPrefix(content, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(content, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case bytes.HasPrefix(content, []byte("GIF87a")) || bytes.HasPrefix(content, []byte("GIF89a")):
		return "image/gif"
	case len(content) >= 12 && bytes.Equal(content[:4], []byte("RIFF")) && bytes.Equal(content[8:12], []byte("WEBP")):
		return "image/webp"
	case bytes.HasPrefix(content, []byte("%PDF-")):
		return "application/pdf"
	}
	mime, ok := textExtensions[strings.ToLower(filepath.Ext(name))]
	if !ok || !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		return ""
	}
	return mime
}

// IsImage tells whether a type is shown in the app as a picture.
func IsImage(mime string) bool { return strings.HasPrefix(mime, "image/") }

// CleanName is the name of a file as a label: the last part of a path, without control characters, at most
// MaxNameLength characters; "file" when nothing is left. It never names a file on the disk.
func CleanName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	name = strings.Trim(name, ".")
	if runes := []rune(name); len(runes) > MaxNameLength {
		ext := []rune(filepath.Ext(name))
		if len(ext) > 16 {
			ext = nil
		}
		name = string(runes[:MaxNameLength-len(ext)]) + string(ext)
	}
	if name == "" {
		return "file"
	}
	return name
}

func invalid(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Invalidf(i18n.T(ctx, text, params...))
}

// TooLarge is the error of a file over MaxFileBytes.
func TooLarge(ctx context.Context) error {
	return invalid(ctx, "The file is larger than {limit} MB.", i18n.P{"limit": MaxFileBytes >> 20})
}

// New is an attachment to add.
type New struct {
	ProjectID, TaskID, Name, Author string
	Content                         []byte
	// ID keeps the id of an imported attachment; "" gives a new one.
	ID string
	// Created keeps the time of an imported attachment; "" is now.
	Created string
}

// Add stores a file at a task: the type comes from the content, the limits are checked, the bytes go to the storage
// under a new id and the metadata to the database. It answers the attachment as List shows it.
func Add(ctx context.Context, a New) (jsonval.Dict, error) {
	return add(ctx, a, nil)
}

// AddTx is Add inside a transaction of the caller (the import of a project). When that transaction rolls back, the
// caller removes the files of the ids it added (Discard).
func AddTx(ctx context.Context, tx *store.Tx, a New) (jsonval.Dict, error) {
	return add(ctx, a, tx)
}

// Discard removes the stored files of ids whose rows were never saved.
func Discard(ctx context.Context, ids []string) {
	if s, err := storage(ctx); err == nil {
		for _, id := range ids {
			s.Delete(id)
		}
	}
}

func add(ctx context.Context, a New, tx *store.Tx) (jsonval.Dict, error) {
	name := CleanName(a.Name)
	size := int64(len(a.Content))
	if size == 0 {
		return nil, invalid(ctx, "The file is empty.")
	}
	if size > MaxFileBytes {
		return nil, TooLarge(ctx)
	}
	mime := Detect(a.Content, name)
	if mime == "" {
		return nil, invalid(ctx, "This type of file cannot be attached. Attach a PNG, JPEG, GIF or WebP picture, a PDF, "+
			"or a text file (.txt, .md, .log, .json, .csv, .yaml, .diff).")
	}
	s, err := storage(ctx)
	if err != nil {
		return nil, err
	}
	id := a.ID
	if id == "" {
		id = NewID()
	} else if !ValidID(id) {
		return nil, invalid(ctx, "Invalid attachment id {id}.", i18n.P{"id": id})
	}
	created := a.Created
	if created == "" {
		created = store.Now()
	}
	sum := sha256.Sum256(a.Content)
	row := jsonval.NewDict("id", id, "project_id", a.ProjectID, "task_id", a.TaskID, "name", name, "mime", mime,
		"size", size, "sha256", hex.EncodeToString(sum[:]), "author", a.Author, "created", created)
	stored := false
	insert := func(tx *store.Tx) error {
		used, err := store.Row(tx, "SELECT COALESCE(SUM(size),0) AS used FROM attachments WHERE project_id=?", a.ProjectID)
		if err != nil {
			return err
		}
		if jsonval.IntOr(used.Value("used"), 0)+size > MaxProjectBytes {
			return invalid(ctx, "The attachments of this project would take more than {limit} MB. Remove the ones that "+
				"are no longer needed.", i18n.P{"limit": MaxProjectBytes >> 20})
		}
		taken, err := store.Row(tx, "SELECT 1 AS found FROM attachments WHERE id=?", id)
		if err != nil {
			return err
		}
		if taken != nil {
			return apperr.Conflictf(i18n.T(ctx, "Attachment {id} already exists.", i18n.P{"id": id}))
		}
		if err := s.Put(id, a.Content); err != nil {
			return err
		}
		stored = true
		_, err = tx.Exec("INSERT INTO attachments(id,project_id,task_id,name,mime,size,sha256,author,created) "+
			"VALUES(?,?,?,?,?,?,?,?,?)", id, a.ProjectID, a.TaskID, name, mime, size, row.Value("sha256"), a.Author, created)
		return err
	}
	if tx != nil {
		err = insert(tx)
	} else {
		err = store.Transaction(ctx, true, insert)
	}
	if err != nil {
		if stored {
			s.Delete(id) // the row was not saved, so the file goes too
		}
		return nil, err
	}
	return describe(row), nil
}

// describe adds what a reader needs to an attachment row: its address and the Markdown that shows it in a text.
func describe(row jsonval.Dict) jsonval.Dict {
	out := ojson.NewObject()
	for _, k := range []string{"id", "project_id", "task_id", "name", "mime", "size", "sha256", "author", "created"} {
		out.Set(k, row.Value(k))
	}
	out.Set("url", URLPrefix+jsonval.Str(row.Value("id")))
	out.Set("markdown", Markdown(jsonval.Str(row.Value("name")), jsonval.Str(row.Value("id")), jsonval.Str(row.Value("mime"))))
	return out
}

// markdownLabel escapes the characters that would end the text of a Markdown link.
func markdownLabel(name string) string {
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`).Replace(name)
}

// Markdown is how a text shows an attachment: a picture for an image, a link for another file.
func Markdown(name, id, mime string) string {
	link := "[" + markdownLabel(name) + "](" + URLPrefix + id + ")"
	if IsImage(mime) {
		return "!" + link
	}
	return link
}

const columns = "id,project_id,task_id,name,mime,size,sha256,author,created"

// List are the attachments of a task, the oldest first; taskID "" lists the whole project.
func List(ctx context.Context, projectID, taskID string) ([]any, error) {
	out := []any{}
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		query, args := "SELECT "+columns+" FROM attachments WHERE project_id=?", []any{projectID}
		if taskID != "" {
			query += " AND task_id=?"
			args = append(args, taskID)
		}
		rows, err := store.Rows(tx, query+" ORDER BY created,id", args...)
		for _, row := range rows {
			out = append(out, describe(row))
		}
		return err
	})
	return out, err
}

// Get is one attachment, or a NotFound error.
func Get(ctx context.Context, id string) (jsonval.Dict, error) {
	var row jsonval.Dict
	if ValidID(id) {
		err := store.Transaction(ctx, false, func(tx *store.Tx) error {
			var err error
			row, err = store.Row(tx, "SELECT "+columns+" FROM attachments WHERE id=?", id)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	if row == nil {
		return nil, apperr.NotFoundf(i18n.T(ctx, "Attachment {id} not found.", i18n.P{"id": id}))
	}
	return describe(row), nil
}

// Content is the bytes of an attachment, checked against the SHA-256 stored when it came in.
func Content(ctx context.Context, a jsonval.Dict) ([]byte, error) {
	s, err := storage(ctx)
	if err != nil {
		return nil, err
	}
	r, err := s.Open(jsonval.Str(a.Value("id")))
	if errors.Is(err, ErrMissing) {
		return nil, apperr.NotFoundf(i18n.T(ctx, "The file of attachment {id} is missing from the storage.",
			i18n.P{"id": a.Value("id")}))
	}
	if err != nil {
		return nil, err
	}
	defer r.Close()
	content, err := io.ReadAll(io.LimitReader(r, MaxFileBytes*4+1))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(content)
	if hex.EncodeToString(sum[:]) != jsonval.Str(a.Value("sha256")) {
		return nil, fmt.Errorf("attachment %s: the content does not match its SHA-256", a.Value("id"))
	}
	return content, nil
}

// Delete removes an attachment of a project: its row, then its file.
func Delete(ctx context.Context, projectID, id string) (jsonval.Dict, error) {
	a, err := Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.Value("project_id") != projectID {
		return nil, apperr.NotFoundf(i18n.T(ctx, "Attachment {id} not found.", i18n.P{"id": id}))
	}
	s, err := storage(ctx)
	if err != nil {
		return nil, err
	}
	err = store.Transaction(ctx, true, func(tx *store.Tx) error {
		_, err := tx.Exec("DELETE FROM attachments WHERE id=?", id)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := s.Delete(id); err != nil {
		return nil, err
	}
	return a, nil
}
