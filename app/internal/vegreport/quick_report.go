package vegreport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/boostao/vpro/app/internal/reports/reportcore"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

// QuickVegReportExportResult summarizes a streamlined one-step vegetation workbook export.
type QuickVegReportExportResult struct {
	ReportKind          string `json:"reportKind"`
	Title               string `json:"title"`
	Project             string `json:"project"`
	SU                  string `json:"su"`
	ScopeLabel          string `json:"scopeLabel"`
	FallbackNotice      string `json:"fallbackNotice,omitempty"`
	UnitCount           int    `json:"unitCount"`
	PlotCount           int    `json:"plotCount"`
	RowCount            int    `json:"rowCount"`
	Path                string `json:"path"`
	SHA256              string `json:"sha256"`
	Bytes               int    `json:"bytes"`
	PreferencesSaved    bool   `json:"preferencesSaved"`
	OpenedInSpreadsheet bool   `json:"openedInSpreadsheet"`
	SpreadsheetNotice   string `json:"spreadsheetNotice,omitempty"`
}

// QuickSummaryVegetationRequest configures one-step Summary Vegetation HTML or XLSX generation.
type QuickSummaryVegetationRequest struct {
	Title             *string  `json:"title,omitempty"`
	Average           *int     `json:"average,omitempty"`
	Display           *int     `json:"display,omitempty"`
	ShowClass         *int     `json:"showClass,omitempty"`
	GroupBy           *int     `json:"groupBy,omitempty"`
	UnitScope         string   `json:"unitScope,omitempty"` // "auto" | "su" | "none" | "field" | "hierarchy"
	UnitField         string   `json:"unitField,omitempty"`
	ShowCommon        *bool    `json:"showCommon,omitempty"`
	ShowGuide         *bool    `json:"showGuide,omitempty"`
	IncludeEnv        *bool    `json:"includeEnv,omitempty"`
	CreateSummary     *bool    `json:"createSummary,omitempty"`
	CombineVariants   *bool    `json:"combineVariants,omitempty"`
	Constancy         *bool    `json:"constancy,omitempty"`
	HierarchyHeader   *bool    `json:"hierarchyHeader,omitempty"`
	LumpTable         *string  `json:"lumpTable,omitempty"`
	ValueLimit        *float64 `json:"valueLimit,omitempty"`
	SavePreferences   *bool    `json:"savePreferences,omitempty"`
	DestinationPath   string   `json:"destinationPath,omitempty"`
	OpenInSpreadsheet bool     `json:"openInSpreadsheet,omitempty"`
}

