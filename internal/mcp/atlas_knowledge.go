package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

const (
	// MaxHandoffChars is the longest handoff record_result takes.
	MaxHandoffChars = 8000
	// SessionKnowledgeChars bounds what SessionKnowledge adds to the session-start hook.
	SessionKnowledgeChars = 1500
	handoffTitleChars     = 120
	sessionTitleChars     = 120
)

// withAtlas runs a tool and, with Atlas on, hands the agent what is known about its work: the answers of get_task,
// claim_task and get_element_context get a knowledge key (atlas.Knowledge) when anything is known, and the handoff
// of record_result is saved as a note of the task. The answer is changed on a copy, and knowledge that cannot be read
// never fails the call; only a handoff that is too long refuses it, before anything is recorded.
func withAtlas(ctx context.Context, name string, a jsonval.Dict, actor string, run func() (any, error)) (any, error) {
	if !atlasEnabled {
		return run()
	}
	handoff := ""
	if name == "record_result" {
		if v, ok := a.Get("handoff"); ok && v != nil {
			text, isText := v.(string)
			if !isText || utf8.RuneCountInString(text) > MaxHandoffChars {
				return nil, apperr.Invalidf(i18n.T(ctx, "A handoff is text of at most {max} characters.",
					i18n.P{"max": MaxHandoffChars}))
			}
			handoff = strings.TrimSpace(text)
		}
	}
	out, err := run()
	res, isDict := out.(jsonval.Dict)
	if err != nil || !isDict || res == nil {
		return out, err
	}
	project, _ := a.Value("project_id").(string)
	switch name {
	case "get_task":
		if task, ok := res.Value("task").(jsonval.Dict); ok && task != nil {
			k, err := TaskKnowledge(ctx, project, task)
			return withKnowledge(res, k, err), nil
		}
	case "claim_task":
		k, err := TaskKnowledge(ctx, project, res)
		return withKnowledge(res, k, err), nil
	case "get_element_context":
		if element, ok := res.Value("element").(jsonval.Dict); ok && element != nil {
			id, _ := element.Value("id").(string)
			k, err := ElementKnowledge(ctx, project, id)
			return withKnowledge(res, k, err), nil
		}
	case "record_result":
		if handoff != "" {
			requestID, _ := a.Value("request_id").(string)
			return withHandoff(ctx, project, actor, requestID, handoff, res), nil
		}
	}
	return out, nil
}

// TaskKnowledge is what get_task and claim_task hand an agent under knowledge for a task of the project document:
// what is kept about the task, its parent task (key parent) and the elements of its anchors (which may be missing),
// then what is pinned, then the handoffs other tasks left on those elements. The owner's GET /api/atlas/knowledge
// answers the same object.
func TaskKnowledge(ctx context.Context, project string, task jsonval.Dict) (*atlas.Knowledge, error) {
	id, _ := task.Value("id").(string)
	parent, _ := task.Value("parent").(string)
	return readKnowledge(ctx, project, atlas.KnowledgeQuery{TaskID: id, ParentTaskID: parent,
		ElementIDs: knowledgeElements(store.StrList(task.Value("anchors")))})
}

// ElementKnowledge is what get_element_context hands an agent under knowledge for one element of the map.
func ElementKnowledge(ctx context.Context, project, element string) (*atlas.Knowledge, error) {
	return readKnowledge(ctx, project, atlas.KnowledgeQuery{ElementIDs: knowledgeElements([]string{element})})
}

// anchorElement is the id Atlas keeps knowledge of a task anchor's element under: the address of an anchor
// unit:<address>, any other anchor as it is. Both forms name one element, since an element of the System is the node
// or edge of the map with its address as id (internal/store/anchors.go), and the System's panel keeps the element's
// notes and code anchors under that id. anchorAddress of src/system.mjs is the same rule.
func anchorElement(anchor string) string {
	if store.IsUnitAnchor(anchor) {
		return strings.TrimPrefix(anchor, store.UnitAnchorPrefix)
	}
	return anchor
}

// knowledgeElements are the ids knowledge of these anchors or elements is read under: the id of each one's element
// and, for an element of the System, its unit: form as well, under which knowledge could be kept before it went by
// the element's id. What is kept stays as it was saved.
func knowledgeElements(anchors []string) []string {
	ids := make([]string, 0, len(anchors))
	for _, anchor := range anchors {
		id := anchorElement(anchor)
		ids = append(ids, id)
		if unit := store.UnitAnchorPrefix + id; store.IsUnitAnchor(unit) {
			ids = append(ids, unit)
		}
	}
	return ids
}

