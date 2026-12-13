package spatial

import (
	"bytes"
	"compress/gzip"
	"container/list"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

const (
	SpatialAssetsEnvVar  = "VPRO_SPATIAL_ASSETS_DIR"
	CurrentBECGISVersion = 13
)

// DefaultSpatialAssetsDir resolves VPRO_SPATIAL_ASSETS_DIR dynamically across Linux, Windows, and macOS.
var DefaultSpatialAssetsDir = ResolveDefaultSpatialAssetsDir()

func resolveSpatialAssetsDir(getenv func(string) string) string {
	if getenv == nil {
		return ""
	}
	envVal := strings.TrimSpace(getenv(SpatialAssetsEnvVar))
	if envVal == "" {
		return ""
	}
	for _, item := range filepath.SplitList(envVal) {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		cleaned := filepath.Clean(trimmed)
		if cleaned == "" || cleaned == "." {
			continue
		}
		if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
			return cleaned
		}
	}
	return ""
}

// ResolveDefaultSpatialAssetsDir resolves VPRO_SPATIAL_ASSETS_DIR if set to an existing directory, else "".
func ResolveDefaultSpatialAssetsDir() string {
	return resolveSpatialAssetsDir(os.Getenv)
}

type pmtilesHeaderV3 struct {
	rootDirOffset       uint64
	rootDirBytes        uint64
	jsonMetadataOffset  uint64
	jsonMetadataBytes   uint64
	leafDirsOffset      uint64
	leafDirsBytes       uint64
	tileDataOffset      uint64
	tileDataBytes       uint64
	addressedTilesCount uint64
	tileEntriesCount    uint64
	tileContentsCount   uint64
	clustered           uint8
	internalCompression uint8 // 1 = none, 2 = gzip
	tileCompression     uint8 // 1 = none, 2 = gzip
	tileType            uint8 // 1 = mvt
	minZoom             uint8
	maxZoom             uint8
}

type pmtilesDirEntry struct {
	tileID    uint64
	offset    uint64
	length    uint32
	runLength uint32
}

type mvtDecodedFeature struct {
	id         uint64
	geomType   uint32 // 1=Point, 2=LineString, 3=Polygon
	rings      [][][2]float64
	bbox       [4]float64 // minX, minY, maxX, maxY in tile coordinates
	properties map[string]any
}

type mvtDecodedLayer struct {
	name     string
	extent   uint32
	features []mvtDecodedFeature
}

type pmtilesLeafLRUEntry struct {
	offset  uint64
	entries []pmtilesDirEntry
}

type pmtilesTileLRUEntry struct {
	tileID uint64
	layers map[string]*mvtDecodedLayer
}

type pmtilesReader struct {
	sourceLabel string
	readerAt    io.ReaderAt
	closer      io.Closer
	header      pmtilesHeaderV3
	rootEntries []pmtilesDirEntry

	mu        sync.Mutex
	leafLL    *list.List
	leafCache map[uint64]*list.Element
	tileLL    *list.List
	tileCache map[uint64]*list.Element
}

func parsePMTilesHeaderV3(buf []byte) (pmtilesHeaderV3, error) {
	if len(buf) < 127 || string(buf[:7]) != "PMTiles" || buf[7] != 3 {
		return pmtilesHeaderV3{}, errors.New("invalid PMTiles v3 header magic")
	}
	return pmtilesHeaderV3{
		rootDirOffset:       binary.LittleEndian.Uint64(buf[8:16]),
		rootDirBytes:        binary.LittleEndian.Uint64(buf[16:24]),
		jsonMetadataOffset:  binary.LittleEndian.Uint64(buf[24:32]),
		jsonMetadataBytes:   binary.LittleEndian.Uint64(buf[32:40]),
		leafDirsOffset:      binary.LittleEndian.Uint64(buf[40:48]),
		leafDirsBytes:       binary.LittleEndian.Uint64(buf[48:56]),
		tileDataOffset:      binary.LittleEndian.Uint64(buf[56:64]),
		tileDataBytes:       binary.LittleEndian.Uint64(buf[64:72]),
		addressedTilesCount: binary.LittleEndian.Uint64(buf[72:80]),
		tileEntriesCount:    binary.LittleEndian.Uint64(buf[80:88]),
		tileContentsCount:   binary.LittleEndian.Uint64(buf[88:96]),
		clustered:           buf[96],
		internalCompression: buf[97],
		tileCompression:     buf[98],
		tileType:            buf[99],
		minZoom:             buf[100],
		maxZoom:             buf[101],
	}, nil
}

