const assert = require('node:assert/strict');
const { test } = require('node:test');
const { loadTypeScript } = require('./svelteTestHelpers.cjs');

const metrics = loadTypeScript('spatial/draw/geometryMetrics.ts');
const drawMod = loadTypeScript('spatial/draw/mapDrawController.ts', {
  'terra-draw': require('terra-draw'),
  'terra-draw-maplibre-gl-adapter': require('terra-draw-maplibre-gl-adapter'),
});

function createMockEventTarget() {
  const map = new Map();
  return {
    addEventListener(type, fn) {
      if (!map.has(type)) map.set(type, new Set());
      map.get(type).add(fn);
    },
    removeEventListener(type, fn) {
      map.get(type)?.delete(fn);
    },
    dispatch(type, event = {}) {
      const listeners = map.get(type);
      if (!listeners) return;
      for (const fn of Array.from(listeners)) fn(event);
    },
    listenerCount(type) {
      return map.get(type)?.size ?? 0;
    },
  };
}

function createMockMapLibreHost() {
  const canvasEvents = createMockEventTarget();
  const mapEvents = createMockEventTarget();
  const canvas = {
    style: {
      cursor: '',
      removeProperty(prop) {
        if (prop === 'cursor') this.cursor = '';
      },
    },
    getBoundingClientRect: () => ({ left: 0, top: 0, width: 1000, height: 800 }),
    addEventListener: canvasEvents.addEventListener.bind(canvasEvents),
    removeEventListener: canvasEvents.removeEventListener.bind(canvasEvents),
    dispatch: canvasEvents.dispatch.bind(canvasEvents),
  };

  const sources = new Map();
  const layers = new Map();
  const dragPan = {
    _enabled: true,
    isEnabled() {
      return this._enabled;
    },
    enable() {
      this._enabled = true;
    },
    disable() {
      this._enabled = false;
    },
  };
  const dragRotate = {
    _enabled: true,
    isEnabled() {
      return this._enabled;
    },
    enable() {
      this._enabled = true;
    },
    disable() {
      this._enabled = false;
    },
  };
  const doubleClickZoom = {
    _enabled: true,
    enable() {
      this._enabled = true;
    },
    disable() {
      this._enabled = false;
    },
  };

  const map = {
    version: '6.20.0',
    getContainer: () => canvas,
    getCanvas: () => canvas,
    dragPan,
    dragRotate,
    doubleClickZoom,
    project({ lng, lat }) {
      return { x: (lng + 130) * 50, y: (60 - lat) * 50 };
    },
    unproject({ x, y }) {
      return { lng: -130 + x / 50, lat: 60 - y / 50 };
    },
    addSource(id, spec) {
      sources.set(id, {
        spec,
        data: spec.data,
        setData(next) {
          this.data = next;
        },
      });
    },
    getSource: (id) => sources.get(id),
    removeSource(id) {
      sources.delete(id);
    },
    addLayer(layer) {
      layers.set(layer.id, layer);
    },
    getLayer: (id) => layers.get(id),
    removeLayer(id) {
      layers.delete(id);
    },
    moveLayer() {},
    hasImage: () => false,
    on: mapEvents.addEventListener.bind(mapEvents),
    off: mapEvents.removeEventListener.bind(mapEvents),
    emitStyleReload() {
      sources.clear();
      layers.clear();
      mapEvents.dispatch('style.load');
    },
  };

  function clickAt(lng, lat) {
    const { x, y } = map.project({ lng, lat });
    const base = {
      isPrimary: true,
      button: 0,
      clientX: x,
      clientY: y,
      target: canvas,
      preventDefault() {},
    };
    canvas.dispatch('pointerdown', base);
    canvas.dispatch('pointerup', base);
    canvas.dispatch('click', base);
  }

  return { map, canvas, sources, layers, clickAt };
}

function withSyncRAF(fn) {
  const origRAF = globalThis.requestAnimationFrame;
  const origCAF = globalThis.cancelAnimationFrame;
  globalThis.requestAnimationFrame = (cb) => {
    cb(0);
    return 1;
  };
  globalThis.cancelAnimationFrame = () => {};
  try {
    return fn();
  } finally {
    if (origRAF === undefined) delete globalThis.requestAnimationFrame;
    else globalThis.requestAnimationFrame = origRAF;
    if (origCAF === undefined) delete globalThis.cancelAnimationFrame;
    else globalThis.cancelAnimationFrame = origCAF;
  }
}

