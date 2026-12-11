const assert = require('node:assert/strict');
const { existsSync, readFileSync } = require('node:fs');
const path = require('node:path');
const { test } = require('node:test');
const vm = require('node:vm');
const ts = require('typescript');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const { writable } = require('svelte/store');

const FE_ROOT = path.resolve(__dirname, '..');
const SRC_ROOT = path.join(FE_ROOT, 'src');

function readSrc(relPath) {
  return readFileSync(path.join(SRC_ROOT, relPath), 'utf8');
}

function transpileTs(filePath) {
  const source = readFileSync(filePath, 'utf8');
  return ts.transpileModule(source, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      esModuleInterop: true,
    },
  }).outputText;
}

function runTsModule(relPath, deps = {}, globals = {}, cache = new Map()) {
  const filePath = path.join(SRC_ROOT, relPath);
  if (cache.has(filePath)) return cache.get(filePath);
  const fromDir = path.dirname(filePath);
  const mod = { exports: {} };
  cache.set(filePath, mod.exports);
  const ctx = {
    URL,
    URLSearchParams,
    Error,
    TypeError,
    Promise,
    Object,
    Array,
    Map,
    Set,
    Symbol,
    JSON,
    Math,
    Date,
    Number,
    String,
    Boolean,
    encodeURIComponent,
    decodeURIComponent,
    console,
    ...globals,
    module: mod,
    exports: mod.exports,
    require(specifier) {
      if (Object.hasOwn(deps, specifier)) {
        return deps[specifier];
      }
      if (specifier === 'svelte/store') {
        return { writable };
      }
      if (specifier === '@wailsio/runtime') {
        return { Call: { ByName: () => Promise.resolve(null) }, Events: { On: () => () => {} } };
      }
      if (specifier.startsWith('./') || specifier.startsWith('../')) {
        const candidate = path.resolve(fromDir, specifier);
        for (const resolved of [candidate, `${candidate}.ts`]) {
          if (existsSync(resolved) && resolved.endsWith('.ts')) {
            return runTsModule(path.relative(SRC_ROOT, resolved), deps, globals, cache);
          }
        }
      }
      throw new Error(`Unexpected require("${specifier}") in ${relPath}`);
    },
  };
  ctx.globalThis = ctx;
  vm.runInNewContext(transpileTs(filePath), ctx, { filename: filePath });
  return mod.exports;
}

function compileSvelte(relPath, generate = 'client') {
  const source = readSrc(relPath);
  const compiled = compile(source, {
    filename: path.join(SRC_ROOT, relPath),
    generate,
    dev: false,
  });
  assert.equal(
    compiled.warnings.length,
    0,
    `${relPath} (${generate}) compiled with warnings: ${compiled.warnings.map((w) => w.message).join('; ')}`
  );
  return compiled;
}

function loadServerComponent(relPath, deps = {}, globals = {}) {
  const compiled = compileSvelte(relPath, 'server');
  const cjs = ts.transpileModule(compiled.js.code, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      esModuleInterop: true,
    },
  }).outputText;

  const iconStub = new Proxy(
    {},
    {
      get(_target, prop) {
        if (prop === '__esModule') return true;
        return () => '';
      },
    }
  );

  const fromDir = path.dirname(path.join(SRC_ROOT, relPath));
  const mod = { exports: {} };
  const ctx = {
    URL,
    URLSearchParams,
    Error,
    TypeError,
    Promise,
    Object,
    Array,
    Map,
    Set,
    Symbol,
    JSON,
    Math,
    Date,
    Number,
    String,
    Boolean,
    console,
    ...globals,
    module: mod,
    exports: mod.exports,
    require(specifier) {
      if (Object.hasOwn(deps, specifier)) {
        return deps[specifier];
      }
      if (specifier === '@lucide/svelte') {
        return iconStub;
      }
      if (specifier === '@wailsio/runtime') {
        return { Call: { ByName: () => Promise.resolve(null) }, Events: { On: () => () => {} } };
      }
      if (specifier.startsWith('svelte')) {
        return require(specifier);
      }
      if (specifier.startsWith('./') || specifier.startsWith('../')) {
        const candidate = path.resolve(fromDir, specifier);
        if (existsSync(candidate) && candidate.endsWith('.svelte')) {
          return { __esModule: true, default: loadServerComponent(path.relative(SRC_ROOT, candidate), deps, globals) };
        }
        for (const resolved of [candidate, `${candidate}.ts`]) {
          if (existsSync(resolved) && resolved.endsWith('.ts')) {
            return runTsModule(path.relative(SRC_ROOT, resolved), deps, globals);
          }
        }
      }
      throw new Error(`Unexpected require("${specifier}") in ${relPath}`);
    },
  };
  ctx.globalThis = ctx;
  vm.runInNewContext(cjs, ctx, { filename: relPath });
  return mod.exports.default;
}

function loadExplorerModules(globals = {}) {
  const stateMod = {
    projectState: writable(null),
    webMeta: writable(null),
    webShellRuntime: writable(null),
  };
  const runtimeMode = runTsModule('web/runtimeMode.ts', {}, { __VPRO_WEB_READONLY__: true, ...globals });
  const webMetaMod = runTsModule(
    'web/webMeta.ts',
    {
      '../shared/state': stateMod,
      './runtimeMode': runtimeMode,
    },
    { __VPRO_WEB_READONLY__: true, ...globals }
  );
  const downloaded = [];
  const wailsWebRuntimeStub = {
    triggerBrowserDownload(url, filename) {
      downloaded.push({ url, filename });
      return true;
    },
  };
  const filterMod = runTsModule(
    'web/webBECMasterFilter.ts',
    {
      './wailsWebRuntime': wailsWebRuntimeStub,
      './webMeta': webMetaMod,
    },
    { __VPRO_WEB_READONLY__: true, ...globals }
  );
  return { stateMod, runtimeMode, webMetaMod, filterMod, downloaded };
}

