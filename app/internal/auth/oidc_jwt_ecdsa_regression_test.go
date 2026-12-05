package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseECDSAPublicJWK_RFC7518BoundsAndCurveValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		alg     string
		crv     string
		curve   elliptic.Curve
		keySize int
	}{
		{"ES256", "P-256", elliptic.P256(), 32},
		{"ES384", "P-384", elliptic.P384(), 48},
		{"ES512", "P-521", elliptic.P521(), 66},
	}

	for _, tc := range cases {
		priv, err := ecdsa.GenerateKey(tc.curve, rand.Reader)
		if err != nil {
			t.Fatalf("%s generate key: %v", tc.alg, err)
		}
		raw, err := priv.PublicKey.Bytes()
		if err != nil {
			t.Fatalf("%s PublicKey.Bytes(): %v", tc.alg, err)
		}
		if len(raw) != 1+2*tc.keySize || raw[0] != 0x04 {
			t.Fatalf("%s unexpected uncompressed public key encoding len=%d", tc.alg, len(raw))
		}
		xRaw := raw[1 : 1+tc.keySize]
		yRaw := raw[1+tc.keySize:]

		pub, gotSize, err := parseECDSAPublicJWK(jwkKey{
			Kty: "EC",
			Crv: tc.crv,
			X:   base64.RawURLEncoding.EncodeToString(xRaw),
			Y:   base64.RawURLEncoding.EncodeToString(yRaw),
		}, tc.alg)
		if err != nil {
			t.Fatalf("%s valid JWK failed: %v", tc.alg, err)
		}
		if gotSize != tc.keySize {
			t.Fatalf("%s keySize=%d want %d", tc.alg, gotSize, tc.keySize)
		}
		// Verify round-tripped key validates a real signature.
		digest := sha256.Sum256([]byte("becmaster-ecdsa-check"))
		r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
		if err != nil {
			t.Fatalf("%s sign: %v", tc.alg, err)
		}
		if !ecdsa.Verify(pub, digest[:], r, s) {
			t.Fatalf("%s parsed public key failed to verify signature", tc.alg)
		}

		// Oversized coordinate (> keySize) must be rejected per RFC 7518.
		over := make([]byte, tc.keySize+1)
		over[0] = 0x01
		if _, _, err := parseECDSAPublicJWK(jwkKey{
			Kty: "EC",
			Crv: tc.crv,
			X:   base64.RawURLEncoding.EncodeToString(over),
			Y:   base64.RawURLEncoding.EncodeToString(yRaw),
		}, tc.alg); err == nil {
			t.Fatalf("%s expected oversized X coordinate to be rejected", tc.alg)
		}

		// Off-curve point (flip last bit of Y) must be rejected.
		badY := append([]byte(nil), yRaw...)
		badY[len(badY)-1] ^= 0x01
		if _, _, err := parseECDSAPublicJWK(jwkKey{
			Kty: "EC",
			Crv: tc.crv,
			X:   base64.RawURLEncoding.EncodeToString(xRaw),
			Y:   base64.RawURLEncoding.EncodeToString(badY),
		}, tc.alg); err == nil || !strings.Contains(err.Error(), "not on curve") {
			t.Fatalf("%s expected off-curve rejection, got: %v", tc.alg, err)
		}
	}
}