test('geometryMetrics: spherical area, geodesic distance, perimeter, and circle radius estimation', () => {
  // 1° x 1° cell in southern BC (49°N..50°N, -124°W..-123°W)
  const cwBox = [
    [-124, 50],
    [-123, 50],
    [-123, 49],
    [-124, 49],
    [-124, 50],
  ];
  const ccwBox = [...cwBox].reverse();
  const R = metrics.EARTH_RADIUS_METERS;
  const expectedKm2 =
    (R * R * (Math.PI / 180) * (Math.sin((50 * Math.PI) / 180) - Math.sin((49 * Math.PI) / 180))) / 1e6;

  const cwArea = metrics.computeRingAreaKm2(cwBox);
  const ccwArea = metrics.computeRingAreaKm2(ccwBox);
  assert.ok(Math.abs(cwArea - expectedKm2) < 0.05, `Expected ~${expectedKm2.toFixed(2)} km², got ${cwArea}`);
  assert.ok(Math.abs(cwArea - ccwArea) < 1e-9, 'Area must be winding-invariant');
  assert.equal(metrics.computeRingAreaKm2([[-124, 50], [-123, 50]]), 0);
  assert.ok(Math.abs(metrics.computeMultiPolygonAreaKm2([cwBox, cwBox]) - cwArea * 2) < 1e-6);

  // 1° meridian arc = R * pi / 180 (~111,195 m)
  const meridianDist = metrics.computePathDistanceMeters([
    [-123, 49],
    [-123, 50],
  ]);
  const expectedMeridian = R * (Math.PI / 180);
  assert.ok(Math.abs(meridianDist - expectedMeridian) < 1.0, `Expected ${expectedMeridian}, got ${meridianDist}`);
  assert.ok(metrics.computeRingPerimeterMeters(cwBox) > 350_000);

  // Synthetic 64-vertex 5 km geodesic circle around Prince George (53.9°N, -122.75°W)
  const centerLon = -122.75;
  const centerLat = 53.9;
  const radiusM = 5000;
  const latDeg = (radiusM / R) * (180 / Math.PI);
  const lonDeg = latDeg / Math.cos((centerLat * Math.PI) / 180);
  const circleRing = [];
  for (let i = 0; i <= 64; i++) {
    const theta = (i / 64) * Math.PI * 2;
    circleRing.push([centerLon + Math.cos(theta) * lonDeg, centerLat + Math.sin(theta) * latDeg]);
  }
  const cMetrics = metrics.estimateCircleMetrics(circleRing);
  assert.ok(cMetrics && cMetrics.isCircleLike);
  assert.ok(Math.abs(cMetrics.radiusMeters - radiusM) < 40, `Expected ~5000m, got ${cMetrics.radiusMeters}`);
  assert.equal(metrics.estimateCircleMetrics(cwBox).isCircleLike, false);
});

test('geometryMetrics: formatArea, formatDistance, and axis-aligned rectangle detection', () => {
  assert.equal(metrics.formatArea(0), '');
  assert.equal(metrics.formatArea(null), '');
  assert.equal(metrics.formatArea(0.0245), '2.45 ha');
  assert.equal(metrics.formatArea(0.428), '42.8 ha');
  assert.equal(metrics.formatArea(14.823), '14.82 km²');
  assert.equal(metrics.formatArea(245.34), '245.3 km²');
  assert.equal(metrics.formatArea(12450), '12,450 km²');

  assert.equal(metrics.formatDistance(0), '');
  assert.equal(metrics.formatDistance(450.4), '450 m');
  assert.equal(metrics.formatDistance(12450), '12.45 km');
  assert.equal(metrics.formatDistance(142300), '142.3 km');

  const bbox = { nwLat: 54.5, nwLon: -125.0, seLat: 53.5, seLon: -123.5 };
  const ring = metrics.bboxToPolygonRing(bbox);
  assert.equal(ring.length, 5);
  assert.deepEqual(metrics.extractRectangleBBox(ring), bbox);

  // Rotated quad must NOT be classified as axis-aligned rectangle
  const rotated = [
    [-124.0, 54.5],
    [-123.5, 54.0],
    [-124.0, 53.5],
    [-124.5, 54.0],
    [-124.0, 54.5],
  ];
  assert.equal(metrics.extractRectangleBBox(rotated), null);

  // Bowtie (diagonal jump between corners) must be rejected
  const bowtie = [
    [-125, 54.5],
    [-123.5, 53.5],
    [-123.5, 54.5],
    [-125, 53.5],
    [-125, 54.5],
  ];
  assert.equal(metrics.extractRectangleBBox(bowtie), null);

  // Pentagon (5 distinct vertices) must be rejected
  const pentagon = [
    [-125, 54.5],
    [-124, 54.7],
    [-123.5, 54.5],
    [-123.5, 53.5],
    [-125, 53.5],
    [-125, 54.5],
  ];
  assert.equal(metrics.extractRectangleBBox(pentagon), null);
});

