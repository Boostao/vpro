package twopage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func twoPageSpeciesListWriteFixture(t *testing.T, external bool, form string, strength int) (*vprocore.ContextService, vprocore.ProjectState, *sql.DB, twoPageVegetationRequest) {
	t.Helper()
	tpl, err := twopageTemplatesOnce()
	if err != nil {
		t.Fatal(err)
	}
	sampleBytes := tpl.sampleSoilTextInt
	var extSU []byte
	if external {
		sampleBytes = tpl.sampleSoilTextExt
		extSU = tpl.externalReportSU
	}
	auditStrength := strength
	contexts, state := vprotest.StageContextServiceFixture(t, vprotest.StagedFixtureOptions{
		SampleBytes:     sampleBytes,
		SUName:          "Report",
		ExternalSUBytes: extSU,
		FamilyOverrides: map[string][]byte{
			"VLists": tpl.speciesListVLists,
			"VUser":  tpl.speciesListVUser,
		},
		AuditStrength: &auditStrength,
	})
	db := openProjectRW(t, contexts)
	contexts.Plots.Mu.Lock()
	contexts.Plots.CurrentUser = "vegetation-review"
	contexts.Plots.Mu.Unlock()
	if _, err := db.Exec(`DROP TABLE Sample_Veg; CREATE TABLE Sample_Veg(
		ID, PlotNumber TEXT, Species TEXT, Cover1, Cover2, cover3, TotalA, Cover4, Cover5,
		TotalB, Cover5a, Cover5b, Cover5c, Cover6, Cover7, Cover8, Cover9, Collected TEXT,
		HeightB TEXT, Unmapped);
		INSERT INTO Sample_Veg(rowid,ID,PlotNumber,Species,Cover1,Cover2,cover3,
		TotalA,Cover4,Cover5,TotalB,Cover5a,Cover5b,Cover5c,Cover6,Cover7,Cover8,Cover9,Collected,Unmapped) VALUES
		(-7,42,'108050','TEST',0,0,0,0,0,0,0,0,0,0,0,0,0,0,NULL,X'FF00'),
		(3,42,'108050','PEER',0,0,0,0,0,0,0,0,0,0,0,0,0,0,'V',X'00FF'),
		(8,NULL,'108050','NULLID',0,0,0,0,0,0,0,0,0,0,0,0,0,0,NULL,NULL),
		(9,42,'other','OUTSIDE',0,0,0,0,0,0,0,0,0,0,0,0,0,0,NULL,NULL)`); err != nil {
		t.Fatal(err)
	}
	original, err := ReadTwoPageVegetationOriginal(contexts, context.Background(), state.ContextID, "108050", form)
	if err != nil {
		t.Fatal(err)
	}
	column := "Cover1"
	if form == "SubVegCXL" {
		column = "Cover6"
	} else if form == "SubVegDXL" {
		column = "Cover7"
	}
	request := twoPageVegetationRequest{RequestID: vegetationWriteUUID, Original: original, Edits: []twoPageVegetationEdit{
		vegetationPlanEdit(original, column, vprotest.SiviReal(5)),
		vegetationPlanEdit(original, "Collected", vprotest.MetadataText("C")),
	}}
	references, err := ReadTwoPageVegetationSpeciesReferences(contexts, context.Background(), state.ContextID, request.Original.Plot, form)
	if err != nil {
		t.Fatal(err)
	}
	request.SpeciesList = references
	request.Edits = append([]twoPageVegetationEdit{vegetationPlanEdit(request.Original, "Species", vprotest.MetadataText("A"))}, request.Edits...)
	return contexts, state, db, request
}

