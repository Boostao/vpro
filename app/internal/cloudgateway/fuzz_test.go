package cloudgateway

import (
	"context"
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/authserver"
	"github.com/boostao/vpro/app/internal/cloudsync"
)

func FuzzAuthTokenVerification(f *testing.F) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 23)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	signer, err := authserver.NewTokenSigner(priv, false)
	if err != nil {
		f.Fatalf("NewTokenSigner: %v", err)
	}
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	validTok, _, _, err := signer.SignAccessToken(authserver.User{
		ID:          "22222222-2222-2222-2222-222222222222",
		Email:       "contrib@gov.bc.ca",
		DisplayName: "Contrib",
		Role:        "regional_ecologist",
	}, "machine-1", now)
	if err != nil {
		f.Fatalf("SignAccessToken: %v", err)
	}

	pubSrc, err := NewPublicKeySource(PublicKeySourceConfig{
		StaticPublicKey: signer.PublicKey(),
		Now:             func() time.Time { return now },
	})
	if err != nil {
		f.Fatalf("NewPublicKeySource: %v", err)
	}

	f.Add(validTok, signer.PublicKeyBase64(), "Bearer "+validTok, "regional_ecologist")
	f.Add("", "", "", "viewer")
	f.Add("eyJraWQiOiJib2d1cyJ9.eyJzdWIiOiJ1MSJ9.AAAA", "invalid-key", "Basic abc", "custodian")
	f.Add("not-a-jwt", "deadbeef", "Bearer   ", "UNKNOWN_ROLE")
	f.Add("a.b.c.d", "", "Bearer tok1 tok2", "contributor")

	ctx := context.Background()
	f.Fuzz(func(t *testing.T, rawToken, rawPub, authHeader, rawRole string) {
		claims, vErr := pubSrc.VerifyAccessToken(ctx, rawToken, now)
		if vErr == nil {
			if claims.Iss != authserver.JWTIssuer {
				t.Fatalf("VerifyAccessToken accepted unexpected issuer %q", claims.Iss)
			}
			if strings.TrimSpace(claims.Sub) == "" {
				t.Fatal("VerifyAccessToken accepted empty subject")
			}
		}

		_, _ = peekJWTKid(rawToken)
		_, _ = ParseEd25519PublicKey(rawPub)
		_ = extractBearerToken(authHeader)

		norm := normalizeLiveRole(rawRole)
		switch norm {
		case cloudsync.RoleModeViewer, cloudsync.RoleModeContributor, cloudsync.RoleModeCustodian:
		default:
			t.Fatalf("normalizeLiveRole(%q) returned invalid role %q", rawRole, norm)
		}
	})
}
