package decide

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// The limits of the public surface. Every length is counted in bytes.
const (
	maxState     = 32000 // bytes of encoded state
	maxQuestions = 20
	maxName      = 64
	maxText      = 1000
	minOptions   = 2
	maxOptions   = 20
	minLevels    = 2
	maxLevels    = 10
)

// validate checks every limit of the public surface before a request is sent
// and returns the encoded state, which is the bytes encodeRequest sends: the
// state is measured as json.Marshal writes it, HTML escaping included, and is
// never encoded again.
//
// A refusal is ErrTooLarge or ErrInvalid with a reason from a fixed list. No
// reason holds a caller's value, a question name included, because the name
// is not yet known to be safe to print. Questions and options are read in
// sorted order, so one request always gets one reason.
func validate(req Request) (state []byte, err error) {
	if len(req.Questions) < 1 || len(req.Questions) > maxQuestions {
		return nil, fmt.Errorf("%w: there must be 1 to 20 questions", ErrInvalid)
	}
	for _, name := range slices.Sorted(maps.Keys(req.Questions)) {
		if !validQuestionName(name) {
			return nil, fmt.Errorf("%w: a question name must match ^[a-z][a-z0-9_]{0,63}$", ErrInvalid)
		}
		if err := validateQuestion(req.Questions[name]); err != nil {
			return nil, err
		}
	}

	// A marshal error can name the caller's types and values, and holds the
	// text of a MarshalJSON method's own error, so it is dropped, never
	// wrapped.
	state, err = json.Marshal(req.State)
	if err != nil {
		return nil, fmt.Errorf("%w: state cannot be encoded", ErrInvalid)
	}
	// A typed nil pointer encodes to null as a nil State does, and the model
	// needs a state either way.
	if string(state) == "null" {
		return nil, fmt.Errorf("%w: state is required", ErrInvalid)
	}
	if len(state) > maxState {
		return nil, ErrTooLarge
	}

	return state, nil
}

// validQuestionName reports whether name matches ^[a-z][a-z0-9_]{0,63}$.
func validQuestionName(name string) bool {
	if len(name) < 1 || len(name) > maxName {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z':
		case i > 0 && (c >= '0' && c <= '9' || c == '_'):
		default:
			return false
		}
	}

	return true
}

// validateQuestion checks one question. A field of another kind counts as set
// when it is a non-empty string or a map or slice that holds anything.
func validateQuestion(question Question) error {
	if !validText(question.Instructions) {
		return fmt.Errorf("%w: instructions must be 1 to 1,000 bytes", ErrInvalid)
	}

	switch question.Kind {
	case KindChoice:
		if question.True != "" || question.False != "" || len(question.Levels) > 0 {
			return fmt.Errorf("%w: a choice takes only options", ErrInvalid)
		}
		if len(question.Options) < minOptions || len(question.Options) > maxOptions {
			return fmt.Errorf("%w: a choice must have 2 to 20 options", ErrInvalid)
		}
		for _, name := range slices.Sorted(maps.Keys(question.Options)) {
			if len(name) < 1 || len(name) > maxName {
				return fmt.Errorf("%w: an option name must be 1 to 64 bytes", ErrInvalid)
			}
			if !validText(question.Options[name]) {
				return fmt.Errorf("%w: an option description must be 1 to 1,000 bytes", ErrInvalid)
			}
		}
	case KindYesNo:
		if len(question.Options) > 0 || len(question.Levels) > 0 {
			return fmt.Errorf("%w: a yes/no takes only true and false", ErrInvalid)
		}
		if !validText(question.True) || !validText(question.False) {
			return fmt.Errorf("%w: true and false must be 1 to 1,000 bytes each", ErrInvalid)
		}
	case KindScale:
		if len(question.Options) > 0 || question.True != "" || question.False != "" {
			return fmt.Errorf("%w: a scale takes only levels", ErrInvalid)
		}
		if len(question.Levels) < minLevels || len(question.Levels) > maxLevels {
			return fmt.Errorf("%w: a scale must have 2 to 10 levels", ErrInvalid)
		}
		for i, level := range question.Levels {
			if !validText(level) {
				return fmt.Errorf("%w: a level must be 1 to 1,000 bytes", ErrInvalid)
			}
			if slices.Contains(question.Levels[:i], level) {
				return fmt.Errorf("%w: a scale's levels must differ", ErrInvalid)
			}
		}
	default:
		return fmt.Errorf("%w: unknown kind", ErrInvalid)
	}

	return nil
}

func validText(text string) bool {
	return len(text) >= 1 && len(text) <= maxText
}
