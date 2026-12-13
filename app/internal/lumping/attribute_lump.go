package lumping

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type SpeciesAttributeFieldInfo struct {
	Field          string `json:"field"`
	OriginalName   string `json:"originalName"`
	ShortName      string `json:"shortName"`
	Label          string `json:"label"`
	SourceTable    string `json:"sourceTable"`
	DistinctValues int    `json:"distinctValues"`
	PopulatedCount int    `json:"populatedCount"`
}

type SpeciesAttributeValueCount struct {
	Value        string `json:"value"`
	SpeciesCount int    `json:"speciesCount"`
}

type AttributeLumpRequest struct {
	Field                 string   `json:"field"`
	Operator              string   `json:"operator"` // "=" | "!=" | "LIKE" | "IN" | "NOT_NULL"
	Value                 string   `json:"value,omitempty"`
	Values                []string `json:"values,omitempty"`
	TargetLumpCode        string   `json:"targetLumpCode"`
	ScopeToProjectSpecies bool     `json:"scopeToProjectSpecies,omitempty"`
	OverwriteExisting     bool     `json:"overwriteExisting,omitempty"`
}

func (r *AttributeLumpRequest) UnmarshalJSON(data []byte) error {
	type plain AttributeLumpRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type AttributeLumpMatch struct {
	SppCode        string `json:"sppCode"`
	TargetLumpCode string `json:"targetLumpCode"`
	AttributeValue string `json:"attributeValue"`
	ScientificName string `json:"scientificName"`
	EnglishName    string `json:"englishName"`
	Lifeform       *int   `json:"lifeform,omitempty"`
	SourceCatalog  string `json:"sourceCatalog"`
}

type AttributeLumpPreview struct {
	Field          string               `json:"field"`
	Operator       string               `json:"operator"`
	TargetLumpCode string               `json:"targetLumpCode"`
	MatchedCount   int                  `json:"matchedCount"`
	Matches        []AttributeLumpMatch `json:"matches"`
}

type AttributeLumpApplyResult struct {
	TableName      string `json:"tableName"`
	TargetLumpCode string `json:"targetLumpCode"`
	MatchedCount   int    `json:"matchedCount"`
	InsertedCount  int    `json:"insertedCount"`
	UpdatedCount   int    `json:"updatedCount"`
	SkippedCount   int    `json:"skippedCount"`
	AuditRowID     int64  `json:"auditRowId,omitempty"`
}

type attrQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

var curatedAttributeFieldLabels = map[string]string{
	"climate":          "Climate",
	"est_asmr":         "Estimated Soil Moisture (aSMR)",
	"est_snr":          "Estimated Soil Nutrient (SNR)",
	"gsm":              "Growing Season Moisture (GSM)",
	"native":           "Native / Exotic",
	"cow_forage":       "Cattle Forage",
	"gbearfall":        "Grizzly Bear Forage (Fall)",
	"gbearspring":      "Grizzly Bear Forage (Spring)",
	"gbearsummer":      "Grizzly Bear Forage (Summer)",
	"poison_humans":    "Poisonous (Humans)",
	"poison_livestock": "Poisonous (Livestock)",
	"poison_wildlife":  "Poisonous (Wildlife)",
	"redbluelist":      "Red / Blue Conservation List",
	"srank":            "Conservation Rank (SRank)",
	"weedstatus":       "Weed Status",
	"wetland_ind":      "Wetland Indicator",
	"lifeform":         "Lifeform",
}

func attributeFieldLabel(field string) string {
	if label, ok := curatedAttributeFieldLabels[strings.ToLower(strings.TrimSpace(field))]; ok {
		return label
	}
	return strings.ReplaceAll(strings.TrimSpace(field), "_", " ")
}

func qualifyVListsObject(schema, name string) string {
	qName := vprocore.QuoteHeaderIdentifier(name)
	if strings.TrimSpace(schema) == "" {
		return qName
	}
	return vprocore.QuoteHeaderIdentifier(schema) + "." + qName
}

func readVListsTableColumns(ctx context.Context, q attrQueryer, schema, table string) (map[string]string, error) {
	pragma := `PRAGMA table_info(` + vprocore.QuoteHeaderIdentifier(table) + `)`
	if strings.TrimSpace(schema) != "" {
		pragma = `PRAGMA ` + vprocore.QuoteHeaderIdentifier(schema) + `.table_info(` + vprocore.QuoteHeaderIdentifier(table) + `)`
	}
	rows, err := q.QueryContext(ctx, pragma)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]string{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[strings.ToLower(name)] = name
	}
	return cols, rows.Err()
}

