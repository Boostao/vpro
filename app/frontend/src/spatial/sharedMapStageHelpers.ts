import { Popup, type Map as MapLibreMap, type PaddingOptions, type VectorTileSource } from 'maplibre-gl';
import type { Snippet } from 'svelte';
import type { PMTilesManifest } from '../../bindings/github.com/boostao/vpro/app';
import * as base from './geospatialBasemaps';
import type { BGCFeatureInspectInfo, MapBoundsLike } from './geospatialBgcCatalog';
import { DEFAULT_LIVE_BGC_TILE_URL, DESKTOP_BGC_TILE_URL } from './geospatialBgcCatalog';
import * as draw from './draw/drawKit';
import * as eng from './engine/engineKit';
import type { DroppedPinInfo, OverlapPlotItem, SearchPlotOption } from './overlays/overlayTypes';

export interface PinEnrichmentResult {
  bgcUnit?: string;
  zoneName?: string;
  ecosection?: string;
  district?: string;
  ntsSheet?: string;
}

export interface SharedMapVisualState {
  basemap: base.MapBasemapId;
  visibility: base.MapLayerVisibility;
  opacity: base.MapLayerOpacity;
  wmsLayer: base.BCOpenMapsWMSLayerId;
  clusterPlots: boolean;
  colorBy: eng.PlotColorMode;
  isOffline: boolean;
  liveBgcFallbackActive: boolean;
}

export interface SharedMapViewportEvent extends eng.MapViewportSnapshot {
  viewportPlotCount: number;
}

export interface SharedMapStageProps {
  plots: readonly eng.MapPlotPoint[];
  activePlotNumber?: string;
  matchedPlotNumbers?: ReadonlySet<string> | null;
  isFiltered?: boolean;
  utmVectors?: readonly eng.MapUTMVectorSegment[];
  manifest?: PMTilesManifest | null;
  pmtilesBaseUrl?: string;
  bgcCacheVersion?: string;
  googleHybridConfig?: base.GoogleHybridConfig | null;
  isWebMode?: boolean;
  showAdminBoundaries?: boolean;
  showWmsOverlay?: boolean;
  showDiscrepancyVectors?: boolean;
  show3DTilt?: boolean;
  searchPlaceholder?: string;
  distinctZones?: string[];
  zoneFilter?: string;
  plotSearch?: string;
  applySelectionLabel?: string;
  exportLabel?: string;
  exportDisabled?: boolean;
  refreshing?: boolean;
  initialBounds?: [[number, number], [number, number]] | null;
  initialCenter?: [number, number] | null;
  initialZoom?: number;
  deferInitialFit?: boolean;
  deferEngineMount?: boolean;
  dataTestId?: string;
  ariaLabel?: string;
  onSelectPlot?: (plot: eng.MapPlotPoint) => void;
  onDrawStateChange?: (state: draw.DrawControllerState) => void;
  onApplySelection?: (state: draw.DrawControllerState) => void;
  onOpenOfflineSync?: () => void;
  onOpenCustomTiles?: () => void;
  onEnrichPin?: (lat: number, lon: number) => Promise<PinEnrichmentResult | null>;
  onRefresh?: () => void;
  onExport?: () => void;
  onViewportChange?: (snapshot: SharedMapViewportEvent) => void;
  onWarning?: (message: string) => void;
  onError?: (message: string) => void;
  onStateSync?: (state: SharedMapVisualState) => void;
  onWarmDesktopBgcCache?: () => Promise<void> | void;
  leftOverlay?: Snippet;
  rightOverlay?: Snippet;
  bottomOverlay?: Snippet;
  headerActions?: Snippet;
  alertOverlay?: Snippet;
}

export interface SharedMapStageHandle {
  fitToBounds(
    bounds: [[number, number], [number, number]],
    opts?: { padding?: number | PaddingOptions; maxZoom?: number; duration?: number }
  ): void;
  fitToPlots(targetPlots?: readonly eng.MapPlotPoint[]): void;
  flyToPlot(plotNumber: string, zoom?: number): boolean;
  flyToCoordinate(lat: number, lon: number, opts?: { zoom?: number; dropPin?: boolean; label?: string }): void;
  loadRectangleBBox(bbox: draw.RectangleBBox, opts?: { replaceSelection?: boolean }): string | null;
  loadPolygonRing(
    ring: ReadonlyArray<draw.LonLat>,
    opts?: { replaceSelection?: boolean; mode?: 'polygon' | 'rectangle' }
  ): string | null;
  clearDrawShapes(): void;
  clearAllDraw(): void;
  setDrawMode(mode: draw.DrawToolMode): void;
  getMapBounds(): MapBoundsLike | null;
  setBasemap(
    basemapId: base.MapBasemapId | base.LegacyMapBasemapId | string,
    nextGoogleHybrid?: base.GoogleHybridConfig | null
  ): void;
  setVisibility(next: Partial<base.MapLayerVisibility>, opts?: { wmsLayer?: base.BCOpenMapsWMSLayerId }): void;
  evictPMTilesCache(archiveName?: string): number;
  reloadBgcLayer(nextCacheVersion?: string): void;
  retryLiveBgc?(): boolean;
  getDrawState(): draw.DrawControllerState;
}

