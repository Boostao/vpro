const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { test } = require('node:test');
const { LineLayer, ScatterplotLayer } = require('@deck.gl/layers');
const { assembleGLSLShaderPair, WGSLShaderAssembler } = require('@luma.gl/shadertools');
const { loadTypeScript } = require('./svelteTestHelpers.cjs');

const FE_ROOT = path.resolve(__dirname, '..');
const wb = loadTypeScript('geospatialWorkbench.ts');

function normalizeSemver(raw) {
  return String(raw || '').trim().replace(/^[\^~=v]+/, '');
}

function collectLockFamilyVersions(lockPackages, scopePrefix) {
  const needle = `node_modules/${scopePrefix}`;
  const found = {};
  for (const [pkgKey, entry] of Object.entries(lockPackages || {})) {
    if (!entry || typeof entry !== 'object') continue;
    const idx = pkgKey.lastIndexOf(needle);
    if (idx === -1) continue;
    const tail = pkgKey.slice(idx + 'node_modules/'.length);
    if (tail.split('/').length !== 2) continue;
    if (typeof entry.version === 'string' && entry.version.trim()) {
      found[pkgKey] = entry.version.trim();
    }
  }
  return found;
}

function buildWorkbenchLayersForShaderAudit() {
  const pts = [
    {
      plotNumber: '00337',
      lon: -123.1207,
      lat: 49.2827,
      gisBgc: 'CWHxm1',
      fieldBgc: 'CWHxm1',
      divergenceFlagged: false,
      bgcMismatch: false,
    },
  ];
  const discrepancySegments = [
    {
      plotNumber: '00337',
      sourcePosition: [-123.1207, 49.2827],
      targetPosition: [-123.1215, 49.2831],
      flagged: true,
    },
  ];
  const layers = wb.makeWorkbenchDeckLayers(
    LineLayer,
    ScatterplotLayer,
    pts,
    new Set(),
    '00337',
    true,
    discrepancySegments,
    null,
    () => {}
  );
  const layerList = Array.from(layers);
  assert.deepEqual(
    layerList.map((layer) => layer.id),
    ['vpro-utm-dd-vectors', 'vpro-utm-derived-pins', 'vpro-plot-pins']
  );
  return layerList;
}

test('deck.gl and luma.gl packages are patch-locked across package.json, package-lock.json, and node_modules', () => {
  const pkg = JSON.parse(fs.readFileSync(path.join(FE_ROOT, 'package.json'), 'utf8'));
  const lock = JSON.parse(fs.readFileSync(path.join(FE_ROOT, 'package-lock.json'), 'utf8'));
  const deps = { ...(pkg.dependencies || {}), ...(pkg.devDependencies || {}) };

  const requiredDeck = ['@deck.gl/core', '@deck.gl/layers', '@deck.gl/mapbox'];
  for (const name of requiredDeck) {
    assert.ok(deps[name], `app/frontend/package.json must declare ${name} directly to keep peer versions in lockstep`);
  }

  const declaredDeckVersions = new Set(requiredDeck.map((name) => normalizeSemver(deps[name])));
  assert.equal(
    declaredDeckVersions.size,
    1,
    `Declared @deck.gl/* versions in package.json must match exactly: ${JSON.stringify(
      Object.fromEntries(requiredDeck.map((name) => [name, deps[name]]))
    )}`
  );

  const lockDeck = collectLockFamilyVersions(lock.packages, '@deck.gl/');
  for (const name of requiredDeck) {
    assert.ok(lockDeck[`node_modules/${name}`], `package-lock.json missing node_modules/${name}`);
  }
  const resolvedDeckVersions = new Set(Object.values(lockDeck));
  assert.equal(
    resolvedDeckVersions.size,
    1,
    `Resolved @deck.gl/* versions in package-lock.json must match exactly: ${JSON.stringify(lockDeck)}`
  );

  const lockLuma = collectLockFamilyVersions(lock.packages, '@luma.gl/');
  assert.ok(Object.keys(lockLuma).length >= 2, 'Expected resolved @luma.gl/* entries in package-lock.json');
  const resolvedLumaVersions = new Set(Object.values(lockLuma));
  assert.equal(
    resolvedLumaVersions.size,
    1,
    `Resolved @luma.gl/* versions in package-lock.json must match exactly: ${JSON.stringify(lockLuma)}`
  );

  const [expectedDeckVersion] = [...resolvedDeckVersions];
  for (const name of requiredDeck) {
    const installedPkg = JSON.parse(
      fs.readFileSync(path.join(FE_ROOT, 'node_modules', ...name.split('/'), 'package.json'), 'utf8')
    );
    assert.equal(
      installedPkg.version,
      expectedDeckVersion,
      `Installed node_modules/${name} (${installedPkg.version}) must match package-lock.json (${expectedDeckVersion})`
    );
  }
});

