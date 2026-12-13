import type { ExpressionSpecification, LayerSpecification, SourceSpecification, StyleSpecification } from 'maplibre-gl';
import type { PMTilesManifest } from '../../../bindings/github.com/boostao/vpro/app';
import {
  BC_FOREST_REGIONS,
  BC_GOV_ROADS_ATTRIBUTION,
  BC_GOV_ROADS_MAX_ZOOM,
  BC_GOV_ROADS_TILE_URL,
  INITIAL_LAYER_OPACITY,
  applyMapLayerOpacity,
  clampLayerOpacity,
  computeBgcOutlineOpacity,
  computeForestRegionFillOpacity,
  getBCOpenMapsWMSOption,
  resolveActiveBasemap,
  type BCOpenMapsWMSLayerId,
  type GoogleHybridConfig,
  type LegacyMapBasemapId,
  type MapBasemapId,
  type MapBasemapOption,
  type MapLayerOpacity,
  type MapLayerVisibility,
} from '../geospatialBasemaps';
import {
  BC_BGC_TILE_BOUNDS,
  BEC_ZONES_2,
  BEC_ZONES_3,
  BEC_ZONES_4,
  DEFAULT_LIVE_BGC_TILE_URL,
  DESKTOP_BGC_TILE_URL,
  LIVE_BGC_VECTOR_LAYER,
} from '../geospatialBgcCatalog';
import { BEC_ZONE_PALETTE } from '../geospatialWorkbench';

export { BEC_ZONE_PALETTE };

export const OFFLINE_GLYPHS_URL = '/glyphs/{fontstack}/{range}.pbf';
export const VPRO_FONT_REGULAR = 'VPro-Sans-Regular';
export const VPRO_FONT_BOLD = 'VPro-Sans-Bold';
export const BGC_OVERVIEW_HANDOFF_ZOOM = 5;
export const BGC_OVERVIEW_FALLBACK_MAX_ZOOM = 22;
export const BGC_LABELS_MIN_ZOOM = 8;
export const BGC_LABEL_TEXT_PADDING = 30;
const WEB_LIVE_BGC_MAX_ZOOM = 12;
const DESKTOP_LIVE_BGC_MAX_ZOOM = 14;
const BC_WMS_MAX_ZOOM = 15;

export const MAP_SOURCE_IDS = Object.freeze({
  graticule: 'vpro_offline_graticule',
  basemapBase: 'vpro_basemap_base',
  basemapReference: 'vpro_basemap_reference',
  bgcOverview: 'bc_bgc_overview',
  bgcLive: 'bc_bgc_live',
  bgcPmtiles: 'bc_bgc_pmtiles',
  adminPmtiles: 'bc_admin_pmtiles',
  wms: 'bc_openmaps_wms',
  bcGovRoads: 'bc_gov_roads',
});

export const MAP_LAYER_IDS = Object.freeze({
  oceanBackground: 'vpro-ocean-background',
  graticuleLines: 'vpro-offline-graticule-lines',
  basemapBase: 'vpro-basemap-base-layer',
  basemapReference: 'vpro-basemap-reference-layer',
  bgcOverviewFill: 'bgc-overview-fill',
  bgcOverviewOutline: 'bgc-overview-outline',
  bgcOverviewLabels: 'bgc-overview-labels',
  bgcZonesFill: 'bgc-zones-fill',
  bgcSubzoneOutline: 'bgc-subzone-outline',
  bgcUnitLabels: 'bgc-unit-labels',
  forestRegionsFill: 'forest-regions-fill',
  forestRegionsOutline: 'forest-regions-outline',
  ecosectionsOutline: 'ecosections-outline',
  nrDistrictsOutline: 'nr-districts-outline',
  wms: 'bc-openmaps-wms-layer',
  bcGovRoads: 'bc-gov-roads-layer',
});

export interface UnifiedMapStyleOptions {
  manifest?: PMTilesManifest | null;
  visibility: MapLayerVisibility;
  basemap?: MapBasemapId | LegacyMapBasemapId | string;
  wmsLayer?: BCOpenMapsWMSLayerId;
  opacity?: Partial<MapLayerOpacity>;
  pmtilesBaseUrl?: string;
  bgcCacheVersion?: string;
  googleHybrid?: GoogleHybridConfig | null;
  isWeb?: boolean;
  includeAdminLayers?: boolean;
  forceGraticuleFallback?: boolean;
  liveBgcUnavailable?: boolean;
  liveBgcTileUrl?: string;
  preferLocalPmtiles?: boolean;
  glyphsUrl?: string;
}

export interface MapStyleHost {
  getStyle?(): { layers?: Array<{ id: string; source?: string }> } | undefined;
  getSource(id: string): unknown;
  addSource(id: string, source: SourceSpecification): unknown;
  removeSource(id: string): unknown;
  getLayer(id: string): { id?: string; source?: string } | undefined;
  addLayer(layer: LayerSpecification, beforeId?: string): unknown;
  removeLayer(id: string): unknown;
  setLayoutProperty(layerId: string, name: string, value: unknown): unknown;
  setPaintProperty(layerId: string, name: string, value: unknown): unknown;
  setLayerZoomRange?(layerId: string, minzoom: number, maxzoom: number): unknown;
}

interface MapAdminStyleConfig {
  pmtilesBaseUrl?: string;
  adminMaxZoom: number;
  includeAdminLayers: boolean;
  darkSurface: boolean;
  isWeb?: boolean;
  cacheVersion?: string;
}

export interface RegisterMapStyleAdminConfigInput extends Partial<MapAdminStyleConfig> {
  manifest?: PMTilesManifest | null;
  bgcCacheVersion?: string;
}

const activeWmsUrlByMap = new WeakMap<object, string>();
const adminConfigByMap = new WeakMap<object, MapAdminStyleConfig>();

function resolveIsWebFlag(isWebOverride?: boolean): boolean {
  return typeof isWebOverride === 'boolean'
    ? isWebOverride
    : typeof __VPRO_WEB_READONLY__ !== 'undefined' && __VPRO_WEB_READONLY__ === true;
}