test('webMeta exposes externalLinks, licenceName, licenceUrl, citation, and rAvailable with safe defaults and sanitization', () => {
  const { webMetaMod } = loadExplorerModules();

  const defaults = webMetaMod.normalizeWebMeta({ snapshotId: 'snap-1' });
  assert.equal(defaults.externalLinks.length, 2);
  assert.equal(defaults.externalLinks[0].label, 'BECweb');
  assert.equal(defaults.externalLinks[0].url, 'https://www.for.gov.bc.ca/hre/becweb/');
  assert.equal(defaults.externalLinks[1].label, 'byBEC');
  assert.equal(defaults.externalLinks[1].url, 'https://thebeczone.ca/shiny/bybecmap/');
  assert.equal(defaults.licenceName, 'Open Government Licence – British Columbia');
  assert.match(defaults.licenceUrl, /open-government-licence-bc/);
  assert.match(defaults.citation, /BECMaster/);
  assert.equal(defaults.rAvailable, true);
  assert.equal(defaults.authEnabled, false);

  const custom = webMetaMod.normalizeWebMeta({
    rAvailable: false,
    authEnabled: true,
    external_links: [
      { label: 'BC Data Catalogue', url: 'https://catalogue.data.gov.bc.ca/', description: 'Open data' },
      { label: 'Unsafe', url: 'javascript:alert(1)' },
    ],
    licence_name: 'Custom Licence',
    licence_url: 'https://example.gov.bc.ca/licence',
    citation: 'Ministry of Forests BECMaster 2026.',
  });
  assert.equal(custom.rAvailable, false);
  assert.equal(custom.authEnabled, true);
  assert.equal(custom.externalLinks.length, 1);
  assert.equal(custom.externalLinks[0].label, 'BC Data Catalogue');
  assert.equal(custom.licenceName, 'Custom Licence');
  assert.equal(custom.licenceUrl, 'https://example.gov.bc.ca/licence');
  assert.equal(custom.citation, 'Ministry of Forests BECMaster 2026.');

  const emptyLinks = webMetaMod.normalizeWebMeta({ externalLinks: [] });
  assert.deepEqual([...emptyLinks.externalLinks], []);
});

test('webBECMasterFilter HTTP client calls filter-options, filter, and download endpoints with session headers and 503 busy detection', async () => {
  const { filterMod, downloaded } = loadExplorerModules();
  const calls = [];

  const mockFetch = async (url, init) => {
    calls.push({ url, method: init.method, headers: init.headers, body: init.body });
    if (url.startsWith('/api/becmaster/filter-options')) {
      return {
        ok: true,
        status: 200,
        statusText: 'OK',
        text: async () =>
          JSON.stringify({
            contextId: 'ctx-1',
            project: 'BECMaster',
            totalPlots: 71567,
            regions: [{ code: 'RSK', label: 'Skeena' }],
            projects: [{ projectId: 'PRJ1', plotCount: 42 }],
            projectIds: ['PRJ1'],
            publications: [],
            hasPublicationLinks: false,
            zones: ['CWH', 'ICH'],
            subzonesByZone: { CWH: ['CWHvm1', 'CWHvh2'], ICH: ['ICHmc1'] },
            minYear: 1965,
            maxYear: 2026,
            successionalStatuses: [{ code: 'OC', label: 'Old Climax' }],
            structuralStages: [{ code: '7', label: 'Old Forest' }],
            sitePlotQualities: [{ code: 'Excellent', label: 'Excellent' }],
            vegPlotQualities: [{ code: 'Excellent', label: 'Excellent' }],
            soilPlotQualities: [{ code: 'Good', label: 'Good' }],
            locationAccuracies: [{ code: '<=10', label: '<10m' }],
          }),
      };
    }
    if (url === '/api/becmaster/filter') {
      return {
        ok: true,
        status: 200,
        statusText: 'OK',
        text: async () =>
          JSON.stringify({
            contextId: 'ctx-1',
            project: 'BECMaster',
            totalPlots: 71567,
            matchedCount: 2,
            plotNumbers: ['00337', '00412'],
            points: [
              { plotNumber: '00337', lat: 54.5, lon: -128.6, zone: 'CWH', subZone: 'ws1', siteSeries: '01', projectId: 'PRJ1', region: 'RSK' },
              { plotNumber: '00412', lat: 54.6, lon: -128.4, zone: 'ICH', subZone: 'mc1', siteSeries: '01', projectId: 'PRJ1', region: 'RSK' },
            ],
          }),
      };
    }
    if (url === '/api/becmaster/download') {
      const parsed = JSON.parse(init.body);
      if (parsed.format === 'rds') {
        return {
          ok: false,
          status: 503,
          statusText: 'Service Unavailable',
          text: async () => JSON.stringify({ error: 'export worker pool is busy; please retry shortly' }),
        };
      }
      return {
        ok: true,
        status: 200,
        statusText: 'OK',
        text: async () =>
          JSON.stringify({
            downloadUrl: '/api/downloads/tok-abc',
            filename: 'BECMaster-subset.db',
            format: 'vpro64',
            plotCount: 2,
            bytes: 131072,
          }),
      };
    }
    throw new Error(`Unexpected URL ${url}`);
  };

  const opts = await filterMod.fetchBECMasterFilterOptions('ctx-1', { fetchImpl: mockFetch });
  assert.equal(opts.totalPlots, 71567);
  assert.equal(calls[0].url, '/api/becmaster/filter-options?contextId=ctx-1');
  assert.ok(calls[0].headers['X-VPro-Session']);

  const filtered = await filterMod.filterBECMasterPlots(
    'ctx-1',
    { mode: 'region', regions: ['RSK'], zones: ['CWH'] },
    { fetchImpl: mockFetch }
  );
  assert.equal(filtered.matchedCount, 2);
  assert.deepEqual([...filtered.plotNumbers], ['00337', '00412']);
  assert.equal(JSON.parse(calls[1].body).filter.mode, 'region');

  const dl = await filterMod.downloadBECMasterSubset(
    { contextId: 'ctx-1', format: 'vpro64', plotNumbers: ['00337', '00412'] },
    { fetchImpl: mockFetch }
  );
  assert.equal(dl.filename, 'BECMaster-subset.db');
  assert.equal(downloaded.length, 1);
  assert.deepEqual(downloaded[0], { url: '/api/downloads/tok-abc', filename: 'BECMaster-subset.db' });

  await assert.rejects(
    filterMod.downloadBECMasterSubset(
      { contextId: 'ctx-1', format: 'rds', plotNumbers: ['00337'] },
      { fetchImpl: mockFetch }
    ),
    (err) => err instanceof filterMod.BECMasterHttpError && err.status === 503 && err.isBusy === true
  );
});

