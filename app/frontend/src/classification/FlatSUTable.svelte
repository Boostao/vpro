<script lang="ts">
  import { untrack } from 'svelte';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import { formatError } from '../shared/readRequests';
  import {
    computeNextGridCell,
    computeVirtualWindow,
    isCellInRange,
    normalizeGridRange,
    parseTSVClipboard,
    shouldNavigateOnArrowKey,
    type GridSelectionRange,
  } from '../datasheet/universalDatasheetGrid';
  import { isValidBECUnitMask, type ClassificationBackendPort, type SUPlotTree } from './classificationExplorer';
  import {
    applyFlatSUCut,
    applyFlatSUPaste,
    buildFlatSURowsFromTree,
    createFlatSURow,
    formatFlatSUTSV,
    parseDelimitedSURows,
    parseXlsxSURows,
    planFlatSUSaveOperations,
    validateFlatSURows,
    type FlatSURow,
    type ParsedSUImportResult,
  } from './flatSUTable';

  interface Props {
    effectiveContextId: string;
    suTree: SUPlotTree | null;
    activeSuLabel: string;
    port: ClassificationBackendPort;
    mutating: boolean;
    dirty?: boolean;
    onOpenDialog: (dialog: 'new_su' | 'save_su_as' | 'su_from_env') => void;
    onMutatingChange: (v: boolean) => void;
    onError: (msg: string) => void;
    onStatus: (msg: string) => void;
    onActivated: (cid: string, st: unknown) => void;
    onReloadSU: () => Promise<void>;
    onOpenPlot?: (plotNumber: string) => void;
  }

  let {
    effectiveContextId,
    suTree,
    activeSuLabel,
    port,
    mutating,
    dirty = $bindable(false),
    onOpenDialog,
    onMutatingChange,
    onError,
    onStatus,
    onActivated,
    onReloadSU,
    onOpenPlot,
  }: Props = $props();

  const ROW_HEIGHT = 28;
  const MAX_UNDO_DEPTH = 40;

  let includeUnassignedPlots = $state(false);
  let searchFilter = $state('');
  let originalSuRows = $state<FlatSURow[]>([]);
  let draftRows = $state<FlatSURow[]>([]);
  let undoStack = $state<FlatSURow[][]>([]);
  let lastHydratedSignature = '';

  // Selection & virtual scroll state
  let activeCell = $state<{ row: number; col: number } | null>(null);
  let selectionAnchor = $state<{ row: number; col: number } | null>(null);
  let selectionRange = $state<GridSelectionRange | null>(null);
  let isMouseSelecting = $state(false);
  let scrollTop = $state(0);
  let viewportHeight = $state(440);
  let viewportEl = $state<HTMLDivElement | null>(null);

  // Excel / CSV Import drawer state
  let importOpen = $state(false);
  let importFileName = $state('');
  let importFileBuffer = $state.raw<ArrayBuffer | null>(null);
  let importParsed = $state.raw<ParsedSUImportResult | null>(null);
  let importSheetIndex = $state(0);
  let importTargetMode = $state<'merge' | 'replace' | 'new_table'>('merge');
  let importNewTableName = $state('');
  let importBusy = $state(false);
  let importError = $state('');

  const hasActiveSU = $derived(Boolean(suTree?.su && suTree.su !== 'None'));
  const readOnly = $derived(IS_WEB_READONLY || !hasActiveSU);

  const envPlotSet = $derived.by(() => {
    const set = new Set<string>();
    if (!suTree) return set;
    for (const u of suTree.units ?? []) {
      for (const p of u.plots ?? []) if (p.inProjectEnv) set.add(p.plotNumber);
    }
    for (const p of suTree.unassignedPlots ?? []) {
      if (p.inProjectEnv) set.add(p.plotNumber);
    }
    return set;
  });

  const originalMap = $derived.by(() => {
    const map = new Map<string, string>();
    for (const r of originalSuRows) {
      if (r.presentInSu && r.plotNumber.trim()) {
        map.set(r.plotNumber.trim(), r.siteUnit.trim());
      }
    }
    return map;
  });

  function treeSignature(tree: SUPlotTree | null, includeUnassigned: boolean): string {
    if (!tree) return '';
    return `${tree.contextId}|${tree.su}|${tree.totalAssigned}|${tree.totalUnassigned}|${tree.units.length}|${tree.orphanPlots.length}|${includeUnassigned}`;
  }

  $effect(() => {
    const sig = treeSignature(suTree, includeUnassignedPlots);
    if (!sig || sig === lastHydratedSignature) return;
    if (untrack(() => dirty) && lastHydratedSignature.startsWith(`${suTree?.contextId ?? ''}|${suTree?.su ?? ''}|`)) {
      return;
    }
    lastHydratedSignature = sig;
    const base = buildFlatSURowsFromTree(suTree, includeUnassignedPlots);
    originalSuRows = base.map((r) => ({ ...r }));
    draftRows = base.map((r) => ({ ...r }));
    undoStack = [];
    selectionAnchor = null;
    selectionRange = null;
    activeCell = null;
  });

  const validation = $derived(validateFlatSURows(draftRows));
  const savePlan = $derived(planFlatSUSaveOperations(originalSuRows, draftRows));
  const hasRowDifferences = $derived(savePlan.totalChangedPlots > 0 || !validation.valid);

  $effect(() => {
    dirty = hasRowDifferences;
  });

  const filteredEntries = $derived.by(() => {
    const q = searchFilter.trim().toLowerCase();
    const out: Array<{ row: FlatSURow; fullIndex: number }> = [];
    for (let i = 0; i < draftRows.length; i++) {
      const r = draftRows[i];
      if (!q || r.plotNumber.toLowerCase().includes(q) || r.siteUnit.toLowerCase().includes(q)) {
        out.push({ row: r, fullIndex: i });
      }
    }
    return out;
  });

  const virtualSlice = $derived(
    computeVirtualWindow(scrollTop, viewportHeight, ROW_HEIGHT, filteredEntries.length, 10)
  );
  const visibleEntries = $derived(filteredEntries.slice(virtualSlice.startIndex, virtualSlice.endIndex));

  function pushUndoSnapshot() {
    const snapshot = draftRows.map((r) => ({ ...r }));
    undoStack = [...undoStack.slice(-(MAX_UNDO_DEPTH - 1)), snapshot];
  }

  function undoLocalEdit() {
    if (undoStack.length === 0) return;
    const prev = undoStack[undoStack.length - 1];
    undoStack = undoStack.slice(0, -1);
    draftRows = prev.map((r) => ({ ...r }));
    onStatus('Undid last Flat SU Table edit.');
  }

  function discardAllDrafts() {
    draftRows = originalSuRows.map((r) => ({ ...r }));
    undoStack = [];
    selectionAnchor = null;
    selectionRange = null;
    onError('');
    onStatus('Discarded unsaved Flat SU Table edits.');
  }

  function focusCell(viewRowIdx: number, colIdx: number, extendSelection = false) {
    activeCell = { row: viewRowIdx, col: colIdx };
    selectionAnchor = extendSelection && selectionAnchor ? selectionAnchor : { row: viewRowIdx, col: colIdx };
    selectionRange = {
      startRow: selectionAnchor.row,
      endRow: viewRowIdx,
      startCol: selectionAnchor.col,
      endCol: colIdx,
    };
    if (viewportEl) {
      const topTarget = viewRowIdx * ROW_HEIGHT;
      if (topTarget < viewportEl.scrollTop) viewportEl.scrollTop = topTarget;
      else if (topTarget + ROW_HEIGHT > viewportEl.scrollTop + viewportEl.clientHeight - 36) {
        viewportEl.scrollTop = topTarget + ROW_HEIGHT - viewportEl.clientHeight + 44;
      }
    }
    queueMicrotask(() => {
      const el = viewportEl?.querySelector<HTMLInputElement>(
        `input[data-flatsu-row="${viewRowIdx}"][data-flatsu-col="${colIdx}"]`
      );
      el?.focus();
      if (!extendSelection) el?.select();
    });
  }

  function addEmptyRow(focusNew = true) {
    if (readOnly) return;
    pushUndoSnapshot();
    draftRows = [...draftRows, createFlatSURow('', '', false, false)];
    if (focusNew) {
      searchFilter = '';
      const targetRow = draftRows.length - 1;
      queueMicrotask(() => focusCell(targetRow, 0, false));
    }
  }

  function deleteRowAt(fullIndex: number) {
    if (readOnly) return;
    pushUndoSnapshot();
    draftRows = draftRows.filter((_, i) => i !== fullIndex);
  }

  function updateCell(fullIndex: number, colIdx: number, value: string) {
    if (readOnly) return;
    const prev = draftRows[fullIndex];
    if (!prev) return;
    const current = colIdx === 0 ? prev.plotNumber : prev.siteUnit;
    if (current === value) return;
    pushUndoSnapshot();
    const updated: FlatSURow =
      colIdx === 0
        ? { ...prev, plotNumber: value, inProjectEnv: envPlotSet.has(value.trim()) }
        : { ...prev, siteUnit: value };
    draftRows = draftRows.map((r, i) => (i === fullIndex ? updated : r));
  }

  function handleCellKeyDown(event: KeyboardEvent, viewRowIdx: number, colIdx: number) {
    if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 'z') {
      if (!readOnly && undoStack.length > 0) {
        event.preventDefault();
        undoLocalEdit();
      }
      return;
    }
    if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 's') {
      event.preventDefault();
      if (!readOnly && !mutating && validation.valid && savePlan.totalChangedPlots > 0) {
        void saveFlatSUTable();
      }
      return;
    }
    if ((event.key === 'Delete' || event.key === 'Backspace') && !readOnly && selectionRange) {
      const norm = normalizeGridRange(selectionRange);
      if (norm.endRow > norm.startRow || norm.endCol > norm.startCol) {
        event.preventDefault();
        pushUndoSnapshot();
        const visibleRows = filteredEntries.map((e) => e.row);
        const { nextRows, clearedCells } = applyFlatSUCut(visibleRows, norm);
        if (searchFilter.trim() === '') {
          draftRows = nextRows;
        } else {
          const clearedIndices = new Set<number>();
          const mapByFull = new Map<number, FlatSURow>();
          for (let r = norm.startRow; r <= norm.endRow && r < filteredEntries.length; r++) {
            const fullIdx = filteredEntries[r].fullIndex;
            const updated = { ...draftRows[fullIdx] };
            for (let c = norm.startCol; c <= norm.endCol && c <= 1; c++) {
              if (c === 0) updated.plotNumber = '';
              else updated.siteUnit = '';
            }
            if (norm.startCol === 0 && norm.endCol >= 1 && !updated.plotNumber && !updated.siteUnit) {
              clearedIndices.add(fullIdx);
            } else {
              mapByFull.set(fullIdx, updated);
            }
          }
          draftRows = draftRows.map((r, i) => mapByFull.get(i) ?? r).filter((_, i) => !clearedIndices.has(i));
        }
        onStatus(`Cleared ${clearedCells} cell(s).`);
        return;
      }
    }
    if (event.key === 'Enter' || event.key === 'Tab') {
      if (
        event.key === 'Enter' &&
        !event.shiftKey &&
        !readOnly &&
        viewRowIdx === filteredEntries.length - 1 &&
        !searchFilter.trim()
      ) {
        event.preventDefault();
        addEmptyRow(true);
        return;
      }
      const next = computeNextGridCell(
        { row: viewRowIdx, col: colIdx },
        event.key,
        event.shiftKey,
        filteredEntries.length,
        2
      );
      if (next) {
        event.preventDefault();
        focusCell(next.row, next.col, false);
      }
      return;
    }
    if (
      event.key === 'ArrowUp' ||
      event.key === 'ArrowDown' ||
      event.key === 'ArrowLeft' ||
      event.key === 'ArrowRight'
    ) {
      const el = event.currentTarget as HTMLInputElement | null;
      if (
        !shouldNavigateOnArrowKey(
          event.key,
          el?.selectionStart ?? null,
          el?.selectionEnd ?? null,
          el?.value.length ?? 0
        )
      ) {
        return;
      }
      const next = computeNextGridCell(
        { row: viewRowIdx, col: colIdx },
        event.key,
        event.shiftKey,
        filteredEntries.length,
        2
      );
      if (next) {
        event.preventDefault();
        focusCell(next.row, next.col, event.shiftKey);
      }
    }
  }

  function handleCopy(event: ClipboardEvent) {
    if (!selectionRange || !event.clipboardData) return;
    const norm = normalizeGridRange(selectionRange);
    const isMulti = norm.endRow > norm.startRow || norm.endCol > norm.startCol;
    const targetInput = event.target instanceof HTMLInputElement ? event.target : null;
    const hasPartialTextSelection =
      !isMulti &&
      targetInput !== null &&
      targetInput.selectionStart !== null &&
      targetInput.selectionEnd !== null &&
      targetInput.selectionStart !== targetInput.selectionEnd &&
      (targetInput.selectionStart > 0 || targetInput.selectionEnd < targetInput.value.length);
    if (hasPartialTextSelection) return;

    const viewRows = filteredEntries.map((e) => e.row);
    const tsv = formatFlatSUTSV(viewRows, norm);
    event.preventDefault();
    event.clipboardData.setData('text/plain', tsv);
    const rowCount = norm.endRow - norm.startRow + 1;
    const colCount = norm.endCol - norm.startCol + 1;
    onStatus(`Copied ${rowCount} x ${colCount} cell(s) to clipboard (Excel TSV format).`);
  }

  function handleCut(event: ClipboardEvent) {
    if (readOnly || !selectionRange || !event.clipboardData) return;
    const norm = normalizeGridRange(selectionRange);
    const isMulti = norm.endRow > norm.startRow || norm.endCol > norm.startCol;
    const targetInput = event.target instanceof HTMLInputElement ? event.target : null;
    const hasPartialTextSelection =
      !isMulti &&
      targetInput !== null &&
      targetInput.selectionStart !== null &&
      targetInput.selectionEnd !== null &&
      targetInput.selectionStart !== targetInput.selectionEnd &&
      (targetInput.selectionStart > 0 || targetInput.selectionEnd < targetInput.value.length);
    if (hasPartialTextSelection) return;

    event.preventDefault();
    pushUndoSnapshot();
    const viewRows = filteredEntries.map((e) => e.row);
    const { tsv, nextRows, clearedCells } = applyFlatSUCut(viewRows, norm);
    event.clipboardData.setData('text/plain', tsv);

    if (searchFilter.trim() === '') {
      draftRows = nextRows;
    } else {
      const removedFull = new Set<number>();
      const updatedByFull = new Map<number, FlatSURow>();
      for (let r = norm.startRow; r <= norm.endRow && r < filteredEntries.length; r++) {
        const fullIdx = filteredEntries[r].fullIndex;
        const copy = { ...draftRows[fullIdx] };
        for (let c = norm.startCol; c <= norm.endCol && c <= 1; c++) {
          if (c === 0) copy.plotNumber = '';
          else copy.siteUnit = '';
        }
        if (norm.startCol === 0 && norm.endCol >= 1 && !copy.plotNumber && !copy.siteUnit) {
          removedFull.add(fullIdx);
        } else {
          updatedByFull.set(fullIdx, copy);
        }
      }
      draftRows = draftRows.map((r, i) => updatedByFull.get(i) ?? r).filter((_, i) => !removedFull.has(i));
    }
    onStatus(`Cut ${clearedCells} cell(s) to clipboard (Excel TSV format).`);
  }

  function handlePasteIntoCell(event: ClipboardEvent, viewRowIdx: number, colIdx: number) {
    if (readOnly || !event.clipboardData) return;
    const rawText = event.clipboardData.getData('text/plain');
    if (!rawText) return;
    const hasTabular = rawText.includes('\t') || rawText.includes('\n') || rawText.includes('\r');
    const norm = selectionRange ? normalizeGridRange(selectionRange) : null;
    const isMultiSelection = norm !== null && (norm.endRow > norm.startRow || norm.endCol > norm.startCol);

    if (!hasTabular && !isMultiSelection) return;

    event.preventDefault();
    pushUndoSnapshot();

    if (!hasTabular && isMultiSelection && norm) {
      // Fill single clipboard value across selected range
      const val = rawText.trim();
      const mapByFull = new Map<number, FlatSURow>();
      let count = 0;
      for (let r = norm.startRow; r <= norm.endRow && r < filteredEntries.length; r++) {
        const fullIdx = filteredEntries[r].fullIndex;
        const copy = { ...(mapByFull.get(fullIdx) ?? draftRows[fullIdx]) };
        for (let c = norm.startCol; c <= norm.endCol && c <= 1; c++) {
          if (c === 0) {
            copy.plotNumber = val;
            copy.inProjectEnv = envPlotSet.has(val);
          } else {
            copy.siteUnit = val;
          }
          count++;
        }
        mapByFull.set(fullIdx, copy);
      }
      draftRows = draftRows.map((r, i) => mapByFull.get(i) ?? r);
      onStatus(`Filled ${count} cell(s) from clipboard. Click Save SU Table to apply.`);
      return;
    }

    const matrix = parseTSVClipboard(rawText);
    if (matrix.length === 0) return;

    const fullAnchorRow = filteredEntries[viewRowIdx]?.fullIndex ?? draftRows.length;
    if (searchFilter.trim() !== '') {
      searchFilter = '';
    }
    const result = applyFlatSUPaste(draftRows, fullAnchorRow, colIdx, matrix, envPlotSet);
    draftRows = result.nextRows;
    selectionRange = {
      startRow: fullAnchorRow,
      endRow: result.endRow,
      startCol: colIdx,
      endCol: result.endCol,
    };
    onStatus(
      `Pasted ${result.appliedCells} cell(s)${result.appendedRows > 0 ? ` (${result.appendedRows} row(s) added)` : ''} from clipboard. Click Save SU Table to apply.`
    );
  }

  async function copyEntireTableToClipboard() {
    const rowsToCopy = filteredEntries.map((e) => e.row);
    const body =
      rowsToCopy.length > 0
        ? formatFlatSUTSV(rowsToCopy, { startRow: 0, endRow: rowsToCopy.length - 1, startCol: 0, endCol: 1 })
        : '';
    const tsv = `PlotNumber\tSiteUnit${body ? `\n${body}` : ''}`;
    try {
      await navigator.clipboard.writeText(tsv);
      onStatus(`Copied ${rowsToCopy.length} row(s) with headers to clipboard for Excel.`);
    } catch (err) {
      onError(`Clipboard copy failed: ${formatError(err)}`);
    }
  }

  async function handleImportFileSelected(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    importBusy = true;
    importError = '';
    importFileName = file.name;
    importSheetIndex = 0;
    try {
      const lower = file.name.toLowerCase();
      if (lower.endsWith('.xlsx')) {
        const buf = await file.arrayBuffer();
        importFileBuffer = buf;
        importParsed = await parseXlsxSURows(buf, 0);
      } else {
        importFileBuffer = null;
        const text = await file.text();
        importParsed = parseDelimitedSURows(text);
      }
      if (!importNewTableName.trim()) {
        const stem = file.name
          .replace(/\.[^.]+$/, '')
          .replace(/[^A-Za-z0-9_]/g, '_')
          .replace(/^[^A-Za-z]+/, 'SU_');
        importNewTableName = stem.slice(0, 31) || 'ImportedSU';
      }
      if (importParsed.rows.length === 0) {
        importError = 'No PlotNumber / SiteUnit rows were found in this file.';
      }
    } catch (err) {
      importParsed = null;
      importError = formatError(err);
    } finally {
      importBusy = false;
    }
  }

  async function handleChangeImportSheet(nextIndex: number) {
    if (!importFileBuffer) return;
    importSheetIndex = nextIndex;
    importBusy = true;
    importError = '';
    try {
      importParsed = await parseXlsxSURows(importFileBuffer, nextIndex);
      if (importParsed.rows.length === 0) {
        importError = 'Selected worksheet does not contain PlotNumber / SiteUnit rows.';
      }
    } catch (err) {
      importError = formatError(err);
    } finally {
      importBusy = false;
    }
  }

  async function commitFlatSUPlan(targetContextId: string, plan: ReturnType<typeof planFlatSUSaveOperations>) {
    let totalSaved = 0;
    if (plan.removePlots.length > 0) {
      const res = await port.assignPlotsToSiteUnit(targetContextId, {
        plotNumbers: plan.removePlots,
        targetSiteUnit: null,
        removeFromSuWhenUnassigned: true,
      });
      totalSaved += res.changedPlots;
    }
    if (plan.clearPlots.length > 0) {
      const res = await port.assignPlotsToSiteUnit(targetContextId, {
        plotNumbers: plan.clearPlots,
        targetSiteUnit: null,
        removeFromSuWhenUnassigned: false,
      });
      totalSaved += res.changedPlots;
    }
    for (const batch of plan.assignments) {
      const res = await port.assignPlotsToSiteUnit(targetContextId, {
        plotNumbers: batch.plotNumbers,
        targetSiteUnit: batch.siteUnit,
        removeFromSuWhenUnassigned: false,
      });
      totalSaved += res.changedPlots;
    }
    return totalSaved;
  }

  async function applyImportToTable() {
    if (IS_WEB_READONLY || !importParsed || importParsed.rows.length === 0) return;

    if (importTargetMode === 'new_table') {
      const cleanName = importNewTableName.trim();
      if (!cleanName) {
        importError = 'Enter a name for the new Site Unit table.';
        return;
      }
      const stagedNewRows: FlatSURow[] = importParsed.rows.map((r) =>
        createFlatSURow(r.plotNumber, r.siteUnit, false, envPlotSet.has(r.plotNumber))
      );
      const v = validateFlatSURows(stagedNewRows);
      if (!v.valid) {
        importError = v.summaryError;
        return;
      }
      onMutatingChange(true);
      onError('');
      importError = '';
      try {
        const created = await port.createSUTable(effectiveContextId, {
          name: cleanName,
          destination: 'project',
          filePath: '',
          populateAllProjectPlots: false,
          seedFromUserSiteUnit: false,
          activate: true,
        });
        const nextCtxId = created.activated ? created.contextId : effectiveContextId;
        const plan = planFlatSUSaveOperations([], stagedNewRows);
        const saved = await commitFlatSUPlan(nextCtxId, plan);
        if (created.activated) {
          onActivated(created.contextId, created.newState);
        }
        importOpen = false;
        importParsed = null;
        importFileBuffer = null;
        lastHydratedSignature = '';
        dirty = false;
        onStatus(`Created ${created.tableName} and imported ${saved} plot assignment(s) from ${importFileName}.`);
        await onReloadSU();
      } catch (err) {
        importError = `Import into new SU table failed: ${formatError(err)}`;
        onError(importError);
      } finally {
        onMutatingChange(false);
      }
      return;
    }

    if (!hasActiveSU) {
      importError = 'Select or create an active SU table first, or choose "Create new SU table".';
      return;
    }

    pushUndoSnapshot();
    if (importTargetMode === 'replace') {
      draftRows = importParsed.rows.map((r) =>
        createFlatSURow(r.plotNumber, r.siteUnit, originalMap.has(r.plotNumber), envPlotSet.has(r.plotNumber))
      );
    } else {
      // Merge into existing rows by literal PlotNumber
      const merged = draftRows.map((r) => ({ ...r }));
      const idxByPlot = new Map<string, number>();
      merged.forEach((r, idx) => {
        const key = r.plotNumber.trim();
        if (key) idxByPlot.set(key, idx);
      });
      for (const item of importParsed.rows) {
        const existingIdx = idxByPlot.get(item.plotNumber);
        if (existingIdx !== undefined) {
          merged[existingIdx] = { ...merged[existingIdx], siteUnit: item.siteUnit };
        } else {
          idxByPlot.set(item.plotNumber, merged.length);
          merged.push(createFlatSURow(item.plotNumber, item.siteUnit, false, envPlotSet.has(item.plotNumber)));
        }
      }
      draftRows = merged;
    }
    searchFilter = '';
    importOpen = false;
    onStatus(
      `Staged ${importParsed.rows.length} row(s) from ${importFileName} (${importTargetMode === 'replace' ? 'replace' : 'merge'}). Review and click Save SU Table.`
    );
  }

  async function saveFlatSUTable() {
    if (readOnly || mutating) return;
    if (!validation.valid) {
      onError(validation.summaryError);
      return;
    }
    if (savePlan.totalChangedPlots === 0) {
      onStatus('No Site Unit changes to save.');
      return;
    }
    onMutatingChange(true);
    onError('');
    try {
      const saved = await commitFlatSUPlan(effectiveContextId, savePlan);
      lastHydratedSignature = '';
      dirty = false;
      undoStack = [];
      onStatus(
        `Saved ${saved} plot assignment change(s) to ${activeSuLabel}_SU.${
          savePlan.ignoredNewBlankUnitRows > 0
            ? ` (${savePlan.ignoredNewBlankUnitRows} new row(s) without a SiteUnit code were not inserted.)`
            : ''
        }`
      );
      await onReloadSU();
    } catch (err) {
      onError(`Save Flat SU Table failed: ${formatError(err)}`);
    } finally {
      onMutatingChange(false);
    }
  }
