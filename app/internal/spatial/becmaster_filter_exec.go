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

		rawRows, err := queryScopedBECMasterPlotRows(ctx, tx, owner)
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
	geod := EvaluatePlotGeodesy(PlotGeodesyInput{
		Latitude:         r.latitude,
		Longitude:        r.longitude,
		UTMZone:          r.utmZone,
		UTMEasting:       r.utmEasting,
		UTMNorthing:      r.utmNorthing,
		LocationAccuracy: r.locationAccuracy,
	})
	if geod.NormalizedLat != nil && geod.NormalizedLon != nil {
		lat, lon = *geod.NormalizedLat, *geod.NormalizedLon
		ok = true
	} else if geod.UTMDerivedLat != nil && geod.UTMDerivedLon != nil {
		lat, lon = *geod.UTMDerivedLat, *geod.UTMDerivedLon
		ok = true
	}
	if !ok || math.IsNaN(lat) || math.IsNaN(lon) || math.IsInf(lat, 0) || math.IsInf(lon, 0) {
		return 0, 0, false
	}
	if lat < -90.0 || lat > 90.0 || lon < -180.0 || lon > 180.0 {
		return 0, 0, false
	}
	return lat, lon, true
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
	case "all", "region", "project", "bbox":
	default:
		return nil, fmt.Errorf("unsupported BECMaster filter mode %q (supported: all, region, project, bbox)", req.Mode)
	}

	var bboxMinLat, bboxMaxLat, bboxMinLon, bboxMaxLon float64
	if mode == "bbox" {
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

		rawRows, err := queryScopedBECMasterPlotRows(ctx, tx, owner)
		if err != nil {
			return nil, err
		}

		var pubIdx becMasterPublicationIndex
		if req.InPublicationsOnly || (mode == "project" && len(pubIDSet) > 0) {
			pubIdx = discoverBECMasterPublications(ctx, tx, owner.Selection.Project)
		}

		res := &BECMasterFilterResult{
			ContextID:   contextID,
			Project:     owner.Selection.Project,
			TotalPlots:  len(rawRows),
			PlotNumbers: []string{},
			Points:      []BECMasterMapPoint{},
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
			case "bbox":
				pLat, pLon, ok := ensureCoord()
				if !ok || pLat < bboxMinLat || pLat > bboxMaxLat || pLon < bboxMinLon || pLon > bboxMaxLon {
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
