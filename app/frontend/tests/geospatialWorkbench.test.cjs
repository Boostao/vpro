const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const path = require('node:path');
const { test } = require('node:test');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const { componentFunctions, loadReactiveRuneModule, loadTypeScript, serverComponent, srcPath } = require('./svelteTestHelpers.cjs');

const wb = loadTypeScript('geospatialWorkbench.ts');
const iconsProxy = new Proxy({}, { get: () => () => {} });
const plain = (value) => JSON.parse(JSON.stringify(value));

test('detectSpatialComputeBackend handles missing navigator.gpu, null adapter, device errors, and real WebGPU adapter', async () => {
  const missing = await wb.detectSpatialComputeBackend({});
  assert.equal(missing.backend, 'webgl2-cpu');
  assert.equal(missing.available, false);
  assert.match(missing.fallbackReason, /unavailable/);

  const nullAdapter = await wb.detectSpatialComputeBackend({
    gpu: { requestAdapter: async () => null },
  });
  assert.equal(nullAdapter.backend, 'webgl2-cpu');
  assert.equal(nullAdapter.available, false);

  const thrownDevice = await wb.detectSpatialComputeBackend({
    gpu: {
      requestAdapter: async () => ({
        requestDevice: async () => {
          throw new Error('Vulkan ICD missing');
        },
      }),
    },
  });
  assert.equal(thrownDevice.backend, 'webgl2-cpu');
  assert.match(thrownDevice.fallbackReason, /Vulkan ICD missing/);

  let compiledShaderCode = '';
  let destroyed = false;
  const activeGPU = await wb.detectSpatialComputeBackend({
    gpu: {
      requestAdapter: async () => ({
        info: { vendor: 'AMD', description: 'Radeon Pro' },
        limits: { maxComputeWorkgroupSizeX: 512 },
        requestDevice: async () => ({
          limits: { maxComputeWorkgroupSizeX: 512 },
          createShaderModule: ({ code }) => {
            compiledShaderCode = code;
            return {};
          },
          destroy: () => {
            destroyed = true;
          },
        }),
      }),
    },
  });
  assert.equal(activeGPU.backend, 'webgpu');
  assert.equal(activeGPU.available, true);
  assert.equal(activeGPU.adapterLabel, 'AMD - Radeon Pro');
  assert.equal(activeGPU.maxComputeWorkgroupSizeX, 512);
  assert.equal(destroyed, true);
  assert.match(compiledShaderCode, /@compute @workgroup_size\(64\)/);
  assert.match(compiledShaderCode, /atomicAdd\(&densityBins\[binIdx\], 1u\)/);
});

test('executeSpatialFilterKernel produces deterministic BBOX indices and density bins on CPU fallback', async () => {
  const coords = new Float32Array([
    -122.7497, 53.9171,
    -123.3656, 48.4284,
    -127.1743, 54.7804,
    -115.7666, 49.5097,
  ]);
  const bounds = [-128.0, 53.0, -121.0, 55.5];

  const cpuRes = await wb.executeSpatialFilterKernel(coords, bounds, {
    nav: {},
    gridSize: 8,
  });
  assert.equal(cpuRes.backend, 'webgl2-cpu');
  assert.deepEqual(plain(cpuRes.matchedIndices), [0, 2]);
  assert.equal(cpuRes.matchedCount, 2);
  const totalBins = Array.from(cpuRes.densityGrid).reduce((a, b) => a + b, 0);
  assert.equal(totalBins, 2);
});

test('decodeFlatGeobufPoints decodes Go-generated OGC FlatGeobuf v3 wire fixture and rejects malformed magic', () => {
  const b64Fixture = readFileSync(
    path.join(__dirname, '..', '..', 'testdata', 'wave3-plots-flatgeobuf.b64'),
    'utf8'
  ).trim();

  const plots = wb.decodeFlatGeobufPoints(b64Fixture);
  assert.equal(plots.length, 2);

  assert.equal(plots[0].plotNumber, '00337');
  assert.ok(Math.abs(plots[0].lat - 53.9171) < 1e-6);
  assert.ok(Math.abs(plots[0].lon - -122.7497) < 1e-6);
  assert.ok(Math.abs(plots[0].utmDerivedLat - 53.9182) < 1e-6);
  assert.ok(Math.abs(plots[0].divergenceMeters - 146.4) < 1e-6);
  assert.equal(plots[0].elevation, 615);
  assert.equal(plots[0].fieldBgc, 'ICHvk2');
  assert.equal(plots[0].gisBgc, 'SBSmk1');
  assert.equal(plots[0].bgcMismatch, true);
  assert.equal(plots[0].siteUnit, 'SBSmk1/01');

  assert.equal(plots[1].plotNumber, '108050');
  assert.equal(plots[1].bgcMismatch, false);
  assert.equal(plots[1].siteUnit, 'CDFmm/01');

  assert.throws(
    () => wb.decodeFlatGeobufPoints(new Uint8Array([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12])),
    /Invalid OGC FlatGeobuf v3 magic/
  );
});

