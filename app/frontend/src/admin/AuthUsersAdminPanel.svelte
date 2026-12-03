<script module lang="ts">
  export interface AuthUserRecord {
    id: string;
    email: string;
    displayName: string;
    role: string;
    disabled: boolean;
    emailVerified: boolean;
    createdAt: string;
    lastLoginAt: string;
  }

  export interface AuthUsersAdminPort {
    ListAuthUsers: (query: string) => Promise<AuthUserRecord[]>;
    UpdateAuthUserRole: (userID: string, role: string) => Promise<AuthUserRecord>;
    SetAuthUserDisabled: (userID: string, disabled: boolean) => Promise<AuthUserRecord>;
  }
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import { Loader2, RefreshCw, Search, ShieldCheck, UserCheck, UserX } from '@lucide/svelte';
  import { ContextService } from '../../bindings/github.com/boostao/vpro/app';
  import { formatError } from '../shared/readRequests';
  import { notifications } from '../shell/notificationService.svelte';

  type RuntimeContextAuthAdminService = {
    ListAuthUsers?: (query: string) => Promise<AuthUserRecord[]>;
    UpdateAuthUserRole?: (userID: string, role: string) => Promise<AuthUserRecord>;
    SetAuthUserDisabled?: (userID: string, disabled: boolean) => Promise<AuthUserRecord>;
  };

  function runtimeContextAdmin(): RuntimeContextAuthAdminService {
    return ContextService as unknown as RuntimeContextAuthAdminService;
  }

  const defaultAdminPort: AuthUsersAdminPort = {
    ListAuthUsers: (query: string) => {
      const fn = runtimeContextAdmin().ListAuthUsers;
      if (typeof fn !== 'function') {
        return Promise.reject(new Error('User directory management is not available in this build.'));
      }
      return fn(query);
    },
    UpdateAuthUserRole: (userID: string, role: string) => {
      const fn = runtimeContextAdmin().UpdateAuthUserRole;
      if (typeof fn !== 'function') {
        return Promise.reject(new Error('Updating user roles is not available in this build.'));
      }
      return fn(userID, role);
    },
    SetAuthUserDisabled: (userID: string, disabled: boolean) => {
      const fn = runtimeContextAdmin().SetAuthUserDisabled;
      if (typeof fn !== 'function') {
        return Promise.reject(new Error('Updating account status is not available in this build.'));
      }
      return fn(userID, disabled);
    },
  };

  const ASSIGNABLE_ROLES: ReadonlyArray<{ value: string; label: string; description: string }> = [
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

  let {
    port = defaultAdminPort,
    currentUserId = '',
    currentUserEmail = '',
    autoLoad = true,
    compact = false,
    initialUsers = null,
    onUsersChanged,
  }: {
    port?: AuthUsersAdminPort;
    currentUserId?: string;
    currentUserEmail?: string;
    autoLoad?: boolean;
    compact?: boolean;
    initialUsers?: AuthUserRecord[] | null;
    onUsersChanged?: (users: AuthUserRecord[]) => void;
  } = $props();

  let users = $state<AuthUserRecord[]>(untrack(() => (Array.isArray(initialUsers) ? [...initialUsers] : [])));
  let loadedOnce = $state(untrack(() => Array.isArray(initialUsers)));
  let searchQuery = $state('');
  let loading = $state(false);
  let error = $state('');
  let notice = $state('');
  let savingRows = $state<Record<string, boolean>>({});
  let loadGen = 0;

  function normalizeRole(role: string): string {
    return (role || 'viewer').trim().toLowerCase();
  }

  function formatRoleLabel(role: string): string {
    switch (normalizeRole(role)) {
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

  function describeRole(role: string): string {
    const normalized = normalizeRole(role);
    const found = ASSIGNABLE_ROLES.find((entry) => entry.value === normalized);
    if (found) return found.description;
    if (normalized === 'regional_ecologist') {
      return 'Edit local projects and submit updates to staging for review.';
    }
    return 'Edit your own local projects; read-only access to BECMaster.';
  }

  function isCurrentAccount(user: AuthUserRecord): boolean {
    const curId = currentUserId.trim();
    if (curId && user.id.trim() === curId) return true;
    const curEmail = currentUserEmail.trim().toLowerCase();
    if (curEmail && user.email.trim().toLowerCase() === curEmail) return true;
    return false;
  }

  function isRowSaving(userId: string): boolean {
    return Boolean(savingRows[userId]);
  }

  function setRowSaving(userId: string, active: boolean) {
    if (active) {
      savingRows = { ...savingRows, [userId]: true };
    } else {
      const next = { ...savingRows };
      delete next[userId];
      savingRows = next;
    }
  }

  function formatLastSignIn(raw: string): string {
    const trimmed = (raw || '').trim();
    if (!trimmed) return 'Never';
    const parsed = new Date(trimmed);
    if (Number.isNaN(parsed.getTime())) return trimmed;
    const year = parsed.getFullYear();
    const month = String(parsed.getMonth() + 1).padStart(2, '0');
    const day = String(parsed.getDate()).padStart(2, '0');
    const hours = String(parsed.getHours()).padStart(2, '0');
    const minutes = String(parsed.getMinutes()).padStart(2, '0');
    return `${year}-${month}-${day} ${hours}:${minutes}`;
  }

  const filteredUsers = $derived.by(() => {
    const needle = searchQuery.trim().toLowerCase();
    if (!needle) return users;
    return users.filter(
      (user) =>
        (user.displayName || '').toLowerCase().includes(needle) ||
        (user.email || '').toLowerCase().includes(needle) ||
        formatRoleLabel(user.role).toLowerCase().includes(needle)
    );
  });

  const summaryCounts = $derived.by(() => {
    let readOnly = 0;
    let staging = 0;
    let directEdit = 0;
    for (const user of users) {
      const role = normalizeRole(user.role);
      if (role === 'custodian') directEdit += 1;
      else if (role === 'contributor' || role === 'regional_ecologist') staging += 1;
      else readOnly += 1;
    }
    return {
      total: users.length,
      readOnly,
      staging,
      directEdit,
    };
  });

  async function loadUsers(queryOverride?: string) {
    const gen = ++loadGen;
    const query = String($state.snapshot(queryOverride ?? searchQuery) ?? '').trim();
    loading = true;
    error = '';
    try {
      const result = await port.ListAuthUsers(query);
      if (gen !== loadGen) return;
      users = Array.isArray(result) ? result : [];
      loadedOnce = true;
      onUsersChanged?.(users);
    } catch (cause) {
      if (gen !== loadGen) return;
      error = `Could not load user accounts: ${formatError(cause)}`;
    } finally {
      if (gen === loadGen) {
        loading = false;
      }
    }
  }

  async function handleSearchSubmit(event: SubmitEvent) {
    event.preventDefault();
    notice = '';
    await loadUsers();
  }

  async function handleRoleChange(user: AuthUserRecord, nextRole: string, selectEl?: HTMLSelectElement) {
    const targetRole = String(nextRole ?? '').trim();
    if (!targetRole || targetRole === user.role) return;
    if (isCurrentAccount(user)) {
      if (selectEl) selectEl.value = user.role;
      error = 'You cannot change the role on your own current account.';
      return;
    }
    if (isRowSaving(user.id)) return;

    const uid = String($state.snapshot(user.id));
    setRowSaving(uid, true);
    error = '';
    notice = '';
    try {
      const updated = await port.UpdateAuthUserRole(uid, targetRole);
      users = users.map((row) => (row.id === updated.id ? updated : row));
      onUsersChanged?.(users);
      const label = formatRoleLabel(updated.role);
      notice = `Updated ${updated.displayName || updated.email} to ${label}.`;
      notifications?.success?.('User role updated', notice, { source: 'Access', toast: true });
    } catch (cause) {
      if (selectEl) selectEl.value = user.role;
      error = `Could not update role for ${user.displayName || user.email}: ${formatError(cause)}`;
      notifications?.error?.('Role update failed', error, { source: 'Access', toast: true });
    } finally {
      setRowSaving(uid, false);
    }
  }

  async function handleToggleDisabled(user: AuthUserRecord) {
    if (isCurrentAccount(user)) {
      error = 'You cannot disable your own current account.';
      return;
    }
    if (isRowSaving(user.id)) return;

    const uid = String($state.snapshot(user.id));
    const nextDisabled = !user.disabled;
    setRowSaving(uid, true);
    error = '';
    notice = '';
    try {
      const updated = await port.SetAuthUserDisabled(uid, nextDisabled);
      users = users.map((row) => (row.id === updated.id ? updated : row));
      onUsersChanged?.(users);
      notice = updated.disabled
        ? `Disabled ${updated.displayName || updated.email}. Active sessions have been signed out.`
        : `Re-enabled ${updated.displayName || updated.email}.`;
      notifications?.success?.(updated.disabled ? 'Account disabled' : 'Account enabled', notice, {
        source: 'Access',
        toast: true,
      });
    } catch (cause) {
      error = `Could not update status for ${user.displayName || user.email}: ${formatError(cause)}`;
      notifications?.error?.('Account status update failed', error, { source: 'Access', toast: true });
    } finally {
      setRowSaving(uid, false);
    }
  }

  $effect(() => {
    if (!autoLoad) return;
    void port;
    untrack(() => {
      if (!loadedOnce) {
        void loadUsers('');
      }
    });
  });
</script>

<section class="space-y-3 text-xs text-vpro-ink" data-auth-users-admin-panel aria-label="Users and Roles Management">
  <div class="grid grid-cols-2 gap-2 sm:grid-cols-4" data-auth-admin-summary>
    <div class="rounded border border-vpro-border bg-vpro-surface-subtle px-2.5 py-2">
      <div class="text-[10px] font-semibold uppercase tracking-wide text-vpro-ink-secondary">Total</div>
      <div class="font-mono text-sm font-bold text-vpro-navy tabular-nums" data-auth-count-total>
        {summaryCounts.total}
      </div>
    </div>
    <div class="rounded border border-vpro-border bg-vpro-surface-subtle px-2.5 py-2">
      <div class="text-[10px] font-semibold uppercase tracking-wide text-vpro-ink-secondary">Read-only</div>
      <div class="font-mono text-sm font-bold text-vpro-ink tabular-nums" data-auth-count-readonly>
        {summaryCounts.readOnly}
      </div>
    </div>
    <div class="rounded border border-vpro-border bg-vpro-surface-subtle px-2.5 py-2">
      <div class="text-[10px] font-semibold uppercase tracking-wide text-vpro-ink-secondary">Staging</div>
      <div class="font-mono text-sm font-bold text-vpro-navy tabular-nums" data-auth-count-staging>
        {summaryCounts.staging}
      </div>
    </div>
    <div class="rounded border border-vpro-border bg-vpro-surface-subtle px-2.5 py-2">
      <div class="text-[10px] font-semibold uppercase tracking-wide text-vpro-ink-secondary">Direct Edit</div>
      <div class="font-mono text-sm font-bold text-vpro-success tabular-nums" data-auth-count-custodian>
        {summaryCounts.directEdit}
      </div>
    </div>
  </div>

  <form
    class="flex flex-wrap items-center gap-2"
    onsubmit={(e) => void handleSearchSubmit(e)}
    aria-label="Filter user accounts"
  >
    <label for="auth-admin-user-search" class="sr-only">Search users by name or email</label>
    <div class="relative min-w-[180px] flex-1">
      <Search
        size={13}
        class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-vpro-ink-secondary"
        aria-hidden="true"
      />
      <input
        id="auth-admin-user-search"
        type="search"
        data-auth-admin-search
        bind:value={searchQuery}
        placeholder="Search by name or email..."
        class="w-full rounded border border-vpro-border bg-white py-1.5 pr-2.5 pl-7 text-xs text-vpro-ink focus:border-vpro-navy focus:outline-none"
      />
    </div>
    <button
      type="button"
      data-auth-admin-refresh
      disabled={loading}
      onclick={() => {
        notice = '';
        void loadUsers();
      }}
      class="inline-flex items-center gap-1.5 rounded border border-vpro-navy bg-white px-2.5 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-surface-subtle disabled:opacity-50"
    >
      <RefreshCw size={13} class={loading ? 'animate-spin' : ''} aria-hidden="true" />
      <span>{loading ? 'Refreshing...' : 'Refresh'}</span>
    </button>
  </form>

  {#if error}
    <p role="alert" class="rounded border border-vpro-error bg-red-50 p-2.5 text-vpro-error" data-auth-admin-error>
      {error}
    </p>
  {/if}

  {#if notice}
    <p
      role="status"
      class="rounded border border-vpro-navy/30 bg-vpro-canvas p-2.5 text-vpro-navy"
      data-auth-admin-notice
    >
      {notice}
    </p>
  {/if}

  <div class="overflow-x-auto rounded border border-vpro-border bg-white">
    <table
      class="w-full border-collapse text-left text-xs"
      data-auth-admin-table
      aria-label="VPro user accounts and roles"
    >
      <thead class="border-b border-vpro-border bg-vpro-surface-subtle text-[11px] font-semibold text-vpro-navy">
        <tr>
          <th scope="col" class={compact ? 'px-2.5 py-2' : 'px-3 py-2'}>Account</th>
          <th scope="col" class={compact ? 'px-2.5 py-2' : 'px-3 py-2'}>Role</th>
          <th scope="col" class={compact ? 'px-2.5 py-2' : 'px-3 py-2'}>Status</th>
          <th scope="col" class={compact ? 'px-2.5 py-2' : 'px-3 py-2'}>Last Sign-In</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-vpro-border">
        {#if loading && users.length === 0}
          <tr>
            <td colspan="4" class="px-3 py-6 text-center text-vpro-ink-secondary">
              <span class="inline-flex items-center gap-2" role="status">
                <Loader2 size={14} class="animate-spin text-vpro-navy" aria-hidden="true" />
                <span>Loading VPro user accounts...</span>
              </span>
            </td>
          </tr>
        {:else if filteredUsers.length === 0}
          <tr>
            <td colspan="4" class="px-3 py-6 text-center text-vpro-ink-secondary" data-auth-admin-empty>
              {users.length === 0 ? 'No user accounts found.' : 'No accounts match your search filter.'}
            </td>
          </tr>
        {:else}
          {#each filteredUsers as user (user.id)}
            {@const selfRow = isCurrentAccount(user)}
            {@const rowBusy = isRowSaving(user.id)}
            {@const isLegacyRole = normalizeRole(user.role) === 'regional_ecologist'}
            <tr
              class={user.disabled ? 'bg-vpro-surface-subtle/70 text-vpro-ink-secondary' : 'hover:bg-vpro-canvas/40'}
              data-auth-user-row={user.id}
            >
              <td class={compact ? 'px-2.5 py-2 align-top' : 'px-3 py-2.5 align-top'}>
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="font-semibold text-vpro-ink">
                    {user.displayName || user.email}
                  </span>
                  {#if selfRow}
                    <span
                      class="inline-flex items-center gap-1 rounded bg-vpro-gold/30 px-1.5 py-0.5 text-[10px] font-bold text-vpro-navy"
                      data-auth-current-account
                    >
                      <ShieldCheck size={10} aria-hidden="true" />
                      <span>Current account</span>
                    </span>
                  {/if}
                </div>
                <div class="mt-0.5 text-[11px] text-vpro-ink-secondary">{user.email}</div>
              </td>

              <td class={compact ? 'px-2.5 py-2 align-top' : 'px-3 py-2.5 align-top'}>
                <div class="flex items-center gap-1.5">
                  <select
                    aria-label={`Role for ${user.displayName || user.email}`}
                    data-auth-user-role-select={user.id}
                    value={user.role}
                    disabled={selfRow || rowBusy}
                    title={selfRow ? 'Current account cannot be changed here' : describeRole(user.role)}
                    class="rounded border border-vpro-border bg-white px-2 py-1 text-xs font-medium text-vpro-ink disabled:cursor-not-allowed disabled:bg-vpro-surface-subtle disabled:opacity-70"
                    onchange={(e) => void handleRoleChange(user, e.currentTarget.value, e.currentTarget)}
                  >
                    {#each ASSIGNABLE_ROLES as roleOption (roleOption.value)}
                      <option value={roleOption.value}>{roleOption.label}</option>
                    {/each}
                    {#if isLegacyRole}
                      <option value="regional_ecologist">Regional Ecologist</option>
                    {/if}
                  </select>
                  {#if rowBusy}
                    <span
                      class="inline-flex items-center gap-1 text-[11px] text-vpro-navy"
                      role="status"
                      aria-live="polite"
                      data-auth-row-saving={user.id}
                    >
                      <Loader2 size={12} class="animate-spin" aria-hidden="true" />
                      <span>Saving...</span>
                    </span>
                  {/if}
                </div>
                <div class="mt-0.5 text-[10px] text-vpro-ink-secondary">
                  {describeRole(user.role)}
                </div>
              </td>

              <td class={compact ? 'px-2.5 py-2 align-top' : 'px-3 py-2.5 align-top'}>
                <div class="flex flex-wrap items-center gap-1.5">
                  <span
                    class="inline-flex items-center rounded px-1.5 py-0.5 text-[10px] font-semibold {user.disabled
                      ? 'bg-red-100 text-vpro-error'
                      : 'bg-vpro-navy-tint text-vpro-navy'}"
                    data-auth-user-status-badge={user.id}
                  >
                    {user.disabled ? 'Disabled' : 'Active'}
                  </span>
                  <button
                    type="button"
                    data-auth-user-status-toggle={user.id}
                    disabled={selfRow || rowBusy}
                    title={selfRow
                      ? 'Current account cannot be disabled'
                      : user.disabled
                        ? 'Re-enable this account'
                        : 'Disable this account and revoke active sessions'}
                    class="inline-flex items-center gap-1 rounded border px-2 py-0.5 text-[11px] font-semibold disabled:cursor-not-allowed disabled:opacity-50 {user.disabled
                      ? 'border-vpro-navy bg-white text-vpro-navy hover:bg-vpro-surface-subtle'
                      : 'border-vpro-error/60 bg-white text-vpro-error hover:bg-red-50'}"
                    onclick={() => void handleToggleDisabled(user)}
                  >
                    {#if user.disabled}
                      <UserCheck size={11} aria-hidden="true" />
                      <span>Enable</span>
                    {:else}
                      <UserX size={11} aria-hidden="true" />
                      <span>Disable</span>
                    {/if}
                  </button>
                </div>
              </td>

              <td
                class="whitespace-nowrap font-mono text-[11px] text-vpro-ink-secondary tabular-nums {compact
                  ? 'px-2.5 py-2 align-top'
                  : 'px-3 py-2.5 align-top'}"
                title={user.lastLoginAt || 'No sign-in recorded yet'}
                data-auth-user-last-login={user.id}
              >
                {formatLastSignIn(user.lastLoginAt)}
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>

  <p class="text-[11px] text-vpro-ink-secondary">
    Role changes take effect the next time a desktop or web user refreshes their session online. Disabling an account
    signs out active sessions immediately.
  </p>
</section>
