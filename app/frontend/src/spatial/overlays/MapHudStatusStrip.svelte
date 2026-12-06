<script lang="ts">
  import { List, X } from '@lucide/svelte';
  import MapLegendPopover from './MapLegendPopover.svelte';
  import {
    formatLatLon,
    formatUtmCompact,
    resolveBecZoneColor,
    type BGCFeatureInspectInfo,
    type CursorReadout,
    type PlotColorMode,
  } from './overlayTypes';

  let {
    activeBgc = null,
    isBgcPinned = false,
    cursor = null,
    zoom,
    viewportPlotCount = 0,
    totalPlotCount,
    matchedPlotCount,
    isFiltered = false,
    aoiMatchedCount = 0,
    colorMode = 'status',
    clusterPlots = false,
    showDiscrepancyLegend = true,
    attributions = [],
    attributionText = '',
    legendOpen = $bindable(false),
    onClearPinnedBgc,
  }: {
    activeBgc?: BGCFeatureInspectInfo | null;
    isBgcPinned?: boolean;
    cursor?: CursorReadout;
    zoom?: number;
    viewportPlotCount?: number;
    totalPlotCount?: number;
    matchedPlotCount?: number;
    isFiltered?: boolean;
    aoiMatchedCount?: number;
    colorMode?: PlotColorMode;
    clusterPlots?: boolean;
    showDiscrepancyLegend?: boolean;
    attributions?: readonly string[];
    attributionText?: string;
    legendOpen?: boolean;
    onClearPinnedBgc?: () => void;
  } = $props();

  let stripRoot = $state<HTMLDivElement | undefined>(undefined);
  let legendBtn = $state<HTMLButtonElement | undefined>(undefined);

  const bgcDotColor = $derived(resolveBecZoneColor(activeBgc?.zone || activeBgc?.bgcUnit));
  const latLonText = $derived(cursor ? formatLatLon(cursor.lat, cursor.lon, 4) : '');
  const utmText = $derived(cursor ? formatUtmCompact(cursor.utmZone, cursor.utmEasting, cursor.utmNorthing) : null);
  const displayZoom = $derived(
    cursor && Number.isFinite(cursor.zoom)
      ? cursor.zoom
      : typeof zoom === 'number' && Number.isFinite(zoom)
        ? zoom
        : null
  );

  const plotSummaryText = $derived.by(() => {
    if (isFiltered && typeof matchedPlotCount === 'number') {
      return `${matchedPlotCount.toLocaleString()} selected · ${viewportPlotCount.toLocaleString()} in view`;
    }
    if (typeof totalPlotCount === 'number' && totalPlotCount > 0) {
      return `${viewportPlotCount.toLocaleString()} / ${totalPlotCount.toLocaleString()} plots`;
    }
    return `${viewportPlotCount.toLocaleString()} in view`;
  });

  function handleWindowPointerDown(event: MouseEvent) {
    if (!legendOpen) return;
    const target = event.target as Node | null;
    if (stripRoot && target && !stripRoot.contains(target)) {
      legendOpen = false;
    }
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (legendOpen && event.key === 'Escape') {
      event.preventDefault();
      legendOpen = false;
      legendBtn?.focus();
    }
  }
</script>

<svelte:window onmousedown={handleWindowPointerDown} onkeydown={handleWindowKeydown} />

<div class="vmo-hud-anchor" bind:this={stripRoot}>
  {#if legendOpen}
    <div class="vmo-legend-slot">
      <MapLegendPopover
        {colorMode}
        {clusterPlots}
        {isFiltered}
        {aoiMatchedCount}
        {showDiscrepancyLegend}
        {attributions}
        {attributionText}
        onClose={() => {
          legendOpen = false;
          legendBtn?.focus();
        }}
      />
    </div>
  {/if}

  <div class="vmo-hud-strip" role="region" aria-label="Map coordinates and BGC status" data-map-hud-strip>
    <div
      class="vmo-hud-bgc"
      class:is-pinned={isBgcPinned && Boolean(activeBgc)}
      role="status"
      aria-live="polite"
      data-bgc-feature-inspector
    >
      {#if activeBgc && activeBgc.bgcUnit}
        <span class="vmo-hud-bgc-dot" style={`background:${bgcDotColor};`} aria-hidden="true"></span>
        <span class="vmo-hud-bgc-code">{activeBgc.bgcUnit}</span>
        {#if activeBgc.zoneName}
          <span class="vmo-hud-bgc-name">{activeBgc.zoneName}</span>
        {/if}
        {#if isBgcPinned && onClearPinnedBgc}
          <button
            type="button"
            class="vmo-hud-clear-pin"
            aria-label="Clear pinned BGC unit"
            title="Clear pinned BGC unit"
            onclick={onClearPinnedBgc}
          >
            <X size={12} aria-hidden="true" />
          </button>
        {/if}
      {:else}
        <span class="vmo-hud-placeholder">Hover map for BGC unit</span>
      {/if}
    </div>

    <span class="vmo-hud-sep" aria-hidden="true"></span>

    <div class="vmo-hud-coords tabular-nums" data-map-cursor-readout>
      {#if latLonText}
        <span>{latLonText}</span>
        {#if utmText}
          <span class="vmo-hud-utm">· {utmText}</span>
        {/if}
      {:else}
        <span class="vmo-hud-placeholder">Move cursor for coordinates</span>
      {/if}
      {#if displayZoom !== null}
        <span class="vmo-hud-zoom">· z{displayZoom.toFixed(1)}</span>
      {/if}
    </div>

    <span class="vmo-hud-sep vmo-hud-sep-plots" aria-hidden="true"></span>

    <span class="vmo-hud-plots tabular-nums" data-map-viewport-count>{plotSummaryText}</span>

    <button
      bind:this={legendBtn}
      type="button"
      class="vmo-hud-legend-btn"
      class:is-open={legendOpen}
      aria-expanded={legendOpen}
      aria-haspopup="dialog"
      onclick={() => {
        legendOpen = !legendOpen;
      }}
      data-map-legend-toggle
    >
      <List size={13} aria-hidden="true" />
      <span>Legend</span>
    </button>
  </div>
</div>
