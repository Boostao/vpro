package authserver

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	// Argon2id work parameters matching OWASP / VPro 2.0 security policy.
	// MaxArgon2Concurrent defaults to 2 to bound peak Go heap (~256 MiB) on the
	// constrained 2g RAM / 1.5 vCPU vpro-web container without losing throughput.
	Argon2MemoryKiB      uint32 = 65536 // 64 MiB
	Argon2Time           uint32 = 3
	Argon2Threads        uint8  = 2
	Argon2SaltLen               = 16
	Argon2KeyLen         uint32 = 32
	MaxArgon2Concurrent         = 2
	Argon2AcquireTimeout        = 8 * time.Second

	// JWT & session lifetime constants.
	JWTIssuer          = "vpro-auth"
	JWTAlgorithm       = "EdDSA"
	JWTTyp             = "JWT"
	AccessTokenTTL     = 24 * time.Hour
	OfflineTokenTTL    = 365 * 24 * time.Hour
	RefreshTokenTTL    = 180 * 24 * time.Hour
	PasswordResetTTL   = 30 * time.Minute
	MaxResetAttempts   = 5
	MinPasswordRunes   = 10
	MaxPasswordBytes   = 1024
	ResetCodeLength    = 8
	resetCodeAlphabet  = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	maxFutureClockSkew = 60 * time.Second
)

var (
	pgURLPattern     = regexp.MustCompile(`(?i)postgres(?:ql)?://[^\s"']+`)
	kvPasswordRegexp = regexp.MustCompile(`(?i)(password\s*=\s*)([^\s"']+|'[^']*'|"[^"]*")`)
	bearerRegexp     = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]+`)
	jwtShapeRegexp   = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\b`)
)

// RedactSecrets scrubs PostgreSQL DSNs, passwords, Bearer/JWT tokens, and any
// explicitly supplied secret substrings from log or error messages.
func RedactSecrets(msg string, secrets ...string) string {
	if msg == "" {
		return ""
	}
	out := msg
	for _, s := range secrets {
		trimmed := strings.TrimSpace(s)
		if len(trimmed) >= 4 {
			out = strings.ReplaceAll(out, trimmed, "[REDACTED]")
		}
	}
	out = pgURLPattern.ReplaceAllString(out, "postgres://[REDACTED]")
	out = kvPasswordRegexp.ReplaceAllString(out, "${1}[REDACTED]")
	out = bearerRegexp.ReplaceAllString(out, "${1}[REDACTED]")
	out = jwtShapeRegexp.ReplaceAllString(out, "[REDACTED_JWT]")
	return out
}

// RedactError wraps err with any sensitive substrings removed.
func RedactError(contextMsg string, err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	clean := RedactSecrets(err.Error(), secrets...)
	if contextMsg == "" {
		return errors.New(clean)
	}
	return fmt.Errorf("%s: %s", contextMsg, clean)
}

// Argon2Params configures Argon2id password hashing.
type Argon2Params struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
	SaltLen   int
	KeyLen    uint32
}

// DefaultArgon2Params returns the production Argon2id parameters (m=65536, t=3, p=2, 16-byte salt, 32-byte key).
func DefaultArgon2Params() Argon2Params {
	return Argon2Params{
		MemoryKiB: Argon2MemoryKiB,
		Time:      Argon2Time,
		Threads:   Argon2Threads,
		SaltLen:   Argon2SaltLen,
		KeyLen:    Argon2KeyLen,
	}
}

// ErrHasherOverloaded is returned when the Argon2id concurrency semaphore cannot
// be acquired within the bounded wait timeout.
var ErrHasherOverloaded = errors.New("password hasher concurrency limit reached")

// PasswordHasher performs Argon2id hashing and constant-time verification guarded
// by a bounded concurrency semaphore so password hashing cannot OOM the container.
type PasswordHasher struct {
	params         Argon2Params
	sem            chan struct{}
	acquireTimeout time.Duration
}

