package main

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/boostao/vpro/app/internal/envreport"
	"github.com/boostao/vpro/app/internal/rsidecar"
)

func (r *RPCRouter) registerEnvReportClimateAndQuickRunHandlers() {
	const svc = "EnvironmentReportService"

	// --- Read-Only R Sidecar (guarded by VPRO_WEB_R_CONCURRENCY semaphore) ---

	r.register(svc, "DetectRRuntime", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		return c.withRSlot(func(ctx context.Context) (any, error) {
			return rsidecar.DetectRRuntime(ctx, c.server.rRuntimeOptions()...)
		})
	})

	r.register(svc, "GetCachedPlotClimate", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		refPeriod, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return rsidecar.GetCachedPlotClimate(c.ctx, lease.Context, contextID, refPeriod)
	})

	r.register(svc, "ComputePlotClimateAndDualEdatopic", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[rsidecar.ClimateEdatopicRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withRSlot(func(ctx context.Context) (any, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()
			return rsidecar.ComputePlotClimateAndDualEdatopic(ctx, lease.Context, contextID, req, c.server.rRuntimeOptions()...)
		})
	})

	r.register(svc, "RunMultivariateClustering", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[rsidecar.ClusteringRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withRSlot(func(ctx context.Context) (any, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()
			return rsidecar.RunMultivariateClustering(ctx, lease.Context, contextID, req, c.server.rRuntimeOptions()...)
		})
	})

	r.register(svc, "RenderQuartoGuide", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[rsidecar.QuartoGuideRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withRSlot(func(ctx context.Context) (any, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			htmlFilename := sanitizeDownloadFilename(lease.Dataset.Project + "-bec-guide.html")
			htmlPath, dirPath, cleanup, err := c.server.downloads.MintTempPath(htmlFilename)
			if err != nil {
				return nil, err
			}
			req.DestinationPath = htmlPath // Strictly ignore client-supplied destinationPath.

			outcome, err := rsidecar.RenderQuartoGuide(ctx, lease.Context, contextID, req, c.server.rRuntimeOptions()...)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.HTMLPath == "" {
				cleanup()
				return nil, errors.New("Quarto guide rendering did not produce an HTML artifact")
			}

			servePath := outcome.HTMLPath
			serveName := htmlFilename
			if outcome.PDFPath != "" {
				if info, statErr := os.Stat(outcome.PDFPath); statErr == nil && info.Mode().IsRegular() {
					zipFilename := sanitizeDownloadFilename(lease.Dataset.Project + "-bec-guide-bundle.zip")
					zipPath := filepath.Join(dirPath, zipFilename)
					if zErr := packageGuideBundleZIP(zipPath, outcome.HTMLPath, outcome.PDFPath); zErr == nil {
						servePath = zipPath
						serveName = zipFilename
					}
				}
			}

			_, dlURL, safeName, err := c.server.downloads.Register(servePath, dirPath, serveName)
			if err != nil {
				cleanup()
				return nil, err
			}
			outcome.HTMLPath = filepath.Base(outcome.HTMLPath)
			if outcome.PDFPath != "" {
				outcome.PDFPath = filepath.Base(outcome.PDFPath)
			}
			return &downloadResult{
				Outcome:     outcome,
				DownloadURL: dlURL,
				Filename:    safeName,
			}, nil
		})
	})

	// --- Read-Only QuickRun Workbook Downloads ---

	r.register(svc, "QuickRunLongEnvironmentWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[envreport.QuickLongEnvironmentRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-long-environment.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			savePrefs := false
			req.SavePreferences = &savePrefs
			req.OpenInSpreadsheet = false
			req.DestinationPath = filePath

			outcome, err := envreport.QuickExportLongEnvironmentWorkbook(lease.Context, ctx, contextID, req)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				return nil, errors.New("long environment quick workbook export did not produce a file")
			}
			_, dlURL, safeName, err := c.server.downloads.Register(outcome.Path, dirPath, filename)
			if err != nil {
				cleanup()
				return nil, err
			}
			outcome.Path = safeName
			outcome.PreferencesSaved = false
			outcome.OpenedInSpreadsheet = false
			outcome.SpreadsheetNotice = ""
			return &downloadResult{
				Outcome:     outcome,
				DownloadURL: dlURL,
				Filename:    safeName,
			}, nil
		})
	})

	r.register(svc, "QuickRunSummaryEnvironmentWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[envreport.QuickSummaryEnvironmentRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-summary-environment.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			savePrefs := false
			req.SavePreferences = &savePrefs
			req.OpenInSpreadsheet = false
			req.DestinationPath = filePath

			outcome, err := envreport.QuickExportSummaryEnvironmentWorkbook(lease.Context, ctx, contextID, req)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				return nil, errors.New("summary environment quick workbook export did not produce a file")
			}
			_, dlURL, safeName, err := c.server.downloads.Register(outcome.Path, dirPath, filename)
			if err != nil {
				cleanup()
				return nil, err
			}
			outcome.Path = safeName
			outcome.PreferencesSaved = false
			outcome.OpenedInSpreadsheet = false
			outcome.SpreadsheetNotice = ""
			return &downloadResult{
				Outcome:     outcome,
				DownloadURL: dlURL,
				Filename:    safeName,
			}, nil
		})
	})

	r.register(svc, "QuickRunSubzoneMatrixWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[envreport.QuickSubzoneMatrixRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-subzone-matrix.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			req.OpenInSpreadsheet = false
			req.DestinationPath = filePath

			outcome, err := envreport.QuickExportSubzoneMatrixWorkbook(lease.Context, ctx, contextID, req)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				return nil, errors.New("subzone matrix quick workbook export did not produce a file")
			}
			_, dlURL, safeName, err := c.server.downloads.Register(outcome.Path, dirPath, filename)
			if err != nil {
				cleanup()
				return nil, err
			}
			outcome.Path = safeName
			outcome.PreferencesSaved = false
			outcome.OpenedInSpreadsheet = false
			outcome.SpreadsheetNotice = ""
			return &downloadResult{
				Outcome:     outcome,
				DownloadURL: dlURL,
				Filename:    safeName,
			}, nil
		})
	})

	// --- Read-Only Quarto-Style HTML Reports ---

	r.register(svc, "RenderLongEnvironmentHTMLReport", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[envreport.QuickLongEnvironmentRequest](c, 1)
		if err != nil {
			return nil, err
		}
		// Pure read-only HTML render: never persist preferences, write disk paths, or launch desktop apps.
		savePrefs := false
		req.SavePreferences = &savePrefs
		req.DestinationPath = ""
		req.OpenInSpreadsheet = false

		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return envreport.RenderLongEnvironmentHTMLReport(lease.Context, c.ctx, contextID, req)
	})

	r.register(svc, "RenderSummaryEnvironmentHTMLReport", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[envreport.QuickSummaryEnvironmentRequest](c, 1)
		if err != nil {
			return nil, err
		}
		// Pure read-only HTML render: never persist preferences, write disk paths, or launch desktop apps.
		savePrefs := false
		req.SavePreferences = &savePrefs
		req.DestinationPath = ""
		req.OpenInSpreadsheet = false

		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return envreport.RenderSummaryEnvironmentHTMLReport(lease.Context, c.ctx, contextID, req)
	})

	r.register(svc, "RenderSubzoneMatrixHTMLReport", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return envreport.RenderSubzoneMatrixHTMLReport(lease.Context, c.ctx, contextID)
	})

	// --- Table of Site Units with Plots (read-only report, HTML, and workbook download) ---

	r.register(svc, "BuildSUsWithPlotsReport", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[envreport.SUsWithPlotsRequest](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return envreport.BuildSUsWithPlotsReport(lease.Context, c.ctx, contextID, req)
	})

	r.register(svc, "RenderSUsWithPlotsHTML", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[envreport.SUsWithPlotsRequest](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return envreport.RenderSUsWithPlotsHTML(lease.Context, c.ctx, contextID, req)
	})

	r.register(svc, "ExportSUsWithPlotsWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[envreport.SUsWithPlotsExportRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-sus-with-plots.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			req.OpenInSpreadsheet = false
			req.DestinationPath = filePath // Strictly ignore any client-supplied destinationPath.

			outcome, err := envreport.ExportSUsWithPlotsWorkbook(lease.Context, ctx, contextID, req)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				return nil, errors.New("Table of Site Units with Plots workbook export did not produce a file")
			}
			_, dlURL, safeName, err := c.server.downloads.Register(outcome.Path, dirPath, filename)
			if err != nil {
				cleanup()
				return nil, err
			}
			outcome.Path = safeName
			outcome.PreferencesSaved = false
			outcome.OpenedInSpreadsheet = false
			outcome.SpreadsheetNotice = ""
			return &downloadResult{
				Outcome:     outcome,
				DownloadURL: dlURL,
				Filename:    safeName,
			}, nil
		})
	})

}

func packageGuideBundleZIP(zipPath string, files ...string) error {
	out, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	for _, srcPath := range files {
		if srcPath == "" {
			continue
		}
		src, err := os.Open(srcPath)
		if err != nil {
			_ = zw.Close()
			_ = out.Close()
			return err
		}
		entry, err := zw.Create(filepath.Base(srcPath))
		if err != nil {
			_ = src.Close()
			_ = zw.Close()
			_ = out.Close()
			return err
		}
		if _, err := io.Copy(entry, src); err != nil {
			_ = src.Close()
			_ = zw.Close()
			_ = out.Close()
			return err
		}
		_ = src.Close()
	}
	if err := zw.Close(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
