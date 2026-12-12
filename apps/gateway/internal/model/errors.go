package model

import "errors"

var (
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrInvalid           = errors.New("invalid input")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")
	ErrPasswordMismatch  = errors.New("current password is incorrect")
	ErrInvalidCode       = errors.New("authenticator code is invalid")
	ErrInvalidTransition = errors.New("invalid state transition")
	ErrRateLimited       = errors.New("rate limited")
	ErrLeaseLost         = errors.New("job lease lost")
)
