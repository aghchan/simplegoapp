package decide

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// mebibyte is the most bytes of a response body that Decide reads.
const mebibyte = 1048576

// tutorialBody is tutorial-response.json decoded, changed by change and
// encoded again, with a top-level "echo" that holds every marker.
func tutorialBody(t *testing.T, change func(body map[string]any)) string {
	t.Helper()

	var body map[string]any
	if err := json.Unmarshal(fixture(t, "tutorial-response.json"), &body); err != nil {
		t.Fatalf("tutorial-response.json is not JSON: %v", err)
	}
	body["echo"] = strings.Join(markers, " ")
	if change != nil {
		change(body)
	}
	out, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("encoding the changed response: %v", err)
	}

	return string(out)
}

// bodyWith is a body case: the tutorial's response with one change.
func bodyWith(change func(body map[string]any)) func(t *testing.T) string {
	return func(t *testing.T) string {
		t.Helper()
		return tutorialBody(t, change)
	}
}

// bodyText is a body case that JSON encoding cannot express: the encoded
// tutorial response with one piece of its text replaced.
func bodyText(from, to string) func(t *testing.T) string {
	return func(t *testing.T) string {
		t.Helper()

		body := tutorialBody(t, nil)
		if n := strings.Count(body, from); n != 1 {
			t.Fatalf("the encoded response holds %q %d times, want once", from, n)
		}

		return strings.Replace(body, from, to, 1)
	}
}

func answersIn(body map[string]any) map[string]any {
	return body["answers"].(map[string]any)
}

// setAnswer replaces the whole answer to one question.
func setAnswer(question string, answer any) func(body map[string]any) {
	return func(body map[string]any) { answersIn(body)[question] = answer }
}

// dropAnswer deletes the answer to one question.
func dropAnswer(question string) func(body map[string]any) {
	return func(body map[string]any) { delete(answersIn(body), question) }
}

// setField gives one field of one answer a value.
func setField(question, field string, value any) func(body map[string]any) {
	return func(body map[string]any) { answersIn(body)[question].(map[string]any)[field] = value }
}

// dropField deletes one field of one answer.
func dropField(question, field string) func(body map[string]any) {
	return func(body map[string]any) { delete(answersIn(body)[question].(map[string]any), field) }
}

// teamProbabilities sets the choice's probabilities, in the tutorial's order.
func teamProbabilities(payments, frontend, account float64) func(body map[string]any) {
	return setField("team", "probabilities", map[string]any{"payments": payments, "frontend": frontend, "account": account})
}

func setUsage(usage any) func(body map[string]any) {
	return func(body map[string]any) { body["usage"] = usage }
}

