import type { ProjectPlotProfileFilterRequest } from '../../bindings/github.com/boostao/vpro/app';
import type { EditLockState } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import type { projectState } from '../shared/state';
import type { ClassicCardId } from './classicFS882Helpers';
import type { AvailablePlotOption } from './FS882TwoPagePlotPrompt.svelte';
import type { EditorCloseState } from './fs882FormSivi';

export type ProjectStateValue = Parameters<Parameters<typeof projectState.subscribe>[0]>[0];

export type FS882TabId = 'site' | 'soils' | 'veg' | 'mensuration' | 'vegOther' | 'other' | 'audit' | 'siviParent';

export interface FS882DiagnosticsState {
  plotNumber: string;
  header: Record<string, unknown> | null;
  humus: Record<string, unknown>[];
  mineral: Record<string, unknown>[];
}

export interface FS882FormBaseProps {
  plotNumber?: string;
  neighborPlots?: string[];
  contextId: string;
  onSaved?: (p: string) => void | Promise<void>;
  onClosed?: () => void;
  onBusyChange?: (busy: boolean) => void;
  onFindPlot?: () => void;
  onSelectPlot?: (plotNumber: string) => void;
  onNewPlot?: () => void;
  onProfileNavigation?: (proposal: ProjectPlotProfileFilterRequest, contextId: string) => Promise<void>;
  onProfileSUReview?: (proposal: ProjectPlotProfileFilterRequest, contextId: string) => Promise<void>;
  availablePlots?: AvailablePlotOption[];
  onSelectPlotForTwoPage?: (plotNumber: string) => void;
  onSwitchTo6x4NewPlot?: () => void;
  canUndoPlotDelete?: boolean;
  onCopyPlotToNumber?: (sourcePlot: string, targetPlot: string) => Promise<void>;
  onRemovePlotAction?: (sourcePlot: string, cleanProjectName: string) => Promise<void>;
  onGoToMap?: (plotNumber: string) => void;
}

export interface FS882ControllerDeps {
  contextId: string;
  getEntryForm: () => 'fs882' | 'sivi' | 'fs882-twopage';
  getPlotNumber: () => string | undefined;
  getNeighborPlots?: () => string[];
  getProjectState: () => ProjectStateValue;
  setSuccess: (msg: string | null, markNotified?: boolean) => void;
  onSaved?: (p: string) => void | Promise<void>;
  onBusyChange?: (busy: boolean) => void;
  onDiagnosticsContextChange?: (state: FS882DiagnosticsState) => void;
  onStepPrevPlot?: () => void;
  onStepNextPlot?: () => void;
  onSwitchClassicCard?: (card: ClassicCardId) => void;
}

export interface SubEditorHandle {
  getCloseState(): EditorCloseState;
  undo(): void;
  hasUnsavedChanges?(): boolean;
}

export interface TwoPageEditorHandle extends SubEditorHandle {
  getDraftState?(): EditorCloseState;
  saveForClose?(): Promise<boolean>;
  canOpenMetadataEditor?(): boolean;
  openMetadataEditor?(): void;
}

export const FS882_TABS: readonly {
  id: FS882TabId;
  label: string;
  helpId?: string;
  sivi?: boolean;
  card?: boolean;
}[] = [
  { id: 'site', label: 'Card 1: Site', helpId: 'site.moisture_regime', card: true },
  { id: 'soils', label: 'Card 2: Soil', helpId: 'humus.upper_lower_depth', card: true },
  { id: 'veg', label: 'Card 3: Vegetation', helpId: 'veg.covers', card: true },
  { id: 'mensuration', label: 'Card 4: Mensuration', card: true },
  { id: 'vegOther', label: 'Veg Other', helpId: 'veg.species' },
  { id: 'other', label: 'Other Data' },
  { id: 'audit', label: 'Audit Trail' },
];

export const SIVI_TABS: readonly { id: FS882TabId; label: string; helpId?: string; sivi?: boolean }[] = [
  { id: 'siviParent', label: 'Plot & Site Description', helpId: 'sivi.plot_type', sivi: true },
  { id: 'veg', label: 'Vegetation', helpId: 'veg.covers' },
];

export function makeLockedEditState(reason: string): EditLockState {
  return {
    locked: true,
    reason,
    signedIn: false,
    userId: '',
    displayName: '',
    role: '',
    identityProvider: '',
    canEditCurrentProject: false,
    isBecMasterProject: false,
    oidcConfigured: false,
    devFallbackAvailable: false,
  };
}
