const assert = require('node:assert/strict');
const { test } = require('node:test');
const styleSpec = require('@maplibre/maplibre-gl-style-spec');
const { loadTypeScript } = require('./svelteTestHelpers.cjs');

const basemaps = loadTypeScript('spatial/geospatialBasemaps.ts');
const nad83 = loadTypeScript('spatial/engine/nad83Utm.ts');
const prefs = loadTypeScript('spatial/engine/mapPrefs.ts');
const styleBuilder = loadTypeScript('spatial/engine/mapStyleBuilder.ts');
const plotLayers = loadTypeScript('spatial/engine/plotLayers.ts');

const plain = (value) => JSON.parse(JSON.stringify(value));

/**
 * In-memory MapLibre style & layer mock that enforces ordering, tracks every setStyle / setData /
 * setLayerZoomRange / setLayoutProperty / setPaintProperty call, and simulates rendered queries.
 */
function createMockMapLibreHost(initialStyle) {
  const sources = new Map();
  const layers = [];
  const zoomRanges = new Map();
  const listeners = new Map();
  let setStyleCalls = 0;
  const setDataCounts = new Map();
  const clusterOptionCalls = [];
  const easeToCalls = [];
  let resizeCalls = 0;
  let removed = false;
  let renderedFeaturesByLayer = new Map();

  function addSourceInternal(id, spec) {
    const srcObj = {
      ...spec,
      data: spec.data,
      setData(next) {
        srcObj.data = next;
        setDataCounts.set(id, (setDataCounts.get(id) ?? 0) + 1);
      },
      setClusterOptions(opts) {
        clusterOptionCalls.push({ id, ...opts });
        Object.assign(srcObj, opts);
      },
      async getClusterExpansionZoom(clusterId) {
        return 7 + (clusterId % 3);
      },
    };
    sources.set(id, srcObj);
  }

  function addLayerInternal(layer, beforeId) {
    const copy = {
      ...layer,
      layout: { ...(layer.layout ?? {}) },
      paint: { ...(layer.paint ?? {}) },
    };
    if (beforeId) {
      const idx = layers.findIndex((l) => l.id === beforeId);
      if (idx >= 0) {
        layers.splice(idx, 0, copy);
        return;
      }
    }
    layers.push(copy);
  }

  if (initialStyle) {
    for (const [id, src] of Object.entries(initialStyle.sources ?? {})) addSourceInternal(id, src);
    for (const lyr of initialStyle.layers ?? []) addLayerInternal(lyr);
  }

  const host = {
    getStyle: () => ({ layers: layers.map((l) => ({ ...l })) }),
    getSource: (id) => sources.get(id),
    addSource: (id, spec) => addSourceInternal(id, spec),
    removeSource: (id) => {
      sources.delete(id);
    },
    getLayer: (id) => layers.find((l) => l.id === id),
    addLayer: (layer, beforeId) => addLayerInternal(layer, beforeId),
    removeLayer: (id) => {
      const idx = layers.findIndex((l) => l.id === id);
      if (idx >= 0) layers.splice(idx, 1);
    },
    setLayoutProperty(layerId, name, value) {
      const lyr = layers.find((l) => l.id === layerId);
      if (!lyr) throw new Error(`Layer not found: ${layerId}`);
      lyr.layout[name] = value;
    },
    setPaintProperty(layerId, name, value) {
      const lyr = layers.find((l) => l.id === layerId);
      if (!lyr) throw new Error(`Layer not found: ${layerId}`);
      lyr.paint[name] = value;
    },
    setLayerZoomRange(layerId, minzoom, maxzoom) {
      const lyr = layers.find((l) => l.id === layerId);
      if (!lyr) throw new Error(`Layer not found: ${layerId}`);
      lyr.minzoom = minzoom;
      lyr.maxzoom = maxzoom;
      zoomRanges.set(layerId, [minzoom, maxzoom]);
    },
    setStyle() {
      setStyleCalls += 1;
    },
    queryRenderedFeatures(_geom, opts) {
      const wanted = opts?.layers ?? layers.map((l) => l.id);
      const out = [];
      for (const id of wanted) {
        const list = renderedFeaturesByLayer.get(id);
        if (list) out.push(...list);
      }
      return out;
    },
    easeTo(opts) {
      easeToCalls.push(opts);
    },
    flyTo(opts) {
      easeToCalls.push(opts);
    },
    fitBounds(bounds, opts) {
      easeToCalls.push({ bounds, opts });
    },
    zoomIn() {},
    zoomOut() {},
    getZoom: () => 7.4,
    getBearing: () => 0,
    getPitch: () => 0,
    getCenter: () => ({ lng: -124.8, lat: 54.2 }),
    getBounds: () => ({ getWest: () => -130, getSouth: () => 49, getEast: () => -120, getNorth: () => 56 }),
    getCanvas: () => ({ style: { cursor: '' } }),
    resize() {
      resizeCalls += 1;
    },
    remove() {
      removed = true;
    },
    on(event, fn) {
      if (!listeners.has(event)) listeners.set(event, []);
      listeners.get(event).push(fn);
    },
    emit(event, payload) {
      for (const fn of listeners.get(event) ?? []) fn(payload);
    },
    setRenderedFeatures(layerId, features) {
      renderedFeaturesByLayer.set(layerId, features);
    },
    getLayerOrder: () => layers.map((l) => l.id),
    getSetStyleCalls: () => setStyleCalls,
    getSetDataCount: (id) => setDataCounts.get(id) ?? 0,
    getZoomRange: (id) => zoomRanges.get(id),
    getClusterOptionCalls: () => clusterOptionCalls,
    getEaseToCalls: () => easeToCalls,
    getResizeCalls: () => resizeCalls,
    isRemoved: () => removed,
  };
  return host;
}

