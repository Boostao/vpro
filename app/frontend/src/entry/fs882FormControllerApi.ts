import type { FS882Header, PlotEntryService } from '../../bindings/github.com/boostao/vpro/app';
import type { bindContextPlots } from '../shared/contextPlots';
import type { ClassicCardId, ClassicLayoutMode } from './classicFS882Helpers';
import type { FormValidationItem } from './formValidationSummary';
import type { FS882TabId, ProjectStateValue } from './fs882FormControllerTypes';
import type { EditorCloseState } from './fs882FormSivi';
import type { VegetationMode } from './paperLayout';
import type { FS882ChildWorkflowsController } from './useFS882ChildWorkflows.svelte';
import type { FS882DerivedGatesController } from './useFS882DerivedGates.svelte';
import type { FS882EditLockController } from './useFS882EditLock.svelte';
import type { FS882PlotIOController } from './useFS882PlotIO.svelte';
import type { FS882SubEditorsController } from './useFS882SubEditors.svelte';
import type { SiviSessionsController } from './useSiviSessions.svelte';
import type { WorkingUnitSession } from './workingUnitEditor';

export interface FS882ControllerCoreFacade {
  contextId: string;
  siviContextId: string;
  siviStandalone: boolean;
  PlotService: typeof PlotEntryService & ReturnType<typeof bindContextPlots>;
  workingUnitSession: WorkingUnitSession & { plot: string };
  children: FS882ChildWorkflowsController;
  sivi: SiviSessionsController;
  get standaloneTwoPage(): boolean;
  get pState(): ProjectStateValue;
  get visibleTabs(): { id: FS882TabId; label: string; helpId?: string; sivi?: boolean; card?: boolean }[];
  get activeTab(): FS882TabId;
  set activeTab(v: FS882TabId);
  get container(): HTMLDivElement | undefined;
  set container(v: HTMLDivElement | undefined);
  get vegetationMode(): VegetationMode;
  set vegetationMode(v: VegetationMode);
  get extendedShrubs(): boolean;
  get busy(): boolean;
  set busy(v: boolean);
  get mensurationDirty(): boolean;
  set mensurationDirty(v: boolean);
  get mensurationBusy(): boolean;
  set mensurationBusy(v: boolean);
  get error(): string | null;
  set error(v: string | null);
  get dirty(): boolean;
  get headerValidation(): Record<string, string>;
  set headerValidation(v: Record<string, string>);
  get capabilities(): Record<string, boolean | undefined>;
  get capabilitiesReady(): boolean;
  set capabilitiesReady(v: boolean);
  get masterAllowed(): boolean;
  get headerRevision(): number;
  get draft(): FS882Header;
  set draft(v: FS882Header);
  get original(): FS882Header | null;
  set original(v: FS882Header | null);
  get projectIdDatalist(): string[];
  get separateSUSelected(): boolean;
  get layoutMode(): ClassicLayoutMode;
  set layoutMode(v: ClassicLayoutMode);
  get splitLeftCard(): ClassicCardId;
  set splitLeftCard(v: ClassicCardId);
  get splitRightCard(): ClassicCardId;
  set splitRightCard(v: ClassicCardId);
  setExtendedShrubs: (next: boolean) => void;
  vegetationNotesTab: () => Promise<void>;
  sourceEnter: (event: KeyboardEvent) => void;
  markDirty: () => void;
  validateHeader: (key: string, message: string | null) => void;
  stageSnowCoverRegime: (raw: string) => void;
  stageActiveLayerDepth: (raw: string) => void;
  handleValidationJump: (item: FormValidationItem) => Promise<void>;
  applyDiagnosticHumusThickness: (v: number) => void;
  applyDiagnosticSMR: (smr: string) => void;
  applyDiagnosticSNR: (snr: string) => void;
  registerMensurationSave: (handler: (() => Promise<void>) | null) => void;
  saveMensuration: () => Promise<void>;
  getCloseState: () => EditorCloseState;
}

