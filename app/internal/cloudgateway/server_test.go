package cloudgateway

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/authserver"
	"github.com/boostao/vpro/app/internal/cloudsync"
	"github.com/google/uuid"
)

func newTestSigner(t *testing.T) *authserver.TokenSigner {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	signer, err := authserver.NewTokenSigner(priv, false)
	if err != nil {
		t.Fatalf("NewTokenSigner: %v", err)
	}
	return signer
}

func mintToken(t *testing.T, signer *authserver.TokenSigner, u authserver.User, now time.Time) string {
	t.Helper()
	tok, _, _, err := signer.SignAccessToken(u, "machine-1", now)
	if err != nil {
		t.Fatalf("SignAccessToken: %v", err)
	}
	return tok
}

type fakeUserStore struct {
	mu      sync.RWMutex
	users   map[string]LiveUser
	pingErr error
	lookErr error
}

func (f *fakeUserStore) LookupUser(_ context.Context, userID string) (LiveUser, bool, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.lookErr != nil {
		return LiveUser{}, false, f.lookErr
	}
	u, ok := f.users[userID]
	return u, ok, nil
}

func (f *fakeUserStore) Ping(_ context.Context) error {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.pingErr
}

func (f *fakeUserStore) Close() {}

type mockBackend struct {
	mu                     sync.Mutex
	pingErr                error
	statusErr              error
	redactionErr           error
	mergeErr               error
	rejectErr              error
	lastActor              cloudsync.ServerActor
	lastPullReq            cloudsync.PullSubsetGatewayRequest
	lastEnvReq             cloudsync.QueryEnvRequest
	lastStagingPath        string
	lastStagingMeta        cloudsync.StagingIngestMeta
	lastStagingFileBytes   []byte
	lastMergePreviewReq    cloudsync.StagingMergePreviewRequest
	lastMergeExecuteReq    cloudsync.StagingMergeExecuteRequest
	lastPublishReq         cloudsync.PublishStandardsRequest
	lastSeedReq            cloudsync.SeedBaselineRequest
	lastCreateSnapReq      cloudsync.CreateSnapshotRequest
	lastDownloadLogLimit   int
	downloadVListsCalls    int
	standardsInfo          cloudsync.StandardsCurrentInfo
	standardsVListsGzipRaw []byte
	subsetSQLitePayload    []byte
}

func newMockBackend() *mockBackend {
	return &mockBackend{
		standardsInfo: cloudsync.StandardsCurrentInfo{
			ReleaseID:       "BECv13__Taxv19__abc123",
			BECVersion:      "BECdb v13",
			TaxonomyVersion: "BCPlantTaxonomy v19",
			VListsSHA256:    "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			BECDBSHA256:     "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			VMetaDataSHA256: "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
			PublishedAt:     "2026-12-04T12:00:00Z",
			VListsGzipBytes: 64,
		},
		standardsVListsGzipRaw: gzipBytes(fakeSQLitePayload("vlists")),
		subsetSQLitePayload:    fakeSQLitePayload("subset"),
	}
}

func fakeSQLitePayload(label string) []byte {
	buf := make([]byte, 0, 128)
	buf = append(buf, sqliteFileMagic...)
	buf = append(buf, []byte("mock-sqlite-payload-"+label)...)
	return buf
}

func gzipBytes(raw []byte) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	_, _ = gz.Write(raw)
	_ = gz.Close()
	return b.Bytes()
}

func (m *mockBackend) Ping(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pingErr
}

func (m *mockBackend) Status(_ context.Context, actor cloudsync.ServerActor) (cloudsync.CloudConnectionReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	if m.statusErr != nil {
		return cloudsync.CloudConnectionReport{}, m.statusErr
	}
	return cloudsync.CloudConnectionReport{
		Connected:        true,
		ConfigSource:     "vpro_account",
		ActiveRoleMode:   actor.NormalizedRole(),
		CanReadMaster:    true,
		CanSubmitStaging: actor.CanSubmitStaging(),
		CanMergeMaster:   actor.IsCustodian(),
	}, nil
}

func (m *mockBackend) GetCurrentStandards(_ context.Context) (cloudsync.StandardsCurrentInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.standardsInfo, nil
}

func (m *mockBackend) DownloadCurrentStandardsVListsGzip(_ context.Context) (cloudsync.StandardsGzipPayload, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.downloadVListsCalls++
	return cloudsync.StandardsGzipPayload{
		Info:      m.standardsInfo,
		GzipBytes: m.standardsVListsGzipRaw,
	}, nil
}

func (m *mockBackend) QueryStandardsTable(_ context.Context, table string) (cloudsync.TableQueryResult, error) {
	return cloudsync.TableQueryResult{
		Table:   table,
		Columns: []string{"Zone"},
		Types:   []string{"text"},
		Rows:    [][]any{{"CWH"}},
	}, nil
}

func (m *mockBackend) PublishStandards(_ context.Context, actor cloudsync.ServerActor, req cloudsync.PublishStandardsRequest) (cloudsync.PublishStandardsResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	m.lastPublishReq = req
	return cloudsync.PublishStandardsResult{
		ReleaseID:       "rel-1",
		BECVersion:      "BECv13",
		TaxonomyVersion: "Taxv19",
	}, nil
}

func (m *mockBackend) PreviewSubset(_ context.Context, actor cloudsync.ServerActor, _ cloudsync.SubsetFilter) (cloudsync.SubsetPreview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	return cloudsync.SubsetPreview{
		MatchingPlots:     2,
		MatchingVeg:       10,
		SensitivePlots:    1,
		CoordinatesMasked: !actor.IsCustodian(),
	}, nil
}

func (m *mockBackend) PullSubsetToFile(_ context.Context, actor cloudsync.ServerActor, req cloudsync.PullSubsetGatewayRequest, destSQLitePath string) (cloudsync.PullSubsetStreamMeta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	m.lastPullReq = req
	if m.redactionErr != nil {
		return cloudsync.PullSubsetStreamMeta{}, m.redactionErr
	}
	if err := os.WriteFile(destSQLitePath, m.subsetSQLitePayload, 0o600); err != nil {
		return cloudsync.PullSubsetStreamMeta{}, err
	}
	return cloudsync.PullSubsetStreamMeta{
		TargetProject:        req.TargetProject,
		SHA256:               "1111111111111111111111111111111111111111111111111111111111111111",
		PlotCount:            2,
		VegCount:             5,
		HumusCount:           3,
		MineralCount:         4,
		OtherCount:           1,
		MetadataCount:        1,
		MaskedSensitivePlots: 1,
		DownloadLogID:        42,
	}, nil
}

