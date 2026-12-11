import { tick, untrack } from 'svelte';
import type { FS882Header, PlotEntryService } from '../../bindings/github.com/boostao/vpro/app';
import type { PlotBundle } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import type { bindContextPlots } from '../shared/contextPlots';
import { formatError, type ReadRequests } from '../shared/readRequests';
import { notifications } from '../shell/notificationService.svelte';
import {
  getCachedContextCapabilities,
  getCachedPlotBundle,
  invalidatePlotBundle,
  invalidateProjectIdChoices,
  invalidateSpeciesLists,
  invalidateWorkingUnitChoices,
  peekPlotBundle,
  prefetchPlotBundle,
  setCachedContextCapabilities,
  type CachedContextCapabilities,
} from './entryReferenceCache';
import type { FS882ControllerDeps, FS882TabId } from './fs882FormControllerTypes';
import { firstMatch, newEmptyFS882Draft } from './fs882FormHelpers';
import type { EditorCloseState } from './fs882FormSivi';
import type { FS882ChildWorkflowsController } from './useFS882ChildWorkflows.svelte';
import type { FS882EditLockController } from './useFS882EditLock.svelte';
import type { FS882SubEditorsController } from './useFS882SubEditors.svelte';
import type { SiviSessionsController } from './useSiviSessions.svelte';
import type { WorkingUnitSession } from './workingUnitEditor';

export interface FS882PlotIODeps {
  siviContextId: string;
  siviStandalone: boolean;
  plotService: typeof PlotEntryService & ReturnType<typeof bindContextPlots>;
  reads: ReadRequests;
  workingUnitSession: WorkingUnitSession & { plot: string };
  controllerDeps: FS882ControllerDeps;
  children: FS882ChildWorkflowsController;
  sivi: SiviSessionsController;
  subEditors: FS882SubEditorsController;
  editLockState: FS882EditLockController;
  getStandaloneTwoPage: () => boolean;
  getActiveTab: () => FS882TabId;
  setActiveTab: (tab: FS882TabId) => void;
  getExtendedShrubs: () => boolean;
  getBusy: () => boolean;
  setBusy: (b: boolean) => void;
  getHeaderWorkflowBusy: () => boolean;
  getDirty: () => boolean;
  setDirty: (d: boolean) => void;
  getChildUnsaved: () => boolean;
  getMensurationDirty: () => boolean;
  getError: () => string | null;
  setError: (e: string | null) => void;
  getDraft: () => FS882Header;
  setDraft: (d: FS882Header) => void;
  getOriginal: () => FS882Header | null;
  setOriginal: (o: FS882Header | null) => void;
  setActiveLayerDepthRaw: (v: string | null) => void;
  getHeaderValidation: () => Record<string, string>;
  setHeaderValidation: (v: Record<string, string>) => void;
  getCapabilities: () => Record<string, boolean | undefined>;
  setCapabilities: (c: Record<string, boolean | undefined>) => void;
  getCapabilitiesReady: () => boolean;
  setCapabilitiesReady: (r: boolean) => void;
  setMasterAllowed: (m: boolean) => void;
  bumpHeaderRevision: () => void;
  getContainer: () => HTMLDivElement | undefined;
  invalidHeaderMessage: string;
  headerValidationError: (msg: string) => string;
  resetTransientUiForPlot: (p?: string) => void;
  resetToNewPlotDraft: () => void;
  getCloseState: () => EditorCloseState;
}