func (r *QuickSummaryVegetationRequest) UnmarshalJSON(data []byte) error {
	type plain QuickSummaryVegetationRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// QuickLongVegetationRequest configures one-step Long Vegetation HTML or XLSX generation.
type QuickLongVegetationRequest struct {
	Title                *string  `json:"title,omitempty"`
	Grouping             string   `json:"grouping,omitempty"` // "layer" | "strata" | "lifeform" | "none"
	Average              string   `json:"average,omitempty"`  // "all-plots" | "non-zero"
	Order                string   `json:"order,omitempty"`    // "presence" | "mean-cover" | "species"
	ShowEnglishName      *bool    `json:"showEnglishName,omitempty"`
	ShowSpeciesCode      *bool    `json:"showSpeciesCode,omitempty"`
	ConstantSpeciesList  *bool    `json:"constantSpeciesList,omitempty"`
	PresenceGreaterThan  *float64 `json:"presenceGreaterThan,omitempty"`
	MeanCoverGreaterThan *float64 `json:"meanCoverGreaterThan,omitempty"`
	CombineVariants      *bool    `json:"combineVariants,omitempty"`
	LumpTable            *string  `json:"lumpTable,omitempty"`
	ScopeMode            string   `json:"scopeMode,omitempty"` // "auto" | "su" | "zone-subzone" | "all-plots"
	SavePreferences      *bool    `json:"savePreferences,omitempty"`
	DestinationPath      string   `json:"destinationPath,omitempty"`
	OpenInSpreadsheet    bool     `json:"openInSpreadsheet,omitempty"`
}

func (r *QuickLongVegetationRequest) UnmarshalJSON(data []byte) error {
	type plain QuickLongVegetationRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// QuickLifeformReportRequest configures one-step Lifeform & Species Attribute HTML or XLSX generation.
type QuickLifeformReportRequest struct {
	ScopeMode         string `json:"scopeMode,omitempty"` // "auto" | "su" | "zone-subzone" | "all-plots"
	Details           []bool `json:"details,omitempty"`
	DestinationPath   string `json:"destinationPath,omitempty"`
	OpenInSpreadsheet bool   `json:"openInSpreadsheet,omitempty"`
}

func (r *QuickLifeformReportRequest) UnmarshalJSON(data []byte) error {
	type plain QuickLifeformReportRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

func shouldSaveQuickPreferences(flag *bool) bool {
	return flag == nil || *flag
}

func buildQuickEnvFallbackSUTable(ctx context.Context, env vprocore.ProjectMetadataTable, scopeMode string) (
	suTable vprocore.ProjectMetadataTable, syntheticSU string, scopeLabel string, notice string, err error,
) {
	ec, err := vprocore.SiteUnitTransferColumns(env, "PlotNumber")
	if err != nil {
		return vprocore.ProjectMetadataTable{}, "", "", "", fmt.Errorf("Env schema for fallback scope: %w", err)
	}
	colIdx := func(name string) int {
		for i, c := range env.Columns {
			if strings.EqualFold(c.Name, name) {
				return i
			}
		}
		return -1
	}
	zoneIdx := colIdx("Zone")
	subZoneIdx := colIdx("SubZone")
	seriesIdx := colIdx("SiteSeries")

	mode := strings.ToLower(strings.TrimSpace(scopeMode))
	if mode == "" || mode == "auto" || mode == "su" {
		// Prefer Zone/SubZone/SiteSeries grouping if any plot has Zone or SubZone populated.
		hasBGC := false
		for _, row := range env.Rows {
			if zoneIdx >= 0 && strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[zoneIdx])) != "" {
				hasBGC = true
				break
			}
			if subZoneIdx >= 0 && strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[subZoneIdx])) != "" {
				hasBGC = true
				break
			}
		}
		if hasBGC {
			mode = "zone-subzone"
		} else {
			mode = "all-plots"
		}
	}

	out := vprocore.ProjectMetadataTable{
		Columns: []vprocore.ProjectMetadataColumn{
			{Name: "PlotNumber", DeclaredType: "VARCHAR"},
			{Name: "SiteUnit", DeclaredType: "VARCHAR"},
		},
		Rows: make([]vprocore.ProjectMetadataRow, 0, len(env.Rows)),
	}
	seen := map[string]bool{}
	for _, row := range env.Rows {
		if err := ctx.Err(); err != nil {
			return vprocore.ProjectMetadataTable{}, "", "", "", err
		}
		plotCell := row.Cells[ec["PlotNumber"]]
		plotStr, err := vprocore.VegetationReportIdentity(plotCell)
		if err != nil {
			return vprocore.ProjectMetadataTable{}, "", "", "", err
		}
		if plotStr == nil || strings.TrimSpace(*plotStr) == "" || seen[*plotStr] {
			continue
		}
		seen[*plotStr] = true

		unitCode := "All Plots"
		if mode == "zone-subzone" {
			z := ""
			sz := ""
			ss := ""
			if zoneIdx >= 0 {
				z = strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[zoneIdx]))
			}
			if subZoneIdx >= 0 {
				sz = strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[subZoneIdx]))
			}
			if seriesIdx >= 0 {
				ss = strings.TrimSpace(reportcore.FormatMetadataCellText(row.Cells[seriesIdx]))
			}
			bgc := strings.TrimSpace(z + sz)
			switch {
			case bgc != "" && ss != "":
				unitCode = bgc + "/" + ss
			case bgc != "":
				unitCode = bgc
			case ss != "":
				unitCode = ss
			default:
				unitCode = "Unassigned"
			}
		}
		uCopy := unitCode
		out.Rows = append(out.Rows, vprocore.ProjectMetadataRow{
			RowID: row.RowID,
			Cells: []vprocore.ProjectMetadataCell{
				vprocore.CloneSiteUnitCell(plotCell),
				{Storage: "text", Text: &uCopy},
			},
		})
	}
	if len(out.Rows) == 0 {
		return vprocore.ProjectMetadataTable{}, "", "", "", errors.New("no plots were found in the active project")
	}
	if mode == "zone-subzone" {
		return out, "Field_ZoneSubZone", "Field-Derived (Zone / SubZone / SiteSeries)",
			"No Site Unit table is selected; automatically grouped all project plots by Zone, SubZone, and SiteSeries.", nil
	}
	return out, "All_Plots", "All Project Plots",
		"No Site Unit table is selected; automatically included all project plots as one group.", nil
}

func activeSUTableRowCount(ctx context.Context, tx *sql.Tx, suName string) (int, error) {
	if suName == "" || suName == "None" || suName == "USysSuTableDynamic" {
		return 0, nil
	}
	var count int
	err := tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM su.`+vprocore.QuoteHeaderIdentifier(suName+"_SU"),
	).Scan(&count)
	return count, err
}

func formatEmptySUFallbackNotice(suName, baseNotice string) string {
	prefix := fmt.Sprintf("Site Unit table %q has no assigned plots;", suName)
	if strings.HasPrefix(baseNotice, "No Site Unit table is selected;") {
		return prefix + strings.TrimPrefix(baseNotice, "No Site Unit table is selected;")
	}
	if strings.TrimSpace(baseNotice) != "" {
		return prefix + " " + baseNotice
	}
	return prefix + " automatically included all project plots."
}

func boolToAccessInt(v bool) int {
	if v {
		return -1
	}
	return 0
}
