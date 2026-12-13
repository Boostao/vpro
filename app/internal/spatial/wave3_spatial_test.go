package spatial

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/boostao/vpro/app/internal/testfixtures"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
	"github.com/boostao/vpro/app/resources"
)

type syntheticBenchmarkSpec struct {
	city           string
	lat            float64
	lon            float64
	bgcProps       map[string]string
	ecosectionProp map[string]string
	districtProps  map[string]string
}

var syntheticSpatialBenchmarks = []syntheticBenchmarkSpec{
	{
		city: "Prince George",
		lat:  53.9171,
		lon:  -122.7497,
		bgcProps: map[string]string{
			"BGC_LABEL": "SBS mk 1",
			"MAP_LABEL": "SBSmk1",
			"ZONE":      "SBS",
			"SUBZONE":   "mk",
			"VARIANT":   "1",
			"PHASE":     "",
			"ZONE_NAME": "Sub-Boreal Spruce",
		},
		ecosectionProp: map[string]string{
			"ECOSECTION_CODE":       "NUL",
			"ECOSECTION_NAME":       "Nechako Upland",
			"PARENT_ECOREGION_CODE": "FAP",
		},
		districtProps: map[string]string{
			"REGION_ORG_UNIT": "ROM",
			"ORG_UNIT":        "DPG",
			"DISTRICT_NAME":   "Prince George Natural Resource District",
		},
	},
	{
		city: "Victoria",
		lat:  48.4284,
		lon:  -123.3656,
		bgcProps: map[string]string{
			"BGC_LABEL": "CDF mm",
			"MAP_LABEL": "CDFmm",
			"ZONE":      "CDF",
			"SUBZONE":   "mm",
			"VARIANT":   "",
			"PHASE":     "",
			"ZONE_NAME": "Coastal Douglas-fir",
		},
		ecosectionProp: map[string]string{
			"ECOSECTION_CODE":       "NAL",
			"ECOSECTION_NAME":       "Nanaimo Lowland",
			"PARENT_ECOREGION_CODE": "EVI",
		},
		districtProps: map[string]string{
			"REGION_ORG_UNIT": "RWC",
			"ORG_UNIT":        "DSI",
			"DISTRICT_NAME":   "South Island Natural Resource District",
		},
	},
	{
		city: "Smithers",
		lat:  54.7804,
		lon:  -127.1743,
		bgcProps: map[string]string{
			"BGC_LABEL": "SBS dk",
			"MAP_LABEL": "SBSdk",
			"ZONE":      "SBS",
			"SUBZONE":   "dk",
			"VARIANT":   "",
			"PHASE":     "",
			"ZONE_NAME": "Sub-Boreal Spruce",
		},
		ecosectionProp: map[string]string{
			"ECOSECTION_CODE":       "BUB",
			"ECOSECTION_NAME":       "Bulkley Basin",
			"PARENT_ECOREGION_CODE": "FAP",
		},
		districtProps: map[string]string{
			"REGION_ORG_UNIT": "RSK",
			"ORG_UNIT":        "DSS",
			"DISTRICT_NAME":   "Skeena Stikine Natural Resource District",
		},
	},
}

type syntheticMVTFeature struct {
	id         uint64
	x0, y0     int64
	x1, y1     int64
	properties map[string]string
}

type syntheticMVTLayer struct {
	name     string
	extent   uint32
	features []syntheticMVTFeature
}

type syntheticPMTilePayload struct {
	tileID uint64
	rawMVT []byte
}

