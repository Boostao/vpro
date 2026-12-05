import type { SummaryWorkbookCalculation } from './summaryVegetationWorkbook';
import type { SummaryEnvironmentalPort } from './summaryVegetationEnvironmental';
import {
  buildSummaryVegWorkbookCalculation,
  extractSavedPresentation,
  isSummaryVegScopeUnavailable,
  type SummaryVegOptionsModel,
  type SummaryVegPeerModel,
} from './summaryVegetationReportModels';

function isSummaryVegPreviewDisabled(input: {
  unavailableScope: boolean;
  viewBusy: boolean;
  operationHeld: boolean;
  fieldListHeld: boolean;
  preferenceHeld: boolean;
  preferenceInvalid: boolean;
  qualityMutationHeld: boolean;
  qualityUnavailable: boolean;
  presentationMutationHeld: boolean;
  presentationInvalid: boolean;
  viewDraftError: string;
  hasPreferences: boolean;
  prefInitialized: boolean;
}): boolean {
  return (
    input.unavailableScope ||
    input.viewBusy ||
    input.operationHeld ||
    input.fieldListHeld ||
    input.preferenceHeld ||
    input.preferenceInvalid ||
    input.qualityMutationHeld ||
    input.qualityUnavailable ||
    input.presentationMutationHeld ||
    input.presentationInvalid ||
    Boolean(input.viewDraftError) ||
    (input.hasPreferences && !input.prefInitialized)
  );
}

function isSummaryVegSavedPreviewDisabled(input: {
  contextId: string;
  su: string;
  suPath: string;
  viewBusy: boolean;
  operationHeld: boolean;
  fieldListHeld: boolean;
  preferenceHeld: boolean;
  qualityMutationHeld: boolean;
  presentationMutationHeld: boolean;
}): boolean {
  return (
    !input.contextId ||
    !input.su ||
    input.su === 'None' ||
    !input.suPath ||
    input.viewBusy ||
    input.operationHeld ||
    input.fieldListHeld ||
    input.preferenceHeld ||
    input.qualityMutationHeld ||
    input.presentationMutationHeld
  );
}

function packSummaryVegOptionsModel(
  owner: { contextId: string; project: string; projectPath: string; su: string; suPath: string },
  unavailableScope: boolean,
  editHeld: boolean,
  unitScope: 'su' | 'hierarchy' | 'none' | 'field',
  unitField: string,
  breakpointPolicy: 'lowest' | 'highest',
  lumpTable: string,
  lumpTables: string[],
  viewState: { groupAndOrder: number; display: number; showClass: number; average: number },
  combineVariants: boolean,
  includeGoldstreamMetadata: boolean
): SummaryVegOptionsModel {
  return {
    project: owner.project,
    projectPath: owner.projectPath,
    su: owner.su,
    suPath: owner.suPath,
    unavailableScope,
    contextId: owner.contextId,
    editHeld,
    unitScope,
    unitField,
    breakpointPolicy,
    lumpTable,
    lumpTables,
    groupAndOrder: viewState.groupAndOrder,
    display: viewState.display,
    showClass: viewState.showClass,
    average: viewState.average,
    combineVariants,
    includeGoldstreamMetadata,
  };
}

