<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte';
  import type { PaddingOptions } from 'maplibre-gl';
  import 'maplibre-gl/dist/maplibre-gl.css';
  import '../styles/vpro-map-overlays.css';
  import * as base from './geospatialBasemaps';
  import type { BGCFeatureInspectInfo, MapBoundsLike } from './geospatialBgcCatalog';
  import * as draw from './draw/drawKit';
  import * as eng from './engine/engineKit';
  import MapDrawToolbar from './overlays/MapDrawToolbar.svelte';
  import MapHudStatusStrip from './overlays/MapHudStatusStrip.svelte';
  import MapLayersPopover from './overlays/MapLayersPopover.svelte';
  import MapNavCluster from './overlays/MapNavCluster.svelte';
  import MapOverlapPickerPopup from './overlays/MapOverlapPickerPopup.svelte';
  import MapPinCardPopup from './overlays/MapPinCardPopup.svelte';
  import MapSearchJumpBar from './overlays/MapSearchJumpBar.svelte';
  import type { DroppedPinInfo, OverlapPlotItem, OverlayScreenAnchor, SearchPlotOption } from './overlays/overlayTypes';
  import * as stage from './sharedMapStageHelpers';
  import { bindStageHostListeners, createSharedMapStageRuntime, toggleStageFullscreen } from './sharedMapStageRuntime';

  let { zoneFilter = $bindable(''), plotSearch = $bindable(''), ...p }: stage.SharedMapStageProps = $props();

  const initialOnline = typeof navigator !== 'undefined' ? navigator.onLine !== false : true;
  const initialPrefs = eng.loadMapPrefs({ isOnline: initialOnline });
  const initialExplicitCluster = stage.hasExplicitClusterPreference() && Boolean(initialPrefs.clusterPlotsExplicit);

  let stageEl = $state<HTMLDivElement | undefined>(undefined);
  let canvasEl = $state<HTMLDivElement | undefined>(undefined);
  let basemap = $state<base.MapBasemapId>(initialPrefs.basemap);
  let visibility = $state<base.MapLayerVisibility>(
    untrack(() =>
      stage.maskInitialVisibility(initialPrefs.visibility, {
        showAdminBoundaries: p.showAdminBoundaries !== false,
        showWmsOverlay: p.showWmsOverlay !== false,
        show3DTilt: p.show3DTilt !== false,
        showDiscrepancyVectors: p.showDiscrepancyVectors !== false,
      })
    )
  );
  let opacity = $state<base.MapLayerOpacity>({ ...initialPrefs.opacity });
  let wmsLayer = $state<base.BCOpenMapsWMSLayerId>(initialPrefs.wmsLayer);
  let clusterPlots = $state(initialPrefs.clusterPlots);
  let clusterPlotsExplicit = $state(initialExplicitCluster);
  let colorBy = $state<eng.PlotColorMode>(initialPrefs.colorBy);
  let stageMounted = $state(false);
  let engineMounted = false;
  let isOffline = $state(!initialOnline);
  let liveBgcFallbackActive = $state(false);
  let layersOpen = $state(false);
  let legendOpen = $state(false);
  let isFullscreen = $state(false);
  let zenFallback = $state(false);
  let stageWarning = $state('');

  let cursor = $state<eng.MapCursorReadout | null>(null);
  let viewport = $state<eng.MapViewportSnapshot>({
    zoom: 4.8,
    bearing: 0,
    pitch: 0,
    center: [-124.8, 54.2],
    bounds: null,
  });
  let viewportPlotCount = $state(0);
  let hoveredBgc = $state<BGCFeatureInspectInfo | null>(null);
  let pinnedBgc = $state<BGCFeatureInspectInfo | null>(null);
  let drawState = $state.raw<draw.DrawControllerState>(stage.createEmptyDrawState());
  let overlapPlots = $state.raw<eng.MapPlotPoint[]>([]);
  let overlapLngLat = $state<[number, number] | null>(null);
  let overlapAnchor = $state<OverlayScreenAnchor | null>(null);
  let activePin = $state<DroppedPinInfo | null>(null);
  let pinAnchor = $state<OverlayScreenAnchor | null>(null);

  const plots = $derived(p.plots ?? []);
  const effectiveClusterPlots = $derived(
    stage.resolveEffectiveClusterPlots({
      plotCount: plots.length,
      storedClusterPlots: clusterPlots,
      explicitClusterPref: clusterPlotsExplicit,
    })
  );
  const isWebMode = $derived(Boolean(p.isWebMode));
  const showAdminBoundaries = $derived(p.showAdminBoundaries !== false);
  const showWmsOverlay = $derived(p.showWmsOverlay !== false);
  const showDiscrepancyVectors = $derived(p.showDiscrepancyVectors !== false);
  const show3DTilt = $derived(p.show3DTilt !== false);
  const activeBgc = $derived(pinnedBgc ?? hoveredBgc);
  const searchPlotOptions = $derived(stage.buildSearchPlotOptions(plots, plotSearch, 16));
  const parsedCoordinate = $derived.by(() => {
    const parsed = eng.parseCoordinateQuery(plotSearch);
    return parsed ? { lat: parsed.lat, lon: parsed.lon, label: parsed.label } : null;
  });
  const overlapItems = $derived<OverlapPlotItem[]>(stage.toOverlapPlotItems(overlapPlots));
  const activeAttributions = $derived(
    stage.collectActiveAttributions(basemap, visibility, wmsLayer, p.googleHybridConfig)
  );
  const liveDrawMatchedIds = $derived(
    drawState.selectionPolygons.length > 0
      ? new Set(draw.matchPointsInPolygons(plots, drawState.selectionPolygons).matched.map((pt) => pt.plotNumber))
      : null
  );

  function notifyStateSync() {
    p.onStateSync?.({
      basemap,
      visibility: $state.snapshot(visibility),
      opacity: $state.snapshot(opacity),
      wmsLayer,
      clusterPlots: effectiveClusterPlots,
      colorBy,
      isOffline,
      liveBgcFallbackActive,
    });
  }

  function persistPrefs() {
    eng.saveMapPrefs({
      basemap,
      visibility: $state.snapshot(visibility),
      opacity: $state.snapshot(opacity),
      wmsLayer,
      clusterPlots: clusterPlotsExplicit ? clusterPlots : false,
      clusterPlotsExplicit,
      colorBy,
    });
    notifyStateSync();
  }

  function clearOverlap() {
    [overlapPlots, overlapLngLat, overlapAnchor] = [[], null, null];
  }

  function closePopups() {
    clearOverlap();
    [activePin, pinAnchor] = [null, null];
    runtime.cancelPinEnrichment();
  }

  const runtime = createSharedMapStageRuntime({
    getPlots: () => plots,
    getActivePlotNumber: () => p.activePlotNumber ?? '',
    getMatchedIds: () => ({
      ids: liveDrawMatchedIds ?? p.matchedPlotNumbers ?? null,
      dimUnmatched: liveDrawMatchedIds !== null ? true : Boolean(p.isFiltered),
    }),
    getUtmVectors: () => ({
      segments: p.utmVectors ?? [],
      visible: showDiscrepancyVectors && visibility.discrepancyVectors,
    }),
    getIsWebMode: () => isWebMode,
    getDeferInitialFit: () => Boolean(p.deferInitialFit),
    getBgcReloadContext: (ver) => ({
      bgcCacheVersion: ver !== undefined ? ver : (p.bgcCacheVersion ?? ''),
      isWebMode,
      manifest: p.manifest,
      pmtilesBaseUrl: p.pmtilesBaseUrl,
      visibility: $state.snapshot(visibility),
      basemap,
      wmsLayer,
      opacity: $state.snapshot(opacity),
      googleHybrid: p.googleHybridConfig,
      includeAdminLayers: showAdminBoundaries,
    }),
    getEnrichPin: () => p.onEnrichPin,
    getWarmDesktopBgcCache: () => p.onWarmDesktopBgcCache,
    getState: () => ({
      isOffline,
      liveBgcFallbackActive,
      drawState,
      activePin,
      overlapCount: overlapPlots.length,
      zoom: viewport.zoom,
    }),
    onDrawState: (next) => {
      drawState = next;
      p.onDrawStateChange?.(next);
    },
    onViewport: (snap, isMoveEnd) => {
      viewport = snap;
      if (isMoveEnd) {
        viewportPlotCount = stage.countPlotsInViewportBounds(plots, snap.bounds);
        p.onViewportChange?.({ ...snap, viewportPlotCount });
      }
    },
    onCursor: (readout) => {
      cursor = readout;
    },
    onBgcHover: (info) => {
      hoveredBgc = info;
    },
    onBgcClick: (info) => {
      closePopups();
      pinnedBgc = info;
    },
    onPlotSingleClick: (plot) => {
      closePopups();
      p.onSelectPlot?.(plot);
    },
    onPlotOverlapClick: (hits, anchor, lngLat) => {
      [activePin, pinAnchor, overlapPlots, overlapLngLat, overlapAnchor] = [null, null, hits, lngLat, anchor];
    },
    onPinChange: (pin, anchor) => {
      [activePin, pinAnchor] = [pin, anchor];
    },
    onClearOverlap: clearOverlap,
    onRefreshAnchors: () => {
      if (overlapLngLat) overlapAnchor = runtime.project(overlapLngLat);
      if (activePin) pinAnchor = runtime.project([activePin.lon, activePin.lat]);
    },
    onLiveBgcFallback: (active) => {
      liveBgcFallbackActive = active;
      notifyStateSync();
      stageWarning = active
        ? 'Live BGC v13 map service is unavailable. Showing the built-in offline BGC overview layer.'
        : '';
      if (active) p.onWarning?.(stageWarning);
    },
    onInitError: (msg) => {
      stageWarning = msg;
      p.onError?.(msg);
    },
    onReady: notifyStateSync,
  });

  function handleSearchSelectPlot(opt: SearchPlotOption) {
    flyToPlot(opt.plotNumber);
    const full = runtime.getPlotByNumber(opt.plotNumber) ?? plots.find((item) => item.plotNumber === opt.plotNumber);
    if (full) p.onSelectPlot?.(full);
  }

  function handleOverlapPick(item: OverlapPlotItem) {
    const full = overlapPlots.find((pt) => pt.plotNumber === item.plotNumber);
    clearOverlap();
    if (full) p.onSelectPlot?.(full);
  }

  function handleRemovePin(pinId: string) {
    runtime.removePin(pinId);
    if (activePin?.id === pinId) [activePin, pinAnchor] = [null, null];
  }

  async function handleToggleFullscreen() {
    const next = await toggleStageFullscreen(stageEl, zenFallback);
    [isFullscreen, zenFallback] = [next.isFullscreen, next.zenFallback];
    requestAnimationFrame(() => runtime.resize());
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (zenFallback && event.key === 'Escape' && !event.defaultPrevented) {
      event.preventDefault();
      [zenFallback, isFullscreen] = [false, false];
      requestAnimationFrame(() => runtime.resize());
    }
  }

  export function fitToBounds(
    bounds: [[number, number], [number, number]],
    opts?: { padding?: number | PaddingOptions; maxZoom?: number; duration?: number }
  ) {
    runtime.fitToBounds(bounds, opts);
  }
  export function fitToPlots(targetPlots?: readonly eng.MapPlotPoint[]) {
    runtime.fitToPlots(targetPlots);
  }
  export function flyToPlot(plotNumber: string, zoom = 12): boolean {
    return runtime.flyToPlot(plotNumber, zoom);
  }
  export function flyToCoordinate(
    lat: number,
    lon: number,
    opts?: { zoom?: number; dropPin?: boolean; label?: string }
  ) {
    runtime.flyToCoordinate(lat, lon, opts);
  }
  export function loadRectangleBBox(bbox: draw.RectangleBBox, opts?: { replaceSelection?: boolean }): string | null {
    return runtime.loadRectangleBBox(bbox, opts);
  }
  export function loadPolygonRing(
    ring: ReadonlyArray<draw.LonLat>,
    opts?: { replaceSelection?: boolean; mode?: 'polygon' | 'rectangle' }
  ): string | null {
    return runtime.loadPolygonRing(ring, opts);
  }
  export function clearDrawShapes() {
    runtime.clearDrawShapes();
  }
  export function clearAllDraw() {
    runtime.clearAllDraw();
    [activePin, pinAnchor] = [null, null];
  }
  export function setDrawMode(mode: draw.DrawToolMode) {
    runtime.setDrawMode(mode);
  }
  export function getMapBounds(): MapBoundsLike | null {
    return runtime.getMapBounds();
  }
  export function setBasemap(
    basemapId: base.MapBasemapId | base.LegacyMapBasemapId | string,
    nextGoogleHybrid?: base.GoogleHybridConfig | null
  ) {
    basemap = base.normalizeMapBasemapId(basemapId, basemap);
    runtime.setBasemap(basemap, nextGoogleHybrid !== undefined ? nextGoogleHybrid : p.googleHybridConfig);
    persistPrefs();
  }
  export function setVisibility(
    next: Partial<base.MapLayerVisibility>,
    opts?: { wmsLayer?: base.BCOpenMapsWMSLayerId }
  ) {
    visibility = { ...visibility, ...next };
    if (opts?.wmsLayer) wmsLayer = opts.wmsLayer;
    runtime.setVisibility($state.snapshot(visibility), wmsLayer);
    persistPrefs();
  }
  export function evictPMTilesCache(archiveName?: string): number {
    return eng.evictSharedPMTilesCache(archiveName);
  }
  export function reloadBgcLayer(nextCacheVersion?: string) {
    runtime.reloadBgcLayer(nextCacheVersion);
  }
  export function retryLiveBgc(): boolean {
    return runtime.retryLiveBgc();
  }
  export function getDrawState(): draw.DrawControllerState {
    return runtime.getDrawState();
  }

  $effect(() => {
    runtime.syncPlots(plots);
    viewportPlotCount = stage.countPlotsInViewportBounds(
      plots,
      untrack(() => viewport.bounds)
    );
  });
  $effect(() => {
    if (!p.deferInitialFit) runtime.tryDeferredAutoFit();
  });
  $effect(() => {
    runtime.syncMatched(
      liveDrawMatchedIds ?? p.matchedPlotNumbers ?? null,
      liveDrawMatchedIds !== null ? true : Boolean(p.isFiltered)
    );
  });
  $effect(() => {
    runtime.syncActivePlot(p.activePlotNumber || null);
  });
  $effect(() => {
    runtime.syncUtmVectors(p.utmVectors ?? [], showDiscrepancyVectors && visibility.discrepancyVectors);
  });
  $effect(() => {
    runtime.syncGoogleHybrid(basemap, p.googleHybridConfig);
  });
  $effect(() => {
    runtime.syncBgcVersionOrManifest(p.bgcCacheVersion ?? '', p.manifest, p.pmtilesBaseUrl);
  });
  $effect(() => {
    runtime.setPlotAppearance({
      clusterPlots: effectiveClusterPlots,
      clusterMaxZoom: effectiveClusterPlots ? eng.AUTO_CLUSTER_MAX_ZOOM : eng.DEFAULT_CLUSTER_MAX_ZOOM,
      clusterRadius: effectiveClusterPlots ? eng.AUTO_CLUSTER_RADIUS : eng.DEFAULT_CLUSTER_RADIUS,
    });
  });
  $effect(() => {
    runtime.syncDrawSuppression(drawState.mode !== 'idle');
  });

  function mountEngineIfReady() {
    if (!stageMounted || engineMounted || p.deferEngineMount || !canvasEl) return;
    engineMounted = true;
    runtime.mount({
      canvasEl,
      manifest: p.manifest,
      basemap,
      visibility: $state.snapshot(visibility),
      opacity: $state.snapshot(opacity),
      wmsLayer,
      googleHybrid: p.googleHybridConfig,
      pmtilesBaseUrl: p.pmtilesBaseUrl,
      bgcCacheVersion: p.bgcCacheVersion,
      isWebMode,
      showAdminBoundaries,
      showDiscrepancyVectors,
      clusterPlots: effectiveClusterPlots,
      colorBy,
      initialBounds: p.initialBounds,
      initialCenter: p.initialCenter,
      initialZoom: p.initialZoom,
      deferInitialFit: Boolean(p.deferInitialFit),
    });
  }

  $effect(() => {
    void [p.deferEngineMount, canvasEl];
    mountEngineIfReady();
  });

  onMount(() => {
    if (!canvasEl) return;
    stageMounted = true;
    const unbindHost = bindStageHostListeners(() => stageEl, {
      onOnline: () => {
        isOffline = false;
        if (liveBgcFallbackActive) runtime.promoteOverviewFallback(false);
        notifyStateSync();
      },
      onOffline: () => {
        isOffline = true;
        runtime.promoteOverviewFallback(true);
        notifyStateSync();
      },
      onFullscreenChange: (isNative) => {
        isFullscreen = isNative || zenFallback;
        requestAnimationFrame(() => runtime.resize());
      },
    });
    mountEngineIfReady();
    return unbindHost;
  });

  onDestroy(() => {
    runtime.destroy();
  });
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<div class="vmo-stage" class:vmo-stage-zen={zenFallback} bind:this={stageEl} data-shared-map-stage>
  <div
    bind:this={canvasEl}
    class="vmo-stage-canvas"
    class:is-drawing={drawState.mode !== 'idle'}
    role="region"
    aria-label={p.ariaLabel ?? 'Interactive VPro geospatial map'}
    data-testid={p.dataTestId ?? 'maplibre-geospatial-canvas'}
  ></div>

  <div class="vmo-stage-left-band">
    {#if p.leftOverlay}<div class="vmo-stage-left-slot">{@render p.leftOverlay()}</div>{/if}
    <div class="vmo-stage-top-left-stack">
      <MapSearchJumpBar
        bind:query={plotSearch}
        plotOptions={searchPlotOptions}
        {parsedCoordinate}
        placeholder={p.searchPlaceholder}
        distinctZones={p.distinctZones}
        bind:zoneFilter
        refreshing={p.refreshing}
        exportLabel={p.exportLabel}
        exportDisabled={p.exportDisabled}
        onSelectPlot={handleSearchSelectPlot}
        onJumpCoordinate={(coord) =>
          flyToCoordinate(coord.lat, coord.lon, { zoom: 12, dropPin: true, label: coord.label })}
        onRefresh={p.onRefresh}
        onExport={p.onExport}
        actions={p.headerActions}
      />
      <MapDrawToolbar
        hud={drawState}
        applyLabel={p.applySelectionLabel}
        onSelectMode={setDrawMode}
        onUndo={() => runtime.undoDraw()}
        onDeleteSelected={() => runtime.deleteSelectedDraw()}
        onClearAll={clearAllDraw}
        onFinishMode={() => setDrawMode('idle')}
        onApplySelection={p.onApplySelection ? () => p.onApplySelection?.(drawState) : undefined}
      />
      {#if stageWarning || p.alertOverlay}
        <div class="vmo-stage-alert-slot">
          {#if stageWarning}
            <div class="vmo-stage-warning" role="status" data-stage-warning-banner>
              <span class="vmo-stage-warning-text">{stageWarning}</span>
              {#if liveBgcFallbackActive && !isOffline}
                <button
                  type="button"
                  class="vmo-stage-warning-retry"
                  data-stage-retry-live-bgc
                  onclick={() => {
                    stageWarning = '';
                    runtime.retryLiveBgc();
                  }}
                >
                  Retry
                </button>
              {/if}
              <button
                type="button"
                class="vmo-stage-warning-dismiss"
                aria-label="Dismiss map notice"
                onclick={() => (stageWarning = '')}
              >
                &times;
              </button>
            </div>
          {/if}
          {#if p.alertOverlay}{@render p.alertOverlay()}{/if}
        </div>
      {/if}
    </div>
  </div>

  <div class="vmo-stage-right-band">
    <div class="vmo-stage-top-right-stack">
      <MapLayersPopover
        bind:open={layersOpen}
        basemaps={base.MAP_BASEMAP_OPTIONS}
        activeBasemapId={basemap}
        {visibility}
        {opacity}
        wmsOptions={base.BC_OPENMAPS_WMS_OPTIONS}
        wmsLayerId={wmsLayer}
        clusterPlots={effectiveClusterPlots}
        colorMode={colorBy}
        {showAdminBoundaries}
        {showWmsOverlay}
        {showDiscrepancyVectors}
        {show3DTilt}
        {isOffline}
        onSelectBasemap={(id) => setBasemap(id)}
        onVisibilityChange={(next) => setVisibility(next)}
        onOpacityChange={(next) => {
          opacity = next;
          runtime.setOpacity(next);
          persistPrefs();
        }}
        onSelectWmsLayer={(id) => {
          wmsLayer = id as base.BCOpenMapsWMSLayerId;
          runtime.setWmsLayer(wmsLayer);
          persistPrefs();
        }}
        onClusterPlotsChange={(clustered) => {
          clusterPlots = clustered;
          clusterPlotsExplicit = true;
          runtime.setPlotAppearance({
            clusterPlots: clustered,
            clusterMaxZoom: clustered ? eng.AUTO_CLUSTER_MAX_ZOOM : eng.DEFAULT_CLUSTER_MAX_ZOOM,
            clusterRadius: clustered ? eng.AUTO_CLUSTER_RADIUS : eng.DEFAULT_CLUSTER_RADIUS,
          });
          persistPrefs();
        }}
        onColorModeChange={(mode) => {
          colorBy = mode;
          runtime.setPlotAppearance({ colorBy: mode });
          persistPrefs();
        }}
        onOpenOfflineSync={p.onOpenOfflineSync}
        onOpenCustomTiles={p.onOpenCustomTiles}
      />
      <MapNavCluster
        bearing={viewport.bearing}
        pitch={viewport.pitch}
        zoom={viewport.zoom}
        minZoom={eng.DEFAULT_ENGINE_MIN_ZOOM}
        maxZoom={eng.DEFAULT_ENGINE_MAX_ZOOM}
        {isFullscreen}
        fitDisabled={plots.length === 0}
        onZoomIn={() => runtime.zoomIn()}
        onZoomOut={() => runtime.zoomOut()}
        onResetNorth={() => runtime.resetNorth()}
        onFitExtent={() => fitToPlots()}
        onToggleFullscreen={() => void handleToggleFullscreen()}
      />
    </div>
    {#if p.rightOverlay}<div class="vmo-stage-right-slot">{@render p.rightOverlay()}</div>{/if}
  </div>

  <div class="vmo-stage-bottom-left">
    <MapHudStatusStrip
      {activeBgc}
      isBgcPinned={Boolean(pinnedBgc)}
      {cursor}
      zoom={viewport.zoom}
      {viewportPlotCount}
      totalPlotCount={plots.length}
      matchedPlotCount={p.matchedPlotNumbers ? p.matchedPlotNumbers.size : undefined}
      isFiltered={p.isFiltered}
      aoiMatchedCount={drawState.matchedPlotCount}
      colorMode={colorBy}
      clusterPlots={effectiveClusterPlots}
      showDiscrepancyLegend={showDiscrepancyVectors}
      attributions={activeAttributions}
      bind:legendOpen
      onClearPinnedBgc={() => {
        pinnedBgc = null;
      }}
    />
  </div>

  {#if p.bottomOverlay}<div class="vmo-stage-bottom-slot">{@render p.bottomOverlay()}</div>{/if}

  {#if overlapItems.length > 1}
    <MapOverlapPickerPopup
      plots={overlapItems}
      anchor={overlapAnchor}
      containerWidth={stageEl?.clientWidth}
      containerHeight={stageEl?.clientHeight}
      onSelectPlot={handleOverlapPick}
      onClose={clearOverlap}
    />
  {/if}

  {#if activePin}
    <MapPinCardPopup
      pin={activePin}
      anchor={pinAnchor}
      containerWidth={stageEl?.clientWidth}
      containerHeight={stageEl?.clientHeight}
      onClose={() => {
        activePin = null;
        pinAnchor = null;
      }}
      onRemovePin={handleRemovePin}
    />
  {/if}
</div>

<style>
  .vmo-stage-warning-retry {
    padding: 2px 7px;
    border: 1px solid var(--vpro-warning-border);
    border-radius: var(--vpro-radius-xs, 3px);
    background: var(--vpro-surface);
    color: var(--vpro-navy);
    font-size: 11px;
    font-weight: 700;
    line-height: 1.2;
    cursor: pointer;
    flex-shrink: 0;
    white-space: nowrap;
  }
  .vmo-stage-warning-retry:hover {
    background: var(--vpro-navy-tint);
    border-color: var(--vpro-navy);
  }
</style>
