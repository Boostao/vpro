// Package authserver implements the central VPro Account authentication server,
// PostgreSQL auth schema bootstrap, Argon2id password hashing with bounded
// concurrency, Ed25519 (EdDSA) JWT signing and verification, pluggable password
// reset mailers, bounded rate limiting, and /api/auth/* HTTP handlers for
// vpro-web.
package authserver
