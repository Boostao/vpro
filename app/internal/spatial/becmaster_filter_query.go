package spatial

import (
	"context"
	"database/sql"
	"math"
	"sort"
	"strings"

	"github.com/boostao/vpro/app/internal/vprocore"
)

type becMasterPublicationIndex struct {
	available     bool
	options       []BECMasterPublicationOption
	pubToProjects map[string]map[string]bool // upper(pubID) -> upper(projectID)
	pubToPlots    map[string]map[string]bool // upper(pubID) -> exact plotNumber
	allPubProj    map[string]bool            // upper(projectID) linked to any publication
	allPubPlots   map[string]bool            // exact plotNumber linked to any publication
}

func discoverBECMasterPublications(ctx context.Context, tx *sql.Tx, project string) becMasterPublicationIndex {
	idx := becMasterPublicationIndex{
		options:       []BECMasterPublicationOption{},
		pubToProjects: map[string]map[string]bool{},
		pubToPlots:    map[string]map[string]bool{},
		allPubProj:    map[string]bool{},
		allPubPlots:   map[string]bool{},
	}

	rows, err := tx.QueryContext(ctx, `SELECT name FROM "project".sqlite_master WHERE type IN ('table', 'view')`)
	if err != nil {
		return idx
	}
	var tableNames []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil {
			tableNames = append(tableNames, name)
		}
	}
	rowsErr := rows.Err()
	_ = rows.Close()
	if rowsErr != nil {
		return idx
	}

	// Find candidate publication / publication-link tables (gracefully optional).
	var linkTables []string
	var pubCatalogTables []string
	for _, tbl := range tableNames {
		lower := strings.ToLower(tbl)
		if !strings.Contains(lower, "pub") {
			continue
		}
		if strings.Contains(lower, "link") || strings.Contains(lower, "plot") || strings.Contains(lower, "project") {
			linkTables = append(linkTables, tbl)
		} else {
			pubCatalogTables = append(pubCatalogTables, tbl)
		}
	}

	inspectCols := func(tbl string) map[string]string {
		colMap := map[string]string{}
		pRows, pErr := tx.QueryContext(ctx, `PRAGMA "project".table_info(`+vprocore.QuoteHeaderIdentifier(tbl)+`)`)
		if pErr != nil {
			return colMap
		}
		defer pRows.Close()
		for pRows.Next() {
			var cid, notNull, pk int
			var name, ctype string
			var dflt any
			if sErr := pRows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); sErr == nil {
				colMap[strings.ToLower(name)] = name
			}
		}
		if pRows.Err() != nil {
			return map[string]string{}
		}
		return colMap
	}

	pickCol := func(cols map[string]string, candidates ...string) string {
		for _, c := range candidates {
			if actual, ok := cols[strings.ToLower(c)]; ok {
				return actual
			}
		}
		return ""
	}

	pubTitles := map[string]string{} // upper(id) -> title
	pubIDCase := map[string]string{} // upper(id) -> original id

	readTable := func(tbl string) {
		cols := inspectCols(tbl)
		idCol := pickCol(cols, "PublicationID", "PubID", "Publication_ID", "Pub_ID", "ID", "Code", "Publication")
		titleCol := pickCol(cols, "Title", "PublicationTitle", "Citation", "Publication", "Name", "Description")
		plotCol := pickCol(cols, "PlotNumber", "Plot")
		projCol := pickCol(cols, "ProjectID", "Project")
		if idCol == "" {
			return
		}
		if plotCol == "" && projCol == "" && titleCol == "" {
			return
		}
		selectExprs := []string{`COALESCE(CAST(` + vprocore.QuoteHeaderIdentifier(idCol) + ` AS TEXT), '')`}
		if titleCol != "" {
			selectExprs = append(selectExprs, `COALESCE(CAST(`+vprocore.QuoteHeaderIdentifier(titleCol)+` AS TEXT), '')`)
		} else {
			selectExprs = append(selectExprs, `''`)
		}
		if plotCol != "" {
			selectExprs = append(selectExprs, `COALESCE(CAST(`+vprocore.QuoteHeaderIdentifier(plotCol)+` AS TEXT), '')`)
		} else {
			selectExprs = append(selectExprs, `''`)
		}
		if projCol != "" {
			selectExprs = append(selectExprs, `COALESCE(CAST(`+vprocore.QuoteHeaderIdentifier(projCol)+` AS TEXT), '')`)
		} else {
			selectExprs = append(selectExprs, `''`)
		}
		q := `SELECT ` + strings.Join(selectExprs, ", ") + ` FROM "project".` + vprocore.QuoteHeaderIdentifier(tbl)
		qRows, qErr := tx.QueryContext(ctx, q)
		if qErr != nil {
			return
		}
		defer qRows.Close()
		for qRows.Next() {
			var pubID, title, plotNum, projID string
			if sErr := qRows.Scan(&pubID, &title, &plotNum, &projID); sErr != nil {
				continue
			}
			pubID = strings.TrimSpace(pubID)
			title = strings.TrimSpace(title)
			projID = strings.TrimSpace(projID)
			if pubID == "" {
				continue
			}
			key := strings.ToUpper(pubID)
			if _, ok := pubIDCase[key]; !ok {
				pubIDCase[key] = pubID
			}
			if title != "" && pubTitles[key] == "" {
				pubTitles[key] = title
			}
			if plotNum != "" {
				idx.available = true
				if idx.pubToPlots[key] == nil {
					idx.pubToPlots[key] = map[string]bool{}
				}
				idx.pubToPlots[key][plotNum] = true
				idx.allPubPlots[plotNum] = true
			}
			if projID != "" {
				idx.available = true
				uProj := strings.ToUpper(projID)
				if idx.pubToProjects[key] == nil {
					idx.pubToProjects[key] = map[string]bool{}
				}
				idx.pubToProjects[key][uProj] = true
				idx.allPubProj[uProj] = true
			}
		}
		if qRows.Err() != nil {
			return
		}
	}

	for _, tbl := range pubCatalogTables {
		readTable(tbl)
	}
	for _, tbl := range linkTables {
		readTable(tbl)
	}
	// Also check explicit <Project>_Publications if named without "pub" prefix variations
	_ = project

	if len(pubIDCase) > 0 {
		keys := make([]string, 0, len(pubIDCase))
		for k := range pubIDCase {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			id := pubIDCase[k]
			title := pubTitles[k]
			if title == "" {
				title = id
			}
			idx.options = append(idx.options, BECMasterPublicationOption{ID: id, Title: title})
		}
	}
	return idx
}

