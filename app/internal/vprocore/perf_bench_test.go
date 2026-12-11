package vprocore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func setupPerfBenchmarkContext(b *testing.B, plotCount int) (*ContextService, ProjectState, string) {
	b.Helper()
	root := b.TempDir()
	dataDir := filepath.Join(root, "data")
	cfgDir := filepath.Join(root, "config")
	for _, d := range []string{dataDir, cfgDir} {
		if err := os.MkdirAll(d, 0700); err != nil {
			b.Fatal(err)
		}
	}
	prefs, err := OpenDesktopConfig(dataDir, cfgDir)
	if err != nil {
		b.Fatal(err)
	}
	projects, err := NewSQLiteProjectService(dataDir, cfgDir, prefs)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = projects.CloseSQLiteContext() })
	plots, err := NewPlotServiceWithPreferences(projects)
	if err != nil {
		b.Fatal(err)
	}
	ctxSvc, err := NewContextService(projects, plots)
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	db, err := projects.Sqlite.ProjectDatabase(ctx)
	if err != nil {
		b.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	envStmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO "Sample_Env" ("PlotNumber","FieldNumber","PlotRepresenting","Zone","SubZone","SiteSeries") VALUES (?,?,?,?,?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	adminStmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO "Sample_Admin" ("Plot","UserSiteUnit") VALUES (?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	vegStmt, err := tx.PrepareContext(ctx, `INSERT INTO "Sample_Veg" ("ID","PlotNumber","Species","Cover1") VALUES (?,?,?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	humusStmt, err := tx.PrepareContext(ctx, `INSERT INTO "Sample_Humus" ("ID","PlotNumber","Horizon","UpperDepth","LowerDepth") VALUES (?,?,?,?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	mineralStmt, err := tx.PrepareContext(ctx, `INSERT INTO "Sample_Mineral" ("ID","PlotNumber","Horizon","UpperDepth","LowerDepth") VALUES (?,?,?,?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	otherStmt, err := tx.PrepareContext(ctx, `INSERT INTO "Sample_Other" ("ID","PlotNumber","DataName","DataItem") VALUES (?,?,?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	var lastPlot string
	for i := 0; i < plotCount; i++ {
		pn := fmt.Sprintf("B%06d", i)
		lastPlot = pn
		if _, err := envStmt.ExecContext(ctx, pn, "FN"+pn, "Forest", "CWH", "xm1", "01"); err != nil {
			b.Fatal(err)
		}
		if _, err := adminStmt.ExecContext(ctx, pn, "CWHxm1/01"); err != nil {
			b.Fatal(err)
		}
	}
	// Populate rich child rows on the last plot (20 veg + 3 humus + 4 mineral + 3 other = 30 child rows)
	baseID := int64(900000)
	for j := 0; j < 20; j++ {
		if _, err := vegStmt.ExecContext(ctx, baseID+int64(j), lastPlot, fmt.Sprintf("SPP%03d", j), float64(j+1)); err != nil {
			b.Fatal(err)
		}
	}
	for j := 0; j < 3; j++ {
		if _, err := humusStmt.ExecContext(ctx, baseID+100+int64(j), lastPlot, "F", float64(10-j*2), float64(8-j*2)); err != nil {
			b.Fatal(err)
		}
	}
	for j := 0; j < 4; j++ {
		if _, err := mineralStmt.ExecContext(ctx, baseID+200+int64(j), lastPlot, "Bf", float64(j*10), float64((j+1)*10)); err != nil {
			b.Fatal(err)
		}
	}
	for j := 0; j < 3; j++ {
		if _, err := otherStmt.ExecContext(ctx, baseID+300+int64(j), lastPlot, fmt.Sprintf("Note%d", j), "Value"); err != nil {
			b.Fatal(err)
		}
	}
	_, _ = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS "idx_bench_env_plot" ON "Sample_Env" ("PlotNumber")`)
	_, _ = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS "idx_bench_admin_plot" ON "Sample_Admin" ("Plot")`)
	_, _ = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS "idx_bench_veg_plot" ON "Sample_Veg" ("PlotNumber")`)
	envStmt.Close()
	adminStmt.Close()
	vegStmt.Close()
	humusStmt.Close()
	mineralStmt.Close()
	otherStmt.Close()
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	state, err := projects.GetState(ctx)
	if err != nil {
		b.Fatal(err)
	}
	return ctxSvc, state, lastPlot
}

func BenchmarkLookupScopedPlot_2000(b *testing.B) {
	ctxSvc, state, targetPlot := setupPerfBenchmarkContext(b, 2000)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := ctxSvc.LookupScopedPlot(ctx, state.ContextID, ScopedPlotLookup{PlotNumber: targetPlot})
		if err != nil || res.Plot.PlotNumber != targetPlot {
			b.Fatalf("LookupScopedPlot failed: %v", err)
		}
	}
}

func BenchmarkReadSQLiteLiteralTextRows_2000(b *testing.B) {
	ctxSvc, _, targetPlot := setupPerfBenchmarkContext(b, 2000)
	ctx := context.Background()
	owner := ctxSvc.Projects.Sqlite
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tbl, err := ReadSQLiteLiteralTextRows(ctx, owner.conn, "project", "Sample_Env", "PlotNumber", targetPlot, "")
		if err != nil || len(tbl.Rows) != 1 {
			b.Fatalf("ReadSQLiteLiteralTextRows failed: rows=%d err=%v", len(tbl.Rows), err)
		}
	}
}

func BenchmarkListPlotsCatalogLoop_2000(b *testing.B) {
	ctxSvc, _, _ := setupPerfBenchmarkContext(b, 2000)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		totalRead := 0
		for off := 0; off < 2000; off += 200 {
			page, err := ctxSvc.Projects.ListPlots(ctx, off, 200)
			if err != nil {
				b.Fatal(err)
			}
			totalRead += len(page.Plots)
			if len(page.Plots) < 200 {
				break
			}
		}
		if totalRead < 2000 {
			b.Fatalf("expected >=2000 plots, got %d", totalRead)
		}
	}
}

func BenchmarkCopyPlotSerialNPlusOne_30Children(b *testing.B) {
	ctxSvc, state, srcPlot := setupPerfBenchmarkContext(b, 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		targetPlot := fmt.Sprintf("CS%05d", i)
		err := ctxSvc.Edit(state.ContextID, func(plots *PlotService) error {
			h, err := plots.GetPlot(srcPlot)
			if err != nil {
				return err
			}
			veg, err := plots.ListVegRecords(srcPlot)
			if err != nil {
				return err
			}
			humus, err := plots.ListHumusRecords(srcPlot)
			if err != nil {
				return err
			}
			mineral, err := plots.ListMineralRecords(srcPlot)
			if err != nil {
				return err
			}
			other, err := plots.ListOtherRecords(srcPlot)
			if err != nil {
				return err
			}
			h.PlotNumber = targetPlot
			h.Locked = false
			if err := plots.CreatePlot(*h); err != nil {
				return err
			}
			for _, r := range veg {
				r.ID = 0
				r.PlotNumber = targetPlot
				if err := plots.SaveVegRecord(r); err != nil {
					return err
				}
			}
			for _, r := range humus {
				r.ID = 0
				r.PlotNumber = targetPlot
				if err := plots.SaveHumusRecord(r); err != nil {
					return err
				}
			}
			for _, r := range mineral {
				r.ID = 0
				r.PlotNumber = targetPlot
				if err := plots.SaveMineralRecord(r); err != nil {
					return err
				}
			}
			for _, r := range other {
				r.ID = 0
				r.PlotNumber = targetPlot
				if err := plots.SaveOtherRecord(r); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkListPlotCatalogSingleQuery_2000(b *testing.B) {
	ctxSvc, state, _ := setupPerfBenchmarkContext(b, 2000)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		page, err := ctxSvc.ListPlotCatalog(ctx, state.ContextID, 2000)
		if err != nil || len(page.Plots) < 2000 {
			b.Fatalf("ListPlotCatalog failed: len=%d err=%v", len(page.Plots), err)
		}
	}
}

func BenchmarkListAllPlotNumbers_2000(b *testing.B) {
	ctxSvc, state, _ := setupPerfBenchmarkContext(b, 2000)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		plots, err := ctxSvc.ListAllPlotNumbers(ctx, state.ContextID)
		if err != nil || len(plots) < 2000 {
			b.Fatalf("ListAllPlotNumbers failed: len=%d err=%v", len(plots), err)
		}
	}
}

func BenchmarkCopyPlotAtomicSingleTx_30Children(b *testing.B) {
	ctxSvc, state, srcPlot := setupPerfBenchmarkContext(b, 200)
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		targetPlot := fmt.Sprintf("CA%05d", i)
		copied, err := ctxSvc.CopyPlot(ctx, state.ContextID, srcPlot, targetPlot)
		if err != nil || copied == nil || copied.PlotNumber != targetPlot {
			b.Fatalf("CopyPlot failed: %v", err)
		}
	}
}
