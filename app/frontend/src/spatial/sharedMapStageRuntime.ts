import { ScaleControl, type PaddingOptions, type Popup } from 'maplibre-gl';
import type { PMTilesManifest } from '../../bindings/github.com/boostao/vpro/app';
import * as base from './geospatialBasemaps';
import type { BGCFeatureInspectInfo, MapBoundsLike } from './geospatialBgcCatalog';
import * as draw from './draw/drawKit';
import * as eng from './engine/engineKit';
import type { DroppedPinInfo, OverlayScreenAnchor } from './overlays/overlayTypes';
import * as stage from './sharedMapStageHelpers';

export interface StageRuntimeHost {
  getPlots(): readonly eng.MapPlotPoint[];
  getActivePlotNumber(): string;
  getMatchedIds(): { ids: ReadonlySet<string> | null; dimUnmatched: boolean };
  getUtmVectors(): { segments: readonly eng.MapUTMVectorSegment[]; visible: boolean };
  getIsWebMode(): boolean;
  getDeferInitialFit(): boolean;
  getBgcReloadContext(cacheVersion?: string): stage.BgcReloadContext;
  getEnrichPin(): ((lat: number, lon: number) => Promise<stage.PinEnrichmentResult | null>) | undefined;
  getWarmDesktopBgcCache(): (() => Promise<void> | void) | undefined;
  getState(): {
    isOffline: boolean;
    liveBgcFallbackActive: boolean;
    drawState: draw.DrawControllerState;
    activePin: DroppedPinInfo | null;
    overlapCount: number;
    zoom: number;
  };
  onDrawState(next: draw.DrawControllerState): void;
  onViewport(snap: eng.MapViewportSnapshot, isMoveEnd: boolean): void;
  onCursor(readout: eng.MapCursorReadout | null): void;
  onBgcHover(info: BGCFeatureInspectInfo | null): void;
  onBgcClick(info: BGCFeatureInspectInfo): void;
  onPlotSingleClick(plot: eng.MapPlotPoint): void;
  onPlotOverlapClick(hits: eng.MapPlotPoint[], anchor: OverlayScreenAnchor, lngLat: [number, number]): void;
  onPinChange(pin: DroppedPinInfo | null, anchor: OverlayScreenAnchor | null): void;
  onClearOverlap(): void;
  onRefreshAnchors(): void;
  onLiveBgcFallback(active: boolean): void;
  onInitError(message: string): void;
  onReady(): void;
}

export interface StageMountConfig {
  canvasEl: HTMLElement;
  manifest?: PMTilesManifest | null;
  basemap: base.MapBasemapId;
  visibility: base.MapLayerVisibility;
  opacity: base.MapLayerOpacity;
  wmsLayer: base.BCOpenMapsWMSLayerId;
  googleHybrid?: base.GoogleHybridConfig | null;
  pmtilesBaseUrl?: string;
  bgcCacheVersion?: string;
  isWebMode: boolean;
  showAdminBoundaries: boolean;
  showDiscrepancyVectors: boolean;
  clusterPlots: boolean;
  colorBy: eng.PlotColorMode;
  initialBounds?: [[number, number], [number, number]] | null;
  initialCenter?: [number, number] | null;
  initialZoom?: number;
  deferInitialFit: boolean;
}

type PendingCameraAction =
  | { kind: 'flyToPlot'; plotNumber: string; zoom: number; fallbackCoord: [number, number] }
  | { kind: 'flyToCoordinate'; lat: number; lon: number; opts?: { zoom?: number; dropPin?: boolean; label?: string } }
  | {
      kind: 'fitToBounds';
      bounds: [[number, number], [number, number]];
      opts?: { padding?: number | PaddingOptions; maxZoom?: number; duration?: number };
    }
  | { kind: 'fitToPlots'; targetPlots?: readonly eng.MapPlotPoint[] };

