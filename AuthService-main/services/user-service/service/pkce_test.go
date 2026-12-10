package service

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func TestVerifyPKCE(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	// RFC 7636 Appendix B test vector.
	if challenge != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("unexpected challenge %s", challenge)
	}
	if !verifyPKCE(challenge, "S256", verifier) {
		t.Fatal("valid S256 verifier rejected")
	}
	if verifyPKCE(challenge, "S256", verifier+"x") {
		t.Fatal("tampered verifier accepted")
	}
	if verifyPKCE(verifier, "plain", verifier) {
		t.Fatal("plain method must be rejected")
	}
}