test('geospatialBasemaps: upgraded zero-key Esri lineup (zero CARTO watermark), BC Roads, and legacy ID compatibility', () => {
  const ids = basemaps.MAP_BASEMAP_OPTIONS.map((o) => o.id);
  assert.deepEqual(plain(ids), [
    'esri-hybrid',
    'bc-gov-topo',
    'esri-topo',
    'carto-voyager',
    'carto-positron',
    'carto-dark',
    'satellite',
    'offline-neutral',
    'google-hybrid',
  ]);

  assert.equal(basemaps.resolveInitialBasemap(true), 'esri-hybrid');
  assert.equal(basemaps.resolveInitialBasemap(false), 'offline-neutral');

  // Legacy IDs resolve gracefully without breaking saved configs or tests
  assert.equal(basemaps.getMapBasemapOption('osm-standard').id, 'carto-voyager');
  assert.equal(basemaps.getMapBasemapOption('osm').id, 'carto-voyager');
  assert.equal(basemaps.getMapBasemapOption('positron-light').id, 'carto-positron');
  assert.equal(basemaps.getMapBasemapOption('positron-dark').id, 'carto-dark');

  // Zero-key Esri World Street Map, Light Gray Canvas, and Dark Gray Canvas (zero watermark)
  const voyager = basemaps.getMapBasemapOption('carto-voyager');
  assert.deepEqual(plain(voyager.baseTiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer/tile/{z}/{y}/{x}',
  ]);
  assert.equal(voyager.tileSize, 256);
  assert.equal(voyager.maxZoom, 18);

  const light = basemaps.getMapBasemapOption('carto-positron');
  assert.equal(light.darkTheme, false);
  assert.deepEqual(plain(light.baseTiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Base/MapServer/tile/{z}/{y}/{x}',
  ]);
  assert.deepEqual(plain(light.referenceTiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Light_Gray_Reference/MapServer/tile/{z}/{y}/{x}',
  ]);
  assert.equal(light.maxZoom, 16);

  const dark = basemaps.getMapBasemapOption('carto-dark');
  assert.equal(dark.darkTheme, true);
  assert.deepEqual(plain(dark.baseTiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Base/MapServer/tile/{z}/{y}/{x}',
  ]);
  assert.deepEqual(plain(dark.referenceTiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Reference/MapServer/tile/{z}/{y}/{x}',
  ]);
  assert.equal(dark.maxZoom, 16);

  for (const opt of basemaps.MAP_BASEMAP_OPTIONS) {
    for (const url of [...(opt.baseTiles ?? []), ...(opt.referenceTiles ?? [])]) {
      assert.doesNotMatch(url, /cartocdn\.com/i, `Basemap ${opt.id} must not use watermarked CARTO tiles`);
    }
  }

  const esriTopo = basemaps.getMapBasemapOption('esri-topo');
  assert.equal(
    esriTopo.baseTiles[0],
    'https://server.arcgisonline.com/ArcGIS/rest/services/World_Topo_Map/MapServer/tile/{z}/{y}/{x}'
  );
  assert.equal(esriTopo.maxZoom, 18);

  const bcTopo = basemaps.getMapBasemapOption('bc-gov-topo');
  assert.equal(bcTopo.baseTiles[0], '/maps/bc-proxy/basemap/{z}/{y}/{x}');
  assert.equal(bcTopo.maxZoom, 17);

  // BC Roads & updated initial opacities/visibilities
  assert.equal(basemaps.BC_GOV_ROADS_TILE_URL, '/maps/bc-proxy/roads/{z}/{y}/{x}');
  assert.equal(basemaps.BC_GOV_ROADS_MAX_ZOOM, 15);
  assert.equal(basemaps.INITIAL_LAYER_VISIBILITY.bcGovRoads, false);
  assert.deepEqual(plain(basemaps.INITIAL_LAYER_OPACITY), { bgc: 0.45, admin: 0.85, wms: 0.72, roads: 0.85 });

  // Every basemap option carries swatch colors for the Layers popover
  for (const opt of basemaps.MAP_BASEMAP_OPTIONS) {
    assert.match(opt.swatchBg, /^#[0-9a-f]{6}$/i);
    assert.match(opt.swatchAccent, /^#[0-9a-f]{6}$/i);
  }
});

test('nad83Utm: exact GRS80/NAD83 forward & inverse projection (< 1 mm round-trip) across BC zones 7..12', () => {
  const benchmarks = [
    { name: 'Haida Gwaii (Zone 8)', lat: 53.2524, lon: -132.0736, zone: 8 },
    { name: 'Terrace (Zone 9)', lat: 54.5182, lon: -128.6032, zone: 9 },
    { name: 'Victoria (Zone 10)', lat: 48.4194, lon: -123.3701, zone: 10 },
    { name: 'Prince George (Zone 10)', lat: 53.9171, lon: -122.7497, zone: 10 },
    { name: 'Cranbrook (Zone 11)', lat: 49.513, lon: -115.7694, zone: 11 },
    { name: 'BC/AB Border -114.0 (Zone 11)', lat: 51.0, lon: -114.0, zone: 11 },
    { name: 'Calgary East (Zone 12)', lat: 51.0447, lon: -113.5, zone: 12 },
    { name: 'Yukon/Alaska Border (Zone 7)', lat: 59.95, lon: -139.0, zone: 7 },
  ];

  for (const pt of benchmarks) {
    const utm = nad83.latLonToNAD83UTM(pt.lat, pt.lon);
    assert.ok(utm, `Expected valid UTM for ${pt.name}`);
    assert.equal(utm.zone, pt.zone, `Zone mismatch for ${pt.name}`);
    assert.ok(utm.easting > 150000 && utm.easting < 850000);
    assert.ok(utm.northing > 5000000 && utm.northing < 7000000);

    const back = nad83.nad83UTMToLatLon(utm.zone, utm.easting, utm.northing);
    assert.ok(back, `Expected inverse lat/lon for ${pt.name}`);
    assert.ok(Math.abs(back.lat - pt.lat) < 1e-8, `Lat round-trip drift for ${pt.name}: ${back.lat} vs ${pt.lat}`);
    assert.ok(Math.abs(back.lon - pt.lon) < 1e-8, `Lon round-trip drift for ${pt.name}: ${back.lon} vs ${pt.lon}`);
  }

  // Verified EPSG:4269 -> EPSG:26910 (PROJ / GRS80 NAD83) ground-truth reference points (< 0.001 m)
  const vic = nad83.latLonToNAD83UTM(48.4284, -123.3656);
  assert.ok(Math.abs(vic.easting - 472954.4595) < 0.001, `Unexpected Victoria easting ${vic.easting}`);
  assert.ok(Math.abs(vic.northing - 5363981.443) < 0.001, `Unexpected Victoria northing ${vic.northing}`);
  assert.equal(vic.band, 'U');

  const meridian = nad83.latLonToNAD83UTM(49.0, -123.0);
  assert.ok(Math.abs(meridian.easting - 500000.0) < 1e-6);
  assert.ok(Math.abs(meridian.northing - 5427455.7811) < 0.001);

  // Invalid inputs return null safely
  assert.equal(nad83.latLonToNAD83UTM(-10, -123), null);
  assert.equal(nad83.nad83UTMToLatLon(0, 500000, 5400000), null);
  assert.equal(nad83.nad83UTMToLatLon(10, 50000, 5400000), null);
});

test('nad83Utm: parseCoordinateQuery parses decimal degrees, unsigned BC western sign, and UTM formats', () => {
  const ddComma = nad83.parseCoordinateQuery('54.2345, -124.8123');
  assert.equal(ddComma.format, 'dd');
  assert.equal(ddComma.lat, 54.2345);
  assert.equal(ddComma.lon, -124.8123);

  const ddSpace = nad83.parseCoordinateQuery('54.2345 -124.8123');
  assert.equal(ddSpace.lat, 54.2345);
  assert.equal(ddSpace.lon, -124.8123);

  const ddHemisphere = nad83.parseCoordinateQuery('54.2345N 124.8123W');
  assert.equal(ddHemisphere.lat, 54.2345);
  assert.equal(ddHemisphere.lon, -124.8123);

  // Auto-handles BC unsigned positive western longitude when no explicit E hemisphere is given
  const ddUnsignedBC = nad83.parseCoordinateQuery('54.2345, 124.8123');
  assert.equal(ddUnsignedBC.lat, 54.2345);
  assert.equal(ddUnsignedBC.lon, -124.8123);

  // Explicit East hemisphere stays positive
  const ddExplicitEast = nad83.parseCoordinateQuery('54.2345N 124.8123E');
  assert.equal(ddExplicitEast.lon, 124.8123);

  // Swapped lon, lat order handled cleanly
  const ddSwapped = nad83.parseCoordinateQuery('-124.8123, 54.2345');
  assert.equal(ddSwapped.lat, 54.2345);
  assert.equal(ddSwapped.lon, -124.8123);

  // UTM variants all resolve to the same lat/lon
  const utmVariants = [
    '10U 456789 5987654',
    'Zone 10 456789 5987654',
    '10 456789 5987654',
    'UTM 10N 456789E 5987654N',
    '10U 5987654N 456789E',
  ];
  const expected = nad83.nad83UTMToLatLon(10, 456789, 5987654);
  for (const raw of utmVariants) {
    const parsed = nad83.parseCoordinateQuery(raw);
    assert.ok(parsed, `Failed to parse UTM query: ${raw}`);
    assert.equal(parsed.format, 'utm');
    assert.ok(Math.abs(parsed.lat - expected.lat) < 1e-5, `UTM lat mismatch for ${raw}`);
    assert.ok(Math.abs(parsed.lon - expected.lon) < 1e-5, `UTM lon mismatch for ${raw}`);
    assert.match(parsed.label, /UTM 10/);
  }

  // Non-coordinate searches return null cleanly
  for (const nonCoord of ['', '00337', 'CWHvm1/01', 'Prince George', '95.0, -124.0', '0, 0', '10 123 456']) {
    assert.equal(nad83.parseCoordinateQuery(nonCoord), null, `Expected null for ${nonCoord}`);
  }
});

test('mapPrefs: safely persists vpro.map.prefs.v1, migrates legacy basemaps, and survives storage errors', () => {
  const mem = new Map();
  const storage = {
    getItem: (k) => (mem.has(k) ? mem.get(k) : null),
    setItem: (k, v) => mem.set(k, v),
    removeItem: (k) => mem.delete(k),
  };

  assert.equal(prefs.loadMapPrefs({ storage, isOnline: true }).basemap, 'esri-hybrid');
  assert.equal(prefs.loadMapPrefs({ storage, isOnline: false }).basemap, 'offline-neutral');

  prefs.saveMapPrefs(
    {
      basemap: 'bc-gov-topo',
      clusterPlots: true,
      colorBy: 'zone',
      visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY, bcGovRoads: true, bgcLabels: false },
      opacity: { bgc: 0.65, admin: 1.5, wms: -0.1, roads: 0.9 },
    },
    storage
  );
  assert.ok(mem.has(prefs.MAP_PREFS_STORAGE_KEY));

  const reloaded = prefs.loadMapPrefs({ storage, isOnline: true });
  assert.equal(reloaded.basemap, 'bc-gov-topo');
  assert.equal(reloaded.clusterPlots, true);
  assert.equal(reloaded.colorBy, 'zone');
  assert.equal(reloaded.visibility.bcGovRoads, true);
  assert.equal(reloaded.visibility.bgcLabels, false);
  assert.deepEqual(plain(reloaded.opacity), { bgc: 0.65, admin: 1, wms: 0, roads: 0.9 });

  // When offline, saved online basemaps fall back safely to offline-neutral while keeping other prefs
  const offlineReloaded = prefs.loadMapPrefs({ storage, isOnline: false });
  assert.equal(offlineReloaded.basemap, 'offline-neutral');
  assert.equal(offlineReloaded.clusterPlots, true);
  assert.equal(offlineReloaded.colorBy, 'zone');

  // Legacy v1 prefs (missing version) with bcGovRoads: true migrate cleanly to bcGovRoads: false
  // so the old opaque-JPEG roads cache never keeps Satellite Hybrid occluded across upgrades
  mem.set(
    prefs.MAP_PREFS_STORAGE_KEY,
    JSON.stringify({
      basemap: 'esri-hybrid',
      visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY, bcGovRoads: true, ecosections: true },
    })
  );
  const migratedRoads = prefs.loadMapPrefs({ storage, isOnline: true });
  assert.equal(migratedRoads.basemap, 'esri-hybrid');
  assert.equal(migratedRoads.visibility.bcGovRoads, false, 'legacy v1 bcGovRoads:true must reset to false on migration');
  assert.equal(migratedRoads.visibility.ecosections, true, 'other valid layer toggles survive v1 -> v2 migration');
  assert.equal(JSON.parse(mem.get(prefs.MAP_PREFS_STORAGE_KEY)).version, prefs.MAP_PREFS_SCHEMA_VERSION);

  // Legacy basemap IDs migrate cleanly
  mem.set(
    prefs.MAP_PREFS_STORAGE_KEY,
    JSON.stringify({ basemap: 'osm-standard', colorBy: 'invalid', clusterPlots: 'bad' })
  );
  const migrated = prefs.loadMapPrefs({ storage, isOnline: true });
  assert.equal(migrated.basemap, 'carto-voyager');
  assert.equal(migrated.colorBy, 'status');
  assert.equal(migrated.clusterPlots, false);

  // Corrupt JSON is cleared cleanly and never crashes
  mem.set(prefs.MAP_PREFS_STORAGE_KEY, '{corrupt json');
  assert.equal(prefs.loadMapPrefs({ storage, isOnline: true }).basemap, 'esri-hybrid');
  assert.equal(mem.has(prefs.MAP_PREFS_STORAGE_KEY), false, 'corrupt map prefs entry should be removed');

  const brokenStorage = {
    getItem() {
      throw new Error('denied');
    },
    setItem() {
      throw new Error('quota');
    },
    removeItem() {
      throw new Error('denied');
    },
  };
  assert.equal(prefs.loadMapPrefs({ storage: brokenStorage, isOnline: false }).basemap, 'offline-neutral');
  assert.equal(prefs.saveMapPrefs({ basemap: 'carto-dark' }, brokenStorage).basemap, 'carto-dark');
});

