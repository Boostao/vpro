# Tidy VP08 Vegetation Folding & Cover Precedence Reader ---------------------

.vpro_veg_layer_defs <- c(
  "1" = "Cover1",
  "2" = "Cover2",
  "3" = "Cover3",
  "A" = "TotalA",
  "4" = "Cover4",
  "5" = "Cover5",
  "5a" = "Cover5a",
  "5b" = "Cover5b",
  "5c" = "Cover5c",
  "B" = "TotalB",
  "6" = "Cover6",
  "7" = "Cover7",
  "8" = "Cover8",
  "9" = "Cover9",
  "10" = "Cover10"
)

# Layer-to-Strata mapping (matching LayerCode.Layer1234567)
.vpro_strata_of_layer <- c(
  "1" = "A",
  "2" = "A",
  "3" = "A",
  "A" = "A",
  "4" = "B",
  "5" = "B",
  "5a" = "B",
  "5b" = "B",
  "5c" = "B",
  "B" = "B",
  "6" = "C",
  "7" = "D",
  "8" = "D",
  "9" = "D",
  "10" = "D"
)

.vpro_empty_veg_tibble <- function(strata) {
  base <- list(
    PlotNumber = character(),
    SiteUnit = character(),
    Species = character()
  )
  if (identical(strata, "raw")) {
    base$Layer <- character()
    base$Strata <- character()
  } else if (identical(strata, "abcd")) {
    base$Strata <- character()
  }
  base$Cover <- numeric()
  base$ScientificName <- character()
  base$EnglishName <- character()
  base$Lifeform <- integer()
  tibble::as_tibble(base)
}

.vpro_expand_lump_map <- function(lump_tbl, syn_map) {
  lmap <- if (!is.null(lump_tbl) && nrow(lump_tbl) > 0L) {
    stats::setNames(lump_tbl$LumpCode, lump_tbl$SppCode)
  } else {
    character()
  }
  if (length(lmap) > 0L && length(syn_map) > 0L) {
    syn_spp <- unname(syn_map[names(lmap)])
    extra <- !is.na(syn_spp) & !(syn_spp %in% names(lmap))
    if (any(extra)) {
      extra_map <- stats::setNames(unname(lmap[extra]), syn_spp[extra])
      extra_map <- extra_map[!duplicated(names(extra_map))]
      lmap <- c(lmap, extra_map)
    }
  }
  lmap
}

.vpro_veg_combine_cols <- function(mat, combine) {
  if (ncol(mat) == 0L) {
    return(rep(NA_real_, nrow(mat)))
  }
  has_any <- rowSums(!is.na(mat)) > 0L
  m0 <- mat
  m0[is.na(m0)] <- 0.0
  res <- rep(NA_real_, nrow(mat))
  if (identical(combine, "pielou")) {
    m_clamped <- pmin(pmax(m0, 0.0), 100.0)
    comp <- 1.0 - (m_clamped / 100.0)
    prod_comp <- exp(rowSums(log(pmax(comp, 1e-15))))
    zero_100 <- rowSums(m_clamped >= 100.0) > 0L
    val <- 100.0 * (1.0 - prod_comp)
    val[zero_100] <- 100.0
    res[has_any] <- val[has_any]
  } else {
    res[has_any] <- pmin(rowSums(m0)[has_any], 99.0)
  }
  res
}

.vpro_attach_veg_meta <- function(res_dt, tax, su_df = NULL, su_map = NULL) {
  if (!is.null(su_df)) {
    su_dt <- data.table::as.data.table(su_df)
    res_dt <- merge(su_dt, res_dt, by = "PlotNumber", all = FALSE, allow.cartesian = TRUE)
  } else if (!is.null(su_map)) {
    data.table::set(res_dt, j = "SiteUnit", value = unname(su_map[res_dt[["PlotNumber"]]]))
  } else {
    data.table::set(res_dt, j = "SiteUnit", value = rep(NA_character_, nrow(res_dt)))
  }
  ix <- match(res_dt[["Species"]], tax$Code)
  data.table::set(res_dt, j = "ScientificName", value = tax$ScientificName[ix])
  data.table::set(res_dt, j = "EnglishName", value = tax$EnglishName[ix])
  data.table::set(res_dt, j = "Lifeform", value = as.integer(tax$Lifeform[ix]))
  res_dt
}

