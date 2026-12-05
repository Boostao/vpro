export interface MapLayerVisibility {
  bgcFill: boolean;
  bgcLabels: boolean;
  ecosections: boolean;
  nrDistricts: boolean;
  forestRegions?: boolean;
  hillshade3D: boolean;
  bcOpenMapsWMS: boolean;
  discrepancyVectors: boolean;
}

export type MapBasemapId =
  | 'offline-neutral'
  | 'esri-hybrid'
  | 'google-hybrid'
  | 'osm-standard'
  | 'bc-gov-topo'
  | 'satellite'
  | 'positron-light'
  | 'positron-dark';

export type BCOpenMapsWMSLayerId = 'bc-parks' | 'bc-painted-relief' | 'bc-ortho-10m' | 'bc-hillshade-bw';

export interface MapBasemapOption {
  id: MapBasemapId;
  label: string;
  shortLabel?: string;
  description?: string;
  online: boolean;
  darkTheme: boolean;
  requiresConfig?: boolean;
  attribution: string;
  baseTiles?: string[];
  referenceTiles?: string[];
  maxZoom?: number;
}

export interface GoogleHybridConfig {
  tileUrlTemplate?: string;
  apiKey?: string;
}

export interface ResolvedGoogleHybridBasemap {
  configured: boolean;
  fallbackActive: boolean;
  baseTiles: string[];
  referenceTiles?: string[];
  attribution: string;
  maxZoom: number;
  statusNote: string;
  validationError: string | null;
}

export interface BCOpenMapsWMSOption {
  id: BCOpenMapsWMSLayerId;
  label: string;
  tileUrl: string;
  attribution: string;
}

export interface MapLayerOpacity {
  bgc: number;
  admin: number;
  wms: number;
}

export const DEFAULT_MAP_BASEMAP: MapBasemapId = 'offline-neutral';

export const GOOGLE_HYBRID_STORAGE_KEY = 'vpro.map.googleHybridConfig';

export const ESRI_IMAGERY_TILE_URL =
  'https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}';

export const ESRI_BOUNDARIES_LABELS_TILE_URL =
  'https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}';

const ESRI_IMAGERY_ATTRIBUTION = 'Esri, Maxar, Earthstar Geographics, GIS User Community';

export const QUICK_BASEMAP_IDS: readonly MapBasemapId[] = [
  'esri-hybrid',
  'google-hybrid',
  'osm-standard',
  'bc-gov-topo',
  'offline-neutral',
];

