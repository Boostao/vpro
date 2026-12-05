function cancelSpeciesDrafts() {
  return cancelChildDraftsImpl({
    guardBlocked: personalDraft !== null || busy || headerWorkflowBusy,
    guardMessage:
      personalDraft !== null
        ? 'Cancel personal definition entry before cancelling plot species drafts.'
        : 'Wait for the current operation before cancelling species drafts.',
    clearDrafts: () => {
      speciesDrafts = {};
      speciesChoices = {};
    },
    bumpRevision: () => {
      childRevision++;
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    successMessage: savedPersonalCodes.length
      ? 'Plot species drafts cancelled. No plot data or project history changed; explicitly saved personal definitions remain available.'
      : 'Species drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
    reloadErrorMessage: 'Species drafts cancelled, but rows could not be reloaded. Reopen the plot',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function cancelPersonalSpecies() {
  if (busy || headerWorkflowBusy) {
    error = 'Wait for the personal definition operation before cancelling entry.';
    return;
  }
  personalDraft = null;
  error = null;
  successMsg =
    'Personal definition entry cancelled without writes. The original plot species draft or new-row proposal is retained.';
}
function saveSpeciesDrafts() {
  const updates = speciesUpdates(speciesDrafts);
  return saveChildDraftsImpl({
    disabled: speciesEditingDisabled,
    guardMessage: 'Save a clean, unlocked header with available species references before saving.',
    hasUpdates: updates.length > 0,
    noChangeMessage: 'No species values changed.',
    clearEmpty: () => {
      speciesDrafts = {};
    },
    commit: () => PlotService.UpdateVegetationSpecies(draft.plotNumber, updates),
    clearOnCommit: () => {
      speciesDrafts = {};
      speciesChoices = {};
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    buildSuccessMessage: () =>
      [`Saved ${updates.length} species row drafts.`, ...aCoverSourceNotices(updates, vegList)].join(' '),
    committedRefreshPrefix: 'Species changes committed, but refresh failed. Reopen the plot before editing',
    failedPrefix: 'Species save failed; drafts retained',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function cancelCollectedDrafts() {
  return cancelChildDraftsImpl({
    guardBlocked: busy || headerWorkflowBusy,
    guardMessage: 'Wait for the current operation before cancelling Collected drafts.',
    clearDrafts: () => {
      collectedDrafts = {};
    },
    bumpRevision: () => {
      childRevision++;
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    successMessage: 'Collected drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
    reloadErrorMessage: 'Collected drafts cancelled, but current rows could not be reloaded. Reopen the plot',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function saveCollectedDrafts() {
  const updates = collectedUpdates(collectedDrafts),
    sources = updates.map(({ id }) => ({ id, form: collectedDrafts[String(id)].form ?? '' }));
  return saveChildDraftsImpl({
    disabled: collectedEditingDisabled,
    guardMessage: 'Save a clean, unlocked header before saving Collected drafts.',
    hasUpdates: updates.length > 0,
    noChangeMessage: 'No Collected values changed.',
    clearEmpty: () => {
      collectedDrafts = {};
    },
    commit: () => PlotService.UpdateCollectedRecords(draft.plotNumber, updates),
    clearOnCommit: () => {
      collectedDrafts = {};
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    buildSuccessMessage: () =>
      [`Saved ${updates.length} Collected row drafts.`, ...aCoverSourceNotices(sources, vegList)].join(' '),
    committedRefreshPrefix: 'Collected changes committed, but refresh failed. Reopen the plot before editing',
    failedPrefix: 'Collected save failed; drafts retained',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function cancelVegetationCreation() {
  return cancelChildDraftsImpl({
    guardBlocked: personalDraft !== null || busy || headerWorkflowBusy,
    guardMessage:
      personalDraft !== null
        ? 'Cancel personal definition entry before cancelling the new-row proposal.'
        : 'Wait for the current operation before cancelling creation.',
    clearDrafts: () => {
      creationDraft = null;
      creationChoices = null;
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    successMessage: savedPersonalCodes.length
      ? 'Vegetation creation cancelled. No project data or history changed; explicitly saved personal definitions remain available.'
      : 'Vegetation creation cancelled. No stored data or history changed; current rows reloaded.',
    reloadErrorMessage: 'Creation cancelled, but rows could not be reloaded. Reopen the plot',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function saveVegetationCreation() {
  return saveVegetationCreationImpl({
    allowed: Boolean(
      creationEnabled &&
      creationDraft &&
      personalDraft === null &&
      !busy &&
      !headerWorkflowBusy &&
      !dirty &&
      !draft.locked &&
      capabilitiesReady &&
      original !== null &&
      speciesReferenceReady &&
      !speciesReferenceBusy
    ),
    proposed: creationDraft,
    plotNumber: draft.plotNumber,
    speciesLists,
    CreateSourceVegetation: (p, r) => PlotService.CreateSourceVegetation(p, r),
    loadChildData,
    getVegList: () => vegList,
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    clearCreation: () => {
      creationDraft = null;
      creationChoices = null;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function cancelVegetationDeletion() {
  return cancelChildDraftsImpl({
    guardBlocked: busy || headerWorkflowBusy,
    guardMessage: 'Wait for the current operation before cancelling deletion review.',
    clearDrafts: () => {
      deletionReview = null;
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    successMessage: 'Vegetation deletion cancelled. No stored data or history changed; current rows reloaded.',
    reloadErrorMessage: 'Deletion review cancelled, but rows could not be reloaded. Reopen the plot',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function cancelHeightDrafts() {
  return cancelChildDraftsImpl({
    guardBlocked: busy || headerWorkflowBusy,
    guardMessage: 'Wait for the current operation before cancelling height drafts.',
    clearDrafts: () => {
      heightDrafts = {};
    },
    bumpRevision: () => {
      childRevision++;
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    successMessage: 'Height drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
    reloadErrorMessage: 'Height drafts cancelled, but current rows could not be reloaded. Reopen the plot',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function saveHeightDrafts() {
  const updates = heightUpdates(heightDrafts),
    notices = heightSourceNotices(heightDrafts, vegList);
  return saveChildDraftsImpl({
    disabled: !heightEditingEnabled || heightEditingDisabled,
    guardMessage: 'Save a clean, unlocked header before saving height drafts.',
    hasUpdates: updates.length > 0,
    noChangeMessage: 'No height values changed.',
    clearEmpty: () => {
      heightDrafts = {};
    },
    commit: () => PlotService.UpdateVegetationNumbers(draft.plotNumber, vegetationNumberUpdates(heightDrafts)),
    clearOnCommit: () => {
      heightDrafts = {};
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    buildSuccessMessage: () =>
      `Saved ${updates.length} height/cover row drafts.${notices.length ? ' ' + notices.join(' ') : ''}`,
    committedRefreshPrefix: 'Height changes committed, but refresh failed. Reopen the plot before editing',
    failedPrefix: 'Height save failed; drafts retained',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function cancelOtherDrafts() {
  return cancelChildDraftsImpl({
    guardBlocked: busy || headerWorkflowBusy,
    guardMessage: 'Wait for the current operation before cancelling Other drafts.',
    clearDrafts: () => {
      otherDrafts = {};
    },
    bumpRevision: () => {
      childRevision++;
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    successMessage: 'Other drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
    reloadErrorMessage: 'Other drafts cancelled, but current rows could not be reloaded. Reopen the plot',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function saveOtherDrafts() {
  const updates = otherUpdates(otherDrafts);
  return saveChildDraftsImpl({
    disabled: otherEditingDisabled,
    guardMessage: 'Save a clean, unlocked header before saving Other drafts.',
    hasUpdates: updates.length > 0,
    noChangeMessage: 'No Other values changed.',
    clearEmpty: () => {
      otherDrafts = {};
    },
    commit: () => PlotService.UpdateOtherRecords(draft.plotNumber, updates),
    clearOnCommit: () => {
      otherDrafts = {};
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    buildSuccessMessage: () => `Saved ${updates.length} Other row drafts.`,
    committedRefreshPrefix: 'Other changes committed, but refresh failed. Reopen the plot before editing',
    failedPrefix: 'Other save failed; drafts retained',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
async function loadSoilSuggestions() {
  if (ordinarySoilUnavailable || !soilEditingEnabled || soilReferenceBusy) return;
  return executeSuggestionLoad({
    enabled: !ordinarySoilUnavailable && soilEditingEnabled,
    busy: soilReferenceBusy,
    missingMessage: 'Soil reference metadata was not returned.',
    unavailablePrefix: 'Soil reference suggestions unavailable',
    currentRequest: () => referenceRequest,
    fetchRows: () => referenceReads.track(PlotService.ListSoilSuggestions()),
    setBusy: (b) => {
      soilReferenceBusy = b;
    },
    setReady: (r) => {
      soilReferenceReady = r;
    },
    setError: (e) => {
      soilReferenceError = e;
    },
    setSuggestions: (r) => {
      soilSuggestions = r;
    },
  });
}
function stageSoilCell(kind, id, col, raw) {
  if (soilEditingDisabled) {
    error =
      'Soil draft failed: Error: Soil editing is unavailable while loading, locked, busy or another draft is unsaved.';
    childRevision++;
    return;
  }
  const res = stageSoilCellImpl({
    disabled: soilEditingDisabled,
    childCapabilities,
    humusList,
    mineralList,
    plotNumber: draft.plotNumber,
    soilDrafts,
    kind,
    id,
    column: col,
    raw,
  });
  soilDrafts = res.soilDrafts;
  if (res.error) error = res.error;
  else {
    successMsg = null;
    if (res.clearSoilError && error?.startsWith('Soil ')) error = null;
  }
  if (res.bumpRevision) childRevision++;
}
function cancelSoilDrafts() {
  return cancelChildDraftsImpl({
    guardBlocked: busy || headerWorkflowBusy,
    guardMessage: 'Wait for the current operation before cancelling soil drafts.',
    clearDrafts: () => {
      soilDrafts = {};
    },
    bumpRevision: () => {
      childRevision++;
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    successMessage: 'Soil drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
    reloadErrorMessage: 'Soil drafts cancelled, but current rows could not be reloaded. Reopen the plot',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function saveSoilDrafts() {
  if (soilEditingDisabled) {
    error = 'Save a clean, unlocked header with available references before saving soil drafts.';
    return Promise.resolve();
  }
  const updates = soilUpdates(soilDrafts, mineralList);
  return saveChildDraftsImpl({
    disabled: soilEditingDisabled,
    guardMessage: 'Save a clean, unlocked header with available references before saving soil drafts.',
    hasUpdates: updates.length > 0,
    noChangeMessage: 'No soil values changed.',
    clearEmpty: () => {
      soilDrafts = {};
    },
    commit: () => PlotService.UpdateSoilRecords(draft.plotNumber, updates),
    clearOnCommit: () => {
      soilDrafts = {};
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    buildSuccessMessage: () => `Saved ${updates.length} Humus/Mineral row drafts.`,
    committedRefreshPrefix: 'Soil changes committed, but refresh failed. Reopen the plot before editing',
    failedPrefix: 'Soil save failed; drafts retained',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function cancelAttributeDrafts() {
  return cancelChildDraftsImpl({
    guardBlocked: busy || headerWorkflowBusy,
    guardMessage: 'Wait for the current operation before cancelling attribute drafts.',
    clearDrafts: () => {
      attributeDrafts = {};
    },
    bumpRevision: () => {
      childRevision++;
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    successMessage:
      'Vegetation attribute drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
    reloadErrorMessage: 'Vegetation attribute drafts cancelled, but rows could not be reloaded. Reopen the plot',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
function saveAttributeDrafts() {
  const updates = vegetationAttributeUpdates(attributeDrafts);
  return saveChildDraftsImpl({
    disabled: attributeEditingDisabled,
    guardMessage: 'Save a clean, unlocked header with available references before saving attribute drafts.',
    hasUpdates: updates.length > 0,
    noChangeMessage: 'No vegetation attribute values changed.',
    clearEmpty: () => {
      attributeDrafts = {};
    },
    commit: () => PlotService.UpdateVegetationAttributes(draft.plotNumber, updates),
    clearOnCommit: () => {
      attributeDrafts = {};
    },
    plotNumber: draft.plotNumber,
    loadChildData,
    buildSuccessMessage: () => `Saved ${updates.length} vegetation attribute row drafts.`,
    committedRefreshPrefix: 'Vegetation attributes committed, but refresh failed. Reopen the plot before editing',
    failedPrefix: 'Vegetation attribute save failed; drafts retained',
    setBusy: (b) => {
      busy = b;
    },
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => {
      successMsg = s;
    },
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
  });
}
