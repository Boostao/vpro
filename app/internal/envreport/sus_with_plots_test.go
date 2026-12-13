package envreport

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/xuri/excelize/v2"
)

func execTestSQLite(t *testing.T, dbPath, query string, args ...any) {
	t.Helper()
	db, err := sqlutil.OpenImmediateWriteSQLite(dbPath)
	if err != nil {
		t.Fatalf("open sqlite %s: %v", dbPath, err)
	}
	defer func() {
		if cErr := db.Close(); cErr != nil {
			t.Fatalf("close sqlite %s: %v", dbPath, cErr)
		}
	}()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q on %s: %v", query, dbPath, err)
	}
}

func TestSUsWithPlotsSampleSUAndUnassignedLeadingZeroPlot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, state := envContextServiceFixture(t)

	// Activate Sample_SU from Sample.db (51 assigned plots across BEC units; '00337' is unassigned).
	switched, err := service.SwitchContext(state.ContextID, vprocore.ContextSelection{
		Project:       state.ActiveProject,
		ProjectPath:   service.Projects.Sqlite.Selection.ProjectPath,
		SU:            "Sample",
		SUPath:        service.Projects.Sqlite.Selection.ProjectPath,
		Hierarchy:     state.ActiveHierarchy,
		HierarchyPath: service.Projects.Sqlite.Selection.HierarchyPath,
	})
	if err != nil {
		t.Fatalf("SwitchContext(SU=Sample): %v", err)
	}
	state = switched

	report, err := BuildSUsWithPlotsReport(service, ctx, state.ContextID, SUsWithPlotsRequest{})
	if err != nil {
		t.Fatalf("BuildSUsWithPlotsReport: %v", err)
	}
	if report.Project != "Sample" || report.SU != "Sample" {
		t.Fatalf("unexpected project/SU: %+v", report)
	}
	if report.TotalProjectPlots != 52 || report.TotalAssignedPlots != 51 || report.UnassignedCount != 1 {
		t.Fatalf("unexpected plot totals: total=%d assigned=%d unassigned=%d",
			report.TotalProjectPlots, report.TotalAssignedPlots, report.UnassignedCount)
	}
	if !slices.Equal(report.UnassignedPlots, []string{"00337"}) {
		t.Fatalf("expected unassigned leading-zero plot ['00337'], got %v", report.UnassignedPlots)
	}
	if report.TotalUnits == 0 || len(report.Rows) != report.TotalUnits {
		t.Fatalf("expected populated rows matching TotalUnits, got units=%d rows=%d", report.TotalUnits, len(report.Rows))
	}

	// Verify Sample_SU resolves VUser custom name for 'BWBSdk 2 /06' and preserves row invariants.
	resolvedUser := false
	for _, row := range report.Rows {
		if row.PlotCount != len(row.PlotNumbers) || row.PlotList != strings.Join(row.PlotNumbers, ", ") {
			t.Fatalf("row count/list mismatch for %q: %+v", row.SiteUnit, row)
		}
		if row.SiteUnit == "BWBSdk 2 /06" && row.NameSource == "user" && row.UnitName == "Sw - Currant - Horsetail" {
			resolvedUser = true
		}
	}
	if !resolvedUser {
		t.Fatalf("expected VUser.UserSiteUnitList name resolution for BWBSdk 2 /06 in Sample_SU rows: %+v", report.Rows)
	}
}