function packSummaryVegPeerModel(
  owner: SummaryVegPeerModel['owner'],
  pref: readonly [SummaryVegPeerModel['preferences'], SummaryVegPeerModel['preferenceView'], boolean, boolean, boolean],
  qual: readonly [SummaryVegPeerModel['quality'], SummaryVegPeerModel['qualityView'], boolean, boolean, boolean],
  pres: readonly [
    SummaryVegPeerModel['presentation'],
    SummaryVegPeerModel['presentationView'],
    boolean,
    boolean,
    SummaryVegPeerModel['savedPresentation'],
  ],
  fl: readonly [boolean, boolean, SummaryVegPeerModel['fieldListState'], boolean, boolean, boolean, string, boolean],
  env: readonly [
    SummaryVegPeerModel['environmentalSession'],
    SummaryVegPeerModel['environmentalPort'],
    boolean,
    boolean,
    boolean,
  ],
  opsState: readonly [boolean, boolean, boolean, boolean, boolean, string, SummaryWorkbookCalculation]
): SummaryVegPeerModel {
  return {
    owner,
    preferences: pref[0],
    preferenceView: pref[1],
    preferenceReadBusy: pref[2],
    preferenceHeld: pref[3],
    preferenceInvalid: pref[4],
    quality: qual[0],
    qualityView: qual[1],
    qualityMutationHeld: qual[2],
    qualityInvalid: qual[3],
    qualityUnavailable: qual[4],
    presentation: pres[0],
    presentationView: pres[1],
    presentationMutationHeld: pres[2],
    presentationInvalid: pres[3],
    savedPresentation: pres[4],
    fieldListEnabled: fl[0],
    fieldListScopeAvailable: fl[1],
    fieldListState: fl[2],
    fieldListHeld: fl[3],
    fieldListBusy: fl[4],
    fieldListPeerDisabled: fl[5],
    fieldListPeerValidation: fl[6],
    fieldListEnabledFromPresentation: fl[7],
    environmentalSession: env[0],
    environmentalPort: env[1],
    environmentalNumericEnabled: env[2],
    environmentalLifeformEnabled: env[3],
    environmentalHeld: env[4],
    operationHeldProp: opsState[0],
    operationHeld: opsState[1],
    workbookHeld: opsState[2],
    unavailableScope: opsState[3],
    viewBusy: opsState[4],
    viewDraftError: opsState[5],
    calculation: opsState[6],
  };
}

