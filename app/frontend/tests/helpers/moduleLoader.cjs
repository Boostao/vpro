const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const vm = require('node:vm');
const { existsSync, mkdirSync, readFileSync, renameSync, writeFileSync } = require('node:fs');
const path = require('node:path');
const {
  TESTS_ROOT,
  srcPath,
  readSrc,
  canonicalLocalSpecifier,
  resolveDependency,
  resolveLocalSourceFile,
} = require('./srcResolver.cjs');

let cachedTs = null;
let cachedSvelteCompiler = null;
let cachedCompilerVersions = null;

function getTs() {
  if (!cachedTs) cachedTs = require('typescript');
  return cachedTs;
}

function getSvelteCompiler() {
  if (!cachedSvelteCompiler) cachedSvelteCompiler = require('svelte/compiler');
  return cachedSvelteCompiler;
}

function getCompilerVersionsKey() {
  if (cachedCompilerVersions !== null) return cachedCompilerVersions;
  const fromEnv = (process.env.VPRO_TEST_COMPILE_CACHE_VERSIONS || '').trim();
  if (fromEnv) {
    cachedCompilerVersions = fromEnv;
    return cachedCompilerVersions;
  }
  const tsVer = require('typescript/package.json').version || '';
  const svelteVer = require('svelte/package.json').version || '';
  cachedCompilerVersions = `${tsVer}|${svelteVer}`;
  return cachedCompilerVersions;
}

if (!globalThis.__vproContextDisposers) {
  globalThis.__vproContextDisposers = new Set();
}

const wailsRuntimeStub = {
  Events: { On: () => () => {} },
  Call: { RuntimeError: class RuntimeError extends Error {} },
  CancelledRejectionError: class CancelledRejectionError extends Error {},
};

let cachedReadRequestsModule = null;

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
    if (!cachedReadRequestsModule) {
      cachedReadRequestsModule = loadTypeScript('shared/readRequests.ts', {
        '@wailsio/runtime': wailsRuntimeStub,
      });
    }
    return cachedReadRequestsModule.formatError(cause);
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

const COMPILE_CACHE_SCHEMA_VERSION = 'v1';
const cachedSsrCompiled = new Map();
const cachedSsrFunctions = new Map();
const cachedTranspiledTs = new Map();
const cachedTsFunctions = new Map();
const cachedResourceJson = new Map();
const cachedReactiveCjs = new Map();
const cachedReactiveFunctions = new Map();
let compileCacheDirReady = false;

function getDiskCompileCacheDir() {
  if (process.env.VPRO_TEST_COMPILE_CACHE === '0') return '';
  const dir = (process.env.VPRO_TEST_COMPILE_CACHE_DIR || '').trim();
  if (!dir) return '';
  if (!compileCacheDirReady) {
    try {
      mkdirSync(dir, { recursive: true });
    } catch {
      return '';
    }
    compileCacheDirReady = true;
  }
  return dir;
}

function hashCompileInput(kind, resolvedFilename, source) {
  return crypto
    .createHash('sha256')
    .update(COMPILE_CACHE_SCHEMA_VERSION)
    .update('\0')
    .update(getCompilerVersionsKey())
    .update('\0')
    .update(kind)
    .update('\0')
    .update(resolvedFilename)
    .update('\0')
    .update(source)
    .digest('hex')
    .slice(0, 32);
}

function readDiskCompileCache(kind, hashKey) {
  const dir = getDiskCompileCacheDir();
  if (!dir) return undefined;
  const cachePath = path.join(dir, `${kind}-${hashKey}.cjs`);
  if (!existsSync(cachePath)) return undefined;
  try {
    return readFileSync(cachePath, 'utf8');
  } catch {
    return undefined;
  }
}

function writeDiskCompileCache(kind, hashKey, code) {
  const dir = getDiskCompileCacheDir();
  if (!dir) return;
  const cachePath = path.join(dir, `${kind}-${hashKey}.cjs`);
  if (existsSync(cachePath)) return;
  const tmpPath = `${cachePath}.${process.pid}.${Math.random().toString(36).slice(2)}.tmp`;
  try {
    writeFileSync(tmpPath, code, 'utf8');
    renameSync(tmpPath, cachePath);
  } catch {
    // Concurrent writer won or cache dir unavailable; safe to ignore.
  }
}

