<script lang="ts">
  import { Lock, LogOut, ShieldCheck, Unlock, Users, Wifi, WifiOff } from '@lucide/svelte';
  import type { EditLockState } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
  import AuthUsersAdminPanel, { type AuthUsersAdminPort } from '../admin/AuthUsersAdminPanel.svelte';
  import type { AuthSessionSummary, SignedInTab } from './authSignInPort';

  let {
    mode,
    session,
    lockStatus,
    isLocked,
    isCustodian,
    signedInTab = $bindable(),
    signedInName,
    signedInEmail,
    signedInRole,
    canEditLocal,
    canEditBecMaster,
    canPushToStaging,
    working,
    adminPort,
    formatRoleLabel,
    describeRoleSummary,
    onSignOut,
  }: {
    mode: 'desktop' | 'web';
    session: AuthSessionSummary | null;
    lockStatus: EditLockState | null;
    isLocked: boolean;
    isCustodian: boolean;
    signedInTab: SignedInTab;
    signedInName: string;
    signedInEmail: string;
    signedInRole: string;
    canEditLocal: boolean;
    canEditBecMaster: boolean;
    canPushToStaging: boolean;
    working: boolean;
    adminPort: AuthUsersAdminPort;
    formatRoleLabel: (role: string) => string;
    describeRoleSummary: (role: string) => string;
    onSignOut: () => void;
  } = $props();
</script>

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
      class="inline-flex items-center gap-1.5 rounded px-3 py-1.5 text-xs font-semibold {signedInTab === 'account'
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
      class="inline-flex items-center gap-1.5 rounded px-3 py-1.5 text-xs font-semibold {signedInTab === 'users'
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
            <span class="rounded bg-vpro-navy px-2 py-0.5 text-[11px] font-semibold text-white" data-auth-role-badge>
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
        onclick={onSignOut}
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
