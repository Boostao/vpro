package main

import (
	"errors"

	"github.com/boostao/vpro/app/internal/lmh25rules"
	"github.com/boostao/vpro/app/internal/plotentry"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func (r *RPCRouter) registerPlotEntryReferenceAndDiagHandlers() {
	const svc = plotEntryServiceName

	// Reference picklist lookup delegates

	r.register(svc, "GetAllLists", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.references == nil {
			return nil, errors.New("reference catalogue is unavailable")
		}
		return c.server.refs.references.GetAllLists(c.ctx)
	})

	r.register(svc, "GetListItems", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		listName, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.references == nil {
			return nil, errors.New("reference catalogue is unavailable")
		}
		return c.server.refs.references.GetListItems(c.ctx, listName)
	})

	r.register(svc, "GetSpecies", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		code, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.references == nil {
			return nil, errors.New("reference catalogue is unavailable")
		}
		return c.server.refs.references.GetSpecies(c.ctx, code)
	})

	r.register(svc, "SearchSpecies", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		query, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		limit, err := decodeArg[int](c, 1)
		if err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.references == nil {
			return nil, errors.New("reference catalogue is unavailable")
		}
		return c.server.refs.references.SearchSpecies(c.ctx, query, limit)
	})

	r.register(svc, "ListExposureChoices", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.siteCodes == nil {
			return nil, errors.New("site code catalogue is unavailable")
		}
		return c.server.refs.siteCodes.ListExposureChoices(c.ctx)
	})

	r.register(svc, "ListSiteDisturbanceChoices", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.siteCodes == nil {
			return nil, errors.New("site code catalogue is unavailable")
		}
		return c.server.refs.siteCodes.ListSiteDisturbanceChoices(c.ctx)
	})

	r.register(svc, "ListGreatGroupChoices", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.soilCodes == nil {
			return nil, errors.New("soil code catalogue is unavailable")
		}
		return c.server.refs.soilCodes.ListGreatGroupChoices(c.ctx)
	})

	r.register(svc, "ListSubgroupChoices", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.soilCodes == nil {
			return nil, errors.New("soil code catalogue is unavailable")
		}
		return c.server.refs.soilCodes.ListSubgroupChoices(c.ctx)
	})

	r.register(svc, "ListParentCodeChoices", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		listName, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.parentCodes == nil {
			return nil, errors.New("parent code catalogue is unavailable")
		}
		return c.server.refs.parentCodes.ListChoices(c.ctx, listName)
	})

	r.register(svc, "ListBedrockChoices", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.geologyCodes == nil {
			return nil, errors.New("geology code catalogue is unavailable")
		}
		return c.server.refs.geologyCodes.ListBedrockChoices(c.ctx)
	})

	r.register(svc, "ListEcosectionChoices", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.regionCodes == nil {
			return nil, errors.New("region code catalogue is unavailable")
		}
		return c.server.refs.regionCodes.ListEcosectionChoices(c.ctx)
	})

	r.register(svc, "ListRegionChoices", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.regionCodes == nil {
			return nil, errors.New("region code catalogue is unavailable")
		}
		return c.server.refs.regionCodes.ListRegionChoices(c.ctx)
	})

	r.register(svc, "ListPlotQualityChoices", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		if c.server.refs == nil || c.server.refs.quality == nil {
			return nil, errors.New("plot quality catalogue is unavailable")
		}
		return c.server.refs.quality.ListPlotQualityChoices(c.ctx)
	})

	// LMH25 (2023) Pedon / Substrate / rSMR / rSNR diagnostics

	r.register(svc, "EvaluatePlotDiagnostics", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		header, err := decodeArg[vprocore.FS882Header](c, 0)
		if err != nil {
			return nil, err
		}
		humus, err := decodeArg[[]vprocore.HumusRecord](c, 1)
		if err != nil {
			return nil, err
		}
		mineral, err := decodeArg[[]vprocore.MineralRecord](c, 2)
		if err != nil {
			return nil, err
		}
		return lmh25rules.EvaluatePlotDiagnostics(header, humus, mineral), nil
	})

	r.register(svc, "EvaluateStoredPlotDiagnostics", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plotNumber, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		return lmh25rules.EvaluateStoredPlotDiagnostics(lease.Context, c.ctx, contextID, plotNumber)
	})

	r.register(svc, "GetPlotMensuration", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plotNumber, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		mens, err := plotentry.NewMensurationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return mens.GetPlotMensuration(c.ctx, contextID, plotNumber)
	})
}
