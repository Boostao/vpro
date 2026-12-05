<script lang="ts">
  import { Search } from '@lucide/svelte';
  import {
    computeAvailableSubzones,
    pruneSelectedSubzones,
    type BECMasterFilterOptions,
    type BECMasterFilterState,
  } from './webBECMasterFilter';

  let {
    options,
    filter = $bindable(),
    toggleValue,
  }: {
    options: BECMasterFilterOptions | null;
    filter: BECMasterFilterState;
    toggleValue: (list: readonly string[], value: string) => string[];
  } = $props();

  let subzoneSearch = $state('');

  const availableSubzones = $derived(computeAvailableSubzones(options?.subzonesByZone, filter.zones));

  const filteredSubzones = $derived.by(() => {
    const q = subzoneSearch.trim().toLowerCase();
    if (!q) return availableSubzones;
    return availableSubzones.filter((sz) => sz.toLowerCase().includes(q));
  });

  function toggleZone(zone: string) {
    const nextZones = toggleValue(filter.zones, zone);
    const nextAvail = computeAvailableSubzones(options?.subzonesByZone, nextZones);
    const nextSubzones = pruneSelectedSubzones(filter.subzones, nextAvail);
    filter = { ...filter, zones: nextZones, subzones: nextSubzones };
  }
</script>

<!-- 2. Attribute Filters -->
<fieldset class="web-filter-section" data-filter-section="attributes">
  <legend class="web-section-legend">2. Attribute Filters</legend>

  <div class="web-field-group">
    <div class="web-field-label">BGC Zone ({filter.zones.length} selected)</div>
    <div class="web-chip-grid">
      {#each options?.zones ?? [] as zone (zone)}
        <button
          type="button"
          class="web-toggle-chip"
          class:selected={filter.zones.includes(zone)}
          aria-pressed={filter.zones.includes(zone)}
          onclick={() => toggleZone(zone)}
          data-zone-chip={zone}
        >
          {zone}
        </button>
      {/each}
    </div>
  </div>

  <div class="web-field-group">
    <div class="web-field-label">
      Subzone / BGC ({filter.subzones.length} selected)
      {#if filter.zones.length > 0}
        <span class="web-field-subnote">in {filter.zones.join(', ')}</span>
      {/if}
    </div>
    <div class="web-search-box">
      <Search size={13} aria-hidden="true" />
      <input
        type="search"
        bind:value={subzoneSearch}
        placeholder="Filter subzones (e.g. CWHvm1)..."
        aria-label="Filter BGC subzones"
      />
    </div>
    <div class="web-check-list web-check-list-compact">
      {#if filteredSubzones.length === 0}
        <div class="web-empty-note">No matching subzones.</div>
      {:else}
        {#each filteredSubzones as sz (sz)}
          <label class="web-check-item">
            <input
              type="checkbox"
              checked={filter.subzones.includes(sz)}
              onchange={() => (filter = { ...filter, subzones: toggleValue(filter.subzones, sz) })}
              data-subzone-checkbox={sz}
            />
            <span class="font-mono text-[11px]">{sz}</span>
          </label>
        {/each}
      {/if}
    </div>
  </div>

  <div class="web-field-group">
    <div class="web-field-label">Survey Year Range</div>
    <div class="web-coord-pair">
      <label class="web-num-field">
        <span>Start Year</span>
        <input
          type="number"
          min={options?.minYear || 1950}
          max={options?.maxYear || 2030}
          placeholder={options?.minYear ? String(options.minYear) : '1965'}
          bind:value={filter.minYear}
          data-filter-min-year
        />
      </label>
      <label class="web-num-field">
        <span>End Year</span>
        <input
          type="number"
          min={options?.minYear || 1950}
          max={options?.maxYear || 2030}
          placeholder={options?.maxYear ? String(options.maxYear) : '2026'}
          bind:value={filter.maxYear}
          data-filter-max-year
        />
      </label>
    </div>
  </div>

  <div class="web-field-group">
    <div class="web-field-label">Successional Status ({filter.successionalStatuses.length})</div>
    <div class="web-check-list web-check-list-compact">
      {#each options?.successionalStatuses ?? [] as st (st.code)}
        <label class="web-check-item">
          <input
            type="checkbox"
            checked={filter.successionalStatuses.includes(st.code)}
            onchange={() =>
              (filter = {
                ...filter,
                successionalStatuses: toggleValue(filter.successionalStatuses, st.code),
              })}
            data-succ-checkbox={st.code}
          />
          <span class="web-code-pill">{st.code}</span>
          <span class="truncate">{st.label}</span>
        </label>
      {/each}
    </div>
  </div>

  <div class="web-field-group">
    <div class="web-field-label">Structural Stage ({filter.structuralStages.length})</div>
    <div class="web-check-list web-check-list-compact">
      {#each options?.structuralStages ?? [] as sg (sg.code)}
        <label class="web-check-item">
          <input
            type="checkbox"
            checked={filter.structuralStages.includes(sg.code)}
            onchange={() =>
              (filter = {
                ...filter,
                structuralStages: toggleValue(filter.structuralStages, sg.code),
              })}
            data-stage-checkbox={sg.code}
          />
          <span class="web-code-pill">{sg.code}</span>
          <span class="truncate">{sg.label}</span>
        </label>
      {/each}
    </div>
  </div>

  <label class="web-pub-only-check">
    <input type="checkbox" bind:checked={filter.inPublicationsOnly} data-filter-published-only />
    <span>Plots used in published classification only</span>
  </label>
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

  .web-field-subnote {
    font-weight: 400;
    color: var(--vpro-ink-muted, #5f6b7a);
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

  .web-empty-note {
    padding: 6px;
    font-size: 11.5px;
    color: var(--vpro-ink-muted, #5f6b7a);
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

  .web-pub-only-check {
    display: flex;
    align-items: flex-start;
    gap: 7px;
    padding-top: 2px;
    font-size: 12px;
    font-weight: 600;
    color: var(--vpro-ink, #313132);
    cursor: pointer;
  }

  .web-pub-only-check input {
    margin-top: 2px;
    accent-color: var(--vpro-navy, #003366);
  }
</style>
