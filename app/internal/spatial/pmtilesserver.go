package spatial

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/boostao/vpro/app/resources"
)

const (
	PMTilesOverviewArchiveName = "bc-overview.pmtiles"
	PMTilesBGCArchiveName      = "bc-bgc-v13.pmtiles"
	PMTilesAdminArchiveName    = "bc-admin-ecosections-districts.pmtiles"
	PMTilesContentType         = "application/vnd.pmtiles"
)

var defaultKnownPMTilesArchives = []string{
	PMTilesOverviewArchiveName,
	PMTilesBGCArchiveName,
	PMTilesAdminArchiveName,
}

// PMTilesArchiveStatus describes the resolution state of a single .pmtiles archive.
type PMTilesArchiveStatus struct {
	Name             string `json:"name"`
	URL              string `json:"url"`
	Source           string `json:"source"` // "dataDir" | "extraDir" | "embedded-overview" | "missing"
	Available        bool   `json:"available"`
	FullResolution   bool   `json:"fullResolution"`
	FallbackOverview bool   `json:"fallbackOverview"`
	MinZoom          int    `json:"minZoom"`
	MaxZoom          int    `json:"maxZoom"`
	SizeBytes        int64  `json:"sizeBytes"`
	Warning          string `json:"warning,omitempty"`
}

// PMTilesManifest reports available offline PMTiles archives to the Svelte 5 MapLibre workbench.
type PMTilesManifest struct {
	SchemaVersion int                             `json:"schemaVersion"`
	Archives      map[string]PMTilesArchiveStatus `json:"archives"`
	Ordered       []PMTilesArchiveStatus          `json:"ordered"`
}

type resolvedPMTilesSource struct {
	filePath         string
	embedded         []byte
	modTime          time.Time
	sizeBytes        int64
	etag             string
	source           string
	fullResolution   bool
	fallbackOverview bool
	minZoom          int
	maxZoom          int
	warning          string
}

type pmtilesCachedFileMeta struct {
	sizeBytes   int64
	modTimeNano int64
	minZoom     int
	maxZoom     int
	etag        string
}

type pmtilesFileMetaCache struct {
	mu      sync.RWMutex
	entries map[string]pmtilesCachedFileMeta
}

var defaultPMTilesMetaCache = &pmtilesFileMetaCache{
	entries: make(map[string]pmtilesCachedFileMeta),
}

func (c *pmtilesFileMetaCache) get(path string, sizeBytes, modTimeNano int64) (pmtilesCachedFileMeta, bool) {
	c.mu.RLock()
	meta, ok := c.entries[path]
	c.mu.RUnlock()
	if !ok || meta.sizeBytes != sizeBytes || meta.modTimeNano != modTimeNano {
		return pmtilesCachedFileMeta{}, false
	}
	return meta, true
}

func (c *pmtilesFileMetaCache) put(path string, meta pmtilesCachedFileMeta) {
	c.mu.Lock()
	if len(c.entries) >= 256 {
		clear(c.entries)
	}
	c.entries[path] = meta
	c.mu.Unlock()
}

func (c *pmtilesFileMetaCache) delete(path string) {
	c.mu.Lock()
	delete(c.entries, path)
	c.mu.Unlock()
}

var (
	embeddedOverviewOnce   sync.Once
	embeddedOverviewValid  bool
	embeddedOverviewMinZ   int
	embeddedOverviewMaxZ   int
	embeddedOverviewETag   string
	embeddedOverviewReader *pmtilesReader
)

func getEmbeddedOverviewMeta() (minZ, maxZ int, etag string, ok bool) {
	embeddedOverviewOnce.Do(func() {
		mz, xz, err := validatePMTilesArchiveBytes(resources.BCOverviewPMTiles)
		if err != nil {
			return
		}
		rdr, rErr := openPMTilesReaderFromBytes("embedded:"+PMTilesOverviewArchiveName, resources.BCOverviewPMTiles)
		if rErr != nil {
			return
		}
		sum := sha256.Sum256(resources.BCOverviewPMTiles)
		embeddedOverviewMinZ = mz
		embeddedOverviewMaxZ = xz
		embeddedOverviewETag = `"pm-emb-` + hex.EncodeToString(sum[:8]) + `"`
		embeddedOverviewReader = rdr
		embeddedOverviewValid = true
	})
	return embeddedOverviewMinZ, embeddedOverviewMaxZ, embeddedOverviewETag, embeddedOverviewValid
}