class SharedMapStageRuntime {
  private engine: eng.VProMapEngine | null = null;
  private drawCtrl: draw.MapDrawController | null = null;
  private hoverPopup: Popup | null = null;
  private warmTimer: ReturnType<typeof setTimeout> | null = null;
  private alive = true;
  private desktopWarmTriggered = false;
  private hasAutoFitted = false;
  private pinEnrichGen = 0;
  private lastBgcCacheVersion = '';
  private lastManifestFullRes = false;
  private lastManifest: PMTilesManifest | null | undefined = undefined;
  private lastPmtilesBaseUrl: string | undefined = undefined;
  private pendingBgcReload = false;
  private pendingBgcReloadVersion: string | undefined = undefined;
  private lastSyncedPlots: readonly eng.MapPlotPoint[] | null = null;
  private pendingCameraAction: PendingCameraAction | null = null;
  private pendingRect: { bbox: draw.RectangleBBox; replaceSelection?: boolean } | null = null;
  private pendingRing: {
    ring: ReadonlyArray<draw.LonLat>;
    replaceSelection?: boolean;
    mode?: 'polygon' | 'rectangle';
  } | null = null;
  private pendingMode: draw.DrawToolMode | null = null;

  constructor(private readonly host: StageRuntimeHost) {}

  mount(cfg: StageMountConfig): void {
    this.lastBgcCacheVersion = cfg.bgcCacheVersion ?? '';
    this.lastManifestFullRes = stage.hasFullResBgcManifest(cfg.manifest);
    this.lastManifest = cfg.manifest;
    this.lastPmtilesBaseUrl = cfg.pmtilesBaseUrl;
    this.pendingBgcReload = false;
    this.pendingBgcReloadVersion = undefined;
    const plots = this.host.getPlots();
    this.lastSyncedPlots = plots;
    this.hasAutoFitted = Boolean(
      this.pendingCameraAction || cfg.initialBounds || cfg.initialCenter || (!cfg.deferInitialFit && plots.length > 0)
    );

    try {
      const created = eng.createMapEngine({
        container: cfg.canvasEl,
        manifest: cfg.manifest,
        basemap: cfg.basemap,
        visibility: cfg.visibility,
        opacity: cfg.opacity,
        wmsLayer: cfg.wmsLayer,
        googleHybrid: cfg.googleHybrid,
        pmtilesBaseUrl: cfg.pmtilesBaseUrl,
        bgcCacheVersion: cfg.bgcCacheVersion,
        isWeb: cfg.isWebMode,
        includeAdminLayers: cfg.showAdminBoundaries,
        initialBounds:
          cfg.deferInitialFit && !cfg.initialBounds && !cfg.initialCenter ? eng.BC_DEFAULT_BOUNDS : cfg.initialBounds,
        initialCenter: cfg.initialCenter,
        initialZoom: cfg.initialZoom,
        initialPlots: plots,
        initialUtmVectors: this.host.getUtmVectors().segments,
        plotAppearance: {
          colorBy: cfg.colorBy,
          clusterPlots: cfg.clusterPlots,
          clusterMaxZoom: cfg.clusterPlots ? eng.AUTO_CLUSTER_MAX_ZOOM : eng.DEFAULT_CLUSTER_MAX_ZOOM,
          clusterRadius: cfg.clusterPlots ? eng.AUTO_CLUSTER_RADIUS : eng.DEFAULT_CLUSTER_RADIUS,
          showUtmVectors: cfg.showDiscrepancyVectors && cfg.visibility.discrepancyVectors,
        },
        onLoad: (loaded) => this.handleEngineLoad(loaded),
        onCursorMove: (r) => this.host.onCursor(r),
        onViewportChange: (s) => this.host.onViewport(s, false),
        onBgcHover: (info) => this.host.onBgcHover(info),
        onBgcClick: (info) => {
          if (info.lngLat && this.engine) {
            const pt = this.engine.map.project(info.lngLat);
            if (
              stage.findNearestDroppedPin(this.host.getState().drawState.pins, pt, (ll) => this.engine!.map.project(ll))
            )
              return;
          }
          this.host.onBgcClick(info);
        },
        onPlotHover: (plot) => {
          const st = this.host.getState();
          const allow = Boolean(plot) && st.drawState.mode === 'idle' && st.overlapCount === 0 && !st.activePin;
          this.hoverPopup = stage.syncPlotHoverPopup(
            this.hoverPopup,
            this.engine?.map ?? null,
            allow ? plot : null,
            this.host.getIsWebMode()
          );
        },
        onPlotClick: (hits, point, lngLat) => {
          this.clearHover();
          if (hits.length === 1) this.host.onPlotSingleClick(hits[0]);
          else if (hits.length > 1) this.host.onPlotOverlapClick(hits, { x: point.x, y: point.y }, lngLat);
        },
        onLiveBgcFallback: (active) => this.host.onLiveBgcFallback(active),
      });
      created.map.addControl(new ScaleControl({ unit: 'metric' }), 'bottom-right');
      created.map.on('movestart', (evt?: { originalEvent?: unknown }) => {
        if (evt?.originalEvent) this.pendingCameraAction = null;
      });
      this.engine = created;
    } catch (cause) {
      const detail = cause instanceof Error ? cause.message : String(cause ?? 'Unknown error');
      this.host.onInitError(
        `Interactive map display is unavailable in this browser (${detail}). Plot tables and tools remain active.`
      );
    }
  }