func (m *mockBackend) QueryEnv(_ context.Context, actor cloudsync.ServerActor, req cloudsync.QueryEnvRequest) (cloudsync.TableQueryResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	m.lastEnvReq = req
	if m.redactionErr != nil {
		return cloudsync.TableQueryResult{}, m.redactionErr
	}
	masked := 1
	coordsMasked := req.MaskSensitiveCoordinates
	return cloudsync.TableQueryResult{
		Table:                "env",
		Columns:              []string{"PlotNumber", "Latitude", "Longitude"},
		Types:                []string{"text", "float", "float"},
		Rows:                 [][]any{{"00337", 49.2, -123.1}},
		SensitivePlotsMasked: &masked,
		CoordinatesMasked:    &coordsMasked,
	}, nil
}

func (m *mockBackend) QueryVeg(_ context.Context, _ cloudsync.ServerActor, _ cloudsync.QueryVegRequest) (cloudsync.TableQueryResult, error) {
	return cloudsync.TableQueryResult{Table: "veg", Columns: []string{"PlotNumber", "Species"}, Types: []string{"text", "text"}, Rows: [][]any{{"00337", "TSUGHET"}}}, nil
}

func (m *mockBackend) QuerySoil(_ context.Context, _ cloudsync.ServerActor, _ cloudsync.QuerySoilRequest) (cloudsync.QuerySoilResult, error) {
	return cloudsync.QuerySoilResult{
		Humus:   &cloudsync.TableQueryResult{Table: "humus", Columns: []string{"PlotNumber"}, Types: []string{"text"}, Rows: [][]any{}},
		Mineral: &cloudsync.TableQueryResult{Table: "mineral", Columns: []string{"PlotNumber"}, Types: []string{"text"}, Rows: [][]any{}},
	}, nil
}

func (m *mockBackend) QueryAudit(_ context.Context, _ cloudsync.ServerActor, _ cloudsync.QueryAuditRequest) (cloudsync.TableQueryResult, error) {
	return cloudsync.TableQueryResult{Table: "audit", Columns: []string{"audit_seq"}, Types: []string{"integer"}, Rows: [][]any{}}, nil
}

func (m *mockBackend) IngestStagingSubmission(_ context.Context, actor cloudsync.ServerActor, meta cloudsync.StagingIngestMeta, sqlitePath string) (cloudsync.SubmitStagingResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	m.lastStagingMeta = meta
	m.lastStagingPath = sqlitePath
	raw, err := os.ReadFile(sqlitePath)
	if err != nil {
		return cloudsync.SubmitStagingResult{}, err
	}
	m.lastStagingFileBytes = raw
	return cloudsync.SubmitStagingResult{
		SubmissionID:     uuid.NewString(),
		ProjectName:      meta.ProjectName,
		SubmittedBy:      actor.ActorIdentity(),
		Status:           "pending",
		PlotCount:        1,
		VegRowCount:      2,
		CompliancePassed: meta.Compliance.Passed,
	}, nil
}

func (m *mockBackend) ListStagingSubmissions(_ context.Context, _ cloudsync.ServerActor, _ cloudsync.ListSubmissionsFilter) ([]cloudsync.StagingSubmissionSummary, error) {
	return []cloudsync.StagingSubmissionSummary{}, nil
}

func (m *mockBackend) GetStagingSubmissionDetail(_ context.Context, _ cloudsync.ServerActor, submissionID string) (cloudsync.StagingSubmissionDetail, error) {
	return cloudsync.StagingSubmissionDetail{
		Summary: cloudsync.StagingSubmissionSummary{SubmissionID: submissionID, Status: "pending"},
	}, nil
}

func (m *mockBackend) PreviewStagingMerge(_ context.Context, actor cloudsync.ServerActor, req cloudsync.StagingMergePreviewRequest) (cloudsync.StagingMergePreview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	m.lastMergePreviewReq = req
	return cloudsync.StagingMergePreview{
		SubmissionID:  req.SubmissionID,
		PreviewDigest: "digest-1",
	}, nil
}

func (m *mockBackend) ExecuteStagingMerge(_ context.Context, actor cloudsync.ServerActor, req cloudsync.StagingMergeExecuteRequest) (cloudsync.StagingMergeResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	m.lastMergeExecuteReq = req
	if m.mergeErr != nil {
		return cloudsync.StagingMergeResult{}, m.mergeErr
	}
	return cloudsync.StagingMergeResult{
		SubmissionID: req.SubmissionID,
		MergeTxID:    uuid.NewString(),
	}, nil
}

func (m *mockBackend) RejectStagingSubmission(_ context.Context, actor cloudsync.ServerActor, req cloudsync.RejectSubmissionRequest) (cloudsync.StagingSubmissionSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	if m.rejectErr != nil {
		return cloudsync.StagingSubmissionSummary{}, m.rejectErr
	}
	return cloudsync.StagingSubmissionSummary{
		SubmissionID:  req.SubmissionID,
		Status:        "rejected",
		ReviewerNotes: req.ReviewerNotes,
		ReviewedBy:    actor.AuditLabel(),
	}, nil
}

func (m *mockBackend) ListSnapshots(_ context.Context, _ int) ([]cloudsync.SnapshotRecord, error) {
	return []cloudsync.SnapshotRecord{}, nil
}

func (m *mockBackend) CreateSnapshot(_ context.Context, actor cloudsync.ServerActor, req cloudsync.CreateSnapshotRequest) (cloudsync.SnapshotRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	m.lastCreateSnapReq = req
	return cloudsync.SnapshotRecord{
		SnapshotTag: req.SnapshotTag,
		CreatedBy:   actor.AuditLabel(),
	}, nil
}

func (m *mockBackend) ListDownloadLog(_ context.Context, _ cloudsync.ServerActor, limit int) ([]cloudsync.DownloadLogEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastDownloadLogLimit = limit
	return []cloudsync.DownloadLogEntry{}, nil
}

func (m *mockBackend) VerifyAuditChain(_ context.Context, _ cloudsync.ServerActor, _ int) (cloudsync.AuditChainVerification, error) {
	return cloudsync.AuditChainVerification{Valid: true, VerifiedRows: 10, TotalRows: 10}, nil
}

func (m *mockBackend) BootstrapSchemas(_ context.Context, _ cloudsync.ServerActor) (cloudsync.SchemaBootstrapResult, error) {
	return cloudsync.SchemaBootstrapResult{SchemaVersion: 1}, nil
}

func (m *mockBackend) SeedBaseline(_ context.Context, actor cloudsync.ServerActor, req cloudsync.SeedBaselineRequest) (cloudsync.SeedBaselineResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastActor = actor
	m.lastSeedReq = req
	return cloudsync.SeedBaselineResult{PlotCount: 10}, nil
}