type cachedPMTilesDiskReader struct {
	filePath    string
	sizeBytes   int64
	modTimeNano int64
	reader      *pmtilesReader
	refs        int64
	retired     bool
}

type pmtilesReaderPool struct {
	mu      sync.Mutex
	readers map[string]*cachedPMTilesDiskReader
}

var defaultPMTilesReaderPool = &pmtilesReaderPool{
	readers: make(map[string]*cachedPMTilesDiskReader),
}

func (p *pmtilesReaderPool) acquire(resolved resolvedPMTilesSource) (*pmtilesReader, func(), error) {
	if resolved.filePath == "" {
		if _, _, _, valid := getEmbeddedOverviewMeta(); !valid || embeddedOverviewReader == nil {
			return nil, func() {}, errors.New("embedded overview PMTiles reader is unavailable")
		}
		return embeddedOverviewReader, func() {}, nil
	}

	modNano := resolved.modTime.UTC().UnixNano()
	p.mu.Lock()
	if cur, ok := p.readers[resolved.filePath]; ok {
		if cur.sizeBytes == resolved.sizeBytes && cur.modTimeNano == modNano && !cur.retired {
			cur.refs++
			p.mu.Unlock()
			return cur.reader, func() { p.release(cur) }, nil
		}
		cur.retired = true
		var toClose *pmtilesReader
		if cur.refs == 0 {
			toClose = cur.reader
		}
		delete(p.readers, resolved.filePath)
		p.mu.Unlock()
		if toClose != nil {
			_ = toClose.Close()
		}
	} else {
		p.mu.Unlock()
	}

	rdr, err := openPMTilesReaderFromFile(resolved.filePath)
	if err != nil {
		return nil, func() {}, err
	}

	p.mu.Lock()
	if cur, ok := p.readers[resolved.filePath]; ok && cur.sizeBytes == resolved.sizeBytes && cur.modTimeNano == modNano && !cur.retired {
		cur.refs++
		p.mu.Unlock()
		_ = rdr.Close()
		return cur.reader, func() { p.release(cur) }, nil
	}
	if len(p.readers) >= 32 {
		for k, old := range p.readers {
			old.retired = true
			if old.refs == 0 {
				_ = old.reader.Close()
			}
			delete(p.readers, k)
		}
	}
	entry := &cachedPMTilesDiskReader{
		filePath:    resolved.filePath,
		sizeBytes:   resolved.sizeBytes,
		modTimeNano: modNano,
		reader:      rdr,
		refs:        1,
	}
	p.readers[resolved.filePath] = entry
	p.mu.Unlock()
	return entry.reader, func() { p.release(entry) }, nil
}

func (p *pmtilesReaderPool) release(entry *cachedPMTilesDiskReader) {
	if entry == nil {
		return
	}
	var toClose *pmtilesReader
	p.mu.Lock()
	if entry.refs > 0 {
		entry.refs--
	}
	if entry.refs == 0 && entry.retired {
		toClose = entry.reader
		entry.reader = nil
	}
	p.mu.Unlock()
	if toClose != nil {
		_ = toClose.Close()
	}
}

func formatPMTilesDiskETag(sizeBytes, modTimeNano int64) string {
	return fmt.Sprintf(`"pm-%x-%x"`, sizeBytes, modTimeNano)
}

func etagMatchesHeader(ifNoneMatch, etag string) bool {
	if strings.TrimSpace(ifNoneMatch) == "" || strings.TrimSpace(etag) == "" {
		return false
	}
	for _, candidate := range strings.Split(ifNoneMatch, ",") {
		trimmed := strings.TrimSpace(candidate)
		if trimmed == "*" || trimmed == etag || strings.TrimPrefix(trimmed, "W/") == etag {
			return true
		}
	}
	return false
}

// AppendVaryAcceptEncoding ensures Accept-Encoding is present in the Vary response header without duplicates.
func AppendVaryAcceptEncoding(h http.Header) {
	if h == nil {
		return
	}
	for _, existing := range h.Values("Vary") {
		for _, part := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "Accept-Encoding") {
				return
			}
		}
	}
	h.Add("Vary", "Accept-Encoding")
}

