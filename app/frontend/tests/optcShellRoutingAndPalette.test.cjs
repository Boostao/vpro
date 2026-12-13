const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const {
  componentFunctions,
  loadReactiveRuneModule,
  loadTypeScript,
  serverComponent,
  srcPath,
} = require('./svelteTestHelpers.cjs');

const icons = new Proxy({}, { get: () => () => {} });
const read = (rel) => readFileSync(srcPath(rel), 'utf8');

test('Option C shell components compile with zero Svelte warnings and zero emojis', () => {
  const emojiRe = /\p{Extended_Pictographic}/u;
  const files = [
    'shell/Navigation.svelte',
    'shell/ShellWorkspaceRouter.svelte',
    'shell/ShellDeferredViews.svelte',
    'web/WebBECMasterExplorer.svelte',
  ];
  for (const rel of files) {
    const src = read(rel);
    const compiled = compile(src, { filename: srcPath(rel), generate: 'client' });
    assert.deepEqual(compiled.warnings, [], `${rel} emitted Svelte compiler warnings`);
    assert.equal(emojiRe.test(src), false, `${rel} must contain zero emojis`);
  }
});

test('Navigation promotes Plot Profiling to top-level nav and wires Table of SUs with Plots under Reports -> Others in Desktop and Web RO', () => {
  const navSrc = read('shell/Navigation.svelte');
  const webShellMod = loadTypeScript('shell/webReadOnlyShell.ts', {
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });
  const stateMod = loadTypeScript('shared/state.ts');

  const DesktopNav = serverComponent(navSrc, 'shell/Navigation.svelte', {
    '@lucide/svelte': icons,
    '../shared/state': stateMod,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });

  const desktopHtml = render(DesktopNav, {
    props: {
      view: 'plot-profiling',
      onnavigate: () => {},
      workspaceToggleLabel: 'Work Space',
      workspaceExpanded: true,
      onToggleWorkspace: () => {},
    },
  }).body;

  assert.match(desktopHtml, /data-nav-top="Plot Profiling"/);
  assert.match(desktopHtml, /data-nav-top="Plot Profiling"[^>]*aria-current="page"/);
  assert.ok(
    desktopHtml.indexOf('data-nav-top="Plot Profiling"') > desktopHtml.indexOf('data-nav-top="SU / Hierarchy"'),
    'Plot Profiling top-level tab should sit directly beside SU / Hierarchy'
  );

  const reportsBlock = desktopHtml.match(/data-nav-group="Reports"[\s\S]*?<\/details>/)?.[0] ?? '';
  assert.match(reportsBlock, /data-nav-item="sus-with-plots"/);
  assert.match(reportsBlock, /Table of SUs with Plots/);

  // Web read-only mode keeps both Plot Profiling and Table of SUs with Plots accessible
  stateMod.webShellRuntime.set({
    filterMenus: webShellMod.filterNavigationMenusForMode,
    isViewAllowed: webShellMod.isViewAllowedInWebReadOnly,
  });
  const WebNav = serverComponent(navSrc, 'shell/Navigation.svelte', {
    '@lucide/svelte': icons,
    '../shared/state': stateMod,
    '../web/runtimeMode': { IS_WEB_READONLY: true },
  });
  const webHtml = render(WebNav, {
    props: { view: 'sus-with-plots', onnavigate: () => {} },
  }).body;
  assert.match(webHtml, /data-nav-top="Plot Profiling"/);
  assert.match(webHtml, /data-nav-item="sus-with-plots"[^>]*aria-current="page"/);
  assert.equal(webShellMod.isViewAllowedInWebReadOnly('plot-profiling', true), true);
  assert.equal(webShellMod.isViewAllowedInWebReadOnly('sus-with-plots', true), true);

  // Dispatch through Navigation.activate routes cleanly to both new views
  const navigated = [];
  const ctx = componentFunctions('shell/Navigation.svelte', ['itemEnabled', 'activate', 'closeMenu', 'navigate'], {
    openMenu: 'Reports',
    navigation: { querySelector: () => ({ querySelector: () => ({ focus: () => {} }) }) },
    onnavigate: (v) => navigated.push(v),
  });
  ctx.actions.activate({ view: 'plot-profiling' });
  ctx.actions.activate({ view: 'sus-with-plots' });
  assert.deepEqual(navigated, ['plot-profiling', 'sus-with-plots']);
});

