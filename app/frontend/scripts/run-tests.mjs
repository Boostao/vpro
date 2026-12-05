import { spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const frontendRoot = path.resolve(__dirname, '..');
const testsRoot = path.join(frontendRoot, 'tests');

const BROWSER_CONDITION_SUITES = new Set([
  'HomeWorkspaceHub.test.cjs',
  'siteUnitSummaryWorkbookIntegration.test.cjs',
  'summaryVegetationEnvironmental.test.cjs',
  'summaryVegetationEnvironmentalCanonical.test.cjs',
  'summaryVegetationEnvironmentalLifeformPreview.test.cjs',
  'summaryVegetationEnvironmentalNumeric.test.cjs',
  'summaryVegetationEnvironmentalNumericPreview.test.cjs',
  'summaryVegetationEnvironmentalPanel.test.cjs',
  'summaryVegetationFieldList.test.cjs',
  'summaryVegetationFieldListDesktop.test.cjs',
  'summaryVegetationFieldListPane.test.cjs',
  'summaryVegetationWorkbook.test.cjs',
  'twoPageVegetationSpeciesList.test.cjs',
]);

const VITE_PROD_BUILD_SUITES = new Set([
  'startupPayload.test.cjs',
  'bundleChunkingAndSpatialSinglePass.test.cjs',
]);

const SHARD_WORKER_SCRIPT = `
const crypto = require('node:crypto');
const fs = require('node:fs');
const Module = require('node:module');
const path = require('node:path');
const { run } = require('node:test');
const { tap } = require('node:test/reporters');

const cacheDir = process.env.VPRO_TEST_COMPILE_CACHE === '0' ? '' : (process.env.VPRO_TEST_COMPILE_CACHE_DIR || '').trim();
const versionsKey = (process.env.VPRO_TEST_COMPILE_CACHE_VERSIONS || '').trim();
const memCompileCache = new Map();
const memTranspileCache = new Map();

function hashParts(parts) {
  const h = crypto.createHash('sha256').update('v2').update('\\0').update(versionsKey);
  for (const part of parts) h.update('\\0').update(part);
  return h.digest('hex').slice(0, 32);
}

function readDiskJson(prefix, key) {
  if (!cacheDir) return undefined;
  const p = path.join(cacheDir, prefix + '-' + key + '.json');
  if (!fs.existsSync(p)) return undefined;
  try {
    return JSON.parse(fs.readFileSync(p, 'utf8'));
  } catch {
    return undefined;
  }
}

function writeDiskJson(prefix, key, value) {
  if (!cacheDir) return;
  const p = path.join(cacheDir, prefix + '-' + key + '.json');
  if (fs.existsSync(p)) return;
  const tmp = p + '.' + process.pid + '.' + Math.random().toString(36).slice(2) + '.tmp';
  try {
    fs.writeFileSync(tmp, JSON.stringify(value), 'utf8');
    fs.renameSync(tmp, p);
  } catch {}
}

function safeJsonOptions(opts) {
  if (opts === undefined) return '';
  if (opts === null || typeof opts !== 'object') return String(opts);
  for (const val of Object.values(opts)) {
    if (typeof val === 'function') return null;
  }
  try {
    return JSON.stringify(opts);
  } catch {
    return null;
  }
}

let sveltePatched = false;
let cachedTsProxy = null;
const origLoad = Module._load;
Module._load = function patchedLoad(request, parent, isMain) {
  const loaded = origLoad.apply(this, arguments);
  if (request === 'svelte/compiler' && !sveltePatched && loaded && typeof loaded.compile === 'function') {
    sveltePatched = true;
    const origCompile = loaded.compile;
    const origCompileModule = loaded.compileModule;
    const wrapCompile = (kind, fn) => function cachedSvelteCompile(source, options) {
      const optsKey = safeJsonOptions(options);
      if (optsKey === null || typeof source !== 'string') {
        return fn.apply(this, arguments);
      }
      const key = hashParts([kind, optsKey, source]);
      let entry = memCompileCache.get(key);
      if (!entry) {
        entry = readDiskJson(kind, key);
        if (!entry) {
          const raw = fn.apply(this, arguments);
          entry = {
            js: raw.js ? { code: raw.js.code } : null,
            css: raw.css ? { code: raw.css.code } : null,
            warnings: Array.isArray(raw.warnings)
              ? raw.warnings.map((w) => ({
                  code: w.code,
                  message: w.message,
                  filename: w.filename,
                  start: w.start,
                  end: w.end,
                }))
              : [],
            metadata: raw.metadata ?? {},
          };
          writeDiskJson(kind, key, entry);
        }
        memCompileCache.set(key, entry);
      }
      return {
        js: entry.js ? { code: entry.js.code, map: null } : null,
        css: entry.css ? { code: entry.css.code, map: null } : null,
        warnings: entry.warnings.map((w) => ({ ...w })),
        metadata: entry.metadata,
      };
    };
    loaded.compile = wrapCompile('sc', origCompile);
    if (typeof origCompileModule === 'function') {
      loaded.compileModule = wrapCompile('sm', origCompileModule);
    }
    return loaded;
  }
  if (request === 'typescript' && loaded && typeof loaded.transpileModule === 'function') {
    if (!cachedTsProxy) {
      const origTranspile = loaded.transpileModule.bind(loaded);
      const cachedTranspile = function cachedTsTranspile(input, options) {
        const optsKey = safeJsonOptions(options);
        if (optsKey === null || typeof input !== 'string') {
          return origTranspile(input, options);
        }
        const key = hashParts(['tsm', optsKey, input]);
        let entry = memTranspileCache.get(key);
        if (!entry) {
          entry = readDiskJson('tsm', key);
          if (!entry) {
            const raw = origTranspile(input, options);
            entry = { outputText: raw.outputText, diagnostics: raw.diagnostics ?? [] };
            writeDiskJson('tsm', key, entry);
          }
          memTranspileCache.set(key, entry);
        }
        return { outputText: entry.outputText, diagnostics: [...entry.diagnostics] };
      };
      cachedTsProxy = new Proxy(loaded, {
        get(target, prop, receiver) {
          if (prop === 'transpileModule') return cachedTranspile;
          return Reflect.get(target, prop, receiver);
        },
      });
    }
    return cachedTsProxy;
  }
  return loaded;
};

const files = JSON.parse(process.argv[1]);
const stream = run({ files, isolation: 'none', concurrency: 1 });
let failed = false;
stream.on('test:fail', () => { failed = true; });
stream.on('error', (err) => { console.error(err); process.exitCode = 1; });
stream.on('end', () => { if (failed) process.exitCode = 1; });
stream.compose(tap).pipe(process.stdout);
`.trim();

function discoverTestFiles(dir) {
  const found = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      found.push(...discoverTestFiles(full));
    } else if (entry.name.endsWith('.test.cjs')) {
      found.push(path.relative(frontendRoot, full).replaceAll('\\', '/'));
    }
  }
  return found.sort();
}

