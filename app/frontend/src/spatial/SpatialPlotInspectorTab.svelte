<script lang="ts">
  import type { SpatialAttributeSuggestion } from '../../bindings/github.com/boostao/vpro/app';
  import type { WorkbenchPlotPoint } from './geospatialWorkbench';
  import { formatQuickCover, type PlotQuickSummary } from './plotQuickSummary';

  type InspectorMode = 'all' | 'site-veg' | 'pin-bgc';

  let {
    selectedPlot = null,
    selectedSuggestion = null,
    suggestionBusy = false,
    plotSummary = null,
    plotSummaryBusy = false,
    filteredPoints = [],
    onOpenPlot,
    onInspectPlot,
  }: {
    selectedPlot?: WorkbenchPlotPoint | null;
    selectedSuggestion?: SpatialAttributeSuggestion | null;
    suggestionBusy?: boolean;
    plotSummary?: PlotQuickSummary | null;
    plotSummaryBusy?: boolean;
    filteredPoints?: WorkbenchPlotPoint[];
    onOpenPlot?: (plotNumber: string) => void;
    onInspectPlot: (pt: WorkbenchPlotPoint) => Promise<void> | void;
  } = $props();

  let inspectorMode = $state<InspectorMode>('all');

  const populatedStrata = $derived((plotSummary?.strata ?? []).filter((s) => s.entries.length > 0));
  const showPinSection = $derived(inspectorMode === 'all' || inspectorMode === 'pin-bgc');
  const showSiteVegSection = $derived(inspectorMode === 'all' || inspectorMode === 'site-veg');
  const showPlotList = $derived(inspectorMode !== 'site-veg');

  function formatTopography(
    slope: number | null | undefined,
    aspect: number | null | undefined,
    elevation: number | null | undefined
  ): string {
    const s = slope != null ? `${slope}%` : '-';
    const a = aspect != null ? `${aspect} deg` : '-';
    const e = elevation != null ? `${elevation} m` : '-';
    return `${s} / ${a} / ${e}`;
  }
</script>

