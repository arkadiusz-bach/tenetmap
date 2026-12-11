// Package hooks serves the session hooks of Claude Code and Codex. It is the Go version of agent_hooks.py.
//
// A repository connected with `tenetmap connect` runs a one-line curl command at the start of an agent session and
// before each user prompt. The command posts the hook's own JSON (session_id, prompt, ...) here and prints the
// reply, which the agent receives as context:
//
//   - session-start: the binding rules index (fits the hook output caps), the project's plan (current cycle, next
//     milestone, latest status update) when it has one, and with Atlas the titles of the notes and pages pinned for
//     every agent. Remembers the map revision for the session.
//   - prompt: the rules that changed on the map since the revision this session last saw, with their full text,
//     and the rules that clearly match the prompt's words (check_change). Empty otherwise. A session that never got
//     the index (the map was down when it started, or the repository was connected later) gets it with its first
//     prompt, with the plan and the pinned knowledge a start gives.
//
// Both also list comments that call agents by @name and wait for an answer: all open ones at the start, then the
// ones written since the session's previous prompt.
//
// The revision each session last saw is kept in the hook_sessions table, one row per session that got the index.
// That bookkeeping is not a change of the map, so it does not wake the browser views. `tenetmap doctor` reads it to
// tell whether agents get the rules.
package hooks

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/inbox"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

const (
	// IndexChars: Claude Code keeps only the first 10 000 characters of a hook's output.
	IndexChars    = 9000
	RelevantRules = 4
	// RelevantMinScore and RelevantMinTerms: rules matching a prompt are shown only on a clear match, so unrelated
	// prompts stay silent. The score is about one rare and one common word in a rule's title.
	RelevantMinScore = 1.35
	RelevantMinTerms = 2
	RelevantChars    = 2500
	PromptChars      = 1500
	KeepDays         = 30
	MentionLimit     = 5
	MentionChars     = 1500
)

var clientRe = regexp.MustCompile(`^[a-z0-9-]{1,20}$`)

// Knowledge, when set, is what the project's agents and owner keep for every agent (the pinned notes and pages of
// Atlas), which SessionStart adds after the index. The server sets it when Atlas is on; nil adds nothing.
var Knowledge func(ctx context.Context, projectID string) string

const (
	changed = "WARNING: the project's binding rules on the map changed during this session. " +
		"Check your plan and changes so far against them before you go on. " +
		"If something conflicts with them, tell the human."
	mentionsIntro = "Comments on the map's tasks call agents by @name and wait for an answer. If one of them is you (the name of " +
		"your MCP connection), handle it: read the task with get_task and answer in the thread with comment_task " +
		"reply_to=<comment_id>, or mark it with ack_mention. list_mentions shows your whole inbox."
	late = "This session did not get the index of the project's binding rules from the map at its start, so it gets it now. " +
		"Check your plan and changes so far against them before you go on."
)

func client(ctx context.Context, value string) (string, error) {
	if value == "" {
		value = "agent"
	}
	value = strings.ToLower(jsonval.Strip(value))
	if !clientRe.MatchString(value) {
		return "", apperr.Invalidf(i18n.T(ctx, "Invalid hook client name."))
	}
	return value, nil
}

func session(payload any) string {
	d, ok := payload.(jsonval.Dict)
	if !ok {
		return "no-session"
	}
	value := d.Value("session_id")
	if !jsonval.Truthy(value) {
		return "no-session"
	}
	return jsonval.Slice(jsonval.Str(value), 0, 200)
}

func revision(ctx context.Context, projectID string) (any, error) {
	key, err := store.ID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var row jsonval.Dict
	err = store.Transaction(ctx, false, func(tx *store.Tx) error {
		row, err = store.Row(tx, "SELECT revision FROM projects WHERE id=?", key)
		return err
	})
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFoundf(i18n.T(ctx, "Project {project} not found.", i18n.P{"project": projectID}))
	}
	return row.Value("revision"), nil
}

func seenField(ctx context.Context, projectID, session, field string) (any, error) {
	var row jsonval.Dict
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		row, err = store.Row(tx, "SELECT "+field+" FROM hook_sessions WHERE project_id=? AND session_id=?", projectID, session)
		return err
	})
	return store.Get(row, field), err
}

