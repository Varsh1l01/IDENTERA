package service

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrPasswordTooShort = errors.New("password_too_short")
	ErrPasswordTooLong  = errors.New("password_too_long")
)

const (
	minPasswordLength = 8  // characters
	maxPasswordBytes  = 72 // bcrypt only accepts up to 72 bytes of input
)

// NormalizePassword trims leading/trailing whitespace before policy checks and hashing.
func NormalizePassword(password string) string {
	return strings.TrimSpace(password)
}

// ValidatePasswordLength enforces the end-user password policy: at least 8
// characters and at most 72 bytes in UTF-8. The upper bound is in bytes because
// that is bcrypt's limit; non-ASCII characters take 2-4 bytes each.
func ValidatePasswordLength(password string) error {
	if utf8.RuneCountInString(password) < minPasswordLength {
		return ErrPasswordTooShort
	}
	if len(password) > maxPasswordBytes {
		return ErrPasswordTooLong
	}
	return nil
}
