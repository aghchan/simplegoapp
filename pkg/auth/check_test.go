package auth

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/postgres/postgrestest"
)

// webVector is the web cookie's value for an id of 32 zero bytes, with
// testWebSecret and no list. It and the values below were computed apart from
// this code.
const webVector = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAzfG8rFqGRnpwWv2viMd4i"

func TestCheckedValueVector(t *testing.T) {
	const listed = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAB4ne8Q2RCeh28hYH1krl0U"
	for _, tt := range []struct{ name, list, kind, other, want string }{
		{"no list, web", "", "web", "app", webVector},
		{"no list, app", "", "app", "web", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABTsGmztFSzgM3jAsBqwZAI"},
		{"no list, handoff", "", "handoff", "app", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABw46n3dUuBLe3wTqRWrF5E"},
		{"a list", "Ana.Named@example.test, kim@example.test", "web", "app", listed},
		{"the same list in another order", " KIM@example.test,ana.named@example.test,kim@example.test", "web", "app", listed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := webConfig(authtest.NewIssuer(t), "")
			withList(tt.list)(config)
			s := NewService(config, &recordingLogger{}, nil).(*service)

			room := make([]byte, 64)
			id := room[:32]
			value := s.checkedValue(tt.kind, id)
			if value != tt.want {
				t.Fatalf("value = %q, want %q", value, tt.want)
			}
			if !bytes.Equal(room, make([]byte, 64)) {
				t.Fatal("checkedValue wrote past its caller's id")
			}
			if got, ok := s.checkedID(tt.kind, value); !ok || !bytes.Equal(got, id) {
				t.Fatalf("checkedID = %x, %v, want the id", got, ok)
			}
			if _, ok := s.checkedID(tt.other, value); ok {
				t.Fatalf("a value for %s passed for %s", tt.kind, tt.other)
			}
		})
	}
}

func TestNP6MadeUp(t *testing.T) {
	bed := newSessionBed(t)
	live := bed.signIn(t, testSubject, testEmail)
	raw, err := base64.RawURLEncoding.DecodeString(live)
	if err != nil || len(raw) != 48 {
		t.Fatalf("the live value decodes to %d bytes (%v), want 48", len(raw), err)
	}
	id := raw[:32]
	random := make([]byte, 48)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}

	type madeUp struct{ name, value string }
	values := []madeUp{
		{"random", base64.RawURLEncoding.EncodeToString(random)},
		{"for another kind", bed.svc.checkedValue("app", id)},
		{"the id alone", base64.RawURLEncoding.EncodeToString(id)},
		{"one character short", live[:63]},
		{"one character long", live + "A"},
		{"not base64url", live[:63] + "!"},
		{"empty", ""},
	}
	for i := range live {
		other := "A"
		if live[i] == 'A' {
			other = "B"
		}
		values = append(values, madeUp{fmt.Sprintf("character %d changed", i), live[:i] + other + live[i+1:]})
	}

	wantRefused := func(t *testing.T) {
		t.Helper()
		lines := len(bed.log.Entries())
		for _, tt := range values {
			t.Run(tt.name, func(t *testing.T) {
				bed.db.Reset()
				rec := bed.send(t, guarded(tt.value))
				wantCalls(t, bed.db, "", 0)
				wantInvalid(t, rec)
				wantSessionCleared(t, rec)
			})
		}
		if got := bed.log.Entries()[lines:]; len(got) != 0 {
			t.Fatalf("log lines = %q, want none", got)
		}
	}

	t.Run("as it is", wantRefused)
	t.Run("every slot held", func(t *testing.T) {
		for i := 0; i < 32; i++ {
			release, ok := bed.svc.slots.take()
			if !ok {
				t.Fatalf("%d slots free, want 32", i)
			}
			defer release()
		}
		wantRefused(t)
	})
	t.Run("postgres failing", func(t *testing.T) {
		bed.db.Before(func(postgrestest.Call) error { return errors.New("hooked failure") })
		defer bed.db.Before(nil)
		wantRefused(t)
	})

	wantOK(t, bed.send(t, guarded(live)), testSubject)
}
