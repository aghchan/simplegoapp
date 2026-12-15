package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"unicode/utf8"
)

const (
	maxCallerErrorBytes = 1024
	maxErrorTypes       = 8
	maxErrorTypesBytes  = 512
	maxStackFrames      = 32
	maxCallerSearch     = 64
)

// callerError marks an error whose text may reach the model.
type callerError struct{ err error }

func (this *callerError) Error() string { return this.err.Error() }
func (this *callerError) Unwrap() error { return this.err }

// Errorf reports a mistake in the caller's request. Its text reaches the
// model, cut at 1 KiB; any other error reaches it as "internal error". %w
// wraps.
func Errorf(format string, args ...any) error {
	return &callerError{err: fmt.Errorf(format, args...)}
}

// cut is the longest prefix of s of at most max bytes that ends on a rune
// boundary.
func cut(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

// errorTypes names the types of at most the first 8 errors along
// errors.Unwrap, never their text.
func errorTypes(err error) string {
	var names []string
	for i := 0; err != nil; i++ {
		if i == maxErrorTypes {
			names = append(names, "...")
			break
		}
		names = append(names, fmt.Sprintf("%T", err))
		err = errors.Unwrap(err)
	}
	s := strings.Join(names, ", ")
	if len(s) > maxErrorTypesBytes {
		s = cut(s, maxErrorTypesBytes-3) + "..."
	}
	return s
}

// panicStack lists at most 32 frames as "<function> <file>:<line>", one per
// line. It holds no argument values.
func panicStack() string {
	pcs := make([]uintptr, maxStackFrames)
	n := runtime.Callers(2, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	var lines []string
	for {
		frame, more := frames.Next()
		lines = append(lines, fmt.Sprintf("%s %s:%d", frame.Function, frame.File, frame.Line))
		if !more || len(lines) == maxStackFrames {
			break
		}
	}
	return strings.Join(lines, "\n")
}

// findCallerError is the first *callerError along err's Unwrap tree, in the
// order errors.As visits it, or nil. It looks at no more than 64 errors, so a
// self-wrapping error cannot hang a call.
func findCallerError(err error) *callerError {
	budget := maxCallerSearch
	return searchCallerError(err, &budget)
}

func searchCallerError(err error, budget *int) *callerError {
	if err == nil || *budget == 0 {
		return nil
	}
	*budget--
	if ce, ok := err.(*callerError); ok {
		return ce
	}
	switch u := err.(type) {
	case interface{ Unwrap() error }:
		return searchCallerError(u.Unwrap(), budget)
	case interface{ Unwrap() []error }:
		for _, inner := range u.Unwrap() {
			if ce := searchCallerError(inner, budget); ce != nil {
				return ce
			}
		}
	}
	return nil
}

// decodeText is the result text for arguments that fail to decode, into any
// or into In. It never holds the decoder's own text, which quotes the literal
// and names Go types: the first *json.UnmarshalTypeError on the chain gives
// "invalid arguments: <Field> must be <type>", or "invalid arguments" when
// its Field is empty or its type has no JSON type; else an mcp.Errorf on the
// chain is sent cut at 1 KiB; else "invalid arguments".
func decodeText(err error) string {
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		if typ, ok := jsonType(te.Type); ok && te.Field != "" {
			return "invalid arguments: " + te.Field + " must be " + typ
		}
		return "invalid arguments"
	}
	if ce := findCallerError(err); ce != nil {
		return cut(ce.Error(), maxCallerErrorBytes)
	}
	return "invalid arguments"
}

// jsonType is the JSON type, with its article, that a Go type decodes from,
// through pointers.
func jsonType(t reflect.Type) (string, bool) {
	if t == nil {
		return "", false
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return "an integer", true
	case reflect.Float32, reflect.Float64:
		return "a number", true
	case reflect.String:
		return "a string", true
	case reflect.Bool:
		return "a boolean", true
	case reflect.Slice, reflect.Array:
		return "an array", true
	case reflect.Map, reflect.Struct:
		return "an object", true
	}
	return "", false
}