// badResponses is every 200 body that Decide refuses with ErrBadResponse. Each
// answers tutorialRequest and holds every marker.
var badResponses = []struct {
	name string
	body func(t *testing.T) string
}{
	// The shape of the body.
	{"a body that is not JSON", func(*testing.T) string { return "not json " + strings.Join(markers, " ") }},
	{"answers missing", bodyWith(func(body map[string]any) { delete(body, "answers") })},
	{"answers a string", bodyWith(func(body map[string]any) { body["answers"] = "none" })},
	{"a 200 with an error body", func(t *testing.T) string {
		t.Helper()
		body, err := json.Marshal(map[string]any{
			"error": map[string]any{"message": strings.Join(markers, " "), "code": 500},
		})
		if err != nil {
			t.Fatalf("encoding the error body: %v", err)
		}
		return string(body)
	}},

	// One answer, missing or not an object.
	{"team missing", bodyWith(dropAnswer("team"))},
	{"team is 7", bodyWith(setAnswer("team", 7))},
	{"team is null", bodyWith(setAnswer("team", nil))},

	// A type that is not the question's kind.
	{"team answered as a noul", bodyWith(setAnswer("team", map[string]any{"type": "noul", "noul": 0.5}))},
	{"is_bug answered with team's choice answer", bodyWith(func(body map[string]any) {
		answersIn(body)["is_bug"] = answersIn(body)["team"]
	})},
	{"urgency answered as a noul", bodyWith(setAnswer("urgency", map[string]any{"type": "noul", "noul": 0.5}))},
	{"team without type", bodyWith(dropField("team", "type"))},
	{"is_bug without type", bodyWith(dropField("is_bug", "type"))},
	{"urgency without type", bodyWith(dropField("urgency", "type"))},

	// A missing field, per kind.
	{"team without choice", bodyWith(dropField("team", "choice"))},
	{"team without confidence", bodyWith(dropField("team", "confidence"))},
	{"team without probabilities", bodyWith(dropField("team", "probabilities"))},
	{"is_bug without noul", bodyWith(dropField("is_bug", "noul"))},
	{"urgency without score", bodyWith(dropField("urgency", "score"))},
	{"urgency without confidence", bodyWith(dropField("urgency", "confidence"))},
	{"urgency without probabilities", bodyWith(dropField("urgency", "probabilities"))},

	// A choice that is not an option.
	{"team choice of billing", bodyWith(setField("team", "choice", "billing"))},

	// Probability keys that are not the options or the levels. Each set
	// still sums to 1.
	{"team probabilities without account", bodyWith(setField("team", "probabilities", map[string]any{"payments": 0.78, "frontend": 0.22}))},
	{"team probabilities with billing added", bodyWith(setField("team", "probabilities", map[string]any{"payments": 0.78, "frontend": 0.22, "account": 0, "billing": 0}))},
	{"urgency probabilities with keys 0 and 1 only", bodyWith(setField("urgency", "probabilities", map[string]any{"0": 0, "1": 1}))},
	{"urgency probabilities with keys 0, 1 and 3", bodyWith(setField("urgency", "probabilities", map[string]any{"0": 0, "1": 0, "3": 1}))},
	{"urgency probabilities with a key 3 added", bodyWith(setField("urgency", "probabilities", map[string]any{"0": 0, "1": 0, "2": 1, "3": 0}))},

	// Numbers out of 0 to 1. The sums of 1.01 and 0.99 are within the
	// tolerance, so only the range refuses those two.
	{"team probability of 1.5", bodyWith(teamProbabilities(1.5, 0, 0))},
	{"team probability of 1.01", bodyWith(teamProbabilities(1.01, 0, 0))},
	{"team probability of -0.01", bodyWith(teamProbabilities(1, -0.01, 0))},
	{"team confidence of -0.01", bodyWith(setField("team", "confidence", -0.01))},
	{"team confidence of 1.01", bodyWith(setField("team", "confidence", 1.01))},
	{"urgency confidence of -0.01", bodyWith(setField("urgency", "confidence", -0.01))},
	{"urgency confidence of 1.01", bodyWith(setField("urgency", "confidence", 1.01))},
	{"noul of -0.01", bodyWith(setField("is_bug", "noul", -0.01))},
	{"noul of 1.01", bodyWith(setField("is_bug", "noul", 1.01))},

	// Values that are not numbers.
	{"score of 1e999", bodyText(`"score":1.99`, `"score":1e999`)},
	{"noul of the string NaN", bodyWith(setField("is_bug", "noul", "NaN"))},
	{"noul of a bare NaN", bodyText(`"noul":0.96`, `"noul":NaN`)},

	// Probabilities that do not sum to 1.
	{"team probabilities summing to 0.4", bodyWith(teamProbabilities(0.2, 0.2, 0))},
	{"team probabilities summing to 0.9799", bodyWith(teamProbabilities(0.49, 0.4899, 0))},
	{"team probabilities summing to 1.0201", bodyWith(teamProbabilities(0.51, 0.5101, 0))},
	{"urgency probabilities summing to 0.4", bodyWith(setField("urgency", "probabilities", map[string]any{"0": 0.2, "1": 0.2, "2": 0}))},

	// A score off the scale, which has three levels.
	{"score of 2.01", bodyWith(setField("urgency", "score", 2.01))},
	{"score of -0.01", bodyWith(setField("urgency", "score", -0.01))},

	// The cost.
	{"usage missing", bodyWith(func(body map[string]any) { delete(body, "usage") })},
	{"usage without cost", bodyWith(setUsage(map[string]any{"input_tokens": 476, "output_tokens": 70}))},
	{"cost of -1", bodyWith(setUsage(map[string]any{"cost": -1}))},
	{"cost of the string 0.1", bodyWith(setUsage(map[string]any{"cost": "0.1"}))},
	{"cost of null", bodyWith(setUsage(map[string]any{"cost": nil}))},
}