// Wait — let's double-check header byte offsets [8..127]!
// Earlier we unpacked `hdr[8:127]` with `<11QBBBBBB4iB2i`:
// 11 * 8 = 88 bytes -> [8 .. 96)!
// So:
// [8..16]: root_off (1)
// [16..24]: root_len (2)
// [24..32]: meta_off (3)
// [32..40]: meta_len (4)
// [40..48]: leaf_off (5)
// [48..56]: leaf_len (6)
// [56..64]: data_off (7)
// [64..72]: data_len (8)
// [72..80]: addr_cnt (9)
// [80..88]: entry_cnt (10)
// [88..96]: cont_cnt (11)
// [96]: clustered
// [97]: int_comp
// [98]: tile_comp
// [99]: tile_type
// [100]: min_z
// [101]: max_z
// Notice in pmtilesserver.go we wrote header[99], header[100] — let's fix pmtilesserver.go to [100], [101] too!

func decompressPMTilesChunk(raw []byte, compression uint8) ([]byte, error) {
	switch compression {
	case 1:
		return raw, nil
	case 2:
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("gzip header error: %w", err)
		}
		defer zr.Close()
		out, err := io.ReadAll(zr)
		if err != nil {
			return nil, fmt.Errorf("gzip read error: %w", err)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported PMTiles compression code %d", compression)
	}
}

func readProtoUvarint(buf []byte, pos int) (uint64, int, error) {
	var x uint64
	var s uint
	for i := 0; i < 10; i++ {
		if pos >= len(buf) {
			return 0, pos, io.ErrUnexpectedEOF
		}
		b := buf[pos]
		pos++
		if b < 0x80 {
			if i == 9 && b > 1 {
				return 0, pos, errors.New("varint overflow")
			}
			return x | uint64(b)<<s, pos, nil
		}
		x |= uint64(b&0x7f) << s
		s += 7
	}
	return 0, pos, errors.New("varint too long")
}

func parsePMTilesDirectory(raw []byte) ([]pmtilesDirEntry, error) {
	n64, pos, err := readProtoUvarint(raw, 0)
	if err != nil {
		return nil, err
	}
	if n64 > 10_000_000 {
		return nil, fmt.Errorf("excessive PMTiles directory entry count %d", n64)
	}
	n := int(n64)
	entries := make([]pmtilesDirEntry, n)
	var lastID uint64
	for i := 0; i < n; i++ {
		delta, nextPos, err := readProtoUvarint(raw, pos)
		if err != nil {
			return nil, err
		}
		pos = nextPos
		lastID += delta
		entries[i].tileID = lastID
	}
	for i := 0; i < n; i++ {
		rl, nextPos, err := readProtoUvarint(raw, pos)
		if err != nil {
			return nil, err
		}
		pos = nextPos
		entries[i].runLength = uint32(rl)
	}
	for i := 0; i < n; i++ {
		ln, nextPos, err := readProtoUvarint(raw, pos)
		if err != nil {
			return nil, err
		}
		pos = nextPos
		entries[i].length = uint32(ln)
	}
	for i := 0; i < n; i++ {
		off, nextPos, err := readProtoUvarint(raw, pos)
		if err != nil {
			return nil, err
		}
		pos = nextPos
		if i > 0 && off == 0 {
			entries[i].offset = entries[i-1].offset + uint64(entries[i-1].length)
		} else if off > 0 {
			entries[i].offset = off - 1
		}
	}
	return entries, nil
}