func queryVListsOptions(ctx context.Context, tx *sql.Tx, listName string, maxLen int, excludeNA bool) []BECMasterCodedOption {
	query := `SELECT COALESCE(CAST("Item" AS TEXT), ''), COALESCE(CAST("ItemDescription" AS TEXT), '')
		FROM "VLists"."USysTableOfLists"
		WHERE "ListName" = ? AND "Item" IS NOT NULL AND TRIM(CAST("Item" AS TEXT)) <> ''
		ORDER BY "ItemOrder" ASC, "Item" COLLATE NOCASE ASC`
	rows, err := tx.QueryContext(ctx, query, listName)
	if err != nil {
		return nil
	}
	defer rows.Close()

	seen := make(map[string]bool)
	var out []BECMasterCodedOption
	for rows.Next() {
		var item, desc string
		if err := rows.Scan(&item, &desc); err != nil {
			continue
		}
		item = strings.TrimSpace(item)
		desc = strings.TrimSpace(desc)
		if item == "" {
			continue
		}
		if excludeNA && strings.EqualFold(item, "NA") {
			continue
		}
		if maxLen > 0 && len([]rune(item)) > maxLen {
			continue
		}
		key := strings.ToLower(item)
		if seen[key] {
			continue
		}
		seen[key] = true
		label := desc
		if label == "" || strings.EqualFold(label, "null") {
			label = item
		}
		out = append(out, BECMasterCodedOption{Code: item, Label: label})
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}

func queryScopedBECMasterPlotRows(ctx context.Context, tx *sql.Tx, owner *vprocore.SqliteContext) ([]rawBECMasterPlotRow, error) {
	return queryScopedBECMasterPlotRowsWithOptions(ctx, tx, owner, true)
}

func queryScopedBECMasterPlotRowsWithOptions(ctx context.Context, tx *sql.Tx, owner *vprocore.SqliteContext, needAdmin bool) ([]rawBECMasterPlotRow, error) {
	project := owner.Selection.Project
	qEnv := `"project".` + vprocore.QuoteHeaderIdentifier(project+"_Env")
	qAdmin := `"project".` + vprocore.QuoteHeaderIdentifier(project+"_Admin")

	type adminMeta struct {
		siteQuality string
		vegQuality  string
		soilQuality string
		becSiteUnit string
	}
	var adminByPlot map[string]adminMeta
	if needAdmin {
		adminByPlot = make(map[string]adminMeta)
		if aRows, aErr := tx.QueryContext(ctx, `SELECT
			CAST("Plot" AS TEXT),
			COALESCE(CAST("SitePlotQuality" AS TEXT), ''),
			COALESCE(CAST("VegPlotQuality" AS TEXT), ''),
			COALESCE(CAST("SoilPlotQuality" AS TEXT), ''),
			COALESCE(CAST("BECSiteUnit" AS TEXT), '')
		FROM `+qAdmin+` WHERE typeof("Plot")='text'`); aErr == nil {
			if err := func() error {
				defer aRows.Close()
				for aRows.Next() {
					var plot string
					var m adminMeta
					if sErr := aRows.Scan(&plot, &m.siteQuality, &m.vegQuality, &m.soilQuality, &m.becSiteUnit); sErr == nil {
						if _, exists := adminByPlot[plot]; !exists {
							adminByPlot[plot] = m
						}
					}
				}
				return aRows.Err()
			}(); err != nil {
				return nil, err
			}
		}
	}

	hasActiveSU := owner.Selection.SU != "" && owner.Selection.SU != "None"
	var suPlots map[string]bool
	if hasActiveSU {
		suPlots = make(map[string]bool)
		qSU := `"su".` + vprocore.QuoteHeaderIdentifier(owner.Selection.SU+"_SU")
		suRows, sErr := tx.QueryContext(ctx, `SELECT CAST("PlotNumber" AS TEXT) FROM `+qSU+` WHERE typeof("PlotNumber")='text'`)
		if sErr != nil {
			return nil, sErr
		}
		defer suRows.Close()
		for suRows.Next() {
			var p string
			if err := suRows.Scan(&p); err != nil {
				return nil, err
			}
			suPlots[p] = true
		}
		if err := suRows.Err(); err != nil {
			return nil, err
		}
	}

	query := `SELECT
		CAST(env."PlotNumber" AS TEXT),
		COALESCE(CAST(env."ProjectID" AS TEXT), ''),
		COALESCE(CAST(env."FSRegionDistrict" AS TEXT), ''),
		COALESCE(CAST(env."Date" AS TEXT), ''),
		COALESCE(CAST(env."Zone" AS TEXT), ''),
		COALESCE(CAST(env."SubZone" AS TEXT), ''),
		COALESCE(CAST(env."SiteSeries" AS TEXT), ''),
		COALESCE(CAST(env."SuccessionalStatus" AS TEXT), ''),
		COALESCE(CAST(env."StructuralStage" AS TEXT), ''),
		env."Latitude",
		env."Longitude",
		CAST(env."UTMZone" AS TEXT),
		env."UTMEasting",
		env."UTMNorthing",
		env."LocationAccuracy"
	FROM ` + qEnv + ` AS env
	WHERE typeof(env."PlotNumber")='text' AND TRIM(CAST(env."PlotNumber" AS TEXT)) <> ''
	ORDER BY env."PlotNumber" COLLATE NOCASE ASC, env.rowid ASC`

	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []rawBECMasterPlotRow
	seen := make(map[string]bool)
	rowIdx := 0
	for rows.Next() {
		if rowIdx&511 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		rowIdx++
		var r rawBECMasterPlotRow
		var lat, lon, east, north sql.NullFloat64
		var utmZ sql.NullString
		var acc sql.NullInt64
		if err := rows.Scan(
			&r.plotNumber,
			&r.projectID,
			&r.fsRegionDistrict,
			&r.dateStr,
			&r.zone,
			&r.subZone,
			&r.siteSeries,
			&r.successionalStatus,
			&r.structuralStage,
			&lat, &lon, &utmZ, &east, &north, &acc,
		); err != nil {
			return nil, err
		}
		if hasActiveSU && !suPlots[r.plotNumber] {
			continue
		}
		if seen[r.plotNumber] {
			continue
		}
		seen[r.plotNumber] = true

		if needAdmin {
			adm := adminByPlot[r.plotNumber]
			r.sitePlotQuality = adm.siteQuality
			r.vegPlotQuality = adm.vegQuality
			r.soilPlotQuality = adm.soilQuality
			r.becSiteUnit = adm.becSiteUnit
		}

		if lat.Valid && !math.IsNaN(lat.Float64) && !math.IsInf(lat.Float64, 0) {
			v := lat.Float64
			r.latitude = &v
		}
		if lon.Valid && !math.IsNaN(lon.Float64) && !math.IsInf(lon.Float64, 0) {
			v := lon.Float64
			r.longitude = &v
		}
		if utmZ.Valid && strings.TrimSpace(utmZ.String) != "" {
			v := strings.TrimSpace(utmZ.String)
			r.utmZone = &v
		}
		if east.Valid && !math.IsNaN(east.Float64) && !math.IsInf(east.Float64, 0) {
			v := east.Float64
			r.utmEasting = &v
		}
		if north.Valid && !math.IsNaN(north.Float64) && !math.IsInf(north.Float64, 0) {
			v := north.Float64
			r.utmNorthing = &v
		}
		if acc.Valid {
			v := int(acc.Int64)
			r.locationAccuracy = &v
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