func TestSUsWithPlotsLeadingZeroPlotsCustomUserUnitsAndExclusions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, state := envContextServiceFixture(t)

	// Create a dedicated SU table in Sample.db and populate leading-zero plots, custom/user SUs, and modifier SUs.
	created, err := service.CreateWorkspaceResource(ctx, state.ContextID, vprocore.CreateWorkspaceResourceRequest{
		Kind:            vprocore.WorkspaceResourceSU,
		Name:            "CustomPlots",
		DestinationMode: "active_project",
		PopulatePlots:   false,
		Activate:        true,
	})
	if err != nil {
		t.Fatalf("CreateWorkspaceResource(CustomPlots): %v", err)
	}
	state = created.State

	projectDBPath := service.Projects.Sqlite.Selection.ProjectPath
	vuserDBPath := service.Projects.Sqlite.Attachments["VUser"]

	// Insert additional leading-zero Env/Admin rows so all test plots exist in active project.
	for _, plot := range []string{"00009", "00338", "00339", "00400", "00401"} {
		execTestSQLite(t, projectDBPath, `INSERT INTO "Sample_Env" ("PlotNumber") VALUES (?)`, plot)
		execTestSQLite(t, projectDBPath, `INSERT INTO "Sample_Admin" ("Plot") VALUES (?)`, plot)
	}
	// Seed one custom name in VUser.UserSiteUnitList to verify user fallback.
	execTestSQLite(t, vuserDBPath,
		`INSERT INTO "UserSiteUnitList" ("ID","SiteSeries","SiteSeriesLongName","Level") VALUES (99001, 'USER_BOG/01', 'Custom Coastal Bog', 11)`)

	// Populate CustomPlots_SU with:
	// - Leading-zero plot '00337' alone in a BECdb v13 master unit (tests Excel TEXT formatting against single numeric-looking ID!)
	// - Compact BEC unit code ('CWHxm2/05') resolving to 'CWH xm 2 /05' in VLists.MasterSiteUnitList
	// - Multiple leading-zero plots ('00338', '00009') in a custom unlisted unit (tests natural sort & empty fallback name)
	// - User-named custom unit ('USER_BOG/01')
	// - Non-excluded unit containing "Support" without leading dot ('SupportCreek/01')
	// - Excluded BEC modifier units ('.support', '.poor', '.nudum')
	execTestSQLite(t, projectDBPath, `
		INSERT INTO "CustomPlots_SU" ("PlotNumber", "SiteUnit") VALUES
		('00337', 'MH  mm 1 /03'),
		('1976022', 'CWHxm2/05'),
		('00338', 'UNLISTED/99'),
		('00009', 'UNLISTED/99'),
		('108050', 'USER_BOG/01'),
		('00339', 'SupportCreek/01'),
		('00400', 'MH  mm 1 /03.support'),
		('00401', 'SBSdk/01.Nudum'),
		('1976021', 'BWBSmw 2 /05.poor')
	`)

	// 1. With ExcludeModifiers = true (.support / .poor / .nudum excluded, SupportCreek/01 retained!).
	report, err := BuildSUsWithPlotsReport(service, ctx, state.ContextID, SUsWithPlotsRequest{
		Title:            "Field Appendix — Site Units",
		ExcludeModifiers: true,
	})
	if err != nil {
		t.Fatalf("BuildSUsWithPlotsReport(excludeModifiers=true): %v", err)
	}
	if report.TotalUnits != 5 || report.TotalAssignedPlots != 6 {
		t.Fatalf("expected 5 retained units and 6 assigned plots, got units=%d plots=%d rows=%+v",
			report.TotalUnits, report.TotalAssignedPlots, report.Rows)
	}
	if report.ExcludedUnitCount != 3 || report.ExcludedPlotCount != 3 {
		t.Fatalf("expected 3 excluded units and 3 excluded plots, got units=%d plots=%d",
			report.ExcludedUnitCount, report.ExcludedPlotCount)
	}
	// Total project plots = 52 + 5 = 57; 6 assigned + 3 excluded => 48 unassigned (excluded plots are NOT unassigned!).
	if report.TotalProjectPlots != 57 || report.UnassignedCount != 48 {
		t.Fatalf("expected totalProject=57, unassigned=48, got total=%d unassigned=%d",
			report.TotalProjectPlots, report.UnassignedCount)
	}

	byUnit := map[string]SUsWithPlotsRow{}
	for _, row := range report.Rows {
		byUnit[row.SiteUnit] = row
	}
	if r, ok := byUnit["MH  mm 1 /03"]; !ok || r.PlotCount != 1 || r.PlotList != "00337" || r.NameSource != "master" || r.UnitName != "BaHm – Oak fern" {
		t.Fatalf("unexpected master BEC unit row: %+v (found=%v)", r, ok)
	}
	if r, ok := byUnit["CWHxm2/05"]; !ok || r.PlotCount != 1 || r.NameSource != "master" || r.UnitName != "Cw – Sword fern" {
		t.Fatalf("unexpected compact BEC unit row: %+v (found=%v)", r, ok)
	}
	if r, ok := byUnit["UNLISTED/99"]; !ok || r.PlotCount != 2 || r.UnitName != "" || r.NameSource != "" ||
		!slices.Equal(r.PlotNumbers, []string{"00009", "00338"}) || r.PlotList != "00009, 00338" {
		t.Fatalf("unexpected unlisted custom unit row (leading-zero order & empty fallback): %+v (found=%v)", r, ok)
	}
	if r, ok := byUnit["USER_BOG/01"]; !ok || r.UnitName != "Custom Coastal Bog" || r.NameSource != "user" {
		t.Fatalf("unexpected VUser fallback unit row: %+v (found=%v)", r, ok)
	}
	if r, ok := byUnit["SupportCreek/01"]; !ok || r.PlotList != "00339" {
		t.Fatalf("expected SupportCreek/01 to be retained (not false-matched by .support), got %+v (found=%v)", r, ok)
	}

	// 2. HTML preview verification: zero external links, BC Gov Navy/Gold styling, leading zeroes intact.
	htmlRes, err := RenderSUsWithPlotsHTMLFromReport(report)
	if err != nil {
		t.Fatalf("RenderSUsWithPlotsHTMLFromReport: %v", err)
	}
	if htmlRes.TableCount != 2 { // Main table + Unassigned plots table
		t.Fatalf("expected 2 HTML tables (main + unassigned), got %d", htmlRes.TableCount)
	}
	for _, mustContain := range []string{
		"Field Appendix — Site Units",
		"#003366",
		"#fcba19",
		"00337",
		"00009, 00338",
		"Custom Coastal Bog",
		"Unassigned Project Plots",
		".support, .poor, .nudum",
	} {
		if !strings.Contains(htmlRes.HTML, mustContain) {
			t.Fatalf("HTML report missing expected token %q", mustContain)
		}
	}
	if strings.Contains(htmlRes.HTML, "http://") || strings.Contains(htmlRes.HTML, "https://") {
		t.Fatalf("HTML report must contain zero external network URLs")
	}

	// 3. Excel (.xlsx) workbook export + round-trip verification!
	xlsxPath := filepath.Join(t.TempDir(), "sus_with_plots.xlsx")
	expRes, err := ExportSUsWithPlotsWorkbook(service, ctx, state.ContextID, SUsWithPlotsExportRequest{
		Title:            "Field Appendix — Site Units",
		ExcludeModifiers: true,
		DestinationPath:  xlsxPath,
	})
	if err != nil {
		t.Fatalf("ExportSUsWithPlotsWorkbook: %v", err)
	}
	if expRes.ReportKind != "sus_with_plots" || expRes.UnitCount != 5 || expRes.PlotCount != 6 || expRes.Bytes == 0 || expRes.SHA256 == "" {
		t.Fatalf("unexpected export metadata: %+v", expRes)
	}

	book, err := excelize.OpenFile(expRes.Path)
	if err != nil {
		t.Fatalf("reopen exported xlsx: %v", err)
	}
	defer func() { _ = book.Close() }()

	if book.GetSheetName(0) != susWithPlotsSheetName {
		t.Fatalf("unexpected worksheet name %q", book.GetSheetName(0))
	}
	// Verify frozen header panes (rows 1..4 frozen -> TopLeftCell A5).
	panes, err := book.GetPanes(susWithPlotsSheetName)
	if err != nil {
		t.Fatalf("GetPanes: %v", err)
	}
	if !panes.Freeze || panes.YSplit != 4 || panes.TopLeftCell != "A5" {
		t.Fatalf("expected frozen header at row 4 (A5), got %+v", panes)
	}

	// Verify auto-fitted column widths were explicitly set (> default).
	for _, col := range []string{"A", "B", "C", "D"} {
		w, wErr := book.GetColWidth(susWithPlotsSheetName, col)
		if wErr != nil || w < 12 {
			t.Fatalf("expected auto-fitted width >= 12 for col %s, got %.2f (err=%v)", col, w, wErr)
		}
	}

	// Locate MH whp /01 row (single plot "00337") and verify Plot Count is numeric while Plot Numbers is TEXT ("00337")!
	rows, err := book.GetRows(susWithPlotsSheetName)
	if err != nil {
		t.Fatalf("GetRows: %v", err)
	}
	foundSingleLeadingZero := false
	foundTotalRow := false
	for rIdx, row := range rows {
		excelRow := rIdx + 1
		if len(row) < 4 {
			continue
		}
		if row[0] == "MH  mm 1 /03" {
			foundSingleLeadingZero = true
			if row[2] != "1" || row[3] != "00337" {
				t.Fatalf("single leading-zero plot row corrupted: %v", row)
			}
			// Plot Count cell C must be numeric (not string)!
			cType, err := book.GetCellType(susWithPlotsSheetName, cellRef("C", excelRow))
			if err != nil {
				t.Fatalf("GetCellType(C%d): %v", excelRow, err)
			}
			if cType == excelize.CellTypeInlineString || cType == excelize.CellTypeSharedString {
				t.Fatalf("expected numeric Plot Count in C%d, got string cell type %v", excelRow, cType)
			}
			// Plot Numbers cell D must be literal string ("00337") with Excel TEXT NumFmt (49)!
			dType, err := book.GetCellType(susWithPlotsSheetName, cellRef("D", excelRow))
			if err != nil {
				t.Fatalf("GetCellType(D%d): %v", excelRow, err)
			}
			if dType != excelize.CellTypeInlineString && dType != excelize.CellTypeSharedString {
				t.Fatalf("expected TEXT cell type for Plot Numbers D%d, got %v", excelRow, dType)
			}
			dStyleID, err := book.GetCellStyle(susWithPlotsSheetName, cellRef("D", excelRow))
			if err != nil {
				t.Fatalf("GetCellStyle(D%d): %v", excelRow, err)
			}
			dStyle, err := book.GetStyle(dStyleID)
			if err != nil {
				t.Fatalf("GetStyle(%d): %v", dStyleID, err)
			}
			if dStyle == nil || dStyle.NumFmt != 49 {
				t.Fatalf("expected Excel TEXT format NumFmt=49 on Plot Numbers cell D%d, got %+v", excelRow, dStyle)
			}
		}
		if row[0] == "Total" {
			foundTotalRow = true
			if row[2] != "6" || !strings.Contains(row[3], "Unassigned plots: 48") {
				t.Fatalf("unexpected Total row in xlsx: %v", row)
			}
		}
	}
	if !foundSingleLeadingZero {
		t.Fatalf("did not find single leading-zero plot unit row in xlsx")
	}
	if !foundTotalRow {
		t.Fatalf("did not find Total summary row in xlsx")
	}

	// 4. With ExcludeModifiers = false, all 8 units (including .support/.poor/.nudum) appear!
	allReport, err := BuildSUsWithPlotsReport(service, ctx, state.ContextID, SUsWithPlotsRequest{
		ExcludeModifiers: false,
	})
	if err != nil {
		t.Fatalf("BuildSUsWithPlotsReport(excludeModifiers=false): %v", err)
	}
	if allReport.TotalUnits != 8 || allReport.TotalAssignedPlots != 9 || allReport.ExcludedPlotCount != 0 {
		t.Fatalf("expected 8 units / 9 assigned plots when exclusions disabled, got %+v", allReport)
	}
}

