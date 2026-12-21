package pagectx

import (
	"context"
	"errors"
	"testing"
)

func TestW24LogPath(t *testing.T) {
	bg := context.Background()
	if path, ok := LogPath(bg); path != "" || ok {
		t.Errorf("LogPath(bg) = %q, %v; want empty, false", path, ok)
	}

	if got := WithLogPath(bg, ""); got != bg {
		t.Error("WithLogPath(bg, \"\") must return ctx itself")
	}
	if path, ok := LogPath(WithLogPath(bg, "")); path != "" || ok {
		t.Errorf("LogPath on empty path = %q, %v; want empty, false", path, ok)
	}

	set := WithLogPath(bg, "/invite/{code}")
	child, cancel := context.WithCancel(set)
	defer cancel()
	for name, ctx := range map[string]context.Context{"set": set, "child": child} {
		if path, ok := LogPath(ctx); path != "/invite/{code}" || !ok {
			t.Errorf("%s: LogPath = %q, %v; want /invite/{code}, true", name, path, ok)
		}
	}
}

func TestW24GuardWithLogPath(t *testing.T) {
	set := WithLogPath(context.Background(), "/x")
	child, cancel := context.WithCancel(set)
	defer cancel()
	if err := Guard(set); err != nil {
		t.Errorf("Guard(set) = %v, want nil", err)
	}
	if err := Guard(child); err != nil {
		t.Errorf("Guard(child) = %v, want nil", err)
	}

	marked := Mark(set)
	if err := Guard(marked); !errors.Is(err, ErrFromPage) {
		t.Errorf("Guard(marked) = %v, want ErrFromPage", err)
	}
	if path, ok := LogPath(marked); path != "/x" || !ok {
		t.Errorf("LogPath(marked) = %q, %v; want /x, true", path, ok)
	}
}
