package cloudsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/jackc/pgx/v5/pgconn"
)

type sqliteQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// validateVP08SQLiteLayer1Compliance executes fail-closed VP08 Layer-1 structural, UTF-16 bound,
// SINGLE cover narrowing, and LMH25 soil depth-sign compliance checks directly against a VP08
// SQLite project (either attached under schemaPrefix=`"project".` or standalone with schemaPrefix="").
// Returns the structural/bounds result plus the uppercase set of distinct referenced vegetation species.
func validateVP08SQLiteLayer1Compliance(
	ctx context.Context,
	q sqliteQueryer,
	schemaPrefix string,
	proj string,
	scopePlots map[string]struct{},
) (ComplianceGateResult, map[string]struct{}, error) {
	var envAdminMismatch, orphans, boundsErrs int
	referencedSpeciesUpper := map[string]struct{}{}
	tbl := func(suffix string) string {
		return schemaPrefix + quotePGIdent(proj+"_"+suffix)
	}
	fail := func(step string, err error) (ComplianceGateResult, map[string]struct{}, error) {
		return ComplianceGateResult{}, nil, fmt.Errorf("compliance check (%s) could not complete: %w", step, err)
	}

	// 1 & 2. Env <-> Admin 1:1 completeness and orphan child rows.
	if scopePlots == nil {
		if err := q.QueryRowContext(ctx, fmt.Sprintf(`
			SELECT (
				SELECT COUNT(*) FROM %s e
				WHERE typeof(e."PlotNumber")='text' AND NOT EXISTS (
					SELECT 1 FROM %s a WHERE typeof(a."Plot")='text' AND CAST(a."Plot" AS BLOB)=CAST(e."PlotNumber" AS BLOB)
				)
			) + (
				SELECT COUNT(*) FROM %s a
				WHERE typeof(a."Plot")='text' AND NOT EXISTS (
					SELECT 1 FROM %s e WHERE typeof(e."PlotNumber")='text' AND CAST(e."PlotNumber" AS BLOB)=CAST(a."Plot" AS BLOB)
				)
			)
		`, tbl("Env"), tbl("Admin"), tbl("Admin"), tbl("Env"))).Scan(&envAdminMismatch); err != nil {
			return fail("Env/Admin completeness", err)
		}

		for _, suffix := range []string{"Veg", "Humus", "Mineral", "Other"} {
			var cnt int
			if err := q.QueryRowContext(ctx, fmt.Sprintf(`
				SELECT COUNT(*) FROM %s c
				WHERE typeof(c."PlotNumber")<>'text' OR NOT EXISTS (
					SELECT 1 FROM %s e WHERE typeof(e."PlotNumber")='text' AND CAST(e."PlotNumber" AS BLOB)=CAST(c."PlotNumber" AS BLOB)
				)
			`, tbl(suffix), tbl("Env"))).Scan(&cnt); err != nil {
				return fail("orphan "+suffix+" rows", err)
			}
			orphans += cnt
		}
	} else {
		envScoped := map[string]struct{}{}
		eRows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT CAST("PlotNumber" AS BLOB) FROM %s WHERE typeof("PlotNumber")='text'`, tbl("Env")))
		if err != nil {
			return fail("Env/Admin completeness", err)
		}
		if err := func() (scanErr error) {
			defer func() { scanErr = errors.Join(scanErr, eRows.Close()) }()
			for eRows.Next() {
				var raw []byte
				if err := eRows.Scan(&raw); err != nil {
					return err
				}
				p := string(raw)
				if _, inScope := scopePlots[p]; inScope {
					envScoped[p] = struct{}{}
				}
			}
			return eRows.Err()
		}(); err != nil {
			return fail("Env/Admin completeness", err)
		}

		adminScoped := map[string]struct{}{}
		aRows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT CAST("Plot" AS BLOB) FROM %s WHERE typeof("Plot")='text'`, tbl("Admin")))
		if err != nil {
			return fail("Env/Admin completeness", err)
		}
		if err := func() (scanErr error) {
			defer func() { scanErr = errors.Join(scanErr, aRows.Close()) }()
			for aRows.Next() {
				var raw []byte
				if err := aRows.Scan(&raw); err != nil {
					return err
				}
				p := string(raw)
				if _, inScope := scopePlots[p]; inScope {
					adminScoped[p] = struct{}{}
				}
			}
			return aRows.Err()
		}(); err != nil {
			return fail("Env/Admin completeness", err)
		}
		for p := range envScoped {
			if _, ok := adminScoped[p]; !ok {
				envAdminMismatch++
			}
		}
		for p := range adminScoped {
			if _, ok := envScoped[p]; !ok {
				envAdminMismatch++
			}
		}

		for _, suffix := range []string{"Veg", "Humus", "Mineral", "Other"} {
			cRows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT CAST("PlotNumber" AS BLOB) FROM %s WHERE typeof("PlotNumber")='text'`, tbl(suffix)))
			if err != nil {
				return fail("orphan "+suffix+" rows", err)
			}
			if err := func() (scanErr error) {
				defer func() { scanErr = errors.Join(scanErr, cRows.Close()) }()
				for cRows.Next() {
					var raw []byte
					if err := cRows.Scan(&raw); err != nil {
						return err
					}
					p := string(raw)
					if _, inScope := scopePlots[p]; !inScope {
						continue
					}
					if _, inEnv := envScoped[p]; !inEnv {
						orphans++
					}
				}
				return cRows.Err()
			}(); err != nil {
				return fail("orphan "+suffix+" rows", err)
			}
		}
	}

	// 3. PlotNumber UTF-16 <= 7
	pRows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT CAST("PlotNumber" AS TEXT) FROM %s WHERE typeof("PlotNumber")='text'`, tbl("Env")))
	if err != nil {
		return fail("PlotNumber bounds", err)
	}
	if err := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, pRows.Close()) }()
		for pRows.Next() {
			var p string
			if err := pRows.Scan(&p); err != nil {
				return err
			}
			if scopePlots != nil {
				if _, inScope := scopePlots[p]; !inScope {
					continue
				}
			}
			if sqlutil.ValidateUTF16Bound("PlotNumber", p, 7) != nil {
				boundsErrs++
			}
		}
		return pRows.Err()
	}(); err != nil {
		return fail("PlotNumber bounds", err)
	}

	// 3b. Veg Species UTF-16 <= 8 and every cover column present: SINGLE-narrowed [0, 100).
	// Covers are scanned untyped so historical text such as 'bad' is a violation, not a skipped row.
	var vegColumns []string
	cRows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT name FROM %spragma_table_info(?)`, schemaPrefix), proj+"_Veg")
	if err != nil {
		return fail("Veg schema", err)
	}
	if err := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, cRows.Close()) }()
		for cRows.Next() {
			var name string
			if err := cRows.Scan(&name); err != nil {
				return err
			}
			if vprocore.VegetationCoverColumns[name] {
				vegColumns = append(vegColumns, quotePGIdent(name))
			}
		}
		return cRows.Err()
	}(); err != nil {
		return fail("Veg schema", err)
	}
	selectCols := `CASE WHEN typeof("PlotNumber")='text' THEN CAST("PlotNumber" AS BLOB) ELSE NULL END, COALESCE(CAST("Species" AS TEXT),'')`
	if len(vegColumns) > 0 {
		selectCols += ", " + strings.Join(vegColumns, ", ")
	}
	vRows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT %s FROM %s`, selectCols, tbl("Veg")))
	if err != nil {
		return fail("Veg bounds", err)
	}
	if err := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, vRows.Close()) }()
		for vRows.Next() {
			var rawPlot []byte
			var spp string
			covers := make([]any, len(vegColumns))
			dest := []any{&rawPlot, &spp}
			for i := range covers {
				dest = append(dest, &covers[i])
			}
			if err := vRows.Scan(dest...); err != nil {
				return err
			}
			if scopePlots != nil {
				if rawPlot == nil {
					continue
				}
				if _, inScope := scopePlots[string(rawPlot)]; !inScope {
					continue
				}
			}
			if trimmedSpp := strings.TrimSpace(spp); trimmedSpp != "" {
				referencedSpeciesUpper[strings.ToUpper(trimmedSpp)] = struct{}{}
			}
			if sqlutil.ValidateUTF16Bound("Species", spp, 8) != nil {
				boundsErrs++
			}
			for _, raw := range covers {
				if raw == nil {
					continue
				}
				var value float64
				switch v := raw.(type) {
				case float64:
					value = v
				case int64:
					value = float64(v)
				default: // text, blob or anything non-numeric stored in a cover column
					boundsErrs++
					continue
				}
				if _, ok := sqlutil.NarrowSingleCover(value); !ok {
					boundsErrs++
				}
			}
		}
		return vRows.Err()
	}(); err != nil {
		return fail("Veg bounds", err)
	}

	// 3c. LMH25 soil bounds on <Project>_Humus and <Project>_Mineral:
	// UTF-16 code-unit limits (Horizon <= 8, Texture <= 4, Colour <= 14) and canonical
	// vprocore.ValidateSoilHorizonDepthSign directional/non-negative depth bounds
	// (including single-sided negative depths, NULL-horizon rows, and non-numeric depth cells).
	type soilTextBound struct {
		col      string
		maxUnits int
	}
	soilChecks := []struct {
		kind      string
		extraText []soilTextBound
	}{
		{kind: "Humus"},
		{kind: "Mineral", extraText: []soilTextBound{{col: "Texture", maxUnits: 4}, {col: "Colour", maxUnits: 14}}},
	}
	for _, sc := range soilChecks {
		soilCols := map[string]string{}
		scRows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT name FROM %spragma_table_info(?)`, schemaPrefix), proj+"_"+sc.kind)
		if err != nil {
			return fail(sc.kind+" schema", err)
		}
		if err := func() (scanErr error) {
			defer func() { scanErr = errors.Join(scanErr, scRows.Close()) }()
			for scRows.Next() {
				var name string
				if err := scRows.Scan(&name); err != nil {
					return err
				}
				soilCols[strings.ToLower(name)] = name
			}
			return scRows.Err()
		}(); err != nil {
			return fail(sc.kind+" schema", err)
		}
		for _, reqCol := range []string{"horizon", "upperdepth", "lowerdepth"} {
			if _, ok := soilCols[reqCol]; !ok {
				return fail(sc.kind+" schema", fmt.Errorf("missing required column %q", reqCol))
			}
		}
		qHz := quotePGIdent(soilCols["horizon"])
		qUpper := quotePGIdent(soilCols["upperdepth"])
		qLower := quotePGIdent(soilCols["lowerdepth"])
		soilSelect := []string{
			`CASE WHEN typeof("PlotNumber")='text' THEN CAST("PlotNumber" AS BLOB) ELSE NULL END`,
			fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL ELSE CAST(%s AS BLOB) END", qHz, qHz),
			qUpper,
			qLower,
		}
		var activeExtras []soilTextBound
		for _, extra := range sc.extraText {
			if actual, ok := soilCols[strings.ToLower(extra.col)]; ok {
				qExtra := quotePGIdent(actual)
				soilSelect = append(soilSelect, fmt.Sprintf("CASE WHEN %s IS NULL THEN NULL ELSE CAST(%s AS BLOB) END", qExtra, qExtra))
				activeExtras = append(activeExtras, extra)
			}
		}
		sRows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT %s FROM %s`, strings.Join(soilSelect, ", "), tbl(sc.kind)))
		if err != nil {
			return fail(sc.kind+" bounds", err)
		}
		if err := func() (scanErr error) {
			defer func() { scanErr = errors.Join(scanErr, sRows.Close()) }()
			for sRows.Next() {
				var rawPlot, rawHz []byte
				var rawUpper, rawLower any
				rawExtras := make([][]byte, len(activeExtras))
				dest := []any{&rawPlot, &rawHz, &rawUpper, &rawLower}
				for i := range rawExtras {
					dest = append(dest, &rawExtras[i])
				}
				if err := sRows.Scan(dest...); err != nil {
					return err
				}
				if scopePlots != nil {
					if rawPlot == nil {
						continue
					}
					if _, inScope := scopePlots[string(rawPlot)]; !inScope {
						continue
					}
				}
				var hzPtr *string
				if rawHz != nil {
					hz := string(rawHz)
					if sqlutil.ValidateUTF16Bound(sc.kind+".Horizon", hz, 8) != nil {
						boundsErrs++
					}
					hzPtr = &hz
				}
				for i, extra := range activeExtras {
					if rawExtras[i] != nil {
						if sqlutil.ValidateUTF16Bound(sc.kind+"."+extra.col, string(rawExtras[i]), extra.maxUnits) != nil {
							boundsErrs++
						}
					}
				}
				upperPtr, okUpper := parseComplianceSoilDepth(rawUpper)
				lowerPtr, okLower := parseComplianceSoilDepth(rawLower)
				if !okUpper {
					boundsErrs++
				}
				if !okLower {
					boundsErrs++
				}
				if vprocore.ValidateSoilHorizonDepthSign(sc.kind, hzPtr, upperPtr, lowerPtr) != nil {
					boundsErrs++
				}
			}
			return sRows.Err()
		}(); err != nil {
			return fail(sc.kind+" bounds", err)
		}
	}

	blocking := envAdminMismatch + orphans + boundsErrs
	summary := map[string]int{
		"envAdminMismatches": envAdminMismatch,
		"orphanChildRows":    orphans,
		"boundsErrors":       boundsErrs,
		"unlistedSpecies":    0,
	}
	passed := blocking == 0
	repJSON, _ := json.Marshal(map[string]any{
		"project": proj,
		"passed":  passed,
		"summary": summary,
	})
	return ComplianceGateResult{
		Passed:        passed,
		BlockingCount: blocking,
		Summary:       summary,
		ReportJSON:    repJSON,
	}, referencedSpeciesUpper, nil
}

