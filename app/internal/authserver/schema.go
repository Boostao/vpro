package authserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const applySchemaTimeout = 30 * time.Second

// SchemaStatements returns the ordered, idempotent PostgreSQL DDL statements
// that bootstrap the auth schema and its tables and indexes.
func SchemaStatements() []string {
	return []string{
		`CREATE SCHEMA IF NOT EXISTS auth`,
		`CREATE TABLE IF NOT EXISTS auth.users (
			id UUID PRIMARY KEY,
			email TEXT NOT NULL UNIQUE CHECK (email = lower(btrim(email)) AND email <> ''),
			display_name TEXT NOT NULL DEFAULT '',
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'viewer' CHECK (role IN ('viewer', 'contributor', 'regional_ecologist', 'custodian')),
			disabled BOOLEAN NOT NULL DEFAULT FALSE,
			email_verified BOOLEAN NOT NULL DEFAULT FALSE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			last_login_at TIMESTAMPTZ
		)`,
		`CREATE TABLE IF NOT EXISTS auth.refresh_tokens (
			token_hash TEXT PRIMARY KEY,
			user_id UUID NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
			machine_id TEXT NOT NULL DEFAULT '',
			device_label TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			last_used_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			expires_at TIMESTAMPTZ NOT NULL,
			revoked_at TIMESTAMPTZ
		)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_refresh_tokens_user_id ON auth.refresh_tokens (user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_refresh_tokens_user_active ON auth.refresh_tokens (user_id) WHERE revoked_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_auth_refresh_tokens_expires_at ON auth.refresh_tokens (expires_at)`,
		`CREATE TABLE IF NOT EXISTS auth.password_resets (
			id UUID PRIMARY KEY,
			user_id UUID NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
			code_hash TEXT NOT NULL,
			attempts INT NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			expires_at TIMESTAMPTZ NOT NULL,
			used_at TIMESTAMPTZ
		)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_password_resets_user_created ON auth.password_resets (user_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_password_resets_expires_at ON auth.password_resets (expires_at)`,
		`CREATE TABLE IF NOT EXISTS auth.audit_log (
			id BIGSERIAL PRIMARY KEY,
			occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			actor_user_id UUID,
			target_user_id UUID,
			action TEXT NOT NULL,
			detail JSONB NOT NULL DEFAULT '{}'::jsonb
		)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_audit_log_occurred_at ON auth.audit_log (occurred_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_audit_log_target_user_id ON auth.audit_log (target_user_id)`,
	}
}

// SchemaDDL returns the full idempotent DDL script as a single string.
func SchemaDDL() string {
	stmts := SchemaStatements()
	return strings.Join(stmts, ";\n") + ";\n"
}

// ApplySchema executes the idempotent auth schema DDL against pool inside a transaction
// bounded by applySchemaTimeout.
func ApplySchema(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return fmt.Errorf("apply auth schema: nil PostgreSQL pool")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	schemaCtx, cancel := context.WithTimeout(ctx, applySchemaTimeout)
	defer cancel()

	tx, err := pool.Begin(schemaCtx)
	if err != nil {
		return fmt.Errorf("begin auth schema transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(schemaCtx)
	}()

	for i, stmt := range SchemaStatements() {
		if _, err := tx.Exec(schemaCtx, stmt); err != nil {
			return fmt.Errorf("apply auth schema statement %d: %w", i+1, err)
		}
	}
	if err := tx.Commit(schemaCtx); err != nil {
		return fmt.Errorf("commit auth schema transaction: %w", err)
	}
	return nil
}
