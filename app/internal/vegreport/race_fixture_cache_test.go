package vegreport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

type vegreportCachedDBSet struct {
	sampleNoReportSU   []byte
	sampleWithReportSU []byte
	sampleKML          []byte
	externalReportSU   []byte
	vlistsCompact      []byte
	vlistsAll52Compact []byte

	summaryVegSampleInt      []byte
	summaryVegSampleExt      []byte
	summaryVegExtSU          []byte
	summaryVegVLists         []byte
	summaryVegVUser          []byte
	summaryVegVPro64         []byte
	summaryVegGroupedVPro64  []byte
	summaryLifeSampleInt     []byte
	summaryLifeSampleExt     []byte
	summaryLifeVLists        []byte
	summaryLifeVPro64        []byte
	summaryAncillaryVLists   []byte
	summaryRefVLists         []byte
	summaryRefVUser          []byte
	summaryGroupedVPro64     []byte
	summaryGroupedSampleInt  []byte
	summaryGroupedSampleExt  []byte
	summaryConstancyVLists   []byte
	summaryConstancyInt      []byte
	summaryConstancyExt      []byte
	summaryCommonFirstVLists []byte
	summaryCommonFirstInt    []byte
	summaryCommonFirstExt    []byte
}

var vegreportCachedDBSetOnce = sync.OnceValues(buildVegreportCachedDBSet)

