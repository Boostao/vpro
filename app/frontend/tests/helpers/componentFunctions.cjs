const assert = require('node:assert/strict');
const vm = require('node:vm');
const { existsSync, readdirSync } = require('node:fs');
const path = require('node:path');
const { SRC_ROOT, readSrc } = require('./srcResolver.cjs');
const { loadTypeScript, noopNotificationsStub, serverReads } = require('./moduleLoader.cjs');
const { createFs882VmDefaults } = require('./fs882VmDefaults.cjs');
const { runFs882TestActions } = require('./fs882VmRunner.cjs');
const { getTwoPageDeps, attachTwoPageReadersVm } = require('./twoPageReadersVm.cjs');
const { attachLongVegTitleStatsVm } = require('./longVegVm.cjs');

let cachedTs = null;
function getTs() {
  if (!cachedTs) cachedTs = require('typescript');
  return cachedTs;
}

const LEGACY_CONTEXT_BUSY_FLAGS = [
  'archivePublicationBusy',
  'vegetationPublicationBusy',
  'lifeformPublicationBusy',
  'summaryPublicationBusy',
  'projectReportBusy',
  'twoPageVegetationBusy',
  'twoPageSoilBusy',
  'pictureCreationBusy',
  'pictureLifecycleBusy',
  'summaryPreferenceBusy',
  'summaryFieldListBusy',
  'summaryEnvironmentalBusy',
  'externalSUEnvironmentBusy',
];

const TWO_PAGE_READER_NAMES = new Set([
  'openProfiling', 'returnFromProfiling',
  'openProjectMetadata', 'returnFromProjectMetadata',
  'openEnvironmentTable', 'returnFromEnvironmentTable',
  'openVegetationTable', 'returnFromVegetationTable',
  'openGoogleEarth', 'returnFromGoogleEarth',
  'openAudit', 'returnFromAudit',
  'openExternalTransfer', 'returnFromExternalTransfer',
]);

const APP_DELEGATED_NAMES = new Set([
  'copyPlotToNewNumber',
  'removePlotFromProject',
  'collectAllProjectPlotNumbers',
  'extractDatasheetPlotSummaries',
  'refreshScopedPlotCatalog',
]);

let cachedFs882Helpers = null;
let cachedAppVmModules = null;
let cachedSidebarOps = null;
let cachedHubOps = null;

function loadFs882HelperExports() {
  if (cachedFs882Helpers) return cachedFs882Helpers;
  const entryDir = path.join(SRC_ROOT, 'entry');
  if (!existsSync(entryDir)) return {};
  const merged = {};
  const evalCache = new Map();
  for (const name of readdirSync(entryDir).sort()) {
    if (name.startsWith('fs882Form') && name.endsWith('.ts') && !name.endsWith('.svelte.ts')) {
      try {
        Object.assign(merged, loadTypeScript(path.join(entryDir, name), {}, {}, evalCache));
      } catch {}
    }
  }
  cachedFs882Helpers = merged;
  return merged;
}

