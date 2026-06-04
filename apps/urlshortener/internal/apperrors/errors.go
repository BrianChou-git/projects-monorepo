package apperrors

import "errors"

var (
	ErrNotFound   = errors.New("short code not found")
	ErrExpired    = errors.New("link has expired")
	ErrMaxRetries = errors.New("failed to generate unique short code")
)
