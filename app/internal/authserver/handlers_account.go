package authserver

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

type registerRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
	MachineID   string `json:"machineId"`
	DeviceLabel string `json:"deviceLabel"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var req registerRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	email, err := NormalizeEmail(req.Email)
	if err != nil {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Please enter a valid email address.")
		return
	}
	if !s.checkRateLimit(w, r, "register", email, s.rateLimitCfg.RegisterIP, s.rateLimitCfg.RegisterEmail) {
		return
	}

	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Please enter a display name.")
		return
	}
	if len([]rune(displayName)) > maxDisplayNameRunes {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Display name is too long.")
		return
	}
	if err := validatePasswordPolicy(req.Password); err != nil {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}

	machineID := truncateRunes(strings.TrimSpace(req.MachineID), maxDeviceFieldRunes)
	deviceLabel := truncateRunes(strings.TrimSpace(req.DeviceLabel), maxDeviceFieldRunes)

	passwordHash, err := s.hasher.Hash(r.Context(), req.Password)
	if err != nil {
		if errors.Is(err, ErrHasherOverloaded) {
			writeOverloadedError(w)
			return
		}
		s.logRedacted("register hash password failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to create account right now.")
		return
	}

	role := RoleViewer
	if _, isAdmin := s.bootstrapAdmins[email]; isAdmin {
		role = RoleCustodian
	}

	now := s.nowFunc().UTC()
	lastLogin := now
	user, err := s.store.CreateUser(r.Context(), User{
		ID:            uuid.NewString(),
		Email:         email,
		DisplayName:   displayName,
		PasswordHash:  passwordHash,
		Role:          role,
		Disabled:      false,
		EmailVerified: false,
		CreatedAt:     now,
		UpdatedAt:     now,
		LastLoginAt:   &lastLogin,
	})
	if err != nil {
		if errors.Is(err, ErrEmailExists) {
			writeAuthError(w, http.StatusConflict, ErrCodeEmailExists, "An account with this email address already exists.")
			return
		}
		s.logRedacted("register create user failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to create account right now.")
		return
	}

	resp, err := s.issueSession(r.Context(), user, machineID, deviceLabel, now)
	if err != nil {
		s.logRedacted("register issue session failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to complete sign-in right now.")
		return
	}

	s.recordAuditBestEffort(r.Context(), AuditEvent{
		OccurredAt:   now,
		ActorUserID:  user.ID,
		TargetUserID: user.ID,
		Action:       "user.register",
		Detail: map[string]any{
			"role":           user.Role,
			"bootstrapAdmin": role == RoleCustodian,
			"hasMachineId":   machineID != "",
			"hasDeviceLabel": deviceLabel != "",
		},
	})

	writeAuthJSON(w, http.StatusCreated, resp)
}

type loginRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	MachineID   string `json:"machineId"`
	DeviceLabel string `json:"deviceLabel"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var req loginRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || len(email) > 254 {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Please enter a valid email address.")
		return
	}
	if req.Password == "" || len(req.Password) > MaxPasswordBytes {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Please enter your email address and password.")
		return
	}
	if !s.checkRateLimit(w, r, "login", email, s.rateLimitCfg.LoginIP, s.rateLimitCfg.LoginEmail) {
		return
	}

	user, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Equalize response timing against known accounts.
			if _, dummyErr := s.hasher.Verify(r.Context(), req.Password, s.dummyHash); errors.Is(dummyErr, ErrHasherOverloaded) {
				writeOverloadedError(w)
				return
			}
			writeAuthError(w, http.StatusUnauthorized, ErrCodeInvalidCredentials, "Invalid email address or password.")
			return
		}
		s.logRedacted("login lookup user failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to sign in right now.")
		return
	}

	ok, verifyErr := s.hasher.Verify(r.Context(), req.Password, user.PasswordHash)
	if errors.Is(verifyErr, ErrHasherOverloaded) {
		writeOverloadedError(w)
		return
	}
	if verifyErr != nil || !ok {
		writeAuthError(w, http.StatusUnauthorized, ErrCodeInvalidCredentials, "Invalid email address or password.")
		return
	}
	if user.Disabled {
		writeAuthError(w, http.StatusForbidden, ErrCodeAccountDisabled, "This account has been disabled. Contact an administrator for help.")
		return
	}

	now := s.nowFunc().UTC()
	updated, err := s.store.UpdateLastLogin(r.Context(), user.ID, now)
	if err == nil {
		user = updated
	}

	machineID := truncateRunes(strings.TrimSpace(req.MachineID), maxDeviceFieldRunes)
	deviceLabel := truncateRunes(strings.TrimSpace(req.DeviceLabel), maxDeviceFieldRunes)

	resp, err := s.issueSession(r.Context(), user, machineID, deviceLabel, now)
	if err != nil {
		s.logRedacted("login issue session failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to complete sign-in right now.")
		return
	}

	s.recordAuditBestEffort(r.Context(), AuditEvent{
		OccurredAt:   now,
		ActorUserID:  user.ID,
		TargetUserID: user.ID,
		Action:       "user.login",
		Detail: map[string]any{
			"role":           user.Role,
			"hasMachineId":   machineID != "",
			"hasDeviceLabel": deviceLabel != "",
		},
	})

	writeAuthJSON(w, http.StatusOK, resp)
}

