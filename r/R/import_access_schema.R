# Legacy Access (VP05-VP08) Schema Maps, Inspection & SQLite Bootstrap -------

.vp07_env_map <- c(
  PlotNumber = "PlotNumber",
  FieldNumber = "FieldNumber",
  ProjectID = "ProjectID",
  FSRegionDistrict = "FSRegionDistrict",
  Date = "Date",
  SiteSurveyor = "SiteSurveyor",
  PlotRepresenting = "PlotRepresenting",
  Location = "Location",
  Ecosection = "Ecosection",
  NtsMapSheet = "NtsMapSheet",
  Longitude = "Longitude",
  Latitude = "Latitude",
  UTMZone = "UTMZone",
  UTMEasting = "UTMEasting",
  UTMNorthing = "UTMNorthing",
  LocationAccuracy = "LocationAccuracy",
  AirPhotoNum = "AirPhotoNum",
  XCoord = "XCoord",
  YCoord = "YCoord",
  Zone = "Zone",
  SubZone = "SubZone",
  SiteSeries = "SiteSeries",
  SiteModifier1 = "SiteModifier1",
  SiteModifier2 = "SiteModifier2",
  TransDistrib = "TransDistrib",
  RealmClass = "RealmClass",
  MapUnit = "MapUnit",
  SnowCoverregime = "SnowCoverregime",
  MoistureRegime = "MoistureRegime",
  NutrientRegime = "NutrientRegime",
  SuccessionalStatus = "SuccessionalStatus",
  StructuralStage = "StructuralStage",
  StructuralStageMod = "StructuralStageMod",
  StandAge = "StandAge",
  Elevation = "Elevation",
  SlopeGradient = "SlopeGradient",
  Aspect = "Aspect",
  MesoSlopePosition = "MesoSlopePosition",
  SurfaceShape = "SurfaceShape",
  SurfaceTopographyType = "SurfaceTopographyType",
  SurfaceTopographySize = "SurfaceTopographySize",
  WaterSource = "WaterSource",
  Photo = "Photo",
  Exposure1 = "Exposure1",
  Exposure2 = "Exposure2",
  SiteDisturbance1 = "SiteDisturbance1",
  SiteDisturbance2 = "SiteDisturbance2",
  SiteDisturbance3 = "SiteDisturbance3",
  SubstrateDecWood = "SubstrateDecWood",
  SubstrateBedRock = "SubstrateBedRock",
  SubstrateRocks = "SubstrateRocks",
  SubstrateMineralSoil = "SubstrateMineralSoil",
  SubstrateOrganicMatter = "SubstrateOrganicMatter",
  SubstrateWater = "SubstrateWater",
  SiteNotes = "SiteNotes",
  SoilSurveyor = "SoilSurveyor",
  BedrockGeology1 = "BedrockGeology1",
  BedrockGeology2 = "BedrockGeology2",
  BedrockGeology3 = "BedrockGeology3",
  CoarseFragLith1 = "CoarseFragLith1",
  CoarseFragLith2 = "CoarseFragLith2",
  CoarseFragLith3 = "CoarseFragLith3",
  TerrainTextureSurf = "TerrainTextureSurf",
  SurficialMaterialSurf = "SurficialMaterialSurf",
  SurfaceExpSurf = "SurfaceExpSurf",
  GeoMorProSurf = "GeoMorProSurf",
  TerrainTextureSubSurf = "TerrainTextureSubSurf",
  SurficialMaterialSubSurf = "SurficialMaterialSubSurf",
  SurfaceExpSubSurf = "SurfaceExpSubSurf",
  GeoMorProSubSurf = "GeoMorProSubSurf",
  FloodingRegimeFreq = "FloodingRegimeFreq",
  MoistureRegimeSub = "MoistureRegimeSub",
  FloodingRegimeDur = "FloodingRegimeDur",
  SoilDrainage = "SoilDrainage",
  SeepageDepth = "SeepageDepth",
  RootRestrictingType = "RootRestrictingType",
  RootRestrictingDepth = "RootRestrictingDepth",
  RootZoneParticleSize = "RootZoneParticleSize",
  RootingDepth = "RootingDepth",
  SoilClassSubGroup = "SoilClassSubGroup",
  SoilClassGroup = "SoilClassGroup",
  HumusForm = "HumusForm",
  HumusFormPhase = "HumusFormPhase",
  pHMethodCodeMineral = "pHMethodCodeMineral",
  pHMethodCodeOrganic = "pHMethodCodeOrganic",
  SoilNotes = "SoilNotes",
  VegSurveyor = "VegSurveyor",
  StrataCoverTree = "StrataCoverTree",
  StrataCoverShrub = "StrataCoverShrub",
  StrataCoverHerb = "StrataCoverHerb",
  StrataCoverMoss = "StrataCoverMoss",
  VegNotes = "VegNotes",
  HydroGeoSystem = "HydroGeoSystem",
  HydroGeoSubSystem = "HydroGeoSubSystem",
  SpeciesListComplete = "SpeciesListComplete",
  Temporary = "Temporary",
  Flag = "Flag",
  SV_PolygonNumber = "PolygonNumber",
  SV_FloodPlain = "FloodPlain",
  SV_StandAgeEstMeas = "StandAgeEstMeas",
  SV_StandHeight = "StandHeight",
  SV_StandHeightEstMeas = "StandHeightEstMeas",
  SV_CanopyComposition = "CanopyComposition",
  SV_SoilDepth = "SoilDepth",
  SV_RootZoneTexture = "RootZoneTexture",
  SV_PercentCoarseFrags = "PercentCoarseFrags",
  SV_GleyingMottlingCM = "GleyingMottlingCM",
  SV_WaterTableCM = "WaterTableCM",
  SV_FullCruiseCard = "FullCruiseCard",
  SV_AhorizonType = "AhorizonType",
  SV_AhorizonDepth = "AhorizonDepth",
  ActiveLayerDepth = "ActiveLayerDepth"
)

