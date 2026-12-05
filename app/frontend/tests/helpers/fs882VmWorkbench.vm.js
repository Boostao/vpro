function setExtendedShrubs(next) {
  extendedShrubs = next;
  for (const s of [
    siviSession,
    siviCoverSession,
    siviCombinedSession,
    siviCollectedSession,
    siviSpeciesSession,
    siviIdentitySession,
  ])
    s?.presentation(next);
  if (next) vegetationMode = 'cover';
}
async function loadSubEditor(loader, label, onFailed) {
  const request = subEditorGeneration;
  try {
    return await loader();
  } catch (cause) {
    if (request === subEditorGeneration) {
      onFailed();
      error = `${label} could not load: ${formatError(cause)}`;
    }
    throw cause;
  }
}
function sourceEnter(event) {
  if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 's') {
    if (typeof metadataOpen !== 'undefined' && metadataOpen) return;
    event.preventDefault();
    if (!draft.locked && !busy && !headerWorkflowBusy && capabilitiesReady && (dirty || childUnsaved)) {
      void save();
    }
    return;
  }
  if (event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey && event.key.toLowerCase() === 'p') {
    if (twoPageOpen && twoPageScope === 'entry') return;
    event.preventDefault();
    fieldCardModalOpen = !fieldCardModalOpen;
    if (fieldCardModalOpen) fieldCardSplitOpen = false;
    return;
  }
  if (!sourceEnterEnabled || !container) return;
  try {
    navigateSourceEnter(event, container);
  } catch (cause) {
    error = `Source Enter navigation failed; drafts retained: ${formatError(cause)}`;
  }
}
function openNewChild(kind) {
  if (kind === 'other' ? otherEditingDisabled || otherUnsaved : soilEditingDisabled || soilUnsaved) {
    error = 'Save or cancel drafts and wait for an unlocked, available child workflow before adding a row.';
    return;
  }
  error = null;
  newChild = kind;
}
async function deleteSourceChild(name, id) {
  if (childEditingDisabled || (name.startsWith('Soil') && soilEditingDisabled)) {
    error = 'Save or cancel drafts and wait for an unlocked, available child workflow before deleting a row.';
    return;
  }
  if (!window.confirm(`Delete this ${name} record?`)) return;
  if (name.startsWith('SubVeg')) await childOperation(() => PlotService.DeleteVegRecord(draft.plotNumber, id));
  else if (name === 'SoilHumusXL') await childOperation(() => PlotService.DeleteHumusRecord(draft.plotNumber, id));
  else if (name === 'SoilMineralXL') await childOperation(() => PlotService.DeleteMineralRecord(draft.plotNumber, id));
  else if (name === 'SubOtherXL') await childOperation(() => PlotService.DeleteOtherRecord(draft.plotNumber, id));
  else error = `Deletion is not migrated for ${name}.`;
}
async function createChild(first, second) {
  const soilUnavailable =
    ordinarySoilUnavailable ?? (typeof historicalSoilUnavailable !== 'undefined' ? historicalSoilUnavailable : null);
  await createChildImpl({
    kind: newChild,
    first,
    second,
    plotNumber: typeof draft !== 'undefined' ? draft.plotNumber : '',
    soilUnavailable,
    setError: (e) => {
      error = e;
    },
    clearNewChild: () => {
      newChild = null;
    },
    childOperation: (op) => childOperation(op),
    SaveHumusRecord: (r) => PlotService.SaveHumusRecord(r),
    SaveMineralRecord: (r) => PlotService.SaveMineralRecord(r),
    SaveOtherRecord: (r) => PlotService.SaveOtherRecord(r),
  });
}
function stageSnowCoverRegime(raw) {
  if (
    (typeof arcticInputsDisabled !== 'undefined' ? arcticInputsDisabled : headerInputsDisabled) ||
    capabilities.snowCoverRegime !== true
  )
    return;
  const value = raw === '' ? null : raw;
  draft.snowCoverRegime = value;
  validateHeader(
    'snowCoverRegime',
    ordinaryTextError(
      { label: 'Snow cover regime', kind: 'text', maximum: 1 },
      value,
      original?.snowCoverRegime ?? null
    )
  );
  markDirty();
}
function stageActiveLayerDepth(raw) {
  if (
    (typeof arcticInputsDisabled !== 'undefined' ? arcticInputsDisabled : headerInputsDisabled) ||
    capabilities.activeLayerDepth !== true
  )
    return;
  activeLayerDepthRaw = raw;
  const cell = ordinaryNumberValue(
    { label: 'Active layer depth', kind: 'single' },
    raw,
    original?.activeLayerDepth ?? null
  );
  if (cell.error === null) draft.activeLayerDepth = cell.value;
  validateHeader('activeLayerDepth', cell.error);
  markDirty();
}
async function handleValidationJump(item) {
  activeTab = item.tab;
  if (item.tab === 'siviParent') siviParentOpen = true;
  await tick();
  focusValidationTarget(container, item);
}
function openSpeciesCodeCheck() {
  if (!codeCheckEnabled || childParentDisabled || childUnsaved || Object.keys(headerValidation).length > 0) {
    error = 'Finish or Undo existing drafts and unlock the available plot before reviewing species codes.';
    return;
  }
  codeCheckOpen = true;
  if (typeof codeCheckBusy !== 'undefined') codeCheckBusy = true;
  error = null;
  successMsg = null;
}
function canOpenProjectMetadata() {
  return twoPageOpen
    ? metadataEnabled &&
        twoPageScope === 'entry' &&
        Object.keys(headerValidation).length === 0 &&
        typeof twoPageEditor?.openMetadataEditor === 'function' &&
        Boolean(twoPageEditor.canOpenMetadataEditor?.())
    : metadataEnabled && !childParentDisabled && !childUnsaved && Object.keys(headerValidation).length === 0;
}
function openProjectMetadata() {
  if (!canOpenProjectMetadata()) {
    error = 'Finish or Undo existing drafts and unlock the available plot before reviewing project metadata.';
    return;
  }
  if (twoPageOpen) twoPageEditor?.openMetadataEditor?.();
  else {
    metadataOpen = true;
    if (typeof metadataBusy !== 'undefined') metadataBusy = true;
  }
  error = null;
  successMsg = null;
}
function canOpenMetadataInPlace() {
  return twoPageOpen && canOpenProjectMetadata();
}
function openTwoPageReview() {
  const project = $projectState?.activeProject;
  if (
    !project ||
    $projectState?.contextId !== siviContextId ||
    !twoPageReviewEnabled ||
    siviStandalone ||
    childParentDisabled ||
    childUnsaved ||
    Object.keys(headerValidation).length > 0
  ) {
    error = 'Finish or Undo existing drafts and unlock the available plot before reviewing two-page additional fields.';
    return;
  }
  twoPageEntryInitialForm = extendedShrubs ? 'FS882-8x6XL-CHARS' : 'FS882-8x6XL';
  twoPageScope = 'extra';
  twoPageProject = project;
  twoPageOpen = true;
  error = null;
  successMsg = null;
}
function openTwoPageCommonReview() {
  if (twoPageOpen) {
    error = 'Finish and close the current two-page field review before changing its scope.';
    return;
  }
  if (!twoPageCommonReviewEnabled) {
    error = 'Two-page common-field review is independently disabled.';
    return;
  }
  openTwoPageReview();
  if (twoPageOpen) twoPageScope = 'common';
}
function openTwoPageEntryReview() {
  if (twoPageOpen || !twoPageEntryReviewEnabled) {
    error = 'Complete-entry review is disabled or another two-page owner is still open.';
    return;
  }
  openTwoPageReview();
  if (twoPageOpen) twoPageScope = 'entry';
}
function refreshTwoPagePeers(scope) {
  return refreshTwoPagePeersImpl({
    scope,
    contextId,
    twoPageProject,
    plotNumber: draft.plotNumber,
    twoPageSessions,
    twoPageCommonSessions,
    twoPageEntrySessions,
    refreshParent: () =>
      refreshSIVIParent(draft.plotNumber, [
        siviParentWriteSession,
        siviParentActionSession,
        siviProjectAssignmentSession,
        siviParentSharedSession,
      ]),
  });
}
async function refreshProjectMetadata() {
  if (!siviParentSession?.view().original && !siviParentSession?.view().error) {
    await loadChildData(draft.plotNumber);
    return;
  }
  await refreshSIVIParent(draft.plotNumber, [
    siviParentWriteSession,
    siviParentActionSession,
    siviProjectAssignmentSession,
    siviParentSharedSession,
  ]);
  if (
    siviParentSourceSession &&
    (siviParentSourceSession.view().choices || siviParentSourceSession.view().error) &&
    !(await siviParentSourceSession.load())
  )
    throw new Error(
      siviParentSourceSession.view().error ?? 'ProjectID choices did not refresh after the metadata commit.'
    );
}
async function editSourceChild(name, id, column, raw) {
  if (ordinaryVegetationUnavailable && name.startsWith('SubVeg')) {
    error = ordinaryVegetationUnavailable;
    return;
  }
  const soilUnavailable =
    ordinarySoilUnavailable ?? (typeof historicalSoilUnavailable !== 'undefined' ? historicalSoilUnavailable : null);
  if (soilUnavailable && (name === 'SoilHumusXL' || name === 'SoilMineralXL')) {
    error = soilUnavailable;
    return;
  }
  try {
    if (name.startsWith('SubVeg') && column.toLowerCase() === 'species')
      throw new Error(
        'Species requires the source-list draft workflow; unrestricted source-grid edits are unavailable.'
      );
    await childOperation(
      buildDirectSourceChildWrite(name, id, column, raw, { vegList, humusList, mineralList, otherList }, PlotService)
    );
  } catch (cause) {
    error = `Child input failed: ${formatError(cause)}`;
  }
}
function childOperation(operation) {
  return childOperationImpl(
    {
      busy,
      headerWorkflowBusy,
      capabilitiesReady,
      locked: draft.locked,
      hasOriginal: Boolean(original),
      plotNumber: draft.plotNumber,
      dirty,
      childUnsaved,
      setBusy: (b) => {
        busy = b;
      },
      setError: (e) => {
        error = e;
      },
      appendError: (s) => {
        error = (error ?? '') + s;
      },
      setSuccess: (s) => {
        successMsg = s;
      },
      invalidateCapabilities: () => {
        capabilitiesReady = false;
      },
      loadChildData,
    },
    operation
  );
}
