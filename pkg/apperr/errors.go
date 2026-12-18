// Package apperr provides the error vocabulary shared by every consumer of the
// storage engine (CLI, HTTP handlers, tests and external programs).
//
// Engine methods wrap failures with an *Error, so callers can use errors.Is and
// CodeOf to make decisions instead of parsing error strings:
//
//	val, found, err := engine.Get(key)
//	switch apperr.CodeOf(err) {
//	case apperr.CodeNotFound:
//		// normal "missing key" path
//	case apperr.CodeInvalidArgument:
//		// respond with HTTP 400
//	default:
//		// respond with HTTP 500
//	}
package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Code is a stable, machine-readable classification of an error.
type Code string

const (
	CodeInvalidArgument Code = "invalid_argument"
	CodeNotFound        Code = "not_found"
	CodeAlreadyExists   Code = "already_exists"
	CodeConflict        Code = "conflict"
	CodeRateLimited     Code = "rate_limited"
	CodeUnimplemented   Code = "unimplemented"
	CodeUnavailable     Code = "unavailable"
	CodeCorruption      Code = "corruption"
	CodeInternal        Code = "internal"
)

// Error is the structured error returned by the engine and its components.
// Op identifies the failed operation, Msg describes it, and Err is the
// underlying cause (if any).
type Error struct {
	Code Code
	Op   string
	Msg  string
	Err  error
}

// Sentinel values for the most common classifications. errors.Is works with
// them because Error implements Is by comparing codes.
var (
	ErrNotFound        = &Error{Code: CodeNotFound, Msg: "not found"}
	ErrAlreadyExists   = &Error{Code: CodeAlreadyExists, Msg: "already exists"}
	ErrInvalidArgument = &Error{Code: CodeInvalidArgument, Msg: "invalid argument"}
	ErrConflict        = &Error{Code: CodeConflict, Msg: "conflict"}
	ErrRateLimited     = &Error{Code: CodeRateLimited, Msg: "rate limited"}
	ErrUnimplemented   = &Error{Code: CodeUnimplemented, Msg: "not implemented"}
	ErrInternal        = &Error{Code: CodeInternal, Msg: "internal error"}
)

func (e *Error) Error() string {
	s := e.Op
	if e.Msg != "" {
		if s != "" {
			s += ": "
		}
		s += e.Msg
	}
	if e.Err != nil {
		if s != "" {
			s += ": "
		}
		s += e.Err.Error()
	}
	if s == "" {
		return string(e.Code)
	}
	return s
}

func (e *Error) Unwrap() error { return e.Err }

// Is allows errors.Is(err, apperr.ErrNotFound) and friends for any error with
// the same code, including freshly constructed ones.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok {
		return false
	}
	return t.Code == e.Code
}

// New creates an error with code and a formatted message.
func New(code Code, op, format string, args ...any) error {
	return &Error{Code: code, Op: op, Msg: fmt.Sprintf(format, args...)}
}

// Wrap creates an error with code that preserves err in the error chain.
// Passing a nil err returns nil.
func Wrap(code Code, op string, err error) error {
	if err == nil {
		return nil
	}
	return &Error{Code: code, Op: op, Err: err}
}

// Wrapf is Wrap with an additional context message.
func Wrapf(code Code, op string, err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	return &Error{Code: code, Op: op, Msg: fmt.Sprintf(format, args...), Err: err}
}

// CodeOf returns the classification of err, or CodeInternal if err is nil or
// is not an *Error. Wrapped errors are inspected recursively.
func CodeOf(err error) Code {
	var target *Error
	if errors.As(err, &target) {
		return target.Code
	}
	if err == nil {
		return ""
	}
	return CodeInternal
}

// HTTPStatus maps an error code to a suitable HTTP status. It is intended for
// transports such as a web frontend; CLI output does not need it.
func HTTPStatus(err error) int {
	switch CodeOf(err) {
	case CodeInvalidArgument:
		return http.StatusBadRequest
	case CodeNotFound:
		return http.StatusNotFound
	case CodeAlreadyExists, CodeConflict:
		return http.StatusConflict
	case CodeRateLimited:
		return http.StatusTooManyRequests
	case CodeUnimplemented:
		return http.StatusNotImplemented
	case CodeUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
