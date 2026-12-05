package cloudsync

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestNewServerExecutorRejectsMissingOrInsecureRemoteDSN(t *testing.T) {
	ctx := context.Background()

	if _, err := NewServerExecutor(ctx, ServerConfig{}); err == nil {
		t.Fatal("expected error for empty ContribDSN")
	}

	// Remote host with sslmode=disable must be rejected unless AllowInsecureDevTLS is explicitly true.
	_, err := NewServerExecutor(ctx, ServerConfig{
		ContribDSN: "postgres://vpro_contrib:SuperSecretPass99@becmaster.example.com:5432/becmaster?sslmode=disable",
	})
	if err == nil {
		t.Fatal("expected remote sslmode=disable ContribDSN to be rejected")
	}
	if strings.Contains(err.Error(), "SuperSecretPass99") {
		t.Fatalf("expected DSN password to be redacted from error, got: %v", err)
	}

	// Remote custodian DSN with sslmode=disable must also be rejected.
	_, err = NewServerExecutor(ctx, ServerConfig{
		ContribDSN:   "postgres://vpro_contrib:PassA@127.0.0.1:5432/becmaster?sslmode=disable",
		CustodianDSN: "postgres://vpro_cust:SecretCustPass88@becmaster.example.com:5432/becmaster?sslmode=disable",
	})
	if err == nil {
		t.Fatal("expected remote sslmode=disable CustodianDSN to be rejected")
	}
	if strings.Contains(err.Error(), "SecretCustPass88") {
		t.Fatalf("expected custodian password to be redacted from error, got: %v", err)
	}
}

func TestServerExecutorPoolCapsAndTotalLimit(t *testing.T) {
	ctx := context.Background()
	exec, err := NewServerExecutor(ctx, ServerConfig{
		ContribDSN:        "postgres://vpro_contrib:pw1@127.0.0.1:5432/becmaster?sslmode=disable",
		CustodianDSN:      "postgres://vpro_cust:pw2@127.0.0.1:5432/becmaster?sslmode=disable",
		ContribMaxConns:   40,
		CustodianMaxConns: 20,
	})
	if err != nil {
		t.Fatalf("NewServerExecutor localhost failed: %v", err)
	}
	defer exec.Close()

	contribMax, custMax := exec.PoolLimits()
	if contribMax != 4 {
		t.Fatalf("expected contrib pool cap clamped to 4, got %d", contribMax)
	}
	if custMax != 2 {
		t.Fatalf("expected custodian pool cap clamped to 2, got %d", custMax)
	}
	if contribMax+custMax > 6 {
		t.Fatalf("expected total pool cap <= 6, got %d", contribMax+custMax)
	}
}

func TestServerActorRolesAndOwnership(t *testing.T) {
	viewer := ServerActor{UserID: "u1", Email: "Viewer@Gov.BC.CA", DisplayName: "Pat", Role: "viewer"}
	contrib := ServerActor{UserID: "u2", Email: "contrib@gov.bc.ca", DisplayName: "Alex", Role: "contributor"}
	cust := ServerActor{UserID: "u3", Email: "cust@gov.bc.ca", DisplayName: "Morgan", Role: "CUSTODIAN"}

	if viewer.IsCustodian() || viewer.CanSubmitStaging() || viewer.NormalizedRole() != RoleModeViewer {
		t.Fatalf("unexpected viewer role flags: %+v", viewer)
	}
	if contrib.IsCustodian() || !contrib.CanSubmitStaging() || contrib.NormalizedRole() != RoleModeContributor {
		t.Fatalf("unexpected contributor role flags: %+v", contrib)
	}
	if !cust.IsCustodian() || !cust.CanSubmitStaging() || cust.NormalizedRole() != RoleModeCustodian {
		t.Fatalf("unexpected custodian role flags: %+v", cust)
	}
	if got := viewer.ActorIdentity(); got != "viewer@gov.bc.ca" {
		t.Fatalf("ActorIdentity = %q, want viewer@gov.bc.ca", got)
	}
	if got := viewer.AuditLabel(); got != "Pat <viewer@gov.bc.ca>" {
		t.Fatalf("AuditLabel = %q, want Pat <viewer@gov.bc.ca>", got)
	}

	if !submissionOwnedByActor("contrib@gov.bc.ca", contrib) {
		t.Fatal("expected exact email match to satisfy ownership")
	}
	if !submissionOwnedByActor("Alex <CONTRIB@gov.bc.ca>", contrib) {
		t.Fatal("expected display-name <email> match to satisfy ownership")
	}
	if submissionOwnedByActor("other@gov.bc.ca", contrib) {
		t.Fatal("expected different user email to fail ownership")
	}
	if submissionOwnedByActor("", contrib) {
		t.Fatal("expected empty submitted_by to fail ownership")
	}
}

