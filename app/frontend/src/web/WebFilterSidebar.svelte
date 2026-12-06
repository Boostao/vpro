<script lang="ts">
  import { ChevronLeft, ChevronRight, Filter, RotateCcw } from '@lucide/svelte';
  import type { DrawToolMode } from '../spatial/draw/drawKit';
  import {
    countActiveFilters,
    type BECMasterBoundingBox,
    type BECMasterFilterOptions,
    type BECMasterFilterState,
  } from './webBECMasterFilter';
  import WebFilterAttributesSection from './WebFilterAttributesSection.svelte';
  import WebFilterQualitySection from './WebFilterQualitySection.svelte';
  import WebFilterSelectModeSection from './WebFilterSelectModeSection.svelte';

  let {
    options,
    filter = $bindable(),
    collapsed = $bindable(false),
    activeDrawMode = 'idle',
    drawAreaKm2 = null,
    drawMatchedCount = 0,
    loadingOptions = false,
    applying = false,
    onApply,
    onClear,
    onStartDrawTool,
    onClearSpatialShapes,
    onBBoxInputChange,
  }: {
    options: BECMasterFilterOptions | null;
    filter: BECMasterFilterState;
    collapsed?: boolean;
    activeDrawMode?: DrawToolMode;
    drawAreaKm2?: number | null;
    drawMatchedCount?: number;
    loadingOptions?: boolean;
    applying?: boolean;
    onApply: () => void;
    onClear: () => void;
    onStartDrawTool?: (mode: DrawToolMode) => void;
    onClearSpatialShapes?: () => void;
    onBBoxInputChange?: (nextBox: BECMasterBoundingBox | null) => void;
  } = $props();

  const activeCount = $derived(countActiveFilters(filter));

  function toggleValue(list: readonly string[], value: string): string[] {
    if (list.includes(value)) {
      return list.filter((item) => item !== value);
    }
    return [...list, value];
  }
</script>

