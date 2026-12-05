package cloudsync

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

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