.vp07_admin_map <- c(
  Plot = "PlotNumber",
  StartDate = "StartDate",
  PlotType = "PlotType",
  PlotSize = "PlotSize",
  ProvinceStateTerritory = "ProvinceStateTerritory",
  SitePlotQuality = "SitePlotQuality",
  VegPlotQuality = "VegPlotQuality",
  SoilPlotQuality = "SoilPlotQuality",
  UpdatedFromCards = "UpdatedFromCards",
  EnteredBy = "EnteredBy",
  UserSiteUnit = "UserSiteUnit",
  BECSiteUnit = "BECSiteUnit",
  SiteUnitShortName = "SiteUnitShortName",
  SiteUnitLongName = "SiteUnitLongName",
  OfficeNotes = "OfficeNotes",
  HumusThickness = "HumusThickness",
  GIS_BGC = "GIS_BGC",
  GIS_BGC_VER = "GIS_BGC_ver",
  StrataCoverTotal = "StrataCoverTotal"
)

.vp06_admin_map <- c(
  Plot = "PlotNumber",
  SitePlotQuality = "SitePlotQuality",
  VegPlotQuality = "VegPlotQuality",
  SoilPlotQuality = "SoilPlotQuality",
  UpdatedFromCards = "UpdatedFromCards",
  EnteredBy = "EnteredBy",
  UserSiteUnit = "UserSiteUnit",
  BECSiteUnit = "BECSiteUnit",
  SiteUnitShortName = "SiteUnitShortName",
  SiteUnitLongName = "SiteUnitLongName",
  OfficeNotes = "OfficeNotes",
  HumusThickness = "HumusThickness"
)

.vp05_env_renames <- c(
  FieldNumber = "SiteNumber",
  ProjectID = "ProjectName",
  FSRegionDistrict = "Region",
  SurfaceShape = "SurfaceTopography",
  BedrockGeology1 = "BedrockGeology",
  CoarseFragLith1 = "CoarseFragLith",
  Photo = "PhotoRollNum"
)

.vp05_admin_map <- c(
  Plot = "PlotNumber",
  SitePlotQuality = "PlotQuality",
  UserSiteUnit = "AssignedSiteUnit",
  SiteUnitShortName = "SiteUnitShortName",
  SiteUnitLongName = "SiteUnitLongName",
  HumusThickness = "HumusThickness"
)

vpro_access_table_desc <- function(path, table) {
  props <- tryCatch(mdbr::mdb_prop(path, name = table), error = function(e) NULL)
  if (is.null(props)) {
    return(NA_character_)
  }
  tp <- props[[table]][["(none)"]]
  desc <- if (!is.null(tp) && "Description" %in% names(tp)) tp[["Description"]] else NULL
  if (is.null(desc) || length(desc) == 0L || is.na(desc[[1L]])) NA_character_ else trimws(as.character(desc[[1L]]))
}

