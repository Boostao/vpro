import { onDestroy, tick, untrack } from 'svelte';
import { ContextService, PlotEntryService, type FS882Header } from '../../bindings/github.com/boostao/vpro/app';
import { registerLivePlotDiagnosticsProvider } from '../diagnostics/lmh25DraftBridge';
import { bindContextPlots } from '../shared/contextPlots';
import { formatError, ReadRequests } from '../shared/readRequests';
import { IS_WEB_READONLY } from '../web/runtimeMode';
import type { ClassicCardId, ClassicLayoutMode } from './classicFS882Helpers';
import { navigateSourceEnter } from './enterNavigation';
import {
  getCachedContextValue,
  invalidatePlotBundle,
  invalidateProjectIdChoices,
  invalidateWorkingUnitChoices,
} from './entryReferenceCache';
import { focusValidationTarget, type FormValidationItem } from './formValidationSummary';
import { mergeSoilDraftRows } from './fs882FormChildren';
import { buildFS882ControllerApi } from './fs882FormControllerApi';
import { FS882_TABS, SIVI_TABS, type FS882ControllerDeps, type FS882TabId } from './fs882FormControllerTypes';
import { newEmptyFS882Draft, toRecord } from './fs882FormHelpers';
import {
  applyDiagnosticHumusThicknessImpl,
  computeFS882SubEditorCloseOverride,
  computeHeaderValidationError,
  computeSaveReason,
} from './fs882FormLoadSave';
import { observeProjectIdDatalist, type EditorCloseState } from './fs882FormSivi';
import { ordinaryNumberValue, ordinaryTextError } from './ordinaryEditor';
import type { VegetationMode } from './paperLayout';
import { createFS882ChildWorkflows } from './useFS882ChildWorkflows.svelte';
import { createFS882DerivedGates } from './useFS882DerivedGates.svelte';
import { createFS882EditLock } from './useFS882EditLock.svelte';
import { createFS882PlotIO } from './useFS882PlotIO.svelte';
import { createFS882SubEditors } from './useFS882SubEditors.svelte';
import { createSiviSessions } from './useSiviSessions.svelte';
import type { WorkingUnitSession } from './workingUnitEditor';

export type {
  FS882ControllerDeps,
  FS882DiagnosticsState,
  FS882FormBaseProps,
  FS882TabId,
} from './fs882FormControllerTypes';

