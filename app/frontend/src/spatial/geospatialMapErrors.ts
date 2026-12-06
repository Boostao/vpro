import type {
  BGCMapSyncResult,
  BGCMapSyncStatus,
  PMTilesManifest,
  SpatialWorkbenchPayload,
} from '../../bindings/github.com/boostao/vpro/app';
import { getMapBasemapOption, type MapBasemapId } from './geospatialBasemaps';

type PMTilesArchiveStatusExt = NonNullable<PMTilesManifest['archives']>[string] & {
  warning?: string;
};

export function summarizePMTilesManifestWarnings(manifest: PMTilesManifest | null | undefined): string | null {
  if (!manifest?.archives) return null;
  const warnings: string[] = [];
  for (const raw of Object.values(manifest.archives)) {
    const item = raw as PMTilesArchiveStatusExt | undefined;
    const warn = typeof item?.warning === 'string' ? item.warning.trim() : '';
    if (warn && !warnings.includes(warn)) {
      warnings.push(warn);
    }
  }
  return warnings.length > 0 ? warnings.join(' ') : null;
}

export function summarizeArchiveResolution(payload: SpatialWorkbenchPayload | null): string {
  if (!payload?.manifest?.archives) return 'Resolving local map layers...';
  const bgc = payload.manifest.archives['bc-bgc-v13.pmtiles'] as PMTilesArchiveStatusExt | undefined;
  if (!bgc) return 'Built-in Overview Map (z3..6)';
  const minZ = bgc.minZoom > 0 ? bgc.minZoom : 3;
  const maxZ = bgc.maxZoom > 0 ? bgc.maxZoom : 6;
  if (bgc.fullResolution) {
    return `Full-Resolution Provincial Map (z${minZ}..${maxZ})`;
  }
  if (bgc.warning) {
    return `Built-in Overview Fallback (z${minZ}..${maxZ}, local archive unreadable)`;
  }
  return `Built-in Overview Fallback (z${minZ}..${maxZ})`;
}

export function classifyPMTilesMapError(event: unknown): string | null {
  if (!event || typeof event !== 'object') return null;
  const rec = event as Record<string, any>;
  const sourceId = typeof rec.sourceId === 'string' ? rec.sourceId : '';
  const errObj = rec.error;
  const errMsg =
    errObj instanceof Error
      ? errObj.message
      : typeof errObj?.message === 'string'
        ? errObj.message
        : typeof rec.message === 'string'
          ? rec.message
          : '';
  const errUrl = typeof errObj?.url === 'string' ? errObj.url : typeof rec.url === 'string' ? rec.url : '';
  const lowerMsg = errMsg.toLowerCase();
  const lowerUrl = errUrl.toLowerCase();
  const isPMTilesSource =
    sourceId === 'bc_bgc_pmtiles' ||
    sourceId === 'bc_admin_pmtiles' ||
    lowerUrl.includes('.pmtiles') ||
    lowerMsg.includes('pmtiles') ||
    lowerMsg.includes('bad header') ||
    lowerMsg.includes('wrong magic');
  if (!isPMTilesSource) return null;
  if (
    lowerMsg.includes('pmtiles') ||
    lowerMsg.includes('header') ||
    lowerMsg.includes('magic') ||
    lowerMsg.includes('corrupt') ||
    lowerMsg.includes('decompress') ||
    lowerMsg.includes('range') ||
    lowerMsg.includes('fetch') ||
    lowerMsg.includes('404') ||
    lowerMsg.includes('status')
  ) {
    return 'A local PMTiles map archive could not be decoded. Switched to the built-in offline map fallback.';
  }
  return null;
}

export function classifyBasemapError(event: unknown, basemapId: MapBasemapId, online?: boolean): string | null {
  const basemapOpt = getMapBasemapOption(basemapId);
  if (!basemapOpt.online) return null;
  if (online === false) {
    return `${basemapOpt.label} basemap is unavailable while offline. Offline BGC v13, Ecosections, NR Districts, and plot layers remain active.`;
  }
  if (!event || typeof event !== 'object') return null;
  const rec = event as Record<string, any>;
  const sourceId = typeof rec.sourceId === 'string' ? rec.sourceId : '';
  const errObj = rec.error;
  const errMsg =
    errObj instanceof Error
      ? errObj.message
      : typeof errObj?.message === 'string'
        ? errObj.message
        : typeof rec.message === 'string'
          ? rec.message
          : '';
  const errUrl = typeof errObj?.url === 'string' ? errObj.url : typeof rec.url === 'string' ? rec.url : '';
  const lowerUrl = errUrl.toLowerCase();
  const lowerMsg = errMsg.toLowerCase();
  if (
    sourceId === 'vpro_basemap_base' ||
    sourceId === 'vpro_basemap_reference' ||
    lowerUrl.includes('server.arcgisonline.com') ||
    lowerUrl.includes('basemaps.cartocdn.com') ||
    lowerUrl.includes('tile.openstreetmap.org') ||
    lowerUrl.includes('googleapis.com') ||
    lowerUrl.includes('/maps/bc-proxy/basemap') ||
    lowerMsg.includes('server.arcgisonline.com') ||
    lowerMsg.includes('basemaps.cartocdn.com') ||
    lowerMsg.includes('tile.openstreetmap.org') ||
    lowerMsg.includes('googleapis.com') ||
    lowerMsg.includes('/maps/bc-proxy/basemap')
  ) {
    return `${basemapOpt.label} basemap tiles could not be loaded (offline or remote service unreachable). Offline map layers and plots remain active.`;
  }
  return null;
}

