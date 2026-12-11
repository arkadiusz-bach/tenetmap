// Package team holds the members and the owner's decisions on work. It is the Go version of team.py.
//
// Members are the local owner, other people work can be assigned to, and agent connections. A connection is one
// agent setup, e.g. "Claude · Linux · shop": a name, where the agent runs, an optional single project and its own
// bearer token. Only the token's SHA-256 digest is stored, so a lost token is replaced, never shown again.
//
// Tasks live in the project document (store). Agents create and claim them and submit results over MCP, usually
// at the owner's request in a terminal. The owner follows the work at the map and decides on submitted results
// here: only a person closes a task.
//
// Questions live next to the tasks. When the map does not settle a decision, an agent asks the owner (AskOwner)
// instead of guessing, and reads the answer later over MCP.
package team

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// MemberKinds are a person and an agent connection.
var MemberKinds = []string{"human", "agent"}

const (
	MaxMemberName, MaxMemberText = 60, 200
	// SeenEvery is the time between last_seen writes; it only shows whether a connection is in use.
	SeenEvery = 60 * time.Second
)

func t(ctx context.Context, text string, params ...i18n.P) string {
	return i18n.T(ctx, text, params...)
}

func invalid(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Invalidf(t(ctx, text, params...))
}

func conflict(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Conflictf(t(ctx, text, params...))
}

func notFound(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.NotFoundf(t(ctx, text, params...))
}

func forbidden(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Forbiddenf(t(ctx, text, params...))
}

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// NewToken is a random token that never starts with "-", so that a command line never takes it for an option.
func NewToken() string {
	for {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		token := base64.RawURLEncoding.EncodeToString(b)
		if !strings.HasPrefix(token, "-") {
			return token
		}
	}
}

func printable(s string) bool {
	for _, r := range s {
		if !jsonval.IsPrintable(r) {
			return false
		}
	}
	return true
}

func name(ctx context.Context, value any) (string, error) {
	s, _ := value.(string)
	s = jsonval.Strip(s)
	if n := jsonval.Len(s); n < 1 || n > MaxMemberName || !printable(s) {
		return "", invalid(ctx, "A member name needs 1 to {limit} characters.", i18n.P{"limit": MaxMemberName})
	}
	return s, nil
}

func memberNameChecked(ctx context.Context, value any) (string, error) {
	n, err := name(ctx, value)
	if err != nil {
		return "", err
	}
	folded := jsonval.Casefold(n)
	if folded == jsonval.Casefold(store.LocalReviewer) || folded == jsonval.Casefold(store.FormerLocalReviewer) {
		return "", invalid(ctx, "The name “{name}” stands for a browser where nobody gave a name.",
			i18n.P{"name": store.LocalReviewer})
	}
	return n, nil
}

func optionalText(ctx context.Context, value any, label string) (any, error) {
	if value == nil {
		return nil, nil
	}
	s, ok := value.(string)
	if !ok || jsonval.Len(s) > MaxMemberText {
		return nil, invalid(ctx, "The field “{field}” takes text of up to {limit} characters.",
			i18n.P{"field": t(ctx, label), "limit": MaxMemberText})
	}
	if s = jsonval.Strip(s); s == "" {
		return nil, nil
	}
	return s, nil
}

// member is a member as the API shows it: never the token, only whether one is set.
func member(row jsonval.Dict) jsonval.Dict {
	item := jsonval.NewDict()
	for _, k := range []string{"id", "name", "kind", "guardian", "environment", "project_id", "created", "revoked",
		"last_seen"} {
		item.Set(k, row.Value(k))
	}
	item.Set("builtin", jsonval.Truthy(row.Value("builtin")))
	item.Set("internal", jsonval.Truthy(row.Value("internal")))
	item.Set("has_token", jsonval.Truthy(row.Value("token_hash")))
	return item
}

func row(tx *store.Tx, memberID any) (jsonval.Dict, error) {
	key, err := store.ID(tx.Ctx, memberID)
	if err != nil {
		return nil, err
	}
	r, err := store.Row(tx, "SELECT * FROM members WHERE id=?", key)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, notFound(tx.Ctx, "Member {id} not found.", i18n.P{"id": memberID})
	}
	return r, nil
}

