const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const { componentFunctions, loadTypeScript, serverComponent, srcPath } = require('./svelteTestHelpers.cjs');

const EMOJI_RE = /\p{Extended_Pictographic}/u;

test('Option C report components compile cleanly for client and server with zero warnings and zero emojis', () => {
  const files = [
    'reports/SummaryVegetationQuickOptions.svelte',
    'reports/SUsWithPlotsReport.svelte',
    'reports/parts/SUsWithPlotsResults.svelte',
  ];
  for (const rel of files) {
    const file = srcPath(rel);
    const src = readFileSync(file, 'utf8');
    assert.equal(EMOJI_RE.test(src), false, `${rel} must contain zero emojis`);
    for (const target of ['client', 'server']) {
      const compiled = compile(src, { filename: file, generate: target });
      assert.deepEqual(compiled.warnings, [], `${rel} (${target}) emitted Svelte compiler warnings`);
    }
  }
});

test('SummaryVegetationQuickOptions surfaces Show (Class | Value) and Use Constancy Format cleanly', () => {
  const src = readFileSync(srcPath('reports/SummaryVegetationQuickOptions.svelte'), 'utf8');
  const QuickComp = serverComponent(src, 'reports/SummaryVegetationQuickOptions.svelte', {});

  // 1. Display = 1 (% Presence & % Cover): Show is disabled; Constancy checkbox present and unchecked
  const baseDraft = {
    title: 'Summary Vegetation Report',
    unitScope: 'auto',
    unitField: '',
    groupBy: 1,
    display: 1,
    showClass: 10,
    average: 1,
    showCommon: false,
    constancy: false,
    includeEnv: false,
    combineVariants: false,
    lumpTable: '',
  };
  const htmlDisplay1 = render(QuickComp, {
    props: { draft: baseDraft, lumpTables: ['Lump_Main'], onChange: () => {} },
  }).body;
  assert.match(htmlDisplay1, /data-quick-sv-show-class/);
  assert.match(htmlDisplay1, /<select[^>]*data-quick-sv-show-class[^>]*disabled/);
  assert.match(htmlDisplay1, /<option[^>]*value="10"[^>]*>Class<\/option>/);
  assert.match(htmlDisplay1, /<option[^>]*value="20"[^>]*>Value<\/option>/);
  assert.match(htmlDisplay1, /data-quick-sv-constancy/);
  assert.match(htmlDisplay1, /Use Constancy Format/);

  // 2. Display = 4 (Prominence Class) or 5 (Goldstream Class): Show select is enabled and honors Value (20)
  const htmlPromValue = render(QuickComp, {
    props: {
      draft: { ...baseDraft, display: 4, showClass: 20 },
      lumpTables: [],
      onChange: () => {},
    },
  }).body;
  const showSelectTag = htmlPromValue.match(/<select[^>]*data-quick-sv-show-class[^>]*>/);
  assert.ok(showSelectTag, 'Show select must render');
  assert.equal(/\bdisabled\b/.test(showSelectTag[0]), false, 'Show must be enabled for Prominence Class (display=4)');
  assert.match(htmlPromValue, /<option[^>]*value="20"[^>]*selected[^>]*>Value<\/option>/);

  // Historical default showClass=1 maps cleanly to Class (10)
  const htmlGoldClass = render(QuickComp, {
    props: {
      draft: { ...baseDraft, display: 5, showClass: 1 },
      lumpTables: [],
      onChange: () => {},
    },
  }).body;
  assert.match(htmlGoldClass, /<option[^>]*value="10"[^>]*selected[^>]*>Class<\/option>/);

  // 3. Use Constancy Format enabled: disables Group By, Display Values, Show, and Show Common Names
  const htmlConstancy = render(QuickComp, {
    props: {
      draft: { ...baseDraft, display: 5, showClass: 20, constancy: true, showCommon: true },
      lumpTables: [],
      onChange: () => {},
    },
  }).body;
  assert.match(htmlConstancy, /<select[^>]*data-quick-sv-group[^>]*disabled/);
  assert.match(htmlConstancy, /<select[^>]*data-quick-sv-display[^>]*disabled/);
  assert.match(htmlConstancy, /<select[^>]*data-quick-sv-show-class[^>]*disabled/);
  assert.match(htmlConstancy, /<input[^>]*data-quick-sv-common[^>]*disabled/);
  assert.match(htmlConstancy, /<input[^>]*data-quick-sv-constancy[^>]*checked/);

  // 4. Interactive handleConstancyToggle sets classic VPro64 constancy preset (groupBy=3, display=1, showCommon=false)
  const updates = [];
  const ctx = componentFunctions('reports/SummaryVegetationQuickOptions.svelte', ['patch', 'handleConstancyToggle'], {
    draft: { ...baseDraft, groupBy: 1, display: 4, showCommon: true, constancy: false },
    onChange: (next) => {
      updates.push(next);
      ctx.draft = next;
    },
  });
  ctx.actions.handleConstancyToggle(true);
  assert.equal(updates.length, 1);
  assert.equal(updates[0].constancy, true);
  assert.equal(updates[0].groupBy, 3);
  assert.equal(updates[0].display, 1);
  assert.equal(updates[0].showCommon, false);

  ctx.actions.handleConstancyToggle(false);
  assert.equal(updates.length, 2);
  assert.equal(updates[1].constancy, false);
  assert.equal(updates[1].groupBy, 3);
});