export interface BgcReloadContext {
  bgcCacheVersion?: string;
  isWebMode?: boolean;
  manifest?: PMTilesManifest | null;
  pmtilesBaseUrl?: string;
  visibility: base.MapLayerVisibility;
  basemap: base.MapBasemapId;
  wmsLayer: base.BCOpenMapsWMSLayerId;
  opacity: base.MapLayerOpacity;
  googleHybrid?: base.GoogleHybridConfig | null;
  includeAdminLayers?: boolean;
}

export function maskInitialVisibility(
  raw: base.MapLayerVisibility,
  flags: { showAdminBoundaries: boolean; showWmsOverlay: boolean; show3DTilt: boolean; showDiscrepancyVectors: boolean }
): base.MapLayerVisibility {
  return {
    ...raw,
    forestRegions: flags.showAdminBoundaries ? raw.forestRegions : false,
    ecosections: flags.showAdminBoundaries ? raw.ecosections : false,
    nrDistricts: flags.showAdminBoundaries ? raw.nrDistricts : false,
    bcOpenMapsWMS: flags.showWmsOverlay ? raw.bcOpenMapsWMS : false,
    hillshade3D: flags.show3DTilt ? raw.hillshade3D : false,
    discrepancyVectors: flags.showDiscrepancyVectors ? raw.discrepancyVectors : false,
  };
}

export function createEmptyDrawState(): draw.DrawControllerState {
  return {
    mode: 'idle',
    shapeCount: 0,
    selectionShapeCount: 0,
    selectedId: null,
    areaKm2: null,
    distanceMeters: null,
    radiusMeters: null,
    matchedPlotCount: 0,
    instruction: draw.getDrawInstruction('idle', 0, null),
    canUndo: false,
    canRedo: false,
    isRectangleOnly: false,
    selectionPolygons: [],
    rectangleBBox: null,
    pins: [],
    measurement: { distanceMeters: null, areaKm2: null },
  };
}

