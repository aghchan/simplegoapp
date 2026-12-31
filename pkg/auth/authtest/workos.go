package authtest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

const (
	maxWorkOSBody = 64 << 10
	codeTTL       = 10 * time.Minute
)

// WorkOS is a fake of the two WorkOS calls a web sign-in makes: authorize,
// which signs the current user in at once, and the code exchange. Create one
// with NewWorkOS and serve it at auth_workos_base_url.
type WorkOS struct {
	clientID string

	mu    sync.Mutex
	user  workosUser
	codes map[string]issuedCode
}

type workosUser struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"` // always true
}

type issuedCode struct {
	challenge string
	at        time.Time
}

// NewWorkOS is a fake for the app whose auth_client_id is clientID. Its user
// is user_01TEST, user_01TEST@example.test, until SetUser.
func NewWorkOS(clientID string) *WorkOS {
	return &WorkOS{
		clientID: clientID,
		user:     workosUser{ID: "user_01TEST", Email: "user_01TEST@example.test", EmailVerified: true},
		codes:    map[string]issuedCode{},
	}
}

// SetUser makes id and email the user every later exchange answers.
func (this *WorkOS) SetUser(id, email string) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.user = workosUser{ID: id, Email: email, EmailVerified: true}
}

func (this *WorkOS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + r.URL.Path {
	case "GET /user_management/authorize":
		this.authorize(w, r)
	case "POST /user_management/authenticate":
		this.authenticate(w, r)
	default:
		apierror.Write(w, r, apierror.NotFound("not a call this fake answers"))
	}
}

func (this *WorkOS) authorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if query.Get("client_id") != this.clientID {
		apierror.Write(w, r, apierror.Invalid("client_id does not match"))
		return
	}
	to, err := url.Parse(query.Get("redirect_uri"))
	if err != nil || !to.IsAbs() {
		apierror.Write(w, r, apierror.Invalid("redirect_uri must be an absolute URL"))
		return
	}
	challenge := query.Get("code_challenge")
	if challenge == "" {
		apierror.Write(w, r, apierror.Invalid("code_challenge must be set"))
		return
	}

	code := rand.Text()
	this.mu.Lock()
	this.dropOldCodes()
	this.codes[code] = issuedCode{challenge: challenge, at: time.Now()}
	this.mu.Unlock()

	back := to.Query()
	back.Set("code", code)
	back.Set("state", query.Get("state"))
	to.RawQuery = back.Encode()
	http.Redirect(w, r, to.String(), http.StatusFound)
}

func (this *WorkOS) authenticate(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
		Code         string `json:"code"`
		CodeVerifier string `json:"code_verifier"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWorkOSBody))
	if err != nil || json.Unmarshal(raw, &request) != nil {
		apierror.Write(w, r, apierror.Invalid("the body must be JSON of at most 64 KiB"))
		return
	}
	if request.ClientID != this.clientID || request.ClientSecret == "" {
		apierror.Write(w, r, apierror.Invalid("client_id does not match or client_secret is not set"))
		return
	}

	sum := sha256.Sum256([]byte(request.CodeVerifier))
	user, ok := this.redeem(request.Code, base64.RawURLEncoding.EncodeToString(sum[:]))
	if !ok {
		apierror.Write(w, r, apierror.Invalid("the code is unknown, used or old, or code_verifier does not match"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]workosUser{"user": user})
}

// redeem spends code, whether or not challenge is the one it was issued for.
func (this *WorkOS) redeem(code, challenge string) (workosUser, bool) {
	this.mu.Lock()
	defer this.mu.Unlock()
	this.dropOldCodes()
	issued, ok := this.codes[code]
	delete(this.codes, code)
	return this.user, ok && issued.challenge == challenge
}

// dropOldCodes is called with mu held.
func (this *WorkOS) dropOldCodes() {
	for code, issued := range this.codes {
		if time.Since(issued.at) >= codeTTL {
			delete(this.codes, code)
		}
	}
}
