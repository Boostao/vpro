import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
import type { ReadRequests } from '../shared/readRequests';
import type { SiviLifecycleSessionsController } from './useSiviLifecycleSessions.svelte';
import type { SiviParentSessionsController } from './useSiviParentSessions.svelte';
import type { SiviVegSessionsController } from './useSiviVegSessions.svelte';

export interface SiviSessionsDeps {
  contextId: string;
  reads: ReadRequests;
  getActiveContextId: () => string | undefined;
  getActiveProject: () => string | undefined;
  getOriginal: () => FS882Header | null;
  getDraftLocked: () => boolean;
  getBusy: () => boolean;
  getDirty: () => boolean;
  getNonArcticHeaderDirty: () => boolean;
  getCapabilitiesReady: () => boolean;
  getHeaderValidationCount: () => number;
  getOtherHeaderWorkflowBusy: () => boolean;
  getHeaderWorkflowBusy: () => boolean;
  getPictureBusy: () => boolean;
  getChildParentDisabled: () => boolean;
  getOrdinaryChildPeerUnsaved: () => boolean;
  getHasPersonalDraft: () => boolean;
  getSiviCreationPeerUnsaved: () => boolean;
  getNonParentChildUnsaved: () => boolean;
  getChildUnsaved: () => boolean;
  getCurrentError: () => string | null;
  setError: (msg: string | null) => void;
  setSuccess: (msg: string | null) => void;
  invalidateCapabilities: () => void;
  onShowParentTab: () => void;
  loadChildData: (plot: string) => Promise<void>;
  applyRefreshedHeader: (header: FS882Header) => void;
}

export interface SiviSessionsFacadeMethods {
  getAnyBusy: () => boolean;
  refreshAllParentPeers: (plot: string) => Promise<void>;
  refreshProjectMetadata: (plotNumber: string) => Promise<void>;
  blockedLoadReason: () => string | null;
  resetForPlot: () => void;
  initForLoadedPlot: (plot: string, extendedShrubs: boolean) => void;
  disposeAll: () => void;
  saveDraftHandler: () => (() => Promise<void | boolean>) | null;
  undoDraftHandler: () => (() => void) | null;
  lockBlockedReason: () => string | null;
  anySessionBlocked: () => boolean;
  saveReasonFields: () => {
    siviParentActionUnsaved: boolean;
    siviParentActionClose: SiviParentSessionsController['parentActionClose'];
    siviParentWriteUnsaved: boolean;
    siviParentWriteClose: SiviParentSessionsController['parentWriteClose'];
    siviParentSharedUnsaved: boolean;
    siviParentSharedClose: SiviParentSessionsController['parentSharedClose'];
    siviProjectAssignmentUnsaved: boolean;
    siviProjectAssignmentClose: SiviParentSessionsController['projectAssignmentClose'];
    siviUnsaved: boolean;
    siviClose: SiviVegSessionsController['heightClose'];
    siviCoverUnsaved: boolean;
    siviCoverClose: SiviVegSessionsController['coverClose'];
    siviCombinedUnsaved: boolean;
    siviCombinedClose: SiviVegSessionsController['combinedClose'];
    siviCollectedUnsaved: boolean;
    siviCollectedClose: SiviVegSessionsController['collectedClose'];
    siviSpeciesUnsaved: boolean;
    siviSpeciesClose: SiviVegSessionsController['speciesClose'];
    siviIdentityUnsaved: boolean;
    siviIdentityClose: SiviVegSessionsController['identityClose'];
  };
}