// ClientAcceptsGzip reports whether an HTTP Accept-Encoding header accepts gzip per RFC 9110 §12.5.3.
// Explicit gzip/x-gzip q-values (including q=0 / q=0.0 / q=0.00) take precedence over wildcard "*".
func ClientAcceptsGzip(acceptEncoding string) bool {
	if strings.TrimSpace(acceptEncoding) == "" {
		return false
	}
	var (
		explicitSeen bool
		explicitZero bool
		explicitPos  bool
		wildcardSeen bool
		wildcardPos  bool
	)
	for _, rawPart := range strings.Split(acceptEncoding, ",") {
		part := strings.TrimSpace(rawPart)
		if part == "" {
			continue
		}
		segments := strings.Split(part, ";")
		coding := strings.TrimSpace(strings.ToLower(segments[0]))
		if coding != "gzip" && coding != "x-gzip" && coding != "*" {
			continue
		}
		q := 1.0
		validQ := true
		for _, rawParam := range segments[1:] {
			param := strings.TrimSpace(rawParam)
			if param == "" {
				continue
			}
			k, v, hasEq := strings.Cut(param, "=")
			if !hasEq || !strings.EqualFold(strings.TrimSpace(k), "q") {
				continue
			}
			parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 || parsed > 1 {
				validQ = false
				break
			}
			q = parsed
		}
		if !validQ {
			continue
		}
		if coding == "*" {
			wildcardSeen = true
			if q > 0 {
				wildcardPos = true
			}
			continue
		}
		explicitSeen = true
		if q == 0 {
			explicitZero = true
		} else {
			explicitPos = true
		}
	}
	if explicitSeen {
		return explicitPos && !explicitZero
	}
	return wildcardSeen && wildcardPos
}

func requestAcceptsGzip(r *http.Request) bool {
	if r == nil {
		return false
	}
	vals := r.Header.Values("Accept-Encoding")
	if len(vals) == 0 {
		return false
	}
	return ClientAcceptsGzip(strings.Join(vals, ","))
}

func validatePMTilesBasename(raw string) (string, bool) {
	if raw == "" || strings.ContainsAny(raw, "/\\\x00") || strings.Contains(raw, "..") {
		return "", false
	}
	base := filepath.Base(raw)
	if base != raw || base == "." || base == ".." || base == ".pmtiles" {
		return "", false
	}
	if !strings.HasSuffix(strings.ToLower(base), ".pmtiles") {
		return "", false
	}
	for _, r := range base {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return "", false
		}
	}
	return base, true
}

const maxPMTilesRootDirBytes = 16 * 1024 * 1024

func validatePMTilesHeaderAndRootDir(
	hdr pmtilesHeaderV3,
	totalBytes int64,
	readChunk func(offset, length uint64) ([]byte, error),
) (minZ, maxZ int, err error) {
	if totalBytes < 127 {
		return 0, 0, errors.New("PMTiles archive is shorter than 127-byte header")
	}
	uSize := uint64(totalBytes)
	if hdr.minZoom > hdr.maxZoom || hdr.maxZoom > 30 {
		return 0, 0, fmt.Errorf("invalid PMTiles zoom bounds z%d..z%d", hdr.minZoom, hdr.maxZoom)
	}
	if hdr.internalCompression != 1 && hdr.internalCompression != 2 {
		return 0, 0, fmt.Errorf("unsupported PMTiles internal compression %d", hdr.internalCompression)
	}
	if hdr.tileCompression < 1 || hdr.tileCompression > 4 {
		return 0, 0, fmt.Errorf("unsupported PMTiles tile compression %d", hdr.tileCompression)
	}
	if hdr.rootDirOffset < 127 || hdr.rootDirBytes == 0 || hdr.rootDirBytes > maxPMTilesRootDirBytes ||
		hdr.rootDirOffset > uSize || hdr.rootDirBytes > uSize-hdr.rootDirOffset {
		return 0, 0, errors.New("PMTiles root directory range is out of bounds")
	}
	if hdr.jsonMetadataBytes > 0 && (hdr.jsonMetadataOffset < 127 || hdr.jsonMetadataOffset > uSize || hdr.jsonMetadataBytes > uSize-hdr.jsonMetadataOffset) {
		return 0, 0, errors.New("PMTiles metadata range is out of bounds")
	}
	if hdr.leafDirsBytes > 0 && (hdr.leafDirsOffset < 127 || hdr.leafDirsOffset > uSize || hdr.leafDirsBytes > uSize-hdr.leafDirsOffset) {
		return 0, 0, errors.New("PMTiles leaf directory range is out of bounds")
	}
	if hdr.tileDataBytes == 0 || hdr.tileDataOffset < 127 || hdr.tileDataOffset > uSize || hdr.tileDataBytes > uSize-hdr.tileDataOffset {
		return 0, 0, errors.New("PMTiles tile data range is out of bounds")
	}
	rootRaw, err := readChunk(hdr.rootDirOffset, hdr.rootDirBytes)
	if err != nil {
		return 0, 0, fmt.Errorf("read PMTiles root directory: %w", err)
	}
	rootDecomp, err := decompressPMTilesChunk(rootRaw, hdr.internalCompression)
	if err != nil {
		return 0, 0, fmt.Errorf("decompress PMTiles root directory: %w", err)
	}
	entries, err := parsePMTilesDirectory(rootDecomp)
	if err != nil {
		return 0, 0, fmt.Errorf("parse PMTiles root directory: %w", err)
	}
	if len(entries) == 0 {
		return 0, 0, errors.New("PMTiles root directory contains zero tile entries")
	}
	return int(hdr.minZoom), int(hdr.maxZoom), nil
}

