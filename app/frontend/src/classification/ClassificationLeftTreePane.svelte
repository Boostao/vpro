<script lang="ts">
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import {
    isValidBECUnitMask,
    isValidHierarchyNodeId,
    resolveAriaTreeKeyAction,
    validateNewSiteUnitCode,
    type ClassificationDialogKind,
    type ExplorerMode,
    type FlattenedHierarchyTreeItem,
    type FlattenedSUTreeItem,
    type HierarchyExplorerView,
    type SUPlotTree,
  } from './classificationExplorer';

  interface VirtualSlice {
    startIndex: number;
    endIndex: number;
    topSpacerPx: number;
    bottomSpacerPx: number;
  }

  interface Props {
    mode: ExplorerMode;
    treeRowHeight: number;
    suFilterText: string;
    suTree: SUPlotTree | null;
    flatSUItems: FlattenedSUTreeItem[];
    suVirtualSlice: VirtualSlice;
    visibleSUItems: FlattenedSUTreeItem[];
    selectedPlots: string[];
    lastHistoryId: number;
    hierarchyView: HierarchyExplorerView | null;
    flatHierarchyItems: FlattenedHierarchyTreeItem[];
    hierVirtualSlice: VirtualSlice;
    visibleHierarchyItems: FlattenedHierarchyTreeItem[];
    selectedHierarchyNodeId: number | null;
    expandedHierarchyIds: number[];
    treeScrollTop: number;
    treeViewportHeight: number;
    mutating: boolean;
    editLocked?: boolean;
    onLoadSUTree: () => void;
    onOpenDialog: (dialog: Exclude<ClassificationDialogKind, 'none'>) => void;
    onUndoLast: () => void;
    onToggleSUExpand: (folderId: string) => void;
    onPlotClick: (plotNumber: string, event: MouseEvent | KeyboardEvent) => void;
    onPlotDragStart: (event: DragEvent, plotNumber: string) => void;
    onBucketDrop: (event: DragEvent, targetUnit: string | null) => void;
    onAssignPlots: (plots: string[], targetUnit: string | null) => void;
    onOpenPlot?: (plotNumber: string) => void;
    onToggleHierarchyExpand: (nodeId: number) => void;
    onSelectHierarchyNode: (nodeId: number, name: string, parentNodeId: number | null) => void;
    onToggleBreak: (nodeId: number) => void;
    onAddSiteUnit?: (unitCode: string, assignSelected: boolean, overridePlots?: string[]) => void;
    onRenameSiteUnit?: (oldUnitCode: string, newUnitCode: string) => void;
    onUnassignSiteUnit?: (unitCode: string) => void;
    onSelectUnitPlots?: (unitCode: string) => void;
  }

  let {
    mode,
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
    selectedHierarchyNodeId,
    expandedHierarchyIds = $bindable(),
    treeScrollTop = $bindable(),
    treeViewportHeight = $bindable(),
    mutating,
    editLocked = false,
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
    onSelectHierarchyNode,
    onToggleBreak,
    onAddSiteUnit,
    onRenameSiteUnit,
    onUnassignSiteUnit,
    onSelectUnitPlots,
  }: Props = $props();

  let focusedTreeItemId = $state('');
  let dragOverBucket = $state<string | null>(null);
  let treeViewportEl = $state<HTMLDivElement | null>(null);

  // Inline Add / Rename Site Unit popover state
  let inlineUnitMode = $state<'closed' | 'add' | 'rename'>('closed');
  let inlineUnitInput = $state('');
  let inlineUnitOldCode = $state('');
  let inlineAssignSelected = $state(false);
  let inlineOverridePlots = $state<string[] | undefined>(undefined);
  let inlineUnitError = $state('');
  let inlineUnitInputEl = $state<HTMLInputElement | null>(null);

  // Right-click context menu state
  interface TreeContextMenuState {
    x: number;
    y: number;
    kind: 'unit_folder' | 'unassigned_folder' | 'plot_leaf' | 'empty';
    unitCode: string | null;
    plotNumber: string | null;
    unitCount: number;
  }
  let contextMenu = $state<TreeContextMenuState | null>(null);

  function openAddSiteUnitForm(assignSelectedDefault = false, overridePlots?: string[]) {
    contextMenu = null;
    inlineUnitMode = 'add';
    inlineUnitOldCode = '';
    inlineUnitInput = '';
    inlineUnitError = '';
    inlineOverridePlots = overridePlots;
    inlineAssignSelected = assignSelectedDefault;
    queueMicrotask(() => inlineUnitInputEl?.focus());
  }

  function openRenameSiteUnitForm(unitCode: string) {
    contextMenu = null;
    inlineUnitMode = 'rename';
    inlineUnitOldCode = unitCode;
    inlineUnitInput = unitCode;
    inlineUnitError = '';
    inlineOverridePlots = undefined;
    inlineAssignSelected = false;
    queueMicrotask(() => {
      inlineUnitInputEl?.focus();
      inlineUnitInputEl?.select();
    });
  }

  function closeInlineUnitForm() {
    inlineUnitMode = 'closed';
    inlineUnitInput = '';
    inlineUnitOldCode = '';
    inlineUnitError = '';
    inlineOverridePlots = undefined;
  }

  function submitInlineUnitForm() {
    const err = validateNewSiteUnitCode(inlineUnitInput);
    if (err) {
      inlineUnitError = err;
      return;
    }
    const trimmed = inlineUnitInput.trim();
    if (inlineUnitMode === 'add') {
      onAddSiteUnit?.(trimmed, inlineAssignSelected, inlineOverridePlots);
      closeInlineUnitForm();
    } else if (inlineUnitMode === 'rename') {
      if (trimmed === inlineUnitOldCode) {
        closeInlineUnitForm();
        return;
      }
      onRenameSiteUnit?.(inlineUnitOldCode, trimmed);
      closeInlineUnitForm();
    }
  }

  function openTreeContextMenu(
    event: MouseEvent,
    kind: TreeContextMenuState['kind'],
    unitCode: string | null,
    plotNumber: string | null,
    unitCount = 0
  ) {
    event.preventDefault();
    event.stopPropagation();
    const maxX = typeof window !== 'undefined' ? Math.max(8, window.innerWidth - 236) : event.clientX;
    const maxY = typeof window !== 'undefined' ? Math.max(8, window.innerHeight - 230) : event.clientY;
    contextMenu = {
      x: Math.max(8, Math.min(event.clientX, maxX)),
      y: Math.max(8, Math.min(event.clientY, maxY)),
      kind,
      unitCode,
      plotNumber,
      unitCount,
    };
  }

  function closeContextMenu() {
    contextMenu = null;
  }

  const cycleNodeIdSet = $derived(new Set(hierarchyView?.diagnostics.cycleNodeIds ?? []));
  const orphanNodeIdSet = $derived(new Set(hierarchyView?.diagnostics.orphanNodes ?? []));
  const cycleNodes = $derived.by(() => {
    if (!hierarchyView || cycleNodeIdSet.size === 0) return [];
    const byId = new Map((hierarchyView.flatNodes ?? []).map((n) => [n.id, n]));
    return (hierarchyView.diagnostics.cycleNodeIds ?? []).map((id) => {
      const found = byId.get(id);
      return {
        id,
        name: found?.name ?? `#${id}`,
        rankName: found?.rankName ?? '',
        parent: found?.parent ?? null,
      };
    });
  });

  let lastAutoExpandedCycleKey = '';
  $effect(() => {
    if (mode !== 'hierarchy_tree' || !hierarchyView) return;
    const ids = hierarchyView.diagnostics.cycleNodeIds ?? [];
    if (ids.length === 0) {
      lastAutoExpandedCycleKey = '';
      return;
    }
    const key = `${hierarchyView.contextId}::${hierarchyView.tableName}::${ids.join(',')}`;
    if (key === lastAutoExpandedCycleKey) return;
    lastAutoExpandedCycleKey = key;
    const missing = ids.filter((id) => !expandedHierarchyIds.includes(id));
    if (missing.length > 0) {
      expandedHierarchyIds = [...expandedHierarchyIds, ...missing];
    }
  });

  function selectHierarchyTreeNode(nodeId: number, name: string, parentNodeId: number | null) {
    const effectiveParent = cycleNodeIdSet.has(nodeId) || orphanNodeIdSet.has(nodeId) ? null : parentNodeId;
    onSelectHierarchyNode(nodeId, name, effectiveParent);
  }

  function handleSUTreeKeyDown(event: KeyboardEvent) {
    const action = resolveAriaTreeKeyAction(flatSUItems, focusedTreeItemId, event.key);
    if (!action) return;
    event.preventDefault();
    if (action.type === 'focus') {
      focusedTreeItemId = action.targetId;
      queueMicrotask(() => {
        treeViewportEl?.querySelector<HTMLElement>(`[data-tree-item-id="${CSS.escape(action.targetId)}"]`)?.focus();
      });
    } else if (action.type === 'expand' || action.type === 'collapse') {
      onToggleSUExpand(action.targetId);
    } else if (action.type === 'select') {
      const item = flatSUItems.find((i) => i.id === action.targetId);
      if (!item) return;
      if (item.kind === 'plot_leaf' && item.plot) {
        onPlotClick(item.plot.plotNumber, event);
      } else {
        onToggleSUExpand(item.id);
      }
    }
  }

  function handleHierarchyTreeKeyDown(event: KeyboardEvent) {
    const mapped = flatHierarchyItems.map((i) => ({
      id: i.id,
      parentId: i.parentItemId,
      expandable: i.expandable,
      expanded: i.expanded,
    }));
    const action = resolveAriaTreeKeyAction(mapped, focusedTreeItemId, event.key);
    if (!action) return;
    event.preventDefault();
    const targetItem = flatHierarchyItems.find((i) => i.id === action.targetId);
    if (!targetItem) return;
    if (action.type === 'focus') {
      focusedTreeItemId = action.targetId;
      selectHierarchyTreeNode(targetItem.nodeId, targetItem.name, targetItem.parentNodeId);
      queueMicrotask(() => {
        treeViewportEl?.querySelector<HTMLElement>(`[data-tree-item-id="${CSS.escape(action.targetId)}"]`)?.focus();
      });
    } else if (action.type === 'expand' || action.type === 'collapse') {
      onToggleHierarchyExpand(targetItem.nodeId);
    } else if (action.type === 'select') {
      selectHierarchyTreeNode(targetItem.nodeId, targetItem.name, targetItem.parentNodeId);
    }
  }
