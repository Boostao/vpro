import type { AuthUsersAdminPort, AuthUserRecord } from '../admin/AuthUsersAdminPanel.svelte';
import type { AuthSessionSummary, AuthSignInPort, PasswordResetRequestResult } from '../shell/AuthSignInModal.svelte';

export const WEB_AUTH_STORAGE_KEY = 'vpro.web.auth.v1';

export interface WebAuthResponsePayload {
  accessToken: string;
  refreshToken: string;
  expiresAt: string;
  offlineExpiresAt?: string;
  publicKey?: string;
  kid?: string;
  user: AuthUserRecord;
}

export interface PersistedWebAuthRecord {
  machineId: string;
  refreshToken: string;
  expiresAt: string;
  user: AuthUserRecord;
}

export interface WebAuthStorage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export interface WebAuthClientOptions {
  baseUrl?: string;
  fetchImpl?: typeof fetch;
  storage?: WebAuthStorage | null;
  deviceLabel?: string;
  now?: () => number;
}

export interface WebAuthClient
  extends Omit<AuthSignInPort, 'ListAuthUsers' | 'UpdateAuthUserRole' | 'SetAuthUserDisabled'>, AuthUsersAdminPort {
  getCachedSession: () => AuthSessionSummary | null;
  getMachineId: () => string;
  clearLocalSession: () => void;
}

export class WebAuthHttpError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(message: string, status: number, code = '') {
    super(message);
    this.name = 'WebAuthHttpError';
    this.status = status;
    this.code = code;
  }
}

const EXPIRY_SKEW_MS = 30_000;

function fallbackErrorMessage(status: number, code: string): string {
  switch (code) {
    case 'invalid_credentials':
      return 'Email or password is incorrect.';
    case 'email_exists':
      return 'An account with that email address already exists.';
    case 'account_disabled':
      return 'This account has been disabled. Contact a BECMaster custodian for help.';
    case 'invalid_code':
      return 'That reset code is invalid or has expired.';
    case 'rate_limited':
      return 'Too many attempts. Please wait a few minutes and try again.';
    case 'forbidden':
      return 'Your account does not have permission for this action.';
    case 'unauthorized':
      return 'Your session has expired. Please sign in again.';
    case 'bad_request':
      return 'Please check the entered details and try again.';
    default:
      if (status === 401) return 'Your session has expired. Please sign in again.';
      if (status === 403) return 'Your account does not have permission for this action.';
      if (status === 429) return 'Too many attempts. Please wait a few minutes and try again.';
      return `Authentication request failed (HTTP ${status}).`;
  }
}

function asString(value: unknown, fallback = ''): string {
  return typeof value === 'string' ? value.trim() : fallback;
}

function normalizeUserRecord(raw: unknown): AuthUserRecord | null {
  if (!raw || typeof raw !== 'object') return null;
  const obj = raw as Record<string, unknown>;
  const id = asString(obj.id);
  const email = asString(obj.email);
  if (!id && !email) return null;
  return {
    id,
    email,
    displayName: asString(obj.displayName ?? obj.display_name) || email,
    role: asString(obj.role, 'viewer').toLowerCase() || 'viewer',
    disabled: Boolean(obj.disabled),
    emailVerified: Boolean(obj.emailVerified ?? obj.email_verified),
    createdAt: asString(obj.createdAt ?? obj.created_at),
    lastLoginAt: asString(obj.lastLoginAt ?? obj.last_login_at),
  };
}

function defaultStorage(): WebAuthStorage | null {
  try {
    if (typeof globalThis.localStorage !== 'undefined' && globalThis.localStorage) {
      return globalThis.localStorage;
    }
  } catch {
    // Ignore sandboxed/private storage access restrictions.
  }
  return null;
}

function generateMachineId(): string {
  const cryptoApi = globalThis.crypto;
  if (cryptoApi && typeof cryptoApi.randomUUID === 'function') {
    return `web-${cryptoApi.randomUUID()}`;
  }
  const bytes = new Uint8Array(12);
  if (cryptoApi && typeof cryptoApi.getRandomValues === 'function') {
    cryptoApi.getRandomValues(bytes);
  } else {
    for (let i = 0; i < bytes.length; i += 1) {
      bytes[i] = Math.floor(Math.random() * 256);
    }
  }
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
  return `web-${hex}`;
}