.vpro_emit_folded_veg <- function(dt, strata, combine, present_layers, tax, su_df = NULL, su_map = NULL) {
  if (strata == "raw") {
    long_parts <- lapply(names(present_layers), function(lyr) {
      cc <- present_layers[[lyr]]
      v <- dt[[cc]]
      ok <- !is.na(v)
      if (!any(ok)) {
        return(NULL)
      }
      data.table::data.table(
        PlotNumber = dt[["PlotNumber"]][ok],
        Species = dt[["Species"]][ok],
        Layer = rep(lyr, sum(ok)),
        Strata = rep(unname(.vpro_strata_of_layer[[lyr]]), sum(ok)),
        Cover = v[ok]
      )
    })
    long_dt <- data.table::rbindlist(Filter(Negate(is.null), long_parts))
    if (nrow(long_dt) == 0L) {
      return(.vpro_empty_veg_tibble(strata))
    }
    long_dt <- .vpro_attach_veg_meta(long_dt, tax, su_df, su_map)
    data.table::setorderv(long_dt, c("PlotNumber", "Species", "Layer"))
    cols <- c("PlotNumber", "SiteUnit", "Species", "Layer", "Strata", "Cover", "ScientificName", "EnglishName", "Lifeform")
    return(tibble::as_tibble(long_dt[, cols, with = FALSE]))
  }

  cov_a <- dt[["__eff_A"]]
  cov_b <- dt[["__eff_B"]]
  cov_c <- dt[["__eff_C"]]
  cov_d <- dt[["__eff_D"]]

  if (strata == "abcd") {
    abcd_list <- list(A = cov_a, B = cov_b, C = cov_c, D = cov_d)
    parts <- lapply(names(abcd_list), function(st) {
      v <- abcd_list[[st]]
      ok <- !is.na(v) & v > 0
      if (!any(ok)) {
        return(NULL)
      }
      data.table::data.table(
        PlotNumber = dt[["PlotNumber"]][ok],
        Species = dt[["Species"]][ok],
        Strata = rep(st, sum(ok)),
        Cover = v[ok]
      )
    })
    res_dt <- data.table::rbindlist(Filter(Negate(is.null), parts))
    if (nrow(res_dt) == 0L) {
      return(.vpro_empty_veg_tibble(strata))
    }
    res_dt <- .vpro_attach_veg_meta(res_dt, tax, su_df, su_map)
    data.table::setorderv(res_dt, c("PlotNumber", "Species", "Strata"))
    cols <- c("PlotNumber", "SiteUnit", "Species", "Strata", "Cover", "ScientificName", "EnglishName", "Lifeform")
    return(tibble::as_tibble(res_dt[, cols, with = FALSE]))
  }

  tot_cov <- .vpro_veg_combine_cols(cbind(cov_a, cov_b, cov_c, cov_d), combine)
  ok <- !is.na(tot_cov) & tot_cov > 0
  if (!any(ok)) {
    return(.vpro_empty_veg_tibble(strata))
  }
  res_dt <- data.table::data.table(
    PlotNumber = dt[["PlotNumber"]][ok],
    Species = dt[["Species"]][ok],
    Cover = tot_cov[ok]
  )
  res_dt <- .vpro_attach_veg_meta(res_dt, tax, su_df, su_map)
  if (strata == "lifeform") {
    data.table::setorderv(res_dt, c("PlotNumber", "Lifeform", "Species"))
  } else {
    data.table::setorderv(res_dt, c("PlotNumber", "Species"))
  }
  cols <- c("PlotNumber", "SiteUnit", "Species", "Cover", "ScientificName", "EnglishName", "Lifeform")
  tibble::as_tibble(res_dt[, cols, with = FALSE])
}

