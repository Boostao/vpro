<script lang="ts">
  import { Crosshair, Database, Download, Pentagon, ShieldCheck, X } from '@lucide/svelte';
  import { formatError } from '../shared/readRequests';
  import { notifications } from '../shell/notificationService.svelte';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import {
    SpatialService,
    type AssignSpatialAOIToSURequest,
    type BGCMapSyncResult,
    type BGCMapSyncStatus,
    type SpatialAOISelectionResult,
    type SpatialAttributeSuggestion,
    type SpatialBatchAuditReport,
  } from '../../bindings/github.com/boostao/vpro/app';
  import type { GeoPackageExportOutcome } from '../../bindings/github.com/boostao/vpro/app/internal/interchange/models';
  import type { DrawControllerState, DrawToolMode, RectangleBBox } from './draw/drawKit';
  import {
    DEFAULT_MAP_BASEMAP,
    INITIAL_LAYER_VISIBILITY,
    computeViewportAOIRectangle,
    computeViewportBBox,
    fetchAOIPolygonPreview,
    type GoogleHybridConfig,
    type MapBasemapId,
    type MapBoundsLike,
    type MapLayerVisibility,
    type SpatialAOICommitInput,
    type SpatialGpkgExportInput,
    type SpatialStampOptions,
    type WorkbenchPlotPoint,
  } from './geospatialWorkbench';
  import { createEmptyDrawState } from './sharedMapStageHelpers';
  import type { PlotQuickSummary } from './plotQuickSummary';
  import type { OneStepKmlExportResult } from './spatialExportDialogs';
  import SpatialAOILassoTab from './SpatialAOILassoTab.svelte';
  import SpatialAuto1QATab from './SpatialAuto1QATab.svelte';
  import SpatialGpkgExportPanel from './SpatialGpkgExportPanel.svelte';
  import SpatialKmlExportCard from './SpatialKmlExportCard.svelte';
  import SpatialMapLayersSyncTab from './SpatialMapLayersSyncTab.svelte';
  import SpatialPlotInspectorTab from './SpatialPlotInspectorTab.svelte';

  type SpatialDiagRow = NonNullable<SpatialBatchAuditReport['rows']>[number];
  type ToolPanelId = 'inspector' | 'aoi' | 'qa' | 'layers' | 'export';

  let {
    contextId,
    project,
    su,
    zoneFilter = '',
    boundingBox = null,
    plotPoints = [],
    drawerOpen = $bindable(false),
    activePanel = $bindable<ToolPanelId>('inspector'),
    basemap = $bindable<MapBasemapId>(DEFAULT_MAP_BASEMAP),
    visibility = $bindable<MapLayerVisibility>({ ...INITIAL_LAYER_VISIBILITY }),
    googleHybridConfig = { tileUrlTemplate: '', apiKey: '' },
    expandCustomTiles = false,
    bgcSyncStatus = null,
    bgcSyncLoading = false,
    bgcSyncBusy = false,
    bgcSyncUrl = $bindable(''),
    bgcSyncSha256 = $bindable(''),
    bgcSyncError = '',
    bgcLastSyncResult = null,
    drawState = createEmptyDrawState(),
    aoiPolygons = $bindable<Array<Array<[number, number]>>>([]),
    aoiTargetMode = $bindable<'update_active' | 'create_project_su' | 'create_su_file'>('create_project_su'),
    aoiSUName = $bindable(''),
    aoiSiteUnit = $bindable(''),
    aoiPreview = $bindable<SpatialAOISelectionResult | null>(null),
    aoiFilterActive = false,
    selectedPlot = null,
    selectedSuggestion = null,
    suggestionBusy = false,
    plotSummary = null,
    plotSummaryBusy = false,
    filteredPoints = [],
    qaReport = null,
    qaSelectedPlots = $bindable<Record<string, boolean>>({}),
    qaCoordinateDiagnosticRows = [],
    qaIssueCount = 0,
    gpkgDestPath = $bindable(''),
    gpkgExporting = false,
    gpkgOutcome = null,
    kmlExporting = false,
    kmlOutcome = null,
    loading = false,
    mutating = false,
    onOpenPlot,
    onInspectPlot,
    getViewportBounds,
    onStartDrawMode,
    onSeedViewportBBox,
    onClearDraw,
    onRunMutation,
    onPushError,
    onCommittedAOI,
    onLoadBatchAuditQA,
    onApplyStamp,
    onSelectBasemap,
    onUpdateVisibility,
    onSaveGoogleHybridConfig,
    onRefreshBgcSyncStatus,
    onSyncLatestBgcMap,
    onExportGpkg,
    onExportKml,
    onOpenKmlFile,
    onToggleAoiFilter,
  }: {
    contextId: string;
    project: string;
    su: string;
    zoneFilter?: string;
    boundingBox?: readonly number[] | null;
    plotPoints?: WorkbenchPlotPoint[];
    drawerOpen?: boolean;
    activePanel?: ToolPanelId;
    basemap?: MapBasemapId;
    visibility?: MapLayerVisibility;
    googleHybridConfig?: GoogleHybridConfig;
    expandCustomTiles?: boolean;
    bgcSyncStatus?: BGCMapSyncStatus | null;
    bgcSyncLoading?: boolean;
    bgcSyncBusy?: boolean;
    bgcSyncUrl?: string;
    bgcSyncSha256?: string;
    bgcSyncError?: string;
    bgcLastSyncResult?: BGCMapSyncResult | null;
    drawState?: DrawControllerState;
    aoiPolygons?: Array<Array<[number, number]>>;
    aoiTargetMode?: 'update_active' | 'create_project_su' | 'create_su_file';
    aoiSUName?: string;
    aoiSiteUnit?: string;
    aoiPreview?: SpatialAOISelectionResult | null;
    aoiFilterActive?: boolean;
    selectedPlot?: WorkbenchPlotPoint | null;
    selectedSuggestion?: SpatialAttributeSuggestion | null;
    suggestionBusy?: boolean;
    plotSummary?: PlotQuickSummary | null;
    plotSummaryBusy?: boolean;
    filteredPoints?: WorkbenchPlotPoint[];
    qaReport?: SpatialBatchAuditReport | null;
    qaSelectedPlots?: Record<string, boolean>;
    qaCoordinateDiagnosticRows?: SpatialDiagRow[];
    qaIssueCount?: number;
    gpkgDestPath?: string;
    gpkgExporting?: boolean;
    gpkgOutcome?: GeoPackageExportOutcome | null;
    kmlExporting?: boolean;
    kmlOutcome?: OneStepKmlExportResult | null;
    loading?: boolean;
    mutating?: boolean;
    onOpenPlot?: (plotNumber: string) => void;
    onInspectPlot: (pt: WorkbenchPlotPoint) => Promise<void> | void;
    getViewportBounds: () => MapBoundsLike | null;
    onStartDrawMode?: (mode: DrawToolMode) => void;
    onSeedViewportBBox?: (bbox: RectangleBBox) => boolean;
    onClearDraw?: () => void;
    onRunMutation: (action: () => Promise<void>, label: string) => Promise<void>;
    onPushError: (title: string, msg: string) => void;
    onCommittedAOI: (statusMsg: string, activated: boolean) => Promise<void>;
    onLoadBatchAuditQA: () => Promise<void> | void;
    onApplyStamp: (opts: SpatialStampOptions) => Promise<void> | void;
    onSelectBasemap?: (next: MapBasemapId) => void;
    onUpdateVisibility?: (next: MapLayerVisibility) => void;
    onSaveGoogleHybridConfig?: (next: GoogleHybridConfig) => void;
    onRefreshBgcSyncStatus?: () => Promise<void> | void;
    onSyncLatestBgcMap?: (sourceUrl: string, expectedSha256: string) => Promise<void> | void;
    onExportGpkg?: (opts: SpatialGpkgExportInput) => Promise<void> | void;
    onExportKml?: (opts: {
      placeName: string;
      descriptionField: string;
      openAfterExport: boolean;
    }) => Promise<void> | void;
    onOpenKmlFile?: (path: string) => Promise<boolean> | Promise<void> | void;
    onToggleAoiFilter?: (active: boolean) => void;
  } = $props();

  let aoiPreviewBusy = $state(false);
  let aoiGen = 0;
  let lastPreviewedKey = '';

  const aoiShapeCount = $derived(Math.max(drawState.selectionShapeCount, aoiPolygons.length));
  const aoiBadgeCount = $derived(aoiPreview?.matchedCount ?? drawState.matchedPlotCount ?? aoiShapeCount);

  const PANEL_TITLES: Readonly<Record<ToolPanelId, string>> = $derived({
    inspector: 'Plot Inspector',
    aoi: IS_WEB_READONLY ? 'Filter by Polygon' : 'AOI Selection -> Site Unit',
    qa: IS_WEB_READONLY ? 'Coordinate & BGC Audit' : 'Coordinate & BGC Stamp',
    layers: IS_WEB_READONLY ? 'Basemaps & Layers' : 'Offline Sync & Tile Settings',
    export: IS_WEB_READONLY ? 'Download KML & GeoPackage' : 'Export KML & GeoPackage',
  });

  function togglePanel(id: ToolPanelId) {
    if (drawerOpen && activePanel === id) {
      drawerOpen = false;
      return;
    }
    activePanel = id;
    drawerOpen = true;
    if (id === 'qa' && !qaReport) void onLoadBatchAuditQA();
    if (id === 'layers' && !IS_WEB_READONLY && !bgcSyncStatus && !bgcSyncLoading) {
      void onRefreshBgcSyncStatus?.();
    }
  }

  async function previewPolygons() {
    aoiPreview = null;
    if (!contextId || aoiPolygons.length === 0) {
      aoiPreviewBusy = false;
      return;
    }
    const gen = ++aoiGen;
    aoiPreviewBusy = true;
    const out = await fetchAOIPolygonPreview(
      contextId,
      $state.snapshot(aoiPolygons),
      plotPoints,
      zoneFilter,
      (cid, req) => SpatialService.SelectPlotsInPolygonAOI(cid, req)
    );
    if (gen !== aoiGen) return;
    aoiPreviewBusy = false;
    if (out.cause) {
      onPushError('AOI preview failed', `AOI polygon preview failed: ${formatError(out.cause)}`);
    } else if (out.res) {
      aoiPreview = out.res;
      if (!aoiSiteUnit && out.suggested) aoiSiteUnit = out.suggested;
    }
  }

  $effect(() => {
    const key = aoiPolygons.length > 0 ? `${zoneFilter}\u0000${JSON.stringify(aoiPolygons)}` : '';
    if (key && key !== lastPreviewedKey) {
      lastPreviewedKey = key;
      void previewPolygons();
    } else if (!key) {
      lastPreviewedKey = '';
      aoiPreview = null;
    }
  });

  function seedAOIFromCurrentViewport() {
    const bbox = computeViewportBBox(getViewportBounds(), boundingBox ?? undefined);
    if (onSeedViewportBBox?.(bbox)) return;
    aoiPolygons = [computeViewportAOIRectangle(getViewportBounds(), boundingBox ?? undefined)];
    void previewPolygons();
  }

  function clearAOIPolygon() {
    aoiGen++;
    aoiPolygons = [];
    aoiPreview = null;
    lastPreviewedKey = '';
    onToggleAoiFilter?.(false);
    onClearDraw?.();
  }

  async function commitAOIToSU(opts: SpatialAOICommitInput) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (!contextId || mutating || loading || aoiPreviewBusy || !aoiPreview || aoiPreview.matchedCount === 0) return;
    if (!opts.siteUnit) {
      onPushError(
        'AOI SiteUnit required',
        'Enter a target SiteUnit code (for example SBSmk1/01) before saving the AOI selection.'
      );
      return;
    }
    const rings = $state.snapshot(aoiPolygons);
    const req: AssignSpatialAOIToSURequest = $state.snapshot({
      ...opts,
      plotNumbers: aoiPreview.plotNumbers ?? [],
      polygon: rings[0] ?? [],
      rings,
    });
    await onRunMutation(async () => {
      const res = await SpatialService.AssignSpatialAOIToSU(contextId, req);
      if (!res) return;
      const msg = `Committed ${res.matchedPlots} AOI plots to ${res.tableName} as ${res.siteUnit} (${res.changedRows} row writes).`;
      notifications.success('AOI plots assigned to SU', msg, {
        category: 'entry',
        source: '3D Map',
        contextTag: project || undefined,
      });
      await onCommittedAOI(msg, res.activated);
    }, 'AOI SU assignment failed');
  }
