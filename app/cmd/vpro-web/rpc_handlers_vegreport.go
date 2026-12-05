package main

import (
	"context"
	"errors"

	"github.com/boostao/vpro/app/internal/vegreport"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func buildSummaryVegetationWorkbook(ctxSvc *vprocore.ContextService) (*vegreport.SummaryVegetationWorkbookService, error) {
	summary, err := vegreport.NewSummaryVegetationService(ctxSvc)
	if err != nil {
		return nil, err
	}
	summaryEnv, err := vegreport.NewSummaryVegetationEnvironmentalService(summary)
	if err != nil {
		return nil, err
	}
	summaryEnvLF, err := vegreport.NewSummaryVegetationEnvironmentalLifeformService(summaryEnv)
	if err != nil {
		return nil, err
	}
	return vegreport.NewSummaryVegetationWorkbookService(summaryEnvLF)
}

func (r *RPCRouter) registerVegReportHandlers() {
	const svc = "VegetationReportService"

	// --- Summary Vegetation previews & workbook ---

	r.register(svc, "PreviewSummaryVegetation", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		average, err := decodeArg[int](c, 1)
		if err != nil {
			return nil, err
		}
		display, err := decodeArg[int](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.Preview(c.ctx, contextID, average, display)
	})

	r.register(svc, "PreviewSummaryVegetationClass", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(4); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		average, err := decodeArg[int](c, 1)
		if err != nil {
			return nil, err
		}
		display, err := decodeArg[int](c, 2)
		if err != nil {
			return nil, err
		}
		showClass, err := decodeArg[int](c, 3)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.PreviewClass(c.ctx, contextID, average, display, showClass)
	})

	r.register(svc, "PreviewSummaryVegetationGrouped", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		average, err := decodeArg[int](c, 1)
		if err != nil {
			return nil, err
		}
		groupAndOrder, err := decodeArg[int](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.PreviewGrouped(c.ctx, contextID, average, groupAndOrder)
	})

	r.register(svc, "PreviewSummaryVegetationGroupedDisplay", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(5); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		average, err := decodeArg[int](c, 1)
		if err != nil {
			return nil, err
		}
		groupAndOrder, err := decodeArg[int](c, 2)
		if err != nil {
			return nil, err
		}
		display, err := decodeArg[int](c, 3)
		if err != nil {
			return nil, err
		}
		showClass, err := decodeArg[int](c, 4)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.PreviewGroupedDisplay(c.ctx, contextID, average, groupAndOrder, display, showClass)
	})

	r.register(svc, "PreviewSummaryVegetationWithPreferences", "rpc", false, func(c *rpcCall) (any, error) {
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
		s, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.PreviewWithPreferences(c.ctx, contextID)
	})

	r.register(svc, "PreviewSummaryVegetationConfigured", "rpc", true, func(c *rpcCall) (any, error) {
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
		s, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.PreviewConfigured(c.ctx, contextID, requestJSON)
	})

	r.register(svc, "PreviewSummaryVegetationEnvironmental", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(4); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		average, err := decodeArg[int](c, 1)
		if err != nil {
			return nil, err
		}
		display, err := decodeArg[int](c, 2)
		if err != nil {
			return nil, err
		}
		showClass, err := decodeArg[int](c, 3)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		summary, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		envSvc, err := vegreport.NewSummaryVegetationEnvironmentalService(summary)
		if err != nil {
			return nil, err
		}
		return envSvc.PreviewEnvironmental(c.ctx, contextID, average, display, showClass)
	})

	r.register(svc, "PreviewSummaryVegetationEnvironmentalNumeric", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(4); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		average, err := decodeArg[int](c, 1)
		if err != nil {
			return nil, err
		}
		display, err := decodeArg[int](c, 2)
		if err != nil {
			return nil, err
		}
		showClass, err := decodeArg[int](c, 3)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		summary, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		envSvc, err := vegreport.NewSummaryVegetationEnvironmentalService(summary)
		if err != nil {
			return nil, err
		}
		return envSvc.PreviewEnvironmentalNumeric(c.ctx, contextID, average, display, showClass)
	})

	r.register(svc, "PreviewSummaryVegetationEnvironmentalLifeform", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(4); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		average, err := decodeArg[int](c, 1)
		if err != nil {
			return nil, err
		}
		display, err := decodeArg[int](c, 2)
		if err != nil {
			return nil, err
		}
		showClass, err := decodeArg[int](c, 3)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		summary, err := vegreport.NewSummaryVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		envSvc, err := vegreport.NewSummaryVegetationEnvironmentalService(summary)
		if err != nil {
			return nil, err
		}
		lfSvc, err := vegreport.NewSummaryVegetationEnvironmentalLifeformService(envSvc)
		if err != nil {
			return nil, err
		}
		return lfSvc.PreviewEnvironmentalLifeform(c.ctx, contextID, average, display, showClass)
	})

	r.register(svc, "GetSummaryVegetationWorkbookReview", "rpc", false, func(c *rpcCall) (any, error) {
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
		wb, err := buildSummaryVegetationWorkbook(lease.Context)
		if err != nil {
			return nil, err
		}
		return wb.GetReview(c.ctx, contextID, requestJSON)
	})

	r.register(svc, "GetSummaryVegetationWorkbookReviewFromPreferences", "rpc", false, func(c *rpcCall) (any, error) {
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
		wb, err := buildSummaryVegetationWorkbook(lease.Context)
		if err != nil {
			return nil, err
		}
		return wb.GetReviewFromPreferences(c.ctx, contextID)
	})

	r.register(svc, "ExportReviewedSummaryVegetationWorkbook", "download", false, func(c *rpcCall) (any, error) {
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

			wb, err := buildSummaryVegetationWorkbook(lease.Context)
			if err != nil {
				return nil, err
			}
			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-summary-vegetation.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			rewritten, err := rewriteJSONField(requestJSON, "destination", filePath)
			if err != nil {
				cleanup()
				return nil, err
			}
			outcome, err := wb.ExportReviewed(ctx, contextID, rewritten)
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				msg := "summary vegetation workbook export did not produce a file"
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

	// --- Summary Vegetation Preferences & Field Lists ---

	r.register(svc, "GetSummaryVegetationPreferences", "prefs", false, func(c *rpcCall) (any, error) {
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
		return vegreport.NewSummaryVegetationPreferencesService(lease.Context).GetSummaryVegetationPreferences(c.ctx, contextID)
	})

	r.register(svc, "SaveSummaryVegetationPreferences", "prefs", false, func(c *rpcCall) (any, error) {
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
		return vegreport.NewSummaryVegetationPreferencesService(lease.Context).SaveSummaryVegetationPreferences(c.ctx, contextID, requestJSON), nil
	})

	r.register(svc, "GetSummaryVegetationQualityPreferences", "prefs", false, func(c *rpcCall) (any, error) {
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
		return vegreport.NewSummaryVegetationQualityPreferencesService(lease.Context).GetSummaryVegetationQualityPreferences(c.ctx, contextID)
	})

	r.register(svc, "SaveSummaryVegetationQualityPreferences", "prefs", false, func(c *rpcCall) (any, error) {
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
		return vegreport.NewSummaryVegetationQualityPreferencesService(lease.Context).SaveSummaryVegetationQualityPreferences(c.ctx, contextID, requestJSON), nil
	})

	r.register(svc, "GetSummaryVegetationPresentationPreferences", "prefs", false, func(c *rpcCall) (any, error) {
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
		return vegreport.NewSummaryVegetationPresentationPreferencesService(lease.Context).GetSummaryVegetationPresentationPreferences(c.ctx, contextID)
	})

	r.register(svc, "SaveSummaryVegetationPresentationPreferences", "prefs", false, func(c *rpcCall) (any, error) {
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
		return vegreport.NewSummaryVegetationPresentationPreferencesService(lease.Context).SaveSummaryVegetationPresentationPreferences(c.ctx, contextID, requestJSON), nil
	})

	r.register(svc, "GetSummaryVegetationFieldList", "rpc", true, func(c *rpcCall) (any, error) {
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
		return vegreport.NewSummaryVegetationFieldListService(lease.Context).GetSummaryVegetationFieldList(c.ctx, contextID)
	})

	r.register(svc, "GetSummaryVegetationFieldListIndex", "rpc", true, func(c *rpcCall) (any, error) {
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
		return vegreport.NewSummaryVegetationFieldListService(lease.Context).GetSummaryVegetationFieldListIndex(c.ctx, contextID)
	})

	r.registerVegReportLongHandlers()
	r.registerVegReportLifeformAndQuickRunHandlers()
}
