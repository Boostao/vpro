package authserver

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryStore is a thread-safe in-memory Store implementation for hermetic unit
// tests and local server testing without a live PostgreSQL instance.
type MemoryStore struct {
	mu      sync.Mutex
	users   map[string]User
	byEmail map[string]string
	tokens  map[string]RefreshToken
	resets  map[string]PasswordReset
	audits  []AuditEvent
}

// NewMemoryStore constructs an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:   make(map[string]User),
		byEmail: make(map[string]string),
		tokens:  make(map[string]RefreshToken),
		resets:  make(map[string]PasswordReset),
	}
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	cp := t.UTC()
	return &cp
}

func cloneUser(u User) User {
	u.LastLoginAt = cloneTimePtr(u.LastLoginAt)
	return u
}

func cloneRefreshToken(t RefreshToken) RefreshToken {
	t.RevokedAt = cloneTimePtr(t.RevokedAt)
	return t
}

func clonePasswordReset(r PasswordReset) PasswordReset {
	r.UsedAt = cloneTimePtr(r.UsedAt)
	return r
}

func (s *MemoryStore) CreateUser(_ context.Context, user User) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	email := strings.ToLower(strings.TrimSpace(user.Email))
	if _, exists := s.byEmail[email]; exists {
		return User{}, ErrEmailExists
	}
	user.Email = email
	if user.Role == "" {
		user.Role = RoleViewer
	}
	cp := cloneUser(user)
	s.users[cp.ID] = cp
	s.byEmail[email] = cp.ID
	return cloneUser(cp), nil
}

func (s *MemoryStore) GetUserByEmail(_ context.Context, email string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, ok := s.byEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return User{}, ErrNotFound
	}
	u, ok := s.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return cloneUser(u), nil
}

func (s *MemoryStore) GetUserByID(_ context.Context, id string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return cloneUser(u), nil
}

func (s *MemoryStore) UpdateLastLogin(_ context.Context, userID string, at time.Time) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.users[userID]
	if !ok {
		return User{}, ErrNotFound
	}
	ts := at.UTC()
	u.LastLoginAt = &ts
	u.UpdatedAt = ts
	s.users[userID] = u
	return cloneUser(u), nil
}

func (s *MemoryStore) ListUsers(_ context.Context, query string) ([]User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]User, 0, len(s.users))
	for _, u := range s.users {
		if q != "" {
			if !strings.Contains(strings.ToLower(u.Email), q) &&
				!strings.Contains(strings.ToLower(u.DisplayName), q) {
				continue
			}
		}
		out = append(out, cloneUser(u))
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].Email < out[j].Email
	})
	if len(out) > MaxListUsersLimit {
		out = out[:MaxListUsersLimit]
	}
	return out, nil
}

func (s *MemoryStore) activeCustodianCountLocked() int {
	count := 0
	for _, u := range s.users {
		if u.Role == RoleCustodian && !u.Disabled {
			count++
		}
	}
	return count
}

func (s *MemoryStore) UpdateUserRole(_ context.Context, targetID, newRole string, now time.Time) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.users[targetID]
	if !ok {
		return User{}, ErrNotFound
	}
	if u.Role == RoleCustodian && !u.Disabled && newRole != RoleCustodian {
		if s.activeCustodianCountLocked() <= 1 {
			return User{}, ErrLastCustodian
		}
	}
	u.Role = newRole
	u.UpdatedAt = now.UTC()
	s.users[targetID] = u
	return cloneUser(u), nil
}

func (s *MemoryStore) UpdateUserStatus(_ context.Context, targetID string, disabled bool, now time.Time) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.users[targetID]
	if !ok {
		return User{}, ErrNotFound
	}
	if disabled && u.Role == RoleCustodian && !u.Disabled {
		if s.activeCustodianCountLocked() <= 1 {
			return User{}, ErrLastCustodian
		}
	}
	ts := now.UTC()
	u.Disabled = disabled
	u.UpdatedAt = ts
	s.users[targetID] = u

	if disabled {
		for h, tok := range s.tokens {
			if tok.UserID == targetID && tok.RevokedAt == nil {
				rev := ts
				tok.RevokedAt = &rev
				s.tokens[h] = tok
			}
		}
	}
	return cloneUser(u), nil
}

func (s *MemoryStore) CreateRefreshToken(_ context.Context, tok RefreshToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.tokens[tok.TokenHash] = cloneRefreshToken(tok)
	return nil
}

func (s *MemoryStore) RotateRefreshToken(_ context.Context, oldTokenHash, machineID, newTokenHash string, now, newExpiresAt time.Time) (User, RefreshToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ts := now.UTC()
	old, ok := s.tokens[oldTokenHash]
	if !ok {
		return User{}, RefreshToken{}, ErrInvalidToken
	}
	if old.RevokedAt != nil || !old.ExpiresAt.After(ts) {
		return User{}, RefreshToken{}, ErrInvalidToken
	}
	if old.MachineID != "" && old.MachineID != machineID {
		return User{}, RefreshToken{}, ErrInvalidToken
	}
	u, ok := s.users[old.UserID]
	if !ok {
		return User{}, RefreshToken{}, ErrInvalidToken
	}
	if u.Disabled {
		rev := ts
		old.RevokedAt = &rev
		old.LastUsedAt = ts
		s.tokens[oldTokenHash] = old
		return User{}, RefreshToken{}, ErrAccountDisabled
	}

	rev := ts
	old.RevokedAt = &rev
	old.LastUsedAt = ts
	s.tokens[oldTokenHash] = old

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
	s.tokens[newTokenHash] = cloneRefreshToken(next)
	return cloneUser(u), cloneRefreshToken(next), nil
}