func gzipDeterministicBytes(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	zw.Header.ModTime = time.Time{}
	zw.Header.OS = 255
	if _, err := zw.Write(raw); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func appendProtoBytesField(dst []byte, fieldNum uint64, payload []byte) []byte {
	dst = binary.AppendUvarint(dst, (fieldNum<<3)|2)
	dst = binary.AppendUvarint(dst, uint64(len(payload)))
	return append(dst, payload...)
}

func appendProtoVarintField(dst []byte, fieldNum uint64, v uint64) []byte {
	dst = binary.AppendUvarint(dst, fieldNum<<3)
	return binary.AppendUvarint(dst, v)
}

func appendProtoPackedUint32Field(dst []byte, fieldNum uint64, vals []uint32) []byte {
	var packed []byte
	for _, v := range vals {
		packed = binary.AppendUvarint(packed, uint64(v))
	}
	return appendProtoBytesField(dst, fieldNum, packed)
}

func encodeMVTZigZag(v int64) uint32 {
	return uint32((v << 1) ^ (v >> 63))
}

func encodeSyntheticMVTTile(layers []syntheticMVTLayer) []byte {
	var tileBuf []byte
	for _, layer := range layers {
		if len(layer.features) == 0 {
			continue
		}
		extent := layer.extent
		if extent == 0 {
			extent = 4096
		}
		var keys []string
		keyIdx := make(map[string]uint32)
		var values []string
		valIdx := make(map[string]uint32)

		var rawFeatures [][]byte
		for _, feat := range layer.features {
			propKeys := make([]string, 0, len(feat.properties))
			for k := range feat.properties {
				propKeys = append(propKeys, k)
			}
			sort.Strings(propKeys)

			tags := make([]uint32, 0, len(propKeys)*2)
			for _, k := range propKeys {
				v := feat.properties[k]
				ki, ok := keyIdx[k]
				if !ok {
					ki = uint32(len(keys))
					keys = append(keys, k)
					keyIdx[k] = ki
				}
				vi, ok := valIdx[v]
				if !ok {
					vi = uint32(len(values))
					values = append(values, v)
					valIdx[v] = vi
				}
				tags = append(tags, ki, vi)
			}

			geom := []uint32{
				(1 << 3) | 1, encodeMVTZigZag(feat.x0), encodeMVTZigZag(feat.y0), // MoveTo(1)
				(3 << 3) | 2, // LineTo(3)
				encodeMVTZigZag(feat.x1 - feat.x0), encodeMVTZigZag(0),
				encodeMVTZigZag(0), encodeMVTZigZag(feat.y1 - feat.y0),
				encodeMVTZigZag(feat.x0 - feat.x1), encodeMVTZigZag(0),
				(1 << 3) | 7, // ClosePath(1)
			}

			var fb []byte
			fb = appendProtoVarintField(fb, 1, feat.id)
			fb = appendProtoPackedUint32Field(fb, 2, tags)
			fb = appendProtoVarintField(fb, 3, 3) // POLYGON
			fb = appendProtoPackedUint32Field(fb, 4, geom)
			rawFeatures = append(rawFeatures, fb)
		}

		var lb []byte
		lb = appendProtoVarintField(lb, 15, 2) // MVT v2.1
		lb = appendProtoBytesField(lb, 1, []byte(layer.name))
		for _, fb := range rawFeatures {
			lb = appendProtoBytesField(lb, 2, fb)
		}
		for _, k := range keys {
			lb = appendProtoBytesField(lb, 3, []byte(k))
		}
		for _, v := range values {
			vb := appendProtoBytesField(nil, 1, []byte(v))
			lb = appendProtoBytesField(lb, 4, vb)
		}
		lb = appendProtoVarintField(lb, 5, uint64(extent))

		tileBuf = appendProtoBytesField(tileBuf, 3, lb)
	}
	return tileBuf
}

func projectSyntheticBoxToTile(lat, lon, halfDeg float64, z int, tx, ty uint64, extent uint32) (x0, y0, x1, y1 int64) {
	n := float64(uint64(1) << uint(z))
	ext := float64(extent)
	toX := func(ln float64) float64 {
		return ((ln+180.0)/360.0*n - float64(tx)) * ext
	}
	toY := func(lt float64) float64 {
		rad := lt * math.Pi / 180.0
		return ((1.0-math.Asinh(math.Tan(rad))/math.Pi)/2.0*n - float64(ty)) * ext
	}
	clamp := func(v float64) int64 {
		iv := int64(math.Round(v))
		if iv < 0 {
			return 0
		}
		if iv > int64(extent) {
			return int64(extent)
		}
		return iv
	}
	return clamp(math.Floor(toX(lon - halfDeg))),
		clamp(math.Floor(toY(lat + halfDeg))),
		clamp(math.Ceil(toX(lon + halfDeg))),
		clamp(math.Ceil(toY(lat - halfDeg)))
}

func buildSyntheticPMTilesV3(minZoom, maxZoom uint8, metadataJSON string, tiles []syntheticPMTilePayload) ([]byte, error) {
	sortedTiles := append([]syntheticPMTilePayload(nil), tiles...)
	sort.Slice(sortedTiles, func(i, j int) bool {
		return sortedTiles[i].tileID < sortedTiles[j].tileID
	})

	entries := make([]pmtilesDirEntry, 0, len(sortedTiles))
	var tileData bytes.Buffer
	for _, tp := range sortedTiles {
		compTile, err := gzipDeterministicBytes(tp.rawMVT)
		if err != nil {
			return nil, err
		}
		entries = append(entries, pmtilesDirEntry{
			tileID:    tp.tileID,
			offset:    uint64(tileData.Len()),
			length:    uint32(len(compTile)),
			runLength: 1,
		})
		tileData.Write(compTile)
	}

	var rawDir []byte
	rawDir = binary.AppendUvarint(rawDir, uint64(len(entries)))
	var prevID uint64
	for i, e := range entries {
		delta := e.tileID
		if i > 0 {
			delta = e.tileID - prevID
		}
		rawDir = binary.AppendUvarint(rawDir, delta)
		prevID = e.tileID
	}
	for _, e := range entries {
		rawDir = binary.AppendUvarint(rawDir, uint64(e.runLength))
	}
	for _, e := range entries {
		rawDir = binary.AppendUvarint(rawDir, uint64(e.length))
	}
	for i, e := range entries {
		if i > 0 && e.offset == entries[i-1].offset+uint64(entries[i-1].length) {
			rawDir = binary.AppendUvarint(rawDir, 0)
		} else {
			rawDir = binary.AppendUvarint(rawDir, e.offset+1)
		}
	}

	compDir, err := gzipDeterministicBytes(rawDir)
	if err != nil {
		return nil, err
	}
	compMeta, err := gzipDeterministicBytes([]byte(metadataJSON))
	if err != nil {
		return nil, err
	}

	rootOff := uint64(127)
	rootLen := uint64(len(compDir))
	metaOff := rootOff + rootLen
	metaLen := uint64(len(compMeta))
	leafOff := metaOff + metaLen
	leafLen := uint64(0)
	dataOff := leafOff
	dataLen := uint64(tileData.Len())

	var hdr [127]byte
	copy(hdr[0:7], "PMTiles")
	hdr[7] = 3
	binary.LittleEndian.PutUint64(hdr[8:16], rootOff)
	binary.LittleEndian.PutUint64(hdr[16:24], rootLen)
	binary.LittleEndian.PutUint64(hdr[24:32], metaOff)
	binary.LittleEndian.PutUint64(hdr[32:40], metaLen)
	binary.LittleEndian.PutUint64(hdr[40:48], leafOff)
	binary.LittleEndian.PutUint64(hdr[48:56], leafLen)
	binary.LittleEndian.PutUint64(hdr[56:64], dataOff)
	binary.LittleEndian.PutUint64(hdr[64:72], dataLen)
	binary.LittleEndian.PutUint64(hdr[72:80], uint64(len(entries)))
	binary.LittleEndian.PutUint64(hdr[80:88], uint64(len(entries)))
	binary.LittleEndian.PutUint64(hdr[88:96], uint64(len(entries)))
	hdr[96] = 1 // clustered
	hdr[97] = 2 // internalCompression = gzip
	hdr[98] = 2 // tileCompression = gzip
	hdr[99] = 1 // tileType = MVT
	hdr[100] = minZoom
	hdr[101] = maxZoom
	putInt32LE := func(dst []byte, v int32) {
		binary.LittleEndian.PutUint32(dst, uint32(v))
	}
	putInt32LE(hdr[102:106], -1390632040)
	putInt32LE(hdr[106:110], 483000000)
	putInt32LE(hdr[110:114], -1140541370)
	putInt32LE(hdr[114:118], 600047790)
	hdr[118] = 6
	putInt32LE(hdr[119:123], -1230000000)
	putInt32LE(hdr[123:127], 530000000)

	out := make([]byte, 0, 127+len(compDir)+len(compMeta)+tileData.Len())
	out = append(out, hdr[:]...)
	out = append(out, compDir...)
	out = append(out, compMeta...)
	out = append(out, tileData.Bytes()...)
	return out, nil
}

func buildSyntheticTestPMTilesFixtures() (bgcArchive, adminArchive []byte, err error) {
	const (
		minZ    = 3
		maxZ    = 10
		extent  = uint32(4096)
		halfDeg = 0.04
	)

	type tileKey struct {
		z      int
		tx, ty uint64
	}
	type tileBucket struct {
		tileID       uint64
		bgcFeatures  []syntheticMVTFeature
		ecoFeatures  []syntheticMVTFeature
		distFeatures []syntheticMVTFeature
	}

	buckets := make(map[tileKey]*tileBucket)
	var keys []tileKey
	for z := minZ; z <= maxZ; z++ {
		for idx, bm := range syntheticSpatialBenchmarks {
			tx, ty, _, _ := LatLonToWebMercatorTile(bm.lat, bm.lon, z, extent)
			tk := tileKey{z: z, tx: tx, ty: ty}
			b, ok := buckets[tk]
			if !ok {
				b = &tileBucket{tileID: ZXYToPMTilesHilbertID(z, tx, ty)}
				buckets[tk] = b
				keys = append(keys, tk)
			}
			x0, y0, x1, y1 := projectSyntheticBoxToTile(bm.lat, bm.lon, halfDeg, z, tx, ty, extent)
			featID := uint64(idx + 1)
			b.bgcFeatures = append(b.bgcFeatures, syntheticMVTFeature{
				id: featID, x0: x0, y0: y0, x1: x1, y1: y1, properties: bm.bgcProps,
			})
			b.ecoFeatures = append(b.ecoFeatures, syntheticMVTFeature{
				id: featID, x0: x0, y0: y0, x1: x1, y1: y1, properties: bm.ecosectionProp,
			})
			b.distFeatures = append(b.distFeatures, syntheticMVTFeature{
				id: featID, x0: x0, y0: y0, x1: x1, y1: y1, properties: bm.districtProps,
			})
		}
	}

	bgcTiles := make([]syntheticPMTilePayload, 0, len(keys))
	adminTiles := make([]syntheticPMTilePayload, 0, len(keys))
	for _, tk := range keys {
		b := buckets[tk]
		bgcTiles = append(bgcTiles, syntheticPMTilePayload{
			tileID: b.tileID,
			rawMVT: encodeSyntheticMVTTile([]syntheticMVTLayer{
				{name: "bgc", extent: extent, features: b.bgcFeatures},
			}),
		})
		adminTiles = append(adminTiles, syntheticPMTilePayload{
			tileID: b.tileID,
			rawMVT: encodeSyntheticMVTTile([]syntheticMVTLayer{
				{name: "ecosections", extent: extent, features: b.ecoFeatures},
				{name: "nr_districts", extent: extent, features: b.distFeatures},
			}),
		})
	}

	const bgcMeta = `{"name":"bc-bgc-v13.pmtiles","description":"Synthetic z3..z10 BC BGC v13 test fixture","format":"pbf","type":"overlay","version":"2","vector_layers":[{"id":"bgc","minzoom":3,"maxzoom":10,"fields":{"BGC_LABEL":"String","MAP_LABEL":"String","PHASE":"String","SUBZONE":"String","VARIANT":"String","ZONE":"String","ZONE_NAME":"String"}}]}`
	const adminMeta = `{"name":"bc-admin-ecosections-districts.pmtiles","description":"Synthetic z3..z10 BC ecosections and natural resource districts test fixture","format":"pbf","type":"overlay","version":"2","vector_layers":[{"id":"ecosections","minzoom":3,"maxzoom":10,"fields":{"ECOSECTION_CODE":"String","ECOSECTION_NAME":"String","PARENT_ECOREGION_CODE":"String"}},{"id":"nr_districts","minzoom":3,"maxzoom":10,"fields":{"DISTRICT_NAME":"String","ORG_UNIT":"String","REGION_ORG_UNIT":"String"}}]}`

	bgcArchive, err = buildSyntheticPMTilesV3(minZ, maxZ, bgcMeta, bgcTiles)
	if err != nil {
		return nil, nil, err
	}
	adminArchive, err = buildSyntheticPMTilesV3(minZ, maxZ, adminMeta, adminTiles)
	if err != nil {
		return nil, nil, err
	}
	return bgcArchive, adminArchive, nil
}

func TestSyntheticPMTilesFixturesDeterministicRoundTrip(t *testing.T) {
	bgc1, admin1, err := buildSyntheticTestPMTilesFixtures()
	if err != nil {
		t.Fatalf("buildSyntheticTestPMTilesFixtures (pass 1): %v", err)
	}
	bgc2, admin2, err := buildSyntheticTestPMTilesFixtures()
	if err != nil {
		t.Fatalf("buildSyntheticTestPMTilesFixtures (pass 2): %v", err)
	}
	if !bytes.Equal(bgc1, bgc2) || !bytes.Equal(admin1, admin2) {
		t.Fatalf("synthetic PMTiles builder is not deterministic across runs")
	}
	totalBytes := len(bgc1) + len(admin1)
	if totalBytes >= 25*1024 {
		t.Fatalf("synthetic PMTiles test fixtures total %d bytes, want < 25600 bytes", totalBytes)
	}
	if len(bgc1) <= 1024 || len(admin1) <= 1024 {
		t.Fatalf("synthetic PMTiles test fixtures unexpectedly tiny: bgc=%d admin=%d", len(bgc1), len(admin1))
	}

	bgcPath := filepath.Join("testdata", PMTilesBGCArchiveName)
	adminPath := filepath.Join("testdata", PMTilesAdminArchiveName)
	if os.Getenv("VPRO_REGENERATE_SPATIAL_TESTDATA") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bgcPath, bgc1, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(adminPath, admin1, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	diskBGC, err := os.ReadFile(bgcPath)
	if err != nil {
		t.Fatalf("read committed %s: %v", bgcPath, err)
	}
	diskAdmin, err := os.ReadFile(adminPath)
	if err != nil {
		t.Fatalf("read committed %s: %v", adminPath, err)
	}
	if !bytes.Equal(diskBGC, bgc1) {
		t.Fatalf("committed %s drifted from deterministic Go builder (run with VPRO_REGENERATE_SPATIAL_TESTDATA=1 to regenerate)", bgcPath)
	}
	if !bytes.Equal(diskAdmin, admin1) {
		t.Fatalf("committed %s drifted from deterministic Go builder (run with VPRO_REGENERATE_SPATIAL_TESTDATA=1 to regenerate)", adminPath)
	}

	for _, tc := range []struct {
		name string
		path string
	}{
		{PMTilesBGCArchiveName, bgcPath},
		{PMTilesAdminArchiveName, adminPath},
	} {
		_, _, minZ, maxZ, vErr := validatePMTilesArchiveFile(tc.path)
		if vErr != nil {
			t.Fatalf("validatePMTilesArchiveFile(%s): %v", tc.name, vErr)
		}
		if minZ != 3 || maxZ != 10 {
			t.Fatalf("%s zoom range = z%d..z%d, want z3..z10", tc.name, minZ, maxZ)
		}
	}

	// Verify z3..z10 tile decoding and exact point-in-polygon at every zoom level.
	bgcRdr, err := openPMTilesReaderFromFile(bgcPath)
	if err != nil {
		t.Fatalf("openPMTilesReaderFromFile(%s): %v", bgcPath, err)
	}
	defer bgcRdr.Close()
	adminRdr, err := openPMTilesReaderFromFile(adminPath)
	if err != nil {
		t.Fatalf("openPMTilesReaderFromFile(%s): %v", adminPath, err)
	}
	defer adminRdr.Close()

	for z := 3; z <= 10; z++ {
		for _, bm := range syntheticSpatialBenchmarks {
			tx, ty, px, py := LatLonToWebMercatorTile(bm.lat, bm.lon, z, 4096)
			tileID := ZXYToPMTilesHilbertID(z, tx, ty)

			bgcLayers, ok, err := bgcRdr.getDecodedTileByID(tileID)
			if err != nil || !ok || bgcLayers["bgc"] == nil {
				t.Fatalf("z=%d %s missing bgc tile: ok=%v err=%v", z, bm.city, ok, err)
			}
			matchedBGC := false
			for _, feat := range bgcLayers["bgc"].features {
				if PointInMVTPolygonRings(px, py, feat.rings) && stringProp(feat.properties, "MAP_LABEL") == bm.bgcProps["MAP_LABEL"] {
					matchedBGC = true
					break
				}
			}
			if !matchedBGC {
				t.Fatalf("z=%d %s point (%.1f, %.1f) did not hit expected bgc polygon %s", z, bm.city, px, py, bm.bgcProps["MAP_LABEL"])
			}

			adminLayers, ok, err := adminRdr.getDecodedTileByID(tileID)
			if err != nil || !ok || adminLayers["ecosections"] == nil || adminLayers["nr_districts"] == nil {
				t.Fatalf("z=%d %s missing admin layers: ok=%v err=%v", z, bm.city, ok, err)
			}
			matchedEco := false
			for _, feat := range adminLayers["ecosections"].features {
				if PointInMVTPolygonRings(px, py, feat.rings) && stringProp(feat.properties, "ECOSECTION_CODE") == bm.ecosectionProp["ECOSECTION_CODE"] {
					matchedEco = true
					break
				}
			}
			if !matchedEco {
				t.Fatalf("z=%d %s point did not hit expected ecosection %s", z, bm.city, bm.ecosectionProp["ECOSECTION_CODE"])
			}
			matchedDist := false
			for _, feat := range adminLayers["nr_districts"].features {
				if PointInMVTPolygonRings(px, py, feat.rings) && stringProp(feat.properties, "ORG_UNIT") == bm.districtProps["ORG_UNIT"] {
					matchedDist = true
					break
				}
			}
			if !matchedDist {
				t.Fatalf("z=%d %s point did not hit expected nr_district %s", z, bm.city, bm.districtProps["ORG_UNIT"])
			}
		}
	}
}

func TestWave3PMTilesHTTPByteRangeAndManifest(t *testing.T) {
	fallbackHit := false
	fallback := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallbackHit = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("asset-ok"))
	})

	// Fresh-install handler (no dataDir or extraDirs -> falls back to embedded bc-overview.pmtiles)
	freshHandler := NewPMTilesAssetHandler(fallback, "")

	// 1. HEAD request returns exact Content-Length and Accept-Ranges: bytes
	headReq := httptest.NewRequest(http.MethodHead, "/maps/bc-overview.pmtiles", nil)
	headRec := httptest.NewRecorder()
	freshHandler.ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusOK {
		t.Fatalf("HEAD status = %d, want 200", headRec.Code)
	}
	wantLen := fmt.Sprintf("%d", len(resources.BCOverviewPMTiles))
	if got := headRec.Header().Get("Content-Length"); got != wantLen {
		t.Fatalf("HEAD Content-Length = %q, want %q", got, wantLen)
	}
	if got := headRec.Header().Get("Accept-Ranges"); got != "bytes" {
		t.Fatalf("HEAD Accept-Ranges = %q, want bytes", got)
	}
	if got := headRec.Header().Get("Content-Type"); got != PMTilesContentType {
		t.Fatalf("HEAD Content-Type = %q, want %q", got, PMTilesContentType)
	}
	if headRec.Body.Len() != 0 {
		t.Fatalf("HEAD body len = %d, want 0", headRec.Body.Len())
	}

	// 2. GET with Range: bytes=0-126 returns 206 Partial Content with PMTiles v3 magic
	rangeReq := httptest.NewRequest(http.MethodGet, "/maps/bc-overview.pmtiles", nil)
	rangeReq.Header.Set("Range", "bytes=0-126")
	rangeRec := httptest.NewRecorder()
	freshHandler.ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent {
		t.Fatalf("GET Range status = %d, want 206", rangeRec.Code)
	}
	wantContentRange := fmt.Sprintf("bytes 0-126/%d", len(resources.BCOverviewPMTiles))
	if got := rangeRec.Header().Get("Content-Range"); got != wantContentRange {
		t.Fatalf("Content-Range = %q, want %q", got, wantContentRange)
	}
	body := rangeRec.Body.Bytes()
	if len(body) != 127 || string(body[:7]) != "PMTiles" || body[7] != 3 {
		t.Fatalf("unexpected 127-byte PMTiles header slice: len=%d magic=%q", len(body), body[:8])
	}

	// 3. Fresh install fallback for bc-bgc-v13.pmtiles + /maps/manifest.json
	bgcFallbackReq := httptest.NewRequest(http.MethodGet, "/maps/bc-bgc-v13.pmtiles", nil)
	bgcFallbackReq.Header.Set("Range", "bytes=0-15")
	bgcFallbackRec := httptest.NewRecorder()
	freshHandler.ServeHTTP(bgcFallbackRec, bgcFallbackReq)
	if bgcFallbackRec.Code != http.StatusPartialContent || bgcFallbackRec.Header().Get("X-VPro-PMTiles-Source") != "embedded-overview" {
		t.Fatalf("expected embedded-overview fallback on fresh install, got code=%d src=%q", bgcFallbackRec.Code, bgcFallbackRec.Header().Get("X-VPro-PMTiles-Source"))
	}

	manReq := httptest.NewRequest(http.MethodGet, "/maps/manifest.json", nil)
	manRec := httptest.NewRecorder()
	freshHandler.ServeHTTP(manRec, manReq)
	if manRec.Code != http.StatusOK {
		t.Fatalf("manifest status = %d, want 200", manRec.Code)
	}
	var freshManifest PMTilesManifest
	if err := json.Unmarshal(manRec.Body.Bytes(), &freshManifest); err != nil {
		t.Fatalf("unmarshal fresh manifest: %v", err)
	}
	if !freshManifest.Archives[PMTilesBGCArchiveName].FallbackOverview || freshManifest.Archives[PMTilesOverviewArchiveName].MaxZoom != 6 {
		t.Fatalf("unexpected fresh manifest: %+v", freshManifest)
	}

	// 4. Hermetic full-res extraDir serving using committed synthetic z3..z10 testdata fixtures (never skipped)
	testdataDir := filepath.Join("testdata")
	fullHandler := NewPMTilesAssetHandler(fallback, "", testdataDir)
	for _, archiveName := range []string{PMTilesBGCArchiveName, PMTilesAdminArchiveName} {
		fullReq := httptest.NewRequest(http.MethodGet, "/maps/"+archiveName, nil)
		fullReq.Header.Set("Range", "bytes=0-126")
		fullRec := httptest.NewRecorder()
		fullHandler.ServeHTTP(fullRec, fullReq)
		if fullRec.Code != http.StatusPartialContent || fullRec.Header().Get("X-VPro-PMTiles-Source") != "extraDir" {
			t.Fatalf("%s: expected extraDir full-res PMTiles 206, got code=%d src=%q", archiveName, fullRec.Code, fullRec.Header().Get("X-VPro-PMTiles-Source"))
		}
		hdrSlice := fullRec.Body.Bytes()
		if len(hdrSlice) != 127 || string(hdrSlice[:7]) != "PMTiles" || hdrSlice[7] != 3 {
			t.Fatalf("%s: unexpected 127-byte PMTiles header slice: len=%d", archiveName, len(hdrSlice))
		}
		if hdrSlice[100] != 3 || hdrSlice[101] != 10 {
			t.Fatalf("%s: expected z3..z10 in PMTiles header, got z%d..z%d", archiveName, hdrSlice[100], hdrSlice[101])
		}
	}

	fullManReq := httptest.NewRequest(http.MethodGet, "/maps/manifest.json", nil)
	fullManRec := httptest.NewRecorder()
	fullHandler.ServeHTTP(fullManRec, fullManReq)
	if fullManRec.Code != http.StatusOK {
		t.Fatalf("full manifest status = %d, want 200", fullManRec.Code)
	}
	var fullManifest PMTilesManifest
	if err := json.Unmarshal(fullManRec.Body.Bytes(), &fullManifest); err != nil {
		t.Fatalf("unmarshal full manifest: %v", err)
	}
	for _, archiveName := range []string{PMTilesBGCArchiveName, PMTilesAdminArchiveName} {
		st := fullManifest.Archives[archiveName]
		if !st.Available || !st.FullResolution || st.FallbackOverview || st.Source != "extraDir" || st.MinZoom != 3 || st.MaxZoom != 10 {
			t.Fatalf("unexpected full manifest status for %s: %+v", archiveName, st)
		}
	}

	// 5. Reject path traversal & invalid basenames
	for _, badPath := range []string{
		"/maps/../Sample.db",
		"/maps/%2e%2e/Sample.db",
		"/maps/nested/bc-overview.pmtiles",
		"/maps/evil.txt",
	} {
		req := httptest.NewRequest(http.MethodGet, badPath, nil)
		rec := httptest.NewRecorder()
		freshHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Fatalf("traversal path %q was not rejected: got %d", badPath, rec.Code)
		}
	}

	// 6. Non-map route delegates to fallback asset handler
	appReq := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	appRec := httptest.NewRecorder()
	freshHandler.ServeHTTP(appRec, appReq)
	if !fallbackHit || appRec.Code != http.StatusOK {
		t.Fatalf("fallback handler was not invoked for /index.html")
	}
}

