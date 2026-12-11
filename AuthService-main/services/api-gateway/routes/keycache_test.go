package routes

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"

	pbToken "github.com/Varsh1l01/IDENTERA/proto/token"
	"github.com/Varsh1l01/IDENTERA/services/api-gateway/middleware"
	"google.golang.org/grpc"
)

type fakeTokenClient struct {
	pbToken.TokenServiceClient
	calls int
	keys  []*pbToken.PublicKey
}

func (f *fakeTokenClient) GetPublicKeys(ctx context.Context, in *pbToken.GetPublicKeysRequest, opts ...grpc.CallOption) (*pbToken.GetPublicKeysResponse, error) {
	f.calls++
	return &pbToken.GetPublicKeysResponse{Keys: f.keys}, nil
}

func pemKey(t *testing.T) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func TestPublicKeyForCachesAndThrottlesUnknownKid(t *testing.T) {
	fake := &fakeTokenClient{keys: []*pbToken.PublicKey{{Kid: "k1", PublicKey: pemKey(t)}}}
	ar := &AuthRoutes{tokenClient: fake, hot: middleware.NewHotCache()}
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		if _, err := ar.publicKeyFor(ctx, "app", "k1"); err != nil {
			t.Fatalf("lookup %d: %v", i, err)
		}
	}
	if fake.calls != 1 {
		t.Fatalf("expected 1 token-service call for repeated lookups, got %d", fake.calls)
	}

	// Random kids must not trigger a reload on every request.
	for _, kid := range []string{"x1", "x2", "x3"} {
		if _, err := ar.publicKeyFor(ctx, "app", kid); !errors.Is(err, errPublicKeyNotFound) {
			t.Fatalf("kid %s: expected not found, got %v", kid, err)
		}
	}
	if fake.calls != 1 {
		t.Fatalf("unknown kids caused reloads: %d calls", fake.calls)
	}

	// After rotation is invalidated, the new kid is found immediately.
	fake.keys = append(fake.keys, &pbToken.PublicKey{Kid: "k2", PublicKey: pemKey(t)})
	ar.hot.InvalidateSigningKeys("app")
	if _, err := ar.publicKeyFor(ctx, "app", "k2"); err != nil {
		t.Fatalf("new kid after invalidation: %v", err)
	}
	if fake.calls != 2 {
		t.Fatalf("expected reload after invalidation, got %d calls", fake.calls)
	}
}
