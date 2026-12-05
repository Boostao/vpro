import type { SummaryWorkbookCalculation } from './summaryVegetationWorkbook';
import type { FieldListDesktopState } from './summaryVegetationFieldListDesktop';
import type { SummaryVegetationPreferencesSession } from './summaryVegetationPreferences';
import type { SummaryVegetationQualityPreferencesSession } from './summaryVegetationQualityPreferences';
import type { SummaryVegetationPresentationPreferencesSession } from './summaryVegetationPresentationPreferences';
import type {
  SummaryEnvironmentalLifeformSession,
  SummaryEnvironmentalNumericSession,
  SummaryEnvironmentalPort,
  SummaryEnvironmentalSession,
} from './summaryVegetationEnvironmental';

export interface SummaryVegToastSink {
  success: (title: string, message: string, opts?: Record<string, unknown>) => void;
  warning: (title: string, message: string, opts?: Record<string, unknown>) => void;
  error: (title: string, message: string, opts?: Record<string, unknown>) => void;
  info: (title: string, message: string, opts?: Record<string, unknown>) => void;
}

export interface SummaryVegNotificationTracker {
  lastViewError: string;
  lastPrefReadError: string;
  lastPrefError: string;
  notifiedPrefReceipts: number;
  lastFieldListReadError: string;
}

export interface SavedPresentationDraft {
  title: string;
  includeEnv: boolean;
  createSummary: boolean;
  showCommon: boolean;
  showGuide: boolean;
  constancy: boolean;
}

export interface LoadedWorkbookScopeOptions {
  unitScope?: 'su' | 'hierarchy' | 'none' | 'field';
  unitField?: string;
  breakpointPolicy?: 'lowest' | 'highest';
  combineVariants?: boolean;
  lumpTable?: string;
  includeGoldstreamMetadata?: boolean;
}

export interface SummaryVegOptionsModel {
  project: string;
  projectPath: string;
  su: string;
  suPath: string;
  unavailableScope: boolean;
  contextId: string;
  editHeld: boolean;
  unitScope: 'su' | 'hierarchy' | 'none' | 'field';
  unitField: string;
  breakpointPolicy: 'lowest' | 'highest';
  lumpTable: string;
  lumpTables: string[];
  groupAndOrder: number;
  display: number;
  showClass: number;
  average: number;
  combineVariants: boolean;
  includeGoldstreamMetadata: boolean;
}

export interface SummaryVegOptionsHandlers {
  onUnitScopeChange: (next: 'su' | 'hierarchy' | 'none' | 'field') => void;
  onUnitFieldInput: (next: string) => void;
  onBreakpointPolicyChange: (next: 'lowest' | 'highest') => void;
  onLumpTableChange: (next: string) => void;
  onRefreshLumpTables: () => void;
  onGroupChange: (event: Event) => void;
  onDisplayChange: (event: Event) => void;
  onShowClassChange: (event: Event) => void;
  onAverageChange: (event: Event) => void;
  onCombineVariantsChange: (checked: boolean) => void;
  onIncludeGoldstreamChange: (checked: boolean) => void;
}

export interface SummaryVegPeerModel {
  owner: { contextId: string; project: string; projectPath: string; su: string; suPath: string };
  preferences: SummaryVegetationPreferencesSession | null;
  preferenceView: ReturnType<SummaryVegetationPreferencesSession['view']> | null;
  preferenceReadBusy: boolean;
  preferenceHeld: boolean;
  preferenceInvalid: boolean;
  quality: SummaryVegetationQualityPreferencesSession | null;
  qualityView: ReturnType<SummaryVegetationQualityPreferencesSession['view']> | null;
  qualityMutationHeld: boolean;
  qualityInvalid: boolean;
  qualityUnavailable: boolean;
  presentation: SummaryVegetationPresentationPreferencesSession | null;
  presentationView: ReturnType<SummaryVegetationPresentationPreferencesSession['view']> | null;
  presentationMutationHeld: boolean;
  presentationInvalid: boolean;
  fieldListEnabled: boolean;
  fieldListScopeAvailable: boolean;
  fieldListState: FieldListDesktopState | null;
  fieldListHeld: boolean;
  fieldListBusy: boolean;
  fieldListPeerDisabled: boolean;
  fieldListPeerValidation: string;
  fieldListEnabledFromPresentation: boolean;
  environmentalSession:
    SummaryEnvironmentalSession | SummaryEnvironmentalNumericSession | SummaryEnvironmentalLifeformSession | null;
  environmentalPort: SummaryEnvironmentalPort;
  environmentalNumericEnabled: boolean;
  environmentalLifeformEnabled: boolean;
  environmentalHeld: boolean;
  operationHeldProp: boolean;
  operationHeld: boolean;
  workbookHeld: boolean;
  unavailableScope: boolean;
  viewBusy: boolean;
  viewDraftError: string;
  calculation: SummaryWorkbookCalculation;
  savedPresentation: SavedPresentationDraft | null;
}

