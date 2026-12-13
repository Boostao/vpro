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
  type AboutInfo,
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
import type {
  NavHistoryEntry,
  ProjectAdminTabId,
  ShellControllerBridge,
  ShellReactiveSnapshot,
  ShellStatePatch,
} from './shellUiTypes';

export type ShellHelpAction = HelpMenuAction | 'settings' | 'feedback';

export type { NavHistoryEntry, ShellControllerBridge, ShellReactiveSnapshot, ShellStatePatch };

const MAX_NAV_HISTORY = 50;

const SHELL_VIEW_LABELS: Readonly<Record<string, string>> = {
  home: 'Workspace Home',
  plots: 'Plots',
  fs882: 'FS882 Classic Form',
  datasheet: 'Universal Datasheet Grid',
  'classification-explorer': 'SU / Hierarchy',
  'plot-profiling': 'Plot Profiling',
  hierarchy: 'Hierarchy Table',
  'geospatial-map': 'Map',
  'diagnostic-synthesis': 'BEC Diagnostic Synthesis',
  'r-sidecar': 'R Climate & Clustering',
  'quarto-unit-report': 'Quarto Unit Report',
  'project-admin': 'Project Management',
  'lump-editor': 'Combine Species',
  'interchange-hub': 'Interchange Hub',
  'summary-vegetation': 'Summary Vegetation',
  'long-vegetation': 'Long Vegetation',
  'lifeform-summary': 'Lifeform & Species Attributes',
  'long-environment': 'Long Environment',
  'summary-environment': 'Summary Environment',
  'subzone-matrix': 'Subzone Matrix',
  'sus-with-plots': 'Table of SUs with Plots',
  'table-csv': 'Project Table CSV Archive',
  'user-log': 'User Log',
  'plot-locations': 'Plot Locations',
  'google-earth-review': 'Google Earth KML',
  'picture-manager': 'Plot Pictures',
  'plot-label-preview': 'Plot Label PDF',
};

export function describeNavHistoryEntry(entry: NavHistoryEntry | undefined): string {
  if (!entry) return '';
  if (entry.view === 'fs882') {
    const base =
      entry.editorEntryForm === 'sivi'
        ? 'SIVI'
        : entry.editorEntryForm === 'fs882-twopage'
          ? 'FS882 (2-Page)'
          : 'FS882';
    return entry.editorPlotNumber ? `${base} (Plot ${entry.editorPlotNumber})` : base;
  }
  return SHELL_VIEW_LABELS[entry.view] ?? entry.view;
}

