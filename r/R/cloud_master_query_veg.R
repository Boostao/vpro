# PostgreSQL & Cloud BECMaster Vegetation & Taxonomy Queries ----------------

vpro_pg_load_cloud_taxonomy <- function(pg, resolve_synonyms = TRUE) {
  sql <- paste(
    'SELECT UPPER(TRIM(CAST("Code" AS TEXT))) AS "Code",',
    '       UPPER(TRIM(CAST("OldCode" AS TEXT))) AS "OldCode",',
    '       CAST("ScientificName" AS TEXT) AS "ScientificName",',
    '       CAST("EnglishName" AS TEXT) AS "EnglishName",',
    '       CAST("Lifeform" AS INTEGER) AS "Lifeform",',
    '       CAST("Codetype" AS TEXT) AS "Codetype"',
    "FROM standards.usys_all_specs",
    'WHERE "Code" IS NOT NULL AND TRIM("Code") <> \'\''
  )
  cloud_specs <- tryCatch(
    vpro_pg_query(pg, sql, params = NULL, action = "query standards.usys_all_specs"),
    error = function(e) NULL
  )

  if (!is.null(cloud_specs) && nrow(cloud_specs) > 0L) {
    cloud_specs$Code <- toupper(trimws(as.character(cloud_specs$Code)))
    cloud_specs$OldCode <- toupper(trimws(as.character(cloud_specs$OldCode)))
    cloud_specs$ScientificName <- as.character(cloud_specs$ScientificName)
    cloud_specs$EnglishName <- as.character(cloud_specs$EnglishName)
    cloud_specs$Lifeform <- suppressWarnings(as.integer(as.character(cloud_specs$Lifeform)))
    cloud_specs$Codetype <- as.character(cloud_specs$Codetype)

    syn_map <- character()
    if (isTRUE(resolve_synonyms)) {
      is_s <- !is.na(cloud_specs$Codetype) & tolower(trimws(cloud_specs$Codetype)) == "s"
      syns <- cloud_specs[
        is_s &
          !is.na(cloud_specs$OldCode) &
          nzchar(cloud_specs$OldCode) &
          !is.na(cloud_specs$Code) &
          nzchar(cloud_specs$Code) &
          cloud_specs$OldCode != cloud_specs$Code,
        c("OldCode", "Code"),
        drop = FALSE
      ]
      syns <- syns[!duplicated(syns$OldCode), , drop = FALSE]
      syn_map <- stats::setNames(syns$Code, syns$OldCode)
    }

    non_syn <- cloud_specs[
      !(!is.na(cloud_specs$Codetype) & tolower(trimws(cloud_specs$Codetype)) == "s"),
      ,
      drop = FALSE
    ]
    if (nrow(non_syn) > 0L) {
      ord <- order(
        non_syn$Code,
        ifelse(!is.na(non_syn$Codetype) & toupper(trimws(non_syn$Codetype)) == "U", 0L, 1L),
        method = "radix"
      )
      non_syn <- non_syn[ord, , drop = FALSE]
      non_syn <- non_syn[!duplicated(non_syn$Code), , drop = FALSE]
    }
    return(list(
      syn_map = syn_map,
      tax = non_syn[, c("Code", "ScientificName", "EnglishName", "Lifeform"), drop = FALSE]
    ))
  }

  list(
    syn_map = if (isTRUE(resolve_synonyms)) vpro_synonym_map(NULL) else character(),
    tax = vpro_taxonomy(NULL, include_synonyms = FALSE, include_user = FALSE)
  )
}

