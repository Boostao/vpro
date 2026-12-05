import { refreshSiviChildEditorsImpl } from './fs882FormHelpers';
import { disposePlotSiviSessions } from './fs882FormSivi';
import { buildSiviSessionsApi, type SiviSessionsDeps } from './siviSessionsApi';
import { createSiviLifecycleSessions, type SiviLifecycleOwner } from './useSiviLifecycleSessions.svelte';
import { createSiviParentSessions } from './useSiviParentSessions.svelte';
import { createSiviVegSessions, type SiviVegEditorOwner } from './useSiviVegSessions.svelte';

export type { SiviSessionsDeps } from './siviSessionsApi';

export function createSiviSessions(deps: SiviSessionsDeps) {
  const parent = createSiviParentSessions(deps);

  function refreshChildEditors(plot: string, owner: SiviVegEditorOwner | SiviLifecycleOwner) {
    return refreshSiviChildEditorsImpl({
      plot,
      owner,
      siviCreationPending: lifecycle.creationPending,
      siviDeletionPending: lifecycle.deletionPending,
      siviRestorationPending: lifecycle.restorationPending,
      siviCreationUndoPending: lifecycle.creationUndoPending,
      sessions: veg.getSessions(),
      loadChildData: deps.loadChildData,
    });
  }

  const veg = createSiviVegSessions(deps, {
    getAnyParentUnsaved: () => parent.anyParentUnsaved,
    refreshChildEditors,
  });

  const lifecycle = createSiviLifecycleSessions(deps, {
    getParent: () => parent,
    refreshChildEditors,
  });

  const anyBusy = $derived(parent.parentBusy || veg.anyVegBusy || lifecycle.creationBusy || lifecycle.lifecycleBusy);

  function refreshAllParentPeers(plot: string) {
    const { parentWriteSession, parentActionSession, projectAssignmentSession, parentSharedSession } = parent;
    return parent.refreshParent(plot, [
      parentWriteSession,
      parentActionSession,
      projectAssignmentSession,
      parentSharedSession,
    ]);
  }

  async function refreshProjectMetadata(plotNumber: string) {
    const { parentSession, parentSourceSession } = parent;
    if (!parentSession?.view().original && !parentSession?.view().error) {
      await deps.loadChildData(plotNumber);
      return;
    }
    await refreshAllParentPeers(plotNumber);
    if (
      parentSourceSession &&
      (parentSourceSession.view().choices || parentSourceSession.view().error) &&
      !(await parentSourceSession.load())
    ) {
      throw new Error(
        parentSourceSession.view().error ?? 'ProjectID choices did not refresh after the metadata commit.'
      );
    }
  }

  function blockedLoadReason(): string | null {
    return lifecycle.blockedLoadReason() ?? parent.blockedLoadReason() ?? veg.blockedLoadReason();
  }

  function resetForPlot() {
    parent.resetForPlot();
    veg.resetForPlot();
  }

  function initForLoadedPlot(plot: string, extendedShrubs: boolean) {
    parent.initForLoadedPlot(plot);
    veg.initForLoadedPlot(plot, extendedShrubs);
  }

  function disposeAll() {
    const parentParts = parent.getDisposeParts();
    const vegParts = veg.getDisposeParts();
    disposePlotSiviSessions(
      { ...parentParts.sessions, ...vegParts.sessions },
      { ...parentParts.reads, ...vegParts.reads }
    );
  }

  function saveDraftHandler(): (() => Promise<void | boolean>) | null {
    return lifecycle.saveDraftHandler() ?? parent.saveDraftHandler() ?? veg.saveDraftHandler();
  }

  function undoDraftHandler(): (() => void) | null {
    return lifecycle.undoDraftHandler() ?? parent.undoDraftHandler() ?? veg.undoDraftHandler();
  }

  function lockBlockedReason(): string | null {
    return (
      lifecycle.destructiveLockBlockedReason() ??
      parent.lockBlockedReason() ??
      veg.lockBlockedReason() ??
      lifecycle.creationLockBlockedReason()
    );
  }

  function anySessionBlocked(): boolean {
    const { heightClose, coverClose, combinedClose, collectedClose, speciesClose, identityClose } = veg;
    const { parentWriteClose, parentActionClose, projectAssignmentClose, parentSharedClose } = parent;
    return [
      heightClose,
      coverClose,
      combinedClose,
      collectedClose,
      speciesClose,
      identityClose,
      parentWriteClose,
      parentActionClose,
      projectAssignmentClose,
      parentSharedClose,
    ].some((c) => c?.blocked ?? false);
  }

  function saveReasonFields() {
    return {
      siviParentActionUnsaved: parent.parentActionUnsaved,
      siviParentActionClose: parent.parentActionClose,
      siviParentWriteUnsaved: parent.parentWriteUnsaved,
      siviParentWriteClose: parent.parentWriteClose,
      siviParentSharedUnsaved: parent.parentSharedUnsaved,
      siviParentSharedClose: parent.parentSharedClose,
      siviProjectAssignmentUnsaved: parent.projectAssignmentUnsaved,
      siviProjectAssignmentClose: parent.projectAssignmentClose,
      siviUnsaved: veg.heightUnsaved,
      siviClose: veg.heightClose,
      siviCoverUnsaved: veg.coverUnsaved,
      siviCoverClose: veg.coverClose,
      siviCombinedUnsaved: veg.combinedUnsaved,
      siviCombinedClose: veg.combinedClose,
      siviCollectedUnsaved: veg.collectedUnsaved,
      siviCollectedClose: veg.collectedClose,
      siviSpeciesUnsaved: veg.speciesUnsaved,
      siviSpeciesClose: veg.speciesClose,
      siviIdentityUnsaved: veg.identityUnsaved,
      siviIdentityClose: veg.identityClose,
    };
  }

  return buildSiviSessionsApi(parent, veg, lifecycle, {
    getAnyBusy: () => anyBusy,
    refreshAllParentPeers,
    refreshProjectMetadata,
    blockedLoadReason,
    resetForPlot,
    initForLoadedPlot,
    disposeAll,
    saveDraftHandler,
    undoDraftHandler,
    lockBlockedReason,
    anySessionBlocked,
    saveReasonFields,
  });
}

export type SiviSessionsController = ReturnType<typeof createSiviSessions>;
