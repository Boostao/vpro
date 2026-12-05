function newDraft() {
  return newEmptyFS882Draft();
}
async function load(p) {
  const blockedReason = firstMatch([
    [
      () => siviDeletionPending || siviRestorationPending || siviCreationUndoPending,
      'Finish the source deletion/restoration/creation Undo review or resolve its exact retained request before replacing the plot owner.',
    ],
    [
      () => siviCreationPending,
      'Finish SIVI creation or resolve its exact retained request before replacing the plot owner.',
    ],
    [
      () => pictureMetadataPending,
      'Finish or explicitly discard picture metadata drafts/recovery before replacing their plot owner.',
    ],
    [
      () =>
        Boolean(
          siviParentSharedSession &&
          (siviParentSharedSession.closeState().unsaved || siviParentSharedSession.closeState().busy)
        ),
      'Finish or explicitly Undo shared SIVI drafts/recovery before replacing their plot owner.',
    ],
    [
      () =>
        Boolean(
          siviProjectAssignmentSession &&
          (siviProjectAssignmentSession.closeState().unsaved || siviProjectAssignmentSession.closeState().busy)
        ),
      'Finish or explicitly Undo ProjectID selection/recovery before replacing its plot owner.',
    ],
    [
      () =>
        Boolean(
          siviParentActionSession &&
          (siviParentActionSession.closeState().unsaved || siviParentActionSession.closeState().busy)
        ),
      'Finish or explicitly Undo SIVI source-action drafts/recovery before replacing their plot owner.',
    ],
    [
      () =>
        Boolean(
          siviParentWriteSession &&
          (siviParentWriteSession.closeState().unsaved || siviParentWriteSession.closeState().busy)
        ),
      'Finish or explicitly Undo SIVI parent drafts/recovery before replacing their plot owner.',
    ],
    [
      () => Boolean(siviParentSourceView?.busy),
      'Wait for the current SIVI source operation before replacing its plot owner.',
    ],
    [
      () => Boolean(siviSession && (siviSession.closeState().unsaved || siviSession.closeState().busy)),
      'SIVI drafts or operations must finish or be explicitly undone before replacing their plot owner.',
    ],
    [
      () => Boolean(siviCoverSession && (siviCoverSession.closeState().unsaved || siviCoverSession.closeState().busy)),
      'SIVI cover drafts or operations must finish or be explicitly undone before replacing their plot owner.',
    ],
    [
      () =>
        Boolean(
          siviCombinedSession && (siviCombinedSession.closeState().unsaved || siviCombinedSession.closeState().busy)
        ),
      'Combined SIVI drafts or operations must finish or be explicitly undone before replacing their plot owner.',
    ],
    [
      () =>
        Boolean(
          siviCollectedSession && (siviCollectedSession.closeState().unsaved || siviCollectedSession.closeState().busy)
        ),
      'SIVI Collected drafts or operations must finish or be explicitly undone before replacing their plot owner.',
    ],
    [
      () =>
        Boolean(
          siviSpeciesSession && (siviSpeciesSession.closeState().unsaved || siviSpeciesSession.closeState().busy)
        ),
      'SIVI Species drafts or operations must finish or be explicitly undone before replacing their plot owner.',
    ],
    [
      () =>
        Boolean(
          siviIdentitySession && (siviIdentitySession.closeState().unsaved || siviIdentitySession.closeState().busy)
        ),
      'SIVI ID drafts or operations must finish or be explicitly undone before replacing their plot owner.',
    ],
  ]);
  if (blockedReason) {
    error = blockedReason;
    return;
  }
  for (const s of [
    siviParentSession,
    siviParentSourceSession,
    siviParentWriteSession,
    siviParentActionSession,
    siviProjectAssignmentSession,
    siviParentSharedSession,
    siviSession,
    siviCoverSession,
    siviCombinedSession,
    siviCollectedSession,
    siviSpeciesSession,
    siviIdentitySession,
  ])
    s?.dispose();
  siviParentSession = null;
  siviParentSourceSession = null;
  siviParentWriteSession = null;
  siviParentActionSession = null;
  siviProjectAssignmentSession = null;
  siviParentSharedSession = null;
  siviParentSharedRevision++;
  siviProjectAssignmentRevision++;
  siviParentActionRevision++;
  siviParentWriteRevision++;
  siviParentSourceRevision++;
  siviParentRevision++;
  siviParentOpen = false;
  if (activeTab === 'siviParent') activeTab = 'site';
  siviSession = null;
  siviCoverSession = null;
  siviCombinedSession = null;
  siviCollectedSession = null;
  siviSpeciesSession = null;
  siviIdentitySession = null;
  for (const r of [
    siviReads,
    siviCoverReads,
    siviCombinedReads,
    siviCollectedReads,
    siviSpeciesReads,
    siviIdentityReads,
  ])
    r.cancelAll();
  siviRevision++;
  siviCoverRevision++;
  siviCombinedRevision++;
  siviCollectedRevision++;
  siviSpeciesRevision++;
  siviIdentityRevision++;
  siviPanelOpen = false;
  siviCoverPanelOpen = false;
  siviCombinedPanelOpen = false;
  siviCollectedPanelOpen = false;
  siviSpeciesPanelOpen = false;
  siviIdentityPanelOpen = false;
  const request = ++loadRequest;
  reads.cancelAll();
  if (workingUnitSession.plot !== (p ?? '')) workingUnitSession.mode = null;
  workingUnitSession.plot = p ?? '';
  busy = true;
  error = null;
  capabilitiesReady = false;
  masterAllowed = false;
  heightDrafts = {};
  otherDrafts = {};
  soilDrafts = {};
  attributeDrafts = {};
  collectedDrafts = {};
  speciesDrafts = {};
  speciesChoices = {};
  deletionReview = null;
  creationDraft = null;
  creationChoices = null;
  personalDraft = null;
  savedPersonalCodes = [];
  vegList = [];
  vegetationReadUnavailable = null;
  historicalSoilUnavailable = null;
  humusList = [];
  mineralList = [];
  otherList = [];
  auditList = [];
  childCapabilities = { Veg: {}, Humus: {}, Mineral: {}, Other: {} };
  try {
    const [fields, res, masterPolicy] = await Promise.all([
      reads.track(PlotService.GetHeaderCapabilities()),
      p ? reads.track(PlotService.GetPlot(p)) : Promise.resolve(null),
      reads.track(PlotService.CanEditMasterBEC()),
    ]);
    if (request !== loadRequest) return;
    if (fields === null) throw new Error('Header capabilities were not returned.');
    capabilities = fields;
    masterAllowed = masterPolicy;
    if (p && !res) throw new Error(`Plot ${p} could not be loaded.`);
    if (p) await loadChildData(p);
    if (request !== loadRequest) return;
    if (res !== null) {
      draft = { ...res };
      original = JSON.parse(JSON.stringify(res));
      activeLayerDepthRaw = null;
      dirty = false;
      headerValidation = {};
      headerRevision++;
      const plot = res.plotNumber;
      if (siviParentReviewEnabled && $projectState?.contextId === siviContextId) {
        const project = $projectState.activeProject;
        siviParentSession = new SIVIParentReadSession(
          { contextId: siviContextId, project, plot },
          () => siviParentReads.track(ContextService.GetSIVIParentOriginal(siviContextId, plot)),
          () => siviParentReads.cancelAll(),
          () => siviParentRevision++
        );
        siviParentSourceSession = new SIVIParentSourceSession(
          { contextId: siviContextId, project, plot },
          {
            join: () => siviParentSourceReads.track(ContextService.GetSIVIParentJoinReview(siviContextId, plot)),
            choices: () => siviParentSourceReads.track(ContextService.GetSIVIProjectIDChoices(siviContextId)),
            setSource: (expected, source) => ContextService.SetSIVIProjectIDSource(siviContextId, expected, source),
            cancel: () => siviParentSourceReads.cancelAll(),
          },
          () => siviParentSourceRevision++
        );
        if (siviParentEditingEnabled) {
          siviParentWriteSession = new SIVIParentWriteSession(
            { contextId: siviContextId, project, plot },
            {
              read: () => siviParentWriteReads.track(ContextService.GetSIVIParentDirectOriginal(siviContextId, plot)),
              cancelRead: () => siviParentWriteReads.cancelAll(),
              save: (req) => ContextService.SaveSIVIParentDirect(siviContextId, plot, req),
              restore: (hId, act) => ContextService.RestoreSIVIParentDirect(siviContextId, plot, hId, act),
              refreshParent: () =>
                refreshSIVIParent(plot, [
                  siviParentActionSession,
                  siviProjectAssignmentSession,
                  siviParentSharedSession,
                ]),
            },
            () => siviParentWriteRevision++
          );
          siviParentWriteRevision++;
        }
        if (siviParentActionEditingEnabled) {
          siviParentActionSession = new SIVIParentActionWriteSession(
            { contextId: siviContextId, project, plot },
            {
              read: () => siviParentActionReads.track(ContextService.GetSIVIParentActionOriginal(siviContextId, plot)),
              cancelRead: () => siviParentActionReads.cancelAll(),
              save: (req) => ContextService.SaveSIVIParentActions(siviContextId, plot, req),
              restore: (hId, act) => ContextService.RestoreSIVIParentActions(siviContextId, plot, hId, act),
              refreshParent: () =>
                refreshSIVIParent(plot, [
                  siviParentWriteSession,
                  siviProjectAssignmentSession,
                  siviParentSharedSession,
                ]),
            },
            () => siviParentActionRevision++
          );
          siviParentActionRevision++;
        }
        if (siviProjectAssignmentEnabled) {
          siviProjectAssignmentSession = new SIVIProjectAssignmentSession(
            { contextId: siviContextId, project, plot },
            {
              read: () =>
                siviProjectAssignmentReads.track(ContextService.GetSIVIProjectAssignmentOriginal(siviContextId, plot)),
              cancelRead: () => siviProjectAssignmentReads.cancelAll(),
              save: (req) => ContextService.SaveSIVIProjectAssignment(siviContextId, plot, req),
              restore: (hId, act) => ContextService.RestoreSIVIProjectAssignment(siviContextId, plot, hId, act),
              refreshParent: () =>
                refreshSIVIParent(plot, [siviParentWriteSession, siviParentActionSession, siviParentSharedSession]),
            },
            () => siviProjectAssignmentRevision++
          );
          siviProjectAssignmentRevision++;
        }
        if (siviParentSharedEnabled) {
          siviParentSharedSession = new SIVIParentSharedSession(
            { contextId: siviContextId, project, plot },
            {
              read: () =>
                siviParentSharedReads.track(PlotEntryService.GetSIVIParentSharedOriginal(siviContextId, plot)),
              readReferences: (zone) =>
                siviParentSharedReads.track(PlotEntryService.GetSIVIParentSharedReferences(siviContextId, plot, zone)),
              cancelRead: () => siviParentSharedReads.cancelAll(),
              save: (req) => PlotEntryService.SaveSIVIParentShared(siviContextId, plot, req),
              restore: (hId, act) => PlotEntryService.RestoreSIVIParentShared(siviContextId, plot, hId, act),
              refreshParent: () =>
                refreshSIVIParent(plot, [
                  siviParentWriteSession,
                  siviParentActionSession,
                  siviProjectAssignmentSession,
                ]),
            },
            () => siviParentSharedRevision++,
            siviParentReferenceEnabled
          );
          siviParentSharedRevision++;
        }
        siviParentSourceRevision++;
        siviParentRevision++;
      }
      if (siviHeightEnabled) {
        siviSession = new SIVIHeightSession(
          plot,
          {
            read: (ext) => siviReads.track(ContextService.GetSIVIVegetation(siviContextId, plot, ext)),
            save: (ext, rev, ed) => ContextService.SaveSIVIHeights(siviContextId, plot, ext, rev, ed),
            restore: (hId, act) => ContextService.RestoreSIVIHeights(siviContextId, plot, hId, act),
            refreshParent: () => refreshSIVIChildEditors(plot, 'height'),
          },
          () => siviRevision++,
          extendedShrubs,
          siviChildSourceNoticesEnabled
        );
        siviRevision++;
      }
      if (siviCoverEnabled) {
        siviCoverSession = new SIVICoverSession(
          plot,
          {
            read: (extended) =>
              siviCoverReads.track(PlotEntryService.GetSIVICoverOriginal(siviContextId, plot, extended)),
            save: (ext, req) => PlotEntryService.SaveSIVICoverReviewed(siviContextId, plot, ext, req),
            restore: (hId, act) => PlotEntryService.RestoreSIVICoverReviewed(siviContextId, plot, hId, act),
            refreshParent: () => refreshSIVIChildEditors(plot, 'cover'),
          },
          () => siviCoverRevision++,
          extendedShrubs,
          siviChildSourceNoticesEnabled
        );
        siviCoverRevision++;
      }
      if (siviCombinedEnabled) {
        siviCombinedSession = new SIVICombinedSession(
          plot,
          {
            read: (ext) => siviCombinedReads.track(PlotEntryService.GetSIVICombinedOriginal(siviContextId, plot, ext)),
            save: (ext, req) => PlotEntryService.SaveSIVICombinedReviewed(siviContextId, plot, ext, req),
            restore: (hId, act) => PlotEntryService.RestoreSIVICombinedReviewed(siviContextId, plot, hId, act),
            refreshParent: () => refreshSIVIChildEditors(plot, 'combined'),
          },
          () => siviCombinedRevision++,
          extendedShrubs,
          siviChildSourceNoticesEnabled
        );
        siviCombinedRevision++;
      }
      if (siviCollectedEnabled) {
        siviCollectedSession = new SIVICollectedSession(
          plot,
          {
            read: (extended) =>
              siviCollectedReads.track(PlotEntryService.GetSIVICollectedOriginal(siviContextId, plot, extended)),
            save: (ext, req) => PlotEntryService.SaveSIVICollectedReviewed(siviContextId, plot, ext, req),
            restore: (hId, act) => PlotEntryService.RestoreSIVICollectedReviewed(siviContextId, plot, hId, act),
            refreshParent: () => refreshSIVIChildEditors(plot, 'collected'),
          },
          () => siviCollectedRevision++,
          extendedShrubs,
          siviChildSourceNoticesEnabled
        );
        siviCollectedRevision++;
      }
      if (siviSpeciesEnabled) {
        const project = $projectState?.activeProject;
        if (!project) throw new Error('SIVI Species requires the active owned project before creating its editor.');
        siviSpeciesSession = new SIVISpeciesSession(
          { contextId: siviContextId, project, plot },
          {
            read: async (ext) => {
              const [original, references] = await Promise.all([
                siviSpeciesReads.track(PlotEntryService.GetSIVISpeciesOriginal(siviContextId, plot, ext)),
                siviSpeciesReads.track(PlotEntryService.GetSIVISpeciesReferences(siviContextId, plot)),
              ]);
              return { original, references };
            },
            save: (ext, req) => PlotEntryService.SaveSIVISpeciesReviewed(siviContextId, plot, ext, req),
            restore: (hId, act) => PlotEntryService.RestoreSIVISpeciesReviewed(siviContextId, plot, hId, act),
            refreshParent: () => refreshSIVIChildEditors(plot, 'species'),
          },
          () => siviSpeciesRevision++,
          extendedShrubs,
          siviChildSourceNoticesEnabled
        );
        siviSpeciesRevision++;
      }
      if (siviIdentityEnabled) {
        siviIdentitySession = new SIVIIdentitySession(
          plot,
          {
            read: (ext) => siviIdentityReads.track(PlotEntryService.GetSIVIIdentityOriginal(siviContextId, plot, ext)),
            save: (ext, req) => PlotEntryService.SaveSIVIIdentityReviewed(siviContextId, plot, ext, req),
            restore: (hId, act) => PlotEntryService.RestoreSIVIIdentityReviewed(siviContextId, plot, hId, act),
            refreshParent: () => refreshSIVIChildEditors(plot, 'identity'),
          },
          () => siviIdentityRevision++,
          extendedShrubs,
          siviChildSourceNoticesEnabled
        );
        siviIdentityRevision++;
      }
    } else {
      draft = newDraft();
      original = null;
      activeLayerDepthRaw = null;
      dirty = false;
      headerValidation = {};
    }
    capabilitiesReady = true;
    if (siviStandalone && siviStandaloneEnabled && siviParentSession) {
      activeTab = 'siviParent';
      siviParentOpen = true;
      await loadSIVIParentOriginals();
      if (request !== loadRequest) return;
    }
  } catch (e) {
    if (request === loadRequest) error = formatError(e);
  } finally {
    if (request === loadRequest) busy = false;
  }
}
async function loadChildData(p) {
  const request = loadRequest;
  const outcome = await executeChildDataLoad({
    ordinaryVegetationUnavailable,
    ordinarySoilUnavailable,
    siviIdentityEnabled,
    readVegetationAvailability: () => reads.track(ContextService.GetVegetationReadAvailability(siviContextId, p)),
    listVegRecords: () => reads.track(PlotService.ListVegRecords(p)),
    listHumusRecords: () => reads.track(PlotService.ListHumusRecords(p)),
    listMineralRecords: () => reads.track(PlotService.ListMineralRecords(p)),
    listOtherRecords: () => reads.track(PlotService.ListOtherRecords(p)),
    listAuditReadEntries: () => reads.track(PlotService.ListAuditReadEntries(p)),
    getVegCaps: () => reads.track(PlotService.GetChildCapabilities('Veg')),
    getHumusCaps: () => reads.track(PlotService.GetChildCapabilities('Humus')),
    getMineralCaps: () => reads.track(PlotService.GetChildCapabilities('Mineral')),
    getOtherCaps: () => reads.track(PlotService.GetChildCapabilities('Other')),
  });
  if (request !== loadRequest) return;
  childCapabilities = outcome.childCapabilities;
  vegList = outcome.vegList;
  vegetationReadUnavailable = outcome.vegetationReadUnavailable;
  historicalSoilUnavailable = outcome.historicalSoilUnavailable;
  humusList = outcome.humusList;
  mineralList = outcome.mineralList;
  otherList = outcome.otherList;
  auditList = outcome.auditList;
  childRevision++;
}
function markDirty() {
  dirty = true;
  successMsg = null;
}
function headerValidationError(message) {
  return computeHeaderValidationError(message, headerValidation);
}
function validateHeader(key, message) {
  const next = { ...headerValidation },
    previous = next[key];
  if (
    previous !== undefined &&
    (error === previous || error === headerValidationError(previous) || error === invalidHeaderMessage)
  )
    error = null;
  if (message === null) delete next[key];
  else next[key] = message;
  headerValidation = next;
}
async function save() {
  const blocked = firstMatch([
    [
      () => siviSourceAuthorityUnknown,
      'Read owned ProjectID choices to observe the source preference outcome before saving.',
    ],
    [() => busy || headerWorkflowBusy, 'Wait for the current operation to finish before saving.'],
    [
      () => siviDeletionPending || siviRestorationPending || siviCreationUndoPending,
      'Confirm deletion/restoration/creation Undo explicitly in its reviewed panel or discard the unsubmitted review; ordinary Save never performs it.',
    ],
    [
      () => codeCheckOpen,
      'Save replacements or personal metadata explicitly, then close species-code review; ordinary plot Save never applies them.',
    ],
    [
      () => metadataOpen,
      'Save or Undo metadata explicitly, then close metadata review; ordinary plot Save never applies it.',
    ],
    [
      () => profileReviewBlocked,
      'Save or Undo profile drafts explicitly; ordinary plot Save never writes profile rules.',
    ],
    [
      () => personalDraft !== null,
      'Save the personal definition explicitly or Cancel its entry; ordinary plot Save never writes the user database.',
    ],
    [
      () => deletionReview !== null,
      'Confirm reviewed vegetation deletion explicitly or Cancel deletion review; ordinary Save never deletes rows.',
    ],
  ]);
  if (blocked) {
    error = blocked;
    return;
  }
  const draftHandler = firstMatch([
    [() => creationDraft !== null, () => saveVegetationCreation()],
    [() => siviCreationPending, () => siviCreationOperation('save')],
    [() => siviParentActionUnsaved, () => siviParentActionOperation('save')],
    [() => siviProjectAssignmentUnsaved, () => siviProjectAssignmentOperation('save')],
    [() => siviParentWriteUnsaved, () => siviParentWriteOperation('save')],
    [() => siviParentSharedUnsaved, () => siviParentSharedOperation('save')],
    [() => siviUnsaved, () => siviOperation('save')],
    [() => siviCoverUnsaved, () => siviCoverOperation('save')],
    [() => siviCombinedUnsaved, () => siviCombinedOperation('save')],
    [() => siviCollectedUnsaved, () => siviCollectedOperation('save')],
    [() => siviSpeciesUnsaved, () => siviSpeciesOperation('save')],
    [() => siviIdentityUnsaved, () => siviIdentityOperation('save')],
    [() => heightUnsaved, () => saveHeightDrafts()],
    [() => otherUnsaved, () => saveOtherDrafts()],
    [() => soilUnsaved, () => saveSoilDrafts()],
    [() => attributeUnsaved, () => saveAttributeDrafts()],
    [() => collectedUnsaved, () => saveCollectedDrafts()],
    [() => speciesUnsaved, () => saveSpeciesDrafts()],
  ]);
  if (draftHandler) {
    await draftHandler();
    return;
  }
  const invalid = container.querySelector('.header-editor input:invalid');
  if (invalid) {
    invalid.reportValidity();
    error = invalidHeaderMessage;
    return;
  }
  const validation = Object.values(headerValidation)[0];
  if (validation) {
    error = headerValidationError(validation);
    return;
  }
  if (!capabilitiesReady || draft.locked) {
    error = 'The header is not available for saving.';
    return;
  }
  if (!draft.plotNumber.trim()) {
    error = 'Plot Number is required.';
    return;
  }
  busy = true;
  error = null;
  successMsg = null;
  try {
    const payload = $state.snapshot({ ...draft, locked: capabilities.locked === true && draft.locked });
    if (original) {
      const baseline = $state.snapshot(original);
      await PlotService.UpdatePlot({ ...payload, original: baseline });
    } else {
      await PlotService.CreatePlot(payload);
    }
    original = JSON.parse(JSON.stringify(draft));
    activeLayerDepthRaw = null;
    workingUnitSession.plot = draft.plotNumber;
    dirty = false;
    headerValidation = {};
    successMsg = `Plot ${draft.plotNumber} saved successfully.`;
    lastNotifiedSuccessMsg = successMsg;
    if (typeof notifications !== 'undefined')
      notifications.success?.(`Plot ${draft.plotNumber} saved`, 'Saved to project file.', {
        category: 'entry',
        source: 'FS882 Form',
        contextTag: draft.plotNumber ? `Plot ${draft.plotNumber}` : undefined,
      });
    await loadChildData(draft.plotNumber);
    if (siviParentSession?.view().original || siviParentSession?.view().error)
      await refreshSIVIParent(draft.plotNumber, [
        siviParentWriteSession,
        siviParentActionSession,
        siviProjectAssignmentSession,
        siviParentSharedSession,
      ]);
    if (onSaved) await onSaved(draft.plotNumber);
  } catch (e) {
    const rawMsg = formatError(e);
    const conflict =
      rawMsg.includes('plot changed since it was loaded') || rawMsg.includes('no longer exists; reload before saving');
    error = conflict ? rawMsg.replace(/^(?:(?:RuntimeError|Error):\s*)+/, '') : rawMsg;
    if (conflict && typeof notifications !== 'undefined') {
      notifications.error?.(`Plot ${draft.plotNumber} save conflict`, error, {
        category: 'entry',
        source: 'FS882 Form',
        contextTag: draft.plotNumber ? `Plot ${draft.plotNumber}` : undefined,
      });
    }
  } finally {
    busy = false;
  }
}
function getCloseState() {
  if (twoPageVegetationBusy || twoPageVegetationBlocked)
    return {
      unsaved: true,
      busy: twoPageVegetationBusy,
      blocked: true,
      canSave: false,
      error,
      saveReason:
        'Finish retained linked-vegetation drafts/operations, recover unknown outcomes and acknowledge receipts before parent Save, Lock or close.',
    };
  if (twoPageSoilBusy || twoPageSoilBlocked)
    return {
      unsaved: true,
      busy: twoPageSoilBusy,
      blocked: true,
      canSave: false,
      error,
      saveReason:
        'Finish retained linked-soil drafts/operations, recover unknown outcomes and acknowledge receipts before parent Save, Lock or close.',
    };
  if (pictureMetadataPending && pictureMetadataClose)
    return {
      ...pictureMetadataClose,
      canSave: false,
      saveReason:
        pictureMetadataClose.blocked || pictureMetadataClose.busy
          ? pictureMetadataClose.saveReason
          : 'Save picture metadata explicitly or discard its draft before parent Save, Lock or close.',
    };
  if (siviParentSourceView?.authorityUnknown)
    return {
      unsaved: true,
      busy: siviParentSourceView.busy,
      blocked: true,
      canSave: false,
      saveReason: 'Reload owned ProjectID choices to observe the source preference outcome before saving or closing.',
      error: siviParentSourceView.error ?? 'ProjectID source preference outcome is unknown.',
    };
  const lifecycle =
    siviCreationUndoPending && siviCreationUndoClose?.blocked
      ? siviCreationUndoClose
      : siviDeletionPending
        ? siviDeletionClose
        : siviRestorationPending
          ? siviRestorationClose
          : siviCreationUndoPending
            ? siviCreationUndoClose
            : null;
  if (lifecycle)
    return {
      ...lifecycle,
      canSave: false,
      busy: busy || headerWorkflowBusy || lifecycle.busy,
      saveReason:
        lifecycle.blocked || lifecycle.busy
          ? lifecycle.saveReason
          : 'Finish source deletion/restoration/creation Undo explicitly or discard its unsubmitted review before parent Save, Lock or close.',
    };
  if (typeof twoPageRevision !== 'undefined') void twoPageRevision;
  if (twoPageOpen)
    return (
      twoPageEditor?.getCloseState() ?? {
        unsaved: true,
        busy: true,
        blocked: true,
        canSave: false,
        error,
        saveReason: 'Wait for two-page field review, then finish and close it explicitly.',
      }
    );
  if (environmentSUOpen)
    return (
      environmentSUEditor?.getCloseState() ?? {
        unsaved: true,
        busy: true,
        canSave: false,
        error,
        saveReason: 'Wait for SU transfer review, then finish or dismiss and close it explicitly.',
      }
    );
  if (profileReviewBlocked)
    return (
      profileEditor?.getCloseState() ?? {
        unsaved: true,
        busy: true,
        canSave: false,
        error,
        saveReason: 'Finish profile rules explicitly before saving or closing the plot.',
      }
    );
  if (metadataOpen)
    return (
      metadataEditor?.getCloseState() ?? {
        unsaved: true,
        busy: true,
        canSave: false,
        error,
        saveReason: 'Wait for metadata review, then finish or close it before saving or closing the plot.',
      }
    );
  if (codeCheckOpen)
    return (
      codeCheckEditor?.getCloseState() ?? {
        unsaved: true,
        busy: true,
        canSave: false,
        error,
        saveReason: 'Wait for species-code review to load, then finish or close it before saving or closing the plot.',
      }
    );
  if (siviCreationPending && siviCreationClose)
    return {
      ...siviCreationClose,
      busy: busy || headerWorkflowBusy || siviCreationClose.busy,
      canSave: !siviCreationEditingDisabled && siviCreationClose.canSave,
      saveReason: siviCreationEditingDisabled
        ? 'Finish conflicting work before creating the retained SIVI row.'
        : siviCreationClose.saveReason,
      error: siviCreationClose.error ?? error,
    };
  const invalid =
    Object.keys(headerValidation).length > 0 ||
    heightInvalid.length > 0 ||
    otherInvalid.length > 0 ||
    soilInvalid.length > 0 ||
    attributeInvalid.length > 0 ||
    speciesInvalid.length > 0 ||
    deletionReview !== null ||
    creationInvalid.length > 0;
  const invalidChild = Boolean(container?.querySelector('.source-child input:invalid'));
  const saveReason = computeSaveReason({
    busy,
    headerWorkflowBusy,
    capabilitiesReady,
    locked: draft.locked,
    siviParentActionUnsaved,
    siviParentActionClose,
    siviParentWriteUnsaved,
    siviParentWriteClose,
    siviParentSharedUnsaved,
    siviParentSharedClose,
    siviProjectAssignmentUnsaved,
    siviProjectAssignmentClose,
    siviUnsaved,
    siviClose,
    siviCoverUnsaved,
    siviCoverClose,
    siviCombinedUnsaved,
    siviCombinedClose,
    siviCollectedUnsaved,
    siviCollectedClose,
    siviSpeciesUnsaved,
    siviSpeciesClose,
    siviIdentityUnsaved,
    siviIdentityClose,
    hasPersonalDraft: personalDraft !== null,
    hasDeletionReview: deletionReview !== null,
    creationInvalidCount: creationInvalid.length,
    hasCreationDraft: creationDraft !== null,
    speciesReferenceReady,
    speciesReferenceBusy,
    hasNewChild: newChild !== null,
    invalidChild,
    otherInvalidCount: otherInvalid.length,
    soilInvalidCount: soilInvalid.length,
    soilUnsaved,
    soilReferenceReady,
    soilReferenceBusy,
    attributeInvalidCount: attributeInvalid.length,
    attributeUnsaved,
    attributeReferenceReady,
    attributeReferenceBusy,
    speciesInvalidCount: speciesInvalid.length,
    speciesUnsaved,
    invalid,
    plotNumber: draft.plotNumber,
  });
  return {
    unsaved: dirty || childUnsaved || invalid || newChild !== null || invalidChild,
    busy: busy || headerWorkflowBusy,
    blocked: [
      siviClose,
      siviCoverClose,
      siviCombinedClose,
      siviCollectedClose,
      siviSpeciesClose,
      siviIdentityClose,
      siviParentWriteClose,
      siviParentActionClose,
      siviProjectAssignmentClose,
      siviParentSharedClose,
    ].some((c) => c?.blocked ?? false),
    canSave: saveReason === '',
    saveReason,
    error,
  };
}
function undo() {
  if (twoPageOpen) {
    twoPageEditor?.undo();
    return;
  }
  if (environmentSUOpen) {
    environmentSUEditor?.undo();
    return;
  }
  if (busy || headerWorkflowBusy) {
    error = 'Wait for the current operation to finish before undoing changes.';
    return;
  }
  const undoHandler = firstMatch([
    [() => codeCheckOpen, () => codeCheckEditor?.undo()],
    [() => metadataOpen, () => metadataEditor?.undo()],
    [() => profileReviewBlocked, () => profileEditor?.undo()],
    [() => personalDraft !== null, () => cancelPersonalSpecies()],
    [() => deletionReview !== null, () => void cancelVegetationDeletion()],
    [() => creationDraft !== null, () => void cancelVegetationCreation()],
    [() => siviDeletionPending, () => void siviLifecycleOperation('deletion', 'undo')],
    [() => siviRestorationPending, () => void siviLifecycleOperation('restoration', 'undo')],
    [() => siviCreationUndoPending, () => void siviCreationUndoOperation('discard')],
    [() => siviCreationPending, () => void siviCreationOperation('undo')],
    [() => siviParentActionUnsaved, () => void siviParentActionOperation('undo')],
    [() => siviProjectAssignmentUnsaved, () => void siviProjectAssignmentOperation('undo')],
    [() => siviParentWriteUnsaved, () => void siviParentWriteOperation('undo')],
    [() => siviParentSharedUnsaved, () => void siviParentSharedOperation('undo')],
    [() => siviUnsaved, () => void siviOperation('undo')],
    [() => siviCoverUnsaved, () => void siviCoverOperation('undo')],
    [() => siviCombinedUnsaved, () => void siviCombinedOperation('undo')],
    [() => siviCollectedUnsaved, () => void siviCollectedOperation('undo')],
    [() => siviSpeciesUnsaved, () => void siviSpeciesOperation('undo')],
    [() => siviIdentityUnsaved, () => void siviIdentityOperation('undo')],
    [() => heightUnsaved, () => void cancelHeightDrafts()],
    [() => otherUnsaved, () => void cancelOtherDrafts()],
    [() => soilUnsaved, () => void cancelSoilDrafts()],
    [() => attributeUnsaved, () => void cancelAttributeDrafts()],
    [() => collectedUnsaved, () => void cancelCollectedDrafts()],
    [() => speciesUnsaved, () => void cancelSpeciesDrafts()],
  ]);
  if (undoHandler) {
    undoHandler();
    return;
  }
  draft = original ? JSON.parse(JSON.stringify(original)) : newDraft();
  activeLayerDepthRaw = null;
  dirty = false;
  headerValidation = {};
  error = null;
  headerRevision++;
  successMsg = 'Changes undone.';
  lastNotifiedSuccessMsg = successMsg;
  if (typeof notifications !== 'undefined')
    notifications.success?.(
      'Draft changes undone',
      draft.plotNumber ? `Plot ${draft.plotNumber} restored to last saved state.` : 'Draft reset.',
      { category: 'entry', source: 'FS882 Form', contextTag: draft.plotNumber ? `Plot ${draft.plotNumber}` : undefined }
    );
}
async function toggleLock() {
  const blocked = firstMatch([
    [
      () => siviDeletionPending || siviRestorationPending || siviCreationUndoPending,
      'Finish or resolve source deletion/restoration/creation Undo before changing the plot lock.',
    ],
    [
      () => siviSourceAuthorityUnknown,
      'Read owned ProjectID choices to observe the source preference outcome before changing the plot lock.',
    ],
    [() => busy || headerWorkflowBusy, 'Wait for the current operation to finish before changing the plot lock.'],
    [() => codeCheckOpen, 'Finish or close species-code review before changing the plot lock.'],
    [() => metadataOpen, 'Finish or close metadata review before changing the plot lock.'],
    [() => profileReviewBlocked, 'Finish profile drafts before changing the plot lock.'],
    [
      () => personalDraft !== null,
      'Save the personal definition explicitly or Cancel its entry before changing the plot lock.',
    ],
    [() => creationDraft !== null, 'Save or Cancel vegetation creation before changing the plot lock.'],
    [() => deletionReview !== null, 'Confirm or Cancel vegetation deletion review before changing the plot lock.'],
    [() => heightUnsaved, 'Save or Cancel height drafts before changing the plot lock.'],
    [
      () => siviParentWriteUnsaved,
      'Save or explicitly Undo SIVI parent drafts/recovery before changing the plot lock.',
    ],
    [
      () => siviParentSharedUnsaved,
      'Save or explicitly Undo shared SIVI drafts/recovery before changing the plot lock.',
    ],
    [
      () => siviParentActionUnsaved,
      'Save or explicitly Undo SIVI source-action drafts/recovery before changing the plot lock.',
    ],
    [
      () => siviProjectAssignmentUnsaved,
      'Save or explicitly Undo ProjectID selection/recovery before changing the plot lock.',
    ],
    [
      () => siviUnsaved,
      'SIVI heights or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
    ],
    [
      () => siviCoverUnsaved,
      'SIVI covers or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
    ],
    [
      () => siviCombinedUnsaved,
      'Combined SIVI drafts or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
    ],
    [
      () => siviCollectedUnsaved,
      'SIVI Collected or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
    ],
    [
      () => siviSpeciesUnsaved,
      'SIVI Species or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
    ],
    [
      () => siviIdentityUnsaved,
      'SIVI IDs or unresolved acknowledgements must be saved or explicitly undone before changing the plot lock.',
    ],
    [
      () => siviCreationPending,
      'SIVI creation drafts or unknown acknowledgements must be resolved before changing the plot lock.',
    ],
    [() => otherUnsaved, 'Save or Cancel Other drafts before changing the plot lock.'],
    [() => soilUnsaved, 'Save or Cancel soil drafts before changing the plot lock.'],
    [() => attributeUnsaved, 'Save or Cancel vegetation attribute drafts before changing the plot lock.'],
    [() => collectedUnsaved, 'Save or Cancel Collected drafts before changing the plot lock.'],
    [() => speciesUnsaved, 'Save or Cancel species drafts before changing the plot lock.'],
  ]);
  if (blocked) {
    error = blocked;
    return;
  }
  if (!draft.locked && dirty) {
    await save();
    if (dirty) return;
  }
  draft.locked = !draft.locked;
  if (typeof notifications !== 'undefined')
    notifications.success?.(
      draft.locked ? `Plot ${draft.plotNumber || ''} locked`.trim() : `Plot ${draft.plotNumber || ''} unlocked`.trim(),
      draft.locked ? 'Form is now protected in read-only mode.' : 'Form is now unlocked for editing.',
      { category: 'entry', source: 'FS882 Form', contextTag: draft.plotNumber ? `Plot ${draft.plotNumber}` : undefined }
    );
}