test('geometryMetrics: OR-union multi-polygon matching (never XOR) and 50k+ point performance', () => {
  // Two overlapping rectangles sharing [-124.0..-123.5] x [50.0..51.0]
  const rectA = metrics.bboxToPolygonRing({ nwLat: 51.0, nwLon: -125.0, seLat: 50.0, seLon: -123.5 });
  const rectB = metrics.bboxToPolygonRing({ nwLat: 51.0, nwLon: -124.0, seLat: 50.0, seLon: -122.5 });

  const sample = [
    { id: 'onlyA', lon: -124.5, lat: 50.5 },
    { id: 'onlyB', lon: -123.0, lat: 50.5 },
    { id: 'overlapAB', lon: -123.75, lat: 50.5 }, // MUST match under OR-union (would fail under XOR!)
    { id: 'edgeA', lon: -125.0, lat: 50.5 },
    { id: 'outside', lon: -126.0, lat: 50.5 },
    { id: 'bad', lon: Number.NaN, lat: 50.5 },
  ];

  const res = metrics.matchPointsInPolygons(sample, [rectA, rectB]);
  assert.deepEqual(
    res.matched.map((p) => p.id),
    ['onlyA', 'onlyB', 'overlapAB', 'edgeA'],
  );
  assert.equal(res.count, 4);
  assert.equal(metrics.countPointsInPolygons(sample, [rectA, rectB]), 4);

  // 50,000 synthetic points across BC
  const bulk = new Array(50_000);
  for (let i = 0; i < bulk.length; i++) {
    bulk[i] = {
      lon: -135 + ((i * 7919) % 2000) / 100, // -135 .. -115
      lat: 48 + ((i * 6271) % 1200) / 100, // 48 .. 60
    };
  }
  const t0 = performance.now();
  const bulkCount = metrics.countPointsInPolygons(bulk, [rectA, rectB]);
  const elapsedMs = performance.now() - t0;
  assert.ok(bulkCount > 0 && bulkCount < bulk.length);
  assert.ok(elapsedMs < 250, `Expected 50k point union match < 250ms, took ${elapsedMs.toFixed(1)}ms`);
});

