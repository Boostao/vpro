package spatial

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestClientAcceptsGzipRFC9110QWeights(t *testing.T) {
	t.Parallel()
	cases := []struct {
		header string
		want   bool
	}{
		{"", false},
		{"   ", false},
		{"identity", false},
		{"br, zstd", false},
		{"gzip", true},
		{"GZIP", true},
		{"x-gzip", true},
		{"deflate, gzip, br", true},
		{"gzip;q=0", false},
		{"gzip;q=0.0", false},
		{"gzip;q=0.00", false},
		{"gzip;q=0.000", false},
		{"gzip; q = 0.0", false},
		{"x-gzip;q=0.00", false},
		{"gzip;q=0.5", true},
		{"gzip;q=0.001", true},
		{"gzip;q=1", true},
		{"gzip;q=1.0", true},
		{"gzip;q=0, *", false},
		{"gzip;q=0.0, *;q=1.0", false},
		{"*", true},
		{"*;q=0.5", true},
		{"*;q=0", false},
		{"*;q=0.0", false},
		{"deflate, *;q=0", false},
		{"gzip;q=invalid", false},
		{"gzip;q=-0.5", false},
		{"gzip;q=1.5", false},
	}
	for _, tc := range cases {
		if got := ClientAcceptsGzip(tc.header); got != tc.want {
			t.Errorf("ClientAcceptsGzip(%q) = %v, want %v", tc.header, got, tc.want)
		}
	}
}

