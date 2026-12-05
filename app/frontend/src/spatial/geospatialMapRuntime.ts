import type { StyleSpecification } from 'maplibre-gl';
import {
  BGC_FEATURE_INSPECT_EVENT,
  extractBGCFeatureInfo,
  type BGCFeatureInspectInfo,
  type MapBoundsLike,
} from './geospatialBgcCatalog';
import type { DiscrepancyVectorSegment, WorkbenchPlotPoint } from './geospatialPlotsAndAoi';

const DEFAULT_BC_VIEW_STATE = {
  longitude: -124.8,
  latitude: 54.2,
  zoom: 4.8,
  pitch: 0,
  bearing: 0,
};

function buildSpatialDeckLayers<TLineLayer, TScatterLayer>(params: {
  LineLayerCtor: new (props: Record<string, unknown>) => TLineLayer;
  ScatterplotLayerCtor: new (props: Record<string, unknown>) => TScatterLayer;
  pts: WorkbenchPlotPoint[];
  matched: Set<string>;
  selPlotNum: string;
  showVectors: boolean;
  discrepancySegments: DiscrepancyVectorSegment[];
  aoiPreviewTrigger: unknown;
  onPinClick: (pt: WorkbenchPlotPoint) => void;
}): Array<TLineLayer | TScatterLayer> {
  const {
    LineLayerCtor,
    ScatterplotLayerCtor,
    pts,
    matched,
    selPlotNum,
    showVectors,
    discrepancySegments,
    aoiPreviewTrigger,
    onPinClick,
  } = params;
  const layers: Array<TLineLayer | TScatterLayer> = [];
  if (showVectors && discrepancySegments.length > 0) {
    layers.push(
      new LineLayerCtor({
        id: 'vpro-utm-dd-vectors',
        data: discrepancySegments,
        getSourcePosition: (d: DiscrepancyVectorSegment) => d.sourcePosition,
        getTargetPosition: (d: DiscrepancyVectorSegment) => d.targetPosition,
        getColor: (d: DiscrepancyVectorSegment) => (d.flagged ? [216, 41, 47, 220] : [252, 186, 25, 200]),
        getWidth: 2.5,
        widthUnits: 'pixels',
      }),
      new ScatterplotLayerCtor({
        id: 'vpro-utm-derived-pins',
        data: discrepancySegments,
        getPosition: (d: DiscrepancyVectorSegment) => d.targetPosition,
        getFillColor: [252, 186, 25, 220],
        getLineColor: [0, 51, 102, 255],
        stroked: true,
        lineWidthMinPixels: 1.5,
        getRadius: 4.5,
        radiusUnits: 'pixels',
      })
    );
  }
  layers.push(
    new ScatterplotLayerCtor({
      id: 'vpro-plot-pins',
      data: pts,
      pickable: true,
      getPosition: (d: WorkbenchPlotPoint) => [d.lon, d.lat],
      getRadius: (d: WorkbenchPlotPoint) => (d.plotNumber === selPlotNum ? 9 : matched.has(d.plotNumber) ? 7.5 : 5.5),
      radiusUnits: 'pixels',
      stroked: true,
      lineWidthMinPixels: 1.5,
      getLineColor: (d: WorkbenchPlotPoint) =>
        d.plotNumber === selPlotNum ? [252, 186, 25, 255] : [255, 255, 255, 235],
      getFillColor: (d: WorkbenchPlotPoint) => {
        if (matched.has(d.plotNumber)) return [252, 186, 25, 245];
        if (d.divergenceFlagged || d.bgcMismatch) return [216, 41, 47, 235];
        return [46, 133, 64, 230];
      },
      updateTriggers: {
        getRadius: [selPlotNum, aoiPreviewTrigger],
        getLineColor: [selPlotNum],
        getFillColor: [aoiPreviewTrigger],
      },
      onClick: (info: { object?: WorkbenchPlotPoint }) => {
        if (info.object) onPinClick(info.object);
      },
    })
  );
  return layers;
}

function bindGeospatialMapListeners(opts: {
  map: {
    on(event: string, listener: (evt?: unknown) => void): unknown;
    setStyle(style: StyleSpecification): unknown;
  };
  isAlive: () => boolean;
  onMapLoad: () => void;
  onMoveEnd: () => void;
  onMapError: (evt: unknown) => void;
  onMapClick: (lngLat: { lng: number; lat: number }) => void;
}): void {
  opts.map.on('load', () => {
    if (opts.isAlive()) opts.onMapLoad();
  });
  opts.map.on('moveend', () => {
    if (opts.isAlive()) opts.onMoveEnd();
  });
  opts.map.on('error', (evt) => {
    if (opts.isAlive()) opts.onMapError(evt);
  });
  opts.map.on('click', (evt) => {
    if (!opts.isAlive()) return;
    const rec = evt as { lngLat?: { lng: number; lat: number } } | undefined;
    if (rec?.lngLat) opts.onMapClick(rec.lngLat);
  });
}

