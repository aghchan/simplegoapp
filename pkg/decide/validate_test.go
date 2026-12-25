package decide

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
)

// j3Case changes one thing in markedRequest, which is otherwise valid.
type j3Case struct {
	name   string
	change func(req *Request)
}

// edit changes one question of a request; a map holds its questions by value.
func edit(name string, change func(question *Question)) func(req *Request) {
	return func(req *Request) {
		question := req.Questions[name]
		change(&question)
		req.Questions[name] = question
	}
}

// rename moves the yes/no question of markedRequest to another name.
func rename(name string) func(req *Request) {
	return func(req *Request) {
		question := req.Questions["sure"]
		delete(req.Questions, "sure")
		req.Questions[name] = question
	}
}

// questionCount replaces the questions with n yes/no questions.
func questionCount(n int) func(req *Request) {
	return func(req *Request) {
		question := req.Questions["sure"]
		req.Questions = map[string]Question{}
		for i := range n {
			req.Questions[fmt.Sprintf("q%d", i)] = question
		}
	}
}

func optionCount(n int) func(req *Request) {
	return edit("pick", func(question *Question) {
		question.Options = map[string]string{}
		for i := range n {
			question.Options[fmt.Sprintf("option%d", i)] = "An option."
		}
	})
}

func levelCount(n int) func(req *Request) {
	return edit("level", func(question *Question) {
		question.Levels = nil
		for i := range n {
			question.Levels = append(question.Levels, fmt.Sprintf("level %d", i))
		}
	})
}

func withInstructions(text string) func(req *Request) {
	return edit("pick", func(question *Question) { question.Instructions = text })
}

// option replaces the option "right" of markedRequest's choice.
func withOption(name, description string) func(req *Request) {
	return edit("pick", func(question *Question) {
		delete(question.Options, "right")
		question.Options[name] = description
	})
}

func withYesNo(trueText, falseText string) func(req *Request) {
	return edit("sure", func(question *Question) {
		question.True = trueText
		question.False = falseText
	})
}

// level replaces the middle level of markedRequest's scale.
func withLevel(text string) func(req *Request) {
	return edit("level", func(question *Question) { question.Levels[1] = text })
}

func withState(value any) func(req *Request) {
	return func(req *Request) { req.State = value }
}

func bytesOf(n int) string {
	return strings.Repeat("a", n)
}

// decideJ3 sends markedRequest with one change to a fake that answers ok.
func decideJ3(t *testing.T, change func(req *Request)) (*fake, *recorder, Result, error) {
	t.Helper()

	api := newFake(t, ok)
	svc, rec := newTestService(t, api.url, nil)
	req := markedRequest()
	change(&req)

	got, err := svc.Decide(context.Background(), req)

	return api, rec, got, err
}

// refusedJ3 asserts what every refused case shares and returns the error: a
// zero Result, no request, no log line and no marker.
func refusedJ3(t *testing.T, change func(req *Request)) error {
	t.Helper()

	api, rec, got, err := decideJ3(t, change)

	if err == nil {
		t.Error("err = nil, want a refusal")
	}
	if !reflect.DeepEqual(got, Result{}) {
		t.Errorf("Result = %+v, want zero", got)
	}
	if n := api.count(); n != 0 {
		t.Errorf("the fake got %d requests, want 0", n)
	}
	if lines := rec.lines(); len(lines) != 0 {
		t.Errorf("log lines = %q, want none", lines)
	}
	assertClean(t, rec, err)

	return err
}

