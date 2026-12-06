<script lang="ts">
  import { Circle, Lasso, Pentagon, Square } from '@lucide/svelte';
  import type { SpatialAOISelectionResult } from '../../bindings/github.com/boostao/vpro/app';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import type { DrawToolMode } from './draw/drawKit';
  import type { SpatialAOICommitInput } from './geospatialWorkbench';

  let {
    project = '',
    su = '',
    activeDrawMode = 'idle',
    aoiShapeCount = 0,
    aoiAreaKm2 = null,
    aoiTargetMode = $bindable<'update_active' | 'create_project_su' | 'create_su_file'>('create_project_su'),
    aoiSUName = $bindable(''),
    aoiSiteUnit = $bindable(''),
    aoiPreview = null,
    aoiFilterActive = false,
    loading = false,
    mutating = false,
    onStartDrawMode,
    onSeedViewport,
    onClear,
    onCommit,
    onToggleAoiFilter,
    onOpenPlot,
  }: {
    project?: string;
    su?: string;
    activeDrawMode?: DrawToolMode;
    aoiShapeCount?: number;
    aoiAreaKm2?: number | null;
    aoiTargetMode?: 'update_active' | 'create_project_su' | 'create_su_file';
    aoiSUName?: string;
    aoiSiteUnit?: string;
    aoiPreview?: SpatialAOISelectionResult | null;
    aoiFilterActive?: boolean;
    loading?: boolean;
    mutating?: boolean;
    onStartDrawMode?: (mode: DrawToolMode) => void;
    onSeedViewport?: () => void;
    onClear?: () => void;
    onCommit?: (opts: SpatialAOICommitInput) => Promise<void> | void;
    onToggleAoiFilter?: (active: boolean) => void;
    onOpenPlot?: (plotNumber: string) => void;
  } = $props();

  let aoiFilePath = $state('');
  let aoiIncludeUnassigned = $state(false);
  let aoiActivate = $state(true);

  const displayAreaKm2 = $derived(aoiPreview?.approxAreaKm2 ?? aoiAreaKm2);
  const formattedArea = $derived.by(() => {
    if (displayAreaKm2 == null || !Number.isFinite(displayAreaKm2) || displayAreaKm2 <= 0) return null;
    if (displayAreaKm2 < 1) return `${(displayAreaKm2 * 100).toFixed(1)} ha`;
    return `${displayAreaKm2.toFixed(1)} km²`;
  });
</script>