func openPMTilesReaderFromBytes(label string, data []byte) (*pmtilesReader, error) {
	if len(data) < 127 {
		return nil, errors.New("PMTiles byte buffer shorter than 127 bytes")
	}
	hdr, err := parsePMTilesHeaderV3(data[:127])
	if err != nil {
		return nil, err
	}
	if hdr.rootDirOffset+hdr.rootDirBytes > uint64(len(data)) {
		return nil, errors.New("PMTiles root directory exceeds buffer bounds")
	}
	rootRaw := data[hdr.rootDirOffset : hdr.rootDirOffset+hdr.rootDirBytes]
	rootDecomp, err := decompressPMTilesChunk(rootRaw, hdr.internalCompression)
	if err != nil {
		return nil, err
	}
	entries, err := parsePMTilesDirectory(rootDecomp)
	if err != nil {
		return nil, err
	}
	return &pmtilesReader{
		sourceLabel: label,
		readerAt:    bytes.NewReader(data),
		header:      hdr,
		rootEntries: entries,
		leafLL:      list.New(),
		leafCache:   make(map[uint64]*list.Element),
		tileLL:      list.New(),
		tileCache:   make(map[uint64]*list.Element),
	}, nil
}

func openPMTilesReaderFromFile(path string) (*pmtilesReader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var hdrBuf [127]byte
	if _, err := io.ReadFull(f, hdrBuf[:]); err != nil {
		_ = f.Close()
		return nil, err
	}
	hdr, err := parsePMTilesHeaderV3(hdrBuf[:])
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	rootRaw := make([]byte, hdr.rootDirBytes)
	if _, err := f.ReadAt(rootRaw, int64(hdr.rootDirOffset)); err != nil {
		_ = f.Close()
		return nil, err
	}
	rootDecomp, err := decompressPMTilesChunk(rootRaw, hdr.internalCompression)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	entries, err := parsePMTilesDirectory(rootDecomp)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &pmtilesReader{
		sourceLabel: path,
		readerAt:    f,
		closer:      f,
		header:      hdr,
		rootEntries: entries,
		leafLL:      list.New(),
		leafCache:   make(map[uint64]*list.Element),
		tileLL:      list.New(),
		tileCache:   make(map[uint64]*list.Element),
	}, nil
}

func (r *pmtilesReader) Close() error {
	if r != nil && r.closer != nil {
		return r.closer.Close()
	}
	return nil
}

// ZXYToPMTilesHilbertID computes the PMTiles v3 Hilbert curve tile ID for (z, x, y).
func ZXYToPMTilesHilbertID(z int, x, y uint64) uint64 {
	if z <= 0 {
		return 0
	}
	acc := ((uint64(1) << (2 * uint(z))) - 1) / 3
	n := int64(1) << uint(z)
	tx := int64(x)
	ty := int64(y)
	var d int64
	for s := n >> 1; s > 0; s >>= 1 {
		var rx, ry int64
		if (tx & s) != 0 {
			rx = 1
		}
		if (ty & s) != 0 {
			ry = 1
		}
		d += s * s * ((3 * rx) ^ ry)
		if ry == 0 {
			if rx == 1 {
				tx = n - 1 - tx
				ty = n - 1 - ty
			}
			tx, ty = ty, tx
		}
	}
	return acc + uint64(d)
}

