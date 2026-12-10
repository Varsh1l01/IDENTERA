package service

import (
	"errors"
	"strings"
	"testing"
)

func TestValidatePasswordLength(t *testing.T) {
	tests := []struct {
		name     string
		password string
		want     error
	}{
		{"too short ascii", "1234567", ErrPasswordTooShort},
		{"min ascii", "12345678", nil},
		{"max 72 bytes ascii", strings.Repeat("a", 72), nil},
		{"73 bytes ascii", strings.Repeat("a", 73), ErrPasswordTooLong},
		{"8 multibyte chars is long enough", strings.Repeat("é", 8), nil},
		{"7 multibyte chars too short", strings.Repeat("é", 7), ErrPasswordTooShort},
		{"36 x 2-byte chars = 72 bytes ok", strings.Repeat("é", 36), nil},
		{"37 x 2-byte chars = 74 bytes too long", strings.Repeat("é", 37), ErrPasswordTooLong},
		{"emoji 4 bytes each, 19 = 76 bytes", strings.Repeat("😀", 19), ErrPasswordTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidatePasswordLength(tt.password); !errors.Is(got, tt.want) {
				t.Fatalf("ValidatePasswordLength(%q) = %v, want %v", tt.password, got, tt.want)
			}
		})
	}
}

func TestNormalizePassword(t *testing.T) {
	if got := NormalizePassword("  secret pass \t"); got != "secret pass" {
		t.Fatalf("NormalizePassword = %q", got)
	}
}

func TestHashPasswordAcceptsMaxLength(t *testing.T) {
	// Every password that passes the policy must be hashable by bcrypt.
	pw := strings.Repeat("é", 36) // 72 bytes
	if err := ValidatePasswordLength(pw); err != nil {
		t.Fatalf("policy rejected: %v", err)
	}
	if _, err := hashPassword(pw); err != nil {
		t.Fatalf("hashPassword failed for a policy-valid password: %v", err)
	}
}
