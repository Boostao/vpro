import {
  AuditRestoreAction,
  ContextService,
  PlotEntryService,
  type FS882Header,
} from '../../bindings/github.com/boostao/vpro/app';
import { formatError, ReadRequests } from '../shared/readRequests';
import { firstMatch, runReviewedSiviOp, runStageSivi, type ReviewedSiviOperation } from './fs882FormHelpers';
import {
  refreshSiviParentImpl,
  type SIVIParentActionColumn,
  type SIVIParentDirectColumn,
  type SIVIParentInput,
  type SIVIParentSharedColumn,
  type SIVIParentSharedInput,
  type SIVIProjectAssignmentInput,
} from './fs882FormSivi';
import { SIVIParentActionWriteSession, isSIVIParentActionColumn } from './siviParentActionWriteSession';
import { SIVIParentReadSession } from './siviParentReadSession';
import { SIVIParentSharedSession, siviParentSharedFieldsFor } from './siviParentSharedSession';
import { SIVIParentSourceSession } from './siviParentSourceSession';
import { SIVIParentWriteSession, isSIVIParentDirectColumn } from './siviParentWriteSession';
import { SIVIProjectAssignmentSession } from './siviProjectAssignmentSession';
import type { SiviSessionsDeps } from './siviSessionsApi';