// LatLonToWebMercatorTile computes tile (x, y) and fractional pixel (px, py) within [0, extent) at zoom z.
func LatLonToWebMercatorTile(lat, lon float64, z int, extent uint32) (tx, ty uint64, px, py float64) {
	clampedLat := math.Max(-85.05112878, math.Min(85.05112878, lat))
	n := float64(uint64(1) << uint(z))
	fx := (lon + 180.0) / 360.0 * n
	latRad := clampedLat * math.Pi / 180.0
	fy := (1.0 - math.Asinh(math.Tan(latRad))/math.Pi) / 2.0 * n

	maxIdx := (uint64(1) << uint(z)) - 1
	var ix, iy uint64
	if fx <= 0 {
		ix = 0
		fx = 0
	} else if fx >= n {
		ix = maxIdx
		fx = n - 1e-9
	} else {
		ix = uint64(math.Floor(fx))
	}
	if fy <= 0 {
		iy = 0
		fy = 0
	} else if fy >= n {
		iy = maxIdx
		fy = n - 1e-9
	} else {
		iy = uint64(math.Floor(fy))
	}
	ext := float64(extent)
	return ix, iy, (fx - float64(ix)) * ext, (fy - float64(iy)) * ext
}

func findDirectoryEntry(entries []pmtilesDirEntry, tileID uint64) (pmtilesDirEntry, bool) {
	if len(entries) == 0 {
		return pmtilesDirEntry{}, false
	}
	// First index with entries[idx].tileID > tileID
	idx := sort.Search(len(entries), func(i int) bool {
		return entries[i].tileID > tileID
	})
	if idx == 0 {
		return pmtilesDirEntry{}, false
	}
	cand := entries[idx-1]
	if cand.runLength == 0 {
		return cand, true
	}
	if tileID < cand.tileID+uint64(cand.runLength) {
		return cand, true
	}
	return pmtilesDirEntry{}, false
}

func (r *pmtilesReader) lookupTileEntry(tileID uint64) (pmtilesDirEntry, bool, error) {
	entries := r.rootEntries
	for depth := 0; depth < 5; depth++ {
		cand, ok := findDirectoryEntry(entries, tileID)
		if !ok {
			return pmtilesDirEntry{}, false, nil
		}
		if cand.runLength > 0 {
			return cand, true, nil
		}
		// Leaf directory traversal
		r.mu.Lock()
		var leaf []pmtilesDirEntry
		var hasLeaf bool
		if elem, ok := r.leafCache[cand.offset]; ok {
			r.leafLL.MoveToFront(elem)
			leaf = elem.Value.(*pmtilesLeafLRUEntry).entries
			hasLeaf = true
		}
		r.mu.Unlock()
		if !hasLeaf {
			leafRaw := make([]byte, cand.length)
			if _, err := r.readerAt.ReadAt(leafRaw, int64(r.header.leafDirsOffset+cand.offset)); err != nil {
				return pmtilesDirEntry{}, false, err
			}
			leafDecomp, err := decompressPMTilesChunk(leafRaw, r.header.internalCompression)
			if err != nil {
				return pmtilesDirEntry{}, false, err
			}
			parsedLeaf, err := parsePMTilesDirectory(leafDecomp)
			if err != nil {
				return pmtilesDirEntry{}, false, err
			}
			r.mu.Lock()
			if elem, ok := r.leafCache[cand.offset]; ok {
				elem.Value.(*pmtilesLeafLRUEntry).entries = parsedLeaf
				r.leafLL.MoveToFront(elem)
			} else {
				elem := r.leafLL.PushFront(&pmtilesLeafLRUEntry{offset: cand.offset, entries: parsedLeaf})
				r.leafCache[cand.offset] = elem
				for len(r.leafCache) > 64 {
					back := r.leafLL.Back()
					if back == nil {
						break
					}
					r.leafLL.Remove(back)
					delete(r.leafCache, back.Value.(*pmtilesLeafLRUEntry).offset)
				}
			}
			r.mu.Unlock()
			leaf = parsedLeaf
		}
		entries = leaf
	}
	return pmtilesDirEntry{}, false, nil
}