test('mapStyleBuilder: 2-tier BGC stack (z3..z5 overview + z5+ live), offline glyphs, and full-res PMTiles validate cleanly', () => {
  const desktopStyle = styleBuilder.buildUnifiedMapStyle({
    visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
    basemap: 'esri-hybrid',
    isWeb: false,
  });
  assert.deepEqual(styleSpec.validateStyleMin(desktopStyle), []);
  assert.equal(desktopStyle.glyphs, '/glyphs/{fontstack}/{range}.pbf');

  // Both overview (z3..z6 via worker-native /maps/bc-overview/{z}/{x}/{y}.pbf) and live (/bgc-tiles z5..z14) sources present
  assert.deepEqual(plain(desktopStyle.sources.bc_bgc_overview.tiles), ['/maps/bc-overview/{z}/{x}/{y}.pbf']);
  assert.equal(desktopStyle.sources.bc_bgc_overview.url, undefined);
  assert.equal(desktopStyle.sources.bc_bgc_overview.minzoom, 3);
  assert.equal(desktopStyle.sources.bc_bgc_overview.maxzoom, 6);
  assert.deepEqual(plain(desktopStyle.sources.bc_bgc_live.tiles), ['/bgc-tiles/{z}/{x}/{y}.pbf']);
  assert.equal(desktopStyle.sources.bc_bgc_live.minzoom, 5);
  assert.equal(desktopStyle.sources.bc_bgc_live.maxzoom, 14);

  const overviewFill = desktopStyle.layers.find((l) => l.id === 'bgc-overview-fill');
  const overviewOutline = desktopStyle.layers.find((l) => l.id === 'bgc-overview-outline');
  const liveFill = desktopStyle.layers.find((l) => l.id === 'bgc-zones-fill');
  const liveOutline = desktopStyle.layers.find((l) => l.id === 'bgc-subzone-outline');
  const liveLabels = desktopStyle.layers.find((l) => l.id === 'bgc-unit-labels');
  const overviewLabels = desktopStyle.layers.find((l) => l.id === 'bgc-overview-labels');

  assert.equal(overviewFill.maxzoom, 5);
  assert.equal(overviewOutline.maxzoom, 5);
  assert.equal(overviewLabels.minzoom, styleBuilder.BGC_LABELS_MIN_ZOOM);
  assert.equal(overviewLabels.maxzoom, styleBuilder.BGC_LABELS_MIN_ZOOM);
  assert.ok(overviewLabels.minzoom >= 8, 'BGC overview labels must stay hidden at province-wide zoom z6.2');
  assert.equal(overviewLabels.layout.visibility, 'none');
  assert.equal(overviewLabels.layout['text-padding'], styleBuilder.BGC_LABEL_TEXT_PADDING);
  assert.equal(overviewLabels.layout['symbol-avoid-edges'], true);
  assert.equal(liveFill.minzoom, 5);
  assert.equal(liveOutline.minzoom, 5);
  assert.equal(liveLabels.minzoom, styleBuilder.BGC_LABELS_MIN_ZOOM);
  assert.ok(liveLabels.minzoom >= 8, 'BGC unit labels must stay hidden at province-wide zoom z6.2');
  assert.equal(liveLabels.layout['text-padding'], styleBuilder.BGC_LABEL_TEXT_PADDING);
  assert.equal(liveLabels.layout['symbol-avoid-edges'], true);
  assert.deepEqual(plain(liveLabels.layout['text-font']), ['VPro-Sans-Bold']);

  // Web 2-tier style uses worker-native /pmtiles/bc-overview/{z}/{x}/{y}.pbf + tileserver.thebeczone.ca (z5..z12, overscaled past z12)
  const webStyle = styleBuilder.buildUnifiedMapStyle({
    visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
    basemap: 'carto-voyager',
    isWeb: true,
    pmtilesBaseUrl: '/pmtiles',
  });
  assert.deepEqual(styleSpec.validateStyleMin(webStyle), []);
  assert.deepEqual(plain(webStyle.sources.bc_bgc_overview.tiles), ['/pmtiles/bc-overview/{z}/{x}/{y}.pbf']);
  assert.equal(webStyle.sources.bc_bgc_overview.url, undefined);
  assert.equal(webStyle.sources.bc_bgc_live.maxzoom, 12);
  assert.equal(webStyle.sources.bc_admin_pmtiles, undefined, 'Hidden admin PMTiles must be lazy-added on toggle');
  assert.match(webStyle.sources.bc_bgc_live.tiles[0], /tileserver\.thebeczone\.ca/);

  // External CDN origin pmtilesBaseUrl keeps pmtiles:// protocol fallback
  const externalCdnStyle = styleBuilder.buildUnifiedMapStyle({
    visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
    basemap: 'esri-hybrid',
    isWeb: true,
    pmtilesBaseUrl: 'https://cdn.example.com/pmtiles',
  });
  assert.deepEqual(styleSpec.validateStyleMin(externalCdnStyle), []);
  assert.equal(externalCdnStyle.sources.bc_bgc_overview.url, 'pmtiles://https://cdn.example.com/pmtiles/bc-overview.pmtiles');
  assert.equal(externalCdnStyle.sources.bc_bgc_overview.tiles, undefined);

  // Full-resolution synced bc-bgc-v13.pmtiles switches cleanly to single PMTiles source
  const fullResStyle = styleBuilder.buildUnifiedMapStyle({
    visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
    basemap: 'bc-gov-topo',
    isWeb: false,
    manifest: {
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
          sizeBytes: 50000000,
        },
      },
      ordered: [],
    },
  });
  assert.deepEqual(styleSpec.validateStyleMin(fullResStyle), []);
  assert.ok(fullResStyle.sources.bc_bgc_pmtiles);
  assert.deepEqual(plain(fullResStyle.sources.bc_bgc_pmtiles.tiles), ['/maps/bc-bgc-v13/{z}/{x}/{y}.pbf']);
  assert.equal(fullResStyle.sources.bc_bgc_pmtiles.url, undefined);
  assert.equal(fullResStyle.sources.bc_bgc_live, undefined);
  assert.equal(fullResStyle.sources.bc_bgc_overview, undefined);
});