function resolveArchiveCacheVersion(
  archiveName: string,
  manifest?: PMTilesManifest | null,
  explicitVersion?: string,
  allowManifestSizeToken = false
): string | undefined {
  const archive = manifest?.archives?.[archiveName];
  if (archive?.source === 'embedded-overview') return undefined;
  const explicit = (explicitVersion ?? '').trim();
  if (explicit) return explicit;
  const match = typeof archive?.url === 'string' ? archive.url.match(/[?&]v=([^&#]+)/) : null;
  if (match?.[1]) {
    try {
      return decodeURIComponent(match[1]).trim() || undefined;
    } catch {
      return match[1].trim() || undefined;
    }
  }
  return allowManifestSizeToken && archive?.available && archive.sizeBytes > 0
    ? `z${archive.maxZoom || 0}-${archive.sizeBytes}`
    : undefined;
}

export function registerMapStyleAdminConfig(
  map: object | null | undefined,
  config: RegisterMapStyleAdminConfigInput
): void {
  if (!map || typeof map !== 'object') return;
  const prev = adminConfigByMap.get(map);
  const adminArchive = config.manifest?.archives?.['bc-admin-ecosections-districts.pmtiles'];
  const manifestMaxZoom = adminArchive?.maxZoom && adminArchive.maxZoom > 0 ? adminArchive.maxZoom : undefined;
  const cacheVersion =
    'cacheVersion' in config
      ? config.cacheVersion
      : 'manifest' in config || 'bgcCacheVersion' in config
        ? resolveArchiveCacheVersion(
            'bc-admin-ecosections-districts.pmtiles',
            config.manifest,
            config.bgcCacheVersion,
            true
          )
        : prev?.cacheVersion;
  adminConfigByMap.set(map, {
    pmtilesBaseUrl: 'pmtilesBaseUrl' in config ? config.pmtilesBaseUrl : prev?.pmtilesBaseUrl,
    adminMaxZoom: config.adminMaxZoom ?? manifestMaxZoom ?? prev?.adminMaxZoom ?? 6,
    includeAdminLayers: config.includeAdminLayers ?? prev?.includeAdminLayers ?? true,
    darkSurface: config.darkSurface ?? prev?.darkSurface ?? false,
    isWeb: typeof config.isWeb === 'boolean' ? config.isWeb : prev?.isWeb,
    cacheVersion,
  });
}

const BGC_POLYGON_BEFORE_CANDIDATES: readonly string[] = [
  MAP_LAYER_IDS.forestRegionsFill,
  MAP_LAYER_IDS.forestRegionsOutline,
  MAP_LAYER_IDS.ecosectionsOutline,
  MAP_LAYER_IDS.nrDistrictsOutline,
  MAP_LAYER_IDS.wms,
  MAP_LAYER_IDS.bcGovRoads,
  MAP_LAYER_IDS.basemapReference,
  MAP_LAYER_IDS.bgcOverviewLabels,
  MAP_LAYER_IDS.bgcUnitLabels,
  'vpro-utm-vectors-line',
  'vpro-plots-points',
];

const BGC_LABELS_BEFORE_CANDIDATES: readonly string[] = [
  'vpro-utm-vectors-line',
  'vpro-utm-derived-pins',
  'vpro-plots-points',
  'vpro-plots-clusters',
];

const BASEMAP_BASE_BEFORE_CANDIDATES: readonly string[] = [
  MAP_LAYER_IDS.bgcOverviewFill,
  MAP_LAYER_IDS.bgcZonesFill,
  MAP_LAYER_IDS.forestRegionsFill,
  MAP_LAYER_IDS.wms,
  MAP_LAYER_IDS.bcGovRoads,
  MAP_LAYER_IDS.basemapReference,
  MAP_LAYER_IDS.bgcOverviewLabels,
  MAP_LAYER_IDS.bgcUnitLabels,
  'vpro-utm-vectors-line',
  'vpro-plots-points',
];

const OVERLAY_BEFORE_REFERENCE_CANDIDATES: readonly string[] = [
  MAP_LAYER_IDS.basemapReference,
  MAP_LAYER_IDS.bgcOverviewLabels,
  MAP_LAYER_IDS.bgcUnitLabels,
  'vpro-utm-vectors-line',
  'vpro-plots-points',
];

const REFERENCE_BEFORE_LABELS_CANDIDATES: readonly string[] = [
  MAP_LAYER_IDS.bgcOverviewLabels,
  MAP_LAYER_IDS.bgcUnitLabels,
  'vpro-utm-vectors-line',
  'vpro-plots-points',
];

export function buildBECZoneMatchExpression(fallbackColor = '#474543'): ExpressionSpecification {
  const stops: string[] = [];
  for (const [zone, hex] of Object.entries(BEC_ZONE_PALETTE)) stops.push(zone, hex);
  const zoneProp = ['to-string', ['coalesce', ['get', 'ZONE'], '']];
  const bgcProp = ['to-string', ['coalesce', ['get', 'BGC'], ['get', 'MAP_LABEL'], ['get', 'BGC_LABEL'], '']];
  const derivedZone = [
    'case',
    ['!=', zoneProp, ''],
    zoneProp,
    [
      'match',
      ['slice', bgcProp, 0, 4],
      [...BEC_ZONES_4],
      ['slice', bgcProp, 0, 4],
      [
        'match',
        ['slice', bgcProp, 0, 3],
        [...BEC_ZONES_3],
        ['slice', bgcProp, 0, 3],
        ['match', ['slice', bgcProp, 0, 2], [...BEC_ZONES_2], ['slice', bgcProp, 0, 2], ''],
      ],
    ],
  ];
  return ['match', derivedZone, ...stops, fallbackColor] as unknown as ExpressionSpecification;
}

export function buildForestRegionMatchExpression(): ExpressionSpecification {
  const stops: string[] = [];
  for (const reg of BC_FOREST_REGIONS) stops.push(reg.code, reg.color);
  return ['match', ['get', 'REGION_ORG_UNIT'], ...stops, '#1A5A96'] as unknown as ExpressionSpecification;
}

export function buildOfflineGraticuleGeoJSON(): GeoJSON.FeatureCollection<GeoJSON.LineString> {
  const features: Array<GeoJSON.Feature<GeoJSON.LineString, { label: string }>> = [];
  for (let lon = -140; lon <= -110; lon += 5) {
    features.push({
      type: 'Feature',
      properties: { label: `${Math.abs(lon)}W` },
      geometry: {
        type: 'LineString',
        coordinates: [
          [lon, 45],
          [lon, 65],
        ],
      },
    });
  }
  for (let lat = 48; lat <= 62; lat += 2) {
    features.push({
      type: 'Feature',
      properties: { label: `${lat}N` },
      geometry: {
        type: 'LineString',
        coordinates: [
          [-142, lat],
          [-110, lat],
        ],
      },
    });
  }
  return { type: 'FeatureCollection', features };
}

export function isSameOriginPMTilesBaseUrl(pmtilesBaseUrl?: string): boolean {
  const trimmedBase = (pmtilesBaseUrl ?? '').trim();
  if (!trimmedBase) return true;
  return !/^(?:pmtiles:\/\/|https?:\/\/)/i.test(trimmedBase);
}

export function resolvePMTilesTileUrlTemplate(
  archiveName: string,
  pmtilesBaseUrl?: string,
  cacheVersion?: string,
  isWebOverride?: boolean
): string {
  const cleanArchive = archiveName.replace(/^\/+/, '').replace(/\.pmtiles$/i, '');
  const trimmedBase = (pmtilesBaseUrl ?? '').trim().replace(/\/+$/, '');
  const trimmedVer = (cacheVersion ?? '').trim();
  const suffix = trimmedVer ? `?v=${encodeURIComponent(trimmedVer)}` : '';
  const isWeb = resolveIsWebFlag(isWebOverride);
  const base = !trimmedBase
    ? isWeb
      ? '/pmtiles'
      : '/maps'
    : trimmedBase.startsWith('/')
      ? trimmedBase
      : `/${trimmedBase}`;
  return `${base}/${cleanArchive}/{z}/{x}/{y}.pbf${suffix}`;
}

function buildPMTilesVectorSourceSpec(params: {
  archiveName: string;
  minzoom: number;
  maxzoom: number;
  attribution: string;
  pmtilesBaseUrl?: string;
  cacheVersion?: string;
  isWeb?: boolean;
}): SourceSpecification {
  if (isSameOriginPMTilesBaseUrl(params.pmtilesBaseUrl)) {
    return {
      type: 'vector',
      tiles: [
        resolvePMTilesTileUrlTemplate(params.archiveName, params.pmtilesBaseUrl, params.cacheVersion, params.isWeb),
      ],
      bounds: BC_BGC_TILE_BOUNDS,
      minzoom: params.minzoom,
      maxzoom: params.maxzoom,
      attribution: params.attribution,
    };
  }
  return {
    type: 'vector',
    url: resolvePMTilesArchiveUrl(params.archiveName, params.pmtilesBaseUrl, params.cacheVersion, params.isWeb),
    minzoom: params.minzoom,
    maxzoom: params.maxzoom,
    attribution: params.attribution,
  };
}

export function resolvePMTilesArchiveUrl(
  archiveName: string,
  pmtilesBaseUrl?: string,
  cacheVersion?: string,
  isWebOverride?: boolean
): string {
  const cleanArchive = archiveName.replace(/^\/+/, '');
  const trimmedBase = (pmtilesBaseUrl ?? '').trim().replace(/\/+$/, '');
  const trimmedVer = (cacheVersion ?? '').trim();
  const suffix = trimmedVer ? `?v=${encodeURIComponent(trimmedVer)}` : '';
  if (!trimmedBase) {
    const isWeb = resolveIsWebFlag(isWebOverride);
    return `pmtiles://${isWeb ? '/pmtiles' : '/maps'}/${cleanArchive}${suffix}`;
  }
  if (/^pmtiles:\/\//i.test(trimmedBase)) return `${trimmedBase}/${cleanArchive}${suffix}`;
  if (/^https?:\/\//i.test(trimmedBase)) return `pmtiles://${trimmedBase}/${cleanArchive}${suffix}`;
  const rooted = trimmedBase.startsWith('/') ? trimmedBase : `/${trimmedBase}`;
  return `pmtiles://${rooted}/${cleanArchive}${suffix}`;
}

function makeRasterSource(
  tiles: string[],
  attribution: string,
  maxZoom?: number,
  tileSize = 256,
  bounds?: [number, number, number, number]
): SourceSpecification {
  return {
    type: 'raster',
    tiles,
    tileSize,
    ...(maxZoom ? { maxzoom: maxZoom } : {}),
    ...(bounds ? { bounds } : {}),
    attribution,
  };
}

function makeRasterLayer(id: string, source: string, opacity: number, visible = true): LayerSpecification {
  return {
    id,
    type: 'raster',
    source,
    layout: { visibility: visible ? 'visible' : 'none' },
    paint: { 'raster-opacity': opacity, 'raster-fade-duration': 0 },
  };
}

function makeBgcPolygonPair(params: {
  fillId: string;
  outlineId: string;
  source: string;
  sourceLayer: string;
  visible: boolean;
  fillOpacity: number;
  outlineOpacity: number;
  outlineColor: string;
  lineWidthExpr: ExpressionSpecification;
  minzoom?: number;
  maxzoom?: number;
}): [LayerSpecification, LayerSpecification] {
  const vis = params.visible ? 'visible' : 'none';
  const zoomBounds = {
    ...(params.minzoom !== undefined ? { minzoom: params.minzoom } : {}),
    ...(params.maxzoom !== undefined ? { maxzoom: params.maxzoom } : {}),
  };
  return [
    {
      id: params.fillId,
      type: 'fill',
      source: params.source,
      'source-layer': params.sourceLayer,
      ...zoomBounds,
      layout: { visibility: vis },
      paint: { 'fill-color': buildBECZoneMatchExpression(), 'fill-opacity': params.fillOpacity },
    },
    {
      id: params.outlineId,
      type: 'line',
      source: params.source,
      'source-layer': params.sourceLayer,
      ...zoomBounds,
      layout: { visibility: vis },
      paint: {
        'line-color': params.outlineColor,
        'line-width': params.lineWidthExpr,
        'line-opacity': params.outlineOpacity,
      },
    },
  ];
}

function makeBgcSymbolLayer(params: {
  id: string;
  source: string;
  sourceLayer: string;
  visible: boolean;
  darkSurface: boolean;
  minzoom: number;
  maxzoom?: number;
  includeZoneFallback: boolean;
}): LayerSpecification {
  const textFields: unknown[] = ['coalesce', ['get', 'BGC'], ['get', 'MAP_LABEL'], ['get', 'BGC_LABEL']];
  if (params.includeZoneFallback) textFields.push(['get', 'ZONE']);
  textFields.push('');
  return {
    id: params.id,
    type: 'symbol',
    source: params.source,
    'source-layer': params.sourceLayer,
    minzoom: params.minzoom,
    ...(params.maxzoom !== undefined ? { maxzoom: params.maxzoom } : {}),
    layout: {
      visibility: params.visible ? 'visible' : 'none',
      'text-field': textFields as unknown as ExpressionSpecification,
      'text-font': [VPRO_FONT_BOLD],
      'text-size': ['interpolate', ['linear'], ['zoom'], 8, 11, 10, 12.5, 13, 13.5],
      'text-letter-spacing': 0.03,
      'text-max-width': 8,
      'text-allow-overlap': false,
      'text-ignore-placement': false,
      'text-optional': true,
      'text-padding': BGC_LABEL_TEXT_PADDING,
      'symbol-avoid-edges': true,
      'symbol-placement': 'point',
    },
    paint: {
      'text-color': params.darkSurface ? '#FFFFFF' : '#002244',
      'text-halo-color': params.darkSurface ? 'rgba(0, 22, 48, 0.88)' : 'rgba(255, 255, 255, 0.92)',
      'text-halo-width': 1.6,
      'text-halo-blur': 0.4,
    },
  };
}

const ADMIN_LAYER_IDS = [
  MAP_LAYER_IDS.forestRegionsFill,
  MAP_LAYER_IDS.forestRegionsOutline,
  MAP_LAYER_IDS.ecosectionsOutline,
  MAP_LAYER_IDS.nrDistrictsOutline,
] as const;

const BGC_LAYER_IDS = [
  MAP_LAYER_IDS.bgcOverviewFill,
  MAP_LAYER_IDS.bgcOverviewOutline,
  MAP_LAYER_IDS.bgcOverviewLabels,
  MAP_LAYER_IDS.bgcZonesFill,
  MAP_LAYER_IDS.bgcSubzoneOutline,
  MAP_LAYER_IDS.bgcUnitLabels,
] as const;

const BGC_SOURCE_IDS = [MAP_SOURCE_IDS.bgcOverview, MAP_SOURCE_IDS.bgcLive, MAP_SOURCE_IDS.bgcPmtiles] as const;

function makeAdminSourceSpec(cfg: {
  pmtilesBaseUrl?: string;
  adminMaxZoom?: number;
  cacheVersion?: string;
  isWeb: boolean;
}): SourceSpecification {
  return buildPMTilesVectorSourceSpec({
    archiveName: 'bc-admin-ecosections-districts.pmtiles',
    minzoom: 3,
    maxzoom: cfg.adminMaxZoom && cfg.adminMaxZoom > 0 ? cfg.adminMaxZoom : 6,
    attribution: 'GeoBC Ecosections, Forest Regions & NR Districts',
    pmtilesBaseUrl: cfg.pmtilesBaseUrl,
    cacheVersion: cfg.cacheVersion,
    isWeb: cfg.isWeb,
  });
}

function makeAdminLayers(
  visibility: Pick<MapLayerVisibility, 'forestRegions' | 'ecosections' | 'nrDistricts'>,
  darkSurface: boolean,
  adminOpacity: number
): LayerSpecification[] {
  const src = MAP_SOURCE_IDS.adminPmtiles;
  const frVis = visibility.forestRegions ? 'visible' : 'none';
  return [
    {
      id: MAP_LAYER_IDS.forestRegionsFill,
      type: 'fill',
      source: src,
      'source-layer': 'nr_districts',
      layout: { visibility: frVis },
      paint: {
        'fill-color': buildForestRegionMatchExpression(),
        'fill-opacity': computeForestRegionFillOpacity(adminOpacity),
      },
    },
    {
      id: MAP_LAYER_IDS.forestRegionsOutline,
      type: 'line',
      source: src,
      'source-layer': 'nr_districts',
      layout: { visibility: frVis },
      paint: { 'line-color': darkSurface ? '#FFFFFF' : '#1E5128', 'line-width': 2.2, 'line-opacity': adminOpacity },
    },
    {
      id: MAP_LAYER_IDS.ecosectionsOutline,
      type: 'line',
      source: src,
      'source-layer': 'ecosections',
      layout: { visibility: visibility.ecosections ? 'visible' : 'none' },
      paint: {
        'line-color': darkSurface ? '#FFFFFF' : '#1A5A96',
        'line-width': 1.4,
        'line-dasharray': [3, 2],
        'line-opacity': adminOpacity,
      },
    },
    {
      id: MAP_LAYER_IDS.nrDistrictsOutline,
      type: 'line',
      source: src,
      'source-layer': 'nr_districts',
      layout: { visibility: visibility.nrDistricts ? 'visible' : 'none' },
      paint: { 'line-color': '#FCBA19', 'line-width': 1.8, 'line-opacity': adminOpacity },
    },
  ];
}

interface BgcStackSpec {
  mode: 'full-res' | 'two-tier' | 'none';
  sources: Record<string, SourceSpecification>;
  polygonLayers: LayerSpecification[];
  labelLayers: LayerSpecification[];
  liveTileTemplate: string;
}

function buildBgcStack(
  options: UnifiedMapStyleOptions,
  isWeb: boolean,
  darkSurface: boolean,
  bgcOpacity: number
): BgcStackSpec {
  const bgcArchive = options.manifest?.archives?.['bc-bgc-v13.pmtiles'];
  const hasFullRes = Boolean(bgcArchive?.available && bgcArchive?.fullResolution);
  const useFullRes =
    !options.forceGraticuleFallback &&
    (hasFullRes || (options.preferLocalPmtiles === true && bgcArchive?.available !== false));
  const trimmedVer = (options.bgcCacheVersion ?? '').trim();
  const liveTileTemplate = isWeb
    ? options.liveBgcTileUrl?.trim() || DEFAULT_LIVE_BGC_TILE_URL
    : `${DESKTOP_BGC_TILE_URL}${trimmedVer ? `?v=${encodeURIComponent(trimmedVer)}` : ''}`;
  if (options.forceGraticuleFallback) {
    return { mode: 'none', sources: {}, polygonLayers: [], labelLayers: [], liveTileTemplate };
  }

  const fillVis = Boolean(options.visibility.bgcFill);
  const labelVis = Boolean(options.visibility.bgcLabels);
  const commonPoly = {
    fillOpacity: bgcOpacity,
    outlineOpacity: computeBgcOutlineOpacity(bgcOpacity),
    outlineColor: darkSurface ? '#D8D8D8' : '#003366',
  };

  if (useFullRes) {
    return {
      mode: 'full-res',
      liveTileTemplate,
      sources: {
        [MAP_SOURCE_IDS.bgcPmtiles]: buildPMTilesVectorSourceSpec({
          archiveName: 'bc-bgc-v13.pmtiles',
          minzoom: 3,
          maxzoom: bgcArchive?.maxZoom && bgcArchive.maxZoom > 0 ? bgcArchive.maxZoom : 10,
          attribution: 'BC Ministry of Forests BEC v13',
          pmtilesBaseUrl: options.pmtilesBaseUrl,
          cacheVersion: resolveArchiveCacheVersion('bc-bgc-v13.pmtiles', options.manifest, options.bgcCacheVersion),
          isWeb,
        }),
      },
      polygonLayers: makeBgcPolygonPair({
        ...commonPoly,
        fillId: MAP_LAYER_IDS.bgcZonesFill,
        outlineId: MAP_LAYER_IDS.bgcSubzoneOutline,
        source: MAP_SOURCE_IDS.bgcPmtiles,
        sourceLayer: 'bgc',
        visible: fillVis,
        lineWidthExpr: ['interpolate', ['linear'], ['zoom'], 4, 0.35, 9, 1.1],
      }),
      labelLayers: [
        makeBgcSymbolLayer({
          id: MAP_LAYER_IDS.bgcUnitLabels,
          source: MAP_SOURCE_IDS.bgcPmtiles,
          sourceLayer: 'bgc',
          visible: labelVis,
          darkSurface,
          minzoom: BGC_LABELS_MIN_ZOOM,
          includeZoneFallback: true,
        }),
      ],
    };
  }

  const liveUnavailable = Boolean(options.liveBgcUnavailable);
  const overviewMaxZoom = liveUnavailable ? BGC_OVERVIEW_FALLBACK_MAX_ZOOM : BGC_OVERVIEW_HANDOFF_ZOOM;
  return {
    mode: 'two-tier',
    liveTileTemplate,
    sources: {
      [MAP_SOURCE_IDS.bgcOverview]: buildPMTilesVectorSourceSpec({
        archiveName: 'bc-overview.pmtiles',
        minzoom: 3,
        maxzoom: 6,
        attribution: 'BC Ministry of Forests BEC v13',
        pmtilesBaseUrl: options.pmtilesBaseUrl,
        cacheVersion: resolveArchiveCacheVersion(
          'bc-overview.pmtiles',
          options.manifest,
          options.bgcCacheVersion,
          true
        ),
        isWeb,
      }),
      [MAP_SOURCE_IDS.bgcLive]: {
        type: 'vector',
        tiles: [liveTileTemplate],
        bounds: BC_BGC_TILE_BOUNDS,
        minzoom: 5,
        maxzoom: isWeb ? WEB_LIVE_BGC_MAX_ZOOM : DESKTOP_LIVE_BGC_MAX_ZOOM,
        attribution: 'BC Ministry of Forests BEC v13',
      },
    },
    polygonLayers: [
      ...makeBgcPolygonPair({
        ...commonPoly,
        fillId: MAP_LAYER_IDS.bgcOverviewFill,
        outlineId: MAP_LAYER_IDS.bgcOverviewOutline,
        source: MAP_SOURCE_IDS.bgcOverview,
        sourceLayer: 'bgc',
        visible: fillVis,
        lineWidthExpr: ['interpolate', ['linear'], ['zoom'], 3, 0.35, 6, 0.8],
        maxzoom: overviewMaxZoom,
      }),
      ...makeBgcPolygonPair({
        ...commonPoly,
        fillId: MAP_LAYER_IDS.bgcZonesFill,
        outlineId: MAP_LAYER_IDS.bgcSubzoneOutline,
        source: MAP_SOURCE_IDS.bgcLive,
        sourceLayer: LIVE_BGC_VECTOR_LAYER,
        visible: !liveUnavailable && fillVis,
        lineWidthExpr: ['interpolate', ['linear'], ['zoom'], 5, 0.45, 9, 1.1],
        minzoom: BGC_OVERVIEW_HANDOFF_ZOOM,
      }),
    ],
    labelLayers: [
      makeBgcSymbolLayer({
        id: MAP_LAYER_IDS.bgcOverviewLabels,
        source: MAP_SOURCE_IDS.bgcOverview,
        sourceLayer: 'bgc',
        visible: liveUnavailable && labelVis,
        darkSurface,
        minzoom: BGC_LABELS_MIN_ZOOM,
        maxzoom: liveUnavailable ? BGC_OVERVIEW_FALLBACK_MAX_ZOOM : BGC_LABELS_MIN_ZOOM,
        includeZoneFallback: true,
      }),
      makeBgcSymbolLayer({
        id: MAP_LAYER_IDS.bgcUnitLabels,
        source: MAP_SOURCE_IDS.bgcLive,
        sourceLayer: LIVE_BGC_VECTOR_LAYER,
        visible: !liveUnavailable && labelVis,
        darkSurface,
        minzoom: BGC_LABELS_MIN_ZOOM,
        includeZoneFallback: false,
      }),
    ],
  };
}

/**
 * Builds the unified MapLibre v6 style shared by Desktop and Web with offline Latin glyphs
 * and the seamless 2-tier BGC vector stack (embedded bc-overview.pmtiles z3..z5 + live/cached
 * BC_BGC_v13_26 z5..z17, or full-resolution bc-bgc-v13.pmtiles when installed).
 */
export function buildUnifiedMapStyle(options: UnifiedMapStyleOptions): StyleSpecification {
  const isWeb = resolveIsWebFlag(options.isWeb);
  const { visibility } = options;
  const adminArchive = options.manifest?.archives?.['bc-admin-ecosections-districts.pmtiles'];
  const adminAvailable =
    options.includeAdminLayers !== false && !options.forceGraticuleFallback && adminArchive?.available !== false;
  const basemapOpt = resolveActiveBasemap(options.basemap, options.googleHybrid);
  const wmsOpt = getBCOpenMapsWMSOption(options.wmsLayer);
  const darkSurface = Boolean(visibility.hillshade3D) || basemapOpt.darkTheme;
  const bgcOpacity = clampLayerOpacity(options.opacity?.bgc, INITIAL_LAYER_OPACITY.bgc);
  const adminOpacity = clampLayerOpacity(options.opacity?.admin, INITIAL_LAYER_OPACITY.admin);
  const wmsOpacity = clampLayerOpacity(options.opacity?.wms, INITIAL_LAYER_OPACITY.wms);
  const roadsOpacity = clampLayerOpacity(options.opacity?.roads, INITIAL_LAYER_OPACITY.roads);
  const bgcStack = buildBgcStack(options, isWeb, darkSurface, bgcOpacity);

  const sources: Record<string, SourceSpecification> = {
    [MAP_SOURCE_IDS.graticule]: { type: 'geojson', data: buildOfflineGraticuleGeoJSON() },
    ...bgcStack.sources,
  };
  if (basemapOpt.online && basemapOpt.baseTiles?.length) {
    sources[MAP_SOURCE_IDS.basemapBase] = makeRasterSource(
      basemapOpt.baseTiles,
      basemapOpt.attribution,
      basemapOpt.maxZoom,
      basemapOpt.tileSize ?? 256,
      basemapOpt.id === 'bc-gov-topo' ? BC_BGC_TILE_BOUNDS : undefined
    );
  }
  if (basemapOpt.online && basemapOpt.referenceTiles?.length) {
    sources[MAP_SOURCE_IDS.basemapReference] = makeRasterSource(
      basemapOpt.referenceTiles,
      basemapOpt.attribution,
      basemapOpt.maxZoom,
      basemapOpt.tileSize ?? 256
    );
  }

  const adminRequested = Boolean(visibility.forestRegions || visibility.ecosections || visibility.nrDistricts);
  if (adminAvailable && adminRequested) {
    sources[MAP_SOURCE_IDS.adminPmtiles] = makeAdminSourceSpec({
      pmtilesBaseUrl: options.pmtilesBaseUrl,
      adminMaxZoom: adminArchive?.maxZoom,
      cacheVersion: resolveArchiveCacheVersion(
        'bc-admin-ecosections-districts.pmtiles',
        options.manifest,
        options.bgcCacheVersion,
        true
      ),
      isWeb,
    });
  }
  if (visibility.bcOpenMapsWMS) {
    sources[MAP_SOURCE_IDS.wms] = makeRasterSource(
      [wmsOpt.tileUrl],
      wmsOpt.attribution,
      BC_WMS_MAX_ZOOM,
      256,
      BC_BGC_TILE_BOUNDS
    );
  }
  if (visibility.bcGovRoads) {
    sources[MAP_SOURCE_IDS.bcGovRoads] = makeRasterSource(
      [BC_GOV_ROADS_TILE_URL],
      BC_GOV_ROADS_ATTRIBUTION,
      BC_GOV_ROADS_MAX_ZOOM,
      256,
      BC_BGC_TILE_BOUNDS
    );
  }

  const layers: LayerSpecification[] = [
    {
      id: MAP_LAYER_IDS.oceanBackground,
      type: 'background',
      paint: { 'background-color': darkSurface ? '#002244' : '#F2F2F2' },
    },
    {
      id: MAP_LAYER_IDS.graticuleLines,
      type: 'line',
      source: MAP_SOURCE_IDS.graticule,
      paint: {
        'line-color': darkSurface ? '#1A5A96' : '#D8D8D8',
        'line-width': 0.8,
        'line-dasharray': [2, 3],
        'line-opacity': basemapOpt.online ? 0.35 : 0.65,
      },
    },
  ];
  if (sources[MAP_SOURCE_IDS.basemapBase])
    layers.push(makeRasterLayer(MAP_LAYER_IDS.basemapBase, MAP_SOURCE_IDS.basemapBase, 1));
  layers.push(...bgcStack.polygonLayers);
  if (adminAvailable && adminRequested) layers.push(...makeAdminLayers(visibility, darkSurface, adminOpacity));
  if (visibility.bcOpenMapsWMS) layers.push(makeRasterLayer(MAP_LAYER_IDS.wms, MAP_SOURCE_IDS.wms, wmsOpacity));
  if (visibility.bcGovRoads)
    layers.push(makeRasterLayer(MAP_LAYER_IDS.bcGovRoads, MAP_SOURCE_IDS.bcGovRoads, roadsOpacity));
  if (sources[MAP_SOURCE_IDS.basemapReference]) {
    layers.push(makeRasterLayer(MAP_LAYER_IDS.basemapReference, MAP_SOURCE_IDS.basemapReference, 0.92));
  }
  layers.push(...bgcStack.labelLayers);

  return {
    version: 8,
    name: `VPro BGC v13 Geospatial Style (${basemapOpt.label})`,
    glyphs: options.glyphsUrl ?? OFFLINE_GLYPHS_URL,
    sources,
    layers,
  };
}

function findFirstExistingLayerId(map: MapStyleHost, candidates: readonly string[]): string | undefined {
  return candidates.find((id) => Boolean(map.getLayer(id)));
}

function findLayerIdAfter(
  map: MapStyleHost,
  targetLayerId: string,
  fallbackCandidates: readonly string[]
): string | undefined {
  const styleLayers = typeof map.getStyle === 'function' ? map.getStyle()?.layers : undefined;
  if (Array.isArray(styleLayers) && styleLayers.length > 0) {
    const idx = styleLayers.findIndex((l) => l.id === targetLayerId);
    if (idx >= 0 && idx + 1 < styleLayers.length) return styleLayers[idx + 1]?.id;
  }
  return findFirstExistingLayerId(map, fallbackCandidates);
}

function safeRemoveLayerAndSource(map: MapStyleHost, layerId: string, sourceId: string): void {
  if (map.getLayer(layerId)) map.removeLayer(layerId);
  if (map.getSource(sourceId)) map.removeSource(sourceId);
}

function setLayerVisibilityIfPresent(map: MapStyleHost, layerId: string, visible: boolean): void {
  if (map.getLayer(layerId)) map.setLayoutProperty(layerId, 'visibility', visible ? 'visible' : 'none');
}

function applySurfaceThemeColors(map: MapStyleHost, darkSurface: boolean, isOnlineBasemap: boolean): void {
  if (map.getLayer(MAP_LAYER_IDS.oceanBackground)) {
    map.setPaintProperty(MAP_LAYER_IDS.oceanBackground, 'background-color', darkSurface ? '#002244' : '#F2F2F2');
  }
  if (map.getLayer(MAP_LAYER_IDS.graticuleLines)) {
    map.setPaintProperty(MAP_LAYER_IDS.graticuleLines, 'line-color', darkSurface ? '#1A5A96' : '#D8D8D8');
    map.setPaintProperty(MAP_LAYER_IDS.graticuleLines, 'line-opacity', isOnlineBasemap ? 0.35 : 0.65);
  }
  const outlineColor = darkSurface ? '#D8D8D8' : '#003366';
  for (const id of [MAP_LAYER_IDS.bgcOverviewOutline, MAP_LAYER_IDS.bgcSubzoneOutline]) {
    if (map.getLayer(id)) map.setPaintProperty(id, 'line-color', outlineColor);
  }
  for (const id of [MAP_LAYER_IDS.bgcOverviewLabels, MAP_LAYER_IDS.bgcUnitLabels]) {
    if (map.getLayer(id)) {
      map.setPaintProperty(id, 'text-color', darkSurface ? '#FFFFFF' : '#002244');
      map.setPaintProperty(id, 'text-halo-color', darkSurface ? 'rgba(0, 22, 48, 0.88)' : 'rgba(255, 255, 255, 0.92)');
    }
  }
  if (map.getLayer(MAP_LAYER_IDS.forestRegionsOutline)) {
    map.setPaintProperty(MAP_LAYER_IDS.forestRegionsOutline, 'line-color', darkSurface ? '#FFFFFF' : '#1E5128');
  }
  if (map.getLayer(MAP_LAYER_IDS.ecosectionsOutline)) {
    map.setPaintProperty(MAP_LAYER_IDS.ecosectionsOutline, 'line-color', darkSurface ? '#FFFFFF' : '#1A5A96');
  }
}

/**
 * Swaps the active basemap incrementally WITHOUT calling map.setStyle().
 * Preserves all BGC/admin/WMS/roads tiles, plot GeoJSON layers, and Terra Draw shapes with zero flicker.
 */
export function swapBasemapIncremental(
  map: MapStyleHost | null | undefined,
  nextBasemapId: MapBasemapId | LegacyMapBasemapId | string,
  options?: { googleHybrid?: GoogleHybridConfig | null; hillshade3D?: boolean }
): { basemap: MapBasemapOption; darkSurface: boolean } {
  const basemapOpt = resolveActiveBasemap(nextBasemapId, options?.googleHybrid);
  const darkSurface = Boolean(options?.hillshade3D) || basemapOpt.darkTheme;
  if (!map) return { basemap: basemapOpt, darkSurface };
  registerMapStyleAdminConfig(map as object, { darkSurface });

  safeRemoveLayerAndSource(map, MAP_LAYER_IDS.basemapBase, MAP_SOURCE_IDS.basemapBase);
  safeRemoveLayerAndSource(map, MAP_LAYER_IDS.basemapReference, MAP_SOURCE_IDS.basemapReference);
  applySurfaceThemeColors(map, darkSurface, basemapOpt.online);

  if (basemapOpt.online && basemapOpt.baseTiles?.length) {
    map.addSource(
      MAP_SOURCE_IDS.basemapBase,
      makeRasterSource(
        basemapOpt.baseTiles,
        basemapOpt.attribution,
        basemapOpt.maxZoom,
        basemapOpt.tileSize ?? 256,
        basemapOpt.id === 'bc-gov-topo' ? BC_BGC_TILE_BOUNDS : undefined
      )
    );
    const baseBeforeId = findLayerIdAfter(map, MAP_LAYER_IDS.graticuleLines, BASEMAP_BASE_BEFORE_CANDIDATES);
    map.addLayer(makeRasterLayer(MAP_LAYER_IDS.basemapBase, MAP_SOURCE_IDS.basemapBase, 1, true), baseBeforeId);
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.basemapBase, true);
  }

  if (basemapOpt.online && basemapOpt.referenceTiles?.length) {
    map.addSource(
      MAP_SOURCE_IDS.basemapReference,
      makeRasterSource(
        basemapOpt.referenceTiles,
        basemapOpt.attribution,
        basemapOpt.maxZoom,
        basemapOpt.tileSize ?? 256
      )
    );
    const refBeforeId = findFirstExistingLayerId(map, REFERENCE_BEFORE_LABELS_CANDIDATES);
    map.addLayer(
      makeRasterLayer(MAP_LAYER_IDS.basemapReference, MAP_SOURCE_IDS.basemapReference, 0.92, true),
      refBeforeId
    );
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.basemapReference, true);
  }

  return { basemap: basemapOpt, darkSurface };
}

/**
 * Synchronizes overlay visibilities incrementally via setLayoutProperty (lazy-adding WMS and BC Roads
 * raster sources on first enable) WITHOUT calling map.setStyle().
 */
export function syncOverlaysIncremental(
  map: MapStyleHost | null | undefined,
  visibility: MapLayerVisibility,
  options?: { wmsLayer?: BCOpenMapsWMSLayerId; opacity?: Partial<MapLayerOpacity>; liveBgcUnavailable?: boolean }
): void {
  if (!map) return;
  const liveUnavailable = Boolean(options?.liveBgcUnavailable);
  const bgcFillOn = Boolean(visibility.bgcFill);
  const bgcLabelsOn = Boolean(visibility.bgcLabels);
  const zonesFromLive = map.getLayer(MAP_LAYER_IDS.bgcZonesFill)?.source === MAP_SOURCE_IDS.bgcLive;
  const liveFillOn = zonesFromLive && liveUnavailable ? false : bgcFillOn;
  const liveLabelsOn = zonesFromLive && liveUnavailable ? false : bgcLabelsOn;
  const overviewLabelsOn = zonesFromLive ? liveUnavailable && bgcLabelsOn : bgcLabelsOn;

  setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcOverviewFill, bgcFillOn);
  setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcOverviewOutline, bgcFillOn);
  setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcZonesFill, liveFillOn);
  setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcSubzoneOutline, liveFillOn);
  setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcOverviewLabels, overviewLabelsOn);
  setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcUnitLabels, liveLabelsOn);

  const adminCfg = adminConfigByMap.get(map as object);
  const anyAdminOn = Boolean(visibility.forestRegions || visibility.ecosections || visibility.nrDistricts);
  const adminOpacity = clampLayerOpacity(options?.opacity?.admin, INITIAL_LAYER_OPACITY.admin);
  if (anyAdminOn && adminCfg?.includeAdminLayers !== false && !map.getSource(MAP_SOURCE_IDS.adminPmtiles)) {
    const isWeb = resolveIsWebFlag(adminCfg?.isWeb);
    const darkSurface = Boolean(adminCfg?.darkSurface || visibility.hillshade3D);
    map.addSource(MAP_SOURCE_IDS.adminPmtiles, makeAdminSourceSpec({ ...adminCfg, isWeb }));
    const beforeId = findFirstExistingLayerId(map, [
      MAP_LAYER_IDS.wms,
      MAP_LAYER_IDS.bcGovRoads,
      ...OVERLAY_BEFORE_REFERENCE_CANDIDATES,
    ]);
    for (const layer of makeAdminLayers(visibility, darkSurface, adminOpacity)) map.addLayer(layer, beforeId);
  } else {
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.forestRegionsFill, Boolean(visibility.forestRegions));
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.forestRegionsOutline, Boolean(visibility.forestRegions));
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.ecosectionsOutline, Boolean(visibility.ecosections));
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.nrDistrictsOutline, Boolean(visibility.nrDistricts));
  }

  const wmsOpacity = clampLayerOpacity(options?.opacity?.wms, INITIAL_LAYER_OPACITY.wms);
  if (visibility.bcOpenMapsWMS) {
    const wmsOpt = getBCOpenMapsWMSOption(options?.wmsLayer);
    const existingSrc = map.getSource(MAP_SOURCE_IDS.wms) as { tiles?: string[] } | undefined;
    const currentUrl = activeWmsUrlByMap.get(map as object) ?? existingSrc?.tiles?.[0];
    if (existingSrc && currentUrl !== undefined && currentUrl !== wmsOpt.tileUrl) {
      safeRemoveLayerAndSource(map, MAP_LAYER_IDS.wms, MAP_SOURCE_IDS.wms);
    }
    if (!map.getSource(MAP_SOURCE_IDS.wms)) {
      map.addSource(
        MAP_SOURCE_IDS.wms,
        makeRasterSource([wmsOpt.tileUrl], wmsOpt.attribution, BC_WMS_MAX_ZOOM, 256, BC_BGC_TILE_BOUNDS)
      );
      const beforeId = findFirstExistingLayerId(map, [
        MAP_LAYER_IDS.bcGovRoads,
        ...OVERLAY_BEFORE_REFERENCE_CANDIDATES,
      ]);
      map.addLayer(makeRasterLayer(MAP_LAYER_IDS.wms, MAP_SOURCE_IDS.wms, wmsOpacity), beforeId);
    } else {
      setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.wms, true);
    }
    activeWmsUrlByMap.set(map as object, wmsOpt.tileUrl);
  } else {
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.wms, false);
  }

  const roadsOpacity = clampLayerOpacity(options?.opacity?.roads, INITIAL_LAYER_OPACITY.roads);
  if (visibility.bcGovRoads) {
    if (!map.getSource(MAP_SOURCE_IDS.bcGovRoads)) {
      map.addSource(
        MAP_SOURCE_IDS.bcGovRoads,
        makeRasterSource(
          [BC_GOV_ROADS_TILE_URL],
          BC_GOV_ROADS_ATTRIBUTION,
          BC_GOV_ROADS_MAX_ZOOM,
          256,
          BC_BGC_TILE_BOUNDS
        )
      );
      const beforeId = findFirstExistingLayerId(map, OVERLAY_BEFORE_REFERENCE_CANDIDATES);
      map.addLayer(makeRasterLayer(MAP_LAYER_IDS.bcGovRoads, MAP_SOURCE_IDS.bcGovRoads, roadsOpacity, true), beforeId);
    } else {
      setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bcGovRoads, true);
      if (map.getLayer(MAP_LAYER_IDS.bcGovRoads)) {
        map.setPaintProperty(MAP_LAYER_IDS.bcGovRoads, 'raster-opacity', roadsOpacity);
      }
    }
  } else {
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bcGovRoads, false);
  }
}