// NewPasswordHasher creates a PasswordHasher with a bounded semaphore (default MaxArgon2Concurrent).
func NewPasswordHasher(params Argon2Params, maxConcurrent int) *PasswordHasher {
	if params.MemoryKiB == 0 {
		params.MemoryKiB = Argon2MemoryKiB
	}
	if params.Time == 0 {
		params.Time = Argon2Time
	}
	if params.Threads == 0 {
		params.Threads = Argon2Threads
	}
	if params.SaltLen <= 0 {
		params.SaltLen = Argon2SaltLen
	}
	if params.KeyLen == 0 {
		params.KeyLen = Argon2KeyLen
	}
	if maxConcurrent <= 0 {
		maxConcurrent = MaxArgon2Concurrent
	}
	return &PasswordHasher{
		params:         params,
		sem:            make(chan struct{}, maxConcurrent),
		acquireTimeout: Argon2AcquireTimeout,
	}
}

// WithAcquireTimeout sets the maximum wait duration for a hashing slot before
// failing fast with ErrHasherOverloaded.
func (h *PasswordHasher) WithAcquireTimeout(d time.Duration) *PasswordHasher {
	if h != nil && d > 0 {
		h.acquireTimeout = d
	}
	return h
}

func (h *PasswordHasher) acquire(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case h.sem <- struct{}{}:
		return nil
	default:
	}

	timeout := h.acquireTimeout
	if timeout <= 0 {
		timeout = Argon2AcquireTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case h.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ErrHasherOverloaded
	}
}

func (h *PasswordHasher) release() {
	<-h.sem
}

// Hash derives a PHC-formatted Argon2id hash for secret.
func (h *PasswordHasher) Hash(ctx context.Context, secret string) (string, error) {
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer h.release()

	salt := make([]byte, h.params.SaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("generate argon2id salt: %w", err)
	}
	derived := argon2.IDKey([]byte(secret), salt, h.params.Time, h.params.MemoryKiB, h.params.Threads, h.params.KeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		h.params.MemoryKiB,
		h.params.Time,
		h.params.Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(derived),
	), nil
}

// Verify checks secret against a PHC-formatted Argon2id hash using constant-time comparison.
func (h *PasswordHasher) Verify(ctx context.Context, secret, encodedHash string) (bool, error) {
	p, salt, expected, err := parseArgon2Hash(encodedHash)
	if err != nil {
		return false, err
	}
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer h.release()

	derived := argon2.IDKey([]byte(secret), salt, p.Time, p.MemoryKiB, p.Threads, p.KeyLen)
	ok := subtle.ConstantTimeCompare(derived, expected) == 1
	return ok, nil
}

func parseArgon2Hash(encoded string) (Argon2Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return Argon2Params{}, nil, nil, errors.New("invalid argon2id hash format")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return Argon2Params{}, nil, nil, errors.New("unsupported argon2id version")
	}
	var mem uint32
	var timeCost uint32
	var threads uint8
	for _, kv := range strings.Split(parts[3], ",") {
		pair := strings.SplitN(kv, "=", 2)
		if len(pair) != 2 {
			return Argon2Params{}, nil, nil, errors.New("invalid argon2id parameter segment")
		}
		v, err := strconv.ParseUint(pair[1], 10, 32)
		if err != nil {
			return Argon2Params{}, nil, nil, errors.New("invalid argon2id parameter value")
		}
		switch pair[0] {
		case "m":
			mem = uint32(v)
		case "t":
			timeCost = uint32(v)
		case "p":
			if v == 0 || v > 255 {
				return Argon2Params{}, nil, nil, errors.New("invalid argon2id threads value")
			}
			threads = uint8(v)
		default:
			return Argon2Params{}, nil, nil, errors.New("unknown argon2id parameter")
		}
	}
	// Guard against malformed hashes attempting to allocate huge memory.
	if mem < 1024 || mem > 262144 || timeCost < 1 || timeCost > 20 || threads < 1 || threads > 16 {
		return Argon2Params{}, nil, nil, errors.New("argon2id parameters out of safe bounds")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return Argon2Params{}, nil, nil, errors.New("invalid argon2id salt")
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) < 16 || len(expected) > 128 {
		return Argon2Params{}, nil, nil, errors.New("invalid argon2id digest")
	}
	return Argon2Params{
		MemoryKiB: mem,
		Time:      timeCost,
		Threads:   threads,
		SaltLen:   len(salt),
		KeyLen:    uint32(len(expected)),
	}, salt, expected, nil
}

