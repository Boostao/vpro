//go:build !vpro_headless

package interchange

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/accessimport"
	"github.com/boostao/vpro/app/internal/accessreader"
	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

// AccessStandaloneMensurationImportRequest configures importing _TreePlot / _Trees tables
// from a standalone tree-only (or full) Access .accdb/.mdb database into the active SQLite project.
type AccessStandaloneMensurationImportRequest struct {
	SourcePath              string `json:"sourcePath"`
	SourceProject           string `json:"sourceProject,omitempty"`
	ReplaceExisting         bool   `json:"replaceExisting"`
	RequireExistingEnvPlots *bool  `json:"requireExistingEnvPlots,omitempty"`
}

func (r *AccessStandaloneMensurationImportRequest) UnmarshalJSON(data []byte) error {
	type plain AccessStandaloneMensurationImportRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// AccessStandaloneMensurationImportResult summarizes a standalone Access mensuration import
// into an existing VPro SQLite project database.
type AccessStandaloneMensurationImportResult struct {
	SourcePath              string `json:"sourcePath"`
	SourceProject           string `json:"sourceProject"`
	TargetProject           string `json:"targetProject"`
	StandaloneTreeOnly      bool   `json:"standaloneTreeOnly"`
	TreePlotSourceTable     string `json:"treePlotSourceTable,omitempty"`
	TreesSourceTable        string `json:"treesSourceTable,omitempty"`
	TreePlotRowsImported    int    `json:"treePlotRowsImported"`
	TreesRowsImported       int    `json:"treesRowsImported"`
	QuarantinedMalformedRow int    `json:"quarantinedMalformedRows"`
	QuarantinedOrphanRows   int    `json:"quarantinedOrphanRows"`
}

// AccessStandaloneSUImportRequest configures converting a standalone *_SU table inside an
// Access .accdb/.mdb database (with or without _Env) into a VP08-compatible SQLite .db file.
type AccessStandaloneSUImportRequest struct {
	SourcePath      string `json:"sourcePath"`
	SourceSUName    string `json:"sourceSuName,omitempty"`
	TargetSUName    string `json:"targetSuName,omitempty"`
	DestinationPath string `json:"destinationPath,omitempty"`
}

func (r *AccessStandaloneSUImportRequest) UnmarshalJSON(data []byte) error {
	type plain AccessStandaloneSUImportRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// AccessStandaloneSUImportResult summarizes a standalone Access *_SU -> SQLite conversion.
type AccessStandaloneSUImportResult struct {
	SourcePath              string `json:"sourcePath"`
	SourceTable             string `json:"sourceTable"`
	SourceSUName            string `json:"sourceSuName"`
	TargetSUName            string `json:"targetSuName"`
	Description             string `json:"description"`
	DestinationPath         string `json:"destinationPath"`
	DestinationSHA          string `json:"destinationSha256"`
	RowCount                int    `json:"rowCount"`
	QuarantinedMalformedRow int    `json:"quarantinedMalformedRows"`
}

// AccessStandaloneHierarchyImportRequest configures converting a standalone *_Hierarchy table
// inside an Access .accdb/.mdb database (with or without _Env) into a VP08-compatible SQLite .db file.
type AccessStandaloneHierarchyImportRequest struct {
	SourcePath          string `json:"sourcePath"`
	SourceHierarchyName string `json:"sourceHierarchyName,omitempty"`
	TargetHierarchyName string `json:"targetHierarchyName,omitempty"`
	DestinationPath     string `json:"destinationPath,omitempty"`
}

func (r *AccessStandaloneHierarchyImportRequest) UnmarshalJSON(data []byte) error {
	type plain AccessStandaloneHierarchyImportRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

// AccessStandaloneHierarchyImportResult summarizes a standalone Access *_Hierarchy -> SQLite conversion.
type AccessStandaloneHierarchyImportResult struct {
	SourcePath              string `json:"sourcePath"`
	SourceTable             string `json:"sourceTable"`
	SourceHierarchyName     string `json:"sourceHierarchyName"`
	TargetHierarchyName     string `json:"targetHierarchyName"`
	Description             string `json:"description"`
	DestinationPath         string `json:"destinationPath"`
	DestinationSHA          string `json:"destinationSha256"`
	RowCount                int    `json:"rowCount"`
	QuarantinedMalformedRow int    `json:"quarantinedMalformedRows"`
}

// ImportAccessStandaloneMensuration atomically imports _TreePlot and/or _Trees from a standalone
// tree-only (or full) Access .accdb/.mdb file into the currently active SQLite project database,
// ensuring USysTreePlot / USysTrees views are live immediately after commit.
func ImportAccessStandaloneMensuration(
	s *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req AccessStandaloneMensurationImportRequest,
) (AccessStandaloneMensurationImportResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return AccessStandaloneMensurationImportResult{}, err
	}
	if s == nil {
		return AccessStandaloneMensurationImportResult{}, errors.New("project context service is unavailable")
	}
	resolvedSource, digestBefore, err := resolveAccessSourcePathContext(ctx, req.SourcePath)
	if err != nil {
		return AccessStandaloneMensurationImportResult{}, err
	}
	accessDB, err := accessreader.Open(resolvedSource)
	if err != nil {
		return AccessStandaloneMensurationImportResult{}, formatAccessReaderError(resolvedSource, err)
	}
	candidate, err := accessimport.MatchMensurationCandidate(accessDB, req.SourceProject)
	if err != nil {
		return AccessStandaloneMensurationImportResult{}, err
	}
	if candidate == nil {
		return AccessStandaloneMensurationImportResult{}, fmt.Errorf("no _TreePlot or _Trees mensuration tables were found in %s", filepath.Base(resolvedSource))
	}

	requireEnv := true
	if req.RequireExistingEnvPlots != nil {
		requireEnv = *req.RequireExistingEnvPlots
	}

	var result AccessStandaloneMensurationImportResult
	var refreshOwner *vprocore.SqliteContext
	editErr := s.Edit(contextID, func(plots *vprocore.PlotService) error {
		if err := plots.RequireContextEdit(); err != nil {
			return err
		}
		owner := plots.Projects.Sqlite
		if owner == nil {
			return errors.New("active SQLite project context is unavailable")
		}
		refreshOwner = owner
		targetProject := owner.Selection.Project
		user := strings.TrimSpace(plots.CurrentUser)
		if user == "" {
			user = "User"
		}
		auditStrength := plots.AuditStrength

		return owner.WithImmediateWriteTx(ctx, func(wtx *vprocore.WriteTx) error {
			if _, _, err := vprocore.EnsureMensurationTablesTx(ctx, wtx.Tx, targetProject); err != nil {
				return err
			}
			var hasMeta bool
			if err := wtx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM main.sqlite_master WHERE type='table' AND name='_table_metadata')`).Scan(&hasMeta); err != nil {
				return err
			}
			if hasMeta {
				if candidate.HasTreePlot && strings.TrimSpace(candidate.TreePlotDescription) != "" {
					if _, err := wtx.ExecContext(ctx, `INSERT OR REPLACE INTO main."_table_metadata" ("table_name","description") VALUES (?, ?)`,
						targetProject+"_"+vprocore.MensurationTreePlotSuffix, defaultDescription(candidate.TreePlotDescription, "VP08")); err != nil {
						return err
					}
				}
				if candidate.HasTrees && strings.TrimSpace(candidate.TreesDescription) != "" {
					if _, err := wtx.ExecContext(ctx, `INSERT OR REPLACE INTO main."_table_metadata" ("table_name","description") VALUES (?, ?)`,
						targetProject+"_"+vprocore.MensurationTreesSuffix, defaultDescription(candidate.TreesDescription, "VP08")); err != nil {
						return err
					}
				}
			}

			if _, err := wtx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS "__VPRO_ImportQuarantine" (
				"ID" INTEGER PRIMARY KEY AUTOINCREMENT,
				"SourceTable" TEXT NOT NULL,
				"SourceRow" INTEGER NOT NULL,
				"PlotNumber" TEXT NOT NULL,
				"Reason" TEXT NOT NULL,
				"PayloadJSON" TEXT NOT NULL
			)`); err != nil {
				return err
			}
			quarantineStmt, err := wtx.PrepareContext(ctx, `INSERT INTO "__VPRO_ImportQuarantine" ("SourceTable","SourceRow","PlotNumber","Reason","PayloadJSON") VALUES (?,?,?,?,?)`)
			if err != nil {
				return err
			}
			defer quarantineStmt.Close()

			var validEnvPlots map[string]struct{}
			if requireEnv {
				validEnvPlots = make(map[string]struct{}, 256)
				envRows, qErr := wtx.QueryContext(ctx, `SELECT "PlotNumber" FROM `+vprocore.QuoteHeaderIdentifier(targetProject+"_Env")+` WHERE typeof("PlotNumber") = 'text'`)
				if qErr != nil {
					return qErr
				}
				if scanErr := func() error {
					defer envRows.Close()
					for envRows.Next() {
						var pn string
						if err := envRows.Scan(&pn); err != nil {
							return err
						}
						if pn != "" {
							validEnvPlots[pn] = struct{}{}
						}
					}
					return envRows.Err()
				}(); scanErr != nil {
					return scanErr
				}
			}

			res := AccessStandaloneMensurationImportResult{
				SourcePath:         resolvedSource,
				SourceProject:      candidate.SourceProject,
				TargetProject:      targetProject,
				StandaloneTreeOnly: candidate.StandaloneTreeOnly,
			}

			if candidate.HasTreePlot {
				targetTable := targetProject + "_" + vprocore.MensurationTreePlotSuffix
				res.TreePlotSourceTable = candidate.TreePlotTable
				if req.ReplaceExisting {
					if _, err := wtx.ExecContext(ctx, `DELETE FROM `+vprocore.QuoteHeaderIdentifier(targetTable)); err != nil {
						return err
					}
				}
				m, err := streamAccessTableIntoSQLite(ctx, accessDB, wtx.Tx, quarantineStmt, nil, candidate.TreePlotTable, validEnvPlots, []streamInsertSpec{
					{
						targetTable:     targetTable,
						columnOverrides: buildTreePlotBoolOverrides(),
						requireEnvPlot:  requireEnv,
					},
				})
				if err != nil {
					return err
				}
				res.TreePlotRowsImported = m.importedRows
				res.QuarantinedMalformedRow += m.malformedRows
				res.QuarantinedOrphanRows += m.orphanRows
			}

			if candidate.HasTrees {
				targetTable := targetProject + "_" + vprocore.MensurationTreesSuffix
				res.TreesSourceTable = candidate.TreesTable
				if req.ReplaceExisting {
					if _, err := wtx.ExecContext(ctx, `DELETE FROM `+vprocore.QuoteHeaderIdentifier(targetTable)); err != nil {
						return err
					}
				}
				m, err := streamAccessTableIntoSQLite(ctx, accessDB, wtx.Tx, quarantineStmt, nil, candidate.TreesTable, validEnvPlots, []streamInsertSpec{
					{
						targetTable:    targetTable,
						requireEnvPlot: requireEnv,
					},
				})
				if err != nil {
					return err
				}
				res.TreesRowsImported = m.importedRows
				res.QuarantinedMalformedRow += m.malformedRows
				res.QuarantinedOrphanRows += m.orphanRows
			}

			_, digestAfter, dErr := resolveAccessSourcePathContext(ctx, resolvedSource)
			if dErr != nil || digestAfter != digestBefore {
				return errors.New("source Access database changed during mensuration import; transaction rolled back")
			}

			if auditStrength > 0 {
				now := time.Now().Format("2006-01-02 15:04:05")
				field := "ImportMensuration"
				summary := fmt.Sprintf("%s (TreePlot=%d, Trees=%d)", filepath.Base(resolvedSource), res.TreePlotRowsImported, res.TreesRowsImported)
				if _, err := wtx.RecordAudit(ctx, vprocore.AuditWriteEntry{
					Project:   targetProject,
					User:      user,
					Table:     "_" + vprocore.MensurationTreePlotSuffix,
					EditField: &field,
					EditWhen:  now,
					AfterEdit: summary,
				}); err != nil {
					return err
				}
			}

			result = res
			return ctx.Err()
		})
	})
	if editErr != nil {
		return AccessStandaloneMensurationImportResult{}, editErr
	}
	if refreshOwner != nil {
		if err := refreshOwner.EnsureMensurationViews(ctx); err != nil {
			return result, fmt.Errorf("mensuration tables imported, but refreshing USysTreePlot/USysTrees views failed: %w", err)
		}
	}
	return result, nil
}

