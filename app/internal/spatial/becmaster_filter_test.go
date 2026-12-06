package spatial

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestBECMasterFilterOptionsParity(t *testing.T) {
	contexts, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	opts, err := GetBECMasterFilterOptions(ctx, contexts, state.ContextID)
	if err != nil {
		t.Fatalf("GetBECMasterFilterOptions: %v", err)
	}
	if opts.ContextID != state.ContextID || opts.Project != state.ActiveProject || opts.TotalPlots <= 0 {
		t.Fatalf("unexpected header metadata: %+v", opts)
	}

	// 1. Exact 8 BC Forest Regions
	wantRegions := []string{"RCB", "RKB", "RNO", "ROM", "RSC", "RSK", "RTO", "RWC"}
	gotRegions := make([]string, len(opts.Regions))
	for i, r := range opts.Regions {
		gotRegions[i] = r.Code
		if r.Label == "" {
			t.Fatalf("region %q missing label", r.Code)
		}
	}
	if !slices.Equal(gotRegions, wantRegions) {
		t.Fatalf("regions = %v, want %v", gotRegions, wantRegions)
	}

	// 2. Distinct ProjectIDs from Metadata/Env, Publications gracefully empty
	if len(opts.ProjectIDs) == 0 || len(opts.Projects) != len(opts.ProjectIDs) {
		t.Fatalf("expected non-empty distinct ProjectIDs, got ids=%v projects=%v", opts.ProjectIDs, opts.Projects)
	}
	if opts.HasPublicationLinks || opts.Publications == nil || len(opts.Publications) != 0 {
		t.Fatalf("expected graceful empty publications when no link table exists: has=%v pubs=%v", opts.HasPublicationLinks, opts.Publications)
	}

	// 3. Zones & SubzonesByZone (UPPER(Zone || SubZone))
	if len(opts.Zones) == 0 {
		t.Fatal("expected non-empty Zones")
	}
	for _, z := range opts.Zones {
		if _, ok := opts.SubzonesByZone[z]; !ok {
			t.Fatalf("zone %q missing key in SubzonesByZone", z)
		}
	}

	// 4. MinYear / MaxYear must ignore OLE sentinel 1899-12-30
	if opts.MinYear <= 1900 || opts.MaxYear < opts.MinYear {
		t.Fatalf("invalid MinYear..MaxYear (%d..%d); must exclude 1899 sentinel", opts.MinYear, opts.MaxYear)
	}

	// 5. Exact 8 SuccessionalStatuses
	wantSucc := []string{"OC", "MC", "DC", "YC", "OS", "MS", "YS", "PS"}
	gotSucc := make([]string, len(opts.SuccessionalStatuses))
	for i, s := range opts.SuccessionalStatuses {
		gotSucc[i] = s.Code
	}
	if !slices.Equal(gotSucc, wantSucc) {
		t.Fatalf("successionalStatuses = %v, want %v", gotSucc, wantSucc)
	}

	// 6. StructuralStages from VLists.USysTableOfLists (<=2 char items)
	if len(opts.StructuralStages) < 15 {
		t.Fatalf("expected >=15 structural stages from VLists, got %d: %+v", len(opts.StructuralStages), opts.StructuralStages)
	}
	for _, st := range opts.StructuralStages {
		if len([]rune(st.Code)) > 2 || st.Code == "" {
			t.Fatalf("unexpected structural stage code %q", st.Code)
		}
	}

	// 7. Site/Veg/Soil PlotQualities from VLists PlotQualitySite excluding 'NA'
	wantQuals := []string{"Excellent", "Good", "Fair", "Poor"}
	for label, list := range map[string][]BECMasterCodedOption{
		"site": opts.SitePlotQualities,
		"veg":  opts.VegPlotQualities,
		"soil": opts.SoilPlotQualities,
	} {
		got := make([]string, len(list))
		for i, q := range list {
			got[i] = q.Code
			if q.Code == "NA" {
				t.Fatalf("%s qualities must exclude NA", label)
			}
		}
		if !slices.Equal(got, wantQuals) {
			t.Fatalf("%s qualities = %v, want %v", label, got, wantQuals)
		}
	}

	// 8. Exact 7 LocationAccuracies
	wantAcc := []string{"<=1", "<=5", "<=10", "<=30", "<=100", "<=1000", ">1000"}
	gotAcc := make([]string, len(opts.LocationAccuracies))
	for i, a := range opts.LocationAccuracies {
		gotAcc[i] = a.Code
	}
	if !slices.Equal(gotAcc, wantAcc) {
		t.Fatalf("locationAccuracies = %v, want %v", gotAcc, wantAcc)
	}
}