test('ShellWorkspaceRouter and ShellDeferredViews wire Plot Profiling, SUs with Plots, and availableHierarchies while preserving FS882 modal host', () => {
  const routerSrc = read('shell/ShellWorkspaceRouter.svelte');
  const deferredSrc = read('shell/ShellDeferredViews.svelte');
  const fs882ModalsSrc = read('entry/FS882Modals.svelte');
  const plotOpsSrc = read('shell/shellPlotOps.ts');

  assert.match(plotOpsSrc, /'plot-profiling'/);
  assert.match(plotOpsSrc, /'sus-with-plots'/);
  assert.match(routerSrc, /'plot-profiling'/);
  assert.match(routerSrc, /'sus-with-plots'/);
  assert.match(routerSrc, /onApplyProfileNavigation=\{ui\.applyProfileNavigation\}/);
  assert.match(routerSrc, /onopenprofiling=\{\(\) => navigate\('plot-profiling'\)\}/);

  // ClassificationExplorer receives availableHierarchies without #key remount
  const clsStart = deferredSrc.indexOf("{:else if view === 'classification-explorer'");
  const clsEnd = deferredSrc.indexOf("{:else if view === 'project-admin'", clsStart);
  assert.ok(clsStart > 0 && clsEnd > clsStart, 'project-admin block should follow classification-explorer');
  const clsBlock = deferredSrc.slice(clsStart, clsEnd);
  assert.match(clsBlock, /availableHierarchies=\{\$projectState\.hierarchies \?\? \[\]\}/);
  assert.doesNotMatch(clsBlock, /\{#key/);

  // Standalone Plot Profiling mount matches Wave 2B contract (#173)
  assert.match(deferredSrc, /import\('\.\.\/classification\/ProjectPlotProfileReview\.svelte'\)/);
  assert.match(deferredSrc, /standalone=\{true\}/);
  assert.match(deferredSrc, /allowEditing=\{\$projectState\.plotProfile\?\.writable === true\}/);
  assert.match(deferredSrc, /allowCreation=\{true\}/);
  assert.match(deferredSrc, /allowDeletion=\{true\}/);
  assert.match(deferredSrc, /allowPresence=\{Boolean\(\$projectState\.activeProject\)\}/);
  assert.match(deferredSrc, /workbenchDirtyLabel = dirty \? 'plot-profiling' : ''/);

  // Table of SUs with Plots mount matches Wave 2B contract (#171) and is not gated by !IS_WEB_READONLY
  const susStart = deferredSrc.indexOf("{:else if view === 'sus-with-plots'");
  assert.ok(susStart > 0, 'sus-with-plots branch must exist in ShellDeferredViews.svelte');
  const susBlock = deferredSrc.slice(susStart);
  assert.doesNotMatch(susBlock, /!IS_WEB_READONLY/);
  assert.match(susBlock, /import\('\.\.\/reports\/SUsWithPlotsReport\.svelte'\)/);
  assert.match(susBlock, /operationHeld=\{panelHold\}/);
  assert.match(susBlock, /\{onOpenPlot\}/);

  // Existing FS882 Plot Profile modal trigger remains untouched
  assert.match(fs882ModalsSrc, /\{#if ctrl\.profileReviewOpen\}\s*<ProjectPlotProfileReview/);
});

test('Command Palette includes Plot Profiling and Table of SUs with Plots in both Desktop and Web RO modes', () => {
  const webShellMod = loadTypeScript('shell/webReadOnlyShell.ts', {
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });
  const paletteMod = loadTypeScript('shell/commandPalette.ts', {
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './webReadOnlyShell': webShellMod,
  });

  for (const webReadOnly of [false, true]) {
    const catalog = paletteMod.buildCommandPaletteCatalog({
      plots: [{ plotNumber: '00337', zone: 'CWH', subZone: 'vm1', siteUnit: '01' }],
      activeSU: 'Sample',
      metadataAvailable: true,
      newSiviAvailable: !webReadOnly,
      webReadOnly,
      picturesAvailable: true,
    });

    const profileHits = paletteMod.searchCommandPalette(catalog, 'Plot Profiling');
    assert.ok(
      profileHits.some((item) => item.action?.kind === 'navigate-view' && item.action.view === 'plot-profiling'),
      `Plot Profiling must be searchable in command palette (webReadOnly=${webReadOnly})`
    );

    const susHits = paletteMod.searchCommandPalette(catalog, 'Table of SUs with Plots');
    assert.ok(
      susHits.some((item) => item.action?.kind === 'navigate-view' && item.action.view === 'sus-with-plots'),
      `Table of SUs with Plots must be searchable in command palette (webReadOnly=${webReadOnly})`
    );
  }
});

test('Shell history labels, Web BECMaster Explorer report tabs, and URL view allowlist cover both new views', () => {
  const uiMod = loadReactiveRuneModule('shell/shellUiController.svelte.ts', {
    svelte: { tick: async () => {} },
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
    '../classification/projectPlotProfileReview': {
      profileNavigationPage: () => null,
      validateProfileNavigation: (x) => x,
    },
    '../help/helpSystem': { defaultHelpPort: {}, resolveContextualHelpTarget: () => 'site.plot_number' },
    '../entry/entryReferenceCache': { peekPlotBundle: () => null },
    '../shared/readRequests': { formatError: String, ReadRequests: class {} },
    '../shared/scopedPlotLookup': { plotLookupInputError: () => '', validateScopedPlotLookup: (x) => x },
    '../shared/state': { webMeta: { subscribe: () => () => {} } },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './notificationService.svelte': { notifications: { getSnapshot: () => ({}), subscribe: () => () => {} } },
    './shellCommandDispatch': {},
    './shellPlotCatalog.svelte': { createShellPlotCatalog: () => ({ allAvailablePlots: [] }) },
    './shellPlotOps': { buildShellCommandCatalogInput: () => ({}) },
  });

  assert.equal(uiMod.describeNavHistoryEntry({ view: 'plot-profiling' }), 'Plot Profiling');
  assert.equal(uiMod.describeNavHistoryEntry({ view: 'sus-with-plots' }), 'Table of SUs with Plots');

  const webExplorerSrc = read('web/WebBECMasterExplorer.svelte');
  assert.match(webExplorerSrc, /'sus-with-plots': \['Table of SUs with Plots', \(\) => import\('\.\.\/reports\/SUsWithPlotsReport\.svelte'\)\]/);
  assert.match(webExplorerSrc, /\{ id: 'sus-with-plots', label: 'Table of SUs with Plots' \}/);
  assert.match(webExplorerSrc, /onOpenPlot: handleOpenPlot/);

  const webMetaSrc = read('web/webMeta.ts');
  assert.match(webMetaSrc, /'plot-profiling'/);
  assert.match(webMetaSrc, /'sus-with-plots'/);
});
