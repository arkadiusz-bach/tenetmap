package atlas

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"
)

// What a tool answer carries at most, so the knowledge handed to an agent stays a few kilobytes on any project.
const (
	KnowledgeNotes     = 8
	KnowledgePages     = 6
	KnowledgeArtifacts = 5
	// KnowledgeNoteChars is how much of a note's content is handed over; memory query reads the whole note.
	KnowledgeNoteChars = 600
	knowledgeElements  = 50
)

// KnowledgeQuery says what a piece of work concerns: a task, its parent task and the map elements it is about. All
// are optional; with none, Knowledge is what is pinned for every agent.
type KnowledgeQuery struct {
	TaskID       string
	ParentTaskID string
	ElementIDs   []string
}

// Knowledge is what the agents and the owner keep about a piece of work: notes, pages and artifacts linked to its
// task, parent task or elements, then what is pinned. Lists left empty are left out of the JSON.
type Knowledge struct {
	Notes     []KnowledgeNote     `json:"notes,omitempty"`
	Pages     []KnowledgePage     `json:"pages,omitempty"`
	Artifacts []KnowledgeArtifact `json:"artifacts,omitempty"`
}

// Empty reports whether there is nothing to hand over.
func (k *Knowledge) Empty() bool {
	return k == nil || len(k.Notes)+len(k.Pages)+len(k.Artifacts) == 0
}

// KnowledgeNote is an active note, its content cut to KnowledgeNoteChars characters (Truncated then).
type KnowledgeNote struct {
	ID        string `json:"id"`
	Category  string `json:"category"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated,omitempty"`
	TaskID    string `json:"taskId,omitempty"`
	ElementID string `json:"elementId,omitempty"`
	Pinned    bool   `json:"pinned,omitempty"`
	UpdatedBy string `json:"updatedBy"`
	UpdatedAt string `json:"updatedAt"`
}

// KnowledgePage is a page to read with the wiki tool.
type KnowledgePage struct {
	Slug      string `json:"slug"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Summary   string `json:"summary,omitempty"`
	UpdatedAt string `json:"updatedAt"`
}

// KnowledgeArtifact is the latest version of an artifact, to read with get_artifact.
type KnowledgeArtifact struct {
	Slug    string `json:"slug"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Version int    `json:"version"`
}

// The ranks of knowledgeRank; a row ranked unrelated is left out.
const (
	rankTask = iota
	rankParent
	rankElement
	rankPinned
	rankElementHandoff
	rankUnrelated
)

// knowledgeRank is an SQL expression ranking a row by why it concerns the work: its task, the parent task, one of
// its elements, pinned (when pinned is a column), a handoff of another task on one of its elements (when handoffs
// is set: rows with a category), or unrelated. Every result leaves a handoff on its task's first element, so a busy
// element gathers more of them than a digest holds; ranked after the pinned notes, they never push out what the
// owner pinned for every agent or the element's own decisions. Its arguments come first in the query.
func knowledgeRank(q KnowledgeQuery, elements []string, pinned, handoffs bool) (string, []any) {
	expr := `CASE WHEN ? <> '' AND task_id = ? THEN ` + strconv.Itoa(rankTask) +
		` WHEN ? <> '' AND task_id = ? THEN ` + strconv.Itoa(rankParent)
	args := []any{q.TaskID, q.TaskID, q.ParentTaskID, q.ParentTaskID}
	inElements := ""
	if len(elements) > 0 {
		inElements = `element_id IN (?` + strings.Repeat(`, ?`, len(elements)-1) + `)`
		expr += ` WHEN ` + inElements
		if handoffs {
			expr += ` AND category <> 'handoff'`
		}
		expr += ` THEN ` + strconv.Itoa(rankElement)
		for _, e := range elements {
			args = append(args, e)
		}
	}
	if pinned {
		expr += ` WHEN pinned = 1 THEN ` + strconv.Itoa(rankPinned)
	}
	if handoffs && inElements != "" {
		expr += ` WHEN ` + inElements + ` THEN ` + strconv.Itoa(rankElementHandoff)
		for _, e := range elements {
			args = append(args, e)
		}
	}
	return expr + ` ELSE ` + strconv.Itoa(rankUnrelated) + ` END`, args
}

