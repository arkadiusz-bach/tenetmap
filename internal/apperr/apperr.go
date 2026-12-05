// Package apperr holds the kinds of errors the server answers with: the Python server's exception classes.
package apperr

import "errors"

// Kind decides the HTTP status of an error.
type Kind int

const (
	Invalid   Kind = iota // ValueError, TypeError, KeyError: 400
	NotFound              // store.NotFound, a ValueError: 400 unless a route answers 404
	Conflict              // store.Conflict: 409
	Forbidden             // PermissionError and Denied: 403
)

// Error is an error with a kind and a message already in the request's language.
type Error struct {
	Kind Kind
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func New(kind Kind, msg string) error { return &Error{kind, msg} }

func Invalidf(msg string) error   { return &Error{Invalid, msg} }
func NotFoundf(msg string) error  { return &Error{NotFound, msg} }
func Conflictf(msg string) error  { return &Error{Conflict, msg} }
func Forbiddenf(msg string) error { return &Error{Forbidden, msg} }

// KindOf is the kind of err; errors that are not an *Error count as Invalid.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return Invalid
}

// Is reports whether err has the kind.
func Is(err error, kind Kind) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == kind
}

// Status is the HTTP status of an error.
func Status(err error) int {
	switch KindOf(err) {
	case Conflict:
		return 409
	case Forbidden:
		return 403
	}
	return 400
}
