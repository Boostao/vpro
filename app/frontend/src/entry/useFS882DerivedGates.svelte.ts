import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
import { IS_WEB_READONLY } from '../web/runtimeMode';
import { resolveVisibleCards, type ClassicCardId, type ClassicLayoutMode } from './classicFS882Helpers';
import { buildFieldCardViewModel } from './fieldCardPreview';
import { buildFormValidationItems } from './formValidationSummary';
import type { FS882TabId } from './fs882FormControllerTypes';
import { toRecord } from './fs882FormHelpers';
import { isNonArcticHeaderDirty } from './fs882FormLoadSave';
import type { FS882ChildWorkflowsController } from './useFS882ChildWorkflows.svelte';
import type { FS882EditLockController } from './useFS882EditLock.svelte';
import type { FS882SubEditorsController } from './useFS882SubEditors.svelte';
import type { SiviSessionsController } from './useSiviSessions.svelte';

export interface FS882DerivedGatesDeps {
  siviStandalone: boolean;
  children: FS882ChildWorkflowsController;
  sivi: SiviSessionsController;
  subEditors: FS882SubEditorsController;
  editLockState: FS882EditLockController;
  getActiveTab: () => FS882TabId;
  getLayoutMode: () => ClassicLayoutMode;
  getSplitLeftCard: () => ClassicCardId;
  getSplitRightCard: () => ClassicCardId;
  getExtendedShrubs: () => boolean;
  getBusy: () => boolean;
  getError: () => string | null;
  getDirty: () => boolean;
  getMensurationDirty: () => boolean;
  getMensurationBusy: () => boolean;
  getHeaderValidation: () => Record<string, string>;
  getCapabilitiesReady: () => boolean;
  getDraft: () => FS882Header;
  getOriginal: () => FS882Header | null;
  getActiveLayerDepthRaw: () => string | null;
}

