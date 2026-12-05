import type { BGCTileCacheOpResult, BGCTileCacheStatus } from '../../bindings/github.com/boostao/vpro/app';

export const BEC_ZONE_NAMES: Readonly<Record<string, string>> = Object.freeze({
  BAFA: 'Boreal Altai Fescue Alpine',
  BG: 'Bunchgrass',
  BWBS: 'Boreal White and Black Spruce',
  CDF: 'Coastal Douglas-fir',
  CMA: 'Coastal Mountain-heather Alpine',
  CWH: 'Coastal Western Hemlock',
  ESSF: 'Engelmann Spruce - Subalpine Fir',
  ICH: 'Interior Cedar - Hemlock',
  IDF: 'Interior Douglas-fir',
  IMA: 'Interior Mountain-heather Alpine',
  MH: 'Mountain Hemlock',
  MS: 'Montane Spruce',
  PP: 'Ponderosa Pine',
  SBPS: 'Sub-Boreal Pine - Spruce',
  SBS: 'Sub-Boreal Spruce',
  SWB: 'Spruce - Willow - Birch',
});

export const DEFAULT_LIVE_BGC_TILE_URL = 'https://tileserver.thebeczone.ca/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf';

export const DESKTOP_BGC_TILE_URL = '/bgc-tiles/{z}/{x}/{y}.pbf';

export const LIVE_BGC_VECTOR_LAYER = 'BC_BGC_v13_26';

export const BC_BGC_TILE_BOUNDS: [number, number, number, number] = [-139.061302, 48.296809, -114.054151, 60.001928];

export const BGC_FEATURE_INSPECT_EVENT = 'vpro:bgc-feature-inspect';

export type { BGCTileCacheStatus, BGCTileCacheOpResult };

export interface BGCTileCachePort {
  getStatus(): Promise<BGCTileCacheStatus>;
  preCacheOverview(): Promise<BGCTileCacheOpResult>;
  preCacheArea(
    minLon: number,
    minLat: number,
    maxLon: number,
    maxLat: number,
    maxZoom: number
  ): Promise<BGCTileCacheOpResult>;
  clearCache(): Promise<BGCTileCacheStatus>;
}

export interface BGCFeatureInspectInfo {
  bgcUnit: string;
  zone: string;
  subZone: string;
  zoneName: string;
  lngLat?: [number, number];
}

export interface MapBoundsLike {
  getWest(): number;
  getSouth(): number;
  getEast(): number;
  getNorth(): number;
}

export const BEC_ZONES_4 = ['BAFA', 'BWBS', 'ESSF', 'SBPS'] as const;
export const BEC_ZONES_3 = ['CDF', 'CMA', 'CWH', 'ICH', 'IDF', 'IMA', 'SBS', 'SWB'] as const;
export const BEC_ZONES_2 = ['BG', 'MH', 'MS', 'PP'] as const;

export function parseBECZoneFromBGC(raw: string | null | undefined): {
  zone: string;
  subZone: string;
  bgcUnit: string;
  zoneName: string;
} {
  const compact = String(raw ?? '').replace(/\s+/g, '');
  if (!compact) {
    return { zone: '', subZone: '', bgcUnit: '', zoneName: '' };
  }
  const upper = compact.toUpperCase();
  for (const prefix of BEC_ZONES_4) {
    if (upper.startsWith(prefix)) {
      const subZone = compact.slice(4);
      return { zone: prefix, subZone, bgcUnit: `${prefix}${subZone}`, zoneName: BEC_ZONE_NAMES[prefix] ?? '' };
    }
  }
  for (const prefix of BEC_ZONES_3) {
    if (upper.startsWith(prefix)) {
      const subZone = compact.slice(3);
      return { zone: prefix, subZone, bgcUnit: `${prefix}${subZone}`, zoneName: BEC_ZONE_NAMES[prefix] ?? '' };
    }
  }
  for (const prefix of BEC_ZONES_2) {
    if (upper.startsWith(prefix)) {
      const subZone = compact.slice(2);
      return { zone: prefix, subZone, bgcUnit: `${prefix}${subZone}`, zoneName: BEC_ZONE_NAMES[prefix] ?? '' };
    }
  }
  return { zone: '', subZone: '', bgcUnit: compact, zoneName: '' };
}

export function extractBGCFeatureInfo(
  props: Record<string, unknown> | null | undefined,
  lngLat?: [number, number]
): BGCFeatureInspectInfo | null {
  if (!props || typeof props !== 'object') return null;
  const readStr = (key: string): string => {
    const val = props[key];
    return typeof val === 'string' ? val.trim() : val != null ? String(val).trim() : '';
  };
  const rawBgc = readStr('BGC');
  const rawMapLabel = readStr('MAP_LABEL');
  const rawBgcLabel = readStr('BGC_LABEL');
  const rawZone = readStr('ZONE').toUpperCase();
  const rawSubZone = `${readStr('SUBZONE')}${readStr('VARIANT')}${readStr('PHASE')}`;
  const rawZoneName = readStr('ZONE_NAME');

  const sourceCode = rawBgc || rawMapLabel || rawBgcLabel || (rawZone ? `${rawZone}${rawSubZone}` : '');
  if (!sourceCode && !rawZone) return null;

  const parsed = parseBECZoneFromBGC(sourceCode);
  const zone = rawZone || parsed.zone;
  const subZone = rawSubZone || parsed.subZone;
  const bgcUnit = rawBgc || rawMapLabel || parsed.bgcUnit || (zone ? `${zone}${subZone}` : '');
  const zoneName = rawZoneName || (zone ? (BEC_ZONE_NAMES[zone] ?? '') : '');
  return {
    bgcUnit,
    zone,
    subZone,
    zoneName,
    ...(lngLat ? { lngLat } : {}),
  };
}

export interface WailsCallLike {
  ByName?: (methodName: string, ...args: unknown[]) => Promise<unknown>;
}

export function createSpatialServiceBGCTileCachePort(
  spatialService?: Record<string, unknown> | null,
  wailsCall?: WailsCallLike | null
): BGCTileCachePort {
  const invoke = async <T>(methodName: string, ...args: unknown[]): Promise<T> => {
    const bound = spatialService?.[methodName];
    if (typeof bound === 'function') {
      return (await (bound as (...params: unknown[]) => Promise<T>)(...args)) as T;
    }
    if (typeof wailsCall?.ByName === 'function') {
      return (await wailsCall.ByName(`github.com/boostao/vpro/app.SpatialService.${methodName}`, ...args)) as T;
    }
    throw new Error(`Offline BGC tile cache action ${methodName} is unavailable in this environment.`);
  };
  return {
    getStatus: () => invoke<BGCTileCacheStatus>('GetBGCTileCacheStatus'),
    preCacheOverview: () => invoke<BGCTileCacheOpResult>('PreCacheBGCOverview'),
    preCacheArea: (minLon, minLat, maxLon, maxLat, maxZoom) =>
      invoke<BGCTileCacheOpResult>('PreCacheBGCArea', minLon, minLat, maxLon, maxLat, maxZoom),
    clearCache: () => invoke<BGCTileCacheStatus>('ClearBGCTileCache'),
  };
}
