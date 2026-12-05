package interchange

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type vegSublayerSpec struct {
	LayerCode   string
	TVGroup     string
	StrataGroup string
	CoverCol    string
	HeightCol   string
	IsTextHt    bool
}

var canonicalVegSublayers = []vegSublayerSpec{
	{LayerCode: "A1", TVGroup: "Tree", StrataGroup: "A", CoverCol: "Cover1", HeightCol: "Height1"},
	{LayerCode: "A2", TVGroup: "Tree", StrataGroup: "A", CoverCol: "Cover2", HeightCol: "Height2"},
	{LayerCode: "A3", TVGroup: "Tree", StrataGroup: "A", CoverCol: "Cover3", HeightCol: "Height3"},
	{LayerCode: "A", TVGroup: "Tree", StrataGroup: "A", CoverCol: "TotalA", HeightCol: "HeightA"},
	{LayerCode: "B1", TVGroup: "Shrub", StrataGroup: "B", CoverCol: "Cover4", HeightCol: "Height4"},
	{LayerCode: "B2", TVGroup: "Shrub", StrataGroup: "B", CoverCol: "Cover5", HeightCol: "Height5"},
	{LayerCode: "B2a", TVGroup: "Shrub", StrataGroup: "B", CoverCol: "Cover5a", HeightCol: "Height5a"},
	{LayerCode: "B2b", TVGroup: "Shrub", StrataGroup: "B", CoverCol: "Cover5b", HeightCol: "Height5b"},
	{LayerCode: "B2c", TVGroup: "Shrub", StrataGroup: "B", CoverCol: "Cover5c", HeightCol: "Height5c"},
	{LayerCode: "B", TVGroup: "Shrub", StrataGroup: "B", CoverCol: "TotalB", HeightCol: "HeightB", IsTextHt: true},
	{LayerCode: "C", TVGroup: "Herb", StrataGroup: "C", CoverCol: "Cover6", HeightCol: "Height6"},
	{LayerCode: "D", TVGroup: "Moss", StrataGroup: "D", CoverCol: "Cover7", HeightCol: ""},
	{LayerCode: "Dw", TVGroup: "Moss", StrataGroup: "D", CoverCol: "Cover8", HeightCol: ""},
	{LayerCode: "Dr", TVGroup: "Moss", StrataGroup: "D", CoverCol: "Cover9", HeightCol: ""},
	{LayerCode: "Ep", TVGroup: "Epiphyte", StrataGroup: "Ep", CoverCol: "Cover10", HeightCol: ""},
}

type longVegObservation struct {
	PlotNumber     string
	SiteUnit       string
	ID             int64
	LayerIndex     int
	Layer          string
	TVGroup        string
	StrataGroup    string
	Species        string
	ScientificName string
	Lifeform       *int
	Cover          float64
	Height         *float64
	Collected      string
}

type speciesLookupMeta struct {
	ScientificName string
	EnglishName    string
	Authority      string
	Lifeform       *int
}

