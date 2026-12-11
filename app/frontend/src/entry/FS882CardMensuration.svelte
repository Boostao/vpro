<script lang="ts">
  import { onDestroy } from 'svelte';
  import { Database } from '@lucide/svelte';
  import { PlotEntryService } from '../../bindings/github.com/boostao/vpro/app';
  import type {
    FS882Header,
    PlotMensurationData,
    TreePlotRecord,
    TreeRowRecord,
  } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
  import { formatError } from '../shared/readRequests';
  import { notifications } from '../shell/notificationService.svelte';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import FS882MensurationHeaderSection from './FS882MensurationHeaderSection.svelte';
  import FS882MensurationTreesSection from './FS882MensurationTreesSection.svelte';
  import type { LibraryOption } from './libraryComboboxHelpers';
  import {
    newEmptyTreePlotRecord,
    newEmptyTreeRowRecord,
    nextTreeNumber,
    parseOptionalFloat,
    parseOptionalInt,
    sortTreePlots,
    sortTreeRows,
    treePlotKey,
    treeRowKey,
    validateTreePlotDraft,
    validateTreeRowDraft,
  } from './mensurationDraft';

  let {
    contextId,
    plotNumber,
    headerDraft = null,
    locked = false,
    treeSpeciesOptions = [],
    crownClassOptions = [],
    woodConditionOptions = [],
    lichenLoadingOptions = [],
    onDirtyChange,
    onBusyChange,
    onRegisterSave,
  }: {
    contextId: string;
    plotNumber: string;
    headerDraft?: Partial<FS882Header> | null;
    locked?: boolean;
    treeSpeciesOptions?: readonly LibraryOption[];
    crownClassOptions?: readonly LibraryOption[];
    woodConditionOptions?: readonly LibraryOption[];
    lichenLoadingOptions?: readonly LibraryOption[];
    onDirtyChange?: (dirty: boolean) => void;
    onBusyChange?: (busy: boolean) => void;
    onRegisterSave?: (handler: (() => Promise<void>) | null) => void;
  } = $props();

  let loading = $state(false);
  let saving = $state(false);
  let errorMsg = $state<string | null>(null);
  let data = $state.raw<PlotMensurationData | null>(null);
  let selectedHeaderKey = $state<string>('');
  let headerEdit = $state<TreePlotRecord | null>(null);
  let headerDirty = $state(false);
  let treeDrafts = $state<TreeRowRecord[]>([]);
  let dirtyTreeKeys = $state<Record<string, boolean>>({});
  let expandedPathology = $state<Record<string, boolean>>({});
  let loadGeneration = 0;

  const isReadOnly = $derived(IS_WEB_READONLY || locked || Boolean(data?.readOnly));
  const hasUnsavedChanges = $derived(!isReadOnly && (headerDirty || Object.values(dirtyTreeKeys).some(Boolean)));
  const isBusy = $derived(loading || saving);
  const sortedHeaders = $derived(sortTreePlots(data?.treePlots ?? []));
  const activeSubPlot = $derived(headerEdit?.subPlot ?? sortedHeaders[0]?.subPlot ?? 'A');
  const activeMeasurementId = $derived(headerEdit?.measurementId ?? sortedHeaders[0]?.measurementId ?? 1);

  $effect(() => {
    onDirtyChange?.(hasUnsavedChanges);
  });

  $effect(() => {
    onBusyChange?.(isBusy);
  });

  $effect(() => {
    onRegisterSave?.(saveAllDirty);
    return () => onRegisterSave?.(null);
  });

  onDestroy(() => {
    onDirtyChange?.(false);
    onBusyChange?.(false);
    onRegisterSave?.(null);
  });

  const visibleTrees = $derived.by(() => {
    if (!headerEdit) return treeDrafts;
    return treeDrafts.filter((row) => {
      const sameSub = row.subPlot == null || row.subPlot === '' || row.subPlot === headerEdit!.subPlot;
      const sameMeas = row.measurementId == null || row.measurementId === headerEdit!.measurementId;
      return sameSub && sameMeas;
    });
  });

  function hydrateFromPayload(payload: PlotMensurationData | null) {
    data = payload;
    const headers = sortTreePlots(payload?.treePlots ?? []);
    const existingSelection = headers.find((h) => treePlotKey(h) === selectedHeaderKey);
    const chosen = existingSelection ?? headers[0] ?? null;
    if (chosen) {
      selectedHeaderKey = treePlotKey(chosen);
      headerEdit = structuredClone($state.snapshot(chosen));
    } else if (payload?.hasTables && plotNumber.trim()) {
      const fresh = newEmptyTreePlotRecord(plotNumber.trim(), headerDraft, []);
      selectedHeaderKey = treePlotKey(fresh);
      headerEdit = fresh;
    } else {
      selectedHeaderKey = '';
      headerEdit = null;
    }
    headerDirty = false;
    treeDrafts = sortTreeRows(payload?.trees ?? []).map((r) => structuredClone($state.snapshot(r)));
    dirtyTreeKeys = {};
    expandedPathology = {};
  }

  async function loadMensuration(ctxId: string, plot: string) {
    const gen = ++loadGeneration;
    if (!ctxId || !plot.trim()) {
      loading = false;
      errorMsg = null;
      hydrateFromPayload(null);
      return;
    }
    if (typeof PlotEntryService?.GetPlotMensuration !== 'function') {
      loading = false;
      hydrateFromPayload({
        plotNumber: plot,
        hasTables: false,
        hasTreePlot: false,
        hasTrees: false,
        treePlots: [],
        trees: [],
        readOnly: isReadOnly,
      });
      return;
    }
    loading = true;
    errorMsg = null;
    try {
      const res = await PlotEntryService.GetPlotMensuration(ctxId, plot);
      if (gen !== loadGeneration) return;
      hydrateFromPayload(res);
    } catch (cause) {
      if (gen !== loadGeneration) return;
      errorMsg = `Could not load mensuration data: ${formatError(cause)}`;
    } finally {
      if (gen === loadGeneration) loading = false;
    }
  }

  $effect(() => {
    const ctx = contextId;
    const plot = plotNumber;
    void loadMensuration(ctx, plot);
  });

  async function initializeTables() {
    if (isReadOnly || saving || !contextId) return;
    saving = true;
    errorMsg = null;
    try {
      await PlotEntryService.EnsureMensurationTables(contextId);
      notifications.success('Mensuration tables initialized', 'Added Card 4 mensuration tables to this project.', {
        category: 'entry',
        source: 'FS882 Mensuration',
        contextTag: plotNumber ? `Plot ${plotNumber}` : undefined,
      });
      await loadMensuration(contextId, plotNumber);
    } catch (cause) {
      errorMsg = `Could not initialize mensuration tables: ${formatError(cause)}`;
    } finally {
      saving = false;
    }
  }

  function selectHeaderByKey(key: string) {
    const found = sortedHeaders.find((h) => treePlotKey(h) === key);
    if (!found) return;
    selectedHeaderKey = key;
    headerEdit = structuredClone($state.snapshot(found));
    headerDirty = false;
    errorMsg = null;
  }

  function startNewHeader() {
    if (isReadOnly || !plotNumber.trim()) return;
    const fresh = newEmptyTreePlotRecord(plotNumber.trim(), headerDraft, sortedHeaders);
    selectedHeaderKey = treePlotKey(fresh);
    headerEdit = fresh;
    headerDirty = true;
    errorMsg = null;
  }

  function patchHeader(patch: Partial<TreePlotRecord>) {
    if (!headerEdit) return;
    headerEdit = { ...headerEdit, ...patch };
    headerDirty = true;
  }

  async function saveHeader() {
    if (isReadOnly || saving || !headerEdit || !contextId) return;
    const snapshot = $state.snapshot(headerEdit);
    const errors = validateTreePlotDraft(snapshot);
    if (errors.length > 0) {
      errorMsg = errors[0];
      return;
    }
    saving = true;
    errorMsg = null;
    try {
      const saved = await PlotEntryService.SaveTreePlot(contextId, snapshot);
      if (saved) {
        selectedHeaderKey = treePlotKey(saved);
      }
      notifications.success(
        'Mensuration header saved',
        `Saved SubPlot ${snapshot.subPlot} (#${snapshot.measurementId}).`,
        {
          category: 'entry',
          source: 'FS882 Mensuration',
          contextTag: plotNumber ? `Plot ${plotNumber}` : undefined,
        }
      );
      await loadMensuration(contextId, plotNumber);
    } catch (cause) {
      errorMsg = `Could not save mensuration header: ${formatError(cause)}`;
    } finally {
      saving = false;
    }
  }

  async function deleteHeader() {
    if (isReadOnly || saving || !headerEdit || !contextId) return;
    const existsInDb = sortedHeaders.some(
      (h) => h.subPlot === headerEdit!.subPlot && h.measurementId === headerEdit!.measurementId
    );
    if (!existsInDb) {
      hydrateFromPayload(data);
      return;
    }
    saving = true;
    errorMsg = null;
    try {
      await PlotEntryService.DeleteTreePlot(contextId, plotNumber, headerEdit.subPlot, headerEdit.measurementId);
      notifications.success(
        'Mensuration header deleted',
        `Removed SubPlot ${headerEdit.subPlot} (#${headerEdit.measurementId}).`,
        {
          category: 'entry',
          source: 'FS882 Mensuration',
          contextTag: plotNumber ? `Plot ${plotNumber}` : undefined,
        }
      );
      selectedHeaderKey = '';
      await loadMensuration(contextId, plotNumber);
    } catch (cause) {
      errorMsg = `Could not delete mensuration header: ${formatError(cause)}`;
    } finally {
      saving = false;
    }
  }

  function addTreeRow() {
    if (isReadOnly || !plotNumber.trim()) return;
    const nextNum = nextTreeNumber(treeDrafts, activeSubPlot, activeMeasurementId);
    const fresh = newEmptyTreeRowRecord(plotNumber.trim(), activeSubPlot, activeMeasurementId, nextNum);
    const key = treeRowKey(fresh, treeDrafts.length);
    treeDrafts = [...treeDrafts, fresh];
    dirtyTreeKeys = { ...dirtyTreeKeys, [key]: true };
    errorMsg = null;
  }

  function updateTreeRow(indexInDrafts: number, patch: Partial<TreeRowRecord>) {
    const current = treeDrafts[indexInDrafts];
    if (!current) return;
    const updated = { ...current, ...patch };
    const nextList = treeDrafts.slice();
    nextList[indexInDrafts] = updated;
    treeDrafts = nextList;
    const key = treeRowKey(updated, indexInDrafts);
    dirtyTreeKeys = { ...dirtyTreeKeys, [key]: true };
  }

  async function saveTreeRow(indexInDrafts: number) {
    if (isReadOnly || saving || !contextId) return;
    const row = treeDrafts[indexInDrafts];
    if (!row) return;
    const snapshot = $state.snapshot(row);
    const errors = validateTreeRowDraft(snapshot);
    if (errors.length > 0) {
      errorMsg = errors[0];
      return;
    }
    saving = true;
    errorMsg = null;
    try {
      await PlotEntryService.SaveTreeRow(contextId, snapshot);
      notifications.success('Tree row saved', `Saved tree #${snapshot.treeNum ?? '—'} (${snapshot.treeSpp ?? '—'}).`, {
        category: 'entry',
        source: 'FS882 Mensuration',
        contextTag: plotNumber ? `Plot ${plotNumber}` : undefined,
      });
      await loadMensuration(contextId, plotNumber);
    } catch (cause) {
      errorMsg = `Could not save tree row: ${formatError(cause)}`;
    } finally {
      saving = false;
    }
  }

  async function deleteTreeRow(indexInDrafts: number) {
    if (isReadOnly || saving || !contextId) return;
    const row = treeDrafts[indexInDrafts];
    if (!row) return;
    if (!row.rowId) {
      const nextDrafts = treeDrafts.filter((_, i) => i !== indexInDrafts);
      const nextDirty: Record<string, boolean> = {};
      for (let i = 0; i < nextDrafts.length; i++) {
        const candidate = nextDrafts[i];
        const nextKey = treeRowKey(candidate, i);
        if (!candidate.rowId || dirtyTreeKeys[nextKey]) {
          nextDirty[nextKey] = true;
        }
      }
      treeDrafts = nextDrafts;
      dirtyTreeKeys = nextDirty;
      return;
    }
    saving = true;
    errorMsg = null;
    try {
      await PlotEntryService.DeleteTreeRow(
        contextId,
        plotNumber,
        row.subPlot ?? '',
        row.measurementId ?? 0,
        row.treeNum ?? 0
      );
      notifications.success('Tree row deleted', `Removed tree #${row.treeNum ?? '—'}.`, {
        category: 'entry',
        source: 'FS882 Mensuration',
        contextTag: plotNumber ? `Plot ${plotNumber}` : undefined,
      });
      await loadMensuration(contextId, plotNumber);
    } catch (cause) {
      errorMsg = `Could not delete tree row: ${formatError(cause)}`;
    } finally {
      saving = false;
    }
  }

  function updateHeaderNumber(key: 'baf' | 'dbhLimit' | 'plotSize', raw: string, label: string) {
    if (!headerEdit) return;
    const parsed = parseOptionalFloat(raw, label, true);
    if (parsed.error) {
      errorMsg = parsed.error;
      return;
    }
    errorMsg = null;
    headerEdit = { ...headerEdit, [key]: parsed.value };
    headerDirty = true;
  }

  function updateHeaderInt(key: 'measurementId' | 'standAge', raw: string, label: string) {
    if (!headerEdit) return;
    const parsed = parseOptionalInt(raw, label);
    if (parsed.error) {
      errorMsg = parsed.error;
      return;
    }
    if (key === 'measurementId' && parsed.value === null) {
      errorMsg = 'MeasurementID is required.';
      return;
    }
    errorMsg = null;
    headerEdit = {
      ...headerEdit,
      [key]: key === 'measurementId' ? (parsed.value ?? 1) : parsed.value,
    };
    headerDirty = true;
  }

  function setTreeNumeric(
    draftIdx: number,
    key:
      | 'treeNum'
      | 'countAge'
      | 'totalAge'
      | 'treeHealth'
      | 'conks'
      | 'blindConks'
      | 'scars'
      | 'forkOrCrook'
      | 'frostCrack'
      | 'mistletoe'
      | 'rottenBranch'
      | 'deadOrBrokenTop'
      | 'appearance'
      | 'crownCondition'
      | 'barkRetention'
      | 'woodCondition'
      | 'lichenLoading'
      | 'mossLoading',
    raw: string,
    label: string,
    byteField = false
  ) {
    const parsed = parseOptionalInt(raw, label, byteField ? { min: 0, max: 255 } : {});
    if (parsed.error) {
      errorMsg = parsed.error;
      return;
    }
    errorMsg = null;
    updateTreeRow(draftIdx, { [key]: parsed.value });
  }

  function setTreeFloat(
    draftIdx: number,
    key: 'dbh' | 'totalHtCalc' | 'countHt' | 'ht2LiveCrown' | 'si50',
    raw: string,
    label: string,
    single = true
  ) {
    const parsed = parseOptionalFloat(raw, label, single);
    if (parsed.error) {
      errorMsg = parsed.error;
      return;
    }
    errorMsg = null;
    updateTreeRow(draftIdx, { [key]: parsed.value });
  }

  function togglePathology(rKey: string) {
    expandedPathology = { ...expandedPathology, [rKey]: !expandedPathology[rKey] };
  }

  async function saveAllDirty() {
    if (isReadOnly || saving || !contextId || !plotNumber.trim()) return;
    if (headerDirty && headerEdit) {
      await saveHeader();
      if (errorMsg) return;
    }
    const dirtyIndices: number[] = [];
    for (let i = 0; i < treeDrafts.length; i++) {
      const key = treeRowKey(treeDrafts[i], i);
      if (dirtyTreeKeys[key]) dirtyIndices.push(i);
    }
    for (const idx of dirtyIndices) {
      const row = treeDrafts[idx];
      if (!row) continue;
      const snapshot = $state.snapshot(row);
      const errors = validateTreeRowDraft(snapshot);
      if (errors.length > 0) {
        errorMsg = errors[0];
        return;
      }
      saving = true;
      errorMsg = null;
      try {
        await PlotEntryService.SaveTreeRow(contextId, snapshot);
      } catch (cause) {
        errorMsg = `Could not save tree row: ${formatError(cause)}`;
        saving = false;
        return;
      } finally {
        saving = false;
      }
    }
    if (dirtyIndices.length > 0) {
      notifications.success(
        'Mensuration saved',
        `Saved ${dirtyIndices.length} tree row${dirtyIndices.length === 1 ? '' : 's'}.`,
        {
          category: 'entry',
          source: 'FS882 Mensuration',
          contextTag: plotNumber ? `Plot ${plotNumber}` : undefined,
        }
      );
      await loadMensuration(contextId, plotNumber);
    }
  }