// HashToken returns the lowercase SHA-256 hex digest of an opaque token.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// GenerateRefreshToken generates a cryptographically random 256-bit URL-safe refresh token.
func GenerateRefreshToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// GenerateResetCode generates an 8-character uppercase unambiguous reset code
// excluding 0, O, 1, and I.
func GenerateResetCode() (string, error) {
	buf := make([]byte, ResetCodeLength)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("generate reset code: %w", err)
	}
	out := make([]byte, ResetCodeLength)
	// len(resetCodeAlphabet) == 32, which evenly divides 256 (zero modulo bias).
	for i, b := range buf {
		out[i] = resetCodeAlphabet[b&31]
	}
	return string(out), nil
}

// NormalizeResetCode trims whitespace/hyphens and uppercases a user-entered reset code.
func NormalizeResetCode(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.ReplaceAll(trimmed, "-", "")
	trimmed = strings.ReplaceAll(trimmed, " ", "")
	return strings.ToUpper(trimmed)
}

// SignerConfig configures Ed25519 JWT signing key resolution.
type SignerConfig struct {
	Env            string // "dev" | "prod"
	SigningKeyB64  string // VPRO_AUTH_SIGNING_KEY (base64 64-byte privkey or 32-byte seed)
	SigningKeyFile string // VPRO_AUTH_SIGNING_KEY_FILE (auto-generated 0600 if missing)
}

// TokenSigner signs and verifies Ed25519 (EdDSA) JWT access tokens.
type TokenSigner struct {
	priv      ed25519.PrivateKey
	pub       ed25519.PublicKey
	kid       string
	pubBase64 string
	ephemeral bool
}

// NewTokenSigner constructs a TokenSigner from an Ed25519 private key.
func NewTokenSigner(priv ed25519.PrivateKey, ephemeral bool) (*TokenSigner, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid Ed25519 private key length %d", len(priv))
	}
	pub := priv.Public().(ed25519.PublicKey)
	derived := ed25519.NewKeyFromSeed(priv.Seed())
	if subtle.ConstantTimeCompare(derived, priv) != 1 {
		return nil, errors.New("corrupt Ed25519 private key: public component mismatch")
	}
	sum := sha256.Sum256(pub)
	kid := "vpro-ed25519-" + hex.EncodeToString(sum[:8])
	return &TokenSigner{
		priv:      append(ed25519.PrivateKey(nil), priv...),
		pub:       append(ed25519.PublicKey(nil), pub...),
		kid:       kid,
		pubBase64: base64.StdEncoding.EncodeToString(pub),
		ephemeral: ephemeral,
	}, nil
}

// LoadOrCreateTokenSigner resolves the Ed25519 signing key from:
//  1. SigningKeyB64 (base64 64-byte private key or 32-byte seed),
//  2. SigningKeyFile (reading existing file or auto-generating with 0600 permissions),
//  3. Ephemeral in-memory key when Env == "dev" (refused in prod).
func LoadOrCreateTokenSigner(cfg SignerConfig) (*TokenSigner, error) {
	if raw := strings.TrimSpace(cfg.SigningKeyB64); raw != "" {
		priv, err := parseEd25519PrivateKey(raw)
		if err != nil {
			return nil, fmt.Errorf("parse VPRO_AUTH_SIGNING_KEY: %w", err)
		}
		return NewTokenSigner(priv, false)
	}

	if path := strings.TrimSpace(cfg.SigningKeyFile); path != "" {
		priv, err := loadOrGenerateKeyFile(path)
		if err != nil {
			return nil, fmt.Errorf("load VPRO_AUTH_SIGNING_KEY_FILE: %w", err)
		}
		return NewTokenSigner(priv, false)
	}

	if strings.EqualFold(strings.TrimSpace(cfg.Env), "dev") || strings.TrimSpace(cfg.Env) == "" {
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("generate ephemeral dev signing key: %w", err)
		}
		return NewTokenSigner(priv, true)
	}

	return nil, errors.New("VPRO_AUTH_SIGNING_KEY or VPRO_AUTH_SIGNING_KEY_FILE is required when VPRO_WEB_ENV=prod")
}

