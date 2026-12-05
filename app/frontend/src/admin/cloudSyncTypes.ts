export type CloudRoleMode = 'contributor' | 'custodian';
export type CloudTransportMode = 'vpro_account' | 'direct_pg';
export type CloudMergeResolution = 'keep_target' | 'accept_source';

export interface CloudAuthSessionLike {
  signedIn?: boolean;
  role?: string;
  canManageUsers?: boolean;
}

export const CUSTODIAN_PROTECTED_FIELDS = ['BECSiteUnit', 'BEC_Use', 'GIS_BGC'] as const;

export const MAX_SNAPSHOT_TAG_LENGTH = 80;

export interface CloudConfigStatus {
  configured: boolean;
  configSource: string;
  transportMode?: CloudTransportMode | string;
  serverUrl?: string;
  vproAccountRole?: string;
  envFileDetected: boolean;
  activeRoleMode: CloudRoleMode;
  hasContributorCreds: boolean;
  hasCustodianCreds: boolean;
  sessionOverride: boolean;
  port: number;
  database: string;
  sslMode: string;
}

export interface SessionConfigRequest {
  roleMode: CloudRoleMode;
  clearOverrides?: boolean;
  host?: string;
  port?: number;
  database?: string;
  sslMode?: string;
  user?: string;
  password?: string;
  adminUser?: string;
  adminPassword?: string;
}

export interface CloudConnectionReport {
  connected: boolean;
  activeRoleMode: CloudRoleMode | 'viewer';
  configSource: string;
  latencyMs: number;
  serverVersion: string;
  postgisVersion?: string;
  database: string;
  sslMode: string;
  schemasBootstrapped: boolean;
  canReadMaster: boolean;
  canSubmitStaging: boolean;
  canMergeMaster: boolean;
  canBootstrapSchema: boolean;
  becmasterPlotCount: number;
  becmasterVegCount: number;
  pendingSubmissionCount: number;
  snapshotCount: number;
  latestSnapshotTag?: string;
  activeStandardsRelease?: string;
  activeBecVersion?: string;
  activeTaxonomyVersion?: string;
  activeVListsSha256?: string;
  checkedAt: string;
}

export interface SchemaBootstrapResult {
  schemaVersion: number;
  appliedMigrations: string[];
  schemasVerified: string[];
  postgisEnabled: boolean;
  pgcryptoEnabled: boolean;
  roleGrantsApplied: boolean;
  contributorRoleSet: boolean;
  bootstrappedAt: string;
}

export interface PublishStandardsRequest {
  releaseId?: string;
  becVersion?: string;
  taxonomyVersion?: string;
  vlistsPath?: string;
  becDbPath?: string;
  vmetaDataPath?: string;
  notes?: string;
}

export interface PublishStandardsResult {
  releaseId: string;
  becVersion: string;
  taxonomyVersion: string;
  vlistsSha256: string;
  becDbSha256: string;
  vmetaDataSha256: string;
  tableCounts: Record<string, number>;
  elapsedMs: number;
  publishedAt: string;
}

export interface SeedBaselineRequest {
  sourceDbPath: string;
  sourceProject?: string;
  snapshotTag?: string;
  replaceExisting: boolean;
  skipAudit?: boolean;
  notes?: string;
}

export interface SeedBaselineResult {
  sourceProject: string;
  sourceSha256: string;
  snapshotTag: string;
  plotCount: number;
  adminCount: number;
  vegCount: number;
  humusCount: number;
  mineralCount: number;
  otherCount: number;
  metadataCount: number;
  auditCount: number;
  childIdentityRows: number;
  tailAuditHash: string;
  elapsedMs: number;
  seededAt: string;
  tableCounts: Record<string, number>;
}

export interface PullStandardsResult {
  updated: boolean;
  alreadyCurrent: boolean;
  releaseId: string;
  becVersion: string;
  taxonomyVersion: string;
  localSha256: string;
  cloudSha256: string;
  publishedAt?: string;
  state?: unknown;
}

export interface SubsetFilter {
  zones?: string[];
  subzones?: string[];
  projectIds?: string[];
  plotNumbers?: string[];
  bbox?: number[];
  limit?: number;
  allowFullCheckout?: boolean;
}

export interface SubsetPreview {
  matchingPlots: number;
  matchingVeg: number;
  samplePlots: string[];
  zoneBreakdown: Record<string, number>;
}

export interface PullSubsetRequest {
  filter: SubsetFilter;
  targetProject: string;
  destinationPath?: string;
  activateOnSuccess: boolean;
}

