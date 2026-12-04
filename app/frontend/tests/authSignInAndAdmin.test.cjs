const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const vm = require('node:vm');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const ts = require('typescript');
const { componentFunctions, loadTypeScript, serverComponent, srcPath } = require('./svelteTestHelpers.cjs');

const iconsProxy = new Proxy(
  {},
  {
    get(_target, prop) {
      if (prop === '__esModule') return true;
      return () => '';
    },
  }
);

function makeMemoryStorage() {
  const store = new Map();
  return {
    getItem(key) {
      return store.has(key) ? store.get(key) : null;
    },
    setItem(key, value) {
      store.set(key, String(value));
    },
    removeItem(key) {
      store.delete(key);
    },
    _dump() {
      return Object.fromEntries(store.entries());
    },
  };
}

function jsonResponse(status, body) {
  return {
    ok: status >= 200 && status < 300,
    status,
    statusText: status === 200 ? 'OK' : status === 201 ? 'Created' : 'Error',
    text: async () => JSON.stringify(body),
  };
}

test('Track 3 auth components compile with zero warnings, zero emojis, semantic BC Gov tokens, and CBC plain copy', () => {
  const emojiRe = /\p{Extended_Pictographic}/u;
  const legacyGreenRe = /\b(?:bg|text|border|ring|outline)-(?:emerald|teal|green)-\d{2,3}\b/i;

  for (const rel of [
    'shell/AuthSignInModal.svelte',
    'admin/AuthUsersAdminPanel.svelte',
    'admin/CloudSyncAuthPanel.svelte',
    'web/WebBECMasterExplorer.svelte',
  ]) {
    const src = readFileSync(srcPath(rel), 'utf8');
    assert.equal(emojiRe.test(src), false, `${rel} must contain zero emojis`);
    assert.equal(legacyGreenRe.test(src), false, `${rel} must not use legacy green/emerald/teal classes`);
    assert.deepEqual(compile(src, { filename: srcPath(rel), generate: 'client' }).warnings, [], `${rel} client warnings`);
    assert.deepEqual(compile(src, { filename: srcPath(rel), generate: 'server' }).warnings, [], `${rel} server warnings`);
  }

  const modalSrc = readFileSync(srcPath('shell/AuthSignInModal.svelte'), 'utf8');
  const adminSrc = readFileSync(srcPath('admin/AuthUsersAdminPanel.svelte'), 'utf8');
  const webAuthSrc = readFileSync(srcPath('web/webAuthClient.ts'), 'utf8');

  assert.equal(emojiRe.test(webAuthSrc), false, 'webAuthClient.ts must contain zero emojis');
  assert.doesNotMatch(modalSrc, /BC Gov ID \(IDIR \/ BCeID\)|OIDC Sign-In/i, 'must not expose OIDC or IDIR/BCeID as primary copy');
  assert.match(adminSrc, /Read-only/);
  assert.match(adminSrc, /Staging \(3-way merge\)/);
  assert.match(adminSrc, /Direct Edit &amp; Admin|Direct Edit & Admin/);
  assert.match(adminSrc, /Regional Ecologist/);
});

test('AuthSignInModal SSR covers signed-out tabs, signed-in profile cards, Custodian Users & Roles tab, and strict Dev Evaluation gating', () => {
  const modalSrc = readFileSync(srcPath('shell/AuthSignInModal.svelte'), 'utf8');
  const Modal = serverComponent(modalSrc, 'shell/AuthSignInModal.svelte', {
    '@lucide/svelte': iconsProxy,
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
    '../shared/ModalDialogTrap.svelte': { default: () => '' },
  });

  // 1. Signed-out Register tab explains default Read-only BECMaster access
  const registerHtml = render(Modal, {
    props: {
      open: true,
      initialTab: 'register',
      onclose: () => {},
    },
  }).body;
  assert.match(registerHtml, /data-auth-register-form/);
  assert.match(registerHtml, /New accounts start as/);
  assert.match(registerHtml, /Read-only/);
  assert.doesNotMatch(registerHtml, /data-auth-dev-section/);

  // 2. Signed-out Reset Password tab starts on step 1
  const resetHtml = render(Modal, {
    props: {
      open: true,
      initialTab: 'reset',
      onclose: () => {},
    },
  }).body;
  assert.match(resetHtml, /data-auth-reset-request-form/);
  assert.match(resetHtml, /Send Reset Code/);

  // 3. Dev Evaluation sign-in hidden whenever accountAuthConfigured OR oidcConfigured is true
  const baseSession = {
    signedIn: false,
    machineId: 'm-1',
    userId: '',
    displayName: '',
    email: '',
    role: '',
    rawRoles: null,
    identityProvider: '',
    issuer: '',
    signedInAt: '',
    verifiedAt: '',
    tokenExpiresAt: '',
    offlineMode: false,
    oidcConfigured: false,
    accountAuthConfigured: true,
    devFallbackAvailable: true,
    isDevEvaluation: false,
    canEditWorkingProjects: false,
    canEditBecMaster: false,
    canPushToStaging: false,
    canManageUsers: false,
  };

  const hiddenWhenAccountConfigured = render(Modal, {
    props: { open: true, initialSession: baseSession, onclose: () => {} },
  }).body;
  assert.doesNotMatch(hiddenWhenAccountConfigured, /data-auth-dev-section/);

  const hiddenWhenOidcConfigured = render(Modal, {
    props: {
      open: true,
      initialSession: { ...baseSession, accountAuthConfigured: false, oidcConfigured: true },
      onclose: () => {},
    },
  }).body;
  assert.doesNotMatch(hiddenWhenOidcConfigured, /data-auth-dev-section/);
  assert.match(hiddenWhenOidcConfigured, /data-auth-org-section/);

  const shownWhenOnlyDevFallback = render(Modal, {
    props: {
      open: true,
      initialSession: { ...baseSession, accountAuthConfigured: false, oidcConfigured: false, devFallbackAvailable: true },
      onclose: () => {},
    },
  }).body;
  assert.match(shownWhenOnlyDevFallback, /data-auth-dev-section/);

  // 4. Signed-in Viewer shows profile card, Offline indicator, Read-only badge, and NO Users & Roles tab
  const viewerHtml = render(Modal, {
    props: {
      open: true,
      initialSession: {
        ...baseSession,
        signedIn: true,
        userId: 'u-viewer',
        displayName: 'Alex Field',
        email: 'alex@example.ca',
        role: 'viewer',
        offlineMode: true,
        canEditWorkingProjects: true,
      },
      onclose: () => {},
    },
  }).body;
  assert.match(viewerHtml, /Alex Field/);
  assert.match(viewerHtml, /alex@example\.ca/);
  assert.match(viewerHtml, /Read-only/);
  assert.match(viewerHtml, /Offline \(cached\)/);
  assert.match(viewerHtml, /Editable on this computer/);
  assert.doesNotMatch(viewerHtml, /data-auth-signedin-tab="users"/);

  // 5. Signed-in Custodian sees Users & Roles tab and embeds AuthUsersAdminPanel when selected
  const custodianUsersHtml = render(Modal, {
    props: {
      open: true,
      initialTab: 'users',
      initialSession: {
        ...baseSession,
        signedIn: true,
        userId: 'u-will',
        displayName: 'Will MacKenzie',
        email: 'will@gov.bc.ca',
        role: 'custodian',
        canEditWorkingProjects: true,
        canPushToStaging: true,
        canEditBecMaster: true,
        canManageUsers: true,
      },
      onclose: () => {},
    },
  }).body;
  assert.match(custodianUsersHtml, /data-auth-signedin-tab="account"/);
  assert.match(custodianUsersHtml, /data-auth-signedin-tab="users"/);
  assert.match(custodianUsersHtml, /data-auth-users-admin-panel/);
});