<div class="wb-panel-body" data-spatial-aoi-panel>
  <div class="wb-card">
    <h2>{IS_WEB_READONLY ? 'Filter Plots by Polygon' : 'Area Selection -> Site Unit (*_SU)'}</h2>
    <p class="wb-muted">
      {IS_WEB_READONLY
        ? 'Draw one or more shapes on the map (or capture the current view) to filter plots in your browser.'
        : 'Draw one or more polygons, rectangles, lassos, or circles on the map to combine matching plots into a Site Unit.'}
    </p>

    <div class="wb-draw-quick-grid" role="group" aria-label="Area drawing tools" data-aoi-draw-buttons>
      <button
        type="button"
        class="wb-btn wb-btn-icon-label"
        class:wb-btn-gold={activeDrawMode === 'polygon'}
        aria-pressed={activeDrawMode === 'polygon'}
        data-aoi-mode="polygon"
        onclick={() => onStartDrawMode?.('polygon')}
      >
        <Pentagon size={14} aria-hidden="true" />
        <span>Polygon</span>
      </button>
      <button
        type="button"
        class="wb-btn wb-btn-icon-label"
        class:wb-btn-gold={activeDrawMode === 'rectangle'}
        aria-pressed={activeDrawMode === 'rectangle'}
        data-aoi-mode="rectangle"
        onclick={() => onStartDrawMode?.('rectangle')}
      >
        <Square size={14} aria-hidden="true" />
        <span>Rectangle</span>
      </button>
      <button
        type="button"
        class="wb-btn wb-btn-icon-label"
        class:wb-btn-gold={activeDrawMode === 'freehand'}
        aria-pressed={activeDrawMode === 'freehand'}
        data-aoi-mode="freehand"
        onclick={() => onStartDrawMode?.('freehand')}
      >
        <Lasso size={14} aria-hidden="true" />
        <span>Lasso</span>
      </button>
      <button
        type="button"
        class="wb-btn wb-btn-icon-label"
        class:wb-btn-gold={activeDrawMode === 'circle'}
        aria-pressed={activeDrawMode === 'circle'}
        data-aoi-mode="circle"
        onclick={() => onStartDrawMode?.('circle')}
      >
        <Circle size={14} aria-hidden="true" />
        <span>Circle</span>
      </button>
    </div>

    <div class="wb-btn-row">
      <button type="button" class="wb-btn" data-aoi-capture-viewport onclick={() => onSeedViewport?.()}>
        Capture Map View
      </button>
      <button
        type="button"
        class="wb-btn"
        data-aoi-clear
        onclick={() => onClear?.()}
        disabled={aoiShapeCount === 0 && !aoiPreview}
      >
        Clear{aoiShapeCount > 0 ? ` (${aoiShapeCount})` : ''}
      </button>
    </div>

    {#if aoiPreview || aoiShapeCount > 0}
      {@const previewNums = aoiPreview?.plotNumbers ?? []}
      <div class="wb-suggestion-box" role="status" data-aoi-preview-summary>
        <strong>
          {#if aoiPreview}
            {IS_WEB_READONLY ? 'Selection Match' : 'AOI Selection'}: {aoiPreview.matchedCount} of {aoiPreview.totalEvaluated}
            plots
          {:else}
            Checking plots inside {aoiShapeCount} {aoiShapeCount === 1 ? 'shape' : 'shapes'}...
          {/if}
        </strong>
        <div class="wb-aoi-meta-row">
          <span>{aoiShapeCount} {aoiShapeCount === 1 ? 'shape' : 'shapes'} (union)</span>
          {#if formattedArea}
            <span class="mono">{formattedArea}</span>
          {/if}
        </div>
        {#if previewNums.length > 0}
          <div class="wb-chip-wrap">
            {#each previewNums.slice(0, 20) as pNum (pNum)}
              {#if IS_WEB_READONLY && onOpenPlot}
                <button type="button" class="wb-chip" onclick={() => onOpenPlot(pNum)}>{pNum}</button>
              {:else}
                <span class="wb-chip">{pNum}</span>
              {/if}
            {/each}
            {#if previewNums.length > 20}
              <span class="wb-muted">+{previewNums.length - 20} more</span>
            {/if}
          </div>
        {/if}
      </div>
    {/if}

    {#if IS_WEB_READONLY}
      <div class="wb-btn-row" data-web-polygon-filter-controls>
        <button
          type="button"
          class="wb-btn wb-btn-primary"
          disabled={loading || !aoiPreview || aoiPreview.matchedCount === 0}
          onclick={() => onToggleAoiFilter?.(!aoiFilterActive)}
        >
          {aoiFilterActive
            ? `Showing ${aoiPreview?.matchedCount ?? 0} Filtered Plots (Show All)`
            : `Filter Map to ${aoiPreview?.matchedCount ?? 0} Plots`}
        </button>
        {#if aoiFilterActive}
          <button type="button" class="wb-btn" onclick={() => onToggleAoiFilter?.(false)}>
            Clear Polygon Filter
          </button>
        {/if}
      </div>
    {:else}
      <div class="wb-form-stack">
        <label for="aoi-target-mode">Target *_SU Destination</label>
        <select id="aoi-target-mode" bind:value={aoiTargetMode} class="wb-input">
          <option value="update_active" disabled={!su || su === 'None'}>
            Update Active SU ({su && su !== 'None' ? `${su}_SU` : 'None selected'})
          </option>
          <option value="create_project_su">Create New *_SU Table in Project ({project}.db)</option>
          <option value="create_su_file">Create New Site Unit File (.db)</option>
        </select>

        {#if aoiTargetMode !== 'update_active'}
          <label for="aoi-su-name">New SU Table Prefix</label>
          <input id="aoi-su-name" class="wb-input" bind:value={aoiSUName} placeholder="e.g. SBS_NorthAOI" />
        {/if}

        {#if aoiTargetMode === 'create_su_file'}
          <label for="aoi-su-filepath">New Site Unit File Path (.db)</label>
          <input id="aoi-su-filepath" class="wb-input" bind:value={aoiFilePath} placeholder="/path/to/NewAOI_SU.db" />
        {/if}

        <label for="aoi-site-unit">Assigned SiteUnit Code</label>
        <input id="aoi-site-unit" class="wb-input" bind:value={aoiSiteUnit} placeholder="e.g. SBSmk1/01" />

        {#if aoiTargetMode !== 'update_active'}
          <label class="wb-check-row">
            <input type="checkbox" bind:checked={aoiIncludeUnassigned} />
            <span>Include non-AOI project plots as unassigned (NULL)</span>
          </label>
          <label class="wb-check-row">
            <input type="checkbox" bind:checked={aoiActivate} />
            <span>Switch active context to new *_SU immediately</span>
          </label>
        {/if}

        <button
          type="button"
          class="wb-btn wb-btn-primary"
          disabled={mutating || loading || !aoiPreview || aoiPreview.matchedCount === 0 || !aoiSiteUnit.trim()}
          onclick={() =>
            void onCommit?.({
              mode: aoiTargetMode,
              suName: aoiSUName.trim(),
              filePath: aoiFilePath.trim(),
              siteUnit: aoiSiteUnit.trim(),
              includeNonAoiPlotsAsUnassigned: aoiIncludeUnassigned,
              activate: aoiActivate,
            })}
        >
          {mutating ? 'Saving *_SU...' : `Assign ${aoiPreview?.matchedCount ?? 0} AOI Plots to *_SU`}
        </button>
      </div>
    {/if}
  </div>
</div>

<style>
  .wb-draw-quick-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.35rem;
  }
  .wb-btn-icon-label {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.35rem;
  }
  .wb-aoi-meta-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    font-size: 0.72rem;
    color: var(--vpro-ink-secondary);
  }
</style>
