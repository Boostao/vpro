const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const { render } = require('svelte/server');
const { loadTypeScript, serverComponent, srcPath } = require('./svelteTestHelpers.cjs');

const mockMaplibre = {
  Map: class {},
  Popup: class {
    constructor(opts) {
      this.opts = opts;
      this.removed = false;
    }
    setLngLat(ll) {
      this.lngLat = ll;
      return this;
    }
    setHTML(html) {
      this.html = html;
      return this;
    }
    addTo(map) {
      this.map = map;
      this.removed = false;
      return this;
    }
    remove() {
      this.removed = true;
    }
  },
  ScaleControl: class {
    constructor(opts) {
      this.opts = opts;
    }
  },
  addProtocol() {},
  setWorkerUrl() {},
  setMaxParallelImageRequests() {},
};

const drawKit = loadTypeScript('spatial/draw/drawKit.ts', {
  'terra-draw': require('terra-draw'),
  'terra-draw-maplibre-gl-adapter': require('terra-draw-maplibre-gl-adapter'),
});

const engineKit = loadTypeScript('spatial/engine/engineKit.ts', {
  'maplibre-gl': mockMaplibre,
  'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url': 'mock://worker.mjs',
  pmtiles: { Protocol: class { tile() {} } },
});

const helpers = loadTypeScript('spatial/sharedMapStageHelpers.ts', {
  'maplibre-gl': mockMaplibre,
  './draw/drawKit': drawKit,
  './engine/engineKit': engineKit,
});

const runtimeMod = loadTypeScript('spatial/sharedMapStageRuntime.ts', {
  'maplibre-gl': mockMaplibre,
  './draw/drawKit': drawKit,
  './engine/engineKit': engineKit,
  './sharedMapStageHelpers': helpers,
});

const SAMPLE_PLOTS = [
  {
    plotNumber: '00337',
    lat: 48.4284,
    lon: -123.3656,
    zone: 'CDF',
    subZone: 'mm',
    gisBgc: 'CDFmm',
    siteUnit: 'CDFmm/01',
    projectId: 'Coastal2026',
    region: 'West Coast',
  },
  {
    plotNumber: '10033',
    lat: 53.9171,
    lon: -122.7497,
    zone: 'SBS',
    subZone: 'mh',
    fieldBgc: 'SBSmh',
    siteUnit: 'SBSmh/01',
    projectId: 'Omineca2026',
    region: 'Omineca',
    bgcMismatch: true,
  },
  {
    plotNumber: '90001',
    lat: 50.1163,
    lon: -122.9574,
    zone: 'CWH',
    subZone: 'vm1',
    gisBgc: 'CWHvm1',
    siteUnit: 'CWHvm1/05',
    projectId: 'Whistler<script>',
    region: 'South Coast',
    divergenceFlagged: true,
  },
];

test('sharedMapStageHelpers: search ranking, overlap mapping, XSS-safe hover HTML, and viewport counts', () => {
  assert.deepEqual(helpers.buildSearchPlotOptions(SAMPLE_PLOTS, '   '), []);

  const hits = helpers.buildSearchPlotOptions(SAMPLE_PLOTS, '0033');
  assert.equal(hits.length, 2);
  assert.equal(hits[0].plotNumber, '00337', 'prefix plotNumber match ranks before substring match');
  assert.equal(hits[1].plotNumber, '10033');
  assert.equal(hits[1].flagged, true);

  const overlap = helpers.toOverlapPlotItems(SAMPLE_PLOTS.slice(0, 2));
  assert.equal(overlap[0].plotNumber, '00337');
  assert.equal(overlap[0].bgc, 'CDFmm');
  assert.equal(overlap[1].flagged, true);

  const html = helpers.buildPlotHoverHtml(SAMPLE_PLOTS[2], true);
  assert.match(html, /Plot 90001/);
  assert.match(html, /Flagged/);
  assert.match(html, /CWHvm1/);
  assert.match(html, /Whistler&lt;script&gt;/);
  assert.doesNotMatch(html, /<script>/);
  assert.match(html, /Click to open plot details/);

  const desktopHtml = helpers.buildPlotHoverHtml(SAMPLE_PLOTS[0], false);
  assert.match(desktopHtml, /Click to inspect plot/);

  // Only Victoria plot (48.4284, -123.3656) falls inside southern Vancouver Island bbox
  const inView = helpers.countPlotsInViewportBounds(SAMPLE_PLOTS, [-125, 48, -123, 49.5]);
  assert.equal(inView, 1);
  assert.equal(helpers.countPlotsInViewportBounds(SAMPLE_PLOTS, null), 3);
});