test('AuthSignInModal validates password length, confirmation match, 2-step reset flow, and clears secrets', async () => {
  const calls = [];
  const events = [];
  const fakeWindow = { dispatchEvent: (ev) => events.push(ev.type) };
  class FakeCustomEvent {
    constructor(type) {
      this.type = type;
    }
  }
  const signedInSession = {
    signedIn: true,
    machineId: 'm-1',
    userId: 'u-new',
    displayName: 'Kiri Daust',
    email: 'kiri@example.ca',
    role: 'viewer',
    rawRoles: ['viewer'],
    identityProvider: 'vpro_account',
    issuer: 'vpro-auth',
    signedInAt: '2026-12-03T12:00:00Z',
    verifiedAt: '2026-12-03T12:00:00Z',
    tokenExpiresAt: '2026-12-04T12:00:00Z',
    offlineMode: false,
    oidcConfigured: false,
    accountAuthConfigured: true,
    devFallbackAvailable: false,
    isDevEvaluation: false,
    canEditWorkingProjects: true,
    canPushToStaging: false,
    canEditBecMaster: false,
    canManageUsers: false,
  };

  const port = {
    GetAuthSession: async () => signedInSession,
    GetEditLockStatus: async () => ({ locked: false, signedIn: true }),
    RegisterAccount: async (email, displayName, password) => {
      calls.push(['register', email, displayName, password.length]);
      return { ...signedInSession, email, displayName };
    },
    RequestPasswordReset: async (email) => {
      calls.push(['forgot', email]);
      return { ok: true, message: 'If an account exists for that email, a reset code has been sent.' };
    },
    ConfirmPasswordReset: async (email, code, newPassword) => {
      calls.push(['reset', email, code, newPassword.length]);
      return { ...signedInSession, email };
    },
    SignInWithPassword: async () => signedInSession,
    SignOut: async () => ({ ...signedInSession, signedIn: false }),
    RecordAppActivity: async () => ({ eventId: '1', eventKind: 'signin', queued: false, pendingCount: 0, recordedAt: '' }),
  };

  const ctx = componentFunctions(
    'AuthSignInModal.svelte',
    [
      'dispatchAuthChanged',
      'formatRoleLabel',
      'clearSensitiveFields',
      'refreshLockAndNotify',
      'handleRegisterAccount',
      'handleRequestPasswordReset',
      'handleConfirmPasswordReset',
    ],
    {
      window: fakeWindow,
      CustomEvent: FakeCustomEvent,
      MIN_PASSWORD_LENGTH: 10,
      port,
      mode: 'desktop',
      contextId: 'ctx-1',
      activeProject: 'Sample',
      plotCount: 4,
      session: null,
      lockStatus: null,
      loading: false,
      working: false,
      loadGen: 0,
      error: '',
      notice: '',
      signedInTab: 'account',
      signedOutTab: 'register',
      resetStep: 'request',
      signInEmail: '',
      signInPassword: '',
      registerName: 'Kiri Daust',
      registerEmail: 'kiri@example.ca',
      registerPassword: 'short',
      registerConfirmPassword: 'short',
      resetEmail: 'kiri@example.ca',
      resetCode: 'abcd2345',
      resetNewPassword: 'NewStrongPassword2026',
      resetConfirmPassword: 'NewStrongPassword2026',
      onstatuschange: () => {},
      notifications: { success() {}, info() {} },
    }
  );

  // Rejects < 10 char password before calling port
  await ctx.actions.handleRegisterAccount({ preventDefault() {} });
  assert.match(ctx.error, /at least 10 characters/);
  assert.equal(calls.length, 0);

  // Rejects mismatched confirm password
  ctx.registerPassword = 'LongEnoughPassword1';
  ctx.registerConfirmPassword = 'DifferentPassword2';
  await ctx.actions.handleRegisterAccount({ preventDefault() {} });
  assert.match(ctx.error, /do not match/);
  assert.equal(calls.length, 0);

  // Valid registration succeeds and wipes password state
  ctx.registerConfirmPassword = 'LongEnoughPassword1';
  await ctx.actions.handleRegisterAccount({ preventDefault() {} });
  assert.deepEqual(calls[0], ['register', 'kiri@example.ca', 'Kiri Daust', 19]);
  assert.equal(ctx.registerPassword, '');
  assert.equal(ctx.registerConfirmPassword, '');
  assert.equal(events.length, 1);

  // Step 1 reset request advances resetStep to confirm
  await ctx.actions.handleRequestPasswordReset({ preventDefault() {} });
  assert.equal(ctx.resetStep, 'confirm');
  assert.deepEqual(calls[1], ['forgot', 'kiri@example.ca']);

  // Step 2 confirm rejects short code
  ctx.resetCode = 'ABC';
  await ctx.actions.handleConfirmPasswordReset({ preventDefault() {} });
  assert.match(ctx.error, /8-character reset code/);

  // Step 2 confirm normalizes uppercase code, signs straight in, and clears secrets
  ctx.resetCode = ' abcd2345 ';
  ctx.resetNewPassword = 'NewStrongPassword2026';
  ctx.resetConfirmPassword = 'NewStrongPassword2026';
  await ctx.actions.handleConfirmPasswordReset({ preventDefault() {} });
  assert.deepEqual(calls[2], ['reset', 'kiri@example.ca', 'ABCD2345', 21]);
  assert.equal(ctx.resetCode, '');
  assert.equal(ctx.resetNewPassword, '');
  assert.equal(ctx.resetConfirmPassword, '');
  assert.equal(ctx.resetStep, 'request');
  assert.equal(events.length, 2);
});

