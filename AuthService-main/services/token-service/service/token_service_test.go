package service

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/golang-jwt/jwt/v5"
)

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestParseRSAPrivateKeyFormats(t *testing.T) {
	k := newKey(t)
	pkcs1 := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	pkcs8 := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	for name, in := range map[string]string{"pkcs1": pkcs1, "pkcs8": pkcs8} {
		got, err := parseRSAPrivateKey(in)
		if err != nil || got.N.Cmp(k.N) != 0 {
			t.Fatalf("%s: parse failed: %v", name, err)
		}
	}
	if _, err := parseRSAPrivateKey("not a pem"); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestRS256SignVerifyAndAlgConfusion(t *testing.T) {
	k := newKey(t)
	claims := jwt.MapClaims{"iss": "https://issuer.test", "aud": "app_x", "sub": "u1"}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = "key-1"
	signed, err := tok.SignedString(k)
	if err != nil {
		t.Fatal(err)
	}
	keyFunc := func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return &k.PublicKey, nil
	}
	if _, err := jwt.Parse(signed, keyFunc, jwt.WithIssuer("https://issuer.test"), jwt.WithAudience("app_x")); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if _, err := jwt.Parse(signed, keyFunc, jwt.WithAudience("app_other")); err == nil {
		t.Fatal("token accepted for a different audience")
	}

	// Algorithm confusion: HS256 token "signed" with the public key bytes.
	pubDER, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
	forged, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(pubDER)
	if _, err := jwt.Parse(forged, keyFunc); err == nil {
		t.Fatal("HS256 token forged with the public key was accepted")
	}
}
