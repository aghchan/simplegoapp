// Package pagectx marks a request context as a page's or the sign-in
// callback's, and carries the route pattern the request logs under. Packages
// that make paid calls refuse a marked context with ErrFromPage, so a page
// request can never spend money.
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

// IsPage reports whether ctx, or an ancestor, was marked by Mark.
func IsPage(ctx context.Context) bool {
	_, ok := ctx.Value(pageKey{}).(bool)
	return ok
}

// WithLogPath returns ctx carrying path as the route pattern to log.
func WithLogPath(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, logPathKey{}, path)
}

// LogPath returns the path set by WithLogPath, and false when none was set.
func LogPath(ctx context.Context) (path string, ok bool) {
	path, ok = ctx.Value(logPathKey{}).(string)
	return path, ok
}

// Guard returns ErrFromPage on a marked context, else nil.
func Guard(ctx context.Context) error {
	if IsPage(ctx) {
		return ErrFromPage
	}
	return nil
}
