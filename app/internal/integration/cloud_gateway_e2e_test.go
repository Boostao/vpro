package integration

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/auth"
	"github.com/boostao/vpro/app/internal/authserver"
	"github.com/boostao/vpro/app/internal/cloudgateway"
	"github.com/boostao/vpro/app/internal/cloudsync"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
	"github.com/google/uuid"
)

// memoryAuthStoreLiveLookup bridges authserver.MemoryStore directly into cloudgateway.LiveUserLookup
// so role promotions, demotions, and account disables in /api/auth/* take effect immediately in /api/cloud/v1/*.
type memoryAuthStoreLiveLookup struct {
	store *authserver.MemoryStore
}

func (l *memoryAuthStoreLiveLookup) LookupUser(ctx context.Context, userID string) (cloudgateway.LiveUser, bool, error) {
	u, err := l.store.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, authserver.ErrNotFound) {
			return cloudgateway.LiveUser{}, false, nil
		}
		return cloudgateway.LiveUser{}, false, err
	}
	return cloudgateway.LiveUser{
		ID:          u.ID,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		Disabled:    u.Disabled,
	}, true, nil
}

func (l *memoryAuthStoreLiveLookup) Ping(context.Context) error { return nil }
func (l *memoryAuthStoreLiveLookup) Close()                     {}

type e2eCloudSubmission struct {
	summary   cloudsync.StagingSubmissionSummary
	detail    cloudsync.StagingSubmissionDetail
	ownerID   string
	ownerMail string
	dbBytes   []byte
}

type e2eCloudGatewayBackend struct {
	mu sync.Mutex

	standardsInfo      cloudsync.StandardsCurrentInfo
	standardsVListsGZ  []byte
	standardsDownloads atomic.Int32

	// Raw template VP08 SQLite bytes (or builder) used to emit redacted vs unredacted subset DBs.
	buildSubsetDB func(projectName string, maskSensitive bool) ([]byte, string, error)

	submissions   map[string]*e2eCloudSubmission
	downloadSeq   int64
	lastPullActor cloudsync.ServerActor
	lastPullMask  bool
	lastStatusCnt atomic.Int32
}

func (b *e2eCloudGatewayBackend) Ping(context.Context) error { return nil }

