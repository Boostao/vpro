package spatial

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

// BECMasterCodedOption represents a code + human-readable label pair for BECMaster filter dropdowns.
type BECMasterCodedOption struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// BECMasterProjectOption summarizes a distinct ProjectID discovered in Metadata/Env tables.
type BECMasterProjectOption struct {
	ProjectID string `json:"projectId"`
	Title     string `json:"title,omitempty"`
	PlotCount int    `json:"plotCount,omitempty"`
}

// BECMasterPublicationOption represents an optional BEC publication reference when linked in the database.
type BECMasterPublicationOption struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// BECMasterFilterOptions provides all BEC_plots_Shiny-parity filter choices for the active project context.
type BECMasterFilterOptions struct {
	ContextID            string                       `json:"contextId"`
	Project              string                       `json:"project"`
	TotalPlots           int                          `json:"totalPlots"`
	Regions              []BECMasterCodedOption       `json:"regions"`
	Projects             []BECMasterProjectOption     `json:"projects"`
	ProjectIDs           []string                     `json:"projectIds"`
	Publications         []BECMasterPublicationOption `json:"publications"`
	HasPublicationLinks  bool                         `json:"hasPublicationLinks"`
	Zones                []string                     `json:"zones"`
	SubzonesByZone       map[string][]string          `json:"subzonesByZone"`
	MinYear              int                          `json:"minYear"`
	MaxYear              int                          `json:"maxYear"`
	SuccessionalStatuses []BECMasterCodedOption       `json:"successionalStatuses"`
	StructuralStages     []BECMasterCodedOption       `json:"structuralStages"`
	SitePlotQualities    []BECMasterCodedOption       `json:"sitePlotQualities"`
	VegPlotQualities     []BECMasterCodedOption       `json:"vegPlotQualities"`
	SoilPlotQualities    []BECMasterCodedOption       `json:"soilPlotQualities"`
	LocationAccuracies   []BECMasterCodedOption       `json:"locationAccuracies"`
}

// BECMasterFilterRequest mirrors MoF-Skeena-Research/BEC_plots_Shiny primary + attribute + quality filters.
type BECMasterFilterRequest struct {
	Mode                 string         `json:"mode"` // "all" | "region" | "project" | "bbox" | "polygon"
	Regions              []string       `json:"regions,omitempty"`
	ProjectIDs           []string       `json:"projectIds,omitempty"`
	PublicationIDs       []string       `json:"publicationIds,omitempty"`
	NWLat                *float64       `json:"nwLat,omitempty"`
	NWLon                *float64       `json:"nwLon,omitempty"`
	SELat                *float64       `json:"seLat,omitempty"`
	SELon                *float64       `json:"seLon,omitempty"`
	Polygon              [][2]float64   `json:"polygon,omitempty"`  // Single exterior ring [lon, lat]
	Polygons             [][][2]float64 `json:"polygons,omitempty"` // Multiple drawn shapes [lon, lat] rings (OR union)
	Zones                []string       `json:"zones,omitempty"`
	Subzones             []string       `json:"subzones,omitempty"`
	MinYear              *int           `json:"minYear,omitempty"`
	MaxYear              *int           `json:"maxYear,omitempty"`
	SuccessionalStatuses []string       `json:"successionalStatuses,omitempty"`
	StructuralStages     []string       `json:"structuralStages,omitempty"`
	InPublicationsOnly   bool           `json:"inPublicationsOnly,omitempty"`
	SitePlotQualities    []string       `json:"sitePlotQualities,omitempty"`
	VegPlotQualities     []string       `json:"vegPlotQualities,omitempty"`
	SoilPlotQualities    []string       `json:"soilPlotQualities,omitempty"`
	LocationAccuracy     string         `json:"locationAccuracy,omitempty"`
}