export interface PullSubsetResult {
  targetProject: string;
  destinationPath: string;
  destinationSha256: string;
  plotCount: number;
  vegCount: number;
  humusCount: number;
  mineralCount: number;
  otherCount: number;
  metadataCount: number;
  downloadLogId: number;
  activated: boolean;
  state?: unknown;
}

export interface CloudUserSpeciesRecord {
  code: string;
  scientificName: string | null;
  lifeForm: number | null;
  englishName: string | null;
  report?: number;
  sppNumber?: number;
  codetype?: string;
}

export interface CloudUserSpeciesManifest {
  schemaVersion: string;
  exportedAt: string;
  sourceProject: string;
  rowCount: number;
  payloadSha256: string;
  species: CloudUserSpeciesRecord[];
}

export interface StagingPreflightPreview {
  project: string;
  projectId: string;
  plotCount: number;
  vegRowCount: number;
  sourceDbSha256: string;
  compliancePassed: boolean;
  blockingErrorCount: number;
  complianceSummary: Record<string, number>;
  complianceReport: unknown;
  userSpeciesManifest: CloudUserSpeciesManifest;
  lumpRowCount: number;
  suRowCount: number;
}

export interface SubmitStagingRequest {
  useActiveSu?: boolean;
  submitterNotes?: string;
  submittedBy?: string;
  baseSnapshotTag?: string;
  custodianOverride?: boolean;
}

export interface SubmitStagingResult {
  submissionId: string;
  projectName: string;
  projectId: string;
  submittedBy: string;
  dbRole: string;
  status: string;
  plotCount: number;
  vegRowCount: number;
  userSpeciesCount: number;
  sourceDbSha256: string;
  compliancePassed: boolean;
  submittedAt: string;
}

export interface ListSubmissionsFilter {
  status?: string;
  submittedBy?: string;
  limit?: number;
}

export interface StagingSubmissionSummary {
  submissionId: string;
  projectName: string;
  projectId?: string;
  submittedBy: string;
  dbRole: string;
  submittedAt: string;
  status: string;
  plotCount: number;
  vegRowCount: number;
  sourceDbSha256: string;
  compliancePassed: boolean;
  userSpeciesCount: number;
  lumpRowCount: number;
  suRowCount: number;
  submitterNotes?: string;
  baseSnapshotTag?: string;
  reviewerNotes?: string;
  reviewedBy?: string;
  reviewedAt?: string;
  mergedTxId?: string;
}

export interface ProvisionalSpeciesDiff {
  code: string;
  scientificName?: string;
  lifeForm?: number;
  status: string;
  officialCode?: string;
  officialScientific?: string;
}

export interface StagingSubmissionDetail {
  summary: StagingSubmissionSummary;
  complianceReport: unknown;
  userSpeciesManifest: CloudUserSpeciesManifest;
  provisionalSpeciesDiffs: ProvisionalSpeciesDiff[];
  lumpRows: { lumpCode: string; sppCode: string; use: boolean }[];
  suRows: { plotNumber: string; siteUnit: string | null }[];
}

export interface CloudMergeConflictItem {
  conflictId: string;
  plotNumber: string;
  table: string;
  key: string;
  field: string;
  baseVal?: string | null;
  sourceVal: string | null;
  targetVal: string | null;
  kind: string;
  defaultResolution: CloudMergeResolution;
  custodianProtected: boolean;
}

export interface CloudMergePlotPreview {
  plotNumber: string;
  category: string;
  items: CloudMergeConflictItem[];
}

export interface StagingMergePreviewRequest {
  submissionId: string;
  baseDbPath?: string;
  baseProject?: string;
}

export interface StagingMergePreview {
  submissionId: string;
  sourceProject: string;
  targetProject: string;
  baseDbPath?: string;
  baseProject?: string;
  previewDigest: string;
  addedCount: number;
  identicalCount: number;
  fastForwardCount: number;
  conflictCount: number;
  targetOnlyCount: number;
  elapsedMs: number;
  plots: CloudMergePlotPreview[];
  conflicts: CloudMergeConflictItem[];
  custodianProtectedDiffs: CloudMergeConflictItem[];
}

export interface StagingMergeExecuteRequest {
  submissionId: string;
  baseDbPath?: string;
  baseProject?: string;
  expectedPreviewDigest: string;
  defaultConflictResolution?: CloudMergeResolution;
  plotResolutions?: Record<string, CloudMergeResolution>;
  fieldResolutions?: Record<string, CloudMergeResolution>;
  reviewerNotes?: string;
  actor?: string;
}

