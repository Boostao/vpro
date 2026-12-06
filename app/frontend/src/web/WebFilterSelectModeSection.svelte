<script lang="ts">
  import { Circle, Crosshair, Lasso, Pentagon, Search, Square, Trash2 } from '@lucide/svelte';
  import {
    bboxToPolygonRing,
    computeMultiPolygonAreaKm2,
    computeRingAreaKm2,
    formatArea,
  } from '../spatial/draw/geometryMetrics';
  import type { DrawToolMode } from '../spatial/draw/drawKit';
  import {
    parseBoundingBoxFromState,
    type BECMasterBoundingBox,
    type BECMasterFilterOptions,
    type BECMasterFilterState,
    type BECMasterSelectMode,
  } from './webBECMasterFilter';

  type SpatialDrawToolId = 'rectangle' | 'polygon' | 'circle' | 'freehand';

  const SPATIAL_DRAW_TOOLS: ReadonlyArray<{ id: SpatialDrawToolId; label: string; title: string }> = [
    { id: 'rectangle', label: 'Rectangle', title: 'Draw a rectangle bounding box on the map' },
    { id: 'polygon', label: 'Polygon', title: 'Draw a multi-sided polygon on the map' },
    { id: 'circle', label: 'Circle', title: 'Draw a radius circle on the map' },
    { id: 'freehand', label: 'Lasso', title: 'Trace a freehand area on the map' },
  ];

  let {
    options,
    filter = $bindable(),
    activeDrawMode = 'idle',
    drawAreaKm2 = null,
    drawMatchedCount = 0,
    toggleValue,
    onStartDrawTool,
    onClearSpatialShapes,
    onBBoxInputChange,
  }: {
    options: BECMasterFilterOptions | null;
    filter: BECMasterFilterState;
    activeDrawMode?: DrawToolMode;
    drawAreaKm2?: number | null;
    drawMatchedCount?: number;
    toggleValue: (list: readonly string[], value: string) => string[];
    onStartDrawTool?: (mode: DrawToolMode) => void;
    onClearSpatialShapes?: () => void;
    onBBoxInputChange?: (nextBox: BECMasterBoundingBox | null) => void;
  } = $props();

  let projectSearch = $state('');

  const filteredProjects = $derived.by(() => {
    const list = options?.projects ?? [];
    const q = projectSearch.trim().toLowerCase();
    if (!q) return list;
    return list.filter((p) => p.projectId.toLowerCase().includes(q) || (p.title ?? '').toLowerCase().includes(q));
  });

  const isSpatialMode = $derived(filter.mode === 'bbox' || filter.mode === 'polygon');
  const isDrawingShape = $derived(
    activeDrawMode === 'rectangle' ||
      activeDrawMode === 'polygon' ||
      activeDrawMode === 'circle' ||
      activeDrawMode === 'freehand'
  );
  const parsedBBox = $derived(parseBoundingBoxFromState(filter));
  const polygonCount = $derived(filter.polygons.length);
  const hasAnySpatialValue = $derived(
    polygonCount > 0 || Boolean(filter.nwLat || filter.nwLon || filter.seLat || filter.seLon)
  );
  const activePolygonAreaLabel = $derived.by(() => {
    const computed = polygonCount > 0 ? computeMultiPolygonAreaKm2(filter.polygons) : 0;
    return formatArea(computed > 0 ? computed : drawAreaKm2);
  });
  const activeBBoxAreaLabel = $derived.by(() => {
    if (!parsedBBox) return '';
    const ring = bboxToPolygonRing(parsedBBox);
    return formatArea(ring.length >= 4 ? computeRingAreaKm2(ring) : null);
  });

  function setSelectMode(nextMode: BECMasterSelectMode) {
    if (nextMode === 'bbox') {
      const resolved: BECMasterSelectMode = filter.polygons.length > 0 ? 'polygon' : 'bbox';
      filter = { ...filter, mode: resolved };
      return;
    }
    filter = { ...filter, mode: nextMode };
    if (nextMode !== 'polygon') {
      if (activeDrawMode !== 'idle') onStartDrawTool?.('idle');
      onClearSpatialShapes?.();
    }
  }

  function launchDrawTool(tool: SpatialDrawToolId) {
    if (!isSpatialMode) {
      filter = { ...filter, mode: tool === 'rectangle' ? 'bbox' : 'polygon' };
    }
    const nextMode: DrawToolMode = activeDrawMode === tool ? 'idle' : tool;
    onStartDrawTool?.(nextMode);
  }

  function clearSpatialInputs() {
    filter = { ...filter, mode: 'bbox', nwLat: '', nwLon: '', seLat: '', seLon: '', polygons: [] };
    if (activeDrawMode !== 'idle') onStartDrawTool?.('idle');
    onClearSpatialShapes?.();
  }

  function switchToManualBBox() {
    filter = { ...filter, mode: 'bbox', polygons: [] };
    onClearSpatialShapes?.();
  }

  function handleBBoxInput() {
    if (filter.mode !== 'bbox') {
      filter = { ...filter, mode: 'bbox', polygons: [] };
    }
    onBBoxInputChange?.(parseBoundingBoxFromState(filter));
  }
