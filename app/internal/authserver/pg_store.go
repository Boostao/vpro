package authserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isLoopbackPGHost(host string) bool {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return true
	}
	if strings.ContainsRune(trimmed, ',') {
		for _, part := range strings.Split(trimmed, ",") {
			p := strings.TrimSpace(part)
			if p == "" || !isSingleLoopbackPGHost(p) {
				return false
			}
		}
		return true
	}
	return isSingleLoopbackPGHost(trimmed)
}

func isSingleLoopbackPGHost(host string) bool {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return true
	}
	if strings.ContainsRune(trimmed, ',') {
		return false
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "@") {
		return true
	}
	if strings.EqualFold(trimmed, "localhost") {
		return true
	}
	unbracketed := trimmed
	if strings.HasPrefix(unbracketed, "[") && strings.HasSuffix(unbracketed, "]") {
		unbracketed = unbracketed[1 : len(unbracketed)-1]
	}
	if strings.ContainsAny(unbracketed, "[]") {
		return false
	}
	if addr, err := netip.ParseAddr(unbracketed); err == nil {
		return addr.Unmap().IsLoopback()
	}
	return false
}

func requirePGTLSForRemoteHost(cfg *pgx.ConnConfig) error {
	if cfg == nil {
		return nil
	}
	hasRemoteHostAddr := false
	if hostAddr := strings.TrimSpace(cfg.RuntimeParams["hostaddr"]); hostAddr != "" && !isLoopbackPGHost(hostAddr) {
		hasRemoteHostAddr = true
	}
	if (hasRemoteHostAddr || !isLoopbackPGHost(cfg.Host)) && cfg.TLSConfig == nil {
		return errors.New("TLS is required for remote PostgreSQL auth hosts (configure sslmode=require)")
	}
	for _, fb := range cfg.Fallbacks {
		if fb != nil && (hasRemoteHostAddr || !isLoopbackPGHost(fb.Host)) && fb.TLSConfig == nil {
			return errors.New("TLS is required for remote PostgreSQL auth hosts (configure sslmode=require)")
		}
	}
	return nil
}

// PGStoreOptions configures optional PostgreSQL connection policy overrides.
type PGStoreOptions struct {
	Env                 string // "dev" | "prod"
	AllowInsecureDevTLS bool   // dev-only opt-in (VPRO_AUTH_ALLOW_INSECURE_PG_TLS=true); ignored in prod
}

// PGStore persists auth users, refresh tokens, password resets, and audit logs
// in PostgreSQL under the auth schema.
type PGStore struct {
	pool    *pgxpool.Pool
	secrets []string
}

// NewPGStore opens a bounded pgxpool against dsn, unconditionally enforcing TLS
// for remote hosts, pings PostgreSQL, and applies the idempotent auth schema DDL.
func NewPGStore(ctx context.Context, dsn string) (*PGStore, error) {
	return NewPGStoreWithOptions(ctx, dsn, PGStoreOptions{Env: "prod"})
}