export interface SummaryVegPeerHandlers {
  onLoadPreferences: () => void;
  onSavePreferences: () => void;
  onUndoPreferences: () => void;
  onAcknowledgePreferences: () => void;
  onCancelPreferenceRead: () => void;
  onQualityReadBusyChange: (busy: boolean) => void;
  onPresentationReadBusyChange: (busy: boolean) => void;
  onDismissInitialFieldListReadError: () => void;
  onLoadFieldList: () => void;
  onCancelFieldListRead: () => void;
  onFieldListStateChange: () => void;
  onEnvironmentalBusyChange: () => void;
  onWorkbookPreferencesLoaded: (opts: LoadedWorkbookScopeOptions) => void;
  onWorkbookBusyChange: (held: boolean) => void;
}

export function anySummaryVegPeerBusy(
  prefView: { busy?: boolean; blocked?: boolean; draftError?: string } | null | undefined,
  qualReadBusy: boolean,
  qualView: { busy?: boolean; blocked?: boolean; draftError?: string } | null | undefined,
  presReadBusy: boolean,
  presView: { busy?: boolean; blocked?: boolean; draftError?: string } | null | undefined,
  fieldListHeld: boolean,
  environmentalHeld: boolean,
  workbookHeld: boolean
): boolean {
  return (
    isPeerMutationHeld(false, prefView) ||
    Boolean(prefView?.draftError) ||
    isPeerMutationHeld(qualReadBusy, qualView) ||
    Boolean(qualView?.draftError) ||
    isPeerMutationHeld(presReadBusy, presView) ||
    Boolean(presView?.draftError) ||
    fieldListHeld ||
    environmentalHeld ||
    workbookHeld
  );
}

export function isPeerMutationHeld(
  readBusy: boolean,
  view: { busy?: boolean; blocked?: boolean } | null | undefined
): boolean {
  return readBusy || Boolean(view && (view.busy || view.blocked));
}

export function isPeerInvalid(
  view: { draftError?: string; authorityUnknown?: boolean; readError?: string } | null | undefined
): boolean {
  return Boolean(view?.draftError || view?.authorityUnknown || view?.readError);
}

export function isSummaryVegScopeUnavailable(
  contextId: string,
  unitScope: 'su' | 'hierarchy' | 'none' | 'field',
  su: string,
  unitField: string
): boolean {
  return (
    !contextId ||
    (unitScope === 'su' && (su === 'None' || su === 'USysSuTableDynamic')) ||
    (unitScope === 'field' && !unitField.trim())
  );
}

export function extractSavedPresentation(
  view: { initialized?: boolean; draft?: SavedPresentationDraft | null } | null | undefined
): SavedPresentationDraft | null {
  const d = view?.initialized ? view.draft : null;
  if (!d) return null;
  return {
    title: d.title,
    includeEnv: d.includeEnv,
    createSummary: d.createSummary,
    showCommon: d.showCommon,
    showGuide: d.showGuide,
    constancy: d.constancy,
  };
}

export function computeFieldListPeerValidation(
  preferenceInvalid: boolean,
  qualityInvalid: boolean,
  presentationInvalid: boolean
): string {
  if (preferenceInvalid) return 'Resolve Summary options validation.';
  if (qualityInvalid) return 'Resolve Summary quality validation.';
  if (presentationInvalid) return 'Resolve Summary presentation validation.';
  return '';
}

