package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/spatial"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type becmasterFilterHTTPRequest struct {
	ContextID            string                          `json:"contextId"`
	Filter               *spatial.BECMasterFilterRequest `json:"filter,omitempty"`
	Mode                 string                          `json:"mode,omitempty"`
	Regions              []string                        `json:"regions,omitempty"`
	ProjectIDs           []string                        `json:"projectIds,omitempty"`
	PublicationIDs       []string                        `json:"publicationIds,omitempty"`
	NWLat                *float64                        `json:"nwLat,omitempty"`
	NWLon                *float64                        `json:"nwLon,omitempty"`
	SELat                *float64                        `json:"seLat,omitempty"`
	SELon                *float64                        `json:"seLon,omitempty"`
	Polygon              [][2]float64                    `json:"polygon,omitempty"`
	Polygons             [][][2]float64                  `json:"polygons,omitempty"`
	Zones                []string                        `json:"zones,omitempty"`
	Subzones             []string                        `json:"subzones,omitempty"`
	MinYear              *int                            `json:"minYear,omitempty"`
	MaxYear              *int                            `json:"maxYear,omitempty"`
	SuccessionalStatuses []string                        `json:"successionalStatuses,omitempty"`
	StructuralStages     []string                        `json:"structuralStages,omitempty"`
	InPublicationsOnly   bool                            `json:"inPublicationsOnly,omitempty"`
	SitePlotQualities    []string                        `json:"sitePlotQualities,omitempty"`
	VegPlotQualities     []string                        `json:"vegPlotQualities,omitempty"`
	SoilPlotQualities    []string                        `json:"soilPlotQualities,omitempty"`
	LocationAccuracy     string                          `json:"locationAccuracy,omitempty"`
}

func (r becmasterFilterHTTPRequest) toFilterRequest() spatial.BECMasterFilterRequest {
	if r.Filter != nil {
		return *r.Filter
	}
	return spatial.BECMasterFilterRequest{
		Mode:                 r.Mode,
		Regions:              r.Regions,
		ProjectIDs:           r.ProjectIDs,
		PublicationIDs:       r.PublicationIDs,
		NWLat:                r.NWLat,
		NWLon:                r.NWLon,
		SELat:                r.SELat,
		SELon:                r.SELon,
		Polygon:              r.Polygon,
		Polygons:             r.Polygons,
		Zones:                r.Zones,
		Subzones:             r.Subzones,
		MinYear:              r.MinYear,
		MaxYear:              r.MaxYear,
		SuccessionalStatuses: r.SuccessionalStatuses,
		StructuralStages:     r.StructuralStages,
		InPublicationsOnly:   r.InPublicationsOnly,
		SitePlotQualities:    r.SitePlotQualities,
		VegPlotQualities:     r.VegPlotQualities,
		SoilPlotQualities:    r.SoilPlotQualities,
		LocationAccuracy:     r.LocationAccuracy,
	}
}

type becmasterDownloadHTTPRequest struct {
	ContextID              string                          `json:"contextId"`
	Format                 string                          `json:"format"` // "vpro64" | "csv" | "gpkg" | "rds" | "turboveg" | "kml"
	PlotNumbers            []string                        `json:"plotNumbers,omitempty"`
	Filter                 *spatial.BECMasterFilterRequest `json:"filter,omitempty"`
	CRS                    string                          `json:"crs,omitempty"`
	IncludeAttributeTables *bool                           `json:"includeAttributeTables,omitempty"`
	TurboVegFormat         string                          `json:"turbovegFormat,omitempty"`
}

type becmasterDownloadHTTPResponse struct {
	DownloadURL string `json:"downloadUrl"`
	Filename    string `json:"filename"`
	Format      string `json:"format"`
	PlotCount   int    `json:"plotCount"`
	Bytes       int64  `json:"bytes"`
}

func (s *WebServer) acquireHTTPContextLease(ctx context.Context, r *http.Request, contextID string) (*vprocore.ReadOnlyLease, *LoadedSnapshot, error) {
	session, err := s.sessions.GetOrCreate(r.Header.Get("X-VPro-Session"))
	if err != nil {
		return nil, nil, &rpcError{status: http.StatusInternalServerError, message: fmt.Sprintf("initialize session: %v", err)}
	}
	snap := s.currentSnapshot()
	if snap == nil {
		return nil, nil, errServiceUnavailable("snapshot catalog is unavailable", 5)
	}
	if trimmed := strings.TrimSpace(contextID); trimmed != "" {
		lease, err := s.pool.AcquireByContextID(ctx, trimmed, session.Prefs)
		if err != nil {
			return nil, nil, err
		}
		return lease, snap, nil
	}
	sel, ok := session.Selection()
	if !ok {
		sel = snap.DefaultSelection()
	} else if _, found := snap.FindDataset(sel.DatasetID, ""); !found {
		sel = snap.DefaultSelection()
		session.SetSelection(sel)
	}
	lease, err := s.pool.Acquire(ctx, sel, session.Prefs)
	if err != nil {
		return nil, nil, err
	}
	return lease, snap, nil
}