// NewPGStoreWithOptions opens a bounded pgxpool against dsn, enforces TLS for
// remote hosts (unconditionally in prod; opt-out only in dev via AllowInsecureDevTLS),
// pings PostgreSQL, and applies the idempotent auth schema DDL automatically.
func NewPGStoreWithOptions(ctx context.Context, dsn string, opts PGStoreOptions) (*PGStore, error) {
	trimmedDSN := strings.TrimSpace(dsn)
	if trimmedDSN == "" {
		return nil, errors.New("VPRO_AUTH_PG_DSN is empty")
	}

	poolCfg, err := pgxpool.ParseConfig(trimmedDSN)
	if err != nil {
		return nil, RedactError("parse VPRO_AUTH_PG_DSN", err, trimmedDSN)
	}
	secrets := []string{trimmedDSN}
	if poolCfg.ConnConfig != nil && poolCfg.ConnConfig.Password != "" {
		secrets = append(secrets, poolCfg.ConnConfig.Password)
	}

	allowInsecure := opts.AllowInsecureDevTLS && strings.EqualFold(strings.TrimSpace(opts.Env), "dev")
	if err := requirePGTLSForRemoteHost(poolCfg.ConnConfig); err != nil {
		if !allowInsecure {
			return nil, RedactError("validate VPRO_AUTH_PG_DSN TLS policy", err, secrets...)
		}
		log.Printf("vpro-auth warning: VPRO_AUTH_ALLOW_INSECURE_PG_TLS=true enabled in dev; remote PostgreSQL TLS guard bypassed")
	}

	poolCfg.MaxConns = 8
	poolCfg.MinConns = 0
	poolCfg.MaxConnIdleTime = 2 * time.Minute
	poolCfg.MaxConnLifetime = 30 * time.Minute
	poolCfg.HealthCheckPeriod = 1 * time.Minute
	poolCfg.ConnConfig.ConnectTimeout = 10 * time.Second
	if poolCfg.ConnConfig.RuntimeParams == nil {
		poolCfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	if _, exists := poolCfg.ConnConfig.RuntimeParams["statement_timeout"]; !exists {
		poolCfg.ConnConfig.RuntimeParams["statement_timeout"] = "10000"
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, RedactError("create auth PostgreSQL pool", err, secrets...)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, RedactError("connect to auth PostgreSQL database", err, secrets...)
	}

	if err := ApplySchema(ctx, pool); err != nil {
		pool.Close()
		return nil, RedactError("bootstrap auth PostgreSQL schema", err, secrets...)
	}

	return &PGStore{
		pool:    pool,
		secrets: secrets,
	}, nil
}

func (s *PGStore) wrapErr(action string, err error) error {
	if err == nil {
		return nil
	}
	return RedactError(action, err, s.secrets...)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(
		&u.ID,
		&u.Email,
		&u.DisplayName,
		&u.PasswordHash,
		&u.Role,
		&u.Disabled,
		&u.EmailVerified,
		&u.CreatedAt,
		&u.UpdatedAt,
		&u.LastLoginAt,
	)
	return u, err
}

const userSelectColumns = `id::text, email, display_name, password_hash, role, disabled, email_verified, created_at, updated_at, last_login_at`

func (s *PGStore) CreateUser(ctx context.Context, user User) (User, error) {
	email := strings.ToLower(strings.TrimSpace(user.Email))
	if user.Role == "" {
		user.Role = RoleViewer
	}
	row := s.pool.QueryRow(ctx,
		`INSERT INTO auth.users (id, email, display_name, password_hash, role, disabled, email_verified, created_at, updated_at, last_login_at)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING `+userSelectColumns,
		user.ID, email, user.DisplayName, user.PasswordHash, user.Role,
		user.Disabled, user.EmailVerified, user.CreatedAt.UTC(), user.UpdatedAt.UTC(), user.LastLoginAt,
	)
	created, err := scanUser(row)
	if err != nil {
		if isUniqueViolation(err) {
			return User{}, ErrEmailExists
		}
		return User{}, s.wrapErr("create auth user", err)
	}
	return created, nil
}

func (s *PGStore) GetUserByEmail(ctx context.Context, email string) (User, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+userSelectColumns+` FROM auth.users WHERE email = $1`,
		strings.ToLower(strings.TrimSpace(email)),
	)
	u, err := scanUser(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, s.wrapErr("get auth user by email", err)
	}
	return u, nil
}

func (s *PGStore) GetUserByID(ctx context.Context, id string) (User, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+userSelectColumns+` FROM auth.users WHERE id = $1::uuid`,
		id,
	)
	u, err := scanUser(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, s.wrapErr("get auth user by id", err)
	}
	return u, nil
}

func (s *PGStore) UpdateLastLogin(ctx context.Context, userID string, at time.Time) (User, error) {
	ts := at.UTC()
	row := s.pool.QueryRow(ctx,
		`UPDATE auth.users SET last_login_at = $1, updated_at = $1 WHERE id = $2::uuid RETURNING `+userSelectColumns,
		ts, userID,
	)
	u, err := scanUser(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, s.wrapErr("update last_login_at", err)
	}
	return u, nil
}

