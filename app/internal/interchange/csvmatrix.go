package interchange

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
)

type LongTidyCSVRequest struct {
	DestinationPath string `json:"destinationPath,omitempty"`
	LumpTable       string `json:"lumpTable,omitempty"`
	LumpDBPath      string `json:"lumpDbPath,omitempty"`
}

func (r *LongTidyCSVRequest) UnmarshalJSON(data []byte) error {
	type plain LongTidyCSVRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type WideMatrixCSVRequest struct {
	DestinationPath string `json:"destinationPath,omitempty"`
	LayerMode       string `json:"layerMode"` // "rollup_all" | "strata_4" | "species_layer"
	ZeroFill        bool   `json:"zeroFill"`
	IncludeSiteUnit bool   `json:"includeSiteUnit"`
	LumpTable       string `json:"lumpTable,omitempty"`
	LumpDBPath      string `json:"lumpDbPath,omitempty"`
}

func (r *WideMatrixCSVRequest) UnmarshalJSON(data []byte) error {
	type plain WideMatrixCSVRequest
	return sqlutil.DecodeStrictJSON(data, (*plain)(r))
}

type CSVExportOutcome struct {
	Mode         string `json:"mode"`
	RowCount     int    `json:"rowCount"`
	PlotCount    int    `json:"plotCount"`
	SpeciesCount int    `json:"speciesCount"`
	ColumnCount  int    `json:"columnCount"`
	Path         string `json:"path,omitempty"`
	SHA256       string `json:"sha256"`
	PreviewCSV   string `json:"previewCsv"`
}

func extractLongVegObservations(
	ctx context.Context,
	tx *sql.Tx,
	owner *vprocore.SqliteContext,
	suByPlot map[string]string,
	sppMeta map[string]speciesLookupMeta,
	lumpMap map[string]string,
) ([]longVegObservation, error) {
	project := owner.Selection.Project
	vegTbl := "project." + vprocore.QuoteHeaderIdentifier(project+"_Veg")

	vegCols, err := readTxColumnSet(ctx, tx, "project", project+"_Veg")
	if err != nil {
		return nil, err
	}

	selectParts := []string{
		`v."PlotNumber"`,
		`COALESCE(v."ID", 0)`,
		`COALESCE(v."Species", '')`,
		`COALESCE(v."Collected", '')`,
	}
	for _, sl := range canonicalVegSublayers {
		if vegCols[strings.ToLower(sl.CoverCol)] {
			selectParts = append(selectParts, `v.`+vprocore.QuoteHeaderIdentifier(sl.CoverCol))
		} else {
			selectParts = append(selectParts, `NULL`)
		}
		if sl.HeightCol != "" && vegCols[strings.ToLower(sl.HeightCol)] {
			if sl.IsTextHt {
				selectParts = append(selectParts, `CAST(NULLIF(TRIM(CAST(v.`+vprocore.QuoteHeaderIdentifier(sl.HeightCol)+` AS TEXT)), '') AS REAL)`)
			} else {
				selectParts = append(selectParts, `v.`+vprocore.QuoteHeaderIdentifier(sl.HeightCol))
			}
		} else {
			selectParts = append(selectParts, `NULL`)
		}
	}

	cteSQL, scopePred := scopedPlotsCTEAndPredicate(owner, `v."PlotNumber"`)
	query := cteSQL + `SELECT ` + strings.Join(selectParts, ", ") + `
		FROM ` + vegTbl + ` AS v
		WHERE ` + scopePred + `
		ORDER BY v."PlotNumber", v."Species" COLLATE NOCASE, COALESCE(v."ID", 0)`

	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query project vegetation: %w", err)
	}
	defer rows.Close()

	var rawObs []longVegObservation
	scannedRows := 0
	for rows.Next() {
		if scannedRows&511 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		scannedRows++
		var plot, species, collected string
		var id int64
		var covers [15]sql.NullFloat64
		var heights [15]sql.NullFloat64
		dest := make([]any, 0, 4+30)
		dest = append(dest, &plot, &id, &species, &collected)
		for i := range canonicalVegSublayers {
			dest = append(dest, &covers[i], &heights[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		code := strings.ToUpper(strings.TrimSpace(species))
		if code == "" {
			continue
		}
		if lumpMap != nil {
			if target, ok := lumpMap[code]; ok && target != "" {
				code = target
			}
		}
		meta := sppMeta[code]
		su := suByPlot[plot]
		coll := strings.TrimSpace(collected)

		emittedAny := false
		for idx, sl := range canonicalVegSublayers {
			if !covers[idx].Valid {
				continue
			}
			cov32 := float32(covers[idx].Float64)
			cov := float64(cov32)
			if cov < 0 {
				continue
			}
			emittedAny = true
			// Clean float32 decimal artifacts to 4 decimals without rounding valid < 100
			// float32 covers (such as 99.999996) up to 100.0 (used by rdsexport.go / veg_long).
			rounded := math.Round(cov*10000) / 10000
			if cov32 < 100 && rounded >= 100 {
				rounded = 99.9999
			}
			cov = rounded
			var htPtr *float64
			if heights[idx].Valid {
				hv := math.Round(float64(float32(heights[idx].Float64))*100) / 100
				htPtr = &hv
			}
			rawObs = append(rawObs, longVegObservation{
				PlotNumber:     plot,
				SiteUnit:       su,
				ID:             id,
				LayerIndex:     idx,
				Layer:          sl.LayerCode,
				TVGroup:        sl.TVGroup,
				StrataGroup:    sl.StrataGroup,
				Species:        code,
				ScientificName: meta.ScientificName,
				Lifeform:       meta.Lifeform,
				Cover:          cov,
				Height:         htPtr,
				Collected:      coll,
			})
		}
		if !emittedAny {
			// Preserve presence-only / voucher species rows whose sublayer covers are all NULL.
			rawObs = append(rawObs, longVegObservation{
				PlotNumber:     plot,
				SiteUnit:       su,
				ID:             id,
				LayerIndex:     9, // Herb/presence default slot
				Layer:          "C",
				TVGroup:        "Herb",
				StrataGroup:    "C",
				Species:        code,
				ScientificName: meta.ScientificName,
				Lifeform:       meta.Lifeform,
				Cover:          0,
				Height:         nil,
				Collected:      coll,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// If lumping folded multiple species into the same (PlotNumber, LayerIndex, Species), combine covers capped at 99% and max(Height)
	if len(lumpMap) > 0 {
		type foldKey struct {
			plot  string
			layer int
			spp   string
		}
		folded := make(map[foldKey]*longVegObservation, len(rawObs))
		order := make([]foldKey, 0, len(rawObs))
		for i, obs := range rawObs {
			if i&1023 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			fk := foldKey{plot: obs.PlotNumber, layer: obs.LayerIndex, spp: obs.Species}
			if existing, ok := folded[fk]; ok {
				existing.Cover += obs.Cover
				if existing.Cover > 99.0 {
					existing.Cover = 99.0
				}
				existing.Cover = math.Round(existing.Cover*10000) / 10000
				if obs.Height != nil && (existing.Height == nil || *obs.Height > *existing.Height) {
					v := *obs.Height
					existing.Height = &v
				}
				if existing.Collected == "" && obs.Collected != "" {
					existing.Collected = obs.Collected
				}
			} else {
				cp := obs
				folded[fk] = &cp
				order = append(order, fk)
			}
		}
		rawObs = make([]longVegObservation, 0, len(order))
		for _, fk := range order {
			rawObs = append(rawObs, *folded[fk])
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(rawObs, func(a, b longVegObservation) int {
		if c := strings.Compare(a.PlotNumber, b.PlotNumber); c != 0 {
			return c
		}
		if a.LayerIndex != b.LayerIndex {
			return a.LayerIndex - b.LayerIndex
		}
		return strings.Compare(a.Species, b.Species)
	})
	return rawObs, ctx.Err()
}

func ExportLongTidyCSV(s *vprocore.ContextService, ctx context.Context, contextID string, request LongTidyCSVRequest) (CSVExportOutcome, error) {
	if err := ctx.Err(); err != nil {
		return CSVExportOutcome{}, err
	}
	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (CSVExportOutcome, error) {
		owner := plots.Projects.Sqlite
		lumpMap, err := loadOptionalLumpMap(ctx, owner.Selection.ProjectPath, request.LumpTable, request.LumpDBPath)
		if err != nil {
			return CSVExportOutcome{}, err
		}

		var (
			plotOrder []string
			suByPlot  map[string]string
			obs       []longVegObservation
		)
		if err := withScopedReadSnapshot(ctx, owner, func(tx *sql.Tx) error {
			var rErr error
			plotOrder, suByPlot, rErr = loadScopedPlotSiteUnits(ctx, tx, owner)
			if rErr != nil {
				return rErr
			}
			sppMeta, rErr := loadSpeciesLookupMeta(ctx, tx)
			if rErr != nil {
				return rErr
			}
			obs, rErr = extractLongVegObservations(ctx, tx, owner, suByPlot, sppMeta, lumpMap)
			return rErr
		}); err != nil {
			return CSVExportOutcome{}, err
		}

		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		header := []string{"PlotNumber", "SiteUnit", "Layer", "Species", "ScientificName", "Lifeform", "Cover", "Height", "Collected"}
		if err := w.Write(header); err != nil {
			return CSVExportOutcome{}, err
		}
		sppSet := map[string]struct{}{}
		for i, o := range obs {
			if i&1023 == 0 {
				if err := ctx.Err(); err != nil {
					return CSVExportOutcome{}, err
				}
			}
			sppSet[o.Species] = struct{}{}
			row := []string{
				o.PlotNumber,
				o.SiteUnit,
				o.Layer,
				o.Species,
				o.ScientificName,
				optInt(o.Lifeform),
				strconv.FormatFloat(o.Cover, 'f', -1, 64),
				optFloat(o.Height),
				o.Collected,
			}
			if err := w.Write(row); err != nil {
				return CSVExportOutcome{}, err
			}
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return CSVExportOutcome{}, err
		}

		data := buf.Bytes()
		writtenPath, shaHex, err := writeAtomicExportFileContext(ctx, request.DestinationPath, data)
		if err != nil {
			return CSVExportOutcome{}, err
		}
		return CSVExportOutcome{
			Mode:         "long_tidy",
			RowCount:     len(obs),
			PlotCount:    len(plotOrder),
			SpeciesCount: len(sppSet),
			ColumnCount:  len(header),
			Path:         writtenPath,
			SHA256:       shaHex,
			PreviewCSV:   truncateCSVPreview(data, 25),
		}, nil
	})
}

func ExportWideMatrixCSV(s *vprocore.ContextService, ctx context.Context, contextID string, request WideMatrixCSVRequest) (CSVExportOutcome, error) {
	mode := strings.ToLower(strings.TrimSpace(request.LayerMode))
	if mode == "" {
		mode = "rollup_all"
	}
	if mode != "rollup_all" && mode != "strata_4" && mode != "species_layer" {
		return CSVExportOutcome{}, fmt.Errorf("unsupported Wide Matrix CSV layerMode %q (expected rollup_all, strata_4, or species_layer)", request.LayerMode)
	}
	if err := ctx.Err(); err != nil {
		return CSVExportOutcome{}, err
	}

	return vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (CSVExportOutcome, error) {
		owner := plots.Projects.Sqlite
		lumpMap, err := loadOptionalLumpMap(ctx, owner.Selection.ProjectPath, request.LumpTable, request.LumpDBPath)
		if err != nil {
			return CSVExportOutcome{}, err
		}

		var (
			plotOrder []string
			suByPlot  map[string]string
			obs       []longVegObservation
		)
		if err := withScopedReadSnapshot(ctx, owner, func(tx *sql.Tx) error {
			var rErr error
			plotOrder, suByPlot, rErr = loadScopedPlotSiteUnits(ctx, tx, owner)
			if rErr != nil {
				return rErr
			}
			sppMeta, rErr := loadSpeciesLookupMeta(ctx, tx)
			if rErr != nil {
				return rErr
			}
			obs, rErr = extractLongVegObservations(ctx, tx, owner, suByPlot, sppMeta, lumpMap)
			return rErr
		}); err != nil {
			return CSVExportOutcome{}, err
		}

		// Notice TotalA / TotalB overlap with A1..A3 / B1..B2c if both populated on a row:
		// To avoid double-counting TotalA alongside Cover1..3 in rollup_all / strata_4, check per (plot, species, strataGroup)
		type plotSppStrata struct {
			plot   string
			spp    string
			strata string
		}
		hasSublayerCover := map[plotSppStrata]bool{}
		for i, o := range obs {
			if i&1023 == 0 {
				if err := ctx.Err(); err != nil {
					return CSVExportOutcome{}, err
				}
			}
			if o.Layer != "A" && o.Layer != "B" {
				hasSublayerCover[plotSppStrata{o.PlotNumber, o.Species, o.StrataGroup}] = true
			}
		}

		colSet := map[string]struct{}{}
		sppSet := map[string]struct{}{}
		type matKey struct {
			plot string
			col  string
		}
		values := map[matKey]float64{}

		for i, o := range obs {
			if i&1023 == 0 {
				if err := ctx.Err(); err != nil {
					return CSVExportOutcome{}, err
				}
			}
			sppSet[o.Species] = struct{}{}
			if (mode == "rollup_all" || mode == "strata_4") && (o.Layer == "A" || o.Layer == "B") {
				if hasSublayerCover[plotSppStrata{o.PlotNumber, o.Species, o.StrataGroup}] {
					continue
				}
			}
			var colName string
			switch mode {
			case "rollup_all":
				colName = o.Species
			case "strata_4":
				colName = o.Species + "_" + o.StrataGroup
			case "species_layer":
				colName = o.Species + "_" + o.Layer
			}
			colSet[colName] = struct{}{}
			mk := matKey{plot: o.PlotNumber, col: colName}
			next := values[mk] + o.Cover
			if next > 99.0 {
				next = 99.0
			}
			values[mk] = math.Round(next*10000) / 10000
		}

		matrixCols := make([]string, 0, len(colSet))
		for c := range colSet {
			matrixCols = append(matrixCols, c)
		}
		slices.Sort(matrixCols)

		header := []string{"PlotNumber"}
		if request.IncludeSiteUnit {
			header = append(header, "SiteUnit")
		}
		header = append(header, matrixCols...)

		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		if err := w.Write(header); err != nil {
			return CSVExportOutcome{}, err
		}
		absentCell := ""
		if request.ZeroFill {
			absentCell = "0"
		}
		for pIdx, plot := range plotOrder {
			if pIdx&31 == 0 {
				if err := ctx.Err(); err != nil {
					return CSVExportOutcome{}, err
				}
			}
			row := make([]string, 0, len(header))
			row = append(row, plot)
			if request.IncludeSiteUnit {
				row = append(row, suByPlot[plot])
			}
			for _, col := range matrixCols {
				if v, ok := values[matKey{plot: plot, col: col}]; ok && v > 0 {
					row = append(row, strconv.FormatFloat(v, 'f', -1, 64))
				} else {
					row = append(row, absentCell)
				}
			}
			if err := w.Write(row); err != nil {
				return CSVExportOutcome{}, err
			}
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return CSVExportOutcome{}, err
		}

		data := buf.Bytes()
		writtenPath, shaHex, err := writeAtomicExportFileContext(ctx, request.DestinationPath, data)
		if err != nil {
			return CSVExportOutcome{}, err
		}
		return CSVExportOutcome{
			Mode:         "wide_matrix_" + mode,
			RowCount:     len(plotOrder),
			PlotCount:    len(plotOrder),
			SpeciesCount: len(sppSet),
			ColumnCount:  len(header),
			Path:         writtenPath,
			SHA256:       shaHex,
			PreviewCSV:   truncateCSVPreview(data, 20),
		}, nil
	})
}