export const MAP_BASEMAP_OPTIONS: readonly MapBasemapOption[] = [
  {
    id: 'offline-neutral',
    label: 'Offline Neutral',
    shortLabel: 'Offline',
    description: 'Works without internet using built-in BGC and boundary layers.',
    online: false,
    darkTheme: false,
    attribution: '',
  },
  {
    id: 'esri-hybrid',
    label: 'Satellite Hybrid (Imagery + Labels)',
    shortLabel: 'Satellite Hybrid',
    description: 'High-resolution satellite imagery with place names and boundaries.',
    online: true,
    darkTheme: true,
    attribution: ESRI_IMAGERY_ATTRIBUTION,
    baseTiles: [ESRI_IMAGERY_TILE_URL],
    referenceTiles: [ESRI_BOUNDARIES_LABELS_TILE_URL],
    maxZoom: 18,
  },
  {
    id: 'google-hybrid',
    label: 'Google Hybrid',
    shortLabel: 'Google Hybrid',
    description: 'Uses your Google Maps tile URL or API key; falls back to Satellite Hybrid when unconfigured.',
    online: true,
    darkTheme: true,
    requiresConfig: true,
    attribution: ESRI_IMAGERY_ATTRIBUTION,
    baseTiles: [ESRI_IMAGERY_TILE_URL],
    referenceTiles: [ESRI_BOUNDARIES_LABELS_TILE_URL],
    maxZoom: 19,
  },
  {
    id: 'osm-standard',
    label: 'OpenStreetMap',
    shortLabel: 'OpenStreetMap',
    description: 'Community street, road, trail, and place-name base map.',
    online: true,
    darkTheme: false,
    attribution: '(c) OpenStreetMap contributors',
    baseTiles: ['https://tile.openstreetmap.org/{z}/{x}/{y}.png'],
    maxZoom: 19,
  },
  {
    id: 'bc-gov-topo',
    label: 'BC Gov Topographic',
    shortLabel: 'BC Gov Topo',
    description: 'Official British Columbia topographic base map from DataBC.',
    online: true,
    darkTheme: false,
    attribution: 'Government of British Columbia, DataBC',
    baseTiles: ['/maps/bc-proxy/basemap/{z}/{y}/{x}'],
    maxZoom: 17,
  },
  {
    id: 'satellite',
    label: 'Satellite Imagery',
    shortLabel: 'Satellite',
    description: 'Clean satellite imagery without road or place labels.',
    online: true,
    darkTheme: true,
    attribution: ESRI_IMAGERY_ATTRIBUTION,
    baseTiles: [ESRI_IMAGERY_TILE_URL],
    maxZoom: 18,
  },
  {
    id: 'positron-light',
    label: 'Light Gray (Positron-style)',
    shortLabel: 'Light Gray',
    description: 'Subtle light canvas that keeps BGC zone colours prominent.',
    online: true,
    darkTheme: false,
    attribution: 'Esri, HERE, Garmin, (c) OpenStreetMap contributors, GIS user community',
    baseTiles: [
      'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Base/MapServer/tile/{z}/{y}/{x}',
    ],
    referenceTiles: [
      'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Reference/MapServer/tile/{z}/{y}/{x}',
    ],
    maxZoom: 16,
  },
  {
    id: 'positron-dark',
    label: 'Dark Gray (Positron Dark-style)',
    shortLabel: 'Dark Gray',
    description: 'Low-glare dark canvas for high-contrast plot and vector review.',
    online: true,
    darkTheme: true,
    attribution: 'Esri, HERE, Garmin, (c) OpenStreetMap contributors, GIS user community',
    baseTiles: [
      'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Base/MapServer/tile/{z}/{y}/{x}',
    ],
    referenceTiles: [
      'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Reference/MapServer/tile/{z}/{y}/{x}',
    ],
    maxZoom: 16,
  },
];

export const BC_FOREST_REGIONS: ReadonlyArray<{ code: string; name: string; color: string }> = [
  { code: 'RCB', name: 'Cariboo-Chilcotin', color: '#FCBA19' },
  { code: 'RKB', name: 'Kootenay-Boundary', color: '#D8292F' },
  { code: 'RNO', name: 'Northeast', color: '#1A5A96' },
  { code: 'ROM', name: 'Omineca', color: '#003366' },
  { code: 'RSC', name: 'South Coast', color: '#2E8540' },
  { code: 'RSK', name: 'Skeena', color: '#1E5128' },
  { code: 'RTO', name: 'Thompson-Okanagan', color: '#474543' },
  { code: 'RWC', name: 'West Coast', color: '#002244' },
];

