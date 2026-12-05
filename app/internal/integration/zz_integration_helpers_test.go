package integration

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/boostao/vpro/app/internal/classification"
	"github.com/boostao/vpro/app/internal/datasheet"
	"github.com/boostao/vpro/app/internal/references"
	"github.com/boostao/vpro/app/internal/sourceform"
	"github.com/boostao/vpro/app/internal/sourceform/sftest"
	"github.com/boostao/vpro/app/internal/spatial"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/twopage"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

type integrationCachedTemplates struct {
	extReportSU   []byte
	compactVLists []byte
	envSampleInt  []byte
	envSampleExt  []byte
	geSampleInt   []byte
	geSampleExt   []byte
	geExtSU       []byte
	profSampleInt []byte
	profSampleExt []byte
	metaSampleInt []byte
	metaSampleExt []byte
	refDBFiles    map[string][]byte
}

var integrationTemplatesOnce = sync.OnceValues(buildIntegrationCachedTemplates)

func buildIntegrationCachedTemplates() (*integrationCachedTemplates, error) {
	tmpDir, err := os.MkdirTemp("", "vpro-integration-templates-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	family, err := vprotest.BaseFamilyBytes()
	if err != nil {
		return nil, err
	}
	baseInt, _, err := vprotest.ReportSUSampleBytes(false)
	if err != nil {
		return nil, err
	}
	baseExt, extSU, err := vprotest.ReportSUSampleBytes(true)
	if err != nil {
		return nil, err
	}

	compactVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_compact_vlists.db", family["VLists"], nil, `
		DELETE FROM USysAllSpecs WHERE rowid NOT IN (SELECT rowid FROM USysAllSpecs ORDER BY rowid LIMIT 16);
		DELETE FROM USysSppAttributes WHERE rowid NOT IN (SELECT rowid FROM USysSppAttributes ORDER BY rowid LIMIT 8);
		DELETE FROM USysSiteSeriesNames WHERE rowid NOT IN (SELECT rowid FROM USysSiteSeriesNames ORDER BY rowid LIMIT 8);
		DELETE FROM MasterSiteUnitList WHERE rowid NOT IN (SELECT rowid FROM MasterSiteUnitList ORDER BY rowid LIMIT 16);
	`, true)
	if err != nil {
		return nil, err
	}

	const soilTextSQL = `
		DROP TABLE IF EXISTS "Sample_Humus";
		CREATE TABLE "Sample_Humus" (ID, PlotNumber TEXT, UpperDepth, Horizon, Comment, Unmapped);
		DROP TABLE IF EXISTS "Sample_Mineral";
		CREATE TABLE "Sample_Mineral" (ID, PlotNumber TEXT, UpperDepth, Horizon, Comment, Unmapped);
	`
	soilInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_soil_int.db", baseInt, nil, soilTextSQL, false)
	if err != nil {
		return nil, err
	}
	soilExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_soil_ext.db", baseExt, nil, soilTextSQL, false)
	if err != nil {
		return nil, err
	}

	// Build twoPageEnvironmentTableFixture SQL dynamically from Sample_Env / Sample_Admin schemas.
	schemaProbePath := filepath.Join(tmpDir, "int_soil_int.db")
	probeDB, err := sqlutil.OpenSQLiteMode(schemaProbePath, "ro")
	if err != nil {
		return nil, err
	}
	buildColumnDefs := func(table string, extras ...string) (string, error) {
		columns, err := vprocore.ReadSQLiteStorageColumns(context.Background(), probeDB, "main", table)
		if err != nil {
			return "", err
		}
		var fields []string
		seen := map[string]bool{}
		for _, column := range columns {
			fields = append(fields, vprocore.QuoteHeaderIdentifier(column.Name)+" "+column.DeclaredType)
			seen[strings.ToLower(column.Name)] = true
		}
		for _, name := range extras {
			if !seen[strings.ToLower(name)] {
				fields = append(fields, vprocore.QuoteHeaderIdentifier(name))
			}
		}
		return strings.Join(fields, ","), nil
	}
	envDef, err := buildColumnDefs("Sample_Env", "Unmapped")
	if err != nil {
		_ = probeDB.Close()
		return nil, err
	}
	adminDef, err := buildColumnDefs("Sample_Admin", "Flag", "ID", "Unmapped")
	if err != nil {
		_ = probeDB.Close()
		return nil, err
	}
	metaDef, err := buildColumnDefs("Sample_Metadata")
	_ = probeDB.Close()
	if err != nil {
		return nil, err
	}

	envTableSQL := `DROP TABLE Sample_Env; DROP TABLE Sample_Admin;
		CREATE TABLE Sample_Env(` + envDef + `);
		CREATE TABLE Sample_Admin(` + adminDef + `);
		INSERT INTO Sample_Env(rowid,PlotNumber,RootingDepth,SeepageDepth,FieldNumber,Unmapped) VALUES
		(-1,'108050',0,NULL,NULL,X'FF00'),
		(2,'A',10,2,'same',NULL),(3,'a',10,2,'same',NULL),(4,'A',NULL,NULL,'same',NULL),
		(5,'B',20,3,'historical long text retained',NULL),
		(6,'007',5,1,'',NULL),(7,'7',5,0,NULL,NULL),(8,'orphan',99,99,NULL,NULL),(9,NULL,0,0,NULL,NULL);
		INSERT INTO Sample_Admin(rowid,Plot,UserSiteUnit,Flag,ID,Unmapped) VALUES
		(-2,'108050',NULL,-1,NULL,X'FF00'),
		(2,'A',NULL,0,7,NULL),(3,'a',NULL,0,7,NULL),(4,'A',NULL,0,7,NULL),
		(5,'B',NULL,0,NULL,NULL),(6,'007','',0,'01',NULL),(7,'7',NULL,0,0,NULL),
		(8,'unmatched',NULL,0,NULL,NULL),(9,NULL,NULL,0,NULL,NULL);`

	envSampleInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_env_int.db", soilInt, nil, envTableSQL, false)
	if err != nil {
		return nil, err
	}
	envSampleExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_env_ext.db", soilExt, nil, envTableSQL, false)
	if err != nil {
		return nil, err
	}

	const geSampleSQL = `
		UPDATE Sample_Env SET Longitude=123.25,Latitude=53.5,
		PlotRepresenting='<b>Historical & café</b>' WHERE PlotNumber='108050';
		UPDATE Sample_Env SET PlotRepresenting=CAST(X'FF' AS TEXT) WHERE PlotNumber<>'108050';
	`
	geSampleInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_ge_int.db", soilInt, nil, geSampleSQL+`INSERT INTO Report_SU VALUES('108050','duplicate membership');`, false)
	if err != nil {
		return nil, err
	}
	geSampleExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_ge_ext.db", soilExt, nil, geSampleSQL, false)
	if err != nil {
		return nil, err
	}
	geExtSU, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_ge_ext_su.db", extSU, nil, `INSERT INTO Report_SU VALUES('108050','duplicate membership');`, false)
	if err != nil {
		return nil, err
	}

	profSQL := `DROP TABLE Sample_Profile;
		CREATE TABLE Sample_Profile("Order","Table","Field","Operator","Layer","Species","Criteria","Operation","PlotCount","Extra");
		INSERT INTO Sample_Profile(rowid,"Order","Table","Field","Operator","Layer","Species","Criteria","Operation","PlotCount","Extra") VALUES
		(-7,NULL,'Env',NULL,'=','',NULL,'historical','And',NULL,X'FF00'),
		(2,10,'Veg','Species','=','1','AB','','Or',-1,1.25),
		(3,10,NULL,NULL,NULL,NULL,NULL,NULL,NULL,'historical count',NULL),
		(4,'not integer',X'4142',NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL);
		UPDATE Sample_Profile SET Criteria='` + strings.Repeat("x", 256) + `' WHERE rowid=-7;
		CREATE TEMP TABLE OriginalDescriptions AS SELECT table_name,description FROM _table_metadata;
		DROP TABLE _table_metadata;
		CREATE TABLE _table_metadata(table_name,description,Extra);
		INSERT INTO _table_metadata(rowid,table_name,description,Extra) VALUES
		(-1,'Sample_Profile',NULL,X'FF00'),(2,'Sample_Profile','',NULL),
		(3,'Sample_Profile','source description',-1),(4,'sample_profile','not literal',NULL),
		(5,NULL,'no identity',NULL),(6,'Sample_Profile ','not literal',NULL);
		INSERT INTO _table_metadata(table_name,description)
		SELECT table_name,description FROM OriginalDescriptions WHERE table_name<>'Sample_Profile';
		DROP TABLE OriginalDescriptions;`
	profSampleInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_prof_int.db", envSampleInt, nil, profSQL, false)
	if err != nil {
		return nil, err
	}
	profSampleExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_prof_ext.db", envSampleExt, nil, profSQL, false)
	if err != nil {
		return nil, err
	}

	metaSQL := `DROP TABLE Sample_Metadata;
		CREATE TABLE Sample_Metadata(` + metaDef + `);
		CREATE UNIQUE INDEX MetadataApplicationID ON Sample_Metadata(ID);
		UPDATE Sample_Env SET ProjectID='Alpha' WHERE PlotNumber='108050';
		DELETE FROM Sample_Metadata;
		ALTER TABLE Sample_Metadata ADD COLUMN Unmapped;
		INSERT INTO Sample_Metadata(rowid,ProjectID,ID,ProjectTitle,Notes,CollectedSite,Unmapped) VALUES
		(-7,'Alpha',NULL,NULL,'',-1,X'FF00'),
		(2,'Alpha',-2147483648,'duplicate',NULL,3,NULL),
		(3,'alpha','historical invalid ID','lowercase',NULL,NULL,NULL),
		(4,'007',7,'leading zero',NULL,NULL,NULL),
		(5,'7',8,'numeric looking',NULL,NULL,NULL),
		(6,'',9,'empty',NULL,NULL,NULL),
		(7,NULL,10,'null',NULL,NULL,NULL),
		(8,'spaced',11,'no terminal space',NULL,NULL,NULL),
		(9,'spaced ',12,'terminal space',NULL,NULL,NULL);`
	metaSampleInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_meta_int.db", envSampleInt, nil, metaSQL, false)
	if err != nil {
		return nil, err
	}
	metaSampleExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "int_meta_ext.db", envSampleExt, nil, metaSQL, false)
	if err != nil {
		return nil, err
	}

	refSeedDir := filepath.Join(tmpDir, "ref-seed")
	if err := os.MkdirAll(refSeedDir, 0700); err != nil {
		return nil, err
	}
	for _, openFn := range []func(string) (interface{ Close() error }, error){
		func(d string) (interface{ Close() error }, error) { return references.NewRegionCodeService(d) },
		func(d string) (interface{ Close() error }, error) { return references.NewQualityService(d) },
		func(d string) (interface{ Close() error }, error) { return references.NewSoilCodeService(d) },
		func(d string) (interface{ Close() error }, error) { return references.NewBECService(d) },
		func(d string) (interface{ Close() error }, error) { return references.NewGeologyCodeService(d) },
	} {
		svc, err := openFn(refSeedDir)
		if err != nil {
			return nil, err
		}
		_ = svc.Close()
	}
	refDBFiles := map[string][]byte{}
	entries, err := os.ReadDir(refSeedDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(refSeedDir, entry.Name()))
		if err != nil {
			return nil, err
		}
		refDBFiles[entry.Name()] = raw
	}

	return &integrationCachedTemplates{
		extReportSU:   extSU,
		compactVLists: compactVLists,
		envSampleInt:  envSampleInt,
		envSampleExt:  envSampleExt,
		geSampleInt:   geSampleInt,
		geSampleExt:   geSampleExt,
		geExtSU:       geExtSU,
		profSampleInt: profSampleInt,
		profSampleExt: profSampleExt,
		metaSampleInt: metaSampleInt,
		metaSampleExt: metaSampleExt,
		refDBFiles:    refDBFiles,
	}, nil
}

func openWritableProjectDB(t *testing.T, contexts *vprocore.ContextService) *sql.DB {
	t.Helper()
	db, err := sqlutil.OpenSQLiteMode(contexts.Projects.Sqlite.Attachments["project"], "rw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func twoPageEnvironmentTableFixture(t *testing.T, external bool) (*datasheet.TwoPageEnvironmentTableService, vprocore.ProjectState, *sql.DB) {
	t.Helper()
	tpl, err := integrationTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.envSampleInt
	var extSU []byte
	if external {
		sampleBytes = tpl.envSampleExt
		extSU = tpl.extReportSU
	}
	contexts, state := vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{"VLists": tpl.compactVLists},
	})
	db := openWritableProjectDB(t, contexts)
	service, err := datasheet.NewTwoPageEnvironmentTableService(contexts)
	if err != nil {
		t.Fatal(err)
	}
	return service, state, db
}

func twoPageGoogleEarthFixture(t *testing.T, external bool) (*spatial.TwoPageGoogleEarthService, vprocore.ProjectState, *sql.DB) {
	t.Helper()
	tpl, err := integrationTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.geSampleInt
	var extSU []byte
	if external {
		sampleBytes = tpl.geSampleExt
		extSU = tpl.geExtSU
	}
	contexts, state := vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{"VLists": tpl.compactVLists},
	})
	db := openWritableProjectDB(t, contexts)
	service, err := spatial.NewTwoPageGoogleEarthService(contexts)
	if err != nil {
		t.Fatal(err)
	}
	return service, state, db
}

func twoPageEntryApprovalDraft(t *testing.T, snapshot *twopage.TwoPageEntryReferenceSnapshotInternal) ([]sourceform.SourceParentScalarEdit, []twopage.TwoPageEntryCodeAcknowledgementInternal) {
	t.Helper()
	original := snapshot.Original
	edits := []sourceform.SourceParentScalarEdit{
		sftest.SiviParentEdit(t, original, "FieldNumber", vprotest.MetadataText("  Literal field  ")),
		sftest.SiviParentEdit(t, original, "Zone", vprotest.MetadataText("BG")),
		sftest.SiviParentEdit(t, original, "SubZone", vprotest.MetadataText("xh1")),
	}
	acknowledgements := []twopage.TwoPageEntryCodeAcknowledgementInternal{}
	for _, reference := range snapshot.Fields {
		if reference.Required {
			found := false
			for _, choice := range reference.Choices {
				if choice.Selectable && choice.Code != nil && *choice.Code != "" {
					edits = append(edits, sftest.SiviParentEdit(t, original, reference.Column, vprotest.MetadataText(*choice.Code)))
					found = true
					break
				}
			}
			if !found {
				t.Fatal("required actual fixture lacks a listed code", reference.Column)
			}
		}
		if reference.Column == "RealmClass" || reference.Column == "SiteSeries" {
			edit := sftest.SiviParentEdit(t, original, reference.Column, vprotest.MetadataText("ZZ"))
			edits = append(edits, edit)
			acknowledgements = append(acknowledgements, twopage.TwoPageEntryCodeAcknowledgementInternal{
				ContextID: original.ContextID, Project: original.Project, Plot: original.Plot, Form: original.Form,
				Table: edit.Table, RowID: edit.RowID, Column: edit.Column, Expected: edit.Expected, Value: edit.Value, Reference: reference,
			})
		}
	}
	return edits, acknowledgements
}

func assertTwoPageEntryRestoredPhysicalTables(t *testing.T, form string, before, after map[string]vprocore.ProjectMetadataTable) {
	t.Helper()
	history, err := twopage.TwoPageEntryHistory(form, false)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := vprocore.SiteUnitTransferColumns(after[history.Table], "Restored")
	if err != nil || len(after[history.Table].Rows) != 1 {
		t.Fatal("typed restoration lost its retained historical event", err)
	}
	restored := after[history.Table].Rows[0].Cells[columns["Restored"]]
	if restored.Storage != "text" || restored.Text == nil || *restored.Text == "" {
		t.Fatal("typed restoration failed to mark its retained event", restored)
	}
	delete(after, history.Table)
	schema := after["sqlite_master"]
	schemaColumns, err := vprocore.SiteUnitTransferColumns(schema, "name", "type")
	if err != nil {
		t.Fatal(err)
	}
	schemaRows := []vprocore.ProjectMetadataRow{}
	found := 0
	for _, row := range schema.Rows {
		if reflect.DeepEqual(row.Cells[schemaColumns["name"]], vprotest.MetadataText(history.Table)) {
			if !reflect.DeepEqual(row.Cells[schemaColumns["type"]], vprotest.MetadataText("table")) {
				t.Fatal("retained event schema is not a physical history table")
			}
			found++
		} else {
			schemaRows = append(schemaRows, row)
		}
	}
	if found != 1 {
		t.Fatal("retained history schema identity changed", found)
	}
	schema.Rows = schemaRows
	after["sqlite_master"] = schema
	if !reflect.DeepEqual(before, after) {
		t.Fatal("typed restoration changed original physical tables/schema")
	}
}

func twoPageEntryProviderFixture(t *testing.T, form string) (*twopage.TwoPageEntryReferenceProvider, *vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	return twoPageEntryProviderSUFixture(t, form, false)
}

func twoPageEntryProviderSUFixture(t *testing.T, form string, external bool) (*twopage.TwoPageEntryReferenceProvider, *vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	contexts, state, _, _, _ := twoPageWriteFixture(t, form, external)
	return twoPageEntryCatalogueProviderFixture(t, form), contexts, state
}

func twoPageEntryCatalogueProviderFixture(t *testing.T, form string) *twopage.TwoPageEntryReferenceProvider {
	t.Helper()
	tpl, err := integrationTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, raw := range tpl.refDBFiles {
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	region, err := references.NewRegionCodeService(dir)
	if err != nil {
		t.Fatal(err)
	}
	quality, err := references.NewQualityService(dir)
	if err != nil {
		t.Fatal(err)
	}
	soil, err := references.NewSoilCodeService(dir)
	if err != nil {
		t.Fatal(err)
	}
	bec, err := references.NewBECService(dir)
	if err != nil {
		t.Fatal(err)
	}
	geology, err := references.NewGeologyCodeService(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, close := range []func() error{region.Close, quality.Close, soil.Close, bec.Close, geology.Close} {
			if err := close(); err != nil {
				t.Error(err)
			}
		}
	})
	shared := sftest.TwoPageEntryBorrowedReferenceReaders(t)
	shared.Region, shared.Bec, shared.Geology = region, bec, geology
	provider, err := twopage.NewTwoPageEntryReferenceProvider(form, twopage.TwoPageEntryReferenceReaders{
		Shared: shared, Ecosection: region, Quality: quality, Soil: soil, Series: bec,
	})
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

func twoPageWriteFixture(t *testing.T, form string, external bool) (*vprocore.ContextService, vprocore.ProjectState, *sql.DB, *sourceform.SourceParentProjection, []sourceform.SourceParentScalarEdit) {
	t.Helper()
	service, state, db, _, _ := sftest.SiviParentWriteFixture(t, external, 3)
	parent, err := twopage.ReadTwoPageParent(service, context.Background(), state.ContextID, "108050", form)
	if err != nil {
		t.Fatal(err)
	}
	values := []struct {
		column string
		value  vprocore.ProjectMetadataCell
	}{
		{"SV_WaterTableCM", vprotest.SiviReal(3.25)}, {"ActiveLayerDepth", vprotest.SiviReal(0.1)},
		{"SV_FullCruiseCard", vprotest.MetadataText("  cArD  ")}, {"PlotSize", vprotest.SiviReal(12.5)},
		{"ProvinceStateTerritory", vprotest.MetadataText("  État  ")}, {"SiteUnitLongName", vprotest.MetadataText("e\u0301 Long Name")},
		{"GIS_BGC", vprotest.MetadataText("  MiXeD  ")}, {"GIS_BGC_VER", vprotest.MetadataInteger("-32768")},
		{"BEC_Use", vprotest.MetadataText("Case Sensitive")},
	}
	edits := []sourceform.SourceParentScalarEdit{}
	for _, field := range values {
		if form == "FS882-8x6XL-CHARS" && field.column == "BEC_Use" {
			continue
		}
		edits = append(edits, sftest.SiviParentEdit(t, parent, field.column, field.value))
	}
	return service, state, db, parent, edits
}

func twoPageProfilingFixture(t *testing.T, externalSU, externalProfile bool) (*classification.TwoPageProfilingService, vprocore.ProjectState, *sql.DB) {
	t.Helper()
	tpl, err := integrationTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.profSampleInt
	var extSU []byte
	if externalSU {
		sampleBytes = tpl.profSampleExt
		extSU = tpl.extReportSU
	}
	contexts, state := vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{"VLists": tpl.compactVLists},
	})
	db := openWritableProjectDB(t, contexts)
	path := state.ProjectPath
	if externalProfile {
		path = filepath.Join(t.TempDir(), "profile O'Brien # é.db")
		if err := os.WriteFile(path, sampleBytes, 0600); err != nil {
			t.Fatal(err)
		}
	}
	next, err := contexts.SelectPlotProfile(state.ContextID, vprocore.PlotProfileSource{Name: "Sample", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	service, err := classification.NewTwoPageProfilingService(contexts)
	if err != nil {
		t.Fatal(err)
	}
	return service, next, db
}

func twoPageProjectMetadataFixture(t *testing.T, external bool) (*classification.TwoPageProjectMetadataService, vprocore.ProjectState, *sql.DB) {
	t.Helper()
	tpl, err := integrationTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.metaSampleInt
	var extSU []byte
	if external {
		sampleBytes = tpl.metaSampleExt
		extSU = tpl.extReportSU
	}
	contexts, state := vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{"VLists": tpl.compactVLists},
	})
	db := openWritableProjectDB(t, contexts)
	service, err := classification.NewTwoPageProjectMetadataService(contexts)
	if err != nil {
		t.Fatal(err)
	}
	return service, state, db
}