func TestServerExecutorMustMaskSensitiveUnconditionalForNonCustodians(t *testing.T) {
	exec := &ServerExecutor{}
	viewer := ServerActor{Email: "v@gov.bc.ca", Role: RoleModeViewer}
	contrib := ServerActor{Email: "c@gov.bc.ca", Role: RoleModeContributor}
	cust := ServerActor{Email: "k@gov.bc.ca", Role: RoleModeCustodian}

	if !exec.mustMaskSensitive(viewer, false) {
		t.Fatal("viewer must ALWAYS be masked even when client requests mask=false")
	}
	if !exec.mustMaskSensitive(contrib, false) {
		t.Fatal("contributor must ALWAYS be masked even when client requests mask=false")
	}
	if exec.mustMaskSensitive(cust, false) {
		t.Fatal("custodian with mask=false should be allowed unredacted output")
	}
	if !exec.mustMaskSensitive(cust, true) {
		t.Fatal("custodian with mask=true must still be masked")
	}
}

func TestFindSensitivePlotsServerFailClosed(t *testing.T) {
	ctx := context.Background()

	// Missing standards.usys_spp_attributes -> ErrRedactionMetadataMissing.
	if _, err := findSensitivePlotsServerFailClosed(ctx, &fakeSensitivePG{hasAttrTable: false}, []string{"00337"}); !errors.Is(err, ErrRedactionMetadataMissing) {
		t.Fatalf("expected ErrRedactionMetadataMissing when table is missing, got: %v", err)
	}
	// Present but 0 Red/Blue rows -> ErrRedactionMetadataMissing (even on empty plot list).
	if _, err := findSensitivePlotsServerFailClosed(ctx, &fakeSensitivePG{hasAttrTable: true}, nil); !errors.Is(err, ErrRedactionMetadataMissing) {
		t.Fatalf("expected ErrRedactionMetadataMissing when table has 0 Red/Blue rows, got: %v", err)
	}
	// Present with Red/Blue rows -> returns matching sensitive plots.
	plots, err := findSensitivePlotsServerFailClosed(ctx, &fakeSensitivePG{
		hasAttrTable:   true,
		sensitiveCodes: []string{"RARESPP"},
		sensitivePlots: []string{"00337"},
	}, []string{"00337", "00338"})
	if err != nil {
		t.Fatalf("expected populated metadata to succeed, got: %v", err)
	}
	if _, ok := plots["00337"]; !ok || len(plots) != 1 {
		t.Fatalf("unexpected sensitive plots set: %+v", plots)
	}
}

func TestServerExecutorLoadEmbeddedTemplateReview(t *testing.T) {
	ctx := context.Background()
	exec := &ServerExecutor{}
	review, err := exec.loadEmbeddedTemplateReview(ctx)
	if err != nil {
		t.Fatalf("loadEmbeddedTemplateReview failed: %v", err)
	}
	if review == nil || len(review.Templates) == 0 {
		t.Fatal("expected non-empty embedded VP08 template snapshot")
	}
	ddl, err := collectSubsetDDLStatements(ctx, "CloudSub", review)
	if err != nil {
		t.Fatalf("collectSubsetDDLStatements failed: %v", err)
	}
	found := map[string]bool{}
	for _, stmt := range ddl {
		found[stmt.targetTable] = true
	}
	for _, want := range []string{"CloudSub_Env", "CloudSub_Veg", "CloudSub_Humus", "CloudSub_Mineral", "CloudSub_Other", "CloudSub_Admin", "CloudSub_Audit", "CloudSub_Metadata"} {
		if !found[want] {
			t.Fatalf("expected generated subset DDL to contain %s, got %+v", want, found)
		}
	}
}