test('sharedMapStageHelpers: pin NAD83 UTM projection, enrichment merge, nearest-pin hit, and attributions', () => {
  const pin = helpers.buildDroppedPinInfo(
    { id: 'pin-1', lat: 48.4284, lon: -123.3656 },
    { label: 'Victoria Check', bgc: { bgcUnit: 'CDFmm', zone: 'CDF', zoneName: 'Coastal Douglas-fir' }, loading: true }
  );
  assert.equal(pin.utmZone, 10);
  assert.ok(pin.utmEasting > 470000 && pin.utmEasting < 476000);
  assert.ok(pin.utmNorthing > 5360000 && pin.utmNorthing < 5368000);
  assert.equal(pin.bgcUnit, 'CDFmm');
  assert.equal(pin.loading, true);

  const enriched = helpers.mergePinEnrichment(pin, {
    ecosection: 'NAL',
    district: 'DSI',
    ntsSheet: '092B044',
  });
  assert.equal(enriched.loading, false);
  assert.equal(enriched.ecosection, 'NAL');
  assert.equal(enriched.district, 'DSI');
  assert.equal(enriched.ntsSheet, '092B044');
  assert.equal(enriched.bgcUnit, 'CDFmm');

  const hit = helpers.findNearestDroppedPin(
    [
      { id: 'far', lon: -120, lat: 52 },
      { id: 'near', lon: -123.36, lat: 48.43 },
    ],
    { x: 105, y: 204 },
    ([lon]) => (lon < -122 ? { x: 100, y: 200 } : { x: 400, y: 400 }),
    14
  );
  assert.equal(hit?.id, 'near');

  const attribs = helpers.collectActiveAttributions(
    'esri-hybrid',
    {
      bgcFill: true,
      bgcLabels: true,
      bcGovRoads: true,
      forestRegions: true,
      ecosections: false,
      nrDistricts: false,
      hillshade3D: false,
      bcOpenMapsWMS: true,
      discrepancyVectors: false,
    },
    'bc-parks'
  );
  assert.ok(attribs.some((a) => /Esri/i.test(a)));
  assert.ok(attribs.some((a) => /BEC v13/i.test(a)));
  assert.ok(attribs.some((a) => /Roads & FSRs/i.test(a)));
  assert.ok(attribs.some((a) => /GeoBC/i.test(a)));
  assert.ok(attribs.some((a) => /OpenMaps WMS/i.test(a)));
});

test('sharedMapStageHelpers: maskInitialVisibility and zero-flash reloadBgcLayerInPlace', () => {
  const masked = helpers.maskInitialVisibility(
    {
      bgcFill: true,
      bgcLabels: true,
      bcGovRoads: true,
      forestRegions: true,
      ecosections: true,
      nrDistricts: true,
      hillshade3D: true,
      bcOpenMapsWMS: true,
      discrepancyVectors: true,
    },
    { showAdminBoundaries: false, showWmsOverlay: false, show3DTilt: false, showDiscrepancyVectors: false }
  );
  assert.equal(masked.bgcFill, true);
  assert.equal(masked.bcGovRoads, true);
  assert.equal(masked.forestRegions, false);
  assert.equal(masked.ecosections, false);
  assert.equal(masked.nrDistricts, false);
  assert.equal(masked.bcOpenMapsWMS, false);
  assert.equal(masked.hillshade3D, false);
  assert.equal(masked.discrepancyVectors, false);

  let updatedTiles = null;
  let setStyleCalls = 0;
  const liveMap = {
    getSource: (id) => (id === 'bc_bgc_live' ? { setTiles: (tiles) => (updatedTiles = tiles) } : undefined),
    setStyle: () => (setStyleCalls += 1),
  };
  const outcome = helpers.reloadBgcLayerInPlace(liveMap, {
    bgcCacheVersion: 'rev-42',
    isWebMode: false,
    manifest: null,
    visibility: masked,
    basemap: 'esri-hybrid',
    wmsLayer: 'bc-parks',
    opacity: { bgc: 0.45, admin: 0.85, wms: 0.72, roads: 0.85 },
  });
  assert.equal(outcome, 'in-place');
  assert.equal(setStyleCalls, 0);
  assert.deepEqual(updatedTiles, ['/bgc-tiles/{z}/{x}/{y}.pbf?v=rev-42']);

  // Switching live -> full-res PMTiles on a full MapStyleHost swaps incrementally with zero setStyle() calls
  const layers = [
    { id: 'bgc-overview-fill', source: 'bc_bgc_overview', layout: {}, paint: {} },
    { id: 'bgc-overview-outline', source: 'bc_bgc_overview', layout: {}, paint: {} },
    { id: 'bgc-zones-fill', source: 'bc_bgc_live', layout: {}, paint: {} },
    { id: 'bgc-subzone-outline', source: 'bc_bgc_live', layout: {}, paint: {} },
    { id: 'bgc-overview-labels', source: 'bc_bgc_overview', layout: {}, paint: {} },
    { id: 'bgc-unit-labels', source: 'bc_bgc_live', layout: {}, paint: {} },
    { id: 'vpro-plots-points', source: 'vpro-plots-source', layout: {}, paint: {} },
  ];
  const srcs = new Map([
    ['bc_bgc_overview', { type: 'vector' }],
    ['bc_bgc_live', { type: 'vector', tiles: ['https://tileserver.thebeczone.ca/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf'] }],
  ]);
  let fullHostSetStyle = 0;
  const fullHost = {
    getSource: (id) => srcs.get(id),
    addSource: (id, spec) => srcs.set(id, { ...spec }),
    removeSource: (id) => srcs.delete(id),
    getLayer: (id) => layers.find((l) => l.id === id),
    addLayer: (l, beforeId) => {
      const idx = beforeId ? layers.findIndex((item) => item.id === beforeId) : -1;
      if (idx >= 0) layers.splice(idx, 0, l);
      else layers.push(l);
    },
    removeLayer: (id) => {
      const idx = layers.findIndex((l) => l.id === id);
      if (idx >= 0) layers.splice(idx, 1);
    },
    setStyle: () => {
      fullHostSetStyle += 1;
    },
  };
  const swapOutcome = helpers.reloadBgcLayerInPlace(fullHost, {
    bgcCacheVersion: '',
    isWebMode: true,
    pmtilesBaseUrl: '/pmtiles',
    manifest: {
      schemaVersion: 1,
      archives: {
        'bc-bgc-v13.pmtiles': {
          name: 'bc-bgc-v13.pmtiles',
          url: '/pmtiles/bc-bgc-v13.pmtiles',
          source: 'dataDir',
          available: true,
          fullResolution: true,
          fallbackOverview: false,
          minZoom: 3,
          maxZoom: 10,
          sizeBytes: 57_000_000,
        },
      },
      ordered: [],
    },
    visibility: masked,
    basemap: 'esri-hybrid',
    wmsLayer: 'bc-parks',
    opacity: { bgc: 0.45, admin: 0.85, wms: 0.72, roads: 0.85 },
  });
  assert.equal(swapOutcome, 'in-place');
  assert.equal(fullHostSetStyle, 0);
  assert.equal(srcs.has('bc_bgc_pmtiles'), true);
  assert.deepEqual(JSON.parse(JSON.stringify(srcs.get('bc_bgc_pmtiles').tiles)), ['/pmtiles/bc-bgc-v13/{z}/{x}/{y}.pbf']);
  assert.equal(srcs.has('bc_bgc_live'), false);
});

