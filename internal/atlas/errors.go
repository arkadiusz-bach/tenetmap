package atlas

import (
	"context"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
)

// The knowledge layer (memories, pages, the digest) answers with the app's error kinds and texts in the request's
// language, so the HTTP and MCP layers pass them on as they are. Older Atlas code still returns plain English errors.

func invalid(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Invalidf(i18n.T(ctx, text, params...))
}

func notFound(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.NotFoundf(i18n.T(ctx, text, params...))
}

func conflict(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Conflictf(i18n.T(ctx, text, params...))
}

func forbidden(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Forbiddenf(i18n.T(ctx, text, params...))
}