func TestSUsWithPlotsEmptySUTableAndActiveSUNoneFallback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, state := envContextServiceFixture(t)

	// 1. ActiveSU == "None" auto fallback produces Field-Derived units with clear FallbackNotice.
	autoReport, err := BuildSUsWithPlotsReport(service, ctx, state.ContextID, SUsWithPlotsRequest{})
	if err != nil {
		t.Fatalf("BuildSUsWithPlotsReport(ActiveSU=None auto): %v", err)
	}
	if autoReport.TotalUnits == 0 || autoReport.TotalAssignedPlots != 52 || autoReport.FallbackNotice == "" {
		t.Fatalf("expected field-derived fallback when ActiveSU=None, got %+v", autoReport)
	}

	// Pinned ScopeMode="su" when ActiveSU=="None" returns plain-language error.
	if _, err := BuildSUsWithPlotsReport(service, ctx, state.ContextID, SUsWithPlotsRequest{ScopeMode: "su"}); err == nil {
		t.Fatal("expected error when ScopeMode=su and ActiveSU=None")
	}

	// 2. Empty active SU table succeeds cleanly (0 units, all 52 plots unassigned, valid HTML + XLSX!).
	created, err := service.CreateWorkspaceResource(ctx, state.ContextID, vprocore.CreateWorkspaceResourceRequest{
		Kind:            vprocore.WorkspaceResourceSU,
		Name:            "EmptyPlotsSU",
		DestinationMode: "active_project",
		PopulatePlots:   false,
		Activate:        true,
	})
	if err != nil {
		t.Fatalf("CreateWorkspaceResource(EmptyPlotsSU): %v", err)
	}
	state = created.State

	emptyReport, err := BuildSUsWithPlotsReport(service, ctx, state.ContextID, SUsWithPlotsRequest{})
	if err != nil {
		t.Fatalf("BuildSUsWithPlotsReport(EmptyPlotsSU): %v", err)
	}
	if emptyReport.TotalUnits != 0 || emptyReport.TotalAssignedPlots != 0 || emptyReport.UnassignedCount != 52 || len(emptyReport.Rows) != 0 {
		t.Fatalf("unexpected empty SU report: units=%d assigned=%d unassigned=%d rows=%d",
			emptyReport.TotalUnits, emptyReport.TotalAssignedPlots, emptyReport.UnassignedCount, len(emptyReport.Rows))
	}
	if !strings.Contains(emptyReport.FallbackNotice, "EmptyPlotsSU") {
		t.Fatalf("expected FallbackNotice naming EmptyPlotsSU, got %q", emptyReport.FallbackNotice)
	}

	htmlRes, err := RenderSUsWithPlotsHTML(service, ctx, state.ContextID, SUsWithPlotsRequest{})
	if err != nil {
		t.Fatalf("RenderSUsWithPlotsHTML(EmptyPlotsSU): %v", err)
	}
	if !strings.Contains(htmlRes.HTML, "00337") || !strings.Contains(htmlRes.HTML, "Unassigned Project Plots") {
		t.Fatalf("expected unassigned plots rendered in HTML for empty SU table")
	}

	xlsxOut := filepath.Join(t.TempDir(), "empty_su.xlsx")
	expRes, err := ExportSUsWithPlotsWorkbook(service, ctx, state.ContextID, SUsWithPlotsExportRequest{
		DestinationPath: xlsxOut,
	})
	if err != nil {
		t.Fatalf("ExportSUsWithPlotsWorkbook(EmptyPlotsSU): %v", err)
	}
	book, err := excelize.OpenFile(expRes.Path)
	if err != nil {
		t.Fatalf("reopen empty SU xlsx: %v", err)
	}
	_ = book.Close()
}

func TestSUsWithPlotsStrictJSONAndNaturalSort(t *testing.T) {
	t.Parallel()
	var req SUsWithPlotsRequest
	if err := json.Unmarshal([]byte(`{"unknownField":true}`), &req); err == nil {
		t.Fatal("expected strict JSON decode to reject unknown field on SUsWithPlotsRequest")
	}
	var expReq SUsWithPlotsExportRequest
	if err := json.Unmarshal([]byte(`{"badKey":123}`), &expReq); err == nil {
		t.Fatal("expected strict JSON decode to reject unknown field on SUsWithPlotsExportRequest")
	}

	items := []string{"P10", "00338", "P2", "00337", "7", "007", "07", "P1"}
	sortNaturalStrings(items)
	want := []string{"007", "07", "7", "00337", "00338", "P1", "P2", "P10"}
	if !slices.Equal(items, want) {
		t.Fatalf("sortNaturalStrings = %v, want %v", items, want)
	}
}

func cellRef(col string, row int) string {
	return col + strconv.Itoa(row)
}