func TestWave3NAD83GeodesyAndBCGSMapSheets(t *testing.T) {
	cases := []struct {
		name     string
		lat, lon float64
		wantZone int
		wantMap  string
	}{
		{"Vancouver Downtown", 49.26, -123.12, 10, "092G025"},
		{"Bowron 093H015", 53.15, -121.10, 10, "093H015"},
		{"Prince George", 53.9171, -122.7497, 10, "093G097"},
		{"Victoria", 48.4284, -123.3656, 10, "092B044"},
		{"Smithers", 54.7804, -127.1743, 9, "093L075"},
		{"Atlin Zone 8", 59.5775, -133.6953, 8, "104N052"},
		{"Cranbrook Zone 11", 49.5097, -115.7666, 11, "082G052"},
		{"Yukon Border Zone 7", 60.05, -139.50, 7, "115B003"},
	}

	for _, tc := range cases {
		z, e, n, err := ProjectNAD83LatLonToUTM(tc.lat, tc.lon)
		if err != nil {
			t.Fatalf("%s forward UTM error: %v", tc.name, err)
		}
		if z != tc.wantZone {
			t.Fatalf("%s zone = %d, want %d", tc.name, z, tc.wantZone)
		}
		rtLat, rtLon, err := ProjectNAD83UTMToLatLon(z, e, n)
		if err != nil {
			t.Fatalf("%s inverse UTM error: %v", tc.name, err)
		}
		errMeters := EllipsoidalDistanceNAD83(tc.lat, tc.lon, rtLat, rtLon)
		if errMeters >= 0.01 {
			t.Fatalf("%s round-trip error = %.6f m (want < 0.01 m)", tc.name, errMeters)
		}
		gotSheet := ComputeBCGSMapSheet(tc.lat, tc.lon)
		if gotSheet != tc.wantMap {
			t.Fatalf("%s ComputeBCGSMapSheet = %q, want %q", tc.name, gotSheet, tc.wantMap)
		}
	}

	// Positive-West longitude normalization & UTM divergence detection
	lat := 53.9171
	unsignedLon := 122.7497
	_, exactE, exactN, _ := ProjectNAD83LatLonToUTM(lat, -unsignedLon)
	zStr := "10"
	acc := 25
	cleanEval := EvaluatePlotGeodesy(PlotGeodesyInput{
		Latitude:         &lat,
		Longitude:        &unsignedLon,
		UTMZone:          &zStr,
		UTMEasting:       &exactE,
		UTMNorthing:      &exactN,
		LocationAccuracy: &acc,
	})
	if !cleanEval.LongitudeSignFlipped || cleanEval.NormalizedLon == nil || math.Abs(*cleanEval.NormalizedLon - -122.7497) > 1e-6 {
		t.Fatalf("expected positive-West longitude normalization, got %+v", cleanEval)
	}
	if cleanEval.DivergenceFlagged || cleanEval.DivergenceMeters == nil || *cleanEval.DivergenceMeters > 0.1 {
		t.Fatalf("expected <0.1m divergence for matching UTM, got %+v", cleanEval)
	}

	shiftedEast := exactE + 185.0
	divEval := EvaluatePlotGeodesy(PlotGeodesyInput{
		Latitude:         &lat,
		Longitude:        &unsignedLon,
		UTMZone:          &zStr,
		UTMEasting:       &shiftedEast,
		UTMNorthing:      &exactN,
		LocationAccuracy: &acc,
	})
	if !divEval.DivergenceFlagged || divEval.DivergenceMeters == nil || *divEval.DivergenceMeters < 150.0 {
		t.Fatalf("expected flagged >150m UTM divergence, got %+v", divEval)
	}
}