  private handleEngineLoad(loaded: eng.VProMapEngine): void {
    if (!this.alive) return;
    const plots = this.host.getPlots();
    this.drawCtrl = draw.createMapDrawController({
      map: loaded.map,
      points: plots,
      onChange: (next) => this.handleDrawChange(next),
      onPinCreated: (pin) => this.openPinCard(pin),
    });
    if (this.pendingRect) {
      this.drawCtrl.loadRectangleBBox(this.pendingRect.bbox, { replaceSelection: this.pendingRect.replaceSelection });
      this.pendingRect = null;
    } else if (this.pendingRing) {
      this.drawCtrl.loadPolygonRing(this.pendingRing.ring, {
        replaceSelection: this.pendingRing.replaceSelection,
        mode: this.pendingRing.mode,
      });
      this.pendingRing = null;
    }
    if (this.pendingMode) {
      this.drawCtrl.setMode(this.pendingMode);
      this.pendingMode = null;
    }
    this.host.onDrawState(this.drawCtrl.getState());

    loaded.map.on('click', (evt) => {
      const st = this.host.getState();
      if (!this.alive || st.drawState.mode !== 'idle' || loaded.queryPlotsAtPoint(evt.point).length > 0) return;
      const hitPin = stage.findNearestDroppedPin(st.drawState.pins, evt.point, (ll) => loaded.map.project(ll));
      if (hitPin) this.openPinCard(hitPin, { anchor: evt.point });
    });
    loaded.map.on('move', () => this.host.onRefreshAnchors());
    loaded.map.on('moveend', () => {
      if (!this.alive) return;
      this.host.onRefreshAnchors();
      this.host.onViewport(loaded.getViewport(), true);
      const pin = this.host.getState().activePin;
      if (pin && !pin.bgcUnit) {
        const pt = loaded.map.project([pin.lon, pin.lat]);
        const bgc = loaded.queryBgcAtPoint(pt, [pin.lon, pin.lat]);
        if (bgc) this.host.onPinChange({ ...pin, bgcUnit: bgc.bgcUnit, zoneName: bgc.zoneName }, { x: pt.x, y: pt.y });
      }
    });

    if (this.pendingCameraAction) {
      const action = this.pendingCameraAction;
      this.pendingCameraAction = null;
      this.runCameraAction(action);
    } else {
      this.tryDeferredAutoFit();
    }
    if (this.pendingBgcReload) {
      const pendingVer = this.pendingBgcReloadVersion;
      this.pendingBgcReload = false;
      this.pendingBgcReloadVersion = undefined;
      this.reloadBgcLayer(pendingVer);
    }
    this.host.onViewport(loaded.getViewport(), true);
    this.host.onReady();

    const warmFn = this.host.getWarmDesktopBgcCache();
    if (!this.host.getIsWebMode() && !this.desktopWarmTriggered && warmFn && !this.host.getState().isOffline) {
      this.desktopWarmTriggered = true;
      let warmStarted = false;
      const runWarm = () => {
        if (warmStarted || !this.alive) return;
        warmStarted = true;
        if (this.warmTimer) {
          clearTimeout(this.warmTimer);
          this.warmTimer = null;
        }
        if (!this.host.getState().isOffline) void Promise.resolve(warmFn()).catch(() => {});
      };
      if (typeof loaded.map.once === 'function') {
        loaded.map.once('idle', runWarm);
      }
      this.warmTimer = setTimeout(runWarm, 4000);
    }
  }