function getAppVmModules() {
  if (cachedAppVmModules) return cachedAppVmModules;
  const noopSub = () => () => {};
  const noopSession = () => ({
    view: () => ({ busy: false, blocked: false, closeBlocked: false }),
    held: () => false,
    subscribe: noopSub,
  });
  const opGuardMod = loadTypeScript('shell/operationGuard.svelte.ts', {
    './externalSUEnvironment': { subscribeExternalSUEnvironmentActivity: noopSub },
    './twoPageSoilActivity': { subscribeTwoPageSoilActivity: noopSub },
    './twoPageVegetationActivity': { subscribeTwoPageVegetationActivity: noopSub },
    './tableCSVArchiveExport': { tableCSVArchivePublicationSession: noopSession },
    './pictureCreationActivity': { subscribePictureCreationActivity: noopSub },
    './pictureLifecycleActivity': { subscribePictureLifecycleActivity: noopSub },
    './lifeformWorkbook': { lifeformWorkbookPublicationSession: noopSession },
    './longVegetationProjectWorkspaces': { projectReportWorkspace: noopSession },
    './siteUnitSummaryExtendedWorkbook': { extendedSummaryWorkbookPublicationSession: noopSession },
    './siteUnitSummaryWorkbook': { siteUnitSummaryWorkbookPublicationSession: noopSession },
    './subzoneMatrixReport': { matrixPublicationSession: noopSession },
    './summaryVegetationEnvironmentalDesktop': { summaryEnvironmentalEnabled: false, summaryEnvironmentalDesktop: {} },
    './summaryVegetationFieldListDesktop': { summaryVegetationFieldListDesktop: { enabled: false } },
    './summaryVegetationPreferences': { summaryVegetationPreferenceSession: null },
    './summaryVegetationPresentationPreferences': { summaryVegetationPresentationPreferenceSession: null },
    './summaryVegetationQualityPreferences': { summaryVegetationQualityPreferenceSession: null },
    './summaryVegetationWorkbook': { summaryVegetationWorkbookSession: noopSession },
    './vegetationWorkbook': { vegetationWorkbookPublicationSession: noopSession },
  });
  const closeMod = loadTypeScript('shell/closeLifecycle.ts');
  const plotOpsMod = loadTypeScript('shell/shellPlotOps.ts');
  const lifecycleMod = loadTypeScript('shell/shellLifecycleOps.ts', {
    './operationGuard.svelte': opGuardMod,
  });
  cachedAppVmModules = { ...closeMod, ...opGuardMod, ...plotOpsMod, ...lifecycleMod };
  return cachedAppVmModules;
}

function createAppVmDefaults() {
  return {
    ...getAppVmModules(),
    pageSize: 25,
    request: 0,
    hierarchyRequest: 0,
    stateRequest: 0,
    lastPushedError: '',
    pausedByGuard: false,
    busy: false,
    error: '',
    view: 'plots',
    editorEntryForm: 'fs882',
    editorPlotNumber: undefined,
    explicitNewPlot: false,
    editor: undefined,
    editorBusy: false,
    localEditorBusy: false,
    companionPanelBusy: false,
    editorInitializing: false,
    workbenchDirtyLabel: '',
    selected: null,
    page: null,
    offset: 0,
    hierarchyNodes: [],
    profileNavigation: null,
    standaloneMetadataPlot: '',
    startupFailure: null,
    closeRequest: '',
    closeWorking: false,
    closeError: '',
    pendingTransition: null,
    transitionWorking: false,
    transitionError: '',
    plotFindQuery: '',
    plotFindError: '',
    plotFindResult: null,
    allAvailablePlots: [],
    $projectState: null,
    tick: async () => {},
    LifecycleService: {},
    ContextService: {},
    plotReads: new serverReads.ReadRequests(),
    hierarchyReads: new serverReads.ReadRequests(),
    stateReads: new serverReads.ReadRequests(),
    ui: undefined,
  };
}

function attachDefaultAppOperationGuard(context, values) {
  if (values && Object.prototype.hasOwnProperty.call(values, 'operationGuard') && values.operationGuard) {
    return;
  }
  const guard = context.createOperationGuard();
  context.registerCoreOperationGuards(guard, {
    shellBusy: () => Boolean(context.busy),
    localEditor: () => ({
      busy: Boolean(context.editorBusy || context.localEditorBusy),
      dirty: Boolean(context.workbenchDirtyLabel),
    }),
    companionPanel: () => ({
      busy: Boolean(context.companionPanelBusy),
      dirty: Boolean(context.standaloneMetadataPlot && context.standaloneMetadataEditor?.hasUnsavedChanges?.()),
    }),
    editorInit: () => Boolean(context.editorInitializing),
    transitionDialog: () => Boolean(context.transitionWorking || context.pendingTransition !== null),
    closeDialog: () => Boolean(context.closeRequest),
  });
  guard.register(
    'legacy-vm-flags',
    () => ({ busy: LEGACY_CONTEXT_BUSY_FLAGS.some((flag) => Boolean(context[flag])) }),
    { publicationOnly: true }
  );
  context.operationGuard = guard;
}

