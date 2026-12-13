<script lang="ts">
  import {
    LifecycleService,
    type ContextService,
    type HierarchyNode,
    type PlotPage,
    type StartupState,
  } from '../../bindings/github.com/boostao/vpro/app';
  import type { PlotSummary } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
  import type { ProfileNavigation } from '../classification/projectPlotProfileReview';
  import type { ReadRequests } from '../shared/readRequests';
  import { projectState } from '../shared/state';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import type { CloseDecision, EditorCloseState } from './closeLifecycle';
  import HomeWorkspaceHub from './HomeWorkspaceHub.svelte';
  import { notifications } from './notificationService.svelte';
  import ShellDeferredViews from './ShellDeferredViews.svelte';
  import ShellEntryHost from './ShellEntryHost.svelte';
  import type { FS882EditorHandle, ShellViewId } from './shellPlotOps';
  import type { ShellUiController } from './shellUiController.svelte';
  import WorkspaceStatusBanners from './WorkspaceStatusBanners.svelte';

  const DEFERRED_VIEW_SET = new Set<ShellViewId>([
    'datasheet',
    'classification-explorer',
    'plot-profiling',
    'project-admin',
    'lump-editor',
    'diagnostic-synthesis',
    'r-sidecar',
    'quarto-unit-report',
    'geospatial-map',
    'interchange-hub',
    'summary-environment',
    'long-environment',
    'long-vegetation',
    'summary-vegetation',
    'lifeform-summary',
    'table-csv',
    'user-log',
    'plot-label-preview',
    'picture-manager',
    'plot-locations',
    'google-earth-review',
    'subzone-matrix',
    'sus-with-plots',
  ]);

  let {
    ui,
    view = $bindable<ShellViewId>('home'),
    busy = $bindable(false),
    error = $bindable(''),
    editorPlotNumber = $bindable<string | undefined>(undefined),
    explicitNewPlot = $bindable(false),
    editorEntryForm = $bindable<'fs882' | 'sivi' | 'fs882-twopage'>('fs882'),
    profileNavigation = $bindable<ProfileNavigation | null>(null),
    selected = $bindable<PlotSummary | null>(null),
    page = $bindable<PlotPage | null>(null),
    standaloneMetadataPlot = $bindable(''),
    standaloneMetadataEditor = $bindable<
      { hasUnsavedChanges?: () => boolean; getCloseState: () => EditorCloseState; undo: () => void } | undefined
    >(undefined),
    localEditorBusy = $bindable(false),
    secondaryPanelBusy = $bindable(false),
    siviModalBusy = $bindable(false),
    workbenchDirtyLabel = $bindable(''),
    editor = $bindable<FS882EditorHandle | undefined>(undefined),
    fs882ModuleLoaded = $bindable(false),
    plotFindOpen = $bindable(false),
    plotFindQuery = $bindable(''),
    plotFindError = $bindable(''),
    plotFindResult = $bindable<Awaited<ReturnType<typeof ContextService.LookupScopedPlot>> | null>(null),
    startupFailure = $bindable<StartupState | null>(null),
    editorLabel,
    editorBusy,
    companionPanelBusy,
    transitionWorking,
    pendingTransition,
    closeRequest,
    closeWorking,
    closeError,
    transitionError,
    closeState,
    offset,
    pageSize,
    hierarchyNodes,
    stateReads,
    requestTransition,
    respondToClose,
    respondToTransition,
    navigate,
    findScopedPlot,
    loadPlots,
    refresh,
  }: {
    ui: ShellUiController;
    view: ShellViewId;
    busy: boolean;
    error: string;
    editorPlotNumber: string | undefined;
    explicitNewPlot?: boolean;
    editorEntryForm: 'fs882' | 'sivi' | 'fs882-twopage';
    profileNavigation: ProfileNavigation | null;
    selected: PlotSummary | null;
    page: PlotPage | null;
    standaloneMetadataPlot: string;
    standaloneMetadataEditor:
      { hasUnsavedChanges?: () => boolean; getCloseState: () => EditorCloseState; undo: () => void } | undefined;
    localEditorBusy: boolean;
    secondaryPanelBusy: boolean;
    siviModalBusy: boolean;
    workbenchDirtyLabel: string;
    editor: FS882EditorHandle | undefined;
    fs882ModuleLoaded: boolean;
    plotFindOpen: boolean;
    plotFindQuery: string;
    plotFindError: string;
    plotFindResult: Awaited<ReturnType<typeof ContextService.LookupScopedPlot>> | null;
    startupFailure: StartupState | null;
    editorLabel: 'FS882' | 'FS882 (2-Page)' | 'SIVI / FS1333';
    editorBusy: boolean;
    companionPanelBusy: boolean;
    transitionWorking: boolean;
    pendingTransition: unknown;
    closeRequest: string;
    closeWorking: boolean;
    closeError: string;
    transitionError: string;
    closeState: EditorCloseState | undefined;
    offset: number;
    pageSize: number;
    hierarchyNodes: HierarchyNode[];
    stateReads: ReadRequests;
    requestTransition: (run: (contextId: string) => Promise<void>, ownedAction?: () => boolean) => Promise<void>;
    respondToClose: (decision: CloseDecision) => Promise<void>;
    respondToTransition: (decision: CloseDecision) => Promise<void>;
    navigate: (next: ShellViewId | 'fs882-twopage') => void;
    findScopedPlot: () => Promise<void>;
    loadPlots: (nextOffset: number) => Promise<void>;
    refresh: () => Promise<void>;
  } = $props();

  const panelHold = $derived(busy || transitionWorking || pendingTransition !== null || !!closeRequest);
  let pictureManagerPlotProxy = $state('');
  let diagnosticsDraftProxy = $state<typeof ui.diagnosticsDraft>(null);
  $effect(() => {
    pictureManagerPlotProxy = ui.pictureManagerPlot;
  });
  $effect(() => {
    diagnosticsDraftProxy = ui.diagnosticsDraft;
  });