test('pointInPolygonRing, materializeWorkbenchPlots, SharedMapStage adapters, and multi-shape AOI OR-union work accurately', async () => {
  const ringA = [
    [-124.0, 53.0],
    [-121.0, 53.0],
    [-121.0, 55.0],
    [-124.0, 55.0],
  ];
  const ringB = [
    [-124.0, 48.0],
    [-122.5, 48.0],
    [-122.5, 49.0],
    [-124.0, 49.0],
  ];
  assert.equal(wb.pointInPolygonRing(-122.7497, 53.9171, ringA), true);
  assert.equal(wb.pointInPolygonRing(-123.3656, 48.4284, ringA), false);
  assert.equal(wb.pointInPolygonRing(-122.7497, 53.9171, [...ringA, ringA[0]]), true);

  const mat = wb.materializeWorkbenchPlots({
    count: 2,
    plotNumber: ['00337', '108050'],
    lon: [-122.7497, -123.3656],
    lat: [53.9171, 48.4284],
    hasUtm: [true, false],
    utmDerivedLon: [-122.752, 0],
    utmDerivedLat: [53.919, 0],
    divergenceMeters: [185.2, 0],
    divergenceFlagged: [true, false],
    longitudeFlipped: [true, false],
    hasElevation: [true, false],
    elevation: [620, 0],
    hasSlope: [false, false],
    slope: [0, 0],
    hasAspect: [false, false],
    aspect: [0, 0],
    zone: ['SBS', 'CDF'],
    subZone: ['mk1', 'mm'],
    fieldBgc: ['ICHvk2', 'CDFmm'],
    gisBgc: ['SBSmk1', 'CDFmm'],
    bgcMismatch: [true, false],
    siteUnit: ['SBSmk1/01', 'CDFmm/01'],
    ecosection: ['NAB', 'SGI'],
    fsRegionDistrict: ['RNO.DPG', 'RSC.DSI'],
  });
  assert.equal(mat.points.length, 2);
  assert.equal(mat.discrepancyVectors.length, 1);
  assert.equal(mat.discrepancyVectors[0].plotNumber, '00337');

  const stagePlots = wb.toMapPlotPoints(mat.points);
  assert.equal(stagePlots.length, 2);
  assert.equal(stagePlots[0].plotNumber, '00337');
  assert.equal(stagePlots[0].gisBgc, 'SBSmk1');
  const stageVectors = wb.toMapUtmVectors(mat.discrepancyVectors);
  assert.equal(stageVectors.length, 1);
  assert.equal(stageVectors[0].flagged, true);

  const bbox = wb.computeViewportBBox({
    getWest: () => -126,
    getSouth: () => 50,
    getEast: () => -120,
    getNorth: () => 56,
  });
  assert.ok(bbox.nwLon > -126 && bbox.seLon < -120 && bbox.nwLat < 56 && bbox.seLat > 50);

  // Multi-shape OR-union deduplicates overlapping matches across shapes
  const rpcCalls = [];
  const unionOut = await wb.fetchAOIPolygonPreview('ctx-multi', [ringA, ringB], mat.points, '', async (cid, req) => {
    rpcCalls.push({ cid, count: req.polygon.length });
    const matches = mat.points.filter((pt) => wb.pointInPolygonRing(pt.lon, pt.lat, req.polygon));
    return {
      contextId: cid,
      project: 'Sample',
      su: 'None',
      totalEvaluated: 2,
      matchedCount: matches.length,
      plotNumbers: matches.map((m) => m.plotNumber),
      plots: matches.map((m) => ({
        plotNumber: m.plotNumber,
        lon: m.lon,
        lat: m.lat,
        fieldBgc: m.fieldBgc,
        gisBgc: m.gisBgc,
        siteUnit: m.siteUnit,
      })),
      boundingBox: [-124, 48, -121, 55],
      approxAreaKm2: 120,
    };
  });
  assert.equal(rpcCalls.length, 2);
  assert.equal(unionOut.cause, null);
  assert.equal(unionOut.res.matchedCount, 2);
  assert.deepEqual(plain(unionOut.res.plotNumbers), ['00337', '108050']);
  assert.ok(unionOut.res.approxAreaKm2 > 1000);
  assert.equal(unionOut.suggested, 'SBSmk1/01');

  const styleOffline = wb.buildMapLibreGeospatialStyle(
    {
      schemaVersion: 1,
      archives: {
        'bc-bgc-v13.pmtiles': {
          name: 'bc-bgc-v13.pmtiles',
          url: '/maps/bc-bgc-v13.pmtiles',
          source: 'extraDir',
          available: true,
          fullResolution: true,
          fallbackOverview: false,
          minZoom: 3,
          maxZoom: 10,
          sizeBytes: 55000000,
        },
      },
      ordered: [],
    },
    {
      ...wb.INITIAL_LAYER_VISIBILITY,
      ecosections: true,
      nrDistricts: false,
      bcOpenMapsWMS: false,
    }
  );
  assert.equal(styleOffline.sources.bc_bgc_pmtiles.url, 'pmtiles:///maps/bc-bgc-v13.pmtiles');
  assert.equal(styleOffline.sources.bc_bgc_pmtiles.maxzoom, 10);
  assert.equal(styleOffline.sources.bc_openmaps_wms, undefined);
});

