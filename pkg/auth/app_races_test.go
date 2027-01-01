package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

// holdInsert holds every Insert until release, which gives what the insert then
// fails with, nil for nothing; a second release does nothing. held receives once
// an insert is held, and deleted once a Delete is about to run.
func holdInsert(t *testing.T, bed *sessionBed) (held, deleted <-chan struct{}, release func(err error)) {
	t.Helper()
	inserting, deleting, released := make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{})
	var failure error
	var once sync.Once
	release = func(err error) {
		once.Do(func() {
			failure = err
			close(released)
		})
	}
	t.Cleanup(func() { release(nil) })
	signal := func(ch chan<- struct{}) {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	bed.db.Before(func(call postgrestest.Call) error {
		switch call.Method {
		case "Insert":
			signal(inserting)
			<-released
			return failure
		case "Delete":
			signal(deleting)
		}
		return nil
	})
	return inserting, deleting, release
}

// A sign-out everywhere that starts while a redemption's transaction is open
// waits for it, and then ends the session it made.
func TestN10Redemption(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	cookie := bed.signIn(t, testSubject, testEmail)
	code := bed.storeHandoff(t, testSubject, testVerifier)
	signOutAll := sameOrigin(post(t, "/auth/signout-all"), cookie)

	redeemed, signedOut := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
	var running sync.WaitGroup
	t.Cleanup(running.Wait)
	held, deleted, release := holdInsert(t, bed)
	bed.db.Reset()

	running.Add(1)
	go func() {
		defer running.Done()
		redeemed <- bed.redeem(t, code, testVerifier)
	}()
	receive(t, held)
	wantCalls(t, bed.db, "DeleteReturning", 1)

	running.Add(1)
	go func() {
		defer running.Done()
		signedOut <- bed.send(t, signOutAll)
	}()
	receive(t, deleted)
	select {
	case rec := <-signedOut:
		t.Fatalf("the sign-out answered %d while the redemption was open", rec.Code)
	case <-time.After(200 * time.Millisecond):
	}
	wantCalls(t, bed.db, "Delete", 1)

	release(nil)
	token := wantToken(t, receive(t, redeemed))
	wantSignedOut(t, receive(t, signedOut))
	wantStored(t, bed, 0, 0)
	wantInvalid(t, bed.send(t, withToken("/guarded", token)))
}

// The answer of a redemption cut at its budget does not say whether the code is
// spent: the transaction goes on without the request.
func TestN5Stall(t *testing.T) {
	for _, tt := range []struct {
		name               string
		failure            error // the held insert's
		handoffs, sessions int   // once the stalled redemption has ended
	}{
		{"the transaction commits", nil, 0, 1},
		{"the transaction rolls back", errors.New("hooked failure"), 1, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bed := newBed(t, bedOptions{phone: true})
			code := bed.storeHandoff(t, testSubject, testVerifier)

			ended := make(chan struct{})
			h := pkghttp.Buffered(300*time.Millisecond, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(ended)
				bed.h.ServeHTTP(w, r)
			}))
			t.Cleanup(func() { receive(t, ended) })
			held, _, release := holdInsert(t, bed)

			rec := bed.sendTo(t, h, tokenRequest(strings.NewReader(redemption(code, testVerifier)), "application/json"))
			wantProblem(t, rec, http.StatusGatewayTimeout, "timeout", "request timed out", "")
			wantNoSetCookie(t, rec)
			if strings.Contains(rec.Body.String(), tokenPrefix) {
				t.Fatal("the cut answer holds a token")
			}
			receive(t, held)

			// the retry would wait on the row lock of a transaction still open
			release(tt.failure)
			receive(t, ended)
			bed.db.Before(nil)
			wantFreeSlots(t, bed.svc)
			wantStored(t, bed, tt.handoffs, tt.sessions)

			rec = bed.redeem(t, code, testVerifier)
			if tt.handoffs == 0 {
				wantRefusedCode(t, rec)
			} else {
				wantToken(t, rec)
			}
			wantStored(t, bed, 0, 1)
		})
	}
}