func runInvalid(t *testing.T, cases []j3Case) {
	t.Helper()

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := refusedJ3(t, c.change)

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestJ3AtTheLimits(t *testing.T) {
	cases := []j3Case{
		{"1 question", questionCount(1)},
		{"20 questions", questionCount(20)},
		{"a question name of 1 byte", rename("a")},
		{"a question name of 64 bytes", rename("a" + strings.Repeat("b", 63))},
		{"a question name of a_1", rename("a_1")},
		{"instructions of 1 byte", withInstructions("a")},
		{"instructions of 1,000 bytes", withInstructions(bytesOf(1000))},
		{"instructions of 500 two-byte characters", withInstructions(strings.Repeat("é", 500))},
		{"a choice with 2 options", optionCount(2)},
		{"a choice with 20 options", optionCount(20)},
		{"an option name of 1 byte", withOption("a", "An option.")},
		{"an option name of 64 bytes", withOption(bytesOf(64), "An option.")},
		{"an option description of 1 byte", withOption("other", "a")},
		{"an option description of 1,000 bytes", withOption("other", bytesOf(1000))},
		{"a yes/no with 1 byte each", withYesNo("a", "b")},
		{"a yes/no with 1,000 bytes each", withYesNo(bytesOf(1000), bytesOf(1000))},
		{"a scale with 2 levels", levelCount(2)},
		{"a scale with 10 levels", levelCount(10)},
		{"a level of 1 byte", withLevel("a")},
		{"a level of 1,000 bytes", withLevel(bytesOf(1000))},
		{"a state of 32,000 bytes", withState(bytesOf(31998))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api, _, _, err := decideJ3(t, c.change)

			if err != nil {
				t.Errorf("err = %v, want nil", err)
			}
			if n := api.count(); n != 1 {
				t.Errorf("the fake got %d requests, want 1", n)
			}
		})
	}

	// The design's four limits in one request, and a check that the request
	// holds what the case counts.
	t.Run("20 questions, 20 options, 10 levels and a state of 32,000 bytes", func(t *testing.T) {
		var req Request
		api, _, _, err := decideJ3(t, func(changed *Request) {
			optionCount(20)(changed)
			levelCount(10)(changed)
			for i := range 17 {
				changed.Questions[fmt.Sprintf("q%d", i)] = changed.Questions["sure"]
			}
			changed.State = bytesOf(31998)
			req = *changed
		})

		if err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if n := api.count(); n != 1 {
			t.Fatalf("the fake got %d requests, want 1", n)
		}
		if got := len(req.Questions); got != 20 {
			t.Errorf("questions = %d, want 20", got)
		}
		if got := len(req.Questions["pick"].Options); got != 20 {
			t.Errorf("options = %d, want 20", got)
		}
		if got := len(req.Questions["level"].Levels); got != 10 {
			t.Errorf("levels = %d, want 10", got)
		}
		_, _, _, body := api.sent(1)
		var sent struct {
			State json.RawMessage `json:"state"`
		}
		if err := json.Unmarshal(body, &sent); err != nil {
			t.Fatalf("the request body is not JSON: %v", err)
		}
		if got := len(sent.State); got != 32000 {
			t.Errorf("the state sent is %d bytes, want 32,000", got)
		}
	})
}

func TestJ3OnePastEachLimit(t *testing.T) {
	runInvalid(t, []j3Case{
		{"nil questions", func(req *Request) { req.Questions = nil }},
		{"no questions", questionCount(0)},
		{"21 questions", questionCount(21)},
		{"an empty question name", rename("")},
		{"a question name of 65 bytes", rename("a" + strings.Repeat("b", 64))},
		{"a question name of A", rename("A")},
		{"a question name of 1a", rename("1a")},
		{"a question name of _a", rename("_a")},
		{"a question name of a-b", rename("a-b")},
		{"a question name of a b", rename("a b")},
		{"instructions of 0 bytes", withInstructions("")},
		{"instructions of 1,001 bytes", withInstructions(bytesOf(1001))},
		{"instructions of 500 two-byte characters and one more byte", withInstructions(strings.Repeat("é", 500) + "a")},
		{"a choice with no options", optionCount(0)},
		{"a choice with nil options", edit("pick", func(question *Question) { question.Options = nil })},
		{"a choice with 1 option", optionCount(1)},
		{"a choice with 21 options", optionCount(21)},
		{"an empty option name", withOption("", "An option.")},
		{"an option name of 65 bytes", withOption(bytesOf(65), "An option.")},
		{"an option description of 0 bytes", withOption("other", "")},
		{"an option description of 1,001 bytes", withOption("other", bytesOf(1001))},
		{"a yes/no with an empty True", withYesNo("", "It is not certain.")},
		{"a yes/no with an empty False", withYesNo("It is certain.", "")},
		{"a yes/no with a True of 1,001 bytes", withYesNo(bytesOf(1001), "It is not certain.")},
		{"a yes/no with a False of 1,001 bytes", withYesNo("It is certain.", bytesOf(1001))},
		{"a scale with no levels", levelCount(0)},
		{"a scale with 1 level", levelCount(1)},
		{"a scale with 11 levels", levelCount(11)},
		{"a level of 0 bytes", withLevel("")},
		{"a level of 1,001 bytes", withLevel(bytesOf(1001))},
		{"two equal levels", withLevel("high")},
	})
}