func TestCountSQLiteStagingRowsAndScopeFilter(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "staging_sample.db")
	db, err := sqlutil.OpenWALCreateSQLite(dbPath)
	if err != nil {
		t.Fatalf("open temp sqlite: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE "Demo_Env" ("PlotNumber" TEXT PRIMARY KEY, "Zone" TEXT)`,
		`CREATE TABLE "Demo_Veg" ("ID" INTEGER PRIMARY KEY, "PlotNumber" TEXT, "Species" TEXT)`,
		`INSERT INTO "Demo_Env" VALUES ('00337', 'CWH'), ('00338', 'ICH'), ('', 'ESSF')`,
		`INSERT INTO "Demo_Veg" VALUES (1, '00337', 'TSUGHET'), (2, '00337', 'THUJPLI'), (3, '00338', 'PICEENG')`,
	}
	for _, s := range stmts {
		if _, err := db.ExecContext(ctx, s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}

	plots, veg, err := countSQLiteStagingRows(ctx, db, "Demo", nil)
	if err != nil {
		t.Fatalf("countSQLiteStagingRows(unscoped): %v", err)
	}
	if plots != 2 || veg != 3 {
		t.Fatalf("got plots=%d veg=%d, want plots=2 veg=3", plots, veg)
	}

	plots, veg, err = countSQLiteStagingRows(ctx, db, "Demo", map[string]struct{}{"00337": {}})
	if err != nil {
		t.Fatalf("countSQLiteStagingRows(scoped): %v", err)
	}
	if plots != 1 || veg != 2 {
		t.Fatalf("got scoped plots=%d veg=%d, want plots=1 veg=2", plots, veg)
	}
}

func TestBuildSubsetWhereClauseWithAlias(t *testing.T) {
	whereSQL, args, err := buildSubsetWhereClauseWithAlias(SubsetFilter{
		Zones:       []string{"CWH", "ICH"},
		PlotNumbers: []string{"00337"},
		BBox:        []float64{-124.0, 49.0, -122.0, 50.5},
	}, false, "e", false)
	if err != nil {
		t.Fatalf("buildSubsetWhereClauseWithAlias failed: %v", err)
	}
	if !strings.Contains(whereSQL, `e."Zone" = ANY($1)`) || !strings.Contains(whereSQL, `e."PlotNumber" = ANY($2)`) {
		t.Fatalf("unexpected aliased WHERE clause: %s", whereSQL)
	}
	if len(args) != 6 {
		t.Fatalf("expected 6 bind args, got %d", len(args))
	}

	// Inverted bounding box must fail validation.
	if _, _, err := buildSubsetWhereClauseWithAlias(SubsetFilter{BBox: []float64{-122.0, 55.0, -124.0, 50.0}}, false, "e", false); err == nil {
		t.Fatal("expected inverted bbox to fail validation")
	}
}

func TestTableQueryResultJSONSerialization(t *testing.T) {
	zero := 0
	noMask := false
	envRes := TableQueryResult{
		Table:                "env",
		Columns:              []string{"PlotNumber"},
		Types:                []string{"text"},
		Rows:                 [][]any{{"00337"}},
		SensitivePlotsMasked: &zero,
		CoordinatesMasked:    &noMask,
	}
	rawEnv, err := json.Marshal(envRes)
	if err != nil {
		t.Fatalf("marshal env result: %v", err)
	}
	if !strings.Contains(string(rawEnv), `"sensitivePlotsMasked":0`) || !strings.Contains(string(rawEnv), `"coordinatesMasked":false`) {
		t.Fatalf("expected env result to explicitly include sensitivePlotsMasked and coordinatesMasked, got: %s", rawEnv)
	}

	vegRes := TableQueryResult{
		Table:   "veg",
		Columns: []string{"PlotNumber", "Species"},
		Types:   []string{"text", "text"},
		Rows:    [][]any{{"00337", "TSUGHET"}},
	}
	rawVeg, err := json.Marshal(vegRes)
	if err != nil {
		t.Fatalf("marshal veg result: %v", err)
	}
	if strings.Contains(string(rawVeg), "sensitivePlotsMasked") || strings.Contains(string(rawVeg), "coordinatesMasked") {
		t.Fatalf("expected veg result to omit env redaction fields, got: %s", rawVeg)
	}
}

func TestParseSnapshotZoneFilter(t *testing.T) {
	if got := parseSnapshotZoneFilter("   "); len(got) != 0 {
		t.Fatalf("expected empty slice for blank zoneFilter, got %v", got)
	}
	gotSingle := parseSnapshotZoneFilter("CWH")
	if len(gotSingle) != 1 || gotSingle[0] != "CWH" {
		t.Fatalf("expected [CWH], got %v", gotSingle)
	}
	gotMulti := parseSnapshotZoneFilter("CWH, ICH , , ESSF, CWH")
	if len(gotMulti) != 3 || gotMulti[0] != "CWH" || gotMulti[1] != "ICH" || gotMulti[2] != "ESSF" {
		t.Fatalf("expected [CWH ICH ESSF], got %v", gotMulti)
	}
}

func TestServerActorRegionalEcologistMapsToContributor(t *testing.T) {
	reg := ServerActor{UserID: "u4", Email: "reg@gov.bc.ca", DisplayName: "Reg", Role: "regional_ecologist"}
	if reg.NormalizedRole() != RoleModeContributor {
		t.Fatalf("regional_ecologist NormalizedRole = %q, want %q", reg.NormalizedRole(), RoleModeContributor)
	}
	if !reg.CanSubmitStaging() {
		t.Fatal("regional_ecologist must be allowed to submit to staging")
	}
	if reg.IsCustodian() {
		t.Fatal("regional_ecologist must not be treated as custodian")
	}
}

func TestServerExecutorMustLogDownloadUnconditionalForNonCustodians(t *testing.T) {
	exec := &ServerExecutor{}
	falseVal := false
	trueVal := true
	viewer := ServerActor{Email: "v@gov.bc.ca", Role: RoleModeViewer}
	contrib := ServerActor{Email: "c@gov.bc.ca", Role: RoleModeContributor}
	reg := ServerActor{Email: "r@gov.bc.ca", Role: "regional_ecologist"}
	cust := ServerActor{Email: "k@gov.bc.ca", Role: RoleModeCustodian}

	for _, actor := range []ServerActor{viewer, contrib, reg} {
		if !exec.mustLogDownload(actor, &falseVal) {
			t.Fatalf("non-custodian %q must ALWAYS log downloads even when logDownload=false", actor.Role)
		}
		if !exec.mustLogDownload(actor, nil) {
			t.Fatalf("non-custodian %q must ALWAYS log downloads when logDownload=nil", actor.Role)
		}
	}
	if exec.mustLogDownload(cust, &falseVal) {
		t.Fatal("custodian with logDownload=false should be allowed to skip download log")
	}
	if !exec.mustLogDownload(cust, nil) || !exec.mustLogDownload(cust, &trueVal) {
		t.Fatal("custodian with logDownload=nil/true must log download")
	}
}

func TestServerExecutorLoadEmbeddedTemplateReviewNoOncePoisoning(t *testing.T) {
	exec := &ServerExecutor{}
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := exec.loadEmbeddedTemplateReview(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on canceled caller ctx, got: %v", err)
	}

	// Subsequent call with live context MUST succeed (no permanent sync.Once poisoning).
	review, err := exec.loadEmbeddedTemplateReview(context.Background())
	if err != nil {
		t.Fatalf("loadEmbeddedTemplateReview failed after earlier canceled request: %v", err)
	}
	if review == nil || len(review.Templates) == 0 {
		t.Fatal("expected valid templates after recovery")
	}
}

func TestValidateJSONQueryRowLimitAndDedicatedConnSemaphore(t *testing.T) {
	// Hard row caps reject oversized limits with guidance to use SQLite subset pull.
	if _, err := validateJSONQueryRowLimit(maxJSONQueryEnvRows+1, maxJSONQueryEnvRows, "query/env"); !errors.Is(err, ErrBadRequest) || !strings.Contains(err.Error(), "/api/cloud/v1/subset/pull") {
		t.Fatalf("expected ErrBadRequest directing to subset/pull for env limit overflow, got: %v", err)
	}
	if _, err := validateJSONQueryRowLimit(maxJSONQueryVegRows+1, maxJSONQueryVegRows, "query/veg"); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for veg limit overflow, got: %v", err)
	}
	if _, err := validateJSONQueryRowLimit(maxJSONQuerySoilRows+1, maxJSONQuerySoilRows, "query/soil"); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for soil limit overflow, got: %v", err)
	}
	if eff, err := validateJSONQueryRowLimit(0, maxJSONQueryEnvRows, "query/env"); err != nil || eff != maxJSONQueryEnvRows {
		t.Fatalf("expected default cap %d, got eff=%d err=%v", maxJSONQueryEnvRows, eff, err)
	}

	// Dedicated connection semaphore bounds concurrent slots to maxServerDedicatedConns.
	exec := &ServerExecutor{dedicatedConnSem: make(chan struct{}, maxServerDedicatedConns)}
	rel1, err := exec.acquireDedicatedConnSlot(context.Background())
	if err != nil {
		t.Fatalf("slot 1 failed: %v", err)
	}
	rel2, err := exec.acquireDedicatedConnSlot(context.Background())
	if err != nil {
		t.Fatalf("slot 2 failed: %v", err)
	}
	shortCtx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if _, err := exec.acquireDedicatedConnSlot(shortCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected 3rd concurrent dedicated slot to block until deadline, got: %v", err)
	}
	rel1()
	rel3, err := exec.acquireDedicatedConnSlot(context.Background())
	if err != nil {
		t.Fatalf("slot 3 should succeed after release: %v", err)
	}
	rel2()
	rel3()
}

