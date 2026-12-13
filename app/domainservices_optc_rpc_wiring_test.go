package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTinyTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 16, G: 96, B: 160, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestOptionCDesktopRPCWiringEndToEnd(t *testing.T) {
	ctx := context.Background()
	services, _, _, _ := openTestDesktopServices(t)
	if len(services) != 12 {
		t.Fatalf("expected strictly 12 Wails services, got %d", len(services))
	}

	ctxSvc := findRegisteredService[ContextService](t, services)
	classSvc := findRegisteredService[ClassificationService](t, services)
	ieSvc := findRegisteredService[ImportExportService](t, services)
	envRepSvc := findRegisteredService[EnvironmentReportService](t, services)
	picSvc := findRegisteredService[PictureService](t, services)

	state, err := ctxSvc.GetState(ctx)
	if err != nil {
		t.Fatalf("GetState: %v", err)
	}

	// Activate Sample SU and Sample Hierarchy for hierarchy & SU report RPCs.
	var suPath, hierPath string
	for _, su := range state.SUs {
		if su.Name == "Sample" {
			suPath = su.Path
			break
		}
	}
	for _, h := range state.Hierarchies {
		if h.Name == "Sample" {
			hierPath = h.Path
			break
		}
	}
	state, err = ctxSvc.SwitchContext(ctx, state.ContextID, ContextSelection{
		Project:       state.ActiveProject,
		ProjectPath:   state.ProjectPath,
		SU:            "Sample",
		SUPath:        suPath,
		Hierarchy:     "Sample",
		HierarchyPath: hierPath,
	})
	if err != nil {
		t.Fatalf("SwitchContext(Sample SU+Hierarchy): %v", err)
	}
	cid := state.ContextID

	// 1. 6-table ProjectPlotProfileChoices flows cleanly through ClassificationService.
	t.Run("SixTablePlotProfileChoices", func(t *testing.T) {
		choices, err := classSvc.ListProjectPlotProfileChoices(ctx, cid)
		if err != nil {
			t.Fatalf("ListProjectPlotProfileChoices: %v", err)
		}
		if len(choices.EnvFields) == 0 || len(choices.HumusFields) == 0 || len(choices.MineralFields) == 0 || len(choices.AdminFields) == 0 || len(choices.Species) == 0 {
			t.Fatalf("expected non-empty 6-table choices, got env=%d humus=%d mineral=%d admin=%d species=%d",
				len(choices.EnvFields), len(choices.HumusFields), len(choices.MineralFields), len(choices.AdminFields), len(choices.Species))
		}
	})

	// 2. Attribute-Query Bulk Lumping RPCs on ClassificationService.
	t.Run("AttributeQueryBulkLumping", func(t *testing.T) {
		fields, err := classSvc.ListSpeciesAttributeFields(ctx, cid)
		if err != nil || len(fields) == 0 {
			t.Fatalf("ListSpeciesAttributeFields failed: len=%d err=%v", len(fields), err)
		}
		var chosenField, chosenVal string
		for _, f := range fields {
			if f.DistinctValues > 0 {
				vals, vErr := classSvc.ListSpeciesAttributeValues(ctx, cid, f.Field)
				if vErr != nil {
					t.Fatalf("ListSpeciesAttributeValues(%s): %v", f.Field, vErr)
				}
				if len(vals) > 0 {
					chosenField = f.Field
					chosenVal = vals[0].Value
					break
				}
			}
		}
		if chosenField == "" {
			t.Fatalf("no populated species attribute field found in VLists: %+v", fields)
		}

		req := AttributeLumpRequest{
			Field:          chosenField,
			Operator:       "=",
			Value:          chosenVal,
			TargetLumpCode: "ATTRTST",
		}
		preview, err := classSvc.PreviewAttributeLump(ctx, cid, req)
		if err != nil || preview.MatchedCount == 0 || len(preview.Matches) == 0 {
			t.Fatalf("PreviewAttributeLump(%s=%q) failed: preview=%+v err=%v", chosenField, chosenVal, preview, err)
		}

		created, err := ieSvc.CreateLumpTable(ctx, cid, "AttrWire")
		if err != nil {
			t.Fatalf("CreateLumpTable: %v", err)
		}
		applied, err := classSvc.ApplyAttributeLump(ctx, cid, created.TableName, req)
		if err != nil || applied.InsertedCount == 0 || applied.TargetLumpCode != "ATTRTST" {
			t.Fatalf("ApplyAttributeLump failed: res=%+v err=%v", applied, err)
		}
	})

	// 3. Hierarchy Bulk Breakpoints, Subtree Extraction, and Merge RPCs on ClassificationService.
	t.Run("HierarchyBulkAndMerge", func(t *testing.T) {
		createdHier, err := classSvc.CreateHierarchyTable(ctx, cid, CreateHierarchyTableRequest{
			Name:        "WireBulk",
			Destination: "project",
			Activate:    true,
		})
		if err != nil || createdHier == nil || createdHier.NewState == nil {
			t.Fatalf("CreateHierarchyTable(WireBulk) failed: res=%+v err=%v", createdHier, err)
		}
		hcid := createdHier.NewState.ContextID

		rootNode, err := classSvc.AddHierarchyNode(ctx, hcid, HierarchyAddNodeRequest{
			Name:  "ForestOrder",
			Level: 3,
		})
		if err != nil || rootNode == nil {
			t.Fatalf("AddHierarchyNode(root) failed: res=%+v err=%v", rootNode, err)
		}
		rootID := rootNode.NodeID
		if _, err := classSvc.AddHierarchyNode(ctx, hcid, HierarchyAddNodeRequest{
			Name:     "SubAllianceA",
			ParentID: &rootID,
			Level:    6,
		}); err != nil {
			t.Fatalf("AddHierarchyNode(child) failed: %v", err)
		}

		brkSet, err := classSvc.SetHierarchyBreaksOnChildren(ctx, hcid, SetHierarchyBreaksOnChildrenRequest{
			ParentNodeID: rootID,
			SetBreak:     true,
			Recursive:    false,
		})
		if err != nil || brkSet == nil || brkSet.AffectedRows != 1 {
			t.Fatalf("SetHierarchyBreaksOnChildren(set) failed: res=%+v err=%v", brkSet, err)
		}
		brkClear, err := classSvc.SetHierarchyBreaksOnChildren(ctx, hcid, SetHierarchyBreaksOnChildrenRequest{
			ParentNodeID: rootID,
			SetBreak:     false,
			Recursive:    false,
		})
		if err != nil || brkClear == nil || brkClear.AffectedRows != 1 {
			t.Fatalf("SetHierarchyBreaksOnChildren(clear) failed: res=%+v err=%v", brkClear, err)
		}

		savedProj, err := classSvc.SaveHierarchyUnderNode(ctx, hcid, SaveHierarchyUnderNodeRequest{
			RootNodeID:  rootID,
			NewName:     "SubtreeProj",
			Destination: "project",
			Activate:    false,
		})
		if err != nil || savedProj == nil || savedProj.NodeCount != 2 {
			t.Fatalf("SaveHierarchyUnderNode(project) failed: res=%+v err=%v", savedProj, err)
		}

		extFile := filepath.Join(t.TempDir(), "SubtreeExt.db")
		savedFile, err := classSvc.SaveHierarchyUnderNode(ctx, hcid, SaveHierarchyUnderNodeRequest{
			RootNodeID:  rootID,
			NewName:     "SubtreeExt",
			Destination: "new_file",
			FilePath:    extFile,
			Activate:    false,
		})
		if err != nil || savedFile == nil || savedFile.NodeCount != 2 {
			t.Fatalf("SaveHierarchyUnderNode(new_file) failed: res=%+v err=%v", savedFile, err)
		}

		merged, err := classSvc.MergeHierarchyTables(ctx, hcid, MergeHierarchyTablesRequest{
			TargetHierarchy: "SubtreeProj",
			SourceHierarchy: "SubtreeExt",
			SourceDBPath:    extFile,
			Mode:            "skip_existing",
		})
		if err != nil || merged == nil || merged.SkippedCount != 2 {
			t.Fatalf("MergeHierarchyTables(skip_existing) failed: res=%+v err=%v", merged, err)
		}
		// Keep cid updated to the latest active context for subsequent subtests.
		cid = hcid
	})

	// 4. Table of Site Units with Plots RPCs on EnvironmentReportService.
	t.Run("SUsWithPlotsReportHTMLAndWorkbook", func(t *testing.T) {
		report, err := envRepSvc.BuildSUsWithPlotsReport(ctx, cid, SUsWithPlotsRequest{
			Title:             "Sample SUs with Plots",
			IncludeUnassigned: true,
		})
		if err != nil || report == nil || report.TotalProjectPlots == 0 {
			t.Fatalf("BuildSUsWithPlotsReport failed: report=%+v err=%v", report, err)
		}

		htmlRes, err := envRepSvc.RenderSUsWithPlotsHTML(ctx, cid, SUsWithPlotsRequest{
			Title: "Sample SUs with Plots HTML",
		})
		if err != nil || htmlRes == nil || !strings.Contains(htmlRes.HTML, "Sample SUs with Plots HTML") {
			t.Fatalf("RenderSUsWithPlotsHTML failed: res=%+v err=%v", htmlRes, err)
		}

		outPath := filepath.Join(t.TempDir(), "sus_with_plots.xlsx")
		exported, err := envRepSvc.ExportSUsWithPlotsWorkbook(ctx, cid, SUsWithPlotsExportRequest{
			Title:             "Sample SUs with Plots Export",
			DestinationPath:   outPath,
			OpenInSpreadsheet: false,
		})
		if err != nil || exported == nil || exported.Bytes == 0 || exported.SHA256 == "" {
			t.Fatalf("ExportSUsWithPlotsWorkbook failed: exported=%+v err=%v", exported, err)
		}
		rawXLSX, err := os.ReadFile(exported.Path)
		if err != nil || !bytes.HasPrefix(rawXLSX, []byte("PK\x03\x04")) {
			t.Fatalf("exported workbook is not a valid XLSX archive: len=%d err=%v", len(rawXLSX), err)
		}
	})

	// 5. Opt-in Bulk Plot Photo Import RPCs on PictureService.
	t.Run("BulkPlotPhotoScanImportAndUndo", func(t *testing.T) {
		photoDir := t.TempDir()
		photoPath := filepath.Join(photoDir, "108050_canopy.png")
		if err := os.WriteFile(photoPath, makeTinyTestPNG(t), 0o600); err != nil {
			t.Fatalf("write sample photo: %v", err)
		}

		scanRes, err := picSvc.ScanBulkPhotoFolder(ctx, cid, BulkPhotoScanRequest{
			FolderPath: photoDir,
			Recursive:  false,
		})
		if err != nil || scanRes == nil || len(scanRes.Matched) != 1 || scanRes.Matched[0].PlotNumber != "108050" {
			t.Fatalf("ScanBulkPhotoFolder failed: res=%+v err=%v", scanRes, err)
		}

		impRes, err := picSvc.ImportBulkPhotos(ctx, cid, BulkPhotoImportRequest{
			FolderPath: photoDir,
			Confirmed:  scanRes.Matched,
		})
		if err != nil || impRes == nil || impRes.ImportedCount != 1 || impRes.BatchID == "" {
			t.Fatalf("ImportBulkPhotos failed: res=%+v err=%v", impRes, err)
		}

		metaAfterImport, err := picSvc.GetMetadata(ctx, cid, "108050")
		if err != nil || metaAfterImport == nil || len(metaAfterImport.Records.Rows) != 1 {
			t.Fatalf("expected 1 picture metadata row after bulk import, got meta=%+v err=%v", metaAfterImport, err)
		}

		undoRes, err := picSvc.UndoBulkPhotoImport(ctx, cid, impRes.BatchID)
		if err != nil || undoRes == nil || undoRes.RemovedCount != 1 {
			t.Fatalf("UndoBulkPhotoImport failed: res=%+v err=%v", undoRes, err)
		}

		metaAfterUndo, err := picSvc.GetMetadata(ctx, cid, "108050")
		if err != nil || metaAfterUndo == nil || len(metaAfterUndo.Records.Rows) != 0 {
			t.Fatalf("expected 0 picture metadata rows after bulk undo, got meta=%+v err=%v", metaAfterUndo, err)
		}
	})
}

