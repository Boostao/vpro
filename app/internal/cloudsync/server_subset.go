package cloudsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/resources"
	"github.com/jackc/pgx/v5"
)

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
