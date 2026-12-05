package vprotest

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/resources"
	"go.yaml.in/yaml/v3"
)

type baseFixtureSeedSet struct {
	sampleRaw              []byte
	family                 map[string][]byte
	sampleWithReportSU     []byte
	externalReportSU       []byte
	sampleKML              []byte
	sampleChild            []byte
	sampleSoilTextInternal []byte
	sampleSoilTextExternal []byte
	baseConfigBytes        []byte
}

var cachedBaseSeedsOnce = sync.OnceValues(buildBaseFixtureSeedSet)

// ExecTempSQLiteScript materializes a seed SQLite file (or new file when seed == nil),
// runs query with journal_mode=DELETE and synchronous=OFF, optionally vacuums, and
// returns the resulting immutable SQLite bytes for sync.OnceValues test caches.
func ExecTempSQLiteScript(dir, name string, seed []byte, attach map[string]string, query string, vacuum bool) ([]byte, error) {
	dbPath := filepath.Join(dir, name)
	if seed != nil {
		if err := os.WriteFile(dbPath, seed, 0600); err != nil {
			return nil, err
		}
	}
	mode := "rw"
	if seed == nil {
		mode = "rwc"
	}
	db, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(dbPath, mode)+"&_journal_mode=DELETE&_synchronous=OFF")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for alias, path := range attach {
		if _, err := db.Exec(`ATTACH DATABASE ? AS `+vprocore.QuoteHeaderIdentifier(alias), path); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if _, err := db.Exec(query); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("%s exec: %w", name, err)
	}
	for alias := range attach {
		if _, err := db.Exec(`DETACH DATABASE ` + vprocore.QuoteHeaderIdentifier(alias)); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if vacuum {
		if _, err := db.Exec(`VACUUM`); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("%s vacuum: %w", name, err)
		}
	}
	if err := db.Close(); err != nil {
		return nil, err
	}
	return os.ReadFile(dbPath)
}

