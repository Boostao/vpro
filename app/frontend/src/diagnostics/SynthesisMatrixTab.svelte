<script lang="ts">
  import {
    DIAGNOSTIC_CODE_META,
    formatBreakpointUnitLabel,
    formatSynthesisMatrixCell,
    resolveDiagnosticCellClass,
    type BreakpointUnitRollup,
    type MatrixDisplayMode,
    type SpeciesMatrixSection,
    type SynthesisSnapshot,
  } from './classificationSynthesis';

  interface Props {
    snapshot: SynthesisSnapshot | null;
    matrixSections: SpeciesMatrixSection[];
    matrixDisplay: MatrixDisplayMode;
    useBreakpointGrouping: boolean;
    breakpointPolicy: 'lowest' | 'highest';
    breakpointRollups: BreakpointUnitRollup[];
    loading: boolean;
    dragOverUnit: string | null;
    onUnitDragOver: (ev: DragEvent, unitCode: string) => void;
    onUnitDragLeave: (unitCode: string) => void;
    onUnitDrop: (ev: DragEvent, unitCode: string) => void;
  }

  let {
    snapshot,
    matrixSections,
    matrixDisplay,
    useBreakpointGrouping,
    breakpointPolicy,
    breakpointRollups,
    loading,
    dragOverUnit,
    onUnitDragOver,
    onUnitDragLeave,
    onUnitDrop,
  }: Props = $props();

  type MatrixSpeciesRow = SpeciesMatrixSection['rows'][number];
  type VirtualMatrixRow =
    | { kind: 'section'; key: string; section: SpeciesMatrixSection }
    | { kind: 'species'; key: string; sp: MatrixSpeciesRow };

  const ROW_HEIGHT = 32;
  const OVERSCAN = 12;

  let containerEl = $state<HTMLDivElement | null>(null);
  let scrollTop = $state(0);
  let viewportHeight = $state(560);

  const flatMatrixRows = $derived.by(() => {
    const out: VirtualMatrixRow[] = [];
    for (const section of matrixSections) {
      out.push({ kind: 'section', key: `sec::${section.key}`, section });
      for (const sp of section.rows) {
        out.push({ kind: 'species', key: `sp::${section.key}::${sp.species}`, sp });
      }
    }
    return out;
  });

  $effect(() => {
    const maxScroll = Math.max(0, flatMatrixRows.length * ROW_HEIGHT - viewportHeight);
    if (scrollTop > maxScroll) {
      scrollTop = 0;
      if (containerEl) containerEl.scrollTop = 0;
    }
  });

  const virtualSlice = $derived.by(() => {
    const total = flatMatrixRows.length;
    if (total === 0) {
      return { startIndex: 0, endIndex: 0, topSpacerPx: 0, bottomSpacerPx: 0 };
    }
    const safeScroll = Math.max(0, scrollTop);
    const visibleCount = Math.max(1, Math.ceil(Math.max(ROW_HEIGHT, viewportHeight) / ROW_HEIGHT));
    const rawStart = Math.floor(safeScroll / ROW_HEIGHT);
    const startIndex = Math.max(0, Math.min(total - 1, rawStart - OVERSCAN));
    const endIndex = Math.min(total, rawStart + visibleCount + OVERSCAN);
    return {
      startIndex,
      endIndex,
      topSpacerPx: startIndex * ROW_HEIGHT,
      bottomSpacerPx: Math.max(0, (total - endIndex) * ROW_HEIGHT),
    };
  });

  const visibleMatrixRows = $derived(flatMatrixRows.slice(virtualSlice.startIndex, virtualSlice.endIndex));
</script>

