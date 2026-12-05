package envreport

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestSummaryLifeformPreviewStrictTransportAndReadOnlyOverride(t *testing.T) {
	t.Parallel()
	service, state := envReportServiceFixture(t, false)
	before := vprotest.DatabaseBytes(t, service.Projects.Sqlite.Attachments)
	config, err := os.ReadFile(service.Projects.Preferences.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []int{1, 2} {
		got, err := PreviewSiteUnitSummaryLifeforms(service, context.Background(), state.ContextID, SiteUnitSummaryRequest{method})
		if err != nil || len(got.Report.Fields) != 49 || got.Report.Method != method ||
			got.Report.QuerySource != "selected-su-filtered-env-admin-quickveg-lifeform" {
			t.Fatal("complete source preview unavailable", got, err)
		}
		input, err := ReadSiteUnitQuickVegetationInput(service, context.Background(), state.ContextID, method, vprocore.PublicationReadSnapshotHooks{})
		if err != nil {
			t.Fatal(err)
		}
		for i, unit := range got.Report.Units {
			if len(unit.Values) != 49 || !reflect.DeepEqual(unit.Plots, input.Environment.Report.Units[i].Plots) ||
				!reflect.DeepEqual(unit.Values[:23], input.Environment.Report.Units[i].Values[:23]) ||
				!reflect.DeepEqual(unit.Values[37:], input.Environment.Report.Units[i].Values[27:]) {
				t.Fatal("unrelated source fields or physical join scope changed", unit)
			}
			for form := range siteUnitLifeformCaptions {
				if unit.Values[23+form] != input.Lifeform[i].Rows[form].Value ||
					got.Report.Fields[23+form].Label != siteUnitLifeformCaptions[form] {
					t.Fatal("source caption/value projection differs", form)
				}
			}
		}
	}
	vprotest.AssertProfileSUFiles(t, service, before)
	after, err := os.ReadFile(service.Projects.Preferences.Path)
	if err != nil || string(after) != string(config) {
		t.Fatal("explicit lifeform preview changed saved report scope", err)
	}
	for _, raw := range []string{`{}`, `{"method":1,"method":2}`, `{"method":null}`, `{"method":1,"mode":2}`} {
		var request SiteUnitSummaryRequest
		if err := json.Unmarshal([]byte(raw), &request); err == nil {
			t.Fatal("malformed source request accepted", raw)
		}
	}
}

func TestSummaryLifeformPreviewRefusalsAndDetachedProjection(t *testing.T) {
	t.Parallel()
	service, state := envReportServiceFixture(t, true)
	input, err := ReadSiteUnitQuickVegetationInput(service, context.Background(), state.ContextID, 1, vprocore.PublicationReadSnapshotHooks{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := siteUnitSummaryLifeformPreview(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	got.Report.Fields[0].Label = "changed"
	got.Report.Units[0].Values[0] = "changed"
	if input.Environment.Report.Fields[0].Label == "changed" || input.Environment.Report.Units[0].Values[0] == "changed" {
		t.Fatal("lifeform projection borrowed unrelated report values")
	}
	input.Lifeform[0].Code = "foreign"
	if value, err := siteUnitSummaryLifeformPreview(context.Background(), input); err == nil || !reflect.DeepEqual(value, SiteUnitSummaryPreview{}) {
		t.Fatal("foreign scalar unit published partial report", value, err)
	}
	for _, method := range []int{0, 3} {
		if value, err := PreviewSiteUnitSummaryLifeforms(service, context.Background(), state.ContextID, SiteUnitSummaryRequest{method}); err == nil || !reflect.DeepEqual(value, SiteUnitSummaryPreview{}) {
			t.Fatal("invalid source method accepted", method, value, err)
		}
	}
	if _, err := PreviewSiteUnitSummaryLifeforms(service, nil, state.ContextID, SiteUnitSummaryRequest{1}); err == nil {
		t.Fatal("missing context accepted")
	}
	next, err := service.SwitchContext(state.ContextID, vprotest.ContextSelection(state))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PreviewSiteUnitSummaryLifeforms(service, context.Background(), state.ContextID, SiteUnitSummaryRequest{1}); err == nil {
		t.Fatal("stale source context accepted")
	}
	if _, err := PreviewSiteUnitSummaryLifeforms(service, context.Background(), next.ContextID, SiteUnitSummaryRequest{1}); err != nil {
		t.Fatal("stale refusal leaked ownership lease", err)
	}
}
