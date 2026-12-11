<script lang="ts">
  import type { Snippet } from 'svelte';
  import { AlertTriangle, Crosshair, Download, RefreshCw, Search, X } from '@lucide/svelte';
  import { formatLatLon, type ParsedCoordinateJump, type SearchPlotOption } from './overlayTypes';

  let {
    query = $bindable(''),
    plotOptions = [],
    parsedCoordinate = null,
    placeholder = 'Find plot, site unit, or Lat/Lon / UTM...',
    maxResults = 8,
    distinctZones = [],
    zoneFilter = $bindable(''),
    refreshing = false,
    exportLabel = 'Export',
    exportDisabled = false,
    onQueryChange,
    onZoneFilterChange,
    onSelectPlot,
    onJumpCoordinate,
    onRefresh,
    onExport,
    actions,
  }: {
    query?: string;
    plotOptions?: readonly SearchPlotOption[];
    parsedCoordinate?: ParsedCoordinateJump | null;
    placeholder?: string;
    maxResults?: number;
    distinctZones?: readonly string[];
    zoneFilter?: string;
    refreshing?: boolean;
    exportLabel?: string;
    exportDisabled?: boolean;
    onQueryChange?: (nextQuery: string) => void;
    onZoneFilterChange?: (nextZone: string) => void;
    onSelectPlot: (option: SearchPlotOption) => void;
    onJumpCoordinate?: (coord: ParsedCoordinateJump) => void;
    onRefresh?: () => void;
    onExport?: () => void;
    actions?: Snippet;
  } = $props();

  let containerEl = $state<HTMLDivElement | undefined>(undefined);
  let inputEl = $state<HTMLInputElement | undefined>(undefined);
  let dropdownOpen = $state(false);
  let activeIndex = $state(-1);

  const listboxId = 'vmo-search-results-listbox';

  const trimmedQuery = $derived(query.trim());

  const filteredPlots = $derived.by(() => {
    const q = trimmedQuery.toLowerCase();
    if (!q) return [] as SearchPlotOption[];
    const prefixMatches: SearchPlotOption[] = [];
    const otherMatches: SearchPlotOption[] = [];
    for (const opt of plotOptions) {
      const plotNum = opt.plotNumber.toLowerCase();
      const label = opt.label.toLowerCase();
      const sub = (opt.sublabel ?? '').toLowerCase();
      if (plotNum.startsWith(q) || label.startsWith(q)) {
        prefixMatches.push(opt);
      } else if (plotNum.includes(q) || label.includes(q) || sub.includes(q)) {
        otherMatches.push(opt);
      }
      if (prefixMatches.length >= maxResults) break;
    }
    return [...prefixMatches, ...otherMatches].slice(0, maxResults);
  });

  const hasCoordRow = $derived(parsedCoordinate !== null && Boolean(onJumpCoordinate));
  const totalItems = $derived((hasCoordRow ? 1 : 0) + filteredPlots.length);
  const showDropdown = $derived(dropdownOpen && trimmedQuery.length > 0);

  $effect(() => {
    // Keep keyboard highlight in bounds when results change
    if (totalItems === 0) {
      activeIndex = -1;
    } else if (activeIndex >= totalItems) {
      activeIndex = totalItems - 1;
    }
  });

  function handleWindowPointerDown(event: MouseEvent) {
    if (!dropdownOpen) return;
    const target = event.target as Node | null;
    if (containerEl && target && !containerEl.contains(target)) {
      dropdownOpen = false;
      activeIndex = -1;
    }
  }

  function handleInput(event: Event) {
    const value = (event.currentTarget as HTMLInputElement).value;
    query = value;
    dropdownOpen = value.trim().length > 0;
    activeIndex = 0;
    onQueryChange?.(value);
  }

  function clearQuery() {
    query = '';
    dropdownOpen = false;
    activeIndex = -1;
    onQueryChange?.('');
    inputEl?.focus();
  }

  function selectCoordinate() {
    if (!parsedCoordinate || !onJumpCoordinate) return;
    onJumpCoordinate(parsedCoordinate);
    dropdownOpen = false;
    activeIndex = -1;
  }

  function selectPlot(option: SearchPlotOption) {
    onSelectPlot(option);
    query = option.plotNumber;
    onQueryChange?.(option.plotNumber);
    dropdownOpen = false;
    activeIndex = -1;
  }

  function handleKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') {
      if (dropdownOpen) {
        event.preventDefault();
        dropdownOpen = false;
        activeIndex = -1;
      } else if (query) {
        event.preventDefault();
        clearQuery();
      }
      return;
    }
    if (!showDropdown && (event.key === 'ArrowDown' || event.key === 'ArrowUp') && trimmedQuery.length > 0) {
      dropdownOpen = true;
    }
    if (!showDropdown || totalItems === 0) return;

    if (event.key === 'ArrowDown') {
      event.preventDefault();
      activeIndex = (activeIndex + 1) % totalItems;
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      activeIndex = activeIndex <= 0 ? totalItems - 1 : activeIndex - 1;
    } else if (event.key === 'Enter') {
      event.preventDefault();
      const idx = activeIndex >= 0 ? activeIndex : 0;
      if (hasCoordRow && idx === 0) {
        selectCoordinate();
      } else {
        const plotIdx = hasCoordRow ? idx - 1 : idx;
        const chosen = filteredPlots[plotIdx];
        if (chosen) selectPlot(chosen);
      }
    }
  }

  function handleZoneChange(event: Event) {
    const next = (event.currentTarget as HTMLSelectElement).value;
    zoneFilter = next;
    onZoneFilterChange?.(next);
  }
