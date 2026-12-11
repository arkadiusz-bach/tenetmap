package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/attachments"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// ExportWithFiles is Export with the files attached to the project's tasks, each with its content in base64 under
// "attachments". The export of a project to move it (tenetmap export, Export in the project menu) carries them; the
// copy of the project in a repository (repoexport) does not.
func ExportWithFiles(ctx context.Context, projectID string) (jsonval.Dict, error) {
	document, err := Export(ctx, projectID)
	if err != nil {
		return nil, err
	}
	items, err := attachments.List(ctx, jsonval.Str(document.Value("project").(jsonval.Dict).Value("id")), "")
	if err != nil {
		return nil, err
	}
	files := []any{}
	for _, item := range items {
		a := item.(jsonval.Dict)
		content, err := attachments.Content(ctx, a)
		if err != nil {
			return nil, err
		}
		files = append(files, jsonval.NewDict("id", a.Value("id"), "task_id", a.Value("task_id"), "name", a.Value("name"),
			"author", a.Value("author"), "created", a.Value("created"), "sha256", a.Value("sha256"),
			"data", base64.StdEncoding.EncodeToString(content)))
	}
	if len(files) > 0 {
		document.Set("attachments", files)
	}
	return document, nil
}

// file is an attachment of an export file, checked and decoded.
type file struct {
	id, taskID, name, author, created string
	content                           []byte
}

// files reads the attachments of an export file. Each must be complete, its content must match its SHA-256 and be of
// a type the app accepts, so an import cannot bring in what an upload would refuse.
func files(ctx context.Context, document any) ([]file, error) {
	d, _ := document.(jsonval.Dict)
	if d == nil {
		return nil, nil
	}
	list, err := objects(ctx, orDefault(d, "attachments", []any{}), "attachments")
	if err != nil {
		return nil, err
	}
	out := []file{}
	seen := map[string]bool{}
	for _, item := range list {
		text := func(key string) string {
			v, _ := item.Value(key).(string)
			return v
		}
		f := file{id: text("id"), taskID: text("task_id"), name: text("name"), author: text("author"), created: text("created")}
		data, isText := item.Value("data").(string)
		if !attachments.ValidID(f.id) || f.taskID == "" || !isText || seen[f.id] {
			return nil, invalid(ctx, "The export file has an invalid attachment.")
		}
		seen[f.id] = true
		if f.content, err = base64.StdEncoding.DecodeString(data); err != nil {
			return nil, invalid(ctx, "The export file has an invalid attachment.")
		}
		sum := sha256.Sum256(f.content)
		if want := text("sha256"); want != "" && want != hex.EncodeToString(sum[:]) {
			return nil, invalid(ctx, "Attachment {name} in the export file is damaged: its content does not match its "+
				"SHA-256.", i18n.P{"name": f.name})
		}
		if len(f.content) == 0 || int64(len(f.content)) > attachments.MaxFileBytes ||
			attachments.Detect(f.content, attachments.CleanName(f.name)) == "" {
			return nil, invalid(ctx, "Attachment {name} in the export file cannot be imported: it is empty, too large or "+
				"of a type the app does not take.", i18n.P{"name": f.name})
		}
		out = append(out, f)
	}
	return out, nil
}

// relink replaces the addresses of renamed attachments in every text of a value: comments and descriptions link
// them as /api/attachments/<id> inside their Markdown.
func relink(value any, renames map[string]string) any {
	if len(renames) == 0 {
		return value
	}
	pairs := []string{}
	for old, id := range renames {
		pairs = append(pairs, attachments.URLPrefix+old, attachments.URLPrefix+id)
	}
	replacer := strings.NewReplacer(pairs...)
	var walk func(any) any
	walk = func(value any) any {
		switch v := value.(type) {
		case string:
			return replacer.Replace(v)
		case []any:
			out := make([]any, len(v))
			for i, x := range v {
				out[i] = walk(x)
			}
			return out
		case jsonval.Dict:
			out := ojson.NewObject()
			for _, k := range v.Keys() {
				out.Set(k, walk(v.Value(k)))
			}
			return out
		}
		return value
	}
	return walk(value)
}

// addFiles stores the attachments of an import in the transaction of the import and answers the ids it stored, which
// the caller discards when the transaction rolls back.
func addFiles(ctx context.Context, tx *store.Tx, projectID string, list []file) ([]string, error) {
	added := []string{}
	for _, f := range list {
		if _, err := attachments.AddTx(ctx, tx, attachments.New{ID: f.id, ProjectID: projectID, TaskID: f.taskID,
			Name: f.name, Author: f.author, Created: f.created, Content: f.content}); err != nil {
			return added, err
		}
		added = append(added, f.id)
	}
	return added, nil
}

// takenFiles counts the attachments of an import whose ids this database has already.
func takenFiles(tx *store.Tx, list []file) (int64, error) {
	var taken int64
	for _, f := range list {
		row, err := store.Row(tx, "SELECT 1 AS found FROM attachments WHERE id=?", f.id)
		if err != nil {
			return 0, err
		}
		if row != nil {
			taken++
		}
	}
	return taken, nil
}
