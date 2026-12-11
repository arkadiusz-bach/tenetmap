package server

import (
	"context"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/attachments"
	"github.com/arkadiusz-bach/tenetmap/internal/auth"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// attachmentPath is the address of one attachment's file.
var attachmentPath = regexp.MustCompile(`^/api/attachments/([0-9a-f-]{36})$`)

// isAttachmentsPath tells whether a request goes to the attachments (TEN-132).
func isAttachmentsPath(path string) bool {
	return path == "/api/attachments" || path == "/api/attachments/delete" || attachmentPath.MatchString(path)
}

// attachments answers the requests of the attachments:
//
//	GET  /api/attachments?project_id=&task_id=      the attachments of a task (or of the project without task_id)
//	GET  /api/attachments/<id>                      the file; ?download=1 downloads a picture too
//	POST /api/attachments?project_id=&task_id=&name= the bytes of a new file as the body, any Content-Type
//	POST /api/attachments/delete                    {project_id, id}
//
// Reading needs read access to the project of the attachment, writing what every write of the app needs.
func (s *Server) attachments(ctx context.Context, r *http.Request, path string, q query, post bool) (*answer, error) {
	if r.Method == http.MethodPut {
		return unsupported(r.Method), nil
	}
	if !post {
		if path == "/api/attachments" {
			project := q.must("project_id")
			if err := s.checkProjectAccess(ctx, project, false); err != nil {
				return nil, err
			}
			task, _ := q.get("task_id")
			items, err := attachments.List(ctx, project, task)
			if err != nil {
				return nil, err
			}
			return data(200, jsonval.NewDict("items", items)), nil
		}
		m := attachmentPath.FindStringSubmatch(path)
		if m == nil {
			return failure(404, i18n.T(ctx, "Not found.")), nil
		}
		return s.attachmentFile(ctx, m[1], q)
	}
	if a, err := s.writeGate(ctx, r); a != nil || err != nil {
		return a, err
	}
	switch path {
	case "/api/attachments":
		return s.upload(ctx, r, q)
	case "/api/attachments/delete":
		value, err := body(ctx, r, 10_000)
		if err != nil {
			return nil, err
		}
		d, ok := value.(jsonval.Dict)
		if !ok {
			return nil, apperr.Invalidf(i18n.T(ctx, "Expected a JSON object."))
		}
		project := jsonval.Str(field(d, "project_id"))
		if err := s.checkProjectAccess(ctx, project, true); err != nil {
			return nil, err
		}
		removed, err := attachments.Delete(ctx, project, jsonval.Str(field(d, "id")))
		if err != nil {
			return nil, err
		}
		return data(200, removed), nil
	}
	return failure(405, i18n.T(ctx, "Unsupported method."), [2]string{"Allow", "GET"}), nil
}

// upload stores the body of the request as a file at a task.
func (s *Server) upload(ctx context.Context, r *http.Request, q query) (*answer, error) {
	project, taskID := q.must("project_id"), q.must("task_id")
	if err := s.checkProjectAccess(ctx, project, true); err != nil {
		return nil, err
	}
	project, err := store.ID(ctx, project)
	if err != nil {
		return nil, err
	}
	mapData, err := store.MapData(ctx, project)
	if err != nil {
		return nil, err
	}
	task, err := store.Task(ctx, mapData, taskID)
	if err != nil {
		return nil, err
	}
	if r.ContentLength > attachments.MaxFileBytes {
		return nil, attachments.TooLarge(ctx)
	}
	content, err := io.ReadAll(io.LimitReader(r.Body, attachments.MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > attachments.MaxFileBytes {
		return nil, attachments.TooLarge(ctx)
	}
	name, _ := q.get("name")
	added, err := attachments.Add(ctx, attachments.New{ProjectID: project, TaskID: jsonval.Str(task.Value("id")),
		Name: name, Author: ownerName(ctx), Content: content})
	if err != nil {
		return nil, err
	}
	return data(200, added), nil
}

// attachmentFile serves the bytes of an attachment. Only a picture is shown in the browser; every other file is
// downloaded. Nothing it serves can run a script: the type comes from the content (SVG and HTML are never taken), the
// browser may not guess another (nosniff), and the page of the file is a sandbox without any source.
func (s *Server) attachmentFile(ctx context.Context, id string, q query) (*answer, error) {
	a, err := attachments.Get(ctx, id)
	if notFound(err) {
		return failure(404, err.Error()), nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.checkProjectAccess(ctx, jsonval.Str(a.Value("project_id")), false); err != nil {
		return nil, err
	}
	content, err := attachments.Content(ctx, a)
	if notFound(err) {
		return failure(404, err.Error()), nil
	}
	if err != nil {
		return nil, err
	}
	kind := jsonval.Str(a.Value("mime"))
	_, download := q.get("download")
	return raw(200, content, servedType(kind),
		[2]string{"Content-Disposition", disposition(jsonval.Str(a.Value("name")), kind, download)},
		[2]string{"Content-Security-Policy", "default-src 'none'; sandbox"},
		[2]string{"Cache-Control", "private, max-age=31536000, immutable"},
		[2]string{"X-Attachment-Size", strconv.FormatInt(jsonval.IntOr(a.Value("size"), 0), 10)}), nil
}

// servedType is the Content-Type of a stored type: text always as UTF-8.
func servedType(kind string) string {
	switch kind {
	case "text/plain", "text/markdown", "text/csv":
		return kind + "; charset=utf-8"
	}
	return kind
}

// disposition shows a picture in place and downloads every other file, under the name it came with.
func disposition(name, kind string, download bool) string {
	how := "attachment"
	if attachments.IsImage(kind) && !download {
		how = "inline"
	}
	if value := mime.FormatMediaType(how, map[string]string{"filename": name}); value != "" {
		return value
	}
	return how
}

// writeGate is what every write of the app needs: with logins the principal (a session from the app's own page, or
// an API key with API access); without them a request from the local app.
func (s *Server) writeGate(ctx context.Context, r *http.Request) (*answer, error) {
	if s.authEnabled() {
		p := auth.FromContext(ctx)
		if p == nil {
			return failure(401, i18n.T(ctx, "Authentication is required."), [2]string{"WWW-Authenticate", "Bearer"}), nil
		}
		if p.AuthType == "cookie" && !s.validOrigin(r) {
			return nil, denied{i18n.T(ctx, "Invalid request origin.")}
		}
		if p.IsAgent && !p.HasScope("api") {
			return nil, denied{i18n.T(ctx, "This API key does not include API write access.")}
		}
		return nil, nil
	}
	// The loopback UI belongs to the local user. Browser writes must originate from that UI. MCP credentials
	// authorize only /mcp.
	if !owner(r) || r.Header.Get("Origin") != "http://"+r.Host {
		return nil, denied{i18n.T(ctx, "This operation is available from the local app.")}
	}
	return nil, nil
}

// mcpBodyLimit is the largest MCP request: 4 MB, or more when add_attachment carries a file of the largest size in
// base64 (a third larger than the file).
func mcpBodyLimit() int64 {
	return max(4_000_000, attachments.MaxFileBytes*4/3+1_000_000)
}
