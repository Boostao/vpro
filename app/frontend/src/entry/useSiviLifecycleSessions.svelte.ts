import { pictureMetadataSession as ownedPictureMetadataSession } from '../pictures/pictureMetadataSessions';
import { formatError } from '../shared/readRequests';
import { observeSession } from '../shared/reactiveSession.svelte';
import type { EditorCloseState } from '../shell/closeLifecycle';
import { firstMatch } from './fs882FormHelpers';
import { formatSiviRestorationTargets } from './fs882FormLoadSave';
import { refreshSiviLifecycleListsImpl, type SIVICreationDraft, type SIVICreationForm } from './fs882FormSivi';
import {
  executeSiviCreationOpImpl,
  executeSiviCreationUndoOpImpl,
  executeSiviLifecycleOpImpl,
} from './fs882FormSiviOps';
import { siviCreationSession as ownedSIVICreationSession } from './siviCreationSessions';
import { siviCreationUndoSession as ownedSIVICreationUndoSession } from './siviCreationUndoSessions';
import {
  siviDeletionRestorationSession as ownedSIVIRestorationSession,
  siviDeletionSession as ownedSIVIDeletionSession,
} from './siviDeletionSessions';
import type { SiviParentSessionsController } from './useSiviParentSessions.svelte';
import type { SiviSessionsDeps } from './siviSessionsApi';

export type SiviLifecycleOwner = 'creation' | 'deletion' | 'restoration' | 'creationUndo';

