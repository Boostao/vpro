import {
  Map as MapLibreMap,
  addProtocol,
  setMaxParallelImageRequests,
  setWorkerUrl,
  type LngLatBoundsLike,
  type MapOptions,
  type PaddingOptions,
  type PointLike,
  type StyleSpecification,
} from 'maplibre-gl';
import maplibreWorkerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url';
import { Protocol } from 'pmtiles';
import type { PMTilesManifest } from '../../../bindings/github.com/boostao/vpro/app';
import {
  DEFAULT_BC_WMS_LAYER,
  INITIAL_LAYER_OPACITY,
  INITIAL_LAYER_VISIBILITY,
  resolveInitialBasemap,
  type BCOpenMapsWMSLayerId,
  type GoogleHybridConfig,
  type LegacyMapBasemapId,
  type MapBasemapId,
  type MapLayerOpacity,
  type MapLayerVisibility,
} from '../geospatialBasemaps';
import { extractBGCFeatureInfo, type BGCFeatureInspectInfo, type MapBoundsLike } from '../geospatialBgcCatalog';
import {
  MAP_LAYER_IDS,
  MAP_SOURCE_IDS,
  applyAllOpacities,
  buildUnifiedMapStyle,
  promoteOverviewBgcFallback,
  registerMapStyleAdminConfig,
  swapBasemapIncremental,
  syncOverlaysIncremental,
  type MapStyleHost,
} from './mapStyleBuilder';
import { latLonToNAD83UTM } from './nad83Utm';
import type { PlotColorMode } from './mapPrefs';
import {
  PLOT_LAYER_IDS,
  createPlotLayersController,
  type MapPlotPoint,
  type MapPointLike,
  type MapUTMVectorSegment,
  type PlotAppearanceOptions,
  type PlotLayersController,
  type PlotMapHost,
} from './plotLayers';

export const BC_DEFAULT_BOUNDS: [[number, number], [number, number]] = [
  [-139.06, 48.25],
  [-114.05, 60.0],
];

export const DEFAULT_ENGINE_MIN_ZOOM = 3;
export const DEFAULT_ENGINE_MAX_ZOOM = 19;
export const DEFAULT_MAX_PARALLEL_IMAGE_REQUESTS = 16;
export const DEFAULT_MAX_TILE_CACHE_SIZE = 2048;
export const DEFAULT_MAX_TILE_CACHE_ZOOM_LEVELS = 10;
export const LIVE_BGC_ERROR_THRESHOLD = 3;
export const LIVE_BGC_ERROR_WINDOW_MS = 15_000;
export const LIVE_BGC_RETRY_DELAY_MS = 1_200;

export interface MapCursorReadout {
  lat: number;
  lon: number;
  utmZone: number | null;
  utmBand: string;
  utmEasting: number | null;
  utmNorthing: number | null;
  zoom: number;
}

export interface MapViewportSnapshot {
  zoom: number;
  bearing: number;
  pitch: number;
  center: [number, number];
  bounds: [number, number, number, number] | null;
}

export interface MapEngineRuntimeDeps {
  MapCtor?: new (options: MapOptions) => MapLibreMap;
  ProtocolCtor?: new () => { tile: Parameters<typeof addProtocol>[1]; tiles?: Map<string, unknown> };
  addProtocolFn?: typeof addProtocol;
  setWorkerUrlFn?: typeof setWorkerUrl;
  setMaxParallelImageRequestsFn?: typeof setMaxParallelImageRequests;
  workerUrl?: string;
  ResizeObserverCtor?: typeof ResizeObserver;
}

export interface CreateMapEngineOptions {
  container: HTMLElement;
  manifest?: PMTilesManifest | null;
  basemap?: MapBasemapId | LegacyMapBasemapId | string;
  visibility?: MapLayerVisibility;
  opacity?: Partial<MapLayerOpacity>;
  wmsLayer?: BCOpenMapsWMSLayerId;
  googleHybrid?: GoogleHybridConfig | null;
  pmtilesBaseUrl?: string;
  bgcCacheVersion?: string;
  isWeb?: boolean;
  includeAdminLayers?: boolean;
  liveBgcTileUrl?: string;
  liveBgcErrorThreshold?: number;
  preferLocalPmtiles?: boolean;
  glyphsUrl?: string;
  minZoom?: number;
  maxZoom?: number;
  maxParallelImageRequests?: number;
  maxTileCacheSize?: number | null;
  maxTileCacheZoomLevels?: number;
  refreshExpiredTiles?: boolean;
  cancelPendingTileRequestsWhileZooming?: boolean;
  initialBounds?: [[number, number], [number, number]] | null;
  initialCenter?: [number, number] | null;
  initialZoom?: number;
  initialFitPadding?: number | PaddingOptions;
  initialPlots?: readonly MapPlotPoint[];
  initialUtmVectors?: readonly MapUTMVectorSegment[];
  plotAppearance?: PlotAppearanceOptions;
  onLoad?: (engine: VProMapEngine) => void;
  onCursorMove?: (readout: MapCursorReadout | null) => void;
  onViewportChange?: (snapshot: MapViewportSnapshot) => void;
  onBgcHover?: (info: BGCFeatureInspectInfo | null) => void;
  onBgcClick?: (info: BGCFeatureInspectInfo) => void;
  onPlotHover?: (plot: MapPlotPoint | null, point?: MapPointLike) => void;
  onPlotClick?: (plots: MapPlotPoint[], point: MapPointLike, lngLat: [number, number]) => void;
  onLiveBgcFallback?: (active: boolean) => void;
  onMapError?: (evt: unknown) => void;
  deps?: MapEngineRuntimeDeps;
}