// runLayer1ComplianceFallback executes critical compliance checks directly against SQLiteContext
// when no external Layer-2 ComplianceValidatorFunc is injected (such as direct internal/cloudsync tests).
func runLayer1ComplianceFallback(ctx context.Context, s *vprocore.ContextService, contextID string) (ComplianceGateResult, error) {
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (ComplianceGateResult, error) {
		owner := plots.Projects.Sqlite
		unlock, err := owner.AcquireMutex(ctx)
		if err != nil {
			return ComplianceGateResult{}, err
		}
		defer unlock()
		tx, err := owner.BeginReadSnapshot(ctx)
		if err != nil {
			return ComplianceGateResult{}, err
		}
		defer func() { _ = tx.Rollback() }()

		proj := owner.Selection.Project
		res, _, err := validateVP08SQLiteLayer1Compliance(ctx, tx, `"project".`, proj, nil)
		if err != nil {
			return ComplianceGateResult{}, err
		}

		// 4. Unlisted species check against VLists.USysAllSpecs + VUser.USysUserSpp
		var unlistedSpp int
		if err := tx.QueryRowContext(ctx, fmt.Sprintf(`
			SELECT COUNT(*) FROM "project".%s v
			WHERE v."Species" IS NOT NULL AND v."Species" <> ''
			  AND NOT EXISTS (SELECT 1 FROM "VLists"."USysAllSpecs" s WHERE UPPER(s."Code") = UPPER(CAST(v."Species" AS TEXT)))
			  AND NOT EXISTS (SELECT 1 FROM "VUser"."USysUserSpp" u WHERE UPPER(u."Code") = UPPER(CAST(v."Species" AS TEXT)))
		`, quotePGIdent(proj+"_Veg"))).Scan(&unlistedSpp); err != nil {
			return ComplianceGateResult{}, fmt.Errorf("compliance check (unlisted species) could not complete: %w", err)
		}

		res.Summary["unlistedSpecies"] = unlistedSpp
		res.BlockingCount += unlistedSpp
		res.Passed = res.BlockingCount == 0
		res.ReportJSON, _ = json.Marshal(map[string]any{
			"project": proj,
			"passed":  res.Passed,
			"summary": res.Summary,
		})
		return res, nil
	})
}

func parseComplianceSoilDepth(raw any) (*float64, bool) {
	if raw == nil {
		return nil, true
	}
	var value float64
	switch v := raw.(type) {
	case float64:
		value = v
	case int64:
		value = float64(v)
	default:
		return nil, false
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > math.MaxFloat32 {
		return nil, false
	}
	return &value, true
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
