package cloudgateway

import (
	"context"

	"github.com/boostao/vpro/app/internal/cloudsync"
)

// Backend is the persistence and BECMaster operation interface consumed by Server.
// *cloudsync.ServerExecutor is the production implementation.
type Backend interface {
	Ping(ctx context.Context) error
	Status(ctx context.Context, actor cloudsync.ServerActor) (cloudsync.CloudConnectionReport, error)
	GetCurrentStandards(ctx context.Context) (cloudsync.StandardsCurrentInfo, error)
	DownloadCurrentStandardsVListsGzip(ctx context.Context) (cloudsync.StandardsGzipPayload, error)
	QueryStandardsTable(ctx context.Context, table string) (cloudsync.TableQueryResult, error)
	PublishStandards(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.PublishStandardsRequest) (cloudsync.PublishStandardsResult, error)
	PreviewSubset(ctx context.Context, actor cloudsync.ServerActor, filter cloudsync.SubsetFilter) (cloudsync.SubsetPreview, error)
	PullSubsetToFile(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.PullSubsetGatewayRequest, destSQLitePath string) (cloudsync.PullSubsetStreamMeta, error)
	QueryEnv(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.QueryEnvRequest) (cloudsync.TableQueryResult, error)
	QueryVeg(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.QueryVegRequest) (cloudsync.TableQueryResult, error)
	QuerySoil(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.QuerySoilRequest) (cloudsync.QuerySoilResult, error)
	QueryAudit(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.QueryAuditRequest) (cloudsync.TableQueryResult, error)
	IngestStagingSubmission(ctx context.Context, actor cloudsync.ServerActor, meta cloudsync.StagingIngestMeta, sqlitePath string) (cloudsync.SubmitStagingResult, error)
	ListStagingSubmissions(ctx context.Context, actor cloudsync.ServerActor, filter cloudsync.ListSubmissionsFilter) ([]cloudsync.StagingSubmissionSummary, error)
	GetStagingSubmissionDetail(ctx context.Context, actor cloudsync.ServerActor, submissionID string) (cloudsync.StagingSubmissionDetail, error)
	PreviewStagingMerge(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.StagingMergePreviewRequest) (cloudsync.StagingMergePreview, error)
	ExecuteStagingMerge(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.StagingMergeExecuteRequest) (cloudsync.StagingMergeResult, error)
	RejectStagingSubmission(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.RejectSubmissionRequest) (cloudsync.StagingSubmissionSummary, error)
	ListSnapshots(ctx context.Context, limit int) ([]cloudsync.SnapshotRecord, error)
	CreateSnapshot(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.CreateSnapshotRequest) (cloudsync.SnapshotRecord, error)
	ListDownloadLog(ctx context.Context, actor cloudsync.ServerActor, limit int) ([]cloudsync.DownloadLogEntry, error)
	VerifyAuditChain(ctx context.Context, actor cloudsync.ServerActor, limit int) (cloudsync.AuditChainVerification, error)
	BootstrapSchemas(ctx context.Context, actor cloudsync.ServerActor) (cloudsync.SchemaBootstrapResult, error)
	SeedBaseline(ctx context.Context, actor cloudsync.ServerActor, req cloudsync.SeedBaselineRequest) (cloudsync.SeedBaselineResult, error)
}

var _ Backend = (*cloudsync.ServerExecutor)(nil)