function attachDefaultAppUiProxy(context, values) {
  if (Object.prototype.hasOwnProperty.call(values, 'ui') && values.ui) return;
  context.ui = new Proxy(
    {
      hasBlockingModalOpen() {
        return Boolean(
          context.commandPaletteOpen ||
            context.notificationDrawerOpen ||
            context.shortcutsModalOpen ||
            context.whatsNewModalOpen ||
            context.aboutModalOpen ||
            context.tourOpen ||
            context.resetSampleConfirmOpen ||
            context.userSetupOpen
        );
      },
      cancelCatalogReads() {
        context.catalogPlotRequest = (context.catalogPlotRequest ?? 0) + 1;
        context.catalogPlotReads?.cancelAll?.();
      },
      clearCatalogCaches() {
        context.scopedCatalogKey = '';
        context.scopedPlotCatalogRows = [];
        context.dynamicPalettePlotRows = [];
        context.createdSiviPlots = [];
      },
    },
    {
      get(target, prop) {
        if (prop in context) return context[prop];
        return target[prop];
      },
      set(_target, prop, value) {
        context[prop] = value;
        return true;
      },
    }
  );
}

function attachDefaultLongVegBridge(context, values) {
  if (Object.prototype.hasOwnProperty.call(values, 'bridge')) return;
  let lastPubKey = '';
  context.bridge = {
    get projectActive() { return Boolean(context.projectActive); },
    get workbookBarrier() { return Boolean(context.workbookBarrier); },
    get preferenceBarrier() { return Boolean(context.preferenceBarrier); },
    get sharedPreferenceBarrier() { return Boolean(context.sharedPreferenceBarrier); },
    cancelLoads() {
      context.preferences?.cancelLoad?.();
      context.statistics?.cancelLoad?.();
    },
    syncWorkbook() {
      const p = context.workbookSession?.view?.();
      if (!p) { lastPubKey = ''; return; }
      const key = p.outcome
        ? `outcome:${p.outcome.status}:${p.requestedDestination}:${p.outcome.path}:${p.outcome.sha256}:${p.error ?? ''}`
        : p.error
          ? `error:${p.error}:${p.requestedDestination}`
          : '';
      if (!key || key === lastPubKey) return;
      lastPubKey = key;
      const ctxTag =
        (typeof context.project === 'string' && context.project) ||
        (typeof context.effectiveHierarchy === 'string' && context.effectiveHierarchy !== 'None' ? context.effectiveHierarchy : undefined) ||
        (typeof context.hierarchy === 'string' && context.hierarchy && context.hierarchy !== 'None' ? context.hierarchy : undefined);
      const opts = { category: 'reports', source: 'Long Vegetation', contextTag: ctxTag };
      if (p.outcome?.status === 'published' && !p.error) {
        context.notifications.success('Long Vegetation workbook exported', p.outcome.path || p.requestedDestination || context.destination, opts);
      } else if (p.error || p.outcome) {
        context.notifications.error('Long Vegetation workbook export failed', p.error || `Publication ${p.outcome?.status ?? 'failed'} for ${p.requestedDestination || context.destination}`, opts);
      }
    },
    syncProject() {},
  };
}

