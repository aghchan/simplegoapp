package weather

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

type otherKey struct{}

func TestF10PageContextRefused(t *testing.T) {
	f := newFake(t)
	s := f.service(&recordingLogger{})

	marked := pagectx.Mark(context.Background())
	child, cancelChild := context.WithCancel(marked)
	defer cancelChild()
	grandchild := context.WithValue(child, otherKey{}, "value")
	cancelled, cancel := context.WithCancel(marked)
	cancel()

	contexts := []struct {
		name string
		ctx  context.Context
	}{
		{"marked", marked},
		{"cancel child", child},
		{"value grandchild", grandchild},
		{"detached child", context.WithoutCancel(marked)},
		{"cancelled child", cancelled},
	}

	refused := func(t *testing.T, call string, isNil bool, err error) {
		t.Helper()
		if !isNil {
			t.Errorf("%s: a non-nil slice, want nil", call)
		}
		if err != ErrFromPage {
			t.Errorf("%s: err = %v, want ErrFromPage itself", call, err)
		}
		if !errors.Is(err, pagectx.ErrFromPage) {
			t.Errorf("%s: err does not match pagectx.ErrFromPage", call)
		}
	}

	for _, c := range contexts {
		t.Run(c.name, func(t *testing.T) {
			places, err := s.FindPlace(c.ctx, "Lisbon")
			refused(t, "FindPlace", places == nil, err)

			places, err = s.FindPlace(c.ctx, "")
			refused(t, "FindPlace with an empty name", places == nil, err)

			days, err := s.Days(c.ctx, testLat, testLon, "2026-11-27", "2026-11-29")
			refused(t, "Days", days == nil, err)

			days, err = s.Days(c.ctx, math.NaN(), 0, "x", "y")
			refused(t, "Days with invalid input", days == nil, err)
		})
	}

	if got := f.total(); got != 0 {
		t.Errorf("the fake received %d requests, want 0", got)
	}
}

func TestF10UnmarkedCallsSucceed(t *testing.T) {
	f := newFake(t)
	f.search("search/lisbon.json")
	f.dir("forecast3")
	s := f.service(&recordingLogger{})

	marked := pagectx.Mark(context.Background())
	if places, err := s.FindPlace(marked, "Lisbon"); err != ErrFromPage || places != nil {
		t.Errorf("marked FindPlace = %v, %v, want nil, ErrFromPage", places, err)
	}
	if days, err := s.Days(marked, testLat, testLon, "2026-11-27", "2026-11-29"); err != ErrFromPage || days != nil {
		t.Errorf("marked Days = %v, %v, want nil, ErrFromPage", days, err)
	}
	if got := f.total(); got != 0 {
		t.Fatalf("the fake received %d requests from marked calls, want 0", got)
	}

	places, err := s.FindPlace(context.Background(), "Lisbon")
	if err != nil || len(places) != 3 {
		t.Errorf("unmarked FindPlace = %d places, %v, want 3, nil", len(places), err)
	}
	days, err := s.Days(context.Background(), testLat, testLon, "2026-11-27", "2026-11-29")
	if err != nil || len(days) != 3 {
		t.Errorf("unmarked Days = %d days, %v, want 3, nil", len(days), err)
	}
}
