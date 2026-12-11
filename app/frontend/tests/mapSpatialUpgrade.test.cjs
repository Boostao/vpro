const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const { componentFunctions, loadTypeScript, serverComponent, srcPath } = require('./svelteTestHelpers.cjs');

const wb = loadTypeScript('spatial/geospatialWorkbench.ts');
const quickSummary = loadTypeScript('spatial/plotQuickSummary.ts');
const exportDialogs = loadTypeScript('spatial/spatialExportDialogs.ts');
const overlayTypes = loadTypeScript('spatial/overlays/overlayTypes.ts');
const iconsProxy = new Proxy({}, { get: () => () => {} });
const plain = (value) => JSON.parse(JSON.stringify(value));

test('MapLayersPopover renders full basemap names without clipping and keeps zero emojis', () => {
  const src = readFileSync(srcPath('spatial/overlays/MapLayersPopover.svelte'), 'utf8');
  const compiled = compile(src, { filename: 'MapLayersPopover.svelte', generate: 'client' });
  assert.equal(compiled.warnings.length, 0);
  assert.equal(/[\p{Extended_Pictographic}]/u.test(src), false);

  // Scoped CSS prevents Google Hybrid / Satellite Hybrid truncation in the basemap picker
  assert.match(compiled.css.code, /white-space:\s*normal/);
  assert.match(compiled.css.code, /text-overflow:\s*clip/);

  const PopoverSSR = serverComponent(src, 'spatial/overlays/MapLayersPopover.svelte', {
    '@lucide/svelte': iconsProxy,
    './overlayTypes': overlayTypes,
  });
  const html = render(PopoverSSR, {
    props: {
      open: true,
      basemaps: wb.MAP_BASEMAP_OPTIONS,
      activeBasemapId: 'esri-hybrid',
      visibility: { ...wb.INITIAL_LAYER_VISIBILITY },
      opacity: { ...wb.INITIAL_LAYER_OPACITY },
      onSelectBasemap() {},
      onVisibilityChange() {},
      onOpacityChange() {},
    },
  }).body;

  assert.match(html, /Google Hybrid/);
  assert.match(html, /Satellite Hybrid/);
  assert.match(html, /BC Roads &amp; FSRs/);
  assert.match(html, /vmo-swatch-badge/);
});

test('GeospatialWorkbench deduplicates live-BGC unavailable notices (top-left stage banner only, zero duplicate toast)', () => {
  const { createNotificationController } = loadTypeScript('shell/notificationService.svelte.ts', {
    'svelte/store': require('svelte/store'),
  });
  const notifications = createNotificationController({ schedule: () => 0, cancelSchedule: () => {} });

  const host = componentFunctions('spatial/GeospatialWorkbench.svelte', ['handleStageWarning'], {
    project: 'Sample',
    wmsOfflineWarning: '',
    mapRenderWarning: '',
    notifications,
  });

  const msg = 'Live BGC v13 map service is unavailable. Showing the built-in offline BGC overview layer.';
  host.actions.handleStageWarning(msg);
  host.actions.handleStageWarning(msg);

  const snap = notifications.getSnapshot();
  assert.equal(snap.entries.length, 1, 'Warning should be logged once in notification history');
  assert.equal(snap.toasts.length, 0, 'Live BGC banner warning must NOT spawn a duplicate floating toast');
  assert.equal(snap.entries[0].message, msg);

  const stageSrc = readFileSync(srcPath('spatial/SharedMapStage.svelte'), 'utf8');
  assert.match(stageSrc, /data-stage-warning-banner/);
  assert.match(stageSrc, /data-stage-retry-live-bgc/);
  assert.match(stageSrc, /export function retryLiveBgc/);
});

