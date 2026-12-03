const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const styleSpec = require('@maplibre/maplibre-gl-style-spec');
const {
  componentFunctions,
  loadTypeScript,
  serverComponent,
  srcPath,
} = require('./svelteTestHelpers.cjs');

const wb = loadTypeScript('spatial/geospatialWorkbench.ts');
const webFilter = loadTypeScript('web/webBECMasterFilter.ts', {
  './wailsWebRuntime': { triggerBrowserDownload() { return true; } },
  './webMeta': { isExportQueueBusyError: () => false },
});
const plain = (value) => JSON.parse(JSON.stringify(value));

const ALL_16_BGC_SAMPLES = [
  // 4-letter zones
  { bgc: 'BAFAun', zone: 'BAFA', subZone: 'un' },
  { bgc: 'BWBSmw', zone: 'BWBS', subZone: 'mw' },
  { bgc: 'ESSFdc1', zone: 'ESSF', subZone: 'dc1' },
  { bgc: 'SBPSxc', zone: 'SBPS', subZone: 'xc' },
  // 3-letter zones
  { bgc: 'CDFmm', zone: 'CDF', subZone: 'mm' },
  { bgc: 'CMAun', zone: 'CMA', subZone: 'un' },
  { bgc: 'CWHvm1', zone: 'CWH', subZone: 'vm1' },
  { bgc: 'ICHvk2', zone: 'ICH', subZone: 'vk2' },
  { bgc: 'IDFdk3', zone: 'IDF', subZone: 'dk3' },
  { bgc: 'IMAun', zone: 'IMA', subZone: 'un' },
  { bgc: 'SBSmk1', zone: 'SBS', subZone: 'mk1' },
  { bgc: 'SWBmk', zone: 'SWB', subZone: 'mk' },
  // 2-letter zones
  { bgc: 'BGxh1', zone: 'BG', subZone: 'xh1' },
  { bgc: 'MHmm1', zone: 'MH', subZone: 'mm1' },
  { bgc: 'MSdk', zone: 'MS', subZone: 'dk' },
  { bgc: 'PPxh1', zone: 'PP', subZone: 'xh1' },
];

test('Track 4: buildBECZoneMatchExpression and buildBECZoneFillMatch validate cleanly and color all 16 BEC zones from ZONE or BGC', () => {
  const desktopExpr = wb.buildBECZoneMatchExpression();
  const webExpr = webFilter.buildBECZoneFillMatch();

  const compiledDesktop = styleSpec.expression.createExpression(desktopExpr, { type: 'color' });
  assert.equal(compiledDesktop.result, 'success', `desktop expression invalid: ${JSON.stringify(compiledDesktop.value)}`);

  const compiledWeb = styleSpec.expression.createExpression(webExpr, { type: 'color' });
  assert.equal(compiledWeb.result, 'success', `web expression invalid: ${JSON.stringify(compiledWeb.value)}`);

  for (const sample of ALL_16_BGC_SAMPLES) {
    const wantHex = wb.BEC_ZONE_PALETTE[sample.zone];
    assert.ok(wantHex, `missing palette color for ${sample.zone}`);
    assert.ok(wb.BEC_ZONE_NAMES[sample.zone], `missing zone name for ${sample.zone}`);

    // BGC-only feature (tileserver.thebeczone.ca BC_BGC_v13_26 schema)
    const desktopBgcColor = compiledDesktop.value.evaluate({ zoom: 9 }, { properties: { BGC: sample.bgc } }).toString();
    const webBgcColor = compiledWeb.value.evaluate({ zoom: 9 }, { properties: { BGC: sample.bgc } }).toString();
    assert.equal(desktopBgcColor, wantHex, `desktop BGC=${sample.bgc} color mismatch`);
    assert.equal(webBgcColor, wantHex, `web BGC=${sample.bgc} color mismatch`);

    // Legacy PMTiles feature with ZONE property
    const desktopZoneColor = compiledDesktop.value.evaluate({ zoom: 9 }, { properties: { ZONE: sample.zone } }).toString();
    const webZoneColor = compiledWeb.value.evaluate({ zoom: 9 }, { properties: { ZONE: sample.zone } }).toString();
    assert.equal(desktopZoneColor, wantHex, `desktop ZONE=${sample.zone} color mismatch`);
    assert.equal(webZoneColor, wantHex, `web ZONE=${sample.zone} color mismatch`);

    // Pure JS parsers match identically
    const parsed = wb.parseBECZoneFromBGC(sample.bgc);
    assert.equal(parsed.zone, sample.zone);
    assert.equal(parsed.subZone, sample.subZone);
    assert.equal(parsed.bgcUnit, sample.bgc);
    assert.equal(parsed.zoneName, wb.BEC_ZONE_NAMES[sample.zone]);
  }

  // Fallback color when neither ZONE nor BGC is present
  assert.equal(compiledDesktop.value.evaluate({ zoom: 8 }, { properties: {} }).toString(), '#474543');
  assert.equal(compiledWeb.value.evaluate({ zoom: 8 }, { properties: {} }).toString(), '#64748b');
});