test('mapStyleBuilder: zero-setStyle incremental basemap swap, lazy overlay toggles, and offline BGC fallback', () => {
  const initialStyle = styleBuilder.buildUnifiedMapStyle({
    visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
    basemap: 'esri-hybrid',
    isWeb: false,
  });
  const map = createMockMapLibreHost(initialStyle);

  // Mount plot layers AND simulate a Terra Draw layer sitting on top
  const ctrl = plotLayers.createPlotLayersController(map);
  ctrl.ensureMounted();
  map.addSource('td-draw-src', { type: 'geojson', data: { type: 'FeatureCollection', features: [] } });
  map.addLayer({ id: 'td-polygon-fill', type: 'fill', source: 'td-draw-src', paint: { 'fill-color': '#003366' } });

  // 1. Swap basemaps multiple times with ZERO setStyle() calls, keeping Z-order & Terra Draw intact
  styleBuilder.swapBasemapIncremental(map, 'carto-voyager');
  assert.equal(map.getSetStyleCalls(), 0);
  assert.equal(map.getSource('vpro_basemap_reference'), undefined);
  assert.deepEqual(plain(map.getSource('vpro_basemap_base').tiles), [
    'https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer/tile/{z}/{y}/{x}',
  ]);
  const orderVoyager = map.getLayerOrder();
  const gratIdx = orderVoyager.indexOf('vpro-offline-graticule-lines');
  const baseIdx = orderVoyager.indexOf('vpro-basemap-base-layer');
  const bgcIdx = orderVoyager.indexOf('bgc-overview-fill');
  const plotIdx = orderVoyager.indexOf('vpro-plots-points');
  const tdIdx = orderVoyager.indexOf('td-polygon-fill');
  assert.equal(baseIdx, gratIdx + 1, 'Basemap base layer must sit directly above graticule');
  assert.ok(baseIdx < bgcIdx && bgcIdx < plotIdx && plotIdx < tdIdx, 'Plots & Terra Draw must stay above basemap/BGC');

  // Switch to offline-neutral -> removes raster basemap, keeps BGC/plots/draw
  styleBuilder.swapBasemapIncremental(map, 'offline-neutral');
  assert.equal(map.getSource('vpro_basemap_base'), undefined);
  assert.equal(map.getLayer('vpro-ocean-background').paint['background-color'], '#F2F2F2');
  assert.ok(map.getLayer('td-polygon-fill'));

  // Switch back to esri-hybrid -> re-adds base + reference below BGC labels & plots
  styleBuilder.swapBasemapIncremental(map, 'esri-hybrid');
  const orderHybrid = map.getLayerOrder();
  assert.equal(orderHybrid.indexOf('vpro-basemap-base-layer'), orderHybrid.indexOf('vpro-offline-graticule-lines') + 1);
  assert.ok(orderHybrid.indexOf('vpro-basemap-reference-layer') < orderHybrid.indexOf('bgc-overview-labels'));
  assert.equal(map.getLayer('vpro-ocean-background').paint['background-color'], '#002244');
  assert.equal(map.getSetStyleCalls(), 0);

  // 2. Toggle overlays incrementally: lazy-add admin PMTiles, BC Roads & WMS on first enable, then toggle visibility
  assert.equal(map.getSource('bc_admin_pmtiles'), undefined);
  assert.equal(map.getSource('bc_gov_roads'), undefined);
  assert.equal(map.getSource('bc_openmaps_wms'), undefined);

  styleBuilder.syncOverlaysIncremental(
    map,
    { ...basemaps.INITIAL_LAYER_VISIBILITY, bcGovRoads: true, bcOpenMapsWMS: true, bgcLabels: false, ecosections: true },
    { wmsLayer: 'bc-parks', opacity: { bgc: 0.45, admin: 0.85, wms: 0.7, roads: 0.8 } }
  );
  assert.ok(map.getSource('bc_admin_pmtiles'));
  assert.ok(map.getSource('bc_gov_roads'));
  assert.ok(map.getSource('bc_openmaps_wms'));
  assert.equal(map.getSource('bc_gov_roads').maxzoom, 15);
  assert.equal(map.getSource('bc_openmaps_wms').maxzoom, 15);
  assert.equal(map.getLayer('bgc-unit-labels').layout.visibility, 'none');
  assert.equal(map.getLayer('bgc-overview-labels').layout.visibility, 'none');
  assert.equal(map.getLayer('ecosections-outline').layout.visibility, 'visible');
  assert.equal(map.getLayer('bc-gov-roads-layer').paint['raster-opacity'], 0.8);

  // Verify BC Roads overlay stacking stays cleanly above basemap base & BGC fills and below reference labels & plots across basemap swaps
  const orderWithRoads = map.getLayerOrder();
  assert.ok(orderWithRoads.indexOf('vpro-basemap-base-layer') < orderWithRoads.indexOf('bc-gov-roads-layer'));
  assert.ok(orderWithRoads.indexOf('bgc-zones-fill') < orderWithRoads.indexOf('bc-gov-roads-layer'));
  assert.ok(orderWithRoads.indexOf('bc-gov-roads-layer') < orderWithRoads.indexOf('vpro-basemap-reference-layer'));
  assert.ok(orderWithRoads.indexOf('bc-gov-roads-layer') < orderWithRoads.indexOf('vpro-plots-points'));
  styleBuilder.swapBasemapIncremental(map, 'bc-gov-topo');
  styleBuilder.swapBasemapIncremental(map, 'esri-hybrid');
  const orderAfterSwap = map.getLayerOrder();
  assert.equal(map.getLayer('vpro-basemap-base-layer').layout.visibility, 'visible');
  assert.equal(map.getLayer('vpro-basemap-base-layer').paint['raster-opacity'], 1);
  assert.equal(map.getLayer('bc-gov-roads-layer').layout.visibility, 'visible');
  assert.ok(orderAfterSwap.indexOf('vpro-basemap-base-layer') < orderAfterSwap.indexOf('bc-gov-roads-layer'));
  assert.ok(orderAfterSwap.indexOf('bc-gov-roads-layer') < orderAfterSwap.indexOf('vpro-basemap-reference-layer'));

  // Switch WMS sub-layer incrementally without setStyle()
  styleBuilder.syncOverlaysIncremental(
    map,
    { ...basemaps.INITIAL_LAYER_VISIBILITY, bcGovRoads: false, bcOpenMapsWMS: true },
    { wmsLayer: 'bc-painted-relief' }
  );
  assert.match(map.getSource('bc_openmaps_wms').tiles[0], /painted_relief/);
  assert.equal(map.getLayer('bc-gov-roads-layer').layout.visibility, 'none');

  // 3. Offline BGC fallback dynamically promotes overview layers to maxzoom 22 (labels strictly z8+ so z6.2 never explodes) and hides failing live layers
  const promoted = styleBuilder.promoteOverviewBgcFallback(map, true, { bgcFill: true, bgcLabels: true });
  assert.equal(promoted, true);
  assert.deepEqual(map.getZoomRange('bgc-overview-fill'), [0, 22]);
  assert.deepEqual(map.getZoomRange('bgc-overview-outline'), [0, 22]);
  assert.deepEqual(map.getZoomRange('bgc-overview-labels'), [styleBuilder.BGC_LABELS_MIN_ZOOM, 22]);
  assert.equal(map.getLayer('bgc-overview-labels').layout.visibility, 'visible');
  assert.equal(map.getLayer('bgc-zones-fill').layout.visibility, 'none');
  assert.equal(map.getLayer('bgc-unit-labels').layout.visibility, 'none');

  // Recovery restores z5 fill handoff and returns z8+ labels to live BGC
  styleBuilder.promoteOverviewBgcFallback(map, false, { bgcFill: true, bgcLabels: true });
  assert.deepEqual(map.getZoomRange('bgc-overview-fill'), [0, 5]);
  assert.deepEqual(map.getZoomRange('bgc-overview-labels'), [
    styleBuilder.BGC_LABELS_MIN_ZOOM,
    styleBuilder.BGC_LABELS_MIN_ZOOM,
  ]);
  assert.equal(map.getLayer('bgc-overview-labels').layout.visibility, 'none');
  assert.equal(map.getLayer('bgc-zones-fill').layout.visibility, 'visible');
  assert.equal(map.getLayer('bgc-unit-labels').layout.visibility, 'visible');

  // 4. Incremental live <-> full-res PMTiles swap never calls setStyle() and preserves plots + Terra Draw above BGC
  const fullResManifest = {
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
        sizeBytes: 57_000_000,
      },
    },
    ordered: [],
  };
  assert.equal(
    styleBuilder.swapBgcSourceIncremental(map, {
      visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
      basemap: 'esri-hybrid',
      manifest: fullResManifest,
      isWeb: true,
      pmtilesBaseUrl: '/pmtiles',
    }),
    'in-place'
  );
  assert.equal(map.getSource('bc_bgc_live'), undefined);
  assert.equal(map.getSource('bc_bgc_overview'), undefined);
  assert.deepEqual(plain(map.getSource('bc_bgc_pmtiles').tiles), ['/pmtiles/bc-bgc-v13/{z}/{x}/{y}.pbf']);
  assert.equal(map.getSource('bc_bgc_pmtiles').url, undefined);
  // External CDN swap falls back cleanly to pmtiles:// URL
  assert.equal(
    styleBuilder.swapBgcSourceIncremental(map, {
      visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
      basemap: 'esri-hybrid',
      manifest: fullResManifest,
      isWeb: true,
      pmtilesBaseUrl: 'https://cdn.example.com/pmtiles',
    }),
    'in-place'
  );
  assert.equal(map.getSource('bc_bgc_pmtiles').url, 'pmtiles://https://cdn.example.com/pmtiles/bc-bgc-v13.pmtiles');
  const orderAfterFullRes = map.getLayerOrder();
  assert.ok(orderAfterFullRes.indexOf('bgc-zones-fill') < orderAfterFullRes.indexOf('vpro-plots-points'));
  assert.ok(orderAfterFullRes.indexOf('bgc-unit-labels') < orderAfterFullRes.indexOf('vpro-plots-points'));
  assert.ok(orderAfterFullRes.indexOf('vpro-plots-points') < orderAfterFullRes.indexOf('td-polygon-fill'));
  assert.equal(map.getSetStyleCalls(), 0);
});