func unique(tx *store.Tx, n string, memberID string) error {
	rows, err := store.Rows(tx, "SELECT id,name FROM members")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if store.Str(r, "id") != memberID && jsonval.Casefold(store.Str(r, "name")) == jsonval.Casefold(n) {
			return conflict(tx.Ctx, "A member named “{name}” already exists.", i18n.P{"name": r.Value("name")})
		}
	}
	return nil
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// key is a readable, unique ID derived from the name, e.g. claude-linux-shop.
func key(tx *store.Tx, n string) (string, error) {
	decomposed := norm.NFKD.String(strings.NewReplacer("ł", "l", "Ł", "L").Replace(n))
	var ascii strings.Builder
	for _, r := range decomposed {
		if r < 128 {
			ascii.WriteRune(r)
		}
	}
	base := strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(ascii.String()), "-"), "-")
	if len(base) > 40 {
		base = base[:40]
	}
	if base == "" {
		base = "member"
	}
	k, number := base, 2
	for {
		if k != store.OwnerID {
			r, err := store.Row(tx, "SELECT 1 FROM members WHERE id=?", k)
			if err != nil {
				return "", err
			}
			if r == nil {
				return k, nil
			}
		}
		k = base + "-" + jsonval.Str(number)
		number++
	}
}

// Members is everyone who can act on maps, people first. Tokens are never returned, only whether one is set.
func Members(ctx context.Context) ([]any, error) {
	out := []any{}
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		rows, err := store.Rows(tx, "SELECT * FROM members ORDER BY kind='agent',created,rowid")
		for _, r := range rows {
			out = append(out, member(r))
		}
		return err
	})
	return out, err
}

// OwnerName is the name browser actions are recorded under: the owner's, or the generic reviewer until it is set.
func OwnerName(ctx context.Context) (string, error) {
	result := store.LocalReviewer
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		result, err = OwnerNameIn(tx)
		return err
	})
	return result, err
}

// OwnerNameIn is OwnerName read in a transaction that is already open.
func OwnerNameIn(tx *store.Tx) (string, error) {
	r, err := store.Row(tx, "SELECT name FROM members WHERE id=?", store.OwnerID)
	if r != nil {
		return store.Str(r, "name"), err
	}
	return store.LocalReviewer, err
}

// SetOwner names the person at the local map. Later decisions, tasks and history carry this name.
func SetOwner(ctx context.Context, value any) (jsonval.Dict, error) {
	n, err := memberNameChecked(ctx, value)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = store.Transaction(ctx, true, func(tx *store.Tx) error {
		if err := unique(tx, n, store.OwnerID); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO members(id,name,kind,created) VALUES(?,?,'human',?)
                      ON CONFLICT(id) DO UPDATE SET name=excluded.name,revoked=NULL`, store.OwnerID, n, store.Now()); err != nil {
			return err
		}
		r, err := row(tx, store.OwnerID)
		if err == nil {
			result = member(r)
		}
		return err
	})
	return result, err
}

// AddMember adds a person to assign work to, or an agent connection, with its token ("" for a person).
//
// The token is returned once; afterwards only its digest exists. projectID limits a connection to one project.
// guardian names the person responsible for an agent.
func AddMember(ctx context.Context, kind, memberName, guardian, environment, projectID any) (jsonval.Dict, string, error) {
	if s, ok := kind.(string); !ok || (s != "human" && s != "agent") {
		return nil, "", invalid(ctx, "A member is a person (human) or an agent connection (agent).")
	}
	n, err := memberNameChecked(ctx, memberName)
	if err != nil {
		return nil, "", err
	}
	g, err := optionalText(ctx, guardian, i18n.N_("Guardian"))
	if err != nil {
		return nil, "", err
	}
	env, err := optionalText(ctx, environment, i18n.N_("Environment"))
	if err != nil {
		return nil, "", err
	}
	if !jsonval.Truthy(projectID) {
		projectID = nil
	}
	if kind == "human" && (jsonval.Truthy(env) || projectID != nil) {
		return nil, "", invalid(ctx, "Only an agent connection has an environment and a project.")
	}
	token := ""
	var hash any
	if kind == "agent" {
		token = NewToken()
		hash = digest(token)
	}
	var result jsonval.Dict
	err = store.Transaction(ctx, true, func(tx *store.Tx) error {
		if projectID != nil {
			id, err := store.ID(ctx, projectID)
			if err != nil {
				return err
			}
			if _, err := store.Project(tx, id); err != nil {
				return err
			}
		}
		if err := unique(tx, n, ""); err != nil {
			return err
		}
		k, err := key(tx, n)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO members(id,name,kind,guardian,environment,project_id,token_hash,created)
                      VALUES(?,?,?,?,?,?,?,?)`, k, n, kind, g, env, projectID, hash, store.Now()); err != nil {
			return err
		}
		r, err := row(tx, k)
		if err == nil {
			result = member(r)
		}
		return err
	})
	return result, token, err
}