test('MapDrawController: honors event.defaultPrevented on Esc and supports addPin / removeFeature', () => {
  const listeners = new Map();
  const keyboard = {
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type).add(fn);
    },
    removeEventListener(type, fn) {
      listeners.get(type)?.delete(fn);
    },
    dispatch(type, evt) {
      for (const fn of listeners.get(type) ?? []) fn(evt);
    },
  };
  const sources = new Map();
  const layers = new Map();
  const mockHost = {
    getContainer: () => ({ addEventListener() {}, removeEventListener() {}, getBoundingClientRect: () => ({ left: 0, top: 0, width: 800, height: 600 }) }),
    getCanvas: () => ({ style: { removeProperty() {} }, addEventListener() {}, removeEventListener() {}, getBoundingClientRect: () => ({ left: 0, top: 0, width: 800, height: 600 }) }),
    dragPan: { isEnabled: () => true, enable() {}, disable() {} },
    dragRotate: { isEnabled: () => true, enable() {}, disable() {} },
    doubleClickZoom: { enable() {}, disable() {} },
    project: ([lng, lat]) => ({ x: lng, y: lat }),
    unproject: ([x, y]) => ({ lng: x, lat: y }),
    addSource: (id, src) => sources.set(id, { ...src, setData(d) { this.data = d; } }),
    getSource: (id) => sources.get(id),
    removeSource: (id) => sources.delete(id),
    addLayer: (l) => layers.set(l.id, l),
    getLayer: (id) => layers.get(id),
    removeLayer: (id) => layers.delete(id),
    moveLayer() {},
    hasImage: () => false,
    on() {},
    off() {},
  };

  const prevRAF = globalThis.requestAnimationFrame;
  const prevCAF = globalThis.cancelAnimationFrame;
  globalThis.requestAnimationFrame = (cb) => {
    cb(0);
    return 1;
  };
  globalThis.cancelAnimationFrame = () => {};
  try {
    const ctrl = drawKit.createMapDrawController({ map: mockHost, keyboardTarget: keyboard });
    ctrl.setMode('polygon');
    // Popover already handled Esc -> defaultPrevented: true must NOT exit draw mode
    keyboard.dispatch('keydown', { key: 'Escape', defaultPrevented: true, target: null, preventDefault() {} });
    assert.equal(ctrl.getState().mode, 'polygon');

    // Unhandled Esc exits draw mode cleanly
    keyboard.dispatch('keydown', { key: 'Escape', defaultPrevented: false, target: null, preventDefault() {} });
    assert.equal(ctrl.getState().mode, 'idle');

    const added = ctrl.addPin(-123.3656, 48.4284);
    assert.ok(added && added.id);
    assert.equal(ctrl.getState().pins.length, 1);
    assert.equal(ctrl.removeFeature(added.id), true);
    assert.equal(ctrl.getState().pins.length, 0);
    ctrl.destroy();
  } finally {
    globalThis.requestAnimationFrame = prevRAF;
    globalThis.cancelAnimationFrame = prevCAF;
  }
});

