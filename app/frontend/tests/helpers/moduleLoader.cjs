const assert = require('node:assert/strict');
const vm = require('node:vm');
const { readFileSync } = require('node:fs');
const path = require('node:path');
const ts = require('typescript');
const { compile } = require('svelte/compiler');
const {
  TESTS_ROOT,
  srcPath,
  readSrc,
  canonicalLocalSpecifier,
  resolveDependency,
  resolveLocalSourceFile,
} = require('./srcResolver.cjs');

if (!globalThis.__vproContextDisposers) {
  globalThis.__vproContextDisposers = new Set();
}

const wailsRuntimeStub = {
  Events: { On: () => () => {} },
  Call: { RuntimeError: class RuntimeError extends Error {} },
  CancelledRejectionError: class CancelledRejectionError extends Error {},
};

const serverReads = {
  ReadRequests: class {
    track(request) {
      return request;
    }
    cancelAll() {}
  },
  trackIfCancellable(reads, request) {
    if (
      request !== null &&
      typeof request === 'object' &&
      typeof request.cancel === 'function' &&
      reads &&
      typeof reads.track === 'function'
    ) {
      return reads.track(request);
    }
    return Promise.resolve(request);
  },
  formatError(cause) {
    return loadTypeScript('shared/readRequests.ts', {
      '@wailsio/runtime': wailsRuntimeStub,
    }).formatError(cause);
  },
  expectedReadCancellation() {
    return false;
  },
};

const ssrReactiveSessionStub = {
  observeSession(getSession, read) {
    return {
      get current() {
        const s = getSession();
        return s ? read(s) : undefined;
      },
    };
  },
  observeSessionView(getSession) {
    return {
      get current() {
        const s = getSession();
        return s ? s.view() : undefined;
      },
    };
  },
};

const noopNotificationsStub = {
  notifications: {
    push: () => ({ id: 'stub' }),
    success: () => ({ id: 'stub' }),
    info: () => ({ id: 'stub' }),
    warning: () => ({ id: 'stub' }),
    error: () => ({ id: 'stub' }),
    triggerAction: () => false,
    markRead() {},
    markAllRead() {},
    clearHistory() {},
    dismissToast() {},
    pauseToast() {},
    resumeToast() {},
    subscribe: (fn) => {
      fn({ entries: [], toasts: [], unreadCount: 0, unreadErrorCount: 0, unreadWarningCount: 0, badgeSeverity: 'none' });
      return () => {};
    },
    getSnapshot: () => ({
      entries: [],
      toasts: [],
      unreadCount: 0,
      unreadErrorCount: 0,
      unreadWarningCount: 0,
      badgeSeverity: 'none',
    }),
  },
};

const BUILTIN_SSR_MODULE_FACTORIES = {
  './notificationService.svelte': () => noopNotificationsStub,
  './reactiveSession.svelte': () => ssrReactiveSessionStub,
  './readRequests': () => serverReads,
  './ProjectMetadataEditor.svelte': () => ({ default: () => {} }),
  './SummaryVegetationWorkbookPanel.svelte': () => ({ default: () => {} }),
  './summaryVegetationPreferences': () => ({ summaryVegetationPreferenceSession: null }),
  './summaryVegetationQualityPreferences': () => ({
    ...qualityPreferenceHelpers().preferences,
    summaryVegetationQualityPreferenceSession: null,
  }),
  './summaryVegetationPresentationPreferences': () => ({ summaryVegetationPresentationPreferenceSession: null }),
  './summaryVegetationFieldListDesktop': () => ({
    summaryVegetationFieldListDesktop: { enabled: false, contextAvailable: () => false },
  }),
  './summaryVegetationEnvironmentalDesktop': () => ({
    summaryEnvironmentalEnabled: false,
    summaryEnvironmentalDesktop: {},
    summaryEnvironmentalPort: {},
  }),
  './SummaryVegetationQualityPreferences.svelte': (dependencies) => ({
    default: serverComponent(
      readSrc('SummaryVegetationQualityPreferences.svelte'),
      'SummaryVegetationQualityPreferences.svelte',
      { ...dependencies, './summaryVegetationQualityPreferences': qualityPreferenceHelpers().preferences }
    ),
  }),
};

