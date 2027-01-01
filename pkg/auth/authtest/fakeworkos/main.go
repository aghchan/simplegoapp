// Command fakeworkos serves authtest's fake WorkOS for browser tests of a web
// app's sign-in, with POST /_fake/user to change who signs in.
package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"

	"github.com/aghchan/simplegoapp/pkg/auth/authtest"
	"github.com/aghchan/simplegoapp/pkg/http/apierror"
)

const maxBody = 64 << 10

func main() {
	addr := flag.String("addr", ":9100", "address to listen on")
	clientID := flag.String("client-id", "client_test", "the app's auth_client_id")
	flag.Parse()

	log.Printf("fake WorkOS for %s on %s", *clientID, *addr)
	log.Fatal(http.ListenAndServe(*addr, handler(authtest.NewWorkOS(*clientID))))
}

// handler is workos plus POST /_fake/user.
func handler(workos *authtest.WorkOS) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", workos)
	mux.HandleFunc("POST /_fake/user", func(w http.ResponseWriter, r *http.Request) {
		var user struct {
			ID    *string `json:"id"`
			Email *string `json:"email"`
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil || json.Unmarshal(raw, &user) != nil || user.ID == nil || user.Email == nil {
			apierror.Write(w, r, apierror.Invalid(`the body must be {"id","email"}, JSON of at most 64 KiB`))
			return
		}
		workos.SetUser(*user.ID, *user.Email)
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}