// IssueToken gives an agent connection a new token. The previous one stops working immediately.
func IssueToken(ctx context.Context, memberID any) (jsonval.Dict, string, error) {
	token := NewToken()
	var result jsonval.Dict
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		r, err := row(tx, memberID)
		if err != nil {
			return err
		}
		if r.Value("kind") != "agent" {
			return invalid(ctx, "Only an agent connection has a token.")
		}
		if jsonval.Truthy(r.Value("internal")) {
			return invalid(ctx, "The server manages the token of the agent panel.")
		}
		if _, err := tx.Exec("UPDATE members SET token_hash=?,revoked=NULL WHERE id=?", digest(token), r.Value("id")); err != nil {
			return err
		}
		r, err = row(tx, r.Value("id"))
		if err == nil {
			result = member(r)
		}
		return err
	})
	return result, token, err
}

// RevokeMember switches a member off: an agent's token stops working, a person leaves the assignee lists. Their
// tasks and history stay as they are.
func RevokeMember(ctx context.Context, memberID any) (jsonval.Dict, error) {
	var result jsonval.Dict
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		r, err := row(tx, memberID)
		if err != nil {
			return err
		}
		if r.Value("id") == store.OwnerID || jsonval.Truthy(r.Value("internal")) {
			return invalid(ctx, "This member cannot be switched off.")
		}
		if _, err := tx.Exec("UPDATE members SET revoked=? WHERE id=? AND revoked IS NULL", store.Now(), r.Value("id")); err != nil {
			return err
		}
		r, err = row(tx, r.Value("id"))
		if err == nil {
			result = member(r)
		}
		return err
	})
	return result, err
}

// RestoreMember brings a person back. An agent connection comes back with a new token (IssueToken).
func RestoreMember(ctx context.Context, memberID any) (jsonval.Dict, error) {
	var result jsonval.Dict
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		r, err := row(tx, memberID)
		if err != nil {
			return err
		}
		if r.Value("kind") != "human" {
			return invalid(ctx, "An agent connection comes back with a new token.")
		}
		if _, err := tx.Exec("UPDATE members SET revoked=NULL WHERE id=?", r.Value("id")); err != nil {
			return err
		}
		r, err = row(tx, r.Value("id"))
		if err == nil {
			result = member(r)
		}
		return err
	})
	return result, err
}

// RegisterBuiltin mirrors a built-in agent whose token is a file in the server's state directory.
//
// The file holds the valid token, except after the owner revoked the agent: that survives restarts. internal marks
// the panel's own identities, which the owner cannot revoke or reissue.
func RegisterBuiltin(ctx context.Context, k, memberName, token string, internal bool) error {
	d := digest(token)
	return store.Transaction(ctx, true, func(tx *store.Tx) error {
		id, err := store.ID(ctx, k)
		if err != nil {
			return err
		}
		r, err := store.Row(tx, "SELECT * FROM members WHERE id=?", id)
		if err != nil {
			return err
		}
		flag := int64(0)
		if internal {
			flag = 1
		}
		switch {
		case r == nil:
			_, err = tx.Exec(`INSERT INTO members(id,name,kind,token_hash,builtin,internal,created)
                          VALUES(?,?,'agent',?,1,?,?)`, k, memberName, d, flag, store.Now())
		case !jsonval.Truthy(r.Value("builtin")):
			return conflict(ctx, "ID {id} already belongs to another member.", i18n.P{"id": k})
		case r.Value("revoked") == nil && r.Value("token_hash") != d:
			_, err = tx.Exec("UPDATE members SET token_hash=? WHERE id=?", d, k)
		}
		return err
	})
}

// Connection is the active agent connection holding this bearer token, as {id, name, project_id, last_seen}, or nil.
//
// Unlike Authenticate, it does not mark the connection as in use, so `tenetmap doctor` can check a token without
// hiding whether the agent itself ever connected.
func Connection(ctx context.Context, token string) (jsonval.Dict, error) {
	if token == "" {
		return nil, nil
	}
	var result jsonval.Dict
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		result, err = store.Row(tx, `SELECT id,name,project_id,last_seen FROM members
                            WHERE token_hash=? AND kind='agent' AND revoked IS NULL`, digest(token))
		return err
	})
	return result, err
}