type refreshRequest struct {
	RefreshToken string `json:"refreshToken"`
	MachineID    string `json:"machineId"`
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var req refreshRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	rawRefresh := strings.TrimSpace(req.RefreshToken)
	if rawRefresh == "" {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Refresh token is required.")
		return
	}
	machineID := truncateRunes(strings.TrimSpace(req.MachineID), maxDeviceFieldRunes)

	nextRawRefresh, err := GenerateRefreshToken()
	if err != nil {
		s.logRedacted("generate rotated refresh token failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to refresh session right now.")
		return
	}

	now := s.nowFunc().UTC()
	user, rotated, err := s.store.RotateRefreshToken(
		r.Context(),
		HashToken(rawRefresh),
		machineID,
		HashToken(nextRawRefresh),
		now,
		now.Add(RefreshTokenTTL),
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrAccountDisabled):
			writeAuthError(w, http.StatusForbidden, ErrCodeAccountDisabled, "This account has been disabled. Contact an administrator for help.")
		case errors.Is(err, ErrInvalidToken):
			writeAuthError(w, http.StatusUnauthorized, ErrCodeUnauthorized, "Session expired or revoked. Please sign in again.")
		default:
			s.logRedacted("refresh token rotation failed", err)
			writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to refresh session right now.")
		}
		return
	}

	accessToken, expiresAt, offlineExpiresAt, err := s.signer.SignAccessToken(user, rotated.MachineID, now)
	if err != nil {
		s.logRedacted("sign refreshed access token failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to refresh session right now.")
		return
	}

	writeAuthJSON(w, http.StatusOK, AuthResponse{
		AccessToken:      accessToken,
		RefreshToken:     nextRawRefresh,
		ExpiresAt:        expiresAt.UTC().Format(time.RFC3339),
		OfflineExpiresAt: offlineExpiresAt.UTC().Format(time.RFC3339),
		PublicKey:        s.signer.PublicKeyBase64(),
		Kid:              s.signer.Kid(),
		User:             user.ToAuthUser(),
	})
}