function sameNavHistoryEntry(a: NavHistoryEntry | undefined, b: NavHistoryEntry | undefined): boolean {
  if (!a || !b) return false;
  return (
    a.view === b.view &&
    (a.editorEntryForm ?? '') === (b.editorEntryForm ?? '') &&
    (a.editorPlotNumber ?? '') === (b.editorPlotNumber ?? '') &&
    (a.projectAdminTab ?? '') === (b.projectAdminTab ?? '')
  );
}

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
  let helpDrawerGuideId = $state<string | null>(null);
  let helpDrawerSectionId = $state<string | null>(null);
  let tourOpen = $state(false);
  let tourInitialId = $state<string | null>(null);
  let tourInitialStepIndex = $state(0);
  let shortcutsModalOpen = $state(false);
  let whatsNewModalOpen = $state(false);
  let aboutModalOpen = $state(false);
  let authSignInOpen = $state(false);
  let userSetupOpen = $state(false);
  let userSettingsOpen = $state(false);
  let feedbackModalOpen = $state(false);
  let resetSampleConfirmOpen = $state(false);
  let whatsNewStatus = $state.raw<WhatsNewStatus | null>(null);
  let aboutInfo = $state.raw<AboutInfo | null>(null);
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
  let mapFocusPlotNumber = $state<string | null>(null);
  let backStack = $state.raw<NavHistoryEntry[]>([]);
  let forwardStack = $state.raw<NavHistoryEntry[]>([]);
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
  const canGoBack = $derived(backStack.length > 0);
  const canGoForward = $derived(forwardStack.length > 0);
  const backTargetLabel = $derived(describeNavHistoryEntry(backStack[backStack.length - 1]));
  const forwardTargetLabel = $derived(describeNavHistoryEntry(forwardStack[forwardStack.length - 1]));
  const metadataAvailable = $derived(Boolean(bridge.read().state?.contextId));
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
  let contextExpandedBeforeMap: boolean | null = null;
  $effect(() => {
    const currentView = bridge.read().view;
    if (currentView === 'geospatial-map' && previousShellView !== 'geospatial-map') {
      contextExpandedBeforeMap = contextExpanded;
      contextExpanded = false;
    } else if (
      previousShellView === 'geospatial-map' &&
      currentView !== 'geospatial-map' &&
      contextExpandedBeforeMap !== null
    ) {
      if (!isNarrowViewport && contextExpandedBeforeMap) {
        contextExpanded = true;
      }
      contextExpandedBeforeMap = null;
    }
    previousShellView = currentView;
  });

  function captureCurrentNavEntry(): NavHistoryEntry {
    const snap = bridge.read();
    return {
      view: snap.view,
      ...(snap.view === 'fs882'
        ? { editorEntryForm: snap.editorEntryForm, editorPlotNumber: snap.editorPlotNumber }
        : {}),
      ...(snap.view === 'geospatial-map' ? { mapFocusPlotNumber } : {}),
      ...(snap.view === 'project-admin' ? { projectAdminTab } : {}),
    };
  }

  function recordNavHistory(fromEntry?: NavHistoryEntry) {
    const entry = fromEntry ?? captureCurrentNavEntry();
    const top = backStack[backStack.length - 1];
    if (!sameNavHistoryEntry(top, entry)) {
      const next = [...backStack, entry];
      backStack = next.length > MAX_NAV_HISTORY ? next.slice(next.length - MAX_NAV_HISTORY) : next;
    }
    if (forwardStack.length > 0) forwardStack = [];
  }

  function clearNavHistory() {
    backStack = [];
    forwardStack = [];
    mapFocusPlotNumber = null;
  }

  function applyNavEntry(entry: NavHistoryEntry) {
    const snap = bridge.read();
    const patch: ShellStatePatch = {
      view: entry.view,
      standaloneMetadataPlot: '',
      explicitNewPlot: false,
      error: '',
    };
    if (entry.view === 'fs882') {
      diagnosticsDraft = null;
      const targetPlot =
        entry.editorPlotNumber ??
        snap.selected?.plotNumber ??
        catalog.allAvailablePlots[0]?.plotNumber ??
        snap.page?.plots?.[0]?.plotNumber;
      patch.editorPlotNumber = targetPlot;
      patch.hasEditorPlotNumber = true;
      patch.editorEntryForm = entry.editorEntryForm ?? 'fs882';
      if (targetPlot) {
        const found =
          catalog.allAvailablePlots.find((p) => p.plotNumber === targetPlot) ??
          snap.page?.plots?.find((p) => p.plotNumber === targetPlot);
        if (found) patch.selected = found;
      }
    } else if (entry.view === 'geospatial-map') {
      mapFocusPlotNumber = entry.mapFocusPlotNumber ?? null;
    } else if (entry.view === 'project-admin' && entry.projectAdminTab) {
      projectAdminTab = entry.projectAdminTab;
      projectAdminTabNonce++;
    }
    bridge.patch(patch);
  }

  async function goBack() {
    if (backStack.length === 0) return;
    await bridge.requestTransition(async () => {
      if (backStack.length === 0) return;
      const target = backStack[backStack.length - 1];
      const current = captureCurrentNavEntry();
      backStack = backStack.slice(0, -1);
      const nextForward = [...forwardStack, current];
      forwardStack =
        nextForward.length > MAX_NAV_HISTORY ? nextForward.slice(nextForward.length - MAX_NAV_HISTORY) : nextForward;
      applyNavEntry(target);
    });
  }

  async function goForward() {
    if (forwardStack.length === 0) return;
    await bridge.requestTransition(async () => {
      if (forwardStack.length === 0) return;
      const target = forwardStack[forwardStack.length - 1];
      const current = captureCurrentNavEntry();
      forwardStack = forwardStack.slice(0, -1);
      const nextBack = [...backStack, current];
      backStack = nextBack.length > MAX_NAV_HISTORY ? nextBack.slice(nextBack.length - MAX_NAV_HISTORY) : nextBack;
      applyNavEntry(target);
    });
  }

  async function openPlotOnMap(plotNumber: string) {
    const trimmed = plotNumber.trim();
    await bridge.requestTransition(async () => {
      const current = captureCurrentNavEntry();
      if (current.view !== 'geospatial-map' || current.mapFocusPlotNumber !== (trimmed || null)) {
        recordNavHistory(current);
      }
      mapFocusPlotNumber = trimmed || null;
      bridge.patch({
        view: 'geospatial-map',
        standaloneMetadataPlot: '',
        error: '',
      });
    });
  }

  async function openPlotInFS882(plotNumber: string, entryForm: 'fs882' | 'sivi' | 'fs882-twopage' = 'fs882') {
    await bridge.requestTransition(async () => {
      const current = captureCurrentNavEntry();
      if (
        current.view !== 'fs882' ||
        current.editorPlotNumber !== plotNumber ||
        current.editorEntryForm !== entryForm
      ) {
        recordNavHistory(current);
      }
      const found =
        catalog.allAvailablePlots.find((p) => p.plotNumber === plotNumber) ??
        bridge.read().page?.plots?.find((p) => p.plotNumber === plotNumber) ??
        null;
      diagnosticsDraft = null;
      bridge.patch({
        view: 'fs882',
        editorPlotNumber: plotNumber,
        hasEditorPlotNumber: true,
        editorEntryForm: entryForm,
        explicitNewPlot: false,
        standaloneMetadataPlot: '',
        ...(found ? { selected: found } : {}),
        error: '',
      });
    });
  }

  async function ensureAboutInfoLoaded() {
    if (aboutInfo || typeof defaultHelpPort?.getAboutInfo !== 'function') return;
    try {
      aboutInfo = await defaultHelpPort.getAboutInfo();
    } catch {
      // Non-fatal; FeedbackModal gracefully uses StartupState fallback stamps.
    }
  }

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
    contextExpandedBeforeMap = null;
    contextExpanded = !contextExpanded;
    persistContextExpandedPreference(contextExpanded);
  }

  function openContextualHelp(
    topicOverride?: string,
    tabOverride: HelpDrawerTab = 'inspector',
    guideIdOverride?: string | null,
    sectionIdOverride?: string | null
  ) {
    const activeEl = typeof document !== 'undefined' ? document.activeElement : null;
    const snap = bridge.read();
    helpDrawerTopicId = topicOverride ?? resolveContextualHelpTarget(activeEl, snap.view, snap.editorEntryForm);
    helpDrawerTab = guideIdOverride ? 'guides' : tabOverride;
    helpDrawerGuideId = guideIdOverride ?? null;
    helpDrawerSectionId = sectionIdOverride ?? null;
    helpDrawerOpen = true;
  }

  function openFeedbackModal() {
    feedbackModalOpen = true;
    void ensureAboutInfoLoaded();
  }

  function handleHelpMenuAction(action: ShellHelpAction) {
    if (action === 'guide') openContextualHelp(undefined, 'inspector');
    else if (action === 'tours') {
      tourInitialId = null;
      tourInitialStepIndex = 0;
      tourOpen = true;
    } else if (action === 'shortcuts') shortcutsModalOpen = true;
    else if (action === 'whats-new') whatsNewModalOpen = true;
    else if (action === 'settings') {
      if (!IS_WEB_READONLY) userSettingsOpen = true;
    } else if (action === 'feedback') {
      openFeedbackModal();
    } else if (action === 'reset-sample') {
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
      openUserSettingsModal: () => {
        if (!IS_WEB_READONLY) userSettingsOpen = true;
      },
      openFeedbackModal,
      recordNavHistory,
      openContextualHelp,
      handleHelpMenuAction,
    });
  }

  function installViewportAndWhatsNew(): () => void {
    void ensureAboutInfoLoaded();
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
      userSetupOpen ||
      userSettingsOpen ||
      feedbackModalOpen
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
    get helpDrawerGuideId() {
      return helpDrawerGuideId;
    },
    set helpDrawerGuideId(v: string | null) {
      helpDrawerGuideId = v;
    },
    get helpDrawerSectionId() {
      return helpDrawerSectionId;
    },
    set helpDrawerSectionId(v: string | null) {
      helpDrawerSectionId = v;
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
    get tourInitialStepIndex() {
      return tourInitialStepIndex;
    },
    set tourInitialStepIndex(v: number) {
      tourInitialStepIndex = v;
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
    get userSettingsOpen() {
      return userSettingsOpen;
    },
    set userSettingsOpen(v: boolean) {
      userSettingsOpen = v;
    },
    get feedbackModalOpen() {
      return feedbackModalOpen;
    },
    set feedbackModalOpen(v: boolean) {
      feedbackModalOpen = v;
      if (v) void ensureAboutInfoLoaded();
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
    get aboutInfo() {
      return aboutInfo;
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
    get mapFocusPlotNumber() {
      return mapFocusPlotNumber;
    },
    set mapFocusPlotNumber(v: string | null) {
      mapFocusPlotNumber = v;
    },
    get canGoBack() {
      return canGoBack;
    },
    get canGoForward() {
      return canGoForward;
    },
    get backTargetLabel() {
      return backTargetLabel;
    },
    get forwardTargetLabel() {
      return forwardTargetLabel;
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
    openFeedbackModal,
    handleHelpMenuAction,
    acknowledgeUnreadWhatsNew,
    confirmResetWorkspaceToSample,
    copyPlotToNewNumber: catalog.copyPlotToNewNumber,
    removePlotFromProject: catalog.removePlotFromProject,
    recordNavHistory,
    clearNavHistory,
    goBack,
    goForward,
    openPlotOnMap,
    openPlotInFS882,
    handleCommandPaletteSelect,
    installViewportAndWhatsNew,
    hasBlockingModalOpen,
  };
}

export type ShellUiController = ReturnType<typeof createShellUiController>;