test('Track 4: Desktop and Web source selection routes live BC_BGC_v13_26 vector tiles vs full-res PMTiles accurately', () => {
  // 1. Desktop fresh install (no full-res PMTiles) -> local caching proxy /bgc-tiles/{z}/{x}/{y}.pbf (z5..z14)
  const desktopLive = wb.buildMapLibreGeospatialStyle(
    {
      schemaVersion: 1,
      archives: {
        'bc-bgc-v13.pmtiles': {
          name: 'bc-bgc-v13.pmtiles',
          url: '/maps/bc-bgc-v13.pmtiles',
          source: 'embedded-overview',
          available: true,
          fullResolution: false,
          fallbackOverview: true,
          minZoom: 3,
          maxZoom: 6,
          sizeBytes: 180000,
        },
      },
      ordered: [],
    },
    wb.INITIAL_LAYER_VISIBILITY
  );
  assert.deepEqual(styleSpec.validateStyleMin(desktopLive), []);
  assert.equal(desktopLive.sources.bc_bgc_pmtiles, undefined);
  assert.deepEqual(plain(desktopLive.sources.bc_bgc_live.tiles), [wb.DESKTOP_BGC_TILE_URL]);
  assert.deepEqual(plain(desktopLive.sources.bc_bgc_live.bounds), plain(wb.BC_BGC_TILE_BOUNDS));
  assert.equal(desktopLive.sources.bc_bgc_live.minzoom, 5);
  assert.equal(desktopLive.sources.bc_bgc_live.maxzoom, 14);
  const desktopFill = desktopLive.layers.find((l) => l.id === 'bgc-zones-fill');
  const desktopOutline = desktopLive.layers.find((l) => l.id === 'bgc-subzone-outline');
  assert.equal(desktopFill.source, 'bc_bgc_live');
  assert.equal(desktopFill['source-layer'], wb.LIVE_BGC_VECTOR_LAYER);
  assert.equal(desktopOutline['source-layer'], wb.LIVE_BGC_VECTOR_LAYER);

  // 2. Desktop with full-res bc-bgc-v13.pmtiles installed -> keeps PMTiles (source-layer 'bgc')
  const desktopFullRes = wb.buildMapLibreGeospatialStyle(
    {
      schemaVersion: 1,
      archives: {
        'bc-bgc-v13.pmtiles': {
          name: 'bc-bgc-v13.pmtiles',
          url: '/maps/bc-bgc-v13.pmtiles',
          source: 'dataDir',
          available: true,
          fullResolution: true,
          fallbackOverview: false,
          minZoom: 3,
          maxZoom: 10,
          sizeBytes: 58000000,
        },
      },
      ordered: [],
    },
    wb.INITIAL_LAYER_VISIBILITY
  );
  assert.equal(desktopFullRes.sources.bc_bgc_live, undefined);
  assert.equal(desktopFullRes.sources.bc_bgc_pmtiles.url, 'pmtiles:///maps/bc-bgc-v13.pmtiles');
  assert.equal(desktopFullRes.layers.find((l) => l.id === 'bgc-zones-fill')['source-layer'], 'bgc');

  // 3. Web (vpro-web) defaults to direct HTTPS tileserver.thebeczone.ca (z5..z17)
  const webLive = webFilter.buildWebExplorerMapStyle({
    basemap: 'esri-hybrid',
    showBgcOverlay: true,
    pmtilesBaseUrl: '/pmtiles',
  });
  assert.deepEqual(styleSpec.validateStyleMin(webLive), []);
  assert.equal(webLive.sources.bc_bgc_pmtiles, undefined);
  assert.deepEqual(plain(webLive.sources.bc_bgc_live.tiles), [webFilter.WEB_LIVE_BGC_TILE_URL]);
  assert.equal(webFilter.WEB_LIVE_BGC_TILE_URL, wb.DEFAULT_LIVE_BGC_TILE_URL);
  assert.deepEqual(plain(webLive.sources.bc_bgc_live.bounds), plain(webFilter.WEB_BC_TILE_BOUNDS));
  assert.equal(webLive.sources.bc_bgc_live.minzoom, 5);
  assert.equal(webLive.sources.bc_bgc_live.maxzoom, 17);
  assert.equal(webLive.layers.find((l) => l.id === 'bgc-zones-fill')['source-layer'], webFilter.WEB_LIVE_BGC_VECTOR_LAYER);

  // 4. Desktop & Web still mount live BC_BGC_v13_26 source even when manifest marks local PMTiles available: false
  const missingManifest = {
    schemaVersion: 1,
    archives: {
      'bc-bgc-v13.pmtiles': {
        name: 'bc-bgc-v13.pmtiles',
        url: '/maps/bc-bgc-v13.pmtiles',
        source: 'missing',
        available: false,
        fullResolution: false,
        fallbackOverview: false,
        minZoom: 0,
        maxZoom: 0,
        sizeBytes: 0,
      },
    },
    ordered: [],
  };
  const desktopWithMissingManifest = wb.buildMapLibreGeospatialStyle(missingManifest, wb.INITIAL_LAYER_VISIBILITY);
  assert.deepEqual(plain(desktopWithMissingManifest.sources.bc_bgc_live.tiles), [wb.DESKTOP_BGC_TILE_URL]);
  const webWithMissingManifest = webFilter.buildWebExplorerMapStyle({
    basemap: 'esri-hybrid',
    showBgcOverlay: true,
    manifest: missingManifest,
  });
  assert.deepEqual(plain(webWithMissingManifest.sources.bc_bgc_live.tiles), [webFilter.WEB_LIVE_BGC_TILE_URL]);

  // 5. Web defaults to direct HTTPS tileserver even when manifest lists full-res PMTiles unless preferLocalPmtiles is set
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
        sizeBytes: 58000000,
      },
    },
    ordered: [],
  };
  const webDefaultOverFullResManifest = webFilter.buildWebExplorerMapStyle({
    basemap: 'esri-hybrid',
    showBgcOverlay: true,
    manifest: fullResManifest,
  });
  assert.deepEqual(plain(webDefaultOverFullResManifest.sources.bc_bgc_live.tiles), [webFilter.WEB_LIVE_BGC_TILE_URL]);
  assert.equal(webDefaultOverFullResManifest.sources.bc_bgc_pmtiles, undefined);

  // 6. Web explicit PMTiles fallback when configured or when live tile fallback triggers (respecting missing manifest)
  const webFallback = webFilter.buildWebExplorerMapStyle({
    basemap: 'offline-neutral',
    showBgcOverlay: true,
    pmtilesBaseUrl: '/pmtiles',
    forceLiveBgcFallback: true,
  });
  assert.equal(webFallback.sources.bc_bgc_live, undefined);
  assert.equal(webFallback.sources.bc_bgc_pmtiles.url, 'pmtiles:///pmtiles/bc-bgc-v13.pmtiles');
  assert.equal(webFallback.layers.find((l) => l.id === 'bgc-zones-fill')['source-layer'], 'bgc');

  const webFallbackWithMissingManifest = webFilter.buildWebExplorerMapStyle({
    basemap: 'offline-neutral',
    showBgcOverlay: true,
    manifest: missingManifest,
    forceLiveBgcFallback: true,
  });
  assert.equal(webFallbackWithMissingManifest.sources.bc_bgc_live, undefined);
  assert.equal(webFallbackWithMissingManifest.sources.bc_bgc_pmtiles, undefined);
});

