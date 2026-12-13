<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte';
  import {
    EnvironmentReportService,
    type HTMLReportResult,
    type SUsWithPlotsReport,
  } from '../../bindings/github.com/boostao/vpro/app';
  import { ReadRequests } from '../shared/readRequests';
  import { notifications } from '../shell/notificationService.svelte';
  import { formatCompactReportError, type QuickExportSummary } from './compactReport';
  import CompactReportShell from './CompactReportShell.svelte';
  import SUsWithPlotsResults from './parts/SUsWithPlotsResults.svelte';
  import {
    buildSUsWithPlotsRequest,
    exportSUsWithPlotsSpreadsheet,
    loadInitialSUsWithPlotsDraft,
    normalizeSUsWithPlotsReport,
    renderSUsWithPlotsHTMLReport,
    saveSUsWithPlotsDraft,
    type NormalizedSUsWithPlotsReport,
    type SUsWithPlotsDraft,
    type SUsWithPlotsScopeMode,
  } from './susWithPlots';

  interface Props {
    contextId: string;
    project: string;
    projectPath?: string;
    su?: string;
    suPath?: string;
    operationHeld?: boolean;
    initialReport?: SUsWithPlotsReport | null;
    onBusyChange?: (busy: boolean) => void;
    onOpenPlot?: (plotNumber: string) => void;
  }

  let {
    contextId,
    project,
    projectPath: _projectPath = '',
    su = 'None',
    suPath: _suPath = '',
    operationHeld = false,
    initialReport = null,
    onBusyChange,
    onOpenPlot,
  }: Props = $props();

  let draft = $state<SUsWithPlotsDraft>(loadInitialSUsWithPlotsDraft());
  let filterQuery = $state('');
  let loading = $state(false);
  let exporting = $state(false);
  let rendering = $state(false);
  let errorMessage = $state('');
  let report = $state.raw<NormalizedSUsWithPlotsReport | null>(
    untrack(() => normalizeSUsWithPlotsReport(initialReport))
  );
  let exportResult = $state.raw<QuickExportSummary | null>(null);
  let htmlReport = $state.raw<HTMLReportResult | null>(null);

  const reads = new ReadRequests();
  let generation = 0;
  const isBusy = $derived(loading || exporting || rendering || operationHeld);

  function reportBusy() {
    onBusyChange?.(loading || exporting || rendering);
  }

  function patchDraft(partial: Partial<SUsWithPlotsDraft>) {
    draft = { ...draft, ...partial };
  }

  function cancelBuild() {
    generation += 1;
    reads.cancelAll();
    loading = false;
    reportBusy();
  }

  async function buildReport() {
    if (!contextId || loading || exporting || rendering || operationHeld) return;
    cancelBuild();
    const requestGen = generation;
    const snap = $state.snapshot(draft);
    saveSUsWithPlotsDraft(snap);
    loading = true;
    errorMessage = '';
    reportBusy();
    try {
      const req = buildSUsWithPlotsRequest(snap);
      const raw = await reads.track(EnvironmentReportService.BuildSUsWithPlotsReport(contextId, req));
      if (requestGen !== generation) return;
      const normalized = normalizeSUsWithPlotsReport(raw);
      if (!normalized) {
        throw new Error('The report returned no Site Unit data.');
      }
      report = normalized;
    } catch (cause) {
      if (requestGen === generation) {
        errorMessage = formatCompactReportError(cause, 'Table of Site Units with Plots');
        notifications.error('Table of Site Units with Plots failed', errorMessage, {
          category: 'reports',
          source: 'Table of Site Units with Plots',
          contextTag: project || undefined,
        });
      }
    } finally {
      if (requestGen === generation) {
        loading = false;
        reportBusy();
      }
    }
  }

  async function handleExportSpreadsheet() {
    if (!contextId || isBusy) return;
    exporting = true;
    errorMessage = '';
    reportBusy();
    const snap = $state.snapshot(draft);
    saveSUsWithPlotsDraft(snap);
    try {
      const out = await exportSUsWithPlotsSpreadsheet(contextId, snap, project);
      exportResult = out.summary;
      errorMessage = out.error;
    } finally {
      exporting = false;
      reportBusy();
    }
  }

  async function handleDisplayReport() {
    if (!contextId || isBusy) return;
    rendering = true;
    errorMessage = '';
    reportBusy();
    const snap = $state.snapshot(draft);
    saveSUsWithPlotsDraft(snap);
    try {
      const out = await renderSUsWithPlotsHTMLReport(contextId, snap, project);
      htmlReport = out.report;
      errorMessage = out.error;
    } finally {
      rendering = false;
      reportBusy();
    }
  }

  onMount(() => {
    if (contextId && !operationHeld && !report) {
      void buildReport();
    }
  });

  onDestroy(() => {
    cancelBuild();
    onBusyChange?.(false);
  });
</script>