func setupTestGateway(t *testing.T) (*Server, *authserver.TokenSigner, *fakeUserStore, *mockBackend, time.Time) {
	t.Helper()
	signer := newTestSigner(t)
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)

	pubSrc, err := NewPublicKeySource(PublicKeySourceConfig{
		StaticPublicKeyRaw: signer.PublicKeyBase64(),
		Now:                func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewPublicKeySource: %v", err)
	}

	users := &fakeUserStore{
		users: map[string]LiveUser{
			"11111111-1111-1111-1111-111111111111": {
				ID: "11111111-1111-1111-1111-111111111111", Email: "viewer@gov.bc.ca", DisplayName: "Viewer", Role: "viewer",
			},
			"22222222-2222-2222-2222-222222222222": {
				ID: "22222222-2222-2222-2222-222222222222", Email: "contrib@gov.bc.ca", DisplayName: "Contrib", Role: "contributor",
			},
			"33333333-3333-3333-3333-333333333333": {
				ID: "33333333-3333-3333-3333-333333333333", Email: "cust@gov.bc.ca", DisplayName: "Custodian", Role: "custodian",
			},
			"44444444-4444-4444-4444-444444444444": {
				ID: "44444444-4444-4444-4444-444444444444", Email: "disabled@gov.bc.ca", DisplayName: "Disabled", Role: "custodian", Disabled: true,
			},
			"55555555-5555-5555-5555-555555555555": {
				ID: "55555555-5555-5555-5555-555555555555", Email: "reg@gov.bc.ca", DisplayName: "Regional Ecologist", Role: "regional_ecologist",
			},
		},
	}

	auth, err := NewAuthenticator(pubSrc, users, func() time.Time { return now }, "SuperSecretPGPass")
	if err != nil {
		t.Fatalf("NewAuthenticator: %v", err)
	}
	backend := newMockBackend()
	srv, err := NewServer(Config{
		Backend:       backend,
		Auth:          auth,
		TempDir:       t.TempDir(),
		RedactSecrets: []string{"SuperSecretPGPass"},
		Now:           func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv, signer, users, backend, now
}

func doReq(t *testing.T, srv http.Handler, method, path, bearer string, body io.Reader, contentType string, extraHeaders map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, body)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func makeMultipart(t *testing.T, fields map[string]string, files map[string][]byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("WriteField %s: %v", k, err)
		}
	}
	for k, raw := range files {
		fw, err := mw.CreateFormFile(k, k+".db")
		if err != nil {
			t.Fatalf("CreateFormFile %s: %v", k, err)
		}
		if _, err := fw.Write(raw); err != nil {
			t.Fatalf("Write %s: %v", k, err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return &buf, mw.FormDataContentType()
}

func TestParseEd25519PublicKey(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encodings := []string{
		base64.StdEncoding.EncodeToString(pub),
		base64.RawStdEncoding.EncodeToString(pub),
		base64.URLEncoding.EncodeToString(pub),
		base64.RawURLEncoding.EncodeToString(pub),
		hex.EncodeToString(pub),
	}
	for _, raw := range encodings {
		got, err := ParseEd25519PublicKey(raw)
		if err != nil || !bytes.Equal(got, pub) {
			t.Fatalf("ParseEd25519PublicKey(%q) failed: err=%v", raw, err)
		}
	}
	if _, err := ParseEd25519PublicKey("not-a-valid-key"); err == nil {
		t.Fatal("expected invalid public key to be rejected")
	}
}

func TestNewPublicKeySourceURLValidation(t *testing.T) {
	badURLs := []string{
		"://missing-scheme",
		"file:///etc/passwd",
		"ftp://vpro-web:8080/api/auth/public-key",
		"javascript:alert(1)",
		"http:///no-host",
		"https:///no-host",
		"vpro-web:8080/no-scheme",
	}
	for _, raw := range badURLs {
		if _, err := NewPublicKeySource(PublicKeySourceConfig{PublicKeyURL: raw}); err == nil {
			t.Fatalf("expected NewPublicKeySource to reject URL %q", raw)
		}
	}
	for _, good := range []string{"http://vpro-web:8080/api/auth/public-key", "https://vpro.devl.boostao.ca/api/auth/public-key"} {
		if _, err := NewPublicKeySource(PublicKeySourceConfig{PublicKeyURL: good}); err != nil {
			t.Fatalf("expected NewPublicKeySource to accept URL %q, got: %v", good, err)
		}
	}
}

func TestPublicKeySourceURLFetchAndKidRotation(t *testing.T) {
	signer1 := newTestSigner(t)
	signer2 := newTestSigner(t)
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)

	var mu sync.Mutex
	active := signer1
	fetches := 0
	keySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		s := active
		fetches++
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]string{
			"kid":       s.Kid(),
			"alg":       authserver.JWTAlgorithm,
			"publicKey": s.PublicKeyBase64(),
		})
	}))
	defer keySrv.Close()

	src, err := NewPublicKeySource(PublicKeySourceConfig{
		PublicKeyURL:    keySrv.URL,
		RefreshCooldown: 5 * time.Second,
		Now:             func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewPublicKeySource: %v", err)
	}

	user := authserver.User{ID: "11111111-1111-1111-1111-111111111111", Email: "u@gov.bc.ca", Role: "viewer"}
	tok1 := mintToken(t, signer1, user, now)
	if _, err := src.VerifyAccessToken(context.Background(), tok1, now); err != nil {
		t.Fatalf("verify tok1 via URL fetch failed: %v", err)
	}
	// Second verification uses cached key without re-fetching.
	if _, err := src.VerifyAccessToken(context.Background(), tok1, now); err != nil {
		t.Fatalf("verify tok1 cached failed: %v", err)
	}
	mu.Lock()
	if fetches != 1 {
		t.Fatalf("expected 1 key fetch before rotation, got %d", fetches)
	}
	active = signer2
	mu.Unlock()

	// Advance clock beyond cooldown and verify a token signed by rotated signer2.
	now = now.Add(10 * time.Second)
	tok2 := mintToken(t, signer2, user, now)
	if _, err := src.VerifyAccessToken(context.Background(), tok2, now); err != nil {
		t.Fatalf("verify rotated tok2 failed: %v", err)
	}
	mu.Lock()
	if fetches != 2 {
		t.Fatalf("expected 2 key fetches after kid rotation, got %d", fetches)
	}
	mu.Unlock()

	// Expired token must fail.
	if _, err := src.VerifyAccessToken(context.Background(), tok2, now.Add(48*time.Hour)); err == nil {
		t.Fatal("expected expired token to fail verification")
	}
}

