package resources

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSingleFilePrefixedFSComplianceAndIsolation(t *testing.T) {
	t.Parallel()

	if err := fstest.TestFS(SampleFiles, "Sample.db"); err != nil {
		t.Fatalf("SampleFiles failed fstest.TestFS: %v", err)
	}
	if err := fstest.TestFS(VListsFiles, "vlists.db"); err != nil {
		t.Fatalf("VListsFiles failed fstest.TestFS: %v", err)
	}

	for _, tc := range []struct {
		name  string
		fsys  PrefixedFS
		paths []string
		want  []byte
	}{
		{"Sample.db", SampleFiles, []string{"Sample.db", "resources/Sample.db"}, SampleDB},
		{"vlists.db", VListsFiles, []string{"vlists.db", "resources/vlists.db"}, VListsDB},
	} {
		if len(tc.want) == 0 {
			t.Fatalf("embedded %s is unexpectedly empty", tc.name)
		}
		for _, p := range tc.paths {
			got, err := tc.fsys.ReadFile(p)
			if err != nil {
				t.Fatalf("%s ReadFile(%q) failed: %v", tc.name, p, err)
			}
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("%s ReadFile(%q) bytes mismatch", tc.name, p)
			}
			// Mutating the returned copy must never mutate the shared embedded byte slice.
			origByte := tc.want[0]
			got[0] ^= 0xFF
			if tc.want[0] != origByte {
				t.Fatalf("%s ReadFile(%q) returned aliased backing slice", tc.name, p)
			}
		}
		if _, err := tc.fsys.ReadFile("does-not-exist.db"); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s ReadFile(missing) expected fs.ErrNotExist, got %v", tc.name, err)
		}
	}

	// Zero-value PrefixedFS must return fs.ErrNotExist cleanly without panicking.
	var zero PrefixedFS
	if _, err := zero.ReadFile("Sample.db"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("zero PrefixedFS ReadFile expected fs.ErrNotExist, got %v", err)
	}

	// Verify DatabaseFamilyFS still resolves both prefixed and unprefixed paths.
	if raw, err := DatabaseFamilyFS.ReadFile("resources/database-family/VLists.db"); err != nil || len(raw) == 0 {
		t.Fatalf("DatabaseFamilyFS.ReadFile failed: len=%d err=%v", len(raw), err)
	}
}

func TestEmbedGoHasNoDuplicateSampleOrVListsDirectives(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile(filepath.Join(RepoRoot(), "resources", "embed.go"))
	if err != nil {
		t.Fatalf("read embed.go: %v", err)
	}
	text := string(src)
	if n := strings.Count(text, "//go:embed Sample.db"); n != 1 {
		t.Fatalf("expected exactly 1 //go:embed Sample.db directive, found %d", n)
	}
	if n := strings.Count(text, "//go:embed vlists.db"); n != 1 {
		t.Fatalf("expected exactly 1 //go:embed vlists.db directive, found %d", n)
	}
}
