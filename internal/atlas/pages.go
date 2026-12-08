package atlas

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
)

// Pages are long Markdown documents kept in Atlas with all their revisions: the wiki agents keep current (kind
// wiki) and the project's documentation for people and agents (kind doc). Unlike the repository wiki (wiki.go),
// which only reads Markdown files from git, pages are written through the app.
//
// A save that changes a page names the version it started from; when someone saved in between, it is refused, so
// two writers never overwrite each other silently. The owner can protect a page: agents then cannot change it.

// The kinds of a page.
const (
	PageWiki = "wiki"
	PageDoc  = "doc"
)

// MaxPageBody is the largest body of a page, in bytes.
const MaxPageBody = 512 * 1024

const (
	maxPageSlug    = 120
	maxPageTitle   = 200
	maxPageSummary = 400
)

var (
	pageSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*(/[a-z0-9][a-z0-9_-]*)*$`)
	// Links in fenced code are examples, not links.
	fencedCodeRe = regexp.MustCompile("(?s)```.*?```|~~~.*?~~~")
	// [[slug]], [[slug|label]] and [[slug#heading]].
	pageLinkRe = regexp.MustCompile(`\[\[([^\[\]|#]+)(?:#[^\[\]|]*)?(?:\|[^\[\]]*)?\]\]`)
	// [label](wiki:slug) and [label](wiki:slug#heading).
	pageURLRe = regexp.MustCompile(`\]\(\s*wiki:([^)\s#]+)(?:#[^)\s]*)?\s*\)`)
)

var pageSchema = []string{
	`CREATE TABLE IF NOT EXISTS pages (
		id TEXT PRIMARY KEY,
		project_id TEXT NOT NULL,
		slug TEXT NOT NULL,
		kind TEXT NOT NULL,
		title TEXT NOT NULL,
		summary TEXT NOT NULL DEFAULT '',
		body TEXT NOT NULL,
		tags_json TEXT NOT NULL DEFAULT '[]',
		related_paths_json TEXT NOT NULL DEFAULT '[]',
		task_id TEXT NOT NULL DEFAULT '',
		element_id TEXT NOT NULL DEFAULT '',
		source_sha TEXT NOT NULL DEFAULT '',
		protected INTEGER NOT NULL DEFAULT 0,
		pinned INTEGER NOT NULL DEFAULT 0,
		version INTEGER NOT NULL,
		created_by TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_by TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		archived_at TEXT NOT NULL DEFAULT '',
		UNIQUE (project_id, slug)
	);`,
	// A revision of an append (appended = 1) holds only the text it added; GetPageVersion joins it to the body before.
	`CREATE TABLE IF NOT EXISTS page_revisions (
		page_id TEXT NOT NULL,
		version INTEGER NOT NULL,
		title TEXT NOT NULL,
		summary TEXT NOT NULL DEFAULT '',
		body TEXT NOT NULL,
		author TEXT NOT NULL,
		note TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		appended INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (page_id, version)
	);`,
	`CREATE TABLE IF NOT EXISTS page_links (
		project_id TEXT NOT NULL,
		from_slug TEXT NOT NULL,
		to_slug TEXT NOT NULL,
		PRIMARY KEY (project_id, from_slug, to_slug)
	);`,
	`CREATE INDEX IF NOT EXISTS idx_atlas_page_links_to ON page_links(project_id, to_slug);`,
}

// Page is a stored page. Answers to writes leave the body out.
type Page struct {
	ID           string   `json:"id"`
	ProjectID    string   `json:"projectId"`
	Slug         string   `json:"slug"`
	Kind         string   `json:"kind"`
	Title        string   `json:"title"`
	Summary      string   `json:"summary"`
	Body         string   `json:"body,omitempty"`
	Tags         []string `json:"tags"`
	RelatedPaths []string `json:"relatedPaths"`
	TaskID       string   `json:"taskId,omitempty"`
	ElementID    string   `json:"elementId,omitempty"`
	SourceSHA    string   `json:"sourceSha,omitempty"`
	Protected    bool     `json:"protected"`
	Pinned       bool     `json:"pinned"`
	Version      int      `json:"version"`
	CreatedBy    string   `json:"createdBy"`
	CreatedAt    string   `json:"createdAt"`
	UpdatedBy    string   `json:"updatedBy"`
	UpdatedAt    string   `json:"updatedAt"`
	ArchivedAt   string   `json:"archivedAt,omitempty"`
}

// PageRevisionsShown is how many revisions GetPage lists, newest first; older ones are read by version.
const PageRevisionsShown = 20

// PageDetail is a page as GetPage reads it: with the pages it links to and that link to it (existing ones only),
// its newest revisions without bodies and the count of all of them, and its git drift when the project has a
// repository.
type PageDetail struct {
	Page
	LinksTo       []string       `json:"linksTo"`
	LinkedBy      []string       `json:"linkedBy"`
	Revisions     []PageRevision `json:"revisions"`
	RevisionCount int            `json:"revisionCount"`
	Drift         *DriftStatus   `json:"drift,omitempty"`
}

// PageRevision is one saved version of a page. In the list of GetPage it has no title, summary or body.
type PageRevision struct {
	Slug      string `json:"slug,omitempty"`
	Version   int    `json:"version"`
	Title     string `json:"title,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Body      string `json:"body,omitempty"`
	Author    string `json:"author"`
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// PageSummary is a page in the catalog.
type PageSummary struct {
	Slug      string   `json:"slug"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Summary   string   `json:"summary"`
	Tags      []string `json:"tags"`
	Version   int      `json:"version"`
	UpdatedBy string   `json:"updatedBy"`
	UpdatedAt string   `json:"updatedAt"`
	Pinned    bool     `json:"pinned"`
	Protected bool     `json:"protected"`
	TaskID    string   `json:"taskId,omitempty"`
	ElementID string   `json:"elementId,omitempty"`
}

// PageChange is one entry of the change log: a revision of a page.
type PageChange struct {
	Slug      string `json:"slug"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Version   int    `json:"version"`
	Author    string `json:"author"`
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// SavePageInput is a save of a page, or (AppendPage) text to add at its end.
//
// Title and Body replace the stored ones; nil Summary, TaskID, ElementID, Tags or RelatedPaths and an empty Kind
// keep what the page has. BaseVersion is the version the writer read (0 for a new page).
type SavePageInput struct {
	ProjectID    string   `json:"projectId"`
	Slug         string   `json:"slug"`
	Kind         string   `json:"kind,omitempty"`
	Title        string   `json:"title"`
	Summary      *string  `json:"summary,omitempty"`
	Body         string   `json:"body"`
	Tags         []string `json:"tags,omitempty"`
	RelatedPaths []string `json:"relatedPaths,omitempty"`
	TaskID       *string  `json:"taskId,omitempty"`
	ElementID    *string  `json:"elementId,omitempty"`
	BaseVersion  int      `json:"baseVersion"`
	// Note says what changed, for the change log.
	Note string `json:"note,omitempty"`
	// Author is who writes; Agent marks an agent, whom a protected page refuses. The server sets both.
	Author string `json:"-"`
	Agent  bool   `json:"-"`
}

func validPageSlug(slug string) bool { return len(slug) <= maxPageSlug && pageSlugRe.MatchString(slug) }

func (in SavePageInput) validate(ctx context.Context) error {
	if in.ProjectID == "" {
		return invalid(ctx, "A page belongs to a project: give its projectId.")
	}
	if !validPageSlug(in.Slug) {
		return invalid(ctx, "A page slug is a lower-case path such as payments/retries: letters, digits, - and _, "+
			"at most 120 characters.")
	}
	if in.Kind != "" && in.Kind != PageWiki && in.Kind != PageDoc {
		return invalid(ctx, "The kind of a page is wiki or doc.")
	}
	if in.Title == "" || strings.TrimSpace(in.Body) == "" {
		return invalid(ctx, "A page needs a title and a body.")
	}
	if utf8.RuneCountInString(in.Title) > maxPageTitle {
		return invalid(ctx, "The title of a page can have at most 200 characters.")
	}
	if in.Summary != nil && utf8.RuneCountInString(strings.TrimSpace(*in.Summary)) > maxPageSummary {
		return invalid(ctx, "The summary of a page can have at most 400 characters.")
	}
	return checkPageBodySize(ctx, in.Body)
}

func checkPageBodySize(ctx context.Context, body string) error {
	if len(body) > MaxPageBody {
		// The size takes its plural form: Polish says 524 292 "bajty" but 524 300 "bajtów".
		return apperr.Invalidf(i18n.Nf(ctx,
			"The body of a page can have at most 512 KiB; this one has {count} byte. Split it into pages linked "+
				"with [[slug]].",
			"The body of a page can have at most 512 KiB; this one has {count} bytes. Split it into pages linked "+
				"with [[slug]].", int64(len(body))))
	}
	return nil
}

func protectedPage(ctx context.Context, slug string) error {
	return forbidden(ctx, "Page {slug} is protected: only the owner changes it. Leave what you know as a memory "+
		"(memory save), or ask the owner with ask_owner.", i18n.P{"slug": slug})
}

func pageNotFound(ctx context.Context, slug string) error {
	return notFound(ctx, "Page {slug} not found.", i18n.P{"slug": slug})
}

const pageColumns = `id, project_id, slug, kind, title, summary, body, tags_json, related_paths_json, task_id,
	element_id, source_sha, protected, pinned, version, created_by, created_at, updated_by, updated_at, archived_at`

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// loadPage is the page with slug in the project, archived or not; nil when there is none.
func loadPage(ctx context.Context, q rowQuerier, projectID, slug string) (*Page, error) {
	var p Page
	var tagStr, relStr string
	var protected, pinned int
	err := q.QueryRowContext(ctx, `SELECT `+pageColumns+` FROM pages WHERE project_id = ? AND slug = ?`, projectID, slug).
		Scan(&p.ID, &p.ProjectID, &p.Slug, &p.Kind, &p.Title, &p.Summary, &p.Body, &tagStr, &relStr, &p.TaskID,
			&p.ElementID, &p.SourceSHA, &protected, &pinned, &p.Version, &p.CreatedBy, &p.CreatedAt, &p.UpdatedBy,
			&p.UpdatedAt, &p.ArchivedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Protected, p.Pinned = protected != 0, pinned != 0
	p.Tags, p.RelatedPaths = jsonStrings(tagStr), jsonStrings(relStr)
	return &p, nil
}

func jsonStrings(raw string) []string {
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		out = []string{}
	}
	return out
}

// SavePage creates a page (version 1) or saves a new version of it. A page that exists is saved only from the
// version the writer read (BaseVersion); an archived page is restored by saving its slug again, from version 0 too.
func (s *Store) SavePage(ctx context.Context, in SavePageInput) (*Page, error) {
	in.ProjectID = strings.TrimSpace(in.ProjectID)
	in.Slug = strings.TrimSpace(in.Slug)
	in.Title = strings.TrimSpace(in.Title)
	if err := in.validate(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// The store has one connection, so this read comes before the transaction takes it.
	sourceSHA := ""
	if cfg, err := s.getRepoLocked(ctx, in.ProjectID); err == nil {
		sourceSHA = cfg.LastIndexedSHA
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	current, err := loadPage(ctx, tx, in.ProjectID, in.Slug)
	if err != nil {
		return nil, err
	}
	now := nowISO()
	p := Page{ID: makeID("page"), ProjectID: in.ProjectID, Slug: in.Slug, Kind: PageWiki, Tags: []string{},
		RelatedPaths: []string{}, CreatedBy: in.Author, CreatedAt: now}
	if current == nil {
		if in.BaseVersion != 0 {
			return nil, conflict(ctx, "Page {slug} does not exist. Save it without base_version to create it.",
				i18n.P{"slug": in.Slug})
		}
	} else {
		p = *current
		if in.Agent && p.Protected {
			return nil, protectedPage(ctx, p.Slug)
		}
		restoring := p.ArchivedAt != "" && in.BaseVersion == 0
		if !restoring && in.BaseVersion != p.Version {
			return nil, conflict(ctx, "Page {slug} is at version {version}, not {base}: someone saved it meanwhile. "+
				"Read it again with get, merge your change and save with base_version {version}.",
				i18n.P{"slug": p.Slug, "version": p.Version, "base": in.BaseVersion})
		}
		p.ArchivedAt = ""
	}
	if in.Kind != "" {
		p.Kind = in.Kind
	}
	p.Title, p.Body = in.Title, in.Body
	if in.Summary != nil {
		p.Summary = strings.TrimSpace(*in.Summary)
	}
	if in.Tags != nil {
		p.Tags = append([]string{}, in.Tags...)
	}
	if in.RelatedPaths != nil {
		p.RelatedPaths = append([]string{}, in.RelatedPaths...)
	}
	if in.TaskID != nil {
		p.TaskID = strings.TrimSpace(*in.TaskID)
	}
	if in.ElementID != nil {
		p.ElementID = strings.TrimSpace(*in.ElementID)
	}
	// Whoever saves a page wrote it against the code as last indexed.
	if sourceSHA != "" {
		p.SourceSHA = sourceSHA
	}
	p.Version++
	p.UpdatedBy, p.UpdatedAt = in.Author, now
	if err := writePage(ctx, tx, p, in.Note, current == nil, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	p.Body = ""
	return &p, nil
}

// AppendPage adds in.Body at the end of an existing page as a new version, without a base version: for logs and
// running notes, where writers only add.
func (s *Store) AppendPage(ctx context.Context, in SavePageInput) (*Page, error) {
	if strings.TrimSpace(in.Body) == "" {
		return nil, invalid(ctx, "Give the text to add to the page.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	current, err := loadPage(ctx, tx, strings.TrimSpace(in.ProjectID), strings.TrimSpace(in.Slug))
	if err != nil {
		return nil, err
	}
	if current == nil || current.ArchivedAt != "" {
		return nil, pageNotFound(ctx, in.Slug)
	}
	p := *current
	if in.Agent && p.Protected {
		return nil, protectedPage(ctx, p.Slug)
	}
	p.Body = appendedBody(p.Body, in.Body)
	if err := checkPageBodySize(ctx, p.Body); err != nil {
		return nil, err
	}
	p.Version++
	p.UpdatedBy, p.UpdatedAt = in.Author, nowISO()
	if err := writePage(ctx, tx, p, in.Note, false, &in.Body); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	p.Body = ""
	return &p, nil
}

// appendedBody is body with text added at its end, a blank line apart: what AppendPage stores as the page and
// GetPageVersion rebuilds from the revisions.
func appendedBody(body, text string) string {
	return strings.TrimRight(body, "\n") + "\n\n" + text
}

// writePage stores a version of a page: the page, its revision, its outgoing links and its search row. The revision
// holds the whole body, or for an append (added set) only the added text: a log that agents append to with every
// task then grows the database by what they add, not by the whole page each time.
func writePage(ctx context.Context, tx *sql.Tx, p Page, note string, isNew bool, added *string) error {
	tagBytes, _ := json.Marshal(p.Tags)
	relBytes, _ := json.Marshal(p.RelatedPaths)
	var err error
	if isNew {
		_, err = tx.ExecContext(ctx, `INSERT INTO pages (`+pageColumns+`)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.ID, p.ProjectID, p.Slug, p.Kind, p.Title, p.Summary, p.Body, string(tagBytes), string(relBytes), p.TaskID,
			p.ElementID, p.SourceSHA, boolInt(p.Protected), boolInt(p.Pinned), p.Version, p.CreatedBy, p.CreatedAt,
			p.UpdatedBy, p.UpdatedAt, p.ArchivedAt)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE pages SET kind = ?, title = ?, summary = ?, body = ?, tags_json = ?,
			   related_paths_json = ?, task_id = ?, element_id = ?, source_sha = ?, version = ?, updated_by = ?,
			   updated_at = ?, archived_at = ?
			 WHERE id = ?`,
			p.Kind, p.Title, p.Summary, p.Body, string(tagBytes), string(relBytes), p.TaskID, p.ElementID, p.SourceSHA,
			p.Version, p.UpdatedBy, p.UpdatedAt, p.ArchivedAt, p.ID)
	}
	if err != nil {
		return err
	}
	revision, appended := p.Body, 0
	if added != nil {
		revision, appended = *added, 1
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO page_revisions (page_id, version, title, summary, body, author, note,
		 created_at, appended) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Version, p.Title, p.Summary, revision, p.UpdatedBy, strings.TrimSpace(note), p.UpdatedAt,
		appended); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM page_links WHERE project_id = ? AND from_slug = ?`,
		p.ProjectID, p.Slug); err != nil {
		return err
	}
	for _, target := range pageLinks(p.Slug, p.Body) {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO page_links (project_id, from_slug, to_slug)
			 VALUES (?, ?, ?)`, p.ProjectID, p.Slug, target); err != nil {
			return err
		}
	}
	body := cutUTF8(p.Summary+"\n"+strings.Join(p.Tags, " ")+"\n"+p.Body, 64*1024)
	return upsertFTSExec(ctx, tx, "page", p.Slug, p.ProjectID, p.Title, p.Kind+" · "+p.Slug, body,
		map[string]any{"slug": p.Slug, "kind": p.Kind, "version": p.Version})
}

// pageLinks are the slugs a body links to with [[slug]], [[slug|label]] or [label](wiki:slug), outside fenced code,
// without the page itself, sorted.
func pageLinks(self, body string) []string {
	body = fencedCodeRe.ReplaceAllString(body, "")
	seen := map[string]bool{}
	var out []string
	for _, re := range []*regexp.Regexp{pageLinkRe, pageURLRe} {
		for _, m := range re.FindAllStringSubmatch(body, -1) {
			slug := strings.ToLower(strings.TrimSpace(m[1]))
			if slug != self && validPageSlug(slug) && !seen[slug] {
				seen[slug] = true
				out = append(out, slug)
			}
		}
	}
	sort.Strings(out)
	return out
}

// cutUTF8 is s cut to at most n bytes without splitting a character.
func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// GetPage is a page of the project with its links, its newest PageRevisionsShown revisions, the count of all of
// them, and its drift; archived pages are readable too.
func (s *Store) GetPage(ctx context.Context, projectID, slug string) (*PageDetail, error) {
	return s.getPage(ctx, projectID, slug, PageRevisionsShown)
}

// GetPageWithAllRevisions is GetPage with every revision, for a history view.
func (s *Store) GetPageWithAllRevisions(ctx context.Context, projectID, slug string) (*PageDetail, error) {
	return s.getPage(ctx, projectID, slug, 0)
}

// getPage reads a page with at most revisions revisions (0: all).
func (s *Store) getPage(ctx context.Context, projectID, slug string, revisions int) (*PageDetail, error) {
	s.mu.Lock()
	repo, _ := s.getRepoLocked(ctx, projectID)
	detail, err := s.pageDetailLocked(ctx, projectID, slug, revisions)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if repo != nil && repo.RootPath != "" {
		d := ComputeDrift(ctx, repo.RootPath, detail.SourceSHA, detail.RelatedPaths)
		detail.Drift = &d
	}
	return detail, nil
}

func (s *Store) pageDetailLocked(ctx context.Context, projectID, slug string, revisions int) (*PageDetail, error) {
	p, err := loadPage(ctx, s.db, projectID, slug)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, pageNotFound(ctx, slug)
	}
	detail := &PageDetail{Page: *p, LinksTo: []string{}, LinkedBy: []string{}, Revisions: []PageRevision{}}
	collect := func(into *[]string, query string, args ...any) error {
		rows, err := s.db.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return err
			}
			*into = append(*into, v)
		}
		return rows.Err()
	}
	if err := collect(&detail.LinksTo, `SELECT l.to_slug FROM page_links l
		 JOIN pages p ON p.project_id = l.project_id AND p.slug = l.to_slug AND p.archived_at = ''
		 WHERE l.project_id = ? AND l.from_slug = ? ORDER BY l.to_slug`, projectID, slug); err != nil {
		return nil, err
	}
	if err := collect(&detail.LinkedBy, `SELECT l.from_slug FROM page_links l
		 JOIN pages p ON p.project_id = l.project_id AND p.slug = l.from_slug AND p.archived_at = ''
		 WHERE l.project_id = ? AND l.to_slug = ? ORDER BY l.from_slug`, projectID, slug); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM page_revisions WHERE page_id = ?`, p.ID).
		Scan(&detail.RevisionCount); err != nil {
		return nil, err
	}
	limit := -1 // SQLite: no limit
	if revisions > 0 {
		limit = revisions
	}
	rows, err := s.db.QueryContext(ctx, `SELECT version, author, note, created_at FROM page_revisions
		 WHERE page_id = ? ORDER BY version DESC LIMIT ?`, p.ID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r PageRevision
		if err := rows.Scan(&r.Version, &r.Author, &r.Note, &r.CreatedAt); err != nil {
			return nil, err
		}
		detail.Revisions = append(detail.Revisions, r)
	}
	return detail, rows.Err()
}

// GetPageVersion is one saved version of a page, with its body.
func (s *Store) GetPageVersion(ctx context.Context, projectID, slug string, version int) (*PageRevision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := PageRevision{Slug: slug}
	var pageID string
	var appended bool
	err := s.db.QueryRowContext(ctx, `SELECT r.page_id, r.version, r.title, r.summary, r.body, r.author, r.note,
		   r.created_at, r.appended
		 FROM page_revisions r JOIN pages p ON p.id = r.page_id
		 WHERE p.project_id = ? AND p.slug = ? AND r.version = ?`, projectID, slug, version).
		Scan(&pageID, &r.Version, &r.Title, &r.Summary, &r.Body, &r.Author, &r.Note, &r.CreatedAt, &appended)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound(ctx, "Page {slug} has no version {version}.", i18n.P{"slug": slug, "version": version})
	}
	if err != nil {
		return nil, err
	}
	if appended {
		if r.Body, err = s.appendedVersionLocked(ctx, pageID, version); err != nil {
			return nil, err
		}
	}
	return &r, nil
}

// appendedVersionLocked rebuilds the body of a version an append stored: the newest whole body saved before it, with
// every text appended since then up to the version joined as AppendPage joined them.
func (s *Store) appendedVersionLocked(ctx context.Context, pageID string, version int) (string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT body, appended FROM page_revisions
		 WHERE page_id = ? AND version <= ? AND version >= (SELECT MAX(version) FROM page_revisions
		       WHERE page_id = ? AND version <= ? AND appended = 0)
		 ORDER BY version`, pageID, version, pageID, version)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	body, whole := "", false
	for rows.Next() {
		var text string
		var appended bool
		if err := rows.Scan(&text, &appended); err != nil {
			return "", err
		}
		switch {
		case !whole && !appended:
			body, whole = text, true
		case whole && appended:
			body = appendedBody(body, text)
		default:
			return "", fmt.Errorf("atlas: version %d of page %s has no whole body before it", version, pageID)
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if !whole {
		return "", fmt.Errorf("atlas: version %d of page %s has no whole body before it", version, pageID)
	}
	return body, nil
}

// ListPages is the catalog of the project's pages that are not archived, ordered by slug: of one kind when kind is
// set, and only those whose slug, title, summary or tags contain query (ignoring case) when it is set.
func (s *Store) ListPages(ctx context.Context, projectID, kind, query string) ([]PageSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	where := `project_id = ? AND archived_at = ''`
	args := []any{projectID}
	if kind != "" {
		where += ` AND kind = ?`
		args = append(args, kind)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT slug, kind, title, summary, tags_json, version, updated_by, updated_at,
		   pinned, protected, task_id, element_id
		 FROM pages WHERE `+where+` ORDER BY slug`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	needle := strings.ToLower(strings.TrimSpace(query))
	out := []PageSummary{}
	for rows.Next() {
		var p PageSummary
		var tagStr string
		var pinned, protected int
		if err := rows.Scan(&p.Slug, &p.Kind, &p.Title, &p.Summary, &tagStr, &p.Version, &p.UpdatedBy, &p.UpdatedAt,
			&pinned, &protected, &p.TaskID, &p.ElementID); err != nil {
			return nil, err
		}
		p.Tags, p.Pinned, p.Protected = jsonStrings(tagStr), pinned != 0, protected != 0
		hay := strings.ToLower(p.Slug + " " + p.Title + " " + p.Summary + " " + strings.Join(p.Tags, " "))
		if needle == "" || strings.Contains(hay, needle) {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

// RecentPageChanges is the change log of the project's pages that are not archived: their revisions, newest first.
func (s *Store) RecentPageChanges(ctx context.Context, projectID string, limit int) ([]PageChange, error) {
	if limit <= 0 {
		limit = 30
	}
	limit = min(limit, 200)
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `SELECT p.slug, p.kind, r.title, r.version, r.author, r.note, r.created_at
		 FROM page_revisions r JOIN pages p ON p.id = r.page_id
		 WHERE p.project_id = ? AND p.archived_at = ''
		 ORDER BY r.created_at DESC, r.rowid DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PageChange{}
	for rows.Next() {
		var c PageChange
		if err := rows.Scan(&c.Slug, &c.Kind, &c.Title, &c.Version, &c.Author, &c.Note, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ArchivePage takes a page out of the catalog, search and the change log; saving its slug again restores it.
func (s *Store) ArchivePage(ctx context.Context, projectID, slug, by string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := loadPage(ctx, s.db, projectID, slug)
	if err != nil {
		return err
	}
	if p == nil {
		return pageNotFound(ctx, slug)
	}
	if p.ArchivedAt != "" {
		return nil
	}
	now := nowISO()
	if _, err := s.db.ExecContext(ctx, `UPDATE pages SET archived_at = ?, updated_by = ?, updated_at = ? WHERE id = ?`,
		now, by, now, p.ID); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM search_fts WHERE entity_type = 'page' AND entity_id = ? AND project_id = ?`,
		slug, projectID)
	return err
}

// SetPageFlags sets whether a page is protected (agents cannot change it) and pinned (handed to every agent); nil
// keeps a flag as it is.
func (s *Store) SetPageFlags(ctx context.Context, projectID, slug string, protected, pinned *bool) (*Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := loadPage(ctx, s.db, projectID, slug)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, pageNotFound(ctx, slug)
	}
	if protected != nil {
		p.Protected = *protected
	}
	if pinned != nil {
		p.Pinned = *pinned
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE pages SET protected = ?, pinned = ? WHERE id = ?`,
		boolInt(p.Protected), boolInt(p.Pinned), p.ID); err != nil {
		return nil, err
	}
	p.Body = ""
	return p, nil
}

// VerifyPage records that by checked the page against the code now: its source SHA becomes the repository's HEAD,
// so its drift counts from here. agent marks an agent, whom a protected page refuses.
func (s *Store) VerifyPage(ctx context.Context, projectID, slug, by string, agent bool) (*Page, error) {
	s.mu.Lock()
	repo, _ := s.getRepoLocked(ctx, projectID)
	p, err := loadPage(ctx, s.db, projectID, slug)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if p == nil || p.ArchivedAt != "" {
		return nil, pageNotFound(ctx, slug)
	}
	if agent && p.Protected {
		return nil, protectedPage(ctx, slug)
	}
	head := ""
	if repo != nil && repo.RootPath != "" {
		head = HeadSHA(ctx, repo.RootPath)
	}
	if head == "" {
		return nil, invalid(ctx, "Bind a git repository to the project before you verify a page.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Read again: the owner may have protected or archived the page while git answered.
	if p, err = loadPage(ctx, s.db, projectID, slug); err != nil {
		return nil, err
	}
	if p == nil || p.ArchivedAt != "" {
		return nil, pageNotFound(ctx, slug)
	}
	if agent && p.Protected {
		return nil, protectedPage(ctx, slug)
	}
	p.SourceSHA, p.UpdatedBy, p.UpdatedAt = head, by, nowISO()
	if _, err := s.db.ExecContext(ctx, `UPDATE pages SET source_sha = ?, updated_by = ?, updated_at = ? WHERE id = ?`,
		p.SourceSHA, p.UpdatedBy, p.UpdatedAt, p.ID); err != nil {
		return nil, err
	}
	p.Body = ""
	return p, nil
}
