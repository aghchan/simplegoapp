package apierror

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

func TestW22WriteOmitsInstance(t *testing.T) {
	for _, logged := range []bool{true, false} {
		r := httptest.NewRequest("GET", "/orders", nil)
		if logged {
			r = r.WithContext(pagectx.WithLogPath(r.Context(), "/orders"))
		}
		rec := httptest.NewRecorder()
		Write(rec, r, NotFound("x"))

		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("body: %v", err)
		}
		instance, ok := body["instance"]
		if logged && ok {
			t.Errorf("logged path: instance = %v, want none", instance)
		}
		if !logged && instance != "/orders" {
			t.Errorf("no logged path: instance = %v, want /orders", instance)
		}
	}
}
