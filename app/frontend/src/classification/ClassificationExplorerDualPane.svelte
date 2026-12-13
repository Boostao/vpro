<script lang="ts">
  import ClassificationFlatRankTab from './ClassificationFlatRankTab.svelte';
  import ClassificationHierarchyNodePanel from './ClassificationHierarchyNodePanel.svelte';
  import ClassificationLeftTreePane from './ClassificationLeftTreePane.svelte';
  import ClassificationPlotInspectorPane from './ClassificationPlotInspectorPane.svelte';
  import FlatSUTable from './FlatSUTable.svelte';
  import type {
    ClassificationBackendPort,
    ClassificationDialogKind,
    ExplorerMode,
    FlattenedHierarchyTreeItem,
    FlatHierarchyRow,
    FlattenedSUTreeItem,
    HierarchyExplorerNode,
    HierarchyExplorerView,
    PlotInspectorSummary,
    SUPlotTree,
  } from './classificationExplorer';

  interface VirtualWindowSlice {
    startIndex: number;
    endIndex: number;
    topSpacerPx: number;
    bottomSpacerPx: number;
  }

  let {
    mode,
    flatDraftRows = $bindable(),
    flatDirty = $bindable(),
    flatSuDirty = $bindable(false),
    activeSuLabel = 'None',
    flatValidationError,
    onSaveFlatRows,
    treeRowHeight,
    suFilterText = $bindable(),
    suTree,
    flatSUItems,
    suVirtualSlice,
    visibleSUItems,
    selectedPlots,
    lastHistoryId,
    hierarchyView,
    flatHierarchyItems,
    hierVirtualSlice,
    visibleHierarchyItems,
    selectedHierarchyNodeId = $bindable(),
    selectedHierarchyNode,
    expandedHierarchyIds = $bindable(),
    renameDraft = $bindable(),
    reparentTargetId = $bindable(),
    treeScrollTop = $bindable(),
    treeViewportHeight = $bindable(),
    effectiveContextId,
    project,
    port,
    inspectedPlot,
    mutating,
    editLocked = false,
    editLockReason = '',
    onLoadSUTree,
    onOpenDialog,
    onUndoLast,
    onToggleSUExpand,
    onPlotClick,
    onPlotDragStart,
    onBucketDrop,
    onAssignPlots,
    onOpenPlot,
    onToggleHierarchyExpand,
    onToggleBreak,
    onRequestSUSync,
    onMutatingChange,
    onError,
    onStatus,
    onActivated,
    onReloadHierarchy,
    onHierarchyMutated,
    onAddSiteUnit,
    onRenameSiteUnit,
    onUnassignSiteUnit,
    onSelectUnitPlots,
  }: {
    mode: ExplorerMode;
    flatDraftRows: FlatHierarchyRow[];
    flatDirty: boolean;
    flatSuDirty?: boolean;
    activeSuLabel?: string;
    flatValidationError: string;
    onSaveFlatRows: () => Promise<void>;
    treeRowHeight: number;
    suFilterText: string;
    suTree: SUPlotTree | null;
    flatSUItems: FlattenedSUTreeItem[];
    suVirtualSlice: VirtualWindowSlice;
    visibleSUItems: FlattenedSUTreeItem[];
    selectedPlots: string[];
    lastHistoryId: number;
    hierarchyView: HierarchyExplorerView | null;
    flatHierarchyItems: FlattenedHierarchyTreeItem[];
    hierVirtualSlice: VirtualWindowSlice;
    visibleHierarchyItems: FlattenedHierarchyTreeItem[];
    selectedHierarchyNodeId: number | null;
    selectedHierarchyNode: HierarchyExplorerNode | null;
    expandedHierarchyIds: number[];
    renameDraft: string;
    reparentTargetId: string;
    treeScrollTop: number;
    treeViewportHeight: number;
    effectiveContextId: string;
    project: string;
    port: ClassificationBackendPort;
    inspectedPlot: PlotInspectorSummary | null;
    mutating: boolean;
    editLocked?: boolean;
    editLockReason?: string;
    onLoadSUTree: () => Promise<void>;
    onOpenDialog: (d: Exclude<ClassificationDialogKind, 'none'>) => void;
    onUndoLast: () => Promise<void>;
    onToggleSUExpand: (folderId: string) => void;
    onPlotClick: (plotNumber: string, event: MouseEvent | KeyboardEvent) => void;
    onPlotDragStart: (event: DragEvent, plotNumber: string) => void;
    onBucketDrop: (event: DragEvent, targetUnit: string | null) => void;
    onAssignPlots: (plots: string[], targetUnit: string | null) => Promise<void>;
    onOpenPlot?: (plotNumber: string) => void;
    onToggleHierarchyExpand: (nodeId: number) => void;
    onToggleBreak: (nodeId: number) => Promise<void>;
    onRequestSUSync?: (direction: 'su_to_env' | 'env_to_su') => void;
    onMutatingChange: (v: boolean) => void;
    onError: (msg: string) => void;
    onStatus: (msg: string) => void;
    onActivated?: (cid: string, st: unknown) => void;
    onReloadHierarchy: () => Promise<void>;
    onHierarchyMutated?: (historyId?: number) => void;
    onAddSiteUnit?: (unitCode: string, assignSelected: boolean, overridePlots?: string[]) => void;
    onRenameSiteUnit?: (oldUnitCode: string, newUnitCode: string) => void;
    onUnassignSiteUnit?: (unitCode: string) => void;
    onSelectUnitPlots?: (unitCode: string) => void;
  } = $props();