/**
 * Dynamically expands embedded bc-overview.pmtiles layers to z0..z22 when live BGC tiles
 * fail or the user goes offline, or restores the seamless z5 handoff upon recovery.
 */
export function promoteOverviewBgcFallback(
  map: MapStyleHost | null | undefined,
  enabled: boolean,
  visibility?: Pick<MapLayerVisibility, 'bgcFill' | 'bgcLabels'>
): boolean {
  if (!map || typeof map.setLayerZoomRange !== 'function') return false;
  if (!map.getLayer(MAP_LAYER_IDS.bgcOverviewFill)) return false;

  const targetMaxZoom = enabled ? BGC_OVERVIEW_FALLBACK_MAX_ZOOM : BGC_OVERVIEW_HANDOFF_ZOOM;
  const targetLabelMaxZoom = enabled ? BGC_OVERVIEW_FALLBACK_MAX_ZOOM : BGC_LABELS_MIN_ZOOM;
  map.setLayerZoomRange(MAP_LAYER_IDS.bgcOverviewFill, 0, targetMaxZoom);
  if (map.getLayer(MAP_LAYER_IDS.bgcOverviewOutline)) {
    map.setLayerZoomRange(MAP_LAYER_IDS.bgcOverviewOutline, 0, targetMaxZoom);
  }
  if (map.getLayer(MAP_LAYER_IDS.bgcOverviewLabels)) {
    map.setLayerZoomRange(MAP_LAYER_IDS.bgcOverviewLabels, BGC_LABELS_MIN_ZOOM, targetLabelMaxZoom);
  }

  const fillOn = visibility ? Boolean(visibility.bgcFill) : true;
  const labelsOn = visibility ? Boolean(visibility.bgcLabels) : true;
  setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcOverviewFill, fillOn);
  setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcOverviewOutline, fillOn);
  setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcOverviewLabels, enabled ? labelsOn : false);

  if (map.getLayer(MAP_LAYER_IDS.bgcZonesFill)?.source === MAP_SOURCE_IDS.bgcLive) {
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcZonesFill, enabled ? false : fillOn);
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcSubzoneOutline, enabled ? false : fillOn);
    setLayerVisibilityIfPresent(map, MAP_LAYER_IDS.bgcUnitLabels, enabled ? false : labelsOn);
  }
  return true;
}

