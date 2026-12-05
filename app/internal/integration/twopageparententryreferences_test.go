package integration

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/boostao/vpro/app/internal/sourceform"
	"github.com/boostao/vpro/app/internal/sourceform/sftest"
	"github.com/boostao/vpro/app/internal/twopage"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestTwoPageEntryRequiredReferenceSourceScope(t *testing.T) {
	t.Parallel()
	want := []sourceform.SourceParentSharedReferencePolicy{
		{Column: "Exposure1", List: "Exposure", Reader: "site", Maximum: 2, Required: true},
		{Column: "Exposure2", List: "Exposure", Reader: "site", Maximum: 2, Required: true},
		{Column: "MesoSlopePosition", List: "MesoSlopePosition", Reader: "family", Maximum: 3, Required: true},
		{Column: "SoilDrainage", List: "SoilDrainage", Reader: "parent", Maximum: 5, Required: true},
		{Column: "SuccessionalStatus", List: "SuccessionalStatus", Reader: "family", Maximum: 3, Required: true},
		{Column: "SurfaceShape", List: "SurfaceShape", Reader: "family", Maximum: 3, Required: true},
	}
	for _, form := range []string{"FS882-8x6XL", "FS882-8x6XL-CHARS"} {
		fields, err := twopage.TwoPageEntryRequiredReferenceFields(form)
		if err != nil || !reflect.DeepEqual(fields, want) {
			t.Fatal("source-specific mandatory scope changed", form, fields, err)
		}
	}
	for _, column := range []string{"MesoSlopePosition", "SurfaceShape"} {
		field, exists := sourceform.SourceParentSharedReferenceField(column)
		if !exists || field.Required {
			t.Fatal("two-page policy mutated the different SIVI source", column, field)
		}
	}
	if got, err := twopage.TwoPageEntryRequiredReferenceFields("FS882-6x4XL"); err == nil || got != nil {
		t.Fatal("foreign source inherited required reference scope", got, err)
	}
}

func TestTwoPageEntryRequiredReferenceApprovalExactMembershipAndFailures(t *testing.T) {
	t.Parallel()
	parent := &sourceform.SourceParentProjection{Form: "FS882-8x6XL"}
	tx := &sql.Tx{}
	reader := func(context.Context, *sql.Tx, sourceform.SourceParentSharedReferencePolicy) (sourceform.SourceParentSharedReference, error) {
		t.Fatal("unexpected reference read")
		return sourceform.SourceParentSharedReference{}, nil
	}
	if err := twopage.ApproveTwoPageEntryRequiredReferences(context.Background(), tx, parent, []sourceform.SourceParentScalarAssignment{
		{Column: "SurfaceShape", Value: nil}, {Column: "FieldNumber", Value: "literal"},
	}, reader); err != nil {
		t.Fatal("NULL clearing or unrelated assignment needs no reference lookup", err)
	}
	for _, column := range []string{"Exposure1", "Exposure2", "MesoSlopePosition", "SoilDrainage", "SuccessionalStatus", "SurfaceShape"} {
		for _, failure := range []string{"", "prefix", "case", "unlisted", "NULL", "empty", "nonselectable",
			"overlength", "malformed", "column", "list", "policy", "unavailable", "read", "cancel", "integer"} {
			calls := 0
			ctx, cancel := context.WithCancel(context.Background())
			reader := func(ctx context.Context, observed *sql.Tx, field sourceform.SourceParentSharedReferencePolicy) (sourceform.SourceParentSharedReference, error) {
				calls++
				if observed != tx || field.Column != column || !field.Required {
					t.Fatal("reference read lost the owned transaction/source policy", observed, field)
				}
				reference := sourceform.SourceParentSharedReference{Column: column, ListName: field.List, Required: true,
					Available: true, Choices: []sourceform.SourceParentSharedReferenceChoice{
						sftest.TwoPageEntryReferenceChoice("AB"), sftest.TwoPageEntryReferenceChoice("AB"),
					}}
				switch failure {
				case "prefix":
					reference.Choices = []sourceform.SourceParentSharedReferenceChoice{sftest.TwoPageEntryReferenceChoice("ABC")}
				case "case":
					reference.Choices = []sourceform.SourceParentSharedReferenceChoice{sftest.TwoPageEntryReferenceChoice("ab")}
				case "unlisted":
					reference.Choices = []sourceform.SourceParentSharedReferenceChoice{sftest.TwoPageEntryReferenceChoice("XY")}
				case "NULL":
					reference.Choices = []sourceform.SourceParentSharedReferenceChoice{{Selectable: true}}
				case "empty":
					reference.Choices = []sourceform.SourceParentSharedReferenceChoice{sftest.TwoPageEntryReferenceChoice("")}
				case "nonselectable":
					for i := range reference.Choices {
						reference.Choices[i].Selectable = false
					}
				case "overlength":
					reference.Choices = []sourceform.SourceParentSharedReferenceChoice{sftest.TwoPageEntryReferenceChoice("123456789")}
				case "malformed":
					reference.Choices = []sourceform.SourceParentSharedReferenceChoice{sftest.TwoPageEntryReferenceChoice(string([]byte{0xff}))}
				case "column":
					reference.Column = "another field"
				case "list":
					reference.ListName = "another list"
				case "policy":
					reference.Required = false
				case "unavailable":
					reference.Available, reference.Diagnostic = false, "catalogue closed"
				case "read":
					return sourceform.SourceParentSharedReference{}, errors.New("reference read failed")
				case "cancel":
					cancel()
				}
				return reference, nil
			}
			var value any = "AB"
			if failure == "integer" {
				value = 1
			}
			err := twopage.ApproveTwoPageEntryRequiredReferences(ctx, tx, parent, []sourceform.SourceParentScalarAssignment{{Column: column, Value: value}}, reader)
			cancel()
			if failure == "" && (err != nil || calls != 1) {
				t.Fatal("exact duplicate definitions should remain selectable", column, calls, err)
			}
			if failure != "" && err == nil {
				t.Fatal("required membership accepted invalid reference", column, failure)
			}
			if failure == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal("reference cancellation lost its identity", err)
			}
		}
	}
	for _, missing := range []string{"tx", "original", "reader", "cancel"} {
		ctx, cancel := context.WithCancel(context.Background())
		currentTx, original, currentReader := tx, parent, twopage.TwoPageEntryReferenceReader(reader)
		switch missing {
		case "tx":
			currentTx = nil
		case "original":
			original = nil
		case "reader":
			currentReader = nil
		case "cancel":
			cancel()
		}
		if err := twopage.ApproveTwoPageEntryRequiredReferences(ctx, currentTx, original, nil, currentReader); err == nil {
			t.Fatal("missing authority boundary was accepted", missing)
		}
		cancel()
	}
}

