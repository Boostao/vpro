import { tick } from 'svelte';
import {
  ContextService,
  type ProjectPlotProfileFilterRequest,
  type StartupState,
} from '../../bindings/github.com/boostao/vpro/app';
import {
  profileNavigationPage,
  validateProfileNavigation,
  type ProfileNavigation,
} from '../classification/projectPlotProfileReview';
import {
  defaultHelpPort,
  resolveContextualHelpTarget,
  type HelpDrawerTab,
  type HelpMenuAction,
  type WhatsNewStatus,
} from '../help/helpSystem';
import { peekPlotBundle } from '../entry/entryReferenceCache';
import { formatError, ReadRequests } from '../shared/readRequests';
import { plotLookupInputError, validateScopedPlotLookup } from '../shared/scopedPlotLookup';
import { webMeta } from '../shared/state';
import { IS_WEB_READONLY } from '../web/runtimeMode';
import type { EditorCloseState } from './closeLifecycle';
import type { CommandPaletteAction } from './commandPalette';
import { notifications, type NotificationStateSnapshot } from './notificationService.svelte';
import {
  dispatchShellCommandPaletteAction,
  installShellViewportAndWhatsNew,
  persistContextExpandedPreference,
  runConfirmResetWorkspaceToSample,
} from './shellCommandDispatch';
import { createShellPlotCatalog } from './shellPlotCatalog.svelte';
import { buildShellCommandCatalogInput, type DiagnosticsDraftContext } from './shellPlotOps';
import type { ProjectAdminTabId, ShellControllerBridge, ShellReactiveSnapshot, ShellStatePatch } from './shellUiTypes';

export type { ShellControllerBridge, ShellReactiveSnapshot, ShellStatePatch };

export async function lookupScopedPlotOp(params: {
  number: string;
  contextId: string;
  profileNavigation: ProfileNavigation | null;
  plotReads: ReadRequests;
  stateReads: ReadRequests;
  getCurrentContextId: () => string | undefined;
  contextService?: Pick<typeof ContextService, 'ResolveProjectPlotProfileNavigation' | 'LookupScopedPlot'>;
}) {
  const {
    number,
    contextId,
    profileNavigation,
    plotReads,
    stateReads,
    getCurrentContextId,
    contextService = ContextService,
  } = params;
  const invalid = plotLookupInputError(number);
  if (invalid) throw new Error(invalid);
  if (profileNavigation) {
    if (profileNavigation.contextId !== contextId) {
      throw new Error('Reviewed profile navigation belongs to an old context.');
    }
    const rawNav = await plotReads.track(
      contextService.ResolveProjectPlotProfileNavigation(contextId, profileNavigation.proposal)
    );
    if (getCurrentContextId() !== contextId) {
      throw new Error('Project/SU context changed; navigation was not published.');
    }
    const next = validateProfileNavigation(rawNav, profileNavigation.proposal, contextId);
    if (!next.plots.some((plot) => plot.plotNumber === number)) {
      throw new Error('Plot is outside the reviewed profile filter; current filter is unchanged.');
    }
  }
  const result = await stateReads.track(contextService.LookupScopedPlot(contextId, { plotNumber: number }));
  if (getCurrentContextId() !== contextId) {
    throw new Error('Find belongs to an old context; current editor is unchanged.');
  }
  return validateScopedPlotLookup(result, number, contextId);
}