func loadSpeciesLookupMeta(ctx context.Context, tx *sql.Tx) (map[string]speciesLookupMeta, error) {
	meta := make(map[string]speciesLookupMeta, 16500)
	rows, err := tx.QueryContext(ctx, `
		SELECT Code, COALESCE(ScientificName,''), COALESCE(EnglishName,''), COALESCE(Authority,''), Lifeform, COALESCE(Codetype,'')
		FROM VLists.USysAllSpecs
		WHERE Code IS NOT NULL AND TRIM(Code) <> ''
		ORDER BY CASE WHEN UPPER(COALESCE(Codetype,''))='U' THEN 0 ELSE 1 END, rowid`)
	if err != nil {
		return nil, err
	}
	if err := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, rows.Close()) }()
		rowIdx := 0
		for rows.Next() {
			if rowIdx&511 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			rowIdx++
			var code, sci, eng, auth, ctype string
			var lf sql.NullInt64
			if err := rows.Scan(&code, &sci, &eng, &auth, &lf, &ctype); err != nil {
				return err
			}
			u := strings.ToUpper(strings.TrimSpace(code))
			if _, exists := meta[u]; exists {
				continue
			}
			var lfPtr *int
			if lf.Valid {
				v := int(lf.Int64)
				lfPtr = &v
			}
			meta[u] = speciesLookupMeta{
				ScientificName: strings.TrimSpace(sci),
				EnglishName:    strings.TrimSpace(eng),
				Authority:      strings.TrimSpace(auth),
				Lifeform:       lfPtr,
			}
		}
		return rows.Err()
	}(); err != nil {
		return nil, err
	}

	uRows, err := tx.QueryContext(ctx, `
		SELECT Code, COALESCE(ScientificName,''), COALESCE(EnglishName,''), LifeForm
		FROM VUser.USysUserSpp
		WHERE Code IS NOT NULL AND TRIM(Code) <> ''`)
	if err != nil {
		return nil, err
	}
	if err := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, uRows.Close()) }()
		uIdx := 0
		for uRows.Next() {
			if uIdx&511 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			uIdx++
			var code, sci, eng string
			var lf sql.NullInt64
			if err := uRows.Scan(&code, &sci, &eng, &lf); err != nil {
				return err
			}
			u := strings.ToUpper(strings.TrimSpace(code))
			if _, exists := meta[u]; exists {
				continue
			}
			var lfPtr *int
			if lf.Valid {
				v := int(lf.Int64)
				lfPtr = &v
			}
			meta[u] = speciesLookupMeta{
				ScientificName: strings.TrimSpace(sci),
				EnglishName:    strings.TrimSpace(eng),
				Lifeform:       lfPtr,
			}
		}
		return uRows.Err()
	}(); err != nil {
		return nil, err
	}
	return meta, ctx.Err()
}

