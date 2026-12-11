const assert = require('node:assert/strict');
const { test } = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const runtime = require('svelte/internal/client');
const {
  componentFunctions,
  loadReactiveRuneModule,
  loadTypeScript,
  serverComponent,
  srcPath,
} = require('./svelteTestHelpers.cjs');

const REPO_ROOT = path.resolve(__dirname, '..', '..', '..');
const FE_SRC = path.resolve(__dirname, '..', 'src');

function readSrc(rel) {
  return fs.readFileSync(path.join(FE_SRC, rel), 'utf8');
}

function makeIconsProxy() {
  return new Proxy({}, { get: () => () => {} });
}

test('Wave 2B: modified shell, settings, about, and overlay components compile with zero Svelte warnings and zero emojis', () => {
  const emojiRe = /\p{Extended_Pictographic}/u;
  const components = [
    'shell/ShellChromeHeader.svelte',
    'shell/Navigation.svelte',
    'shell/WorkspaceSidebar.svelte',
    'shell/WorkspaceSidebarFooter.svelte',
    'shell/UserSettingsModal.svelte',
    'shell/ShellOverlays.svelte',
    'shell/ShellWorkspaceRouter.svelte',
    'shell/ShellEntryHost.svelte',
    'shell/ShellDeferredViews.svelte',
    'shell/PlotsBrowserPanel.svelte',
    'shell/WorkspaceStatusBanners.svelte',
    'shell/CommandPalette.svelte',
    'help/AboutVProModal.svelte',
  ];
  for (const rel of components) {
    const src = readSrc(rel);
    const compiled = compile(src, { filename: srcPath(rel), generate: 'client' });
    assert.deepEqual(compiled.warnings, [], `${rel} emitted Svelte compiler warnings`);
    assert.equal(emojiRe.test(src), false, `${rel} must contain zero emojis`);
  }
});