func TestPGLiveUserStoreRemoteTLSGuard(t *testing.T) {
	ctx := context.Background()
	_, err := NewPGLiveUserStore(ctx, "postgres://auth_ro:TopSecretAuth99@auth.example.com:5432/vpro_auth?sslmode=disable", false)
	if err == nil {
		t.Fatal("expected remote sslmode=disable auth DSN to be rejected")
	}
	if strings.Contains(err.Error(), "TopSecretAuth99") {
		t.Fatalf("expected auth DSN password redacted, got: %v", err)
	}

	store, err := NewPGLiveUserStore(ctx, "postgres://auth_ro:pw@127.0.0.1:5432/vpro_auth?sslmode=disable", false)
	if err != nil {
		t.Fatalf("expected localhost auth DSN to succeed: %v", err)
	}
	defer store.Close()
	if store.pool.Config().MaxConns != authROPoolMaxConns {
		t.Fatalf("expected auth RO MaxConns=%d, got %d", authROPoolMaxConns, store.pool.Config().MaxConns)
	}
}

func TestLiveAuthUsersEnforcement(t *testing.T) {
	srv, signer, _, backend, now := setupTestGateway(t)

	// Missing Bearer -> 401 unauthorized.
	rec := doReq(t, srv, http.MethodGet, "/api/cloud/v1/status", "", nil, "", nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"unauthorized"`) {
		t.Fatalf("missing bearer: got %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
	}

	// Valid JWT for non-existent user -> 401 unauthorized.
	ghostTok := mintToken(t, signer, authserver.User{ID: "99999999-9999-9999-9999-999999999999", Email: "ghost@gov.bc.ca", Role: "custodian"}, now)
	rec = doReq(t, srv, http.MethodGet, "/api/cloud/v1/status", ghostTok, nil, "", nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"unauthorized"`) {
		t.Fatalf("deleted user: got %d %s", rec.Code, rec.Body.String())
	}

	// Disabled user -> 403 account_disabled.
	disTok := mintToken(t, signer, authserver.User{ID: "44444444-4444-4444-4444-444444444444", Email: "disabled@gov.bc.ca", Role: "custodian"}, now)
	rec = doReq(t, srv, http.MethodGet, "/api/cloud/v1/status", disTok, nil, "", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"account_disabled"`) {
		t.Fatalf("disabled user: got %d %s", rec.Code, rec.Body.String())
	}

	// Stale custodian JWT whose live auth.users role was demoted to viewer -> 403 forbidden on custodian route!
	demotedTok := mintToken(t, signer, authserver.User{ID: "11111111-1111-1111-1111-111111111111", Email: "viewer@gov.bc.ca", Role: "custodian"}, now)
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/admin/bootstrap", demotedTok, strings.NewReader("{}"), "application/json", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"forbidden"`) {
		t.Fatalf("demoted custodian JWT must be rejected on custodian endpoint: got %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, http.MethodGet, "/api/cloud/v1/status", demotedTok, nil, "", nil)
	if rec.Code != http.StatusOK || backend.lastActor.NormalizedRole() != cloudsync.RoleModeViewer {
		t.Fatalf("expected live role=viewer, got status=%d actor=%+v", rec.Code, backend.lastActor)
	}
}

func TestIdleModeHealthyAnd503OnCloudRoutes(t *testing.T) {
	srv, err := NewServer(Config{})
	if err != nil {
		t.Fatalf("NewServer idle failed: %v", err)
	}
	for _, p := range []string{"/healthz", "/readyz"} {
		rec := doReq(t, srv, http.MethodGet, p, "", nil, "", nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mode":"idle"`) {
			t.Fatalf("idle %s expected 200 idle, got %d %s", p, rec.Code, rec.Body.String())
		}
	}
	rec := doReq(t, srv, http.MethodGet, "/api/cloud/v1/status", "", nil, "", nil)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"service_unavailable"`) {
		t.Fatalf("idle /status expected 503 service_unavailable, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestReadyzPingsAuthAndBackendWithRedaction(t *testing.T) {
	srv, _, users, backend, _ := setupTestGateway(t)

	rec := doReq(t, srv, http.MethodGet, "/readyz", "", nil, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("readyz healthy expected 200, got %d %s", rec.Code, rec.Body.String())
	}

	users.pingErr = errors.New("dial failed with password=SuperSecretPGPass")
	rec = doReq(t, srv, http.MethodGet, "/readyz", "", nil, "", nil)
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "SuperSecretPGPass") {
		t.Fatalf("readyz auth fail expected redacted 503, got %d %s", rec.Code, rec.Body.String())
	}
	users.pingErr = nil

	backend.pingErr = errors.New("pg error SuperSecretPGPass")
	rec = doReq(t, srv, http.MethodGet, "/readyz", "", nil, "", nil)
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "SuperSecretPGPass") {
		t.Fatalf("readyz backend fail expected redacted 503, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRoleRBACMatrixAcrossEndpoints(t *testing.T) {
	srv, signer, _, backend, now := setupTestGateway(t)
	viewerTok := mintToken(t, signer, authserver.User{ID: "11111111-1111-1111-1111-111111111111", Email: "viewer@gov.bc.ca", Role: "viewer"}, now)
	contribTok := mintToken(t, signer, authserver.User{ID: "22222222-2222-2222-2222-222222222222", Email: "contrib@gov.bc.ca", Role: "contributor"}, now)
	custTok := mintToken(t, signer, authserver.User{ID: "33333333-3333-3333-3333-333333333333", Email: "cust@gov.bc.ca", Role: "custodian"}, now)

	subID := uuid.NewString()

	// Viewer can access all read/query routes.
	viewerOK := []struct {
		method, path, body string
	}{
		{http.MethodGet, "/api/cloud/v1/status", ""},
		{http.MethodGet, "/api/cloud/v1/standards/current", ""},
		{http.MethodGet, "/api/cloud/v1/standards/tables/usys_zone_list", ""},
		{http.MethodPost, "/api/cloud/v1/subset/preview", `{"zones":["CWH"]}`},
		{http.MethodPost, "/api/cloud/v1/query/veg", `{"filter":{"zones":["CWH"]}}`},
		{http.MethodPost, "/api/cloud/v1/query/soil", `{"filter":{"zones":["CWH"]}}`},
		{http.MethodPost, "/api/cloud/v1/query/audit", `{"limit":10}`},
		{http.MethodGet, "/api/cloud/v1/snapshots", ""},
	}
	for _, tc := range viewerOK {
		rec := doReq(t, srv, tc.method, tc.path, viewerTok, strings.NewReader(tc.body), "application/json", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("viewer %s %s: expected 200, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// Viewer is forbidden on contributor and custodian routes.
	viewerForbidden := []struct{ method, path, body string }{
		{http.MethodGet, "/api/cloud/v1/staging/submissions", ""},
		{http.MethodGet, "/api/cloud/v1/staging/submissions/" + subID, ""},
		{http.MethodPost, "/api/cloud/v1/staging/submissions/" + subID + "/reject", `{"reviewerNotes":"no"}`},
		{http.MethodPost, "/api/cloud/v1/staging/submissions/" + subID + "/merge-preview", `{}`},
		{http.MethodPost, "/api/cloud/v1/staging/submissions/" + subID + "/merge", `{"expectedPreviewDigest":"d"}`},
		{http.MethodPost, "/api/cloud/v1/snapshots", `{"snapshotTag":"2026-12-04"}`},
		{http.MethodGet, "/api/cloud/v1/admin/download-log", ""},
		{http.MethodPost, "/api/cloud/v1/audit/verify", `{}`},
		{http.MethodPost, "/api/cloud/v1/admin/bootstrap", `{}`},
	}
	for _, tc := range viewerForbidden {
		rec := doReq(t, srv, tc.method, tc.path, viewerTok, strings.NewReader(tc.body), "application/json", nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("viewer %s %s: expected 403, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// Contributor can list/inspect/reject own, but is forbidden on custodian routes.
	rec := doReq(t, srv, http.MethodGet, "/api/cloud/v1/staging/submissions?status=pending", contribTok, nil, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"submissions":[]`) {
		t.Fatalf("contributor list submissions: got %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions/"+subID+"/reject", contribTok, strings.NewReader(`{"reviewerNotes":"withdrawing my draft"}`), "application/json", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("contributor reject own: got %d %s", rec.Code, rec.Body.String())
	}
	// Backend returning ErrForbidden (contributor trying to reject another user's submission) -> 403 forbidden.
	backend.rejectErr = fmt.Errorf("%w: contributors may only reject their own submissions", cloudsync.ErrForbidden)
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions/"+subID+"/reject", contribTok, strings.NewReader(`{"reviewerNotes":"someone else"}`), "application/json", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("contributor reject other: expected 403, got %d %s", rec.Code, rec.Body.String())
	}
	backend.rejectErr = nil

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/cloud/v1/staging/submissions/" + subID + "/merge-preview", `{}`},
		{http.MethodPost, "/api/cloud/v1/staging/submissions/" + subID + "/merge", `{"expectedPreviewDigest":"d"}`},
		{http.MethodPost, "/api/cloud/v1/snapshots", `{"snapshotTag":"2026-12-04"}`},
		{http.MethodGet, "/api/cloud/v1/admin/download-log", ""},
		{http.MethodPost, "/api/cloud/v1/audit/verify", `{}`},
		{http.MethodPost, "/api/cloud/v1/admin/bootstrap", `{}`},
	} {
		rec := doReq(t, srv, tc.method, tc.path, contribTok, strings.NewReader(tc.body), "application/json", nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("contributor %s %s: expected 403, got %d %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// Custodian succeeds on custodian routes (and default download-log limit is 50).
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/snapshots", custTok, strings.NewReader(`{"snapshotTag":"2026-12-04","destinationPath":"/etc/evil"}`), "application/json", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("custodian create snapshot expected 201, got %d %s", rec.Code, rec.Body.String())
	}
	if backend.lastCreateSnapReq.DestinationPath != "" {
		t.Fatalf("expected server to strip client destinationPath, got %q", backend.lastCreateSnapReq.DestinationPath)
	}
	rec = doReq(t, srv, http.MethodGet, "/api/cloud/v1/admin/download-log", custTok, nil, "", nil)
	if rec.Code != http.StatusOK || backend.lastDownloadLogLimit != 50 {
		t.Fatalf("custodian download-log: code=%d limit=%d", rec.Code, backend.lastDownloadLogLimit)
	}
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/audit/verify", custTok, strings.NewReader(`{}`), "application/json", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("custodian audit/verify: got %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/admin/bootstrap", custTok, strings.NewReader(`{}`), "application/json", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("custodian bootstrap: got %d %s", rec.Code, rec.Body.String())
	}
}

func TestUnbypassableRedactionAndStreamingSubsetPull(t *testing.T) {
	srv, signer, _, backend, now := setupTestGateway(t)
	viewerTok := mintToken(t, signer, authserver.User{ID: "11111111-1111-1111-1111-111111111111", Email: "viewer@gov.bc.ca", Role: "viewer"}, now)
	custTok := mintToken(t, signer, authserver.User{ID: "33333333-3333-3333-3333-333333333333", Email: "cust@gov.bc.ca", Role: "custodian"}, now)

	// Viewer attempts maskSensitiveCoordinates=false -> gateway MUST force true on both /subset/pull and /query/env!
	pullBody := `{"filter":{"zones":["CWH"]},"targetProject":"FieldSubset","maskSensitiveCoordinates":false}`
	rec := doReq(t, srv, http.MethodPost, "/api/cloud/v1/subset/pull", viewerTok, strings.NewReader(pullBody), "application/json", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("subset/pull failed: %d %s", rec.Code, rec.Body.String())
	}
	if !backend.lastPullReq.MaskSensitiveCoordinates {
		t.Fatal("gateway failed to force MaskSensitiveCoordinates=true for viewer on /subset/pull")
	}
	// Verify all 10 required X-VPro-* headers and valid gzipped SQLite body.
	wantHeaders := map[string]string{
		"X-VPro-Target-Project":         "FieldSubset",
		"X-VPro-SHA256":                 "1111111111111111111111111111111111111111111111111111111111111111",
		"X-VPro-Plot-Count":             "2",
		"X-VPro-Veg-Count":              "5",
		"X-VPro-Humus-Count":            "3",
		"X-VPro-Mineral-Count":          "4",
		"X-VPro-Other-Count":            "1",
		"X-VPro-Metadata-Count":         "1",
		"X-VPro-Masked-Sensitive-Plots": "1",
		"X-VPro-Download-Log-Id":        "42",
	}
	for k, want := range wantHeaders {
		if got := rec.Header().Get(k); got != want {
			t.Fatalf("header %s = %q, want %q", k, got, want)
		}
	}
	gz, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("subset/pull response is not valid gzip: %v", err)
	}
	plain, err := io.ReadAll(gz)
	_ = gz.Close()
	if err != nil || !bytes.Equal(plain, backend.subsetSQLitePayload) {
		t.Fatalf("subset/pull decompressed bytes mismatch: err=%v", err)
	}

	// Viewer /query/env with maskSensitiveCoordinates=false -> forced true!
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/query/env", viewerTok, strings.NewReader(`{"filter":{"zones":["CWH"]},"maskSensitiveCoordinates":false}`), "application/json", nil)
	if rec.Code != http.StatusOK || !backend.lastEnvReq.MaskSensitiveCoordinates {
		t.Fatalf("viewer /query/env must force MaskSensitiveCoordinates=true: code=%d mask=%v", rec.Code, backend.lastEnvReq.MaskSensitiveCoordinates)
	}

	// Custodian /query/env with maskSensitiveCoordinates=false -> allowed false!
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/query/env", custTok, strings.NewReader(`{"filter":{"zones":["CWH"]},"maskSensitiveCoordinates":false}`), "application/json", nil)
	if rec.Code != http.StatusOK || backend.lastEnvReq.MaskSensitiveCoordinates {
		t.Fatalf("custodian /query/env should preserve mask=false: code=%d mask=%v", rec.Code, backend.lastEnvReq.MaskSensitiveCoordinates)
	}

	// Fail-closed redaction metadata missing -> 503 redaction_metadata_missing!
	backend.redactionErr = fmt.Errorf("%w: standards.usys_spp_attributes missing", cloudsync.ErrRedactionMetadataMissing)
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/query/env", viewerTok, strings.NewReader(`{"filter":{"zones":["CWH"]}}`), "application/json", nil)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"redaction_metadata_missing"`) {
		t.Fatalf("missing redaction metadata expected 503 redaction_metadata_missing, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestStandardsETagAndIfNoneMatch304(t *testing.T) {
	srv, signer, _, backend, now := setupTestGateway(t)
	viewerTok := mintToken(t, signer, authserver.User{ID: "11111111-1111-1111-1111-111111111111", Email: "viewer@gov.bc.ca", Role: "viewer"}, now)
	sha := backend.standardsInfo.VListsSHA256

	// Matching If-None-Match on /standards/current -> 304.
	rec := doReq(t, srv, http.MethodGet, "/api/cloud/v1/standards/current", viewerTok, nil, "", map[string]string{
		"If-None-Match": fmt.Sprintf("%q", sha),
	})
	if rec.Code != http.StatusNotModified {
		t.Fatalf("standards/current matching ETag expected 304, got %d", rec.Code)
	}

	// Matching If-None-Match on /standards/current/vlists.db.gz -> 304 WITHOUT downloading BYTEA!
	rec = doReq(t, srv, http.MethodGet, "/api/cloud/v1/standards/current/vlists.db.gz", viewerTok, nil, "", map[string]string{
		"If-None-Match": fmt.Sprintf("W/%q", sha),
	})
	if rec.Code != http.StatusNotModified || backend.downloadVListsCalls != 0 {
		t.Fatalf("vlists.db.gz matching ETag expected 304 with 0 download calls, got code=%d calls=%d", rec.Code, backend.downloadVListsCalls)
	}

	// Cache miss downloads gzip bytes with all required headers.
	rec = doReq(t, srv, http.MethodGet, "/api/cloud/v1/standards/current/vlists.db.gz", viewerTok, nil, "", nil)
	if rec.Code != http.StatusOK || backend.downloadVListsCalls != 1 {
		t.Fatalf("vlists.db.gz download failed: code=%d calls=%d", rec.Code, backend.downloadVListsCalls)
	}
	if rec.Header().Get("ETag") != fmt.Sprintf("%q", sha) ||
		rec.Header().Get("X-VPro-SHA256") != sha ||
		rec.Header().Get("X-VPro-Release-Id") != backend.standardsInfo.ReleaseID ||
		rec.Header().Get("X-VPro-BEC-Version") != backend.standardsInfo.BECVersion ||
		rec.Header().Get("X-VPro-Taxonomy-Version") != backend.standardsInfo.TaxonomyVersion {
		t.Fatalf("unexpected standards download headers: %+v", rec.Header())
	}
}

func TestMultipartStagingMergePublishAndSeedUploads(t *testing.T) {
	srv, signer, _, backend, now := setupTestGateway(t)
	contribTok := mintToken(t, signer, authserver.User{ID: "22222222-2222-2222-2222-222222222222", Email: "contrib@gov.bc.ca", Role: "contributor"}, now)
	custTok := mintToken(t, signer, authserver.User{ID: "33333333-3333-3333-3333-333333333333", Email: "cust@gov.bc.ca", Role: "custodian"}, now)

	// 1. Contributor staging submit with gzipped SQLite -> 201 Created, decompressed SQLite verified, temp file cleaned up.
	sqliteRaw := fakeSQLitePayload("staging-demo")
	metaJSON := `{"projectName":"Field2026","compliance":{"passed":true},"userSpeciesManifest":{"species":[]},"lumpRows":[],"suRows":[]}`
	body, ct := makeMultipart(t, map[string]string{"meta": metaJSON}, map[string][]byte{"database": gzipBytes(sqliteRaw)})
	rec := doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions", contribTok, body, ct, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("staging submit expected 201, got %d %s", rec.Code, rec.Body.String())
	}
	if !bytes.Equal(backend.lastStagingFileBytes, sqliteRaw) {
		t.Fatal("backend did not receive decompressed SQLite bytes")
	}
	if _, err := os.Stat(backend.lastStagingPath); !os.IsNotExist(err) {
		t.Fatalf("expected temp staging SQLite file %q to be deleted after request", backend.lastStagingPath)
	}

	// 2. Non-compliant contributor submit even with custodianOverride=true -> 422 compliance_failed.
	badMeta := `{"projectName":"Field2026","custodianOverride":true,"compliance":{"passed":false,"blockingCount":2},"userSpeciesManifest":{"species":[]},"lumpRows":[],"suRows":[]}`
	body, ct = makeMultipart(t, map[string]string{"meta": badMeta}, map[string][]byte{"database": sqliteRaw})
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions", contribTok, body, ct, nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"compliance_failed"`) {
		t.Fatalf("non-compliant contributor expected 422 compliance_failed, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Custodian with custodianOverride=true succeeds -> 201 Created.
	body, ct = makeMultipart(t, map[string]string{"meta": badMeta}, map[string][]byte{"database": sqliteRaw})
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions", custTok, body, ct, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("custodian override submit expected 201, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Non-SQLite file rejected with 400 bad_request.
	body, ct = makeMultipart(t, map[string]string{"meta": metaJSON}, map[string][]byte{"database": []byte("definitely not sqlite data here")})
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions", contribTok, body, ct, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid sqlite upload expected 400, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Merge preview JSON strips client-supplied baseDbPath; multipart baseDatabase provides temp file & cleans up.
	subID := uuid.NewString()
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions/"+subID+"/merge-preview", custTok, strings.NewReader(`{"baseDbPath":"/etc/passwd","baseProject":"Base"}`), "application/json", nil)
	if rec.Code != http.StatusOK || backend.lastMergePreviewReq.BaseDBPath != "" {
		t.Fatalf("merge-preview JSON must strip baseDbPath: code=%d baseDbPath=%q", rec.Code, backend.lastMergePreviewReq.BaseDBPath)
	}
	body, ct = makeMultipart(t, map[string]string{"meta": `{"baseProject":"Base"}`}, map[string][]byte{"baseDatabase": gzipBytes(sqliteRaw)})
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions/"+subID+"/merge-preview", custTok, body, ct, nil)
	if rec.Code != http.StatusOK || backend.lastMergePreviewReq.BaseDBPath == "" {
		t.Fatalf("merge-preview multipart failed: code=%d baseDbPath=%q", rec.Code, backend.lastMergePreviewReq.BaseDBPath)
	}
	if _, err := os.Stat(backend.lastMergePreviewReq.BaseDBPath); !os.IsNotExist(err) {
		t.Fatalf("expected merge base temp file %q cleaned up", backend.lastMergePreviewReq.BaseDBPath)
	}

	// 6. Merge execute returns 409 conflict on ErrConflict.
	backend.mergeErr = fmt.Errorf("%w: stale preview digest", cloudsync.ErrConflict)
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions/"+subID+"/merge", custTok, strings.NewReader(`{"expectedPreviewDigest":"old"}`), "application/json", nil)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"conflict"`) {
		t.Fatalf("stale merge expected 409 conflict, got %d %s", rec.Code, rec.Body.String())
	}
	backend.mergeErr = nil

	// 7. Standards release and seed-baseline multipart uploads succeed and clean up temp files.
	body, ct = makeMultipart(t, map[string]string{"meta": `{"releaseId":"rel-2","vlistsPath":"/etc/shadow"}`}, map[string][]byte{"vlists": gzipBytes(sqliteRaw)})
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/standards/releases", custTok, body, ct, nil)
	if rec.Code != http.StatusOK || backend.lastPublishReq.VListsPath == "/etc/shadow" {
		t.Fatalf("standards release failed: code=%d path=%q", rec.Code, backend.lastPublishReq.VListsPath)
	}
	if _, err := os.Stat(backend.lastPublishReq.VListsPath); !os.IsNotExist(err) {
		t.Fatalf("expected standards temp file %q cleaned up", backend.lastPublishReq.VListsPath)
	}

	body, ct = makeMultipart(t, map[string]string{"meta": `{"replaceExisting":true,"sourceDbPath":"/etc/shadow"}`}, map[string][]byte{"database": gzipBytes(sqliteRaw)})
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/admin/seed-baseline", custTok, body, ct, nil)
	if rec.Code != http.StatusOK || backend.lastSeedReq.SourceDBPath == "/etc/shadow" {
		t.Fatalf("seed-baseline failed: code=%d path=%q", rec.Code, backend.lastSeedReq.SourceDBPath)
	}
	if _, err := os.Stat(backend.lastSeedReq.SourceDBPath); !os.IsNotExist(err) {
		t.Fatalf("expected seed-baseline temp file %q cleaned up", backend.lastSeedReq.SourceDBPath)
	}
}

