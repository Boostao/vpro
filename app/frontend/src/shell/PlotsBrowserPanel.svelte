<script lang="ts">
  import { ChevronLeft, ChevronRight, RefreshCw } from '@lucide/svelte';
  import type { HierarchyNode, PlotPage } from '../../bindings/github.com/boostao/vpro/app';
  import type { PlotSummary } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
  import { projectState } from '../shared/state';

  let {
    view = 'plots',
    busy = false,
    error = '',
    page = null,
    allPlots = [],
    offset = 0,
    pageSize = 25,
    hierarchyNodes = [],
    selected = $bindable(null),
    editorBusy = false,
    transitionWorking = false,
    pendingTransition = null,
    onrefresh = () => {},
    onloadpage = () => {},
    onopenexplorer = () => {},
    onopenprofiling,
    onselectplot = () => {},
  }: {
    view?: string;
    busy?: boolean;
    error?: string;
    page?: PlotPage | null;
    allPlots?: PlotSummary[];
    offset?: number;
    pageSize?: number;
    hierarchyNodes?: HierarchyNode[];
    selected?: PlotSummary | null;
    editorBusy?: boolean;
    transitionWorking?: boolean;
    pendingTransition?: unknown;
    onrefresh?: () => void;
    onloadpage?: (nextOffset: number) => void;
    onopenexplorer?: () => void;
    onopenprofiling?: () => void;
    onselectplot?: (plot: PlotSummary) => void;
  } = $props();

  let plotFilter = $state('');
  let filterInputEl: HTMLInputElement | undefined = $state();

  const trimmedFilter = $derived(plotFilter.trim().toLowerCase());
  const displayedPlots = $derived.by(() => {
    if (!trimmedFilter) return page?.plots ?? [];
    const pool = allPlots.length > 0 ? allPlots : (page?.plots ?? []);
    return pool.filter((p) => {
      const hay =
        `${p.plotNumber ?? ''} ${p.fieldNumber ?? ''} ${p.plotRepresenting ?? ''} ${p.zone ?? ''} ${p.subZone ?? ''} ${p.siteSeries ?? ''}`.toLowerCase();
      return hay.includes(trimmedFilter);
    });
  });

  const activeHierarchyName = $derived($projectState?.activeHierarchy ?? 'None');
  const hasActiveHierarchy = $derived(Boolean(activeHierarchyName && activeHierarchyName !== 'None'));

  function handleWindowKeydown(event: KeyboardEvent) {
    if (view !== 'plots') return;
    if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 'f') {
      if (filterInputEl) {
        event.preventDefault();
        filterInputEl.focus();
        filterInputEl.select?.();
      }
    }
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} />