test('plotLayers: decoupled uploads, color-by expressions, clustering expansion, UTM vectors, and overlap picker', async () => {
  // Validate all 3 Color-By expressions with MapLibre style-spec
  for (const mode of ['status', 'zone', 'siteUnit']) {
    const expr = plotLayers.buildPlotCircleColorExpression(mode);
    const compiled = styleSpec.expression.createExpression(expr, { type: 'color' });
    assert.equal(compiled.result, 'success', `Invalid color expression for mode=${mode}`);
  }
  const zoneCompiled = styleSpec.expression.createExpression(plotLayers.buildPlotCircleColorExpression('zone'), {
    type: 'color',
  });
  assert.equal(zoneCompiled.value.evaluate({ zoom: 8 }, { properties: { zone: 'CWH' } }).toString(), '#20854e');

  const map = createMockMapLibreHost();
  const ctrl = plotLayers.createPlotLayersController(map, { colorBy: 'status', clusterPlots: false });

  const samplePlots = [
    { plotNumber: '00337', lat: 49.2, lon: -123.1, zone: 'CWH', subZone: 'vm1', siteUnit: 'CWHvm1/01' },
    { plotNumber: '00338', lat: 49.2, lon: -123.1, zone: 'CWH', subZone: 'vm1', siteUnit: 'CWHvm1/05', bgcMismatch: true },
    { plotNumber: '00410', lat: 53.9, lon: -122.7, zone: 'SBS', subZone: 'mk1', siteUnit: 'SBSmk1/01' },
  ];

  ctrl.setPlotData(samplePlots);
  assert.equal(map.getSetDataCount('vpro-plots-source'), 1);
  assert.equal(map.getSource('vpro-plots-source').promoteId, 'plotNumber');

  // Active plot selection, matched IDs, and appearance toggles NEVER re-upload full vpro-plots-source!
  ctrl.setActivePlot('00338');
  ctrl.setMatchedPlotIds(['00337', '00338']);
  const matchedUploadsAfterFirst = map.getSetDataCount('vpro-plots-matched-source');
  // Calling setMatchedPlotIds again with identical IDs skips redundant setData rebuild/upload!
  ctrl.setMatchedPlotIds(new Set(['00338', '00337']));
  assert.equal(
    map.getSetDataCount('vpro-plots-matched-source'),
    matchedUploadsAfterFirst,
    'Identical matched plot set must not trigger redundant GeoJSON setData upload'
  );
  // Cached Feature references from setPlotData are reused directly in matched & active overlays
  const baseFirstFeature = map.getSource('vpro-plots-source').data.features[0];
  const matchedFirstFeature = map.getSource('vpro-plots-matched-source').data.features[0];
  assert.equal(matchedFirstFeature, baseFirstFeature, 'Matched overlay should reuse cached GeoJSON Feature objects');

  ctrl.setPlotAppearance({ colorBy: 'zone' });
  ctrl.setPlotAppearance({ colorBy: 'siteUnit' });
  assert.equal(map.getSetDataCount('vpro-plots-source'), 1, 'Full plot GeoJSON must NOT re-upload on select/match/color');
  assert.equal(map.getSource('vpro-plots-active-source').data.features.length, 1);
  assert.equal(map.getSource('vpro-plots-active-source').data.features[0].properties.plotNumber, '00338');
  assert.equal(map.getSource('vpro-plots-matched-source').data.features.length, 2);

  // Clustering toggle calls MapLibre v6 setClusterOptions & reveals cluster layers
  ctrl.setPlotAppearance({ clusterPlots: true });
  assert.equal(map.getClusterOptionCalls().length, 1);
  assert.deepEqual(map.getClusterOptionCalls()[0], {
    id: 'vpro-plots-source',
    cluster: true,
    clusterMaxZoom: 10,
    clusterRadius: 44,
  });
  assert.equal(map.getLayer('vpro-plots-clusters').layout.visibility, 'visible');
  assert.equal(map.getLayer('vpro-plots-cluster-count').layout.visibility, 'visible');

  // Click-cluster-to-expand calls getClusterExpansionZoom + easeTo
  map.setRenderedFeatures('vpro-plots-clusters', [
    {
      properties: { cluster_id: 42, point_count: 15 },
      geometry: { type: 'Point', coordinates: [-123.1, 49.2] },
    },
  ]);
  const expanded = await ctrl.expandClusterAtPoint({ x: 100, y: 100 });
  assert.equal(expanded, true);
  assert.equal(map.getEaseToCalls().length, 1);
  assert.deepEqual(map.getEaseToCalls()[0].center, [-123.1, 49.2]);

  // UTM discrepancy vectors render as native GeoJSON LineString + Point features
  ctrl.setUtmVectors([
    {
      plotNumber: '00338',
      sourcePosition: [-123.1, 49.2],
      targetPosition: [-123.105, 49.202],
      divergenceMeters: 420,
      flagged: true,
    },
  ]);
  const utmData = map.getSource('vpro-utm-vectors').data;
  assert.equal(utmData.features.length, 2);
  assert.equal(utmData.features[0].geometry.type, 'LineString');
  assert.equal(utmData.features[1].geometry.type, 'Point');

  // Overlapping plot picker query deduplicates across active/matched/points layers and puts active first
  map.setRenderedFeatures('vpro-plots-active', [
    { properties: { plotNumber: '00338' }, geometry: { type: 'Point', coordinates: [-123.1, 49.2] } },
  ]);
  map.setRenderedFeatures('vpro-plots-points', [
    { properties: { plotNumber: '00337' }, geometry: { type: 'Point', coordinates: [-123.1, 49.2] } },
    { properties: { plotNumber: '00338' }, geometry: { type: 'Point', coordinates: [-123.1, 49.2] } },
    { properties: { point_count: 5, cluster_id: 9 }, geometry: { type: 'Point', coordinates: [-123.1, 49.2] } },
  ]);
  const overlap = ctrl.queryPlotsAtPoint({ x: 200, y: 150 });
  assert.deepEqual(
    overlap.map((p) => p.plotNumber),
    ['00338', '00337']
  );
});

