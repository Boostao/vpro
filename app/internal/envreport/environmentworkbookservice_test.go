package envreport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func workbookServiceFixture(t *testing.T, external bool) (*EnvironmentWorkbookService, vprocore.ProjectState) {
	t.Helper()
	contexts, state := envReportServiceFixture(t, external)
	service, err := NewEnvironmentWorkbookService(contexts)
	if err != nil {
		t.Fatal(err)
	}
	return service, state
}

func TestLongEnvironmentWorkbookServiceOwnedReviewExportAndCollision(t *testing.T) {
	t.Parallel()
	for _, external := range []bool{false, true} {
		service, state := workbookServiceFixture(t, external)
		before := vprotest.DatabaseBytes(t, service.contexts.Projects.Sqlite.Attachments)
		config, err := os.ReadFile(service.contexts.Projects.Preferences.Path)
		if err != nil {
			t.Fatal(err)
		}
		title := "  Literal workbook 😀  "
		review, err := service.GetReview(context.Background(), state.ContextID, vprotest.WorkbookRequest(t, LongEnvironmentRequest{title}))
		if err != nil || review == nil || review.Preview.ContextID != state.ContextID ||
			review.Preview.ProjectPath != state.ProjectPath || review.Preview.SUPath != state.SUPath ||
			len(review.Preview.Report.Fields) != 72 || len(review.Sheets) != 2 {
			t.Fatal("owned source review failed", review, err)
		}
		destination := filepath.Join(t.TempDir(), "report.xlsx")
		request := vprotest.WorkbookRequest(t, EnvironmentWorkbookExportRequest{title, review.ApprovalHash, destination})
		outcome, err := service.ExportReviewed(context.Background(), state.ContextID, request)
		if err != nil || outcome == nil || outcome.Status != "published" || outcome.SHA256 != review.WorkbookSHA256 {
			t.Fatal("reviewed workbook publication failed", outcome, err)
		}
		data, err := os.ReadFile(destination)
		if err != nil || len(data) != review.Bytes {
			t.Fatal("published length differs", len(data), err)
		}
		hash := sha256.Sum256(data)
		if hex.EncodeToString(hash[:]) != review.WorkbookSHA256 {
			t.Fatal("published bytes differ from reviewed workbook")
		}
		if outcome, err := service.ExportReviewed(context.Background(), state.ContextID, request); err != nil ||
			outcome == nil || outcome.Status != "not-published" || outcome.ErrorMessage == "" {
			t.Fatal("existing workbook replaced/replayed", outcome, err)
		}
		afterFile, err := os.ReadFile(destination)
		if err != nil || !bytes.Equal(data, afterFile) {
			t.Fatal("collision changed existing workbook", err)
		}
		vprotest.AssertProfileSUFiles(t, service.contexts, before)
		after, err := os.ReadFile(service.contexts.Projects.Preferences.Path)
		if err != nil || !bytes.Equal(config, after) {
			t.Fatal("workbook changed configuration", err)
		}
	}
}