func TestPGLiveUserStoreRemoteTLSGuardChecksHostAddrAndFallbacks(t *testing.T) {
	ctx := context.Background()
	badDSNs := []string{
		"postgres://auth_ro:TopSecret@auth.example.com:5432/vpro_auth?sslmode=disable",
		"postgres://auth_ro:TopSecret@auth.example.com:5432/vpro_auth?sslmode=prefer",
		"postgres://auth_ro:TopSecret@auth.example.com:5432/vpro_auth?sslmode=allow",
		"postgres://auth_ro:TopSecret@127.0.0.1:5432,auth.example.com:5432/vpro_auth?sslmode=disable",
		"host=localhost hostaddr=203.0.113.10 port=5432 dbname=vpro_auth user=auth_ro password=TopSecret sslmode=disable",
		"host=localhost hostaddr=127.0.0.1,203.0.113.10 port=5432 dbname=vpro_auth user=auth_ro password=TopSecret sslmode=disable",
	}
	for _, dsn := range badDSNs {
		_, err := NewPGLiveUserStore(ctx, dsn, false)
		if err == nil {
			t.Fatalf("expected remote plaintext/fallback DSN %q to be rejected", dsn)
		}
		if strings.Contains(err.Error(), "TopSecret") {
			t.Fatalf("DSN password leaked in error: %v", err)
		}
	}

	// Remote sslmode=require must pass TLS policy validation (pgxpool is lazy unless pinged).
	goodStore, err := NewPGLiveUserStore(ctx, "postgres://auth_ro:pw@auth.example.com:5432/vpro_auth?sslmode=require", false)
	if err != nil {
		t.Fatalf("expected remote sslmode=require to pass TLS guard: %v", err)
	}
	goodStore.Close()
}