</script>

{#if mode === 'su_flat'}
  <FlatSUTable
    {effectiveContextId}
    {suTree}
    {activeSuLabel}
    {port}
    {mutating}
    bind:dirty={flatSuDirty}
    onOpenDialog={(d) => onOpenDialog(d)}
    {onMutatingChange}
    {onError}
    {onStatus}
    onActivated={(cid, st) => onActivated?.(cid, st)}
    onReloadSU={onLoadSUTree}
    {onOpenPlot}
  />
{:else if mode === 'hierarchy_flat'}
  <ClassificationFlatRankTab
    bind:flatDraftRows
    bind:flatDirty
    {flatValidationError}
    {mutating}
    {editLocked}
    {onOpenDialog}
    {onSaveFlatRows}
  />
{:else}
  <div class="vpro-cls-dual-grid">
    <ClassificationLeftTreePane
      {mode}
      {treeRowHeight}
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
      {selectedHierarchyNodeId}
      bind:expandedHierarchyIds
      bind:treeScrollTop
      bind:treeViewportHeight
      {mutating}
      {editLocked}
      {onLoadSUTree}
      {onOpenDialog}
      {onUndoLast}
      {onToggleSUExpand}
      {onPlotClick}
      {onPlotDragStart}
      {onBucketDrop}
      {onAssignPlots}
      {onOpenPlot}
      {onToggleHierarchyExpand}
      onSelectHierarchyNode={(id, name, pid) => {
        selectedHierarchyNodeId = id;
        renameDraft = name;
        reparentTargetId = pid === null ? '' : String(pid);
      }}
      {onToggleBreak}
      {onAddSiteUnit}
      {onRenameSiteUnit}
      {onUnassignSiteUnit}
      {onSelectUnitPlots}
    />

    <section class="vpro-cls-right-pane" aria-label="Inspector and Editors">
      {#if mode === 'su_tree'}
        <ClassificationPlotInspectorPane
          {effectiveContextId}
          {project}
          {port}
          {inspectedPlot}
          {selectedPlots}
          {mutating}
          {onRequestSUSync}
          onAssignPlots={(plots, unit) => void onAssignPlots(plots, unit)}
          {onMutatingChange}
          {onError}
          {onStatus}
        />
      {:else}
        <ClassificationHierarchyNodePanel
          {effectiveContextId}
          {port}
          {hierarchyView}
          {selectedHierarchyNodeId}
          {selectedHierarchyNode}
          bind:expandedHierarchyIds
          bind:renameDraft
          bind:reparentTargetId
          {mutating}
          {editLocked}
          {editLockReason}
          {onMutatingChange}
          {onError}
          {onStatus}
          onClearSelection={() => (selectedHierarchyNodeId = null)}
          {onReloadHierarchy}
          onOpenSaveUnderBreak={() => onOpenDialog('save_hierarchy_under_node')}
          {onHierarchyMutated}
        />
      {/if}
    </section>
  </div>
{/if}
