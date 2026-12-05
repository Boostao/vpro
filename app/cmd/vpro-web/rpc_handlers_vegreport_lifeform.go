package main

import (
	"context"
	"errors"

	"github.com/boostao/vpro/app/internal/vegreport"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func (r *RPCRouter) registerVegReportLifeformAndQuickRunHandlers() {
	const svc = "VegetationReportService"

	r.register(svc, "GetVegetationWorkbookReview", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		requestJSON, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out *vegreport.VegetationWorkbookReview
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			wb, innerErr := vegreport.NewVegetationWorkbookService(carrier)
			if innerErr != nil {
				return innerErr
			}
			out, innerErr = wb.GetReview(c.ctx, contextID, requestJSON)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "ExportReviewedVegetationWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		requestJSON, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-long-vegetation.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			rewritten, err := rewriteJSONField(requestJSON, "destination", filePath)
			if err != nil {
				cleanup()
				return nil, err
			}
			var outcome *vegreport.VegetationWorkbookOutcome
			err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
				wb, innerErr := vegreport.NewVegetationWorkbookService(carrier)
				if innerErr != nil {
					return innerErr
				}
				outcome, innerErr = wb.ExportReviewed(ctx, contextID, rewritten)
				return innerErr
			})
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				msg := "vegetation workbook export did not produce a file"
				if outcome != nil && outcome.ErrorMessage != "" {
					msg = outcome.ErrorMessage
				}
				return nil, errors.New(msg)
			}
			_, dlURL, safeName, err := c.server.downloads.Register(outcome.Path, dirPath, filename)
			if err != nil {
				cleanup()
				return nil, err
			}
			outcome.Path = safeName
			outcome.RequestedDestination = safeName
			return &downloadResult{
				Outcome:     outcome,
				DownloadURL: dlURL,
				Filename:    safeName,
			}, nil
		})
	})

	// --- Lifeform & Species Attribute Summary ---

	r.register(svc, "PreviewLifeformSummary", "rpc", true, func(c *rpcCall) (any, error) {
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
		s, err := vegreport.NewLifeformSummaryService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.Preview(c.ctx, contextID)
	})

	r.register(svc, "PreviewLifeformSummaryWithHierarchyBreakpoints", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		policy, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := vegreport.NewLifeformSummaryService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.PreviewWithHierarchyBreakpoints(c.ctx, contextID, policy)
	})

	r.register(svc, "GetLifeformWorkbookReview", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		requestJSON, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := vegreport.NewLifeformWorkbookService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetReview(c.ctx, contextID, requestJSON)
	})

	r.register(svc, "ExportReviewedLifeformWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		requestJSON, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			s, err := vegreport.NewLifeformWorkbookService(lease.Context)
			if err != nil {
				return nil, err
			}
			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-lifeform-summary.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			rewritten, err := rewriteJSONField(requestJSON, "destination", filePath)
			if err != nil {
				cleanup()
				return nil, err
			}
			outcome, err := s.ExportReviewed(ctx, contextID, rewritten)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				msg := "lifeform workbook export did not produce a file"
				if outcome != nil && outcome.ErrorMessage != "" {
					msg = outcome.ErrorMessage
				}
				return nil, errors.New(msg)
			}
			_, dlURL, safeName, err := c.server.downloads.Register(outcome.Path, dirPath, filename)
			if err != nil {
				cleanup()
				return nil, err
			}
			outcome.Path = safeName
			outcome.RequestedDestination = safeName
			return &downloadResult{
				Outcome:     outcome,
				DownloadURL: dlURL,
				Filename:    safeName,
			}, nil
		})
	})

	r.register(svc, "PreviewSpeciesAttributeSummary", "rpc", true, func(c *rpcCall) (any, error) {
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
		s, err := vegreport.NewSpeciesAttributeSummaryService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.Preview(c.ctx, contextID)
	})

	r.register(svc, "PreviewSpeciesAttributeSummaryWithHierarchyBreakpoints", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		policy, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := vegreport.NewSpeciesAttributeSummaryService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.PreviewWithHierarchyBreakpoints(c.ctx, contextID, policy)
	})

	// --- SiteUnit Exclusion Filters & Dynamic Hierarchy Breakpoint (~) ---

	r.register(svc, "GetDefaultSiteUnitExclusions", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		return vegreport.DefaultSiteUnitExclusionPatterns(), nil
	})

	r.register(svc, "PreviewSiteUnitExclusions", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.SiteUnitExclusionPreviewRequest](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return vegreport.PreviewSiteUnitExclusions(c.ctx, lease.Context, contextID, req)
	})

	r.register(svc, "ResolveHierarchyBreakpointUnits", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.HierarchyBreakpointRequest](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return vegreport.ResolveHierarchyBreakpointUnits(c.ctx, lease.Context, contextID, req)
	})

	r.register(svc, "PreviewSummaryVegetationWithExclusions", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.SummaryVegetationExclusionRequest](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return vegreport.PreviewSummaryVegetationWithExclusions(c.ctx, lease.Context, contextID, req)
	})

	r.register(svc, "PreviewLongVegetationWithExclusions", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationExclusionRequest](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return vegreport.PreviewLongVegetationWithExclusions(c.ctx, lease.Context, contextID, req)
	})

	// --- Read-Only QuickRun Workbook Downloads ---

	r.register(svc, "QuickRunSummaryVegetationWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.QuickSummaryVegetationRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			wb, err := buildSummaryVegetationWorkbook(lease.Context)
			if err != nil {
				return nil, err
			}
			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-summary-vegetation.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			savePrefs := false
			req.SavePreferences = &savePrefs
			req.OpenInSpreadsheet = false
			req.DestinationPath = filePath

			outcome, err := wb.QuickExportWorkbook(ctx, contextID, req)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				return nil, errors.New("summary vegetation quick workbook export did not produce a file")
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

	r.register(svc, "QuickRunLongVegetationWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.QuickLongVegetationRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-long-vegetation.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			savePrefs := false
			req.SavePreferences = &savePrefs
			req.OpenInSpreadsheet = false
			req.DestinationPath = filePath

			outcome, err := vegreport.QuickExportLongVegetationWorkbook(lease.Context, ctx, contextID, req)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				return nil, errors.New("long vegetation quick workbook export did not produce a file")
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

	r.register(svc, "QuickRunLifeformWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.QuickLifeformReportRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-lifeform-summary.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			req.OpenInSpreadsheet = false
			req.DestinationPath = filePath

			outcome, err := vegreport.QuickExportLifeformWorkbook(lease.Context, ctx, contextID, req)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				return nil, errors.New("lifeform quick workbook export did not produce a file")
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

	r.register(svc, "RenderSummaryVegetationHTMLReport", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.QuickSummaryVegetationRequest](c, 1)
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
		s, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.RenderHTMLReport(c.ctx, contextID, req)
	})

	r.register(svc, "RenderLongVegetationHTMLReport", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.QuickLongVegetationRequest](c, 1)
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
		return vegreport.RenderLongVegetationHTMLReport(lease.Context, c.ctx, contextID, req)
	})

	r.register(svc, "RenderLifeformHTMLReport", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.QuickLifeformReportRequest](c, 1)
		if err != nil {
			return nil, err
		}
		req.DestinationPath = ""
		req.OpenInSpreadsheet = false

		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return vegreport.RenderLifeformHTMLReport(lease.Context, c.ctx, contextID, req)
	})

}