test('filter state composition, dynamic zone->subzone narrowing, bbox normalization, URL sync, and map style helpers work accurately', () => {
  const { filterMod } = loadExplorerModules();

  // Bounding box normalization handles inverted drags & positive West longitudes
  const norm = filterMod.normalizeBoundingBox([122.25, 51.1], [128.5, 55.4]);
  assert.deepEqual({ ...norm }, { nwLat: 55.4, nwLon: -128.5, seLat: 51.1, seLon: -122.25 });

  // Dynamic zone -> subzone narrowing
  const mapByZone = { CWH: ['CWHvh2', 'CWHvm1'], ICH: ['ICHmc1'], IDF: ['IDFdk3'] };
  assert.deepEqual([...filterMod.computeAvailableSubzones(mapByZone, ['CWH'])], ['CWHvh2', 'CWHvm1']);
  assert.deepEqual([...filterMod.computeAvailableSubzones(mapByZone, [])], ['CWHvh2', 'CWHvm1', 'ICHmc1', 'IDFdk3']);
  assert.deepEqual([...filterMod.pruneSelectedSubzones(['CWHvm1', 'ICHmc1'], ['CWHvh2', 'CWHvm1'])], ['CWHvm1']);

  // Composed filter request
  const state = {
    ...filterMod.createEmptyBECMasterFilterState(),
    mode: 'bbox',
    nwLat: '55.2',
    nwLon: '-128.9',
    seLat: '53.1',
    seLon: '-125.0',
    zones: ['CWH'],
    subzones: ['CWHvm1'],
    minYear: '1990',
    maxYear: '2024',
    successionalStatuses: ['OC'],
    structuralStages: ['7'],
    inPublicationsOnly: true,
    sitePlotQualities: ['Excellent'],
    vegPlotQualities: ['Good'],
    soilPlotQualities: ['Fair'],
    locationAccuracy: '<=10',
  };
  const req = filterMod.buildFilterRequestFromState(state);
  assert.equal(req.mode, 'bbox');
  assert.equal(req.nwLat, 55.2);
  assert.equal(req.nwLon, -128.9);
  assert.equal(req.seLat, 53.1);
  assert.equal(req.seLon, -125);
  assert.equal(req.minYear, 1990);
  assert.equal(req.maxYear, 2024);
  assert.equal(req.inPublicationsOnly, true);
  assert.equal(req.locationAccuracy, '<=10');
  assert.equal(filterMod.hasActiveFilterSelections(state), true);

  // URL round-trip preserves literal leading-zero PlotNumber and filter state
  const query = filterMod.formatExplorerUrlQuery({
    dataset: 'BECMaster',
    su: 'Master_SU',
    tab: 'datasheet',
    plot: '00337',
    filter: state,
  });
  const parsed = filterMod.parseExplorerUrlState(query);
  assert.equal(parsed.dataset, 'BECMaster');
  assert.equal(parsed.su, 'Master_SU');
  assert.equal(parsed.tab, 'datasheet');
  assert.equal(parsed.plot, '00337');
  assert.equal(parsed.filter.mode, 'bbox');
  assert.deepEqual([...parsed.filter.zones], ['CWH']);
  assert.equal(parsed.filter.inPublicationsOnly, true);
  assert.equal(parsed.filter.locationAccuracy, '<=10');

  // Idempotent replaceState
  const replaced = [];
  const fakeWin = {
    location: { pathname: '/', search: '', hash: '' },
    history: {
      replaceState(_d, _u, url) {
        replaced.push(url);
        const q = String(url).indexOf('?');
        fakeWin.location.search = q >= 0 ? String(url).slice(q) : '';
      },
    },
  };
  filterMod.syncExplorerUrlState({ plot: '00337', tab: 'map' }, fakeWin);
  filterMod.syncExplorerUrlState({ plot: '00337', tab: 'map' }, fakeWin);
  assert.deepEqual(replaced, ['/?plot=00337']);

  // All 5 basemaps default to live HTTPS BC_BGC_v13_26 vector tiles and support explicit local PMTiles fallback
  for (const bm of ['esri-hybrid', 'satellite', 'bc-gov-topo', 'osm', 'offline-neutral']) {
    const style = filterMod.buildWebExplorerMapStyle({
      basemap: bm,
      showBgcOverlay: true,
      pmtilesBaseUrl: '/pmtiles',
    });
    assert.equal(style.version, 8);
    assert.deepEqual(
      [...style.sources.bc_bgc_live.tiles],
      ['https://tileserver.thebeczone.ca/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf']
    );
    assert.equal(style.sources.bc_bgc_live.minzoom, 5);
    assert.equal(style.sources.bc_bgc_live.maxzoom, 17);
    const fillLayer = style.layers.find((l) => l.id === 'bgc-zones-fill');
    assert.equal(fillLayer.source, 'bc_bgc_live');
    assert.equal(fillLayer['source-layer'], 'BC_BGC_v13_26');
  }
  const pmtilesStyle = filterMod.buildWebExplorerMapStyle({
    basemap: 'esri-hybrid',
    showBgcOverlay: true,
    pmtilesBaseUrl: '/pmtiles',
    preferLocalPmtiles: true,
  });
  assert.equal(pmtilesStyle.sources.bc_bgc_pmtiles.url, 'pmtiles:///pmtiles/bc-bgc-v13.pmtiles');
  assert.equal(pmtilesStyle.layers.find((l) => l.id === 'bgc-zones-fill')['source-layer'], 'bgc');
  const geo = filterMod.buildPlotsGeoJSON([
    { plotNumber: '00337', lat: 54.5, lon: -128.6, zone: 'CWH', subZone: 'ws1', siteSeries: '01', projectId: 'P1', region: 'RSK' },
  ]);
  assert.equal(geo.features.length, 1);
  assert.equal(geo.features[0].properties.plotNumber, '00337');
  const boxGeo = filterMod.buildBBoxGeoJSON(norm);
  assert.equal(boxGeo.features.length, 1);
});