test('compactReportRunners passes showClass and constancy through to Summary Vegetation export/HTML and hydrates both', async () => {
  const calls = [];
  const compact = loadTypeScript('reports/compactReport.ts', {
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    '../web/webMeta': { formatWebDownloadFeedback: (_e, fallback) => fallback },
  });
  const runners = loadTypeScript('reports/compactReportRunners.ts', {
    '../../bindings/github.com/boostao/vpro/app': {
      EnvironmentReportService: {},
      VegetationReportService: {
        QuickRunSummaryVegetationWorkbook: async (cid, req) => {
          calls.push(['export', cid, req]);
          return {
            reportKind: 'summary_vegetation',
            title: req.title,
            project: 'Sample',
            su: 'Sample_SU',
            scopeLabel: 'Site Unit: Sample_SU',
            unitCount: 2,
            plotCount: 6,
            rowCount: 15,
            path: '/tmp/summary.xlsx',
            sha256: 'a'.repeat(64),
            bytes: 4096,
            preferencesSaved: true,
            openedInSpreadsheet: true,
          };
        },
        GetSummaryVegetationPreferences: async () => ({
          values: { groupBy: 2, average: 2, display: 5, showClass: 20, valueLimit: 0 },
        }),
        GetSummaryVegetationPresentationPreferences: async () => ({
          values: { constancy: true },
        }),
      },
    },
    '../shell/notificationService.svelte': { notifications: { success() {}, error() {} } },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './compactReport': compact,
  });

  // Value mode (showClass=20) with Goldstream (display=5)
  const promReq = runners.buildSummaryVegQuickRequest(
    { ...runners.DEFAULT_SUMMARY_VEG_QUICK, display: 5, showClass: 20, constancy: false },
    'Sample',
    false
  );
  assert.equal(promReq.display, 5);
  assert.equal(promReq.showClass, 20);
  assert.equal(promReq.constancy, false);

  // Constancy mode forces groupBy=3, display=1, showCommon=false, constancy=true
  await runners.exportSummaryVegSpreadsheet(
    'ctx-sv',
    { ...runners.DEFAULT_SUMMARY_VEG_QUICK, groupBy: 1, display: 4, showClass: 20, showCommon: true, constancy: true },
    'Sample',
    'Sample_SU'
  );
  assert.equal(calls.length, 1);
  assert.equal(calls[0][2].constancy, true);
  assert.equal(calls[0][2].groupBy, 3);
  assert.equal(calls[0][2].display, 1);
  assert.equal(calls[0][2].showCommon, false);
  assert.equal(calls[0][2].showClass, 20);

  // Hydration reads both showClass and constancy
  const hydrated = await runners.hydrateSummaryVegQuickDraft('ctx-sv', runners.DEFAULT_SUMMARY_VEG_QUICK);
  assert.equal(hydrated.showClass, 20);
  assert.equal(hydrated.average, 2);
  assert.equal(hydrated.constancy, true);
  assert.equal(hydrated.groupBy, 3);
  assert.equal(hydrated.display, 1);
  assert.equal(hydrated.showCommon, false);
});