export function validateCustomTileTemplate(rawTemplate: string): { valid: boolean; error: string | null } {
  const trimmed = rawTemplate.trim();
  if (!trimmed) {
    return { valid: false, error: null };
  }
  const hasPlaceholders = trimmed.includes('{z}') && trimmed.includes('{x}') && trimmed.includes('{y}');
  if (!hasPlaceholders) {
    return {
      valid: false,
      error: 'Tile URL template must include {z}, {x}, and {y} coordinate placeholders.',
    };
  }
  const probeUrl = trimmed
    .replaceAll('{z}', '5')
    .replaceAll('{x}', '8')
    .replaceAll('{y}', '10')
    .replaceAll('{key}', 'probe')
    .replaceAll('{apiKey}', 'probe');
  let protocol = '';
  let host = '';
  if (typeof URL === 'function') {
    try {
      const parsed = new URL(probeUrl);
      protocol = parsed.protocol.toLowerCase();
      host = parsed.hostname.toLowerCase();
    } catch {
      return {
        valid: false,
        error: 'Enter a valid HTTPS tile URL template (for example https://.../tiles/{z}/{x}/{y}).',
      };
    }
  } else {
    const match = probeUrl.match(/^([a-zA-Z][a-zA-Z0-9+.-]*:)\/\/(\[[^\]]+\]|[^/?#:\s]+)(?::\d+)?(?:[/?#]|$)/);
    if (!match) {
      return {
        valid: false,
        error: 'Enter a valid HTTPS tile URL template (for example https://.../tiles/{z}/{x}/{y}).',
      };
    }
    protocol = match[1].toLowerCase();
    host = match[2].toLowerCase();
  }
  const isLoopback = host === 'localhost' || host === '127.0.0.1' || host === '::1' || host === '[::1]';
  if (protocol !== 'https:' && !(protocol === 'http:' && isLoopback)) {
    return {
      valid: false,
      error: 'Custom tile URLs must use HTTPS (plain HTTP is only allowed for localhost).',
    };
  }
  return { valid: true, error: null };
}

export function resolveGoogleHybridBasemap(config?: GoogleHybridConfig | null): ResolvedGoogleHybridBasemap {
  const template = (config?.tileUrlTemplate ?? '').trim();
  const apiKey = (config?.apiKey ?? '').trim();
  const fallbackNote =
    'No Google Maps tile URL is configured yet, so Google Hybrid is showing Satellite Hybrid (Imagery + Labels). Add a Google Maps tile URL template (and optional API key) in Map & Sync to switch to Google Hybrid tiles.';

  if (!template) {
    const keyOnlyNote = apiKey
      ? 'An API key is saved, but Google Map Tiles also needs a tile URL template with {z}, {x}, and {y} (including your session token or proxy endpoint). Showing Satellite Hybrid (Imagery + Labels) until a tile URL template is added.'
      : fallbackNote;
    return {
      configured: false,
      fallbackActive: true,
      baseTiles: [ESRI_IMAGERY_TILE_URL],
      referenceTiles: [ESRI_BOUNDARIES_LABELS_TILE_URL],
      attribution: ESRI_IMAGERY_ATTRIBUTION,
      maxZoom: 18,
      statusNote: keyOnlyNote,
      validationError: null,
    };
  }

  const check = validateCustomTileTemplate(template);
  if (!check.valid) {
    return {
      configured: false,
      fallbackActive: true,
      baseTiles: [ESRI_IMAGERY_TILE_URL],
      referenceTiles: [ESRI_BOUNDARIES_LABELS_TILE_URL],
      attribution: ESRI_IMAGERY_ATTRIBUTION,
      maxZoom: 18,
      statusNote: `${check.error ?? 'Tile URL template is incomplete.'} Showing Satellite Hybrid (Imagery + Labels) in the meantime.`,
      validationError: check.error,
    };
  }

  const needsKey = template.includes('{key}') || template.includes('{apiKey}');
  if (needsKey && !apiKey) {
    return {
      configured: false,
      fallbackActive: true,
      baseTiles: [ESRI_IMAGERY_TILE_URL],
      referenceTiles: [ESRI_BOUNDARIES_LABELS_TILE_URL],
      attribution: ESRI_IMAGERY_ATTRIBUTION,
      maxZoom: 18,
      statusNote:
        'Your Google Hybrid tile URL expects an API key ({key}). Enter your Google Maps API key to activate it; showing Satellite Hybrid (Imagery + Labels) until then.',
      validationError: 'API key is required for the {key} placeholder in your tile URL template.',
    };
  }

  let resolvedUrl = template;
  if (needsKey) {
    const encodedKey = encodeURIComponent(apiKey);
    resolvedUrl = resolvedUrl.replaceAll('{key}', encodedKey).replaceAll('{apiKey}', encodedKey);
  } else if (apiKey && !/[?&]key=/i.test(resolvedUrl)) {
    resolvedUrl = `${resolvedUrl}${resolvedUrl.includes('?') ? '&' : '?'}key=${encodeURIComponent(apiKey)}`;
  }

  const isGoogleHost = /google(?:apis)?\.com/i.test(resolvedUrl);
  return {
    configured: true,
    fallbackActive: false,
    baseTiles: [resolvedUrl],
    attribution: isGoogleHost ? 'Google Maps' : 'Custom Hybrid Tile Service',
    maxZoom: 19,
    statusNote: isGoogleHost
      ? 'Using your configured Google Hybrid tile service.'
      : 'Using your configured custom hybrid tile service.',
    validationError: null,
  };
}

export function loadGoogleHybridConfig(storage?: Pick<Storage, 'getItem'> | null): GoogleHybridConfig {
  const hostCfg =
    typeof globalThis !== 'undefined'
      ? (globalThis as { __vproMapConfig?: { googleHybrid?: GoogleHybridConfig } }).__vproMapConfig?.googleHybrid
      : undefined;
  const store =
    storage !== undefined ? storage : typeof window !== 'undefined' && window.localStorage ? window.localStorage : null;
  if (store) {
    try {
      const raw = store.getItem(GOOGLE_HYBRID_STORAGE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw) as Partial<GoogleHybridConfig>;
        return {
          tileUrlTemplate: typeof parsed.tileUrlTemplate === 'string' ? parsed.tileUrlTemplate : '',
          apiKey: typeof parsed.apiKey === 'string' ? parsed.apiKey : '',
        };
      }
    } catch {
      // Ignore storage read errors in restricted WebViews
    }
  }
  return {
    tileUrlTemplate: typeof hostCfg?.tileUrlTemplate === 'string' ? hostCfg.tileUrlTemplate : '',
    apiKey: typeof hostCfg?.apiKey === 'string' ? hostCfg.apiKey : '',
  };
}

export function saveGoogleHybridConfig(
  config: GoogleHybridConfig,
  storage?: Pick<Storage, 'setItem' | 'removeItem'> | null
): void {
  const store =
    storage !== undefined ? storage : typeof window !== 'undefined' && window.localStorage ? window.localStorage : null;
  if (!store) return;
  const normalized: GoogleHybridConfig = {
    tileUrlTemplate: (config.tileUrlTemplate ?? '').trim(),
    apiKey: (config.apiKey ?? '').trim(),
  };
  try {
    if (!normalized.tileUrlTemplate && !normalized.apiKey) {
      store.removeItem(GOOGLE_HYBRID_STORAGE_KEY);
    } else {
      store.setItem(GOOGLE_HYBRID_STORAGE_KEY, JSON.stringify(normalized));
    }
  } catch {
    // Ignore storage quota or privacy-mode errors
  }
}

export const DEFAULT_BC_WMS_LAYER: BCOpenMapsWMSLayerId = 'bc-parks';

export const BC_OPENMAPS_WMS_OPTIONS: readonly BCOpenMapsWMSOption[] = [
  {
    id: 'bc-parks',
    label: 'BC Parks & Protected Areas',
    tileUrl:
      '/maps/bc-proxy/wms/ows?layers=pub%3AWHSE_TANTALIS.TA_PARK_ECORES_PA_SVW&bbox={bbox-epsg-3857}&width=256&height=256',
    attribution: 'BC Data Catalogue OpenMaps WMS (DataBC)',
  },
  {
    id: 'bc-painted-relief',
    label: 'BC 50m Painted Relief',
    tileUrl:
      '/maps/bc-proxy/wms/imagex?layers=hillshade_bc_bc_xc50m_bcalb_painted_relief&bbox={bbox-epsg-3857}&width=256&height=256',
    attribution: 'BC Data Catalogue OpenMaps WMS (GeoBC)',
  },
  {
    id: 'bc-ortho-10m',
    label: 'BC 10m Colour Mosaic',
    tileUrl:
      '/maps/bc-proxy/wms/imagex?layers=bc_bc_bc_xc10m_bcalb_20070115&bbox={bbox-epsg-3857}&width=256&height=256',
    attribution: 'BC Data Catalogue OpenMaps WMS (GeoBC)',
  },
  {
    id: 'bc-hillshade-bw',
    label: 'BC Hillshade Relief',
    tileUrl:
      '/maps/bc-proxy/wms/imagex?layers=hillshade_bc_bcalb_hillshade_bw_315&bbox={bbox-epsg-3857}&width=256&height=256',
    attribution: 'BC Data Catalogue OpenMaps WMS (GeoBC)',
  },
];

export const INITIAL_LAYER_OPACITY: MapLayerOpacity = {
  bgc: 0.5,
  admin: 0.85,
  wms: 0.72,
};

export const INITIAL_LAYER_VISIBILITY: MapLayerVisibility = {
  bgcFill: true,
  bgcLabels: true,
  ecosections: false,
  nrDistricts: false,
  forestRegions: false,
  hillshade3D: false,
  bcOpenMapsWMS: false,
  discrepancyVectors: true,
};

export function getMapBasemapOption(id?: MapBasemapId | null): MapBasemapOption {
  return MAP_BASEMAP_OPTIONS.find((opt) => opt.id === id) ?? MAP_BASEMAP_OPTIONS[0];
}

export function getBCOpenMapsWMSOption(id?: BCOpenMapsWMSLayerId | null): BCOpenMapsWMSOption {
  return BC_OPENMAPS_WMS_OPTIONS.find((opt) => opt.id === id) ?? BC_OPENMAPS_WMS_OPTIONS[0];
}

export function resolveActiveBasemap(
  basemap?: MapBasemapId | null,
  googleHybrid?: GoogleHybridConfig | null
): MapBasemapOption & { googleHybridResolution?: ResolvedGoogleHybridBasemap } {
  const baseOpt = getMapBasemapOption(basemap);
  if (baseOpt.id !== 'google-hybrid') {
    return baseOpt;
  }
  const resolved = resolveGoogleHybridBasemap(googleHybrid);
  return {
    ...baseOpt,
    baseTiles: resolved.baseTiles,
    referenceTiles: resolved.referenceTiles,
    attribution: resolved.attribution,
    maxZoom: resolved.maxZoom,
    googleHybridResolution: resolved,
  };
}

export function clampLayerOpacity(value: number | undefined, fallback: number): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return fallback;
  return Math.max(0, Math.min(1, Math.round(value * 100) / 100));
}

