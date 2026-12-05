package twopage

import (
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

type twopageCachedTemplates struct {
	compactVLists      []byte
	speciesListVLists  []byte
	speciesListVUser   []byte
	externalReportSU   []byte
	sampleSoilTextInt  []byte
	sampleSoilTextExt  []byte
	soilWriteSample    map[bool]map[string][]byte
	soilCreationSample map[bool]map[string][]byte
	sourceAuditSample  map[bool][]byte
}

var twopageTemplatesOnce = sync.OnceValues(buildTwopageCachedTemplates)

func buildTwopageCachedTemplates() (*twopageCachedTemplates, error) {
	tmpDir, err := os.MkdirTemp("", "vpro-twopage-templates-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	family, err := vprotest.BaseFamilyBytes()
	if err != nil {
		return nil, err
	}
	sampleInt, _, err := vprotest.ReportSUSampleBytes(false)
	if err != nil {
		return nil, err
	}
	sampleExt, externalReportSU, err := vprotest.ReportSUSampleBytes(true)
	if err != nil {
		return nil, err
	}

	// Retain 100% of USysTableOfLists (required by soil reference tests) while compacting the
	// multi-megabyte species/site-series tables that twopage tests either ignore or replace.
	compactVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "twopage_compact_vlists.db", family["VLists"], nil, `
		DELETE FROM USysAllSpecs WHERE rowid NOT IN (SELECT rowid FROM USysAllSpecs ORDER BY rowid LIMIT 16);
		DELETE FROM USysSppAttributes WHERE rowid NOT IN (SELECT rowid FROM USysSppAttributes ORDER BY rowid LIMIT 8);
		DELETE FROM USysSiteSeriesNames WHERE rowid NOT IN (SELECT rowid FROM USysSiteSeriesNames ORDER BY rowid LIMIT 8);
		DELETE FROM MasterSiteUnitList WHERE rowid NOT IN (SELECT rowid FROM MasterSiteUnitList ORDER BY rowid LIMIT 16);
	`, true)
	if err != nil {
		return nil, err
	}

	speciesListVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "twopage_spplist_vlists.db", compactVLists, nil, `
		DELETE FROM USysAllSpecs;
		INSERT INTO USysAllSpecs(rowid,Code,ScientificName,Lifeform,EnglishName,Codetype,OldCode) VALUES
		(-9,'A',NULL,1,'','U','OLD'),(-8,'A','',4,NULL,'x',NULL),
		(-7,'HISTORY',NULL,2147483647,NULL,'s',NULL);
	`, false)
	if err != nil {
		return nil, err
	}

	speciesListVUser, err := vprotest.ExecTempSQLiteScript(tmpDir, "twopage_spplist_vuser.db", family["VUser"], nil, `
		DELETE FROM USysUserSpp;
		INSERT INTO USysUserSpp(Code,ScientificName,Lifeform,EnglishName,Codetype) VALUES('A','personal',2,NULL,'u');
	`, false)
	if err != nil {
		return nil, err
	}

	const soilTextSQL = `
		DROP TABLE IF EXISTS "Sample_Humus";
		CREATE TABLE "Sample_Humus" (ID, PlotNumber TEXT, UpperDepth, Horizon, Comment, Unmapped);
		DROP TABLE IF EXISTS "Sample_Mineral";
		CREATE TABLE "Sample_Mineral" (ID, PlotNumber TEXT, UpperDepth, Horizon, Comment, Unmapped);
	`
	sampleSoilTextInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "twopage_soil_text_int.db", sampleInt, nil, soilTextSQL, false)
	if err != nil {
		return nil, err
	}
	sampleSoilTextExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "twopage_soil_text_ext.db", sampleExt, nil, soilTextSQL, false)
	if err != nil {
		return nil, err
	}

	soilWriteSample := map[bool]map[string][]byte{false: {}, true: {}}
	soilCreationSample := map[bool]map[string][]byte{false: {}, true: {}}
	sourceAuditSample := map[bool][]byte{}

	for _, external := range []bool{false, true} {
		baseSoil := sampleSoilTextInt
		suffix := "int"
		if external {
			baseSoil = sampleSoilTextExt
			suffix = "ext"
		}

		for _, form := range []string{"SoilHumusXL", "SoilMineralXL"} {
			table := "Sample_Humus"
			if form == "SoilMineralXL" {
				table = "Sample_Mineral"
			}
			var writeSQL strings.Builder
			for _, column := range soilPlanSourceFields[form] {
				if column == "Horizon" || column == "UpperDepth" || column == "Comment" {
					continue
				}
				writeSQL.WriteString(`ALTER TABLE ` + vprocore.QuoteHeaderIdentifier(table) + ` ADD COLUMN ` + vprocore.QuoteHeaderIdentifier(column) + ";\n")
			}
			writeSQL.WriteString(`INSERT INTO ` + vprocore.QuoteHeaderIdentifier(table) + `(rowid,ID,PlotNumber,Horizon,UpperDepth,Unmapped)
				VALUES(-7,0,'108050','H',-0.25,X'FF00'),(2,NULL,'108050','historical overlength',NULL,X'00FF');`)
			builtWrite, err := vprotest.ExecTempSQLiteScript(tmpDir, "soil_write_"+form+"_"+suffix+".db", baseSoil, nil, writeSQL.String(), false)
			if err != nil {
				return nil, err
			}
			soilWriteSample[external][form] = builtWrite

			prototype := soilCreationOriginal(form)
			definitions := make([]string, 0, len(prototype.Records.Columns))
			for _, column := range prototype.Records.Columns {
				declared := ""
				if column.Name == "ID" || column.Name == "Flag" {
					declared = " INTEGER"
				}
				if column.Name == "PlotNumber" || column.Name == "Horizon" {
					declared = " TEXT"
				}
				definitions = append(definitions, vprocore.QuoteHeaderIdentifier(column.Name)+declared)
			}
			creationSQL := "DROP TABLE " + vprocore.QuoteHeaderIdentifier(table) + "; CREATE TABLE " +
				vprocore.QuoteHeaderIdentifier(table) + " (" + strings.Join(definitions, ",") +
				"); INSERT INTO " + vprocore.QuoteHeaderIdentifier(table) +
				"(ID,PlotNumber,Horizon,Flag) VALUES(2,'108050','old',0),(1,'other','peer',-1),(-7,'108050','history',NULL),(NULL,'108050','null ID',NULL);"
			builtCreation, err := vprotest.ExecTempSQLiteScript(tmpDir, "soil_create_"+form+"_"+suffix+".db", baseSoil, nil, creationSQL, false)
			if err != nil {
				return nil, err
			}
			soilCreationSample[external][form] = builtCreation
		}

		builtAudit, err := vprotest.ExecTempSQLiteScript(tmpDir, "source_audit_"+suffix+".db", baseSoil, nil, `
			DROP TABLE IF EXISTS Sample_Audit;
			CREATE TABLE Sample_Audit(Project TEXT,User,PlotNumber TEXT,
				"Table",EditField,EditWhen,BeforeEdit,AfterEdit,Restore,Flag,ID);
		`, false)
		if err != nil {
			return nil, err
		}
		sourceAuditSample[external] = builtAudit
	}

	return &twopageCachedTemplates{
		compactVLists:      compactVLists,
		speciesListVLists:  speciesListVLists,
		speciesListVUser:   speciesListVUser,
		externalReportSU:   externalReportSU,
		sampleSoilTextInt:  sampleSoilTextInt,
		sampleSoilTextExt:  sampleSoilTextExt,
		soilWriteSample:    soilWriteSample,
		soilCreationSample: soilCreationSample,
		sourceAuditSample:  sourceAuditSample,
	}, nil
}

