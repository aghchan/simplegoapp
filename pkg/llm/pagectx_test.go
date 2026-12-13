package llm

import (
	"context"
	"errors"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

func TestW29CompleteRefusesMarkedContext(t *testing.T) {
	marked := pagectx.Mark(context.Background())
	cancelable, cancel := context.WithCancel(marked)
	defer cancel()

	cases := map[string]context.Context{
		"marked":         marked,
		"cancel child":   cancelable,
		"detached child": context.WithoutCancel(marked),
	}

	for name, ctx := range cases {
		t.Run(name, func(t *testing.T) {
			server, got := newAnthropicServer(t, okReply("never"))
			service := newServiceAt(t, server.URL, logger.NewService(), nil)

			text, err := service.Complete(ctx, Request{
				Turns: []Turn{{Role: RoleUser, Content: "hi"}},
			})

			if text != "" {
				t.Errorf("text = %q, want empty", text)
			}
			if err != ErrFromPage {
				t.Errorf("err = %v, want ErrFromPage itself", err)
			}
			if !errors.Is(err, pagectx.ErrFromPage) {
				t.Errorf("err does not match pagectx.ErrFromPage")
			}
			if len(*got) != 0 {
				t.Errorf("provider got %d requests, want 0", len(*got))
			}
		})
	}
}

func TestW29CompleteUnmarkedUnchanged(t *testing.T) {
	server, got := newAnthropicServer(t, okReply("fine"))
	service := newServiceAt(t, server.URL, logger.NewService(), nil)

	text, err := service.Complete(context.Background(), Request{
		Turns: []Turn{{Role: RoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if text != "fine" {
		t.Errorf("text = %q, want fine", text)
	}
	if len(*got) != 1 {
		t.Errorf("provider got %d requests, want 1", len(*got))
	}
}
