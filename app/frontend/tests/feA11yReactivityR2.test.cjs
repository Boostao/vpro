const assert = require('node:assert/strict');
const { test } = require('node:test');
const ts = require('typescript');
const vm = require('node:vm');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const { loadTypeScript, readSrc, serverComponent } = require('./svelteTestHelpers.cjs');

test('P1 #10: ClassificationPlotInspectorPane allows clearing becZone without snapping back', async () => {
  const client = await import('svelte/internal/client');
  const source = readSrc('classification/ClassificationPlotInspectorPane.svelte');
  assert.deepEqual(
    compile(source, { filename: 'ClassificationPlotInspectorPane.svelte', generate: 'client' }).warnings,
    []
  );

  let script = source.match(/<script lang="ts">([\s\S]*?)<\/script>/)[1];
  script = script.replace('onStatus: (msg: string) => void;', 'onStatus: (msg: string) => void; inspect?: (api: any) => void;');
  script = script.replace('onStatus,', 'onStatus, inspect,');
  script += `\n$effect(() => inspect?.({
    getBecZone: () => becZone,
    setBecZone(next: string) { becZone = next; },
  }));`;

  const compiled = compile(`<script lang="ts">${script}</script>`, {
    filename: 'ClassificationPlotInspectorPane.svelte',
    generate: 'client',
  });
  assert.deepEqual(compiled.warnings, []);

  const mod = { exports: {} };
  const cjs = ts.transpileModule(compiled.js.code, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true },
  }).outputText;

  vm.runInNewContext(cjs, {
    module: mod,
    exports: mod.exports,
    structuredClone,
    queueMicrotask,
    require(specifier) {
      if (specifier === 'svelte/internal/client') return client;
      if (specifier === 'svelte/internal/init-operations' || specifier === 'svelte/internal/disclose-version') {
        return {};
      }
      if (specifier === 'svelte') {
        return { onMount: () => {}, onDestroy: () => {}, untrack: client.untrack };
      }
      if (specifier === '../shared/readRequests') {
        return {
          ReadRequests: class {
            track(p) { return p; }
            cancelAll() {}
          },
          formatError: (e) => String(e),
        };
      }
      if (specifier === '../web/runtimeMode') return { IS_WEB_READONLY: false };
      if (specifier === './ClassificationUserSUPanel.svelte') return { default: () => {} };
      if (specifier === './classificationExplorer') return { isValidBECUnitMask: () => true };
      throw new Error(`Unexpected import ${specifier}`);
    },
  });

  const plotProp = client.state({ plotNumber: '00337', zone: 'CWH', subZone: 'vm1', topSpecies: [] });
  let api;
  const dispose = client.effect_root(() => {
    mod.exports.default(null, {
      effectiveContextId: '',
      project: 'Sample',
      port: { searchBECUnitPicker: async () => [] },
      get inspectedPlot() {
        return client.get(plotProp);
      },
      selectedPlots: [],
      mutating: false,
      onAssignPlots() {},
      onMutatingChange() {},
      onError() {},
      onStatus() {},
      inspect(next) {
        api = next;
      },
    });
  });

  try {
    client.flush();
    assert.equal(api.getBecZone(), 'CWH', 'Initial zone should populate from inspectedPlot.zone');

    // Clearing the zone filter input must NOT snap back to CWH
    api.setBecZone('');
    client.flush();
    assert.equal(api.getBecZone(), '', 'Clearing becZone must remain empty and not snap back');

    // Selecting a new plot while input is empty defaults to the new plot zone
    client.set(plotProp, { plotNumber: '00338', zone: 'IDF', subZone: 'dk3', topSpecies: [] });
    client.flush();
    assert.equal(api.getBecZone(), 'IDF', 'Switching plots when becZone is empty should seed the new plot zone');

    // Explicit user filter is preserved when switching plots
    api.setBecZone('SBS');
    client.flush();
    client.set(plotProp, { plotNumber: '00339', zone: 'ESSF', subZone: 'wc2', topSpecies: [] });
    client.flush();
    assert.equal(api.getBecZone(), 'SBS', 'Switching plots must not overwrite a non-empty user filter');
  } finally {
    dispose();
  }
});