</script>

<svelte:window onmousedown={handleWindowPointerDown} />

<div class="vmo-search-bar" bind:this={containerEl} data-map-search-bar>
  <div class="vmo-search-field-wrap">
    <div class="vmo-search-input-box">
      <Search size={15} class="vmo-search-icon" aria-hidden="true" />
      <input
        bind:this={inputEl}
        type="text"
        class="vmo-search-input"
        value={query}
        {placeholder}
        autocomplete="off"
        spellcheck="false"
        role="combobox"
        aria-label="Search plots or jump to coordinates"
        aria-autocomplete="list"
        aria-expanded={showDropdown}
        aria-controls={listboxId}
        aria-activedescendant={activeIndex >= 0 ? `vmo-search-opt-${activeIndex}` : undefined}
        oninput={handleInput}
        onfocus={() => {
          if (trimmedQuery.length > 0) dropdownOpen = true;
        }}
        onkeydown={handleKeydown}
        data-map-search-input
      />
      {#if query.length > 0}
        <button
          type="button"
          class="vmo-icon-btn vmo-search-clear"
          aria-label="Clear search"
          title="Clear search (Esc)"
          onclick={clearQuery}
        >
          <X size={14} aria-hidden="true" />
        </button>
      {/if}
    </div>

    {#if showDropdown}
      <div id={listboxId} class="vmo-search-dropdown" role="listbox" aria-label="Matching plots and coordinates">
        {#if hasCoordRow && parsedCoordinate}
          <button
            id="vmo-search-opt-0"
            type="button"
            role="option"
            aria-selected={activeIndex === 0}
            class="vmo-search-row vmo-search-coord-row"
            class:is-active={activeIndex === 0}
            onmouseenter={() => {
              activeIndex = 0;
            }}
            onclick={selectCoordinate}
            data-map-search-coord-jump
          >
            <Crosshair size={14} class="vmo-search-row-icon" aria-hidden="true" />
            <span class="vmo-search-row-body">
              <span class="vmo-search-row-title">Jump to {parsedCoordinate.label}</span>
              <span class="vmo-search-row-sub tabular-nums">
                {formatLatLon(parsedCoordinate.lat, parsedCoordinate.lon)}
              </span>
            </span>
          </button>
        {/if}

        {#each filteredPlots as item, i (item.plotNumber)}
          {@const rowIdx = hasCoordRow ? i + 1 : i}
          <button
            id={`vmo-search-opt-${rowIdx}`}
            type="button"
            role="option"
            aria-selected={activeIndex === rowIdx}
            class="vmo-search-row"
            class:is-active={activeIndex === rowIdx}
            onmouseenter={() => {
              activeIndex = rowIdx;
            }}
            onclick={() => selectPlot(item)}
            data-map-search-plot={item.plotNumber}
          >
            <span class="vmo-search-row-body">
              <span class="vmo-search-row-head">
                <span class="vmo-search-plot-id tabular-nums">{item.plotNumber}</span>
                {#if item.label && item.label !== item.plotNumber}
                  <span class="vmo-search-row-title">{item.label}</span>
                {/if}
                {#if item.flagged}
                  <span class="vmo-flag-chip" title="Flagged coordinate or BGC discrepancy">
                    <AlertTriangle size={11} aria-hidden="true" />
                    <span>Flagged</span>
                  </span>
                {/if}
              </span>
              {#if item.sublabel}
                <span class="vmo-search-row-sub">{item.sublabel}</span>
              {/if}
            </span>
            <span class="vmo-search-row-coords tabular-nums">
              {item.lat.toFixed(3)}, {item.lon.toFixed(3)}
            </span>
          </button>
        {/each}

        {#if totalItems === 0}
          <div class="vmo-search-empty" role="status">
            No matching plots. Try a PlotNumber, Site Unit, or Lat, Lon / UTM coordinate.
          </div>
        {/if}
      </div>
    {/if}
  </div>

  {#if distinctZones.length > 0}
    <div class="vmo-search-zone-wrap">
      <select
        class="vmo-zone-select"
        aria-label="Filter map by BEC zone"
        value={zoneFilter}
        onchange={handleZoneChange}
        data-map-zone-filter
      >
        <option value="">All BEC Zones</option>
        {#each distinctZones as zone (zone)}
          <option value={zone}>{zone}</option>
        {/each}
      </select>
    </div>
  {/if}

  {#if onRefresh || onExport || actions}
    <div class="vmo-search-actions">
      {#if onRefresh}
        <button
          type="button"
          class="vmo-pill-btn"
          disabled={refreshing}
          title="Refresh plot locations"
          aria-label="Refresh plot locations"
          onclick={onRefresh}
          data-map-refresh-btn
        >
          <RefreshCw size={14} class={refreshing ? 'vmo-spin' : ''} aria-hidden="true" />
          <span class="vmo-btn-label-md">Refresh</span>
        </button>
      {/if}
      {#if onExport}
        <button
          type="button"
          class="vmo-pill-btn"
          disabled={exportDisabled}
          title="Export map plots (Google Earth KML or GeoPackage)"
          onclick={onExport}
          data-map-export-btn
        >
          <Download size={14} aria-hidden="true" />
          <span class="vmo-btn-label-md">{exportLabel}</span>
        </button>
      {/if}
      {#if actions}
        {@render actions()}
      {/if}
    </div>
  {/if}
</div>