func buildVegreportCachedDBSet() (*vegreportCachedDBSet, error) {
	tmpDir, err := os.MkdirTemp("", "vpro-vegreport-template-*")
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
	sampleRawPath := filepath.Join(tmpDir, "Sample_full.db")
	if err := os.WriteFile(sampleRawPath, sampleRaw, 0600); err != nil {
		return nil, err
	}

	// 1. Compact Sample.db preserving all 52 Env/Admin rows and schema, retaining Veg rows for active report test plots.
	sampleNoReportSU, err := vprotest.ExecTempSQLiteScript(tmpDir, "Sample_no_report.db", sampleRaw, nil, `
		PRAGMA foreign_keys = OFF;
		DELETE FROM Sample_Veg WHERE PlotNumber NOT IN ('108050', '108050x', '00337');
	`, true)
	if err != nil {
		return nil, err
	}
	sampleNoReportPath := filepath.Join(tmpDir, "Sample_no_report.db")

	sampleWithReportSU, err := vprotest.ExecTempSQLiteScript(tmpDir, "Sample_with_report.db", sampleNoReportSU, nil, `
		CREATE TABLE Report_SU(PlotNumber TEXT,SiteUnit TEXT);
		INSERT INTO Report_SU VALUES('108050','  Unit ''quoted''  '),('missing','Orphan'),('108050x',NULL);
	`, false)
	if err != nil {
		return nil, err
	}

	externalReportSU, err := vprotest.ExecTempSQLiteScript(tmpDir, "external_report.db", nil, nil, `
		CREATE TABLE Report_SU(PlotNumber TEXT,SiteUnit TEXT);
		INSERT INTO Report_SU VALUES('108050','  Unit ''quoted''  '),('missing','Orphan'),('108050x',NULL);
	`, false)
	if err != nil {
		return nil, err
	}

	sampleKML, err := vprotest.ExecTempSQLiteScript(tmpDir, "Sample_kml.db", sampleNoReportSU, nil, `
		UPDATE Sample_Env SET Longitude=123.25,Latitude=54.5,Zone=NULL
		WHERE Longitude IS NOT NULL AND Latitude IS NOT NULL;
	`, false)
	if err != nil {
		return nil, err
	}

	const compactVListsSQL = `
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
				SELECT rowid FROM USysAllSpecs
				WHERE Codetype = 'U' AND ScientificName IS NOT NULL AND EnglishName IS NOT NULL
				  AND UPPER(TRIM(Code)) NOT IN (SELECT code FROM keep_codes)
				ORDER BY rowid LIMIT 8
			)
		);

		DELETE FROM USysSppAttributes
		WHERE rowid NOT IN (
			SELECT rowid FROM USysSppAttributes
			WHERE UPPER(TRIM(Code)) IN (SELECT code FROM keep_codes)
			UNION
			SELECT rowid FROM (
				SELECT rowid FROM USysSppAttributes
				WHERE UPPER(TRIM(Code)) NOT IN (SELECT code FROM keep_codes)
				ORDER BY rowid LIMIT 5
			)
		);

		DELETE FROM MasterSiteUnitList
		WHERE rowid NOT IN (
			SELECT rowid FROM MasterSiteUnitList
			WHERE SiteSeries IN (SELECT DISTINCT SiteUnit FROM s.Sample_SU WHERE SiteUnit IS NOT NULL)
			   OR SiteSeries IN (SELECT DISTINCT UserSiteUnit FROM s.Sample_Admin WHERE UserSiteUnit IS NOT NULL)
			   OR SiteSeries IN (SELECT DISTINCT BECSiteUnit FROM s.Sample_Admin WHERE BECSiteUnit IS NOT NULL)
			UNION
			SELECT rowid FROM (
				SELECT rowid FROM MasterSiteUnitList ORDER BY rowid LIMIT 8
			)
		);

		DELETE FROM USysTableOfLists
		WHERE rowid NOT IN (
			SELECT rowid FROM USysTableOfLists
			WHERE ListName LIKE '%Quality%'
			UNION
			SELECT rowid FROM (
				SELECT rowid FROM USysTableOfLists ORDER BY rowid LIMIT 10
			)
		);

		DELETE FROM USysSiteSeriesNames
		WHERE rowid NOT IN (SELECT rowid FROM USysSiteSeriesNames ORDER BY rowid LIMIT 10);

		DROP TABLE keep_codes;
	`

	// 2A. Compact VLists.db for the 3 active report test plots.
	vlistsCompact, err := vprotest.ExecTempSQLiteScript(tmpDir, "VLists_compact.db", family["VLists"], map[string]string{"s": sampleNoReportPath}, compactVListsSQL, true)
	if err != nil {
		return nil, err
	}

	// 2B. Compact VLists.db retaining 100% of species/attributes/units/quality lists referenced by ALL 52 Sample.db plots.
	vlistsAll52Compact, err := vprotest.ExecTempSQLiteScript(tmpDir, "VLists_all52_compact.db", family["VLists"], map[string]string{"s": sampleRawPath}, compactVListsSQL, true)
	if err != nil {
		return nil, err
	}

	// 3. Pre-seeded summaryVegetationServiceFixture templates.
	summaryVegSampleExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumveg_sample_ext.db", sampleNoReportSU, nil, `
		DELETE FROM Sample_Veg;
		INSERT INTO Sample_Veg(PlotNumber,Species,Cover1) VALUES('P1','X',10),('P2','X',20),('P3','X',5),('P2','S',2);
	`, false)
	if err != nil {
		return nil, err
	}
	summaryVegSampleInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumveg_sample_int.db", summaryVegSampleExt, nil, `
		CREATE TABLE Report_SU(PlotNumber TEXT,SiteUnit TEXT);
		INSERT INTO Report_SU VALUES('P1','A'),('P1','A'),('P2','A'),('P5','A'),('P3','B'),(NULL,'A'),('P9',NULL),('P6','Orphan');
	`, false)
	if err != nil {
		return nil, err
	}
	summaryVegExtSU, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumveg_ext_su.db", nil, nil, `
		CREATE TABLE Report_SU(PlotNumber TEXT,SiteUnit TEXT);
		INSERT INTO Report_SU VALUES('P1','A'),('P1','A'),('P2','A'),('P5','A'),('P3','B'),(NULL,'A'),('P9',NULL),('P6','Orphan');
	`, false)
	if err != nil {
		return nil, err
	}
	summaryVegVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumveg_vlists.db", vlistsCompact, nil, `
		DELETE FROM USysAllSpecs;
		INSERT INTO USysAllSpecs(Code,ScientificName,Lifeform,EnglishName,Codetype) VALUES('X','Alpha',1,'x','U'),('S','Excluded',2,'s','s');
	`, true)
	if err != nil {
		return nil, err
	}
	summaryVegVUser, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumveg_vuser.db", family["VUser"], nil, `
		DELETE FROM USysUserSpp;
	`, false)
	if err != nil {
		return nil, err
	}
	summaryVegVPro64, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumveg_vpro64.db", family["VPro64"], nil, `
		DELETE FROM LayerCode;
		INSERT INTO LayerCode(LayerText,Layer1234567,Layer) VALUES('1','1','A1'),('10','10',NULL);
	`, false)
	if err != nil {
		return nil, err
	}
	summaryVegGroupedVPro64, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumveg_grouped_vpro64.db", summaryVegVPro64, nil, `
		UPDATE LayerCode SET Strata='A',LayerCode='01' WHERE Layer1234567='1';
	`, false)
	if err != nil {
		return nil, err
	}

	// 4. Pre-seeded summaryEnvironmentalLifeformServiceFixture templates.
	var lifeVegInserts, lifeSpecsInserts, lifeFieldInserts strings.Builder
	for form := 1; form <= 13; form++ {
		arg := strconv.Itoa(form)
		spp := "LF" + arg
		fmt.Fprintf(&lifeVegInserts, "INSERT INTO Sample_Veg(PlotNumber,Species,Cover1) VALUES('P1','%s',1.25),('P2','%s',3.75);", spp, spp)
		fmt.Fprintf(&lifeSpecsInserts, "INSERT INTO USysAllSpecs(Code,ScientificName,Lifeform,EnglishName,Codetype) VALUES('%s','Lifeform %s',%s,'%s','U');", spp, arg, arg, spp)
		fmt.Fprintf(&lifeFieldInserts, "INSERT INTO USysShortVegSummaryFieldList VALUES(%s,'Calc','Lifeform %s',NULL,-1,'SVLifeformCover','%s');", arg, arg, arg)
	}
	lifeVegInserts.WriteString("INSERT INTO Sample_Veg(PlotNumber,Species,Cover1) VALUES('P3','LF1',0);")

	lifeEnvSQL := `
		DELETE FROM Sample_Env;
		INSERT INTO Sample_Env(PlotNumber,NutrientRegime) VALUES('P1','M'),('P2','N'),('P3',NULL);
		UPDATE Sample_Env
		SET SeepageDepth=1,RootingDepth=2,StandAge=3,Elevation=4,SlopeGradient=1.25,
		SubstrateDecWood=1.25,SubstrateBedRock=2.5,SubstrateRocks=4,
		SubstrateMineralSoil=5,SubstrateOrganicMatter=6,SubstrateWater=7,
		StrataCoverTree=8,StrataCoverShrub=9,StrataCoverHerb=10,StrataCoverMoss=11 WHERE PlotNumber='P1';
		UPDATE Sample_Env
		SET SeepageDepth=5,RootingDepth=6,StandAge=7,Elevation=8,SlopeGradient=5.75,
		SubstrateDecWood=5.75,SubstrateBedRock=2.5,SubstrateRocks=4,
		SubstrateMineralSoil=5,SubstrateOrganicMatter=6,SubstrateWater=7,
		StrataCoverTree=8,StrataCoverShrub=9,StrataCoverHerb=10,StrataCoverMoss=11 WHERE PlotNumber='P2';
		DELETE FROM Sample_Veg;
	` + lifeVegInserts.String()

	summaryLifeSampleExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumlife_sample_ext.db", summaryVegSampleExt, nil, lifeEnvSQL, false)
	if err != nil {
		return nil, err
	}
	summaryLifeSampleInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumlife_sample_int.db", summaryVegSampleInt, nil, lifeEnvSQL, false)
	if err != nil {
		return nil, err
	}
	summaryLifeVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumlife_vlists.db", summaryVegVLists, nil, `
		DELETE FROM USysAllSpecs;
	`+lifeSpecsInserts.String(), false)
	if err != nil {
		return nil, err
	}
	summaryLifeVPro64, err := vprotest.ExecTempSQLiteScript(tmpDir, "sumlife_vpro64.db", summaryVegVPro64, nil, `
		DROP TABLE IF EXISTS USysShortVegSummaryFieldList;
	`+strings.ReplaceAll(summaryFieldListTestSchema, "VPro64.", "")+`;
		INSERT INTO USysShortVegSummaryFieldList VALUES
		(0,'Env','n Plots',NULL,-1,'SVnPlots',NULL),
		(1,'Env','Nutrient','NutrientRegime',-1,'SVSnr',NULL),
		(-1,'Env','disabled',NULL,0,'unknown',NULL),
		(NULL,'Env','Seepage',NULL,-1,'SVSeepage',NULL),
		(2,'Env','Root',NULL,-1,'SVRootingDepth',NULL),
		(3,'Env','Age',NULL,-1,'SVStandAge',NULL),
		(4,'Env','Elevation',NULL,-1,'SVElevation',NULL),
		(5,'Env','Slope',NULL,-1,'SVSlope',NULL),
		(6,'Env','DecWood',NULL,-1,'SVSubstrate','DecWood'),
		(7,'Env','BedRock',NULL,-1,'SVSubstrate','BedRock'),
		(8,'Env','Rocks',NULL,-1,'SVSubstrate','Rocks'),
		(9,'Env','MineralSoil',NULL,-1,'SVSubstrate','MineralSoil'),
		(10,'Env','OrganicMatter',NULL,-1,'SVSubstrate','OrganicMatter'),
		(11,'Env','Water',NULL,-1,'SVSubstrate','Water'),
		(12,'Env','Tree',NULL,-1,'SVStrataCover','Tree'),
		(13,'Env','Shrub',NULL,-1,'SVStrataCover','Shrub'),
		(14,'Env','Herb',NULL,-1,'SVStrataCover','Herb'),
		(15,'Env','Moss',NULL,-1,'SVStrataCover','Moss');
	`+lifeFieldInserts.String(), false)
	if err != nil {
		return nil, err
	}

	// 5. Pre-seeded desktop workbook templates (references, grouped, constancy, common-first).
	// Note: MasterSiteUnitList's 2-column ancillary test schema is applied right after opening
	// SQLiteContext in vegreportStageSummaryWorkbook because startup validates the temporary
	// MasterSiteUnitList UNION view against VUser.UserSiteUnitList column count.
	summaryAncillaryVLists := summaryLifeVLists
	summaryRefVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_ref_vlists.db", summaryAncillaryVLists, nil, `
		UPDATE USysAllSpecs SET CombinedEnglishName='Guide:'||EnglishName;
		INSERT INTO USysAllSpecs(Code,ScientificName,Lifeform,EnglishName,Codetype,IsAttribute,CombinedEnglishName)
			VALUES('LF1','Removed',1,'Old attribute','U',-1,'Old guide');
		DROP TABLE IF EXISTS USysSppAttributeDescription;
		CREATE TABLE USysSppAttributeDescription(ShortName TEXT, Definition TEXT, IsAttribute INTEGER, Code TEXT);
		INSERT INTO USysSppAttributeDescription VALUES
			('LF1','=Definition_x0041_',0,'Ignored'),('LF1','=Definition_x0041_',-1,NULL),
			(NULL,'Not admitted',-1,'No fallback'),('ATTR',NULL,0,NULL);
	`, false)
	if err != nil {
		return nil, err
	}
	summaryRefVUser, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_ref_vuser.db", summaryVegVUser, nil, `
		INSERT INTO USysUserSpp(Code,ScientificName,LifeForm,EnglishName,Codetype)
			VALUES('LF1','Lifeform 1',1,'Personal','U');
	`, false)
	if err != nil {
		return nil, err
	}
	summaryGroupedVPro64, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_grouped_vpro64.db", summaryLifeVPro64, nil, `
		UPDATE LayerCode SET Strata='A',LayerCode='01' WHERE Layer1234567='1';
	`, false)
	if err != nil {
		return nil, err
	}
	const groupedVegSQL = `UPDATE Sample_Veg SET Cover1=0.5 WHERE PlotNumber='P3' AND Species='LF1';`
	summaryGroupedSampleInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_grouped_int.db", summaryLifeSampleInt, nil, groupedVegSQL, false)
	if err != nil {
		return nil, err
	}
	summaryGroupedSampleExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_grouped_ext.db", summaryLifeSampleExt, nil, groupedVegSQL, false)
	if err != nil {
		return nil, err
	}

	summaryConstancyVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_constancy_vlists.db", summaryRefVLists, nil, `
		INSERT INTO USysAllSpecs(Code,ScientificName,Lifeform,EnglishName,Codetype)
			VALUES('TWIN','Lifeform 2',2,'Twin','U'),('UNUSED','Unused wide master',2147483647,'Unused','U');
	`, false)
	if err != nil {
		return nil, err
	}
	const constancyVegSQL = `INSERT INTO Sample_Veg(PlotNumber,Species,Cover1) VALUES('P1','TWIN',1.25),('P2','TWIN',3.75);`
	summaryConstancyInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_constancy_int.db", summaryGroupedSampleInt, nil, constancyVegSQL, false)
	if err != nil {
		return nil, err
	}
	summaryConstancyExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_constancy_ext.db", summaryGroupedSampleExt, nil, constancyVegSQL, false)
	if err != nil {
		return nil, err
	}

	summaryCommonFirstVLists, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_commonfirst_vlists.db", summaryRefVLists, nil, `
		INSERT INTO USysAllSpecs(Code,ScientificName,Lifeform,EnglishName,Codetype,IsAttribute,CombinedEnglishName)
		VALUES('FIRSTX','Alpha',1,'Common','U',0,'Guide common'),
		('FIRSTY','Alpha',1,'Common','U',0,'Guide common'),
		('FIRSTE','Empty name',1,'','U',0,''),
		('FIRSTN','Null name',1,NULL,'U',0,NULL);
	`, false)
	if err != nil {
		return nil, err
	}
	const commonFirstVegSQL = `
		DELETE FROM Sample_Veg;
		INSERT INTO Sample_Veg(PlotNumber,Species,Cover1)
		VALUES('P1','FIRSTX',14),('P2','FIRSTX',28),('P2','FIRSTY',4),('P3','FIRSTX',5),
		('P3','FIRSTY',6),('P2','FIRSTX',1),('P1','FIRSTE',3),('P1','FIRSTN',2);
	`
	summaryCommonFirstInt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_commonfirst_int.db", summaryGroupedSampleInt, nil, commonFirstVegSQL, false)
	if err != nil {
		return nil, err
	}
	summaryCommonFirstExt, err := vprotest.ExecTempSQLiteScript(tmpDir, "sum_commonfirst_ext.db", summaryGroupedSampleExt, nil, commonFirstVegSQL, false)
	if err != nil {
		return nil, err
	}

	return &vegreportCachedDBSet{
		sampleNoReportSU:         sampleNoReportSU,
		sampleWithReportSU:       sampleWithReportSU,
		sampleKML:                sampleKML,
		externalReportSU:         externalReportSU,
		vlistsCompact:            vlistsCompact,
		vlistsAll52Compact:       vlistsAll52Compact,
		summaryVegSampleInt:      summaryVegSampleInt,
		summaryVegSampleExt:      summaryVegSampleExt,
		summaryVegExtSU:          summaryVegExtSU,
		summaryVegVLists:         summaryVegVLists,
		summaryVegVUser:          summaryVegVUser,
		summaryVegVPro64:         summaryVegVPro64,
		summaryVegGroupedVPro64:  summaryVegGroupedVPro64,
		summaryLifeSampleInt:     summaryLifeSampleInt,
		summaryLifeSampleExt:     summaryLifeSampleExt,
		summaryLifeVLists:        summaryLifeVLists,
		summaryLifeVPro64:        summaryLifeVPro64,
		summaryAncillaryVLists:   summaryAncillaryVLists,
		summaryRefVLists:         summaryRefVLists,
		summaryRefVUser:          summaryRefVUser,
		summaryGroupedVPro64:     summaryGroupedVPro64,
		summaryGroupedSampleInt:  summaryGroupedSampleInt,
		summaryGroupedSampleExt:  summaryGroupedSampleExt,
		summaryConstancyVLists:   summaryConstancyVLists,
		summaryConstancyInt:      summaryConstancyInt,
		summaryConstancyExt:      summaryConstancyExt,
		summaryCommonFirstVLists: summaryCommonFirstVLists,
		summaryCommonFirstInt:    summaryCommonFirstInt,
		summaryCommonFirstExt:    summaryCommonFirstExt,
	}, nil
}

func vegreportAll52ContextFixture(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := vegreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		FamilyOverrides: map[string][]byte{"VLists": tpl.vlistsAll52Compact},
	})
}

func vegreportReportServiceFixture(t *testing.T, external bool) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := vegreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.sampleWithReportSU
	var extSU []byte
	if external {
		sampleBytes = tpl.sampleNoReportSU
		extSU = tpl.externalReportSU
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{"VLists": tpl.vlistsCompact},
	})
}

func vegreportPrepareKMLContextFixture(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := vegreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     tpl.sampleKML,
		FamilyOverrides: map[string][]byte{"VLists": tpl.vlistsCompact},
	})
}

func vegreportSummaryVegetationContextFixture(t *testing.T, external bool) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := vegreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.summaryVegSampleInt
	var extSU []byte
	if external {
		sampleBytes = tpl.summaryVegSampleExt
		extSU = tpl.summaryVegExtSU
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{
			"VLists": tpl.summaryVegVLists,
			"VUser":  tpl.summaryVegVUser,
			"VPro64": tpl.summaryVegVPro64,
		},
	})
}

func vegreportSummaryVegetationGroupedContextFixture(t *testing.T, external bool) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := vegreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.summaryVegSampleInt
	var extSU []byte
	if external {
		sampleBytes = tpl.summaryVegSampleExt
		extSU = tpl.summaryVegExtSU
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{
			"VLists": tpl.summaryVegVLists,
			"VUser":  tpl.summaryVegVUser,
			"VPro64": tpl.summaryVegGroupedVPro64,
		},
	})
}

func vegreportSummaryLifeformContextFixture(t *testing.T, external bool) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := vegreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.summaryLifeSampleInt
	var extSU []byte
	if external {
		sampleBytes = tpl.summaryLifeSampleExt
		extSU = tpl.summaryVegExtSU
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{
			"VLists": tpl.summaryLifeVLists,
			"VUser":  tpl.summaryVegVUser,
			"VPro64": tpl.summaryLifeVPro64,
		},
	})
}

func buildSummaryWorkbookServiceFromContext(t *testing.T, contexts *vprocore.ContextService, fixedTime bool) *SummaryVegetationWorkbookService {
	t.Helper()
	report, err := NewSummaryVegetationService(contexts)
	if err != nil {
		t.Fatal(err)
	}
	env, err := NewSummaryVegetationEnvironmentalService(report)
	if err != nil {
		t.Fatal(err)
	}
	lifeform, err := NewSummaryVegetationEnvironmentalLifeformService(env)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewSummaryVegetationWorkbookService(lifeform)
	if err != nil {
		t.Fatal(err)
	}
	if fixedTime {
		service.now = func() time.Time { return time.Date(2026, 10, 17, 2, 0, 0, 0, time.UTC) }
	}
	return service
}

func vegreportStageSummaryWorkbook(t *testing.T, external bool, sampleInt, sampleExt, vlists, vuser, vpro64 []byte, fixedTime bool) (*SummaryVegetationWorkbookService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := vegreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := sampleInt
	var extSU []byte
	if external {
		sampleBytes = sampleExt
		extSU = tpl.summaryVegExtSU
	}
	contexts, state := vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{
			"VLists": vlists,
			"VUser":  vuser,
			"VPro64": vpro64,
		},
	})
	if fixedTime {
		vprotest.MutateContextFixture(t, contexts.Projects.Sqlite.Attachments["VLists"], `
			DROP TABLE IF EXISTS MasterSiteUnitList;
			CREATE TABLE MasterSiteUnitList(SiteSeries TEXT, SiteSeriesLongName TEXT);
			INSERT INTO MasterSiteUnitList VALUES('A','=Alpha_x0041_'),('A','=Alpha_x0041_'),('B',NULL),('unused','Retain');
			DROP TABLE IF EXISTS _table_metadata;
			CREATE TABLE _table_metadata(table_name TEXT, description TEXT);
			INSERT INTO _table_metadata VALUES('USysAllSpecs','fixture version');`)
	}
	return buildSummaryWorkbookServiceFromContext(t, contexts, fixedTime), state
}

var cachedVegetationWorkbookPreviewJSON = sync.OnceValues(func() ([]byte, error) {
	tpl, err := vegreportCachedDBSetOnce()
	if err != nil {
		return nil, err
	}
	family, err := vprotest.BaseFamilyBytes()
	if err != nil {
		return nil, err
	}
	family["VLists"] = tpl.vlistsCompact

	tmpRoot, err := os.MkdirTemp("", "vpro-vegreport-preview-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpRoot)

	data := filepath.Join(tmpRoot, "data")
	config := filepath.Join(tmpRoot, "config")
	for _, dir := range []string{
		config,
		filepath.Join(data, "projects"),
		filepath.Join(data, "database-family"),
		filepath.Join(data, "pictures"),
	} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(filepath.Join(data, "projects", "Sample.db"), tpl.sampleWithReportSU, 0600); err != nil {
		return nil, err
	}
	for name, bytes := range family {
		if err := os.WriteFile(filepath.Join(data, "database-family", name+".db"), bytes, 0600); err != nil {
			return nil, err
		}
	}
	preferences, err := vprocore.OpenDesktopConfig(data, config)
	if err != nil {
		return nil, err
	}
	projects, err := vprocore.NewSQLiteProjectService(data, config, preferences)
	if err != nil {
		return nil, err
	}
	defer func() { _ = projects.CloseSQLiteContext() }()
	plots, err := vprocore.NewPlotServiceWithPreferences(projects)
	if err != nil {
		return nil, err
	}
	service, err := vprocore.NewContextService(projects, plots)
	if err != nil {
		return nil, err
	}
	state, err := projects.GetState(context.Background())
	if err != nil {
		return nil, err
	}
	selection := vprotest.ContextSelection(state)
	selection.SU, selection.SUPath = "Report", state.ProjectPath
	next, err := service.SwitchContext(state.ContextID, selection)
	if err != nil {
		return nil, err
	}
	preview, err := PreviewLongVegetation(service, context.Background(), next.ContextID)
	if err != nil {
		return nil, errors.Join(err, projects.CloseSQLiteContext())
	}
	raw, err := json.Marshal(preview)
	if err != nil {
		return nil, err
	}
	return raw, nil
})