type logoutRequest struct {
	RefreshToken string `json:"refreshToken"`
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var req logoutRequest
	if r.Body != nil && r.ContentLength != 0 {
		limited := http.MaxBytesReader(w, r.Body, maxAuthRequestBodyBytes)
		dec := json.NewDecoder(limited)
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON request body.")
			return
		}
	}

	now := s.nowFunc().UTC()
	if rawRefresh := strings.TrimSpace(req.RefreshToken); rawRefresh != "" {
		userID, revoked, err := s.store.RevokeRefreshToken(r.Context(), HashToken(rawRefresh), now)
		if err != nil {
			s.logRedacted("logout revoke refresh token failed", err)
		} else if revoked {
			s.recordAuditBestEffort(r.Context(), AuditEvent{
				OccurredAt:   now,
				ActorUserID:  userID,
				TargetUserID: userID,
				Action:       "user.logout",
			})
		}
	}
	writeAuthJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeAuthError(w, http.StatusMethodNotAllowed, ErrCodeBadRequest, "Method not allowed.")
		return
	}
	user, ok := s.authenticateLiveUser(w, r)
	if !ok {
		return
	}
	writeAuthJSON(w, http.StatusOK, map[string]AuthUser{"user": user.ToAuthUser()})
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var req forgotPasswordRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	email, err := NormalizeEmail(req.Email)
	if err != nil {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Please enter a valid email address.")
		return
	}
	if !s.checkRateLimit(w, r, "forgot_password", email, s.rateLimitCfg.ForgotPasswordIP, s.rateLimitCfg.ForgotPasswordEmail) {
		return
	}

	// Never enumerate whether an email exists or is disabled:
	// always execute equivalent Argon2id work and decouple outbound mail timing from the HTTP response.
	user, lookupErr := s.store.GetUserByEmail(r.Context(), email)
	activeUser := lookupErr == nil && !user.Disabled

	code, codeErr := GenerateResetCode()
	if codeErr != nil {
		s.logRedacted("generate password reset code failed", codeErr)
	} else {
		codeHash, hashErr := s.hasher.Hash(r.Context(), code)
		if errors.Is(hashErr, ErrHasherOverloaded) {
			writeOverloadedError(w)
			return
		}
		if hashErr != nil {
			s.logRedacted("hash password reset code failed", hashErr)
		} else if activeUser {
			now := s.nowFunc().UTC()
			reset := PasswordReset{
				ID:        uuid.NewString(),
				UserID:    user.ID,
				CodeHash:  codeHash,
				Attempts:  0,
				CreatedAt: now,
				ExpiresAt: now.Add(PasswordResetTTL),
			}
			if storeErr := s.store.CreatePasswordReset(r.Context(), reset); storeErr != nil {
				s.logRedacted("store password reset failed", storeErr)
			} else {
				s.dispatchResetEmail(user.Email, user.DisplayName, code)
				s.recordAuditBestEffort(r.Context(), AuditEvent{
					OccurredAt:   now,
					ActorUserID:  user.ID,
					TargetUserID: user.ID,
					Action:       "user.forgot_password",
				})
			}
		}
	}

	writeAuthJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": forgotPasswordGenericMessage,
	})
}

type resetPasswordRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	NewPassword string `json:"newPassword"`
	MachineID   string `json:"machineId"`
	DeviceLabel string `json:"deviceLabel"`
}