function compileServerSvelteToFn(source, resolvedFilename) {
  const hashKey = hashCompileInput('ssr', resolvedFilename, source);
  let fn = cachedSsrFunctions.get(hashKey);
  if (fn !== undefined) return fn;
  let code = cachedSsrCompiled.get(hashKey);
  if (code === undefined) {
    code = readDiskCompileCache('ssr', hashKey);
    if (code === undefined) {
      const compiled = getSvelteCompiler().compile(source, { filename: resolvedFilename, generate: 'server' });
      assert.equal(compiled.warnings.length, 0);
      const ts = getTs();
      code = ts.transpileModule(compiled.js.code, {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: false },
      }).outputText;
      writeDiskCompileCache('ssr', hashKey, code);
    }
    cachedSsrCompiled.set(hashKey, code);
  }
  fn = new Function('module', 'exports', 'structuredClone', 'require', code);
  cachedSsrFunctions.set(hashKey, fn);
  return fn;
}

function serverComponent(
  source,
  filename,
  dependencies = {},
  _environment = {},
  internalCaches = null
) {
  const resolvedFilename = srcPath(filename);
  const fromDir = path.dirname(resolvedFilename);
  const caches = internalCaches ?? { svelte: new Map(), ts: new Map() };
  const runModule = compileServerSvelteToFn(source, resolvedFilename);
  const module = { exports: {} };
  const localRequire = (rawName) => {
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
        if (caches.svelte.has(localTarget)) {
          return { default: caches.svelte.get(localTarget) };
        }
        const comp = serverComponent(readFileSync(localTarget, 'utf8'), localTarget, dependencies, _environment, caches);
        caches.svelte.set(localTarget, comp);
        return { default: comp };
      }
      return loadTypeScript(localTarget, dependencies, {}, caches.ts);
    }
    throw new Error(`Unexpected renderer dependency ${rawName}`);
  };
  runModule(module, module.exports, structuredClone, localRequire);
  return module.exports.default;
}

const TS_RUNE_STUBS = {
  $state: Object.assign((v) => v, { raw: (v) => v, snapshot: (v) => v }),
  $derived: Object.assign((v) => v, { by: (fn) => fn() }),
  $effect: Object.assign(() => {}, { root: () => () => {} }),
};

function loadTypeScript(filename, dependencies = {}, globals = {}, evalCache = new Map()) {
  const resolvedFilename = srcPath(filename);
  if (evalCache && evalCache.has(resolvedFilename)) return evalCache.get(resolvedFilename);
  const fromDir = path.dirname(resolvedFilename);
  const isRuneModule = resolvedFilename.endsWith('.svelte.ts');
  let jsCode = cachedTranspiledTs.get(resolvedFilename);
  if (jsCode === undefined) {
    const source = readSrc(filename);
    const hashKey = hashCompileInput('ts', resolvedFilename, source);
    jsCode = readDiskCompileCache('ts', hashKey);
    if (jsCode === undefined) {
      const ts = getTs();
      jsCode = ts.transpileModule(source, {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true },
      }).outputText;
      writeDiskCompileCache('ts', hashKey, jsCode);
    }
    cachedTranspiledTs.set(resolvedFilename, jsCode);
  }
  const module = { exports: {} };
  if (evalCache) evalCache.set(resolvedFilename, module.exports);
  const localRequire = (rawName) => {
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
                new Map()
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
  };
  const hasCustomGlobals = globals && Object.keys(globals).length > 0;
  try {
    if (!hasCustomGlobals) {
      const fnCacheKey = isRuneModule ? `rune:${resolvedFilename}` : resolvedFilename;
      let runModule = cachedTsFunctions.get(fnCacheKey);
      if (runModule === undefined) {
        runModule = isRuneModule
          ? new Function(
              '__vproContextDisposers',
              '$state',
              '$derived',
              '$effect',
              'module',
              'exports',
              'structuredClone',
              'require',
              jsCode
            )
          : new Function('__vproContextDisposers', 'module', 'exports', 'structuredClone', 'require', jsCode);
        cachedTsFunctions.set(fnCacheKey, runModule);
      }
      if (isRuneModule) {
        runModule(
          globalThis.__vproContextDisposers,
          TS_RUNE_STUBS.$state,
          TS_RUNE_STUBS.$derived,
          TS_RUNE_STUBS.$effect,
          module,
          module.exports,
          structuredClone,
          localRequire
        );
      } else {
        runModule(globalThis.__vproContextDisposers, module, module.exports, structuredClone, localRequire);
      }
    } else {
      const runeGlobals = isRuneModule ? TS_RUNE_STUBS : {};
      vm.runInNewContext(jsCode, {
        __vproContextDisposers: globalThis.__vproContextDisposers,
        ...runeGlobals,
        ...globals,
        module,
        exports: module.exports,
        structuredClone,
        require: localRequire,
      });
    }
  } catch (err) {
    if (evalCache) evalCache.delete(resolvedFilename);
    throw err;
  }
  if (evalCache) evalCache.set(resolvedFilename, module.exports);
  return module.exports;
}