func readKnowledge(ctx context.Context, project string, q atlas.KnowledgeQuery) (*atlas.Knowledge, error) {
	st, err := atlas.Default()
	if err != nil {
		return nil, err
	}
	return st.Knowledge(ctx, project, q)
}

func copyDict(d jsonval.Dict) jsonval.Dict {
	out := ojson.NewObject()
	for _, k := range d.Keys() {
		out.Set(k, d.Value(k))
	}
	return out
}

// withKnowledge adds k to a copy of res; knowledge that could not be read, or is empty, leaves res as it is.
func withKnowledge(res jsonval.Dict, k *atlas.Knowledge, err error) jsonval.Dict {
	if err != nil || k.Empty() {
		return res
	}
	v, err := toPyValue(k)
	if err != nil {
		return res
	}
	return copyDict(res).Set("knowledge", v)
}

// withHandoff saves what the agent leaves for the next one as a long-term note of the task, linked to the element of
// its first anchor (anchorElement). Its id comes from the project, the task, the agent and the request, as the
// result's own key does, so a retried result keeps one note, and another agent that took the task over with the same
// request_id keeps its own.
func withHandoff(ctx context.Context, project, actor, requestID, text string, task jsonval.Dict) jsonval.Dict {
	taskID, _ := task.Value("id").(string)
	label, _ := task.Value("label").(string)
	if label == "" {
		label = taskID
	}
	element := ""
	if anchors := store.StrList(task.Value("anchors")); len(anchors) > 0 {
		element = anchorElement(anchors[0])
	}
	sum := sha256.Sum256([]byte(project + "\x00" + taskID + "\x00" + actor + "\x00" + requestID))
	out := copyDict(task)
	st, err := atlas.Default()
	if err == nil {
		var m *atlas.Memory
		m, err = st.SaveMemory(ctx, atlas.SaveMemoryInput{
			ID:         "mem_handoff_" + hex.EncodeToString(sum[:10]),
			ProjectID:  project,
			Scope:      "long_term",
			Category:   "handoff",
			Title:      cutRunes(i18n.T(ctx, "Handoff: {task}", i18n.P{"task": label}), handoffTitleChars),
			Content:    text,
			TaskID:     taskID,
			ElementID:  element,
			Confidence: "verified",
			CreatedBy:  actor,
		})
		if err == nil {
			return out.Set("handoff_memory_id", m.ID)
		}
	}
	return out.Set("handoff_error", i18n.T(ctx, "The result is recorded, but the handoff was not saved: {error}. "+
		"Save it with the memory tool, action save, category handoff.", i18n.P{"error": err.Error()}))
}

func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// SessionKnowledge is what a new session of an agent learns about the project's kept knowledge: the titles of the
// notes and pages pinned for every agent and how to read them, at most SessionKnowledgeChars characters. It is ""
// with Atlas off, when nothing is pinned, or when Atlas cannot answer. The server sets it as hooks.Knowledge.
func SessionKnowledge(ctx context.Context, projectID string) string {
	if !atlasEnabled || projectID == "" {
		return ""
	}
	st, err := atlas.Default()
	if err != nil {
		return ""
	}
	k, err := st.Knowledge(ctx, projectID, atlas.KnowledgeQuery{})
	if err != nil || k.Empty() {
		return ""
	}
	head := i18n.T(ctx, "Pinned knowledge of this project, kept by its agents and owner:")
	foot := i18n.T(ctx, "Read a note with the memory tool (action query) and a page with the wiki tool (action get). "+
		"get_task and claim_task add what concerns the task.")
	room := SessionKnowledgeChars - utf8.RuneCountInString(head) - utf8.RuneCountInString(foot) - 2
	var lines []string
	add := func(line string) {
		if n := utf8.RuneCountInString(line) + 1; n <= room {
			lines = append(lines, line)
			room -= n
		}
	}
	for _, n := range k.Notes {
		add("- " + cutRunes(n.Title, sessionTitleChars) + " (memory " + n.ID + ")")
	}
	for _, p := range k.Pages {
		add("- " + cutRunes(p.Title, sessionTitleChars) + " (wiki " + p.Slug + ")")
	}
	if len(lines) == 0 {
		return ""
	}
	return head + "\n" + strings.Join(lines, "\n") + "\n" + foot
}
