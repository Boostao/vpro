package cloudsync

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
	"github.com/google/uuid"
)

type stubCloudTokenProvider struct {
	mu           sync.Mutex
	baseURL      string
	signedIn     bool
	role         string
	token        string
	refreshedTok string
	refreshErr   error
	refreshCalls atomic.Int32
}

func (p *stubCloudTokenProvider) BaseURL() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.baseURL
}

func (p *stubCloudTokenProvider) SignedIn() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.signedIn
}

func (p *stubCloudTokenProvider) SessionRole() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.role
}

func (p *stubCloudTokenProvider) AccessToken(_ context.Context, forceRefresh bool) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.signedIn {
		return "", errors.New("not signed in")
	}
	if forceRefresh {
		p.refreshCalls.Add(1)
		if p.refreshErr != nil {
			return "", p.refreshErr
		}
		if p.refreshedTok != "" {
			p.token = p.refreshedTok
		}
	}
	return p.token, nil
}

func buildValidSubsetSQLiteBytes(t *testing.T, svc *vprocore.ContextService, contextID, projectName string) ([]byte, string) {
	t.Helper()
	review, err := svc.ReadNewProjectTemplates(context.Background(), contextID)
	if err != nil {
		t.Fatalf("ReadNewProjectTemplates: %v", err)
	}
	ddlStmts, err := collectSubsetDDLStatements(context.Background(), projectName, review)
	if err != nil {
		t.Fatalf("collectSubsetDDLStatements: %v", err)
	}
	tmpPath := filepath.Join(t.TempDir(), projectName+".db")
	if err := os.WriteFile(tmpPath, nil, 0o600); err != nil {
		t.Fatalf("create staged db file: %v", err)
	}
	db, err := sqlutil.OpenStagedSQLite(tmpPath)
	if err != nil {
		t.Fatalf("OpenStagedSQLite: %v", err)
	}
	for _, stmt := range ddlStmts {
		if _, err := db.Exec(stmt.sql); err != nil {
			_ = db.Close()
			t.Fatalf("exec subset DDL %q: %v", stmt.targetTable, err)
		}
	}
	if _, err := db.Exec(`CREATE TABLE "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)`); err != nil {
		_ = db.Close()
		t.Fatalf("create _table_metadata: %v", err)
	}
	for _, suffix := range vprocore.CoreTables {
		if _, err := db.Exec(`INSERT INTO "_table_metadata" ("table_name", "description") VALUES (?, 'VP08')`, projectName+"_"+suffix); err != nil {
			_ = db.Close()
			t.Fatalf("insert _table_metadata %s: %v", suffix, err)
		}
	}
	if _, err := db.Exec(vprocore.ChildIdentityTableDDL); err != nil {
		_ = db.Close()
		t.Fatalf("create child identity table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO "` + projectName + `_Env" ("PlotNumber", "Zone", "SubZone") VALUES ('00337', 'CWH', 'vm1')`); err != nil {
		_ = db.Close()
		t.Fatalf("insert env: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO "` + projectName + `_Admin" ("Plot") VALUES ('00337')`); err != nil {
		_ = db.Close()
		t.Fatalf("insert admin: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO "` + projectName + `_Metadata" ("ProjectID", "ProjectTitle", "ID") VALUES ('P1', 'Test Subset', 1)`); err != nil {
		_ = db.Close()
		t.Fatalf("insert metadata: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close subset db: %v", err)
	}
	raw, err := os.ReadFile(tmpPath)
	if err != nil {
		t.Fatalf("read subset db: %v", err)
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:])
}

func gzipBytes(t *testing.T, raw []byte) []byte {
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

func TestCloudConfigStatusTransportModeAndOverridePrecedence(t *testing.T) {
	cfgDir := t.TempDir()
	mgr := NewManager(cfgDir, func(string) (string, bool) { return "", false })
	defer mgr.Close()

	// 1. No token provider (server mode / unwired): strictly direct_pg.
	st, err := mgr.GetConfigStatus()
	if err != nil {
		t.Fatalf("GetConfigStatus: %v", err)
	}
	if st.TransportMode != TransportModeDirectPG || st.Configured || st.ConfigSource != "unconfigured" {
		t.Fatalf("unexpected unwired status: %+v", st)
	}
	if _, ok := mgr.activeHTTPGateway(); ok {
		t.Fatalf("expected activeHTTPGateway == false when unwired")
	}

	// 2. Signed-out token provider: still direct_pg.
	tp := &stubCloudTokenProvider{
		baseURL:  "https://vpro.devl.boostao.ca",
		signedIn: false,
		role:     RoleModeCustodian,
		token:    "tok-1",
	}
	mgr.SetTokenProvider(tp)
	st, err = mgr.GetConfigStatus()
	if err != nil {
		t.Fatalf("GetConfigStatus signed out: %v", err)
	}
	if st.TransportMode != TransportModeDirectPG || st.Configured {
		t.Fatalf("expected direct_pg when signed out, got %+v", st)
	}

	// 3. Signed-in VPro Custodian -> auto-selects vpro_account with zero becmaster.env.
	tp.mu.Lock()
	tp.signedIn = true
	tp.mu.Unlock()
	st, err = mgr.GetConfigStatus()
	if err != nil {
		t.Fatalf("GetConfigStatus signed in custodian: %v", err)
	}
	if st.TransportMode != TransportModeVProAccount || !st.Configured || st.ConfigSource != TransportModeVProAccount {
		t.Fatalf("expected vpro_account mode when signed in, got %+v", st)
	}
	if st.ServerURL != "https://vpro.devl.boostao.ca" || st.VProAccountRole != RoleModeCustodian || st.ActiveRoleMode != RoleModeCustodian {
		t.Fatalf("unexpected custodian server/role fields: %+v", st)
	}
	if _, ok := mgr.activeHTTPGateway(); !ok {
		t.Fatalf("expected activeHTTPGateway == true when signed in without direct PG override")
	}

	// 4. Signed-in viewer preserves VProAccountRole="viewer" and ActiveRoleMode="contributor".
	tp.mu.Lock()
	tp.role = "viewer"
	tp.mu.Unlock()
	st, err = mgr.GetConfigStatus()
	if err != nil {
		t.Fatalf("GetConfigStatus viewer: %v", err)
	}
	if st.TransportMode != TransportModeVProAccount || st.VProAccountRole != "viewer" || st.ActiveRoleMode != RoleModeContributor {
		t.Fatalf("unexpected viewer status: %+v", st)
	}

	// 5. Explicit Direct PG Session Credential Override switches back to direct_pg while preserving signed-in server info.
	st, err = mgr.ConfigureSession(SessionConfigRequest{
		RoleMode: RoleModeContributor,
		Host:     "127.0.0.1",
		User:     "pg_contrib",
		Password: "secret",
	})
	if err != nil {
		t.Fatalf("ConfigureSession override: %v", err)
	}
	if st.TransportMode != TransportModeDirectPG || !st.SessionOverride || st.ConfigSource != "session" {
		t.Fatalf("expected direct_pg when session override is active, got %+v", st)
	}
	if _, ok := mgr.activeHTTPGateway(); ok {
		t.Fatalf("expected activeHTTPGateway == false while Direct PG session override is active")
	}

	// 6. Clearing Session Override immediately restores VPro Account HTTPS mode.
	st, err = mgr.ConfigureSession(SessionConfigRequest{ClearOverrides: true})
	if err != nil {
		t.Fatalf("ConfigureSession clear: %v", err)
	}
	if st.TransportMode != TransportModeVProAccount || st.SessionOverride || st.ConfigSource != TransportModeVProAccount {
		t.Fatalf("expected vpro_account restored after clearing override, got %+v", st)
	}
	if _, ok := mgr.activeHTTPGateway(); !ok {
		t.Fatalf("expected activeHTTPGateway == true after clearing override")
	}
}

func TestHTTPGatewayEnforcesHTTPSForRemoteHosts(t *testing.T) {
	tp := &stubCloudTokenProvider{
		baseURL:  "http://vpro.devl.boostao.ca",
		signedIn: true,
		role:     "viewer",
		token:    "eyJhbGciOiJFZERTQSJ9.eyJzdWIiOiJ1MSJ9.sig1234567890",
	}
	mgr := NewManager(t.TempDir(), func(string) (string, bool) { return "", false })
	defer mgr.Close()
	mgr.SetTokenProvider(tp)

	_, err := mgr.TestCloudConnection(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTPS is required") {
		t.Fatalf("expected remote plaintext HTTP rejection, got: %v", err)
	}
}

func TestHTTPGateway401SingleFlightRetryAndErrorRedaction(t *testing.T) {
	var hits atomic.Int32
	secretJWT := "eyJhbGciOiJFZERTQSJ9.eyJzdWIiOiJ1MSJ9.supersecretjwtvalue"
	freshJWT := "eyJhbGciOiJFZERTQSJ9.eyJzdWIiOiJ1MSJ9.freshsecretjwtvalue"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		authz := r.Header.Get("Authorization")
		if r.URL.Path == "/api/cloud/v1/status" {
			if n == 1 {
				if authz != "Bearer "+secretJWT {
					t.Errorf("attempt 1 Authorization = %q", authz)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"Invalid or expired access token.","code":"unauthorized"}`))
				return
			}
			if authz != "Bearer "+freshJWT {
				t.Errorf("attempt 2 Authorization = %q, want refreshed token", authz)
			}
			_ = json.NewEncoder(w).Encode(CloudConnectionReport{
				Connected:      true,
				ActiveRoleMode: RoleModeCustodian,
				ConfigSource:   TransportModeVProAccount,
				Database:       "becmaster",
				SSLMode:        "https",
			})
			return
		}
		if r.URL.Path == "/api/cloud/v1/snapshots" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"Forbidden for Bearer ` + freshJWT + `","code":"account_disabled"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	tp := &stubCloudTokenProvider{
		baseURL:      srv.URL,
		signedIn:     true,
		role:         RoleModeCustodian,
		token:        secretJWT,
		refreshedTok: freshJWT,
	}
	mgr := NewManager(t.TempDir(), func(string) (string, bool) { return "", false })
	defer mgr.Close()
	mgr.SetTokenProvider(tp)
	mgr.SetHTTPClient(srv.Client())

	rep, err := mgr.TestCloudConnection(context.Background())
	if err != nil {
		t.Fatalf("TestCloudConnection after 401 retry failed: %v", err)
	}
	if !rep.Connected || rep.ActiveRoleMode != RoleModeCustodian {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if tp.refreshCalls.Load() != 1 || hits.Load() != 2 {
		t.Fatalf("expected 1 forced refresh and 2 HTTP hits, got refresh=%d hits=%d", tp.refreshCalls.Load(), hits.Load())
	}

	// Structured 403 error must redact bearer tokens/JWTs.
	_, err = mgr.ListBECMasterSnapshots(context.Background())
	if err == nil {
		t.Fatalf("expected 403 error")
	}
	var gwErr *GatewayHTTPError
	if !errors.As(err, &gwErr) || gwErr.StatusCode != http.StatusForbidden || gwErr.Code != "account_disabled" {
		t.Fatalf("expected GatewayHTTPError 403 account_disabled, got %T %v", err, err)
	}
	if strings.Contains(err.Error(), freshJWT) {
		t.Fatalf("error leaked bearer token: %v", err)
	}
}

func TestHTTPGatewayAllEndpointsRoundTrip(t *testing.T) {
	ctx := context.Background()
	svc, state, samplePath := cleanComplianceProjectFixture(t)

	// Create a non-"Sample" project so SubmitProjectToStaging passes the built-in Sample guard.
	customProjPath := filepath.Join(filepath.Dir(samplePath), "FieldTrip.db")
	rawSample, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatalf("read sample db: %v", err)
	}
	if err := os.WriteFile(customProjPath, rawSample, 0o600); err != nil {
		t.Fatalf("write FieldTrip.db: %v", err)
	}
	dbRename, err := sqlutil.OpenStagedSQLite(customProjPath)
	if err != nil {
		t.Fatalf("open FieldTrip.db: %v", err)
	}
	for _, suffix := range []string{"Env", "Admin", "Veg", "Humus", "Mineral", "Other", "Audit", "Metadata"} {
		if _, err := dbRename.Exec(`ALTER TABLE "Sample_` + suffix + `" RENAME TO "FieldTrip_` + suffix + `"`); err != nil {
			_ = dbRename.Close()
			t.Fatalf("rename %s: %v", suffix, err)
		}
	}
	if _, err := dbRename.Exec(`UPDATE "_table_metadata" SET "table_name" = replace("table_name", 'Sample_', 'FieldTrip_')`); err != nil {
		_ = dbRename.Close()
		t.Fatalf("update _table_metadata: %v", err)
	}
	if err := dbRename.Close(); err != nil {
		t.Fatalf("close FieldTrip.db: %v", err)
	}
	if err := vprocore.InitializeSQLiteWAL(ctx, customProjPath); err != nil {
		t.Fatalf("init WAL FieldTrip.db: %v", err)
	}
	fieldState, err := svc.SwitchContext(state.ContextID, vprocore.ContextSelection{
		Project:     "FieldTrip",
		ProjectPath: customProjPath,
		SU:          "None",
		Hierarchy:   "None",
	})
	if err != nil {
		t.Fatalf("switch to FieldTrip: %v", err)
	}

	// Build valid subset SQLite payloads for /subset/pull and /snapshots export.
	subsetBytes, subsetSHA := buildValidSubsetSQLiteBytes(t, svc, fieldState.ContextID, "CoastSubset")
	subsetGZ := gzipBytes(t, subsetBytes)
	snapSubsetBytes, snapSubsetSHA := buildValidSubsetSQLiteBytes(t, svc, fieldState.ContextID, "SnapExport")
	snapSubsetGZ := gzipBytes(t, snapSubsetBytes)

	// Prepare updated VLists.db bytes for /standards/current/vlists.db.gz (copy existing VLists.db).
	vlistsPath := svc.Projects.SupportPaths["VLists"]
	vlistsOrig, err := os.ReadFile(vlistsPath)
	if err != nil {
		t.Fatalf("read VLists.db: %v", err)
	}
	vlistsOrigSum := sha256.Sum256(vlistsOrig)
	vlistsOrigSHA := hex.EncodeToString(vlistsOrigSum[:])
	vlistsGZ := gzipBytes(t, vlistsOrig)

	subID := uuid.NewString()
	var standardsReturn304 atomic.Bool
	standardsReturn304.Store(true)
	var tamperSubsetSHA atomic.Bool

	var seenPaths []string
	var seenMu sync.Mutex
	recordPath := func(method, path string) {
		seenMu.Lock()
		seenPaths = append(seenPaths, method+" "+path)
		seenMu.Unlock()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/cloud/v1/status", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		_ = json.NewEncoder(w).Encode(CloudConnectionReport{
			Connected:           true,
			ActiveRoleMode:      RoleModeCustodian,
			ConfigSource:        TransportModeVProAccount,
			Database:            "becmaster",
			SSLMode:             "https",
			SchemasBootstrapped: true,
			CanReadMaster:       true,
			CanSubmitStaging:    true,
			CanMergeMaster:      true,
			BECMasterPlotCount:  71567,
		})
	})
	mux.HandleFunc("/api/cloud/v1/standards/current", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		if standardsReturn304.Load() && strings.Contains(r.Header.Get("If-None-Match"), vlistsOrigSHA) {
			w.Header().Set("X-VPro-Release-Id", "REL-2026-01")
			w.Header().Set("X-VPro-BEC-Version", "BECdb_v13")
			w.Header().Set("X-VPro-Taxonomy-Version", "BCPlantTaxa_v19")
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_ = json.NewEncoder(w).Encode(gatewayStandardsCurrentResponse{
			ReleaseID:       "REL-2026-02",
			BECVersion:      "BECdb_v13_2026",
			TaxonomyVersion: "BCPlantTaxa_v19_2025",
			VListsSHA256:    "different-sha-forces-download",
			PublishedAt:     "2026-12-04T12:00:00Z",
		})
	})
	mux.HandleFunc("/api/cloud/v1/standards/current/vlists.db.gz", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("X-VPro-SHA256", vlistsOrigSHA)
		w.Header().Set("X-VPro-Release-Id", "REL-2026-02")
		w.Header().Set("X-VPro-BEC-Version", "BECdb_v13_2026")
		w.Header().Set("X-VPro-Taxonomy-Version", "BCPlantTaxa_v19_2025")
		_, _ = w.Write(vlistsGZ)
	})
	mux.HandleFunc("/api/cloud/v1/standards/releases", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if r.FormValue("meta") == "" {
			http.Error(w, "missing meta", http.StatusBadRequest)
			return
		}
		for _, field := range []string{"vlists", "becdb", "vmetadata"} {
			f, _, fErr := r.FormFile(field)
			if fErr != nil {
				http.Error(w, "missing "+field, http.StatusBadRequest)
				return
			}
			_, _ = io.Copy(io.Discard, f)
			_ = f.Close()
		}
		_ = json.NewEncoder(w).Encode(PublishStandardsResult{
			ReleaseID:       "REL-PUB-1",
			BECVersion:      "13",
			TaxonomyVersion: "19",
			TableCounts:     map[string]int{"usys_all_specs": 16728},
		})
	})
	mux.HandleFunc("/api/cloud/v1/subset/preview", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		var f SubsetFilter
		if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(SubsetPreview{
			MatchingPlots:     12,
			MatchingVeg:       240,
			SensitivePlots:    2,
			CoordinatesMasked: true,
			SamplePlots:       []string{"00337"},
			ZoneBreakdown:     map[string]int{"CWH": 12},
		})
	})
	mux.HandleFunc("/api/cloud/v1/subset/pull", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		var body struct {
			TargetProject string `json:"targetProject"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		payload := subsetGZ
		sha := subsetSHA
		if body.TargetProject == "SnapExport" {
			payload = snapSubsetGZ
			sha = snapSubsetSHA
		}
		if tamperSubsetSHA.Load() {
			sha = strings.Repeat("0", 64)
		}
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("X-VPro-Target-Project", body.TargetProject)
		w.Header().Set("X-VPro-SHA256", sha)
		w.Header().Set("X-VPro-Plot-Count", "1")
		w.Header().Set("X-VPro-Veg-Count", "0")
		w.Header().Set("X-VPro-Metadata-Count", "1")
		w.Header().Set("X-VPro-Masked-Sensitive-Plots", "1")
		w.Header().Set("X-VPro-Download-Log-Id", "42")
		_, _ = w.Write(payload)
	})
	mux.HandleFunc("/api/cloud/v1/staging/submissions", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"submissions": []StagingSubmissionSummary{{
					SubmissionID: subID,
					ProjectName:  "FieldTrip",
					Status:       "pending",
					PlotCount:    1,
				}},
			})
			return
		}
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var meta map[string]any
		if err := json.Unmarshal([]byte(r.FormValue("meta")), &meta); err != nil {
			http.Error(w, "bad meta", http.StatusBadRequest)
			return
		}
		if meta["projectName"] != "FieldTrip" {
			http.Error(w, "unexpected projectName", http.StatusBadRequest)
			return
		}
		f, _, fErr := r.FormFile("database")
		if fErr != nil {
			http.Error(w, "missing database", http.StatusBadRequest)
			return
		}
		gr, gErr := gzip.NewReader(f)
		if gErr != nil {
			_ = f.Close()
			http.Error(w, "bad gzip", http.StatusBadRequest)
			return
		}
		nBytes, _ := io.Copy(io.Discard, gr)
		_ = gr.Close()
		_ = f.Close()
		if nBytes == 0 {
			http.Error(w, "empty database", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(SubmitStagingResult{
			SubmissionID:     subID,
			ProjectName:      "FieldTrip",
			Status:           "pending",
			PlotCount:        1,
			CompliancePassed: true,
		})
	})
	mux.HandleFunc("/api/cloud/v1/staging/submissions/"+subID, func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		_ = json.NewEncoder(w).Encode(StagingSubmissionDetail{
			Summary: StagingSubmissionSummary{SubmissionID: subID, ProjectName: "FieldTrip", Status: "pending"},
		})
	})
	mux.HandleFunc("/api/cloud/v1/staging/submissions/"+subID+"/merge-preview", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			if err := r.ParseMultipartForm(32 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f, _, fErr := r.FormFile("baseDatabase")
			if fErr != nil {
				http.Error(w, "missing baseDatabase", http.StatusBadRequest)
				return
			}
			_, _ = io.Copy(io.Discard, f)
			_ = f.Close()
		}
		_ = json.NewEncoder(w).Encode(StagingMergePreview{
			SubmissionID:  subID,
			SourceProject: "FieldTrip",
			TargetProject: "BECMaster",
			PreviewDigest: "digest-abc",
			AddedCount:    1,
		})
	})
	mux.HandleFunc("/api/cloud/v1/staging/submissions/"+subID+"/merge", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			if err := r.ParseMultipartForm(32 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f, _, fErr := r.FormFile("baseDatabase")
			if fErr != nil {
				http.Error(w, "missing baseDatabase", http.StatusBadRequest)
				return
			}
			_, _ = io.Copy(io.Discard, f)
			_ = f.Close()
		}
		_ = json.NewEncoder(w).Encode(StagingMergeResult{
			MergeTxID:    uuid.NewString(),
			SubmissionID: subID,
			AddedPlots:   1,
		})
	})
	mux.HandleFunc("/api/cloud/v1/staging/submissions/"+subID+"/reject", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		_ = json.NewEncoder(w).Encode(StagingSubmissionSummary{
			SubmissionID:  subID,
			Status:        "rejected",
			ReviewerNotes: "needs check",
		})
	})
	mux.HandleFunc("/api/cloud/v1/snapshots", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"snapshots": []SnapshotRecord{{SnapshotTag: "BECMaster_2026_Q4", PlotCount: 71567}},
			})
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(SnapshotRecord{
			SnapshotTag: "BECMaster_2026_Q4",
			PlotCount:   71567,
			VegCount:    1651726,
		})
	})
	mux.HandleFunc("/api/cloud/v1/admin/download-log", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"entries": []DownloadLogEntry{{ID: 42, Actor: "kiri@example.ca", RoleTier: "custodian", PlotCount: 1}},
		})
	})
	mux.HandleFunc("/api/cloud/v1/audit/verify", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		_ = json.NewEncoder(w).Encode(AuditChainVerification{
			VerifiedRows: 597271,
			TotalRows:    597271,
			Valid:        true,
			TailHash:     "deadbeef",
		})
	})
	mux.HandleFunc("/api/cloud/v1/admin/bootstrap", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		_ = json.NewEncoder(w).Encode(SchemaBootstrapResult{
			SchemaVersion:   1,
			SchemasVerified: []string{"becmaster", "staging", "standards"},
		})
	})
	mux.HandleFunc("/api/cloud/v1/admin/seed-baseline", func(w http.ResponseWriter, r *http.Request) {
		recordPath(r.Method, r.URL.Path)
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f, _, fErr := r.FormFile("database")
		if fErr != nil {
			http.Error(w, "missing database", http.StatusBadRequest)
			return
		}
		_, _ = io.Copy(io.Discard, f)
		_ = f.Close()
		_ = json.NewEncoder(w).Encode(SeedBaselineResult{
			SourceProject: "FieldTrip",
			SnapshotTag:   "BECMaster_v13_Baseline",
			PlotCount:     1,
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	tp := &stubCloudTokenProvider{
		baseURL:  srv.URL,
		signedIn: true,
		role:     RoleModeCustodian,
		token:    "tok-custodian",
	}
	mgr := NewManager(t.TempDir(), func(string) (string, bool) { return "", false })
	defer mgr.Close()
	mgr.SetTokenProvider(tp)
	mgr.SetHTTPClient(srv.Client())

	// 1. TestCloudConnection
	connRep, err := mgr.TestCloudConnection(ctx)
	if err != nil || !connRep.Connected || connRep.BECMasterPlotCount != 71567 {
		t.Fatalf("TestCloudConnection: rep=%+v err=%v", connRep, err)
	}

	// 2. PullCloudStandards (304 already current, then full download + reload)
	std304, err := mgr.PullCloudStandards(ctx, svc, fieldState.ContextID)
	if err != nil || !std304.AlreadyCurrent || std304.Updated {
		t.Fatalf("PullCloudStandards 304: %+v err=%v", std304, err)
	}
	standardsReturn304.Store(false)
	stdUpdated, err := mgr.PullCloudStandards(ctx, svc, fieldState.ContextID)
	if err != nil || !stdUpdated.Updated || stdUpdated.State == nil {
		t.Fatalf("PullCloudStandards download: %+v err=%v", stdUpdated, err)
	}
	activeCtxID := stdUpdated.State.ContextID

	// 3. PublishStandardsToCloud
	pubRes, err := mgr.PublishStandardsToCloud(ctx, svc, activeCtxID, PublishStandardsRequest{ReleaseID: "REL-PUB-1"})
	if err != nil || pubRes.ReleaseID != "REL-PUB-1" {
		t.Fatalf("PublishStandardsToCloud: %+v err=%v", pubRes, err)
	}

	// 4. PreviewBECMasterSubset
	subPrev, err := mgr.PreviewBECMasterSubset(ctx, SubsetFilter{Zones: []string{"CWH"}})
	if err != nil || subPrev.MatchingPlots != 12 || !subPrev.CoordinatesMasked {
		t.Fatalf("PreviewBECMasterSubset: %+v err=%v", subPrev, err)
	}

	// 5. PullBECMasterSubset (tamper SHA rejection, then clean pull + activation)
	tamperSubsetSHA.Store(true)
	if _, err := mgr.PullBECMasterSubset(ctx, svc, activeCtxID, PullSubsetRequest{
		Filter:          SubsetFilter{Zones: []string{"CWH"}},
		TargetProject:   "CoastSubset",
		DestinationPath: filepath.Join(t.TempDir(), "CoastSubsetBad.db"),
	}); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch rejection, got: %v", err)
	}
	tamperSubsetSHA.Store(false)

	pullDest := filepath.Join(t.TempDir(), "CoastSubset.db")
	pullRes, err := mgr.PullBECMasterSubset(ctx, svc, activeCtxID, PullSubsetRequest{
		Filter:            SubsetFilter{Zones: []string{"CWH"}},
		TargetProject:     "CoastSubset",
		DestinationPath:   pullDest,
		ActivateOnSuccess: false,
	})
	if err != nil || pullRes.PlotCount != 1 || pullRes.DownloadLogID != 42 || pullRes.MaskedSensitivePlots != 1 {
		t.Fatalf("PullBECMasterSubset: %+v err=%v", pullRes, err)
	}
	if _, statErr := os.Stat(pullDest); statErr != nil {
		t.Fatalf("expected downloaded SQLite file at %s: %v", pullDest, statErr)
	}

	// 6. SubmitProjectToStaging (compliance failure blocks upload, passing compliance uploads multipart .db.gz)
	failValidator := func(context.Context, *vprocore.ContextService, string, bool) (ComplianceGateResult, error) {
		return ComplianceGateResult{Passed: false, BlockingCount: 2}, nil
	}
	if _, err := mgr.SubmitProjectToStaging(ctx, svc, activeCtxID, SubmitStagingRequest{}, failValidator); err == nil {
		t.Fatalf("expected compliance failure to block staging upload")
	}
	passValidator := func(context.Context, *vprocore.ContextService, string, bool) (ComplianceGateResult, error) {
		return ComplianceGateResult{Passed: true, BlockingCount: 0, ReportJSON: json.RawMessage(`{"ok":true}`)}, nil
	}
	subRes, err := mgr.SubmitProjectToStaging(ctx, svc, activeCtxID, SubmitStagingRequest{
		SubmitterNotes: "Field crew batch 1",
	}, passValidator)
	if err != nil || subRes.SubmissionID != subID || !subRes.CompliancePassed {
		t.Fatalf("SubmitProjectToStaging: %+v err=%v", subRes, err)
	}

	// 7. ListStagingSubmissions & GetStagingSubmissionDetail
	subs, err := mgr.ListStagingSubmissions(ctx, ListSubmissionsFilter{Status: "pending", Limit: 25})
	if err != nil || len(subs) != 1 || subs[0].SubmissionID != subID {
		t.Fatalf("ListStagingSubmissions: %+v err=%v", subs, err)
	}
	detail, err := mgr.GetStagingSubmissionDetail(ctx, subID)
	if err != nil || detail.Summary.SubmissionID != subID {
		t.Fatalf("GetStagingSubmissionDetail: %+v err=%v", detail, err)
	}

	// 8. PreviewStagingToMasterMerge & ExecuteStagingToMasterMerge (JSON + multipart baseDatabase)
	mpJSON, err := mgr.PreviewStagingToMasterMerge(ctx, StagingMergePreviewRequest{SubmissionID: subID})
	if err != nil || mpJSON.PreviewDigest != "digest-abc" {
		t.Fatalf("PreviewStagingToMasterMerge JSON: %+v err=%v", mpJSON, err)
	}
	mpBase, err := mgr.PreviewStagingToMasterMerge(ctx, StagingMergePreviewRequest{
		SubmissionID: subID,
		BaseDBPath:   customProjPath,
	})
	if err != nil || mpBase.AddedCount != 1 {
		t.Fatalf("PreviewStagingToMasterMerge multipart: %+v err=%v", mpBase, err)
	}
	meRes, err := mgr.ExecuteStagingToMasterMerge(ctx, StagingMergeExecuteRequest{
		SubmissionID:          subID,
		ExpectedPreviewDigest: "digest-abc",
		BaseDBPath:            customProjPath,
	})
	if err != nil || meRes.AddedPlots != 1 {
		t.Fatalf("ExecuteStagingToMasterMerge: %+v err=%v", meRes, err)
	}

	// 9. RejectStagingSubmission
	rejRes, err := mgr.RejectStagingSubmission(ctx, RejectSubmissionRequest{
		SubmissionID:  subID,
		ReviewerNotes: "needs check",
	})
	if err != nil || rejRes.Status != "rejected" {
		t.Fatalf("RejectStagingSubmission: %+v err=%v", rejRes, err)
	}

	// 10. ListBECMasterSnapshots & CreateBECMasterSnapshot (metadata + local sqlite export via /subset/pull)
	snaps, err := mgr.ListBECMasterSnapshots(ctx)
	if err != nil || len(snaps) != 1 || snaps[0].SnapshotTag != "BECMaster_2026_Q4" {
		t.Fatalf("ListBECMasterSnapshots: %+v err=%v", snaps, err)
	}
	snapDest := filepath.Join(t.TempDir(), "Snap2026Q4.db")
	createdSnap, err := mgr.CreateBECMasterSnapshot(ctx, svc, activeCtxID, CreateSnapshotRequest{
		SnapshotTag:     "BECMaster_2026_Q4",
		ExportFormat:    "sqlite",
		DestinationPath: snapDest,
	}, nil)
	if err != nil || createdSnap.ExportedPath != snapDest || createdSnap.MaskedSensitivePlots != 1 {
		t.Fatalf("CreateBECMasterSnapshot: %+v err=%v", createdSnap, err)
	}

	// 11. ListBECMasterDownloadLog, VerifyBECMasterAuditChain, BootstrapSchemas, SeedBECMasterBaseline
	dlLog, err := mgr.ListBECMasterDownloadLog(ctx, 25)
	if err != nil || len(dlLog) != 1 || dlLog[0].ID != 42 {
		t.Fatalf("ListBECMasterDownloadLog: %+v err=%v", dlLog, err)
	}
	auditRes, err := mgr.VerifyBECMasterAuditChain(ctx, 0)
	if err != nil || !auditRes.Valid || auditRes.VerifiedRows != 597271 {
		t.Fatalf("VerifyBECMasterAuditChain: %+v err=%v", auditRes, err)
	}
	bootRes, err := mgr.BootstrapSchemas(ctx)
	if err != nil || bootRes.SchemaVersion != 1 {
		t.Fatalf("BootstrapSchemas: %+v err=%v", bootRes, err)
	}
	seedRes, err := mgr.SeedBECMasterBaseline(ctx, SeedBaselineRequest{
		SourceDBPath:    customProjPath,
		SourceProject:   "FieldTrip",
		ReplaceExisting: true,
	})
	if err != nil || seedRes.PlotCount != 1 {
		t.Fatalf("SeedBECMasterBaseline: %+v err=%v", seedRes, err)
	}

	// Ensure unused helper import check stays happy if needed
	_ = vprotest.ConfigFixture
	if len(seenPaths) < 16 {
		t.Fatalf("expected >= 16 gateway requests, saw %d: %v", len(seenPaths), seenPaths)
	}
}

func TestHTTPGatewayTransportCheckRedirectBlocksCrossOriginAndDowngrade(t *testing.T) {
	const secretJWT = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJyZWRpcmVjdCJ9.sig1234567890"
	var crossOriginReceivedAuth atomic.Bool
	otherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			crossOriginReceivedAuth.Store(true)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer otherSrv.Close()

	// 1. Cross-origin 307 redirect must be refused and must NOT forward Authorization header.
	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/cloud/v1/status":
			http.Redirect(w, r, otherSrv.URL+"/steal", http.StatusTemporaryRedirect)
		case "/api/cloud/v1/snapshots":
			// Same-origin redirect chain exceeding max 5 hops
			http.Redirect(w, r, "/api/cloud/v1/snapshots", http.StatusTemporaryRedirect)
		default:
			http.NotFound(w, r)
		}
	}))
	defer redirectSrv.Close()

	tp := &stubCloudTokenProvider{
		baseURL:  redirectSrv.URL,
		signedIn: true,
		role:     RoleModeCustodian,
		token:    secretJWT,
	}
	gw := NewHTTPGatewayTransport(redirectSrv.URL, tp, redirectSrv.Client())

	_, err := gw.TestCloudConnection(context.Background())
	if err == nil {
		t.Fatalf("expected cross-origin redirect to fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "cross-origin redirect") {
		t.Fatalf("expected cross-origin redirect error, got: %v", err)
	}
	if strings.Contains(err.Error(), secretJWT) {
		t.Fatalf("expected JWT to be redacted from redirect error, got: %v", err)
	}
	if crossOriginReceivedAuth.Load() {
		t.Fatalf("cross-origin server received Authorization header!")
	}

	// 2. Excess same-origin redirects (>5) must fail cleanly.
	_, err = gw.ListBECMasterSnapshots(context.Background())
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "too many redirects") {
		t.Fatalf("expected too many redirects error, got: %v", err)
	}

	// 3. HTTPS -> HTTP scheme downgrade redirect on same host must be refused.
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downgraded := strings.Replace(otherSrv.URL, "https://", "http://", 1)
		http.Redirect(w, r, downgraded+"/downgraded", http.StatusTemporaryRedirect)
	}))
	defer tlsSrv.Close()

	tlsGW := NewHTTPGatewayTransport(tlsSrv.URL, &stubCloudTokenProvider{
		baseURL:  tlsSrv.URL,
		signedIn: true,
		role:     RoleModeCustodian,
		token:    secretJWT,
	}, tlsSrv.Client())
	if _, err := tlsGW.TestCloudConnection(context.Background()); err == nil {
		t.Fatalf("expected https->http downgrade redirect to fail")
	}
	if crossOriginReceivedAuth.Load() {
		t.Fatalf("downgraded HTTP server received Authorization header!")
	}
}

