package vegreport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func summaryDraftWorkbookFixture(t *testing.T, external bool) (*SummaryVegetationWorkbookService, vprocore.ProjectState) {
	t.Helper()
	source, state := summaryEnvironmentalLifeformServiceFixture(t, external)
	service, err := NewSummaryVegetationWorkbookService(source)
	if err != nil {
		t.Fatal(err)
	}
	return service, state
}

func summaryDraftWorkbookExport(t *testing.T, review *SummaryVegetationWorkbookReview, destination string) string {
	t.Helper()
	request := summaryVegetationWorkbookExportRequest{Options: review.Options,
		ApprovalHash: review.ApprovalHash, Destination: destination}
	if review.Ancillary != nil {
		request.CreatedAt = review.Ancillary.CreatedAt
	}
	return vprotest.WorkbookRequest(t, request)
}

func TestSummaryDraftWorkbookServiceReviewPublishCollisionAndZeroWrites(t *testing.T) {
	t.Parallel()
	for _, external := range []bool{false, true} {
		service, state := summaryDraftWorkbookFixture(t, external)
		contexts := service.source.environment.report.contexts
		before := vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)
		config, err := os.ReadFile(contexts.Projects.Preferences.Path)
		if err != nil {
			t.Fatal(err)
		}
		for _, includeEnv := range []bool{false, true} {
			options := SummaryVegetationWorkbookOptions{Title: "=literal 001", Average: 1, Display: 6, IncludeEnv: includeEnv}
			request := vprotest.WorkbookRequest(t, options)
			review, err := service.GetReview(t.Context(), state.ContextID, request)
			if err != nil || review == nil || review.Options != options || review.Preview.ContextID != state.ContextID ||
				review.Scope != summaryVegetationWorkbookDraftScope || review.Sheet != state.ActiveProject ||
				review.Bytes <= 0 || (review.Environment != nil) != includeEnv {
				t.Fatal("owned explicit draft review differs", review, err)
			}
			first := 6
			if includeEnv {
				first = 36
				if len(review.Environment.Rows) != 30 || len(review.Environment.FieldList.Rows) != 31 {
					t.Fatal("complete environmental input lost", review.Environment)
				}
			}
			if review.FirstVegetationRow != first {
				t.Fatal("source-related body placement differs", review.FirstVegetationRow, first)
			}
			again, err := service.GetReview(t.Context(), state.ContextID, request)
			if err != nil || !reflect.DeepEqual(review, again) {
				t.Fatal("unchanged review is not deterministic", err)
			}
			destination := filepath.Join(t.TempDir(), "draft # ' é.xlsx")
			export := summaryDraftWorkbookExport(t, review, destination)
			outcome, err := service.ExportReviewed(t.Context(), state.ContextID, export)
			if err != nil || outcome == nil || outcome.Status != "published" || outcome.RequestedDestination != destination || outcome.Path == "" ||
				outcome.SHA256 != review.WorkbookSHA256 {
				t.Fatal("reviewed draft not published", outcome, err)
			}
			requestedInfo, requestedErr := os.Stat(destination)
			publishedInfo, publishedErr := os.Stat(outcome.Path)
			if requestedErr != nil || publishedErr != nil || !os.SameFile(requestedInfo, publishedInfo) {
				t.Fatal("resolved published path does not own requested file", requestedErr, publishedErr)
			}
			data, err := os.ReadFile(destination)
			if err != nil || len(data) != review.Bytes {
				t.Fatal("published bytes missing or wrong length", err)
			}
			hash := sha256.Sum256(data)
			if hex.EncodeToString(hash[:]) != review.WorkbookSHA256 {
				t.Fatal("published bytes differ from reviewed hash")
			}
			book := openSummaryEnvironmentalWorkbook(t, summaryEnvironmentalWorkbook{Bytes: data})
			title, err := book.GetCellValue(review.Sheet, "A1")
			formula, formulaErr := book.GetCellFormula(review.Sheet, "A1")
			if err != nil || formulaErr != nil || title != "=literal 001" || formula != "" {
				t.Fatal("published literal text became a formula", title, formula, err, formulaErr)
			}
			collision, err := service.ExportReviewed(t.Context(), state.ContextID, export)
			if err != nil || collision == nil || collision.Status != "not-published" || collision.ErrorMessage == "" {
				t.Fatal("existing destination was overwritten or refusal hidden", collision, err)
			}
			actual, err := os.ReadFile(destination)
			if err != nil || !bytes.Equal(data, actual) {
				t.Fatal("collision modified existing workbook", err)
			}
		}
		after, err := os.ReadFile(contexts.Projects.Preferences.Path)
		if err != nil || !bytes.Equal(config, after) || !reflect.DeepEqual(before, vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)) {
			t.Fatal("draft publication changed physical data/audits or preferences", err)
		}
	}
}