interface MutableVectorSource {
  url?: string;
  tiles?: string[];
  setUrl?: (url: string) => void;
  setTiles?: (tiles: string[]) => void;
}

function canMutateStyle(map: MapStyleHost): boolean {
  return (
    typeof map.addSource === 'function' &&
    typeof map.addLayer === 'function' &&
    typeof map.removeSource === 'function' &&
    typeof map.removeLayer === 'function'
  );
}

function isSameVectorSourceSpec(
  existing: MutableVectorSource | undefined,
  next: SourceSpecification | undefined
): boolean {
  if (!existing || next?.type !== 'vector') return false;
  if (Array.isArray(next.tiles)) {
    return (
      Array.isArray(existing.tiles) &&
      existing.tiles.length === next.tiles.length &&
      existing.tiles.every((t, i) => t === next.tiles![i])
    );
  }
  return typeof next.url === 'string' && existing.url === next.url;
}

function tryUpdateVectorSourceInPlace(
  existing: MutableVectorSource | undefined,
  next: SourceSpecification | undefined
): boolean {
  if (!existing || next?.type !== 'vector') return false;
  if (Array.isArray(next.tiles) && Array.isArray(existing.tiles) && typeof existing.setTiles === 'function') {
    existing.setTiles([...next.tiles]);
    return true;
  }
  if (typeof next.url === 'string' && typeof existing.url === 'string' && typeof existing.setUrl === 'function') {
    existing.setUrl(next.url);
    return true;
  }
  return false;
}

