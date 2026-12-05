import type { ExpressionSpecification, LayerSpecification, SourceSpecification, StyleSpecification } from 'maplibre-gl';
import type { PMTilesManifest } from '../../bindings/github.com/boostao/vpro/app';
import {
  BC_FOREST_REGIONS,
  DEFAULT_BC_WMS_LAYER,
  DEFAULT_MAP_BASEMAP,
  INITIAL_LAYER_OPACITY,
  clampLayerOpacity,
  computeBgcOutlineOpacity,
  computeForestRegionFillOpacity,
  getBCOpenMapsWMSOption,
  resolveActiveBasemap,
  type BCOpenMapsWMSLayerId,
  type GoogleHybridConfig,
  type MapBasemapId,
  type MapLayerOpacity,
  type MapLayerVisibility,
} from './geospatialBasemaps';
import {
  BC_BGC_TILE_BOUNDS,
  BEC_ZONES_2,
  BEC_ZONES_3,
  BEC_ZONES_4,
  DEFAULT_LIVE_BGC_TILE_URL,
  DESKTOP_BGC_TILE_URL,
  LIVE_BGC_VECTOR_LAYER,
} from './geospatialBgcCatalog';
import { classifyBasemapError, classifyPMTilesMapError, classifyWMSMapError } from './geospatialMapErrors';

export {
  buildWGSLSpatialFilterShader,
  detectSpatialComputeBackend,
  executeCPUSpatialFilterKernel,
  executeSpatialFilterKernel,
} from './spatialCompute';
export type { SpatialComputeBackendKind, SpatialComputeBackendInfo, SpatialFilterKernelResult } from './spatialCompute';
export { FLATGEOBUF_MAGIC_V3, decodeFlatGeobufPoints, pointInPolygonRing } from './spatialFlatGeobuf';
export type { DecodedFlatGeobufPlot } from './spatialFlatGeobuf';

export {
  BC_FOREST_REGIONS,
  BC_OPENMAPS_WMS_OPTIONS,
  DEFAULT_BC_WMS_LAYER,
  DEFAULT_MAP_BASEMAP,
  ESRI_BOUNDARIES_LABELS_TILE_URL,
  ESRI_IMAGERY_TILE_URL,
  GOOGLE_HYBRID_STORAGE_KEY,
  INITIAL_LAYER_OPACITY,
  INITIAL_LAYER_VISIBILITY,
  MAP_BASEMAP_OPTIONS,
  QUICK_BASEMAP_IDS,
  applyMapLayerOpacity,
  getBCOpenMapsWMSOption,
  getMapBasemapOption,
  loadGoogleHybridConfig,
  resolveActiveBasemap,
  resolveGoogleHybridBasemap,
  saveGoogleHybridConfig,
  validateCustomTileTemplate,
} from './geospatialBasemaps';
export type {
  BCOpenMapsWMSLayerId,
  BCOpenMapsWMSOption,
  GoogleHybridConfig,
  MapBasemapId,
  MapBasemapOption,
  MapLayerOpacity,
  MapLayerVisibility,
  MapPaintHost,
  ResolvedGoogleHybridBasemap,
} from './geospatialBasemaps';

export {
  BC_BGC_TILE_BOUNDS,
  BEC_ZONE_NAMES,
  BGC_FEATURE_INSPECT_EVENT,
  DEFAULT_LIVE_BGC_TILE_URL,
  DESKTOP_BGC_TILE_URL,
  LIVE_BGC_VECTOR_LAYER,
  createSpatialServiceBGCTileCachePort,
  extractBGCFeatureInfo,
  parseBECZoneFromBGC,
} from './geospatialBgcCatalog';
export type {
  BGCFeatureInspectInfo,
  BGCTileCacheOpResult,
  BGCTileCachePort,
  BGCTileCacheStatus,
  MapBoundsLike,
  WailsCallLike,
} from './geospatialBgcCatalog';

export {
  INITIAL_COMPUTE_INFO,
  buildDefaultGeoPackageExportPath,
  computeMapFitBounds,
  computeViewportAOIRectangle,
  computeViewportFilterBounds,
  extractDistinctZones,
  fetchAOIPolygonPreview,
  filterCoordinateDiagnosticRows,
  filterSpatialQARows,
  filterWorkbenchPlots,
  fitMapToPayloadBounds,
  initQASelectedPlots,
  isAbsoluteFilesystemPath,
  materializeWorkbenchPlots,
  resolveGeoPackageDestinationPath,
  syncMapAOIOverlay,
} from './geospatialPlotsAndAoi';
export type {
  DiscrepancyVectorSegment,
  MapAOIHost,
  MapViewportHost,
  SpatialAOICommitInput,
  SpatialGpkgExportInput,
  SpatialStampOptions,
  WorkbenchPlotPoint,
} from './geospatialPlotsAndAoi';