test('susWithPlots helpers preserve literal leading-zero plots, build requests, and export on Desktop and Web RO', async () => {
  function loadSusModule(webReadOnly, envMock) {
    const compact = loadTypeScript('reports/compactReport.ts', {
      '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
      '../web/runtimeMode': { IS_WEB_READONLY: webReadOnly },
      '../web/webMeta': { formatWebDownloadFeedback: (_e, fallback) => fallback },
    });
    const runners = loadTypeScript('reports/compactReportRunners.ts', {
      '../../bindings/github.com/boostao/vpro/app': {
        EnvironmentReportService: envMock,
        VegetationReportService: {},
      },
      '../shell/notificationService.svelte': { notifications: { success() {}, error() {} } },
      '../web/runtimeMode': { IS_WEB_READONLY: webReadOnly },
      './compactReport': compact,
    });
    return loadTypeScript('reports/susWithPlots.ts', {
      '../../bindings/github.com/boostao/vpro/app': { EnvironmentReportService: envMock },
      '../web/runtimeMode': { IS_WEB_READONLY: webReadOnly },
      './compactReport': compact,
      './compactReportRunners': runners,
    });
  }

  const desktopCalls = [];
  const desktopMod = loadSusModule(false, {
    ExportSUsWithPlotsWorkbook: async (cid, req) => {
      desktopCalls.push(['export', cid, req]);
      return {
        reportKind: 'sus_with_plots',
        title: req.title,
        project: 'Haida',
        su: 'Haida_SU',
        scopeLabel: 'Site Unit: Haida_SU',
        unitCount: 2,
        plotCount: 4,
        path: '/tmp/Haida-sus-with-plots.xlsx',
        sha256: 'c'.repeat(64),
        bytes: 8192,
        preferencesSaved: false,
        openedInSpreadsheet: true,
      };
    },
    RenderSUsWithPlotsHTML: async (cid, req) => {
      desktopCalls.push(['html', cid, req]);
      return {
        title: req.title,
        reportKind: 'sus_with_plots',
        project: 'Haida',
        su: 'Haida_SU',
        scopeLabel: 'Site Unit: Haida_SU',
        unitCount: 2,
        plotCount: 4,
        tableCount: 1,
        html: '<!doctype html><html><body><table><tr><td>00337</td></tr></table></body></html>',
      };
    },
  });

  // Exclusion pattern parsing deduplicates case-insensitively
  assert.deepEqual(desktopMod.parseExclusionPatterns(' .test, *draft* , .TEST ; \n .edge '), [
    '.test',
    '*draft*',
    '.edge',
  ]);

  const draft = {
    title: 'Haida Site Units with Plots',
    scopeMode: 'su',
    excludeModifiers: true,
    exclusionPatternsText: '.test, *draft*',
    includeUnassigned: true,
    onlyProjectPlots: true,
  };

  const req = desktopMod.buildSUsWithPlotsRequest(draft);
  assert.deepEqual(JSON.parse(JSON.stringify(req)), {
    title: 'Haida Site Units with Plots',
    scopeMode: 'su',
    excludeModifiers: true,
    exclusionPatterns: ['.test', '*draft*'],
    includeUnassigned: true,
    onlyProjectPlots: true,
  });

  const desktopExport = await desktopMod.exportSUsWithPlotsSpreadsheet('ctx-1', draft, 'Haida');
  assert.equal(desktopExport.error, '');
  assert.equal(desktopExport.summary.unitCount, 2);
  assert.equal(desktopExport.summary.plotCount, 4);
  assert.equal(desktopCalls[0][2].openInSpreadsheet, true);
  assert.equal(desktopCalls[0][2].destinationPath, undefined);

  const htmlOut = await desktopMod.renderSUsWithPlotsHTMLReport('ctx-1', draft, 'Haida');
  assert.equal(htmlOut.error, '');
  assert.match(htmlOut.report.html, /00337/);

  // Web Explorer mode sets openInSpreadsheet: false and destinationPath: ''
  const webCalls = [];
  const webMod = loadSusModule(true, {
    ExportSUsWithPlotsWorkbook: async (cid, reqArg) => {
      webCalls.push([cid, reqArg]);
      return {
        reportKind: 'sus_with_plots',
        title: reqArg.title,
        project: 'Haida',
        su: 'None',
        scopeLabel: 'Zone + SubZone',
        unitCount: 1,
        plotCount: 3,
        path: 'Haida-sus-with-plots.xlsx',
        sha256: 'd'.repeat(64),
        bytes: 5120,
        preferencesSaved: false,
        openedInSpreadsheet: false,
      };
    },
  });
  const webExport = await webMod.exportSUsWithPlotsSpreadsheet('ctx-web', draft, 'Haida');
  assert.equal(webExport.error, '');
  assert.equal(webCalls.length, 1);
  assert.equal(webCalls[0][1].openInSpreadsheet, false);
  assert.equal(webCalls[0][1].destinationPath, '');

  // Leading-zero PlotNumber normalization and search filtering
  const normalized = desktopMod.normalizeSUsWithPlotsReport({
    contextId: 'ctx-1',
    title: 'Haida Site Units with Plots',
    project: 'Haida',
    su: 'Haida_SU',
    scopeLabel: 'Site Unit: Haida_SU',
    totalUnits: 2,
    totalAssignedPlots: 3,
    totalProjectPlots: 4,
    unassignedCount: 1,
    unassignedPlots: ['00009'],
    excludedUnitCount: 1,
    excludedPlotCount: 1,
    appliedExclusions: ['.support'],
    rows: [
      {
        siteUnit: 'CWHvh2/01',
        unitName: 'CwHw - Salal',
        nameSource: 'master',
        plotCount: 2,
        plotNumbers: ['00337', '00042'],
        plotList: '00337, 00042',
      },
      {
        siteUnit: 'CWHvh2/04',
        unitName: 'Ss - Kindbergia',
        nameSource: 'user',
        plotCount: 1,
        plotNumbers: ['00105'],
        plotList: '00105',
      },
    ],
  });
  assert.deepEqual(normalized.rows[0].plotNumbers, ['00337', '00042']);
  assert.deepEqual(normalized.unassignedPlots, ['00009']);
  assert.equal(desktopMod.filterSUsWithPlotsRows(normalized.rows, '00042').length, 1);
  assert.equal(desktopMod.filterSUsWithPlotsRows(normalized.rows, '00042')[0].siteUnit, 'CWHvh2/01');
  assert.equal(desktopMod.filterSUsWithPlotsRows(normalized.rows, 'Kindbergia')[0].siteUnit, 'CWHvh2/04');
});