func decodeStrictHTTPJSONBody(r *http.Request, dst any) error {
	limited := io.LimitReader(r.Body, maxRPCRequestBodyBytes+1)
	rawBody, err := io.ReadAll(limited)
	if err != nil {
		return errBadRequest("failed to read request body")
	}
	if len(rawBody) > maxRPCRequestBodyBytes {
		return &rpcError{status: http.StatusRequestEntityTooLarge, message: "request body exceeds maximum allowed size"}
	}
	if len(bytes.TrimSpace(rawBody)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(rawBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errBadRequest("invalid JSON request body: %v", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errBadRequest("unexpected trailing JSON data in request body")
	}
	return nil
}

func writeCachedJSONResponse(w http.ResponseWriter, r *http.Request, body []byte, etag string, hit bool) {
	if etag != "" {
		w.Header().Set("ETag", etag)
		if hit {
			w.Header().Set("X-VPro-Cache", "HIT")
		} else {
			w.Header().Set("X-VPro-Cache", "MISS")
		}
		w.Header().Set("Cache-Control", "private, max-age=60")
		if etagMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func (s *WebServer) handleBECMasterFilterOptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	contextID := strings.TrimSpace(r.URL.Query().Get("contextId"))
	lease, _, err := s.acquireHTTPContextLease(r.Context(), r, contextID)
	if err != nil {
		s.router.writeRPCError(w, err)
		return
	}
	defer lease.Release()

	cacheKey := BuildPreviewCacheKey(
		lease.Generation,
		"http",
		"becmaster-filter-options",
		[]json.RawMessage{json.RawMessage(strconv.Quote(lease.ContextID))},
	)
	if cachedBody, etag, ok := s.cache.GetView(cacheKey); ok {
		writeCachedJSONResponse(w, r, cachedBody, etag, true)
		return
	}

	opts, err := spatial.GetBECMasterFilterOptions(r.Context(), lease.Context, lease.ContextID)
	if err != nil {
		s.router.writeRPCError(w, err)
		return
	}
	encoded, err := json.Marshal(opts)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to encode BECMaster filter options")
		return
	}
	etag := s.cache.Set(cacheKey, encoded)
	writeCachedJSONResponse(w, r, encoded, etag, false)
}

func (s *WebServer) handleBECMasterFilter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req becmasterFilterHTTPRequest
	if err := decodeStrictHTTPJSONBody(r, &req); err != nil {
		s.router.writeRPCError(w, err)
		return
	}
	lease, _, err := s.acquireHTTPContextLease(r.Context(), r, req.ContextID)
	if err != nil {
		s.router.writeRPCError(w, err)
		return
	}
	defer lease.Release()

	filterReq := req.toFilterRequest()
	var cacheKey string
	if canonReq, mErr := json.Marshal(filterReq); mErr == nil {
		cacheKey = BuildPreviewCacheKey(
			lease.Generation,
			"http",
			"becmaster-filter",
			[]json.RawMessage{json.RawMessage(strconv.Quote(lease.ContextID)), canonReq},
		)
		if cachedBody, etag, ok := s.cache.GetView(cacheKey); ok {
			writeCachedJSONResponse(w, r, cachedBody, etag, true)
			return
		}
	}

	res, err := spatial.FilterBECMasterPlots(r.Context(), lease.Context, lease.ContextID, filterReq)
	if err != nil {
		s.router.writeRPCError(w, err)
		return
	}
	encoded, err := json.Marshal(res)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to encode BECMaster filter result")
		return
	}
	var etag string
	if cacheKey != "" {
		etag = s.cache.Set(cacheKey, encoded)
	}
	writeCachedJSONResponse(w, r, encoded, etag, false)
}

func (s *WebServer) withServerExportSlot(ctx context.Context, fn func(ctx context.Context) (*becmasterDownloadHTTPResponse, error)) (*becmasterDownloadHTTPResponse, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, s.cfg.ExportTimeout)
	defer cancel()

	select {
	case s.exportSem <- struct{}{}:
	case <-timeoutCtx.Done():
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, context.Canceled
		}
		return nil, errServiceUnavailable("export worker pool is busy; please retry shortly", 5)
	}
	s.exportInFlight.Add(1)
	defer func() {
		s.exportInFlight.Add(-1)
		<-s.exportSem
	}()

	return fn(timeoutCtx)
}

