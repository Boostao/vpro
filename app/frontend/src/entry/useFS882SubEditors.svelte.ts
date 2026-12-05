import { untrack } from 'svelte';
import type { FS882Header } from '../../bindings/github.com/boostao/vpro/app';
import {
  externalSUEnvironmentSession,
  subscribeExternalSUEnvironmentActivity,
} from '../classification/externalSUEnvironment';
import { formatError } from '../shared/readRequests';
import { invalidatePlotBundle, invalidateProjectIdChoices, invalidateWorkingUnitChoices } from './entryReferenceCache';
import type { ProjectStateValue, SubEditorHandle, TwoPageEditorHandle } from './fs882FormControllerTypes';
import { resolveRetainedExternalSU } from './fs882FormLoadSave';
import {
  disposeTwoPageSessionCaches,
  refreshTwoPagePeersImpl,
  type TwoPageEntrySessionCache,
  type TwoPageParentCommonSessionCache,
  type TwoPageParentForm,
  type TwoPageParentSessionCache,
} from './fs882FormSivi';
import { subscribeTwoPageSoilActivity } from './twoPageSoilActivity';
import { subscribeTwoPageVegetationActivity, twoPageVegetationActivity } from './twoPageVegetationActivity';
import type { TwoPageVegetationForm } from './twoPageVegetationWire';

export interface FS882SubEditorsDeps {
  contextId: string;
  siviContextId: string;
  siviStandalone: boolean;
  getStandaloneTwoPage: () => boolean;
  getProjectState: () => ProjectStateValue;
  getSeparateSUSelected: () => boolean;
  getDraft: () => FS882Header;
  getOriginal: () => FS882Header | null;
  getExtendedShrubs: () => boolean;
  getChildParentDisabled: () => boolean;
  getChildUnsaved: () => boolean;
  getHeaderValidationCount: () => number;
  getSiviSourceBarrier: () => boolean;
  getTwoPageVegetationParentBlocked: () => boolean;
  cancelNeighborPrefetch: () => void;
  refreshAllParentPeers: (plot: string) => Promise<void>;
  setError: (msg: string | null) => void;
  setSuccess: (msg: string | null, markNotified?: boolean) => void;
}