export function createFS882DerivedGates(d: FS882DerivedGatesDeps) {
  const { siviStandalone, children, sivi, subEditors, editLockState } = d;

  const independentHeaderWorkflowBusy = $derived(
    subEditors.coordinateBusy ||
      subEditors.workingUnitBusy ||
      subEditors.qualityBusy ||
      subEditors.siteCodeBusy ||
      subEditors.regionCodeBusy ||
      subEditors.soilCodeBusy ||
      subEditors.geologyCodeBusy ||
      subEditors.parentCodeBusy ||
      subEditors.drainageBusy ||
      children.anyBusy ||
      subEditors.codeCheckBusy ||
      subEditors.metadataBusy ||
      subEditors.profileReviewBusy ||
      subEditors.environmentSUOpen ||
      subEditors.externalSUEnvironmentBusy ||
      subEditors.externalSUEnvironmentBlocked ||
      sivi.anyBusy ||
      d.getMensurationBusy()
  );
  const twoPageOpen = $derived(subEditors.twoPageOpen);
  const twoPageBusy = $derived(subEditors.twoPageBusy);
  const otherHeaderWorkflowBusy = $derived(independentHeaderWorkflowBusy || twoPageOpen || twoPageBusy);
  const headerWorkflowBusy = $derived(
    otherHeaderWorkflowBusy ||
      subEditors.pictureBusy ||
      sivi.pictureMetadataPending ||
      subEditors.twoPageSoilBusy ||
      subEditors.twoPageSoilBlocked ||
      subEditors.twoPageVegetationBusy ||
      subEditors.twoPageVegetationBlocked
  );
  const hostEditorBusy = $derived(
    d.getBusy() ||
      sivi.sourceAuthorityUnknown ||
      independentHeaderWorkflowBusy ||
      subEditors.twoPageBusy ||
      subEditors.pictureBusy ||
      (sivi.pictureMetadataClose?.busy ?? false) ||
      (sivi.pictureMetadataClose?.blocked ?? false) ||
      subEditors.twoPageSoilBusy ||
      subEditors.twoPageSoilBlocked ||
      subEditors.twoPageVegetationBusy ||
      subEditors.twoPageVegetationBlocked ||
      (subEditors.twoPageOpen && !subEditors.twoPageEditor) ||
      (subEditors.environmentSUOpen &&
        (!subEditors.environmentSUEditor || subEditors.environmentSUEditor.getCloseState().busy)) ||
      (subEditors.metadataOpen && !subEditors.metadataEditor) ||
      (subEditors.codeCheckOpen && !subEditors.codeCheckEditor)
  );
  const tabWorkflowBusy = $derived(
    otherHeaderWorkflowBusy || subEditors.pictureBusy || (sivi.pictureMetadataClose?.busy ?? false)
  );
  const metadataDirty = $derived(
    subEditors.metadataOpen &&
      Boolean(
        subEditors.metadataEditor?.hasUnsavedChanges?.() ??
        subEditors.metadataEditor?.getCloseState?.().unsaved ??
        false
      )
  );
  const siviCreationPeerUnsaved = $derived(
    sivi.anyChildUnsaved ||
      children.anyDraftOrReviewUnsaved ||
      subEditors.codeCheckOpen ||
      (subEditors.metadataOpen && metadataDirty) ||
      subEditors.profileReviewBlocked ||
      subEditors.environmentSUOpen
  );
  const nonParentChildUnsaved = $derived(siviCreationPeerUnsaved || sivi.anyLifecyclePending);
  const childUnsaved = $derived(
    nonParentChildUnsaved ||
      sivi.anyParentUnsaved ||
      subEditors.twoPageOpen ||
      subEditors.twoPageSoilBusy ||
      subEditors.twoPageSoilBlocked ||
      subEditors.twoPageVegetationBusy ||
      subEditors.twoPageVegetationBlocked ||
      d.getMensurationDirty()
  );
  const sourceHeaderValues = $derived(
    new Map(Object.entries(d.getDraft()).map(([key, value]) => [key.toLowerCase(), value]))
  );
  const snowCoverRegimeInput = $derived(d.getDraft().snowCoverRegime ?? '');
  const activeLayerDepthInput = $derived(
    d.getActiveLayerDepthRaw() ?? (d.getDraft().activeLayerDepth == null ? '' : String(d.getDraft().activeLayerDepth))
  );
  const visibleCards = $derived(
    resolveVisibleCards(d.getLayoutMode(), d.getActiveTab(), d.getSplitLeftCard(), d.getSplitRightCard())
  );
  const arcticInputsDisabled = $derived(
    IS_WEB_READONLY ||
      editLockState.authEditLocked ||
      d.getDraft().locked ||
      d.getBusy() ||
      sivi.sourceBarrier ||
      !d.getCapabilitiesReady() ||
      nonParentChildUnsaved ||
      subEditors.metadataOpen ||
      sivi.parentWriteUnsaved ||
      sivi.parentActionUnsaved ||
      sivi.projectAssignmentUnsaved ||
      subEditors.twoPageOpen ||
      subEditors.twoPageSoilBusy ||
      subEditors.twoPageSoilBlocked ||
      subEditors.twoPageVegetationBusy ||
      subEditors.twoPageVegetationBlocked ||
      subEditors.pictureBusy ||
      sivi.pictureMetadataPending
  );
  const headerInputsDisabled = $derived(
    IS_WEB_READONLY ||
      editLockState.authEditLocked ||
      d.getDraft().locked ||
      d.getBusy() ||
      sivi.sourceBarrier ||
      !d.getCapabilitiesReady() ||
      childUnsaved ||
      subEditors.metadataOpen ||
      subEditors.pictureBusy ||
      sivi.pictureMetadataPending
  );
  const nonArcticHeaderDirty = $derived(isNonArcticHeaderDirty(d.getDirty(), d.getDraft(), d.getOriginal()));
  const twoPageLinkedParentBlocked = $derived.by(() => {
    void subEditors.twoPageRevision;
    const parent = subEditors.twoPageEditor?.getDraftState?.();
    return (
      !subEditors.twoPageOpen ||
      subEditors.twoPageScope !== 'entry' ||
      !parent ||
      parent.unsaved ||
      parent.busy ||
      Boolean(parent.blocked) ||
      editLockState.authEditLocked ||
      d.getDraft().locked ||
      d.getBusy() ||
      d.getDirty() ||
      !d.getCapabilitiesReady() ||
      !d.getOriginal() ||
      sivi.sourceBarrier ||
      independentHeaderWorkflowBusy ||
      subEditors.pictureBusy ||
      sivi.pictureMetadataPending ||
      nonParentChildUnsaved ||
      sivi.anyParentUnsaved ||
      children.personalDraft !== null
    );
  });
  const twoPageSoilParentBlocked = $derived(
    twoPageLinkedParentBlocked || subEditors.twoPageVegetationBusy || subEditors.twoPageVegetationBlocked
  );
  const twoPageVegetationParentBlocked = $derived(
    twoPageLinkedParentBlocked || subEditors.twoPageSoilBusy || subEditors.twoPageSoilBlocked
  );
  const childParentDisabled = $derived(
    !d.getCapabilitiesReady() ||
      editLockState.authEditLocked ||
      d.getDraft().locked ||
      d.getBusy() ||
      headerWorkflowBusy ||
      sivi.sourceBarrier ||
      d.getDirty() ||
      sivi.anyParentUnsaved ||
      d.getOriginal() === null ||
      children.deletionReview !== null ||
      children.creationDraft !== null ||
      children.personalDraft !== null ||
      subEditors.codeCheckOpen ||
      subEditors.metadataOpen ||
      subEditors.profileReviewBlocked ||
      sivi.anyLifecyclePending
  );
  const auditGateReason = $derived(
    d.getBusy() || headerWorkflowBusy || !d.getCapabilitiesReady()
      ? 'Wait for the plot to finish loading or header workflow.'
      : editLockState.authEditLocked
        ? editLockState.editLock?.reason || 'Data is locked (read-only). Sign in from Work Space to edit.'
        : d.getDraft().locked
          ? 'Unlock the plot before restoring fields.'
          : d.getDirty() || Object.keys(d.getHeaderValidation()).length > 0
            ? 'Save valid header changes or Undo before restoring fields.'
            : 'Save the plot before restoring fields.'
  );
  const validationSummaryItems = $derived(
    buildFormValidationItems({
      siviStandalone,
      headerValidation: d.getHeaderValidation(),
      soilInvalid: children.soilInvalid,
      speciesInvalid: children.speciesInvalid,
      heightInvalid: children.heightInvalid,
      creationInvalid: children.creationInvalid,
      personalInvalid: children.personalInvalid,
      attributeInvalid: children.attributeInvalid,
      otherInvalid: children.otherInvalid,
    })
  );
  const fieldCardViewModel = $derived.by(() => {
    if (!subEditors.fieldCardModalOpen && !subEditors.fieldCardSplitOpen) return null;
    const orig = d.getOriginal();
    return buildFieldCardViewModel({
      formKind: siviStandalone ? 'sivi' : 'fs882',
      committedHeader: orig ? toRecord(orig) : null,
      draftHeader: toRecord(d.getDraft()),
      siviParentOriginal:
        sivi.parentSharedView?.original ??
        sivi.parentWriteView?.original ??
        sivi.parentActionView?.original ??
        sivi.parentView?.original ??
        null,
      siviSharedDrafts: sivi.parentSharedView?.drafts,
      siviDirectDrafts: sivi.parentWriteView?.drafts,
      siviActionDrafts: sivi.parentActionView?.drafts,
      humusRows: children.humusList.map(toRecord),
      mineralRows: children.mineralList.map(toRecord),
      soilDrafts: children.soilDrafts,
      vegRows: children.vegList.map(toRecord),
      heightDrafts: children.heightDrafts,
      speciesDrafts: children.speciesDrafts,
      collectedDrafts: children.collectedDrafts,
      creationDraft: children.creationDraft,
      extendedShrubs: d.getExtendedShrubs(),
      snowCoverRegimeRaw: snowCoverRegimeInput,
      activeLayerDepthRaw: activeLayerDepthInput,
      isDirty: d.getDirty() || childUnsaved || Object.keys(d.getHeaderValidation()).length > 0,
    });
  });
  const effectiveFormDirty = $derived.by(() => {
    void subEditors.twoPageRevision;
    return subEditors.twoPageOpen
      ? Boolean(
          subEditors.twoPageEditor?.getDraftState?.().unsaved ||
          subEditors.twoPageSoilBlocked ||
          subEditors.twoPageVegetationBlocked ||
          sivi.pictureMetadataPending ||
          d.getMensurationDirty()
        )
      : d.getDirty() || childUnsaved || d.getMensurationDirty();
  });
  const isHeaderConflict = $derived(
    Boolean(
      d.getError() &&
      d.getOriginal() &&
      (d.getError()!.includes('plot changed since it was loaded') ||
        d.getError()!.includes('no longer exists; reload before saving'))
    )
  );

  return {
    get otherHeaderWorkflowBusy() {
      return otherHeaderWorkflowBusy;
    },
    get headerWorkflowBusy() {
      return headerWorkflowBusy;
    },
    get hostEditorBusy() {
      return hostEditorBusy;
    },
    get tabWorkflowBusy() {
      return tabWorkflowBusy;
    },
    get siviCreationPeerUnsaved() {
      return siviCreationPeerUnsaved;
    },
    get nonParentChildUnsaved() {
      return nonParentChildUnsaved;
    },
    get childUnsaved() {
      return childUnsaved;
    },
    get sourceHeaderValues() {
      return sourceHeaderValues;
    },
    get snowCoverRegimeInput() {
      return snowCoverRegimeInput;
    },
    get activeLayerDepthInput() {
      return activeLayerDepthInput;
    },
    get visibleCards() {
      return visibleCards;
    },
    get arcticInputsDisabled() {
      return arcticInputsDisabled;
    },
    get headerInputsDisabled() {
      return headerInputsDisabled;
    },
    get nonArcticHeaderDirty() {
      return nonArcticHeaderDirty;
    },
    get twoPageLinkedParentBlocked() {
      return twoPageLinkedParentBlocked;
    },
    get twoPageSoilParentBlocked() {
      return twoPageSoilParentBlocked;
    },
    get twoPageVegetationParentBlocked() {
      return twoPageVegetationParentBlocked;
    },
    get childParentDisabled() {
      return childParentDisabled;
    },
    get auditGateReason() {
      return auditGateReason;
    },
    get validationSummaryItems() {
      return validationSummaryItems;
    },
    get fieldCardViewModel() {
      return fieldCardViewModel;
    },
    get effectiveFormDirty() {
      return effectiveFormDirty;
    },
    get isHeaderConflict() {
      return isHeaderConflict;
    },
  };
}

export type FS882DerivedGatesController = ReturnType<typeof createFS882DerivedGates>;
