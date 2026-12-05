package authserver

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func FuzzAuthTokenVerification(f *testing.F) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	signer, err := NewTokenSigner(priv, false)
	if err != nil {
		f.Fatalf("NewTokenSigner: %v", err)
	}
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	validTok, _, _, err := signer.SignAccessToken(User{
		ID:          "11111111-1111-1111-1111-111111111111",
		Email:       "ecologist@gov.bc.ca",
		DisplayName: "Ecologist",
		Role:        RoleContributor,
	}, "machine-1", now)
	if err != nil {
		f.Fatalf("SignAccessToken: %v", err)
	}
	expiredTok, _, _, _ := signer.SignAccessToken(User{
		ID:    "11111111-1111-1111-1111-111111111111",
		Email: "expired@gov.bc.ca",
		Role:  RoleViewer,
	}, "machine-1", now.Add(-48*time.Hour))

	parts := strings.Split(validTok, ".")
	tamperedTok := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))

	f.Add(validTok, signer.Kid(), "")
	f.Add(expiredTok, signer.Kid(), "ecologist@gov.bc.ca")
	f.Add(tamperedTok, "wrong-kid", "ABCD-2345")
	f.Add("", "", "")
	f.Add("not.a.jwt", "kid", "bad-email")
	f.Add("eyJhbGciOiJub25lIn0.eyJzdWIiOiJ1MSJ9.", "", "")
	f.Add("a.b.c.d", "kid", "0O1I-lL")
	f.Add(base64.RawURLEncoding.EncodeToString([]byte("null"))+"."+base64.RawURLEncoding.EncodeToString([]byte("[]"))+".sig", "", "")

	pub := signer.PublicKey()

	f.Fuzz(func(t *testing.T, rawToken, expectedKid, extra string) {
		claims, vErr := VerifyAccessTokenWithKey(rawToken, pub, expectedKid, now)
		if vErr == nil {
			if claims.Iss != JWTIssuer {
				t.Fatalf("accepted token with unexpected issuer %q", claims.Iss)
			}
			if strings.TrimSpace(claims.Sub) == "" {
				t.Fatal("accepted token with empty subject")
			}
			if claims.Exp <= now.UTC().Unix() {
				t.Fatalf("accepted expired token: exp=%d now=%d", claims.Exp, now.UTC().Unix())
			}
			tokParts := strings.Split(rawToken, ".")
			if len(tokParts) != 3 {
				t.Fatalf("accepted malformed token with %d parts", len(tokParts))
			}
			sigBytes, decErr := base64.RawURLEncoding.DecodeString(tokParts[2])
			if decErr != nil || !ed25519.Verify(pub, []byte(tokParts[0]+"."+tokParts[1]), sigBytes) {
				t.Fatal("accepted token whose Ed25519 signature did not verify")
			}
		}

		_, _ = signer.VerifyAccessToken(rawToken, now)
		_, _ = NormalizeEmail(extra)
		_ = NormalizeResetCode(extra)
		_, _ = parseEd25519PrivateKey(extra)
	})
}