export interface StagingMergeResult {
  mergeTxId: string;
  submissionId: string;
  sourceProject: string;
  addedPlots: number;
  updatedPlots: number;
  skippedPlots: number;
  allocatedChildIds: number[];
  reservedDeletedIds: number[];
  auditRowsWritten: number;
  tailAuditHash: string;
  mergedAt: string;
}

export interface RejectSubmissionRequest {
  submissionId: string;
  reviewerNotes: string;
  actor?: string;
}

export interface CreateSnapshotRequest {
  snapshotTag: string;
  notes?: string;
  exportFormat?: string;
  destinationPath?: string;
  zoneFilter?: string;
}

export interface SnapshotRecord {
  snapshotTag: string;
  createdAt: string;
  createdBy: string;
  plotCount: number;
  vegCount: number;
  becVersion: string;
  taxonomyVersion: string;
  manifestSha256: string;
  notes?: string;
  exportedPath?: string;
}

export interface DownloadLogEntry {
  id: number;
  downloadedAt: string;
  actor: string;
  roleTier: string;
  filterJson: unknown;
  format: string;
  plotCount: number;
}

export interface AuditChainVerification {
  verifiedRows: number;
  totalRows?: number;
  valid: boolean;
  partialWindow: boolean;
  tailHash: string;
}

export interface RememberedSessionOverrides {
  host: string;
  port: string;
  database: string;
  sslMode: string;
  user: string;
  adminUser: string;
}

export interface CloudSyncPort {
  getCloudSyncConfigStatus(): Promise<CloudConfigStatus>;
  configureCloudSyncSession(req: SessionConfigRequest): Promise<CloudConfigStatus>;
  testCloudConnection(): Promise<CloudConnectionReport>;
  bootstrapCloudSchemas(): Promise<SchemaBootstrapResult>;
  verifyBECMasterAuditChain(limit?: number): Promise<AuditChainVerification>;
  publishStandardsToCloud(contextId: string, req: PublishStandardsRequest): Promise<PublishStandardsResult>;
  seedBECMasterBaseline(req: SeedBaselineRequest): Promise<SeedBaselineResult>;
  pullCloudStandards(contextId: string): Promise<PullStandardsResult>;
  previewBECMasterSubset(filter: SubsetFilter): Promise<SubsetPreview>;
  pullBECMasterSubset(contextId: string, req: PullSubsetRequest): Promise<PullSubsetResult>;
  previewStagingSubmission(contextId: string, useActiveSu: boolean): Promise<StagingPreflightPreview>;
  submitProjectToStaging(contextId: string, req: SubmitStagingRequest): Promise<SubmitStagingResult>;
  listStagingSubmissions(filter: ListSubmissionsFilter): Promise<StagingSubmissionSummary[]>;
  getStagingSubmissionDetail(submissionId: string): Promise<StagingSubmissionDetail>;
  previewStagingToMasterMerge(req: StagingMergePreviewRequest): Promise<StagingMergePreview>;
  executeStagingToMasterMerge(req: StagingMergeExecuteRequest): Promise<StagingMergeResult>;
  rejectStagingSubmission(req: RejectSubmissionRequest): Promise<StagingSubmissionSummary>;
  createBECMasterSnapshot(contextId: string, req: CreateSnapshotRequest): Promise<SnapshotRecord>;
  listBECMasterSnapshots(): Promise<SnapshotRecord[]>;
  listBECMasterDownloadLog(limit: number): Promise<DownloadLogEntry[]>;
}

export interface SubsetFilterDraftInput {
  zonesRaw: string;
  subzonesRaw: string;
  projectIdsRaw: string;
  plotNumbersRaw: string;
  bboxRaw: string;
  limitRaw?: string | number | null | undefined;
  allowFullCheckout?: boolean;
}

export interface SessionOverrideFields {
  host: string;
  port: string;
  database: string;
  sslMode: string;
  user: string;
  adminUser: string;
}

export interface CloudOpOutcome {
  severity: 'success' | 'info' | 'warning' | 'error';
  title: string;
  message: string;
  switchState?: unknown;
}

export interface ExecuteStagingMergeOpts {
  baseDbPath?: string;
  defaultConflictResolution?: CloudMergeResolution;
  actor?: string;
}

export interface CreateSnapshotExtras {
  destinationPath?: string;
  zoneFilter?: string;
  notes?: string;
}