test('P1 #11: SynthesisEdatopicTab and SynthesisSimilarityTab render keyboard-accessible cell buttons with descriptive aria-labels', () => {
  const edaSrc = readSrc('diagnostics/SynthesisEdatopicTab.svelte');
  const simSrc = readSrc('diagnostics/SynthesisSimilarityTab.svelte');
  assert.deepEqual(compile(edaSrc, { filename: 'SynthesisEdatopicTab.svelte', generate: 'client' }).warnings, []);
  assert.deepEqual(compile(simSrc, { filename: 'SynthesisSimilarityTab.svelte', generate: 'client' }).warnings, []);
  assert.doesNotMatch(edaSrc, /<td[^>]*onclick=/, 'SynthesisEdatopicTab must not bind onclick directly on <td>');
  assert.doesNotMatch(simSrc, /<td[^>]*onclick=/, 'SynthesisSimilarityTab must not bind onclick directly on <td>');

  const synMod = loadTypeScript('diagnostics/classificationSynthesis.ts');
  const EdaComp = serverComponent(edaSrc, 'diagnostics/SynthesisEdatopicTab.svelte', {
    './classificationSynthesis': synMod,
  });
  const edaCell = { smr: '4', snr: 'C', plotCount: 3, prominence: 60.0, plotNumbers: ['001', '002', '003'] };
  const emptyCell = { smr: '4', snr: 'A', plotCount: 0, prominence: 0, plotNumbers: [] };
  const edaHtml = render(EdaComp, {
    props: {
      snapshot: {
        overallEdatopicGrid: { label: 'All', plottedEdatopicCount: 3, missingEdatopicCount: 0, totalPlots: 3 },
        unitEdatopicGrids: [],
      },
      selectedEdatopicScope: '__OVERALL__',
      inspectedEdatopicCell: edaCell,
      activeEdatopicGrid: { label: 'All', plottedEdatopicCount: 3, missingEdatopicCount: 0, totalPlots: 3 },
      edatopicRows: [[emptyCell, edaCell]],
      dragOverUnit: null,
      onSelectScope() {},
      onSelectCell() {},
      onUnitDragOver() {},
      onUnitDrop() {},
    },
  }).body;
  assert.match(edaHtml, /<button[^>]*type="button"[^>]*class="eda-cell-btn\b[^"]*"[^>]*aria-pressed="true"[^>]*aria-label="rSMR 4 \(Mesic\), rSNR C \(Medium\): 3 plots \(60\.0% prominence\)"/);
  assert.match(edaHtml, /<button[^>]*type="button"[^>]*class="eda-cell-btn\b[^"]*"[^>]*aria-pressed="false"[^>]*aria-label="rSMR 4 \(Mesic\), rSNR A \(Very Poor\): 0 plots \(0\.0% prominence\)"/);

  const SimComp = serverComponent(simSrc, 'diagnostics/SynthesisSimilarityTab.svelte');
  const simHtml = render(SimComp, {
    props: {
      snapshot: {
        units: [{ siteUnit: '01' }, { siteUnit: '02' }],
        similarityMatrix: [
          {
            unit: '01',
            cells: [
              { unit: '01', similarityPct: 100, becSimMeanPct: 100 },
              { unit: '02', similarityPct: 74.5, becSimMeanPct: 68.2 },
            ],
          },
          {
            unit: '02',
            cells: [
              { unit: '01', similarityPct: 74.5, becSimMeanPct: 68.2 },
              { unit: '02', similarityPct: 100, becSimMeanPct: 100 },
            ],
          },
        ],
      },
      similarityMetric: 'sorensen',
      selectedPairUnits: ['01', '02'],
      activePairComparison: null,
      onMetricChange() {},
      onSelectPair() {},
    },
  }).body;
  const simButtons = simHtml.match(/class="sim-cell-btn\b/g) ?? [];
  assert.equal(simButtons.length, 2, 'Only off-diagonal similarity cells should render interactive buttons');
  assert.match(simHtml, /aria-label="Compare 01 and 02: 74\.5% Sorensen similarity"/);
  assert.match(simHtml, /aria-pressed="true"/);
});

test('P2 #4: FS882StratumSummary, RSidecarEdatopicTab, and ModalDialogTrap a11y & listener dedup contracts', () => {
  // 1. FS882StratumSummary delete button aria-label + aria-hidden icon
  const stratumSrc = readSrc('entry/FS882StratumSummary.svelte');
  assert.deepEqual(compile(stratumSrc, { filename: 'FS882StratumSummary.svelte', generate: 'client' }).warnings, []);
  assert.match(stratumSrc, /aria-label="Delete entry"/);
  assert.match(stratumSrc, /<Trash2[^>]*aria-hidden="true"/);

  // 2. RSidecarEdatopicTab coordinate aria-labels on Relative (rSMR) and Actual (aSMR) cells
  const rEdaSrc = readSrc('rsidecar/RSidecarEdatopicTab.svelte');
  assert.deepEqual(compile(rEdaSrc, { filename: 'RSidecarEdatopicTab.svelte', generate: 'client' }).warnings, []);
  const REdaComp = serverComponent(rEdaSrc, 'rsidecar/RSidecarEdatopicTab.svelte');
  const rEdaHtml = render(REdaComp, {
    props: {
      climateResult: { coordinatizedPlots: 5, unitSummaries: [] },
      activeEdatopicView: {
        label: 'Overall',
        plotCount: 5,
        meanShift: -0.5,
        meanCmd: 210,
        relativeGrid: {
          modalCell: '4C',
          moistureAxis: ['4'],
          nutrientAxis: ['C'],
          cells: [{ moisture: '4', nutrient: 'C', count: 5, frequency: 100, plotNumbers: ['001'] }],
        },
        actualGrid: {
          modalCell: '3C',
          moistureAxis: ['3'],
          nutrientAxis: ['C'],
          cells: [{ moisture: '3', nutrient: 'C', count: 1, frequency: 20, plotNumbers: ['001'] }],
        },
      },
    },
  }).body;
  assert.match(rEdaHtml, /aria-label="Relative rSMR 4, rSNR C: 5 plots \(100%\)"/);
  assert.match(rEdaHtml, /aria-label="Actual aSMR 3, rSNR C: 1 plot \(20%\)"/);

  // 3. ModalDialogTrap delegates global Tab trap to shared/dialogA11y.ts (zero duplicate document listener)
  const trapSrc = readSrc('shared/ModalDialogTrap.svelte');
  assert.deepEqual(compile(trapSrc, { filename: 'ModalDialogTrap.svelte', generate: 'client' }).warnings, []);
  assert.match(trapSrc, /import\s*\{[^}]*installGlobalAriaModalTabTrap[^}]*\}\s*from\s*'\.\/dialogA11y'/);
  assert.match(trapSrc, /installGlobalAriaModalTabTrap\(doc\)/);
  assert.doesNotMatch(trapSrc, /ensureGlobalAriaModalTrap/);
  assert.doesNotMatch(trapSrc, /__vproAriaModalTrapInstalled/);
  assert.doesNotMatch(trapSrc, /doc\.addEventListener\s*\(\s*['"]keydown['"]/);
});