export function createSiviParentSessions(deps: SiviSessionsDeps) {
  const sharedColumns: readonly SIVIParentSharedColumn[] = siviParentSharedFieldsFor(true).map((f) => f.column);
  const parentSharedReads = new ReadRequests();
  const parentWriteReads = new ReadRequests();
  const parentActionReads = new ReadRequests();
  const projectAssignmentReads = new ReadRequests();
  const parentReads = new ReadRequests();
  const parentSourceReads = new ReadRequests();

  let parentSharedSession = $state<SIVIParentSharedSession | null>(null);
  let parentSharedVer = $state(0);
  let parentWriteSession = $state<SIVIParentWriteSession | null>(null);
  let parentWriteVer = $state(0);
  let parentActionSession = $state<SIVIParentActionWriteSession | null>(null);
  let parentActionVer = $state(0);
  let projectAssignmentSession = $state<SIVIProjectAssignmentSession | null>(null);
  let projectAssignmentVer = $state(0);
  let parentSourceSession = $state<SIVIParentSourceSession | null>(null);
  let parentSourceVer = $state(0);
  let parentSession = $state<SIVIParentReadSession | null>(null);
  let parentVer = $state(0);
  let parentOpen = $state(false);

  const parentSharedView = $derived.by(() => {
    void parentSharedVer;
    return parentSharedSession?.view() ?? null;
  });
  const parentSharedClose = $derived.by(() => {
    void parentSharedVer;
    return parentSharedSession?.closeState() ?? null;
  });
  const parentSharedUnsaved = $derived(parentSharedClose?.unsaved ?? false);
  const parentWriteView = $derived.by(() => {
    void parentWriteVer;
    return parentWriteSession?.view() ?? null;
  });
  const parentWriteClose = $derived.by(() => {
    void parentWriteVer;
    return parentWriteSession?.closeState() ?? null;
  });
  const parentWriteUnsaved = $derived(parentWriteClose?.unsaved ?? false);
  const parentActionView = $derived.by(() => {
    void parentActionVer;
    return parentActionSession?.view() ?? null;
  });
  const parentActionClose = $derived.by(() => {
    void parentActionVer;
    return parentActionSession?.closeState() ?? null;
  });
  const parentActionUnsaved = $derived(parentActionClose?.unsaved ?? false);
  const projectAssignmentView = $derived.by(() => {
    void projectAssignmentVer;
    return projectAssignmentSession?.view() ?? null;
  });
  const projectAssignmentClose = $derived.by(() => {
    void projectAssignmentVer;
    return projectAssignmentSession?.closeState() ?? null;
  });
  const projectAssignmentUnsaved = $derived(projectAssignmentClose?.unsaved ?? false);
  const parentSourceView = $derived.by(() => {
    void parentSourceVer;
    return parentSourceSession?.view() ?? null;
  });
  const sourceAuthorityUnknown = $derived(parentSourceView?.authorityUnknown ?? false);
  const sourceBarrier = $derived(Boolean(parentSourceView?.saving) || sourceAuthorityUnknown);
  const parentView = $derived.by(() => {
    void parentVer;
    return parentSession?.view() ?? null;
  });
  const parentBusy = $derived(
    (parentView?.busy ?? false) ||
      (parentSourceView?.busy ?? false) ||
      (parentWriteView?.busy ?? false) ||
      (parentActionView?.busy ?? false) ||
      (projectAssignmentView?.busy ?? false) ||
      (parentSharedView?.busy ?? false)
  );
  const anyParentUnsaved = $derived(
    parentWriteUnsaved || parentActionUnsaved || projectAssignmentUnsaved || parentSharedUnsaved
  );

  function parentCommonBlocked(otherParentsUnsaved: boolean, dirtyFlag: boolean): boolean {
    return (
      !deps.getCapabilitiesReady() ||
      deps.getDraftLocked() ||
      deps.getBusy() ||
      deps.getHeaderWorkflowBusy() ||
      dirtyFlag ||
      deps.getOriginal() === null ||
      deps.getNonParentChildUnsaved() ||
      otherParentsUnsaved ||
      deps.getHasPersonalDraft() ||
      sourceAuthorityUnknown ||
      deps.getHeaderValidationCount() > 0
    );
  }
  const parentSharedEditingDisabled = $derived(
    parentCommonBlocked(
      parentWriteUnsaved || parentActionUnsaved || projectAssignmentUnsaved,
      deps.getNonArcticHeaderDirty()
    ) ||
      (parentSharedView?.blocked ?? false)
  );
  const parentWriteEditingDisabled = $derived(
    parentCommonBlocked(parentActionUnsaved || projectAssignmentUnsaved || parentSharedUnsaved, deps.getDirty()) ||
      (parentWriteView?.blocked ?? false)
  );
  const parentActionEditingDisabled = $derived(
    parentCommonBlocked(parentWriteUnsaved || projectAssignmentUnsaved || parentSharedUnsaved, deps.getDirty()) ||
      (parentActionView?.blocked ?? false)
  );
  const projectAssignmentEditingDisabled = $derived(
    parentCommonBlocked(parentWriteUnsaved || parentActionUnsaved || parentSharedUnsaved, deps.getDirty()) ||
      Boolean(parentSourceView?.error) ||
      (projectAssignmentView?.blocked ?? false)
  );

  function refreshParent(
    plot: string,
    peers: (
      | SIVIParentWriteSession
      | SIVIParentActionWriteSession
      | SIVIProjectAssignmentSession
      | SIVIParentSharedSession
      | null
    )[]
  ) {
    return refreshSiviParentImpl({
      plot,
      siviContextId: deps.contextId,
      activeContextId: deps.getActiveContextId(),
      peers,
      siviParentSession: parentSession,
      getPlot: (cid, p) => deps.reads.track(ContextService.GetPlot(cid, p)),
      applyRefreshedHeader: deps.applyRefreshedHeader,
      loadChildData: deps.loadChildData,
    });
  }

  function parentWriteOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'parentWrite',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        parentActionUnsaved ||
        projectAssignmentUnsaved ||
        parentSharedUnsaved ||
        (op !== 'undo' && parentWriteEditingDisabled)
      ),
      getOwner: () => parentWriteSession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function parentActionOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'parentAction',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        parentWriteUnsaved ||
        projectAssignmentUnsaved ||
        parentSharedUnsaved ||
        (op !== 'undo' && parentActionEditingDisabled)
      ),
      getOwner: () => parentActionSession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function stageParentAction(col: string, input: SIVIParentInput) {
    runStageSivi({
      allowed: Boolean(parentActionSession && !parentActionEditingDisabled && isSIVIParentActionColumn(col)),
      guardMessage: 'Only independently available SIVI source actions can be drafted.',
      errorPrefix: '',
      failPrefix: 'SIVI source-action draft failed; existing state retained',
      action: () => parentActionSession!.stage(col as SIVIParentActionColumn, input),
      readError: () => parentActionSession!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function projectAssignmentOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'projectAssignment',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        parentWriteUnsaved ||
        parentActionUnsaved ||
        parentSharedUnsaved ||
        (op !== 'undo' && projectAssignmentEditingDisabled)
      ),
      getOwner: () => projectAssignmentSession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function stageProjectAssignment(input: SIVIProjectAssignmentInput) {
    runStageSivi({
      allowed: Boolean(projectAssignmentSession && !projectAssignmentEditingDisabled),
      guardMessage: 'Only independently available existing ProjectID definitions can be selected.',
      errorPrefix: '',
      failPrefix: 'ProjectID selection failed; existing state retained',
      action: () => projectAssignmentSession!.stage('ProjectID', input),
      readError: () => projectAssignmentSession!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function stageParentShared(col: SIVIParentSharedColumn, input: SIVIParentSharedInput) {
    runStageSivi({
      allowed: Boolean(parentSharedSession && !parentSharedEditingDisabled),
      guardMessage: 'Shared SIVI fields require their clean owned parent.',
      errorPrefix: '',
      failPrefix: 'Shared SIVI draft failed; owned state retained',
      action: () => parentSharedSession!.stage(col, input),
      readError: () => parentSharedSession!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function parentSharedOperation(op: ReviewedSiviOperation) {
    return runReviewedSiviOp({
      kind: 'parentShared',
      operation: op,
      allowed: !(
        deps.getBusy() ||
        deps.getHeaderWorkflowBusy() ||
        parentWriteUnsaved ||
        parentActionUnsaved ||
        projectAssignmentUnsaved ||
        (op !== 'undo' && parentSharedEditingDisabled)
      ),
      getOwner: () => parentSharedSession,
      retainAction: AuditRestoreAction.AuditRestoreRetain,
      pruneAction: AuditRestoreAction.AuditRestorePrune,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  function stageParentCell(col: string, input: SIVIParentInput) {
    runStageSivi({
      allowed: Boolean(parentWriteSession && !parentWriteEditingDisabled && isSIVIParentDirectColumn(col)),
      guardMessage: 'Only available directly bound SIVI parent fields can be drafted.',
      errorPrefix: '',
      failPrefix: 'SIVI parent draft failed; existing state retained',
      action: () => parentWriteSession!.stage(col as SIVIParentDirectColumn, input),
      readError: () => parentWriteSession!.view().error,
      currentError: deps.getCurrentError(),
      setError: deps.setError,
      setSuccess: deps.setSuccess,
    });
  }
  async function changeProjectSource(source: number) {
    if (
      !parentSourceSession ||
      deps.getBusy() ||
      deps.getHeaderWorkflowBusy() ||
      deps.getDirty() ||
      deps.getChildUnsaved()
    ) {
      deps.setError('Finish or Undo owned plot/selection drafts before changing ProjectID source.');
      return;
    }
    deps.setError(null);
    try {
      if (!(await parentSourceSession.setSource(source))) {
        deps.setError(parentSourceSession.view().error);
        return;
      }
      if (projectAssignmentSession?.view().original && !(await projectAssignmentSession.load()))
        deps.setError(projectAssignmentSession.view().error);
    } catch (cause) {
      deps.setError(`ProjectID source change failed; owned state retained: ${formatError(cause)}`);
    }
  }
  async function reloadProjectSource() {
    if (
      !parentSourceSession ||
      deps.getBusy() ||
      deps.getHeaderWorkflowBusy() ||
      deps.getDirty() ||
      deps.getChildUnsaved()
    ) {
      deps.setError('Finish or Undo owned plot/selection drafts before reloading ProjectID source.');
      return;
    }
    deps.setError(null);
    try {
      if (!(await parentSourceSession.load())) {
        deps.setError(parentSourceSession.view().error);
        return;
      }
      if (projectAssignmentSession?.view().original && !(await projectAssignmentSession.load()))
        deps.setError(projectAssignmentSession.view().error);
    } catch (cause) {
      deps.setError(`ProjectID source reload failed; owned state retained: ${formatError(cause)}`);
    }
  }
  async function loadParentOriginals() {
    const parent = parentSession;
    if (!parent) throw new Error('SIVI parent originals have no current owned session.');
    if (!parent.view().original && !(await parent.load())) return;
    if (parentSession !== parent) return;
    if (
      !anyParentUnsaved &&
      parentSourceSession &&
      !parentSourceView?.choices &&
      !parentSourceView?.error &&
      !parentSourceView?.authorityUnknown
    ) {
      await parentSourceSession.load();
    }
  }
  async function showParentPanel() {
    if (
      deps.getBusy() ||
      deps.getHeaderWorkflowBusy() ||
      deps.getDirty() ||
      deps.getNonParentChildUnsaved() ||
      !parentSession
    ) {
      deps.setError('SIVI parent requires a clean available owned plot and its parent-review gate.');
      return;
    }
    deps.onShowParentTab();
    parentOpen = true;
    await loadParentOriginals();
  }

  function blockedLoadReason(): string | null {
    return firstMatch<string>([
      [
        () =>
          Boolean(
            parentSharedSession && (parentSharedSession.closeState().unsaved || parentSharedSession.closeState().busy)
          ),
        'Finish or explicitly Undo shared SIVI drafts/recovery before replacing their plot owner.',
      ],
      [
        () =>
          Boolean(
            projectAssignmentSession &&
            (projectAssignmentSession.closeState().unsaved || projectAssignmentSession.closeState().busy)
          ),
        'Finish or explicitly Undo ProjectID selection/recovery before replacing its plot owner.',
      ],
      [
        () =>
          Boolean(
            parentActionSession && (parentActionSession.closeState().unsaved || parentActionSession.closeState().busy)
          ),
        'Finish or explicitly Undo SIVI source-action drafts/recovery before replacing their plot owner.',
      ],
      [
        () =>
          Boolean(
            parentWriteSession && (parentWriteSession.closeState().unsaved || parentWriteSession.closeState().busy)
          ),
        'Finish or explicitly Undo SIVI parent drafts/recovery before replacing their plot owner.',
      ],
      [
        () => Boolean(parentSourceView?.busy),
        'Wait for the current SIVI source operation before replacing its plot owner.',
      ],
    ]);
  }

  function resetForPlot() {
    for (const s of [
      parentSession,
      parentSourceSession,
      parentWriteSession,
      parentActionSession,
      projectAssignmentSession,
      parentSharedSession,
    ]) {
      s?.dispose();
    }
    parentSession = null;
    parentSourceSession = null;
    parentWriteSession = null;
    parentActionSession = null;
    projectAssignmentSession = null;
    parentSharedSession = null;
    parentSharedVer += 1;
    projectAssignmentVer += 1;
    parentActionVer += 1;
    parentWriteVer += 1;
    parentSourceVer += 1;
    parentVer += 1;
    parentOpen = false;
  }

  function initForLoadedPlot(plot: string) {
    const cid = deps.contextId;
    if (deps.getActiveContextId() !== cid) return;
    const project = deps.getActiveProject() ?? '';
    parentSession = new SIVIParentReadSession(
      { contextId: cid, project, plot },
      () => parentReads.track(ContextService.GetSIVIParentOriginal(cid, plot)),
      () => parentReads.cancelAll(),
      () => {
        parentVer += 1;
      }
    );
    parentSourceSession = new SIVIParentSourceSession(
      { contextId: cid, project, plot },
      {
        join: () => parentSourceReads.track(ContextService.GetSIVIParentJoinReview(cid, plot)),
        choices: () => parentSourceReads.track(ContextService.GetSIVIProjectIDChoices(cid)),
        setSource: (expected, source) => ContextService.SetSIVIProjectIDSource(cid, expected, source),
        cancel: () => parentSourceReads.cancelAll(),
      },
      () => {
        parentSourceVer += 1;
      }
    );
    parentWriteSession = new SIVIParentWriteSession(
      { contextId: cid, project, plot },
      {
        read: () => parentWriteReads.track(ContextService.GetSIVIParentDirectOriginal(cid, plot)),
        cancelRead: () => parentWriteReads.cancelAll(),
        save: (req) => ContextService.SaveSIVIParentDirect(cid, plot, req),
        restore: (hId, act) => ContextService.RestoreSIVIParentDirect(cid, plot, hId, act),
        refreshParent: () => refreshParent(plot, [parentActionSession, projectAssignmentSession, parentSharedSession]),
      },
      () => {
        parentWriteVer += 1;
      }
    );
    parentActionSession = new SIVIParentActionWriteSession(
      { contextId: cid, project, plot },
      {
        read: () => parentActionReads.track(ContextService.GetSIVIParentActionOriginal(cid, plot)),
        cancelRead: () => parentActionReads.cancelAll(),
        save: (req) => ContextService.SaveSIVIParentActions(cid, plot, req),
        restore: (hId, act) => ContextService.RestoreSIVIParentActions(cid, plot, hId, act),
        refreshParent: () => refreshParent(plot, [parentWriteSession, projectAssignmentSession, parentSharedSession]),
      },
      () => {
        parentActionVer += 1;
      }
    );
    projectAssignmentSession = new SIVIProjectAssignmentSession(
      { contextId: cid, project, plot },
      {
        read: () => projectAssignmentReads.track(ContextService.GetSIVIProjectAssignmentOriginal(cid, plot)),
        cancelRead: () => projectAssignmentReads.cancelAll(),
        save: (req) => ContextService.SaveSIVIProjectAssignment(cid, plot, req),
        restore: (hId, act) => ContextService.RestoreSIVIProjectAssignment(cid, plot, hId, act),
        refreshParent: () => refreshParent(plot, [parentWriteSession, parentActionSession, parentSharedSession]),
      },
      () => {
        projectAssignmentVer += 1;
      }
    );
    parentSharedSession = new SIVIParentSharedSession(
      { contextId: cid, project, plot },
      {
        read: () => parentSharedReads.track(PlotEntryService.GetSIVIParentSharedOriginal(cid, plot)),
        readReferences: (zone) =>
          parentSharedReads.track(PlotEntryService.GetSIVIParentSharedReferences(cid, plot, zone)),
        cancelRead: () => parentSharedReads.cancelAll(),
        save: (req) => PlotEntryService.SaveSIVIParentShared(cid, plot, req),
        restore: (hId, act) => PlotEntryService.RestoreSIVIParentShared(cid, plot, hId, act),
        refreshParent: () => refreshParent(plot, [parentWriteSession, parentActionSession, projectAssignmentSession]),
      },
      () => {
        parentSharedVer += 1;
      },
      true
    );
    parentWriteVer += 1;
    parentActionVer += 1;
    projectAssignmentVer += 1;
    parentSharedVer += 1;
    parentSourceVer += 1;
    parentVer += 1;
  }

  function saveDraftHandler(): (() => Promise<void | boolean>) | null {
    return firstMatch<() => Promise<void | boolean>>([
      [() => parentActionUnsaved, () => parentActionOperation('save')],
      [() => projectAssignmentUnsaved, () => projectAssignmentOperation('save')],
      [() => parentWriteUnsaved, () => parentWriteOperation('save')],
      [() => parentSharedUnsaved, () => parentSharedOperation('save')],
    ]);
  }

  function undoDraftHandler(): (() => void) | null {
    return firstMatch<() => void>([
      [() => parentActionUnsaved, () => void parentActionOperation('undo')],
      [() => projectAssignmentUnsaved, () => void projectAssignmentOperation('undo')],
      [() => parentWriteUnsaved, () => void parentWriteOperation('undo')],
      [() => parentSharedUnsaved, () => void parentSharedOperation('undo')],
    ]);
  }

  function lockBlockedReason(): string | null {
    return firstMatch<string>([
      [
        () => sourceAuthorityUnknown,
        'Read owned ProjectID choices to observe the source preference outcome before changing the plot lock.',
      ],
      [() => parentWriteUnsaved, 'Save or explicitly Undo SIVI parent drafts/recovery before changing the plot lock.'],
      [() => parentSharedUnsaved, 'Save or explicitly Undo shared SIVI drafts/recovery before changing the plot lock.'],
      [
        () => parentActionUnsaved,
        'Save or explicitly Undo SIVI source-action drafts/recovery before changing the plot lock.',
      ],
      [
        () => projectAssignmentUnsaved,
        'Save or explicitly Undo ProjectID selection/recovery before changing the plot lock.',
      ],
    ]);
  }

  function getDisposeParts() {
    return {
      sessions: {
        siviParentSession: parentSession,
        siviParentSourceSession: parentSourceSession,
        siviParentWriteSession: parentWriteSession,
        siviParentActionSession: parentActionSession,
        siviProjectAssignmentSession: projectAssignmentSession,
        siviParentSharedSession: parentSharedSession,
      },
      reads: {
        siviParentReads: parentReads,
        siviParentSourceReads: parentSourceReads,
        siviParentWriteReads: parentWriteReads,
        siviParentActionReads: parentActionReads,
        siviProjectAssignmentReads: projectAssignmentReads,
        siviParentSharedReads: parentSharedReads,
      },
    };
  }

  return {
    sharedColumns,
    get parentSession() {
      return parentSession;
    },
    get parentOpen() {
      return parentOpen;
    },
    set parentOpen(v: boolean) {
      parentOpen = v;
    },
    get parentView() {
      return parentView;
    },
    get parentSourceSession() {
      return parentSourceSession;
    },
    get parentSourceView() {
      return parentSourceView;
    },
    get parentBusy() {
      return parentBusy;
    },
    get sourceAuthorityUnknown() {
      return sourceAuthorityUnknown;
    },
    get sourceBarrier() {
      return sourceBarrier;
    },
    get parentSharedSession() {
      return parentSharedSession;
    },
    get parentSharedView() {
      return parentSharedView;
    },
    get parentSharedClose() {
      return parentSharedClose;
    },
    get parentSharedUnsaved() {
      return parentSharedUnsaved;
    },
    get parentSharedEditingDisabled() {
      return parentSharedEditingDisabled;
    },
    get parentWriteSession() {
      return parentWriteSession;
    },
    get parentWriteView() {
      return parentWriteView;
    },
    get parentWriteClose() {
      return parentWriteClose;
    },
    get parentWriteUnsaved() {
      return parentWriteUnsaved;
    },
    get parentWriteEditingDisabled() {
      return parentWriteEditingDisabled;
    },
    get parentActionSession() {
      return parentActionSession;
    },
    get parentActionView() {
      return parentActionView;
    },
    get parentActionClose() {
      return parentActionClose;
    },
    get parentActionUnsaved() {
      return parentActionUnsaved;
    },
    get parentActionEditingDisabled() {
      return parentActionEditingDisabled;
    },
    get projectAssignmentSession() {
      return projectAssignmentSession;
    },
    get projectAssignmentView() {
      return projectAssignmentView;
    },
    get projectAssignmentClose() {
      return projectAssignmentClose;
    },
    get projectAssignmentUnsaved() {
      return projectAssignmentUnsaved;
    },
    get projectAssignmentEditingDisabled() {
      return projectAssignmentEditingDisabled;
    },
    get anyParentUnsaved() {
      return anyParentUnsaved;
    },
    refreshParent,
    parentWriteOperation,
    parentActionOperation,
    stageParentAction,
    projectAssignmentOperation,
    stageProjectAssignment,
    stageParentShared,
    parentSharedOperation,
    stageParentCell,
    changeProjectSource,
    reloadProjectSource,
    loadParentOriginals,
    showParentPanel,
    blockedLoadReason,
    resetForPlot,
    initForLoadedPlot,
    saveDraftHandler,
    undoDraftHandler,
    lockBlockedReason,
    getDisposeParts,
  };
}

export type SiviParentSessionsController = ReturnType<typeof createSiviParentSessions>;