export function createShellUiController(bridge: ShellControllerBridge) {
  let helpDrawerOpen = $state(false);
  let helpDrawerTopicId = $state('site.plot_number');
  let helpDrawerTab = $state<HelpDrawerTab>('inspector');
  let tourOpen = $state(false);
  let tourInitialId = $state<string | null>(null);
  let shortcutsModalOpen = $state(false);
  let whatsNewModalOpen = $state(false);
  let aboutModalOpen = $state(false);
  let authSignInOpen = $state(false);
  let userSetupOpen = $state(false);
  let resetSampleConfirmOpen = $state(false);
  let whatsNewStatus = $state.raw<WhatsNewStatus | null>(null);
  let whatsNewPromptDismissed = $state(false);
  let contextExpanded = $state(false);
  let isNarrowViewport = $state(false);
  let commandPaletteOpen = $state(false);
  let notificationDrawerOpen = $state(false);
  let newSiviModalOpen = $state(false);
  let notifSnapshot = $state<NotificationStateSnapshot>(notifications.getSnapshot());
  let webMetaPicturesAvailable = $state<boolean>(true);
  let startupInfo = $state<StartupState | null>(null);
  let projectAdminTab = $state<ProjectAdminTabId>('lifecycle');
  let projectAdminTabNonce = $state(0);
  let pictureManagerPlot = $state('');
  let plotLabelNumber = $state('');
  let diagnosticsDraft = $state.raw<DiagnosticsDraftContext | null>(null);
  let standaloneMetadataEditor = $state<
    { hasUnsavedChanges?: () => boolean; getCloseState: () => EditorCloseState; undo: () => void } | undefined
  >(undefined);
  let localEditorBusy = $state(false);
  let secondaryPanelBusy = $state(false);
  let siviModalBusy = $state(false);
  let fs882ModuleLoaded = $state(false);
  let plotFindOpen = $state(false);

  const catalog = createShellPlotCatalog(bridge, {
    isCommandPaletteOpen: () => commandPaletteOpen,
    clearDiagnosticsDraft: () => {
      diagnosticsDraft = null;
    },
  });

  const profileIndex = $derived.by(() => {
    const snap = bridge.read();
    return snap.profileNavigation?.plots.findIndex((plot) => plot.plotNumber === snap.editorPlotNumber) ?? -1;
  });
  const buildMode = $derived(startupInfo?.buildMode ?? '');
  const appVersion = $derived(startupInfo?.appVersion ?? '');
  const shortBuildCommit = $derived.by(() => {
    const raw = (startupInfo?.gitCommit ?? '').trim();
    return /^[0-9a-f]{8,40}$/i.test(raw) ? raw.slice(0, 7) : raw;
  });
  const releaseChannel = $derived(startupInfo?.releaseChannel ?? 'stable');
  const currentContextPlotNumber = $derived.by(() => {
    const snap = bridge.read();
    return (
      (snap.view === 'fs882' ? snap.editorPlotNumber : snap.selected?.plotNumber) ?? snap.selected?.plotNumber ?? ''
    );
  });
  const currentContextPlotIndex = $derived(
    currentContextPlotNumber
      ? catalog.allAvailablePlots.findIndex((p) => p.plotNumber === currentContextPlotNumber)
      : -1
  );
  const canStepPrevPlot = $derived(
    catalog.allAvailablePlots.length > 0 && !bridge.read().operationBusy && currentContextPlotIndex > 0
  );
  const canStepNextPlot = $derived(
    catalog.allAvailablePlots.length > 0 &&
      !bridge.read().operationBusy &&
      (currentContextPlotIndex === -1
        ? catalog.allAvailablePlots.length > 0
        : currentContextPlotIndex < catalog.allAvailablePlots.length - 1)
  );
  const sessionStatusKind = $derived.by<'busy' | 'dirty' | 'ready'>(() => {
    const snap = bridge.read();
    if (snap.busy || snap.editorBusy || snap.companionPanelBusy || snap.transitionWorking) return 'busy';
    if ((snap.closeState?.unsaved ?? false) || snap.workbenchDirty) return 'dirty';
    return 'ready';
  });
  const sessionStatusLabel = $derived(
    sessionStatusKind === 'busy' ? 'Busy' : sessionStatusKind === 'dirty' ? 'Unsaved Draft' : 'Ready'
  );
  const metadataAvailable = $derived.by(() => {
    const snap = bridge.read();
    if (!snap.state?.contextId) return false;
    if (snap.view !== 'fs882') return true;
    return Boolean(
      snap.editor?.canOpenProjectMetadata() || (!snap.editorPlotNumber && snap.editorEntryForm === 'fs882-twopage')
    );
  });
  const newSiviAvailable = $derived.by(() => {
    const snap = bridge.read();
    return Boolean(
      snap.state?.contextId && !snap.busy && !snap.editorBusy && !snap.companionPanelBusy && !snap.transitionWorking
    );
  });
  const commandCatalogInput = $derived({
    ...buildShellCommandCatalogInput({
      allAvailablePlots: catalog.allAvailablePlots,
      state: bridge.read().state,
      selectedPlotNumber: currentContextPlotNumber || null,
      metadataAvailable,
      newSiviAvailable: IS_WEB_READONLY ? false : newSiviAvailable,
    }),
    webReadOnly: IS_WEB_READONLY,
    picturesAvailable: !IS_WEB_READONLY || webMetaPicturesAvailable,
  });

  $effect(() =>
    notifications.subscribe((next) => {
      notifSnapshot = next;
    })
  );

  $effect(() => {
    if (!IS_WEB_READONLY) return;
    return webMeta.subscribe((next) => {
      webMetaPicturesAvailable = next?.picturesAvailable ?? true;
    });
  });

  let previousShellView: string | null = null;
  $effect(() => {
    const currentView = bridge.read().view;
    if (currentView === 'geospatial-map' && previousShellView !== 'geospatial-map') {
      contextExpanded = false;
    }
    previousShellView = currentView;
  });

  async function resolveNavigation(proposal: ProjectPlotProfileFilterRequest, contextId: string) {
    const response = await bridge.plotReads.track(
      ContextService.ResolveProjectPlotProfileNavigation(contextId, proposal)
    );
    if (bridge.read().state?.contextId !== contextId) {
      throw new Error('Project/SU context changed; navigation was not published.');
    }
    return validateProfileNavigation(response, proposal, contextId);
  }

  async function applyProfileNavigation(proposal: ProjectPlotProfileFilterRequest, origin: string) {
    await bridge.requestTransition(async (contextId) => {
      if (contextId !== origin) throw new Error('Profile proposal belongs to an old context.');
      bridge.patch({ busy: true });
      try {
        await tick();
        const next = await resolveNavigation(proposal, contextId);
        const nextPage = profileNavigationPage(next, contextId, 0, bridge.read().pageSize);
        bridge.bumpPlotRequest();
        bridge.plotReads.cancelAll();
        bridge.patch({
          profileNavigation: next,
          page: nextPage,
          offset: 0,
          selected: null,
          editorPlotNumber: undefined,
          hasEditorPlotNumber: true,
          view: 'plots',
          error: '',
        });
      } finally {
        bridge.patch({ busy: false });
      }
    });
  }

  async function clearProfileNavigation() {
    await bridge.requestTransition(async (contextId) => {
      bridge.patch({ busy: true });
      try {
        await tick();
        const next = await bridge.plotReads.track(ContextService.ListPlots(0, bridge.read().pageSize));
        const state = await bridge.stateReads.track(ContextService.GetState());
        if (state.contextId !== contextId || bridge.read().state?.contextId !== contextId) {
          throw new Error('Context changed before clearing navigation.');
        }
        bridge.bumpPlotRequest();
        bridge.plotReads.cancelAll();
        bridge.patch({
          profileNavigation: null,
          page: next,
          offset: 0,
          selected: null,
          editorPlotNumber: undefined,
          hasEditorPlotNumber: true,
          view: 'plots',
          error: '',
        });
      } finally {
        bridge.patch({ busy: false });
      }
    });
  }

  async function navigateProfilePlot(delta: number) {
    const source = bridge.read().profileNavigation;
    const target = source?.plots[profileIndex + delta]?.plotNumber;
    if (!source || !target) {
      bridge.patch({ error: 'Select an available plot in the reviewed navigation recordset.' });
      return;
    }
    await bridge.requestTransition(async (contextId) => {
      if (contextId !== source.contextId) throw new Error('Profile navigation belongs to an old context.');
      bridge.patch({ busy: true });
      try {
        await tick();
        const next = await resolveNavigation(source.proposal, contextId);
        if (!next.plots.some((plot) => plot.plotNumber === target)) {
          throw new Error('Reviewed navigation target is no longer available.');
        }
        if (!peekPlotBundle(contextId, target)) diagnosticsDraft = null;
        bridge.patch({
          profileNavigation: next,
          editorPlotNumber: target,
          hasEditorPlotNumber: true,
          view: 'fs882',
          error: '',
        });
      } finally {
        bridge.patch({ busy: false });
      }
    });
  }

  async function openFoundPlot(params: {
    plotFindResult: Awaited<ReturnType<typeof ContextService.LookupScopedPlot>> | null;
    setPlotFindError: (msg: string) => void;
    clearPlotFind: () => void;
  }) {
    const { plotFindResult, setPlotFindError, clearPlotFind } = params;
    const snap = bridge.read();
    if (!plotFindResult || plotFindResult.contextId !== snap.state?.contextId) {
      setPlotFindError('Find an available plot in the current scope before opening it.');
      return;
    }
    const proposal = $state.snapshot(plotFindResult);
    if (proposal.plot.plotNumber === snap.editorPlotNumber) {
      setPlotFindError('Found plot is already open; no draft or navigation change.');
      return;
    }
    await bridge.requestTransition(async (contextId) => {
      if (contextId !== proposal.contextId) throw new Error('Found plot belongs to an old context; find again.');
      bridge.patch({ busy: true });
      setPlotFindError('');
      try {
        await tick();
        const current = await lookupScopedPlotOp({
          number: proposal.plot.plotNumber,
          contextId,
          profileNavigation: bridge.read().profileNavigation,
          plotReads: bridge.plotReads,
          stateReads: bridge.stateReads,
          getCurrentContextId: () => bridge.read().state?.contextId,
        });
        if (JSON.stringify(current) !== JSON.stringify(proposal)) {
          throw new Error('Found plot summary changed since review; find again before opening.');
        }
        if (!peekPlotBundle(contextId, current.plot.plotNumber)) diagnosticsDraft = null;
        clearPlotFind();
        bridge.patch({
          editorPlotNumber: current.plot.plotNumber,
          hasEditorPlotNumber: true,
          view: 'fs882',
          selected: null,
          error: '',
        });
      } catch (cause) {
        setPlotFindError(`Could not open found plot: ${formatError(cause)}`);
        throw cause;
      } finally {
        bridge.patch({ busy: false });
      }
    });
  }

  function toggleContextSidebar() {
    contextExpanded = !contextExpanded;
    persistContextExpandedPreference(contextExpanded);
  }

  function openContextualHelp(topicOverride?: string, tabOverride: HelpDrawerTab = 'inspector') {
    const activeEl = typeof document !== 'undefined' ? document.activeElement : null;
    const snap = bridge.read();
    helpDrawerTopicId = topicOverride ?? resolveContextualHelpTarget(activeEl, snap.view, snap.editorEntryForm);
    helpDrawerTab = tabOverride;
    helpDrawerOpen = true;
  }

  function handleHelpMenuAction(action: HelpMenuAction) {
    if (action === 'guide') openContextualHelp(undefined, 'inspector');
    else if (action === 'tours') {
      tourInitialId = null;
      tourOpen = true;
    } else if (action === 'shortcuts') shortcutsModalOpen = true;
    else if (action === 'whats-new') whatsNewModalOpen = true;
    else if (action === 'reset-sample') {
      if (!IS_WEB_READONLY) resetSampleConfirmOpen = true;
    } else if (action === 'about') aboutModalOpen = true;
  }

  async function acknowledgeUnreadWhatsNew() {
    if (!whatsNewStatus?.latestVersion) return;
    try {
      whatsNewStatus = await defaultHelpPort.acknowledgeWhatsNew(whatsNewStatus.latestVersion);
    } catch (cause) {
      bridge.patch({ error: `Could not acknowledge What's New: ${formatError(cause)}` });
    }
  }

  async function confirmResetWorkspaceToSample() {
    await runConfirmResetWorkspaceToSample(bridge, (v) => {
      resetSampleConfirmOpen = v;
    });
  }

  function stepContextPlot(delta: -1 | 1) {
    const targetIdx = currentContextPlotIndex === -1 ? (delta > 0 ? 0 : -1) : currentContextPlotIndex + delta;
    const target = catalog.allAvailablePlots[targetIdx];
    if (!target) return;
    if (bridge.read().view === 'fs882') {
      void bridge.requestTransition(async () => {
        bridge.patch({ selected: target, editorPlotNumber: target.plotNumber, hasEditorPlotNumber: true, error: '' });
      });
      return;
    }
    bridge.patch({ selected: target });
  }

  function handleCommandPaletteSelect(action: CommandPaletteAction) {
    dispatchShellCommandPaletteAction({
      action,
      bridge,
      allAvailablePlots: catalog.allAvailablePlots,
      newSiviAvailable,
      openNewSiviModal: () => {
        newSiviModalOpen = true;
      },
      openAuthSignInModal: () => {
        authSignInOpen = true;
      },
      openContextualHelp,
      handleHelpMenuAction,
    });
  }

  function installViewportAndWhatsNew(): () => void {
    return installShellViewportAndWhatsNew({
      getIsNarrowViewport: () => isNarrowViewport,
      setIsNarrowViewport: (v) => {
        isNarrowViewport = v;
      },
      setContextExpanded: (v) => {
        contextExpanded = v;
      },
      setWhatsNewStatus: (st) => {
        whatsNewStatus = st;
      },
    });
  }

  function hasBlockingModalOpen(): boolean {
    return (
      commandPaletteOpen ||
      notificationDrawerOpen ||
      shortcutsModalOpen ||
      whatsNewModalOpen ||
      aboutModalOpen ||
      tourOpen ||
      resetSampleConfirmOpen ||
      authSignInOpen ||
      userSetupOpen
    );
  }

  return {
    get helpDrawerOpen() {
      return helpDrawerOpen;
    },
    set helpDrawerOpen(v: boolean) {
      helpDrawerOpen = v;
    },
    get helpDrawerTopicId() {
      return helpDrawerTopicId;
    },
    get helpDrawerTab() {
      return helpDrawerTab;
    },
    get tourOpen() {
      return tourOpen;
    },
    set tourOpen(v: boolean) {
      tourOpen = v;
    },
    get tourInitialId() {
      return tourInitialId;
    },
    set tourInitialId(v: string | null) {
      tourInitialId = v;
    },
    get shortcutsModalOpen() {
      return shortcutsModalOpen;
    },
    set shortcutsModalOpen(v: boolean) {
      shortcutsModalOpen = v;
    },
    get whatsNewModalOpen() {
      return whatsNewModalOpen;
    },
    set whatsNewModalOpen(v: boolean) {
      whatsNewModalOpen = v;
    },
    get aboutModalOpen() {
      return aboutModalOpen;
    },
    set aboutModalOpen(v: boolean) {
      aboutModalOpen = v;
    },
    get authSignInOpen() {
      return authSignInOpen;
    },
    set authSignInOpen(v: boolean) {
      authSignInOpen = v;
    },
    get userSetupOpen() {
      return userSetupOpen;
    },
    set userSetupOpen(v: boolean) {
      userSetupOpen = v;
    },
    get resetSampleConfirmOpen() {
      return resetSampleConfirmOpen;
    },
    set resetSampleConfirmOpen(v: boolean) {
      resetSampleConfirmOpen = v;
    },
    get whatsNewStatus() {
      return whatsNewStatus;
    },
    set whatsNewStatus(v: WhatsNewStatus | null) {
      whatsNewStatus = v;
    },
    get whatsNewPromptDismissed() {
      return whatsNewPromptDismissed;
    },
    set whatsNewPromptDismissed(v: boolean) {
      whatsNewPromptDismissed = v;
    },
    get contextExpanded() {
      return contextExpanded;
    },
    set contextExpanded(v: boolean) {
      contextExpanded = v;
    },
    get isNarrowViewport() {
      return isNarrowViewport;
    },
    get commandPaletteOpen() {
      return commandPaletteOpen;
    },
    set commandPaletteOpen(v: boolean) {
      commandPaletteOpen = v;
    },
    get notificationDrawerOpen() {
      return notificationDrawerOpen;
    },
    set notificationDrawerOpen(v: boolean) {
      notificationDrawerOpen = v;
    },
    get newSiviModalOpen() {
      return newSiviModalOpen;
    },
    set newSiviModalOpen(v: boolean) {
      newSiviModalOpen = v;
    },
    get notifSnapshot() {
      return notifSnapshot;
    },
    get startupInfo() {
      return startupInfo;
    },
    set startupInfo(v: StartupState | null) {
      startupInfo = v;
    },
    get projectAdminTab() {
      return projectAdminTab;
    },
    set projectAdminTab(v: ProjectAdminTabId) {
      projectAdminTab = v;
    },
    get projectAdminTabNonce() {
      return projectAdminTabNonce;
    },
    set projectAdminTabNonce(v: number) {
      projectAdminTabNonce = v;
    },
    get pictureManagerPlot() {
      return pictureManagerPlot;
    },
    set pictureManagerPlot(v: string) {
      pictureManagerPlot = v;
    },
    get plotLabelNumber() {
      return plotLabelNumber;
    },
    set plotLabelNumber(v: string) {
      plotLabelNumber = v;
    },
    get diagnosticsDraft() {
      return diagnosticsDraft;
    },
    set diagnosticsDraft(v: DiagnosticsDraftContext | null) {
      diagnosticsDraft = v;
    },
    get standaloneMetadataEditor() {
      return standaloneMetadataEditor;
    },
    set standaloneMetadataEditor(v) {
      standaloneMetadataEditor = v;
    },
    get localEditorBusy() {
      return localEditorBusy;
    },
    set localEditorBusy(v: boolean) {
      localEditorBusy = v;
    },
    get secondaryPanelBusy() {
      return secondaryPanelBusy;
    },
    set secondaryPanelBusy(v: boolean) {
      secondaryPanelBusy = v;
    },
    get siviModalBusy() {
      return siviModalBusy;
    },
    set siviModalBusy(v: boolean) {
      siviModalBusy = v;
    },
    get fs882ModuleLoaded() {
      return fs882ModuleLoaded;
    },
    set fs882ModuleLoaded(v: boolean) {
      fs882ModuleLoaded = v;
    },
    get plotFindOpen() {
      return plotFindOpen;
    },
    set plotFindOpen(v: boolean) {
      plotFindOpen = v;
    },
    get allAvailablePlots() {
      return catalog.allAvailablePlots;
    },
    get canUndoSelectedPlot() {
      return catalog.canUndoSelectedPlot;
    },
    get canUndoEditorPlot() {
      return catalog.canUndoEditorPlot;
    },
    get profileIndex() {
      return profileIndex;
    },
    get buildMode() {
      return buildMode;
    },
    get appVersion() {
      return appVersion;
    },
    get shortBuildCommit() {
      return shortBuildCommit;
    },
    get releaseChannel() {
      return releaseChannel;
    },
    get currentContextPlotNumber() {
      return currentContextPlotNumber;
    },
    get currentContextPlotIndex() {
      return currentContextPlotIndex;
    },
    get canStepPrevPlot() {
      return canStepPrevPlot;
    },
    get canStepNextPlot() {
      return canStepNextPlot;
    },
    get sessionStatusKind() {
      return sessionStatusKind;
    },
    get sessionStatusLabel() {
      return sessionStatusLabel;
    },
    get metadataAvailable() {
      return metadataAvailable;
    },
    get newSiviAvailable() {
      return newSiviAvailable;
    },
    get commandCatalogInput() {
      return commandCatalogInput;
    },
    cancelCatalogReads: catalog.cancelCatalogReads,
    clearCatalogCaches: catalog.clearCatalogCaches,
    refreshCatalogAfterWrite: catalog.refreshCatalogAfterWrite,
    resolveNavigation,
    applyProfileNavigation,
    clearProfileNavigation,
    navigateProfilePlot,
    openFoundPlot,
    toggleContextSidebar,
    openContextualHelp,
    handleHelpMenuAction,
    acknowledgeUnreadWhatsNew,
    confirmResetWorkspaceToSample,
    copyPlotToNewNumber: catalog.copyPlotToNewNumber,
    removePlotFromProject: catalog.removePlotFromProject,
    stepContextPlot,
    handleCommandPaletteSelect,
    installViewportAndWhatsNew,
    hasBlockingModalOpen,
  };
}

export type ShellUiController = ReturnType<typeof createShellUiController>;