async function buildSharedViteProdManifest(manifestPath) {
  const { build } = await import('vite');
  const result = await build({
    root: frontendRoot,
    configFile: path.join(frontendRoot, 'vite.config.ts'),
    mode: 'production',
    logLevel: 'warn',
    build: { write: false, emptyOutDir: false, sourcemap: false },
  });
  if (Array.isArray(result) || !Array.isArray(result.output)) {
    throw new Error('Unexpected Vite production build output shape');
  }
  const chunks = result.output
    .filter(item => item.type === 'chunk')
    .map(chunk => ({
      fileName: chunk.fileName,
      isEntry: Boolean(chunk.isEntry),
      imports: [...chunk.imports],
      byteLength: Buffer.byteLength(chunk.code, 'utf8'),
      moduleIds: Object.keys(chunk.modules),
    }));
  writeFileSync(manifestPath, JSON.stringify({ chunks }), 'utf8');
}

function partitionBalancedShards(relSuites, shardCount) {
  const count = Math.max(1, Math.min(shardCount, relSuites.length));
  const weighted = relSuites
    .map(rel => {
      const abs = path.resolve(frontendRoot, rel);
      let weight = 1000;
      try {
        weight = Math.max(1000, statSync(abs).size);
      } catch {}
      return { abs, weight };
    })
    .sort((a, b) => b.weight - a.weight);

  const shards = Array.from({ length: count }, () => ({ files: [], total: 0 }));
  for (const item of weighted) {
    let minIdx = 0;
    for (let i = 1; i < shards.length; i += 1) {
      if (shards[i].total < shards[minIdx].total) minIdx = i;
    }
    shards[minIdx].files.push(item.abs);
    shards[minIdx].total += item.weight;
  }
  return shards.map(s => s.files).filter(f => f.length > 0);
}

function runBatch(label, nodeArgs, childEnv) {
  if (nodeArgs.length === 0) {
    return Promise.resolve({ label, code: 0, stdout: '', stderr: '' });
  }
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, nodeArgs, {
      cwd: frontendRoot,
      env: childEnv,
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    let stdout = '';
    let stderr = '';
    child.stdout.on('data', chunk => { stdout += chunk.toString('utf8'); });
    child.stderr.on('data', chunk => { stderr += chunk.toString('utf8'); });
    child.on('error', reject);
    child.on('close', code => resolve({ label, code: code ?? 1, stdout, stderr }));
  });
}

