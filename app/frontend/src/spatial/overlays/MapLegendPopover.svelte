<script lang="ts">
  import { X } from '@lucide/svelte';
  import { OVERLAY_BEC_ZONE_ENTRIES, type PlotColorMode } from './overlayTypes';

  let {
    colorMode = 'status',
    clusterPlots = false,
    isFiltered = false,
    aoiMatchedCount = 0,
    showDiscrepancyLegend = true,
    attributions = [],
    attributionText = '',
    onClose,
  }: {
    colorMode?: PlotColorMode;
    clusterPlots?: boolean;
    isFiltered?: boolean;
    aoiMatchedCount?: number;
    showDiscrepancyLegend?: boolean;
    attributions?: readonly string[];
    attributionText?: string;
    onClose?: () => void;
  } = $props();

  const resolvedAttributions = $derived.by(() => {
    const list: string[] = [];
    for (const item of attributions) {
      const trimmed = item.trim();
      if (trimmed && !list.includes(trimmed)) list.push(trimmed);
    }
    const extra = attributionText.trim();
    if (extra && !list.includes(extra)) list.push(extra);
    return list;
  });
</script>

<div class="vmo-legend-popover" role="dialog" aria-label="Map legend" data-map-legend-popover>
  <header class="vmo-popover-head">
    <span class="vmo-popover-title">Map Legend</span>
    {#if onClose}
      <button type="button" class="vmo-icon-btn" aria-label="Close legend" onclick={onClose}>
        <X size={15} aria-hidden="true" />
      </button>
    {/if}
  </header>

  <div class="vmo-popover-scroll">
    <div class="vmo-popover-section">
      <div class="vmo-section-label">Plots &amp; Selection</div>
      <div class="vmo-legend-symbols">
        {#if colorMode === 'status'}
          <div class="vmo-legend-sym-item">
            <span class="vmo-sym-dot vmo-sym-dot-verified" aria-hidden="true"></span>
            <span>{isFiltered ? 'Matched / Verified Plot' : 'Verified Plot'}</span>
          </div>
          {#if isFiltered}
            <div class="vmo-legend-sym-item">
              <span class="vmo-sym-dot vmo-sym-dot-muted" aria-hidden="true"></span>
              <span>Unfiltered Plot</span>
            </div>
          {/if}
          {#if showDiscrepancyLegend}
            <div class="vmo-legend-sym-item">
              <span class="vmo-sym-dot vmo-sym-dot-flag" aria-hidden="true"></span>
              <span>BGC or UTM Discrepancy</span>
            </div>
          {/if}
        {:else if colorMode === 'zone'}
          <div class="vmo-legend-sym-item">
            <span class="vmo-sym-dot vmo-sym-dot-zone" aria-hidden="true"></span>
            <span>Plots coloured by BEC Zone (see palette below)</span>
          </div>
        {:else}
          <div class="vmo-legend-sym-item">
            <span class="vmo-sym-dot vmo-sym-dot-su" aria-hidden="true"></span>
            <span>Plots coloured by Site Unit</span>
          </div>
        {/if}

        {#if clusterPlots}
          <div class="vmo-legend-sym-item">
            <span class="vmo-sym-cluster tabular-nums" aria-hidden="true">12</span>
            <span>Plot Cluster (click to zoom in)</span>
          </div>
        {/if}

        <div class="vmo-legend-sym-item">
          <span class="vmo-sym-aoi" aria-hidden="true"></span>
          <span>
            Drawn Selection Area{aoiMatchedCount > 0 ? ` (${aoiMatchedCount.toLocaleString()} inside)` : ''}
          </span>
        </div>
      </div>
    </div>

    <div class="vmo-popover-section">
      <div class="vmo-section-label">BC BEC v13 Zones ({OVERLAY_BEC_ZONE_ENTRIES.length})</div>
      <div class="vmo-bec-grid">
        {#each OVERLAY_BEC_ZONE_ENTRIES as zone (zone.code)}
          <div class="vmo-bec-item" title={`${zone.code} - ${zone.name}`}>
            <span class="vmo-bec-swatch" style={`background:${zone.color};`} aria-hidden="true"></span>
            <span class="vmo-bec-code">{zone.code}</span>
            <span class="vmo-bec-name">{zone.name}</span>
          </div>
        {/each}
      </div>
    </div>

    {#if resolvedAttributions.length > 0}
      <div class="vmo-popover-section vmo-legend-attrib">
        <div class="vmo-section-label">Map Sources</div>
        {#each resolvedAttributions as line (line)}
          <p class="vmo-attrib-line">{line}</p>
        {/each}
      </div>
    {/if}
  </div>
</div>
