<script lang="ts">
  import { onMount } from 'svelte';
  import {
    ArrowLeft,
    ArrowRight,
    Bell,
    Database,
    Lock,
    MessageSquarePlus,
    Search,
    Settings,
    Unlock,
  } from '@lucide/svelte';
  import { ContextService, type StartupState } from '../../bindings/github.com/boostao/vpro/app';
  import type { SessionSummary } from '../../bindings/github.com/boostao/vpro/app/internal/auth/models';
  import type { EditLockState } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
  import { projectState, webMeta } from '../shared/state';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import Navigation from './Navigation.svelte';
  import type { ShellViewId } from './shellPlotOps';
  import type { ShellUiController } from './shellUiController.svelte';
  import WorkspaceStatusBanners from './WorkspaceStatusBanners.svelte';

  let {
    ui,
    view,
    editorEntryForm,
    startupFailure,
    busy = false,
    transitionWorking = false,
    siviAvailable,
    onNavigate,
    onOpenSivi,
    onOpenMetadata,
    onOpenCloudSync,
    onOpenAuthSignIn,
    onOpenSettings,
    onOpenFeedback,
  }: {
    ui: ShellUiController;
    view: ShellViewId;
    editorEntryForm: 'fs882' | 'sivi' | 'fs882-twopage';
    startupFailure: StartupState | null;
    busy?: boolean;
    transitionWorking?: boolean;
    siviAvailable: boolean;
    onNavigate: (next: ShellViewId | 'fs882-twopage') => void;
    onOpenSivi: () => void;
    onOpenMetadata: () => void;
    onOpenCloudSync: () => void;
    onOpenAuthSignIn?: () => void;
    onOpenSettings?: () => void;
    onOpenFeedback?: () => void;
  } = $props();

  let authSession = $state<SessionSummary | null>(null);
  let editLockStatus = $state<EditLockState | null>(null);
  let authLoadGen = 0;

  const picturesAvailable = $derived(!IS_WEB_READONLY || ($webMeta?.picturesAvailable ?? true));
  const isSignedIn = $derived(Boolean(authSession?.signedIn || editLockStatus?.signedIn));
  const isDataLocked = $derived(editLockStatus ? editLockStatus.locked : !isSignedIn);
  const authUserLabel = $derived(
    (
      authSession?.displayName ||
      editLockStatus?.displayName ||
      authSession?.userId ||
      editLockStatus?.userId ||
      ''
    ).trim()
  );
  const authRoleLabel = $derived((authSession?.role || editLockStatus?.role || '').trim());

  async function refreshAuthStatus() {
    if (IS_WEB_READONLY) return;
    const gen = ++authLoadGen;
    const ctxId = $projectState?.contextId ?? '';
    try {
      const [sess, lock] = await Promise.all([
        typeof ContextService?.GetAuthSession === 'function' ? ContextService.GetAuthSession() : Promise.resolve(null),
        ctxId && typeof ContextService?.GetEditLockStatus === 'function'
          ? ContextService.GetEditLockStatus(ctxId)
          : Promise.resolve(null),
      ]);
      if (gen !== authLoadGen) return;
      authSession = sess;
      editLockStatus = lock;
    } catch {
      // Non-fatal in minimal test stubs where auth RPCs are not mounted.
    }
  }

  $effect(() => {
    void $projectState?.contextId;
    if (!IS_WEB_READONLY) {
      void refreshAuthStatus();
    }
  });

  onMount(() => {
    if (IS_WEB_READONLY || typeof window === 'undefined') return;
    const onAuthChanged = () => void refreshAuthStatus();
    window.addEventListener('vpro:auth-changed', onAuthChanged);
    return () => {
      window.removeEventListener('vpro:auth-changed', onAuthChanged);
    };
  });

  function handleOpenAuth() {
    if (onOpenAuthSignIn) onOpenAuthSignIn();
    else ui.authSignInOpen = true;
  }

  function handleOpenSettings() {
    if (IS_WEB_READONLY) return;
    if (onOpenSettings) onOpenSettings();
    else ui.userSettingsOpen = true;
  }

  function handleOpenFeedback() {
    if (onOpenFeedback) onOpenFeedback();
    else ui.openFeedbackModal();
  }
