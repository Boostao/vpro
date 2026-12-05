import { validateProjectNameInput, parseLiteralTokenList } from './projectAdminWorkbench';
import { ContextService } from '../../bindings/github.com/boostao/vpro/app';
import { notifications } from '../shell/notificationService.svelte';
import {
  describeConnectionProbeOutcome,
  describeSessionConfigOutcome,
  describeVerifyAuditChainOutcome,
} from './cloudSyncOutcomes';
import type {
  AuditChainVerification,
  CloudConfigStatus,
  CloudConnectionReport,
  CloudOpOutcome,
  CloudRoleMode,
  CloudSyncPort,
  RememberedSessionOverrides,
  SessionConfigRequest,
  SessionOverrideFields,
} from './cloudSyncTypes';

export { validateProjectNameInput, parseLiteralTokenList, notifications };

export { CUSTODIAN_PROTECTED_FIELDS, MAX_SNAPSHOT_TAG_LENGTH } from './cloudSyncTypes';
export type {
  AuditChainVerification,
  CloudAuthSessionLike,
  CloudConfigStatus,
  CloudConnectionReport,
  CloudMergeConflictItem,
  CloudMergePlotPreview,
  CloudMergeResolution,
  CloudOpOutcome,
  CloudRoleMode,
  CloudSyncPort,
  CloudTransportMode,
  CloudUserSpeciesManifest,
  CloudUserSpeciesRecord,
  CreateSnapshotExtras,
  CreateSnapshotRequest,
  DownloadLogEntry,
  ExecuteStagingMergeOpts,
  ListSubmissionsFilter,
  ProvisionalSpeciesDiff,
  PublishStandardsRequest,
  PublishStandardsResult,
  PullStandardsResult,
  PullSubsetRequest,
  PullSubsetResult,
  RejectSubmissionRequest,
  RememberedSessionOverrides,
  SchemaBootstrapResult,
  SeedBaselineRequest,
  SeedBaselineResult,
  SessionConfigRequest,
  SessionOverrideFields,
  SnapshotRecord,
  StagingMergeExecuteRequest,
  StagingMergePreview,
  StagingMergePreviewRequest,
  StagingMergeResult,
  StagingPreflightPreview,
  StagingSubmissionDetail,
  StagingSubmissionSummary,
  SubmitStagingRequest,
  SubmitStagingResult,
  SubsetFilter,
  SubsetFilterDraftInput,
  SubsetPreview,
} from './cloudSyncTypes';

export {
  formatAuditChainBannerSummary,
  formatCloudRoleLabel,
  formatCloudServerLabel,
  formatCloudSyncError,
  isVProAccountCloudMode,
  isVproCustodianAccount,
  pushCloudSyncNotification,
  redactCloudSecrets,
  resolveDefaultCloudRoleMode,
  shouldShowSignedInCloudDatabaseNotice,
  toSelectableCloudRoleMode,
} from './cloudSyncErrors';

export {
  buildCreateSnapshotPayload,
  buildInitialCloudMergeFieldResolutions,
  buildPublishStandardsPayload,
  buildPullSubsetPayload,
  buildSeedBaselinePayload,
  buildSessionConfigPayload,
  buildStagingMergeExecPayload,
  buildStagingSubmitRequest,
  buildSubmissionsFilter,
  buildSubsetFilterDraft,
  buildSubsetFilterFromInputs,
  canUploadStagingSubmission,
  checkRejectSubmissionDraft,
  checkSeedBaselinePath,
  checkStagingSubmitGate,
  combineCloudMergeItems,
  isCustodianProtectedConflict,
  parseAuditChainLimitInput,
  parseBboxInput,
  parseSessionPortInput,
  updateCloudMergeResolutionMap,
  validateSnapshotTagInput,
} from './cloudSyncPayloads';