  private handleDrawChange(next: draw.DrawControllerState): void {
    const activePin = this.host.getState().activePin;
    if (activePin) {
      const updated = next.pins.find((item) => item.id === activePin.id);
      if (!updated && !activePin.id.startsWith('jump-')) this.host.onPinChange(null, null);
      else if (updated && (updated.lat !== activePin.lat || updated.lon !== activePin.lon)) {
        this.openPinCard(updated, { label: activePin.label });
      }
    } else if (next.mode === 'select' && next.selectedId) {
      const selectedPin = next.pins.find((item) => item.id === next.selectedId);
      if (selectedPin) this.openPinCard(selectedPin);
    }
    this.host.onDrawState(next);
  }

  openPinCard(pin: draw.DroppedDrawPin, opts?: { label?: string; anchor?: OverlayScreenAnchor }): void {
    this.host.onClearOverlap();
    this.clearHover();
    const pt = opts?.anchor ?? (this.engine ? this.engine.map.project([pin.lon, pin.lat]) : { x: 160, y: 140 });
    const bgc = this.engine ? this.engine.queryBgcAtPoint(pt, [pin.lon, pin.lat]) : null;
    const enrich = this.host.getEnrichPin();
    const info = stage.buildDroppedPinInfo(pin, { label: opts?.label, bgc, loading: Boolean(enrich) });
    this.host.onPinChange(info, { x: pt.x, y: pt.y });
    if (!enrich) return;
    const gen = ++this.pinEnrichGen;
    void Promise.resolve(enrich(pin.lat, pin.lon))
      .then((res) => {
        const cur = this.host.getState().activePin;
        if (this.alive && gen === this.pinEnrichGen && cur?.id === pin.id) {
          this.host.onPinChange(stage.mergePinEnrichment(cur, res), this.project([cur.lon, cur.lat]));
        }
      })
      .catch(() => {
        const cur = this.host.getState().activePin;
        if (this.alive && gen === this.pinEnrichGen && cur?.id === pin.id) {
          this.host.onPinChange({ ...cur, loading: false }, this.project([cur.lon, cur.lat]));
        }
      });
  }

