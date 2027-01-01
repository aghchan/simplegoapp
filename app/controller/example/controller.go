package controller

import (
	"time"

	"github.com/aghchan/simplegoapp/domain/example"
	"github.com/aghchan/simplegoapp/pkg/http"
)

type ExampleController struct {
	http.Controller

	ExampleService example.Service
}

func (this ExampleController) GET(w http.ResponseWriter, req *http.Request) {
	testParams := struct {
		P1   int      `json:"p1"`
		List []string `json:"list"`
	}{}

	err := this.ParseParams(req, &testParams)
	if err != nil {
		this.Problem(w, req, err)
		return
	}

	this.ExampleService.Hello()

	resp := exampleStruct{
		Test: "dumb",
	}
	this.Respond(w, req, 200, resp)
}

type exampleStruct struct {
	Test string `json:"test2"`
}

func (this ExampleController) POST(w http.ResponseWriter, req *http.Request) {
	sampleBody := struct {
		Field1 string `json:"field1"`
		Field2 []int  `json:"field2"`
	}{}

	err := this.ParseBody(req, &sampleBody)
	if err != nil {
		this.Problem(w, req, err)
		return
	}

	this.ExampleService.Bye()
}

// socketLife is how long a socket stays open after its handshake. Its caller
// is checked at the handshake alone, so a socket with no end would outlive the
// session that opened it.
var socketLife = time.Hour

type SocketController struct {
	http.Controller
}

func (this SocketController) SOCKET(w http.ResponseWriter, req *http.Request) {
	conn, out, err := this.Upgrade(w, req)
	if err != nil {
		return
	}
	defer conn.Close()
	defer close(out)
	// both, since a handler waiting to send to a client that has stopped
	// reading never reaches the read
	end := time.Now().Add(socketLife)
	conn.SetReadDeadline(end)
	conn.SetWriteDeadline(end)

	for {
		// at the deadline it tells the client that the socket is over
		_, err := this.ReadSocket(conn)
		if err != nil {
			break
		}

		this.SendMessage(out, struct {
			Field1 string `json:"testingSample"`
		}{Field1: "wooo"})
	}
}