func TestServePMTilesVectorTileContentNegotiationAndCacheControl(t *testing.T) {
	t.Parallel()

	// 1. Embedded overview archive (bc-overview.pmtiles, Prince George at z=5 -> x=5, y=10)
	// Must ALWAYS return must-revalidate (never immutable), even if ?v= is present.
	for _, rawURL := range []string{
		"/maps/bc-overview/5/5/10.pbf",
		"/maps/bc-overview/5/5/10.pbf?v=20261213",
	} {
		reqGz := httptest.NewRequest(http.MethodGet, rawURL, nil)
		reqGz.Header.Set("Accept-Encoding", "gzip")
		recGz := httptest.NewRecorder()
		ServePMTilesVectorTile(recGz, reqGz, "bc-overview", 5, 5, 10, "", nil)
		if recGz.Code != http.StatusOK {
			t.Fatalf("GET %s (gzip) status=%d", rawURL, recGz.Code)
		}
		cc := recGz.Header().Get("Cache-Control")
		if cc != "public, max-age=3600, must-revalidate" || strings.Contains(cc, "immutable") {
			t.Fatalf("embedded-overview %s Cache-Control=%q, want must-revalidate (not immutable)", rawURL, cc)
		}
		if !strings.Contains(recGz.Header().Get("Vary"), "Accept-Encoding") {
			t.Fatalf("embedded-overview %s missing Vary: Accept-Encoding, got %q", rawURL, recGz.Header().Get("Vary"))
		}
		if recGz.Header().Get("Content-Encoding") != "gzip" || !IsGzipPayload(recGz.Body.Bytes()) {
			t.Fatalf("embedded-overview %s expected gzip body + header, got ce=%q len=%d", rawURL, recGz.Header().Get("Content-Encoding"), recGz.Body.Len())
		}
		if recGz.Header().Get("Content-Type") != "application/x-protobuf" {
			t.Fatalf("embedded-overview %s Content-Type=%q, want application/x-protobuf", rawURL, recGz.Header().Get("Content-Type"))
		}

		// Non-gzip clients receive decompressed MVT payload, Vary: Accept-Encoding, and no Content-Encoding header.
		for _, ae := range []string{"", "identity", "gzip;q=0", "gzip;q=0.0", "gzip;q=0.00", "*;q=0"} {
			reqPlain := httptest.NewRequest(http.MethodGet, rawURL, nil)
			if ae != "" {
				reqPlain.Header.Set("Accept-Encoding", ae)
			}
			recPlain := httptest.NewRecorder()
			ServePMTilesVectorTile(recPlain, reqPlain, "bc-overview", 5, 5, 10, "", nil)
			if recPlain.Code != http.StatusOK {
				t.Fatalf("GET %s (AE=%q) status=%d", rawURL, ae, recPlain.Code)
			}
			if recPlain.Header().Get("Content-Encoding") != "" {
				t.Fatalf("GET %s (AE=%q) must omit Content-Encoding, got %q", rawURL, ae, recPlain.Header().Get("Content-Encoding"))
			}
			if !strings.Contains(recPlain.Header().Get("Vary"), "Accept-Encoding") {
				t.Fatalf("GET %s (AE=%q) missing Vary: Accept-Encoding", rawURL, ae)
			}
			if IsGzipPayload(recPlain.Body.Bytes()) {
				t.Fatalf("GET %s (AE=%q) returned raw gzip bytes to non-gzip client", rawURL, ae)
			}
			if _, err := decodeMVTTile(recPlain.Body.Bytes()); err != nil {
				t.Fatalf("GET %s (AE=%q) decompressed body is not valid MVT: %v", rawURL, ae, err)
			}
		}
	}

	// 2. Non-overview disk archive: unversioned -> must-revalidate; versioned (?v=...) -> immutable; 304 works.
	rawTile := encodeSyntheticMVTTile([]syntheticMVTLayer{
		{
			name:   "bgc",
			extent: 4096,
			features: []syntheticMVTFeature{
				{
					id:         1,
					x0:         0,
					y0:         0,
					x1:         4096,
					y1:         4096,
					properties: map[string]string{"MAP_LABEL": "SBSmk1", "ZONE": "SBS"},
				},
			},
		},
	})
	tileID := ZXYToPMTilesHilbertID(6, 10, 20)
	archiveBytes, err := buildSyntheticPMTilesV3(6, 10, `{"name":"bc-bgc-v13.pmtiles"}`, []syntheticPMTilePayload{
		{tileID: tileID, rawMVT: rawTile},
	})
	if err != nil {
		t.Fatalf("buildSyntheticPMTilesV3: %v", err)
	}
	mapsDir := t.TempDir()
	diskPath := filepath.Join(mapsDir, PMTilesBGCArchiveName)
	if err := os.WriteFile(diskPath, archiveBytes, 0o644); err != nil {
		t.Fatalf("write synthetic archive: %v", err)
	}

	// 2a. Missing ?v= (and blank ?v=) -> must-revalidate (NOT immutable)
	for _, u := range []string{"/maps/bc-bgc-v13/6/10/20.pbf", "/maps/bc-bgc-v13/6/10/20.pbf?v=%20"} {
		req := httptest.NewRequest(http.MethodGet, u, nil)
		req.Header.Set("Accept-Encoding", "gzip;q=0.5")
		rec := httptest.NewRecorder()
		ServePMTilesVectorTile(rec, req, "bc-bgc-v13", 6, 10, 20, "", []string{mapsDir})
		if rec.Code != http.StatusOK {
			t.Fatalf("disk unversioned %s status=%d", u, rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "public, max-age=3600, must-revalidate" {
			t.Fatalf("disk unversioned %s Cache-Control=%q, want must-revalidate", u, rec.Header().Get("Cache-Control"))
		}
		if rec.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
			t.Fatalf("disk unversioned %s expected gzip + Vary, got ce=%q vary=%q", u, rec.Header().Get("Content-Encoding"), rec.Header().Get("Vary"))
		}
	}

	// 2b. Non-overview + ?v= -> immutable; non-gzip client receives exact decompressed MVT; 304 Not Modified works
	reqVerGz := httptest.NewRequest(http.MethodGet, "/maps/bc-bgc-v13/6/10/20.pbf?v=v13-2026", nil)
	reqVerGz.Header.Set("Accept-Encoding", "gzip")
	recVerGz := httptest.NewRecorder()
	ServePMTilesVectorTile(recVerGz, reqVerGz, "bc-bgc-v13", 6, 10, 20, "", []string{mapsDir})
	if recVerGz.Code != http.StatusOK {
		t.Fatalf("disk versioned gzip status=%d", recVerGz.Code)
	}
	if recVerGz.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("disk versioned Cache-Control=%q, want immutable", recVerGz.Header().Get("Cache-Control"))
	}
	if recVerGz.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(recVerGz.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("disk versioned gzip headers unexpected: %+v", recVerGz.Header())
	}
	etag := recVerGz.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected non-empty ETag on versioned disk tile")
	}

	reqVerPlain := httptest.NewRequest(http.MethodGet, "/maps/bc-bgc-v13/6/10/20.pbf?v=v13-2026", nil)
	recVerPlain := httptest.NewRecorder()
	ServePMTilesVectorTile(recVerPlain, reqVerPlain, "bc-bgc-v13", 6, 10, 20, "", []string{mapsDir})
	if recVerPlain.Code != http.StatusOK || recVerPlain.Header().Get("Content-Encoding") != "" ||
		!strings.Contains(recVerPlain.Header().Get("Vary"), "Accept-Encoding") ||
		!bytes.Equal(recVerPlain.Body.Bytes(), rawTile) {
		t.Fatalf("disk versioned non-gzip mismatch: code=%d headers=%+v len=%d", recVerPlain.Code, recVerPlain.Header(), recVerPlain.Body.Len())
	}

	req304 := httptest.NewRequest(http.MethodGet, "/maps/bc-bgc-v13/6/10/20.pbf?v=v13-2026", nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	ServePMTilesVectorTile(rec304, req304, "bc-bgc-v13", 6, 10, 20, "", []string{mapsDir})
	if rec304.Code != http.StatusNotModified || !strings.Contains(rec304.Header().Get("Vary"), "Accept-Encoding") ||
		rec304.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("304 Not Modified mismatch: code=%d headers=%+v", rec304.Code, rec304.Header())
	}

	// 3. Unsupported tile compression (3 = Brotli, 4 = Zstd) must NEVER leak raw compressed bytes without Content-Encoding.
	for _, comp := range []struct {
		code byte
		name string
	}{
		{3, "brotli-test.pmtiles"},
		{4, "zstd-test.pmtiles"},
	} {
		mutated := append([]byte(nil), archiveBytes...)
		mutated[98] = comp.code
		compPath := filepath.Join(mapsDir, comp.name)
		if err := os.WriteFile(compPath, mutated, 0o644); err != nil {
			t.Fatalf("write %s: %v", comp.name, err)
		}
		req := httptest.NewRequest(http.MethodGet, "/maps/"+strings.TrimSuffix(comp.name, ".pmtiles")+"/6/10/20.pbf", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		ServePMTilesVectorTile(rec, req, strings.TrimSuffix(comp.name, ".pmtiles"), 6, 10, 20, "", []string{mapsDir})
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("compression=%d expected HTTP 500 instead of corrupted tile, got %d (ce=%q)", comp.code, rec.Code, rec.Header().Get("Content-Encoding"))
		}
	}
}

