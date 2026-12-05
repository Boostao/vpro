<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { KeyRound, Users } from '@lucide/svelte';
  import { ContextService } from '../../bindings/github.com/boostao/vpro/app';
  import type { AuthSessionSummary } from '../shell/AuthSignInModal.svelte';
  import AuthUsersAdminPanel, { type AuthUsersAdminPort } from './AuthUsersAdminPanel.svelte';
  import {
    formatCloudRoleLabel,
    formatCloudServerLabel,
    isVProAccountCloudMode,
    isVproCustodianAccount,
    resolveDefaultCloudRoleMode,
    shouldShowSignedInCloudDatabaseNotice,
    type CloudConfigStatus,
    type CloudConnectionReport,
    type CloudRoleMode,
    type PullStandardsResult,
  } from './cloudSyncWorkbench';

  interface Props {
    busy: boolean;
    operationHeld: boolean;
    activeRoleMode: CloudRoleMode;
    configStatus: CloudConfigStatus | null;
    connectionReport: CloudConnectionReport | null;
    pullStandardsResult: PullStandardsResult | null;
    selectedRoleMode: CloudRoleMode;
    overrideHost: string;
    overridePort: string | number | null | undefined;
    overrideDatabase: string;
    overrideSslMode: string;
    overrideUser: string;
    overridePassword: string;
    overrideAdminUser: string;
    overrideAdminPassword: string;
    authSession?: AuthSessionSummary | null;
    authAdminPort?: AuthUsersAdminPort;
    initialUsersPanelOpen?: boolean;
    onSwitchRoleAndConnect: () => void;
    onSyncProvincialStandards: () => void;
    onApplySessionConfig: (clearOverrides: boolean) => void;
  }

  let {
    busy,
    operationHeld,
    activeRoleMode,
    configStatus,
    connectionReport,
    pullStandardsResult,
    selectedRoleMode = $bindable(),
    overrideHost = $bindable(),
    overridePort = $bindable(),
    overrideDatabase = $bindable(),
    overrideSslMode = $bindable(),
    overrideUser = $bindable(),
    overridePassword = $bindable(),
    overrideAdminUser = $bindable(),
    overrideAdminPassword = $bindable(),
    authSession = undefined,
    authAdminPort = undefined,
    initialUsersPanelOpen = false,
    onSwitchRoleAndConnect,
    onSyncProvincialStandards,
    onApplySessionConfig,
  }: Props = $props();

  let loadedAuthSession = $state<AuthSessionSummary | null>(null);
  let usersPanelOpen = $state(untrack(() => initialUsersPanelOpen));
  let userSelectedRole = $state(false);
  let authSeq = 0;
  let destroyed = false;

  const effectiveAuthSession = $derived<AuthSessionSummary | null>(
    authSession !== undefined ? authSession : loadedAuthSession
  );

  const isVproCustodian = $derived(isVproCustodianAccount(effectiveAuthSession));

  const isVProAccountMode = $derived(isVProAccountCloudMode(configStatus));

  const vproServerLabel = $derived(
    formatCloudServerLabel(configStatus?.serverUrl ?? effectiveAuthSession?.authServerUrl)
  );

  const effectiveVProRole = $derived(
    (connectionReport?.connected ? connectionReport.activeRoleMode : undefined) ||
      configStatus?.vproAccountRole ||
      effectiveAuthSession?.role ||
      ''
  );

  const headerRoleLabel = $derived(formatCloudRoleLabel(activeRoleMode, effectiveVProRole, isVProAccountMode));

  const showUsersAndRolesControl = $derived(isVproCustodian || activeRoleMode === 'custodian');

  const showSignedInDatabaseNotice = $derived(
    shouldShowSignedInCloudDatabaseNotice(effectiveAuthSession, configStatus, connectionReport)
  );

  $effect(() => {
    const currentRole = untrack(() => selectedRoleMode);
    const nextRole = resolveDefaultCloudRoleMode({
      authSession: effectiveAuthSession,
      configStatus,
      currentRoleMode: currentRole,
      userSelectedRole,
    });
    if (nextRole !== currentRole) {
      selectedRoleMode = nextRole;
    }
  });

  async function refreshVproAuthSession() {
    if (destroyed || authSession !== undefined) return;
    const seq = ++authSeq;
    try {
      const fn = (ContextService as unknown as { GetAuthSession?: () => Promise<AuthSessionSummary> })?.GetAuthSession;
      if (typeof fn !== 'function') return;
      const next = await fn();
      if (destroyed || seq !== authSeq || authSession !== undefined) return;
      loadedAuthSession = next ?? null;
    } catch {
      // Non-fatal: cloud sync remains usable even if VPro account session check fails.
    }
  }

  function openVproSignIn() {
    if (typeof window !== 'undefined' && typeof CustomEvent !== 'undefined') {
      window.dispatchEvent(new CustomEvent('vpro:open-signin'));
    }
  }

  onMount(() => {
    void refreshVproAuthSession();
    const handleAuthChanged = () => {
      void refreshVproAuthSession();
    };
    if (typeof window !== 'undefined') {
      window.addEventListener('vpro:auth-changed', handleAuthChanged);
    }
    return () => {
      destroyed = true;
      authSeq += 1;
      if (typeof window !== 'undefined') {
        window.removeEventListener('vpro:auth-changed', handleAuthChanged);
      }
    };
  });