</script>

<div class="wb-right-dock" data-geospatial-right-dock>
  {#if drawerOpen}
    <aside class="wb-tool-sheet" aria-label={PANEL_TITLES[activePanel]} data-geospatial-tool-sheet>
      <header class="wb-tool-sheet-head">
        <div class="wb-tool-sheet-title-wrap">
          <span class="wb-tool-sheet-eyebrow">VPRO MAP TOOLS</span>
          <h2 class="wb-tool-sheet-title">{PANEL_TITLES[activePanel]}</h2>
        </div>
        <button
          type="button"
          class="wb-tool-sheet-close"
          aria-label="Collapse map tools panel"
          title="Collapse panel"
          data-tool-sheet-close
          onclick={() => {
            drawerOpen = false;
          }}
        >
          <X size={16} aria-hidden="true" />
        </button>
      </header>

      <div class="wb-tool-sheet-body">
        {#if activePanel === 'inspector'}
          <SpatialPlotInspectorTab
            {selectedPlot}
            {selectedSuggestion}
            {suggestionBusy}
            {plotSummary}
            {plotSummaryBusy}
            {filteredPoints}
            {onOpenPlot}
            {onInspectPlot}
          />
        {:else if activePanel === 'aoi'}
          <SpatialAOILassoTab
            {project}
            {su}
            activeDrawMode={drawState.mode}
            {aoiShapeCount}
            aoiAreaKm2={aoiPreview?.approxAreaKm2 ?? drawState.areaKm2}
            bind:aoiTargetMode
            bind:aoiSUName
            bind:aoiSiteUnit
            {aoiPreview}
            {aoiFilterActive}
            {loading}
            {mutating}
            {onStartDrawMode}
            onSeedViewport={seedAOIFromCurrentViewport}
            onClear={clearAOIPolygon}
            onCommit={commitAOIToSU}
            {onToggleAoiFilter}
            {onOpenPlot}
          />
        {:else if activePanel === 'qa'}
          <SpatialAuto1QATab
            {qaReport}
            bind:qaSelectedPlots
            {loading}
            {mutating}
            onReaudit={onLoadBatchAuditQA}
            {onApplyStamp}
            {onOpenPlot}
          />
          {#if qaCoordinateDiagnosticRows.length > 0}
            <div class="wb-panel-body wb-coord-diag-wrap" data-qa-coordinate-diagnostics>
              <div class="wb-card">
                <h3>Coordinate Diagnostics ({qaCoordinateDiagnosticRows.length})</h3>
                <ul class="wb-diag-list">
                  {#each qaCoordinateDiagnosticRows.slice(0, 60) as row (row.plotNumber)}
                    <li>
                      <button type="button" class="wb-link-btn mono" onclick={() => onOpenPlot?.(row.plotNumber)}>
                        {row.plotNumber}
                      </button>:
                      {(row.diagnostics ?? []).join('; ') || 'Invalid or incomplete plot coordinates'}
                    </li>
                  {/each}
                </ul>
              </div>
            </div>
          {/if}
        {:else if activePanel === 'layers'}
          <SpatialMapLayersSyncTab
            bind:basemap
            bind:visibility
            {googleHybridConfig}
            {expandCustomTiles}
            {bgcSyncStatus}
            {bgcSyncLoading}
            {bgcSyncBusy}
            bind:bgcSyncUrl
            bind:bgcSyncSha256
            {bgcSyncError}
            {bgcLastSyncResult}
            {getViewportBounds}
            onSelectBasemap={(next) => onSelectBasemap?.(next)}
            onApplyLayers={() => onUpdateVisibility?.($state.snapshot(visibility))}
            onSaveGoogleHybridConfig={(next) => onSaveGoogleHybridConfig?.(next)}
            {onRefreshBgcSyncStatus}
            {onSyncLatestBgcMap}
          />
        {:else if activePanel === 'export'}
          <div class="wb-panel-body wb-export-panel-stack" data-map-export-panel>
            <SpatialKmlExportCard
              {contextId}
              {project}
              {su}
              plotCount={plotPoints.length}
              exporting={kmlExporting}
              outcome={kmlOutcome}
              {loading}
              {mutating}
              {onExportKml}
              {onOpenKmlFile}
            />
            <SpatialGpkgExportPanel
              {project}
              {su}
              bind:gpkgDestPath
              {gpkgExporting}
              {gpkgOutcome}
              {loading}
              {mutating}
              onExport={(opts) => onExportGpkg?.(opts)}
              onClose={() => {
                drawerOpen = false;
              }}
            />
          </div>
        {/if}
      </div>
    </aside>
  {/if}

  <div class="wb-icon-rail" role="tablist" aria-label="Map tools" aria-orientation="vertical" data-geospatial-icon-rail>
    <button
      type="button"
      role="tab"
      class="wb-rail-btn"
      class:active={drawerOpen && activePanel === 'inspector'}
      aria-selected={drawerOpen && activePanel === 'inspector'}
      aria-label="Plot Inspector"
      title="Plot Inspector"
      data-rail-tab="inspector"
      onclick={() => togglePanel('inspector')}
    >
      <Crosshair size={18} aria-hidden="true" />
      <span class="sr-only">Plot Inspector</span>
    </button>

    <button
      type="button"
      role="tab"
      class="wb-rail-btn"
      class:active={drawerOpen && activePanel === 'aoi'}
      aria-selected={drawerOpen && activePanel === 'aoi'}
      aria-label={IS_WEB_READONLY ? 'Filter by Polygon' : 'AOI Selection to Site Unit'}
      title={IS_WEB_READONLY ? 'Filter by Polygon' : 'AOI Selection -> Site Unit (*_SU)'}
      data-rail-tab="aoi"
      onclick={() => togglePanel('aoi')}
    >
      <Pentagon size={18} aria-hidden="true" />
      {#if aoiShapeCount > 0}
        <span class="wb-rail-badge wb-rail-badge-gold" data-rail-aoi-badge>
          {aoiBadgeCount > 99 ? '99+' : aoiBadgeCount}
        </span>
      {/if}
      <span class="sr-only">{IS_WEB_READONLY ? 'Filter by Polygon' : 'AOI -> SU'}</span>
    </button>

    <button
      type="button"
      role="tab"
      class="wb-rail-btn"
      class:active={drawerOpen && activePanel === 'qa'}
      aria-selected={drawerOpen && activePanel === 'qa'}
      aria-label={IS_WEB_READONLY ? 'Geodetic QA Audit' : 'Coordinate & BGC Stamp'}
      title={IS_WEB_READONLY ? 'Geodetic QA Audit' : 'Coordinate & BGC Stamp'}
      data-rail-tab="qa"
      onclick={() => togglePanel('qa')}
    >
      <ShieldCheck size={18} aria-hidden="true" />
      {#if qaIssueCount > 0}
        <span class="wb-rail-badge wb-rail-badge-alert" data-rail-qa-badge>
          {qaIssueCount > 99 ? '99+' : qaIssueCount}
        </span>
      {/if}
      <span class="sr-only">{IS_WEB_READONLY ? 'Geodetic QA Audit' : 'Coordinate & BGC Stamp'}</span>
    </button>

    <button
      type="button"
      role="tab"
      class="wb-rail-btn"
      class:active={drawerOpen && activePanel === 'layers'}
      aria-selected={drawerOpen && activePanel === 'layers'}
      aria-label={IS_WEB_READONLY ? 'Basemaps' : 'Offline Sync & Settings'}
      title={IS_WEB_READONLY ? 'Basemaps & Layers' : 'Offline BGC Sync & Custom Tile Settings'}
      data-rail-tab="layers"
      data-drawer-layers-sync-tab
      onclick={() => togglePanel('layers')}
    >
      <Database size={18} aria-hidden="true" />
      <span class="sr-only">{IS_WEB_READONLY ? 'Basemaps' : 'Offline Sync & Settings'}</span>
    </button>

    <button
      type="button"
      role="tab"
      class="wb-rail-btn"
      class:active={drawerOpen && activePanel === 'export'}
      aria-selected={drawerOpen && activePanel === 'export'}
      aria-label={IS_WEB_READONLY ? 'Download KML and GeoPackage' : 'Export KML and GeoPackage'}
      title={IS_WEB_READONLY ? 'Download KML & GeoPackage (.gpkg)' : 'Export KML & GeoPackage (.gpkg)'}
      data-rail-tab="export"
      data-gpkg-export-shortcut
      onclick={() => togglePanel('export')}
    >
      <Download size={18} aria-hidden="true" />
      <span class="sr-only">{IS_WEB_READONLY ? 'Download .gpkg & KML' : 'Export .gpkg & KML'}</span>
    </button>
  </div>
</div>

<style>
  .wb-coord-diag-wrap {
    padding-top: 0;
  }
  .wb-coord-diag-wrap h3 {
    font-size: 0.85rem;
    font-weight: 700;
    color: var(--vpro-navy);
    margin: 0 0 0.4rem 0;
  }
  .wb-diag-list {
    margin: 0;
    padding-left: 1rem;
    font-size: 0.78rem;
    color: var(--vpro-ink);
  }
  .wb-diag-list li {
    margin-bottom: 0.25rem;
  }
</style>