func (s *WebServer) handleBECMasterDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req becmasterDownloadHTTPRequest
	if err := decodeStrictHTTPJSONBody(r, &req); err != nil {
		s.router.writeRPCError(w, err)
		return
	}

	format := strings.ToLower(strings.TrimSpace(req.Format))
	switch format {
	case "vpro64", "csv", "gpkg", "rds", "turboveg", "kml":
	default:
		s.router.writeRPCError(w, errBadRequest("unsupported download format %q (supported: vpro64, csv, gpkg, rds, turboveg, kml)", req.Format))
		return
	}
	if len(req.PlotNumbers) == 0 && req.Filter == nil {
		s.router.writeRPCError(w, errBadRequest("download requires plotNumbers or filter"))
		return
	}

	resp, err := s.withServerExportSlot(r.Context(), func(ctx context.Context) (*becmasterDownloadHTTPResponse, error) {
		lease, snap, err := s.acquireHTTPContextLease(ctx, r, req.ContextID)
		if err != nil {
			return nil, err
		}
		defer lease.Release()

		plotNumbers, err := resolveBECMasterDownloadPlots(ctx, lease, req.PlotNumbers, req.Filter)
		if err != nil {
			return nil, err
		}
		if len(plotNumbers) == 0 {
			return nil, errBadRequest("no plots matched the requested download selection")
		}

		project := lease.Dataset.Project
		var suggestedName string
		switch format {
		case "vpro64":
			suggestedName = project + "-subset.db"
		case "csv":
			suggestedName = project + "-subset-csv.zip"
		case "gpkg":
			suggestedName = project + "-subset.gpkg"
		case "rds":
			suggestedName = project + "-subset.rds"
		case "turboveg":
			ext := ".xml"
			if strings.EqualFold(strings.TrimSpace(req.TurboVegFormat), "sqlite") {
				ext = ".sqlite"
			}
			suggestedName = project + "-subset-turboveg" + ext
		case "kml":
			suggestedName = project + "-subset.kml"
		}

		filename := sanitizeDownloadFilename(suggestedName)
		filePath, dirPath, cleanup, err := s.downloads.MintTempPath(filename)
		if err != nil {
			return nil, err
		}

		var outPath string
		switch format {
		case "vpro64":
			if err := buildFilteredVP08SubsetDB(ctx, lease, snap.Catalog.Immutable, plotNumbers, filePath); err != nil {
				cleanup()
				return nil, err
			}
			outPath = filePath

		case "csv":
			if err := exportFilteredCSVZip(ctx, lease, snap.Manifest.SnapshotID, plotNumbers, filePath); err != nil {
				cleanup()
				return nil, err
			}
			outPath = filePath

		case "kml":
			if err := exportFilteredKML(ctx, lease, plotNumbers, filePath); err != nil {
				cleanup()
				return nil, err
			}
			outPath = filePath

		case "gpkg", "rds", "turboveg":
			outPath, err = s.exportSubsetViaInterchange(ctx, lease, snap, plotNumbers, format, req, dirPath, filePath)
			if err != nil {
				cleanup()
				return nil, err
			}
		}

		info, err := os.Stat(outPath)
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("stat generated subset download: %w", err)
		}

		_, dlURL, safeName, err := s.downloads.Register(outPath, dirPath, filename)
		if err != nil {
			cleanup()
			return nil, err
		}

		return &becmasterDownloadHTTPResponse{
			DownloadURL: dlURL,
			Filename:    safeName,
			Format:      format,
			PlotCount:   len(plotNumbers),
			Bytes:       info.Size(),
		}, nil
	})
	if err != nil {
		s.router.writeRPCError(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, resp)
}

func resolveBECMasterDownloadPlots(
	ctx context.Context,
	lease *vprocore.ReadOnlyLease,
	explicit []string,
	filter *spatial.BECMasterFilterRequest,
) ([]string, error) {
	if len(explicit) == 0 && filter != nil {
		res, err := spatial.FilterBECMasterPlots(ctx, lease.Context, lease.ContextID, *filter)
		if err != nil {
			return nil, err
		}
		return res.PlotNumbers, nil
	}

	// Validate explicit plotNumbers against active scoped project/SU so bogus plot IDs are excluded.
	allRes, err := spatial.FilterBECMasterPlots(ctx, lease.Context, lease.ContextID, spatial.BECMasterFilterRequest{Mode: "all"})
	if err != nil {
		return nil, err
	}
	validSet := make(map[string]bool, len(allRes.PlotNumbers))
	for _, p := range allRes.PlotNumbers {
		validSet[p] = true
	}

	seen := make(map[string]bool, len(explicit))
	out := make([]string, 0, len(explicit))
	for _, p := range explicit {
		if p == "" || !utf8.ValidString(p) || strings.ContainsRune(p, 0) {
			return nil, errBadRequest("invalid plotNumber %q in download request", p)
		}
		if validSet[p] && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, nil
}