func TestJ3KindsAndForeignFields(t *testing.T) {
	kind := func(kind Kind) func(req *Request) {
		return edit("pick", func(question *Question) { question.Kind = kind })
	}
	options := func(question *Question) { question.Options = map[string]string{"left": "Left.", "right": "Right."} }
	levels := func(question *Question) { question.Levels = []string{"low", "high"} }
	trueText := func(question *Question) { question.True = "It is so." }
	falseText := func(question *Question) { question.False = "It is not so." }

	runInvalid(t, []j3Case{
		{"a kind of box", kind("box")},
		{"an empty kind", kind("")},
		{"a choice with True set", edit("pick", trueText)},
		{"a choice with False set", edit("pick", falseText)},
		{"a choice with Levels set", edit("pick", levels)},
		{"a yes/no with Options set", edit("sure", options)},
		{"a yes/no with Levels set", edit("sure", levels)},
		{"a scale with Options set", edit("level", options)},
		{"a scale with True set", edit("level", trueText)},
		{"a scale with False set", edit("level", falseText)},
	})
}

// refusingState is a state whose own MarshalJSON fails with a marker, which
// json.Marshal puts in its error's text.
type refusingState struct{}

func (refusingState) MarshalJSON() ([]byte, error) {
	return nil, errors.New(markerState)
}

func TestJ3State(t *testing.T) {
	selfHolding := map[string]any{}
	selfHolding["self"] = selfHolding

	const required = "decide: invalid request: state is required"
	const cannotEncode = "decide: invalid request: state cannot be encoded"
	cases := []struct {
		name  string
		state any
		text  string
	}{
		{"nil", nil, required},
		{"a typed nil pointer", (*int)(nil), required},
		{"a channel", map[string]any{"note": markerState, "value": make(chan int)}, cannotEncode},
		{"a func", map[string]any{"note": markerState, "value": func() {}}, cannotEncode},
		{"a NaN", map[string]any{"note": markerState, "value": math.NaN()}, cannotEncode},
		{"a map that holds itself", selfHolding, cannotEncode},
		{"a MarshalJSON that fails", refusingState{}, cannotEncode},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := refusedJ3(t, withState(c.state))

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
			if err != nil && err.Error() != c.text {
				t.Errorf("err text = %q, want %q", err.Error(), c.text)
			}
		})
	}
}

func TestJ3StateTooLarge(t *testing.T) {
	cases := []struct {
		name    string
		state   string
		encoded int
	}{
		{"32,001 bytes encoded", bytesOf(31999), 32001},
		{"6,000 raw bytes that encode to 36,002", strings.Repeat("<", 6000), 36002},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			encoded, err := json.Marshal(c.state)
			if err != nil || len(encoded) != c.encoded {
				t.Fatalf("the state encodes to %d bytes (%v), want %d", len(encoded), err, c.encoded)
			}

			err = refusedJ3(t, withState(c.state))

			if !errors.Is(err, ErrTooLarge) {
				t.Errorf("err = %v, want ErrTooLarge", err)
			}
			for name, other := range map[string]error{
				"ErrInvalid":          ErrInvalid,
				"ErrBadResponse":      ErrBadResponse,
				"pkghttp.ErrTooLarge": pkghttp.ErrTooLarge,
			} {
				if errors.Is(err, other) {
					t.Errorf("err = %v matches %s", err, name)
				}
			}
		})
	}
}
