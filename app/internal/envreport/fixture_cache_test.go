package envreport

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

type envreportCachedDBSet struct {
	vlistsCompact []byte
	subzoneSample []byte
	subzoneVPro64 []byte
}

var envreportCachedDBSetOnce = sync.OnceValues(buildEnvreportCachedDBSet)

func buildEnvreportCachedDBSet() (*envreportCachedDBSet, error) {
	tmpDir, err := os.MkdirTemp("", "vpro-envreport-template-*")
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

	// Compact VLists.db retaining 100% of species/attributes/units/quality lists referenced by ALL 52
	// Sample.db plots (including variant-stripped base codes, OldCode synonyms, and wire test codes
	// ABIEAMA/PSEUMEN) plus unjoined witness rows for drift and schema tests.
	vlistsCompact, err := vprotest.ExecTempSQLiteScript(tmpDir, "VLists_compact.db", family["VLists"], map[string]string{"s": samplePath}, `
		CREATE TEMP TABLE keep_codes AS
		SELECT DISTINCT UPPER(TRIM(Species)) AS code
		FROM s.Sample_Veg
		WHERE Species IS NOT NULL
		UNION
		SELECT DISTINCT UPPER(substr(TRIM(Species), 1, length(TRIM(Species)) - 1)) AS code
		FROM s.Sample_Veg
		WHERE Species IS NOT NULL AND length(TRIM(Species)) > 1
		UNION
		SELECT 'ABIEAMA'
		UNION
		SELECT 'PSEUMEN';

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
	`, true)
	if err != nil {
		return nil, err
	}

	subzoneSample, err := vprotest.ExecTempSQLiteScript(tmpDir, "Sample_subzone.db", sampleRaw, nil, `
		DELETE FROM Sample_Hierarchy;
		INSERT INTO Sample_Hierarchy(ID,Name,Parent,Level,Tag,Flag) VALUES
		(1,'Association Alpha',NULL,10,X'00FF',-1),(2,'Association Beta',NULL,10,NULL,0),
		(11,'AAAAAAAAA101',1,11,NULL,0),(12,'BBBBBBBBB102',1,11,NULL,0),(13,'AAAAAAAAA103',2,11,NULL,0);
	`, false)
	if err != nil {
		return nil, err
	}
	subzoneVPro64, err := vprotest.ExecTempSQLiteScript(tmpDir, "VPro64_subzone.db", family["VPro64"], nil, `
		DELETE FROM USysSubzoneMatrixLabels;
		INSERT INTO USysSubzoneMatrixLabels("BGC unit",Len,MyUnit) VALUES
		(NULL,1.125,'AAAAAAAAA1'),('',NULL,'BBBBBBBBB1'),(NULL,NULL,'ZZZZZZZZZ1');
	`, false)
	if err != nil {
		return nil, err
	}

	return &envreportCachedDBSet{
		vlistsCompact: vlistsCompact,
		subzoneSample: subzoneSample,
		subzoneVPro64: subzoneVPro64,
	}, nil
}

func envReportServiceFixture(t *testing.T, external bool) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := envreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes, extSUBytes, err := vprotest.ReportSUSampleBytes(external)
	if err != nil {
		t.Fatal(err)
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSUBytes,
		FamilyOverrides: map[string][]byte{"VLists": tpl.vlistsCompact},
	})
}

func envContextServiceFixture(t *testing.T) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	tpl, err := envreportCachedDBSetOnce()
	if err != nil {
		t.Fatal(err)
	}
	return vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		FamilyOverrides: map[string][]byte{"VLists": tpl.vlistsCompact},
	})
}
