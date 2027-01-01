package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

func wantRefusedCode(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	wantProblem(t, rec, http.StatusBadRequest, "invalid", "code is invalid or used", "")
	wantNoSetCookie(t, rec)
}

func wantNoSignIn(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	wantProblem(t, rec, http.StatusServiceUnavailable, "unavailable", "sign-in unavailable", "")
	wantNoSetCookie(t, rec)
}

// wantStored fails unless the database holds that many handoffs and sessions.
func wantStored(t *testing.T, bed *sessionBed, handoffs, sessions int) {
	t.Helper()
	if got := len(handoffRows(t, bed.db)); got != handoffs {
		t.Fatalf("%d handoffs, want %d", got, handoffs)
	}
	if got := len(allRows(t, bed.db)); got != sessions {
		t.Fatalf("%d sessions, want %d", got, sessions)
	}
}

func TestN3Token(t *testing.T) {
	for name, opts := range phoneBeds {
		t.Run(name, func(t *testing.T) {
			bed := newBed(t, opts)
			const subject, email = "user_01PHONE", "phone@example.test"
			bed.setUser(subject, email)
			code := bed.handoffCode(t, bed.finishPhone(t, bed.startPhone(t, testVerifier)))

			rec := bed.redeem(t, code, testVerifier)
			token := wantToken(t, rec)
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			var got struct{ Token, Subject, Email, ExpiresAt string }
			decoder := json.NewDecoder(rec.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&got); err != nil {
				t.Fatal(err)
			}
			if got.Subject != subject || got.Email != email {
				t.Errorf("a token of %q, %q, want %q, %q", got.Subject, got.Email, subject, email)
			}
			if want := bed.clock.Now().Add(30 * day).Format("2006-01-02T15:04:05Z"); got.ExpiresAt != want {
				t.Errorf("expiresAt = %q, want %q", got.ExpiresAt, want)
			}

			wantStored(t, bed, 0, 1)
			id, ok := bed.svc.checkedID("app", strings.TrimPrefix(token, "sgs1_"))
			if !ok {
				t.Fatal("the token's check bytes are not an app session's")
			}
			hash := sha256.Sum256(id)
			row := allRows(t, bed.db)[0]
			if row.Kind != "app" || !bytes.Equal(row.IDHash, hash[:]) {
				t.Errorf("a session of kind %q, want app, under the hash of the token's id", row.Kind)
			}

			wantOK(t, bed.send(t, withToken("/guarded", token)), subject)
			wantOK(t, bed.send(t, withToken("/auth/session", token)), `{"subject":"user_01PHONE","email":"phone@example.test"}`)

			second := bed.signInPhone(t)
			if second == token {
				t.Fatal("two sign-ins got one token")
			}
			wantStored(t, bed, 0, 2)
			for _, each := range []string{token, second} {
				wantOK(t, bed.send(t, withToken("/guarded", each)), subject)
			}
		})
	}
}

