<script lang="ts">
  import type { BECMasterFilterOptions, BECMasterFilterState } from './webBECMasterFilter';

  let {
    options,
    filter = $bindable(),
    toggleValue,
  }: {
    options: BECMasterFilterOptions | null;
    filter: BECMasterFilterState;
    toggleValue: (list: readonly string[], value: string) => string[];
  } = $props();

  let qualityExpanded = $state(true);
</script>

<!-- 3. Quality Filters -->
<fieldset class="web-filter-section" data-filter-section="quality">
  <legend class="web-section-legend">
    <button
      type="button"
      class="web-legend-toggle"
      aria-expanded={qualityExpanded}
      onclick={() => (qualityExpanded = !qualityExpanded)}
    >
      <span>3. Quality &amp; Location Accuracy</span>
      <span class="text-[11px] font-normal text-vpro-ink-muted">{qualityExpanded ? 'Hide' : 'Show'}</span>
    </button>
  </legend>

  {#if qualityExpanded}
    <div class="web-field-group">
      <div class="web-field-label">Site Plot Quality</div>
      <div class="web-chip-grid">
        {#each options?.sitePlotQualities ?? [] as q (q.code)}
          <button
            type="button"
            class="web-toggle-chip"
            class:selected={filter.sitePlotQualities.includes(q.code)}
            aria-pressed={filter.sitePlotQualities.includes(q.code)}
            title={q.label}
            onclick={() =>
              (filter = {
                ...filter,
                sitePlotQualities: toggleValue(filter.sitePlotQualities, q.code),
              })}
            data-site-quality-chip={q.code}
          >
            {q.code}
          </button>
        {/each}
      </div>
    </div>

    <div class="web-field-group">
      <div class="web-field-label">Veg Plot Quality</div>
      <div class="web-chip-grid">
        {#each options?.vegPlotQualities ?? [] as q (q.code)}
          <button
            type="button"
            class="web-toggle-chip"
            class:selected={filter.vegPlotQualities.includes(q.code)}
            aria-pressed={filter.vegPlotQualities.includes(q.code)}
            title={q.label}
            onclick={() =>
              (filter = {
                ...filter,
                vegPlotQualities: toggleValue(filter.vegPlotQualities, q.code),
              })}
            data-veg-quality-chip={q.code}
          >
            {q.code}
          </button>
        {/each}
      </div>
    </div>

    <div class="web-field-group">
      <div class="web-field-label">Soil Plot Quality</div>
      <div class="web-chip-grid">
        {#each options?.soilPlotQualities ?? [] as q (q.code)}
          <button
            type="button"
            class="web-toggle-chip"
            class:selected={filter.soilPlotQualities.includes(q.code)}
            aria-pressed={filter.soilPlotQualities.includes(q.code)}
            title={q.label}
            onclick={() =>
              (filter = {
                ...filter,
                soilPlotQualities: toggleValue(filter.soilPlotQualities, q.code),
              })}
            data-soil-quality-chip={q.code}
          >
            {q.code}
          </button>
        {/each}
      </div>
    </div>

    <div class="web-field-group">
      <label class="web-field-label" for="becmaster-loc-accuracy">Location Accuracy</label>
      <select
        id="becmaster-loc-accuracy"
        class="web-select"
        bind:value={filter.locationAccuracy}
        data-filter-location-accuracy
      >
        <option value="">Any accuracy</option>
        {#each options?.locationAccuracies ?? [] as acc (acc.code)}
          <option value={acc.code}>{acc.label}</option>
        {/each}
      </select>
    </div>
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

  .web-legend-toggle {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    border: none;
    background: transparent;
    padding: 0;
    font: inherit;
    color: inherit;
    text-transform: inherit;
    letter-spacing: inherit;
    cursor: pointer;
  }

  .web-field-group {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .web-field-label {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--vpro-ink, #313132);
  }

  .web-chip-grid {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }

  .web-toggle-chip {
    padding: 3px 8px;
    border-radius: 4px;
    border: 1px solid var(--vpro-border, #d1d5db);
    background: #ffffff;
    font-size: 11.5px;
    font-weight: 600;
    color: var(--vpro-ink, #313132);
    cursor: pointer;
  }

  .web-toggle-chip:hover {
    border-color: var(--vpro-navy, #003366);
  }

  .web-toggle-chip.selected {
    background: var(--vpro-navy, #003366);
    border-color: var(--vpro-navy, #003366);
    color: #ffffff;
  }

  .web-select {
    width: 100%;
    padding: 5px 8px;
    border: 1px solid var(--vpro-border, #d1d5db);
    border-radius: 4px;
    background: #ffffff;
    font-size: 12px;
    color: var(--vpro-ink, #313132);
  }
</style>