<div class="syn-legend-bar">
  <span class="syn-legend-title">BEC Diagnostic Classes:</span>
  {#each Object.entries(DIAGNOSTIC_CODE_META) as [code, meta] (code)}
    <span class="diag-badge {meta.badgeClass}" title={meta.label}>
      {meta.shortLabel}
    </span>
  {/each}
  {#if snapshot?.lumpTableUsed}
    <span class="syn-lump-pill">
      Lumped via {snapshot.lumpTableUsed} ({snapshot.lumpFoldedTaxa} folded, {snapshot.lumpCappedCells} capped at 99%)
    </span>
  {/if}
  {#if snapshot?.suWritable}
    <span class="syn-drop-hint">
      Tip: Drag any outlier plot card onto a Site Unit column header to reassign live.
    </span>
  {/if}
</div>

{#if useBreakpointGrouping && breakpointRollups.length > 0}
  <div class="syn-breakpoint-rollups" data-synthesis-breakpoint-rollups>
    <span class="syn-legend-title">'~' Hierarchy Breakpoint Rollup ({breakpointPolicy}):</span>
    {#each breakpointRollups as rollup, rollupIdx (`${rollup.breakpointUnit}::${rollupIdx}`)}
      <span class="syn-breakpoint-chip">
        <strong>{formatBreakpointUnitLabel(rollup.breakpointUnit)}</strong>
        <span>n={rollup.plotCount}, {rollup.speciesCount} taxa</span>
        <span class="syn-muted">[{rollup.descendantUnits.join(', ')}]</span>
      </span>
    {/each}
  </div>
{/if}

<div
  class="syn-table-container"
  bind:this={containerEl}
  bind:clientHeight={viewportHeight}
  onscroll={(e) => {
    scrollTop = e.currentTarget.scrollTop;
  }}
>
  {#if !snapshot || snapshot.units.length === 0}
    <div class="syn-empty">
      {loading ? 'Computing BEC synthesis snapshot...' : 'No classified Site Units available in the current scope.'}
    </div>
  {:else}
    {@const totalColSpan = 4 + snapshot.units.length}
    <table class="syn-matrix-table" aria-rowcount={flatMatrixRows.length}>
      <thead>
        <tr>
          <th class="sticky-col col-code">Code</th>
          <th class="sticky-col col-sci">Scientific Name</th>
          <th class="col-lf">Stratum</th>
          <th class="col-diag">Diagnosis</th>
          {#each snapshot.units as unit (unit.siteUnit)}
            <th
              class="col-unit"
              class:drop-active={dragOverUnit === unit.siteUnit}
              ondragover={(ev) => onUnitDragOver(ev, unit.siteUnit)}
              ondragleave={() => onUnitDragLeave(unit.siteUnit)}
              ondrop={(ev) => onUnitDrop(ev, unit.siteUnit)}
              title={unit.longName
                ? `${unit.siteUnit} — ${unit.longName} (n=${unit.plotCount} plots, ${unit.diagnosticCount} diagnostic taxa)`
                : `${unit.siteUnit} (n=${unit.plotCount} plots)`}
            >
              <div class="unit-th-code">{unit.siteUnit}</div>
              <div class="unit-th-sub">n={unit.plotCount} · diag={unit.diagnosticCount}</div>
            </th>
          {/each}
        </tr>
      </thead>
      <tbody data-virtual-rendered={visibleMatrixRows.length} data-virtual-total={flatMatrixRows.length}>
        {#if virtualSlice.topSpacerPx > 0}
          <tr class="syn-virtual-spacer" aria-hidden="true" style={`height:${virtualSlice.topSpacerPx}px;`}>
            <td colspan={totalColSpan}></td>
          </tr>
        {/if}

        {#each visibleMatrixRows as vrow (vrow.key)}
          {#if vrow.kind === 'section'}
            {@const section = vrow.section}
            <tr class="syn-section-row" style={`height:${ROW_HEIGHT}px;`}>
              <td colspan={totalColSpan}>
                <strong>{section.title}</strong>
                {#if section.subtitle}
                  <span class="syn-section-sub">{section.subtitle}</span>
                {/if}
              </td>
            </tr>
          {:else}
            {@const sp = vrow.sp}
            <tr class="syn-data-row" style={`height:${ROW_HEIGHT}px;`}>
              <td class="sticky-col col-code mono-cell">
                {sp.species}
                {#if sp.sourceSpecies && sp.sourceSpecies.length > 0}
                  <span class="lump-origin-tag" title={`Includes lumped: ${sp.sourceSpecies.join(', ')}`}>
                    +{sp.sourceSpecies.length}
                  </span>
                {/if}
              </td>
              <td class="sticky-col col-sci" title={sp.englishName}>
                <em>{sp.scientificName}</em>
              </td>
              <td class="col-lf">{sp.stratumGroup}</td>
              <td class="col-diag">
                {#if sp.diagnosticCodes.length > 0}
                  <div class="diag-cell-badges">
                    {#each sp.diagnosticCodes as dc (dc)}
                      <span
                        class="diag-badge {DIAGNOSTIC_CODE_META[dc]?.badgeClass ?? ''}"
                        title={`${sp.diagnosticUnit}: ${DIAGNOSTIC_CODE_META[dc]?.label ?? dc}`}
                      >
                        {dc}
                      </span>
                    {/each}
                    <span class="diag-unit-ref">{sp.diagnosticUnit}</span>
                  </div>
                {/if}
              </td>
              {#each sp.cells as cell (cell.siteUnit)}
                <td
                  class="col-unit-val {resolveDiagnosticCellClass(cell.cellDiagnosticCodes)}"
                  title={cell.presentPlots > 0
                    ? `${sp.species} in ${cell.siteUnit}: ${cell.presentPlots}/${cell.plotCount} plots (${cell.presencePctText}%, Class ${cell.presenceRoman}), Mean All=${cell.meanCoverAllText}%, Mean Present=${cell.meanCoverPresentText}%, Signif=${cell.signifClass}`
                    : ''}
                >
                  {#if cell.presentPlots > 0}
                    <span>
                      {formatSynthesisMatrixCell(cell, matrixDisplay, snapshot.significanceBasis)}
                    </span>
                    {#if cell.isPrimaryDiagnosticUnit && cell.cellDiagnosticCodes.length > 0}
                      <sup class="cell-diag-sup">{cell.cellDiagnosticCodes.join(',')}</sup>
                    {/if}
                  {/if}
                </td>
              {/each}
            </tr>
          {/if}
        {/each}

        {#if virtualSlice.bottomSpacerPx > 0}
          <tr class="syn-virtual-spacer" aria-hidden="true" style={`height:${virtualSlice.bottomSpacerPx}px;`}>
            <td colspan={totalColSpan}></td>
          </tr>
        {/if}
      </tbody>
    </table>
  {/if}
</div>

<style>
  .sticky-col.col-code {
    position: sticky;
    left: 0;
    z-index: 2;
    width: 78px;
    max-width: 86px;
    white-space: nowrap;
  }

  .sticky-col.col-sci {
    position: sticky;
    left: 78px;
    z-index: 2;
    max-width: 175px;
    overflow-wrap: anywhere;
  }

  tbody td.sticky-col.col-code,
  tbody td.sticky-col.col-sci {
    background: var(--vpro-surface);
  }

  thead th.sticky-col.col-code,
  thead th.sticky-col.col-sci {
    position: sticky;
    top: 0;
    z-index: 4;
    background: var(--vpro-navy);
    color: var(--vpro-surface);
  }

  .col-lf {
    max-width: 76px;
    white-space: nowrap;
  }

  .col-diag {
    max-width: 135px;
  }

  .syn-virtual-spacer td {
    padding: 0;
    border: 0;
    background: transparent;
  }

  .syn-data-row td {
    box-sizing: border-box;
    padding-top: 0.2rem;
    padding-bottom: 0.2rem;
    white-space: nowrap;
  }

  .syn-data-row td.col-sci {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  @media (max-width: 1200px) {
    .sticky-col.col-sci {
      max-width: 145px;
    }

    tbody td.sticky-col.col-sci {
      position: static;
    }

    thead th.sticky-col.col-sci {
      position: sticky;
      top: 0;
      left: auto;
      z-index: 3;
    }

    .col-lf {
      max-width: 68px;
    }

    .col-diag {
      max-width: 118px;
    }
  }
</style>
