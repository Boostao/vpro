import {
  BC_OPENMAPS_WMS_OPTIONS,
  DEFAULT_BC_WMS_LAYER,
  INITIAL_LAYER_OPACITY,
  INITIAL_LAYER_VISIBILITY,
  clampLayerOpacity,
  getMapBasemapOption,
  normalizeMapBasemapId,
  resolveInitialBasemap,
  type BCOpenMapsWMSLayerId,
  type MapBasemapId,
  type MapLayerOpacity,
  type MapLayerVisibility,
} from '../geospatialBasemaps';

export const MAP_PREFS_STORAGE_KEY = 'vpro.map.prefs.v1';
export const MAP_PREFS_SCHEMA_VERSION = 2;

export type PlotColorMode = 'status' | 'zone' | 'siteUnit';

export interface MapUserPreferences {
  basemap: MapBasemapId;
  visibility: MapLayerVisibility;
  opacity: MapLayerOpacity;
  wmsLayer: BCOpenMapsWMSLayerId;
  clusterPlots: boolean;
  clusterPlotsExplicit?: boolean;
  colorBy: PlotColorMode;
}

export interface MapPrefsStorageLike {
  getItem(key: string): string | null;
  setItem?(key: string, value: string): void;
  removeItem?(key: string): void;
}

const VALID_COLOR_MODES = new Set<string>(['status', 'zone', 'siteUnit']);
const VALID_WMS_IDS = new Set<string>(BC_OPENMAPS_WMS_OPTIONS.map((opt) => opt.id));

function resolveDefaultStorage(storage?: MapPrefsStorageLike | null): MapPrefsStorageLike | null {
  if (storage !== undefined) return storage;
  try {
    if (typeof window !== 'undefined' && window.localStorage) {
      return window.localStorage;
    }
  } catch {
    return null;
  }
  return null;
}

function asBool(value: unknown, fallback: boolean): boolean {
  return typeof value === 'boolean' ? value : fallback;
}

export function createDefaultMapPrefs(isOnline?: boolean, overrides?: Partial<MapUserPreferences>): MapUserPreferences {
  const base: MapUserPreferences = {
    basemap: resolveInitialBasemap(isOnline),
    visibility: { ...INITIAL_LAYER_VISIBILITY },
    opacity: { ...INITIAL_LAYER_OPACITY },
    wmsLayer: DEFAULT_BC_WMS_LAYER,
    clusterPlots: false,
    clusterPlotsExplicit: false,
    colorBy: 'status',
  };
  if (!overrides) return base;
  return sanitizeMapPrefs(overrides, base);
}

export function sanitizeMapPrefs(raw: unknown, fallback?: MapUserPreferences): MapUserPreferences {
  const base = fallback ?? createDefaultMapPrefs();
  if (!raw || typeof raw !== 'object') {
    return {
      basemap: base.basemap,
      visibility: { ...base.visibility },
      opacity: { ...base.opacity },
      wmsLayer: base.wmsLayer,
      clusterPlots: base.clusterPlots,
      clusterPlotsExplicit: Boolean(base.clusterPlotsExplicit),
      colorBy: base.colorBy,
    };
  }
  const obj = raw as Record<string, unknown>;
  const vis = (obj.visibility && typeof obj.visibility === 'object' ? obj.visibility : {}) as Record<string, unknown>;
  const opa = (obj.opacity && typeof obj.opacity === 'object' ? obj.opacity : {}) as Record<string, unknown>;

  const rawBasemap = typeof obj.basemap === 'string' ? obj.basemap : undefined;
  const basemap = normalizeMapBasemapId(rawBasemap, base.basemap);

  const rawWms = typeof obj.wmsLayer === 'string' ? obj.wmsLayer : '';
  const wmsLayer: BCOpenMapsWMSLayerId = VALID_WMS_IDS.has(rawWms) ? (rawWms as BCOpenMapsWMSLayerId) : base.wmsLayer;

  const rawColorBy = typeof obj.colorBy === 'string' ? obj.colorBy : '';
  const colorBy: PlotColorMode = VALID_COLOR_MODES.has(rawColorBy) ? (rawColorBy as PlotColorMode) : base.colorBy;

  const hasValidClusterBool = typeof obj.clusterPlots === 'boolean';
  const clusterPlots = asBool(obj.clusterPlots, base.clusterPlots);
  const clusterPlotsExplicit =
    obj.clusterPlotsExplicit === true
      ? hasValidClusterBool || Boolean(base.clusterPlotsExplicit)
      : obj.clusterPlotsExplicit === false
        ? false
        : Boolean(base.clusterPlotsExplicit);

  return {
    basemap,
    visibility: {
      bgcFill: asBool(vis.bgcFill, base.visibility.bgcFill),
      bgcLabels: asBool(vis.bgcLabels, base.visibility.bgcLabels),
      bcGovRoads: asBool(vis.bcGovRoads, base.visibility.bcGovRoads),
      forestRegions: asBool(vis.forestRegions, base.visibility.forestRegions),
      ecosections: asBool(vis.ecosections, base.visibility.ecosections),
      nrDistricts: asBool(vis.nrDistricts, base.visibility.nrDistricts),
      hillshade3D: asBool(vis.hillshade3D, base.visibility.hillshade3D),
      bcOpenMapsWMS: asBool(vis.bcOpenMapsWMS, base.visibility.bcOpenMapsWMS),
      discrepancyVectors: asBool(vis.discrepancyVectors, base.visibility.discrepancyVectors),
    },
    opacity: {
      bgc: clampLayerOpacity(typeof opa.bgc === 'number' ? opa.bgc : undefined, base.opacity.bgc),
      admin: clampLayerOpacity(typeof opa.admin === 'number' ? opa.admin : undefined, base.opacity.admin),
      wms: clampLayerOpacity(typeof opa.wms === 'number' ? opa.wms : undefined, base.opacity.wms),
      roads: clampLayerOpacity(typeof opa.roads === 'number' ? opa.roads : undefined, base.opacity.roads),
    },
    wmsLayer,
    clusterPlots,
    clusterPlotsExplicit,
    colorBy,
  };
}