</script>

<main class="content" class:content--fullbleed={view === 'geospatial-map'}>
  <WorkspaceStatusBanners region="banners" diagnostics={$projectState?.diagnostics ?? []} />
  {#if startupFailure}
    {#await import('./StartupRecoveryPanel.svelte') then { default: StartupRecoveryPanel }}
      <StartupRecoveryPanel
        {startupFailure}
        {busy}
        onrecovered={async (notice) => {
          if (notice) notifications.success('Startup recovery complete', notice, { source: 'Startup Recovery' });
          startupFailure = null;
          await refresh();
        }}
      />
    {/await}
  {:else if (standaloneMetadataPlot && $projectState?.contextId) || view === 'fs882'}
    <ShellEntryHost
      mode={standaloneMetadataPlot && $projectState?.contextId ? 'metadata' : 'fs882'}
      {busy}
      bind:error
      bind:view
      bind:editorPlotNumber
      bind:explicitNewPlot
      bind:editorEntryForm
      bind:selected
      bind:standaloneMetadataPlot
      bind:standaloneMetadataEditor
      bind:localEditorBusy
      bind:editor
      bind:fs882ModuleLoaded
      bind:plotFindOpen
      bind:plotFindQuery
      bind:plotFindError
      bind:plotFindResult
      bind:pictureManagerPlot={
        () => pictureManagerPlotProxy,
        (next) => {
          pictureManagerPlotProxy = next;
          ui.pictureManagerPlot = next;
        }
      }
      bind:diagnosticsDraft={
        () => diagnosticsDraftProxy,
        (next) => {
          diagnosticsDraftProxy = next;
          ui.diagnosticsDraft = next;
        }
      }
      {editorLabel}
      {editorBusy}
      {transitionWorking}
      {pendingTransition}
      {closeRequest}
      {closeWorking}
      {closeError}
      {transitionError}
      {closeState}
      allAvailablePlots={ui.allAvailablePlots}
      canUndoEditorPlot={ui.canUndoEditorPlot}
      {stateReads}
      {requestTransition}
      {respondToClose}
      {respondToTransition}
      {navigate}
      {findScopedPlot}
      openFoundPlot={() =>
        ui.openFoundPlot({
          plotFindResult,
          setPlotFindError: (msg) => {
            plotFindError = msg;
          },
          clearPlotFind: () => {
            plotFindOpen = false;
            plotFindResult = null;
          },
        })}
      applyProfileNavigation={ui.applyProfileNavigation}
      copyPlotToNewNumber={ui.copyPlotToNewNumber}
      removePlotFromProject={ui.removePlotFromProject}
      refreshCatalogAfterWrite={ui.refreshCatalogAfterWrite}
      onGoToMap={(plotNumber) => void ui.openPlotOnMap(plotNumber)}
      onRecordHistory={() => ui.recordNavHistory()}
    />
  {:else if view === 'home'}
    <HomeWorkspaceHub
      whatsNewStatus={ui.whatsNewStatus}
      buildMode={ui.buildMode}
      appVersion={ui.appVersion}
      gitCommit={ui.startupInfo?.gitCommit ?? ''}
      releaseChannel={ui.releaseChannel}
      onacknowledgewhatsnew={() => void ui.acknowledgeUnreadWhatsNew()}
      onhelpaction={(action) => ui.handleHelpMenuAction(action)}
    />
  {:else if DEFERRED_VIEW_SET.has(view) && $projectState}
    <ShellDeferredViews
      {view}
      {panelHold}
      {companionPanelBusy}
      bind:localEditorBusy
      bind:secondaryPanelBusy
      bind:workbenchDirtyLabel
      projectAdminTab={ui.projectAdminTab}
      projectAdminTabNonce={ui.projectAdminTabNonce}
      plotLabelNumber={ui.plotLabelNumber}
      pictureManagerPlot={ui.pictureManagerPlot}
      mapFocusPlotNumber={ui.mapFocusPlotNumber}
      {stateReads}
      {refresh}
      onApplyProfileNavigation={ui.applyProfileNavigation}
      onOpenPlot={(plotNumber) => void ui.openPlotInFS882(plotNumber)}
      onOpenKmlFile={IS_WEB_READONLY ? undefined : (path) => LifecycleService.OpenFileInDefaultApp(path)}
    />
  {:else}
    {#await import('./PlotsBrowserPanel.svelte') then { default: PlotsBrowserPanel }}
      <PlotsBrowserPanel
        {view}
        {busy}
        {error}
        {page}
        allPlots={ui.allAvailablePlots}
        {offset}
        {pageSize}
        {hierarchyNodes}
        bind:selected
        onrefresh={refresh}
        onloadpage={loadPlots}
        onopenexplorer={() => navigate('classification-explorer')}
        onopenprofiling={() => navigate('plot-profiling')}
        onselectplot={(plot) => {
          const target = plot?.plotNumber ?? selected?.plotNumber;
          if (target) void ui.openPlotInFS882(target);
        }}
      />
    {/await}
  {/if}
</main>

{#if !IS_WEB_READONLY && ui.newSiviModalOpen && $projectState?.contextId}
  {#await import('../entry/SIVIParentCreateModal.svelte') then { default: SIVIParentCreateModal }}
    <SIVIParentCreateModal
      contextId={$projectState.contextId}
      activeProject={$projectState.activeProject}
      activeSu={$projectState.activeSU}
      open={ui.newSiviModalOpen}
      operationHeld={panelHold || editorBusy || secondaryPanelBusy}
      onBusyChange={(value) => {
        siviModalBusy = value;
      }}
      oncreated={async (res) => {
        ui.newSiviModalOpen = false;
        await ui.refreshCatalogAfterWrite();
        editorPlotNumber = res.plotNumber;
        editorEntryForm = 'sivi';
        view = 'fs882';
      }}
      onundone={async () => {
        await ui.refreshCatalogAfterWrite();
      }}
      onclose={() => {
        ui.newSiviModalOpen = false;
      }}
    />
  {/await}
{/if}