func (r *BECMasterFilterRequest) UnmarshalJSON(data []byte) error {
	type plain BECMasterFilterRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// BECMasterMapPoint is the compact coordinate/attribute payload returned for filtered BECMaster map rendering.
type BECMasterMapPoint struct {
	PlotNumber string  `json:"plotNumber"`
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	Zone       string  `json:"zone"`
	SubZone    string  `json:"subZone"`
	SiteSeries string  `json:"siteSeries"`
	ProjectID  string  `json:"projectId"`
	Region     string  `json:"region"`
}

// BECMasterFilterResult returns matched plot numbers and compact plottable map points.
type BECMasterFilterResult struct {
	ContextID    string              `json:"contextId"`
	Project      string              `json:"project"`
	TotalPlots   int                 `json:"totalPlots"`
	MatchedCount int                 `json:"matchedCount"`
	PlotNumbers  []string            `json:"plotNumbers"`
	Points       []BECMasterMapPoint `json:"points"`
}

var canonicalBCForestRegions = []BECMasterCodedOption{
	{Code: "RCB", Label: "Cariboo-Chilcotin"},
	{Code: "RKB", Label: "Kootenay-Boundary"},
	{Code: "RNO", Label: "Northeast"},
	{Code: "ROM", Label: "Omineca"},
	{Code: "RSC", Label: "South Coast"},
	{Code: "RSK", Label: "Skeena"},
	{Code: "RTO", Label: "Thompson-Okanagan"},
	{Code: "RWC", Label: "West Coast"},
}

var canonicalSuccessionalStatuses = []BECMasterCodedOption{
	{Code: "OC", Label: "Old Climax"},
	{Code: "MC", Label: "Maturing Climax"},
	{Code: "DC", Label: "Disclimax"},
	{Code: "YC", Label: "Young Climax"},
	{Code: "OS", Label: "Overmature Seral"},
	{Code: "MS", Label: "Maturing Seral"},
	{Code: "YS", Label: "Young Seral"},
	{Code: "PS", Label: "Pioneer Seral"},
}

var canonicalLocationAccuracies = []BECMasterCodedOption{
	{Code: "<=1", Label: "<1m"},
	{Code: "<=5", Label: "<5m"},
	{Code: "<=10", Label: "<10m"},
	{Code: "<=30", Label: "<30m"},
	{Code: "<=100", Label: "<100m"},
	{Code: "<=1000", Label: "<1000m"},
	{Code: ">1000", Label: ">1000m"},
}

var fallbackStructuralStages = []BECMasterCodedOption{
	{Code: "1", Label: "Non-vegetated/Sparse"},
	{Code: "1a", Label: "Sparse"},
	{Code: "1b", Label: "Bryoid"},
	{Code: "1c", Label: "Lichen"},
	{Code: "2", Label: "Herb"},
	{Code: "2a", Label: "Forb-dominated"},
	{Code: "2b", Label: "Graminoid-dominated"},
	{Code: "2c", Label: "Aquatic"},
	{Code: "2d", Label: "Dwarf shrub-dominated"},
	{Code: "3", Label: "Shrub/Stunted trees"},
	{Code: "3a", Label: "Low Shrub"},
	{Code: "3b", Label: "Tall Shrub"},
	{Code: "3c", Label: "Short stunted trees"},
	{Code: "3d", Label: "Tall stunted trees"},
	{Code: "4", Label: "Pole/Sapling"},
	{Code: "5", Label: "Young Forest"},
	{Code: "6", Label: "Mature Forest"},
	{Code: "7", Label: "Old Forest"},
	{Code: "7a", Label: "Old Forest"},
	{Code: "7b", Label: "Very Old Forest"},
}

var fallbackPlotQualities = []BECMasterCodedOption{
	{Code: "Excellent", Label: "Excellent - FS882 Full detail"},
	{Code: "Good", Label: "Good - FS882 Partial or Lower quality"},
	{Code: "Fair", Label: "Fair - Ground Call / SIVI"},
	{Code: "Poor", Label: "Poor - Visuals, Notes, Low quality"},
}

func cloneCodedOptions(src []BECMasterCodedOption) []BECMasterCodedOption {
	out := make([]BECMasterCodedOption, len(src))
	copy(out, src)
	return out
}

// extractBECMasterRegionPrefix computes UPPER(SUBSTR(TRIM(FSRegionDistrict), 1, 3)).
func extractBECMasterRegionPrefix(fsRegionDistrict string) string {
	trimmed := strings.TrimSpace(fsRegionDistrict)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) > 3 {
		runes = runes[:3]
	}
	return strings.ToUpper(string(runes))
}