test('plotQuickSummary groups vegetation by BEC stratum, caps fallback totals at 99%, formats dates/covers, and renders in Plot Inspector', () => {
  const rawRecords = [
    { id: 1, plotNumber: '00337', species: 'TSUGHET', cover1: 45, cover2: 40, cover3: 30, cover4: 12, cover5: 8 },
    { id: 2, plotNumber: '00337', species: 'ABIEAMA', totalA: 25, cover4: 5 },
    { id: 3, plotNumber: '00337', species: 'MENZFER', cover4: 20, cover5: 15 },
    { id: 4, plotNumber: '00337', species: 'OPLOHOR', cover6: 18.5 },
    { id: 5, plotNumber: '00337', species: 'MITENUD', cover6: 0.05 },
    { id: 6, plotNumber: '00337', species: 'HYLOSPL', cover7: 55 },
  ];
  const bundle = {
    header: {
      plotNumber: '00337',
      zone: 'CWH',
      subZone: 'vm1',
      siteSeries: '01',
      moistureRegime: '4',
      nutrientRegime: 'C',
      elevation: 420,
      slope: 18,
      aspect: 215,
      date: '2000-09-19 00:00:00',
      surveyor: 'W. MacKenzie',
      fieldNotes: 'Old-growth hemlock-amabilis fir bench.',
      strataCoverTree: 72,
      strataCoverShrub: 38,
      strataCoverHerb: 22,
      strataCoverMoss: 65,
    },
    vegetation: {
      available: true,
      reason: '',
      records: rawRecords,
    },
  };

  const summary = quickSummary.buildPlotQuickSummary(bundle, {
    plotNumber: '00337',
    lat: 54.4,
    lon: -130.28,
    siteUnit: 'CWHvm1/01',
    fieldBgc: 'CWHvm1',
  });

  assert.equal(summary.plotNumber, '00337');
  assert.equal(summary.fieldBgc, 'CWHvm1');
  assert.equal(summary.siteSeries, '01');
  assert.equal(summary.date, '2000-09-19', 'Trailing midnight timestamp must be stripped');
  assert.equal(summary.surveyor, 'W. MacKenzie');
  assert.equal(summary.moistureRegime, '4');
  assert.equal(summary.nutrientRegime, 'C');
  assert.equal(summary.speciesCount, 6);

  // Raw record cover fields must never be mutated when capping summed fallback totals at 99%
  assert.equal(rawRecords[0].cover1, 45);
  assert.equal(rawRecords[0].cover2, 40);
  assert.equal(rawRecords[0].cover3, 30);

  const byKey = Object.fromEntries(summary.strata.map((s) => [s.key, s]));
  assert.equal(byKey.tree.entries[0].species, 'TSUGHET');
  assert.equal(byKey.tree.entries[0].coverValue, 99, 'Summed fallback TotalA must cap at 99%');
  assert.equal(byKey.tree.entries[0].coverDisplay, '99%');
  assert.equal(byKey.tree.entries[1].species, 'ABIEAMA');
  assert.equal(byKey.tree.entries[1].coverDisplay, '25%');

  assert.equal(byKey.shrub.entries[0].species, 'MENZFER');
  assert.equal(byKey.shrub.entries[0].coverDisplay, '35%');
  assert.equal(byKey.shrub.entries[1].species, 'TSUGHET');
  assert.equal(byKey.shrub.entries[1].coverDisplay, '20%');

  assert.equal(byKey.herb.entries[0].species, 'OPLOHOR');
  assert.equal(byKey.herb.entries[0].coverDisplay, '18.5%');
  assert.equal(byKey.herb.entries[1].species, 'MITENUD');
  assert.equal(byKey.herb.entries[1].coverDisplay, '+', 'Trace covers format cleanly as +');

  assert.equal(byKey.moss.entries[0].species, 'HYLOSPL');
  assert.equal(byKey.moss.entries[0].coverDisplay, '55%');

  // SpatialPlotInspectorTab SSR renders Site & Vegetation summary alongside Open in FS882 Editor
  const inspSrc = readFileSync(srcPath('spatial/SpatialPlotInspectorTab.svelte'), 'utf8');
  assert.equal(compile(inspSrc, { filename: 'SpatialPlotInspectorTab.svelte', generate: 'client' }).warnings.length, 0);
  assert.equal(/[\p{Extended_Pictographic}]/u.test(inspSrc), false);
  const InspectorSSR = serverComponent(inspSrc, 'spatial/SpatialPlotInspectorTab.svelte', {
    './plotQuickSummary': quickSummary,
  });
  const html = render(InspectorSSR, {
    props: {
      selectedPlot: {
        index: 0,
        plotNumber: '00337',
        lat: 54.4,
        lon: -130.28,
        hasUtm: false,
        utmDerivedLon: null,
        utmDerivedLat: null,
        divergenceMeters: 0,
        divergenceFlagged: false,
        longitudeFlipped: false,
        elevation: 420,
        slope: 18,
        aspect: 215,
        zone: 'CWH',
        subZone: 'vm1',
        fieldBgc: 'CWHvm1',
        gisBgc: 'CWHvm1',
        bgcMismatch: false,
        siteUnit: 'CWHvm1/01',
        ecosection: 'NCF',
        fsRegionDistrict: 'RSK.DKM',
      },
      plotSummary: summary,
      filteredPoints: [],
      onOpenPlot() {},
      onInspectPlot() {},
    },
  }).body;

  assert.match(html, /Open in FS882 Editor/);
  assert.match(html, /data-plot-site-summary/);
  assert.match(html, /data-plot-veg-summary/);
  assert.match(html, /W\. MacKenzie/);
  assert.match(html, /2000-09-19/);
  assert.match(html, /Old-growth hemlock-amabilis fir bench\./);
  assert.match(html, /TSUGHET/);
  assert.match(html, /MENZFER/);
  assert.match(html, /OPLOHOR/);
  assert.match(html, /HYLOSPL/);
});