export interface VProMapEngine {
  readonly map: MapLibreMap;
  readonly plots: PlotLayersController;
  isAlive(): boolean;
  isLoaded(): boolean;
  setBasemap(basemapId: MapBasemapId | LegacyMapBasemapId | string, googleHybrid?: GoogleHybridConfig | null): void;
  setVisibility(visibility: MapLayerVisibility, opts?: { wmsLayer?: BCOpenMapsWMSLayerId }): void;
  setOpacity(opacity: Partial<MapLayerOpacity>): void;
  setWmsLayer(wmsLayer: BCOpenMapsWMSLayerId): void;
  promoteOverviewFallback(enabled: boolean): boolean;
  retryLiveBgc(): boolean;
  setPlots(plots: readonly MapPlotPoint[]): void;
  setActivePlot(plotNumber: string | null): void;
  setMatchedPlotIds(ids: ReadonlySet<string> | readonly string[] | null, opts?: { dimUnmatched?: boolean }): void;
  setPlotAppearance(opts: PlotAppearanceOptions): void;
  setUtmVectors(segments: readonly MapUTMVectorSegment[], visible?: boolean): void;
  setInteractionSuppressed(suppressed: boolean): void;
  queryBgcAtPoint(point: MapPointLike | [number, number], lngLat?: [number, number]): BGCFeatureInspectInfo | null;
  queryPlotsAtPoint(point: MapPointLike | [number, number], tolerancePx?: number): MapPlotPoint[];
  zoomIn(): void;
  zoomOut(): void;
  resetNorth(): void;
  flyTo(center: [number, number], zoom?: number): void;
  fitBounds(
    bounds: [[number, number], [number, number]],
    opts?: { padding?: number | PaddingOptions; maxZoom?: number; duration?: number }
  ): void;
  fitToPlots(plots?: readonly MapPlotPoint[]): void;
  getBounds(): MapBoundsLike | null;
  getViewport(): MapViewportSnapshot;
  resize(): void;
  destroy(): void;
}

let workerInitialized = false;
let protocolRegistered = false;
let activeProtocolInstance: { tiles?: Map<string, unknown> } | null = null;

export function registerSharedPMTilesProtocol(
  deps?: MapEngineRuntimeDeps,
  maxParallel = DEFAULT_MAX_PARALLEL_IMAGE_REQUESTS
): void {
  const setWorker = deps?.setWorkerUrlFn ?? setWorkerUrl;
  const workerUrl = deps?.workerUrl ?? maplibreWorkerUrl;
  const setMaxParallel = deps?.setMaxParallelImageRequestsFn ?? setMaxParallelImageRequests;
  const registerProtocol = deps?.addProtocolFn ?? addProtocol;
  const ProtocolImpl = deps?.ProtocolCtor ?? Protocol;

  if (!workerInitialized) {
    if (typeof setWorker === 'function' && workerUrl) {
      setWorker(workerUrl);
    }
    workerInitialized = true;
  }
  if (typeof setMaxParallel === 'function' && maxParallel > 0) {
    try {
      setMaxParallel(maxParallel);
    } catch {
      // Ignore if test mock omits implementation
    }
  }
  if (protocolRegistered) return;
  try {
    const protocol = new ProtocolImpl();
    activeProtocolInstance = protocol;
    registerProtocol('pmtiles', protocol.tile);
  } catch {
    // Ignore duplicate protocol registration
  }
  protocolRegistered = true;
}

export function evictSharedPMTilesCache(archiveName?: string): number {
  const tilesMap = activeProtocolInstance?.tiles;
  if (!tilesMap || typeof tilesMap.keys !== 'function') return 0;
  const target = (archiveName ?? '').trim().toLowerCase();
  let removed = 0;
  for (const key of [...tilesMap.keys()]) {
    if (!target || key.toLowerCase().includes(target)) {
      tilesMap.delete(key);
      removed += 1;
    }
  }
  return removed;
}

export function resetSharedPMTilesProtocolForTests(): void {
  workerInitialized = false;
  protocolRegistered = false;
  activeProtocolInstance = null;
}

/**
 * Computes a clean bounding box from plot points, preferring BC regional plots (47..61°N, -140..-113°W)
 * so rare out-of-province/Arctic outliers do not drag initial camera framing away from BC, while falling
 * back to broader North America (40..85°N, -170..-100°W) for non-BC / Arctic CHARS datasets.
 */