</script>

<svelte:window onmouseup={() => (isMouseSelecting = false)} />

<section
  class="vpro-flatsu-pane"
  data-flat-su-table
  aria-label={readOnly ? 'Read-Only Flat Site Unit Table' : 'Editable Flat Site Unit Table'}
>
  <div class="vpro-cls-subtoolbar">
    <div class="vpro-flatsu-left-tools">
      <input
        type="search"
        class="vpro-cls-filter vpro-flatsu-search"
        aria-label="Filter Flat SU rows by PlotNumber or SiteUnit"
        placeholder="Filter PlotNumber or SiteUnit..."
        bind:value={searchFilter}
      />
      <label class="vpro-flatsu-check">
        <input type="checkbox" bind:checked={includeUnassignedPlots} disabled={dirty} />
        <span>Show unassigned project plots</span>
      </label>
    </div>

    <div class="vpro-cls-actions">
      <button type="button" class="vpro-btn-secondary" onclick={() => void copyEntireTableToClipboard()}>
        Copy TSV
      </button>
      {#if !IS_WEB_READONLY}
        <button
          type="button"
          class="vpro-btn-secondary"
          data-flatsu-import-btn
          disabled={mutating}
          onclick={() => {
            importOpen = !importOpen;
            importError = '';
          }}
        >
          {importOpen ? 'Close Import' : 'Import from Excel / CSV'}
        </button>
        {#if !hasActiveSU}
          <button type="button" class="vpro-btn-primary" onclick={() => onOpenDialog('new_su')}> New SU Table </button>
        {:else}
          <button type="button" class="vpro-btn-secondary" disabled={mutating} onclick={() => addEmptyRow(true)}>
            + Add Row
          </button>
          <button
            type="button"
            class="vpro-btn-secondary"
            disabled={undoStack.length === 0 || mutating}
            onclick={undoLocalEdit}
          >
            Undo ({undoStack.length})
          </button>
          <button type="button" class="vpro-btn-secondary" disabled={!dirty || mutating} onclick={discardAllDrafts}>
            Discard
          </button>
          <button
            type="button"
            class="vpro-btn-primary"
            data-flatsu-save-btn
            disabled={!dirty || !validation.valid || savePlan.totalChangedPlots === 0 || mutating}
            onclick={() => void saveFlatSUTable()}
          >
            {mutating ? 'Saving...' : `Save SU Table (${savePlan.totalChangedPlots})`}
          </button>
        {/if}
      {/if}
    </div>
  </div>

  {#if !IS_WEB_READONLY && importOpen}
    <section
      class="vpro-cls-dialog vpro-flatsu-import-panel"
      data-flatsu-import-panel
      aria-label="Import SU Table from Excel or CSV"
    >
      <h3>Import Site Unit Table from Excel (.xlsx) or CSV / TSV</h3>
      <p class="vpro-cls-muted">
        Provide a 2-column file (<code>PlotNumber</code>, <code>SiteUnit</code>). Leading-zero plot numbers (such as
        <code>00337</code>) are preserved as literal text.
      </p>
      <div class="vpro-cls-dialog-row">
        <label>
          <span>Excel (.xlsx) or CSV / TSV File</span>
          <input
            type="file"
            accept=".xlsx,.csv,.tsv,.txt"
            data-flatsu-file-input
            disabled={importBusy || mutating}
            onchange={(e) => void handleImportFileSelected(e)}
          />
        </label>

        {#if importParsed?.sheetNames && importParsed.sheetNames.length > 1}
          <label>
            <span>Worksheet</span>
            <select
              value={importSheetIndex}
              disabled={importBusy || mutating}
              onchange={(e) => void handleChangeImportSheet(Number(e.currentTarget.value))}
            >
              {#each importParsed.sheetNames as name, idx (name + idx)}
                <option value={idx}>{name}</option>
              {/each}
            </select>
          </label>
        {/if}

        <label>
          <span>Import Destination</span>
          <select bind:value={importTargetMode} disabled={importBusy || mutating}>
            {#if hasActiveSU}
              <option value="merge">Merge into active SU ({activeSuLabel}_SU)</option>
              <option value="replace">Replace active SU ({activeSuLabel}_SU)</option>
            {/if}
            <option value="new_table">Create new SU table in project</option>
          </select>
        </label>

        {#if importTargetMode === 'new_table'}
          <label>
            <span>New SU Table Name</span>
            <input
              type="text"
              class="mono"
              placeholder="e.g. Working2026"
              bind:value={importNewTableName}
              disabled={importBusy || mutating}
            />
          </label>
        {/if}
      </div>

      {#if importError}
        <p role="alert" class="vpro-cls-alert">{importError}</p>
      {/if}

      {#if importParsed && importParsed.rows.length > 0}
        <div class="vpro-flatsu-import-preview">
          <p class="vpro-cls-preview-note">
            Parsed <strong>{importParsed.rows.length}</strong> unique plot row(s) from <code>{importFileName}</code>
            {importParsed.headerDetected ? ' (header row detected)' : ''}
            {#if importParsed.duplicatePlotNumbers.length > 0}
              · {importParsed.duplicatePlotNumbers.length} duplicate plot(s) kept last value
            {/if}
          </p>
          <div class="vpro-flatsu-preview-chips">
            {#each importParsed.rows.slice(0, 6) as sample (sample.plotNumber)}
              <span class="vpro-cls-pill mono">{sample.plotNumber} -> {sample.siteUnit || '(blank)'}</span>
            {/each}
            {#if importParsed.rows.length > 6}
              <span class="vpro-cls-muted">+{importParsed.rows.length - 6} more</span>
            {/if}
          </div>
          <div class="vpro-cls-dialog-row">
            <button
              type="button"
              class="vpro-btn-primary"
              disabled={importBusy || mutating}
              onclick={() => void applyImportToTable()}
            >
              {importTargetMode === 'new_table'
                ? `Create & Import ${importParsed.rows.length} Row(s)`
                : `Stage ${importParsed.rows.length} Row(s) in Table`}
            </button>
            <button type="button" class="vpro-btn-secondary" onclick={() => (importOpen = false)}>Cancel</button>
          </div>
        </div>
      {/if}
    </section>
  {/if}

  {#if !validation.valid}
    <p role="alert" class="vpro-cls-alert">{validation.summaryError}</p>
  {/if}

  <p class="vpro-cls-counts">
    <strong>{filteredEntries.length}</strong> of <strong>{draftRows.length}</strong> Row(s) · Active Table:
    <strong class="mono">{hasActiveSU ? `${activeSuLabel}_SU` : 'None'}</strong>
    {#if !readOnly}
      · <span>Excel Cut/Copy/Paste supported (Ctrl+X / Ctrl+C / Ctrl+V)</span>
    {/if}
  </p>

  {#if !hasActiveSU && !IS_WEB_READONLY}
    <div class="vpro-cls-empty">
      No active Site Unit table is selected. Click <strong>New SU Table</strong> or
      <strong>Import from Excel / CSV</strong> (choose "Create new SU table") to begin.
    </div>
  {:else}
    <div
      class="vpro-flatsu-viewport"
      bind:this={viewportEl}
      bind:clientHeight={viewportHeight}
      oncopy={handleCopy}
      oncut={handleCut}
      onscroll={(e) => {
        scrollTop = e.currentTarget.scrollTop;
      }}
    >
      <table class="vpro-flatsu-table" role="grid" aria-rowcount={filteredEntries.length}>
        <thead>
          <tr>
            <th class="col-num">#</th>
            <th class="col-plot">PlotNumber</th>
            <th class="col-unit">SiteUnit</th>
            <th class="col-status">Status</th>
            {#if !readOnly || onOpenPlot}
              <th class="col-act">Action</th>
            {/if}
          </tr>
        </thead>
        <tbody>
          {#if virtualSlice.topSpacerPx > 0}
            <tr aria-hidden="true" style={`height:${virtualSlice.topSpacerPx}px;`}>
              <td colspan={!readOnly || onOpenPlot ? 5 : 4} class="vpro-flatsu-spacer"></td>
            </tr>
          {/if}

          {#each visibleEntries as entry, localIdx (entry.row.id)}
            {@const viewIdx = virtualSlice.startIndex + localIdx}
            {@const row = entry.row}
            {@const fullIdx = entry.fullIndex}
            {@const rowErr = validation.rowErrors[fullIdx] ?? ''}
            {@const origUnit = originalMap.get(row.plotNumber.trim())}
            {@const isModified =
              row.plotNumber.trim() !== '' &&
              (origUnit === undefined ? row.siteUnit.trim() !== '' : origUnit !== row.siteUnit.trim())}
            <tr
              class="vpro-flatsu-row"
              class:row-invalid={Boolean(rowErr)}
              class:row-dirty={isModified && !rowErr}
              style={`height:${ROW_HEIGHT}px;`}
            >
              <td class="col-num mono">{viewIdx + 1}</td>
              <td class="col-plot" class:selected={isCellInRange(viewIdx, 0, selectionRange)}>
                <input
                  type="text"
                  class="vpro-flatsu-input mono"
                  aria-label={`PlotNumber row ${viewIdx + 1}`}
                  data-flatsu-row={viewIdx}
                  data-flatsu-col={0}
                  maxlength={7}
                  value={row.plotNumber}
                  readonly={readOnly}
                  placeholder="e.g. 00337"
                  title={rowErr || 'Plot Number (text, up to 7 characters)'}
                  onfocus={() => {
                    activeCell = { row: viewIdx, col: 0 };
                    if (!selectionAnchor) selectionAnchor = { row: viewIdx, col: 0 };
                    if (!selectionRange) {
                      selectionRange = { startRow: viewIdx, endRow: viewIdx, startCol: 0, endCol: 0 };
                    }
                  }}
                  onmousedown={(e) => {
                    isMouseSelecting = true;
                    activeCell = { row: viewIdx, col: 0 };
                    if (!e.shiftKey || !selectionAnchor) selectionAnchor = { row: viewIdx, col: 0 };
                    selectionRange = {
                      startRow: selectionAnchor.row,
                      endRow: viewIdx,
                      startCol: selectionAnchor.col,
                      endCol: 0,
                    };
                  }}
                  onmouseenter={() => {
                    if (isMouseSelecting && selectionAnchor) {
                      selectionRange = {
                        startRow: selectionAnchor.row,
                        endRow: viewIdx,
                        startCol: selectionAnchor.col,
                        endCol: 0,
                      };
                    }
                  }}
                  oninput={(e) => updateCell(fullIdx, 0, e.currentTarget.value)}
                  onkeydown={(e) => handleCellKeyDown(e, viewIdx, 0)}
                  onpaste={(e) => handlePasteIntoCell(e, viewIdx, 0)}
                />
              </td>
              <td class="col-unit" class:selected={isCellInRange(viewIdx, 1, selectionRange)}>
                <input
                  type="text"
                  class="vpro-flatsu-input mono"
                  aria-label={`SiteUnit row ${viewIdx + 1}`}
                  data-flatsu-row={viewIdx}
                  data-flatsu-col={1}
                  value={row.siteUnit}
                  readonly={readOnly}
                  placeholder="e.g. CWHvm1/01"
                  title={rowErr || 'Site Unit code'}
                  onfocus={() => {
                    activeCell = { row: viewIdx, col: 1 };
                    if (!selectionAnchor) selectionAnchor = { row: viewIdx, col: 1 };
                    if (!selectionRange) {
                      selectionRange = { startRow: viewIdx, endRow: viewIdx, startCol: 1, endCol: 1 };
                    }
                  }}
                  onmousedown={(e) => {
                    isMouseSelecting = true;
                    activeCell = { row: viewIdx, col: 1 };
                    if (!e.shiftKey || !selectionAnchor) selectionAnchor = { row: viewIdx, col: 1 };
                    selectionRange = {
                      startRow: selectionAnchor.row,
                      endRow: viewIdx,
                      startCol: selectionAnchor.col,
                      endCol: 1,
                    };
                  }}
                  onmouseenter={() => {
                    if (isMouseSelecting && selectionAnchor) {
                      selectionRange = {
                        startRow: selectionAnchor.row,
                        endRow: viewIdx,
                        startCol: selectionAnchor.col,
                        endCol: 1,
                      };
                    }
                  }}
                  oninput={(e) => updateCell(fullIdx, 1, e.currentTarget.value)}
                  onkeydown={(e) => handleCellKeyDown(e, viewIdx, 1)}
                  onpaste={(e) => handlePasteIntoCell(e, viewIdx, 1)}
                />
              </td>
              <td class="col-status">
                {#if rowErr}
                  <span class="vpro-flatsu-tag err" title={rowErr}>Invalid</span>
                {:else if isModified}
                  <span class="vpro-flatsu-tag dirty">{origUnit === undefined ? 'New' : 'Edited'}</span>
                {:else if row.plotNumber.trim() && !envPlotSet.has(row.plotNumber.trim())}
                  <span class="vpro-flatsu-tag warn" title="PlotNumber is not in the active project's plot list">
                    Not in project
                  </span>
                {:else if row.siteUnit.trim() && isValidBECUnitMask(row.siteUnit)}
                  <span class="vpro-flatsu-tag ok">BEC</span>
                {/if}
              </td>
              {#if !readOnly || onOpenPlot}
                <td class="col-act">
                  <div class="vpro-flatsu-row-btns">
                    {#if onOpenPlot && row.plotNumber.trim() && envPlotSet.has(row.plotNumber.trim())}
                      <button
                        type="button"
                        class="vpro-btn-mini"
                        title={`Open Plot ${row.plotNumber} in FS882`}
                        onclick={() => onOpenPlot(row.plotNumber.trim())}
                      >
                        Form
                      </button>
                    {/if}
                    {#if !readOnly}
                      <button
                        type="button"
                        class="vpro-btn-mini"
                        title="Remove row from SU table"
                        onclick={() => deleteRowAt(fullIdx)}
                      >
                        Remove
                      </button>
                    {/if}
                  </div>
                </td>
              {/if}
            </tr>
          {/each}

          {#if virtualSlice.bottomSpacerPx > 0}
            <tr aria-hidden="true" style={`height:${virtualSlice.bottomSpacerPx}px;`}>
              <td colspan={!readOnly || onOpenPlot ? 5 : 4} class="vpro-flatsu-spacer"></td>
            </tr>
          {/if}

          {#if filteredEntries.length === 0}
            <tr>
              <td colspan={!readOnly || onOpenPlot ? 5 : 4} class="vpro-cls-empty">
                {draftRows.length === 0
                  ? 'No rows in this Site Unit table yet. Click "+ Add Row", paste from Excel, or use "Import from Excel / CSV".'
                  : 'No rows match your current filter.'}
              </td>
            </tr>
          {/if}
        </tbody>
      </table>
    </div>
  {/if}
</section>

<style>
  .vpro-flatsu-pane {
    display: flex;
    flex-direction: column;
    gap: 0.55rem;
    min-width: 0;
  }

  .vpro-flatsu-left-tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.55rem;
    flex: 1 1 260px;
    min-width: 0;
  }

  .vpro-flatsu-search {
    max-width: 260px;
  }

  .vpro-flatsu-check {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.78rem;
    color: var(--vpro-ink);
    white-space: nowrap;
  }

  .vpro-flatsu-import-panel {
    margin: 0;
  }

  .vpro-flatsu-import-preview {
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }

  .vpro-flatsu-preview-chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.3rem;
  }

  .vpro-flatsu-viewport {
    height: min(500px, calc(100dvh - 290px));
    min-height: 260px;
    overflow: auto;
    border: 1px solid var(--vpro-border);
    border-radius: 4px;
    background: var(--vpro-surface);
  }

  .vpro-flatsu-table {
    width: 100%;
    border-collapse: separate;
    border-spacing: 0;
    font-size: 0.8rem;
  }

  .vpro-flatsu-table thead th {
    position: sticky;
    top: 0;
    z-index: 2;
    background: var(--vpro-navy);
    color: var(--vpro-surface);
    border-bottom: 2px solid var(--vpro-gold);
    border-right: 1px solid var(--vpro-navy-dark);
    padding: 0.35rem 0.5rem;
    text-align: left;
    font-size: 0.76rem;
    font-weight: 600;
  }

  .vpro-flatsu-row td {
    padding: 0;
    border-right: 1px solid var(--vpro-border);
    border-bottom: 1px solid var(--vpro-border);
    background: var(--vpro-surface);
    vertical-align: middle;
  }

  .vpro-flatsu-row.row-dirty td {
    background: var(--vpro-warning-bg);
  }

  .vpro-flatsu-row.row-invalid td {
    background: var(--vpro-error-bg);
  }

  .vpro-flatsu-row td.selected {
    background: rgba(26, 90, 150, 0.14);
    box-shadow: inset 0 0 0 1px var(--vpro-info);
  }

  .vpro-flatsu-spacer {
    padding: 0;
    border: 0;
  }

  .col-num {
    width: 48px;
    text-align: right;
    padding: 0 0.45rem !important;
    color: var(--vpro-ink-secondary);
    font-size: 0.74rem;
  }

  td.col-num {
    background: var(--vpro-canvas) !important;
  }

  .col-plot {
    width: 150px;
  }

  .col-unit {
    min-width: 220px;
  }

  .col-status {
    width: 108px;
    padding: 0 0.4rem !important;
    white-space: nowrap;
  }

  .col-act {
    width: 112px;
    padding: 0 0.35rem !important;
    white-space: nowrap;
  }

  .vpro-flatsu-input {
    width: 100%;
    height: 27px;
    box-sizing: border-box;
    border: 0;
    padding: 0 0.45rem;
    background: transparent;
    color: var(--vpro-ink);
    font-size: 0.8rem;
  }

  .vpro-flatsu-input:focus {
    outline: 2px solid var(--vpro-navy);
    outline-offset: -2px;
    background: var(--vpro-surface);
  }

  .vpro-flatsu-row-btns {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }

  .vpro-flatsu-tag {
    display: inline-block;
    padding: 1px 5px;
    border-radius: 3px;
    font-size: 0.68rem;
    font-weight: 600;
  }

  .vpro-flatsu-tag.ok {
    background: rgba(46, 133, 64, 0.14);
    color: var(--vpro-forest);
  }

  .vpro-flatsu-tag.dirty {
    background: rgba(252, 186, 25, 0.35);
    color: var(--vpro-navy-dark);
  }

  .vpro-flatsu-tag.warn {
    background: var(--vpro-warning-bg);
    color: var(--vpro-warning-ink);
    border: 1px solid var(--vpro-warning-border);
  }

  .vpro-flatsu-tag.err {
    background: var(--vpro-error);
    color: var(--vpro-surface);
  }
</style>
