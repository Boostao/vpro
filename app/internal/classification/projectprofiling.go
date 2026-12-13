package classification

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/mattn/go-sqlite3"
)

type ProfileLumpChoice struct {
	Role     string `json:"role"`
	Table    string `json:"table"`
	Location string `json:"location"`
	RowCount int    `json:"rowCount"`
}

type ProjectPlotProfileRunRequest struct {
	OriginalRules     vprocore.ProjectMetadataTable  `json:"originalRules"`
	ProjectLump       *vprocore.ProjectMetadataTable `json:"projectLump"`
	Subvarieties      bool                           `json:"subvarieties"`
	StartWithAllPlots bool                           `json:"startWithAllPlots,omitempty"`
	LumpTable         string                         `json:"lumpTable,omitempty"`
}

func (r *ProjectPlotProfileRunRequest) UnmarshalJSON(data []byte) error {
	type plain ProjectPlotProfileRunRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type ProjectPlotProfileStep struct {
	RowID     string `json:"rowId"`
	Order     int16  `json:"order"`
	Operation string `json:"operation"`
	PlotCount int    `json:"plotCount"`
	Remaining int    `json:"remaining"`
}

type ProjectPlotProfileResult struct {
	Project     string                   `json:"project"`
	Table       string                   `json:"table"`
	SU          string                   `json:"su"`
	TotalPlots  int                      `json:"totalPlots"`
	PlotNumbers []string                 `json:"plotNumbers"`
	Steps       []ProjectPlotProfileStep `json:"steps"`
}

func ReviewProjectPlotProfileLump(s *vprocore.ContextService, ctx context.Context, contextID string) (vprocore.ProjectMetadataTable, error) {
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (vprocore.ProjectMetadataTable, error) {
		return readProjectProfileLump(ctx, plots.Projects.Sqlite, "")
	})
}

// ReviewProjectPlotProfileLumpTable reads an explicitly selected project or attached *_Lump table.
func ReviewProjectPlotProfileLumpTable(s *vprocore.ContextService, ctx context.Context, contextID, location string) (vprocore.ProjectMetadataTable, error) {
	if strings.EqualFold(strings.TrimSpace(location), "None") {
		return vprocore.ProjectMetadataTable{}, errors.New("None lump selection has no stored lump rows to review")
	}
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (vprocore.ProjectMetadataTable, error) {
		return readProjectProfileLump(ctx, plots.Projects.Sqlite, location)
	})
}

// ListProjectPlotProfileLumpTables lists "None" plus every project and attached *_Lump table
// exposing LumpCode, SppCode, and Use columns.
func ListProjectPlotProfileLumpTables(s *vprocore.ContextService, ctx context.Context, contextID string) ([]ProfileLumpChoice, error) {
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) ([]ProfileLumpChoice, error) {
		c := plots.Projects.Sqlite
		unlock, err := c.AcquireMutex(ctx)
		if err != nil {
			return nil, err
		}
		defer unlock()
		conn := c.CoordinatorWhileLocked()
		if err := vprocore.ProfileOwnedFiles(c); err != nil {
			return nil, err
		}
		choices := []ProfileLumpChoice{{Role: "None", Table: "None", Location: "None"}}
		roles := []string{"project", "su", "hierarchy", "profile", "VPro64", "VLists", "VUser"}
		seenFiles := map[string]bool{}
		for _, role := range roles {
			if c.Attachments[role] == "" {
				continue
			}
			// Deduplicate roles sharing the same underlying SQLite file (e.g. project and su).
			dup := false
			if info := c.AttachmentInfo[role]; info != nil {
				for priorRole := range seenFiles {
					if priorInfo := c.AttachmentInfo[priorRole]; priorInfo != nil && os.SameFile(info, priorInfo) {
						dup = true
						break
					}
				}
			}
			if dup {
				continue
			}
			seenFiles[role] = true
			rows, err := conn.QueryContext(ctx,
				`SELECT name FROM `+vprocore.QuoteHeaderIdentifier(role)+`.sqlite_master WHERE type='table' AND name LIKE '%\_Lump' ESCAPE '\' ORDER BY name COLLATE NOCASE`)
			if err != nil {
				continue
			}
			var candidates []string
			if err := func() error {
				defer rows.Close()
				for rows.Next() {
					var name string
					if err := rows.Scan(&name); err == nil {
						candidates = append(candidates, name)
					}
				}
				return rows.Err()
			}(); err != nil {
				return nil, err
			}
			for _, name := range candidates {
				if err := c.RequireColumns(ctx, role, name, []string{"LumpCode", "SppCode", "Use"}); err != nil {
					continue
				}
				var count int
				_ = conn.QueryRowContext(ctx,
					`SELECT COUNT(*) FROM `+vprocore.QuoteHeaderIdentifier(role)+`.`+vprocore.QuoteHeaderIdentifier(name)).Scan(&count)
				loc := name
				if role != "project" {
					loc = role + "." + name
				}
				choices = append(choices, ProfileLumpChoice{Role: role, Table: name, Location: loc, RowCount: count})
			}
		}
		return choices, nil
	})
}

