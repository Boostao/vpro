<script module lang="ts">
  import { formatError } from '../shared/readRequests';
  import { notifications } from '../shell/notificationService.svelte';
  import { defaultWebExportFilename } from '../shell/webReadOnlyShell';
  import { IS_WEB_READONLY } from '../web/runtimeMode';
  import { formatWebDownloadFeedback, getCachedWebMeta, resolveWebPMTilesBaseUrl } from '../web/webMeta';
</script>

<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import {
    ContextService,
    ImportExportService,
    SpatialService,
    type BGCMapSyncResult,
    type BGCMapSyncStatus,
    type SpatialWorkbenchPayload,
  } from '../../bindings/github.com/boostao/vpro/app';
  import type { GeoPackageExportOutcome } from '../../bindings/github.com/boostao/vpro/app/internal/interchange/models';
  import type { DrawControllerState, DrawToolMode, RectangleBBox } from './draw/drawKit';
  import type { MapPlotPoint } from './engine/engineKit';
  import * as geoOps from './geospatialWorkbench';
  import {
    buildDefaultGeoPackageExportPath,
    computeMapFitBounds,
    initQASelectedPlots,
    isAbsoluteFilesystemPath,
    materializeWorkbenchPlots,
    resolveGeoPackageDestinationPath,
    summarizePMTilesManifestWarnings,
  } from './geospatialWorkbench';
  import GeospatialSidebarDrawer from './GeospatialSidebarDrawer.svelte';
  import { buildPlotQuickSummary, type PlotQuickSummary } from './plotQuickSummary';
  import SharedMapStage from './SharedMapStage.svelte';
  import {
    createEmptyDrawState,
    type PinEnrichmentResult,
    type SharedMapStageHandle,
    type SharedMapVisualState,
  } from './sharedMapStageHelpers';
  import {
    chooseSpatialSaveFile,
    extractParentDirectory,
    runOneStepKmlExport,
    type OneStepKmlExportResult,
  } from './spatialExportDialogs';

  type DesktopToolTabId = 'inspector' | 'aoi' | 'qa' | 'layers' | 'export';

  let {
    contextId,
    project,
    su,
    focusPlotNumber = null,
    onBusyChange,
    onContextChanged,
    onOpenPlot,
    onOpenKmlFile,
  }: {
    contextId: string;
    project: string;
    su: string;
    focusPlotNumber?: string | null;
    onBusyChange?: (busy: boolean) => void;
    onContextChanged?: () => Promise<void> | void;
    onOpenPlot?: (plotNumber: string) => void;
    onOpenKmlFile?: (path: string) => Promise<boolean> | Promise<void> | void;
  } = $props();

  let stageRef = $state<SharedMapStageHandle | undefined>(undefined);
  let alive = true;
  let initialFitDone = false;
  let lastFocusedKey = '';
  let autoInspectTimer: ReturnType<typeof setTimeout> | null = null;
  let unregisterBoundsGetter: (() => void) | null = null;
  let [loadGeneration, qaGeneration, inspectorGeneration, syncStatusGeneration] = [0, 0, 0, 0];
  const plotSummaryCache = new Map<string, PlotQuickSummary>();

  let loading = $state(false);
  let mutating = $state(false);
  let errorMsg = $state('');
  let statusMsg = $state('');
  let mapRenderWarning = $state('');
  let wmsOfflineWarning = $state('');
  let pmtilesArchiveWarning = $state('');

  let payload = $state<SpatialWorkbenchPayload | null>(null);
  let plotPoints = $state.raw<geoOps.WorkbenchPlotPoint[]>([]);
  let discrepancySegments = $state.raw<geoOps.DiscrepancyVectorSegment[]>([]);
  let flatGeobufCount = $state(0);

  let basemap = $state<geoOps.MapBasemapId>(geoOps.DEFAULT_MAP_BASEMAP);
  let visibility = $state<geoOps.MapLayerVisibility>({ ...geoOps.INITIAL_LAYER_VISIBILITY });
  let wmsLayer = $state<geoOps.BCOpenMapsWMSLayerId>(geoOps.DEFAULT_BC_WMS_LAYER);
  let googleHybridConfig = $state<geoOps.GoogleHybridConfig>({ tileUrlTemplate: '', apiKey: '' });
  let bgcTileRevision = $state('');
  let bgcSyncStatus = $state<BGCMapSyncStatus | null>(null);
  let bgcSyncLoading = $state(false);
  let bgcSyncBusy = $state(false);
  let bgcSyncUrl = $state('');
  let bgcSyncSha256 = $state('');
  let bgcSyncError = $state('');
  let bgcLastSyncResult = $state<BGCMapSyncResult | null>(null);

  let zoneFilter = $state('');
  let plotSearch = $state('');
  let drawerOpen = $state(false);
  let activePanel = $state<DesktopToolTabId>('inspector');
  let expandCustomTiles = $state(false);

  let selectedPlot = $state<geoOps.WorkbenchPlotPoint | null>(null);
  let selectedSuggestion = $state<Awaited<ReturnType<typeof SpatialService.SuggestSpatialAttributes>> | null>(null);
  let suggestionBusy = $state(false);
  let selectedPlotSummary = $state<PlotQuickSummary | null>(null);
  let plotSummaryBusy = $state(false);

  let drawState = $state.raw<DrawControllerState>(createEmptyDrawState());
  let aoiPolygons = $state.raw<Array<Array<[number, number]>>>([]);
  let aoiPreview = $state<Awaited<ReturnType<typeof SpatialService.SelectPlotsInPolygonAOI>> | null>(null);
  let aoiFilterActive = $state(false);
  let aoiTargetMode = $state<'update_active' | 'create_project_su' | 'create_su_file'>('create_project_su');
  let aoiSUName = $state('');
  let aoiSiteUnit = $state('');

  let qaReport = $state<Awaited<ReturnType<typeof SpatialService.BatchAuditSpatialQA>> | null>(null);
  let qaSelectedPlots = $state<Record<string, boolean>>({});

  let gpkgExporting = $state(false);
  let gpkgDestPath = $state('');
  let gpkgOutcome = $state.raw<GeoPackageExportOutcome | null>(null);
  let kmlExporting = $state(false);
  let kmlOutcome = $state.raw<OneStepKmlExportResult | null>(null);

  const aoiMatchedSet = $derived(new Set(aoiPreview?.plotNumbers ?? []));
  const allStagePlots = $derived(geoOps.toMapPlotPoints(plotPoints));
  const filteredPoints = $derived.by(() => {
    const base = geoOps.filterWorkbenchPlots(plotPoints, zoneFilter, plotSearch);
    if (IS_WEB_READONLY && aoiFilterActive && aoiMatchedSet.size > 0) {
      return base.filter((pt) => aoiMatchedSet.has(pt.plotNumber));
    }
    return base;
  });
  const stagePlots = $derived.by(() => {
    if (filteredPoints === plotPoints) return allStagePlots;
    const allowed = new Set(filteredPoints.map((pt) => pt.plotNumber));
    return allStagePlots.filter((pt) => allowed.has(pt.plotNumber));
  });
  const stageUtmVectors = $derived(geoOps.toMapUtmVectors(discrepancySegments));
  const initialView = $derived(geoOps.computePayloadInitialView(payload));
  const distinctZones = $derived(geoOps.extractDistinctZones(plotPoints));
  const qaCoordinateDiagnosticRows = $derived(geoOps.filterCoordinateDiagnosticRows(qaReport?.rows));
  const qaIssueCount = $derived.by(() => {
    if (qaReport) return geoOps.filterSpatialQARows(qaReport.rows ?? [], true).length;
    return (payload?.bgcMismatchCount ?? 0) + (payload?.utmDivergenceCount ?? 0) + (payload?.unsignedLonCount ?? 0);
  });
  const webPmtilesBaseUrl = $derived(IS_WEB_READONLY ? resolveWebPMTilesBaseUrl(getCachedWebMeta()) : undefined);
  const setBusyState = (nextBusy: boolean) => onBusyChange?.(nextBusy);

  function pushGeoError(title: string, msg: string) {
    errorMsg = msg;
    notifications.error(title, msg, { category: 'entry', source: '3D Map', contextTag: project || undefined });
  }

  function ensureDefaultGpkgPath() {
    if (payload?.projectPath && (!gpkgDestPath.trim() || !isAbsoluteFilesystemPath(gpkgDestPath))) {
      gpkgDestPath = buildDefaultGeoPackageExportPath(payload.project || project, payload.projectPath);
    }
  }

  function openToolSheet(tab: DesktopToolTabId, opts?: { expandCustom?: boolean }) {
    activePanel = tab;
    drawerOpen = true;
    if (opts?.expandCustom) expandCustomTiles = true;
    if (tab === 'qa' && !qaReport) void loadBatchAuditQA();
    if (tab === 'layers' && !IS_WEB_READONLY && !bgcSyncStatus && !bgcSyncLoading) void loadBgcMapSyncStatus();
    if (tab === 'export') ensureDefaultGpkgPath();
  }

  function fitStageToPayload(wb: SpatialWorkbenchPayload | null, animate = false) {
    if (!stageRef || !wb) return;
    const target = computeMapFitBounds(wb);
    if (!target) return;
    if (target.kind === 'jump') {
      stageRef.flyToCoordinate(target.center[1], target.center[0], { zoom: target.zoom, dropPin: false });
      return;
    }
    stageRef.fitToBounds(target.bounds, { padding: 48, maxZoom: 10, duration: animate ? 450 : 0 });
  }

  async function loadWorkbenchData() {
    if (!contextId) return;
    const gen = ++loadGeneration;
    if (typeof autoInspectTimer !== 'undefined' && autoInspectTimer !== null) {
      clearTimeout(autoInspectTimer);
      autoInspectTimer = null;
    }
    const bgOpt = { category: 'background' as const, source: '3D Map', contextTag: project || undefined, toast: true };
    [loading, errorMsg] = [true, ''];
    setBusyState(true);
    try {
      const wb = await SpatialService.GetSpatialWorkbenchPayload(contextId);
      if (!alive || gen !== loadGeneration) return;
      payload = wb;
      const manifestWarn = summarizePMTilesManifestWarnings(wb?.manifest) ?? '';
      if (manifestWarn && manifestWarn !== pmtilesArchiveWarning) {
        notifications.warning('Local map archive unreadable', manifestWarn, bgOpt);
      }
      pmtilesArchiveWarning = manifestWarn;
      if (wb?.projectPath && (!gpkgDestPath.trim() || !isAbsoluteFilesystemPath(gpkgDestPath))) {
        gpkgDestPath = buildDefaultGeoPackageExportPath(wb.project || project, wb.projectPath);
      }
      if (typeof plotSummaryCache !== 'undefined') plotSummaryCache.clear();
      const mat = materializeWorkbenchPlots(wb?.geoArrow);
      [plotPoints, discrepancySegments, flatGeobufCount] = [
        mat.points,
        mat.discrepancyVectors,
        wb?.plottableCount ?? mat.points.length,
      ];
      if (su && su !== 'None') aoiTargetMode = 'update_active';
      else {
        aoiTargetMode = 'create_project_su';
        if (!aoiSUName) aoiSUName = `${project}_AOI`;
      }
      const focusedRequested =
        typeof applyFocusPlotIfNeeded === 'function' && typeof focusPlotNumber !== 'undefined'
          ? applyFocusPlotIfNeeded(focusPlotNumber, mat.points)
          : false;
      if (!focusedRequested) {
        if (!initialFitDone && wb) {
          initialFitDone = true;
          fitStageToPayload(wb, false);
        }
        if (plotPoints.length > 0 && !selectedPlot) {
          const firstPlot = plotPoints[0];
          const timer = setTimeout(() => {
            if (typeof autoInspectTimer !== 'undefined') autoInspectTimer = null;
            if (alive && gen === loadGeneration && !selectedPlot) void inspectPlotPin(firstPlot, false, false);
          }, 150);
          if (typeof autoInspectTimer !== 'undefined') autoInspectTimer = timer;
        }
      }
    } catch (cause) {
      if (alive && gen === loadGeneration) {
        errorMsg = `Failed to load spatial workbench: ${formatError(cause)}`;
        notifications.error('3D Map load failed', errorMsg, {
          category: 'entry',
          source: '3D Map',
          contextTag: project || undefined,
        });
      }
    } finally {
      if (alive && gen === loadGeneration) {
        loading = false;
        setBusyState(mutating || gpkgExporting || (typeof kmlExporting !== 'undefined' && kmlExporting));
      }
    }
  }

  function applyFocusPlotIfNeeded(
    rawFocus: string | null | undefined,
    points: readonly geoOps.WorkbenchPlotPoint[]
  ): boolean {
    const targetId = (rawFocus ?? '').trim();
    if (!targetId || points.length === 0) return false;
    const key = `${contextId}\u0000${targetId}`;
    if (key === lastFocusedKey) return false;
    lastFocusedKey = key;
    const target = points.find((pt) => pt.plotNumber === targetId);
    if (!target) {
      notifications.info(
        `Plot ${targetId} not on map`,
        `Plot ${targetId} does not have valid map coordinates in this scope yet.`,
        {
          category: 'entry',
          source: '3D Map',
          contextTag: project || undefined,
        }
      );
      return false;
    }
    if (zoneFilter || plotSearch) {
      const visible = geoOps.filterWorkbenchPlots([target], zoneFilter, plotSearch).length > 0;
      if (!visible) {
        zoneFilter = '';
        plotSearch = '';
      }
    }
    initialFitDone = true;
    void inspectPlotPin(target, true, true, 12);
    return true;
  }

  $effect(() => {
    const targetId = (focusPlotNumber ?? '').trim();
    if (!targetId || loading || plotPoints.length === 0) return;
    applyFocusPlotIfNeeded(targetId, plotPoints);
  });

  async function inspectPlotPin(pt: geoOps.WorkbenchPlotPoint, fly = true, openSheet = true, flyZoom = 10) {
    const cachedSummary =
      typeof plotSummaryCache !== 'undefined' ? (plotSummaryCache.get(pt.plotNumber) ?? null) : null;
    [selectedPlot, selectedSuggestion] = [pt, null];
    if (typeof selectedPlotSummary !== 'undefined') selectedPlotSummary = cachedSummary;
    if (openSheet) {
      activePanel = 'inspector';
      drawerOpen = true;
    }
    if (fly) stageRef?.flyToPlot(pt.plotNumber, flyZoom);
    const gen = ++inspectorGeneration;
    suggestionBusy = true;
    const shouldFetchBundle =
      !cachedSummary &&
      Boolean(contextId) &&
      typeof ContextService !== 'undefined' &&
      typeof ContextService?.GetPlotBundle === 'function' &&
      typeof buildPlotQuickSummary === 'function';
    if (typeof plotSummaryBusy !== 'undefined') plotSummaryBusy = shouldFetchBundle;

    const suggestionPromise = SpatialService.SuggestSpatialAttributes(pt.lat, pt.lon);
    const bundlePromise = shouldFetchBundle
      ? ContextService.GetPlotBundle(contextId, pt.plotNumber, false)
      : Promise.resolve(null);

    const [sugResult, bundleResult] = await Promise.allSettled([suggestionPromise, bundlePromise]);
    if (!alive || gen !== inspectorGeneration) return;

    if (sugResult.status === 'fulfilled') {
      const sug = sugResult.value;
      selectedSuggestion = sug;
      if (fly) {
        const desc = sug?.gisBgc
          ? `Overlay BGC: ${sug.gisBgc}; field: ${pt.fieldBgc || 'blank'}.`
          : `Lat ${pt.lat.toFixed(5)}, Lon ${pt.lon.toFixed(5)}.`;
        notifications.info(`Inspected plot ${pt.plotNumber}`, desc, {
          category: 'entry',
          source: '3D Map',
          contextTag: project || undefined,
        });
      }
    } else {
      selectedSuggestion = null;
    }
    suggestionBusy = false;

    if (shouldFetchBundle) {
      if (bundleResult.status === 'fulfilled' && bundleResult.value) {
        const summary = buildPlotQuickSummary(bundleResult.value, pt);
        if (summary) {
          plotSummaryCache.set(pt.plotNumber, summary);
          selectedPlotSummary = summary;
        }
      } else if (typeof buildPlotQuickSummary === 'function') {
        selectedPlotSummary = buildPlotQuickSummary(null, pt);
      }
      plotSummaryBusy = false;
    } else if (
      !cachedSummary &&
      typeof buildPlotQuickSummary === 'function' &&
      typeof selectedPlotSummary !== 'undefined'
    ) {
      selectedPlotSummary = buildPlotQuickSummary(null, pt);
    }
  }

  function handleSelectMapPlot(plot: MapPlotPoint) {
    const full = plotPoints.find((pt) => pt.plotNumber === plot.plotNumber);
    if (full) void inspectPlotPin(full, false, true);
  }

  async function enrichDroppedPin(lat: number, lon: number): Promise<PinEnrichmentResult | null> {
    if (typeof SpatialService?.SuggestSpatialAttributes !== 'function') return null;
    try {
      const sug = await SpatialService.SuggestSpatialAttributes(lat, lon);
      if (!sug) return null;
      return {
        bgcUnit: sug.gisBgc || sug.mapLabel || undefined,
        zoneName: sug.zoneName || undefined,
        ecosection: sug.ecosection || undefined,
        district: sug.fsRegionDistrict || undefined,
        ntsSheet: sug.ntsMapSheet || undefined,
      };
    } catch {
      return null;
    }
  }

  async function warmDesktopBgcCache() {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (typeof navigator !== 'undefined' && navigator.onLine === false) return;
    if (
      typeof SpatialService?.GetBGCTileCacheStatus !== 'function' ||
      typeof SpatialService?.PreCacheBGCArea !== 'function'
    ) {
      return;
    }
    try {
      const status = await SpatialService.GetBGCTileCacheStatus();
      if (!alive || !status || status.tileCount > 0) return;
      await SpatialService.PreCacheBGCArea(-139.06, 48.3, -114.05, 60.0, 6);
    } catch {
      // Silent background cache warm; never disrupt map interaction.
    }
  }

  function handleDrawStateChange(next: DrawControllerState) {
    drawState = next;
    aoiPolygons = next.selectionPolygons;
    if (next.selectionPolygons.length === 0) {
      aoiPreview = null;
      aoiFilterActive = false;
    }
  }

  function handleApplyDrawSelection(next: DrawControllerState) {
    drawState = next;
    aoiPolygons = next.selectionPolygons;
    activePanel = 'aoi';
    drawerOpen = true;
  }

  function handleStageStateSync(next: SharedMapVisualState) {
    basemap = next.basemap;
    visibility = { ...next.visibility };
    wmsLayer = next.wmsLayer;
  }

  function handleStageWarning(msg: string) {
    // SharedMapStage already renders a single dismissible top-left status banner for stage warnings.
    // Record silently in notification history (toast: false) to avoid duplicate simultaneous notices.
    const bgOpt = { category: 'background' as const, source: '3D Map', contextTag: project || undefined, toast: false };
    if (/wms/i.test(msg)) {
      if (msg !== wmsOfflineWarning) notifications.warning('BC OpenMaps WMS offline', msg, bgOpt);
      wmsOfflineWarning = msg;
      return;
    }
    if (msg !== mapRenderWarning) notifications.warning('Map notice', msg, bgOpt);
    mapRenderWarning = msg;
  }

  function handleStageError(msg: string) {
    const bgOpt = { category: 'background' as const, source: '3D Map', contextTag: project || undefined, toast: true };
    mapRenderWarning = msg;
    notifications.warning('3D map rendering fallback', msg, bgOpt);
  }

  async function runMutation(action: () => Promise<void>, label: string, keepBusyGpkg = false) {
    [mutating, errorMsg, statusMsg] = [true, '', ''];
    setBusyState(true);
    try {
      await action();
    } catch (cause) {
      if (alive) {
        errorMsg = `${label}: ${formatError(cause)}`;
        notifications.error(label, errorMsg, { category: 'entry', source: '3D Map', contextTag: project || undefined });
      }
    } finally {
      if (alive) {
        mutating = false;
        setBusyState(loading || (keepBusyGpkg && gpkgExporting));
      }
    }
  }

  async function loadBatchAuditQA(announce = true) {
    if (!contextId) return;
    const gen = ++qaGeneration;
    const meta = { category: 'entry' as const, source: '3D Map', contextTag: project || undefined };
    [loading, errorMsg] = [true, ''];
    setBusyState(true);
    try {
      const report = await SpatialService.BatchAuditSpatialQA(contextId);
      if (!alive || gen !== qaGeneration) return;
      [qaReport, qaSelectedPlots] = [report, initQASelectedPlots(report?.rows ?? [])];
      if (announce) {
        notifications.info(
          'Spatial QA audit ready',
          `Audited ${report?.rows?.length ?? 0} plot(s) (${report?.bgcMismatchCount ?? 0} BGC mismatch, ${report?.utmDivergenceCount ?? 0} UTM divergence).`,
          meta
        );
      }
    } catch (cause) {
      if (alive && gen === qaGeneration) {
        errorMsg = `Spatial QA batch audit failed: ${formatError(cause)}`;
        notifications.error('Spatial QA audit failed', errorMsg, meta);
      }
    } finally {
      if (alive && gen === qaGeneration) {
        loading = false;
        setBusyState(mutating || gpkgExporting);
      }
    }
  }

  async function applyAuto1SpatialStamp(opts: geoOps.SpatialStampOptions) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (!contextId || mutating || loading) return;
    const meta = { category: 'entry' as const, source: '3D Map', contextTag: project || undefined };
    if (!opts.allScoped && opts.plotNumbers.length === 0) {
      errorMsg = 'Select at least one plot in the Spatial QA table or run across all scoped plots.';
      notifications.error('Coordinate & BGC stamp blocked', errorMsg, meta);
      return;
    }
    const req = $state.snapshot({
      plotNumbers: opts.allScoped ? [] : opts.plotNumbers,
      allScopedPlots: opts.allScoped,
      onlyWhenBlank: opts.onlyWhenBlank,
      stampGisBgc: opts.stampGisBgc,
      stampAdminFields: opts.stampAdminFields,
      normalizeLongitudeSign: opts.normalizeLongitudeSign,
      syncUtmFromLatLon: opts.syncUtmFromLatLon,
      syncLatLonFromUtm: opts.syncLatLonFromUTM,
    });
    await runMutation(
      async () => {
        const res = await SpatialService.ApplySpatialAttributes(contextId, req);
        if (!alive || !res) return;
        statusMsg = `Stamped ${res.updatedPlots} plot(s) (${res.updatedCells} cell updates, ${res.auditRows} <Project>_Audit entries).`;
        notifications.success('Coordinate & BGC stamp applied', statusMsg, meta);
        await loadWorkbenchData();
        await loadBatchAuditQA(false);
      },
      'Coordinate & BGC stamp failed',
      true
    );
  }

  async function exportGeoPackageShortcut(opts: geoOps.SpatialGpkgExportInput) {
    if (!contextId || gpkgExporting || mutating || loading) return;
    const webReadOnly = typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY;
    const meta = { category: 'entry' as const, source: '3D Map', contextTag: project || undefined };
    let resolvedDest: string | null = null;
    if (webReadOnly) {
      resolvedDest =
        typeof defaultWebExportFilename === 'function'
          ? defaultWebExportFilename(`${project || 'vpro'}_plots`, '.gpkg')
          : `${project || 'vpro'}_plots.gpkg`;
    } else {
      const rawDest = opts.destinationPath.trim();
      if (!rawDest) {
        errorMsg = 'Enter a destination .gpkg file path before exporting.';
        notifications.error('GeoPackage destination required', errorMsg, meta);
        return;
      }
      const isAbs = rawDest.startsWith('/') || /^[A-Za-z]:[\\/]/.test(rawDest) || rawDest.startsWith('\\\\');
      const fallbackDest = isAbs ? (rawDest.toLowerCase().endsWith('.gpkg') ? rawDest : `${rawDest}.gpkg`) : null;
      resolvedDest =
        typeof resolveGeoPackageDestinationPath === 'function'
          ? resolveGeoPackageDestinationPath(rawDest, project, payload?.projectPath)
          : fallbackDest;
      if (!resolvedDest) {
        errorMsg =
          'Enter an absolute destination folder path (not a bare relative filename) before exporting GeoPackage.';
        notifications.error('GeoPackage destination required', errorMsg, meta);
        return;
      }
    }
    [gpkgExporting, errorMsg, statusMsg] = [true, '', ''];
    setBusyState(true);
    try {
      const outcome = await ImportExportService.ExportGeoPackage(contextId, { ...opts, destinationPath: resolvedDest });
      if (!alive || !outcome) return;
      gpkgOutcome = outcome;
      statusMsg = webReadOnly
        ? `Downloaded ${outcome.featureCount} GeoPackage plot features (${outcome.crs}, SRS ${outcome.srsId}).`
        : `Exported ${outcome.featureCount} GeoPackage plot features (${outcome.crs}, SRS ${outcome.srsId}) to ${outcome.path}.`;
      notifications.success(webReadOnly ? 'GeoPackage downloaded' : 'GeoPackage exported', statusMsg, meta);
    } catch (cause) {
      if (alive) {
        errorMsg =
          webReadOnly && typeof formatWebDownloadFeedback === 'function'
            ? formatWebDownloadFeedback(cause, 'GeoPackage (.gpkg) download')
            : `GeoPackage (.gpkg) export failed: ${formatError(cause)}`;
        notifications.error('GeoPackage export failed', errorMsg, meta);
      }
    } finally {
      if (alive) {
        gpkgExporting = false;
        setBusyState(loading || mutating || (typeof kmlExporting !== 'undefined' && kmlExporting));
      }
    }
  }

  async function exportKmlShortcut(opts: { placeName: string; descriptionField: string; openAfterExport: boolean }) {
    if (!contextId || kmlExporting || gpkgExporting || mutating || loading) return;
    const webReadOnly = typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY;
    const meta = { category: 'entry' as const, source: '3D Map', contextTag: project || undefined };
    [kmlExporting, errorMsg, statusMsg] = [true, '', ''];
    setBusyState(true);
    try {
      const defaultDirectory =
        extractParentDirectory(gpkgDestPath) || extractParentDirectory(payload?.projectPath) || undefined;
      const result = await runOneStepKmlExport({
        contextId,
        project,
        su,
        isWebReadOnly: webReadOnly,
        placeName: opts.placeName,
        descriptionField: opts.descriptionField,
        defaultDirectory,
        openAfterExport: opts.openAfterExport,
        port: {
          getPreferences: (cid) => SpatialService.GetGoogleEarthPreferences(cid),
          getDescriptionFields: (cid) => SpatialService.GetGoogleEarthDescriptionFields(cid),
          getExportReview: (cid, req) => SpatialService.GetGoogleEarthKMLExportReview(cid, req),
          exportReviewedKML: (cid, req) => SpatialService.ExportReviewedGoogleEarthKML(cid, req),
          chooseSaveFile: chooseSpatialSaveFile,
          openFile: onOpenKmlFile,
        },
      });
      if (!alive || result.status === 'cancelled') return;
      kmlOutcome = result;
      if (result.status === 'exported') {
        statusMsg = webReadOnly
          ? `Downloaded Google Earth KML (${result.placemarkCount} placemarks).`
          : `Exported ${result.placemarkCount} Google Earth placemarks to ${result.path}.${result.note ? ` ${result.note}` : ''}`;
        notifications.success(
          webReadOnly ? 'Google Earth KML downloaded' : 'Google Earth KML exported',
          statusMsg,
          meta
        );
      } else {
        errorMsg = result.errorMessage || 'Google Earth KML export failed.';
        notifications.error('Google Earth KML export failed', errorMsg, meta);
      }
    } catch (cause) {
      if (alive) {
        errorMsg =
          webReadOnly && typeof formatWebDownloadFeedback === 'function'
            ? formatWebDownloadFeedback(cause, 'Google Earth KML download')
            : `Google Earth KML export failed: ${formatError(cause)}`;
        notifications.error('Google Earth KML export failed', errorMsg, meta);
      }
    } finally {
      if (alive) {
        kmlExporting = false;
        setBusyState(loading || mutating || gpkgExporting);
      }
    }
  }

  function saveGoogleHybridSettings(next: geoOps.GoogleHybridConfig) {
    const normalized: geoOps.GoogleHybridConfig = {
      tileUrlTemplate: (next.tileUrlTemplate ?? '').trim(),
      apiKey: (next.apiKey ?? '').trim(),
    };
    googleHybridConfig = normalized;
    geoOps.saveGoogleHybridConfig(normalized);
    if (basemap === 'google-hybrid') {
      stageRef?.setBasemap('google-hybrid', normalized);
    }
  }

  function applyBasemapFromTab(nextBasemap: geoOps.MapBasemapId) {
    basemap = nextBasemap;
    stageRef?.setBasemap(nextBasemap, $state.snapshot(googleHybridConfig));
  }

  function applyVisibilityFromTab(nextVisibility: geoOps.MapLayerVisibility) {
    visibility = { ...nextVisibility };
    stageRef?.setVisibility($state.snapshot(nextVisibility), { wmsLayer });
  }

  async function loadBgcMapSyncStatus() {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (typeof SpatialService?.GetBGCMapSyncStatus !== 'function') return;
    const gen = ++syncStatusGeneration;
    bgcSyncLoading = true;
    bgcSyncError = '';
    try {
      const status = await SpatialService.GetBGCMapSyncStatus();
      if (!alive || gen !== syncStatusGeneration) return;
      bgcSyncStatus = status;
      if (!bgcSyncUrl.trim() && status?.defaultSourceUrl) {
        bgcSyncUrl = status.defaultSourceUrl;
      }
    } catch (cause) {
      if (alive && gen === syncStatusGeneration) {
        bgcSyncError = `Could not check BGC base map status: ${formatError(cause)}`;
      }
    } finally {
      if (alive && gen === syncStatusGeneration) {
        bgcSyncLoading = false;
      }
    }
  }

  async function syncLatestBgcMap(sourceUrl: string, expectedSha256: string) {
    if (typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY) return;
    if (bgcSyncBusy || typeof SpatialService?.SyncLatestBGCMap !== 'function') return;
    const trimmedUrl = sourceUrl.trim();
    const trimmedSha = expectedSha256.trim();
    const meta = { category: 'entry' as const, source: '3D Map', contextTag: project || undefined };
    if (!trimmedUrl) {
      bgcSyncError = 'Enter an HTTPS source URL for the provincial BGC v13 map before syncing.';
      notifications.error('BGC map URL required', bgcSyncError, meta);
      return;
    }
    [bgcSyncBusy, bgcSyncError, errorMsg, statusMsg] = [true, '', '', ''];
    setBusyState(true);
    try {
      const res = await SpatialService.SyncLatestBGCMap(trimmedUrl, trimmedSha);
      if (!alive || !res) return;
      bgcLastSyncResult = res;
      if (res.status) bgcSyncStatus = res.status;
      if (res.sourceUrl) bgcSyncUrl = res.sourceUrl;
      stageRef?.evictPMTilesCache(res.archiveName || 'bc-bgc-v13.pmtiles');
      bgcTileRevision = res.sha256 ? res.sha256.slice(0, 12) : String(Date.now());
      let nextManifest = geoOps.buildUpdatedManifestAfterBGCSync(payload?.manifest, res);
      if (typeof SpatialService.GetPMTilesManifest === 'function') {
        try {
          const freshManifest = await SpatialService.GetPMTilesManifest();
          if (alive && freshManifest?.archives) nextManifest = freshManifest;
        } catch {
          // Keep locally derived manifest from sync result
        }
      }
      if (!alive) return;
      if (payload) payload = { ...payload, manifest: nextManifest };
      pmtilesArchiveWarning = summarizePMTilesManifestWarnings(nextManifest) ?? '';
      stageRef?.reloadBgcLayer(bgcTileRevision);
      statusMsg = `Synced BGC base map (${geoOps.formatMapByteSize(res.sizeBytes)}, z${res.minZoom}..${res.maxZoom}) and reloaded the map live.`;
      notifications.success('BGC base map updated', statusMsg, meta);
    } catch (cause) {
      if (alive) {
        const msg = `BGC base map sync failed: ${formatError(cause)}`;
        [bgcSyncError, errorMsg] = [msg, msg];
        notifications.error('BGC base map sync failed', msg, meta);
      }
    } finally {
      if (alive) {
        bgcSyncBusy = false;
        setBusyState(loading || mutating || gpkgExporting);
      }
    }
  }

  async function handleCommittedAOI(msg: string, activated: boolean) {
    statusMsg = msg;
    if (activated) await onContextChanged?.();
    else await loadWorkbenchData();
  }

  function handleStartDrawMode(mode: DrawToolMode) {
    stageRef?.setDrawMode(drawState.mode === mode ? 'idle' : mode);
  }

  function handleSeedViewportBBox(bbox: RectangleBBox): boolean {
    if (!stageRef) return false;
    stageRef.loadRectangleBBox(bbox, { replaceSelection: true });
    return true;
  }

  function handleClearDraw() {
    stageRef?.clearDrawShapes();
    aoiPolygons = [];
    aoiPreview = null;
    aoiFilterActive = false;
  }

  onMount(() => {
    googleHybridConfig = geoOps.loadGoogleHybridConfig();
    unregisterBoundsGetter = geoOps.registerActiveGeospatialBoundsGetter(() => stageRef?.getMapBounds() ?? null);
    void loadWorkbenchData();
    if (!IS_WEB_READONLY) {
      void loadBgcMapSyncStatus();
    }
  });

  onDestroy(() => {
    alive = false;
    if (autoInspectTimer !== null) {
      clearTimeout(autoInspectTimer);
      autoInspectTimer = null;
    }
    unregisterBoundsGetter?.();
    unregisterBoundsGetter = null;
    [loadGeneration, qaGeneration, inspectorGeneration, syncStatusGeneration] = [
      loadGeneration + 1,
      qaGeneration + 1,
      inspectorGeneration + 1,
      syncStatusGeneration + 1,
    ];
    setBusyState(false);
  });