// Knowledge is what concerns the work q describes, in the order task, parent task, elements, pinned, then the
// handoffs other tasks left on its elements, newest first within each, and bounded by KnowledgeNotes,
// KnowledgePages and KnowledgeArtifacts. It reads only the database: no git, so it is cheap enough for every
// get_task.
func (s *Store) Knowledge(ctx context.Context, projectID string, q KnowledgeQuery) (*Knowledge, error) {
	var elements []string
	seen := map[string]bool{}
	for _, e := range q.ElementIDs {
		if e = strings.TrimSpace(e); e != "" && !seen[e] && len(elements) < knowledgeElements {
			seen[e] = true
			elements = append(elements, e)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := &Knowledge{}

	rank, args := knowledgeRank(q, elements, true, true)
	rows, err := s.db.QueryContext(ctx, `SELECT id, category, title, content, task_id, element_id, pinned,
		   CASE WHEN updated_by = '' THEN created_by ELSE updated_by END, updated_at
		 FROM (SELECT *, rowid AS rid, `+rank+` AS why FROM memories
		       WHERE project_id = ? AND status = 'active' AND (ttl_expires_at = '' OR ttl_expires_at > ?))
		 WHERE why < ? ORDER BY why, updated_at DESC, rid DESC LIMIT ?`,
		append(args, projectID, nowISO(), rankUnrelated, KnowledgeNotes)...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n KnowledgeNote
		var pinned int
		if err := rows.Scan(&n.ID, &n.Category, &n.Title, &n.Content, &n.TaskID, &n.ElementID, &pinned, &n.UpdatedBy,
			&n.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		n.Pinned = pinned != 0
		if utf8.RuneCountInString(n.Content) > KnowledgeNoteChars {
			n.Content, n.Truncated = string([]rune(n.Content)[:KnowledgeNoteChars]), true
		}
		k.Notes = append(k.Notes, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	pageRank, pageArgs := knowledgeRank(q, elements, true, false)
	rows, err = s.db.QueryContext(ctx, `SELECT slug, kind, title, summary, updated_at
		 FROM (SELECT slug, kind, title, summary, updated_at, `+pageRank+` AS why FROM pages
		       WHERE project_id = ? AND archived_at = '')
		 WHERE why < ? ORDER BY why, updated_at DESC, slug LIMIT ?`,
		append(pageArgs, projectID, rankUnrelated, KnowledgePages)...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p KnowledgePage
		if err := rows.Scan(&p.Slug, &p.Kind, &p.Title, &p.Summary, &p.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		k.Pages = append(k.Pages, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Artifacts are not pinned: only those of the task, its parent or its elements, in their latest version.
	artRank, artArgs := knowledgeRank(q, elements, false, false)
	rows, err = s.db.QueryContext(ctx, `SELECT slug, kind, title, version
		 FROM (SELECT a.slug, a.kind, a.title, a.version, a.created_at, `+artRank+` AS why FROM artifacts a
		       WHERE a.project_id = ? AND a.version = (SELECT MAX(version) FROM artifacts l
		                                               WHERE l.project_id = a.project_id AND l.slug = a.slug))
		 WHERE why < ? ORDER BY why, created_at DESC, slug LIMIT ?`,
		append(artArgs, projectID, rankUnrelated, KnowledgeArtifacts)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a KnowledgeArtifact
		if err := rows.Scan(&a.Slug, &a.Kind, &a.Title, &a.Version); err != nil {
			return nil, err
		}
		k.Artifacts = append(k.Artifacts, a)
	}
	return k, rows.Err()
}
