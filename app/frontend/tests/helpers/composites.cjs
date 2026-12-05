const { existsSync, readdirSync, readFileSync } = require('node:fs');
const path = require('node:path');
const { SRC_ROOT, readSrc } = require('./srcResolver.cjs');
const { serverComponent, serverReads } = require('./moduleLoader.cjs');

function readFS882Composite() {
  return [
    'entry/FS882Form.svelte',
    'entry/FS882Toolbar.svelte',
    'entry/FS882ManagePlotBar.svelte',
    'entry/FS882TwoPagePlotPrompt.svelte',
    'entry/FS882WorkspaceBody.svelte',
    'entry/FS882CardSite.svelte',
    'entry/FS882CardSiteLocationSection.svelte',
    'entry/FS882CardSiteTopographySection.svelte',
    'entry/FS882CardSiteNotesSection.svelte',
    'entry/FS882CardSoil.svelte',
    'entry/FS882CardVeg.svelte',
    'entry/FS882CardMensuration.svelte',
    'entry/FS882MensurationHeaderSection.svelte',
    'entry/FS882MensurationTreesSection.svelte',
    'entry/FS882AccessRecordBar.svelte',
    'entry/FS882SoilTab.svelte',
    'entry/FS882SoilHorizonSection.svelte',
    'entry/FS882OtherRecordsSection.svelte',
    'entry/FS882AuditTrailSection.svelte',
    'entry/FS882SiviVegSection.svelte',
    'entry/FS882VegCreationSection.svelte',
    'entry/FS882VegTab.svelte',
    'entry/FS882StratumSummary.svelte',
    'entry/FS882Modals.svelte',
    'entry/FS882SiviParentModalHost.svelte',
    'entry/FS882ChildCreateModal.svelte',
    'entry/fs882FormController.svelte.ts',
    'entry/fs882FormControllerTypes.ts',
    'entry/fs882FormControllerApi.ts',
    'entry/useFS882EditLock.svelte.ts',
    'entry/useFS882DerivedGates.svelte.ts',
    'entry/useFS882SubEditors.svelte.ts',
    'entry/useFS882PlotIO.svelte.ts',
    'entry/useFS882ChildWorkflows.svelte.ts',
    'entry/fs882ChildWorkflowsApi.ts',
    'entry/useFS882ChildData.svelte.ts',
    'entry/useFS882ChildReferences.svelte.ts',
    'entry/useFS882VegLifecycle.svelte.ts',
    'entry/useSiviSessions.svelte.ts',
    'entry/siviSessionsApi.ts',
    'entry/useSiviParentSessions.svelte.ts',
    'entry/useSiviVegSessions.svelte.ts',
    'entry/siviVegSessionOps.ts',
    'entry/useSiviLifecycleSessions.svelte.ts',
    'entry/fs882FormHelpers.ts',
    'entry/fs882FormSivi.ts',
    'entry/fs882FormSiviOps.ts',
    'entry/fs882FormLoadSave.ts',
    'entry/fs882FormVegDrafts.ts',
    'entry/fs882FormChildren.ts',
  ]
    .map((f) => readSrc(f))
    .join('\n');
}

function readSidebarComposite() {
  return ['shell/WorkspaceSidebar.svelte', 'shell/workspaceSidebarOps.ts']
    .map((f) => readSrc(f))
    .join('\n');
}

function readPlotProfileComposite() {
  return [
    'shell/PlotProfileSelectionSection.svelte',
    'shell/PlotProfileBlankReviews.svelte',
    'shell/plotProfileOps.ts',
  ]
    .map((f) => readSrc(f))
    .join('\n');
}

function readTwoPageComposite() {
  return [
    'entry/TwoPageEntryEditor.svelte',
    'entry/TwoPageEntryToolbar.svelte',
    'entry/TwoPageEntryReadersHost.svelte',
    'entry/TwoPageEntryLayout.svelte',
    'entry/TwoPageEntryFieldInput.svelte',
    'entry/useTwoPageEntryReaders.svelte.ts',
    'entry/twoPageEntryOps.ts',
  ]
    .map((f) => readSrc(f))
    .join('\n');
}