export function isSummaryVegPrefBlocked(
  preferences: unknown,
  viewBusy: boolean,
  operationHeld: boolean,
  fieldListHeld: boolean,
  preferenceHeld: boolean,
  qualityMutationHeld: boolean,
  qualityInvalid: boolean,
  presentationMutationHeld: boolean,
  presentationInvalid: boolean
): boolean {
  return (
    !preferences ||
    viewBusy ||
    operationHeld ||
    fieldListHeld ||
    preferenceHeld ||
    qualityMutationHeld ||
    qualityInvalid ||
    presentationMutationHeld ||
    presentationInvalid
  );
}

export function buildSummaryVegWorkbookCalculation(input: {
  average: number;
  display: number;
  showClass: number;
  groupAndOrder: number;
  workbookConstancy: boolean;
  unitScope: 'su' | 'hierarchy' | 'none' | 'field';
  unitField: string;
  breakpointPolicy: 'lowest' | 'highest';
  hierarchyHeaderEnabled: boolean;
  effectiveCombineVariants: boolean;
  lumpTable: string;
  includeGoldstreamMetadata: boolean;
}): SummaryWorkbookCalculation {
  const {
    average,
    display,
    showClass,
    groupAndOrder,
    workbookConstancy,
    unitScope,
    unitField,
    breakpointPolicy,
    hierarchyHeaderEnabled,
    effectiveCombineVariants,
    lumpTable,
    includeGoldstreamMetadata,
  } = input;
  return {
    average,
    display: workbookConstancy ? 1 : display,
    showClass,
    ...(workbookConstancy
      ? { groupAndOrder: 13, constancy: true as const }
      : groupAndOrder !== 11
        ? { groupAndOrder }
        : {}),
    ...(unitScope !== 'su' ? { unitScope } : {}),
    ...(unitScope === 'field' && unitField.trim() ? { unitField: unitField.trim() } : {}),
    ...(unitScope === 'hierarchy' ? { breakpointPolicy } : {}),
    ...(hierarchyHeaderEnabled ? { hierarchyHeader: true } : {}),
    ...(effectiveCombineVariants ? { combineVariants: true } : {}),
    ...(lumpTable ? { lumpTable } : {}),
    ...(includeGoldstreamMetadata ? { includeGoldstreamMetadata: true } : {}),
  };
}

export function buildSummaryVegConfiguredPayload(input: {
  unitScope: 'su' | 'hierarchy' | 'none' | 'field';
  unitField: string;
  hierarchyHeaderEnabled: boolean;
  breakpointPolicy: 'lowest' | 'highest';
  effectiveCombineVariants: boolean;
  lumpTable: string;
  average: number;
  display: number;
  showClass: number;
  groupAndOrder: number;
  showCommon: boolean;
  showGuide: boolean;
  workbookConstancy: boolean;
  includeGoldstreamMetadata: boolean;
}): string {
  const effectiveShowClass = input.display === 4 || input.display === 5 ? input.showClass || 1 : 0;
  const references =
    input.showCommon || input.showGuide ? { showCommon: input.showCommon, useGuideNames: input.showGuide } : undefined;
  return JSON.stringify({
    useSavedPreferences: false,
    unitScope: input.unitScope,
    ...(input.unitScope === 'field' ? { unitField: input.unitField.trim() } : {}),
    hierarchyHeader: input.hierarchyHeaderEnabled,
    ...(input.unitScope === 'hierarchy' ? { breakpointPolicy: input.breakpointPolicy } : {}),
    combineVariants: input.effectiveCombineVariants,
    ...(input.lumpTable ? { lumpTable: input.lumpTable } : {}),
    average: input.average,
    display: input.display,
    showClass: effectiveShowClass,
    ...(input.groupAndOrder !== 11 ? { groupAndOrder: input.groupAndOrder } : {}),
    ...(references ? { references } : {}),
    ...(input.workbookConstancy ? { constancy: true } : {}),
    includeGoldstreamMetadata: input.includeGoldstreamMetadata,
  });
}