func TestDecompressGzipLimitRejectsOversizedPayload(t *testing.T) {
	raw := bytes.Repeat([]byte("A"), 4096)
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := decompressGzipLimit(buf.Bytes(), 4096)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("expected exact-limit payload to succeed: len=%d err=%v", len(got), err)
	}
	if _, err := decompressGzipLimit(buf.Bytes(), 1024); err == nil || !strings.Contains(err.Error(), "exceeds maximum allowed size") {
		t.Fatalf("expected oversized gzip payload to be rejected, got: %v", err)
	}
}

func createMinimalStagingVP08DB(t *testing.T, proj string, extraSQL ...string) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), proj+".db")
	db, err := sqlutil.OpenWALCreateSQLite(dbPath)
	if err != nil {
		t.Fatalf("create staging sqlite: %v", err)
	}
	defer db.Close()

	baseStmts := []string{
		fmt.Sprintf(`CREATE TABLE "%s_Env" ("PlotNumber" TEXT PRIMARY KEY, "Zone" TEXT)`, proj),
		fmt.Sprintf(`CREATE TABLE "%s_Admin" ("Plot" TEXT PRIMARY KEY)`, proj),
		fmt.Sprintf(`CREATE TABLE "%s_Veg" ("ID" INTEGER PRIMARY KEY, "PlotNumber" TEXT, "Species" TEXT, "Cover1" REAL)`, proj),
		fmt.Sprintf(`CREATE TABLE "%s_Humus" ("ID" INTEGER PRIMARY KEY, "PlotNumber" TEXT, "Horizon" TEXT, "UpperDepth" REAL, "LowerDepth" REAL)`, proj),
		fmt.Sprintf(`CREATE TABLE "%s_Mineral" ("ID" INTEGER PRIMARY KEY, "PlotNumber" TEXT, "Horizon" TEXT, "UpperDepth" REAL, "LowerDepth" REAL, "Texture" TEXT, "Colour" TEXT)`, proj),
		fmt.Sprintf(`CREATE TABLE "%s_Other" ("ID" INTEGER PRIMARY KEY, "PlotNumber" TEXT)`, proj),
		fmt.Sprintf(`CREATE TABLE "%s_Metadata" ("ID" INTEGER PRIMARY KEY, "ProjectID" TEXT)`, proj),
		fmt.Sprintf(`CREATE TABLE "%s_Audit" ("ID" INTEGER PRIMARY KEY, "PlotNumber" TEXT)`, proj),
		`CREATE TABLE "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)`,
		fmt.Sprintf(`INSERT INTO "_table_metadata" VALUES ('%s_Env','VP08'),('%s_Admin','VP08'),('%s_Veg','VP08'),('%s_Humus','VP08'),('%s_Mineral','VP08'),('%s_Other','VP08'),('%s_Metadata','VP08'),('%s_Audit','VP08')`, proj, proj, proj, proj, proj, proj, proj, proj),
		fmt.Sprintf(`INSERT INTO "%s_Env" VALUES ('00337', 'CWH')`, proj),
		fmt.Sprintf(`INSERT INTO "%s_Admin" VALUES ('00337')`, proj),
		fmt.Sprintf(`INSERT INTO "%s_Veg" VALUES (1, '00337', 'TSUGHET', 25.0)`, proj),
		fmt.Sprintf(`INSERT INTO "%s_Humus" VALUES (1, '00337', 'L', 5.0, 2.0)`, proj),
		fmt.Sprintf(`INSERT INTO "%s_Mineral" VALUES (1, '00337', 'Ah', 0.0, 10.0, 'SL', '10YR3/2')`, proj),
	}
	for _, stmt := range append(baseStmts, extraSQL...) {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("exec %q: %v", stmt, err)
		}
	}
	return dbPath
}