func TestSummaryDraftWorkbookServiceGateStrictOptionsAndApproval(t *testing.T) {
	t.Parallel()
	nilService, err := NewSummaryVegetationWorkbookService(nil)
	if err != nil || nilService == nil {
		t.Fatal("unavailable workbook constructor differs", nilService, err)
	}
	if review, err := nilService.GetReview(t.Context(), "owned", `{}`); err == nil || review != nil {
		t.Fatal("unavailable service returned review", review, err)
	}
	service, state := summaryDraftWorkbookFixture(t, false)
	valid := `{"title":"","average":1,"display":6,"showClass":0,"includeEnv":false}`
	for _, request := range []string{
		`{}`, `null`, strings.Replace(valid, `"showClass":0`, `"showClass":null`, 1),
		strings.Replace(valid, `"includeEnv":false`, `"includeEnv":null`, 1),
		strings.Replace(valid, `"average":1`, `"average":"1"`, 1),
		strings.Replace(valid, `"title":""`, `"Title":""`, 1),
		strings.Replace(valid, `"title":""`, `"title":"","title":"later"`, 1),
		strings.Replace(valid, `"title":""`, `"title":"","\u0074itle":"later"`, 1),
		strings.Replace(valid, `"title":""`, `"title":"\ud800"`, 1),
		strings.Replace(valid, `"display":6`, `"display":7`, 1),
		strings.Replace(valid, `"includeEnv":false`, `"includeEnv":false,"extra":1`, 1),
	} {
		if review, err := service.GetReview(t.Context(), state.ContextID, request); err == nil || review != nil {
			t.Fatal("malformed options accepted or repaired", request, review, err)
		}
	}
	review, err := service.GetReview(t.Context(), state.ContextID, valid)
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "draft.xlsx")
	export := summaryDraftWorkbookExport(t, review, destination)
	for _, request := range []string{
		`{}`, `{"options":null,"approvalHash":"","destination":"draft.xlsx"}`,
		strings.Replace(export, review.ApprovalHash, strings.ToUpper(review.ApprovalHash), 1),
		strings.Replace(export, `"average":1`, `"average":2`, 1),
		strings.Replace(export, `"destination":`, `"unknown":`, 1),
		strings.Replace(export, `"options":`, `"options":null,"options":`, 1),
		strings.Replace(export, `"showClass":0`, `"showClass":null`, 1),
		strings.Replace(export, `.xlsx`, `.db`, 1),
	} {
		if outcome, err := service.ExportReviewed(t.Context(), state.ContextID, request); err == nil || outcome != nil {
			t.Fatal("malformed/stale publication request accepted", request, outcome, err)
		}
	}
	//lint:ignore SA1012 intentional nil-context guard test
	if _, err := service.GetReview(nil, state.ContextID, valid); err == nil {
		t.Fatal("nil context accepted")
	}
	if _, err := service.GetReview(context.Background(), "stale", valid); err == nil {
		t.Fatal("stale context accepted")
	}
}

func TestSummaryDraftWorkbookServiceSavedQualityCannotBeBypassed(t *testing.T) {
	t.Parallel()
	service, state := summaryDraftWorkbookFixture(t, false)
	report := service.source.environment.report
	request := vprotest.WorkbookRequest(t, SummaryVegetationWorkbookOptions{Average: 1, Display: 6})
	for _, enforce := range []any{"False", nil} {
		if err := report.contexts.Projects.Preferences.Update("ReportOptions", map[string]any{"DataQualityFilterEnforce": enforce}); err != nil {
			t.Fatal(err)
		}
		if review, err := service.GetReview(t.Context(), state.ContextID, request); err == nil || review != nil {
			t.Fatal("saved malformed quality policy was ignored", enforce, review, err)
		}
	}
	if err := report.contexts.Projects.Preferences.Update("ReportOptions", map[string]any{"DataQualityFilterEnforce": false}); err != nil {
		t.Fatal(err)
	}
	if review, err := service.GetReview(t.Context(), state.ContextID, request); err != nil || review == nil {
		t.Fatal("quality correction did not permit explicit unfiltered draft", err)
	}
}