func twoPageSpeciesListFacade(t *testing.T, contexts *vprocore.ContextService) *TwoPageVegetationSpeciesListService {
	t.Helper()
	service, err := NewTwoPageVegetationSpeciesListService(contexts)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestTwoPageSpeciesListRequestStrictWireAndLegacyShape(t *testing.T) {
	t.Parallel()
	_, _, _, request := twoPageSpeciesListWriteFixture(t, false, "SubVegAXL_BC", 3)
	raw := vegetationAttemptJSON(t, request)
	var got twoPageVegetationRequest
	if err := json.Unmarshal([]byte(raw), &got); err != nil || !reflect.DeepEqual(request, got) {
		t.Fatal("qualified request failed strict round-trip", err)
	}
	for _, altered := range []string{
		strings.Replace(raw, `"speciesList":`, `"speciesList":null,"speciesList":`, 1),
		strings.Replace(raw, `"speciesList":`, `"\u0073peciesList":null,"speciesList":`, 1),
		strings.Replace(raw, `"speciesList":{`, `"speciesList":{"form":"SubVegCXL",`, 1),
		strings.Replace(raw, `"master":{`, `"master":{"rows":[],"rows":[],"extra":0,`, 1),
		strings.Replace(raw, `"declaredType":"TEXT"`, `"declaredType":"TEXT","type":"TEXT"`, 1),
		strings.Replace(raw, `"storage":"text","text":"A"`, `"storage":"text","text":"A","text":"B"`, 1),
		strings.Replace(raw, `"source":"configured`, `"source":"other-configured`, 1),
		strings.Replace(raw, `"personal":{`, `"personal":null,"personal":{`, 1),
		strings.Replace(raw, `"form":"SubVegAXL_BC"`, `"form":"SubVegAXL"`, 1),
	} {
		var decoded twoPageVegetationRequest
		if altered == raw {
			t.Fatal("strict refusal case did not change the production wire")
		}
		if err := json.Unmarshal([]byte(altered), &decoded); err == nil {
			t.Fatal("malformed/ambiguous authority admitted", altered)
		}
	}
	legacy := request
	legacy.SpeciesList, legacy.Edits = nil, legacy.Edits[1:]
	legacyJSON := vegetationAttemptJSON(t, legacy)
	if strings.Contains(legacyJSON, `"speciesList"`) || json.Unmarshal([]byte(legacyJSON), &got) != nil ||
		!reflect.DeepEqual(got, legacy) {
		t.Fatal("omitted legacy request changed shape or inherited new selection authority")
	}
	legacy.Edits = request.Edits
	if err := json.Unmarshal([]byte(vegetationAttemptJSON(t, legacy)), &got); err == nil {
		t.Fatal("legacy envelope admitted Species without physical selection authority")
	}
	request.Edits = request.Edits[1:]
	if err := json.Unmarshal([]byte(vegetationAttemptJSON(t, request)), &got); err == nil {
		t.Fatal("list envelope admitted a cover-only request")
	}
}

func TestTwoPageSpeciesListLegacySaveDenial(t *testing.T) {
	t.Parallel()
	contexts, state, _, request := twoPageSpeciesListWriteFixture(t, false, "SubVegAXL_BC", 3)
	raw := vegetationAttemptJSON(t, request)
	before := vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)
	legacy := vegetationFacade(t, contexts)
	if result, err := legacy.Save(context.Background(), state.ContextID, raw); result != nil || err == nil {
		t.Fatal("legacy Save inherited independently gated Species authority", result, err)
	}
	if !reflect.DeepEqual(before, vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)) ||
		len(twoPageVegAttempts(contexts).Requests) != 0 {
		t.Fatal("refused gates mutated files or began an attempt")
	}
	service := twoPageSpeciesListFacade(t, contexts)
	legacyRequest := request
	legacyRequest.SpeciesList, legacyRequest.Edits = nil, legacyRequest.Edits[1:]
	if result, err := service.Save(context.Background(), state.ContextID, vegetationAttemptJSON(t, legacyRequest)); result != nil || err == nil {
		t.Fatal("selection service accepted a legacy envelope", result, err)
	}
}

