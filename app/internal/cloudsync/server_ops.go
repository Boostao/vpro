package cloudsync

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/resources"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// RoleModeViewer is the read-only authenticated VPro account role tier.
	RoleModeViewer = "viewer"

	maxServerContribConns   = 4
	maxServerCustodianConns = 2
	maxServerTotalConns     = 6
	maxServerDedicatedConns = 2

	// Hard server-side row caps for in-memory JSON analytical query endpoints.
	// Callers needing larger exports must use streaming SQLite /api/cloud/v1/subset/pull.
	maxJSONQueryEnvRows  = 10000
	maxJSONQueryVegRows  = 100000
	maxJSONQuerySoilRows = 50000
)

// Sentinel errors returned by ServerExecutor so HTTP handlers map status/codes deterministically.
var (
	ErrBadRequest               = errors.New("invalid request")
	ErrForbidden                = errors.New("forbidden")
	ErrNotFound                 = errors.New("not found")
	ErrConflict                 = errors.New("conflict")
	ErrComplianceFailed         = errors.New("compliance gate failed")
	ErrRedactionMetadataMissing = errors.New("redaction metadata missing")
	ErrCustodianNotConfigured   = errors.New("custodian PostgreSQL connection is not configured")
)

// ServerConfig configures the headless multi-user ServerExecutor PG pools.
type ServerConfig struct {
	ContribDSN          string
	CustodianDSN        string
	ContribMaxConns     int32 // clamped 1..4 (default 4)
	CustodianMaxConns   int32 // clamped 1..2 (default 2); contrib+custodian <= 6
	AllowInsecureDevTLS bool  // strictly dev-only opt-in; production MUST leave false
}

// ServerActor represents the live-verified caller identity from auth.users.
type ServerActor struct {
	UserID      string
	Email       string
	DisplayName string
	Role        string // "viewer" | "contributor" | "custodian"
}

// IsCustodian reports whether the verified live role is custodian.
func (a ServerActor) IsCustodian() bool {
	return strings.EqualFold(strings.TrimSpace(a.Role), RoleModeCustodian)
}

// CanSubmitStaging reports whether the verified live role can submit to staging.
func (a ServerActor) CanSubmitStaging() bool {
	r := a.NormalizedRole()
	return r == RoleModeContributor || r == RoleModeCustodian
}

// NormalizedRole returns the canonical lowercase role string ("viewer" | "contributor" | "custodian").
func (a ServerActor) NormalizedRole() string {
	switch strings.ToLower(strings.TrimSpace(a.Role)) {
	case RoleModeCustodian:
		return RoleModeCustodian
	case RoleModeContributor, "regional_ecologist":
		return RoleModeContributor
	default:
		return RoleModeViewer
	}
}

// ActorIdentity returns the canonical server-verified actor identifier for audit/provenance columns.
func (a ServerActor) ActorIdentity() string {
	email := strings.ToLower(strings.TrimSpace(a.Email))
	if email != "" {
		return email
	}
	if name := strings.TrimSpace(a.DisplayName); name != "" {
		return name
	}
	if id := strings.TrimSpace(a.UserID); id != "" {
		return id
	}
	return "vpro_user"
}

// AuditLabel returns a human-readable verified identity string for audit/download records.
func (a ServerActor) AuditLabel() string {
	email := strings.ToLower(strings.TrimSpace(a.Email))
	name := strings.TrimSpace(a.DisplayName)
	if name != "" && email != "" {
		return fmt.Sprintf("%s <%s>", name, email)
	}
	return a.ActorIdentity()
}

// StandardsCurrentInfo is the JSON response for GET /api/cloud/v1/standards/current.
type StandardsCurrentInfo struct {
	ReleaseID       string `json:"releaseId"`
	BECVersion      string `json:"becVersion"`
	TaxonomyVersion string `json:"taxonomyVersion"`
	VListsSHA256    string `json:"vlistsSha256"`
	BECDBSHA256     string `json:"becDbSha256"`
	VMetaDataSHA256 string `json:"vmetadataSha256"`
	PublishedAt     string `json:"publishedAt"`
	VListsGzipBytes int64  `json:"vlistsGzipBytes"`
}

// StandardsGzipPayload holds metadata and raw gzipped VLists.db bytes for download.
type StandardsGzipPayload struct {
	Info      StandardsCurrentInfo
	GzipBytes []byte
}

// TableQueryResult is the compact columnar/row JSON response for standards and analytical query endpoints.
type TableQueryResult struct {
	Table                string                  `json:"table,omitempty"`
	Columns              []string                `json:"columns"`
	Types                []string                `json:"types,omitempty"`
	Rows                 [][]any                 `json:"rows"`
	SensitivePlotsMasked *int                    `json:"sensitivePlotsMasked,omitempty"`
	CoordinatesMasked    *bool                   `json:"coordinatesMasked,omitempty"`
	ChainVerification    *AuditChainVerification `json:"chainVerification,omitempty"`
}

// PullSubsetGatewayRequest is the JSON body for POST /api/cloud/v1/subset/pull.
type PullSubsetGatewayRequest struct {
	Filter                   SubsetFilter `json:"filter"`
	TargetProject            string       `json:"targetProject"`
	MaskSensitiveCoordinates bool         `json:"maskSensitiveCoordinates,omitempty"`
	LogDownload              *bool        `json:"logDownload,omitempty"`
}