export function computePlotExtentBounds(
  plots: readonly Pick<MapPlotPoint, 'lat' | 'lon'>[]
): [[number, number], [number, number]] | null {
  const bcPts: Array<Pick<MapPlotPoint, 'lat' | 'lon'>> = [];
  const naPts: Array<Pick<MapPlotPoint, 'lat' | 'lon'>> = [];

  for (const pt of plots) {
    if (!Number.isFinite(pt.lon) || !Number.isFinite(pt.lat)) continue;
    if (pt.lat >= 47 && pt.lat <= 61 && pt.lon >= -140 && pt.lon <= -113) {
      bcPts.push(pt);
    }
    if (pt.lat >= 40 && pt.lat <= 85 && pt.lon >= -170 && pt.lon <= -100) {
      naPts.push(pt);
    }
  }

  const target = bcPts.length > 0 ? bcPts : naPts;
  if (target.length === 0) return null;

  let minLon = Infinity;
  let maxLon = -Infinity;
  let minLat = Infinity;
  let maxLat = -Infinity;
  for (const pt of target) {
    if (pt.lon < minLon) minLon = pt.lon;
    if (pt.lon > maxLon) maxLon = pt.lon;
    if (pt.lat < minLat) minLat = pt.lat;
    if (pt.lat > maxLat) maxLat = pt.lat;
  }

  if (Math.abs(maxLon - minLon) < 0.008 && Math.abs(maxLat - minLat) < 0.008) {
    return [
      [minLon - 0.12, minLat - 0.08],
      [maxLon + 0.12, maxLat + 0.08],
    ];
  }
  return [
    [minLon, minLat],
    [maxLon, maxLat],
  ];
}

/**
 * Queries BGC unit attributes across BOTH high-zoom live/full-res (`bgc-zones-fill`)
 * and low-zoom/fallback overview (`bgc-overview-fill`) layers continuously from z3..z22.
 */
export function queryBgcFeatureAtPoint(
  map:
    | {
        getLayer?: (id: string) => unknown;
        queryRenderedFeatures?: (
          point: PointLike,
          options?: { layers?: string[] }
        ) => Array<{ properties?: Record<string, unknown> | null }>;
      }
    | null
    | undefined,
  point: MapPointLike | [number, number],
  lngLat?: [number, number]
): BGCFeatureInspectInfo | null {
  if (!map || typeof map.queryRenderedFeatures !== 'function') return null;
  const candidateLayers = [MAP_LAYER_IDS.bgcZonesFill, MAP_LAYER_IDS.bgcOverviewFill].filter((id) =>
    typeof map.getLayer === 'function' ? Boolean(map.getLayer(id)) : true
  );
  if (candidateLayers.length === 0) return null;

  const queryPt: [number, number] = Array.isArray(point) ? point : [point.x, point.y];
  try {
    const feats = map.queryRenderedFeatures(queryPt, { layers: candidateLayers }) ?? [];
    for (const feat of feats) {
      if (!feat?.properties) continue;
      const info = extractBGCFeatureInfo(feat.properties, lngLat);
      if (info) return info;
    }
  } catch {
    return null;
  }
  return null;
}

function isLiveBgcTileError(evt: unknown): boolean {
  if (!evt || typeof evt !== 'object') return false;
  const rec = evt as Record<string, unknown>;
  const errObj = rec.error as Record<string, unknown> | Error | undefined;
  const status =
    typeof (errObj as Record<string, unknown> | undefined)?.status === 'number'
      ? Number((errObj as Record<string, unknown>).status)
      : typeof rec.status === 'number'
        ? Number(rec.status)
        : 0;
  // Ignore benign empty-tile / out-of-bounds 204/404 responses so they never trip offline fallback.
  if (status === 204 || status === 404) return false;
  const msg = errObj instanceof Error ? errObj.message : typeof errObj?.message === 'string' ? errObj.message : '';
  if (/\b(?:status\s*[:=]?\s*)?(?:204|404)\b/i.test(msg)) return false;
  const sourceId = typeof rec.sourceId === 'string' ? rec.sourceId : '';
  if (sourceId === MAP_SOURCE_IDS.bgcLive) return true;
  const url =
    typeof (errObj as Record<string, unknown> | undefined)?.url === 'string'
      ? String((errObj as Record<string, unknown>).url)
      : typeof rec.url === 'string'
        ? rec.url
        : '';
  return /\/bgc-tiles\/|tileserver\.thebeczone\.ca|BC_BGC_v13_26/i.test(`${url} ${msg}`);
}

/**
 * Creates a shared MapLibre GL JS v6 map engine for VPro Desktop and Web with:
 * - Zero-setStyle basemap & overlay updates
 * - Seamless 2-tier BGC stack with automatic offline overview fallback
 * - Native GPU plot layers, clustering, color-by, and overlap queries
 * - Single-shot initial camera fit, ResizeObserver, live cursor Lat/Lon + NAD83 UTM readout
 */
