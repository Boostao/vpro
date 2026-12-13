package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	authpkg "github.com/boostao/vpro/app/internal/auth"
	classificationpkg "github.com/boostao/vpro/app/internal/classification"
	cloudsyncpkg "github.com/boostao/vpro/app/internal/cloudsync"
	datasheetpkg "github.com/boostao/vpro/app/internal/datasheet"
	diagnosticspkg "github.com/boostao/vpro/app/internal/diagnostics"
	interchangepkg "github.com/boostao/vpro/app/internal/interchange"
	lifecyclepkg "github.com/boostao/vpro/app/internal/lifecycle"
	lumpingpkg "github.com/boostao/vpro/app/internal/lumping"
	picturespkg "github.com/boostao/vpro/app/internal/pictures"
	projectopspkg "github.com/boostao/vpro/app/internal/projectops"
	rsidecarpkg "github.com/boostao/vpro/app/internal/rsidecar"
	spatialpkg "github.com/boostao/vpro/app/internal/spatial"
	vprocorepkg "github.com/boostao/vpro/app/internal/vprocore"
)

func TestContextServiceAuthRPCsEditLockAndActivityLifecycle(t *testing.T) {
	t.Setenv("VPRO_OIDC_CLIENT_ID", "")
	t.Setenv("VPRO_BUILD_MODE", "")
	t.Setenv("VPRO_TELEMETRY_URL", "")
	t.Setenv("VPRO_TELEMETRY_PG_URL", "")
	t.Setenv("VPRO_PG_URL", "")

	services, _, _, _ := openTestDesktopServices(t)
	if len(services) != 12 {
		t.Fatalf("expected strictly 12 services, got %d", len(services))
	}
	ctxSvc := findRegisteredService[ContextService](t, services)
	ctx := context.Background()

	state, err := ctxSvc.GetState(ctx)
	if err != nil {
		t.Fatalf("GetState: %v", err)
	}

	// 1. Initial auth session is unsigned and edit lock is active once auth RPC initializes.
	sess, err := ctxSvc.GetAuthSession(ctx)
	if err != nil {
		t.Fatalf("GetAuthSession: %v", err)
	}
	if sess.SignedIn || sess.MachineID == "" || !sess.DevFallbackAvailable {
		t.Fatalf("unexpected initial session: %+v", sess)
	}

	lockState, err := ctxSvc.GetEditLockStatus(ctx, state.ContextID)
	if err != nil {
		t.Fatalf("GetEditLockStatus: %v", err)
	}
	if !lockState.Locked || lockState.CanEditCurrentProject || lockState.SignedIn || lockState.IsBECMasterProject {
		t.Fatalf("expected locked initial EditLockState on Sample, got %+v", lockState)
	}

	// Unsigned mutation fails closed with ErrEditingLockedSignInRequired.
	if err := ctxSvc.CreatePlot(ctx, state.ContextID, vprocorepkg.FS882Header{PlotNumber: "AUTH01"}); !errors.Is(err, vprocorepkg.ErrEditingLockedSignInRequired) {
		t.Fatalf("unsigned CreatePlot = %v, want ErrEditingLockedSignInRequired", err)
	}

	// 2. BeginOIDCSignIn without VPRO_OIDC_CLIENT_ID fails cleanly with ErrOIDCNotConfigured.
	if _, err := ctxSvc.BeginOIDCSignIn(ctx, "idir"); !errors.Is(err, authpkg.ErrOIDCNotConfigured) {
		t.Fatalf("BeginOIDCSignIn without client ID = %v, want ErrOIDCNotConfigured", err)
	}

	// 3. Dev evaluation sign-in as contributor unlocks working project edits.
	signedIn, err := ctxSvc.CompleteDevEvaluationSignIn(ctx, "dev.contrib", "Dev Contributor", authpkg.RoleContributor)
	if err != nil {
		t.Fatalf("CompleteDevEvaluationSignIn: %v", err)
	}
	if !signedIn.SignedIn || signedIn.Role != authpkg.RoleContributor || !signedIn.CanEditWorkingProjects || signedIn.CanEditBECMaster {
		t.Fatalf("unexpected dev signed-in summary: %+v", signedIn)
	}

	unlocked, err := ctxSvc.GetEditLockStatus(ctx, state.ContextID)
	if err != nil || unlocked.Locked || !unlocked.CanEditCurrentProject || unlocked.DisplayName != "Dev Contributor" {
		t.Fatalf("expected unlocked contributor state, got %+v err=%v", unlocked, err)
	}
	if err := ctxSvc.CreatePlot(ctx, state.ContextID, vprocorepkg.FS882Header{PlotNumber: "AUTH01"}); err != nil {
		t.Fatalf("contributor CreatePlot failed: %v", err)
	}

	// 4. Activity telemetry queues offline cleanly.
	act, err := ctxSvc.RecordAppActivity(ctx, authpkg.EventKindDatasetUpload, "Sample", 12)
	if err != nil || !act.Queued || act.EventID == "" || act.PendingCount < 1 {
		t.Fatalf("RecordAppActivity failed: %+v err=%v", act, err)
	}

	// 5. SignOut re-locks data editing immediately and clears stale CurrentUser (P2 #8).
	out, err := ctxSvc.SignOut(ctx)
	if err != nil || out.SignedIn {
		t.Fatalf("SignOut failed: %+v err=%v", out, err)
	}
	live, release := ctxSvc.acquire()
	live.core.Plots.Mu.RLock()
	afterSignOutUser := live.core.Plots.CurrentUser
	live.core.Plots.Mu.RUnlock()
	release()
	if afterSignOutUser != "" {
		t.Fatalf("expected SignOut to clear core.Plots.CurrentUser, got %q", afterSignOutUser)
	}
	if err := ctxSvc.CreatePlot(ctx, state.ContextID, vprocorepkg.FS882Header{PlotNumber: "AUTH02"}); !errors.Is(err, vprocorepkg.ErrEditingLockedSignInRequired) {
		t.Fatalf("post-signout CreatePlot = %v, want ErrEditingLockedSignInRequired", err)
	}
}