func validatePMTilesArchiveBytes(data []byte) (minZ, maxZ int, err error) {
	if len(data) < 127 {
		return 0, 0, errors.New("PMTiles archive buffer is shorter than 127 bytes")
	}
	hdr, err := parsePMTilesHeaderV3(data[:127])
	if err != nil {
		return 0, 0, err
	}
	return validatePMTilesHeaderAndRootDir(hdr, int64(len(data)), func(offset, length uint64) ([]byte, error) {
		return data[offset : offset+length], nil
	})
}

func validatePMTilesArchiveFile(path string) (sizeBytes int64, modTime time.Time, minZ, maxZ int, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, time.Time{}, 0, 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, time.Time{}, 0, 0, errors.New("PMTiles path is not a regular file")
	}
	if info.Size() < 127 {
		return info.Size(), info.ModTime().UTC(), 0, 0, errors.New("PMTiles file is shorter than 127 bytes")
	}
	f, err := os.Open(path)
	if err != nil {
		return info.Size(), info.ModTime().UTC(), 0, 0, err
	}
	defer f.Close()
	var hdrBuf [127]byte
	if _, err := io.ReadFull(f, hdrBuf[:]); err != nil {
		return info.Size(), info.ModTime().UTC(), 0, 0, err
	}
	hdr, err := parsePMTilesHeaderV3(hdrBuf[:])
	if err != nil {
		return info.Size(), info.ModTime().UTC(), 0, 0, err
	}
	minZ, maxZ, err = validatePMTilesHeaderAndRootDir(hdr, info.Size(), func(offset, length uint64) ([]byte, error) {
		buf := make([]byte, length)
		if _, rErr := f.ReadAt(buf, int64(offset)); rErr != nil {
			return nil, rErr
		}
		return buf, nil
	})
	if err != nil {
		return info.Size(), info.ModTime().UTC(), 0, 0, err
	}
	return info.Size(), info.ModTime().UTC(), minZ, maxZ, nil
}

// ResolveSpatialExtraDirs discovers optional offline PMTiles directories strictly from
// VPRO_SPATIAL_ASSETS_DIR (supporting filepath.SplitList), optional configured paths
// (e.g. config.yml Spatial.AssetsDir), and read-only bundle resource locations adjacent
// to os.Executable().
func ResolveSpatialExtraDirs(configured ...string) []string {
	var candidates []string
	if envVal := strings.TrimSpace(os.Getenv(SpatialAssetsEnvVar)); envVal != "" {
		for _, item := range filepath.SplitList(envVal) {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				candidates = append(candidates, trimmed)
			}
		}
	}
	for _, raw := range configured {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			candidates = append(candidates, trimmed)
		}
	}
	if exePath, err := os.Executable(); err == nil && strings.TrimSpace(exePath) != "" {
		resolvedExe := exePath
		if eval, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil && eval != "" {
			resolvedExe = eval
		}
		exeDir := filepath.Dir(resolvedExe)
		candidates = append(candidates,
			filepath.Join(exeDir, "maps"),
			filepath.Join(exeDir, "..", "Resources", "maps"),
			filepath.Join(exeDir, "..", "share", "vpro", "maps"),
		)
	}
	seen := make(map[string]struct{}, len(candidates))
	out := make([]string, 0, len(candidates))
	for _, c := range candidates {
		clean := filepath.Clean(c)
		if clean == "" || clean == "." {
			continue
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		if info, err := os.Stat(clean); err == nil && info.IsDir() {
			seen[clean] = struct{}{}
			out = append(out, clean)
		}
	}
	return out
}