func vlistsTableExists(ctx context.Context, q attrQueryer, schema, table string) (bool, error) {
	master := `sqlite_master`
	if strings.TrimSpace(schema) != "" {
		master = vprocore.QuoteHeaderIdentifier(schema) + `.sqlite_master`
	}
	var exists bool
	if err := q.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM `+master+` WHERE type='table' AND name COLLATE NOCASE=?)`,
		table,
	).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

type allowlistedAttributeField struct {
	field        string
	originalName string
	shortName    string
	label        string
	sourceTable  string // "USysSppAttributes" or "USysAllSpecs"
}

// loadAllowlistedAttributeFields builds the strict SQL-injection-proof allowlist
// by intersecting USysSppAttributeFieldList with live PRAGMA table_info columns
// from USysSppAttributes (and USysAllSpecs.Lifeform when present).
func loadAllowlistedAttributeFields(ctx context.Context, q attrQueryer, schema string) ([]allowlistedAttributeField, error) {
	attrCols, err := readVListsTableColumns(ctx, q, schema, "USysSppAttributes")
	if err != nil {
		return nil, fmt.Errorf("inspect USysSppAttributes schema: %w", err)
	}
	if len(attrCols) == 0 {
		return nil, errors.New("USysSppAttributes table is unavailable in VLists.db")
	}
	specCols, err := readVListsTableColumns(ctx, q, schema, "USysAllSpecs")
	if err != nil {
		return nil, fmt.Errorf("inspect USysAllSpecs schema: %w", err)
	}

	hasFieldList, err := vlistsTableExists(ctx, q, schema, "USysSppAttributeFieldList")
	if err != nil {
		return nil, err
	}

	var out []allowlistedAttributeField
	seen := map[string]bool{}
	if hasFieldList {
		rows, qErr := q.QueryContext(ctx,
			`SELECT COALESCE(OriginalName,''), COALESCE(Field,''), COALESCE(ShortName,'')
			 FROM `+qualifyVListsObject(schema, "USysSppAttributeFieldList")+`
			 WHERE Field IS NOT NULL AND TRIM(Field) <> ''
			 ORDER BY rowid`)
		if qErr != nil {
			return nil, fmt.Errorf("read USysSppAttributeFieldList: %w", qErr)
		}
		defer rows.Close()
		for rows.Next() {
			var orig, field, short string
			if sErr := rows.Scan(&orig, &field, &short); sErr != nil {
				return nil, sErr
			}
			key := strings.ToLower(strings.TrimSpace(field))
			if key == "" || seen[key] {
				continue
			}
			if canon, ok := attrCols[key]; ok {
				seen[key] = true
				out = append(out, allowlistedAttributeField{
					field:        canon,
					originalName: strings.TrimSpace(orig),
					shortName:    strings.TrimSpace(short),
					label:        attributeFieldLabel(canon),
					sourceTable:  "USysSppAttributes",
				})
				continue
			}
			if key == "lifeform" {
				if canon, ok := specCols[key]; ok {
					seen[key] = true
					out = append(out, allowlistedAttributeField{
						field:        canon,
						originalName: strings.TrimSpace(orig),
						shortName:    strings.TrimSpace(short),
						label:        attributeFieldLabel(canon),
						sourceTable:  "USysAllSpecs",
					})
				}
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	if len(out) == 0 {
		// Minimal synthetic VLists.db fallback: allow only physical attribute columns (never metadata/keys).
		excluded := map[string]bool{"id": true, "flag": true, "code": true, "codetype": true}
		keys := make([]string, 0, len(attrCols))
		for k := range attrCols {
			if !excluded[k] {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		for _, k := range keys {
			canon := attrCols[k]
			out = append(out, allowlistedAttributeField{
				field:        canon,
				originalName: canon,
				shortName:    canon,
				label:        attributeFieldLabel(canon),
				sourceTable:  "USysSppAttributes",
			})
		}
	}
	return out, nil
}

func resolveAllowlistedAttributeField(ctx context.Context, q attrQueryer, schema, rawField string) (allowlistedAttributeField, error) {
	trimmed := strings.TrimSpace(rawField)
	if trimmed == "" || !utf8.ValidString(trimmed) || strings.ContainsRune(trimmed, 0) {
		return allowlistedAttributeField{}, errors.New("attribute field name must be a non-empty valid identifier")
	}
	allowed, err := loadAllowlistedAttributeFields(ctx, q, schema)
	if err != nil {
		return allowlistedAttributeField{}, err
	}
	for _, entry := range allowed {
		if strings.EqualFold(entry.field, trimmed) {
			return entry, nil
		}
	}
	return allowlistedAttributeField{}, fmt.Errorf("attribute field %q is not an allowlisted species attribute column", rawField)
}

func queryTableAttributeFieldStats(
	ctx context.Context,
	q attrQueryer,
	schema, sourceTable string,
	fields []string,
) ([][2]int, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	qTbl := qualifyVListsObject(schema, sourceTable)
	baseWhere := `Code IS NOT NULL AND TRIM(Code) <> ''`
	if sourceTable == "USysAllSpecs" {
		baseWhere += ` AND UPPER(COALESCE(Codetype, 'U')) <> 'S'`
	}

	// Single-column fast path (e.g. USysAllSpecs.Lifeform): one pass with exact DISTINCT species count.
	if len(fields) == 1 {
		qCol := vprocore.QuoteHeaderIdentifier(fields[0])
		query := fmt.Sprintf(
			`SELECT COUNT(DISTINCT TRIM(CAST(%s AS TEXT))), COUNT(DISTINCT UPPER(TRIM(Code)))
			 FROM %s
			 WHERE %s
			   AND %s IS NOT NULL AND TRIM(CAST(%s AS TEXT)) <> ''`,
			qCol, qTbl, baseWhere, qCol, qCol,
		)
		var distinctCnt, populatedCnt int
		if err := q.QueryRowContext(ctx, query).Scan(&distinctCnt, &populatedCnt); err != nil {
			return nil, fmt.Errorf("count distinct values for %s: %w", fields[0], err)
		}
		return [][2]int{{distinctCnt, populatedCnt}}, nil
	}

	// Multi-column single-pass aggregation: compute all validated columns' distinct value counts
	// and non-empty row counts plus total vs distinct species codes in one SQL pass.
	// When every row has a unique normalized Code (standard VLists.db), COUNT(*) FILTER equals
	// COUNT(DISTINCT UPPER(TRIM(Code))) FILTER without building N separate Code B-trees.
	selectExprs := make([]string, 0, 2+2*len(fields))
	selectExprs = append(selectExprs, `COUNT(*)`, `COUNT(DISTINCT UPPER(TRIM(Code)))`)
	for _, field := range fields {
		qCol := vprocore.QuoteHeaderIdentifier(field)
		nonEmpty := fmt.Sprintf(`%s IS NOT NULL AND TRIM(CAST(%s AS TEXT)) <> ''`, qCol, qCol)
		selectExprs = append(selectExprs,
			fmt.Sprintf(`COUNT(DISTINCT TRIM(CAST(%s AS TEXT))) FILTER (WHERE %s)`, qCol, nonEmpty),
			fmt.Sprintf(`COUNT(*) FILTER (WHERE %s)`, nonEmpty),
		)
	}
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s`, strings.Join(selectExprs, ", "), qTbl, baseWhere)

	var totalRows, distinctCodes int
	stats := make([][2]int, len(fields))
	scanDest := make([]any, 0, 2+2*len(fields))
	scanDest = append(scanDest, &totalRows, &distinctCodes)
	for i := range stats {
		scanDest = append(scanDest, &stats[i][0], &stats[i][1])
	}
	if err := q.QueryRowContext(ctx, query).Scan(scanDest...); err != nil {
		return nil, fmt.Errorf("count attribute field stats for %s: %w", sourceTable, err)
	}

	// Fallback when duplicate normalized Code rows exist: deduplicate populated counts in one GROUP BY pass.
	if totalRows != distinctCodes {
		maxExprs := make([]string, len(fields))
		sumExprs := make([]string, len(fields))
		popDest := make([]any, len(fields))
		for i, field := range fields {
			qCol := vprocore.QuoteHeaderIdentifier(field)
			maxExprs[i] = fmt.Sprintf(
				`MAX(CASE WHEN %s IS NOT NULL AND TRIM(CAST(%s AS TEXT)) <> '' THEN 1 ELSE 0 END) AS p%d`,
				qCol, qCol, i,
			)
			sumExprs[i] = fmt.Sprintf(`COALESCE(SUM(p%d), 0)`, i)
			popDest[i] = &stats[i][1]
		}
		dedupQuery := fmt.Sprintf(
			`SELECT %s FROM (SELECT %s FROM %s WHERE %s GROUP BY UPPER(TRIM(Code)))`,
			strings.Join(sumExprs, ", "), strings.Join(maxExprs, ", "), qTbl, baseWhere,
		)
		if err := q.QueryRowContext(ctx, dedupQuery).Scan(popDest...); err != nil {
			return nil, fmt.Errorf("count deduplicated species stats for %s: %w", sourceTable, err)
		}
	}

	return stats, nil
}