func TestPublicKeySourceRefreshDoesNotStallValidTokenVerification(t *testing.T) {
	signer := newTestSigner(t)
	var nowMu sync.Mutex
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}

	fetchStarted := make(chan struct{})
	releaseFetch := make(chan struct{})
	var fetchNum int
	var mu sync.Mutex
	keySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		fetchNum++
		n := fetchNum
		mu.Unlock()
		if n == 2 {
			close(fetchStarted)
			<-releaseFetch
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"kid":       signer.Kid(),
			"alg":       authserver.JWTAlgorithm,
			"publicKey": signer.PublicKeyBase64(),
		})
	}))
	defer keySrv.Close()

	src, err := NewPublicKeySource(PublicKeySourceConfig{
		PublicKeyURL:    keySrv.URL,
		RefreshCooldown: 5 * time.Second,
		Now:             getNow,
	})
	if err != nil {
		t.Fatal(err)
	}

	user := authserver.User{ID: "11111111-1111-1111-1111-111111111111", Email: "u@gov.bc.ca", Role: "viewer"}
	validTok := mintToken(t, signer, user, getNow())
	if _, err := src.VerifyAccessToken(context.Background(), validTok, getNow()); err != nil {
		t.Fatalf("initial verify failed: %v", err)
	}

	// Advance past cooldown and trigger a slow remote refresh with a forged bogus kid.
	nowMu.Lock()
	now = now.Add(10 * time.Second)
	nowMu.Unlock()

	bogusHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"EdDSA","typ":"JWT","kid":"bogus-attacker-kid"}`))
	bogusPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"11111111-1111-1111-1111-111111111111"}`))
	bogusSig := base64.RawURLEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	bogusTok := bogusHdr + "." + bogusPayload + "." + bogusSig

	doneBogus := make(chan struct{})
	go func() {
		defer close(doneBogus)
		_, _ = src.VerifyAccessToken(context.Background(), bogusTok, getNow())
	}()

	<-fetchStarted

	// While the slow refresh is in flight, valid cached token verification MUST NOT block!
	fastDone := make(chan error, 1)
	go func() {
		_, vErr := src.VerifyAccessToken(context.Background(), validTok, getNow())
		fastDone <- vErr
	}()

	select {
	case vErr := <-fastDone:
		if vErr != nil {
			t.Fatalf("valid token verification failed during concurrent refresh: %v", vErr)
		}
	case <-time.After(300 * time.Millisecond):
		close(releaseFetch)
		t.Fatal("valid token verification stalled while slow remote key refresh was in flight")
	}

	close(releaseFetch)
	<-doneBogus
}

