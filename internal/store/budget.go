package store

// Answers that fit the context of an agent. What a read tool answers by default takes at most ReadBudget
// characters, however large the project grows: a list comes as short rows in pages, a long text as a line of an
// index, and the whole of one thing by its id.

import (
	"context"
	"strconv"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

const (
	// ReadBudget is how many characters the answer of a read tool may take by default. It is about ten thousand
	// tokens: what the client of an agent still puts into the conversation whole.
	ReadBudget = 30000
	// PageBudget is what the rows of one page may take; the rest of ReadBudget is for what stands around them.
	PageBudget = 24000
	// PageLimit is the number of rows of a page when the caller gives none, PageMax the most it may ask for.
	PageLimit, PageMax = 50, 200
)

// Page is the part of a list a caller asks for: Limit rows from Cursor, the next_cursor of the answer before. Nil
// fields are not given.
type Page struct{ Limit, Cursor any }

// Size is the number of characters a value takes in an answer.
func Size(v any) int { return utf8.RuneCountInString(ojson.Dumps(v, -1)) }

// bounds reads the limit (def when none is given) and the place the page starts at.
func (p Page) bounds(ctx context.Context, def, most int64) (limit int64, start int, err error) {
	limit = def
	if p.Limit != nil {
		n, ok := py.Int(p.Limit)
		if !ok || n < 1 || n > most {
			return 0, 0, invalid(ctx, "The limit is a whole number from 1 to {max}.", i18n.P{"max": most})
		}
		limit = n
	}
	if p.Cursor != nil && p.Cursor != "" {
		n, err := strconv.Atoi(py.Str(p.Cursor))
		if _, isText := p.Cursor.(string); !isText || err != nil || n < 0 {
			return 0, 0, invalid(ctx, "The cursor is the next_cursor of the answer before.")
		}
		start = n
	}
	return limit, start, nil
}

// span is the part of items a page holds: from the cursor, at most the limit of them and at most budget characters,
// but always one, so a single large item still comes.
func (p Page) span(ctx context.Context, items []any, budget int) (start, end int, err error) {
	return p.spanOf(ctx, items, budget, PageLimit)
}

// spanOf is span with rows as the number of items a page holds when the caller gives no limit.
func (p Page) spanOf(ctx context.Context, items []any, budget int, rows int64) (start, end int, err error) {
	limit, start, err := p.bounds(ctx, rows, PageMax)
	if err != nil {
		return 0, 0, err
	}
	start = min(start, len(items))
	size := 0
	for end = start; end < len(items) && int64(end-start) < limit; end++ {
		n := Size(items[end]) + 2 // with the comma and the space after it
		if end > start && size+n > budget {
			break
		}
		size += n
	}
	return start, end, nil
}

// Cut gives one page of items: from the cursor, at most the limit of them and at most budget characters, but always
// one, so a single large item still comes. next is the cursor of the page after it, empty at the end.
func (p Page) Cut(ctx context.Context, items []any, budget int) (page []any, next string, err error) {
	return p.cut(ctx, items, budget, PageLimit)
}

// cut is Cut with rows as the number of items a page holds when the caller gives no limit.
func (p Page) cut(ctx context.Context, items []any, budget int, rows int64) (page []any, next string, err error) {
	start, end, err := p.spanOf(ctx, items, budget, rows)
	if err != nil {
		return nil, "", err
	}
	if end < len(items) {
		next = strconv.Itoa(end)
	}
	return append([]any{}, items[start:end]...), next, nil
}

// Paged puts one page of items into an answer under key, with the number of all of them as total, the number given
// as count and next_cursor when more follow.
func (p Page) Paged(ctx context.Context, out py.Dict, key string, items []any, budget int) (py.Dict, error) {
	return p.paged(ctx, out, key, items, budget, PageLimit)
}

// Fitting is Paged for a list its reader sends back whole, such as the operations of a draft: without a limit from
// the caller a page holds all the items that fit the budget, not PageLimit of them, so a list that fits comes at
// once.
func (p Page) Fitting(ctx context.Context, out py.Dict, key string, items []any, budget int) (py.Dict, error) {
	return p.paged(ctx, out, key, items, budget, int64(len(items)))
}

func (p Page) paged(ctx context.Context, out py.Dict, key string, items []any, budget int, rows int64) (py.Dict, error) {
	page, next, err := p.cut(ctx, items, budget, rows)
	if err != nil {
		return nil, err
	}
	out.Set("total", int64(len(items)))
	out.Set("count", int64(len(page)))
	out.Set(key, page)
	if next != "" {
		out.Set("next_cursor", next)
	}
	return out, nil
}

// Entry is an item of an answer that holds several lists: Key names the list the item belongs to.
type Entry struct {
	Key  string
	Item any
}

// Split puts one page of entries into an answer, each into the list its key names. The lists of such an answer are
// read together, as one list in pages: total counts the entries of all of them, count those given, and next_cursor
// follows when more remain. keys are the lists the answer holds also when the page has none of their entries;
// another list comes only with the page that has entries of it.
func (p Page) Split(ctx context.Context, out py.Dict, rows []Entry, budget int, keys ...string) (py.Dict, error) {
	items := make([]any, len(rows))
	for i, row := range rows {
		items[i] = row.Item
	}
	start, end, err := p.span(ctx, items, budget)
	if err != nil {
		return nil, err
	}
	lists := map[string][]any{}
	for _, key := range keys {
		lists[key] = []any{}
	}
	order := append([]string{}, keys...)
	for _, row := range rows[start:end] {
		if _, known := lists[row.Key]; !known {
			order = append(order, row.Key)
		}
		lists[row.Key] = append(lists[row.Key], row.Item)
	}
	out.Set("total", int64(len(rows)))
	out.Set("count", int64(end-start))
	for _, key := range order {
		out.Set(key, lists[key])
	}
	if end < len(rows) {
		out.Set("next_cursor", strconv.Itoa(end))
	}
	return out, nil
}

// Shorten puts a list that has no pages of its own into an answer: the items that fit budget characters, but always
// one, and under <key>_total the number of all of them when some were left out. The answer says elsewhere how to
// read the rest. It returns the characters the items given take.
func Shorten(out py.Dict, key string, items []any, budget int) int {
	size, end := 0, 0
	for ; end < len(items); end++ {
		n := Size(items[end]) + 2
		if end > 0 && size+n > budget {
			break
		}
		size += n
	}
	out.Set(key, append([]any{}, items[:end]...))
	if end < len(items) {
		out.Set(key+"_total", int64(len(items)))
	}
	return size
}

// Within puts a list into an answer as Shorten does, but within spare, the characters the answer still has room
// for: a list whose first item does not fit them gives no row, only <key>_total. So what stands beside one large
// thing never takes its answer over the budget. It returns the characters the items given take.
func Within(out py.Dict, key string, items []any, budget, spare int) int {
	if len(items) > 0 && Size(items[0])+2 > spare {
		out.Set(key, []any{})
		out.Set(key+"_total", int64(len(items)))
		return 0
	}
	return Shorten(out, key, items, min(budget, spare))
}

// brief cuts a text for a row to limit characters; a cut text ends with an ellipsis.
func brief(text string, limit int) string {
	if py.Len(text) <= limit {
		return text
	}
	return py.Slice(text, 0, limit-1) + "…"
}

// Latest gives the last items of a list that fit budget characters, in their order, but always one: the end of a
// log is what a reader needs first. before, the earlier_cursor of the answer before, ends the page there instead of
// at the end of the list. earlier is the cursor for the items before the page, empty when it starts the list.
func Latest(ctx context.Context, items []any, before any, budget int) (page []any, earlier string, err error) {
	end := len(items)
	if before != nil && before != "" {
		n, err := strconv.Atoi(py.Str(before))
		if _, isText := before.(string); !isText || err != nil || n < 0 {
			return nil, "", invalid(ctx, "The cursor is the earlier_cursor of the answer before.")
		}
		if n < end {
			end = n
		}
	}
	start, size := end, 0
	for start > 0 {
		n := Size(items[start-1]) + 2
		if start < end && size+n > budget {
			break
		}
		size += n
		start--
	}
	if start > 0 {
		earlier = strconv.Itoa(start)
	}
	return append([]any{}, items[start:end]...), earlier, nil
}