export function buildFS882ControllerApi(
  core: FS882ControllerCoreFacade,
  gates: FS882DerivedGatesController,
  subEditors: FS882SubEditorsController,
  editLockState: FS882EditLockController,
  plotIO: FS882PlotIOController
) {
  return {
    contextId: core.contextId,
    siviContextId: core.siviContextId,
    siviStandalone: core.siviStandalone,
    PlotService: core.PlotService,
    workingUnitSession: core.workingUnitSession,
    children: core.children,
    sivi: core.sivi,
    twoPageSessions: subEditors.twoPageSessions,
    twoPageCommonSessions: subEditors.twoPageCommonSessions,
    twoPageEntrySessions: subEditors.twoPageEntrySessions,
    get standaloneTwoPage() {
      return core.standaloneTwoPage;
    },
    get pState() {
      return core.pState;
    },
    get visibleTabs() {
      return core.visibleTabs;
    },
    get activeTab() {
      return core.activeTab;
    },
    set activeTab(v: FS882TabId) {
      core.activeTab = v;
    },
    get container() {
      return core.container;
    },
    set container(v: HTMLDivElement | undefined) {
      core.container = v;
    },
    get fieldCardModalOpen() {
      return subEditors.fieldCardModalOpen;
    },
    set fieldCardModalOpen(v: boolean) {
      subEditors.fieldCardModalOpen = v;
    },
    get fieldCardSplitOpen() {
      return subEditors.fieldCardSplitOpen;
    },
    set fieldCardSplitOpen(v: boolean) {
      subEditors.fieldCardSplitOpen = v;
    },
    get vegetationMode() {
      return core.vegetationMode;
    },
    set vegetationMode(v: VegetationMode) {
      core.vegetationMode = v;
    },
    get extendedShrubs() {
      return core.extendedShrubs;
    },
    get managePlotOpen() {
      return subEditors.managePlotOpen;
    },
    set managePlotOpen(v: boolean) {
      subEditors.managePlotOpen = v;
    },
    get busy() {
      return core.busy || core.mensurationBusy;
    },
    set busy(v: boolean) {
      core.busy = v;
    },
    get mensurationDirty() {
      return core.mensurationDirty;
    },
    set mensurationDirty(v: boolean) {
      core.mensurationDirty = v;
    },
    get mensurationBusy() {
      return core.mensurationBusy;
    },
    set mensurationBusy(v: boolean) {
      core.mensurationBusy = v;
    },
    get coordinateBusy() {
      return subEditors.coordinateBusy;
    },
    set coordinateBusy(v: boolean) {
      subEditors.coordinateBusy = v;
    },
    get workingUnitBusy() {
      return subEditors.workingUnitBusy;
    },
    set workingUnitBusy(v: boolean) {
      subEditors.workingUnitBusy = v;
    },
    get qualityBusy() {
      return subEditors.qualityBusy;
    },
    set qualityBusy(v: boolean) {
      subEditors.qualityBusy = v;
    },
    get siteCodeBusy() {
      return subEditors.siteCodeBusy;
    },
    set siteCodeBusy(v: boolean) {
      subEditors.siteCodeBusy = v;
    },
    get regionCodeBusy() {
      return subEditors.regionCodeBusy;
    },
    set regionCodeBusy(v: boolean) {
      subEditors.regionCodeBusy = v;
    },
    get soilCodeBusy() {
      return subEditors.soilCodeBusy;
    },
    set soilCodeBusy(v: boolean) {
      subEditors.soilCodeBusy = v;
    },
    get geologyCodeBusy() {
      return subEditors.geologyCodeBusy;
    },
    set geologyCodeBusy(v: boolean) {
      subEditors.geologyCodeBusy = v;
    },
    get parentCodeBusy() {
      return subEditors.parentCodeBusy;
    },
    set parentCodeBusy(v: boolean) {
      subEditors.parentCodeBusy = v;
    },
    get drainageBusy() {
      return subEditors.drainageBusy;
    },
    set drainageBusy(v: boolean) {
      subEditors.drainageBusy = v;
    },
    get codeCheckOpen() {
      return subEditors.codeCheckOpen;
    },
    set codeCheckOpen(v: boolean) {
      subEditors.codeCheckOpen = v;
    },
    get codeCheckBusy() {
      return subEditors.codeCheckBusy;
    },
    set codeCheckBusy(v: boolean) {
      subEditors.codeCheckBusy = v;
    },
    get codeCheckEditor() {
      return subEditors.codeCheckEditor;
    },
    set codeCheckEditor(v) {
      subEditors.codeCheckEditor = v;
    },
    get metadataOpen() {
      return subEditors.metadataOpen;
    },
    set metadataOpen(v: boolean) {
      subEditors.metadataOpen = v;
    },
    get metadataBusy() {
      return subEditors.metadataBusy;
    },
    set metadataBusy(v: boolean) {
      subEditors.metadataBusy = v;
    },
    get metadataEditor() {
      return subEditors.metadataEditor;
    },
    set metadataEditor(v) {
      subEditors.metadataEditor = v;
    },
    get pictureBusy() {
      return subEditors.pictureBusy;
    },
    set pictureBusy(v: boolean) {
      subEditors.pictureBusy = v;
    },
    get twoPageOpen() {
      return subEditors.twoPageOpen;
    },
    set twoPageOpen(v: boolean) {
      subEditors.twoPageOpen = v;
    },
    get twoPageScope() {
      return subEditors.twoPageScope;
    },
    set twoPageScope(v: 'extra' | 'common' | 'entry') {
      subEditors.twoPageScope = v;
    },
    get twoPageEntryInitialForm() {
      return subEditors.twoPageEntryInitialForm;
    },
    get twoPageBusy() {
      return subEditors.twoPageBusy;
    },
    set twoPageBusy(v: boolean) {
      subEditors.twoPageBusy = v;
    },
    get twoPageProject() {
      return subEditors.twoPageProject;
    },
    set twoPageProject(v: string | null) {
      subEditors.twoPageProject = v;
    },
    get twoPageRevision() {
      return subEditors.twoPageRevision;
    },
    set twoPageRevision(v: number) {
      subEditors.twoPageRevision = v;
    },
    get twoPageEditor() {
      return subEditors.twoPageEditor;
    },
    set twoPageEditor(v) {
      subEditors.twoPageEditor = v;
    },
    get twoPageSoilBusy() {
      return subEditors.twoPageSoilBusy;
    },
    get twoPageSoilBlocked() {
      return subEditors.twoPageSoilBlocked;
    },
    get twoPageVegetationBusy() {
      return subEditors.twoPageVegetationBusy;
    },
    get twoPageVegetationBlocked() {
      return subEditors.twoPageVegetationBlocked;
    },
    get environmentSUOpen() {
      return subEditors.environmentSUOpen;
    },
    set environmentSUOpen(v: boolean) {
      subEditors.environmentSUOpen = v;
    },
    get environmentSUDirection() {
      return subEditors.environmentSUDirection;
    },
    get environmentSUEditor() {
      return subEditors.environmentSUEditor;
    },
    set environmentSUEditor(v) {
      subEditors.environmentSUEditor = v;
    },
    get profileReviewOpen() {
      return subEditors.profileReviewOpen;
    },
    set profileReviewOpen(v: boolean) {
      subEditors.profileReviewOpen = v;
    },
    get profileReviewBusy() {
      return subEditors.profileReviewBusy;
    },
    set profileReviewBusy(v: boolean) {
      subEditors.profileReviewBusy = v;
    },
    get profileReviewBlocked() {
      return subEditors.profileReviewBlocked;
    },
    set profileReviewBlocked(v: boolean) {
      subEditors.profileReviewBlocked = v;
    },
    get profileEditor() {
      return subEditors.profileEditor;
    },
    set profileEditor(v) {
      subEditors.profileEditor = v;
    },
    get error() {
      return core.error;
    },
    set error(v: string | null) {
      core.error = v;
    },
    get dirty() {
      return core.dirty;
    },
    get headerValidation() {
      return core.headerValidation;
    },
    set headerValidation(v: Record<string, string>) {
      core.headerValidation = v;
    },
    get capabilities() {
      return core.capabilities;
    },
    set capabilitiesReady(v: boolean) {
      core.capabilitiesReady = v;
    },
    get capabilitiesReady() {
      return core.capabilitiesReady;
    },
    get masterAllowed() {
      return core.masterAllowed;
    },
    get headerRevision() {
      return core.headerRevision;
    },
    get loadRequest() {
      return plotIO.loadRequest;
    },
    get draft() {
      return core.draft;
    },
    set draft(v: FS882Header) {
      core.draft = v;
    },
    get original() {
      return core.original;
    },
    set original(v: FS882Header | null) {
      core.original = v;
    },
    get projectIdDatalist() {
      return core.projectIdDatalist;
    },
    get separateSUSelected() {
      return core.separateSUSelected;
    },
    get otherHeaderWorkflowBusy() {
      return gates.otherHeaderWorkflowBusy;
    },
    get headerWorkflowBusy() {
      return gates.headerWorkflowBusy;
    },
    get tabWorkflowBusy() {
      return gates.tabWorkflowBusy;
    },
    get siviCreationPeerUnsaved() {
      return gates.siviCreationPeerUnsaved;
    },
    get nonParentChildUnsaved() {
      return gates.nonParentChildUnsaved;
    },
    get childUnsaved() {
      return gates.childUnsaved;
    },
    get sourceHeaderValues() {
      return gates.sourceHeaderValues;
    },
    get snowCoverRegimeInput() {
      return gates.snowCoverRegimeInput;
    },
    get activeLayerDepthInput() {
      return gates.activeLayerDepthInput;
    },
    get arcticInputsDisabled() {
      return gates.arcticInputsDisabled;
    },
    get headerInputsDisabled() {
      return gates.headerInputsDisabled;
    },
    get nonArcticHeaderDirty() {
      return gates.nonArcticHeaderDirty;
    },
    get twoPageLinkedParentBlocked() {
      return gates.twoPageLinkedParentBlocked;
    },
    get twoPageSoilParentBlocked() {
      return gates.twoPageSoilParentBlocked;
    },
    get childParentDisabled() {
      return gates.childParentDisabled;
    },
    get auditGateReason() {
      return gates.auditGateReason;
    },
    get validationSummaryItems() {
      return gates.validationSummaryItems;
    },
    get fieldCardViewModel() {
      return gates.fieldCardViewModel;
    },
    get effectiveFormDirty() {
      return gates.effectiveFormDirty;
    },
    get isHeaderConflict() {
      return gates.isHeaderConflict;
    },
    get editLock() {
      return editLockState.editLock;
    },
    get authEditLocked() {
      return editLockState.authEditLocked;
    },
    get layoutMode() {
      return core.layoutMode;
    },
    set layoutMode(v: ClassicLayoutMode) {
      core.layoutMode = v;
    },
    get splitLeftCard() {
      return core.splitLeftCard;
    },
    set splitLeftCard(v: ClassicCardId) {
      core.splitLeftCard = v;
    },
    get splitRightCard() {
      return core.splitRightCard;
    },
    set splitRightCard(v: ClassicCardId) {
      core.splitRightCard = v;
    },
    get visibleCards() {
      return gates.visibleCards;
    },
    refreshEditLock: editLockState.refreshEditLock,
    requestSignIn: editLockState.requestSignIn,
    setExtendedShrubs: core.setExtendedShrubs,
    loadSubEditor: subEditors.loadSubEditor,
    vegetationNotesTab: core.vegetationNotesTab,
    sourceEnter: core.sourceEnter,
    markDirty: core.markDirty,
    validateHeader: core.validateHeader,
    stageSnowCoverRegime: core.stageSnowCoverRegime,
    stageActiveLayerDepth: core.stageActiveLayerDepth,
    linkedVegetationParentBlocked: subEditors.linkedVegetationParentBlocked,
    handleValidationJump: core.handleValidationJump,
    openSpeciesCodeCheck: subEditors.openSpeciesCodeCheck,
    canOpenProjectMetadata: subEditors.canOpenProjectMetadata,
    openProjectMetadata: subEditors.openProjectMetadata,
    canOpenMetadataInPlace: subEditors.canOpenMetadataInPlace,
    openTwoPageReview: subEditors.openTwoPageReview,
    openProfileSUFromTwoPage: subEditors.openProfileSUFromTwoPage,
    openProfileReviewFromToolbar: subEditors.openProfileReviewFromToolbar,
    applyDiagnosticHumusThickness: core.applyDiagnosticHumusThickness,
    applyDiagnosticSMR: core.applyDiagnosticSMR,
    applyDiagnosticSNR: core.applyDiagnosticSNR,
    registerMensurationSave: core.registerMensurationSave,
    saveMensuration: core.saveMensuration,
    refreshTwoPagePeers: subEditors.refreshTwoPagePeers,
    invalidateAfterSUTransfer: plotIO.invalidateAfterSUTransfer,
    invalidateAfterSpeciesCodeCheck: plotIO.invalidateAfterSpeciesCodeCheck,
    invalidateAfterProjectMetadata: plotIO.invalidateAfterProjectMetadata,
    openEnvironmentSU: subEditors.openEnvironmentSU,
    openExternalSUEnvironment: subEditors.openExternalSUEnvironment,
    refreshAfterRestore: plotIO.refreshAfterRestore,
    load: plotIO.load,
    save: plotIO.save,
    getCloseState: core.getCloseState,
    saveForClose: plotIO.saveForClose,
    undo: plotIO.undo,
    toggleLock: plotIO.toggleLock,
  };
}