function serverComponent(source, filename, dependencies = {}, _environment = {}) {
  const resolvedFilename = srcPath(filename);
  const fromDir = path.dirname(resolvedFilename);
  const compiled = compile(source, { filename: resolvedFilename, generate: 'server' });
  assert.equal(compiled.warnings.length, 0);
  const module = { exports: {} };
  const code = ts.transpileModule(compiled.js.code, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: false },
  }).outputText;
  vm.runInNewContext(code, {
    module,
    exports: module.exports,
    structuredClone,
    require(rawName) {
      const canon = canonicalLocalSpecifier(rawName);
      const matched = resolveDependency(rawName, dependencies);
      if (matched.found) {
        if (canon === './readRequests' && matched.value && typeof matched.value === 'object') {
          return { ...serverReads, ...matched.value };
        }
        return matched.value;
      }
      if (rawName === 'svelte' || rawName.startsWith('svelte/')) return require(rawName);
      if (rawName === '@wailsio/runtime') return wailsRuntimeStub;
      if (rawName === '@lucide/svelte') {
        return new Proxy({}, { get: () => () => {} });
      }
      if (canon.endsWith('.css')) return {};
      if (Object.prototype.hasOwnProperty.call(BUILTIN_SSR_MODULE_FACTORIES, canon)) {
        return BUILTIN_SSR_MODULE_FACTORIES[canon](dependencies);
      }
      const qualityDep = resolveDependency('./qualityEditor', dependencies);
      const qualityModule = () =>
        qualityDep.found ? qualityDep.value : loadTypeScript('qualityEditor.ts', { './becEditor': loadTypeScript('becEditor.ts') });
      if (canon === './ordinaryEditor' || canon === './otherEditor' || canon === './soilChildEditor') {
        return loadTypeScript(`${canon.slice(2)}.ts`, {
          './qualityEditor': qualityModule(),
          './numericEditor': loadTypeScript('numericEditor.ts'),
        });
      }
      if (canon === './catalogueLookup' && qualityDep.found) {
        return loadTypeScript('catalogueLookup.ts', {
          './qualityEditor': qualityDep.value,
          './readRequests': serverReads,
        });
      }
      if (canon.endsWith('bindings/github.com/boostao/vpro/app')) {
        return new Proxy({}, { get: () => new Proxy({}, { get: () => async () => null }) });
      }
      if (canon.endsWith('bindings/events')) {
        return { VproCloseRequest: 'vpro:close-request' };
      }
      const localTarget = resolveLocalSourceFile(fromDir, rawName);
      if (localTarget) {
        if (localTarget.endsWith('.svelte')) {
          return { default: serverComponent(readFileSync(localTarget, 'utf8'), localTarget, dependencies) };
        }
        return loadTypeScript(localTarget, dependencies);
      }
      throw new Error(`Unexpected renderer dependency ${rawName}`);
    },
  });
  return module.exports.default;
}

const cachedTranspiledTs = new Map();
const cachedResourceJson = new Map();