<section class="sus-with-plots-report" data-sus-with-plots-report aria-label="Table of Site Units with Plots">
  <CompactReportShell
    title="Table of Site Units with Plots"
    subtitle="Site Units with official BEC names, plot counts, and exact plot lists."
    {contextId}
    {project}
    {su}
    busy={loading || operationHeld}
    {exporting}
    {rendering}
    {exportResult}
    {htmlReport}
    {errorMessage}
    onExportSpreadsheet={handleExportSpreadsheet}
    onDisplayReport={handleDisplayReport}
    onCloseHtmlReport={() => (htmlReport = null)}
  >
    {#snippet headerExtra()}
      <button
        type="button"
        class="btn-secondary"
        data-sus-plots-build
        disabled={!contextId || isBusy}
        onclick={() => void buildReport()}
      >
        {loading ? 'Building Table...' : report ? 'Refresh Table' : 'Build Table'}
      </button>
      {#if loading}
        <button type="button" class="btn-secondary" data-sus-plots-cancel onclick={cancelBuild}>Cancel</button>
      {/if}
    {/snippet}

    {#snippet quickOptions()}
      <div class="sus-options-grid" data-sus-with-plots-options>
        <label class="field-wide">
          <span>Report Title</span>
          <input
            type="text"
            data-sus-plots-title
            value={draft.title}
            placeholder="Table of Site Units with Plots"
            disabled={isBusy}
            oninput={(e) => patchDraft({ title: e.currentTarget.value })}
          />
        </label>
        <label>
          <span>Scope</span>
          <select
            data-sus-plots-scope
            value={draft.scopeMode}
            disabled={isBusy}
            onchange={(e) => patchDraft({ scopeMode: e.currentTarget.value as SUsWithPlotsScopeMode })}
          >
            <option value="auto">Auto (Active SU or Zone+SubZone)</option>
            <option value="su">Active Site Unit Table</option>
            <option value="zone-subzone">Zone + SubZone / SiteSeries</option>
            <option value="all-plots">All Project Plots</option>
          </select>
        </label>
        <label>
          <span>Extra Exclusion Patterns</span>
          <input
            type="text"
            data-sus-plots-exclusions
            value={draft.exclusionPatternsText}
            placeholder="e.g. .test, *draft*"
            title="Comma-separated Site Unit suffixes or wildcards to exclude."
            disabled={isBusy}
            oninput={(e) => patchDraft({ exclusionPatternsText: e.currentTarget.value })}
          />
        </label>
      </div>
      <div class="sus-checks">
        <label class="check-item">
          <input
            type="checkbox"
            data-sus-plots-exclude-modifiers
            checked={draft.excludeModifiers}
            disabled={isBusy}
            onchange={(e) => patchDraft({ excludeModifiers: e.currentTarget.checked })}
          />
          <span>Exclude modifier units (.support, .poor, .nudum)</span>
        </label>
        <label class="check-item">
          <input
            type="checkbox"
            data-sus-plots-include-unassigned
            checked={draft.includeUnassigned}
            disabled={isBusy}
            onchange={(e) => patchDraft({ includeUnassigned: e.currentTarget.checked })}
          />
          <span>Include unassigned project plots</span>
        </label>
        <label class="check-item">
          <input
            type="checkbox"
            data-sus-plots-only-project
            checked={draft.onlyProjectPlots}
            disabled={isBusy}
            onchange={(e) => patchDraft({ onlyProjectPlots: e.currentTarget.checked })}
          />
          <span>Only plots in active project</span>
        </label>
      </div>
    {/snippet}

    {#snippet results()}
      {#if report}
        <SUsWithPlotsResults {report} {filterQuery} onFilterChange={(value) => (filterQuery = value)} {onOpenPlot} />
      {/if}
    {/snippet}
  </CompactReportShell>
</section>

<style>
  .sus-with-plots-report {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.85rem;
    padding: 1rem;
    background: var(--vpro-canvas);
    color: var(--vpro-ink);
    min-width: 0;
  }
  .btn-secondary {
    min-height: 2.35rem;
    padding: 0.42rem 0.75rem;
    border: 1px solid var(--vpro-navy);
    border-radius: 0.3rem;
    background: var(--vpro-surface);
    color: var(--vpro-navy);
    font-weight: 600;
    font-size: 0.82rem;
    cursor: pointer;
  }
  .btn-secondary:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
  .sus-options-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 230px), 1fr));
    gap: 0.6rem;
  }
  .sus-options-grid label {
    display: grid;
    gap: 0.22rem;
    font-size: 0.8rem;
    font-weight: 600;
    color: var(--vpro-ink);
    min-width: 0;
  }
  .field-wide {
    grid-column: span 2;
  }
  @media (max-width: 720px) {
    .field-wide {
      grid-column: span 1;
    }
  }
  .sus-options-grid input,
  .sus-options-grid select {
    box-sizing: border-box;
    width: 100%;
    min-width: 0;
    padding: 0.4rem 0.5rem;
    border: 1px solid var(--vpro-border-strong);
    border-radius: 0.25rem;
    background: var(--vpro-surface);
    color: var(--vpro-ink);
    font-size: 0.83rem;
  }
  .sus-checks {
    display: flex;
    flex-wrap: wrap;
    gap: 0.85rem;
    padding-top: 0.2rem;
  }
  .check-item {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.82rem;
    color: var(--vpro-ink);
  }
</style>
