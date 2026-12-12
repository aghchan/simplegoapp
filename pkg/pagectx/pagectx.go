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
