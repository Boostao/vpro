import { wellFormedUTF16 } from '../entry/qualityEditor';
import { parseLiteralTokenList } from './projectAdminWorkbench';
import {
  CUSTODIAN_PROTECTED_FIELDS,
  type CloudMergeConflictItem,
  type CloudMergeResolution,
  type CloudRoleMode,
  type CreateSnapshotRequest,
  type ListSubmissionsFilter,
  type PublishStandardsRequest,
  type PullSubsetRequest,
  type RejectSubmissionRequest,
  type SeedBaselineRequest,
  type SessionConfigRequest,
  type StagingMergeExecuteRequest,
  type StagingMergePreview,
  type StagingPreflightPreview,
  type StagingSubmissionDetail,
  type SubmitStagingRequest,
  type SubsetFilter,
  type SubsetFilterDraftInput,
} from './cloudSyncTypes';

export function parseSessionPortInput(raw: string | number | null | undefined): {
  port?: number;
  error: string | null;
} {
  const trimmed = String(raw ?? '').trim();
  if (trimmed === '') {
    return { port: undefined, error: null };
  }
  const parsed = Number(trimmed);
  if (!Number.isSafeInteger(parsed) || parsed < 1 || parsed > 65535) {
    return { error: 'Server port must be an integer between 1 and 65535.' };
  }
  return { port: parsed, error: null };
}

export function parseAuditChainLimitInput(raw: string | number | null | undefined): {
  limit: number;
  error: string | null;
} {
  const trimmed = String(raw ?? '').trim();
  if (trimmed === '') {
    return { limit: 0, error: null };
  }
  const parsed = Number(trimmed);
  if (!Number.isSafeInteger(parsed) || parsed < 0) {
    return { limit: 0, error: 'Audit limit must be a non-negative integer (0 = all).' };
  }
  return { limit: parsed, error: null };
}

export function parseBboxInput(raw: string | null | undefined): { bbox?: number[]; error: string | null } {
  const trimmed = String(raw ?? '').trim();
  if (trimmed === '') {
    return { bbox: undefined, error: null };
  }
  const parts = trimmed.split(/[\s,]+/).filter(Boolean);
  if (parts.length !== 4) {
    return { error: 'Bounding box requires 4 numbers: minLon, minLat, maxLon, maxLat.' };
  }
  const nums = parts.map(Number);
  if (nums.some((n) => !Number.isFinite(n))) {
    return { error: 'Bounding box values must be finite decimal degrees.' };
  }
  const [minLon, minLat, maxLon, maxLat] = nums;
  if (minLon < -180 || maxLon > 180 || minLon >= maxLon) {
    return { error: 'Bounding box longitudes must satisfy -180 <= minLon < maxLon <= 180.' };
  }
  if (minLat < -90 || maxLat > 90 || minLat >= maxLat) {
    return { error: 'Bounding box latitudes must satisfy -90 <= minLat < maxLat <= 90.' };
  }
  return { bbox: [minLon, minLat, maxLon, maxLat], error: null };
}

export function buildSubsetFilterDraft(input: SubsetFilterDraftInput): {
  filter: SubsetFilter | null;
  error: string | null;
} {
  const zones = parseLiteralTokenList(input.zonesRaw);
  const subzones = parseLiteralTokenList(input.subzonesRaw);
  const projectIds = parseLiteralTokenList(input.projectIdsRaw);
  const plotNumbers = parseLiteralTokenList(input.plotNumbersRaw);

  for (const plot of plotNumbers) {
    if (!wellFormedUTF16(plot) || plot.includes('\0') || plot.length > 7) {
      return {
        filter: null,
        error: `Plot number "${plot}" exceeds 7 UTF-16 code units or contains invalid characters.`,
      };
    }
  }

  const bboxParsed = parseBboxInput(input.bboxRaw);
  if (bboxParsed.error) {
    return { filter: null, error: bboxParsed.error };
  }

  let limit: number | undefined;
  const limitTrimmed = String(input.limitRaw ?? '').trim();
  if (limitTrimmed !== '') {
    const parsed = Number(limitTrimmed);
    if (!Number.isSafeInteger(parsed) || parsed <= 0) {
      return { filter: null, error: 'Subset plot limit must be a positive integer.' };
    }
    limit = parsed;
  }

  const allowFullCheckout = !!input.allowFullCheckout;
  const hasRegionalFilter =
    zones.length > 0 || subzones.length > 0 || projectIds.length > 0 || plotNumbers.length > 0 || !!bboxParsed.bbox;

  if (!hasRegionalFilter && !allowFullCheckout) {
    return {
      filter: null,
      error:
        'Specify at least one regional filter (Zone, Subzone, Project ID, Plot Number, or Bounding Box), or enable full checkout.',
    };
  }

  const filter: SubsetFilter = {};
  if (zones.length > 0) filter.zones = zones;
  if (subzones.length > 0) filter.subzones = subzones;
  if (projectIds.length > 0) filter.projectIds = projectIds;
  if (plotNumbers.length > 0) filter.plotNumbers = plotNumbers;
  if (bboxParsed.bbox) filter.bbox = bboxParsed.bbox;
  if (limit !== undefined) filter.limit = limit;
  if (allowFullCheckout) filter.allowFullCheckout = true;

  return { filter, error: null };
}

