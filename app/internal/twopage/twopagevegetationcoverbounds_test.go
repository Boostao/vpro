package twopage

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestTwoPageVegetationSourceCoverControlBounds(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		form   string
		fields []string
	}{
		{"SubVegAXL_BC", []string{"Cover1", "Cover2", "Cover3", "TotalA", "Cover4", "Cover5", "TotalB"}},
		{"SubVegAXL", []string{"Cover1", "Cover2", "Cover3", "TotalA", "Cover4", "Cover5", "TotalB", "Cover5a", "Cover5b", "Cover5c"}},
		{"SubVegCXL", []string{"Cover6"}},
		{"SubVegDXL", []string{"Cover7", "Cover8", "Cover9"}},
	} {
		t.Run(test.form, func(t *testing.T) {
			t.Parallel()
			original := twoPageVegetationPlanFixture(t, test.form)
			for _, column := range test.fields {
				for _, invalid := range []float64{-math.MaxFloat32, -1, -0.25, math.Nextafter(100, math.Inf(-1)), 99.999999, 100, math.Nextafter(100, math.Inf(1)), 101} {
					got, err := planTwoPageVegetationEdits(context.Background(), original,
						[]twoPageVegetationEdit{vegetationPlanEdit(original, column, vprotest.SiviReal(invalid))})
					if err == nil || got != nil || !strings.Contains(err.Error(), "below 100 or NULL") {
						t.Fatalf("%s source <0 or >=100 control bound missing: %+v %v", column, got, err)
					}
				}

				for _, valid := range []vprocore.ProjectMetadataCell{
					vprotest.SiviReal(float64(math.Nextafter32(100, float32(math.Inf(-1))))),
					vprotest.SiviReal(0), {Storage: "null"},
				} {
					got, err := planTwoPageVegetationEdits(context.Background(), original,
						[]twoPageVegetationEdit{vegetationPlanEdit(original, column, valid)})
					if err != nil || len(got) != 1 {
						t.Fatalf("%s valid cover/0/NULL rejected: %+v %v", column, got, err)
					}
				}
				for _, historical := range []float64{-1, -math.MaxFloat32, 100, 101} {
					*vegetationPlanCell(original, "-7", column) = vprotest.SiviReal(historical)
					got, err := planTwoPageVegetationEdits(context.Background(), original,
						[]twoPageVegetationEdit{vegetationPlanEdit(original, column, vprotest.SiviReal(historical))})
					if err != nil || len(got) != 0 {
						t.Fatalf("%s unchanged historical <0/>=100 was implicitly rejected/rewritten: %+v %v", column, got, err)
					}
				}
				*vegetationPlanCell(original, "-7", column) = vprotest.MetadataInteger("0")
			}
		})
	}
}