func TestDesktopEditLockEnforcedAcrossAllMutatingServicesAndBECMaster(t *testing.T) {
	t.Setenv("VPRO_OIDC_CLIENT_ID", "")
	t.Setenv("VPRO_BUILD_MODE", "")
	t.Setenv("VPRO_TELEMETRY_URL", "")
	t.Setenv("VPRO_TELEMETRY_PG_URL", "")
	t.Setenv("VPRO_PG_URL", "")

	dataDir := t.TempDir()
	configDir := t.TempDir()
	refs := openReferenceCatalogBundle(dataDir)
	cloud := NewCloudSyncManager(configDir)
	closeSvc, err := lifecyclepkg.NewCloseService(func(string) bool { return false }, func() {})
	if err != nil {
		refs.Close()
		cloud.Close()
		t.Fatalf("NewCloseService: %v", err)
	}
	emptyEnv := func(string) (string, bool) { return "", false }
	services, graph := buildDesktopServicesWithAuthLock(dataDir, configDir, refs, cloud, closeSvc, emptyEnv, true)
	t.Cleanup(func() {
		graph.tracker.shutdown(refs, cloud)
	})

	ctx := context.Background()
	ctxSvc := findRegisteredService[ContextService](t, services)
	plotEntrySvc := findRegisteredService[PlotEntryService](t, services)
	datasheetSvc := findRegisteredService[DatasheetService](t, services)
	classSvc := findRegisteredService[ClassificationService](t, services)
	valSvc := findRegisteredService[ValidationService](t, services)
	ieSvc := findRegisteredService[ImportExportService](t, services)
	envRepSvc := findRegisteredService[EnvironmentReportService](t, services)
	spatialSvc := findRegisteredService[SpatialService](t, services)
	picSvc := findRegisteredService[PictureService](t, services)

	// Switch to Sample with Sample SU and Sample Hierarchy active so SU/Hierarchy/Synthesis mutations
	// exercise the real write path rather than failing early on "None".
	state, err := ctxSvc.GetState(ctx)
	if err != nil {
		t.Fatalf("GetState: %v", err)
	}
	var suPath, hierPath string
	for _, su := range state.SUs {
		if su.Name == "Sample" {
			suPath = su.Path
			break
		}
	}
	for _, h := range state.Hierarchies {
		if h.Name == "Sample" {
			hierPath = h.Path
			break
		}
	}
	state, err = ctxSvc.SwitchContext(ctx, state.ContextID, ContextSelection{
		Project:       state.ActiveProject,
		ProjectPath:   state.ProjectPath,
		SU:            "Sample",
		SUPath:        suPath,
		Hierarchy:     "Sample",
		HierarchyPath: hierPath,
	})
	if err != nil {
		t.Fatalf("SwitchContext while unsigned must remain allowed: %v", err)
	}

	// Read first plot & env rowID for realistic datasheet/spatial/SU mutation payloads.
	envPage, err := datasheetSvc.GetDatasheetPage(ctx, state.ContextID, datasheetpkg.DatasheetPageRequest{
		TableKey: "env",
		Offset:   0,
		Limit:    1,
	})
	if err != nil || len(envPage.Rows) == 0 {
		t.Fatalf("GetDatasheetPage(env): err=%v rows=%d", err, len(envPage.Rows))
	}
	firstRowID := envPage.Rows[0].RowID
	plotColIdx := -1
	locColIdx := -1
	for i, col := range envPage.Columns {
		if col.Name == "PlotNumber" {
			plotColIdx = i
		}
		if col.Name == "Location" {
			locColIdx = i
		}
	}
	if plotColIdx < 0 || locColIdx < 0 {
		t.Fatalf("expected PlotNumber and Location columns in env page")
	}
	firstPlot := *envPage.Rows[0].Cells[plotColIdx].Text
	beforeLoc := envPage.Rows[0].Cells[locColIdx]
	afterLocText := "LOCK_BYPASS_TEST"
	targetUnit := "CWHxm1/01"
	otherData := "lock-test"

	probeAllMutatingServices := func(t *testing.T, contextID string, wantErr error) {
		t.Helper()
		checks := []struct {
			name string
			run  func() error
		}{
			{
				name: "ContextService.CreatePlot",
				run:  func() error { return ctxSvc.CreatePlot(ctx, contextID, vprocorepkg.FS882Header{PlotNumber: "LCK999"}) },
			},
			{
				name: "PlotEntryService.EnsureMensurationTables",
				run: func() error {
					_, err := plotEntrySvc.EnsureMensurationTables(ctx, contextID)
					return err
				},
			},
			{
				name: "DatasheetService.ApplyDatasheetEdits",
				run: func() error {
					_, err := datasheetSvc.ApplyDatasheetEdits(ctx, contextID, datasheetpkg.DatasheetEditRequest{
						TableKey: "env",
						Edits: []datasheetpkg.DatasheetCellEdit{
							{
								RowID:  firstRowID,
								Column: "Location",
								Before: beforeLoc,
								After:  vprocorepkg.ProjectMetadataCell{Storage: "text", Text: &afterLocText},
							},
						},
					})
					return err
				},
			},
			{
				name: "DatasheetService.InsertDatasheetChildRow",
				run: func() error {
					_, err := datasheetSvc.InsertDatasheetChildRow(ctx, contextID, datasheetpkg.DatasheetInsertChildRowRequest{
						TableKey:   "other",
						PlotNumber: firstPlot,
						Cells: map[string]vprocorepkg.ProjectMetadataCell{
							"DataName": {Storage: "text", Text: &otherData},
						},
					})
					return err
				},
			},
			{
				name: "ClassificationService.AssignPlotsToSiteUnit",
				run: func() error {
					_, err := classSvc.AssignPlotsToSiteUnit(ctx, contextID, classificationpkg.AssignPlotsToSiteUnitRequest{
						PlotNumbers:    []string{firstPlot},
						TargetSiteUnit: &targetUnit,
					})
					return err
				},
			},
			{
				name: "ClassificationService.AddHierarchyNode",
				run: func() error {
					_, err := classSvc.AddHierarchyNode(ctx, contextID, classificationpkg.HierarchyAddNodeRequest{
						Name:  "LockBypassNode",
						Level: 1,
					})
					return err
				},
			},
			{
				name: "ClassificationService.SaveUserSiteUnitEntry",
				run: func() error {
					_, err := classSvc.SaveUserSiteUnitEntry(ctx, contextID, classificationpkg.UpsertUserSiteUnitRequest{
						SiteSeries:         "LOCK/01",
						SiteSeriesLongName: "Lock Bypass Test",
					})
					return err
				},
			},
			{
				name: "ImportExportService.CreateLumpTable",
				run: func() error {
					_, err := ieSvc.CreateLumpTable(ctx, contextID, "LockBypassLump")
					return err
				},
			},
			{
				name: "ImportExportService.ImportUserSpeciesList",
				run: func() error {
					_, err := ieSvc.ImportUserSpeciesList(ctx, contextID, interchangepkg.UserSpeciesImportRequest{
						Format:          "csv",
						Content:         "Code,ScientificName,EnglishName,Lifeform\nTESTSP1,Test species,Test,1\n",
						CollisionPolicy: interchangepkg.CollisionSkip,
					})
					return err
				},
			},
			{
				name: "SpatialService.ApplySpatialAttributes",
				run: func() error {
					_, err := spatialSvc.ApplySpatialAttributes(ctx, contextID, spatialpkg.ApplySpatialAttributesRequest{
						PlotNumbers:            []string{firstPlot},
						NormalizeLongitudeSign: true,
					})
					return err
				},
			},
			{
				name: "ValidationService.ApplyOptimizeVeg",
				run: func() error {
					_, err := valSvc.ApplyOptimizeVeg(ctx, contextID, projectopspkg.ApplyOptimizeVegRequest{})
					return err
				},
			},
			{
				name: "ContextService.CreateWorkspaceResource",
				run: func() error {
					_, err := ctxSvc.CreateWorkspaceResource(ctx, contextID, CreateWorkspaceResourceRequest{
						Kind:            vprocorepkg.WorkspaceResourceSU,
						Name:            "LockBypassSU",
						DestinationMode: "active_project",
					})
					return err
				},
			},
			{
				name: "EnvironmentReportService.PromoteClusterCandidateToSU",
				run: func() error {
					_, err := envRepSvc.PromoteClusterCandidateToSU(ctx, contextID, rsidecarpkg.PromoteCandidateSURequest{
						CandidateSUName: "Sample_ClusterCandidate",
						TargetSUName:    "LockBypassPromoted",
					})
					return err
				},
			},
			{
				name: "ClassificationService.ReassignSynthesisPlotUnit",
				run: func() error {
					_, err := classSvc.ReassignSynthesisPlotUnit(ctx, contextID, diagnosticspkg.ReassignSynthesisPlotRequest{
						PlotNumber:     firstPlot,
						TargetSiteUnit: targetUnit,
					})
					return err
				},
			},
			{
				name: "ClassificationService.ApplyAttributeLump",
				run: func() error {
					_, err := classSvc.ApplyAttributeLump(ctx, contextID, "LockLump", lumpingpkg.AttributeLumpRequest{
						Field:          "Lifeform",
						Operator:       "=",
						Value:          "1",
						TargetLumpCode: "CONIF",
					})
					return err
				},
			},
			{
				name: "ClassificationService.SetHierarchyBreaksOnChildren",
				run: func() error {
					_, err := classSvc.SetHierarchyBreaksOnChildren(ctx, contextID, classificationpkg.SetHierarchyBreaksOnChildrenRequest{
						ParentNodeID: 0,
						SetBreak:     true,
					})
					return err
				},
			},
			{
				name: "ClassificationService.SaveHierarchyUnderNode(project)",
				run: func() error {
					_, err := classSvc.SaveHierarchyUnderNode(ctx, contextID, classificationpkg.SaveHierarchyUnderNodeRequest{
						RootNodeID:  1,
						NewName:     "LockSubtreeProj",
						Destination: "project",
					})
					return err
				},
			},
			{
				name: "ClassificationService.SaveHierarchyUnderNode(new_file)",
				run: func() error {
					_, err := classSvc.SaveHierarchyUnderNode(ctx, contextID, classificationpkg.SaveHierarchyUnderNodeRequest{
						RootNodeID:  1,
						NewName:     "LockSubtreeFile",
						Destination: "new_file",
						FilePath:    filepath.Join(t.TempDir(), "locked_subtree.db"),
					})
					return err
				},
			},
			{
				name: "ClassificationService.MergeHierarchyTables",
				run: func() error {
					_, err := classSvc.MergeHierarchyTables(ctx, contextID, classificationpkg.MergeHierarchyTablesRequest{
						SourceHierarchy: "Sample",
						Mode:            "skip_existing",
					})
					return err
				},
			},
			{
				name: "PictureService.ImportBulkPhotos",
				run: func() error {
					_, err := picSvc.ImportBulkPhotos(ctx, contextID, picturespkg.BulkPhotoImportRequest{})
					return err
				},
			},
			{
				name: "PictureService.UndoBulkPhotoImport",
				run: func() error {
					_, err := picSvc.UndoBulkPhotoImport(ctx, contextID, "batch-lock-probe")
					return err
				},
			},
		}

		for _, chk := range checks {
			err := chk.run()
			if !errors.Is(err, wantErr) {
				t.Errorf("%s: got err=%v, want %v", chk.name, err, wantErr)
			}
		}
	}

	// 1. Unsigned: ALL 14 mutating RPCs fail closed with ErrEditingLockedSignInRequired.
	t.Run("unsigned_locked", func(t *testing.T) {
		probeAllMutatingServices(t, state.ContextID, vprocorepkg.ErrEditingLockedSignInRequired)
	})

	// 2. Viewer (Read-only on BECMaster): UNLOCKED on local working project Sample.
	if _, err := ctxSvc.CompleteDevEvaluationSignIn(ctx, "qa.viewer", "QA Viewer", authpkg.RoleViewer); err != nil {
		t.Fatalf("sign in viewer: %v", err)
	}
	t.Run("viewer_unlocked_on_local_working_project", func(t *testing.T) {
		lockStatus, err := ctxSvc.GetEditLockStatus(ctx, state.ContextID)
		if err != nil || lockStatus.Locked || !lockStatus.CanEditCurrentProject {
			t.Fatalf("expected viewer unlocked on local working project Sample, got %+v err=%v", lockStatus, err)
		}
		if err := ctxSvc.CreatePlot(ctx, state.ContextID, vprocorepkg.FS882Header{PlotNumber: "VW0001"}); err != nil {
			t.Fatalf("viewer CreatePlot on local working project Sample failed: %v", err)
		}
	})

	// 3. Export a real BECMaster.db (with Sample_SU and Sample_Hierarchy renamed/copied), attach & activate it,
	// and verify Custodian can edit BECMaster while lock propagation across SwitchContext blocks Contributor & Regional Ecologist!
	if _, err := ctxSvc.CompleteDevEvaluationSignIn(ctx, "qa.custodian", "QA Custodian", authpkg.RoleCustodian); err != nil {
		t.Fatalf("sign in custodian: %v", err)
	}
	masterDBPath := filepath.Join(t.TempDir(), "BECMaster.db")
	if _, err := ieSvc.ExportVPro64Database(ctx, state.ContextID, interchangepkg.VPro64ExportRequest{
		DestinationPath:   masterDBPath,
		TargetProjectName: "BECMaster",
		IncludeActiveSU:   true,
		IncludeHierarchy:  true,
	}); err != nil {
		t.Fatalf("ExportVPro64Database(BECMaster): %v", err)
	}
	attachedMaster, err := ctxSvc.AttachWorkspaceResource(ctx, state.ContextID, AttachWorkspaceResourceRequest{
		Kind:     vprocorepkg.WorkspaceResourceProject,
		Path:     masterDBPath,
		Name:     "BECMaster",
		Activate: true,
	})
	if err != nil {
		t.Fatalf("AttachWorkspaceResource(BECMaster): %v", err)
	}
	masterState := attachedMaster.State
	// Activate BECMaster's SU and Hierarchy (exported into BECMaster.db as BECMaster_SU / Sample_SU and Sample_Hierarchy).
	var bmSU, bmSUPath, bmHier, bmHierPath string
	for _, su := range masterState.SUs {
		if vprocorepkg.SameDesktopPath(su.Path, masterDBPath) {
			bmSU, bmSUPath = su.Name, su.Path
			break
		}
	}
	for _, h := range masterState.Hierarchies {
		if vprocorepkg.SameDesktopPath(h.Path, masterDBPath) {
			bmHier, bmHierPath = h.Name, h.Path
			break
		}
	}
	if bmSU == "" {
		bmSU = "None"
	}
	if bmHier == "" {
		bmHier, bmHierPath = "Sample", hierPath
	}
	masterState, err = ctxSvc.SwitchContext(ctx, masterState.ContextID, ContextSelection{
		Project:       "BECMaster",
		ProjectPath:   masterState.ProjectPath,
		SU:            bmSU,
		SUPath:        bmSUPath,
		Hierarchy:     bmHier,
		HierarchyPath: bmHierPath,
	})
	if err != nil {
		t.Fatalf("SwitchContext(BECMaster): %v", err)
	}
	if err := ctxSvc.CreatePlot(ctx, masterState.ContextID, vprocorepkg.FS882Header{PlotNumber: "BM0001"}); err != nil {
		t.Fatalf("custodian CreatePlot on BECMaster failed: %v", err)
	}

	// Read first plot rowID on BECMaster for datasheet edit probe.
	bmEnvPage, err := datasheetSvc.GetDatasheetPage(ctx, masterState.ContextID, datasheetpkg.DatasheetPageRequest{
		TableKey: "env",
		Offset:   0,
		Limit:    1,
	})
	if err != nil || len(bmEnvPage.Rows) == 0 {
		t.Fatalf("GetDatasheetPage(BECMaster env): err=%v rows=%d", err, len(bmEnvPage.Rows))
	}
	firstRowID = bmEnvPage.Rows[0].RowID
	for i, col := range bmEnvPage.Columns {
		if col.Name == "PlotNumber" && bmEnvPage.Rows[0].Cells[i].Text != nil {
			firstPlot = *bmEnvPage.Rows[0].Cells[i].Text
		}
		if col.Name == "Location" {
			beforeLoc = bmEnvPage.Rows[0].Cells[i]
		}
	}

	// 4. Viewer (Read-only) on BECMaster: ALL 14 mutating RPCs fail closed with ErrBECMasterPermissionRequired!
	if _, err := ctxSvc.CompleteDevEvaluationSignIn(ctx, "qa.viewer", "QA Viewer", authpkg.RoleViewer); err != nil {
		t.Fatalf("sign in viewer: %v", err)
	}
	t.Run("viewer_blocked_on_becmaster", func(t *testing.T) {
		probeAllMutatingServices(t, masterState.ContextID, vprocorepkg.ErrBECMasterPermissionRequired)
	})

	// 5. Contributor on BECMaster: ALL 14 mutating RPCs fail closed with ErrBECMasterPermissionRequired!
	if _, err := ctxSvc.CompleteDevEvaluationSignIn(ctx, "qa.contrib", "QA Contributor", authpkg.RoleContributor); err != nil {
		t.Fatalf("sign in contributor: %v", err)
	}
	t.Run("contributor_blocked_on_becmaster", func(t *testing.T) {
		probeAllMutatingServices(t, masterState.ContextID, vprocorepkg.ErrBECMasterPermissionRequired)
	})

	// 6. Regional Ecologist on BECMaster: ALL 14 mutating RPCs fail closed with ErrBECMasterPermissionRequired!
	if _, err := ctxSvc.CompleteDevEvaluationSignIn(ctx, "qa.regional", "QA Regional", authpkg.RoleRegionalEcologist); err != nil {
		t.Fatalf("sign in regional ecologist: %v", err)
	}
	t.Run("regional_ecologist_blocked_on_becmaster", func(t *testing.T) {
		probeAllMutatingServices(t, masterState.ContextID, vprocorepkg.ErrBECMasterPermissionRequired)
	})

	// 7. SignOut clears CurrentUser and re-locks immediately.
	if _, err := ctxSvc.SignOut(ctx); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	live, release := ctxSvc.acquire()
	live.core.Plots.Mu.RLock()
	userAfterSignOut := live.core.Plots.CurrentUser
	live.core.Plots.Mu.RUnlock()
	release()
	if userAfterSignOut != "" {
		t.Fatalf("expected CurrentUser cleared after SignOut, got %q", userAfterSignOut)
	}
	t.Run("post_signout_locked_on_becmaster", func(t *testing.T) {
		probeAllMutatingServices(t, masterState.ContextID, vprocorepkg.ErrEditingLockedSignInRequired)
	})
}