func openProjectRW(t *testing.T, service *vprocore.ContextService) *sql.DB {
	t.Helper()
	db, err := sqlutil.OpenSQLiteMode(service.Projects.Sqlite.Attachments["project"], "rw")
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

func twopageContextServiceFixture(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := twopageTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		FamilyOverrides: map[string][]byte{"VLists": tpl.compactVLists},
	})
}

func twopageSoilReadFixture(t *testing.T, external bool, affinity string) (*vprocore.ContextService, vprocore.ProjectState, *sql.DB) {
	t.Helper()
	tpl, err := twopageTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.sampleSoilTextInt
	var extSU []byte
	if external {
		sampleBytes = tpl.sampleSoilTextExt
		extSU = tpl.externalReportSU
	}
	service, state := vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{"VLists": tpl.compactVLists},
	})
	db := openProjectRW(t, service)
	if affinity != "TEXT" {
		for _, kind := range []string{"Humus", "Mineral"} {
			if _, err := db.Exec(`DROP TABLE IF EXISTS "Sample_` + kind + `"`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`CREATE TABLE "Sample_` + kind + `" (
				ID, PlotNumber ` + affinity + `, UpperDepth, Horizon, Comment, Unmapped)`); err != nil {
				t.Fatal(err)
			}
		}
	}
	return service, state, db
}
