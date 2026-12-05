package classification

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
	"go.yaml.in/yaml/v3"
)

type classificationCachedTemplates struct {
	family              map[string][]byte
	baseConfigBytes     []byte
	compactVLists       []byte
	envSUSample         []byte
	suEnvSample         []byte
	suEnvVLists         []byte
	suEnvVUser          []byte
	externalSUSample    []byte
	presenceSample      []byte
	metadataSample      []byte
	metadataBlankSample []byte
	metadataVMetaData   []byte
}

var classificationTemplatesOnce = sync.OnceValues(buildClassificationCachedTemplates)

func buildClassificationCachedTemplates() (*classificationCachedTemplates, error) {
	tmpDir, err := os.MkdirTemp("", "vpro-classification-templates-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	sampleRaw, err := vprotest.BaseSampleBytes()
	if err != nil {
		return nil, err
	}
	family, err := vprotest.BaseFamilyBytes()
	if err != nil {
		return nil, err
	}
	samplePath := filepath.Join(tmpDir, "Sample.db")
	if err := os.WriteFile(samplePath, sampleRaw, 0600); err != nil {
		return nil, err
	}

	// Compact VLists.db retaining 100% of USysTableOfLists and all Sample.db referenced
	// species/site-series rows plus witness rows (6.2 MB -> ~200 KB).
	compactVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "cls_compact_vlists.db", family["VLists"], map[string]string{"s": samplePath}, `
		CREATE TEMP TABLE keep_codes AS
		SELECT DISTINCT UPPER(TRIM(Species)) AS code
		FROM s.Sample_Veg
		WHERE Species IS NOT NULL
		UNION
		SELECT DISTINCT UPPER(substr(TRIM(Species), 1, length(TRIM(Species)) - 1)) AS code
		FROM s.Sample_Veg
		WHERE Species IS NOT NULL AND length(TRIM(Species)) > 1;

		DELETE FROM USysAllSpecs
		WHERE rowid NOT IN (
			SELECT rowid FROM USysAllSpecs
			WHERE UPPER(TRIM(Code)) IN (SELECT code FROM keep_codes)
			   OR UPPER(TRIM(COALESCE(OldCode, ''))) IN (SELECT code FROM keep_codes)
			UNION
			SELECT rowid FROM (
				SELECT rowid FROM USysAllSpecs ORDER BY rowid LIMIT 16
			)
		);

		DELETE FROM USysSppAttributes
		WHERE rowid NOT IN (SELECT rowid FROM USysSppAttributes ORDER BY rowid LIMIT 8);

		DELETE FROM USysSiteSeriesNames
		WHERE rowid NOT IN (SELECT rowid FROM USysSiteSeriesNames ORDER BY rowid LIMIT 8);

		DELETE FROM MasterSiteUnitList
		WHERE rowid NOT IN (
			SELECT rowid FROM MasterSiteUnitList
			WHERE SiteSeries IN (SELECT DISTINCT SiteUnit FROM s.Sample_SU WHERE SiteUnit IS NOT NULL)
			   OR SiteSeries IN (SELECT DISTINCT UserSiteUnit FROM s.Sample_Admin WHERE UserSiteUnit IS NOT NULL)
			UNION
			SELECT rowid FROM (
				SELECT rowid FROM MasterSiteUnitList ORDER BY rowid LIMIT 16
			)
		);

		DROP TABLE keep_codes;
	`, true)
	if err != nil {
		return nil, err
	}

	envSUSample, err := vprotest.ExecTempSQLiteScript(tmpDir, "cls_env_su.db", sampleRaw, nil, `
		DELETE FROM Sample_SU;
		INSERT INTO Sample_SU(PlotNumber,SiteUnit) VALUES('8229723','Original'),('8428935',''),('Foreign','Untouched');
		UPDATE Sample_Admin SET UserSiteUnit='  Literal '' unit  ' WHERE Plot='8229723';
		UPDATE Sample_Admin SET UserSiteUnit=NULL WHERE Plot='8428935';
	`, false)
	if err != nil {
		return nil, err
	}

	suEnvSample, err := vprotest.ExecTempSQLiteScript(tmpDir, "cls_su_env.db", envSUSample, nil, `
		UPDATE Sample_Env SET Flag=0 WHERE PlotNumber IN ('8229723','8428935');
		UPDATE Sample_SU SET SiteUnit='  Review '' unit  ' WHERE PlotNumber='8229723';
		UPDATE Sample_Admin SET UserSiteUnit='Old',SiteUnitShortName='Old short',SiteUnitLongName='Old long'
		WHERE Plot='8229723';
	`, false)
	if err != nil {
		return nil, err
	}

	suEnvVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "cls_su_env_vlists.db", compactVLists, nil, `
		INSERT INTO MasterSiteUnitList(ID,SiteSeries,SiteSeriesLongName)
		SELECT COALESCE(MAX(ID),0)+1,'  Review '' unit  ','Master long' FROM MasterSiteUnitList;
	`, false)
	if err != nil {
		return nil, err
	}

	suEnvVUser, err := vprotest.ExecTempSQLiteScript(tmpDir, "cls_su_env_vuser.db", family["VUser"], nil, `
		INSERT INTO UserSiteUnitList(ID,SiteSeries,SiteSeriesLongName)
		SELECT COALESCE(MAX(ID),0)+1,'  Review '' unit  ','Personal long' FROM UserSiteUnitList;
	`, false)
	if err != nil {
		return nil, err
	}

	externalSUSample, err := vprotest.ExecTempSQLiteScript(tmpDir, "cls_ext_su.db", suEnvSample, nil, `
		ALTER TABLE Sample_SU RENAME TO External_SU;
		UPDATE _table_metadata SET table_name='External_SU' WHERE table_name='Sample_SU';
	`, false)
	if err != nil {
		return nil, err
	}

	presenceSample, err := vprotest.ExecTempSQLiteScript(tmpDir, "cls_presence.db", sampleRaw, nil, `
		DELETE FROM Sample_Profile;
		INSERT INTO Sample_Profile("Order","Table","Field","Operator","Layer","Species","Criteria","Operation","PlotCount")
			VALUES(1,'Veg',NULL,NULL,NULL,'TARGET','0e309',NULL,99);
		DELETE FROM Sample_Veg;
		INSERT INTO Sample_Veg(PlotNumber,Species,Cover1,TotalA,TotalB,Cover5a,ID)
			VALUES('108050','TARGET',0,NULL,NULL,NULL,2000000000),
			('8229723','TARGET',NULL,NULL,NULL,1,2000000001);
		DELETE FROM Sample_Lump;
		INSERT INTO Sample_Lump(LumpCode,SppCode,"Use") VALUES('LT','TARGET',-1);
	`, false)
	if err != nil {
		return nil, err
	}

	// Build canonical ProjectMetadataFixture seed once (exact CreatePlot + Metadata rows + VMetaData).
	metaDataDir := filepath.Join(tmpDir, "meta-data")
	metaCfgDir := filepath.Join(tmpDir, "meta-cfg")
	for _, dir := range []string{
		metaCfgDir,
		filepath.Join(metaDataDir, "projects"),
		filepath.Join(metaDataDir, "database-family"),
		filepath.Join(metaDataDir, "pictures"),
	} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(filepath.Join(metaDataDir, "projects", "Sample.db"), sampleRaw, 0600); err != nil {
		return nil, err
	}
	for name, data := range family {
		if name == "VLists" {
			data = compactVLists
		}
		if err := os.WriteFile(filepath.Join(metaDataDir, "database-family", name+".db"), data, 0600); err != nil {
			return nil, err
		}
	}
	prefs, err := vprocore.OpenDesktopConfig(metaDataDir, metaCfgDir)
	if err != nil {
		return nil, err
	}
	projects, err := vprocore.NewSQLiteProjectService(metaDataDir, metaCfgDir, prefs)
	if err != nil {
		return nil, err
	}
	plots, err := vprocore.NewPlotServiceWithPreferences(projects)
	if err != nil {
		_ = projects.CloseSQLiteContext()
		return nil, err
	}
	ctxSvc, err := vprocore.NewContextService(projects, plots)
	if err != nil {
		_ = projects.CloseSQLiteContext()
		return nil, err
	}
	state, err := projects.GetState(context.Background())
	if err != nil {
		_ = projects.CloseSQLiteContext()
		return nil, err
	}
	baseConfigBytes, err := os.ReadFile(prefs.Path)
	if err != nil {
		_ = projects.CloseSQLiteContext()
		return nil, err
	}
	projectID := "ZMETATEST"
	if err := ctxSvc.CreatePlot(state.ContextID, vprocore.FS882Header{PlotNumber: "META1", ProjectID: &projectID}); err != nil {
		_ = projects.CloseSQLiteContext()
		return nil, err
	}
	db, _, release, err := ctxSvc.Plots.GetActiveDB()
	if err != nil {
		_ = projects.CloseSQLiteContext()
		return nil, err
	}
	_, execErr := db.Exec(`INSERT INTO Sample_Metadata(ID,ProjectID,StartDate,ProjectTitle,CollectedSite,Notes)
		VALUES (-200,'ZMETATEST',2000,NULL,-1,'  Literal metadata  '),(-201,'ZMETATEST',NULL,'',0,NULL)`)
	if execErr == nil {
		_, execErr = db.Exec(`PRAGMA wal_checkpoint(TRUNCATE); PRAGMA journal_mode=DELETE`)
	}
	release()
	if execErr != nil {
		_ = projects.CloseSQLiteContext()
		return nil, execErr
	}
	master, err := sqlutil.OpenSQLiteMode(projects.SupportPaths["VMetaData"], "rw")
	if err != nil {
		_ = projects.CloseSQLiteContext()
		return nil, err
	}
	_, masterErr := master.Exec(`INSERT INTO ProjectMetaData(ProjectID,StartDate,GeoRefMethod,ProjectTitle)
		VALUES ('ZMETATEST','2000-01-02 03:04:05',7,NULL);
		PRAGMA wal_checkpoint(TRUNCATE); PRAGMA journal_mode=DELETE`)
	_ = master.Close()
	if masterErr != nil {
		_ = projects.CloseSQLiteContext()
		return nil, masterErr
	}
	if err := projects.CloseSQLiteContext(); err != nil {
		return nil, err
	}
	metadataSample, err := os.ReadFile(filepath.Join(metaDataDir, "projects", "Sample.db"))
	if err != nil {
		return nil, err
	}
	metadataVMetaData, err := os.ReadFile(filepath.Join(metaDataDir, "database-family", "VMetaData.db"))
	if err != nil {
		return nil, err
	}
	metadataBlankSample, err := vprotest.ExecTempSQLiteScript(tmpDir, "cls_meta_blank.db", metadataSample, nil, `
		UPDATE Sample_Env SET ProjectID='BlankMetadata' WHERE PlotNumber='META1';
	`, false)
	if err != nil {
		return nil, err
	}

	return &classificationCachedTemplates{
		family:              family,
		baseConfigBytes:     baseConfigBytes,
		compactVLists:       compactVLists,
		envSUSample:         envSUSample,
		suEnvSample:         suEnvSample,
		suEnvVLists:         suEnvVLists,
		suEnvVUser:          suEnvVUser,
		externalSUSample:    externalSUSample,
		presenceSample:      presenceSample,
		metadataSample:      metadataSample,
		metadataBlankSample: metadataBlankSample,
		metadataVMetaData:   metadataVMetaData,
	}, nil
}