.vpro_master_veg_cloud <- function(
  pg,
  zones,
  subzones,
  project_ids,
  plots,
  bbox,
  strata,
  combine,
  lump_tbl,
  resolve_synonyms,
  cover_precedence,
  limit,
  allow_full
) {
  filt <- vpro_cloud_subset_filter(
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    limit = limit,
    allow_full = allow_full
  )
  resp <- vpro_cloud_request_auth(
    pg = pg,
    method = "POST",
    path = "/api/cloud/v1/query/veg",
    body = list(
      filter = filt,
      includeTaxonomy = TRUE,
      resolveSynonyms = isTRUE(resolve_synonyms)
    ),
    action = "Query BECMaster vegetation records",
    simplify_vector = FALSE
  )
  raw_df <- vpro_cloud_rows_to_df(resp$columns, resp$rows, resp$types)
  if (nrow(raw_df) == 0L) {
    return(.vpro_empty_veg_tibble(strata))
  }

  raw_df$PlotNumber <- as.character(raw_df$PlotNumber)
  raw_df$Species <- toupper(trimws(as.character(raw_df$Species)))
  valid_sp <- !is.na(raw_df$Species) & nzchar(raw_df$Species)
  raw_df <- raw_df[valid_sp, , drop = FALSE]
  if (nrow(raw_df) == 0L) {
    return(.vpro_empty_veg_tibble(strata))
  }

  su_vals <- if ("__SiteUnit" %in% names(raw_df)) {
    as.character(raw_df[["__SiteUnit"]])
  } else if ("SiteUnit" %in% names(raw_df)) {
    as.character(raw_df[["SiteUnit"]])
  } else {
    rep(NA_character_, nrow(raw_df))
  }
  su_keep <- !duplicated(raw_df$PlotNumber)
  su_map <- stats::setNames(su_vals[su_keep], raw_df$PlotNumber[su_keep])

  res_sp <- if ("ResolvedSpecies" %in% names(raw_df)) {
    toupper(trimws(ifelse(is.na(raw_df$ResolvedSpecies), "", as.character(raw_df$ResolvedSpecies))))
  } else {
    rep("", nrow(raw_df))
  }
  tax_code <- ifelse(nzchar(res_sp), res_sp, raw_df$Species)

  base_tax <- vpro_taxonomy(NULL, include_synonyms = FALSE, include_user = FALSE)
  if (any(c("ScientificName", "EnglishName", "Lifeform") %in% names(raw_df))) {
    srv_tax <- data.frame(
      Code = tax_code,
      ScientificName = if ("ScientificName" %in% names(raw_df)) as.character(raw_df$ScientificName) else rep(NA_character_, nrow(raw_df)),
      EnglishName = if ("EnglishName" %in% names(raw_df)) as.character(raw_df$EnglishName) else rep(NA_character_, nrow(raw_df)),
      Lifeform = if ("Lifeform" %in% names(raw_df)) suppressWarnings(as.integer(raw_df$Lifeform)) else rep(NA_integer_, nrow(raw_df)),
      stringsAsFactors = FALSE
    )
    has_info <- !is.na(srv_tax$ScientificName) | !is.na(srv_tax$EnglishName) | !is.na(srv_tax$Lifeform)
    srv_tax <- srv_tax[has_info, , drop = FALSE]
    srv_tax <- srv_tax[!duplicated(srv_tax$Code), , drop = FALSE]
    if (nrow(srv_tax) > 0L) {
      keep_base <- base_tax[!(base_tax$Code %in% srv_tax$Code), c("Code", "ScientificName", "EnglishName", "Lifeform"), drop = FALSE]
      tax_tbl <- rbind(srv_tax, as.data.frame(keep_base, stringsAsFactors = FALSE))
    } else {
      tax_tbl <- base_tax
    }
  } else {
    tax_tbl <- base_tax
  }

  syn_map <- character()
  if (isTRUE(resolve_synonyms)) {
    local_syn <- vpro_synonym_map(NULL)
    syn_idx <- which(nzchar(res_sp) & res_sp != raw_df$Species)
    if (length(syn_idx) > 0L) {
      raw_k <- raw_df$Species[syn_idx]
      res_v <- res_sp[syn_idx]
      keep_u <- !duplicated(raw_k)
      srv_syn <- stats::setNames(res_v[keep_u], raw_k[keep_u])
      syn_map <- c(srv_syn, local_syn[!(names(local_syn) %in% names(srv_syn))])
    } else {
      syn_map <- local_syn
    }
  }
  .vpro_fold_veg_records(
    raw_df = raw_df,
    strata = strata,
    combine = combine,
    cover_precedence = cover_precedence,
    lump_tbl = lump_tbl,
    syn_map = syn_map,
    tax = tax_tbl,
    su_df = NULL,
    su_map = su_map
  )
}

