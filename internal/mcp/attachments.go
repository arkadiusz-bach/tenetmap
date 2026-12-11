package mcp

import (
	"context"
	"encoding/base64"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/attachments"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// Content is a tool's answer as MCP content blocks, sent as they are instead of one block of JSON text: get_attachment
// answers a picture as an image block that the agent can look at.
type Content []any

// attachmentTool runs the tools of the attachments (TEN-132).
func attachmentTool(ctx context.Context, name string, a jsonval.Dict, actor, project string) (any, error) {
	switch name {
	case "list_attachments":
		task, err := taskOf(ctx, project, a.Value("task_id"))
		if err != nil {
			return nil, err
		}
		items, err := attachments.List(ctx, project, jsonval.Str(task.Value("id")))
		if err != nil {
			return nil, err
		}
		return jsonval.NewDict("project_id", project, "task_id", task.Value("id"), "items", items), nil
	case "get_attachment":
		id := jsonval.Str(a.Value("attachment_id"))
		id = strings.TrimPrefix(strings.TrimSpace(id), attachments.URLPrefix)
		item, err := attachments.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		// An attachment of another project is not found, so a connection of one project learns nothing of another.
		if item.Value("project_id") != project {
			return nil, apperr.NotFoundf(i18n.T(ctx, "Attachment {id} not found.", i18n.P{"id": id}))
		}
		content, err := attachments.Content(ctx, item)
		if err != nil {
			return nil, err
		}
		kind := jsonval.Str(item.Value("mime"))
		blocks := Content{jsonval.NewDict("type", "text", "text", ojson.Dumps(item, -1))}
		switch {
		case attachments.IsImage(kind):
			blocks = append(blocks, jsonval.NewDict("type", "image", "data", base64.StdEncoding.EncodeToString(content),
				"mimeType", kind))
		case strings.HasPrefix(kind, "text/") || kind == "application/json":
			blocks = append(blocks, jsonval.NewDict("type", "text", "text", string(content)))
		default:
			blocks = append(blocks, jsonval.NewDict("type", "resource", "resource", jsonval.NewDict(
				"uri", "tenetmap:"+attachments.URLPrefix+id, "mimeType", kind,
				"blob", base64.StdEncoding.EncodeToString(content))))
		}
		return blocks, nil
	case "add_attachment":
		task, err := taskOf(ctx, project, a.Value("task_id"))
		if err != nil {
			return nil, err
		}
		content, err := decodeBase64(ctx, jsonval.Str(a.Value("data")))
		if err != nil {
			return nil, err
		}
		return attachments.Add(ctx, attachments.New{ProjectID: project, TaskID: jsonval.Str(task.Value("id")),
			Name: jsonval.Str(a.Value("name")), Author: actor, Content: content})
	}
	return nil, apperr.Invalidf("Unknown tool")
}

func taskOf(ctx context.Context, project string, taskID any) (jsonval.Dict, error) {
	data, err := store.MapData(ctx, project)
	if err != nil {
		return nil, err
	}
	return store.Task(ctx, data, taskID)
}

// decodeBase64 reads the data of add_attachment: standard or URL base64, with or without padding, line breaks, or a
// data: URL prefix. A file over the limit is refused before it is decoded.
func decodeBase64(ctx context.Context, text string) ([]byte, error) {
	if strings.HasPrefix(text, "data:") {
		if _, rest, ok := strings.Cut(text, ","); ok {
			text = rest
		}
	}
	text = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, text)
	if int64(len(text))/4*3 > attachments.MaxFileBytes+3 {
		return nil, attachments.TooLarge(ctx)
	}
	text = strings.TrimRight(text, "=")
	if strings.ContainsAny(text, "-_") {
		text = strings.NewReplacer("-", "+", "_", "/").Replace(text)
	}
	content, err := base64.RawStdEncoding.DecodeString(text)
	if err != nil {
		return nil, apperr.Invalidf(i18n.T(ctx, "The data of the file is not valid base64."))
	}
	return content, nil
}
