package decide

import (
	"encoding/json"
	"math"
	"strconv"
)

// The Decisions API's own names stay in this file: a yes/no question is a
// "noul", a scale is a "score", and a question's options, statements or
// levels are its "criteria".
const (
	wireChoice = "choice"
	wireYesNo  = "noul"
	wireScale  = "score"
)

type wireRequest struct {
	Model     string                  `json:"model"`
	State     json.RawMessage         `json:"state"`
	Questions map[string]wireQuestion `json:"questions"`
	Provider  wireProvider            `json:"provider"`
}

type wireQuestion struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
	Criteria     any    `json:"criteria"`
}

type wireYesNoCriteria struct {
	True  string `json:"true"`
	False string `json:"false"`
}

type wireProvider struct {
	DataCollection string `json:"data_collection"`
	ZDR            bool   `json:"zdr"`
}

// sumTolerance is how far a set of probabilities may sum from 1. 0.98 and
// 1.02 pass, and the 1e-9 keeps float addition from refusing them.
const sumTolerance = 0.02 + 1e-9

// Every required field of a response is a pointer or a map, which a missing
// field or a null leaves nil. A zero value never stands for a missing one.
type wireResponse struct {
	Answers map[string]json.RawMessage `json:"answers"`
	Usage   *wireUsage                 `json:"usage"`
}

type wireUsage struct {
	Cost *float64 `json:"cost"`
}

type wireChoiceAnswer struct {
	Type          string             `json:"type"`
	Choice        *string            `json:"choice"`
	Confidence    *float64           `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
}

type wireYesNoAnswer struct {
	Type string   `json:"type"`
	Noul *float64 `json:"noul"`
}

type wireScaleAnswer struct {
	Type          string             `json:"type"`
	Score         *float64           `json:"score"`
	Confidence    *float64           `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
}

// encodeRequest builds the request body. state is sent as given, so the bytes
// that were measured are the bytes that leave. Every request asks for no data
// collection and zero data retention; there is no setting. It fails only on
// an unknown Kind.
func encodeRequest(model string, state []byte, questions map[string]Question) ([]byte, error) {
	request := wireRequest{
		Model:     model,
		State:     state,
		Questions: make(map[string]wireQuestion, len(questions)),
		Provider:  wireProvider{DataCollection: "deny", ZDR: true},
	}
	for name, question := range questions {
		wire := wireQuestion{Instructions: question.Instructions}
		switch question.Kind {
		case KindChoice:
			wire.Type = wireChoice
			wire.Criteria = question.Options
		case KindYesNo:
			wire.Type = wireYesNo
			wire.Criteria = wireYesNoCriteria{True: question.True, False: question.False}
		case KindScale:
			wire.Type = wireScale
			wire.Criteria = question.Levels
		default:
			return nil, ErrInvalid
		}
		request.Questions[name] = wire
	}

	return json.Marshal(request)
}

// decodeResponse reads a 200 body into the answers to the questions asked,
// checking every rule of the design's "Response". An answer to a question
// that was not asked is never decoded. Its only error is ErrBadResponse.
//
// encoding/json refuses NaN and a number past a float64, so every number that
// is read is finite.
func decodeResponse(body []byte, questions map[string]Question) (Result, error) {
	var response wireResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return Result{}, ErrBadResponse
	}

	answers := make(map[string]Answer, len(questions))
	for name, question := range questions {
		raw, present := response.Answers[name]
		if !present {
			return Result{}, ErrBadResponse
		}
		answer, ok := decodeAnswer(raw, question)
		if !ok {
			return Result{}, ErrBadResponse
		}
		answers[name] = answer
	}

	if response.Usage == nil || response.Usage.Cost == nil || *response.Usage.Cost < 0 {
		return Result{}, ErrBadResponse
	}

	return Result{Answers: answers, CostUSD: *response.Usage.Cost}, nil
}

// decodeAnswer reads one answer as its question's kind and reports whether it
// passes every rule. Only the type and the fields the kind lists are read, so
// a legend is never decoded. The answer is decoded through a pointer, which a
// null leaves nil.
func decodeAnswer(raw json.RawMessage, question Question) (Answer, bool) {
	switch question.Kind {
	case KindChoice:
		var wire *wireChoiceAnswer
		if json.Unmarshal(raw, &wire) != nil || wire == nil || wire.Type != wireChoice {
			return Answer{}, false
		}
		if wire.Choice == nil || wire.Confidence == nil || wire.Probabilities == nil {
			return Answer{}, false
		}
		if _, isOption := question.Options[*wire.Choice]; !isOption {
			return Answer{}, false
		}
		if len(wire.Probabilities) != len(question.Options) {
			return Answer{}, false
		}
		for option := range question.Options {
			if _, has := wire.Probabilities[option]; !has {
				return Answer{}, false
			}
		}
		if !inUnit(*wire.Confidence) || !sumsToOne(wire.Probabilities) {
			return Answer{}, false
		}

		return Answer{Choice: *wire.Choice, Confidence: *wire.Confidence, Probabilities: wire.Probabilities}, true
	case KindYesNo:
		var wire *wireYesNoAnswer
		if json.Unmarshal(raw, &wire) != nil || wire == nil || wire.Type != wireYesNo {
			return Answer{}, false
		}
		if wire.Noul == nil || !inUnit(*wire.Noul) {
			return Answer{}, false
		}

		return Answer{Yes: *wire.Noul}, true
	case KindScale:
		var wire *wireScaleAnswer
		if json.Unmarshal(raw, &wire) != nil || wire == nil || wire.Type != wireScale {
			return Answer{}, false
		}
		if wire.Score == nil || wire.Confidence == nil || wire.Probabilities == nil {
			return Answer{}, false
		}
		if len(wire.Probabilities) != len(question.Levels) {
			return Answer{}, false
		}
		for i := range question.Levels {
			if _, has := wire.Probabilities[strconv.Itoa(i)]; !has {
				return Answer{}, false
			}
		}
		if !inUnit(*wire.Confidence) || !sumsToOne(wire.Probabilities) {
			return Answer{}, false
		}
		if *wire.Score < 0 || *wire.Score > float64(len(question.Levels)-1) {
			return Answer{}, false
		}

		return Answer{Score: *wire.Score, Confidence: *wire.Confidence, Probabilities: wire.Probabilities}, true
	}

	return Answer{}, false
}

func inUnit(value float64) bool {
	return value >= 0 && value <= 1
}

// sumsToOne reports whether every probability lies in 0 to 1 and the set
// sums to within sumTolerance of 1.
func sumsToOne(probabilities map[string]float64) bool {
	sum := 0.0
	for _, probability := range probabilities {
		if !inUnit(probability) {
			return false
		}
		sum += probability
	}

	return math.Abs(sum-1) <= sumTolerance
}