func TestN5Refused(t *testing.T) {
	t.Run("a character changed", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		code := bed.storeHandoff(t, testSubject, testVerifier)
		for name, setUp := range map[string]func(t *testing.T){
			"as it is":        func(*testing.T) {},
			"every slot held": func(t *testing.T) { holdSlots(t, bed.svc, 32) },
			"postgres stopped": func(t *testing.T) {
				bed.db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })
				t.Cleanup(func() { bed.db.Before(nil) })
			},
		} {
			t.Run(name, func(t *testing.T) {
				setUp(t)
				bed.db.Reset()
				for i := range code {
					other := "A"
					if code[i] == 'A' {
						other = "B"
					}
					wantRefusedCode(t, bed.redeem(t, code[:i]+other+code[i+1:], testVerifier))
				}
				wantCalls(t, bed.db, "", 0)
			})
		}
		wantStored(t, bed, 1, 0)
		wantToken(t, bed.redeem(t, code, testVerifier))
	})

	// wantNoRow fails unless rec refuses a code whose handoff is not there,
	// after the delete alone.
	wantNoRow := func(t *testing.T, bed *sessionBed, code string) {
		t.Helper()
		bed.db.Reset()
		rec := bed.redeem(t, code, testVerifier)
		wantCalls(t, bed.db, "DeleteReturning", 1)
		wantCalls(t, bed.db, "Transaction", 1)
		wantCalls(t, bed.db, "", 2)
		wantRefusedCode(t, rec)
	}

	t.Run("an unknown code", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		wantNoRow(t, bed, bed.svc.checkedValue("handoff", make([]byte, 32)))
		wantStored(t, bed, 0, 0)
	})

	t.Run("a second redemption", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		code := bed.storeHandoff(t, testSubject, testVerifier)
		wantToken(t, bed.redeem(t, code, testVerifier))
		wantNoRow(t, bed, code)
		wantStored(t, bed, 0, 1)
	})

	t.Run("the right verifier after a wrong one", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		code := bed.storeHandoff(t, testSubject, testVerifier)
		wantRefusedCode(t, bed.redeem(t, code, strings.Repeat("w", 43)))
		wantStored(t, bed, 0, 0)
		wantNoRow(t, bed, code)
		wantStored(t, bed, 0, 0)
	})

	t.Run("60 s old", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		code := bed.storeHandoff(t, testSubject, testVerifier)
		bed.clock.Advance(60 * time.Second)
		wantRefusedCode(t, bed.redeem(t, code, testVerifier))
		wantStored(t, bed, 0, 0)
		wantLines(t, bed.log, sessionNotStarted, 0)
	})

	t.Run("59 s old", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		code := bed.storeHandoff(t, testSubject, testVerifier)
		bed.clock.Advance(59 * time.Second)
		wantToken(t, bed.redeem(t, code, testVerifier))
		wantStored(t, bed, 0, 1)
	})
}

func TestN5Concurrent(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	code := bed.storeHandoff(t, testSubject, testVerifier)

	answers := make([]*httptest.ResponseRecorder, 16)
	var wg sync.WaitGroup
	for i := range answers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			answers[i] = bed.redeem(t, code, testVerifier)
		}()
	}
	wg.Wait()

	redeemed := 0
	for _, rec := range answers {
		if rec.Code == http.StatusOK {
			wantToken(t, rec)
			redeemed++
			continue
		}
		wantRefusedCode(t, rec)
	}
	if redeemed != 1 {
		t.Fatalf("%d redemptions got a token, want 1", redeemed)
	}
	wantStored(t, bed, 0, 1)
}

func TestN5Rollback(t *testing.T) {
	for name, fail := range map[string]func(bed *sessionBed){
		"the transaction": func(bed *sessionBed) { bed.db.Before(failMethod("Transaction")) },
		"the delete":      func(bed *sessionBed) { bed.db.Before(failMethod("DeleteReturning")) },
		"the insert":      func(bed *sessionBed) { bed.db.Before(failMethod("Insert")) },
		"the commit":      func(bed *sessionBed) { bed.svc.db = failingCommit{bed.db} },
	} {
		t.Run(name, func(t *testing.T) {
			bed := newBed(t, bedOptions{phone: true})
			code := bed.storeHandoff(t, testSubject, testVerifier)

			fail(bed)
			rec := bed.redeem(t, code, testVerifier)
			bed.db.Before(nil)
			bed.svc.db = bed.db

			wantNoSignIn(t, rec)
			wantStored(t, bed, 1, 0)
			wantLines(t, bed.log, sessionNotStarted, 1)
			wantLines(t, bed.log, phoneLine(sessionNotStarted, "error", "hooked failure"), 1)
			wantToken(t, bed.redeem(t, code, testVerifier))
			wantStored(t, bed, 0, 1)
		})
	}

	t.Run("every slot held", func(t *testing.T) {
		bed := newBed(t, bedOptions{phone: true})
		code := bed.storeHandoff(t, testSubject, testVerifier)
		t.Run("refused", func(t *testing.T) {
			holdSlots(t, bed.svc, 32)
			bed.db.Reset()
			rec := bed.redeem(t, code, testVerifier)
			wantCalls(t, bed.db, "", 0)
			wantNoSignIn(t, rec)
			wantLines(t, bed.log, phoneLine("auth: session limit full"), 1)
			wantLines(t, bed.log, sessionNotStarted, 0)
		})
		wantToken(t, bed.redeem(t, code, testVerifier))
	})
}