// extractBECMasterSubzoneKey computes UPPER(TRIM(Zone) || TRIM(SubZone)).
func extractBECMasterSubzoneKey(zone, subZone string) string {
	z := strings.TrimSpace(zone)
	sz := strings.TrimSpace(subZone)
	if z == "" && sz == "" {
		return ""
	}
	return strings.ToUpper(z + sz)
}

// extractBECMasterStructuralStageCode computes LOWER(SUBSTR(TRIM(StructuralStage), 1, 2)).
func extractBECMasterStructuralStageCode(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) > 2 {
		runes = runes[:2]
	}
	return strings.ToLower(string(runes))
}

// parseBECMasterPlotYear extracts a 4-digit field survey year from USysEnv.Date,
// ignoring Access OLE zero sentinel dates (1899-12-30) and implausible years outside [1901, 2100].
func parseBECMasterPlotYear(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	// Fast path: ISO YYYY-... or YYYY/... or bare YYYY
	if len(s) >= 4 && isAllDigits(s[:4]) {
		if y, err := strconv.Atoi(s[:4]); err == nil && y >= 1901 && y <= 2100 {
			return y, true
		}
	}
	// Fallback: scan slash/dash/space separated tokens for a 4-digit year (e.g. MM/DD/YYYY)
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == '-' || r == '/' || r == ' ' || r == 'T' || r == '.' || r == ','
	})
	for _, tok := range fields {
		if len(tok) == 4 && isAllDigits(tok) {
			if y, err := strconv.Atoi(tok); err == nil && y >= 1901 && y <= 2100 {
				return y, true
			}
		}
	}
	return 0, false
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// normalizeBECMasterBBoxLongitude normalizes BC/Western North America longitudes so both
// signed (-125.4) and legacy positive West (125.4) values map cleanly to signed Western degrees.
func normalizeBECMasterBBoxLongitude(lon float64) float64 {
	if lon > 100.0 && lon <= 180.0 {
		return -lon
	}
	return lon
}

func matchLocationAccuracy(acc *int, rule string) (bool, error) {
	switch strings.TrimSpace(rule) {
	case "":
		return true, nil
	case "<=1":
		return acc != nil && *acc <= 1, nil
	case "<=5":
		return acc != nil && *acc <= 5, nil
	case "<=10":
		return acc != nil && *acc <= 10, nil
	case "<=30":
		return acc != nil && *acc <= 30, nil
	case "<=100":
		return acc != nil && *acc <= 100, nil
	case "<=1000":
		return acc != nil && *acc <= 1000, nil
	case ">1000":
		return acc != nil && *acc > 1000, nil
	default:
		return false, fmt.Errorf("unsupported locationAccuracy %q (supported: <=1, <=5, <=10, <=30, <=100, <=1000, >1000)", rule)
	}
}

type rawBECMasterPlotRow struct {
	plotNumber         string
	projectID          string
	fsRegionDistrict   string
	dateStr            string
	zone               string
	subZone            string
	siteSeries         string
	successionalStatus string
	structuralStage    string
	latitude           *float64
	longitude          *float64
	utmZone            *string
	utmEasting         *float64
	utmNorthing        *float64
	locationAccuracy   *int
	sitePlotQuality    string
	vegPlotQuality     string
	soilPlotQuality    string
	becSiteUnit        string
}
