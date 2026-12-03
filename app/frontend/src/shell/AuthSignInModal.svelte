<script module lang="ts">
  import type {
    ActivityRecordResult,
    SessionSummary,
    SignInResult,
  } from '../../bindings/github.com/boostao/vpro/app/internal/auth/models';
  import type { EditLockState } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
  import type { AuthUserRecord } from '../admin/AuthUsersAdminPanel.svelte';

  export type { AuthUserRecord };

  export interface PasswordResetRequestResult {
    ok: boolean;
    message: string;
  }

  export interface AuthSessionSummary extends SessionSummary {
    authServerUrl?: string;
    accountAuthConfigured?: boolean;
    canPushToStaging?: boolean;
    canManageUsers?: boolean;
  }

  export interface AuthSignInPort {
    GetAuthSession: () => Promise<AuthSessionSummary>;
    GetEditLockStatus?: (contextID: string) => Promise<EditLockState | null>;
    RegisterAccount: (email: string, displayName: string, password: string) => Promise<AuthSessionSummary>;
    SignInWithPassword: (email: string, password: string) => Promise<AuthSessionSummary>;
    RequestPasswordReset: (email: string) => Promise<PasswordResetRequestResult>;
    ConfirmPasswordReset: (email: string, code: string, newPassword: string) => Promise<AuthSessionSummary>;
    SignOut: () => Promise<AuthSessionSummary>;
    ListAuthUsers?: (query: string) => Promise<AuthUserRecord[]>;
    UpdateAuthUserRole?: (userID: string, role: string) => Promise<AuthUserRecord>;
    SetAuthUserDisabled?: (userID: string, disabled: boolean) => Promise<AuthUserRecord>;
    BeginOIDCSignIn?: (providerHint: string) => Promise<SignInResult>;
    CompleteDevEvaluationSignIn?: (userID: string, displayName: string, role: string) => Promise<AuthSessionSummary>;
    RecordAppActivity?: (eventKind: string, datasetName: string, plotCount: number) => Promise<ActivityRecordResult>;
  }
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import {
    KeyRound,
    Lock,
    LogIn,
    LogOut,
    Mail,
    ShieldCheck,
    Unlock,
    UserPlus,
    Users,
    Wifi,
    WifiOff,
    X,
  } from '@lucide/svelte';
  import { ContextService } from '../../bindings/github.com/boostao/vpro/app';
  import AuthUsersAdminPanel, { type AuthUsersAdminPort } from '../admin/AuthUsersAdminPanel.svelte';
  import ModalDialogTrap from '../shared/ModalDialogTrap.svelte';
  import { formatError } from '../shared/readRequests';
  import { notifications } from './notificationService.svelte';

  type RuntimeContextAuthService = {
    GetAuthSession?: () => Promise<AuthSessionSummary>;
    GetEditLockStatus?: (contextID: string) => Promise<EditLockState>;
    RegisterAccount?: (email: string, displayName: string, password: string) => Promise<AuthSessionSummary>;
    SignInWithPassword?: (email: string, password: string) => Promise<AuthSessionSummary>;
    RequestPasswordReset?: (email: string) => Promise<PasswordResetRequestResult>;
    ConfirmPasswordReset?: (email: string, code: string, newPassword: string) => Promise<AuthSessionSummary>;
    SignOut?: () => Promise<AuthSessionSummary>;
    ListAuthUsers?: (query: string) => Promise<AuthUserRecord[]>;
    UpdateAuthUserRole?: (userID: string, role: string) => Promise<AuthUserRecord>;
    SetAuthUserDisabled?: (userID: string, disabled: boolean) => Promise<AuthUserRecord>;
    BeginOIDCSignIn?: (providerHint: string) => Promise<SignInResult>;
    CompleteDevEvaluationSignIn?: (userID: string, displayName: string, role: string) => Promise<AuthSessionSummary>;
    RecordAppActivity?: (eventKind: string, datasetName: string, plotCount: number) => Promise<ActivityRecordResult>;
  };

  function runtimeContextAuth(): RuntimeContextAuthService {
    return ContextService as unknown as RuntimeContextAuthService;
  }

  function missingAuthRpc(label: string): Promise<never> {
    return Promise.reject(new Error(`${label} is not available in this build.`));
  }

  const defaultAuthPort: AuthSignInPort = {
    GetAuthSession: () => ContextService.GetAuthSession() as Promise<AuthSessionSummary>,
    GetEditLockStatus: (contextID: string) => ContextService.GetEditLockStatus(contextID),
    RegisterAccount: (email: string, displayName: string, password: string) => {
      const fn = runtimeContextAuth().RegisterAccount;
      return typeof fn === 'function' ? fn(email, displayName, password) : missingAuthRpc('Account creation');
    },
    SignInWithPassword: (email: string, password: string) => {
      const fn = runtimeContextAuth().SignInWithPassword;
      return typeof fn === 'function' ? fn(email, password) : missingAuthRpc('Password sign-in');
    },
    RequestPasswordReset: (email: string) => {
      const fn = runtimeContextAuth().RequestPasswordReset;
      return typeof fn === 'function' ? fn(email) : missingAuthRpc('Password reset');
    },
    ConfirmPasswordReset: (email: string, code: string, newPassword: string) => {
      const fn = runtimeContextAuth().ConfirmPasswordReset;
      return typeof fn === 'function' ? fn(email, code, newPassword) : missingAuthRpc('Password reset confirmation');
    },
    SignOut: () => ContextService.SignOut() as Promise<AuthSessionSummary>,
    ListAuthUsers: (query: string) => {
      const fn = runtimeContextAuth().ListAuthUsers;
      return typeof fn === 'function' ? fn(query) : missingAuthRpc('User directory');
    },
    UpdateAuthUserRole: (userID: string, role: string) => {
      const fn = runtimeContextAuth().UpdateAuthUserRole;
      return typeof fn === 'function' ? fn(userID, role) : missingAuthRpc('Role updates');
    },
    SetAuthUserDisabled: (userID: string, disabled: boolean) => {
      const fn = runtimeContextAuth().SetAuthUserDisabled;
      return typeof fn === 'function' ? fn(userID, disabled) : missingAuthRpc('Account status updates');
    },
    BeginOIDCSignIn: (providerHint: string) => ContextService.BeginOIDCSignIn(providerHint),
    CompleteDevEvaluationSignIn: (userID: string, displayName: string, role: string) =>
      ContextService.CompleteDevEvaluationSignIn(userID, displayName, role) as Promise<AuthSessionSummary>,
    RecordAppActivity: (eventKind: string, datasetName: string, plotCount: number) =>
      ContextService.RecordAppActivity(eventKind, datasetName, plotCount),
  };

  const ROLE_CATALOG: ReadonlyArray<{ value: string; label: string; description: string }> = [
    {
      value: 'viewer',
      label: 'Read-only',
      description: 'Edit your own local projects; read-only access to BECMaster.',
    },
    {
      value: 'contributor',
      label: 'Staging (3-way merge)',
      description: 'Edit local projects and submit updates to staging for review.',
    },
    {
      value: 'custodian',
      label: 'Direct Edit & Admin',
      description: 'Edit BECMaster directly, approve staged merges, and manage users.',
    },
  ];

  const MIN_PASSWORD_LENGTH = 10;

  type SignedOutTab = 'signin' | 'register' | 'reset';
  type SignedInTab = 'account' | 'users';
  type ResetStep = 'request' | 'confirm';

  let {
    open = false,
    contextId = '',
    activeProject = '',
    plotCount = 0,
    mode = 'desktop',
    initialTab,
    initialSession = null,
    initialLockStatus = null,
    port = defaultAuthPort,
    onstatuschange,
    onclose,
  }: {
    open?: boolean;
    contextId?: string;
    activeProject?: string;
    plotCount?: number;
    mode?: 'desktop' | 'web';
    initialTab?: SignedOutTab | SignedInTab;
    initialSession?: AuthSessionSummary | null;
    initialLockStatus?: EditLockState | null;
    port?: AuthSignInPort;
    onstatuschange?: (payload: { session: AuthSessionSummary | null; lockStatus: EditLockState | null }) => void;
    onclose: () => void;
  } = $props();

  let session = $state<AuthSessionSummary | null>(untrack(() => initialSession));
  let lockStatus = $state<EditLockState | null>(untrack(() => initialLockStatus));
  let loading = $state(false);
  let working = $state(false);
  let error = $state('');
  let notice = $state('');
  let pendingAuthUrl = $state('');

  // Signed-out tab state
  let signedOutTab = $state<SignedOutTab>(
    untrack(() => (initialTab === 'register' || initialTab === 'reset' ? initialTab : 'signin'))
  );
  let signedInTab = $state<SignedInTab>(untrack(() => (initialTab === 'users' ? 'users' : 'account')));
  let resetStep = $state<ResetStep>('request');

  // Sign-In fields
  let signInEmail = $state('');
  let signInPassword = $state('');

  // Create Account fields
  let registerName = $state('');
  let registerEmail = $state('');
  let registerPassword = $state('');
  let registerConfirmPassword = $state('');

  // Reset Password fields
  let resetEmail = $state('');
  let resetCode = $state('');
  let resetNewPassword = $state('');
  let resetConfirmPassword = $state('');

  // Secondary Organization SSO / Dev Evaluation fields (strictly gated)
  let providerHint = $state('');
  let devDisplayName = $state('Field Ecologist');
  let devRole = $state('contributor');

  let loadGen = 0;

  const isSignedIn = $derived(Boolean(session?.signedIn || lockStatus?.signedIn));
  const isLocked = $derived(mode === 'web' ? false : lockStatus ? lockStatus.locked : !isSignedIn);
  const devFallbackAvailable = $derived(Boolean(session?.devFallbackAvailable || lockStatus?.devFallbackAvailable));
  const oidcConfigured = $derived(Boolean(session?.oidcConfigured || lockStatus?.oidcConfigured));
  const accountAuthConfigured = $derived(Boolean(session?.accountAuthConfigured));
  const showDevFallback = $derived(devFallbackAvailable && !accountAuthConfigured && !oidcConfigured);
  const showOrganizationSignIn = $derived(oidcConfigured && typeof port.BeginOIDCSignIn === 'function');
  const signedInName = $derived(
    (
      session?.displayName ||
      lockStatus?.displayName ||
      session?.email ||
      session?.userId ||
      lockStatus?.userId ||
      'Signed-in user'
    ).trim()
  );
  const signedInEmail = $derived((session?.email || '').trim());
  const signedInRole = $derived((session?.role || lockStatus?.role || 'viewer').trim());
  const isCustodian = $derived(
    isSignedIn && Boolean(session?.canManageUsers || signedInRole.toLowerCase() === 'custodian')
  );
  const canPushToStaging = $derived(
    isSignedIn &&
      Boolean(
        session?.canPushToStaging ||
        session?.canEditBecMaster ||
        ['contributor', 'regional_ecologist', 'custodian'].includes(signedInRole.toLowerCase())
      )
  );
  const canEditLocal = $derived(isSignedIn && Boolean(session?.canEditWorkingProjects ?? true));
  const canEditBecMaster = $derived(
    isSignedIn && Boolean(session?.canEditBecMaster || signedInRole.toLowerCase() === 'custodian')
  );
  const isWideModal = $derived(isSignedIn && isCustodian && signedInTab === 'users');

  const adminPort = $derived<AuthUsersAdminPort>({
    ListAuthUsers: (query: string) =>
      typeof port.ListAuthUsers === 'function' ? port.ListAuthUsers(query) : missingAuthRpc('User directory'),
    UpdateAuthUserRole: (userID: string, role: string) =>
      typeof port.UpdateAuthUserRole === 'function'
        ? port.UpdateAuthUserRole(userID, role)
        : missingAuthRpc('Role updates'),
    SetAuthUserDisabled: (userID: string, disabled: boolean) =>
      typeof port.SetAuthUserDisabled === 'function'
        ? port.SetAuthUserDisabled(userID, disabled)
        : missingAuthRpc('Account status updates'),
  });

  function dispatchAuthChanged() {
    if (typeof window !== 'undefined' && typeof CustomEvent !== 'undefined') {
      window.dispatchEvent(new CustomEvent('vpro:auth-changed'));
    }
  }

  function formatRoleLabel(role: string): string {
    switch (role.trim().toLowerCase()) {
      case 'custodian':
        return 'Direct Edit & Admin';
      case 'contributor':
        return 'Staging (3-way merge)';
      case 'regional_ecologist':
        return 'Regional Ecologist';
      case 'viewer':
        return 'Read-only';
      default:
        return role?.trim() || 'Read-only';
    }
  }

  function describeRoleSummary(role: string): string {
    switch (role.trim().toLowerCase()) {
      case 'custodian':
        return 'Edit BECMaster directly, approve staged merges, and manage users.';
      case 'contributor':
      case 'regional_ecologist':
        return 'Edit local projects and submit updates to staging for review.';
      case 'viewer':
      default:
        return 'Edit your own local projects; read-only access to BECMaster.';
    }
  }

  function clearSensitiveFields() {
    signInPassword = '';
    registerPassword = '';
    registerConfirmPassword = '';
    resetCode = '';
    resetNewPassword = '';
    resetConfirmPassword = '';
  }

  function switchSignedOutTab(tab: SignedOutTab) {
    if (working) return;
    signedOutTab = tab;
    error = '';
    notice = '';
    if (tab === 'reset' && !resetEmail.trim() && signInEmail.trim()) {
      resetEmail = signInEmail.trim();
    }
  }

  async function refreshLockAndNotify(nextSession: AuthSessionSummary, gen: number): Promise<boolean> {
    if (gen !== loadGen) return false;
    session = nextSession;
    const nextLock =
      contextId && typeof port.GetEditLockStatus === 'function' ? await port.GetEditLockStatus(contextId) : null;
    if (gen !== loadGen) return false;
    lockStatus = nextLock;
    onstatuschange?.({ session: nextSession, lockStatus: nextLock });
    return true;
  }

  async function refreshStatus() {
    const gen = ++loadGen;
    loading = true;
    error = '';
    try {
      const [nextSession, nextLock] = await Promise.all([
        port.GetAuthSession(),
        contextId && typeof port.GetEditLockStatus === 'function'
          ? port.GetEditLockStatus(contextId)
          : Promise.resolve(null),
      ]);
      if (gen !== loadGen) return;
      session = nextSession;
      lockStatus = nextLock;
      if (!nextSession?.canManageUsers && (nextSession?.role || '').toLowerCase() !== 'custodian') {
        signedInTab = 'account';
      }
      onstatuschange?.({ session: nextSession, lockStatus: nextLock });
    } catch (cause) {
      if (gen === loadGen) {
        error = `Could not load sign-in status: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        loading = false;
      }
    }
  }

  $effect(() => {
    if (!open) {
      untrack(() => {
        loadGen += 1;
        loading = false;
        working = false;
        clearSensitiveFields();
      });
      return;
    }
    void contextId;
    untrack(() => {
      pendingAuthUrl = '';
      notice = '';
      error = '';
      if (initialTab === 'register' || initialTab === 'reset' || initialTab === 'signin') {
        signedOutTab = initialTab;
      } else if (initialTab === 'users' || initialTab === 'account') {
        signedInTab = initialTab;
      }
      void refreshStatus();
    });
  });

  async function handlePasswordSignIn(event: SubmitEvent) {
    event.preventDefault();
    if (working) return;
    const email = String($state.snapshot(signInEmail) ?? '').trim();
    const password = String($state.snapshot(signInPassword) ?? '');
    if (!email) {
      error = 'Enter your email address.';
      return;
    }
    if (!password) {
      error = 'Enter your password.';
      return;
    }

    const gen = ++loadGen;
    loading = false;
    working = true;
    error = '';
    notice = '';
    try {
      const nextSession = await port.SignInWithPassword(email, password);
      if (gen !== loadGen) return;
      clearSensitiveFields();
      if (!(await refreshLockAndNotify(nextSession, gen))) return;
      signedInTab = 'account';
      void port.RecordAppActivity?.('signin', activeProject, plotCount).catch(() => {});
      dispatchAuthChanged();
      notice = `Signed in as ${nextSession.displayName || nextSession.email} (${formatRoleLabel(nextSession.role)}).`;
      notifications?.success?.('Signed in to VPro', notice, { source: 'Access', toast: true });
    } catch (cause) {
      if (gen === loadGen) {
        error = `Could not sign in: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        working = false;
      }
    }
  }

  async function handleRegisterAccount(event: SubmitEvent) {
    event.preventDefault();
    if (working) return;
    const displayName = String($state.snapshot(registerName) ?? '').trim();
    const email = String($state.snapshot(registerEmail) ?? '').trim();
    const password = String($state.snapshot(registerPassword) ?? '');
    const confirm = String($state.snapshot(registerConfirmPassword) ?? '');

    if (!displayName) {
      error = 'Enter your display name.';
      return;
    }
    if (!email || !email.includes('@')) {
      error = 'Enter a valid email address.';
      return;
    }
    if (password.length < MIN_PASSWORD_LENGTH) {
      error = `Choose a password with at least ${MIN_PASSWORD_LENGTH} characters.`;
      return;
    }
    if (password !== confirm) {
      error = 'Passwords do not match. Re-enter both fields to confirm.';
      return;
    }

    const gen = ++loadGen;
    loading = false;
    working = true;
    error = '';
    notice = '';
    try {
      const nextSession = await port.RegisterAccount(email, displayName, password);
      if (gen !== loadGen) return;
      clearSensitiveFields();
      if (!(await refreshLockAndNotify(nextSession, gen))) return;
      signedInTab = 'account';
      void port.RecordAppActivity?.('signin', activeProject, plotCount).catch(() => {});
      dispatchAuthChanged();
      notice = `Account created and signed in as ${nextSession.displayName || nextSession.email} (${formatRoleLabel(nextSession.role)}).`;
      notifications?.success?.('VPro account created', notice, { source: 'Access', toast: true });
    } catch (cause) {
      if (gen === loadGen) {
        error = `Could not create account: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        working = false;
      }
    }
  }

  async function handleRequestPasswordReset(event: SubmitEvent) {
    event.preventDefault();
    if (working) return;
    const email = String($state.snapshot(resetEmail) ?? '').trim();
    if (!email || !email.includes('@')) {
      error = 'Enter the email address for your VPro account.';
      return;
    }

    const gen = ++loadGen;
    loading = false;
    working = true;
    error = '';
    notice = '';
    try {
      const res = await port.RequestPasswordReset(email);
      if (gen !== loadGen) return;
      resetStep = 'confirm';
      resetCode = '';
      notice = res?.message || 'If an account exists for that email, an 8-character reset code has been sent.';
    } catch (cause) {
      if (gen === loadGen) {
        error = `Could not send reset code: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        working = false;
      }
    }
  }

  async function handleConfirmPasswordReset(event: SubmitEvent) {
    event.preventDefault();
    if (working) return;
    const email = String($state.snapshot(resetEmail) ?? '').trim();
    const code = String($state.snapshot(resetCode) ?? '')
      .trim()
      .toUpperCase();
    const newPassword = String($state.snapshot(resetNewPassword) ?? '');
    const confirm = String($state.snapshot(resetConfirmPassword) ?? '');

    if (!email || !email.includes('@')) {
      error = 'Enter your email address.';
      return;
    }
    if (code.length !== 8) {
      error = 'Enter the 8-character reset code from your email.';
      return;
    }
    if (newPassword.length < MIN_PASSWORD_LENGTH) {
      error = `Choose a new password with at least ${MIN_PASSWORD_LENGTH} characters.`;
      return;
    }
    if (newPassword !== confirm) {
      error = 'New passwords do not match. Re-enter both fields to confirm.';
      return;
    }

    const gen = ++loadGen;
    loading = false;
    working = true;
    error = '';
    notice = '';
    try {
      const nextSession = await port.ConfirmPasswordReset(email, code, newPassword);
      if (gen !== loadGen) return;
      clearSensitiveFields();
      resetStep = 'request';
      if (!(await refreshLockAndNotify(nextSession, gen))) return;
      signedInTab = 'account';
      void port.RecordAppActivity?.('signin', activeProject, plotCount).catch(() => {});
      dispatchAuthChanged();
      notice = `Password updated. Signed in as ${nextSession.displayName || nextSession.email} (${formatRoleLabel(nextSession.role)}).`;
      notifications?.success?.('Password updated', notice, { source: 'Access', toast: true });
    } catch (cause) {
      if (gen === loadGen) {
        error = `Could not reset password: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        working = false;
      }
    }
  }

  async function handleOrganizationSignIn() {
    if (working || typeof port.BeginOIDCSignIn !== 'function') return;
    const gen = ++loadGen;
    loading = false;
    working = true;
    error = '';
    notice = '';
    pendingAuthUrl = '';
    try {
      const result = await port.BeginOIDCSignIn(String($state.snapshot(providerHint) ?? ''));
      if (gen !== loadGen) return;
      if (result.session) session = result.session as AuthSessionSummary;
      if (result.authUrl && !result.browserOpened) {
        pendingAuthUrl = result.authUrl;
      }
      if (result.warning) {
        notice = result.warning;
      }
      if (result.completed && result.session?.signedIn) {
        if (!(await refreshLockAndNotify(result.session as AuthSessionSummary, gen))) return;
        signedInTab = 'account';
        void port.RecordAppActivity?.('signin', activeProject, plotCount).catch(() => {});
        dispatchAuthChanged();
        notice = `Signed in as ${result.session.displayName || result.session.userId} (${formatRoleLabel(result.session.role)}).`;
        notifications?.success?.('Signed in to VPro', notice, { source: 'Access', toast: true });
      }
    } catch (cause) {
      if (gen === loadGen) {
        error = `Organization sign-in did not complete: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        working = false;
      }
    }
  }

  async function handleDevSignIn(event: SubmitEvent) {
    event.preventDefault();
    if (working || typeof port.CompleteDevEvaluationSignIn !== 'function') return;
    const cleanName = String($state.snapshot(devDisplayName) ?? '').trim() || 'Field Ecologist';
    const selectedRole = String($state.snapshot(devRole) ?? 'contributor');
    const slug = cleanName
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '');
    const userId = `dev-${slug || 'ecologist'}`;
    const gen = ++loadGen;
    loading = false;
    working = true;
    error = '';
    notice = '';
    try {
      const nextSession = await port.CompleteDevEvaluationSignIn(userId, cleanName, selectedRole);
      if (gen !== loadGen) return;
      if (!(await refreshLockAndNotify(nextSession, gen))) return;
      signedInTab = 'account';
      void port.RecordAppActivity?.('signin', activeProject, plotCount).catch(() => {});
      dispatchAuthChanged();
      notice = `Signed in as ${nextSession.displayName || nextSession.userId} (${formatRoleLabel(nextSession.role)}).`;
      notifications?.success?.('Evaluation sign-in active', notice, { source: 'Access', toast: true });
    } catch (cause) {
      if (gen === loadGen) {
        error = `Could not complete evaluation sign-in: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        working = false;
      }
    }
  }

  async function handleSignOut() {
    if (working) return;
    const gen = ++loadGen;
    loading = false;
    working = true;
    error = '';
    notice = '';
    pendingAuthUrl = '';
    try {
      const nextSession = await port.SignOut();
      if (gen !== loadGen) return;
      clearSensitiveFields();
      signedInTab = 'account';
      signedOutTab = 'signin';
      resetStep = 'request';
      if (!(await refreshLockAndNotify(nextSession, gen))) return;
      dispatchAuthChanged();
      notice =
        mode === 'web'
          ? 'Signed out of your VPro account.'
          : 'Signed out. Data editing is locked on this computer until you sign in again.';
      notifications?.info?.('Signed out of VPro', notice, { source: 'Access', toast: true });
    } catch (cause) {
      if (gen === loadGen) {
        error = `Could not sign out: ${formatError(cause)}`;
      }
    } finally {
      if (gen === loadGen) {
        working = false;
      }
    }
  }
</script>

{#if open}
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-vpro-ink/50 p-4" data-auth-signin-modal>
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="auth-signin-modal-title"
      class="flex max-h-[90vh] w-full flex-col overflow-hidden rounded border border-vpro-border bg-white text-vpro-ink shadow-2xl {isWideModal
        ? 'max-w-3xl'
        : 'max-w-lg'}"
    >
      <ModalDialogTrap onEscape={onclose} escapeDisabled={working} initialFocusSelector="[data-auth-modal-close]" />

      <header
        class="flex items-center justify-between gap-3 border-b-[3px] border-b-vpro-gold bg-vpro-navy px-5 py-3.5 text-white"
      >
        <div class="flex items-center gap-2.5">
          <KeyRound size={18} class="text-vpro-gold" aria-hidden="true" />
          <div>
            <div class="font-mono text-[11px] uppercase tracking-wider text-vpro-gold">
              {mode === 'web' ? 'VPro Account' : 'VPro Account & Editing Access'}
            </div>
            <h2 id="auth-signin-modal-title" class="text-base font-semibold text-white">
              {isSignedIn ? 'Account & Access' : 'Sign In & Access'}
            </h2>
          </div>
        </div>
        <button
          type="button"
          aria-label="Close Sign In & Access"
          data-auth-modal-close
          class="rounded border border-white/30 bg-white/10 p-1.5 text-white hover:bg-white/20"
          disabled={working}
          onclick={onclose}
        >
          <X size={16} aria-hidden="true" />
        </button>
      </header>

      <div class="space-y-4 overflow-y-auto p-5 text-xs">
        {#if error}
          <p role="alert" class="rounded border border-vpro-error bg-red-50 p-2.5 text-vpro-error" data-auth-error>
            {error}
          </p>
        {/if}

        {#if notice}
          <p
            role="status"
            class="rounded border border-vpro-navy/30 bg-vpro-canvas p-2.5 text-vpro-navy"
            data-auth-notice
          >
            {notice}
          </p>
        {/if}

        {#if isSignedIn}
          {#if isCustodian}
            <div
              role="tablist"
              aria-label="Account sections"
              class="flex items-center gap-1 border-b border-vpro-border pb-2"
              data-auth-signedin-tabs
            >
              <button
                type="button"
                role="tab"
                aria-selected={signedInTab === 'account'}
                data-auth-signedin-tab="account"
                class="inline-flex items-center gap-1.5 rounded px-3 py-1.5 text-xs font-semibold {signedInTab ===
                'account'
                  ? 'bg-vpro-navy text-white'
                  : 'border border-vpro-border bg-white text-vpro-navy hover:bg-vpro-surface-subtle'}"
                onclick={() => {
                  signedInTab = 'account';
                }}
              >
                <ShieldCheck size={13} aria-hidden="true" />
                <span>My Account</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={signedInTab === 'users'}
                data-auth-signedin-tab="users"
                class="inline-flex items-center gap-1.5 rounded px-3 py-1.5 text-xs font-semibold {signedInTab ===
                'users'
                  ? 'bg-vpro-navy text-white'
                  : 'border border-vpro-border bg-white text-vpro-navy hover:bg-vpro-surface-subtle'}"
                onclick={() => {
                  signedInTab = 'users';
                }}
              >
                <Users size={13} aria-hidden="true" />
                <span>Users &amp; Roles</span>
              </button>
            </div>
          {/if}

          {#if isCustodian && signedInTab === 'users'}
            <AuthUsersAdminPanel
              port={adminPort}
              currentUserId={session?.userId ?? ''}
              currentUserEmail={signedInEmail}
              compact={true}
            />
          {:else}
            <section
              aria-label="Account profile and editing access"
              data-auth-status-card
              class="space-y-3 rounded border p-4 {isLocked
                ? 'border-vpro-gold bg-vpro-warning-bg'
                : 'border-vpro-success/40 bg-vpro-canvas'}"
            >
              <div class="flex flex-wrap items-start justify-between gap-3">
                <div class="flex items-start gap-2.5">
                  {#if isLocked}
                    <Lock size={18} class="mt-0.5 shrink-0 text-vpro-navy" aria-hidden="true" />
                  {:else}
                    <Unlock size={18} class="mt-0.5 shrink-0 text-vpro-success" aria-hidden="true" />
                  {/if}
                  <div class="space-y-1">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="text-sm font-bold text-vpro-navy" data-auth-status-headline>
                        {signedInName}
                      </span>
                      <span
                        class="rounded bg-vpro-navy px-2 py-0.5 text-[11px] font-semibold text-white"
                        data-auth-role-badge
                      >
                        {formatRoleLabel(signedInRole)}
                      </span>
                      <span
                        class="inline-flex items-center gap-1 rounded border px-1.5 py-0.5 text-[10px] font-semibold {session?.offlineMode
                          ? 'border-vpro-gold bg-vpro-warning-bg text-vpro-navy'
                          : 'border-vpro-success/40 bg-white text-vpro-success'}"
                        data-auth-connection-badge
                      >
                        {#if session?.offlineMode}
                          <WifiOff size={10} aria-hidden="true" />
                          <span>Offline (cached)</span>
                        {:else}
                          <Wifi size={10} aria-hidden="true" />
                          <span>Online</span>
                        {/if}
                      </span>
                    </div>
                    {#if signedInEmail}
                      <div class="text-xs text-vpro-ink-secondary" data-auth-profile-email>{signedInEmail}</div>
                    {/if}
                    <p class="text-[11px] text-vpro-ink-secondary">
                      {#if mode === 'desktop' && isLocked && lockStatus?.reason}
                        {lockStatus.reason}
                      {:else}
                        {describeRoleSummary(signedInRole)}
                      {/if}
                    </p>
                  </div>
                </div>

                <button
                  type="button"
                  data-auth-signout
                  disabled={working}
                  class="inline-flex shrink-0 items-center gap-1.5 rounded border border-vpro-navy bg-white px-2.5 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-surface-subtle disabled:opacity-50"
                  onclick={() => void handleSignOut()}
                >
                  <LogOut size={13} aria-hidden="true" />
                  <span>Sign Out</span>
                </button>
              </div>

              <dl class="grid grid-cols-1 gap-2 border-t border-black/10 pt-3 text-[11px] sm:grid-cols-2">
                <div class="rounded border border-vpro-border/80 bg-white/80 p-2.5">
                  <dt class="font-mono text-[10px] uppercase text-vpro-ink-secondary">Local Projects</dt>
                  <dd class="mt-0.5 font-semibold {canEditLocal ? 'text-vpro-success' : 'text-vpro-ink-secondary'}">
                    {canEditLocal ? 'Editable on this computer' : 'Read-only'}
                  </dd>
                </div>
                <div class="rounded border border-vpro-border/80 bg-white/80 p-2.5">
                  <dt class="font-mono text-[10px] uppercase text-vpro-ink-secondary">BECMaster Access</dt>
                  <dd
                    class="mt-0.5 font-semibold {canEditBecMaster
                      ? 'text-vpro-success'
                      : canPushToStaging
                        ? 'text-vpro-navy'
                        : 'text-vpro-ink-secondary'}"
                  >
                    {#if canEditBecMaster}
                      Direct Edit &amp; Admin
                    {:else if canPushToStaging}
                      Staging (3-way merge)
                    {:else}
                      Read-only
                    {/if}
                  </dd>
                </div>
              </dl>

              {#if mode === 'desktop'}
                <p class="text-[11px] text-vpro-ink-secondary">
                  {session?.offlineMode
                    ? 'You are working with a verified offline session. Role updates sync automatically the next time you are online.'
                    : 'Your session is saved securely on this computer so you can continue editing offline in the field.'}
                </p>
              {/if}
            </section>
          {/if}
        {:else}
          <section
            aria-label="Current editing access status"
            data-auth-status-card
            class="rounded border p-3.5 {mode === 'desktop'
              ? 'border-vpro-gold bg-vpro-warning-bg'
              : 'border-vpro-border bg-vpro-canvas'}"
          >
            <div class="flex items-start gap-2.5">
              {#if mode === 'desktop'}
                <Lock size={18} class="mt-0.5 shrink-0 text-vpro-navy" aria-hidden="true" />
              {:else}
                <KeyRound size={18} class="mt-0.5 shrink-0 text-vpro-navy" aria-hidden="true" />
              {/if}
              <div class="space-y-1">
                {#if loading && !session && !lockStatus}
                  <div class="font-semibold text-vpro-navy">Checking sign-in status...</div>
                {:else if mode === 'desktop'}
                  <div class="font-bold text-vpro-navy" data-auth-status-headline>Data locked — Sign in to edit</div>
                  <div class="text-[11px] text-vpro-ink-secondary">
                    {lockStatus?.reason ||
                      'Sign in or create a VPro account to unlock plot editing on this computer. Offline field use stays unlocked automatically.'}
                  </div>
                {:else}
                  <div class="font-bold text-vpro-navy" data-auth-status-headline>Sign in to your VPro account</div>
                  <div class="text-[11px] text-vpro-ink-secondary">
                    Sign in or create an account to view your BECMaster access level or manage user roles as a
                    custodian.
                  </div>
                {/if}
              </div>
            </div>
          </section>

          <section aria-label="VPro Account Sign-In" class="space-y-3 rounded border border-vpro-border bg-white p-4">
            <div
              role="tablist"
              aria-label="Account sign-in options"
              class="grid grid-cols-3 gap-1 rounded bg-vpro-surface-subtle p-1"
              data-auth-tabs
            >
              <button
                type="button"
                role="tab"
                aria-selected={signedOutTab === 'signin'}
                data-auth-tab="signin"
                disabled={working}
                class="inline-flex items-center justify-center gap-1.5 rounded px-2 py-1.5 text-xs font-semibold {signedOutTab ===
                'signin'
                  ? 'bg-vpro-navy text-white shadow-xs'
                  : 'text-vpro-navy hover:bg-white'}"
                onclick={() => switchSignedOutTab('signin')}
              >
                <LogIn size={13} aria-hidden="true" />
                <span>Sign In</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={signedOutTab === 'register'}
                data-auth-tab="register"
                disabled={working}
                class="inline-flex items-center justify-center gap-1.5 rounded px-2 py-1.5 text-xs font-semibold {signedOutTab ===
                'register'
                  ? 'bg-vpro-navy text-white shadow-xs'
                  : 'text-vpro-navy hover:bg-white'}"
                onclick={() => switchSignedOutTab('register')}
              >
                <UserPlus size={13} aria-hidden="true" />
                <span>Create Account</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={signedOutTab === 'reset'}
                data-auth-tab="reset"
                disabled={working}
                class="inline-flex items-center justify-center gap-1.5 rounded px-2 py-1.5 text-xs font-semibold {signedOutTab ===
                'reset'
                  ? 'bg-vpro-navy text-white shadow-xs'
                  : 'text-vpro-navy hover:bg-white'}"
                onclick={() => switchSignedOutTab('reset')}
              >
                <Mail size={13} aria-hidden="true" />
                <span>Reset Password</span>
              </button>
            </div>

            {#if signedOutTab === 'signin'}
              <form class="space-y-3" onsubmit={(e) => void handlePasswordSignIn(e)} data-auth-signin-form>
                <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                  <span>Email Address</span>
                  <input
                    type="email"
                    autocomplete="email"
                    required
                    data-auth-signin-email
                    bind:value={signInEmail}
                    disabled={working}
                    placeholder="name@example.ca"
                    class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                  />
                </label>

                <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                  <span>Password</span>
                  <input
                    type="password"
                    autocomplete="current-password"
                    required
                    data-auth-signin-password
                    bind:value={signInPassword}
                    disabled={working}
                    placeholder="Enter your password"
                    class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                  />
                </label>

                <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
                  <button
                    type="button"
                    data-auth-forgot-link
                    disabled={working}
                    class="text-xs font-semibold text-vpro-navy underline hover:text-vpro-navy-dark disabled:opacity-50"
                    onclick={() => switchSignedOutTab('reset')}
                  >
                    Forgot password?
                  </button>

                  <button
                    type="submit"
                    data-auth-signin-submit
                    disabled={working}
                    class="inline-flex items-center justify-center gap-1.5 rounded bg-vpro-navy px-4 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
                  >
                    <LogIn size={14} aria-hidden="true" />
                    <span>{working ? 'Signing in...' : 'Sign In'}</span>
                  </button>
                </div>
              </form>
            {:else if signedOutTab === 'register'}
              <form class="space-y-3" onsubmit={(e) => void handleRegisterAccount(e)} data-auth-register-form>
                <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                  <span>Display Name</span>
                  <input
                    type="text"
                    autocomplete="name"
                    required
                    data-auth-register-name
                    bind:value={registerName}
                    disabled={working}
                    placeholder="e.g., Jane Botanist"
                    class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                  />
                </label>

                <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                  <span>Email Address</span>
                  <input
                    type="email"
                    autocomplete="email"
                    required
                    data-auth-register-email
                    bind:value={registerEmail}
                    disabled={working}
                    placeholder="name@example.ca"
                    class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                  />
                </label>

                <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                  <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                    <span>Password</span>
                    <input
                      type="password"
                      autocomplete="new-password"
                      minlength={MIN_PASSWORD_LENGTH}
                      required
                      data-auth-register-password
                      bind:value={registerPassword}
                      disabled={working}
                      placeholder="At least 10 characters"
                      class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                    />
                  </label>
                  <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                    <span>Confirm Password</span>
                    <input
                      type="password"
                      autocomplete="new-password"
                      minlength={MIN_PASSWORD_LENGTH}
                      required
                      data-auth-register-confirm
                      bind:value={registerConfirmPassword}
                      disabled={working}
                      placeholder="Re-enter password"
                      class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                    />
                  </label>
                </div>

                <p
                  class="rounded border border-vpro-border bg-vpro-surface-subtle p-2.5 text-[11px] leading-relaxed text-vpro-ink-secondary"
                >
                  New accounts start as <strong class="text-vpro-navy">Read-only</strong> on BECMaster and can edit local
                  projects right away. Ask a BECMaster custodian to enable Staging (3-way merge) or Direct Edit access when
                  needed.
                </p>

                <div class="flex justify-end">
                  <button
                    type="submit"
                    data-auth-register-submit
                    disabled={working}
                    class="inline-flex items-center justify-center gap-1.5 rounded bg-vpro-navy px-4 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
                  >
                    <UserPlus size={14} aria-hidden="true" />
                    <span>{working ? 'Creating account...' : 'Create Account'}</span>
                  </button>
                </div>
              </form>
            {:else}
              {#if resetStep === 'request'}
                <form
                  class="space-y-3"
                  onsubmit={(e) => void handleRequestPasswordReset(e)}
                  data-auth-reset-request-form
                >
                  <p class="leading-relaxed text-vpro-ink-secondary">
                    Enter your account email and we will send an 8-character reset code. The code expires after 30
                    minutes.
                  </p>
                  <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                    <span>Email Address</span>
                    <input
                      type="email"
                      autocomplete="email"
                      required
                      data-auth-reset-email
                      bind:value={resetEmail}
                      disabled={working}
                      placeholder="name@example.ca"
                      class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                    />
                  </label>
                  <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
                    <button
                      type="button"
                      data-auth-has-code-link
                      disabled={working}
                      class="text-xs font-semibold text-vpro-navy underline hover:text-vpro-navy-dark disabled:opacity-50"
                      onclick={() => {
                        error = '';
                        resetStep = 'confirm';
                      }}
                    >
                      Already have a reset code?
                    </button>
                    <button
                      type="submit"
                      data-auth-reset-request-submit
                      disabled={working}
                      class="inline-flex items-center justify-center gap-1.5 rounded bg-vpro-navy px-4 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
                    >
                      <Mail size={14} aria-hidden="true" />
                      <span>{working ? 'Sending code...' : 'Send Reset Code'}</span>
                    </button>
                  </div>
                </form>
              {:else}
                <form
                  class="space-y-3"
                  onsubmit={(e) => void handleConfirmPasswordReset(e)}
                  data-auth-reset-confirm-form
                >
                  <p class="leading-relaxed text-vpro-ink-secondary">
                    Enter the 8-character code from your email and choose a new password (at least 10 characters). You
                    will be signed in right away.
                  </p>
                  <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                    <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                      <span>Email Address</span>
                      <input
                        type="email"
                        autocomplete="email"
                        required
                        data-auth-reset-email
                        bind:value={resetEmail}
                        disabled={working}
                        placeholder="name@example.ca"
                        class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                      />
                    </label>
                    <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                      <span>8-Character Reset Code</span>
                      <input
                        type="text"
                        autocomplete="one-time-code"
                        maxlength="8"
                        required
                        data-auth-reset-code
                        bind:value={resetCode}
                        disabled={working}
                        placeholder="ABCD2345"
                        class="rounded border border-vpro-border bg-white px-2.5 py-1.5 font-mono text-xs uppercase tracking-widest text-vpro-ink focus:border-vpro-navy focus:outline-none"
                      />
                    </label>
                  </div>
                  <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                    <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                      <span>New Password</span>
                      <input
                        type="password"
                        autocomplete="new-password"
                        minlength={MIN_PASSWORD_LENGTH}
                        required
                        data-auth-reset-password
                        bind:value={resetNewPassword}
                        disabled={working}
                        placeholder="At least 10 characters"
                        class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                      />
                    </label>
                    <label class="flex flex-col gap-1 text-[11px] font-semibold text-vpro-ink">
                      <span>Confirm New Password</span>
                      <input
                        type="password"
                        autocomplete="new-password"
                        minlength={MIN_PASSWORD_LENGTH}
                        required
                        data-auth-reset-confirm
                        bind:value={resetConfirmPassword}
                        disabled={working}
                        placeholder="Re-enter new password"
                        class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
                      />
                    </label>
                  </div>
                  <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
                    <button
                      type="button"
                      data-auth-reset-back
                      disabled={working}
                      class="text-xs font-semibold text-vpro-navy underline hover:text-vpro-navy-dark disabled:opacity-50"
                      onclick={() => {
                        error = '';
                        resetStep = 'request';
                      }}
                    >
                      Request a new code
                    </button>
                    <button
                      type="submit"
                      data-auth-reset-confirm-submit
                      disabled={working}
                      class="inline-flex items-center justify-center gap-1.5 rounded bg-vpro-navy px-4 py-2 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
                    >
                      <KeyRound size={14} aria-hidden="true" />
                      <span>{working ? 'Updating password...' : 'Reset Password & Sign In'}</span>
                    </button>
                  </div>
                </form>
              {/if}
            {/if}
          </section>

          {#if showOrganizationSignIn}
            <section
              aria-label="Organization Single Sign-On"
              data-auth-org-section
              class="space-y-2.5 rounded border border-vpro-border bg-vpro-surface-subtle p-3.5"
            >
              <div class="flex items-center gap-2 font-semibold text-vpro-navy">
                <ShieldCheck size={15} aria-hidden="true" />
                <span>Organization Single Sign-On</span>
              </div>
              <p class="leading-relaxed text-vpro-ink-secondary">
                Sign in through your organization directory if your team uses single sign-on.
              </p>
              <div class="flex flex-wrap items-center gap-2">
                <label for="auth-provider-hint" class="sr-only">Organization account type</label>
                <select
                  id="auth-provider-hint"
                  bind:value={providerHint}
                  disabled={working}
                  class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink"
                >
                  <option value="">Choose at organization login</option>
                  <option value="idir">Staff account</option>
                  <option value="bceidbusiness">Partner organization account</option>
                </select>
                <button
                  type="button"
                  data-auth-org-signin
                  disabled={working}
                  class="inline-flex flex-1 items-center justify-center gap-1.5 rounded border border-vpro-navy bg-white px-3 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-navy-tint disabled:opacity-50"
                  onclick={() => void handleOrganizationSignIn()}
                >
                  <LogIn size={13} aria-hidden="true" />
                  <span>{working ? 'Waiting for sign-in...' : 'Sign in with Organization Account'}</span>
                </button>
              </div>
              {#if pendingAuthUrl}
                <div class="rounded border border-vpro-border bg-white p-2.5 text-[11px]">
                  <div class="font-semibold text-vpro-navy">Browser did not open automatically</div>
                  <p class="mt-0.5 text-vpro-ink-secondary">Open this sign-in address in your web browser:</p>
                  <div class="mt-1 break-all font-mono text-[10px] text-vpro-ink">{pendingAuthUrl}</div>
                </div>
              {/if}
            </section>
          {/if}

          {#if showDevFallback}
            <section
              aria-label="Dev Evaluation Sign-In"
              data-auth-dev-section
              class="space-y-2.5 rounded border border-dashed border-vpro-navy/40 bg-vpro-canvas p-3.5"
            >
              <div class="font-semibold text-vpro-navy">Dev Evaluation Sign-In</div>
              <p class="text-[11px] leading-relaxed text-vpro-ink-secondary">
                Available in local development builds when VPro account sign-in is not configured. Pick a name and role
                to test edit locking locally.
              </p>
              <form class="space-y-2.5" onsubmit={(e) => void handleDevSignIn(e)}>
                <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  <label class="flex flex-col gap-1 text-[11px] font-medium text-vpro-ink">
                    <span>Display Name</span>
                    <input
                      type="text"
                      data-auth-dev-name
                      bind:value={devDisplayName}
                      disabled={working}
                      placeholder="Field Ecologist"
                      class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink"
                    />
                  </label>
                  <label class="flex flex-col gap-1 text-[11px] font-medium text-vpro-ink">
                    <span>Evaluation Role</span>
                    <select
                      data-auth-dev-role
                      bind:value={devRole}
                      disabled={working}
                      class="rounded border border-vpro-border bg-white px-2.5 py-1.5 text-xs text-vpro-ink"
                    >
                      {#each ROLE_CATALOG as item (item.value)}
                        <option value={item.value}>{item.label}</option>
                      {/each}
                    </select>
                  </label>
                </div>
                <p class="text-[11px] text-vpro-ink-secondary">
                  {ROLE_CATALOG.find((r) => r.value === devRole)?.description}
                </p>
                <button
                  type="submit"
                  data-auth-dev-signin
                  disabled={working}
                  class="inline-flex items-center gap-1.5 rounded border border-vpro-navy bg-white px-3 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-navy-tint disabled:opacity-50"
                >
                  <Unlock size={13} aria-hidden="true" />
                  <span>{working ? 'Signing in...' : 'Sign In (Dev Evaluation)'}</span>
                </button>
              </form>
            </section>
          {/if}
        {/if}
      </div>
    </div>
  </div>
{/if}
