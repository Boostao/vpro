package main

import (
	"github.com/boostao/vpro/app/internal/classification"
	"github.com/boostao/vpro/app/internal/sivi"
	"github.com/boostao/vpro/app/internal/sourceform"
	"github.com/boostao/vpro/app/internal/twopage"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func (r *RPCRouter) registerPlotEntrySIVIHandlers() {
	const svc = plotEntryServiceName

	// SIVI read-only original & reference endpoints

	r.register(svc, "GetSIVIParentSharedOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := sourceform.NewSourceParentSharedService(lease.Context)
		if err != nil {
			return nil, err
		}
		s.References = buildSIVISharedReaders(c.server.refs)
		return s.GetOriginal(c.ctx, contextID, plot)
	})

	r.register(svc, "GetSIVIParentSharedReferences", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		zone, err := decodeArg[vprocore.ProjectMetadataCell](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := sourceform.NewSourceParentSharedService(lease.Context)
		if err != nil {
			return nil, err
		}
		s.References = buildSIVISharedReaders(c.server.refs)
		return s.GetReferences(c.ctx, contextID, plot, zone)
	})

	r.register(svc, "GetSIVICoverOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		extended, err := decodeArg[bool](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := sivi.NewSIVICoverService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, extended)
	})

	r.register(svc, "GetSIVICombinedOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		extended, err := decodeArg[bool](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := sivi.NewSIVICombinedService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, extended)
	})

	r.register(svc, "GetSIVICollectedOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		extended, err := decodeArg[bool](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := sivi.NewSIVICollectedService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, extended)
	})

	r.register(svc, "GetSIVISpeciesOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		extended, err := decodeArg[bool](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := sourceform.NewSIVISpeciesService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, extended)
	})

	r.register(svc, "GetSIVISpeciesReferences", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := sourceform.NewSIVISpeciesService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetReferences(c.ctx, contextID, plot)
	})

	r.register(svc, "GetSIVIIdentityOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		extended, err := decodeArg[bool](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := sivi.NewSIVIIdentityService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, extended)
	})

	r.register(svc, "GetSIVICreationReferences", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(2); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := sivi.NewSIVICreationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetReferences(c.ctx, contextID, plot)
	})

}

func (r *RPCRouter) registerPlotEntryTwoPageHandlers() {
	const svc = plotEntryServiceName

	// Two-Page read-only original & reference endpoints

	r.register(svc, "GetTwoPageParentExtraOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		form, err := decodeArg[string](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := twopage.NewTwoPageParentExtraService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, form)
	})

	r.register(svc, "GetTwoPageParentCommonOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		form, err := decodeArg[string](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := twopage.NewTwoPageParentCommonService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, form)
	})

	r.register(svc, "GetTwoPageParentEntryOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		form, err := decodeArg[string](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := twopage.NewTwoPageParentEntryService(lease.Context, buildTwoPageEntryReaders(c.server.refs))
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, form)
	})

	r.register(svc, "GetTwoPageParentEntryReferences", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(4); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		form, err := decodeArg[string](c, 2)
		if err != nil {
			return nil, err
		}
		filters, err := decodeArg[twopage.TwoPageEntryReferenceFilters](c, 3)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := twopage.NewTwoPageParentEntryService(lease.Context, buildTwoPageEntryReaders(c.server.refs))
		if err != nil {
			return nil, err
		}
		return s.GetReferences(c.ctx, contextID, plot, form, filters)
	})

	r.register(svc, "GetTwoPageSoilOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		form, err := decodeArg[string](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := twopage.NewTwoPageSoilService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, form)
	})

	r.register(svc, "GetTwoPageSoilReferences", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		form, err := decodeArg[string](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := twopage.NewTwoPageSoilService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetReferences(c.ctx, contextID, plot, form)
	})

	r.register(svc, "GetTwoPageVegetationOriginal", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		form, err := decodeArg[string](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := twopage.NewTwoPageVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetOriginal(c.ctx, contextID, plot, form)
	})

	r.register(svc, "GetTwoPageVegetationSpeciesReferences", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(3); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		form, err := decodeArg[string](c, 2)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := twopage.NewTwoPageVegetationService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetSpeciesReferences(c.ctx, contextID, plot, form)
	})

	r.register(svc, "GetTwoPageProjectMetadataReview", "rpc", true, func(c *rpcCall) (any, error) {
		if err := c.requireArgCount(4); err != nil {
			return nil, err
		}
		contextID, err := decodeArg[string](c, 0)
		if err != nil {
			return nil, err
		}
		plot, err := decodeArg[string](c, 1)
		if err != nil {
			return nil, err
		}
		offset, err := decodeArg[int](c, 2)
		if err != nil {
			return nil, err
		}
		limit, err := decodeArg[int](c, 3)
		if err != nil {
			return nil, err
		}
		lease, err := c.acquireByContextID(contextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()
		s, err := classification.NewTwoPageProjectMetadataService(lease.Context)
		if err != nil {
			return nil, err
		}
		return s.GetReview(c.ctx, contextID, plot, offset, limit)
	})

}