function readProjectPlotProfileComposite() {
  return [
    'classification/ProjectPlotProfileReview.svelte',
    'classification/ProjectPlotProfileHeader.svelte',
    'classification/ProjectPlotProfilePreviewSection.svelte',
    'classification/ProjectPlotProfileRulesSection.svelte',
  ]
    .map((f) => readSrc(f))
    .join('\n');
}

function readProjectAdminComposite() {
  return [
    'admin/ProjectAdminWorkbench.svelte',
    'admin/ProjectAdminHeader.svelte',
    'admin/ProjectAdminLazyTabs.svelte',
    'admin/ProjectAdminLifecycleTab.svelte',
    'admin/ProjectAdminComplianceTab.svelte',
    'admin/ProjectAdminOptimizeVegTab.svelte',
    'admin/ProjectAdminMergeTab.svelte',
  ]
    .map((f) => readSrc(f))
    .join('\n');
}

function readShellComposite() {
  return [
    'App.svelte',
    'shell/ShellFrame.svelte',
    'shell/ShellChromeHeader.svelte',
    'shell/ShellWorkspaceRouter.svelte',
    'shell/ShellEntryHost.svelte',
    'shell/ShellDeferredViews.svelte',
    'shell/ShellOverlays.svelte',
    'shell/PlotsBrowserPanel.svelte',
    'shell/WorkspaceStatusBanners.svelte',
    'shell/operationGuard.svelte.ts',
    'shell/shellLifecycleOps.ts',
    'shell/shellPlotOps.ts',
    'shell/shellUiController.svelte.ts',
  ]
    .map((f) => readSrc(f))
    .join('\n');
}

function readReportComposite(kind = 'long-vegetation') {
  if (kind === 'long-environment') {
    return (
      readSrc('reports/LongEnvironmentReport.svelte') +
      '\n' +
      readSrc('reports/parts/LongEnvironmentPreviewBody.svelte')
    );
  }
  const partsDir = path.join(SRC_ROOT, 'reports', 'parts');
  const partFiles = existsSync(partsDir)
    ? readdirSync(partsDir)
        .filter((f) => f.startsWith('LongVegetation') && f.endsWith('.svelte'))
        .sort((a, b) => {
          const rank = (f) => (f.includes('PreviewBody') ? 2 : f.includes('WorkbookPanel') ? 1 : 0);
          return rank(a) - rank(b) || a.localeCompare(b);
        })
        .map((f) => readFileSync(path.join(partsDir, f), 'utf8'))
    : [];
  return [
    ...partFiles,
    readSrc('reports/LongVegetationReport.svelte'),
    readSrc('reports/LongVegetationPreferenceSection.svelte'),
  ].join('\n');
}

function renderShellDeferredViews(view, state, extraProps = {}) {
  const { render } = require('svelte/server');
  const comp = serverComponent(readSrc('shell/ShellDeferredViews.svelte'), 'shell/ShellDeferredViews.svelte', {
    '../shared/state': {
      projectState: {
        subscribe(fn) {
          fn(state);
          return () => {};
        },
        set() {},
      },
    },
  });
  return render(comp, {
    props: {
      view,
      panelHold: false,
      companionPanelBusy: false,
      localEditorBusy: false,
      secondaryPanelBusy: false,
      workbenchDirtyLabel: '',
      projectAdminTab: 'lifecycle',
      projectAdminTabNonce: 0,
      plotLabelNumber: '',
      pictureManagerPlot: '',
      stateReads: new serverReads.ReadRequests(),
      refresh: async () => {},
      onOpenPlot: () => {},
      ...extraProps,
    },
  })
    .body.replace(/<!--[\s\S]*?-->/g, '')
    .trim();
}

module.exports = {
  readFS882Composite,
  readShellComposite,
  readSidebarComposite,
  readPlotProfileComposite,
  readTwoPageComposite,
  readProjectPlotProfileComposite,
  readProjectAdminComposite,
  readReportComposite,
  renderShellDeferredViews,
};