// MentionsMarkdown lists the open mentions of agents, newest first; with since only those written after it. It is
// empty when there are none.
func MentionsMarkdown(ctx context.Context, projectID string, since string) (string, error) {
	all, err := team.OpenAgentMentions(ctx, projectID)
	if err != nil {
		return "", err
	}
	var found []jsonval.Dict
	for _, m := range store.Dicts(all) {
		if since == "" || jsonval.Str(m.Value("time")) > since {
			found = append(found, m)
		}
	}
	if len(found) == 0 {
		return "", nil
	}
	lines := []string{i18n.T(ctx, mentionsIntro), ""}
	for i, item := range found {
		if i == MentionLimit {
			break
		}
		text := strings.Join(jsonval.Split(jsonval.Str(item.Value("comment"))), " ")
		if jsonval.Len(text) > 160 {
			text = jsonval.Slice(text, 0, 159) + "…"
		}
		label := item.Value("task_label")
		if !jsonval.Truthy(label) {
			label = ""
		}
		lines = append(lines, "- @"+jsonval.Str(item.Value("member"))+" · "+jsonval.Str(item.Value("task_id"))+" „"+jsonval.Str(label)+
			"” · comment_id "+jsonval.Str(item.Value("comment_id"))+" · "+jsonval.Str(item.Value("actor"))+": "+text)
	}
	if len(found) > MentionLimit {
		lines = append(lines, i18n.T(ctx, "… and {count} more (list_mentions).", i18n.P{"count": len(found) - MentionLimit}))
	}
	return jsonval.Slice(strings.Join(lines, "\n"), 0, MentionChars), nil
}

func remember(ctx context.Context, projectID, session, client string, revision any, started bool) error {
	now := store.Now()
	flag := int64(0)
	if started {
		flag = 1
	}
	// A read transaction: the write is not a map change, so the generation that wakes the UI stays.
	return store.Transaction(ctx, false, func(tx *store.Tx) error {
		if _, err := tx.Exec(`INSERT INTO hook_sessions(project_id,session_id,client,revision,started_at,seen_at)
                      VALUES(?,?,?,?,?,?)
                      ON CONFLICT(project_id,session_id) DO UPDATE SET
                        client=excluded.client,revision=excluded.revision,seen_at=excluded.seen_at,
                        started_at=CASE WHEN ? THEN excluded.started_at ELSE hook_sessions.started_at END`,
			projectID, session, client, revision, now, now, flag); err != nil {
			return err
		}
		if started {
			_, err := tx.Exec("DELETE FROM hook_sessions WHERE seen_at < strftime('%Y-%m-%dT%H:%M:%f', 'now', ?)",
				"-"+strconv.Itoa(KeepDays)+" days")
			return err
		}
		return nil
	})
}

// waiting is what waits: the agent's own inbox when the hook sent its token (member), else the open mentions of all
// agents.
func waiting(ctx context.Context, projectID string, member jsonval.Dict, since string) (string, error) {
	if member == nil {
		return MentionsMarkdown(ctx, projectID, since)
	}
	if p := member.Value("project_id"); p != nil && p != projectID {
		return "", nil
	}
	name := store.Str(member, "name")
	all, err := inbox.Agent(ctx, projectID, name)
	if err != nil {
		return "", err
	}
	items := []any{}
	for _, item := range store.Dicts(all) {
		if since == "" || jsonval.Str(item.Value("time")) > since {
			items = append(items, item)
		}
	}
	return inbox.AgentMarkdown(items, name, ""), nil
}

// SessionStart is the rules index for a new session (also after /clear or compaction), and what waits for the agent.
func SessionStart(ctx context.Context, projectID string, payload any, clientName, baseURL string, member jsonval.Dict) (string, error) {
	c, err := client(ctx, clientName)
	if err != nil {
		return "", err
	}
	data, err := store.ProjectRules(ctx, projectID, store.RulesQuery{})
	if err != nil {
		return "", err
	}
	if err := remember(ctx, projectID, session(payload), c, data.Value("revision"), true); err != nil {
		return "", err
	}
	mentions, err := waiting(ctx, projectID, member, "")
	if err != nil {
		return "", err
	}
	plan, knowledge, err := startBlocks(ctx, projectID)
	if err != nil {
		return "", err
	}
	return withIndex(ctx, data, baseURL, "", IndexChars, plan, mentions, knowledge), nil
}

