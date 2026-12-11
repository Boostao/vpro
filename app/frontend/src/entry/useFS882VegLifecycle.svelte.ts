import type { VegetationDeletionReview } from '../../bindings/github.com/boostao/vpro/app';
import { formatError, type ReadRequests } from '../shared/readRequests';
import { invalidateSpeciesLists } from './entryReferenceCache';
import {
  aCoverSourceNotice,
  cancelChildDraftsImpl,
  type SpeciesChoices,
  type SpeciesDecisionKind,
  type SpeciesDrafts,
} from './fs882FormChildren';
import {
  beginCreationPersonalSpecies,
  beginPersonalSpecies,
  chooseVegetationCreationSpecies,
  confirmVegetationDeletionImpl,
  isVegetationCreationSpeciesUnlisted,
  matchesCreationPersonalSpeciesSource,
  matchesPersonalSpeciesSource,
  personalSpeciesErrors,
  reviewCreationSpeciesChoicesImpl,
  reviewVegetationDeletionImpl,
  savePersonalSpeciesImpl,
  saveVegetationCreationImpl,
  stageVegetationCreation,
  stageVegetationCreationSpecies,
  startVegetationCreationImpl,
  vegetationCreationErrors,
  vegetationCreationSpeciesError,
  type PersonalSpeciesDraft,
  type VegetationCreationDraft,
} from './fs882FormVegDrafts';
import type { FS882ChildDataController } from './useFS882ChildData.svelte';
import type { FS882ChildReferencesController } from './useFS882ChildReferences.svelte';
import type { FS882ChildWorkflowsDeps } from './fs882ChildWorkflowsApi';

