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
		"marked":           marked,
		"cancel child":     cancelled,
		"value grandchild": grandchild,
		"without cancel":   context.WithoutCancel(marked),
	} {
		if err := Guard(ctx); err != ErrFromPage {
			t.Errorf("%s: Guard = %v, want ErrFromPage", name, err)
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
	}
}