func TestLongEnvironmentWorkbookServiceRawUnicodeAndScopeRefusal(t *testing.T) {
	t.Parallel()
	unowned, err := NewEnvironmentWorkbookService(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unowned.GetReview(context.Background(), "owned", `{"title":""}`); err == nil {
		t.Fatal("unavailable workflow published review")
	}
	service, state := workbookServiceFixture(t, false)
	for _, request := range []string{`{"title":"\ud800"}`, `{"title":"\udfff"}`, `{"title":"","extra":true}`, `{}`} {
		if review, err := service.GetReview(context.Background(), state.ContextID, request); err == nil || review != nil {
			t.Fatal("raw Unicode/shape repaired", review, err)
		}
	}
	review, err := service.GetReview(context.Background(), state.ContextID, `{"title":""}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []EnvironmentWorkbookExportRequest{
		{"", "BAD", filepath.Join(t.TempDir(), "report.xlsx")},
		{"", review.ApprovalHash, filepath.Join(t.TempDir(), "report.db")},
		{"changed", review.ApprovalHash, filepath.Join(t.TempDir(), "report.xlsx")},
	} {
		if outcome, err := service.ExportReviewed(context.Background(), state.ContextID, vprotest.WorkbookRequest(t, request)); err == nil || outcome != nil {
			t.Fatal("invalid approval/title/destination published", outcome, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.GetReview(ctx, state.ContextID, `{"title":""}`); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled request published review", err)
	}
	//lint:ignore SA1012 intentional nil-context guard test
	if _, err := service.GetReview(nil, state.ContextID, `{"title":""}`); err == nil {
		t.Fatal("nil context published")
	}
	owner := service.contexts.Projects.Sqlite
	owner.Selection.SU = "USysSuTableDynamic"
	if _, err := service.GetReview(context.Background(), state.ContextID, `{"title":""}`); err == nil {
		t.Fatal("unimplemented hierarchy scope published")
	}
}

func TestLongEnvironmentWorkbookServiceReadCleanupCancellationAndRetry(t *testing.T) {
	t.Parallel()
	for _, phase := range []string{"first-commit", "first-cleanup", "prelink-cleanup", "published-cleanup", "prelink-cancel", "published-cancel"} {
		t.Run(phase, func(t *testing.T) {
			t.Parallel()
			service, state := workbookServiceFixture(t, false)
			review, err := service.GetReview(context.Background(), state.ContextID, `{"title":""}`)
			if err != nil {
				t.Fatal(err)
			}
			before := vprotest.DatabaseBytes(t, service.contexts.Projects.Sqlite.Attachments)
			destination := filepath.Join(t.TempDir(), "report.xlsx")
			request := vprotest.WorkbookRequest(t, EnvironmentWorkbookExportRequest{"", review.ApprovalHash, destination})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			rejected, reads := errors.New("owned workbook snapshot cleanup refused"), 0
			hooks := environmentWorkbookHooks{
				snapshot: vprocore.PublicationReadSnapshotHooks{
					CommitRead: func(*sql.Tx) error {
						if phase == "first-commit" {
							return rejected
						}
						return nil
					},
					RollbackRead: func(*sql.Tx) error {
						reads++
						if phase == "first-cleanup" && reads == 1 || phase == "prelink-cleanup" && reads == 2 ||
							phase == "published-cleanup" && reads == 3 {
							return rejected
						}
						return nil
					},
				},
				publication: vprocore.ArtifactPublicationHooks{Observe: func(current, _ string) error {
					if phase == "prelink-cancel" && current == "prelink" || phase == "published-cancel" && current == "published" {
						cancel()
					}
					return nil
				}},
			}
			outcome, err := service.exportReviewed(ctx, state.ContextID, request, hooks)
			switch phase {
			case "first-commit", "first-cleanup":
				if !errors.Is(err, rejected) || outcome != nil {
					t.Fatal("failed initial read invented publication acknowledgement", outcome, err)
				}
			case "prelink-cleanup", "prelink-cancel":
				if err != nil || outcome == nil || outcome.Status != "not-published" || outcome.ErrorMessage == "" {
					t.Fatal("prelink failure lost known no-file outcome", outcome, err)
				}
			default:
				if err != nil || outcome == nil || outcome.Status != "published-with-errors" ||
					outcome.SHA256 != review.WorkbookSHA256 || !strings.Contains(outcome.ErrorMessage, "do not replay") {
					t.Fatal("irreversible outcome became missing/unknown", outcome, err)
				}
			}
			if strings.HasPrefix(phase, "published-") {
				data, err := os.ReadFile(destination)
				if err != nil || len(data) != review.Bytes {
					t.Fatal("committed workbook missing", err)
				}
			} else {
				if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("failed publication left workbook", err)
				}
				retry, err := service.ExportReviewed(context.Background(), state.ContextID, request)
				if err != nil || retry == nil || retry.Status != "published" || retry.SHA256 != review.WorkbookSHA256 {
					t.Fatal("known rejected attempt prevented explicit retry", retry, err)
				}
			}
			vprotest.AssertProfileSUFiles(t, service.contexts, before)
		})
	}
}

func TestLongEnvironmentWorkbookServiceStaleOwnerRefusesReviewAndPublication(t *testing.T) {
	t.Parallel()
	service, state := workbookServiceFixture(t, true)
	review, err := service.GetReview(context.Background(), state.ContextID, `{"title":""}`)
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "report.xlsx")
	request := vprotest.WorkbookRequest(t, EnvironmentWorkbookExportRequest{"", review.ApprovalHash, destination})
	for _, contextID := range []string{"", state.ContextID + "-stale"} {
		if review, err := service.GetReview(context.Background(), contextID, `{"title":""}`); err == nil || review != nil {
			t.Fatal("stale owner received review", review, err)
		}
		if outcome, err := service.ExportReviewed(context.Background(), contextID, request); err == nil || outcome != nil {
			t.Fatal("stale owner received publication", outcome, err)
		}
	}
	if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale owner left workbook", err)
	}
}
func TestLongEnvironmentWorkbookServicePhysicalPrelinkDriftAndPublishedWarning(t *testing.T) {
	t.Parallel()
	for _, phase := range []string{"prelink", "published"} {
		service, state := workbookServiceFixture(t, false)
		review, err := service.GetReview(context.Background(), state.ContextID, `{"title":""}`)
		if err != nil {
			t.Fatal(err)
		}
		destination := filepath.Join(t.TempDir(), "report.xlsx")
		request := vprotest.WorkbookRequest(t, EnvironmentWorkbookExportRequest{"", review.ApprovalHash, destination})
		before := review.Preview.Report
		hooks := environmentWorkbookHooks{publication: vprocore.ArtifactPublicationHooks{Observe: func(current, _ string) error {
			if current != phase {
				return nil
			}
			db, err := sql.Open("sqlite3", sqlutil.SqliteFileURI(state.ProjectPath, "rw"))
			if err != nil {
				return err
			}
			_, err = db.Exec(`UPDATE Sample_Env SET SiteNotes='unreported physical drift' WHERE PlotNumber='00337'`)
			return errors.Join(err, db.Close())
		}}}
		outcome, err := service.exportReviewed(context.Background(), state.ContextID, request, hooks)
		if phase == "prelink" {
			if err != nil || outcome == nil || outcome.Status != "not-published" || outcome.ErrorMessage == "" {
				t.Fatal("raw source drift published", outcome, err)
			}
			if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("rejected drift left artifact", err)
			}
		} else if err != nil || outcome == nil || outcome.Status != "published-with-errors" ||
			!strings.Contains(outcome.ErrorMessage, "do not replay") {
			t.Fatal("postcommit drift lost known published outcome", outcome, err)
		}
		actual, err := PreviewLongEnvironment(service.contexts, context.Background(), state.ContextID, LongEnvironmentRequest{""})
		if err != nil || !reflect.DeepEqual(actual.Report, before) {
			t.Fatal("drift seam did not isolate physical provenance from workbook report", err)
		}
	}
}