export function createMapEngine(options: CreateMapEngineOptions): VProMapEngine {
  const deps = options.deps;
  const maxParallel = options.maxParallelImageRequests ?? DEFAULT_MAX_PARALLEL_IMAGE_REQUESTS;
  registerSharedPMTilesProtocol(deps, maxParallel);

  let currentBasemap: MapBasemapId | LegacyMapBasemapId | string = options.basemap ?? resolveInitialBasemap();
  let currentVisibility: MapLayerVisibility = { ...INITIAL_LAYER_VISIBILITY, ...(options.visibility ?? {}) };
  let currentOpacity: MapLayerOpacity = { ...INITIAL_LAYER_OPACITY, ...(options.opacity ?? {}) };
  let currentWmsLayer: BCOpenMapsWMSLayerId = options.wmsLayer ?? DEFAULT_BC_WMS_LAYER;
  let currentGoogleHybrid: GoogleHybridConfig | null | undefined = options.googleHybrid;
  let liveBgcFallbackActive = false;
  const liveBgcErrorThreshold = Math.max(1, Math.floor(options.liveBgcErrorThreshold ?? LIVE_BGC_ERROR_THRESHOLD));
  let liveBgcErrorCount = 0;
  let liveBgcFirstErrorAt = 0;
  let liveBgcRetryTimer: ReturnType<typeof setTimeout> | null = null;
  let liveBgcRetryAttempted = false;
  let interactionSuppressed = false;
  let alive = true;
  let loaded = false;

  const initialStyle: StyleSpecification = buildUnifiedMapStyle({
    manifest: options.manifest,
    visibility: currentVisibility,
    basemap: currentBasemap,
    wmsLayer: currentWmsLayer,
    opacity: currentOpacity,
    pmtilesBaseUrl: options.pmtilesBaseUrl,
    bgcCacheVersion: options.bgcCacheVersion,
    googleHybrid: currentGoogleHybrid,
    isWeb: options.isWeb,
    includeAdminLayers: options.includeAdminLayers,
    liveBgcTileUrl: options.liveBgcTileUrl,
    preferLocalPmtiles: options.preferLocalPmtiles,
    glyphsUrl: options.glyphsUrl,
  });

  const derivedBounds =
    options.initialBounds ??
    (!options.initialCenter && options.initialPlots && options.initialPlots.length > 0
      ? computePlotExtentBounds(options.initialPlots)
      : null);

  const mapOptions: MapOptions = {
    container: options.container,
    style: initialStyle,
    minZoom: options.minZoom ?? DEFAULT_ENGINE_MIN_ZOOM,
    maxZoom: options.maxZoom ?? DEFAULT_ENGINE_MAX_ZOOM,
    fadeDuration: 0,
    refreshExpiredTiles: options.refreshExpiredTiles ?? false,
    cancelPendingTileRequestsWhileZooming: options.cancelPendingTileRequestsWhileZooming ?? false,
    maxTileCacheZoomLevels: options.maxTileCacheZoomLevels ?? DEFAULT_MAX_TILE_CACHE_ZOOM_LEVELS,
    maxTileCacheSize: options.maxTileCacheSize === undefined ? DEFAULT_MAX_TILE_CACHE_SIZE : options.maxTileCacheSize,
    attributionControl: { compact: true },
    pitch: currentVisibility.hillshade3D ? 45 : 0,
    bearing: 0,
    ...(derivedBounds
      ? {
          bounds: derivedBounds as LngLatBoundsLike,
          fitBoundsOptions: {
            padding: options.initialFitPadding ?? 42,
            maxZoom: 11,
          },
        }
      : options.initialCenter
        ? {
            center: options.initialCenter,
            zoom: options.initialZoom ?? 9.5,
          }
        : {
            bounds: BC_DEFAULT_BOUNDS as LngLatBoundsLike,
            fitBoundsOptions: { padding: 24 },
          }),
  };

  const MapCtor = deps?.MapCtor ?? MapLibreMap;
  const map = new MapCtor(mapOptions);
  const adminMaxZoom = options.manifest?.archives?.['bc-admin-ecosections-districts.pmtiles']?.maxZoom;
  registerMapStyleAdminConfig(map, {
    pmtilesBaseUrl: options.pmtilesBaseUrl,
    adminMaxZoom: adminMaxZoom && adminMaxZoom > 0 ? adminMaxZoom : 6,
    includeAdminLayers: options.includeAdminLayers !== false,
    darkSurface:
      Boolean(currentVisibility.hillshade3D) ||
      initialStyle.layers.some(
        (l) =>
          l.id === MAP_LAYER_IDS.oceanBackground &&
          l.paint &&
          (l.paint as Record<string, unknown>)['background-color'] === '#002244'
      ),
  });
  const styleHost = map as unknown as MapStyleHost;
  const plotHost = map as unknown as PlotMapHost;

  const plotController = createPlotLayersController(plotHost, {
    colorBy: options.plotAppearance?.colorBy as PlotColorMode | undefined,
    clusterPlots: options.plotAppearance?.clusterPlots,
    showUtmVectors: options.plotAppearance?.showUtmVectors ?? currentVisibility.discrepancyVectors,
    clusterMaxZoom: options.plotAppearance?.clusterMaxZoom,
    clusterRadius: options.plotAppearance?.clusterRadius,
  });

  let pendingPlots: readonly MapPlotPoint[] | null = options.initialPlots ?? null;
  let pendingUtmVectors: readonly MapUTMVectorSegment[] | null = options.initialUtmVectors ?? null;
  let pendingUtmVisible: boolean | undefined;
  let pendingActivePlot: string | null | undefined;
  let pendingMatched: {
    ids: ReadonlySet<string> | readonly string[] | null;
    opts?: { dimUnmatched?: boolean };
  } | null = null;
  let pendingAppearance: PlotAppearanceOptions | null = null;
  let pendingBasemapSwap = false;
  let pendingOverlaySync = false;
  let pendingOpacitySync = false;

  function readViewport(): MapViewportSnapshot {
    const zoom = typeof map.getZoom === 'function' ? map.getZoom() : 4.8;
    const bearing = typeof map.getBearing === 'function' ? map.getBearing() : 0;
    const pitch = typeof map.getPitch === 'function' ? map.getPitch() : 0;
    const c = typeof map.getCenter === 'function' ? map.getCenter() : { lng: -124.8, lat: 54.2 };
    let bounds: [number, number, number, number] | null = null;
    if (typeof map.getBounds === 'function') {
      try {
        const b = map.getBounds();
        bounds = [b.getWest(), b.getSouth(), b.getEast(), b.getNorth()];
      } catch {
        bounds = null;
      }
    }
    return {
      zoom,
      bearing,
      pitch,
      center: [c.lng, c.lat],
      bounds,
    };
  }

  let lastBgcHoverKey = '';
  let lastPlotHoverKey = '';

  function setCanvasCursor(cursor: string): void {
    if (typeof map.getCanvas !== 'function') return;
    try {
      const canvas = map.getCanvas();
      if (canvas?.style) canvas.style.cursor = cursor;
    } catch {
      // Ignore in headless mocks
    }
  }

  map.on('load', () => {
    if (!alive) return;
    loaded = true;
    if (pendingBasemapSwap) {
      pendingBasemapSwap = false;
      swapBasemapIncremental(styleHost, currentBasemap, {
        googleHybrid: currentGoogleHybrid,
        hillshade3D: currentVisibility.hillshade3D,
      });
    }
    if (pendingOverlaySync) {
      pendingOverlaySync = false;
      syncOverlaysIncremental(styleHost, currentVisibility, {
        wmsLayer: currentWmsLayer,
        opacity: currentOpacity,
        liveBgcUnavailable: liveBgcFallbackActive,
      });
    }
    if (pendingOpacitySync) {
      pendingOpacitySync = false;
      applyAllOpacities(styleHost, currentOpacity);
    }
    plotController.ensureMounted();
    if (pendingPlots) {
      plotController.setPlotData(pendingPlots);
      pendingPlots = null;
    }
    if (pendingMatched) {
      plotController.setMatchedPlotIds(pendingMatched.ids, pendingMatched.opts);
      pendingMatched = null;
    }
    if (pendingActivePlot !== undefined) {
      plotController.setActivePlot(pendingActivePlot);
      pendingActivePlot = undefined;
    }
    if (pendingAppearance) {
      plotController.setPlotAppearance(pendingAppearance);
      pendingAppearance = null;
    }
    if (pendingUtmVectors) {
      plotController.setUtmVectors(pendingUtmVectors, pendingUtmVisible ?? currentVisibility.discrepancyVectors);
      pendingUtmVectors = null;
      pendingUtmVisible = undefined;
    }
    options.onViewportChange?.(readViewport());
    options.onLoad?.(engine);
  });

  let cameraMoving = false;
  let mouseMoveRafId: number | null = null;
  let pendingMouseMove: { point: MapPointLike; lngLat: { lng: number; lat: number } } | null = null;
  let viewportRafId: number | null = null;

  const processMouseMove = (rec: { point: MapPointLike; lngLat: { lng: number; lat: number } }) => {
    if (!alive) return;
    const lat = rec.lngLat.lat;
    const lon = rec.lngLat.lng;
    const zoom = typeof map.getZoom === 'function' ? map.getZoom() : 5;
    const utm = latLonToNAD83UTM(lat, lon);
    options.onCursorMove?.({
      lat,
      lon,
      utmZone: utm?.zone ?? null,
      utmBand: utm?.band ?? '',
      utmEasting: utm ? Math.round(utm.easting) : null,
      utmNorthing: utm ? Math.round(utm.northing) : null,
      zoom,
    });

    if (interactionSuppressed || cameraMoving) return;

    // 1. Check plot / cluster hover for crisp pointer cursor & tooltip
    const hoveredPlots = plotController.queryPlotsAtPoint(rec.point, 5);
    const hoveredPlot = hoveredPlots[0] ?? null;
    let overCluster = false;
    if (!hoveredPlot && typeof map.queryRenderedFeatures === 'function' && map.getLayer(PLOT_LAYER_IDS.clusters)) {
      const clusters = map.queryRenderedFeatures([rec.point.x, rec.point.y], { layers: [PLOT_LAYER_IDS.clusters] });
      overCluster = Boolean(clusters && clusters.length > 0);
    }
    setCanvasCursor(hoveredPlot || overCluster ? 'pointer' : '');
    const nextPlotKey = hoveredPlot ? hoveredPlot.plotNumber : '';
    if (nextPlotKey !== lastPlotHoverKey) {
      lastPlotHoverKey = nextPlotKey;
      options.onPlotHover?.(hoveredPlot, rec.point);
    }

    // 2. Query BGC across both live/full-res and overview layers
    const lngLatRounded: [number, number] = [Math.round(lon * 1e5) / 1e5, Math.round(lat * 1e5) / 1e5];
    const bgcInfo = queryBgcFeatureAtPoint(map, rec.point, lngLatRounded);
    const nextBgcKey = bgcInfo ? `${bgcInfo.bgcUnit}|${bgcInfo.zone}` : '';
    if (nextBgcKey !== lastBgcHoverKey) {
      lastBgcHoverKey = nextBgcKey;
      options.onBgcHover?.(bgcInfo);
    }
  };

  map.on('mousemove', (evt: unknown) => {
    if (!alive) return;
    const rec = evt as { point?: MapPointLike; lngLat?: { lng: number; lat: number } } | undefined;
    if (!rec?.lngLat || !rec?.point) return;
    if (typeof requestAnimationFrame === 'function') {
      pendingMouseMove = { point: rec.point, lngLat: rec.lngLat };
      if (mouseMoveRafId === null) {
        mouseMoveRafId = requestAnimationFrame(() => {
          mouseMoveRafId = null;
          const next = pendingMouseMove;
          pendingMouseMove = null;
          if (next) processMouseMove(next);
        });
      }
    } else {
      processMouseMove({ point: rec.point, lngLat: rec.lngLat });
    }
  });

  map.on('mouseout', () => {
    if (!alive) return;
    pendingMouseMove = null;
    if (mouseMoveRafId !== null && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(mouseMoveRafId);
      mouseMoveRafId = null;
    }
    options.onCursorMove?.(null);
    if (lastBgcHoverKey) {
      lastBgcHoverKey = '';
      options.onBgcHover?.(null);
    }
    if (lastPlotHoverKey) {
      lastPlotHoverKey = '';
      options.onPlotHover?.(null);
    }
    if (!interactionSuppressed) setCanvasCursor('');
  });

  map.on('click', (evt: unknown) => {
    if (!alive || interactionSuppressed) return;
    const rec = evt as { point?: MapPointLike; lngLat?: { lng: number; lat: number } } | undefined;
    if (!rec?.point || !rec?.lngLat) return;
    const clickPoint = rec.point;
    const lngLat: [number, number] = [Math.round(rec.lngLat.lng * 1e6) / 1e6, Math.round(rec.lngLat.lat * 1e6) / 1e6];

    void (async () => {
      const expanded = await plotController.expandClusterAtPoint(clickPoint);
      if (expanded || !alive || interactionSuppressed) return;

      const hits = plotController.queryPlotsAtPoint(clickPoint);
      if (hits.length > 0) {
        options.onPlotClick?.(hits, clickPoint, lngLat);
        return;
      }

      const bgc = queryBgcFeatureAtPoint(map, clickPoint, [
        Math.round(rec.lngLat!.lng * 1e5) / 1e5,
        Math.round(rec.lngLat!.lat * 1e5) / 1e5,
      ]);
      if (bgc) {
        options.onBgcClick?.(bgc);
      }
    })();
  });

  const emitViewportNow = () => {
    if (!alive) return;
    options.onViewportChange?.(readViewport());
  };
  const emitViewportThrottled = () => {
    if (!alive) return;
    if (typeof requestAnimationFrame === 'function') {
      if (viewportRafId === null) {
        viewportRafId = requestAnimationFrame(() => {
          viewportRafId = null;
          emitViewportNow();
        });
      }
    } else {
      emitViewportNow();
    }
  };
  map.on('movestart', () => {
    cameraMoving = true;
  });
  map.on('move', emitViewportThrottled);
  map.on('moveend', () => {
    cameraMoving = false;
    if (viewportRafId !== null && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(viewportRafId);
      viewportRafId = null;
    }
    emitViewportNow();
  });
  map.on('rotate', emitViewportThrottled);
  map.on('pitch', emitViewportThrottled);

  function clearLiveBgcRetryTimer(): void {
    if (liveBgcRetryTimer !== null) {
      clearTimeout(liveBgcRetryTimer);
      liveBgcRetryTimer = null;
    }
  }

  function resetLiveBgcErrorStreak(): void {
    liveBgcErrorCount = 0;
    liveBgcFirstErrorAt = 0;
    liveBgcRetryAttempted = false;
    clearLiveBgcRetryTimer();
  }

  function refreshLiveBgcTiles(): void {
    const liveSrc = map.getSource?.(MAP_SOURCE_IDS.bgcLive) as
      { tiles?: string[]; setTiles?: (tiles: string[]) => void } | undefined;
    if (liveSrc && typeof liveSrc.setTiles === 'function' && Array.isArray(liveSrc.tiles) && liveSrc.tiles.length > 0) {
      liveSrc.setTiles([...liveSrc.tiles]);
    }
  }

  map.on('sourcedata', (evt: unknown) => {
    if (!alive || !evt || typeof evt !== 'object') return;
    const rec = evt as { sourceId?: string; isSourceLoaded?: boolean; tile?: { state?: string } };
    if (rec.sourceId === MAP_SOURCE_IDS.bgcLive && (rec.isSourceLoaded || rec.tile?.state === 'loaded')) {
      resetLiveBgcErrorStreak();
    }
  });

  map.on('error', (evt: unknown) => {
    if (!alive) return;
    if (!liveBgcFallbackActive && isLiveBgcTileError(evt)) {
      const now = Date.now();
      if (liveBgcFirstErrorAt === 0 || now - liveBgcFirstErrorAt > LIVE_BGC_ERROR_WINDOW_MS) {
        liveBgcFirstErrorAt = now;
        liveBgcErrorCount = 1;
      } else {
        liveBgcErrorCount += 1;
      }
      if (liveBgcErrorCount >= liveBgcErrorThreshold) {
        clearLiveBgcRetryTimer();
        const promoted = promoteOverviewBgcFallback(styleHost, true, currentVisibility);
        if (promoted) {
          liveBgcFallbackActive = true;
          options.onLiveBgcFallback?.(true);
        }
      } else if (!liveBgcRetryAttempted && liveBgcRetryTimer === null) {
        // Transient single tile hiccup right after boot: retry briefly before ever tripping offline fallback.
        liveBgcRetryAttempted = true;
        liveBgcRetryTimer = setTimeout(() => {
          liveBgcRetryTimer = null;
          if (!alive || liveBgcFallbackActive || liveBgcErrorCount === 0) return;
          refreshLiveBgcTiles();
        }, LIVE_BGC_RETRY_DELAY_MS);
      }
    }
    options.onMapError?.(evt);
  });

  // ResizeObserver keeps full-bleed map crisp across sidebar/drawer/fullscreen transitions
  let resizeObserver: ResizeObserver | null = null;
  let resizeRafId: number | null = null;
  const ResizeObsCtor =
    deps?.ResizeObserverCtor ?? (typeof ResizeObserver !== 'undefined' ? ResizeObserver : undefined);
  if (ResizeObsCtor && options.container) {
    resizeObserver = new ResizeObsCtor(() => {
      if (!alive) return;
      if (typeof requestAnimationFrame === 'function') {
        if (resizeRafId !== null) cancelAnimationFrame(resizeRafId);
        resizeRafId = requestAnimationFrame(() => {
          resizeRafId = null;
          if (alive && typeof map.resize === 'function') map.resize();
        });
      } else if (typeof map.resize === 'function') {
        map.resize();
      }
    });
    resizeObserver.observe(options.container);
  }

  const engine: VProMapEngine = {
    map,
    plots: plotController,
    isAlive: () => alive,
    isLoaded: () => loaded,

    setBasemap(basemapId, googleHybrid) {
      currentBasemap = basemapId;
      if (googleHybrid !== undefined) currentGoogleHybrid = googleHybrid;
      if (!loaded) {
        pendingBasemapSwap = true;
        return;
      }
      swapBasemapIncremental(styleHost, currentBasemap, {
        googleHybrid: currentGoogleHybrid,
        hillshade3D: currentVisibility.hillshade3D,
      });
    },

    setVisibility(visibility, opts) {
      const prev3D = currentVisibility.hillshade3D;
      currentVisibility = { ...visibility };
      if (opts?.wmsLayer) currentWmsLayer = opts.wmsLayer;
      if (!loaded) {
        pendingOverlaySync = true;
        pendingAppearance = { ...(pendingAppearance ?? {}), showUtmVectors: currentVisibility.discrepancyVectors };
        return;
      }
      syncOverlaysIncremental(styleHost, currentVisibility, {
        wmsLayer: currentWmsLayer,
        opacity: currentOpacity,
        liveBgcUnavailable: liveBgcFallbackActive,
      });
      plotController.setPlotAppearance({ showUtmVectors: currentVisibility.discrepancyVectors });
      if (prev3D !== currentVisibility.hillshade3D && typeof map.easeTo === 'function') {
        map.easeTo({ pitch: currentVisibility.hillshade3D ? 45 : 0, duration: 350 });
      }
    },

    setOpacity(opacity) {
      currentOpacity = { ...currentOpacity, ...opacity };
      if (!loaded) {
        pendingOpacitySync = true;
        return;
      }
      applyAllOpacities(styleHost, currentOpacity);
    },

    setWmsLayer(wmsLayer) {
      currentWmsLayer = wmsLayer;
      if (!loaded) {
        pendingOverlaySync = true;
        return;
      }
      syncOverlaysIncremental(styleHost, currentVisibility, {
        wmsLayer: currentWmsLayer,
        opacity: currentOpacity,
        liveBgcUnavailable: liveBgcFallbackActive,
      });
    },

    promoteOverviewFallback(enabled) {
      if (!enabled) resetLiveBgcErrorStreak();
      else clearLiveBgcRetryTimer();
      const ok = promoteOverviewBgcFallback(styleHost, enabled, currentVisibility);
      if (ok) {
        liveBgcFallbackActive = enabled;
        options.onLiveBgcFallback?.(enabled);
      }
      return ok;
    },

    retryLiveBgc() {
      resetLiveBgcErrorStreak();
      const ok = promoteOverviewBgcFallback(styleHost, false, currentVisibility);
      if (ok) {
        liveBgcFallbackActive = false;
        options.onLiveBgcFallback?.(false);
      }
      refreshLiveBgcTiles();
      return ok;
    },

    setPlots(plots) {
      if (!loaded) {
        pendingPlots = plots;
        return;
      }
      plotController.setPlotData(plots);
    },

    setActivePlot(plotNumber) {
      if (!loaded) {
        pendingActivePlot = plotNumber;
        return;
      }
      plotController.setActivePlot(plotNumber);
    },

    setMatchedPlotIds(ids, opts) {
      if (!loaded) {
        pendingMatched = { ids, opts };
        return;
      }
      plotController.setMatchedPlotIds(ids, opts);
    },

    setPlotAppearance(opts) {
      if (!loaded) {
        pendingAppearance = { ...(pendingAppearance ?? {}), ...opts };
        return;
      }
      plotController.setPlotAppearance(opts);
    },

    setUtmVectors(segments, visible) {
      if (!loaded) {
        pendingUtmVectors = segments;
        pendingUtmVisible = visible;
        return;
      }
      plotController.setUtmVectors(segments, visible);
    },

    setInteractionSuppressed(suppressed) {
      interactionSuppressed = suppressed;
      if (suppressed && lastPlotHoverKey) {
        lastPlotHoverKey = '';
        options.onPlotHover?.(null);
      }
    },

    queryBgcAtPoint(point, lngLat) {
      return queryBgcFeatureAtPoint(map, point, lngLat);
    },

    queryPlotsAtPoint(point, tolerancePx) {
      return plotController.queryPlotsAtPoint(point, tolerancePx);
    },

    zoomIn() {
      if (typeof map.zoomIn === 'function') map.zoomIn({ duration: 160 });
    },

    zoomOut() {
      if (typeof map.zoomOut === 'function') map.zoomOut({ duration: 160 });
    },

    resetNorth() {
      if (typeof map.easeTo === 'function') map.easeTo({ bearing: 0, pitch: 0, duration: 240 });
    },

    flyTo(center, zoom = 12) {
      if (typeof map.flyTo === 'function') {
        map.flyTo({ center, zoom, duration: 420 });
      } else if (typeof map.jumpTo === 'function') {
        map.jumpTo({ center, zoom });
      }
    },

    fitBounds(bounds, opts) {
      if (typeof map.fitBounds === 'function') {
        map.fitBounds(bounds as LngLatBoundsLike, {
          padding: opts?.padding ?? 42,
          maxZoom: opts?.maxZoom ?? 11,
          duration: opts?.duration ?? 300,
        });
      }
    },

    fitToPlots(plots) {
      const target = plots ?? plotController.getPlots();
      const bounds = computePlotExtentBounds(target) ?? BC_DEFAULT_BOUNDS;
      engine.fitBounds(bounds);
    },

    getBounds() {
      if (typeof map.getBounds !== 'function') return null;
      try {
        return map.getBounds() as MapBoundsLike;
      } catch {
        return null;
      }
    },

    getViewport: readViewport,

    resize() {
      if (alive && typeof map.resize === 'function') map.resize();
    },

    destroy() {
      if (!alive) return;
      alive = false;
      pendingMouseMove = null;
      clearLiveBgcRetryTimer();
      if (typeof cancelAnimationFrame === 'function') {
        if (mouseMoveRafId !== null) {
          cancelAnimationFrame(mouseMoveRafId);
          mouseMoveRafId = null;
        }
        if (viewportRafId !== null) {
          cancelAnimationFrame(viewportRafId);
          viewportRafId = null;
        }
        if (resizeRafId !== null) {
          cancelAnimationFrame(resizeRafId);
          resizeRafId = null;
        }
      }
      if (resizeObserver) {
        resizeObserver.disconnect();
        resizeObserver = null;
      }
      if (typeof map.remove === 'function') {
        map.remove();
      }
    },
  };

  return engine;
}
