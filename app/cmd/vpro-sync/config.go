package main

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	defaultSyncListenAddr      = ":8081"
	defaultAuthPublicKeyURL    = "http://vpro-web:8080/api/auth/public-key"
	defaultSyncContribMaxConns = 4
	defaultSyncCustMaxConns    = 2
)

// SyncConfig holds environment-driven configuration for the isolated vpro-sync HTTP gateway.
// By design, vpro-sync NEVER reads or loads VPRO_AUTH_SIGNING_KEY.
type SyncConfig struct {
	ListenAddr            string
	Env                   string // "dev" | "prod"
	CloudContribDSN       string
	CloudCustodianDSN     string
	ContribMaxConns       int32
	CustodianMaxConns     int32
	AllowInsecureCloudTLS bool
	AuthROPGDSN           string
	AllowInsecureAuthTLS  bool
	AuthPublicKey         string
	AuthPublicKeyURL      string
	TempDir               string
}

// Configured reports whether Cloud BECMaster PostgreSQL sync is enabled.
// When false, vpro-sync stays healthy in idle mode (/healthz 200, /api/cloud/v1/* 503).
func (c SyncConfig) Configured() bool {
	return strings.TrimSpace(c.CloudContribDSN) != ""
}

// RedactSecrets returns all DSN and password literals that must never appear in logs or HTTP responses.
func (c SyncConfig) RedactSecrets() []string {
	raws := []string{c.CloudContribDSN, c.CloudCustodianDSN, c.AuthROPGDSN}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(raws)*2)
	add := func(s string) {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return
		}
		if _, ok := seen[trimmed]; ok {
			return
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	for _, dsn := range raws {
		add(dsn)
		if u, err := url.Parse(strings.TrimSpace(dsn)); err == nil && u.User != nil {
			if pw, ok := u.User.Password(); ok {
				add(pw)
			}
		}
	}
	return out
}

// LoadSyncConfig parses vpro-sync configuration from lookupEnv (typically os.LookupEnv).
func LoadSyncConfig(lookupEnv func(string) (string, bool)) (SyncConfig, error) {
	get := func(key string) string {
		v, ok := lookupEnv(key)
		if !ok {
			return ""
		}
		return strings.TrimSpace(v)
	}

	listen := get("VPRO_SYNC_LISTEN")
	if listen == "" {
		listen = defaultSyncListenAddr
	}

	env := strings.ToLower(get("VPRO_SYNC_ENV"))
	if env == "" {
		env = strings.ToLower(get("VPRO_WEB_ENV"))
	}
	if env == "" {
		env = "dev"
	}
	if env != "dev" && env != "prod" {
		return SyncConfig{}, fmt.Errorf("VPRO_SYNC_ENV must be 'dev' or 'prod', got %q", env)
	}

	allowInsecureCloud := parseBoolEnv(get("VPRO_CLOUD_ALLOW_INSECURE_PG_TLS"))
	allowInsecureAuth := parseBoolEnv(get("VPRO_AUTH_ALLOW_INSECURE_PG_TLS"))
	if env == "prod" {
		if allowInsecureCloud {
			return SyncConfig{}, errors.New("VPRO_CLOUD_ALLOW_INSECURE_PG_TLS is forbidden when env=prod")
		}
		if allowInsecureAuth {
			return SyncConfig{}, errors.New("VPRO_AUTH_ALLOW_INSECURE_PG_TLS is forbidden when env=prod")
		}
	}

	contribMax := parseClampedInt32(get("VPRO_CLOUD_PG_CONTRIB_MAX_CONNS"), defaultSyncContribMaxConns, 1, defaultSyncContribMaxConns)
	custMax := parseClampedInt32(get("VPRO_CLOUD_PG_CUSTODIAN_MAX_CONNS"), defaultSyncCustMaxConns, 1, defaultSyncCustMaxConns)

	contribDSN := get("VPRO_CLOUD_PG_CONTRIB_DSN")
	custodianDSN := get("VPRO_CLOUD_PG_CUSTODIAN_DSN")

	authRODSN := get("VPRO_AUTH_RO_PG_DSN")
	if authRODSN == "" {
		authRODSN = get("VPRO_AUTH_PG_DSN")
	}

	pubKey := get("VPRO_AUTH_PUBLIC_KEY")
	pubKeyURL := get("VPRO_AUTH_PUBLIC_KEY_URL")
	if pubKey == "" && pubKeyURL == "" {
		pubKeyURL = defaultAuthPublicKeyURL
	}

	cfg := SyncConfig{
		ListenAddr:            listen,
		Env:                   env,
		CloudContribDSN:       contribDSN,
		CloudCustodianDSN:     custodianDSN,
		ContribMaxConns:       contribMax,
		CustodianMaxConns:     custMax,
		AllowInsecureCloudTLS: allowInsecureCloud,
		AuthROPGDSN:           authRODSN,
		AllowInsecureAuthTLS:  allowInsecureAuth,
		AuthPublicKey:         pubKey,
		AuthPublicKeyURL:      pubKeyURL,
		TempDir:               get("VPRO_SYNC_TMP_DIR"),
	}

	if cfg.Configured() && cfg.AuthROPGDSN == "" {
		return SyncConfig{}, errors.New("VPRO_AUTH_RO_PG_DSN (or fallback VPRO_AUTH_PG_DSN) is required when VPRO_CLOUD_PG_CONTRIB_DSN is set")
	}
	return cfg, nil
}

func parseBoolEnv(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func parseClampedInt32(raw string, def, minVal, maxVal int32) int32 {
	if strings.TrimSpace(raw) == "" {
		return def
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return def
	}
	out := int32(v)
	if out < minVal {
		return minVal
	}
	if out > maxVal {
		return maxVal
	}
	return out
}