export function createFS882Controller(deps: FS882ControllerDeps) {
  const siviContextId = untrack(() => deps.contextId);
  const PlotService = { ...PlotEntryService, ...bindContextPlots(siviContextId) };
  const siviStandalone = untrack(() => deps.getEntryForm() === 'sivi');
  const standaloneTwoPage = $derived(deps.getEntryForm() === 'fs882-twopage');
  const reads = new ReadRequests();
  const workingUnitSession: WorkingUnitSession & { plot: string } = { mode: null, plot: '' };

  let activeTab = $state<FS882TabId>('site');
  let layoutMode = $state<ClassicLayoutMode>('single');
  let splitLeftCard = $state<ClassicCardId>('site');
  let splitRightCard = $state<ClassicCardId>('veg');
  let vegetationMode = $state<VegetationMode>('initial');
  let extendedShrubs = $state(false);
  let busy = $state(false);
  let error = $state<string | null>(null);
  let dirty = $state(false);
  let mensurationDirty = $state(false);
  let mensurationBusy = $state(false);
  let mensurationSaveHandler: (() => Promise<void>) | null = null;
  let headerValidation = $state<Record<string, string>>({});
  let capabilities = $state<Record<string, boolean | undefined>>({});
  let capabilitiesReady = $state(false);
  let masterAllowed = $state(false);
  let container = $state<HTMLDivElement>();
  let headerRevision = $state(0);
  let lastSiviProjectSource: string | null = null;
  let draft = $state<FS882Header>(newEmptyFS882Draft());
  let original = $state<FS882Header | null>(null);
  let activeLayerDepthRaw = $state<string | null>(null);
  let projectIdDatalist = $state<string[]>([]);

  const pState = $derived(deps.getProjectState());
  const visibleTabs = $derived(
    (siviStandalone ? SIVI_TABS : FS882_TABS).filter((tab) => !IS_WEB_READONLY || tab.id !== 'audit')
  );
  const separateSUSelected = $derived(
    Boolean(pState?.activeSU && pState.activeSU !== 'None' && pState.suPath && pState.suPath !== pState.projectPath)
  );

  const editLockState = createFS882EditLock({
    siviContextId,
    getActiveContextId: () => pState?.contextId,
  });

  const children = createFS882ChildWorkflows({
    contextId: siviContextId,
    plotService: PlotService,
    reads,
    getLoadRequest: () => plotIO.loadRequest,
    getDraft: () => draft,
    getOriginal: () => original,
    getBusy: () => busy,
    setBusy: (b) => {
      busy = b;
    },
    getDirty: () => dirty,
    getCapabilitiesReady: () => capabilitiesReady,
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
    getHeaderWorkflowBusy: () => gates.headerWorkflowBusy,
    getChildParentDisabled: () => gates.childParentDisabled,
    getSiviChildUnsaved: () => sivi.anyChildUnsaved,
    getChildUnsaved: () => gates.childUnsaved,
    getCurrentError: () => error,
    setError: (e) => {
      error = e;
    },
    appendError: (s) => {
      error = (error ?? '') + s;
    },
    setSuccess: (s) => deps.setSuccess(s, false),
    isAuditTabActive: () => activeTab === 'audit',
    onChildWrite: () => plotIO.cancelNeighborPrefetch(),
  });

  const sivi = createSiviSessions({
    contextId: siviContextId,
    reads,
    getActiveContextId: () => deps.getProjectState()?.contextId,
    getActiveProject: () => deps.getProjectState()?.activeProject,
    getOriginal: () => original,
    getDraftLocked: () => draft.locked,
    getBusy: () => busy,
    getDirty: () => dirty,
    getNonArcticHeaderDirty: () => gates.nonArcticHeaderDirty,
    getCapabilitiesReady: () => capabilitiesReady,
    getHeaderValidationCount: () => Object.keys(headerValidation).length,
    getOtherHeaderWorkflowBusy: () => gates.otherHeaderWorkflowBusy,
    getHeaderWorkflowBusy: () => gates.headerWorkflowBusy,
    getPictureBusy: () => subEditors.pictureBusy,
    getChildParentDisabled: () => gates.childParentDisabled,
    getOrdinaryChildPeerUnsaved: () => children.anyOrdinaryUnsaved,
    getHasPersonalDraft: () => children.personalDraft !== null,
    getSiviCreationPeerUnsaved: () => gates.siviCreationPeerUnsaved,
    getNonParentChildUnsaved: () => gates.nonParentChildUnsaved,
    getChildUnsaved: () => gates.childUnsaved,
    getCurrentError: () => error,
    setError: (e) => {
      error = e;
    },
    setSuccess: (s) => deps.setSuccess(s, false),
    invalidateCapabilities: () => {
      capabilitiesReady = false;
    },
    onShowParentTab: () => {
      activeTab = 'siviParent';
    },
    loadChildData: (p) => {
      plotIO.cancelNeighborPrefetch();
      invalidatePlotBundle(siviContextId, p);
      return children.loadChildData(p);
    },
    applyRefreshedHeader: (header) => {
      plotIO.cancelNeighborPrefetch();
      invalidatePlotBundle(siviContextId, header.plotNumber);
      if ((original?.userSiteUnit ?? null) !== (header.userSiteUnit ?? null)) {
        invalidateWorkingUnitChoices(siviContextId, 'env');
      }
      if ((original?.projectId ?? null) !== (header.projectId ?? null)) {
        invalidateProjectIdChoices(siviContextId);
      }
      draft = { ...header };
      original = structuredClone(header);
      activeLayerDepthRaw = null;
      dirty = false;
      headerValidation = {};
    },
  });

  const subEditors = createFS882SubEditors({
    contextId: deps.contextId,
    siviContextId,
    siviStandalone,
    getStandaloneTwoPage: () => standaloneTwoPage,
    getProjectState: () => pState,
    getSeparateSUSelected: () => separateSUSelected,
    getDraft: () => draft,
    getOriginal: () => original,
    getExtendedShrubs: () => extendedShrubs,
    getChildParentDisabled: () => gates.childParentDisabled,
    getChildUnsaved: () => gates.childUnsaved,
    getHeaderValidationCount: () => Object.keys(headerValidation).length,
    getSiviSourceBarrier: () => sivi.sourceBarrier,
    getTwoPageVegetationParentBlocked: () => gates.twoPageVegetationParentBlocked,
    cancelNeighborPrefetch: () => plotIO.cancelNeighborPrefetch(),
    refreshAllParentPeers: (p) => sivi.refreshAllParentPeers(p),
    setError: (e) => {
      error = e;
    },
    setSuccess: deps.setSuccess,
  });

  const gates = createFS882DerivedGates({
    siviStandalone,
    children,
    sivi,
    subEditors,
    editLockState,
    getActiveTab: () => activeTab,
    getLayoutMode: () => layoutMode,
    getSplitLeftCard: () => splitLeftCard,
    getSplitRightCard: () => splitRightCard,
    getExtendedShrubs: () => extendedShrubs,
    getBusy: () => busy,
    getError: () => error,
    getDirty: () => dirty,
    getMensurationDirty: () => mensurationDirty,
    getMensurationBusy: () => mensurationBusy,
    getHeaderValidation: () => headerValidation,
    getCapabilitiesReady: () => capabilitiesReady,
    getDraft: () => draft,
    getOriginal: () => original,
    getActiveLayerDepthRaw: () => activeLayerDepthRaw,
  });

  const invalidHeaderMessage = 'Correct the invalid header input before saving.';
  function headerValidationError(message: string) {
    return computeHeaderValidationError(message, headerValidation);
  }

  function resetToNewPlotDraft() {
    draft = newEmptyFS882Draft();
    original = null;
    activeLayerDepthRaw = null;
    dirty = false;
    headerValidation = {};
  }

  function resetTransientUiForPlot(p?: string) {
    const hadInvalidHeader =
      Object.keys(headerValidation).length > 0 || Boolean(container?.querySelector('.header-editor input:invalid'));
    subEditors.resetForPlot(p);
    error = null;
    deps.setSuccess(null);
    activeLayerDepthRaw = null;
    dirty = false;
    mensurationDirty = false;
    mensurationBusy = false;
    headerValidation = {};
    if (!siviStandalone && activeTab === 'siviParent') {
      activeTab = 'site';
    }
    if (workingUnitSession.plot !== (p ?? '')) workingUnitSession.mode = null;
    workingUnitSession.plot = p ?? '';
    sivi.resetForPlot();
    children.resetForPlot();
    if (hadInvalidHeader) headerRevision += 1;
  }

  const plotIO = createFS882PlotIO({
    siviContextId,
    siviStandalone,
    plotService: PlotService,
    reads,
    workingUnitSession,
    controllerDeps: deps,
    children,
    sivi,
    subEditors,
    editLockState,
    getStandaloneTwoPage: () => standaloneTwoPage,
    getActiveTab: () => activeTab,
    setActiveTab: (t) => {
      activeTab = t;
    },
    getExtendedShrubs: () => extendedShrubs,
    getBusy: () => busy,
    setBusy: (b) => {
      busy = b;
    },
    getHeaderWorkflowBusy: () => gates.headerWorkflowBusy,
    getDirty: () => dirty,
    setDirty: (d) => {
      dirty = d;
    },
    getChildUnsaved: () => gates.childUnsaved,
    getMensurationDirty: () => mensurationDirty,
    getError: () => error,
    setError: (e) => {
      error = e;
    },
    getDraft: () => draft,
    setDraft: (d) => {
      draft = d;
    },
    getOriginal: () => original,
    setOriginal: (o) => {
      original = o;
    },
    setActiveLayerDepthRaw: (v) => {
      activeLayerDepthRaw = v;
    },
    getHeaderValidation: () => headerValidation,
    setHeaderValidation: (v) => {
      headerValidation = v;
    },
    getCapabilities: () => capabilities,
    setCapabilities: (c) => {
      capabilities = c;
    },
    getCapabilitiesReady: () => capabilitiesReady,
    setCapabilitiesReady: (r) => {
      capabilitiesReady = r;
    },
    setMasterAllowed: (m) => {
      masterAllowed = m;
    },
    bumpHeaderRevision: () => {
      headerRevision += 1;
    },
    getContainer: () => container,
    invalidHeaderMessage,
    headerValidationError,
    resetTransientUiForPlot,
    resetToNewPlotDraft,
    getCloseState,
  });

  function setExtendedShrubs(next: boolean) {
    extendedShrubs = next;
    sivi.setPresentation(next);
    if (next) vegetationMode = 'cover';
  }

  $effect(() => {
    deps.onBusyChange?.(gates.hostEditorBusy);
  });
  $effect(() => {
    const source = sivi.parentSourceView?.choices?.Source ?? null;
    if (source !== null && lastSiviProjectSource !== null && source !== lastSiviProjectSource) {
      invalidateProjectIdChoices(siviContextId);
    }
    if (source !== null) lastSiviProjectSource = source;
  });
  $effect(() => {
    if (standaloneTwoPage) return;
    return observeProjectIdDatalist({
      sourceChoices: sivi.parentSourceView?.choices,
      assignmentChoices: sivi.projectAssignmentView?.choices,
      contextId: siviContextId,
      fetchChoices:
        typeof ContextService?.GetSIVIProjectIDChoices === 'function'
          ? (cid) => getCachedContextValue(cid, 'projectIdChoices', () => ContextService.GetSIVIProjectIDChoices(cid))
          : undefined,
      onChoices: (next) => {
        projectIdDatalist = next;
      },
    });
  });
  $effect(() => {
    const loadedPlot = original?.plotNumber ?? '';
    const expected = deps.getPlotNumber() ?? '';
    const matches = Boolean(loadedPlot && (!expected || loadedPlot === expected));
    const unregister = matches
      ? registerLivePlotDiagnosticsProvider(siviContextId, loadedPlot, () => ({
          header: toRecord($state.snapshot(draft)),
          humus: mergeSoilDraftRows('Humus', children.humusList, children.soilDrafts, (r) =>
            toRecord($state.snapshot(r))
          ),
          mineral: mergeSoilDraftRows('Mineral', children.mineralList, children.soilDrafts, (r) =>
            toRecord($state.snapshot(r))
          ),
        }))
      : () => {};
    deps.onDiagnosticsContextChange?.({
      plotNumber: matches ? loadedPlot : '',
      header: matches ? { plotNumber: loadedPlot } : null,
      humus: [],
      mineral: [],
    });
    return unregister;
  });
  $effect(() => {
    const plot = deps.getPlotNumber();
    untrack(() => void plotIO.load(plot));
  });
  $effect(() => {
    if (siviStandalone || standaloneTwoPage) return;
    untrack(() => void children.loadReferenceLists());
  });
  $effect(() => {
    const tab = activeTab;
    const cards = gates.visibleCards;
    const loadedPlot = original?.plotNumber ?? null;
    const isBusy = busy;
    if (standaloneTwoPage) return;
    untrack(() => {
      if (tab === 'veg' || cards.has('veg')) {
        void children.ensureSpeciesReferencesLoaded();
        void children.ensureAttributeSuggestionsLoaded();
      }
      if (tab === 'vegOther') {
        void children.ensureAttributeSuggestionsLoaded();
      }
      if (tab === 'soils' || cards.has('soils')) {
        void children.ensureSoilSuggestionsLoaded();
      }
      if (tab === 'audit' && loadedPlot && !isBusy) {
        void children.loadAuditEntries(loadedPlot);
      }
    });
  });
  onDestroy(() => {
    plotIO.disposeAll();
    invalidatePlotBundle(siviContextId);
    invalidateWorkingUnitChoices(siviContextId);
    invalidateProjectIdChoices(siviContextId);
    subEditors.disposeAll();
    sivi.disposeAll();
    children.disposeAll();
    reads.cancelAll();
  });

  function registerMensurationSave(handler: (() => Promise<void>) | null) {
    mensurationSaveHandler = handler;
  }

  async function saveMensuration() {
    if (!mensurationSaveHandler) return;
    await mensurationSaveHandler();
    if (!mensurationDirty) {
      deps.setSuccess('Card 4 mensuration saved.', true);
    }
  }

  async function vegetationNotesTab() {
    activeTab = 'soils';
    await tick();
    document.querySelector<HTMLInputElement>('#header-soilSurveyor')?.focus();
  }
  function sourceEnter(event: KeyboardEvent) {
    const mod = event.ctrlKey || event.metaKey;
    const keyLower = event.key.toLowerCase();

    if (mod && !event.altKey && !event.shiftKey && keyLower === 's') {
      if (subEditors.metadataOpen) return;
      event.preventDefault();
      if (!editLockState.authEditLocked && !draft.locked && !busy && !mensurationBusy && capabilitiesReady) {
        if (mensurationDirty && !dirty && !gates.nonParentChildUnsaved && !sivi.anyParentUnsaved) {
          void saveMensuration();
        } else if (!gates.headerWorkflowBusy && (dirty || gates.childUnsaved)) {
          void plotIO.save();
        }
      }
      return;
    }

    if (mod && !event.altKey && !event.shiftKey && keyLower === 'f') {
      const searchInput = container?.querySelector<HTMLInputElement>('[data-record-search-input]');
      if (searchInput && !searchInput.disabled) {
        event.preventDefault();
        searchInput.focus();
        searchInput.select();
        return;
      }
    }

    if (mod && !event.altKey && !event.shiftKey && keyLower === 'g') {
      const indexInput = container?.querySelector<HTMLInputElement>('[data-record-index-input]');
      if (indexInput && !indexInput.disabled) {
        event.preventDefault();
        indexInput.focus();
        indexInput.select();
        return;
      }
    }

    if (
      (event.altKey && !mod && !event.shiftKey && event.key === 'ArrowLeft') ||
      (event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey && event.key === 'PageUp')
    ) {
      if (!siviStandalone && deps.onStepPrevPlot) {
        event.preventDefault();
        deps.onStepPrevPlot();
        return;
      }
    }

    if (
      (event.altKey && !mod && !event.shiftKey && event.key === 'ArrowRight') ||
      (event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey && event.key === 'PageDown')
    ) {
      if (!siviStandalone && deps.onStepNextPlot) {
        event.preventDefault();
        deps.onStepNextPlot();
        return;
      }
    }

    if (event.altKey && !mod && !event.shiftKey && ['1', '2', '3', '4'].includes(event.key)) {
      if (!siviStandalone && !standaloneTwoPage) {
        const cardMap: Record<string, ClassicCardId> = {
          '1': 'site',
          '2': 'soils',
          '3': 'veg',
          '4': 'mensuration',
        };
        const targetCard = cardMap[event.key];
        if (targetCard && deps.onSwitchClassicCard) {
          event.preventDefault();
          deps.onSwitchClassicCard(targetCard);
          return;
        }
      }
    }

    if (event.altKey && !mod && !event.shiftKey && keyLower === 'p') {
      if (subEditors.twoPageOpen && subEditors.twoPageScope === 'entry') return;
      event.preventDefault();
      subEditors.fieldCardModalOpen = !subEditors.fieldCardModalOpen;
      if (subEditors.fieldCardModalOpen) subEditors.fieldCardSplitOpen = false;
      return;
    }
    if (!container) return;
    try {
      navigateSourceEnter(event, container);
    } catch (cause) {
      error = `Source Enter navigation failed; drafts retained: ${formatError(cause)}`;
    }
  }
  function markDirty() {
    dirty = true;
    deps.setSuccess(null);
  }
  function validateHeader(key: string, message: string | null) {
    const next = { ...headerValidation },
      previous = next[key];
    if (
      previous !== undefined &&
      (error === previous || error === headerValidationError(previous) || error === invalidHeaderMessage)
    )
      error = null;
    if (message === null) delete next[key];
    else next[key] = message;
    headerValidation = next;
  }
  function stageSnowCoverRegime(raw: string) {
    if (gates.arcticInputsDisabled || capabilities.snowCoverRegime !== true) return;
    const value = raw === '' ? null : raw;
    draft.snowCoverRegime = value;
    validateHeader(
      'snowCoverRegime',
      ordinaryTextError(
        { label: 'Snow cover regime', kind: 'text', maximum: 1 },
        value,
        original?.snowCoverRegime ?? null
      )
    );
    markDirty();
  }
  function stageActiveLayerDepth(raw: string) {
    if (gates.arcticInputsDisabled || capabilities.activeLayerDepth !== true) return;
    activeLayerDepthRaw = raw;
    const cell = ordinaryNumberValue(
      { label: 'Active layer depth', kind: 'single' },
      raw,
      original?.activeLayerDepth ?? null
    );
    if (cell.error === null) draft.activeLayerDepth = cell.value;
    validateHeader('activeLayerDepth', cell.error);
    markDirty();
  }
  async function handleValidationJump(item: FormValidationItem) {
    activeTab = item.tab;
    if (item.tab === 'siviParent') sivi.parentOpen = true;
    await tick();
    focusValidationTarget(container, item);
  }
  function applyDiagnosticHumusThickness(v: number) {
    applyDiagnosticHumusThicknessImpl({
      disabled: gates.headerInputsDisabled,
      supported: capabilities.humusThickness === true,
      value: v,
      draft,
      original,
      setError: (e) => {
        error = e;
      },
      validateHeader,
      markDirty,
      bumpRevision: () => {
        headerRevision += 1;
      },
    });
  }
  function applyDiagnosticSMR(smr: string) {
    if (gates.headerInputsDisabled || capabilities.moistureRegime !== true) return;
    draft.moistureRegime = smr === '' ? null : smr;
    validateHeader('moistureRegime', null);
    markDirty();
    headerRevision += 1;
  }
  function applyDiagnosticSNR(snr: string) {
    if (gates.headerInputsDisabled || capabilities.nutrientRegime !== true) return;
    draft.nutrientRegime = snr === '' ? null : snr;
    validateHeader('nutrientRegime', null);
    markDirty();
    headerRevision += 1;
  }
  function getCloseState(): EditorCloseState {
    void subEditors.twoPageRevision;
    const headerWorkflowBusy = gates.headerWorkflowBusy;
    const override = computeFS882SubEditorCloseOverride({
      twoPageVegetationBusy: subEditors.twoPageVegetationBusy,
      twoPageVegetationBlocked: subEditors.twoPageVegetationBlocked,
      twoPageSoilBusy: subEditors.twoPageSoilBusy,
      twoPageSoilBlocked: subEditors.twoPageSoilBlocked,
      lifecycleOverride: sivi.lifecycleCloseOverride(busy, headerWorkflowBusy),
      twoPageOpen: subEditors.twoPageOpen,
      twoPageClose: subEditors.twoPageEditor ? () => subEditors.twoPageEditor!.getCloseState() : undefined,
      environmentSUOpen: subEditors.environmentSUOpen,
      environmentSUClose: subEditors.environmentSUEditor
        ? () => subEditors.environmentSUEditor!.getCloseState()
        : undefined,
      profileReviewBlocked: subEditors.profileReviewBlocked,
      profileClose: subEditors.profileEditor ? () => subEditors.profileEditor!.getCloseState() : undefined,
      metadataOpen: subEditors.metadataOpen,
      metadataClose: subEditors.metadataEditor ? () => subEditors.metadataEditor!.getCloseState() : undefined,
      codeCheckOpen: subEditors.codeCheckOpen,
      codeCheckClose: subEditors.codeCheckEditor ? () => subEditors.codeCheckEditor!.getCloseState() : undefined,
      creationOverride: sivi.creationCloseOverride(busy, headerWorkflowBusy, error),
      error,
    });
    if (override) return override;
    const invalid = Object.keys(headerValidation).length > 0 || children.hasInvalidDrafts();
    const invalidChild = Boolean(container?.querySelector('.source-child input:invalid'));
    const baseSaveReason = computeSaveReason({
      busy: busy || mensurationBusy,
      headerWorkflowBusy,
      capabilitiesReady,
      locked: editLockState.authEditLocked || draft.locked,
      ...sivi.saveReasonFields(),
      ...children.saveReasonFields(),
      invalidChild,
      invalid,
      plotNumber: draft.plotNumber,
    });
    const saveReason =
      baseSaveReason || (mensurationDirty ? 'Save or discard unsaved Card 4 mensuration edits before closing.' : '');
    const childUnsaved = gates.childUnsaved;
    return {
      unsaved: dirty || childUnsaved || invalid || children.newChild !== null || invalidChild,
      busy: busy || headerWorkflowBusy,
      blocked: sivi.anySessionBlocked(),
      canSave: saveReason === '',
      saveReason,
      error,
    };
  }

  return buildFS882ControllerApi(
    {
      contextId: deps.contextId,
      siviContextId,
      siviStandalone,
      PlotService,
      workingUnitSession,
      children,
      sivi,
      get standaloneTwoPage() {
        return standaloneTwoPage;
      },
      get pState() {
        return pState;
      },
      get visibleTabs() {
        return visibleTabs;
      },
      get activeTab() {
        return activeTab;
      },
      set activeTab(v: FS882TabId) {
        activeTab = v;
      },
      get container() {
        return container;
      },
      set container(v: HTMLDivElement | undefined) {
        container = v;
      },
      get vegetationMode() {
        return vegetationMode;
      },
      set vegetationMode(v: VegetationMode) {
        vegetationMode = v;
      },
      get extendedShrubs() {
        return extendedShrubs;
      },
      get busy() {
        return busy;
      },
      set busy(v: boolean) {
        busy = v;
      },
      get mensurationDirty() {
        return mensurationDirty;
      },
      set mensurationDirty(v: boolean) {
        mensurationDirty = v;
      },
      get mensurationBusy() {
        return mensurationBusy;
      },
      set mensurationBusy(v: boolean) {
        mensurationBusy = v;
      },
      get error() {
        return error;
      },
      set error(v: string | null) {
        error = v;
      },
      get dirty() {
        return dirty;
      },
      get headerValidation() {
        return headerValidation;
      },
      set headerValidation(v: Record<string, string>) {
        headerValidation = v;
      },
      get capabilities() {
        return capabilities;
      },
      get capabilitiesReady() {
        return capabilitiesReady;
      },
      set capabilitiesReady(v: boolean) {
        capabilitiesReady = v;
      },
      get masterAllowed() {
        return masterAllowed;
      },
      get headerRevision() {
        return headerRevision;
      },
      get draft() {
        return draft;
      },
      set draft(v: FS882Header) {
        draft = v;
      },
      get original() {
        return original;
      },
      set original(v: FS882Header | null) {
        original = v;
      },
      get projectIdDatalist() {
        return projectIdDatalist;
      },
      get separateSUSelected() {
        return separateSUSelected;
      },
      get layoutMode() {
        return layoutMode;
      },
      set layoutMode(v: ClassicLayoutMode) {
        layoutMode = v;
      },
      get splitLeftCard() {
        return splitLeftCard;
      },
      set splitLeftCard(v: ClassicCardId) {
        splitLeftCard = v;
      },
      get splitRightCard() {
        return splitRightCard;
      },
      set splitRightCard(v: ClassicCardId) {
        splitRightCard = v;
      },
      setExtendedShrubs,
      vegetationNotesTab,
      sourceEnter,
      markDirty,
      validateHeader,
      stageSnowCoverRegime,
      stageActiveLayerDepth,
      handleValidationJump,
      applyDiagnosticHumusThickness,
      applyDiagnosticSMR,
      applyDiagnosticSNR,
      registerMensurationSave,
      saveMensuration,
      getCloseState,
    },
    gates,
    subEditors,
    editLockState,
    plotIO
  );
}

export type FS882Controller = ReturnType<typeof createFS882Controller>;
