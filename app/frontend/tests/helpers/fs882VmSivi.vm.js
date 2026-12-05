function siviParentWriteOperation(op) {
  return runReviewedSiviOp({
    kind: 'parentWrite',
    operation: op,
    allowed: !(
      busy ||
      headerWorkflowBusy ||
      siviParentActionUnsaved ||
      siviProjectAssignmentUnsaved ||
      siviParentSharedUnsaved ||
      (op !== 'undo' && siviParentWriteEditingDisabled)
    ),
    getOwner: () => siviParentWriteSession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
function siviParentActionOperation(op) {
  return runReviewedSiviOp({
    kind: 'parentAction',
    operation: op,
    allowed: !(
      busy ||
      headerWorkflowBusy ||
      siviParentWriteUnsaved ||
      siviProjectAssignmentUnsaved ||
      siviParentSharedUnsaved ||
      (op !== 'undo' && siviParentActionEditingDisabled)
    ),
    getOwner: () => siviParentActionSession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
function siviProjectAssignmentOperation(op) {
  return runReviewedSiviOp({
    kind: 'projectAssignment',
    operation: op,
    allowed: !(
      busy ||
      headerWorkflowBusy ||
      siviParentWriteUnsaved ||
      siviParentActionUnsaved ||
      siviParentSharedUnsaved ||
      (op !== 'undo' && siviProjectAssignmentEditingDisabled)
    ),
    getOwner: () => siviProjectAssignmentSession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
function refreshSIVIParent(plot, peers) {
  return refreshSiviParentImpl({
    plot,
    siviContextId,
    activeContextId: $projectState?.contextId,
    peers,
    siviParentSession,
    getPlot: (cid, p) => reads.track(ContextService.GetPlot(cid, p)),
    applyRefreshedHeader: (header) => {
      draft = { ...header };
      original = structuredClone(header);
      activeLayerDepthRaw = null;
      dirty = false;
      headerValidation = {};
    },
    loadChildData,
  });
}
function siviParentSharedOperation(op) {
  return runReviewedSiviOp({
    kind: 'parentShared',
    operation: op,
    allowed: !(
      busy ||
      headerWorkflowBusy ||
      siviParentWriteUnsaved ||
      siviParentActionUnsaved ||
      siviProjectAssignmentUnsaved ||
      (op !== 'undo' && siviParentSharedEditingDisabled)
    ),
    getOwner: () => siviParentSharedSession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
async function showSIVIParentPanel() {
  if (!siviParentReviewEnabled || busy || headerWorkflowBusy || dirty || nonParentChildUnsaved || !siviParentSession) {
    error = 'SIVI parent requires a clean available owned plot and its parent-review gate.';
    return;
  }
  activeTab = 'siviParent';
  siviParentOpen = true;
  await loadSIVIParentOriginals();
}
async function loadSIVIParentOriginals() {
  const parent = siviParentSession;
  if (!parent) throw new Error('SIVI parent originals have no current owned session.');
  if (!parent.view().original && !(await parent.load())) return;
  if (siviParentSession !== parent) return;
  if (
    !siviParentWriteUnsaved &&
    !siviParentActionUnsaved &&
    !siviProjectAssignmentUnsaved &&
    !siviParentSharedUnsaved &&
    siviParentSourceSession &&
    !siviParentSourceView?.choices &&
    !siviParentSourceView?.error &&
    !siviParentSourceView?.authorityUnknown
  )
    await siviParentSourceSession.load();
}
function siviOperation(op) {
  return runReviewedSiviOp({
    kind: 'height',
    operation: op,
    allowed: !(
      siviHeightEnabled === false ||
      busy ||
      headerWorkflowBusy ||
      siviCoverUnsaved ||
      siviCombinedUnsaved ||
      siviCollectedUnsaved ||
      siviSpeciesUnsaved ||
      siviIdentityUnsaved ||
      (op !== 'undo' && siviEditingDisabled)
    ),
    getOwner: () => siviSession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
function siviCoverOperation(op) {
  return runReviewedSiviOp({
    kind: 'cover',
    operation: op,
    allowed: !(
      siviCoverEnabled === false ||
      busy ||
      headerWorkflowBusy ||
      siviUnsaved ||
      siviCombinedUnsaved ||
      siviCollectedUnsaved ||
      siviSpeciesUnsaved ||
      siviIdentityUnsaved ||
      heightUnsaved ||
      otherUnsaved ||
      soilUnsaved ||
      attributeUnsaved ||
      collectedUnsaved ||
      speciesUnsaved ||
      siviParentWriteUnsaved ||
      siviParentActionUnsaved ||
      siviProjectAssignmentUnsaved ||
      siviParentSharedUnsaved ||
      (op !== 'undo' && siviCoverEditingDisabled)
    ),
    getOwner: () => siviCoverSession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    onReading: (r) => {
      siviCoverReading = r;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
function stageSIVICoverCell(rowId, col, raw, nullValue) {
  runStageSivi({
    allowed: Boolean(siviCoverSession && !siviCoverEditingDisabled),
    guardMessage: 'Unlock the clean available parent before editing SIVI covers.',
    errorPrefix: 'SIVI cover ',
    failPrefix: 'SIVI cover draft failed; original/raw state retained',
    action: () => siviCoverSession.stage(rowId, col, raw, nullValue),
    readError: () => siviCoverSession.view().error,
    currentError: error,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
async function showSIVICoverPanel() {
  if (siviCoverPanelOpen) {
    siviCoverPanelOpen = false;
    return;
  }
  if (siviCoverEditingDisabled && !siviCoverUnsaved) {
    error = 'SIVI covers require a clean, unlocked available parent.';
    return;
  }
  siviPanelOpen = false;
  siviCoverPanelOpen = true;
  siviCombinedPanelOpen = false;
  siviCollectedPanelOpen = false;
  siviSpeciesPanelOpen = false;
  siviIdentityPanelOpen = false;
  if (!siviCoverView?.review && !siviCoverUnsaved) await siviCoverOperation('load');
}
function refreshSIVIChildEditors(plot, owner) {
  return refreshSiviChildEditorsImpl({
    plot,
    owner,
    siviCreationPending,
    siviDeletionPending,
    siviRestorationPending,
    siviCreationUndoPending,
    sessions: {
      height: siviSession,
      cover: siviCoverSession,
      combined: siviCombinedSession,
      collected: siviCollectedSession,
      species: siviSpeciesSession,
      identity: siviIdentitySession,
    },
    loadChildData,
  });
}
function refreshSIVILifecycleLists(owner) {
  return refreshSiviLifecycleListsImpl({
    owner,
    deletionSession: siviDeletionSession,
    restorationSession: siviRestorationSession,
    creationUndoSession: siviCreationUndoSession,
  });
}
function siviCreationOperation(operation, form) {
  return executeSiviCreationOpImpl({
    session: siviCreationSession,
    enabled: siviCreationEnabled,
    recoveryDisabled: siviCreationRecoveryDisabled,
    editingDisabled: siviCreationEditingDisabled,
    operation,
    form,
    getCurrentSession: () => siviCreationSession,
    setHostBusy: (b) => {
      siviCreationHostBusy = b;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    randomUUID: () => crypto.randomUUID(),
    refreshPeers: async (plot) => {
      await refreshSIVIChildEditors(plot, 'creation');
      await refreshSIVILifecycleLists('creation');
    },
  });
}
function stageSIVICreation(d) {
  try {
    if (!siviCreationSession || siviCreationEditingDisabled)
      throw new Error('Unlock the clean owned parent before correcting SIVI creation.');
    siviCreationSession.updateDraft(d);
    error = siviCreationSession.view().error;
    successMsg = null;
  } catch (cause) {
    error = `SIVI creation correction failed; retained draft unchanged: ${formatError(cause)}`;
  }
}
function siviLifecycleOperation(kind, operation, identity, form) {
  return executeSiviLifecycleOpImpl({
    kind,
    operation,
    identity,
    form,
    deletionSession: siviDeletionSession,
    restorationSession: siviRestorationSession,
    enabled: kind === 'deletion' ? siviDeletionEnabled : siviRestorationEnabled,
    recoveryDisabled: kind === 'deletion' ? siviDeletionRecoveryDisabled : siviRestorationRecoveryDisabled,
    editingDisabled: kind === 'deletion' ? siviDeletionEditingDisabled : siviRestorationEditingDisabled,
    getCurrentSession: () => (kind === 'deletion' ? siviDeletionSession : siviRestorationSession),
    setHostBusy: (b) => {
      siviLifecycleHostBusy = b;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    randomUUID: () => crypto.randomUUID(),
    refreshPeers: async (plot, k) => {
      await refreshSIVIChildEditors(plot, k);
      await refreshSIVILifecycleLists(k);
    },
  });
}
function stageSIVILifecycle(kind, confirmed, action) {
  try {
    if (kind === 'deletion') {
      if (!siviDeletionSession || siviDeletionEditingDisabled)
        throw new Error('Unlock the clean owned parent before confirming deletion.');
      siviDeletionSession.confirm(confirmed);
      error = siviDeletionSession.view().error;
    } else {
      if (!siviRestorationSession || siviRestorationEditingDisabled)
        throw new Error('Unlock the clean owned parent before confirming restoration.');
      if (action) siviRestorationSession.choose(action);
      else siviRestorationSession.confirm(confirmed);
      error = siviRestorationSession.view().error;
    }
    successMsg = null;
  } catch (cause) {
    error = `SIVI ${kind} confirmation failed; retained review unchanged: ${formatError(cause)}`;
  }
}
function siviCreationUndoOperation(operation, historyId) {
  return executeSiviCreationUndoOpImpl({
    session: siviCreationUndoSession,
    enabled: siviCreationUndoEnabled,
    recoveryDisabled: siviCreationUndoRecoveryDisabled,
    editingDisabled: siviCreationUndoEditingDisabled,
    operation,
    historyId,
    getCurrentSession: () => siviCreationUndoSession,
    setHostBusy: (b) => {
      siviLifecycleHostBusy = b;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    randomUUID: () => crypto.randomUUID(),
    refreshPeers: async (plot) => {
      await refreshSIVIChildEditors(plot, 'creationUndo');
      await refreshSIVILifecycleLists('creationUndo');
    },
  });
}
function stageSIVICreationUndo(confirmed, action) {
  try {
    if (!siviCreationUndoSession || siviCreationUndoEditingDisabled)
      throw new Error('Unlock the clean owned parent before confirming creation Undo.');
    if (action) siviCreationUndoSession.choose(action);
    else siviCreationUndoSession.confirm(confirmed);
    error = siviCreationUndoSession.view().error;
    successMsg = null;
  } catch (cause) {
    error = `SIVI creation Undo confirmation failed; retained review unchanged: ${formatError(cause)}`;
  }
}
function siviCombinedOperation(op) {
  return runReviewedSiviOp({
    kind: 'combined',
    operation: op,
    allowed: !(
      siviCombinedEnabled === false ||
      busy ||
      headerWorkflowBusy ||
      siviUnsaved ||
      siviCoverUnsaved ||
      siviCollectedUnsaved ||
      siviSpeciesUnsaved ||
      siviIdentityUnsaved ||
      heightUnsaved ||
      otherUnsaved ||
      soilUnsaved ||
      attributeUnsaved ||
      collectedUnsaved ||
      speciesUnsaved ||
      siviParentWriteUnsaved ||
      siviParentActionUnsaved ||
      siviProjectAssignmentUnsaved ||
      siviParentSharedUnsaved ||
      (op !== 'undo' && siviCombinedEditingDisabled)
    ),
    getOwner: () => siviCombinedSession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    trackOwner: true,
    onReading: (r) => {
      siviCombinedReading = r;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
function stageSIVICombinedCell(rowId, col, raw, nullValue) {
  runStageSivi({
    allowed: Boolean(siviCombinedSession && !siviCombinedEditingDisabled),
    guardMessage: 'Unlock the clean available parent before editing combined SIVI rows.',
    errorPrefix: 'SIVI combined ',
    failPrefix: 'SIVI combined draft failed; original/raw state retained',
    action: () => siviCombinedSession.stage(rowId, col, raw, nullValue),
    readError: () => siviCombinedSession.view().error,
    currentError: error,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
async function showSIVICombinedPanel() {
  if (siviCombinedPanelOpen) {
    siviCombinedPanelOpen = false;
    return;
  }
  if (siviCombinedEditingDisabled && !siviCombinedUnsaved) {
    error = 'Combined SIVI rows require a clean, unlocked available parent.';
    return;
  }
  siviPanelOpen = false;
  siviCoverPanelOpen = false;
  siviCombinedPanelOpen = true;
  siviCollectedPanelOpen = false;
  siviSpeciesPanelOpen = false;
  siviIdentityPanelOpen = false;
  if (!siviCombinedView?.review && !siviCombinedUnsaved) await siviCombinedOperation('load');
}
function siviCollectedOperation(op) {
  return runReviewedSiviOp({
    kind: 'collected',
    operation: op,
    allowed: !(
      siviCollectedEnabled === false ||
      busy ||
      headerWorkflowBusy ||
      siviUnsaved ||
      siviCoverUnsaved ||
      siviCombinedUnsaved ||
      siviSpeciesUnsaved ||
      siviIdentityUnsaved ||
      heightUnsaved ||
      otherUnsaved ||
      soilUnsaved ||
      attributeUnsaved ||
      collectedUnsaved ||
      speciesUnsaved ||
      siviParentWriteUnsaved ||
      siviParentActionUnsaved ||
      siviProjectAssignmentUnsaved ||
      siviParentSharedUnsaved ||
      (op !== 'undo' && siviCollectedEditingDisabled)
    ),
    getOwner: () => siviCollectedSession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    trackOwner: true,
    onReading: (r) => {
      siviCollectedReading = r;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
function cycleSIVICollected(rowId) {
  runStageSivi({
    allowed: Boolean(siviCollectedSession && !siviCollectedEditingDisabled),
    guardMessage: 'Unlock the clean available parent before cycling SIVI Collected.',
    errorPrefix: 'SIVI Collected ',
    failPrefix: 'SIVI Collected cycle failed; original state retained',
    action: () => siviCollectedSession.cycle(rowId),
    readError: () => siviCollectedSession.view().error,
    currentError: error,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
async function showSIVICollectedPanel() {
  if (siviCollectedPanelOpen) {
    siviCollectedPanelOpen = false;
    return;
  }
  if (siviCollectedEditingDisabled && !siviCollectedUnsaved) {
    error = 'SIVI Collected requires a clean, unlocked available parent.';
    return;
  }
  siviPanelOpen = false;
  siviCoverPanelOpen = false;
  siviCombinedPanelOpen = false;
  siviCollectedPanelOpen = true;
  siviSpeciesPanelOpen = false;
  siviIdentityPanelOpen = false;
  if (!siviCollectedView?.review && !siviCollectedUnsaved) await siviCollectedOperation('load');
}
function siviSpeciesOperation(op) {
  return runReviewedSiviOp({
    kind: 'species',
    operation: op,
    allowed: !(
      siviSpeciesEnabled === false ||
      busy ||
      headerWorkflowBusy ||
      siviUnsaved ||
      siviCoverUnsaved ||
      siviCombinedUnsaved ||
      siviCollectedUnsaved ||
      siviIdentityUnsaved ||
      heightUnsaved ||
      otherUnsaved ||
      soilUnsaved ||
      attributeUnsaved ||
      collectedUnsaved ||
      speciesUnsaved ||
      siviParentWriteUnsaved ||
      siviParentActionUnsaved ||
      siviProjectAssignmentUnsaved ||
      siviParentSharedUnsaved ||
      (op !== 'undo' && siviSpeciesEditingDisabled)
    ),
    getOwner: () => siviSpeciesSession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    trackOwner: true,
    onReading: (r) => {
      siviSpeciesReading = r;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
function stageSIVISpecies(rowId, command, raw) {
  runStageSivi({
    allowed: Boolean(siviSpeciesSession && !siviSpeciesEditingDisabled),
    guardMessage: 'Unlock the clean available parent before editing SIVI Species.',
    errorPrefix: 'SIVI Species ',
    failPrefix: 'SIVI Species draft failed; original/raw state retained',
    action: () => siviSpeciesSession.stage(rowId, command, raw, false),
    readError: () => siviSpeciesSession.view().error,
    currentError: error,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
async function showSIVISpeciesPanel() {
  if (siviSpeciesPanelOpen) {
    siviSpeciesPanelOpen = false;
    return;
  }
  if (siviSpeciesEditingDisabled && !siviSpeciesUnsaved) {
    error = 'SIVI Species requires a clean, unlocked available parent.';
    return;
  }
  siviPanelOpen = false;
  siviCoverPanelOpen = false;
  siviCombinedPanelOpen = false;
  siviCollectedPanelOpen = false;
  siviSpeciesPanelOpen = true;
  siviIdentityPanelOpen = false;
  if (!siviSpeciesView?.review && !siviSpeciesUnsaved) await siviSpeciesOperation('load');
}
function siviIdentityOperation(op) {
  return runReviewedSiviOp({
    kind: 'identity',
    operation: op,
    allowed: !(
      siviIdentityEnabled === false ||
      busy ||
      headerWorkflowBusy ||
      siviUnsaved ||
      siviCoverUnsaved ||
      siviCombinedUnsaved ||
      siviCollectedUnsaved ||
      siviSpeciesUnsaved ||
      heightUnsaved ||
      otherUnsaved ||
      soilUnsaved ||
      attributeUnsaved ||
      collectedUnsaved ||
      speciesUnsaved ||
      siviParentWriteUnsaved ||
      siviParentActionUnsaved ||
      siviProjectAssignmentUnsaved ||
      siviParentSharedUnsaved ||
      (op !== 'undo' && siviIdentityEditingDisabled)
    ),
    getOwner: () => siviIdentitySession,
    retainAction: AuditRestoreAction.AuditRestoreRetain,
    pruneAction: AuditRestoreAction.AuditRestorePrune,
    trackOwner: true,
    onReading: (r) => {
      siviIdentityReading = r;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
function stageSIVIIdentity(rowId, raw, nullValue) {
  runStageSivi({
    allowed: Boolean(siviIdentitySession && !siviIdentityEditingDisabled),
    guardMessage: 'Unlock the clean available parent before editing SIVI IDs.',
    errorPrefix: 'SIVI ID ',
    failPrefix: 'SIVI ID draft failed; original/raw state retained',
    action: () => siviIdentitySession.stage(rowId, 'ID', raw, nullValue),
    readError: () => siviIdentitySession.view().error,
    currentError: error,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
  });
}
async function showSIVIIdentityPanel() {
  if (siviIdentityPanelOpen) {
    siviIdentityPanelOpen = false;
    return;
  }
  if (siviIdentityEditingDisabled && !siviIdentityUnsaved) {
    error = 'SIVI IDs require a clean, unlocked available parent.';
    return;
  }
  siviPanelOpen = false;
  siviCoverPanelOpen = false;
  siviCombinedPanelOpen = false;
  siviCollectedPanelOpen = false;
  siviSpeciesPanelOpen = false;
  siviIdentityPanelOpen = true;
  if (!siviIdentityView?.review && !siviIdentityUnsaved) await siviIdentityOperation('load');
}