  clearHover(): void {
    this.hoverPopup = stage.syncPlotHoverPopup(
      this.hoverPopup,
      this.engine?.map ?? null,
      null,
      this.host.getIsWebMode()
    );
  }
  cancelPinEnrichment(): void {
    this.pinEnrichGen += 1;
  }
  project(lngLat: [number, number]): OverlayScreenAnchor | null {
    if (!this.engine) return null;
    const pt = this.engine.map.project(lngLat);
    return { x: pt.x, y: pt.y };
  }
  getPlotByNumber(plotNumber: string): eng.MapPlotPoint | undefined {
    return this.engine?.plots.getPlotByNumber(plotNumber);
  }
  syncPlots(plots: readonly eng.MapPlotPoint[]): void {
    if (!this.engine) return;
    if (plots !== this.lastSyncedPlots) {
      this.lastSyncedPlots = plots;
      this.engine.setPlots(plots);
      this.drawCtrl?.setPoints(plots);
    }
    this.tryDeferredAutoFit();
  }
  tryDeferredAutoFit(): void {
    const plots = this.host.getPlots();
    if (!this.host.getDeferInitialFit() && !this.hasAutoFitted && this.engine?.isLoaded() && plots.length > 0) {
      this.hasAutoFitted = true;
      this.engine.fitToPlots(plots);
    }
  }
  syncMatched(ids: ReadonlySet<string> | null, dimUnmatched: boolean): void {
    this.engine?.setMatchedPlotIds(ids, { dimUnmatched });
  }
  syncActivePlot(plotNumber: string | null): void {
    this.engine?.setActivePlot(plotNumber);
  }
  syncUtmVectors(segments: readonly eng.MapUTMVectorSegment[], visible: boolean): void {
    this.engine?.setUtmVectors(segments, visible);
  }
  syncGoogleHybrid(basemap: base.MapBasemapId, cfg?: base.GoogleHybridConfig | null): void {
    if (basemap === 'google-hybrid' && this.engine?.isLoaded()) this.engine.setBasemap('google-hybrid', cfg);
  }
  syncBgcVersionOrManifest(ver: string, manifest?: PMTilesManifest | null, pmtilesBaseUrl?: string): void {
    const nextFullRes = stage.hasFullResBgcManifest(manifest);
    const baseChanged = pmtilesBaseUrl !== undefined && pmtilesBaseUrl !== this.lastPmtilesBaseUrl;
    const manifestChanged = manifest !== this.lastManifest;
    this.lastManifest = manifest;
    if (this.engine && (ver !== this.lastBgcCacheVersion || baseChanged || manifestChanged)) {
      const ctx = this.host.getBgcReloadContext(ver);
      eng.registerMapStyleAdminConfig(this.engine.map, {
        pmtilesBaseUrl: ctx.pmtilesBaseUrl,
        manifest: ctx.manifest,
        bgcCacheVersion: ctx.bgcCacheVersion,
        includeAdminLayers: ctx.includeAdminLayers,
        isWeb: ctx.isWebMode,
      });
    }
    if (ver !== this.lastBgcCacheVersion || nextFullRes !== this.lastManifestFullRes || baseChanged) {
      this.lastManifestFullRes = nextFullRes;
      if (pmtilesBaseUrl !== undefined) this.lastPmtilesBaseUrl = pmtilesBaseUrl;
      if (!this.engine) return;
      if (!this.engine.isLoaded()) {
        this.pendingBgcReload = true;
        this.pendingBgcReloadVersion = ver;
        return;
      }
      this.pendingBgcReload = false;
      this.pendingBgcReloadVersion = undefined;
      this.reloadBgcLayer(ver);
    }
  }
  syncDrawSuppression(drawing: boolean): void {
    this.engine?.setInteractionSuppressed(drawing);
    if (drawing) this.clearHover();
  }
  setBasemap(id: base.MapBasemapId, cfg?: base.GoogleHybridConfig | null): void {
    this.engine?.setBasemap(id, cfg);
  }
  setVisibility(vis: base.MapLayerVisibility, wmsLayer: base.BCOpenMapsWMSLayerId): void {
    this.engine?.setVisibility(vis, { wmsLayer });
  }
  setOpacity(opacity: base.MapLayerOpacity): void {
    this.engine?.setOpacity(opacity);
  }
  setWmsLayer(wmsLayer: base.BCOpenMapsWMSLayerId): void {
    this.engine?.setWmsLayer(wmsLayer);
  }
  setPlotAppearance(opts: eng.PlotAppearanceOptions): void {
    this.engine?.setPlotAppearance(opts);
  }
  promoteOverviewFallback(enabled: boolean): void {
    this.engine?.promoteOverviewFallback(enabled);
  }
  retryLiveBgc(): boolean {
    return this.engine?.retryLiveBgc() ?? false;
  }
  zoomIn(): void {
    this.engine?.zoomIn();
  }
  zoomOut(): void {
    this.engine?.zoomOut();
  }
  resetNorth(): void {
    this.engine?.resetNorth();
  }
  resize(): void {
    this.engine?.resize();
  }
  undoDraw(): void {
    this.drawCtrl?.undo();
  }
  deleteSelectedDraw(): void {
    this.drawCtrl?.deleteSelected();
  }
  removePin(pinId: string): void {
    this.drawCtrl?.removeFeature(pinId);
  }
  private runCameraAction(action: PendingCameraAction): void {
    this.hasAutoFitted = true;
    if (!this.engine || !this.engine.isLoaded()) {
      this.pendingCameraAction = action;
      return;
    }
    this.pendingCameraAction = null;
    if (action.kind === 'flyToPlot') {
      const target =
        this.engine.plots.getPlotByNumber(action.plotNumber) ??
        this.host.getPlots().find((pt) => pt.plotNumber === action.plotNumber);
      const coord: [number, number] =
        target && Number.isFinite(target.lon) && Number.isFinite(target.lat)
          ? [target.lon, target.lat]
          : action.fallbackCoord;
      this.engine.flyTo(coord, Math.max(this.host.getState().zoom, action.zoom));
    } else if (action.kind === 'flyToCoordinate') {
      this.engine.flyTo([action.lon, action.lat], action.opts?.zoom ?? Math.max(this.host.getState().zoom, 12));
      if (action.opts?.dropPin !== false) {
        this.openPinCard(
          this.drawCtrl?.addPin(action.lon, action.lat) ?? {
            id: `jump-${Date.now()}`,
            lon: action.lon,
            lat: action.lat,
          },
          { label: action.opts?.label }
        );
      }
    } else if (action.kind === 'fitToBounds') {
      this.engine.fitBounds(action.bounds, action.opts);
    } else {
      this.engine.fitToPlots(action.targetPlots ?? this.host.getPlots());
    }
  }
  fitToBounds(
    bounds: [[number, number], [number, number]],
    opts?: { padding?: number | PaddingOptions; maxZoom?: number; duration?: number }
  ): void {
    this.runCameraAction({ kind: 'fitToBounds', bounds, opts });
  }
  fitToPlots(targetPlots?: readonly eng.MapPlotPoint[]): void {
    this.runCameraAction({ kind: 'fitToPlots', targetPlots });
  }
  flyToPlot(plotNumber: string, zoom = 12): boolean {
    const target =
      this.engine?.plots.getPlotByNumber(plotNumber) ?? this.host.getPlots().find((pt) => pt.plotNumber === plotNumber);
    if (!target || !Number.isFinite(target.lon) || !Number.isFinite(target.lat)) return false;
    this.runCameraAction({ kind: 'flyToPlot', plotNumber, zoom, fallbackCoord: [target.lon, target.lat] });
    return true;
  }
  flyToCoordinate(lat: number, lon: number, opts?: { zoom?: number; dropPin?: boolean; label?: string }): void {
    if (!Number.isFinite(lat) || !Number.isFinite(lon)) return;
    this.runCameraAction({ kind: 'flyToCoordinate', lat, lon, opts });
  }
  loadRectangleBBox(bbox: draw.RectangleBBox, opts?: { replaceSelection?: boolean }): string | null {
    if (!this.drawCtrl) {
      [this.pendingRect, this.pendingRing] = [{ bbox, replaceSelection: opts?.replaceSelection }, null];
      return null;
    }
    return this.drawCtrl.loadRectangleBBox(bbox, opts);
  }
  loadPolygonRing(
    ring: ReadonlyArray<draw.LonLat>,
    opts?: { replaceSelection?: boolean; mode?: 'polygon' | 'rectangle' }
  ): string | null {
    if (!this.drawCtrl) {
      [this.pendingRing, this.pendingRect] = [
        { ring, replaceSelection: opts?.replaceSelection, mode: opts?.mode },
        null,
      ];
      return null;
    }
    return this.drawCtrl.loadPolygonRing(ring, opts);
  }
  clearDrawShapes(): void {
    this.drawCtrl?.clearSelectionShapes();
  }
  clearAllDraw(): void {
    this.drawCtrl?.clearAll();
  }
  setDrawMode(mode: draw.DrawToolMode): void {
    if (!this.drawCtrl) {
      this.pendingMode = mode;
      return;
    }
    if (mode !== 'idle') {
      this.clearHover();
      this.host.onClearOverlap();
    }
    this.drawCtrl.setMode(mode);
  }
  getMapBounds(): MapBoundsLike | null {
    return this.engine?.getBounds() ?? null;
  }
  getDrawState(): draw.DrawControllerState {
    return this.drawCtrl?.getState() ?? this.host.getState().drawState;
  }
  reloadBgcLayer(nextCacheVersion?: string): void {
    const ctx = this.host.getBgcReloadContext(nextCacheVersion);
    this.lastBgcCacheVersion = ctx.bgcCacheVersion ?? '';
    if (!this.engine?.isLoaded()) return;
    const outcome = stage.reloadBgcLayerInPlace(this.engine.map, ctx);
    if (outcome === 'in-place' && this.host.getState().liveBgcFallbackActive) {
      this.engine.promoteOverviewFallback(false);
    } else if (outcome === 'style-reset') {
      this.engine.map.once('styledata', () => {
        if (!this.alive || !this.engine) return;
        this.engine.plots.ensureMounted();
        this.engine.setPlots(this.host.getPlots());
        this.engine.setActivePlot(this.host.getActivePlotNumber() || null);
        const m = this.host.getMatchedIds();
        this.engine.setMatchedPlotIds(m.ids, { dimUnmatched: m.dimUnmatched });
        const u = this.host.getUtmVectors();
        this.engine.setUtmVectors(u.segments, u.visible);
        this.drawCtrl?.reattachLayers();
      });
    }
  }
  destroy(): void {
    this.alive = false;
    this.pendingCameraAction = null;
    if (this.warmTimer) clearTimeout(this.warmTimer);
    this.hoverPopup?.remove();
    this.hoverPopup = null;
    this.drawCtrl?.destroy();
    this.drawCtrl = null;
    this.engine?.destroy();
    this.engine = null;
    this.lastSyncedPlots = null;
  }
}