export function createFS882VegLifecycle(
  deps: FS882ChildWorkflowsDeps,
  bridge: {
    data: FS882ChildDataController;
    refs: FS882ChildReferencesController;
    speciesChoiceReads: ReadRequests;
    deletionReads: ReadRequests;
    bumpSpeciesChoiceRequest: () => number;
    currentSpeciesChoiceRequest: () => number;
    bumpDeletionRequest: () => number;
    currentDeletionRequest: () => number;
    setSpeciesDecisionBusy: (b: boolean) => void;
    getSpeciesEditingDisabled: () => boolean;
    getSpeciesDrafts: () => SpeciesDrafts;
    setSpeciesDrafts: (d: SpeciesDrafts) => void;
    getSpeciesChoices: () => Record<string, SpeciesChoices>;
    setSpeciesChoices: (c: Record<string, SpeciesChoices>) => void;
  }
) {
  let deletionBusy = $state(false);
  let deletionReview = $state<VegetationDeletionReview | null>(null);
  let creationDraft = $state<VegetationCreationDraft | null>(null);
  let creationChoices = $state<SpeciesChoices | null>(null);
  let personalDraft = $state<PersonalSpeciesDraft | null>(null);
  let savedPersonalCodes = $state<string[]>([]);

  const personalInvalid = $derived(personalDraft ? personalSpeciesErrors(personalDraft) : []);
  const creationInvalid = $derived(
    creationDraft ? vegetationCreationErrors(creationDraft, bridge.refs.speciesLists[creationDraft.form] ?? []) : []
  );
  const creationSpeciesInvalid = $derived(
    creationDraft
      ? vegetationCreationSpeciesError(creationDraft, bridge.refs.speciesLists[creationDraft.form] ?? [])
      : null
  );
  const creationSpeciesUnlisted = $derived(
    creationDraft
      ? isVegetationCreationSpeciesUnlisted(creationDraft, bridge.refs.speciesLists[creationDraft.form] ?? [])
      : false
  );
  const creationNotice = $derived(
    creationDraft && !Object.values(creationDraft.cells).some((cell) => cell?.error !== null)
      ? aCoverSourceNotice(
          creationDraft.form,
          'new',
          Object.fromEntries(Object.entries(creationDraft.cells).map(([field, cell]) => [field, cell?.value]))
        )
      : null
  );

  function startPersonalSpecies(id: number) {
    try {
      if (bridge.getSpeciesEditingDisabled())
        throw new Error(
          'Personal definition creation is unavailable while loading, locked or another workflow is active.'
        );
      const cell = bridge.getSpeciesDrafts()[String(id)];
      const choices = bridge.getSpeciesChoices()[String(id)];
      if (!cell || !choices)
        throw new Error('Review the current unknown code before creating its personal definition.');
      personalDraft = beginPersonalSpecies(id, cell, choices);
      deps.setError(null);
      deps.setSuccess(null);
    } catch (cause) {
      deps.setError(`Personal definition could not start: ${formatError(cause)}`);
    }
  }

  function cancelPersonalSpecies() {
    if (deps.getBusy() || deps.getHeaderWorkflowBusy()) {
      deps.setError('Wait for the personal definition operation before cancelling entry.');
      return;
    }
    personalDraft = null;
    deps.setError(null);
    deps.setSuccess(
      'Personal definition entry cancelled without writes. The original plot species draft or new-row proposal is retained.'
    );
  }

  function personalSourceMatches(proposed: PersonalSpeciesDraft): boolean {
    return proposed.source.kind === 'existing'
      ? matchesPersonalSpeciesSource(proposed, bridge.getSpeciesDrafts()[String(proposed.source.id)])
      : proposed.source.kind === 'creation' && matchesCreationPersonalSpeciesSource(proposed, creationDraft);
  }

  function savePersonalSpecies() {
    return savePersonalSpeciesImpl({
      proposed: personalDraft,
      enabled: true,
      busy: deps.getBusy(),
      headerWorkflowBusy: deps.getHeaderWorkflowBusy(),
      dirty: deps.getDirty(),
      locked: deps.getDraft().locked,
      capabilitiesReady: deps.getCapabilitiesReady(),
      personalSourceMatches,
      speciesChoiceReads: bridge.speciesChoiceReads,
      CreatePersonalSpeciesDefinition: async (req) => {
        const res = await deps.plotService.CreatePersonalSpeciesDefinition(req);
        invalidateSpeciesLists(deps.contextId);
        return res;
      },
      ListVegetationSpeciesUsers: (req) => deps.plotService.ListVegetationSpeciesUsers(req),
      ListVegetationSpeciesAliases: (req) => deps.plotService.ListVegetationSpeciesAliases(req),
      getSpeciesDrafts: bridge.getSpeciesDrafts,
      getSpeciesChoices: bridge.getSpeciesChoices,
      getCreationDraft: () => creationDraft,
      getSavedPersonalCodes: () => savedPersonalCodes,
      setBusy: deps.setBusy,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
      setPersonalDraft: (d) => {
        personalDraft = d;
      },
      setSavedPersonalCodes: (c) => {
        savedPersonalCodes = c;
      },
      setSpeciesDrafts: bridge.setSpeciesDrafts,
      setSpeciesChoices: bridge.setSpeciesChoices,
      setCreationDraft: (d) => {
        creationDraft = d;
      },
      setCreationChoices: (c) => {
        creationChoices = c;
      },
      bumpChildRevision: bridge.data.bumpChildRevision,
      invalidateCapabilities: deps.invalidateCapabilities,
    });
  }

  function startVegetationCreation(form: string) {
    startVegetationCreationImpl({
      allowed: Boolean(
        !deps.getChildParentDisabled() &&
        !deps.getChildUnsaved() &&
        bridge.refs.speciesReferenceReady &&
        !bridge.refs.speciesReferenceBusy
      ),
      form,
      setCreationDraft: (d) => {
        creationDraft = d;
      },
      setCreationChoices: (c) => {
        creationChoices = c;
      },
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }

  function stageCreationCell(column: string, raw: string) {
    if (!creationDraft || personalDraft !== null || deps.getBusy() || deps.getHeaderWorkflowBusy()) {
      deps.setError('An available creation draft without personal metadata entry is required before editing.');
      return;
    }
    try {
      creationDraft = stageVegetationCreation(creationDraft, column, raw);
      deps.setError(null);
      deps.setSuccess(null);
    } catch (cause) {
      deps.setError(`Vegetation creation input rejected: ${formatError(cause)}`);
    }
  }

  function stageCreationSpecies(raw: string) {
    if (!creationDraft || personalDraft !== null || deps.getBusy() || deps.getHeaderWorkflowBusy()) {
      deps.setError('An available creation draft without personal metadata entry is required before editing species.');
      return;
    }
    creationDraft = stageVegetationCreationSpecies(creationDraft, raw);
    creationChoices = null;
    deps.setError(null);
    deps.setSuccess(null);
  }

  function reviewCreationSpeciesChoices() {
    return reviewCreationSpeciesChoicesImpl({
      enabled: true,
      proposed: creationDraft,
      canReview: Boolean(
        creationDraft &&
        !creationDraft.decision &&
        personalDraft === null &&
        !deps.getBusy() &&
        !deps.getHeaderWorkflowBusy() &&
        !deps.getDraft().locked &&
        deps.getCapabilitiesReady() &&
        bridge.refs.speciesReferenceReady &&
        !bridge.refs.speciesReferenceBusy &&
        (Boolean(creationSpeciesInvalid) || creationSpeciesUnlisted)
      ),
      bumpRequest: bridge.bumpSpeciesChoiceRequest,
      currentRequest: bridge.currentSpeciesChoiceRequest,
      getCreationDraft: () => creationDraft,
      port: {
        speciesChoiceReads: bridge.speciesChoiceReads,
        ListVegetationSpeciesAliases: (req) => deps.plotService.ListVegetationSpeciesAliases(req),
        ListVegetationSpeciesUsers: (req) => deps.plotService.ListVegetationSpeciesUsers(req),
      },
      setDecisionBusy: bridge.setSpeciesDecisionBusy,
      setCreationChoices: (c) => {
        creationChoices = c;
      },
      setError: deps.setError,
    });
  }

  function chooseCreationSpecies(kind: SpeciesDecisionKind, selected?: string) {
    try {
      if (
        !creationDraft ||
        !creationChoices ||
        personalDraft !== null ||
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        deps.getDraft().locked ||
        !deps.getCapabilitiesReady()
      ) {
        throw new Error('Review the available unlocked creation entry before selecting a decision.');
      }
      creationDraft = chooseVegetationCreationSpecies(creationDraft, creationChoices, kind, selected);
      creationChoices = null;
      deps.setError(null);
      deps.setSuccess(null);
    } catch (cause) {
      deps.setError(`Creation species decision failed; draft retained: ${formatError(cause)}`);
    }
  }

  function startCreationPersonalSpecies() {
    try {
      if (
        !creationDraft ||
        !creationChoices ||
        (!creationSpeciesInvalid && !creationSpeciesUnlisted) ||
        personalDraft !== null ||
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        deps.getDraft().locked ||
        !deps.getCapabilitiesReady() ||
        !bridge.refs.speciesReferenceReady ||
        bridge.refs.speciesReferenceBusy
      ) {
        throw new Error('Review the available unlocked unknown creation code before creating its personal definition.');
      }
      personalDraft = beginCreationPersonalSpecies(creationDraft, creationChoices);
      deps.setError(null);
      deps.setSuccess(null);
    } catch (cause) {
      deps.setError(`Creation personal definition could not start: ${formatError(cause)}`);
    }
  }

  function cancelVegetationCreation() {
    return cancelChildDraftsImpl({
      guardBlocked: personalDraft !== null || deps.getBusy() || deps.getHeaderWorkflowBusy(),
      guardMessage:
        personalDraft !== null
          ? 'Cancel personal definition entry before cancelling the new-row proposal.'
          : 'Wait for the current operation before cancelling creation.',
      clearDrafts: () => {
        creationDraft = null;
        creationChoices = null;
      },
      plotNumber: deps.getDraft().plotNumber,
      loadChildData: bridge.data.loadChildData,
      successMessage: savedPersonalCodes.length
        ? 'Vegetation creation cancelled. No project data or history changed; explicitly saved personal definitions remain available.'
        : 'Vegetation creation cancelled. No stored data or history changed; current rows reloaded.',
      reloadErrorMessage: 'Creation cancelled, but rows could not be reloaded. Reopen the plot',
      setBusy: deps.setBusy,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
      invalidateCapabilities: deps.invalidateCapabilities,
    });
  }

  function saveVegetationCreation() {
    return saveVegetationCreationImpl({
      allowed: Boolean(
        creationDraft &&
        personalDraft === null &&
        !deps.getBusy() &&
        !deps.getHeaderWorkflowBusy() &&
        !deps.getDirty() &&
        !deps.getDraft().locked &&
        deps.getCapabilitiesReady() &&
        deps.getOriginal() !== null &&
        bridge.refs.speciesReferenceReady &&
        !bridge.refs.speciesReferenceBusy
      ),
      proposed: creationDraft,
      plotNumber: deps.getDraft().plotNumber,
      speciesLists: bridge.refs.speciesLists,
      CreateSourceVegetation: async (p, r) => {
        const res = await deps.plotService.CreateSourceVegetation(p, r);
        bridge.data.noteChildWrite(p);
        return res;
      },
      loadChildData: bridge.data.loadChildData,
      getVegList: () => bridge.data.vegList,
      setBusy: deps.setBusy,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
      clearCreation: () => {
        creationDraft = null;
        creationChoices = null;
      },
      invalidateCapabilities: deps.invalidateCapabilities,
    });
  }

  function reviewVegetationDeletion(form: string, id: number) {
    return reviewVegetationDeletionImpl({
      enabled: true,
      blocked: deps.getChildParentDisabled() || deps.getChildUnsaved(),
      form,
      id,
      plotNumber: deps.getDraft().plotNumber,
      vegList: bridge.data.vegList,
      sourceRows: bridge.data.sourceRows,
      deletionReads: bridge.deletionReads,
      bumpRequest: bridge.bumpDeletionRequest,
      currentRequest: bridge.currentDeletionRequest,
      getPlotNumber: () => deps.getDraft().plotNumber,
      ReviewVegetationDeletion: (p, f, rowId) => deps.plotService.ReviewVegetationDeletion(p, f, rowId),
      setDeletionBusy: (b) => {
        deletionBusy = b;
      },
      setDeletionReview: (r) => {
        deletionReview = r;
      },
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }

  function cancelVegetationDeletion() {
    return cancelChildDraftsImpl({
      guardBlocked: deps.getBusy() || deps.getHeaderWorkflowBusy(),
      guardMessage: 'Wait for the current operation before cancelling deletion review.',
      clearDrafts: () => {
        deletionReview = null;
      },
      plotNumber: deps.getDraft().plotNumber,
      loadChildData: bridge.data.loadChildData,
      successMessage: 'Vegetation deletion cancelled. No stored data or history changed; current rows reloaded.',
      reloadErrorMessage: 'Deletion review cancelled, but rows could not be reloaded. Reopen the plot',
      setBusy: deps.setBusy,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
      invalidateCapabilities: deps.invalidateCapabilities,
    });
  }

  function confirmVegetationDeletion() {
    return confirmVegetationDeletionImpl({
      allowed: Boolean(
        deletionReview &&
        !deps.getBusy() &&
        !deps.getHeaderWorkflowBusy() &&
        !deps.getDirty() &&
        !deps.getDraft().locked &&
        deps.getCapabilitiesReady() &&
        deps.getOriginal() !== null
      ),
      reviewed: deletionReview,
      plotNumber: deps.getDraft().plotNumber,
      DeleteReviewedVegetation: async (p, r) => {
        const res = await deps.plotService.DeleteReviewedVegetation(p, r);
        bridge.data.noteChildWrite(p);
        return res;
      },
      loadChildData: bridge.data.loadChildData,
      setBusy: deps.setBusy,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
      clearReview: () => {
        deletionReview = null;
      },
      invalidateCapabilities: deps.invalidateCapabilities,
    });
  }

  function resetForPlot() {
    deletionReview = null;
    creationDraft = null;
    creationChoices = null;
    personalDraft = null;
    savedPersonalCodes = [];
  }

  return {
    get deletionBusy() {
      return deletionBusy;
    },
    get deletionReview() {
      return deletionReview;
    },
    set deletionReview(v: VegetationDeletionReview | null) {
      deletionReview = v;
    },
    get creationDraft() {
      return creationDraft;
    },
    set creationDraft(v: VegetationCreationDraft | null) {
      creationDraft = v;
    },
    get creationChoices() {
      return creationChoices;
    },
    get creationInvalid() {
      return creationInvalid;
    },
    get creationSpeciesInvalid() {
      return creationSpeciesInvalid;
    },
    get creationNotice() {
      return creationNotice;
    },
    get personalDraft() {
      return personalDraft;
    },
    set personalDraft(v: PersonalSpeciesDraft | null) {
      personalDraft = v;
    },
    get personalInvalid() {
      return personalInvalid;
    },
    get savedPersonalCodes() {
      return savedPersonalCodes;
    },
    startPersonalSpecies,
    cancelPersonalSpecies,
    savePersonalSpecies,
    startVegetationCreation,
    stageCreationCell,
    stageCreationSpecies,
    reviewCreationSpeciesChoices,
    chooseCreationSpecies,
    startCreationPersonalSpecies,
    cancelVegetationCreation,
    saveVegetationCreation,
    reviewVegetationDeletion,
    cancelVegetationDeletion,
    confirmVegetationDeletion,
    resetForPlot,
  };
}

export type FS882VegLifecycleController = ReturnType<typeof createFS882VegLifecycle>;