// getRawTileZXY reads the raw (possibly gzipped) MVT payload for (z, x, y) directly from the PMTiles archive.
func (r *pmtilesReader) getRawTileZXY(z, x, y int) (raw []byte, compression uint8, found bool, err error) {
	if r == nil || z < 0 || z > 30 {
		return nil, 0, false, nil
	}
	if z < int(r.header.minZoom) || z > int(r.header.maxZoom) {
		return nil, 0, false, nil
	}
	limit := 1 << uint(z)
	if x < 0 || x >= limit || y < 0 || y >= limit {
		return nil, 0, false, nil
	}
	tileID := ZXYToPMTilesHilbertID(z, uint64(x), uint64(y))
	foundEntry, matched, err := r.lookupTileEntry(tileID)
	if err != nil || !matched || foundEntry.length == 0 {
		return nil, 0, false, err
	}
	if foundEntry.offset > r.header.tileDataBytes || uint64(foundEntry.length) > r.header.tileDataBytes-foundEntry.offset {
		return nil, 0, false, errors.New("PMTiles tile entry range exceeds tileDataBytes")
	}
	tileRaw := make([]byte, foundEntry.length)
	if _, err := r.readerAt.ReadAt(tileRaw, int64(r.header.tileDataOffset+foundEntry.offset)); err != nil {
		return nil, 0, false, err
	}
	return tileRaw, r.header.tileCompression, true, nil
}

func (r *pmtilesReader) getDecodedTileByID(tileID uint64) (map[string]*mvtDecodedLayer, bool, error) {
	r.mu.Lock()
	if elem, ok := r.tileCache[tileID]; ok {
		r.tileLL.MoveToFront(elem)
		cached := elem.Value.(*pmtilesTileLRUEntry).layers
		r.mu.Unlock()
		return cached, cached != nil, nil
	}
	r.mu.Unlock()

	foundEntry, matched, err := r.lookupTileEntry(tileID)
	if err != nil {
		return nil, false, err
	}
	if !matched || foundEntry.length == 0 {
		return nil, false, nil
	}

	tileRaw := make([]byte, foundEntry.length)
	if _, err := r.readerAt.ReadAt(tileRaw, int64(r.header.tileDataOffset+foundEntry.offset)); err != nil {
		return nil, false, err
	}
	mvtBytes, err := decompressPMTilesChunk(tileRaw, r.header.tileCompression)
	if err != nil {
		return nil, false, err
	}
	layers, err := decodeMVTTile(mvtBytes)
	if err != nil {
		return nil, false, err
	}

	r.mu.Lock()
	if elem, ok := r.tileCache[tileID]; ok {
		elem.Value.(*pmtilesTileLRUEntry).layers = layers
		r.tileLL.MoveToFront(elem)
	} else {
		elem := r.tileLL.PushFront(&pmtilesTileLRUEntry{tileID: tileID, layers: layers})
		r.tileCache[tileID] = elem
		for len(r.tileCache) > 256 {
			back := r.tileLL.Back()
			if back == nil {
				break
			}
			r.tileLL.Remove(back)
			delete(r.tileCache, back.Value.(*pmtilesTileLRUEntry).tileID)
		}
	}
	r.mu.Unlock()

	return layers, true, nil
}

// ParsedBGCUnit splits a compact BC_BGC_v13_26 polygon code (e.g. "CWHvm1") into BEC fields.
type ParsedBGCUnit struct {
	Zone     string
	SubZone  string
	MapLabel string
	ZoneName string
}

// BECZoneFullName returns the official BC Ministry of Forests BEC zone name for a 2- to 4-letter zone code.
func BECZoneFullName(zone string) string {
	switch strings.ToUpper(strings.TrimSpace(zone)) {
	case "BAFA":
		return "Boreal Altai Fescue Alpine"
	case "BG":
		return "Bunchgrass"
	case "BWBS":
		return "Boreal White and Black Spruce"
	case "CDF":
		return "Coastal Douglas-fir"
	case "CMA":
		return "Coastal Mountain-heather Alpine"
	case "CWH":
		return "Coastal Western Hemlock"
	case "ESSF":
		return "Engelmann Spruce - Subalpine Fir"
	case "ICH":
		return "Interior Cedar - Hemlock"
	case "IDF":
		return "Interior Douglas-fir"
	case "IMA":
		return "Interior Mountain-heather Alpine"
	case "MH":
		return "Mountain Hemlock"
	case "MS":
		return "Montane Spruce"
	case "PP":
		return "Ponderosa Pine"
	case "SBPS":
		return "Sub-Boreal Pine - Spruce"
	case "SBS":
		return "Sub-Boreal Spruce"
	case "SWB":
		return "Spruce - Willow - Birch"
	default:
		return ""
	}
}

