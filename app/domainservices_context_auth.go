package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"

	authpkg "github.com/boostao/vpro/app/internal/auth"
	lifecyclepkg "github.com/boostao/vpro/app/internal/lifecycle"
	sqlutilpkg "github.com/boostao/vpro/app/internal/sqlutil"
	vprocorepkg "github.com/boostao/vpro/app/internal/vprocore"
)

type contextAuthHolder struct {
	manager *authpkg.Manager
}

var (
	fallbackAuthMu       sync.Mutex
	fallbackAuthManagers = make(map[string]*authpkg.Manager)
)

func editLockSnapshotFromSummary(summary authpkg.SessionSummary) vprocorepkg.EditLockSnapshot {
	return vprocorepkg.EditLockSnapshot{
		SignedIn:             summary.SignedIn,
		UserID:               summary.UserID,
		DisplayName:          summary.DisplayName,
		Role:                 summary.Role,
		IdentityProvider:     summary.IdentityProvider,
		OIDCConfigured:       summary.OIDCConfigured,
		DevFallbackAvailable: summary.DevFallbackAvailable,
	}
}

func newDesktopAuthManager(configDir string) *authpkg.Manager {
	info := lifecyclepkg.CurrentBuildInfo()
	return authpkg.NewManager(
		configDir,
		os.LookupEnv,
		authpkg.WithAppVersion(info.AppVersion),
		authpkg.WithDevMode(info.BuildMode == lifecyclepkg.BuildModeDev),
	)
}

func (s *ContextService) authManager() (*authpkg.Manager, *vprocorepkg.ContextService, error) {
	if s == nil {
		return nil, nil, errors.New("project context is unavailable")
	}
	if s.core != nil {
		core := s.core
		holder := vprocorepkg.ContextState(core, func() *contextAuthHolder {
			cfgDir := ""
			if core.Projects != nil {
				cfgDir = core.Projects.Config
			}
			mgr := newDesktopAuthManager(cfgDir)
			vprocorepkg.SetContextEditLockProvider(core, true, func() vprocorepkg.EditLockSnapshot {
				return editLockSnapshotFromSummary(mgr.CachedSessionSummary())
			})
			return &contextAuthHolder{manager: mgr}
		})
		return holder.manager, core, nil
	}

	cfgDir, err := sqlutilpkg.UserConfigDir()
	if err != nil {
		return nil, nil, err
	}
	fallbackAuthMu.Lock()
	defer fallbackAuthMu.Unlock()
	mgr, ok := fallbackAuthManagers[cfgDir]
	if !ok {
		mgr = newDesktopAuthManager(cfgDir)
		fallbackAuthManagers[cfgDir] = mgr
	}
	return mgr, nil, nil
}

func syncAuthActorToPlots(core *vprocorepkg.ContextService, summary authpkg.SessionSummary) {
	if core == nil || core.Plots == nil || !summary.SignedIn {
		return
	}
	actor := strings.TrimSpace(summary.DisplayName)
	if actor == "" {
		actor = strings.TrimSpace(summary.UserID)
	}
	if actor == "" {
		return
	}
	core.Plots.Mu.Lock()
	core.Plots.CurrentUser = actor
	core.Plots.Mu.Unlock()
}

