<script lang="ts">
  import { onDestroy, onMount, untrack, type Component } from 'svelte';
  import { FileSpreadsheet } from '@lucide/svelte';
  import {
    ContextService,
    SpatialService,
    type PMTilesManifest,
    type ProjectState,
  } from '../../bindings/github.com/boostao/vpro/app';
  import { formatError } from '../shared/readRequests';
  import { projectState, webMeta } from '../shared/state';
  import type { AuthSessionSummary } from '../shell/AuthSignInModal.svelte';
  import type { DrawControllerState, DrawToolMode } from '../spatial/draw/drawKit';
  import { getDefaultWebAuthClient, type WebAuthClient } from './webAuthClient';
  import WebDownloadCard from './WebDownloadCard.svelte';
  import WebExplorerTopBar from './WebExplorerTopBar.svelte';
  import WebExplorerUsersDrawer from './WebExplorerUsersDrawer.svelte';
  import WebFilterSidebar from './WebFilterSidebar.svelte';
  import WebMapCanvas from './WebMapCanvas.svelte';
  import WebPlotCardDrawer from './WebPlotCardDrawer.svelte';
  import {
    buildFilterRequestFromState,
    createEmptyBECMasterFilterState,
    filterBECMasterPlots,
    hasActiveFilterSelections,
    parseBoundingBoxFromState,
    parseExplorerUrlState,
    syncExplorerUrlState,
    type BECMasterBoundingBox,
    type BECMasterFilterOptions,
    type BECMasterFilterState,
    type BECMasterLonLat,
    type BECMasterMapPoint,
    type WebExplorerTabId,
  } from './webBECMasterFilter';
  import {
    applyDrawStateToWebFilter,
    buildWebContextSelection,
    formatWebAuthRoleShortLabel,
    isWebCustodianSession,
    loadWebDatasetFilterSnapshot,
    resolveInitialUrlContextSwitch,
  } from './webExplorerOps';
  import { DEFAULT_EXTERNAL_LINKS, loadWebMeta, resolveWebPMTilesBaseUrl, type WebMetaResponse } from './webMeta';

  type ReportSubTab = keyof typeof STANDARD_REPORTS | 'quarto-unit';
  type AnalysisSubTab = 'synthesis' | 'r-analytics';
  interface StandardReportProps {
    contextId: string;
    project: string;
    projectPath: string;
    su: string;
    suPath: string;
    hierarchy: string;
    hierarchyPath: string;
    onBusyChange: (busy: boolean) => void;
    onOpenPlot?: (plotNumber: string) => void;
  }
  type StandardReportSpec = readonly [label: string, load: () => Promise<{ default: Component<StandardReportProps> }>];

  const STANDARD_REPORTS = {
    'summary-veg': ['Summary Vegetation Report', () => import('../reports/SummaryVegetationReport.svelte')],
    'long-veg': ['Long Vegetation Report', () => import('../reports/LongVegetationReport.svelte')],
    'lifeform-summary': ['Lifeform & Species Attributes', () => import('../reports/LifeformSummary.svelte')],
    'summary-env': ['Site Unit Summary', () => import('../reports/SiteUnitSummary.svelte')],
    'long-env': ['Long Environment Report', () => import('../reports/LongEnvironmentReport.svelte')],
    'subzone-matrix': ['Subzone Matrix Report', () => import('../reports/SubzoneMatrixReport.svelte')],
    'sus-with-plots': ['Table of SUs with Plots', () => import('../reports/SUsWithPlotsReport.svelte')],
  } satisfies Readonly<Record<string, StandardReportSpec>>;

  let {
    initialMeta = null,
    initialAuthSession = null,
    initialUsersDrawerOpen = false,
    authClient: injectedAuthClient,
  }: {
    initialMeta?: WebMetaResponse | null;
    initialAuthSession?: AuthSessionSummary | null;
    initialUsersDrawerOpen?: boolean;
    authClient?: WebAuthClient;
  } = $props();

  let activeTab = $state<WebExplorerTabId>('map');
  let reportTab = $state<ReportSubTab>('summary-veg');
  let analysisTab = $state<AnalysisSubTab>('synthesis');

  let ctxState = $state<ProjectState | null>(null);
  let meta = $state<WebMetaResponse | null>(untrack(() => initialMeta));
  let manifest = $state<PMTilesManifest | null>(null);

  let authSession = $state<AuthSessionSummary | null>(untrack(() => initialAuthSession));
  let authModalOpen = $state(false);
  let usersDrawerOpen = $state(untrack(() => initialUsersDrawerOpen));
  let feedbackModalOpen = $state(false);
  let explorerRootEl = $state<HTMLDivElement | undefined>(undefined);

  const resolvedAuthClient = $derived(injectedAuthClient ?? getDefaultWebAuthClient());
  const authEnabled = $derived(Boolean(meta?.authEnabled));
  const isAuthSignedIn = $derived(Boolean(authSession?.signedIn));
  const isAuthCustodian = $derived(isWebCustodianSession(authSession));
  const authDisplayName = $derived((authSession?.displayName || authSession?.email || 'Account').trim());
  const authRoleShortLabel = $derived(formatWebAuthRoleShortLabel(authSession?.role));

  let filterOptions = $state<BECMasterFilterOptions | null>(null);
  let filter = $state<BECMasterFilterState>(createEmptyBECMasterFilterState());
  let appliedFilter = $state<BECMasterFilterState>(createEmptyBECMasterFilterState());
  let sidebarCollapsed = $state(typeof window !== 'undefined' ? window.innerWidth < 1200 : false);
  let activeDrawMode = $state<DrawToolMode>('idle');
  let drawAreaKm2 = $state<number | null>(null);
  let drawMatchedCount = $state(0);
  let prevSelectionShapeCount = 0;

  let allPoints = $state.raw<BECMasterMapPoint[]>([]);
  let matchedPoints = $state.raw<BECMasterMapPoint[]>([]);
  let matchedPlotNumbers = $state.raw<string[]>([]);
  let totalPlots = $state(0);
  let matchedCount = $state(0);

  let activePlotNumber = $state<string | null>(null);
  let bootstrapping = $state(true);
  let switchingContext = $state(false);
  let loadingOptions = $state(false);
  let applyingFilter = $state(false);
  let pageError = $state('');

  let mapCanvasRef = $state<
    | {
        fitToPoints?: (pts?: readonly BECMasterMapPoint[]) => void;
        setDrawMode?: (mode: DrawToolMode) => void;
        loadRectangleBBox?: (bbox: BECMasterBoundingBox) => void;
        loadPolygons?: (rings: ReadonlyArray<ReadonlyArray<BECMasterLonLat>>) => void;
        clearDrawShapes?: () => void;
      }
    | undefined
  >(undefined);
  let initDone = false;
  let loadSeq = 0;
  let filterAbort: AbortController | null = null;
  let stopAuthListener: (() => void) | null = null;
  let authSeq = 0;

  async function refreshWebAuthSession() {
    if (!meta?.authEnabled) return;
    const seq = ++authSeq;
    try {
      const next = await resolvedAuthClient.GetAuthSession();
      if (seq !== authSeq) return;
      authSession = next;
      if (!isWebCustodianSession(next)) {
        usersDrawerOpen = false;
      }
    } catch {
      // Keep current cached summary if session refresh fails transiently.
    }
  }

  const noopBusy = (_busy: boolean) => {};

  const isFiltered = $derived(hasActiveFilterSelections(appliedFilter));
  const pmtilesBaseUrl = $derived(resolveWebPMTilesBaseUrl(meta));
  const externalLinks = $derived(meta?.externalLinks ?? [...DEFAULT_EXTERNAL_LINKS]);
  const rAvailable = $derived(meta?.rAvailable !== false);

  const snapshotId = $derived(meta?.snapshotId || 'BECMaster Snapshot');
  const snapshotDate = $derived(meta?.publishedAt ? meta.publishedAt.slice(0, 10) : '');
  const activeMetaDataset = $derived(
    meta?.datasets.find((d) => d.project === ctxState?.activeProject || d.id === ctxState?.activeProject) ??
      meta?.datasets[0] ??
      null
  );
  const snapshotTotalPlots = $derived(totalPlots || activeMetaDataset?.plotCount || meta?.totalPlotCount || 0);
  const redacted = $derived(Boolean(meta?.redacted));
  const redactionNotice = $derived(
    meta?.redactionNotice ||
      'Coordinates for plots with conservation-listed species are generalized to 10 km for rare-plant protection.'
  );

  const availableProjects = $derived(ctxState?.projects ?? []);
  const availableSUs = $derived(ctxState?.sus ?? []);
  const availableHierarchies = $derived(ctxState?.hierarchies ?? []);
  const showContextSelectors = $derived(
    availableProjects.length > 1 || availableSUs.length > 0 || availableHierarchies.length > 0
  );
  const activeReportPane = $derived<StandardReportSpec | null>(
    reportTab === 'quarto-unit' ? null : STANDARD_REPORTS[reportTab]
  );
  const activeReportProps = $derived<StandardReportProps>({
    contextId: ctxState?.contextId ?? '',
    project: ctxState?.activeProject ?? '',
    projectPath: ctxState?.projectPath ?? '',
    su: ctxState?.activeSU ?? 'None',
    suPath: ctxState?.suPath ?? '',
    hierarchy: ctxState?.activeHierarchy ?? 'None',
    hierarchyPath: ctxState?.hierarchyPath ?? '',
    onBusyChange: noopBusy,
    onOpenPlot: handleOpenPlot,
  });

  function syncUrlNow() {
    if (!initDone || typeof window === 'undefined') return;
    syncExplorerUrlState({
      tab: activeTab,
      dataset: ctxState?.activeProject || undefined,
      su: ctxState?.activeSU && ctxState.activeSU !== 'None' ? ctxState.activeSU : undefined,
      hierarchy:
        ctxState?.activeHierarchy && ctxState.activeHierarchy !== 'None' ? ctxState.activeHierarchy : undefined,
      plot: activePlotNumber || undefined,
      filter: appliedFilter,
    });
  }

  $effect(() => {
    void [
      activeTab,
      ctxState?.activeProject,
      ctxState?.activeSU,
      ctxState?.activeHierarchy,
      activePlotNumber,
      appliedFilter,
    ];
    syncUrlNow();
  });

  async function loadDatasetFilterData(ctxId: string, initialFilter: BECMasterFilterState, seq: number) {
    filterAbort?.abort();
    const controller = new AbortController();
    filterAbort = controller;

    loadingOptions = true;
    applyingFilter = true;
    pageError = '';
    try {
      const snap = await loadWebDatasetFilterSnapshot({
        ctxId,
        initialFilter: $state.snapshot(initialFilter),
        signal: controller.signal,
        getPMTilesManifest: () => SpatialService.GetPMTilesManifest(),
        isStillCurrent: () => seq === loadSeq,
      });
      if (!snap || seq !== loadSeq) return;
      filterOptions = snap.filterOptions;
      manifest = snap.manifest;
      allPoints = snap.allPoints;
      totalPlots = snap.totalPlots;
      matchedPoints = snap.matchedPoints;
      matchedPlotNumbers = snap.matchedPlotNumbers;
      matchedCount = snap.matchedCount;
      appliedFilter = snap.appliedFilter;
      if (hasActiveFilterSelections(snap.appliedFilter) && snap.matchedPoints.length > 0) {
        mapCanvasRef?.fitToPoints?.(snap.matchedPoints);
      }
    } catch (cause) {
      if (controller.signal.aborted || seq !== loadSeq) return;
      pageError = `Could not load BECMaster plots: ${formatError(cause)}`;
    } finally {
      if (seq === loadSeq) {
        loadingOptions = false;
        applyingFilter = false;
      }
    }
  }

  async function applyCurrentFilter() {
    const ctxId = ctxState?.contextId?.trim() ?? '';
    if (!ctxId) return;
    filterAbort?.abort();
    const controller = new AbortController();
    filterAbort = controller;

    applyingFilter = true;
    pageError = '';
    activeDrawMode = 'idle';
    mapCanvasRef?.setDrawMode?.('idle');
    const snapshotFilter = structuredClone($state.snapshot(filter));
    try {
      const req = buildFilterRequestFromState(snapshotFilter);
      const res = await filterBECMasterPlots(ctxId, req, { signal: controller.signal });
      if (controller.signal.aborted) return;
      totalPlots = res.totalPlots ?? totalPlots;
      matchedCount = res.matchedCount ?? res.plotNumbers?.length ?? 0;
      matchedPlotNumbers = res.plotNumbers ?? [];
      matchedPoints = res.points ?? [];
      appliedFilter = snapshotFilter;
      if (matchedPoints.length > 0) {
        mapCanvasRef?.fitToPoints?.(matchedPoints);
      }
    } catch (cause) {
      if (controller.signal.aborted) return;
      pageError = `Could not apply plot filter: ${formatError(cause)}`;
    } finally {
      if (!controller.signal.aborted) {
        applyingFilter = false;
      }
    }
  }

  function resetSpatialDrawUi() {
    activeDrawMode = 'idle';
    drawAreaKm2 = null;
    drawMatchedCount = 0;
    prevSelectionShapeCount = 0;
    mapCanvasRef?.setDrawMode?.('idle');
    mapCanvasRef?.clearDrawShapes?.();
  }

  async function clearAllFilters() {
    resetSpatialDrawUi();
    filter = createEmptyBECMasterFilterState();
    appliedFilter = createEmptyBECMasterFilterState();
    const ctxId = ctxState?.contextId?.trim() ?? '';
    if (!ctxId) return;
    await applyCurrentFilter();
  }

  function handleDrawStateChange(next: DrawControllerState, meta: { programmatic: boolean }) {
    activeDrawMode = next.mode;
    drawAreaKm2 = next.areaKm2;
    drawMatchedCount = next.matchedPlotCount;
    if (!meta.programmatic) {
      filter = applyDrawStateToWebFilter(filter, next, prevSelectionShapeCount);
    }
    prevSelectionShapeCount = next.selectionShapeCount;
  }

  function handleApplySpatialSelection(state: DrawControllerState) {
    filter = applyDrawStateToWebFilter(filter, state, prevSelectionShapeCount);
    prevSelectionShapeCount = state.selectionShapeCount;
    activeDrawMode = 'idle';
    mapCanvasRef?.setDrawMode?.('idle');
    void applyCurrentFilter();
  }

  function handleStartDrawTool(mode: DrawToolMode) {
    activeDrawMode = mode;
    mapCanvasRef?.setDrawMode?.(mode);
  }

  function handleClearSpatialShapes() {
    drawAreaKm2 = null;
    drawMatchedCount = 0;
    prevSelectionShapeCount = 0;
    mapCanvasRef?.clearDrawShapes?.();
  }

  function handleManualBBoxInputChange(nextBox: BECMasterBoundingBox | null) {
    if (nextBox) {
      mapCanvasRef?.loadRectangleBBox?.(nextBox);
      prevSelectionShapeCount = 1;
    } else {
      handleClearSpatialShapes();
    }
  }

  async function switchContextSelection(partial: { project?: string; su?: string; hierarchy?: string }) {
    if (!ctxState?.contextId || switchingContext) return;
    const selection = buildWebContextSelection(ctxState, partial);

    switchingContext = true;
    pageError = '';
    activePlotNumber = null;
    resetSpatialDrawUi();
    const seq = ++loadSeq;
    try {
      const nextState = await ContextService.SwitchContext(ctxState.contextId, selection);
      if (seq !== loadSeq) return;
      ctxState = nextState;
      projectState.set(nextState);
      filter = createEmptyBECMasterFilterState();
      appliedFilter = createEmptyBECMasterFilterState();
      if (nextState.contextId) {
        await loadDatasetFilterData(nextState.contextId, filter, seq);
      }
    } catch (cause) {
      if (seq !== loadSeq) return;
      pageError = `Could not switch dataset context: ${formatError(cause)}`;
    } finally {
      if (seq === loadSeq) {
        switchingContext = false;
      }
    }
  }

  function handleOpenPlot(plotNumber: string) {
    const cleaned = String(plotNumber ?? '').trim();
    if (!cleaned) return;
    activePlotNumber = cleaned;
  }

  const WEB_TAB_SHORTCUTS: Readonly<Record<string, WebExplorerTabId>> = {
    '1': 'map',
    '2': 'datasheet',
    '3': 'reports',
    '4': 'analysis',
  };

  function isEditableShortcutTarget(target: EventTarget | null): boolean {
    if (!target || typeof target !== 'object') return false;
    const el = target as { tagName?: string; isContentEditable?: boolean; closest?: (sel: string) => unknown };
    const tag = String(el.tagName ?? '').toUpperCase();
    return (
      tag === 'INPUT' ||
      tag === 'TEXTAREA' ||
      tag === 'SELECT' ||
      Boolean(el.isContentEditable) ||
      Boolean(el.closest?.('[contenteditable="true"]'))
    );
  }

  function focusVisibleExplorerSearch(): boolean {
    const scope = explorerRootEl ?? (typeof document !== 'undefined' ? document : null);
    if (!scope || typeof scope.querySelector !== 'function') return false;
    const prefix =
      activeTab === 'map'
        ? '[data-web-filter-sidebar]'
        : activeTab === 'datasheet'
          ? '[data-web-datasheet-view]'
          : '.web-main';
    for (const suffix of ['input[type="search"]', 'input[placeholder*="Search" i]', 'input']) {
      const el = scope.querySelector(`${prefix} ${suffix}`) as HTMLInputElement | null;
      if (el && !el.disabled && typeof el.focus === 'function') {
        el.focus();
        el.select?.();
        return true;
      }
    }
    return false;
  }

  function handleExplorerKeydown(event: KeyboardEvent) {
    if (event.defaultPrevented) return;
    if (event.key === 'Escape') {
      if (feedbackModalOpen) feedbackModalOpen = false;
      else if (authModalOpen) authModalOpen = false;
      else if (usersDrawerOpen) usersDrawerOpen = false;
      else if (activePlotNumber) activePlotNumber = null;
      else if (activeDrawMode !== 'idle') {
        activeDrawMode = 'idle';
        mapCanvasRef?.setDrawMode?.('idle');
      } else return;
      event.preventDefault();
      return;
    }
    if (feedbackModalOpen || authModalOpen) return;
    if (event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
      const digit = event.code?.startsWith('Digit') ? event.code.slice(5) : event.key;
      const targetTab = Object.hasOwn(WEB_TAB_SHORTCUTS, digit) ? WEB_TAB_SHORTCUTS[digit] : undefined;
      if (targetTab) {
        event.preventDefault();
        activeTab = targetTab;
        return;
      }
    }
    if (
      event.key === '/' &&
      !event.ctrlKey &&
      !event.metaKey &&
      !event.altKey &&
      !usersDrawerOpen &&
      !activePlotNumber &&
      !isEditableShortcutTarget(event.target)
    ) {
      event.preventDefault();
      if (activeTab === 'map' && sidebarCollapsed) {
        sidebarCollapsed = false;
        queueMicrotask(() => focusVisibleExplorerSearch());
      } else {
        focusVisibleExplorerSearch();
      }
    }
  }

  onMount(() => {
    const seq = ++loadSeq;
    void (async () => {
      bootstrapping = true;
      pageError = '';
      try {
        const urlState = typeof window !== 'undefined' ? parseExplorerUrlState(window.location.search) : {};
        if (urlState.tab) activeTab = urlState.tab;
        if (urlState.filter) {
          filter = { ...createEmptyBECMasterFilterState(), ...urlState.filter };
          if (filter.mode === 'bbox') {
            const initBox = parseBoundingBoxFromState(filter);
            if (initBox) {
              mapCanvasRef?.loadRectangleBBox?.(initBox);
              prevSelectionShapeCount = 1;
            }
          } else if (filter.mode === 'polygon' && filter.polygons.length > 0) {
            mapCanvasRef?.loadPolygons?.(filter.polygons);
            prevSelectionShapeCount = filter.polygons.length;
          }
        }

        const [loadedMeta, initialState] = await Promise.all([
          loadWebMeta({ ignoreMode: true }),
          ContextService.GetState(),
        ]);
        if (seq !== loadSeq) return;

        meta = loadedMeta;
        if (loadedMeta) webMeta.set(loadedMeta);

        if (loadedMeta?.authEnabled) {
          const cached = resolvedAuthClient.getCachedSession();
          if (cached) authSession = cached;
          void refreshWebAuthSession();
        }

        let activeState = initialState;
        const initialSwitch = resolveInitialUrlContextSwitch(initialState, urlState);
        if (initialSwitch && initialState?.contextId) {
          try {
            activeState = await ContextService.SwitchContext(initialState.contextId, initialSwitch);
          } catch {
            activeState = initialState;
          }
        }

        if (seq !== loadSeq) return;
        ctxState = activeState;
        projectState.set(activeState);

        if (urlState.plot) {
          activePlotNumber = urlState.plot;
        }

        if (activeState?.contextId) {
          await loadDatasetFilterData(activeState.contextId, filter, seq);
        }
        initDone = true;
        syncUrlNow();
      } catch (cause) {
        if (seq !== loadSeq) return;
        pageError = `Could not start BECMaster Explorer: ${formatError(cause)}`;
      } finally {
        if (seq === loadSeq) {
          bootstrapping = false;
        }
      }
    })();
    if (typeof window !== 'undefined') {
      const handleAuthChanged = () => {
        void refreshWebAuthSession();
      };
      window.addEventListener('vpro:auth-changed', handleAuthChanged);
      stopAuthListener = () => {
        window.removeEventListener('vpro:auth-changed', handleAuthChanged);
      };
    }
  });

  onDestroy(() => {
    loadSeq++;
    authSeq++;
    filterAbort?.abort();
    stopAuthListener?.();
    stopAuthListener = null;
  });