func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var req resetPasswordRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	email, err := NormalizeEmail(req.Email)
	if err != nil {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Please enter a valid email address.")
		return
	}
	code := NormalizeResetCode(req.Code)
	if code == "" {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Please enter the reset code sent to your email.")
		return
	}
	if err := validatePasswordPolicy(req.NewPassword); err != nil {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, err.Error())
		return
	}
	if !s.checkRateLimit(w, r, "reset_password", email, s.rateLimitCfg.ResetPasswordIP, s.rateLimitCfg.ResetPasswordEmail) {
		return
	}

	now := s.nowFunc().UTC()
	user, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			if _, dummyErr := s.hasher.Verify(r.Context(), code, s.dummyHash); errors.Is(dummyErr, ErrHasherOverloaded) {
				writeOverloadedError(w)
				return
			}
			writeAuthError(w, http.StatusBadRequest, ErrCodeInvalidCode, "Invalid or expired reset code.")
			return
		}
		s.logRedacted("reset password lookup user failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to reset password right now.")
		return
	}
	// Do not enumerate disabled accounts prior to reset-code verification.
	if user.Disabled {
		if _, dummyErr := s.hasher.Verify(r.Context(), code, s.dummyHash); errors.Is(dummyErr, ErrHasherOverloaded) {
			writeOverloadedError(w)
			return
		}
		writeAuthError(w, http.StatusBadRequest, ErrCodeInvalidCode, "Invalid or expired reset code.")
		return
	}

	// Atomically claim and increment an attempt slot BEFORE running Argon2id Verify
	// so concurrent guesses cannot race past MaxResetAttempts.
	reset, err := s.store.ClaimPasswordResetAttempt(r.Context(), user.ID, now)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			if _, dummyErr := s.hasher.Verify(r.Context(), code, s.dummyHash); errors.Is(dummyErr, ErrHasherOverloaded) {
				writeOverloadedError(w)
				return
			}
			writeAuthError(w, http.StatusBadRequest, ErrCodeInvalidCode, "Invalid or expired reset code.")
			return
		}
		s.logRedacted("reset password claim active reset failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to reset password right now.")
		return
	}

	match, verifyErr := s.hasher.Verify(r.Context(), code, reset.CodeHash)
	if errors.Is(verifyErr, ErrHasherOverloaded) {
		writeOverloadedError(w)
		return
	}
	if verifyErr != nil || !match {
		writeAuthError(w, http.StatusBadRequest, ErrCodeInvalidCode, "Invalid or expired reset code.")
		return
	}

	newPasswordHash, err := s.hasher.Hash(r.Context(), req.NewPassword)
	if err != nil {
		if errors.Is(err, ErrHasherOverloaded) {
			writeOverloadedError(w)
			return
		}
		s.logRedacted("reset password hash failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to reset password right now.")
		return
	}

	rawRefresh, err := GenerateRefreshToken()
	if err != nil {
		s.logRedacted("reset password generate refresh token failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to reset password right now.")
		return
	}

	machineID := truncateRunes(strings.TrimSpace(req.MachineID), maxDeviceFieldRunes)
	deviceLabel := truncateRunes(strings.TrimSpace(req.DeviceLabel), maxDeviceFieldRunes)
	newTok := RefreshToken{
		TokenHash:   HashToken(rawRefresh),
		UserID:      user.ID,
		MachineID:   machineID,
		DeviceLabel: deviceLabel,
		CreatedAt:   now,
		LastUsedAt:  now,
		ExpiresAt:   now.Add(RefreshTokenTTL),
	}

	updatedUser, err := s.store.CompletePasswordReset(r.Context(), reset.ID, user.ID, newPasswordHash, newTok, now)
	if err != nil {
		switch {
		case errors.Is(err, ErrResetCodeInvalid), errors.Is(err, ErrResetCodeExhausted):
			writeAuthError(w, http.StatusBadRequest, ErrCodeInvalidCode, "Invalid or expired reset code.")
		case errors.Is(err, ErrAccountDisabled):
			writeAuthError(w, http.StatusForbidden, ErrCodeAccountDisabled, "This account has been disabled. Contact an administrator for help.")
		default:
			s.logRedacted("complete password reset failed", err)
			writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to reset password right now.")
		}
		return
	}

	accessToken, expiresAt, offlineExpiresAt, err := s.signer.SignAccessToken(updatedUser, machineID, now)
	if err != nil {
		s.logRedacted("sign post-reset access token failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to complete sign-in right now.")
		return
	}

	s.recordAuditBestEffort(r.Context(), AuditEvent{
		OccurredAt:   now,
		ActorUserID:  updatedUser.ID,
		TargetUserID: updatedUser.ID,
		Action:       "user.reset_password",
	})

	writeAuthJSON(w, http.StatusOK, AuthResponse{
		AccessToken:      accessToken,
		RefreshToken:     rawRefresh,
		ExpiresAt:        expiresAt.UTC().Format(time.RFC3339),
		OfflineExpiresAt: offlineExpiresAt.UTC().Format(time.RFC3339),
		PublicKey:        s.signer.PublicKeyBase64(),
		Kid:              s.signer.Kid(),
		User:             updatedUser.ToAuthUser(),
	})
}