// GetAuthSession returns the current cached/refreshed VPro account, OIDC, or dev evaluation session summary.
func (s *ContextService) GetAuthSession(ctx context.Context) (authpkg.SessionSummary, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.SessionSummary{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, core, err := s.authManager()
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	summary, err := mgr.GetSession(ctx)
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	syncAuthActorToPlots(core, summary)
	info := lifecyclepkg.CurrentBuildInfo()
	_, _ = mgr.EnsureMachineEnrollment(ctx, info.AppVersion)
	return summary, nil
}

// RegisterAccount creates a new VPro account on the central auth server, persists the verified
// offline-capable Ed25519 session, and unlocks editing for local working projects.
func (s *ContextService) RegisterAccount(ctx context.Context, email, displayName, password string) (authpkg.SessionSummary, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.SessionSummary{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, core, err := s.authManager()
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	summary, err := mgr.RegisterAccount(ctx, email, displayName, password)
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	if summary.SignedIn {
		syncAuthActorToPlots(core, summary)
		info := lifecyclepkg.CurrentBuildInfo()
		_, _ = mgr.EnsureMachineEnrollment(ctx, info.AppVersion)
	}
	return summary, nil
}

// SignInWithPassword signs in to an existing VPro account on the central auth server and persists
// the verified offline-capable Ed25519 session.
func (s *ContextService) SignInWithPassword(ctx context.Context, email, password string) (authpkg.SessionSummary, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.SessionSummary{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, core, err := s.authManager()
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	summary, err := mgr.SignInWithPassword(ctx, email, password)
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	if summary.SignedIn {
		syncAuthActorToPlots(core, summary)
		info := lifecyclepkg.CurrentBuildInfo()
		_, _ = mgr.EnsureMachineEnrollment(ctx, info.AppVersion)
	}
	return summary, nil
}

// RequestPasswordReset requests an 8-character password reset code for a VPro account email.
func (s *ContextService) RequestPasswordReset(ctx context.Context, email string) (authpkg.PasswordResetRequestResult, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.PasswordResetRequestResult{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, _, err := s.authManager()
	if err != nil {
		return authpkg.PasswordResetRequestResult{}, err
	}
	return mgr.RequestPasswordReset(ctx, email)
}

// ConfirmPasswordReset completes a password reset using the emailed 8-character code and signs in.
func (s *ContextService) ConfirmPasswordReset(ctx context.Context, email, code, newPassword string) (authpkg.SessionSummary, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.SessionSummary{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, core, err := s.authManager()
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	summary, err := mgr.ConfirmPasswordReset(ctx, email, code, newPassword)
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	if summary.SignedIn {
		syncAuthActorToPlots(core, summary)
		info := lifecyclepkg.CurrentBuildInfo()
		_, _ = mgr.EnsureMachineEnrollment(ctx, info.AppVersion)
	}
	return summary, nil
}

// ListAuthUsers returns VPro user accounts matching query (Custodian / Direct Edit & Admin only).
func (s *ContextService) ListAuthUsers(ctx context.Context, query string) ([]authpkg.AuthUserRecord, error) {
	if err := requireContextArg(ctx); err != nil {
		return nil, err
	}
	s, release := s.acquire()
	defer release()
	mgr, _, err := s.authManager()
	if err != nil {
		return nil, err
	}
	return mgr.ListAuthUsers(ctx, query)
}

// UpdateAuthUserRole changes a VPro account's role (Custodian / Direct Edit & Admin only).
func (s *ContextService) UpdateAuthUserRole(ctx context.Context, userID, role string) (authpkg.AuthUserRecord, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.AuthUserRecord{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, _, err := s.authManager()
	if err != nil {
		return authpkg.AuthUserRecord{}, err
	}
	return mgr.UpdateAuthUserRole(ctx, userID, role)
}

// SetAuthUserDisabled enables or disables a VPro account (Custodian / Direct Edit & Admin only).
func (s *ContextService) SetAuthUserDisabled(ctx context.Context, userID string, disabled bool) (authpkg.AuthUserRecord, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.AuthUserRecord{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, _, err := s.authManager()
	if err != nil {
		return authpkg.AuthUserRecord{}, err
	}
	return mgr.SetAuthUserDisabled(ctx, userID, disabled)
}

// GetEditLockStatus reports whether data editing is locked for the active project and why.
func (s *ContextService) GetEditLockStatus(ctx context.Context, contextID string) (vprocorepkg.EditLockState, error) {
	if err := requireContextArg(ctx); err != nil {
		return vprocorepkg.EditLockState{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, core, err := s.authManager()
	if err != nil {
		return vprocorepkg.EditLockState{}, err
	}
	if core == nil {
		return vprocorepkg.EvaluateEditLock("", editLockSnapshotFromSummary(mgr.CachedSessionSummary())), nil
	}
	return vprocorepkg.GetContextEditLockStatus(core, ctx, contextID)
}

// requireContextEditLock enforces the desktop auth/BECMaster edit lock for mutating RPC facades
// before executing any local project write or standalone file creation. Unbound test graphs
// (where auth edit-lock enforcement is disabled) pass through unchanged.
func requireContextEditLock(ctx context.Context, core *vprocorepkg.ContextService, contextID string) error {
	if err := requireContextArg(ctx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if core == nil || core.Plots == nil {
		return nil
	}
	if strings.TrimSpace(contextID) != "" {
		_, err := vprocorepkg.WithContextPlotRequest(ctx, core, contextID, func(plots *vprocorepkg.PlotService) (struct{}, error) {
			return struct{}{}, plots.CheckEditLock()
		})
		return err
	}
	return core.Plots.CheckEditLock()
}

// BeginOIDCSignIn initiates the BC Gov OIDC Authorization Code + PKCE browser flow on 127.0.0.1:0.
func (s *ContextService) BeginOIDCSignIn(ctx context.Context, providerHint string) (authpkg.SignInResult, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.SignInResult{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, core, err := s.authManager()
	if err != nil {
		return authpkg.SignInResult{}, err
	}
	res, err := mgr.BeginOIDCSignIn(ctx, providerHint)
	if err != nil {
		return res, err
	}
	if res.Completed && res.Session.SignedIn {
		syncAuthActorToPlots(core, res.Session)
		info := lifecyclepkg.CurrentBuildInfo()
		_, _ = mgr.EnsureMachineEnrollment(ctx, info.AppVersion)
	}
	return res, nil
}

// CompleteDevEvaluationSignIn signs in using a local evaluation identity (strictly gated to dev builds without OIDC configured).
func (s *ContextService) CompleteDevEvaluationSignIn(ctx context.Context, userID, displayName, role string) (authpkg.SessionSummary, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.SessionSummary{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, core, err := s.authManager()
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	summary, err := mgr.CompleteDevEvaluationSignIn(ctx, userID, displayName, role)
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	syncAuthActorToPlots(core, summary)
	return summary, nil
}

// SignOut clears persisted machine tokens and re-locks data editing until the user signs in again.
func (s *ContextService) SignOut(ctx context.Context) (authpkg.SessionSummary, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.SessionSummary{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, core, err := s.authManager()
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	summary, err := mgr.SignOut(ctx)
	if err != nil {
		return authpkg.SessionSummary{}, err
	}
	if core != nil && core.Plots != nil {
		core.Plots.Mu.Lock()
		core.Plots.CurrentUser = ""
		core.Plots.Mu.Unlock()
	}
	return summary, nil
}

// RecordAppActivity records a non-blocking, offline-tolerant app download/enrollment or dataset upload event.
func (s *ContextService) RecordAppActivity(ctx context.Context, eventKind, datasetName string, plotCount int) (authpkg.ActivityRecordResult, error) {
	if err := requireContextArg(ctx); err != nil {
		return authpkg.ActivityRecordResult{}, err
	}
	s, release := s.acquire()
	defer release()
	mgr, _, err := s.authManager()
	if err != nil {
		return authpkg.ActivityRecordResult{}, err
	}
	return mgr.RecordActivity(ctx, eventKind, datasetName, plotCount)
}