function loadTypeScript(filename, dependencies = {}, globals = {}, evalCache = null) {
  const resolvedFilename = srcPath(filename);
  if (evalCache && evalCache.has(resolvedFilename)) return evalCache.get(resolvedFilename);
  const fromDir = path.dirname(resolvedFilename);
  const isRuneModule = resolvedFilename.endsWith('.svelte.ts');
  const runeGlobals = isRuneModule
    ? {
        $state: Object.assign((v) => v, { raw: (v) => v, snapshot: (v) => v }),
        $derived: Object.assign((v) => v, { by: (fn) => fn() }),
        $effect: Object.assign(() => {}, { root: () => () => {} }),
      }
    : {};
  let jsCode = cachedTranspiledTs.get(resolvedFilename);
  if (!jsCode) {
    jsCode = ts.transpileModule(readSrc(filename), {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true },
    }).outputText;
    cachedTranspiledTs.set(resolvedFilename, jsCode);
  }
  const module = { exports: {} };
  if (evalCache) evalCache.set(resolvedFilename, module.exports);
  vm.runInNewContext(jsCode, {
    __vproContextDisposers: globalThis.__vproContextDisposers,
    ...runeGlobals,
    ...globals,
    module,
    exports: module.exports,
    structuredClone,
    require(rawName) {
      const canon = canonicalLocalSpecifier(rawName);
      const matched = resolveDependency(rawName, dependencies);
      if (matched.found) {
        if (canon === './readRequests' && matched.value && typeof matched.value === 'object') {
          return { ...serverReads, ...matched.value };
        }
        return matched.value;
      }
      if (rawName === 'svelte' || rawName.startsWith('svelte/')) return require(rawName);
      if (rawName === '@wailsio/runtime') return wailsRuntimeStub;
      if (canon === './notificationService.svelte') return noopNotificationsStub;
      if (canon === './reactiveSession.svelte') return ssrReactiveSessionStub;
      if (canon === './readRequests') return serverReads;
      const qualityDep = resolveDependency('./qualityEditor', dependencies);
      const restoreDep = resolveDependency('./projectMetadataRestore', dependencies);
      const transportDep = resolveDependency('./siviParentTransport', dependencies);
      const metadataDep = resolveDependency('./projectMetadataEditor', dependencies);
      if (canon === './siviMetadataWire') {
        if (transportDep.found) return transportDep.value;
        const quality = qualityDep.found
          ? qualityDep.value
          : loadTypeScript('qualityEditor.ts', { './becEditor': loadTypeScript('becEditor.ts', {}, {}, evalCache) }, {}, evalCache);
        return loadTypeScript(
          'siviMetadataWire.ts',
          {
            './projectMetadataRestore': restoreDep.found
              ? restoreDep.value
              : loadTypeScript(
                  'projectMetadataRestore.ts',
                  { './qualityEditor': quality, './projectMetadataEditor': {} },
                  {},
                  evalCache
                ),
          },
          {},
          evalCache
        );
      }
      if (canon === './twoPageSoilActivity' || canon === './twoPageVegetationActivity') {
        const quality = qualityDep.found
          ? qualityDep.value
          : loadTypeScript('qualityEditor.ts', { './becEditor': loadTypeScript('becEditor.ts', {}, {}, evalCache) }, {}, evalCache);
        return loadTypeScript(`${canon.slice(2)}.ts`, { './qualityEditor': quality }, {}, evalCache);
      }
      if (canon === './qualityMinimumReference') return qualityPreferenceHelpers().reference;
      if (canon === './siviChildSourceNotices') {
        const quality = qualityDep.found
          ? qualityDep.value
          : loadTypeScript('qualityEditor.ts', { './becEditor': loadTypeScript('becEditor.ts', {}, {}, evalCache) }, {}, evalCache);
        const metadata = metadataDep.found
          ? metadataDep.value
          : loadTypeScript(
              'projectMetadataEditor.ts',
              {
                './qualityEditor': quality,
                '../../resources/project-metadata-standard.json': [],
                '../../resources/project-metadata-template.json': [],
              },
              {},
              evalCache
            );
        return loadTypeScript(
          'siviChildSourceNotices.ts',
          {
            './heightEditor': loadTypeScript(
              'heightEditor.ts',
              { './numericEditor': loadTypeScript('numericEditor.ts', {}, {}, evalCache) },
              {},
              evalCache
            ),
            './projectMetadataEditor': metadata,
            './projectMetadataRestore': restoreDep.found
              ? restoreDep.value
              : loadTypeScript(
                  'projectMetadataRestore.ts',
                  { './qualityEditor': quality, './projectMetadataEditor': metadata },
                  {},
                  evalCache
                ),
          },
          {},
          evalCache
        );
      }
      if (rawName.includes('resources/') && rawName.endsWith('.json')) {
        const jsonPath = path.resolve(TESTS_ROOT, '../../resources', path.basename(rawName));
        if (!cachedResourceJson.has(jsonPath)) {
          cachedResourceJson.set(jsonPath, JSON.parse(readFileSync(jsonPath, 'utf8')));
        }
        return cachedResourceJson.get(jsonPath);
      }
      if (canon.endsWith('bindings/github.com/boostao/vpro/app')) {
        return new Proxy({}, { get: () => new Proxy({}, { get: () => async () => null }) });
      }
      if (canon.endsWith('bindings/events')) {
        return { VproCloseRequest: 'vpro:close-request' };
      }
      const localTarget = resolveLocalSourceFile(fromDir, rawName);
      if (localTarget && !localTarget.endsWith('.svelte')) {
        if (localTarget.endsWith('.json')) return JSON.parse(readFileSync(localTarget, 'utf8'));
        return loadTypeScript(localTarget, dependencies, globals, evalCache);
      }
      throw new Error(`Unexpected TypeScript dependency ${rawName}`);
    },
  });
  return module.exports;
}

const cachedReactiveCjs = new Map();
let activeReactiveDestroyCollector = null;

function getActiveReactiveDestroyCollector() {
  return activeReactiveDestroyCollector;
}

function setActiveReactiveDestroyCollector(collector) {
  activeReactiveDestroyCollector = collector;
}

