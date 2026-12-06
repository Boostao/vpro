import { triggerBrowserDownload } from './wailsWebRuntime';
import { isExportQueueBusyError } from './webMeta';
import {
  BECMasterHttpError,
  type BECMasterDownloadRequest,
  type BECMasterDownloadResponse,
  type BECMasterFilterOptions,
  type BECMasterFilterRequest,
  type BECMasterFilterResult,
} from './webBECMasterTypes';

export { triggerBrowserDownload };

export { BECMASTER_DOWNLOAD_FORMATS, BECMasterHttpError } from './webBECMasterTypes';
export type {
  BECMasterBoundingBox,
  BECMasterCodedOption,
  BECMasterDownloadFormat,
  BECMasterDownloadFormatOption,
  BECMasterDownloadRequest,
  BECMasterDownloadResponse,
  BECMasterFilterOptions,
  BECMasterFilterRequest,
  BECMasterFilterResult,
  BECMasterFilterState,
  BECMasterLonLat,
  BECMasterMapPoint,
  BECMasterProjectOption,
  BECMasterPublicationOption,
  BECMasterSelectMode,
  WebExplorerTabId,
  WebExplorerUrlState,
} from './webBECMasterTypes';

export {
  buildFilterRequestFromState,
  computeAvailableSubzones,
  countActiveFilters,
  createEmptyBECMasterFilterState,
  formatByteSize,
  formatExplorerUrlQuery,
  hasActiveFilterSelections,
  normalizeBoundingBox,
  parseBoundingBoxFromState,
  parseExplorerUrlState,
  pruneSelectedSubzones,
  sanitizePolygonRings,
  syncExplorerUrlState,
} from './webBECMasterUrlState';

export {
  BC_DEFAULT_BOUNDS,
  DEFAULT_WEB_MAP_BASEMAP,
  WEB_BC_TILE_BOUNDS,
  WEB_LIVE_BGC_TILE_URL,
  WEB_LIVE_BGC_VECTOR_LAYER,
  WEB_MAP_BASEMAPS,
  buildBBoxGeoJSON,
  buildBECZoneFillMatch,
  buildPlotsGeoJSON,
  buildWebExplorerMapStyle,
  computePointsBounds,
  extractWebBGCFeatureSummary,
} from './webBECMasterMapStyle';
export type { WebBGCFeatureSummary, WebMapBasemapId, WebMapBasemapOption } from './webBECMasterMapStyle';

const WEB_SESSION_HEADER = 'X-VPro-Session';
const SESSION_STORAGE_KEY = 'vpro:web-session-id';
let fallbackWebSessionId = '';

function resolveWebSessionId(): string {
  try {
    if (typeof globalThis.sessionStorage !== 'undefined') {
      const existing = globalThis.sessionStorage.getItem(SESSION_STORAGE_KEY);
      if (existing && existing.trim().length > 0) return existing;
      const created =
        typeof globalThis.crypto?.randomUUID === 'function'
          ? globalThis.crypto.randomUUID()
          : `${Date.now().toString(16)}-${Math.random().toString(16).slice(2)}`;
      globalThis.sessionStorage.setItem(SESSION_STORAGE_KEY, created);
      return created;
    }
  } catch {
    // Restricted storage contexts fall back to an in-memory session ID.
  }
  if (!fallbackWebSessionId) {
    fallbackWebSessionId =
      typeof globalThis.crypto?.randomUUID === 'function'
        ? globalThis.crypto.randomUUID()
        : `${Date.now().toString(16)}-${Math.random().toString(16).slice(2)}`;
  }
  return fallbackWebSessionId;
}