func TestNonCustodianSubsetPullForcesDownloadLoggingAndRegionalEcologistRBAC(t *testing.T) {
	srv, signer, _, backend, now := setupTestGateway(t)
	viewerTok := mintToken(t, signer, authserver.User{ID: "11111111-1111-1111-1111-111111111111", Email: "viewer@gov.bc.ca", Role: "viewer"}, now)
	regTok := mintToken(t, signer, authserver.User{ID: "55555555-5555-5555-5555-555555555555", Email: "reg@gov.bc.ca", Role: "regional_ecologist"}, now)
	custTok := mintToken(t, signer, authserver.User{ID: "33333333-3333-3333-3333-333333333333", Email: "cust@gov.bc.ca", Role: "custodian"}, now)

	// Viewer requesting logDownload=false MUST be forced to true.
	pullBody := `{"filter":{"zones":["CWH"]},"targetProject":"FieldSub","maskSensitiveCoordinates":false,"logDownload":false}`
	rec := doReq(t, srv, http.MethodPost, "/api/cloud/v1/subset/pull", viewerTok, strings.NewReader(pullBody), "application/json", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer subset/pull failed: %d %s", rec.Code, rec.Body.String())
	}
	if backend.lastPullReq.LogDownload == nil || !*backend.lastPullReq.LogDownload {
		t.Fatalf("expected viewer logDownload forced true, got %v", backend.lastPullReq.LogDownload)
	}

	// regional_ecologist maps to contributor: allowed on contributor routes, forced mask+log on subset/pull, forbidden on custodian routes, stripped custodianOverride!
	rec = doReq(t, srv, http.MethodGet, "/api/cloud/v1/staging/submissions", regTok, nil, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("regional_ecologist must access contributor staging list: got %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/subset/pull", regTok, strings.NewReader(pullBody), "application/json", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("regional_ecologist subset/pull failed: %d %s", rec.Code, rec.Body.String())
	}
	if !backend.lastPullReq.MaskSensitiveCoordinates || backend.lastPullReq.LogDownload == nil || !*backend.lastPullReq.LogDownload {
		t.Fatalf("expected regional_ecologist mask=true and logDownload=true, got %+v", backend.lastPullReq)
	}
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/admin/bootstrap", regTok, strings.NewReader(`{}`), "application/json", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("regional_ecologist must be forbidden on custodian endpoint, got %d", rec.Code)
	}

	// Non-custodian submitting custodianOverride=true with compliance.passed=true must have custodianOverride stripped to false.
	sqliteRaw := fakeSQLitePayload("reg-submit")
	metaJSON := `{"projectName":"Field2026","custodianOverride":true,"compliance":{"passed":true},"userSpeciesManifest":{"species":[]},"lumpRows":[],"suRows":[]}`
	body, ct := makeMultipart(t, map[string]string{"meta": metaJSON}, map[string][]byte{"database": sqliteRaw})
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions", regTok, body, ct, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("regional_ecologist staging submit expected 201, got %d %s", rec.Code, rec.Body.String())
	}
	if backend.lastStagingMeta.CustodianOverride {
		t.Fatal("gateway must strip custodianOverride=true for non-custodians")
	}

	// Custodian requesting logDownload=false is permitted.
	rec = doReq(t, srv, http.MethodPost, "/api/cloud/v1/subset/pull", custTok, strings.NewReader(pullBody), "application/json", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("custodian subset/pull failed: %d %s", rec.Code, rec.Body.String())
	}
	if backend.lastPullReq.LogDownload == nil || *backend.lastPullReq.LogDownload {
		t.Fatalf("expected custodian logDownload=false preserved, got %v", backend.lastPullReq.LogDownload)
	}
}