test('Full-bleed Desktop Shell (.content--fullbleed + auto-collapse Work Space) and GeospatialWorkbench compile cleanly with zero @deck.gl and zero emojis', async () => {
  const wbSource = readFileSync(srcPath('spatial/GeospatialWorkbench.svelte'), 'utf8');
  const drawerSource = readFileSync(srcPath('spatial/GeospatialSidebarDrawer.svelte'), 'utf8');
  const routerSource = readFileSync(srcPath('shell/ShellWorkspaceRouter.svelte'), 'utf8');
  const workspaceCss = readFileSync(srcPath('styles/vpro-workspace.css'), 'utf8');
  const navSource = readFileSync(srcPath('Navigation.svelte'), 'utf8');
  const appSource = readFileSync(srcPath('App.svelte'), 'utf8');

  for (const [name, src] of [
    ['GeospatialWorkbench.svelte', wbSource],
    ['GeospatialSidebarDrawer.svelte', drawerSource],
    ['ShellWorkspaceRouter.svelte', routerSource],
    ['Navigation.svelte', navSource],
    ['App.svelte', appSource],
  ]) {
    const compiled = compile(src, { filename: name, generate: 'client' });
    assert.equal(compiled.warnings.length, 0, `${name} emitted compiler warnings: ${JSON.stringify(compiled.warnings)}`);
  }

  // Zero emojis, zero legacy @deck.gl, zero setStyle in Desktop GeospatialWorkbench
  const emojiRegex = /[\p{Extended_Pictographic}]/u;
  assert.equal(emojiRegex.test(wbSource), false, 'GeospatialWorkbench.svelte must contain zero emojis');
  assert.equal(emojiRegex.test(drawerSource), false, 'GeospatialSidebarDrawer.svelte must contain zero emojis');
  assert.equal(
    emojiRegex.test(readFileSync(srcPath('geospatialWorkbench.ts'), 'utf8')),
    false,
    'geospatialWorkbench.ts must contain zero emojis'
  );
  assert.doesNotMatch(wbSource, /@deck\.gl\//);
  assert.doesNotMatch(wbSource, /\.setStyle\(/);
  assert.doesNotMatch(wbSource, /VITE_|VPRO_/);
  assert.match(wbSource, /<SharedMapStage\b/);
  assert.match(wbSource, /vpro-navy/i);
  assert.match(wbSource, /vpro-gold/i);

  // Full-bleed desktop shell contract
  assert.match(routerSource, /class:content--fullbleed=\{view === 'geospatial-map'\}/);
  assert.match(workspaceCss, /\.content\.content--fullbleed\s*\{[\s\S]*padding:\s*0;[\s\S]*overflow:\s*hidden;/);

  // Auto-collapse Work Space sidebar when navigating into geospatial-map (while remaining toggleable)
  const runtime = await import('svelte/internal/client');
  const uiMod = loadReactiveRuneModule('shell/shellUiController.svelte.ts', {
    './commandPalette': { buildCommandPaletteCatalog: () => [] },
    './helpSystem': { defaultHelpPort: {}, resolveContextualHelpTarget: () => '' },
    './reactiveSession.svelte': { onContextDisposed: () => {} },
  });
  const viewSig = runtime.state('plots');
  let ui;
  const dispose = runtime.effect_root(() => {
    ui = uiMod.createShellUiController({
      read: () => ({
        state: null,
        startupFailure: null,
        view: runtime.get(viewSig),
        editorEntryForm: 'fs882',
        editorPlotNumber: undefined,
        editor: undefined,
        closeState: undefined,
        selected: null,
        page: null,
        offset: 0,
        pageSize: 25,
        profileNavigation: null,
        busy: false,
        editorBusy: false,
        companionPanelBusy: false,
        transitionWorking: false,
        operationBusy: false,
        workbenchDirty: false,
      }),
      patch() {},
      plotReads: { track: (p) => p, cancelAll() {} },
      stateReads: { track: (p) => p, cancelAll() {} },
      bumpPlotRequest() {},
      requestTransition: async () => {},
      navigate() {},
      openProjectMetadata: async () => {},
      switchContext: async () => {},
      reloadPlotsAndHierarchyAfterReset: async () => {},
      reloadCurrentOffsetPlots: async () => {},
    });
  });
  try {
    runtime.flush();
    ui.contextExpanded = true;
    runtime.flush();
    assert.equal(ui.contextExpanded, true);

    runtime.set(viewSig, 'geospatial-map');
    runtime.flush();
    assert.equal(ui.contextExpanded, false, 'Entering geospatial-map must auto-collapse Work Space sidebar');

    // User can still re-expand Work Space with 1 click while staying on geospatial-map
    ui.contextExpanded = true;
    runtime.flush();
    assert.equal(ui.contextExpanded, true);
  } finally {
    dispose();
  }

  // Lazy route in ShellDeferredViews.svelte and Spatial entry in Navigation.svelte
  const { readShellComposite } = require('./svelteTestHelpers.cjs');
  assert.match(readShellComposite(), /import\('\.\.?\/spatial\/GeospatialWorkbench\.svelte'\)/);
  assert.match(navSource, /data-nav-top="Map"/);
  assert.match(navSource, /navigate\('geospatial-map'\)/);

  // SSR render smoke check of GeospatialWorkbench.svelte (starts collapsed showing right icon rail)
  const StubStage = serverComponent(
    `<script lang="ts">let { rightOverlay, alertOverlay } = $props();</script><div data-stub-shared-stage>{#if alertOverlay}{@render alertOverlay()}{/if}{#if rightOverlay}{@render rightOverlay()}{/if}</div>`,
    'StubSharedMapStage.svelte',
    {}
  );
  const DrawerSSR = serverComponent(drawerSource, 'GeospatialSidebarDrawer.svelte', {
    '@lucide/svelte': iconsProxy,
    '../../bindings/github.com/boostao/vpro/app': { SpatialService: {} },
    './geospatialWorkbench': wb,
    './sharedMapStageHelpers': { createEmptyDrawState: () => ({ mode: 'idle', selectionShapeCount: 0, matchedPlotCount: 0, selectionPolygons: [], pins: [], areaKm2: null }) },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });
  const SSRWorkbench = serverComponent(wbSource, 'GeospatialWorkbench.svelte', {
    '../../bindings/github.com/boostao/vpro/app': { SpatialService: {}, ImportExportService: {} },
    './geospatialWorkbench': wb,
    './SharedMapStage.svelte': { default: StubStage },
    './GeospatialSidebarDrawer.svelte': { default: DrawerSSR },
    './sharedMapStageHelpers': { createEmptyDrawState: () => ({ mode: 'idle', selectionShapeCount: 0, matchedPlotCount: 0, selectionPolygons: [], pins: [], areaKm2: null }) },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });
  const html = render(SSRWorkbench, {
    props: { contextId: 'ctx-wave3', project: 'Sample', su: 'None' },
  }).body;
  assert.match(html, /data-tour="geospatial-workbench-root"/);
  assert.match(html, /data-stub-shared-stage/);
  assert.match(html, /data-geospatial-icon-rail/);
  assert.doesNotMatch(html, /data-geospatial-tool-sheet/, 'Right tool sheet must start collapsed by default');
  assert.match(html, /Plot Inspector/);
  assert.match(html, /AOI (?:->|-&gt;) SU/);
  assert.match(html, /Coordinate &amp; BGC Stamp/);
  assert.match(html, /Offline Sync &amp; Settings/);
  assert.match(html, /Export \.gpkg/);
});

test('GeospatialWorkbench wires pin enrichment, silent Desktop z5..z6 BGC warm, plot click auto-open, and Apply AOI auto-open', async () => {
  const preCacheCalls = [];
  let cacheStatus = { tileCount: 0 };
  const host = componentFunctions(
    'spatial/GeospatialWorkbench.svelte',
    ['enrichDroppedPin', 'warmDesktopBgcCache', 'handleSelectMapPlot', 'handleApplyDrawSelection'],
    {
      IS_WEB_READONLY: false,
      alive: true,
      drawerOpen: false,
      activePanel: 'inspector',
      drawState: null,
      aoiPolygons: [],
      plotPoints: [{ plotNumber: '00337', lat: 53.9171, lon: -122.7497, fieldBgc: 'ICHvk2', gisBgc: 'SBSmk1' }],
      navigator: { onLine: true },
      inspectedArgs: null,
      inspectPlotPin(pt, fly, openSheet) {
        host.inspectedArgs = { plotNumber: pt.plotNumber, fly, openSheet };
        if (openSheet) {
          host.activePanel = 'inspector';
          host.drawerOpen = true;
        }
      },
      SpatialService: {
        async SuggestSpatialAttributes(lat, lon) {
          assert.equal(lat, 53.9171);
          assert.equal(lon, -122.7497);
          return {
            gisBgc: 'SBSmk1',
            zoneName: 'Sub-Boreal Spruce',
            ecosection: 'NAB',
            fsRegionDistrict: 'RNO.DPG',
            ntsMapSheet: '093G097',
          };
        },
        async GetBGCTileCacheStatus() {
          return cacheStatus;
        },
        async PreCacheBGCArea(minLon, minLat, maxLon, maxLat, maxZoom) {
          preCacheCalls.push([minLon, minLat, maxLon, maxLat, maxZoom]);
          return { downloaded: 20 };
        },
      },
    }
  );

  // 1. Pin enrichment returns Ecosection, NR District, and BCGS 1:20k sheet
  const enriched = await host.actions.enrichDroppedPin(53.9171, -122.7497);
  assert.deepEqual(plain(enriched), {
    bgcUnit: 'SBSmk1',
    zoneName: 'Sub-Boreal Spruce',
    ecosection: 'NAB',
    district: 'RNO.DPG',
    ntsSheet: '093G097',
  });

  // 2. Silent Desktop BGC warm runs when cache is empty & online
  await host.actions.warmDesktopBgcCache();
  assert.deepEqual(preCacheCalls, [[-139.06, 48.3, -114.05, 60.0, 6]]);

  // Does not re-run when cache already populated
  cacheStatus = { tileCount: 42 };
  await host.actions.warmDesktopBgcCache();
  assert.equal(preCacheCalls.length, 1);

  // 3. Clicking a plot opens right sheet on inspector
  host.actions.handleSelectMapPlot({ plotNumber: '00337', lat: 53.9171, lon: -122.7497 });
  assert.equal(host.drawerOpen, true);
  assert.equal(host.activePanel, 'inspector');

  // 4. Applying draw selection opens right sheet directly on AOI tab
  host.drawerOpen = false;
  const poly = [
    [-123, 53],
    [-122, 53],
    [-122, 54],
  ];
  host.actions.handleApplyDrawSelection({ mode: 'idle', selectionPolygons: [poly] });
  assert.equal(host.drawerOpen, true);
  assert.equal(host.activePanel, 'aoi');
  assert.equal(host.aoiPolygons.length, 1);
});

test('classifyWMSMapError surfaces offline WMS warnings without blocking offline PMTiles', () => {
  assert.equal(wb.classifyWMSMapError({ sourceId: 'bc_openmaps_wms' }, false, false), null);
  assert.match(wb.classifyWMSMapError({}, true, false), /offline.*Offline BGC v13/i);
  assert.match(
    wb.classifyWMSMapError({ sourceId: 'bc_openmaps_wms', error: new Error('Failed to fetch') }, true, true),
    /WMS tile request failed.*Offline map/i
  );
  assert.match(
    wb.classifyWMSMapError(
      { error: { url: 'https://openmaps.gov.bc.ca/geo/pub/ows?service=WMS', message: 'NetworkError' } },
      true,
      true
    ),
    /WMS tile request failed/i
  );
  assert.equal(wb.classifyWMSMapError({ sourceId: 'bc_bgc_pmtiles', error: new Error(' unrelated ') }, true, true), null);
});

test('GeospatialWorkbench removes inline error/warning banners while routing stage warnings and errors to background notifications', () => {
  const wbSource = readFileSync(srcPath('spatial/GeospatialWorkbench.svelte'), 'utf8');
  const lassoSource = readFileSync(srcPath('spatial/SpatialAOILassoTab.svelte'), 'utf8');
  assert.doesNotMatch(wbSource, /\{#if errorMsg\}<div/);
  assert.doesNotMatch(wbSource, /\{#if mapRenderWarning\}<div/);
  assert.doesNotMatch(wbSource, /\{#if wmsOfflineWarning\}<div/);
  assert.match(wbSource, /let errorMsg = \$state\(''\);/);
  assert.match(wbSource, /let mapRenderWarning = \$state\(''\);/);
  assert.match(wbSource, /let wmsOfflineWarning = \$state\(''\);/);
  assert.match(lassoSource, /class="wb-suggestion-box" role="status"/);

  const { createNotificationController } = loadTypeScript('shell/notificationService.svelte.ts', {
    'svelte/store': require('svelte/store'),
  });
  const notifications = createNotificationController({ schedule: () => 0, cancelSchedule: () => {} });
  const host = componentFunctions('GeospatialWorkbench.svelte', ['handleStageWarning', 'handleStageError'], {
    project: 'Sample',
    wmsOfflineWarning: '',
    mapRenderWarning: '',
    notifications,
  });

  host.actions.handleStageWarning('BC OpenMaps WMS imagery is unreachable while offline.');
  host.actions.handleStageError('WebGL unavailable');

  const entries = notifications.getSnapshot().entries;
  assert.equal(entries.length, 2);
  assert.ok(
    entries.every(
      (item) => item.severity === 'warning' && item.category === 'background' && item.source === '3D Map' && item.contextTag === 'Sample'
    )
  );
  assert.match(entries[0].message, /WebGL unavailable/);
  assert.match(entries[1].message, /offline/i);
});

test('buildMapLibreGeospatialStyle generates upgraded zero-key Esri basemaps, BC Gov Topo, legacy aliases, and proxied BC Gov WMS overlays', () => {
  const baseVis = {
    ...wb.INITIAL_LAYER_VISIBILITY,
    ecosections: true,
    nrDistricts: true,
    bcOpenMapsWMS: false,
  };

  // 1. Offline Neutral makes zero external tile requests
  const offlineStyle = wb.buildMapLibreGeospatialStyle(null, baseVis, { basemap: 'offline-neutral' });
  assert.equal(offlineStyle.sources.vpro_basemap_base, undefined);
  assert.equal(offlineStyle.sources.vpro_basemap_reference, undefined);
  assert.ok(offlineStyle.sources.vpro_offline_graticule);
  assert.equal(offlineStyle.layers.find((l) => l.id === 'vpro-ocean-background').paint['background-color'], '#F2F2F2');

  // 2. Light Gray Canvas + Reference labels (legacy 'positron-light' alias preserved)
  const lightStyle = wb.buildMapLibreGeospatialStyle(null, baseVis, { basemap: 'positron-light' });
  assert.deepEqual(plain(lightStyle.sources.vpro_basemap_base.tiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Base/MapServer/tile/{z}/{y}/{x}',
  ]);
  assert.deepEqual(plain(lightStyle.sources.vpro_basemap_reference.tiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Reference/MapServer/tile/{z}/{y}/{x}',
  ]);
  assert.match(lightStyle.sources.vpro_basemap_base.attribution, /Esri/);

  // 3. Dark Gray Canvas + Reference labels (legacy 'positron-dark' alias preserved) with high-contrast dark outlines
  const darkStyle = wb.buildMapLibreGeospatialStyle(null, baseVis, { basemap: 'positron-dark' });
  assert.deepEqual(plain(darkStyle.sources.vpro_basemap_base.tiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Base/MapServer/tile/{z}/{y}/{x}',
  ]);
  assert.deepEqual(plain(darkStyle.sources.vpro_basemap_reference.tiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Reference/MapServer/tile/{z}/{y}/{x}',
  ]);
  assert.equal(darkStyle.layers.find((l) => l.id === 'vpro-ocean-background').paint['background-color'], '#002244');
  assert.equal(darkStyle.layers.find((l) => l.id === 'bgc-subzone-outline').paint['line-color'], '#D8D8D8');
  assert.equal(darkStyle.layers.find((l) => l.id === 'ecosections-outline').paint['line-color'], '#FFFFFF');

  // 4. BC Gov Topographic routes through same-origin Go proxy /maps/bc-proxy/basemap/{z}/{y}/{x}
  const bcTopoStyle = wb.buildMapLibreGeospatialStyle(null, baseVis, { basemap: 'bc-gov-topo' });
  assert.deepEqual(plain(bcTopoStyle.sources.vpro_basemap_base.tiles), ['/maps/bc-proxy/basemap/{z}/{y}/{x}']);
  assert.match(bcTopoStyle.sources.vpro_basemap_base.attribution, /Government of British Columbia/);
  assert.equal(bcTopoStyle.sources.vpro_basemap_reference, undefined);

  // 5. Satellite Imagery uses Esri World Imagery
  const satStyle = wb.buildMapLibreGeospatialStyle(null, baseVis, { basemap: 'satellite' });
  assert.deepEqual(plain(satStyle.sources.vpro_basemap_base.tiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}',
  ]);

  // 6. Proxied BC OpenMaps WMS overlays respect custom opacity
  const wmsParks = wb.buildMapLibreGeospatialStyle(
    null,
    { ...baseVis, bcOpenMapsWMS: true },
    { wmsLayer: 'bc-parks', opacity: { bgc: 0.35, admin: 0.6, wms: 0.88 } }
  );
  assert.equal(
    wmsParks.sources.bc_openmaps_wms.tiles[0],
    '/maps/bc-proxy/wms/ows?layers=pub%3AWHSE_TANTALIS.TA_PARK_ECORES_PA_SVW&bbox={bbox-epsg-3857}&width=256&height=256'
  );
  assert.equal(wmsParks.layers.find((l) => l.id === 'bgc-zones-fill').paint['fill-opacity'], 0.35);
  assert.equal(wmsParks.layers.find((l) => l.id === 'ecosections-outline').paint['line-opacity'], 0.6);
  assert.equal(wmsParks.layers.find((l) => l.id === 'nr-districts-outline').paint['line-opacity'], 0.6);
  assert.equal(wmsParks.layers.find((l) => l.id === 'bc-openmaps-wms-layer').paint['raster-opacity'], 0.88);
});

test('applyMapLayerOpacity updates 2-tier BGC, admin, roads, and WMS paint properties smoothly without setStyle', () => {
  const calls = [];
  const presentLayers = new Set([
    'bgc-overview-fill',
    'bgc-overview-outline',
    'bgc-zones-fill',
    'bgc-subzone-outline',
    'ecosections-outline',
    'bc-openmaps-wms-layer',
    'bc-gov-roads-layer',
  ]);
  let setStyleCalls = 0;
  const mockMap = {
    getLayer: (id) => (presentLayers.has(id) ? { id } : undefined),
    setPaintProperty: (id, prop, val) => calls.push([id, prop, val]),
    setStyle: () => {
      setStyleCalls++;
    },
  };

  const applied = wb.applyMapLayerOpacity(mockMap, { bgc: 0.25, admin: 1.4, wms: -0.2, roads: 0.75 });
  assert.equal(setStyleCalls, 0);
  assert.deepEqual(plain(applied), [
    'bgc-overview-fill',
    'bgc-overview-outline',
    'bgc-zones-fill',
    'bgc-subzone-outline',
    'ecosections-outline',
    'bc-openmaps-wms-layer',
    'bc-gov-roads-layer',
  ]);
  assert.deepEqual(calls, [
    ['bgc-overview-fill', 'fill-opacity', 0.25],
    ['bgc-overview-outline', 'line-opacity', 0.29],
    ['bgc-zones-fill', 'fill-opacity', 0.25],
    ['bgc-subzone-outline', 'line-opacity', 0.29],
    ['ecosections-outline', 'line-opacity', 1],
    ['bc-openmaps-wms-layer', 'raster-opacity', 0],
    ['bc-gov-roads-layer', 'raster-opacity', 0.75],
  ]);
});

test('GeospatialWorkbench basemap and overlay tab actions delegate to SharedMapStage zero-setStyle methods', () => {
  const basemapCalls = [];
  const visCalls = [];
  const host = componentFunctions(
    'spatial/GeospatialWorkbench.svelte',
    ['applyBasemapFromTab', 'applyVisibilityFromTab', 'saveGoogleHybridSettings'],
    {
      basemap: 'esri-hybrid',
      visibility: { ...wb.INITIAL_LAYER_VISIBILITY },
      wmsLayer: 'bc-parks',
      googleHybridConfig: { tileUrlTemplate: '', apiKey: '' },
      geoOps: { saveGoogleHybridConfig() {} },
      $state: { snapshot: (v) => v },
      stageRef: {
        setBasemap(id, cfg) {
          basemapCalls.push({ id, cfg });
        },
        setVisibility(vis, opts) {
          visCalls.push({ vis, opts });
        },
      },
    }
  );

  host.actions.applyBasemapFromTab('bc-gov-topo');
  assert.equal(host.basemap, 'bc-gov-topo');
  assert.equal(basemapCalls.length, 1);
  assert.equal(basemapCalls[0].id, 'bc-gov-topo');

  host.actions.applyVisibilityFromTab({ ...wb.INITIAL_LAYER_VISIBILITY, bcGovRoads: true });
  assert.equal(visCalls.length, 1);
  assert.equal(visCalls[0].vis.bcGovRoads, true);

  host.basemap = 'google-hybrid';
  host.actions.saveGoogleHybridSettings({ tileUrlTemplate: 'https://tiles.example.ca/{z}/{x}/{y}.png', apiKey: 'k1' });
  assert.equal(basemapCalls.length, 2);
  assert.equal(basemapCalls[1].id, 'google-hybrid');
});

test('classifyBasemapError and classifyWMSMapError handle offline and proxied tile failures independently', () => {
  assert.equal(wb.classifyBasemapError({ sourceId: 'vpro_basemap_base' }, 'offline-neutral', false), null);
  assert.match(wb.classifyBasemapError({}, 'bc-gov-topo', false), /BC Gov Topographic.*unavailable while offline/i);
  assert.match(
    wb.classifyBasemapError({ sourceId: 'vpro_basemap_base', error: new Error('Failed to fetch') }, 'carto-positron', true),
    /Light Gray Canvas basemap tiles could not be loaded/i
  );
  assert.match(
    wb.classifyBasemapError({ error: { url: '/maps/bc-proxy/basemap/6/21/10' } }, 'bc-gov-topo', true),
    /BC Gov Topographic basemap tiles could not be loaded/i
  );
  assert.equal(
    wb.classifyWMSMapError({ sourceId: 'vpro_basemap_base', error: new Error('Failed to fetch') }, true, true),
    null
  );
  assert.match(
    wb.classifyWMSMapError({ error: { url: '/maps/bc-proxy/wms/ows?layers=pub:WHSE_TANTALIS.TA_PARK_ECORES_PA_SVW' } }, true, true),
    /WMS tile request failed/i
  );
});

test('GeospatialSidebarDrawer, SpatialAOILassoTab, and SpatialGpkgExportPanel render floating right tool sheet, icon rail badges, and Terra Draw AOI flow', () => {
  const drawerSrc = readFileSync(srcPath('spatial/GeospatialSidebarDrawer.svelte'), 'utf8');
  const aoiSrc = readFileSync(srcPath('spatial/SpatialAOILassoTab.svelte'), 'utf8');
  const gpkgSrc = readFileSync(srcPath('spatial/SpatialGpkgExportPanel.svelte'), 'utf8');

  for (const [name, src] of [
    ['GeospatialSidebarDrawer.svelte', drawerSrc],
    ['SpatialAOILassoTab.svelte', aoiSrc],
    ['SpatialGpkgExportPanel.svelte', gpkgSrc],
  ]) {
    const compiled = compile(src, { filename: name, generate: 'client' });
    assert.equal(compiled.warnings.length, 0, `${name} emitted compiler warnings`);
    assert.equal(/[\p{Extended_Pictographic}]/u.test(src), false, `${name} must contain zero emojis`);
  }

  const DrawerSSR = serverComponent(drawerSrc, 'GeospatialSidebarDrawer.svelte', {
    '@lucide/svelte': iconsProxy,
    '../../bindings/github.com/boostao/vpro/app': { SpatialService: {} },
    './geospatialWorkbench': wb,
    './sharedMapStageHelpers': { createEmptyDrawState: () => ({ mode: 'idle', selectionShapeCount: 0, matchedPlotCount: 0, selectionPolygons: [], pins: [], areaKm2: null }) },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });

  // 1. Collapsed rail displays live AOI and QA badges without opening the tool sheet
  const collapsedHtml = render(DrawerSSR, {
    props: {
      contextId: 'ctx-rail',
      project: 'Sample',
      su: 'None',
      drawerOpen: false,
      activePanel: 'aoi',
      qaIssueCount: 7,
      drawState: { mode: 'polygon', selectionShapeCount: 2, matchedPlotCount: 14, selectionPolygons: [], pins: [], areaKm2: 18.4 },
      onInspectPlot() {},
      getViewportBounds: () => null,
      onRunMutation: async () => {},
      onPushError() {},
      onCommittedAOI: async () => {},
      onLoadBatchAuditQA() {},
      onApplyStamp() {},
    },
  }).body;
  assert.match(collapsedHtml, /data-geospatial-icon-rail/);
  assert.doesNotMatch(collapsedHtml, /data-geospatial-tool-sheet/);
  assert.match(collapsedHtml, /data-rail-aoi-badge[^>]*>\s*14\s*</);
  assert.match(collapsedHtml, /data-rail-qa-badge[^>]*>\s*7\s*</);

  // 2. Expanded AOI sheet displays Terra Draw quick tools, multi-shape union readout, and SU commit form
  const aoiOpenHtml = render(DrawerSSR, {
    props: {
      contextId: 'ctx-rail',
      project: 'Sample',
      su: 'None',
      drawerOpen: true,
      activePanel: 'aoi',
      drawState: { mode: 'rectangle', selectionShapeCount: 2, matchedPlotCount: 3, selectionPolygons: [], pins: [], areaKm2: 12.6 },
      aoiPreview: { matchedCount: 3, totalEvaluated: 10, approxAreaKm2: 12.6, plotNumbers: ['00337', '00338', '00339'] },
      onInspectPlot() {},
      getViewportBounds: () => null,
      onRunMutation: async () => {},
      onPushError() {},
      onCommittedAOI: async () => {},
      onLoadBatchAuditQA() {},
      onApplyStamp() {},
    },
  }).body;
  assert.match(aoiOpenHtml, /data-geospatial-tool-sheet/);
  assert.match(aoiOpenHtml, /data-tool-sheet-close/);
  assert.match(aoiOpenHtml, /data-aoi-mode="polygon"/);
  assert.match(aoiOpenHtml, /data-aoi-mode="rectangle"/);
  assert.match(aoiOpenHtml, /data-aoi-mode="freehand"/);
  assert.match(aoiOpenHtml, /data-aoi-mode="circle"/);
  assert.match(aoiOpenHtml, /Capture Map View/);
  assert.match(aoiOpenHtml, /2 shapes \(union\)/);
  assert.match(aoiOpenHtml, /12\.60 km²/);
  assert.match(aoiOpenHtml, /Assign 3 AOI Plots to \*_SU/);

  // 3. Expanded Export sheet renders GeoPackage export form inside the floating tool sheet
  const exportOpenHtml = render(DrawerSSR, {
    props: {
      contextId: 'ctx-rail',
      project: 'Sample',
      su: 'None',
      drawerOpen: true,
      activePanel: 'export',
      gpkgDestPath: '/tmp/Sample_plots.gpkg',
      onInspectPlot() {},
      getViewportBounds: () => null,
      onRunMutation: async () => {},
      onPushError() {},
      onCommittedAOI: async () => {},
      onLoadBatchAuditQA() {},
      onApplyStamp() {},
      onExportGpkg() {},
    },
  }).body;
  assert.match(exportOpenHtml, /data-gpkg-export-panel/);
  assert.match(exportOpenHtml, /EPSG:3005 \(BC Albers\)/);
  assert.match(exportOpenHtml, /Export GeoPackage \(\.gpkg\)/);
});
