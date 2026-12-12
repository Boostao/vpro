import type { PlotSummary } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import { defaultHelpPort, type HelpDrawerTab, type HelpMenuAction, type WhatsNewStatus } from '../help/helpSystem';
import { onContextDisposed } from '../shared/contextSessionRegistry';
import { IS_WEB_READONLY } from '../web/runtimeMode';
import type { CommandPaletteAction } from './commandPalette';
import { notifications } from './notificationService.svelte';
import type { ShellViewId } from './shellPlotOps';
import type { ShellControllerBridge, ShellStatePatch } from './shellUiTypes';

const CONTEXT_EXPANDED_STORAGE_KEY = 'vpro.shell.contextExpanded';

export function persistContextExpandedPreference(expanded: boolean): void {
  try {
    if (typeof sessionStorage !== 'undefined') {
      sessionStorage.setItem(CONTEXT_EXPANDED_STORAGE_KEY, String(expanded));
    }
  } catch {
    // Ignore storage failures in restricted contexts
  }
}

export function installShellViewportAndWhatsNew(opts: {
  getIsNarrowViewport: () => boolean;
  setIsNarrowViewport: (narrow: boolean) => void;
  setContextExpanded: (expanded: boolean) => void;
  setWhatsNewStatus: (status: WhatsNewStatus) => void;
}): () => void {
  const readSaved = (fallback: boolean) => {
    try {
      const saved = typeof sessionStorage !== 'undefined' ? sessionStorage.getItem(CONTEXT_EXPANDED_STORAGE_KEY) : null;
      return saved === null ? fallback : saved === 'true';
    } catch {
      return fallback;
    }
  };
  const syncViewport = () => {
    if (typeof window === 'undefined') return;
    const narrow = window.innerWidth < 1200;
    const prevNarrow = opts.getIsNarrowViewport();
    if (narrow && !prevNarrow) {
      opts.setContextExpanded(false);
    } else if (!narrow && prevNarrow) {
      opts.setContextExpanded(readSaved(true));
    }
    opts.setIsNarrowViewport(narrow);
  };
  if (typeof window !== 'undefined') {
    const initialNarrow = window.innerWidth < 1200;
    opts.setIsNarrowViewport(initialNarrow);
    opts.setContextExpanded(initialNarrow ? false : readSaved(true));
    window.addEventListener('resize', syncViewport);
  }
  void defaultHelpPort
    .getWhatsNewStatus()
    .then((st) => {
      opts.setWhatsNewStatus(st);
    })
    .catch(() => {});
  return () => {
    if (typeof window !== 'undefined') window.removeEventListener('resize', syncViewport);
  };
}

export async function runConfirmResetWorkspaceToSample(
  bridge: ShellControllerBridge,
  setResetSampleConfirmOpen: (open: boolean) => void
): Promise<void> {
  setResetSampleConfirmOpen(false);
  const ownedDiscardOnSample =
    bridge.read().state?.activeProject === 'Sample'
      ? () => !bridge.read().editorBusy && !bridge.read().companionPanelBusy
      : undefined;
  await bridge.requestTransition(async (contextId) => {
    const nextState = await defaultHelpPort.resetWorkspaceToSample(contextId);
    if (nextState.contextId !== contextId) onContextDisposed(contextId);
    setResetSampleConfirmOpen(false);
    notifications.push({
      severity: 'success',
      category: 'general',
      source: 'Workspace',
      title: 'Workspace reset to Sample project',
      message: 'User project .db files were preserved.',
    });
    await bridge.reloadPlotsAndHierarchyAfterReset(nextState);
  }, ownedDiscardOnSample);
}

export function dispatchShellCommandPaletteAction(opts: {
  action: CommandPaletteAction;
  bridge: ShellControllerBridge;
  allAvailablePlots: readonly PlotSummary[];
  newSiviAvailable: boolean;
  openNewSiviModal: () => void;
  openAuthSignInModal: () => void;
  openUserSettingsModal?: () => void;
  openFeedbackModal?: () => void;
  recordNavHistory?: () => void;
  openContextualHelp: (
    topicOverride?: string,
    tabOverride?: HelpDrawerTab,
    guideIdOverride?: string | null,
    sectionIdOverride?: string | null
  ) => void;
  handleHelpMenuAction: (action: HelpMenuAction | 'settings' | 'feedback') => void;
}): void {
  const {
    action,
    bridge,
    allAvailablePlots,
    newSiviAvailable,
    openNewSiviModal,
    openAuthSignInModal,
    openUserSettingsModal,
    openFeedbackModal,
    recordNavHistory,
    openContextualHelp,
    handleHelpMenuAction,
  } = opts;
  if (action.kind === 'open-plot-fs882' || action.kind === 'open-plot-twopage' || action.kind === 'open-plot-sivi') {
    void bridge.requestTransition(async () => {
      recordNavHistory?.();
      const found = allAvailablePlots.find((p) => p.plotNumber === action.plotNumber) ?? null;
      const patch: ShellStatePatch = {
        editorPlotNumber: action.plotNumber,
        hasEditorPlotNumber: true,
        explicitNewPlot: false,
        editorEntryForm:
          action.kind === 'open-plot-twopage' ? 'fs882-twopage' : action.kind === 'open-plot-sivi' ? 'sivi' : 'fs882',
        view: 'fs882',
        standaloneMetadataPlot: '',
        error: '',
      };
      if (found) patch.selected = found;
      bridge.patch(patch);
    });
  } else if (action.kind === 'switch-project') {
    const targetProj = bridge.read().state?.projects?.[action.projectIndex];
    if (targetProj) {
      void bridge.requestTransition(async (contextId) => {
        const current = bridge.read().state;
        if (current)
          await bridge.switchContext(contextId, {
            project: targetProj.name,
            projectPath: targetProj.path ?? '',
            su: 'None',
            suPath: '',
            hierarchy: current.activeHierarchy ?? 'None',
            hierarchyPath: current.hierarchyPath ?? '',
          });
      });
    }
  } else if (action.kind === 'switch-su') {
    void bridge.requestTransition(async (contextId) => {
      const current = bridge.read().state;
      const chosen = action.suIndex >= 0 ? current?.sus?.[action.suIndex] : undefined;
      if (current)
        await bridge.switchContext(contextId, {
          project: current.activeProject,
          projectPath: current.projectPath ?? '',
          su: chosen?.name ?? 'None',
          suPath: chosen?.path ?? '',
          hierarchy: current.activeHierarchy ?? 'None',
          hierarchyPath: current.hierarchyPath ?? '',
        });
    });
  } else if (action.kind === 'navigate-view') bridge.navigate(action.view as ShellViewId | 'fs882-twopage');
  else if (action.kind === 'new-sivi' && newSiviAvailable) openNewSiviModal();
  else if (action.kind === 'open-metadata') void bridge.openProjectMetadata();
  else if (action.kind === 'open-auth-signin' && !IS_WEB_READONLY) openAuthSignInModal();
  else if (action.kind === 'open-settings' && !IS_WEB_READONLY) {
    if (openUserSettingsModal) openUserSettingsModal();
    else handleHelpMenuAction('settings');
  } else if (action.kind === 'open-feedback') {
    if (openFeedbackModal) openFeedbackModal();
    else handleHelpMenuAction('feedback');
  } else if (action.kind === 'help-topic') openContextualHelp(action.topicId, action.tab ?? 'inspector');
  else if (action.kind === 'help-action') handleHelpMenuAction(action.action);
}