func resolveStandaloneResourceName(rawTarget, fallbackSource, label string) (string, error) {
	name := strings.TrimSpace(rawTarget)
	if name == "" {
		name = sanitizeProjectSuggestion(fallbackSource)
	}
	if !vprocore.ProjectNamePattern.MatchString(name) || strings.EqualFold(name, "None") {
		return "", fmt.Errorf("target %s name %q must start with a letter, use only letters/digits/underscore (max 31 chars), and not be None", label, name)
	}
	return name, nil
}

func resolveStandaloneDestPath(projectsDir, requestedDest, defaultFileBase, label string) (string, os.FileInfo, error) {
	dest := strings.TrimSpace(requestedDest)
	if dest == "" {
		dest = suggestStandaloneDBPath(projectsDir, defaultFileBase)
	} else if !strings.EqualFold(filepath.Ext(dest), ".db") {
		dest += ".db"
	}
	return vprocore.FreshSQLiteDestination(dest, label)
}

func publishStandaloneAccessSQLite(
	ctx context.Context,
	tmpPath, resolvedDest string,
	parentInfo os.FileInfo,
	resolvedSource, sourceDigestBefore string,
	verify func(string) error,
	published *bool,
) (string, error) {
	_, sourceDigestAfter, err := resolveAccessSourcePathContext(ctx, resolvedSource)
	if err != nil || sourceDigestAfter != sourceDigestBefore {
		return "", errors.New("source Access database changed during import; publication aborted")
	}
	if verify != nil {
		if err := verify(tmpPath); err != nil {
			return "", err
		}
	}
	currentParent, err := os.Stat(filepath.Dir(resolvedDest))
	if err != nil || !os.SameFile(parentInfo, currentParent) {
		return "", errors.New("destination parent directory changed during import; publication aborted")
	}
	if err := sqlutil.LinkOrCreateExclusive(tmpPath, resolvedDest); err != nil {
		return "", fmt.Errorf("publish SQLite database %s: %w", resolvedDest, err)
	}
	*published = true
	_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)

	if err := vprocore.InitializeSQLiteWAL(ctx, resolvedDest); err != nil {
		_ = sqlutil.RemoveSQLiteWithSidecars(resolvedDest)
		return "", fmt.Errorf("initialize SQLite WAL on %s: %w", resolvedDest, err)
	}
	return streamFileSHA256Context(ctx, resolvedDest)
}