// ParseBGCUnitCode splits a compact BC_BGC_v13_26 BGC code (e.g. "CWHvm1", "ESSFdc1", "BAFAun", "BGxh1", "MSdk")
// into Zone, SubZone, MapLabel, and ZoneName using canonical longest-zone-prefix matching:
// 4-letter zones (BAFA, BWBS, ESSF, SBPS), 3-letter zones (CDF, CMA, CWH, ICH, IDF, IMA, SBS, SWB),
// and 2-letter zones (BG, MH, MS, PP).
func ParseBGCUnitCode(raw string) ParsedBGCUnit {
	compact := NormalizeCompactBGCCode(raw)
	if compact == "" {
		return ParsedBGCUnit{}
	}
	upper := strings.ToUpper(compact)

	if len(upper) >= 4 {
		switch upper[:4] {
		case "BAFA", "BWBS", "ESSF", "SBPS":
			zone := upper[:4]
			sub := compact[4:]
			return ParsedBGCUnit{
				Zone:     zone,
				SubZone:  sub,
				MapLabel: zone + sub,
				ZoneName: BECZoneFullName(zone),
			}
		}
	}
	if len(upper) >= 3 {
		switch upper[:3] {
		case "CDF", "CMA", "CWH", "ICH", "IDF", "IMA", "SBS", "SWB":
			zone := upper[:3]
			sub := compact[3:]
			return ParsedBGCUnit{
				Zone:     zone,
				SubZone:  sub,
				MapLabel: zone + sub,
				ZoneName: BECZoneFullName(zone),
			}
		}
	}
	if len(upper) >= 2 {
		switch upper[:2] {
		case "BG", "MH", "MS", "PP":
			zone := upper[:2]
			sub := compact[2:]
			return ParsedBGCUnit{
				Zone:     zone,
				SubZone:  sub,
				MapLabel: zone + sub,
				ZoneName: BECZoneFullName(zone),
			}
		}
	}
	return ParsedBGCUnit{MapLabel: compact}
}

const bgcDecodedTileCacheMaxEntries = 256

type bgcDecodedLRUEntry struct {
	key    bgcTileKey
	layers map[string]*mvtDecodedLayer
}

type bgcDecodedTileCache struct {
	mu    sync.Mutex
	gen   uint64
	ll    *list.List
	tiles map[bgcTileKey]*list.Element
}

func (c *bgcDecodedTileCache) reset() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.ll != nil {
		c.ll.Init()
	}
	c.tiles = nil
	c.mu.Unlock()
}

func (c *bgcDecodedTileCache) get(gen uint64, key bgcTileKey) (map[string]*mvtDecodedLayer, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen || c.tiles == nil {
		return nil, false
	}
	elem, ok := c.tiles[key]
	if !ok {
		return nil, false
	}
	c.ll.MoveToFront(elem)
	return elem.Value.(*bgcDecodedLRUEntry).layers, true
}

func (c *bgcDecodedTileCache) put(gen uint64, key bgcTileKey, layers map[string]*mvtDecodedLayer) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen || c.tiles == nil || c.ll == nil {
		c.gen = gen
		c.ll = list.New()
		c.tiles = make(map[bgcTileKey]*list.Element)
	}
	if elem, ok := c.tiles[key]; ok {
		elem.Value.(*bgcDecodedLRUEntry).layers = layers
		c.ll.MoveToFront(elem)
		return
	}
	elem := c.ll.PushFront(&bgcDecodedLRUEntry{key: key, layers: layers})
	c.tiles[key] = elem
	for len(c.tiles) > bgcDecodedTileCacheMaxEntries {
		back := c.ll.Back()
		if back == nil {
			break
		}
		c.ll.Remove(back)
		delete(c.tiles, back.Value.(*bgcDecodedLRUEntry).key)
	}
}