func TestServerExecutorIngestStagingEnforcesServerSideCompliance(t *testing.T) {
	ctx := context.Background()
	exec := &ServerExecutor{}
	contrib := ServerActor{UserID: "u2", Email: "contrib@gov.bc.ca", Role: RoleModeContributor}

	// Clean DB passes standalone server-side Layer-1 compliance validation.
	cleanPath := createMinimalStagingVP08DB(t, "FieldClean")
	cleanDB, err := sqlutil.OpenReadOnlyContext(ctx, cleanPath)
	if err != nil {
		t.Fatal(err)
	}
	res, spp, err := validateVP08SQLiteLayer1Compliance(ctx, cleanDB, "", "FieldClean", nil)
	_ = cleanDB.Close()
	if err != nil || !res.Passed || res.BlockingCount != 0 {
		t.Fatalf("expected clean DB to pass server Layer-1 compliance, got res=%+v err=%v", res, err)
	}
	if _, ok := spp["TSUGHET"]; !ok {
		t.Fatalf("expected TSUGHET in referenced species set, got %+v", spp)
	}

	// Forged meta.Compliance.Passed=true + CustodianOverride=true from contributor MUST fail server-side gate!
	cases := []struct {
		name string
		sql  string
	}{
		{"forged_out_of_range_cover", `UPDATE "FieldBad_Veg" SET "Cover1" = 150.0 WHERE "ID" = 1`},
		{"forged_non_numeric_cover", `UPDATE "FieldBad_Veg" SET "Cover1" = 'bad' WHERE "ID" = 1`},
		{"forged_missing_admin_row", `DELETE FROM "FieldBad_Admin" WHERE "Plot" = '00337'`},
		{"forged_inverted_lmh25_humus", `UPDATE "FieldBad_Humus" SET "UpperDepth" = 1.0, "LowerDepth" = 5.0 WHERE "ID" = 1`},
		{"forged_oversized_plot_number", `INSERT INTO "FieldBad_Env" VALUES ('12345678', 'CWH'); INSERT INTO "FieldBad_Admin" VALUES ('12345678')`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			badPath := createMinimalStagingVP08DB(t, "FieldBad", tc.sql)
			forgedMeta := StagingIngestMeta{
				ProjectName:       "FieldBad",
				CustodianOverride: true, // contributor must NOT be allowed to override!
				Compliance: ComplianceGateResult{
					Passed:        true,
					BlockingCount: 0,
				},
			}
			_, err := exec.IngestStagingSubmission(ctx, contrib, forgedMeta, badPath)
			if !errors.Is(err, ErrComplianceFailed) {
				t.Fatalf("%s: expected ErrComplianceFailed on forged compliance, got: %v", tc.name, err)
			}
		})
	}

	// Oversized UserSpeciesManifest must be rejected upfront with ErrBadRequest.
	hugeManifest := make([]CloudUserSpeciesRecord, maxUserSpeciesManifestEntries+1)
	for i := range hugeManifest {
		hugeManifest[i] = CloudUserSpeciesRecord{Code: fmt.Sprintf("SP%05d", i)}
	}
	_, err = exec.IngestStagingSubmission(ctx, contrib, StagingIngestMeta{
		ProjectName:         "FieldClean",
		Compliance:          ComplianceGateResult{Passed: true},
		UserSpeciesManifest: CloudUserSpeciesManifest{Species: hugeManifest},
	}, cleanPath)
	if !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for oversized manifest, got: %v", err)
	}
}