test('all Map workbench deck.gl layers assemble WebGL2 GLSL ES 3.00 shaders with all project_* definitions (Intel/ANGLE defines)', () => {
  const intelWebGL2Platform = {
    gpu: 'intel',
    gpuType: 'integrated',
    gpuBackend: 'opengl',
    shaderLanguage: 'glsl',
    shaderLanguageVersion: 300,
    features: new Set(),
  };

  for (const layer of buildWorkbenchLayersForShaderAudit()) {
    layer.context = { device: { type: 'webgl' }, defaultShaderModules: [] };
    const shaders = layer.getShaders();
    const assembled = assembleGLSLShaderPair({
      platformInfo: intelWebGL2Platform,
      vs: shaders.vs,
      fs: shaders.fs,
      modules: shaders.modules,
    });

    assert.match(assembled.vs, /^#version 300 es\b/, `${layer.id} vertex shader must target GLSL ES 3.00`);
    assert.match(assembled.vs, /#define INTEL_GPU\b/, `${layer.id} vertex shader should exercise Intel GPU workaround defines`);

    const calledProjectFns = [...new Set([...shaders.vs.matchAll(/\b(project_[A-Za-z0-9_]+)\s*\(/g)].map((m) => m[1]))];
    assert.ok(calledProjectFns.length > 0, `${layer.id} vertex shader should invoke deck.gl project_* helpers`);

    const missingDefs = calledProjectFns.filter(
      (fn) => !new RegExp(`\\b(?:void|bool|int|uint|float|vec[234]|mat[234])\\s+${fn}\\s*\\(`).test(assembled.vs)
    );
    assert.deepEqual(
      missingDefs,
      [],
      `${layer.id} GLSL vertex shader calls undefined @deck.gl/core project_* functions: ${missingDefs.join(', ')}`
    );

    if (layer instanceof ScatterplotLayer) {
      assert.match(
        assembled.vs,
        /\bvec4\s+project_globe_billboard_clipspace\s*\(\s*vec4\b[^,]+,\s*vec3\b/,
        `${layer.id} must receive project_globe_billboard_clipspace(vec4, vec3) from @deck.gl/core`
      );
      assert.match(
        assembled.vs,
        /\bbool\s+project_globe_is_occluded\s*\(\s*vec3\b/,
        `${layer.id} must receive project_globe_is_occluded(vec3) from @deck.gl/core`
      );
    }
  }
});

test('all Map workbench deck.gl layers assemble WebGPU WGSL shaders with all project_* definitions', () => {
  const wgslPlatform = {
    gpu: 'intel',
    gpuType: 'integrated',
    gpuBackend: 'd3d12',
    shaderLanguage: 'wgsl',
    shaderLanguageVersion: 100,
    features: new Set(),
  };
  const assembler = new WGSLShaderAssembler();

  for (const layer of buildWorkbenchLayersForShaderAudit()) {
    layer.context = { device: { type: 'webgpu' }, defaultShaderModules: [] };
    const shaders = layer.getShaders();
    assert.equal(typeof shaders.source, 'string', `${layer.id} must provide WGSL source`);
    const assembled = assembler.assembleWGSLShader({
      platformInfo: wgslPlatform,
      source: shaders.source,
      modules: shaders.modules,
    });

    const calledProjectFns = [
      ...new Set([...shaders.source.matchAll(/\b(project_[A-Za-z0-9_]+)\s*\(/g)].map((m) => m[1])),
    ];
    assert.ok(calledProjectFns.length > 0, `${layer.id} WGSL shader should invoke deck.gl project_* helpers`);

    const missingDefs = calledProjectFns.filter(
      (fn) => !new RegExp(`\\bfn\\s+${fn}\\s*\\(`).test(assembled.source)
    );
    assert.deepEqual(
      missingDefs,
      [],
      `${layer.id} WGSL shader calls undefined @deck.gl/core project_* functions: ${missingDefs.join(', ')}`
    );

    if (layer instanceof ScatterplotLayer) {
      assert.match(assembled.source, /\bfn\s+project_globe_billboard_clipspace\s*\(/);
      assert.match(assembled.source, /\bfn\s+project_globe_is_occluded\s*\(/);
    }
  }
});