// decideTutorial asks tutorialRequest of a fake that answers 200 with body.
func decideTutorial(t *testing.T, body string) (*fake, *recorder, Result, error) {
	t.Helper()

	api := newFake(t, func(int, []byte) reply {
		return reply{status: http.StatusOK, body: body}
	})
	svc, rec := newTestService(t, api.url, nil)
	got, err := svc.Decide(context.Background(), tutorialRequest())

	return api, rec, got, err
}

// assertBadResponse checks a refused 200: ErrBadResponse itself, no answers,
// one request, and one failure line that holds the status and no marker.
func assertBadResponse(t *testing.T, api *fake, rec *recorder, got Result, err error) {
	t.Helper()

	if err != ErrBadResponse {
		t.Errorf("err = %v, want ErrBadResponse itself", err)
	}
	if !reflect.DeepEqual(got, Result{}) {
		t.Errorf("Result = %+v, want zero", got)
	}
	if n := api.count(); n != 1 {
		t.Errorf("the fake got %d requests, want 1", n)
	}
	lines := rec.lines()
	if len(lines) != 1 {
		t.Fatalf("log lines = %q, want exactly one", lines)
	}
	if !strings.HasPrefix(lines[0], "error decide failed ") {
		t.Errorf("line = %q, want it to start with \"error decide failed \"", lines[0])
	}
	if !strings.Contains(lines[0], " status=200") {
		t.Errorf("line = %q, want it to hold status=200", lines[0])
	}
	assertClean(t, rec, err)
}

func TestJ7BadResponses(t *testing.T) {
	for _, c := range badResponses {
		t.Run(c.name, func(t *testing.T) {
			api, rec, got, err := decideTutorial(t, c.body(t))

			assertBadResponse(t, api, rec, got, err)
		})
	}
}