func classificationContextServiceFixture(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := classificationTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		FamilyOverrides: map[string][]byte{"VLists": tpl.compactVLists},
	})
}

func classificationProjectMetadataFixture(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := classificationTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes: tpl.metadataSample,
		FamilyOverrides: map[string][]byte{
			"VLists":    tpl.compactVLists,
			"VMetaData": tpl.metadataVMetaData,
		},
	})
}

func classificationMetadataEditFixture(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState, vprocore.ProjectMetadataEdit) {
	t.Helper()
	tpl, err := classificationTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	strength := 3
	service, state := vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes: tpl.metadataSample,
		FamilyOverrides: map[string][]byte{
			"VLists":    tpl.compactVLists,
			"VMetaData": tpl.metadataVMetaData,
		},
		AuditStrength: &strength,
	})
	review, err := service.ReviewProjectMetadata(t.Context(), state.ContextID, "META1")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range review.ProjectRecords.Rows {
		if row.RowID == "-200" {
			return service, state, vprocore.ProjectMetadataEdit{PlotNumber: "META1", ProjectID: review.ProjectID,
				ID: -200, Columns: review.ProjectRecords.Columns, Original: row,
				Changes: []vprocore.ProjectMetadataChange{{Column: "Notes", Value: vprotest.MetadataText("  Edited literal metadata  ")}}}
		}
	}
	t.Fatal("metadata fixture lacks its explicit physical record")
	return nil, vprocore.ProjectState{}, vprocore.ProjectMetadataEdit{}
}

