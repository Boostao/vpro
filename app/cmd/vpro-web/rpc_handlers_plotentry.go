package main

import (
	"github.com/boostao/vpro/app/internal/sourceform"
	"github.com/boostao/vpro/app/internal/twopage"
)

const plotEntryServiceName = "PlotEntryService"

func (r *RPCRouter) registerPlotEntryHandlers() {
	r.registerPlotEntryCoreHandlers()
	r.registerPlotEntrySIVIHandlers()
	r.registerPlotEntryTwoPageHandlers()
	r.registerPlotEntryReferenceAndDiagHandlers()
}

func buildTwoPageEntryReaders(refs *webReferenceCatalogs) twopage.TwoPageEntryReferenceReaders {
	var readers twopage.TwoPageEntryReferenceReaders
	if refs == nil {
		return readers
	}
	if refs.siteCodes != nil {
		readers.Shared.Site = refs.siteCodes
	}
	if refs.regionCodes != nil {
		readers.Shared.Region = refs.regionCodes
		readers.Ecosection = refs.regionCodes
	}
	if refs.parentCodes != nil {
		readers.Shared.Parent = refs.parentCodes
	}
	if refs.geologyCodes != nil {
		readers.Shared.Geology = refs.geologyCodes
	}
	if refs.bec != nil {
		readers.Shared.Bec = refs.bec
		readers.Series = refs.bec
	}
	if refs.quality != nil {
		readers.Quality = refs.quality
	}
	if refs.soilCodes != nil {
		readers.Soil = refs.soilCodes
	}
	return readers
}

func buildSIVISharedReaders(refs *webReferenceCatalogs) sourceform.SourceParentSharedReferenceReaders {
	if refs == nil {
		return sourceform.SourceParentSharedReferenceReaders{}
	}
	return sourceform.SourceParentSharedReferenceReaders{
		Site:    refs.siteCodes,
		Region:  refs.regionCodes,
		Parent:  refs.parentCodes,
		Geology: refs.geologyCodes,
		Bec:     refs.bec,
	}
}

func (r *RPCRouter) registerPlotEntryCoreHandlers() {
	const svc = plotEntryServiceName

	// Session-scoped PlotService read delegates

	r.register(svc, "CanEditMasterBEC", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		return false, nil
	})

	r.register(svc, "GetHeaderCapabilities", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(0); err != nil {
			return nil, err
		}
		lease, _, err := c.acquireSessionLease()
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		plots, err := lease.Context.Plots.WithRequestContext(c.ctx)
		if err != nil {
			return nil, err
		}
		return plots.GetHeaderCapabilities()
	})

	r.register(svc, "GetChildCapabilities", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		kind, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		lease, _, err := c.acquireSessionLease()
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		plots, err := lease.Context.Plots.WithRequestContext(c.ctx)
		if err != nil {
			return nil, err
		}
		return plots.GetChildCapabilities(kind)
	})

	r.register(svc, "GetPlot", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		plotNumber, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		lease, _, err := c.acquireSessionLease()
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		plots, err := lease.Context.Plots.WithRequestContext(c.ctx)
		if err != nil {
			return nil, err
		}
		return plots.GetPlot(plotNumber)
	})

	r.register(svc, "ListVegRecords", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		plotNumber, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		lease, _, err := c.acquireSessionLease()
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		plots, err := lease.Context.Plots.WithRequestContext(c.ctx)
		if err != nil {
			return nil, err
		}
		return plots.ListVegRecords(plotNumber)
	})

	r.register(svc, "ListHumusRecords", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		plotNumber, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		lease, _, err := c.acquireSessionLease()
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		plots, err := lease.Context.Plots.WithRequestContext(c.ctx)
		if err != nil {
			return nil, err
		}
		return plots.ListHumusRecords(plotNumber)
	})

	r.register(svc, "ListMineralRecords", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		plotNumber, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		lease, _, err := c.acquireSessionLease()
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		plots, err := lease.Context.Plots.WithRequestContext(c.ctx)
		if err != nil {
			return nil, err
		}
		return plots.ListMineralRecords(plotNumber)
	})

	r.register(svc, "ListOtherRecords", "rpc", false, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(1); err != nil {
			return nil, err
		}
		plotNumber, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		lease, _, err := c.acquireSessionLease()
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		plots, err := lease.Context.Plots.WithRequestContext(c.ctx)
		if err != nil {
			return nil, err
		}
		return plots.ListOtherRecords(plotNumber)
	})
}
