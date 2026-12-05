package authserver

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeAuthError(w, http.StatusMethodNotAllowed, ErrCodeBadRequest, "Method not allowed.")
		return
	}
	if _, ok := s.authenticateLiveCustodian(w, r); !ok {
		return
	}

	q := truncateRunes(strings.TrimSpace(r.URL.Query().Get("q")), MaxAdminSearchQueryRunes)
	users, err := s.store.ListUsers(r.Context(), q)
	if err != nil {
		s.logRedacted("admin list users failed", err)
		writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to load users right now.")
		return
	}
	out := make([]AuthUser, 0, len(users))
	for _, u := range users {
		out = append(out, u.ToAuthUser())
	}
	writeAuthJSON(w, http.StatusOK, map[string][]AuthUser{"users": out})
}

func (s *Server) handleAdminUserMutation(w http.ResponseWriter, r *http.Request, tail string) {
	parts := strings.Split(tail, "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
		writeAuthError(w, http.StatusNotFound, ErrCodeBadRequest, "Endpoint not found.")
		return
	}
	targetID := strings.TrimSpace(parts[0])
	action := parts[1]

	if action != "role" && action != "status" {
		writeAuthError(w, http.StatusNotFound, ErrCodeBadRequest, "Endpoint not found.")
		return
	}
	if !requireMethod(w, r, http.MethodPatch) {
		return
	}
	actor, ok := s.authenticateLiveCustodian(w, r)
	if !ok {
		return
	}
	parsedID, err := uuid.Parse(targetID)
	if err != nil {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid user ID.")
		return
	}
	targetID = parsedID.String()

	switch action {
	case "role":
		s.handleAdminUpdateRole(w, r, actor, targetID)
	case "status":
		s.handleAdminUpdateStatus(w, r, actor, targetID)
	}
}

type updateRoleRequest struct {
	Role string `json:"role"`
}

func (s *Server) handleAdminUpdateRole(w http.ResponseWriter, r *http.Request, actor User, targetID string) {
	var req updateRoleRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	newRole := strings.ToLower(strings.TrimSpace(req.Role))
	if !IsValidAssignableRole(newRole) {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Role must be viewer, contributor, or custodian.")
		return
	}
	if strings.EqualFold(targetID, actor.ID) && newRole != RoleCustodian {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "You cannot remove your own custodian role.")
		return
	}

	now := s.nowFunc().UTC()
	updated, err := s.store.UpdateUserRole(r.Context(), targetID, newRole, now)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			writeAuthError(w, http.StatusNotFound, ErrCodeBadRequest, "User not found.")
		case errors.Is(err, ErrLastCustodian):
			writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Cannot demote the last active custodian.")
		default:
			s.logRedacted("admin update role failed", err)
			writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to update user role right now.")
		}
		return
	}

	s.recordAuditBestEffort(r.Context(), AuditEvent{
		OccurredAt:   now,
		ActorUserID:  actor.ID,
		TargetUserID: updated.ID,
		Action:       "admin.update_role",
		Detail: map[string]any{
			"role": updated.Role,
		},
	})

	writeAuthJSON(w, http.StatusOK, map[string]AuthUser{"user": updated.ToAuthUser()})
}

type updateStatusRequest struct {
	Disabled *bool `json:"disabled"`
}

func (s *Server) handleAdminUpdateStatus(w http.ResponseWriter, r *http.Request, actor User, targetID string) {
	var req updateStatusRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if req.Disabled == nil {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Field \"disabled\" is required.")
		return
	}
	disabled := *req.Disabled
	if strings.EqualFold(targetID, actor.ID) && disabled {
		writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "You cannot disable your own account.")
		return
	}

	now := s.nowFunc().UTC()
	updated, err := s.store.UpdateUserStatus(r.Context(), targetID, disabled, now)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			writeAuthError(w, http.StatusNotFound, ErrCodeBadRequest, "User not found.")
		case errors.Is(err, ErrLastCustodian):
			writeAuthError(w, http.StatusBadRequest, ErrCodeBadRequest, "Cannot disable the last active custodian.")
		default:
			s.logRedacted("admin update status failed", err)
			writeAuthError(w, http.StatusInternalServerError, ErrCodeBadRequest, "Unable to update account status right now.")
		}
		return
	}

	s.recordAuditBestEffort(r.Context(), AuditEvent{
		OccurredAt:   now,
		ActorUserID:  actor.ID,
		TargetUserID: updated.ID,
		Action:       "admin.update_status",
		Detail: map[string]any{
			"disabled": updated.Disabled,
		},
	})

	writeAuthJSON(w, http.StatusOK, map[string]AuthUser{"user": updated.ToAuthUser()})
}