# Shared data.table vegetation cover narrowing, TotalA/TotalB precedence,
# BCPlantTaxonomy v19 synonym/lump mapping, and 99% lump/fold cap pipeline
# used by both vpro_veg() and vpro_master_veg() (ENG-R-007).
.vpro_fold_veg_records <- function(
  raw_df,
  strata,
  combine,
  cover_precedence,
  lump_tbl,
  syn_map,
  tax,
  su_df = NULL,
  su_map = NULL
) {
  if (is.null(raw_df) || nrow(raw_df) == 0L) {
    return(.vpro_empty_veg_tibble(strata))
  }

  present_layers <- .vpro_veg_layer_defs[.vpro_veg_layer_defs %in% names(raw_df)]
  if (length(present_layers) == 0L) {
    return(.vpro_empty_veg_tibble(strata))
  }
  cov_cols <- unname(present_layers)

  dt <- data.table::as.data.table(raw_df[, c("PlotNumber", "Species", cov_cols), drop = FALSE])
  data.table::set(dt, j = "PlotNumber", value = as.character(dt[["PlotNumber"]]))
  data.table::set(dt, j = "Species", value = toupper(trimws(as.character(dt[["Species"]]))))
  keep_sp <- !is.na(dt[["Species"]]) & nzchar(dt[["Species"]])
  if (!all(keep_sp)) {
    dt <- dt[keep_sp]
  }
  if (nrow(dt) == 0L) {
    return(.vpro_empty_veg_tibble(strata))
  }

  # IEEE-754 float32 narrowing and [0, 100] bounds calibration
  for (cc in cov_cols) {
    v <- vpro_narrow_float32(as.numeric(dt[[cc]]))
    v[!is.na(v) & v > 100] <- 100
    v[!is.na(v) & v < 0] <- NA_real_
    data.table::set(dt, j = cc, value = v)
  }

  # Deduplicate physical repeated (PlotNumber, Species) rows by MAX per cover column
  max_na <- function(x) {
    ok <- x[!is.na(x)]
    if (length(ok) == 0L) NA_real_ else max(ok)
  }
  if (anyDuplicated(dt, by = c("PlotNumber", "Species")) > 0L) {
    dt <- dt[, lapply(.SD, max_na), by = c("PlotNumber", "Species"), .SDcols = cov_cols]
  }

  if (strata != "raw") {
    sub_a <- intersect(c("Cover1", "Cover2", "Cover3"), names(dt))
    eff_a <- .vpro_veg_combine_cols(as.matrix(dt[, sub_a, with = FALSE]), combine)
    if ("TotalA" %in% names(dt)) {
      ta <- dt[["TotalA"]]
      use_ta <- if (identical(cover_precedence, "sublayer_sum")) !is.na(ta) & is.na(eff_a) else !is.na(ta)
      eff_a[use_ta] <- ta[use_ta]
    }
    sub_b <- intersect(c("Cover4", "Cover5", "Cover5a", "Cover5b", "Cover5c"), names(dt))
    eff_b <- .vpro_veg_combine_cols(as.matrix(dt[, sub_b, with = FALSE]), combine)
    if ("TotalB" %in% names(dt)) {
      tb <- dt[["TotalB"]]
      use_tb <- if (identical(cover_precedence, "sublayer_sum")) !is.na(tb) & is.na(eff_b) else !is.na(tb)
      eff_b[use_tb] <- tb[use_tb]
    }
    eff_c <- if ("Cover6" %in% names(dt)) dt[["Cover6"]] else rep(NA_real_, nrow(dt))
    sub_d <- intersect(c("Cover7", "Cover8", "Cover9", "Cover10"), names(dt))
    eff_d <- .vpro_veg_combine_cols(as.matrix(dt[, sub_d, with = FALSE]), combine)
    data.table::set(dt, j = "__eff_A", value = eff_a)
    data.table::set(dt, j = "__eff_B", value = eff_b)
    data.table::set(dt, j = "__eff_C", value = eff_c)
    data.table::set(dt, j = "__eff_D", value = eff_d)
    cov_cols <- c(cov_cols, "__eff_A", "__eff_B", "__eff_C", "__eff_D")
  }

  lmap <- .vpro_expand_lump_map(lump_tbl, syn_map)
  was_lumped <- rep(FALSE, nrow(dt))

  if (length(lmap) > 0L) {
    m_lmp <- lmap[dt[["Species"]]]
    hit <- !is.na(m_lmp) & m_lmp != dt[["Species"]]
    if (any(hit)) {
      spp_new <- dt[["Species"]]
      spp_new[hit] <- unname(m_lmp[hit])
      data.table::set(dt, j = "Species", value = spp_new)
      was_lumped[hit] <- TRUE
    }
  }
  if (length(syn_map) > 0L) {
    m_syn <- syn_map[dt[["Species"]]]
    hit_syn <- !is.na(m_syn) & m_syn != dt[["Species"]]
    if (any(hit_syn)) {
      spp_new <- dt[["Species"]]
      spp_new[hit_syn] <- unname(m_syn[hit_syn])
      data.table::set(dt, j = "Species", value = spp_new)
    }
  }
  if (length(lmap) > 0L) {
    m_lmp2 <- lmap[dt[["Species"]]]
    hit2 <- !is.na(m_lmp2) & m_lmp2 != dt[["Species"]]
    if (any(hit2)) {
      spp_new <- dt[["Species"]]
      spp_new[hit2] <- unname(m_lmp2[hit2])
      data.table::set(dt, j = "Species", value = spp_new)
      was_lumped[hit2] <- TRUE
    }
  }

  if (any(was_lumped)) {
    for (cc in cov_cols) {
      v <- dt[[cc]]
      cap_ix <- was_lumped & !is.na(v) & v > 99.0
      if (any(cap_ix)) {
        v[cap_ix] <- 99.0
        data.table::set(dt, j = cc, value = v)
      }
    }
  }

  if (anyDuplicated(dt, by = c("PlotNumber", "Species")) > 0L) {
    sum_cap99 <- function(x) {
      ok <- x[!is.na(x)]
      if (length(ok) == 0L) NA_real_ else if (length(ok) == 1L) ok else min(sum(ok), 99.0)
    }
    dt <- dt[, lapply(.SD, sum_cap99), by = c("PlotNumber", "Species"), .SDcols = cov_cols]
  }

  .vpro_emit_folded_veg(dt, strata, combine, present_layers, tax, su_df = su_df, su_map = su_map)
}