test('Track 4: BGC feature inspectors read BGC, MAP_LABEL, and ZONE cleanly across Desktop and Web', () => {
  const fromLive = wb.extractBGCFeatureInfo({ BGC: 'CWHvm1' }, [-125.12345, 49.54321]);
  assert.deepEqual(plain(fromLive), {
    bgcUnit: 'CWHvm1',
    zone: 'CWH',
    subZone: 'vm1',
    zoneName: 'Coastal Western Hemlock',
    lngLat: [-125.12345, 49.54321],
  });

  const fromPmtiles = wb.extractBGCFeatureInfo({
    MAP_LABEL: 'SBSmk1',
    ZONE: 'SBS',
    SUBZONE: 'mk',
    VARIANT: '1',
    ZONE_NAME: 'Sub-Boreal Spruce',
  });
  assert.deepEqual(plain(fromPmtiles), {
    bgcUnit: 'SBSmk1',
    zone: 'SBS',
    subZone: 'mk1',
    zoneName: 'Sub-Boreal Spruce',
  });

  const webLiveSummary = webFilter.extractWebBGCFeatureSummary({ BGC: 'BAFAun' });
  assert.deepEqual(plain(webLiveSummary), {
    bgcUnit: 'BAFAun',
    zone: 'BAFA',
    subZone: 'un',
    zoneName: 'Boreal Altai Fescue Alpine',
  });

  const webPmtilesSummary = webFilter.extractWebBGCFeatureSummary({ MAP_LABEL: 'BGxh1', ZONE: 'BG' });
  assert.deepEqual(plain(webPmtilesSummary), {
    bgcUnit: 'BGxh1',
    zone: 'BG',
    subZone: 'xh1',
    zoneName: 'Bunchgrass',
  });

  // GeospatialMapStage SSR renders BGC feature inspector cleanly with zero warnings
  const stageSrc = readFileSync(srcPath('spatial/GeospatialMapStage.svelte'), 'utf8');
  assert.equal(compile(stageSrc, { filename: 'GeospatialMapStage.svelte', generate: 'client' }).warnings.length, 0);
  const StageSSR = serverComponent(stageSrc, 'spatial/GeospatialMapStage.svelte', {
    './geospatialWorkbench': wb,
    './SpatialGpkgExportPanel.svelte': { default: () => {} },
    './SpatialMapLegend.svelte': { default: () => {} },
    './SpatialWorkbenchHeader.svelte': { default: () => {} },
  });
  const stageHtml = render(StageSSR, {
    props: {
      contextId: 'ctx-t4',
      project: 'Sample',
      computeInfo: wb.INITIAL_COMPUTE_INFO,
      visibility: { ...wb.INITIAL_LAYER_VISIBILITY },
      inspectedBgcFeature: fromLive,
      onApplyLayers() {},
      onApplyOpacity() {},
      onRefreshDeck() {},
      onFitBounds() {},
      onRefreshStream() {},
      onExportGpkg() {},
      children() {},
    },
  }).body;
  assert.match(stageHtml, /data-bgc-feature-inspector/);
  assert.match(stageHtml, /CWHvm1/);
  assert.match(stageHtml, /Zone CWH/);
  assert.match(stageHtml, /Coastal Western Hemlock/);
});