export function createFS882PlotIO(io: FS882PlotIODeps) {
  const {
    siviContextId,
    siviStandalone,
    plotService: PlotService,
    reads,
    workingUnitSession,
    controllerDeps,
    children,
    sivi,
  } = io;
  let loadRequest = 0;
  let prefetchGeneration = 0;
  let prefetchTimer: ReturnType<typeof setTimeout> | null = null;

  function cancelNeighborPrefetch() {
    prefetchGeneration += 1;
    if (prefetchTimer !== null) {
      clearTimeout(prefetchTimer);
      prefetchTimer = null;
    }
  }

  function scheduleNeighborPrefetch(currentPlot: string) {
    const getPlotBundle = PlotService.GetPlotBundle;
    if (typeof getPlotBundle !== 'function' || !siviContextId) return;
    cancelNeighborPrefetch();
    const gen = prefetchGeneration;
    const neighbors = (controllerDeps.getNeighborPlots?.() ?? []).filter((n) => Boolean(n && n !== currentPlot));
    if (neighbors.length === 0) return;
    prefetchTimer = setTimeout(() => {
      prefetchTimer = null;
      if (gen !== prefetchGeneration) return;
      for (const neighbor of neighbors) {
        if (gen !== prefetchGeneration) return;
        void prefetchPlotBundle<PlotBundle>(siviContextId, neighbor, async () => {
          const res = await getPlotBundle(neighbor, false);
          if (!res || !res.header) throw new Error(`Plot ${neighbor} could not be prefetched.`);
          return res;
        });
      }
    }, 0);
  }

  $effect(() => {
    const neighbors = controllerDeps.getNeighborPlots?.() ?? [];
    const loadedPlot = io.getOriginal()?.plotNumber ?? '';
    if (!loadedPlot || io.getBusy() || !io.getCapabilitiesReady() || neighbors.length === 0) return;
    untrack(() => scheduleNeighborPrefetch(loadedPlot));
  });

  function invalidateAfterSUTransfer(bulkPlots: boolean) {
    cancelNeighborPrefetch();
    invalidateWorkingUnitChoices(siviContextId);
    if (bulkPlots) invalidatePlotBundle(siviContextId);
  }

  function invalidateAfterSpeciesCodeCheck() {
    cancelNeighborPrefetch();
    invalidatePlotBundle(siviContextId);
    invalidateSpeciesLists(siviContextId);
  }

  function invalidateAfterProjectMetadata() {
    invalidateProjectIdChoices(siviContextId);
  }

  async function refreshAfterRestore(plot: string, request: number) {
    cancelNeighborPrefetch();
    invalidatePlotBundle(siviContextId, plot);
    invalidateWorkingUnitChoices(siviContextId, 'env');
    invalidateProjectIdChoices(siviContextId);
    const header = await reads.track(PlotService.GetPlot(plot));
    if (!header) throw new Error('Restored plot could not be reloaded.');
    await children.loadChildData(plot, { includeAudit: true });
    if (request !== loadRequest) return;
    io.setDraft({ ...header, locked: io.getDraft().locked });
    io.setOriginal(structuredClone(header));
    io.setActiveLayerDepthRaw(null);
    io.setDirty(false);
    io.setHeaderValidation({});
    io.bumpHeaderRevision();
  }

  function applyLoadedBundle(
    bundle: PlotBundle,
    cachedCaps?: CachedContextCapabilities,
    skipSiviInit = false
  ): CachedContextCapabilities {
    if (!bundle.header) throw new Error('Plot could not be loaded.');
    const resolvedHeaderCaps = bundle.headerCapabilities ?? cachedCaps?.headerCapabilities ?? null;
    if (resolvedHeaderCaps === null) throw new Error('Header capabilities were not returned.');
    const resolvedMaster =
      typeof bundle.canEditMasterBEC === 'boolean' ? bundle.canEditMasterBEC : (cachedCaps?.masterAllowed ?? false);
    const resolvedChildCaps = children.applyBundleChildren(bundle, cachedCaps?.childCapabilities);
    const nextCaps: CachedContextCapabilities = {
      headerCapabilities: resolvedHeaderCaps,
      childCapabilities: resolvedChildCaps,
      masterAllowed: resolvedMaster,
    };
    setCachedContextCapabilities(siviContextId, nextCaps);
    io.setCapabilities(resolvedHeaderCaps);
    io.setMasterAllowed(resolvedMaster);
    io.setDraft(structuredClone(bundle.header));
    io.setOriginal(structuredClone(bundle.header));
    io.setActiveLayerDepthRaw(null);
    io.setDirty(false);
    io.setHeaderValidation({});
    if (!skipSiviInit) {
      sivi.initForLoadedPlot(bundle.header.plotNumber, io.getExtendedShrubs());
    }
    io.setCapabilitiesReady(true);
    return nextCaps;
  }

  async function load(p?: string, options?: { force?: boolean }) {
    const blockedReason = sivi.blockedLoadReason();
    if (blockedReason) {
      io.setError(blockedReason);
      return;
    }
    const force = Boolean(options?.force);
    loadRequest += 1;
    const request = loadRequest;
    reads.cancelAll();
    io.resetTransientUiForPlot(p);

    const getPlotBundle = PlotService.GetPlotBundle;
    const cachedCaps = !force ? getCachedContextCapabilities(siviContextId) : undefined;

    // Synchronous prefetch hit: apply atomically with ZERO busy=true transition and ZERO RPCs
    if (p && !force && cachedCaps && typeof getPlotBundle === 'function') {
      const cachedBundle = peekPlotBundle<PlotBundle>(siviContextId, p);
      if (cachedBundle && cachedBundle.header) {
        try {
          applyLoadedBundle(cachedBundle, cachedCaps);
          if (siviStandalone && sivi.parentSession) {
            if (io.getActiveTab() !== 'veg') io.setActiveTab('siviParent');
            sivi.parentOpen = true;
            io.setBusy(true);
            try {
              await sivi.loadParentOriginals();
            } finally {
              if (request === loadRequest) io.setBusy(false);
            }
          }
          if (request === loadRequest) scheduleNeighborPrefetch(p);
          return;
        } catch (e) {
          if (request === loadRequest) {
            io.setError(formatError(e));
            io.setCapabilitiesReady(false);
            io.subEditors.clearTwoPageOnLoadError();
          }
          return;
        }
      }
    }

    io.setBusy(true);
    io.setCapabilitiesReady(false);
    io.setMasterAllowed(false);
    try {
      if (p && typeof getPlotBundle === 'function') {
        if (force) invalidatePlotBundle(siviContextId, p);
        const includeCaps = !cachedCaps;
        let siviPreInitialized = false;
        let siviOriginalsPromise: Promise<void> | null = null;
        if (siviStandalone) {
          sivi.initForLoadedPlot(p, io.getExtendedShrubs());
          if (sivi.parentSession) {
            siviPreInitialized = true;
            if (io.getActiveTab() !== 'veg') io.setActiveTab('siviParent');
            sivi.parentOpen = true;
            siviOriginalsPromise = sivi.loadParentOriginals();
          }
        }
        const bundlePromise = getCachedPlotBundle<PlotBundle>(siviContextId, p, async () => {
          const res = await getPlotBundle(p, includeCaps);
          if (!res || !res.header) throw new Error(`Plot ${p} could not be loaded.`);
          return res;
        });
        let bundle: PlotBundle;
        if (siviOriginalsPromise) {
          const [resolvedBundle] = await Promise.all([bundlePromise, siviOriginalsPromise]);
          bundle = resolvedBundle;
        } else {
          bundle = await bundlePromise;
        }
        if (request !== loadRequest) return;
        if (!cachedCaps && (!bundle.headerCapabilities || !bundle.childCapabilities)) {
          invalidatePlotBundle(siviContextId, p);
          bundle = await getCachedPlotBundle<PlotBundle>(siviContextId, p, async () => {
            const res = await getPlotBundle(p, true);
            if (!res || !res.header) throw new Error(`Plot ${p} could not be loaded.`);
            return res;
          });
          if (request !== loadRequest) return;
        }
        const skipInit = siviPreInitialized && bundle.header?.plotNumber === p;
        applyLoadedBundle(bundle, cachedCaps, skipInit);
        if (siviStandalone && sivi.parentSession && !skipInit) {
          if (io.getActiveTab() !== 'veg') io.setActiveTab('siviParent');
          sivi.parentOpen = true;
          await sivi.loadParentOriginals();
        }
        if (request === loadRequest) scheduleNeighborPrefetch(p);
        return;
      }

      // Fallback path: brand-new plot (p === undefined) OR minimal mock PlotService without GetPlotBundle
      const [fields, res, masterPolicy] = await Promise.all([
        cachedCaps?.headerCapabilities
          ? Promise.resolve(cachedCaps.headerCapabilities)
          : reads.track(PlotService.GetHeaderCapabilities()),
        p ? reads.track(PlotService.GetPlot(p)) : Promise.resolve(null),
        cachedCaps !== undefined
          ? Promise.resolve(cachedCaps.masterAllowed)
          : reads.track(PlotService.CanEditMasterBEC()),
      ]);
      if (request !== loadRequest) return;
      if (fields === null) throw new Error('Header capabilities were not returned.');
      io.setCapabilities(fields);
      io.setMasterAllowed(masterPolicy);
      if (p && !res) throw new Error(`Plot ${p} could not be loaded.`);
      if (p && !io.getStandaloneTwoPage()) await children.loadChildData(p);
      if (request !== loadRequest) return;
      if (res !== null) {
        io.setDraft({ ...res });
        io.setOriginal(structuredClone(res));
        io.setActiveLayerDepthRaw(null);
        io.setDirty(false);
        io.setHeaderValidation({});
        sivi.initForLoadedPlot(res.plotNumber, io.getExtendedShrubs());
        if (!cachedCaps && !io.getStandaloneTwoPage()) {
          setCachedContextCapabilities(siviContextId, {
            headerCapabilities: fields,
            childCapabilities: children.childCapabilities,
            masterAllowed: masterPolicy,
          });
        }
      } else {
        io.resetToNewPlotDraft();
      }
      io.setCapabilitiesReady(true);
      if (siviStandalone && sivi.parentSession) {
        if (io.getActiveTab() !== 'veg') io.setActiveTab('siviParent');
        sivi.parentOpen = true;
        await sivi.loadParentOriginals();
      }
    } catch (e) {
      if (request === loadRequest) {
        io.setError(formatError(e));
        io.subEditors.clearTwoPageOnLoadError();
      }
    } finally {
      if (request === loadRequest) io.setBusy(false);
    }
  }

  async function save() {
    if (io.editLockState.authEditLocked) {
      io.setError(io.editLockState.editLock?.reason || 'Data is locked (read-only). Sign in from Work Space to edit.');
      return;
    }
    const blocked =
      firstMatch<string>([
        [
          () => sivi.sourceAuthorityUnknown,
          'Read owned ProjectID choices to observe the source preference outcome before saving.',
        ],
        [() => io.getBusy() || io.getHeaderWorkflowBusy(), 'Wait for the current operation to finish before saving.'],
        [
          () => sivi.deletionPending || sivi.restorationPending || sivi.creationUndoPending,
          'Confirm deletion/restoration/creation Undo explicitly in its reviewed panel or discard the unsubmitted review; ordinary Save never performs it.',
        ],
        [
          () => io.subEditors.codeCheckOpen,
          'Save replacements or personal metadata explicitly, then close species-code review; ordinary plot Save never applies them.',
        ],
        [
          () => io.subEditors.metadataOpen,
          'Save or Undo metadata explicitly, then close metadata review; ordinary plot Save never applies it.',
        ],
        [
          () => io.subEditors.profileReviewBlocked,
          'Save or Undo profile drafts explicitly; ordinary plot Save never writes profile rules.',
        ],
      ]) ?? children.saveBlockedReason();
    if (blocked) {
      io.setError(blocked);
      return;
    }
    const draftHandler =
      children.creationDraft !== null
        ? () => children.saveVegetationCreation()
        : (sivi.saveDraftHandler() ?? children.saveDraftHandler());
    if (draftHandler) {
      await draftHandler();
      return;
    }
    const invalid = io.getContainer()?.querySelector<HTMLInputElement>('.header-editor input:invalid');
    if (invalid) {
      invalid.reportValidity();
      io.setError(io.invalidHeaderMessage);
      return;
    }
    const validation = Object.values(io.getHeaderValidation())[0];
    if (validation) {
      io.setError(io.headerValidationError(validation));
      return;
    }
    const draft = io.getDraft();
    if (!io.getCapabilitiesReady() || draft.locked) {
      io.setError('The header is not available for saving.');
      return;
    }
    if (!draft.plotNumber.trim()) {
      io.setError('Plot Number is required.');
      return;
    }
    io.setBusy(true);
    io.setError(null);
    controllerDeps.setSuccess(null);
    const original = io.getOriginal();
    const prevUserSiteUnit = original?.userSiteUnit ?? null;
    const prevProjectId = original?.projectId ?? null;
    try {
      const capabilities = io.getCapabilities();
      const payload = $state.snapshot({ ...draft, locked: capabilities.locked === true && draft.locked });
      if (original) await PlotService.UpdatePlot({ ...payload, original: $state.snapshot(original) } as FS882Header);
      else await PlotService.CreatePlot(payload);
      cancelNeighborPrefetch();
      invalidatePlotBundle(siviContextId, draft.plotNumber);
      if (prevUserSiteUnit !== (draft.userSiteUnit ?? null)) {
        invalidateWorkingUnitChoices(siviContextId, 'env');
      }
      if (prevProjectId !== (draft.projectId ?? null)) {
        invalidateProjectIdChoices(siviContextId);
      }
      children.invalidateAuditForPlot();
      io.setOriginal(structuredClone($state.snapshot(draft)));
      io.setActiveLayerDepthRaw(null);
      workingUnitSession.plot = draft.plotNumber;
      io.setDirty(false);
      io.setHeaderValidation({});
      controllerDeps.setSuccess(`Plot ${draft.plotNumber} saved successfully.`, true);
      notifications.success(`Plot ${draft.plotNumber} saved`, 'Saved to project file.', {
        category: 'entry',
        source: 'FS882 Form',
        contextTag: draft.plotNumber ? `Plot ${draft.plotNumber}` : undefined,
      });
      await children.loadChildData(draft.plotNumber, { includeAudit: io.getActiveTab() === 'audit' });
      if (sivi.parentSession?.view().original || sivi.parentSession?.view().error)
        await sivi.refreshAllParentPeers(draft.plotNumber);
      io.setBusy(false);
      if (controllerDeps.onSaved) {
        await tick();
        await controllerDeps.onSaved(draft.plotNumber);
      }
    } catch (e) {
      const rawMsg = formatError(e);
      const conflict =
        rawMsg.includes('plot changed since it was loaded') ||
        rawMsg.includes('no longer exists; reload before saving');
      io.setError(rawMsg);
      if (conflict)
        notifications.error(`Plot ${draft.plotNumber} save conflict`, rawMsg, {
          category: 'entry',
          source: 'FS882 Form',
          contextTag: draft.plotNumber ? `Plot ${draft.plotNumber}` : undefined,
        });
    } finally {
      io.setBusy(false);
    }
  }

  async function saveForClose(): Promise<boolean> {
    if (io.subEditors.twoPageOpen && typeof io.subEditors.twoPageEditor?.saveForClose === 'function')
      return await io.subEditors.twoPageEditor.saveForClose();
    const state = io.getCloseState();
    if (!state.canSave) {
      io.setError(state.saveReason);
      return false;
    }
    await save();
    const dirty = io.getDirty();
    const childUnsaved = io.getChildUnsaved();
    const headerValidation = io.getHeaderValidation();
    const error = io.getError();
    return !dirty && !childUnsaved && Object.keys(headerValidation).length === 0 && error === null;
  }

  function undo() {
    if (io.subEditors.twoPageOpen) {
      io.subEditors.twoPageEditor?.undo();
      return;
    }
    if (io.subEditors.environmentSUOpen) {
      io.subEditors.environmentSUEditor?.undo();
      return;
    }
    if (io.getBusy() || io.getHeaderWorkflowBusy()) {
      io.setError('Wait for the current operation to finish before undoing changes.');
      return;
    }
    const { codeCheckOpen, codeCheckEditor, metadataOpen, metadataEditor, profileReviewBlocked, profileEditor } =
      io.subEditors;
    const modalUndo = firstMatch<() => void>([
      [() => codeCheckOpen, () => codeCheckEditor?.undo()],
      [() => metadataOpen, () => metadataEditor?.undo()],
      [() => profileReviewBlocked, () => profileEditor?.undo()],
    ]);
    const handler = modalUndo ?? children.undoDraftHandler() ?? sivi.undoDraftHandler();
    if (handler) {
      handler();
      return;
    }
    const original = io.getOriginal();
    const nextDraft = original ? structuredClone($state.snapshot(original)) : newEmptyFS882Draft();
    io.setDraft(nextDraft);
    io.setActiveLayerDepthRaw(null);
    io.setDirty(false);
    io.setHeaderValidation({});
    io.setError(null);
    io.bumpHeaderRevision();
    controllerDeps.setSuccess('Changes undone.', true);
    notifications.success(
      'Draft changes undone',
      nextDraft.plotNumber ? `Plot ${nextDraft.plotNumber} restored to last saved state.` : 'Draft reset.',
      {
        category: 'entry',
        source: 'FS882 Form',
        contextTag: nextDraft.plotNumber ? `Plot ${nextDraft.plotNumber}` : undefined,
      }
    );
  }

  async function toggleLock() {
    if (io.editLockState.authEditLocked) {
      io.setError(io.editLockState.editLock?.reason || 'Data is locked (read-only). Sign in from Work Space to edit.');
      return;
    }
    const blocked =
      firstMatch<string>([
        [
          () => io.getBusy() || io.getHeaderWorkflowBusy(),
          'Wait for the current operation to finish before changing the plot lock.',
        ],
        [() => io.subEditors.codeCheckOpen, 'Finish or close species-code review before changing the plot lock.'],
        [() => io.subEditors.metadataOpen, 'Finish or close metadata review before changing the plot lock.'],
        [() => io.subEditors.profileReviewBlocked, 'Finish profile drafts before changing the plot lock.'],
        [
          () => io.getMensurationDirty(),
          'Save or discard unsaved Card 4 mensuration edits before changing the plot lock.',
        ],
      ]) ??
      sivi.lockBlockedReason() ??
      children.lockBlockedReason();
    if (blocked) {
      io.setError(blocked);
      return;
    }
    const draft = io.getDraft();
    if (!draft.locked && io.getDirty()) {
      await save();
      if (io.getDirty()) return;
    }
    draft.locked = !draft.locked;
    notifications.success(
      draft.locked ? `Plot ${draft.plotNumber || ''} locked`.trim() : `Plot ${draft.plotNumber || ''} unlocked`.trim(),
      draft.locked ? 'Form is now protected in read-only mode.' : 'Form is now unlocked for editing.',
      { category: 'entry', source: 'FS882 Form', contextTag: draft.plotNumber ? `Plot ${draft.plotNumber}` : undefined }
    );
  }

  function disposeAll() {
    cancelNeighborPrefetch();
    loadRequest += 1;
  }

  return {
    get loadRequest() {
      return loadRequest;
    },
    cancelNeighborPrefetch,
    scheduleNeighborPrefetch,
    invalidateAfterSUTransfer,
    invalidateAfterSpeciesCodeCheck,
    invalidateAfterProjectMetadata,
    refreshAfterRestore,
    load,
    save,
    saveForClose,
    undo,
    toggleLock,
    disposeAll,
  };
}

export type FS882PlotIOController = ReturnType<typeof createFS882PlotIO>;