func TestMultipartUploadSpillsIntoConfiguredTempDir(t *testing.T) {
	srv, signer, _, backend, now := setupTestGateway(t)
	contribTok := mintToken(t, signer, authserver.User{ID: "22222222-2222-2222-2222-222222222222", Email: "contrib@gov.bc.ca", Role: "contributor"}, now)

	// Point TMPDIR at a non-existent directory so os.TempDir() would fail if parseMultipartRequest tried to spill there.
	t.Setenv("TMPDIR", "/nonexistent-vpro-tmpdir-should-not-be-used")

	// Payload larger than multipartMemLimitBytes (4 MiB) to prove file parts spill directly into s.tempDir.
	largeSQLite := append(append([]byte(nil), sqliteFileMagic...), bytes.Repeat([]byte("X"), int(multipartMemLimitBytes)+128*1024)...)
	metaJSON := `{"projectName":"LargeField","compliance":{"passed":true},"userSpeciesManifest":{"species":[]},"lumpRows":[],"suRows":[]}`
	body, ct := makeMultipart(t, map[string]string{"meta": metaJSON}, map[string][]byte{"database": largeSQLite})
	rec := doReq(t, srv, http.MethodPost, "/api/cloud/v1/staging/submissions", contribTok, body, ct, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("large multipart upload into s.tempDir failed: %d %s", rec.Code, rec.Body.String())
	}
	if len(backend.lastStagingFileBytes) != len(largeSQLite) {
		t.Fatalf("expected %d bytes received, got %d", len(largeSQLite), len(backend.lastStagingFileBytes))
	}
	entries, err := os.ReadDir(srv.tempDir)
	if err != nil {
		t.Fatalf("readdir s.tempDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected zero lingering temp files in s.tempDir after upload, found %d", len(entries))
	}
}
