package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

// unreadBody fails its test when it is read.
type unreadBody struct{ t *testing.T }

func (this unreadBody) Read([]byte) (int, error) {
	this.t.Error("the body was read")
	return 0, errors.New("read")
}

// post is a POST to path whose body must not be read.
func post(t *testing.T, path string) *http.Request {
	return httptest.NewRequest(http.MethodPost, path, unreadBody{t})
}

func wantSignedOut(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("got %d %q, want 204 and no body", rec.Code, rec.Body)
	}
	wantSessionCleared(t, rec)
}

func wantRows(t *testing.T, bed *sessionBed, subject string, want int) {
	t.Helper()
	if got := len(sessionRows(t, bed.db, subject)); got != want {
		t.Fatalf("%d rows of %s, want %d", got, subject, want)
	}
}

func TestS11SignOut(t *testing.T) {
	bed := newSessionBed(t)

	t.Run("ends the caller's session only", func(t *testing.T) {
		const subject = "user_01ENDS"
		cookie, other := bed.signIn(t, subject, testEmail), bed.signIn(t, subject, testEmail)

		wantSignedOut(t, bed.send(t, sameOrigin(post(t, "/auth/signout"), cookie)))
		wantRows(t, bed, subject, 1)
		wantInvalid(t, bed.send(t, guarded(cookie)))
		wantOK(t, bed.send(t, guarded(other)), subject)
	})

	for _, path := range []string{"/auth/signout", "/auth/signout-all"} {
		t.Run("connector caller "+path, func(t *testing.T) {
			// the connector caller's subject has a session, which stays
			const subject = "user_01CONNECTOR"
			bed.signIn(t, subject, testEmail)
			before := len(sessionRows(t, bed.db, subject))
			req := post(t, path)
			req.Header.Set("Authorization", "Bearer "+bed.connectorToken(subject))
			bed.db.Reset()

			rec := bed.send(t, req)
			wantProblem(t, rec, 403, "forbidden", "sign-out needs a session", "")
			wantNoSetCookie(t, rec)
			wantCalls(t, bed.db, "", 0)
			wantRows(t, bed, subject, before)
		})
	}

	t.Run("every call failing", func(t *testing.T) {
		cookie := bed.signIn(t, "user_01DOWN", testEmail)
		bed.db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })
		defer bed.db.Before(nil)

		rec := bed.send(t, sameOrigin(post(t, "/auth/signout"), cookie))
		wantProblem(t, rec, 503, "unavailable", "sign-in check unavailable", "")
		wantNoSetCookie(t, rec)
	})

	t.Run("only the delete failing", func(t *testing.T) {
		const subject = "user_01DELETE"
		cookie := bed.signIn(t, subject, testEmail)
		bed.db.Reset()
		bed.db.Before(failMethod("Delete"))
		defer bed.db.Before(nil)

		rec := bed.send(t, sameOrigin(post(t, "/auth/signout"), cookie))
		wantProblem(t, rec, 503, "unavailable", "sign-out unavailable", "")
		wantNoSetCookie(t, rec)
		wantCalls(t, bed.db, "Delete", 1)
		wantRows(t, bed, subject, 1)

		bed.db.Before(nil)
		wantSignedOut(t, bed.send(t, sameOrigin(post(t, "/auth/signout"), cookie)))
		wantRows(t, bed, subject, 0)
	})
}

func TestS12SignOutAll(t *testing.T) {
	bed := newSessionBed(t)
	const other = "user_01OTHER"
	otherCookie := bed.signIn(t, other, testEmail)

	t.Run("ends every session of the subject", func(t *testing.T) {
		cookies := []string{}
		for i := 0; i < 3; i++ {
			cookies = append(cookies, bed.signIn(t, testSubject, testEmail))
		}

		wantSignedOut(t, bed.send(t, sameOrigin(post(t, "/auth/signout-all"), cookies[1])))
		wantRows(t, bed, testSubject, 0)
		wantRows(t, bed, other, 1)
		for _, cookie := range cookies {
			wantInvalid(t, bed.send(t, guarded(cookie)))
		}
		wantOK(t, bed.send(t, guarded(otherCookie)), other)
	})

	t.Run("the delete failing", func(t *testing.T) {
		const subject = "user_01DELETE"
		cookie := bed.signIn(t, subject, testEmail)
		bed.signIn(t, subject, testEmail)
		bed.signIn(t, subject, testEmail)
		bed.db.Reset()
		bed.db.Before(failMethod("Delete"))
		defer bed.db.Before(nil)

		rec := bed.send(t, sameOrigin(post(t, "/auth/signout-all"), cookie))
		wantProblem(t, rec, 503, "unavailable", "sign-out unavailable", "")
		wantNoSetCookie(t, rec)
		wantCalls(t, bed.db, "Delete", 1)
		wantRows(t, bed, subject, 3)

		bed.db.Before(nil)
		wantSignedOut(t, bed.send(t, sameOrigin(post(t, "/auth/signout-all"), cookie)))
		wantRows(t, bed, subject, 0)
	})
}

// The handlers are called with the caller already resolved: with every slot
// taken, the middleware's own lookup would refuse the request first.
func TestS17SignOutBusy(t *testing.T) {
	bed := newSessionBed(t)
	routes := bed.svc.EnableWebSessions()

	for path, h := range map[string]http.Handler{
		"/auth/signout":     routes.SignOut,
		"/auth/signout-all": routes.SignOutAll,
	} {
		t.Run(path, func(t *testing.T) {
			bed.signIn(t, testSubject, testEmail)
			row := sessionRows(t, bed.db, testSubject)[0]
			resolved := func() *http.Request {
				ctx := context.WithValue(context.Background(), identityKey{}, Identity{Subject: row.Subject})
				ctx = context.WithValue(ctx, sessionKey{}, sessionCaller{hash: row.IDHash, kind: row.Kind, email: row.Email})
				return post(t, path).WithContext(ctx)
			}
			releases := []func(){}
			for i := 0; i < 32; i++ {
				release, ok := bed.svc.slots.take()
				if !ok {
					t.Fatalf("%d slots free, want 32", i)
				}
				defer release()
				releases = append(releases, release)
			}
			bed.db.Reset()
			busy := countLines(bed.log, "auth: session limit full")

			rec := bed.sendTo(t, h, resolved())
			wantProblem(t, rec, 503, "unavailable", "sign-out unavailable", "")
			wantNoSetCookie(t, rec)
			wantCalls(t, bed.db, "", 0)
			wantLines(t, bed.log, "auth: session limit full", busy+1)

			// one slot free: the sign-out holds it while it deletes
			releases[0]()
			bed.db.Before(func(postgrestest.Call) error {
				if release, ok := bed.svc.slots.take(); ok {
					release()
					t.Error("the delete ran without a slot")
				}
				return nil
			})
			defer bed.db.Before(nil)
			wantSignedOut(t, bed.sendTo(t, h, resolved()))
			wantCalls(t, bed.db, "Delete", 1)
			bed.db.Before(nil)
			wantRows(t, bed, testSubject, 0)
		})
	}
}