type mockSpeciesBatchPG struct {
	queries  int
	official map[string][2]string // UPPER(Code) -> {Code, ScientificName}
	synonyms map[string][2]string // UPPER(OldCode) -> {Code, ScientificName}
}

type mockStringSliceRows struct {
	pgx.Rows
	rows [][]string
	idx  int
	err  error
}

func (r *mockStringSliceRows) Close()                                       {}
func (r *mockStringSliceRows) Err() error                                   { return r.err }
func (r *mockStringSliceRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *mockStringSliceRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *mockStringSliceRows) Next() bool {
	if r.idx < len(r.rows) {
		r.idx++
		return true
	}
	return false
}
func (r *mockStringSliceRows) Scan(dest ...any) error {
	cur := r.rows[r.idx-1]
	for i := range dest {
		if p, ok := dest[i].(*string); ok && i < len(cur) {
			*p = cur[i]
		}
	}
	return nil
}
func (r *mockStringSliceRows) Values() ([]any, error) { return nil, nil }
func (r *mockStringSliceRows) RawValues() [][]byte    { return nil }
func (r *mockStringSliceRows) Conn() *pgx.Conn        { return nil }

type mockBoolRow struct {
	val bool
	err error
}

func (r mockBoolRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if p, ok := dest[0].(*bool); ok {
		*p = r.val
	}
	return nil
}