let maplibreWorkerInitialized = false;
let pmtilesProtocolInitialized = false;
let pmtilesProtocolInstance: { tiles?: Map<string, unknown> } | null = null;

export function ensureMapLibrePMTilesProtocol<THandler>(
  setWorkerUrlFn: ((url: string) => void) | undefined,
  workerUrl: string,
  addProtocolFn: (scheme: string, handler: THandler) => void,
  ProtocolCtor: new () => { tile: THandler; tiles?: Map<string, unknown> }
): void {
  if (!maplibreWorkerInitialized) {
    if (typeof setWorkerUrlFn === 'function' && workerUrl) setWorkerUrlFn(workerUrl);
    maplibreWorkerInitialized = true;
  }
  if (pmtilesProtocolInitialized) return;
  try {
    const protocol = new ProtocolCtor();
    pmtilesProtocolInstance = protocol;
    addProtocolFn('pmtiles', protocol.tile);
  } catch {
    // Ignore duplicate protocol registration
  }
  pmtilesProtocolInitialized = true;
}

/**
 * Evicts cached PMTiles reader instances inside the active MapLibre protocol handler
 * so hot-reloading a newly synced bc-bgc-v13.pmtiles archive reads fresh header & tile bytes.
 */
export function invalidatePMTilesProtocolCache(archiveName?: string): number {
  const map = pmtilesProtocolInstance?.tiles;
  if (!map || typeof map.keys !== 'function') return 0;
  const target = (archiveName ?? '').trim().toLowerCase();
  let removed = 0;
  for (const key of [...map.keys()]) {
    if (!target || key.toLowerCase().includes(target)) {
      map.delete(key);
      removed += 1;
    }
  }
  return removed;
}

let activeGeospatialMapInstance: { getBounds?: () => MapBoundsLike } | null = null;

export function getActiveGeospatialMapBounds(): MapBoundsLike | null {
  if (!activeGeospatialMapInstance || typeof activeGeospatialMapInstance.getBounds !== 'function') {
    return null;
  }
  try {
    return activeGeospatialMapInstance.getBounds();
  } catch {
    return null;
  }
}

function queryMapBGCFeatureAtEvent(
  map: {
    getLayer?: (id: string) => unknown;
    queryRenderedFeatures?: (
      point: unknown,
      options?: { layers?: string[] }
    ) => Array<{ properties?: Record<string, unknown> }>;
  },
  evt: unknown
): BGCFeatureInspectInfo | null {
  if (typeof map.queryRenderedFeatures !== 'function') return null;
  if (typeof map.getLayer === 'function' && !map.getLayer('bgc-zones-fill')) return null;
  const rec = evt as { point?: unknown; lngLat?: { lng: number; lat: number } } | undefined;
  if (!rec?.point) return null;
  try {
    const feats = map.queryRenderedFeatures(rec.point, { layers: ['bgc-zones-fill'] });
    const first = feats?.[0];
    if (!first?.properties) return null;
    const lngLat: [number, number] | undefined = rec.lngLat
      ? [Math.round(rec.lngLat.lng * 1e5) / 1e5, Math.round(rec.lngLat.lat * 1e5) / 1e5]
      : undefined;
    return extractBGCFeatureInfo(first.properties, lngLat);
  } catch {
    return null;
  }
}