func TestWave3SuggestSpatialAttributesFullResAndEmbeddedOverview(t *testing.T) {
	// Hermetically test BOTH embedded-overview-z6 and full-res-z10 attributors on every run.
	testdataDir := filepath.Join("testdata")
	attributors := []struct {
		label         string
		attr          *PMTilesAttributor
		expectFullRes bool
	}{
		{"embedded-overview-z6", NewPMTilesAttributor(""), false},
		{"full-res-z10", NewPMTilesAttributor("", testdataDir), true},
	}
	defer func() {
		for _, a := range attributors {
			_ = a.attr.Close()
		}
	}()

	for _, a := range attributors {
		for _, bm := range syntheticSpatialBenchmarks {
			sug, err := a.attr.SuggestSpatialAttributes(bm.lat, bm.lon)
			if err != nil {
				t.Fatalf("[%s] %s SuggestSpatialAttributes error: %v", a.label, bm.city, err)
			}
			wantZone := bm.bgcProps["ZONE"]
			if sug.Zone != wantZone {
				t.Fatalf("[%s] %s Zone = %q (GISBGC=%q), want %q", a.label, bm.city, sug.Zone, sug.GISBGC, wantZone)
			}
			if sug.GISBGC == "" || sug.Ecosection == "" || len(sug.FSRegionDistrict) != 7 || !strings.Contains(sug.FSRegionDistrict, ".") {
				t.Fatalf("[%s] %s incomplete admin/BGC suggestion: %+v", a.label, bm.city, sug)
			}
			if sug.ProvinceStateTerritory != "BC" || sug.ExpectedElevationMaxM == nil {
				t.Fatalf("[%s] %s expected Province=BC and elevation bounds, got %+v", a.label, bm.city, sug)
			}
			if a.expectFullRes {
				wantDistrict := bm.districtProps["REGION_ORG_UNIT"] + "." + bm.districtProps["ORG_UNIT"]
				if sug.BGCZoom != 10 || sug.BGCSource != PMTilesBGCArchiveName {
					t.Fatalf("[%s] %s expected BGCZoom=10 BGCSource=%q, got zoom=%d src=%q", a.label, bm.city, PMTilesBGCArchiveName, sug.BGCZoom, sug.BGCSource)
				}
				if sug.AdminZoom != 10 || sug.AdminSource != PMTilesAdminArchiveName {
					t.Fatalf("[%s] %s expected AdminZoom=10 AdminSource=%q, got zoom=%d src=%q", a.label, bm.city, PMTilesAdminArchiveName, sug.AdminZoom, sug.AdminSource)
				}
				if sug.GISBGC != bm.bgcProps["MAP_LABEL"] || sug.BGCLabel != bm.bgcProps["BGC_LABEL"] || sug.SubZone != bm.bgcProps["SUBZONE"] || sug.Variant != bm.bgcProps["VARIANT"] || sug.ZoneName != bm.bgcProps["ZONE_NAME"] {
					t.Fatalf("[%s] %s BGC attributes mismatch: got %+v", a.label, bm.city, sug)
				}
				if sug.Ecosection != bm.ecosectionProp["ECOSECTION_CODE"] || sug.FSRegionDistrict != wantDistrict {
					t.Fatalf("[%s] %s admin attributes mismatch: got eco=%q dist=%q, want eco=%q dist=%q", a.label, bm.city, sug.Ecosection, sug.FSRegionDistrict, bm.ecosectionProp["ECOSECTION_CODE"], wantDistrict)
				}
			} else {
				if sug.BGCZoom <= 0 || sug.BGCZoom > 6 || sug.BGCSource != PMTilesOverviewArchiveName {
					t.Fatalf("[%s] %s expected embedded overview BGC z<=6 src=%q, got zoom=%d src=%q", a.label, bm.city, PMTilesOverviewArchiveName, sug.BGCZoom, sug.BGCSource)
				}
				if sug.AdminZoom <= 0 || sug.AdminZoom > 6 || sug.AdminSource != PMTilesOverviewArchiveName {
					t.Fatalf("[%s] %s expected embedded overview Admin z<=6 src=%q, got zoom=%d src=%q", a.label, bm.city, PMTilesOverviewArchiveName, sug.AdminZoom, sug.AdminSource)
				}
			}
		}
	}
}