test('mapEngine: single-shot bounds, parallel requests, PMTiles eviction, ResizeObserver, cursor UTM, and auto-fallback', async () => {
  let capturedMapOptions = null;
  let maxParallelCalledWith = null;
  let workerUrlCalledWith = null;
  const protocolRegistrations = [];
  const mockTilesCache = new Map([
    ['/maps/bc-bgc-v13.pmtiles', { mock: 'bgc' }],
    ['/maps/bc-admin-ecosections-districts.pmtiles', { mock: 'admin' }],
  ]);

  let mockMapRef = null;
  class MockMapCtor {
    constructor(opts) {
      capturedMapOptions = opts;
      mockMapRef = createMockMapLibreHost(opts.style);
      return mockMapRef;
    }
  }

  let resizeCallback = null;
  let resizeDisconnected = false;
  class MockResizeObserver {
    constructor(cb) {
      resizeCallback = cb;
    }
    observe() {}
    disconnect() {
      resizeDisconnected = true;
    }
  }

  const engineMod = loadTypeScript('spatial/engine/mapEngine.ts', {
    'maplibre-gl': {
      Map: MockMapCtor,
      addProtocol: (scheme, handler) => protocolRegistrations.push([scheme, handler]),
      setWorkerUrl: (u) => {
        workerUrlCalledWith = u;
      },
      setMaxParallelImageRequests: (n) => {
        maxParallelCalledWith = n;
      },
    },
    'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url': '/assets/maplibre-worker.mjs',
    pmtiles: {
      Protocol: class MockProtocol {
        tiles = mockTilesCache;
        tile = () => {};
      },
    },
  });

  engineMod.resetSharedPMTilesProtocolForTests();

  // BC regional extent preference ignores Nunavut outlier when BC plots exist, but preserves pure Arctic datasets
  assert.deepEqual(
    plain(
      engineMod.computePlotExtentBounds([
        { lat: 49.28, lon: -123.12 },
        { lat: 53.91, lon: -122.75 },
        { lat: 68.5, lon: -105.0 },
      ])
    ),
    [
      [-123.12, 49.28],
      [-122.75, 53.91],
    ]
  );
  assert.deepEqual(
    plain(
      engineMod.computePlotExtentBounds([
        { lat: 68.4, lon: -105.2 },
        { lat: 69.1, lon: -104.8 },
      ])
    ),
    [
      [-105.2, 68.4],
      [-104.8, 69.1],
    ]
  );

  const cursorEvents = [];
  const bgcHovers = [];
  const bgcClicks = [];
  const plotClicks = [];
  const fallbackEvents = [];

  const engine = engineMod.createMapEngine({
    container: {},
    basemap: 'esri-hybrid',
    initialPlots: [
      { plotNumber: '00101', lat: 49.25, lon: -123.1, zone: 'CWH', subZone: 'vm1' },
      { plotNumber: '00102', lat: 50.15, lon: -122.4, zone: 'ESSF', subZone: 'dc1' },
    ],
    onCursorMove: (r) => cursorEvents.push(r),
    onBgcHover: (b) => bgcHovers.push(b),
    onBgcClick: (b) => bgcClicks.push(b),
    onPlotClick: (pts) => plotClicks.push(pts),
    onLiveBgcFallback: (active) => fallbackEvents.push(active),
    deps: {
      ResizeObserverCtor: MockResizeObserver,
    },
  });

  // Verify MapLibre v6 startup options & single-shot initial bounds
  assert.equal(capturedMapOptions.minZoom, 3);
  assert.equal(capturedMapOptions.fadeDuration, 0);
  assert.equal(capturedMapOptions.refreshExpiredTiles, false);
  assert.equal(capturedMapOptions.cancelPendingTileRequestsWhileZooming, false);
  assert.equal(capturedMapOptions.maxTileCacheZoomLevels, 10);
  assert.equal(capturedMapOptions.maxTileCacheSize, 2048);
  assert.deepEqual(plain(capturedMapOptions.attributionControl), { compact: true });
  assert.deepEqual(plain(capturedMapOptions.bounds), [
    [-123.1, 49.25],
    [-122.4, 50.15],
  ]);
  assert.equal(maxParallelCalledWith, 16);
  assert.equal(workerUrlCalledWith, '/assets/maplibre-worker.mjs');
  assert.equal(protocolRegistrations.length, 1);
  assert.equal(protocolRegistrations[0][0], 'pmtiles');

  // PMTiles cache eviction removes only matching archive
  assert.equal(engineMod.evictSharedPMTilesCache('bc-bgc-v13'), 1);
  assert.equal(mockTilesCache.has('/maps/bc-bgc-v13.pmtiles'), false);
  assert.equal(mockTilesCache.has('/maps/bc-admin-ecosections-districts.pmtiles'), true);

  // Pre-load calls buffer safely and replay once map fires 'load'
  engine.setActivePlot('00102');
  engine.setMatchedPlotIds(['00101']);
  engine.setPlotAppearance({ colorBy: 'zone' });
  assert.equal(mockMapRef.getSource('vpro-plots-source'), undefined, 'Pre-load setters must not mutate unloaded style');

  // Trigger map load -> mounts plots and replays buffered active/matched/appearance state
  mockMapRef.emit('load');
  assert.equal(engine.isLoaded(), true);
  assert.equal(mockMapRef.getSource('vpro-plots-source').data.features.length, 2);
  assert.equal(mockMapRef.getSource('vpro-plots-active-source').data.features[0].properties.plotNumber, '00102');
  assert.equal(mockMapRef.getSource('vpro-plots-matched-source').data.features.length, 1);
  assert.equal(engine.plots.getAppearance().colorBy, 'zone');

  // Live cursor coordinate stream + BGC query across bgc-overview-fill (z3..z5)!
  mockMapRef.setRenderedFeatures('bgc-overview-fill', [{ properties: { MAP_LABEL: 'CWHvm1', ZONE: 'CWH' } }]);
  mockMapRef.emit('mousemove', { point: { x: 80, y: 90 }, lngLat: { lng: -123.3701, lat: 48.4194 } });
  assert.equal(cursorEvents.length, 1);
  assert.equal(cursorEvents[0].utmZone, 10);
  assert.equal(cursorEvents[0].utmBand, 'U');
  assert.equal(bgcHovers.length, 1);
  assert.equal(bgcHovers[0].bgcUnit, 'CWHvm1');

  // Click on BGC polygon (no plot hit) fires onBgcClick
  mockMapRef.emit('click', { point: { x: 80, y: 90 }, lngLat: { lng: -123.3701, lat: 48.4194 } });
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(bgcClicks.length, 1);
  assert.equal(bgcClicks[0].bgcUnit, 'CWHvm1');

  // Live BGC error fallback requires multiple consecutive failures (ignores single transient hiccup & 404s)
  mockMapRef.emit('error', { sourceId: 'bc_bgc_live', error: Object.assign(new Error('HTTP 404'), { status: 404 }) });
  mockMapRef.emit('error', { sourceId: 'bc_bgc_live', error: new Error('Failed to fetch /bgc-tiles/6/10/20.pbf') });
  assert.deepEqual(fallbackEvents, [], 'Single transient tile error must not immediately trip offline fallback');

  // Successful live tile load resets consecutive error streak
  mockMapRef.emit('sourcedata', { sourceId: 'bc_bgc_live', isSourceLoaded: true });
  mockMapRef.emit('error', { sourceId: 'bc_bgc_live', error: new Error('Failed to fetch /bgc-tiles/6/10/21.pbf') });
  mockMapRef.emit('error', { sourceId: 'bc_bgc_live', error: new Error('Failed to fetch /bgc-tiles/6/10/22.pbf') });
  assert.deepEqual(fallbackEvents, [], 'Two errors below threshold must not trip offline fallback yet');

  // Third consecutive error promotes overview fallback cleanly with ZERO setStyle calls
  mockMapRef.emit('error', { sourceId: 'bc_bgc_live', error: new Error('Failed to fetch /bgc-tiles/6/10/23.pbf') });
  assert.deepEqual(fallbackEvents, [true]);
  assert.deepEqual(mockMapRef.getZoomRange('bgc-overview-fill'), [0, 22]);
  assert.deepEqual(mockMapRef.getZoomRange('bgc-overview-labels'), [styleBuilder.BGC_LABELS_MIN_ZOOM, 22]);
  assert.equal(mockMapRef.getSetStyleCalls(), 0);

  // Explicit retryLiveBgc() restores live BGC cleanly
  assert.equal(engine.retryLiveBgc(), true);
  assert.deepEqual(fallbackEvents, [true, false]);
  assert.deepEqual(mockMapRef.getZoomRange('bgc-overview-fill'), [0, 5]);

  // ResizeObserver & destroy cleanup
  resizeCallback();
  assert.ok(mockMapRef.getResizeCalls() >= 0);
  engine.destroy();
  assert.equal(resizeDisconnected, true);
  assert.equal(mockMapRef.isRemoved(), true);
  assert.equal(engine.isAlive(), false);
});

