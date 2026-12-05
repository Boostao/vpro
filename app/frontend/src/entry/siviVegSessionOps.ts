import { AuditRestoreAction } from '../../bindings/github.com/boostao/vpro/app';
import { runReviewedSiviOp, runStageSivi, type ReviewedSiviOperation } from './fs882FormHelpers';
import type { SIVICombinedColumn, SIVICoverColumn, SIVIHeightColumn } from './fs882FormSivi';
import type { SIVICollectedSession } from './siviCollectedSession';
import type { SIVICombinedSession } from './siviCombinedSession';
import type { SIVICoverSession } from './siviCoverSession';
import type { SIVIHeightSession } from './siviHeightSession';
import type { SIVIIdentitySession } from './siviIdentitySession';
import type { SiviSessionsDeps } from './siviSessionsApi';
import type { SIVISpeciesSession } from './siviSpeciesSession';
import type { SiviVegEditorOwner } from './useSiviVegSessions.svelte';
import type { SpeciesDecisionKind } from './vegetationSpeciesEditor';

export interface SiviVegOpsContext {
  deps: SiviSessionsDeps;
  getAnyParentUnsaved: () => boolean;
  closeOtherVegPanels: (keep: SiviVegEditorOwner) => void;
  getHeightSession: () => SIVIHeightSession | null;
  getHeightPanelOpen: () => boolean;
  setHeightPanelOpen: (v: boolean) => void;
  getHeightView: () => ReturnType<SIVIHeightSession['view']> | null;
  getHeightUnsaved: () => boolean;
  getHeightEditingDisabled: () => boolean;
  getCoverSession: () => SIVICoverSession | null;
  getCoverPanelOpen: () => boolean;
  setCoverPanelOpen: (v: boolean) => void;
  setCoverReading: (v: boolean) => void;
  getCoverView: () => ReturnType<SIVICoverSession['view']> | null;
  getCoverUnsaved: () => boolean;
  getCoverEditingDisabled: () => boolean;
  getCombinedSession: () => SIVICombinedSession | null;
  getCombinedPanelOpen: () => boolean;
  setCombinedPanelOpen: (v: boolean) => void;
  setCombinedReading: (v: boolean) => void;
  getCombinedView: () => ReturnType<SIVICombinedSession['view']> | null;
  getCombinedUnsaved: () => boolean;
  getCombinedEditingDisabled: () => boolean;
  getCollectedSession: () => SIVICollectedSession | null;
  getCollectedPanelOpen: () => boolean;
  setCollectedPanelOpen: (v: boolean) => void;
  setCollectedReading: (v: boolean) => void;
  getCollectedView: () => ReturnType<SIVICollectedSession['view']> | null;
  getCollectedUnsaved: () => boolean;
  getCollectedEditingDisabled: () => boolean;
  getSpeciesSession: () => SIVISpeciesSession | null;
  getSpeciesPanelOpen: () => boolean;
  setSpeciesPanelOpen: (v: boolean) => void;
  setSpeciesReading: (v: boolean) => void;
  getSpeciesView: () => ReturnType<SIVISpeciesSession['view']> | null;
  getSpeciesUnsaved: () => boolean;
  getSpeciesEditingDisabled: () => boolean;
  getIdentitySession: () => SIVIIdentitySession | null;
  getIdentityPanelOpen: () => boolean;
  setIdentityPanelOpen: (v: boolean) => void;
  setIdentityReading: (v: boolean) => void;
  getIdentityView: () => ReturnType<SIVIIdentitySession['view']> | null;
  getIdentityUnsaved: () => boolean;
  getIdentityEditingDisabled: () => boolean;
}