function refreshMountedAdminSource(
  map: MapStyleHost,
  options: UnifiedMapStyleOptions,
  isWeb: boolean,
  darkSurface: boolean
): void {
  const existing = map.getSource(MAP_SOURCE_IDS.adminPmtiles) as MutableVectorSource | undefined;
  if (!existing) return;
  const nextSpec = makeAdminSourceSpec({ ...adminConfigByMap.get(map as object), isWeb });
  if (
    isSameVectorSourceSpec(existing, nextSpec) ||
    tryUpdateVectorSourceInPlace(existing, nextSpec) ||
    !canMutateStyle(map)
  ) {
    return;
  }
  for (const id of ADMIN_LAYER_IDS) if (map.getLayer(id)) map.removeLayer(id);
  map.removeSource(MAP_SOURCE_IDS.adminPmtiles);
  map.addSource(MAP_SOURCE_IDS.adminPmtiles, nextSpec);
  const beforeId = findFirstExistingLayerId(map, [
    MAP_LAYER_IDS.wms,
    MAP_LAYER_IDS.bcGovRoads,
    ...OVERLAY_BEFORE_REFERENCE_CANDIDATES,
  ]);
  const adminOpacity = clampLayerOpacity(options.opacity?.admin, INITIAL_LAYER_OPACITY.admin);
  for (const layer of makeAdminLayers(options.visibility, darkSurface, adminOpacity)) map.addLayer(layer, beforeId);
}

