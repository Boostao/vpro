export {
  formatLatLonDD,
  formatNAD83UTM,
  latLonToNAD83UTM,
  nad83UTMToLatLon,
  parseCoordinateQuery,
  utmCentralMeridianDeg,
  utmZoneBandLetter,
  utmZoneForLon,
} from './nad83Utm';
export type { LatLonCoord, NAD83UTMCoord, ParsedCoordinateQuery } from './nad83Utm';

export {
  MAP_PREFS_SCHEMA_VERSION,
  MAP_PREFS_STORAGE_KEY,
  createDefaultMapPrefs,
  loadMapPrefs,
  resetMapPrefs,
  sanitizeMapPrefs,
  saveMapPrefs,
} from './mapPrefs';
export type { MapPrefsStorageLike, MapUserPreferences, PlotColorMode } from './mapPrefs';

export {
  BC_WMS_MAX_ZOOM,
  BEC_ZONE_PALETTE,
  BGC_LABELS_MIN_ZOOM,
  BGC_LABEL_TEXT_PADDING,
  BGC_OVERVIEW_FALLBACK_MAX_ZOOM,
  BGC_OVERVIEW_HANDOFF_ZOOM,
  DESKTOP_LIVE_BGC_MAX_ZOOM,
  MAP_LAYER_IDS,
  MAP_SOURCE_IDS,
  OFFLINE_GLYPHS_URL,
  VPRO_FONT_BOLD,
  VPRO_FONT_REGULAR,
  WEB_LIVE_BGC_MAX_ZOOM,
  applyAllOpacities,
  buildBECZoneMatchExpression,
  buildForestRegionMatchExpression,
  buildOfflineGraticuleGeoJSON,
  buildPMTilesVectorSourceSpec,
  buildUnifiedMapStyle,
  isSameOriginPMTilesBaseUrl,
  promoteOverviewBgcFallback,
  registerMapStyleAdminConfig,
  resolvePMTilesArchiveUrl,
  resolvePMTilesTileUrlTemplate,
  swapBasemapIncremental,
  swapBgcSourceIncremental,
  syncOverlaysIncremental,
} from './mapStyleBuilder';
export type { MapStyleHost, UnifiedMapStyleOptions } from './mapStyleBuilder';

export {
  AUTO_CLUSTER_MAX_ZOOM,
  AUTO_CLUSTER_PLOT_THRESHOLD,
  AUTO_CLUSTER_RADIUS,
  DEFAULT_CLUSTER_MAX_ZOOM,
  DEFAULT_CLUSTER_RADIUS,
  PLOT_LAYER_IDS,
  PLOT_SOURCE_IDS,
  SITE_UNIT_PALETTE,
  UNASSIGNED_SITE_UNIT_COLOR,
  buildPlotCircleColorExpression,
  buildPlotsFeatureCollection,
  buildUtmVectorsFeatureCollection,
  createPlotLayersController,
  expandClusterAtPoint,
  getSiteUnitColor,
  queryPlotsAtPoint,
} from './plotLayers';
export type {
  GeoJSONSourceLike,
  MapPlotPoint,
  MapPointLike,
  MapUTMVectorSegment,
  PlotAppearanceOptions,
  PlotLayersController,
  PlotMapHost,
} from './plotLayers';

export {
  BC_DEFAULT_BOUNDS,
  DEFAULT_ENGINE_MAX_ZOOM,
  DEFAULT_ENGINE_MIN_ZOOM,
  DEFAULT_MAX_PARALLEL_IMAGE_REQUESTS,
  DEFAULT_MAX_TILE_CACHE_SIZE,
  DEFAULT_MAX_TILE_CACHE_ZOOM_LEVELS,
  LIVE_BGC_ERROR_THRESHOLD,
  LIVE_BGC_ERROR_WINDOW_MS,
  LIVE_BGC_RETRY_DELAY_MS,
  computePlotExtentBounds,
  createMapEngine,
  evictSharedPMTilesCache,
  queryBgcFeatureAtPoint,
  registerSharedPMTilesProtocol,
  resetSharedPMTilesProtocolForTests,
} from './mapEngine';
export type {
  CreateMapEngineOptions,
  MapCursorReadout,
  MapEngineRuntimeDeps,
  MapViewportSnapshot,
  VProMapEngine,
} from './mapEngine';