func TestBECMasterFilterModesAndComposableAttributes(t *testing.T) {
	contexts, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	// Seed deterministic plots covering signed & unsigned BC western longitudes, regions, projects,
	// zones/subzones, years, successional statuses, structural stages, qualities, BECSiteUnit, and accuracies.
	vprotest.MutateContextFixture(t, state.ProjectPath, `
		UPDATE Sample_Env SET
			ProjectID = 'SKEENA2024',
			FSRegionDistrict = 'RSK.DSS',
			Date = '2024-07-15',
			Zone = 'SBS',
			SubZone = 'mc2',
			SiteSeries = '01',
			SuccessionalStatus = 'MC',
			StructuralStage = '6m',
			Latitude = 54.7804,
			Longitude = 127.1743,
			LocationAccuracy = 5
		WHERE PlotNumber = '00337';
		UPDATE Sample_Admin SET
			SitePlotQuality = 'Excellent',
			VegPlotQuality = 'Excellent',
			SoilPlotQuality = 'Good',
			BECSiteUnit = 'SBSmc2/01'
		WHERE Plot = '00337';

		UPDATE Sample_Env SET
			ProjectID = 'OMINECA2018',
			FSRegionDistrict = 'ROM.DPG',
			Date = '2018-08-20',
			Zone = 'SBS',
			SubZone = 'mk1',
			SiteSeries = '05',
			SuccessionalStatus = 'YS',
			StructuralStage = '3b',
			Latitude = 53.9171,
			Longitude = -122.7497,
			LocationAccuracy = 25
		WHERE PlotNumber = '108050';
		UPDATE Sample_Admin SET
			SitePlotQuality = 'Good',
			VegPlotQuality = 'Fair',
			SoilPlotQuality = 'Poor',
			BECSiteUnit = ''
		WHERE Plot = '108050';
	`)

	// 1. Mode: region -> RSK matches 00337 (FSRegionDistrict='RSK.DSS') and not 108050
	regRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:    "region",
		Regions: []string{"rsk"},
	})
	if err != nil {
		t.Fatalf("region filter: %v", err)
	}
	if !slices.Contains(regRes.PlotNumbers, "00337") || slices.Contains(regRes.PlotNumbers, "108050") {
		t.Fatalf("unexpected RSK region filter result: %v", regRes.PlotNumbers)
	}
	if len(regRes.Points) != 1 || regRes.Points[0].PlotNumber != "00337" || regRes.Points[0].Lon > 0 || regRes.Points[0].Region != "RSK" {
		t.Fatalf("expected normalized negative West lon & RSK region on point 00337, got %+v", regRes.Points)
	}

	// 2. Mode: project -> SKEENA2024
	projRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:       "project",
		ProjectIDs: []string{"SKEENA2024"},
	})
	if err != nil {
		t.Fatalf("project filter: %v", err)
	}
	if !slices.Equal(projRes.PlotNumbers, []string{"00337"}) {
		t.Fatalf("project SKEENA2024 = %v, want [00337]", projRes.PlotNumbers)
	}

	// 3. Mode: bbox with BOTH signed negative longitudes AND legacy positive West longitudes
	nwLat, seLat := 55.2, 54.3
	signedNWLon, signedSELon := -128.0, -126.5
	posNWLon, posSELon := 128.0, 126.5

	bboxSigned, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:  "bbox",
		NWLat: &nwLat, NWLon: &signedNWLon,
		SELat: &seLat, SELon: &signedSELon,
	})
	if err != nil {
		t.Fatalf("signed bbox filter: %v", err)
	}
	bboxPos, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:  "bbox",
		NWLat: &nwLat, NWLon: &posNWLon,
		SELat: &seLat, SELon: &posSELon,
	})
	if err != nil {
		t.Fatalf("positive West bbox filter: %v", err)
	}
	if !slices.Contains(bboxSigned.PlotNumbers, "00337") || slices.Contains(bboxSigned.PlotNumbers, "108050") {
		t.Fatalf("signed bbox mismatch: %v", bboxSigned.PlotNumbers)
	}
	if !slices.Equal(bboxSigned.PlotNumbers, bboxPos.PlotNumbers) {
		t.Fatalf("positive West bbox (%v) diverged from signed bbox (%v)", bboxPos.PlotNumbers, bboxSigned.PlotNumbers)
	}

	// 4. Composable AND attribute & quality filters
	minYr, maxYr := 2020, 2025
	andRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:                 "all",
		Zones:                []string{"SBS"},
		Subzones:             []string{"SBSMC2"},
		MinYear:              &minYr,
		MaxYear:              &maxYr,
		SuccessionalStatuses: []string{"MC"},
		StructuralStages:     []string{"6m"}, // LOWER(SUBSTR('6m', 1, 2)) == '6m'
		InPublicationsOnly:   true,           // BECSiteUnit non-empty fallback
		SitePlotQualities:    []string{"Excellent"},
		VegPlotQualities:     []string{"Excellent"},
		SoilPlotQualities:    []string{"Good"},
		LocationAccuracy:     "<=5",
	})
	if err != nil {
		t.Fatalf("composable AND filter: %v", err)
	}
	if !slices.Equal(andRes.PlotNumbers, []string{"00337"}) {
		t.Fatalf("composable AND filter = %v, want [00337]", andRes.PlotNumbers)
	}

	// Check <=30 matches 108050 (acc=25) while <=10 excludes it
	acc30, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:             "project",
		ProjectIDs:       []string{"OMINECA2018"},
		StructuralStages: []string{"3B"},
		LocationAccuracy: "<=30",
	})
	if err != nil || !slices.Equal(acc30.PlotNumbers, []string{"108050"}) {
		t.Fatalf("expected 108050 for acc<=30 & stage 3b, got %v (err=%v)", acc30, err)
	}
	acc10, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:             "project",
		ProjectIDs:       []string{"OMINECA2018"},
		LocationAccuracy: "<=10",
	})
	if err != nil || len(acc10.PlotNumbers) != 0 {
		t.Fatalf("expected 0 plots for acc<=10 on OMINECA2018, got %v (err=%v)", acc10, err)
	}

	// 5. Optional publication link table discovery & filtering
	vprotest.MutateContextFixture(t, state.ProjectPath, `
		CREATE TABLE ProjectPublications (
			PublicationID TEXT,
			Title TEXT,
			ProjectID TEXT
		);
		INSERT INTO ProjectPublications (PublicationID, Title, ProjectID) VALUES
			('LMH77', 'Field Guide to Site Identification — Skeena', 'SKEENA2024');
	`)
	optsWithPub, err := GetBECMasterFilterOptions(ctx, contexts, state.ContextID)
	if err != nil {
		t.Fatalf("GetBECMasterFilterOptions with publications: %v", err)
	}
	if !optsWithPub.HasPublicationLinks || len(optsWithPub.Publications) != 1 || optsWithPub.Publications[0].ID != "LMH77" {
		t.Fatalf("expected publication LMH77, got has=%v pubs=%+v", optsWithPub.HasPublicationLinks, optsWithPub.Publications)
	}
	pubRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:           "project",
		PublicationIDs: []string{"LMH77"},
	})
	if err != nil || !slices.Equal(pubRes.PlotNumbers, []string{"00337"}) {
		t.Fatalf("publication filter = %v (err=%v), want [00337]", pubRes, err)
	}

	// 6. Strict JSON & validation error checks
	var strictReq BECMasterFilterRequest
	if err := json.Unmarshal([]byte(`{"mode":"all","unknownField":1}`), &strictReq); err == nil {
		t.Fatal("expected strict JSON decode error on unknown field")
	}
	if _, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{Mode: "bogus"}); err == nil {
		t.Fatal("expected error for invalid mode")
	}
	if _, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{Mode: "bbox"}); err == nil {
		t.Fatal("expected error for bbox without coordinates")
	}
	if _, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{LocationAccuracy: "<=999"}); err == nil {
		t.Fatal("expected error for invalid locationAccuracy")
	}
	badMin, badMax := 2025, 2020
	if _, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{MinYear: &badMin, MaxYear: &badMax}); err == nil {
		t.Fatal("expected error when minYear > maxYear")
	}
}