test('1-step Map KML export uses native Save dialog, supports Export & Open, handles cancel/web, and eliminates Unix placeholders', async () => {
  // Zero Unix "/path/to/plots.*" placeholders anywhere in spatial/
  for (const rel of [
    'spatial/SpatialGpkgExportPanel.svelte',
    'spatial/SpatialKmlExportCard.svelte',
    'spatial/GoogleEarthKmlSection.svelte',
    'spatial/GoogleEarthReview.svelte',
  ]) {
    const src = readFileSync(srcPath(rel), 'utf8');
    assert.doesNotMatch(src, /\/path\/to\/plots\.(?:kml|gpkg)/i, `${rel} must not contain Unix /path/to placeholder`);
    assert.equal(/[\p{Extended_Pictographic}]/u.test(src), false, `${rel} must contain zero emojis`);
  }

  // Scope-aware default filenames and place names
  assert.equal(exportDialogs.buildDefaultKmlFilename('Sample', 'None'), 'Sample_plots.kml');
  assert.equal(exportDialogs.buildDefaultKmlFilename('Sample', 'SIBEC_Units'), 'Sample_SIBEC_Units_plots.kml');
  assert.equal(exportDialogs.buildDefaultGpkgFilename('Sample', 'SIBEC_Units'), 'Sample_SIBEC_Units_plots.gpkg');
  assert.equal(exportDialogs.buildDefaultKmlPlaceName('Sample', 'SIBEC_Units'), 'Sample (SIBEC_Units)');
  assert.equal(exportDialogs.buildDefaultKmlPlaceName('Sample', 'None'), 'Sample');

  // 1. Desktop cancel returns status=cancelled without calling export RPCs
  let exportCalled = 0;
  const cancelled = await exportDialogs.runOneStepKmlExport({
    contextId: 'ctx-1',
    project: 'Sample',
    su: 'CoastSU',
    isWebReadOnly: false,
    port: {
      getPreferences: async () => ({ values: { descriptionField: 'PlotRepresenting', title: '' } }),
      getDescriptionFields: async () => ({ fields: [{ name: 'PlotNumber' }, { name: 'PlotRepresenting' }] }),
      chooseSaveFile: async () => '',
      getExportReview: async () => {
        exportCalled += 1;
        return null;
      },
      exportReviewedKML: async () => {
        exportCalled += 1;
        return null;
      },
    },
  });
  assert.equal(cancelled.status, 'cancelled');
  assert.equal(exportCalled, 0);

  // 2. Desktop Export & Open in Google Earth runs review + export + opener in 1 step
  const openedPaths = [];
  let capturedSaveOpts = null;
  let capturedExportReq = null;
  const exported = await exportDialogs.runOneStepKmlExport({
    contextId: 'ctx-1',
    project: 'Sample',
    su: 'CoastSU',
    isWebReadOnly: false,
    openAfterExport: true,
    defaultDirectory: 'C:\\Data\\exports',
    port: {
      getPreferences: async () => ({ values: { descriptionField: 'PlotRepresenting', title: '' } }),
      getDescriptionFields: async () => ({ fields: [{ name: 'PlotNumber' }, { name: 'PlotRepresenting' }] }),
      chooseSaveFile: async (opts) => {
        capturedSaveOpts = opts;
        return 'C:\\Data\\exports\\Sample_CoastSU';
      },
      getExportReview: async (_cid, json) => {
        const parsed = JSON.parse(json);
        return {
          approvalHash: 'a'.repeat(64),
          kmlSHA256: 'b'.repeat(64),
          review: {
            descriptionField: parsed.descriptionField,
            title: parsed.title,
            placemarkCount: 14,
            byteCount: 4096,
            kml: '<kml/>',
          },
        };
      },
      exportReviewedKML: async (_cid, json) => {
        capturedExportReq = JSON.parse(json);
        return {
          status: 'published',
          requestedDestination: capturedExportReq.destination,
          path: capturedExportReq.destination,
          sha256: 'b'.repeat(64),
          errorMessage: '',
        };
      },
      openFile: async (filePath) => {
        openedPaths.push(filePath);
        return true;
      },
    },
  });
  assert.equal(capturedSaveOpts.defaultExt, '.kml');
  assert.equal(capturedSaveOpts.directory, 'C:\\Data\\exports');
  assert.equal(capturedExportReq.destination, 'C:\\Data\\exports\\Sample_CoastSU.kml');
  assert.equal(exported.status, 'exported');
  assert.equal(exported.placemarkCount, 14);
  assert.equal(exported.opened, true);
  assert.deepEqual(openedPaths, ['C:\\Data\\exports\\Sample_CoastSU.kml']);

  // 3. Web read-only mode skips desktop file dialog and triggers direct KML download
  let desktopPickerUsed = false;
  const webExported = await exportDialogs.runOneStepKmlExport({
    contextId: 'ctx-web',
    project: 'BECMaster',
    su: 'None',
    isWebReadOnly: true,
    openAfterExport: true,
    port: {
      chooseSaveFile: async () => {
        desktopPickerUsed = true;
        return '';
      },
      getExportReview: async () => ({
        approvalHash: 'c'.repeat(64),
        kmlSHA256: 'd'.repeat(64),
        review: { descriptionField: 'PlotNumber', title: 'BECMaster', placemarkCount: 3, byteCount: 512, kml: '<kml/>' },
      }),
      exportReviewedKML: async (_cid, json) => {
        const req = JSON.parse(json);
        return { status: 'published', requestedDestination: req.destination, path: req.destination, sha256: 'd'.repeat(64), errorMessage: '' };
      },
    },
  });
  assert.equal(desktopPickerUsed, false);
  assert.equal(webExported.status, 'exported');
  assert.equal(webExported.opened, false);
  assert.match(webExported.path, /\.kml$/);
});

