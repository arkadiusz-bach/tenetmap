package mcp

import (
	"context"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// wikiIndexLimit is how many pages index lists unless limit says otherwise, and wikiIndexMax the most it lists.
const (
	wikiIndexLimit = 100
	wikiIndexMax   = 500
)

// callWiki serves the wiki tool: the project's stored pages (kind wiki or doc). Every write is the actor's and is
// marked as an agent's, so a page the owner protected refuses it.
func callWiki(ctx context.Context, st *atlas.Store, a jsonval.Dict, actor, project string) (any, error) {
	arg := a.Value
	slug := strOpt(arg("slug"))
	switch action := strOpt(arg("action")); action {
	case "index":
		res, err := st.ListPages(ctx, project, strOpt(arg("kind")), strOpt(arg("query")))
		if err != nil {
			return nil, toolError(err)
		}
		// A catalog of hundreds of pages would fill the agent's context: the first limit pages, and whether more
		// match, as memory query answers.
		limit := min(intArg(arg("limit"), wikiIndexLimit), wikiIndexMax)
		truncated := len(res) > limit
		if truncated {
			res = res[:limit]
		}
		return toPyValue(map[string]any{"count": len(res), "truncated": truncated, "pages": res})

	case "get":
		if err := needSlug(ctx, slug); err != nil {
			return nil, err
		}
		if version := intArg(arg("version"), 0); version > 0 {
			res, err := st.GetPageVersion(ctx, project, slug, version)
			if err != nil {
				return nil, toolError(err)
			}
			return toPyValue(res)
		}
		res, err := st.GetPage(ctx, project, slug)
		if err != nil {
			return nil, toolError(err)
		}
		return toPyValue(res)

	case "search":
		query := strOpt(arg("query"))
		if query == "" {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the query to search the pages for."))
		}
		hits, err := st.SearchAll(ctx, project, query, []string{"page"}, min(intArg(arg("limit"), 10), 50))
		if err != nil {
			return nil, toolError(err)
		}
		return toPyValue(map[string]any{"count": len(hits), "hits": hits})

	case "save", "append":
		if err := needSlug(ctx, slug); err != nil {
			return nil, err
		}
		if err := RequireProject(ctx, project); err != nil {
			return nil, err
		}
		in := atlas.SavePageInput{ProjectID: project, Slug: slug, Kind: strOpt(arg("kind")), Title: strOpt(arg("title")),
			Body: strOpt(arg("content")), BaseVersion: intArg(arg("base_version"), 0), Note: strOpt(arg("note")),
			Author: actor, Agent: true}
		var res *atlas.Page
		var err error
		if action == "append" {
			res, err = st.AppendPage(ctx, in)
		} else {
			in.Summary, in.TaskID, in.ElementID = textArg(a, "summary"), textArg(a, "task_id"), textArg(a, "element_id")
			if _, ok := a.Get("tags"); ok {
				in.Tags = append([]string{}, strList(arg("tags"))...)
			}
			if _, ok := a.Get("related_paths"); ok {
				in.RelatedPaths = append([]string{}, strList(arg("related_paths"))...)
			}
			res, err = st.SavePage(ctx, in)
		}
		if err != nil {
			return nil, toolError(err)
		}
		return toPyValue(res)

	case "log":
		res, err := st.RecentPageChanges(ctx, project, min(intArg(arg("limit"), 20), 100))
		if err != nil {
			return nil, toolError(err)
		}
		return toPyValue(map[string]any{"count": len(res), "changes": res})

	case "verify":
		if err := needSlug(ctx, slug); err != nil {
			return nil, err
		}
		res, err := st.VerifyPage(ctx, project, slug, actor, true)
		if err != nil {
			return nil, toolError(err)
		}
		return toPyValue(res)

	default:
		return nil, apperr.Invalidf(i18n.T(ctx, "Unknown action {action} of the wiki tool.", i18n.P{"action": action}))
	}
}

func needSlug(ctx context.Context, slug string) error {
	if slug == "" {
		return apperr.Invalidf(i18n.T(ctx, "Give the slug of the page."))
	}
	return nil
}

// textArg is a text argument when the call gives it, so a save can keep what it leaves out.
func textArg(a jsonval.Dict, key string) *string {
	if v, ok := a.Get(key); ok {
		s := strOpt(v)
		return &s
	}
	return nil
}