export function computeBgcOutlineOpacity(bgcOpacity: number): number {
  if (bgcOpacity <= 0) return 0;
  return Math.min(1, Math.round(Math.min(1, bgcOpacity * 1.15) * 100) / 100);
}

export function computeForestRegionFillOpacity(adminOpacity: number): number {
  if (adminOpacity <= 0) return 0;
  return Math.min(1, Math.round(adminOpacity * 0.28 * 100) / 100);
}

export interface MapPaintHost {
  getLayer(id: string): unknown;
  setPaintProperty(layerId: string, name: string, value: unknown): unknown;
}

export function applyMapLayerOpacity(
  mapInstance: MapPaintHost | null | undefined,
  opacity: Partial<MapLayerOpacity> | null | undefined
): string[] {
  if (!mapInstance) return [];
  const bgc = clampLayerOpacity(opacity?.bgc, INITIAL_LAYER_OPACITY.bgc);
  const bgcOutline = computeBgcOutlineOpacity(bgc);
  const admin = clampLayerOpacity(opacity?.admin, INITIAL_LAYER_OPACITY.admin);
  const forestRegionFill = computeForestRegionFillOpacity(admin);
  const wms = clampLayerOpacity(opacity?.wms, INITIAL_LAYER_OPACITY.wms);
  const updates: Array<[string, string, number]> = [
    ['bgc-zones-fill', 'fill-opacity', bgc],
    ['bgc-subzone-outline', 'line-opacity', bgcOutline],
    ['ecosections-outline', 'line-opacity', admin],
    ['nr-districts-outline', 'line-opacity', admin],
    ['forest-regions-fill', 'fill-opacity', forestRegionFill],
    ['forest-regions-outline', 'line-opacity', admin],
    ['bc-openmaps-wms-layer', 'raster-opacity', wms],
  ];
  const applied: string[] = [];
  for (const [layerId, prop, val] of updates) {
    if (mapInstance.getLayer(layerId)) {
      mapInstance.setPaintProperty(layerId, prop, val);
      applied.push(layerId);
    }
  }
  return applied;
}
