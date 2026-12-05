package cloudsync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/jackc/pgx/v5"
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