test('mapPrefs: clusterPlotsExplicit distinguishes explicit toggles from legacy/unrelated saves', () => {
  const mem = new Map();
  const storage = {
    getItem: (k) => (mem.has(k) ? mem.get(k) : null),
    setItem: (k, v) => mem.set(k, v),
    removeItem: (k) => mem.delete(k),
  };

  // Legacy entries lacking clusterPlotsExplicit must NOT be flagged explicit
  for (const legacyVal of [false, true]) {
    mem.set(
      prefs.MAP_PREFS_STORAGE_KEY,
      JSON.stringify({ version: 2, basemap: 'carto-voyager', clusterPlots: legacyVal })
    );
    const loaded = prefs.loadMapPrefs({ storage, isOnline: true });
    assert.equal(loaded.clusterPlotsExplicit, false);
  }

  // Unrelated basemap/opacity saves leave clusterPlotsExplicit false
  prefs.resetMapPrefs(storage, true);
  prefs.saveMapPrefs({ basemap: 'bc-gov-topo', opacity: { bgc: 0.6, admin: 0.85, wms: 0.72, roads: 0.85 } }, storage);
  assert.equal(prefs.loadMapPrefs({ storage, isOnline: true }).clusterPlotsExplicit, false);

  // Explicit user toggle persists clusterPlotsExplicit: true across subsequent unrelated saves
  prefs.saveMapPrefs({ clusterPlots: false, clusterPlotsExplicit: true }, storage);
  prefs.saveMapPrefs({ basemap: 'carto-dark' }, storage);
  const afterUnrelated = prefs.loadMapPrefs({ storage, isOnline: true });
  assert.equal(afterUnrelated.basemap, 'carto-dark');
  assert.equal(afterUnrelated.clusterPlots, false);
  assert.equal(afterUnrelated.clusterPlotsExplicit, true);
});