function resolveDefaultDeviceLabel(): string {
  return 'VPro Web Browser';
}

function buildWebSessionSummary(
  user: AuthUserRecord | null,
  opts: {
    machineId: string;
    tokenExpiresAt?: string;
    offlineMode?: boolean;
    baseUrl?: string;
  }
): AuthSessionSummary {
  if (!user || user.disabled) {
    return {
      signedIn: false,
      machineId: opts.machineId,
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
      devFallbackAvailable: false,
      isDevEvaluation: false,
      canEditWorkingProjects: false,
      canEditBecMaster: false,
      authServerUrl: opts.baseUrl || '',
      accountAuthConfigured: true,
      canPushToStaging: false,
      canManageUsers: false,
    };
  }

  const role = (user.role || 'viewer').trim().toLowerCase();
  const isCustodian = role === 'custodian';
  const canPushToStaging = role === 'contributor' || role === 'regional_ecologist' || isCustodian;

  return {
    signedIn: true,
    machineId: opts.machineId,
    userId: user.id,
    displayName: user.displayName || user.email,
    email: user.email,
    role,
    rawRoles: [role],
    identityProvider: 'vpro_account',
    issuer: 'vpro-auth',
    signedInAt: user.lastLoginAt || user.createdAt || '',
    verifiedAt: new Date().toISOString(),
    tokenExpiresAt: opts.tokenExpiresAt || '',
    offlineMode: Boolean(opts.offlineMode),
    oidcConfigured: false,
    devFallbackAvailable: false,
    isDevEvaluation: false,
    canEditWorkingProjects: true,
    canEditBecMaster: isCustodian,
    authServerUrl: opts.baseUrl || '',
    accountAuthConfigured: true,
    canPushToStaging,
    canManageUsers: isCustodian,
  };
}