export function canUploadStagingSubmission(
  preflight: StagingPreflightPreview | null,
  activeRoleMode: CloudRoleMode,
  custodianOverride: boolean
): boolean {
  if (!preflight) return false;
  if (preflight.compliancePassed) return true;
  return activeRoleMode === 'custodian' && custodianOverride;
}

export function isCustodianProtectedConflict(
  item: Pick<CloudMergeConflictItem, 'field' | 'custodianProtected'>
): boolean {
  if (item.custodianProtected) return true;
  const lower = item.field.toLowerCase();
  return CUSTODIAN_PROTECTED_FIELDS.some((f) => f.toLowerCase() === lower);
}

export function buildInitialCloudMergeFieldResolutions(
  preview: StagingMergePreview
): Record<string, CloudMergeResolution> {
  const map: Record<string, CloudMergeResolution> = {};
  for (const item of preview.custodianProtectedDiffs ?? []) {
    map[item.conflictId] = 'keep_target';
  }
  return map;
}

export function validateSnapshotTagInput(raw: string): string | null {
  if (typeof raw !== 'string' || !wellFormedUTF16(raw) || raw.includes('\0')) {
    return 'Snapshot tag must be well-formed Unicode without NUL characters.';
  }
  const trimmed = raw.trim();
  if (trimmed === '' || trimmed !== raw) {
    return 'Snapshot tag is required and cannot contain leading or trailing spaces.';
  }
  if (!/^[A-Za-z0-9._-]{1,80}$/.test(trimmed)) {
    return 'Snapshot tag may use only ASCII letters, digits, dots, underscores, or hyphens (max 80 characters).';
  }
  return null;
}

export function combineCloudMergeItems(preview: StagingMergePreview | null): CloudMergeConflictItem[] {
  if (!preview) return [];
  const seen = new Set<string>();
  const list: CloudMergeConflictItem[] = [];
  for (const item of [...(preview.custodianProtectedDiffs ?? []), ...(preview.conflicts ?? [])]) {
    if (!seen.has(item.conflictId)) {
      seen.add(item.conflictId);
      list.push(item);
    }
  }
  return list;
}

export function buildSessionConfigPayload(
  clearOverrides: boolean,
  roleMode: CloudRoleMode,
  raw: {
    host: string;
    port?: number;
    database: string;
    sslMode: string;
    user: string;
    password: string;
    adminUser: string;
    adminPassword: string;
  }
): SessionConfigRequest {
  if (clearOverrides) return { roleMode, clearOverrides: true };
  return {
    roleMode,
    host: raw.host.trim() || undefined,
    port: raw.port,
    database: raw.database.trim() || undefined,
    sslMode: raw.sslMode.trim() || undefined,
    user: raw.user.trim() || undefined,
    password: raw.password !== '' ? raw.password : undefined,
    adminUser: raw.adminUser.trim() || undefined,
    adminPassword: raw.adminPassword !== '' ? raw.adminPassword : undefined,
  };
}

export function updateCloudMergeResolutionMap(
  current: Record<string, CloudMergeResolution>,
  key: string,
  value: string
): Record<string, CloudMergeResolution> {
  const next = { ...current };
  if (value === 'keep_target' || value === 'accept_source') next[key] = value;
  else delete next[key];
  return next;
}

export function buildStagingSubmitRequest(
  useActiveSu: boolean,
  submittedBy: string,
  submitterNotes: string,
  baseSnapshotTag: string,
  compliancePassed: boolean,
  activeRoleMode: CloudRoleMode,
  custodianOverride: boolean
): SubmitStagingRequest {
  return {
    useActiveSu,
    submittedBy: submittedBy.trim() || undefined,
    submitterNotes: submitterNotes.trim() || undefined,
    baseSnapshotTag: baseSnapshotTag.trim() || undefined,
    custodianOverride: !compliancePassed && activeRoleMode === 'custodian' ? custodianOverride : undefined,
  };
}

export function buildPublishStandardsPayload(draft: {
  releaseId?: string;
  becVersion?: string;
  taxonomyVersion?: string;
  vlistsPath?: string;
  becDbPath?: string;
  vmetaDataPath?: string;
  notes?: string;
}): PublishStandardsRequest {
  return {
    releaseId: draft.releaseId?.trim() || undefined,
    becVersion: draft.becVersion?.trim() || '13',
    taxonomyVersion: draft.taxonomyVersion?.trim() || '19',
    vlistsPath: draft.vlistsPath?.trim() || undefined,
    becDbPath: draft.becDbPath?.trim() || undefined,
    vmetaDataPath: draft.vmetaDataPath?.trim() || undefined,
    notes: draft.notes?.trim() || undefined,
  };
}