func loadOptionalLumpMap(ctx context.Context, defaultProjectPath, lumpTable, lumpDBPath string) (map[string]string, error) {
	tbl := strings.TrimSpace(lumpTable)
	if tbl == "" || strings.EqualFold(tbl, "None") || strings.EqualFold(tbl, "None_Lump") {
		return nil, nil
	}
	if !strings.HasSuffix(strings.ToLower(tbl), "_lump") {
		tbl += "_Lump"
	}
	targetDB := strings.TrimSpace(lumpDBPath)
	if targetDB == "" {
		targetDB = defaultProjectPath
	}
	dbLabel := filepath.Base(targetDB)
	if dbLabel == "" || dbLabel == "." {
		dbLabel = "project database"
	}
	resolved, err := vprocore.ExistingDatabasePath(targetDB)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("species lumping file %q was not found", dbLabel)
		}
		if errors.Is(err, os.ErrPermission) {
			return nil, fmt.Errorf("species lumping file %q could not be opened due to file permissions", dbLabel)
		}
		return nil, fmt.Errorf("species lumping file %q could not be opened", dbLabel)
	}
	resolvedLabel := filepath.Base(resolved)
	db, err := sqlutil.OpenReadOnlyContext(ctx, resolved)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, fmt.Errorf("species lumping file %q could not be read", resolvedLabel)
	}
	defer db.Close()

	var actual string
	if err := db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name COLLATE NOCASE=?`, tbl).Scan(&actual); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("species lumping table %q was not found in %s", tbl, resolvedLabel)
		}
		return nil, fmt.Errorf("species lumping file %q could not be read as a valid VPro database", resolvedLabel)
	}
	rows, err := db.QueryContext(ctx, `
		SELECT COALESCE(LumpCode,''), COALESCE(SppCode,''),
		       CASE WHEN "Use" IS NULL THEN 0 WHEN typeof("Use")='text' THEN "Use" ELSE CAST("Use" AS INTEGER) END
		FROM `+vprocore.QuoteHeaderIdentifier(actual))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, fmt.Errorf("species lumping table %q in %s is missing required LumpCode, SppCode, or Use columns", actual, resolvedLabel)
	}
	defer rows.Close()

	m := map[string]string{}
	for rows.Next() {
		var lc, sc string
		var rawUse any
		if err := rows.Scan(&lc, &sc, &rawUse); err != nil {
			return nil, err
		}
		if isAccessTruthy(rawUse) {
			uSpp := strings.ToUpper(strings.TrimSpace(sc))
			uLump := strings.ToUpper(strings.TrimSpace(lc))
			if uSpp != "" && uLump != "" {
				m[uSpp] = uLump
			}
		}
	}
	return m, rows.Err()
}

func isAccessTruthy(raw any) bool {
	switch v := raw.(type) {
	case nil:
		return false
	case bool:
		return v
	case int64:
		return v != 0
	case int:
		return v != 0
	case float64:
		return v != 0
	case []byte:
		return isAccessTruthy(string(v))
	case string:
		t := strings.TrimSpace(strings.ToLower(v))
		return t == "-1" || t == "1" || t == "true" || t == "yes"
	default:
		return false
	}
}

func scopedPlotsCTEAndPredicate(owner *vprocore.SqliteContext, outerExpr string) (string, string) {
	project := owner.Selection.Project
	envTbl := "project." + vprocore.QuoteHeaderIdentifier(project+"_Env")
	adminTbl := "project." + vprocore.QuoteHeaderIdentifier(project+"_Admin")

	suWhere := ""
	if owner.Selection.SU != "None" {
		suTbl := "su." + vprocore.QuoteHeaderIdentifier(owner.Selection.SU+"_SU")
		suWhere = `
		WHERE EXISTS (
			SELECT 1 FROM ` + suTbl + ` AS s
			WHERE s."PlotNumber" = e."PlotNumber"
			  AND typeof(s."PlotNumber") = 'text'
			  AND CAST(s."PlotNumber" AS BLOB) = CAST(e."PlotNumber" AS BLOB)
		)`
	}

	cte := `WITH "__vpro_scoped_plots"("PlotNumber") AS MATERIALIZED (
		SELECT DISTINCT e."PlotNumber" COLLATE BINARY
		FROM ` + envTbl + ` AS e
		INNER JOIN ` + adminTbl + ` AS a
		  ON a."Plot" = e."PlotNumber"
		 AND typeof(e."PlotNumber") = 'text'
		 AND typeof(a."Plot") = 'text'
		 AND CAST(a."Plot" AS BLOB) = CAST(e."PlotNumber" AS BLOB)` + suWhere + `
	) `

	pred := outerExpr + ` IN (SELECT "PlotNumber" FROM "__vpro_scoped_plots")
		AND typeof(` + outerExpr + `) = 'text'
		AND EXISTS (
			SELECT 1 FROM "__vpro_scoped_plots" AS __sp
			WHERE __sp."PlotNumber" = ` + outerExpr + `
			  AND CAST(__sp."PlotNumber" AS BLOB) = CAST(` + outerExpr + ` AS BLOB)
		)`
	return cte, pred
}

func withScopedReadSnapshot(ctx context.Context, owner *vprocore.SqliteContext, fn func(tx *sql.Tx) error) error {
	unlock, err := owner.AcquireMutex(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	tx, err := owner.BeginReadSnapshot(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := fn(tx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return tx.Commit()
}

func writeAtomicExportFileContext(ctx context.Context, destinationPath string, data []byte) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(destinationPath) == "" {
		sum := sha256.Sum256(data)
		return "", hex.EncodeToString(sum[:]), ctx.Err()
	}
	if !utf8.ValidString(destinationPath) || strings.ContainsRune(destinationPath, 0) {
		return "", "", errors.New("destination path must be valid UTF-8 without NUL")
	}
	abs, err := filepath.Abs(filepath.Clean(destinationPath))
	if err != nil {
		return "", "", err
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", fmt.Errorf("create destination directory %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".vpro-export-*")
	if err != nil {
		return "", "", err
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpName)
		}
	}()

	const chunkBytes = 1 << 20
	for offset := 0; offset < len(data); offset += chunkBytes {
		if err := ctx.Err(); err != nil {
			_ = tmp.Close()
			return "", "", err
		}
		end := offset + chunkBytes
		if end > len(data) {
			end = len(data)
		}
		if _, err := tmp.Write(data[offset:end]); err != nil {
			_ = tmp.Close()
			return "", "", err
		}
	}
	if err := ctx.Err(); err != nil {
		_ = tmp.Close()
		return "", "", err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", "", err
	}
	if err := tmp.Close(); err != nil {
		return "", "", err
	}
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	if err := os.Rename(tmpName, abs); err != nil {
		return "", "", err
	}
	committed = true
	sum := sha256.Sum256(data)
	return abs, hex.EncodeToString(sum[:]), nil
}

func loadScopedPlotSiteUnits(ctx context.Context, tx *sql.Tx, owner *vprocore.SqliteContext) ([]string, map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	project := owner.Selection.Project
	envTbl := "project." + vprocore.QuoteHeaderIdentifier(project+"_Env")
	adminTbl := "project." + vprocore.QuoteHeaderIdentifier(project+"_Admin")

	plotOrder := []string{}
	suByPlot := map[string]string{}

	var query string
	if owner.Selection.SU != "None" {
		suTbl := "su." + vprocore.QuoteHeaderIdentifier(owner.Selection.SU+"_SU")
		query = `
			SELECT e."PlotNumber", COALESCE(s."SiteUnit", COALESCE(a."UserSiteUnit", ''))
			FROM ` + envTbl + ` AS e
			INNER JOIN ` + adminTbl + ` AS a
			  ON a."Plot" = e."PlotNumber"
			 AND typeof(e."PlotNumber") = 'text'
			 AND typeof(a."Plot") = 'text'
			 AND CAST(a."Plot" AS BLOB) = CAST(e."PlotNumber" AS BLOB)
			INNER JOIN ` + suTbl + ` AS s
			  ON s."PlotNumber" = e."PlotNumber"
			 AND typeof(s."PlotNumber") = 'text'
			 AND CAST(s."PlotNumber" AS BLOB) = CAST(e."PlotNumber" AS BLOB)
			ORDER BY e."PlotNumber" COLLATE BINARY`
	} else {
		query = `
			SELECT e."PlotNumber", COALESCE(a."UserSiteUnit", COALESCE(a."BECSiteUnit", ''))
			FROM ` + envTbl + ` AS e
			INNER JOIN ` + adminTbl + ` AS a
			  ON a."Plot" = e."PlotNumber"
			 AND typeof(e."PlotNumber") = 'text'
			 AND typeof(a."Plot") = 'text'
			 AND CAST(a."Plot" AS BLOB) = CAST(e."PlotNumber" AS BLOB)
			ORDER BY e."PlotNumber" COLLATE BINARY`
	}

	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	rowIdx := 0
	for rows.Next() {
		if rowIdx&511 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
		}
		rowIdx++
		var plot, su string
		if err := rows.Scan(&plot, &su); err != nil {
			return nil, nil, err
		}
		if _, exists := suByPlot[plot]; !exists {
			plotOrder = append(plotOrder, plot)
		}
		suByPlot[plot] = strings.TrimSpace(su)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return plotOrder, suByPlot, ctx.Err()
}

func readTxColumnSet(ctx context.Context, tx *sql.Tx, alias, table string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `PRAGMA `+vprocore.QuoteHeaderIdentifier(alias)+`.table_info(`+vprocore.QuoteHeaderIdentifier(table)+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[strings.ToLower(name)] = true
	}
	return cols, rows.Err()
}

func truncateCSVPreview(data []byte, maxLines int) string {
	lines := strings.SplitAfter(string(data), "\n")
	if len(lines) <= maxLines {
		return string(data)
	}
	return strings.Join(lines[:maxLines], "")
}