test('SharedMapStage.svelte: SSR renders full-bleed stage and exposes all 15 imperative methods', () => {
  const iconStub = { default: () => {} };
  const lucideStub = new Proxy({}, { get: () => () => {} });
  const overlayTypes = loadTypeScript('spatial/overlays/overlayTypes.ts');
  const compileOverlay = (rel, extraDeps = {}) => ({
    default: serverComponent(readFileSync(srcPath(rel), 'utf8'), rel, {
      '@lucide/svelte': lucideStub,
      './overlayTypes': overlayTypes,
      ...extraDeps,
    }),
  });
  const MapLegendPopover = compileOverlay('spatial/overlays/MapLegendPopover.svelte');
  const SharedMapStage = serverComponent(
    readFileSync(srcPath('spatial/SharedMapStage.svelte'), 'utf8'),
    'SharedMapStage.svelte',
    {
      'maplibre-gl': mockMaplibre,
      'maplibre-gl/dist/maplibre-gl.css': {},
      '../styles/vpro-map-overlays.css': {},
      './draw/drawKit': drawKit,
      './engine/engineKit': engineKit,
      './sharedMapStageHelpers': helpers,
      './sharedMapStageRuntime': runtimeMod,
      './overlays/MapSearchJumpBar.svelte': compileOverlay('spatial/overlays/MapSearchJumpBar.svelte'),
      './overlays/MapDrawToolbar.svelte': compileOverlay('spatial/overlays/MapDrawToolbar.svelte'),
      './overlays/MapLayersPopover.svelte': compileOverlay('spatial/overlays/MapLayersPopover.svelte'),
      './overlays/MapNavCluster.svelte': compileOverlay('spatial/overlays/MapNavCluster.svelte'),
      './overlays/MapHudStatusStrip.svelte': compileOverlay('spatial/overlays/MapHudStatusStrip.svelte', {
        './MapLegendPopover.svelte': MapLegendPopover,
      }),
      './overlays/MapOverlapPickerPopup.svelte': compileOverlay('spatial/overlays/MapOverlapPickerPopup.svelte'),
      './overlays/MapPinCardPopup.svelte': compileOverlay('spatial/overlays/MapPinCardPopup.svelte'),
      '@lucide/svelte': iconStub,
    }
  );

  const rendered = render(SharedMapStage, {
    props: {
      plots: SAMPLE_PLOTS,
      distinctZones: ['CDF', 'CWH', 'SBS'],
      applySelectionLabel: 'Assign to SU',
      isWebMode: false,
    },
  }).body;

  assert.match(rendered, /data-shared-map-stage/);
  assert.match(rendered, /data-testid="maplibre-geospatial-canvas"/);
  assert.match(rendered, /data-map-search-bar/);
  assert.match(rendered, /data-map-draw-toolbar/);
  assert.match(rendered, /data-map-layers-root/);
  assert.match(rendered, /data-map-nav-cluster/);
  assert.match(rendered, /data-map-hud-strip/);

  const stageSource = readFileSync(srcPath('spatial/SharedMapStage.svelte'), 'utf8');
  for (const methodName of [
    'fitToBounds',
    'fitToPlots',
    'flyToPlot',
    'flyToCoordinate',
    'loadRectangleBBox',
    'loadPolygonRing',
    'clearDrawShapes',
    'clearAllDraw',
    'setDrawMode',
    'getMapBounds',
    'setBasemap',
    'setVisibility',
    'evictPMTilesCache',
    'reloadBgcLayer',
    'getDrawState',
  ]) {
    assert.match(
      stageSource,
      new RegExp(`export\\s+function\\s+${methodName}\\b`),
      `SharedMapStage.svelte must export imperative method ${methodName}`
    );
  }

  // Regression guard: plots $effect must untrack viewport.bounds so pan/zoom frames never re-upload GeoJSON
  assert.match(
    stageSource,
    /countPlotsInViewportBounds\(\s*plots,\s*untrack\(\(\)\s*=>\s*viewport\.bounds\)\s*\)/,
    'SharedMapStage plots $effect must untrack viewport.bounds'
  );
  assert.match(
    stageSource,
    /if\s*\(!p\.deferInitialFit\)\s*runtime\.tryDeferredAutoFit\(\)/,
    'SharedMapStage must re-trigger deferred one-shot auto-fit when deferInitialFit clears'
  );
});