// startBlocks are what a session learns at its start after the rules index: the project's plan and the knowledge
// kept for every agent, each "" when there is none. A late start (Prompt) gets them too.
func startBlocks(ctx context.Context, projectID string) (plan, knowledge string, err error) {
	if plan, err = planBlock(ctx, projectID); err != nil {
		return "", "", err
	}
	if Knowledge != nil {
		knowledge = Knowledge(ctx, projectID)
	}
	return plan, knowledge, nil
}

// withIndex is intro, the rules index and then the blocks that are not empty, a blank line apart, within room
// characters: the blocks stay whole and the index shrinks to leave them room.
func withIndex(ctx context.Context, data jsonval.Dict, baseURL, intro string, room int, blocks ...string) string {
	kept := []string{}
	limit := room - jsonval.Len(intro)
	for _, block := range blocks {
		if block != "" {
			kept = append(kept, block)
			limit -= jsonval.Len(block) + 2
		}
	}
	index := store.RulesMarkdown(ctx, data, baseURL, limitArg(limit))
	return intro + strings.Join(append([]string{index}, kept...), "\n\n")
}

// limitArg passes a limit to RulesMarkdown and CheckMarkdown, where 0 means none: Python's limit of 0 or less cuts
// the text to the shortening note, which a limit of 1 gives too.
func limitArg(limit int) int {
	if limit <= 0 {
		return 1
	}
	return limit
}

// pyIntArg is int(value) for the relevant argument: a number, or a text with one.
func pyIntArg(value any) (int64, error) {
	switch v := value.(type) {
	case string:
		text := strings.ReplaceAll(jsonval.Strip(v), "_", "")
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil || strings.HasPrefix(jsonval.Strip(v), "_") || strings.HasSuffix(jsonval.Strip(v), "_") ||
			strings.Contains(v, "__") {
			return 0, apperr.Invalidf("invalid literal for int() with base 10: " + jsonval.Repr(v))
		}
		return n, nil
	case float64:
		return int64(math.Trunc(v)), nil
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	}
	if n, ok := jsonval.Int(value); ok {
		return n, nil
	}
	return 0, apperr.Invalidf("int() argument must be a string, a bytes-like object or a real number, not '" +
		pyType(value) + "'")
}

func pyType(v any) string {
	switch v.(type) {
	case nil:
		return "NoneType"
	case []any:
		return "list"
	case jsonval.Dict:
		return "dict"
	}
	return "object"
}