func resolveValidDiskPMTiles(candidate string, info os.FileInfo) (sizeBytes int64, modTime time.Time, minZ, maxZ int, etag string, ok bool) {
	size := info.Size()
	mod := info.ModTime().UTC()
	modNano := mod.UnixNano()
	if meta, hit := defaultPMTilesMetaCache.get(candidate, size, modNano); hit {
		return meta.sizeBytes, mod, meta.minZoom, meta.maxZoom, meta.etag, true
	}
	sBytes, mTime, mz, xz, vErr := validatePMTilesArchiveFile(candidate)
	if vErr != nil {
		defaultPMTilesMetaCache.delete(candidate)
		return 0, time.Time{}, 0, 0, "", false
	}
	tag := formatPMTilesDiskETag(sBytes, mTime.UTC().UnixNano())
	defaultPMTilesMetaCache.put(candidate, pmtilesCachedFileMeta{
		sizeBytes:   sBytes,
		modTimeNano: mTime.UTC().UnixNano(),
		minZoom:     mz,
		maxZoom:     xz,
		etag:        tag,
	})
	return sBytes, mTime, mz, xz, tag, true
}

func resolvePMTilesArchive(name, dataDir string, extraDirs []string) (resolvedPMTilesSource, bool) {
	clean, ok := validatePMTilesBasename(name)
	if !ok {
		return resolvedPMTilesSource{}, false
	}
	isOverviewName := strings.EqualFold(clean, PMTilesOverviewArchiveName)
	hadCorruptLocal := false

	// 1. Check <dataDir>/maps/<name>.pmtiles
	if strings.TrimSpace(dataDir) != "" {
		candidate := filepath.Join(dataDir, "maps", clean)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			if sizeBytes, modTime, minZ, maxZ, etag, valid := resolveValidDiskPMTiles(candidate, info); valid {
				return resolvedPMTilesSource{
					filePath:       candidate,
					modTime:        modTime,
					sizeBytes:      sizeBytes,
					etag:           etag,
					source:         "dataDir",
					fullResolution: !isOverviewName && maxZ > 6,
					minZoom:        minZ,
					maxZoom:        maxZ,
				}, true
			}
			hadCorruptLocal = true
		}
	}

	// 2. Check extraDirs/<name>.pmtiles (and extraDirs/maps/<name>.pmtiles)
	for _, rawDir := range extraDirs {
		dir := strings.TrimSpace(rawDir)
		if dir == "" {
			continue
		}
		for _, candidate := range []string{filepath.Join(dir, clean), filepath.Join(dir, "maps", clean)} {
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
				if sizeBytes, modTime, minZ, maxZ, etag, valid := resolveValidDiskPMTiles(candidate, info); valid {
					warn := ""
					if hadCorruptLocal {
						warn = fmt.Sprintf("Local map archive %s in your maps folder is unreadable or incomplete; loaded valid map archive from configured map assets instead.", clean)
					}
					return resolvedPMTilesSource{
						filePath:       candidate,
						modTime:        modTime,
						sizeBytes:      sizeBytes,
						etag:           etag,
						source:         "extraDir",
						fullResolution: !isOverviewName && maxZ > 6,
						minZoom:        minZ,
						maxZoom:        maxZ,
						warning:        warn,
					}, true
				}
				hadCorruptLocal = true
			}
		}
	}

	// 3. Embedded overview fallback for bc-overview.pmtiles or absent/corrupt provincial archives
	canFallbackToEmbedded := isOverviewName ||
		strings.EqualFold(clean, PMTilesBGCArchiveName) ||
		strings.EqualFold(clean, PMTilesAdminArchiveName)
	if canFallbackToEmbedded {
		if minZ, maxZ, etag, valid := getEmbeddedOverviewMeta(); valid {
			warn := ""
			if hadCorruptLocal {
				warn = fmt.Sprintf("Local map archive %s is unreadable or incomplete; using the built-in BC overview map (z%d..%d) instead.", clean, minZ, maxZ)
			}
			return resolvedPMTilesSource{
				embedded:         resources.BCOverviewPMTiles,
				modTime:          time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
				sizeBytes:        int64(len(resources.BCOverviewPMTiles)),
				etag:             etag,
				source:           "embedded-overview",
				fullResolution:   false,
				fallbackOverview: !isOverviewName,
				minZoom:          minZ,
				maxZoom:          maxZ,
				warning:          warn,
			}, true
		}
	}

	if hadCorruptLocal {
		return resolvedPMTilesSource{
			source:  "missing",
			warning: fmt.Sprintf("Local map archive %s is unreadable or incomplete.", clean),
		}, false
	}
	return resolvedPMTilesSource{}, false
}

