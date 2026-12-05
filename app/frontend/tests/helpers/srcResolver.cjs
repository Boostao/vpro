const { existsSync, readdirSync, readFileSync } = require('node:fs');
const path = require('node:path');
const { readFixtureText, resolveFixturePath } = require('../fixtureLoader.cjs');

const TESTS_ROOT = path.resolve(__dirname, '..');
const SRC_ROOT = path.resolve(TESTS_ROOT, '..', 'src');
let cachedByBasename = null;

function buildSrcIndex(rootDir = SRC_ROOT) {
  const byBase = new Map();
  function walk(dir) {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) walk(full);
      else if (byBase.has(entry.name)) {
        throw new Error(`Duplicate src basename "${entry.name}": ${byBase.get(entry.name)} vs ${full}`);
      } else {
        byBase.set(entry.name, full);
      }
    }
  }
  walk(rootDir);
  if (rootDir === SRC_ROOT) cachedByBasename = byBase;
  return byBase;
}

function srcPath(name) {
  const raw = String(name);
  if (path.isAbsolute(raw) && existsSync(raw)) return raw;
  const clean = raw.replaceAll('\\', '/').replace(/^\.\//, '');
  if (clean.startsWith('fixtures/')) {
    try {
      return resolveFixturePath(clean.slice('fixtures/'.length)).filePath;
    } catch {}
  }
  const testRelative = path.join(TESTS_ROOT, clean);
  if (clean.startsWith('fixtures/') && existsSync(testRelative)) return testRelative;
  const direct = path.join(SRC_ROOT, clean);
  if (existsSync(direct)) return direct;
  const base = path.posix.basename(clean);
  const index = cachedByBasename ?? buildSrcIndex();
  if (index.has(base) && existsSync(index.get(base))) return index.get(base);
  const refreshed = buildSrcIndex();
  if (refreshed.has(base) && existsSync(refreshed.get(base))) return refreshed.get(base);
  return direct;
}

function readSrc(name) {
  const clean = String(name).replaceAll('\\', '/').replace(/^\.\//, '');
  if (clean.startsWith('fixtures/')) {
    return readFixtureText(clean.slice('fixtures/'.length));
  }
  return readFileSync(srcPath(name), 'utf8');
}

const LOCAL_CSS_IMPORT_RE = /^\s*@import\s+(?:url\()?\s*(['"])(\.[^'"]+)\1\s*\)?\s*;/gm;

function readCssBundle(name, seen = new Set()) {
  const filePath = srcPath(name);
  if (seen.has(filePath)) return '';
  seen.add(filePath);
  const raw = readFileSync(filePath, 'utf8');
  const dir = path.dirname(filePath);
  return raw.replace(LOCAL_CSS_IMPORT_RE, (_match, _quote, spec) =>
    readCssBundle(path.resolve(dir, spec), seen)
  );
}

function listCssBundleFiles(name, seen = new Set()) {
  const filePath = srcPath(name);
  if (seen.has(filePath)) return [];
  seen.add(filePath);
  const files = [filePath];
  const raw = readFileSync(filePath, 'utf8');
  const dir = path.dirname(filePath);
  for (const match of raw.matchAll(LOCAL_CSS_IMPORT_RE)) {
    files.push(...listCssBundleFiles(path.resolve(dir, match[2]), seen));
  }
  return files;
}

function srcFiles() {
  const out = [];
  function walk(dir) {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) walk(full);
      else if (entry.name.endsWith('.svelte') || entry.name.endsWith('.ts')) {
        out.push(path.relative(SRC_ROOT, full).replaceAll('\\', '/'));
      }
    }
  }
  walk(SRC_ROOT);
  return out.sort();
}

function canonicalLocalSpecifier(name) {
  const norm = String(name).replaceAll('\\', '/');
  if ((norm.startsWith('./') || norm.startsWith('../')) && !norm.includes('bindings/') && !norm.includes('resources/')) {
    return './' + path.posix.basename(norm);
  }
  return norm;
}

function resolveDependency(name, dependencies = {}) {
  if (!dependencies || typeof dependencies !== 'object') return { found: false, key: '', value: undefined };
  if (name in dependencies) return { found: true, key: name, value: dependencies[name] };
  const norm = String(name).replaceAll('\\', '/');
  for (const marker of ['bindings/', 'resources/']) {
    const idx = norm.indexOf(marker);
    if (idx !== -1) {
      const suffix = norm.slice(idx);
      for (const key of Object.keys(dependencies)) {
        const kNorm = key.replaceAll('\\', '/');
        const kIdx = kNorm.indexOf(marker);
        if (kIdx !== -1 && kNorm.slice(kIdx) === suffix) {
          return { found: true, key, value: dependencies[key] };
        }
      }
      return { found: false, key: '', value: undefined };
    }
  }
  if (norm.startsWith('./') || norm.startsWith('../')) {
    const base = path.posix.basename(norm);
    const dotBase = './' + base;
    if (dotBase in dependencies) return { found: true, key: dotBase, value: dependencies[dotBase] };
    for (const key of Object.keys(dependencies)) {
      const kNorm = key.replaceAll('\\', '/');
      if (
        (kNorm.startsWith('./') || kNorm.startsWith('../')) &&
        !kNorm.includes('bindings/') &&
        !kNorm.includes('resources/') &&
        path.posix.basename(kNorm) === base
      ) {
        return { found: true, key, value: dependencies[key] };
      }
    }
  }
  return { found: false, key: '', value: undefined };
}

function resolveLocalSourceFile(fromDir, rawSpecifier) {
  const norm = String(rawSpecifier).replaceAll('\\', '/');
  if (!(norm.startsWith('./') || norm.startsWith('../')) || norm.includes('bindings/') || norm.includes('resources/')) {
    return null;
  }
  const candidates = [];
  if (fromDir) {
    const rel = path.resolve(fromDir, norm);
    candidates.push(rel, `${rel}.ts`, `${rel}.svelte.ts`, `${rel}.svelte`);
  }
  const base = path.posix.basename(norm);
  for (const ext of ['', '.ts', '.svelte.ts', '.svelte']) {
    const p = srcPath(base + ext);
    if (existsSync(p)) candidates.push(p);
  }
  for (const candidate of candidates) {
    if (existsSync(candidate)) return candidate;
  }
  return null;
}

module.exports = {
  TESTS_ROOT,
  SRC_ROOT,
  buildSrcIndex,
  srcPath,
  readSrc,
  readCssBundle,
  listCssBundleFiles,
  srcFiles,
  canonicalLocalSpecifier,
  resolveDependency,
  resolveLocalSourceFile,
};
