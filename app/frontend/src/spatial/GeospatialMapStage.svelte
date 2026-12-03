<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { SpatialWorkbenchPayload } from '../../bindings/github.com/boostao/vpro/app';
  import type { GeoPackageExportOutcome } from '../../bindings/github.com/boostao/vpro/app/internal/interchange/models';
  import {
    BGC_FEATURE_INSPECT_EVENT,
    DEFAULT_BC_WMS_LAYER,
    DEFAULT_MAP_BASEMAP,
    INITIAL_LAYER_OPACITY,
    isAbsoluteFilesystemPath,
    type BCOpenMapsWMSLayerId,
    type BGCFeatureInspectInfo,
    type GoogleHybridConfig,
    type MapBasemapId,
    type MapLayerOpacity,
    type MapLayerVisibility,
    type SpatialComputeBackendInfo,
    type SpatialGpkgExportInput,
  } from './geospatialWorkbench';
  import SpatialGpkgExportPanel from './SpatialGpkgExportPanel.svelte';
  import SpatialMapLegend from './SpatialMapLegend.svelte';
  import SpatialWorkbenchHeader from './SpatialWorkbenchHeader.svelte';

  let {
    contextId,
    project,
    computeInfo,
    payload = null,
    flatGeobufCount = 0,
    discrepancyCount = 0,
    plotCount = 0,
    distinctZones = [],
    visibility = $bindable<MapLayerVisibility>(),
    basemap = $bindable<MapBasemapId>(DEFAULT_MAP_BASEMAP),
    wmsLayer = $bindable<BCOpenMapsWMSLayerId>(DEFAULT_BC_WMS_LAYER),
    layerOpacity = $bindable<MapLayerOpacity>({ ...INITIAL_LAYER_OPACITY }),
    googleHybridConfig = { tileUrlTemplate: '', apiKey: '' },
    zoneFilter = $bindable(''),
    plotSearch = $bindable(''),
    pmtilesArchiveWarning = '',
    gpkgPanelOpen = $bindable(false),
    gpkgDestPath = $bindable(''),
    gpkgExporting = false,
    gpkgOutcome = null,
    loading = false,
    mutating = false,
    aoiDrawMode = false,
    aoiMatchedCount = 0,
    viewportMatchedCount = 0,
    inspectedBgcFeature = null,
    mapContainer = $bindable<HTMLDivElement | undefined>(),
    onApplyLayers,
    onApplyOpacity,
    onRefreshDeck,
    onFitBounds,
    onRefreshStream,
    onExportGpkg,
    onOpenLayersSyncTab,
    children,
  }: {
    contextId: string;
    project: string;
    computeInfo: SpatialComputeBackendInfo;
    payload?: SpatialWorkbenchPayload | null;
    flatGeobufCount?: number;
    discrepancyCount?: number;
    plotCount?: number;
    distinctZones?: string[];
    visibility: MapLayerVisibility;
    basemap?: MapBasemapId;
    wmsLayer?: BCOpenMapsWMSLayerId;
    layerOpacity?: MapLayerOpacity;
    googleHybridConfig?: GoogleHybridConfig;
    zoneFilter?: string;
    plotSearch?: string;
    pmtilesArchiveWarning?: string;
    gpkgPanelOpen?: boolean;
    gpkgDestPath?: string;
    gpkgExporting?: boolean;
    gpkgOutcome?: GeoPackageExportOutcome | null;
    loading?: boolean;
    mutating?: boolean;
    aoiDrawMode?: boolean;
    aoiMatchedCount?: number;
    viewportMatchedCount?: number;
    inspectedBgcFeature?: BGCFeatureInspectInfo | null;
    mapContainer?: HTMLDivElement | undefined;
    onApplyLayers: () => void;
    onApplyOpacity: () => void;
    onRefreshDeck: () => void;
    onFitBounds: () => void;
    onRefreshStream: () => void;
    onExportGpkg: (opts: SpatialGpkgExportInput) => Promise<void> | void;
    onOpenLayersSyncTab?: () => void;
    children: Snippet;
  } = $props();

  let hoveredBgcFeature = $state<BGCFeatureInspectInfo | null>(null);
  let pinnedBgcFeature = $state<BGCFeatureInspectInfo | null>(null);
  const activeBgcFeature = $derived(inspectedBgcFeature ?? pinnedBgcFeature ?? hoveredBgcFeature);

  $effect(() => {
    const el = mapContainer;
    if (!el || typeof el.addEventListener !== 'function') return;
    const handleInspect = (event: Event) => {
      const detail = (event as CustomEvent<{ mode?: 'hover' | 'click'; feature?: BGCFeatureInspectInfo | null }>)
        .detail;
      if (!detail) return;
      if (detail.mode === 'click') {
        pinnedBgcFeature = detail.feature ?? null;
      } else {
        hoveredBgcFeature = detail.feature ?? null;
      }
    };
    el.addEventListener(BGC_FEATURE_INSPECT_EVENT, handleInspect);
    return () => {
      el.removeEventListener(BGC_FEATURE_INSPECT_EVENT, handleInspect);
    };
  });
</script>