export function createWebAuthClient(options: WebAuthClientOptions = {}): WebAuthClient {
  const baseUrl = (options.baseUrl ?? '').trim().replace(/\/+$/, '');
  const storage = options.storage !== undefined ? options.storage : defaultStorage();
  const deviceLabel = (options.deviceLabel ?? resolveDefaultDeviceLabel()).trim() || 'VPro Web Browser';
  const now = options.now ?? (() => Date.now());

  let accessToken = '';
  let accessTokenExpiresAt = '';
  let refreshToken = '';
  let cachedUser: AuthUserRecord | null = null;
  let machineId = '';
  let sessionGen = 0;
  let inflightRefresh: { gen: number; promise: Promise<AuthSessionSummary> } | null = null;

  function resolveFetch(): typeof fetch {
    const fn = options.fetchImpl ?? (typeof globalThis.fetch === 'function' ? globalThis.fetch.bind(globalThis) : null);
    if (!fn) {
      throw new Error('Browser fetch is unavailable.');
    }
    return fn;
  }

  function loadPersisted(): PersistedWebAuthRecord | null {
    if (!storage) return null;
    try {
      const raw = storage.getItem(WEB_AUTH_STORAGE_KEY);
      if (!raw) return null;
      const parsed = JSON.parse(raw) as Record<string, unknown>;
      const persistedUser = normalizeUserRecord(parsed.user);
      const token = asString(parsed.refreshToken);
      const mid = asString(parsed.machineId);
      if (mid) machineId = mid;
      if (!token || !persistedUser) return null;
      return {
        machineId: mid || ensureMachineId(),
        refreshToken: token,
        expiresAt: asString(parsed.expiresAt),
        user: persistedUser,
      };
    } catch {
      return null;
    }
  }

  function ensureMachineId(): string {
    if (!machineId) {
      machineId = generateMachineId();
    }
    return machineId;
  }

  function persistState() {
    if (!storage) return;
    try {
      if (!refreshToken || !cachedUser) {
        storage.removeItem(WEB_AUTH_STORAGE_KEY);
        return;
      }
      const record: PersistedWebAuthRecord = {
        machineId: ensureMachineId(),
        refreshToken,
        expiresAt: accessTokenExpiresAt,
        user: cachedUser,
      };
      storage.setItem(WEB_AUTH_STORAGE_KEY, JSON.stringify(record));
    } catch {
      // Ignore storage quota / private mode failures.
    }
  }

  function hydrateFromStorage() {
    if (refreshToken && cachedUser) return;
    const saved = loadPersisted();
    if (!saved) return;
    machineId = saved.machineId;
    refreshToken = saved.refreshToken;
    accessTokenExpiresAt = saved.expiresAt;
    cachedUser = saved.user;
  }

  function currentSummary(offlineMode = false): AuthSessionSummary {
    return buildWebSessionSummary(cachedUser, {
      machineId: ensureMachineId(),
      tokenExpiresAt: accessTokenExpiresAt,
      offlineMode,
      baseUrl,
    });
  }

  function clearLocalSession() {
    sessionGen += 1;
    inflightRefresh = null;
    accessToken = '';
    accessTokenExpiresAt = '';
    refreshToken = '';
    cachedUser = null;
    if (storage) {
      try {
        storage.removeItem(WEB_AUTH_STORAGE_KEY);
      } catch {
        // Ignore storage cleanup errors.
      }
    }
  }

  function applyAuthResponse(payload: WebAuthResponsePayload, expectedGen?: number): AuthSessionSummary {
    if (expectedGen !== undefined && expectedGen !== sessionGen) {
      return currentSummary(false);
    }
    const user = normalizeUserRecord(payload.user);
    if (!user) {
      throw new WebAuthHttpError('Received an incomplete account response from the server.', 500, 'invalid_response');
    }
    if (user.disabled) {
      clearLocalSession();
      return buildWebSessionSummary(null, { machineId: ensureMachineId(), baseUrl });
    }
    accessToken = asString(payload.accessToken);
    refreshToken = asString(payload.refreshToken);
    accessTokenExpiresAt = asString(payload.expiresAt);
    cachedUser = user;
    persistState();
    return buildWebSessionSummary(user, {
      machineId: ensureMachineId(),
      tokenExpiresAt: accessTokenExpiresAt,
      offlineMode: false,
      baseUrl,
    });
  }

  function isAccessTokenFresh(): boolean {
    if (!accessToken) return false;
    if (!accessTokenExpiresAt) return true;
    const expMs = Date.parse(accessTokenExpiresAt);
    if (!Number.isFinite(expMs)) return true;
    return expMs - now() > EXPIRY_SKEW_MS;
  }

  async function parseResponseJson<T>(response: Response): Promise<T> {
    const text = await response.text();
    let parsed: unknown = null;
    if (text.trim().length > 0) {
      try {
        parsed = JSON.parse(text);
      } catch {
        parsed = null;
      }
    }
    if (!response.ok) {
      const obj = parsed && typeof parsed === 'object' ? (parsed as Record<string, unknown>) : {};
      const code = asString(obj.code);
      const serverMessage = asString(obj.error) || asString(obj.message);
      throw new WebAuthHttpError(serverMessage || fallbackErrorMessage(response.status, code), response.status, code);
    }
    return (parsed ?? {}) as T;
  }

  async function requestJson<T>(
    path: string,
    init: { method: string; body?: unknown; bearerToken?: string }
  ): Promise<T> {
    const fetchFn = resolveFetch();
    const headers: Record<string, string> = {
      Accept: 'application/json',
    };
    if (init.body !== undefined) {
      headers['Content-Type'] = 'application/json';
    }
    if (init.bearerToken) {
      headers.Authorization = `Bearer ${init.bearerToken}`;
    }
    const response = await fetchFn(`${baseUrl}${path}`, {
      method: init.method,
      headers,
      body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
    });
    return parseResponseJson<T>(response);
  }

  async function refreshSession(): Promise<AuthSessionSummary> {
    hydrateFromStorage();
    const gen = sessionGen;
    if (!refreshToken) {
      clearLocalSession();
      return buildWebSessionSummary(null, { machineId: ensureMachineId(), baseUrl });
    }
    if (inflightRefresh && inflightRefresh.gen === gen) {
      return inflightRefresh.promise;
    }

    const tokenToUse = refreshToken;
    const mid = ensureMachineId();
    const entry: { gen: number; promise: Promise<AuthSessionSummary> } = {
      gen,
      promise: Promise.resolve(buildWebSessionSummary(null, { machineId: mid, baseUrl })),
    };
    const run = (async () => {
      try {
        const payload = await requestJson<WebAuthResponsePayload>('/api/auth/refresh', {
          method: 'POST',
          body: { refreshToken: tokenToUse, machineId: mid },
        });
        if (gen !== sessionGen) {
          return currentSummary(false);
        }
        return applyAuthResponse(payload, gen);
      } catch (cause) {
        if (gen === sessionGen && cause instanceof WebAuthHttpError && (cause.status === 401 || cause.status === 403)) {
          clearLocalSession();
        }
        throw cause;
      } finally {
        if (inflightRefresh === entry) {
          inflightRefresh = null;
        }
      }
    })();

    entry.promise = run;
    inflightRefresh = entry;
    return run;
  }

  async function authorizedRequest<T>(path: string, init: { method: string; body?: unknown }): Promise<T> {
    hydrateFromStorage();
    let refreshed = false;
    if (!isAccessTokenFresh()) {
      if (!refreshToken) {
        throw new WebAuthHttpError('Sign in to continue.', 401, 'unauthorized');
      }
      await refreshSession();
      refreshed = true;
      if (!accessToken) {
        throw new WebAuthHttpError('Sign in to continue.', 401, 'unauthorized');
      }
    }
    const genBeforeRequest = sessionGen;
    try {
      return await requestJson<T>(path, { ...init, bearerToken: accessToken });
    } catch (cause) {
      if (
        !refreshed &&
        genBeforeRequest === sessionGen &&
        cause instanceof WebAuthHttpError &&
        cause.status === 401 &&
        refreshToken
      ) {
        await refreshSession();
        if (!accessToken || genBeforeRequest !== sessionGen) {
          throw new WebAuthHttpError('Your session has expired. Please sign in again.', 401, 'unauthorized');
        }
        return requestJson<T>(path, { ...init, bearerToken: accessToken });
      }
      throw cause;
    }
  }

  hydrateFromStorage();

  return {
    getCachedSession(): AuthSessionSummary | null {
      hydrateFromStorage();
      if (!cachedUser || !refreshToken) return null;
      return buildWebSessionSummary(cachedUser, {
        machineId: ensureMachineId(),
        tokenExpiresAt: accessTokenExpiresAt,
        offlineMode: false,
        baseUrl,
      });
    },

    getMachineId(): string {
      return ensureMachineId();
    },

    clearLocalSession,

    async GetAuthSession(): Promise<AuthSessionSummary> {
      hydrateFromStorage();
      const gen = sessionGen;
      if (!refreshToken && !accessToken) {
        return buildWebSessionSummary(null, { machineId: ensureMachineId(), baseUrl });
      }

      if (!isAccessTokenFresh() && refreshToken) {
        try {
          const next = await refreshSession();
          return gen === sessionGen ? next : currentSummary(false);
        } catch (cause) {
          if (gen !== sessionGen) {
            return currentSummary(false);
          }
          if (cause instanceof WebAuthHttpError && (cause.status === 401 || cause.status === 403)) {
            return buildWebSessionSummary(null, { machineId: ensureMachineId(), baseUrl });
          }
          if (cachedUser) {
            return currentSummary(true);
          }
          return buildWebSessionSummary(null, { machineId: ensureMachineId(), baseUrl });
        }
      }

      try {
        const res = await authorizedRequest<{ user?: AuthUserRecord }>('/api/auth/me', { method: 'GET' });
        if (gen !== sessionGen) {
          return currentSummary(false);
        }
        const liveUser = normalizeUserRecord(res.user);
        if (!liveUser || liveUser.disabled) {
          clearLocalSession();
          return buildWebSessionSummary(null, { machineId: ensureMachineId(), baseUrl });
        }
        cachedUser = liveUser;
        persistState();
        return currentSummary(false);
      } catch (cause) {
        if (gen !== sessionGen) {
          return currentSummary(false);
        }
        if (cause instanceof WebAuthHttpError && (cause.status === 401 || cause.status === 403)) {
          clearLocalSession();
          return buildWebSessionSummary(null, { machineId: ensureMachineId(), baseUrl });
        }
        if (cachedUser) {
          return currentSummary(true);
        }
        return buildWebSessionSummary(null, { machineId: ensureMachineId(), baseUrl });
      }
    },

    async RegisterAccount(email: string, displayName: string, password: string): Promise<AuthSessionSummary> {
      const gen = ++sessionGen;
      inflightRefresh = null;
      const payload = await requestJson<WebAuthResponsePayload>('/api/auth/register', {
        method: 'POST',
        body: {
          email: email.trim(),
          displayName: displayName.trim(),
          password,
          machineId: ensureMachineId(),
          deviceLabel,
        },
      });
      return applyAuthResponse(payload, gen);
    },

    async SignInWithPassword(email: string, password: string): Promise<AuthSessionSummary> {
      const gen = ++sessionGen;
      inflightRefresh = null;
      const payload = await requestJson<WebAuthResponsePayload>('/api/auth/login', {
        method: 'POST',
        body: {
          email: email.trim(),
          password,
          machineId: ensureMachineId(),
          deviceLabel,
        },
      });
      return applyAuthResponse(payload, gen);
    },

    async RequestPasswordReset(email: string): Promise<PasswordResetRequestResult> {
      const res = await requestJson<PasswordResetRequestResult>('/api/auth/forgot-password', {
        method: 'POST',
        body: { email: email.trim() },
      });
      return {
        ok: Boolean(res?.ok ?? true),
        message: asString(res?.message) || 'If an account exists for that email, a reset code has been sent.',
      };
    },

    async ConfirmPasswordReset(email: string, code: string, newPassword: string): Promise<AuthSessionSummary> {
      const gen = ++sessionGen;
      inflightRefresh = null;
      const payload = await requestJson<WebAuthResponsePayload>('/api/auth/reset-password', {
        method: 'POST',
        body: {
          email: email.trim(),
          code: code.trim().toUpperCase(),
          newPassword,
          machineId: ensureMachineId(),
          deviceLabel,
        },
      });
      return applyAuthResponse(payload, gen);
    },

    async SignOut(): Promise<AuthSessionSummary> {
      hydrateFromStorage();
      const tokenToRevoke = refreshToken;
      clearLocalSession();
      if (tokenToRevoke) {
        try {
          await requestJson<{ ok?: boolean }>('/api/auth/logout', {
            method: 'POST',
            body: { refreshToken: tokenToRevoke },
          });
        } catch {
          // Best-effort revocation; local session is already cleared.
        }
      }
      return buildWebSessionSummary(null, { machineId: ensureMachineId(), baseUrl });
    },

    async ListAuthUsers(query: string): Promise<AuthUserRecord[]> {
      const cleaned = query.trim();
      const path = cleaned ? `/api/auth/admin/users?q=${encodeURIComponent(cleaned)}` : '/api/auth/admin/users';
      const res = await authorizedRequest<{ users?: unknown[] }>(path, { method: 'GET' });
      const rawUsers = Array.isArray(res?.users) ? res.users : [];
      return rawUsers.map(normalizeUserRecord).filter((u): u is AuthUserRecord => u !== null);
    },

    async UpdateAuthUserRole(userID: string, role: string): Promise<AuthUserRecord> {
      const res = await authorizedRequest<{ user?: unknown }>(
        `/api/auth/admin/users/${encodeURIComponent(userID.trim())}/role`,
        {
          method: 'PATCH',
          body: { role: role.trim().toLowerCase() },
        }
      );
      const user = normalizeUserRecord(res?.user);
      if (!user) {
        throw new WebAuthHttpError('Server did not return the updated user record.', 500, 'invalid_response');
      }
      return user;
    },

    async SetAuthUserDisabled(userID: string, disabled: boolean): Promise<AuthUserRecord> {
      const res = await authorizedRequest<{ user?: unknown }>(
        `/api/auth/admin/users/${encodeURIComponent(userID.trim())}/status`,
        {
          method: 'PATCH',
          body: { disabled: Boolean(disabled) },
        }
      );
      const user = normalizeUserRecord(res?.user);
      if (!user) {
        throw new WebAuthHttpError('Server did not return the updated user record.', 500, 'invalid_response');
      }
      return user;
    },
  };
}

let singletonClient: WebAuthClient | null = null;

export function getDefaultWebAuthClient(): WebAuthClient {
  if (!singletonClient) {
    singletonClient = createWebAuthClient();
  }
  return singletonClient;
}