</script>

<section
  class="overflow-hidden rounded border border-vpro-border bg-white shadow-sm"
  aria-label="Cloud Connection and Session Role"
>
  <div class="border-b-[3px] border-b-vpro-gold bg-vpro-navy px-4 py-3 text-white">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-vpro-gold">Cloud BECMaster Sync</span>
        {#if connectionReport?.connected}
          <span
            class="rounded bg-vpro-success px-2 py-0.5 text-xs font-semibold text-white"
            data-cloud-status-badge="connected"
          >
            Connected ({connectionReport.latencyMs} ms)
          </span>
        {:else}
          <span
            class="rounded bg-slate-700 px-2 py-0.5 text-xs font-semibold text-vpro-ink-muted"
            data-cloud-status-badge="offline"
          >
            Offline / Unprobed
          </span>
        {/if}
        <span
          class="rounded bg-vpro-gold px-2 py-0.5 text-xs font-bold text-vpro-navy"
          data-cloud-role-badge={activeRoleMode}
        >
          {headerRoleLabel}
        </span>
        <span
          class="rounded border border-vpro-border-strong/50 bg-vpro-navy-dark px-2 py-0.5 font-mono text-[11px] text-vpro-ink-muted"
          data-cloud-env-indicator
        >
          {#if isVProAccountMode}
            VPro Account ({vproServerLabel})
          {:else if configStatus?.sessionOverride}
            Session Override ({configStatus.configSource})
          {:else if configStatus?.envFileDetected}
            becmaster.env detected ({configStatus.configSource})
          {:else if configStatus}
            Source: {configStatus.configSource || 'unconfigured'}
          {:else}
            Local config unprobed
          {/if}
        </span>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        {#if !isVProAccountMode}
          <label class="sr-only" for="cloud-role-mode-select">Active Cloud Role</label>
          <select
            id="cloud-role-mode-select"
            class="rounded border border-vpro-border-strong bg-white px-2.5 py-1.5 text-xs font-semibold text-vpro-navy"
            bind:value={selectedRoleMode}
            onchange={() => {
              userSelectedRole = true;
            }}
            disabled={busy || operationHeld}
          >
            <option value="contributor">Role: Contributor</option>
            <option value="custodian">Role: Custodian Admin</option>
          </select>
        {/if}
        {#if showUsersAndRolesControl}
          <button
            type="button"
            data-cloud-users-toggle
            aria-expanded={usersPanelOpen}
            class="inline-flex items-center gap-1.5 rounded border px-3 py-1.5 text-xs font-semibold {usersPanelOpen
              ? 'border-vpro-gold bg-white text-vpro-navy'
              : 'border-vpro-gold/70 bg-vpro-navy-dark text-white hover:bg-vpro-ink'}"
            onclick={() => {
              usersPanelOpen = !usersPanelOpen;
            }}
          >
            <Users size={13} aria-hidden="true" />
            <span>Users &amp; Roles</span>
          </button>
        {/if}
        <button
          type="button"
          disabled={busy || operationHeld}
          class="rounded border border-vpro-gold bg-vpro-gold px-3 py-1.5 text-xs font-bold text-vpro-navy hover:bg-amber-400 disabled:opacity-50"
          onclick={onSwitchRoleAndConnect}
        >
          Test Connection / Refresh Cloud Status
        </button>
        <button
          type="button"
          disabled={busy || operationHeld}
          class="rounded border border-white/70 bg-vpro-navy-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-vpro-ink disabled:opacity-50"
          onclick={onSyncProvincialStandards}
        >
          Sync Provincial Standards
        </button>
      </div>
    </div>
  </div>

  <!-- Cloud Counters & Telemetry Strip -->
  <div
    class="grid grid-cols-2 gap-2 border-b border-vpro-border bg-vpro-surface-subtle px-4 py-2.5 text-xs sm:grid-cols-5"
  >
    <div>
      <div class="text-[11px] text-vpro-ink-secondary">BECMaster Plots</div>
      <div class="font-mono text-sm font-bold text-vpro-navy">
        {connectionReport ? connectionReport.becmasterPlotCount.toLocaleString() : '—'}
      </div>
    </div>
    <div>
      <div class="text-[11px] text-vpro-ink-secondary">BECMaster Veg Rows</div>
      <div class="font-mono text-sm font-bold text-vpro-navy">
        {connectionReport ? connectionReport.becmasterVegCount.toLocaleString() : '—'}
      </div>
    </div>
    <div>
      <div class="text-[11px] text-vpro-ink-secondary">Pending Staging Queue</div>
      <div class="font-mono text-sm font-bold text-vpro-navy">
        {connectionReport ? connectionReport.pendingSubmissionCount : '—'}
      </div>
    </div>
    <div>
      <div class="text-[11px] text-vpro-ink-secondary">Dated Snapshots</div>
      <div class="font-mono text-sm font-bold text-vpro-navy">
        {connectionReport
          ? `${connectionReport.snapshotCount}${connectionReport.latestSnapshotTag ? ` (${connectionReport.latestSnapshotTag})` : ''}`
          : '—'}
      </div>
    </div>
    <div>
      <div class="text-[11px] text-vpro-ink-secondary">Provincial Standards</div>
      <div class="font-mono text-xs font-semibold text-vpro-navy">
        {#if connectionReport?.activeStandardsRelease}
          {connectionReport.activeStandardsRelease} (BEC v{connectionReport.activeBecVersion ?? '?'} / Taxa v{connectionReport.activeTaxonomyVersion ??
            '?'})
        {:else if pullStandardsResult}
          {pullStandardsResult.releaseId} (BEC v{pullStandardsResult.becVersion} / Taxa v{pullStandardsResult.taxonomyVersion})
        {:else}
          —
        {/if}
      </div>
    </div>
  </div>

  {#if showUsersAndRolesControl && usersPanelOpen}
    <div class="border-b border-vpro-border bg-white p-4" data-cloud-users-admin-panel>
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 class="m-0 text-sm font-semibold text-vpro-navy">VPro Users &amp; Roles</h3>
          <p class="m-0 text-[11px] text-vpro-ink-secondary">
            Assign Read-only, Staging (3-way merge), or Direct Edit &amp; Admin access across desktop and web accounts.
          </p>
        </div>
        <button
          type="button"
          class="rounded border border-vpro-border bg-white px-2.5 py-1 text-xs font-semibold text-vpro-ink hover:bg-vpro-surface-subtle"
          onclick={() => {
            usersPanelOpen = false;
          }}
        >
          Hide Panel
        </button>
      </div>

      {#if isVproCustodian}
        <AuthUsersAdminPanel
          port={authAdminPort}
          currentUserId={effectiveAuthSession?.userId ?? ''}
          currentUserEmail={effectiveAuthSession?.email ?? ''}
        />
      {:else}
        <div
          class="flex flex-wrap items-center justify-between gap-3 rounded border border-vpro-gold bg-vpro-warning-bg p-3 text-xs"
          data-cloud-users-signin-prompt
        >
          <p class="m-0 text-vpro-ink">
            Sign in with a VPro account that has <strong class="text-vpro-navy">Direct Edit &amp; Admin</strong> access to
            view and update user roles.
          </p>
          <button
            type="button"
            data-cloud-open-signin
            class="inline-flex items-center gap-1.5 rounded bg-vpro-navy px-3 py-1.5 text-xs font-semibold text-white hover:bg-vpro-navy-dark"
            onclick={openVproSignIn}
          >
            <KeyRound size={13} aria-hidden="true" />
            <span>Sign In to VPro Account</span>
          </button>
        </div>
      {/if}
    </div>
  {/if}

  {#if isVProAccountMode}
    <div
      class="border-b border-vpro-border border-l-4 border-l-vpro-success bg-vpro-surface-subtle px-4 py-2.5 text-xs text-vpro-ink"
      role="status"
      data-cloud-vpro-account-banner
    >
      <p class="m-0">
        <strong class="text-vpro-navy">VPro Account Cloud Sync</strong>
        (<span class="font-mono text-[11px]">{vproServerLabel}</span> &middot;
        <strong class="text-vpro-navy">{headerRoleLabel}</strong>): Cloud BECMaster Sync uses your signed-in VPro
        Account automatically — no
        <code class="font-mono text-[11px]">becmaster.env</code> file or separate database password is needed.
        {#if !connectionReport?.connected}
          Click <strong class="text-vpro-navy">Test Connection / Refresh Cloud Status</strong> to check live server status.
        {/if}
      </p>
    </div>
  {:else if showSignedInDatabaseNotice}
    <div
      class="border-b border-vpro-border border-l-4 border-l-vpro-navy bg-vpro-surface-subtle px-4 py-2.5 text-xs text-vpro-ink"
      role="status"
      data-cloud-pg-credentials-notice
    >
      <p class="m-0">
        <strong class="text-vpro-navy">Signed in with your VPro Account:</strong>
        Your VPro Account manages app sign-in, local editing, and Users &amp; Roles. Cloud BECMaster Sync currently requires
        separate PostgreSQL database credentials — enter your server and database login under
        <strong class="text-vpro-navy">Session Credential Override</strong> below, or save them in
        <code class="font-mono text-[11px]">becmaster.env</code>.
      </p>
    </div>
  {/if}

  <!-- Collapsible Advanced Direct PostgreSQL Override Panel -->
  <details class="px-4 py-2.5 text-xs" data-session-override-panel>
    <summary class="cursor-pointer font-semibold text-vpro-navy select-none">
      Advanced: Direct PostgreSQL Connection (Optional — Session Credential Override, Never Saved to Disk)
    </summary>
    <div class="mt-3 space-y-3 border-t border-vpro-border pt-3">
      <p class="text-xs text-vpro-ink-secondary">
        {#if isVProAccountMode}
          Your VPro Account connects to Cloud BECMaster Sync automatically. Only enter direct PostgreSQL credentials
          here if you need to connect to a separate database server for this desktop session.
        {:else if configStatus?.sessionOverride && effectiveAuthSession?.signedIn}
          Direct PostgreSQL session override is active. Click <strong>Clear Session Override</strong> to return to
          {'automatic VPro Account Cloud Sync.'}
        {:else}
          Credentials entered here apply strictly to the current desktop session and are never written to local
          configuration files or echoed after submission.
        {/if}
      </p>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-4">
        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="cloud-override-host">
            Server Host
          </label>
          <input
            id="cloud-override-host"
            type="text"
            autocomplete="off"
            class="w-full rounded border border-vpro-border p-1.5 font-mono text-xs"
            bind:value={overrideHost}
            disabled={busy || operationHeld}
            placeholder="Hostname or IPv4/IPv6"
          />
        </div>
        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="cloud-override-port">Port</label>
          <input
            id="cloud-override-port"
            type="number"
            min="1"
            max="65535"
            autocomplete="off"
            class="w-full rounded border border-vpro-border p-1.5 font-mono text-xs"
            bind:value={overridePort}
            disabled={busy || operationHeld}
          />
        </div>
        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="cloud-override-db">Database</label>
          <input
            id="cloud-override-db"
            type="text"
            autocomplete="off"
            class="w-full rounded border border-vpro-border p-1.5 font-mono text-xs"
            bind:value={overrideDatabase}
            disabled={busy || operationHeld}
            placeholder="becmaster"
          />
        </div>
        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="cloud-override-ssl">SSL Mode</label>
          <select
            id="cloud-override-ssl"
            class="w-full rounded border border-vpro-border p-1.5 text-xs"
            bind:value={overrideSslMode}
            disabled={busy || operationHeld}
          >
            <option value="require">require</option>
            <option value="verify-full">verify-full</option>
            <option value="verify-ca">verify-ca</option>
            <option value="prefer">prefer</option>
            <option value="disable">disable</option>
          </select>
        </div>
      </div>

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-4">
        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="cloud-override-user">
            Contributor User
          </label>
          <input
            id="cloud-override-user"
            type="text"
            autocomplete="off"
            class="w-full rounded border border-vpro-border p-1.5 font-mono text-xs"
            bind:value={overrideUser}
            disabled={busy || operationHeld}
          />
        </div>
        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="cloud-override-password">
            Contributor Password
          </label>
          <input
            id="cloud-override-password"
            type="password"
            autocomplete="off"
            class="w-full rounded border border-vpro-border p-1.5 font-mono text-xs"
            bind:value={overridePassword}
            disabled={busy || operationHeld}
          />
        </div>
        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="cloud-override-admin-user">
            Custodian Admin User
          </label>
          <input
            id="cloud-override-admin-user"
            type="text"
            autocomplete="off"
            class="w-full rounded border border-vpro-border p-1.5 font-mono text-xs"
            bind:value={overrideAdminUser}
            disabled={busy || operationHeld}
          />
        </div>
        <div class="space-y-1">
          <label class="block text-xs font-semibold text-vpro-ink-secondary" for="cloud-override-admin-password">
            Custodian Admin Password
          </label>
          <input
            id="cloud-override-admin-password"
            type="password"
            autocomplete="off"
            class="w-full rounded border border-vpro-border p-1.5 font-mono text-xs"
            bind:value={overrideAdminPassword}
            disabled={busy || operationHeld}
          />
        </div>
      </div>

      <div class="flex flex-wrap gap-2">
        <button
          type="button"
          disabled={busy || operationHeld}
          class="rounded bg-vpro-navy px-3 py-1.5 text-xs font-semibold text-white hover:bg-vpro-navy-dark disabled:opacity-50"
          onclick={() => onApplySessionConfig(false)}
        >
          Apply Session Override
        </button>
        <button
          type="button"
          disabled={busy || operationHeld}
          class="rounded border border-vpro-border bg-white px-3 py-1.5 text-xs font-semibold text-vpro-ink hover:bg-vpro-canvas disabled:opacity-50"
          onclick={() => onApplySessionConfig(true)}
        >
          Clear Session Override
        </button>
      </div>
    </div>
  </details>
</section>