func TestHTTPGatewayTransportCreateSnapshotValidatesLocalExportBeforeMutatingServer(t *testing.T) {
	ctx := context.Background()
	svc := &vprocore.ContextService{}

	var snapshotPostHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/cloud/v1/snapshots" {
			snapshotPostHits.Add(1)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(SnapshotRecord{SnapshotTag: "ShouldNotBurn"})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	gw := NewHTTPGatewayTransport(srv.URL, &stubCloudTokenProvider{
		baseURL:  srv.URL,
		signedIn: true,
		role:     RoleModeCustodian,
		token:    "tok-custodian",
	}, srv.Client())

	// 1. Existing sqlite target file must fail BEFORE POST /api/cloud/v1/snapshots.
	existingDest := filepath.Join(t.TempDir(), "already-exists.db")
	if err := os.WriteFile(existingDest, []byte("occupied"), 0o600); err != nil {
		t.Fatalf("write occupied file: %v", err)
	}
	if _, err := gw.CreateBECMasterSnapshot(ctx, svc, "ctx-1", CreateSnapshotRequest{
		SnapshotTag:     "BECMaster_2026_NoBurn1",
		ExportFormat:    "sqlite",
		DestinationPath: existingDest,
	}, nil); err == nil {
		t.Fatalf("expected existing sqlite destination to fail")
	}
	if hits := snapshotPostHits.Load(); hits != 0 {
		t.Fatalf("expected 0 POST /api/cloud/v1/snapshots calls on invalid sqlite destination, got %d", hits)
	}

	// 2. Nil bundleExporter for rds/gpkg must fail BEFORE POST /api/cloud/v1/snapshots.
	rdsDest := filepath.Join(t.TempDir(), "snap.rds")
	if _, err := gw.CreateBECMasterSnapshot(ctx, svc, "ctx-1", CreateSnapshotRequest{
		SnapshotTag:     "BECMaster_2026_NoBurn2",
		ExportFormat:    "rds",
		DestinationPath: rdsDest,
	}, nil); err == nil || !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("expected unwired rds exporter error, got: %v", err)
	}
	if hits := snapshotPostHits.Load(); hits != 0 {
		t.Fatalf("expected 0 POST /api/cloud/v1/snapshots calls when bundleExporter is nil, got %d", hits)
	}
}