var allowedProfileLumpRoles = []string{"project", "su", "hierarchy", "profile", "VPro64", "VLists", "VUser"}

func resolveProfileLumpLocation(c *vprocore.SqliteContext, location string) (string, string, error) {
	trimmed := strings.TrimSpace(location)
	if trimmed == "" {
		return "project", c.Selection.Project + "_Lump", nil
	}
	role := "project"
	table := trimmed
	if dot := strings.IndexByte(trimmed, '.'); dot >= 0 {
		role = strings.TrimSpace(trimmed[:dot])
		table = strings.TrimSpace(trimmed[dot+1:])
	}
	if !slices.Contains(allowedProfileLumpRoles, role) {
		return "", "", fmt.Errorf("unsupported lump database role %q", role)
	}
	if table == "" || !strings.HasSuffix(table, "_Lump") || strings.ContainsAny(table, "\x00.`\"") {
		return "", "", fmt.Errorf("invalid lump table name %q", table)
	}
	return role, table, nil
}

func readProjectProfileLump(ctx context.Context, c *vprocore.SqliteContext, location string) (vprocore.ProjectMetadataTable, error) {
	role, table, err := resolveProfileLumpLocation(c, location)
	if err != nil {
		return vprocore.ProjectMetadataTable{}, err
	}
	if err := c.RequireColumns(ctx, role, table, []string{"LumpCode", "SppCode", "Use"}); err != nil {
		return vprocore.ProjectMetadataTable{}, fmt.Errorf("explicit lump table %s.%s unavailable: %w", role, table, err)
	}
	return vprocore.WithCoordinatorConnValue(ctx, c, func(conn *sql.Conn) (vprocore.ProjectMetadataTable, error) {
		return vprocore.ReadSQLiteStorageRows(ctx, conn, role, table, "", nil, "")
	})
}

func RunProjectPlotProfile(s *vprocore.ContextService, ctx context.Context, contextID string, request ProjectPlotProfileRunRequest) (ProjectPlotProfileResult, error) {
	return CtxRunProjectPlotProfile(s, ctx, contextID, request, nil)
}

func CtxRunProjectPlotProfile(s *vprocore.ContextService, ctx context.Context, contextID string, request ProjectPlotProfileRunRequest,
	observe func(*sql.Tx, ProjectPlotProfileResult) error) (ProjectPlotProfileResult, error) {
	return RunProjectPlotProfileAfter(s, ctx, contextID, request, observe, nil)
}