func buildBaseFixtureSeedSet() (*baseFixtureSeedSet, error) {
	tmpDir, err := os.MkdirTemp("", "vpro-vprotest-seeds-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	sampleRaw, err := vprocore.SampleFiles.ReadFile("resources/Sample.db")
	if err != nil {
		return nil, err
	}
	family := make(map[string][]byte, len(vprocore.DatabaseFamilySeeds)+1)
	for _, name := range []string{"VPro64", "VLists", "VUser", "VMetaData", "VMessageBoard", "VPics"} {
		data, err := vprocore.DatabaseFamilyFiles.ReadFile("resources/database-family/" + name + ".db")
		if err != nil {
			return nil, err
		}
		family[name] = data
	}

	const reportSUSQL = `CREATE TABLE Report_SU(PlotNumber TEXT,SiteUnit TEXT);
		INSERT INTO Report_SU VALUES('108050','  Unit ''quoted''  '),('missing','Orphan'),('108050x',NULL);`

	sampleWithReportSU, err := ExecTempSQLiteScript(tmpDir, "Sample_report_su.db", sampleRaw, nil, reportSUSQL, false)
	if err != nil {
		return nil, err
	}
	externalReportSU, err := ExecTempSQLiteScript(tmpDir, "external_report_su.db", nil, nil, reportSUSQL, false)
	if err != nil {
		return nil, err
	}
	sampleKML, err := ExecTempSQLiteScript(tmpDir, "Sample_kml.db", sampleRaw, nil, `
		UPDATE Sample_Env SET Longitude=123.25,Latitude=54.5,Zone=NULL
		WHERE Longitude IS NOT NULL AND Latitude IS NOT NULL;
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
	sampleSoilTextInternal, err := ExecTempSQLiteScript(tmpDir, "Sample_soil_text_int.db", sampleWithReportSU, nil, soilTextSQL, false)
	if err != nil {
		return nil, err
	}
	sampleSoilTextExternal, err := ExecTempSQLiteScript(tmpDir, "Sample_soil_text_ext.db", sampleRaw, nil, soilTextSQL, false)
	if err != nil {
		return nil, err
	}

	// Build canonical ChildFixture Sample.db (CHILD1, CHILD2 created via CreatePlot with Sample_Audit cleared).
	childRoot := filepath.Join(tmpDir, "child")
	if err := os.MkdirAll(filepath.Join(childRoot, "projects"), 0700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(childRoot, "projects", "Sample.db"), sampleRaw, 0600); err != nil {
		return nil, err
	}
	childProjects, err := vprocore.NewProjectServiceWithConfig(childRoot, childRoot)
	if err != nil {
		return nil, err
	}
	childService := vprocore.NewPlotService(childProjects)
	childService.SetCurrentUser("ChildTester")
	childDB, _, releaseChild, err := childService.GetActiveDB()
	if err != nil {
		return nil, err
	}
	childDB.SetMaxOpenConns(1)
	for _, plot := range []string{"CHILD1", "CHILD2"} {
		if err := childService.CreatePlot(vprocore.FS882Header{PlotNumber: plot}); err != nil {
			releaseChild()
			return nil, err
		}
	}
	if _, err := childDB.Exec(`DELETE FROM Sample_Audit`); err != nil {
		releaseChild()
		return nil, err
	}
	if _, err := childDB.Exec(`PRAGMA wal_checkpoint(TRUNCATE); PRAGMA journal_mode=DELETE`); err != nil {
		releaseChild()
		return nil, err
	}
	releaseChild()
	sampleChild, err := os.ReadFile(filepath.Join(childRoot, "projects", "Sample.db"))
	if err != nil {
		return nil, err
	}

	// Capture canonical post-startup config.yml once so per-test staging writes an
	// exact-match config.yml that passes OpenDesktopConfig & persistSQLiteContext
	// with zero redundant fsync rewrites.
	cfgData := filepath.Join(tmpDir, "cfg-data")
	cfgDir := filepath.Join(tmpDir, "cfg-dir")
	for _, dir := range []string{
		cfgDir,
		filepath.Join(cfgData, "projects"),
		filepath.Join(cfgData, "database-family"),
		filepath.Join(cfgData, "pictures"),
	} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(filepath.Join(cfgData, "projects", "Sample.db"), sampleRaw, 0600); err != nil {
		return nil, err
	}
	for name, data := range family {
		if err := os.WriteFile(filepath.Join(cfgData, "database-family", name+".db"), data, 0600); err != nil {
			return nil, err
		}
	}
	prefs, err := vprocore.OpenDesktopConfig(cfgData, cfgDir)
	if err != nil {
		return nil, err
	}
	projSvc, err := vprocore.NewSQLiteProjectService(cfgData, cfgDir, prefs)
	if err != nil {
		return nil, err
	}
	if err := projSvc.CloseSQLiteContext(); err != nil {
		return nil, err
	}
	baseConfigBytes, err := os.ReadFile(prefs.Path)
	if err != nil {
		return nil, err
	}

	return &baseFixtureSeedSet{
		sampleRaw:              sampleRaw,
		family:                 family,
		sampleWithReportSU:     sampleWithReportSU,
		externalReportSU:       externalReportSU,
		sampleKML:              sampleKML,
		sampleChild:            sampleChild,
		sampleSoilTextInternal: sampleSoilTextInternal,
		sampleSoilTextExternal: sampleSoilTextExternal,
		baseConfigBytes:        baseConfigBytes,
	}, nil
}

// BaseSampleBytes returns the immutable embedded Sample.db bytes.
func BaseSampleBytes() ([]byte, error) {
	tpl, err := cachedBaseSeedsOnce()
	if err != nil {
		return nil, err
	}
	return tpl.sampleRaw, nil
}

// BaseFamilyBytes returns a shallow copy of the embedded 6-file database-family bytes map.
func BaseFamilyBytes() (map[string][]byte, error) {
	tpl, err := cachedBaseSeedsOnce()
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(tpl.family))
	for k, v := range tpl.family {
		out[k] = v
	}
	return out, nil
}

// ReportSUSampleBytes returns the pre-built Sample.db and optional external Report_SU bytes.
func ReportSUSampleBytes(external bool) (sampleBytes, externalSUBytes []byte, err error) {
	tpl, err := cachedBaseSeedsOnce()
	if err != nil {
		return nil, nil, err
	}
	if external {
		return tpl.sampleRaw, tpl.externalReportSU, nil
	}
	return tpl.sampleWithReportSU, nil, nil
}

// StagedFixtureOptions customizes a fast, zero-fsync isolated SQLiteContext fixture.
type StagedFixtureOptions struct {
	SampleBytes         []byte
	ExternalProjectName string
	ExternalProjectData []byte
	SUName              string
	ExternalSUBytes     []byte
	FamilyOverrides     map[string][]byte
	AuditStrength       *int
	ProjectIDSource     *int
}

func renderStagedConfigYAML(baseBytes []byte, samplePath, projectPath, suName, suPath string, auditStrength, projectIDSource *int) ([]byte, error) {
	values, err := vprocore.DecodeConfig(baseBytes)
	if err != nil {
		return nil, err
	}
	current, err := vprocore.ConfigSection(values, "Current")
	if err != nil {
		return nil, err
	}
	current["CurrProject"] = "Sample"
	current["ProjectPath"] = projectPath
	current["HierarchyPath"] = samplePath
	if _, hasProfile := current["ProfilePath"]; hasProfile {
		current["ProfilePath"] = samplePath
	}
	if suName == "" {
		suName = "None"
	}
	current["CurrPlotlist"] = suName
	current["SUPath"] = suPath
	if projectIDSource != nil {
		current["ProjectIdSource"] = *projectIDSource
	}
	if auditStrength != nil {
		audit, err := vprocore.ConfigSection(values, "Audit")
		if err != nil {
			return nil, err
		}
		audit["AuditStrength"] = *auditStrength
	}
	return yaml.Marshal(values)
}

// StageSQLiteProjectService creates an isolated t.TempDir() workspace with all DBs and
// config.yml pre-staged via plain os.WriteFile (no fsync), then opens ProjectService normally.
func StageSQLiteProjectService(t *testing.T, opts StagedFixtureOptions) (*vprocore.ProjectService, *vprocore.DesktopConfig, string, string) {
	t.Helper()
	tpl, err := cachedBaseSeedsOnce()
	if err != nil {
		t.Fatal(err)
	}
	data, config := ConfigFixture(t)
	projectsDir := filepath.Join(data, "projects")
	familyDir := filepath.Join(data, "database-family")
	picturesDir := filepath.Join(data, "pictures")
	for _, dir := range []string{projectsDir, familyDir, picturesDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}

	sampleBytes := opts.SampleBytes
	if sampleBytes == nil {
		sampleBytes = tpl.sampleRaw
	}
	samplePath := filepath.Join(projectsDir, "Sample.db")
	if err := os.WriteFile(samplePath, sampleBytes, 0600); err != nil {
		t.Fatal(err)
	}
	projectPath := samplePath
	if opts.ExternalProjectName != "" {
		extDir := t.TempDir()
		projectPath = filepath.Join(extDir, opts.ExternalProjectName)
		extBytes := opts.ExternalProjectData
		if extBytes == nil {
			extBytes = sampleBytes
		}
		if err := os.WriteFile(projectPath, extBytes, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, raw := range tpl.family {
		if override, ok := opts.FamilyOverrides[name]; ok {
			raw = override
		}
		if err := os.WriteFile(filepath.Join(familyDir, name+".db"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}

	suName := opts.SUName
	if suName == "" {
		suName = "None"
	}
	suPath := ""
	if suName != "None" {
		if opts.ExternalSUBytes != nil {
			suPath = filepath.Join(t.TempDir(), "external.db")
			if err := os.WriteFile(suPath, opts.ExternalSUBytes, 0600); err != nil {
				t.Fatal(err)
			}
		} else {
			suPath = projectPath
		}
	}

	cfgBytes, err := renderStagedConfigYAML(tpl.baseConfigBytes, samplePath, projectPath, suName, suPath, opts.AuditStrength, opts.ProjectIDSource)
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
	service, err := vprocore.NewSQLiteProjectService(data, config, preferences)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSQLiteContext(); err != nil {
			t.Error(err)
		}
	})
	return service, preferences, data, config
}

// StageContextServiceFixture creates an isolated ContextService + initial ProjectState
// with pre-staged DBs and config.yml in a single SQLiteContext open.
func StageContextServiceFixture(t *testing.T, opts StagedFixtureOptions) (*vprocore.ContextService, vprocore.ProjectState) {
	t.Helper()
	projects, _, _, _ := StageSQLiteProjectService(t, opts)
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

func prestageProjectSampleDB(t *testing.T, root string, sampleBytes []byte) {
	t.Helper()
	projectsDir := filepath.Join(root, "projects")
	if err := os.MkdirAll(projectsDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectsDir, "Sample.db"), sampleBytes, 0600); err != nil {
		t.Fatal(err)
	}
}

// CapDefaultSQLiteParallelism bounds the implicit -parallel default on wide
// (>maxParallel core) hosts to avoid libsqlite3 global SQLITE_MUTEX_STATIC_MEM
// futex contention, while leaving explicit -parallel=N flags and 4-vCPU CI untouched.
func CapDefaultSQLiteParallelism(maxParallel int) {
	if maxParallel <= 0 || runtime.GOMAXPROCS(0) <= maxParallel {
		return
	}
	if !flag.Parsed() {
		flag.Parse()
	}
	explicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "test.parallel" {
			explicit = true
		}
	})
	if !explicit && flag.Lookup("test.parallel") != nil {
		_ = flag.Set("test.parallel", strconv.Itoa(maxParallel))
	}
}

var cachedSiviParentTablesOnce = sync.OnceValues(func() ([2]vprocore.ProjectMetadataTable, error) {
	path, err := filepath.Abs(resources.Path("resources", "Sample.db"))
	if err != nil {
		return [2]vprocore.ProjectMetadataTable{}, err
	}
	db, err := sqlutil.OpenSQLiteMode(path, "ro")
	if err != nil {
		return [2]vprocore.ProjectMetadataTable{}, err
	}
	defer db.Close()
	plot := "108050"
	env, err := vprocore.ReadSQLiteStorageRows(context.Background(), db, "main", "Sample_Env", "PlotNumber", &plot, "")
	if err != nil {
		return [2]vprocore.ProjectMetadataTable{}, err
	}
	admin, err := vprocore.ReadSQLiteStorageRows(context.Background(), db, "main", "Sample_Admin", "Plot", &plot, "")
	if err != nil {
		return [2]vprocore.ProjectMetadataTable{}, err
	}
	if len(env.Rows) != 1 || len(admin.Rows) != 1 {
		return [2]vprocore.ProjectMetadataTable{}, errors.New("source fixture requires one physical Env/Admin pair")
	}
	return [2]vprocore.ProjectMetadataTable{env, admin}, nil
})