#' Query tidy vegetation records from `BECMaster` with lump and strata synthesis
#'
#' Pushes plot filtering down to `BECMaster`, extracts matching `becmaster.veg`
#' rows, and runs the exact [vpro_veg()] phytosociological pipeline: VPro
#' single-precision cover rounding, duplicate `(PlotNumber, Species)` `max`
#' deduplication, pre-lump effective stratum synthesis (`TotalA`/`TotalB`
#' fallback), optional taxonomic lumping with VPro's `99%` per-layer cap
#' (`pmin(sum, 99)`), optional `BCPlantTaxonomy v19` synonym resolution, and
#' `total` / `abcd` / `lifeform` / `raw` aggregation.
#'
#' @inheritParams vpro_master_env
#' @param strata Aggregation level: `"total"` (default), `"abcd"` (`A`, `B`, `C`,
#'   `D`), `"lifeform"`, or `"raw"` (`1..10`, `5a..5c`, `A`, `B`).
#' @param combine Multi-layer combination formula: `"pielou"` (probabilistic
#'   complement \eqn{100 \times (1 - \prod_i (1 - c_i / 100))}) or `"sum"`
#'   (additive sum capped at `99%`).
#' @param lump Optional species lump mapping: `NULL` / `FALSE` (disabled) or a
#'   two-column `data.frame(SppCode, LumpCode)` (with optional `Use` column).
#' @param resolve_synonyms Logical; if `TRUE` (default), resolves `OldCode -> Code`
#'   synonyms from `standards.usys_all_specs` (falling back to bundled `VLists.db`).
#' @param cover_precedence Stratum cover precedence when combining `A`/`B`
#'   sublayers alongside `TotalA`/`TotalB`: `"strata_totals"` (default, where
#'   populated `TotalA`/`TotalB` overrides sublayers) or `"sublayer_sum"`
#'   (matching BEC diagnostics where `TotalA`/`TotalB` is used only when
#'   sublayers are absent).
#' @return A tibble matching [vpro_veg()] column names and types identically.
#' @export
vpro_master_veg <- function(
  pg,
  zones = NULL,
  subzones = NULL,
  project_ids = NULL,
  plots = NULL,
  bbox = NULL,
  strata = c("total", "abcd", "lifeform", "raw"),
  combine = c("pielou", "sum"),
  lump = NULL,
  resolve_synonyms = TRUE,
  cover_precedence = c("strata_totals", "sublayer_sum"),
  limit = NULL,
  allow_full = FALSE
) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  strata <- match.arg(strata)
  combine <- match.arg(combine)
  cover_precedence <- match.arg(cover_precedence)
  resolve_synonyms <- vpro_pg_validate_flag(resolve_synonyms, "resolve_synonyms")
  allow_full <- vpro_pg_validate_flag(allow_full, "allow_full")
  limit_int <- vpro_pg_validate_limit(limit, allow_null = TRUE)

  if (!is.null(lump) && !identical(lump, FALSE) && !is.data.frame(lump)) {
    cli::cli_abort(
      "{.arg lump} in {.fn vpro_master_veg} must be {.code NULL}, {.code FALSE}, or a {.cls data.frame} containing {.field SppCode} and {.field LumpCode}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  lump_tbl <- vpro_lump_map(ws = NULL, lump = lump)

  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_master_veg_cloud(
      pg = pg,
      zones = zones,
      subzones = subzones,
      project_ids = project_ids,
      plots = plots,
      bbox = bbox,
      strata = strata,
      combine = combine,
      lump_tbl = lump_tbl,
      resolve_synonyms = resolve_synonyms,
      cover_precedence = cover_precedence,
      limit = limit_int,
      allow_full = allow_full
    ))
  }

  sub <- vpro_pg_subset_where(
    pg = pg,
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    table_alias = "e",
    allow_full = allow_full,
    has_limit = !is.null(limit_int)
  )

  where_part <- if (nzchar(sub$where_sql)) paste0(" ", sub$where_sql) else ""
  limit_part <- if (!is.null(limit_int)) sprintf(" LIMIT %d", limit_int) else ""
  sql <- paste0(
    "WITH matched AS (",
    'SELECT e."PlotNumber", ',
    'COALESCE(NULLIF(TRIM(a."BECSiteUnit"), \'\'), NULLIF(TRIM(a."UserSiteUnit"), \'\')) AS "SiteUnit" ',
    "FROM becmaster.env AS e ",
    'LEFT JOIN becmaster.admin AS a ON e."PlotNumber" = a."Plot"',
    where_part,
    ' ORDER BY e."PlotNumber"',
    limit_part,
    ") ",
    'SELECT v.*, m."SiteUnit" AS "__SiteUnit" ',
    "FROM becmaster.veg AS v ",
    'INNER JOIN matched AS m ON v."PlotNumber" = m."PlotNumber" ',
    'WHERE v."Species" IS NOT NULL AND TRIM(v."Species") <> \'\''
  )

  raw_df <- vpro_pg_query(
    pg,
    sql,
    params = if (length(sub$params) > 0L) sub$params else NULL,
    action = "query becmaster.veg"
  )

  if (nrow(raw_df) == 0L) {
    return(.vpro_empty_veg_tibble(strata))
  }

  raw_df$PlotNumber <- as.character(raw_df$PlotNumber)
  raw_df$Species <- toupper(trimws(as.character(raw_df$Species)))
  valid_sp <- !is.na(raw_df$Species) & nzchar(raw_df$Species)
  raw_df <- raw_df[valid_sp, , drop = FALSE]
  if (nrow(raw_df) == 0L) {
    return(.vpro_empty_veg_tibble(strata))
  }

  su_vals <- if ("__SiteUnit" %in% names(raw_df)) {
    as.character(raw_df[["__SiteUnit"]])
  } else {
    rep(NA_character_, nrow(raw_df))
  }
  su_keep <- !duplicated(raw_df$PlotNumber)
  su_map <- stats::setNames(su_vals[su_keep], raw_df$PlotNumber[su_keep])

  tax_bundle <- vpro_pg_load_cloud_taxonomy(pg, resolve_synonyms = resolve_synonyms)

  .vpro_fold_veg_records(
    raw_df = raw_df,
    strata = strata,
    combine = combine,
    cover_precedence = cover_precedence,
    lump_tbl = lump_tbl,
    syn_map = tax_bundle$syn_map,
    tax = tax_bundle$tax,
    su_df = NULL,
    su_map = su_map
  )
}