test('SharedMapStageRuntime: syncPlots skips identical array refs and tryDeferredAutoFit fires once on defer flip', () => {
  let setPlotsCalls = 0;
  let setPointsCalls = 0;
  let fitToPlotsCalls = 0;
  let deferInitialFit = true;
  let currentPlots = SAMPLE_PLOTS;
  let loadedCb = null;

  const fakeEngine = {
    map: {
      addControl() {},
      on() {},
      once() {},
      project: ([lon, lat]) => ({ x: lon, y: lat }),
    },
    plots: { ensureMounted() {}, getPlotByNumber: () => undefined },
    isLoaded: () => true,
    setPlots: () => {
      setPlotsCalls += 1;
    },
    setActivePlot() {},
    setMatchedPlotIds() {},
    setUtmVectors() {},
    fitToPlots: () => {
      fitToPlotsCalls += 1;
    },
    getViewport: () => ({ zoom: 5, bearing: 0, pitch: 0, center: [-124, 54], bounds: [-139, 48, -114, 60] }),
    queryPlotsAtPoint: () => [],
    queryBgcAtPoint: () => null,
    destroy() {},
  };

  const fakeDraw = {
    getState: () => helpers.createEmptyDrawState(),
    setPoints: () => {
      setPointsCalls += 1;
    },
    destroy() {},
  };

  const testRuntimeMod = loadTypeScript('spatial/sharedMapStageRuntime.ts', {
    'maplibre-gl': mockMaplibre,
    './draw/drawKit': { ...drawKit, createMapDrawController: () => fakeDraw },
    './engine/engineKit': {
      ...engineKit,
      createMapEngine: (opts) => {
        loadedCb = opts.onLoad;
        return fakeEngine;
      },
    },
    './sharedMapStageHelpers': helpers,
  });

  const rt = testRuntimeMod.createSharedMapStageRuntime({
    getPlots: () => currentPlots,
    getActivePlotNumber: () => '',
    getMatchedIds: () => ({ ids: null, dimUnmatched: false }),
    getUtmVectors: () => ({ segments: [], visible: false }),
    getIsWebMode: () => false,
    getDeferInitialFit: () => deferInitialFit,
    getBgcReloadContext: () => ({
      visibility: engineKit.createDefaultMapPrefs().visibility,
      basemap: 'esri-hybrid',
      wmsLayer: 'bc-parks',
      opacity: engineKit.createDefaultMapPrefs().opacity,
    }),
    getEnrichPin: () => undefined,
    getWarmDesktopBgcCache: () => undefined,
    getState: () => ({
      isOffline: false,
      liveBgcFallbackActive: false,
      drawState: helpers.createEmptyDrawState(),
      activePin: null,
      overlapCount: 0,
      zoom: 5,
    }),
    onDrawState() {},
    onViewport() {},
    onCursor() {},
    onBgcHover() {},
    onBgcClick() {},
    onPlotSingleClick() {},
    onPlotOverlapClick() {},
    onPinChange() {},
    onClearOverlap() {},
    onRefreshAnchors() {},
    onLiveBgcFallback() {},
    onInitError(msg) {
      throw new Error(msg);
    },
    onReady() {},
  });

  rt.mount({
    canvasEl: {},
    basemap: 'esri-hybrid',
    visibility: engineKit.createDefaultMapPrefs().visibility,
    opacity: engineKit.createDefaultMapPrefs().opacity,
    wmsLayer: 'bc-parks',
    isWebMode: false,
    showAdminBoundaries: true,
    showDiscrepancyVectors: true,
    clusterPlots: false,
    colorBy: 'status',
    deferInitialFit: true,
  });
  loadedCb(fakeEngine);

  // Identical array reference must NOT re-upload plots or re-scan draw points
  rt.syncPlots(currentPlots);
  rt.syncPlots(currentPlots);
  assert.equal(setPlotsCalls, 0);
  assert.equal(setPointsCalls, 0);
  assert.equal(fitToPlotsCalls, 0, 'deferInitialFit=true suppresses auto-fit');

  // Flipping deferInitialFit -> false triggers one-shot deferred auto-fit even without plot ref change
  deferInitialFit = false;
  rt.tryDeferredAutoFit();
  rt.tryDeferredAutoFit();
  assert.equal(fitToPlotsCalls, 1, 'deferred auto-fit fires strictly once');

  // New array reference uploads cleanly once
  currentPlots = [...SAMPLE_PLOTS];
  rt.syncPlots(currentPlots);
  rt.syncPlots(currentPlots);
  assert.equal(setPlotsCalls, 1);
  assert.equal(setPointsCalls, 1);
  rt.destroy();
});

test('SharedMapStageRuntime: queues manifest/pmtilesBaseUrl arrival while engine is still loading and replays on load', () => {
  let loadedCb = null;
  let engineLoaded = false;
  const reloadedContexts = [];
  const fullResManifest = {
    schemaVersion: 1,
    archives: {
      'bc-bgc-v13.pmtiles': {
        name: 'bc-bgc-v13.pmtiles',
        url: '/pmtiles/bc-bgc-v13.pmtiles',
        source: 'dataDir',
        available: true,
        fullResolution: true,
        fallbackOverview: false,
        minZoom: 3,
        maxZoom: 10,
        sizeBytes: 57_000_000,
      },
    },
    ordered: [],
  };
  let currentManifest = null;
  let currentBaseUrl = '/pmtiles';

  const fakeEngine = {
    map: {
      addControl() {},
      on() {},
      once() {},
      project: ([lon, lat]) => ({ x: lon, y: lat }),
      getSource: () => undefined,
      addSource() {},
      addLayer() {},
      removeSource() {},
      removeLayer() {},
    },
    plots: { ensureMounted() {}, getPlotByNumber: () => undefined },
    isLoaded: () => engineLoaded,
    setPlots() {},
    setActivePlot() {},
    setMatchedPlotIds() {},
    setUtmVectors() {},
    fitToPlots() {},
    promoteOverviewFallback() {},
    getViewport: () => ({ zoom: 5, bearing: 0, pitch: 0, center: [-124, 54], bounds: [-139, 48, -114, 60] }),
    queryPlotsAtPoint: () => [],
    queryBgcAtPoint: () => null,
    destroy() {},
  };

  const fakeDraw = {
    getState: () => helpers.createEmptyDrawState(),
    setPoints() {},
    destroy() {},
  };

  const testRuntimeMod = loadTypeScript('spatial/sharedMapStageRuntime.ts', {
    'maplibre-gl': mockMaplibre,
    './draw/drawKit': { ...drawKit, createMapDrawController: () => fakeDraw },
    './engine/engineKit': {
      ...engineKit,
      createMapEngine: (opts) => {
        loadedCb = opts.onLoad;
        return fakeEngine;
      },
    },
    './sharedMapStageHelpers': {
      ...helpers,
      reloadBgcLayerInPlace: (_map, ctx) => {
        reloadedContexts.push(ctx);
        return 'in-place';
      },
    },
  });

  const rt = testRuntimeMod.createSharedMapStageRuntime({
    getPlots: () => SAMPLE_PLOTS,
    getActivePlotNumber: () => '',
    getMatchedIds: () => ({ ids: null, dimUnmatched: false }),
    getUtmVectors: () => ({ segments: [], visible: false }),
    getIsWebMode: () => true,
    getDeferInitialFit: () => false,
    getBgcReloadContext: (ver) => ({
      bgcCacheVersion: ver ?? '',
      isWebMode: true,
      manifest: currentManifest,
      pmtilesBaseUrl: currentBaseUrl,
      visibility: engineKit.createDefaultMapPrefs().visibility,
      basemap: 'esri-hybrid',
      wmsLayer: 'bc-parks',
      opacity: engineKit.createDefaultMapPrefs().opacity,
    }),
    getEnrichPin: () => undefined,
    getWarmDesktopBgcCache: () => undefined,
    getState: () => ({
      isOffline: false,
      liveBgcFallbackActive: false,
      drawState: helpers.createEmptyDrawState(),
      activePin: null,
      overlapCount: 0,
      zoom: 5,
    }),
    onDrawState() {},
    onViewport() {},
    onCursor() {},
    onBgcHover() {},
    onBgcClick() {},
    onPlotSingleClick() {},
    onPlotOverlapClick() {},
    onPinChange() {},
    onClearOverlap() {},
    onRefreshAnchors() {},
    onLiveBgcFallback() {},
    onInitError(msg) {
      throw new Error(msg);
    },
    onReady() {},
  });

  rt.mount({
    canvasEl: {},
    manifest: null,
    pmtilesBaseUrl: '/pmtiles',
    basemap: 'esri-hybrid',
    visibility: engineKit.createDefaultMapPrefs().visibility,
    opacity: engineKit.createDefaultMapPrefs().opacity,
    wmsLayer: 'bc-parks',
    isWebMode: true,
    showAdminBoundaries: false,
    showDiscrepancyVectors: false,
    clusterPlots: false,
    colorBy: 'status',
    deferInitialFit: false,
  });

  // Manifest arrives BEFORE MapLibre fires 'load' -> must queue instead of dropping
  currentManifest = fullResManifest;
  currentBaseUrl = '/cdn-pmtiles';
  rt.syncBgcVersionOrManifest('', currentManifest, currentBaseUrl);
  assert.equal(reloadedContexts.length, 0);

  // Once 'load' fires, queued BGC swap replays immediately
  engineLoaded = true;
  loadedCb(fakeEngine);
  assert.equal(reloadedContexts.length, 1);
  assert.equal(reloadedContexts[0].pmtilesBaseUrl, '/cdn-pmtiles');
  assert.equal(reloadedContexts[0].manifest.archives['bc-bgc-v13.pmtiles'].fullResolution, true);
  rt.destroy();
});

