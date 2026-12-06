<script lang="ts">
  import { AlertTriangle, X } from '@lucide/svelte';
  import {
    clampPopupAnchor,
    resolveBecZoneColor,
    type OverlapPlotItem,
    type OverlayScreenAnchor,
  } from './overlayTypes';

  let {
    plots = [],
    anchor = null,
    containerWidth,
    containerHeight,
    subtitle = 'Multiple plots share this location or 10 km grid cell.',
    onSelectPlot,
    onClose,
  }: {
    plots: readonly OverlapPlotItem[];
    anchor?: OverlayScreenAnchor | null;
    containerWidth?: number;
    containerHeight?: number;
    subtitle?: string;
    onSelectPlot: (plot: OverlapPlotItem) => void;
    onClose: () => void;
  } = $props();

  let cardEl = $state<HTMLDivElement | undefined>(undefined);

  const clampedPos = $derived(clampPopupAnchor(anchor, 286, 290, containerWidth, containerHeight));
  const positionStyle = $derived(clampedPos ? `left:${clampedPos.left}px;top:${clampedPos.top}px;` : '');

  function handleWindowKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') {
      event.preventDefault();
      onClose();
    }
  }

  function handleWindowPointerDown(event: MouseEvent) {
    if (!anchor) return;
    const target = event.target as Node | null;
    if (cardEl && target && !cardEl.contains(target)) {
      onClose();
    }
  }

  function handleListKeydown(event: KeyboardEvent) {
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
    const rows = cardEl?.querySelectorAll<HTMLButtonElement>('.vmo-overlap-row');
    if (!rows || rows.length === 0) return;
    event.preventDefault();
    const active = document.activeElement as HTMLButtonElement | null;
    const idx = Array.from(rows).indexOf(active as HTMLButtonElement);
    const nextIdx =
      event.key === 'ArrowDown' ? (idx < 0 ? 0 : (idx + 1) % rows.length) : idx <= 0 ? rows.length - 1 : idx - 1;
    rows[nextIdx]?.focus();
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} onmousedown={handleWindowPointerDown} />

<div
  bind:this={cardEl}
  class="vmo-popup-card vmo-overlap-card"
  class:is-anchored={Boolean(clampedPos)}
  style={positionStyle}
  role="dialog"
  aria-label={`Choose from ${plots.length} overlapping plots`}
  data-map-overlap-picker
>
  <header class="vmo-popup-head">
    <div class="vmo-popup-head-copy">
      <h3 class="vmo-popup-title">Overlapping Plots ({plots.length})</h3>
      {#if subtitle}
        <p class="vmo-popup-subtitle">{subtitle}</p>
      {/if}
    </div>
    <button type="button" class="vmo-icon-btn" aria-label="Close plot picker" onclick={onClose}>
      <X size={15} aria-hidden="true" />
    </button>
  </header>

  <div
    class="vmo-overlap-list"
    role="listbox"
    aria-label="Overlapping plots at this point"
    tabindex="-1"
    onkeydown={handleListKeydown}
  >
    {#each plots as item (item.plotNumber)}
      <button
        type="button"
        class="vmo-overlap-row"
        role="option"
        aria-selected="false"
        onclick={() => onSelectPlot(item)}
        data-overlap-plot={item.plotNumber}
      >
        <div class="vmo-overlap-row-top">
          <span class="vmo-overlap-plot-id tabular-nums">{item.plotNumber}</span>
          {#if item.bgc}
            <span class="vmo-overlap-bgc">
              <i class="vmo-mini-dot" style={`background:${resolveBecZoneColor(item.bgc)};`} aria-hidden="true"></i>
              {item.bgc}
            </span>
          {/if}
          {#if item.flagged}
            <span class="vmo-flag-chip" title="Flagged coordinate or BGC discrepancy">
              <AlertTriangle size={11} aria-hidden="true" />
              <span>Flag</span>
            </span>
          {/if}
        </div>
        {#if item.siteUnit || item.projectId}
          <div class="vmo-overlap-row-meta">
            {#if item.siteUnit}
              <span>SU: {item.siteUnit}</span>
            {/if}
            {#if item.siteUnit && item.projectId}
              <span aria-hidden="true">·</span>
            {/if}
            {#if item.projectId}
              <span>{item.projectId}</span>
            {/if}
          </div>
        {/if}
      </button>
    {/each}
  </div>
</div>