export {
  describeBootstrapSchemasOutcome,
  describeCreateSnapshotOutcome,
  describeExecuteStagingMergeOutcome,
  describeInspectSubmissionOutcome,
  describePreviewStagingMergeOutcome,
  describePreviewSubsetOutcome,
  describePublishStandardsOutcome,
  describePullStandardsOutcome,
  describePullSubsetOutcome,
  describeRejectSubmissionOutcome,
  describeSeedBaselineOutcome,
  describeSnapshotsLedgerOutcome,
  describeStagingPreflightOutcome,
  describeSubmissionsListOutcome,
  describeSubmitStagingOutcome,
} from './cloudSyncOutcomes';

let rememberedSessionOverrides: RememberedSessionOverrides | null = null;

function getRememberedSessionOverrides(): RememberedSessionOverrides | null {
  return rememberedSessionOverrides ? { ...rememberedSessionOverrides } : null;
}

function setRememberedSessionOverrides(next: RememberedSessionOverrides): void {
  rememberedSessionOverrides = {
    host: next.host,
    port: next.port,
    database: next.database,
    sslMode: next.sslMode,
    user: next.user,
    adminUser: next.adminUser,
  };
}

function clearRememberedSessionOverrides(): void {
  rememberedSessionOverrides = null;
}

export const defaultCloudSyncPort: CloudSyncPort = {
  getCloudSyncConfigStatus: () => ContextService.GetCloudSyncConfigStatus() as never,
  configureCloudSyncSession: (req) => ContextService.ConfigureCloudSyncSession(req) as never,
  testCloudConnection: () => ContextService.TestCloudConnection() as never,
  bootstrapCloudSchemas: () => ContextService.BootstrapCloudSchemas() as never,
  verifyBECMasterAuditChain: (limit = 0) => ContextService.VerifyBECMasterAuditChain(limit) as never,
  publishStandardsToCloud: (contextId, req) => ContextService.PublishStandardsToCloud(contextId, req) as never,
  seedBECMasterBaseline: (req) => ContextService.SeedBECMasterBaseline(req) as never,
  pullCloudStandards: (contextId) => ContextService.PullCloudStandards(contextId) as never,
  previewBECMasterSubset: (filter) => ContextService.PreviewBECMasterSubset(filter) as never,
  pullBECMasterSubset: (contextId, req) => ContextService.PullBECMasterSubset(contextId, req) as never,
  previewStagingSubmission: (contextId, useActiveSu) =>
    ContextService.PreviewStagingSubmission(contextId, useActiveSu) as never,
  submitProjectToStaging: (contextId, req) => ContextService.SubmitProjectToStaging(contextId, req) as never,
  listStagingSubmissions: (filter) => ContextService.ListStagingSubmissions(filter) as never,
  getStagingSubmissionDetail: (submissionId) => ContextService.GetStagingSubmissionDetail(submissionId) as never,
  previewStagingToMasterMerge: (req) => ContextService.PreviewStagingToMasterMerge(req) as never,
  executeStagingToMasterMerge: (req) => ContextService.ExecuteStagingToMasterMerge(req) as never,
  rejectStagingSubmission: (req) => ContextService.RejectStagingSubmission(req) as never,
  createBECMasterSnapshot: (contextId, req) => ContextService.CreateBECMasterSnapshot(contextId, req) as never,
  listBECMasterSnapshots: () => ContextService.ListBECMasterSnapshots() as never,
  listBECMasterDownloadLog: (limit) => ContextService.ListBECMasterDownloadLog(limit) as never,
};

export function resolveInitialSessionFields(
  status: CloudConfigStatus,
  fallback: SessionOverrideFields
): SessionOverrideFields {
  if (status.sessionOverride) {
    const remembered = getRememberedSessionOverrides();
    if (remembered) {
      return {
        host: remembered.host,
        port: remembered.port !== '' ? remembered.port : status.port > 0 ? String(status.port) : '5432',
        database: remembered.database !== '' ? remembered.database : status.database || '',
        sslMode: remembered.sslMode !== '' ? remembered.sslMode : status.sslMode || 'require',
        user: remembered.user,
        adminUser: remembered.adminUser,
      };
    }
  } else {
    clearRememberedSessionOverrides();
  }
  return {
    host: fallback.host,
    port: status.port > 0 ? String(status.port) : fallback.port,
    database: status.database || fallback.database,
    sslMode: status.sslMode || fallback.sslMode,
    user: fallback.user,
    adminUser: fallback.adminUser,
  };
}