// BuildPMTilesManifest inspects dataDir, extraDirs, and the embedded overview archive.
func BuildPMTilesManifest(dataDir string, extraDirs ...string) PMTilesManifest {
	names := make(map[string]struct{}, len(defaultKnownPMTilesArchives))
	for _, n := range defaultKnownPMTilesArchives {
		names[n] = struct{}{}
	}
	scanDir := func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if clean, ok := validatePMTilesBasename(e.Name()); ok {
				names[clean] = struct{}{}
			}
		}
	}
	if strings.TrimSpace(dataDir) != "" {
		scanDir(filepath.Join(dataDir, "maps"))
	}
	for _, d := range extraDirs {
		if strings.TrimSpace(d) != "" {
			scanDir(d)
			scanDir(filepath.Join(d, "maps"))
		}
	}

	sortedNames := make([]string, 0, len(names))
	for n := range names {
		sortedNames = append(sortedNames, n)
	}
	sort.Strings(sortedNames)

	archives := make(map[string]PMTilesArchiveStatus, len(sortedNames))
	ordered := make([]PMTilesArchiveStatus, 0, len(sortedNames))
	for _, name := range sortedNames {
		resolved, ok := resolvePMTilesArchive(name, dataDir, extraDirs)
		status := PMTilesArchiveStatus{
			Name:    name,
			URL:     "/maps/" + name,
			Warning: resolved.warning,
		}
		if ok {
			status.Source = resolved.source
			status.Available = true
			status.FullResolution = resolved.fullResolution
			status.FallbackOverview = resolved.fallbackOverview
			status.MinZoom = resolved.minZoom
			status.MaxZoom = resolved.maxZoom
			status.SizeBytes = resolved.sizeBytes
		} else {
			status.Source = "missing"
		}
		archives[name] = status
		ordered = append(ordered, status)
	}
	return PMTilesManifest{
		SchemaVersion: 1,
		Archives:      archives,
		Ordered:       ordered,
	}
}

func parseBGCTilePath(rel string) (z, x, y int, ok bool) {
	parts := strings.Split(rel, "/")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	yPart := parts[2]
	if !strings.HasSuffix(strings.ToLower(yPart), ".pbf") {
		return 0, 0, 0, false
	}
	yStr := yPart[:len(yPart)-4]
	parseUintPart := func(s string) (int, bool) {
		if s == "" || len(s) > 10 {
			return 0, false
		}
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return 0, false
			}
		}
		v, err := strconv.Atoi(s)
		if err != nil || v < 0 {
			return 0, false
		}
		return v, true
	}
	var okZ, okX, okY bool
	z, okZ = parseUintPart(parts[0])
	x, okX = parseUintPart(parts[1])
	y, okY = parseUintPart(yStr)
	if !okZ || !okX || !okY {
		return 0, 0, 0, false
	}
	return z, x, y, true
}