async function runShardedBatch(label, suites, shardCount, extraNodeFlags, childEnv) {
  if (suites.length === 0) {
    return [];
  }
  if (process.env.VPRO_TEST_ISOLATION === 'process') {
    const res = await runBatch(
      label,
      [...extraNodeFlags, '--test-reporter=tap', `--test-concurrency=${shardCount}`, '--test', ...suites],
      childEnv
    );
    return [res];
  }
  const shards = partitionBalancedShards(suites, shardCount);
  return Promise.all(
    shards.map((shardFiles, idx) =>
      runBatch(
        shards.length > 1 ? `${label}#${idx + 1}` : label,
        [...extraNodeFlags, '-e', SHARD_WORKER_SCRIPT, '--', JSON.stringify(shardFiles)],
        childEnv
      )
    )
  );
}

function parseTapCounts(output) {
  const get = key => {
    const matches = [...output.matchAll(new RegExp(`^# ${key} (\\d+)\\s*$`, 'gm'))];
    return matches.length > 0 ? Number(matches[matches.length - 1][1]) : 0;
  };
  return {
    tests: get('tests'),
    pass: get('pass'),
    fail: get('fail'),
  };
}

function extractTapFailureLines(output) {
  const lines = output.split('\n');
  const collected = [];
  let yamlEndPattern = null;

  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i];
    if (yamlEndPattern) {
      collected.push(line);
      if (yamlEndPattern.test(line)) {
        yamlEndPattern = null;
      }
      continue;
    }

    if (/^\s*not ok\b/.test(line)) {
      collected.push(line);
      const next = lines[i + 1];
      const yamlStart = next?.match(/^(\s+)---\s*$/);
      if (yamlStart) {
        yamlEndPattern = new RegExp(`^${yamlStart[1]}\\.\\.\\.\\s*$`);
      }
      continue;
    }

    if (/^#\s+[A-Za-z0-9_$]*Error\b[:\s]|^#\s{2,}at\s+\S+|^\s*(?:[A-Za-z0-9_$]*Error:|AssertionError\b)/.test(line)) {
      collected.push(line);
    }
  }

  return collected;
}

const verbose = process.argv.includes('--verbose');
const filters = process.argv.slice(2).filter(arg => Boolean(arg) && arg !== '--verbose');
const allDiscovered = discoverTestFiles(testsRoot);

const runnable = allDiscovered.filter(rel => {
  if (filters.length === 0) return true;
  const lower = rel.toLowerCase();
  return filters.some(pattern => lower.includes(pattern.toLowerCase()));
});

if (runnable.length === 0) {
  console.error(`No frontend test suites matched filter: ${filters.join(', ')}`);
  process.exit(1);
}

const browserSuites = [];
const standardSuites = [];
const seen = new Set();

for (const rel of runnable) {
  if (seen.has(rel)) {
    console.error(`Duplicate test suite detected: ${rel}`);
    process.exit(1);
  }
  seen.add(rel);
  if (BROWSER_CONDITION_SUITES.has(path.posix.basename(rel))) {
    browserSuites.push(rel);
  } else {
    standardSuites.push(rel);
  }
}

const startedAt = Date.now();
const detectedCpus = typeof os.availableParallelism === 'function' ? os.availableParallelism() : os.cpus().length;
const requestedWorkers = Number.parseInt(process.env.VPRO_TEST_WORKERS || '', 10);
const workerCount = Math.max(1, Number.isFinite(requestedWorkers) && requestedWorkers > 0 ? requestedWorkers : detectedCpus);

// Keep low-core CI runners (e.g., 4 vCPUs) 100% saturated without over-sharding on high-core boxes.
const brwShardCount = Math.max(1, Math.min(workerCount, browserSuites.length || 1, 4));
const stdShardCount = Math.max(1, Math.min(workerCount, standardSuites.length || 1, 16));

const viteBuildMatches = standardSuites.filter(rel => VITE_PROD_BUILD_SUITES.has(path.posix.basename(rel)));
const shareViteProdBuild = viteBuildMatches.length >= 2 && !process.env.VPRO_SHARED_VITE_BUILD_MANIFEST;

const runTmpDir = mkdtempSync(path.join(os.tmpdir(), 'vpro-fe-test-'));
let allResults = [];

