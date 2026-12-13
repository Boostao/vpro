<script lang="ts">
  import { filterSUsWithPlotsRows, formatUnitNameSource, type NormalizedSUsWithPlotsReport } from '../susWithPlots';

  interface Props {
    report: NormalizedSUsWithPlotsReport;
    filterQuery?: string;
    onFilterChange?: (query: string) => void;
    onOpenPlot?: (plotNumber: string) => void;
  }

  let { report, filterQuery = '', onFilterChange, onOpenPlot }: Props = $props();

  const filteredRows = $derived(filterSUsWithPlotsRows(report.rows, filterQuery));
</script>

<section class="sus-results" data-sus-plots-results aria-label="Site Units with Plots preview">
  <div class="sus-summary-bar" data-sus-plots-summary>
    <div class="summary-metrics">
      <span><strong>{report.totalUnits}</strong> site unit{report.totalUnits === 1 ? '' : 's'}</span>
      <span>
        <strong>{report.totalAssignedPlots}</strong> assigned plot{report.totalAssignedPlots === 1 ? '' : 's'}
      </span>
      <span><strong>{report.totalProjectPlots}</strong> project plot{report.totalProjectPlots === 1 ? '' : 's'}</span>
      {#if report.unassignedCount > 0}
        <span><strong>{report.unassignedCount}</strong> unassigned</span>
      {/if}
      {#if report.excludedUnitCount > 0}
        <span>
          <strong>{report.excludedUnitCount}</strong> excluded unit{report.excludedUnitCount === 1 ? '' : 's'}
          ({report.excludedPlotCount} plot{report.excludedPlotCount === 1 ? '' : 's'})
        </span>
      {/if}
    </div>
    <label class="filter-field">
      <span class="sr-only">Filter Site Units or plots</span>
      <input
        type="search"
        data-sus-plots-filter
        value={filterQuery}
        placeholder="Filter by Site Unit, name, or PlotNumber..."
        oninput={(e) => onFilterChange?.(e.currentTarget.value)}
      />
    </label>
  </div>

  {#if report.fallbackNotice}
    <p class="sus-notice" role="status" data-sus-plots-fallback>{report.fallbackNotice}</p>
  {/if}
  {#if report.appliedExclusions.length > 0}
    <p class="sus-exclusions-applied" data-sus-plots-applied-exclusions>
      Applied exclusions:
      {#each report.appliedExclusions as pattern (pattern)}
        <code class="exclusion-chip">{pattern}</code>
      {/each}
    </p>
  {/if}

  {#if filteredRows.length === 0}
    <p class="sus-empty" role="status" data-sus-plots-empty>
      {report.rows.length === 0
        ? 'No Site Units matched the current report options.'
        : 'No Site Units match your search filter.'}
    </p>
  {:else}
    <div class="table-scroll">
      <table class="sus-table" data-sus-plots-table>
        <caption>{report.title} — {report.scopeLabel || report.project}</caption>
        <thead>
          <tr>
            <th scope="col">Site Unit</th>
            <th scope="col">Site Unit Name</th>
            <th scope="col" class="num-col">Plots</th>
            <th scope="col">Plot Numbers</th>
          </tr>
        </thead>
        <tbody>
          {#each filteredRows as row (row.siteUnit)}
            {@const sourceBadge = formatUnitNameSource(row.nameSource)}
            <tr data-sus-plots-row={row.siteUnit}>
              <th scope="row" class="unit-code">{row.siteUnit}</th>
              <td class="unit-name">
                <span>{row.unitName || '—'}</span>
                {#if sourceBadge}
                  <span class="source-badge">{sourceBadge}</span>
                {/if}
              </td>
              <td class="num-col">{row.plotCount}</td>
              <td class="plot-list-cell">
                <div class="plot-chip-list">
                  {#each row.plotNumbers as plotNumber (`${row.siteUnit}:${plotNumber}`)}
                    {#if onOpenPlot}
                      <button
                        type="button"
                        class="plot-chip plot-chip-btn"
                        data-sus-plot-number={plotNumber}
                        title={`Open plot ${plotNumber}`}
                        onclick={() => onOpenPlot(plotNumber)}
                      >
                        {plotNumber}
                      </button>
                    {:else}
                      <span class="plot-chip" data-sus-plot-number={plotNumber}>{plotNumber}</span>
                    {/if}
                  {/each}
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  {#if report.unassignedPlots.length > 0}
    <section class="unassigned-card" data-sus-plots-unassigned aria-label="Unassigned project plots">
      <h2>Unassigned Project Plots ({report.unassignedPlots.length})</h2>
      <div class="plot-chip-list">
        {#each report.unassignedPlots as plotNumber (plotNumber)}
          {#if onOpenPlot}
            <button
              type="button"
              class="plot-chip plot-chip-btn"
              data-sus-unassigned-plot={plotNumber}
              title={`Open plot ${plotNumber}`}
              onclick={() => onOpenPlot(plotNumber)}
            >
              {plotNumber}
            </button>
          {:else}
            <span class="plot-chip" data-sus-unassigned-plot={plotNumber}>{plotNumber}</span>
          {/if}
        {/each}
      </div>
    </section>
  {/if}
</section>

<style>
  .sus-results {
    display: grid;
    gap: 0.65rem;
    min-width: 0;
  }
  .sus-summary-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.65rem;
    padding: 0.55rem 0.75rem;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-radius: 0.35rem;
    font-size: 0.82rem;
  }
  .summary-metrics {
    display: flex;
    flex-wrap: wrap;
    gap: 0.9rem;
    color: var(--vpro-ink);
  }
  .filter-field {
    min-width: min(100%, 250px);
    flex: 0 1 290px;
  }
  .filter-field input {
    box-sizing: border-box;
    width: 100%;
    padding: 0.4rem 0.5rem;
    border: 1px solid var(--vpro-border-strong);
    border-radius: 0.25rem;
    background: var(--vpro-surface);
    color: var(--vpro-ink);
    font-size: 0.83rem;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0, 0, 0, 0);
    white-space: nowrap;
  }
  .sus-notice,
  .sus-exclusions-applied,
  .sus-empty {
    margin: 0;
    padding: 0.5rem 0.75rem;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-left: 4px solid var(--vpro-gold);
    border-radius: 0.3rem;
    font-size: 0.82rem;
  }
  .sus-exclusions-applied {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    border-left-color: var(--vpro-navy);
  }
  .exclusion-chip {
    padding: 0.1rem 0.4rem;
    border-radius: 0.25rem;
    background: var(--vpro-canvas);
    border: 1px solid var(--vpro-border);
    font-size: 0.78rem;
  }
  .table-scroll {
    max-width: 100%;
    overflow-x: auto;
    border: 1px solid var(--vpro-border);
    border-radius: 0.35rem;
    background: var(--vpro-surface);
  }
  .sus-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.83rem;
  }
  .sus-table caption {
    text-align: left;
    padding: 0.55rem 0.75rem;
    font-weight: 700;
    color: var(--vpro-navy);
    border-bottom: 1px solid var(--vpro-border);
    background: var(--vpro-canvas);
  }
  .sus-table th,
  .sus-table td {
    padding: 0.5rem 0.7rem;
    text-align: left;
    vertical-align: top;
    border-bottom: 1px solid var(--vpro-border);
  }
  .sus-table thead th {
    background: var(--vpro-canvas);
    color: var(--vpro-navy);
    font-weight: 700;
    white-space: nowrap;
  }
  .unit-code {
    font-family: var(--vpro-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
    font-variant-numeric: tabular-nums;
    font-weight: 700;
    color: var(--vpro-navy);
    white-space: nowrap;
  }
  .unit-name {
    min-width: 12rem;
    overflow-wrap: anywhere;
  }
  .source-badge {
    display: inline-block;
    margin-left: 0.4rem;
    padding: 0.08rem 0.4rem;
    border-radius: 999px;
    border: 1px solid var(--vpro-border);
    background: var(--vpro-canvas);
    color: var(--vpro-ink-secondary);
    font-size: 0.72rem;
    font-weight: 600;
    white-space: nowrap;
  }
  .num-col {
    text-align: right;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .plot-list-cell {
    min-width: 16rem;
  }
  .plot-chip-list {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem;
  }
  .plot-chip {
    display: inline-flex;
    align-items: center;
    padding: 0.14rem 0.45rem;
    border-radius: 0.25rem;
    border: 1px solid var(--vpro-border);
    background: var(--vpro-canvas);
    color: var(--vpro-ink);
    font-family: var(--vpro-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
    font-variant-numeric: tabular-nums;
    font-size: 0.79rem;
    line-height: 1.3;
  }
  .plot-chip-btn {
    cursor: pointer;
    border-color: var(--vpro-border-strong);
    color: var(--vpro-navy);
  }
  .plot-chip-btn:hover {
    background: var(--vpro-surface);
    border-color: var(--vpro-navy);
  }
  .unassigned-card {
    display: grid;
    gap: 0.5rem;
    padding: 0.75rem;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border);
    border-left: 4px solid var(--vpro-gold);
    border-radius: 0.35rem;
  }
  .unassigned-card h2 {
    margin: 0;
    font-size: 0.92rem;
    color: var(--vpro-navy);
  }
</style>