test('MapDrawController: modes, loadRectangleBBox/loadPolygonRing, pins, undo/redo, keyboard UX, and style reload', () => {
  withSyncRAF(() => {
    const { map, canvas, sources, layers, clickAt } = createMockMapLibreHost();
    const keyboard = createMockEventTarget();
    const states = [];
    const createdPins = [];

    const plots = [
      { lat: 50.5, lon: -124.5 },
      { lat: 50.5, lon: -123.75 },
      { lat: 52.5, lon: -121.5 },
      { lat: 58.0, lon: -128.0 },
    ];

    const ctrl = drawMod.createMapDrawController({
      map,
      points: plots,
      keyboardTarget: keyboard,
      onChange: (s) => states.push(s),
      onPinCreated: (pin) => createdPins.push(pin),
    });

    // Mounted Terra Draw sources & layers in passive idle mode
    assert.ok(sources.has('vpro-td-polygon'));
    assert.ok(sources.has('vpro-td-linestring'));
    assert.ok(sources.has('vpro-td-point'));
    assert.ok(layers.has('vpro-td-polygon-outline'));
    assert.equal(ctrl.getState().mode, 'idle');
    assert.equal(ctrl.getState().shapeCount, 0);

    // Load rectangle bbox -> exact rectangle detection + matched plots + undo enabled
    const rectId = ctrl.loadRectangleBBox({ nwLat: 51.0, nwLon: -125.0, seLat: 50.0, seLon: -123.5 });
    assert.ok(rectId);
    let st = ctrl.getState();
    assert.equal(st.selectionShapeCount, 1);
    assert.equal(st.isRectangleOnly, true);
    assert.deepEqual(st.rectangleBBox, { nwLat: 51.0, nwLon: -125.0, seLat: 50.0, seLon: -123.5 });
    assert.equal(st.matchedPlotCount, 2);
    assert.ok(st.areaKm2 && st.areaKm2 > 10_000);
    assert.equal(st.canUndo, true);

    // Add second non-rectangular polygon without replacing -> multi-shape OR-union
    const tri = [
      [-122.0, 53.0],
      [-121.0, 53.0],
      [-121.5, 52.0],
      [-122.0, 53.0],
    ];
    const polyId = ctrl.loadPolygonRing(tri, { replaceSelection: false });
    assert.ok(polyId);
    st = ctrl.getState();
    assert.equal(st.selectionShapeCount, 2);
    assert.equal(st.isRectangleOnly, false);
    assert.equal(st.rectangleBBox, null);
    assert.equal(st.matchedPlotCount, 3);

    // Drop a pin in point mode; Space-pan suppresses stray click while Space is held
    ctrl.setMode('point');
    assert.equal(ctrl.getState().mode, 'point');

    keyboard.dispatch('keydown', { key: ' ', code: 'Space', repeat: false, preventDefault() {} });
    assert.equal(canvas.style.cursor, 'grab');
    clickAt(-123.0, 54.0); // ignored while Space-panning
    assert.equal(ctrl.getState().pins.length, 0);

    keyboard.dispatch('keyup', { key: ' ', code: 'Space' });
    assert.equal(canvas.style.cursor, '');
    clickAt(-123.0, 54.0); // real dropped pin
    st = ctrl.getState();
    assert.equal(st.pins.length, 1);
    assert.equal(createdPins.length, 1);
    assert.ok(Math.abs(st.pins[0].lon - -123.0) < 1e-6);
    assert.ok(Math.abs(st.pins[0].lat - 54.0) < 1e-6);

    // Esc exits non-drawing tool mode cleanly back to idle
    keyboard.dispatch('keydown', { key: 'Escape', preventDefault() {} });
    assert.equal(ctrl.getState().mode, 'idle');

    // Esc/Delete inside an <INPUT> must be ignored
    ctrl.setMode('rectangle');
    keyboard.dispatch('keydown', { key: 'Escape', target: { tagName: 'INPUT' }, preventDefault() {} });
    assert.equal(ctrl.getState().mode, 'rectangle');

    // clearSelectionShapes clears polygons but preserves dropped pin
    ctrl.clearSelectionShapes();
    st = ctrl.getState();
    assert.equal(st.selectionShapeCount, 0);
    assert.equal(st.pins.length, 1);
    assert.equal(st.matchedPlotCount, 0);

    // Style reload automatically re-attaches Terra Draw layers and preserves features & mode
    ctrl.loadRectangleBBox({ nwLat: 51.0, nwLon: -125.0, seLat: 50.0, seLon: -123.5 });
    ctrl.setMode('polygon');
    map.emitStyleReload();
    assert.ok(sources.has('vpro-td-polygon'));
    assert.equal(ctrl.getState().mode, 'polygon');
    assert.equal(ctrl.getState().selectionShapeCount, 1);
    assert.equal(ctrl.getState().pins.length, 1);

    // Ctrl+Z undo & Ctrl+Y redo via keyboard
    ctrl.loadPolygonRing(tri, { replaceSelection: false });
    assert.equal(ctrl.getState().selectionShapeCount, 2);
    keyboard.dispatch('keydown', { key: 'z', ctrlKey: true, preventDefault() {} });
    assert.equal(ctrl.getState().selectionShapeCount, 1);
    assert.equal(ctrl.getState().canRedo, true);
    keyboard.dispatch('keydown', { key: 'y', ctrlKey: true, preventDefault() {} });
    assert.equal(ctrl.getState().selectionShapeCount, 2);

    // removeFeature removes a specific dropped pin
    const pinId = ctrl.getState().pins[0].id;
    assert.equal(ctrl.removeFeature(pinId), true);
    assert.equal(ctrl.getState().pins.length, 0);

    // clearAll + idempotent destroy
    ctrl.clearAll();
    assert.equal(ctrl.getState().shapeCount, 0);
    ctrl.destroy();
    ctrl.destroy();
    assert.equal(sources.size, 0);
    assert.equal(layers.size, 0);
    assert.equal(keyboard.listenerCount('keydown'), 0);
    assert.ok(states.length > 0);
  });
});

