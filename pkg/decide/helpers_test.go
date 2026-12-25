package decide

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The markers are placed wherever a secret, the state or provider text could
// leak from: the key, the state, a question, the URL's path and every body
// the fake serves. assertClean fails when one reaches a log line or an error.
const (
	markerKey   = "MARKER-KEY-1f0c"
	markerState = "MARKER-STATE-2e9d"
	markerInstr = "MARKER-INSTR-3a7b"
	markerOpt   = "MARKER-OPTION-4c5e"
	markerPath  = "MARKER-PATH-5d6f"
	markerBody  = "MARKER-BODY-6b8a"
	testModel   = "typesafe/jev-1.14"
)

var markers = []string{markerKey, markerState, markerInstr, markerOpt, markerPath, markerBody}

// recorder is a logger.Logger that keeps every line, safe for concurrent use.
type recorder struct {
	mu      sync.Mutex
	entries []string
}

func (this *recorder) record(level, msg string, kvs ...interface{}) {
	line := level + " " + msg
	for i := 0; i < len(kvs); i += 2 {
		if i+1 == len(kvs) {
			line += fmt.Sprintf(" %v", kvs[i])
			break
		}
		line += fmt.Sprintf(" %v=%v", kvs[i], kvs[i+1])
	}

	this.mu.Lock()
	defer this.mu.Unlock()
	this.entries = append(this.entries, line)
}

func (this *recorder) Info(msg string, kvs ...interface{})  { this.record("info", msg, kvs...) }
func (this *recorder) Warn(msg string, kvs ...interface{})  { this.record("warn", msg, kvs...) }
func (this *recorder) Error(msg string, kvs ...interface{}) { this.record("error", msg, kvs...) }
func (this *recorder) Fatal(msg string, kvs ...interface{}) { this.record("fatal", msg, kvs...) }

// lines returns one line per call: "<level> <msg> <key>=<value> ...".
func (this *recorder) lines() []string {
	this.mu.Lock()
	defer this.mu.Unlock()
	return append([]string(nil), this.entries...)
}

// reply is what the fake answers one request with.
type reply struct {
	status int
	header map[string]string
	body   string
}

type sentRequest struct {
	method, path string
	header       http.Header
	body         []byte
}

// fake is the Decisions API on loopback. It keeps every request it got.
type fake struct {
	url string // the httptest server's URL + "/" + markerPath

	t        *testing.T
	mu       sync.Mutex
	requests []sentRequest
}

// newFake serves respond's reply to each request; n counts requests from 1.
// No lock is held while respond runs.
func newFake(t *testing.T, respond func(n int, body []byte) reply) *fake {
	t.Helper()

	this := &fake{t: t}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		this.mu.Lock()
		this.requests = append(this.requests, sentRequest{
			method: r.Method,
			path:   r.URL.Path,
			header: r.Header.Clone(),
			body:   body,
		})
		n := len(this.requests)
		this.mu.Unlock()

		answer := respond(n, body)
		for key, value := range answer.header {
			w.Header().Set(key, value)
		}
		w.WriteHeader(answer.status)
		_, _ = io.WriteString(w, answer.body)
	}))
	t.Cleanup(server.Close)
	this.url = server.URL + "/" + markerPath

	return this
}

func (this *fake) count() int {
	this.mu.Lock()
	defer this.mu.Unlock()
	return len(this.requests)
}

// sent returns request n, counted from 1.
func (this *fake) sent(n int) (method, path string, header http.Header, body []byte) {
	this.t.Helper()

	this.mu.Lock()
	defer this.mu.Unlock()
	if n < 1 || n > len(this.requests) {
		this.t.Fatalf("the fake got %d requests, want request %d", len(this.requests), n)
	}
	request := this.requests[n-1]

	return request.method, request.path, request.header, request.body
}

func newTestService(t *testing.T, baseURL string, overrides map[string]interface{}) (*service, *recorder) {
	t.Helper()

	config := map[string]interface{}{
		"decide_api_key":         markerKey,
		"decide_model":           testModel,
		"decide_base_url":        baseURL,
		"decide_timeout_seconds": 5,
	}
	for key, value := range overrides {
		config[key] = value
	}
	rec := &recorder{}

	return NewService(config, rec).(*service), rec
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", name, err)
	}

	return data
}

