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

// Cut gives one page of items: from the cursor, at most the limit of them and at most budget characters, but always
// one, so a single large item still comes. next is the cursor of the page after it, empty at the end.
func (p Page) Cut(ctx context.Context, items []any, budget int) (page []any, next string, err error) {
	limit, start, err := p.bounds(ctx, PageLimit, PageMax)
	if err != nil {
		return nil, "", err
	}
	page = []any{}
	size := 0
	for i := start; i < len(items) && int64(len(page)) < limit; i++ {
		n := Size(items[i]) + 2 // with the comma and the space after it
		if len(page) > 0 && size+n > budget {
			break
		}
		page = append(page, items[i])
		size += n
	}
	if end := start + len(page); end < len(items) {
		next = strconv.Itoa(end)
	}
	return page, next, nil
}

// Paged puts one page of items into an answer under key, with the number of all of them as total, the number given
// as count and next_cursor when more follow.
func (p Page) Paged(ctx context.Context, out py.Dict, key string, items []any, budget int) (py.Dict, error) {
	page, next, err := p.Cut(ctx, items, budget)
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