export function createSharedMapStageRuntime(host: StageRuntimeHost): SharedMapStageRuntime {
  return new SharedMapStageRuntime(host);
}

export async function toggleStageFullscreen(
  stageEl: HTMLElement | undefined,
  zenFallback: boolean
): Promise<{ isFullscreen: boolean; zenFallback: boolean }> {
  if (typeof document !== 'undefined' && document.fullscreenElement === stageEl) {
    await document.exitFullscreen?.().catch(() => {});
    return { isFullscreen: false, zenFallback: false };
  }
  if (zenFallback) return { isFullscreen: false, zenFallback: false };
  if (stageEl && typeof stageEl.requestFullscreen === 'function') {
    try {
      await stageEl.requestFullscreen();
      return { isFullscreen: true, zenFallback: false };
    } catch {
      // Fallback to CSS Zen fullscreen inside desktop WebViews
    }
  }
  return { isFullscreen: true, zenFallback: true };
}

export function bindStageHostListeners(
  getStageEl: () => HTMLElement | undefined,
  callbacks: { onOnline: () => void; onOffline: () => void; onFullscreenChange: (isNative: boolean) => void }
): () => void {
  const handleFs = () => callbacks.onFullscreenChange(Boolean(document.fullscreenElement === getStageEl()));
  window.addEventListener('online', callbacks.onOnline);
  window.addEventListener('offline', callbacks.onOffline);
  document.addEventListener('fullscreenchange', handleFs);
  return () => {
    window.removeEventListener('online', callbacks.onOnline);
    window.removeEventListener('offline', callbacks.onOffline);
    document.removeEventListener('fullscreenchange', handleFs);
  };
}