function loadReactiveRuneModule(filename, dependencies = {}, globals = {}, evalCache = new Map()) {
  const { compileModule } = require('svelte/compiler');
  const runtime = require('svelte/internal/client');
  const resolved = srcPath(filename);
  if (evalCache && evalCache.has(resolved)) return evalCache.get(resolved);
  const fromDir = path.dirname(resolved);
  let cjs = cachedReactiveCjs.get(resolved);
  if (cjs === undefined) {
    const es = ts.transpileModule(readFileSync(resolved, 'utf8'), {
      compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext },
    }).outputText;
    const compiled = compileModule(es, { filename: resolved + '.js', generate: 'client' });
    cjs = ts.transpileModule(compiled.js.code, {
      compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS, esModuleInterop: true },
    }).outputText;
    cachedReactiveCjs.set(resolved, cjs);
  }
  const mod = { exports: {} };
  if (evalCache) evalCache.set(resolved, mod.exports);
  vm.runInNewContext(cjs, {
    module: mod,
    exports: mod.exports,
    structuredClone,
    setTimeout,
    clearTimeout,
    queueMicrotask,
    crypto: require('node:crypto'),
    document: { activeElement: null, querySelector: () => null, querySelectorAll: () => [] },
    __vproContextDisposers: globalThis.__vproContextDisposers,
    ...globals,
    require(rawName) {
      if (rawName === 'svelte/internal/client') return runtime;
      if (rawName === 'svelte') {
        return {
          ...require('svelte'),
          onDestroy: (fn) => {
            if (activeReactiveDestroyCollector) activeReactiveDestroyCollector.push(fn);
          },
          tick: async () => {},
          untrack: runtime.untrack,
        };
      }
      if (rawName === '@wailsio/runtime') return wailsRuntimeStub;
      const canon = canonicalLocalSpecifier(rawName);
      const m = resolveDependency(rawName, dependencies);
      if (m.found) {
        if (canon === './readRequests' && m.value && typeof m.value === 'object') {
          return { ...serverReads, ...m.value };
        }
        return m.value;
      }
      if (canon === './notificationService.svelte') return noopNotificationsStub;
      if (canon === './readRequests') return serverReads;
      if (canon.endsWith('bindings/github.com/boostao/vpro/app')) {
        return new Proxy({}, { get: () => new Proxy({}, { get: () => async () => null }) });
      }
      if (canon.endsWith('bindings/events')) return { VproCloseRequest: 'vpro:close-request' };
      const localTarget = resolveLocalSourceFile(fromDir, rawName);
      if (localTarget && !localTarget.endsWith('.svelte')) {
        if (localTarget.endsWith('.json')) return JSON.parse(readFileSync(localTarget, 'utf8'));
        return localTarget.endsWith('.svelte.ts')
          ? loadReactiveRuneModule(localTarget, dependencies, globals, evalCache)
          : loadTypeScript(localTarget, dependencies, globals, evalCache);
      }
      throw new Error(`Unexpected reactive module dependency ${rawName}`);
    },
  });
  return mod.exports;
}

function presentationHelpers() {
  const paper = loadTypeScript('paperLayout.ts', {
    '../../resources/fs882-xl-layout.json': JSON.parse(
      readFileSync(path.join(TESTS_ROOT, '..', '..', 'resources', 'fs882-xl-layout.json'), 'utf8')
    ),
    '../../resources/fs882-extended-shrub-layout.json': JSON.parse(
      readFileSync(path.join(TESTS_ROOT, '..', '..', 'resources', 'fs882-extended-shrub-layout.json'), 'utf8')
    ),
  });
  return { paper, presentation: loadTypeScript('formPresentation.ts', { './paperLayout': paper }) };
}

function qualityPreferenceHelpers() {
  const quality = loadTypeScript('qualityEditor.ts', { './becEditor': loadTypeScript('becEditor.ts') });
  const cells = loadTypeScript('projectMetadataRestore.ts', { './qualityEditor': quality, './projectMetadataEditor': {} });
  const locations = loadTypeScript('plotLocationReview.ts', { './projectMetadataRestore': cells });
  const earth = loadTypeScript('googleEarthReview.ts', {
    './projectMetadataRestore': cells,
    './qualityEditor': quality,
    './plotLocationReview': locations,
  });
  const shared = loadTypeScript('reportTitlePreferences.ts', { './qualityEditor': quality, './googleEarthReview': earth });
  const lifeform = loadTypeScript('lifeformSummary.ts');
  const transport = loadTypeScript('siviParentTransport.ts', {
    './projectMetadataRestore': cells,
    './siviParentEditor': {},
    './siviParentSession': {},
  });
  const reference = loadTypeScript('qualityMinimumReference.ts', {
    './lifeformSummary': lifeform,
    './projectMetadataRestore': cells,
    './siviParentTransport': transport,
  });
  return {
    reference,
    preferences: loadTypeScript('summaryVegetationQualityPreferences.ts', {
      './googleEarthReview': earth,
      './lifeformSummary': lifeform,
      './qualityEditor': quality,
      './qualityMinimumReference': reference,
      './reportTitlePreferences': shared,
    }),
  };
}

module.exports = {
  wailsRuntimeStub,
  serverReads,
  ssrReactiveSessionStub,
  noopNotificationsStub,
  serverComponent,
  loadTypeScript,
  loadReactiveRuneModule,
  getActiveReactiveDestroyCollector,
  setActiveReactiveDestroyCollector,
  presentationHelpers,
  qualityPreferenceHelpers,
};