function extractHttpErrorText(bodyText: string, status: number, statusText: string): string {
  const trimmed = bodyText.trim();
  if (trimmed) {
    try {
      const parsed = JSON.parse(trimmed) as unknown;
      if (parsed && typeof parsed === 'object') {
        const obj = parsed as Record<string, unknown>;
        if (typeof obj.error === 'string' && obj.error.trim()) return obj.error.trim();
        if (typeof obj.message === 'string' && obj.message.trim()) return obj.message.trim();
      } else if (typeof parsed === 'string' && parsed.trim()) {
        return parsed.trim();
      }
    } catch {
      return trimmed;
    }
  }
  return statusText ? `HTTP ${status} ${statusText}` : `HTTP ${status}`;
}

function resolveFetch(fetchImpl?: typeof fetch): typeof fetch {
  const fn = fetchImpl ?? (typeof globalThis.fetch === 'function' ? globalThis.fetch.bind(globalThis) : null);
  if (!fn) {
    throw new BECMasterHttpError('Network requests are unavailable in this environment.', 0, false);
  }
  return fn;
}

export async function fetchBECMasterFilterOptions(
  contextId?: string,
  opts?: { fetchImpl?: typeof fetch; signal?: AbortSignal }
): Promise<BECMasterFilterOptions> {
  const fetchFn = resolveFetch(opts?.fetchImpl);
  const query = contextId?.trim() ? `?contextId=${encodeURIComponent(contextId.trim())}` : '';
  const response = await fetchFn(`/api/becmaster/filter-options${query}`, {
    method: 'GET',
    signal: opts?.signal,
    headers: {
      Accept: 'application/json',
      [WEB_SESSION_HEADER]: resolveWebSessionId(),
    },
  });
  const text = await response.text();
  if (!response.ok) {
    const rawMsg = extractHttpErrorText(text, response.status, response.statusText);
    const busy = response.status === 503 || response.status === 429 || isExportQueueBusyError(rawMsg);
    throw new BECMasterHttpError(rawMsg, response.status, busy);
  }
  return JSON.parse(text) as BECMasterFilterOptions;
}

export async function filterBECMasterPlots(
  contextId: string,
  filter: BECMasterFilterRequest,
  opts?: { fetchImpl?: typeof fetch; signal?: AbortSignal }
): Promise<BECMasterFilterResult> {
  const fetchFn = resolveFetch(opts?.fetchImpl);
  const response = await fetchFn('/api/becmaster/filter', {
    method: 'POST',
    signal: opts?.signal,
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      [WEB_SESSION_HEADER]: resolveWebSessionId(),
    },
    body: JSON.stringify({
      contextId: contextId.trim(),
      filter,
    }),
  });
  const text = await response.text();
  if (!response.ok) {
    const rawMsg = extractHttpErrorText(text, response.status, response.statusText);
    const busy = response.status === 503 || response.status === 429 || isExportQueueBusyError(rawMsg);
    throw new BECMasterHttpError(rawMsg, response.status, busy);
  }
  return JSON.parse(text) as BECMasterFilterResult;
}

export async function downloadBECMasterSubset(
  req: BECMasterDownloadRequest,
  opts?: {
    fetchImpl?: typeof fetch;
    signal?: AbortSignal;
    autoDownload?: boolean;
    triggerDownload?: (url: string, filename?: string) => boolean;
  }
): Promise<BECMasterDownloadResponse> {
  const fetchFn = resolveFetch(opts?.fetchImpl);
  const response = await fetchFn('/api/becmaster/download', {
    method: 'POST',
    signal: opts?.signal,
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      [WEB_SESSION_HEADER]: resolveWebSessionId(),
    },
    body: JSON.stringify(req),
  });
  const text = await response.text();
  if (!response.ok) {
    const rawMsg = extractHttpErrorText(text, response.status, response.statusText);
    const busy = response.status === 503 || response.status === 429 || isExportQueueBusyError(rawMsg);
    throw new BECMasterHttpError(rawMsg, response.status, busy);
  }
  const payload = JSON.parse(text) as BECMasterDownloadResponse;
  if (opts?.autoDownload !== false && payload.downloadUrl) {
    const dlFn = opts?.triggerDownload ?? triggerBrowserDownload;
    dlFn(payload.downloadUrl, payload.filename);
  }
  return payload;
}