function buildAppDelegatedBindings(names) {
  return names
    .filter((n) => APP_DELEGATED_NAMES.has(n))
    .map((n) => {
      if (n === 'extractDatasheetPlotSummaries') return '';
      if (n === 'collectAllProjectPlotNumbers') {
        return `function collectAllProjectPlotNumbers(cid) { return __collectAllProjectPlotNumbers(cid, typeof DatasheetService !== 'undefined' ? DatasheetService : undefined, allAvailablePlots ?? [], typeof ContextService !== 'undefined' ? ContextService : undefined); }`;
      }
      if (n === 'refreshScopedPlotCatalog') {
        return `async function refreshScopedPlotCatalog(expectedContextId, currentPage, force = false) {
          await runScopedPlotCatalogRefresh({
            expectedContextId,
            currentPage,
            offset: offset ?? 0,
            force,
            scopedCatalogKey: scopedCatalogKey ?? '',
            hasCatalogRows: (scopedPlotCatalogRows?.length ?? 0) > 0,
            profileNavigation: profileNavigation ?? null,
            getState: () => $projectState,
            nextRequestId: () => ++catalogPlotRequest,
            isCurrentRequest: (id) => id === catalogPlotRequest,
            catalogPlotReads: catalogPlotReads ?? { cancelAll() {}, track: (p) => p },
            contextService: ContextService,
            onCreatedSiviPlots: (rows) => { createdSiviPlots = rows; },
            onCatalogResolved: (rows, key) => { scopedPlotCatalogRows = rows; scopedCatalogKey = key; },
          });
        }`;
      }
      if (n === 'copyPlotToNewNumber') {
        return `async function copyPlotToNewNumber(sourcePlot, rawTargetPlot) {
          await runCopyPlotToNewNumber({
            sourcePlot,
            rawTargetPlot,
            isBusy: operationGuard.isBusy(),
            hasUnsavedEdits: Boolean(editor?.getCloseState?.()?.unsaved || workbenchDirtyLabel),
            contextId: $projectState?.contextId,
            allAvailablePlots: allAvailablePlots ?? [],
            contextService: ContextService,
            reloadAndSelect: async (targetPlot, fallbackSummary) => {
              scopedCatalogKey = '';
              await loadPlots(offset ?? 0);
              selected = fallbackSummary;
            },
            notify: notifications,
          });
        }`;
      }
      if (n === 'removePlotFromProject') {
        return `async function removePlotFromProject(sourcePlot, rawCleanProjectName) {
          await runRemovePlotFromProject({
            sourcePlot,
            rawCleanProjectName,
            isBusy: operationGuard.isBusy(),
            hasUnsavedEdits: Boolean(editor?.getCloseState?.()?.unsaved || workbenchDirtyLabel),
            contextId: $projectState?.contextId,
            createdSiviPlots: createdSiviPlots ?? [],
            allAvailablePlots: allAvailablePlots ?? [],
            contextService: ContextService,
            datasheetService: typeof DatasheetService !== 'undefined' ? DatasheetService : undefined,
            onUndoneSivi: async (p) => {
              createdSiviPlots = (createdSiviPlots ?? []).filter((e) => e.plotNumber !== p);
              scopedCatalogKey = '';
              await loadPlots(offset ?? 0);
            },
            onSplinterSwitched: async (res) => {
              if (res?.state && typeof projectState?.set === 'function') projectState.set(res.state);
              await refresh();
            },
            notify: notifications,
          });
        }`;
      }
      return '';
    })
    .filter(Boolean)
    .join('\n');
}

const cachedParsedComponentScripts = new Map();

function getParsedComponentScript(filename, baseName) {
  const cached = cachedParsedComponentScripts.get(filename);
  if (cached) return cached;
  const ts = getTs();
  const source = readSrc(filename);
  const script = source.match(/<script lang="ts">([\s\S]*?)<\/script>/)[1];
  const ast = ts.createSourceFile(baseName + '.ts', script, ts.ScriptTarget.Latest, true);
  const allDecls = ast.statements.filter((node) => ts.isFunctionDeclaration(node) && node.name);
  const parsed = { ast, allDecls };
  cachedParsedComponentScripts.set(filename, parsed);
  return parsed;
}

