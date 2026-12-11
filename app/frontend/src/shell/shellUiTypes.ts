import type {
  ContextService,
  HierarchyNode,
  PlotPage,
  ProjectState,
  StartupState,
} from '../../bindings/github.com/boostao/vpro/app';
import type {
  ContextSelection,
  PlotSummary,
} from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import type { ProfileNavigation } from '../classification/projectPlotProfileReview';
import type { ReadRequests } from '../shared/readRequests';
import type { EditorCloseState } from './closeLifecycle';
import type { FS882EditorHandle, ShellViewId } from './shellPlotOps';

export type ProjectAdminTabId = 'lifecycle' | 'compliance' | 'optimizeveg' | 'merge' | 'cloudsync';

export interface NavHistoryEntry {
  view: ShellViewId;
  editorEntryForm?: 'fs882' | 'sivi' | 'fs882-twopage';
  editorPlotNumber?: string;
  mapFocusPlotNumber?: string | null;
  projectAdminTab?: ProjectAdminTabId;
}

export interface ShellReactiveSnapshot {
  state: ProjectState | null;
  startupFailure: StartupState | null;
  view: ShellViewId;
  editorEntryForm: 'fs882' | 'sivi' | 'fs882-twopage';
  editorPlotNumber: string | undefined;
  explicitNewPlot?: boolean;
  editor: FS882EditorHandle | undefined;
  closeState: EditorCloseState | undefined;
  selected: PlotSummary | null;
  page: PlotPage | null;
  offset: number;
  pageSize: number;
  profileNavigation: ProfileNavigation | null;
  busy: boolean;
  editorBusy: boolean;
  companionPanelBusy: boolean;
  transitionWorking: boolean;
  operationBusy: boolean;
  workbenchDirty: boolean;
}

export interface ShellStatePatch {
  view?: ShellViewId;
  busy?: boolean;
  error?: string;
  pausedByGuard?: boolean;
  lastPushedError?: string;
  editorPlotNumber?: string | undefined;
  hasEditorPlotNumber?: boolean;
  explicitNewPlot?: boolean;
  editorEntryForm?: 'fs882' | 'sivi' | 'fs882-twopage';
  selected?: PlotSummary | null;
  page?: PlotPage | null;
  offset?: number;
  hierarchyNodes?: HierarchyNode[];
  profileNavigation?: ProfileNavigation | null;
  standaloneMetadataPlot?: string;
  startupFailure?: StartupState | null;
  closeRequest?: string;
  closeWorking?: boolean;
  closeError?: string;
  transitionWorking?: boolean;
  transitionError?: string;
  pendingTransition?: { contextId: string; run: (contextId: string) => Promise<void> } | null;
  plotFindError?: string;
  plotFindResult?: Awaited<ReturnType<typeof ContextService.LookupScopedPlot>> | null;
}

export interface ShellControllerBridge {
  read: () => ShellReactiveSnapshot;
  patch: (next: ShellStatePatch) => void;
  plotReads: ReadRequests;
  stateReads: ReadRequests;
  bumpPlotRequest: () => void;
  requestTransition: (run: (contextId: string) => Promise<void>, ownedAction?: () => boolean) => Promise<void>;
  navigate: (next: ShellViewId | 'fs882-twopage') => void;
  openProjectMetadata: () => Promise<void>;
  switchContext: (contextId: string, selection: ContextSelection, next?: ShellViewId) => Promise<void>;
  reloadPlotsAndHierarchyAfterReset: (nextState: ProjectState) => Promise<void>;
  reloadCurrentOffsetPlots: () => Promise<void>;
}
