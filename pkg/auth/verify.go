package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var algorithms = []string{"RS256", "ES256"}

type claims struct {
	jwt.RegisteredClaims
	SubProfile string `json:"sub_profile"`

	// Read only with a list set, and raw, so that neither can fail the decode.
	Email         json.RawMessage `json:"email"`
	EmailVerified json.RawMessage `json:"email_verified"`
}

// Validate refuses a token with no subject and the agent-profile tokens;
// workos is the only provider.
func (this claims) Validate() error {
	if this.Subject == "" {
		return errors.New("missing sub")
	}
	if this.SubProfile == "ai_agent" {
		return errors.New("agent token")
	}
	return nil
}

func (this *service) Verify(ctx context.Context, token string) (Identity, error) {
	opts := []jwt.ParserOption{
		jwt.WithIssuer(this.issuer),
		jwt.WithAudience(this.resource),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30 * time.Second),
		jwt.WithTimeFunc(func() time.Time { return this.now() }),
	}

	// Step 2: everything checkable without a key, before any fetch.
	unverified := &claims{}
	tok, _, err := jwt.NewParser().ParseUnverified(token, unverified)
	if err != nil {
		return Identity{}, ErrInvalidToken
	}
	alg, _ := tok.Header["alg"].(string)
	if !slices.Contains(algorithms, alg) {
		return Identity{}, ErrInvalidToken
	}
	kid, _ := tok.Header["kid"].(string)
	if kid == "" {
		return Identity{}, ErrInvalidToken
	}
	if jwt.NewValidator(opts...).Validate(unverified) != nil {
		return Identity{}, ErrInvalidToken
	}

	// Step 3: the key.
	key, err := this.key(ctx, kid)
	if err != nil {
		return Identity{}, err
	}
	switch key.(type) {
	case *rsa.PublicKey:
		if alg != "RS256" {
			return Identity{}, ErrInvalidToken
		}
	case *ecdsa.PublicKey:
		if alg != "ES256" {
			return Identity{}, ErrInvalidToken
		}
	default:
		return Identity{}, ErrInvalidToken
	}

	// Step 4: signature and claims, again, with the key.
	verified := &claims{}
	_, err = jwt.NewParser(append(opts, jwt.WithValidMethods(algorithms))...).
		ParseWithClaims(token, verified, func(*jwt.Token) (any, error) { return key, nil })
	if err != nil {
		return Identity{}, ErrInvalidToken
	}

	// Step 5: the account, only now, so that a forged token learns nothing.
	if !this.named(ctx, verified.Email, verified.EmailVerified) {
		return Identity{}, ErrNotAllowed
	}
	return Identity{Subject: verified.Subject}, nil
}
