package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/postgres"
	"golang.org/x/oauth2"
)

const (
	maxTokenRequest = 1024 // bytes
	minVerifier     = 43
	maxVerifier     = 128
)

var errCodeRefused = errors.New("auth: handoff code refused")

// serveAppToken trades a phone's one-time code and its verifier for a session
// token. The code is spent by its first try, right or wrong, unless the server
// fails.
func (this *service) serveAppToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	requestID := r.Context().Value(pkghttp.RequestIDKey)

	code, verifier, err := readRedemption(w, r)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	codeID, ok := this.checkedID(kindHandoff, code)
	if !ok {
		apierror.Write(w, r, apierror.Invalid("code is invalid or used"))
		return
	}

	// only now: a slow body must not hold a slot
	release, ok := this.slots.take()
	if !ok {
		this.logger.Warn("auth: session limit full", "request_id", requestID)
		apierror.Write(w, r, apierror.Unavailable("sign-in unavailable"))
		return
	}
	defer release()
	id, row, err := this.redeem(codeID, verifier)
	if errors.Is(err, errCodeRefused) {
		apierror.Write(w, r, apierror.Invalid("code is invalid or used"))
		return
	}
	if err != nil {
		this.logger.Error("auth: session not started", "error", err.Error(), "request_id", requestID)
		apierror.Write(w, r, apierror.Unavailable("sign-in unavailable"))
		return
	}
	this.settleSessions(this.db, row.Subject, row.CreatedAt)

	// Marshal cannot fail on a struct of strings.
	body, _ := json.Marshal(struct {
		Token     string `json:"token"`
		Subject   string `json:"subject"`
		Email     string `json:"email"`
		ExpiresAt string `json:"expiresAt"`
	}{
		Token:     tokenPrefix + this.checkedValue(kindApp, id),
		Subject:   row.Subject,
		Email:     row.Email,
		ExpiresAt: row.CreatedAt.Add(appAbsolute).UTC().Format(time.RFC3339),
	})
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// readRedemption is the token request's two fields; err is the problem to answer.
func readRedemption(w http.ResponseWriter, r *http.Request) (code, verifier string, err error) {
	// a parameter that does not parse is ignored with the others
	if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType != "application/json" {
		return "", "", apierror.UnsupportedMedia("body must be application/json")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxTokenRequest))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return "", "", apierror.TooLarge("request body too large")
	}
	if err != nil {
		return "", "", apierror.Invalid("malformed body")
	}

	// a map, since a struct's fields would match a key in any case
	var fields map[string]string
	if err := json.Unmarshal(body, &fields); err != nil {
		return "", "", apierror.Invalid("malformed body")
	}
	code, verifier = fields["code"], fields["verifier"]
	if len(fields) != 2 ||
		len(code) != checkedValueLength || !onlyHolds(code, "_-") ||
		len(verifier) < minVerifier || len(verifier) > maxVerifier || !onlyHolds(verifier, "._~-") {
		return "", "", apierror.Invalid("malformed body")
	}
	return code, verifier, nil
}

// redeem spends the handoff of codeID and inserts its session, in one
// transaction. It returns errCodeRefused, with the handoff spent, when the
// handoff is gone or expired or verifier is not its own; any other error leaves
// the handoff unspent. The caller holds a slot.
func (this *service) redeem(codeID []byte, verifier string) (id []byte, row Session, err error) {
	hash := sha256.Sum256(codeID)
	refused := false
	err = this.db.Transaction(func(tx postgres.Service) error {
		var rows []Handoff
		if _, err := tx.DeleteReturning(&rows, "code_hash = ?", hash[:]); err != nil {
			return err
		}
		if len(rows) == 0 || !this.now().Before(rows[0].ExpiresAt) || !madeChallenge(verifier, rows[0].Challenge) {
			// not an error, which would roll the delete back
			refused = true
			return nil
		}

		var err error
		id, row, err = this.insertSession(tx, rows[0].Subject, rows[0].Email, kindApp)
		return err
	})
	if err != nil {
		return nil, Session{}, err
	}
	if refused {
		return nil, Session{}, errCodeRefused
	}
	return id, row, nil
}

// madeChallenge reports whether challenge is verifier's S256 PKCE challenge.
func madeChallenge(verifier, challenge string) bool {
	return subtle.ConstantTimeCompare([]byte(oauth2.S256ChallengeFromVerifier(verifier)), []byte(challenge)) == 1
}
