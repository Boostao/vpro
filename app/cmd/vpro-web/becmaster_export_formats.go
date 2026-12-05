package main

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/spatial"
	"github.com/boostao/vpro/app/internal/vprocore"
)

func formatSQLiteCSVCell(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case []byte:
		return string(x)
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', 15, 64)
	case bool:
		if x {
			return "-1"
		}
		return "0"
	case time.Time:
		return x.UTC().Format(time.RFC3339)
	default:
		return fmt.Sprint(x)
	}
}

func exportFilteredCSVZip(
	ctx context.Context,
	lease *vprocore.ReadOnlyLease,
	snapshotID string,
	plotNumbers []string,
	destPath string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	owner := lease.Context.Projects.Sqlite
	unlock, err := owner.AcquireMutex(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	tx, err := owner.BeginReadSnapshot(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	selectedSet := make(map[string]bool, len(plotNumbers))
	for _, p := range plotNumbers {
		selectedSet[p] = true
	}

	outFile, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("create CSV zip %q: %w", destPath, err)
	}
	zw := zip.NewWriter(outFile)
	failed := true
	defer func() {
		if failed {
			_ = zw.Close()
			_ = outFile.Close()
			_ = os.Remove(destPath)
		}
	}()

	project := lease.Dataset.Project
	projectIDSet := make(map[string]bool)

	type csvTableSpec struct {
		suffix   string
		keyCol   string
		orderBy  string
		mode     string // "plot" | "metadata"
		optional bool
	}
	tables := []csvTableSpec{
		{suffix: "Env", keyCol: "PlotNumber", orderBy: `"PlotNumber" COLLATE NOCASE ASC`, mode: "plot"},
		{suffix: "Admin", keyCol: "Plot", orderBy: `"Plot" COLLATE NOCASE ASC`, mode: "plot"},
		{suffix: "Veg", keyCol: "PlotNumber", orderBy: `"PlotNumber" COLLATE NOCASE ASC, "Species" COLLATE NOCASE ASC, "ID" ASC`, mode: "plot"},
		{suffix: "Humus", keyCol: "PlotNumber", orderBy: `"PlotNumber" COLLATE NOCASE ASC, ` + vprocore.HumusOrderBySQL(`"Horizon"`, `"UpperDepth"`) + `, "ID" ASC`, mode: "plot"},
		{suffix: "Mineral", keyCol: "PlotNumber", orderBy: `"PlotNumber" COLLATE NOCASE ASC, "UpperDepth" ASC, "ID" ASC`, mode: "plot"},
		{suffix: "Other", keyCol: "PlotNumber", orderBy: `"PlotNumber" COLLATE NOCASE ASC, "ID" ASC`, mode: "plot"},
		{suffix: "Metadata", keyCol: "ProjectID", orderBy: `"ProjectID" COLLATE NOCASE ASC`, mode: "metadata"},
	}

	for _, spec := range tables {
		if err := ctx.Err(); err != nil {
			return err
		}
		tblName := project + "_" + spec.suffix
		qTbl := `"project".` + vprocore.QuoteHeaderIdentifier(tblName)

		rows, err := tx.QueryContext(ctx, `SELECT * FROM `+qTbl+` ORDER BY `+spec.orderBy)
		if err != nil {
			if spec.optional {
				continue
			}
			return fmt.Errorf("query %s for CSV export: %w", tblName, err)
		}
		cols, err := rows.Columns()
		if err != nil {
			_ = rows.Close()
			return err
		}

		keyIdx := -1
		projIDIdx := -1
		for i, c := range cols {
			if strings.EqualFold(c, spec.keyCol) {
				keyIdx = i
			}
			if spec.suffix == "Env" && strings.EqualFold(c, "ProjectID") {
				projIDIdx = i
			}
		}

		entryWriter, err := zw.Create(tblName + ".csv")
		if err != nil {
			_ = rows.Close()
			return err
		}
		cw := csv.NewWriter(entryWriter)
		if err := cw.Write(cols); err != nil {
			_ = rows.Close()
			return err
		}

		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		rec := make([]string, len(cols))
		rowIdx := 0
		for rows.Next() {
			if rowIdx&511 == 0 {
				if err := ctx.Err(); err != nil {
					_ = rows.Close()
					return err
				}
			}
			rowIdx++
			if err := rows.Scan(ptrs...); err != nil {
				_ = rows.Close()
				return err
			}
			if keyIdx >= 0 {
				keyStr := formatSQLiteCSVCell(vals[keyIdx])
				if spec.mode == "plot" {
					if !selectedSet[keyStr] {
						continue
					}
				} else if spec.mode == "metadata" {
					if !projectIDSet[strings.ToUpper(strings.TrimSpace(keyStr))] {
						continue
					}
				}
			}
			if projIDIdx >= 0 {
				if pid := strings.ToUpper(strings.TrimSpace(formatSQLiteCSVCell(vals[projIDIdx]))); pid != "" {
					projectIDSet[pid] = true
				}
			}
			for i := range cols {
				rec[i] = formatSQLiteCSVCell(vals[i])
			}
			if err := cw.Write(rec); err != nil {
				_ = rows.Close()
				return err
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		_ = rows.Close()
		cw.Flush()
		if err := cw.Error(); err != nil {
			return err
		}
	}

	// Include README.txt with licence & citation matching BEC_plots_Shiny.
	readmeWriter, err := zw.Create("README.txt")
	if err != nil {
		return err
	}
	readme := fmt.Sprintf(
		"VPro BECMaster Filtered Plot Export\n"+
			"Project: %s\n"+
			"Snapshot: %s\n"+
			"Plots: %d\n"+
			"Exported UTC: %s\n\n"+
			"Licence: %s\n"+
			"Licence URL: %s\n\n"+
			"Citation:\n%s\n",
		project, snapshotID, len(plotNumbers), time.Now().UTC().Format(time.RFC3339),
		defaultLicenceName, defaultLicenceURL, defaultBECMasterCitation,
	)
	if _, err := io.WriteString(readmeWriter, readme); err != nil {
		return err
	}

	if err := zw.Close(); err != nil {
		return err
	}
	if err := outFile.Close(); err != nil {
		return err
	}
	failed = false
	return nil
}

func xmlEscapeString(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func exportFilteredKML(
	ctx context.Context,
	lease *vprocore.ReadOnlyLease,
	plotNumbers []string,
	destPath string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	owner := lease.Context.Projects.Sqlite
	unlock, err := owner.AcquireMutex(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	tx, err := owner.BeginReadSnapshot(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	selectedSet := make(map[string]bool, len(plotNumbers))
	for _, p := range plotNumbers {
		selectedSet[p] = true
	}

	project := lease.Dataset.Project
	qEnv := `"project".` + vprocore.QuoteHeaderIdentifier(project+"_Env")
	rows, err := tx.QueryContext(ctx, `SELECT
		CAST("PlotNumber" AS TEXT),
		COALESCE(CAST("Zone" AS TEXT), ''),
		COALESCE(CAST("SubZone" AS TEXT), ''),
		COALESCE(CAST("SiteSeries" AS TEXT), ''),
		COALESCE(CAST("ProjectID" AS TEXT), ''),
		COALESCE(CAST("FSRegionDistrict" AS TEXT), ''),
		COALESCE(CAST("Date" AS TEXT), ''),
		"Elevation",
		"Latitude",
		"Longitude",
		CAST("UTMZone" AS TEXT),
		"UTMEasting",
		"UTMNorthing"
	FROM `+qEnv+`
	WHERE typeof("PlotNumber")='text'
	ORDER BY "PlotNumber" COLLATE NOCASE ASC`)
	if err != nil {
		return fmt.Errorf("query %s_Env for KML export: %w", project, err)
	}
	defer rows.Close()

	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<kml xmlns="http://www.opengis.net/kml/2.2">` + "\n")
	buf.WriteString("<Document>\n")
	fmt.Fprintf(&buf, "  <name>%s BECMaster Subset</name>\n", xmlEscapeString(project))
	fmt.Fprintf(&buf, "  <description>%s</description>\n", xmlEscapeString(defaultBECMasterCitation))

	located := 0
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		var plotNum, zone, subZone, siteSeries, projectID, regionDist, dateStr string
		var elev sql.NullInt64
		var lat, lon, east, north sql.NullFloat64
		var utmZ sql.NullString
		if err := rows.Scan(&plotNum, &zone, &subZone, &siteSeries, &projectID, &regionDist, &dateStr, &elev, &lat, &lon, &utmZ, &east, &north); err != nil {
			return err
		}
		if !selectedSet[plotNum] {
			continue
		}
		var input spatial.PlotGeodesyInput
		if lat.Valid && !math.IsNaN(lat.Float64) && !math.IsInf(lat.Float64, 0) {
			v := lat.Float64
			input.Latitude = &v
		}
		if lon.Valid && !math.IsNaN(lon.Float64) && !math.IsInf(lon.Float64, 0) {
			v := lon.Float64
			input.Longitude = &v
		}
		if utmZ.Valid && strings.TrimSpace(utmZ.String) != "" {
			v := strings.TrimSpace(utmZ.String)
			input.UTMZone = &v
		}
		if east.Valid && !math.IsNaN(east.Float64) && !math.IsInf(east.Float64, 0) {
			v := east.Float64
			input.UTMEasting = &v
		}
		if north.Valid && !math.IsNaN(north.Float64) && !math.IsInf(north.Float64, 0) {
			v := north.Float64
			input.UTMNorthing = &v
		}

		geod := spatial.EvaluatePlotGeodesy(input)
		var pLat, pLon float64
		hasCoord := false
		if geod.NormalizedLat != nil && geod.NormalizedLon != nil {
			pLat, pLon = *geod.NormalizedLat, *geod.NormalizedLon
			hasCoord = true
		} else if geod.UTMDerivedLat != nil && geod.UTMDerivedLon != nil {
			pLat, pLon = *geod.UTMDerivedLat, *geod.UTMDerivedLon
			hasCoord = true
		}
		if !hasCoord || pLat < -90 || pLat > 90 || pLon < -180 || pLon > 180 {
			continue
		}
		located++

		bgc := strings.TrimSpace(zone) + strings.TrimSpace(subZone)
		if ss := strings.TrimSpace(siteSeries); ss != "" {
			bgc += "/" + ss
		}
		descParts := []string{}
		if bgc != "" {
			descParts = append(descParts, "BGC: "+bgc)
		}
		if strings.TrimSpace(projectID) != "" {
			descParts = append(descParts, "Project: "+strings.TrimSpace(projectID))
		}
		if strings.TrimSpace(regionDist) != "" {
			descParts = append(descParts, "Region/District: "+strings.TrimSpace(regionDist))
		}
		if elev.Valid {
			descParts = append(descParts, fmt.Sprintf("Elevation: %d m", elev.Int64))
		}
		if strings.TrimSpace(dateStr) != "" {
			descParts = append(descParts, "Date: "+strings.TrimSpace(dateStr))
		}

		buf.WriteString("  <Placemark>\n")
		fmt.Fprintf(&buf, "    <name>%s</name>\n", xmlEscapeString(plotNum))
		if len(descParts) > 0 {
			fmt.Fprintf(&buf, "    <description>%s</description>\n", xmlEscapeString(strings.Join(descParts, " | ")))
		}
		fmt.Fprintf(&buf, "    <Point><coordinates>%.6f,%.6f,0</coordinates></Point>\n", pLon, pLat)
		buf.WriteString("  </Placemark>\n")
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if located == 0 {
		return errBadRequest("none of the selected plots have valid coordinates for KML export")
	}

	buf.WriteString("</Document>\n</kml>\n")
	if err := os.WriteFile(destPath, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("write filtered KML file: %w", err)
	}
	return nil
}
