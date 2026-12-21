package llm

import (
	"context"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

func TestW29CompleteLogPathOnly(t *testing.T) {
	server, got := newAnthropicServer(t, okReply("fine"))
	service := newServiceAt(t, server.URL, logger.NewService(), nil)

	ctx := pagectx.WithLogPath(context.Background(), "/invite/{code}")
	text, err := service.Complete(ctx, Request{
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
