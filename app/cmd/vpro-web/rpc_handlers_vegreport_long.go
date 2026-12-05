package main

import (
	"context"
	"errors"

	"github.com/boostao/vpro/app/internal/vegreport"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func (r *RPCRouter) registerVegReportLongHandlers() {
	const svc = "VegetationReportService"

	// --- Long Vegetation options, previews, preferences (all in-memory per session!) ---

	r.register(svc, "GetLongVegetationOptions", "rpc", false, func(c *rpcCall) (any, error) {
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
		var out vegreport.LongVegetationOptions
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.GetLongVegetationOptions(carrier, c.ctx, contextID)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "PreviewLongVegetation", "rpc", false, func(c *rpcCall) (any, error) {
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
		var out vegreport.LongVegetationPreview
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.PreviewLongVegetation(carrier, c.ctx, contextID)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "GetLongVegetationTabPreferences", "prefs", false, func(c *rpcCall) (any, error) {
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
		return vegreport.NewLongVegetationAllPreferencesService(lease.Context).GetAll(c.ctx, contextID)
	})

	r.register(svc, "SaveLongVegetationTabPreferences", "prefs", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationTabPreferencesSaveRequest](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return vegreport.NewLongVegetationAllPreferencesService(lease.Context).SaveTab(c.ctx, contextID, req), nil
	})

	registerLVPrefPair := func(
		getName, saveName string,
		getFn func(*vegreport.LongVegetationAllPreferencesService, context.Context, string) (any, error),
		saveFn func(*vegreport.LongVegetationAllPreferencesService, context.Context, string, string) any,
	) {
		r.register(svc, getName, "prefs", false, func(c *rpcCall) (any, error) {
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
			return getFn(vegreport.NewLongVegetationAllPreferencesService(lease.Context), c.ctx, contextID)
		})
		r.register(svc, saveName, "prefs", false, func(c *rpcCall) (any, error) {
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
			return saveFn(vegreport.NewLongVegetationAllPreferencesService(lease.Context), c.ctx, contextID, requestJSON), nil
		})
	}

	registerLVPrefPair(
		"GetLongVegetationPreferences", "SaveLongVegetationPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.Title.GetLongVegetationPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.Title.SaveLongVegetationPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationStatisticsPreferences", "SaveLongVegetationStatisticsPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.Statistics.GetLongVegetationStatisticsPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.Statistics.SaveLongVegetationStatisticsPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationSwitchPreferences", "SaveLongVegetationSwitchPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.Switch.GetLongVegetationSwitchPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.Switch.SaveLongVegetationSwitchPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationThresholdPreferences", "SaveLongVegetationThresholdPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.Threshold.GetLongVegetationThresholdPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.Threshold.SaveLongVegetationThresholdPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationGroupPreferences", "SaveLongVegetationGroupPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.Group.GetLongVegetationGroupPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.Group.SaveLongVegetationGroupPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationQualityNullPreferences", "SaveLongVegetationQualityNullPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.QualityNull.GetLongVegetationQualityNullPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.QualityNull.SaveLongVegetationQualityNullPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationQualityMinimumPreferences", "SaveLongVegetationQualityMinimumPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.QualityMin.GetLongVegetationQualityMinimumPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.QualityMin.SaveLongVegetationQualityMinimumPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationNamingPreferences", "SaveLongVegetationNamingPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.Naming.GetLongVegetationNamingPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.Naming.SaveLongVegetationNamingPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationSelectedFieldPreferences", "SaveLongVegetationSelectedFieldPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.SelectedField.GetLongVegetationSelectedFieldPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.SelectedField.SaveLongVegetationSelectedFieldPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationEnforcementPreferences", "SaveLongVegetationEnforcementPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.Enforcement.GetLongVegetationEnforcementPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.Enforcement.SaveLongVegetationEnforcementPreferences(ctx, id, raw)
		},
	)
	registerLVPrefPair(
		"GetLongVegetationUnitPreferences", "SaveLongVegetationUnitPreferences",
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id string) (any, error) {
			return s.Unit.GetLongVegetationUnitPreferences(ctx, id)
		},
		func(s *vegreport.LongVegetationAllPreferencesService, ctx context.Context, id, raw string) any {
			return s.Unit.SaveLongVegetationUnitPreferences(ctx, id, raw)
		},
	)

	// --- Long Vegetation Selected-Unit Selection & Project Scope (per-session carrier) ---

	r.register(svc, "BuildLongVegetationSelectedUnitSelection", "prefs", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		revision, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out *vegreport.LongVegetationSelectedUnitSelection
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationSelectedUnitSelectionService(carrier).BuildLongVegetationSelectedUnitSelection(c.ctx, contextID, revision)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "GetLongVegetationSelectedUnitSelection", "rpc", false, func(c *rpcCall) (any, error) {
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
		var out *vegreport.LongVegetationSelectedUnitSelection
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationSelectedUnitSelectionService(carrier).GetLongVegetationSelectedUnitSelection(c.ctx, contextID)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "SetLongVegetationSelectedUnitFields", "prefs", false, func(c *rpcCall) (any, error) {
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
		var out *vegreport.LongVegetationSelectedUnitSelection
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationSelectedUnitSelectionService(carrier).SetLongVegetationSelectedUnitFields(c.ctx, contextID, requestJSON)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "BuildLongVegetationProjectScope", "prefs", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		revision, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out *vegreport.LongVegetationReportScope
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationReportScopeService(carrier).BuildLongVegetationProjectScope(c.ctx, contextID, revision)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "GetLongVegetationProjectFieldDefinitions", "rpc", false, func(c *rpcCall) (any, error) {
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
		var out *vegreport.LongVegetationProjectFieldDefinitions
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationReportScopeService(carrier).GetLongVegetationProjectFieldDefinitions(c.ctx, contextID)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "GetLongVegetationProjectOptions", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationProjectReadRequest](c, 1)
		if err != nil {
			return nil, err
		}
		raw, err := marshalTypedJSON(req)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out vegreport.LongVegetationProjectOptions
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationReportScopeService(carrier).GetLongVegetationProjectOptions(c.ctx, contextID, raw)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "GetLongVegetationProjectUnitPreferences", "prefs", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationProjectReadRequest](c, 1)
		if err != nil {
			return nil, err
		}
		raw, err := marshalTypedJSON(req)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out vegreport.LongVegetationProjectUnitPreferences
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationReportScopeService(carrier).GetLongVegetationProjectUnitPreferences(c.ctx, contextID, raw)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "GetLongVegetationReportScope", "rpc", false, func(c *rpcCall) (any, error) {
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
		var out *vegreport.LongVegetationReportScope
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationReportScopeService(carrier).GetLongVegetationReportScope(c.ctx, contextID)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "PreviewLongVegetationProject", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationProjectReadRequest](c, 1)
		if err != nil {
			return nil, err
		}
		raw, err := marshalTypedJSON(req)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out vegreport.LongVegetationProjectPreview
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationReportScopeService(carrier).PreviewLongVegetationProject(c.ctx, contextID, raw)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "SaveLongVegetationProjectUnits", "prefs", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationProjectUnitRequest](c, 1)
		if err != nil {
			return nil, err
		}
		raw, err := marshalTypedJSON(req)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out vegreport.LongVegetationProjectUnitOutcome
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			out = vegreport.NewLongVegetationReportScopeService(carrier).SaveLongVegetationProjectUnits(c.ctx, contextID, raw)
			return nil
		})
		return out, err
	})

	r.register(svc, "SetLongVegetationProjectFields", "prefs", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationSelectedUnitFieldsRequest](c, 1)
		if err != nil {
			return nil, err
		}
		if req.Fields == nil {
			req.Fields = []string{}
		}
		raw, err := marshalTypedJSON(req)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out *vegreport.LongVegetationReportScope
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationReportScopeService(carrier).SetLongVegetationProjectFields(c.ctx, contextID, raw)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "SetLongVegetationReportScope", "prefs", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationScopeRequest](c, 1)
		if err != nil {
			return nil, err
		}
		raw, err := marshalTypedJSON(req)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out *vegreport.LongVegetationReportScope
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationReportScopeService(carrier).SetLongVegetationReportScope(c.ctx, contextID, raw)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "GetLongVegetationProjectWorkbookReview", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationProjectWorkbookReadRequest](c, 1)
		if err != nil {
			return nil, err
		}
		raw, err := marshalTypedJSON(req)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		var out *vegreport.LongVegetationProjectWorkbookReview
		err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
			var innerErr error
			out, innerErr = vegreport.NewLongVegetationProjectWorkbookService(carrier).GetReview(c.ctx, contextID, raw)
			return innerErr
		})
		return out, err
	})

	r.register(svc, "ExportReviewedLongVegetationProjectWorkbook", "download", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		req, err := decodeArg[vegreport.LongVegetationProjectWorkbookExportRequest](c, 1)
		if err != nil {
			return nil, err
		}
		return c.withExportSlot(func(ctx context.Context) (*downloadResult, error) {
			lease, err := c.server.pool.AcquireByContextID(ctx, contextID, c.session.Prefs)
			if err != nil {
				return nil, err
			}
			defer lease.Release()

			filename := sanitizeDownloadFilename(lease.Dataset.Project + "-long-vegetation-project.xlsx")
			filePath, dirPath, cleanup, err := c.server.downloads.MintTempPath(filename)
			if err != nil {
				return nil, err
			}
			req.Destination = filePath // Strictly ignore client-supplied destination.
			raw, err := marshalTypedJSON(req)
			if err != nil {
				cleanup()
				return nil, err
			}
			var outcome *vegreport.VegetationWorkbookOutcome
			err = c.session.WithScopeCarrier(lease, func(carrier *vprocore.ContextService) error {
				var innerErr error
				outcome, innerErr = vegreport.NewLongVegetationProjectWorkbookService(carrier).ExportReviewed(ctx, contextID, raw)
				return innerErr
			})
			if err != nil {
				cleanup()
				return nil, err
			}
			if outcome == nil || outcome.Path == "" {
				cleanup()
				msg := "long vegetation project workbook export did not produce a file"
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

}