function componentFunctions(filename, names, values = {}) {
  const baseName = path.basename(String(filename));

  if (baseName === 'FS882Form.svelte') {
    const fs882Helpers = loadFs882HelperExports();
    const fs882VmDefaults = createFs882VmDefaults(loadTypeScript, serverReads, fs882Helpers, names);
    const context = vm.createContext({
      exports: {},
      $state: Object.assign((v) => v, { raw: (v) => v, snapshot: (v) => v }),
      notifications: noopNotificationsStub.notifications,
      formatError: serverReads.formatError,
      trackIfCancellable: serverReads.trackIfCancellable,
      ...fs882Helpers,
      ...fs882VmDefaults,
      twoPageSoilBusy: false,
      twoPageSoilBlocked: false,
      ordinarySoilUnavailable: null,
      historicalSoilUnavailable: null,
      twoPageVegetationBusy: false,
      twoPageVegetationBlocked: false,
      ordinaryVegetationUnavailable: null,
      ...values,
    });
    runFs882TestActions(context, names, values);
    return context;
  }

  const ts = getTs();
  const { ast, allDecls } = getParsedComponentScript(filename, baseName);

  let extraAst = null;
  let extraDecls = [];
  if (baseName === 'LongVegetationReport.svelte') {
    const parsedExtra = getParsedComponentScript(
      'reports/parts/LongVegetationTitleStatsPreferences.svelte',
      'LongVegetationTitleStatsPreferences.svelte'
    );
    extraAst = parsedExtra.ast;
    extraDecls = parsedExtra.allDecls;
  }

  const selected = allDecls.filter((node) => names.includes(node.name.text));
  const selectedExtra = extraDecls.filter((node) => names.includes(node.name.text));
  const readerMatches =
    baseName === 'TwoPageEntryEditor.svelte' ? names.filter((n) => TWO_PAGE_READER_NAMES.has(n)).length : 0;
  const appMatches = baseName === 'App.svelte' ? names.filter((n) => APP_DELEGATED_NAMES.has(n)).length : 0;
  assert.equal(
    selected.length + selectedExtra.length + readerMatches + appMatches,
    names.length,
    `Missing functions in ${baseName}: requested ${names.join(', ')}`
  );

  const helperDecls = [
    'App.svelte',
    'WorkspaceSidebar.svelte',
    'LongVegetationReport.svelte',
    'TwoPageEntryEditor.svelte',
    'TwoPageSoilPanel.svelte',
    'TwoPageVegetationPanel.svelte',
  ].includes(baseName)
    ? allDecls.filter(
        (node) => !names.includes(node.name.text) && !Object.prototype.hasOwnProperty.call(values, node.name.text)
      )
    : [];

  const defaultSoilReviewProfile =
    baseName === 'App.svelte'
      ? {
          twoPageSoilBusy: false,
          twoPageSoilBlocked: false,
          ordinarySoilUnavailable: null,
          historicalSoilUnavailable: null,
          twoPageVegetationBusy: false,
          twoPageVegetationBlocked: false,
          ordinaryVegetationUnavailable: null,
        }
      : {};

  const appDefaults = baseName === 'App.svelte' ? createAppVmDefaults() : {};
  const sidebarDefaults =
    baseName === 'WorkspaceSidebar.svelte'
      ? {
          ...(cachedSidebarOps ?? (cachedSidebarOps = loadTypeScript('shell/workspaceSidebarOps.ts'))),
          accessRequests: new serverReads.ReadRequests(),
          accessElapsedTimer: null,
          stopAccessProgressEvents: null,
          accessGeneration: 0,
          activeAccessRpc: null,
          busy: false,
          editorBusy: false,
          companionPanelBusy: false,
          transitionWorking: false,
          accessWorking: false,
          accessOperation: '',
          accessProgressPhase: '',
          accessProgressMessage: '',
          accessProgressRows: 0,
          accessProgressExpectedRows: 0,
          accessElapsedSeconds: 0,
          accessStatusNotice: '',
          accessError: '',
          accessResult: null,
          accessInspection: null,
          accessSelectedSourceProject: '',
          accessTargetProject: '',
          accessDestinationPath: '',
        }
      : {};
  const interchangeDefaults =
    baseName === 'InterchangeHub.svelte'
      ? {
          hubOps:
            cachedHubOps ??
            (cachedHubOps = loadTypeScript('interchangeHub.ts', {
              '@wailsio/runtime': { Dialogs: {}, Events: {} },
              '../shared/readRequests': serverReads,
            })),
        }
      : {};

  const context = vm.createContext({
    exports: {},
    $state: Object.assign((v) => v, { raw: (v) => v, snapshot: (v) => v }),
    notifications: noopNotificationsStub.notifications,
    formatError: serverReads.formatError,
    trackIfCancellable: serverReads.trackIfCancellable,
    ...(baseName === 'TwoPageEntryEditor.svelte'
      ? {
          ...getTwoPageDeps(loadTypeScript),
          owner: { contextId: '', project: '', plot: '' },
          form: 'FS882-8x6XL',
          standalone: false,
          childBlocked: false,
          sourceBlocked: false,
          session: undefined,
          sessions: new Map(),
          view: { original: null, drafts: {}, error: null, referenceError: null, busy: false, referencesBusy: false, blocked: false },
          close: { unsaved: false, busy: false, blocked: false, canSave: false, saveReason: '', error: null },
          error: null,
          onchange() {},
          onclosed() {},
          oncommitted: async () => {},
          externalOpen: false,
          auditOpen: false,
          auditBusy: false,
          googleEarthOpen: false,
          googleEarthBusy: false,
          vegetationTableOpen: false,
          vegetationTableBusy: false,
          environmentTableOpen: false,
          environmentTableBusy: false,
          projectMetadataOpen: null,
          projectMetadataBusy: false,
          profilingOpen: false,
          profilingBusy: false,
          sourceRefreshing: false,
        }
      : {}),
    ...(baseName === 'SummaryVegetationReport.svelte'
      ? {
          preferences: null,
          quality: null,
          qualityView: null,
          qualityReadBusy: false,
          qualityMutationHeld: false,
          qualityInvalid: false,
          qualityUnavailable: false,
          presentation: null,
          presentationView: null,
          presentationReadBusy: false,
          presentationMutationHeld: false,
          presentationInvalid: false,
          fieldListHeld: false,
          fieldListBusy: false,
          environmentalHeld: false,
        }
      : {}),
    ...(baseName === 'StartupRecoveryPanel.svelte' ? loadTypeScript('shell/startupRecovery.ts') : {}),
    ...(baseName === 'PlotLabelPreview.svelte' ? loadTypeScript('interchange/plotLabelPreviewOps.ts') : {}),
    ...(baseName === 'SiteUnitSummary.svelte' ? { ops: loadTypeScript('reports/siteUnitSummaryOps.ts') } : {}),
    ...(baseName === 'SummaryVegetationReport.svelte'
      ? { ops: loadTypeScript('reports/summaryVegetationReportOps.ts'), envDesk: {} }
      : {}),
    ...appDefaults,
    ...sidebarDefaults,
    ...interchangeDefaults,
    ...defaultSoilReviewProfile,
    ...values,
  });

  if (baseName === 'TwoPageEntryEditor.svelte') {
    attachTwoPageReadersVm(context, values, serverReads.formatError);
  }
  if (baseName === 'App.svelte') {
    attachDefaultAppOperationGuard(context, values);
    attachDefaultAppUiProxy(context, values);
  }
  if (baseName === 'LongVegetationReport.svelte') {
    attachLongVegTitleStatsVm(context);
    attachDefaultLongVegBridge(context, values);
  }

  const orderedNodes = [...helperDecls, ...selected];
  const extraCode = selectedExtra.map((node) => node.getText(extraAst)).join('\n');
  const readerBindings =
    baseName === 'TwoPageEntryEditor.svelte'
      ? names
          .filter((n) => TWO_PAGE_READER_NAMES.has(n))
          .map((n) => `function ${n}(...args) { return readers.${n}(...args); }`)
          .join('\n')
      : '';
  const appDelegatedBindings = baseName === 'App.svelte' ? buildAppDelegatedBindings(names) : '';
  if (baseName === 'App.svelte' && names.includes('collectAllProjectPlotNumbers')) {
    context.__collectAllProjectPlotNumbers = context.collectAllProjectPlotNumbers;
  }
  const code =
    [orderedNodes.map((node) => node.getText(ast)).join('\n'), extraCode, readerBindings, appDelegatedBindings]
      .filter(Boolean)
      .join('\n') + `\nthis.actions = {${names.join(',')}};`;
  vm.runInContext(
    ts.transpileModule(code, {
      compilerOptions: {
        module: ts.ModuleKind.CommonJS,
        target: ts.ScriptTarget.ES2022,
        alwaysStrict: false,
      },
    }).outputText,
    context
  );
  return context;
}

module.exports = {
  componentFunctions,
};
