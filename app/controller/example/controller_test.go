package controller

import (
	"errors"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
)

func TestSocketEndsAfterItsLife(t *testing.T) {
	life := socketLife
	socketLife = 100 * time.Millisecond
	t.Cleanup(func() { socketLife = life })

	controller := SocketController{Controller: http.Controller{Logger: logger.NewService()}}
	returned := make(chan struct{})
	srv := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, req *nethttp.Request) {
		defer close(returned)
		controller.SOCKET(w, req)
	}))
	defer srv.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, answer, err := conn.ReadMessage(); err != nil || string(answer) != `{"testingSample":"wooo"}` {
		t.Fatalf("first answer = %q, %v", answer, err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err = conn.ReadMessage()
	var timeout net.Error
	if err == nil || (errors.As(err, &timeout) && timeout.Timeout()) {
		t.Errorf("the next read ended with %v, want the socket closed by the server within 2 s", err)
	}
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Error("the handler has not returned 2 s after the socket's life ended")
	}
}