export function buildSiviSessionsApi(
  parent: SiviParentSessionsController,
  veg: SiviVegSessionsController,
  lifecycle: SiviLifecycleSessionsController,
  facade: SiviSessionsFacadeMethods
) {
  return {
    sharedColumns: parent.sharedColumns,
    get parentSession() {
      return parent.parentSession;
    },
    get parentOpen() {
      return parent.parentOpen;
    },
    set parentOpen(v: boolean) {
      parent.parentOpen = v;
    },
    get parentView() {
      return parent.parentView;
    },
    get parentSourceSession() {
      return parent.parentSourceSession;
    },
    get parentSourceView() {
      return parent.parentSourceView;
    },
    get parentBusy() {
      return parent.parentBusy;
    },
    get sourceAuthorityUnknown() {
      return parent.sourceAuthorityUnknown;
    },
    get sourceBarrier() {
      return parent.sourceBarrier;
    },
    get parentSharedSession() {
      return parent.parentSharedSession;
    },
    get parentSharedView() {
      return parent.parentSharedView;
    },
    get parentSharedClose() {
      return parent.parentSharedClose;
    },
    get parentSharedUnsaved() {
      return parent.parentSharedUnsaved;
    },
    get parentSharedEditingDisabled() {
      return parent.parentSharedEditingDisabled;
    },
    get parentWriteSession() {
      return parent.parentWriteSession;
    },
    get parentWriteView() {
      return parent.parentWriteView;
    },
    get parentWriteClose() {
      return parent.parentWriteClose;
    },
    get parentWriteUnsaved() {
      return parent.parentWriteUnsaved;
    },
    get parentWriteEditingDisabled() {
      return parent.parentWriteEditingDisabled;
    },
    get parentActionSession() {
      return parent.parentActionSession;
    },
    get parentActionView() {
      return parent.parentActionView;
    },
    get parentActionClose() {
      return parent.parentActionClose;
    },
    get parentActionUnsaved() {
      return parent.parentActionUnsaved;
    },
    get parentActionEditingDisabled() {
      return parent.parentActionEditingDisabled;
    },
    get projectAssignmentSession() {
      return parent.projectAssignmentSession;
    },
    get projectAssignmentView() {
      return parent.projectAssignmentView;
    },
    get projectAssignmentClose() {
      return parent.projectAssignmentClose;
    },
    get projectAssignmentUnsaved() {
      return parent.projectAssignmentUnsaved;
    },
    get projectAssignmentEditingDisabled() {
      return parent.projectAssignmentEditingDisabled;
    },
    get heightPanelOpen() {
      return veg.heightPanelOpen;
    },
    get heightView() {
      return veg.heightView;
    },
    get heightClose() {
      return veg.heightClose;
    },
    get heightUnsaved() {
      return veg.heightUnsaved;
    },
    get heightEditingDisabled() {
      return veg.heightEditingDisabled;
    },
    get coverPanelOpen() {
      return veg.coverPanelOpen;
    },
    get coverView() {
      return veg.coverView;
    },
    get coverClose() {
      return veg.coverClose;
    },
    get coverUnsaved() {
      return veg.coverUnsaved;
    },
    get coverBusy() {
      return veg.coverBusy;
    },
    get coverReading() {
      return veg.coverReading;
    },
    get coverEditingDisabled() {
      return veg.coverEditingDisabled;
    },
    get combinedPanelOpen() {
      return veg.combinedPanelOpen;
    },
    get combinedView() {
      return veg.combinedView;
    },
    get combinedClose() {
      return veg.combinedClose;
    },
    get combinedUnsaved() {
      return veg.combinedUnsaved;
    },
    get combinedBusy() {
      return veg.combinedBusy;
    },
    get combinedReading() {
      return veg.combinedReading;
    },
    get combinedEditingDisabled() {
      return veg.combinedEditingDisabled;
    },
    get collectedPanelOpen() {
      return veg.collectedPanelOpen;
    },
    get collectedView() {
      return veg.collectedView;
    },
    get collectedClose() {
      return veg.collectedClose;
    },
    get collectedUnsaved() {
      return veg.collectedUnsaved;
    },
    get collectedBusy() {
      return veg.collectedBusy;
    },
    get collectedReading() {
      return veg.collectedReading;
    },
    get collectedEditingDisabled() {
      return veg.collectedEditingDisabled;
    },
    get speciesPanelOpen() {
      return veg.speciesPanelOpen;
    },
    get speciesView() {
      return veg.speciesView;
    },
    get speciesClose() {
      return veg.speciesClose;
    },
    get speciesUnsaved() {
      return veg.speciesUnsaved;
    },
    get speciesBusy() {
      return veg.speciesBusy;
    },
    get speciesReading() {
      return veg.speciesReading;
    },
    get speciesEditingDisabled() {
      return veg.speciesEditingDisabled;
    },
    get identityPanelOpen() {
      return veg.identityPanelOpen;
    },
    get identityView() {
      return veg.identityView;
    },
    get identityClose() {
      return veg.identityClose;
    },
    get identityUnsaved() {
      return veg.identityUnsaved;
    },
    get identityBusy() {
      return veg.identityBusy;
    },
    get identityReading() {
      return veg.identityReading;
    },
    get identityEditingDisabled() {
      return veg.identityEditingDisabled;
    },
    get pictureMetadataSession() {
      return lifecycle.pictureMetadataSession;
    },
    get pictureMetadataClose() {
      return lifecycle.pictureMetadataClose;
    },
    get pictureMetadataPending() {
      return lifecycle.pictureMetadataPending;
    },
    get creationSession() {
      return lifecycle.creationSession;
    },
    get creationView() {
      return lifecycle.creationView;
    },
    get creationClose() {
      return lifecycle.creationClose;
    },
    get creationPending() {
      return lifecycle.creationPending;
    },
    get creationEditingDisabled() {
      return lifecycle.creationEditingDisabled;
    },
    get creationRecoveryDisabled() {
      return lifecycle.creationRecoveryDisabled;
    },
    get deletionView() {
      return lifecycle.deletionView;
    },
    get deletionClose() {
      return lifecycle.deletionClose;
    },
    get deletionPending() {
      return lifecycle.deletionPending;
    },
    get deletionEditingDisabled() {
      return lifecycle.deletionEditingDisabled;
    },
    get deletionRecoveryDisabled() {
      return lifecycle.deletionRecoveryDisabled;
    },
    get restorationView() {
      return lifecycle.restorationView;
    },
    get restorationClose() {
      return lifecycle.restorationClose;
    },
    get restorationPending() {
      return lifecycle.restorationPending;
    },
    get restorationTargets() {
      return lifecycle.restorationTargets;
    },
    get restorationEditingDisabled() {
      return lifecycle.restorationEditingDisabled;
    },
    get restorationRecoveryDisabled() {
      return lifecycle.restorationRecoveryDisabled;
    },
    get creationUndoView() {
      return lifecycle.creationUndoView;
    },
    get creationUndoClose() {
      return lifecycle.creationUndoClose;
    },
    get creationUndoPending() {
      return lifecycle.creationUndoPending;
    },
    get creationUndoEditingDisabled() {
      return lifecycle.creationUndoEditingDisabled;
    },
    get creationUndoRecoveryDisabled() {
      return lifecycle.creationUndoRecoveryDisabled;
    },
    get anyChildUnsaved() {
      return veg.anyChildUnsaved;
    },
    get anyParentUnsaved() {
      return parent.anyParentUnsaved;
    },
    get anyLifecyclePending() {
      return lifecycle.anyLifecyclePending;
    },
    get anyBusy() {
      return facade.getAnyBusy();
    },
    setPresentation: veg.setPresentation,
    refreshAllParentPeers: facade.refreshAllParentPeers,
    refreshProjectMetadata: facade.refreshProjectMetadata,
    parentWriteOperation: parent.parentWriteOperation,
    parentActionOperation: parent.parentActionOperation,
    stageParentAction: parent.stageParentAction,
    projectAssignmentOperation: parent.projectAssignmentOperation,
    stageProjectAssignment: parent.stageProjectAssignment,
    stageParentShared: parent.stageParentShared,
    parentSharedOperation: parent.parentSharedOperation,
    stageParentCell: parent.stageParentCell,
    changeProjectSource: parent.changeProjectSource,
    reloadProjectSource: parent.reloadProjectSource,
    loadParentOriginals: parent.loadParentOriginals,
    showParentPanel: parent.showParentPanel,
    heightOperation: veg.heightOperation,
    stageHeightCell: veg.stageHeightCell,
    showHeightPanel: veg.showHeightPanel,
    coverOperation: veg.coverOperation,
    stageCoverCell: veg.stageCoverCell,
    showCoverPanel: veg.showCoverPanel,
    cancelCoverRead: veg.cancelCoverRead,
    combinedOperation: veg.combinedOperation,
    stageCombinedCell: veg.stageCombinedCell,
    showCombinedPanel: veg.showCombinedPanel,
    cancelCombinedRead: veg.cancelCombinedRead,
    collectedOperation: veg.collectedOperation,
    cycleCollected: veg.cycleCollected,
    showCollectedPanel: veg.showCollectedPanel,
    cancelCollectedRead: veg.cancelCollectedRead,
    speciesOperation: veg.speciesOperation,
    stageSpecies: veg.stageSpecies,
    showSpeciesPanel: veg.showSpeciesPanel,
    cancelSpeciesRead: veg.cancelSpeciesRead,
    identityOperation: veg.identityOperation,
    stageIdentity: veg.stageIdentity,
    showIdentityPanel: veg.showIdentityPanel,
    cancelIdentityRead: veg.cancelIdentityRead,
    creationOperation: lifecycle.creationOperation,
    stageCreation: lifecycle.stageCreation,
    lifecycleOperation: lifecycle.lifecycleOperation,
    stageLifecycle: lifecycle.stageLifecycle,
    creationUndoOperation: lifecycle.creationUndoOperation,
    stageCreationUndo: lifecycle.stageCreationUndo,
    blockedLoadReason: facade.blockedLoadReason,
    resetForPlot: facade.resetForPlot,
    initForLoadedPlot: facade.initForLoadedPlot,
    disposeAll: facade.disposeAll,
    saveDraftHandler: facade.saveDraftHandler,
    undoDraftHandler: facade.undoDraftHandler,
    lockBlockedReason: facade.lockBlockedReason,
    lifecycleCloseOverride: lifecycle.lifecycleCloseOverride,
    creationCloseOverride: lifecycle.creationCloseOverride,
    anySessionBlocked: facade.anySessionBlocked,
    saveReasonFields: facade.saveReasonFields,
  };
}
