import { formatError, ReadRequests } from '../shared/readRequests';
import { buildFS882ChildWorkflowsApi, type FS882ChildWorkflowsDeps } from './fs882ChildWorkflowsApi';
import {
  aCoverSourceNotices,
  cancelChildDraftsImpl,
  chooseSpecies,
  collectedDirty,
  collectedUpdates,
  heightDirty,
  heightErrors,
  heightSourceNotices,
  heightUpdates,
  otherDirty,
  otherErrors,
  otherUpdates,
  saveChildDraftsImpl,
  soilDirty,
  soilErrors,
  soilUpdates,
  speciesDirty,
  speciesErrors,
  speciesUpdates,
  stageAttributeCellImpl,
  stageCollectedCellImpl,
  stageHeightCellImpl,
  stageOtherCellImpl,
  stageSoilCellImpl,
  stageSpeciesCellImpl,
  vegetationAttributeDirty,
  vegetationAttributeErrors,
  vegetationAttributeUpdates,
  vegetationNumberUpdates,
  type CollectedDrafts,
  type HeightDrafts,
  type OtherDrafts,
  type OtherValue,
  type SoilDrafts,
  type SoilKind,
  type SpeciesChoices,
  type SpeciesDecisionKind,
  type SpeciesDrafts,
  type VegetationAttributeDrafts,
} from './fs882FormChildren';
import { firstMatch } from './fs882FormHelpers';
import { reviewSpeciesChoicesImpl } from './fs882FormVegDrafts';
import { createFS882ChildData } from './useFS882ChildData.svelte';
import { createFS882ChildReferences } from './useFS882ChildReferences.svelte';
import { createFS882VegLifecycle } from './useFS882VegLifecycle.svelte';

export type { FS882ChildWorkflowsDeps } from './fs882ChildWorkflowsApi';