// ImportAccessStandaloneSU converts a standalone *_SU table from an Access .accdb/.mdb file
// (even when the Access database contains zero *_Env tables) into a VP08-compatible SQLite .db file.
func ImportAccessStandaloneSU(
	s *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req AccessStandaloneSUImportRequest,
) (_ AccessStandaloneSUImportResult, resultErr error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return AccessStandaloneSUImportResult{}, err
	}
	var projectsDir string
	if _, err := vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		projectsDir = filepath.Join(plots.Projects.Root, "projects")
		return struct{}{}, nil
	}); err != nil {
		return AccessStandaloneSUImportResult{}, err
	}

	resolvedSource, digestBefore, err := resolveAccessSourcePathContext(ctx, req.SourcePath)
	if err != nil {
		return AccessStandaloneSUImportResult{}, err
	}
	accessDB, err := accessreader.Open(resolvedSource)
	if err != nil {
		return AccessStandaloneSUImportResult{}, formatAccessReaderError(resolvedSource, err)
	}
	tables, err := accessDB.Tables()
	if err != nil {
		return AccessStandaloneSUImportResult{}, formatAccessReaderError(resolvedSource, err)
	}
	suEntries, _ := discoverAccessCompanions(accessDB, tables)
	if len(suEntries) == 0 {
		return AccessStandaloneSUImportResult{}, fmt.Errorf("no compatible *_SU table was found in %s", filepath.Base(resolvedSource))
	}

	var chosen *accessSourceSUEntry
	requestedSU := strings.TrimSpace(req.SourceSUName)
	if requestedSU != "" {
		for i := range suEntries {
			if strings.EqualFold(suEntries[i].prefix, requestedSU) || strings.EqualFold(suEntries[i].table, requestedSU) {
				chosen = &suEntries[i]
				break
			}
		}
		if chosen == nil {
			return AccessStandaloneSUImportResult{}, fmt.Errorf("Site Unit table %q was not found in %s", requestedSU, filepath.Base(resolvedSource))
		}
	} else if len(suEntries) == 1 {
		chosen = &suEntries[0]
	} else {
		names := make([]string, len(suEntries))
		for i, entry := range suEntries {
			names[i] = entry.prefix
		}
		return AccessStandaloneSUImportResult{}, fmt.Errorf("multiple *_SU tables found (%s); specify sourceSuName explicitly", strings.Join(names, ", "))
	}

	targetName, err := resolveStandaloneResourceName(req.TargetSUName, chosen.prefix, "Site Unit")
	if err != nil {
		return AccessStandaloneSUImportResult{}, err
	}
	resolvedDest, parentInfo, err := resolveStandaloneDestPath(projectsDir, req.DestinationPath, targetName+"_SU", "Site Unit")
	if err != nil {
		return AccessStandaloneSUImportResult{}, err
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(resolvedDest), ".vpro-access-su-*.db")
	if err != nil {
		return AccessStandaloneSUImportResult{}, err
	}
	tmpPath := tmpFile.Name()
	published := false
	defer func() {
		if !published {
			_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)
		}
	}()
	if err := tmpFile.Chmod(0600); err != nil {
		_ = tmpFile.Close()
		return AccessStandaloneSUImportResult{}, err
	}
	if err := tmpFile.Close(); err != nil {
		return AccessStandaloneSUImportResult{}, err
	}

	sqlDB, err := sqlutil.OpenStagedSQLite(tmpPath, sqlutil.StagedSQLiteOptions{FastMemoryJournal: true})
	if err != nil {
		return AccessStandaloneSUImportResult{}, err
	}
	tx, err := sqlutil.BeginStagedTx(ctx, sqlDB)
	if err != nil {
		_ = sqlDB.Close()
		return AccessStandaloneSUImportResult{}, err
	}

	targetTable := targetName + "_SU"
	var metrics streamTableMetrics
	stageErr := func() error {
		if _, err := tx.ExecContext(ctx, `CREATE TABLE "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS "__VPRO_ImportQuarantine" (
			"ID" INTEGER PRIMARY KEY AUTOINCREMENT,
			"SourceTable" TEXT NOT NULL,
			"SourceRow" INTEGER NOT NULL,
			"PlotNumber" TEXT NOT NULL,
			"Reason" TEXT NOT NULL,
			"PayloadJSON" TEXT NOT NULL
		)`); err != nil {
			return err
		}
		quarantineStmt, err := tx.PrepareContext(ctx, `INSERT INTO "__VPRO_ImportQuarantine" ("SourceTable","SourceRow","PlotNumber","Reason","PayloadJSON") VALUES (?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer quarantineStmt.Close()

		qTable := vprocore.QuoteHeaderIdentifier(targetTable)
		if _, err := tx.ExecContext(ctx, `CREATE TABLE `+qTable+` ("PlotNumber" VARCHAR, "SiteUnit" VARCHAR)`); err != nil {
			return err
		}
		m, err := streamAccessTableIntoSQLite(ctx, accessDB, tx, quarantineStmt, nil, chosen.table, nil, []streamInsertSpec{
			{
				targetTable:    targetTable,
				targetToSource: [][2]string{{"PlotNumber", "PlotNumber"}, {"SiteUnit", "SiteUnit"}},
				requireEnvPlot: false,
				dedupePlotKey:  true,
			},
		})
		if err != nil {
			return err
		}
		metrics = m
		if _, err := tx.ExecContext(ctx,
			`CREATE UNIQUE INDEX `+vprocore.QuoteHeaderIdentifier("uidx_"+targetTable+"_PlotNumber")+` ON `+qTable+` ("PlotNumber");
			 CREATE INDEX `+vprocore.QuoteHeaderIdentifier("idx_"+targetTable+"_SiteUnit")+` ON `+qTable+` ("SiteUnit");`,
		); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO "_table_metadata" ("table_name","description") VALUES (?, ?)`, targetTable, chosen.description); err != nil {
			return err
		}
		return ctx.Err()
	}()
	if stageErr != nil {
		_ = tx.Rollback()
		_ = sqlDB.Close()
		return AccessStandaloneSUImportResult{}, stageErr
	}
	if err := sqlutil.CommitStagedTx(ctx, tx); err != nil {
		_ = sqlDB.Close()
		return AccessStandaloneSUImportResult{}, err
	}
	_, _ = sqlDB.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE); PRAGMA journal_mode = DELETE;")
	if err := sqlDB.Close(); err != nil {
		return AccessStandaloneSUImportResult{}, err
	}

	destSHA, err := publishStandaloneAccessSQLite(ctx, tmpPath, resolvedDest, parentInfo, resolvedSource, digestBefore, func(stagedPath string) error {
		insp, iErr := vprocore.InspectWorkspaceSQLiteFile(ctx, stagedPath)
		if iErr != nil {
			return fmt.Errorf("verify staged SQLite SU database: %w", iErr)
		}
		for _, su := range insp.SUs {
			if su.Name == targetName && su.Compatible {
				return nil
			}
		}
		return fmt.Errorf("staged SQLite database did not pass SU compatibility validation for %s", targetName)
	}, &published)
	if err != nil {
		return AccessStandaloneSUImportResult{}, err
	}

	return AccessStandaloneSUImportResult{
		SourcePath:              resolvedSource,
		SourceTable:             chosen.table,
		SourceSUName:            chosen.prefix,
		TargetSUName:            targetName,
		Description:             chosen.description,
		DestinationPath:         resolvedDest,
		DestinationSHA:          destSHA,
		RowCount:                metrics.importedRows,
		QuarantinedMalformedRow: metrics.malformedRows,
	}, nil
}

