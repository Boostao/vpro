package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type sharedDevSampleFixture struct {
	rootDir     string
	snapshotDir string
	refFiles    map[string][]byte
	defaultSrv  *WebServer
}

var (
	sharedDevFixtureMu  sync.Mutex
	sharedDevFixtureVal *sharedDevSampleFixture
	sharedDevFixtureErr error
	sharedDevFixtureRun bool
)

func TestMain(m *testing.M) {
	code := m.Run()
	sharedDevFixtureMu.Lock()
	f := sharedDevFixtureVal
	sharedDevFixtureVal = nil
	sharedDevFixtureMu.Unlock()
	if f != nil {
		if f.defaultSrv != nil {
			f.defaultSrv.Close()
		}
		if f.rootDir != "" {
			_ = os.RemoveAll(f.rootDir)
		}
	}
	os.Exit(code)
}

func getSharedDevSampleFixture() (*sharedDevSampleFixture, error) {
	sharedDevFixtureMu.Lock()
	defer sharedDevFixtureMu.Unlock()
	if sharedDevFixtureRun {
		return sharedDevFixtureVal, sharedDevFixtureErr
	}
	sharedDevFixtureRun = true

	rootDir, err := os.MkdirTemp("", "vpro-web-shared-dev-*")
	if err != nil {
		sharedDevFixtureErr = err
		return nil, err
	}
	exportDir := filepath.Join(rootDir, "export")
	pmtilesDir := filepath.Join(rootDir, "pmtiles")
	if err := os.MkdirAll(pmtilesDir, 0o750); err != nil {
		_ = os.RemoveAll(rootDir)
		sharedDevFixtureErr = err
		return nil, err
	}

	// Provision once via the real DevSample=true, DataDir="" path, then persist
	// manifest.json inside the read-only dev-sample root so isolated custom-config
	// servers load via LoadVerifiedSnapshot without re-extracting 8.6 MB DBs.
	srv, err := NewWebServer(context.Background(), WebConfig{
		Env:               "dev",
		ListenAddr:        ":0",
		InternalAddr:      "127.0.0.1:0",
		DevSample:         true,
		PMTilesDir:        pmtilesDir,
		ExportDir:         exportDir,
		ExportConcurrency: 8,
		ExportTimeout:     defaultExportTimeout,
		RConcurrency:      2,
		RTimeout:          60 * time.Second,
		PoolSlots:         6,
		MaxPools:          16,
		CacheMaxMB:        32,
	})
	if err != nil {
		_ = os.RemoveAll(rootDir)
		sharedDevFixtureErr = err
		return nil, err
	}

	snap := srv.currentSnapshot()
	manifestBytes, err := json.Marshal(snap.Manifest)
	if err != nil {
		srv.Close()
		_ = os.RemoveAll(rootDir)
		sharedDevFixtureErr = err
		return nil, err
	}
	manifestPath := filepath.Join(snap.ResolvedRoot, snapshotManifestFilename)
	if err := os.WriteFile(manifestPath, manifestBytes, 0o444); err != nil {
		srv.Close()
		_ = os.RemoveAll(rootDir)
		sharedDevFixtureErr = err
		return nil, err
	}

	// Snapshot the pre-extracted read-only reference catalog files so custom
	// test servers can stage exportDir/ref-catalogs without per-test fsyncs.
	refRoot := filepath.Join(exportDir, "ref-catalogs")
	refFiles := map[string][]byte{}
	if err := filepath.WalkDir(refRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(refRoot, p)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		refFiles[rel] = raw
		return nil
	}); err != nil {
		srv.Close()
		_ = os.RemoveAll(rootDir)
		sharedDevFixtureErr = err
		return nil, err
	}

	sharedDevFixtureVal = &sharedDevSampleFixture{
		rootDir:     rootDir,
		snapshotDir: snap.ResolvedRoot,
		refFiles:    refFiles,
		defaultSrv:  srv,
	}
	return sharedDevFixtureVal, nil
}

func sharedTestDevSampleServer(t *testing.T) *WebServer {
	t.Helper()
	f, err := getSharedDevSampleFixture()
	if err != nil {
		t.Fatalf("shared dev-sample server init failed: %v", err)
	}
	return f.defaultSrv
}

func stageSharedRefCatalogs(t *testing.T, exportDir string, refFiles map[string][]byte) {
	t.Helper()
	refRoot := filepath.Join(exportDir, "ref-catalogs")
	for rel, raw := range refFiles {
		dst := filepath.Join(refRoot, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			t.Fatalf("mkdir ref-catalogs %q: %v", rel, err)
		}
		if err := os.WriteFile(dst, raw, 0o600); err != nil {
			t.Fatalf("stage ref-catalogs %q: %v", rel, err)
		}
	}
}