export function createSiviLifecycleSessions(
  deps: SiviSessionsDeps,
  bridge: {
    getParent: () => SiviParentSessionsController;
    refreshChildEditors: (plot: string, owner: SiviLifecycleOwner) => Promise<void>;
  }
) {
  let creationHostBusy = $state(false);
  let lifecycleHostBusy = $state(false);

  const ownerScope = $derived.by(() => {
    const project = deps.getActiveProject();
    const plot = deps.getOriginal()?.plotNumber;
    return deps.contextId && project && plot ? { contextId: deps.contextId, project, plot } : undefined;
  });

  const pictureMetadataSession = $derived(
    ownerScope
      ? ownedPictureMetadataSession({
          contextId: ownerScope.contextId,
          project: ownerScope.project,
          plotNumber: ownerScope.plot,
        })
      : undefined
  );
  const pictureMetadataObs = observeSession(
    () => pictureMetadataSession,
    (s) => s.closeState()
  );
  const pictureMetadataClose = $derived(pictureMetadataObs.current);
  const pictureMetadataPending = $derived(
    Boolean(
      pictureMetadataClose &&
      (pictureMetadataClose.unsaved || pictureMetadataClose.blocked || pictureMetadataClose.busy)
    )
  );

  const creationSession = $derived(ownerScope ? ownedSIVICreationSession(ownerScope) : undefined);
  const creationObs = observeSession(
    () => creationSession,
    (s) => ({ view: s.view(), close: s.closeState() })
  );
  const creationView = $derived(creationObs.current?.view);
  const creationClose = $derived(creationObs.current?.close);
  const creationPending = $derived(
    Boolean(creationClose && (creationClose.unsaved || creationClose.blocked || creationClose.busy))
  );
  const creationBusy = $derived(creationHostBusy || (creationClose?.busy ?? false));

  const deletionSession = $derived(ownerScope ? ownedSIVIDeletionSession(ownerScope) : undefined);
  const deletionObs = observeSession(
    () => deletionSession,
    (s) => ({ view: s.view(), close: s.closeState() })
  );
  const deletionView = $derived(deletionObs.current?.view);
  const deletionClose = $derived(deletionObs.current?.close);
  const deletionPending = $derived(
    Boolean(deletionClose && (deletionClose.unsaved || deletionClose.blocked || deletionClose.busy))
  );

  const restorationSession = $derived(ownerScope ? ownedSIVIRestorationSession(ownerScope) : undefined);
  const restorationObs = observeSession(
    () => restorationSession,
    (s) => ({ view: s.view(), close: s.closeState() })
  );
  const restorationView = $derived(restorationObs.current?.view);
  const restorationClose = $derived(restorationObs.current?.close);
  const restorationPending = $derived(
    Boolean(restorationClose && (restorationClose.unsaved || restorationClose.blocked || restorationClose.busy))
  );

  const creationUndoSession = $derived(ownerScope ? ownedSIVICreationUndoSession(ownerScope) : undefined);
  const creationUndoObs = observeSession(
    () => creationUndoSession,
    (s) => ({ view: s.view(), close: s.closeState() })
  );
  const creationUndoView = $derived(creationUndoObs.current?.view);
  const creationUndoClose = $derived(creationUndoObs.current?.close);
  const creationUndoPending = $derived(
    Boolean(creationUndoClose && (creationUndoClose.unsaved || creationUndoClose.blocked || creationUndoClose.busy))
  );

  const lifecycleBusy = $derived(
    lifecycleHostBusy ||
      (deletionClose?.busy ?? false) ||
      (restorationClose?.busy ?? false) ||
      (creationUndoClose?.busy ?? false)
  );
  const restorationTargets = $derived(formatSiviRestorationTargets(restorationView));
  const anyLifecyclePending = $derived(creationPending || deletionPending || restorationPending || creationUndoPending);

  function recoveryBaseBlocked(selfBusy: boolean, hostBusy: boolean, otherLifecyclePending: boolean): boolean {
    return (
      deps.getBusy() ||
      hostBusy ||
      (deps.getOtherHeaderWorkflowBusy() && !selfBusy) ||
      deps.getPictureBusy() ||
      pictureMetadataPending ||
      deps.getSiviCreationPeerUnsaved() ||
      otherLifecyclePending ||
      bridge.getParent().anyParentUnsaved
    );
  }
  function editingGateBlocked(): boolean {
    return (
      !deps.getCapabilitiesReady() ||
      deps.getDraftLocked() ||
      bridge.getParent().sourceBarrier ||
      deps.getDirty() ||
      deps.getOriginal() === null ||
      deps.getHasPersonalDraft() ||
      deps.getHeaderValidationCount() > 0
    );
  }

  const creationRecoveryDisabled = $derived(
    recoveryBaseBlocked(
      creationClose?.busy ?? false,
      creationHostBusy,
      deletionPending || restorationPending || creationUndoPending
    )
  );
  const deletionRecoveryDisabled = $derived(
    recoveryBaseBlocked(
      deletionClose?.busy ?? false,
      lifecycleHostBusy,
      creationPending || restorationPending || creationUndoPending
    )
  );
  const restorationRecoveryDisabled = $derived(
    recoveryBaseBlocked(
      restorationClose?.busy ?? false,
      lifecycleHostBusy,
      creationPending || deletionPending || creationUndoPending
    )
  );
  const creationUndoRecoveryDisabled = $derived(
    recoveryBaseBlocked(
      creationUndoClose?.busy ?? false,
      lifecycleHostBusy,
      creationPending || deletionPending || restorationPending
    )
  );
  const creationEditingDisabled = $derived(creationRecoveryDisabled || editingGateBlocked());
  const deletionEditingDisabled = $derived(deletionRecoveryDisabled || editingGateBlocked());
  const restorationEditingDisabled = $derived(restorationRecoveryDisabled || editingGateBlocked());
  const creationUndoEditingDisabled = $derived(creationUndoRecoveryDisabled || editingGateBlocked());

  function refreshLifecycleLists(owner: SiviLifecycleOwner) {
    return refreshSiviLifecycleListsImpl({ owner, deletionSession, restorationSession, creationUndoSession });
  }

  function creationOperation(
    operation: 'load' | 'start' | 'save' | 'undo' | 'resolve' | 'cancel',
    form?: SIVICreationForm
  ) {
    return executeSiviCreationOpImpl({
      session: creationSession,
      enabled: true,
      recoveryDisabled: creationRecoveryDisabled,
      editingDisabled: creationEditingDisabled,
      operation,
      form,
      getCurrentSession: () => creationSession,
      setHostBusy: (b) => {
        creationHostBusy = b;
      },
      invalidateCapabilities: deps.invalidateCapabilities,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
      randomUUID: () => crypto.randomUUID(),
      refreshPeers: async (plot) => {
        await bridge.refreshChildEditors(plot, 'creation');
        await refreshLifecycleLists('creation');
      },
    });
  }
  function stageCreation(d: SIVICreationDraft) {
    try {
      if (!creationSession || creationEditingDisabled)
        throw new Error('Unlock the clean owned parent before correcting SIVI creation.');
      creationSession.updateDraft(d);
      deps.setError(creationSession.view().error);
      deps.setSuccess(null);
    } catch (cause) {
      deps.setError(`SIVI creation correction failed; retained draft unchanged: ${formatError(cause)}`);
    }
  }
  function lifecycleOperation(
    kind: 'deletion' | 'restoration',
    operation: 'load' | 'history' | 'review' | 'save' | 'undo' | 'resolve' | 'cancel',
    identity?: string,
    form?: SIVICreationForm
  ) {
    return executeSiviLifecycleOpImpl({
      kind,
      operation,
      identity,
      form,
      deletionSession,
      restorationSession,
      enabled: true,
      recoveryDisabled: kind === 'deletion' ? deletionRecoveryDisabled : restorationRecoveryDisabled,
      editingDisabled: kind === 'deletion' ? deletionEditingDisabled : restorationEditingDisabled,
      getCurrentSession: () => (kind === 'deletion' ? deletionSession : restorationSession),
      setHostBusy: (b) => {
        lifecycleHostBusy = b;
      },
      invalidateCapabilities: deps.invalidateCapabilities,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
      randomUUID: () => crypto.randomUUID(),
      refreshPeers: async (plot, k) => {
        await bridge.refreshChildEditors(plot, k);
        await refreshLifecycleLists(k);
      },
    });
  }
  function stageLifecycle(kind: 'deletion' | 'restoration', confirmed: boolean, action?: 'retain' | 'prune') {
    try {
      if (kind === 'deletion') {
        if (!deletionSession || deletionEditingDisabled)
          throw new Error('Unlock the clean owned parent before confirming deletion.');
        deletionSession.confirm(confirmed);
        deps.setError(deletionSession.view().error);
      } else {
        if (!restorationSession || restorationEditingDisabled)
          throw new Error('Unlock the clean owned parent before confirming restoration.');
        if (action) restorationSession.choose(action);
        else restorationSession.confirm(confirmed);
        deps.setError(restorationSession.view().error);
      }
      deps.setSuccess(null);
    } catch (cause) {
      deps.setError(`SIVI ${kind} confirmation failed; retained review unchanged: ${formatError(cause)}`);
    }
  }
  function creationUndoOperation(
    operation: 'history' | 'review' | 'undo' | 'discard' | 'resolve' | 'cancel',
    historyId?: string
  ) {
    return executeSiviCreationUndoOpImpl({
      session: creationUndoSession,
      enabled: true,
      recoveryDisabled: creationUndoRecoveryDisabled,
      editingDisabled: creationUndoEditingDisabled,
      operation,
      historyId,
      getCurrentSession: () => creationUndoSession,
      setHostBusy: (b) => {
        lifecycleHostBusy = b;
      },
      invalidateCapabilities: deps.invalidateCapabilities,
      setError: deps.setError,
      setSuccess: deps.setSuccess,
      randomUUID: () => crypto.randomUUID(),
      refreshPeers: async (plot) => {
        await bridge.refreshChildEditors(plot, 'creationUndo');
        await refreshLifecycleLists('creationUndo');
      },
    });
  }
  function stageCreationUndo(confirmed: boolean, action?: 'retain' | 'prune') {
    try {
      if (!creationUndoSession || creationUndoEditingDisabled)
        throw new Error('Unlock the clean owned parent before confirming creation Undo.');
      if (action) creationUndoSession.choose(action);
      else creationUndoSession.confirm(confirmed);
      deps.setError(creationUndoSession.view().error);
      deps.setSuccess(null);
    } catch (cause) {
      deps.setError(`SIVI creation Undo confirmation failed; retained review unchanged: ${formatError(cause)}`);
    }
  }

  function blockedLoadReason(): string | null {
    return firstMatch<string>([
      [
        () => deletionPending || restorationPending || creationUndoPending,
        'Finish the source deletion/restoration/creation Undo review or resolve its exact retained request before replacing the plot owner.',
      ],
      [
        () => creationPending,
        'Finish SIVI creation or resolve its exact retained request before replacing the plot owner.',
      ],
      [
        () => pictureMetadataPending,
        'Finish or explicitly discard picture metadata drafts/recovery before replacing their plot owner.',
      ],
    ]);
  }

  function saveDraftHandler(): (() => Promise<void | boolean>) | null {
    return firstMatch<() => Promise<void | boolean>>([[() => creationPending, () => creationOperation('save')]]);
  }

  function undoDraftHandler(): (() => void) | null {
    return firstMatch<() => void>([
      [() => deletionPending, () => void lifecycleOperation('deletion', 'undo')],
      [() => restorationPending, () => void lifecycleOperation('restoration', 'undo')],
      [() => creationUndoPending, () => void creationUndoOperation('discard')],
      [() => creationPending, () => void creationOperation('undo')],
    ]);
  }

  function destructiveLockBlockedReason(): string | null {
    return firstMatch<string>([
      [
        () => deletionPending || restorationPending || creationUndoPending,
        'Finish or resolve source deletion/restoration/creation Undo before changing the plot lock.',
      ],
    ]);
  }

  function creationLockBlockedReason(): string | null {
    return firstMatch<string>([
      [
        () => creationPending,
        'SIVI creation drafts or unknown acknowledgements must be resolved before changing the plot lock.',
      ],
    ]);
  }

  function lifecycleCloseOverride(busy: boolean, headerWorkflowBusy: boolean): EditorCloseState | null {
    if (pictureMetadataPending && pictureMetadataClose) {
      return {
        ...pictureMetadataClose,
        canSave: false,
        saveReason:
          pictureMetadataClose.blocked || pictureMetadataClose.busy
            ? pictureMetadataClose.saveReason
            : 'Save picture metadata explicitly or discard its draft before parent Save, Lock or close.',
      };
    }
    const parentSourceView = bridge.getParent().parentSourceView;
    if (parentSourceView?.authorityUnknown) {
      return {
        unsaved: true,
        busy: parentSourceView.busy,
        blocked: true,
        canSave: false,
        saveReason: 'Reload owned ProjectID choices to observe the source preference outcome before saving or closing.',
        error: parentSourceView.error ?? 'ProjectID source preference outcome is unknown.',
      };
    }
    const lc =
      creationUndoPending && creationUndoClose?.blocked
        ? creationUndoClose
        : deletionPending
          ? deletionClose
          : restorationPending
            ? restorationClose
            : creationUndoPending
              ? creationUndoClose
              : null;
    if (!lc) return null;
    return {
      ...lc,
      canSave: false,
      busy: busy || headerWorkflowBusy || lc.busy,
      saveReason:
        lc.blocked || lc.busy
          ? lc.saveReason
          : 'Finish source deletion/restoration/creation Undo explicitly or discard its unsubmitted review before parent Save, Lock or close.',
    };
  }

  function creationCloseOverride(
    busy: boolean,
    headerWorkflowBusy: boolean,
    error: string | null
  ): EditorCloseState | null {
    if (!creationPending || !creationClose) return null;
    return {
      ...creationClose,
      busy: busy || headerWorkflowBusy || creationClose.busy,
      canSave: !creationEditingDisabled && creationClose.canSave,
      saveReason: creationEditingDisabled
        ? 'Finish conflicting work before creating the retained SIVI row.'
        : creationClose.saveReason,
      error: creationClose.error ?? error,
    };
  }

  return {
    get pictureMetadataSession() {
      return pictureMetadataSession;
    },
    get pictureMetadataClose() {
      return pictureMetadataClose;
    },
    get pictureMetadataPending() {
      return pictureMetadataPending;
    },
    get creationSession() {
      return creationSession;
    },
    get creationView() {
      return creationView;
    },
    get creationClose() {
      return creationClose;
    },
    get creationPending() {
      return creationPending;
    },
    get creationBusy() {
      return creationBusy;
    },
    get creationEditingDisabled() {
      return creationEditingDisabled;
    },
    get creationRecoveryDisabled() {
      return creationRecoveryDisabled;
    },
    get deletionView() {
      return deletionView;
    },
    get deletionClose() {
      return deletionClose;
    },
    get deletionPending() {
      return deletionPending;
    },
    get deletionEditingDisabled() {
      return deletionEditingDisabled;
    },
    get deletionRecoveryDisabled() {
      return deletionRecoveryDisabled;
    },
    get restorationView() {
      return restorationView;
    },
    get restorationClose() {
      return restorationClose;
    },
    get restorationPending() {
      return restorationPending;
    },
    get restorationTargets() {
      return restorationTargets;
    },
    get restorationEditingDisabled() {
      return restorationEditingDisabled;
    },
    get restorationRecoveryDisabled() {
      return restorationRecoveryDisabled;
    },
    get creationUndoView() {
      return creationUndoView;
    },
    get creationUndoClose() {
      return creationUndoClose;
    },
    get creationUndoPending() {
      return creationUndoPending;
    },
    get creationUndoEditingDisabled() {
      return creationUndoEditingDisabled;
    },
    get creationUndoRecoveryDisabled() {
      return creationUndoRecoveryDisabled;
    },
    get lifecycleBusy() {
      return lifecycleBusy;
    },
    get anyLifecyclePending() {
      return anyLifecyclePending;
    },
    creationOperation,
    stageCreation,
    lifecycleOperation,
    stageLifecycle,
    creationUndoOperation,
    stageCreationUndo,
    blockedLoadReason,
    saveDraftHandler,
    undoDraftHandler,
    destructiveLockBlockedReason,
    creationLockBlockedReason,
    lifecycleCloseOverride,
    creationCloseOverride,
  };
}

export type SiviLifecycleSessionsController = ReturnType<typeof createSiviLifecycleSessions>;
