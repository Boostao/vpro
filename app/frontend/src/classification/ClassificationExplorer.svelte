<script lang="ts">
  import { onDestroy, onMount, tick, untrack } from 'svelte';
  import { ReadRequests, formatError } from '../shared/readRequests';
  import { computeVirtualWindow } from '../datasheet/universalDatasheetGrid';
  import SiteUnitExclusionFilter from './SiteUnitExclusionFilter.svelte';
  import ClassificationExplorerHeader from './ClassificationExplorerHeader.svelte';
  import ClassificationExplorerDualPane from './ClassificationExplorerDualPane.svelte';
  import {
    defaultClassificationBackendPort,
    flattenVisibleHierarchyTree,
    flattenVisibleSUTree,
    isValidHierarchyNodeId,
    UNASSIGNED_BUCKET_ID,
    validateFlatHierarchyRows,
    validateNewSiteUnitCode,
    type ClassificationBackendPort,
    type ClassificationDialogKind,
    type EditLockState,
    type ExplorerMode,
    type FlatHierarchyRow,
    type HierarchyExplorerView,
    type HierarchyInfo,
    type PlotInspectorSummary,
    type SUPlotTree,
  } from './classificationExplorer';

  interface Props {
    contextId: string;
    project?: string;
    su?: string;
    hierarchy?: string;
    availableHierarchies?: HierarchyInfo[];
    initialMode?: ExplorerMode;
    operationHeld?: boolean;
    port?: ClassificationBackendPort;
    onBusyChange?: (busy: boolean) => void;
    onDirtyChange?: (dirty: boolean) => void;
    onContextChanged?: (nextContextId: string, newState: unknown) => void;
    onOpenPlot?: (plotNumber: string) => void;
    onRequestSUSync?: (direction: 'su_to_env' | 'env_to_su') => void;
  }

  let {
    contextId,
    project = '',
    su = 'None',
    hierarchy = 'None',
    availableHierarchies = [],
    initialMode = 'su_tree',
    operationHeld = false,
    port = defaultClassificationBackendPort,
    onBusyChange,
    onDirtyChange,
    onContextChanged,
    onOpenPlot,
    onRequestSUSync,
  }: Props = $props();

  const IS_WEB_READONLY = typeof __VPRO_WEB_READONLY__ !== 'undefined' && __VPRO_WEB_READONLY__ === true;
  const reads = new ReadRequests();
  const TREE_ROW_HEIGHT = 34;

  let mode = $state<ExplorerMode>(untrack(() => initialMode));
  let effectiveContextId = $state(untrack(() => contextId));
  let prevPropContextId = untrack(() => contextId);

  $effect(() => {
    if (contextId && contextId !== prevPropContextId) {
      prevPropContextId = contextId;
      if (contextId !== effectiveContextId) {
        effectiveContextId = contextId;
        stagedSiteUnits = [];
        lastHistoryId = 0;
        lastHierarchyHistoryId = 0;
        void reloadActivePane();
      }
    }
  });

  // Left pane SU Tree state
  let suTree = $state.raw<SUPlotTree | null>(null);
  let suFilterText = $state('');
  let expandedSUIds = $state<string[]>([UNASSIGNED_BUCKET_ID]);
  let stagedSiteUnits = $state<string[]>([]);
  let selectedPlots = $state<string[]>([]);
  let lastClickedPlot = $state('');
  let lastHistoryId = $state(0);
  let lastHierarchyHistoryId = $state(0);
  let editLock = $state.raw<EditLockState | null>(null);

  // Virtualized scroll state for tree pane
  let treeScrollTop = $state(0);
  let treeViewportHeight = $state(480);
  let explorerEl = $state<HTMLElement | null>(null);

  // Right pane Plot Inspector & Exclusion filter state
  let inspectedPlot = $state.raw<PlotInspectorSummary | null>(null);
  let exclusionBusy = $state(false);

  // Create SU & modal dialogs
  let activeDialog = $state<ClassificationDialogKind>('none');
  let newSUName = $state('');
  let newSUDestination = $state<'project' | 'new_file'>('project');
  let newSUFilePath = $state('');
  let populateAllPlots = $state(true);
  let seedFromUserSU = $state(false);

  // Hierarchy explorer & inspector state
  let hierarchyView = $state.raw<HierarchyExplorerView | null>(null);
  let expandedHierarchyIds = $state<number[]>([]);
  let selectedHierarchyNodeId = $state<number | null>(null);
  let renameDraft = $state('');
  let reparentTargetId = $state<string>('');

  // Wide Flat Phytosociological Rank Editor & Flat SU Table state
  let flatDraftRows = $state<FlatHierarchyRow[]>([]);
  let flatDirty = $state(false);
  let flatSuDirty = $state(false);

  let busy = $state(false);
  let mutating = $state(false);
  let errorMessage = $state('');
  let statusBanner = $state('');

  let generation = 0;

  const flatSUItems = $derived(flattenVisibleSUTree(suTree, new Set(expandedSUIds), stagedSiteUnits));
  const suVirtualSlice = $derived(
    computeVirtualWindow(treeScrollTop, treeViewportHeight, TREE_ROW_HEIGHT, flatSUItems.length, 8)
  );
  const visibleSUItems = $derived(flatSUItems.slice(suVirtualSlice.startIndex, suVirtualSlice.endIndex));

  const flatHierarchyItems = $derived(
    flattenVisibleHierarchyTree(hierarchyView?.roots ?? [], new Set(expandedHierarchyIds))
  );
  const hierVirtualSlice = $derived(
    computeVirtualWindow(treeScrollTop, treeViewportHeight, TREE_ROW_HEIGHT, flatHierarchyItems.length, 8)
  );
  const visibleHierarchyItems = $derived(
    flatHierarchyItems.slice(hierVirtualSlice.startIndex, hierVirtualSlice.endIndex)
  );

  const flatValidationError = $derived(flatDirty ? validateFlatHierarchyRows(flatDraftRows) : '');
  const selectedHierarchyNode = $derived(
    isValidHierarchyNodeId(selectedHierarchyNodeId)
      ? (hierarchyView?.flatNodes.find((n) => n.id === selectedHierarchyNodeId) ?? null)
      : null
  );
  const editLocked = $derived(IS_WEB_READONLY || Boolean(editLock?.locked));
  const editLockReason = $derived(editLock?.locked ? editLock.reason : '');

  $effect(() => {
    const anyDirty = flatDirty || flatSuDirty;
    onBusyChange?.(busy || mutating || anyDirty || !!flatValidationError || exclusionBusy);
    onDirtyChange?.(!busy && !mutating && anyDirty);
  });

  function formatExplorerError(cause: unknown): string {
    return formatError(cause)
      .replace(/(?:RuntimeError|Error):\s*/gi, '')
      .trim();
  }

  async function refreshEditLock() {
    if (IS_WEB_READONLY || !effectiveContextId || typeof port.getEditLockStatus !== 'function') {
      editLock = null;
      return;
    }
    const owner = effectiveContextId;
    try {
      const next = await port.getEditLockStatus(owner);
      if (owner === effectiveContextId) editLock = next ?? null;
    } catch {
      if (owner === effectiveContextId) editLock = null;
    }
  }

  async function reloadActivePane() {
    if (!effectiveContextId) return;
    void refreshEditLock();
    if (mode === 'su_tree' || mode === 'su_flat') {
      await loadSUTreeAndPicker();
    } else {
      await loadHierarchy();
    }
  }

  async function loadSUTreeAndPicker() {
    if (!effectiveContextId) return;
    generation++;
    const reqGen = generation;
    reads.cancelAll();
    busy = true;
    errorMessage = '';
    try {
      const effectiveFilter = mode === 'su_flat' ? '' : suFilterText;
      const tree = await reads.track(port.getSUPlotTree(effectiveContextId, effectiveFilter));
      if (reqGen !== generation) return;
      suTree = tree;
      const persistedLower = new Set(tree.units.map((u) => u.siteUnit.toLowerCase()));
      stagedSiteUnits = stagedSiteUnits.filter((u) => !persistedLower.has(u.toLowerCase()));
      if (expandedSUIds.length <= 1 && tree.units.length > 0) {
        expandedSUIds = [UNASSIGNED_BUCKET_ID, ...tree.units.slice(0, 5).map((u) => `unit::${u.siteUnit}`)];
      }
    } catch (err) {
      if (reqGen === generation) errorMessage = formatExplorerError(err);
    } finally {
      if (reqGen === generation) busy = false;
    }
  }

  async function inspectPlot(plotNumber: string) {
    if (!effectiveContextId || !plotNumber) return;
    try {
      inspectedPlot = await reads.track(port.getPlotInspectorSummary(effectiveContextId, plotNumber));
    } catch (err) {
      errorMessage = `Plot inspector failed: ${formatExplorerError(err)}`;
    }
  }

  async function loadHierarchy() {
    if (!effectiveContextId) return;
    generation++;
    const reqGen = generation;
    reads.cancelAll();
    busy = true;
    errorMessage = '';
    try {
      const view = await reads.track(port.getHierarchyExplorer(effectiveContextId));
      if (reqGen !== generation) return;
      hierarchyView = view;
      if (expandedHierarchyIds.length === 0 && view.flatNodes.length > 0) {
        expandedHierarchyIds = view.flatNodes.filter((n) => n.depth <= 2).map((n) => n.id);
      }
      if (isValidHierarchyNodeId(selectedHierarchyNodeId)) {
        const refreshed = view.flatNodes.find((n) => n.id === selectedHierarchyNodeId) ?? null;
        if (refreshed) {
          renameDraft = refreshed.name;
          reparentTargetId = refreshed.parent === null ? '' : String(refreshed.parent);
        } else {
          selectedHierarchyNodeId = null;
          renameDraft = '';
          reparentTargetId = '';
        }
      }
      flatDraftRows = (view.flatRankRows ?? []).map((r) => ({ ...r }));
      flatDirty = false;
    } catch (err) {
      if (reqGen === generation) errorMessage = formatExplorerError(err);
    } finally {
      if (reqGen === generation) busy = false;
    }
  }

  function toggleSUExpand(folderId: string) {
    expandedSUIds = expandedSUIds.includes(folderId)
      ? expandedSUIds.filter((id) => id !== folderId)
      : [...expandedSUIds, folderId];
  }

  function handlePlotClick(plotNumber: string, event: MouseEvent | KeyboardEvent) {
    if (event.ctrlKey || event.metaKey) {
      selectedPlots = selectedPlots.includes(plotNumber)
        ? selectedPlots.filter((p) => p !== plotNumber)
        : [...selectedPlots, plotNumber];
    } else if (event.shiftKey && lastClickedPlot) {
      const leafPlots = flatSUItems.filter((i) => i.kind === 'plot_leaf' && i.plot).map((i) => i.plot!.plotNumber);
      const a = leafPlots.indexOf(lastClickedPlot);
      const b = leafPlots.indexOf(plotNumber);
      if (a >= 0 && b >= 0) {
        const [lo, hi] = a < b ? [a, b] : [b, a];
        selectedPlots = Array.from(new Set([...selectedPlots, ...leafPlots.slice(lo, hi + 1)]));
      } else {
        selectedPlots = [plotNumber];
      }
    } else {
      selectedPlots = [plotNumber];
    }
    lastClickedPlot = plotNumber;
    void inspectPlot(plotNumber);
  }

  async function assignPlots(plotsToMove: string[], targetUnit: string | null) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (plotsToMove.length === 0 || mutating) return;
    mutating = true;
    errorMessage = '';
    try {
      const res = await port.assignPlotsToSiteUnit(effectiveContextId, {
        plotNumbers: $state.snapshot(plotsToMove),
        targetSiteUnit: targetUnit,
        removeFromSuWhenUnassigned: false,
      });
      lastHistoryId = res.historyId;
      if (res.changedPlots === 0) {
        statusBanner = targetUnit
          ? `0 plot(s) changed in ${res.tableName} (plots are already assigned to ${targetUnit}, or the active Site Unit table is read-only/master).`
          : `0 plot(s) changed in ${res.tableName} (plots are already unassigned, or the active Site Unit table is read-only/master).`;
      } else {
        statusBanner = targetUnit
          ? `Assigned ${res.changedPlots} plot(s) to ${targetUnit}.`
          : `Moved ${res.changedPlots} plot(s) to Unassigned.`;
      }
      await loadSUTreeAndPicker();
      if (inspectedPlot && plotsToMove.includes(inspectedPlot.plotNumber)) {
        await inspectPlot(inspectedPlot.plotNumber);
      }
    } catch (err) {
      errorMessage = `Plot assignment failed: ${formatExplorerError(err)}`;
    } finally {
      mutating = false;
    }
  }

  async function undoLastAssignment() {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (mutating) return;
    mutating = true;
    errorMessage = '';
    try {
      const res = await port.undoSUAssignment(effectiveContextId, lastHistoryId);
      lastHistoryId = 0;
      statusBanner = `Reverted ${res.changedPlots} plot assignment(s).`;
      await loadSUTreeAndPicker();
    } catch (err) {
      errorMessage = `Undo failed: ${formatExplorerError(err)}`;
    } finally {
      mutating = false;
    }
  }

  function handlePlotDragStart(event: DragEvent, plotNumber: string) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    const batch = selectedPlots.includes(plotNumber) ? selectedPlots : [plotNumber];
    selectedPlots = batch;
    event.dataTransfer?.setData('application/x-vpro-plots', JSON.stringify(batch));
    event.dataTransfer?.setData('text/plain', batch.join(','));
  }

  function handleBucketDrop(event: DragEvent, targetUnit: string | null) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    event.preventDefault();
    const raw = event.dataTransfer?.getData('application/x-vpro-plots');
    let batch: string[] = [];
    if (raw) {
      try {
        batch = JSON.parse(raw);
      } catch {
        batch = [];
      }
    }
    if (batch.length === 0) batch = selectedPlots;
    if (batch.length > 0) void assignPlots(batch, targetUnit);
  }

  function handleAddSiteUnit(rawCode: string, assignSelected: boolean, overridePlots?: string[]) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    const validationErr = validateNewSiteUnitCode(rawCode);
    if (validationErr) {
      errorMessage = validationErr;
      return;
    }
    const code = rawCode.trim();
    errorMessage = '';
    const folderId = `unit::${code}`;
    if (!expandedSUIds.includes(folderId)) {
      expandedSUIds = [...expandedSUIds, folderId];
    }
    const plotsToAssign = overridePlots ?? selectedPlots;
    if (assignSelected && plotsToAssign.length > 0) {
      void assignPlots(plotsToAssign, code);
      return;
    }
    const existsInTree = (suTree?.units ?? []).some((u) => u.siteUnit.toLowerCase() === code.toLowerCase());
    const existsInStaged = stagedSiteUnits.some((u) => u.toLowerCase() === code.toLowerCase());
    if (!existsInTree && !existsInStaged) {
      stagedSiteUnits = [...stagedSiteUnits, code];
    }
    statusBanner = `Added Site Unit "${code}". Drag plots onto it or select plots and click Move Here.`;
  }

  function handleRenameSiteUnit(oldUnitCode: string, rawNewCode: string) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    const validationErr = validateNewSiteUnitCode(rawNewCode);
    if (validationErr) {
      errorMessage = validationErr;
      return;
    }
    const newCode = rawNewCode.trim();
    if (newCode === oldUnitCode) return;
    errorMessage = '';
    const bucket = suTree?.units.find((u) => u.siteUnit === oldUnitCode);
    if (bucket && bucket.plots.length > 0) {
      const folderId = `unit::${newCode}`;
      if (!expandedSUIds.includes(folderId)) {
        expandedSUIds = [...expandedSUIds, folderId];
      }
      void assignPlots(
        bucket.plots.map((p) => p.plotNumber),
        newCode
      );
      return;
    }
    if (stagedSiteUnits.some((u) => u === oldUnitCode)) {
      stagedSiteUnits = stagedSiteUnits.map((u) => (u === oldUnitCode ? newCode : u));
      statusBanner = `Renamed Site Unit "${oldUnitCode}" to "${newCode}".`;
    }
  }

  function handleUnassignSiteUnit(unitCode: string) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    const bucket = suTree?.units.find((u) => u.siteUnit === unitCode);
    if (bucket && bucket.plots.length > 0) {
      void assignPlots(
        bucket.plots.map((p) => p.plotNumber),
        null
      );
      return;
    }
    if (stagedSiteUnits.some((u) => u === unitCode)) {
      stagedSiteUnits = stagedSiteUnits.filter((u) => u !== unitCode);
      statusBanner = `Removed empty Site Unit "${unitCode}".`;
    }
  }

  function handleSelectUnitPlots(unitCode: string) {
    const bucket = suTree?.units.find((u) => u.siteUnit === unitCode);
    if (!bucket || bucket.plots.length === 0) return;
    const plots = bucket.plots.map((p) => p.plotNumber);
    selectedPlots = plots;
    lastClickedPlot = plots[0];
    const folderId = `unit::${unitCode}`;
    if (!expandedSUIds.includes(folderId)) {
      expandedSUIds = [...expandedSUIds, folderId];
    }
    void inspectPlot(plots[0]);
  }

  function toggleHierarchyExpand(nodeId: number) {
    expandedHierarchyIds = expandedHierarchyIds.includes(nodeId)
      ? expandedHierarchyIds.filter((id) => id !== nodeId)
      : [...expandedHierarchyIds, nodeId];
  }

  async function submitCreateSU() {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (!newSUName.trim() || mutating) return;
    if (newSUDestination === 'new_file' && !newSUFilePath.trim()) {
      errorMessage = 'Enter or browse an external .db file path for the new SU table.';
      return;
    }
    mutating = true;
    errorMessage = '';
    try {
      const res = await port.createSUTable(effectiveContextId, {
        name: newSUName.trim(),
        destination: newSUDestination,
        filePath: newSUDestination === 'new_file' ? newSUFilePath.trim() : '',
        populateAllProjectPlots: populateAllPlots,
        seedFromUserSiteUnit: seedFromUserSU,
        activate: true,
      });
      if (res.activated) {
        effectiveContextId = res.contextId;
        onContextChanged?.(res.contextId, res.newState);
      }
      activeDialog = 'none';
      newSUName = '';
      newSUFilePath = '';
      newSUDestination = 'project';
      statusBanner = `Created and activated ${res.tableName} (${res.plotCount} plot(s)).`;
      await loadSUTreeAndPicker();
    } catch (err) {
      errorMessage = `Create SU failed: ${formatExplorerError(err)}`;
    } finally {
      mutating = false;
    }
  }

  async function submitToggleBreak(nodeId: number) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (editLocked || !isValidHierarchyNodeId(nodeId) || mutating) return;
    mutating = true;
    errorMessage = '';
    try {
      const res = await port.toggleHierarchyBreakpoint(effectiveContextId, nodeId);
      lastHierarchyHistoryId = 0;
      statusBanner = `Updated breakpoint status: ${res.nodeName}.`;
      await loadHierarchy();
    } catch (err) {
      errorMessage = `Breakpoint toggle failed: ${formatExplorerError(err)}`;
    } finally {
      mutating = false;
    }
  }

  async function submitSaveFlatRows() {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (editLocked || mutating || flatValidationError) return;
    mutating = true;
    errorMessage = '';
    try {
      const res = await port.saveFlatHierarchyRows(effectiveContextId, {
        rows: $state.snapshot(flatDraftRows),
      });
      flatDirty = false;
      lastHierarchyHistoryId = 0;
      statusBanner = `Synchronized ${res.affectedRows} hierarchy node(s) from flat phytosociological table.`;
      await loadHierarchy();
    } catch (err) {
      errorMessage = `Save Flat Hierarchy failed: ${formatExplorerError(err)}`;
    } finally {
      mutating = false;
    }
  }

  function handleHierarchyMutated(historyId?: number) {
    lastHistoryId = 0;
    lastHierarchyHistoryId = typeof historyId === 'number' && Number.isFinite(historyId) ? historyId : 0;
  }

  async function focusExplorerFilter() {
    const existing = explorerEl?.querySelector<HTMLInputElement>('input.vpro-cls-filter');
    if (existing) {
      existing.focus();
      existing.select?.();
      return;
    }
    if (mode !== 'su_tree' && !flatDirty && !mutating) {
      mode = 'su_tree';
      treeScrollTop = 0;
      void loadSUTreeAndPicker();
      await tick();
      const input = explorerEl?.querySelector<HTMLInputElement>('input.vpro-cls-filter');
      input?.focus();
      input?.select?.();
    }
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 'f') {
      if (activeDialog !== 'none') return;
      event.preventDefault();
      void focusExplorerFilter();
    }
  }

  onMount(() => {
    if (effectiveContextId) void reloadActivePane();
  });

  onDestroy(() => {
    generation++;
    reads.cancelAll();
    onDirtyChange?.(false);
    onBusyChange?.(false);
  });
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<section
  bind:this={explorerEl}
  class="vpro-cls-explorer"
  data-tour="classification-explorer-root"
  data-hierarchy-history-id={lastHierarchyHistoryId || undefined}
  aria-label="Dual-Pane Classification Explorer"