func TestContextServiceVProAccountRPCsAndCloudSyncRoleGuards(t *testing.T) {
	t.Setenv("VPRO_OIDC_CLIENT_ID", "")
	t.Setenv("VPRO_BUILD_MODE", "")
	t.Setenv("VPRO_TELEMETRY_URL", "")
	t.Setenv("VPRO_TELEMETRY_PG_URL", "")
	t.Setenv("VPRO_PG_URL", "")

	// Build a lightweight in-process mock VPro account server implementing /api/auth/*.
	pubKey, privKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	pubStr := base64.StdEncoding.EncodeToString(pubKey)

	type testUser struct {
		rec  authpkg.AuthUserRecord
		pass string
	}
	var mu sync.Mutex
	users := map[string]*testUser{}
	byEmail := map[string]string{}
	resetCodes := map[string]string{}
	var logoutCount atomic.Int32

	signJWT := func(u authpkg.AuthUserRecord, mid string) (string, string, string) {
		now := time.Now().UTC()
		exp := now.Add(24 * time.Hour)
		offExp := now.Add(365 * 24 * time.Hour)
		hdr, _ := json.Marshal(map[string]any{"alg": "EdDSA", "typ": "JWT", "kid": "k1"})
		pay, _ := json.Marshal(map[string]any{
			"iss":         authpkg.VProAuthIssuer,
			"sub":         u.ID,
			"email":       u.Email,
			"name":        u.DisplayName,
			"role":        u.Role,
			"mid":         mid,
			"iat":         now.Unix(),
			"exp":         exp.Unix(),
			"offline_exp": offExp.Unix(),
		})
		in := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pay)
		sig := ed25519.Sign(privKey, []byte(in))
		return in + "." + base64.RawURLEncoding.EncodeToString(sig), exp.Format(time.RFC3339), offExp.Format(time.RFC3339)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/register", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email       string `json:"email"`
			DisplayName string `json:"displayName"`
			Password    string `json:"password"`
			MachineID   string `json:"machineId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		key := strings.ToLower(strings.TrimSpace(req.Email))
		mu.Lock()
		defer mu.Unlock()
		role := authpkg.RoleViewer
		if strings.HasPrefix(key, "will@") {
			role = authpkg.RoleCustodian
		}
		id := "uid-" + key
		nowStr := time.Now().UTC().Format(time.RFC3339)
		u := &testUser{
			rec: authpkg.AuthUserRecord{
				ID:          id,
				Email:       key,
				DisplayName: req.DisplayName,
				Role:        role,
				CreatedAt:   nowStr,
				LastLoginAt: nowStr,
			},
			pass: req.Password,
		}
		users[id] = u
		byEmail[key] = id
		tok, expStr, offStr := signJWT(u.rec, req.MachineID)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(authpkg.AuthResponse{
			AccessToken:      tok,
			RefreshToken:     "ref-" + id,
			ExpiresAt:        expStr,
			OfflineExpiresAt: offStr,
			PublicKey:        pubStr,
			Kid:              "k1",
			User:             u.rec,
		})
	})
	mux.HandleFunc("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email     string `json:"email"`
			Password  string `json:"password"`
			MachineID string `json:"machineId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		key := strings.ToLower(strings.TrimSpace(req.Email))
		mu.Lock()
		defer mu.Unlock()
		id, ok := byEmail[key]
		if !ok || users[id].pass != req.Password {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Invalid credentials", "code": "invalid_credentials"})
			return
		}
		u := users[id]
		tok, expStr, offStr := signJWT(u.rec, req.MachineID)
		_ = json.NewEncoder(w).Encode(authpkg.AuthResponse{
			AccessToken:      tok,
			RefreshToken:     "ref-login-" + id,
			ExpiresAt:        expStr,
			OfflineExpiresAt: offStr,
			PublicKey:        pubStr,
			Kid:              "k1",
			User:             u.rec,
		})
	})
	mux.HandleFunc("/api/auth/refresh", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RefreshToken string `json:"refreshToken"`
			MachineID    string `json:"machineId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		defer mu.Unlock()
		var target *testUser
		for _, u := range users {
			if strings.HasSuffix(req.RefreshToken, u.rec.ID) {
				target = u
				break
			}
		}
		if target == nil || target.rec.Disabled {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "revoked", "code": "unauthorized"})
			return
		}
		tok, expStr, offStr := signJWT(target.rec, req.MachineID)
		_ = json.NewEncoder(w).Encode(authpkg.AuthResponse{
			AccessToken:      tok,
			RefreshToken:     "ref-rot-" + target.rec.ID,
			ExpiresAt:        expStr,
			OfflineExpiresAt: offStr,
			PublicKey:        pubStr,
			Kid:              "k1",
			User:             target.rec,
		})
	})
	mux.HandleFunc("/api/auth/logout", func(w http.ResponseWriter, _ *http.Request) {
		logoutCount.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/auth/forgot-password", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email string `json:"email"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		resetCodes[strings.ToLower(strings.TrimSpace(req.Email))] = "RESET789"
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(authpkg.PasswordResetRequestResult{
			OK:      true,
			Message: "If an account exists for that email, a reset code has been sent.",
		})
	})
	mux.HandleFunc("/api/auth/reset-password", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email       string `json:"email"`
			Code        string `json:"code"`
			NewPassword string `json:"newPassword"`
			MachineID   string `json:"machineId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		key := strings.ToLower(strings.TrimSpace(req.Email))
		mu.Lock()
		defer mu.Unlock()
		if resetCodes[key] != req.Code {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Invalid code", "code": "invalid_code"})
			return
		}
		u := users[byEmail[key]]
		u.pass = req.NewPassword
		tok, expStr, offStr := signJWT(u.rec, req.MachineID)
		_ = json.NewEncoder(w).Encode(authpkg.AuthResponse{
			AccessToken:      tok,
			RefreshToken:     "ref-reset-" + u.rec.ID,
			ExpiresAt:        expStr,
			OfflineExpiresAt: offStr,
			PublicKey:        pubStr,
			Kid:              "k1",
			User:             u.rec,
		})
	})
	mux.HandleFunc("/api/auth/admin/users", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		list := make([]authpkg.AuthUserRecord, 0, len(users))
		for _, u := range users {
			list = append(list, u.rec)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"users": list})
	})
	mux.HandleFunc("/api/auth/admin/users/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/auth/admin/users/")
		parts := strings.Split(rest, "/")
		mu.Lock()
		defer mu.Unlock()
		u := users[parts[0]]
		if u == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if parts[1] == "role" {
			var req struct {
				Role string `json:"role"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			u.rec.Role = req.Role
		} else if parts[1] == "status" {
			var req struct {
				Disabled bool `json:"disabled"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			u.rec.Disabled = req.Disabled
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"user": u.rec})
	})
	authSrv := httptest.NewServer(mux)
	defer authSrv.Close()
	t.Setenv("VPRO_AUTH_BASE_URL", authSrv.URL)

	ctx := context.Background()

	// Part A: When auth lock is NOT bound (default test graph), CloudSync RPCs bypass auth guard!
	t.Run("unbound_cloudsync_preserves_unauthenticated_test_behavior", func(t *testing.T) {
		services, _, _, _ := openTestDesktopServices(t)
		ctxSvc := findRegisteredService[ContextService](t, services)
		st, err := ctxSvc.GetState(ctx)
		if err != nil {
			t.Fatalf("GetState: %v", err)
		}
		if _, err := ctxSvc.SubmitProjectToStaging(ctx, st.ContextID, cloudsyncpkg.SubmitStagingRequest{}); errors.Is(err, vprocorepkg.ErrEditingLockedSignInRequired) || errors.Is(err, vprocorepkg.ErrBECMasterPermissionRequired) {
			t.Fatalf("unbound SubmitProjectToStaging must not trigger auth lock, got %v", err)
		}
		if _, err := ctxSvc.BootstrapCloudSchemas(ctx); errors.Is(err, vprocorepkg.ErrEditingLockedSignInRequired) || errors.Is(err, vprocorepkg.ErrBECMasterPermissionRequired) {
			t.Fatalf("unbound BootstrapCloudSchemas must not trigger auth lock, got %v", err)
		}
	})

	// Part B: With auth lock enabled, exercise full VPro Account RPCs + CloudSync role guards!
	dataDir := t.TempDir()
	configDir := t.TempDir()
	refs := openReferenceCatalogBundle(dataDir)
	cloud := NewCloudSyncManager(configDir)
	closeSvc, err := lifecyclepkg.NewCloseService(func(string) bool { return false }, func() {})
	if err != nil {
		refs.Close()
		cloud.Close()
		t.Fatalf("NewCloseService: %v", err)
	}
	emptyEnv := func(string) (string, bool) { return "", false }
	services, graph := buildDesktopServicesWithAuthLock(dataDir, configDir, refs, cloud, closeSvc, emptyEnv, true)
	t.Cleanup(func() {
		graph.tracker.shutdown(refs, cloud)
	})

	ctxSvc := findRegisteredService[ContextService](t, services)
	st, err := ctxSvc.GetState(ctx)
	if err != nil {
		t.Fatalf("GetState: %v", err)
	}

	custodianCloudProbes := func(t *testing.T, wantAuthErr error) {
		t.Helper()
		checks := []struct {
			name string
			run  func() error
		}{
			{"BootstrapCloudSchemas", func() error { _, e := ctxSvc.BootstrapCloudSchemas(ctx); return e }},
			{"PublishStandardsToCloud", func() error {
				_, e := ctxSvc.PublishStandardsToCloud(ctx, st.ContextID, cloudsyncpkg.PublishStandardsRequest{})
				return e
			}},
			{"SeedBECMasterBaseline", func() error { _, e := ctxSvc.SeedBECMasterBaseline(ctx, cloudsyncpkg.SeedBaselineRequest{}); return e }},
			{"PreviewStagingToMasterMerge", func() error {
				_, e := ctxSvc.PreviewStagingToMasterMerge(ctx, cloudsyncpkg.StagingMergePreviewRequest{})
				return e
			}},
			{"ExecuteStagingToMasterMerge", func() error {
				_, e := ctxSvc.ExecuteStagingToMasterMerge(ctx, cloudsyncpkg.StagingMergeExecuteRequest{})
				return e
			}},
			{"RejectStagingSubmission", func() error {
				_, e := ctxSvc.RejectStagingSubmission(ctx, cloudsyncpkg.RejectSubmissionRequest{})
				return e
			}},
			{"CreateBECMasterSnapshot", func() error {
				_, e := ctxSvc.CreateBECMasterSnapshot(ctx, st.ContextID, cloudsyncpkg.CreateSnapshotRequest{})
				return e
			}},
		}
		for _, chk := range checks {
			got := chk.run()
			if wantAuthErr != nil {
				if !errors.Is(got, wantAuthErr) {
					t.Errorf("%s = %v, want %v", chk.name, got, wantAuthErr)
				}
			} else {
				if errors.Is(got, vprocorepkg.ErrEditingLockedSignInRequired) || errors.Is(got, vprocorepkg.ErrBECMasterPermissionRequired) {
					t.Errorf("%s unexpectedly failed auth guard: %v", chk.name, got)
				}
			}
		}
	}

	// 1. Unsigned: Staging & Custodian CloudSync RPCs fail with ErrEditingLockedSignInRequired.
	if _, err := ctxSvc.SubmitProjectToStaging(ctx, st.ContextID, cloudsyncpkg.SubmitStagingRequest{}); !errors.Is(err, vprocorepkg.ErrEditingLockedSignInRequired) {
		t.Fatalf("unsigned SubmitProjectToStaging = %v, want ErrEditingLockedSignInRequired", err)
	}
	custodianCloudProbes(t, vprocorepkg.ErrEditingLockedSignInRequired)

	// 2. Register regular user (Read-only viewer): local edits unlocked, Staging & Custodian CloudSync blocked!
	regSess, err := ctxSvc.RegisterAccount(ctx, "field@bc.ca", "Field User", "FieldPass!2026")
	if err != nil || !regSess.SignedIn || regSess.Role != authpkg.RoleViewer || !regSess.CanEditWorkingProjects || regSess.CanPushToStaging || regSess.CanManageUsers {
		t.Fatalf("RegisterAccount unexpected: %+v err=%v", regSess, err)
	}
	if err := ctxSvc.CreatePlot(ctx, st.ContextID, vprocorepkg.FS882Header{PlotNumber: "VP0001"}); err != nil {
		t.Fatalf("registered viewer CreatePlot on local Sample failed: %v", err)
	}
	if _, err := ctxSvc.SubmitProjectToStaging(ctx, st.ContextID, cloudsyncpkg.SubmitStagingRequest{}); !errors.Is(err, vprocorepkg.ErrBECMasterPermissionRequired) {
		t.Fatalf("viewer SubmitProjectToStaging = %v, want ErrBECMasterPermissionRequired", err)
	}
	custodianCloudProbes(t, vprocorepkg.ErrBECMasterPermissionRequired)

	// 3. Password reset flow via ContextService RPCs.
	resetReq, err := ctxSvc.RequestPasswordReset(ctx, "field@bc.ca")
	if err != nil || !resetReq.OK {
		t.Fatalf("RequestPasswordReset failed: %+v err=%v", resetReq, err)
	}
	resetSess, err := ctxSvc.ConfirmPasswordReset(ctx, "field@bc.ca", "RESET789", "NewFieldPass!2026")
	if err != nil || !resetSess.SignedIn || resetSess.Email != "field@bc.ca" {
		t.Fatalf("ConfirmPasswordReset failed: %+v err=%v", resetSess, err)
	}

	// 4. Custodian signs up, lists users, promotes field@bc.ca to contributor, toggles status, and passes all CloudSync guards!
	custSess, err := ctxSvc.RegisterAccount(ctx, "will@gov.bc.ca", "Will MacKenzie", "Custodian!2026")
	if err != nil || !custSess.CanManageUsers || !custSess.CanEditBECMaster || !custSess.CanPushToStaging {
		t.Fatalf("custodian RegisterAccount failed: %+v err=%v", custSess, err)
	}
	listed, err := ctxSvc.ListAuthUsers(ctx, "")
	if err != nil || len(listed) != 2 {
		t.Fatalf("ListAuthUsers failed: len=%d err=%v", len(listed), err)
	}
	promoted, err := ctxSvc.UpdateAuthUserRole(ctx, regSess.UserID, authpkg.RoleContributor)
	if err != nil || promoted.Role != authpkg.RoleContributor {
		t.Fatalf("UpdateAuthUserRole failed: %+v err=%v", promoted, err)
	}
	toggled, err := ctxSvc.SetAuthUserDisabled(ctx, regSess.UserID, true)
	if err != nil || !toggled.Disabled {
		t.Fatalf("SetAuthUserDisabled(true) failed: %+v err=%v", toggled, err)
	}
	toggled, err = ctxSvc.SetAuthUserDisabled(ctx, regSess.UserID, false)
	if err != nil || toggled.Disabled {
		t.Fatalf("SetAuthUserDisabled(false) failed: %+v err=%v", toggled, err)
	}
	// Custodian passes all CloudSync auth guards (errors only due to no PG configured, never auth errors).
	if _, err := ctxSvc.SubmitProjectToStaging(ctx, st.ContextID, cloudsyncpkg.SubmitStagingRequest{}); errors.Is(err, vprocorepkg.ErrEditingLockedSignInRequired) || errors.Is(err, vprocorepkg.ErrBECMasterPermissionRequired) {
		t.Fatalf("custodian SubmitProjectToStaging failed auth guard: %v", err)
	}
	custodianCloudProbes(t, nil)

	// 5. Sign in as now-promoted Contributor: passes SubmitProjectToStaging auth guard, blocked on Custodian RPCs!
	contribSess, err := ctxSvc.SignInWithPassword(ctx, "field@bc.ca", "NewFieldPass!2026")
	if err != nil || contribSess.Role != authpkg.RoleContributor || !contribSess.CanPushToStaging || contribSess.CanEditBECMaster {
		t.Fatalf("SignInWithPassword contributor failed: %+v err=%v", contribSess, err)
	}
	if _, err := ctxSvc.SubmitProjectToStaging(ctx, st.ContextID, cloudsyncpkg.SubmitStagingRequest{}); errors.Is(err, vprocorepkg.ErrEditingLockedSignInRequired) || errors.Is(err, vprocorepkg.ErrBECMasterPermissionRequired) {
		t.Fatalf("contributor SubmitProjectToStaging failed auth guard: %v", err)
	}
	custodianCloudProbes(t, vprocorepkg.ErrBECMasterPermissionRequired)

	// 6. SignOut revokes server refresh token and re-locks.
	out, err := ctxSvc.SignOut(ctx)
	if err != nil || out.SignedIn || logoutCount.Load() < 1 {
		t.Fatalf("SignOut failed: out=%+v logoutCount=%d err=%v", out, logoutCount.Load(), err)
	}
}