func TestWave3FlatGeobufWorkbenchAuditStampAndAOIToSU(t *testing.T) {
	contexts, state := vprotest.ContextServiceFixture(t)

	// Seed clean BC coordinates on literal leading-zero plot '00337' (Prince George) and '108050' (Victoria)
	vprotest.MutateContextFixture(t, state.ProjectPath, `
		UPDATE Sample_Env SET Latitude = 53.9171, Longitude = 122.7497, Zone = 'ICH', SubZone = 'vk2', Ecosection = NULL, FSRegionDistrict = NULL, NtsMapSheet = NULL, UTMZone = NULL, UTMEasting = NULL, UTMNorthing = NULL WHERE PlotNumber = '00337';
		UPDATE Sample_Admin SET GIS_BGC = NULL, GIS_BGC_VER = NULL WHERE Plot = '00337';
		UPDATE Sample_Env SET Latitude = 48.4284, Longitude = -123.3656, Zone = 'CDF', SubZone = 'mm', Elevation = 45 WHERE PlotNumber = '108050';
		UPDATE Sample_Admin SET GIS_BGC = NULL, GIS_BGC_VER = NULL WHERE Plot = '108050';
	`)

	ctx := context.Background()
	testdataDir := filepath.Join("testdata")
	extraDirs := []string{testdataDir}
	attr := NewPMTilesAttributor("", testdataDir)
	defer attr.Close()

	// 1. Workbench GeoArrow Payload
	payload, err := GetSpatialWorkbenchPayload(ctx, contexts, state.ContextID, "", extraDirs, attr)
	if err != nil {
		t.Fatalf("GetSpatialWorkbenchPayload: %v", err)
	}
	if payload.PlottableCount < 2 || payload.GeoArrow.Count != payload.PlottableCount {
		t.Fatalf("unexpected GeoArrow count: %+v", payload)
	}

	// 2. Binary OGC FlatGeobuf v3 round-trip
	fgbBytes, err := GetSpatialPlotsFlatGeobuf(ctx, contexts, state.ContextID, attr)
	if err != nil {
		t.Fatalf("GetSpatialPlotsFlatGeobuf: %v", err)
	}
	if len(fgbBytes) < 32 || !bytes.Equal(fgbBytes[:8], FlatGeobufMagicV3[:]) {
		t.Fatalf("invalid FlatGeobuf v3 header bytes: %x", fgbBytes[:min(8, len(fgbBytes))])
	}
	decoded, err := DecodeSpatialPlotsFlatGeobuf(fgbBytes)
	if err != nil {
		t.Fatalf("DecodeSpatialPlotsFlatGeobuf: %v", err)
	}
	if len(decoded) != payload.PlottableCount {
		t.Fatalf("decoded FlatGeobuf count = %d, want %d", len(decoded), payload.PlottableCount)
	}
	var found00337 *SpatialPlotRecord
	for i := range decoded {
		if decoded[i].PlotNumber == "00337" {
			found00337 = &decoded[i]
			break
		}
	}
	if found00337 == nil || math.Abs(found00337.Lon - -122.7497) > 1e-4 || !found00337.BGCMismatch {
		t.Fatalf("plot '00337' missing or inaccurate in FlatGeobuf round-trip: %+v", found00337)
	}

	// 3. BatchAuditSpatialQA + transactional ApplySpatialAttributes with <P>_Audit verification
	qa, err := BatchAuditSpatialQA(ctx, contexts, state.ContextID, attr)
	if err != nil {
		t.Fatalf("BatchAuditSpatialQA: %v", err)
	}
	if qa.UnsignedLonCount < 1 || qa.BGCMismatchCount < 1 || qa.MissingGISBGCCount < 2 {
		t.Fatalf("expected unsigned lon, BGC mismatch, and missing GIS_BGC in QA report: %+v", qa)
	}

	stampRes, err := ApplySpatialAttributes(ctx, contexts, state.ContextID, ApplySpatialAttributesRequest{
		PlotNumbers:            []string{"00337", "108050"},
		StampGISBGC:            true,
		StampAdminFields:       true,
		OnlyWhenBlank:          true,
		NormalizeLongitudeSign: true,
		SyncUTMFromLatLon:      true,
	}, attr)
	if err != nil {
		t.Fatalf("ApplySpatialAttributes: %v", err)
	}
	if stampRes.UpdatedPlots != 2 || stampRes.AuditRows < 6 {
		t.Fatalf("expected 2 updated plots and >=6 audit rows, got %+v", stampRes)
	}

	// Verify stored SQLite values and <P>_Audit rows for '00337'
	db, err := sql.Open("sqlite3", state.ProjectPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var lon float64
	var utmZone, eco, dist, mapSheet, gisBGC string
	var gisVer int
	if err := db.QueryRow(`SELECT e.Longitude, e.UTMZone, e.Ecosection, e.FSRegionDistrict, e.NtsMapSheet, a.GIS_BGC, a.GIS_BGC_VER
		FROM Sample_Env e JOIN Sample_Admin a ON CAST(e.PlotNumber AS BLOB)=CAST(a.Plot AS BLOB)
		WHERE CAST(e.PlotNumber AS BLOB)=CAST('00337' AS BLOB)`).Scan(&lon, &utmZone, &eco, &dist, &mapSheet, &gisBGC, &gisVer); err != nil {
		t.Fatalf("query stamped 00337: %v", err)
	}
	if lon >= 0 || utmZone != "10" || eco != "NUL" || dist != "ROM.DPG" || gisBGC != "SBSmk1" || gisVer != 13 || !strings.HasPrefix(mapSheet, "093G") {
		t.Fatalf("unexpected stamped values on 00337: lon=%v utm=%q eco=%q dist=%q sheet=%q gis=%q ver=%d", lon, utmZone, eco, dist, mapSheet, gisBGC, gisVer)
	}
	var auditCnt int
	if err := db.QueryRow(`SELECT COUNT(*) FROM Sample_Audit WHERE CAST(PlotNumber AS BLOB)=CAST('00337' AS BLOB) AND EditField IN ('GIS_BGC','GIS_BGC_VER','Ecosection','FSRegionDistrict','Longitude','UTMZone')`).Scan(&auditCnt); err != nil {
		t.Fatal(err)
	}
	if auditCnt < 6 {
		t.Fatalf("expected >=6 audit rows on '00337', got %d", auditCnt)
	}

	// 4. Polygon AOI selection around Prince George (-123.5.. -122.0, 53.5.. 54.5) -> AssignSpatialAOIToSU
	pgPoly := [][2]float64{
		{-123.5, 53.5},
		{-122.0, 53.5},
		{-122.0, 54.5},
		{-123.5, 54.5},
	}
	aoiSel, err := SelectPlotsInPolygonAOI(ctx, contexts, state.ContextID, SpatialAOISelectionRequest{Polygon: pgPoly}, attr)
	if err != nil {
		t.Fatalf("SelectPlotsInPolygonAOI: %v", err)
	}
	foundInAOI := false
	for _, p := range aoiSel.PlotNumbers {
		if p == "00337" {
			foundInAOI = true
		}
		if p == "108050" {
			t.Fatalf("Victoria plot 108050 should not match Prince George AOI")
		}
	}
	if !foundInAOI {
		t.Fatalf("expected plot '00337' inside Prince George AOI, got %v", aoiSel.PlotNumbers)
	}

	suAssign, err := AssignSpatialAOIToSU(ctx, contexts, state.ContextID, AssignSpatialAOIToSURequest{
		Mode:     "create_project_su",
		SUName:   "PG_AOI_Wave3",
		SiteUnit: "SBSmk1/01",
		Polygon:  pgPoly,
		Activate: true,
	}, attr)
	if err != nil {
		t.Fatalf("AssignSpatialAOIToSU create_project_su: %v", err)
	}
	if !suAssign.Activated || suAssign.NewState == nil || suAssign.TableName != "PG_AOI_Wave3_SU" {
		t.Fatalf("unexpected SU create result: %+v", suAssign)
	}

	// Also test update_active on the newly activated SU table!
	vicPoly := [][2]float64{
		{-124.0, 48.0},
		{-123.0, 48.0},
		{-123.0, 49.0},
		{-124.0, 49.0},
	}
	// Note: once PG_AOI_Wave3_SU is active, scoped plots are restricted to PG_AOI_Wave3_SU, so update '00337' inside active SU!
	updRes, err := AssignSpatialAOIToSU(ctx, contexts, suAssign.ContextID, AssignSpatialAOIToSURequest{
		Mode:        "update_active",
		SiteUnit:    "SBSmk1/05",
		PlotNumbers: []string{"00337"},
	}, attr)
	if err != nil {
		t.Fatalf("AssignSpatialAOIToSU update_active: %v", err)
	}
	if updRes.ChangedRows != 1 {
		t.Fatalf("expected 1 updated row in active SU, got %+v", updRes)
	}
	_ = vicPoly
	_ = io.EOF
}

func TestWave3SharedFlatGeobufWireFixtureMatchesGoEncoder(t *testing.T) {
	uLat, uLon, div, elev, slope, aspect := 53.9182, -122.7512, 146.4, 615.0, 12.5, 185.0
	input := []SpatialPlotRecord{
		{
			PlotNumber:       "00337",
			Lat:              53.9171,
			Lon:              -122.7497,
			UTMDerivedLat:    &uLat,
			UTMDerivedLon:    &uLon,
			DivergenceMeters: &div,
			Elevation:        &elev,
			Slope:            &slope,
			Aspect:           &aspect,
			FieldBGC:         "ICHvk2",
			GISBGC:           "SBSmk1",
			BGCMismatch:      true,
			SiteUnit:         "SBSmk1/01",
		},
		{
			PlotNumber:  "108050",
			Lat:         48.4284,
			Lon:         -123.3656,
			FieldBGC:    "CDFmm",
			GISBGC:      "CDFmm",
			BGCMismatch: false,
			SiteUnit:    "CDFmm/01",
		},
	}
	encoded, err := EncodeSpatialPlotsFlatGeobuf("Sample_Plots", input)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString(encoded)
	fixturePath := resources.Path("testdata", "wave3-plots-flatgeobuf.b64")
	rawOnDisk, err := os.ReadFile(fixturePath)
	if os.IsNotExist(err) {
		if wErr := os.WriteFile(fixturePath, []byte(b64+"\n"), 0644); wErr != nil {
			t.Fatal(wErr)
		}
		rawOnDisk = []byte(b64)
	} else if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(rawOnDisk)) != b64 {
		t.Fatalf("shared FlatGeobuf wire fixture drifted from Go encoder")
	}
	roundTrip, err := DecodeSpatialPlotsFlatGeobuf(encoded)
	if err != nil || len(roundTrip) != 2 || roundTrip[0].PlotNumber != "00337" || !roundTrip[0].BGCMismatch || roundTrip[1].SiteUnit != "CDFmm/01" {
		t.Fatalf("Go round-trip mismatch: %+v (%v)", roundTrip, err)
	}
}