// Prompt is what the agent should know before this prompt: rule changes, then rules matching the prompt.
//
// relevant caps the rules matching the prompt (0 turns them off; nil or "" takes the default); the hook passes it
// as ?relevant=N.
func Prompt(ctx context.Context, projectID string, payload any, clientName, baseURL string, relevant any, member jsonval.Dict) (string, error) {
	c, err := client(ctx, clientName)
	if err != nil {
		return "", err
	}
	count := int64(RelevantRules)
	if relevant != nil && relevant != "" {
		if count, err = pyIntArg(relevant); err != nil {
			return "", err
		}
	}
	if count < 0 || count > 30 {
		return "", apperr.Invalidf(i18n.T(ctx, "relevant takes a number from 0 to 30."))
	}
	s := session(payload)
	seen, err := seenField(ctx, projectID, s, "revision")
	if err != nil {
		return "", err
	}
	sinceValue, err := seenField(ctx, projectID, s, "seen_at")
	if err != nil {
		return "", err
	}
	// Mentions written since this session's last prompt (all open ones after a late start); they come last.
	since := ""
	if seen != nil && sinceValue != nil {
		since = jsonval.Str(sinceValue)
	}
	mentions, err := waiting(ctx, projectID, member, since)
	if err != nil {
		return "", err
	}
	room := IndexChars
	if mentions != "" {
		room -= jsonval.Len(mentions) + 1
	}
	var output []string
	if seen == nil {
		// The start hook failed (the map was down) or the session predates the connection: the session gets what a
		// start gives, the index, the plan and the knowledge.
		data, err := store.ProjectRules(ctx, projectID, store.RulesQuery{})
		if err != nil {
			return "", err
		}
		plan, knowledge, err := startBlocks(ctx, projectID)
		if err != nil {
			return "", err
		}
		output = append(output, withIndex(ctx, data, baseURL, i18n.T(ctx, late)+"\n\n", room, plan, knowledge))
		if err := remember(ctx, projectID, s, c, data.Value("revision"), true); err != nil {
			return "", err
		}
	} else {
		data, err := store.ProjectRules(ctx, projectID, store.RulesQuery{SinceRevision: seen, Full: true})
		if err != nil {
			return "", err
		}
		if jsonval.Truthy(data.Value("count")) || jsonval.Truthy(data.Value("removed")) {
			intro := i18n.T(ctx, changed) + "\n\n"
			output = append(output, intro+store.RulesMarkdown(ctx, data, baseURL, limitArg(room-jsonval.Len(intro))))
		}
		if err := remember(ctx, projectID, s, c, data.Value("revision"), false); err != nil {
			return "", err
		}
	}
	var text string
	isText := false
	if d, ok := payload.(jsonval.Dict); ok {
		text, isText = d.Value("prompt").(string)
	}
	used := 0
	for _, part := range output {
		used += jsonval.Len(part) + 1
	}
	budget := min(RelevantChars, room-used-100)
	if count > 0 && isText && jsonval.Strip(text) != "" && budget >= 600 {
		found, err := store.CheckChange(ctx, projectID, jsonval.Slice(text, 0, PromptChars), store.CheckArgs{
			Limit: count, MinScore: RelevantMinScore, MinTerms: int64(RelevantMinTerms)})
		if err != nil {
			return "", err
		}
		if jsonval.Truthy(found.Value("rules")) || jsonval.Truthy(found.Value("element_assumptions")) {
			output = append(output, store.CheckMarkdown(ctx, found, baseURL, budget))
		}
	}
	if mentions != "" {
		output = append(output, mentions)
	}
	return strings.Join(output, "\n"), nil
}

// Stop runs when the agent is about to stop: if something came for it during its turn, a Stop decision that makes it
// go on with that. Once per novelty: a continuation the hook caused (stop_hook_active) never blocks again, and what
// the agent was told is remembered as seen. Without the agent's token, or with nothing new, it stays quiet.
func Stop(ctx context.Context, projectID string, payload any, clientName string, member jsonval.Dict) (string, error) {
	c, err := client(ctx, clientName)
	if err != nil {
		return "", err
	}
	if d, ok := payload.(jsonval.Dict); member == nil || (ok && jsonval.Truthy(d.Value("stop_hook_active"))) {
		return "", nil
	}
	s := session(payload)
	seen, err := seenField(ctx, projectID, s, "revision")
	if err != nil || seen == nil {
		return "", err // the session never got its start context; its next prompt brings everything
	}
	sinceValue, err := seenField(ctx, projectID, s, "seen_at")
	if err != nil {
		return "", err
	}
	since := ""
	if sinceValue != nil {
		since = jsonval.Str(sinceValue)
	}
	text, err := waiting(ctx, projectID, member, since)
	if err != nil {
		return "", err
	}
	if err := remember(ctx, projectID, s, c, seen, false); err != nil {
		return "", err
	}
	if text == "" {
		return "", nil
	}
	return ojson.Dumps(jsonval.NewDict("decision", "block", "reason", text+"\n\nIf the user asked you to stop or this "+
		"conflicts with what they asked, finish your answer instead and tell them it waits."), -1), nil
}

// Sessions are the recent agent sessions of a project, newest first, for `tenetmap doctor`.
func Sessions(ctx context.Context, projectID string, limit int) ([]any, error) {
	if _, err := revision(ctx, projectID); err != nil { // NotFound for an unknown project
		return nil, err
	}
	out := []any{}
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		rows, err := store.Rows(tx, `SELECT client,session_id,revision,started_at,seen_at FROM hook_sessions
                             WHERE project_id=? ORDER BY seen_at DESC LIMIT ?`, projectID, limit)
		for _, r := range rows {
			out = append(out, r)
		}
		return err
	})
	return out, err
}
