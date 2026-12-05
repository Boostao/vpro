package cloudsync

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/resources"
	"github.com/jackc/pgx/v5"
)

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