func (b *e2eCloudGatewayBackend) Status(_ context.Context, actor cloudsync.ServerActor) (cloudsync.CloudConnectionReport, error) {
	b.lastStatusCnt.Add(1)
	role := actor.NormalizedRole()
	b.mu.Lock()
	pending := int64(0)
	for _, s := range b.submissions {
		if s.summary.Status == "pending" {
			pending++
		}
	}
	b.mu.Unlock()
	return cloudsync.CloudConnectionReport{
		Connected:              true,
		ActiveRoleMode:         role,
		ConfigSource:           cloudsync.TransportModeVProAccount,
		LatencyMs:              3,
		ServerVersion:          "PostgreSQL 15.1",
		Database:               "becmaster",
		SSLMode:                "https",
		SchemasBootstrapped:    true,
		CanReadMaster:          true,
		CanSubmitStaging:       actor.CanSubmitStaging(),
		CanMergeMaster:         actor.IsCustodian(),
		CanBootstrapSchema:     actor.IsCustodian(),
		BECMasterPlotCount:     71567,
		BECMasterVegCount:      1651726,
		PendingSubmissionCount: pending,
		SnapshotCount:          2,
		LatestSnapshotTag:      "BECMaster_v13_Baseline",
		ActiveStandardsRelease: b.standardsInfo.ReleaseID,
		ActiveBECVersion:       b.standardsInfo.BECVersion,
		ActiveTaxonomyVersion:  b.standardsInfo.TaxonomyVersion,
		ActiveVListsSHA256:     b.standardsInfo.VListsSHA256,
		CheckedAt:              time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (b *e2eCloudGatewayBackend) GetCurrentStandards(context.Context) (cloudsync.StandardsCurrentInfo, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.standardsInfo, nil
}

func (b *e2eCloudGatewayBackend) DownloadCurrentStandardsVListsGzip(context.Context) (cloudsync.StandardsGzipPayload, error) {
	b.standardsDownloads.Add(1)
	b.mu.Lock()
	defer b.mu.Unlock()
	return cloudsync.StandardsGzipPayload{
		Info:      b.standardsInfo,
		GzipBytes: append([]byte(nil), b.standardsVListsGZ...),
	}, nil
}

func (b *e2eCloudGatewayBackend) QueryStandardsTable(_ context.Context, table string) (cloudsync.TableQueryResult, error) {
	return cloudsync.TableQueryResult{Table: table, Columns: []string{"Code"}, Rows: [][]any{{"ABIEGRA"}}}, nil
}

func (b *e2eCloudGatewayBackend) PublishStandards(_ context.Context, _ cloudsync.ServerActor, req cloudsync.PublishStandardsRequest) (cloudsync.PublishStandardsResult, error) {
	return cloudsync.PublishStandardsResult{
		ReleaseID:       req.ReleaseID,
		BECVersion:      "BECdb v13",
		TaxonomyVersion: "BCPlantTaxonomy v19",
		TableCounts:     map[string]int{"usys_all_specs": 16728},
		PublishedAt:     time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (b *e2eCloudGatewayBackend) PreviewSubset(_ context.Context, actor cloudsync.ServerActor, _ cloudsync.SubsetFilter) (cloudsync.SubsetPreview, error) {
	return cloudsync.SubsetPreview{
		MatchingPlots:     1,
		MatchingVeg:       1,
		SensitivePlots:    1,
		CoordinatesMasked: !actor.IsCustodian(),
		SamplePlots:       []string{"00337"},
		ZoneBreakdown:     map[string]int{"CWH": 1},
	}, nil
}

func (b *e2eCloudGatewayBackend) PullSubsetToFile(
	_ context.Context,
	actor cloudsync.ServerActor,
	req cloudsync.PullSubsetGatewayRequest,
	destSQLitePath string,
) (cloudsync.PullSubsetStreamMeta, error) {
	// Enforce unbypassable server-side rare-plant redaction for non-custodians (even when client sends false).
	maskSensitive := !actor.IsCustodian() || req.MaskSensitiveCoordinates
	rawDB, shaHex, err := b.buildSubsetDB(req.TargetProject, maskSensitive)
	if err != nil {
		return cloudsync.PullSubsetStreamMeta{}, err
	}
	if err := os.WriteFile(destSQLitePath, rawDB, 0o600); err != nil {
		return cloudsync.PullSubsetStreamMeta{}, err
	}
	b.mu.Lock()
	b.lastPullActor = actor
	b.lastPullMask = maskSensitive
	b.downloadSeq++
	dlID := b.downloadSeq
	b.mu.Unlock()
	maskedCount := 0
	if maskSensitive {
		maskedCount = 1
	}
	return cloudsync.PullSubsetStreamMeta{
		TargetProject:        req.TargetProject,
		SHA256:               shaHex,
		PlotCount:            1,
		VegCount:             1,
		MetadataCount:        1,
		MaskedSensitivePlots: maskedCount,
		DownloadLogID:        dlID,
	}, nil
}

func (b *e2eCloudGatewayBackend) QueryEnv(_ context.Context, _ cloudsync.ServerActor, _ cloudsync.QueryEnvRequest) (cloudsync.TableQueryResult, error) {
	return cloudsync.TableQueryResult{Columns: []string{"PlotNumber"}, Rows: [][]any{{"00337"}}}, nil
}

func (b *e2eCloudGatewayBackend) QueryVeg(_ context.Context, _ cloudsync.ServerActor, _ cloudsync.QueryVegRequest) (cloudsync.TableQueryResult, error) {
	return cloudsync.TableQueryResult{Columns: []string{"PlotNumber", "Species"}, Rows: [][]any{{"00337", "THUJPLI"}}}, nil
}

func (b *e2eCloudGatewayBackend) QuerySoil(_ context.Context, _ cloudsync.ServerActor, _ cloudsync.QuerySoilRequest) (cloudsync.QuerySoilResult, error) {
	return cloudsync.QuerySoilResult{}, nil
}

func (b *e2eCloudGatewayBackend) QueryAudit(_ context.Context, _ cloudsync.ServerActor, _ cloudsync.QueryAuditRequest) (cloudsync.TableQueryResult, error) {
	return cloudsync.TableQueryResult{Columns: []string{"audit_seq"}, Rows: [][]any{}}, nil
}

func (b *e2eCloudGatewayBackend) IngestStagingSubmission(
	ctx context.Context,
	actor cloudsync.ServerActor,
	meta cloudsync.StagingIngestMeta,
	sqlitePath string,
) (cloudsync.SubmitStagingResult, error) {
	if !meta.Compliance.Passed && !(meta.CustodianOverride && actor.IsCustodian()) {
		return cloudsync.SubmitStagingResult{}, fmt.Errorf("%w: blocking compliance errors", cloudsync.ErrComplianceFailed)
	}
	// Verify the streamed & decompressed multipart SQLite DB is readable and has the expected project _Env table.
	db, err := sqlutil.OpenReadOnlyContext(ctx, sqlitePath)
	if err != nil {
		return cloudsync.SubmitStagingResult{}, fmt.Errorf("open uploaded staging sqlite: %w", err)
	}
	var envCount int
	err = db.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM "%s_Env"`, meta.ProjectName)).Scan(&envCount)
	_ = db.Close()
	if err != nil {
		return cloudsync.SubmitStagingResult{}, fmt.Errorf("query uploaded staging _Env: %w", err)
	}
	raw, err := os.ReadFile(sqlitePath)
	if err != nil {
		return cloudsync.SubmitStagingResult{}, err
	}
	sum := sha256.Sum256(raw)
	shaHex := hex.EncodeToString(sum[:])

	subID := uuid.NewString()
	nowStr := time.Now().UTC().Format(time.RFC3339)
	summary := cloudsync.StagingSubmissionSummary{
		SubmissionID:     subID,
		ProjectName:      meta.ProjectName,
		ProjectID:        meta.ProjectID,
		SubmittedBy:      actor.ActorIdentity(),
		DBRole:           "vpro_bec_contrib",
		SubmittedAt:      nowStr,
		Status:           "pending",
		PlotCount:        envCount,
		VegRowCount:      1,
		SourceDBSHA256:   shaHex,
		CompliancePassed: meta.Compliance.Passed,
		UserSpeciesCount: len(meta.UserSpeciesManifest.Species),
		LumpRowCount:     len(meta.LumpRows),
		SURowCount:       len(meta.SURows),
		SubmitterNotes:   meta.SubmitterNotes,
		BaseSnapshotTag:  meta.BaseSnapshotTag,
	}
	detail := cloudsync.StagingSubmissionDetail{
		Summary:                 summary,
		ComplianceReport:        meta.Compliance.ReportJSON,
		UserSpeciesManifest:     meta.UserSpeciesManifest,
		ProvisionalSpeciesDiffs: []cloudsync.ProvisionalSpeciesDiff{},
		LumpRows:                meta.LumpRows,
		SURows:                  meta.SURows,
	}

	b.mu.Lock()
	if b.submissions == nil {
		b.submissions = map[string]*e2eCloudSubmission{}
	}
	b.submissions[subID] = &e2eCloudSubmission{
		summary:   summary,
		detail:    detail,
		ownerID:   actor.UserID,
		ownerMail: strings.ToLower(strings.TrimSpace(actor.Email)),
		dbBytes:   raw,
	}
	b.mu.Unlock()

	return cloudsync.SubmitStagingResult{
		SubmissionID:     subID,
		ProjectName:      summary.ProjectName,
		ProjectID:        summary.ProjectID,
		SubmittedBy:      summary.SubmittedBy,
		DBRole:           summary.DBRole,
		Status:           summary.Status,
		PlotCount:        summary.PlotCount,
		VegRowCount:      summary.VegRowCount,
		UserSpeciesCount: summary.UserSpeciesCount,
		SourceDBSHA256:   summary.SourceDBSHA256,
		CompliancePassed: summary.CompliancePassed,
		SubmittedAt:      summary.SubmittedAt,
	}, nil
}

func (b *e2eCloudGatewayBackend) ListStagingSubmissions(_ context.Context, _ cloudsync.ServerActor, filter cloudsync.ListSubmissionsFilter) ([]cloudsync.StagingSubmissionSummary, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]cloudsync.StagingSubmissionSummary, 0, len(b.submissions))
	for _, s := range b.submissions {
		if filter.Status != "" && !strings.EqualFold(s.summary.Status, filter.Status) {
			continue
		}
		if filter.SubmittedBy != "" && !strings.EqualFold(s.summary.SubmittedBy, filter.SubmittedBy) {
			continue
		}
		out = append(out, s.summary)
	}
	return out, nil
}

func (b *e2eCloudGatewayBackend) GetStagingSubmissionDetail(_ context.Context, _ cloudsync.ServerActor, submissionID string) (cloudsync.StagingSubmissionDetail, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	sub, ok := b.submissions[submissionID]
	if !ok {
		return cloudsync.StagingSubmissionDetail{}, fmt.Errorf("%w: submission %s", cloudsync.ErrNotFound, submissionID)
	}
	return sub.detail, nil
}

func (b *e2eCloudGatewayBackend) PreviewStagingMerge(_ context.Context, _ cloudsync.ServerActor, req cloudsync.StagingMergePreviewRequest) (cloudsync.StagingMergePreview, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	sub, ok := b.submissions[req.SubmissionID]
	if !ok {
		return cloudsync.StagingMergePreview{}, fmt.Errorf("%w: submission %s", cloudsync.ErrNotFound, req.SubmissionID)
	}
	return cloudsync.StagingMergePreview{
		SubmissionID:            req.SubmissionID,
		SourceProject:           sub.summary.ProjectName,
		TargetProject:           "BECMaster",
		PreviewDigest:           "digest-" + req.SubmissionID,
		AddedCount:              sub.summary.PlotCount,
		Plots:                   []cloudsync.CloudMergePlotPreview{},
		Conflicts:               []cloudsync.CloudMergeConflictItem{},
		CustodianProtectedDiffs: []cloudsync.CloudMergeConflictItem{},
	}, nil
}

func (b *e2eCloudGatewayBackend) ExecuteStagingMerge(_ context.Context, actor cloudsync.ServerActor, req cloudsync.StagingMergeExecuteRequest) (cloudsync.StagingMergeResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	sub, ok := b.submissions[req.SubmissionID]
	if !ok {
		return cloudsync.StagingMergeResult{}, fmt.Errorf("%w: submission %s", cloudsync.ErrNotFound, req.SubmissionID)
	}
	expected := "digest-" + req.SubmissionID
	if req.ExpectedPreviewDigest != expected {
		return cloudsync.StagingMergeResult{}, fmt.Errorf("%w: preview digest mismatch", cloudsync.ErrConflict)
	}
	txID := uuid.NewString()
	nowStr := time.Now().UTC().Format(time.RFC3339)
	sub.summary.Status = "merged"
	sub.summary.ReviewedBy = actor.ActorIdentity()
	sub.summary.ReviewedAt = nowStr
	sub.summary.MergedTxID = txID
	sub.detail.Summary = sub.summary
	return cloudsync.StagingMergeResult{
		MergeTxID:          txID,
		SubmissionID:       req.SubmissionID,
		SourceProject:      sub.summary.ProjectName,
		AddedPlots:         sub.summary.PlotCount,
		AllocatedChildIDs:  []int64{1001},
		ReservedDeletedIDs: []int64{},
		AuditRowsWritten:   1,
		TailAuditHash:      strings.Repeat("a", 64),
		MergedAt:           nowStr,
	}, nil
}

func (b *e2eCloudGatewayBackend) RejectStagingSubmission(_ context.Context, actor cloudsync.ServerActor, req cloudsync.RejectSubmissionRequest) (cloudsync.StagingSubmissionSummary, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	sub, ok := b.submissions[req.SubmissionID]
	if !ok {
		return cloudsync.StagingSubmissionSummary{}, fmt.Errorf("%w: submission %s", cloudsync.ErrNotFound, req.SubmissionID)
	}
	if !actor.IsCustodian() && !strings.EqualFold(sub.ownerMail, actor.Email) {
		return cloudsync.StagingSubmissionSummary{}, fmt.Errorf("%w: contributors may only withdraw their own submissions", cloudsync.ErrForbidden)
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	sub.summary.Status = "rejected"
	sub.summary.ReviewerNotes = req.ReviewerNotes
	sub.summary.ReviewedBy = actor.ActorIdentity()
	sub.summary.ReviewedAt = nowStr
	sub.detail.Summary = sub.summary
	return sub.summary, nil
}

func (b *e2eCloudGatewayBackend) ListSnapshots(_ context.Context, _ int) ([]cloudsync.SnapshotRecord, error) {
	return []cloudsync.SnapshotRecord{{SnapshotTag: "BECMaster_v13_Baseline", PlotCount: 71567}}, nil
}

func (b *e2eCloudGatewayBackend) CreateSnapshot(_ context.Context, actor cloudsync.ServerActor, req cloudsync.CreateSnapshotRequest) (cloudsync.SnapshotRecord, error) {
	return cloudsync.SnapshotRecord{
		SnapshotTag:     req.SnapshotTag,
		CreatedAt:       time.Now().UTC().Format(time.RFC3339),
		CreatedBy:       actor.ActorIdentity(),
		PlotCount:       71567,
		VegCount:        1651726,
		BECVersion:      "BECdb v13",
		TaxonomyVersion: "BCPlantTaxonomy v19",
		ManifestSHA256:  strings.Repeat("b", 64),
	}, nil
}

func (b *e2eCloudGatewayBackend) ListDownloadLog(_ context.Context, _ cloudsync.ServerActor, _ int) ([]cloudsync.DownloadLogEntry, error) {
	return []cloudsync.DownloadLogEntry{}, nil
}

func (b *e2eCloudGatewayBackend) VerifyAuditChain(_ context.Context, _ cloudsync.ServerActor, _ int) (cloudsync.AuditChainVerification, error) {
	return cloudsync.AuditChainVerification{VerifiedRows: 10, TotalRows: 10, Valid: true, TailHash: strings.Repeat("a", 64)}, nil
}

func (b *e2eCloudGatewayBackend) BootstrapSchemas(_ context.Context, _ cloudsync.ServerActor) (cloudsync.SchemaBootstrapResult, error) {
	return cloudsync.SchemaBootstrapResult{SchemaVersion: 1, SchemasVerified: []string{"becmaster", "staging", "standards"}}, nil
}

func (b *e2eCloudGatewayBackend) SeedBaseline(_ context.Context, _ cloudsync.ServerActor, req cloudsync.SeedBaselineRequest) (cloudsync.SeedBaselineResult, error) {
	return cloudsync.SeedBaselineResult{SourceProject: req.SourceProject, PlotCount: 1}, nil
}

func gzipTestBytes(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(raw); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func buildE2EVListsReplacementBytes(t *testing.T, origVListsPath string) ([]byte, string) {
	t.Helper()
	origBytes, err := os.ReadFile(origVListsPath)
	if err != nil {
		t.Fatalf("read original VLists.db: %v", err)
	}
	tmpPath := filepath.Join(t.TempDir(), "VLists_Updated.db")
	if err := os.WriteFile(tmpPath, origBytes, 0o600); err != nil {
		t.Fatalf("write temp VLists.db: %v", err)
	}
	db, err := sqlutil.OpenStagedSQLite(tmpPath)
	if err != nil {
		t.Fatalf("OpenStagedSQLite VLists: %v", err)
	}
	if _, err := db.Exec(`UPDATE "_table_metadata" SET "description" = 'BCPlantTaxonomy v19 (E2E)' WHERE "table_name" = 'USysAllSpecs'`); err != nil {
		_ = db.Close()
		t.Fatalf("update VLists metadata: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close temp VLists: %v", err)
	}
	updatedBytes, err := os.ReadFile(tmpPath)
	if err != nil {
		t.Fatalf("read updated VLists: %v", err)
	}
	sum := sha256.Sum256(updatedBytes)
	return updatedBytes, hex.EncodeToString(sum[:])
}

func buildE2ESubsetSQLiteBuilder(t *testing.T, samplePath string) func(projectName string, maskSensitive bool) ([]byte, string, error) {
	t.Helper()
	rawSample, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatalf("read Sample.db template: %v", err)
	}
	return func(projectName string, maskSensitive bool) ([]byte, string, error) {
		tmpPath := filepath.Join(t.TempDir(), projectName+".db")
		if err := os.WriteFile(tmpPath, rawSample, 0o600); err != nil {
			return nil, "", err
		}
		db, err := sqlutil.OpenStagedSQLite(tmpPath)
		if err != nil {
			return nil, "", err
		}
		for _, suffix := range []string{"Env", "Admin", "Veg", "Humus", "Mineral", "Other", "Audit", "Metadata"} {
			if _, err := db.Exec(`ALTER TABLE "Sample_` + suffix + `" RENAME TO "` + projectName + `_` + suffix + `"`); err != nil {
				_ = db.Close()
				return nil, "", err
			}
		}
		if _, err := db.Exec(`UPDATE "_table_metadata" SET "table_name" = replace("table_name", 'Sample_', ?)`, projectName+"_"); err != nil {
			_ = db.Close()
			return nil, "", err
		}
		// Seed a deterministic plot with known high-precision coordinates, redacted when maskSensitive is true.
		lat, lon, utmE, utmN := 49.2827, -123.1456, 491234.0, 5456789.0
		if maskSensitive {
			lat = cloudsync.TruncateSensitiveLatLon(lat)
			lon = cloudsync.TruncateSensitiveLatLon(lon)
			utmE = cloudsync.TruncateSensitiveUTM(utmE)
			utmN = cloudsync.TruncateSensitiveUTM(utmN)
		}
		if _, err := db.Exec(`DELETE FROM "` + projectName + `_Env"`); err != nil {
			_ = db.Close()
			return nil, "", err
		}
		if _, err := db.Exec(`DELETE FROM "` + projectName + `_Admin"`); err != nil {
			_ = db.Close()
			return nil, "", err
		}
		if _, err := db.Exec(`INSERT INTO "`+projectName+`_Env" ("PlotNumber", "Zone", "SubZone", "Latitude", "Longitude", "UTMEasting", "UTMNorthing") VALUES ('00337', 'CWH', 'vm1', ?, ?, ?, ?)`, lat, lon, utmE, utmN); err != nil {
			_ = db.Close()
			return nil, "", err
		}
		if _, err := db.Exec(`INSERT INTO "` + projectName + `_Admin" ("Plot") VALUES ('00337')`); err != nil {
			_ = db.Close()
			return nil, "", err
		}
		if err := db.Close(); err != nil {
			return nil, "", err
		}
		raw, err := os.ReadFile(tmpPath)
		if err != nil {
			return nil, "", err
		}
		sum := sha256.Sum256(raw)
		return raw, hex.EncodeToString(sum[:]), nil
	}
}

func TestCloudGatewayAndDesktopClientEndToEnd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clock := newTestStepClock(time.Now().UTC().Truncate(time.Second))
	capture := &testLogResetCapture{}

	// 1. Set up real local Desktop workspace + non-Sample working project ("FieldTrip").
	svc, state := vprotest.ContextServiceFixture(t)
	samplePath := state.ProjectPath
	fieldTripPath := filepath.Join(filepath.Dir(samplePath), "FieldTrip.db")
	rawSample, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatalf("read sample project db: %v", err)
	}
	if err := os.WriteFile(fieldTripPath, rawSample, 0o600); err != nil {
		t.Fatalf("write FieldTrip.db: %v", err)
	}
	renameDB, err := sqlutil.OpenStagedSQLite(fieldTripPath)
	if err != nil {
		t.Fatalf("open FieldTrip.db: %v", err)
	}
	for _, suffix := range []string{"Env", "Admin", "Veg", "Humus", "Mineral", "Other", "Audit", "Metadata"} {
		if _, err := renameDB.Exec(`ALTER TABLE "Sample_` + suffix + `" RENAME TO "FieldTrip_` + suffix + `"`); err != nil {
			_ = renameDB.Close()
			t.Fatalf("rename %s: %v", suffix, err)
		}
	}
	if _, err := renameDB.Exec(`UPDATE "_table_metadata" SET "table_name" = replace("table_name", 'Sample_', 'FieldTrip_')`); err != nil {
		_ = renameDB.Close()
		t.Fatalf("update _table_metadata: %v", err)
	}
	if err := renameDB.Close(); err != nil {
		t.Fatalf("close FieldTrip.db: %v", err)
	}
	if err := vprocore.InitializeSQLiteWAL(ctx, fieldTripPath); err != nil {
		t.Fatalf("init WAL FieldTrip.db: %v", err)
	}
	fieldState, err := svc.SwitchContext(state.ContextID, vprocore.ContextSelection{
		Project:     "FieldTrip",
		ProjectPath: fieldTripPath,
		SU:          "None",
		Hierarchy:   "None",
	})
	if err != nil {
		t.Fatalf("switch to FieldTrip: %v", err)
	}
	activeCtxID := fieldState.ContextID

	// Prepare updated VLists.db bytes so first PullCloudStandards upgrades local VLists.db and second hits 304.
	vlistsUpdatedBytes, vlistsUpdatedSHA := buildE2EVListsReplacementBytes(t, svc.Projects.SupportPaths["VLists"])
	vlistsUpdatedGZ := gzipTestBytes(t, vlistsUpdatedBytes)

	// 2. Wire real authserver.Server + real cloudgateway.Server behind one shared HTTP server (mirroring Caddy).
	authStore := authserver.NewMemoryStore()
	authSrv, err := authserver.NewServer(authserver.Config{
		Env:                "dev",
		Store:              authStore,
		Mailer:             authserver.NewLogMailer(capture.logf),
		BootstrapAdminsCSV: "will@example.com",
		Now:                clock.Now,
		CleanupInterval:    -1,
	})
	if err != nil {
		t.Fatalf("authserver.NewServer: %v", err)
	}
	t.Cleanup(func() { _ = authSrv.Close() })

	backend := &e2eCloudGatewayBackend{
		standardsInfo: cloudsync.StandardsCurrentInfo{
			ReleaseID:       "BECv13__Taxv19__e2e",
			BECVersion:      "BECdb v13",
			TaxonomyVersion: "BCPlantTaxonomy v19",
			VListsSHA256:    vlistsUpdatedSHA,
			PublishedAt:     clock.Now().Format(time.RFC3339),
			VListsGzipBytes: int64(len(vlistsUpdatedGZ)),
		},
		standardsVListsGZ: vlistsUpdatedGZ,
		buildSubsetDB:     buildE2ESubsetSQLiteBuilder(t, samplePath),
		submissions:       map[string]*e2eCloudSubmission{},
	}

	var (
		gatewaySrv    *cloudgateway.Server
		refreshCalls  atomic.Int32
		forceFirst401 atomic.Bool
	)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/refresh" {
			refreshCalls.Add(1)
		}
		authSrv.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/cloud/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/cloud/v1/status" && forceFirst401.CompareAndSwap(true, false) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"Invalid or expired access token.","code":"unauthorized"}`))
			return
		}
		gatewaySrv.ServeHTTP(w, r)
	})

	httpSrv, boundAddr := startHTTPServerOnAddr(t, "127.0.0.1:0", mux)
	t.Cleanup(httpSrv.Close)
	baseURL := "http://" + boundAddr

	// Cloud gateway fetches the public key over HTTP from /api/auth/public-key (zero private key in vpro-sync!).
	pubSource, err := cloudgateway.NewPublicKeySource(cloudgateway.PublicKeySourceConfig{
		PublicKeyURL: baseURL + "/api/auth/public-key",
		Now:          clock.Now,
	})
	if err != nil {
		t.Fatalf("NewPublicKeySource: %v", err)
	}
	authenticator, err := cloudgateway.NewAuthenticator(pubSource, &memoryAuthStoreLiveLookup{store: authStore}, clock.Now)
	if err != nil {
		t.Fatalf("NewAuthenticator: %v", err)
	}
	gatewaySrv, err = cloudgateway.NewServer(cloudgateway.Config{
		Backend: backend,
		Auth:    authenticator,
		TempDir: t.TempDir(),
		Now:     clock.Now,
	})
	if err != nil {
		t.Fatalf("cloudgateway.NewServer: %v", err)
	}

	// 3. Create real Desktop auth.Manager + cloudsync.Manager pairs for Will (Custodian) and Kiri (starts Viewer).
	emptyEnv := func(string) (string, bool) { return "", false }
	newHTTPClient := func() *http.Client {
		return &http.Client{
			Timeout:   10 * time.Second,
			Transport: &http.Transport{DisableKeepAlives: true},
		}
	}

	willAuth := auth.NewManager(
		t.TempDir(),
		emptyEnv,
		auth.WithAuthServerURL(baseURL),
		auth.WithHTTPClient(newHTTPClient()),
		auth.WithClock(clock.Now),
	)
	kiriAuth := auth.NewManager(
		t.TempDir(),
		emptyEnv,
		auth.WithAuthServerURL(baseURL),
		auth.WithHTTPClient(newHTTPClient()),
		auth.WithClock(clock.Now),
	)
	if _, err := willAuth.RegisterAccount(ctx, "will@example.com", "Will MacKenzie", "WillCustodianPass!2026"); err != nil {
		t.Fatalf("Will RegisterAccount: %v", err)
	}
	kiriSess, err := kiriAuth.RegisterAccount(ctx, "kiri@example.com", "Kiri Daust", "KiriViewerPass!2026")
	if err != nil {
		t.Fatalf("Kiri RegisterAccount: %v", err)
	}
	if kiriSess.Role != auth.RoleViewer {
		t.Fatalf("expected Kiri to start as viewer, got %+v", kiriSess)
	}

	willCloud := cloudsync.NewManager(t.TempDir(), emptyEnv)
	defer willCloud.Close()
	willCloud.SetTokenProvider(willAuth.CloudTokenProvider())
	willCloud.SetHTTPClient(newHTTPClient())

	kiriCloud := cloudsync.NewManager(t.TempDir(), emptyEnv)
	defer kiriCloud.Close()
	kiriCloud.SetTokenProvider(kiriAuth.CloudTokenProvider())
	kiriCloud.SetHTTPClient(newHTTPClient())

	// Verify auto-selected vpro_account transport mode with zero becmaster.env.
	kiriCfg, err := kiriCloud.GetConfigStatus()
	if err != nil {
		t.Fatalf("kiri GetConfigStatus: %v", err)
	}
	if kiriCfg.TransportMode != cloudsync.TransportModeVProAccount || !kiriCfg.Configured || kiriCfg.ServerURL != baseURL || kiriCfg.VProAccountRole != "viewer" {
		t.Fatalf("unexpected Kiri CloudConfigStatus: %+v", kiriCfg)
	}

	// 4. TestCloudConnection + live role promotion & demotion without needing a new JWT.
	repViewer, err := kiriCloud.TestCloudConnection(ctx)
	if err != nil {
		t.Fatalf("Kiri viewer TestCloudConnection: %v", err)
	}
	if !repViewer.Connected || repViewer.ActiveRoleMode != cloudsync.RoleModeViewer || !repViewer.CanReadMaster || repViewer.CanSubmitStaging || repViewer.CanMergeMaster {
		t.Fatalf("unexpected viewer connection report: %+v", repViewer)
	}

	if _, err := willAuth.UpdateAuthUserRole(ctx, kiriSess.UserID, auth.RoleContributor); err != nil {
		t.Fatalf("promote Kiri to contributor: %v", err)
	}
	repContrib, err := kiriCloud.TestCloudConnection(ctx)
	if err != nil {
		t.Fatalf("Kiri contributor TestCloudConnection: %v", err)
	}
	if repContrib.ActiveRoleMode != cloudsync.RoleModeContributor || !repContrib.CanSubmitStaging || repContrib.CanMergeMaster {
		t.Fatalf("expected live promotion to contributor, got %+v", repContrib)
	}

	if _, err := willAuth.UpdateAuthUserRole(ctx, kiriSess.UserID, auth.RoleCustodian); err != nil {
		t.Fatalf("promote Kiri to custodian: %v", err)
	}
	repCust, err := kiriCloud.TestCloudConnection(ctx)
	if err != nil {
		t.Fatalf("Kiri custodian TestCloudConnection: %v", err)
	}
	if repCust.ActiveRoleMode != cloudsync.RoleModeCustodian || !repCust.CanMergeMaster {
		t.Fatalf("expected live promotion to custodian, got %+v", repCust)
	}

	// Demote Kiri back to contributor and confirm immediate enforcement.
	if _, err := willAuth.UpdateAuthUserRole(ctx, kiriSess.UserID, auth.RoleContributor); err != nil {
		t.Fatalf("demote Kiri back to contributor: %v", err)
	}
	repDemoted, err := kiriCloud.TestCloudConnection(ctx)
	if err != nil {
		t.Fatalf("Kiri demoted TestCloudConnection: %v", err)
	}
	if repDemoted.ActiveRoleMode != cloudsync.RoleModeContributor || repDemoted.CanMergeMaster {
		t.Fatalf("expected immediate live demotion to contributor, got %+v", repDemoted)
	}

	// 5. PullCloudStandards (.db.gz SHA-256 verification + reload, then 304 Not Modified on second call).
	std1, err := kiriCloud.PullCloudStandards(ctx, svc, activeCtxID)
	if err != nil {
		t.Fatalf("PullCloudStandards (initial download): %v", err)
	}
	if !std1.Updated || std1.AlreadyCurrent || std1.CloudSHA256 != vlistsUpdatedSHA || std1.State == nil {
		t.Fatalf("expected upgraded VLists.db on first pull, got %+v", std1)
	}
	activeCtxID = std1.State.ContextID
	if got := backend.standardsDownloads.Load(); got != 1 {
		t.Fatalf("expected 1 VLists gzip download, got %d", got)
	}

	std2, err := kiriCloud.PullCloudStandards(ctx, svc, activeCtxID)
	if err != nil {
		t.Fatalf("PullCloudStandards (304 already current): %v", err)
	}
	if std2.Updated || !std2.AlreadyCurrent {
		t.Fatalf("expected AlreadyCurrent=true on second pull, got %+v", std2)
	}
	if got := backend.standardsDownloads.Load(); got != 1 {
		t.Fatalf("expected 304 to skip re-downloading gzip payload, downloads=%d", got)
	}

	// 6. PullBECMasterSubset: unbypassable server-side rare-plant redaction for non-custodians vs unredacted custodian.
	kiriSubsetPath := filepath.Join(t.TempDir(), "KiriCoast.db")
	kiriPull, err := kiriCloud.PullBECMasterSubset(ctx, svc, activeCtxID, cloudsync.PullSubsetRequest{
		Filter:                   cloudsync.SubsetFilter{Zones: []string{"CWH"}},
		TargetProject:            "KiriCoast",
		DestinationPath:          kiriSubsetPath,
		ActivateOnSuccess:        false,
		MaskSensitiveCoordinates: false, // non-custodian attempts to disable redaction; server MUST force it ON
	})
	if err != nil {
		t.Fatalf("Kiri PullBECMasterSubset: %v", err)
	}
	if kiriPull.PlotCount != 1 || kiriPull.MaskedSensitivePlots != 1 {
		t.Fatalf("expected server-enforced masking for contributor, got %+v", kiriPull)
	}
	kiriSubDB, err := sqlutil.OpenReadOnlyContext(ctx, kiriSubsetPath)
	if err != nil {
		t.Fatalf("open Kiri subset db: %v", err)
	}
	var gotLat, gotLon, gotUTME, gotUTMN float64
	if err := kiriSubDB.QueryRowContext(ctx, `SELECT "Latitude", "Longitude", "UTMEasting", "UTMNorthing" FROM "KiriCoast_Env" WHERE "PlotNumber" = '00337'`).Scan(&gotLat, &gotLon, &gotUTME, &gotUTMN); err != nil {
		_ = kiriSubDB.Close()
		t.Fatalf("read Kiri subset coords: %v", err)
	}
	_ = kiriSubDB.Close()
	if gotLat != 49.2 || gotLon != -123.1 || gotUTME != 490000 || gotUTMN != 5450000 {
		t.Fatalf("expected 0.1 deg / 10 km redacted coords for contributor, got lat=%v lon=%v utmE=%v utmN=%v", gotLat, gotLon, gotUTME, gotUTMN)
	}

	willSubsetPath := filepath.Join(t.TempDir(), "WillCoast.db")
	willPull, err := willCloud.PullBECMasterSubset(ctx, svc, activeCtxID, cloudsync.PullSubsetRequest{
		Filter:                   cloudsync.SubsetFilter{Zones: []string{"CWH"}},
		TargetProject:            "WillCoast",
		DestinationPath:          willSubsetPath,
		ActivateOnSuccess:        false,
		MaskSensitiveCoordinates: false,
	})
	if err != nil {
		t.Fatalf("Will PullBECMasterSubset: %v", err)
	}
	if willPull.MaskedSensitivePlots != 0 {
		t.Fatalf("expected custodian unredacted pull, got %+v", willPull)
	}
	willSubDB, err := sqlutil.OpenReadOnlyContext(ctx, willSubsetPath)
	if err != nil {
		t.Fatalf("open Will subset db: %v", err)
	}
	if err := willSubDB.QueryRowContext(ctx, `SELECT "Latitude", "Longitude", "UTMEasting", "UTMNorthing" FROM "WillCoast_Env" WHERE "PlotNumber" = '00337'`).Scan(&gotLat, &gotLon, &gotUTME, &gotUTMN); err != nil {
		_ = willSubDB.Close()
		t.Fatalf("read Will subset coords: %v", err)
	}
	_ = willSubDB.Close()
	if gotLat != 49.2827 || gotLon != -123.1456 || gotUTME != 491234 || gotUTMN != 5456789 {
		t.Fatalf("expected unredacted coords for custodian, got lat=%v lon=%v utmE=%v utmN=%v", gotLat, gotLon, gotUTME, gotUTMN)
	}

	// 7. SubmitProjectToStaging (multipart .db.gz), List, Detail, MergePreview, Merge, and Reject.
	passCompliance := func(context.Context, *vprocore.ContextService, string, bool) (cloudsync.ComplianceGateResult, error) {
		return cloudsync.ComplianceGateResult{
			Passed:        true,
			BlockingCount: 0,
			Summary:       map[string]int{"envCodeErrors": 0},
			ReportJSON:    []byte(`{"passed":true}`),
		}, nil
	}
	sub1, err := kiriCloud.SubmitProjectToStaging(ctx, svc, activeCtxID, cloudsync.SubmitStagingRequest{
		SubmitterNotes: "E2E field batch 1",
	}, passCompliance)
	if err != nil {
		t.Fatalf("Kiri SubmitProjectToStaging: %v", err)
	}
	if sub1.SubmissionID == "" || sub1.SubmittedBy != "kiri@example.com" || sub1.Status != "pending" || !sub1.CompliancePassed {
		t.Fatalf("unexpected staging submission result: %+v", sub1)
	}

	listRes, err := kiriCloud.ListStagingSubmissions(ctx, cloudsync.ListSubmissionsFilter{Status: "pending"})
	if err != nil || len(listRes) != 1 || listRes[0].SubmissionID != sub1.SubmissionID {
		t.Fatalf("ListStagingSubmissions: res=%+v err=%v", listRes, err)
	}
	detailRes, err := kiriCloud.GetStagingSubmissionDetail(ctx, sub1.SubmissionID)
	if err != nil || detailRes.Summary.SubmissionID != sub1.SubmissionID || detailRes.Summary.SubmitterNotes != "E2E field batch 1" {
		t.Fatalf("GetStagingSubmissionDetail: res=%+v err=%v", detailRes, err)
	}

	// Contributor MUST be forbidden from Custodian merge endpoints.
	if _, err := kiriCloud.PreviewStagingToMasterMerge(ctx, cloudsync.StagingMergePreviewRequest{SubmissionID: sub1.SubmissionID}); err == nil {
		t.Fatal("expected contributor PreviewStagingToMasterMerge to fail with 403 forbidden")
	} else {
		var gwErr *cloudsync.GatewayHTTPError
		if !errors.As(err, &gwErr) || gwErr.StatusCode != http.StatusForbidden || gwErr.Code != cloudgateway.ErrCodeForbidden {
			t.Fatalf("expected 403 forbidden for contributor merge preview, got %T: %v", err, err)
		}
	}

	// Custodian previews and executes 3-way merge.
	mergePrev, err := willCloud.PreviewStagingToMasterMerge(ctx, cloudsync.StagingMergePreviewRequest{SubmissionID: sub1.SubmissionID})
	if err != nil || mergePrev.PreviewDigest == "" {
		t.Fatalf("Will PreviewStagingToMasterMerge: prev=%+v err=%v", mergePrev, err)
	}
	mergeExec, err := willCloud.ExecuteStagingToMasterMerge(ctx, cloudsync.StagingMergeExecuteRequest{
		SubmissionID:          sub1.SubmissionID,
		ExpectedPreviewDigest: mergePrev.PreviewDigest,
		ReviewerNotes:         "Approved by custodian in E2E",
	})
	if err != nil || mergeExec.MergeTxID == "" || mergeExec.TailAuditHash == "" {
		t.Fatalf("Will ExecuteStagingToMasterMerge: res=%+v err=%v", mergeExec, err)
	}

	// Second submission withdrawn/rejected by contributor owner.
	sub2, err := kiriCloud.SubmitProjectToStaging(ctx, svc, activeCtxID, cloudsync.SubmitStagingRequest{
		SubmitterNotes: "E2E field batch 2 (to withdraw)",
	}, passCompliance)
	if err != nil {
		t.Fatalf("Kiri SubmitProjectToStaging #2: %v", err)
	}
	rejRes, err := kiriCloud.RejectStagingSubmission(ctx, cloudsync.RejectSubmissionRequest{
		SubmissionID:  sub2.SubmissionID,
		ReviewerNotes: "Withdrawing duplicate batch",
	})
	if err != nil || rejRes.Status != "rejected" {
		t.Fatalf("Kiri self RejectStagingSubmission: res=%+v err=%v", rejRes, err)
	}

	// 8a. Reactive HTTP 401 -> forceRefresh (/api/auth/refresh) -> automatic retry with fresh Bearer JWT.
	refreshCallsBefore401 := refreshCalls.Load()
	forceFirst401.Store(true)
	repAfter401, err := kiriCloud.TestCloudConnection(ctx)
	if err != nil || !repAfter401.Connected {
		t.Fatalf("expected reactive 401 -> refresh -> retry to succeed, rep=%+v err=%v", repAfter401, err)
	}
	if forceFirst401.Load() {
		t.Fatal("expected forced 401 to have been exercised")
	}
	if delta := refreshCalls.Load() - refreshCallsBefore401; delta != 1 {
		t.Fatalf("expected exactly 1 /api/auth/refresh after reactive 401, got %d", delta)
	}

	// 8b. Expired JWT -> single-flight /api/auth/refresh -> automatic retry across concurrent requests.
	// Advance clock past AccessTokenTTL (24h) so Kiri's cached JWT expires, while RefreshTokenTTL (180d) remains valid.
	refreshCallsBefore := refreshCalls.Load()
	clock.Advance(authserver.AccessTokenTTL + 5*time.Minute)

	const concurrency = 4
	var wg sync.WaitGroup
	errCh := make(chan error, concurrency)
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rep, cErr := kiriCloud.TestCloudConnection(ctx)
			if cErr != nil {
				errCh <- cErr
				return
			}
			if !rep.Connected {
				errCh <- errors.New("expected connected=true after refresh")
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for cErr := range errCh {
		t.Fatalf("concurrent expired-JWT TestCloudConnection failed: %v", cErr)
	}
	if delta := refreshCalls.Load() - refreshCallsBefore; delta != 1 {
		t.Fatalf("expected exactly 1 single-flight /api/auth/refresh call across %d concurrent requests, got %d", concurrency, delta)
	}

	// 9. Disabled account -> immediate 403 account_disabled without retry loop.
	if _, err := willAuth.SetAuthUserDisabled(ctx, kiriSess.UserID, true); err != nil {
		t.Fatalf("Will SetAuthUserDisabled(true): %v", err)
	}
	refreshCallsBeforeDisable := refreshCalls.Load()
	_, err = kiriCloud.TestCloudConnection(ctx)
	if err == nil {
		t.Fatal("expected disabled account TestCloudConnection to fail with 403 account_disabled")
	}
	var gwErr *cloudsync.GatewayHTTPError
	if !errors.As(err, &gwErr) || gwErr.StatusCode != http.StatusForbidden || gwErr.Code != cloudgateway.ErrCodeAccountDisabled {
		t.Fatalf("expected 403 account_disabled, got %T: %v", err, err)
	}
	if refreshCalls.Load() != refreshCallsBeforeDisable {
		t.Fatalf("disabled account 403 must not trigger refresh loop")
	}
}