test('SharedMapStageRuntime: queues flyToPlot / fitToBounds under deferEngineMount, latest wins, and clears on user pan/zoom', () => {
  function createHarness() {
    let loadedCb = null;
    let engineLoaded = false;
    const mapListeners = new Map();
    const flyToCalls = [];
    const fitBoundsCalls = [];
    let fitToPlotsCalls = 0;

    const fakeEngine = {
      map: {
        addControl() {},
        on(evt, fn) {
          if (!mapListeners.has(evt)) mapListeners.set(evt, []);
          mapListeners.get(evt).push(fn);
        },
        once() {},
        project: ([lon, lat]) => ({ x: lon, y: lat }),
      },
      plots: {
        ensureMounted() {},
        getPlotByNumber: (id) => SAMPLE_PLOTS.find((p) => p.plotNumber === id),
      },
      isLoaded: () => engineLoaded,
      setPlots() {},
      setActivePlot() {},
      setMatchedPlotIds() {},
      setUtmVectors() {},
      flyTo: (center, zoom) => flyToCalls.push({ center, zoom }),
      fitBounds: (bounds, opts) => fitBoundsCalls.push({ bounds, opts }),
      fitToPlots: () => {
        fitToPlotsCalls += 1;
      },
      getViewport: () => ({ zoom: 5, bearing: 0, pitch: 0, center: [-124, 54], bounds: [-139, 48, -114, 60] }),
      queryPlotsAtPoint: () => [],
      queryBgcAtPoint: () => null,
      destroy() {},
    };

    const fakeDraw = {
      getState: () => helpers.createEmptyDrawState(),
      setPoints() {},
      destroy() {},
    };

    const mod = loadTypeScript('spatial/sharedMapStageRuntime.ts', {
      'maplibre-gl': mockMaplibre,
      './draw/drawKit': { ...drawKit, createMapDrawController: () => fakeDraw },
      './engine/engineKit': {
        ...engineKit,
        createMapEngine: (opts) => {
          loadedCb = opts.onLoad;
          return fakeEngine;
        },
      },
      './sharedMapStageHelpers': helpers,
    });

    const rt = mod.createSharedMapStageRuntime({
      getPlots: () => SAMPLE_PLOTS,
      getActivePlotNumber: () => '',
      getMatchedIds: () => ({ ids: null, dimUnmatched: false }),
      getUtmVectors: () => ({ segments: [], visible: false }),
      getIsWebMode: () => false,
      getDeferInitialFit: () => false,
      getBgcReloadContext: () => ({
        visibility: engineKit.createDefaultMapPrefs().visibility,
        basemap: 'esri-hybrid',
        wmsLayer: 'bc-parks',
        opacity: engineKit.createDefaultMapPrefs().opacity,
      }),
      getEnrichPin: () => undefined,
      getWarmDesktopBgcCache: () => undefined,
      getState: () => ({
        isOffline: false,
        liveBgcFallbackActive: false,
        drawState: helpers.createEmptyDrawState(),
        activePin: null,
        overlapCount: 0,
        zoom: 5,
      }),
      onDrawState() {},
      onViewport() {},
      onCursor() {},
      onBgcHover() {},
      onBgcClick() {},
      onPlotSingleClick() {},
      onPlotOverlapClick() {},
      onPinChange() {},
      onClearOverlap() {},
      onRefreshAnchors() {},
      onLiveBgcFallback() {},
      onInitError(msg) {
        throw new Error(msg);
      },
      onReady() {},
    });

    const mountStage = () =>
      rt.mount({
        canvasEl: {},
        basemap: 'esri-hybrid',
        visibility: engineKit.createDefaultMapPrefs().visibility,
        opacity: engineKit.createDefaultMapPrefs().opacity,
        wmsLayer: 'bc-parks',
        isWebMode: false,
        showAdminBoundaries: true,
        showDiscrepancyVectors: true,
        clusterPlots: false,
        colorBy: 'status',
        deferInitialFit: false,
      });

    const emitMap = (evt, payload) => {
      for (const fn of mapListeners.get(evt) ?? []) fn(payload);
    };
    const triggerLoad = () => {
      engineLoaded = true;
      loadedCb(fakeEngine);
    };

    return { rt, mountStage, emitMap, triggerLoad, flyToCalls, fitBoundsCalls, getFitToPlotsCalls: () => fitToPlotsCalls };
  }

  // 1. Desktop "Go to Map": fitToBounds then flyToPlot queued while deferEngineMount is active -> latest wins on load
  const h1 = createHarness();
  h1.rt.fitToBounds(
    [
      [-125, 48],
      [-121, 51],
    ],
    { duration: 0 }
  );
  assert.equal(h1.rt.flyToPlot('00337', 12), true);
  assert.equal(h1.rt.flyToPlot('NONEXISTENT', 12), false, 'unknown plot must return false without clobbering queue');
  h1.mountStage();
  assert.equal(h1.flyToCalls.length, 0);
  h1.triggerLoad();
  assert.equal(h1.flyToCalls.length, 1);
  assert.deepEqual(h1.flyToCalls[0], { center: [-123.3656, 48.4284], zoom: 12 });
  assert.equal(h1.fitBoundsCalls.length, 0);
  assert.equal(h1.getFitToPlotsCalls(), 0);
  h1.rt.destroy();

  // 2. Queued fitToBounds under deferEngineMount replays cleanly on handleEngineLoad
  const h2 = createHarness();
  h2.rt.fitToBounds(
    [
      [-124, 48.2],
      [-122.5, 50.2],
    ],
    { padding: 48, maxZoom: 10, duration: 0 }
  );
  h2.mountStage();
  h2.triggerLoad();
  assert.equal(h2.fitBoundsCalls.length, 1);
  assert.deepEqual(h2.fitBoundsCalls[0].bounds, [
    [-124, 48.2],
    [-122.5, 50.2],
  ]);
  h2.rt.destroy();

  // 3. Manual user pan/zoom (movestart with originalEvent) clears pendingCameraAction so user camera is preserved
  const h3 = createHarness();
  h3.rt.flyToPlot('00337', 12);
  h3.mountStage();
  h3.emitMap('movestart', { originalEvent: { type: 'mousedown' } });
  h3.triggerLoad();
  assert.equal(h3.flyToCalls.length, 0, 'manual user pan/zoom must cancel queued camera replay');
  h3.rt.destroy();
});

