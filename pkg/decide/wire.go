package decide

import "encoding/json"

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

type wireResponse struct {
	Answers map[string]json.RawMessage `json:"answers"`
	Usage   struct {
		Cost float64 `json:"cost"`
	} `json:"usage"`
}

type wireAnswer struct {
	Choice        string             `json:"choice"`
	Confidence    float64            `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
	Noul          float64            `json:"noul"`
	Score         float64            `json:"score"`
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

// decodeResponse reads a 200 body into the answers to the questions asked. An
// answer to a question that was not asked is never decoded. Its only error is
// ErrBadResponse.
func decodeResponse(body []byte, questions map[string]Question) (Result, error) {
	var response wireResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return Result{}, ErrBadResponse
	}

	answers := make(map[string]Answer, len(questions))
	for name, question := range questions {
		var wire wireAnswer
		if err := json.Unmarshal(response.Answers[name], &wire); err != nil {
			return Result{}, ErrBadResponse
		}
		switch question.Kind {
		case KindChoice:
			answers[name] = Answer{Choice: wire.Choice, Confidence: wire.Confidence, Probabilities: wire.Probabilities}
		case KindYesNo:
			answers[name] = Answer{Yes: wire.Noul}
		case KindScale:
			answers[name] = Answer{Score: wire.Score, Confidence: wire.Confidence, Probabilities: wire.Probabilities}
		}
	}

	return Result{Answers: answers, CostUSD: response.Usage.Cost}, nil
}
