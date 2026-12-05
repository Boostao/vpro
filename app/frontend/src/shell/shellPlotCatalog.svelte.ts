import { ContextService, DatasheetService, type PlotPage } from '../../bindings/github.com/boostao/vpro/app';
import type { PlotSummary } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import { invalidatePlotBundle } from '../entry/entryReferenceCache';
import { onContextDisposed } from '../shared/contextSessionRegistry';
import { ReadRequests } from '../shared/readRequests';
import { projectState } from '../shared/state';
import {
  extractDatasheetPlotSummaries,
  mergeAvailablePlots,
  runCopyPlotToNewNumber,
  runRemovePlotFromProject,
  runScopedPlotCatalogRefresh,
  type CreatedSiviPlotEntry,
} from './shellPlotOps';
import type { ShellControllerBridge, ShellStatePatch } from './shellUiTypes';

export function createShellPlotCatalog(
  bridge: ShellControllerBridge,
  hooks: {
    isCommandPaletteOpen: () => boolean;
    clearDiagnosticsDraft: () => void;
  }
) {
  let catalogPlotRequest = 0;
  let paletteSearchRequest = 0;
  let scopedCatalogKey = '';
  let scopedPlotCatalogRows = $state<PlotSummary[]>([]);
  let dynamicPalettePlotRows = $state<PlotSummary[]>([]);
  let createdSiviPlots = $state<CreatedSiviPlotEntry[]>([]);
  const catalogPlotReads = new ReadRequests();
  const paletteSearchReads = new ReadRequests();

  const loadedPlotRows = $derived.by<PlotSummary[]>(() => {
    const pg = bridge.read().page;
    return (
      (pg as (PlotPage & { rows?: PlotSummary[] }) | null)?.plots ?? (pg as { rows?: PlotSummary[] } | null)?.rows ?? []
    );
  });

  const allAvailablePlots = $derived(
    mergeAvailablePlots(bridge.read().profileNavigation, scopedPlotCatalogRows, loadedPlotRows, dynamicPalettePlotRows)
  );

  const canUndoSelectedPlot = $derived.by(() => {
    const sel = bridge.read().selected?.plotNumber;
    return Boolean(sel && createdSiviPlots.some((e) => e.plotNumber === sel && e.canUndo));
  });

  const canUndoEditorPlot = $derived.by(() => {
    const ed = bridge.read().editorPlotNumber;
    return Boolean(ed && createdSiviPlots.some((e) => e.plotNumber === ed && e.canUndo));
  });

  async function refreshScopedPlotCatalog(expectedContextId: string, currentPage: PlotPage | null, force = false) {
    const snap = bridge.read();
    await runScopedPlotCatalogRefresh({
      expectedContextId,
      currentPage,
      offset: snap.offset,
      force,
      scopedCatalogKey,
      hasCatalogRows: scopedPlotCatalogRows.length > 0,
      profileNavigation: snap.profileNavigation,
      getState: () => bridge.read().state,
      nextRequestId: () => ++catalogPlotRequest,
      isCurrentRequest: (reqId) => reqId === catalogPlotRequest,
      catalogPlotReads,
      contextService: ContextService,
      onCreatedSiviPlots: (rows) => {
        createdSiviPlots = rows;
      },
      onCatalogResolved: (rows, key) => {
        scopedPlotCatalogRows = rows;
        scopedCatalogKey = key;
      },
    });
  }

  $effect(() => {
    const snap = bridge.read();
    const ctxId = snap.state?.contextId ?? '';
    void snap.profileNavigation;
    if (!ctxId || !snap.page || snap.operationBusy) return;
    void refreshScopedPlotCatalog(ctxId, snap.page);
  });

  $effect(() => {
    if (!hooks.isCommandPaletteOpen() || typeof document === 'undefined') {
      paletteSearchRequest++;
      paletteSearchReads.cancelAll();
      dynamicPalettePlotRows = [];
      return;
    }
    const snap = bridge.read();
    const ctxId = snap.state?.contextId ?? '';
    if (!ctxId || snap.profileNavigation || (snap.page?.total ?? 0) <= scopedPlotCatalogRows.length) return;
    let debounceTimer: ReturnType<typeof setTimeout> | null = null;
    const handleInput = (ev: Event) => {
      const target = ev.target as HTMLInputElement | null;
      if (!target?.matches?.('[data-command-palette-input]')) return;
      if (debounceTimer) clearTimeout(debounceTimer);
      debounceTimer = setTimeout(() => {
        const cleaned = target.value
          .trim()
          .replace(/^plot\s+/i, '')
          .trim();
        const reqId = ++paletteSearchRequest;
        paletteSearchReads.cancelAll();
        if (!cleaned) {
          dynamicPalettePlotRows = [];
          return;
        }
        void paletteSearchReads
          .track(
            DatasheetService.GetDatasheetPage(ctxId, {
              tableKey: 'Env',
              offset: 0,
              limit: 50,
              sort: null,
              filters: null,
              globalSearch: cleaned,
              scopeToActiveSU: (bridge.read().state?.activeSU ?? 'None') !== 'None',
            })
          )
          .then((dsPage) => {
            if (reqId === paletteSearchRequest && bridge.read().state?.contextId === ctxId) {
              dynamicPalettePlotRows = extractDatasheetPlotSummaries(dsPage);
            }
          })
          .catch(() => {});
      }, 120);
    };
    document.addEventListener('input', handleInput, true);
    return () => {
      if (debounceTimer) clearTimeout(debounceTimer);
      document.removeEventListener('input', handleInput, true);
    };
  });

  function cancelCatalogReads() {
    catalogPlotRequest++;
    paletteSearchRequest++;
    catalogPlotReads.cancelAll();
    paletteSearchReads.cancelAll();
  }

  function clearCatalogCaches() {
    scopedCatalogKey = '';
    scopedPlotCatalogRows = [];
    dynamicPalettePlotRows = [];
    createdSiviPlots = [];
    hooks.clearDiagnosticsDraft();
  }

  async function refreshCatalogAfterWrite() {
    scopedCatalogKey = '';
    await bridge.reloadCurrentOffsetPlots();
    const snap = bridge.read();
    if (snap.state?.contextId) await refreshScopedPlotCatalog(snap.state.contextId, snap.page, true);
  }

  async function copyPlotToNewNumber(sourcePlot: string, rawTargetPlot: string) {
    const snap = bridge.read();
    await runCopyPlotToNewNumber({
      sourcePlot,
      rawTargetPlot,
      isBusy: snap.operationBusy,
      hasUnsavedEdits: Boolean((snap.closeState?.unsaved ?? false) || snap.workbenchDirty),
      contextId: snap.state?.contextId,
      allAvailablePlots,
      contextService: ContextService,
      reloadAndSelect: async (targetPlot, fallbackSummary) => {
        if (snap.state?.contextId) invalidatePlotBundle(snap.state.contextId);
        await refreshCatalogAfterWrite();
        const selected = allAvailablePlots.find((p) => p.plotNumber === targetPlot) ?? fallbackSummary;
        bridge.patch(
          bridge.read().view === 'fs882'
            ? { selected, editorPlotNumber: targetPlot, hasEditorPlotNumber: true }
            : { selected }
        );
      },
    });
  }

  async function removePlotFromProject(sourcePlot: string, rawCleanProjectName: string) {
    const snap = bridge.read();
    await runRemovePlotFromProject({
      sourcePlot,
      rawCleanProjectName,
      isBusy: snap.operationBusy,
      hasUnsavedEdits: Boolean((snap.closeState?.unsaved ?? false) || snap.workbenchDirty),
      contextId: snap.state?.contextId,
      createdSiviPlots,
      allAvailablePlots,
      contextService: ContextService,
      datasheetService: DatasheetService,
      onUndoneSivi: async (removed) => {
        if (snap.state?.contextId) invalidatePlotBundle(snap.state.contextId);
        const cur = bridge.read();
        const patch: ShellStatePatch = {};
        if (cur.selected?.plotNumber === removed) patch.selected = null;
        if (cur.editorPlotNumber === removed) {
          patch.editorPlotNumber = undefined;
          patch.hasEditorPlotNumber = true;
          if (cur.view === 'fs882') patch.view = 'plots';
        }
        bridge.patch(patch);
        await refreshCatalogAfterWrite();
      },
      onSplinterSwitched: async (result) => {
        const prevCtx = bridge.read().state?.contextId;
        if (prevCtx) invalidatePlotBundle(prevCtx);
        if (result?.state && prevCtx && result.state.contextId !== prevCtx) onContextDisposed(prevCtx);
        clearCatalogCaches();
        if (result?.state) projectState.set(result.state);
        bridge.patch({ selected: null, editorPlotNumber: undefined, hasEditorPlotNumber: true, view: 'plots' });
        await bridge.reloadCurrentOffsetPlots();
      },
    });
  }

  return {
    get allAvailablePlots() {
      return allAvailablePlots;
    },
    get canUndoSelectedPlot() {
      return canUndoSelectedPlot;
    },
    get canUndoEditorPlot() {
      return canUndoEditorPlot;
    },
    cancelCatalogReads,
    clearCatalogCaches,
    refreshCatalogAfterWrite,
    copyPlotToNewNumber,
    removePlotFromProject,
  };
}