<SpatialWorkbenchHeader
  {contextId}
  {project}
  {computeInfo}
  {payload}
  {flatGeobufCount}
  {discrepancyCount}
  {plotCount}
  {distinctZones}
  bind:visibility
  bind:basemap
  bind:wmsLayer
  bind:layerOpacity
  {googleHybridConfig}
  bind:zoneFilter
  bind:plotSearch
  {loading}
  {mutating}
  {gpkgExporting}
  {onApplyLayers}
  {onApplyOpacity}
  {onRefreshDeck}
  {onFitBounds}
  {onRefreshStream}
  {onOpenLayersSyncTab}
  onToggleGpkgPanel={(defaultPath) => {
    if (defaultPath && (!gpkgDestPath.trim() || !isAbsoluteFilesystemPath(gpkgDestPath))) {
      gpkgDestPath = defaultPath;
    }
    gpkgPanelOpen = !gpkgPanelOpen;
  }}
/>

{#if pmtilesArchiveWarning}
  <div class="wb-alert wb-alert-warn" role="alert" data-pmtiles-fallback-warning>
    {pmtilesArchiveWarning}
  </div>
{/if}

{#if gpkgPanelOpen}
  <SpatialGpkgExportPanel
    bind:gpkgDestPath
    {gpkgExporting}
    {gpkgOutcome}
    {loading}
    {mutating}
    onExport={onExportGpkg}
    onClose={() => {
      gpkgPanelOpen = false;
    }}
  />
{/if}

<div class="wb-main-split">
  <div class="wb-map-stage">
    <div
      bind:this={mapContainer}
      class="wb-map-canvas"
      class:wb-crosshair={aoiDrawMode}
      data-testid="maplibre-geospatial-canvas"
    ></div>
    {#if activeBgcFeature}
      <div class="wb-bgc-inspector" role="status" aria-live="polite" data-bgc-feature-inspector>
        <div class="wb-bgc-inspector-head">
          <span class="wb-bgc-inspector-code">{activeBgcFeature.bgcUnit}</span>
          {#if activeBgcFeature.zone}
            <span class="wb-bgc-inspector-zone">Zone {activeBgcFeature.zone}</span>
          {/if}
          {#if pinnedBgcFeature && !inspectedBgcFeature}
            <button
              type="button"
              class="wb-bgc-inspector-close"
              aria-label="Clear selected BGC unit"
              onclick={() => {
                pinnedBgcFeature = null;
              }}
            >
              Clear
            </button>
          {/if}
        </div>
        {#if activeBgcFeature.zoneName}
          <div class="wb-bgc-inspector-name">{activeBgcFeature.zoneName}</div>
        {/if}
        {#if activeBgcFeature.lngLat}
          <div class="wb-bgc-inspector-coords mono">
            {activeBgcFeature.lngLat[1].toFixed(4)} N, {activeBgcFeature.lngLat[0].toFixed(4)} E
          </div>
        {/if}
      </div>
    {/if}
    <SpatialMapLegend
      {aoiMatchedCount}
      {viewportMatchedCount}
      {basemap}
      {googleHybridConfig}
      forestRegions={Boolean(visibility.forestRegions)}
      bcOpenMapsWMS={visibility.bcOpenMapsWMS}
      {wmsLayer}
    />
  </div>
  {@render children()}
</div>

<style>
  .wb-alert-warn {
    background: var(--vpro-canvas);
    border: 1px solid var(--vpro-border);
    border-left: 4px solid var(--vpro-gold);
    color: var(--vpro-navy);
    padding: 0.5rem 0.75rem;
    border-radius: 0.25rem;
    font-size: 0.875rem;
    margin: 0.35rem 0;
  }
  .wb-bgc-inspector {
    position: absolute;
    top: 0.6rem;
    left: 0.6rem;
    z-index: 4;
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    padding: 0.42rem 0.6rem;
    border-radius: 5px;
    border: 1px solid var(--vpro-border);
    border-left: 3px solid var(--vpro-gold);
    background: var(--vpro-surface);
    color: var(--vpro-ink);
    box-shadow: 0 2px 8px rgba(0, 34, 68, 0.14);
    max-width: 240px;
    font-size: 0.74rem;
    line-height: 1.3;
  }
  .wb-bgc-inspector-head {
    display: flex;
    align-items: center;
    gap: 0.4rem;
  }
  .wb-bgc-inspector-code {
    font-weight: 700;
    color: var(--vpro-navy);
    font-size: 0.82rem;
  }
  .wb-bgc-inspector-zone {
    font-size: 0.68rem;
    font-weight: 600;
    padding: 0.08rem 0.35rem;
    border-radius: 999px;
    background: var(--vpro-canvas);
    border: 1px solid var(--vpro-border);
    color: var(--vpro-navy);
  }
  .wb-bgc-inspector-close {
    margin-left: auto;
    border: none;
    background: transparent;
    color: var(--vpro-ink-secondary);
    font-size: 0.68rem;
    font-weight: 600;
    text-decoration: underline;
    cursor: pointer;
    padding: 0;
  }
  .wb-bgc-inspector-name {
    color: var(--vpro-ink-secondary);
    font-size: 0.71rem;
  }
  .wb-bgc-inspector-coords {
    color: var(--vpro-ink-secondary);
    font-size: 0.67rem;
  }
</style>