func TestOptionCNilServiceReceiverGuards(t *testing.T) {
	ctx := context.Background()

	var nilClass *ClassificationService
	if _, err := nilClass.ListSpeciesAttributeFields(ctx, "cid"); err == nil {
		t.Fatal("expected error from nil ClassificationService.ListSpeciesAttributeFields")
	}
	if _, err := nilClass.ListSpeciesAttributeValues(ctx, "cid", "Lifeform"); err == nil {
		t.Fatal("expected error from nil ClassificationService.ListSpeciesAttributeValues")
	}
	if _, err := nilClass.PreviewAttributeLump(ctx, "cid", AttributeLumpRequest{}); err == nil {
		t.Fatal("expected error from nil ClassificationService.PreviewAttributeLump")
	}
	if _, err := nilClass.ApplyAttributeLump(ctx, "cid", "Lump", AttributeLumpRequest{}); err == nil {
		t.Fatal("expected error from nil ClassificationService.ApplyAttributeLump")
	}
	if _, err := nilClass.SetHierarchyBreaksOnChildren(ctx, "cid", SetHierarchyBreaksOnChildrenRequest{}); err == nil {
		t.Fatal("expected error from nil ClassificationService.SetHierarchyBreaksOnChildren")
	}
	if _, err := nilClass.SaveHierarchyUnderNode(ctx, "cid", SaveHierarchyUnderNodeRequest{}); err == nil {
		t.Fatal("expected error from nil ClassificationService.SaveHierarchyUnderNode")
	}
	if _, err := nilClass.MergeHierarchyTables(ctx, "cid", MergeHierarchyTablesRequest{}); err == nil {
		t.Fatal("expected error from nil ClassificationService.MergeHierarchyTables")
	}

	var nilEnv *EnvironmentReportService
	if _, err := nilEnv.BuildSUsWithPlotsReport(ctx, "cid", SUsWithPlotsRequest{}); err == nil {
		t.Fatal("expected error from nil EnvironmentReportService.BuildSUsWithPlotsReport")
	}
	if _, err := nilEnv.RenderSUsWithPlotsHTML(ctx, "cid", SUsWithPlotsRequest{}); err == nil {
		t.Fatal("expected error from nil EnvironmentReportService.RenderSUsWithPlotsHTML")
	}
	if _, err := nilEnv.ExportSUsWithPlotsWorkbook(ctx, "cid", SUsWithPlotsExportRequest{}); err == nil {
		t.Fatal("expected error from nil EnvironmentReportService.ExportSUsWithPlotsWorkbook")
	}

	var nilPic *PictureService
	if _, err := nilPic.ScanBulkPhotoFolder(ctx, "cid", BulkPhotoScanRequest{}); err == nil {
		t.Fatal("expected error from nil PictureService.ScanBulkPhotoFolder")
	}
	if _, err := nilPic.ImportBulkPhotos(ctx, "cid", BulkPhotoImportRequest{}); err == nil {
		t.Fatal("expected error from nil PictureService.ImportBulkPhotos")
	}
	if _, err := nilPic.UndoBulkPhotoImport(ctx, "cid", "batch"); err == nil {
		t.Fatal("expected error from nil PictureService.UndoBulkPhotoImport")
	}
}
