package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"html"
	"io"
	"math/big"
	"net/http"
	"net/netip"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type jwkSet struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func (m *Manager) fetchJWKS(ctx context.Context, jwksURI string, forceRefresh bool) (jwkSet, error) {
	if err := requireHTTPSOrLoopback(jwksURI); err != nil {
		return jwkSet{}, err
	}
	if !forceRefresh {
		m.mu.Lock()
		if cached, ok := m.jwksCache[jwksURI]; ok {
			m.mu.Unlock()
			return cached, nil
		}
		m.mu.Unlock()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return jwkSet{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return jwkSet{}, wrapRedactedAuthError("fetch JWKS keys", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return jwkSet{}, fmt.Errorf("JWKS endpoint returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOIDCResponseBytes))
	if err != nil {
		return jwkSet{}, fmt.Errorf("read JWKS response: %w", err)
	}
	var set jwkSet
	if err := json.Unmarshal(body, &set); err != nil {
		return jwkSet{}, fmt.Errorf("parse JWKS response: %w", err)
	}
	m.mu.Lock()
	m.jwksCache[jwksURI] = set
	m.mu.Unlock()
	return set, nil
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ"`
}

func (m *Manager) verifyJWTWithJWKS(ctx context.Context, jwksURI, rawJWT string) (map[string]any, error) {
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		return nil, errors.New("invalid JWT compact serialization")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid JWT header encoding")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return nil, errors.New("invalid JWT header JSON")
	}
	if !isAllowedJWSAlg(hdr.Alg) {
		return nil, fmt.Errorf("unsupported or disallowed JWT signature algorithm %q", hdr.Alg)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid JWT payload encoding")
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid JWT signature encoding")
	}
	signingInput := []byte(parts[0] + "." + parts[1])

	set, err := m.fetchJWKS(ctx, jwksURI, false)
	if err != nil {
		return nil, err
	}
	key, ok := selectJWK(set, hdr.Kid, hdr.Alg)
	if !ok {
		// Retry once forcing JWKS refresh in case the IdP rotated signing keys.
		set, err = m.fetchJWKS(ctx, jwksURI, true)
		if err != nil {
			return nil, err
		}
		key, ok = selectJWK(set, hdr.Kid, hdr.Alg)
		if !ok {
			return nil, fmt.Errorf("no matching JWKS signing key found for kid %q and alg %q", hdr.Kid, hdr.Alg)
		}
	}

	if err := verifyJWSSignature(key, hdr.Alg, signingInput, sigBytes); err != nil {
		return nil, err
	}

	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("invalid JWT claims JSON")
	}
	return claims, nil
}

func isAllowedJWSAlg(alg string) bool {
	switch alg {
	case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512":
		return true
	default:
		return false
	}
}

func expectedKtyForAlg(alg string) string {
	switch alg {
	case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512":
		return "RSA"
	case "ES256", "ES384", "ES512":
		return "EC"
	default:
		return ""
	}
}

func selectJWK(set jwkSet, kid, alg string) (jwkKey, bool) {
	wantKty := expectedKtyForAlg(alg)
	var fallback []jwkKey
	for _, k := range set.Keys {
		if k.Use != "" && !strings.EqualFold(k.Use, "sig") {
			continue
		}
		if k.Kty != wantKty {
			continue
		}
		if k.Alg != "" && k.Alg != alg {
			continue
		}
		if kid != "" {
			if k.Kid == kid {
				return k, true
			}
			continue
		}
		fallback = append(fallback, k)
	}
	if kid == "" && len(fallback) == 1 {
		return fallback[0], true
	}
	return jwkKey{}, false
}

func verifyJWSSignature(key jwkKey, alg string, signingInput, sig []byte) error {
	switch alg {
	case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512":
		pub, err := parseRSAPublicJWK(key)
		if err != nil {
			return err
		}
		hKind, hasher := hashForAlg(alg)
		_, _ = hasher.Write(signingInput)
		digest := hasher.Sum(nil)
		if strings.HasPrefix(alg, "RS") {
			if err := rsa.VerifyPKCS1v15(pub, hKind, digest, sig); err != nil {
				return errors.New("JWT RSA signature verification failed")
			}
			return nil
		}
		if err := rsa.VerifyPSS(pub, hKind, digest, sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}); err != nil {
			return errors.New("JWT RSA-PSS signature verification failed")
		}
		return nil

	case "ES256", "ES384", "ES512":
		pub, keySize, err := parseECDSAPublicJWK(key, alg)
		if err != nil {
			return err
		}
		if len(sig) != 2*keySize {
			return errors.New("JWT ECDSA signature has invalid length")
		}
		_, hasher := hashForAlg(alg)
		_, _ = hasher.Write(signingInput)
		digest := hasher.Sum(nil)
		r := new(big.Int).SetBytes(sig[:keySize])
		s := new(big.Int).SetBytes(sig[keySize:])
		if !ecdsa.Verify(pub, digest, r, s) {
			return errors.New("JWT ECDSA signature verification failed")
		}
		return nil

	default:
		return fmt.Errorf("unsupported JWT algorithm %q", alg)
	}
}

func hashForAlg(alg string) (crypto.Hash, hash.Hash) {
	switch alg {
	case "RS256", "PS256", "ES256":
		return crypto.SHA256, sha256.New()
	case "RS384", "PS384", "ES384":
		return crypto.SHA384, sha512.New384()
	case "RS512", "PS512", "ES512":
		return crypto.SHA512, sha512.New()
	default:
		return crypto.SHA256, sha256.New()
	}
}

func parseRSAPublicJWK(key jwkKey) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(key.N)
	if err != nil || len(nBytes) == 0 {
		return nil, errors.New("invalid RSA JWK modulus")
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(key.E)
	if err != nil || len(eBytes) == 0 || len(eBytes) > 8 {
		return nil, errors.New("invalid RSA JWK exponent")
	}
	n := new(big.Int).SetBytes(nBytes)
	e := int(new(big.Int).SetBytes(eBytes).Int64())
	if e < 3 || n.BitLen() < 2048 {
		return nil, errors.New("RSA JWK parameters do not meet minimum security bounds")
	}
	return &rsa.PublicKey{N: n, E: e}, nil
}

func parseECDSAPublicJWK(key jwkKey, alg string) (*ecdsa.PublicKey, int, error) {
	var (
		curve   elliptic.Curve
		wantCrv string
		keySize int
	)
	switch alg {
	case "ES256":
		curve, wantCrv, keySize = elliptic.P256(), "P-256", 32
	case "ES384":
		curve, wantCrv, keySize = elliptic.P384(), "P-384", 48
	case "ES512":
		curve, wantCrv, keySize = elliptic.P521(), "P-521", 66
	default:
		return nil, 0, fmt.Errorf("unsupported ECDSA algorithm %q", alg)
	}
	if key.Crv != wantCrv {
		return nil, 0, fmt.Errorf("ECDSA JWK curve %q does not match algorithm %s", key.Crv, alg)
	}
	xBytes, err := base64.RawURLEncoding.DecodeString(key.X)
	if err != nil || len(xBytes) == 0 || len(xBytes) > keySize {
		return nil, 0, errors.New("invalid ECDSA JWK X coordinate")
	}
	yBytes, err := base64.RawURLEncoding.DecodeString(key.Y)
	if err != nil || len(yBytes) == 0 || len(yBytes) > keySize {
		return nil, 0, errors.New("invalid ECDSA JWK Y coordinate")
	}
	uncompressed := make([]byte, 1+2*keySize)
	uncompressed[0] = 0x04
	copy(uncompressed[1+keySize-len(xBytes):1+keySize], xBytes)
	copy(uncompressed[1+2*keySize-len(yBytes):], yBytes)
	pub, err := ecdsa.ParseUncompressedPublicKey(curve, uncompressed)
	if err != nil {
		return nil, 0, errors.New("ECDSA JWK point is not on curve")
	}
	return pub, keySize, nil
}

func (m *Manager) verifyAndExtractIdentity(
	ctx context.Context,
	doc oidcDiscoveryDoc,
	cfg OIDCConfig,
	tok oidcTokenResponse,
	expectedNonce string,
) (StoredSession, error) {
	if strings.TrimSpace(tok.IDToken) == "" {
		return StoredSession{}, errors.New("OIDC response missing id_token")
	}
	claims, err := m.verifyJWTWithJWKS(ctx, doc.JWKSURI, tok.IDToken)
	if err != nil {
		return StoredSession{}, err
	}
	if err := validateIDTokenClaims(claims, doc.Issuer, cfg.ClientID, expectedNonce, m.now()); err != nil {
		return StoredSession{}, err
	}

	rawRoles := extractRolesFromClaims(claims, cfg.ClientID, cfg.RoleClaimKey)
	// BC Gov CSS / Keycloak may also place client_roles in a JWT access_token; merge if cryptographically verified.
	if strings.Count(tok.AccessToken, ".") == 2 {
		if accessClaims, aErr := m.verifyJWTWithJWKS(ctx, doc.JWKSURI, tok.AccessToken); aErr == nil {
			if iss, _ := accessClaims["iss"].(string); strings.TrimRight(iss, "/") == strings.TrimRight(doc.Issuer, "/") {
				rawRoles = mergeUniqueStrings(rawRoles, extractRolesFromClaims(accessClaims, cfg.ClientID, cfg.RoleClaimKey))
			}
		}
	}

	sub := claimString(claims, "sub")
	idirUser := claimString(claims, "idir_username")
	bceidUser := claimString(claims, "bceid_username")
	email := claimString(claims, "email")
	name := claimString(claims, "name")
	if name == "" {
		name = claimString(claims, "display_name")
	}
	if name == "" {
		given := claimString(claims, "given_name")
		family := claimString(claims, "family_name")
		name = strings.TrimSpace(given + " " + family)
	}

	idp := strings.ToLower(claimString(claims, "identity_provider"))
	if idp == "" {
		switch {
		case idirUser != "" || claimString(claims, "idir_user_guid") != "":
			idp = "idir"
		case bceidUser != "" || claimString(claims, "bceid_user_guid") != "":
			idp = "bceid"
		default:
			idp = "oidc"
		}
	}

	userID := firstNonEmpty(idirUser, bceidUser, claimString(claims, "preferred_username"), email, sub)
	if name == "" {
		name = userID
	}

	return StoredSession{
		Issuer:           strings.TrimRight(doc.Issuer, "/"),
		Subject:          sub,
		UserID:           userID,
		DisplayName:      name,
		Email:            email,
		Role:             MapBCGovRoles(rawRoles),
		RawRoles:         rawRoles,
		IdentityProvider: idp,
	}, nil
}

func validateIDTokenClaims(claims map[string]any, expectedIssuer, expectedClientID, expectedNonce string, now time.Time) error {
	iss := strings.TrimRight(claimString(claims, "iss"), "/")
	if iss == "" || iss != strings.TrimRight(expectedIssuer, "/") {
		return fmt.Errorf("ID token issuer mismatch: got %q", iss)
	}
	sub := claimString(claims, "sub")
	if sub == "" {
		return errors.New("ID token missing required sub claim")
	}
	if !audienceContains(claims, expectedClientID) {
		return errors.New("ID token audience does not include configured client_id")
	}
	exp, ok := claimUnixTime(claims, "exp")
	if !ok {
		return errors.New("ID token missing required exp claim")
	}
	if !now.Before(exp.Add(jwtClockSkew)) {
		return errors.New("ID token is expired")
	}
	if nbf, hasNbf := claimUnixTime(claims, "nbf"); hasNbf {
		if now.Add(jwtClockSkew).Before(nbf) {
			return errors.New("ID token is not yet valid (nbf)")
		}
	}
	if iat, hasIat := claimUnixTime(claims, "iat"); hasIat {
		if iat.After(now.Add(5 * time.Minute)) {
			return errors.New("ID token iat claim is in the future")
		}
	}
	if expectedNonce != "" {
		gotNonce := claimString(claims, "nonce")
		if subtle.ConstantTimeCompare([]byte(gotNonce), []byte(expectedNonce)) != 1 {
			return errors.New("ID token nonce mismatch")
		}
	}
	return nil
}

func audienceContains(claims map[string]any, clientID string) bool {
	rawAud, ok := claims["aud"]
	if !ok {
		return false
	}
	switch v := rawAud.(type) {
	case string:
		return v == clientID
	case []any:
		matched := false
		for _, item := range v {
			if s, ok := item.(string); ok && s == clientID {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
		// OIDC Core 3.1.3.7: if multiple audiences exist, azp must equal client_id when present.
		if len(v) > 1 {
			azp := claimString(claims, "azp")
			if azp != "" && azp != clientID {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func extractRolesFromClaims(claims map[string]any, clientID, customRoleKey string) []string {
	var roles []string
	collect := func(val any) {
		switch typed := val.(type) {
		case string:
			if trimmed := strings.TrimSpace(typed); trimmed != "" {
				roles = append(roles, trimmed)
			}
		case []any:
			for _, item := range typed {
				if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
					roles = append(roles, strings.TrimSpace(s))
				}
			}
		case []string:
			for _, s := range typed {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					roles = append(roles, trimmed)
				}
			}
		}
	}

	if customRoleKey != "" {
		collect(claims[customRoleKey])
	}
	collect(claims["client_roles"])
	collect(claims["roles"])
	collect(claims["vpro_roles"])

	if realmAccess, ok := claims["realm_access"].(map[string]any); ok {
		collect(realmAccess["roles"])
	}
	if resAccess, ok := claims["resource_access"].(map[string]any); ok {
		if clientID != "" {
			if clientObj, ok := resAccess[clientID].(map[string]any); ok {
				collect(clientObj["roles"])
			}
		}
	}
	return mergeUniqueStrings(nil, roles)
}

func mergeUniqueStrings(base, extra []string) []string {
	seen := make(map[string]struct{}, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, list := range [][]string{base, extra} {
		for _, item := range list {
			trimmed := strings.TrimSpace(item)
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; ok {
				continue
			}
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
	}
	return out
}

func claimString(claims map[string]any, key string) string {
	val, ok := claims[key]
	if !ok || val == nil {
		return ""
	}
	s, ok := val.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func claimUnixTime(claims map[string]any, key string) (time.Time, bool) {
	raw, ok := claims[key]
	if !ok || raw == nil {
		return time.Time{}, false
	}
	switch v := raw.(type) {
	case float64:
		return time.Unix(int64(v), 0).UTC(), true
	case int64:
		return time.Unix(v, 0).UTC(), true
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return time.Time{}, false
		}
		return time.Unix(n, 0).UTC(), true
	default:
		return time.Time{}, false
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func generatePKCEPair() (verifier, challenge string, err error) {
	verifier, err = randomURLToken(32)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func randomURLToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func buildAuthorizationURL(endpoint string, cfg OIDCConfig, redirectURI, state, nonce, challenge, providerHint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("parse authorization_endpoint: %w", err)
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", cfg.Scopes)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	if providerHint != "" {
		q.Set("kc_idp_hint", providerHint)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func requireHTTPSOrLoopback(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return errors.New("invalid URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "https" {
		return nil
	}
	if scheme == "http" && isLoopbackHost(u.Hostname()) {
		return nil
	}
	return fmt.Errorf("HTTPS is required for non-loopback endpoint %q", u.Host)
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.Trim(host, "[]"))
	if strings.EqualFold(h, "localhost") {
		return true
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		return addr.IsLoopback()
	}
	return false
}

func defaultOpenBrowser(rawURL string) error {
	if err := requireHTTPSOrLoopback(rawURL); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	default:
		cmd = exec.Command("xdg-open", rawURL)
	}
	return startAndReapCommand(cmd)
}

func startAndReapCommand(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

func renderCallbackHTML(ok bool, message string) string {
	title := "VPro Sign-In Complete"
	accent := "#003366"
	if !ok {
		title = "VPro Sign-In Problem"
		accent = "#D8292F"
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>%s</title>
<style>
body { font-family: system-ui, -apple-system, sans-serif; background: #f2f2f2; color: #313132; margin: 0; padding: 48px 16px; }
main { max-width: 520px; margin: 0 auto; background: #fff; border-top: 4px solid %s; padding: 28px; box-shadow: 0 2px 8px rgba(0,0,0,0.08); }
h1 { margin-top: 0; font-size: 1.25rem; color: %s; }
p { line-height: 1.5; }
</style>
</head>
<body>
<main>
<h1>%s</h1>
<p>%s</p>
</main>
</body>
</html>`, html.EscapeString(title), accent, accent, html.EscapeString(title), html.EscapeString(message))
}
