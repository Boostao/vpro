package interchange

import (
	"bytes"
	"context"
	"encoding/xml"
	"math"
	"testing"
)

func FuzzTurboVegXMLAndParsers(f *testing.F) {
	f.Add(
		[]byte(`<?xml version="1.0" encoding="UTF-8"?>
<Plot_package UserName="VPro" TurbovegVersion="3.0">
  <Plots>
    <Plot database="Demo" releve_nr="1">
      <header_data>
        <standard_record releve_nr="1" coverscale="00" date="20240715" surf_area="400" altitude="320" exposition="NW" inclinatio="15.5" latitude="49.25" longitude="-123.1"/>
        <udf_record name="vpro_plot_number" value="00337"/>
        <udf_record name="zone" value="CWH"/>
      </header_data>
      <species_data>
        <species>
          <standard_record nr="1" cover="25.5" layer="1"/>
          <udf_record name="vpro_code" value="PSEUMEN"/>
          <udf_record name="height" value="32.4"/>
        </species>
      </species_data>
    </Plot>
  </Plots>
  <Lookup_tables>
    <Coverscale_list>
      <coverscale_record><code>01</code><data_record code="2a" percentage="8.75"/></coverscale_record>
    </Coverscale_list>
    <Species_list>
      <species_record nr="1" code="PSEUMEN" name="Pseudotsuga menziesii" synonym="no"/>
    </Species_list>
    <Author_list><author_record code="A1" description="Field Crew"/></Author_list>
    <Project_list><project_record code="P1" description="BEC Project"/></Project_list>
    <Exposition_list><exposition_record code="N" description="0"/></Exposition_list>
  </Lookup_tables>
</Plot_package>`),
		"SRID=4326;POINT(-123.3656 48.4284)",
		"20240715",
		"2a",
		"01",
	)
	f.Add([]byte(`<Plot_package/>`), "POINT EMPTY", "2024/07/15", "NaN", "00")
	f.Add([]byte(`<Plot_package><Plots><Plot releve_nr="1"><header_data><standard_record latitude="Inf" longitude="-Inf" surf_area="NaN" inclinatio="Inf"/></header_data></Plot></Plots></Plot_package>`), "POINT(Inf NaN)", "20240000", "+Inf", "00")
	f.Add([]byte(`not xml`), "POINT(1 2 3)", "null", "r", "02")

	f.Fuzz(func(t *testing.T, xmlData []byte, wkt, dateRaw, coverRaw, scaleRaw string) {
		if len(xmlData) <= 256*1024 {
			dec := xml.NewDecoder(bytes.NewReader(xmlData))
			dec.CharsetReader = turboVegXMLCharsetReader
			if pkg, err := streamXMLPlotPackage(context.Background(), dec); err == nil && pkg != nil {
				for _, rp := range pkg.rawPlots {
					assertFiniteFloatPtr(t, "Latitude", rp.header.Latitude)
					assertFiniteFloatPtr(t, "Longitude", rp.header.Longitude)
					assertFiniteFloatPtr(t, "PlotSize", rp.header.PlotSize)
					assertFiniteFloatPtr(t, "Slope", rp.header.Slope)
					for _, obs := range rp.observations {
						assertFiniteFloatPtr(t, "Height", obs.height)
					}
				}
				for _, scaleMap := range pkg.coverscales {
					for code, pct := range scaleMap {
						if math.IsNaN(pct) || math.IsInf(pct, 0) {
							t.Fatalf("streamXMLPlotPackage produced non-finite coverscale %q = %v", code, pct)
						}
					}
				}
			}
		}

		if lon, lat, ok := parseWKTPointLonLat(wkt); ok {
			if math.IsNaN(lon) || math.IsInf(lon, 0) || math.IsNaN(lat) || math.IsInf(lat, 0) {
				t.Fatalf("parseWKTPointLonLat(%q) returned non-finite (%v, %v)", wkt, lon, lat)
			}
		}

		_ = normalizeTVDateString(dateRaw)

		scaleMap := map[string]float64{"2a": 8.75, "+": 0.5, "badnan": math.NaN(), "badinf": math.Inf(1)}
		if cov, ok := lookupXMLObservationCover(coverRaw, scaleRaw, scaleMap); ok {
			if math.IsNaN(cov) || math.IsInf(cov, 0) {
				t.Fatalf("lookupXMLObservationCover(%q, %q) returned non-finite %v", coverRaw, scaleRaw, cov)
			}
		}
	})
}

func assertFiniteFloatPtr(t *testing.T, label string, ptr *float64) {
	t.Helper()
	if ptr != nil && (math.IsNaN(*ptr) || math.IsInf(*ptr, 0)) {
		t.Fatalf("%s returned non-finite float %v", label, *ptr)
	}
}
