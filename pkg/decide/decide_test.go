package decide

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

type testKey struct{}

func TestJ1TutorialRequest(t *testing.T) {
	api := newFake(t, ok)
	svc, _ := newTestService(t, api.url, nil)

	if _, err := svc.Decide(context.Background(), tutorialRequest()); err != nil {
		t.Fatalf("Decide: %v", err)
	}

	if got := api.count(); got != 1 {
		t.Fatalf("the fake got %d requests, want 1", got)
	}
	method, path, header, body := api.sent(1)
	if method != http.MethodPost {
		t.Errorf("method = %s, want POST", method)
	}
	if path != "/"+markerPath {
		t.Errorf("path = %s, want /%s", path, markerPath)
	}
	if got := header.Get("Authorization"); got != "Bearer "+markerKey {
		t.Errorf("Authorization = %q, want Bearer and the key", got)
	}
	if got := header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}

	var got, want map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("the request body is not JSON: %v", err)
	}
	if err := json.Unmarshal(fixture(t, "tutorial-request.json"), &want); err != nil {
		t.Fatalf("tutorial-request.json is not JSON: %v", err)
	}
	want["model"] = testModel
	want["provider"] = map[string]any{"data_collection": "deny", "zdr": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("request body:\n got %s\nwant the tutorial's request with model and provider set", body)
	}
}

func TestJ2TutorialResponse(t *testing.T) {
	response := string(fixture(t, "tutorial-response.json"))
	api := newFake(t, func(int, []byte) reply {
		return reply{status: http.StatusOK, body: response}
	})
	svc, _ := newTestService(t, api.url, nil)

	got, err := svc.Decide(context.Background(), tutorialRequest())
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}

	want := Result{
		Answers: map[string]Answer{
			"is_bug":  {Yes: 0.96},
			"team":    {Choice: "payments", Confidence: 0.67, Probabilities: map[string]float64{"payments": 0.78, "frontend": 0.22, "account": 0}},
			"urgency": {Score: 1.99, Confidence: 0.99, Probabilities: map[string]float64{"0": 0, "1": 0, "2": 1}},
		},
		CostUSD: 0.000019992,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Result:\n got %+v\nwant %+v", got, want)
	}
}

func TestJ12MarkedContext(t *testing.T) {
	if ErrFromPage != pagectx.ErrFromPage {
		t.Error("ErrFromPage is not pagectx.ErrFromPage")
	}

	marked := pagectx.Mark(context.Background())
	withDeadline, cancel := context.WithDeadline(marked, time.Now().Add(time.Hour))
	defer cancel()

	cases := map[string]context.Context{
		"marked":               marked,
		"child with deadline":  withDeadline,
		"child with value":     context.WithValue(marked, testKey{}, "v"),
		"child without cancel": context.WithoutCancel(marked),
	}
	for name, ctx := range cases {
		t.Run(name, func(t *testing.T) {
			api := newFake(t, ok)
			svc, rec := newTestService(t, api.url, nil)

			got, err := svc.Decide(ctx, markedRequest())

			if !reflect.DeepEqual(got, Result{}) {
				t.Errorf("Result = %+v, want zero", got)
			}
			if err != ErrFromPage {
				t.Errorf("err = %v, want ErrFromPage itself", err)
			}
			if !errors.Is(err, pagectx.ErrFromPage) {
				t.Error("err does not match pagectx.ErrFromPage")
			}
			if n := api.count(); n != 0 {
				t.Errorf("the fake got %d requests, want 0", n)
			}
			if lines := rec.lines(); len(lines) != 0 {
				t.Errorf("log lines = %q, want none", lines)
			}
		})
	}
}

func TestJ12MarkedBeforeValidation(t *testing.T) {
	api := newFake(t, ok)
	svc, _ := newTestService(t, api.url, nil)

	_, err := svc.Decide(pagectx.Mark(context.Background()), Request{})

	if err != ErrFromPage {
		t.Errorf("err = %v, want ErrFromPage", err)
	}
	if errors.Is(err, ErrInvalid) {
		t.Error("err matches ErrInvalid: validation ran before the page guard")
	}
	if n := api.count(); n != 0 {
		t.Errorf("the fake got %d requests, want 0", n)
	}
}

func TestG1SuccessLine(t *testing.T) {
	api := newFake(t, ok)
	svc, rec := newTestService(t, api.url, nil)

	_, err := svc.Decide(context.Background(), markedRequest())
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}

	lines := rec.lines()
	if len(lines) != 1 {
		t.Fatalf("log lines = %q, want exactly one", lines)
	}
	line := lines[0]
	if !strings.HasPrefix(line, "info decide ") {
		t.Errorf("line = %q, want it to start with \"info decide \"", line)
	}
	for _, pair := range []string{"model=typesafe/jev-1.14", "questions=[level pick sure]", "cost_usd=0.001", "duration_ms="} {
		if !strings.Contains(line, " "+pair) {
			t.Errorf("line = %q, want it to hold %q", line, pair)
		}
	}
	assertClean(t, rec, err)
}

func TestJ4NotA200(t *testing.T) {
	cases := map[string]func(n int, body []byte) reply{
		"400 echoing the markers": func(int, []byte) reply { return echo(http.StatusBadRequest) },
		"400 with valid answers": func(_ int, body []byte) reply {
			return reply{status: http.StatusBadRequest, body: answersFor(body)}
		},
		"201 with valid answers": func(_ int, body []byte) reply {
			return reply{status: http.StatusCreated, body: answersFor(body)}
		},
	}
	for name, respond := range cases {
		t.Run(name, func(t *testing.T) {
			api := newFake(t, respond)
			svc, rec := newTestService(t, api.url, nil)

			got, err := svc.Decide(context.Background(), markedRequest())

			if err != ErrBadResponse {
				t.Errorf("err = %v, want ErrBadResponse itself", err)
			}
			if !reflect.DeepEqual(got, Result{}) {
				t.Errorf("Result = %+v, want zero", got)
			}
			if n := api.count(); n != 1 {
				t.Errorf("the fake got %d requests, want 1", n)
			}
			assertClean(t, rec, err)
		})
	}
}

func TestErrorTexts(t *testing.T) {
	sentinels := []struct {
		err  error
		text string
	}{
		{ErrInvalid, "decide: invalid request"},
		{ErrTooLarge, "decide: state too large"},
		{ErrNoCredit, "decide: no credit"},
		{ErrBadResponse, "decide: bad response"},
		{ErrUnavailable, "decide: unavailable"},
	}
	for i, sentinel := range sentinels {
		if got := sentinel.err.Error(); got != sentinel.text {
			t.Errorf("error text = %q, want %q", got, sentinel.text)
		}
		for _, other := range sentinels[i+1:] {
			if sentinel.err == other.err {
				t.Errorf("%q and %q are one error", sentinel.text, other.text)
			}
		}
	}
}