func (s *MemoryStore) RevokeRefreshToken(_ context.Context, tokenHash string, now time.Time) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tok, ok := s.tokens[tokenHash]
	if !ok || tok.RevokedAt != nil {
		return "", false, nil
	}
	ts := now.UTC()
	tok.RevokedAt = &ts
	s.tokens[tokenHash] = tok
	return tok.UserID, true, nil
}

func (s *MemoryStore) RevokeAllUserRefreshTokens(_ context.Context, userID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ts := now.UTC()
	for h, tok := range s.tokens {
		if tok.UserID == userID && tok.RevokedAt == nil {
			rev := ts
			tok.RevokedAt = &rev
			s.tokens[h] = tok
		}
	}
	return nil
}

func (s *MemoryStore) CreatePasswordReset(_ context.Context, reset PasswordReset) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Close out any prior unused resets for this user so only the latest code is active.
	for id, existing := range s.resets {
		if existing.UserID == reset.UserID && existing.UsedAt == nil {
			used := reset.CreatedAt.UTC()
			existing.UsedAt = &used
			s.resets[id] = existing
		}
	}
	s.resets[reset.ID] = clonePasswordReset(reset)
	return nil
}

func (s *MemoryStore) ClaimPasswordResetAttempt(_ context.Context, userID string, now time.Time) (PasswordReset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ts := now.UTC()
	var latestID string
	var latestCreated time.Time
	found := false
	for id, r := range s.resets {
		if r.UserID != userID || r.UsedAt != nil || !r.ExpiresAt.After(ts) || r.Attempts >= MaxResetAttempts {
			continue
		}
		if !found || r.CreatedAt.After(latestCreated) {
			latestID = id
			latestCreated = r.CreatedAt
			found = true
		}
	}
	if !found {
		return PasswordReset{}, ErrNotFound
	}
	r := s.resets[latestID]
	r.Attempts++
	s.resets[latestID] = r
	return clonePasswordReset(r), nil
}

func (s *MemoryStore) CompletePasswordReset(_ context.Context, resetID, userID, newPasswordHash string, newToken RefreshToken, now time.Time) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ts := now.UTC()
	r, ok := s.resets[resetID]
	if !ok || r.UserID != userID || r.UsedAt != nil || !r.ExpiresAt.After(ts) || r.Attempts > MaxResetAttempts {
		return User{}, ErrResetCodeInvalid
	}
	u, ok := s.users[userID]
	if !ok {
		return User{}, ErrNotFound
	}
	if u.Disabled {
		return User{}, ErrAccountDisabled
	}

	used := ts
	r.UsedAt = &used
	s.resets[resetID] = r

	u.PasswordHash = newPasswordHash
	u.EmailVerified = true
	u.UpdatedAt = ts
	lastLogin := ts
	u.LastLoginAt = &lastLogin
	s.users[userID] = u

	for h, tok := range s.tokens {
		if tok.UserID == userID && tok.RevokedAt == nil {
			rev := ts
			tok.RevokedAt = &rev
			s.tokens[h] = tok
		}
	}
	s.tokens[newToken.TokenHash] = cloneRefreshToken(newToken)
	return cloneUser(u), nil
}

func (s *MemoryStore) PruneExpired(_ context.Context, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ts := now.UTC()
	revokedCutoff := ts.Add(-RevokedTokenRetainAge)
	usedResetCutoff := ts.Add(-UsedResetRetainAge)
	var pruned int64

	for h, tok := range s.tokens {
		if !tok.ExpiresAt.After(ts) || (tok.RevokedAt != nil && tok.RevokedAt.Before(revokedCutoff)) {
			delete(s.tokens, h)
			pruned++
		}
	}
	for id, r := range s.resets {
		if !r.ExpiresAt.After(ts) || (r.UsedAt != nil && r.UsedAt.Before(usedResetCutoff)) {
			delete(s.resets, id)
			pruned++
		}
	}
	return pruned, nil
}

func (s *MemoryStore) RecordAudit(_ context.Context, evt AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cp := evt
	if evt.Detail != nil {
		cp.Detail = make(map[string]any, len(evt.Detail))
		for k, v := range evt.Detail {
			cp.Detail[k] = v
		}
	}
	s.audits = append(s.audits, cp)
	return nil
}

// AuditEvents returns a copy of all recorded audit events (test helper).
func (s *MemoryStore) AuditEvents() []AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]AuditEvent, len(s.audits))
	copy(out, s.audits)
	return out
}

// ActiveRefreshTokenCount returns the number of non-revoked refresh tokens for userID (test helper).
func (s *MemoryStore) ActiveRefreshTokenCount(userID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	n := 0
	for _, tok := range s.tokens {
		if tok.UserID == userID && tok.RevokedAt == nil {
			n++
		}
	}
	return n
}

func (s *MemoryStore) Close() error { return nil }