<div class="wb-panel-body">
  {#if selectedPlot}
    <div class="wb-card" data-plot-inspector-card>
      <div class="wb-card-head">
        <div>
          <span class="wb-label">PLOT PIN</span>
          <h2>{selectedPlot.plotNumber}</h2>
        </div>
        {#if onOpenPlot}
          <button type="button" class="wb-btn wb-btn-primary" onclick={() => onOpenPlot?.(selectedPlot!.plotNumber)}>
            Open in FS882 Editor
          </button>
        {/if}
      </div>

      <div class="wb-inspector-tabs" role="tablist" aria-label="Plot inspector sections">
        <button
          type="button"
          role="tab"
          class="wb-inspector-tab"
          class:is-active={inspectorMode === 'all'}
          aria-selected={inspectorMode === 'all'}
          data-inspector-mode="all"
          onclick={() => (inspectorMode = 'all')}
        >
          Overview
        </button>
        <button
          type="button"
          role="tab"
          class="wb-inspector-tab"
          class:is-active={inspectorMode === 'site-veg'}
          aria-selected={inspectorMode === 'site-veg'}
          data-inspector-mode="site-veg"
          onclick={() => (inspectorMode = 'site-veg')}
        >
          Site &amp; Veg{#if plotSummary}
            ({plotSummary.speciesCount}){/if}
        </button>
        <button
          type="button"
          role="tab"
          class="wb-inspector-tab"
          class:is-active={inspectorMode === 'pin-bgc'}
          aria-selected={inspectorMode === 'pin-bgc'}
          data-inspector-mode="pin-bgc"
          onclick={() => (inspectorMode = 'pin-bgc')}
        >
          Coordinates &amp; BGC
        </button>
      </div>

      {#if showPinSection}
        <dl class="wb-kv-grid">
          <div>
            <dt>NAD83 Lat, Lon</dt>
            <dd>{selectedPlot.lat.toFixed(5)}, {selectedPlot.lon.toFixed(5)}</dd>
          </div>
          <div>
            <dt>Active SiteUnit</dt>
            <dd>{selectedPlot.siteUnit || 'Unassigned'}</dd>
          </div>
          <div>
            <dt>Field BGC</dt>
            <dd>{selectedPlot.fieldBgc || 'Blank'}</dd>
          </div>
          <div>
            <dt>GIS_BGC (v13)</dt>
            <dd class:wb-flag-text={selectedPlot.bgcMismatch}>
              {selectedPlot.gisBgc || selectedSuggestion?.gisBgc || 'Pending'}
              {#if selectedPlot.bgcMismatch}
                (Mismatch){/if}
            </dd>
          </div>
          <div>
            <dt>UTM vs DD Delta</dt>
            <dd class:wb-flag-text={selectedPlot.divergenceFlagged}>
              {selectedPlot.hasUtm ? `${selectedPlot.divergenceMeters.toFixed(1)} m` : 'No UTM entered'}
            </dd>
          </div>
          <div>
            <dt>Elevation / Slope</dt>
            <dd>{selectedPlot.elevation ?? '-'} m / {selectedPlot.slope ?? '-'}%</dd>
          </div>
          <div>
            <dt>Ecosection</dt>
            <dd>{selectedPlot.ecosection || selectedSuggestion?.ecosection || '-'}</dd>
          </div>
          <div>
            <dt>NR District</dt>
            <dd>{selectedPlot.fsRegionDistrict || selectedSuggestion?.fsRegionDistrict || '-'}</dd>
          </div>
        </dl>

        {#if suggestionBusy}
          <p class="wb-muted" role="status">Looking up local BGC &amp; boundary overlay...</p>
        {:else if selectedSuggestion}
          <div class="wb-suggestion-box">
            <strong>
              Map Overlay Suggestion ({selectedSuggestion.bgcSource || 'overview'} z{selectedSuggestion.bgcZoom}):
            </strong>
            <div>BGC: {selectedSuggestion.gisBgc || '-'} ({selectedSuggestion.zoneName || 'BC'})</div>
            {#if selectedSuggestion.utmZone > 0}
              <div>
                NAD83 UTM Zone {selectedSuggestion.utmZone}: {selectedSuggestion.utmEasting.toFixed(1)} E, {selectedSuggestion.utmNorthing.toFixed(
                  1
                )} N
              </div>
            {:else}
              <div>NAD83 UTM: Outside supported Canadian / BC UTM zones</div>
            {/if}
            <div>
              BCGS 1:20k Sheet: {selectedSuggestion.ntsMapSheet || '-'} | District: {selectedSuggestion.fsRegionDistrict ||
                '-'}
            </div>
            {#if selectedSuggestion.terrainSanityNote}
              <div class="wb-muted">{selectedSuggestion.terrainSanityNote}</div>
            {/if}
          </div>
        {/if}
      {/if}

      {#if showSiteVegSection}
        <section class="wb-quick-summary" aria-label="Site and vegetation summary" data-plot-site-veg-summary>
          <div class="wb-quick-summary-head">
            <h3>Site &amp; Vegetation Summary</h3>
            {#if plotSummary}
              <span class="wb-quick-count">{plotSummary.speciesCount} species</span>
            {/if}
          </div>

          {#if plotSummaryBusy && !plotSummary}
            <p class="wb-muted" role="status">Loading site card and vegetation list...</p>
          {:else if plotSummary}
            <dl class="wb-kv-grid wb-site-summary-grid" data-plot-site-summary>
              <div>
                <dt>PlotNumber</dt>
                <dd class="mono">{plotSummary.plotNumber}</dd>
              </div>
              <div>
                <dt>BGC / Site Series</dt>
                <dd class="mono">
                  {plotSummary.fieldBgc || '-'}{#if plotSummary.siteSeries}
                    / {plotSummary.siteSeries}{/if}
                </dd>
              </div>
              <div>
                <dt>Moisture / Nutrient</dt>
                <dd class="mono">
                  {plotSummary.moistureRegime || '-'} / {plotSummary.nutrientRegime || '-'}
                </dd>
              </div>
              <div>
                <dt>Slope / Aspect / Elev</dt>
                <dd class="mono">
                  {formatTopography(plotSummary.slope, plotSummary.aspect, plotSummary.elevation)}
                </dd>
              </div>
              <div>
                <dt>Date</dt>
                <dd class="mono">{plotSummary.date || '-'}</dd>
              </div>
              <div>
                <dt>Surveyor</dt>
                <dd>{plotSummary.surveyor || '-'}</dd>
              </div>
            </dl>

            {#if plotSummary.notes}
              <div class="wb-site-notes" data-plot-site-notes>
                <span class="wb-site-notes-label">Notes</span>
                <p>{plotSummary.notes}</p>
              </div>
            {/if}

            <div
              class="wb-veg-running-list"
              class:is-expanded={inspectorMode === 'site-veg'}
              data-plot-veg-summary
              aria-label="Vegetation running list by stratum"
            >
              {#if !plotSummary.vegAvailable}
                <p class="wb-muted">{plotSummary.vegUnavailableReason}</p>
              {:else if populatedStrata.length === 0}
                <p class="wb-muted">No vegetation species recorded for this plot.</p>
              {:else}
                {#each populatedStrata as stratum (stratum.key)}
                  <div class="wb-veg-stratum" data-veg-stratum={stratum.key}>
                    <div class="wb-veg-stratum-head">
                      <span class="wb-veg-stratum-title">
                        <span class="wb-veg-stratum-code">{stratum.code}</span>
                        <span>{stratum.label}</span>
                      </span>
                      <span class="wb-veg-stratum-meta mono">
                        {#if stratum.totalCover !== null}
                          {formatQuickCover(stratum.totalCover)} total ·
                        {/if}
                        {stratum.entries.length} spp.
                      </span>
                    </div>
                    <ul class="wb-veg-entries">
                      {#each stratum.entries as entry (entry.species)}
                        <li
                          class="wb-veg-row"
                          title={entry.layerDetail ? `${entry.species}: ${entry.layerDetail}` : entry.species}
                        >
                          <span class="wb-veg-species mono">{entry.species}</span>
                          {#if entry.layerDetail}
                            <span class="wb-veg-sublayers mono">{entry.layerDetail}</span>
                          {/if}
                          <span class="wb-veg-cover mono">{entry.coverDisplay}</span>
                        </li>
                      {/each}
                    </ul>
                  </div>
                {/each}
              {/if}
            </div>
          {:else}
            <p class="wb-muted">Select a plot on the map to load its site details and vegetation running list.</p>
          {/if}
        </section>
      {/if}
    </div>
  {:else}
    <p class="wb-muted">
      Click any plot pin on the map or choose from the list below to inspect coordinates, site details, and vegetation.
    </p>
  {/if}

  {#if showPlotList}
    <div class="wb-list-header">Scoped Plots ({filteredPoints.length})</div>
    <div class="wb-plot-list">
      {#each filteredPoints.slice(0, 120) as pt (pt.plotNumber)}
        <button
          type="button"
          class="wb-plot-row"
          class:selected={selectedPlot?.plotNumber === pt.plotNumber}
          onclick={() => void onInspectPlot(pt)}
        >
          <span class="wb-plot-code mono">{pt.plotNumber}</span>
          <span>{pt.fieldBgc || '-'} -&gt; {pt.gisBgc || '-'}</span>
          {#if pt.bgcMismatch || pt.divergenceFlagged}
            <span class="wb-pill-err">QA</span>
          {/if}
        </button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .wb-inspector-tabs {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    border: 1px solid var(--vpro-border-strong);
    border-radius: var(--vpro-radius-sm, 4px);
    overflow: hidden;
    background: var(--vpro-surface);
  }
  .wb-inspector-tab {
    padding: 0.28rem 0.35rem;
    border: none;
    border-right: 1px solid var(--vpro-border);
    background: transparent;
    color: var(--vpro-ink-secondary);
    font-size: 0.7rem;
    font-weight: 700;
    cursor: pointer;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .wb-inspector-tab:last-child {
    border-right: none;
  }
  .wb-inspector-tab:hover:not(.is-active) {
    background: var(--vpro-navy-tint);
    color: var(--vpro-navy);
  }
  .wb-inspector-tab.is-active {
    background: var(--vpro-navy);
    color: var(--vpro-surface);
  }
  .wb-quick-summary {
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
    padding-top: 0.45rem;
    border-top: 1px solid var(--vpro-border);
  }
  .wb-quick-summary-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.4rem;
  }
  .wb-quick-summary-head h3 {
    margin: 0;
    font-size: 0.78rem;
    font-weight: 700;
    color: var(--vpro-navy);
  }
  .wb-quick-count {
    padding: 0.08rem 0.4rem;
    border-radius: 999px;
    background: var(--vpro-navy-tint);
    border: 1px solid var(--vpro-info-border);
    color: var(--vpro-navy);
    font-size: 0.68rem;
    font-weight: 700;
  }
  .wb-site-summary-grid {
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-radius: var(--vpro-radius-sm, 4px);
    padding: 0.42rem 0.5rem;
  }
  .wb-site-notes {
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-left: 3px solid var(--vpro-gold);
    border-radius: var(--vpro-radius-xs, 3px);
    padding: 0.35rem 0.5rem;
    font-size: 0.73rem;
  }
  .wb-site-notes-label {
    display: block;
    font-size: 0.65rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--vpro-ink-secondary);
    margin-bottom: 0.15rem;
  }
  .wb-site-notes p {
    margin: 0;
    color: var(--vpro-ink);
    line-height: 1.35;
    white-space: pre-wrap;
    word-break: break-word;
  }
  .wb-veg-running-list {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    max-height: 240px;
    overflow-y: auto;
    padding-right: 2px;
  }
  .wb-veg-running-list.is-expanded {
    max-height: 380px;
  }
  .wb-veg-stratum {
    border: 1px solid var(--vpro-border);
    border-radius: var(--vpro-radius-sm, 4px);
    background: var(--vpro-surface);
    overflow: hidden;
  }
  .wb-veg-stratum-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.4rem;
    padding: 0.28rem 0.48rem;
    background: var(--vpro-canvas);
    border-bottom: 1px solid var(--vpro-border);
    font-size: 0.72rem;
    font-weight: 700;
    color: var(--vpro-navy);
  }
  .wb-veg-stratum-title {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .wb-veg-stratum-code {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 16px;
    height: 16px;
    border-radius: 3px;
    background: var(--vpro-navy);
    color: var(--vpro-gold);
    font-size: 0.66rem;
    font-weight: 700;
  }
  .wb-veg-stratum-meta {
    font-size: 0.67rem;
    font-weight: 600;
    color: var(--vpro-ink-secondary);
  }
  .wb-veg-entries {
    list-style: none;
    margin: 0;
    padding: 0.2rem 0.45rem;
    display: flex;
    flex-direction: column;
    gap: 0.14rem;
  }
  .wb-veg-row {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.4rem;
    padding: 0.14rem 0;
    border-bottom: 1px dotted var(--vpro-border);
    font-size: 0.73rem;
  }
  .wb-veg-row:last-child {
    border-bottom: none;
  }
  .wb-veg-species {
    font-weight: 700;
    color: var(--vpro-ink);
    flex-shrink: 0;
  }
  .wb-veg-sublayers {
    flex: 1 1 auto;
    min-width: 0;
    font-size: 0.65rem;
    color: var(--vpro-ink-secondary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-align: right;
  }
  .wb-veg-cover {
    font-weight: 700;
    color: var(--vpro-navy);
    min-width: 34px;
    text-align: right;
    flex-shrink: 0;
  }
</style>