func TestJ7AcceptedResponses(t *testing.T) {
	tutorialUrgency := Answer{Score: 1.99, Confidence: 0.99, Probabilities: map[string]float64{"0": 0, "1": 0, "2": 1}}
	teamIs := func(want map[string]float64) func(t *testing.T, got Result) {
		return func(t *testing.T, got Result) {
			t.Helper()
			if !reflect.DeepEqual(got.Answers["team"].Probabilities, want) {
				t.Errorf("team probabilities = %v, want %v", got.Answers["team"].Probabilities, want)
			}
		}
	}
	confidenceIs := func(question string, want float64) func(t *testing.T, got Result) {
		return func(t *testing.T, got Result) {
			t.Helper()
			if confidence := got.Answers[question].Confidence; confidence != want {
				t.Errorf("%s confidence = %v, want %v", question, confidence, want)
			}
		}
	}
	yesIs := func(want float64) func(t *testing.T, got Result) {
		return func(t *testing.T, got Result) {
			t.Helper()
			if yes := got.Answers["is_bug"].Yes; yes != want {
				t.Errorf("Yes = %v, want %v", yes, want)
			}
		}
	}
	scoreIs := func(want float64) func(t *testing.T, got Result) {
		return func(t *testing.T, got Result) {
			t.Helper()
			if score := got.Answers["urgency"].Score; score != want {
				t.Errorf("Score = %v, want %v", score, want)
			}
		}
	}
	urgencyIsTheTutorials := func(t *testing.T, got Result) {
		t.Helper()
		if !reflect.DeepEqual(got.Answers["urgency"], tutorialUrgency) {
			t.Errorf("urgency = %+v, want %+v", got.Answers["urgency"], tutorialUrgency)
		}
	}
	// Every case is checked for exactly the three asked names.
	nothingMore := func(*testing.T, Result) {}

	cases := []struct {
		name   string
		change func(body map[string]any)
		check  func(t *testing.T, got Result)
	}{
		{"team probabilities summing to 0.98", teamProbabilities(0.49, 0.49, 0), teamIs(map[string]float64{"payments": 0.49, "frontend": 0.49, "account": 0})},
		{"team probabilities summing to 1.02", teamProbabilities(0.51, 0.51, 0), teamIs(map[string]float64{"payments": 0.51, "frontend": 0.51, "account": 0})},
		{"team probabilities of exactly 1 and 0", teamProbabilities(1, 0, 0), teamIs(map[string]float64{"payments": 1, "frontend": 0, "account": 0})},
		{"team confidence of 0", setField("team", "confidence", 0), confidenceIs("team", 0)},
		{"team confidence of 1", setField("team", "confidence", 1), confidenceIs("team", 1)},
		{"urgency confidence of 0", setField("urgency", "confidence", 0), confidenceIs("urgency", 0)},
		{"urgency confidence of 1", setField("urgency", "confidence", 1), confidenceIs("urgency", 1)},
		{"noul of 0", setField("is_bug", "noul", 0), yesIs(0)},
		{"noul of 1", setField("is_bug", "noul", 1), yesIs(1)},
		{"score of 0", setField("urgency", "score", 0), scoreIs(0)},
		{"score of 2, the last level", setField("urgency", "score", 2), scoreIs(2)},
		{"cost of 0", setUsage(map[string]any{"cost": 0}), func(t *testing.T, got Result) {
			t.Helper()
			if got.CostUSD != 0 {
				t.Errorf("CostUSD = %v, want 0", got.CostUSD)
			}
		}},
		{"urgency without legend", dropField("urgency", "legend"), urgencyIsTheTutorials},
		{"urgency with a legend of 7", setField("urgency", "legend", 7), urgencyIsTheTutorials},
		{"an unasked noul answer", setAnswer("extra", map[string]any{"type": "noul", "noul": 0.5}), nothingMore},
		{"an unasked answer whose type is 7", setAnswer("extra", map[string]any{"type": 7}), nothingMore},
		{"an unasked refusal", setAnswer("extra", map[string]any{"type": "refusal"}), nothingMore},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, got, err := decideTutorial(t, tutorialBody(t, c.change))
			if err != nil {
				t.Fatalf("Decide: %v", err)
			}

			names := slices.Sorted(maps.Keys(got.Answers))
			if want := []string{"is_bug", "team", "urgency"}; !slices.Equal(names, want) {
				t.Errorf("answers = %v, want exactly %v", names, want)
			}
			c.check(t, got)
		})
	}
}

func TestJ7BodySize(t *testing.T) {
	valid := tutorialBody(t, nil)
	atLimit := valid + strings.Repeat(" ", mebibyte-len(valid))

	t.Run("exactly 1 MiB is parsed", func(t *testing.T) {
		if len(atLimit) != mebibyte {
			t.Fatalf("the body is %d bytes, want %d", len(atLimit), mebibyte)
		}

		api, _, got, err := decideTutorial(t, atLimit)

		if err != nil {
			t.Fatalf("Decide: %v", err)
		}
		if len(got.Answers) != 3 {
			t.Errorf("Result has %d answers, want 3", len(got.Answers))
		}
		if n := api.count(); n != 1 {
			t.Errorf("the fake got %d requests, want 1", n)
		}
	})

	t.Run("one byte more is a bad response", func(t *testing.T) {
		api, rec, got, err := decideTutorial(t, atLimit+" ")

		assertBadResponse(t, api, rec, got, err)
		if errors.Is(err, ErrTooLarge) {
			t.Error("err matches ErrTooLarge, which is for a state over 32,000 bytes")
		}
	})
}