export function createFS882ChildWorkflows(deps: FS882ChildWorkflowsDeps) {
  const speciesChoiceReads = new ReadRequests();
  const deletionReads = new ReadRequests();
  let speciesChoiceRequest = 0;
  let deletionRequest = 0;

  let speciesDecisionBusy = $state(false);
  let speciesChoices = $state<Record<string, SpeciesChoices>>({});

  let heightDrafts = $state<HeightDrafts>({});
  let otherDrafts = $state<OtherDrafts>({});
  let soilDrafts = $state<SoilDrafts>({});
  let attributeDrafts = $state<VegetationAttributeDrafts>({});
  let collectedDrafts = $state<CollectedDrafts>({});
  let speciesDrafts = $state<SpeciesDrafts>({});

  const data = createFS882ChildData(deps, {
    getOtherEditingDisabled: () => otherEditingDisabled,
    getOtherUnsaved: () => otherUnsaved,
    getSoilEditingDisabled: () => soilEditingDisabled,
    getSoilUnsaved: () => soilUnsaved,
  });

  const refs = createFS882ChildReferences(deps, {
    ordinarySoilUnavailable: data.ordinarySoilUnavailable,
    childOperation: data.childOperation,
    getSpeciesDrafts: () => speciesDrafts,
    setSpeciesDrafts: (d) => {
      speciesDrafts = d;
    },
  });

  const vegLifecycle = createFS882VegLifecycle(deps, {
    data,
    refs,
    speciesChoiceReads,
    deletionReads,
    bumpSpeciesChoiceRequest: () => {
      speciesChoiceRequest += 1;
      return speciesChoiceRequest;
    },
    currentSpeciesChoiceRequest: () => speciesChoiceRequest,
    bumpDeletionRequest: () => {
      deletionRequest += 1;
      return deletionRequest;
    },
    currentDeletionRequest: () => deletionRequest,
    setSpeciesDecisionBusy: (b) => {
      speciesDecisionBusy = b;
    },
    getSpeciesEditingDisabled: () => speciesEditingDisabled,
    getSpeciesDrafts: () => speciesDrafts,
    setSpeciesDrafts: (d) => {
      speciesDrafts = d;
    },
    getSpeciesChoices: () => speciesChoices,
    setSpeciesChoices: (c) => {
      speciesChoices = c;
    },
  });

  const { ordinarySoilUnavailable } = data;
  const vegList = $derived(data.vegList);
  const mineralList = $derived(data.mineralList);
  const creationDraft = $derived(vegLifecycle.creationDraft);
  const personalDraft = $derived(vegLifecycle.personalDraft);
  const deletionReview = $derived(vegLifecycle.deletionReview);

  const heightUnsaved = $derived(heightDirty(heightDrafts));
  const heightInvalid = $derived(heightErrors(heightDrafts));
  const otherUnsaved = $derived(otherDirty(otherDrafts));
  const otherInvalid = $derived(otherErrors(otherDrafts));
  const soilUnsaved = $derived(soilDirty(soilDrafts));
  const soilInvalid = $derived(soilErrors(soilDrafts, mineralList));
  const attributeUnsaved = $derived(vegetationAttributeDirty(attributeDrafts));
  const attributeInvalid = $derived(vegetationAttributeErrors(attributeDrafts));
  const collectedUnsaved = $derived(collectedDirty(collectedDrafts));
  const speciesUnsaved = $derived(speciesDirty(speciesDrafts));
  const speciesInvalid = $derived(speciesErrors(speciesDrafts));

  const heightNotices = $derived(heightSourceNotices(heightDrafts, vegList));
  const speciesNotices = $derived(
    aCoverSourceNotices(
      Object.entries(speciesDrafts).flatMap(([id, cell]) =>
        cell.error === null && cell.raw !== cell.expected ? [{ id: Number(id), form: cell.form }] : []
      ),
      vegList
    )
  );
  const collectedNotices = $derived(
    aCoverSourceNotices(
      Object.entries(collectedDrafts).flatMap(([id, cell]) =>
        cell.value !== cell.expected && cell.form ? [{ id: Number(id), form: cell.form }] : []
      ),
      vegList
    )
  );

  const anyOrdinaryUnsaved = $derived(
    heightUnsaved || otherUnsaved || soilUnsaved || attributeUnsaved || collectedUnsaved || speciesUnsaved
  );
  const anyDraftOrReviewUnsaved = $derived(anyOrdinaryUnsaved || deletionReview !== null || creationDraft !== null);
  const anyBusy = $derived(speciesDecisionBusy || vegLifecycle.deletionBusy);

  function peerDisabled(otherOrdinaryUnsaved: boolean): boolean {
    return deps.getChildParentDisabled() || deps.getSiviChildUnsaved() || otherOrdinaryUnsaved;
  }
  const heightEditingDisabled = $derived(
    peerDisabled(otherUnsaved || soilUnsaved || attributeUnsaved || collectedUnsaved || speciesUnsaved)
  );
  const otherEditingDisabled = $derived(
    peerDisabled(heightUnsaved || soilUnsaved || attributeUnsaved || collectedUnsaved || speciesUnsaved)
  );
  const soilEditingDisabled = $derived(
    Boolean(ordinarySoilUnavailable) ||
      Boolean(data.historicalSoilUnavailable) ||
      !refs.soilReferenceReady ||
      refs.soilReferenceBusy ||
      peerDisabled(heightUnsaved || otherUnsaved || attributeUnsaved || collectedUnsaved || speciesUnsaved)
  );
  const attributeEditingDisabled = $derived(
    !refs.attributeReferenceReady ||
      refs.attributeReferenceBusy ||
      peerDisabled(heightUnsaved || otherUnsaved || soilUnsaved || collectedUnsaved || speciesUnsaved)
  );
  const collectedEditingDisabled = $derived(
    peerDisabled(heightUnsaved || otherUnsaved || soilUnsaved || attributeUnsaved || speciesUnsaved)
  );
  const speciesEditingDisabled = $derived(
    !refs.speciesReferenceReady ||
      refs.speciesReferenceBusy ||
      peerDisabled(heightUnsaved || otherUnsaved || soilUnsaved || attributeUnsaved || collectedUnsaved)
  );

  function loadSpeciesReferences() {
    return refs.loadSpeciesReferences();
  }
  function loadSoilSuggestions() {
    return refs.loadSoilSuggestions();
  }
  function loadAttributeSuggestions() {
    return refs.loadAttributeSuggestions();
  }

  function sharedDraftIO() {
    return {
      plotNumber: deps.getDraft().plotNumber,
      loadChildData: data.loadChildData,
      setBusy: deps.setBusy,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
      invalidateCapabilities: deps.invalidateCapabilities,
    };
  }
  function applyStageOutcome(
    res: { error?: string | null; bumpRevision?: boolean },
    clearPrefix?: { flag: boolean; prefix: string }
  ) {
    if (res.error) deps.setError(res.error);
    else {
      deps.setSuccess(null);
      if (clearPrefix?.flag && deps.getCurrentError()?.startsWith(clearPrefix.prefix)) deps.setError(null);
    }
    if (res.bumpRevision) data.bumpChildRevision();
  }

  function stageSpeciesCell(form: string, id: number, raw: string) {
    const res = stageSpeciesCellImpl({
      disabled: speciesEditingDisabled,
      childCapabilities: data.childCapabilities,
      vegList,
      humusList: data.humusList,
      mineralList,
      otherList: data.otherList,
      plotNumber: deps.getDraft().plotNumber,
      speciesDrafts,
      speciesChoices,
      speciesLists: refs.speciesLists,
      form,
      id,
      raw,
    });
    speciesDrafts = res.speciesDrafts;
    speciesChoices = res.speciesChoices;
    applyStageOutcome(res, { flag: res.clearSpeciesError, prefix: 'Species ' });
  }
  function reviewSpeciesChoices(id: number) {
    return reviewSpeciesChoicesImpl({
      id,
      speciesEditingDisabled,
      getSpeciesDrafts: () => speciesDrafts,
      getSpeciesChoices: () => speciesChoices,
      bumpRequest: () => {
        speciesChoiceRequest += 1;
        return speciesChoiceRequest;
      },
      currentRequest: () => speciesChoiceRequest,
      port: {
        speciesChoiceReads,
        ListVegetationSpeciesAliases: (req) => deps.plotService.ListVegetationSpeciesAliases(req),
        ListVegetationSpeciesUsers: (req) => deps.plotService.ListVegetationSpeciesUsers(req),
      },
      setDecisionBusy: (b) => {
        speciesDecisionBusy = b;
      },
      setSpeciesChoices: (c) => {
        speciesChoices = c;
      },
      setError: deps.setError,
    });
  }
  function chooseSpeciesCode(id: number, kind: SpeciesDecisionKind, selected?: string) {
    try {
      if (speciesEditingDisabled)
        throw new Error('Wait for available, unlocked species editing before selecting a decision.');
      const choices = speciesChoices[String(id)];
      if (!choices) throw new Error('Review the current species entry before selecting a decision.');
      speciesDrafts = chooseSpecies(speciesDrafts, id, choices, kind, selected);
      const next = { ...speciesChoices };
      delete next[String(id)];
      speciesChoices = next;
      deps.setError(null);
      deps.setSuccess(null);
      data.bumpChildRevision();
    } catch (cause) {
      deps.setError(`Species decision failed; draft retained: ${formatError(cause)}`);
    }
  }
  function cancelSpeciesDrafts() {
    return cancelChildDraftsImpl({
      ...sharedDraftIO(),
      guardBlocked: personalDraft !== null || deps.getBusy() || deps.getHeaderWorkflowBusy(),
      guardMessage:
        personalDraft !== null
          ? 'Cancel personal definition entry before cancelling plot species drafts.'
          : 'Wait for the current operation before cancelling species drafts.',
      clearDrafts: () => {
        speciesDrafts = {};
        speciesChoices = {};
      },
      bumpRevision: data.bumpChildRevision,
      successMessage: vegLifecycle.savedPersonalCodes.length
        ? 'Plot species drafts cancelled. No plot data or project history changed; explicitly saved personal definitions remain available.'
        : 'Species drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
      reloadErrorMessage: 'Species drafts cancelled, but rows could not be reloaded. Reopen the plot',
    });
  }
  function saveSpeciesDrafts() {
    const updates = speciesUpdates(speciesDrafts);
    return saveChildDraftsImpl({
      ...sharedDraftIO(),
      disabled: speciesEditingDisabled,
      guardMessage: 'Save a clean, unlocked header with available species references before saving.',
      hasUpdates: updates.length > 0,
      noChangeMessage: 'No species values changed.',
      clearEmpty: () => {
        speciesDrafts = {};
      },
      commit: async () => {
        const plot = deps.getDraft().plotNumber;
        await deps.plotService.UpdateVegetationSpecies(plot, updates);
        data.noteChildWrite(plot);
      },
      clearOnCommit: () => {
        speciesDrafts = {};
        speciesChoices = {};
      },
      buildSuccessMessage: () =>
        [`Saved ${updates.length} species row drafts.`, ...aCoverSourceNotices(updates, vegList)].join(' '),
      committedRefreshPrefix: 'Species changes committed, but refresh failed. Reopen the plot before editing',
      failedPrefix: 'Species save failed; drafts retained',
    });
  }

  function stageCollectedCell(id: number, form: string) {
    const res = stageCollectedCellImpl({
      disabled: collectedEditingDisabled,
      childCapabilities: data.childCapabilities,
      vegList,
      humusList: data.humusList,
      mineralList,
      otherList: data.otherList,
      plotNumber: deps.getDraft().plotNumber,
      collectedDrafts,
      id,
      form,
    });
    collectedDrafts = res.collectedDrafts;
    applyStageOutcome(res, { flag: res.clearCollectedError, prefix: 'Collected ' });
  }
  function cancelCollectedDrafts() {
    return cancelChildDraftsImpl({
      ...sharedDraftIO(),
      guardBlocked: deps.getBusy() || deps.getHeaderWorkflowBusy(),
      guardMessage: 'Wait for the current operation before cancelling Collected drafts.',
      clearDrafts: () => {
        collectedDrafts = {};
      },
      bumpRevision: data.bumpChildRevision,
      successMessage: 'Collected drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
      reloadErrorMessage: 'Collected drafts cancelled, but current rows could not be reloaded. Reopen the plot',
    });
  }
  function saveCollectedDrafts() {
    const updates = collectedUpdates(collectedDrafts);
    const sources = updates.map(({ id }) => ({ id, form: collectedDrafts[String(id)].form ?? '' }));
    return saveChildDraftsImpl({
      ...sharedDraftIO(),
      disabled: collectedEditingDisabled,
      guardMessage: 'Save a clean, unlocked header before saving Collected drafts.',
      hasUpdates: updates.length > 0,
      noChangeMessage: 'No Collected values changed.',
      clearEmpty: () => {
        collectedDrafts = {};
      },
      commit: async () => {
        const plot = deps.getDraft().plotNumber;
        await deps.plotService.UpdateCollectedRecords(plot, updates);
        data.noteChildWrite(plot);
      },
      clearOnCommit: () => {
        collectedDrafts = {};
      },
      buildSuccessMessage: () =>
        [`Saved ${updates.length} Collected row drafts.`, ...aCoverSourceNotices(sources, vegList)].join(' '),
      committedRefreshPrefix: 'Collected changes committed, but refresh failed. Reopen the plot before editing',
      failedPrefix: 'Collected save failed; drafts retained',
    });
  }

  function stageHeightCell(id: number, col: string, raw: string, form: string) {
    const res = stageHeightCellImpl({
      enabled: true,
      disabled: heightEditingDisabled,
      childCapabilities: data.childCapabilities,
      vegList,
      humusList: data.humusList,
      mineralList,
      otherList: data.otherList,
      plotNumber: deps.getDraft().plotNumber,
      heightDrafts,
      id,
      column: col,
      raw,
      form,
    });
    heightDrafts = res.heightDrafts;
    applyStageOutcome(res);
  }
  function cancelHeightDrafts() {
    return cancelChildDraftsImpl({
      ...sharedDraftIO(),
      guardBlocked: deps.getBusy() || deps.getHeaderWorkflowBusy(),
      guardMessage: 'Wait for the current operation before cancelling height drafts.',
      clearDrafts: () => {
        heightDrafts = {};
      },
      bumpRevision: data.bumpChildRevision,
      successMessage: 'Height drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
      reloadErrorMessage: 'Height drafts cancelled, but current rows could not be reloaded. Reopen the plot',
    });
  }
  function saveHeightDrafts() {
    const updates = heightUpdates(heightDrafts);
    const notices = heightSourceNotices(heightDrafts, vegList);
    return saveChildDraftsImpl({
      ...sharedDraftIO(),
      disabled: heightEditingDisabled,
      guardMessage: 'Save a clean, unlocked header before saving height drafts.',
      hasUpdates: updates.length > 0,
      noChangeMessage: 'No height values changed.',
      clearEmpty: () => {
        heightDrafts = {};
      },
      commit: async () => {
        const plot = deps.getDraft().plotNumber;
        await deps.plotService.UpdateVegetationNumbers(plot, vegetationNumberUpdates(heightDrafts));
        data.noteChildWrite(plot);
      },
      clearOnCommit: () => {
        heightDrafts = {};
      },
      buildSuccessMessage: () =>
        `Saved ${updates.length} height/cover row drafts.${notices.length ? ' ' + notices.join(' ') : ''}`,
      committedRefreshPrefix: 'Height changes committed, but refresh failed. Reopen the plot before editing',
      failedPrefix: 'Height save failed; drafts retained',
    });
  }

  function stageOtherCell(id: number, col: string, raw: OtherValue) {
    const res = stageOtherCellImpl({
      disabled: otherEditingDisabled,
      childCapabilities: data.childCapabilities,
      otherList: data.otherList,
      plotNumber: deps.getDraft().plotNumber,
      otherDrafts,
      id,
      column: col,
      raw,
    });
    otherDrafts = res.otherDrafts;
    applyStageOutcome(res, { flag: res.clearOtherError, prefix: 'Other ' });
  }
  function cancelOtherDrafts() {
    return cancelChildDraftsImpl({
      ...sharedDraftIO(),
      guardBlocked: deps.getBusy() || deps.getHeaderWorkflowBusy(),
      guardMessage: 'Wait for the current operation before cancelling Other drafts.',
      clearDrafts: () => {
        otherDrafts = {};
      },
      bumpRevision: data.bumpChildRevision,
      successMessage: 'Other drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
      reloadErrorMessage: 'Other drafts cancelled, but current rows could not be reloaded. Reopen the plot',
    });
  }
  function saveOtherDrafts() {
    const updates = otherUpdates(otherDrafts);
    return saveChildDraftsImpl({
      ...sharedDraftIO(),
      disabled: otherEditingDisabled,
      guardMessage: 'Save a clean, unlocked header before saving Other drafts.',
      hasUpdates: updates.length > 0,
      noChangeMessage: 'No Other values changed.',
      clearEmpty: () => {
        otherDrafts = {};
      },
      commit: async () => {
        const plot = deps.getDraft().plotNumber;
        await deps.plotService.UpdateOtherRecords(plot, updates);
        data.noteChildWrite(plot);
      },
      clearOnCommit: () => {
        otherDrafts = {};
      },
      buildSuccessMessage: () => `Saved ${updates.length} Other row drafts.`,
      committedRefreshPrefix: 'Other changes committed, but refresh failed. Reopen the plot before editing',
      failedPrefix: 'Other save failed; drafts retained',
    });
  }

  function stageSoilCell(kind: SoilKind, id: number, col: string, raw: string) {
    if (soilEditingDisabled) {
      deps.setError(
        'Soil draft failed: Error: Soil editing is unavailable while loading, locked, busy or another draft is unsaved.'
      );
      data.bumpChildRevision();
      return;
    }
    const res = stageSoilCellImpl({
      disabled: soilEditingDisabled,
      childCapabilities: data.childCapabilities,
      humusList: data.humusList,
      mineralList,
      plotNumber: deps.getDraft().plotNumber,
      soilDrafts,
      kind,
      id,
      column: col,
      raw,
    });
    soilDrafts = res.soilDrafts;
    applyStageOutcome(res, { flag: res.clearSoilError, prefix: 'Soil ' });
  }
  function cancelSoilDrafts() {
    return cancelChildDraftsImpl({
      ...sharedDraftIO(),
      guardBlocked: deps.getBusy() || deps.getHeaderWorkflowBusy(),
      guardMessage: 'Wait for the current operation before cancelling soil drafts.',
      clearDrafts: () => {
        soilDrafts = {};
      },
      bumpRevision: data.bumpChildRevision,
      successMessage: 'Soil drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
      reloadErrorMessage: 'Soil drafts cancelled, but current rows could not be reloaded. Reopen the plot',
    });
  }
  function saveSoilDrafts() {
    if (soilEditingDisabled) {
      deps.setError('Save a clean, unlocked header with available references before saving soil drafts.');
      return Promise.resolve();
    }
    const updates = soilUpdates(soilDrafts, mineralList);
    return saveChildDraftsImpl({
      ...sharedDraftIO(),
      disabled: soilEditingDisabled,
      guardMessage: 'Save a clean, unlocked header with available references before saving soil drafts.',
      hasUpdates: updates.length > 0,
      noChangeMessage: 'No soil values changed.',
      clearEmpty: () => {
        soilDrafts = {};
      },
      commit: async () => {
        const plot = deps.getDraft().plotNumber;
        await deps.plotService.UpdateSoilRecords(plot, updates);
        data.noteChildWrite(plot);
      },
      clearOnCommit: () => {
        soilDrafts = {};
      },
      buildSuccessMessage: () => `Saved ${updates.length} Humus/Mineral row drafts.`,
      committedRefreshPrefix: 'Soil changes committed, but refresh failed. Reopen the plot before editing',
      failedPrefix: 'Soil save failed; drafts retained',
    });
  }

  function stageAttributeCell(id: number, col: string, raw: string) {
    const res = stageAttributeCellImpl({
      disabled: attributeEditingDisabled,
      childCapabilities: data.childCapabilities,
      vegList,
      plotNumber: deps.getDraft().plotNumber,
      attributeDrafts,
      id,
      column: col,
      raw,
    });
    attributeDrafts = res.attributeDrafts;
    applyStageOutcome(res, { flag: res.clearAttrError, prefix: 'Vegetation attribute ' });
  }
  function cancelAttributeDrafts() {
    return cancelChildDraftsImpl({
      ...sharedDraftIO(),
      guardBlocked: deps.getBusy() || deps.getHeaderWorkflowBusy(),
      guardMessage: 'Wait for the current operation before cancelling attribute drafts.',
      clearDrafts: () => {
        attributeDrafts = {};
      },
      bumpRevision: data.bumpChildRevision,
      successMessage:
        'Vegetation attribute drafts cancelled. Stored data and history were unchanged; current rows reloaded.',
      reloadErrorMessage: 'Vegetation attribute drafts cancelled, but rows could not be reloaded. Reopen the plot',
    });
  }
  function saveAttributeDrafts() {
    const updates = vegetationAttributeUpdates(attributeDrafts);
    return saveChildDraftsImpl({
      ...sharedDraftIO(),
      disabled: attributeEditingDisabled,
      guardMessage: 'Save a clean, unlocked header with available references before saving attribute drafts.',
      hasUpdates: updates.length > 0,
      noChangeMessage: 'No vegetation attribute values changed.',
      clearEmpty: () => {
        attributeDrafts = {};
      },
      commit: async () => {
        const plot = deps.getDraft().plotNumber;
        await deps.plotService.UpdateVegetationAttributes(plot, updates);
        data.noteChildWrite(plot);
      },
      clearOnCommit: () => {
        attributeDrafts = {};
      },
      buildSuccessMessage: () => `Saved ${updates.length} vegetation attribute row drafts.`,
      committedRefreshPrefix: 'Vegetation attributes committed, but refresh failed. Reopen the plot before editing',
      failedPrefix: 'Vegetation attribute save failed; drafts retained',
    });
  }

  function cancelPersonalSpecies() {
    return vegLifecycle.cancelPersonalSpecies();
  }
  function cancelVegetationDeletion() {
    return vegLifecycle.cancelVegetationDeletion();
  }
  function cancelVegetationCreation() {
    return vegLifecycle.cancelVegetationCreation();
  }
  function saveVegetationCreation() {
    return vegLifecycle.saveVegetationCreation();
  }

  function resetForPlot() {
    heightDrafts = {};
    otherDrafts = {};
    soilDrafts = {};
    attributeDrafts = {};
    collectedDrafts = {};
    speciesDrafts = {};
    speciesChoices = {};
    vegLifecycle.resetForPlot();
    refs.resetForPlot();
    data.resetForPlot();
  }

  function disposeAll() {
    speciesChoiceRequest += 1;
    deletionRequest += 1;
    for (const r of [speciesChoiceReads, deletionReads]) r.cancelAll();
    refs.disposeAll();
    data.disposeAll();
  }

  function saveDraftHandler(): (() => Promise<void | boolean>) | null {
    return firstMatch<() => Promise<void | boolean>>([
      [() => creationDraft !== null, () => saveVegetationCreation()],
      [() => heightUnsaved, () => saveHeightDrafts()],
      [() => otherUnsaved, () => saveOtherDrafts()],
      [() => soilUnsaved, () => saveSoilDrafts()],
      [() => attributeUnsaved, () => saveAttributeDrafts()],
      [() => collectedUnsaved, () => saveCollectedDrafts()],
      [() => speciesUnsaved, () => saveSpeciesDrafts()],
    ]);
  }

  function undoDraftHandler(): (() => void) | null {
    return firstMatch<() => void>([
      [() => personalDraft !== null, () => cancelPersonalSpecies()],
      [() => deletionReview !== null, () => void cancelVegetationDeletion()],
      [() => creationDraft !== null, () => void cancelVegetationCreation()],
      [() => heightUnsaved, () => void cancelHeightDrafts()],
      [() => otherUnsaved, () => void cancelOtherDrafts()],
      [() => soilUnsaved, () => void cancelSoilDrafts()],
      [() => attributeUnsaved, () => void cancelAttributeDrafts()],
      [() => collectedUnsaved, () => void cancelCollectedDrafts()],
      [() => speciesUnsaved, () => void cancelSpeciesDrafts()],
    ]);
  }

  function saveBlockedReason(): string | null {
    return firstMatch<string>([
      [
        () => personalDraft !== null,
        'Save the personal definition explicitly or Cancel its entry; ordinary plot Save never writes the user database.',
      ],
      [
        () => deletionReview !== null,
        'Confirm reviewed vegetation deletion explicitly or Cancel deletion review; ordinary Save never deletes rows.',
      ],
    ]);
  }

  function lockBlockedReason(): string | null {
    return firstMatch<string>([
      [
        () => personalDraft !== null,
        'Save the personal definition explicitly or Cancel its entry before changing the plot lock.',
      ],
      [() => creationDraft !== null, 'Save or Cancel vegetation creation before changing the plot lock.'],
      [() => deletionReview !== null, 'Confirm or Cancel vegetation deletion review before changing the plot lock.'],
      [() => heightUnsaved, 'Save or Cancel height drafts before changing the plot lock.'],
      [() => otherUnsaved, 'Save or Cancel Other drafts before changing the plot lock.'],
      [() => soilUnsaved, 'Save or Cancel soil drafts before changing the plot lock.'],
      [() => attributeUnsaved, 'Save or Cancel vegetation attribute drafts before changing the plot lock.'],
      [() => collectedUnsaved, 'Save or Cancel Collected drafts before changing the plot lock.'],
      [() => speciesUnsaved, 'Save or Cancel species drafts before changing the plot lock.'],
    ]);
  }

  function hasInvalidDrafts(): boolean {
    return (
      heightInvalid.length > 0 ||
      otherInvalid.length > 0 ||
      soilInvalid.length > 0 ||
      attributeInvalid.length > 0 ||
      speciesInvalid.length > 0 ||
      deletionReview !== null ||
      vegLifecycle.creationInvalid.length > 0
    );
  }

  function saveReasonFields() {
    return {
      hasPersonalDraft: personalDraft !== null,
      hasDeletionReview: deletionReview !== null,
      creationInvalidCount: vegLifecycle.creationInvalid.length,
      hasCreationDraft: creationDraft !== null,
      speciesReferenceReady: refs.speciesReferenceReady,
      speciesReferenceBusy: refs.speciesReferenceBusy,
      hasNewChild: data.newChild !== null,
      otherInvalidCount: otherInvalid.length,
      soilInvalidCount: soilInvalid.length,
      soilUnsaved,
      soilReferenceReady: refs.soilReferenceReady,
      soilReferenceBusy: refs.soilReferenceBusy,
      attributeInvalidCount: attributeInvalid.length,
      attributeUnsaved,
      attributeReferenceReady: refs.attributeReferenceReady,
      attributeReferenceBusy: refs.attributeReferenceBusy,
      speciesInvalidCount: speciesInvalid.length,
      speciesUnsaved,
    };
  }

  return buildFS882ChildWorkflowsApi(data, refs, vegLifecycle, {
    get heightDrafts() {
      return heightDrafts;
    },
    set heightDrafts(v: HeightDrafts) {
      heightDrafts = v;
    },
    get heightUnsaved() {
      return heightUnsaved;
    },
    get heightInvalid() {
      return heightInvalid;
    },
    get heightNotices() {
      return heightNotices;
    },
    get heightEditingDisabled() {
      return heightEditingDisabled;
    },
    get otherDrafts() {
      return otherDrafts;
    },
    set otherDrafts(v: OtherDrafts) {
      otherDrafts = v;
    },
    get otherUnsaved() {
      return otherUnsaved;
    },
    get otherInvalid() {
      return otherInvalid;
    },
    get otherEditingDisabled() {
      return otherEditingDisabled;
    },
    get soilDrafts() {
      return soilDrafts;
    },
    set soilDrafts(v: SoilDrafts) {
      soilDrafts = v;
    },
    get soilUnsaved() {
      return soilUnsaved;
    },
    get soilInvalid() {
      return soilInvalid;
    },
    get soilEditingDisabled() {
      return soilEditingDisabled;
    },
    get attributeDrafts() {
      return attributeDrafts;
    },
    set attributeDrafts(v: VegetationAttributeDrafts) {
      attributeDrafts = v;
    },
    get attributeUnsaved() {
      return attributeUnsaved;
    },
    get attributeInvalid() {
      return attributeInvalid;
    },
    get attributeEditingDisabled() {
      return attributeEditingDisabled;
    },
    get collectedDrafts() {
      return collectedDrafts;
    },
    set collectedDrafts(v: CollectedDrafts) {
      collectedDrafts = v;
    },
    get collectedUnsaved() {
      return collectedUnsaved;
    },
    get collectedNotices() {
      return collectedNotices;
    },
    get collectedEditingDisabled() {
      return collectedEditingDisabled;
    },
    get speciesDrafts() {
      return speciesDrafts;
    },
    set speciesDrafts(v: SpeciesDrafts) {
      speciesDrafts = v;
    },
    get speciesChoices() {
      return speciesChoices;
    },
    get speciesUnsaved() {
      return speciesUnsaved;
    },
    get speciesInvalid() {
      return speciesInvalid;
    },
    get speciesNotices() {
      return speciesNotices;
    },
    get speciesDecisionBusy() {
      return speciesDecisionBusy;
    },
    get speciesEditingDisabled() {
      return speciesEditingDisabled;
    },
    get anyOrdinaryUnsaved() {
      return anyOrdinaryUnsaved;
    },
    get anyDraftOrReviewUnsaved() {
      return anyDraftOrReviewUnsaved;
    },
    get anyBusy() {
      return anyBusy;
    },
    loadSpeciesReferences,
    loadSoilSuggestions,
    loadAttributeSuggestions,
    stageSpeciesCell,
    reviewSpeciesChoices,
    chooseSpeciesCode,
    cancelSpeciesDrafts,
    saveSpeciesDrafts,
    stageCollectedCell,
    cancelCollectedDrafts,
    saveCollectedDrafts,
    stageHeightCell,
    cancelHeightDrafts,
    saveHeightDrafts,
    stageOtherCell,
    cancelOtherDrafts,
    saveOtherDrafts,
    stageSoilCell,
    cancelSoilDrafts,
    saveSoilDrafts,
    stageAttributeCell,
    cancelAttributeDrafts,
    saveAttributeDrafts,
    resetForPlot,
    disposeAll,
    saveDraftHandler,
    undoDraftHandler,
    saveBlockedReason,
    lockBlockedReason,
    hasInvalidDrafts,
    saveReasonFields,
  });
}

export type FS882ChildWorkflowsController = ReturnType<typeof createFS882ChildWorkflows>;