func (m *mockSpeciesBatchPG) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return mockBoolRow{val: len(m.official) > 0}
}

func (m *mockSpeciesBatchPG) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	m.queries++
	codes, _ := args[0].([]string)
	var out [][]string
	if strings.Contains(sql, `UPPER("OldCode") = ANY($1)`) {
		for _, c := range codes {
			if hit, ok := m.synonyms[c]; ok {
				out = append(out, []string{c, hit[0], hit[1]})
			}
		}
	} else if strings.Contains(sql, `SELECT DISTINCT UPPER(TRIM("Code"))`) {
		for _, c := range codes {
			if _, ok := m.official[c]; ok {
				out = append(out, []string{c})
			}
		}
	} else {
		for _, c := range codes {
			if hit, ok := m.official[c]; ok {
				out = append(out, []string{c, hit[0], hit[1]})
			}
		}
	}
	return &mockStringSliceRows{rows: out}, nil
}

func TestResolveProvisionalSpeciesDiffsBatchedANY(t *testing.T) {
	mock := &mockSpeciesBatchPG{
		official: map[string][2]string{"TSUGHET": {"TSUGHET", "Tsuga heterophylla"}},
		synonyms: map[string][2]string{"OLDSPP": {"NEWSPP", "New species"}},
	}
	species := make([]CloudUserSpeciesRecord, 0, 50)
	species = append(species,
		CloudUserSpeciesRecord{Code: "tsughet"},
		CloudUserSpeciesRecord{Code: "oldspp"},
	)
	for i := 0; i < 48; i++ {
		species = append(species, CloudUserSpeciesRecord{Code: fmt.Sprintf("PROV%02d", i)})
	}

	diffs, err := resolveProvisionalSpeciesDiffs(context.Background(), mock, species)
	if err != nil {
		t.Fatalf("resolveProvisionalSpeciesDiffs failed: %v", err)
	}
	if mock.queries != 2 {
		t.Fatalf("expected exactly 2 batched ANY($1) queries for 50 species (not N+1), got %d", mock.queries)
	}
	if len(diffs) != 50 {
		t.Fatalf("expected 50 diffs, got %d", len(diffs))
	}
	if diffs[0].Status != "matches_official" || diffs[0].OfficialCode != "TSUGHET" {
		t.Fatalf("unexpected diff[0]: %+v", diffs[0])
	}
	if diffs[1].Status != "matches_synonym" || diffs[1].OfficialCode != "NEWSPP" {
		t.Fatalf("unexpected diff[1]: %+v", diffs[1])
	}
	if diffs[2].Status != "new_provisional" {
		t.Fatalf("unexpected diff[2]: %+v", diffs[2])
	}

	// Verify batched unlisted species check honors both official PG catalogue and submitted manifest.
	mock.queries = 0
	unlisted, err := countUnlistedSpeciesPG(
		context.Background(),
		mock,
		map[string]struct{}{"TSUGHET": {}, "MYPROV": {}, "BADCODE": {}},
		[]CloudUserSpeciesRecord{{Code: "MYPROV"}},
	)
	if err != nil {
		t.Fatalf("countUnlistedSpeciesPG failed: %v", err)
	}
	if unlisted != 1 || mock.queries != 1 {
		t.Fatalf("expected 1 unlisted species in 1 batched query, got unlisted=%d queries=%d", unlisted, mock.queries)
	}
}
