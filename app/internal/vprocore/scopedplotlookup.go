package vprocore

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/sqlutil"
)

type ScopedPlotLookup struct {
	PlotNumber string `json:"plotNumber"`
}

func (request *ScopedPlotLookup) UnmarshalJSON(data []byte) error {
	type plain ScopedPlotLookup
	var decoded plain
	if err := DecodeProfileLifecycleJSON(data, &decoded, "plotNumber"); err != nil {
		return err
	}
	*request = ScopedPlotLookup(decoded)
	return nil
}

type ScopedPlotLookupResult struct {
	ContextID string      `json:"contextId"`
	Plot      PlotSummary `json:"plot"`
}

func (s *ContextService) LookupScopedPlot(ctx context.Context, contextID string, request ScopedPlotLookup) (ScopedPlotLookupResult, error) {
	if request.PlotNumber == "" || !utf8.ValidString(request.PlotNumber) || strings.ContainsRune(request.PlotNumber, 0) {
		return ScopedPlotLookupResult{}, errors.New("find requires a nonempty literal plot number with complete Unicode and no NUL; no normalization")
	}
	return WithContextPlotRequest(ctx, s, contextID, func(plots *PlotService) (result ScopedPlotLookupResult, resultErr error) {
		owner := plots.Projects.Sqlite
		if err := sqlutil.AcquireMutexLease(ctx, &owner.mu); err != nil {
			return result, err
		}
		defer owner.mu.Unlock()
		if err := ProfileOwnedFiles(owner); err != nil {
			return result, err
		}
		tx, err := owner.BeginReadSnapshot(ctx)
		if err != nil {
			return result, err
		}
		defer func() {
			if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
				resultErr = errors.Join(resultErr, err)
			}
			if resultErr != nil {
				result = ScopedPlotLookupResult{}
			}
		}()
		var env, admin int
		project := owner.Selection.Project
		if err := tx.QueryRowContext(ctx, `SELECT
			(SELECT COUNT(*) FROM project.`+QuoteHeaderIdentifier(project+"_Env")+` WHERE `+ExactTextPlotPredicate("PlotNumber")+`),
			(SELECT COUNT(*) FROM project.`+QuoteHeaderIdentifier(project+"_Admin")+` WHERE `+ExactTextPlotPredicate("Plot")+`)`,
			request.PlotNumber, request.PlotNumber, request.PlotNumber, request.PlotNumber).Scan(&env, &admin); err != nil {
			return result, err
		}
		if env != 1 || admin != 1 {
			return result, errors.New("literal plot requires exactly one original Env and Admin record; missing or ambiguous identity cannot be opened")
		}
		lookupSQL := `SELECT env.PlotNumber, env.FieldNumber, env.PlotRepresenting, env.Zone, env.SubZone, env.SiteSeries
			FROM project.` + QuoteHeaderIdentifier(project+"_Env") + ` AS env
			WHERE ` + ExactTextPlotPredicate("env.PlotNumber")
		if owner.Selection.SU != "None" {
			lookupSQL += ` AND EXISTS(SELECT 1 FROM su.` + QuoteHeaderIdentifier(owner.Selection.SU+"_SU") + ` AS su WHERE ` + ExactTextPlotJoin("su.PlotNumber", "env.PlotNumber") + `)`
		}
		if err := tx.QueryRowContext(ctx, lookupSQL, request.PlotNumber, request.PlotNumber).
			Scan(&result.Plot.PlotNumber, &result.Plot.FieldNumber, &result.Plot.PlotRepresenting,
				&result.Plot.Zone, &result.Plot.SubZone, &result.Plot.SiteSeries); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return result, errors.New("literal plot is outside the current project/SU recordset; current scope is unchanged")
			}
			return result, err
		}
		if err := ProfileOwnedFiles(owner); err != nil {
			return result, err
		}
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := tx.Commit(); err != nil {
			return result, err
		}
		result.ContextID = contextID
		return result, nil
	})
}