</script>

<article
  class="classic-card"
  data-classic-card="mensuration"
  data-help-id="mensuration.tree_plot"
  aria-label="FS882 Card 4 — Mensuration"
>
  <header class="classic-card-masthead">
    <div>
      <div class="classic-card-kicker">B.C. Ministry of Forests · LMH25 Field Card</div>
      <div class="classic-card-title">CARD 4 — MENSURATION (FS882)</div>
    </div>
    <div class="classic-card-badges">
      {#if data?.hasTables}
        <span class="classic-card-stamp">{sortedHeaders.length} SUBPLOT(S) · {treeDrafts.length} TREE(S)</span>
      {/if}
      <span class="classic-card-stamp">PLOT: {plotNumber || '(New)'}</span>
    </div>
  </header>

  {#if errorMsg}
    <div
      role="alert"
      class="mb-2 px-2.5 py-1.5 rounded bg-red-50 border border-red-200 text-red-800 text-xs flex items-center justify-between gap-2"
    >
      <span>{errorMsg}</span>
      <button type="button" class="classic-mini-btn" onclick={() => (errorMsg = null)}>Dismiss</button>
    </div>
  {/if}

  {#if !plotNumber.trim()}
    <div
      class="p-4 text-center text-xs text-vpro-ink-secondary border border-dashed border-vpro-border rounded bg-white/60"
    >
      Save the new plot on Card 1 before recording Card 4 mensuration measurements.
    </div>
  {:else if loading && !data}
    <p role="status" class="p-3 text-xs text-vpro-ink-secondary" data-mensuration-loading>
      Loading mensuration records for plot {plotNumber}...
    </p>
  {:else if !data?.hasTables}
    <div class="p-4 text-center border border-vpro-border rounded bg-white/75 space-y-2" data-mensuration-empty-tables>
      {#if isReadOnly}
        <p class="text-xs font-medium text-vpro-ink-secondary" data-mensuration-no-tables>
          No mensuration tables in this project.
        </p>
      {:else}
        <p class="text-xs text-vpro-ink-secondary">
          This project does not yet include Card 4 mensuration tables for tree plot headers and tree measurements.
        </p>
        <button
          type="button"
          class="classic-mini-btn classic-mini-btn-primary"
          data-mensuration-init-btn
          disabled={saving}
          onclick={() => void initializeTables()}
        >
          <Database size={12} aria-hidden="true" />
          {saving ? 'Initializing...' : 'Initialize Mensuration Tables'}
        </button>
      {/if}
    </div>
  {:else}
    <FS882MensurationHeaderSection
      {sortedHeaders}
      {selectedHeaderKey}
      {headerEdit}
      {headerDirty}
      {isReadOnly}
      {saving}
      onSelectHeader={selectHeaderByKey}
      onStartNewHeader={startNewHeader}
      onSaveHeader={() => void saveHeader()}
      onDeleteHeader={() => void deleteHeader()}
      onPatchHeader={patchHeader}
      onUpdateHeaderNumber={updateHeaderNumber}
      onUpdateHeaderInt={updateHeaderInt}
    />

    <FS882MensurationTreesSection
      {visibleTrees}
      {treeDrafts}
      {dirtyTreeKeys}
      {expandedPathology}
      {isReadOnly}
      {saving}
      {treeSpeciesOptions}
      {crownClassOptions}
      {woodConditionOptions}
      {lichenLoadingOptions}
      onAddTreeRow={addTreeRow}
      onUpdateTreeRow={updateTreeRow}
      onSetTreeNumeric={setTreeNumeric}
      onSetTreeFloat={setTreeFloat}
      onTogglePathology={togglePathology}
      onSaveTreeRow={(idx) => void saveTreeRow(idx)}
      onDeleteTreeRow={(idx) => void deleteTreeRow(idx)}
    />
  {/if}
</article>