func queryDecodedMVTLayerAtLatLon(layer *mvtDecodedLayer, lat, lon float64, z int) (map[string]any, bool) {
	if layer == nil || len(layer.features) == 0 {
		return nil, false
	}
	_, _, px, py := LatLonToWebMercatorTile(lat, lon, z, layer.extent)
	for _, feat := range layer.features {
		if px < feat.bbox[0] || px > feat.bbox[2] || py < feat.bbox[1] || py > feat.bbox[3] {
			continue
		}
		if PointInMVTPolygonRings(px, py, feat.rings) {
			return feat.properties, true
		}
	}
	// Sub-pixel shoreline fallback (±2 units) when point lands on coastal boundary
	offsets := [4][2]float64{{2, 0}, {-2, 0}, {0, 2}, {0, -2}}
	for _, off := range offsets {
		qx, qy := px+off[0], py+off[1]
		for _, feat := range layer.features {
			if qx < feat.bbox[0] || qx > feat.bbox[2] || qy < feat.bbox[1] || qy > feat.bbox[3] {
				continue
			}
			if PointInMVTPolygonRings(qx, qy, feat.rings) {
				return feat.properties, true
			}
		}
	}
	return nil, false
}

func normalizeCachedBGCProperties(raw map[string]any) map[string]any {
	if raw == nil {
		return nil
	}
	out := make(map[string]any, len(raw)+6)
	for k, v := range raw {
		out[k] = v
	}
	bgcStr := stringProp(out, "BGC")
	if bgcStr == "" {
		bgcStr = stringProp(out, "MAP_LABEL")
	}
	if bgcStr == "" {
		bgcStr = stringProp(out, "BGC_LABEL")
	}
	if bgcStr != "" {
		parsed := ParseBGCUnitCode(bgcStr)
		if stringProp(out, "MAP_LABEL") == "" && parsed.MapLabel != "" {
			out["MAP_LABEL"] = parsed.MapLabel
		}
		if stringProp(out, "BGC_LABEL") == "" && parsed.MapLabel != "" {
			out["BGC_LABEL"] = parsed.MapLabel
		}
		if stringProp(out, "ZONE") == "" && parsed.Zone != "" {
			out["ZONE"] = parsed.Zone
		}
		if stringProp(out, "SUBZONE") == "" && parsed.SubZone != "" {
			out["SUBZONE"] = parsed.SubZone
		}
		if stringProp(out, "ZONE_NAME") == "" && parsed.ZoneName != "" {
			out["ZONE_NAME"] = parsed.ZoneName
		}
	}
	return out
}

const maxBGCMVTDecompressedBytes = 16 * 1024 * 1024

func gunzipBoundedTilePayload(raw []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("gzip header error: %w", err)
	}
	defer zr.Close()
	decomp, err := io.ReadAll(io.LimitReader(zr, maxBGCMVTDecompressedBytes+1))
	if err != nil {
		return nil, fmt.Errorf("gzip read error: %w", err)
	}
	if len(decomp) > maxBGCMVTDecompressedBytes {
		return nil, fmt.Errorf("decompressed BGC tile exceeds %d-byte safety limit", maxBGCMVTDecompressedBytes)
	}
	return decomp, nil
}

func decodeRawBGCMVTBytes(raw []byte) (map[string]*mvtDecodedLayer, error) {
	mvtBytes := raw
	if IsGzipPayload(raw) {
		decomp, err := gunzipBoundedTilePayload(raw)
		if err != nil {
			return nil, err
		}
		mvtBytes = decomp
	}
	return decodeMVTTile(mvtBytes)
}