func TestTwoPageSpeciesListAtomicAuditsPeersReplayAndReadonlyRecovery(t *testing.T) {
	t.Parallel()
	for _, external := range []bool{false, true} {
		for _, form := range []string{"SubVegAXL_BC", "SubVegAXL"} {
			for strength, auditCount := range []int{0, 2, 3, 3} {
				t.Run(fmt.Sprintf("%t/%s/%d", external, form, strength), func(t *testing.T) {
					t.Parallel()
					contexts, state, db, request := twoPageSpeciesListWriteFixture(t, external, form, strength)
					before := vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)
					priorAudits := soilWriteCount(t, db, "Sample_Audit")
					result, err := WriteTwoPageVegetation(contexts, context.Background(), state.ContextID, request)
					if err != nil || result == nil || !result.DidCommit || len(result.History.Audits) != auditCount ||
						!reflect.DeepEqual(result.History.Request, request) ||
						soilWriteCount(t, db, "Sample_Audit") != priorAudits+auditCount ||
						soilWriteCount(t, db, twoPageVegetationHistoryTable) != 1 {
						t.Fatal("atomic source/audit/history count differs", result, err)
					}
					var species, peer, outside string
					var cover float64
					if err := db.QueryRow(`SELECT Species,Cover1 FROM Sample_Veg WHERE rowid=-7`).Scan(&species, &cover); err != nil ||
						species != "A" || cover != 5 {
						t.Fatal("independent physical assignment differs", species, cover, err)
					}
					if err := db.QueryRow(`SELECT Species FROM Sample_Veg WHERE rowid=3`).Scan(&peer); err != nil || peer != "PEER" {
						t.Fatal("duplicate logical ID peer merged", peer, err)
					}
					if err := db.QueryRow(`SELECT Species FROM Sample_Veg WHERE rowid=9`).Scan(&outside); err != nil || outside != "OUTSIDE" {
						t.Fatal("outside-parent row changed", outside, err)
					}
					after := vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)
					for role, bytes := range before {
						if contexts.Projects.Sqlite.Attachments[role] != contexts.Projects.Sqlite.Attachments["project"] &&
							!reflect.DeepEqual(bytes, after[role]) {
							t.Fatal("reference/config/support file changed", role)
						}
					}
					replayed, err := WriteTwoPageVegetation(contexts, context.Background(), state.ContextID, request)
					if err != nil || replayed == nil || !replayed.Replayed || replayed.DidCommit ||
						!reflect.DeepEqual(replayed.History, result.History) || !reflect.DeepEqual(after, vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)) {
						t.Fatal("once-only exact replay changed source/history", replayed, err)
					}
					vprotest.MutateContextFixture(t, contexts.Projects.Sqlite.Attachments["VLists"], `UPDATE USysAllSpecs SET ScientificName='later' WHERE rowid=-9`)
					after = vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)
					readonly := vegetationFacade(t, contexts)
					outcome, err := readonly.RecoverOutcome(context.Background(), state.ContextID, vegetationAttemptJSON(t, request))
					if err != nil || outcome == nil || outcome.Status != "committed" || outcome.Receipt == nil ||
						!reflect.DeepEqual(outcome.Receipt.History, result.History) || !reflect.DeepEqual(after, vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)) {
						t.Fatal("readonly recovery required current definitions/writing or lost committed receipt", outcome, err)
					}
				})
			}
		}
	}
}

func TestTwoPageSpeciesListReferenceDriftRollbackAndPostcommitRecovery(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"VLists", "VUser"} {
		contexts, state, _, request := twoPageSpeciesListWriteFixture(t, false, "SubVegAXL_BC", 3)
		table := "USysAllSpecs"
		if role == "VUser" {
			table = "USysUserSpp"
		}
		vprotest.MutateContextFixture(t, contexts.Projects.Sqlite.Attachments[role], `UPDATE `+table+` SET ScientificName='drift' WHERE Code='A'`)
		before := vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)
		result, err := WriteTwoPageVegetation(contexts, context.Background(), state.ContextID, request)
		if result != nil || err == nil || !strings.Contains(err.Error(), "definitions changed") ||
			!reflect.DeepEqual(before, vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)) {
			t.Fatal("complete reference drift passed or wrote source/history", role, result, err)
		}
	}
	contexts, state, _, request := twoPageSpeciesListWriteFixture(t, true, "SubVegAXL", 3)
	before := vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)
	failure := errors.New("planned rollback")
	if result, err := WriteTwoPageVegetationObserved(contexts, context.Background(), state.ContextID, request,
		func(*sql.Tx) error { return failure }, nil); result != nil || !errors.Is(err, failure) ||
		!reflect.DeepEqual(before, vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)) {
		t.Fatal("fallible precommit hook left data/audits/history", result, err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	if result, err := WriteTwoPageVegetationObserved(contexts, canceled, state.ContextID, request,
		func(*sql.Tx) error { cancel(); return nil }, nil); result != nil || !errors.Is(err, context.Canceled) ||
		!reflect.DeepEqual(before, vprotest.DatabaseBytes(t, contexts.Projects.Sqlite.Attachments)) {
		t.Fatal("in-flight cancellation committed a partial selection", result, err)
	}
	service := twoPageSpeciesListFacade(t, contexts)
	raw := vegetationAttemptJSON(t, request)
	result, err := service.saveObserved(context.Background(), state.ContextID, raw, nil,
		func(*twoPageVegetationWriteResult) error { return failure })
	if result == nil || !result.DidCommit || !errors.Is(err, failure) {
		t.Fatal("postcommit error erased actual committed result", result, err)
	}
	readonly := vegetationFacade(t, contexts)
	outcome, err := readonly.RecoverOutcome(context.Background(), state.ContextID, raw)
	if err != nil || outcome == nil || outcome.Status != "committed" || outcome.Receipt == nil {
		t.Fatal("postcommit selection outcome could not recover readonly", outcome, err)
	}
}