test('Wave 2B (#1, #2): header hosts clickable Home brand, Back/Forward, Feedback, Settings, Auth pill, and puts Work Space + SU / Hierarchy on main nav bar', () => {
  const icons = makeIconsProxy();
  const stateMod = loadTypeScript('shared/state.ts');
  stateMod.projectState.set({
    contextId: 'ctx-wave2b',
    activeProject: 'SIBEC_All_2026',
    projectPath: '/data/SIBEC_All_2026.db',
    activeSU: 'MasterSU',
    suPath: '/data/MasterSU.db',
    activeHierarchy: 'MasterHier',
    hierarchyPath: '/data/MasterHier.db',
    projects: [],
    sus: [],
    hierarchies: [],
  });

  const Header = serverComponent(readSrc('shell/ShellChromeHeader.svelte'), 'shell/ShellChromeHeader.svelte', {
    '@lucide/svelte': icons,
    '../../bindings/github.com/boostao/vpro/app': { ContextService: {} },
    '../shared/state': stateMod,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './Navigation.svelte': {
      default: serverComponent(readSrc('shell/Navigation.svelte'), 'shell/Navigation.svelte', {
        '@lucide/svelte': icons,
        '../web/runtimeMode': { IS_WEB_READONLY: false },
      }),
    },
    './WorkspaceStatusBanners.svelte': {
      default: serverComponent(
        readSrc('shell/WorkspaceStatusBanners.svelte'),
        'shell/WorkspaceStatusBanners.svelte',
        { '@lucide/svelte': icons }
      ),
    },
  });

  const html = render(Header, {
    props: {
      ui: {
        buildMode: 'release',
        appVersion: '2.0.0',
        shortBuildCommit: 'abc1234',
        releaseChannel: 'stable',
        contextExpanded: true,
        canGoBack: true,
        canGoForward: false,
        backTargetLabel: 'FS882 · Plot 00337',
        forwardTargetLabel: '',
        newSiviAvailable: true,
        metadataAvailable: true,
        whatsNewStatus: { unreadCount: 0 },
        notifSnapshot: { unreadCount: 3, badgeSeverity: 'error', entries: [] },
        toggleContextSidebar() {},
        goBack() {},
        goForward() {},
        handleHelpMenuAction() {},
        openFeedbackModal() {},
      },
      view: 'classification-explorer',
      editorEntryForm: 'fs882',
      startupFailure: null,
      siviAvailable: true,
      onNavigate() {},
      onOpenSivi() {},
      onOpenMetadata() {},
      onOpenCloudSync() {},
    },
  }).body;

  assert.match(html, /data-brand-home/);
  assert.match(html, /title="Workspace Home"/);
  assert.match(html, /data-nav-history-back/);
  assert.match(html, /data-nav-history-forward/);
  assert.match(html, /Back to FS882 · Plot 00337 \(Alt\+\[\)/);

  // Work Space toggle is inside .main-nav directly before Forms, and SU / Hierarchy is a top-level nav tab
  const navStart = html.indexOf('<nav class="main-nav"');
  const navEnd = html.indexOf('</nav>', navStart);
  assert.ok(navStart >= 0 && navEnd > navStart, 'main-nav must render');
  const navHtml = html.slice(navStart, navEnd);
  const wsIdx = navHtml.indexOf('data-workspace-toggle');
  const formsIdx = navHtml.indexOf('data-nav-group="Forms"');
  const suHierIdx = navHtml.indexOf('data-nav-top="SU / Hierarchy"');
  assert.ok(wsIdx >= 0 && formsIdx > wsIdx, 'Work Space toggle must appear beside Forms inside .main-nav');
  assert.ok(suHierIdx > formsIdx, 'SU / Hierarchy must appear as a top-level tab on .main-nav');

  // Topbar actions contain Quick Jump, Feedback, Settings, Notification Bell with data-notification-badge, and Auth pill
  const actionsStart = html.indexOf('class="topbar-actions"');
  const actionsHtml = html.slice(actionsStart);
  assert.match(actionsHtml, /data-command-palette-trigger/);
  assert.match(actionsHtml, /data-desktop-feedback-button/);
  assert.match(actionsHtml, /data-settings-trigger/);
  assert.match(actionsHtml, /data-notification-badge="error"/);
  assert.doesNotMatch(actionsHtml, /notif-badge-error|notif-badge-warning|notif-badge-info/);
  assert.match(actionsHtml, /data-ws-auth-card/);
  assert.match(actionsHtml, /data-ws-auth-trigger/);

  // Auth card is removed from WorkspaceSidebarFooter
  const Footer = serverComponent(readSrc('shell/WorkspaceSidebarFooter.svelte'), 'shell/WorkspaceSidebarFooter.svelte', {
    '@lucide/svelte': icons,
    '../shared/state': stateMod,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });
  const footerHtml = render(Footer, {
    props: {
      controlsDisabled: false,
      exportingVPro64: false,
      lastVPro64Export: null,
      onReveal: () => {},
      onExportVPro64: () => {},
    },
  }).body;
  assert.doesNotMatch(footerHtml, /data-ws-auth-card|Access &amp; Sign Out|Sign In/);
});

test('Wave 2B (#6): workspaceSidebarOps surfaces standalone Access SU/Hierarchy tables and standalone tree mensuration candidates', async () => {
  const readsMod = loadTypeScript('shared/readRequests.ts');
  const pushed = [];
  const ops = loadTypeScript('shell/workspaceSidebarOps.ts', {
    '../shared/readRequests': readsMod,
    './notificationService.svelte': { notifications: { push: (n) => pushed.push(n) } },
  });

  const inspection = {
    selectedPath: '/imports/StandAlone.accdb',
    fileKind: 'access',
    requiresConvert: true,
    projects: [],
    sus: [{ name: 'EmbeddedSU', kind: 'project', compatible: true }],
    hierarchies: [],
    accessInspection: {
      projects: [],
      standaloneSUs: [
        { name: 'EmbeddedSU', rowCount: 12 },
        { name: 'BECMaster_SU', rowCount: 412 },
      ],
      standaloneHierarchies: [{ name: 'BGCv13_Hier', rowCount: 88 }],
      mensuration: [
        {
          sourceProject: 'TreePlot_2025',
          hasTreePlot: true,
          hasTrees: true,
          treePlotTable: 'TreePlot_2025_TreePlot',
          treesTable: 'TreePlot_2025_Trees',
        },
      ],
    },
  };

  const suCandidates = ops.extractAttachCandidates('su', inspection);
  assert.equal(suCandidates.length, 2, 'duplicates across sus and standaloneSUs are deduplicated');
  assert.equal(suCandidates[1].name, 'BECMaster_SU');
  assert.match(suCandidates[1].label, /412 rows/);

  const hierCandidates = ops.extractAttachCandidates('hierarchy', inspection);
  assert.equal(hierCandidates.length, 1);
  assert.equal(hierCandidates[0].name, 'BGCv13_Hier');
  assert.match(hierCandidates[0].label, /88 rows/);

  const mensCandidates = ops.extractStandaloneMensurationCandidates(inspection);
  assert.equal(mensCandidates.length, 1);
  assert.equal(mensCandidates[0].sourceProject, 'TreePlot_2025');
  assert.match(mensCandidates[0].label, /TreePlot_2025_TreePlot/);

  const importCalls = [];
  const res = await ops.runImportStandaloneMensurationOp({
    contextId: 'ctx-1',
    sourcePath: '/imports/TreesOnly.accdb',
    sourceProject: 'TreePlot_2025',
    replaceExisting: true,
    importExportService: {
      ImportAccessStandaloneMensuration: async (ctxId, req) => {
        importCalls.push({ ctxId, req });
        return {
          targetProject: 'ActiveProj',
          sourceProject: req.sourceProject,
          treePlotRowsImported: 14,
          treesRowsImported: 210,
        };
      },
    },
  });
  assert.equal(importCalls.length, 1);
  assert.equal(importCalls[0].ctxId, 'ctx-1');
  assert.equal(importCalls[0].req.replaceExisting, true);
  assert.equal(res.treesRowsImported, 210);
  assert.equal(pushed.length, 1);
  assert.match(pushed[0].message, /14 tree plot header\(s\) and 210 tree record\(s\)/);
});

test('Wave 2B (#3, #10, #19): context switch preserves active view & reloads hierarchy, FS882 defaults to Record 1, and PlotsBrowserPanel never falsely says No hierarchy selected', async () => {
  const stateMod = loadTypeScript('shared/state.ts');
  const readsMod = loadTypeScript('shared/readRequests.ts');
  const closeMod = loadTypeScript('shell/closeLifecycle.ts');
  const lifecycle = loadTypeScript('shell/shellLifecycleOps.ts', {
    '../classification/projectPlotProfileReview': {
      profileNavigationPage: () => ({ plots: [], total: 0 }),
      validateProfileNavigation: (x) => x,
    },
    '../shared/readRequests': readsMod,
    '../shared/state': stateMod,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './closeLifecycle': closeMod,
    './reactiveSession.svelte': { onContextDisposed: () => {} },
    './shellPlotOps': {
      runFindScopedPlotOp: async () => {},
    },
  });

  // 1. runSwitchContextOp preserves active view ('classification-explorer') and reloads hierarchy even off 'hierarchy' view
  let currentView = 'classification-explorer';
  let currentState = {
    contextId: 'ctx-1',
    activeProject: 'ProjA',
    projectPath: '/data/ProjA.db',
    activeSU: 'SU1',
    suPath: '/data/SU1.db',
    activeHierarchy: 'None',
    hierarchyPath: '',
  };
  let loadPlotsCalled = 0;
  let loadHierarchyCalled = 0;
  let clearedHistory = 0;
  let explicitNewPlot = true;

  const makeSnap = () => ({
    state: currentState,
    view: currentView,
    busy: false,
    editorEntryForm: 'fs882',
    editorPlotNumber: undefined,
    explicitNewPlot,
    editor: undefined,
    selected: null,
    page: { plots: [{ plotNumber: '00001' }, { plotNumber: '00002' }], total: 2 },
    profileNavigation: null,
    standaloneMetadataPlot: '',
    startupFailure: null,
    closeRequest: '',
    closeWorking: false,
    pendingTransition: null,
    transitionWorking: false,
    plotFindQuery: '',
    allAvailablePlots: [{ plotNumber: '00001' }, { plotNumber: '00002' }],
    pageSize: 25,
    operationGuard: { isBusy: () => false, hasDirtyWorkbench: () => false },
    ui: {
      clearNavHistory: () => clearedHistory++,
      recordNavHistory: () => {},
      contextExpanded: true,
    },
    contextService: {
      SwitchContext: async (_ctxId, sel) => {
        currentState = {
          contextId: 'ctx-2',
          activeProject: sel.project,
          projectPath: sel.projectPath,
          activeSU: sel.su,
          suPath: sel.suPath,
          activeHierarchy: sel.hierarchy,
          hierarchyPath: sel.hierarchyPath,
        };
        return currentState;
      },
      ListPlots: async () => ({ plots: [{ plotNumber: '00001' }, { plotNumber: '00002' }], total: 2 }),
      GetHierarchyNodes: async () => [{ id: 1, name: 'Root', level: 1, parentId: null }],
    },
    lifecycleService: {},
    notify: { push() {}, warning() {} },
    plotReads: new readsMod.ReadRequests(),
    hierarchyReads: new readsMod.ReadRequests(),
    stateReads: new readsMod.ReadRequests(),
    tick: async () => {},
    nextPlotRequest: () => 1,
    isCurrentPlotRequest: () => true,
    nextHierarchyRequest: () => 1,
    isCurrentHierarchyRequest: () => true,
    nextStateRequest: () => 1,
    isCurrentStateRequest: () => true,
    cancelAllReads: () => {},
    resetMainCaches: () => {},
    loadPlots: async () => {
      loadPlotsCalled++;
    },
    loadHierarchy: async () => {
      loadHierarchyCalled++;
    },
    requestTransition: async (fn) => fn(currentState.contextId),
    patch: (p) => {
      if (p.view !== undefined) currentView = p.view;
      if (p.explicitNewPlot !== undefined) explicitNewPlot = p.explicitNewPlot;
    },
  });

  await lifecycle.runSwitchContextOp(makeSnap, 'ctx-1', {
    project: 'ProjB',
    projectPath: '/data/ProjB.db',
    su: 'None',
    suPath: '',
    hierarchy: 'MasterHier',
    hierarchyPath: '/data/MasterHier.db',
  });
  assert.equal(currentView, 'classification-explorer', 'active view must be preserved on context switch');
  assert.equal(clearedHistory, 1, 'nav history clears when project changes');
  assert.equal(explicitNewPlot, false, 'explicitNewPlot resets on context switch');
  assert.equal(loadPlotsCalled, 1);
  assert.equal(loadHierarchyCalled, 1, 'loadHierarchy runs unconditionally when activeHierarchy is set');

  // 2. runLoadPlotsPageOp defaults FS882 to Record 1 unless explicitNewPlot is true
  const patches = [];
  let explicitFlag = false;
  let edPlot = undefined;
  let selPlot = null;
  const loadSnap = () => ({
    ...makeSnap(),
    view: 'fs882',
    editorPlotNumber: edPlot,
    explicitNewPlot: explicitFlag,
    selected: selPlot,
    patch: (p) => {
      patches.push(p);
      if (p.hasEditorPlotNumber) edPlot = p.editorPlotNumber;
      if (p.selected !== undefined) selPlot = p.selected;
    },
  });
  await lifecycle.runLoadPlotsPageOp(loadSnap, 0);
  assert.equal(edPlot, '00001', 'FS882 defaults to Record 1 when plots exist');

  // Respects explicitNewPlot = true
  edPlot = undefined;
  explicitFlag = true;
  await lifecycle.runLoadPlotsPageOp(loadSnap, 0);
  assert.equal(edPlot, undefined, 'explicitNewPlot preserves blank (New) plot entry');

  // 3. runNavigateOp('fs882') defaults to Record 1, and runNavigateOp('hierarchy') refreshes hierarchy nodes
  currentView = 'home';
  edPlot = undefined;
  selPlot = null;
  explicitFlag = false;
  let navHierarchyLoads = 0;
  const navSnap = () => ({
    ...makeSnap(),
    view: currentView,
    editorPlotNumber: edPlot,
    selected: selPlot,
    loadHierarchy: async () => {
      navHierarchyLoads++;
    },
    patch: (p) => {
      if (p.view !== undefined) currentView = p.view;
      if (p.hasEditorPlotNumber) edPlot = p.editorPlotNumber;
      if (p.selected !== undefined) selPlot = p.selected;
    },
  });
  await lifecycle.runNavigateOp(navSnap, 'fs882');
  assert.equal(currentView, 'fs882');
  assert.equal(edPlot, '00001', 'navigating to FS882 selects Record 1 instead of blank New');

  await lifecycle.runNavigateOp(navSnap, 'hierarchy');
  assert.equal(currentView, 'hierarchy');
  assert.equal(navHierarchyLoads, 1, 'navigating to Reports -> Hierarchy Table triggers loadHierarchy()');

  // 4. PlotsBrowserPanel never says "No hierarchy selected." when activeHierarchy is set
  const PlotsBrowser = serverComponent(readSrc('shell/PlotsBrowserPanel.svelte'), 'shell/PlotsBrowserPanel.svelte', {
    '@lucide/svelte': makeIconsProxy(),
    '../shared/state': stateMod,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });

  stateMod.projectState.set({ ...currentState, activeHierarchy: 'MasterHier' });
  const activeEmptyHtml = render(PlotsBrowser, {
    props: {
      view: 'hierarchy',
      busy: false,
      error: '',
      page: null,
      offset: 0,
      pageSize: 25,
      hierarchyNodes: [],
      selected: null,
      onrefresh: () => {},
      onloadpage: () => {},
      onselectplot: () => {},
    },
  }).body;
  assert.doesNotMatch(activeEmptyHtml, /No hierarchy selected\./);
  assert.match(activeEmptyHtml, /MasterHier/);

  stateMod.projectState.set({ ...currentState, activeHierarchy: 'None' });
  const noneHtml = render(PlotsBrowser, {
    props: {
      view: 'hierarchy',
      busy: false,
      error: '',
      page: null,
      offset: 0,
      pageSize: 25,
      hierarchyNodes: [],
      selected: null,
      onrefresh: () => {},
      onloadpage: () => {},
      onselectplot: () => {},
    },
  }).body;
  assert.match(noneHtml, /No hierarchy selected\./);
});

test('Wave 2B (#4, #25): Back/Forward navigation history, bidirectional Map <-> FS882 focus, sidebar auto-restore, and KML open wiring', async () => {
  const uiMod = loadReactiveRuneModule('shell/shellUiController.svelte.ts', {
    './commandPalette': { buildCommandPaletteCatalog: () => [] },
    './helpSystem': { defaultHelpPort: {}, resolveContextualHelpTarget: () => '' },
    './reactiveSession.svelte': { onContextDisposed: () => {} },
  });

  // Verify exported describeNavHistoryEntry labels
  assert.equal(uiMod.describeNavHistoryEntry({ view: 'home', editorEntryForm: 'fs882' }), 'Workspace Home');
  assert.equal(
    uiMod.describeNavHistoryEntry({ view: 'fs882', editorEntryForm: 'fs882', editorPlotNumber: '00337' }),
    'FS882 (Plot 00337)'
  );
  assert.equal(
    uiMod.describeNavHistoryEntry({ view: 'fs882', editorEntryForm: 'sivi', editorPlotNumber: '00337' }),
    'SIVI (Plot 00337)'
  );
  assert.equal(uiMod.describeNavHistoryEntry({ view: 'geospatial-map', editorEntryForm: 'fs882' }), 'Map');
  assert.equal(
    uiMod.describeNavHistoryEntry({ view: 'classification-explorer', editorEntryForm: 'fs882' }),
    'SU / Hierarchy'
  );
  assert.equal(uiMod.describeNavHistoryEntry({ view: 'hierarchy', editorEntryForm: 'fs882' }), 'Hierarchy Table');

  let view = runtime.state('fs882');
  let editorPlotNumber = runtime.state('00337');
  let editorEntryForm = runtime.state('fs882');
  let projectState = runtime.state({ contextId: 'ctx-nav' });
  let transitions = 0;
  let ui;

  const dispose = runtime.effect_root(() => {
    ui = uiMod.createShellUiController({
      read: () => ({
        state: runtime.get(projectState),
        startupFailure: null,
        view: runtime.get(view),
        editorEntryForm: runtime.get(editorEntryForm),
        editorPlotNumber: runtime.get(editorPlotNumber),
        editor: undefined,
        closeState: undefined,
        selected: { plotNumber: runtime.get(editorPlotNumber) },
        page: { plots: [{ plotNumber: '00337' }, { plotNumber: '00412' }], total: 2 },
        offset: 0,
        pageSize: 25,
        profileNavigation: null,
        busy: false,
        editorBusy: false,
        companionPanelBusy: false,
        transitionWorking: false,
        operationBusy: false,
        workbenchDirty: false,
      }),
      patch: (p) => {
        if (p.view !== undefined) runtime.set(view, p.view);
        if (p.hasEditorPlotNumber) runtime.set(editorPlotNumber, p.editorPlotNumber);
        if (p.editorEntryForm !== undefined) runtime.set(editorEntryForm, p.editorEntryForm);
      },
      plotReads: { track: (p) => p, cancelAll() {} },
      stateReads: { track: (p) => p, cancelAll() {} },
      bumpPlotRequest() {},
      requestTransition: async (fn) => {
        transitions++;
        await fn('ctx-nav');
      },
      navigate() {},
      openProjectMetadata: async () => {},
      switchContext: async () => {},
      reloadPlotsAndHierarchyAfterReset: async () => {},
      reloadCurrentOffsetPlots: async () => {},
    });
  });

  try {
    ui.contextExpanded = true;
    assert.equal(ui.canGoBack, false);
    assert.equal(ui.canGoForward, false);

    // Jump from FS882 plot 00337 -> Map
    await ui.openPlotOnMap('00337');
    runtime.flush();
    assert.equal(runtime.get(view), 'geospatial-map');
    assert.equal(ui.mapFocusPlotNumber, '00337');
    assert.equal(ui.canGoBack, true);
    assert.equal(ui.backTargetLabel, 'FS882 (Plot 00337)');
    assert.equal(ui.contextExpanded, false, 'sidebar collapses on entering Map');

    // Click Back -> returns to FS882 plot 00337 and restores expanded sidebar
    await ui.goBack();
    runtime.flush();
    assert.equal(runtime.get(view), 'fs882');
    assert.equal(runtime.get(editorPlotNumber), '00337');
    assert.equal(ui.canGoBack, false);
    assert.equal(ui.canGoForward, true);
    assert.equal(ui.forwardTargetLabel, 'Map');
    assert.equal(ui.contextExpanded, true, 'sidebar restores when leaving Map');

    // Click Forward -> returns to Map
    await ui.goForward();
    runtime.flush();
    assert.equal(runtime.get(view), 'geospatial-map');
    assert.equal(ui.canGoBack, true);
    assert.equal(ui.canGoForward, false);

    // Jump from Map -> FS882 Plot 00412 via openPlotInFS882
    await ui.openPlotInFS882('00412');
    runtime.flush();
    assert.equal(runtime.get(view), 'fs882');
    assert.equal(runtime.get(editorPlotNumber), '00412');
    assert.equal(transitions >= 4, true, 'all history & plot transitions pass through requestTransition');
  } finally {
    dispose();
  }

  // Static wiring checks across router, entry host, and deferred views
  const routerSrc = readSrc('shell/ShellWorkspaceRouter.svelte');
  const entryHostSrc = readSrc('shell/ShellEntryHost.svelte');
  const deferredSrc = readSrc('shell/ShellDeferredViews.svelte');
  assert.match(routerSrc, /onGoToMap=\{\(plotNumber\) => void ui\.openPlotOnMap\(plotNumber\)\}/);
  assert.match(routerSrc, /mapFocusPlotNumber=\{ui\.mapFocusPlotNumber\}/);
  assert.match(routerSrc, /onOpenKmlFile=\{IS_WEB_READONLY \? undefined : \(path\) => LifecycleService\.OpenFileInDefaultApp\(path\)\}/);
  assert.match(entryHostSrc, /onGoToMap/);
  assert.match(deferredSrc, /focusPlotNumber=\{mapFocusPlotNumber\}/);
  assert.match(deferredSrc, /\{onOpenKmlFile\}/);
});

test('Wave 2B (#26): UserSettingsModal renders cleanly and drives Browse, Reset, Auto-Detect, Test R, and Save Settings flows', async () => {
  const icons = makeIconsProxy();
  const Modal = serverComponent(readSrc('shell/UserSettingsModal.svelte'), 'shell/UserSettingsModal.svelte', {
    '@lucide/svelte': icons,
    '../../bindings/github.com/boostao/vpro/app': { LifecycleService: {} },
    '../shared/ModalDialogTrap.svelte': { default: () => {} },
    '../shared/readRequests': loadTypeScript('shared/readRequests.ts'),
    './notificationService.svelte': { notifications: { success() {} } },
  });

  const html = render(Modal, {
    props: {
      open: true,
      onclose: () => {},
    },
  }).body;
  assert.match(html, /data-user-settings-modal/);
  assert.match(html, /data-settings-datadir-section/);
  assert.match(html, /data-settings-rscript-section/);
  assert.match(html, /data-settings-browse-datadir/);
  assert.match(html, /data-settings-detect-r/);
  assert.match(html, /data-settings-test-r/);
  assert.match(html, /data-settings-save/);

  // Behavioral tests via componentFunctions
  const savedCallbacks = [];
  const notifSuccess = [];
  const readsMod = loadTypeScript('shared/readRequests.ts');
  const ctx = componentFunctions(
    'UserSettingsModal.svelte',
    ['applySettings', 'loadSettings', 'handleBrowseDataDir', 'handleResetDataDir', 'handleDetectRscript', 'handleTestRscript', 'handleSave'],
    {
      settings: null,
      draftDataDir: '',
      draftRscriptPath: '',
      detectedRPath: '',
      loading: false,
      saving: false,
      browsing: false,
      detectingR: false,
      testingR: false,
      busy: false,
      error: '',
      savedNotice: '',
      rTestResult: null,
      loadGen: 0,
      reads: new readsMod.ReadRequests(),
      trackIfCancellable: readsMod.trackIfCancellable,
      formatError: readsMod.formatError,
      notifications: { success: (...args) => notifSuccess.push(args) },
      onSaved: (s) => savedCallbacks.push(s),
      port: {
        getUserSettings: async () => ({
          dataDir: '',
          effectiveDataDir: '/home/user/.local/share/vpro',
          defaultDataDir: '/home/user/.local/share/vpro',
          rscriptPath: '',
          detectedRscriptPath: '',
          restartRequired: false,
        }),
        detectRscriptPath: async () => '/usr/bin/Rscript',
        chooseDirectory: async () => '/mnt/bec/vpro-data',
        testRscriptPath: async (p) =>
          p === '/bad/Rscript'
            ? { ok: false, resolvedPath: p, version: '', message: 'File not found' }
            : { ok: true, resolvedPath: p || '/usr/bin/Rscript', version: 'R version 4.4.2', message: '' },
        saveUserSettings: async (dataDir, rscriptPath) => ({
          dataDir,
          effectiveDataDir: '/home/user/.local/share/vpro',
          defaultDataDir: '/home/user/.local/share/vpro',
          rscriptPath,
          detectedRscriptPath: '/usr/bin/Rscript',
          restartRequired: Boolean(dataDir),
        }),
      },
    }
  );

  await ctx.actions.loadSettings();
  assert.equal(ctx.detectedRPath, '/usr/bin/Rscript');
  assert.equal(ctx.error, '');

  await ctx.actions.handleBrowseDataDir();
  assert.equal(ctx.draftDataDir, '/mnt/bec/vpro-data');

  await ctx.actions.handleDetectRscript();
  assert.equal(ctx.draftRscriptPath, '/usr/bin/Rscript');

  await ctx.actions.handleTestRscript();
  assert.equal(ctx.rTestResult.ok, true);
  assert.equal(ctx.rTestResult.version, 'R version 4.4.2');

  ctx.draftRscriptPath = '/bad/Rscript';
  await ctx.actions.handleTestRscript();
  assert.equal(ctx.rTestResult.ok, false);
  assert.equal(ctx.rTestResult.message, 'File not found');

  ctx.draftRscriptPath = '/usr/bin/Rscript';
  await ctx.actions.handleSave({ preventDefault() {} });
  assert.match(ctx.savedNotice, /Restart VPro/);
  assert.equal(savedCallbacks.length, 1);
  assert.equal(notifSuccess.length, 1);

  ctx.actions.handleResetDataDir();
  assert.equal(ctx.draftDataDir, '');
});

test('Wave 2B (#30): ShellOverlays mounts UserSettingsModal + FeedbackModal and AboutVProModal exposes universal Feedback/Issue Tracker via openExternalUrl', async () => {
  const overlaysSrc = readSrc('shell/ShellOverlays.svelte');
  assert.match(overlaysSrc, /import\('\.\/UserSettingsModal\.svelte'\)/);
  assert.match(overlaysSrc, /import\('\.\.\/shared\/FeedbackModal\.svelte'\)/);
  assert.match(overlaysSrc, /activeView:\s*view/);
  assert.match(overlaysSrc, /os:\s*aboutWithPlatform\?\.os/);
  assert.match(overlaysSrc, /arch:\s*aboutWithPlatform\?\.arch/);
  assert.match(overlaysSrc, /recentErrorCount/);
  assert.match(overlaysSrc, /forbiddenTokens:/);

  // AboutVProModal must NEVER use raw <a target="_blank"> to GitHub issues
  const aboutSrc = readSrc('help/AboutVProModal.svelte');
  assert.doesNotMatch(aboutSrc, /<a\b[^>]*target="_blank"/);
  assert.match(aboutSrc, /openExternalUrl/);

  // Test openGitHubIssues calls onOpenUrl with prefilled GitHub URL
  const openedUrls = [];
  const fbLinkMod = loadTypeScript('shared/feedbackLink.ts');
  const aboutCtx = componentFunctions('AboutVProModal.svelte', ['openGitHubIssues'], {
    about: {
      productName: 'VPro',
      appVersion: '2.0.0',
      buildMode: 'release',
      schemaVersion: 'VP08',
      os: 'linux',
      arch: 'amd64',
    },
    buildFeedbackPayload: fbLinkMod.buildFeedbackPayload,
    GITHUB_ISSUES_CHOOSE_URL: fbLinkMod.GITHUB_ISSUES_CHOOSE_URL,
    onOpenUrl: async (url) => {
      openedUrls.push(url);
      return true;
    },
    openExternalUrl: async () => true,
  });
  await aboutCtx.actions.openGitHubIssues();
  assert.equal(openedUrls.length, 1);
  assert.match(openedUrls[0], /^https:\/\/github\.com\/Boostao\/vpro\/issues\/new\?/);

  // Verify Feedback & Issue Tracker section is ALWAYS shown for dev, alpha, AND release build modes
  for (const mode of ['dev', 'alpha', 'release']) {
    assert.match(
      aboutSrc,
      /data-about-feedback-section/,
      'data-about-feedback-section must live outside buildMode === alpha gate'
    );
    const feedbackIdx = aboutSrc.indexOf('data-about-feedback-section');
    const alphaGateIdx = aboutSrc.indexOf("{#if about.buildMode === 'alpha'}");
    assert.ok(feedbackIdx > 0 && alphaGateIdx > feedbackIdx, `Feedback section must render unconditionally for ${mode}`);
  }
});

test('Wave 2B (#28): CommandPalette emits 1 clean FS882 entry per plot (zero [2-Page]), unlocks Metadata, adds Settings & Feedback, and scrolls highlighted item into view', () => {
  const paletteMod = loadTypeScript('shell/commandPalette.ts');
  const catalog = paletteMod.buildCommandPaletteCatalog({
    plots: [
      { plotNumber: '00337', siteUnit: '01', zone: 'CWH', subZone: 'vm1', location: 'Coast' },
      { plotNumber: '00412', siteUnit: '05', zone: 'ICH', subZone: 'mw2', location: 'Interior' },
    ],
    projects: [{ name: 'Sample', path: '/data/Sample.db', file: 'Sample.db', version: 'VP08', compatible: true, active: true }],
    sus: [],
    selectedPlotNumber: '00337',
    activeSU: 'None',
    metadataAvailable: true,
    siviAvailable: true,
    newSiviAvailable: true,
  });

  const plotItems = catalog.filter((item) => item.category === 'plots');
  assert.equal(plotItems.length, 2, 'exactly 1 clean FS882 entry per plot');
  for (const item of plotItems) {
    assert.doesNotMatch(item.title, /2-Page/i);
    assert.equal(item.action.kind, 'open-plot-fs882');
  }
  assert.ok(catalog.some((i) => i.action.kind === 'open-settings'), 'Command palette includes Settings');
  assert.ok(catalog.some((i) => i.action.kind === 'open-feedback'), 'Command palette includes Feedback');
  const metaItem = catalog.find((i) => i.action.kind === 'open-metadata');
  assert.ok(metaItem && !metaItem.disabled, 'Project Metadata is unlocked when metadataAvailable is true');

  const paletteSrc = readSrc('shell/CommandPalette.svelte');
  assert.match(paletteSrc, /scrollIntoView(?:\?\.)?\(\{\s*block:\s*'nearest'\s*\}\)/);
});

test('Wave 2B (#28): Navigation.svelte supports WAI-ARIA ArrowDown/ArrowUp/ArrowLeft/ArrowRight/Home/End/Escape keyboard traversal', async () => {
  let focusedItem = null;
  const items = [
    { disabled: false, focus: () => (focusedItem = 'item-0') },
    { disabled: true, focus: () => (focusedItem = 'item-1-disabled') },
    { disabled: false, focus: () => (focusedItem = 'item-2') },
  ];
  const topButtons = [
    { tagName: 'SUMMARY', parentElement: null, focus: () => (focusedItem = 'top-0') },
    { tagName: 'BUTTON', disabled: false, parentElement: null, focus: () => (focusedItem = 'top-1') },
    { tagName: 'BUTTON', disabled: false, parentElement: null, focus: () => (focusedItem = 'top-2') },
  ];
  const detailsEl = {
    tagName: 'DETAILS',
    getAttribute: (k) => (k === 'data-nav-group' ? 'Forms' : null),
    querySelector: () => topButtons[0],
    querySelectorAll: () => items.filter((i) => !i.disabled),
  };
  topButtons[0].parentElement = detailsEl;
  const contentEl = { parentElement: detailsEl };

  const fakeNav = {
    children: [detailsEl, topButtons[1], topButtons[2]],
    querySelectorAll: () => topButtons,
    querySelector: () => detailsEl,
  };

  let activeEl = items[0];
  const ctx = componentFunctions(
    'Navigation.svelte',
    [
      'closeMenu',
      'getTopLevelTriggers',
      'getEnabledMenuItems',
      'openAndFocusMenuItem',
      'moveTopLevelFocus',
      'handleTopTriggerKeydown',
      'handleMenuContentKeydown',
    ],
    {
      openMenu: null,
      navigation: fakeNav,
      tick: async () => {},
      document: {
        get activeElement() {
          return activeEl;
        },
      },
    }
  );

  // ArrowDown on closed dropdown trigger opens menu and focuses first enabled item
  let prevented = false;
  ctx.actions.handleTopTriggerKeydown(
    { key: 'ArrowDown', currentTarget: topButtons[0], preventDefault: () => (prevented = true) },
    'Forms'
  );
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(prevented, true);
  assert.equal(ctx.openMenu, 'Forms');
  assert.equal(focusedItem, 'item-0');

  // ArrowDown inside menu skips disabled item-1 and moves from item-0 to item-2
  activeEl = items[0];
  ctx.actions.handleMenuContentKeydown({ key: 'ArrowDown', currentTarget: contentEl, preventDefault() {} }, 'Forms');
  assert.equal(focusedItem, 'item-2');

  // Home moves to first enabled item
  activeEl = items[2];
  ctx.actions.handleMenuContentKeydown({ key: 'Home', currentTarget: contentEl, preventDefault() {} }, 'Forms');
  assert.equal(focusedItem, 'item-0');

  // End moves to last enabled item
  activeEl = items[0];
  ctx.actions.handleMenuContentKeydown({ key: 'End', currentTarget: contentEl, preventDefault() {} }, 'Forms');
  assert.equal(focusedItem, 'item-2');

  // Escape closes menu and returns focus to top trigger
  ctx.actions.handleMenuContentKeydown({ key: 'Escape', currentTarget: contentEl, preventDefault() {} }, 'Forms');
  assert.equal(ctx.openMenu, null);
  assert.equal(focusedItem, 'top-0');

  // ArrowRight hops from top-0 to top-1
  ctx.actions.handleTopTriggerKeydown(
    { key: 'ArrowRight', currentTarget: topButtons[0], preventDefault() {} },
    'Forms'
  );
  assert.equal(focusedItem, 'top-1');
});

test('Wave 2B (Perf & Tree-Shaking): shellPlotOps uses single-RPC ListPlotCatalog, CopyPlot, and ListAllPlotNumbers; Vite config & dead-code cleanup verified', async () => {
  const readsMod = loadTypeScript('shared/readRequests.ts');
  const plotOps = loadTypeScript('shell/shellPlotOps.ts', {
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './notificationService.svelte': { notifications: { success() {} } },
  });

  // 1. runScopedPlotCatalogRefresh calls single ContextService.ListPlotCatalog(ctxId, 2000)
  let catalogCalls = 0;
  let legacyListPlotsCalls = 0;
  let resolvedRows = [];
  await plotOps.runScopedPlotCatalogRefresh({
    expectedContextId: 'ctx-fast',
    currentPage: { plots: [{ plotNumber: '00001' }], total: 500 },
    offset: 0,
    force: true,
    scopedCatalogKey: '',
    hasCatalogRows: false,
    profileNavigation: null,
    getState: () => ({ contextId: 'ctx-fast', activeProject: 'Proj', activeSU: 'None' }),
    nextRequestId: () => 1,
    isCurrentRequest: () => true,
    catalogPlotReads: new readsMod.ReadRequests(),
    contextService: {
      ListPlotCatalog: async (ctxId, limit) => {
        catalogCalls++;
        assert.equal(ctxId, 'ctx-fast');
        assert.equal(limit, 2000);
        return { plots: [{ plotNumber: '00001' }, { plotNumber: '00002' }], total: 2 };
      },
      ListPlots: async () => {
        legacyListPlotsCalls++;
        return { plots: [], total: 0 };
      },
      ListCreatedSIVIPlots: async () => [],
    },
    onCreatedSiviPlots: () => {},
    onCatalogResolved: (rows) => {
      resolvedRows = rows;
    },
  });
  assert.equal(catalogCalls, 1);
  assert.equal(legacyListPlotsCalls, 0);
  assert.equal(resolvedRows.length, 2);

  // 2. runCopyPlotToNewNumber calls single atomic ContextService.CopyPlot
  let copyCalls = 0;
  let selectedTarget = '';
  await plotOps.runCopyPlotToNewNumber({
    sourcePlot: '00001',
    rawTargetPlot: '00999',
    isBusy: false,
    hasUnsavedEdits: false,
    contextId: 'ctx-fast',
    allAvailablePlots: [{ plotNumber: '00001' }],
    contextService: {
      CopyPlot: async (ctxId, src, dst) => {
        copyCalls++;
        assert.equal(ctxId, 'ctx-fast');
        assert.equal(src, '00001');
        assert.equal(dst, '00999');
        return { plotNumber: '00999', zone: 'CWH', subZone: 'vm1', siteSeries: '01' };
      },
      GetPlot: async () => assert.fail('must not fall back to N+1 GetPlot when CopyPlot exists'),
    },
    reloadAndSelect: async (target) => {
      selectedTarget = target;
    },
  });
  assert.equal(copyCalls, 1);
  assert.equal(selectedTarget, '00999');

  // 3. collectAllProjectPlotNumbers calls ContextService.ListAllPlotNumbers
  let listAllCalls = 0;
  const nums = await plotOps.collectAllProjectPlotNumbers(
    'ctx-fast',
    { GetDatasheetPage: async () => assert.fail('must not scan datasheet when ListAllPlotNumbers exists') },
    [],
    {
      ListAllPlotNumbers: async (ctxId) => {
        listAllCalls++;
        assert.equal(ctxId, 'ctx-fast');
        return ['00001', '00002', '00999'];
      },
    }
  );
  assert.equal(listAllCalls, 1);
  assert.deepEqual(nums, ['00001', '00002', '00999']);

  // 4. Vite compile-time tree-shaking guard & dead-code removal
  const viteConfig = fs.readFileSync(path.resolve(__dirname, '..', 'vite.config.ts'), 'utf8');
  assert.match(viteConfig, /__VPRO_WEB_READONLY__:\s*false/);

  const workspaceCss = readSrc('styles/vpro-workspace.css');
  const responsiveCss = readSrc('styles/vpro-responsive.css');
  assert.doesNotMatch(workspaceCss, /\.inspector-collapsed|\.detail-header-row|\.workspace > \.detail/);
  assert.doesNotMatch(responsiveCss, /\.workspace > \.detail/);
  assert.doesNotMatch(readSrc('shell/PlotsBrowserPanel.svelte'), /region === 'detail'|data-plot-inspector/);
  assert.doesNotMatch(readSrc('shell/WorkspaceStatusBanners.svelte'), /showUnreadWhatsNewBanner|ondismisswhatsnew/);
  assert.doesNotMatch(readSrc('shell/ShellWorkspaceRouter.svelte'), /startupFailed=\{true\}/);
});

test('Wave 2B (Shortcut Parity): global keyboard shortcuts (Ctrl+B, Ctrl+,, Alt+[, Alt+], Alt+M) work and stay in sync with docs-src/shortcuts.json', () => {
  const stateMod = loadTypeScript('shared/state.ts');
  const readsMod = loadTypeScript('shared/readRequests.ts');
  const closeMod = loadTypeScript('shell/closeLifecycle.ts');
  const lifecycle = loadTypeScript('shell/shellLifecycleOps.ts', {
    '../classification/projectPlotProfileReview': {
      profileNavigationPage: () => ({ plots: [], total: 0 }),
      validateProfileNavigation: (x) => x,
    },
    '../shared/readRequests': readsMod,
    '../shared/state': stateMod,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './closeLifecycle': closeMod,
    './reactiveSession.svelte': { onContextDisposed: () => {} },
    './shellPlotOps': { runFindScopedPlotOp: async () => {} },
  });

  const actions = [];
  const ui = {
    tourOpen: false,
    commandPaletteOpen: false,
    helpDrawerOpen: false,
    shortcutsModalOpen: false,
    whatsNewModalOpen: false,
    aboutModalOpen: false,
    userSetupOpen: false,
    userSettingsOpen: false,
    feedbackModalOpen: false,
    authSignInOpen: false,
    resetSampleConfirmOpen: false,
    newSiviModalOpen: false,
    notificationDrawerOpen: false,
    canGoBack: true,
    canGoForward: true,
    hasBlockingModalOpen: () => false,
    toggleContextSidebar: () => actions.push('toggle-sidebar'),
    goBack: () => actions.push('go-back'),
    goForward: () => actions.push('go-forward'),
    openContextualHelp: () => actions.push('help'),
  };
  const snap = () => ({
    startupFailure: null,
    closeRequest: '',
    pendingTransition: null,
    ui,
    navigate: (v) => actions.push(`nav:${v}`),
  });

  const fire = (overrides) => {
    let prevented = false;
    lifecycle.runGlobalHelpKeydownOp(snap, {
      key: '',
      code: '',
      ctrlKey: false,
      metaKey: false,
      altKey: false,
      shiftKey: false,
      target: null,
      preventDefault: () => (prevented = true),
      ...overrides,
    });
    return prevented;
  };

  assert.equal(fire({ ctrlKey: true, key: 'b' }), true);
  assert.equal(fire({ ctrlKey: true, key: ',' }), true);
  assert.equal(ui.userSettingsOpen, true);
  ui.userSettingsOpen = false;
  assert.equal(fire({ altKey: true, key: '[', code: 'BracketLeft' }), true);
  assert.equal(fire({ altKey: true, key: ']', code: 'BracketRight' }), true);
  assert.equal(fire({ altKey: true, key: 'm' }), true);
  assert.deepEqual(actions, ['toggle-sidebar', 'go-back', 'go-forward', 'nav:geospatial-map']);

  // Verify docs-src/shortcuts.json integrity & parity with actual frontend handlers
  const shortcutsJson = JSON.parse(fs.readFileSync(path.join(REPO_ROOT, 'docs-src', 'shortcuts.json'), 'utf8'));
  assert.equal(shortcutsJson[4]?.keys, 'Ctrl+S', 'docs-src/shortcuts.json[4] must remain Ctrl+S');

  const collectSrc = (dir) => {
    const chunks = [];
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) chunks.push(collectSrc(full));
      else if (/\.(svelte|ts)$/.test(entry.name)) chunks.push(fs.readFileSync(full, 'utf8'));
    }
    return chunks.join('\n');
  };
  const allSrc = collectSrc(FE_SRC);

  // Every documented shortcut in docs-src/shortcuts.json must map to a real handler in app/frontend/src/
  const keyChecks = [
    [/^F1$/, /key === 'F1'/],
    [/\?|Ctrl\+\//, /key === '\?'|key === '\/'/],
    [/^Enter$/, /key === 'Enter'/],
    [/^Shift\+Enter$/, /shiftKey/],
    [/^Ctrl\+S$/, /keyLower === 's'|key\.toLowerCase\(\) === 's'|key === 's'/],
    [/^Ctrl\+F$/, /key\.toLowerCase\(\) === 'f'|key === 'f'/],
    [/^Esc$/, /key === 'Escape'/],
    [/^Ctrl\+K$/, /keyLower === 'k'/],
    [/^Alt\+P$/, /key\.toLowerCase\(\) === 'p'|key === 'p'/],
    [/^Ctrl\+B$/, /keyLower === 'b'/],
    [/Alt\+\[.*Alt\+\]/, /BracketLeft/],
    [/^Alt\+M$/, /keyLower === 'm'/],
    [/^Ctrl\+,$/, /key === ','/],
    [/Alt\+Left.*Alt\+Right/, /ArrowLeft/],
    [/^Ctrl\+G$/, /keyLower === 'g'|key\.toLowerCase\(\) === 'g'|key === 'g'/],
    [/Alt\+1/, /altKey/],
    [/Arrow Keys/, /ArrowDown/],
    [/^\/$/, /key === '\/'/],
  ];

  for (const entry of shortcutsJson) {
    const matched = keyChecks.find(([labelRe]) => labelRe.test(entry.keys));
    assert.ok(matched, `No parity handler mapping registered for documented shortcut "${entry.keys}"`);
    assert.match(allSrc, matched[1], `Documented shortcut "${entry.keys}" is missing an implementation handler in src/`);
  }

  // Also explicitly assert all Wave 2B global shortcuts exist in shellLifecycleOps.ts
  const lifecycleSrc = readSrc('shell/shellLifecycleOps.ts');
  for (const re of [/keyLower === 'b'/, /key === ','/, /BracketLeft/, /BracketRight/, /keyLower === 'm'/, /keyLower === 'k'/]) {
    assert.match(lifecycleSrc, re, `shellLifecycleOps.ts must handle ${re}`);
  }
});