test('all Track 2E Svelte components compile cleanly with zero warnings and render BEC_plots_Shiny parity controls', () => {
  for (const rel of [
    'web/WebFilterSidebar.svelte',
    'web/WebMapCanvas.svelte',
    'web/WebDownloadCard.svelte',
    'web/WebPlotCardDrawer.svelte',
    'web/WebBECMasterExplorer.svelte',
  ]) {
    compileSvelte(rel, 'client');
    compileSvelte(rel, 'server');
  }

  const { stateMod, webMetaMod, filterMod } = loadExplorerModules();
  const sampleOptions = {
    contextId: 'ctx-1',
    project: 'BECMaster',
    totalPlots: 71567,
    regions: [
      { code: 'RCB', label: 'Cariboo-Chilcotin' },
      { code: 'RSK', label: 'Skeena' },
      { code: 'RWC', label: 'West Coast' },
    ],
    projects: [{ projectId: 'Skeena_2024', title: 'Skeena BEC', plotCount: 310 }],
    projectIds: ['Skeena_2024'],
    publications: [{ id: 'LMH25', title: 'Field Manual for Describing Terrestrial Ecosystems' }],
    hasPublicationLinks: true,
    zones: ['CWH', 'ICH'],
    subzonesByZone: { CWH: ['CWHvm1', 'CWHvh2'], ICH: ['ICHmc1'] },
    minYear: 1965,
    maxYear: 2026,
    successionalStatuses: [{ code: 'OC', label: 'Old Climax' }],
    structuralStages: [{ code: '7', label: 'Old Forest' }],
    sitePlotQualities: [{ code: 'Excellent', label: 'Excellent' }],
    vegPlotQualities: [{ code: 'Good', label: 'Good' }],
    soilPlotQualities: [{ code: 'Fair', label: 'Fair' }],
    locationAccuracies: [
      { code: '<=1', label: '<1m' },
      { code: '>1000', label: '>1000m' },
    ],
  };

  // 1. WebFilterSidebar renders floating drawer + collapsed pill, Region, Project+Publications, Map Area (bbox & polygon), Attributes, Quality, Apply & Clear
  const FilterSidebar = loadServerComponent('web/WebFilterSidebar.svelte', {
    './webBECMasterFilter': filterMod,
  });
  const bboxHtml = render(FilterSidebar, {
    props: {
      options: sampleOptions,
      filter: { ...filterMod.createEmptyBECMasterFilterState(), mode: 'bbox' },
      onApply: () => {},
      onClear: () => {},
    },
  }).body;
  assert.match(bboxHtml, /Select &amp; Filter Plots/);
  assert.match(bboxHtml, /Map Area/);
  assert.match(bboxHtml, /data-web-draw-tool="rectangle"/);
  assert.match(bboxHtml, /data-web-draw-tool="polygon"/);
  assert.match(bboxHtml, /data-web-draw-tool="circle"/);
  assert.match(bboxHtml, /data-web-draw-tool="freehand"/);
  assert.match(bboxHtml, /Northwest Corner/);
  assert.match(bboxHtml, /Southeast Corner/);
  assert.match(bboxHtml, /Plots used in published classification only/);
  assert.match(bboxHtml, /Site Plot Quality/);
  assert.match(bboxHtml, /Veg Plot Quality/);
  assert.match(bboxHtml, /Soil Plot Quality/);
  assert.match(bboxHtml, /Location Accuracy/);
  assert.match(bboxHtml, /Apply/);
  assert.match(bboxHtml, /Clear Selections/);

  const multiPolyHtml = render(FilterSidebar, {
    props: {
      options: sampleOptions,
      filter: {
        ...filterMod.createEmptyBECMasterFilterState(),
        mode: 'polygon',
        polygons: [
          [
            [-128.5, 54.4],
            [-128.0, 54.4],
            [-128.25, 54.7],
            [-128.5, 54.4],
          ],
          [
            [-127.4, 54.1],
            [-127.1, 54.1],
            [-127.25, 54.3],
            [-127.4, 54.1],
          ],
        ],
      },
      drawMatchedCount: 18,
      onApply: () => {},
      onClear: () => {},
    },
  }).body;
  assert.match(multiPolyHtml, /data-mode-panel="polygon"/);
  assert.match(multiPolyHtml, /data-spatial-shapes-summary/);
  assert.match(multiPolyHtml, /2 shapes/);
  assert.match(multiPolyHtml, /km²/);
  assert.match(multiPolyHtml, /18 plots/);

  const collapsedSidebarHtml = render(FilterSidebar, {
    props: {
      options: sampleOptions,
      filter: { ...filterMod.createEmptyBECMasterFilterState(), zones: ['CWH'], minYear: '2000' },
      collapsed: true,
      onApply: () => {},
      onClear: () => {},
    },
  }).body;
  assert.match(collapsedSidebarHtml, /data-filter-collapse-btn/);
  assert.match(collapsedSidebarHtml, /aria-expanded="false"/);
  assert.match(collapsedSidebarHtml, /Filters/);
  assert.match(collapsedSidebarHtml, /data-active-filter-count[^>]*>2</);
  assert.doesNotMatch(collapsedSidebarHtml, /Clear Selections/);

  const projectHtmlWithPubs = render(FilterSidebar, {
    props: {
      options: sampleOptions,
      filter: { ...filterMod.createEmptyBECMasterFilterState(), mode: 'project' },
      onApply: () => {},
      onClear: () => {},
    },
  }).body;
  assert.match(projectHtmlWithPubs, /Skeena_2024/);
  assert.match(projectHtmlWithPubs, /data-publications-filter/);

  const projectHtmlNoPubs = render(FilterSidebar, {
    props: {
      options: { ...sampleOptions, hasPublicationLinks: false },
      filter: { ...filterMod.createEmptyBECMasterFilterState(), mode: 'project' },
      onApply: () => {},
      onClear: () => {},
    },
  }).body;
  assert.doesNotMatch(projectHtmlNoPubs, /data-publications-filter/);

  // 2. WebDownloadCard renders compact floating dock (6 formats, count, Licence toggle) + upward OGL-BC Licence & Citation popover
  const DownloadCard = loadServerComponent('web/WebDownloadCard.svelte', {
    './webBECMasterFilter': filterMod,
    './webMeta': webMetaMod,
  });
  const sampleMeta = webMetaMod.normalizeWebMeta({
    snapshotId: 'becmaster-2026-11',
    publishedAt: '2026-11-25T00:00:00Z',
    redacted: true,
    totalPlotCount: 71567,
  });
  const dlClosedHtml = render(DownloadCard, {
    props: {
      contextId: 'ctx-1',
      matchedCount: 120,
      totalPlots: 71567,
      plotNumbers: ['00337'],
      meta: sampleMeta,
    },
  }).body;
  assert.match(dlClosedHtml, /data-web-download-card/);
  assert.match(dlClosedHtml, /data-web-selected-count[^>]*>\s*<strong>120<\/strong>\s*of 71,567 plots selected/);
  for (const label of [
    'VPro64 SQLite (.db)',
    'CSVs (.zip)',
    'GeoPackage (.gpkg)',
    'R Bundle (.rds)',
    'TurboVeg 3 (.zip)',
    'Google Earth (.kml)',
  ]) {
    assert.ok(dlClosedHtml.includes(label), `Download dock missing format: ${label}`);
  }
  assert.match(dlClosedHtml, /data-web-download-format/);
  assert.match(dlClosedHtml, /data-web-download-btn/);
  assert.match(dlClosedHtml, /data-web-licence-toggle/);
  assert.match(dlClosedHtml, /Licence &amp; Citation/);
  assert.doesNotMatch(dlClosedHtml, /data-web-licence-block/);

  const dlOpenPopoverHtml = render(DownloadCard, {
    props: {
      contextId: 'ctx-1',
      matchedCount: 120,
      totalPlots: 71567,
      plotNumbers: ['00337'],
      meta: sampleMeta,
      initialLicenceOpen: true,
    },
  }).body;
  assert.match(dlOpenPopoverHtml, /data-web-licence-block/);
  assert.match(dlOpenPopoverHtml, /data-web-licence-link/);
  assert.match(dlOpenPopoverHtml, /Open Government Licence – British Columbia/);
  assert.match(dlOpenPopoverHtml, /target="_blank"/);
  assert.match(dlOpenPopoverHtml, /rel="noopener noreferrer"/);
  assert.match(dlOpenPopoverHtml, /data-web-citation-text/);
  assert.match(dlOpenPopoverHtml, /BECMaster Biogeoclimatic Ecosystem Classification Plot Database/);
  assert.match(dlOpenPopoverHtml, /data-copy-citation-btn/);

  // 3. WebBECMasterExplorer renders topbar, tabs, external BEC links, floating Filter + Download overlays via WebMapCanvas, and lazy-loads secondary views
  const webAuthMod = runTsModule('web/webAuthClient.ts', {}, { __VPRO_WEB_READONLY__: true });
  const mapCanvasSnippetStub = ($$renderer, props) => {
    $$renderer.push('<div data-stub-fullbleed-map>');
    props.leftOverlay?.($$renderer);
    props.bottomOverlay?.($$renderer);
    $$renderer.push('</div>');
  };
  const Explorer = loadServerComponent('web/WebBECMasterExplorer.svelte', {
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {}, SpatialService: {} },
    '../shared/ModalDialogTrap.svelte': () => '',
    '../shared/readRequests': { formatError: (e) => String(e) },
    '../shared/state': stateMod,
    './webAuthClient': webAuthMod,
    './WebDownloadCard.svelte': DownloadCard,
    './WebFilterSidebar.svelte': FilterSidebar,
    './WebMapCanvas.svelte': mapCanvasSnippetStub,
    './WebPlotCardDrawer.svelte': () => '',
    './webBECMasterFilter': filterMod,
    './webMeta': webMetaMod,
  });
  const explorerHtml = render(Explorer, { props: {} }).body;
  assert.match(explorerHtml, /VPro — BECMaster Explorer/);
  assert.match(explorerHtml, /Map &amp; Filter/);
  assert.match(explorerHtml, /Datasheet/);
  assert.match(explorerHtml, /Reports/);
  assert.match(explorerHtml, /Analysis/);
  assert.match(explorerHtml, /BECweb/);
  assert.match(explorerHtml, /https:\/\/www\.for\.gov\.bc\.ca\/hre\/becweb\//);
  assert.match(explorerHtml, /byBEC/);
  assert.match(explorerHtml, /https:\/\/thebeczone\.ca\/shiny\/bybecmap\//);
  assert.match(explorerHtml, /data-stub-fullbleed-map/);
  assert.match(explorerHtml, /data-web-filter-sidebar/);
  assert.match(explorerHtml, /data-web-download-card/);
  assert.doesNotMatch(explorerHtml, /web-map-right-col/);
  assert.doesNotMatch(explorerHtml, /data-web-auth-controls/);

  // When authEnabled is true, renders Sign In button when signed out and Custodian Users & Roles drawer when signed in
  const authEnabledMeta = webMetaMod.normalizeWebMeta({ snapshotId: 'snap-1', authEnabled: true });
  const signedOutAuthHtml = render(Explorer, {
    props: { initialMeta: authEnabledMeta },
  }).body;
  assert.match(signedOutAuthHtml, /data-web-auth-controls/);
  assert.match(signedOutAuthHtml, /data-web-auth-button/);
  assert.match(signedOutAuthHtml, /Sign In/);
  assert.doesNotMatch(signedOutAuthHtml, /data-web-users-drawer-trigger/);

  const custodianAuthHtml = render(Explorer, {
    props: {
      initialMeta: authEnabledMeta,
      initialAuthSession: {
        signedIn: true,
        userId: 'u-will',
        displayName: 'Will MacKenzie',
        email: 'will@gov.bc.ca',
        role: 'custodian',
        canManageUsers: true,
        canEditBecMaster: true,
        canEditWorkingProjects: true,
      },
      initialUsersDrawerOpen: true,
    },
  }).body;
  assert.match(custodianAuthHtml, /Will MacKenzie/);
  assert.match(custodianAuthHtml, /Direct Edit &amp; Admin/);
  assert.match(custodianAuthHtml, /data-web-users-drawer-trigger/);
  assert.match(custodianAuthHtml, /data-web-users-drawer/);
  assert.match(custodianAuthHtml, /Users &amp; Roles/);

  // Verify lazy dynamic imports in WebBECMasterExplorer and zero Audit/edit tabs in WebPlotCardDrawer
  const explorerSrc = readSrc('web/WebBECMasterExplorer.svelte');
  for (const lazyComp of [
    '../datasheet/UniversalDatasheetGrid.svelte',
    '../reports/SummaryVegetationReport.svelte',
    '../reports/LongVegetationReport.svelte',
    '../reports/LifeformSummary.svelte',
    '../reports/SiteUnitSummary.svelte',
    '../reports/LongEnvironmentReport.svelte',
    '../reports/SubzoneMatrixReport.svelte',
    '../diagnostics/ClassificationSynthesisView.svelte',
    '../rsidecar/RSidecarWorkbench.svelte',
  ]) {
    assert.ok(explorerSrc.includes(`import('${lazyComp}')`), `Expected lazy import of ${lazyComp}`);
  }
  // Verify all 6 compact reports + Quarto Unit Report are exposed and Quarto opens on tab 4 standalone mode
  assert.match(explorerSrc, /id:\s*'lifeform-summary',\s*label:\s*'Lifeform & Species Attributes'/);
  const quartoBranch = explorerSrc.match(/reportTab === 'quarto-unit'[\s\S]*?\{:else if activeTab === 'analysis'\}/)?.[0] ?? '';
  assert.match(quartoBranch, /initialTab="quarto"/);
  assert.match(quartoBranch, /standaloneQuartoMode=\{true\}/);
  const analysisBranch = explorerSrc.slice(explorerSrc.indexOf("{:else if activeTab === 'analysis'}"));
  assert.doesNotMatch(analysisBranch, /standaloneQuartoMode=\{true\}/);
  const drawerSrc = readSrc('web/WebPlotCardDrawer.svelte');
  assert.match(drawerSrc, /GetPlotBundle\(ctxId,\s*plot,\s*false\)/);
  assert.match(drawerSrc, /FieldCardPreviewModal/);
  assert.match(drawerSrc, /buildFieldCardViewModel/);
  assert.doesNotMatch(drawerSrc, /ListAuditEntries|ListAuditReadEntries|UpdatePlot|SaveVegRecord/);
});

test('main.ts isolates WebBECMasterExplorer behind compile-time __VPRO_WEB_READONLY__ dynamic import and all Track 2E files contain zero emojis or VITE_* flags', () => {
  const mainSrc = readSrc('main.ts');
  const webMetaSrc = readSrc('web/webMeta.ts');
  assert.match(mainSrc, /typeof __VPRO_WEB_READONLY__ !== 'undefined' && __VPRO_WEB_READONLY__ === true/);
  assert.match(mainSrc, /mountWeb\(/);
  assert.match(webMetaSrc, /import\('\.\/WebBECMasterExplorer\.svelte'\)/);
  assert.match(mainSrc, /mount\(App,\s*\{\s*target:/);
  assert.doesNotMatch(mainSrc, /import\s+WebBECMasterExplorer\s+from/);

  const emojiRe = /\p{Extended_Pictographic}/u;
  for (const rel of [
    'main.ts',
    'web/webMeta.ts',
    'web/webAuthClient.ts',
    'web/webBECMasterFilter.ts',
    'web/WebFilterSidebar.svelte',
    'web/WebMapCanvas.svelte',
    'web/WebDownloadCard.svelte',
    'web/WebPlotCardDrawer.svelte',
    'web/WebBECMasterExplorer.svelte',
  ]) {
    const src = readSrc(rel);
    assert.equal(emojiRe.test(src), false, `${rel} must contain zero emojis`);
    assert.doesNotMatch(src, /VITE_|import\.meta\.env/, `${rel} must not contain legacy VITE_* env flags`);
  }
});

test('exact polygon, circle, and multi-shape union filters serialize cleanly, round-trip URL state with 1200-char cap, and sync Terra Draw states accurately', () => {
  const { filterMod } = loadExplorerModules();
  const opsMod = runTsModule('web/webExplorerOps.ts', { './webBECMasterFilter': filterMod });

  const polyA = [
    [-128.543219, 54.412349],
    [-128.012341, 54.412349],
    [-128.25, 54.789123],
    [-128.543219, 54.412349],
  ];
  const polyB = [
    [-127.4, 54.1],
    [-127.1, 54.1],
    [-127.25, 54.35],
    [-127.4, 54.1],
  ];

  const polyState = {
    ...filterMod.createEmptyBECMasterFilterState(),
    mode: 'polygon',
    polygons: [polyA, polyB],
    zones: ['CWH'],
  };
  assert.equal(filterMod.countActiveFilters(polyState), 2);
  assert.equal(filterMod.hasActiveFilterSelections(polyState), true);

  const req = filterMod.buildFilterRequestFromState(polyState);
  assert.equal(req.mode, 'polygon');
  assert.equal(req.polygon, undefined);
  assert.equal(req.polygons.length, 2);
  assert.equal(req.polygons[0].length, 4);
  assert.deepEqual([...req.zones], ['CWH']);

  // Empty/degenerate polygon does not count as active
  const emptyPolyState = {
    ...filterMod.createEmptyBECMasterFilterState(),
    mode: 'polygon',
    polygons: [[[-128, 54], [-128, 54]]],
  };
  assert.equal(filterMod.countActiveFilters(emptyPolyState), 0);
  assert.equal(filterMod.buildFilterRequestFromState(emptyPolyState).polygons, undefined);

  // URL serialization rounds to 5 decimals and round-trips multi-shape union cleanly
  const query = filterMod.formatExplorerUrlQuery({ tab: 'map', filter: polyState });
  assert.match(query, /mode=polygon/);
  assert.match(query, /polys=/);
  const parsed = filterMod.parseExplorerUrlState(query);
  assert.equal(parsed.filter.mode, 'polygon');
  assert.equal(parsed.filter.polygons.length, 2);
  assert.deepEqual([...parsed.filter.polygons[0][0]], [-128.54322, 54.41235]);
  assert.deepEqual([...parsed.filter.polygons[0][3]], [-128.54322, 54.41235]);
  assert.deepEqual([...parsed.filter.zones], ['CWH']);

  // Huge freehand polygon (> 1200 chars) skips URL polygon encoding so URL never overflows
  const hugeFreehandRing = [];
  for (let i = 0; i < 90; i++) {
    const theta = (i / 90) * Math.PI * 2;
    hugeFreehandRing.push([-125.12345 + Math.cos(theta) * 0.5, 53.12345 + Math.sin(theta) * 0.3]);
  }
  hugeFreehandRing.push(hugeFreehandRing[0]);
  const hugeQuery = filterMod.formatExplorerUrlQuery({
    filter: {
      ...filterMod.createEmptyBECMasterFilterState(),
      mode: 'polygon',
      polygons: [hugeFreehandRing],
      zones: ['ICH'],
    },
  });
  assert.doesNotMatch(hugeQuery, /polys=/);
  assert.doesNotMatch(hugeQuery, /mode=polygon/);
  assert.match(hugeQuery, /zones=ICH/);
  assert.ok(hugeQuery.length < 200);

  // applyDrawStateToWebFilter: 1 rectangle -> bbox, multi-shape/polygon -> polygon, clear -> resets spatial, pin/ruler -> untouched
  const baseRegion = { ...filterMod.createEmptyBECMasterFilterState(), mode: 'region', regions: ['RSK'] };
  const pinOnlyDraw = {
    mode: 'point',
    shapeCount: 1,
    selectionShapeCount: 0,
    selectedId: null,
    areaKm2: null,
    distanceMeters: null,
    radiusMeters: null,
    matchedPlotCount: 0,
    instruction: '',
    canUndo: false,
    canRedo: false,
    isRectangleOnly: false,
    selectionPolygons: [],
    rectangleBBox: null,
    pins: [{ id: 'p1', lon: -128.5, lat: 54.5 }],
    measurement: { distanceMeters: null, areaKm2: null },
  };
  assert.equal(opsMod.applyDrawStateToWebFilter(baseRegion, pinOnlyDraw, 0), baseRegion);

  const singleRectDraw = {
    ...pinOnlyDraw,
    mode: 'rectangle',
    selectionShapeCount: 1,
    isRectangleOnly: true,
    rectangleBBox: { nwLat: 55.123456, nwLon: -128.987654, seLat: 53.5, seLon: -125.25 },
    selectionPolygons: [polyA],
  };
  const syncedBBox = opsMod.applyDrawStateToWebFilter(baseRegion, singleRectDraw, 0);
  assert.equal(syncedBBox.mode, 'bbox');
  assert.equal(syncedBBox.nwLat, '55.12346');
  assert.equal(syncedBBox.nwLon, '-128.98765');
  assert.equal(syncedBBox.seLat, '53.5');
  assert.equal(syncedBBox.seLon, '-125.25');
  assert.equal(syncedBBox.polygons.length, 0);

  const multiShapeDraw = {
    ...pinOnlyDraw,
    mode: 'polygon',
    selectionShapeCount: 2,
    isRectangleOnly: false,
    rectangleBBox: null,
    selectionPolygons: [polyA, polyB],
  };
  const syncedMulti = opsMod.applyDrawStateToWebFilter(syncedBBox, multiShapeDraw, 1);
  assert.equal(syncedMulti.mode, 'polygon');
  assert.equal(syncedMulti.polygons.length, 2);
  assert.equal(syncedMulti.nwLat, '');

  const clearedDraw = { ...pinOnlyDraw, mode: 'idle', shapeCount: 0, selectionShapeCount: 0 };
  const afterClear = opsMod.applyDrawStateToWebFilter(syncedMulti, clearedDraw, 2);
  assert.equal(afterClear.mode, 'polygon');
  assert.equal(afterClear.polygons.length, 0);
});

test('WebMapCanvas wraps SharedMapStage full-bleed with zero-reupload memoization and strict BC Gov VPro CSS tokens', () => {
  const capturedProps = [];
  const SharedStageStub = ($$renderer, props) => {
    capturedProps.push(props);
    $$renderer.push('<div data-stub-shared-stage>');
    props.leftOverlay?.($$renderer);
    props.bottomOverlay?.($$renderer);
    $$renderer.push('</div>');
  };
  const WebMapCanvasComp = loadServerComponent('web/WebMapCanvas.svelte', {
    '../spatial/SharedMapStage.svelte': { __esModule: true, default: SharedStageStub },
  });

  // 1. Empty startup defers initial fit so map jumps once after plots load
  const emptyHtml = render(WebMapCanvasComp, {
    props: {
      allPoints: [],
      matchedPoints: [],
      isFiltered: false,
      onSelectPlot: () => {},
    },
  }).body;
  assert.match(emptyHtml, /data-web-map-canvas/);
  assert.match(emptyHtml, /data-stub-shared-stage/);
  assert.equal(capturedProps.length, 1);
  assert.equal(capturedProps[0].isWebMode, true);
  assert.equal(capturedProps[0].showAdminBoundaries, false);
  assert.equal(capturedProps[0].showWmsOverlay, false);
  assert.equal(capturedProps[0].showDiscrepancyVectors, false);
  assert.equal(capturedProps[0].show3DTilt, false);
  assert.equal(capturedProps[0].deferInitialFit, true);
  assert.equal(capturedProps[0].matchedPlotNumbers, null);

  // 2. Loaded + filtered maps BECMasterMapPoint -> MapPlotPoint and builds matchedPlotNumbers Set
  const loadedHtml = render(WebMapCanvasComp, {
    props: {
      allPoints: [
        { plotNumber: '00337', lat: 54.5, lon: -128.6, zone: 'CWH', subZone: 'ws1', siteSeries: '01', projectId: 'P1', region: 'RSK' },
        { plotNumber: '00412', lat: 54.6, lon: -128.4, zone: 'ICH', subZone: 'mc1', siteSeries: '04', projectId: 'P1', region: 'RSK' },
      ],
      matchedPoints: [
        { plotNumber: '00337', lat: 54.5, lon: -128.6, zone: 'CWH', subZone: 'ws1', siteSeries: '01', projectId: 'P1', region: 'RSK' },
      ],
      isFiltered: true,
      activePlotNumber: '00337',
      onSelectPlot: () => {},
    },
  }).body;
  assert.match(loadedHtml, /data-stub-shared-stage/);
  assert.equal(capturedProps.length, 2);
  assert.equal(capturedProps[1].deferInitialFit, false);
  assert.equal(capturedProps[1].plots.length, 2);
  assert.equal(capturedProps[1].plots[0].fieldBgc, 'CWHws1');
  assert.equal(capturedProps[1].plots[0].siteUnit, '01');
  assert.equal(capturedProps[1].matchedPlotNumbers.has('00337'), true);
  assert.equal(capturedProps[1].matchedPlotNumbers.has('00412'), false);

  // 3. Full-bleed architecture, zero-reupload & BC Gov token / line-limit hygiene across refactored web files
  const mapCanvasSrc = readSrc('web/WebMapCanvas.svelte');
  assert.match(mapCanvasSrc, /import SharedMapStage from '\.\.\/spatial\/SharedMapStage\.svelte'/);
  assert.match(mapCanvasSrc, /\$derived<MapPlotPoint\[]>\(allPoints\.map\(toMapPlotPoint\)\)/);
  assert.doesNotMatch(mapCanvasSrc, /map\.setStyle|buildPlotsGeoJSON|web-map-toolbar|web-map-legend/);

  const explorerSrc = readSrc('web/WebBECMasterExplorer.svelte');
  assert.doesNotMatch(explorerSrc, /web-map-right-col/);
  assert.match(explorerSrc, /window\.innerWidth < 1200/);
  assert.match(explorerSrc, /\{#snippet leftOverlay\(\)\}/);
  assert.match(explorerSrc, /\{#snippet bottomOverlay\(\)\}/);

  for (const rel of [
    'web/WebBECMasterExplorer.svelte',
    'web/WebMapCanvas.svelte',
    'web/WebFilterSidebar.svelte',
    'web/WebFilterSelectModeSection.svelte',
    'web/WebDownloadCard.svelte',
  ]) {
    const src = readSrc(rel);
    const lineCount = src.split('\n').length;
    assert.ok(lineCount < 900, `${rel} must stay under 900 lines (got ${lineCount})`);
    const styleBlock = src.match(/<style>([\s\S]*?)<\/style>/)?.[1] ?? '';
    assert.doesNotMatch(styleBlock, /#[0-9a-fA-F]{3,8}\b/, `${rel} <style> must use var(--vpro-*) with zero raw hexes`);
  }
});