test('SUsWithPlotsReport SSR renders leading-zero plots on Desktop and Web Explorer and executes build/export/display actions', async () => {
  const sampleReport = {
    contextId: 'ctx-sus',
    title: 'Table of Site Units with Plots',
    project: 'Haida',
    su: 'Haida_SU',
    scopeLabel: 'Site Unit: Haida_SU',
    fallbackNotice: '',
    totalUnits: 1,
    totalAssignedPlots: 2,
    totalProjectPlots: 3,
    unassignedCount: 1,
    unassignedPlots: ['00009'],
    excludedUnitCount: 1,
    excludedPlotCount: 1,
    appliedExclusions: ['.support', '.poor', '.nudum'],
    rows: [
      {
        siteUnit: 'CWHvh2/01',
        unitName: 'CwHw - Salal',
        nameSource: 'master',
        plotCount: 2,
        plotNumbers: ['00337', '00042'],
        plotList: '00337, 00042',
      },
    ],
  };

  function compileSUsComponent(webReadOnly) {
    const compact = loadTypeScript('reports/compactReport.ts', {
      '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
      '../web/runtimeMode': { IS_WEB_READONLY: webReadOnly },
      '../web/webMeta': { formatWebDownloadFeedback: (_e, fallback) => fallback },
    });
    const runners = loadTypeScript('reports/compactReportRunners.ts', {
      '../../bindings/github.com/boostao/vpro/app': { EnvironmentReportService: {}, VegetationReportService: {} },
      '../shell/notificationService.svelte': { notifications: { success() {}, error() {} } },
      '../web/runtimeMode': { IS_WEB_READONLY: webReadOnly },
      './compactReport': compact,
    });
    const susMod = loadTypeScript('reports/susWithPlots.ts', {
      '../../bindings/github.com/boostao/vpro/app': { EnvironmentReportService: {} },
      '../web/runtimeMode': { IS_WEB_READONLY: webReadOnly },
      './compactReport': compact,
      './compactReportRunners': runners,
    });
    return serverComponent(readFileSync(srcPath('reports/SUsWithPlotsReport.svelte'), 'utf8'), 'reports/SUsWithPlotsReport.svelte', {
      '../web/runtimeMode': { IS_WEB_READONLY: webReadOnly },
      './compactReport': compact,
      './compactReportRunners': runners,
      './susWithPlots': susMod,
    });
  }

  // Desktop SSR
  const DesktopComp = compileSUsComponent(false);
  const desktopHtml = render(DesktopComp, {
    props: {
      contextId: 'ctx-sus',
      project: 'Haida',
      projectPath: '/data/projects/Haida.db',
      su: 'Haida_SU',
      suPath: '/data/projects/Haida.db',
      initialReport: sampleReport,
      onBusyChange: () => {},
      onOpenPlot: () => {},
    },
  }).body;

  assert.match(desktopHtml, /data-sus-with-plots-report/);
  assert.match(desktopHtml, /data-sus-plots-table/);
  assert.match(desktopHtml, /data-sus-plot-number="00337"/);
  assert.match(desktopHtml, /data-sus-plot-number="00042"/);
  assert.match(desktopHtml, /data-sus-unassigned-plot="00009"/);
  assert.match(desktopHtml, /BEC master/);
  assert.match(desktopHtml, /data-spreadsheet-app-toggle/);
  assert.match(desktopHtml, /data-compact-export-spreadsheet/);
  assert.match(desktopHtml, /data-compact-display-report/);

  // Web Explorer SSR hides Spreadsheet App toggle while retaining Export + Display + leading-zero table
  const WebComp = compileSUsComponent(true);
  const webHtml = render(WebComp, {
    props: {
      contextId: 'ctx-sus-web',
      project: 'Haida',
      su: 'None',
      initialReport: sampleReport,
      onBusyChange: () => {},
    },
  }).body;
  assert.doesNotMatch(webHtml, /data-spreadsheet-app-toggle/);
  assert.match(webHtml, /data-compact-export-spreadsheet/);
  assert.match(webHtml, /data-compact-display-report/);
  assert.match(webHtml, /data-sus-plot-number="00337"/);

  // Interactive buildReport action via componentFunctions
  const compact = loadTypeScript('reports/compactReport.ts', {
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    '../web/webMeta': { formatWebDownloadFeedback: (_e, fallback) => fallback },
  });
  const susMod = loadTypeScript('reports/susWithPlots.ts', {
    '../../bindings/github.com/boostao/vpro/app': { EnvironmentReportService: {} },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './compactReport': compact,
    './compactReportRunners': {
      loadInitialQuickDraft: (_k, d) => ({ ...d }),
      persistQuickDraft() {},
      runQuickHTMLDisplay: async () => ({ report: null, error: '' }),
      runQuickSpreadsheetExport: async () => ({ summary: null, error: '' }),
    },
  });

  const busyLog = [];
  const builtCalls = [];
  const host = componentFunctions(
    'reports/SUsWithPlotsReport.svelte',
    ['reportBusy', 'cancelBuild', 'buildReport'],
    {
      $state: { snapshot: (v) => structuredClone(v) },
      contextId: 'ctx-sus',
      project: 'Haida',
      draft: { ...susMod.DEFAULT_SUS_WITH_PLOTS_DRAFT, excludeModifiers: true },
      loading: false,
      exporting: false,
      rendering: false,
      operationHeld: false,
      errorMessage: '',
      report: null,
      generation: 0,
      reads: { track: (p) => p, cancelAll() {} },
      onBusyChange: (b) => busyLog.push(b),
      saveSUsWithPlotsDraft() {},
      buildSUsWithPlotsRequest: susMod.buildSUsWithPlotsRequest,
      normalizeSUsWithPlotsReport: susMod.normalizeSUsWithPlotsReport,
      formatCompactReportError: compact.formatCompactReportError,
      notifications: { error() {}, success() {} },
      EnvironmentReportService: {
        BuildSUsWithPlotsReport: async (cid, req) => {
          builtCalls.push([cid, req]);
          return sampleReport;
        },
      },
    }
  );

  await host.actions.buildReport();
  assert.equal(builtCalls.length, 1);
  assert.equal(builtCalls[0][1].excludeModifiers, true);
  assert.deepEqual(host.report.rows[0].plotNumbers, ['00337', '00042']);
  assert.equal(busyLog.includes(true), true);
  assert.equal(busyLog.at(-1), false);
});
