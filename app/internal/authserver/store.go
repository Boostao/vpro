package authserver

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"
)

const (
	RoleViewer            = "viewer"
	RoleContributor       = "contributor"
	RoleRegionalEcologist = "regional_ecologist"
	RoleCustodian         = "custodian"

	MaxListUsersLimit        = 500
	MaxAdminSearchQueryRunes = 200
	RevokedTokenRetainAge    = 7 * 24 * time.Hour
	UsedResetRetainAge       = 24 * time.Hour
	DefaultCleanupInterval   = 1 * time.Hour
)

var (
	ErrNotFound           = errors.New("record not found")
	ErrEmailExists        = errors.New("email already exists")
	ErrInvalidToken       = errors.New("invalid or expired refresh token")
	ErrAccountDisabled    = errors.New("account is disabled")
	ErrLastCustodian      = errors.New("cannot remove or disable the last active custodian")
	ErrResetCodeInvalid   = errors.New("invalid or expired password reset code")
	ErrResetCodeExhausted = errors.New("password reset code has exceeded maximum attempts")
)

// IsValidStoredRole reports whether role is valid in the auth.users schema.
func IsValidStoredRole(role string) bool {
	switch role {
	case RoleViewer, RoleContributor, RoleRegionalEcologist, RoleCustodian:
		return true
	default:
		return false
	}
}

// IsValidAssignableRole reports whether role can be assigned through the admin PATCH endpoint.
func IsValidAssignableRole(role string) bool {
	switch role {
	case RoleViewer, RoleContributor, RoleCustodian:
		return true
	default:
		return false
	}
}

// NormalizeEmail trims, lowercases, and validates an email address.
func NormalizeEmail(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" || len(normalized) > 254 {
		return "", errors.New("please enter a valid email address")
	}
	for _, r := range normalized {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", errors.New("email address cannot contain whitespace or control characters")
		}
	}
	parsed, err := mail.ParseAddress(normalized)
	if err != nil || strings.ToLower(parsed.Address) != normalized {
		return "", errors.New("please enter a valid email address")
	}
	at := strings.IndexByte(normalized, '@')
	if at <= 0 || at >= len(normalized)-1 || strings.Count(normalized, "@") != 1 {
		return "", errors.New("please enter a valid email address")
	}
	domain := normalized[at+1:]
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") {
		return "", errors.New("please enter a valid email address")
	}
	return normalized, nil
}

// ParseBootstrapAdmins parses a comma-separated list of admin emails into a normalized lookup set.
func ParseBootstrapAdmins(csv string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, part := range strings.Split(csv, ",") {
		if norm, err := NormalizeEmail(part); err == nil {
			out[norm] = struct{}{}
		}
	}
	return out
}

// User represents a persisted row in auth.users.
type User struct {
	ID            string
	Email         string
	DisplayName   string
	PasswordHash  string
	Role          string
	Disabled      bool
	EmailVerified bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
	LastLoginAt   *time.Time
}

// AuthUser is the public JSON representation of an account returned by /api/auth/* endpoints.
type AuthUser struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	DisplayName   string `json:"displayName"`
	Role          string `json:"role"`
	Disabled      bool   `json:"disabled"`
	EmailVerified bool   `json:"emailVerified"`
	CreatedAt     string `json:"createdAt"`
	LastLoginAt   string `json:"lastLoginAt"`
}

// ToAuthUser converts a stored User into the wire JSON AuthUser format.
func (u User) ToAuthUser() AuthUser {
	lastLogin := ""
	if u.LastLoginAt != nil && !u.LastLoginAt.IsZero() {
		lastLogin = u.LastLoginAt.UTC().Format(time.RFC3339)
	}
	createdAt := ""
	if !u.CreatedAt.IsZero() {
		createdAt = u.CreatedAt.UTC().Format(time.RFC3339)
	}
	return AuthUser{
		ID:            u.ID,
		Email:         u.Email,
		DisplayName:   u.DisplayName,
		Role:          u.Role,
		Disabled:      u.Disabled,
		EmailVerified: u.EmailVerified,
		CreatedAt:     createdAt,
		LastLoginAt:   lastLogin,
	}
}

// RefreshToken represents a persisted row in auth.refresh_tokens.
type RefreshToken struct {
	TokenHash   string
	UserID      string
	MachineID   string
	DeviceLabel string
	CreatedAt   time.Time
	LastUsedAt  time.Time
	ExpiresAt   time.Time
	RevokedAt   *time.Time
}

// PasswordReset represents a persisted row in auth.password_resets.
type PasswordReset struct {
	ID        string
	UserID    string
	CodeHash  string
	Attempts  int
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
}

// AuditEvent represents a security/audit log entry in auth.audit_log.
type AuditEvent struct {
	OccurredAt   time.Time
	ActorUserID  string
	TargetUserID string
	Action       string
	Detail       map[string]any
}

// Store defines the atomic persistence operations required by the auth server.
type Store interface {
	CreateUser(ctx context.Context, user User) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByID(ctx context.Context, id string) (User, error)
	UpdateLastLogin(ctx context.Context, userID string, at time.Time) (User, error)
	ListUsers(ctx context.Context, query string) ([]User, error)
	UpdateUserRole(ctx context.Context, targetID, newRole string, now time.Time) (User, error)
	UpdateUserStatus(ctx context.Context, targetID string, disabled bool, now time.Time) (User, error)

	CreateRefreshToken(ctx context.Context, tok RefreshToken) error
	RotateRefreshToken(ctx context.Context, oldTokenHash, machineID, newTokenHash string, now, newExpiresAt time.Time) (User, RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, tokenHash string, now time.Time) (userID string, revoked bool, err error)
	RevokeAllUserRefreshTokens(ctx context.Context, userID string, now time.Time) error

	CreatePasswordReset(ctx context.Context, reset PasswordReset) error
	ClaimPasswordResetAttempt(ctx context.Context, userID string, now time.Time) (PasswordReset, error)
	CompletePasswordReset(ctx context.Context, resetID, userID, newPasswordHash string, newToken RefreshToken, now time.Time) (User, error)
	PruneExpired(ctx context.Context, now time.Time) (int64, error)

	RecordAudit(ctx context.Context, evt AuditEvent) error
	Close() error
}

func validatePasswordPolicy(password string) error {
	if len([]rune(password)) < MinPasswordRunes {
		return fmt.Errorf("Password must be at least %d characters long.", MinPasswordRunes)
	}
	if len(password) > MaxPasswordBytes {
		return fmt.Errorf("Password is too long (maximum %d bytes).", MaxPasswordBytes)
	}
	return nil
}