func TestPMTilesAttributorConcurrentSuggestSetCacheAndCloseRace(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")
	dataDir := t.TempDir()

	const lat, lon = 53.9171, -122.7497
	tx10, ty10, _, _ := LatLonToWebMercatorTile(lat, lon, 10, 4096)
	tileZ10 := makeSyntheticBGCLiveTile(t, "SBSmk1", true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fmt.Sprintf("/tiles/10/%d/%d.pbf", tx10, ty10) {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(tileZ10)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(dataDir, srv.URL+"/tiles/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()

	if _, _, err := cache.GetOrFetchTile(context.Background(), 10, int(tx10), int(ty10)); err != nil {
		t.Fatalf("seed z10 tile: %v", err)
	}
	srv.Close()

	attr := NewPMTilesAttributor(dataDir)
	defer attr.Close()

	// Warm diskBGCDB once before racing readers against SetBGCTileCache and Close.
	if sug, err := attr.SuggestSpatialAttributes(lat, lon); err != nil || sug == nil {
		t.Fatalf("initial SuggestSpatialAttributes failed: sug=%+v err=%v", sug, err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				sug, sErr := attr.SuggestSpatialAttributes(lat, lon)
				if sErr != nil || sug == nil {
					t.Errorf("concurrent SuggestSpatialAttributes error: sug=%+v err=%v", sug, sErr)
					return
				}
			}
		}()
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 30; i++ {
			if i%2 == 0 {
				attr.SetBGCTileCache(cache)
			} else {
				attr.SetBGCTileCache(nil)
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			_ = attr.Close()
		}
	}()

	wg.Wait()
}