test('sharedMapStageHelpers: auto-clustering (>1000 plots) is never poisoned by unrelated basemap/opacity saves', () => {
  const mem = new Map();
  const storage = {
    getItem: (k) => (mem.has(k) ? mem.get(k) : null),
    setItem: (k, v) => mem.set(k, v),
    removeItem: (k) => mem.delete(k),
  };

  // Unrelated basemap/opacity toggles on a 50-plot project write clusterPlotsExplicit: false -> BECMaster still auto-clusters
  engineKit.saveMapPrefs(
    {
      basemap: 'bc-gov-topo',
      opacity: { bgc: 0.55, admin: 0.85, wms: 0.72, roads: 0.85 },
      clusterPlots: false,
      clusterPlotsExplicit: false,
    },
    storage
  );
  assert.equal(helpers.hasExplicitClusterPreference(storage), false);
  const loadedAfterSmall = engineKit.loadMapPrefs({ storage, isOnline: true });
  assert.equal(
    helpers.resolveEffectiveClusterPlots({
      plotCount: 71_000,
      storedClusterPlots: loadedAfterSmall.clusterPlots,
      explicitClusterPref: helpers.hasExplicitClusterPreference(storage),
    }),
    true
  );

  // Legacy localStorage entries without clusterPlotsExplicit: true neither block BECMaster auto-cluster nor lock 50-plot projects ON
  for (const legacyStored of [false, true]) {
    mem.set(
      engineKit.MAP_PREFS_STORAGE_KEY,
      JSON.stringify({ version: 2, basemap: 'esri-hybrid', clusterPlots: legacyStored })
    );
    assert.equal(helpers.hasExplicitClusterPreference(storage), false);
    const legacyLoaded = engineKit.loadMapPrefs({ storage, isOnline: true });
    assert.equal(
      helpers.resolveEffectiveClusterPlots({
        plotCount: 71_000,
        storedClusterPlots: legacyLoaded.clusterPlots,
        explicitClusterPref: helpers.hasExplicitClusterPreference(storage),
      }),
      true
    );
    assert.equal(
      helpers.resolveEffectiveClusterPlots({
        plotCount: 50,
        storedClusterPlots: legacyLoaded.clusterPlots,
        explicitClusterPref: helpers.hasExplicitClusterPreference(storage),
      }),
      false
    );
  }

  // Explicit user toggle (clusterPlotsExplicit: true) is honored for both disabling on BECMaster and enabling on small projects
  engineKit.saveMapPrefs({ clusterPlots: false, clusterPlotsExplicit: true }, storage);
  engineKit.saveMapPrefs({ basemap: 'carto-dark' }, storage);
  assert.equal(helpers.hasExplicitClusterPreference(storage), true);
  assert.equal(
    helpers.resolveEffectiveClusterPlots({
      plotCount: 71_000,
      storedClusterPlots: engineKit.loadMapPrefs({ storage, isOnline: true }).clusterPlots,
      explicitClusterPref: helpers.hasExplicitClusterPreference(storage),
    }),
    false
  );

  engineKit.saveMapPrefs({ clusterPlots: true, clusterPlotsExplicit: true }, storage);
  assert.equal(
    helpers.resolveEffectiveClusterPlots({
      plotCount: 50,
      storedClusterPlots: engineKit.loadMapPrefs({ storage, isOnline: true }).clusterPlots,
      explicitClusterPref: helpers.hasExplicitClusterPreference(storage),
    }),
    true
  );

  // Source guards: SharedMapStage must never write computed effectiveClusterPlots into saveMapPrefs, and GeospatialWorkbench guards its 150ms timer
  const stageSource = readFileSync(srcPath('spatial/SharedMapStage.svelte'), 'utf8');
  assert.doesNotMatch(stageSource, /saveMapPrefs\(\{[^}]*clusterPlots:\s*effectiveClusterPlots/);
  assert.match(stageSource, /saveMapPrefs\(\{[^}]*clusterPlotsExplicit/);
  const workbenchSource = readFileSync(srcPath('spatial/GeospatialWorkbench.svelte'), 'utf8');
  assert.match(workbenchSource, /alive && gen === loadGeneration && !selectedPlot/);
  assert.match(workbenchSource, /clearTimeout\(autoInspectTimer\)/);
});

test('sharedMapStageHelpers: two-tier reloadBgcLayerInPlace refreshes both bgcOverview and lazy admin config', () => {
  const overviewUpdates = [];
  const liveUpdates = [];
  const sources = new Map([
    [
      'bc_bgc_overview',
      {
        type: 'vector',
        tiles: ['/pmtiles/bc-overview/{z}/{x}/{y}.pbf'],
        setTiles(tiles) {
          this.tiles = tiles;
          overviewUpdates.push(tiles);
        },
      },
    ],
    [
      'bc_bgc_live',
      {
        type: 'vector',
        tiles: ['https://tileserver.thebeczone.ca/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf'],
        setTiles(tiles) {
          this.tiles = tiles;
          liveUpdates.push(tiles);
        },
      },
    ],
  ]);
  const layers = [];
  const mapHost = {
    getSource: (id) => sources.get(id),
    addSource: (id, spec) => sources.set(id, { ...spec }),
    removeSource: (id) => sources.delete(id),
    getLayer: (id) => layers.find((l) => l.id === id),
    addLayer: (l) => layers.push(l),
    removeLayer: (id) => {
      const idx = layers.findIndex((l) => l.id === id);
      if (idx >= 0) layers.splice(idx, 1);
    },
    setLayoutProperty() {},
    setPaintProperty() {},
    setStyle() {
      throw new Error('setStyle must not be called');
    },
  };
  engineKit.registerMapStyleAdminConfig(mapHost, {
    pmtilesBaseUrl: '/pmtiles',
    includeAdminLayers: true,
    isWeb: true,
  });

  const outcome = helpers.reloadBgcLayerInPlace(mapHost, {
    bgcCacheVersion: 'snap-42',
    isWebMode: true,
    manifest: null,
    pmtilesBaseUrl: '/alt-pmtiles',
    visibility: engineKit.createDefaultMapPrefs().visibility,
    basemap: 'esri-hybrid',
    wmsLayer: 'bc-parks',
    opacity: engineKit.createDefaultMapPrefs().opacity,
    includeAdminLayers: true,
  });
  assert.equal(outcome, 'in-place');
  assert.deepEqual(overviewUpdates, [['/alt-pmtiles/bc-overview/{z}/{x}/{y}.pbf?v=snap-42']]);
  assert.equal(liveUpdates.length, 1);

  // Lazy-enabling admin boundaries picks up the refreshed /alt-pmtiles base URL and ?v=snap-42
  engineKit.syncOverlaysIncremental(mapHost, {
    ...engineKit.createDefaultMapPrefs().visibility,
    forestRegions: true,
  });
  assert.deepEqual(JSON.parse(JSON.stringify(sources.get('bc_admin_pmtiles').tiles)), [
    '/alt-pmtiles/bc-admin-ecosections-districts/{z}/{x}/{y}.pbf?v=snap-42',
  ]);
});
