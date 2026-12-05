<script lang="ts">
  import { ChevronLeft, ChevronRight, Filter, RotateCcw } from '@lucide/svelte';
  import { countActiveFilters, type BECMasterFilterOptions, type BECMasterFilterState } from './webBECMasterFilter';
  import WebFilterAttributesSection from './WebFilterAttributesSection.svelte';
  import WebFilterQualitySection from './WebFilterQualitySection.svelte';
  import WebFilterSelectModeSection from './WebFilterSelectModeSection.svelte';

  let {
    options,
    filter = $bindable(),
    collapsed = $bindable(false),
    drawBBoxMode = $bindable(false),
    loadingOptions = false,
    applying = false,
    onApply,
    onClear,
  }: {
    options: BECMasterFilterOptions | null;
    filter: BECMasterFilterState;
    collapsed?: boolean;
    drawBBoxMode?: boolean;
    loadingOptions?: boolean;
    applying?: boolean;
    onApply: () => void;
    onClear: () => void;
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
  <div class="web-filter-header">
    <div class="web-filter-title-row">
      <Filter size={15} class="text-vpro-navy shrink-0" aria-hidden="true" />
      <h2 class="web-filter-heading">Select &amp; Filter Plots</h2>
      {#if activeCount > 0}
        <span class="web-filter-badge tabular-nums" data-active-filter-count>{activeCount}</span>
      {/if}
    </div>
    <button
      type="button"
      class="web-collapse-btn"
      aria-label={collapsed ? 'Expand filter panel' : 'Collapse filter panel'}
      aria-expanded={!collapsed}
      title={collapsed ? 'Expand filter panel' : 'Collapse filter panel'}
      onclick={() => (collapsed = !collapsed)}
      data-filter-collapse-btn
    >
      {#if collapsed}
        <ChevronRight size={16} aria-hidden="true" />
      {:else}
        <ChevronLeft size={16} aria-hidden="true" />
      {/if}
    </button>
  </div>

  {#if collapsed}
    <div class="web-collapsed-rail">
      <button
        type="button"
        class="web-collapsed-expand-pill"
        onclick={() => (collapsed = false)}
        title="Open Select & Filter Plots"
      >
        <Filter size={15} aria-hidden="true" />
        <span class="web-collapsed-label">Filters</span>
        {#if activeCount > 0}
          <span class="web-filter-badge tabular-nums">{activeCount}</span>
        {/if}
      </button>
    </div>
  {:else}
    <div class="web-filter-scroll">
      {#if loadingOptions && !options}
        <p class="web-filter-status" role="status">Loading filter choices...</p>
      {/if}

      <WebFilterSelectModeSection {options} bind:filter bind:drawBBoxMode {toggleValue} />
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
  {/if}
</aside>

<style>
  .web-filter-sidebar {
    width: 340px;
    min-width: 320px;
    max-width: 380px;
    display: flex;
    flex-direction: column;
    background: var(--vpro-surface, #ffffff);
    border-right: 1px solid var(--vpro-border, #d1d5db);
    overflow: hidden;
    flex-shrink: 0;
  }

  .web-filter-sidebar.collapsed {
    width: 48px;
    min-width: 48px;
    max-width: 48px;
  }

  .web-filter-sidebar.collapsed .web-filter-title-row {
    display: none;
  }

  .web-filter-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 10px 12px;
    background: var(--vpro-surface-subtle, #f8fafb);
    border-bottom: 1px solid var(--vpro-border, #d1d5db);
  }

  .web-filter-title-row {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  .web-filter-heading {
    margin: 0;
    font-size: 13px;
    font-weight: 700;
    color: var(--vpro-navy, #003366);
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
    background: var(--vpro-gold, #fcba19);
    color: #002244;
    font-size: 11px;
    font-weight: 700;
  }

  .web-collapse-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 26px;
    height: 26px;
    border-radius: 4px;
    border: 1px solid var(--vpro-border, #d1d5db);
    background: #ffffff;
    color: var(--vpro-navy, #003366);
    cursor: pointer;
  }

  .web-collapse-btn:hover {
    background: var(--vpro-navy-tint, #ebf1f8);
  }

  .web-collapsed-rail {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    padding-top: 12px;
  }

  .web-collapsed-expand-pill {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    padding: 8px 4px;
    border: 1px solid var(--vpro-border, #d1d5db);
    border-radius: 6px;
    background: var(--vpro-surface-subtle, #f8fafb);
    color: var(--vpro-navy, #003366);
    cursor: pointer;
    font-size: 10px;
    font-weight: 700;
  }

  .web-collapsed-label {
    writing-mode: vertical-rl;
    transform: rotate(180deg);
    letter-spacing: 0.04em;
  }

  .web-filter-scroll {
    flex: 1;
    overflow-y: auto;
    padding: 10px 12px 14px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .web-filter-status {
    margin: 0;
    font-size: 12px;
    color: var(--vpro-ink-secondary, #4b5563);
  }

  .web-filter-footer {
    display: flex;
    gap: 8px;
    padding: 10px 12px;
    background: var(--vpro-surface, #ffffff);
    border-top: 1px solid var(--vpro-border, #d1d5db);
  }

  .web-apply-btn {
    flex: 1;
    padding: 8px 12px;
    border-radius: 4px;
    border: 1px solid var(--vpro-navy, #003366);
    background: var(--vpro-navy, #003366);
    color: #ffffff;
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
  }

  .web-apply-btn:hover:not(:disabled) {
    background: var(--vpro-navy-hover, #0a4480);
  }

  .web-apply-btn:disabled,
  .web-clear-btn:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .web-clear-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    padding: 8px 10px;
    border-radius: 4px;
    border: 1px solid var(--vpro-border-strong, #9ca3af);
    background: #ffffff;
    color: var(--vpro-ink, #313132);
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .web-clear-btn:hover:not(:disabled) {
    background: var(--vpro-canvas, #f2f4f6);
  }

  @media (max-width: 960px) {
    .web-filter-sidebar {
      width: 100%;
      min-width: 0;
      max-width: none;
      border-right: none;
      border-bottom: 1px solid var(--vpro-border, #d1d5db);
      max-height: 46vh;
    }

    .web-filter-sidebar.collapsed {
      width: 100%;
      min-width: 0;
      max-width: none;
      max-height: none;
    }

    .web-filter-sidebar.collapsed .web-filter-title-row {
      display: flex;
    }

    .web-collapsed-rail {
      display: none;
    }
  }
</style>
