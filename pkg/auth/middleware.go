package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

const maxTokenBytes = 8192

type identityKey struct{}

// FromContext returns the identity Middleware verified for this request.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityKey{}).(Identity)
	return id, ok
}

// Middleware leaves exactly PublicPaths() public.
func (this *service) Middleware() pkghttp.Middleware {
	public := map[string]bool{}
	for _, p := range this.publicPaths {
		public[p] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if public[r.URL.Path] {
				next.ServeHTTP(w, r)
				return
			}

			token, ok := bearerToken(r)
			if !ok {
				this.unauthorized(w, r, "authentication required", `Bearer resource_metadata="`+this.metadataURL+`"`)
				return
			}

			id, err := this.Verify(r.Context(), token)
			switch {
			case errors.Is(err, ErrUnavailable):
				apierror.Write(w, r, apierror.Unavailable("sign-in service unavailable"))
			case err != nil:
				this.unauthorized(w, r, "invalid token", `Bearer error="invalid_token", resource_metadata="`+this.metadataURL+`"`)
			default:
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, id)))
			}
		})
	}
}

func (this *service) unauthorized(w http.ResponseWriter, r *http.Request, detail, challenge string) {
	w.Header().Set("WWW-Authenticate", challenge)
	apierror.Write(w, r, apierror.Unauthorized(detail))
}

func bearerToken(r *http.Request) (string, bool) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" ||
		strings.Contains(token, " ") || len(token) > maxTokenBytes {
		return "", false
	}
	return token, true
}