#' Inspect local tables and projects inside a Microsoft Access `.accdb` or `.mdb`
#'
#' @param path Path to an existing `.accdb` or `.mdb` archive.
#' @return A list with `source_path`, `projects` tibble (`project`, `version`,
#'   `compatible`, `n_plots`), `tables` tibble, and `links` character vector.
#' @export
vpro_access_inspect <- function(path) {
  rlang::check_installed("mdbr", reason = "to inspect Microsoft Access (.accdb/.mdb) archives.")
  if (!is.character(path) || length(path) != 1L || is.na(path) || !file.exists(path) || dir.exists(path)) {
    cli::cli_abort(
      "`path` must be an existing `.accdb` or `.mdb` file.",
      class = c("vpro_error_import", "vpro_error")
    )
  }
  path <- normalizePath(path, winslash = "/", mustWork = TRUE)
  tables <- mdbr::mdb_tables(path, type = "table")
  links <- mdbr::mdb_tables(path, type = "linkedtable")
  rows <- vapply(tables, function(tbl) as.integer(mdbr::mdb_count(path, tbl)), integer(1))
  descs <- vapply(tables, function(tbl) vpro_access_table_desc(path, tbl), character(1))
  tbl_df <- tibble::tibble(
    table_name = tables,
    rows = rows,
    description = descs
  )

  env_idx <- grep("_Env$", tables, ignore.case = TRUE)
  env_idx <- env_idx[!grepl("^(Filtered|USys)", tables[env_idx], ignore.case = TRUE)]
  proj_rows <- lapply(env_idx, function(i) {
    env_tbl <- tables[[i]]
    prj <- sub("_Env$", "", env_tbl, ignore.case = TRUE)
    ver <- descs[[i]]
    if (is.na(ver) || !nzchar(ver)) {
      ver <- "VP08"
    }
    tibble::tibble(
      project = prj,
      version = ver,
      compatible = ver %in% c("VP05", "VP06", "VP07", "VP08"),
      n_plots = rows[[i]]
    )
  })
  projects_df <- if (length(proj_rows)) {
    do.call(rbind, proj_rows)
  } else {
    tibble::tibble(
      project = character(),
      version = character(),
      compatible = logical(),
      n_plots = integer()
    )
  }

  list(
    source_path = path,
    projects = projects_df,
    tables = tbl_df,
    links = links
  )
}

vpro_clone_sample_schema <- function(target_con, target_project) {
  sample_con <- vpro_sqlite_ro(vpro_bundled_db("Sample.db"))
  on.exit(DBI::dbDisconnect(sample_con), add = TRUE)

  ddl_rows <- DBI::dbGetQuery(
    sample_con,
    "SELECT type, name, tbl_name, sql FROM sqlite_master WHERE sql IS NOT NULL AND tbl_name LIKE 'Sample_%'"
  )
  deferred_idx <- character()
  dst_prefix <- paste0(target_project, "_")
  for (suffix in .vpro_core_project_suffixes) {
    src_tbl <- paste0("Sample_", suffix)
    t_sql <- ddl_rows$sql[ddl_rows$type == "table" & ddl_rows$name == src_tbl]
    if (length(t_sql) == 1L) {
      rewritten <- gsub("Sample_", dst_prefix, t_sql[[1L]], fixed = TRUE)
      DBI::dbExecute(target_con, rewritten)
    }
    i_rows <- ddl_rows[ddl_rows$type == "index" & ddl_rows$tbl_name == src_tbl, , drop = FALSE]
    for (j in seq_len(nrow(i_rows))) {
      deferred_idx <- c(
        deferred_idx,
        gsub("Sample_", dst_prefix, i_rows$sql[[j]], fixed = TRUE)
      )
    }
  }
  deferred_idx
}