export function createFS882SubEditors(deps: FS882SubEditorsDeps) {
  let fieldCardModalOpen = $state(false);
  let fieldCardSplitOpen = $state(false);
  let managePlotOpen = $state(false);

  let coordinateBusy = $state(false);
  let workingUnitBusy = $state(false);
  let qualityBusy = $state(false);
  let siteCodeBusy = $state(false);
  let regionCodeBusy = $state(false);
  let soilCodeBusy = $state(false);
  let geologyCodeBusy = $state(false);
  let parentCodeBusy = $state(false);
  let drainageBusy = $state(false);

  let codeCheckOpen = $state(false);
  let codeCheckBusy = $state(false);
  let codeCheckEditor = $state<SubEditorHandle>();

  let metadataOpen = $state(false);
  let metadataBusy = $state(false);
  let metadataEditor = $state<SubEditorHandle>();
  let pictureBusy = $state(false);

  let twoPageOpen = $state(false);
  let twoPageScope = $state<'extra' | 'common' | 'entry'>('extra');
  let twoPageEntryInitialForm = $state<TwoPageParentForm>('FS882-8x6XL');
  let twoPageBusy = $state(false);
  let twoPageProject = $state<string | null>(null);
  let twoPageRevision = $state(0);
  const twoPageSessions: TwoPageParentSessionCache = new Map();
  const twoPageCommonSessions: TwoPageParentCommonSessionCache = new Map();
  const twoPageEntrySessions: TwoPageEntrySessionCache = new Map();
  let twoPageEditor = $state<TwoPageEditorHandle>();

  let twoPageSoilBusy = $state(false);
  let twoPageSoilBlocked = $state(false);
  let twoPageVegetationBusy = $state(false);
  let twoPageVegetationBlocked = $state(false);
  let twoPageVegetationActivityRevision = $state(0);

  let environmentSUOpen = $state(false);
  let environmentSUDirection = $state<'forward' | 'reverse' | 'external-reverse'>('forward');
  let environmentSUEditor = $state<SubEditorHandle>();
  let externalSUEnvironmentBusy = $state(false);
  let externalSUEnvironmentBlocked = $state(false);

  let profileReviewOpen = $state(false);
  let profileReviewBusy = $state(false);
  let profileReviewBlocked = $state(false);
  let profileEditor = $state<SubEditorHandle>();

  let subEditorGeneration = 0;

  $effect(() =>
    subscribeTwoPageSoilActivity((a) => {
      twoPageSoilBusy = a.busy;
      twoPageSoilBlocked = a.blocked;
    })
  );
  $effect(() =>
    subscribeTwoPageVegetationActivity((a) => {
      twoPageVegetationBusy = a.busy;
      twoPageVegetationBlocked = a.blocked;
      untrack(() => {
        twoPageVegetationActivityRevision += 1;
      });
    })
  );
  $effect(() => {
    if (deps.siviStandalone) return;
    const state = deps.getProjectState();
    const unsubscribe = subscribeExternalSUEnvironmentActivity((a) => {
      externalSUEnvironmentBusy = a.busy;
      externalSUEnvironmentBlocked = a.blocked;
    });
    if (state?.projectPath && state.suPath && deps.getSeparateSUSelected()) {
      const { activeProject, projectPath, activeSU, suPath } = state;
      const next = untrack(() =>
        resolveRetainedExternalSU(
          externalSUEnvironmentSession({
            contextId: deps.contextId,
            project: activeProject,
            projectPath,
            su: activeSU,
            suPath,
          }),
          true
        )
      );
      if (next?.mode === 'twoPage') {
        twoPageEntryInitialForm = next.sourceForm;
        twoPageScope = 'entry';
        twoPageProject = state.activeProject;
        twoPageOpen = true;
      } else if (next?.mode === 'external-reverse') {
        environmentSUDirection = 'external-reverse';
        environmentSUOpen = true;
      }
    }
    return unsubscribe;
  });

  async function loadSubEditor<T>(loader: () => Promise<T>, label: string, onFailed: () => void): Promise<T> {
    const request = subEditorGeneration;
    try {
      return await loader();
    } catch (cause) {
      if (request === subEditorGeneration) {
        onFailed();
        deps.setError(`${label} could not load: ${formatError(cause)}`);
      }
      throw cause;
    }
  }

  function linkedVegetationParentBlocked(form: TwoPageVegetationForm): boolean {
    void twoPageVegetationActivityRevision;
    if (deps.getTwoPageVegetationParentBlocked() || twoPageProject === null) return true;
    const others = twoPageVegetationActivity({
      contextId: deps.contextId,
      project: twoPageProject,
      plot: deps.getDraft().plotNumber,
      form,
    });
    return others.busy || others.blocked;
  }

  function openSpeciesCodeCheck() {
    if (deps.getChildParentDisabled() || deps.getChildUnsaved() || deps.getHeaderValidationCount() > 0) {
      deps.setError('Finish or Undo existing drafts and unlock the available plot before reviewing species codes.');
      return;
    }
    codeCheckOpen = true;
    codeCheckBusy = true;
    deps.setError(null);
    deps.setSuccess(null);
  }

  function canOpenProjectMetadata() {
    return twoPageOpen
      ? twoPageScope === 'entry' &&
          deps.getHeaderValidationCount() === 0 &&
          typeof twoPageEditor?.openMetadataEditor === 'function' &&
          Boolean(twoPageEditor.canOpenMetadataEditor?.())
      : !deps.getChildParentDisabled() && !deps.getChildUnsaved() && deps.getHeaderValidationCount() === 0;
  }

  function openProjectMetadata() {
    if (!canOpenProjectMetadata()) {
      deps.setError('Finish or Undo existing drafts and unlock the available plot before reviewing project metadata.');
      return;
    }
    if (twoPageOpen) twoPageEditor?.openMetadataEditor?.();
    else {
      metadataOpen = true;
      metadataBusy = true;
    }
    deps.setError(null);
    deps.setSuccess(null);
  }

  function canOpenMetadataInPlace() {
    return twoPageOpen && canOpenProjectMetadata();
  }

  function openTwoPageReview(scope: 'extra' | 'common' | 'entry' = 'extra') {
    if (twoPageOpen) {
      deps.setError(
        scope === 'entry'
          ? 'Complete-entry review is disabled or another two-page owner is still open.'
          : 'Finish and close the current two-page field review before changing its scope.'
      );
      return;
    }
    const state = deps.getProjectState();
    const project = state?.activeProject;
    if (
      !project ||
      state?.contextId !== deps.siviContextId ||
      deps.siviStandalone ||
      deps.getChildParentDisabled() ||
      deps.getChildUnsaved() ||
      deps.getHeaderValidationCount() > 0
    ) {
      deps.setError(
        'Finish or Undo existing drafts and unlock the available plot before reviewing two-page additional fields.'
      );
      return;
    }
    twoPageEntryInitialForm = deps.getExtendedShrubs() ? 'FS882-8x6XL-CHARS' : 'FS882-8x6XL';
    twoPageScope = scope;
    twoPageProject = project;
    twoPageOpen = true;
    deps.setError(null);
    deps.setSuccess(null);
  }

  function openProfileSUFromTwoPage() {
    if (twoPageBusy || twoPageSoilBusy || twoPageSoilBlocked || twoPageVegetationBusy || twoPageVegetationBlocked) {
      deps.setError('Finish active two-page operations before opening Plot Profiling / Create SU.');
      return;
    }
    if (deps.getSiviSourceBarrier()) {
      deps.setError('Observe the ProjectID source preference outcome before opening profile rules.');
      return;
    }
    twoPageOpen = false;
    twoPageBusy = false;
    twoPageProject = null;
    profileReviewOpen = true;
    profileReviewBusy = true;
  }

  function openProfileReviewFromToolbar() {
    if (deps.getSiviSourceBarrier()) {
      deps.setError('Observe the ProjectID source preference outcome before opening profile rules.');
      return;
    }
    profileReviewOpen = true;
    profileReviewBusy = true;
  }

  function refreshTwoPagePeers(scope: 'extra' | 'common' | 'entry') {
    const plotNumber = deps.getDraft().plotNumber;
    deps.cancelNeighborPrefetch();
    invalidatePlotBundle(deps.siviContextId, plotNumber);
    invalidateWorkingUnitChoices(deps.siviContextId, 'env');
    invalidateProjectIdChoices(deps.siviContextId);
    return refreshTwoPagePeersImpl({
      scope,
      contextId: deps.contextId,
      twoPageProject,
      plotNumber,
      twoPageSessions,
      twoPageCommonSessions,
      twoPageEntrySessions,
      refreshParent: () => deps.refreshAllParentPeers(plotNumber),
    });
  }

  function openEnvironmentSU(direction: 'forward' | 'reverse' = 'forward') {
    const state = deps.getProjectState();
    if (
      deps.getChildParentDisabled() ||
      deps.getChildUnsaved() ||
      deps.getHeaderValidationCount() > 0 ||
      !state?.activeSU ||
      state.activeSU === 'None' ||
      !deps.getOriginal()
    ) {
      deps.setError(
        'Select an owned-project SU, finish or Undo all drafts and unlock the available plot before reviewing Env Into SU.'
      );
      return;
    }
    environmentSUDirection = direction;
    environmentSUOpen = true;
    deps.setError(null);
    deps.setSuccess(null);
  }

  function openExternalSUEnvironment() {
    if (
      deps.siviStandalone ||
      !deps.getSeparateSUSelected() ||
      deps.getChildParentDisabled() ||
      deps.getChildUnsaved() ||
      deps.getHeaderValidationCount() > 0 ||
      !deps.getOriginal()
    ) {
      deps.setError('Select a separate SU file and finish or Undo all drafts before reviewing SU Into Env.');
      return;
    }
    const state = deps.getProjectState();
    if (!state?.projectPath || !state.suPath) {
      deps.setError('Selected project and SU paths are unavailable; no transfer review was opened.');
      return;
    }
    externalSUEnvironmentSession({
      contextId: deps.contextId,
      project: state.activeProject,
      projectPath: state.projectPath,
      su: state.activeSU,
      suPath: state.suPath,
    }).reviewSourceForm(null);
    environmentSUDirection = 'external-reverse';
    environmentSUOpen = true;
    deps.setError(null);
    deps.setSuccess(null);
  }

  function resetForPlot(p?: string) {
    managePlotOpen = false;
    codeCheckOpen = false;
    codeCheckBusy = false;
    metadataOpen = false;
    metadataBusy = false;
    profileReviewOpen = false;
    profileReviewBusy = false;
    profileReviewBlocked = false;
    environmentSUOpen = false;
    fieldCardModalOpen = false;
    if (!deps.getStandaloneTwoPage() || !p) {
      twoPageOpen = false;
      twoPageBusy = false;
      twoPageProject = null;
    } else {
      twoPageBusy = false;
    }
  }

  function clearTwoPageOnLoadError() {
    if (deps.getStandaloneTwoPage()) {
      twoPageOpen = false;
      twoPageBusy = false;
      twoPageProject = null;
    }
  }

  function disposeAll() {
    disposeTwoPageSessionCaches([twoPageSessions, twoPageCommonSessions, twoPageEntrySessions]);
    subEditorGeneration += 1;
  }

  return {
    twoPageSessions,
    twoPageCommonSessions,
    twoPageEntrySessions,
    get fieldCardModalOpen() {
      return fieldCardModalOpen;
    },
    set fieldCardModalOpen(v: boolean) {
      fieldCardModalOpen = v;
    },
    get fieldCardSplitOpen() {
      return fieldCardSplitOpen;
    },
    set fieldCardSplitOpen(v: boolean) {
      fieldCardSplitOpen = v;
    },
    get managePlotOpen() {
      return managePlotOpen;
    },
    set managePlotOpen(v: boolean) {
      managePlotOpen = v;
    },
    get coordinateBusy() {
      return coordinateBusy;
    },
    set coordinateBusy(v: boolean) {
      coordinateBusy = v;
    },
    get workingUnitBusy() {
      return workingUnitBusy;
    },
    set workingUnitBusy(v: boolean) {
      workingUnitBusy = v;
    },
    get qualityBusy() {
      return qualityBusy;
    },
    set qualityBusy(v: boolean) {
      qualityBusy = v;
    },
    get siteCodeBusy() {
      return siteCodeBusy;
    },
    set siteCodeBusy(v: boolean) {
      siteCodeBusy = v;
    },
    get regionCodeBusy() {
      return regionCodeBusy;
    },
    set regionCodeBusy(v: boolean) {
      regionCodeBusy = v;
    },
    get soilCodeBusy() {
      return soilCodeBusy;
    },
    set soilCodeBusy(v: boolean) {
      soilCodeBusy = v;
    },
    get geologyCodeBusy() {
      return geologyCodeBusy;
    },
    set geologyCodeBusy(v: boolean) {
      geologyCodeBusy = v;
    },
    get parentCodeBusy() {
      return parentCodeBusy;
    },
    set parentCodeBusy(v: boolean) {
      parentCodeBusy = v;
    },
    get drainageBusy() {
      return drainageBusy;
    },
    set drainageBusy(v: boolean) {
      drainageBusy = v;
    },
    get codeCheckOpen() {
      return codeCheckOpen;
    },
    set codeCheckOpen(v: boolean) {
      codeCheckOpen = v;
    },
    get codeCheckBusy() {
      return codeCheckBusy;
    },
    set codeCheckBusy(v: boolean) {
      codeCheckBusy = v;
    },
    get codeCheckEditor() {
      return codeCheckEditor;
    },
    set codeCheckEditor(v: SubEditorHandle | undefined) {
      codeCheckEditor = v;
    },
    get metadataOpen() {
      return metadataOpen;
    },
    set metadataOpen(v: boolean) {
      metadataOpen = v;
    },
    get metadataBusy() {
      return metadataBusy;
    },
    set metadataBusy(v: boolean) {
      metadataBusy = v;
    },
    get metadataEditor() {
      return metadataEditor;
    },
    set metadataEditor(v: SubEditorHandle | undefined) {
      metadataEditor = v;
    },
    get pictureBusy() {
      return pictureBusy;
    },
    set pictureBusy(v: boolean) {
      pictureBusy = v;
    },
    get twoPageOpen() {
      return twoPageOpen;
    },
    set twoPageOpen(v: boolean) {
      twoPageOpen = v;
    },
    get twoPageScope() {
      return twoPageScope;
    },
    set twoPageScope(v: 'extra' | 'common' | 'entry') {
      twoPageScope = v;
    },
    get twoPageEntryInitialForm() {
      return twoPageEntryInitialForm;
    },
    get twoPageBusy() {
      return twoPageBusy;
    },
    set twoPageBusy(v: boolean) {
      twoPageBusy = v;
    },
    get twoPageProject() {
      return twoPageProject;
    },
    set twoPageProject(v: string | null) {
      twoPageProject = v;
    },
    get twoPageRevision() {
      return twoPageRevision;
    },
    set twoPageRevision(v: number) {
      twoPageRevision = v;
    },
    get twoPageEditor() {
      return twoPageEditor;
    },
    set twoPageEditor(v: TwoPageEditorHandle | undefined) {
      twoPageEditor = v;
    },
    get twoPageSoilBusy() {
      return twoPageSoilBusy;
    },
    get twoPageSoilBlocked() {
      return twoPageSoilBlocked;
    },
    get twoPageVegetationBusy() {
      return twoPageVegetationBusy;
    },
    get twoPageVegetationBlocked() {
      return twoPageVegetationBlocked;
    },
    get environmentSUOpen() {
      return environmentSUOpen;
    },
    set environmentSUOpen(v: boolean) {
      environmentSUOpen = v;
    },
    get environmentSUDirection() {
      return environmentSUDirection;
    },
    get environmentSUEditor() {
      return environmentSUEditor;
    },
    set environmentSUEditor(v: SubEditorHandle | undefined) {
      environmentSUEditor = v;
    },
    get externalSUEnvironmentBusy() {
      return externalSUEnvironmentBusy;
    },
    get externalSUEnvironmentBlocked() {
      return externalSUEnvironmentBlocked;
    },
    get profileReviewOpen() {
      return profileReviewOpen;
    },
    set profileReviewOpen(v: boolean) {
      profileReviewOpen = v;
    },
    get profileReviewBusy() {
      return profileReviewBusy;
    },
    set profileReviewBusy(v: boolean) {
      profileReviewBusy = v;
    },
    get profileReviewBlocked() {
      return profileReviewBlocked;
    },
    set profileReviewBlocked(v: boolean) {
      profileReviewBlocked = v;
    },
    get profileEditor() {
      return profileEditor;
    },
    set profileEditor(v: SubEditorHandle | undefined) {
      profileEditor = v;
    },
    loadSubEditor,
    linkedVegetationParentBlocked,
    openSpeciesCodeCheck,
    canOpenProjectMetadata,
    openProjectMetadata,
    canOpenMetadataInPlace,
    openTwoPageReview,
    openProfileSUFromTwoPage,
    openProfileReviewFromToolbar,
    refreshTwoPagePeers,
    openEnvironmentSU,
    openExternalSUEnvironment,
    resetForPlot,
    clearTwoPageOnLoadError,
    disposeAll,
  };
}

export type FS882SubEditorsController = ReturnType<typeof createFS882SubEditors>;