export function buildSeedBaselinePayload(
  sourceDbPath: string,
  extras: {
    sourceProject?: string;
    snapshotTag?: string;
    replaceExisting?: boolean;
    skipAudit?: boolean;
    notes?: string;
  }
): SeedBaselineRequest {
  return {
    sourceDbPath: sourceDbPath.trim(),
    sourceProject: extras.sourceProject?.trim() || undefined,
    snapshotTag: extras.snapshotTag?.trim() || undefined,
    replaceExisting: extras.replaceExisting ?? false,
    skipAudit: extras.skipAudit || undefined,
    notes: extras.notes?.trim() || undefined,
  };
}

export function buildStagingMergeExecPayload(
  preview: StagingMergePreview,
  plotResolutions: Record<string, CloudMergeResolution>,
  fieldResolutions: Record<string, CloudMergeResolution>,
  reviewerNotes: string,
  opts: { baseDbPath?: string; defaultConflictResolution?: CloudMergeResolution; actor?: string }
): StagingMergeExecuteRequest {
  return {
    submissionId: preview.submissionId,
    baseDbPath: preview.baseDbPath || opts.baseDbPath?.trim() || undefined,
    baseProject: preview.baseProject || undefined,
    expectedPreviewDigest: preview.previewDigest,
    defaultConflictResolution: opts.defaultConflictResolution ?? 'keep_target',
    plotResolutions,
    fieldResolutions,
    reviewerNotes: reviewerNotes.trim() || undefined,
    actor: opts.actor?.trim() || undefined,
  };
}

export function buildCreateSnapshotPayload(
  snapshotTag: string,
  exportFormat: string,
  extras: { destinationPath?: string; zoneFilter?: string; notes?: string }
): CreateSnapshotRequest {
  return {
    snapshotTag,
    notes: extras.notes?.trim() || undefined,
    exportFormat: exportFormat || undefined,
    destinationPath: extras.destinationPath?.trim() || undefined,
    zoneFilter: extras.zoneFilter?.trim() || undefined,
  };
}

export function buildSubsetFilterFromInputs(
  zonesRaw: string,
  subzonesRaw: string,
  projectIdsRaw: string,
  plotNumbersRaw: string,
  bboxRaw: string,
  limitRaw: string | number | null | undefined,
  allowFullCheckout: boolean
): { filter: SubsetFilter | null; error: string | null } {
  return buildSubsetFilterDraft({
    zonesRaw,
    subzonesRaw,
    projectIdsRaw,
    plotNumbersRaw,
    bboxRaw,
    limitRaw,
    allowFullCheckout,
  });
}

export function buildPullSubsetPayload(
  filter: SubsetFilter,
  targetProject: string,
  destinationPath: string,
  activateOnSuccess: boolean
): PullSubsetRequest {
  return {
    filter,
    targetProject,
    destinationPath: destinationPath.trim() || undefined,
    activateOnSuccess,
  };
}

export function checkStagingSubmitGate(
  preflight: StagingPreflightPreview | null,
  activeRoleMode: CloudRoleMode,
  custodianOverride: boolean
): { title: string; message: string } | null {
  if (!preflight) {
    return {
      title: 'Staging pre-flight required',
      message: 'Run Pre-Flight Compliance & Package Preview before uploading a staging bundle.',
    };
  }
  if (!canUploadStagingSubmission(preflight, activeRoleMode, custodianOverride)) {
    return {
      title: 'Staging upload blocked',
      message: 'Upload blocked: resolve pre-flight compliance errors before submitting to BECMaster staging.',
    };
  }
  return null;
}

export function buildSubmissionsFilter(opts: { status?: string; submittedBy?: string }): ListSubmissionsFilter {
  return {
    status: opts.status?.trim() || undefined,
    submittedBy: opts.submittedBy?.trim() || undefined,
    limit: 50,
  };
}

export function checkRejectSubmissionDraft(
  submissionId: string | undefined,
  mergePreview: StagingMergePreview | null,
  detail: StagingSubmissionDetail | null,
  reviewerNotes: string,
  actor?: string
): { error?: { title: string; message: string }; req?: RejectSubmissionRequest } {
  const targetId = submissionId ?? mergePreview?.submissionId ?? detail?.summary.submissionId;
  if (!targetId) {
    return {
      error: { title: 'Submission selection required', message: 'Select a staging submission before rejecting.' },
    };
  }
  if (!reviewerNotes.trim()) {
    return {
      error: {
        title: 'Reviewer notes required',
        message: 'Reviewer notes are required when rejecting a staging submission.',
      },
    };
  }
  return {
    req: { submissionId: targetId, reviewerNotes: reviewerNotes.trim(), actor: actor?.trim() || undefined },
  };
}

export function checkSeedBaselinePath(sourceDbPath: string): { title: string; message: string } | null {
  if (!sourceDbPath.trim()) {
    return {
      title: 'Baseline source path required',
      message: 'Source VPro project (.db) path is required to seed the BECMaster baseline.',
    };
  }
  return null;
}