func stageExternalSUEnvironmentContext(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := classificationTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	data, config := vprotest.ConfigFixture(t)
	projectsDir := filepath.Join(data, "projects")
	familyDir := filepath.Join(data, "database-family")
	picturesDir := filepath.Join(data, "pictures")
	for _, dir := range []string{projectsDir, familyDir, picturesDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	samplePath := filepath.Join(projectsDir, "Sample.db")
	if err := os.WriteFile(samplePath, tpl.suEnvSample, 0600); err != nil {
		t.Fatal(err)
	}
	for name, raw := range tpl.family {
		switch name {
		case "VLists":
			raw = tpl.suEnvVLists
		case "VUser":
			raw = tpl.suEnvVUser
		}
		if err := os.WriteFile(filepath.Join(familyDir, name+".db"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	extSUPath := filepath.Join(t.TempDir(), "selected ' # \u00e9.db")
	if err := os.WriteFile(extSUPath, tpl.externalSUSample, 0600); err != nil {
		t.Fatal(err)
	}

	values, err := vprocore.DecodeConfig(tpl.baseConfigBytes)
	if err != nil {
		t.Fatal(err)
	}
	current, err := vprocore.ConfigSection(values, "Current")
	if err != nil {
		t.Fatal(err)
	}
	current["CurrProject"] = "Sample"
	current["ProjectPath"] = samplePath
	current["HierarchyPath"] = samplePath
	if _, hasProfile := current["ProfilePath"]; hasProfile {
		current["ProfilePath"] = samplePath
	}
	current["CurrPlotlist"] = "External"
	current["SUPath"] = extSUPath
	cfgBytes, err := yaml.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "config.yml"), cfgBytes, 0600); err != nil {
		t.Fatal(err)
	}

	preferences, err := vprocore.OpenDesktopConfig(data, config)
	if err != nil {
		t.Fatal(err)
	}
	projects, err := vprocore.NewSQLiteProjectService(data, config, preferences)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := projects.CloseSQLiteContext(); err != nil {
			t.Error(err)
		}
	})
	plots, err := vprocore.NewPlotServiceWithPreferences(projects)
	if err != nil {
		t.Fatal(err)
	}
	service, err := vprocore.NewContextService(projects, plots)
	if err != nil {
		t.Fatal(err)
	}
	state, err := projects.GetState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return service, state
}
