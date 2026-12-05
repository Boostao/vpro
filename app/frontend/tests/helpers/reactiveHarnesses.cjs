const {
  loadReactiveRuneModule,
  getActiveReactiveDestroyCollector,
  setActiveReactiveDestroyCollector,
} = require('./moduleLoader.cjs');

let cachedFs882CtrlMod = null;

function createFS882TestController(overrides = {}) {
  const runtime = require('svelte/internal/client');
  const fastDefaults = {
    './paperLayout': {
      paperPage: () => ({ sections: [], controls: [] }),
      paperChild: () => ({ sections: [], controls: [] }),
      accessCaption: (s) => s ?? '',
    },
    './twoPageEntrySession': {
      TwoPageEntrySession: class {},
      twoPageEntryForms: ['FS882-8x6XL', 'FS882-8x6XL-CHARS'],
    },
  };
  const mod = overrides.dependencies
    ? loadReactiveRuneModule('entry/fs882FormController.svelte.ts', { ...fastDefaults, ...overrides.dependencies })
    : (cachedFs882CtrlMod ??
      (cachedFs882CtrlMod = loadReactiveRuneModule('entry/fs882FormController.svelte.ts', fastDefaults)));
  let ctrl;
  const projectStateBox = runtime.state(
    overrides.projectState ?? {
      contextId: overrides.contextId ?? 'ctx-1',
      activeProject: 'Sample',
      projectPath: 'Sample.db',
      activeSU: 'None',
      suPath: '',
    }
  );
  const entryFormBox = runtime.state(overrides.entryForm ?? 'fs882');
  const plotNumberBox = runtime.state(overrides.plotNumber ?? '00337');
  const neighborPlotsBox = runtime.state(overrides.neighborPlots ?? []);
  const destroyCallbacks = [];
  const prevCollector = getActiveReactiveDestroyCollector();
  setActiveReactiveDestroyCollector(destroyCallbacks);
  let disposeRoot;
  try {
    disposeRoot = runtime.effect_root(() => {
      ctrl = mod.createFS882Controller({
        contextId: overrides.contextId ?? 'ctx-1',
        getEntryForm: () => runtime.get(entryFormBox),
        getPlotNumber: () => runtime.get(plotNumberBox),
        getNeighborPlots: () => runtime.get(neighborPlotsBox),
        getProjectState: () => runtime.get(projectStateBox),
        setSuccess: overrides.setSuccess ?? (() => {}),
        onSaved: overrides.onSaved,
        onBusyChange: overrides.onBusyChange,
        onDiagnosticsContextChange: overrides.onDiagnosticsContextChange,
      });
    });
  } finally {
    setActiveReactiveDestroyCollector(prevCollector);
  }
  const dispose = () => {
    for (const fn of destroyCallbacks.splice(0)) fn();
    disposeRoot();
  };
  const cwProxy = new Proxy(ctrl.children, {
    get(target, prop, receiver) {
      if (prop === 'auditBlocked') {
        return ctrl.childParentDisabled || ctrl.childUnsaved || Object.keys(ctrl.headerValidation).length > 0;
      }
      if (prop === 'heightInvalidCount') return target.heightInvalid.length;
      return Reflect.get(target, prop, receiver);
    },
    set(target, prop, value, receiver) {
      return Reflect.set(target, prop, value, receiver);
    },
  });
  Object.defineProperty(ctrl, 'cw', { get: () => cwProxy, enumerable: true, configurable: true });
  runtime.flush();
  if (!overrides.keepInitialLoadBusy) {
    ctrl.busy = false;
    ctrl.children.soilReferenceBusy = false;
    ctrl.children.speciesReferenceBusy = false;
    ctrl.children.attributeReferenceBusy = false;
    runtime.flush();
  }
  return {
    ctrl,
    flush: () => runtime.flush(),
    setProjectState: (s) => {
      runtime.set(projectStateBox, s);
      runtime.flush();
    },
    setEntryForm: (f) => {
      runtime.set(entryFormBox, f);
      runtime.flush();
    },
    setPlotNumber: (p) => {
      runtime.set(plotNumberBox, p);
      runtime.flush();
    },
    setNeighborPlots: (plots) => {
      runtime.set(neighborPlotsBox, plots);
      runtime.flush();
    },
    dispose,
  };
}

function createTestReportOperationGuard(options = {}) {
  const runtime = require('svelte/internal/client');
  const noopSession = () => ({
    view: () => ({ busy: false, blocked: false, closeBlocked: false }),
    held: () => false,
    subscribe: () => () => {},
  });
  const defaultDeps = {
    './externalSUEnvironment': { subscribeExternalSUEnvironmentActivity: () => () => {} },
    './twoPageSoilActivity': { subscribeTwoPageSoilActivity: () => () => {} },
    './twoPageVegetationActivity': { subscribeTwoPageVegetationActivity: () => () => {} },
    './tableCSVArchiveExport': { tableCSVArchivePublicationSession: noopSession },
    './pictureCreationActivity': { subscribePictureCreationActivity: () => () => {} },
    './pictureLifecycleActivity': { subscribePictureLifecycleActivity: () => () => {} },
    './lifeformWorkbook': { lifeformWorkbookPublicationSession: noopSession },
    './longVegetationProjectWorkspaces': { projectReportWorkspace: null },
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
    ...(options.dependencies ?? {}),
  };
  const mod = loadReactiveRuneModule('shell/operationGuard.svelte.ts', defaultDeps);
  const stateBox = runtime.state(
    options.initialState ?? {
      contextId: 'ctx-1',
      activeProject: 'Sample',
      projectPath: 'C:\\project.db',
      activeSU: 'Selected',
      suPath: 'C:\\external.db',
      activeHierarchy: 'None',
      hierarchyPath: '',
    }
  );
  let currentView = options.initialView ?? 'home';
  let guard;
  const dispose = runtime.effect_root(() => {
    guard = mod.createOperationGuard();
    mod.bindShellActivitySubscriptions(
      guard,
      () => runtime.get(stateBox),
      ({ view }) => {
        if (currentView === 'home') currentView = view;
      }
    );
  });
  Object.defineProperty(guard, 'publicationBusy', {
    get: () => guard.isBusy(),
    enumerable: true,
    configurable: true,
  });
  runtime.flush();
  return {
    guard,
    get view() {
      return currentView;
    },
    set view(v) {
      currentView = v;
    },
    setState(s) {
      runtime.set(stateBox, s);
      runtime.flush();
    },
    flush: () => runtime.flush(),
    dispose,
  };
}

module.exports = {
  createFS882TestController,
  createTestReportOperationGuard,
};