func TestN5SlotHeld(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	code := bed.storeHandoff(t, testSubject, testVerifier)

	t.Run("one slot left", func(t *testing.T) {
		holdSlots(t, bed.svc, 31)
		var calls []string
		bed.db.Before(func(call postgrestest.Call) error {
			calls = append(calls, call.Method)
			if release, ok := bed.svc.slots.take(); ok {
				release()
				t.Errorf("%s ran without a slot", call.Method)
			}
			if call.Method == "Delete" {
				// on a connection of its own, which sees only what is committed
				handoffs, sessions := len(handoffRows(t, bed.db.Service)), len(allRows(t, bed.db.Service))
				if handoffs != 0 || sessions != 1 {
					t.Errorf("the trim or sweep ran before the commit: %d handoffs and %d sessions, want 0 and 1", handoffs, sessions)
				}
			}
			return nil
		})
		rec := bed.redeem(t, code, testVerifier)
		bed.db.Before(nil)

		wantToken(t, rec)
		if want := []string{"Transaction", "DeleteReturning", "Insert", "Delete", "Delete", "Delete"}; !slices.Equal(calls, want) {
			t.Fatalf("calls = %q, want %q", calls, want)
		}
	})
	wantFreeSlots(t, bed.svc)
}

func TestS13PhoneSettles(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	for _, tt := range []struct {
		name, cond, line string
		lines            int // the sweep has two statements
	}{
		{"a failing trim", trimCond, "auth: session trim failed", 1},
		{"a failing sweep", sweepCond, "auth: sweep failed", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// a sweep is due each time
			bed.clock.Advance(time.Hour)
			code := bed.storeHandoff(t, testSubject, testVerifier)
			bed.db.Before(failCond(tt.cond))
			rec := bed.redeem(t, code, testVerifier)
			bed.db.Before(nil)

			token := wantToken(t, rec)
			wantLines(t, bed.log, tt.line, tt.lines)
			wantOK(t, bed.send(t, withToken("/guarded", token)), testSubject)
		})
	}
	wantLines(t, bed.log, sessionNotStarted, 0)

	t.Run("a subject at the cap", func(t *testing.T) {
		const subject = "user_01FULL"
		bed.person(subject)
		var hashes [][]byte
		for i := 0; i < 20; i++ {
			bed.clock.Advance(time.Second)
			_, row, err := bed.svc.startSession(bed.db, subject, testEmail, kindWeb)
			if err != nil {
				t.Fatal(err)
			}
			hashes = append(hashes, row.IDHash)
		}
		bed.clock.Advance(time.Second)

		token := wantToken(t, bed.redeem(t, bed.storeHandoff(t, subject, testVerifier), testVerifier))
		id, _ := bed.svc.checkedID(kindApp, strings.TrimPrefix(token, tokenPrefix))
		hash := sha256.Sum256(id)
		wantHashes(t, sessionRows(t, bed.db, subject), append(hashes[1:], hash[:]))
	})
}