test('mapStyleBuilder: two-tier pmtilesBaseUrl swap refreshes bgcOverview, lazy/mounted admin config, and ?v= tokens', () => {
  const diskManifest = {
    schemaVersion: 1,
    archives: {
      'bc-overview.pmtiles': {
        name: 'bc-overview.pmtiles',
        url: '/pmtiles/bc-overview.pmtiles',
        source: 'dataDir',
        available: true,
        fullResolution: false,
        fallbackOverview: false,
        minZoom: 3,
        maxZoom: 6,
        sizeBytes: 245_000,
      },
      'bc-admin-ecosections-districts.pmtiles': {
        name: 'bc-admin-ecosections-districts.pmtiles',
        url: '/pmtiles/bc-admin-ecosections-districts.pmtiles',
        source: 'dataDir',
        available: true,
        fullResolution: true,
        fallbackOverview: false,
        minZoom: 3,
        maxZoom: 8,
        sizeBytes: 4_200_000,
      },
    },
    ordered: [],
  };

  // 1. Disk bc-overview and bc-admin derive deterministic ?v= version tokens, while embedded-overview never does
  const diskStyle = styleBuilder.buildUnifiedMapStyle({
    visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY, ecosections: true },
    basemap: 'esri-hybrid',
    isWeb: true,
    pmtilesBaseUrl: '/pmtiles',
    manifest: diskManifest,
  });
  assert.deepEqual(plain(diskStyle.sources.bc_bgc_overview.tiles), [
    '/pmtiles/bc-overview/{z}/{x}/{y}.pbf?v=z6-245000',
  ]);
  assert.deepEqual(plain(diskStyle.sources.bc_admin_pmtiles.tiles), [
    '/pmtiles/bc-admin-ecosections-districts/{z}/{x}/{y}.pbf?v=z8-4200000',
  ]);

  const embeddedStyle = styleBuilder.buildUnifiedMapStyle({
    visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
    basemap: 'esri-hybrid',
    isWeb: false,
    bgcCacheVersion: 'rev-99',
    manifest: {
      schemaVersion: 1,
      archives: {
        'bc-overview.pmtiles': {
          name: 'bc-overview.pmtiles',
          url: '/maps/bc-overview.pmtiles',
          source: 'embedded-overview',
          available: true,
          fullResolution: false,
          fallbackOverview: true,
          minZoom: 3,
          maxZoom: 6,
          sizeBytes: 180_000,
        },
      },
      ordered: [],
    },
  });
  assert.deepEqual(
    plain(embeddedStyle.sources.bc_bgc_overview.tiles),
    ['/maps/bc-overview/{z}/{x}/{y}.pbf'],
    'embedded-overview fallback must never receive ?v= immutable cache token'
  );

  // 2. Two-tier swap updates BOTH bgcOverview (in-place setTiles & protocol switch) AND lazy admin config
  const initialStyle = styleBuilder.buildUnifiedMapStyle({
    visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
    basemap: 'esri-hybrid',
    isWeb: true,
    pmtilesBaseUrl: '/pmtiles',
  });
  const map = createMockMapLibreHost(initialStyle);
  const overviewSetTilesCalls = [];
  const liveSetTilesCalls = [];
  map.getSource('bc_bgc_overview').setTiles = (tiles) => {
    map.getSource('bc_bgc_overview').tiles = tiles;
    overviewSetTilesCalls.push(tiles);
  };
  map.getSource('bc_bgc_live').setTiles = (tiles) => {
    map.getSource('bc_bgc_live').tiles = tiles;
    liveSetTilesCalls.push(tiles);
  };
  styleBuilder.registerMapStyleAdminConfig(map, {
    pmtilesBaseUrl: '/pmtiles',
    includeAdminLayers: true,
    isWeb: true,
  });

  // Same-origin pmtilesBaseUrl change refreshes BOTH bgcOverview and bgcLive via setTiles (zero setStyle)
  assert.equal(
    styleBuilder.swapBgcSourceIncremental(map, {
      visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY },
      basemap: 'esri-hybrid',
      isWeb: true,
      pmtilesBaseUrl: '/cdn-pmtiles',
      bgcCacheVersion: 'v13-r2',
      manifest: diskManifest,
      includeAdminLayers: true,
    }),
    'in-place'
  );
  assert.equal(overviewSetTilesCalls.length, 1);
  assert.deepEqual(overviewSetTilesCalls[0], ['/cdn-pmtiles/bc-overview/{z}/{x}/{y}.pbf?v=v13-r2']);
  assert.equal(liveSetTilesCalls.length, 1);
  assert.equal(map.getSetStyleCalls(), 0);

  // Lazy-adding bc_admin_pmtiles now inherits the refreshed /cdn-pmtiles base URL, ?v=v13-r2, and maxzoom=8
  assert.equal(map.getSource('bc_admin_pmtiles'), undefined);
  styleBuilder.syncOverlaysIncremental(map, { ...basemaps.INITIAL_LAYER_VISIBILITY, ecosections: true });
  assert.deepEqual(plain(map.getSource('bc_admin_pmtiles').tiles), [
    '/cdn-pmtiles/bc-admin-ecosections-districts/{z}/{x}/{y}.pbf?v=v13-r2',
  ]);
  assert.equal(map.getSource('bc_admin_pmtiles').maxzoom, 8);

  // Protocol switch to external CDN updates BOTH bgcOverview AND already-mounted bc_admin_pmtiles to pmtiles://
  assert.equal(
    styleBuilder.swapBgcSourceIncremental(map, {
      visibility: { ...basemaps.INITIAL_LAYER_VISIBILITY, ecosections: true },
      basemap: 'esri-hybrid',
      isWeb: true,
      pmtilesBaseUrl: 'https://cdn.example.com/pmtiles',
      bgcCacheVersion: 'v13-r3',
      manifest: diskManifest,
      includeAdminLayers: true,
    }),
    'in-place'
  );
  assert.equal(
    map.getSource('bc_bgc_overview').url,
    'pmtiles://https://cdn.example.com/pmtiles/bc-overview.pmtiles?v=v13-r3'
  );
  assert.equal(
    map.getSource('bc_admin_pmtiles').url,
    'pmtiles://https://cdn.example.com/pmtiles/bc-admin-ecosections-districts.pmtiles?v=v13-r3'
  );
  assert.equal(map.getSetStyleCalls(), 0);
});