vpro_resolve_audit_child_suffixes <- function(raw_table, src_prj, dst_prj) {
  t <- tolower(trimws(as.character(raw_table)))
  if (length(t) == 0L || is.na(t) || !nzchar(t)) {
    return(c("Veg", "Humus", "Mineral", "Other", "Metadata"))
  }
  for (pfx in c(paste0(tolower(src_prj), "_"), paste0(tolower(dst_prj), "_"), "_")) {
    if (startsWith(t, pfx)) {
      t <- substring(t, nchar(pfx) + 1L)
      break
    }
  }
  switch(
    t,
    veg = ,
    vegetation = "Veg",
    humus = ,
    soilhumus = ,
    organic = "Humus",
    mineral = ,
    soilmineral = "Mineral",
    other = ,
    vegother = "Other",
    metadata = ,
    projectmetadata = "Metadata",
    env = ,
    environment = ,
    admin = ,
    su = ,
    hierarchy = ,
    lump = ,
    profile = ,
    open = ,
    close = ,
    on = ,
    off = ,
    usysallspecs = ,
    usystableoflists = character(),
    c("Veg", "Humus", "Mineral", "Other", "Metadata")
  )
}

vpro_seed_imported_child_identities <- function(sq_con, src_prj, dst_prj) {
  DBI::dbExecute(
    sq_con,
    'CREATE TABLE IF NOT EXISTS "__VPRO_ChildIdentity" ("ChildTable" TEXT NOT NULL, "ID" INTEGER NOT NULL, PRIMARY KEY ("ChildTable", "ID"))'
  )
  for (sfx in c("Veg", "Humus", "Mineral", "Other", "Metadata", "Audit")) {
    full_tbl <- paste0(dst_prj, "_", sfx)
    q_full <- vpro_quote_ident(full_tbl)
    DBI::dbExecute(
      sq_con,
      paste0(
        'INSERT OR IGNORE INTO "__VPRO_ChildIdentity" ("ChildTable", "ID") ',
        'SELECT ?, "ID" FROM ',
        q_full,
        ' WHERE typeof("ID") = \'integer\' AND "ID" > 0'
      ),
      params = list(q_full)
    )
  }

  q_audit <- vpro_quote_ident(paste0(dst_prj, "_Audit"))
  audit_pairs <- DBI::dbGetQuery(
    sq_con,
    paste0(
      'SELECT DISTINCT COALESCE(CAST("Table" AS TEXT), \'\') AS tbl, "ID" AS id FROM ',
      q_audit,
      ' WHERE typeof("ID") = \'integer\' AND "ID" > 0'
    )
  )
  if (nrow(audit_pairs) > 0L) {
    child_col <- character()
    id_col <- integer()
    for (i in seq_len(nrow(audit_pairs))) {
      sfxs <- vpro_resolve_audit_child_suffixes(audit_pairs$tbl[[i]], src_prj, dst_prj)
      if (length(sfxs) > 0L) {
        id_num <- suppressWarnings(as.numeric(audit_pairs$id[[i]]))
        if (!is.na(id_num) && is.finite(id_num) && id_num > 0 && id_num <= .Machine$integer.max && id_num == trunc(id_num)) {
          child_col <- c(child_col, vapply(paste0(dst_prj, "_", sfxs), vpro_quote_ident, character(1)))
          id_col <- c(id_col, rep(as.integer(id_num), length(sfxs)))
        }
      }
    }
    if (length(child_col) > 0L) {
      DBI::dbExecute(
        sq_con,
        'INSERT OR IGNORE INTO "__VPRO_ChildIdentity" ("ChildTable", "ID") VALUES (?, ?)',
        params = list(child_col, id_col)
      )
    }
  }
  invisible(TRUE)
}

vpro_normalize_access_chunk <- function(df, target_fields, boolean_fields = character()) {
  out <- as.list(rep(list(NULL), length(target_fields)))
  names(out) <- target_fields
  src_low <- tolower(names(df))
  n <- nrow(df)

  for (col in target_fields) {
    idx <- match(tolower(col), src_low)
    if (is.na(idx)) {
      out[[col]] <- rep(NA, n)
      next
    }
    v <- df[[idx]]
    if (col %in% c("PlotNumber", "Plot")) {
      out[[col]] <- as.character(v)
    } else if (col %in% boolean_fields || is.logical(v)) {
      out[[col]] <- vpro_logical_to_access(v)
    } else if (inherits(v, "POSIXt")) {
      res <- rep(NA_character_, n)
      ok <- !is.na(v)
      res[ok] <- format(v[ok], "%Y-%m-%d %H:%M:%S", tz = "UTC")
      out[[col]] <- res
    } else if (inherits(v, "Date")) {
      out[[col]] <- as.character(v)
    } else {
      out[[col]] <- v
    }
  }
  as.data.frame(out, stringsAsFactors = FALSE, check.names = FALSE)
}