</script>

<!-- 1. Select Plots Primary Mode -->
<fieldset class="web-filter-section" data-filter-section="select-plots">
  <legend class="web-section-legend">1. Select Plots</legend>
  <div class="web-mode-radios" role="radiogroup" aria-label="Plot selection method">
    {#each [{ id: 'all', label: 'All' }, { id: 'region', label: 'Region' }, { id: 'project', label: 'Project' }, { id: 'bbox', label: 'Map Area' }] as modeOpt (modeOpt.id)}
      {@const isSelected = modeOpt.id === 'bbox' ? isSpatialMode : filter.mode === modeOpt.id}
      <label class="web-mode-radio" class:active={isSelected}>
        <input
          type="radio"
          name="becmaster-select-mode"
          value={modeOpt.id}
          checked={isSelected}
          onchange={() => setSelectMode(modeOpt.id as BECMasterSelectMode)}
          data-select-mode={modeOpt.id}
        />
        <span>{modeOpt.label}</span>
      </label>
    {/each}
  </div>

  {#if filter.mode === 'region'}
    <div class="web-mode-body" data-mode-panel="region">
      <div class="web-field-label">BC Forest Regions ({filter.regions.length} selected)</div>
      <div class="web-check-list web-check-list-compact">
        {#each options?.regions ?? [] as reg (reg.code)}
          <label class="web-check-item">
            <input
              type="checkbox"
              checked={filter.regions.includes(reg.code)}
              onchange={() => (filter = { ...filter, regions: toggleValue(filter.regions, reg.code) })}
              data-region-checkbox={reg.code}
            />
            <span class="web-code-pill">{reg.code}</span>
            <span class="truncate">{reg.label}</span>
          </label>
        {/each}
      </div>
    </div>
  {:else if filter.mode === 'project'}
    <div class="web-mode-body" data-mode-panel="project">
      <div class="web-field-label">
        Project IDs ({filter.projectIds.length} selected)
      </div>
      <div class="web-search-box">
        <Search size={13} aria-hidden="true" />
        <input
          type="search"
          bind:value={projectSearch}
          placeholder="Search projects..."
          aria-label="Search Project IDs"
        />
      </div>
      <div class="web-check-list">
        {#if filteredProjects.length === 0}
          <div class="web-empty-note">No matching projects.</div>
        {:else}
          {#each filteredProjects as proj (proj.projectId)}
            <label class="web-check-item" title={proj.title || proj.projectId}>
              <input
                type="checkbox"
                checked={filter.projectIds.includes(proj.projectId)}
                onchange={() => (filter = { ...filter, projectIds: toggleValue(filter.projectIds, proj.projectId) })}
                data-project-checkbox={proj.projectId}
              />
              <span class="web-mono-id">{proj.projectId}</span>
              {#if proj.plotCount}
                <span class="web-item-count tabular-nums">{proj.plotCount.toLocaleString()}</span>
              {/if}
            </label>
          {/each}
        {/if}
      </div>

      {#if options?.hasPublicationLinks && (options.publications?.length ?? 0) > 0}
        <div class="web-pub-block" data-publications-filter>
          <div class="web-field-label">
            Publications ({filter.publicationIds.length} selected)
          </div>
          <div class="web-check-list web-check-list-compact">
            {#each options.publications as pub (pub.id)}
              <label class="web-check-item" title={pub.title}>
                <input
                  type="checkbox"
                  checked={filter.publicationIds.includes(pub.id)}
                  onchange={() =>
                    (filter = {
                      ...filter,
                      publicationIds: toggleValue(filter.publicationIds, pub.id),
                    })}
                  data-publication-checkbox={pub.id}
                />
                <span class="truncate">{pub.title}</span>
              </label>
            {/each}
          </div>
        </div>
      {/if}
    </div>
  {:else if isSpatialMode}
    <div class="web-mode-body" data-mode-panel={filter.mode}>
      <div class="web-spatial-head">
        <span class="web-field-label">Draw on Map</span>
        {#if hasAnySpatialValue}
          <button
            type="button"
            class="web-mini-clear-btn"
            onclick={clearSpatialInputs}
            title="Clear drawn shapes and box coordinates"
            data-web-clear-shapes-btn
          >
            <Trash2 size={11} aria-hidden="true" />
            <span>Clear</span>
          </button>
        {/if}
      </div>

      <div class="web-draw-grid" role="group" aria-label="Draw selection shapes on map">
        {#each SPATIAL_DRAW_TOOLS as tool (tool.id)}
          {@const active = activeDrawMode === tool.id}
          <button
            type="button"
            class="web-draw-tool-btn"
            class:active
            aria-pressed={active}
            title={tool.title}
            onclick={() => launchDrawTool(tool.id)}
            data-web-draw-tool={tool.id}
          >
            {#if tool.id === 'rectangle'}
              <Square size={13} aria-hidden="true" />
            {:else if tool.id === 'polygon'}
              <Pentagon size={13} aria-hidden="true" />
            {:else if tool.id === 'circle'}
              <Circle size={13} aria-hidden="true" />
            {:else}
              <Lasso size={13} aria-hidden="true" />
            {/if}
            <span>{tool.label}</span>
          </button>
        {/each}
      </div>

      {#if isDrawingShape}
        <p class="web-bbox-hint" role="status">Draw on the map to outline your area. Press Escape to cancel.</p>
      {/if}

      {#if filter.mode === 'polygon'}
        <div class="web-shapes-summary" data-spatial-shapes-summary>
          <div class="web-shapes-summary-row">
            <span class="web-shapes-summary-title tabular-nums">
              {#if polygonCount > 0}
                {`${polygonCount} ${polygonCount === 1 ? 'shape' : 'shapes'}`}{#if activePolygonAreaLabel}
                  · {activePolygonAreaLabel}{/if}
              {:else}
                No shapes drawn yet
              {/if}
            </span>
            {#if polygonCount > 0}
              <span class="web-shapes-match-pill tabular-nums" data-spatial-matched-count>
                {`${drawMatchedCount.toLocaleString()} ${drawMatchedCount === 1 ? 'plot' : 'plots'}`}
              </span>
            {/if}
          </div>
          <p class="web-shapes-summary-note">
            Plots inside any drawn shape are included. Use the map tools to edit vertices or add more shapes.
          </p>
          <button type="button" class="web-switch-bbox-btn" onclick={switchToManualBBox}>
            Use NW / SE Box Coordinates Instead
          </button>
        </div>
      {:else}
        {#if activeBBoxAreaLabel}
          <div class="web-bbox-area-row tabular-nums" data-bbox-area-summary>
            <span>Box area: <strong>{activeBBoxAreaLabel}</strong></span>
            {#if drawMatchedCount > 0}
              <span class="web-shapes-match-pill">{drawMatchedCount.toLocaleString()} plots</span>
            {/if}
          </div>
        {/if}

        <div class="web-coord-group">
          <div class="web-coord-group-title">
            <Crosshair size={12} aria-hidden="true" />
            <span>Northwest Corner (Decimal Degrees)</span>
          </div>
          <div class="web-coord-pair">
            <label class="web-num-field">
              <span>NW Lat</span>
              <input
                type="number"
                step="0.0001"
                min="45"
                max="65"
                placeholder="56.5000"
                bind:value={filter.nwLat}
                oninput={handleBBoxInput}
                data-bbox-nw-lat
              />
            </label>
            <label class="web-num-field">
              <span>NW Lon</span>
              <input
                type="number"
                step="0.0001"
                min="-145"
                max="-110"
                placeholder="-129.0000"
                bind:value={filter.nwLon}
                oninput={handleBBoxInput}
                data-bbox-nw-lon
              />
            </label>
          </div>
        </div>

        <div class="web-coord-group">
          <div class="web-coord-group-title">
            <Crosshair size={12} aria-hidden="true" />
            <span>Southeast Corner (Decimal Degrees)</span>
          </div>
          <div class="web-coord-pair">
            <label class="web-num-field">
              <span>SE Lat</span>
              <input
                type="number"
                step="0.0001"
                min="45"
                max="65"
                placeholder="52.0000"
                bind:value={filter.seLat}
                oninput={handleBBoxInput}
                data-bbox-se-lat
              />
            </label>
            <label class="web-num-field">
              <span>SE Lon</span>
              <input
                type="number"
                step="0.0001"
                min="-145"
                max="-110"
                placeholder="-121.0000"
                bind:value={filter.seLon}
                oninput={handleBBoxInput}
                data-bbox-se-lon
              />
            </label>
          </div>
        </div>
      {/if}
    </div>
  {:else}
    <p class="web-all-hint">
      Showing all plots in the active dataset. Narrow results below or choose Region, Project, or Map Area to draw on
      the map.
    </p>
  {/if}
</fieldset>

<style>
  .web-filter-section {
    margin: 0;
    padding: 9px 10px;
    border: 1px solid var(--vpro-border);
    border-radius: var(--vpro-radius-md);
    background: var(--vpro-surface-subtle);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .web-section-legend {
    padding: 0 4px;
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--vpro-navy);
    width: 100%;
  }

  .web-mode-radios {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 5px;
  }

  .web-mode-radio {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 5px 8px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border);
    background: var(--vpro-surface);
    font-size: 12px;
    font-weight: 600;
    color: var(--vpro-ink);
    cursor: pointer;
  }

  .web-mode-radio.active {
    border-color: var(--vpro-navy);
    background: var(--vpro-navy-tint);
    color: var(--vpro-navy);
  }

  .web-mode-radio input {
    accent-color: var(--vpro-navy);
    margin: 0;
  }

  .web-mode-body {
    display: flex;
    flex-direction: column;
    gap: 7px;
    padding-top: 2px;
  }

  .web-all-hint {
    margin: 0;
    font-size: 11.5px;
    line-height: 1.4;
    color: var(--vpro-ink-secondary);
  }

  .web-field-label {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--vpro-ink);
  }

  .web-search-box {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px;
    border: 1px solid var(--vpro-border);
    border-radius: var(--vpro-radius-sm);
    background: var(--vpro-surface);
    color: var(--vpro-ink-muted);
  }

  .web-search-box input {
    border: none;
    outline: none;
    width: 100%;
    font-size: 12px;
    color: var(--vpro-ink);
    background: transparent;
  }

  .web-check-list {
    max-height: 148px;
    overflow-y: auto;
    border: 1px solid var(--vpro-border);
    border-radius: var(--vpro-radius-sm);
    background: var(--vpro-surface);
    padding: 4px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .web-check-list-compact {
    max-height: 118px;
  }

  .web-check-item {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 3px 5px;
    border-radius: var(--vpro-radius-xs);
    font-size: 12px;
    color: var(--vpro-ink);
    cursor: pointer;
  }

  .web-check-item:hover {
    background: var(--vpro-navy-tint);
  }

  .web-check-item input {
    accent-color: var(--vpro-navy);
    margin: 0;
    flex-shrink: 0;
  }

  .web-mono-id {
    font-family: var(--vpro-font-mono);
    font-size: 11px;
    font-weight: 600;
  }

  .web-pub-block {
    margin-top: 4px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .web-code-pill {
    font-family: var(--vpro-font-mono);
    font-size: 10.5px;
    font-weight: 700;
    padding: 0 4px;
    border-radius: var(--vpro-radius-xs);
    background: var(--vpro-canvas);
    color: var(--vpro-navy);
    flex-shrink: 0;
  }

  .web-item-count {
    margin-left: auto;
    font-size: 10.5px;
    color: var(--vpro-ink-muted);
  }

  .web-empty-note {
    padding: 6px;
    font-size: 11.5px;
    color: var(--vpro-ink-muted);
  }

  .web-spatial-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
  }

  .web-draw-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 5px;
  }

  .web-draw-tool-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    padding: 6px 8px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border-strong);
    background: var(--vpro-surface);
    color: var(--vpro-navy);
    font-family: var(--vpro-font-sans);
    font-size: 11.5px;
    font-weight: 700;
    cursor: pointer;
    transition:
      background-color 120ms ease,
      border-color 120ms ease,
      color 120ms ease;
  }

  .web-draw-tool-btn:hover {
    background: var(--vpro-navy-tint);
    border-color: var(--vpro-navy);
  }

  .web-draw-tool-btn.active {
    background: var(--vpro-navy);
    border-color: var(--vpro-gold);
    color: var(--vpro-gold);
  }

  .web-draw-tool-btn:focus-visible,
  .web-mini-clear-btn:focus-visible,
  .web-switch-bbox-btn:focus-visible {
    outline: 2px solid var(--vpro-focus-ring);
    outline-offset: 1px;
  }

  .web-mini-clear-btn {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 3px 7px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border);
    background: var(--vpro-surface);
    color: var(--vpro-ink-secondary);
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
  }

  .web-mini-clear-btn:hover {
    background: var(--vpro-error-bg);
    border-color: var(--vpro-error-border);
    color: var(--vpro-error-ink);
  }

  .web-bbox-hint {
    margin: 0;
    padding: 5px 7px;
    border-radius: var(--vpro-radius-sm);
    background: var(--vpro-gold-surface);
    border: 1px solid var(--vpro-warning-border);
    font-size: 11px;
    color: var(--vpro-warning-ink);
  }

  .web-shapes-summary {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 8px 9px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border);
    border-left: 3px solid var(--vpro-gold);
    background: var(--vpro-surface);
  }

  .web-shapes-summary-row,
  .web-bbox-area-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    font-size: 11.5px;
    color: var(--vpro-navy);
  }

  .web-shapes-summary-title {
    font-weight: 700;
    color: var(--vpro-navy);
  }

  .web-shapes-match-pill {
    padding: 1px 6px;
    border-radius: var(--vpro-radius-xs);
    background: var(--vpro-forest-surface);
    border: 1px solid var(--vpro-forest-border);
    color: var(--vpro-forest);
    font-size: 10.5px;
    font-weight: 700;
    white-space: nowrap;
  }

  .web-shapes-summary-note {
    margin: 0;
    font-size: 11px;
    line-height: 1.38;
    color: var(--vpro-ink-secondary);
  }

  .web-switch-bbox-btn {
    align-self: flex-start;
    padding: 3px 7px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border);
    background: var(--vpro-canvas);
    color: var(--vpro-navy);
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
  }

  .web-switch-bbox-btn:hover {
    background: var(--vpro-navy-tint);
    border-color: var(--vpro-navy);
  }

  .web-coord-group {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .web-coord-group-title {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: 11px;
    font-weight: 600;
    color: var(--vpro-navy);
  }

  .web-coord-pair {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 6px;
  }

  .web-num-field {
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: 11px;
    color: var(--vpro-ink-secondary);
  }

  .web-num-field input {
    width: 100%;
    padding: 4px 6px;
    border: 1px solid var(--vpro-border);
    border-radius: var(--vpro-radius-sm);
    background: var(--vpro-surface);
    font-family: var(--vpro-font-mono);
    font-size: 12px;
    color: var(--vpro-ink);
  }
</style>