{#if view === 'hierarchy'}
  <div class="content-heading">
    <div>
      <div class="eyebrow">{$projectState?.hierarchyFile ?? 'HIERARCHY'}</div>
      <h1>Hierarchy</h1>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <button
        type="button"
        data-open-classification-explorer
        class="rounded border border-vpro-navy bg-white px-3 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-navy-tint"
        onclick={onopenexplorer}
      >
        Open SU &amp; Hierarchy Explorer
      </button>
      <button
        type="button"
        class="icon-button"
        title="Refresh hierarchy"
        aria-label="Refresh hierarchy"
        disabled={busy}
        onclick={onrefresh}
      >
        <RefreshCw size={18} strokeWidth={1.8} />
      </button>
    </div>
  </div>
  <div class="table-bar">
    <span>{hierarchyNodes.length} units</span><span>{activeHierarchyName}</span>
  </div>
  <div class="table-scroll">
    <table>
      <thead><tr><th>Unit</th><th>ID</th><th>Parent ID</th><th>Level</th></tr></thead>
      <tbody>
        {#each hierarchyNodes as node (node.id)}
          <tr>
            <td>{node.name ?? 'Unnamed'}</td><td>{node.id}</td><td>{node.parent ?? '—'}</td><td>{node.level ?? '—'}</td>
          </tr>
        {:else}
          <tr>
            <td colspan="4" class="empty-row" data-hierarchy-empty-state>
              {#if !hasActiveHierarchy}
                No hierarchy selected.
              {:else if busy}
                Loading hierarchy...
              {:else}
                No hierarchy units found in {activeHierarchyName}.
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{:else}
  <div class="content-heading">
    <div>
      <div class="eyebrow">{$projectState?.activeProject ?? 'PROJECT'}</div>
      <h1>Plots</h1>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      {#if onopenprofiling && $projectState?.contextId}
        <button
          type="button"
          data-plots-open-profiling
          class="rounded border border-vpro-navy bg-white px-3 py-1.5 text-xs font-semibold text-vpro-navy hover:bg-vpro-navy-tint disabled:opacity-50"
          disabled={busy || editorBusy || transitionWorking || pendingTransition !== null}
          onclick={onopenprofiling}
        >
          Plot Profiling
        </button>
      {/if}
      <button
        type="button"
        class="icon-button"
        title="Refresh projects and plots"
        aria-label="Refresh projects and plots"
        disabled={busy}
        onclick={onrefresh}
      >
        <RefreshCw size={18} strokeWidth={1.8} />
      </button>
    </div>
  </div>
  <div class="table-bar">
    <span>
      {trimmedFilter
        ? `${displayedPlots.length} matching of ${page?.total ?? allPlots.length} plots`
        : `${page?.total ?? 0} plots`}
    </span>
    <div class="flex flex-wrap items-center gap-2">
      <input
        bind:this={filterInputEl}
        type="search"
        class="plots-filter-input"
        data-plots-filter-input
        aria-label="Filter plots by number, BGC unit, or location"
        placeholder="Filter plots by number, BGC unit, or location (Ctrl+F)..."
        bind:value={plotFilter}
      />
      <span>{busy ? 'Loading...' : 'Project data'}</span>
    </div>
  </div>
  <div class="table-scroll">
    <table>
      <thead>
        <tr>
          <th>Plot number</th><th>Field number</th><th>Representing</th><th>Zone</th><th>Subzone</th><th>
            Site series
          </th>
        </tr>
      </thead>
      <tbody>
        {#each displayedPlots as plot (plot.plotNumber)}
          <tr class:selected={selected?.plotNumber === plot.plotNumber}>
            <td>
              <button
                type="button"
                class="plot-link tabular-nums"
                onclick={() => {
                  selected = plot;
                  onselectplot(plot);
                }}
              >
                {plot.plotNumber}
              </button>
            </td>
            <td class="tabular-nums">{plot.fieldNumber ?? '—'}</td><td>{plot.plotRepresenting ?? '—'}</td>
            <td>{plot.zone ?? '—'}</td><td>{plot.subZone ?? '—'}</td><td class="tabular-nums">
              {plot.siteSeries ?? '—'}
            </td>
          </tr>
        {:else}
          <tr>
            <td colspan="6" class="empty-row">
              {busy
                ? 'Loading plots...'
                : trimmedFilter
                  ? `No plots matched "${plotFilter.trim()}".`
                  : 'No plots in this project.'}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
  {#if !trimmedFilter}
    <div class="table-footer">
      <span class="tabular-nums">
        {page?.total ? `${offset + 1}–${Math.min(offset + pageSize, page.total)} of ${page.total}` : '0 of 0'}
      </span>
      <div class="page-controls">
        <button
          type="button"
          class="icon-button"
          title="Previous page"
          aria-label="Previous page"
          disabled={busy || offset === 0}
          onclick={() => onloadpage(Math.max(0, offset - pageSize))}
        >
          <ChevronLeft size={18} />
        </button>
        <button
          type="button"
          class="icon-button"
          title="Next page"
          aria-label="Next page"
          disabled={busy || offset + pageSize >= (page?.total ?? 0)}
          onclick={() => onloadpage(offset + pageSize)}
        >
          <ChevronRight size={18} />
        </button>
      </div>
    </div>
  {/if}
{/if}