</script>

<section
  class="geospatial-workbench geospatial-workbench--fullbleed"
  data-tour="geospatial-workbench-root"
  data-plot-count={flatGeobufCount}
  aria-label="3D Map"
>
  <SharedMapStage
    bind:this={stageRef}
    plots={stagePlots}
    activePlotNumber={selectedPlot?.plotNumber ?? ''}
    matchedPlotNumbers={aoiMatchedSet.size > 0 ? aoiMatchedSet : null}
    isFiltered={IS_WEB_READONLY && aoiFilterActive && aoiMatchedSet.size > 0}
    utmVectors={stageUtmVectors}
    manifest={payload?.manifest ?? null}
    pmtilesBaseUrl={webPmtilesBaseUrl}
    bgcCacheVersion={bgcTileRevision}
    {googleHybridConfig}
    isWebMode={IS_WEB_READONLY}
    showAdminBoundaries={true}
    showWmsOverlay={true}
    showDiscrepancyVectors={true}
    show3DTilt={true}
    {distinctZones}
    bind:zoneFilter
    bind:plotSearch
    applySelectionLabel={IS_WEB_READONLY ? 'Filter Map to Selection' : 'Assign to SU...'}
    exportLabel={IS_WEB_READONLY ? 'Download KML / .gpkg' : 'Export KML / .gpkg'}
    exportDisabled={loading || mutating || gpkgExporting || kmlExporting || !contextId}
    refreshing={loading}
    initialBounds={initialView.initialBounds}
    initialCenter={initialView.initialCenter}
    initialZoom={initialView.initialZoom}
    deferInitialFit={loading || !payload}
    deferEngineMount={payload === null && !errorMsg}
    onSelectPlot={handleSelectMapPlot}
    onEnrichPin={enrichDroppedPin}
    onDrawStateChange={handleDrawStateChange}
    onApplySelection={handleApplyDrawSelection}
    onWarmDesktopBgcCache={warmDesktopBgcCache}
    onOpenOfflineSync={() => openToolSheet('layers')}
    onOpenCustomTiles={() => openToolSheet('layers', { expandCustom: true })}
    onExport={() => openToolSheet('export')}
    onRefresh={() => void loadWorkbenchData()}
    onStateSync={handleStageStateSync}
    onWarning={handleStageWarning}
    onError={handleStageError}
  >
    {#snippet alertOverlay()}
      {#if pmtilesArchiveWarning}
        <div class="vmo-stage-warning" role="alert" data-pmtiles-fallback-warning>
          {pmtilesArchiveWarning}
        </div>
      {/if}
    {/snippet}

    {#snippet rightOverlay()}
      <GeospatialSidebarDrawer
        {contextId}
        {project}
        {su}
        {zoneFilter}
        boundingBox={payload?.boundingBox ?? null}
        {plotPoints}
        bind:drawerOpen
        bind:activePanel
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
        {drawState}
        bind:aoiPolygons
        bind:aoiTargetMode
        bind:aoiSUName
        bind:aoiSiteUnit
        bind:aoiPreview
        {aoiFilterActive}
        {selectedPlot}
        {selectedSuggestion}
        {suggestionBusy}
        plotSummary={selectedPlotSummary}
        {plotSummaryBusy}
        {filteredPoints}
        {qaReport}
        bind:qaSelectedPlots
        {qaCoordinateDiagnosticRows}
        {qaIssueCount}
        bind:gpkgDestPath
        {gpkgExporting}
        {gpkgOutcome}
        {kmlExporting}
        {kmlOutcome}
        {loading}
        {mutating}
        {onOpenPlot}
        onInspectPlot={(pt) => void inspectPlotPin(pt, true, true)}
        getViewportBounds={() => stageRef?.getMapBounds() ?? null}
        onStartDrawMode={handleStartDrawMode}
        onSeedViewportBBox={handleSeedViewportBBox}
        onClearDraw={handleClearDraw}
        onRunMutation={runMutation}
        onPushError={pushGeoError}
        onCommittedAOI={handleCommittedAOI}
        onLoadBatchAuditQA={loadBatchAuditQA}
        onApplyStamp={applyAuto1SpatialStamp}
        onSelectBasemap={applyBasemapFromTab}
        onUpdateVisibility={applyVisibilityFromTab}
        onSaveGoogleHybridConfig={saveGoogleHybridSettings}
        onRefreshBgcSyncStatus={loadBgcMapSyncStatus}
        onSyncLatestBgcMap={syncLatestBgcMap}
        onExportGpkg={exportGeoPackageShortcut}
        onExportKml={exportKmlShortcut}
        {onOpenKmlFile}
        onToggleAoiFilter={(active) => {
          aoiFilterActive = active;
        }}
      />
    {/snippet}
  </SharedMapStage>
</section>

<style>
  .geospatial-workbench--fullbleed {
    position: relative;
    flex: 1 1 0%;
    width: 100%;
    height: 100%;
    min-height: 0;
    overflow: hidden;
  }
  .geospatial-workbench :global(.wb-gpkg-grid) {
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
  }
  .geospatial-workbench :global(.wb-tool-sheet-head) {
    background: var(--vpro-navy);
    border-bottom: 2px solid var(--vpro-gold);
  }
  @media (max-width: 960px) {
    .geospatial-workbench :global(.wb-tool-sheet) {
      width: min(320px, calc(100vw - 76px));
    }
  }
</style>
