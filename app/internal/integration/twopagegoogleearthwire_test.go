package integration

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/boostao/vpro/app/internal/spatial"
	"github.com/boostao/vpro/app/internal/sqlutil"
)

func TestTwoPageGoogleEarthProductionWireFixture(t *testing.T) {
	t.Parallel()
	service, state, db := twoPageGoogleEarthFixture(t, false)
	if _, err := db.Exec(`ALTER TABLE Sample_Env RENAME TO Archived_Env;
		CREATE TABLE Sample_Env(PlotNumber TEXT,Longitude REAL,Latitude REAL,PlotRepresenting TEXT,Unmapped BLOB);
		INSERT INTO Sample_Env VALUES('108050',123.25,53.5,'Saved café & <b>raw</b>',X'00FF')`); err != nil {
		t.Fatal(err)
	}
	options, err := service.GetOptions(context.Background(), state.ContextID, "108050", "FS882-8x6XL")
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(spatial.GoogleEarthKMLRequest{DescriptionField: "PlotRepresenting", Title: "Fixture & café"})
	if err != nil {
		t.Fatal(err)
	}
	review, err := service.GetReview(context.Background(), state.ContextID, "108050", "FS882-8x6XL", string(request))
	if err != nil {
		t.Fatal(err)
	}
	options.ContextID, review.ContextID = "wire-owned", "wire-owned"
	options.ProjectPath, review.ProjectPath = `C:\fixture\Sample.db`, `C:\fixture\Sample.db`
	cases := []*spatial.TwoPageGoogleEarthReview{}
	for _, description := range []string{"\nSaved text", "Saved\r\ntext", "Saved\rtext", "\r\nSaved\r\ntext", `"quoted" & 'literal' <b>café</b>`} {
		if _, err := db.Exec(`UPDATE Sample_Env SET PlotRepresenting=? WHERE PlotNumber='108050'`, description); err != nil {
			t.Fatal(err)
		}
		item, err := service.GetReview(context.Background(), state.ContextID, "108050", "FS882-8x6XL", string(request))
		if err != nil {
			t.Fatal(err)
		}
		item.ContextID, item.ProjectPath = "wire-owned", `C:\fixture\Sample.db`
		cases = append(cases, item)
	}
	wire := struct {
		Options          *spatial.TwoPageGoogleEarthOptions  `json:"options"`
		Review           *spatial.TwoPageGoogleEarthReview   `json:"review"`
		DescriptionCases []*spatial.TwoPageGoogleEarthReview `json:"descriptionCases"`
	}{options, review, cases}
	encoded, err := json.MarshalIndent(wire, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("frontend", "tests", "fixtures", "twoPageGoogleEarthWire.json")
	fixture, err := sqlutil.ReadWireFixture(path)
	if err != nil {
		t.Fatal(err)
	}
	var expected, actual any
	if err := json.Unmarshal(fixture, &expected); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("actual Go source KML wire differs from shared fixture:\n%s", encoded)
	}
}