// queryBGCTileCacheAtLatLon evaluates offline Point-in-Polygon against locally cached BC_BGC_v13_26
// vector tiles in bgc-v13-26-cache.sqlite from highest cached zoom (14) down to 5 with zero network I/O.
func queryBGCTileCacheAtLatLon(
	cache *BGCTileCache,
	cachePath string,
	lat, lon float64,
	decodedCache *bgcDecodedTileCache,
) (map[string]any, int, bool, error) {
	var diskDB *sql.DB
	var diskMaxZ int
	if cache == nil {
		trimmed := strings.TrimSpace(cachePath)
		if trimmed == "" {
			return nil, 0, false, nil
		}
		if info, err := os.Stat(trimmed); err != nil || !info.Mode().IsRegular() {
			return nil, 0, false, nil
		}
		opened, err := sqlutil.OpenQueryOnlySQLite(trimmed)
		if err != nil {
			return nil, 0, false, nil
		}
		diskDB = opened
		defer diskDB.Close()
		if qErr := diskDB.QueryRow(`SELECT COALESCE(MAX(zoom_level), 0) FROM tiles WHERE is_empty = 0`).Scan(&diskMaxZ); qErr != nil || diskMaxZ < BGCTileMinZoom {
			return nil, 0, false, nil
		}
	}
	return queryBGCTileCacheWithDBAtLatLon(cache, diskDB, diskMaxZ, lat, lon, decodedCache)
}

func queryBGCTileCacheWithDBAtLatLon(
	cache *BGCTileCache,
	diskDB *sql.DB,
	diskMaxZ int,
	lat, lon float64,
	decodedCache *bgcDecodedTileCache,
) (map[string]any, int, bool, error) {
	topZ := BGCTileMaxZoom
	if cache != nil {
		maxCached := cache.MaxCachedZoom()
		if maxCached < BGCTileMinZoom {
			return nil, 0, false, nil
		}
		if maxCached < topZ {
			topZ = maxCached
		}
	} else {
		if diskDB == nil || diskMaxZ < BGCTileMinZoom {
			return nil, 0, false, nil
		}
		if diskMaxZ < topZ {
			topZ = diskMaxZ
		}
	}

	gen := cache.Generation()
	for z := topZ; z >= BGCTileMinZoom; z-- {
		tx, ty, _, _ := LatLonToWebMercatorTile(lat, lon, z, 4096)
		key := bgcTileKey{z: z, x: int(tx), y: int(ty)}

		var layers map[string]*mvtDecodedLayer
		if decodedCache != nil {
			if cachedLayers, ok := decodedCache.get(gen, key); ok {
				layers = cachedLayers
			}
		}

		if layers == nil {
			var raw []byte
			if cache != nil {
				data, _, isEmpty, found, err := cache.getCachedTileView(context.Background(), key.z, key.x, key.y)
				if err != nil || !found || isEmpty || len(data) == 0 {
					continue
				}
				raw = data
			} else if diskDB != nil {
				tmsY := xyzToTMSY(key.z, key.y)
				var tileData []byte
				var isEmpty int
				err := diskDB.QueryRow(
					`SELECT tile_data, is_empty FROM tiles WHERE zoom_level = ? AND tile_column = ? AND tile_row = ?`,
					key.z, key.x, tmsY,
				).Scan(&tileData, &isEmpty)
				if err != nil || isEmpty != 0 || len(tileData) == 0 {
					continue
				}
				raw = tileData
			}
			decoded, err := decodeRawBGCMVTBytes(raw)
			if err != nil {
				continue
			}
			layers = decoded
			if decodedCache != nil {
				decodedCache.put(gen, key, layers)
			}
		}

		layer := layers[BGCTileVectorLayerName]
		if layer == nil {
			layer = layers["bgc"]
		}
		if layer == nil || len(layer.features) == 0 {
			continue
		}
		if props, hit := queryDecodedMVTLayerAtLatLon(layer, lat, lon, z); hit {
			return normalizeCachedBGCProperties(props), z, true, nil
		}
	}
	return nil, 0, false, nil
}