</script>

<svelte:window
  onclick={closeContextMenu}
  onkeydown={(e) => {
    if (e.key === 'Escape') {
      if (contextMenu) closeContextMenu();
      else if (inlineUnitMode !== 'closed') closeInlineUnitForm();
    }
  }}
/>

<section class="vpro-cls-left-pane" aria-label="Classification Tree">
  {#if mode === 'su_tree'}
    <div class="vpro-cls-subtoolbar">
      <input
        type="search"
        aria-label="Filter site units or plots"
        class="vpro-cls-filter"
        placeholder="Filter units or plots..."
        bind:value={suFilterText}
        onkeydown={(e) => {
          if (e.key === 'Enter') onLoadSUTree();
        }}
      />
      <button type="button" class="vpro-btn-secondary" onclick={onLoadSUTree}>Filter</button>
      {#if !IS_WEB_READONLY}
        <button
          type="button"
          class="vpro-btn-primary"
          data-add-site-unit-btn
          disabled={mutating}
          title="Type a new Site Unit code to add directly to this SU tree"
          onclick={() => {
            if (inlineUnitMode === 'add') closeInlineUnitForm();
            else openAddSiteUnitForm(selectedPlots.length > 0);
          }}
        >
          + Add Site Unit
        </button>
        <button
          type="button"
          class="vpro-btn-secondary"
          title="Create a new Site Unit (*_SU) table in the project or an external database"
          onclick={() => onOpenDialog('new_su')}
        >
          New SU Table
        </button>
        <button type="button" class="vpro-btn-secondary" onclick={() => onOpenDialog('save_su_as')}>Save As</button>
        <button type="button" class="vpro-btn-secondary" onclick={() => onOpenDialog('su_from_env')}>
          SU from Env
        </button>
        {#if lastHistoryId > 0}
          <button type="button" class="vpro-btn-secondary" disabled={mutating} onclick={onUndoLast}>Undo</button>
        {/if}
      {/if}
    </div>

    {#if !IS_WEB_READONLY && inlineUnitMode !== 'closed'}
      <form
        class="vpro-inline-unit-bar"
        data-inline-site-unit-form
        onsubmit={(e) => {
          e.preventDefault();
          submitInlineUnitForm();
        }}
      >
        <div class="vpro-inline-unit-row">
          <strong class="vpro-inline-unit-heading">
            {inlineUnitMode === 'add' ? 'Add New Site Unit' : `Rename "${inlineUnitOldCode}"`}
          </strong>
          <input
            bind:this={inlineUnitInputEl}
            type="text"
            class="mono vpro-inline-unit-input"
            aria-label={inlineUnitMode === 'add' ? 'New Site Unit code' : 'Renamed Site Unit code'}
            placeholder="e.g. CWHvm1/03 or Working_01"
            bind:value={inlineUnitInput}
            oninput={() => {
              inlineUnitError = '';
            }}
            onkeydown={(e) => {
              if (e.key === 'Escape') {
                e.preventDefault();
                closeInlineUnitForm();
              }
            }}
          />
          {#if inlineUnitInput.trim()}
            <span class="vpro-mask-badge" class:valid={isValidBECUnitMask(inlineUnitInput)}>
              {isValidBECUnitMask(inlineUnitInput) ? 'BEC Mask OK' : 'Working Unit'}
            </span>
          {/if}
          {#if inlineUnitMode === 'add' && (inlineOverridePlots?.length || selectedPlots.length) > 0}
            {@const assignCount = inlineOverridePlots ? inlineOverridePlots.length : selectedPlots.length}
            <label class="vpro-inline-unit-check">
              <input type="checkbox" bind:checked={inlineAssignSelected} />
              <span>Assign {assignCount} selected plot{assignCount === 1 ? '' : 's'}</span>
            </label>
          {/if}
          <button type="submit" class="vpro-btn-primary" disabled={mutating || !inlineUnitInput.trim()}>
            {inlineUnitMode === 'add' ? 'Add Unit' : 'Rename'}
          </button>
          <button type="button" class="vpro-btn-secondary" onclick={closeInlineUnitForm}>Cancel</button>
        </div>
        {#if inlineUnitError}
          <p role="alert" class="vpro-inline-unit-err">{inlineUnitError}</p>
        {/if}
      </form>
    {/if}

    {#if suTree}
      <p class="vpro-cls-counts">
        <strong>{suTree.units.length}</strong> Site Units ·
        <strong>{suTree.totalAssigned}</strong> Assigned ·
        <strong>{suTree.totalUnassigned}</strong> Unassigned ·
        <strong>{selectedPlots.length}</strong> Selected
        {#if !IS_WEB_READONLY}
          · <span class="vpro-cls-hint">Right-click any unit or plot for quick actions</span>
        {/if}
      </p>
    {/if}

    <div
      class="vpro-cls-tree-viewport"
      bind:this={treeViewportEl}
      bind:clientHeight={treeViewportHeight}
      onscroll={(e) => {
        treeScrollTop = e.currentTarget.scrollTop;
        if (contextMenu) closeContextMenu();
      }}
    >
      <div
        role="tree"
        aria-label="Site Unit to Plots Assignment Tree"
        aria-multiselectable="true"
        class="vpro-su-tree-root"
        tabindex="-1"
        oncontextmenu={(e) => {
          if (!IS_WEB_READONLY) openTreeContextMenu(e, 'empty', null, null, 0);
        }}
        onkeydown={handleSUTreeKeyDown}
      >
        {#if suVirtualSlice.topSpacerPx > 0}
          <div style={`height:${suVirtualSlice.topSpacerPx}px;`} aria-hidden="true"></div>
        {/if}

        {#each visibleSUItems as item (item.id)}
          {#if item.kind === 'unit_folder' || item.kind === 'unassigned_folder'}
            <div
              role="treeitem"
              tabindex={focusedTreeItemId === item.id || !focusedTreeItemId ? 0 : -1}
              data-tree-item-id={item.id}
              aria-level={1}
              aria-expanded={item.expandable ? item.expanded : undefined}
              aria-selected={false}
              class="vpro-tree-folder"
              class:drop-target={dragOverBucket === item.id}
              class:unassigned={item.kind === 'unassigned_folder'}
              style={`height:${treeRowHeight}px;`}
              onfocus={() => (focusedTreeItemId = item.id)}
              onclick={() => onToggleSUExpand(item.id)}
              oncontextmenu={(e) => {
                if (!IS_WEB_READONLY) {
                  openTreeContextMenu(e, item.kind, item.unitCode, null, item.count ?? 0);
                }
              }}
              onkeydown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  onToggleSUExpand(item.id);
                }
              }}
              ondragover={(e) => {
                if (IS_WEB_READONLY) return;
                e.preventDefault();
                dragOverBucket = item.id;
              }}
              ondragleave={() => {
                if (dragOverBucket === item.id) dragOverBucket = null;
              }}
              ondrop={(e) => {
                dragOverBucket = null;
                if (!IS_WEB_READONLY) onBucketDrop(e, item.unitCode);
              }}
            >
              <span class="vpro-tree-caret">{item.expandable ? (item.expanded ? '[-]' : '[+]') : '[ ]'}</span>
              <span class="vpro-tree-unit-badge">{item.kind === 'unit_folder' ? 'U' : '0'}</span>
              <strong class="mono">{item.label}</strong>
              {#if item.subtitle}<span class="vpro-tree-sub">{item.subtitle}</span>{/if}
              <span class="vpro-tree-count">{item.count ?? 0}</span>
              {#if !IS_WEB_READONLY && selectedPlots.length > 0}
                <button
                  type="button"
                  class="vpro-btn-mini"
                  onclick={(e) => {
                    e.stopPropagation();
                    onAssignPlots(selectedPlots, item.unitCode);
                  }}
                >
                  Move ({selectedPlots.length}) Here
                </button>
              {/if}
            </div>
          {:else if item.plot}
            {@const isSelected = selectedPlots.includes(item.plot.plotNumber)}
            <div
              role="treeitem"
              tabindex={focusedTreeItemId === item.id ? 0 : -1}
              data-tree-item-id={item.id}
              aria-level={2}
              aria-selected={isSelected}
              draggable={!IS_WEB_READONLY}
              class="vpro-tree-leaf"
              class:selected={isSelected}
              style={`height:${treeRowHeight}px;`}
              onfocus={() => (focusedTreeItemId = item.id)}
              onclick={(e) => onPlotClick(item.plot!.plotNumber, e)}
              oncontextmenu={(e) => {
                if (!IS_WEB_READONLY) {
                  openTreeContextMenu(e, 'plot_leaf', item.unitCode, item.plot!.plotNumber, 0);
                }
              }}
              onkeydown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  onPlotClick(item.plot!.plotNumber, e);
                }
              }}
              ondragstart={(e) => onPlotDragStart(e, item.plot!.plotNumber)}
            >
              <span class="vpro-tree-leaf-tag">P</span>
              <span class="mono">{item.label}</span>
              <span class="vpro-tree-sub">{item.subtitle}</span>
              {#if onOpenPlot}
                <button
                  type="button"
                  class="vpro-btn-mini"
                  onclick={(e) => {
                    e.stopPropagation();
                    onOpenPlot(item.plot!.plotNumber);
                  }}
                >
                  Open
                </button>
              {/if}
            </div>
          {/if}
        {/each}

        {#if suVirtualSlice.bottomSpacerPx > 0}
          <div style={`height:${suVirtualSlice.bottomSpacerPx}px;`} aria-hidden="true"></div>
        {/if}
      </div>
    </div>

    {#if !IS_WEB_READONLY && contextMenu}
      <div
        class="vpro-tree-context-menu"
        role="menu"
        aria-label="Site Unit tree actions"
        data-su-context-menu
        style={`left:${contextMenu.x}px;top:${contextMenu.y}px;`}
        tabindex="-1"
        onclick={(e) => e.stopPropagation()}
        onkeydown={(e) => {
          if (e.key === 'Escape') closeContextMenu();
        }}
      >
        <button
          type="button"
          role="menuitem"
          class="vpro-tree-ctx-item"
          onclick={() => openAddSiteUnitForm(selectedPlots.length > 0)}
        >
          Add New Site Unit...
        </button>

        {#if contextMenu.kind === 'unit_folder' && contextMenu.unitCode}
          {@const ctxUnit = contextMenu.unitCode}
          <button
            type="button"
            role="menuitem"
            class="vpro-tree-ctx-item"
            onclick={() => openRenameSiteUnitForm(ctxUnit)}
          >
            Rename Site Unit...
          </button>
          {#if contextMenu.unitCount > 0}
            <button
              type="button"
              role="menuitem"
              class="vpro-tree-ctx-item"
              onclick={() => {
                closeContextMenu();
                onSelectUnitPlots?.(ctxUnit);
              }}
            >
              Select All Plots in Unit ({contextMenu.unitCount})
            </button>
          {/if}
          {#if selectedPlots.length > 0}
            <button
              type="button"
              role="menuitem"
              class="vpro-tree-ctx-item"
              onclick={() => {
                closeContextMenu();
                onAssignPlots(selectedPlots, ctxUnit);
              }}
            >
              Move Selected Plots Here ({selectedPlots.length})
            </button>
          {/if}
          <div class="vpro-tree-ctx-sep" role="separator"></div>
          <button
            type="button"
            role="menuitem"
            class="vpro-tree-ctx-item danger"
            onclick={() => {
              closeContextMenu();
              onUnassignSiteUnit?.(ctxUnit);
            }}
          >
            {contextMenu.unitCount > 0 ? `Unassign All Plots (${contextMenu.unitCount})` : 'Remove Empty Site Unit'}
          </button>
        {:else if contextMenu.kind === 'unassigned_folder'}
          {#if selectedPlots.length > 0}
            <button
              type="button"
              role="menuitem"
              class="vpro-tree-ctx-item"
              onclick={() => {
                closeContextMenu();
                onAssignPlots(selectedPlots, null);
              }}
            >
              Move Selected Plots to Unassigned ({selectedPlots.length})
            </button>
          {/if}
        {:else if contextMenu.kind === 'plot_leaf' && contextMenu.plotNumber}
          {@const ctxPlot = contextMenu.plotNumber}
          {@const plotBatch = selectedPlots.includes(ctxPlot) ? selectedPlots : [ctxPlot]}
          <button
            type="button"
            role="menuitem"
            class="vpro-tree-ctx-item"
            onclick={() => openAddSiteUnitForm(true, plotBatch)}
          >
            Add New Site Unit &amp; Assign ({plotBatch.length})...
          </button>
          {#if onOpenPlot}
            <button
              type="button"
              role="menuitem"
              class="vpro-tree-ctx-item"
              onclick={() => {
                closeContextMenu();
                onOpenPlot(ctxPlot);
              }}
            >
              Open Plot {ctxPlot} in FS882
            </button>
          {/if}
          {#if contextMenu.unitCode !== null}
            <div class="vpro-tree-ctx-sep" role="separator"></div>
            <button
              type="button"
              role="menuitem"
              class="vpro-tree-ctx-item danger"
              onclick={() => {
                closeContextMenu();
                onAssignPlots(plotBatch, null);
              }}
            >
              Move to Unassigned ({plotBatch.length})
            </button>
          {/if}
        {/if}
      </div>
    {/if}
  {:else}
    <div class="vpro-cls-subtoolbar">
      {#if !IS_WEB_READONLY}
        <button
          type="button"
          class="vpro-btn-secondary"
          disabled={mutating || editLocked}
          onclick={() => onOpenDialog('new_hierarchy')}
        >
          New Hierarchy
        </button>
        <button
          type="button"
          class="vpro-btn-secondary"
          disabled={mutating || editLocked}
          onclick={() => onOpenDialog('save_hierarchy_as')}
        >
          Save Hierarchy As
        </button>
        <button
          type="button"
          class="vpro-btn-secondary"
          data-open-save-under-break
          disabled={mutating || editLocked || !isValidHierarchyNodeId(selectedHierarchyNodeId)}
          title={isValidHierarchyNodeId(selectedHierarchyNodeId)
            ? 'Save the subtree under the selected hierarchy node'
            : 'Select a hierarchy node first to save its subtree'}
          onclick={() => onOpenDialog('save_hierarchy_under_node')}
        >
          Save Under Break
        </button>
        <button
          type="button"
          class="vpro-btn-secondary"
          data-open-merge-hierarchy
          disabled={mutating || editLocked}
          onclick={() => onOpenDialog('merge_hierarchy')}
        >
          Merge Hierarchy
        </button>
      {/if}
      <button
        type="button"
        class="vpro-btn-secondary"
        onclick={() => {
          expandedHierarchyIds = (hierarchyView?.flatNodes ?? []).map((n) => n.id);
        }}
      >
        Expand All
      </button>
      <button
        type="button"
        class="vpro-btn-secondary"
        onclick={() => {
          expandedHierarchyIds = [];
        }}
      >
        Collapse All
      </button>
    </div>

    {#if hierarchyView}
      <p class="vpro-cls-counts">
        <strong>{hierarchyView.diagnostics.totalNodes}</strong> Nodes ·
        <strong>{hierarchyView.diagnostics.breakpointNodes}</strong> Breakpoints (~) ·
        <strong>{hierarchyView.diagnostics.cycleNodeIds.length}</strong> Cycles
      </p>
      {#if cycleNodes.length > 0}
        <div class="vpro-cls-cycle-banner" role="alert" data-hierarchy-cycle-banner>
          <div class="vpro-cls-cycle-banner-text">
            <strong>Parent cycle detected ({cycleNodes.length} {cycleNodes.length === 1 ? 'node' : 'nodes'}):</strong>
            Select a flagged node below to move it to Root (or another non-cyclic parent) or delete it.
          </div>
          <div class="vpro-cls-cycle-chip-row">
            {#each cycleNodes as cn (cn.id)}
              <button
                type="button"
                class="vpro-cls-cycle-chip"
                class:active={selectedHierarchyNodeId === cn.id}
                onclick={() => selectHierarchyTreeNode(cn.id, cn.name, cn.parent)}
              >
                {cn.name} (#{cn.id})
              </button>
            {/each}
          </div>
        </div>
      {/if}
    {/if}

    <div
      class="vpro-cls-tree-viewport"
      bind:this={treeViewportEl}
      bind:clientHeight={treeViewportHeight}
      onscroll={(e) => {
        treeScrollTop = e.currentTarget.scrollTop;
      }}
    >
      <div
        role="tree"
        aria-label="Phytosociological Classification Hierarchy Tree"
        tabindex="-1"
        onkeydown={handleHierarchyTreeKeyDown}
      >
        {#if hierVirtualSlice.topSpacerPx > 0}
          <div style={`height:${hierVirtualSlice.topSpacerPx}px;`} aria-hidden="true"></div>
        {/if}

        {#each visibleHierarchyItems as item (item.id)}
          {@const inCycle = cycleNodeIdSet.has(item.nodeId)}
          {@const isOrphan = orphanNodeIdSet.has(item.nodeId)}
          <div
            role="treeitem"
            tabindex={focusedTreeItemId === item.id || !focusedTreeItemId ? 0 : -1}
            data-tree-item-id={item.id}
            aria-level={item.depth}
            aria-expanded={item.expandable ? item.expanded : undefined}
            aria-selected={selectedHierarchyNodeId === item.nodeId}
            class="vpro-tree-hnode"
            class:selected={selectedHierarchyNodeId === item.nodeId}
            class:breakpoint={item.isBreakpoint}
            class:in-cycle={inCycle}
            style={`height:${treeRowHeight}px;padding-left:${(item.depth - 1) * 18 + 8}px;`}
            onfocus={() => (focusedTreeItemId = item.id)}
            onclick={() => selectHierarchyTreeNode(item.nodeId, item.name, item.parentNodeId)}
            onkeydown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                selectHierarchyTreeNode(item.nodeId, item.name, item.parentNodeId);
              }
            }}
          >
            {#if item.expandable}
              <button
                type="button"
                class="vpro-tree-caret-btn"
                aria-label={item.expanded ? 'Collapse branch' : 'Expand branch'}
                onclick={(e) => {
                  e.stopPropagation();
                  onToggleHierarchyExpand(item.nodeId);
                }}
              >
                {item.expanded ? '[-]' : '[+]'}
              </button>
            {:else}
              <span class="vpro-tree-caret">[ ]</span>
            {/if}
            <span class="vpro-rank-badge">{item.rankName}</span>
            <span class="mono">{item.name}</span>
            {#if inCycle}
              <span
                class="vpro-cycle-badge"
                data-hierarchy-cycle-badge
                title={item.parentNodeId === item.nodeId
                  ? `Self-parent cycle on node #${item.nodeId} — select to move to Root or delete`
                  : `Parent cycle on node #${item.nodeId} (current parent #${item.parentNodeId}) — select to move to Root or delete`}
              >
                Cycle
              </span>
            {:else if isOrphan}
              <span
                class="vpro-orphan-badge"
                title={`Missing parent #${item.parentNodeId} — select to move to Root or another parent`}
              >
                Orphan
              </span>
            {/if}
            {#if !IS_WEB_READONLY}
              <button
                type="button"
                class="vpro-tilde-btn"
                class:active={item.isBreakpoint}
                title="Toggle '~' Report Breakpoint"
                disabled={mutating || editLocked}
                onclick={(e) => {
                  e.stopPropagation();
                  onToggleBreak(item.nodeId);
                }}
              >
                ~ Break
              </button>
            {:else if item.isBreakpoint}
              <span class="vpro-tilde-btn active" title="Summary report breakpoint">~ Break</span>
            {/if}
          </div>
        {/each}

        {#if hierVirtualSlice.bottomSpacerPx > 0}
          <div style={`height:${hierVirtualSlice.bottomSpacerPx}px;`} aria-hidden="true"></div>
        {/if}
      </div>
    </div>
  {/if}
</section>

<style>
  .vpro-cls-cycle-banner {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    padding: 0.5rem 0.65rem;
    border: 1px solid var(--vpro-error-border);
    border-left: 4px solid var(--vpro-error);
    border-radius: var(--vpro-radius-sm);
    background: var(--vpro-error-bg);
    color: var(--vpro-error-ink);
    font-size: 0.78rem;
  }

  .vpro-cls-cycle-chip-row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }

  .vpro-cls-cycle-chip {
    padding: 0.1rem 0.45rem;
    font-family: var(--vpro-font-mono);
    font-size: 0.72rem;
    font-weight: 600;
    border: 1px solid var(--vpro-error-border);
    border-radius: var(--vpro-radius-xs);
    background: var(--vpro-surface);
    color: var(--vpro-error-ink);
    cursor: pointer;
  }

  .vpro-cls-cycle-chip.active {
    background: var(--vpro-navy);
    border-color: var(--vpro-navy);
    color: var(--vpro-surface);
  }

  .vpro-tree-hnode.in-cycle {
    background: var(--vpro-error-bg);
  }

  .vpro-tree-hnode.in-cycle.selected {
    background: var(--vpro-navy-tint);
  }

  .vpro-cycle-badge {
    font-size: 0.68rem;
    font-weight: 700;
    background: var(--vpro-error);
    color: var(--vpro-surface);
    padding: 0.05rem 0.35rem;
    border-radius: var(--vpro-radius-xs);
  }

  .vpro-orphan-badge {
    font-size: 0.68rem;
    font-weight: 700;
    background: var(--vpro-warning-bg);
    color: var(--vpro-warning-ink);
    border: 1px solid var(--vpro-warning-border);
    padding: 0.03rem 0.35rem;
    border-radius: var(--vpro-radius-xs);
  }

  .vpro-cls-hint {
    font-style: italic;
  }

  .vpro-su-tree-root {
    min-height: 100%;
  }

  .vpro-inline-unit-bar {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--vpro-navy);
    border-left: 4px solid var(--vpro-gold);
    border-radius: 4px;
    background: var(--vpro-canvas);
  }

  .vpro-inline-unit-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
  }

  .vpro-inline-unit-heading {
    font-size: 0.78rem;
    color: var(--vpro-navy);
    white-space: nowrap;
  }

  .vpro-inline-unit-input {
    flex: 1 1 160px;
    min-width: 120px;
    min-height: 28px;
    padding: 0.2rem 0.45rem;
    border: 1px solid var(--vpro-border-strong);
    border-radius: 3px;
    background: var(--vpro-surface);
    color: var(--vpro-ink);
    font-size: 0.8rem;
  }

  .vpro-inline-unit-check {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    font-size: 0.76rem;
    color: var(--vpro-ink);
    white-space: nowrap;
  }

  .vpro-inline-unit-err {
    margin: 0;
    font-size: 0.75rem;
    color: var(--vpro-error);
    font-weight: 600;
  }

  .vpro-tree-context-menu {
    position: fixed;
    z-index: 80;
    min-width: 215px;
    max-width: 280px;
    padding: 0.25rem;
    background: var(--vpro-surface);
    border: 1px solid var(--vpro-border-strong);
    border-radius: 5px;
    box-shadow: 0 8px 24px rgba(0, 30, 60, 0.18);
    display: flex;
    flex-direction: column;
    gap: 1px;
  }

  .vpro-tree-ctx-item {
    width: 100%;
    text-align: left;
    padding: 0.38rem 0.6rem;
    border: 0;
    border-radius: 3px;
    background: transparent;
    color: var(--vpro-ink);
    font-size: 0.8rem;
    font-weight: 500;
    cursor: pointer;
  }

  .vpro-tree-ctx-item:hover,
  .vpro-tree-ctx-item:focus-visible {
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    outline: none;
  }

  .vpro-tree-ctx-item.danger {
    color: var(--vpro-error);
  }

  .vpro-tree-ctx-item.danger:hover,
  .vpro-tree-ctx-item.danger:focus-visible {
    background: var(--vpro-error);
    color: var(--vpro-surface);
  }

  .vpro-tree-ctx-sep {
    height: 1px;
    background: var(--vpro-border);
    margin: 0.2rem 0.35rem;
  }
</style>
