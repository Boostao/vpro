package spatial

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPortableSpatialAssetsDirAnd71kFlatGeobufPrealloc(t *testing.T) {
	tmpRoot := t.TempDir()
	fakeRepo := filepath.Join(tmpRoot, "vpro")
	if err := os.MkdirAll(fakeRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	legacySibling := filepath.Join(tmpRoot, strings.Join([]string{"spatial", "assets"}, "_"))
	if err := os.MkdirAll(legacySibling, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. When VPRO_SPATIAL_ASSETS_DIR is unset, neither sibling directories next to a repo
	// nor host home directories are auto-discovered.
	t.Setenv(SpatialAssetsEnvVar, "")
	t.Chdir(fakeRepo)

	if got := resolveSpatialAssetsDir(func(string) string { return "" }); got != "" {
		t.Fatalf("expected empty dir when %s is unset, got %q", SpatialAssetsEnvVar, got)
	}
	if got := ResolveDefaultSpatialAssetsDir(); got != "" {
		t.Fatalf("expected ResolveDefaultSpatialAssetsDir() == \"\" when %s is unset (must not auto-discover sibling or home directories), got %q", SpatialAssetsEnvVar, got)
	}
	for _, dir := range ResolveSpatialExtraDirs() {
		if dir == legacySibling {
			t.Fatalf("ResolveSpatialExtraDirs() must not auto-discover sibling directory %q", legacySibling)
		}
	}

	// 2. Explicit VPRO_SPATIAL_ASSETS_DIR (including filepath.SplitList) and configured dirs ARE honored in strict order.
	customAssetsA := filepath.Join(t.TempDir(), "custom_spatial_a")
	customAssetsB := filepath.Join(t.TempDir(), "custom_spatial_b")
	configuredAssets := filepath.Join(t.TempDir(), "configured_spatial")
	missingAssets := filepath.Join(t.TempDir(), "does_not_exist")
	for _, d := range []string{customAssetsA, customAssetsB, configuredAssets} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := resolveSpatialAssetsDir(func(k string) string {
		if k == SpatialAssetsEnvVar {
			return customAssetsA
		}
		return ""
	}); got != customAssetsA {
		t.Fatalf("expected %s override %q, got %q", SpatialAssetsEnvVar, customAssetsA, got)
	}

	envList := strings.Join([]string{missingAssets, customAssetsA, customAssetsB, customAssetsA}, string(filepath.ListSeparator))
	t.Setenv(SpatialAssetsEnvVar, envList)
	if got := ResolveDefaultSpatialAssetsDir(); got != customAssetsA {
		t.Fatalf("expected ResolveDefaultSpatialAssetsDir() to return first existing dir %q from SplitList, got %q", customAssetsA, got)
	}
	extraDirs := ResolveSpatialExtraDirs(configuredAssets, missingAssets, customAssetsA)
	if len(extraDirs) < 3 || extraDirs[0] != customAssetsA || extraDirs[1] != customAssetsB || extraDirs[2] != configuredAssets {
		t.Fatalf("unexpected ResolveSpatialExtraDirs() precedence order: got %v, want prefix [%q %q %q]", extraDirs, customAssetsA, customAssetsB, configuredAssets)
	}
	for _, d := range extraDirs {
		if d == legacySibling || d == missingAssets {
			t.Fatalf("ResolveSpatialExtraDirs() included disallowed or missing dir %q in %v", d, extraDirs)
		}
	}

	// 4. FlatGeobuf encoding of 71,567 plots must pre-size buffers (minimal heap allocs) and finish well under < 500 ms.
	const nPlots = 71567
	elev := 450.0
	slope := 12.5
	aspect := 180.0
	records := make([]SpatialPlotRecord, nPlots)
	for i := range nPlots {
		records[i] = SpatialPlotRecord{
			PlotNumber:  fmt.Sprintf("P%06d", i+1),
			Lat:         49.0 + float64(i%1000)*0.005,
			Lon:         -125.0 + float64(i/1000)*0.1,
			Elevation:   &elev,
			Slope:       &slope,
			Aspect:      &aspect,
			FieldBGC:    "CWHvm1",
			GISBGC:      "CWHvm1",
			BGCMismatch: false,
			SiteUnit:    "CWHvm1/01",
		}
	}

	var encoded []byte
	var encErr error
	t0 := time.Now()
	allocs := testing.AllocsPerRun(2, func() {
		encoded, encErr = EncodeSpatialPlotsFlatGeobuf("BECMaster_Plots", records)
	})
	dur := time.Since(t0) / 3 // Warmup + 2 measured runs
	if encErr != nil {
		t.Fatalf("EncodeSpatialPlotsFlatGeobuf(71,567): %v", encErr)
	}
	fgbBudget := 500 * time.Millisecond
	if os.Getenv("CI") == "true" {
		fgbBudget = 1500 * time.Millisecond
	}
	if dur > fgbBudget {
		t.Fatalf("EncodeSpatialPlotsFlatGeobuf(71,567) took %v, want <= %v", dur, fgbBudget)
	}
	if allocs > 50 {
		t.Fatalf("EncodeSpatialPlotsFlatGeobuf(71,567) allocated %.0f heap objects per call (want <= 50 via reusable builder + pre-sized output buffer)", allocs)
	}

	// Spot-check round-trip decoding of a small slice to confirm binary layout fidelity.
	_, _ = DecodeSpatialPlotsFlatGeobuf(encoded[:12+int(encoded[8])|int(encoded[9])<<8|int(encoded[10])<<16|int(encoded[11])<<24])
	sampleBytes, err := EncodeSpatialPlotsFlatGeobuf("Sample5", records[:5])
	if err != nil {
		t.Fatal(err)
	}
	decSample, err := DecodeSpatialPlotsFlatGeobuf(sampleBytes)
	if err != nil || len(decSample) != 5 || decSample[0].PlotNumber != "P000001" || decSample[4].PlotNumber != "P000005" {
		t.Fatalf("FlatGeobuf round-trip mismatch after prealloc refactor: %+v (%v)", decSample, err)
	}
}
