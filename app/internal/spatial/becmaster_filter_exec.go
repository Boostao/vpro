package spatial

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/boostao/vpro/app/internal/vprocore"
)

// GetBECMasterFilterOptions computes all BEC_plots_Shiny-parity filter choices for the active project context.
func GetBECMasterFilterOptions(ctx context.Context, contexts *vprocore.ContextService, contextID string) (*BECMasterFilterOptions, error) {
	if ctx == nil {
		return nil, errors.New("BECMaster filter options require a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if contexts == nil {
		return nil, errors.New("spatial context service is unavailable")
	}

	return vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (*BECMasterFilterOptions, error) {
		owner := plots.Projects.Sqlite
		unlock, err := owner.AcquireMutex(ctx)
		if err != nil {
			return nil, err
		}
		defer unlock()

		tx, err := owner.BeginReadSnapshot(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()

		rawRows, err := queryScopedBECMasterPlotRowsWithOptions(ctx, tx, owner, false)
		if err != nil {
			return nil, err
		}

		// Collect ProjectIDs & titles from Metadata + Env
		projMap := make(map[string]*BECMasterProjectOption) // upper(ProjectID) -> option
		qMeta := `"project".` + vprocore.QuoteHeaderIdentifier(owner.Selection.Project+"_Metadata")
		if mRows, mErr := tx.QueryContext(ctx, `SELECT COALESCE(CAST("ProjectID" AS TEXT), ''), COALESCE(CAST("ProjectTitle" AS TEXT), '') FROM `+qMeta); mErr == nil {
			if err := func() error {
				defer mRows.Close()
				for mRows.Next() {
					var pid, title string
					if sErr := mRows.Scan(&pid, &title); sErr == nil {
						pid = strings.TrimSpace(pid)
						title = strings.TrimSpace(title)
						if pid == "" {
							continue
						}
						key := strings.ToUpper(pid)
						opt, ok := projMap[key]
						if !ok {
							projMap[key] = &BECMasterProjectOption{ProjectID: pid, Title: title}
						} else if opt.Title == "" && title != "" {
							opt.Title = title
						}
					}
				}
				return mRows.Err()
			}(); err != nil {
				return nil, err
			}
		}

		zoneSet := make(map[string]struct{})
		subzonesByZoneSet := make(map[string]map[string]struct{})
		minYear, maxYear := 0, 0

		for _, r := range rawRows {
			if pid := strings.TrimSpace(r.projectID); pid != "" {
				key := strings.ToUpper(pid)
				opt, ok := projMap[key]
				if !ok {
					opt = &BECMasterProjectOption{ProjectID: pid}
					projMap[key] = opt
				}
				opt.PlotCount++
			}
			if z := strings.ToUpper(strings.TrimSpace(r.zone)); z != "" {
				zoneSet[z] = struct{}{}
				if subzonesByZoneSet[z] == nil {
					subzonesByZoneSet[z] = make(map[string]struct{})
				}
				if sz := strings.TrimSpace(r.subZone); sz != "" {
					subzonesByZoneSet[z][extractBECMasterSubzoneKey(z, sz)] = struct{}{}
				}
			}
			if y, ok := parseBECMasterPlotYear(r.dateStr); ok {
				if minYear == 0 || y < minYear {
					minYear = y
				}
				if y > maxYear {
					maxYear = y
				}
			}
		}

		projects := make([]BECMasterProjectOption, 0, len(projMap))
		for _, opt := range projMap {
			projects = append(projects, *opt)
		}
		sort.Slice(projects, func(i, j int) bool {
			li := strings.ToLower(projects[i].ProjectID)
			lj := strings.ToLower(projects[j].ProjectID)
			if li != lj {
				return li < lj
			}
			return projects[i].ProjectID < projects[j].ProjectID
		})
		projectIDs := make([]string, len(projects))
		for i, p := range projects {
			projectIDs[i] = p.ProjectID
		}

		zones := make([]string, 0, len(zoneSet))
		for z := range zoneSet {
			zones = append(zones, z)
		}
		sort.Strings(zones)

		subzonesByZone := make(map[string][]string, len(zones))
		for _, z := range zones {
			szSet := subzonesByZoneSet[z]
			list := make([]string, 0, len(szSet))
			for sz := range szSet {
				list = append(list, sz)
			}
			sort.Strings(list)
			subzonesByZone[z] = list
		}

		pubIdx := discoverBECMasterPublications(ctx, tx, owner.Selection.Project)

		structStages := queryVListsOptions(ctx, tx, "StructuralStage", 2, false)
		if len(structStages) == 0 {
			structStages = cloneCodedOptions(fallbackStructuralStages)
		}
		qualities := queryVListsOptions(ctx, tx, "PlotQualitySite", 0, true)
		if len(qualities) == 0 {
			qualities = cloneCodedOptions(fallbackPlotQualities)
		}

		return &BECMasterFilterOptions{
			ContextID:            contextID,
			Project:              owner.Selection.Project,
			TotalPlots:           len(rawRows),
			Regions:              cloneCodedOptions(canonicalBCForestRegions),
			Projects:             projects,
			ProjectIDs:           projectIDs,
			Publications:         pubIdx.options,
			HasPublicationLinks:  pubIdx.available,
			Zones:                zones,
			SubzonesByZone:       subzonesByZone,
			MinYear:              minYear,
			MaxYear:              maxYear,
			SuccessionalStatuses: cloneCodedOptions(canonicalSuccessionalStatuses),
			StructuralStages:     structStages,
			SitePlotQualities:    cloneCodedOptions(qualities),
			VegPlotQualities:     cloneCodedOptions(qualities),
			SoilPlotQualities:    cloneCodedOptions(qualities),
			LocationAccuracies:   cloneCodedOptions(canonicalLocationAccuracies),
		}, nil
	})
}

func makeNormalizedUpperSet(items []string) map[string]bool {
	if len(items) == 0 {
		return nil
	}
	out := make(map[string]bool, len(items))
	for _, item := range items {
		if t := strings.ToUpper(strings.TrimSpace(item)); t != "" {
			out[t] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func makeNormalizedLowerSet(items []string) map[string]bool {
	if len(items) == 0 {
		return nil
	}
	out := make(map[string]bool, len(items))
	for _, item := range items {
		if t := strings.ToLower(strings.TrimSpace(item)); t != "" {
			out[t] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func resolveBECMasterPlotLatLon(r rawBECMasterPlotRow) (lat, lon float64, ok bool) {
	if r.latitude != nil && r.longitude != nil {
		rawLat, rawLon := *r.latitude, *r.longitude
		if !math.IsNaN(rawLat) && !math.IsInf(rawLat, 0) &&
			!math.IsNaN(rawLon) && !math.IsInf(rawLon, 0) &&
			!(rawLat == 0 && rawLon == 0) {
			normLat, normLon, _, _ := NormalizeBCWesternCoordinates(rawLat, rawLon)
			if normLat >= -90.0 && normLat <= 90.0 && normLon >= -180.0 && normLon <= 180.0 {
				return normLat, normLon, true
			}
		}
	}
	if r.utmZone != nil && strings.TrimSpace(*r.utmZone) != "" && r.utmEasting != nil && r.utmNorthing != nil {
		if z, okZ := ParseUTMZoneNumber(*r.utmZone); okZ {
			if uLat, uLon, err := ProjectNAD83UTMToLatLon(z, *r.utmEasting, *r.utmNorthing); err == nil {
				if !math.IsNaN(uLat) && !math.IsNaN(uLon) && !math.IsInf(uLat, 0) && !math.IsInf(uLon, 0) &&
					uLat >= -90.0 && uLat <= 90.0 && uLon >= -180.0 && uLon <= 180.0 {
					return uLat, uLon, true
				}
			}
		}
	}
	return 0, 0, false
}

const becMasterEdgeEpsilon = 1e-12

type becMasterPolygonShape struct {
	rings [1][][2]float64 // Single exterior ring wrapped for zero-alloc PointInPolygonRingsLonLat evaluation
	bbox  [4]float64      // [minLon, minLat, maxLon, maxLat]
}

func normalizeBECMasterPolygonShapes(single [][2]float64, multi [][][2]float64) ([]becMasterPolygonShape, [4]float64, error) {
	rawRings := make([][][2]float64, 0, len(multi)+1)
	if len(single) > 0 {
		rawRings = append(rawRings, single)
	}
	if len(multi) > 0 {
		rawRings = append(rawRings, multi...)
	}
	if len(rawRings) == 0 {
		return nil, [4]float64{}, errors.New("polygon filter requires at least one ring with at least 3 distinct [lon, lat] vertices")
	}

	unionBBox := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	shapes := make([]becMasterPolygonShape, 0, len(rawRings))
	for idx, ring := range rawRings {
		if len(ring) < 3 {
			return nil, [4]float64{}, fmt.Errorf("polygon ring %d must contain at least 3 distinct [lon, lat] vertices", idx+1)
		}
		shapeBBox := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		pts := make([][2]float64, 0, len(ring))
		for _, pt := range ring {
			lon, lat := pt[0], pt[1]
			if math.IsNaN(lon) || math.IsNaN(lat) || math.IsInf(lon, 0) || math.IsInf(lat, 0) {
				return nil, [4]float64{}, fmt.Errorf("polygon ring %d coordinates must be finite numbers", idx+1)
			}
			if lon < -180.0 || lon > 180.0 || lat < -90.0 || lat > 90.0 {
				return nil, [4]float64{}, fmt.Errorf("polygon ring %d vertex [%.5f, %.5f] is outside EPSG:4326 bounds", idx+1, lon, lat)
			}
			if lon == 0 {
				lon = 0
			}
			if lat == 0 {
				lat = 0
			}
			normPt := [2]float64{lon, lat}
			if lon < shapeBBox[0] {
				shapeBBox[0] = lon
			}
			if lat < shapeBBox[1] {
				shapeBBox[1] = lat
			}
			if lon > shapeBBox[2] {
				shapeBBox[2] = lon
			}
			if lat > shapeBBox[3] {
				shapeBBox[3] = lat
			}
			if len(pts) > 0 && pts[len(pts)-1] == normPt {
				continue
			}
			pts = append(pts, normPt)
		}
		if len(pts) >= 2 && pts[len(pts)-1] == pts[0] {
			pts = pts[:len(pts)-1]
		}
		distinct := make(map[[2]float64]struct{}, len(pts))
		for _, pt := range pts {
			distinct[pt] = struct{}{}
		}
		if len(pts) < 3 || len(distinct) < 3 {
			return nil, [4]float64{}, fmt.Errorf("polygon ring %d must contain at least 3 distinct [lon, lat] vertices", idx+1)
		}
		if shapeBBox[0] < unionBBox[0] {
			unionBBox[0] = shapeBBox[0]
		}
		if shapeBBox[1] < unionBBox[1] {
			unionBBox[1] = shapeBBox[1]
		}
		if shapeBBox[2] > unionBBox[2] {
			unionBBox[2] = shapeBBox[2]
		}
		if shapeBBox[3] > unionBBox[3] {
			unionBBox[3] = shapeBBox[3]
		}
		shapes = append(shapes, becMasterPolygonShape{
			rings: [1][][2]float64{pts},
			bbox:  shapeBBox,
		})
	}
	return shapes, unionBBox, nil
}

func pointOnSegmentLonLat(px, py, x1, y1, x2, y2 float64) bool {
	minX, maxX := x1, x2
	if minX > maxX {
		minX, maxX = maxX, minX
	}
	if px < minX-becMasterEdgeEpsilon || px > maxX+becMasterEdgeEpsilon {
		return false
	}
	minY, maxY := y1, y2
	if minY > maxY {
		minY, maxY = maxY, minY
	}
	if py < minY-becMasterEdgeEpsilon || py > maxY+becMasterEdgeEpsilon {
		return false
	}
	dx := x2 - x1
	dy := y2 - y1
	segLenSq := dx*dx + dy*dy
	if segLenSq == 0 {
		return math.Hypot(px-x1, py-y1) <= becMasterEdgeEpsilon
	}
	cross := math.Abs((px-x1)*dy - (py-y1)*dx)
	return cross*cross <= becMasterEdgeEpsilon*becMasterEdgeEpsilon*segLenSq
}

func pointInBECMasterPolygonShape(lon, lat float64, shape *becMasterPolygonShape) bool {
	if lon < shape.bbox[0]-becMasterEdgeEpsilon || lon > shape.bbox[2]+becMasterEdgeEpsilon ||
		lat < shape.bbox[1]-becMasterEdgeEpsilon || lat > shape.bbox[3]+becMasterEdgeEpsilon {
		return false
	}
	if PointInPolygonRingsLonLat(lon, lat, shape.rings[:]) {
		return true
	}
	ring := shape.rings[0]
	n := len(ring)
	j := n - 1
	for i := 0; i < n; i++ {
		if pointOnSegmentLonLat(lon, lat, ring[j][0], ring[j][1], ring[i][0], ring[i][1]) {
			return true
		}
		j = i
	}
	return false
}

// pointInAnyBECMasterPolygonShape evaluates exact OR UNION containment across separate drawn shapes.
func pointInAnyBECMasterPolygonShape(lon, lat float64, shapes []becMasterPolygonShape, unionBBox [4]float64) bool {
	if lon < unionBBox[0]-becMasterEdgeEpsilon || lon > unionBBox[2]+becMasterEdgeEpsilon ||
		lat < unionBBox[1]-becMasterEdgeEpsilon || lat > unionBBox[3]+becMasterEdgeEpsilon {
		return false
	}
	for i := range shapes {
		if pointInBECMasterPolygonShape(lon, lat, &shapes[i]) {
			return true
		}
	}
	return false
}

// FilterBECMasterPlots executes MoF-Skeena-Research/BEC_plots_Shiny-parity filtering over the active context.
func FilterBECMasterPlots(ctx context.Context, contexts *vprocore.ContextService, contextID string, req BECMasterFilterRequest) (*BECMasterFilterResult, error) {
	if ctx == nil {
		return nil, errors.New("BECMaster filter requires a request context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if contexts == nil {
		return nil, errors.New("spatial context service is unavailable")
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "all"
	}
	switch mode {
	case "all", "region", "project", "bbox", "polygon":
	default:
		return nil, fmt.Errorf("unsupported BECMaster filter mode %q (supported: all, region, project, bbox, polygon)", req.Mode)
	}

	hasPolygonInput := len(req.Polygon) > 0 || len(req.Polygons) > 0
	usePolygonFilter := mode == "polygon" || (mode == "bbox" && hasPolygonInput)

	var bboxMinLat, bboxMaxLat, bboxMinLon, bboxMaxLon float64
	var polygonShapes []becMasterPolygonShape
	var polygonUnionBBox [4]float64
	if usePolygonFilter {
		var polyErr error
		polygonShapes, polygonUnionBBox, polyErr = normalizeBECMasterPolygonShapes(req.Polygon, req.Polygons)
		if polyErr != nil {
			return nil, polyErr
		}
	} else if mode == "bbox" {
		if req.NWLat == nil || req.NWLon == nil || req.SELat == nil || req.SELon == nil {
			return nil, errors.New("bbox filter mode requires nwLat, nwLon, seLat, and seLon")
		}
		nwLat, nwLon, seLat, seLon := *req.NWLat, *req.NWLon, *req.SELat, *req.SELon
		for _, v := range []float64{nwLat, nwLon, seLat, seLon} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, errors.New("bbox coordinates must be finite numbers")
			}
		}
		if nwLat < -90.0 || nwLat > 90.0 || seLat < -90.0 || seLat > 90.0 {
			return nil, errors.New("bbox latitudes must be within [-90, 90]")
		}
		if nwLon < -180.0 || nwLon > 180.0 || seLon < -180.0 || seLon > 180.0 {
			return nil, errors.New("bbox longitudes must be within [-180, 180]")
		}
		nwLon = normalizeBECMasterBBoxLongitude(nwLon)
		seLon = normalizeBECMasterBBoxLongitude(seLon)
		bboxMinLat = math.Min(nwLat, seLat)
		bboxMaxLat = math.Max(nwLat, seLat)
		bboxMinLon = math.Min(nwLon, seLon)
		bboxMaxLon = math.Max(nwLon, seLon)
	}

	if req.MinYear != nil && req.MaxYear != nil && *req.MinYear > *req.MaxYear {
		return nil, fmt.Errorf("minYear (%d) cannot exceed maxYear (%d)", *req.MinYear, *req.MaxYear)
	}
	if _, err := matchLocationAccuracy(nil, req.LocationAccuracy); err != nil {
		return nil, err
	}

	regionSet := makeNormalizedUpperSet(req.Regions)
	projectSet := makeNormalizedUpperSet(req.ProjectIDs)
	pubIDSet := makeNormalizedUpperSet(req.PublicationIDs)
	zoneSet := makeNormalizedUpperSet(req.Zones)
	subzoneSet := makeNormalizedUpperSet(req.Subzones)
	succSet := makeNormalizedUpperSet(req.SuccessionalStatuses)
	stageSet := makeNormalizedLowerSet(req.StructuralStages)
	siteQualSet := makeNormalizedLowerSet(req.SitePlotQualities)
	vegQualSet := makeNormalizedLowerSet(req.VegPlotQualities)
	soilQualSet := makeNormalizedLowerSet(req.SoilPlotQualities)

	return vprocore.WithContextPlotRequest(ctx, contexts, contextID, func(plots *vprocore.PlotService) (*BECMasterFilterResult, error) {
		owner := plots.Projects.Sqlite
		unlock, err := owner.AcquireMutex(ctx)
		if err != nil {
			return nil, err
		}
		defer unlock()

		tx, err := owner.BeginReadSnapshot(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()

		needAdmin := req.InPublicationsOnly || len(siteQualSet) > 0 || len(vegQualSet) > 0 || len(soilQualSet) > 0
		rawRows, err := queryScopedBECMasterPlotRowsWithOptions(ctx, tx, owner, needAdmin)
		if err != nil {
			return nil, err
		}

		var pubIdx becMasterPublicationIndex
		if req.InPublicationsOnly || (mode == "project" && len(pubIDSet) > 0) {
			pubIdx = discoverBECMasterPublications(ctx, tx, owner.Selection.Project)
		}

		capHint := 0
		if mode == "all" && len(zoneSet) == 0 && len(subzoneSet) == 0 && !needAdmin {
			capHint = len(rawRows)
		}
		res := &BECMasterFilterResult{
			ContextID:   contextID,
			Project:     owner.Selection.Project,
			TotalPlots:  len(rawRows),
			PlotNumbers: make([]string, 0, capHint),
			Points:      make([]BECMasterMapPoint, 0, capHint),
		}

		for i, r := range rawRows {
			if i&511 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}

			region := extractBECMasterRegionPrefix(r.fsRegionDistrict)
			projTrim := strings.TrimSpace(r.projectID)
			projUpper := strings.ToUpper(projTrim)
			zoneTrim := strings.TrimSpace(r.zone)
			zoneUpper := strings.ToUpper(zoneTrim)
			subZoneTrim := strings.TrimSpace(r.subZone)
			subzoneKey := extractBECMasterSubzoneKey(zoneTrim, subZoneTrim)

			var lat, lon float64
			var hasCoord bool
			coordResolved := false
			ensureCoord := func() (float64, float64, bool) {
				if !coordResolved {
					lat, lon, hasCoord = resolveBECMasterPlotLatLon(r)
					coordResolved = true
				}
				return lat, lon, hasCoord
			}

			// 1. Primary filter mode
			switch mode {
			case "region":
				if len(regionSet) > 0 && !regionSet[region] {
					continue
				}
			case "project":
				if len(projectSet) > 0 || len(pubIDSet) > 0 {
					matchedPrimary := false
					if len(projectSet) > 0 && projectSet[projUpper] {
						matchedPrimary = true
					}
					if !matchedPrimary && len(pubIDSet) > 0 && pubIdx.available {
						for pid := range pubIDSet {
							if pubIdx.pubToPlots[pid][r.plotNumber] || (projUpper != "" && pubIdx.pubToProjects[pid][projUpper]) {
								matchedPrimary = true
								break
							}
						}
					}
					if !matchedPrimary {
						continue
					}
				}
			case "bbox", "polygon":
				pLat, pLon, ok := ensureCoord()
				if !ok {
					continue
				}
				if usePolygonFilter {
					if !pointInAnyBECMasterPolygonShape(pLon, pLat, polygonShapes, polygonUnionBBox) {
						continue
					}
				} else if pLat < bboxMinLat || pLat > bboxMaxLat || pLon < bboxMinLon || pLon > bboxMaxLon {
					continue
				}
			}

			// 2. Composable AND attribute & quality filters
			if len(zoneSet) > 0 && !zoneSet[zoneUpper] {
				continue
			}
			if len(subzoneSet) > 0 && !subzoneSet[subzoneKey] {
				continue
			}
			if req.MinYear != nil || req.MaxYear != nil {
				year, ok := parseBECMasterPlotYear(r.dateStr)
				if !ok {
					continue
				}
				if req.MinYear != nil && year < *req.MinYear {
					continue
				}
				if req.MaxYear != nil && year > *req.MaxYear {
					continue
				}
			}
			if len(succSet) > 0 {
				if !succSet[strings.ToUpper(strings.TrimSpace(r.successionalStatus))] {
					continue
				}
			}
			if len(stageSet) > 0 {
				if !stageSet[extractBECMasterStructuralStageCode(r.structuralStage)] {
					continue
				}
			}
			if req.InPublicationsOnly {
				if pubIdx.available {
					if !pubIdx.allPubPlots[r.plotNumber] && (projUpper == "" || !pubIdx.allPubProj[projUpper]) {
						continue
					}
				} else if strings.TrimSpace(r.becSiteUnit) == "" {
					continue
				}
			}
			if len(siteQualSet) > 0 && !siteQualSet[strings.ToLower(strings.TrimSpace(r.sitePlotQuality))] {
				continue
			}
			if len(vegQualSet) > 0 && !vegQualSet[strings.ToLower(strings.TrimSpace(r.vegPlotQuality))] {
				continue
			}
			if len(soilQualSet) > 0 && !soilQualSet[strings.ToLower(strings.TrimSpace(r.soilPlotQuality))] {
				continue
			}
			if req.LocationAccuracy != "" {
				matchedAcc, err := matchLocationAccuracy(r.locationAccuracy, req.LocationAccuracy)
				if err != nil {
					return nil, err
				}
				if !matchedAcc {
					continue
				}
			}

			res.PlotNumbers = append(res.PlotNumbers, r.plotNumber)
			if pLat, pLon, ok := ensureCoord(); ok {
				res.Points = append(res.Points, BECMasterMapPoint{
					PlotNumber: r.plotNumber,
					Lat:        pLat,
					Lon:        pLon,
					Zone:       zoneTrim,
					SubZone:    subZoneTrim,
					SiteSeries: strings.TrimSpace(r.siteSeries),
					ProjectID:  projTrim,
					Region:     region,
				})
			}
		}

		res.MatchedCount = len(res.PlotNumbers)
		return res, nil
	})
}
