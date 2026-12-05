package auth

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func FuzzAuthTokenVerification(f *testing.F) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 11)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	makeSigned := func(claims map[string]any) string {
		hdr, _ := json.Marshal(map[string]string{"alg": "EdDSA", "typ": "JWT", "kid": "k1"})
		body, _ := json.Marshal(claims)
		input := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(body)
		sig := ed25519.Sign(priv, []byte(input))
		return input + "." + base64.RawURLEncoding.EncodeToString(sig)
	}

	validJWT := makeSigned(map[string]any{
		"iss":         VProAuthIssuer,
		"sub":         "11111111-1111-1111-1111-111111111111",
		"email":       "ecologist@gov.bc.ca",
		"name":        "Ecologist",
		"role":        RoleRegionalEcologist,
		"mid":         "machine-abc",
		"iat":         now.Unix(),
		"exp":         now.Add(24 * time.Hour).Unix(),
		"offline_exp": now.Add(365 * 24 * time.Hour).Unix(),
	})
	expiredOnlineJWT := makeSigned(map[string]any{
		"iss":         VProAuthIssuer,
		"sub":         "11111111-1111-1111-1111-111111111111",
		"email":       "offline@gov.bc.ca",
		"role":        RoleViewer,
		"mid":         "machine-abc",
		"iat":         now.Add(-48 * time.Hour).Unix(),
		"exp":         now.Add(-24 * time.Hour).Unix(),
		"offline_exp": now.Add(30 * 24 * time.Hour).Unix(),
	})

	f.Add(validJWT, pubB64, "machine-abc", false)
	f.Add(expiredOnlineJWT, pubB64, "machine-abc", true)
	f.Add(validJWT, "not-a-key", "other-machine", false)
	f.Add("", pubB64, "", false)
	f.Add("eyJhbGciOiJub25lIn0.eyJpc3MiOiJ2cHJvLWF1dGgifQ.", pubB64, "", true)
	f.Add("a.b.c", "deadbeef", "mid", false)

	f.Fuzz(func(t *testing.T, rawJWT, rawPub, expectedMid string, allowExpired bool) {
		claims, err := VerifyVProEd25519JWT(rawJWT, pubB64, expectedMid, now, allowExpired)
		if err == nil {
			if claims.Issuer != VProAuthIssuer {
				t.Fatalf("accepted VPro JWT with issuer %q", claims.Issuer)
			}
			if claims.Subject == "" {
				t.Fatal("accepted VPro JWT with empty subject")
			}
			if !IsValidRole(claims.Role) {
				t.Fatalf("accepted VPro JWT with invalid role %q", claims.Role)
			}
			if strings.TrimSpace(expectedMid) != "" && claims.MachineID != expectedMid {
				t.Fatalf("accepted VPro JWT with mismatched machine ID: got %q want %q", claims.MachineID, expectedMid)
			}
		}

		// Fuzz arbitrary public-key encodings and role/redaction helpers for panic freedom.
		_, _ = VerifyVProEd25519JWT(rawJWT, rawPub, expectedMid, now, allowExpired)
		_, _ = DecodeEd25519PublicKey(rawPub)
		_ = NormalizeRole(rawPub)
		_ = RedactAuthSecrets(rawJWT, expectedMid)
	})
}