let activeReactiveDestroyCollector = null;

function getActiveReactiveDestroyCollector() {
  return activeReactiveDestroyCollector;
}

function setActiveReactiveDestroyCollector(collector) {
  activeReactiveDestroyCollector = collector;
}

function loadReactiveRuneModule(filename, dependencies = {}, globals = {}, evalCache = new Map()) {
  const runtime = require('svelte/internal/client');
  const resolved = srcPath(filename);
  if (evalCache && evalCache.has(resolved)) return evalCache.get(resolved);
  const fromDir = path.dirname(resolved);
  let cjs = cachedReactiveCjs.get(resolved);
  if (cjs === undefined) {
    const source = readFileSync(resolved, 'utf8');
    const hashKey = hashCompileInput('rune', resolved, source);
    cjs = readDiskCompileCache('rune', hashKey);
    if (cjs === undefined) {
      const ts = getTs();
      const { compileModule } = getSvelteCompiler();
      const es = ts.transpileModule(source, {
        compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext },
      }).outputText;
      const compiled = compileModule(es, { filename: resolved + '.js', generate: 'client' });
      cjs = ts.transpileModule(compiled.js.code, {
        compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS, esModuleInterop: true },
      }).outputText;
      writeDiskCompileCache('rune', hashKey, cjs);
    }
    cachedReactiveCjs.set(resolved, cjs);
  }
  const mod = { exports: {} };
  if (evalCache) evalCache.set(resolved, mod.exports);
  const localRequire = (rawName) => {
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
  };
  const hasCustomGlobals = globals && Object.keys(globals).length > 0;
  try {
    if (!hasCustomGlobals) {
      let runModule = cachedReactiveFunctions.get(resolved);
      if (runModule === undefined) {
        runModule = new Function(
          'module',
          'exports',
          'structuredClone',
          'setTimeout',
          'clearTimeout',
          'queueMicrotask',
          'crypto',
          'document',
          '__vproContextDisposers',
          'require',
          cjs
        );
        cachedReactiveFunctions.set(resolved, runModule);
      }
      runModule(
        mod,
        mod.exports,
        structuredClone,
        setTimeout,
        clearTimeout,
        queueMicrotask,
        crypto,
        { activeElement: null, querySelector: () => null, querySelectorAll: () => [] },
        globalThis.__vproContextDisposers,
        localRequire
      );
    } else {
      vm.runInNewContext(cjs, {
        module: mod,
        exports: mod.exports,
        structuredClone,
        setTimeout,
        clearTimeout,
        queueMicrotask,
        crypto,
        document: { activeElement: null, querySelector: () => null, querySelectorAll: () => [] },
        __vproContextDisposers: globalThis.__vproContextDisposers,
        ...globals,
        require: localRequire,
      });
    }
  } catch (err) {
    if (evalCache) evalCache.delete(resolved);
    throw err;
  }
  if (evalCache) evalCache.set(resolved, mod.exports);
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
