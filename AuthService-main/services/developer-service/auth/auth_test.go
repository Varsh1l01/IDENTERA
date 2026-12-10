package auth

import (
	"strings"
	"testing"
)

const testKey = "0123456789abcdef0123456789abcdef" // 32 bytes

func TestEncryptDecryptRoundTrip(t *testing.T) {
	plain := "-----BEGIN RSA PRIVATE KEY-----\nsecret\n-----END RSA PRIVATE KEY-----"
	ct, err := Encrypt(plain, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ct, "secret") {
		t.Fatal("ciphertext leaks plaintext")
	}
	got, err := Decrypt(ct, testKey)
	if err != nil || got != plain {
		t.Fatalf("round trip failed: %v %q", err, got)
	}
}

func TestEncryptUsesRandomNonce(t *testing.T) {
	a, _ := Encrypt("same", testKey)
	b, _ := Encrypt("same", testKey)
	if a == b {
		t.Fatal("two encryptions produced identical ciphertext (nonce reuse)")
	}
}

func TestDecryptRejectsWrongKeyAndTampering(t *testing.T) {
	ct, _ := Encrypt("secret", testKey)
	if _, err := Decrypt(ct, "fedcba9876543210fedcba9876543210"); err == nil {
		t.Fatal("decryption with wrong key succeeded")
	}
	tampered := []byte(ct)
	tampered[len(tampered)-3] ^= 1
	if _, err := Decrypt(string(tampered), testKey); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
	if _, err := Decrypt("AAAA", testKey); err == nil {
		t.Fatal("short ciphertext was accepted")
	}
}

func TestDeveloperJWT(t *testing.T) {
	tok, err := GenerateToken("dev-1", "dev@test.local", "secret")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := VerifyToken(tok, "secret")
	if err != nil || claims["developer_id"] != "dev-1" {
		t.Fatalf("verify failed: %v %v", err, claims)
	}
	if _, err := VerifyToken(tok, "other-secret"); err == nil {
		t.Fatal("token verified with wrong secret")
	}
}

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("DevPass123!")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("DevPass123!", h) || VerifyPassword("wrong", h) {
		t.Fatal("bcrypt verify behaved incorrectly")
	}
}