</script>

<svelte:window onkeydown={handleExplorerKeydown} />

<div
  class="web-explorer-root flex h-dvh min-h-screen flex-col overflow-hidden bg-vpro-canvas font-sans text-vpro-ink"
  bind:this={explorerRootEl}
  data-web-becmaster-explorer
>
  <WebExplorerTopBar
    bind:activeTab
    {snapshotId}
    {snapshotDate}
    {snapshotTotalPlots}
    {redacted}
    {redactionNotice}
    {externalLinks}
    {authEnabled}
    {isAuthSignedIn}
    {isAuthCustodian}
    {authDisplayName}
    {authRoleShortLabel}
    bind:usersDrawerOpen
    onOpenAuthModal={() => (authModalOpen = true)}
    onOpenFeedback={() => (feedbackModalOpen = true)}
    {showContextSelectors}
    {ctxState}
    {switchingContext}
    onSwitchContext={(partial) => void switchContextSelection(partial)}
  />

  {#if pageError}
    <div
      class="web-error-strip shrink-0 border-b border-vpro-error-border bg-vpro-error-bg px-4 py-2 text-[12.5px] font-semibold text-vpro-error-ink"
      role="alert"
      data-web-error-banner
    >
      <span>{pageError}</span>
    </div>
  {/if}

  {#snippet loadErr(name: string, cause: unknown)}
    <p
      role="alert"
      class="web-deferred-error mx-4 my-3.5 rounded border border-vpro-error-border bg-vpro-error-bg px-3 py-2.5 text-[13px] text-vpro-error-ink"
    >
      {name} could not load: {formatError(cause)}
    </p>
  {/snippet}

  <!-- Main Workspace -->
  <main class="web-main flex min-h-0 flex-1 flex-col overflow-hidden">
    {#if activeTab === 'map'}
      <div class="web-map-workspace relative h-full min-h-0 w-full flex-1 overflow-hidden" data-web-map-workspace>
        <WebMapCanvas
          bind:this={mapCanvasRef}
          {allPoints}
          {matchedPoints}
          {isFiltered}
          activePlotNumber={activePlotNumber ?? ''}
          {pmtilesBaseUrl}
          {manifest}
          onSelectPlot={handleOpenPlot}
          onDrawStateChange={handleDrawStateChange}
          onApplySpatialSelection={handleApplySpatialSelection}
        >
          {#snippet leftOverlay()}
            <WebFilterSidebar
              options={filterOptions}
              bind:filter
              bind:collapsed={sidebarCollapsed}
              {activeDrawMode}
              {drawAreaKm2}
              {drawMatchedCount}
              {loadingOptions}
              applying={applyingFilter || switchingContext}
              onApply={() => void applyCurrentFilter()}
              onClear={() => void clearAllFilters()}
              onStartDrawTool={handleStartDrawTool}
              onClearSpatialShapes={handleClearSpatialShapes}
              onBBoxInputChange={handleManualBBoxInputChange}
            />
          {/snippet}

          {#snippet bottomOverlay()}
            <WebDownloadCard
              contextId={ctxState?.contextId ?? ''}
              {matchedCount}
              {totalPlots}
              plotNumbers={matchedPlotNumbers}
              {meta}
            />
          {/snippet}
        </WebMapCanvas>
      </div>
    {:else if activeTab === 'datasheet'}
      <div
        class="web-deferred-pane flex min-h-0 flex-1 flex-col overflow-hidden bg-vpro-surface"
        data-web-datasheet-view
      >
        {#if bootstrapping || !ctxState}
          <p role="status" class="web-deferred-status">Loading workspace...</p>
        {:else}
          {#key ctxState.contextId}
            {#await import('../datasheet/UniversalDatasheetGrid.svelte')}
              <p role="status" class="web-deferred-status">Loading Datasheet...</p>
            {:then { default: UniversalDatasheetGrid }}
              <UniversalDatasheetGrid
                contextId={ctxState.contextId ?? ''}
                project={ctxState.activeProject}
                su={ctxState.activeSU}
                hierarchy={ctxState.activeHierarchy}
                onOpenPlot={handleOpenPlot}
              />
            {:catch loadError}
              {@render loadErr('Datasheet', loadError)}
            {/await}
          {/key}
        {/if}
      </div>
    {:else if activeTab === 'reports'}
      <div class="web-deferred-pane flex min-h-0 flex-1 flex-col overflow-hidden bg-vpro-surface" data-web-reports-view>
        <div
          class="web-subtab-bar flex shrink-0 flex-wrap gap-1.5 border-b border-vpro-border bg-vpro-surface-subtle px-3.5 py-2"
          role="tablist"
          aria-label="Read-only BEC reports"
        >
          {#each [{ id: 'summary-veg', label: 'Summary Vegetation' }, { id: 'long-veg', label: 'Long Vegetation' }, { id: 'lifeform-summary', label: 'Lifeform & Species Attributes' }, { id: 'summary-env', label: 'Site Unit Summary (Env)' }, { id: 'long-env', label: 'Long Environment' }, { id: 'subzone-matrix', label: 'Subzone Matrix' }, { id: 'sus-with-plots', label: 'Table of SUs with Plots' }, { id: 'quarto-unit', label: 'Quarto Unit Report' }] as sub (sub.id)}
            <button
              type="button"
              role="tab"
              aria-selected={reportTab === sub.id}
              class="web-subtab-btn"
              class:active={reportTab === sub.id}
              onclick={() => (reportTab = sub.id as ReportSubTab)}
              data-web-report-tab={sub.id}
            >
              <FileSpreadsheet size={13} aria-hidden="true" />
              <span>{sub.label}</span>
            </button>
          {/each}
        </div>

        <div class="web-subtab-content min-h-0 flex-1 overflow-auto">
          {#if bootstrapping || !ctxState}
            <p role="status" class="web-deferred-status">Loading workspace...</p>
          {:else}
            {#key ctxState.contextId}
              {#if reportTab === 'quarto-unit'}
                {#if !rAvailable}
                  <p role="status" class="web-deferred-status">
                    Quarto Unit Reports are currently unavailable on this server because the R analytical environment is
                    not active.
                  </p>
                {:else}
                  {#await import('../rsidecar/RSidecarWorkbench.svelte')}
                    <p role="status" class="web-deferred-status">Loading Quarto Unit Report generator...</p>
                  {:then { default: RSidecarWorkbench }}
                    <RSidecarWorkbench
                      contextId={ctxState.contextId ?? ''}
                      activeProject={ctxState.activeProject}
                      activeSu={ctxState.activeSU}
                      initialTab="quarto"
                      standaloneQuartoMode={true}
                    />
                  {:catch loadError}
                    {@render loadErr('Quarto Unit Report', loadError)}
                  {/await}
                {/if}
              {:else if activeReportPane}
                {#await activeReportPane[1]()}
                  <p role="status" class="web-deferred-status">Loading {activeReportPane[0]}...</p>
                {:then { default: ReportView }}
                  <ReportView {...activeReportProps} />
                {:catch loadError}
                  {@render loadErr(activeReportPane[0], loadError)}
                {/await}
              {/if}
            {/key}
          {/if}
        </div>
      </div>
    {:else if activeTab === 'analysis'}
      <div
        class="web-deferred-pane flex min-h-0 flex-1 flex-col overflow-hidden bg-vpro-surface"
        data-web-analysis-view
      >
        <div
          class="web-subtab-bar flex shrink-0 flex-wrap gap-1.5 border-b border-vpro-border bg-vpro-surface-subtle px-3.5 py-2"
          role="tablist"
          aria-label="Read-only BEC analysis"
        >
          <button
            type="button"
            role="tab"
            aria-selected={analysisTab === 'synthesis'}
            class="web-subtab-btn"
            class:active={analysisTab === 'synthesis'}
            onclick={() => (analysisTab = 'synthesis')}
            data-web-analysis-tab="synthesis"
          >
            <span>BEC Diagnostic Synthesis</span>
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={analysisTab === 'r-analytics'}
            class="web-subtab-btn"
            class:active={analysisTab === 'r-analytics'}
            onclick={() => (analysisTab = 'r-analytics')}
            data-web-analysis-tab="r-analytics"
          >
            <span>R Climate (climr / aSMR) &amp; Clustering</span>
          </button>
        </div>

        <div class="web-subtab-content min-h-0 flex-1 overflow-auto">
          {#if bootstrapping || !ctxState}
            <p role="status" class="web-deferred-status">Loading workspace...</p>
          {:else}
            {#key ctxState.contextId}
              {#if analysisTab === 'synthesis'}
                {#await import('../diagnostics/ClassificationSynthesisView.svelte')}
                  <p role="status" class="web-deferred-status">Loading BEC Diagnostic Synthesis...</p>
                {:then { default: ClassificationSynthesisView }}
                  <ClassificationSynthesisView
                    contextId={ctxState.contextId ?? ''}
                    project={ctxState.activeProject}
                    su={ctxState.activeSU}
                    onOpenPlot={handleOpenPlot}
                  />
                {:catch loadError}
                  {@render loadErr('BEC Diagnostic Synthesis', loadError)}
                {/await}
              {:else if !rAvailable}
                <p role="status" class="web-deferred-status">
                  R climate (climr / aSMR) and clustering tools are currently unavailable on this server.
                </p>
              {:else}
                {#await import('../rsidecar/RSidecarWorkbench.svelte')}
                  <p role="status" class="web-deferred-status">Loading R Analysis &amp; Guides...</p>
                {:then { default: RSidecarWorkbench }}
                  <RSidecarWorkbench
                    contextId={ctxState.contextId ?? ''}
                    activeProject={ctxState.activeProject}
                    activeSu={ctxState.activeSU}
                  />
                {:catch loadError}
                  {@render loadErr('R Analysis & Guides', loadError)}
                {/await}
              {/if}
            {/key}
          {/if}
        </div>
      </div>
    {/if}
  </main>

  <WebPlotCardDrawer
    contextId={ctxState?.contextId ?? ''}
    plotNumber={activePlotNumber}
    onclose={() => (activePlotNumber = null)}
  />

  {#if authEnabled && authModalOpen}
    {#await import('../shell/AuthSignInModal.svelte') then { default: AuthSignInModal }}
      <AuthSignInModal
        open={authModalOpen}
        mode="web"
        port={resolvedAuthClient}
        initialSession={authSession}
        onstatuschange={({ session: nextSession }) => {
          authSeq += 1;
          authSession = nextSession;
          if (
            !nextSession?.signedIn ||
            (!nextSession.canManageUsers && (nextSession.role || '').trim().toLowerCase() !== 'custodian')
          ) {
            usersDrawerOpen = false;
          }
        }}
        onclose={() => (authModalOpen = false)}
      />
    {/await}
  {/if}

  {#if authEnabled && isAuthCustodian && usersDrawerOpen}
    <WebExplorerUsersDrawer port={resolvedAuthClient} {authSession} onclose={() => (usersDrawerOpen = false)} />
  {/if}

  {#if feedbackModalOpen}
    {#await import('../shared/FeedbackModal.svelte') then { default: FeedbackModal }}
      <FeedbackModal
        open={feedbackModalOpen}
        onclose={() => (feedbackModalOpen = false)}
        context={{
          runtimeMode: 'web-readonly',
          activeView: activeTab,
          activeSubTab: activeTab === 'reports' ? reportTab : activeTab === 'analysis' ? analysisTab : undefined,
          snapshotId: meta?.snapshotId || snapshotId,
          publishedAt: meta?.publishedAt || snapshotDate,
          redacted,
          becVersion: meta?.standards?.becVersion,
          taxonomyVersion: meta?.standards?.taxonomyVersion,
          recentErrorCount: pageError ? 1 : 0,
        }}
      />
    {/await}
  {/if}
</div>

<style>
  .web-subtab-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 5px 10px;
    border-radius: var(--vpro-radius-sm);
    border: 1px solid var(--vpro-border);
    background: var(--vpro-surface);
    color: var(--vpro-ink);
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .web-subtab-btn:hover {
    border-color: var(--vpro-navy);
  }
  .web-subtab-btn.active {
    background: var(--vpro-navy);
    border-color: var(--vpro-navy);
    color: var(--vpro-surface);
  }
  .web-deferred-status {
    margin: 0;
    padding: 18px 16px;
    font-size: 13px;
    color: var(--vpro-ink-secondary);
  }
</style>