test('MapDrawController: linestring measure, circle radius, select+Delete, mid-draw Esc, and barrel exports', () => {
  const barrel = loadTypeScript('spatial/draw/drawKit.ts', {
    'terra-draw': require('terra-draw'),
    'terra-draw-maplibre-gl-adapter': require('terra-draw-maplibre-gl-adapter'),
  });
  for (const name of [
    'computeRingAreaKm2',
    'computeMultiPolygonAreaKm2',
    'computePathDistanceMeters',
    'estimateCircleRadiusMeters',
    'formatArea',
    'formatDistance',
    'extractRectangleBBox',
    'matchPointsInPolygons',
    'MapDrawController',
    'createMapDrawController',
  ]) {
    assert.equal(typeof barrel[name], 'function', `Missing barrel export ${name}`);
  }

  withSyncRAF(() => {
    const { map, canvas, clickAt } = createMockMapLibreHost();
    const keyboard = createMockEventTarget();
    const finishedIds = [];
    const ctrl = barrel.createMapDrawController({
      map,
      keyboardTarget: keyboard,
      onFinish: (_s, id) => finishedIds.push(id),
    });

    function moveTo(lng, lat) {
      const { x, y } = map.project({ lng, lat });
      canvas.dispatch('pointermove', {
        isPrimary: true,
        button: -1,
        clientX: x,
        clientY: y,
        target: canvas,
        preventDefault() {},
      });
    }

    // 1. Measure a 1° meridian linestring (~111 km)
    ctrl.setMode('linestring');
    clickAt(-123.0, 49.0);
    moveTo(-123.0, 50.0);
    clickAt(-123.0, 50.0);
    // Second click on last point finishes linestring in Terra Draw
    clickAt(-123.0, 50.0);
    let st = ctrl.getState();
    assert.ok(st.distanceMeters && Math.abs(st.distanceMeters - 111_195) < 250, `Got ${st.distanceMeters}`);
    assert.equal(st.measurement.distanceMeters, st.distanceMeters);

    // 2. Draw a circle (~1° meridian radius -> ~111 km)
    ctrl.setMode('circle');
    clickAt(-124.0, 52.0);
    moveTo(-124.0, 53.0);
    clickAt(-124.0, 53.0);
    st = ctrl.getState();
    assert.equal(st.selectionShapeCount, 1);
    assert.ok(st.radiusMeters && st.radiusMeters > 90_000 && st.radiusMeters < 130_000, `Got r=${st.radiusMeters}`);
    assert.ok(st.areaKm2 && st.areaKm2 > 30_000, `Got area=${st.areaKm2}`);
    assert.ok(finishedIds.length >= 1);

    // 3. Mid-draw Esc cancels provisional polygon without leaving polygon mode; 2nd Esc exits to idle
    ctrl.setMode('polygon');
    clickAt(-126.0, 55.0);
    moveTo(-125.0, 55.0);
    clickAt(-125.0, 55.0);
    keyboard.dispatch('keydown', { key: 'Escape', preventDefault() {} });
    assert.equal(ctrl.getState().mode, 'polygon');
    keyboard.dispatch('keydown', { key: 'Escape', preventDefault() {} });
    assert.equal(ctrl.getState().mode, 'idle');

    // 4. Select circle and delete with Delete key
    ctrl.setMode('select');
    clickAt(-124.0, 52.0);
    assert.ok(ctrl.getState().selectedId, 'Expected circle feature to become selected');
    keyboard.dispatch('keydown', { key: 'Delete', preventDefault() {} });
    assert.equal(ctrl.getState().selectionShapeCount, 0);
    assert.equal(ctrl.getState().selectedId, null);

    ctrl.destroy();
  });
});