function reconcileAppliedSessionFields(
  clearOverrides: boolean,
  raw: SessionOverrideFields,
  parsedPort: number | undefined,
  status: CloudConfigStatus,
  prevRemembered: SessionOverrideFields | null
): SessionOverrideFields {
  if (clearOverrides) {
    clearRememberedSessionOverrides();
    return {
      host: '',
      port: status.port > 0 ? String(status.port) : '5432',
      database: status.database || '',
      sslMode: status.sslMode || 'require',
      user: '',
      adminUser: '',
    };
  }
  const host = raw.host.trim() || (status.sessionOverride ? (prevRemembered?.host ?? '') : '');
  const database = raw.database.trim() || status.database || '';
  const sslMode = raw.sslMode.trim() || status.sslMode || 'require';
  const user = raw.user.trim() || (status.sessionOverride ? (prevRemembered?.user ?? '') : '');
  const adminUser = raw.adminUser.trim() || (status.sessionOverride ? (prevRemembered?.adminUser ?? '') : '');
  if (status.sessionOverride) {
    setRememberedSessionOverrides({
      host,
      port: parsedPort !== undefined ? String(parsedPort) : (prevRemembered?.port ?? ''),
      database,
      sslMode,
      user,
      adminUser,
    });
  } else {
    clearRememberedSessionOverrides();
  }
  return { host, port: raw.port, database, sslMode, user, adminUser };
}

export async function executeSessionConfigApply(
  port: CloudSyncPort,
  req: SessionConfigRequest,
  clearOverrides: boolean,
  rawFields: SessionOverrideFields,
  parsedPort: number | undefined,
  isCurrent: () => boolean
): Promise<{ fields: SessionOverrideFields; status: CloudConfigStatus; outcome: CloudOpOutcome } | null> {
  const prevRemembered = getRememberedSessionOverrides();
  const status = await port.configureCloudSyncSession(req);
  if (!isCurrent()) return null;
  const fields = reconcileAppliedSessionFields(clearOverrides, rawFields, parsedPort, status, prevRemembered);
  return { fields, status, outcome: describeSessionConfigOutcome(clearOverrides, status) };
}

export async function executeConnectionProbe(
  port: CloudSyncPort,
  currentRole: CloudRoleMode | undefined,
  roleReq: { roleMode: CloudRoleMode },
  isCurrent: () => boolean,
  hooks: {
    onRoleConfigured: (status: CloudConfigStatus) => void;
    onReport: (report: CloudConnectionReport | null) => void;
  },
  skipRoleConfigure = false
): Promise<CloudOpOutcome | void> {
  try {
    if (!skipRoleConfigure && currentRole !== roleReq.roleMode) {
      const status = await port.configureCloudSyncSession(roleReq);
      if (!isCurrent()) return;
      hooks.onRoleConfigured(status);
    }
    const report = await port.testCloudConnection();
    if (!isCurrent()) return;
    hooks.onReport(report);
    return describeConnectionProbeOutcome(report);
  } catch (cause) {
    if (isCurrent()) hooks.onReport(null);
    throw cause;
  }
}

export async function executeVerifyAuditChain(
  port: CloudSyncPort,
  limit: number,
  isCurrent: () => boolean,
  onResult: (next: AuditChainVerification | null) => void
): Promise<CloudOpOutcome | void> {
  try {
    const res = await port.verifyBECMasterAuditChain(limit);
    if (!isCurrent()) return;
    onResult(res);
    return describeVerifyAuditChainOutcome(res);
  } catch (cause) {
    if (isCurrent()) onResult(null);
    throw cause;
  }
}
