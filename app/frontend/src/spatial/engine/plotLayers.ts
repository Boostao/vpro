import type { ExpressionSpecification, LayerSpecification, SourceSpecification } from 'maplibre-gl';
import { parseBECZoneFromBGC } from '../geospatialBgcCatalog';
import type { PlotColorMode } from './mapPrefs';
import { BEC_ZONE_PALETTE, VPRO_FONT_BOLD } from './mapStyleBuilder';

export const PLOT_SOURCE_IDS = Object.freeze({
  plots: 'vpro-plots-source',
  matched: 'vpro-plots-matched-source',
  active: 'vpro-plots-active-source',
  utmVectors: 'vpro-utm-vectors',
});

export const PLOT_LAYER_IDS = Object.freeze({
  utmVectorsLine: 'vpro-utm-vectors-line',
  utmDerivedPins: 'vpro-utm-derived-pins',
  points: 'vpro-plots-points',
  matched: 'vpro-plots-matched',
  clusters: 'vpro-plots-clusters',
  clusterCount: 'vpro-plots-cluster-count',
  active: 'vpro-plots-active',
});

export const DEFAULT_CLUSTER_MAX_ZOOM = 10;
export const DEFAULT_CLUSTER_RADIUS = 44;
export const AUTO_CLUSTER_PLOT_THRESHOLD = 1000;
export const AUTO_CLUSTER_MAX_ZOOM = 12;
export const AUTO_CLUSTER_RADIUS = 42;

// High-contrast categorical palette for Site Unit coloring derived from BC Gov + BEC cartographic colors
export const SITE_UNIT_PALETTE: readonly string[] = Object.freeze([
  '#003366',
  BEC_ZONE_PALETTE.IDF,
  BEC_ZONE_PALETTE.ICH,
  BEC_ZONE_PALETTE.BG,
  BEC_ZONE_PALETTE.ESSF,
  BEC_ZONE_PALETTE.SBS,
  BEC_ZONE_PALETTE.PP,
  BEC_ZONE_PALETTE.CDF,
  '#1A5A96',
  BEC_ZONE_PALETTE.MH,
  BEC_ZONE_PALETTE.CWH,
  '#D8292F',
  BEC_ZONE_PALETTE.MS,
  BEC_ZONE_PALETTE.BWBS,
  '#FCBA19',
  BEC_ZONE_PALETTE.SBPS,
]);

export const UNASSIGNED_SITE_UNIT_COLOR = '#474543';

export interface MapPlotPoint {
  plotNumber: string;
  lat: number;
  lon: number;
  zone?: string;
  subZone?: string;
  fieldBgc?: string;
  gisBgc?: string;
  siteUnit?: string;
  projectId?: string;
  region?: string;
  bgcMismatch?: boolean;
  divergenceFlagged?: boolean;
  matched?: boolean;
  dimmed?: boolean;
}

export interface MapUTMVectorSegment {
  plotNumber: string;
  sourcePosition: [number, number];
  targetPosition: [number, number];
  divergenceMeters: number;
  flagged: boolean;
}

export interface PlotAppearanceOptions {
  colorBy?: PlotColorMode;
  clusterPlots?: boolean;
  showUtmVectors?: boolean;
  clusterMaxZoom?: number;
  clusterRadius?: number;
}

export interface MapPointLike {
  x: number;
  y: number;
}

export interface GeoJSONSourceLike {
  setData(data: GeoJSON.GeoJSON): unknown;
  setClusterOptions?(options: { cluster?: boolean; clusterMaxZoom?: number; clusterRadius?: number }): unknown;
  getClusterExpansionZoom?(clusterId: number): Promise<number>;
}

export interface PlotMapHost {
  getSource(id: string): unknown;
  addSource(id: string, source: SourceSpecification): unknown;
  removeSource?(id: string): unknown;
  getLayer(id: string): unknown;
  addLayer(layer: LayerSpecification, beforeId?: string): unknown;
  removeLayer?(id: string): unknown;
  setPaintProperty(layerId: string, name: string, value: unknown): unknown;
  setLayoutProperty(layerId: string, name: string, value: unknown): unknown;
  queryRenderedFeatures?(
    geometry: unknown,
    options?: { layers?: string[] }
  ): Array<{
    properties?: Record<string, unknown> | null;
    geometry?: { type?: string; coordinates?: unknown } | null;
  }>;
  easeTo?(options: { center?: [number, number]; zoom?: number; duration?: number }): unknown;
}

