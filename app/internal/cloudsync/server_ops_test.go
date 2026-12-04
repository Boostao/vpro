package cloudsync

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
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