/**
 * Swaps BGC sources and layers incrementally (`bc_bgc_live` <-> `bc_bgc_pmtiles`) WITHOUT calling map.setStyle().
 * Preserves basemap, plots, UTM vectors, and Terra Draw layers with zero flicker.
 */
export function swapBgcSourceIncremental(
  map: MapStyleHost | null | undefined,
  options: UnifiedMapStyleOptions
): 'in-place' | 'noop' {
  if (!map || typeof map.getSource !== 'function') return 'noop';
  const isWeb = resolveIsWebFlag(options.isWeb);
  const basemapOpt = resolveActiveBasemap(options.basemap, options.googleHybrid);
  const darkSurface = Boolean(options.visibility.hillshade3D) || basemapOpt.darkTheme;
  const bgcOpacity = clampLayerOpacity(options.opacity?.bgc, INITIAL_LAYER_OPACITY.bgc);

  registerMapStyleAdminConfig(map as object, {
    ...('pmtilesBaseUrl' in options ? { pmtilesBaseUrl: options.pmtilesBaseUrl } : {}),
    manifest: options.manifest,
    bgcCacheVersion: options.bgcCacheVersion,
    ...(typeof options.includeAdminLayers === 'boolean' ? { includeAdminLayers: options.includeAdminLayers } : {}),
    isWeb,
    darkSurface,
  });
  refreshMountedAdminSource(map, options, isWeb, darkSurface);

  const bgcStack = buildBgcStack(options, isWeb, darkSurface, bgcOpacity);
  const existingPmtiles = map.getSource(MAP_SOURCE_IDS.bgcPmtiles) as MutableVectorSource | undefined;
  const existingOverview = map.getSource(MAP_SOURCE_IDS.bgcOverview) as MutableVectorSource | undefined;
  const existingLive = map.getSource(MAP_SOURCE_IDS.bgcLive) as MutableVectorSource | undefined;

  if (
    bgcStack.mode === 'full-res' &&
    tryUpdateVectorSourceInPlace(existingPmtiles, bgcStack.sources[MAP_SOURCE_IDS.bgcPmtiles])
  ) {
    return 'in-place';
  }
  if (bgcStack.mode === 'two-tier' && existingLive && typeof existingLive.setTiles === 'function') {
    const nextOverview = bgcStack.sources[MAP_SOURCE_IDS.bgcOverview];
    if (
      !existingOverview ||
      tryUpdateVectorSourceInPlace(existingOverview, nextOverview) ||
      isSameVectorSourceSpec(existingOverview, nextOverview)
    ) {
      existingLive.setTiles([bgcStack.liveTileTemplate]);
      return 'in-place';
    }
  }
  if (!canMutateStyle(map)) return 'noop';

  for (const id of BGC_LAYER_IDS) if (map.getLayer(id)) map.removeLayer(id);
  for (const id of BGC_SOURCE_IDS) if (map.getSource(id)) map.removeSource(id);

  const polygonBeforeId = findFirstExistingLayerId(map, BGC_POLYGON_BEFORE_CANDIDATES);
  const labelsBeforeId = findFirstExistingLayerId(map, BGC_LABELS_BEFORE_CANDIDATES);
  for (const [srcId, srcSpec] of Object.entries(bgcStack.sources)) map.addSource(srcId, srcSpec);
  for (const layer of bgcStack.polygonLayers) map.addLayer(layer, polygonBeforeId);
  for (const layer of bgcStack.labelLayers) map.addLayer(layer, labelsBeforeId);
  return 'in-place';
}

export function applyAllOpacities(
  map: MapStyleHost | null | undefined,
  opacity: Partial<MapLayerOpacity> | null | undefined
): string[] {
  return applyMapLayerOpacity(map, opacity);
}