try {
  const childEnv = { ...process.env };
  if (childEnv.VPRO_TEST_COMPILE_CACHE !== '0' && !childEnv.VPRO_TEST_COMPILE_CACHE_DIR) {
    const compileCacheDir = path.join(runTmpDir, 'compile-cache');
    mkdirSync(compileCacheDir, { recursive: true });
    childEnv.VPRO_TEST_COMPILE_CACHE_DIR = compileCacheDir;
  }
  if (!childEnv.VPRO_TEST_COMPILE_CACHE_VERSIONS) {
    try {
      const tsPkg = JSON.parse(readFileSync(path.join(frontendRoot, 'node_modules/typescript/package.json'), 'utf8'));
      const sveltePkg = JSON.parse(readFileSync(path.join(frontendRoot, 'node_modules/svelte/package.json'), 'utf8'));
      childEnv.VPRO_TEST_COMPILE_CACHE_VERSIONS = `${tsPkg.version || ''}|${sveltePkg.version || ''}`;
    } catch {
      // Fall back to worker-local package version lookup.
    }
  }
  if (!childEnv.NODE_COMPILE_CACHE) {
    const v8CacheDir = path.join(runTmpDir, 'v8-compile-cache');
    mkdirSync(v8CacheDir, { recursive: true });
    childEnv.NODE_COMPILE_CACHE = v8CacheDir;
  }

  const sharedViteManifestPath = shareViteProdBuild ? path.join(runTmpDir, 'vite-prod-manifest.json') : '';
  if (sharedViteManifestPath) {
    childEnv.VPRO_SHARED_VITE_BUILD_MANIFEST = sharedViteManifestPath;
  }

  // Run browser-condition suites cleanly without competing with standard suites so
  // low-core CI runners (e.g., 4 vCPUs) keep 100% of vCPUs saturated without contention.
  // Overlap the single shared Vite production build with the regular standard suites
  // and immediately run the two Vite build-assertion suites once the manifest lands.
  const viteBuildAndSuitesPromise = sharedViteManifestPath
    ? buildSharedViteProdManifest(sharedViteManifestPath).then(() =>
        runShardedBatch('standard-vite', viteBuildMatches, Math.min(workerCount, viteBuildMatches.length), [], childEnv)
      )
    : null;
  // Attach an immediate rejection observer so an early Vite build error while browserSuites
  // are awaiting never triggers UnhandledPromiseRejection before `finally` removes runTmpDir.
  viteBuildAndSuitesPromise?.catch(() => {});

  if (browserSuites.length > 0) {
    const brwRes = await runShardedBatch('browser', browserSuites, brwShardCount, ['--conditions=browser'], childEnv);
    allResults.push(...brwRes);
  }

  const regularStandard = viteBuildAndSuitesPromise
    ? standardSuites.filter(rel => !VITE_PROD_BUILD_SUITES.has(path.posix.basename(rel)))
    : standardSuites;

  const [stdOutcome, viteOutcome] = await Promise.allSettled([
    regularStandard.length > 0
      ? runShardedBatch('standard', regularStandard, stdShardCount, [], childEnv)
      : Promise.resolve([]),
    viteBuildAndSuitesPromise ?? Promise.resolve([]),
  ]);
  if (stdOutcome.status === 'rejected') throw stdOutcome.reason;
  if (viteOutcome.status === 'rejected') throw viteOutcome.reason;
  allResults.push(...stdOutcome.value, ...viteOutcome.value);
} finally {
  rmSync(runTmpDir, { recursive: true, force: true });
}

let totalTests = 0;
let totalPass = 0;
let totalFail = 0;
let anyNonZero = false;

for (const res of allResults) {
  const counts = parseTapCounts(res.stdout + '\n' + res.stderr);
  totalTests += counts.tests;
  totalPass += counts.pass;
  totalFail += counts.fail;
  if (res.code !== 0 || counts.tests === 0) anyNonZero = true;

  if (verbose) {
    const combined = (res.stdout + (res.stderr ? '\n' + res.stderr : '')).trimEnd();
    if (combined) {
      console.error(`[run-tests:${res.label}]`);
      console.error(combined);
    }
  } else {
    if (res.code !== 0 || counts.fail > 0 || counts.tests === 0) {
      const failedLines = extractTapFailureLines(res.stdout);
      if (failedLines.length > 0) {
        console.error(`[run-tests:${res.label}]`);
        console.error(failedLines.join('\n'));
      } else if (!res.stderr.trim() && res.stdout.trim()) {
        console.error(`[run-tests:${res.label}]`);
        console.error(res.stdout.trimEnd());
      }
    }
    if (res.stderr) {
      process.stderr.write(res.stderr);
    }
  }
}

const elapsedSec = ((Date.now() - startedAt) / 1000).toFixed(2);

console.log(
  `[run-tests] Executed ${seen.size} suite files strictly once ` +
  `(standard: ${standardSuites.length}, browser: ${browserSuites.length}) — ` +
  `subtests: ${totalPass}/${totalTests} passed, ${totalFail} failed in ${elapsedSec}s`
);

if (anyNonZero || totalFail > 0) {
  process.exitCode = 1;
}