func TestN6Request(t *testing.T) {
	const jsonType = "application/json"
	bed := newBed(t, bedOptions{phone: true})
	code := bed.storeHandoff(t, testSubject, testVerifier)
	good := redemption(code, testVerifier)
	type refusal struct {
		name, body      string
		types           []string
		status          int
		problem, detail string
	}
	var refusals []refusal
	add := func(name, body string, types []string, status int, problem, detail string) {
		refusals = append(refusals, refusal{name, body, types, status, problem, detail})
	}

	add("1,025 bytes", good+strings.Repeat(" ", 1025-len(good)), []string{jsonType}, http.StatusRequestEntityTooLarge, "payload_too_large", "request body too large")
	for name, types := range map[string][]string{
		"text/plain":      {"text/plain"},
		"no Content-Type": nil,
		"a form":          {"application/x-www-form-urlencoded"},
	} {
		add(name, good, types, http.StatusUnsupportedMediaType, "unsupported_media_type", "body must be application/json")
	}
	for name, body := range map[string]string{
		"not JSON":              "code",
		"empty":                 "",
		"null":                  "null",
		"an array":              "[]",
		"a string":              `"x"`,
		"a second value":        good + "{}",
		"an unknown field":      strings.TrimSuffix(good, "}") + `,"extra":"x"}`,
		"Code for code":         strings.Replace(good, `"code"`, `"Code"`, 1),
		"no code":               `{"verifier":"` + testVerifier + `"}`,
		"no verifier":           `{"code":"` + code + `"}`,
		"a number for code":     `{"code":1,"verifier":"` + testVerifier + `"}`,
		"a number for verifier": `{"code":"` + code + `","verifier":1}`,
		"null for code":         `{"code":null,"verifier":"` + testVerifier + `"}`,
		"null for verifier":     `{"code":"` + code + `","verifier":null}`,

		"a code of 63 characters":      redemption(code[:63], testVerifier),
		"a code of 65 characters":      redemption(code+"A", testVerifier),
		"a code with a plus":           redemption(code[:63]+"+", testVerifier),
		"a code with an equals":        redemption(code[:63]+"=", testVerifier),
		"a code with a dot":            redemption(code[:63]+".", testVerifier),
		"a verifier of 42 characters":  redemption(code, testVerifier[:42]),
		"a verifier of 129 characters": redemption(code, strings.Repeat("v", 129)),
		"a verifier with a plus":       redemption(code, testVerifier[:42]+"+"),
		"a verifier with a slash":      redemption(code, testVerifier[:42]+"/"),
	} {
		add(name, body, []string{jsonType}, http.StatusBadRequest, "invalid", "malformed body")
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			bed.db.Reset()
			rec := bed.sendToken(t, tokenRequest(strings.NewReader(tt.body), tt.types...))
			wantCalls(t, bed.db, "", 0)
			wantProblem(t, rec, tt.status, tt.problem, tt.detail, "")
			wantNoSetCookie(t, rec)
		})
	}
	wantStored(t, bed, 1, 0)
	wantToken(t, bed.redeem(t, code, testVerifier))
	wantLines(t, bed.log, sessionNotStarted, 0)

	for name, tt := range map[string]struct {
		verifier, contentType string
		length                int // the body is padded to it
	}{
		"a verifier of 43 characters":     {strings.Repeat("v", 43), jsonType, 0},
		"a verifier of 128 characters":    {strings.Repeat("v", 128), jsonType, 0},
		"a verifier with every mark":      {strings.Repeat("a", 40) + "._~-", jsonType, 0},
		"a body of 1,024 bytes":           {testVerifier, jsonType, 1024},
		"application/json with a charset": {testVerifier, "application/json; charset=utf-8", 0},
	} {
		t.Run(name, func(t *testing.T) {
			body := redemption(bed.storeHandoff(t, testSubject, tt.verifier), tt.verifier)
			body += strings.Repeat(" ", max(0, tt.length-len(body)))
			wantToken(t, bed.sendToken(t, tokenRequest(strings.NewReader(body), tt.contentType)))
		})
	}
}

func TestN6SlowBodies(t *testing.T) {
	bed := newBed(t, bedOptions{phone: true})
	cookie := bed.signIn(t, testSubject, testEmail)

	answers := make(chan *httptest.ResponseRecorder, 32)
	var bodies []*io.PipeWriter
	for i := 0; i < 32; i++ {
		read, write := io.Pipe()
		bodies = append(bodies, write)
		go func() {
			// a request answered early must not leave the write below waiting
			defer read.Close()
			answers <- bed.sendToken(t, tokenRequest(read, "application/json"))
		}()
	}
	for _, body := range bodies {
		// returns once the byte is read
		if _, err := body.Write([]byte("{")); err != nil {
			t.Errorf("a request ended before its body: %v", err)
		}
	}

	wantFreeSlots(t, bed.svc)
	wantOK(t, bed.send(t, guarded(cookie)), testSubject)

	for _, body := range bodies {
		body.CloseWithError(errors.New("the client left"))
	}
	for range bodies {
		wantProblem(t, receive(t, answers), http.StatusBadRequest, "invalid", "malformed body", "")
	}
}
