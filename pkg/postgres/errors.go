package postgres

import "errors"

// callError is what a Service method returns for a driver or gorm failure. Its
// text is the error's kind alone: a driver's message quotes the caller's
// values, and whoever logs the error must not log those. The cause stays
// behind Unwrap, for errors.As and errors.Is.
type callError struct {
	kind string
	err  error
}

func (this *callError) Error() string {
	return "postgres: " + this.kind
}

func (this *callError) Unwrap() error {
	return this.err
}

// wrap tests err itself and never its chain: gorm can join other text in front
// of a wrapped ErrNotFound, and that text must not leave unwrapped.
func wrap(err error) error {
	if err == nil || err == ErrNotFound {
		return err
	}
	if _, ok := err.(*callError); ok {
		return err
	}

	return &callError{kind: errorKind(err), err: err}
}

// Code returns the five-character SQLSTATE of the driver's error behind err,
// or "" when none is known.
func Code(err error) string {
	// Found by type only, never read from the text: a caller branches on the
	// code, and an error's text can be shaped by a caller's value.
	var state interface{ SQLState() string }
	if errors.As(err, &state) {
		return state.SQLState()
	}

	return ""
}