export function createGeospatialMapInstance<TMap, TOverlay>(
  ctors: [
    new (opts: Record<string, unknown>) => TMap & {
      addControl(ctrl: unknown, pos?: string): unknown;
      on(event: string, cb: (evt?: unknown) => void): unknown;
      setStyle(style: StyleSpecification): unknown;
      getBounds?: () => MapBoundsLike;
      getLayer?: (id: string) => unknown;
      queryRenderedFeatures?: (
        point: unknown,
        options?: { layers?: string[] }
      ) => Array<{ properties?: Record<string, unknown> }>;
    },
    new (opts: { visualizePitch: boolean }) => unknown,
    new (opts: { maxWidth: number; unit: 'metric' }) => unknown,
    new (opts: { interleaved: boolean; layers: never[] }) => TOverlay,
  ],
  target: [HTMLElement, StyleSpecification],
  hooks: {
    isAlive: () => boolean;
    onLoad: () => void;
    onMoveEnd: () => void;
    onError: (map: { setStyle(s: StyleSpecification): unknown }, evt: unknown) => void;
    onClick: (pt: [number, number]) => void;
  }
): { map: TMap; overlay: TOverlay } {
  const [MapCtor, NavCtrlCtor, ScaleCtrlCtor, OverlayCtor] = ctors;
  const [container, style] = target;
  const { longitude, latitude, zoom } = DEFAULT_BC_VIEW_STATE;
  const map = new MapCtor({ container, style, center: [longitude, latitude], zoom, pitch: 0, bearing: 0 });
  activeGeospatialMapInstance = map;
  map.addControl(new NavCtrlCtor({ visualizePitch: true }), 'top-right');
  map.addControl(new ScaleCtrlCtor({ maxWidth: 140, unit: 'metric' }), 'bottom-left');
  const overlay = new OverlayCtor({ interleaved: false, layers: [] });
  map.addControl(overlay);

  const emitInspect = (mode: 'hover' | 'click', feature: BGCFeatureInspectInfo | null) => {
    if (typeof container?.dispatchEvent !== 'function' || typeof CustomEvent !== 'function') return;
    container.dispatchEvent(
      new CustomEvent(BGC_FEATURE_INSPECT_EVENT, {
        detail: { mode, feature },
      })
    );
  };

  let lastHoverKey = '';
  bindGeospatialMapListeners({
    map,
    isAlive: hooks.isAlive,
    onMapLoad: hooks.onLoad,
    onMoveEnd: hooks.onMoveEnd,
    onMapError: (evt) => hooks.onError(map, evt),
    onMapClick: (ll) => hooks.onClick([Math.round(ll.lng * 1e6) / 1e6, Math.round(ll.lat * 1e6) / 1e6]),
  });

  if (typeof map.queryRenderedFeatures === 'function') {
    map.on('mousemove', (evt) => {
      if (!hooks.isAlive()) return;
      const feature = queryMapBGCFeatureAtEvent(map, evt);
      const nextKey = feature ? `${feature.bgcUnit}|${feature.zone}` : '';
      if (nextKey !== lastHoverKey) {
        lastHoverKey = nextKey;
        emitInspect('hover', feature);
      }
    });
    map.on('mouseout', () => {
      if (!hooks.isAlive()) return;
      if (lastHoverKey) {
        lastHoverKey = '';
        emitInspect('hover', null);
      }
    });
    map.on('click', (evt) => {
      if (!hooks.isAlive()) return;
      const feature = queryMapBGCFeatureAtEvent(map, evt);
      if (feature) {
        emitInspect('click', feature);
      }
    });
  }

  return { map, overlay };
}

export function makeWorkbenchDeckLayers<TLineLayer, TScatterLayer>(
  LineLayerCtor: new (props: Record<string, unknown>) => TLineLayer,
  ScatterplotLayerCtor: new (props: Record<string, unknown>) => TScatterLayer,
  pts: WorkbenchPlotPoint[],
  matched: Set<string>,
  selPlotNum: string,
  showVectors: boolean,
  discrepancySegments: DiscrepancyVectorSegment[],
  aoiPreviewTrigger: unknown,
  onPinClick: (pt: WorkbenchPlotPoint) => void
): Array<TLineLayer | TScatterLayer> {
  return buildSpatialDeckLayers({
    LineLayerCtor,
    ScatterplotLayerCtor,
    pts,
    matched,
    selPlotNum,
    showVectors,
    discrepancySegments,
    aoiPreviewTrigger,
    onPinClick,
  });
}

export function disposeGeospatialMap(
  mapInstance: { removeControl(ctrl: never): void; remove(): void } | null,
  deckOverlay: unknown
): void {
  if (activeGeospatialMapInstance === (mapInstance as unknown)) {
    activeGeospatialMapInstance = null;
  }
  if (deckOverlay && mapInstance) {
    try {
      mapInstance.removeControl(deckOverlay as never);
    } catch {
      // Ignore already-detached control
    }
  }
  if (mapInstance) mapInstance.remove();
}

export function bindWindowConnectivityListeners(onOffline: () => void, onOnline: () => void): () => void {
  if (typeof window === 'undefined') return () => {};
  window.addEventListener('offline', onOffline);
  window.addEventListener('online', onOnline);
  return () => {
    window.removeEventListener('offline', onOffline);
    window.removeEventListener('online', onOnline);
  };
}