func TestTwoPageEntryRequiredReferenceApprovalSharesAtomicRollbackAndRetry(t *testing.T) {
	t.Parallel()
	for _, form := range []string{"FS882-8x6XL", "FS882-8x6XL-CHARS"} {
		contexts, state, db, parent, _ := twoPageWriteFixture(t, form, false)
		if _, err := db.Exec(`CREATE TABLE EntryReferenceFixture (Code TEXT); INSERT INTO EntryReferenceFixture VALUES('XY')`); err != nil {
			t.Fatal(err)
		}
		edits := append(twoPageEntryWriteEdits(t, parent), sftest.SiviParentEdit(t, parent, "MesoSlopePosition", vprotest.MetadataText("AB")))
		before := vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)
		reader := func(ctx context.Context, tx *sql.Tx, field sourceform.SourceParentSharedReferencePolicy) (sourceform.SourceParentSharedReference, error) {
			var code string
			if err := tx.QueryRowContext(ctx, `SELECT Code FROM EntryReferenceFixture`).Scan(&code); err != nil {
				return sourceform.SourceParentSharedReference{}, err
			}
			return sourceform.SourceParentSharedReference{Column: field.Column, ListName: field.List, Required: true, Available: true,
				Choices: []sourceform.SourceParentSharedReferenceChoice{sftest.TwoPageEntryReferenceChoice(code)}}, nil
		}
		approval := func(tx *sql.Tx, observed *sourceform.SourceParentProjection, assignments []sourceform.SourceParentScalarAssignment) error {
			return twopage.ApproveTwoPageEntryRequiredReferences(context.Background(), tx, observed, assignments, reader)
		}
		if got, err := twopage.WriteTwoPageEntry(contexts, context.Background(), state.ContextID, parent.Plot, form,
			parent, edits, false, approval); err == nil || got != nil {
			t.Fatal("required source membership permitted a partial mixed commit", got, err)
		}
		vprotest.AssertProfileSUFiles(t, contexts, before)
		if _, err := db.Exec(`UPDATE EntryReferenceFixture SET Code='AB'`); err != nil {
			t.Fatal(err)
		}
		written, err := twopage.WriteTwoPageEntry(contexts, context.Background(), state.ContextID, parent.Plot, form,
			parent, edits, false, approval)
		if err != nil || written == nil || written.ChangedCells != 4 {
			t.Fatal("independent transaction-held membership correction could not retry", written, err)
		}
	}
}
