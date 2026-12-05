package resources

import (
	"bytes"
	"embed"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

//go:embed Sample.db
var SampleDB []byte

//go:embed vlists.db
var VListsDB []byte

//go:embed database-family/*.db
var rawDatabaseFamilyFS embed.FS

//go:embed config.init.yml
var ConfigInitYML []byte

//go:embed bec.db
var BECDB []byte

//go:embed bec-provenance.json
var BECProvenanceJSON []byte

//go:embed working-unit.db
var WorkingUnitDB []byte

//go:embed working-unit-provenance.json
var WorkingUnitProvenanceJSON []byte

//go:embed site-codes.db
var SiteCodesDB []byte

//go:embed site-codes-provenance.json
var SiteCodesProvenanceJSON []byte

//go:embed soil-codes.db
var SoilCodesDB []byte

//go:embed soil-codes-provenance.json
var SoilCodesProvenanceJSON []byte

//go:embed parent-codes.db
var ParentCodesDB []byte

//go:embed parent-codes-provenance.json
var ParentCodesProvenanceJSON []byte

//go:embed geology-codes.db
var GeologyCodesDB []byte

//go:embed geology-codes-provenance.json
var GeologyCodesProvenanceJSON []byte

//go:embed region-codes.db
var RegionCodesDB []byte

//go:embed region-codes-provenance.json
var RegionCodesProvenanceJSON []byte

//go:embed plot-quality-site.db
var PlotQualitySiteDB []byte

//go:embed plot-quality-site-provenance.json
var PlotQualitySiteProvenanceJSON []byte

//go:embed standards-2026-provenance.json
var Standards2026ProvenanceJSON []byte

//go:embed help_bundle.json
var HelpBundleJSON []byte

//go:embed web_rpc_allowlist.json
var WebRPCAllowlistJSON []byte

//go:embed project-metadata-template.json
var ProjectMetadataTemplateJSON []byte

//go:embed fs1333-sivi-layout.json
var FS1333SIVILayoutJSON []byte

//go:embed fs882-two-page-layout.json
var FS882TwoPageLayoutJSON []byte

//go:embed fs882-two-page-chars-layout.json
var FS882TwoPageCHARSLayoutJSON []byte

//go:embed maps/bc-overview.pmtiles
var BCOverviewPMTiles []byte

//go:embed fonts/LiberationSans-Regular.ttf
var LiberationSansRegularTTF []byte

//go:embed fonts/LiberationSans-Bold.ttf
var LiberationSansBoldTTF []byte

//go:embed vpro64/V7mdlImportSQLite.bas
var VPro64ImportBridgeBAS []byte

//go:embed vpro64/README.txt
var VPro64ImportBridgeREADME []byte

type prefixedFSInner interface {
	fs.ReadFileFS
	fs.ReadDirFS
}

type singleFileInfo struct {
	name string
	size int64
	dir  bool
}

func (i singleFileInfo) Name() string { return i.name }
func (i singleFileInfo) Size() int64  { return i.size }
func (i singleFileInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
func (i singleFileInfo) ModTime() time.Time { return time.Time{} }
func (i singleFileInfo) IsDir() bool        { return i.dir }
func (i singleFileInfo) Sys() any           { return nil }

type singleFileHandle struct {
	info   singleFileInfo
	reader *bytes.Reader
}

func (f *singleFileHandle) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *singleFileHandle) Read(p []byte) (int, error) { return f.reader.Read(p) }
func (f *singleFileHandle) Close() error               { return nil }

type singleDirHandle struct {
	info    singleFileInfo
	entries []fs.DirEntry
	offset  int
}

func (d *singleDirHandle) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *singleDirHandle) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.info.name, Err: fs.ErrInvalid}
}
func (d *singleDirHandle) Close() error { return nil }
func (d *singleDirHandle) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		out := append([]fs.DirEntry(nil), d.entries[d.offset:]...)
		d.offset = len(d.entries)
		return out, nil
	}
	if d.offset >= len(d.entries) {
		return nil, io.EOF
	}
	end := d.offset + n
	if end > len(d.entries) {
		end = len(d.entries)
	}
	out := append([]fs.DirEntry(nil), d.entries[d.offset:end]...)
	d.offset = end
	return out, nil
}

// singleFileFS exposes an already-embedded []byte as a read-only io/fs filesystem
// without embedding a second copy of the file bytes into the compiled binary.
type singleFileFS struct {
	name string
	data []byte
}

func newSingleFileFS(name string, data []byte) *singleFileFS {
	return &singleFileFS{name: name, data: data}
}

func (s *singleFileFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		entry := fs.FileInfoToDirEntry(singleFileInfo{name: s.name, size: int64(len(s.data))})
		return &singleDirHandle{
			info:    singleFileInfo{name: ".", dir: true},
			entries: []fs.DirEntry{entry},
		}, nil
	}
	if name == s.name {
		return &singleFileHandle{
			info:   singleFileInfo{name: s.name, size: int64(len(s.data))},
			reader: bytes.NewReader(s.data),
		}, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (s *singleFileFS) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrInvalid}
	}
	if name == s.name {
		return bytes.Clone(s.data), nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (s *singleFileFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return []fs.DirEntry{fs.FileInfoToDirEntry(singleFileInfo{name: s.name, size: int64(len(s.data))})}, nil
	}
	if name == s.name {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// PrefixedFS wraps an embedded filesystem inside resources/ so callers passing
// either "resources/foo" or "foo" resolve identically.
type PrefixedFS struct {
	inner prefixedFSInner
}

func trimResourcesPrefix(name string) string {
	return strings.TrimPrefix(name, "resources/")
}

func (p PrefixedFS) Open(name string) (fs.File, error) {
	if p.inner == nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return p.inner.Open(trimResourcesPrefix(name))
}

func (p PrefixedFS) ReadFile(name string) ([]byte, error) {
	if p.inner == nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return p.inner.ReadFile(trimResourcesPrefix(name))
}

func (p PrefixedFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if p.inner == nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return p.inner.ReadDir(trimResourcesPrefix(name))
}

var (
	SampleFiles      = PrefixedFS{inner: newSingleFileFS("Sample.db", SampleDB)}
	VListsFiles      = PrefixedFS{inner: newSingleFileFS("vlists.db", VListsDB)}
	DatabaseFamilyFS = PrefixedFS{inner: rawDatabaseFamilyFS}
)

// Path joins relative path segments onto RepoRoot().
func Path(elem ...string) string {
	parts := make([]string, 0, len(elem)+1)
	parts = append(parts, RepoRoot())
	parts = append(parts, elem...)
	return filepath.Join(parts...)
}