test('AuthUsersAdminPanel renders role counts, accessible table, self-account guard, and role/status mutations', async () => {
  const adminSrc = readFileSync(srcPath('admin/AuthUsersAdminPanel.svelte'), 'utf8');
  // Must override global unlayered vpro.css `td { max-width: 240px; white-space: nowrap; overflow: hidden }`
  // so role descriptions wrap cleanly while keeping Last Sign-In single-line.
  assert.match(adminSrc, /\[data-auth-admin-table\]\s+td\s*\{[\s\S]*max-width:\s*none;[\s\S]*white-space:\s*normal;/);
  assert.match(adminSrc, /\[data-auth-admin-table\]\s+td\[data-auth-user-last-login\]\s*\{[\s\S]*white-space:\s*nowrap;/);
  const Panel = serverComponent(adminSrc, 'admin/AuthUsersAdminPanel.svelte', {
    '@lucide/svelte': iconsProxy,
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
  });

  const sampleUsers = [
    {
      id: 'u-will',
      email: 'will@gov.bc.ca',
      displayName: 'Will MacKenzie',
      role: 'custodian',
      disabled: false,
      emailVerified: true,
      createdAt: '2026-01-10T08:00:00Z',
      lastLoginAt: '2026-12-03T16:30:00Z',
    },
    {
      id: 'u-kiri',
      email: 'kiri@example.ca',
      displayName: 'Kiri Daust',
      role: 'contributor',
      disabled: false,
      emailVerified: true,
      createdAt: '2026-02-01T08:00:00Z',
      lastLoginAt: '2026-12-02T11:15:00Z',
    },
    {
      id: 'u-field',
      email: 'field@example.ca',
      displayName: 'Field Crew',
      role: 'viewer',
      disabled: true,
      emailVerified: false,
      createdAt: '2026-03-01T08:00:00Z',
      lastLoginAt: '',
    },
    {
      id: 'u-legacy',
      email: 'legacy@gov.bc.ca',
      displayName: 'Legacy Regional',
      role: 'regional_ecologist',
      disabled: false,
      emailVerified: true,
      createdAt: '2026-03-05T08:00:00Z',
      lastLoginAt: '2026-11-20T09:00:00Z',
    },
  ];

  const html = render(Panel, {
    props: {
      autoLoad: false,
      initialUsers: sampleUsers,
      currentUserId: 'u-will',
      currentUserEmail: 'will@gov.bc.ca',
    },
  }).body;

  // Summary counts: Total 4, Read-only 1, Staging 2 (contributor + legacy regional_ecologist), Direct Edit 1
  assert.match(html, /data-auth-count-total[^>]*>\s*4\s*</);
  assert.match(html, /data-auth-count-readonly[^>]*>\s*1\s*</);
  assert.match(html, /data-auth-count-staging[^>]*>\s*2\s*</);
  assert.match(html, /data-auth-count-custodian[^>]*>\s*1\s*</);

  // Table accessibility + self-account guard + role labels
  assert.match(html, /aria-label="VPro user accounts and roles"/);
  assert.match(html, /data-auth-current-account/);
  assert.match(html, /Current account/);
  assert.match(html, /Read-only/);
  assert.match(html, /Staging \(3-way merge\)/);
  assert.match(html, /Direct Edit &amp; Admin/);
  assert.match(html, /Regional Ecologist/);
  assert.match(html, /Never/);

  // Will's own row select and status toggle must be disabled
  const willRowMatch = html.match(/data-auth-user-row="u-will"[\s\S]*?<\/tr>/);
  assert.ok(willRowMatch, 'expected Will row in rendered table');
  assert.match(willRowMatch[0], /data-auth-user-role-select="u-will"[^>]*disabled/);
  assert.match(willRowMatch[0], /data-auth-user-status-toggle="u-will"[^>]*disabled/);

  // Exercise client actions: role update, revert on error, self-guard block, and status toggle
  const roleUpdates = [];
  const statusUpdates = [];
  const port = {
    ListAuthUsers: async (q) => sampleUsers.filter((u) => !q || u.email.includes(q)),
    UpdateAuthUserRole: async (uid, role) => {
      roleUpdates.push([uid, role]);
      if (role === 'fail_me') throw new Error('Cannot demote last custodian');
      const existing = sampleUsers.find((u) => u.id === uid);
      return { ...existing, role };
    },
    SetAuthUserDisabled: async (uid, disabled) => {
      statusUpdates.push([uid, disabled]);
      const existing = sampleUsers.find((u) => u.id === uid);
      return { ...existing, disabled };
    },
  };

  const ctx = componentFunctions(
    'AuthUsersAdminPanel.svelte',
    [
      'normalizeRole',
      'formatRoleLabel',
      'isCurrentAccount',
      'isRowSaving',
      'setRowSaving',
      'loadUsers',
      'handleRoleChange',
      'handleToggleDisabled',
    ],
    {
      port,
      currentUserId: 'u-will',
      currentUserEmail: 'will@gov.bc.ca',
      users: structuredClone(sampleUsers),
      loadedOnce: true,
      searchQuery: '',
      loading: false,
      error: '',
      notice: '',
      savingRows: {},
      loadGen: 0,
      onUsersChanged: () => {},
      notifications: { success() {}, error() {} },
    }
  );

  // Self-account guards refuse programmatic changes without calling port
  const fakeSelfSelect = { value: 'viewer' };
  await ctx.actions.handleRoleChange(sampleUsers[0], 'viewer', fakeSelfSelect);
  assert.equal(fakeSelfSelect.value, 'custodian');
  assert.match(ctx.error, /cannot change the role on your own current account/i);
  assert.equal(roleUpdates.length, 0);

  await ctx.actions.handleToggleDisabled(sampleUsers[0]);
  assert.match(ctx.error, /cannot disable your own current account/i);
  assert.equal(statusUpdates.length, 0);

  // Updating another user's role succeeds
  await ctx.actions.handleRoleChange(sampleUsers[1], 'custodian');
  assert.deepEqual(roleUpdates, [['u-kiri', 'custodian']]);
  assert.equal(ctx.users.find((u) => u.id === 'u-kiri').role, 'custodian');
  assert.match(ctx.notice, /Updated Kiri Daust to Direct Edit & Admin/);

  // Failed role update reverts select element value
  const fakeKiriSelect = { value: 'fail_me' };
  await ctx.actions.handleRoleChange(ctx.users[1], 'fail_me', fakeKiriSelect);
  assert.equal(fakeKiriSelect.value, 'custodian');
  assert.match(ctx.error, /Cannot demote last custodian/);

  // Toggling disabled state succeeds
  await ctx.actions.handleToggleDisabled(ctx.users[2]);
  assert.deepEqual(statusUpdates, [['u-field', false]]);
  assert.equal(ctx.users.find((u) => u.id === 'u-field').disabled, false);
  assert.match(ctx.notice, /Re-enabled Field Crew/);
});

test('CloudSyncAuthPanel surfaces Users & Roles for Custodians while keeping Contributor SSR clean', () => {
  const authPanelSrc = readFileSync(srcPath('admin/CloudSyncAuthPanel.svelte'), 'utf8');
  const AuthPanel = serverComponent(authPanelSrc, 'admin/CloudSyncAuthPanel.svelte', {
    '@lucide/svelte': iconsProxy,
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
  });

  const baseProps = {
    busy: false,
    operationHeld: false,
    activeRoleMode: 'contributor',
    configStatus: null,
    connectionReport: null,
    pullStandardsResult: null,
    selectedRoleMode: 'contributor',
    overrideHost: '',
    overridePort: '5432',
    overrideDatabase: '',
    overrideSslMode: 'require',
    overrideUser: '',
    overridePassword: '',
    overrideAdminUser: '',
    overrideAdminPassword: '',
    onSwitchRoleAndConnect: () => {},
    onSyncProvincialStandards: () => {},
    onApplySessionConfig: () => {},
  };

  // Contributor without custodian session sees no Users & Roles control
  const contribHtml = render(AuthPanel, { props: baseProps }).body;
  assert.doesNotMatch(contribHtml, /data-cloud-users-toggle/);
  assert.doesNotMatch(contribHtml, /data-cloud-users-admin-panel/);

  // VPro Custodian sees Users & Roles toggle and embedded AuthUsersAdminPanel when opened
  const custodianHtml = render(AuthPanel, {
    props: {
      ...baseProps,
      authSession: {
        signedIn: true,
        userId: 'u-will',
        email: 'will@gov.bc.ca',
        displayName: 'Will MacKenzie',
        role: 'custodian',
        canManageUsers: true,
      },
      initialUsersPanelOpen: true,
    },
  }).body;
  assert.match(custodianHtml, /data-cloud-users-toggle/);
  assert.match(custodianHtml, /data-cloud-users-admin-panel/);
  assert.match(custodianHtml, /data-auth-users-admin-panel/);

  // Postgres custodian role without VPro custodian sign-in shows sign-in prompt
  const promptHtml = render(AuthPanel, {
    props: {
      ...baseProps,
      activeRoleMode: 'custodian',
      authSession: { signedIn: false },
      initialUsersPanelOpen: true,
    },
  }).body;
  assert.match(promptHtml, /data-cloud-users-toggle/);
  assert.match(promptHtml, /data-cloud-users-signin-prompt/);
  assert.match(promptHtml, /data-cloud-open-signin/);

  // Signed-in VPro Account with unconfigured local PostgreSQL credentials sees calm info banner
  const unconfiguredConfig = {
    configured: false,
    configSource: 'unconfigured',
    envFileDetected: false,
    activeRoleMode: 'contributor',
    hasContributorCreds: false,
    hasCustodianCreds: false,
    sessionOverride: false,
    port: 5432,
    database: 'becmaster',
    sslMode: 'require',
  };
  const signedInUnconfigHtml = render(AuthPanel, {
    props: {
      ...baseProps,
      configStatus: unconfiguredConfig,
      authSession: {
        signedIn: true,
        userId: 'u-kiri',
        email: 'kiri@example.ca',
        displayName: 'Kiri Daust',
        role: 'custodian',
        canManageUsers: true,
      },
    },
  }).body;
  assert.match(signedInUnconfigHtml, /data-cloud-pg-credentials-notice/);
  assert.match(signedInUnconfigHtml, /separate PostgreSQL database credentials/);
  assert.match(signedInUnconfigHtml, /Session Credential Override/);
  assert.match(signedInUnconfigHtml, /becmaster\.env/);

  // Banner hides when signed out, when local PostgreSQL config exists, or when already connected
  const signedOutUnconfigHtml = render(AuthPanel, {
    props: {
      ...baseProps,
      configStatus: unconfiguredConfig,
      authSession: { signedIn: false },
    },
  }).body;
  assert.doesNotMatch(signedOutUnconfigHtml, /data-cloud-pg-credentials-notice/);

  const signedInConfiguredHtml = render(AuthPanel, {
    props: {
      ...baseProps,
      configStatus: { ...unconfiguredConfig, configured: true, configSource: 'becmaster.env', hasCustodianCreds: true },
      authSession: { signedIn: true, role: 'custodian', canManageUsers: true },
    },
  }).body;
  assert.doesNotMatch(signedInConfiguredHtml, /data-cloud-pg-credentials-notice/);

  const signedInConnectedHtml = render(AuthPanel, {
    props: {
      ...baseProps,
      configStatus: unconfiguredConfig,
      connectionReport: {
        connected: true,
        activeRoleMode: 'custodian',
        configSource: 'session',
        latencyMs: 12,
        serverVersion: '16.4',
        database: 'becmaster',
        sslMode: 'require',
        schemasBootstrapped: true,
        canReadMaster: true,
        canSubmitStaging: true,
        canMergeMaster: true,
        canBootstrapSchema: true,
        becmasterPlotCount: 10,
        becmasterVegCount: 20,
        pendingSubmissionCount: 0,
        snapshotCount: 1,
        checkedAt: '2026-12-04T12:00:00Z',
      },
      authSession: { signedIn: true, role: 'custodian', canManageUsers: true },
    },
  }).body;
  assert.doesNotMatch(signedInConnectedHtml, /data-cloud-pg-credentials-notice/);
});

test('CloudSyncAuthPanel auto-defaults selectedRoleMode to custodian for signed-in Custodians without overriding explicit dropdown selection', async () => {
  const client = await import('svelte/internal/client');
  let script = readFileSync(srcPath('admin/CloudSyncAuthPanel.svelte'), 'utf8').match(/<script lang="ts">([\s\S]*?)<\/script>/)[1];
  script = script.replace(
    'onApplySessionConfig: (clearOverrides: boolean) => void;',
    'onApplySessionConfig: (clearOverrides: boolean) => void; inspect?: (v: any) => void;'
  );
  script = script.replace('onApplySessionConfig,', 'onApplySessionConfig, inspect,');
  script += `\n$effect(() => inspect?.({
    getSelectedRole: () => selectedRoleMode,
    getNoticeVisible: () => showSignedInDatabaseNotice,
    chooseRole(next) { userSelectedRole = true; selectedRoleMode = next; },
    refreshAuth: refreshVproAuthSession,
  }));`;

  const compiled = compile(`<script lang="ts">${script}</script>`, { generate: 'client' });
  assert.equal(compiled.warnings.length, 0);

  let sessionResponse = { signedIn: true, role: 'custodian', canManageUsers: true };
  const mountCallbacks = [];
  const cloudMod = loadTypeScript('admin/cloudSyncWorkbench.ts', {
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
  });
  const modObj = { exports: {} };
  vm.runInNewContext(
    ts.transpileModule(compiled.js.code, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText,
    {
      module: modObj,
      exports: modObj.exports,
      Promise,
      queueMicrotask,
      require: (id) => {
        if (id === 'svelte') {
          return {
            onMount: (fn) => mountCallbacks.push(fn),
            untrack: client.untrack,
          };
        }
        if (id === 'svelte/internal/client') return client;
        if (id === 'svelte/internal/init-operations') return {};
        if (id.startsWith('svelte/')) return require(id);
        if (id === '@lucide/svelte') return iconsProxy;
        if (id === './cloudSyncWorkbench') return cloudMod;
        if (id === './AuthUsersAdminPanel.svelte') return { default: () => {} };
        if (id === '../../bindings/github.com/boostao/vpro/app') {
          return { ContextService: { GetAuthSession: async () => sessionResponse } };
        }
        throw new Error(`Unexpected require: ${id}`);
      },
    }
  );

  let api = null;
  let boundRole = 'contributor';
  const unconfiguredConfig = {
    configured: false,
    configSource: 'unconfigured',
    envFileDetected: false,
    activeRoleMode: 'contributor',
    hasContributorCreds: false,
    hasCustodianCreds: false,
    sessionOverride: false,
    port: 5432,
    database: 'becmaster',
    sslMode: 'require',
  };

  const cleanup = client.effect_root(() => {
    modObj.exports.default({}, {
      busy: false,
      operationHeld: false,
      activeRoleMode: 'contributor',
      configStatus: unconfiguredConfig,
      connectionReport: null,
      pullStandardsResult: null,
      get selectedRoleMode() { return boundRole; },
      set selectedRoleMode(v) { boundRole = v; },
      overrideHost: '',
      overridePort: '5432',
      overrideDatabase: '',
      overrideSslMode: 'require',
      overrideUser: '',
      overridePassword: '',
      overrideAdminUser: '',
      overrideAdminPassword: '',
      onSwitchRoleAndConnect: () => {},
      onSyncProvincialStandards: () => {},
      onApplySessionConfig: () => {},
      inspect: (v) => { api = v; },
    });
  });

  client.flush();
  for (const cb of mountCallbacks) cb();
  await new Promise((r) => setTimeout(r, 0));
  client.flush();

  assert.equal(boundRole, 'custodian');
  assert.equal(api.getSelectedRole(), 'custodian');
  assert.equal(api.getNoticeVisible(), true);

  // Explicit user switch back to Contributor must survive subsequent auth refreshes
  api.chooseRole('contributor');
  client.flush();
  assert.equal(boundRole, 'contributor');

  sessionResponse = { signedIn: true, role: 'custodian', canManageUsers: true, email: 'kiri@example.ca' };
  await api.refreshAuth();
  client.flush();
  assert.equal(boundRole, 'contributor');
  assert.equal(api.getSelectedRole(), 'contributor');

  cleanup();
});

test('webAuthClient implements full /api/auth/* contract, localStorage persistence, single-flight 401 refresh, and SignOut cleanup', async () => {
  const webAuthMod = loadTypeScript('web/webAuthClient.ts', {}, { crypto: globalThis.crypto });
  const storage = makeMemoryStorage();
  const requests = [];

  let refreshCount = 0;
  let adminUsersCalls = 0;
  let nowMs = Date.parse('2026-12-03T12:00:00Z');

  const willUser = {
    id: 'u-will',
    email: 'will@gov.bc.ca',
    displayName: 'Will MacKenzie',
    role: 'custodian',
    disabled: false,
    emailVerified: true,
    createdAt: '2026-01-01T00:00:00Z',
    lastLoginAt: '2026-12-03T12:00:00Z',
  };
  const kiriUser = {
    id: 'u-kiri',
    email: 'kiri@example.ca',
    displayName: 'Kiri Daust',
    role: 'viewer',
    disabled: false,
    emailVerified: true,
    createdAt: '2026-02-01T00:00:00Z',
    lastLoginAt: '2026-12-03T11:00:00Z',
  };

  const mockFetch = async (url, init) => {
    const parsedBody = init?.body ? JSON.parse(init.body) : undefined;
    requests.push({ url, method: init.method, headers: init.headers, body: parsedBody });

    if (url === '/api/auth/register') {
      return jsonResponse(201, {
        accessToken: 'jwt-register-1',
        refreshToken: 'rt-1',
        expiresAt: '2026-12-04T12:00:00Z',
        user: { ...kiriUser, email: parsedBody.email, displayName: parsedBody.displayName },
      });
    }
    if (url === '/api/auth/login') {
      return jsonResponse(200, {
        accessToken: 'jwt-will-1',
        refreshToken: 'rt-will-1',
        expiresAt: '2026-12-04T12:00:00Z',
        user: willUser,
      });
    }
    if (url === '/api/auth/refresh') {
      refreshCount += 1;
      assert.equal(parsedBody.refreshToken, 'rt-will-1');
      return jsonResponse(200, {
        accessToken: 'jwt-will-2',
        refreshToken: 'rt-will-2',
        expiresAt: '2026-12-05T12:00:00Z',
        user: willUser,
      });
    }
    if (url === '/api/auth/me') {
      return jsonResponse(200, { user: willUser });
    }
    if (url === '/api/auth/forgot-password') {
      return jsonResponse(200, {
        ok: true,
        message: 'If an account exists for that email, a reset code has been sent.',
      });
    }
    if (url === '/api/auth/reset-password') {
      return jsonResponse(200, {
        accessToken: 'jwt-reset-1',
        refreshToken: 'rt-reset-1',
        expiresAt: '2026-12-04T12:00:00Z',
        user: willUser,
      });
    }
    if (url.startsWith('/api/auth/admin/users') && init.method === 'GET') {
      adminUsersCalls += 1;
      // Force transparent 401 refresh on initial access token
      if (init.headers.Authorization === 'Bearer jwt-will-1') {
        return jsonResponse(401, { error: 'token expired', code: 'unauthorized' });
      }
      assert.equal(init.headers.Authorization, 'Bearer jwt-will-2');
      return jsonResponse(200, { users: [willUser, kiriUser] });
    }
    if (url === '/api/auth/admin/users/u-kiri/role' && init.method === 'PATCH') {
      assert.equal(init.headers.Authorization, 'Bearer jwt-will-2');
      return jsonResponse(200, { user: { ...kiriUser, role: parsedBody.role } });
    }
    if (url === '/api/auth/admin/users/u-kiri/status' && init.method === 'PATCH') {
      assert.equal(init.headers.Authorization, 'Bearer jwt-will-2');
      return jsonResponse(200, { user: { ...kiriUser, disabled: parsedBody.disabled } });
    }
    if (url === '/api/auth/logout') {
      return jsonResponse(200, { ok: true });
    }
    throw new Error(`Unexpected auth request ${init.method} ${url}`);
  };

  const client = webAuthMod.createWebAuthClient({
    fetchImpl: mockFetch,
    storage,
    deviceLabel: 'Test Browser',
    now: () => nowMs,
  });

  // 1. Register stores refresh token + non-sensitive profile in localStorage under vpro.web.auth.v1 (never accessToken)
  const regSession = await client.RegisterAccount('kiri@example.ca', 'Kiri Daust', 'VerySecurePass2026');
  assert.equal(regSession.signedIn, true);
  assert.equal(regSession.role, 'viewer');
  assert.equal(regSession.canEditWorkingProjects, true);
  assert.equal(regSession.canPushToStaging, false);
  assert.equal(regSession.canManageUsers, false);
  const rawSaved = JSON.parse(storage.getItem(webAuthMod.WEB_AUTH_STORAGE_KEY));
  assert.equal(rawSaved.refreshToken, 'rt-1');
  assert.equal(rawSaved.user.email, 'kiri@example.ca');
  assert.equal('accessToken' in rawSaved, false, 'accessToken must not be persisted in localStorage');

  // 2. Login as Custodian
  const loginSession = await client.SignInWithPassword('will@gov.bc.ca', 'CustodianPass2026');
  assert.equal(loginSession.signedIn, true);
  assert.equal(loginSession.role, 'custodian');
  assert.equal(loginSession.canManageUsers, true);
  assert.equal(loginSession.canEditBecMaster, true);
  assert.equal(loginSession.canPushToStaging, true);

  // 3. Parallel calls hitting 401 coalesce onto ONE /api/auth/refresh rotation and succeed transparently
  const [listA, listB] = await Promise.all([client.ListAuthUsers('kiri'), client.ListAuthUsers('will')]);
  assert.equal(refreshCount, 1, 'concurrent 401 refreshes must coalesce into a single rotation');
  assert.equal(listA.length, 2);
  assert.equal(listB.length, 2);
  assert.ok(adminUsersCalls >= 3);
  assert.equal(JSON.parse(storage.getItem(webAuthMod.WEB_AUTH_STORAGE_KEY)).refreshToken, 'rt-will-2');

  // 4. Role & Status PATCH endpoints
  const promoted = await client.UpdateAuthUserRole('u-kiri', 'contributor');
  assert.equal(promoted.role, 'contributor');
  const disabled = await client.SetAuthUserDisabled('u-kiri', true);
  assert.equal(disabled.disabled, true);

  // 5. GET /api/auth/me via GetAuthSession
  const live = await client.GetAuthSession();
  assert.equal(live.signedIn, true);
  assert.equal(live.displayName, 'Will MacKenzie');

  // 6. Forgot & Reset Password
  const forgot = await client.RequestPasswordReset('will@gov.bc.ca');
  assert.equal(forgot.ok, true);
  const resetSession = await client.ConfirmPasswordReset('will@gov.bc.ca', 'abcd2345', 'UpdatedPassword2026');
  assert.equal(resetSession.signedIn, true);
  const resetReq = requests.find((r) => r.url === '/api/auth/reset-password');
  assert.equal(resetReq.body.code, 'ABCD2345');

  // 7. SignOut revokes server-side and clears localStorage
  const signedOut = await client.SignOut();
  assert.equal(signedOut.signedIn, false);
  assert.equal(storage.getItem(webAuthMod.WEB_AUTH_STORAGE_KEY), null);
  const logoutReq = requests.find((r) => r.url === '/api/auth/logout');
  assert.equal(logoutReq.body.refreshToken, 'rt-reset-1');

  // 8. Revoked refresh token clears localStorage cleanly and returns signed-out session
  const revokedStorage = makeMemoryStorage();
  revokedStorage.setItem(
    webAuthMod.WEB_AUTH_STORAGE_KEY,
    JSON.stringify({
      machineId: 'web-test',
      refreshToken: 'rt-revoked',
      expiresAt: '2020-01-01T00:00:00Z',
      user: willUser,
    })
  );
  const revokedClient = webAuthMod.createWebAuthClient({
    storage: revokedStorage,
    fetchImpl: async () => jsonResponse(401, { error: 'session revoked', code: 'unauthorized' }),
  });
  const afterRevoke = await revokedClient.GetAuthSession();
  assert.equal(afterRevoke.signedIn, false);
  assert.equal(revokedStorage.getItem(webAuthMod.WEB_AUTH_STORAGE_KEY), null);

  // 9. WebAuthHttpError exposes HTTP status, error code, and plain-language fallback
  const errClient = webAuthMod.createWebAuthClient({
    storage: makeMemoryStorage(),
    fetchImpl: async () => jsonResponse(429, { code: 'rate_limited' }),
  });
  await assert.rejects(
    errClient.SignInWithPassword('will@gov.bc.ca', 'WrongPassword123'),
    (err) =>
      err instanceof webAuthMod.WebAuthHttpError &&
      err.status === 429 &&
      err.code === 'rate_limited' &&
      /Too many attempts/i.test(err.message)
  );
});

test('webAuthClient sessionGen fencing prevents SignOut resurrection, late-401 login wipe, disabled persistence, and double-refresh loops', async () => {
  const webAuthMod = loadTypeScript('web/webAuthClient.ts', {}, { crypto: globalThis.crypto });

  const oldUser = {
    id: 'u-old',
    email: 'old@example.ca',
    displayName: 'Old User',
    role: 'viewer',
    disabled: false,
    emailVerified: true,
    createdAt: '2026-01-01T00:00:00Z',
    lastLoginAt: '2026-12-01T00:00:00Z',
  };
  const newUser = {
    id: 'u-new',
    email: 'new@gov.bc.ca',
    displayName: 'New Custodian',
    role: 'custodian',
    disabled: false,
    emailVerified: true,
    createdAt: '2026-01-02T00:00:00Z',
    lastLoginAt: '2026-12-03T12:00:00Z',
  };

  // 1. SignOut() racing an in-flight GetAuthSession() /api/auth/refresh must NOT resurrect the signed-out session
  const storage1 = makeMemoryStorage();
  storage1.setItem(
    webAuthMod.WEB_AUTH_STORAGE_KEY,
    JSON.stringify({
      machineId: 'web-race-1',
      refreshToken: 'rt-old-1',
      expiresAt: '2020-01-01T00:00:00Z',
      user: oldUser,
    })
  );
  let resolveRefresh1;
  const refresh1Pending = new Promise((resolve) => {
    resolveRefresh1 = resolve;
  });
  const client1 = webAuthMod.createWebAuthClient({
    storage: storage1,
    fetchImpl: async (url) => {
      if (url === '/api/auth/refresh') return refresh1Pending;
      if (url === '/api/auth/logout') return jsonResponse(200, { ok: true });
      throw new Error(`Unexpected ${url}`);
    },
  });

  const inflightSessionPromise = client1.GetAuthSession();
  const signOutRes = await client1.SignOut();
  assert.equal(signOutRes.signedIn, false);
  assert.equal(storage1.getItem(webAuthMod.WEB_AUTH_STORAGE_KEY), null);

  // Late refresh response arrives after SignOut()
  resolveRefresh1(
    jsonResponse(200, {
      accessToken: 'jwt-stale-resurrect',
      refreshToken: 'rt-stale-resurrect',
      expiresAt: '2026-12-05T00:00:00Z',
      user: oldUser,
    })
  );
  const lateSessionRes = await inflightSessionPromise;
  assert.equal(lateSessionRes.signedIn, false);
  assert.equal(storage1.getItem(webAuthMod.WEB_AUTH_STORAGE_KEY), null, 'late refresh must not write back to localStorage');
  assert.equal(client1.getCachedSession(), null);

  // 2. Late 401 on an old /api/auth/refresh must NOT wipe a newly signed-in account
  const storage2 = makeMemoryStorage();
  storage2.setItem(
    webAuthMod.WEB_AUTH_STORAGE_KEY,
    JSON.stringify({
      machineId: 'web-race-2',
      refreshToken: 'rt-old-2',
      expiresAt: '2020-01-01T00:00:00Z',
      user: oldUser,
    })
  );
  let resolveRefresh2;
  const refresh2Pending = new Promise((resolve) => {
    resolveRefresh2 = resolve;
  });
  const client2 = webAuthMod.createWebAuthClient({
    storage: storage2,
    fetchImpl: async (url) => {
      if (url === '/api/auth/refresh') return refresh2Pending;
      if (url === '/api/auth/login') {
        return jsonResponse(200, {
          accessToken: 'jwt-new-2',
          refreshToken: 'rt-new-2',
          expiresAt: '2099-01-01T00:00:00Z',
          user: newUser,
        });
      }
      throw new Error(`Unexpected ${url}`);
    },
  });

  const inflightRefresh2 = client2.GetAuthSession();
  const loggedIn = await client2.SignInWithPassword('new@gov.bc.ca', 'CustodianPass2026');
  assert.equal(loggedIn.signedIn, true);
  assert.equal(loggedIn.email, 'new@gov.bc.ca');

  // Old refresh fails with 401 after new login completed
  resolveRefresh2(jsonResponse(401, { error: 'revoked', code: 'unauthorized' }));
  const lateAfterLogin = await inflightRefresh2;
  assert.equal(lateAfterLogin.signedIn, true);
  assert.equal(lateAfterLogin.email, 'new@gov.bc.ca');
  const persisted2 = JSON.parse(storage2.getItem(webAuthMod.WEB_AUTH_STORAGE_KEY));
  assert.equal(persisted2.refreshToken, 'rt-new-2');
  assert.equal(persisted2.user.email, 'new@gov.bc.ca');

  // 3. Disabled user payload clears localStorage instead of persisting
  const storage3 = makeMemoryStorage();
  const client3 = webAuthMod.createWebAuthClient({
    storage: storage3,
    fetchImpl: async () =>
      jsonResponse(200, {
        accessToken: 'jwt-disabled',
        refreshToken: 'rt-disabled',
        expiresAt: '2099-01-01T00:00:00Z',
        user: { ...oldUser, disabled: true },
      }),
  });
  const disabledSummary = await client3.SignInWithPassword('old@example.ca', 'AnyPassword2026');
  assert.equal(disabledSummary.signedIn, false);
  assert.equal(storage3.getItem(webAuthMod.WEB_AUTH_STORAGE_KEY), null);

  // 4. authorizedRequest does not double-refresh when proactive refresh already ran and endpoint still returns 401
  const storage4 = makeMemoryStorage();
  storage4.setItem(
    webAuthMod.WEB_AUTH_STORAGE_KEY,
    JSON.stringify({
      machineId: 'web-race-4',
      refreshToken: 'rt-proactive-1',
      expiresAt: '2020-01-01T00:00:00Z',
      user: newUser,
    })
  );
  let proactiveRefreshCount = 0;
  const client4 = webAuthMod.createWebAuthClient({
    storage: storage4,
    now: () => Date.parse('2026-12-03T12:00:00Z'),
    fetchImpl: async (url) => {
      if (url === '/api/auth/refresh') {
        proactiveRefreshCount += 1;
        return jsonResponse(200, {
          accessToken: 'jwt-fresh-4',
          refreshToken: 'rt-proactive-2',
          expiresAt: '2026-12-04T12:00:00Z',
          user: newUser,
        });
      }
      if (url.startsWith('/api/auth/admin/users')) {
        return jsonResponse(401, { error: 'still unauthorized', code: 'unauthorized' });
      }
      throw new Error(`Unexpected ${url}`);
    },
  });
  await assert.rejects(
    client4.ListAuthUsers(''),
    (err) => err instanceof webAuthMod.WebAuthHttpError && err.status === 401
  );
  assert.equal(proactiveRefreshCount, 1, 'must not refresh twice after proactive refresh');
});

test('AuthSignInModal loadGen fencing prevents slow refreshStatus from overwriting newer sign-in or sign-out state', async () => {
  let resolveSlowSession;
  const slowSessionPromise = new Promise((resolve) => {
    resolveSlowSession = resolve;
  });

  const signedOut = { signedIn: false, userId: '', displayName: '', email: '', role: '' };
  const signedIn = {
    signedIn: true,
    userId: 'u-will',
    displayName: 'Will MacKenzie',
    email: 'will@gov.bc.ca',
    role: 'custodian',
    canManageUsers: true,
  };

  const port = {
    GetAuthSession: () => slowSessionPromise,
    GetEditLockStatus: async () => ({ locked: !ctx.session?.signedIn, signedIn: Boolean(ctx.session?.signedIn) }),
    SignInWithPassword: async () => signedIn,
    SignOut: async () => signedOut,
  };

  const ctx = componentFunctions(
    'AuthSignInModal.svelte',
    [
      'dispatchAuthChanged',
      'formatRoleLabel',
      'clearSensitiveFields',
      'refreshLockAndNotify',
      'refreshStatus',
      'handlePasswordSignIn',
    ],
    {
      window: { dispatchEvent() {} },
      CustomEvent: class {
        constructor(type) {
          this.type = type;
        }
      },
      port,
      mode: 'desktop',
      contextId: 'ctx-1',
      activeProject: 'Sample',
      plotCount: 1,
      session: signedOut,
      lockStatus: { locked: true, signedIn: false },
      loading: false,
      working: false,
      loadGen: 0,
      error: '',
      notice: '',
      signedInTab: 'account',
      signedOutTab: 'signin',
      signInEmail: 'will@gov.bc.ca',
      signInPassword: 'CustodianPass2026',
      registerPassword: '',
      registerConfirmPassword: '',
      resetCode: '',
      resetNewPassword: '',
      resetConfirmPassword: '',
      onstatuschange: () => {},
      notifications: { success() {}, info() {} },
    }
  );

  // Start slow refreshStatus (returns stale signed-out state later)
  const slowRefresh = ctx.actions.refreshStatus();
  // User signs in immediately before slow refresh resolves
  await ctx.actions.handlePasswordSignIn({ preventDefault() {} });
  assert.equal(ctx.session.signedIn, true);
  assert.equal(ctx.session.userId, 'u-will');

  // Now slow refresh resolves with stale signed-out session
  resolveSlowSession(signedOut);
  await slowRefresh;
  assert.equal(ctx.session.signedIn, true, 'stale refreshStatus must not overwrite newer signed-in session');
  assert.equal(ctx.session.userId, 'u-will');
});

test('CloudSyncAuthPanel renders unified VPro Account HTTPS sync UI and collapsed Advanced Direct PostgreSQL disclosure', () => {
  const authPanelSrc = readFileSync(srcPath('admin/CloudSyncAuthPanel.svelte'), 'utf8');
  const AuthPanel = serverComponent(authPanelSrc, 'admin/CloudSyncAuthPanel.svelte', {
    '@lucide/svelte': iconsProxy,
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
  });

  const baseProps = {
    busy: false,
    operationHeld: false,
    activeRoleMode: 'custodian',
    configStatus: {
      configured: true,
      configSource: 'vpro_account',
      transportMode: 'vpro_account',
      serverUrl: 'https://vpro.devl.boostao.ca',
      vproAccountRole: 'custodian',
      envFileDetected: false,
      activeRoleMode: 'custodian',
      hasContributorCreds: false,
      hasCustodianCreds: false,
      sessionOverride: false,
      port: 5432,
      database: 'becmaster',
      sslMode: 'require',
    },
    connectionReport: null,
    pullStandardsResult: null,
    selectedRoleMode: 'custodian',
    overrideHost: '',
    overridePort: '5432',
    overrideDatabase: '',
    overrideSslMode: 'require',
    overrideUser: '',
    overridePassword: '',
    overrideAdminUser: '',
    overrideAdminPassword: '',
    authSession: {
      signedIn: true,
      userId: 'u-will',
      email: 'will@gov.bc.ca',
      displayName: 'Will MacKenzie',
      role: 'custodian',
      authServerUrl: 'https://vpro.devl.boostao.ca',
      canManageUsers: true,
    },
    onSwitchRoleAndConnect: () => {},
    onSyncProvincialStandards: () => {},
    onApplySessionConfig: () => {},
  };

  // 1. Signed-in Custodian in VPro Account mode: calm VPro Account banner, no legacy PG warning, no manual role dropdown, collapsed Advanced disclosure
  const custodianVProHtml = render(AuthPanel, { props: baseProps }).body;
  assert.match(custodianVProHtml, /data-cloud-vpro-account-banner/);
  assert.match(custodianVProHtml, /VPro Account \(vpro\.devl\.boostao\.ca\)/);
  assert.match(custodianVProHtml, /Custodian Admin/);
  assert.match(custodianVProHtml, /data-cloud-users-toggle/);
  assert.doesNotMatch(custodianVProHtml, /data-cloud-pg-credentials-notice/);
  assert.doesNotMatch(custodianVProHtml, /id="cloud-role-mode-select"/);
  assert.match(custodianVProHtml, /<details\b(?![^>]*\bopen\b)[^>]*data-session-override-panel/);
  assert.match(custodianVProHtml, /Advanced: Direct PostgreSQL Connection/);

  // 2. Signed-in Viewer in VPro Account mode: displays Viewer (Read-Only) role badge and hides Users & Roles button
  const viewerVProHtml = render(AuthPanel, {
    props: {
      ...baseProps,
      activeRoleMode: 'contributor',
      selectedRoleMode: 'contributor',
      configStatus: {
        ...baseProps.configStatus,
        activeRoleMode: 'contributor',
        vproAccountRole: 'viewer',
      },
      authSession: {
        ...baseProps.authSession,
        userId: 'u-viewer',
        email: 'field@example.ca',
        displayName: 'Field Viewer',
        role: 'viewer',
        canManageUsers: false,
      },
    },
  }).body;
  assert.match(viewerVProHtml, /data-cloud-vpro-account-banner/);
  assert.match(viewerVProHtml, /Viewer \(Read-Only\)/);
  assert.doesNotMatch(viewerVProHtml, /data-cloud-users-toggle/);
  assert.doesNotMatch(viewerVProHtml, /data-cloud-pg-credentials-notice/);

  // 3. Explicit Direct PG session override takes precedence over VPro Account mode and explains how to return
  const directOverrideHtml = render(AuthPanel, {
    props: {
      ...baseProps,
      configStatus: {
        ...baseProps.configStatus,
        configSource: 'session',
        transportMode: 'direct_pg',
        sessionOverride: true,
        hasCustodianCreds: true,
      },
    },
  }).body;
  assert.doesNotMatch(directOverrideHtml, /data-cloud-vpro-account-banner/);
  assert.match(directOverrideHtml, /id="cloud-role-mode-select"/);
  assert.match(directOverrideHtml, /Session Override \(session\)/);
  assert.match(directOverrideHtml, /return to\s+automatic VPro Account Cloud Sync/);

  // 4. Live connected server role overrides stale cached JWT role in header badge & banner (promotion & demotion)
  const demotedLiveHtml = render(AuthPanel, {
    props: {
      ...baseProps,
      activeRoleMode: 'contributor',
      configStatus: {
        ...baseProps.configStatus,
        activeRoleMode: 'contributor',
        vproAccountRole: 'contributor',
      },
      connectionReport: {
        connected: true,
        activeRoleMode: 'viewer',
        configSource: 'vpro_account',
        latencyMs: 15,
        serverVersion: 'vpro-sync',
        database: 'becmaster',
        sslMode: 'https',
        schemasBootstrapped: true,
        canReadMaster: true,
        canSubmitStaging: false,
        canMergeMaster: false,
        canBootstrapSchema: false,
        becmasterPlotCount: 100,
        becmasterVegCount: 2000,
        pendingSubmissionCount: 0,
        snapshotCount: 1,
        checkedAt: '2026-12-04T18:00:00Z',
      },
      authSession: {
        ...baseProps.authSession,
        role: 'contributor',
        canManageUsers: false,
      },
    },
  }).body;
  assert.match(demotedLiveHtml, /Viewer \(Read-Only\)/);
  assert.doesNotMatch(demotedLiveHtml, /data-cloud-role-badge="contributor"[^>]*>\s*Contributor\s*</);
});

test('CloudSyncWorkbench reloads cloud config status and clears stale connection report on vpro:auth-changed', async () => {
  const client = await import('svelte/internal/client');
  let script = readFileSync(srcPath('admin/CloudSyncWorkbench.svelte'), 'utf8').match(
    /<script lang="ts">([\s\S]*?)<\/script>/
  )[1];
  script = script.replace(
    'oncontextswitched?: (state: unknown) => void;',
    'oncontextswitched?: (state: unknown) => void; inspect?: (v: any) => void;'
  );
  script = script.replace('oncontextswitched,', 'oncontextswitched, inspect,');
  script += `\n$effect(() => inspect?.({
    getState: () => ({ configStatus, connectionReport, activeRoleMode, selectedRoleMode }),
    switchRoleAndConnect,
  }));`;

  const compiled = compile(`<script lang="ts">${script}</script>`, { generate: 'client' });
  assert.equal(compiled.warnings.length, 0);

  const listeners = new Map();
  const fakeWindow = {
    addEventListener(type, fn) {
      listeners.set(type, fn);
    },
    removeEventListener(type, fn) {
      if (listeners.get(type) === fn) listeners.delete(type);
    },
  };
  const mountCallbacks = [];
  const mountCleanups = [];
  const destroyCallbacks = [];
  const cloudMod = loadTypeScript('admin/cloudSyncWorkbench.ts', {
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
  });
  const cjsMod = { exports: {} };
  vm.runInNewContext(
    ts.transpileModule(compiled.js.code, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText,
    {
      module: cjsMod,
      exports: cjsMod.exports,
      window: fakeWindow,
      structuredClone,
      queueMicrotask,
      Promise,
      Set,
      Number,
      String,
      Object,
      require(name) {
        if (name === 'svelte') {
          return {
            onMount: (fn) => mountCallbacks.push(fn),
            onDestroy: (fn) => destroyCallbacks.push(fn),
          };
        }
        if (name === 'svelte/internal/client') return client;
        if (name === 'svelte/internal/init-operations') return {};
        if (name.startsWith('svelte/')) return require(name);
        if (name === './cloudSyncWorkbench') return cloudMod;
        throw new Error(`Unexpected module ${name}`);
      },
    }
  );

  let statusResponses = [
    {
      configured: false,
      configSource: 'unconfigured',
      transportMode: 'direct_pg',
      envFileDetected: false,
      activeRoleMode: 'contributor',
      hasContributorCreds: false,
      hasCustodianCreds: false,
      sessionOverride: false,
      port: 5432,
      database: 'becmaster',
      sslMode: 'require',
    },
    {
      configured: true,
      configSource: 'vpro_account',
      transportMode: 'vpro_account',
      serverUrl: 'https://vpro.devl.boostao.ca',
      vproAccountRole: 'custodian',
      envFileDetected: false,
      activeRoleMode: 'custodian',
      hasContributorCreds: false,
      hasCustodianCreds: false,
      sessionOverride: false,
      port: 5432,
      database: 'becmaster',
      sslMode: 'require',
    },
  ];
  let configureCalls = 0;
  let testCalls = 0;
  let nextTestRole = 'custodian';
  const mockPort = {
    async getCloudSyncConfigStatus() {
      return statusResponses.shift() ?? statusResponses[0];
    },
    async configureCloudSyncSession() {
      configureCalls += 1;
      throw new Error('configureCloudSyncSession must not be called in vpro_account mode');
    },
    async testCloudConnection() {
      testCalls += 1;
      return {
        connected: true,
        activeRoleMode: nextTestRole,
        configSource: 'vpro_account',
        latencyMs: 18,
        serverVersion: 'vpro-sync',
        database: 'becmaster',
        sslMode: 'https',
        schemasBootstrapped: true,
        canReadMaster: true,
        canSubmitStaging: nextTestRole !== 'viewer',
        canMergeMaster: nextTestRole === 'custodian',
        canBootstrapSchema: nextTestRole === 'custodian',
        becmasterPlotCount: 100,
        becmasterVegCount: 2000,
        pendingSubmissionCount: 1,
        snapshotCount: 2,
        checkedAt: '2026-12-04T18:00:00Z',
      };
    },
  };

  let api = null;
  const cleanup = client.effect_root(() => {
    cjsMod.exports.default(
      {},
      {
        contextId: 'ctx-1',
        activeProject: 'Sample',
        port: mockPort,
        inspect: (v) => {
          api = v;
        },
      }
    );
  });

  client.flush();
  for (const fn of mountCallbacks) {
    const ret = fn();
    if (typeof ret === 'function') mountCleanups.push(ret);
  }
  await new Promise((r) => setTimeout(r, 0));
  client.flush();

  assert.equal(api.getState().configStatus.transportMode, 'direct_pg');
  assert.equal(listeners.has('vpro:auth-changed'), true);

  // Sign-in fires vpro:auth-changed -> reloads configStatus into vpro_account mode
  listeners.get('vpro:auth-changed')();
  await new Promise((r) => setTimeout(r, 0));
  client.flush();

  assert.equal(api.getState().configStatus.transportMode, 'vpro_account');
  assert.equal(api.getState().activeRoleMode, 'custodian');

  // Test Connection calls testCloudConnection directly without calling configureCloudSyncSession
  await api.switchRoleAndConnect();
  client.flush();
  assert.equal(configureCalls, 0);
  assert.equal(testCalls, 1);
  assert.equal(api.getState().connectionReport?.connected, true);

  // Live "viewer" role from GET /api/cloud/v1/status must NOT write "viewer" into selectedRoleMode (<select> state)
  nextTestRole = 'viewer';
  await api.switchRoleAndConnect();
  client.flush();
  assert.equal(testCalls, 2);
  assert.equal(api.getState().connectionReport?.activeRoleMode, 'viewer');
  assert.equal(api.getState().activeRoleMode, 'contributor');
  assert.notEqual(api.getState().selectedRoleMode, 'viewer');

  for (const fn of mountCleanups) fn();
  for (const fn of destroyCallbacks) fn();
  cleanup();
  assert.equal(listeners.has('vpro:auth-changed'), false);
});
