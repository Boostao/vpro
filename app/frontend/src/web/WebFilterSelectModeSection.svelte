<script lang="ts">
  import { Crosshair, Search, SquareDashedMousePointer } from '@lucide/svelte';
  import type { BECMasterFilterOptions, BECMasterFilterState, BECMasterSelectMode } from './webBECMasterFilter';

  let {
    options,
    filter = $bindable(),
    drawBBoxMode = $bindable(false),
    toggleValue,
  }: {
    options: BECMasterFilterOptions | null;
    filter: BECMasterFilterState;
    drawBBoxMode?: boolean;
    toggleValue: (list: readonly string[], value: string) => string[];
  } = $props();

  let projectSearch = $state('');

  const filteredProjects = $derived.by(() => {
    const list = options?.projects ?? [];
    const q = projectSearch.trim().toLowerCase();
    if (!q) return list;
    return list.filter((p) => p.projectId.toLowerCase().includes(q) || (p.title ?? '').toLowerCase().includes(q));
  });

  function setSelectMode(nextMode: BECMasterSelectMode) {
    filter = { ...filter, mode: nextMode };
    if (nextMode !== 'bbox' && drawBBoxMode) {
      drawBBoxMode = false;
    }
  }

  function toggleDrawBBox() {
    if (filter.mode !== 'bbox') {
      filter = { ...filter, mode: 'bbox' };
    }
    drawBBoxMode = !drawBBoxMode;
  }

  function clearBBoxInputs() {
    filter = { ...filter, nwLat: '', nwLon: '', seLat: '', seLon: '' };
    drawBBoxMode = false;
  }
</script>