export function createSiviVegSessionOps(ctx: SiviVegOpsContext) {
  const { deps } = ctx;

  function heightOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'height',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        ctx.getCoverUnsaved() ||
        ctx.getCombinedUnsaved() ||
        ctx.getCollectedUnsaved() ||
        ctx.getSpeciesUnsaved() ||
        ctx.getIdentityUnsaved() ||
        (op !== 'undo' && ctx.getHeightEditingDisabled())
      ),
      getOwner: ctx.getHeightSession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function stageHeightCell(rowId: string, col: SIVIHeightColumn, raw: string, nullValue: boolean) {
    runStageSivi({
      allowed: Boolean(ctx.getHeightSession() && !ctx.getHeightEditingDisabled()),
      guardMessage: 'Unlock the clean available parent before editing SIVI heights.',
      errorPrefix: 'SIVI ',
      failPrefix: 'SIVI draft failed; original/raw state retained',
      action: () => ctx.getHeightSession()!.stage(rowId, col, raw, nullValue),
      readError: () => ctx.getHeightSession()!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  async function showHeightPanel() {
    if (ctx.getHeightPanelOpen()) {
      ctx.setHeightPanelOpen(false);
      return;
    }
    if (ctx.getHeightEditingDisabled() && !ctx.getHeightUnsaved()) {
      deps.setError('SIVI requires a clean, unlocked available parent.');
      return;
    }
    ctx.closeOtherVegPanels('height');
    if (!ctx.getHeightView()?.review && !ctx.getHeightUnsaved()) await heightOperation('load');
  }

  function coverOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'cover',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        ctx.getHeightUnsaved() ||
        ctx.getCombinedUnsaved() ||
        ctx.getCollectedUnsaved() ||
        ctx.getSpeciesUnsaved() ||
        ctx.getIdentityUnsaved() ||
        deps.getOrdinaryChildPeerUnsaved() ||
        ctx.getAnyParentUnsaved() ||
        (op !== 'undo' && ctx.getCoverEditingDisabled())
      ),
      getOwner: ctx.getCoverSession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      onReading: ctx.setCoverReading,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function stageCoverCell(rowId: string, col: SIVICoverColumn, raw: string, nullValue: boolean) {
    runStageSivi({
      allowed: Boolean(ctx.getCoverSession() && !ctx.getCoverEditingDisabled()),
      guardMessage: 'Unlock the clean available parent before editing SIVI covers.',
      errorPrefix: 'SIVI cover ',
      failPrefix: 'SIVI cover draft failed; original/raw state retained',
      action: () => ctx.getCoverSession()!.stage(rowId, col, raw, nullValue),
      readError: () => ctx.getCoverSession()!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  async function showCoverPanel() {
    if (ctx.getCoverPanelOpen()) {
      ctx.setCoverPanelOpen(false);
      return;
    }
    if (ctx.getCoverEditingDisabled() && !ctx.getCoverUnsaved()) {
      deps.setError('SIVI covers require a clean, unlocked available parent.');
      return;
    }
    ctx.closeOtherVegPanels('cover');
    if (!ctx.getCoverView()?.review && !ctx.getCoverUnsaved()) await coverOperation('load');
  }

  function combinedOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'combined',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        ctx.getHeightUnsaved() ||
        ctx.getCoverUnsaved() ||
        ctx.getCollectedUnsaved() ||
        ctx.getSpeciesUnsaved() ||
        ctx.getIdentityUnsaved() ||
        deps.getOrdinaryChildPeerUnsaved() ||
        ctx.getAnyParentUnsaved() ||
        (op !== 'undo' && ctx.getCombinedEditingDisabled())
      ),
      getOwner: ctx.getCombinedSession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      trackOwner: true,
      onReading: ctx.setCombinedReading,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function stageCombinedCell(rowId: string, col: SIVICombinedColumn, raw: string, nullValue: boolean) {
    runStageSivi({
      allowed: Boolean(ctx.getCombinedSession() && !ctx.getCombinedEditingDisabled()),
      guardMessage: 'Unlock the clean available parent before editing combined SIVI rows.',
      errorPrefix: 'SIVI combined ',
      failPrefix: 'SIVI combined draft failed; original/raw state retained',
      action: () => ctx.getCombinedSession()!.stage(rowId, col, raw, nullValue),
      readError: () => ctx.getCombinedSession()!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  async function showCombinedPanel() {
    if (ctx.getCombinedPanelOpen()) {
      ctx.setCombinedPanelOpen(false);
      return;
    }
    if (ctx.getCombinedEditingDisabled() && !ctx.getCombinedUnsaved()) {
      deps.setError('Combined SIVI rows require a clean, unlocked available parent.');
      return;
    }
    ctx.closeOtherVegPanels('combined');
    if (!ctx.getCombinedView()?.review && !ctx.getCombinedUnsaved()) await combinedOperation('load');
  }

  function collectedOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'collected',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        ctx.getHeightUnsaved() ||
        ctx.getCoverUnsaved() ||
        ctx.getCombinedUnsaved() ||
        ctx.getSpeciesUnsaved() ||
        ctx.getIdentityUnsaved() ||
        deps.getOrdinaryChildPeerUnsaved() ||
        ctx.getAnyParentUnsaved() ||
        (op !== 'undo' && ctx.getCollectedEditingDisabled())
      ),
      getOwner: ctx.getCollectedSession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      trackOwner: true,
      onReading: ctx.setCollectedReading,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function cycleCollected(rowId: string) {
    runStageSivi({
      allowed: Boolean(ctx.getCollectedSession() && !ctx.getCollectedEditingDisabled()),
      guardMessage: 'Unlock the clean available parent before cycling SIVI Collected.',
      errorPrefix: 'SIVI Collected ',
      failPrefix: 'SIVI Collected cycle failed; original state retained',
      action: () => ctx.getCollectedSession()!.cycle(rowId),
      readError: () => ctx.getCollectedSession()!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  async function showCollectedPanel() {
    if (ctx.getCollectedPanelOpen()) {
      ctx.setCollectedPanelOpen(false);
      return;
    }
    if (ctx.getCollectedEditingDisabled() && !ctx.getCollectedUnsaved()) {
      deps.setError('SIVI Collected requires a clean, unlocked available parent.');
      return;
    }
    ctx.closeOtherVegPanels('collected');
    if (!ctx.getCollectedView()?.review && !ctx.getCollectedUnsaved()) await collectedOperation('load');
  }

  function speciesOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'species',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        ctx.getHeightUnsaved() ||
        ctx.getCoverUnsaved() ||
        ctx.getCombinedUnsaved() ||
        ctx.getCollectedUnsaved() ||
        ctx.getIdentityUnsaved() ||
        deps.getOrdinaryChildPeerUnsaved() ||
        ctx.getAnyParentUnsaved() ||
        (op !== 'undo' && ctx.getSpeciesEditingDisabled())
      ),
      getOwner: ctx.getSpeciesSession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      trackOwner: true,
      onReading: ctx.setSpeciesReading,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function stageSpecies(rowId: string, command: 'Species' | 'context' | SpeciesDecisionKind, raw: string) {
    runStageSivi({
      allowed: Boolean(ctx.getSpeciesSession() && !ctx.getSpeciesEditingDisabled()),
      guardMessage: 'Unlock the clean available parent before editing SIVI Species.',
      errorPrefix: 'SIVI Species ',
      failPrefix: 'SIVI Species draft failed; original/raw state retained',
      action: () => ctx.getSpeciesSession()!.stage(rowId, command, raw, false),
      readError: () => ctx.getSpeciesSession()!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  async function showSpeciesPanel() {
    if (ctx.getSpeciesPanelOpen()) {
      ctx.setSpeciesPanelOpen(false);
      return;
    }
    if (ctx.getSpeciesEditingDisabled() && !ctx.getSpeciesUnsaved()) {
      deps.setError('SIVI Species requires a clean, unlocked available parent.');
      return;
    }
    ctx.closeOtherVegPanels('species');
    if (!ctx.getSpeciesView()?.review && !ctx.getSpeciesUnsaved()) await speciesOperation('load');
  }

  function identityOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'identity',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        ctx.getHeightUnsaved() ||
        ctx.getCoverUnsaved() ||
        ctx.getCombinedUnsaved() ||
        ctx.getCollectedUnsaved() ||
        ctx.getSpeciesUnsaved() ||
        deps.getOrdinaryChildPeerUnsaved() ||
        ctx.getAnyParentUnsaved() ||
        (op !== 'undo' && ctx.getIdentityEditingDisabled())
      ),
      getOwner: ctx.getIdentitySession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      trackOwner: true,
      onReading: ctx.setIdentityReading,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function stageIdentity(rowId: string, raw: string, nullValue: boolean) {
    runStageSivi({
      allowed: Boolean(ctx.getIdentitySession() && !ctx.getIdentityEditingDisabled()),
      guardMessage: 'Unlock the clean available parent before editing SIVI IDs.',
      errorPrefix: 'SIVI ID ',
      failPrefix: 'SIVI ID draft failed; original/raw state retained',
      action: () => ctx.getIdentitySession()!.stage(rowId, 'ID', raw, nullValue),
      readError: () => ctx.getIdentitySession()!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  async function showIdentityPanel() {
    if (ctx.getIdentityPanelOpen()) {
      ctx.setIdentityPanelOpen(false);
      return;
    }
    if (ctx.getIdentityEditingDisabled() && !ctx.getIdentityUnsaved()) {
      deps.setError('SIVI IDs require a clean, unlocked available parent.');
      return;
    }
    ctx.closeOtherVegPanels('identity');
    if (!ctx.getIdentityView()?.review && !ctx.getIdentityUnsaved()) await identityOperation('load');
  }

  return {
    heightOperation,
    stageHeightCell,
    showHeightPanel,
    coverOperation,
    stageCoverCell,
    showCoverPanel,
    combinedOperation,
    stageCombinedCell,
    showCombinedPanel,
    collectedOperation,
    cycleCollected,
    showCollectedPanel,
    speciesOperation,
    stageSpecies,
    showSpeciesPanel,
    identityOperation,
    stageIdentity,
    showIdentityPanel,
  };
}
