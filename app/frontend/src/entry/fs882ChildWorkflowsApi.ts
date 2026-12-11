import type {
  FS882Header,
  PlotEntryService,
  VegRecord,
  VegetationDeletionReview,
} from '../../bindings/github.com/boostao/vpro/app';
import type { bindContextPlots } from '../shared/contextPlots';
import type { ReadRequests } from '../shared/readRequests';
import type {
  CollectedDrafts,
  HeightDrafts,
  OtherDrafts,
  OtherValue,
  SoilDrafts,
  SoilKind,
  SpeciesChoices,
  SpeciesDecisionKind,
  SpeciesDrafts,
  VegetationAttributeDrafts,
} from './fs882FormChildren';
import type { PersonalSpeciesDraft, VegetationCreationDraft } from './fs882FormVegDrafts';
import type { FS882ChildDataController } from './useFS882ChildData.svelte';
import type { FS882ChildReferencesController } from './useFS882ChildReferences.svelte';
import type { FS882VegLifecycleController } from './useFS882VegLifecycle.svelte';

export interface FS882ChildWorkflowsDeps {
  contextId: string;
  plotService: typeof PlotEntryService & ReturnType<typeof bindContextPlots>;
  reads: ReadRequests;
  getLoadRequest: () => number;
  getDraft: () => FS882Header;
  getOriginal: () => FS882Header | null;
  getBusy: () => boolean;
  setBusy: (b: boolean) => void;
  getDirty: () => boolean;
  getCapabilitiesReady: () => boolean;
  invalidateCapabilities: () => void;
  getHeaderWorkflowBusy: () => boolean;
  getChildParentDisabled: () => boolean;
  getSiviChildUnsaved: () => boolean;
  getChildUnsaved: () => boolean;
  getCurrentError: () => string | null;
  setError: (msg: string | null) => void;
  appendError: (suffix: string) => void;
  setSuccess: (msg: string | null) => void;
  isAuditTabActive?: () => boolean;
  onChildWrite?: (plot: string) => void;
}

export interface FS882ChildDraftsFacade {
  get heightDrafts(): HeightDrafts;
  set heightDrafts(v: HeightDrafts);
  get heightUnsaved(): boolean;
  get heightInvalid(): string[];
  get heightNotices(): string[];
  get heightEditingDisabled(): boolean;
  get otherDrafts(): OtherDrafts;
  set otherDrafts(v: OtherDrafts);
  get otherUnsaved(): boolean;
  get otherInvalid(): string[];
  get otherEditingDisabled(): boolean;
  get soilDrafts(): SoilDrafts;
  set soilDrafts(v: SoilDrafts);
  get soilUnsaved(): boolean;
  get soilInvalid(): string[];
  get soilEditingDisabled(): boolean;
  get attributeDrafts(): VegetationAttributeDrafts;
  set attributeDrafts(v: VegetationAttributeDrafts);
  get attributeUnsaved(): boolean;
  get attributeInvalid(): string[];
  get attributeEditingDisabled(): boolean;
  get collectedDrafts(): CollectedDrafts;
  set collectedDrafts(v: CollectedDrafts);
  get collectedUnsaved(): boolean;
  get collectedNotices(): string[];
  get collectedEditingDisabled(): boolean;
  get speciesDrafts(): SpeciesDrafts;
  set speciesDrafts(v: SpeciesDrafts);
  get speciesChoices(): Record<string, SpeciesChoices>;
  get speciesUnsaved(): boolean;
  get speciesInvalid(): string[];
  get speciesNotices(): string[];
  get speciesDecisionBusy(): boolean;
  get speciesEditingDisabled(): boolean;
  get anyOrdinaryUnsaved(): boolean;
  get anyDraftOrReviewUnsaved(): boolean;
  get anyBusy(): boolean;
  loadSpeciesReferences: () => Promise<void>;
  loadSoilSuggestions: () => Promise<void>;
  loadAttributeSuggestions: () => Promise<void>;
  stageSpeciesCell: (form: string, id: number, raw: string) => void;
  reviewSpeciesChoices: (id: number) => Promise<void>;
  chooseSpeciesCode: (id: number, kind: SpeciesDecisionKind, selected?: string) => void;
  cancelSpeciesDrafts: () => Promise<void>;
  saveSpeciesDrafts: () => Promise<void>;
  stageCollectedCell: (id: number, form: string) => void;
  cancelCollectedDrafts: () => Promise<void>;
  saveCollectedDrafts: () => Promise<void>;
  stageHeightCell: (id: number, col: string, raw: string, form: string) => void;
  cancelHeightDrafts: () => Promise<void>;
  saveHeightDrafts: () => Promise<void>;
  stageOtherCell: (id: number, col: string, raw: OtherValue) => void;
  cancelOtherDrafts: () => Promise<void>;
  saveOtherDrafts: () => Promise<void>;
  stageSoilCell: (kind: SoilKind, id: number, col: string, raw: string) => void;
  cancelSoilDrafts: () => Promise<void>;
  saveSoilDrafts: () => Promise<void>;
  stageAttributeCell: (id: number, col: string, raw: string) => void;
  cancelAttributeDrafts: () => Promise<void>;
  saveAttributeDrafts: () => Promise<void>;
  resetForPlot: () => void;
  disposeAll: () => void;
  saveDraftHandler: () => (() => Promise<void | boolean>) | null;
  undoDraftHandler: () => (() => void) | null;
  saveBlockedReason: () => string | null;
  lockBlockedReason: () => string | null;
  hasInvalidDrafts: () => boolean;
  saveReasonFields: () => {
    hasPersonalDraft: boolean;
    hasDeletionReview: boolean;
    creationInvalidCount: number;
    hasCreationDraft: boolean;
    speciesReferenceReady: boolean;
    speciesReferenceBusy: boolean;
    hasNewChild: boolean;
    otherInvalidCount: number;
    soilInvalidCount: number;
    soilUnsaved: boolean;
    soilReferenceReady: boolean;
    soilReferenceBusy: boolean;
    attributeInvalidCount: number;
    attributeUnsaved: boolean;
    attributeReferenceReady: boolean;
    attributeReferenceBusy: boolean;
    speciesInvalidCount: number;
    speciesUnsaved: boolean;
  };
}

