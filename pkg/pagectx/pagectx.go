// Package pagectx marks a request context as a page's or the sign-in
// callback's. Packages that make paid calls refuse a marked context with
// ErrFromPage, so a page request can never spend money.
//
// pagectx stays a leaf: it imports only context and errors, so pkg/http,
// apierror and the paid packages can all read it without importing each other.
package pagectx

import (
	"context"
	"errors"
)

type pageKey struct{}

type logPathKey struct{}

// ErrFromPage is what Guard returns for a page request.
var ErrFromPage = errors.New("pagectx: a page request cannot make a paid call")

// Mark returns ctx marked as a page request.
func Mark(ctx context.Context) context.Context {
	return context.WithValue(ctx, pageKey{}, true)
}

// Guard returns ErrFromPage on a marked context, else nil.
func Guard(ctx context.Context) error {
	if _, ok := ctx.Value(pageKey{}).(bool); ok {
		return ErrFromPage
	}
	return nil
}

// WithLogPath returns ctx carrying path as the one path a log line or problem
// may show for this request, in place of the real URL. An empty path returns
// ctx itself. It does not mark ctx: Guard still passes.
func WithLogPath(ctx context.Context, path string) context.Context {
	if path == "" {
		return ctx
	}
	return context.WithValue(ctx, logPathKey{}, path)
}

// LogPath returns the path stored by WithLogPath on ctx or an ancestor; ok is
// true exactly when a non-empty path was stored.
func LogPath(ctx context.Context) (path string, ok bool) {
	path, ok = ctx.Value(logPathKey{}).(string)
	return path, ok && path != ""
}