function escapeHtml(raw: unknown): string {
  return String(raw ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function formatPlotBgc(plot: eng.MapPlotPoint): string {
  return (plot.gisBgc || plot.fieldBgc || '').trim() || `${plot.zone ?? ''}${plot.subZone ?? ''}`.trim();
}

export function buildSearchPlotOptions(
  plots: readonly eng.MapPlotPoint[],
  query: string,
  limit = 16
): SearchPlotOption[] {
  const q = query.trim().toLowerCase();
  if (!q || plots.length === 0) return [];
  const prefixMatches: SearchPlotOption[] = [];
  const otherMatches: SearchPlotOption[] = [];
  for (const pt of plots) {
    if (!Number.isFinite(pt.lat) || !Number.isFinite(pt.lon)) continue;
    const plotNum = pt.plotNumber ?? '';
    const bgc = formatPlotBgc(pt);
    const label = (pt.siteUnit ?? '').trim() || bgc || plotNum;
    const sublabel = [bgc && bgc !== label ? bgc : '', pt.projectId ?? '', pt.region ?? ''].filter(Boolean).join(' · ');
    const isPrefix = plotNum.toLowerCase().startsWith(q) || label.toLowerCase().startsWith(q);
    if (
      !isPrefix &&
      !plotNum.toLowerCase().includes(q) &&
      !label.toLowerCase().includes(q) &&
      !sublabel.toLowerCase().includes(q)
    ) {
      continue;
    }
    const opt: SearchPlotOption = {
      plotNumber: plotNum,
      label,
      ...(sublabel ? { sublabel } : {}),
      lat: pt.lat,
      lon: pt.lon,
      flagged: Boolean(pt.bgcMismatch || pt.divergenceFlagged),
    };
    if (isPrefix) {
      prefixMatches.push(opt);
      if (prefixMatches.length >= limit) break;
    } else if (otherMatches.length < limit) {
      otherMatches.push(opt);
    }
  }
  return [...prefixMatches, ...otherMatches].slice(0, limit);
}

export function toOverlapPlotItems(plots: readonly eng.MapPlotPoint[]): OverlapPlotItem[] {
  return plots.map((pt) => ({
    plotNumber: pt.plotNumber,
    bgc: formatPlotBgc(pt) || undefined,
    siteUnit: pt.siteUnit?.trim() || undefined,
    projectId: pt.projectId?.trim() || undefined,
    flagged: Boolean(pt.bgcMismatch || pt.divergenceFlagged),
  }));
}

export function buildPlotHoverHtml(plot: eng.MapPlotPoint, isWebMode: boolean): string {
  const plotNum = escapeHtml(plot.plotNumber);
  const bgc = escapeHtml(formatPlotBgc(plot));
  const siteUnit = escapeHtml(plot.siteUnit?.trim() ?? '');
  const project = escapeHtml(plot.projectId?.trim() ?? '');
  const region = escapeHtml(plot.region?.trim() ?? '');
  const flagHtml = plot.bgcMismatch || plot.divergenceFlagged ? '<span class="vmo-hover-flag">Flagged</span>' : '';
  const lines = [`<div class="vmo-hover-head"><span class="vmo-hover-plot">Plot ${plotNum}</span>${flagHtml}</div>`];
  if (bgc || siteUnit) {
    const sep = bgc && siteUnit ? ' · ' : '';
    lines.push(
      `<div class="vmo-hover-meta">${bgc ? `BGC: <strong>${bgc}</strong>` : ''}${sep}${siteUnit ? `SU: ${siteUnit}` : ''}</div>`
    );
  }
  if (project || region) {
    lines.push(`<div class="vmo-hover-meta">${project}${project && region ? ' · ' : ''}${region}</div>`);
  }
  lines.push(`<div class="vmo-hover-hint">${isWebMode ? 'Click to open plot details' : 'Click to inspect plot'}</div>`);
  return lines.join('');
}

export function syncPlotHoverPopup(
  current: Popup | null,
  map: MapLibreMap | null,
  plot: eng.MapPlotPoint | null,
  isWebMode: boolean
): Popup | null {
  if (!map || !plot) {
    current?.remove();
    return current;
  }
  const popup =
    current ??
    new Popup({
      closeButton: false,
      closeOnClick: false,
      offset: 12,
      maxWidth: '250px',
      className: 'vmo-maplibre-hover-popup',
    });
  popup.setLngLat([plot.lon, plot.lat]).setHTML(buildPlotHoverHtml(plot, isWebMode)).addTo(map);
  return popup;
}

export function countPlotsInViewportBounds(
  plots: readonly eng.MapPlotPoint[],
  bounds: [number, number, number, number] | null
): number {
  if (!bounds || plots.length === 0) return plots.length;
  const [west, south, east, north] = bounds;
  if (![west, south, east, north].every(Number.isFinite)) return plots.length;
  const crossesDateline = west > east;
  let count = 0;
  for (const pt of plots) {
    if (!Number.isFinite(pt.lon) || !Number.isFinite(pt.lat) || pt.lat < south || pt.lat > north) continue;
    if (crossesDateline ? pt.lon >= west || pt.lon <= east : pt.lon >= west && pt.lon <= east) count += 1;
  }
  return count;
}

export function buildDroppedPinInfo(
  pin: draw.DroppedDrawPin,
  options?: { label?: string; bgc?: BGCFeatureInspectInfo | null; loading?: boolean }
): DroppedPinInfo {
  const utm = eng.latLonToNAD83UTM(pin.lat, pin.lon);
  return {
    id: pin.id,
    label: options?.label?.trim() || 'Dropped Pin',
    lat: pin.lat,
    lon: pin.lon,
    utmZone: utm?.zone ?? null,
    utmEasting: utm ? Math.round(utm.easting) : null,
    utmNorthing: utm ? Math.round(utm.northing) : null,
    bgcUnit: options?.bgc?.bgcUnit || undefined,
    zoneName: options?.bgc?.zoneName || undefined,
    loading: Boolean(options?.loading),
  };
}

export function mergePinEnrichment(
  pin: DroppedPinInfo,
  enrichment: PinEnrichmentResult | null | undefined
): DroppedPinInfo {
  return {
    ...pin,
    bgcUnit: enrichment?.bgcUnit?.trim() || pin.bgcUnit,
    zoneName: enrichment?.zoneName?.trim() || pin.zoneName,
    ecosection: enrichment?.ecosection?.trim() || pin.ecosection,
    district: enrichment?.district?.trim() || pin.district,
    ntsSheet: enrichment?.ntsSheet?.trim() || pin.ntsSheet,
    loading: false,
  };
}

export function findNearestDroppedPin(
  pins: readonly draw.DroppedDrawPin[],
  clickPoint: { x: number; y: number },
  project: (lngLat: [number, number]) => { x: number; y: number },
  tolerancePx = 14
): draw.DroppedDrawPin | null {
  let best: draw.DroppedDrawPin | null = null;
  let bestDistSq = tolerancePx * tolerancePx;
  for (const pin of pins) {
    const pt = project([pin.lon, pin.lat]);
    const distSq = (pt.x - clickPoint.x) ** 2 + (pt.y - clickPoint.y) ** 2;
    if (distSq <= bestDistSq) [bestDistSq, best] = [distSq, pin];
  }
  return best;
}

export function collectActiveAttributions(
  basemap: base.MapBasemapId,
  visibility: base.MapLayerVisibility,
  wmsLayer: base.BCOpenMapsWMSLayerId,
  googleHybrid?: base.GoogleHybridConfig | null
): string[] {
  const out: string[] = [];
  const push = (text: string | undefined) => {
    const trimmed = (text ?? '').trim();
    if (trimmed && !out.includes(trimmed)) out.push(trimmed);
  };
  push(base.resolveActiveBasemap(basemap, googleHybrid).attribution);
  if (visibility.bgcFill) push('BC Ministry of Forests BEC v13');
  if (visibility.bcGovRoads) push(base.BC_GOV_ROADS_ATTRIBUTION);
  if (visibility.forestRegions || visibility.ecosections || visibility.nrDistricts) {
    push('GeoBC Ecosections, Forest Regions & NR Districts');
  }
  if (visibility.bcOpenMapsWMS) push(base.getBCOpenMapsWMSOption(wmsLayer).attribution);
  return out;
}

export function hasFullResBgcManifest(manifest: PMTilesManifest | null | undefined): boolean {
  const archive = manifest?.archives?.['bc-bgc-v13.pmtiles'];
  return Boolean(archive?.available && archive?.fullResolution);
}

export function hasExplicitClusterPreference(storage?: eng.MapPrefsStorageLike | null): boolean {
  try {
    const store = storage !== undefined ? storage : typeof window !== 'undefined' ? window.localStorage : null;
    const raw = store?.getItem(eng.MAP_PREFS_STORAGE_KEY);
    if (!raw) return false;
    const parsed = JSON.parse(raw) as Record<string, unknown> | null;
    return Boolean(parsed && typeof parsed === 'object' && typeof parsed.clusterPlots === 'boolean');
  } catch {
    return false;
  }
}

export function reloadBgcLayerInPlace(map: MapLibreMap, ctx: BgcReloadContext): 'in-place' | 'style-reset' | 'noop' {
  eng.evictSharedPMTilesCache('bc-bgc');
  const wantFullRes = hasFullResBgcManifest(ctx.manifest);
  const liveSrc = map.getSource(eng.MAP_SOURCE_IDS.bgcLive) as VectorTileSource | undefined;
  if (!wantFullRes && liveSrc && typeof liveSrc.setTiles === 'function') {
    const trimmedVer = (ctx.bgcCacheVersion ?? '').trim();
    const verSuffix = trimmedVer ? `?v=${encodeURIComponent(trimmedVer)}` : '';
    liveSrc.setTiles([ctx.isWebMode ? DEFAULT_LIVE_BGC_TILE_URL : `${DESKTOP_BGC_TILE_URL}${verSuffix}`]);
    return 'in-place';
  }
  const pmSrc = map.getSource(eng.MAP_SOURCE_IDS.bgcPmtiles) as
    (VectorTileSource & { url?: string; tiles?: string[] }) | undefined;
  const wantSameOrigin = eng.isSameOriginPMTilesBaseUrl(ctx.pmtilesBaseUrl);
  if (wantFullRes && pmSrc) {
    if (wantSameOrigin && Array.isArray(pmSrc.tiles) && typeof pmSrc.setTiles === 'function') {
      pmSrc.setTiles([
        eng.resolvePMTilesTileUrlTemplate('bc-bgc-v13.pmtiles', ctx.pmtilesBaseUrl, ctx.bgcCacheVersion, ctx.isWebMode),
      ]);
      return 'in-place';
    }
    if (!wantSameOrigin && typeof pmSrc.url === 'string' && typeof pmSrc.setUrl === 'function') {
      pmSrc.setUrl(
        eng.resolvePMTilesArchiveUrl('bc-bgc-v13.pmtiles', ctx.pmtilesBaseUrl, ctx.bgcCacheVersion, ctx.isWebMode)
      );
      return 'in-place';
    }
  }
  if (
    typeof (map as unknown as eng.MapStyleHost).addSource === 'function' &&
    typeof (map as unknown as eng.MapStyleHost).addLayer === 'function'
  ) {
    return eng.swapBgcSourceIncremental(map as unknown as eng.MapStyleHost, { ...ctx, isWeb: ctx.isWebMode });
  }
  if (typeof map.setStyle === 'function') {
    map.setStyle(eng.buildUnifiedMapStyle({ ...ctx, isWeb: ctx.isWebMode }));
    return 'style-reset';
  }
  return 'noop';
}