</script>

<header class="topbar">
  <div class="brand">
    <button
      type="button"
      class="brand-home-btn"
      data-brand-home
      disabled={startupFailure !== null}
      title="Workspace Home"
      aria-label="Workspace Home"
      onclick={() => onNavigate('home')}
    >
      <span class="brand-symbol" aria-hidden="true">
        <svg xmlns="http://www.w3.org/2000/svg" viewBox="36 36 952 952" width="28" height="28" focusable="false">
          <defs>
            <linearGradient id="vpro-topbar-navy" x1="16%" y1="6%" x2="84%" y2="96%">
              <stop offset="0%" stop-color="#0B437A" />
              <stop offset="52%" stop-color="#003366" />
              <stop offset="100%" stop-color="#001D3A" />
            </linearGradient>
            <linearGradient id="vpro-topbar-shield" x1="50%" y1="0%" x2="50%" y2="100%">
              <stop offset="0%" stop-color="#2E8540" />
              <stop offset="56%" stop-color="#1E5128" />
              <stop offset="100%" stop-color="#13381B" />
            </linearGradient>
          </defs>
          <rect
            x="64"
            y="64"
            width="896"
            height="896"
            rx="196"
            ry="196"
            fill="url(#vpro-topbar-navy)"
            stroke="#38598A"
            stroke-width="16"
          />
          <path
            d="M512 162L216 286V512C216 681 342 827 512 864C682 827 808 681 808 512V286Z"
            fill="url(#vpro-topbar-shield)"
            stroke="#FCBA19"
            stroke-width="28"
            stroke-linejoin="round"
          />
          <path d="M488 614H536L542 754Q512 764 482 754Z" fill="#FCBA19" />
          <path d="M512 454L698 654Q512 618 326 654Z" fill="#FFFFFF" />
          <path d="M512 344L656 518Q512 488 368 518Z" fill="#FFFFFF" />
          <path d="M512 244L614 396Q512 372 410 396Z" fill="#FFFFFF" />
        </svg>
      </span>
      <span>VPro</span>
    </button>
    <WorkspaceStatusBanners
      region="badge"
      buildMode={ui.buildMode}
      appVersion={ui.appVersion}
      shortBuildCommit={ui.shortBuildCommit}
      releaseChannel={ui.releaseChannel}
      startupFailed={startupFailure !== null}
      onopenabout={() => {
        ui.aboutModalOpen = true;
      }}
    />
    {#if !startupFailure}
      <div class="nav-history-group" role="group" aria-label="View navigation history">
        <button
          type="button"
          class="nav-history-btn"
          data-nav-history-back
          disabled={!ui.canGoBack || busy || transitionWorking}
          aria-label={ui.backTargetLabel ? `Back to ${ui.backTargetLabel} (Alt+[)` : 'Back (Alt+[)'}
          title={ui.backTargetLabel ? `Back to ${ui.backTargetLabel} (Alt+[)` : 'Back (Alt+[)'}
          onclick={() => void ui.goBack()}
        >
          <ArrowLeft size={14} aria-hidden="true" />
        </button>
        <button
          type="button"
          class="nav-history-btn"
          data-nav-history-forward
          disabled={!ui.canGoForward || busy || transitionWorking}
          aria-label={ui.forwardTargetLabel ? `Forward to ${ui.forwardTargetLabel} (Alt+])` : 'Forward (Alt+])'}
          title={ui.forwardTargetLabel ? `Forward to ${ui.forwardTargetLabel} (Alt+])` : 'Forward (Alt+])'}
          onclick={() => void ui.goForward()}
        >
          <ArrowRight size={14} aria-hidden="true" />
        </button>
      </div>
    {/if}
  </div>

  {#if !startupFailure}
    <Navigation
      {view}
      activeEntryForm={editorEntryForm}
      onnavigate={onNavigate}
      workspaceToggleLabel={IS_WEB_READONLY ? 'Datasets' : 'Work Space'}
      workspaceExpanded={ui.contextExpanded}
      workspaceDisabled={startupFailure !== null}
      onToggleWorkspace={() => ui.toggleContextSidebar()}
      {siviAvailable}
      onopensivi={onOpenSivi}
      newSiviAvailable={IS_WEB_READONLY ? false : ui.newSiviAvailable}
      onopennewsivi={() => {
        if (!IS_WEB_READONLY) ui.newSiviModalOpen = true;
      }}
      metadataAvailable={ui.metadataAvailable}
      onopenmetadata={onOpenMetadata}
      onopencloudsync={IS_WEB_READONLY ? undefined : onOpenCloudSync}
      onopenauthsignin={IS_WEB_READONLY ? undefined : handleOpenAuth}
      onopenusersetup={IS_WEB_READONLY
        ? undefined
        : () => {
            ui.userSetupOpen = true;
          }}
      whatsNewUnreadCount={ui.whatsNewStatus?.unreadCount ?? 0}
      resetSampleAvailable={IS_WEB_READONLY ? false : ui.newSiviAvailable}
      releaseChannel={ui.releaseChannel}
      {picturesAvailable}
      onhelpaction={(action) => ui.handleHelpMenuAction(action)}
    />
  {/if}

  <div class="topbar-actions">
    <button
      type="button"
      class="cmd-trigger"
      disabled={startupFailure !== null}
      aria-label="Open Quick-Jump Command Palette (Ctrl+K)"
      title="Quick-Jump Command Palette (Ctrl+K)"
      data-command-palette-trigger
      onclick={() => {
        ui.commandPaletteOpen = true;
      }}
    >
      <Search size={14} aria-hidden="true" />
      <span class="cmd-trigger-label">Quick Jump</span>
      <kbd>Ctrl+K</kbd>
    </button>

    <button
      type="button"
      class="topbar-action-btn"
      disabled={startupFailure !== null}
      aria-label="Send Feedback or Report an Issue"
      title="Send Feedback or Report an Issue"
      data-desktop-feedback-button
      onclick={handleOpenFeedback}
    >
      <MessageSquarePlus size={15} aria-hidden="true" />
      <span class="topbar-action-label">Feedback</span>
    </button>

    {#if !IS_WEB_READONLY}
      <button
        type="button"
        class="topbar-icon-btn"
        disabled={startupFailure !== null}
        aria-label="Settings and Preferences (Ctrl+,)"
        title="Settings / Preferences (Ctrl+,)"
        data-settings-trigger
        onclick={handleOpenSettings}
      >
        <Settings size={15} aria-hidden="true" />
      </button>
    {/if}

    <button
      type="button"
      class="notif-bell"
      disabled={startupFailure !== null}
      aria-label={`Notification Center${ui.notifSnapshot.unreadCount > 0 ? ` (${ui.notifSnapshot.unreadCount} unread)` : ''}`}
      title="Open Notification Center"
      data-notification-bell
      onclick={() => {
        ui.notificationDrawerOpen = !ui.notificationDrawerOpen;
      }}
    >
      <Bell size={16} aria-hidden="true" />
      {#if ui.notifSnapshot.unreadCount > 0}
        <span
          class="notif-badge tabular-nums"
          data-notification-badge={ui.notifSnapshot.badgeSeverity === 'none' ? 'info' : ui.notifSnapshot.badgeSeverity}
        >
          {ui.notifSnapshot.unreadCount > 99 ? '99+' : ui.notifSnapshot.unreadCount}
        </span>
      {/if}
    </button>

    {#if !IS_WEB_READONLY}
      <button
        type="button"
        class="topbar-auth-pill {isDataLocked ? 'topbar-auth-locked' : 'topbar-auth-unlocked'}"
        data-ws-auth-card
        data-ws-auth-trigger
        disabled={startupFailure !== null || busy || transitionWorking}
        aria-label={isSignedIn
          ? `${authUserLabel || 'Signed in'} (${authRoleLabel || 'user'}, ${isDataLocked ? 'Locked' : 'Unlocked'}) — Access and Sign Out`
          : 'Data locked — Sign in to edit plots'}
        title={isSignedIn
          ? `${authUserLabel || 'Signed in'} · ${authRoleLabel || 'user'} · ${isDataLocked ? 'Locked' : 'Unlocked'} (Click for Access & Sign Out)`
          : 'Data locked — Sign in with your VPro Account to unlock editing'}
        onclick={handleOpenAuth}
      >
        {#if isDataLocked}
          <Lock size={13} class="shrink-0" aria-hidden="true" />
        {:else}
          <Unlock size={13} class="shrink-0" aria-hidden="true" />
        {/if}
        <span class="topbar-auth-text">
          {#if isSignedIn}
            {authUserLabel || 'Signed in'}
          {:else}
            Sign In
          {/if}
        </span>
      </button>
    {/if}

    <div class="topbar-context">
      <Database size={15} strokeWidth={1.8} aria-hidden="true" />
      <span>{$projectState?.activeProject ?? 'No project'}</span>
    </div>
  </div>
</header>

<style>
  .brand-home-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.15rem 0.4rem 0.15rem 0.15rem;
    border: 0;
    border-radius: var(--vpro-radius-sm);
    background: transparent;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }

  .brand-home-btn:hover:not(:disabled) {
    background: var(--vpro-navy-hover);
  }

  .brand-home-btn:disabled {
    cursor: default;
  }

  .nav-history-group {
    display: inline-flex;
    align-items: center;
    gap: 0.15rem;
    margin-left: 0.25rem;
  }

  .nav-history-btn {
    display: inline-grid;
    place-items: center;
    width: 28px;
    height: 28px;
    padding: 0;
    border: 1px solid rgba(255, 255, 255, 0.24);
    border-radius: var(--vpro-radius-sm);
    background: rgba(255, 255, 255, 0.08);
    color: var(--vpro-surface);
    cursor: pointer;
  }

  .nav-history-btn:hover:not(:disabled) {
    background: rgba(255, 255, 255, 0.18);
    border-color: rgba(255, 255, 255, 0.45);
  }

  .nav-history-btn:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }

  .topbar-action-btn,
  .topbar-icon-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.35rem;
    min-height: 34px;
    padding: 0.3rem 0.55rem;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid rgba(255, 255, 255, 0.28);
    background: rgba(255, 255, 255, 0.1);
    color: var(--vpro-surface);
    font: inherit;
    font-size: 0.76rem;
    font-weight: 600;
    white-space: nowrap;
    cursor: pointer;
  }

  .topbar-icon-btn {
    min-width: 34px;
    padding: 0 0.45rem;
  }

  .topbar-action-btn:hover:not(:disabled),
  .topbar-icon-btn:hover:not(:disabled) {
    background: rgba(255, 255, 255, 0.18);
    border-color: rgba(255, 255, 255, 0.45);
  }

  .topbar-action-btn:disabled,
  .topbar-icon-btn:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }

  .topbar-auth-pill {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    min-height: 34px;
    max-width: 10.5rem;
    padding: 0.28rem 0.6rem;
    border-radius: var(--vpro-radius-sm);
    font: inherit;
    font-size: 0.75rem;
    font-weight: 700;
    white-space: nowrap;
    cursor: pointer;
  }

  .topbar-auth-locked {
    background: var(--vpro-gold);
    border: 1px solid var(--vpro-gold);
    color: var(--vpro-navy);
  }

  .topbar-auth-locked:hover:not(:disabled) {
    filter: brightness(0.95);
  }

  .topbar-auth-unlocked {
    background: var(--vpro-forest);
    border: 1px solid rgba(255, 255, 255, 0.32);
    color: var(--vpro-surface);
  }

  .topbar-auth-unlocked:hover:not(:disabled) {
    background: var(--vpro-forest-dark);
  }

  .topbar-auth-pill:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .topbar-auth-text {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .notif-badge[data-notification-badge='error'] {
    background: var(--vpro-error);
    color: var(--vpro-surface);
  }

  .notif-badge[data-notification-badge='warning'] {
    background: var(--vpro-gold);
    color: var(--vpro-navy);
  }

  .notif-badge[data-notification-badge='info'] {
    background: var(--vpro-info);
    color: var(--vpro-surface);
  }

  @media (max-width: 760px) {
    .topbar-action-label {
      display: none;
    }
  }
</style>
