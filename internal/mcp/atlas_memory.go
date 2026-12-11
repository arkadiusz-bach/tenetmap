package mcp

import (
	"context"
	"errors"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// callMemory serves the memory tool: notes agents keep for each other, and rule-to-code anchors. An agent changes
// or deletes only the notes it wrote; anyone may resolve one.
func callMemory(ctx context.Context, st *atlas.Store, a jsonval.Dict, actor, project string) (any, error) {
	arg := a.Value
	switch action := strOpt(arg("action")); action {
	case "query":
		// The digest and the session hook hand out notes by id, the digest with their content cut: memory_id reads
		// that note whole, whatever its status, in the shape of any query.
		if id := strOpt(arg("memory_id")); id != "" {
			m, err := st.GetMemory(ctx, project, id)
			if err != nil {
				return nil, toolError(err)
			}
			return toPyValue(map[string]any{"count": 1, "truncated": false, "memories": []*atlas.Memory{m}})
		}
		status := strOpt(arg("status"))
		switch status {
		case "":
			status = atlas.MemoryActive
		case "all":
			status = ""
		}
		limit := min(intArg(arg("limit"), 25), 100)
		res, err := st.ListMemories(ctx, project, atlas.MemoryQuery{Scope: strOpt(arg("scope")),
			Category: strOpt(arg("category")), TaskID: strOpt(arg("task_id")), ElementID: strOpt(arg("element_id")),
			Status: status, Query: strOpt(arg("query")), Limit: limit + 1})
		if err != nil {
			return nil, toolError(err)
		}
		truncated := len(res) > limit
		if truncated {
			res = res[:limit]
		}
		return toPyValue(map[string]any{"count": len(res), "truncated": truncated, "memories": res})

	case "save":
		title := strOpt(arg("title"))
		content := strOpt(arg("content"))
		if title == "" || content == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give a title and content to save a memory."))
		}
		if err := RequireProject(ctx, project); err != nil {
			return nil, err
		}
		memScope := strOpt(arg("scope"))
		if memScope == "" {
			memScope = "long_term"
		}
		conf := strOpt(arg("confidence"))
		if conf == "" {
			conf = "inferred"
		}
		res, err := st.SaveMemory(ctx, atlas.SaveMemoryInput{
			ProjectID:    project,
			Scope:        memScope,
			Category:     strOpt(arg("category")),
			Title:        title,
			Content:      content,
			RelatedPaths: strList(arg("related_paths")),
			Tags:         strList(arg("tags")),
			TaskID:       strOpt(arg("task_id")),
			ElementID:    strOpt(arg("element_id")),
			TTLMinutes:   intArg(arg("ttl_minutes"), 0),
			Confidence:   conf,
			Pinned:       boolOpt(arg("pinned")),
			CreatedBy:    actor,
		})
		if err != nil {
			return nil, toolError(err)
		}
		return toPyValue(res)

	case "update", "delete":
		id := strOpt(arg("memory_id"))
		if id == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the memory_id of the memory."))
		}
		m, err := st.GetMemory(ctx, project, id)
		if err != nil {
			return nil, toolError(err)
		}
		if m.CreatedBy != actor {
			return nil, apperr.Forbiddenf(i18n.T(ctx, "Only {author}, who wrote this memory, can change or delete it. "+
				"Resolve it with action resolve, or save a new memory.", i18n.P{"author": m.CreatedBy}))
		}
		if action == "delete" {
			if _, err := st.DeleteMemory(ctx, project, id); err != nil {
				return nil, toolError(err)
			}
			return toPyValue(map[string]any{"deleted": true, "id": id})
		}
		res, err := st.UpdateMemory(ctx, project, id, memoryPatch(a), actor)
		if err != nil {
			return nil, toolError(err)
		}
		return toPyValue(res)

	case "resolve":
		id := strOpt(arg("memory_id"))
		if id == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the memory_id of the memory."))
		}
		res, err := st.ResolveMemory(ctx, project, id, actor)
		if err != nil {
			return nil, toolError(err)
		}
		return toPyValue(res)

	case "anchor":
		res, err := st.UpsertCodeAnchor(ctx, atlas.UpsertCodeAnchorInput{
			ProjectID:   project,
			TargetType:  strOpt(arg("target_type")),
			TargetID:    strOpt(arg("target_id")),
			Path:        strOpt(arg("path")),
			Symbol:      strOpt(arg("symbol")),
			VerifiedSHA: strOpt(arg("verified_sha")),
			Note:        strOpt(arg("note")),
			CreatedBy:   actor,
		})
		if err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		return toPyValue(res)

	case "unanchor":
		id := strOpt(arg("anchor_id"))
		if id == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the anchor_id of the anchor."))
		}
		if err := st.DeleteCodeAnchor(ctx, project, id); err != nil {
			return nil, apperr.Invalidf(err.Error())
		}
		return toPyValue(map[string]any{"deleted": true, "id": id})

	default:
		return nil, apperr.Invalidf(i18n.T(ctx, "Unknown action {action} of the memory tool.", i18n.P{"action": action}))
	}
}

// memoryPatch is the change an update asks for: only the arguments given, so an agent can fix one field.
func memoryPatch(a jsonval.Dict) atlas.MemoryPatch {
	text := func(key string) *string {
		if v, ok := a.Get(key); ok {
			s := strOpt(v)
			return &s
		}
		return nil
	}
	list := func(key string) *[]string {
		if v, ok := a.Get(key); ok {
			l := strList(v)
			if l == nil {
				l = []string{}
			}
			return &l
		}
		return nil
	}
	p := atlas.MemoryPatch{Title: text("title"), Content: text("content"), Category: text("category"),
		Scope: text("scope"), Tags: list("tags"), RelatedPaths: list("related_paths"), TaskID: text("task_id"),
		ElementID: text("element_id"), Confidence: text("confidence")}
	if v, ok := a.Get("ttl_minutes"); ok {
		n := intArg(v, 0)
		p.TTLMinutes = &n
	}
	if v, ok := a.Get("pinned"); ok {
		b := boolOpt(v)
		p.Pinned = &b
	}
	return p
}

// toolError keeps the kind of an app error and makes any other Atlas error an invalid call, as the older Atlas tools
// do, so the agent reads the message instead of a server error.
func toolError(err error) error {
	var e *apperr.Error
	if errors.As(err, &e) {
		return err
	}
	return apperr.Invalidf(err.Error())
}

// RequireProject refuses a write of knowledge for a project the map does not have: nobody would ever see it.
func RequireProject(ctx context.Context, project string) error {
	key, err := store.ID(ctx, project)
	if err != nil {
		return err
	}
	var row jsonval.Dict
	err = store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		row, err = store.Row(tx, "SELECT id FROM projects WHERE id=?", key)
		return err
	})
	if err != nil {
		return err
	}
	if row == nil {
		return apperr.NotFoundf(i18n.T(ctx, "Project {project} not found.", i18n.P{"project": project}))
	}
	return nil
}