func (r *PullSubsetGatewayRequest) UnmarshalJSON(data []byte) error {
	type plain PullSubsetGatewayRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// PullSubsetStreamMeta captures response headers for streamed VP08 SQLite subset downloads.
type PullSubsetStreamMeta struct {
	TargetProject        string
	SHA256               string
	PlotCount            int
	VegCount             int
	HumusCount           int
	MineralCount         int
	OtherCount           int
	MetadataCount        int
	MaskedSensitivePlots int
	DownloadLogID        int64
}

// QueryEnvRequest is the JSON body for POST /api/cloud/v1/query/env.
type QueryEnvRequest struct {
	Filter                   SubsetFilter `json:"filter"`
	IncludeAdmin             *bool        `json:"includeAdmin,omitempty"`
	Columns                  []string     `json:"columns,omitempty"`
	MaskSensitiveCoordinates bool         `json:"maskSensitiveCoordinates,omitempty"`
}

func (r *QueryEnvRequest) UnmarshalJSON(data []byte) error {
	type plain QueryEnvRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// QueryVegRequest is the JSON body for POST /api/cloud/v1/query/veg.
type QueryVegRequest struct {
	Filter          SubsetFilter `json:"filter"`
	Layers          []string     `json:"layers,omitempty"`
	Species         []string     `json:"species,omitempty"`
	IncludeTaxonomy *bool        `json:"includeTaxonomy,omitempty"`
	ResolveSynonyms *bool        `json:"resolveSynonyms,omitempty"`
}

func (r *QueryVegRequest) UnmarshalJSON(data []byte) error {
	type plain QueryVegRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// QuerySoilRequest is the JSON body for POST /api/cloud/v1/query/soil.
type QuerySoilRequest struct {
	Filter      SubsetFilter `json:"filter"`
	HorizonType string       `json:"horizonType,omitempty"` // "both" | "humus" | "mineral"
}

func (r *QuerySoilRequest) UnmarshalJSON(data []byte) error {
	type plain QuerySoilRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// QuerySoilResult is the JSON response for POST /api/cloud/v1/query/soil.
type QuerySoilResult struct {
	Humus   *TableQueryResult `json:"humus,omitempty"`
	Mineral *TableQueryResult `json:"mineral,omitempty"`
}

// QueryAuditRequest is the JSON body for POST /api/cloud/v1/query/audit.
type QueryAuditRequest struct {
	Plots       []string `json:"plots,omitempty"`
	Zones       []string `json:"zones,omitempty"`
	SubZones    []string `json:"subzones,omitempty"`
	ProjectIDs  []string `json:"projectIds,omitempty"`
	MergeTxID   []string `json:"mergeTxId,omitempty"`
	Limit       int      `json:"limit,omitempty"`
	VerifyChain bool     `json:"verifyChain,omitempty"`
}

func (r *QueryAuditRequest) UnmarshalJSON(data []byte) error {
	type plain QueryAuditRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// StagingIngestMeta is the JSON metadata part for multipart POST /api/cloud/v1/staging/submissions.
type StagingIngestMeta struct {
	ProjectName         string                   `json:"projectName"`
	ProjectID           string                   `json:"projectId,omitempty"`
	SubmittedBy         string                   `json:"submittedBy,omitempty"`
	SubmitterNotes      string                   `json:"submitterNotes,omitempty"`
	BaseSnapshotTag     string                   `json:"baseSnapshotTag,omitempty"`
	CustodianOverride   bool                     `json:"custodianOverride,omitempty"`
	UseActiveSU         bool                     `json:"useActiveSu,omitempty"`
	ScopedPlots         []string                 `json:"scopedPlots,omitempty"`
	Compliance          ComplianceGateResult     `json:"compliance"`
	UserSpeciesManifest CloudUserSpeciesManifest `json:"userSpeciesManifest"`
	LumpRows            []StagingLumpRow         `json:"lumpRows"`
	SURows              []StagingSURow           `json:"suRows"`
}

func (r *StagingIngestMeta) UnmarshalJSON(data []byte) error {
	type plain StagingIngestMeta
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// ServerExecutor provides stateless, concurrency-safe PostgreSQL operations for vpro-sync.
type ServerExecutor struct {
	contribPool      *pgxpool.Pool
	custodianPool    *pgxpool.Pool
	contribCfg       *pgx.ConnConfig
	custodianCfg     *pgx.ConnConfig
	contribDBName    string
	contribSSL       string
	redactCreds      *ResolvedCredentials
	secrets          []string
	dedicatedConnSem chan struct{}

	tplMu     sync.Mutex
	tplReview *vprocore.NewProjectTemplateReview
}

// NewServerExecutor initializes bounded PostgreSQL pools (contrib <= 4, custodian <= 2, total <= 6).
func NewServerExecutor(ctx context.Context, cfg ServerConfig) (*ServerExecutor, error) {
	contribDSN := strings.TrimSpace(cfg.ContribDSN)
	custodianDSN := strings.TrimSpace(cfg.CustodianDSN)
	if contribDSN == "" {
		return nil, fmt.Errorf("%w: VPRO_CLOUD_PG_CONTRIB_DSN is required", ErrBadRequest)
	}

	contribMax := cfg.ContribMaxConns
	if contribMax <= 0 {
		contribMax = maxServerContribConns
	}
	if contribMax > maxServerContribConns {
		contribMax = maxServerContribConns
	}
	custodianMax := cfg.CustodianMaxConns
	if custodianMax <= 0 {
		custodianMax = maxServerCustodianConns
	}
	if custodianMax > maxServerCustodianConns {
		custodianMax = maxServerCustodianConns
	}
	if custodianDSN != "" && contribMax+custodianMax > maxServerTotalConns {
		contribMax = maxServerTotalConns - custodianMax
		if contribMax < 1 {
			contribMax = 1
		}
	}

	secrets := []string{contribDSN}
	if custodianDSN != "" {
		secrets = append(secrets, custodianDSN)
	}
	redactCreds := &ResolvedCredentials{
		UserURL:  contribDSN,
		AdminURL: custodianDSN,
	}

	parseBoundedPool := func(dsn string, maxConns int32, label string) (*pgxpool.Pool, *pgx.ConnConfig, error) {
		pCfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			return nil, nil, fmt.Errorf("parse %s DSN: %s", label, RedactSecrets(err.Error(), redactCreds, secrets...))
		}
		if pCfg.ConnConfig.Password != "" {
			secrets = append(secrets, pCfg.ConnConfig.Password)
		}
		if !cfg.AllowInsecureDevTLS {
			if err := requireTLSForRemoteHost(pCfg.ConnConfig); err != nil {
				return nil, nil, fmt.Errorf("%s: %w", label, err)
			}
		}
		pCfg.MaxConns = maxConns
		pCfg.MinConns = 0
		pCfg.MaxConnIdleTime = 2 * time.Minute
		pCfg.ConnConfig.ConnectTimeout = 15 * time.Second

		pool, err := pgxpool.NewWithConfig(ctx, pCfg)
		if err != nil {
			return nil, nil, fmt.Errorf("init %s pool: %s", label, RedactSecrets(err.Error(), redactCreds, secrets...))
		}
		return pool, pCfg.ConnConfig.Copy(), nil
	}

	contribPool, contribConnCfg, err := parseBoundedPool(contribDSN, contribMax, "VPRO_CLOUD_PG_CONTRIB_DSN")
	if err != nil {
		return nil, err
	}

	var custodianPool *pgxpool.Pool
	var custodianConnCfg *pgx.ConnConfig
	if custodianDSN != "" {
		custodianPool, custodianConnCfg, err = parseBoundedPool(custodianDSN, custodianMax, "VPRO_CLOUD_PG_CUSTODIAN_DSN")
		if err != nil {
			contribPool.Close()
			return nil, err
		}
	}

	sslMode := "require"
	if contribConnCfg.TLSConfig == nil {
		sslMode = "disable"
	} else if contribConnCfg.TLSConfig.ServerName != "" && !contribConnCfg.TLSConfig.InsecureSkipVerify {
		sslMode = "verify-full"
	}

	return &ServerExecutor{
		contribPool:      contribPool,
		custodianPool:    custodianPool,
		contribCfg:       contribConnCfg,
		custodianCfg:     custodianConnCfg,
		contribDBName:    contribConnCfg.Database,
		contribSSL:       sslMode,
		redactCreds:      redactCreds,
		secrets:          secrets,
		dedicatedConnSem: make(chan struct{}, maxServerDedicatedConns),
	}, nil
}

// Close closes all managed PostgreSQL connection pools cleanly.
func (e *ServerExecutor) Close() {
	if e == nil {
		return
	}
	if e.contribPool != nil {
		e.contribPool.Close()
	}
	if e.custodianPool != nil {
		e.custodianPool.Close()
	}
}

// PoolLimits reports the configured max connections for contributor and custodian pools.
func (e *ServerExecutor) PoolLimits() (contribMax, custodianMax int32) {
	if e == nil {
		return 0, 0
	}
	if e.contribPool != nil {
		contribMax = e.contribPool.Config().MaxConns
	}
	if e.custodianPool != nil {
		custodianMax = e.custodianPool.Config().MaxConns
	}
	return contribMax, custodianMax
}

func (e *ServerExecutor) redactErr(prefix string, err error) error {
	if err == nil {
		return nil
	}
	sanitized := RedactSecrets(err.Error(), e.redactCreds, e.secrets...)
	if prefix == "" {
		return errors.New(sanitized)
	}
	return fmt.Errorf("%s: %s", prefix, sanitized)
}

func (e *ServerExecutor) poolForActor(actor ServerActor) (*pgxpool.Pool, error) {
	if actor.IsCustodian() && e.custodianPool != nil {
		return e.custodianPool, nil
	}
	if e.contribPool == nil {
		return nil, errors.New("contributor PostgreSQL pool is unavailable")
	}
	return e.contribPool, nil
}

func (e *ServerExecutor) requireCustodianPool() (*pgxpool.Pool, error) {
	if e.custodianPool == nil {
		return nil, ErrCustodianNotConfigured
	}
	return e.custodianPool, nil
}

func (e *ServerExecutor) acquireDedicatedConnSlot(ctx context.Context) (func(), error) {
	if e == nil || e.dedicatedConnSem == nil {
		return func() {}, nil
	}
	select {
	case e.dedicatedConnSem <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() {
				<-e.dedicatedConnSem
			})
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (e *ServerExecutor) openDedicatedCustodianConn(ctx context.Context) (*pgx.Conn, func(), error) {
	if e.custodianCfg == nil {
		return nil, nil, ErrCustodianNotConfigured
	}
	releaseSlot, err := e.acquireDedicatedConnSlot(ctx)
	if err != nil {
		return nil, nil, e.redactErr("wait for dedicated custodian PostgreSQL slot", err)
	}
	cfg := e.custodianCfg.Copy()
	cfg.ConnectTimeout = 20 * time.Second
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		releaseSlot()
		return nil, nil, e.redactErr("connect to PostgreSQL (custodian)", err)
	}
	return conn, func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
		releaseSlot()
	}, nil
}

func (e *ServerExecutor) openDedicatedConnForActor(ctx context.Context, actor ServerActor) (*pgx.Conn, func(), error) {
	baseCfg := e.contribCfg
	if actor.IsCustodian() && e.custodianCfg != nil {
		baseCfg = e.custodianCfg
	}
	if baseCfg == nil {
		return nil, nil, errors.New("PostgreSQL connection config is unavailable")
	}
	releaseSlot, err := e.acquireDedicatedConnSlot(ctx)
	if err != nil {
		return nil, nil, e.redactErr("wait for dedicated PostgreSQL slot", err)
	}
	cfg := baseCfg.Copy()
	cfg.ConnectTimeout = 20 * time.Second
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		releaseSlot()
		return nil, nil, e.redactErr("connect to PostgreSQL", err)
	}
	return conn, func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
		releaseSlot()
	}, nil
}

// Ping verifies live connectivity to the BECMaster PostgreSQL pool(s).
func (e *ServerExecutor) Ping(ctx context.Context) error {
	if e == nil || e.contribPool == nil {
		return errors.New("BECMaster PostgreSQL pool is not configured")
	}
	if err := e.contribPool.Ping(ctx); err != nil {
		return e.redactErr("ping BECMaster contributor pool", err)
	}
	if e.custodianPool != nil {
		if err := e.custodianPool.Ping(ctx); err != nil {
			return e.redactErr("ping BECMaster custodian pool", err)
		}
	}
	return nil
}

// Status probes PostgreSQL health, schema presence, counts, and role-gated capabilities.
func (e *ServerExecutor) Status(ctx context.Context, actor ServerActor) (CloudConnectionReport, error) {
	pool, err := e.poolForActor(actor)
	if err != nil {
		return CloudConnectionReport{}, err
	}
	t0 := time.Now()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return CloudConnectionReport{}, e.redactErr("connect to PostgreSQL", err)
	}
	defer conn.Release()

	var serverVer string
	if err := conn.QueryRow(ctx, `SHOW server_version`).Scan(&serverVer); err != nil {
		return CloudConnectionReport{}, e.redactErr("probe PostgreSQL version", err)
	}
	latency := time.Since(t0).Milliseconds()
	if latency < 1 {
		latency = 1
	}

	report := CloudConnectionReport{
		Connected:      true,
		ActiveRoleMode: actor.NormalizedRole(),
		ConfigSource:   "vpro_account",
		LatencyMs:      latency,
		ServerVersion:  strings.TrimSpace(serverVer),
		Database:       e.contribDBName,
		SSLMode:        e.contribSSL,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}

	_ = conn.QueryRow(ctx, `SELECT COALESCE(extversion, '') FROM pg_extension WHERE extname = 'postgis'`).Scan(&report.PostGISVersion)
	var pgCanBootstrap bool
	_ = conn.QueryRow(ctx, `SELECT has_database_privilege(current_user, current_database(), 'CREATE')`).Scan(&pgCanBootstrap)

	var schemaCount int
	if err := conn.QueryRow(ctx, `
		SELECT COUNT(*) FROM information_schema.schemata
		WHERE schema_name IN ('becmaster', 'staging', 'standards')
	`).Scan(&schemaCount); err != nil {
		return report, e.redactErr("inspect PostgreSQL schemas", err)
	}
	report.SchemasBootstrapped = schemaCount == 3
	if !report.SchemasBootstrapped {
		report.CanBootstrapSchema = actor.IsCustodian() && e.custodianPool != nil && pgCanBootstrap
		return report, nil
	}

	var hasEnvTable bool
	_ = conn.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'becmaster' AND c.relname = 'env'
		)
	`).Scan(&hasEnvTable)
	if !hasEnvTable {
		report.SchemasBootstrapped = false
		report.CanBootstrapSchema = actor.IsCustodian() && e.custodianPool != nil && pgCanBootstrap
		return report, nil
	}

	var pgCanRead, pgCanSubmit, pgCanMerge bool
	_ = conn.QueryRow(ctx, `
		SELECT has_table_privilege(current_user, 'becmaster.env', 'SELECT'),
		       has_table_privilege(current_user, 'staging.submissions', 'INSERT'),
		       has_table_privilege(current_user, 'becmaster.env', 'INSERT') AND has_table_privilege(current_user, 'becmaster.env', 'UPDATE')
	`).Scan(&pgCanRead, &pgCanSubmit, &pgCanMerge)

	report.CanReadMaster = pgCanRead
	report.CanSubmitStaging = pgCanSubmit && actor.CanSubmitStaging()
	report.CanMergeMaster = pgCanMerge && actor.IsCustodian() && e.custodianPool != nil
	report.CanBootstrapSchema = actor.IsCustodian() && e.custodianPool != nil && (pgCanBootstrap || pgCanMerge)

	if pgCanRead {
		_ = conn.QueryRow(ctx, `SELECT COUNT(*) FROM becmaster.env`).Scan(&report.BECMasterPlotCount)
		_ = conn.QueryRow(ctx, `SELECT COUNT(*) FROM becmaster.veg`).Scan(&report.BECMasterVegCount)
		_ = conn.QueryRow(ctx, `SELECT COUNT(*) FROM becmaster.snapshots`).Scan(&report.SnapshotCount)
		_ = conn.QueryRow(ctx, `SELECT snapshot_tag FROM becmaster.snapshots ORDER BY created_at DESC LIMIT 1`).Scan(&report.LatestSnapshotTag)
		_ = conn.QueryRow(ctx, `
			SELECT release_id, bec_version, taxonomy_version, vlists_sha256
			FROM standards.library_releases
			WHERE is_current = TRUE
			ORDER BY published_at DESC
			LIMIT 1
		`).Scan(&report.ActiveStandardsRelease, &report.ActiveBECVersion, &report.ActiveTaxonomyVersion, &report.ActiveVListsSHA256)
	}

	var canReadStaging bool
	_ = conn.QueryRow(ctx, `SELECT has_table_privilege(current_user, 'staging.submissions', 'SELECT')`).Scan(&canReadStaging)
	if canReadStaging {
		_ = conn.QueryRow(ctx, `SELECT COUNT(*) FROM staging.submissions WHERE status = 'pending'`).Scan(&report.PendingSubmissionCount)
	}
	return report, nil
}

// GetCurrentStandards returns metadata for the active provincial standards release.
func (e *ServerExecutor) GetCurrentStandards(ctx context.Context) (StandardsCurrentInfo, error) {
	if e.contribPool == nil {
		return StandardsCurrentInfo{}, errors.New("PostgreSQL pool is unavailable")
	}
	var info StandardsCurrentInfo
	var pubAt time.Time
	err := e.contribPool.QueryRow(ctx, `
		SELECT release_id, bec_version, taxonomy_version, vlists_sha256,
		       COALESCE(bec_db_sha256, ''), COALESCE(vmetadata_sha256, ''),
		       published_at, COALESCE(octet_length(vlists_gzip), 0)
		FROM standards.library_releases
		WHERE is_current = TRUE
		ORDER BY published_at DESC
		LIMIT 1
	`).Scan(
		&info.ReleaseID,
		&info.BECVersion,
		&info.TaxonomyVersion,
		&info.VListsSHA256,
		&info.BECDBSHA256,
		&info.VMetaDataSHA256,
		&pubAt,
		&info.VListsGzipBytes,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StandardsCurrentInfo{}, fmt.Errorf("%w: no active provincial standards release has been published", ErrNotFound)
		}
		return StandardsCurrentInfo{}, e.redactErr("query current standards release", err)
	}
	info.PublishedAt = pubAt.UTC().Format(time.RFC3339)
	return info, nil
}

// DownloadCurrentStandardsVListsGzip returns the active release metadata and gzipped VLists.db bytes.
func (e *ServerExecutor) DownloadCurrentStandardsVListsGzip(ctx context.Context) (StandardsGzipPayload, error) {
	if e.contribPool == nil {
		return StandardsGzipPayload{}, errors.New("PostgreSQL pool is unavailable")
	}
	var info StandardsCurrentInfo
	var pubAt time.Time
	var gzBytes []byte
	err := e.contribPool.QueryRow(ctx, `
		SELECT release_id, bec_version, taxonomy_version, vlists_sha256,
		       COALESCE(bec_db_sha256, ''), COALESCE(vmetadata_sha256, ''),
		       published_at, vlists_gzip
		FROM standards.library_releases
		WHERE is_current = TRUE
		ORDER BY published_at DESC
		LIMIT 1
	`).Scan(
		&info.ReleaseID,
		&info.BECVersion,
		&info.TaxonomyVersion,
		&info.VListsSHA256,
		&info.BECDBSHA256,
		&info.VMetaDataSHA256,
		&pubAt,
		&gzBytes,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StandardsGzipPayload{}, fmt.Errorf("%w: no active provincial standards release has been published", ErrNotFound)
		}
		return StandardsGzipPayload{}, e.redactErr("download current standards release", err)
	}
	info.PublishedAt = pubAt.UTC().Format(time.RFC3339)

	if len(gzBytes) == 0 {
		bundledVLists, bErr := resources.DatabaseFamilyFS.ReadFile("resources/database-family/VLists.db")
		if bErr != nil {
			return StandardsGzipPayload{}, fmt.Errorf("read embedded VLists.db fallback: %w", bErr)
		}
		rebuilt, rErr := materializeVListsFromRelationalStandards(ctx, e.contribPool, bundledVLists, info.BECVersion, info.TaxonomyVersion)
		if rErr != nil {
			return StandardsGzipPayload{}, e.redactErr("rebuild VLists.db from relational standards", rErr)
		}
		sum := sha256.Sum256(rebuilt)
		info.VListsSHA256 = hex.EncodeToString(sum[:])
		gzBytes, err = compressGzipFast(rebuilt)
		if err != nil {
			return StandardsGzipPayload{}, fmt.Errorf("compress rebuilt VLists.db: %w", err)
		}
	}
	info.VListsGzipBytes = int64(len(gzBytes))
	return StandardsGzipPayload{Info: info, GzipBytes: gzBytes}, nil
}

// QueryStandardsTable reads either release metadata ("releases") or one of the 6 relational standards tables.
func (e *ServerExecutor) QueryStandardsTable(ctx context.Context, table string) (TableQueryResult, error) {
	if e.contribPool == nil {
		return TableQueryResult{}, errors.New("PostgreSQL pool is unavailable")
	}
	tbl := strings.TrimSpace(table)
	if tbl == "releases" {
		rows, err := e.contribPool.Query(ctx, `
			SELECT release_id, published_at, published_by, bec_version, taxonomy_version,
			       vlists_sha256, bec_db_sha256, vmetadata_sha256, notes, is_current,
			       octet_length(vlists_gzip) AS vlists_gzip_bytes
			FROM standards.library_releases
			ORDER BY published_at DESC, release_id DESC
		`)
		if err != nil {
			return TableQueryResult{}, e.redactErr("query standards.library_releases", err)
		}
		defer rows.Close()

		cols := []string{
			"release_id", "published_at", "published_by", "bec_version", "taxonomy_version",
			"vlists_sha256", "bec_db_sha256", "vmetadata_sha256", "notes", "is_current", "vlists_gzip_bytes",
		}
		types := []string{
			"text", "timestamp", "text", "text", "text",
			"text", "text", "text", "text", "bool", "int",
		}
		outRows := [][]any{}
		for rows.Next() {
			vals, vErr := rows.Values()
			if vErr != nil {
				return TableQueryResult{}, e.redactErr("scan standards release row", vErr)
			}
			row := make([]any, len(cols))
			for i, v := range vals {
				if ts, ok := v.(time.Time); ok {
					row[i] = ts.UTC().Format(time.RFC3339)
				} else {
					row[i] = normalizeJSONScalar(v)
				}
			}
			outRows = append(outRows, row)
		}
		if err := rows.Err(); err != nil {
			return TableQueryResult{}, e.redactErr("iterate standards releases", err)
		}
		return TableQueryResult{Table: "releases", Columns: cols, Types: types, Rows: outRows}, nil
	}

	var specs []ColumnSpec
	switch tbl {
	case "usys_all_specs":
		specs = StandardsUSysAllSpecsColumns
	case "usys_table_of_lists":
		specs = StandardsUSysTableOfListsColumns
	case "bec_site_series":
		specs = StandardsBECSiteSeriesColumns
	case "master_site_unit_list":
		specs = StandardsMasterSiteUnitListColumns
	case "usys_zone_list":
		specs = StandardsUSysZoneListColumns
	case "project_metadata":
		specs = StandardsProjectMetadataColumns
	default:
		return TableQueryResult{}, fmt.Errorf("%w: unsupported standards table %q", ErrBadRequest, tbl)
	}

	sqlQuery := fmt.Sprintf("SELECT %s FROM standards.%s ORDER BY row_seq", quotedColumnCSV(specs), quotePGIdent(tbl))
	rows, err := e.contribPool.Query(ctx, sqlQuery)
	if err != nil {
		return TableQueryResult{}, e.redactErr("query standards."+tbl, err)
	}
	defer rows.Close()

	cols := make([]string, len(specs))
	types := make([]string, len(specs))
	for i, c := range specs {
		cols[i] = c.Name
		types[i] = columnSpecJSONType(c)
	}
	outRows := [][]any{}
	for rows.Next() {
		vals, vErr := rows.Values()
		if vErr != nil {
			return TableQueryResult{}, e.redactErr("scan standards."+tbl, vErr)
		}
		row := make([]any, len(specs))
		for i, col := range specs {
			row[i] = normalizePGValueForJSON(col, vals[i])
		}
		outRows = append(outRows, row)
	}
	if err := rows.Err(); err != nil {
		return TableQueryResult{}, e.redactErr("iterate standards."+tbl, err)
	}
	return TableQueryResult{Table: tbl, Columns: cols, Types: types, Rows: outRows}, nil
}

// PublishStandards streams uploaded VLists.db + optional BEC/VMetaData into standards.* atomically.
func (e *ServerExecutor) PublishStandards(ctx context.Context, actor ServerActor, req PublishStandardsRequest) (PublishStandardsResult, error) {
	if !actor.IsCustodian() {
		return PublishStandardsResult{}, fmt.Errorf("%w: custodian access required to publish standards", ErrForbidden)
	}
	t0 := time.Now()
	defaultBECVer, defaultTaxVer := readBundledStandardsVersions()
	becVer := strings.TrimSpace(req.BECVersion)
	if becVer == "" {
		becVer = defaultBECVer
	}
	taxVer := strings.TrimSpace(req.TaxonomyVersion)
	if taxVer == "" {
		taxVer = defaultTaxVer
	}

	var bundledVLists, bundledVMeta []byte
	if strings.TrimSpace(req.VListsPath) == "" {
		bundledVLists, _ = resources.DatabaseFamilyFS.ReadFile("resources/database-family/VLists.db")
	}
	if strings.TrimSpace(req.VMetaDataPath) == "" {
		bundledVMeta, _ = resources.DatabaseFamilyFS.ReadFile("resources/database-family/VMetaData.db")
	}

	vlistsPath, vlistsBytes, vlistsSHA, cleanVLists, err := materializeTempSQLiteIfNeeded(ctx, req.VListsPath, bundledVLists, "VLists")
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	defer cleanVLists()

	becPath, _, becSHA, cleanBEC, err := materializeTempSQLiteIfNeeded(ctx, req.BECDBPath, resources.BECDB, "BEC")
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	defer cleanBEC()

	vmetaPath, _, vmetaSHA, cleanVMeta, err := materializeTempSQLiteIfNeeded(ctx, req.VMetaDataPath, bundledVMeta, "VMetaData")
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	defer cleanVMeta()

	vlistsGzip, err := compressGzipFast(vlistsBytes)
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("compress VLists.db snapshot: %w", err)
	}

	releaseID := strings.TrimSpace(req.ReleaseID)
	if releaseID == "" {
		releaseID = fmt.Sprintf("%s__%s__%s", becVer, taxVer, vlistsSHA[:12])
	}

	vlistsSQLite, err := sqlutil.OpenReadOnlyContext(ctx, vlistsPath)
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("%w: open VLists.db: %v", ErrBadRequest, err)
	}
	defer vlistsSQLite.Close()

	becSQLite, err := sqlutil.OpenReadOnlyContext(ctx, becPath)
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("%w: open bec.db: %v", ErrBadRequest, err)
	}
	defer becSQLite.Close()

	vmetaSQLite, err := sqlutil.OpenReadOnlyContext(ctx, vmetaPath)
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("%w: open VMetaData.db: %v", ErrBadRequest, err)
	}
	defer vmetaSQLite.Close()

	conn, closeConn, err := e.openDedicatedCustodianConn(ctx)
	if err != nil {
		return PublishStandardsResult{}, err
	}
	defer closeConn()

	tx, err := conn.Begin(ctx)
	if err != nil {
		return PublishStandardsResult{}, e.redactErr("begin standards publish transaction", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		TRUNCATE TABLE
			standards.usys_all_specs,
			standards.usys_table_of_lists,
			standards.bec_site_series,
			standards.master_site_unit_list,
			standards.usys_zone_list,
			standards.usys_spp_attributes,
			standards.project_metadata
		RESTART IDENTITY
	`); err != nil {
		return PublishStandardsResult{}, e.redactErr("truncate standards tables", err)
	}

	counts := make(map[string]int, 7)
	type copyJob struct {
		db       *sql.DB
		srcTable string
		pgTable  string
		cols     []ColumnSpec
	}
	jobs := []copyJob{
		{vlistsSQLite, "USysAllSpecs", "usys_all_specs", StandardsUSysAllSpecsColumns},
		{vlistsSQLite, "USysTableOfLists", "usys_table_of_lists", StandardsUSysTableOfListsColumns},
		{becSQLite, "BECSiteSeries", "bec_site_series", StandardsBECSiteSeriesColumns},
		{vlistsSQLite, "MasterSiteUnitList", "master_site_unit_list", StandardsMasterSiteUnitListColumns},
		{vlistsSQLite, "USysZoneList", "usys_zone_list", StandardsUSysZoneListColumns},
		{vlistsSQLite, "USysSppAttributes", "usys_spp_attributes", StandardsUSysSppAttributesColumns},
		{vmetaSQLite, "ProjectMetadata", "project_metadata", StandardsProjectMetadataColumns},
	}
	for _, job := range jobs {
		n, cErr := copySQLiteTableToPG(ctx, tx, job.db, job.srcTable, "standards", job.pgTable, job.cols)
		if cErr != nil {
			return PublishStandardsResult{}, e.redactErr("copy "+job.pgTable, cErr)
		}
		counts[job.pgTable] = int(n)
	}

	nowUTC := time.Now().UTC()
	if _, err := tx.Exec(ctx, `UPDATE standards.library_releases SET is_current = FALSE WHERE is_current = TRUE`); err != nil {
		return PublishStandardsResult{}, e.redactErr("retire prior current release", err)
	}
	var notesPtr *string
	if n := strings.TrimSpace(req.Notes); n != "" {
		notesPtr = &n
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO standards.library_releases (
			release_id, published_at, published_by, bec_version, taxonomy_version,
			vlists_sha256, bec_db_sha256, vmetadata_sha256, notes, is_current, vlists_gzip
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, TRUE, $10)
		ON CONFLICT (release_id) DO UPDATE SET
			published_at = EXCLUDED.published_at,
			published_by = EXCLUDED.published_by,
			bec_version = EXCLUDED.bec_version,
			taxonomy_version = EXCLUDED.taxonomy_version,
			vlists_sha256 = EXCLUDED.vlists_sha256,
			bec_db_sha256 = EXCLUDED.bec_db_sha256,
			vmetadata_sha256 = EXCLUDED.vmetadata_sha256,
			notes = EXCLUDED.notes,
			is_current = TRUE,
			vlists_gzip = EXCLUDED.vlists_gzip
	`, releaseID, nowUTC, actor.AuditLabel(), becVer, taxVer, vlistsSHA, becSHA, vmetaSHA, notesPtr, vlistsGzip); err != nil {
		return PublishStandardsResult{}, e.redactErr("record standards release", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return PublishStandardsResult{}, e.redactErr("commit standards release", err)
	}

	return PublishStandardsResult{
		ReleaseID:       releaseID,
		BECVersion:      becVer,
		TaxonomyVersion: taxVer,
		VListsSHA256:    vlistsSHA,
		BECDBSHA256:     becSHA,
		VMetaDataSHA256: vmetaSHA,
		TableCounts:     counts,
		ElapsedMs:       time.Since(t0).Milliseconds(),
		PublishedAt:     nowUTC.Format(time.RFC3339),
	}, nil
}

// PreviewSubset previews matching plot/veg counts and server-side sensitive-species masking status.
func (e *ServerExecutor) PreviewSubset(ctx context.Context, actor ServerActor, filter SubsetFilter) (SubsetPreview, error) {
	pool, err := e.poolForActor(actor)
	if err != nil {
		return SubsetPreview{}, err
	}
	hasGeom := hasEnvGeomColumn(ctx, pool)
	whereSQL, args, err := buildSubsetWhereClause(filter, hasGeom)
	if err != nil {
		return SubsetPreview{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}

	limitClause := ""
	if filter.Limit > 0 {
		limitClause = fmt.Sprintf(" LIMIT %d", filter.Limit)
	}
	cte := fmt.Sprintf(`WITH matched AS (SELECT "PlotNumber", COALESCE("Zone", '(Unassigned)') AS z FROM becmaster.env %s ORDER BY "PlotNumber"%s)`, whereSQL, limitClause)

	var plotCount int
	var vegCount int64
	if err := pool.QueryRow(ctx, cte+`
		SELECT
			(SELECT COUNT(*) FROM matched),
			(SELECT COUNT(*) FROM becmaster.veg v WHERE v."PlotNumber" IN (SELECT "PlotNumber" FROM matched))
	`, args...).Scan(&plotCount, &vegCount); err != nil {
		return SubsetPreview{}, e.redactErr("preview BECMaster subset", err)
	}

	zones := map[string]int{}
	zRows, err := pool.Query(ctx, cte+` SELECT z, COUNT(*) FROM matched GROUP BY z ORDER BY z`, args...)
	if err != nil {
		return SubsetPreview{}, e.redactErr("preview BECMaster zone breakdown", err)
	}
	if err := func() error {
		defer zRows.Close()
		for zRows.Next() {
			var z string
			var c int
			if sErr := zRows.Scan(&z, &c); sErr != nil {
				return sErr
			}
			zones[z] = c
		}
		return zRows.Err()
	}(); err != nil {
		return SubsetPreview{}, e.redactErr("preview BECMaster zone breakdown", err)
	}

	samplePlots := []string{}
	sRows, err := pool.Query(ctx, cte+` SELECT "PlotNumber" FROM matched ORDER BY "PlotNumber" LIMIT 20`, args...)
	if err != nil {
		return SubsetPreview{}, e.redactErr("preview BECMaster sample plots", err)
	}
	if err := func() error {
		defer sRows.Close()
		for sRows.Next() {
			var p string
			if sErr := sRows.Scan(&p); sErr != nil {
				return sErr
			}
			samplePlots = append(samplePlots, p)
		}
		return sRows.Err()
	}(); err != nil {
		return SubsetPreview{}, e.redactErr("preview BECMaster sample plots", err)
	}

	sensitivePlots := 0
	var hasSppAttr bool
	if qErr := pool.QueryRow(ctx, `SELECT to_regclass('standards.usys_spp_attributes') IS NOT NULL`).Scan(&hasSppAttr); qErr == nil && hasSppAttr {
		_ = pool.QueryRow(ctx, cte+`
			SELECT COUNT(DISTINCT v."PlotNumber")
			FROM becmaster.veg v
			INNER JOIN standards.usys_spp_attributes a ON UPPER(TRIM(v."Species")) = UPPER(TRIM(a."Code"))
			WHERE v."PlotNumber" IN (SELECT "PlotNumber" FROM matched)
			  AND COALESCE(UPPER(TRIM(a."Codetype")), '') <> 'S'
			  AND UPPER(TRIM(COALESCE(a."RedBlueList", ''))) IN ('R', 'B', 'RED', 'BLUE')
		`, args...).Scan(&sensitivePlots)
	}

	return SubsetPreview{
		MatchingPlots:     plotCount,
		MatchingVeg:       vegCount,
		SensitivePlots:    sensitivePlots,
		CoordinatesMasked: !actor.IsCustodian() && sensitivePlots > 0,
		SamplePlots:       samplePlots,
		ZoneBreakdown:     zones,
	}, nil
}

func (e *ServerExecutor) loadEmbeddedTemplateReview(ctx context.Context) (*vprocore.NewProjectTemplateReview, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	e.tplMu.Lock()
	defer e.tplMu.Unlock()
	if e.tplReview != nil {
		return e.tplReview, nil
	}

	// Use a bounded internal context so a canceled caller request cannot permanently poison template loading.
	loadCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rawVPro64, err := resources.DatabaseFamilyFS.ReadFile("resources/database-family/VPro64.db")
	if err != nil {
		return nil, fmt.Errorf("read embedded VPro64.db: %w", err)
	}
	tmpFile, err := os.CreateTemp("", "vpro-sync-vpro64-*.db")
	if err != nil {
		return nil, fmt.Errorf("create temp VPro64.db: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if _, err := tmpFile.Write(rawVPro64); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("write temp VPro64.db: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return nil, fmt.Errorf("close temp VPro64.db: %w", err)
	}

	memDB, err := sqlutil.OpenMemorySQLite()
	if err != nil {
		return nil, fmt.Errorf("open memory SQLite for templates: %w", err)
	}
	defer memDB.Close()

	attachURI := sqlutil.SqliteFileURI(tmpPath, "ro")
	if _, err := memDB.ExecContext(loadCtx, `ATTACH DATABASE ? AS "VPro64"`, attachURI); err != nil {
		return nil, fmt.Errorf("attach embedded VPro64.db: %w", err)
	}
	tx, err := memDB.BeginTx(loadCtx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin template read tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	templates, present, err := vprocore.ReadNewProjectTemplateSnapshot(loadCtx, tx)
	if err != nil {
		return nil, err
	}
	e.tplReview = &vprocore.NewProjectTemplateReview{
		ContextID:                  "vpro-sync",
		ProjectPath:                "subset.db",
		TemplatePath:               "embedded://VPro64.db",
		DescriptionMetadataPresent: present,
		Templates:                  templates,
	}
	return e.tplReview, nil
}

func (e *ServerExecutor) mustMaskSensitive(actor ServerActor, clientRequestedMask bool) bool {
	// Non-custodians are ALWAYS unconditionally redacted on the server regardless of request flags.
	if !actor.IsCustodian() {
		return true
	}
	return clientRequestedMask
}

func (e *ServerExecutor) mustLogDownload(actor ServerActor, clientRequestedLog *bool) bool {
	// Non-custodians are ALWAYS unconditionally logged in becmaster.download_log regardless of request flags.
	if !actor.IsCustodian() {
		return true
	}
	return clientRequestedLog == nil || *clientRequestedLog
}

// findSensitivePlotsServerFailClosed requires populated standards.usys_spp_attributes in PostgreSQL.
// Never falls back to unredacted output when sensitive redaction metadata is missing or empty.
func findSensitivePlotsServerFailClosed(ctx context.Context, q pgxQueryRowOrQuery, plotList []string) (map[string]struct{}, error) {
	plots, err := findSensitivePlotsForSubsetPG(ctx, q, plotList, "")
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "conservation status") || strings.Contains(low, "usys_spp_attributes") || strings.Contains(low, "redbluelist") {
			return nil, fmt.Errorf("%w: %v", ErrRedactionMetadataMissing, err)
		}
		return nil, err
	}
	return plots, nil
}

// PullSubsetToFile materializes a snapshot-consistent VP08 SQLite .db at destSQLitePath with
// server-enforced fail-closed RedBlueList coordinate redaction for non-custodians.
func (e *ServerExecutor) PullSubsetToFile(
	ctx context.Context,
	actor ServerActor,
	req PullSubsetGatewayRequest,
	destSQLitePath string,
) (PullSubsetStreamMeta, error) {
	targetProject, err := validateSplinterProjectName(req.TargetProject)
	if err != nil {
		return PullSubsetStreamMeta{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	review, err := e.loadEmbeddedTemplateReview(ctx)
	if err != nil {
		return PullSubsetStreamMeta{}, err
	}
	ddlStmts, err := collectSubsetDDLStatements(ctx, targetProject, review)
	if err != nil {
		return PullSubsetStreamMeta{}, err
	}

	pool, err := e.poolForActor(actor)
	if err != nil {
		return PullSubsetStreamMeta{}, err
	}
	hasGeom := hasEnvGeomColumn(ctx, pool)
	whereSQL, args, err := buildSubsetWhereClause(req.Filter, hasGeom)
	if err != nil {
		return PullSubsetStreamMeta{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	limitClause := ""
	if req.Filter.Limit > 0 {
		limitClause = fmt.Sprintf(" LIMIT %d", req.Filter.Limit)
	}

	pgTx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return PullSubsetStreamMeta{}, e.redactErr("begin subset snapshot", err)
	}
	defer func() { _ = pgTx.Rollback(ctx) }()

	plotList, err := querySubsetMatchingPlots(ctx, pgTx, whereSQL, limitClause, args, e.redactCreds)
	if err != nil {
		if strings.Contains(err.Error(), "matched 0 plots") {
			return PullSubsetStreamMeta{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		return PullSubsetStreamMeta{}, e.redactErr("query subset plots", err)
	}

	maskSensitive := e.mustMaskSensitive(actor, req.MaskSensitiveCoordinates)
	sensitivePlots := map[string]struct{}{}
	if maskSensitive {
		sensitivePlots, err = findSensitivePlotsServerFailClosed(ctx, pgTx, plotList)
		if err != nil {
			return PullSubsetStreamMeta{}, err
		}
	}

	// OpenStagedSQLite opens with mode=rw, so create/truncate the target file 0600 first.
	f, err := os.OpenFile(destSQLitePath, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		return PullSubsetStreamMeta{}, fmt.Errorf("create staged subset file: %w", err)
	}
	if err := f.Close(); err != nil {
		return PullSubsetStreamMeta{}, fmt.Errorf("prepare staged subset file: %w", err)
	}

	sqlDB, err := sqlutil.OpenStagedSQLite(destSQLitePath)
	if err != nil {
		return PullSubsetStreamMeta{}, err
	}
	sqTx, err := sqlutil.BeginStagedTx(ctx, sqlDB)
	if err != nil {
		_ = sqlDB.Close()
		return PullSubsetStreamMeta{}, err
	}
	counts, err := populateSubsetSQLiteTx(ctx, pgTx, sqTx, ddlStmts, targetProject, plotList, sensitivePlots)
	if err != nil {
		_ = sqTx.Rollback()
		_ = sqlDB.Close()
		return PullSubsetStreamMeta{}, e.redactErr("populate subset SQLite database", err)
	}
	if err := sqlutil.CommitStagedTx(ctx, sqTx); err != nil {
		_ = sqlDB.Close()
		return PullSubsetStreamMeta{}, err
	}
	if err := sqlDB.Close(); err != nil {
		return PullSubsetStreamMeta{}, err
	}
	_ = pgTx.Rollback(ctx)

	if err := verifyStagedSubsetCompatibility(ctx, destSQLitePath, targetProject); err != nil {
		return PullSubsetStreamMeta{}, err
	}
	shaHex, err := streamFileSHA256Hex(destSQLitePath)
	if err != nil {
		return PullSubsetStreamMeta{}, err
	}

	var logID int64
	shouldLog := e.mustLogDownload(actor, req.LogDownload)
	if shouldLog {
		filterRaw, _ := json.Marshal(req.Filter)
		if err := pool.QueryRow(ctx, `
			INSERT INTO becmaster.download_log (actor, role_tier, filter_json, format, plot_count)
			VALUES ($1, $2, $3::jsonb, 'VP08_SQLite', $4)
			RETURNING id
		`, actor.AuditLabel(), actor.NormalizedRole(), string(filterRaw), len(plotList)).Scan(&logID); err != nil {
			return PullSubsetStreamMeta{}, e.redactErr("record download_log entry", err)
		}
	}

	return PullSubsetStreamMeta{
		TargetProject:        targetProject,
		SHA256:               shaHex,
		PlotCount:            len(plotList),
		VegCount:             counts.vegN,
		HumusCount:           counts.humusN,
		MineralCount:         counts.mineralN,
		OtherCount:           counts.otherN,
		MetadataCount:        counts.metaN,
		MaskedSensitivePlots: len(sensitivePlots),
		DownloadLogID:        logID,
	}, nil
}

func validateJSONQueryRowLimit(requested, maxRows int, endpoint string) (int, error) {
	if requested < 0 {
		return 0, fmt.Errorf("%w: subset limit must be >= 0", ErrBadRequest)
	}
	if requested > maxRows {
		return 0, fmt.Errorf("%w: %s limit %d exceeds maximum JSON row cap (%d); narrow your filter or use /api/cloud/v1/subset/pull for full SQLite exports", ErrBadRequest, endpoint, requested, maxRows)
	}
	if requested > 0 {
		return requested, nil
	}
	return maxRows, nil
}

// QueryEnv executes a parameterized push-down query against becmaster.env (+ optional admin)
// with unconditional fail-closed server-side coordinate truncation for non-custodians.
func (e *ServerExecutor) QueryEnv(ctx context.Context, actor ServerActor, req QueryEnvRequest) (TableQueryResult, error) {
	effectiveLimit, err := validateJSONQueryRowLimit(req.Filter.Limit, maxJSONQueryEnvRows, "query/env")
	if err != nil {
		return TableQueryResult{}, err
	}
	pool, err := e.poolForActor(actor)
	if err != nil {
		return TableQueryResult{}, err
	}
	includeAdmin := req.IncludeAdmin == nil || *req.IncludeAdmin

	hasGeom := hasEnvGeomColumn(ctx, pool)
	whereSQL, args, err := buildSubsetWhereClauseWithAlias(req.Filter, hasGeom, "e", req.Filter.Limit > 0)
	if err != nil {
		return TableQueryResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}

	var requestedCols map[string]struct{}
	if len(req.Columns) > 0 {
		requestedCols = map[string]struct{}{"plotnumber": {}}
		for _, c := range req.Columns {
			if tr := strings.ToLower(strings.TrimSpace(c)); tr != "" {
				requestedCols[tr] = struct{}{}
			}
		}
	}

	envSpecs := make([]ColumnSpec, 0, len(VP08EnvColumns))
	envSeen := map[string]bool{}
	for _, col := range VP08EnvColumns {
		if requestedCols != nil {
			if _, ok := requestedCols[strings.ToLower(col.Name)]; !ok {
				continue
			}
		}
		envSpecs = append(envSpecs, col)
		envSeen[strings.ToLower(col.Name)] = true
	}

	admSpecs := []ColumnSpec{}
	if includeAdmin {
		for _, col := range VP08AdminColumns {
			low := strings.ToLower(col.Name)
			if low == "plot" || envSeen[low] {
				continue
			}
			if requestedCols != nil {
				if _, ok := requestedCols[low]; !ok {
					continue
				}
			}
			admSpecs = append(admSpecs, col)
		}
	}

	// Column order matches R vpro_master_env: PlotNumber, SiteUnit, remaining Env cols, Admin cols.
	selectParts := make([]string, 0, 1+len(envSpecs)+len(admSpecs))
	outCols := make([]string, 0, 1+len(envSpecs)+len(admSpecs))
	outTypes := make([]string, 0, 1+len(envSpecs)+len(admSpecs))
	outSpecs := make([]ColumnSpec, 0, 1+len(envSpecs)+len(admSpecs))

	// PlotNumber first
	selectParts = append(selectParts, `CAST(e."PlotNumber" AS TEXT) AS "PlotNumber"`)
	outCols = append(outCols, "PlotNumber")
	outTypes = append(outTypes, "text")
	outSpecs = append(outSpecs, VP08EnvColumns[0])

	// SiteUnit second
	if includeAdmin {
		selectParts = append(selectParts, `COALESCE(NULLIF(TRIM(a."BECSiteUnit"), ''), NULLIF(TRIM(a."UserSiteUnit"), '')) AS "SiteUnit"`)
	} else {
		selectParts = append(selectParts, `CAST(NULL AS TEXT) AS "SiteUnit"`)
	}
	outCols = append(outCols, "SiteUnit")
	outTypes = append(outTypes, "text")
	outSpecs = append(outSpecs, ColumnSpec{Name: "SiteUnit", PGType: "TEXT"})

	for _, col := range envSpecs {
		if col.Name == "PlotNumber" {
			continue
		}
		selectParts = append(selectParts, fmt.Sprintf("e.%s AS %s", quotePGIdent(col.Name), quotePGIdent(col.Name)))
		outCols = append(outCols, col.Name)
		outTypes = append(outTypes, columnSpecJSONType(col))
		outSpecs = append(outSpecs, col)
	}
	for _, col := range admSpecs {
		selectParts = append(selectParts, fmt.Sprintf("a.%s AS %s", quotePGIdent(col.Name), quotePGIdent(col.Name)))
		outCols = append(outCols, col.Name)
		outTypes = append(outTypes, columnSpecJSONType(col))
		outSpecs = append(outSpecs, col)
	}

	joinSQL := ""
	if includeAdmin {
		joinSQL = ` LEFT JOIN becmaster.admin AS a ON e."PlotNumber" = a."Plot"`
	}
	queryLimit := effectiveLimit
	if req.Filter.Limit == 0 {
		// Fetch one extra row to detect truncation against the hard JSON row cap.
		queryLimit = maxJSONQueryEnvRows + 1
	}
	limitPart := fmt.Sprintf(" LIMIT %d", queryLimit)
	sqlQuery := fmt.Sprintf(
		`SELECT %s FROM becmaster.env AS e%s %s ORDER BY e."PlotNumber"%s`,
		strings.Join(selectParts, ", "),
		joinSQL,
		whereSQL,
		limitPart,
	)

	pgTx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return TableQueryResult{}, e.redactErr("begin env query tx", err)
	}
	defer func() { _ = pgTx.Rollback(ctx) }()

	rows, err := pgTx.Query(ctx, sqlQuery, args...)
	if err != nil {
		return TableQueryResult{}, e.redactErr("query becmaster.env", err)
	}
	defer rows.Close()

	outRows := [][]any{}
	plotList := []string{}
	for rows.Next() {
		if len(outRows) >= maxJSONQueryEnvRows {
			return TableQueryResult{}, fmt.Errorf("%w: query/env exceeded maximum JSON row cap (%d rows); narrow your filter or use /api/cloud/v1/subset/pull for full SQLite exports", ErrBadRequest, maxJSONQueryEnvRows)
		}
		vals, vErr := rows.Values()
		if vErr != nil {
			return TableQueryResult{}, e.redactErr("scan becmaster.env row", vErr)
		}
		row := make([]any, len(outSpecs))
		for i, col := range outSpecs {
			row[i] = normalizePGValueForJSON(col, vals[i])
		}
		if p, ok := row[0].(string); ok {
			plotList = append(plotList, p)
		}
		outRows = append(outRows, row)
	}
	if err := rows.Err(); err != nil {
		return TableQueryResult{}, e.redactErr("iterate becmaster.env", err)
	}

	maskSensitive := e.mustMaskSensitive(actor, req.MaskSensitiveCoordinates)
	sensitiveCount := 0
	if maskSensitive {
		sensitivePlots, sErr := findSensitivePlotsServerFailClosed(ctx, pgTx, plotList)
		if sErr != nil {
			return TableQueryResult{}, sErr
		}
		if len(sensitivePlots) > 0 {
			for _, row := range outRows {
				if p, ok := row[0].(string); ok {
					if _, sens := sensitivePlots[p]; sens {
						MaskSensitiveEnvRow(outSpecs, row)
						sensitiveCount++
					}
				}
			}
		}
	}

	coordsMasked := maskSensitive && sensitiveCount > 0
	return TableQueryResult{
		Table:                "env",
		Columns:              outCols,
		Types:                outTypes,
		Rows:                 outRows,
		SensitivePlotsMasked: &sensitiveCount,
		CoordinatesMasked:    &coordsMasked,
	}, nil
}

// QueryVeg executes a push-down query against becmaster.veg joined with becmaster.env/admin.
func (e *ServerExecutor) QueryVeg(ctx context.Context, actor ServerActor, req QueryVegRequest) (TableQueryResult, error) {
	if _, err := validateJSONQueryRowLimit(req.Filter.Limit, maxJSONQueryVegRows, "query/veg"); err != nil {
		return TableQueryResult{}, err
	}
	pool, err := e.poolForActor(actor)
	if err != nil {
		return TableQueryResult{}, err
	}
	hasGeom := hasEnvGeomColumn(ctx, pool)
	whereSQL, args, err := buildSubsetWhereClauseWithAlias(req.Filter, hasGeom, "e", req.Filter.Limit > 0)
	if err != nil {
		return TableQueryResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	limitPart := ""
	if req.Filter.Limit > 0 {
		limitPart = fmt.Sprintf(" LIMIT %d", req.Filter.Limit)
	}

	vegWhere := []string{`v."Species" IS NOT NULL`, `TRIM(v."Species") <> ''`}
	if layers := cleanTokens(req.Layers); len(layers) > 0 {
		args = append(args, layers)
		vegWhere = append(vegWhere, fmt.Sprintf(`v."Layer" = ANY($%d)`, len(args)))
	}
	if spp := cleanTokens(req.Species); len(spp) > 0 {
		upperSpp := make([]string, len(spp))
		for i, s := range spp {
			upperSpp[i] = strings.ToUpper(s)
		}
		args = append(args, upperSpp)
		vegWhere = append(vegWhere, fmt.Sprintf(`UPPER(TRIM(v."Species")) = ANY($%d)`, len(args)))
	}

	selectCols := make([]string, 0, len(VP08VegColumns)+1)
	outCols := make([]string, 0, len(VP08VegColumns)+1)
	outTypes := make([]string, 0, len(VP08VegColumns)+1)
	outSpecs := make([]ColumnSpec, 0, len(VP08VegColumns)+1)
	for _, col := range VP08VegColumns {
		if col.Name == "PlotNumber" {
			selectCols = append(selectCols, `CAST(v."PlotNumber" AS TEXT) AS "PlotNumber"`)
		} else {
			selectCols = append(selectCols, fmt.Sprintf("v.%s AS %s", quotePGIdent(col.Name), quotePGIdent(col.Name)))
		}
		outCols = append(outCols, col.Name)
		outTypes = append(outTypes, columnSpecJSONType(col))
		outSpecs = append(outSpecs, col)
	}
	selectCols = append(selectCols, `m."SiteUnit" AS "__SiteUnit"`)
	outCols = append(outCols, "__SiteUnit")
	outTypes = append(outTypes, "text")
	outSpecs = append(outSpecs, ColumnSpec{Name: "__SiteUnit", PGType: "TEXT"})

	sqlQuery := fmt.Sprintf(`
		WITH matched AS (
			SELECT e."PlotNumber",
			       COALESCE(NULLIF(TRIM(a."BECSiteUnit"), ''), NULLIF(TRIM(a."UserSiteUnit"), '')) AS "SiteUnit"
			FROM becmaster.env AS e
			LEFT JOIN becmaster.admin AS a ON e."PlotNumber" = a."Plot"
			%s
			ORDER BY e."PlotNumber"%s
		)
		SELECT %s
		FROM becmaster.veg AS v
		INNER JOIN matched AS m ON v."PlotNumber" = m."PlotNumber"
		WHERE %s
		ORDER BY v."PlotNumber", v."ID"
		LIMIT %d
	`, whereSQL, limitPart, strings.Join(selectCols, ", "), strings.Join(vegWhere, " AND "), maxJSONQueryVegRows+1)

	rows, err := pool.Query(ctx, sqlQuery, args...)
	if err != nil {
		return TableQueryResult{}, e.redactErr("query becmaster.veg", err)
	}
	defer rows.Close()

	outRows := [][]any{}
	for rows.Next() {
		if len(outRows) >= maxJSONQueryVegRows {
			return TableQueryResult{}, fmt.Errorf("%w: query/veg exceeded maximum JSON row cap (%d rows); narrow your filter or use /api/cloud/v1/subset/pull for full SQLite exports", ErrBadRequest, maxJSONQueryVegRows)
		}
		vals, vErr := rows.Values()
		if vErr != nil {
			return TableQueryResult{}, e.redactErr("scan becmaster.veg row", vErr)
		}
		row := make([]any, len(outSpecs))
		for i, col := range outSpecs {
			row[i] = normalizePGValueForJSON(col, vals[i])
		}
		outRows = append(outRows, row)
	}
	if err := rows.Err(); err != nil {
		return TableQueryResult{}, e.redactErr("iterate becmaster.veg", err)
	}

	if req.IncludeTaxonomy != nil && *req.IncludeTaxonomy {
		outCols = append(outCols, "ResolvedSpecies", "ScientificName", "EnglishName", "Lifeform")
		outTypes = append(outTypes, "text", "text", "text", "int")
		if len(outRows) > 0 {
			resolveSyn := req.ResolveSynonyms == nil || *req.ResolveSynonyms
			synMap, taxMap, taxErr := loadPGStandardsTaxonomy(ctx, pool, resolveSyn)
			if taxErr != nil {
				return TableQueryResult{}, e.redactErr("load standards taxonomy", taxErr)
			}
			sppIdx := -1
			for i, c := range outCols {
				if c == "Species" {
					sppIdx = i
					break
				}
			}
			for i, row := range outRows {
				code := ""
				if sppIdx >= 0 {
					if s, ok := row[sppIdx].(string); ok {
						code = strings.ToUpper(strings.TrimSpace(s))
					}
				}
				resolved := code
				if resolveSyn {
					if mapped, ok := synMap[code]; ok && mapped != "" {
						resolved = mapped
					}
				}
				var sci, eng, lf any
				if info, ok := taxMap[resolved]; ok {
					sci, eng, lf = info.sci, info.eng, info.lf
				}
				outRows[i] = append(row, resolved, sci, eng, lf)
			}
		}
	}

	return TableQueryResult{
		Table:   "veg",
		Columns: outCols,
		Types:   outTypes,
		Rows:    outRows,
	}, nil
}

type pgTaxEntry struct {
	sci any
	eng any
	lf  any
}

func loadPGStandardsTaxonomy(ctx context.Context, pool *pgxpool.Pool, resolveSyn bool) (map[string]string, map[string]pgTaxEntry, error) {
	synMap := map[string]string{}
	taxMap := map[string]pgTaxEntry{}
	rows, err := pool.Query(ctx, `
		SELECT UPPER(TRIM(CAST("Code" AS TEXT))),
		       UPPER(TRIM(COALESCE(CAST("OldCode" AS TEXT), ''))),
		       "ScientificName",
		       "EnglishName",
		       "Lifeform",
		       COALESCE(UPPER(TRIM("Codetype")), '')
		FROM standards.usys_all_specs
		WHERE "Code" IS NOT NULL AND TRIM("Code") <> ''
	`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code, oldCode, codetype string
		var sci, eng, lf any
		if err := rows.Scan(&code, &oldCode, &sci, &eng, &lf, &codetype); err != nil {
			return nil, nil, err
		}
		if codetype == "S" {
			if resolveSyn && oldCode != "" && code != "" && oldCode != code {
				if _, exists := synMap[oldCode]; !exists {
					synMap[oldCode] = code
				}
			}
			continue
		}
		if _, exists := taxMap[code]; !exists || codetype == "U" {
			taxMap[code] = pgTaxEntry{
				sci: normalizeJSONScalar(sci),
				eng: normalizeJSONScalar(eng),
				lf:  normalizeJSONScalar(lf),
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return synMap, taxMap, nil
}

// QuerySoil queries becmaster.humus and/or becmaster.mineral ordered per LMH25 (2023).
func (e *ServerExecutor) QuerySoil(ctx context.Context, actor ServerActor, req QuerySoilRequest) (QuerySoilResult, error) {
	if _, err := validateJSONQueryRowLimit(req.Filter.Limit, maxJSONQuerySoilRows, "query/soil"); err != nil {
		return QuerySoilResult{}, err
	}
	pool, err := e.poolForActor(actor)
	if err != nil {
		return QuerySoilResult{}, err
	}
	hType := strings.ToLower(strings.TrimSpace(req.HorizonType))
	if hType == "" {
		hType = "both"
	}
	if hType != "both" && hType != "humus" && hType != "mineral" {
		return QuerySoilResult{}, fmt.Errorf("%w: horizonType must be both, humus, or mineral", ErrBadRequest)
	}

	hasGeom := hasEnvGeomColumn(ctx, pool)
	whereSQL, args, err := buildSubsetWhereClauseWithAlias(req.Filter, hasGeom, "e", req.Filter.Limit > 0)
	if err != nil {
		return QuerySoilResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	limitPart := ""
	if req.Filter.Limit > 0 {
		limitPart = fmt.Sprintf(" LIMIT %d", req.Filter.Limit)
	}
	cteSQL := fmt.Sprintf(`WITH matched AS (SELECT e."PlotNumber" FROM becmaster.env AS e %s ORDER BY e."PlotNumber"%s)`, whereSQL, limitPart)

	queryOne := func(pgTbl string, specs []ColumnSpec, orderSQL string) (*TableQueryResult, error) {
		selParts := make([]string, len(specs))
		cols := make([]string, len(specs))
		types := make([]string, len(specs))
		for i, col := range specs {
			cols[i] = col.Name
			types[i] = columnSpecJSONType(col)
			if col.Name == "PlotNumber" {
				selParts[i] = `CAST(s."PlotNumber" AS TEXT) AS "PlotNumber"`
			} else {
				selParts[i] = fmt.Sprintf("s.%s AS %s", quotePGIdent(col.Name), quotePGIdent(col.Name))
			}
		}
		sqlQuery := fmt.Sprintf(
			`%s SELECT %s FROM becmaster.%s AS s INNER JOIN matched AS m ON s."PlotNumber" = m."PlotNumber" ORDER BY %s LIMIT %d`,
			cteSQL,
			strings.Join(selParts, ", "),
			quotePGIdent(pgTbl),
			orderSQL,
			maxJSONQuerySoilRows+1,
		)
		rows, qErr := pool.Query(ctx, sqlQuery, args...)
		if qErr != nil {
			return nil, e.redactErr("query becmaster."+pgTbl, qErr)
		}
		defer rows.Close()
		outRows := [][]any{}
		for rows.Next() {
			if len(outRows) >= maxJSONQuerySoilRows {
				return nil, fmt.Errorf("%w: query/soil (%s) exceeded maximum JSON row cap (%d rows); narrow your filter or use /api/cloud/v1/subset/pull for full SQLite exports", ErrBadRequest, pgTbl, maxJSONQuerySoilRows)
			}
			vals, vErr := rows.Values()
			if vErr != nil {
				return nil, e.redactErr("scan becmaster."+pgTbl, vErr)
			}
			row := make([]any, len(specs))
			for i, col := range specs {
				row[i] = normalizePGValueForJSON(col, vals[i])
			}
			outRows = append(outRows, row)
		}
		if err := rows.Err(); err != nil {
			return nil, e.redactErr("iterate becmaster."+pgTbl, err)
		}
		return &TableQueryResult{Table: pgTbl, Columns: cols, Types: types, Rows: outRows}, nil
	}

	var res QuerySoilResult
	if hType == "both" || hType == "humus" {
		// LMH25: upland organic (L/F/H) ordered UpperDepth DESC; wetland organic (Of/Om/Oh) ordered UpperDepth ASC.
		humusOrder := `s."PlotNumber" ASC, CASE WHEN LOWER(TRIM(COALESCE(s."Horizon", ''))) LIKE 'o%' THEN 1 ELSE 0 END ASC, CASE WHEN LOWER(TRIM(COALESCE(s."Horizon", ''))) LIKE 'o%' THEN s."UpperDepth" ELSE -s."UpperDepth" END ASC NULLS LAST, s."ID" ASC`
		h, qErr := queryOne("humus", VP08HumusColumns, humusOrder)
		if qErr != nil {
			return QuerySoilResult{}, qErr
		}
		res.Humus = h
	}
	if hType == "both" || hType == "mineral" {
		mineralOrder := `s."PlotNumber" ASC, s."UpperDepth" ASC NULLS LAST, s."ID" ASC`
		m, qErr := queryOne("mineral", VP08MineralColumns, mineralOrder)
		if qErr != nil {
			return QuerySoilResult{}, qErr
		}
		res.Mineral = m
	}
	return res, nil
}

// QueryAudit queries becmaster.audit with optional filters and optional hash-chain verification.
func (e *ServerExecutor) QueryAudit(ctx context.Context, actor ServerActor, req QueryAuditRequest) (TableQueryResult, error) {
	pool, err := e.poolForActor(actor)
	if err != nil {
		return TableQueryResult{}, err
	}
	if req.Limit < 0 {
		return TableQueryResult{}, fmt.Errorf("%w: limit must be >= 0", ErrBadRequest)
	}
	limit := req.Limit
	if limit == 0 {
		limit = 1000
	}
	if limit > 10000 {
		limit = 10000
	}

	clauses := []string{}
	args := []any{}
	nextArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if plots := cleanTokens(req.Plots); len(plots) > 0 {
		clauses = append(clauses, fmt.Sprintf(`a."PlotNumber" = ANY(%s)`, nextArg(plots)))
	}
	envSub := []string{}
	if zones := cleanTokens(req.Zones); len(zones) > 0 {
		envSub = append(envSub, fmt.Sprintf(`e."Zone" = ANY(%s)`, nextArg(zones)))
	}
	if subzones := cleanTokens(req.SubZones); len(subzones) > 0 {
		envSub = append(envSub, fmt.Sprintf(`e."SubZone" = ANY(%s)`, nextArg(subzones)))
	}
	if projIDs := cleanTokens(req.ProjectIDs); len(projIDs) > 0 {
		envSub = append(envSub, fmt.Sprintf(`e."ProjectID" = ANY(%s)`, nextArg(projIDs)))
	}
	if len(envSub) > 0 {
		clauses = append(clauses, fmt.Sprintf(`EXISTS (SELECT 1 FROM becmaster.env AS e WHERE e."PlotNumber" = a."PlotNumber" AND %s)`, strings.Join(envSub, " AND ")))
	}
	if txIDs := cleanTokens(req.MergeTxID); len(txIDs) > 0 {
		clauses = append(clauses, fmt.Sprintf(`a.merge_tx_id::text = ANY(%s)`, nextArg(txIDs)))
	}

	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = "WHERE " + strings.Join(clauses, " AND ")
	}

	cols := make([]string, 0, len(VP08AuditColumns)+4)
	types := make([]string, 0, len(VP08AuditColumns)+4)
	selParts := make([]string, 0, len(VP08AuditColumns)+4)

	cols = append(cols, "audit_seq")
	types = append(types, "int")
	selParts = append(selParts, "a.audit_seq")

	for _, col := range VP08AuditColumns {
		cols = append(cols, col.Name)
		types = append(types, columnSpecJSONType(col))
		if col.Name == "PlotNumber" {
			selParts = append(selParts, `CAST(a."PlotNumber" AS TEXT) AS "PlotNumber"`)
		} else {
			selParts = append(selParts, fmt.Sprintf("a.%s AS %s", quotePGIdent(col.Name), quotePGIdent(col.Name)))
		}
	}
	cols = append(cols, "merge_tx_id", "prev_hash", "row_hash")
	types = append(types, "text", "text", "text")
	selParts = append(selParts, `CAST(a.merge_tx_id AS TEXT) AS merge_tx_id`, "a.prev_hash", "a.row_hash")

	args = append(args, limit)
	sqlQuery := fmt.Sprintf(
		`SELECT %s FROM becmaster.audit AS a %s ORDER BY a.audit_seq DESC LIMIT $%d`,
		strings.Join(selParts, ", "),
		whereSQL,
		len(args),
	)

	pgTx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return TableQueryResult{}, e.redactErr("begin audit query tx", err)
	}
	defer func() { _ = pgTx.Rollback(ctx) }()

	rows, err := pgTx.Query(ctx, sqlQuery, args...)
	if err != nil {
		return TableQueryResult{}, e.redactErr("query becmaster.audit", err)
	}
	defer rows.Close()

	outRows := [][]any{}
	for rows.Next() {
		vals, vErr := rows.Values()
		if vErr != nil {
			return TableQueryResult{}, e.redactErr("scan becmaster.audit row", vErr)
		}
		row := make([]any, len(cols))
		row[0] = normalizeJSONScalar(vals[0])
		for i, col := range VP08AuditColumns {
			row[1+i] = normalizePGValueForJSON(col, vals[1+i])
		}
		row[1+len(VP08AuditColumns)] = normalizeJSONScalar(vals[1+len(VP08AuditColumns)])
		row[2+len(VP08AuditColumns)] = normalizeJSONScalar(vals[2+len(VP08AuditColumns)])
		row[3+len(VP08AuditColumns)] = normalizeJSONScalar(vals[3+len(VP08AuditColumns)])
		outRows = append(outRows, row)
	}
	if err := rows.Err(); err != nil {
		return TableQueryResult{}, e.redactErr("iterate becmaster.audit", err)
	}

	res := TableQueryResult{
		Table:   "audit",
		Columns: cols,
		Types:   types,
		Rows:    outRows,
	}
	if req.VerifyChain {
		verif, vErr := verifyAuditChainWithStore(ctx, pgAuditChainStore{tx: pgTx}, e.redactCreds, limit, defaultAuditVerifyBatchSize)
		if vErr != nil {
			return TableQueryResult{}, e.redactErr("verify audit chain", vErr)
		}
		res.ChainVerification = &verif
	}
	return res, nil
}

// IngestStagingSubmission validates compliance & role gates, verifies SQLite SHA-256, and streams
// all 8 VP08 tables into staging.* atomically with verified actor provenance.
func (e *ServerExecutor) IngestStagingSubmission(
	ctx context.Context,
	actor ServerActor,
	meta StagingIngestMeta,
	sqlitePath string,
) (SubmitStagingResult, error) {
	if !actor.CanSubmitStaging() {
		return SubmitStagingResult{}, fmt.Errorf("%w: contributor or custodian role is required to submit to staging", ErrForbidden)
	}
	allowOverride := meta.CustodianOverride && actor.IsCustodian()
	if !meta.Compliance.Passed && !allowOverride {
		return SubmitStagingResult{}, fmt.Errorf(
			"%w: staging upload blocked by pre-flight compliance gate (%d blocking violation(s))",
			ErrComplianceFailed,
			meta.Compliance.BlockingCount,
		)
	}
	if len(meta.UserSpeciesManifest.Species) > maxUserSpeciesManifestEntries {
		return SubmitStagingResult{}, fmt.Errorf(
			"%w: userSpeciesManifest contains %d entries (maximum %d)",
			ErrBadRequest,
			len(meta.UserSpeciesManifest.Species),
			maxUserSpeciesManifestEntries,
		)
	}

	resolvedPath, projName, err := resolveProjectInSQLiteFile(ctx, sqlitePath, meta.ProjectName)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	if strings.EqualFold(projName, "Sample") {
		return SubmitStagingResult{}, fmt.Errorf("%w: built-in Sample project cannot be submitted to provincial BECMaster staging", ErrBadRequest)
	}

	dbSHA, err := streamFileSHA256Hex(resolvedPath)
	if err != nil {
		return SubmitStagingResult{}, err
	}
	sqliteDB, err := sqlutil.OpenReadOnlyContext(ctx, resolvedPath)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("%w: open staged SQLite snapshot: %v", ErrBadRequest, err)
	}
	defer sqliteDB.Close()

	var scopePlots map[string]struct{}
	if len(meta.ScopedPlots) > 0 {
		scopePlots = make(map[string]struct{}, len(meta.ScopedPlots))
		for _, p := range meta.ScopedPlots {
			if p != "" {
				scopePlots[p] = struct{}{}
			}
		}
	}

	// Server-side VP08 Layer-1 compliance validation against the uploaded SQLite database.
	// Never trust client-supplied meta.Compliance.Passed alone.
	serverComp, vegSpeciesUpper, compErr := validateVP08SQLiteLayer1Compliance(ctx, sqliteDB, "", projName, scopePlots)
	if compErr != nil {
		return SubmitStagingResult{}, fmt.Errorf("%w: server-side compliance validation failed: %v", ErrComplianceFailed, compErr)
	}
	if !serverComp.Passed && !allowOverride {
		return SubmitStagingResult{}, fmt.Errorf(
			"%w: staging upload blocked by server-side VP08 compliance gate (%d blocking violation(s))",
			ErrComplianceFailed,
			serverComp.BlockingCount,
		)
	}

	// Pre-count exact plot & veg rows before INSERT so staging.submissions header has exact counts without UPDATE.
	prePlotCount, preVegCount, err := countSQLiteStagingRows(ctx, sqliteDB, projName, scopePlots)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	if prePlotCount == 0 {
		return SubmitStagingResult{}, fmt.Errorf("%w: project contains 0 valid text-keyed plots to submit", ErrBadRequest)
	}

	conn, closeConn, err := e.openDedicatedConnForActor(ctx, actor)
	if err != nil {
		return SubmitStagingResult{}, err
	}
	defer closeConn()

	tx, err := conn.Begin(ctx)
	if err != nil {
		return SubmitStagingResult{}, e.redactErr("begin staging upload transaction", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Server-side unlisted species validation against standards.usys_all_specs + submitted manifest.
	unlistedSpp, unlistedErr := countUnlistedSpeciesPG(ctx, tx, vegSpeciesUpper, meta.UserSpeciesManifest.Species)
	if unlistedErr != nil {
		return SubmitStagingResult{}, e.redactErr("verify submitted species against standards catalogue", unlistedErr)
	}
	if unlistedSpp > 0 {
		if serverComp.Summary == nil {
			serverComp.Summary = map[string]int{}
		}
		serverComp.Summary["unlistedSpecies"] = unlistedSpp
		serverComp.BlockingCount += unlistedSpp
		serverComp.Passed = false
		serverComp.ReportJSON, _ = json.Marshal(map[string]any{
			"project": projName,
			"passed":  false,
			"summary": serverComp.Summary,
		})
	}
	effectiveCompliancePassed := serverComp.Passed && meta.Compliance.Passed
	if !effectiveCompliancePassed && !allowOverride {
		blocking := serverComp.BlockingCount
		if blocking == 0 {
			blocking = meta.Compliance.BlockingCount
		}
		return SubmitStagingResult{}, fmt.Errorf(
			"%w: staging upload blocked by server-side VP08 compliance gate (%d blocking violation(s))",
			ErrComplianceFailed,
			blocking,
		)
	}

	var currentDBRole string
	if err := tx.QueryRow(ctx, `SELECT current_user`).Scan(&currentDBRole); err != nil {
		return SubmitStagingResult{}, e.redactErr("read current PostgreSQL role", err)
	}

	subID := uuid.NewString()
	nowUTC := time.Now().UTC()
	verifiedSubmitter := actor.ActorIdentity()

	if meta.UserSpeciesManifest.Species == nil {
		meta.UserSpeciesManifest.Species = []CloudUserSpeciesRecord{}
	}
	meta.UserSpeciesManifest.RowCount = len(meta.UserSpeciesManifest.Species)
	if meta.LumpRows == nil {
		meta.LumpRows = []StagingLumpRow{}
	}
	if meta.SURows == nil {
		meta.SURows = []StagingSURow{}
	}
	compJSON := meta.Compliance.ReportJSON
	if !serverComp.Passed || len(compJSON) == 0 {
		compJSON = serverComp.ReportJSON
	}
	if len(compJSON) == 0 {
		compJSON = json.RawMessage(`{}`)
	}
	manifestJSON, _ := json.Marshal(meta.UserSpeciesManifest)
	lumpJSON, _ := json.Marshal(meta.LumpRows)
	suJSON, _ := json.Marshal(meta.SURows)

	var notesPtr, baseSnapPtr, projIDPtr *string
	if n := strings.TrimSpace(meta.SubmitterNotes); n != "" {
		notesPtr = &n
	}
	if b := strings.TrimSpace(meta.BaseSnapshotTag); b != "" {
		baseSnapPtr = &b
	}
	if p := strings.TrimSpace(meta.ProjectID); p != "" {
		projIDPtr = &p
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO staging.submissions (
			submission_id, project_name, project_id, submitted_by, db_role, submitted_at,
			status, plot_count, veg_row_count, source_db_sha256, compliance_passed,
			compliance_report, user_species_manifest, lump_rows, su_rows,
			submitter_notes, base_snapshot_tag
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			'pending', $7, $8, $9, $10,
			$11::jsonb, $12::jsonb, $13::jsonb, $14::jsonb,
			$15, $16
		)
	`, subID, projName, projIDPtr, verifiedSubmitter, currentDBRole, nowUTC,
		prePlotCount, preVegCount, dbSHA, effectiveCompliancePassed,
		string(compJSON), string(manifestJSON), string(lumpJSON), string(suJSON),
		notesPtr, baseSnapPtr,
	); err != nil {
		return SubmitStagingResult{}, e.redactErr("insert staging.submissions header", err)
	}

	plotSet := map[string]struct{}{}
	envCopied, err := streamKeyedParentToPG(ctx, tx, sqliteDB, projName+"_Env", "staging", "env", VP08EnvColumns, "PlotNumber", plotSet, scopePlots, subID)
	if err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.env", err)
	}
	if envCopied == 0 {
		return SubmitStagingResult{}, fmt.Errorf("%w: project contains 0 valid text-keyed plots to submit", ErrBadRequest)
	}

	seenAdmin := map[string]struct{}{}
	if _, err := streamKeyedParentToPG(ctx, tx, sqliteDB, projName+"_Admin", "staging", "admin", VP08AdminColumns, "Plot", seenAdmin, plotSet, subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.admin", err)
	}
	vegCopied, err := streamChildTableToPG(ctx, tx, sqliteDB, projName+"_Veg", "staging", "veg", VP08VegColumns, plotSet, &subID)
	if err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.veg", err)
	}
	if _, err := streamChildTableToPG(ctx, tx, sqliteDB, projName+"_Humus", "staging", "humus", VP08HumusColumns, plotSet, &subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.humus", err)
	}
	if _, err := streamChildTableToPG(ctx, tx, sqliteDB, projName+"_Mineral", "staging", "mineral", VP08MineralColumns, plotSet, &subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.mineral", err)
	}
	if _, err := streamChildTableToPG(ctx, tx, sqliteDB, projName+"_Other", "staging", "other", VP08OtherColumns, plotSet, &subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.other", err)
	}
	seenMeta := map[string]struct{}{}
	if _, err := streamKeyedParentToPG(ctx, tx, sqliteDB, projName+"_Metadata", "staging", "metadata", VP08MetadataColumns, "ProjectID", seenMeta, nil, subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.metadata", err)
	}
	if err := streamStagingAuditToPG(ctx, tx, sqliteDB, projName+"_Audit", subID, plotSet); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.audit", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return SubmitStagingResult{}, e.redactErr("commit staging upload", err)
	}

	return SubmitStagingResult{
		SubmissionID:     subID,
		ProjectName:      projName,
		ProjectID:        strings.TrimSpace(meta.ProjectID),
		SubmittedBy:      verifiedSubmitter,
		DBRole:           currentDBRole,
		Status:           "pending",
		PlotCount:        int(envCopied),
		VegRowCount:      int(vegCopied),
		UserSpeciesCount: meta.UserSpeciesManifest.RowCount,
		SourceDBSHA256:   dbSHA,
		CompliancePassed: effectiveCompliancePassed,
		SubmittedAt:      nowUTC.Format(time.RFC3339),
	}, nil
}