func serveBGCTileRequest(w http.ResponseWriter, r *http.Request, rawURI string, cache *BGCTileCache) {
	lowerURI := strings.ToLower(rawURI)
	if strings.Contains(lowerURI, "%2e") || strings.Contains(lowerURI, "%2f") || strings.Contains(lowerURI, "%5c") || strings.Contains(rawURI, "..") {
		http.Error(w, "invalid BGC tile path", http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, "/bgc-tiles/")
	z, x, y, ok := parseBGCTilePath(rel)
	if !ok {
		http.Error(w, "invalid BGC tile coordinates", http.StatusBadRequest)
		return
	}
	if err := validateBGCTileCoords(z, x, y); err != nil {
		http.Error(w, "invalid BGC tile coordinates", http.StatusBadRequest)
		return
	}
	if !tileIntersectsBBox(z, x, y, BCProvincialBounds) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if cache == nil {
		http.Error(w, "BGC tile cache is unavailable", http.StatusServiceUnavailable)
		return
	}
	data, etag, isEmpty, err := cache.getOrFetchTileView(r.Context(), z, x, y)
	if err != nil {
		if errors.Is(err, ErrInvalidBGCTileCoords) {
			http.Error(w, "invalid BGC tile coordinates", http.StatusBadRequest)
			return
		}
		if r.Context().Err() != nil {
			return
		}
		http.Error(w, "BGC tile is not cached locally and upstream tile server is unreachable", http.StatusBadGateway)
		return
	}
	if isEmpty || len(data) == 0 {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		AppendVaryAcceptEncoding(w.Header())
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	AppendVaryAcceptEncoding(w.Header())
	if etag != "" {
		w.Header().Set("ETag", etag)
		if etagMatchesHeader(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	payload := data
	contentEncoding := ""
	if IsGzipPayload(data) {
		if requestAcceptsGzip(r) {
			contentEncoding = "gzip"
		} else {
			decomp, dErr := gunzipBoundedTilePayload(data)
			if dErr != nil {
				http.Error(w, "failed to decompress BGC tile", http.StatusInternalServerError)
				return
			}
			payload = decomp
		}
	}
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if contentEncoding != "" {
		w.Header().Set("Content-Encoding", contentEncoding)
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(payload)
	}
}

func parsePMTilesVectorTilePath(rel string) (archive string, z, x, y int, ok bool) {
	parts := strings.Split(rel, "/")
	if len(parts) != 4 {
		return "", 0, 0, 0, false
	}
	archive = parts[0]
	yPart := parts[3]
	if !strings.HasSuffix(strings.ToLower(yPart), ".pbf") {
		return "", 0, 0, 0, false
	}
	yStr := yPart[:len(yPart)-4]
	z, okZ := parseStrictTileInt(parts[1])
	x, okX := parseStrictTileInt(parts[2])
	y, okY := parseStrictTileInt(yStr)
	if !okZ || !okX || !okY || z > 30 {
		return "", 0, 0, 0, false
	}
	limit := 1 << uint(z)
	if x >= limit || y >= limit {
		return "", 0, 0, 0, false
	}
	return archive, z, x, y, true
}

// ServePMTilesVectorTile serves an individual MVT tile ({z}/{x}/{y}.pbf) directly from a cached PMTiles v3 archive
// with version-gated Cache-Control, strong ETag, 304 Not Modified, HEAD, Vary: Accept-Encoding, and negotiated gzip passthrough.
func ServePMTilesVectorTile(w http.ResponseWriter, r *http.Request, archive string, z, x, y int, dataDir string, extraDirs []string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if z < 0 || z > 30 {
		http.Error(w, "invalid PMTiles tile coordinates", http.StatusBadRequest)
		return
	}
	limit := 1 << uint(z)
	if x < 0 || x >= limit || y < 0 || y >= limit {
		http.Error(w, "invalid PMTiles tile coordinates", http.StatusBadRequest)
		return
	}

	archiveFile := strings.TrimSuffix(archive, ".pmtiles") + ".pmtiles"
	clean, valid := validatePMTilesBasename(archiveFile)
	if !valid {
		http.Error(w, "invalid PMTiles archive basename", http.StatusBadRequest)
		return
	}
	resolved, found := resolvePMTilesArchive(clean, dataDir, extraDirs)
	if !found {
		http.NotFound(w, r)
		return
	}

	cacheControl := "public, max-age=3600, must-revalidate"
	if resolved.source != "embedded-overview" && strings.TrimSpace(r.URL.Query().Get("v")) != "" {
		cacheControl = "public, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("X-VPro-PMTiles-Source", resolved.source)
	AppendVaryAcceptEncoding(w.Header())

	if z < resolved.minZoom || z > resolved.maxZoom {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	rawTag := strings.Trim(resolved.etag, `"`)
	tileETag := ""
	if rawTag != "" {
		tileETag = fmt.Sprintf(`"%s-%d-%d-%d"`, rawTag, z, x, y)
		w.Header().Set("ETag", tileETag)
		if etagMatchesHeader(r.Header.Get("If-None-Match"), tileETag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}

	rdr, release, err := defaultPMTilesReaderPool.acquire(resolved)
	if err != nil {
		http.Error(w, "failed to open PMTiles archive", http.StatusInternalServerError)
		return
	}
	raw, compression, tileFound, err := rdr.getRawTileZXY(z, x, y)
	release()
	if err != nil {
		http.Error(w, "failed to read PMTiles tile", http.StatusInternalServerError)
		return
	}
	if !tileFound || len(raw) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	acceptsGzip := requestAcceptsGzip(r)
	payload := raw
	isGzip := compression == 2 || (compression == 1 && IsGzipPayload(raw))
	contentEncoding := ""
	switch {
	case compression != 1 && compression != 2:
		// Brotli (3), Zstd (4), or other archive compression: decompress so we never send raw
		// compressed bytes without a matching Content-Encoding header.
		decomp, dErr := decompressPMTilesChunk(raw, compression)
		if dErr != nil {
			http.Error(w, "failed to decompress PMTiles tile", http.StatusInternalServerError)
			return
		}
		payload = decomp
	case isGzip && acceptsGzip:
		contentEncoding = "gzip"
	case isGzip && !acceptsGzip:
		decomp, dErr := decompressPMTilesChunk(raw, 2)
		if dErr != nil {
			http.Error(w, "failed to decompress PMTiles tile", http.StatusInternalServerError)
			return
		}
		payload = decomp
	}

	w.Header().Set("Content-Type", "application/x-protobuf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if contentEncoding != "" {
		w.Header().Set("Content-Encoding", contentEncoding)
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(payload)
	}
}

// NewPMTilesAssetHandler wraps Wails' asset file server to serve /maps/<name>.pmtiles
// with RFC 7233 HTTP Range (206 Partial Content) support and /maps/manifest.json.
func NewPMTilesAssetHandler(fallback http.Handler, dataDir string, extraDirs ...string) http.Handler {
	copiedExtra := append([]string(nil), extraDirs...)
	return NewDynamicPMTilesAssetHandler(fallback, dataDir, func() []string { return copiedExtra })
}

// NewDynamicPMTilesAssetHandler wraps Wails' asset file server using a dynamic extraDirs provider
// so config.yml Spatial.AssetsDir updates and startup recovery take effect immediately.
// When an optional BGCTileCache is supplied, /bgc-tiles/{z}/{x}/{y}.pbf streams and caches live
// BC_BGC_v13_26 vector tiles locally for offline fieldwork.
func NewDynamicPMTilesAssetHandler(fallback http.Handler, dataDir string, getExtraDirs func() []string, tileCache ...*BGCTileCache) http.Handler {
	var activeBGCCache *BGCTileCache
	if len(tileCache) > 0 {
		activeBGCCache = tileCache[0]
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var copiedExtra []string
		if getExtraDirs != nil {
			copiedExtra = getExtraDirs()
		}
		rawURI := r.URL.EscapedPath()
		if rawURI == "" {
			rawURI = r.URL.Path
		}
		if strings.HasPrefix(rawURI, "/bgc-tiles/") || rawURI == "/bgc-tiles" {
			serveBGCTileRequest(w, r, rawURI, activeBGCCache)
			return
		}
		lowerURI := strings.ToLower(rawURI)
		if strings.HasPrefix(rawURI, "/maps/") || rawURI == "/maps" {
			// Reject encoded traversal sequences before URL path normalization.
			if strings.Contains(lowerURI, "%2e") || strings.Contains(lowerURI, "%2f") || strings.Contains(lowerURI, "%5c") || strings.Contains(rawURI, "..") {
				http.Error(w, "invalid map archive path", http.StatusBadRequest)
				return
			}
			rel := strings.TrimPrefix(r.URL.Path, "/maps/")
			if rel == "bc-proxy" || strings.HasPrefix(rel, "bc-proxy/") {
				serveBCGovMapProxy(w, r, defaultBCGovProxyConfig())
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if rel == "manifest.json" {
				manifest := BuildPMTilesManifest(dataDir, copiedExtra...)
				payload, err := json.Marshal(manifest)
				if err != nil {
					http.Error(w, "failed to encode manifest", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache")
				http.ServeContent(w, r, "manifest.json", time.Time{}, bytes.NewReader(payload))
				return
			}
			if strings.HasSuffix(strings.ToLower(rel), ".pbf") {
				archive, z, x, y, ok := parsePMTilesVectorTilePath(rel)
				if !ok {
					http.Error(w, "invalid PMTiles tile path", http.StatusBadRequest)
					return
				}
				ServePMTilesVectorTile(w, r, archive, z, x, y, dataDir, copiedExtra)
				return
			}
			clean, valid := validatePMTilesBasename(rel)
			if !valid {
				http.Error(w, "invalid PMTiles archive basename", http.StatusBadRequest)
				return
			}
			resolved, found := resolvePMTilesArchive(clean, dataDir, copiedExtra)
			if !found {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", PMTilesContentType)
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			w.Header().Set("X-VPro-PMTiles-Source", resolved.source)
			if resolved.etag != "" {
				w.Header().Set("ETag", resolved.etag)
			}
			if resolved.filePath != "" {
				f, err := os.Open(resolved.filePath)
				if err != nil {
					http.NotFound(w, r)
					return
				}
				defer f.Close()
				http.ServeContent(w, r, clean, resolved.modTime, f)
				return
			}
			http.ServeContent(w, r, clean, resolved.modTime, bytes.NewReader(resolved.embedded))
			return
		}
		if fallback != nil {
			fallback.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}