// tutorialRequest is testdata/tutorial-request.json as Go values.
func tutorialRequest() Request {
	return Request{
		State: map[string]any{
			"customer_tier": "enterprise",
			"ticket":        "My checkout page shows a blank screen after I click Pay. I have tried two browsers.",
		},
		Questions: map[string]Question{
			"is_bug": {
				Kind:         KindYesNo,
				Instructions: "Is the customer reporting a software defect?",
				True:         "The customer describes broken or unexpected product behavior.",
				False:        "The customer is asking a question or requesting a feature.",
			},
			"team": {
				Kind:         KindChoice,
				Instructions: "Which team should own this ticket?",
				Options: map[string]string{
					"payments": "Checkout, billing, or payment processing issues.",
					"frontend": "Rendering, layout, or browser compatibility issues.",
					"account":  "Login, permissions, or profile issues.",
				},
			},
			"urgency": {
				Kind:         KindScale,
				Instructions: "How urgent is this ticket?",
				Levels:       []string{"Can wait for the next release", "Should be fixed this week", "Blocking revenue right now"},
			},
		},
	}
}

// markedRequest is one question of each kind, with a marker in the state, in
// an instruction and in an option description.
func markedRequest() Request {
	return Request{
		State: map[string]any{"note": markerState},
		Questions: map[string]Question{
			"pick": {
				Kind:         KindChoice,
				Instructions: "Which side? " + markerInstr,
				Options: map[string]string{
					"left":  "The left side. " + markerOpt,
					"right": "The right side.",
				},
			},
			"sure": {
				Kind:         KindYesNo,
				Instructions: "Is it certain?",
				True:         "It is certain.",
				False:        "It is not certain.",
			},
			"level": {
				Kind:         KindScale,
				Instructions: "How high is it?",
				Levels:       []string{"low", "mid", "high"},
			},
		},
	}
}

// answersFor returns a valid 200 body for the questions in a request body: a
// choice of the first option in sorted order, a noul of 0.5 and a score of 0.
// Its cost is 0.001, and a top-level "echo" holds every marker.
func answersFor(body []byte) string {
	var request struct {
		Questions map[string]struct {
			Type     string          `json:"type"`
			Criteria json.RawMessage `json:"criteria"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		panic("answersFor: the request body is not JSON: " + err.Error())
	}

	answers := map[string]any{}
	for name, question := range request.Questions {
		switch question.Type {
		case "choice":
			var options map[string]string
			if err := json.Unmarshal(question.Criteria, &options); err != nil {
				panic("answersFor: a choice's criteria are not an object: " + err.Error())
			}
			names := make([]string, 0, len(options))
			for option := range options {
				names = append(names, option)
			}
			sort.Strings(names)
			probabilities := map[string]float64{}
			for _, option := range names {
				probabilities[option] = 0
			}
			probabilities[names[0]] = 1
			answers[name] = map[string]any{
				"type":          "choice",
				"choice":        names[0],
				"confidence":    1,
				"probabilities": probabilities,
			}
		case "noul":
			answers[name] = map[string]any{"type": "noul", "noul": 0.5}
		case "score":
			var levels []string
			if err := json.Unmarshal(question.Criteria, &levels); err != nil {
				panic("answersFor: a score's criteria are not an array: " + err.Error())
			}
			probabilities := map[string]float64{}
			for i := range levels {
				probabilities[strconv.Itoa(i)] = 0
			}
			probabilities["0"] = 1
			answers[name] = map[string]any{
				"type":          "score",
				"score":         0,
				"confidence":    1,
				"probabilities": probabilities,
			}
		default:
			panic("answersFor: unknown question type " + question.Type)
		}
	}

	out, err := json.Marshal(map[string]any{
		"answers": answers,
		"usage":   map[string]any{"cost": 0.001},
		"echo":    strings.Join(markers, " "),
	})
	if err != nil {
		panic("answersFor: " + err.Error())
	}

	return string(out)
}

// ok answers 200 with answersFor(body).
func ok(n int, body []byte) reply {
	return reply{status: http.StatusOK, body: answersFor(body)}
}

// echo answers status with an error body that holds every marker.
func echo(status int) reply {
	body, err := json.Marshal(map[string]any{
		"error": map[string]any{"message": strings.Join(markers, " ")},
	})
	if err != nil {
		panic("echo: " + err.Error())
	}

	return reply{status: status, body: string(body)}
}

// assertClean fails for each marker found in a log line or, when err is
// non-nil, in its text.
func assertClean(t *testing.T, rec *recorder, err error) {
	t.Helper()

	for _, marker := range markers {
		for _, line := range rec.lines() {
			if strings.Contains(line, marker) {
				t.Errorf("log line holds %s: %s", marker, line)
			}
		}
		if err != nil && strings.Contains(err.Error(), marker) {
			t.Errorf("error holds %s: %s", marker, err.Error())
		}
	}
}