export function buildFS882ChildWorkflowsApi(
  data: FS882ChildDataController,
  refs: FS882ChildReferencesController,
  vegLifecycle: FS882VegLifecycleController,
  drafts: FS882ChildDraftsFacade
) {
  return {
    ordinarySoilUnavailable: data.ordinarySoilUnavailable,
    ordinaryVegetationUnavailable: data.ordinaryVegetationUnavailable,
    get vegList() {
      return data.vegList;
    },
    set vegList(v: VegRecord[]) {
      data.vegList = v;
    },
    get humusList() {
      return data.humusList;
    },
    get mineralList() {
      return data.mineralList;
    },
    get otherList() {
      return data.otherList;
    },
    get auditList() {
      return data.auditList;
    },
    get auditBusy() {
      return data.auditBusy;
    },
    get auditLoadedForPlot() {
      return data.auditLoadedForPlot;
    },
    get childCapabilities() {
      return data.childCapabilities;
    },
    get childRevision() {
      return data.childRevision;
    },
    set childRevision(v: number) {
      data.childRevision = v;
    },
    get vegetationReadUnavailable() {
      return data.vegetationReadUnavailable;
    },
    get historicalSoilUnavailable() {
      return data.historicalSoilUnavailable;
    },
    set historicalSoilUnavailable(v: string | null) {
      data.historicalSoilUnavailable = v;
    },
    get totalTreeCover() {
      return data.totalTreeCover;
    },
    get totalShrubCover() {
      return data.totalShrubCover;
    },
    get totalHerbCover() {
      return data.totalHerbCover;
    },
    get totalMossCover() {
      return data.totalMossCover;
    },
    get lists() {
      return refs.lists;
    },
    get allLists() {
      return refs.allLists;
    },
    get becZoneOptions() {
      return refs.becZoneOptions;
    },
    get becSubZoneOptions() {
      return refs.becSubZoneOptions;
    },
    get becSiteSeriesOptions() {
      return refs.becSiteSeriesOptions;
    },
    getListOptions: refs.getListOptions,
    ensureBecChoices: refs.ensureBecChoices,
    get showSpeciesModal() {
      return refs.showSpeciesModal;
    },
    set showSpeciesModal(v: boolean) {
      refs.showSpeciesModal = v;
    },
    get speciesSearchQuery() {
      return refs.speciesSearchQuery;
    },
    set speciesSearchQuery(v: string) {
      refs.speciesSearchQuery = v;
    },
    get speciesSearchResults() {
      return refs.speciesSearchResults;
    },
    get searchingSpecies() {
      return refs.searchingSpecies;
    },
    get newChild() {
      return data.newChild;
    },
    set newChild(v: 'humus' | 'mineral' | 'other' | null) {
      data.newChild = v;
    },
    get heightDrafts() {
      return drafts.heightDrafts;
    },
    set heightDrafts(v: HeightDrafts) {
      drafts.heightDrafts = v;
    },
    get heightUnsaved() {
      return drafts.heightUnsaved;
    },
    get heightInvalid() {
      return drafts.heightInvalid;
    },
    get heightNotices() {
      return drafts.heightNotices;
    },
    get heightEditingDisabled() {
      return drafts.heightEditingDisabled;
    },
    get otherDrafts() {
      return drafts.otherDrafts;
    },
    set otherDrafts(v: OtherDrafts) {
      drafts.otherDrafts = v;
    },
    get otherUnsaved() {
      return drafts.otherUnsaved;
    },
    get otherInvalid() {
      return drafts.otherInvalid;
    },
    get otherEditingDisabled() {
      return drafts.otherEditingDisabled;
    },
    get soilDrafts() {
      return drafts.soilDrafts;
    },
    set soilDrafts(v: SoilDrafts) {
      drafts.soilDrafts = v;
    },
    get soilUnsaved() {
      return drafts.soilUnsaved;
    },
    get soilInvalid() {
      return drafts.soilInvalid;
    },
    get soilSuggestions() {
      return refs.soilSuggestions;
    },
    get soilReferenceReady() {
      return refs.soilReferenceReady;
    },
    set soilReferenceReady(v: boolean) {
      refs.soilReferenceReady = v;
    },
    get soilReferenceBusy() {
      return refs.soilReferenceBusy;
    },
    set soilReferenceBusy(v: boolean) {
      refs.soilReferenceBusy = v;
    },
    get soilReferenceError() {
      return refs.soilReferenceError;
    },
    get soilEditingDisabled() {
      return drafts.soilEditingDisabled;
    },
    get attributeDrafts() {
      return drafts.attributeDrafts;
    },
    set attributeDrafts(v: VegetationAttributeDrafts) {
      drafts.attributeDrafts = v;
    },
    get attributeUnsaved() {
      return drafts.attributeUnsaved;
    },
    get attributeInvalid() {
      return drafts.attributeInvalid;
    },
    get attributeSuggestions() {
      return refs.attributeSuggestions;
    },
    get attributeReferenceBusy() {
      return refs.attributeReferenceBusy;
    },
    set attributeReferenceBusy(v: boolean) {
      refs.attributeReferenceBusy = v;
    },
    get attributeReferenceError() {
      return refs.attributeReferenceError;
    },
    get attributeEditingDisabled() {
      return drafts.attributeEditingDisabled;
    },
    get collectedDrafts() {
      return drafts.collectedDrafts;
    },
    set collectedDrafts(v: CollectedDrafts) {
      drafts.collectedDrafts = v;
    },
    get collectedUnsaved() {
      return drafts.collectedUnsaved;
    },
    get collectedNotices() {
      return drafts.collectedNotices;
    },
    get collectedEditingDisabled() {
      return drafts.collectedEditingDisabled;
    },
    get speciesDrafts() {
      return drafts.speciesDrafts;
    },
    set speciesDrafts(v: SpeciesDrafts) {
      drafts.speciesDrafts = v;
    },
    get speciesChoices() {
      return drafts.speciesChoices;
    },
    get speciesLists() {
      return refs.speciesLists;
    },
    get speciesUnsaved() {
      return drafts.speciesUnsaved;
    },
    get speciesInvalid() {
      return drafts.speciesInvalid;
    },
    get speciesNotices() {
      return drafts.speciesNotices;
    },
    get speciesDecisionBusy() {
      return drafts.speciesDecisionBusy;
    },
    get speciesReferenceReady() {
      return refs.speciesReferenceReady;
    },
    get speciesReferenceBusy() {
      return refs.speciesReferenceBusy;
    },
    set speciesReferenceBusy(v: boolean) {
      refs.speciesReferenceBusy = v;
    },
    get speciesReferenceError() {
      return refs.speciesReferenceError;
    },
    get speciesEditingDisabled() {
      return drafts.speciesEditingDisabled;
    },
    get personalDraft() {
      return vegLifecycle.personalDraft;
    },
    set personalDraft(v: PersonalSpeciesDraft | null) {
      vegLifecycle.personalDraft = v;
    },
    get personalInvalid() {
      return vegLifecycle.personalInvalid;
    },
    get savedPersonalCodes() {
      return vegLifecycle.savedPersonalCodes;
    },
    get creationDraft() {
      return vegLifecycle.creationDraft;
    },
    set creationDraft(v: VegetationCreationDraft | null) {
      vegLifecycle.creationDraft = v;
    },
    get creationChoices() {
      return vegLifecycle.creationChoices;
    },
    get creationInvalid() {
      return vegLifecycle.creationInvalid;
    },
    get creationSpeciesInvalid() {
      return vegLifecycle.creationSpeciesInvalid;
    },
    get creationNotice() {
      return vegLifecycle.creationNotice;
    },
    get deletionReview() {
      return vegLifecycle.deletionReview;
    },
    set deletionReview(v: VegetationDeletionReview | null) {
      vegLifecycle.deletionReview = v;
    },
    get anyOrdinaryUnsaved() {
      return drafts.anyOrdinaryUnsaved;
    },
    get anyDraftOrReviewUnsaved() {
      return drafts.anyDraftOrReviewUnsaved;
    },
    get anyBusy() {
      return drafts.anyBusy;
    },
    sourceRows: data.sourceRows,
    applyBundleChildren: data.applyBundleChildren,
    loadAuditEntries: data.loadAuditEntries,
    invalidateAuditForPlot: data.invalidateAuditForPlot,
    loadChildData: data.loadChildData,
    loadReferenceLists: refs.loadReferenceLists,
    loadSpeciesReferences: drafts.loadSpeciesReferences,
    ensureSpeciesReferencesLoaded: refs.ensureSpeciesReferencesLoaded,
    loadSoilSuggestions: drafts.loadSoilSuggestions,
    ensureSoilSuggestionsLoaded: refs.ensureSoilSuggestionsLoaded,
    loadAttributeSuggestions: drafts.loadAttributeSuggestions,
    ensureAttributeSuggestionsLoaded: refs.ensureAttributeSuggestionsLoaded,
    searchSpecies: refs.searchSpecies,
    selectSpeciesToAdd: refs.selectSpeciesToAdd,
    stageSpeciesCell: drafts.stageSpeciesCell,
    reviewSpeciesChoices: drafts.reviewSpeciesChoices,
    chooseSpeciesCode: drafts.chooseSpeciesCode,
    cancelSpeciesDrafts: drafts.cancelSpeciesDrafts,
    startPersonalSpecies: vegLifecycle.startPersonalSpecies,
    cancelPersonalSpecies: vegLifecycle.cancelPersonalSpecies,
    savePersonalSpecies: vegLifecycle.savePersonalSpecies,
    saveSpeciesDrafts: drafts.saveSpeciesDrafts,
    stageCollectedCell: drafts.stageCollectedCell,
    cancelCollectedDrafts: drafts.cancelCollectedDrafts,
    saveCollectedDrafts: drafts.saveCollectedDrafts,
    startVegetationCreation: vegLifecycle.startVegetationCreation,
    stageCreationCell: vegLifecycle.stageCreationCell,
    stageCreationSpecies: vegLifecycle.stageCreationSpecies,
    reviewCreationSpeciesChoices: vegLifecycle.reviewCreationSpeciesChoices,
    chooseCreationSpecies: vegLifecycle.chooseCreationSpecies,
    startCreationPersonalSpecies: vegLifecycle.startCreationPersonalSpecies,
    cancelVegetationCreation: vegLifecycle.cancelVegetationCreation,
    saveVegetationCreation: vegLifecycle.saveVegetationCreation,
    reviewVegetationDeletion: vegLifecycle.reviewVegetationDeletion,
    cancelVegetationDeletion: vegLifecycle.cancelVegetationDeletion,
    confirmVegetationDeletion: vegLifecycle.confirmVegetationDeletion,
    stageHeightCell: drafts.stageHeightCell,
    cancelHeightDrafts: drafts.cancelHeightDrafts,
    saveHeightDrafts: drafts.saveHeightDrafts,
    stageOtherCell: drafts.stageOtherCell,
    cancelOtherDrafts: drafts.cancelOtherDrafts,
    saveOtherDrafts: drafts.saveOtherDrafts,
    stageSoilCell: drafts.stageSoilCell,
    cancelSoilDrafts: drafts.cancelSoilDrafts,
    saveSoilDrafts: drafts.saveSoilDrafts,
    stageAttributeCell: drafts.stageAttributeCell,
    cancelAttributeDrafts: drafts.cancelAttributeDrafts,
    saveAttributeDrafts: drafts.saveAttributeDrafts,
    editSourceChild: data.editSourceChild,
    openNewChild: data.openNewChild,
    deleteSourceChild: data.deleteSourceChild,
    deleteVeg: (id: number) => data.deleteSourceChild('SubVegAXL_BC', id),
    deleteHumus: (id: number) => data.deleteSourceChild('SoilHumusXL', id),
    createChild: data.createChild,
    resetForPlot: drafts.resetForPlot,
    disposeAll: drafts.disposeAll,
    saveDraftHandler: drafts.saveDraftHandler,
    undoDraftHandler: drafts.undoDraftHandler,
    saveBlockedReason: drafts.saveBlockedReason,
    lockBlockedReason: drafts.lockBlockedReason,
    hasInvalidDrafts: drafts.hasInvalidDrafts,
    saveReasonFields: drafts.saveReasonFields,
  };
}
