package cloudsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// IngestStagingSubmission validates compliance & role gates, verifies SQLite SHA-256, and streams
// all 8 VP08 tables into staging.* atomically with verified actor provenance.
func (e *ServerExecutor) IngestStagingSubmission(
	ctx context.Context,
	actor ServerActor,
	meta StagingIngestMeta,
	sqlitePath string,
) (SubmitStagingResult, error) {
	if !actor.CanSubmitStaging() {
		return SubmitStagingResult{}, fmt.Errorf("%w: contributor or custodian role is required to submit to staging", ErrForbidden)
	}
	allowOverride := meta.CustodianOverride && actor.IsCustodian()
	if !meta.Compliance.Passed && !allowOverride {
		return SubmitStagingResult{}, fmt.Errorf(
			"%w: staging upload blocked by pre-flight compliance gate (%d blocking violation(s))",
			ErrComplianceFailed,
			meta.Compliance.BlockingCount,
		)
	}
	if len(meta.UserSpeciesManifest.Species) > maxUserSpeciesManifestEntries {
		return SubmitStagingResult{}, fmt.Errorf(
			"%w: userSpeciesManifest contains %d entries (maximum %d)",
			ErrBadRequest,
			len(meta.UserSpeciesManifest.Species),
			maxUserSpeciesManifestEntries,
		)
	}

	resolvedPath, projName, err := resolveProjectInSQLiteFile(ctx, sqlitePath, meta.ProjectName)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	if strings.EqualFold(projName, "Sample") {
		return SubmitStagingResult{}, fmt.Errorf("%w: built-in Sample project cannot be submitted to provincial BECMaster staging", ErrBadRequest)
	}

	dbSHA, err := streamFileSHA256Hex(resolvedPath)
	if err != nil {
		return SubmitStagingResult{}, err
	}
	sqliteDB, err := sqlutil.OpenReadOnlyContext(ctx, resolvedPath)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("%w: open staged SQLite snapshot: %v", ErrBadRequest, err)
	}
	defer sqliteDB.Close()

	var scopePlots map[string]struct{}
	if len(meta.ScopedPlots) > 0 {
		scopePlots = make(map[string]struct{}, len(meta.ScopedPlots))
		for _, p := range meta.ScopedPlots {
			if p != "" {
				scopePlots[p] = struct{}{}
			}
		}
	}

	// Server-side VP08 Layer-1 compliance validation against the uploaded SQLite database.
	// Never trust client-supplied meta.Compliance.Passed alone.
	serverComp, vegSpeciesUpper, compErr := validateVP08SQLiteLayer1Compliance(ctx, sqliteDB, "", projName, scopePlots)
	if compErr != nil {
		return SubmitStagingResult{}, fmt.Errorf("%w: server-side compliance validation failed: %v", ErrComplianceFailed, compErr)
	}
	if !serverComp.Passed && !allowOverride {
		return SubmitStagingResult{}, fmt.Errorf(
			"%w: staging upload blocked by server-side VP08 compliance gate (%d blocking violation(s))",
			ErrComplianceFailed,
			serverComp.BlockingCount,
		)
	}

	// Pre-count exact plot & veg rows before INSERT so staging.submissions header has exact counts without UPDATE.
	prePlotCount, preVegCount, err := countSQLiteStagingRows(ctx, sqliteDB, projName, scopePlots)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	if prePlotCount == 0 {
		return SubmitStagingResult{}, fmt.Errorf("%w: project contains 0 valid text-keyed plots to submit", ErrBadRequest)
	}

	conn, closeConn, err := e.openDedicatedConnForActor(ctx, actor)
	if err != nil {
		return SubmitStagingResult{}, err
	}
	defer closeConn()

	tx, err := conn.Begin(ctx)
	if err != nil {
		return SubmitStagingResult{}, e.redactErr("begin staging upload transaction", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Server-side unlisted species validation against standards.usys_all_specs + submitted manifest.
	unlistedSpp, unlistedErr := countUnlistedSpeciesPG(ctx, tx, vegSpeciesUpper, meta.UserSpeciesManifest.Species)
	if unlistedErr != nil {
		return SubmitStagingResult{}, e.redactErr("verify submitted species against standards catalogue", unlistedErr)
	}
	if unlistedSpp > 0 {
		if serverComp.Summary == nil {
			serverComp.Summary = map[string]int{}
		}
		serverComp.Summary["unlistedSpecies"] = unlistedSpp
		serverComp.BlockingCount += unlistedSpp
		serverComp.Passed = false
		serverComp.ReportJSON, _ = json.Marshal(map[string]any{
			"project": projName,
			"passed":  false,
			"summary": serverComp.Summary,
		})
	}
	effectiveCompliancePassed := serverComp.Passed && meta.Compliance.Passed
	if !effectiveCompliancePassed && !allowOverride {
		blocking := serverComp.BlockingCount
		if blocking == 0 {
			blocking = meta.Compliance.BlockingCount
		}
		return SubmitStagingResult{}, fmt.Errorf(
			"%w: staging upload blocked by server-side VP08 compliance gate (%d blocking violation(s))",
			ErrComplianceFailed,
			blocking,
		)
	}

	var currentDBRole string
	if err := tx.QueryRow(ctx, `SELECT current_user`).Scan(&currentDBRole); err != nil {
		return SubmitStagingResult{}, e.redactErr("read current PostgreSQL role", err)
	}

	subID := uuid.NewString()
	nowUTC := time.Now().UTC()
	verifiedSubmitter := actor.ActorIdentity()

	if meta.UserSpeciesManifest.Species == nil {
		meta.UserSpeciesManifest.Species = []CloudUserSpeciesRecord{}
	}
	meta.UserSpeciesManifest.RowCount = len(meta.UserSpeciesManifest.Species)
	if meta.LumpRows == nil {
		meta.LumpRows = []StagingLumpRow{}
	}
	if meta.SURows == nil {
		meta.SURows = []StagingSURow{}
	}
	compJSON := meta.Compliance.ReportJSON
	if !serverComp.Passed || len(compJSON) == 0 {
		compJSON = serverComp.ReportJSON
	}
	if len(compJSON) == 0 {
		compJSON = json.RawMessage(`{}`)
	}
	manifestJSON, _ := json.Marshal(meta.UserSpeciesManifest)
	lumpJSON, _ := json.Marshal(meta.LumpRows)
	suJSON, _ := json.Marshal(meta.SURows)

	var notesPtr, baseSnapPtr, projIDPtr *string
	if n := strings.TrimSpace(meta.SubmitterNotes); n != "" {
		notesPtr = &n
	}
	if b := strings.TrimSpace(meta.BaseSnapshotTag); b != "" {
		baseSnapPtr = &b
	}
	if p := strings.TrimSpace(meta.ProjectID); p != "" {
		projIDPtr = &p
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO staging.submissions (
			submission_id, project_name, project_id, submitted_by, db_role, submitted_at,
			status, plot_count, veg_row_count, source_db_sha256, compliance_passed,
			compliance_report, user_species_manifest, lump_rows, su_rows,
			submitter_notes, base_snapshot_tag
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			'pending', $7, $8, $9, $10,
			$11::jsonb, $12::jsonb, $13::jsonb, $14::jsonb,
			$15, $16
		)
	`, subID, projName, projIDPtr, verifiedSubmitter, currentDBRole, nowUTC,
		prePlotCount, preVegCount, dbSHA, effectiveCompliancePassed,
		string(compJSON), string(manifestJSON), string(lumpJSON), string(suJSON),
		notesPtr, baseSnapPtr,
	); err != nil {
		return SubmitStagingResult{}, e.redactErr("insert staging.submissions header", err)
	}

	plotSet := map[string]struct{}{}
	envCopied, err := streamKeyedParentToPG(ctx, tx, sqliteDB, projName+"_Env", "staging", "env", VP08EnvColumns, "PlotNumber", plotSet, scopePlots, subID)
	if err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.env", err)
	}
	if envCopied == 0 {
		return SubmitStagingResult{}, fmt.Errorf("%w: project contains 0 valid text-keyed plots to submit", ErrBadRequest)
	}

	seenAdmin := map[string]struct{}{}
	if _, err := streamKeyedParentToPG(ctx, tx, sqliteDB, projName+"_Admin", "staging", "admin", VP08AdminColumns, "Plot", seenAdmin, plotSet, subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.admin", err)
	}
	vegCopied, err := streamChildTableToPG(ctx, tx, sqliteDB, projName+"_Veg", "staging", "veg", VP08VegColumns, plotSet, &subID)
	if err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.veg", err)
	}
	if _, err := streamChildTableToPG(ctx, tx, sqliteDB, projName+"_Humus", "staging", "humus", VP08HumusColumns, plotSet, &subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.humus", err)
	}
	if _, err := streamChildTableToPG(ctx, tx, sqliteDB, projName+"_Mineral", "staging", "mineral", VP08MineralColumns, plotSet, &subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.mineral", err)
	}
	if _, err := streamChildTableToPG(ctx, tx, sqliteDB, projName+"_Other", "staging", "other", VP08OtherColumns, plotSet, &subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.other", err)
	}
	seenMeta := map[string]struct{}{}
	if _, err := streamKeyedParentToPG(ctx, tx, sqliteDB, projName+"_Metadata", "staging", "metadata", VP08MetadataColumns, "ProjectID", seenMeta, nil, subID); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.metadata", err)
	}
	if err := streamStagingAuditToPG(ctx, tx, sqliteDB, projName+"_Audit", subID, plotSet); err != nil {
		return SubmitStagingResult{}, e.redactErr("stream staging.audit", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return SubmitStagingResult{}, e.redactErr("commit staging upload", err)
	}

	return SubmitStagingResult{
		SubmissionID:     subID,
		ProjectName:      projName,
		ProjectID:        strings.TrimSpace(meta.ProjectID),
		SubmittedBy:      verifiedSubmitter,
		DBRole:           currentDBRole,
		Status:           "pending",
		PlotCount:        int(envCopied),
		VegRowCount:      int(vegCopied),
		UserSpeciesCount: meta.UserSpeciesManifest.RowCount,
		SourceDBSHA256:   dbSHA,
		CompliancePassed: effectiveCompliancePassed,
		SubmittedAt:      nowUTC.Format(time.RFC3339),
	}, nil
}

func countSQLiteStagingRows(ctx context.Context, db *sql.DB, projName string, scopePlots map[string]struct{}) (int, int, error) {
	envRows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT "PlotNumber" FROM %s WHERE typeof("PlotNumber") = 'text' AND TRIM("PlotNumber") <> ''`, quotePGIdent(projName+"_Env")))
	if err != nil {
		return 0, 0, fmt.Errorf("read %s_Env plots: %w", projName, err)
	}
	defer envRows.Close()
	plots := map[string]struct{}{}
	for envRows.Next() {
		var p string
		if err := envRows.Scan(&p); err != nil {
			return 0, 0, err
		}
		if scopePlots != nil {
			if _, ok := scopePlots[p]; !ok {
				continue
			}
		}
		plots[p] = struct{}{}
	}
	if err := envRows.Err(); err != nil {
		return 0, 0, err
	}
	vegRows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT "PlotNumber" FROM %s WHERE typeof("PlotNumber") = 'text'`, quotePGIdent(projName+"_Veg")))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return len(plots), 0, nil
		}
		return 0, 0, fmt.Errorf("read %s_Veg plots: %w", projName, err)
	}
	defer vegRows.Close()
	vegCount := 0
	for vegRows.Next() {
		var p string
		if err := vegRows.Scan(&p); err != nil {
			return 0, 0, err
		}
		if _, ok := plots[p]; ok {
			vegCount++
		}
	}
	if err := vegRows.Err(); err != nil {
		return 0, 0, err
	}
	return len(plots), vegCount, nil
}

// ListStagingSubmissions lists staging queue entries ordered newest-first.
func (e *ServerExecutor) ListStagingSubmissions(ctx context.Context, actor ServerActor, filter ListSubmissionsFilter) ([]StagingSubmissionSummary, error) {
	pool, err := e.poolForActor(actor)
	if err != nil {
		return nil, err
	}
	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var clauses []string
	var args []any
	if st := strings.TrimSpace(filter.Status); st != "" {
		args = append(args, st)
		clauses = append(clauses, fmt.Sprintf("status = $%d", len(args)))
	}
	if sb := strings.TrimSpace(filter.SubmittedBy); sb != "" {
		args = append(args, sb)
		clauses = append(clauses, fmt.Sprintf("submitted_by = $%d", len(args)))
	}
	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = "WHERE " + strings.Join(clauses, " AND ")
	}
	args = append(args, limit)
	query := fmt.Sprintf(`
		SELECT
			submission_id::text, project_name, COALESCE(project_id, ''),
			submitted_by, db_role, submitted_at, status,
			plot_count, veg_row_count, source_db_sha256, compliance_passed,
			COALESCE((user_species_manifest->>'rowCount')::int, 0),
			COALESCE(jsonb_array_length(lump_rows), 0),
			COALESCE(jsonb_array_length(su_rows), 0),
			COALESCE(submitter_notes, ''), COALESCE(base_snapshot_tag, ''),
			COALESCE(reviewer_notes, ''), COALESCE(reviewed_by, ''),
			reviewed_at, COALESCE(merged_tx_id::text, '')
		FROM staging.submissions
		%s
		ORDER BY submitted_at DESC
		LIMIT $%d
	`, whereSQL, len(args))

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, e.redactErr("list staging submissions", err)
	}
	defer rows.Close()

	out := []StagingSubmissionSummary{}
	for rows.Next() {
		var item StagingSubmissionSummary
		var subAt time.Time
		var revAt *time.Time
		if err := rows.Scan(
			&item.SubmissionID, &item.ProjectName, &item.ProjectID,
			&item.SubmittedBy, &item.DBRole, &subAt, &item.Status,
			&item.PlotCount, &item.VegRowCount, &item.SourceDBSHA256, &item.CompliancePassed,
			&item.UserSpeciesCount, &item.LumpRowCount, &item.SURowCount,
			&item.SubmitterNotes, &item.BaseSnapshotTag,
			&item.ReviewerNotes, &item.ReviewedBy,
			&revAt, &item.MergedTxID,
		); err != nil {
			return nil, e.redactErr("scan staging submission row", err)
		}
		item.SubmittedAt = subAt.UTC().Format(time.RFC3339)
		if revAt != nil {
			item.ReviewedAt = revAt.UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	return out, e.redactErr("iterate staging submissions", rows.Err())
}

// GetStagingSubmissionDetail returns full review payload and provisional species diffs.
func (e *ServerExecutor) GetStagingSubmissionDetail(ctx context.Context, actor ServerActor, submissionID string) (StagingSubmissionDetail, error) {
	subID := strings.TrimSpace(submissionID)
	if _, err := uuid.Parse(subID); err != nil {
		return StagingSubmissionDetail{}, fmt.Errorf("%w: submissionId must be a valid UUID", ErrBadRequest)
	}
	pool, err := e.poolForActor(actor)
	if err != nil {
		return StagingSubmissionDetail{}, err
	}

	var detail StagingSubmissionDetail
	var subAt time.Time
	var revAt *time.Time
	var compRaw, manifestRaw, lumpRaw, suRaw []byte
	err = pool.QueryRow(ctx, `
		SELECT
			submission_id::text, project_name, COALESCE(project_id, ''),
			submitted_by, db_role, submitted_at, status,
			plot_count, veg_row_count, source_db_sha256, compliance_passed,
			COALESCE(submitter_notes, ''), COALESCE(base_snapshot_tag, ''),
			COALESCE(reviewer_notes, ''), COALESCE(reviewed_by, ''),
			reviewed_at, COALESCE(merged_tx_id::text, ''),
			compliance_report::text, user_species_manifest::text,
			lump_rows::text, su_rows::text
		FROM staging.submissions
		WHERE submission_id = $1
	`, subID).Scan(
		&detail.Summary.SubmissionID, &detail.Summary.ProjectName, &detail.Summary.ProjectID,
		&detail.Summary.SubmittedBy, &detail.Summary.DBRole, &subAt, &detail.Summary.Status,
		&detail.Summary.PlotCount, &detail.Summary.VegRowCount, &detail.Summary.SourceDBSHA256, &detail.Summary.CompliancePassed,
		&detail.Summary.SubmitterNotes, &detail.Summary.BaseSnapshotTag,
		&detail.Summary.ReviewerNotes, &detail.Summary.ReviewedBy,
		&revAt, &detail.Summary.MergedTxID,
		&compRaw, &manifestRaw, &lumpRaw, &suRaw,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StagingSubmissionDetail{}, fmt.Errorf("%w: staging submission %s not found", ErrNotFound, subID)
		}
		return StagingSubmissionDetail{}, e.redactErr("get staging submission detail", err)
	}
	detail.Summary.SubmittedAt = subAt.UTC().Format(time.RFC3339)
	if revAt != nil {
		detail.Summary.ReviewedAt = revAt.UTC().Format(time.RFC3339)
	}
	detail.ComplianceReport = json.RawMessage(compRaw)
	_ = json.Unmarshal(manifestRaw, &detail.UserSpeciesManifest)
	if detail.UserSpeciesManifest.Species == nil {
		detail.UserSpeciesManifest.Species = []CloudUserSpeciesRecord{}
	}
	_ = json.Unmarshal(lumpRaw, &detail.LumpRows)
	if detail.LumpRows == nil {
		detail.LumpRows = []StagingLumpRow{}
	}
	_ = json.Unmarshal(suRaw, &detail.SURows)
	if detail.SURows == nil {
		detail.SURows = []StagingSURow{}
	}
	detail.Summary.UserSpeciesCount = len(detail.UserSpeciesManifest.Species)
	detail.Summary.LumpRowCount = len(detail.LumpRows)
	detail.Summary.SURowCount = len(detail.SURows)

	diffs, err := resolveProvisionalSpeciesDiffs(ctx, pool, detail.UserSpeciesManifest.Species)
	if err != nil {
		return StagingSubmissionDetail{}, e.redactErr("resolve provisional species diffs", err)
	}
	detail.ProvisionalSpeciesDiffs = diffs
	return detail, nil
}

// PreviewStagingMerge computes an indexed 3-way diff preview (Custodian only).
func (e *ServerExecutor) PreviewStagingMerge(ctx context.Context, actor ServerActor, req StagingMergePreviewRequest) (StagingMergePreview, error) {
	if !actor.IsCustodian() {
		return StagingMergePreview{}, fmt.Errorf("%w: custodian access required to preview 3-way merge", ErrForbidden)
	}
	subID := strings.TrimSpace(req.SubmissionID)
	if _, err := uuid.Parse(subID); err != nil {
		return StagingMergePreview{}, fmt.Errorf("%w: submissionId must be a valid UUID", ErrBadRequest)
	}
	pool, err := e.requireCustodianPool()
	if err != nil {
		return StagingMergePreview{}, err
	}
	preview, _, _, _, err := buildStagingMergePreviewOnQueryer(ctx, pool, subID, req.BaseDBPath, req.BaseProject)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			return StagingMergePreview{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		return StagingMergePreview{}, e.redactErr("preview staging-to-BECMaster merge", err)
	}
	// Never echo server temp filesystem path back to HTTP clients.
	preview.BaseDBPath = ""
	return preview, nil
}

// ExecuteStagingMerge commits selective staging -> becmaster changes inside SERIALIZABLE transaction (Custodian only).
func (e *ServerExecutor) ExecuteStagingMerge(ctx context.Context, actor ServerActor, req StagingMergeExecuteRequest) (StagingMergeResult, error) {
	if !actor.IsCustodian() {
		return StagingMergeResult{}, fmt.Errorf("%w: custodian access required to merge into BECMaster", ErrForbidden)
	}
	subID, defaultRes, err := validateStagingMergeRequest(req)
	if err != nil {
		return StagingMergeResult{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	resolveChoice := buildCloudMergeChoiceResolver(req, defaultRes)

	conn, closeConn, err := e.openDedicatedCustodianConn(ctx)
	if err != nil {
		return StagingMergeResult{}, err
	}
	defer closeConn()

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return StagingMergeResult{}, e.redactErr("begin SERIALIZABLE merge transaction", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	verifiedActor := actor.AuditLabel()
	lockedActor, err := lockPendingStagingSubmission(ctx, tx, subID, verifiedActor, e.redactCreds)
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "not found") {
			return StagingMergeResult{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		if strings.Contains(low, "only 'pending'") {
			return StagingMergeResult{}, fmt.Errorf("%w: %v", ErrConflict, err)
		}
		return StagingMergeResult{}, err
	}

	preview, srcSnap, tgtSnap, srcSHA, err := buildStagingMergePreviewOnQueryer(ctx, tx, subID, req.BaseDBPath, req.BaseProject)
	if err != nil {
		return StagingMergeResult{}, e.redactErr("re-verify merge preview inside SERIALIZABLE transaction", err)
	}
	if preview.PreviewDigest != strings.TrimSpace(req.ExpectedPreviewDigest) {
		return StagingMergeResult{}, fmt.Errorf("%w: staging or BECMaster plots changed since preview; re-run merge preview before merging", ErrConflict)
	}

	exec := &cloudStagingMergeExecutor{
		ctx:                ctx,
		tx:                 tx,
		creds:              e.redactCreds,
		req:                req,
		subID:              subID,
		actor:              lockedActor,
		mergeTxID:          uuid.NewString(),
		nowEditStr:         time.Now().UTC().Format("2006-01-02 15:04:05"),
		nowUTC:             time.Now().UTC(),
		preview:            preview,
		srcSnap:            srcSnap,
		tgtSnap:            tgtSnap,
		srcSHA:             srcSHA,
		resolveChoice:      resolveChoice,
		allocatedIDs:       []int64{},
		reservedDeletedIDs: []int64{},
	}

	res, err := exec.executeAndCommit()
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "40001" {
			return StagingMergeResult{}, fmt.Errorf("%w: concurrent custodian update detected (SQLSTATE 40001); re-run merge preview and retry", ErrConflict)
		}
		if strings.Contains(err.Error(), "40001") || strings.Contains(strings.ToLower(err.Error()), "could not serialize") {
			return StagingMergeResult{}, fmt.Errorf("%w: concurrent custodian update detected; re-run merge preview and retry", ErrConflict)
		}
		return StagingMergeResult{}, err
	}
	return res, nil
}

// RejectStagingSubmission marks a pending submission rejected.
// Contributors may withdraw/reject ONLY their own pending submissions; Custodians may reject any.
func (e *ServerExecutor) RejectStagingSubmission(ctx context.Context, actor ServerActor, req RejectSubmissionRequest) (StagingSubmissionSummary, error) {
	if !actor.CanSubmitStaging() {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: contributor or custodian role is required to reject submissions", ErrForbidden)
	}
	subID := strings.TrimSpace(req.SubmissionID)
	if _, err := uuid.Parse(subID); err != nil {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: submissionId must be a valid UUID", ErrBadRequest)
	}
	notes := strings.TrimSpace(req.ReviewerNotes)
	if notes == "" {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: reviewerNotes are required when rejecting a staging submission", ErrBadRequest)
	}

	// Updating staging.submissions requires custodian PG privileges (bec_contributor is INSERT/SELECT-only),
	// so server enforces ownership/custodian RBAC strictly BEFORE issuing the UPDATE.
	pool, err := e.requireCustodianPool()
	if err != nil {
		return StagingSubmissionSummary{}, err
	}

	var curStatus, submittedBy string
	err = pool.QueryRow(ctx, `SELECT status, submitted_by FROM staging.submissions WHERE submission_id = $1`, subID).Scan(&curStatus, &submittedBy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StagingSubmissionSummary{}, fmt.Errorf("%w: staging submission %s not found", ErrNotFound, subID)
		}
		return StagingSubmissionSummary{}, e.redactErr("lookup staging submission", err)
	}
	if !actor.IsCustodian() && !submissionOwnedByActor(submittedBy, actor) {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: contributors may only reject or withdraw their own staging submissions", ErrForbidden)
	}
	if curStatus != "pending" {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: staging submission %s is in %q status (only 'pending' submissions can be rejected)", ErrConflict, subID, curStatus)
	}

	nowUTC := time.Now().UTC()
	reviewer := actor.AuditLabel()
	tag, err := pool.Exec(ctx, `
		UPDATE staging.submissions
		SET status = 'rejected',
		    reviewer_notes = $2,
		    reviewed_by = $3,
		    reviewed_at = $4
		WHERE submission_id = $1 AND status = 'pending'
	`, subID, notes, reviewer, nowUTC)
	if err != nil {
		return StagingSubmissionSummary{}, e.redactErr("reject staging submission", err)
	}
	if tag.RowsAffected() == 0 {
		return StagingSubmissionSummary{}, fmt.Errorf("%w: staging submission %s is no longer pending", ErrConflict, subID)
	}

	detail, dErr := e.GetStagingSubmissionDetail(ctx, actor, subID)
	if dErr == nil {
		return detail.Summary, nil
	}
	return StagingSubmissionSummary{
		SubmissionID:  subID,
		Status:        "rejected",
		ReviewerNotes: notes,
		ReviewedBy:    reviewer,
		ReviewedAt:    nowUTC.Format(time.RFC3339),
	}, nil
}

func submissionOwnedByActor(submittedBy string, actor ServerActor) bool {
	sub := strings.ToLower(strings.TrimSpace(submittedBy))
	email := strings.ToLower(strings.TrimSpace(actor.Email))
	if sub == "" || email == "" {
		return false
	}
	if sub == email {
		return true
	}
	return strings.Contains(sub, "<"+email+">")
}