// Authenticate is the active agent connection holding this bearer token, as {id, name, project_id}, or nil.
// @logic fn Authenticate
func Authenticate(ctx context.Context, token string) (jsonval.Dict, error) {
	// @logic act "Połączenie po skrócie tokenu" s=3,4 s.szkic=2
	r, err := Connection(ctx, token)
	if err != nil || r == nil {
		return nil, err
	}
	seen, _ := r.Value("last_seen").(string)
	stale := seen == ""
	if !stale { // @logic ignore: the time of the last use
		when, err := time.Parse("2006-01-02T15:04:05.999999-07:00", seen)
		stale = err != nil || time.Since(when) >= SeenEvery
	}
	// @logic if "ostatnie użycie dawniej niż SeenEvery?" then=tak else=nie
	if stale {
		err := store.Transaction(ctx, true, func(tx *store.Tx) error {
			// @logic act "UPDATE members SET last_seen"
			_, err := tx.Exec("UPDATE members SET last_seen=? WHERE id=?", store.Now(), r.Value("id"))
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	// @logic act "agent: name, project_id" s=5 only=podjecie
	return jsonval.NewDict("id", r.Value("id"), "name", r.Value("name"), "project_id", r.Value("project_id")), nil
}

// IsInternal tells whether an active member is one of the panel's own identities (RegisterBuiltin with internal),
// such as the planner the owner starts in the app.
func IsInternal(ctx context.Context, memberName string) (bool, error) {
	internal := false
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		r, err := store.Row(tx, "SELECT internal FROM members WHERE name=? AND revoked IS NULL", memberName)
		internal = jsonval.Truthy(store.Get(r, "internal"))
		return err
	})
	return internal, err
}

// MemberName is the exact name of an active member (any letter case accepted), for work assigned over MCP. kind ""
// accepts any member.
func MemberName(ctx context.Context, value any, kind string) (string, error) {
	n, err := name(ctx, value)
	if err != nil {
		return "", err
	}
	wanted := jsonval.Casefold(n)
	found := ""
	err = store.Transaction(ctx, false, func(tx *store.Tx) error {
		rows, err := store.Rows(tx, "SELECT name,kind FROM members WHERE revoked IS NULL AND internal=0")
		for _, r := range rows {
			if jsonval.Casefold(store.Str(r, "name")) == wanted && (kind == "" || r.Value("kind") == kind) {
				found = store.Str(r, "name")
				break
			}
		}
		return err
	})
	if err != nil || found != "" {
		return found, err
	}
	if kind == "human" {
		return "", invalid(ctx, "There is no active person named “{name}”. Names are in the Members view.", i18n.P{"name": value})
	}
	return "", invalid(ctx, "There is no active member named “{name}”. Names are in the Members view.", i18n.P{"name": value})
}

// isAlnum is str.isalnum() for one character.
func isAlnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// MentionsIn are the names of active members mentioned as @Name in a text, longest names first.
func MentionsIn(ctx context.Context, text string) ([]string, error) {
	var names []string
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		rows, err := store.Rows(tx, "SELECT name FROM members WHERE revoked IS NULL AND internal=0")
		for _, r := range rows {
			names = append(names, store.Str(r, "name"))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	// sorted(names, key=len, reverse=True) keeps the order of names of the same length.
	sortStableBy(names, func(a, b string) bool { return jsonval.Len(a) > jsonval.Len(b) })
	lowered := []rune(jsonval.Casefold(text))
	found := []string{}
	for _, n := range names {
		needle := []rune("@" + jsonval.Casefold(n))
		for start := 0; start+len(needle) <= len(lowered); {
			if string(lowered[start:start+len(needle)]) != string(needle) {
				start++
				continue
			}
			end := start + len(needle)
			before := start > 0 && (isAlnum(lowered[start-1]) || strings.ContainsRune("._-", lowered[start-1]))
			if !before && (end == len(lowered) || !(isAlnum(lowered[end]) || lowered[end] == '_')) && !containsString(found, n) {
				found = append(found, n)
			}
			start = end
		}
	}
	return found, nil
}

func containsString(values []string, v string) bool {
	for _, x := range values {
		if x == v {
			return true
		}
	}
	return false
}

func sortStableBy(values []string, less func(a, b string) bool) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && less(values[j], values[j-1]); j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