const EMPTY_FEATURE_COLLECTION: GeoJSON.FeatureCollection = Object.freeze({
  type: 'FeatureCollection',
  features: [],
});

const EMPTY_POINT_COLLECTION: GeoJSON.FeatureCollection<GeoJSON.Point> = Object.freeze({
  type: 'FeatureCollection',
  features: [],
});

function sameStringSet(a: ReadonlySet<string>, b: ReadonlySet<string>): boolean {
  if (a.size !== b.size) return false;
  for (const item of a) {
    if (!b.has(item)) return false;
  }
  return true;
}

const siteUnitColorCache = new Map<string, string>();

export function getSiteUnitColor(siteUnit: string | null | undefined): string {
  const key = (siteUnit ?? '').trim().toUpperCase();
  if (!key) return UNASSIGNED_SITE_UNIT_COLOR;
  const cached = siteUnitColorCache.get(key);
  if (cached !== undefined) return cached;
  let hash = 2166136261;
  for (let i = 0; i < key.length; i += 1) {
    hash ^= key.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  const color = SITE_UNIT_PALETTE[(hash >>> 0) % SITE_UNIT_PALETTE.length];
  if (siteUnitColorCache.size < 8192) siteUnitColorCache.set(key, color);
  return color;
}

function resolvePlotZone(pt: MapPlotPoint): string {
  const direct = (pt.zone ?? '').trim().toUpperCase();
  if (direct && BEC_ZONE_PALETTE[direct]) return direct;
  const parsed = parseBECZoneFromBGC(pt.gisBgc || pt.fieldBgc || direct);
  return parsed.zone || direct;
}

export function buildPlotCircleColorExpression(mode: PlotColorMode): ExpressionSpecification {
  if (mode === 'zone') {
    const stops: string[] = [];
    for (const [zone, hex] of Object.entries(BEC_ZONE_PALETTE)) {
      stops.push(zone, hex);
    }
    return ['match', ['coalesce', ['get', 'zone'], ''], ...stops, '#474543'] as unknown as ExpressionSpecification;
  }
  if (mode === 'siteUnit') {
    return ['coalesce', ['get', 'siteUnitColor'], UNASSIGNED_SITE_UNIT_COLOR] as unknown as ExpressionSpecification;
  }
  // Default 'status' mode: matched -> VPro Gold, flagged/mismatch -> Crimson, dimmed -> Slate, normal -> BC Forest
  return [
    'case',
    ['boolean', ['get', 'matched'], false],
    '#FCBA19',
    ['any', ['boolean', ['get', 'divergenceFlagged'], false], ['boolean', ['get', 'bgcMismatch'], false]],
    '#D8292F',
    ['boolean', ['get', 'dimmed'], false],
    '#474543',
    '#2E8540',
  ] as unknown as ExpressionSpecification;
}

export function buildPlotsFeatureCollection(plots: readonly MapPlotPoint[]): GeoJSON.FeatureCollection<GeoJSON.Point> {
  const features = new Array<GeoJSON.Feature<GeoJSON.Point>>(plots.length);
  let outIdx = 0;
  for (let i = 0; i < plots.length; i += 1) {
    const pt = plots[i];
    if (!Number.isFinite(pt.lon) || !Number.isFinite(pt.lat)) continue;
    const zone = resolvePlotZone(pt);
    features[outIdx++] = {
      type: 'Feature',
      geometry: {
        type: 'Point',
        coordinates: [pt.lon, pt.lat],
      },
      properties: {
        plotNumber: pt.plotNumber,
        zone,
        siteUnitColor: pt.siteUnit ? getSiteUnitColor(pt.siteUnit) : UNASSIGNED_SITE_UNIT_COLOR,
        bgcMismatch: Boolean(pt.bgcMismatch),
        divergenceFlagged: Boolean(pt.divergenceFlagged),
        matched: Boolean(pt.matched),
        dimmed: Boolean(pt.dimmed),
      },
    };
  }
  if (outIdx !== features.length) features.length = outIdx;
  return { type: 'FeatureCollection', features };
}

export function buildUtmVectorsFeatureCollection(
  segments: readonly MapUTMVectorSegment[]
): GeoJSON.FeatureCollection<GeoJSON.LineString | GeoJSON.Point> {
  const features: Array<GeoJSON.Feature<GeoJSON.LineString | GeoJSON.Point>> = [];
  for (const seg of segments) {
    const [sx, sy] = seg.sourcePosition;
    const [tx, ty] = seg.targetPosition;
    if (!Number.isFinite(sx) || !Number.isFinite(sy) || !Number.isFinite(tx) || !Number.isFinite(ty)) continue;
    features.push(
      {
        type: 'Feature',
        geometry: {
          type: 'LineString',
          coordinates: [
            [sx, sy],
            [tx, ty],
          ],
        },
        properties: {
          plotNumber: seg.plotNumber,
          divergenceMeters: seg.divergenceMeters,
          flagged: Boolean(seg.flagged),
        },
      },
      {
        type: 'Feature',
        geometry: {
          type: 'Point',
          coordinates: [tx, ty],
        },
        properties: {
          plotNumber: seg.plotNumber,
          divergenceMeters: seg.divergenceMeters,
          flagged: Boolean(seg.flagged),
        },
      }
    );
  }
  return { type: 'FeatureCollection', features };
}

function normalizeQueryPoint(point: MapPointLike | [number, number]): [number, number] {
  return Array.isArray(point) ? [point[0], point[1]] : [point.x, point.y];
}

function featureToMapPlotPoint(
  feat: { properties?: Record<string, unknown> | null; geometry?: { type?: string; coordinates?: unknown } | null },
  lookup?: ReadonlyMap<string, MapPlotPoint>
): MapPlotPoint | null {
  const props = feat.properties;
  if (!props) return null;
  const plotNumber = typeof props.plotNumber === 'string' ? props.plotNumber : '';
  if (!plotNumber) return null;
  const cached = lookup?.get(plotNumber);
  if (cached) return cached;
  const coords = Array.isArray(feat.geometry?.coordinates) ? (feat.geometry?.coordinates as number[]) : [NaN, NaN];
  const lon = Number(coords[0]);
  const lat = Number(coords[1]);
  if (!Number.isFinite(lon) || !Number.isFinite(lat)) return null;
  return {
    plotNumber,
    lon,
    lat,
    zone: typeof props.zone === 'string' ? props.zone : '',
    subZone: typeof props.subZone === 'string' ? props.subZone : '',
    fieldBgc: typeof props.fieldBgc === 'string' ? props.fieldBgc : '',
    gisBgc: typeof props.gisBgc === 'string' ? props.gisBgc : '',
    siteUnit: typeof props.siteUnit === 'string' ? props.siteUnit : '',
    projectId: typeof props.projectId === 'string' ? props.projectId : '',
    region: typeof props.region === 'string' ? props.region : '',
    bgcMismatch: Boolean(props.bgcMismatch),
    divergenceFlagged: Boolean(props.divergenceFlagged),
    matched: Boolean(props.matched),
    dimmed: Boolean(props.dimmed),
  };
}

/**
 * Queries all rendered plot features within click tolerance, deduplicated by plotNumber.
 * Essential for detecting overlapping or 10 km-redacted plot stacks and driving the overlap picker.
 */
export function queryPlotsAtPoint(
  map: PlotMapHost | null | undefined,
  point: MapPointLike | [number, number],
  options?: {
    tolerancePx?: number;
    plotsById?: ReadonlyMap<string, MapPlotPoint>;
    activePlotNumber?: string | null;
    matchedIds?: ReadonlySet<string> | null;
  }
): MapPlotPoint[] {
  if (!map || typeof map.queryRenderedFeatures !== 'function') return [];
  const candidateLayers = [PLOT_LAYER_IDS.active, PLOT_LAYER_IDS.matched, PLOT_LAYER_IDS.points].filter((id) =>
    Boolean(map.getLayer(id))
  );
  if (candidateLayers.length === 0) return [];

  const tol = Math.max(0, options?.tolerancePx ?? 7);
  const [x, y] = normalizeQueryPoint(point);
  const queryGeometry: [[number, number], [number, number]] | [number, number] =
    tol > 0
      ? [
          [x - tol, y - tol],
          [x + tol, y + tol],
        ]
      : [x, y];

  const features = map.queryRenderedFeatures(queryGeometry, { layers: candidateLayers }) ?? [];
  const seen = new Map<string, MapPlotPoint>();
  for (const feat of features) {
    if (feat.properties && 'point_count' in feat.properties && feat.properties.point_count != null) {
      continue;
    }
    const pt = featureToMapPlotPoint(feat, options?.plotsById);
    if (pt && !seen.has(pt.plotNumber)) {
      seen.set(pt.plotNumber, pt);
    }
  }

  const active = options?.activePlotNumber ?? '';
  const matched = options?.matchedIds ?? null;
  return [...seen.values()].sort((a, b) => {
    if (active) {
      if (a.plotNumber === active && b.plotNumber !== active) return -1;
      if (b.plotNumber === active && a.plotNumber !== active) return 1;
    }
    if (matched) {
      const am = matched.has(a.plotNumber);
      const bm = matched.has(b.plotNumber);
      if (am !== bm) return am ? -1 : 1;
    }
    return a.plotNumber.localeCompare(b.plotNumber);
  });
}

/**
 * Click handler helper for clustered plot bubbles: fetches expansion zoom and eases in.
 * Returns true if a cluster was found and expanded, false otherwise.
 */
export async function expandClusterAtPoint(
  map: PlotMapHost | null | undefined,
  point: MapPointLike | [number, number]
): Promise<boolean> {
  if (!map || typeof map.queryRenderedFeatures !== 'function') return false;
  if (!map.getLayer(PLOT_LAYER_IDS.clusters)) return false;

  const [x, y] = normalizeQueryPoint(point);
  const hits = map.queryRenderedFeatures([x, y], { layers: [PLOT_LAYER_IDS.clusters] }) ?? [];
  const first = hits[0];
  if (!first?.properties || first.geometry?.type !== 'Point' || !Array.isArray(first.geometry.coordinates)) {
    return false;
  }
  const clusterId = Number(first.properties.cluster_id);
  if (!Number.isFinite(clusterId)) return false;

  const source = map.getSource(PLOT_SOURCE_IDS.plots) as GeoJSONSourceLike | undefined;
  if (!source || typeof source.getClusterExpansionZoom !== 'function') return false;

  const expansionZoom = await source.getClusterExpansionZoom(clusterId);
  const coords = first.geometry.coordinates as [number, number];
  if (typeof map.easeTo === 'function' && Number.isFinite(expansionZoom)) {
    map.easeTo({
      center: [coords[0], coords[1]],
      zoom: Math.min(expansionZoom + 0.5, 16),
      duration: 350,
    });
  }
  return true;
}

export interface PlotLayersController {
  ensureMounted(): void;
  setPlotData(plots: readonly MapPlotPoint[]): void;
  setActivePlot(plotNumber: string | null): void;
  setMatchedPlotIds(ids: ReadonlySet<string> | readonly string[] | null, opts?: { dimUnmatched?: boolean }): void;
  setPlotAppearance(opts: PlotAppearanceOptions): void;
  setUtmVectors(segments: readonly MapUTMVectorSegment[], visible?: boolean): void;
  queryPlotsAtPoint(point: MapPointLike | [number, number], tolerancePx?: number): MapPlotPoint[];
  expandClusterAtPoint(point: MapPointLike | [number, number]): Promise<boolean>;
  getPlotByNumber(plotNumber: string): MapPlotPoint | undefined;
  getPlots(): readonly MapPlotPoint[];
  getAppearance(): { colorBy: PlotColorMode; clusterPlots: boolean; showUtmVectors: boolean };
}

/**
 * Decoupled native MapLibre GPU plot & UTM vector layer controller.
 * Separating setPlotData / setActivePlot / setMatchedPlotIds / setPlotAppearance guarantees
 * hovering, clicking, or selecting a plot NEVER re-uploads the full plot GeoJSON source.
 */
export function createPlotLayersController(
  map: PlotMapHost,
  initialOptions?: PlotAppearanceOptions
): PlotLayersController {
  let colorBy: PlotColorMode = initialOptions?.colorBy ?? 'status';
  let clusterPlots = Boolean(initialOptions?.clusterPlots ?? false);
  let clusterMaxZoom = initialOptions?.clusterMaxZoom ?? DEFAULT_CLUSTER_MAX_ZOOM;
  let clusterRadius = initialOptions?.clusterRadius ?? DEFAULT_CLUSTER_RADIUS;
  let showUtmVectors = initialOptions?.showUtmVectors ?? true;

  let cachedPlots: readonly MapPlotPoint[] = [];
  let cachedPlotsGeoJSON: GeoJSON.FeatureCollection<GeoJSON.Point> = EMPTY_POINT_COLLECTION;
  let plotsById = new Map<string, MapPlotPoint>();
  let featuresById = new Map<string, GeoJSON.Feature<GeoJSON.Point>>();
  let activePlotNumber: string | null = null;
  let matchedIds: Set<string> = new Set();
  let hasExplicitMatchedIds = false;
  let dimUnmatched = false;
  let lastAppliedDimUnmatched: boolean | null = null;
  let matchedSourceUploadedOnce = false;
  let lastMatchedCount = 0;
  let cachedUtmSegments: readonly MapUTMVectorSegment[] = [];

  function addPlotSourceAndDependentLayers(data: GeoJSON.FeatureCollection<GeoJSON.Point>): void {
    if (!map.getSource(PLOT_SOURCE_IDS.plots)) {
      map.addSource(PLOT_SOURCE_IDS.plots, {
        type: 'geojson',
        data,
        promoteId: 'plotNumber',
        cluster: clusterPlots,
        clusterMaxZoom,
        clusterRadius,
      });
    }
    if (!map.getLayer(PLOT_LAYER_IDS.points)) {
      map.addLayer({
        id: PLOT_LAYER_IDS.points,
        type: 'circle',
        source: PLOT_SOURCE_IDS.plots,
        filter: ['!', ['has', 'point_count']],
        paint: {
          'circle-radius': ['interpolate', ['linear'], ['zoom'], 4, 3.2, 8, 5, 12, 7],
          'circle-color': buildPlotCircleColorExpression(colorBy),
          'circle-opacity': dimUnmatched ? 0.34 : 0.88,
          'circle-stroke-color': '#FFFFFF',
          'circle-stroke-width': dimUnmatched ? 0.6 : 1.4,
          'circle-stroke-opacity': dimUnmatched ? 0.45 : 0.92,
        },
      });
    }
    if (!map.getLayer(PLOT_LAYER_IDS.clusters)) {
      map.addLayer({
        id: PLOT_LAYER_IDS.clusters,
        type: 'circle',
        source: PLOT_SOURCE_IDS.plots,
        filter: ['has', 'point_count'],
        layout: { visibility: clusterPlots ? 'visible' : 'none' },
        paint: {
          'circle-color': ['step', ['get', 'point_count'], '#003366', 25, '#1A5A96', 100, '#002244'],
          'circle-radius': ['step', ['get', 'point_count'], 15, 25, 19, 100, 24, 500, 29],
          'circle-stroke-color': '#FCBA19',
          'circle-stroke-width': 2.2,
          'circle-opacity': 0.94,
        },
      });
    }
    if (!map.getLayer(PLOT_LAYER_IDS.clusterCount)) {
      map.addLayer({
        id: PLOT_LAYER_IDS.clusterCount,
        type: 'symbol',
        source: PLOT_SOURCE_IDS.plots,
        filter: ['has', 'point_count'],
        layout: {
          visibility: clusterPlots ? 'visible' : 'none',
          'text-field': ['get', 'point_count_abbreviated'],
          'text-font': [VPRO_FONT_BOLD],
          'text-size': 12,
          'text-allow-overlap': true,
        },
        paint: {
          'text-color': '#FFFFFF',
        },
      });
    }
  }

  function ensureMounted(): void {
    // 1. UTM Discrepancy Vectors (line + derived endpoint circles)
    if (!map.getSource(PLOT_SOURCE_IDS.utmVectors)) {
      map.addSource(PLOT_SOURCE_IDS.utmVectors, {
        type: 'geojson',
        data:
          cachedUtmSegments.length > 0 ? buildUtmVectorsFeatureCollection(cachedUtmSegments) : EMPTY_FEATURE_COLLECTION,
      });
    }
    if (!map.getLayer(PLOT_LAYER_IDS.utmVectorsLine)) {
      map.addLayer({
        id: PLOT_LAYER_IDS.utmVectorsLine,
        type: 'line',
        source: PLOT_SOURCE_IDS.utmVectors,
        filter: ['==', ['geometry-type'], 'LineString'],
        layout: { visibility: showUtmVectors ? 'visible' : 'none' },
        paint: {
          'line-color': ['case', ['boolean', ['get', 'flagged'], false], '#D8292F', '#FCBA19'],
          'line-width': 2.5,
          'line-opacity': 0.88,
        },
      });
    }
    if (!map.getLayer(PLOT_LAYER_IDS.utmDerivedPins)) {
      map.addLayer({
        id: PLOT_LAYER_IDS.utmDerivedPins,
        type: 'circle',
        source: PLOT_SOURCE_IDS.utmVectors,
        filter: ['==', ['geometry-type'], 'Point'],
        layout: { visibility: showUtmVectors ? 'visible' : 'none' },
        paint: {
          'circle-radius': 4.5,
          'circle-color': '#FCBA19',
          'circle-stroke-color': '#003366',
          'circle-stroke-width': 1.5,
          'circle-opacity': 0.9,
        },
      });
    }

    // 2. Main plot points + clusters
    addPlotSourceAndDependentLayers(cachedPlotsGeoJSON);

    // 3. Matched / selected-subset overlay (avoids re-uploading all plots on AOI/filter highlight)
    if (!map.getSource(PLOT_SOURCE_IDS.matched)) {
      map.addSource(PLOT_SOURCE_IDS.matched, {
        type: 'geojson',
        data: buildMatchedGeoJSON(),
      });
    }
    if (!map.getLayer(PLOT_LAYER_IDS.matched)) {
      map.addLayer({
        id: PLOT_LAYER_IDS.matched,
        type: 'circle',
        source: PLOT_SOURCE_IDS.matched,
        paint: {
          'circle-radius': ['interpolate', ['linear'], ['zoom'], 4, 4.4, 8, 6.2, 12, 8],
          'circle-color': '#FCBA19',
          'circle-opacity': 0.95,
          'circle-stroke-color': '#003366',
          'circle-stroke-width': 1.8,
        },
      });
    }

    // 4. Active plot focus pin (1-feature source — works even when clustering is enabled!)
    if (!map.getSource(PLOT_SOURCE_IDS.active)) {
      map.addSource(PLOT_SOURCE_IDS.active, {
        type: 'geojson',
        data: buildActiveGeoJSON(),
      });
    }
    if (!map.getLayer(PLOT_LAYER_IDS.active)) {
      map.addLayer({
        id: PLOT_LAYER_IDS.active,
        type: 'circle',
        source: PLOT_SOURCE_IDS.active,
        paint: {
          'circle-radius': 9,
          'circle-color': '#FCBA19',
          'circle-stroke-color': '#003366',
          'circle-stroke-width': 2.6,
        },
      });
    }
  }

  function buildMatchedGeoJSON(): GeoJSON.FeatureCollection<GeoJSON.Point> {
    if (matchedIds.size === 0) return EMPTY_POINT_COLLECTION;
    const features: Array<GeoJSON.Feature<GeoJSON.Point>> = [];
    for (const id of matchedIds) {
      const cached = featuresById.get(id);
      if (cached) {
        features.push(cached);
        continue;
      }
      const pt = plotsById.get(id);
      if (pt) {
        const built = buildPlotsFeatureCollection([pt]).features[0];
        if (built) features.push(built);
      }
    }
    if (features.length === 0) return EMPTY_POINT_COLLECTION;
    return { type: 'FeatureCollection', features };
  }

  function buildActiveGeoJSON(): GeoJSON.FeatureCollection<GeoJSON.Point> {
    if (!activePlotNumber) return EMPTY_POINT_COLLECTION;
    const cached = featuresById.get(activePlotNumber);
    if (cached) return { type: 'FeatureCollection', features: [cached] };
    const pt = plotsById.get(activePlotNumber);
    if (!pt) return EMPTY_POINT_COLLECTION;
    return buildPlotsFeatureCollection([pt]);
  }

  function syncPointsDimPaint(force = false): void {
    if (!map.getLayer(PLOT_LAYER_IDS.points)) return;
    if (!force && lastAppliedDimUnmatched === dimUnmatched) return;
    lastAppliedDimUnmatched = dimUnmatched;
    map.setPaintProperty(PLOT_LAYER_IDS.points, 'circle-opacity', dimUnmatched ? 0.34 : 0.88);
    map.setPaintProperty(PLOT_LAYER_IDS.points, 'circle-stroke-width', dimUnmatched ? 0.6 : 1.4);
    map.setPaintProperty(PLOT_LAYER_IDS.points, 'circle-stroke-opacity', dimUnmatched ? 0.45 : 0.92);
  }

  function setPlotData(plots: readonly MapPlotPoint[]): void {
    cachedPlots = plots;
    plotsById = new Map<string, MapPlotPoint>();
    const inlineMatched = new Set<string>();
    let hasInlineDimmed = false;
    for (const pt of plots) {
      if (pt.plotNumber) plotsById.set(pt.plotNumber, pt);
      if (pt.matched && pt.plotNumber) inlineMatched.add(pt.plotNumber);
      if (pt.dimmed) hasInlineDimmed = true;
    }
    cachedPlotsGeoJSON = plots.length > 0 ? buildPlotsFeatureCollection(plots) : EMPTY_POINT_COLLECTION;
    featuresById = new Map<string, GeoJSON.Feature<GeoJSON.Point>>();
    for (const feat of cachedPlotsGeoJSON.features) {
      const id = typeof feat.properties?.plotNumber === 'string' ? feat.properties.plotNumber : '';
      if (id) featuresById.set(id, feat);
    }

    ensureMounted();
    const plotsSrc = map.getSource(PLOT_SOURCE_IDS.plots) as GeoJSONSourceLike | undefined;
    plotsSrc?.setData(cachedPlotsGeoJSON);

    if (!hasExplicitMatchedIds) {
      matchedIds = inlineMatched;
      dimUnmatched = hasInlineDimmed;
    }
    if (!matchedSourceUploadedOnce || matchedIds.size > 0 || lastMatchedCount > 0) {
      const matchedSrc = map.getSource(PLOT_SOURCE_IDS.matched) as GeoJSONSourceLike | undefined;
      matchedSrc?.setData(buildMatchedGeoJSON());
      matchedSourceUploadedOnce = true;
      lastMatchedCount = matchedIds.size;
    }
    syncPointsDimPaint(true);

    if (activePlotNumber) {
      const activeSrc = map.getSource(PLOT_SOURCE_IDS.active) as GeoJSONSourceLike | undefined;
      activeSrc?.setData(buildActiveGeoJSON());
    }
  }

  function setActivePlot(plotNumber: string | null): void {
    const next = (plotNumber ?? '').trim() || null;
    if (next === activePlotNumber) return;
    activePlotNumber = next;
    ensureMounted();
    const activeSrc = map.getSource(PLOT_SOURCE_IDS.active) as GeoJSONSourceLike | undefined;
    activeSrc?.setData(buildActiveGeoJSON());
  }

  function setMatchedPlotIds(
    ids: ReadonlySet<string> | readonly string[] | null,
    opts?: { dimUnmatched?: boolean }
  ): void {
    const nextExplicit = ids !== null;
    const nextSet = ids ? new Set(ids) : new Set<string>();
    const nextDim = typeof opts?.dimUnmatched === 'boolean' ? opts.dimUnmatched : nextSet.size > 0;
    const idsChanged =
      !matchedSourceUploadedOnce || nextExplicit !== hasExplicitMatchedIds || !sameStringSet(matchedIds, nextSet);
    const dimChanged = nextDim !== dimUnmatched;

    hasExplicitMatchedIds = nextExplicit;
    matchedIds = nextSet;
    dimUnmatched = nextDim;
    ensureMounted();

    if (idsChanged) {
      const matchedSrc = map.getSource(PLOT_SOURCE_IDS.matched) as GeoJSONSourceLike | undefined;
      matchedSrc?.setData(buildMatchedGeoJSON());
      matchedSourceUploadedOnce = true;
      lastMatchedCount = matchedIds.size;
    }
    if (dimChanged || lastAppliedDimUnmatched === null) {
      syncPointsDimPaint();
    }
  }

  function setPlotAppearance(opts: PlotAppearanceOptions): void {
    ensureMounted();

    if (opts.colorBy && opts.colorBy !== colorBy) {
      colorBy = opts.colorBy;
      if (map.getLayer(PLOT_LAYER_IDS.points)) {
        map.setPaintProperty(PLOT_LAYER_IDS.points, 'circle-color', buildPlotCircleColorExpression(colorBy));
      }
    }

    const nextMaxZoom = opts.clusterMaxZoom ?? clusterMaxZoom;
    const nextRadius = opts.clusterRadius ?? clusterRadius;
    const clusterChanged =
      (typeof opts.clusterPlots === 'boolean' && opts.clusterPlots !== clusterPlots) ||
      nextMaxZoom !== clusterMaxZoom ||
      nextRadius !== clusterRadius;

    if (clusterChanged) {
      clusterPlots = typeof opts.clusterPlots === 'boolean' ? opts.clusterPlots : clusterPlots;
      clusterMaxZoom = nextMaxZoom;
      clusterRadius = nextRadius;

      const plotsSrc = map.getSource(PLOT_SOURCE_IDS.plots) as GeoJSONSourceLike | undefined;
      if (plotsSrc && typeof plotsSrc.setClusterOptions === 'function') {
        plotsSrc.setClusterOptions({
          cluster: clusterPlots,
          clusterMaxZoom,
          clusterRadius,
        });
      } else if (typeof map.removeLayer === 'function' && typeof map.removeSource === 'function') {
        for (const id of [PLOT_LAYER_IDS.clusterCount, PLOT_LAYER_IDS.clusters, PLOT_LAYER_IDS.points]) {
          if (map.getLayer(id)) map.removeLayer(id);
        }
        if (map.getSource(PLOT_SOURCE_IDS.plots)) map.removeSource(PLOT_SOURCE_IDS.plots);
        addPlotSourceAndDependentLayers(cachedPlotsGeoJSON);
      }

      const clusterVis = clusterPlots ? 'visible' : 'none';
      if (map.getLayer(PLOT_LAYER_IDS.clusters)) {
        map.setLayoutProperty(PLOT_LAYER_IDS.clusters, 'visibility', clusterVis);
      }
      if (map.getLayer(PLOT_LAYER_IDS.clusterCount)) {
        map.setLayoutProperty(PLOT_LAYER_IDS.clusterCount, 'visibility', clusterVis);
      }
    }

    if (typeof opts.showUtmVectors === 'boolean' && opts.showUtmVectors !== showUtmVectors) {
      showUtmVectors = opts.showUtmVectors;
      const utmVis = showUtmVectors ? 'visible' : 'none';
      if (map.getLayer(PLOT_LAYER_IDS.utmVectorsLine)) {
        map.setLayoutProperty(PLOT_LAYER_IDS.utmVectorsLine, 'visibility', utmVis);
      }
      if (map.getLayer(PLOT_LAYER_IDS.utmDerivedPins)) {
        map.setLayoutProperty(PLOT_LAYER_IDS.utmDerivedPins, 'visibility', utmVis);
      }
    }
  }

  function setUtmVectors(segments: readonly MapUTMVectorSegment[], visible?: boolean): void {
    cachedUtmSegments = segments;
    if (typeof visible === 'boolean') {
      showUtmVectors = visible;
    }
    ensureMounted();
    const utmSrc = map.getSource(PLOT_SOURCE_IDS.utmVectors) as GeoJSONSourceLike | undefined;
    utmSrc?.setData(buildUtmVectorsFeatureCollection(segments));
    const utmVis = showUtmVectors ? 'visible' : 'none';
    if (map.getLayer(PLOT_LAYER_IDS.utmVectorsLine)) {
      map.setLayoutProperty(PLOT_LAYER_IDS.utmVectorsLine, 'visibility', utmVis);
    }
    if (map.getLayer(PLOT_LAYER_IDS.utmDerivedPins)) {
      map.setLayoutProperty(PLOT_LAYER_IDS.utmDerivedPins, 'visibility', utmVis);
    }
  }

  return {
    ensureMounted,
    setPlotData,
    setActivePlot,
    setMatchedPlotIds,
    setPlotAppearance,
    setUtmVectors,
    queryPlotsAtPoint: (point, tolerancePx = 7) =>
      queryPlotsAtPoint(map, point, {
        tolerancePx,
        plotsById,
        activePlotNumber,
        matchedIds,
      }),
    expandClusterAtPoint: (point) => expandClusterAtPoint(map, point),
    getPlotByNumber: (plotNumber) => plotsById.get(plotNumber),
    getPlots: () => cachedPlots,
    getAppearance: () => ({ colorBy, clusterPlots, showUtmVectors }),
  };
}