func escapeILIKE(raw string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(raw)
}

func (s *PGStore) ListUsers(ctx context.Context, query string) ([]User, error) {
	q := strings.TrimSpace(query)
	var (
		rows pgx.Rows
		err  error
	)
	if q == "" {
		rows, err = s.pool.Query(ctx,
			`SELECT `+userSelectColumns+` FROM auth.users ORDER BY created_at ASC, email ASC LIMIT $1`,
			MaxListUsersLimit,
		)
	} else {
		pattern := "%" + escapeILIKE(q) + "%"
		rows, err = s.pool.Query(ctx,
			`SELECT `+userSelectColumns+` FROM auth.users
			 WHERE email ILIKE $1 ESCAPE '\' OR display_name ILIKE $1 ESCAPE '\'
			 ORDER BY created_at ASC, email ASC
			 LIMIT $2`,
			pattern, MaxListUsersLimit,
		)
	}
	if err != nil {
		return nil, s.wrapErr("list auth users", err)
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, s.wrapErr("scan auth user", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, s.wrapErr("iterate auth users", err)
	}
	return users, nil
}

func lockCustodianGuard(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('vpro_auth_custodian_guard'))`)
	return err
}

func countLockedActiveCustodians(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx,
		`SELECT id FROM auth.users WHERE role = 'custodian' AND disabled = FALSE ORDER BY id FOR UPDATE`,
	)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		count++
	}
	return count, rows.Err()
}

func (s *PGStore) UpdateUserRole(ctx context.Context, targetID, newRole string, now time.Time) (User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, s.wrapErr("begin update user role", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockCustodianGuard(ctx, tx); err != nil {
		return User{}, s.wrapErr("acquire custodian guard lock", err)
	}

	current, err := scanUser(tx.QueryRow(ctx,
		`SELECT `+userSelectColumns+` FROM auth.users WHERE id = $1::uuid FOR UPDATE`,
		targetID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, s.wrapErr("load target user for role update", err)
	}

	if current.Role == RoleCustodian && !current.Disabled && newRole != RoleCustodian {
		activeCustodians, err := countLockedActiveCustodians(ctx, tx)
		if err != nil {
			return User{}, s.wrapErr("count active custodians", err)
		}
		if activeCustodians <= 1 {
			return User{}, ErrLastCustodian
		}
	}

	updated, err := scanUser(tx.QueryRow(ctx,
		`UPDATE auth.users SET role = $1, updated_at = $2 WHERE id = $3::uuid RETURNING `+userSelectColumns,
		newRole, now.UTC(), targetID,
	))
	if err != nil {
		return User{}, s.wrapErr("update user role", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, s.wrapErr("commit update user role", err)
	}
	return updated, nil
}

func (s *PGStore) UpdateUserStatus(ctx context.Context, targetID string, disabled bool, now time.Time) (User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, s.wrapErr("begin update user status", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockCustodianGuard(ctx, tx); err != nil {
		return User{}, s.wrapErr("acquire custodian guard lock", err)
	}

	current, err := scanUser(tx.QueryRow(ctx,
		`SELECT `+userSelectColumns+` FROM auth.users WHERE id = $1::uuid FOR UPDATE`,
		targetID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, s.wrapErr("load target user for status update", err)
	}

	if disabled && current.Role == RoleCustodian && !current.Disabled {
		activeCustodians, err := countLockedActiveCustodians(ctx, tx)
		if err != nil {
			return User{}, s.wrapErr("count active custodians", err)
		}
		if activeCustodians <= 1 {
			return User{}, ErrLastCustodian
		}
	}

	ts := now.UTC()
	updated, err := scanUser(tx.QueryRow(ctx,
		`UPDATE auth.users SET disabled = $1, updated_at = $2 WHERE id = $3::uuid RETURNING `+userSelectColumns,
		disabled, ts, targetID,
	))
	if err != nil {
		return User{}, s.wrapErr("update user status", err)
	}
	if disabled {
		if _, err := tx.Exec(ctx,
			`UPDATE auth.refresh_tokens SET revoked_at = $1 WHERE user_id = $2::uuid AND revoked_at IS NULL`,
			ts, targetID,
		); err != nil {
			return User{}, s.wrapErr("revoke disabled user refresh tokens", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, s.wrapErr("commit update user status", err)
	}
	return updated, nil
}

func (s *PGStore) CreateRefreshToken(ctx context.Context, tok RefreshToken) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO auth.refresh_tokens (token_hash, user_id, machine_id, device_label, created_at, last_used_at, expires_at, revoked_at)
		 VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8)`,
		tok.TokenHash, tok.UserID, tok.MachineID, tok.DeviceLabel,
		tok.CreatedAt.UTC(), tok.LastUsedAt.UTC(), tok.ExpiresAt.UTC(), tok.RevokedAt,
	)
	return s.wrapErr("create refresh token", err)
}

