package vegreport

import (
	"fmt"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func summaryConstancyDesktopFixture(t *testing.T, external bool) (*SummaryVegetationWorkbookService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := vegreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	return vegreportStageSummaryWorkbook(t, external,
		tpl.summaryConstancyInt, tpl.summaryConstancyExt,
		tpl.summaryConstancyVLists, tpl.summaryRefVUser, tpl.summaryGroupedVPro64, true)
}

func TestSummaryConstancyWorkbookClientWire(t *testing.T) {
	t.Parallel()
	service, state := summaryConstancyDesktopFixture(t, false)
	wire := map[string]*SummaryVegetationWorkbookReview{}
	for _, average := range []int{1, 2} {
		for _, mode := range []string{"vegetation", "environment", "memberships", "combinedSummary"} {
			options := summaryConstancyWorkbookOptions()
			options.Average = average
			options.IncludeEnv = mode == "environment" || mode == "combinedSummary"
			if mode == "memberships" || mode == "combinedSummary" {
				options.Ancillary = &SummaryVegetationWorkbookAncillaryOptions{CreateSummary: mode == "combinedSummary"}
			}
			review := portableSummaryWorkbookReview(t, service, state, options)
			twins := []SummaryVegetationRow{}
			for _, row := range review.Preview.Rows {
				if row.Species.Text != nil && *row.Species.Text == "Lifeform 2" {
					twins = append(twins, row)
				}
			}
			want := "0.75 - 1.56"
			if average == 2 {
				want = "0.75 - 2.08"
			}
			if len(twins) != 2 {
				t.Fatal("visibly duplicate raw-code groups collapsed", twins)
			}
			for i, row := range twins {
				code := []string{"LF2", "TWIN"}[i]
				if row.Layer.Integer == nil || *row.Layer.Integer != "2" ||
					row.RawSpecies == nil || row.RawSpecies.Text == nil || *row.RawSpecies.Text != code ||
					row.Order.Text == nil || *row.Order.Text != "0.75" || len(row.Covers) != 2 ||
					row.Covers[0].Text == nil || *row.Covers[0].Text != want || row.Covers[1].Storage != "null" {
					t.Fatal("independent MAX/fanout/denominator/raw-identity expectation differs", average, mode, vprotest.WorkbookRequest(t, row), want)
				}
			}
			wire[fmt.Sprintf("%sAverage%d", mode, average)] = review
		}
	}
	assertSummaryWorkbookClientWire(t, "summaryVegetationWorkbookConstancyWire.json", wire)
}