test('SpatialKmlExportCard and SpatialGpkgExportPanel render scope pill, native Browse button, and desktop vs web actions', () => {
  const kmlSrc = readFileSync(srcPath('spatial/SpatialKmlExportCard.svelte'), 'utf8');
  const gpkgSrc = readFileSync(srcPath('spatial/SpatialGpkgExportPanel.svelte'), 'utf8');
  assert.equal(compile(kmlSrc, { filename: 'SpatialKmlExportCard.svelte', generate: 'client' }).warnings.length, 0);
  assert.equal(compile(gpkgSrc, { filename: 'SpatialGpkgExportPanel.svelte', generate: 'client' }).warnings.length, 0);

  const KmlDesktopSSR = serverComponent(kmlSrc, 'spatial/SpatialKmlExportCard.svelte', {
    '@lucide/svelte': iconsProxy,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './spatialExportDialogs': exportDialogs,
  });
  const desktopKmlHtml = render(KmlDesktopSSR, {
    props: { contextId: 'ctx-1', project: 'Sample', su: 'CoastSU', plotCount: 37 },
  }).body;
  assert.match(desktopKmlHtml, /data-kml-export-panel/);
  assert.match(desktopKmlHtml, /Site Unit: CoastSU \(37 plots\)/);
  assert.match(desktopKmlHtml, /Export KML\.\.\./);
  assert.match(desktopKmlHtml, /Export &amp; Open in Google Earth/);

  const KmlWebSSR = serverComponent(kmlSrc, 'spatial/SpatialKmlExportCard.svelte', {
    '@lucide/svelte': iconsProxy,
    '../web/runtimeMode': { IS_WEB_READONLY: true },
    './spatialExportDialogs': exportDialogs,
  });
  const webKmlHtml = render(KmlWebSSR, {
    props: { contextId: 'ctx-web', project: 'BECMaster', su: 'None', plotCount: 120 },
  }).body;
  assert.match(webKmlHtml, /Project: BECMaster \(120 plots\)/);
  assert.match(webKmlHtml, /Download KML \(\.kml\)/);
  assert.doesNotMatch(webKmlHtml, /Export &amp; Open in Google Earth/);

  const GpkgDesktopSSR = serverComponent(gpkgSrc, 'spatial/SpatialGpkgExportPanel.svelte', {
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './spatialExportDialogs': exportDialogs,
  });
  const gpkgHtml = render(GpkgDesktopSSR, {
    props: { project: 'Sample', su: 'None', gpkgDestPath: '', onExport() {}, onClose() {} },
  }).body;
  assert.match(gpkgHtml, /data-gpkg-browse-btn/);
  assert.match(gpkgHtml, /Browse\.\.\./);
  assert.match(gpkgHtml, /Choose a destination \.gpkg file\.\.\./);
});