func TestWave3OracleProvincialPMTiles(t *testing.T) {
	spatialDir := testfixtures.RequireOracle(t, "spatial_assets_dir")

	// 1. Validate both provincial PMTiles archives directly on disk (z<=6..z>=10).
	for _, archiveName := range []string{PMTilesBGCArchiveName, PMTilesAdminArchiveName} {
		archivePath := filepath.Join(spatialDir, archiveName)
		sizeBytes, _, minZ, maxZ, err := validatePMTilesArchiveFile(archivePath)
		if err != nil {
			t.Fatalf("validatePMTilesArchiveFile(%s): %v", archivePath, err)
		}
		if sizeBytes <= 1024 || minZ > 6 || maxZ < 10 {
			t.Fatalf("%s unexpected archive header: size=%d zoom=z%d..z%d (want size>1024 and maxZ>=10)", archiveName, sizeBytes, minZ, maxZ)
		}
	}

	// 2. Validate RFC 7233 HTTP 206 Partial Content byte-range serving and /maps/manifest.json.
	handler := NewPMTilesAssetHandler(http.NotFoundHandler(), "", spatialDir)
	for _, archiveName := range []string{PMTilesBGCArchiveName, PMTilesAdminArchiveName} {
		req := httptest.NewRequest(http.MethodGet, "/maps/"+archiveName, nil)
		req.Header.Set("Range", "bytes=0-126")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusPartialContent {
			t.Fatalf("%s HTTP Range status = %d, want 206", archiveName, rec.Code)
		}
		if got := rec.Header().Get("X-VPro-PMTiles-Source"); got != "extraDir" {
			t.Fatalf("%s X-VPro-PMTiles-Source = %q, want extraDir", archiveName, got)
		}
		if got := rec.Header().Get("Content-Type"); got != PMTilesContentType {
			t.Fatalf("%s Content-Type = %q, want %q", archiveName, got, PMTilesContentType)
		}
		hdrSlice := rec.Body.Bytes()
		if len(hdrSlice) != 127 || string(hdrSlice[:7]) != "PMTiles" || hdrSlice[7] != 3 {
			t.Fatalf("%s unexpected 127-byte PMTiles header slice: len=%d", archiveName, len(hdrSlice))
		}
		if hdrSlice[101] < 10 {
			t.Fatalf("%s header maxZoom = %d, want >= 10", archiveName, hdrSlice[101])
		}
	}

	manReq := httptest.NewRequest(http.MethodGet, "/maps/manifest.json", nil)
	manRec := httptest.NewRecorder()
	handler.ServeHTTP(manRec, manReq)
	if manRec.Code != http.StatusOK {
		t.Fatalf("/maps/manifest.json status = %d, want 200", manRec.Code)
	}
	var manifest PMTilesManifest
	if err := json.Unmarshal(manRec.Body.Bytes(), &manifest); err != nil {
		t.Fatalf("unmarshal /maps/manifest.json: %v", err)
	}
	for _, archiveName := range []string{PMTilesBGCArchiveName, PMTilesAdminArchiveName} {
		st := manifest.Archives[archiveName]
		if !st.Available || !st.FullResolution || st.FallbackOverview || st.Source != "extraDir" || st.MaxZoom < 10 {
			t.Fatalf("unexpected manifest status for %s: %+v", archiveName, st)
		}
	}

	// 3. Validate z10 Point-in-Polygon (PiP) attribution against real provincial BGC v13 & Admin layers.
	attr := NewPMTilesAttributor("", spatialDir)
	defer attr.Close()

	benchmarks := []struct {
		city     string
		lat, lon float64
		wantZone string
	}{
		{"Prince George", 53.9171, -122.7497, "SBS"},
		{"Victoria", 48.4284, -123.3656, "CDF"},
		{"Smithers", 54.7804, -127.1743, "SBS"},
	}
	for _, bm := range benchmarks {
		sug, err := attr.SuggestSpatialAttributes(bm.lat, bm.lon)
		if err != nil {
			t.Fatalf("%s SuggestSpatialAttributes error: %v", bm.city, err)
		}
		if sug.BGCZoom < 10 || sug.BGCSource != PMTilesBGCArchiveName {
			t.Fatalf("%s expected BGC z>=10 from %s, got z=%d src=%q", bm.city, PMTilesBGCArchiveName, sug.BGCZoom, sug.BGCSource)
		}
		if sug.AdminZoom < 10 || sug.AdminSource != PMTilesAdminArchiveName {
			t.Fatalf("%s expected Admin z>=10 from %s, got z=%d src=%q", bm.city, PMTilesAdminArchiveName, sug.AdminZoom, sug.AdminSource)
		}
		if sug.Zone != bm.wantZone {
			t.Fatalf("%s Zone = %q (GISBGC=%q), want %q", bm.city, sug.Zone, sug.GISBGC, bm.wantZone)
		}
		if sug.GISBGC == "" || sug.Ecosection == "" || len(sug.FSRegionDistrict) != 7 || !strings.Contains(sug.FSRegionDistrict, ".") {
			t.Fatalf("%s incomplete admin/BGC suggestion: %+v", bm.city, sug)
		}
		if sug.ProvinceStateTerritory != "BC" || sug.ExpectedElevationMaxM == nil {
			t.Fatalf("%s expected Province=BC and elevation bounds, got %+v", bm.city, sug)
		}
	}

	// 4. Validate direct /maps/{archive}/{z}/{x}/{y}.pbf vector tile serving from cached disk PMTiles reader.
	tx10, ty10, _, _ := LatLonToWebMercatorTile(53.9171, -122.7497, 10, 4096)
	pbfURL := fmt.Sprintf("/maps/bc-bgc-v13/10/%d/%d.pbf", tx10, ty10)
	pbfReq := httptest.NewRequest(http.MethodGet, pbfURL, nil)
	pbfReq.Header.Set("Accept-Encoding", "gzip")
	pbfRec := httptest.NewRecorder()
	handler.ServeHTTP(pbfRec, pbfReq)
	if pbfRec.Code != http.StatusOK || pbfRec.Header().Get("Content-Type") != "application/x-protobuf" ||
		pbfRec.Header().Get("ETag") == "" || !strings.Contains(pbfRec.Header().Get("Cache-Control"), "must-revalidate") ||
		!strings.Contains(pbfRec.Header().Get("Vary"), "Accept-Encoding") || pbfRec.Body.Len() == 0 {
		t.Fatalf("direct unversioned PMTiles PBF failed: code=%d ct=%q cc=%q vary=%q etag=%q len=%d",
			pbfRec.Code, pbfRec.Header().Get("Content-Type"), pbfRec.Header().Get("Cache-Control"), pbfRec.Header().Get("Vary"), pbfRec.Header().Get("ETag"), pbfRec.Body.Len())
	}
	pbfVerReq := httptest.NewRequest(http.MethodGet, pbfURL+"?v=oracle1", nil)
	pbfVerReq.Header.Set("Accept-Encoding", "gzip")
	pbfVerRec := httptest.NewRecorder()
	handler.ServeHTTP(pbfVerRec, pbfVerReq)
	if pbfVerRec.Code != http.StatusOK || !strings.Contains(pbfVerRec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("direct versioned PMTiles PBF failed: code=%d cc=%q", pbfVerRec.Code, pbfVerRec.Header().Get("Cache-Control"))
	}
	pbf304Req := httptest.NewRequest(http.MethodGet, pbfURL, nil)
	pbf304Req.Header.Set("If-None-Match", pbfRec.Header().Get("ETag"))
	pbf304Rec := httptest.NewRecorder()
	handler.ServeHTTP(pbf304Rec, pbf304Req)
	if pbf304Rec.Code != http.StatusNotModified {
		t.Fatalf("direct PMTiles PBF 304 status = %d, want 304", pbf304Rec.Code)
	}
}
