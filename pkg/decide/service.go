// Package decide asks a decision model on OpenRouter typed questions: pick one
// option, how likely a statement is, or where something falls on a scale. The
// answers come back typed, with probabilities and the call's cost.
//
// Vendor types never leak: callers see Request, Question, Answer and Result,
// and the Decisions API's own field names stay in wire.go.
package decide

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"time"

	pkghttp "github.com/aghchan/simplegoapp/pkg/http"
	"github.com/aghchan/simplegoapp/pkg/logger"
	"github.com/aghchan/simplegoapp/pkg/pagectx"
)

type Kind string

const (
	KindChoice Kind = "choice"
	KindYesNo  Kind = "yes_no"
	KindScale  Kind = "scale"
)

type Question struct {
	Kind         Kind
	Instructions string            // 1-1,000 bytes
	Options      map[string]string // choice only: 2-20; name 1-64 bytes, description 1-1,000 bytes
	True, False  string            // yes_no only: 1-1,000 bytes each
	Levels       []string          // scale only: 2-10, lowest first, 1-1,000 bytes each, no duplicates
}

type Request struct {
	State     any                 // required; JSON-encoded; at most 32,000 bytes
	Questions map[string]Question // 1-20; names ^[a-z][a-z0-9_]{0,63}$
}

type Answer struct {
	Choice        string             // choice
	Probabilities map[string]float64 // choice: per option name; scale: per level index "0", "1", ...
	Confidence    float64            // choice and scale
	Yes           float64            // yes_no: probability of yes
	Score         float64            // scale: as returned, 0 to len(Levels)-1
}

type Result struct {
	Answers map[string]Answer
	CostUSD float64
}

type Service interface {
	Decide(ctx context.Context, req Request) (Result, error)
}

// Each error is a fixed sentinel, told apart with errors.Is. None ever holds
// a part of the state, of a provider's body, of the URL or of the key.
var (
	ErrInvalid     = errors.New("decide: invalid request")
	ErrTooLarge    = errors.New("decide: state too large")
	ErrNoCredit    = errors.New("decide: no credit")
	ErrBadResponse = errors.New("decide: bad response")
	ErrUnavailable = errors.New("decide: unavailable")
)

// ErrFromPage is returned by Decide for a context a web page marked. A page
// must not spend the provider's money; the caller reports the refusal.
var ErrFromPage = pagectx.ErrFromPage

// maxResponse is the most bytes of a response body that are read.
const maxResponse = 1 << 20

func NewService(config map[string]interface{}, logger logger.Logger) Service {
	return &service{settings: readConfig(config), logger: logger}
}

type service struct {
	settings
	logger logger.Logger
}

func (this *service) Decide(ctx context.Context, req Request) (Result, error) {
	// The page guard comes before anything else, and a refusal logs nothing.
	if pagectx.Guard(ctx) != nil {
		return Result{}, ErrFromPage
	}
	start := time.Now()

	// Validation comes next, before anything is sent, and a refusal logs
	// nothing either: an unvalidated question name may hold anything.
	state, err := validate(req)
	if err != nil {
		return Result{}, err
	}

	// encodeRequest fails only on an unknown Kind, which validate refused.
	body, err := encodeRequest(this.model, state, req.Questions)
	if err != nil {
		return Result{}, ErrInvalid
	}

	result, status, err := this.attempt(ctx, body, req.Questions)

	// From the request onward every outcome logs one line. It holds the
	// status alone of what the provider sent, and the error's fixed text.
	questions := slices.Sorted(maps.Keys(req.Questions))
	if err != nil {
		this.logger.Error(
			"decide failed",
			"model", this.model,
			"questions", questions,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"error", err.Error(),
		)

		return Result{}, err
	}

	this.logger.Info(
		"decide",
		"model", this.model,
		"questions", questions,
		"cost_usd", result.CostUSD,
		"duration_ms", time.Since(start).Milliseconds(),
	)

	return result, nil
}

// attempt sends the request once. status is the status that came back, 0
// when none did. Its error is one of this package's sentinels.
func (this *service) attempt(ctx context.Context, body []byte, questions map[string]Question) (result Result, status int, err error) {
	// PostBytes adds no Content-Type of its own.
	header := pkghttp.Header{}
	header.Set("Authorization", "Bearer "+this.apiKey)
	header.Set("Content-Type", "application/json")

	// A PostBytes error holds the URL, so it is never returned or logged.
	status, _, respBody, err := pkghttp.PostBytes(ctx, this.baseURL, header, body, maxResponse)
	if err != nil {
		// A response past maxResponse is a bad response. ErrTooLarge is for
		// the caller's state, and pkghttp's error of that name is another.
		if errors.Is(err, pkghttp.ErrTooLarge) {
			return Result{}, status, ErrBadResponse
		}

		return Result{}, status, ErrUnavailable
	}
	if status != http.StatusOK {
		return Result{}, status, ErrBadResponse
	}

	result, err = decodeResponse(respBody, questions)

	return result, status, err
}