export function classifyWMSMapError(event: unknown, wmsEnabled: boolean, online?: boolean): string | null {
  if (!wmsEnabled) return null;
  if (online === false) {
    return 'BC OpenMaps WMS imagery is unreachable while offline. Offline BGC v13, Ecosections, NR Districts, and plot layers remain active.';
  }
  if (!event || typeof event !== 'object') return null;
  const rec = event as Record<string, any>;
  const sourceId = typeof rec.sourceId === 'string' ? rec.sourceId : '';
  if (sourceId === 'vpro_basemap_base' || sourceId === 'vpro_basemap_reference') {
    return null;
  }
  const errObj = rec.error;
  const errMsg =
    errObj instanceof Error
      ? errObj.message
      : typeof errObj?.message === 'string'
        ? errObj.message
        : typeof rec.message === 'string'
          ? rec.message
          : '';
  const errUrl =
    typeof errObj?.url === 'string'
      ? errObj.url
      : typeof rec.tile?.tileID === 'object' || typeof rec.url === 'string'
        ? String(rec.url ?? '')
        : '';
  const lowerUrl = errUrl.toLowerCase();
  const lowerMsg = errMsg.toLowerCase();
  if (
    sourceId === 'bc_openmaps_wms' ||
    lowerUrl.includes('/maps/bc-proxy/wms') ||
    lowerUrl.includes('openmaps.gov.bc.ca') ||
    lowerMsg.includes('/maps/bc-proxy/wms') ||
    lowerMsg.includes('openmaps.gov.bc.ca') ||
    lowerMsg.includes('failed to fetch') ||
    lowerMsg.includes('networkerror') ||
    lowerMsg.includes('load tile')
  ) {
    return 'BC OpenMaps WMS tile request failed (offline or remote service unreachable). Offline map vector layers remain active.';
  }
  return null;
}

export function formatMapByteSize(bytes: number | null | undefined): string {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes <= 0) {
    return '0 B';
  }
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  const kb = bytes / 1024;
  if (kb < 1024) return `${kb.toFixed(kb >= 100 ? 0 : 1)} KB`;
  const mb = kb / 1024;
  if (mb < 1024) return `${mb.toFixed(mb >= 100 ? 1 : 2)} MB`;
  return `${(mb / 1024).toFixed(2)} GB`;
}

export function describeBGCMapSource(status: BGCMapSyncStatus | null | undefined): string {
  if (!status || !status.available || status.activeSource === 'missing') {
    return 'Not installed locally';
  }
  switch (status.activeSource) {
    case 'dataDir':
      return status.fullResolution ? 'Local synced provincial map' : 'Local synced map';
    case 'extraDir':
      return status.fullResolution ? 'Shared local provincial map' : 'Shared local map folder';
    case 'embedded-overview':
      return 'Built-in BC overview map';
    default:
      return status.activeSource;
  }
}

export function formatSyncTimestamp(iso: string | null | undefined): string {
  const trimmed = (iso ?? '').trim();
  if (!trimmed) return 'Not available';
  const parsed = Date.parse(trimmed);
  if (!Number.isFinite(parsed)) return trimmed;
  const d = new Date(parsed);
  const yyyy = d.getUTCFullYear();
  const mm = String(d.getUTCMonth() + 1).padStart(2, '0');
  const dd = String(d.getUTCDate()).padStart(2, '0');
  const hh = String(d.getUTCHours()).padStart(2, '0');
  const min = String(d.getUTCMinutes()).padStart(2, '0');
  return `${yyyy}-${mm}-${dd} ${hh}:${min} UTC`;
}

export function buildUpdatedManifestAfterBGCSync(
  prevManifest: PMTilesManifest | null | undefined,
  syncResult: BGCMapSyncResult
): PMTilesManifest {
  const archiveName = syncResult.archiveName || 'bc-bgc-v13.pmtiles';
  const prevArchives = prevManifest?.archives ?? {};
  const nextStatus = {
    name: archiveName,
    url: `/maps/${archiveName}`,
    source: syncResult.status?.activeSource || 'dataDir',
    available: syncResult.status?.available ?? true,
    fullResolution: syncResult.status?.fullResolution ?? syncResult.maxZoom > 6,
    fallbackOverview: syncResult.status?.fallbackOverview ?? false,
    minZoom: syncResult.minZoom || syncResult.status?.minZoom || 3,
    maxZoom: syncResult.maxZoom || syncResult.status?.maxZoom || 10,
    sizeBytes: syncResult.sizeBytes || syncResult.status?.sizeBytes || 0,
    ...(syncResult.status?.warning ? { warning: syncResult.status.warning } : {}),
  };
  const archives = { ...prevArchives, [archiveName]: nextStatus };
  const ordered = Object.values(archives)
    .filter((item): item is NonNullable<typeof item> => Boolean(item))
    .sort((a, b) => a.name.localeCompare(b.name));
  return {
    schemaVersion: prevManifest?.schemaVersion ?? 1,
    archives,
    ordered,
  };
}