func countUnlistedSpeciesPG(ctx context.Context, q pgxQueryRowOrQuery, vegSpeciesUpper map[string]struct{}, manifest []CloudUserSpeciesRecord) (int, error) {
	if len(vegSpeciesUpper) == 0 || q == nil {
		return 0, nil
	}
	var hasStandards bool
	if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM standards.usys_all_specs LIMIT 1)`).Scan(&hasStandards); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return 0, nil
		}
		return 0, err
	}
	if !hasStandards {
		return 0, nil
	}

	manifestSet := make(map[string]struct{}, len(manifest))
	for _, sp := range manifest {
		if u := strings.ToUpper(strings.TrimSpace(sp.Code)); u != "" {
			manifestSet[u] = struct{}{}
		}
	}
	toCheck := make([]string, 0, len(vegSpeciesUpper))
	for code := range vegSpeciesUpper {
		if _, ok := manifestSet[code]; !ok {
			toCheck = append(toCheck, code)
		}
	}
	if len(toCheck) == 0 {
		return 0, nil
	}

	rows, err := q.Query(ctx, `
		SELECT DISTINCT UPPER(TRIM("Code"))
		FROM standards.usys_all_specs
		WHERE UPPER(TRIM("Code")) = ANY($1)
	`, toCheck)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	known := make(map[string]struct{}, len(toCheck))
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return 0, err
		}
		known[code] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	unlisted := 0
	for _, code := range toCheck {
		if _, ok := known[code]; !ok {
			unlisted++
		}
	}
	return unlisted, nil
}

func countSQLiteStagingRows(ctx context.Context, db *sql.DB, projName string, scopePlots map[string]struct{}) (int, int, error) {
	envRows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT "PlotNumber" FROM %s WHERE typeof("PlotNumber") = 'text' AND TRIM("PlotNumber") <> ''`, quotePGIdent(projName+"_Env")))
	if err != nil {
		return 0, 0, fmt.Errorf("read %s_Env plots: %w", projName, err)
	}
	defer envRows.Close()
	plots := map[string]struct{}{}
	for envRows.Next() {
		var p string
		if err := envRows.Scan(&p); err != nil {
			return 0, 0, err
		}
		if scopePlots != nil {
			if _, ok := scopePlots[p]; !ok {
				continue
			}
		}
		plots[p] = struct{}{}
	}
	if err := envRows.Err(); err != nil {
		return 0, 0, err
	}
	vegRows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT "PlotNumber" FROM %s WHERE typeof("PlotNumber") = 'text'`, quotePGIdent(projName+"_Veg")))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return len(plots), 0, nil
		}
		return 0, 0, fmt.Errorf("read %s_Veg plots: %w", projName, err)
	}
	defer vegRows.Close()
	vegCount := 0
	for vegRows.Next() {
		var p string
		if err := vegRows.Scan(&p); err != nil {
			return 0, 0, err
		}
		if _, ok := plots[p]; ok {
			vegCount++
		}
	}
	if err := vegRows.Err(); err != nil {
		return 0, 0, err
	}
	return len(plots), vegCount, nil
}

// ListStagingSubmissions lists staging queue entries ordered newest-first.
func (e *ServerExecutor) ListStagingSubmissions(ctx context.Context, actor ServerActor, filter ListSubmissionsFilter) ([]StagingSubmissionSummary, error) {
	pool, err := e.poolForActor(actor)
	if err != nil {
		return nil, err
	}
	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var clauses []string
	var args []any
	if st := strings.TrimSpace(filter.Status); st != "" {
		args = append(args, st)
		clauses = append(clauses, fmt.Sprintf("status = $%d", len(args)))
	}
	if sb := strings.TrimSpace(filter.SubmittedBy); sb != "" {
		args = append(args, sb)
		clauses = append(clauses, fmt.Sprintf("submitted_by = $%d", len(args)))
	}
	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = "WHERE " + strings.Join(clauses, " AND ")
	}
	args = append(args, limit)
	query := fmt.Sprintf(`
		SELECT
			submission_id::text, project_name, COALESCE(project_id, ''),
			submitted_by, db_role, submitted_at, status,
			plot_count, veg_row_count, source_db_sha256, compliance_passed,
			COALESCE((user_species_manifest->>'rowCount')::int, 0),
			COALESCE(jsonb_array_length(lump_rows), 0),
			COALESCE(jsonb_array_length(su_rows), 0),
			COALESCE(submitter_notes, ''), COALESCE(base_snapshot_tag, ''),
			COALESCE(reviewer_notes, ''), COALESCE(reviewed_by, ''),
			reviewed_at, COALESCE(merged_tx_id::text, '')
		FROM staging.submissions
		%s
		ORDER BY submitted_at DESC
		LIMIT $%d
	`, whereSQL, len(args))

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, e.redactErr("list staging submissions", err)
	}
	defer rows.Close()

	out := []StagingSubmissionSummary{}
	for rows.Next() {
		var item StagingSubmissionSummary
		var subAt time.Time
		var revAt *time.Time
		if err := rows.Scan(
			&item.SubmissionID, &item.ProjectName, &item.ProjectID,
			&item.SubmittedBy, &item.DBRole, &subAt, &item.Status,
			&item.PlotCount, &item.VegRowCount, &item.SourceDBSHA256, &item.CompliancePassed,
			&item.UserSpeciesCount, &item.LumpRowCount, &item.SURowCount,
			&item.SubmitterNotes, &item.BaseSnapshotTag,
			&item.ReviewerNotes, &item.ReviewedBy,
			&revAt, &item.MergedTxID,
		); err != nil {
			return nil, e.redactErr("scan staging submission row", err)
		}
		item.SubmittedAt = subAt.UTC().Format(time.RFC3339)
		if revAt != nil {
			item.ReviewedAt = revAt.UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	return out, e.redactErr("iterate staging submissions", rows.Err())
}

// GetStagingSubmissionDetail returns full review payload and provisional species diffs.
func (e *ServerExecutor) GetStagingSubmissionDetail(ctx context.Context, actor ServerActor, submissionID string) (StagingSubmissionDetail, error) {
	subID := strings.TrimSpace(submissionID)
	if _, err := uuid.Parse(subID); err != nil {
		return StagingSubmissionDetail{}, fmt.Errorf("%w: submissionId must be a valid UUID", ErrBadRequest)
	}
	pool, err := e.poolForActor(actor)
	if err != nil {
		return StagingSubmissionDetail{}, err
	}

	var detail StagingSubmissionDetail
	var subAt time.Time
	var revAt *time.Time
	var compRaw, manifestRaw, lumpRaw, suRaw []byte
	err = pool.QueryRow(ctx, `
		SELECT
			submission_id::text, project_name, COALESCE(project_id, ''),
			submitted_by, db_role, submitted_at, status,
			plot_count, veg_row_count, source_db_sha256, compliance_passed,
			COALESCE(submitter_notes, ''), COALESCE(base_snapshot_tag, ''),
			COALESCE(reviewer_notes, ''), COALESCE(reviewed_by, ''),
			reviewed_at, COALESCE(merged_tx_id::text, ''),
			compliance_report::text, user_species_manifest::text,
			lump_rows::text, su_rows::text
		FROM staging.submissions
		WHERE submission_id = $1
	`, subID).Scan(
		&detail.Summary.SubmissionID, &detail.Summary.ProjectName, &detail.Summary.ProjectID,
		&detail.Summary.SubmittedBy, &detail.Summary.DBRole, &subAt, &detail.Summary.Status,
		&detail.Summary.PlotCount, &detail.Summary.VegRowCount, &detail.Summary.SourceDBSHA256, &detail.Summary.CompliancePassed,
		&detail.Summary.SubmitterNotes, &detail.Summary.BaseSnapshotTag,
		&detail.Summary.ReviewerNotes, &detail.Summary.ReviewedBy,
		&revAt, &detail.Summary.MergedTxID,
		&compRaw, &manifestRaw, &lumpRaw, &suRaw,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StagingSubmissionDetail{}, fmt.Errorf("%w: staging submission %s not found", ErrNotFound, subID)
		}
		return StagingSubmissionDetail{}, e.redactErr("get staging submission detail", err)
	}
	detail.Summary.SubmittedAt = subAt.UTC().Format(time.RFC3339)
	if revAt != nil {
		detail.Summary.ReviewedAt = revAt.UTC().Format(time.RFC3339)
	}
	detail.ComplianceReport = json.RawMessage(compRaw)
	_ = json.Unmarshal(manifestRaw, &detail.UserSpeciesManifest)
	if detail.UserSpeciesManifest.Species == nil {
		detail.UserSpeciesManifest.Species = []CloudUserSpeciesRecord{}
	}
	_ = json.Unmarshal(lumpRaw, &detail.LumpRows)
	if detail.LumpRows == nil {
		detail.LumpRows = []StagingLumpRow{}
	}
	_ = json.Unmarshal(suRaw, &detail.SURows)
	if detail.SURows == nil {
		detail.SURows = []StagingSURow{}
	}
	detail.Summary.UserSpeciesCount = len(detail.UserSpeciesManifest.Species)
	detail.Summary.LumpRowCount = len(detail.LumpRows)
	detail.Summary.SURowCount = len(detail.SURows)

	diffs, err := resolveProvisionalSpeciesDiffs(ctx, pool, detail.UserSpeciesManifest.Species)
	if err != nil {
		return StagingSubmissionDetail{}, e.redactErr("resolve provisional species diffs", err)
	}
	detail.ProvisionalSpeciesDiffs = diffs
	return detail, nil
}

// PreviewStagingMerge computes an indexed 3-way diff preview (Custodian only).
func (e *ServerExecutor) PreviewStagingMerge(ctx context.Context, actor ServerActor, req StagingMergePreviewRequest) (StagingMergePreview, error) {
	if !actor.IsCustodian() {
		return StagingMergePreview{}, fmt.Errorf("%w: custodian access required to preview 3-way merge", ErrForbidden)
	}
	subID := strings.TrimSpace(req.SubmissionID)
	if _, err := uuid.Parse(subID); err != nil {
		return StagingMergePreview{}, fmt.Errorf("%w: submissionId must be a valid UUID", ErrBadRequest)
	}
	pool, err := e.requireCustodianPool()
	if err != nil {
		return StagingMergePreview{}, err
	}
	preview, _, _, _, err := buildStagingMergePreviewOnQueryer(ctx, pool, subID, req.BaseDBPath, req.BaseProject)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			return StagingMergePreview{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		return StagingMergePreview{}, e.redactErr("preview staging-to-BECMaster merge", err)
	}
	// Never echo server temp filesystem path back to HTTP clients.
	preview.BaseDBPath = ""
	return preview, nil
}

// ExecuteStagingMerge commits selective staging -> becmaster changes inside SERIALIZABLE transaction (Custodian only).
func (e *ServerExecutor) ExecuteStagingMerge(ctx context.Context, actor ServerActor, req StagingMergeExecuteRequest) (StagingMergeResult, error) {
	if !actor.IsCustodian() {
		return StagingMergeResult{}, fmt.Errorf("%w: custodian access required to merge into BECMaster", ErrForbidden)
	}
	subID, defaultRes, err := validateStagingMergeRequest(req)
	if err != nil {
		return StagingMergeResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	resolveChoice := buildCloudMergeChoiceResolver(req, defaultRes)

	conn, closeConn, err := e.openDedicatedCustodianConn(ctx)
	if err != nil {
		return StagingMergeResult{}, err
	}
	defer closeConn()

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return StagingMergeResult{}, e.redactErr("begin SERIALIZABLE merge transaction", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	verifiedActor := actor.AuditLabel()
	lockedActor, err := lockPendingStagingSubmission(ctx, tx, subID, verifiedActor, e.redactCreds)
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "not found") {
			return StagingMergeResult{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		if strings.Contains(low, "only 'pending'") {
			return StagingMergeResult{}, fmt.Errorf("%w: %v", ErrConflict, err)
		}
		return StagingMergeResult{}, err
	}

	preview, srcSnap, tgtSnap, srcSHA, err := buildStagingMergePreviewOnQueryer(ctx, tx, subID, req.BaseDBPath, req.BaseProject)
	if err != nil {
		return StagingMergeResult{}, e.redactErr("re-verify merge preview inside SERIALIZABLE transaction", err)
	}
	if preview.PreviewDigest != strings.TrimSpace(req.ExpectedPreviewDigest) {
		return StagingMergeResult{}, fmt.Errorf("%w: staging or BECMaster plots changed since preview; re-run merge preview before merging", ErrConflict)
	}

	exec := &cloudStagingMergeExecutor{
		ctx:                ctx,
		tx:                 tx,
		creds:              e.redactCreds,
		req:                req,
		subID:              subID,
		actor:              lockedActor,
		mergeTxID:          uuid.NewString(),
		nowEditStr:         time.Now().UTC().Format("2006-01-02 15:04:05"),
		nowUTC:             time.Now().UTC(),
		preview:            preview,
		srcSnap:            srcSnap,
		tgtSnap:            tgtSnap,
		srcSHA:             srcSHA,
		resolveChoice:      resolveChoice,
		allocatedIDs:       []int64{},
		reservedDeletedIDs: []int64{},
	}

	res, err := exec.executeAndCommit()
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "40001" {
			return StagingMergeResult{}, fmt.Errorf("%w: concurrent custodian update detected (SQLSTATE 40001); re-run merge preview and retry", ErrConflict)
		}
		if strings.Contains(err.Error(), "40001") || strings.Contains(strings.ToLower(err.Error()), "could not serialize") {
			return StagingMergeResult{}, fmt.Errorf("%w: concurrent custodian update detected; re-run merge preview and retry", ErrConflict)
		}
		return StagingMergeResult{}, err
	}
	return res, nil
}

// RejectStagingSubmission marks a pending submission rejected.
// Contributors may withdraw/reject ONLY their own pending submissions; Custodians may reject any.
func (e *ServerExecutor) RejectStagingSubmission(ctx context.Context, actor ServerActor, req RejectSubmissionRequest) (StagingSubmissionSummary, error) {
	if !actor.CanSubmitStaging() {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: contributor or custodian role is required to reject submissions", ErrForbidden)
	}
	subID := strings.TrimSpace(req.SubmissionID)
	if _, err := uuid.Parse(subID); err != nil {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: submissionId must be a valid UUID", ErrBadRequest)
	}
	notes := strings.TrimSpace(req.ReviewerNotes)
	if notes == "" {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: reviewerNotes are required when rejecting a staging submission", ErrBadRequest)
	}

	// Updating staging.submissions requires custodian PG privileges (bec_contributor is INSERT/SELECT-only),
	// so server enforces ownership/custodian RBAC strictly BEFORE issuing the UPDATE.
	pool, err := e.requireCustodianPool()
	if err != nil {
		return StagingSubmissionSummary{}, err
	}

	var curStatus, submittedBy string
	err = pool.QueryRow(ctx, `SELECT status, submitted_by FROM staging.submissions WHERE submission_id = $1`, subID).Scan(&curStatus, &submittedBy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StagingSubmissionSummary{}, fmt.Errorf("%w: staging submission %s not found", ErrNotFound, subID)
		}
		return StagingSubmissionSummary{}, e.redactErr("lookup staging submission", err)
	}
	if !actor.IsCustodian() && !submissionOwnedByActor(submittedBy, actor) {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: contributors may only reject or withdraw their own staging submissions", ErrForbidden)
	}
	if curStatus != "pending" {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: staging submission %s is in %q status (only 'pending' submissions can be rejected)", ErrConflict, subID, curStatus)
	}

	nowUTC := time.Now().UTC()
	reviewer := actor.AuditLabel()
	tag, err := pool.Exec(ctx, `
		UPDATE staging.submissions
		SET status = 'rejected',
		    reviewer_notes = $2,
		    reviewed_by = $3,
		    reviewed_at = $4
		WHERE submission_id = $1 AND status = 'pending'
	`, subID, notes, reviewer, nowUTC)
	if err != nil {
		return StagingSubmissionSummary{}, e.redactErr("reject staging submission", err)
	}
	if tag.RowsAffected() == 0 {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: staging submission %s is no longer pending", ErrConflict, subID)
	}

	detail, dErr := e.GetStagingSubmissionDetail(ctx, actor, subID)
	if dErr == nil {
		return detail.Summary, nil
	}
	return StagingSubmissionSummary{
		SubmissionID:  subID,
		Status:        "rejected",
		ReviewerNotes: notes,
		ReviewedBy:    reviewer,
		ReviewedAt:    nowUTC.Format(time.RFC3339),
	}, nil
}

func submissionOwnedByActor(submittedBy string, actor ServerActor) bool {
	sub := strings.ToLower(strings.TrimSpace(submittedBy))
	email := strings.ToLower(strings.TrimSpace(actor.Email))
	if sub == "" || email == "" {
		return false
	}
	if sub == email {
		return true
	}
	return strings.Contains(sub, "<"+email+">")
}

// ListSnapshots lists dated BECMaster snapshot records newest-first.
func (e *ServerExecutor) ListSnapshots(ctx context.Context, limit int) ([]SnapshotRecord, error) {
	if e.contribPool == nil {
		return nil, errors.New("PostgreSQL pool is unavailable")
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := e.contribPool.Query(ctx, `
		SELECT snapshot_tag, created_at, created_by, plot_count, veg_count,
		       bec_version, taxonomy_version, manifest_sha256, COALESCE(notes, '')
		FROM becmaster.snapshots
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, e.redactErr("list becmaster.snapshots", err)
	}
	defer rows.Close()

	out := []SnapshotRecord{}
	for rows.Next() {
		var r SnapshotRecord
		var ts time.Time
		if err := rows.Scan(&r.SnapshotTag, &ts, &r.CreatedBy, &r.PlotCount, &r.VegCount, &r.BECVersion, &r.TaxonomyVersion, &r.ManifestSHA256, &r.Notes); err != nil {
			return nil, e.redactErr("scan becmaster.snapshots row", err)
		}
		r.CreatedAt = ts.UTC().Format(time.RFC3339)
		out = append(out, r)
	}
	return out, e.redactErr("iterate becmaster.snapshots", rows.Err())
}