func RunProjectPlotProfileAfter(s *vprocore.ContextService, ctx context.Context, contextID string, request ProjectPlotProfileRunRequest,
	observe func(*sql.Tx, ProjectPlotProfileResult) error, after func(*vprocore.SqliteContext) error) (ProjectPlotProfileResult, error) {
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (result ProjectPlotProfileResult, resultErr error) {
		owner := plots.Projects.Sqlite
		if err := vprocore.ProfileOwnedFiles(owner); err != nil {
			return result, err
		}
		job, err := vprocore.NewSQLiteContext(ctx, owner.Selection, plots.Projects.SupportPaths, owner.Profile)
		if err != nil {
			return result, err
		}
		defer func() {
			resultErr = errors.Join(resultErr, job.Close())
			if resultErr != nil {
				result = ProjectPlotProfileResult{}
			}
		}()
		jobConn := job.CoordinatorWhileLocked()
		if err := registerProfileFunctions(jobConn); err != nil {
			return result, err
		}
		tx, err := jobConn.BeginTx(ctx, nil)
		if err != nil {
			return result, err
		}
		defer func() {
			err := tx.Rollback()
			if !errors.Is(err, sql.ErrTxDone) {
				resultErr = errors.Join(resultErr, err)
			}
			if resultErr != nil {
				result = ProjectPlotProfileResult{}
			}
		}()
		role, table, err := job.ProfileLocation()
		if err != nil {
			return result, err
		}
		fresh, err := vprocore.ReadSQLiteStorageRows(ctx, tx, role, table, "", nil, "Order")
		if err != nil {
			return result, err
		}
		if !reflect.DeepEqual(request.OriginalRules, fresh) {
			return result, errors.New("profile rules/schema/counts changed since review; reload before running")
		}
		env, err := vprocore.ReadSQLiteStorageColumns(ctx, tx, "temp", "USysEnv")
		if err != nil {
			return result, err
		}
		schemas := profileTableSchemas{
			project: job.Selection.Project,
			env:     env,
		}
		if humusCols, hErr := vprocore.ReadSQLiteStorageColumns(ctx, tx, "project", job.Selection.Project+"_Humus"); hErr == nil {
			schemas.humus = humusCols
		}
		if mineralCols, mErr := vprocore.ReadSQLiteStorageColumns(ctx, tx, "project", job.Selection.Project+"_Mineral"); mErr == nil {
			schemas.mineral = mineralCols
		}
		if adminCols, aErr := vprocore.ReadSQLiteStorageColumns(ctx, tx, "project", job.Selection.Project+"_Admin"); aErr == nil {
			schemas.admin = adminCols
		}
		rules, err := compilePlotProfileRulesWithSchemas(fresh, schemas)
		if err != nil {
			return result, err
		}
		needsLump := false
		for _, rule := range rules {
			needsLump = needsLump || rule.table == "Lump"
		}
		lumpLocation := strings.TrimSpace(request.LumpTable)
		lumpNone := strings.EqualFold(lumpLocation, "None")
		var lumpRelation string
		if lumpNone {
			if request.ProjectLump != nil {
				return result, errors.New("project lump snapshot cannot be supplied when LumpTable is None")
			}
			if needsLump && !request.Subvarieties {
				return result, errors.New("profile contains Lump rules but LumpTable is None; select a *_Lump table or enable Subvarieties")
			}
		} else {
			lumpRole, lumpName, lErr := resolveProfileLumpLocation(job, lumpLocation)
			if lErr != nil {
				return result, lErr
			}
			if needsLump && request.ProjectLump == nil {
				return result, errors.New("explicitly review and select a lump table before running Lump rules")
			}
			if request.ProjectLump != nil {
				if err := job.RequireColumns(ctx, lumpRole, lumpName, []string{"LumpCode", "SppCode", "Use"}); err != nil {
					return result, fmt.Errorf("selected lump table %s.%s unavailable: %w", lumpRole, lumpName, err)
				}
				lump, err := vprocore.ReadSQLiteStorageRows(ctx, tx, lumpRole, lumpName, "", nil, "")
				if err != nil {
					return result, err
				}
				if !reflect.DeepEqual(*request.ProjectLump, lump) {
					return result, errors.New("lump definitions/schema changed since review; review again")
				}
			}
			lumpRelation = vprocore.QuoteHeaderIdentifier(lumpRole) + "." + vprocore.QuoteHeaderIdentifier(lumpName)
		}
		if request.Subvarieties {
			if !lumpNone && request.ProjectLump == nil {
				return result, errors.New("subvariety combination requires explicit lump review unless LumpTable is None")
			}
			lumpRelation, err = createProfileCombinedLump(ctx, tx, lumpRelation)
			if err != nil {
				return result, err
			}
		}
		scope, err := queryProfilePlots(ctx, tx, "SELECT PlotNumber FROM USysEnv", nil)
		if err != nil {
			return result, err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE VProProfileRunPlots(PlotNumber TEXT COLLATE BINARY PRIMARY KEY)`); err != nil {
			return result, err
		}
		if request.StartWithAllPlots {
			if _, err := tx.ExecContext(ctx, `INSERT INTO VProProfileRunPlots SELECT PlotNumber FROM USysEnv`); err != nil {
				return result, err
			}
		}
		result = ProjectPlotProfileResult{Project: job.Selection.Project, Table: table, SU: job.Selection.SU,
			TotalPlots: len(scope), PlotNumbers: []string{}, Steps: []ProjectPlotProfileStep{}}
		for _, rule := range rules {
			if err := ctx.Err(); err != nil {
				return ProjectPlotProfileResult{}, err
			}
			query, args := profileMatchQueryWithSchemas(rule, schemas, lumpRelation)
			matches, err := queryProfilePlots(ctx, tx, query, args)
			if err != nil {
				return ProjectPlotProfileResult{}, fmt.Errorf("profile row %s (Order %d) failed; no stored data changed: %w", rule.rowID, rule.order, err)
			}
			if err := applyProfileStep(ctx, tx, rule, matches); err != nil {
				return ProjectPlotProfileResult{}, err
			}
			var remaining int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM VProProfileRunPlots`).Scan(&remaining); err != nil {
				return ProjectPlotProfileResult{}, err
			}
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT changes()`).Scan(&count); err != nil {
				return ProjectPlotProfileResult{}, err
			}
			if rule.operation == "Common plots" {
				count = remaining
			}
			result.Steps = append(result.Steps, ProjectPlotProfileStep{rule.rowID, rule.order, rule.operation, count, remaining})
		}
		result.PlotNumbers, err = queryProfilePlots(ctx, tx, `SELECT PlotNumber FROM VProProfileRunPlots ORDER BY PlotNumber COLLATE BINARY`, nil)
		if err != nil {
			return ProjectPlotProfileResult{}, err
		}
		if observe != nil {
			if err := observe(tx, result); err != nil {
				return ProjectPlotProfileResult{}, err
			}
		}
		if err := vprocore.ProfileOwnedFiles(owner); err != nil {
			return ProjectPlotProfileResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return ProjectPlotProfileResult{}, err
		}
		if after != nil {
			if err := job.Close(); err != nil {
				return ProjectPlotProfileResult{}, err
			}
			if err := after(owner); err != nil {
				return ProjectPlotProfileResult{}, err
			}
		}
		return result, nil
	})
}

func queryProfilePlots(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string, args []any) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plots, seen := []string{}, map[string]bool{}
	if err := func() (scanErr error) {
		defer func() { scanErr = errors.Join(scanErr, rows.Close()) }()
		for rows.Next() {
			var raw any
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			value, valid := raw.(string)
			if !valid || value == "" || !utf8.ValidString(value) {
				return errors.New("profile scope contains unsupported/invalid plot identity; no identity was repaired")
			}
			if seen[value] {
				return errors.New("profile query has ambiguous duplicate plot identities")
			}
			seen[value] = true
			plots = append(plots, value)
		}
		return rows.Err()
	}(); err != nil {
		return nil, err
	}
	return plots, nil
}

// go-sqlite3's generic function argument represents SQL NULL as a nil []byte.

func profileMax(values ...any) (float64, error) {
	var maximum float32
	for _, value := range values {
		raw, err := vprocore.ProfileNumeric(value)
		if err != nil {
			return 0, err
		}
		if vprocore.ProfileDriverNull(raw) {
			continue
		}
		number := raw.(float64)
		if number > float64(maximum) {
			maximum = float32(number)
			if math.IsInf(float64(maximum), 0) {
				return 0, errors.New("source MadMax Single overflow")
			}
		}
	}
	return float64(maximum), nil
}

func profileSingleSum(values ...any) (float64, error) {
	sum, _, err := profileSingleSumNumber(values...)
	return sum, err
}

func profileSingleSumNumber(values ...any) (float64, int, error) {
	var sum float64
	precision := 7
	for _, value := range values {
		raw, err := vprocore.ProfileNumeric(value)
		if err != nil {
			return 0, 0, err
		}
		if vprocore.ProfileDriverNull(raw) {
			continue
		}
		number := float32(raw.(float64))
		if math.IsInf(float64(number), 0) {
			return 0, 0, errors.New("source SINGLE cover value overflow")
		}
		next := sum + float64(number)
		if precision == 7 {
			narrowed := float32(next)
			if math.IsInf(float64(narrowed), 0) {
				precision = 15
			} else {
				next = float64(narrowed)
			}
		}
		sum = next
	}
	return sum, precision, nil
}

func profileSingleSumDecimalCompare(literal string, values ...any) (any, error) {
	sum, precision, err := profileSingleSumNumber(values...)
	if err != nil {
		return nil, err
	}
	return vprocore.SourceProfileDecimalCompare(sum, literal, precision, 255)
}

func registerProfileFunctions(conn *sql.Conn) error {
	return conn.Raw(func(raw any) error {
		driver, valid := raw.(*sqlite3.SQLiteConn)
		if !valid {
			return errors.New("profile runner requires the owned SQLite driver")
		}
		for _, function := range []struct {
			name string
			run  any
		}{
			{"vpro_profile_number", vprocore.ProfileNumeric}, {"vpro_profile_max", profileMax},
			{"vpro_profile_env_decimal_compare", vprocore.ProfileEnvDecimalCompare},
			{"vpro_profile_cover_decimal_compare", vprocore.ProfileCoverDecimalCompare},
			{"vpro_profile_cover_single_decimal_compare", vprocore.ProfileCoverSingleDecimalCompare},
			{"vpro_profile_single_sum", profileSingleSum},
			{"vpro_profile_single_sum_decimal_compare", profileSingleSumDecimalCompare},
			{"vpro_profile_text", func(raw any) (any, error) {
				if vprocore.ProfileDriverNull(raw) {
					return nil, nil
				}
				value, valid := raw.(string)
				if !valid || !profileASCII(value) {
					return nil, errors.New("non-ASCII/non-text comparison remains unavailable; no stored value was converted")
				}
				return value, nil
			}},
			{"vpro_profile_bool", func(raw any) (any, error) {
				if vprocore.ProfileDriverNull(raw) {
					return nil, nil
				}
				value, valid := raw.(int64)
				if !valid || value != -1 && value != 0 && value != 1 {
					return nil, errors.New("unsupported historical BOOLEAN storage")
				}
				if value == 1 {
					value = -1
				}
				return value, nil
			}},
		} {
			if err := driver.RegisterFunc(function.name, function.run, true); err != nil {
				return err
			}
		}
		return nil
	})
}

func createProfileCombinedLump(ctx context.Context, tx *sql.Tx, lump string) (string, error) {
	query := `CREATE TEMP VIEW VProProfileCombinedLump AS
		SELECT DISTINCT substr(vpro_profile_text(s.Code),1,length(s.Code)-1) AS LumpCode,s.Code AS SppCode
		FROM "VLists".USysAllSpecs s
		WHERE substr(vpro_profile_text(s.Code),-1)<'9'`
	if lump != "" {
		query += `
		AND NOT EXISTS(SELECT 1 FROM ` + lump + ` l WHERE vpro_profile_bool(l."Use")=-1
			AND vpro_profile_text(l.SppCode) COLLATE NOCASE=vpro_profile_text(s.Code) COLLATE NOCASE)
		UNION SELECT DISTINCT LumpCode,SppCode FROM ` + lump + ` WHERE vpro_profile_bool("Use")=-1`
	}
	if _, err := tx.ExecContext(ctx, query); err != nil {
		return "", err
	}
	return "VProProfileCombinedLump", nil
}

func profileMatchQuery(rule plotProfileRule, env []vprocore.ProjectMetadataColumn, lump string) (string, []any) {
	return profileMatchQueryWithSchemas(rule, profileTableSchemas{env: env}, lump)
}

func profileFieldPredicate(rule plotProfileRule, qualifiedField string, columns []vprocore.ProjectMetadataColumn) (string, []any) {
	field := qualifiedField
	switch rule.criterion.(type) {
	case string:
		field = "vpro_profile_text(" + field + ") COLLATE NOCASE"
	default:
		boolean := false
		for _, column := range columns {
			boolean = boolean || column.Name == rule.field && strings.Contains(strings.ToUpper(column.DeclaredType), "BOOL")
		}
		if boolean {
			field = "vpro_profile_bool(" + field + ")"
		} else {
			field = "vpro_profile_number(" + field + ")"
		}
	}
	operator, value := rule.operator, rule.criterion
	if numeric, valid := value.(vprocore.ProfileSQLNumber); valid {
		if numeric.Decimal != "" {
			return "vpro_profile_env_decimal_compare(" + field + ",?) " + operator + " 0", []any{numeric.Decimal}
		}
		value = numeric.Value
	}
	if operator == "Like" || operator == "Not Like" {
		// Accept Access '*'/'?' and SQL/R '%' wildcards against SQLite GLOB.
		field = "lower(" + field + ")"
		operator = "GLOB"
		if rule.operator == "Not Like" {
			operator = "NOT GLOB"
		}
		value = strings.ReplaceAll(strings.ToLower(value.(string)), "%", "*")
	}
	return field + " " + operator + " ?", []any{value}
}

func profilePhysicalRelation(project, suffix, fallbackView string) string {
	if project != "" {
		return `"project".` + vprocore.QuoteHeaderIdentifier(project+"_"+suffix)
	}
	return vprocore.QuoteHeaderIdentifier(fallbackView)
}

func profileMatchQueryWithSchemas(rule plotProfileRule, schemas profileTableSchemas, lump string) (string, []any) {
	if isProfileFieldTable(rule.table) {
		cols := schemas.columnsForRule(rule)
		quotedCol := vprocore.QuoteHeaderIdentifier(rule.field)
		if rule.table == "Env" || (rule.table == "Admin" && rule.adminFromEnv) {
			if rule.envNull {
				return `SELECT PlotNumber FROM USysEnv WHERE ` + quotedCol + ` IS NULL`, nil
			}
			pred, args := profileFieldPredicate(rule, quotedCol, cols)
			return `SELECT PlotNumber FROM USysEnv WHERE ` + pred, args
		}
		var rel, keyCol string
		switch rule.table {
		case "Humus":
			rel = profilePhysicalRelation(schemas.project, "Humus", "USysHumus")
			keyCol = `"PlotNumber"`
		case "Mineral":
			rel = profilePhysicalRelation(schemas.project, "Mineral", "USysMineral")
			keyCol = `"PlotNumber"`
		case "Admin":
			rel = profilePhysicalRelation(schemas.project, "Admin", "USysAdmin")
			keyCol = `"Plot"`
		}
		joinPred := vprocore.ExactTextPlotJoin("e.PlotNumber", "t."+keyCol)
		if rule.envNull {
			if rule.table == "Admin" {
				return `SELECT DISTINCT e.PlotNumber FROM USysEnv AS e INNER JOIN ` + rel + ` AS t ON ` + joinPred +
					` WHERE t.` + quotedCol + ` IS NULL`, nil
			}
			// For 1:N soil horizon tables (Humus/Mineral), IS NULL matches plots with no
			// non-null value across any horizon (including plots with zero horizons), matching r/R/profiling.R.
			return `SELECT DISTINCT e.PlotNumber FROM USysEnv AS e WHERE NOT EXISTS (` +
				`SELECT 1 FROM ` + rel + ` AS t WHERE ` + joinPred + ` AND t.` + quotedCol + ` IS NOT NULL)`, nil
		}
		pred, args := profileFieldPredicate(rule, "t."+quotedCol, cols)
		return `SELECT DISTINCT e.PlotNumber FROM USysEnv AS e INNER JOIN ` + rel + ` AS t ON ` + joinPred + ` WHERE ` + pred, args
	}
	columns := []string{}
	for _, cover := range profileCovers {
		expression := "vpro_profile_number(v." + vprocore.QuoteHeaderIdentifier(cover) + ")"
		if rule.table == "Lump" {
			expression = "SUM(" + expression + ")"
		}
		columns = append(columns, expression+" AS "+vprocore.QuoteHeaderIdentifier(cover))
	}
	from := `USysEnv e INNER JOIN USysVeg v ON e.PlotNumber COLLATE BINARY=v.PlotNumber COLLATE BINARY`
	selector := "vpro_profile_text(v.Species) COLLATE NOCASE"
	if rule.table == "Lump" {
		from += " INNER JOIN " + lump + " l ON vpro_profile_text(v.Species) COLLATE NOCASE=vpro_profile_text(l.SppCode) COLLATE NOCASE"
		selector = "vpro_profile_text(l.LumpCode) COLLATE NOCASE"
	}
	base := "SELECT e.PlotNumber," + strings.Join(columns, ",") + " FROM " + from + " WHERE " + selector + "=?"
	if rule.table == "Lump" {
		base += " GROUP BY e.PlotNumber"
	}
	expression := profileCoverExpression(rule.layer, false, rule.table == "Veg")
	value := rule.criterion
	predicate := expression + " " + rule.operator + " ?"
	if numeric, valid := value.(vprocore.ProfileSQLNumber); valid {
		value = numeric.Value
		if numeric.Decimal != "" {
			function := "vpro_profile_cover_decimal_compare"
			if rule.table == "Veg" || rule.layer == "Any" {
				function = "vpro_profile_cover_single_decimal_compare"
			}
			predicate = function + "(" + expression + ",?) " + rule.operator + " 0"
			if rule.table == "Veg" && (rule.layer == "SumAll" || rule.layer == "SumA" || rule.layer == "SumB") {
				columns := profileLayerColumns(rule.layer, false)
				parts := make([]string, len(columns))
				for index, column := range columns {
					parts[index] = vprocore.QuoteHeaderIdentifier(column)
				}
				predicate = "vpro_profile_single_sum_decimal_compare(?," + strings.Join(parts, ",") + ") " + rule.operator + " 0"
			}
			value = numeric.Decimal
		}
	}
	query := "WITH covered AS (" + base + ") SELECT DISTINCT PlotNumber FROM covered WHERE " + predicate
	args := []any{rule.species, value}
	if rule.operation == "Add plots" && rule.operator == "<" {
		if rule.layer == "Any" || rule.layer == "SumAll" {
			// Source absence is based on species membership, not an invented zero cover.
			pool := `SELECT DISTINCT e.PlotNumber FROM ` + from
			query += " UNION SELECT PlotNumber FROM (" + pool + ") pool WHERE NOT EXISTS(SELECT 1 FROM covered WHERE covered.PlotNumber COLLATE BINARY=pool.PlotNumber COLLATE BINARY)"
		} else {
			absence := profileCoverExpression(rule.layer, true, rule.table == "Veg")
			pool := `SELECT DISTINCT e.PlotNumber FROM USysEnv e INNER JOIN USysVeg v ON e.PlotNumber COLLATE BINARY=v.PlotNumber COLLATE BINARY`
			positive := "SELECT PlotNumber FROM covered GROUP BY PlotNumber HAVING SUM(" + absence + ")>0"
			query += " UNION SELECT PlotNumber FROM (" + pool + ") pool WHERE NOT EXISTS(SELECT 1 FROM (" + positive + ") p WHERE p.PlotNumber COLLATE BINARY=pool.PlotNumber COLLATE BINARY)"
		}
	}
	if rule.operation == "Subtract plots" && rule.table == "Veg" {
		// The source removes already-selected plots without the species for every operator.
		query += " UNION SELECT PlotNumber FROM VProProfileRunPlots r WHERE NOT EXISTS(SELECT 1 FROM covered WHERE covered.PlotNumber COLLATE BINARY=r.PlotNumber COLLATE BINARY)"
	} else if rule.operation == "Subtract plots" && rule.operator == "<" {
		query += " UNION SELECT PlotNumber FROM VProProfileRunPlots r WHERE NOT EXISTS(SELECT 1 FROM covered WHERE covered.PlotNumber COLLATE BINARY=r.PlotNumber COLLATE BINARY)"
	}
	return query, args
}

func profileCoverExpression(layer string, absence, single bool) string {
	columns := profileLayerColumns(layer, absence)
	if layer == "Any" && !absence {
		return "vpro_profile_max(" + strings.Join(columns, ",") + ")"
	}
	if len(columns) == 1 && !absence {
		return vprocore.QuoteHeaderIdentifier(columns[0])
	}
	if single {
		parts := make([]string, len(columns))
		for index, column := range columns {
			parts[index] = vprocore.QuoteHeaderIdentifier(column)
		}
		return "vpro_profile_single_sum(" + strings.Join(parts, ",") + ")"
	}
	parts := []string{}
	for _, column := range columns {
		parts = append(parts, "COALESCE("+vprocore.QuoteHeaderIdentifier(column)+",0)")
	}
	return strings.Join(parts, "+")
}

func applyProfileStep(ctx context.Context, tx *sql.Tx, rule plotProfileRule, matches []string) error {
	if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE VProProfileMatches(PlotNumber TEXT COLLATE BINARY PRIMARY KEY)`); err != nil {
		return err
	}
	for _, plot := range matches {
		if _, err := tx.ExecContext(ctx, `INSERT INTO VProProfileMatches VALUES(?)`, plot); err != nil {
			return err
		}
	}
	query := `INSERT INTO VProProfileRunPlots SELECT PlotNumber FROM VProProfileMatches WHERE PlotNumber NOT IN (SELECT PlotNumber FROM VProProfileRunPlots)`
	if rule.operation == "Subtract plots" {
		query = `DELETE FROM VProProfileRunPlots WHERE PlotNumber IN (SELECT PlotNumber FROM VProProfileMatches)`
	}
	if rule.operation == "Common plots" {
		query = `DELETE FROM VProProfileRunPlots WHERE PlotNumber NOT IN (SELECT PlotNumber FROM VProProfileMatches)`
	}
	_, err := tx.ExecContext(ctx, query)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DROP TABLE VProProfileMatches`)
	return err
}