func TestBECMasterFilterPolygonAndMultiShapeUnion(t *testing.T) {
	contexts, state := vprotest.ContextServiceFixture(t)
	ctx := context.Background()

	// Seed deterministic coordinates for two plots:
	//   00337  -> lat 54.7804, lon -127.1743 (Skeena; stored as legacy positive West 127.1743)
	//   108050 -> lat 53.9171, lon -122.7497 (Prince George; stored as signed -122.7497)
	vprotest.MutateContextFixture(t, state.ProjectPath, `
		UPDATE Sample_Env SET
			ProjectID = 'SKEENA2024',
			Zone = 'SBS',
			SubZone = 'mc2',
			Latitude = 54.7804,
			Longitude = 127.1743,
			LocationAccuracy = 5
		WHERE PlotNumber = '00337';
		UPDATE Sample_Env SET
			ProjectID = 'OMINECA2018',
			Zone = 'SBS',
			SubZone = 'mk1',
			Latitude = 53.9171,
			Longitude = -122.7497,
			LocationAccuracy = 25
		WHERE PlotNumber = '108050';
	`)

	// 1. Exact non-rectangular triangle whose bounding box covers BOTH 00337 and 108050,
	//    while ONLY 00337 lies inside the triangle (108050 sits below the diagonal hypotenuse).
	//    Triangle vertices: (-128.0, 53.5), (-128.0, 55.5), (-122.0, 55.5) -> line from (-128,53.5) to (-122,55.5)
	//    has lat = 53.5 + (lon + 128)/3. At lon = -127.1743 -> edge lat = 53.775 < 54.7804 (00337 INSIDE).
	//    At lon = -122.7497 -> edge lat = 55.250 > 53.9171 (108050 OUTSIDE despite being inside bbox!).
	triangleClosed := [][2]float64{
		{-128.0, 53.5},
		{-128.0, 55.5},
		{-122.0, 55.5},
		{-128.0, 53.5},
	}
	triRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:    "polygon",
		Polygon: triangleClosed,
	})
	if err != nil {
		t.Fatalf("mode=polygon single triangle failed: %v", err)
	}
	if !slices.Contains(triRes.PlotNumbers, "00337") || slices.Contains(triRes.PlotNumbers, "108050") {
		t.Fatalf("triangle polygon filter mismatch: got %v (want 00337 included, 108050 excluded)", triRes.PlotNumbers)
	}

	// 2. Multi-shape OR UNION across two disjoint polygons (one around 00337, one around 108050).
	shapeSkeena := [][2]float64{
		{-127.5, 54.5},
		{-126.8, 54.5},
		{-126.8, 55.1},
		{-127.5, 55.1},
	}
	shapePG := [][2]float64{
		{-123.1, 53.6},
		{-122.4, 53.6},
		{-122.4, 54.2},
		{-123.1, 54.2},
	}
	unionRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:     "polygon",
		Polygons: [][][2]float64{shapeSkeena, shapePG},
	})
	if err != nil {
		t.Fatalf("mode=polygon disjoint union failed: %v", err)
	}
	if !slices.Contains(unionRes.PlotNumbers, "00337") || !slices.Contains(unionRes.PlotNumbers, "108050") {
		t.Fatalf("disjoint multi-shape union missed plot(s): %v", unionRes.PlotNumbers)
	}

	// 3. CRITICAL: Overlapping shapes MUST use OR UNION (never XOR!).
	//    Both overlapping rings contain 00337; XOR would erroneously exclude 00337.
	overlapA := [][2]float64{
		{-127.6, 54.4},
		{-126.7, 54.4},
		{-126.7, 55.2},
		{-127.6, 55.2},
		{-127.6, 54.4},
	}
	overlapB := [][2]float64{
		{-127.4, 54.6},
		{-126.5, 54.6},
		{-126.5, 55.0},
		{-127.4, 55.0},
		{-127.4, 54.6},
	}
	overlapRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:     "polygon",
		Polygons: [][][2]float64{overlapA, overlapB},
	})
	if err != nil {
		t.Fatalf("mode=polygon overlapping union failed: %v", err)
	}
	if !slices.Contains(overlapRes.PlotNumbers, "00337") {
		t.Fatalf("overlapping shapes excluded 00337 (XOR bug!): got %v", overlapRes.PlotNumbers)
	}

	// 4. Backward-compatible mode="bbox" WITH Polygons/Polygon evaluates exact polygon union
	//    (even without nwLat/nwLon/seLat/seLon, or when synced bbox corners are also present).
	bboxPolyRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:     "bbox",
		Polygons: [][][2]float64{triangleClosed},
	})
	if err != nil {
		t.Fatalf("mode=bbox with Polygons failed: %v", err)
	}
	if !slices.Equal(bboxPolyRes.PlotNumbers, triRes.PlotNumbers) {
		t.Fatalf("mode=bbox with Polygons (%v) diverged from mode=polygon (%v)", bboxPolyRes.PlotNumbers, triRes.PlotNumbers)
	}
	nwLat, nwLon, seLat, seLon := 55.5, -128.0, 53.5, -122.0
	bboxWithCornersAndPoly, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:    "bbox",
		NWLat:   &nwLat,
		NWLon:   &nwLon,
		SELat:   &seLat,
		SELon:   &seLon,
		Polygon: triangleClosed,
	})
	if err != nil {
		t.Fatalf("mode=bbox with corners + Polygon failed: %v", err)
	}
	if !slices.Equal(bboxWithCornersAndPoly.PlotNumbers, triRes.PlotNumbers) {
		t.Fatalf("mode=bbox with synced corners + Polygon (%v) diverged from exact triangle (%v)",
			bboxWithCornersAndPoly.PlotNumbers, triRes.PlotNumbers)
	}

	// 5. Polygon filter composes cleanly with attribute AND filters.
	composedRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:             "polygon",
		Polygons:         [][][2]float64{shapeSkeena, shapePG},
		Subzones:         []string{"SBSMK1"},
		LocationAccuracy: "<=30",
	})
	if err != nil {
		t.Fatalf("composed polygon + attribute filter failed: %v", err)
	}
	if !slices.Equal(composedRes.PlotNumbers, []string{"108050"}) {
		t.Fatalf("composed polygon filter = %v, want [108050]", composedRes.PlotNumbers)
	}

	// 6. Plot resting directly on a polygon edge / vertex is included.
	edgeRing := [][2]float64{
		{-127.1743, 54.7804}, // exact vertex on 00337
		{-126.5, 54.7804},
		{-126.5, 55.2},
	}
	edgeRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, BECMasterFilterRequest{
		Mode:    "polygon",
		Polygon: edgeRing,
	})
	if err != nil {
		t.Fatalf("edge/vertex polygon filter failed: %v", err)
	}
	if !slices.Contains(edgeRes.PlotNumbers, "00337") {
		t.Fatalf("expected plot 00337 on polygon vertex to match, got %v", edgeRes.PlotNumbers)
	}

	// 7. Strict JSON round-trip accepts polygon & polygons fields cleanly.
	rawJSON := `{"mode":"polygon","polygon":[[-127.6,54.5],[-126.7,54.5],[-127.2,55.2]],"polygons":[[[-123.2,53.6],[-122.3,53.6],[-122.75,54.3]]]}`
	var decoded BECMasterFilterRequest
	if err := json.Unmarshal([]byte(rawJSON), &decoded); err != nil {
		t.Fatalf("strict JSON unmarshal for polygon/polygons failed: %v", err)
	}
	if decoded.Mode != "polygon" || len(decoded.Polygon) != 3 || len(decoded.Polygons) != 1 {
		t.Fatalf("unexpected decoded polygon request: %+v", decoded)
	}
	combinedRes, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, decoded)
	if err != nil {
		t.Fatalf("decoded combined polygon+polygons request failed: %v", err)
	}
	if !slices.Contains(combinedRes.PlotNumbers, "00337") || !slices.Contains(combinedRes.PlotNumbers, "108050") {
		t.Fatalf("combined polygon+polygons union missed plot(s): %v", combinedRes.PlotNumbers)
	}

	// 8. Validation errors for malformed rings, non-finite coords, out-of-range EPSG:4326, and <3 distinct vertices.
	badRequests := []struct {
		name string
		req  BECMasterFilterRequest
	}{
		{
			name: "polygon mode without rings",
			req:  BECMasterFilterRequest{Mode: "polygon"},
		},
		{
			name: "empty ring inside polygons",
			req:  BECMasterFilterRequest{Mode: "polygon", Polygons: [][][2]float64{{}}},
		},
		{
			name: "fewer than 3 vertices",
			req:  BECMasterFilterRequest{Mode: "polygon", Polygon: [][2]float64{{-127, 54}, {-126, 54}}},
		},
		{
			name: "4 vertices with only 2 distinct points (consecutive duplicates)",
			req: BECMasterFilterRequest{Mode: "polygon", Polygon: [][2]float64{
				{-127, 54}, {-127, 54}, {-126, 54}, {-127, 54},
			}},
		},
		{
			name: "4 vertices alternating 2 distinct points",
			req: BECMasterFilterRequest{Mode: "polygon", Polygon: [][2]float64{
				{-127, 54}, {-126, 54}, {-127, 54}, {-126, 54},
			}},
		},
		{
			name: "NaN coordinate",
			req: BECMasterFilterRequest{Mode: "polygon", Polygon: [][2]float64{
				{math.NaN(), 54}, {-126, 54}, {-126, 55},
			}},
		},
		{
			name: "+Inf coordinate",
			req: BECMasterFilterRequest{Mode: "polygon", Polygon: [][2]float64{
				{-127, math.Inf(1)}, {-126, 54}, {-126, 55},
			}},
		},
		{
			name: "longitude out of EPSG:4326 bounds",
			req: BECMasterFilterRequest{Mode: "polygon", Polygon: [][2]float64{
				{-181.0, 54}, {-126, 54}, {-126, 55},
			}},
		},
		{
			name: "latitude out of EPSG:4326 bounds",
			req: BECMasterFilterRequest{Mode: "polygon", Polygon: [][2]float64{
				{-127, 91.0}, {-126, 54}, {-126, 55},
			}},
		},
		{
			name: "malformed second ring in multi-shape Polygons",
			req: BECMasterFilterRequest{Mode: "bbox", Polygons: [][][2]float64{
				shapeSkeena,
				{{-123, 53}, {-122, 53}},
			}},
		},
	}
	for _, tc := range badRequests {
		if _, err := FilterBECMasterPlots(ctx, contexts, state.ContextID, tc.req); err == nil {
			t.Fatalf("expected validation error for %s, got nil", tc.name)
		}
	}
}