func listSpeciesAttributeFieldsCore(ctx context.Context, q attrQueryer, schema string) ([]SpeciesAttributeFieldInfo, error) {
	if ctx == nil {
		return nil, errors.New("listing species attribute fields requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	allowed, err := loadAllowlistedAttributeFields(ctx, q, schema)
	if err != nil {
		return nil, err
	}
	results := make([]SpeciesAttributeFieldInfo, len(allowed))
	var (
		attrIndices []int
		attrFields  []string
		specIndices []int
		specFields  []string
	)
	for i, entry := range allowed {
		results[i] = SpeciesAttributeFieldInfo{
			Field:        entry.field,
			OriginalName: entry.originalName,
			ShortName:    entry.shortName,
			Label:        entry.label,
			SourceTable:  entry.sourceTable,
		}
		if entry.sourceTable == "USysAllSpecs" {
			specIndices = append(specIndices, i)
			specFields = append(specFields, entry.field)
		} else {
			attrIndices = append(attrIndices, i)
			attrFields = append(attrFields, entry.field)
		}
	}

	if len(attrFields) > 0 {
		stats, err := queryTableAttributeFieldStats(ctx, q, schema, "USysSppAttributes", attrFields)
		if err != nil {
			return nil, err
		}
		for i, idx := range attrIndices {
			results[idx].DistinctValues = stats[i][0]
			results[idx].PopulatedCount = stats[i][1]
		}
	}
	if len(specFields) > 0 {
		stats, err := queryTableAttributeFieldStats(ctx, q, schema, "USysAllSpecs", specFields)
		if err != nil {
			return nil, err
		}
		for i, idx := range specIndices {
			results[idx].DistinctValues = stats[i][0]
			results[idx].PopulatedCount = stats[i][1]
		}
	}
	return results, nil
}

func listSpeciesAttributeValuesCore(ctx context.Context, q attrQueryer, schema, fieldName string) ([]SpeciesAttributeValueCount, error) {
	if ctx == nil {
		return nil, errors.New("listing species attribute values requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entry, err := resolveAllowlistedAttributeField(ctx, q, schema, fieldName)
	if err != nil {
		return nil, err
	}
	qTbl := qualifyVListsObject(schema, entry.sourceTable)
	qCol := vprocore.QuoteHeaderIdentifier(entry.field)
	var query string
	if entry.sourceTable == "USysAllSpecs" {
		query = fmt.Sprintf(
			`SELECT TRIM(CAST(%s AS TEXT)) AS val, COUNT(DISTINCT UPPER(TRIM(Code))) AS cnt
			 FROM %s
			 WHERE Code IS NOT NULL AND TRIM(Code) <> ''
			   AND UPPER(COALESCE(Codetype, 'U')) <> 'S'
			   AND %s IS NOT NULL AND TRIM(CAST(%s AS TEXT)) <> ''
			 GROUP BY val
			 ORDER BY val COLLATE NOCASE`,
			qCol, qTbl, qCol, qCol,
		)
	} else {
		query = fmt.Sprintf(
			`SELECT TRIM(CAST(%s AS TEXT)) AS val, COUNT(DISTINCT UPPER(TRIM(Code))) AS cnt
			 FROM %s
			 WHERE Code IS NOT NULL AND TRIM(Code) <> ''
			   AND %s IS NOT NULL AND TRIM(CAST(%s AS TEXT)) <> ''
			 GROUP BY val
			 ORDER BY val COLLATE NOCASE`,
			qCol, qTbl, qCol, qCol,
		)
	}
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query distinct values for %s: %w", entry.field, err)
	}
	defer rows.Close()
	out := []SpeciesAttributeValueCount{}
	for rows.Next() {
		var item SpeciesAttributeValueCount
		if err := rows.Scan(&item.Value, &item.SpeciesCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func normalizeAttributeOperator(raw string) (string, error) {
	norm := strings.ToUpper(strings.Join(strings.Fields(strings.TrimSpace(raw)), " "))
	switch norm {
	case "=", "==":
		return "=", nil
	case "!=", "<>":
		return "!=", nil
	case "LIKE":
		return "LIKE", nil
	case "IN":
		return "IN", nil
	case "NOT_NULL", "IS NOT NULL":
		return "NOT_NULL", nil
	default:
		return "", fmt.Errorf("unsupported attribute operator %q (expected =, !=, LIKE, IN, or NOT_NULL)", raw)
	}
}

func validateTargetLumpCode(raw string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", errors.New("TargetLumpCode must contain valid UTF-8 without NUL characters")
	}
	clean := strings.ToUpper(strings.TrimSpace(raw))
	if clean == "" {
		return "", errors.New("TargetLumpCode must not be empty")
	}
	if len(utf16.Encode([]rune(clean))) > MaxLumpCodeUTF16Units {
		return "", fmt.Errorf("TargetLumpCode %q cannot exceed %d characters", clean, MaxLumpCodeUTF16Units)
	}
	return clean, nil
}

func buildAttributePredicate(qCol, operator, value string, values []string) (string, []any, error) {
	trimmedExpr := `TRIM(CAST(` + qCol + ` AS TEXT))`
	nonEmpty := qCol + ` IS NOT NULL AND ` + trimmedExpr + ` <> ''`
	switch operator {
	case "NOT_NULL":
		return nonEmpty, nil, nil
	case "=":
		v := strings.TrimSpace(value)
		if v == "" {
			return "", nil, errors.New("operator '=' requires a non-empty value")
		}
		return nonEmpty + ` AND UPPER(` + trimmedExpr + `) = UPPER(?)`, []any{v}, nil
	case "!=":
		v := strings.TrimSpace(value)
		if v == "" {
			return "", nil, errors.New("operator '!=' requires a non-empty value")
		}
		return nonEmpty + ` AND UPPER(` + trimmedExpr + `) <> UPPER(?)`, []any{v}, nil
	case "LIKE":
		v := strings.TrimSpace(value)
		if v == "" {
			return "", nil, errors.New("operator 'LIKE' requires a non-empty pattern")
		}
		escaped := strings.ReplaceAll(v, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `*`, `%`)
		escaped = strings.ReplaceAll(escaped, `?`, `_`)
		return nonEmpty + ` AND UPPER(` + trimmedExpr + `) LIKE UPPER(?) ESCAPE '\'`, []any{escaped}, nil
	case "IN":
		cleaned := make([]string, 0, len(values))
		seen := map[string]bool{}
		for _, raw := range values {
			v := strings.TrimSpace(raw)
			if v == "" {
				continue
			}
			u := strings.ToUpper(v)
			if !seen[u] {
				seen[u] = true
				cleaned = append(cleaned, u)
			}
		}
		if len(cleaned) == 0 && strings.TrimSpace(value) != "" {
			for _, part := range strings.Split(value, ",") {
				v := strings.TrimSpace(part)
				if v == "" {
					continue
				}
				u := strings.ToUpper(v)
				if !seen[u] {
					seen[u] = true
					cleaned = append(cleaned, u)
				}
			}
		}
		if len(cleaned) == 0 {
			return "", nil, errors.New("operator 'IN' requires at least one non-empty value")
		}
		placeholders := make([]string, len(cleaned))
		args := make([]any, len(cleaned))
		for i, v := range cleaned {
			placeholders[i] = "?"
			args[i] = v
		}
		return nonEmpty + ` AND UPPER(` + trimmedExpr + `) IN (` + strings.Join(placeholders, ",") + `)`, args, nil
	default:
		return "", nil, fmt.Errorf("unsupported attribute operator %q", operator)
	}
}

func loadVListsSpecsCatalog(ctx context.Context, q attrQueryer, schema string) (map[string]speciesTaxonomyEntry, error) {
	byCode := make(map[string]speciesTaxonomyEntry, 16500)
	hasSpecs, err := vlistsTableExists(ctx, q, schema, "USysAllSpecs")
	if err != nil || !hasSpecs {
		return byCode, err
	}
	rows, err := q.QueryContext(ctx,
		`SELECT Code, OldCode, ScientificName, EnglishName, Lifeform, Codetype
		 FROM `+qualifyVListsObject(schema, "USysAllSpecs")+`
		 WHERE Code IS NOT NULL AND TRIM(Code) <> ''
		 ORDER BY CASE WHEN UPPER(COALESCE(Codetype,'')) = 'U' THEN 0 ELSE 1 END, rowid`)
	if err != nil {
		return nil, fmt.Errorf("read USysAllSpecs: %w", err)
	}
	defer rows.Close()

	var synonyms [][2]string
	for rows.Next() {
		var code string
		var oldCode, sci, eng, codetype sql.NullString
		var lifeform sql.NullInt64
		if err := rows.Scan(&code, &oldCode, &sci, &eng, &lifeform, &codetype); err != nil {
			return nil, err
		}
		upper := strings.ToUpper(strings.TrimSpace(code))
		if upper == "" {
			continue
		}
		var lfPtr *int
		if lifeform.Valid {
			v := int(lifeform.Int64)
			lfPtr = &v
		}
		entry := speciesTaxonomyEntry{
			Code:           upper,
			ScientificName: strings.TrimSpace(sci.String),
			EnglishName:    strings.TrimSpace(eng.String),
			Lifeform:       lfPtr,
			Codetype:       strings.ToUpper(strings.TrimSpace(codetype.String)),
			SourceCatalog:  "VLists",
		}
		if existing, exists := byCode[upper]; !exists || (existing.Codetype != "U" && entry.Codetype == "U") {
			byCode[upper] = entry
		}
		if oldCode.Valid {
			oldUpper := strings.ToUpper(strings.TrimSpace(oldCode.String))
			if oldUpper != "" && oldUpper != upper {
				synonyms = append(synonyms, [2]string{oldUpper, upper})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, syn := range synonyms {
		if _, exists := byCode[syn[0]]; !exists {
			target := byCode[syn[1]]
			target.Code = syn[0]
			target.SourceCatalog = "Synonym"
			byCode[syn[0]] = target
		}
	}
	return byCode, nil
}

func previewAttributeLumpCore(
	ctx context.Context,
	q attrQueryer,
	schema string,
	req AttributeLumpRequest,
	projectSpecies map[string]bool,
) (AttributeLumpPreview, error) {
	if ctx == nil {
		return AttributeLumpPreview{}, errors.New("previewing attribute lump requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return AttributeLumpPreview{}, err
	}
	entry, err := resolveAllowlistedAttributeField(ctx, q, schema, req.Field)
	if err != nil {
		return AttributeLumpPreview{}, err
	}
	op, err := normalizeAttributeOperator(req.Operator)
	if err != nil {
		return AttributeLumpPreview{}, err
	}
	targetLump, err := validateTargetLumpCode(req.TargetLumpCode)
	if err != nil {
		return AttributeLumpPreview{}, err
	}
	qTbl := qualifyVListsObject(schema, entry.sourceTable)
	qCol := vprocore.QuoteHeaderIdentifier(entry.field)
	predSQL, args, err := buildAttributePredicate(qCol, op, req.Value, req.Values)
	if err != nil {
		return AttributeLumpPreview{}, err
	}

	extraWhere := ""
	if entry.sourceTable == "USysAllSpecs" {
		extraWhere = ` AND UPPER(COALESCE(Codetype, 'U')) <> 'S'`
	}
	query := fmt.Sprintf(
		`SELECT UPPER(TRIM(Code)) AS spp, TRIM(CAST(%s AS TEXT)) AS attr_val
		 FROM %s
		 WHERE Code IS NOT NULL AND TRIM(Code) <> ''%s AND (%s)
		 ORDER BY spp COLLATE BINARY`,
		qCol, qTbl, extraWhere, predSQL,
	)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return AttributeLumpPreview{}, fmt.Errorf("query attribute matches for %s: %w", entry.field, err)
	}
	type rawMatch struct {
		code string
		val  string
	}
	var rawMatches []rawMatch
	seen := map[string]bool{}
	if scanErr := func() (closeErr error) {
		defer func() { closeErr = errors.Join(closeErr, rows.Close()) }()
		for rows.Next() {
			var code, val string
			if err := rows.Scan(&code, &val); err != nil {
				return err
			}
			if code == "" || seen[code] {
				continue
			}
			// Enforce VP08 UTF-16 Species <= 8 code-unit bound and never self-map SppCode -> SppCode.
			if len(utf16.Encode([]rune(code))) > MaxSppCodeUTF16Units || strings.EqualFold(code, targetLump) {
				continue
			}
			if projectSpecies != nil && !projectSpecies[code] {
				continue
			}
			seen[code] = true
			rawMatches = append(rawMatches, rawMatch{code: code, val: val})
		}
		return rows.Err()
	}(); scanErr != nil {
		return AttributeLumpPreview{}, scanErr
	}

	catalog, err := loadVListsSpecsCatalog(ctx, q, schema)
	if err != nil {
		return AttributeLumpPreview{}, err
	}

	matches := make([]AttributeLumpMatch, 0, len(rawMatches))
	for _, rm := range rawMatches {
		m := AttributeLumpMatch{
			SppCode:        rm.code,
			TargetLumpCode: targetLump,
			AttributeValue: rm.val,
			SourceCatalog:  "USysSppAttributes",
		}
		if spec, ok := catalog[rm.code]; ok {
			m.ScientificName = spec.ScientificName
			m.EnglishName = spec.EnglishName
			m.Lifeform = spec.Lifeform
			m.SourceCatalog = spec.SourceCatalog
		}
		matches = append(matches, m)
	}

	return AttributeLumpPreview{
		Field:          entry.field,
		Operator:       op,
		TargetLumpCode: targetLump,
		MatchedCount:   len(matches),
		Matches:        matches,
	}, nil
}

// ListSpeciesAttributeFieldsFromDB lists allowlisted species attribute fields from a VLists.db handle.
func ListSpeciesAttributeFieldsFromDB(ctx context.Context, vlistsDB *sql.DB) ([]SpeciesAttributeFieldInfo, error) {
	if vlistsDB == nil {
		return nil, errors.New("VLists database handle is required")
	}
	return listSpeciesAttributeFieldsCore(ctx, vlistsDB, "")
}

// ListSpeciesAttributeValuesFromDB returns distinct non-empty values and species counts for one allowlisted attribute field.
func ListSpeciesAttributeValuesFromDB(ctx context.Context, vlistsDB *sql.DB, fieldName string) ([]SpeciesAttributeValueCount, error) {
	if vlistsDB == nil {
		return nil, errors.New("VLists database handle is required")
	}
	return listSpeciesAttributeValuesCore(ctx, vlistsDB, "", fieldName)
}

// PreviewAttributeLumpFromDB evaluates an attribute query directly against a VLists.db handle.
func PreviewAttributeLumpFromDB(ctx context.Context, vlistsDB *sql.DB, req AttributeLumpRequest) (AttributeLumpPreview, error) {
	if vlistsDB == nil {
		return AttributeLumpPreview{}, errors.New("VLists database handle is required")
	}
	return previewAttributeLumpCore(ctx, vlistsDB, "", req, nil)
}

type lumpApplyExec interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
}

func applyAttributeLumpInTx(
	ctx context.Context,
	exec lumpApplyExec,
	projectName string,
	lumpTable string,
	user string,
	preview AttributeLumpPreview,
	overwriteExisting bool,
) (AttributeLumpApplyResult, error) {
	_, normTable, err := normalizeLumpBaseName(lumpTable)
	if err != nil {
		return AttributeLumpApplyResult{}, err
	}
	var actual string
	if err := exec.QueryRowContext(ctx,
		`SELECT name FROM sqlite_master WHERE type='table' AND name COLLATE NOCASE=?`,
		normTable,
	).Scan(&actual); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AttributeLumpApplyResult{}, fmt.Errorf("lump table %s does not exist in the project database", normTable)
		}
		return AttributeLumpApplyResult{}, err
	}
	quoted := vprocore.QuoteHeaderIdentifier(actual)

	// Read existing SppCode rows inside the IMMEDIATE write transaction so merge is atomic.
	type existingRow struct {
		lumpCode string
		use      bool
	}
	existing := map[string]existingRow{}
	eRows, err := exec.QueryContext(ctx,
		`SELECT COALESCE(LumpCode,''), COALESCE(SppCode,''),
		        CASE WHEN "Use" IS NULL THEN NULL WHEN typeof("Use")='text' THEN "Use" ELSE CAST("Use" AS INTEGER) END
		 FROM `+quoted)
	if err != nil {
		return AttributeLumpApplyResult{}, err
	}
	if scanErr := func() (closeErr error) {
		defer func() { closeErr = errors.Join(closeErr, eRows.Close()) }()
		for eRows.Next() {
			var lc, sc string
			var rawUse any
			if err := eRows.Scan(&lc, &sc, &rawUse); err != nil {
				return err
			}
			key := strings.ToUpper(strings.TrimSpace(sc))
			if key != "" {
				existing[key] = existingRow{
					lumpCode: strings.ToUpper(strings.TrimSpace(lc)),
					use:      normalizeAccessBool(rawUse),
				}
			}
		}
		return eRows.Err()
	}(); scanErr != nil {
		return AttributeLumpApplyResult{}, scanErr
	}

	insertStmt, err := exec.PrepareContext(ctx, `INSERT INTO `+quoted+` ("LumpCode", "SppCode", "Use") VALUES (?, ?, ?)`)
	if err != nil {
		return AttributeLumpApplyResult{}, err
	}
	defer insertStmt.Close()

	updateStmt, err := exec.PrepareContext(ctx, `UPDATE `+quoted+` SET "LumpCode"=?, "Use"=? WHERE SppCode COLLATE NOCASE=?`)
	if err != nil {
		return AttributeLumpApplyResult{}, err
	}
	defer updateStmt.Close()

	res := AttributeLumpApplyResult{
		TableName:      actual,
		TargetLumpCode: preview.TargetLumpCode,
		MatchedCount:   len(preview.Matches),
	}

	for _, m := range preview.Matches {
		lumpCode, sppCode, vErr := ValidateLumpCodes(preview.TargetLumpCode, m.SppCode)
		if vErr != nil {
			res.SkippedCount++
			continue
		}
		if prev, exists := existing[sppCode]; exists {
			if !overwriteExisting {
				res.SkippedCount++
				continue
			}
			if prev.lumpCode == lumpCode && prev.use {
				res.SkippedCount++
				continue
			}
			if _, uErr := updateStmt.ExecContext(ctx, lumpCode, accessBoolToInt(true), sppCode); uErr != nil {
				return AttributeLumpApplyResult{}, fmt.Errorf("update %s -> %s: %w", sppCode, lumpCode, uErr)
			}
			existing[sppCode] = existingRow{lumpCode: lumpCode, use: true}
			res.UpdatedCount++
			continue
		}
		if _, iErr := insertStmt.ExecContext(ctx, lumpCode, sppCode, accessBoolToInt(true)); iErr != nil {
			return AttributeLumpApplyResult{}, fmt.Errorf("insert %s -> %s: %w", sppCode, lumpCode, iErr)
		}
		existing[sppCode] = existingRow{lumpCode: lumpCode, use: true}
		res.InsertedCount++
	}

	// Write canonical <Project>_Audit provenance inside the same BEGIN IMMEDIATE transaction when present.
	if (res.InsertedCount > 0 || res.UpdatedCount > 0) && strings.TrimSpace(projectName) != "" {
		auditTable := projectName + "_Audit"
		var hasAudit bool
		if err := exec.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name COLLATE BINARY=?)`,
			auditTable,
		).Scan(&hasAudit); err != nil {
			return AttributeLumpApplyResult{}, err
		}
		if hasAudit {
			actor := strings.TrimSpace(user)
			if actor == "" {
				actor = "VPro"
			}
			editField := "AttributeLump"
			beforeSummary := fmt.Sprintf("rows=%d", len(existing)-res.InsertedCount)
			afterSummary := fmt.Sprintf("%s %s -> %s (inserted=%d, updated=%d, skipped=%d)",
				preview.Field, preview.Operator, preview.TargetLumpCode, res.InsertedCount, res.UpdatedCount, res.SkippedCount)
			auditID, aErr := vprocore.RecordAudit(ctx, exec, vprocore.AuditWriteEntry{
				Project:    projectName,
				User:       actor,
				PlotNumber: nil,
				Table:      actual,
				EditField:  &editField,
				BeforeEdit: beforeSummary,
				AfterEdit:  afterSummary,
				Restore:    0,
				Flag:       0,
			})
			if aErr != nil {
				return AttributeLumpApplyResult{}, fmt.Errorf("record attribute lump audit: %w", aErr)
			}
			res.AuditRowID = auditID
		}
	}

	return res, nil
}

// ApplyAttributeLumpToDB atomically (BEGIN IMMEDIATE + <Project>_Audit) inserts/merges non-duplicate
// (LumpCode, SppCode) rows matching req from vlistsDB into lumpTable in projectDB.
func ApplyAttributeLumpToDB(
	ctx context.Context,
	projectDB *sql.DB,
	vlistsDB *sql.DB,
	projectName string,
	lumpTable string,
	user string,
	req AttributeLumpRequest,
) (AttributeLumpApplyResult, error) {
	if projectDB == nil || vlistsDB == nil {
		return AttributeLumpApplyResult{}, errors.New("both projectDB and vlistsDB handles are required")
	}
	preview, err := PreviewAttributeLumpFromDB(ctx, vlistsDB, req)
	if err != nil {
		return AttributeLumpApplyResult{}, err
	}
	conn, err := projectDB.Conn(ctx)
	if err != nil {
		return AttributeLumpApplyResult{}, err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return AttributeLumpApplyResult{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), `ROLLBACK`)
		}
	}()

	res, err := applyAttributeLumpInTx(ctx, conn, projectName, lumpTable, user, preview, req.OverwriteExisting)
	if err != nil {
		return AttributeLumpApplyResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return AttributeLumpApplyResult{}, err
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return AttributeLumpApplyResult{}, err
	}
	committed = true
	return res, nil
}

// ListSpeciesAttributeFields returns curated, allowlisted species attribute fields from the active VLists.db.
func ListSpeciesAttributeFields(s *vprocore.ContextService, ctx context.Context, contextID string) ([]SpeciesAttributeFieldInfo, error) {
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) ([]SpeciesAttributeFieldInfo, error) {
		owner := plots.Projects.Sqlite
		return vprocore.WithReadSnapshotValue(ctx, owner, func(tx *sql.Tx) ([]SpeciesAttributeFieldInfo, error) {
			return listSpeciesAttributeFieldsCore(ctx, tx, "VLists")
		})
	})
}

// ListSpeciesAttributeValues returns distinct non-empty values and species counts for one allowlisted attribute field.
func ListSpeciesAttributeValues(s *vprocore.ContextService, ctx context.Context, contextID, fieldName string) ([]SpeciesAttributeValueCount, error) {
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) ([]SpeciesAttributeValueCount, error) {
		owner := plots.Projects.Sqlite
		return vprocore.WithReadSnapshotValue(ctx, owner, func(tx *sql.Tx) ([]SpeciesAttributeValueCount, error) {
			return listSpeciesAttributeValuesCore(ctx, tx, "VLists", fieldName)
		})
	})
}

func readActiveProjectSpeciesSet(ctx context.Context, tx *sql.Tx, project string) (map[string]bool, error) {
	vegTable := "project." + vprocore.QuoteHeaderIdentifier(project+"_Veg")
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT UPPER(TRIM(Species)) FROM `+vegTable+` WHERE Species IS NOT NULL AND TRIM(Species) <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[string]bool{}
	for rows.Next() {
		var spp string
		if err := rows.Scan(&spp); err != nil {
			return nil, err
		}
		if spp != "" {
			set[spp] = true
		}
	}
	return set, rows.Err()
}

// PreviewAttributeLump previews matching USysAllSpecs/USysSppAttributes species for an attribute-query lump rule.
func PreviewAttributeLump(s *vprocore.ContextService, ctx context.Context, contextID string, req AttributeLumpRequest) (AttributeLumpPreview, error) {
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (AttributeLumpPreview, error) {
		owner := plots.Projects.Sqlite
		return vprocore.WithReadSnapshotValue(ctx, owner, func(tx *sql.Tx) (AttributeLumpPreview, error) {
			var projectSpp map[string]bool
			if req.ScopeToProjectSpecies {
				var err error
				projectSpp, err = readActiveProjectSpeciesSet(ctx, tx, owner.Selection.Project)
				if err != nil {
					return AttributeLumpPreview{}, err
				}
			}
			return previewAttributeLumpCore(ctx, tx, "VLists", req, projectSpp)
		})
	})
}

// ApplyAttributeLump atomically (BEGIN IMMEDIATE + <Project>_Audit) inserts/merges matching species
// from VLists.USysSppAttributes into the selected <Project>_<Lump> table in the active project database.
func ApplyAttributeLump(s *vprocore.ContextService, ctx context.Context, contextID, lumpTable string, req AttributeLumpRequest) (AttributeLumpApplyResult, error) {
	preview, err := PreviewAttributeLump(s, ctx, contextID, req)
	if err != nil {
		return AttributeLumpApplyResult{}, err
	}
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (AttributeLumpApplyResult, error) {
		owner := plots.Projects.Sqlite
		var result AttributeLumpApplyResult
		if err := withImmediateProjectWriteTx(ctx, owner, func(wtx *vprocore.WriteTx) error {
			var aErr error
			result, aErr = applyAttributeLumpInTx(ctx, wtx, owner.Selection.Project, lumpTable, plots.CurrentUser, preview, req.OverwriteExisting)
			return aErr
		}); err != nil {
			return AttributeLumpApplyResult{}, err
		}
		return result, nil
	})
}