<aside class="web-filter-sidebar" class:collapsed aria-label="Select and Filter Plots" data-web-filter-sidebar>
  {#if collapsed}
    <button
      type="button"
      class="web-filter-pill"
      aria-label={activeCount > 0 ? `Open Filters (${activeCount} active)` : 'Open Select & Filter Plots'}
      aria-expanded="false"
      title="Open Select & Filter Plots"
      onclick={() => (collapsed = false)}
      data-filter-collapse-btn
    >
      <Filter size={14} aria-hidden="true" />
      <span>Filters</span>
      {#if activeCount > 0}
        <span class="web-filter-badge tabular-nums" data-active-filter-count>{activeCount}</span>
      {/if}
      <ChevronRight size={14} aria-hidden="true" />
    </button>
  {:else}
    <div class="web-filter-card">
      <div class="web-filter-header">
        <div class="web-filter-title-row">
          <Filter size={15} class="web-filter-icon" aria-hidden="true" />
          <h2 class="web-filter-heading">Select &amp; Filter Plots</h2>
          {#if activeCount > 0}
            <span class="web-filter-badge tabular-nums" data-active-filter-count>{activeCount}</span>
          {/if}
        </div>
        <button
          type="button"
          class="web-collapse-btn"
          aria-label="Collapse filter panel"
          aria-expanded="true"
          title="Collapse filter panel"
          onclick={() => (collapsed = true)}
          data-filter-collapse-btn
        >
          <ChevronLeft size={16} aria-hidden="true" />
        </button>
      </div>

      <div class="web-filter-scroll">
        {#if loadingOptions && !options}
          <p class="web-filter-status" role="status">Loading filter choices...</p>
        {/if}

        <WebFilterSelectModeSection
          {options}
          bind:filter
          {activeDrawMode}
          {drawAreaKm2}
          {drawMatchedCount}
          {toggleValue}
          {onStartDrawTool}
          {onClearSpatialShapes}
          {onBBoxInputChange}
        />
        <WebFilterAttributesSection {options} bind:filter {toggleValue} />
        <WebFilterQualitySection {options} bind:filter {toggleValue} />
      </div>

      <div class="web-filter-footer">
        <button type="button" class="web-apply-btn" disabled={applying} onclick={onApply} data-filter-apply-btn>
          {applying ? 'Applying...' : 'Apply'}
        </button>
        <button type="button" class="web-clear-btn" disabled={applying} onclick={onClear} data-filter-clear-btn>
          <RotateCcw size={13} aria-hidden="true" />
          <span>Clear Selections</span>
        </button>
      </div>
    </div>
  {/if}
</aside>

<style>
  .web-filter-sidebar {
    display: flex;
    flex-direction: column;
    height: 100%;
    max-height: 100%;
    min-height: 0;
    flex-shrink: 0;
    pointer-events: none;
    font-family: var(--vpro-font-sans);
    color: var(--vpro-ink);
  }

  .web-filter-sidebar.collapsed {
    width: auto;
    height: auto;
  }

  .web-filter-pill {
    pointer-events: auto;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 36px;
    padding: 0 11px;
    border-radius: var(--vpro-radius-md);
    border: 1px solid var(--vpro-border-strong);
    border-left: 4px solid var(--vpro-navy);
    background: var(--vpro-surface);
    color: var(--vpro-navy);
    font-family: var(--vpro-font-sans);
    font-size: 12.5px;
    font-weight: 700;
    cursor: pointer;
    white-space: nowrap;
    box-shadow: var(--vpro-shadow-md);
    transition:
      background-color 120ms ease,
      border-color 120ms ease;
  }

  .web-filter-pill:hover {
    background: var(--vpro-navy-tint);
    border-color: var(--vpro-navy);
  }

  .web-filter-pill:focus-visible,
  .web-collapse-btn:focus-visible,
  .web-apply-btn:focus-visible,
  .web-clear-btn:focus-visible {
    outline: 2px solid var(--vpro-focus-ring);
    outline-offset: 1px;
  }

  .web-filter-card {
    pointer-events: auto;
    width: 332px;
    max-width: min(332px, calc(100vw - 24px));
    max-height: 100%;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border-strong);
    border-top: 3px solid var(--vpro-navy);
    border-radius: var(--vpro-radius-md);
    box-shadow: var(--vpro-shadow-lg);
    overflow: hidden;
  }

  .web-filter-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 9px 11px;
    background: var(--vpro-canvas);
    border-bottom: 1px solid var(--vpro-border);
    flex-shrink: 0;
  }

  .web-filter-title-row {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  :global(.web-filter-icon) {
    color: var(--vpro-navy);
    flex-shrink: 0;
  }

  .web-filter-heading {
    margin: 0;
    font-size: 13px;
    font-weight: 700;
    color: var(--vpro-navy);
    white-space: nowrap;
  }

  .web-filter-badge {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 20px;
    height: 18px;
    padding: 0 5px;
    border-radius: 999px;
    background: var(--vpro-gold);
    color: var(--vpro-navy-dark);
    font-size: 11px;
    font-weight: 700;
  }

  .web-collapse-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 26px;
    height: 26px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border);
    background: var(--vpro-surface);
    color: var(--vpro-navy);
    cursor: pointer;
    flex-shrink: 0;
  }

  .web-collapse-btn:hover {
    background: var(--vpro-navy-tint);
    border-color: var(--vpro-navy);
  }

  .web-filter-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 10px 11px 12px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .web-filter-status {
    margin: 0;
    font-size: 12px;
    color: var(--vpro-ink-secondary);
  }

  .web-filter-footer {
    display: flex;
    gap: 8px;
    padding: 9px 11px;
    background: var(--vpro-surface);
    border-top: 1px solid var(--vpro-border);
    flex-shrink: 0;
  }

  .web-apply-btn {
    flex: 1;
    padding: 7px 12px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-navy);
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    font-family: var(--vpro-font-sans);
    font-size: 12.5px;
    font-weight: 700;
    cursor: pointer;
  }

  .web-apply-btn:hover:not(:disabled) {
    background: var(--vpro-navy-hover);
  }

  .web-apply-btn:disabled,
  .web-clear-btn:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  .web-clear-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    padding: 7px 10px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border-strong);
    background: var(--vpro-surface);
    color: var(--vpro-ink);
    font-family: var(--vpro-font-sans);
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .web-clear-btn:hover:not(:disabled) {
    background: var(--vpro-canvas);
  }

  @media (max-width: 640px) {
    .web-filter-card {
      width: min(312px, calc(100vw - 16px));
    }
  }
</style>