#' Read tidy vegetation records (`_Veg`) with synonym, lump, and strata synthesis
#'
#' Extracts physical `<Project>_Veg` records, applies VPro single-precision
#' cover rounding, optionally resolves `BCPlantTaxonomy v19` synonyms
#' (`OldCode -> Code`), folds `*_Lump` (or a custom two-column `data.frame`)
#' with VPro's exact per-layer `99%` cover cap (`pmin(sum_cover, 99)`), combines
#' cover across `raw`, `abcd` (`A: 1-3`, `B: 4-5c`, `C: 6`, `D: 7-10`),
#' `lifeform`, or `total` strata, and attaches `ScientificName`, `EnglishName`,
#' and `Lifeform`.
#'
#' When `combine = "pielou"` (the default), multi-layer covers within a stratum
#' or plot are combined via probabilistic canopy complement
#' \eqn{100 \times (1 - \prod_i (1 - c_i / 100))}; when `combine = "sum"`,
#' additive sums are capped at `99%` (`abcd`/`lifeform`/`total`).
#'
#' @param ws A `vpro_workspace` handle.
#' @param scope Either `"su"` (restrict to active `ws$su` when set) or `"project"`.
#' @param lump Logical (`TRUE` uses active `ws$lump`), `FALSE`, a `*_Lump` table
#'   name, or a two-column `data.frame(SppCode, LumpCode)`.
#' @param strata Aggregation level: `"raw"` (individual layers `1..10`, `5a..5c`,
#'   `A`, `B`), `"abcd"` (`A`, `B`, `C`, `D`), `"lifeform"`, or `"total"`.
#' @param combine Multi-layer combination formula: `"pielou"` (probabilistic
#'   complement) or `"sum"` (additive sum capped at `99%`).
#' @param resolve_synonyms Logical; if `TRUE`, maps `BCPlantTaxonomy v19`
#'   `OldCode -> Code` synonyms before lumping.
#' @param exclude_modifiers Logical; if `TRUE`, drops `.support/.poor/.nudum` units.
#' @param cover_precedence Stratum cover precedence when combining `A`/`B`
#'   sublayers alongside `TotalA`/`TotalB`: `"strata_totals"` (default, matching
#'   MS Access `vpro_veg` where positive `TotalA`/`TotalB` overrides sublayers)
#'   or `"sublayer_sum"` (matching BEC diagnostics where `TotalA`/`TotalB` is
#'   used only when sublayers are `NA` / absent).
#' @return A tibble of tidy vegetation observations.
#' @export
vpro_veg <- function(
  ws,
  scope = c("su", "project"),
  lump = TRUE,
  strata = c("raw", "abcd", "lifeform", "total"),
  combine = c("pielou", "sum"),
  resolve_synonyms = TRUE,
  exclude_modifiers = FALSE,
  cover_precedence = c("strata_totals", "sublayer_sum")
) {
  vpro_assert_workspace(ws)
  scope <- match.arg(scope)
  strata <- match.arg(strata)
  combine <- match.arg(combine)
  cover_precedence <- match.arg(cover_precedence)

  su_raw <- vpro_site_units(ws, exclude_modifiers = FALSE)
  su_df <- if (isTRUE(exclude_modifiers) && nrow(su_raw) > 0L) {
    su_raw[!vpro_is_modifier_unit(su_raw$SiteUnit), , drop = FALSE]
  } else {
    su_raw
  }
  scoped_plots <- if (identical(scope, "su") && !is.null(ws$su)) su_df$PlotNumber else NULL
  modifier_plots <- if (identical(scope, "project") && isTRUE(exclude_modifiers) && nrow(su_raw) > 0L) {
    setdiff(su_raw$PlotNumber[vpro_is_modifier_unit(su_raw$SiteUnit)], su_df$PlotNumber)
  } else {
    character()
  }

  dbc <- vpro_sqlite_ro(ws$project_path)
  on.exit(DBI::dbDisconnect(dbc), add = TRUE)

  veg_tbl <- paste0(ws$project, "_Veg")
  veg_fields <- DBI::dbListFields(dbc, veg_tbl)
  present_layers <- .vpro_veg_layer_defs[.vpro_veg_layer_defs %in% veg_fields]
  if (length(present_layers) == 0L) {
    return(.vpro_empty_veg_tibble(strata))
  }
  sel_cols <- paste(
    c(
      'CAST("PlotNumber" AS TEXT) AS "PlotNumber"',
      'UPPER(TRIM(CAST("Species" AS TEXT))) AS "Species"',
      vapply(present_layers, function(col) paste0('CAST(', vpro_quote_ident(col), ' AS REAL) AS ', vpro_quote_ident(col)), character(1))
    ),
    collapse = ", "
  )

  raw_df <- vpro_query_scoped_plots(
    dbc,
    vpro_quote_ident(veg_tbl),
    scoped_plots,
    select_cols = sel_cols,
    where_extra = '"Species" IS NOT NULL AND TRIM(CAST("Species" AS TEXT)) <> \'\''
  )

  if (nrow(raw_df) == 0L) {
    return(.vpro_empty_veg_tibble(strata))
  }
  if (length(modifier_plots) > 0L) {
    raw_df <- raw_df[!(raw_df$PlotNumber %in% modifier_plots), , drop = FALSE]
    if (nrow(raw_df) == 0L) return(.vpro_empty_veg_tibble(strata))
  }

  lump_tbl <- vpro_lump_map(ws, lump = lump)
  syn_map <- if (isTRUE(resolve_synonyms)) vpro_synonym_map(ws) else character()
  tax <- vpro_taxonomy(ws, include_synonyms = FALSE, include_user = TRUE)
  su_map <- stats::setNames(su_df$SiteUnit, su_df$PlotNumber)

  .vpro_fold_veg_records(
    raw_df = raw_df,
    strata = strata,
    combine = combine,
    cover_precedence = cover_precedence,
    lump_tbl = lump_tbl,
    syn_map = syn_map,
    tax = tax,
    su_df = if (identical(scope, "su") && !is.null(ws$su)) su_df else NULL,
    su_map = su_map
  )
}