test('Track 4: SpatialMapLayersSyncTab renders Live BGC v13 Map & Offline Cache card and invokes injectable BGCTileCachePort actions', async () => {
  const tabSrc = readFileSync(srcPath('spatial/SpatialMapLayersSyncTab.svelte'), 'utf8');
  assert.equal(compile(tabSrc, { filename: 'SpatialMapLayersSyncTab.svelte', generate: 'client' }).warnings.length, 0);
  assert.equal(/[\p{Extended_Pictographic}]/u.test(tabSrc), false, 'SpatialMapLayersSyncTab must contain zero emojis');

  const sampleStatus = {
    available: true,
    cachePath: '/home/user/.local/share/vpro/maps/bgc-v13-26-cache.sqlite',
    upstreamUrl: wb.DEFAULT_LIVE_BGC_TILE_URL,
    tileCount: 342,
    emptyTileCount: 48,
    minZoom: 5,
    maxZoom: 12,
    sizeBytes: 6_291_456,
    updatedAt: '2026-06-15T14:20:00Z',
    overviewCached: true,
  };

  // 1. Desktop SSR shows Live BGC v13 Map & Offline Cache card with plain CBC copy
  const DesktopTabSSR = serverComponent(tabSrc, 'spatial/SpatialMapLayersSyncTab.svelte', {
    './geospatialWorkbench': wb,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });
  const html = render(DesktopTabSSR, {
    props: {
      visibility: { ...wb.INITIAL_LAYER_VISIBILITY },
      bgcTileCacheStatus: sampleStatus,
      onApplyLayers() {},
      onSaveGoogleHybridConfig() {},
    },
  }).body;
  assert.match(html, /data-bgc-tile-cache-section/);
  assert.match(html, /Live BGC v13 Map &amp; Offline Cache/);
  assert.match(html, /342 tiles/);
  assert.match(html, /6\.00 MB/);
  assert.match(html, /z5\.\.z12/);
  assert.match(html, /Ready offline/);
  assert.match(html, /Pre-cache BC Overview \(z5–z9\)/);
  assert.match(html, /Cache Current Map Area for Fieldwork \(up to z12\)/);
  assert.match(html, /Clear Cached Tiles/);
  // Enforce plain CBC language: zero internal storage jargon in visible card copy
  assert.doesNotMatch(html, /SQLite WAL|MBTiles|Protobuf|MapLibre/i);

  // 2. Web read-only mode hides local offline cache card
  const WebTabSSR = serverComponent(tabSrc, 'spatial/SpatialMapLayersSyncTab.svelte', {
    './geospatialWorkbench': wb,
    '../web/runtimeMode': { IS_WEB_READONLY: true },
  });
  const webHtml = render(WebTabSSR, {
    props: {
      visibility: { ...wb.INITIAL_LAYER_VISIBILITY },
      bgcTileCacheStatus: sampleStatus,
      onApplyLayers() {},
      onSaveGoogleHybridConfig() {},
    },
  }).body;
  assert.doesNotMatch(webHtml, /data-bgc-tile-cache-section/);
  assert.doesNotMatch(webHtml, /Pre-cache BC Overview/);

  // 3. Injectable port actions: overview, fieldwork area (passing map bounds + z12), and clear
  const calls = [];
  const fakePort = {
    async getStatus() {
      calls.push(['getStatus']);
      return sampleStatus;
    },
    async preCacheOverview() {
      calls.push(['preCacheOverview']);
      return {
        downloaded: 280,
        skippedCached: 20,
        empty: 15,
        failed: 0,
        totalTiles: 315,
        totalBytes: 4_194_304,
        status: sampleStatus,
      };
    },
    async preCacheArea(minLon, minLat, maxLon, maxLat, maxZoom) {
      calls.push(['preCacheArea', minLon, minLat, maxLon, maxLat, maxZoom]);
      return {
        downloaded: 44,
        skippedCached: 12,
        empty: 0,
        failed: 0,
        totalTiles: 56,
        totalBytes: 1_048_576,
        status: { ...sampleStatus, tileCount: 386 },
      };
    },
    async clearCache() {
      calls.push(['clearCache']);
      return { ...sampleStatus, tileCount: 0, emptyTileCount: 0, sizeBytes: 4096, overviewCached: false };
    },
  };

  const host = componentFunctions(
    'spatial/SpatialMapLayersSyncTab.svelte',
    ['refreshTileCacheStatus', 'preCacheBCOverview', 'preCacheCurrentMapArea', 'clearCachedTiles', 'getTileCachePort'],
    {
      IS_WEB_READONLY: false,
      alive: true,
      tileCacheLoading: false,
      tileCacheBusy: false,
      tileCacheBusyAction: '',
      tileCacheError: '',
      tileCacheNote: '',
      tileCacheLastOp: null,
      tileCacheOpGen: 0,
      localTileCacheStatus: null,
      bgcTileCachePort: fakePort,
      SpatialService: {},
      WailsCall: {},
      createSpatialServiceBGCTileCachePort: wb.createSpatialServiceBGCTileCachePort,
      getViewportBounds: () => ({
        getWest: () => -123.6,
        getSouth: () => 48.35,
        getEast: () => -123.1,
        getNorth: () => 48.7,
      }),
      getActiveGeospatialMapBounds: wb.getActiveGeospatialMapBounds,
    }
  );

  await host.actions.refreshTileCacheStatus();
  assert.equal(host.localTileCacheStatus.tileCount, 342);

  await host.actions.preCacheBCOverview();
  assert.match(host.tileCacheNote, /Saved BC Overview/);
  assert.equal(host.tileCacheLastOp.downloaded, 280);

  await host.actions.preCacheCurrentMapArea();
  assert.deepEqual(calls[2], ['preCacheArea', -123.6, 48.35, -123.1, 48.7, 12]);
  assert.equal(host.localTileCacheStatus.tileCount, 386);

  await host.actions.clearCachedTiles();
  assert.equal(host.localTileCacheStatus.tileCount, 0);
  assert.match(host.tileCacheNote, /Cleared locally cached BGC map tiles/);

  // 4. createSpatialServiceBGCTileCachePort prefers generated SpatialService bindings and falls back to Wails Call.ByName
  const byNameCalls = [];
  const boundCalls = [];
  const boundPort = wb.createSpatialServiceBGCTileCachePort(
    {
      async GetBGCTileCacheStatus() {
        boundCalls.push('GetBGCTileCacheStatus');
        return sampleStatus;
      },
    },
    {
      async ByName(name, ...args) {
        byNameCalls.push([name, ...args]);
        return sampleStatus;
      },
    }
  );
  await boundPort.getStatus();
  assert.deepEqual(boundCalls, ['GetBGCTileCacheStatus']);
  assert.equal(byNameCalls.length, 0);

  await boundPort.preCacheArea(-123.5, 48.4, -123.2, 48.6, 12);
  assert.deepEqual(byNameCalls, [
    ['github.com/boostao/vpro/app.SpatialService.PreCacheBGCArea', -123.5, 48.4, -123.2, 48.6, 12],
  ]);
});