export function loadMapPrefs(options?: {
  storage?: MapPrefsStorageLike | null;
  isOnline?: boolean;
  defaults?: Partial<MapUserPreferences>;
}): MapUserPreferences {
  const defaults = createDefaultMapPrefs(options?.isOnline, options?.defaults);
  const store = resolveDefaultStorage(options?.storage);
  if (!store) return defaults;
  try {
    const raw = store.getItem(MAP_PREFS_STORAGE_KEY);
    if (!raw) return defaults;
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      try {
        store.removeItem?.(MAP_PREFS_STORAGE_KEY);
      } catch {
        // Ignore storage cleanup errors
      }
      return defaults;
    }
    const obj = parsed as Record<string, unknown>;
    const storedVersion = typeof obj.version === 'number' && Number.isFinite(obj.version) ? obj.version : 1;
    let sanitized = sanitizeMapPrefs(parsed, defaults);

    // Migrate legacy v1 prefs where BC Roads was backed by an opaque JPEG basemap cache
    // that blanketed Satellite Hybrid across reloads.
    if (storedVersion < MAP_PREFS_SCHEMA_VERSION && sanitized.visibility.bcGovRoads) {
      sanitized = {
        ...sanitized,
        visibility: { ...sanitized.visibility, bcGovRoads: false },
      };
      if (typeof store.setItem === 'function') {
        try {
          store.setItem(MAP_PREFS_STORAGE_KEY, JSON.stringify({ version: MAP_PREFS_SCHEMA_VERSION, ...sanitized }));
        } catch {
          // Ignore storage quota or restricted WebView write failures
        }
      }
    }

    if (options?.isOnline === false && getMapBasemapOption(sanitized.basemap).online) {
      return { ...sanitized, basemap: 'offline-neutral' };
    }
    return sanitized;
  } catch {
    try {
      store.removeItem?.(MAP_PREFS_STORAGE_KEY);
    } catch {
      // Ignore storage cleanup errors
    }
    return defaults;
  }
}

export function saveMapPrefs(
  prefs: Partial<MapUserPreferences>,
  storage?: MapPrefsStorageLike | null
): MapUserPreferences {
  const store = resolveDefaultStorage(storage);
  const current = store ? loadMapPrefs({ storage: store }) : createDefaultMapPrefs();
  const merged = sanitizeMapPrefs(
    {
      ...current,
      ...prefs,
      visibility: { ...current.visibility, ...(prefs.visibility ?? {}) },
      opacity: { ...current.opacity, ...(prefs.opacity ?? {}) },
    },
    current
  );
  if (store && typeof store.setItem === 'function') {
    try {
      store.setItem(MAP_PREFS_STORAGE_KEY, JSON.stringify({ version: MAP_PREFS_SCHEMA_VERSION, ...merged }));
    } catch {
      // Ignore storage quota or restricted WebView write failures
    }
  }
  return merged;
}

export function resetMapPrefs(storage?: MapPrefsStorageLike | null, isOnline?: boolean): MapUserPreferences {
  const store = resolveDefaultStorage(storage);
  if (store && typeof store.removeItem === 'function') {
    try {
      store.removeItem(MAP_PREFS_STORAGE_KEY);
    } catch {
      // Ignore storage remove failures
    }
  }
  return createDefaultMapPrefs(isOnline);
}