export {
  buildUpdatedManifestAfterBGCSync,
  classifyBasemapError,
  classifyPMTilesMapError,
  classifyWMSMapError,
  describeBGCMapSource,
  formatMapByteSize,
  formatSyncTimestamp,
  summarizeArchiveResolution,
  summarizePMTilesManifestWarnings,
} from './geospatialMapErrors';

export {
  bindWindowConnectivityListeners,
  createGeospatialMapInstance,
  disposeGeospatialMap,
  ensureMapLibrePMTilesProtocol,
  getActiveGeospatialMapBounds,
  invalidatePMTilesProtocolCache,
  makeWorkbenchDeckLayers,
} from './geospatialMapRuntime';

// Official BC Ministry of Forests BEC v13 Zone thematic palette
export const BEC_ZONE_PALETTE: Record<string, string> = {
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
};

export function buildBECZoneMatchExpression(): ExpressionSpecification {
  const stops: string[] = [];
  for (const [zone, hex] of Object.entries(BEC_ZONE_PALETTE)) {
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
  return ['match', derivedZone, ...stops, '#474543'] as unknown as ExpressionSpecification;
}

function buildForestRegionMatchExpression(): ExpressionSpecification {
  const stops: string[] = [];
  for (const reg of BC_FOREST_REGIONS) {
    stops.push(reg.code, reg.color);
  }
  return ['match', ['get', 'REGION_ORG_UNIT'], ...stops, '#1A5A96'] as unknown as ExpressionSpecification;
}

type PMTilesArchiveStatusExt = NonNullable<PMTilesManifest['archives']>[string] & {
  warning?: string;
};

function buildOfflineGraticuleGeoJSON(): {
  type: 'FeatureCollection';
  features: Array<{
    type: 'Feature';
    properties: { label: string };
    geometry: { type: 'LineString'; coordinates: Array<[number, number]> };
  }>;
} {
  const features: Array<{
    type: 'Feature';
    properties: { label: string };
    geometry: { type: 'LineString'; coordinates: Array<[number, number]> };
  }> = [];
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

/**
 * Resolves a PMTiles source URL (`pmtiles://...`) against an optional web base URL
 * (from `/api/meta`'s `pmtilesBaseUrl`, e.g. `/pmtiles` or a CDN origin).
 * Desktop builds omit `pmtilesBaseUrl` and keep the local `/maps/<archive>` path.
 */
export function resolvePMTilesArchiveUrl(archiveName: string, pmtilesBaseUrl?: string, cacheVersion?: string): string {
  const cleanArchive = archiveName.replace(/^\/+/, '');
  const trimmedBase = (pmtilesBaseUrl ?? '').trim().replace(/\/+$/, '');
  const trimmedVer = (cacheVersion ?? '').trim();
  const suffix = trimmedVer ? `?v=${encodeURIComponent(trimmedVer)}` : '';
  if (!trimmedBase) {
    const isWeb = typeof __VPRO_WEB_READONLY__ !== 'undefined' && __VPRO_WEB_READONLY__ === true;
    return `pmtiles://${isWeb ? '/pmtiles' : '/maps'}/${cleanArchive}${suffix}`;
  }
  if (/^pmtiles:\/\//i.test(trimmedBase)) {
    return `${trimmedBase}/${cleanArchive}${suffix}`;
  }
  if (/^https?:\/\//i.test(trimmedBase)) {
    return `pmtiles://${trimmedBase}/${cleanArchive}${suffix}`;
  }
  const rooted = trimmedBase.startsWith('/') ? trimmedBase : `/${trimmedBase}`;
  return `pmtiles://${rooted}/${cleanArchive}${suffix}`;
}

/**
 * Builds the offline-first MapLibre GL JS v6 style specification backed by local PMTiles
 * byte-range sources, selectable basemaps, and proxied BC OpenMaps WMS overlays.
 */
export function buildMapLibreGeospatialStyle(
  manifest: PMTilesManifest | null | undefined,
  visibility: MapLayerVisibility,
  options?: {
    forceGraticuleFallback?: boolean;
    basemap?: MapBasemapId;
    wmsLayer?: BCOpenMapsWMSLayerId;
    opacity?: Partial<MapLayerOpacity>;
    pmtilesBaseUrl?: string;
    bgcCacheVersion?: string;
    googleHybrid?: GoogleHybridConfig | null;
    preferLocalPmtiles?: boolean;
    liveBgcTileUrl?: string;
  }
): StyleSpecification {
  const isWeb = typeof __VPRO_WEB_READONLY__ !== 'undefined' && __VPRO_WEB_READONLY__ === true;
  const bgcArchive = manifest?.archives?.['bc-bgc-v13.pmtiles'] as PMTilesArchiveStatusExt | undefined;
  const adminArchive = manifest?.archives?.['bc-admin-ecosections-districts.pmtiles'] as
    PMTilesArchiveStatusExt | undefined;
  const hasFullResBgcPMTiles = Boolean(bgcArchive?.available && bgcArchive?.fullResolution);
  const usePmtilesBgc =
    !options?.forceGraticuleFallback &&
    (isWeb ? options?.preferLocalPmtiles === true && bgcArchive?.available !== false : hasFullResBgcPMTiles);
  const useLiveBgc = !options?.forceGraticuleFallback && !usePmtilesBgc;
  const bgcAvailable = usePmtilesBgc || useLiveBgc;
  const adminAvailable = !options?.forceGraticuleFallback && adminArchive?.available !== false;
  const bgcMaxZoom = bgcArchive?.maxZoom && bgcArchive.maxZoom > 0 ? bgcArchive.maxZoom : 6;
  const adminMaxZoom = adminArchive?.maxZoom && adminArchive.maxZoom > 0 ? adminArchive.maxZoom : 6;

  const basemapOpt = resolveActiveBasemap(options?.basemap, options?.googleHybrid);
  const wmsOpt = getBCOpenMapsWMSOption(options?.wmsLayer);
  const darkSurface = visibility.hillshade3D || basemapOpt.darkTheme;
  const bgcOpacity = clampLayerOpacity(
    options?.opacity?.bgc,
    visibility.hillshade3D ? 0.62 : INITIAL_LAYER_OPACITY.bgc
  );
  const bgcOutlineOpacity = computeBgcOutlineOpacity(bgcOpacity);
  const adminOpacity = clampLayerOpacity(options?.opacity?.admin, INITIAL_LAYER_OPACITY.admin);
  const forestRegionFillOpacity = computeForestRegionFillOpacity(adminOpacity);
  const wmsOpacity = clampLayerOpacity(options?.opacity?.wms, INITIAL_LAYER_OPACITY.wms);

  const sources: Record<string, SourceSpecification> = {
    vpro_offline_graticule: {
      type: 'geojson',
      data: buildOfflineGraticuleGeoJSON(),
    },
  };

  if (basemapOpt.online && basemapOpt.baseTiles && basemapOpt.baseTiles.length > 0) {
    sources.vpro_basemap_base = {
      type: 'raster',
      tiles: basemapOpt.baseTiles,
      tileSize: 256,
      ...(basemapOpt.maxZoom ? { maxzoom: basemapOpt.maxZoom } : {}),
      attribution: basemapOpt.attribution,
    };
  }
  if (basemapOpt.online && basemapOpt.referenceTiles && basemapOpt.referenceTiles.length > 0) {
    sources.vpro_basemap_reference = {
      type: 'raster',
      tiles: basemapOpt.referenceTiles,
      tileSize: 256,
      ...(basemapOpt.maxZoom ? { maxzoom: basemapOpt.maxZoom } : {}),
      attribution: basemapOpt.attribution,
    };
  }

  let bgcSourceId = 'bc_bgc_pmtiles';
  let bgcSourceLayer = 'bgc';
  if (usePmtilesBgc) {
    sources.bc_bgc_pmtiles = {
      type: 'vector',
      url: resolvePMTilesArchiveUrl('bc-bgc-v13.pmtiles', options?.pmtilesBaseUrl, options?.bgcCacheVersion),
      minzoom: 3,
      maxzoom: bgcMaxZoom,
      attribution: 'BC Ministry of Forests BEC v13',
    };
  } else if (useLiveBgc) {
    bgcSourceId = 'bc_bgc_live';
    bgcSourceLayer = LIVE_BGC_VECTOR_LAYER;
    const trimmedVer = (options?.bgcCacheVersion ?? '').trim();
    const verSuffix = trimmedVer ? `?v=${encodeURIComponent(trimmedVer)}` : '';
    const liveTileTemplate = isWeb
      ? options?.liveBgcTileUrl?.trim() || DEFAULT_LIVE_BGC_TILE_URL
      : `${DESKTOP_BGC_TILE_URL}${verSuffix}`;
    sources.bc_bgc_live = {
      type: 'vector',
      tiles: [liveTileTemplate],
      bounds: BC_BGC_TILE_BOUNDS,
      minzoom: 5,
      maxzoom: isWeb ? 17 : 14,
      attribution: 'BC Ministry of Forests BEC v13',
    };
  }
  if (adminAvailable) {
    sources.bc_admin_pmtiles = {
      type: 'vector',
      url: resolvePMTilesArchiveUrl('bc-admin-ecosections-districts.pmtiles', options?.pmtilesBaseUrl),
      minzoom: 3,
      maxzoom: adminMaxZoom,
      attribution: 'GeoBC Ecosections, Forest Regions & NR Districts',
    };
  }

  if (visibility.bcOpenMapsWMS) {
    sources.bc_openmaps_wms = {
      type: 'raster',
      tiles: [wmsOpt.tileUrl],
      tileSize: 256,
      attribution: wmsOpt.attribution,
    };
  }

  const layers: LayerSpecification[] = [
    {
      id: 'vpro-ocean-background',
      type: 'background',
      paint: {
        'background-color': darkSurface ? '#002244' : '#F2F2F2',
      },
    },
    {
      id: 'vpro-offline-graticule-lines',
      type: 'line',
      source: 'vpro_offline_graticule',
      paint: {
        'line-color': darkSurface ? '#1A5A96' : '#D8D8D8',
        'line-width': 0.8,
        'line-dasharray': [2, 3],
        'line-opacity': basemapOpt.online ? 0.45 : 0.65,
      },
    },
  ];

  if (sources.vpro_basemap_base) {
    layers.push({
      id: 'vpro-basemap-base-layer',
      type: 'raster',
      source: 'vpro_basemap_base',
      paint: {
        'raster-opacity': 1,
      },
    });
  }

  if (bgcAvailable) {
    layers.push(
      {
        id: 'bgc-zones-fill',
        type: 'fill',
        source: bgcSourceId,
        'source-layer': bgcSourceLayer,
        layout: {
          visibility: visibility.bgcFill ? 'visible' : 'none',
        },
        paint: {
          'fill-color': buildBECZoneMatchExpression(),
          'fill-opacity': bgcOpacity,
        },
      },
      {
        id: 'bgc-subzone-outline',
        type: 'line',
        source: bgcSourceId,
        'source-layer': bgcSourceLayer,
        layout: {
          visibility: visibility.bgcFill ? 'visible' : 'none',
        },
        paint: {
          'line-color': darkSurface ? '#D8D8D8' : '#003366',
          'line-width': ['interpolate', ['linear'], ['zoom'], 4, 0.35, 9, 1.1],
          'line-opacity': bgcOutlineOpacity,
        },
      }
    );
  }

  if (adminAvailable) {
    layers.push(
      {
        id: 'forest-regions-fill',
        type: 'fill',
        source: 'bc_admin_pmtiles',
        'source-layer': 'nr_districts',
        layout: {
          visibility: visibility.forestRegions ? 'visible' : 'none',
        },
        paint: {
          'fill-color': buildForestRegionMatchExpression(),
          'fill-opacity': forestRegionFillOpacity,
        },
      },
      {
        id: 'forest-regions-outline',
        type: 'line',
        source: 'bc_admin_pmtiles',
        'source-layer': 'nr_districts',
        layout: {
          visibility: visibility.forestRegions ? 'visible' : 'none',
        },
        paint: {
          'line-color': darkSurface ? '#FFFFFF' : '#1E5128',
          'line-width': 2.2,
          'line-opacity': adminOpacity,
        },
      },
      {
        id: 'ecosections-outline',
        type: 'line',
        source: 'bc_admin_pmtiles',
        'source-layer': 'ecosections',
        layout: {
          visibility: visibility.ecosections ? 'visible' : 'none',
        },
        paint: {
          'line-color': darkSurface ? '#FFFFFF' : '#1A5A96',
          'line-width': 1.4,
          'line-dasharray': [3, 2],
          'line-opacity': adminOpacity,
        },
      },
      {
        id: 'nr-districts-outline',
        type: 'line',
        source: 'bc_admin_pmtiles',
        'source-layer': 'nr_districts',
        layout: {
          visibility: visibility.nrDistricts ? 'visible' : 'none',
        },
        paint: {
          'line-color': '#FCBA19',
          'line-width': 1.8,
          'line-opacity': adminOpacity,
        },
      }
    );
  }

  if (visibility.bcOpenMapsWMS) {
    layers.push({
      id: 'bc-openmaps-wms-layer',
      type: 'raster',
      source: 'bc_openmaps_wms',
      paint: { 'raster-opacity': wmsOpacity },
    });
  }

  if (sources.vpro_basemap_reference) {
    layers.push({
      id: 'vpro-basemap-reference-layer',
      type: 'raster',
      source: 'vpro_basemap_reference',
      paint: {
        'raster-opacity': 0.92,
      },
    });
  }

  return {
    version: 8,
    name: `VPro BGC v13 Geospatial Style (${basemapOpt.label})`,
    sources,
    layers,
  };
}

function handleGeospatialMapError(opts: {
  evt: unknown;
  bcOpenMapsWMS: boolean;
  wmsOfflineWarning: string;
  pmtilesArchiveWarning: string;
  pmtilesGraticuleFallback: boolean;
  basemap: MapBasemapId;
  wmsLayer: BCOpenMapsWMSLayerId;
  opacity: MapLayerOpacity;
  basemapOfflineWarning: string;
  googleHybrid?: GoogleHybridConfig | null;
  project: string;
  manifest: PMTilesManifest | null | undefined;
  visibility: MapLayerVisibility;
  setWmsWarn: (warn: string) => void;
  setBasemapWarn: (warn: string) => void;
  setPmWarn: (warn: string) => void;
  enableGraticuleFallback: (style: StyleSpecification) => void;
  warnToast: (title: string, msg: string) => void;
}): void {
  const online = typeof navigator !== 'undefined' ? navigator.onLine : undefined;
  const basemapWarn = classifyBasemapError(opts.evt, opts.basemap, online);
  if (basemapWarn) {
    if (basemapWarn !== opts.basemapOfflineWarning) opts.warnToast('Online basemap unavailable', basemapWarn);
    opts.setBasemapWarn(basemapWarn);
    return;
  }
  const wmsWarn = classifyWMSMapError(opts.evt, opts.bcOpenMapsWMS, online);
  if (wmsWarn) {
    if (wmsWarn !== opts.wmsOfflineWarning) opts.warnToast('BC OpenMaps WMS unavailable', wmsWarn);
    opts.setWmsWarn(wmsWarn);
    return;
  }
  const pmWarn = classifyPMTilesMapError(opts.evt);
  if (!pmWarn) return;
  if (pmWarn !== opts.pmtilesArchiveWarning) opts.warnToast('Local map archive unreadable', pmWarn);
  opts.setPmWarn(pmWarn);
  if (!opts.pmtilesGraticuleFallback) {
    opts.enableGraticuleFallback(
      buildMapLibreGeospatialStyle(opts.manifest, opts.visibility, {
        forceGraticuleFallback: true,
        basemap: opts.basemap,
        wmsLayer: opts.wmsLayer,
        opacity: opts.opacity,
        googleHybrid: opts.googleHybrid,
      })
    );
  }
}

export function routeGeospatialMapError(
  evt: unknown,
  state: [
    boolean,
    string,
    string,
    boolean,
    MapBasemapId?,
    BCOpenMapsWMSLayerId?,
    MapLayerOpacity?,
    string?,
    (GoogleHybridConfig | null)?,
  ],
  manifest: PMTilesManifest | null | undefined,
  visibility: MapLayerVisibility,
  apply: (
    wmsWarn: string | null,
    pmWarn: string | null,
    fallbackStyle: StyleSpecification | null,
    basemapWarn?: string | null
  ) => void,
  warnToast: (title: string, msg: string) => void
): void {
  const [
    bcOpenMapsWMS,
    wmsOfflineWarning,
    pmtilesArchiveWarning,
    pmtilesGraticuleFallback,
    basemap = DEFAULT_MAP_BASEMAP,
    wmsLayer = DEFAULT_BC_WMS_LAYER,
    opacity = INITIAL_LAYER_OPACITY,
    basemapOfflineWarning = '',
    googleHybrid = null,
  ] = state;
  handleGeospatialMapError({
    evt,
    bcOpenMapsWMS,
    wmsOfflineWarning,
    pmtilesArchiveWarning,
    pmtilesGraticuleFallback,
    basemap,
    wmsLayer,
    opacity,
    basemapOfflineWarning,
    googleHybrid,
    project: '',
    manifest,
    visibility,
    setWmsWarn: (w) => apply(w, null, null, null),
    setBasemapWarn: (b) => apply(null, null, null, b),
    setPmWarn: (w) => apply(null, w, null, null),
    enableGraticuleFallback: (s) => apply(null, null, s, null),
    warnToast,
  });
}