func parseEd25519PrivateKey(raw string) (ed25519.PrivateKey, error) {
	trimmed := strings.TrimSpace(raw)
	var decoded []byte
	var err error
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if b, decErr := enc.DecodeString(trimmed); decErr == nil {
			decoded = b
			err = nil
			break
		} else {
			err = decErr
		}
	}
	if err != nil {
		return nil, errors.New("signing key must be valid base64")
	}
	switch len(decoded) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(decoded), nil
	case ed25519.PrivateKeySize:
		priv := ed25519.PrivateKey(decoded)
		derived := ed25519.NewKeyFromSeed(priv.Seed())
		if subtle.ConstantTimeCompare(derived, priv) != 1 {
			return nil, errors.New("Ed25519 private key public bytes do not match seed")
		}
		return priv, nil
	default:
		return nil, fmt.Errorf("signing key must decode to 32-byte seed or 64-byte private key (got %d bytes)", len(decoded))
	}
}

func loadOrGenerateKeyFile(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		if len(data) == ed25519.SeedSize {
			return ed25519.NewKeyFromSeed(data), nil
		}
		if len(data) == ed25519.PrivateKeySize {
			return ed25519.PrivateKey(data), nil
		}
		return parseEd25519PrivateKey(string(data))
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create signing key directory: %w", err)
		}
	}

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate Ed25519 signing key: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(priv) + "\n"

	// Write fully synced 0600 temp file and publish atomically via os.Link so concurrent
	// startups can never observe a partially written or empty signing key file.
	tmpFile, err := os.CreateTemp(dir, ".signing-key-*.tmp")
	if err != nil {
		return nil, fmt.Errorf("create temp signing key file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("chmod temp signing key file: %w", err)
	}
	if _, err := tmpFile.WriteString(encoded); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("write temp signing key file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("sync temp signing key file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return nil, fmt.Errorf("close temp signing key file: %w", err)
	}

	if err := os.Link(tmpPath, path); err != nil {
		if errors.Is(err, os.ErrExist) {
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil, readErr
			}
			if len(data) == ed25519.SeedSize {
				return ed25519.NewKeyFromSeed(data), nil
			}
			if len(data) == ed25519.PrivateKeySize {
				return ed25519.PrivateKey(data), nil
			}
			return parseEd25519PrivateKey(string(data))
		}
		return nil, fmt.Errorf("publish signing key file: %w", err)
	}
	_ = os.Chmod(path, 0o600)
	return priv, nil
}

// Kid returns the key identifier embedded in JWT headers and /api/auth/public-key.
func (s *TokenSigner) Kid() string { return s.kid }

// PublicKeyBase64 returns the standard base64-encoded 32-byte Ed25519 public key.
func (s *TokenSigner) PublicKeyBase64() string { return s.pubBase64 }

// PublicKey returns a defensive copy of the 32-byte Ed25519 public key.
func (s *TokenSigner) PublicKey() ed25519.PublicKey {
	return append(ed25519.PublicKey(nil), s.pub...)
}

// Ephemeral reports whether this signer is backed by an ephemeral dev-only key.
func (s *TokenSigner) Ephemeral() bool { return s.ephemeral }

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid"`
}