// ImportAccessStandaloneHierarchy converts a standalone *_Hierarchy table from an Access .accdb/.mdb
// file (even when the Access database contains zero *_Env tables) into a VP08-compatible SQLite .db file.
func ImportAccessStandaloneHierarchy(
	s *vprocore.ContextService,
	ctx context.Context,
	contextID string,
	req AccessStandaloneHierarchyImportRequest,
) (_ AccessStandaloneHierarchyImportResult, resultErr error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}
	var projectsDir string
	if _, err := vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		projectsDir = filepath.Join(plots.Projects.Root, "projects")
		return struct{}{}, nil
	}); err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}

	resolvedSource, digestBefore, err := resolveAccessSourcePathContext(ctx, req.SourcePath)
	if err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}
	accessDB, err := accessreader.Open(resolvedSource)
	if err != nil {
		return AccessStandaloneHierarchyImportResult{}, formatAccessReaderError(resolvedSource, err)
	}
	tables, err := accessDB.Tables()
	if err != nil {
		return AccessStandaloneHierarchyImportResult{}, formatAccessReaderError(resolvedSource, err)
	}
	_, companions := discoverAccessCompanions(accessDB, tables)
	var hierEntries []accessCompanionSourceTable
	for _, comp := range companions {
		if comp.kind == "Hierarchy" {
			hierEntries = append(hierEntries, comp)
		}
	}
	if len(hierEntries) == 0 {
		return AccessStandaloneHierarchyImportResult{}, fmt.Errorf("no compatible *_Hierarchy table was found in %s", filepath.Base(resolvedSource))
	}

	var chosen *accessCompanionSourceTable
	requestedHier := strings.TrimSpace(req.SourceHierarchyName)
	if requestedHier != "" {
		for i := range hierEntries {
			if strings.EqualFold(hierEntries[i].prefix, requestedHier) || strings.EqualFold(hierEntries[i].sourceTable, requestedHier) {
				chosen = &hierEntries[i]
				break
			}
		}
		if chosen == nil {
			return AccessStandaloneHierarchyImportResult{}, fmt.Errorf("Hierarchy table %q was not found in %s", requestedHier, filepath.Base(resolvedSource))
		}
	} else if len(hierEntries) == 1 {
		chosen = &hierEntries[0]
	} else {
		names := make([]string, len(hierEntries))
		for i, entry := range hierEntries {
			names[i] = entry.prefix
		}
		return AccessStandaloneHierarchyImportResult{}, fmt.Errorf("multiple *_Hierarchy tables found (%s); specify sourceHierarchyName explicitly", strings.Join(names, ", "))
	}

	targetName, err := resolveStandaloneResourceName(req.TargetHierarchyName, chosen.prefix, "Hierarchy")
	if err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}
	resolvedDest, parentInfo, err := resolveStandaloneDestPath(projectsDir, req.DestinationPath, targetName+"_Hierarchy", "Hierarchy")
	if err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(resolvedDest), ".vpro-access-hier-*.db")
	if err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}
	tmpPath := tmpFile.Name()
	published := false
	defer func() {
		if !published {
			_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)
		}
	}()
	if err := tmpFile.Chmod(0600); err != nil {
		_ = tmpFile.Close()
		return AccessStandaloneHierarchyImportResult{}, err
	}
	if err := tmpFile.Close(); err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}

	sqlDB, err := sqlutil.OpenStagedSQLite(tmpPath, sqlutil.StagedSQLiteOptions{FastMemoryJournal: true})
	if err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}
	tx, err := sqlutil.BeginStagedTx(ctx, sqlDB)
	if err != nil {
		_ = sqlDB.Close()
		return AccessStandaloneHierarchyImportResult{}, err
	}

	targetTable := targetName + "_Hierarchy"
	var metrics streamTableMetrics
	stageErr := func() error {
		if _, err := tx.ExecContext(ctx, `CREATE TABLE "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS "__VPRO_ImportQuarantine" (
			"ID" INTEGER PRIMARY KEY AUTOINCREMENT,
			"SourceTable" TEXT NOT NULL,
			"SourceRow" INTEGER NOT NULL,
			"PlotNumber" TEXT NOT NULL,
			"Reason" TEXT NOT NULL,
			"PayloadJSON" TEXT NOT NULL
		)`); err != nil {
			return err
		}
		quarantineStmt, err := tx.PrepareContext(ctx, `INSERT INTO "__VPRO_ImportQuarantine" ("SourceTable","SourceRow","PlotNumber","Reason","PayloadJSON") VALUES (?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer quarantineStmt.Close()

		if err := createCompanionTableSchema(ctx, tx, targetTable, "Hierarchy"); err != nil {
			return err
		}
		m, err := streamAccessTableIntoSQLite(ctx, accessDB, tx, quarantineStmt, nil, chosen.sourceTable, nil, []streamInsertSpec{
			{
				targetTable: targetTable,
			},
		})
		if err != nil {
			return err
		}
		metrics = m
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO "_table_metadata" ("table_name","description") VALUES (?, ?)`, targetTable, chosen.description); err != nil {
			return err
		}
		return ctx.Err()
	}()
	if stageErr != nil {
		_ = tx.Rollback()
		_ = sqlDB.Close()
		return AccessStandaloneHierarchyImportResult{}, stageErr
	}
	if err := sqlutil.CommitStagedTx(ctx, tx); err != nil {
		_ = sqlDB.Close()
		return AccessStandaloneHierarchyImportResult{}, err
	}
	_, _ = sqlDB.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE); PRAGMA journal_mode = DELETE;")
	if err := sqlDB.Close(); err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}

	destSHA, err := publishStandaloneAccessSQLite(ctx, tmpPath, resolvedDest, parentInfo, resolvedSource, digestBefore, func(stagedPath string) error {
		insp, iErr := vprocore.InspectWorkspaceSQLiteFile(ctx, stagedPath)
		if iErr != nil {
			return fmt.Errorf("verify staged SQLite Hierarchy database: %w", iErr)
		}
		for _, h := range insp.Hierarchies {
			if h.Name == targetName && h.Compatible {
				return nil
			}
		}
		return fmt.Errorf("staged SQLite database did not pass Hierarchy compatibility validation for %s", targetName)
	}, &published)
	if err != nil {
		return AccessStandaloneHierarchyImportResult{}, err
	}

	return AccessStandaloneHierarchyImportResult{
		SourcePath:              resolvedSource,
		SourceTable:             chosen.sourceTable,
		SourceHierarchyName:     chosen.prefix,
		TargetHierarchyName:     targetName,
		Description:             chosen.description,
		DestinationPath:         resolvedDest,
		DestinationSHA:          destSHA,
		RowCount:                metrics.importedRows,
		QuarantinedMalformedRow: metrics.malformedRows,
	}, nil
}
