import { formatAuditChainStatusMessage } from './cloudSyncErrors';
import type {
  AuditChainVerification,
  CloudConfigStatus,
  CloudConnectionReport,
  CloudOpOutcome,
  PublishStandardsResult,
  PullStandardsResult,
  PullSubsetResult,
  SchemaBootstrapResult,
  SeedBaselineResult,
  SnapshotRecord,
  StagingMergePreview,
  StagingMergeResult,
  StagingPreflightPreview,
  StagingSubmissionDetail,
  StagingSubmissionSummary,
  SubmitStagingResult,
  SubsetPreview,
} from './cloudSyncTypes';

export function describeSessionConfigOutcome(clearOverrides: boolean, status: CloudConfigStatus): CloudOpOutcome {
  return {
    severity: 'success',
    title: 'Cloud session configured',
    message: clearOverrides
      ? `Cleared session credential overrides (active role: ${status.activeRoleMode}).`
      : `Updated session cloud settings (${status.activeRoleMode} role; password inputs cleared).`,
  };
}

export function describeConnectionProbeOutcome(report: CloudConnectionReport): CloudOpOutcome {
  return {
    severity: report.connected ? 'success' : 'warning',
    title: report.connected ? `Connected to ${report.database}` : 'Cloud server not connected',
    message: report.connected
      ? `Connected to ${report.database} as ${report.activeRoleMode} (${report.latencyMs} ms, ${report.becmasterPlotCount} BECMaster plots).`
      : 'Cloud connection probe completed: server reported not connected.',
  };
}

export function describePullStandardsOutcome(res: PullStandardsResult): CloudOpOutcome {
  return {
    severity: res.updated ? 'success' : 'info',
    title: res.updated ? 'Provincial standards updated' : 'Provincial standards current',
    message: res.alreadyCurrent
      ? `Provincial standards already current (Release ${res.releaseId}, BEC v${res.becVersion}, Taxa v${res.taxonomyVersion}).`
      : `Updated local provincial standards to Release ${res.releaseId} (BEC v${res.becVersion}, Taxa v${res.taxonomyVersion}).`,
    switchState: res.updated ? res.state : undefined,
  };
}

export function describePreviewSubsetOutcome(preview: SubsetPreview): CloudOpOutcome {
  return {
    severity: 'info',
    title: 'BECMaster subset preview ready',
    message: `Subset preview matched ${preview.matchingPlots} plot(s) and ${preview.matchingVeg} vegetation row(s).`,
  };
}

export function describePullSubsetOutcome(res: PullSubsetResult): CloudOpOutcome {
  return {
    severity: 'success',
    title: `Checked out "${res.targetProject}"`,
    message: `Checked out ${res.plotCount} plot(s) (${res.vegCount} veg rows) into "${res.targetProject}" at ${res.destinationPath}.`,
    switchState: res.activated ? res.state : undefined,
  };
}

export function describeStagingPreflightOutcome(preflight: StagingPreflightPreview): CloudOpOutcome {
  return {
    severity: preflight.compliancePassed ? 'success' : 'warning',
    title: preflight.compliancePassed ? 'Staging pre-flight passed' : 'Staging pre-flight blocked',
    message: preflight.compliancePassed
      ? `Pre-flight compliance passed for "${preflight.project}" (${preflight.plotCount} plots, ${preflight.userSpeciesManifest.rowCount} personal species).`
      : `Pre-flight detected ${preflight.blockingErrorCount} blocking compliance error(s) in "${preflight.project}".`,
  };
}

export function describeSubmitStagingOutcome(res: SubmitStagingResult): CloudOpOutcome {
  return {
    severity: 'success',
    title: `Uploaded staging submission ${res.submissionId}`,
    message: `Uploaded staging submission ${res.submissionId} for "${res.projectName}" (${res.plotCount} plots, status: ${res.status}).`,
  };
}

export function describeSubmissionsListOutcome(count: number): CloudOpOutcome {
  return {
    severity: 'info',
    title: 'Staging submissions refreshed',
    message: `Loaded ${count} staging submission(s).`,
  };
}

export function describeBootstrapSchemasOutcome(res: SchemaBootstrapResult): CloudOpOutcome {
  return {
    severity: 'success',
    title: 'Cloud schemas verified',
    message: `Verified cloud schemas v${res.schemaVersion} (${res.schemasVerified.join(', ')}).`,
  };
}

export function describeVerifyAuditChainOutcome(res: AuditChainVerification): CloudOpOutcome {
  return {
    severity: res.valid ? 'success' : 'error',
    title: res.valid ? 'BECMaster audit chain verified' : 'BECMaster audit chain verification failed',
    message: formatAuditChainStatusMessage(res),
  };
}

export function describePublishStandardsOutcome(res: PublishStandardsResult): CloudOpOutcome {
  return {
    severity: 'success',
    title: `Published standards ${res.releaseId}`,
    message: `Published provincial standards release "${res.releaseId}" (BEC v${res.becVersion}, Taxonomy v${res.taxonomyVersion}) in ${res.elapsedMs} ms.`,
  };
}

export function describeSeedBaselineOutcome(res: SeedBaselineResult): CloudOpOutcome {
  return {
    severity: 'success',
    title: 'BECMaster baseline seeded',
    message: `Seeded BECMaster baseline from "${res.sourceProject}" (${res.plotCount} plots, ${res.vegCount} veg rows, snapshot ${res.snapshotTag}).`,
  };
}

export function describeInspectSubmissionOutcome(detail: StagingSubmissionDetail): CloudOpOutcome {
  return {
    severity: 'info',
    title: `Loaded submission ${detail.summary.submissionId}`,
    message: `Loaded submission ${detail.summary.submissionId} (${detail.provisionalSpeciesDiffs.length} provisional species crosswalk item(s)).`,
  };
}

export function describePreviewStagingMergeOutcome(preview: StagingMergePreview): CloudOpOutcome {
  return {
    severity: 'info',
    title: `Merge preview ready (${preview.submissionId})`,
    message: `3-Way Merge preview for ${preview.submissionId}: ${preview.addedCount} Added, ${preview.fastForwardCount} Fast-Forward, ${preview.conflictCount} Conflict, ${preview.identicalCount} Identical.`,
  };
}

export function describeExecuteStagingMergeOutcome(res: StagingMergeResult): CloudOpOutcome {
  return {
    severity: 'success',
    title: `Merged submission ${res.submissionId}`,
    message: `Merged submission ${res.submissionId} (tx ${res.mergeTxId}): +${res.addedPlots} added, ${res.updatedPlots} updated, ${res.auditRowsWritten} audit row(s).`,
  };
}

export function describeRejectSubmissionOutcome(summary: StagingSubmissionSummary): CloudOpOutcome {
  return {
    severity: 'success',
    title: `Rejected submission ${summary.submissionId}`,
    message: `Rejected submission ${summary.submissionId} (status: ${summary.status}).`,
  };
}

export function describeCreateSnapshotOutcome(rec: SnapshotRecord): CloudOpOutcome {
  return {
    severity: 'success',
    title: `Created snapshot "${rec.snapshotTag}"`,
    message: `Created BECMaster snapshot "${rec.snapshotTag}" (${rec.plotCount} plots, ${rec.vegCount} veg rows).`,
  };
}

export function describeSnapshotsLedgerOutcome(snapCount: number, logCount: number): CloudOpOutcome {
  return {
    severity: 'info',
    title: 'Snapshots & download log loaded',
    message: `Loaded ${snapCount} snapshot(s) and ${logCount} download log record(s).`,
  };
}
