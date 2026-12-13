package classification

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/boostao/vpro/app/internal/vprocore"
)

type ProjectPlotProfileChoices struct {
	EnvFields     []string                       `json:"envFields"`
	HumusFields   []string                       `json:"humusFields"`
	MineralFields []string                       `json:"mineralFields"`
	AdminFields   []string                       `json:"adminFields"`
	Species       []vprocore.ProjectMetadataCell `json:"species"`
}

func readOptionalProfileTableFields(ctx context.Context, conn *sql.Conn, tableName string) []string {
	columns, err := vprocore.ReadSQLiteStorageColumns(ctx, conn, "project", tableName)
	if err != nil {
		return []string{}
	}
	fields := make([]string, 0, len(columns))
	for _, column := range columns {
		fields = append(fields, column.Name)
	}
	return fields
}

func ListProjectPlotProfileChoices(s *vprocore.ContextService, ctx context.Context, contextID string) (ProjectPlotProfileChoices, error) {
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (ProjectPlotProfileChoices, error) {
		c := plots.Projects.Sqlite
		return vprocore.WithCoordinatorConnValue(ctx, c, func(conn *sql.Conn) (result ProjectPlotProfileChoices, resultErr error) {
			if err := vprocore.ProfileOwnedFiles(c); err != nil {
				return result, err
			}
			columns, err := vprocore.ReadSQLiteStorageColumns(ctx, conn, "project", c.Selection.Project+"_Env")
			if err != nil {
				return result, fmt.Errorf("selected project Env field suggestions unavailable: %w", err)
			}
			result.EnvFields = []string{}
			for _, column := range columns {
				result.EnvFields = append(result.EnvFields, column.Name)
			}
			result.HumusFields = readOptionalProfileTableFields(ctx, conn, c.Selection.Project+"_Humus")
			result.MineralFields = readOptionalProfileTableFields(ctx, conn, c.Selection.Project+"_Mineral")
			result.AdminFields = readOptionalProfileTableFields(ctx, conn, c.Selection.Project+"_Admin")
			rows, err := conn.QueryContext(ctx, `SELECT typeof(Code),CAST(Code AS BLOB)
				FROM "VLists"."USysAllSpecs" GROUP BY Code ORDER BY Code COLLATE BINARY`)
			if err != nil {
				return result, fmt.Errorf("source profile species suggestions unavailable: %w", err)
			}
			defer func() {
				resultErr = errors.Join(resultErr, rows.Close())
				if resultErr != nil {
					result = ProjectPlotProfileChoices{}
				}
			}()
			result.Species = []vprocore.ProjectMetadataCell{}
			for rows.Next() {
				var storage string
				var raw []byte
				if err := rows.Scan(&storage, &raw); err != nil {
					return result, err
				}
				cell, err := vprocore.ProjectMetadataCellInternal(storage, raw)
				if err != nil {
					return result, err
				}
				result.Species = append(result.Species, cell)
			}
			if err := rows.Err(); err != nil {
				return result, err
			}
			return result, vprocore.ProfileOwnedFiles(c)
		})
	})
}