test('GeospatialWorkbench focusPlotNumber flies smoothly to target plot, clears blocking filters, and loads cached Site & Veg summary', async () => {
  const { createNotificationController } = loadTypeScript('shell/notificationService.svelte.ts', {
    'svelte/store': require('svelte/store'),
  });
  const notifications = createNotificationController({ schedule: () => 0, cancelSchedule: () => {} });

  const flyCalls = [];
  let bundleFetchCount = 0;
  const cache = new Map();
  const samplePts = [
    { plotNumber: '00337', lat: 53.9171, lon: -122.7497, zone: 'SBS', fieldBgc: 'SBSmk1', gisBgc: 'SBSmk1', siteUnit: 'SBSmk1/01' },
    { plotNumber: '108050', lat: 48.4284, lon: -123.3656, zone: 'CDF', fieldBgc: 'CDFmm', gisBgc: 'CDFmm', siteUnit: 'CDFmm/01' },
  ];

  const host = componentFunctions('spatial/GeospatialWorkbench.svelte', ['applyFocusPlotIfNeeded', 'inspectPlotPin'], {
    contextId: 'ctx-focus',
    project: 'Sample',
    alive: true,
    initialFitDone: false,
    lastFocusedKey: '',
    zoneFilter: 'SBS',
    plotSearch: '00337',
    activePanel: 'layers',
    drawerOpen: false,
    selectedPlot: null,
    selectedSuggestion: null,
    suggestionBusy: false,
    selectedPlotSummary: null,
    plotSummaryBusy: false,
    inspectorGeneration: 0,
    plotSummaryCache: cache,
    geoOps: wb,
    buildPlotQuickSummary: quickSummary.buildPlotQuickSummary,
    notifications,
    stageRef: {
      flyToPlot(plotNumber, zoom) {
        flyCalls.push({ plotNumber, zoom });
        return true;
      },
    },
    SpatialService: {
      async SuggestSpatialAttributes() {
        return { gisBgc: 'CDFmm', zoneName: 'Coastal Douglas-fir', utmZone: 10, utmEasting: 472954, utmNorthing: 5363981 };
      },
    },
    ContextService: {
      async GetPlotBundle(_cid, plotNum) {
        bundleFetchCount += 1;
        return {
          header: { plotNumber: plotNum, zone: 'CDF', subZone: 'mm', siteSeries: '01', date: '2024-06-15 00:00:00', surveyor: 'B. Tremblay' },
          vegetation: { available: true, reason: '', records: [{ id: 1, plotNumber: plotNum, species: 'PSEUMEN', totalA: 55 }] },
        };
      },
    },
  });

  // Focusing plot 108050 clears conflicting SBS filter, flies to zoom 12, opens inspector, and loads Site & Veg summary
  const ok = host.actions.applyFocusPlotIfNeeded('108050', samplePts);
  assert.equal(ok, true);
  assert.equal(host.zoneFilter, '', 'Conflicting zoneFilter must clear so focused plot is visible');
  assert.equal(host.plotSearch, '', 'Conflicting plotSearch must clear so focused plot is visible');
  assert.equal(host.initialFitDone, true);
  assert.equal(host.drawerOpen, true);
  assert.equal(host.activePanel, 'inspector');
  assert.deepEqual(flyCalls, [{ plotNumber: '108050', zoom: 12 }]);

  await new Promise((r) => setTimeout(r, 15));
  assert.equal(bundleFetchCount, 1);
  assert.equal(host.selectedPlotSummary.plotNumber, '108050');
  assert.equal(host.selectedPlotSummary.date, '2024-06-15');
  assert.equal(host.selectedPlotSummary.strata[0].entries[0].species, 'PSEUMEN');

  // Re-inspecting the same plot uses cached PlotQuickSummary (zero redundant GetPlotBundle RPC)
  await host.actions.inspectPlotPin(samplePts[1], false, true);
  assert.equal(bundleFetchCount, 1, 'Repeat plot inspection must reuse cached PlotQuickSummary');

  // Missing-coordinate plot fails gracefully with polite info notice
  const missing = host.actions.applyFocusPlotIfNeeded('NO_COORDS', samplePts);
  assert.equal(missing, false);
  assert.match(notifications.getSnapshot().entries[0].title, /NO_COORDS not on map/);
});
