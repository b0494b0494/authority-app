// Package apperr holds errors whose message is safe to show to a client.
package apperr

import "errors"

type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

func New(status int, msg string) error { return &Error{Status: status, Msg: msg} }

// Public returns the status and message to send to a client.
func Public(err error) (int, string) {
	var e *Error
	if errors.As(err, &e) {
		return e.Status, e.Msg
	}
	return 500, "internal error"
}
