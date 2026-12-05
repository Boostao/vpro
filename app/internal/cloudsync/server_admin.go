package cloudsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/jackc/pgx/v5"
)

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