// AccessTokenClaims defines the exact Ed25519 JWT payload contract shared across
// vpro-web, Desktop VPro, and browser clients.
type AccessTokenClaims struct {
	Iss        string `json:"iss"`
	Sub        string `json:"sub"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	Mid        string `json:"mid"`
	Iat        int64  `json:"iat"`
	Exp        int64  `json:"exp"`
	OfflineExp int64  `json:"offline_exp"`
}

// SignAccessToken mints a signed Ed25519 JWT for user + machineId with 24h exp and 365d offline_exp.
func (s *TokenSigner) SignAccessToken(user User, machineID string, now time.Time) (token string, expiresAt time.Time, offlineExpiresAt time.Time, err error) {
	utcNow := now.UTC().Truncate(time.Second)
	expiresAt = utcNow.Add(AccessTokenTTL)
	offlineExpiresAt = utcNow.Add(OfflineTokenTTL)

	hdrBytes, err := json.Marshal(jwtHeader{
		Alg: JWTAlgorithm,
		Typ: JWTTyp,
		Kid: s.kid,
	})
	if err != nil {
		return "", time.Time{}, time.Time{}, fmt.Errorf("encode jwt header: %w", err)
	}
	claimsBytes, err := json.Marshal(AccessTokenClaims{
		Iss:        JWTIssuer,
		Sub:        user.ID,
		Email:      user.Email,
		Name:       user.DisplayName,
		Role:       user.Role,
		Mid:        machineID,
		Iat:        utcNow.Unix(),
		Exp:        expiresAt.Unix(),
		OfflineExp: offlineExpiresAt.Unix(),
	})
	if err != nil {
		return "", time.Time{}, time.Time{}, fmt.Errorf("encode jwt claims: %w", err)
	}

	signingInput := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." + base64.RawURLEncoding.EncodeToString(claimsBytes)
	sig := ed25519.Sign(s.priv, []byte(signingInput))
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), expiresAt, offlineExpiresAt, nil
}

// VerifyAccessToken validates an Ed25519 JWT signature, header, issuer, and online expiration.
func (s *TokenSigner) VerifyAccessToken(rawToken string, now time.Time) (AccessTokenClaims, error) {
	return VerifyAccessTokenWithKey(rawToken, s.pub, s.kid, now)
}

// VerifyAccessTokenWithKey validates an Ed25519 JWT against an explicit public key.
// If expectedKid is non-empty, header kid must also match.
func VerifyAccessTokenWithKey(rawToken string, pub ed25519.PublicKey, expectedKid string, now time.Time) (AccessTokenClaims, error) {
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 {
		return AccessTokenClaims{}, errors.New("malformed JWT")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return AccessTokenClaims{}, errors.New("invalid JWT header encoding")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return AccessTokenClaims{}, errors.New("invalid JWT header JSON")
	}
	if hdr.Alg != JWTAlgorithm || hdr.Typ != JWTTyp {
		return AccessTokenClaims{}, errors.New("unsupported JWT algorithm or type")
	}
	if expectedKid != "" && hdr.Kid != expectedKid {
		return AccessTokenClaims{}, errors.New("JWT key ID mismatch")
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return AccessTokenClaims{}, errors.New("invalid JWT signature encoding")
	}
	signingInput := parts[0] + "." + parts[1]
	if !ed25519.Verify(pub, []byte(signingInput), sigBytes) {
		return AccessTokenClaims{}, errors.New("invalid JWT signature")
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return AccessTokenClaims{}, errors.New("invalid JWT claims encoding")
	}
	var claims AccessTokenClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return AccessTokenClaims{}, errors.New("invalid JWT claims JSON")
	}
	if claims.Iss != JWTIssuer || strings.TrimSpace(claims.Sub) == "" {
		return AccessTokenClaims{}, errors.New("invalid JWT issuer or subject")
	}
	nowUnix := now.UTC().Unix()
	if claims.Exp <= nowUnix {
		return AccessTokenClaims{}, errors.New("JWT expired")
	}
	if claims.Iat > nowUnix+int64(maxFutureClockSkew.Seconds()) {
		return AccessTokenClaims{}, errors.New("JWT issued in the future")
	}
	return claims, nil
}