func parseSnapshotZoneFilter(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return cleanTokens(strings.Split(raw, ","))
}

// CreateSnapshot records a dated snapshot in becmaster.snapshots (Custodian only).
// Local .sqlite/.rds/.gpkg/.csv export bundles are built client-side from /api/cloud/v1/subset/pull.
func (e *ServerExecutor) CreateSnapshot(ctx context.Context, actor ServerActor, req CreateSnapshotRequest) (SnapshotRecord, error) {
	if !actor.IsCustodian() {
		return SnapshotRecord{}, fmt.Errorf("%w: custodian access required to create snapshots", ErrForbidden)
	}
	tag, err := validateSnapshotTag(req.SnapshotTag)
	if err != nil {
		return SnapshotRecord{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	pool, err := e.requireCustodianPool()
	if err != nil {
		return SnapshotRecord{}, err
	}

	zones := parseSnapshotZoneFilter(req.ZoneFilter)
	var plotCount int
	var vegCount int64
	var tailHash string
	if len(zones) > 0 {
		if err := pool.QueryRow(ctx, `
			SELECT
				(SELECT COUNT(*) FROM becmaster.env WHERE "Zone" = ANY($1)),
				(SELECT COUNT(*) FROM becmaster.veg v WHERE v."PlotNumber" IN (SELECT "PlotNumber" FROM becmaster.env WHERE "Zone" = ANY($1))),
				COALESCE((SELECT row_hash FROM becmaster.audit ORDER BY audit_seq DESC LIMIT 1), $2)
		`, zones, GenesisAuditHash).Scan(&plotCount, &vegCount, &tailHash); err != nil {
			return SnapshotRecord{}, e.redactErr("read filtered BECMaster snapshot counts", err)
		}
	} else {
		if err := pool.QueryRow(ctx, `
			SELECT
				(SELECT COUNT(*) FROM becmaster.env),
				(SELECT COUNT(*) FROM becmaster.veg),
				COALESCE((SELECT row_hash FROM becmaster.audit ORDER BY audit_seq DESC LIMIT 1), $1)
		`, GenesisAuditHash).Scan(&plotCount, &vegCount, &tailHash); err != nil {
			return SnapshotRecord{}, e.redactErr("read BECMaster snapshot counts", err)
		}
	}

	becVer, taxVer := readBundledStandardsVersions()
	_ = pool.QueryRow(ctx, `
		SELECT bec_version, taxonomy_version FROM standards.library_releases
		WHERE is_current = TRUE ORDER BY published_at DESC LIMIT 1
	`).Scan(&becVer, &taxVer)

	maskedSensitive := 0
	if !req.IncludeSensitiveCoordinates {
		// Default public snapshot metadata reports how many plots require RedBlueList masking.
		var hasSppAttr bool
		if qErr := pool.QueryRow(ctx, `SELECT to_regclass('standards.usys_spp_attributes') IS NOT NULL`).Scan(&hasSppAttr); qErr == nil && hasSppAttr {
			if len(zones) > 0 {
				_ = pool.QueryRow(ctx, `
					SELECT COUNT(DISTINCT v."PlotNumber")
					FROM becmaster.veg v
					INNER JOIN becmaster.env e ON e."PlotNumber" = v."PlotNumber"
					INNER JOIN standards.usys_spp_attributes a ON UPPER(TRIM(v."Species")) = UPPER(TRIM(a."Code"))
					WHERE e."Zone" = ANY($1)
					  AND COALESCE(UPPER(TRIM(a."Codetype")), '') <> 'S'
					  AND UPPER(TRIM(COALESCE(a."RedBlueList", ''))) IN ('R', 'B', 'RED', 'BLUE')
				`, zones).Scan(&maskedSensitive)
			} else {
				_ = pool.QueryRow(ctx, `
					SELECT COUNT(DISTINCT v."PlotNumber")
					FROM becmaster.veg v
					INNER JOIN standards.usys_spp_attributes a ON UPPER(TRIM(v."Species")) = UPPER(TRIM(a."Code"))
					WHERE COALESCE(UPPER(TRIM(a."Codetype")), '') <> 'S'
					  AND UPPER(TRIM(COALESCE(a."RedBlueList", ''))) IN ('R', 'B', 'RED', 'BLUE')
				`).Scan(&maskedSensitive)
			}
		}
	}

	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d|%s|%s|%s", tag, plotCount, vegCount, becVer, taxVer, tailHash)))
	manifestSHA := hex.EncodeToString(sum[:])

	nowUTC := time.Now().UTC()
	var notesPtr *string
	if n := strings.TrimSpace(req.Notes); n != "" {
		notesPtr = &n
	}
	createdBy := actor.AuditLabel()
	if _, err := pool.Exec(ctx, `
		INSERT INTO becmaster.snapshots (
			snapshot_tag, created_at, created_by, plot_count, veg_count,
			bec_version, taxonomy_version, manifest_sha256, notes
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (snapshot_tag) DO UPDATE SET
			created_at = EXCLUDED.created_at,
			created_by = EXCLUDED.created_by,
			plot_count = EXCLUDED.plot_count,
			veg_count = EXCLUDED.veg_count,
			bec_version = EXCLUDED.bec_version,
			taxonomy_version = EXCLUDED.taxonomy_version,
			manifest_sha256 = EXCLUDED.manifest_sha256,
			notes = EXCLUDED.notes
	`, tag, nowUTC, createdBy, plotCount, vegCount, becVer, taxVer, manifestSHA, notesPtr); err != nil {
		return SnapshotRecord{}, e.redactErr("insert becmaster.snapshots", err)
	}

	return SnapshotRecord{
		SnapshotTag:          tag,
		CreatedAt:            nowUTC.Format(time.RFC3339),
		CreatedBy:            createdBy,
		PlotCount:            plotCount,
		VegCount:             vegCount,
		BECVersion:           becVer,
		TaxonomyVersion:      taxVer,
		ManifestSHA256:       manifestSHA,
		Notes:                strings.TrimSpace(req.Notes),
		MaskedSensitivePlots: maskedSensitive,
	}, nil
}

// ListDownloadLog returns download audit entries (Custodian only).
func (e *ServerExecutor) ListDownloadLog(ctx context.Context, actor ServerActor, limit int) ([]DownloadLogEntry, error) {
	if !actor.IsCustodian() {
		return nil, fmt.Errorf("%w: custodian access required to inspect download log", ErrForbidden)
	}
	pool, err := e.requireCustodianPool()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := pool.Query(ctx, `
		SELECT id, downloaded_at, actor, role_tier, filter_json::text, format, plot_count
		FROM becmaster.download_log
		ORDER BY id DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, e.redactErr("list becmaster.download_log", err)
	}
	defer rows.Close()

	out := []DownloadLogEntry{}
	for rows.Next() {
		var entry DownloadLogEntry
		var ts time.Time
		var rawFilter string
		if err := rows.Scan(&entry.ID, &ts, &entry.Actor, &entry.RoleTier, &rawFilter, &entry.Format, &entry.PlotCount); err != nil {
			return nil, e.redactErr("scan becmaster.download_log row", err)
		}
		entry.DownloadedAt = ts.UTC().Format(time.RFC3339)
		entry.FilterJSON = json.RawMessage(rawFilter)
		out = append(out, entry)
	}
	return out, e.redactErr("iterate becmaster.download_log", rows.Err())
}

// VerifyAuditChain verifies the SHA-256 hash chain in becmaster.audit (Custodian only).
func (e *ServerExecutor) VerifyAuditChain(ctx context.Context, actor ServerActor, limit int) (AuditChainVerification, error) {
	if !actor.IsCustodian() {
		return AuditChainVerification{}, fmt.Errorf("%w: custodian access required to verify full audit chain", ErrForbidden)
	}
	if limit < 0 {
		return AuditChainVerification{}, fmt.Errorf("%w: audit limit must be >= 0", ErrBadRequest)
	}
	pool, err := e.requireCustodianPool()
	if err != nil {
		return AuditChainVerification{}, err
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return AuditChainVerification{}, e.redactErr("begin audit chain verification tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return verifyAuditChainWithStore(ctx, pgAuditChainStore{tx: tx}, e.redactCreds, limit, defaultAuditVerifyBatchSize)
}

// BootstrapSchemas applies idempotent BECMaster/Staging/Standards schema migrations (Custodian only).
func (e *ServerExecutor) BootstrapSchemas(ctx context.Context, actor ServerActor) (SchemaBootstrapResult, error) {
	if !actor.IsCustodian() {
		return SchemaBootstrapResult{}, fmt.Errorf("%w: custodian access required to bootstrap schemas", ErrForbidden)
	}
	conn, closeConn, err := e.openDedicatedCustodianConn(ctx)
	if err != nil {
		return SchemaBootstrapResult{}, err
	}
	defer closeConn()

	contribRole := ""
	if e.contribCfg != nil {
		contribRole = e.contribCfg.User
	}
	custodianRole := ""
	if e.custodianCfg != nil {
		custodianRole = e.custodianCfg.User
	}
	res, err := bootstrapSchemasOnConn(ctx, conn, contribRole, custodianRole)
	if err != nil {
		return SchemaBootstrapResult{}, e.redactErr("bootstrap cloud schemas", err)
	}
	return res, nil
}

// SeedBaseline streams an uploaded VP08 SQLite project into becmaster.* via pgx.CopyFrom (Custodian only).
func (e *ServerExecutor) SeedBaseline(ctx context.Context, actor ServerActor, req SeedBaselineRequest) (SeedBaselineResult, error) {
	if !actor.IsCustodian() {
		return SeedBaselineResult{}, fmt.Errorf("%w: custodian access required to seed BECMaster baseline", ErrForbidden)
	}
	t0 := time.Now()
	resolvedPath, project, err := resolveProjectInSQLiteFile(ctx, req.SourceDBPath, req.SourceProject)
	if err != nil {
		return SeedBaselineResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	srcSHA, err := streamFileSHA256Hex(resolvedPath)
	if err != nil {
		return SeedBaselineResult{}, fmt.Errorf("hash source SQLite database: %w", err)
	}
	snapshotTag := strings.TrimSpace(req.SnapshotTag)
	if snapshotTag == "" {
		snapshotTag = "BECMaster_v13_Baseline"
	}
	if _, err := validateSnapshotTag(snapshotTag); err != nil {
		return SeedBaselineResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}

	sqliteDB, err := sqlutil.OpenReadOnlyContext(ctx, resolvedPath)
	if err != nil {
		return SeedBaselineResult{}, fmt.Errorf("%w: open source SQLite database: %v", ErrBadRequest, err)
	}
	defer sqliteDB.Close()

	conn, closeConn, err := e.openDedicatedCustodianConn(ctx)
	if err != nil {
		return SeedBaselineResult{}, err
	}
	defer closeConn()

	tx, err := conn.Begin(ctx)
	if err != nil {
		return SeedBaselineResult{}, e.redactErr("begin BECMaster seed transaction", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if req.ReplaceExisting {
		if _, err := tx.Exec(ctx, `
			TRUNCATE TABLE
				becmaster.env, becmaster.admin, becmaster.veg,
				becmaster.humus, becmaster.mineral, becmaster.other,
				becmaster.metadata, becmaster.audit
			RESTART IDENTITY CASCADE
		`); err != nil {
			return SeedBaselineResult{}, e.redactErr("truncate existing becmaster baseline", err)
		}
	}

	plotSet := make(map[string]struct{}, 72000)
	envCount, err := streamKeyedParentToPG(ctx, tx, sqliteDB, project+"_Env", "becmaster", "env", VP08EnvColumns, "PlotNumber", plotSet, nil)
	if err != nil {
		return SeedBaselineResult{}, e.redactErr("seed becmaster.env", err)
	}
	seenAdmin := make(map[string]struct{}, len(plotSet))
	adminCount, err := streamKeyedParentToPG(ctx, tx, sqliteDB, project+"_Admin", "becmaster", "admin", VP08AdminColumns, "Plot", seenAdmin, plotSet)
	if err != nil {
		return SeedBaselineResult{}, e.redactErr("seed becmaster.admin", err)
	}
	vegCount, err := streamChildTableToPG(ctx, tx, sqliteDB, project+"_Veg", "becmaster", "veg", VP08VegColumns, plotSet, nil)
	if err != nil {
		return SeedBaselineResult{}, e.redactErr("seed becmaster.veg", err)
	}
	humusCount, err := streamChildTableToPG(ctx, tx, sqliteDB, project+"_Humus", "becmaster", "humus", VP08HumusColumns, plotSet, nil)
	if err != nil {
		return SeedBaselineResult{}, e.redactErr("seed becmaster.humus", err)
	}
	mineralCount, err := streamChildTableToPG(ctx, tx, sqliteDB, project+"_Mineral", "becmaster", "mineral", VP08MineralColumns, plotSet, nil)
	if err != nil {
		return SeedBaselineResult{}, e.redactErr("seed becmaster.mineral", err)
	}
	otherCount, err := streamChildTableToPG(ctx, tx, sqliteDB, project+"_Other", "becmaster", "other", VP08OtherColumns, plotSet, nil)
	if err != nil {
		return SeedBaselineResult{}, e.redactErr("seed becmaster.other", err)
	}

	cmdTag, err := tx.Exec(ctx, `
		INSERT INTO becmaster.child_identity (child_table, id)
		SELECT 'veg', "ID" FROM becmaster.veg WHERE "ID" IS NOT NULL
		UNION ALL
		SELECT 'humus', "ID" FROM becmaster.humus WHERE "ID" IS NOT NULL
		UNION ALL
		SELECT 'mineral', "ID" FROM becmaster.mineral WHERE "ID" IS NOT NULL
		UNION ALL
		SELECT 'other', "ID" FROM becmaster.other WHERE "ID" IS NOT NULL
		ON CONFLICT (child_table, id) DO NOTHING
	`)
	if err != nil {
		return SeedBaselineResult{}, e.redactErr("seed becmaster.child_identity", err)
	}
	childIdentityRows := cmdTag.RowsAffected()

	if err := copySQLiteRetiredChildIdentities(ctx, tx, sqliteDB, project); err != nil {
		return SeedBaselineResult{}, e.redactErr("seed retired child identities", err)
	}
	for _, childTbl := range []string{"veg", "humus", "mineral", "other"} {
		if _, err := tx.Exec(ctx, `
			INSERT INTO becmaster.child_identity_watermark (child_table, max_id)
			VALUES ($1, COALESCE((SELECT GREATEST(MAX(id), 0) FROM becmaster.child_identity WHERE child_table = $1), 0))
			ON CONFLICT (child_table) DO UPDATE SET
				max_id = GREATEST(becmaster.child_identity_watermark.max_id, EXCLUDED.max_id)
		`, childTbl); err != nil {
			return SeedBaselineResult{}, e.redactErr("seed child_identity_watermark", err)
		}
	}

	seenMeta := make(map[string]struct{}, 128)
	metaCount, err := streamKeyedParentToPG(ctx, tx, sqliteDB, project+"_Metadata", "becmaster", "metadata", VP08MetadataColumns, "ProjectID", seenMeta, nil)
	if err != nil {
		return SeedBaselineResult{}, e.redactErr("seed becmaster.metadata", err)
	}

	tailHash := GenesisAuditHash
	_ = tx.QueryRow(ctx, `SELECT row_hash FROM becmaster.audit ORDER BY audit_seq DESC LIMIT 1`).Scan(&tailHash)
	var auditCount int64
	if !req.SkipAudit {
		auditCount, tailHash, err = streamMasterAuditToPG(ctx, tx, sqliteDB, project+"_Audit", tailHash)
		if err != nil {
			return SeedBaselineResult{}, e.redactErr("seed becmaster.audit", err)
		}
	}

	becVer, taxVer := readBundledStandardsVersions()
	_ = tx.QueryRow(ctx, `
		SELECT bec_version, taxonomy_version FROM standards.library_releases
		WHERE is_current = TRUE ORDER BY published_at DESC LIMIT 1
	`).Scan(&becVer, &taxVer)

	nowUTC := time.Now().UTC()
	var notesPtr *string
	if n := strings.TrimSpace(req.Notes); n != "" {
		notesPtr = &n
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO becmaster.snapshots (
			snapshot_tag, created_at, created_by, plot_count, veg_count,
			bec_version, taxonomy_version, manifest_sha256, notes
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (snapshot_tag) DO UPDATE SET
			created_at = EXCLUDED.created_at,
			created_by = EXCLUDED.created_by,
			plot_count = EXCLUDED.plot_count,
			veg_count = EXCLUDED.veg_count,
			bec_version = EXCLUDED.bec_version,
			taxonomy_version = EXCLUDED.taxonomy_version,
			manifest_sha256 = EXCLUDED.manifest_sha256,
			notes = EXCLUDED.notes
	`, snapshotTag, nowUTC, actor.AuditLabel(), int(envCount), vegCount, becVer, taxVer, srcSHA, notesPtr); err != nil {
		return SeedBaselineResult{}, e.redactErr("record baseline snapshot", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return SeedBaselineResult{}, e.redactErr("commit BECMaster baseline", err)
	}
	_, _ = conn.Exec(ctx, `ANALYZE becmaster.env, becmaster.admin, becmaster.veg, becmaster.humus, becmaster.mineral, becmaster.other`)

	return SeedBaselineResult{
		SourceProject:     project,
		SourceSHA256:      srcSHA,
		SnapshotTag:       snapshotTag,
		PlotCount:         int(envCount),
		AdminCount:        int(adminCount),
		VegCount:          vegCount,
		HumusCount:        humusCount,
		MineralCount:      mineralCount,
		OtherCount:        otherCount,
		MetadataCount:     int(metaCount),
		AuditCount:        auditCount,
		ChildIdentityRows: childIdentityRows,
		TailAuditHash:     tailHash,
		ElapsedMs:         time.Since(t0).Milliseconds(),
		SeededAt:          nowUTC.Format(time.RFC3339),
		TableCounts: map[string]int64{
			"env":      envCount,
			"admin":    adminCount,
			"veg":      vegCount,
			"humus":    humusCount,
			"mineral":  mineralCount,
			"other":    otherCount,
			"metadata": metaCount,
			"audit":    auditCount,
		},
	}, nil
}

func buildSubsetWhereClauseWithAlias(filter SubsetFilter, hasPostGISGeom bool, alias string, hasLimit bool) (string, []any, error) {
	zones := cleanTokens(filter.Zones)
	subzones := cleanTokens(filter.SubZones)
	projectIDs := cleanTokens(filter.ProjectIDs)
	plots := cleanTokens(filter.PlotNumbers)

	if len(filter.BBox) != 0 && len(filter.BBox) != 4 {
		return "", nil, errors.New("bbox filter must contain exactly 4 numbers [minLon, minLat, maxLon, maxLat]")
	}
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}

	var clauses []string
	var args []any
	nextArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if len(zones) > 0 {
		clauses = append(clauses, fmt.Sprintf(`%s"Zone" = ANY(%s)`, prefix, nextArg(zones)))
	}
	if len(subzones) > 0 {
		clauses = append(clauses, fmt.Sprintf(`%s"SubZone" = ANY(%s)`, prefix, nextArg(subzones)))
	}
	if len(projectIDs) > 0 {
		clauses = append(clauses, fmt.Sprintf(`%s"ProjectID" = ANY(%s)`, prefix, nextArg(projectIDs)))
	}
	if len(plots) > 0 {
		clauses = append(clauses, fmt.Sprintf(`%s"PlotNumber" = ANY(%s)`, prefix, nextArg(plots)))
	}
	if len(filter.BBox) == 4 {
		minLon, minLat, maxLon, maxLat := filter.BBox[0], filter.BBox[1], filter.BBox[2], filter.BBox[3]
		for _, f := range filter.BBox {
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return "", nil, errors.New("bbox coordinates must be finite numbers")
			}
		}
		if minLon > maxLon || minLat > maxLat {
			return "", nil, errors.New("bbox requires minLon <= maxLon and minLat <= maxLat")
		}
		pMinLon := nextArg(minLon)
		pMinLat := nextArg(minLat)
		pMaxLon := nextArg(maxLon)
		pMaxLat := nextArg(maxLat)
		if hasPostGISGeom {
			clauses = append(clauses, fmt.Sprintf(
				`(%sgeom && public.ST_MakeEnvelope(%s, %s, %s, %s, 4326) AND %s"Longitude" BETWEEN %s AND %s AND %s"Latitude" BETWEEN %s AND %s)`,
				prefix, pMinLon, pMinLat, pMaxLon, pMaxLat, prefix, pMinLon, pMaxLon, prefix, pMinLat, pMaxLat,
			))
		} else {
			clauses = append(clauses, fmt.Sprintf(
				`(%s"Longitude" BETWEEN %s AND %s AND %s"Latitude" BETWEEN %s AND %s)`,
				prefix, pMinLon, pMaxLon, prefix, pMinLat, pMaxLat,
			))
		}
	}
	if filter.Limit < 0 {
		return "", nil, errors.New("subset limit must be >= 0")
	}
	if len(clauses) == 0 && !filter.AllowFullCheckout && !hasLimit {
		return "", nil, errors.New("specify at least one regional filter (Zone, Subzone, Project ID, Plot Number, or Bounding Box), a positive limit, or enable full checkout")
	}
	if len(clauses) == 0 {
		return "", args, nil
	}
	return "WHERE " + strings.Join(clauses, " AND "), args, nil
}

func columnSpecJSONType(col ColumnSpec) string {
	if col.IsAccessBool {
		return "bool"
	}
	pgt := strings.ToUpper(strings.TrimSpace(col.PGType))
	switch {
	case strings.Contains(pgt, "INT"):
		return "int"
	case strings.Contains(pgt, "DOUBLE") || strings.Contains(pgt, "REAL") || strings.Contains(pgt, "FLOAT") || strings.Contains(pgt, "NUMERIC"):
		return "float"
	default:
		return "text"
	}
}

func normalizePGValueForJSON(col ColumnSpec, raw any) any {
	val := CanonicalizePGToSQLite(col, raw)
	return normalizeJSONScalar(val)
}

func normalizeJSONScalar(raw any) any {
	switch v := raw.(type) {
	case nil:
		return nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
		return v
	case float32:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		return f
	case []byte:
		return string(v)
	case time.Time:
		return v.UTC().Format(time.RFC3339)
	default:
		return v
	}
}
