import type { ExpressionSpecification, LayerSpecification, SourceSpecification, StyleSpecification } from 'maplibre-gl';
import type { PMTilesManifest } from '../../bindings/github.com/boostao/vpro/app';
import type { BECMasterBoundingBox, BECMasterMapPoint } from './webBECMasterTypes';

// Official BC Ministry of Forests BEC v13 Zone thematic palette
const WEB_BEC_ZONE_PALETTE: Readonly<Record<string, string>> = Object.freeze({
  CDF: '#a3cc51',
  CWH: '#20854e',
  MH: '#5c4d99',
  CMA: '#b8c4d0',
  IMA: '#c9d4df',
  BAFA: '#9eb0c2',
  ESSF: '#7a5299',
  ICH: '#2d9a8c',
  SBS: '#3b82b6',
  SBPS: '#6aaed6',
  MS: '#9e7bb5',
  IDF: '#d99b26',
  PP: '#e07b39',
  BG: '#c94a38',
  BWBS: '#4a90a4',
  SWB: '#6d8fa6',
});

const WEB_BEC_ZONE_NAMES: Readonly<Record<string, string>> = Object.freeze({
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

const WEB_BEC_ZONES_4 = ['BAFA', 'BWBS', 'ESSF', 'SBPS'] as const;
const WEB_BEC_ZONES_3 = ['CDF', 'CMA', 'CWH', 'ICH', 'IDF', 'IMA', 'SBS', 'SWB'] as const;
const WEB_BEC_ZONES_2 = ['BG', 'MH', 'MS', 'PP'] as const;

export const WEB_LIVE_BGC_TILE_URL = 'https://tileserver.thebeczone.ca/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf';

export const WEB_LIVE_BGC_VECTOR_LAYER = 'BC_BGC_v13_26';

export const WEB_BC_TILE_BOUNDS: [number, number, number, number] = [-139.061302, 48.296809, -114.054151, 60.001928];

export interface WebBGCFeatureSummary {
  bgcUnit: string;
  zone: string;
  subZone: string;
  zoneName: string;
}

function parseWebBECZoneFromBGC(raw: string): { zone: string; subZone: string; bgcUnit: string } {
  const compact = raw.replace(/\s+/g, '');
  if (!compact) return { zone: '', subZone: '', bgcUnit: '' };
  const upper = compact.toUpperCase();
  for (const prefix of WEB_BEC_ZONES_4) {
    if (upper.startsWith(prefix)) {
      const subZone = compact.slice(4);
      return { zone: prefix, subZone, bgcUnit: `${prefix}${subZone}` };
    }
  }
  for (const prefix of WEB_BEC_ZONES_3) {
    if (upper.startsWith(prefix)) {
      const subZone = compact.slice(3);
      return { zone: prefix, subZone, bgcUnit: `${prefix}${subZone}` };
    }
  }
  for (const prefix of WEB_BEC_ZONES_2) {
    if (upper.startsWith(prefix)) {
      const subZone = compact.slice(2);
      return { zone: prefix, subZone, bgcUnit: `${prefix}${subZone}` };
    }
  }
  return { zone: '', subZone: '', bgcUnit: compact };
}

export function extractWebBGCFeatureSummary(
  props: Record<string, unknown> | null | undefined
): WebBGCFeatureSummary | null {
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
  const parsed = parseWebBECZoneFromBGC(sourceCode);
  const zone = rawZone || parsed.zone;
  const subZone = rawSubZone || parsed.subZone;
  const bgcUnit = rawBgc || rawMapLabel || parsed.bgcUnit || (zone ? `${zone}${subZone}` : '');
  const zoneName = rawZoneName || (zone ? (WEB_BEC_ZONE_NAMES[zone] ?? '') : '');
  return { bgcUnit, zone, subZone, zoneName };
}

function resolveWebPMTilesArchiveUrl(archiveName: string, pmtilesBaseUrl?: string): string {
  const cleanArchive = archiveName.replace(/^\/+/, '');
  const trimmedBase = (pmtilesBaseUrl ?? '').trim().replace(/\/+$/, '');
  if (!trimmedBase) {
    return `pmtiles:///pmtiles/${cleanArchive}`;
  }
  if (/^pmtiles:\/\//i.test(trimmedBase)) {
    return `${trimmedBase}/${cleanArchive}`;
  }
  if (/^https?:\/\//i.test(trimmedBase)) {
    return `pmtiles://${trimmedBase}/${cleanArchive}`;
  }
  const rooted = trimmedBase.startsWith('/') ? trimmedBase : `/${trimmedBase}`;
  return `pmtiles://${rooted}/${cleanArchive}`;
}

export type WebMapBasemapId = 'esri-hybrid' | 'satellite' | 'bc-gov-topo' | 'osm' | 'offline-neutral';

export interface WebMapBasemapOption {
  id: WebMapBasemapId;
  label: string;
  online: boolean;
  darkTheme: boolean;
  attribution: string;
  baseTiles?: string[];
  referenceTiles?: string[];
  maxZoom?: number;
}

export const DEFAULT_WEB_MAP_BASEMAP: WebMapBasemapId = 'esri-hybrid';

export const WEB_MAP_BASEMAPS: readonly WebMapBasemapOption[] = Object.freeze([
  Object.freeze({
    id: 'esri-hybrid',
    label: 'Esri Hybrid',
    online: true,
    darkTheme: true,
    attribution: 'Esri, Maxar, Earthstar Geographics, GIS User Community',
    baseTiles: ['https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}'],
    referenceTiles: [
      'https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}',
    ],
    maxZoom: 18,
  }),
  Object.freeze({
    id: 'satellite',
    label: 'Satellite',
    online: true,
    darkTheme: true,
    attribution: 'Esri, Maxar, Earthstar Geographics, GIS User Community',
    baseTiles: ['https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}'],
    maxZoom: 18,
  }),
  Object.freeze({
    id: 'bc-gov-topo',
    label: 'BC Gov Topo',
    online: true,
    darkTheme: false,
    attribution: 'Government of British Columbia, DataBC',
    baseTiles: ['/maps/bc-proxy/basemap/{z}/{y}/{x}'],
    maxZoom: 17,
  }),
  Object.freeze({
    id: 'osm',
    label: 'OpenStreetMap',
    online: true,
    darkTheme: false,
    attribution: 'OpenStreetMap contributors',
    baseTiles: ['https://tile.openstreetmap.org/{z}/{x}/{y}.png'],
    maxZoom: 19,
  }),
  Object.freeze({
    id: 'offline-neutral',
    label: 'Offline Neutral',
    online: false,
    darkTheme: false,
    attribution: 'BC Ministry of Forests BEC v13',
  }),
]);

function getWebMapBasemap(id?: WebMapBasemapId | null): WebMapBasemapOption {
  return WEB_MAP_BASEMAPS.find((b) => b.id === id) ?? WEB_MAP_BASEMAPS[0];
}

export function buildBECZoneFillMatch(): ExpressionSpecification {
  const stops: string[] = [];
  for (const [zone, hex] of Object.entries(WEB_BEC_ZONE_PALETTE)) {
    stops.push(zone, hex);
  }
  const zoneProp = ['to-string', ['coalesce', ['get', 'ZONE'], '']];
  const bgcProp = ['to-string', ['coalesce', ['get', 'BGC'], '']];
  const derivedZone = [
    'case',
    ['!=', zoneProp, ''],
    zoneProp,
    [
      'match',
      ['slice', bgcProp, 0, 4],
      [...WEB_BEC_ZONES_4],
      ['slice', bgcProp, 0, 4],
      [
        'match',
        ['slice', bgcProp, 0, 3],
        [...WEB_BEC_ZONES_3],
        ['slice', bgcProp, 0, 3],
        ['match', ['slice', bgcProp, 0, 2], [...WEB_BEC_ZONES_2], ['slice', bgcProp, 0, 2], ''],
      ],
    ],
  ];
  return ['match', derivedZone, ...stops, '#64748b'] as unknown as ExpressionSpecification;
}

export function buildPlotsGeoJSON(points: readonly BECMasterMapPoint[]): GeoJSON.FeatureCollection<GeoJSON.Point> {
  return {
    type: 'FeatureCollection',
    features: points
      .filter((pt) => Number.isFinite(pt.lon) && Number.isFinite(pt.lat))
      .map((pt) => ({
        type: 'Feature',
        geometry: {
          type: 'Point',
          coordinates: [pt.lon, pt.lat],
        },
        properties: {
          plotNumber: pt.plotNumber,
          zone: pt.zone,
          subZone: pt.subZone,
          siteSeries: pt.siteSeries,
          projectId: pt.projectId,
          region: pt.region,
        },
      })),
  };
}

export function buildBBoxGeoJSON(bbox: BECMasterBoundingBox | null): GeoJSON.FeatureCollection<GeoJSON.Polygon> {
  if (!bbox) {
    return { type: 'FeatureCollection', features: [] };
  }
  const { nwLat, nwLon, seLat, seLon } = bbox;
  return {
    type: 'FeatureCollection',
    features: [
      {
        type: 'Feature',
        geometry: {
          type: 'Polygon',
          coordinates: [
            [
              [nwLon, nwLat],
              [seLon, nwLat],
              [seLon, seLat],
              [nwLon, seLat],
              [nwLon, nwLat],
            ],
          ],
        },
        properties: {},
      },
    ],
  };
}

export const BC_DEFAULT_BOUNDS: [[number, number], [number, number]] = [
  [-139.06, 48.3],
  [-114.03, 60.0],
];

export function computePointsBounds(points: readonly BECMasterMapPoint[]): [[number, number], [number, number]] | null {
  let minLon = Infinity;
  let maxLon = -Infinity;
  let minLat = Infinity;
  let maxLat = -Infinity;
  let valid = 0;

  for (const pt of points) {
    if (!Number.isFinite(pt.lon) || !Number.isFinite(pt.lat)) continue;
    if (pt.lat < 40 || pt.lat > 75 || pt.lon < -160 || pt.lon > -100) continue;
    if (pt.lon < minLon) minLon = pt.lon;
    if (pt.lon > maxLon) maxLon = pt.lon;
    if (pt.lat < minLat) minLat = pt.lat;
    if (pt.lat > maxLat) maxLat = pt.lat;
    valid += 1;
  }

  if (valid === 0) return null;
  if (Math.abs(maxLon - minLon) < 0.01 && Math.abs(maxLat - minLat) < 0.01) {
    return [
      [minLon - 0.15, minLat - 0.1],
      [maxLon + 0.15, maxLat + 0.1],
    ];
  }
  return [
    [minLon, minLat],
    [maxLon, maxLat],
  ];
}

export function buildWebExplorerMapStyle(opts: {
  basemap: WebMapBasemapId;
  showBgcOverlay: boolean;
  bgcOpacity?: number;
  pmtilesBaseUrl?: string;
  manifest?: PMTilesManifest | null;
  forceNoPmtiles?: boolean;
  preferLocalPmtiles?: boolean;
  forceLiveBgcFallback?: boolean;
  liveBgcTileUrl?: string;
}): StyleSpecification {
  const baseOpt = getWebMapBasemap(opts.basemap);
  const bgcArchive = opts.manifest?.archives?.['bc-bgc-v13.pmtiles'];
  const usePmtiles =
    !opts.forceNoPmtiles &&
    (opts.preferLocalPmtiles === true || (opts.forceLiveBgcFallback === true && bgcArchive?.available !== false));
  const useLiveBgc = !usePmtiles && !opts.forceLiveBgcFallback;
  const bgcAvailable = usePmtiles || useLiveBgc;
  const bgcMaxZoom = bgcArchive?.maxZoom && bgcArchive.maxZoom > 0 ? bgcArchive.maxZoom : 8;
  const bgcOpacity = Math.max(0, Math.min(1, opts.bgcOpacity ?? 0.38));

  const sources: Record<string, SourceSpecification> = {};

  if (baseOpt.online && baseOpt.baseTiles && baseOpt.baseTiles.length > 0) {
    sources.web_basemap_base = {
      type: 'raster',
      tiles: baseOpt.baseTiles,
      tileSize: 256,
      ...(baseOpt.maxZoom ? { maxzoom: baseOpt.maxZoom } : {}),
      attribution: baseOpt.attribution,
    };
  }
  if (baseOpt.online && baseOpt.referenceTiles && baseOpt.referenceTiles.length > 0) {
    sources.web_basemap_ref = {
      type: 'raster',
      tiles: baseOpt.referenceTiles,
      tileSize: 256,
      ...(baseOpt.maxZoom ? { maxzoom: baseOpt.maxZoom } : {}),
      attribution: baseOpt.attribution,
    };
  }

  let bgcSourceId = 'bc_bgc_live';
  let bgcSourceLayer = WEB_LIVE_BGC_VECTOR_LAYER;
  if (usePmtiles) {
    bgcSourceId = 'bc_bgc_pmtiles';
    bgcSourceLayer = 'bgc';
    sources.bc_bgc_pmtiles = {
      type: 'vector',
      url: resolveWebPMTilesArchiveUrl('bc-bgc-v13.pmtiles', opts.pmtilesBaseUrl),
      minzoom: 3,
      maxzoom: bgcMaxZoom,
      attribution: 'BC Ministry of Forests BEC v13',
    };
  } else if (useLiveBgc) {
    sources.bc_bgc_live = {
      type: 'vector',
      tiles: [opts.liveBgcTileUrl?.trim() || WEB_LIVE_BGC_TILE_URL],
      bounds: WEB_BC_TILE_BOUNDS,
      minzoom: 5,
      maxzoom: 17,
      attribution: 'BC Ministry of Forests BEC v13',
    };
  }

  const layers: LayerSpecification[] = [
    {
      id: 'web-map-bg',
      type: 'background',
      paint: {
        'background-color': baseOpt.darkTheme ? '#0f2338' : '#edf1f5',
      },
    },
  ];

  if (sources.web_basemap_base) {
    layers.push({
      id: 'web-basemap-base-layer',
      type: 'raster',
      source: 'web_basemap_base',
      paint: { 'raster-opacity': 1 },
    });
  }

  if (bgcAvailable) {
    layers.push(
      {
        id: 'bgc-zones-fill',
        type: 'fill',
        source: bgcSourceId,
        'source-layer': bgcSourceLayer,
        layout: { visibility: opts.showBgcOverlay ? 'visible' : 'none' },
        paint: {
          'fill-color': buildBECZoneFillMatch(),
          'fill-opacity': bgcOpacity,
        },
      },
      {
        id: 'bgc-subzone-outline',
        type: 'line',
        source: bgcSourceId,
        'source-layer': bgcSourceLayer,
        layout: { visibility: opts.showBgcOverlay ? 'visible' : 'none' },
        paint: {
          'line-color': baseOpt.darkTheme ? '#e2e8f0' : '#003366',
          'line-width': ['interpolate', ['linear'], ['zoom'], 4, 0.4, 9, 1.15],
          'line-opacity': Math.min(0.85, bgcOpacity + 0.25),
        },
      }
    );
  }

  if (sources.web_basemap_ref) {
    layers.push({
      id: 'web-basemap-ref-layer',
      type: 'raster',
      source: 'web_basemap_ref',
      paint: { 'raster-opacity': 0.9 },
    });
  }

  return {
    version: 8,
    name: `VPro BECMaster Explorer (${baseOpt.label})`,
    sources,
    layers,
  };
}
