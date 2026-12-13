const assert = require('node:assert/strict');
const { existsSync, readFileSync } = require('node:fs');
const path = require('node:path');
const { test } = require('node:test');
const vm = require('node:vm');
const ts = require('typescript');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');

const FE_ROOT = path.resolve(__dirname, '..');
const REPO_ROOT = path.resolve(FE_ROOT, '..', '..');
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
    AbortController,
    EventTarget,
    CustomEvent,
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
    RegExp,
    encodeURIComponent,
    decodeURIComponent,
    console,
    setTimeout,
    clearTimeout,
    ...globals,
    module: mod,
    exports: mod.exports,
    require(specifier) {
      if (Object.hasOwn(deps, specifier)) {
        return deps[specifier];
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
    AbortController,
    EventTarget,
    CustomEvent,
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
    RegExp,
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
        return { Browser: { OpenURL: () => Promise.resolve() } };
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

function parseYamlDropdownOptions(yamlText, fieldId) {
  const sectionRe = new RegExp(`id:\\s*${fieldId}\\b[\\s\\S]*?options:\\s*\\n((?:\\s+-\\s+[^\\n]+\\n?)+)`);
  const match = yamlText.match(sectionRe);
  assert.ok(match, `Could not find options for YAML field id=${fieldId}`);
  return match[1]
    .split('\n')
    .map((line) => line.replace(/^\s*-\s+/, '').trim())
    .filter(Boolean);
}

test('feedbackLink constants stay in 100% lockstep with .github/ISSUE_TEMPLATE YAML forms and config.yml', () => {
  const feedbackMod = runTsModule('shared/feedbackLink.ts');

  const configYml = readFileSync(path.join(REPO_ROOT, '.github', 'ISSUE_TEMPLATE', 'config.yml'), 'utf8');
  assert.match(configYml, /^blank_issues_enabled:\s*false\b/m);

  const bugYml = readFileSync(
    path.join(REPO_ROOT, '.github', 'ISSUE_TEMPLATE', feedbackMod.BUG_ISSUE_TEMPLATE),
    'utf8'
  );
  const featureYml = readFileSync(
    path.join(REPO_ROOT, '.github', 'ISSUE_TEMPLATE', feedbackMod.FEATURE_ISSUE_TEMPLATE),
    'utf8'
  );

  assert.equal(feedbackMod.GITHUB_REPO, 'Boostao/vpro');
  assert.equal(feedbackMod.GITHUB_ISSUES_NEW_URL, 'https://github.com/Boostao/vpro/issues/new');
  assert.equal(feedbackMod.GITHUB_ISSUES_CHOOSE_URL, 'https://github.com/Boostao/vpro/issues/new/choose');
  assert.equal(feedbackMod.MAX_GITHUB_FEEDBACK_URL_LENGTH, 3000);

  assert.deepEqual([...feedbackMod.BUG_SUBSYSTEM_OPTIONS], parseYamlDropdownOptions(bugYml, 'subsystem'));
  assert.deepEqual([...feedbackMod.OS_PLATFORM_OPTIONS], parseYamlDropdownOptions(bugYml, 'os_platform'));
  assert.match(bugYml, /^\s*id:\s*app_version\b/m);
  assert.match(bugYml, /^\s*id:\s*expected_vs_actual\b/m);

  assert.deepEqual([...feedbackMod.FEATURE_PERSONA_OPTIONS], parseYamlDropdownOptions(featureYml, 'persona'));
  assert.deepEqual([...feedbackMod.FEATURE_HORIZON_OPTIONS], parseYamlDropdownOptions(featureYml, 'horizon'));
  assert.match(featureYml, /^\s*id:\s*problem_and_outcome\b/m);
});

test('buildFeedbackPayload populates exact bug & feature YAML query params for Desktop and Web Explorer', () => {
  const feedbackMod = runTsModule('shared/feedbackLink.ts');

  // 1. Desktop bug report
  const desktopBug = feedbackMod.buildFeedbackPayload({
    kind: 'bug',
    title: 'Soil mineral horizons appear inverted',
    description: 'Mineral horizons displayed upper depth larger than lower depth.',
    hasScreenshot: true,
    nowIso: '2026-12-11T18:30:00Z',
    context: {
      runtimeMode: 'desktop',
      activeView: 'fs882',
      recentErrorCount: 2,
      about: {
        appVersion: '2.1.1-dev.20261206',
        buildMode: 'alpha',
        gitCommit: '6771a19c1234567890abcdef',
        schemaVersion: 'VP08',
        releaseChannel: 'stable',
        os: 'windows',
        arch: 'amd64',
        configPath: 'C:\\Users\\alice\\AppData\\Roaming\\vpro\\config.yml',
        dataDir: 'C:\\Users\\alice\\AppData\\Local\\vpro',
        libraryStamps: {
          becVersion: 'BECdb v13',
          taxonomyVersion: 'BCPlantTaxonomy v19',
          lmh25Edition: 'LMH25 (2023)',
        },
      },
    },
  });

  assert.equal(desktopBug.template, '01-field-entry-and-access-parity.yml');
  assert.equal(desktopBug.truncated, false);
  assert.equal(desktopBug.redactedMatches, 0);
  const bugUrl = new URL(desktopBug.url);
  assert.equal(bugUrl.origin + bugUrl.pathname, 'https://github.com/Boostao/vpro/issues/new');
  assert.equal(bugUrl.searchParams.get('template'), '01-field-entry-and-access-parity.yml');
  assert.equal(bugUrl.searchParams.get('title'), 'Soil mineral horizons appear inverted');
  assert.equal(bugUrl.searchParams.get('subsystem'), 'FS882 Multi-Tab / Two-Page Entry');
  assert.equal(bugUrl.searchParams.get('os_platform'), 'Windows 11 (Desktop / Laptop)');
  assert.equal(
    bugUrl.searchParams.get('app_version'),
    'v2.1.1-dev.20261206 (alpha · 6771a19), windows/amd64, BECdb v13, BCPlantTaxonomy v19, VP08'
  );
  const expectedActual = bugUrl.searchParams.get('expected_vs_actual') || '';
  assert.match(expectedActual, /Mineral horizons displayed upper depth/);
  assert.match(expectedActual, /Recent error notifications: 2/);
  assert.match(expectedActual, /Screenshot: Captured in VPro/);
  assert.doesNotMatch(desktopBug.url, /alice|AppData|config\.yml/i);
  assert.doesNotMatch(desktopBug.offlineMarkdown, /alice|AppData|config\.yml/i);

  // 2. Web Explorer bug report
  const webBug = feedbackMod.buildFeedbackPayload({
    kind: 'bug',
    title: '',
    description: 'BGC labels overlap on zoom.',
    nowIso: '2026-12-11T18:30:00Z',
    context: {
      runtimeMode: 'web-readonly',
      activeView: 'map',
      snapshotId: 'becmaster-2026-11',
      publishedAt: '2026-11-25T00:00:00Z',
      redacted: true,
      becVersion: 'BECdb v13',
      taxonomyVersion: 'BCPlantTaxonomy v19',
      viewportWidth: 1440,
      viewportHeight: 900,
      recentErrorCount: 0,
    },
  });

  const webUrl = new URL(webBug.url);
  assert.equal(webUrl.searchParams.get('template'), '01-field-entry-and-access-parity.yml');
  assert.equal(webUrl.searchParams.get('title'), '[Web Explorer] Map & Filter (Web Explorer)');
  assert.equal(webUrl.searchParams.get('subsystem'), '3D MapLibre Geospatial Workbench');
  assert.equal(webUrl.searchParams.get('os_platform'), 'Browser / Server Mode');
  assert.match(webUrl.searchParams.get('app_version') || '', /VPro Web Explorer \(becmaster-2026-11 · 2026-11-25\)/);
  assert.match(webUrl.searchParams.get('expected_vs_actual') || '', /Window size: 1440x900/);

  // 3. Feature proposal
  const feature = feedbackMod.buildFeedbackPayload({
    kind: 'feature',
    title: 'Flat two-column SU table with Excel copy and paste',
    description: 'Allow pasting PlotNumber and SiteUnit columns directly from a spreadsheet.',
    persona: 'Provincial Custodian / Cloud BECMaster Admin',
    horizon: 'Horizon 1 — Desktop & R SDK Hardening (v2.0)',
    nowIso: '2026-12-11T18:30:00Z',
    context: {
      runtimeMode: 'desktop',
      activeView: 'classification-explorer',
      appVersion: '2.1.0',
      os: 'darwin',
      arch: 'universal',
    },
  });

  const featUrl = new URL(feature.url);
  assert.equal(featUrl.searchParams.get('template'), '04-roadmap-feature-proposal.yml');
  assert.equal(featUrl.searchParams.get('title'), 'Flat two-column SU table with Excel copy and paste');
  assert.equal(featUrl.searchParams.get('persona'), 'Provincial Custodian / Cloud BECMaster Admin');
  assert.equal(featUrl.searchParams.get('horizon'), 'Horizon 1 — Desktop & R SDK Hardening (v2.0)');
  assert.match(featUrl.searchParams.get('problem_and_outcome') || '', /SU & Hierarchy Explorer/);
  assert.equal(featUrl.searchParams.get('subsystem'), null);
  assert.match(feature.offlineMarkdown, /# VPro Feature \/ Improvement Suggestion/);
  assert.match(feature.offlineMarkdown, /\*\*Role \/ Beneficiary:\*\* Provincial Custodian \/ Cloud BECMaster Admin/);
});

test('strict fail-closed privacy guard redacts PlotNumbers, project files, paths, emails/IDIR, SQL rows, and GPS/UTM coordinates', () => {
  const feedbackMod = runTsModule('shared/feedbackLink.ts');

  const leakyDescription = [
    'Opened C:\\Users\\alice\\AppData\\Local\\vpro\\projects\\SIBEC_All_2026.accdb and /home/bob/bec/Alpine2023.db.',
    'Also checked \\\\govfs01\\bec\\shared\\HaidaGwaii_2019.mdb and Sample.db plus plots_export.gpkg.',
    'Plot 00337 and PlotNumber: 0002801 and Plot #MAHA05 failed.',
    'User alice.ecologist@example.org signed in as IDIR\\alice_bc (idir=alice_bc).',
    'Coords were 54.401733, -130.280011 and Latitude: 49.2827 Longitude=-123.1207 and 54°24\'12"N.',
    'UTM 9U 416900 6028975 (Easting: 416900, Northing=6028975) and raw 416900 6028975.',
    'Row JSON {"PlotNumber":"5760463","Latitude":54.5} and INSERT INTO Sample_Env VALUES (\'00337\').',
    'SecretProjectToken appeared in a note.',
    'General note: PlotNumber field validation works across 51 plots in LMH25 (2023).',
  ].join('\n');

  const payload = feedbackMod.buildFeedbackPayload({
    kind: 'bug',
    title: 'Crash on Plot 00337 in Sample.db for alice.ecologist@example.org',
    description: leakyDescription,
    nowIso: '2026-12-11T18:30:00Z',
    context: {
      runtimeMode: 'desktop',
      activeView: 'fs882',
      appVersion: '2.1.0',
      os: 'windows',
      arch: 'amd64',
      forbiddenTokens: ['SecretProjectToken'],
      about: {
        configPath: 'C:\\Users\\alice\\AppData\\Roaming\\vpro\\config.yml',
        dataDir: '/Users/alice/Library/Application Support/vpro',
        libraryStamps: {
          becVersion: 'BECdb v13',
          taxonomyVersion: 'BCPlantTaxonomy v19',
        },
      },
    },
  });

  assert.ok(payload.redactedMatches >= 12, `Expected >= 12 redactions, got ${payload.redactedMatches}`);

  const decodedUrl = decodeURIComponent(payload.url);
  for (const combined of [payload.url, decodedUrl, payload.offlineMarkdown]) {
    for (const forbidden of [
      'alice_bc',
      'alice.ecologist@example.org',
      'SIBEC_All_2026.accdb',
      'Alpine2023.db',
      'HaidaGwaii_2019.mdb',
      'Sample.db',
      'plots_export.gpkg',
      '00337',
      '0002801',
      'MAHA05',
      '5760463',
      '54.401733',
      '-130.280011',
      '49.2827',
      '-123.1207',
      '416900',
      '6028975',
      'govfs01',
      'AppData',
      'config.yml',
      'SecretProjectToken',
      'INSERT INTO',
    ]) {
      assert.equal(
        combined.toLowerCase().includes(forbidden.toLowerCase()),
        false,
        `Sensitive value "${forbidden}" leaked into feedback output`
      );
    }
  }

  // Ordinary non-sensitive BEC prose remains intact.
  assert.match(payload.offlineMarkdown, /PlotNumber field validation works across 51 plots in LMH25 \(2023\)/);

  // Direct redactSensitiveFeedbackText call works as expected.
  const direct = feedbackMod.redactSensitiveFeedbackText('Contact bob@example.org about /tmp/test.db');
  assert.equal(direct.redactedCount >= 2, true);
  assert.doesNotMatch(direct.text, /bob@example\.org|\/tmp\/test\.db/);
});

test('URL length cap enforces <= 3000 chars safely with multi-byte Unicode while preserving diagnostics and full offline Markdown', () => {
  const feedbackMod = runTsModule('shared/feedbackLink.ts');

  const longDescription = `${'Ecological workflow details — BGC subzone note — '.repeat(140)}${'é'.repeat(80)}`;
  const payload = feedbackMod.buildFeedbackPayload({
    kind: 'bug',
    title: 'Long report truncation test',
    description: longDescription,
    nowIso: '2026-12-11T18:30:00Z',
    context: {
      runtimeMode: 'desktop',
      activeView: 'geospatial-map',
      appVersion: '2.1.0',
      buildMode: 'alpha',
      gitCommit: '6771a19',
      os: 'linux',
      arch: 'amd64',
      becVersion: 'BECdb v13',
      taxonomyVersion: 'BCPlantTaxonomy v19',
      schemaVersion: 'VP08',
      recentErrorCount: 3,
    },
  });

  assert.equal(payload.truncated, true);
  assert.ok(
    payload.url.length <= feedbackMod.MAX_GITHUB_FEEDBACK_URL_LENGTH,
    `Expected URL length <= 3000, got ${payload.url.length}`
  );
  const parsed = new URL(payload.url);
  assert.equal(parsed.searchParams.get('template'), '01-field-entry-and-access-parity.yml');
  assert.equal(parsed.searchParams.get('subsystem'), '3D MapLibre Geospatial Workbench');
  assert.equal(parsed.searchParams.get('os_platform'), 'Linux (deb / rpm / tar.gz)');
  const body = parsed.searchParams.get('expected_vs_actual') || '';
  assert.match(body, /Trimmed to fit browser link limit/);
  assert.match(body, /App Diagnostics \(Sanitized\)/);
  assert.match(body, /Recent error notifications: 3/);
  // Offline Markdown retains the full description without URL truncation.
  assert.ok(payload.offlineMarkdown.length > longDescription.length);
  assert.doesNotMatch(payload.offlineMarkdown, /Trimmed to fit browser link limit/);
});

test('all 27 Desktop ShellViewId values, Web Explorer tabs, OS variants, and offline Markdown format cleanly', () => {
  const feedbackMod = runTsModule('shared/feedbackLink.ts');

  const allDesktopViews = [
    'home',
    'plots',
    'geospatial-map',
    'diagnostic-synthesis',
    'r-sidecar',
    'quarto-unit-report',
    'hierarchy',
    'fs882',
    'datasheet',
    'classification-explorer',
    'plot-profiling',
    'project-admin',
    'lump-editor',
    'interchange-hub',
    'long-environment',
    'summary-environment',
    'long-vegetation',
    'summary-vegetation',
    'lifeform-summary',
    'subzone-matrix',
    'sus-with-plots',
    'table-csv',
    'user-log',
    'plot-locations',
    'google-earth-review',
    'picture-manager',
    'plot-label-preview',
  ];

  const validSubsystems = new Set(feedbackMod.BUG_SUBSYSTEM_OPTIONS);
  for (const viewId of [...allDesktopViews, 'map', 'reports', 'analysis', 'sivi', 'cloud-sync', 'validation']) {
    const mapped = feedbackMod.mapViewToBugSubsystem(viewId);
    assert.ok(validSubsystems.has(mapped), `Invalid subsystem "${mapped}" for view "${viewId}"`);
    const label = feedbackMod.formatViewDisplayLabel(viewId);
    assert.ok(label.length > 0, `Empty display label for view "${viewId}"`);
  }

  assert.equal(feedbackMod.mapViewToBugSubsystem('home', 'Cloud BECMaster Sync'), 'Cloud BECMaster Sync');
  assert.equal(
    feedbackMod.mapViewToBugSubsystem('unknown-view', 'Not A Real Option'),
    'Help Drawer / Guided Tours / UI Layout'
  );

  assert.equal(
    feedbackMod.mapOsToPlatformOption({ runtimeMode: 'web-readonly', os: 'linux' }),
    'Browser / Server Mode'
  );
  assert.equal(
    feedbackMod.mapOsToPlatformOption({ runtimeMode: 'desktop', os: 'windows', isToughbook: true }),
    'Windows 11 (Field Toughbook / Tablet)'
  );
  assert.equal(
    feedbackMod.mapOsToPlatformOption({ runtimeMode: 'desktop', os: 'darwin' }),
    'macOS (Universal App)'
  );
  assert.equal(
    feedbackMod.mapOsToPlatformOption({ runtimeMode: 'desktop', os: 'linux' }),
    'Linux (deb / rpm / tar.gz)'
  );

  const diag = feedbackMod.buildSanitizedDiagnostics({
    runtimeMode: 'desktop',
    activeView: 'geospatial-map',
    appVersion: '2.1.0',
    os: 'windows',
    arch: 'amd64',
    recentErrorCount: 1,
  });
  const md = feedbackMod.formatOfflineFeedbackMarkdown({
    kind: 'bug',
    title: 'Map overlay issue',
    description: 'Roads toggle hid imagery.',
    hasScreenshot: true,
    diagnostics: diag,
    nowIso: '2026-12-11T19:00:00Z',
  });
  assert.match(md, /^# VPro Bug Report/);
  assert.match(md, /\*\*Active Screen:\*\* 3D Map/);
  assert.doesNotMatch(md, /MapLibre/i);
  assert.match(md, /## Screenshot/);
  assert.equal(/\p{Extended_Pictographic}/u.test(md), false);
});

test('openExternalUrl and wailsWebRuntime Browser.OpenURL route Desktop vs Web safely and reject unsafe schemes', async () => {
  const openedDesktop = [];
  const openedWindow = [];

  const desktopMod = runTsModule(
    'shared/externalUrl.ts',
    {
      '@wailsio/runtime': {
        Browser: {
          OpenURL: async (url) => {
            openedDesktop.push(url);
          },
        },
      },
      '../web/runtimeMode': { IS_WEB_READONLY: false },
    },
    {
      window: {
        open: (...args) => openedWindow.push(args),
      },
    }
  );

  assert.equal(desktopMod.isSafeExternalUrl('https://github.com/Boostao/vpro/issues/new'), true);
  assert.equal(desktopMod.isSafeExternalUrl('javascript:alert(1)'), false);
  assert.equal(desktopMod.isSafeExternalUrl('file:///etc/passwd'), false);
  assert.equal(desktopMod.isSafeExternalUrl(''), false);

  assert.equal(await desktopMod.openExternalUrl('https://github.com/Boostao/vpro/issues/new'), true);
  assert.deepEqual(openedDesktop, ['https://github.com/Boostao/vpro/issues/new']);
  assert.equal(openedWindow.length, 0);

  // Desktop fallback when Browser.OpenURL throws
  assert.equal(
    await desktopMod.openExternalUrl('https://github.com/Boostao/vpro/issues/new', {
      openUrl: async () => {
        throw new Error('Wails runtime not attached');
      },
    }),
    true
  );
  assert.deepEqual(openedWindow[0], ['https://github.com/Boostao/vpro/issues/new', '_blank', 'noopener,noreferrer']);

  // Unsafe URL rejected fail-closed
  assert.equal(await desktopMod.openExternalUrl('javascript:alert(1)'), false);
  assert.equal(openedDesktop.length, 1);
  assert.equal(openedWindow.length, 1);

  // Web mode calls window.open directly
  const webOpened = [];
  const webMod = runTsModule(
    'shared/externalUrl.ts',
    {
      '@wailsio/runtime': { Browser: { OpenURL: () => Promise.resolve() } },
      '../web/runtimeMode': { IS_WEB_READONLY: true },
    },
    {
      window: {
        open: (...args) => webOpened.push(args),
      },
    }
  );
  assert.equal(await webMod.openExternalUrl('https://github.com/Boostao/vpro/issues/new'), true);
  assert.deepEqual(webOpened, [['https://github.com/Boostao/vpro/issues/new', '_blank', 'noopener,noreferrer']]);

  // wailsWebRuntime.Browser.OpenURL opens safe URLs and ignores unsafe URLs
  const runtimeOpened = [];
  const generatedRpcMap = runTsModule('web/generatedRpcMap.ts');
  const runtimeMode = runTsModule('web/runtimeMode.ts', {}, { __VPRO_WEB_READONLY__: true });
  const wailsWebRuntime = runTsModule(
    'web/wailsWebRuntime.ts',
    {
      './generatedRpcMap': generatedRpcMap,
      './runtimeMode': runtimeMode,
    },
    {
      window: {
        open: (...args) => runtimeOpened.push(args),
      },
    }
  );

  await wailsWebRuntime.Browser.OpenURL('https://github.com/Boostao/vpro/issues/new?template=01-field-entry-and-access-parity.yml');
  await wailsWebRuntime.Browser.OpenURL('javascript:alert(1)');
  assert.deepEqual(runtimeOpened, [
    ['https://github.com/Boostao/vpro/issues/new?template=01-field-entry-and-access-parity.yml', '_blank', 'noopener,noreferrer'],
  ]);
});

test('feedbackScreenshot pure helpers scale cleanly and FeedbackModal compiles & renders with zero warnings or emojis', async () => {
  const shotMod = runTsModule('shared/feedbackScreenshot.ts');
  assert.deepEqual({ ...shotMod.computeScaledDimensions(3200, 1800, 1600, 1200) }, { width: 1600, height: 900 });
  assert.deepEqual({ ...shotMod.computeScaledDimensions(800, 600, 1600, 1200) }, { width: 800, height: 600 });
  assert.equal(shotMod.formatScreenshotBytes(0), '0 B');
  assert.equal(shotMod.formatScreenshotBytes(512), '512 B');
  assert.equal(shotMod.formatScreenshotBytes(15360), '15.0 KB');
  assert.equal(shotMod.formatScreenshotBytes(2 * 1024 * 1024), '2.0 MB');
  assert.equal(
    shotMod.buildScreenshotFilename(new Date('2026-12-11T18:05:09Z')),
    'vpro-feedback-screenshot-20261211-180509.png'
  );
  // Safe non-browser guards return false / error object cleanly without throwing.
  assert.equal(await shotMod.copyScreenshotToClipboard({ blob: {}, dataUrl: '', width: 1, height: 1, byteLength: 1, method: 'viewport-canvas', filename: 'a.png' }), false);
  assert.equal(shotMod.downloadScreenshotPng({ blob: {}, dataUrl: '', width: 1, height: 1, byteLength: 1, method: 'viewport-canvas', filename: 'a.png' }), false);
  assert.equal(await shotMod.readScreenshotFromClipboardEvent({}), null);
  const noDomCapture = await shotMod.captureAppScreenshot();
  assert.equal(noDomCapture.ok, false);
  assert.equal(await shotMod.copyPlainTextToClipboard('offline report'), false);
  assert.equal(shotMod.isVoiceDictationSupported(), false);
  assert.equal(
    shotMod.startVoiceDictation({ onTranscript: () => {}, onError: () => {}, onEnd: () => {} }),
    null
  );

  const emojiRe = /\p{Extended_Pictographic}/u;
  for (const rel of [
    'shared/externalUrl.ts',
    'shared/feedbackLink.ts',
    'shared/feedbackScreenshot.ts',
    'shared/FeedbackModal.svelte',
  ]) {
    assert.equal(emojiRe.test(readSrc(rel)), false, `${rel} must contain zero emojis`);
  }

  compileSvelte('shared/FeedbackModal.svelte', 'client');
  compileSvelte('shared/FeedbackModal.svelte', 'server');

  const feedbackMod = runTsModule('shared/feedbackLink.ts');
  const externalMod = runTsModule('shared/externalUrl.ts', {
    '@wailsio/runtime': { Browser: { OpenURL: () => Promise.resolve() } },
    '../web/runtimeMode': { IS_WEB_READONLY: true },
  });

  const FeedbackModal = loadServerComponent('shared/FeedbackModal.svelte', {
    './ModalDialogTrap.svelte': () => '',
    './externalUrl': externalMod,
    './feedbackLink': feedbackMod,
    './feedbackScreenshot': shotMod,
  });

  const html = render(FeedbackModal, {
    props: {
      open: true,
      onclose: () => {},
      context: {
        runtimeMode: 'web-readonly',
        activeView: 'map',
        snapshotId: 'becmaster-2026-11',
        publishedAt: '2026-11-25T00:00:00Z',
        becVersion: 'BECdb v13',
        taxonomyVersion: 'BCPlantTaxonomy v19',
        viewportWidth: 1366,
        viewportHeight: 768,
        recentErrorCount: 1,
        about: {
          configPath: '/home/alice/vpro/config.yml',
          dataDir: 'C:\\Users\\alice\\AppData\\Local\\vpro',
        },
      },
    },
  }).body;

  assert.match(html, /data-feedback-modal/);
  assert.match(html, /Send Feedback/);
  assert.match(html, /Report a Bug/);
  assert.match(html, /Suggest an Improvement/);
  assert.match(html, /Capture App Screenshot/);
  assert.match(html, /Sanitized Diagnostics Preview/);
  assert.match(html, /No plot data, coordinates, file paths, or emails included/);
  assert.match(html, /Open in GitHub Issues/);
  assert.match(html, /Copy Report \(Offline \/ Email\)/);
  assert.match(html, /becmaster-2026-11/);
  assert.match(html, /1366x768/);
  assert.doesNotMatch(html, /\/home\/alice|AppData|config\.yml|MapLibre/i);
  assert.equal(emojiRe.test(html), false);
});
