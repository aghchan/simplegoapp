package pagectx

import (
	"context"
	"testing"
)

type testKey struct{}

func TestW24GuardMarked(t *testing.T) {
	marked := Mark(context.Background())
	cancelled, cancel := context.WithCancel(marked)
	defer cancel()
	grandchild := context.WithValue(cancelled, testKey{}, "v")

	for name, ctx := range map[string]context.Context{
		"marked": marked, "cancel child": cancelled, "value grandchild": grandchild,
	} {
		if err := Guard(ctx); err != ErrFromPage {
			t.Errorf("%s: Guard = %v, want ErrFromPage", name, err)
		}
		if !IsPage(ctx) {
			t.Errorf("%s: IsPage = false, want true", name)
		}
	}
}

func TestW24GuardUnmarked(t *testing.T) {
	bg := context.Background()
	for name, ctx := range map[string]context.Context{
		"background":  bg,
		"value child": context.WithValue(bg, testKey{}, "v"),
	} {
		if err := Guard(ctx); err != nil {
			t.Errorf("%s: Guard = %v, want nil", name, err)
		}
		if IsPage(ctx) {
			t.Errorf("%s: IsPage = true, want false", name)
		}
	}
}

func TestLogPath(t *testing.T) {
	if p, ok := LogPath(context.Background()); p != "" || ok {
		t.Errorf("LogPath(background) = (%q, %v), want (\"\", false)", p, ok)
	}
	const want = "/trips/{id}"
	ctx := WithLogPath(context.Background(), want)
	cancelled, cancel := context.WithCancel(ctx)
	defer cancel()
	for name, c := range map[string]context.Context{
		"set": ctx, "cancel child": cancelled, "without cancel": context.WithoutCancel(ctx),
	} {
		if p, ok := LogPath(c); p != want || !ok {
			t.Errorf("%s: LogPath = (%q, %v), want (%q, true)", name, p, ok, want)
		}
	}
}

func TestMarkAndLogPathIndependent(t *testing.T) {
	const p = "/trips/{id}"
	bg := context.Background()
	a := WithLogPath(Mark(bg), p)
	b := Mark(WithLogPath(bg, p))
	for name, c := range map[string]context.Context{
		"a": a, "b": b, "a without cancel": context.WithoutCancel(a), "b without cancel": context.WithoutCancel(b),
	} {
		if !IsPage(c) {
			t.Errorf("%s: IsPage = false, want true", name)
		}
		if got, ok := LogPath(c); got != p || !ok {
			t.Errorf("%s: LogPath = (%q, %v), want (%q, true)", name, got, ok, p)
		}
	}
	if got, ok := LogPath(Mark(bg)); got != "" || ok {
		t.Errorf("Mark alone: LogPath = (%q, %v), want (\"\", false)", got, ok)
	}
}