func (s *PGStore) RotateRefreshToken(ctx context.Context, oldTokenHash, machineID, newTokenHash string, now, newExpiresAt time.Time) (User, RefreshToken, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, RefreshToken{}, s.wrapErr("begin refresh token rotation", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var old RefreshToken
	err = tx.QueryRow(ctx,
		`SELECT token_hash, user_id::text, machine_id, device_label, created_at, last_used_at, expires_at, revoked_at
		 FROM auth.refresh_tokens WHERE token_hash = $1 FOR UPDATE`,
		oldTokenHash,
	).Scan(
		&old.TokenHash, &old.UserID, &old.MachineID, &old.DeviceLabel,
		&old.CreatedAt, &old.LastUsedAt, &old.ExpiresAt, &old.RevokedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, RefreshToken{}, ErrInvalidToken
		}
		return User{}, RefreshToken{}, s.wrapErr("lookup refresh token", err)
	}

	ts := now.UTC()
	if old.RevokedAt != nil || !old.ExpiresAt.After(ts) {
		return User{}, RefreshToken{}, ErrInvalidToken
	}
	if old.MachineID != "" && old.MachineID != machineID {
		return User{}, RefreshToken{}, ErrInvalidToken
	}

	u, err := scanUser(tx.QueryRow(ctx,
		`SELECT `+userSelectColumns+` FROM auth.users WHERE id = $1::uuid FOR SHARE`,
		old.UserID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, RefreshToken{}, ErrInvalidToken
		}
		return User{}, RefreshToken{}, s.wrapErr("lookup user for refresh", err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE auth.refresh_tokens SET revoked_at = $1, last_used_at = $1 WHERE token_hash = $2`,
		ts, oldTokenHash,
	); err != nil {
		return User{}, RefreshToken{}, s.wrapErr("revoke previous refresh token", err)
	}

	if u.Disabled {
		if err := tx.Commit(ctx); err != nil {
			return User{}, RefreshToken{}, s.wrapErr("commit disabled token revocation", err)
		}
		return User{}, RefreshToken{}, ErrAccountDisabled
	}

	effectiveMachine := old.MachineID
	if effectiveMachine == "" {
		effectiveMachine = machineID
	}
	next := RefreshToken{
		TokenHash:   newTokenHash,
		UserID:      old.UserID,
		MachineID:   effectiveMachine,
		DeviceLabel: old.DeviceLabel,
		CreatedAt:   ts,
		LastUsedAt:  ts,
		ExpiresAt:   newExpiresAt.UTC(),
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO auth.refresh_tokens (token_hash, user_id, machine_id, device_label, created_at, last_used_at, expires_at, revoked_at)
		 VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, NULL)`,
		next.TokenHash, next.UserID, next.MachineID, next.DeviceLabel,
		next.CreatedAt, next.LastUsedAt, next.ExpiresAt,
	); err != nil {
		return User{}, RefreshToken{}, s.wrapErr("insert rotated refresh token", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, RefreshToken{}, s.wrapErr("commit refresh token rotation", err)
	}
	return u, next, nil
}

func (s *PGStore) RevokeRefreshToken(ctx context.Context, tokenHash string, now time.Time) (string, bool, error) {
	var userID string
	err := s.pool.QueryRow(ctx,
		`UPDATE auth.refresh_tokens SET revoked_at = $1 WHERE token_hash = $2 AND revoked_at IS NULL RETURNING user_id::text`,
		now.UTC(), tokenHash,
	).Scan(&userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, s.wrapErr("revoke refresh token", err)
	}
	return userID, true, nil
}

func (s *PGStore) RevokeAllUserRefreshTokens(ctx context.Context, userID string, now time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE auth.refresh_tokens SET revoked_at = $1 WHERE user_id = $2::uuid AND revoked_at IS NULL`,
		now.UTC(), userID,
	)
	return s.wrapErr("revoke all user refresh tokens", err)
}

func (s *PGStore) CreatePasswordReset(ctx context.Context, reset PasswordReset) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.wrapErr("begin create password reset", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`UPDATE auth.password_resets SET used_at = $1 WHERE user_id = $2::uuid AND used_at IS NULL`,
		reset.CreatedAt.UTC(), reset.UserID,
	); err != nil {
		return s.wrapErr("invalidate previous password resets", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO auth.password_resets (id, user_id, code_hash, attempts, created_at, expires_at, used_at)
		 VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, NULL)`,
		reset.ID, reset.UserID, reset.CodeHash, reset.Attempts, reset.CreatedAt.UTC(), reset.ExpiresAt.UTC(),
	); err != nil {
		return s.wrapErr("insert password reset", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return s.wrapErr("commit password reset", err)
	}
	return nil
}

func (s *PGStore) ClaimPasswordResetAttempt(ctx context.Context, userID string, now time.Time) (PasswordReset, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PasswordReset{}, s.wrapErr("begin claim password reset attempt", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var r PasswordReset
	err = tx.QueryRow(ctx,
		`SELECT id::text, user_id::text, code_hash, attempts, created_at, expires_at, used_at
		 FROM auth.password_resets
		 WHERE user_id = $1::uuid AND used_at IS NULL AND expires_at > $2 AND attempts < $3
		 ORDER BY created_at DESC
		 LIMIT 1
		 FOR UPDATE`,
		userID, now.UTC(), MaxResetAttempts,
	).Scan(&r.ID, &r.UserID, &r.CodeHash, &r.Attempts, &r.CreatedAt, &r.ExpiresAt, &r.UsedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PasswordReset{}, ErrNotFound
		}
		return PasswordReset{}, s.wrapErr("lock active password reset", err)
	}

	if err := tx.QueryRow(ctx,
		`UPDATE auth.password_resets SET attempts = attempts + 1 WHERE id = $1::uuid RETURNING attempts`,
		r.ID,
	).Scan(&r.Attempts); err != nil {
		return PasswordReset{}, s.wrapErr("claim password reset attempt", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return PasswordReset{}, s.wrapErr("commit password reset attempt claim", err)
	}
	return r, nil
}

func (s *PGStore) CompletePasswordReset(ctx context.Context, resetID, userID, newPasswordHash string, newToken RefreshToken, now time.Time) (User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, s.wrapErr("begin complete password reset", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		attempts  int
		expiresAt time.Time
		usedAt    *time.Time
	)
	err = tx.QueryRow(ctx,
		`SELECT attempts, expires_at, used_at
		 FROM auth.password_resets
		 WHERE id = $1::uuid AND user_id = $2::uuid
		 FOR UPDATE`,
		resetID, userID,
	).Scan(&attempts, &expiresAt, &usedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrResetCodeInvalid
		}
		return User{}, s.wrapErr("lock password reset row", err)
	}
	ts := now.UTC()
	if usedAt != nil || !expiresAt.After(ts) || attempts > MaxResetAttempts {
		return User{}, ErrResetCodeInvalid
	}

	u, err := scanUser(tx.QueryRow(ctx,
		`SELECT `+userSelectColumns+` FROM auth.users WHERE id = $1::uuid FOR UPDATE`,
		userID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, s.wrapErr("lock user for password reset", err)
	}
	if u.Disabled {
		return User{}, ErrAccountDisabled
	}

	if _, err := tx.Exec(ctx,
		`UPDATE auth.password_resets SET used_at = $1 WHERE id = $2::uuid`,
		ts, resetID,
	); err != nil {
		return User{}, s.wrapErr("mark password reset used", err)
	}

	updated, err := scanUser(tx.QueryRow(ctx,
		`UPDATE auth.users
		 SET password_hash = $1, email_verified = TRUE, updated_at = $2, last_login_at = $2
		 WHERE id = $3::uuid
		 RETURNING `+userSelectColumns,
		newPasswordHash, ts, userID,
	))
	if err != nil {
		return User{}, s.wrapErr("update user password", err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE auth.refresh_tokens SET revoked_at = $1 WHERE user_id = $2::uuid AND revoked_at IS NULL`,
		ts, userID,
	); err != nil {
		return User{}, s.wrapErr("revoke prior refresh tokens", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO auth.refresh_tokens (token_hash, user_id, machine_id, device_label, created_at, last_used_at, expires_at, revoked_at)
		 VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, NULL)`,
		newToken.TokenHash, newToken.UserID, newToken.MachineID, newToken.DeviceLabel,
		newToken.CreatedAt.UTC(), newToken.LastUsedAt.UTC(), newToken.ExpiresAt.UTC(),
	); err != nil {
		return User{}, s.wrapErr("issue post-reset refresh token", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, s.wrapErr("commit password reset", err)
	}
	return updated, nil
}

func (s *PGStore) PruneExpired(ctx context.Context, now time.Time) (int64, error) {
	ts := now.UTC()
	revokedCutoff := ts.Add(-RevokedTokenRetainAge)
	usedResetCutoff := ts.Add(-UsedResetRetainAge)

	tag1, err := s.pool.Exec(ctx,
		`DELETE FROM auth.refresh_tokens WHERE expires_at <= $1 OR (revoked_at IS NOT NULL AND revoked_at < $2)`,
		ts, revokedCutoff,
	)
	if err != nil {
		return 0, s.wrapErr("prune expired refresh tokens", err)
	}
	tag2, err := s.pool.Exec(ctx,
		`DELETE FROM auth.password_resets WHERE expires_at <= $1 OR (used_at IS NOT NULL AND used_at < $2)`,
		ts, usedResetCutoff,
	)
	if err != nil {
		return tag1.RowsAffected(), s.wrapErr("prune expired password resets", err)
	}
	return tag1.RowsAffected() + tag2.RowsAffected(), nil
}

func (s *PGStore) RecordAudit(ctx context.Context, evt AuditEvent) error {
	var actor any
	if strings.TrimSpace(evt.ActorUserID) != "" {
		actor = strings.TrimSpace(evt.ActorUserID)
	}
	var target any
	if strings.TrimSpace(evt.TargetUserID) != "" {
		target = strings.TrimSpace(evt.TargetUserID)
	}
	detailJSON := []byte("{}")
	if len(evt.Detail) > 0 {
		if b, err := json.Marshal(evt.Detail); err == nil {
			detailJSON = b
		}
	}
	occurred := evt.OccurredAt.UTC()
	if occurred.IsZero() {
		occurred = time.Now().UTC()
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO auth.audit_log (occurred_at, actor_user_id, target_user_id, action, detail)
		 VALUES ($1, $2::uuid, $3::uuid, $4, $5::jsonb)`,
		occurred, actor, target, evt.Action, detailJSON,
	)
	if err != nil {
		return fmt.Errorf("record auth audit log: %w", s.wrapErr("insert audit_log", err))
	}
	return nil
}

func (s *PGStore) Close() error {
	if s == nil || s.pool == nil {
		return nil
	}
	s.pool.Close()
	return nil
}