export function deriveSummaryVegVm(input: {
  owner: SummaryVegPeerModel['owner'];
  editHeld: boolean;
  unitScope: 'su' | 'hierarchy' | 'none' | 'field';
  unitField: string;
  breakpointPolicy: 'lowest' | 'highest';
  combineVariants: boolean;
  lumpTable: string;
  lumpTables: string[];
  includeGoldstreamMetadata: boolean;
  viewState: {
    average: number;
    display: number;
    showClass: number;
    groupAndOrder: number;
    busy: boolean;
    draftError: string;
  };
  operationHeldProp: boolean;
  operationHeld: boolean;
  workbookHeld: boolean;
  environmentalHeld: boolean;
  fieldListHeld: boolean;
  fieldListBusy: boolean;
  preferences: SummaryVegPeerModel['preferences'];
  preferenceView: SummaryVegPeerModel['preferenceView'];
  preferenceReadBusy: boolean;
  preferenceHeld: boolean;
  preferenceInvalid: boolean;
  quality: SummaryVegPeerModel['quality'];
  qualityView: SummaryVegPeerModel['qualityView'];
  qualityMutationHeld: boolean;
  qualityInvalid: boolean;
  presentation: SummaryVegPeerModel['presentation'];
  presentationView: SummaryVegPeerModel['presentationView'];
  presentationMutationHeld: boolean;
  presentationInvalid: boolean;
  fieldListEnabled: boolean;
  fieldListScopeAvailable: boolean;
  fieldListState: SummaryVegPeerModel['fieldListState'];
  fieldListPeerDisabled: boolean;
  fieldListPeerValidation: string;
  fieldListEnabledFromPresentation: boolean;
  environmentalSession: SummaryVegPeerModel['environmentalSession'];
  envDesk: {
    summaryEnvironmentalPort?: SummaryEnvironmentalPort;
    summaryEnvironmentalNumericEnabled?: boolean;
    summaryEnvironmentalLifeformEnabled?: boolean;
  };
}) {
  const unavailableScope = isSummaryVegScopeUnavailable(
    input.owner.contextId,
    input.unitScope,
    input.owner.su,
    input.unitField
  );
  const workbookConstancy = !!input.presentationView?.initialized && input.presentationView.draft?.constancy === true;
  const hierarchyHeaderEnabled = !!input.presentationView?.draft?.hierarchyHeader;
  const effectiveCombineVariants = input.combineVariants || !!input.presentationView?.draft?.combineVariants;
  const qualityUnavailable = !!input.quality && (!input.qualityView?.saved || input.qualityInvalid);
  const savedPresentation = extractSavedPresentation(input.presentationView);
  const calcArgs = {
    average: input.viewState.average,
    display: input.viewState.display,
    showClass: input.viewState.showClass,
    groupAndOrder: input.viewState.groupAndOrder,
    workbookConstancy,
    unitScope: input.unitScope,
    unitField: input.unitField,
    breakpointPolicy: input.breakpointPolicy,
    hierarchyHeaderEnabled,
    effectiveCombineVariants,
    lumpTable: input.lumpTable,
    includeGoldstreamMetadata: input.includeGoldstreamMetadata,
  };
  const useConfigured =
    input.unitScope !== 'su' ||
    hierarchyHeaderEnabled ||
    effectiveCombineVariants ||
    input.lumpTable !== '' ||
    input.includeGoldstreamMetadata ||
    !!input.qualityView?.saved?.enforce;
  const calculation = buildSummaryVegWorkbookCalculation(calcArgs);
  const previewDisabled = isSummaryVegPreviewDisabled({
    unavailableScope,
    viewBusy: input.viewState.busy,
    operationHeld: input.operationHeld,
    fieldListHeld: input.fieldListHeld,
    preferenceHeld: input.preferenceHeld,
    preferenceInvalid: input.preferenceInvalid,
    qualityMutationHeld: input.qualityMutationHeld,
    qualityUnavailable,
    presentationMutationHeld: input.presentationMutationHeld,
    presentationInvalid: input.presentationInvalid,
    viewDraftError: input.viewState.draftError,
    hasPreferences: !!input.preferences,
    prefInitialized: !!input.preferenceView?.initialized,
  });
  const savedPreviewDisabled = isSummaryVegSavedPreviewDisabled({
    contextId: input.owner.contextId,
    su: input.owner.su,
    suPath: input.owner.suPath,
    viewBusy: input.viewState.busy,
    operationHeld: input.operationHeld,
    fieldListHeld: input.fieldListHeld,
    preferenceHeld: input.preferenceHeld,
    qualityMutationHeld: input.qualityMutationHeld,
    presentationMutationHeld: input.presentationMutationHeld,
  });
  const optionsModel = packSummaryVegOptionsModel(
    input.owner,
    unavailableScope,
    input.editHeld,
    input.unitScope,
    input.unitField,
    input.breakpointPolicy,
    input.lumpTable,
    input.lumpTables,
    input.viewState,
    input.combineVariants,
    input.includeGoldstreamMetadata
  );
  const peerModel = packSummaryVegPeerModel(
    input.owner,
    [input.preferences, input.preferenceView, input.preferenceReadBusy, input.preferenceHeld, input.preferenceInvalid],
    [input.quality, input.qualityView, input.qualityMutationHeld, input.qualityInvalid, qualityUnavailable],
    [
      input.presentation,
      input.presentationView,
      input.presentationMutationHeld,
      input.presentationInvalid,
      savedPresentation,
    ],
    [
      input.fieldListEnabled,
      input.fieldListScopeAvailable,
      input.fieldListState,
      input.fieldListHeld,
      input.fieldListBusy,
      input.fieldListPeerDisabled,
      input.fieldListPeerValidation,
      input.fieldListEnabledFromPresentation,
    ],
    [
      input.environmentalSession,
      input.envDesk.summaryEnvironmentalPort as SummaryEnvironmentalPort,
      Boolean(input.envDesk.summaryEnvironmentalNumericEnabled),
      Boolean(input.envDesk.summaryEnvironmentalLifeformEnabled),
      input.environmentalHeld,
    ],
    [
      input.operationHeldProp,
      input.operationHeld,
      input.workbookHeld,
      unavailableScope,
      input.viewState.busy,
      input.viewState.draftError,
      calculation,
    ]
  );
  return { calcArgs, useConfigured, previewDisabled, savedPreviewDisabled, optionsModel, peerModel };
}