<!-- 1. Select Plots Primary Mode -->
<fieldset class="web-filter-section" data-filter-section="select-plots">
  <legend class="web-section-legend">1. Select Plots</legend>
  <div class="web-mode-radios" role="radiogroup" aria-label="Plot selection method">
    {#each [{ id: 'all', label: 'All' }, { id: 'region', label: 'Region' }, { id: 'project', label: 'Project' }, { id: 'bbox', label: 'Bounding Box' }] as modeOpt (modeOpt.id)}
      <label class="web-mode-radio" class:active={filter.mode === modeOpt.id}>
        <input
          type="radio"
          name="becmaster-select-mode"
          value={modeOpt.id}
          checked={filter.mode === modeOpt.id}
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
              <span class="font-mono text-[11px] font-semibold">{proj.projectId}</span>
              {#if proj.plotCount}
                <span class="web-item-count tabular-nums">{proj.plotCount.toLocaleString()}</span>
              {/if}
            </label>
          {/each}
        {/if}
      </div>

      {#if options?.hasPublicationLinks && (options.publications?.length ?? 0) > 0}
        <div class="mt-2.5" data-publications-filter>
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
  {:else if filter.mode === 'bbox'}
    <div class="web-mode-body" data-mode-panel="bbox">
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          class="web-draw-bbox-btn"
          class:active={drawBBoxMode}
          aria-pressed={drawBBoxMode}
          onclick={toggleDrawBBox}
          data-draw-bbox-toggle
        >
          <SquareDashedMousePointer size={14} aria-hidden="true" />
          <span>{drawBBoxMode ? 'Drawing on Map (Click & Drag)...' : 'Draw Bounding Box on Map'}</span>
        </button>
        {#if filter.nwLat || filter.nwLon || filter.seLat || filter.seLon}
          <button
            type="button"
            class="web-mini-clear-btn"
            onclick={clearBBoxInputs}
            title="Clear bounding box coordinates"
          >
            Clear
          </button>
        {/if}
      </div>
      {#if drawBBoxMode}
        <p class="web-bbox-hint" role="status">
          Click and drag on the map to draw a selection rectangle, or press Escape to cancel.
        </p>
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
              data-bbox-se-lon
            />
          </label>
        </div>
      </div>
    </div>
  {:else}
    <p class="web-all-hint">
      Showing all plots in the active dataset. Narrow results using attributes below or choose Region, Project, or
      Bounding Box.
    </p>
  {/if}
</fieldset>

<style>
  .web-filter-section {
    margin: 0;
    padding: 10px;
    border: 1px solid var(--vpro-border, #d1d5db);
    border-radius: 6px;
    background: var(--vpro-surface-subtle, #f8fafb);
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
    color: var(--vpro-navy, #003366);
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
    border-radius: 4px;
    border: 1px solid var(--vpro-border, #d1d5db);
    background: #ffffff;
    font-size: 12px;
    font-weight: 600;
    color: var(--vpro-ink, #313132);
    cursor: pointer;
  }

  .web-mode-radio.active {
    border-color: var(--vpro-navy, #003366);
    background: var(--vpro-navy-tint, #ebf1f8);
    color: var(--vpro-navy, #003366);
  }

  .web-mode-radio input {
    accent-color: var(--vpro-navy, #003366);
    margin: 0;
  }

  .web-mode-body {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding-top: 2px;
  }

  .web-all-hint {
    margin: 0;
    font-size: 11.5px;
    line-height: 1.4;
    color: var(--vpro-ink-secondary, #4b5563);
  }

  .web-field-label {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--vpro-ink, #313132);
  }

  .web-search-box {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px;
    border: 1px solid var(--vpro-border, #d1d5db);
    border-radius: 4px;
    background: #ffffff;
    color: var(--vpro-ink-muted, #5f6b7a);
  }

  .web-search-box input {
    border: none;
    outline: none;
    width: 100%;
    font-size: 12px;
    color: var(--vpro-ink, #313132);
    background: transparent;
  }

  .web-check-list {
    max-height: 148px;
    overflow-y: auto;
    border: 1px solid var(--vpro-border, #d1d5db);
    border-radius: 4px;
    background: #ffffff;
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
    border-radius: 3px;
    font-size: 12px;
    color: var(--vpro-ink, #313132);
    cursor: pointer;
  }

  .web-check-item:hover {
    background: var(--vpro-navy-tint, #ebf1f8);
  }

  .web-check-item input {
    accent-color: var(--vpro-navy, #003366);
    margin: 0;
    flex-shrink: 0;
  }

  .web-code-pill {
    font-family: var(--vpro-font-mono, monospace);
    font-size: 10.5px;
    font-weight: 700;
    padding: 0 4px;
    border-radius: 3px;
    background: var(--vpro-canvas, #f2f4f6);
    color: var(--vpro-navy, #003366);
    flex-shrink: 0;
  }

  .web-item-count {
    margin-left: auto;
    font-size: 10.5px;
    color: var(--vpro-ink-muted, #5f6b7a);
  }

  .web-empty-note {
    padding: 6px;
    font-size: 11.5px;
    color: var(--vpro-ink-muted, #5f6b7a);
  }

  .web-draw-bbox-btn {
    flex: 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    padding: 6px 10px;
    border-radius: 4px;
    border: 1px solid var(--vpro-navy, #003366);
    background: #ffffff;
    color: var(--vpro-navy, #003366);
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
  }

  .web-draw-bbox-btn:hover {
    background: var(--vpro-navy-tint, #ebf1f8);
  }

  .web-draw-bbox-btn.active {
    background: var(--vpro-gold, #fcba19);
    border-color: #b7791f;
    color: #002244;
  }

  .web-mini-clear-btn {
    padding: 6px 8px;
    border-radius: 4px;
    border: 1px solid var(--vpro-border, #d1d5db);
    background: #ffffff;
    color: var(--vpro-ink-secondary, #4b5563);
    font-size: 11.5px;
    font-weight: 600;
    cursor: pointer;
  }

  .web-bbox-hint {
    margin: 0;
    padding: 5px 7px;
    border-radius: 4px;
    background: var(--vpro-gold-surface, #fef7e3);
    border: 1px solid var(--vpro-warning-border, #d99b26);
    font-size: 11px;
    color: var(--vpro-warning-ink, #704b00);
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
    color: var(--vpro-navy, #003366);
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
    color: var(--vpro-ink-secondary, #4b5563);
  }

  .web-num-field input {
    width: 100%;
    padding: 4px 6px;
    border: 1px solid var(--vpro-border, #d1d5db);
    border-radius: 4px;
    background: #ffffff;
    font-family: var(--vpro-font-mono, monospace);
    font-size: 12px;
    color: var(--vpro-ink, #313132);
  }
</style>