>
  <ClassificationExplorerHeader
    {project}
    activeSuLabel={suTree?.su || su}
    activeHierarchyLabel={hierarchyView?.hierarchy || hierarchy}
    activeHierarchy={hierarchyView?.hierarchy ?? ''}
    {selectedHierarchyNode}
    {availableHierarchies}
    {editLocked}
    {editLockReason}
    {mode}
    {operationHeld}
    errorMessage={errorMessage ? formatExplorerError(errorMessage) : ''}
    {statusBanner}
    {activeDialog}
    {effectiveContextId}
    {port}
    {mutating}
    bind:newSUName
    bind:newSUDestination
    bind:newSUFilePath
    bind:populateAllPlots
    bind:seedFromUserSU
    onSwitchMode={(nextMode) => {
      mode = nextMode;
      if (nextMode !== 'hierarchy_flat' && nextMode !== 'su_flat') treeScrollTop = 0;
      if (nextMode === 'su_tree' || nextMode === 'su_flat') void loadSUTreeAndPicker();
      else void loadHierarchy();
    }}
    onCloseDialog={() => (activeDialog = 'none')}
    onSubmitCreateSU={submitCreateSU}
    onMutatingChange={(v) => (mutating = v)}
    onError={(msg) => (errorMessage = formatExplorerError(msg))}
    onStatus={(msg) => (statusBanner = msg)}
    onActivated={(cid, st) => {
      effectiveContextId = cid;
      lastHistoryId = 0;
      lastHierarchyHistoryId = 0;
      onContextChanged?.(cid, st);
    }}
    onReloadSU={loadSUTreeAndPicker}
    onReloadHierarchy={loadHierarchy}
    onHierarchyMutated={handleHierarchyMutated}
  />

  <ClassificationExplorerDualPane
    {mode}
    bind:flatDraftRows
    bind:flatDirty
    bind:flatSuDirty
    activeSuLabel={suTree?.su || su}
    {flatValidationError}
    onSaveFlatRows={submitSaveFlatRows}
    treeRowHeight={TREE_ROW_HEIGHT}
    bind:suFilterText
    {suTree}
    {flatSUItems}
    {suVirtualSlice}
    {visibleSUItems}
    {selectedPlots}
    {lastHistoryId}
    {hierarchyView}
    {flatHierarchyItems}
    {hierVirtualSlice}
    {visibleHierarchyItems}
    bind:selectedHierarchyNodeId
    {selectedHierarchyNode}
    bind:expandedHierarchyIds
    bind:renameDraft
    bind:reparentTargetId
    bind:treeScrollTop
    bind:treeViewportHeight
    {effectiveContextId}
    {project}
    {port}
    {inspectedPlot}
    {mutating}
    {editLocked}
    {editLockReason}
    onLoadSUTree={loadSUTreeAndPicker}
    onOpenDialog={(d) => {
      if (!IS_WEB_READONLY && !editLocked) activeDialog = d;
    }}
    onUndoLast={undoLastAssignment}
    onToggleSUExpand={toggleSUExpand}
    onPlotClick={handlePlotClick}
    onPlotDragStart={handlePlotDragStart}
    onBucketDrop={handleBucketDrop}
    onAssignPlots={assignPlots}
    {onOpenPlot}
    onToggleHierarchyExpand={toggleHierarchyExpand}
    onToggleBreak={submitToggleBreak}
    onRequestSUSync={IS_WEB_READONLY ? undefined : onRequestSUSync}
    onMutatingChange={(v) => (mutating = v)}
    onError={(msg) => (errorMessage = formatExplorerError(msg))}
    onStatus={(msg) => (statusBanner = msg)}
    onActivated={(cid, st) => {
      effectiveContextId = cid;
      stagedSiteUnits = [];
      lastHistoryId = 0;
      lastHierarchyHistoryId = 0;
      onContextChanged?.(cid, st);
    }}
    onReloadHierarchy={loadHierarchy}
    onHierarchyMutated={handleHierarchyMutated}
    onAddSiteUnit={handleAddSiteUnit}
    onRenameSiteUnit={handleRenameSiteUnit}
    onUnassignSiteUnit={handleUnassignSiteUnit}
    onSelectUnitPlots={handleSelectUnitPlots}
  />

  {#if effectiveContextId}
    <details class="vpro-cls-exclusion-drawer">
      <summary class="vpro-cls-exclusion-summary">
        Site Unit Exclusion Rules (~ Breakpoints &amp; Report Filters)
      </summary>
      <div class="vpro-cls-exclusion-body">
        <SiteUnitExclusionFilter
          contextId={effectiveContextId}
          su={suTree?.su || su}
          hierarchy={hierarchyView?.hierarchy || (hierarchy && hierarchy !== 'None' ? hierarchy : '') || 'None'}
          reportMode="summary"
          onBusyChange={(val) => (exclusionBusy = val)}
        />
      </div>
    </details>
  {/if}
</section>

<style>
  :global(.table-scroll) {
    overflow-x: auto;
    max-width: 100%;
  }

  @media (max-width: 960px) {
    :global(.vpro-cls-dual-grid) {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
