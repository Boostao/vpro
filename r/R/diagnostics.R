# BEC Differential & Diagnostic Synthesis Engine -----------------------------

.vpro_assemble_diagnostics_tables <- function(
  ws,
  all_spp,
  ordered_units,
  n_plots_map,
  agg_dt,
  mats,
  metrics,
  average_type,
  breaks_applied
) {
  tax <- vpro_taxonomy(ws, include_synonyms = FALSE, include_user = TRUE)
  tax_m <- match(all_spp, tax$Code)
  spp_sci <- ifelse(is.na(tax_m), all_spp, tax$ScientificName[tax_m])
  spp_eng <- ifelse(is.na(tax_m), "", ifelse(is.na(tax$EnglishName[tax_m]), "", tax$EnglishName[tax_m]))
  spp_lf <- as.integer(tax$Lifeform[tax_m])
  spp_stratum <- .vpro_lifeform_catalog(spp_lf)$stratum_group

  n_u <- length(ordered_units)
  has_diag <- !is.na(mats$diag_unit) & nzchar(mats$diag_unit)
  diag_u_rank <- ifelse(has_diag, match(mats$diag_unit, ordered_units), n_u + 1L)
  st_rank <- .vpro_stratum_rank(spp_stratum)
  lf_sort <- ifelse(is.na(spp_lf), 999L, spp_lf)
  max_const_spp <- apply(mats$pres_mat * 100.0, 1L, max)
  max_cov_spp <- apply(mats$mcov_mat, 1L, max)

  spp_ord <- order(
    ifelse(has_diag, 0L, 1L),
    diag_u_rank,
    st_rank,
    lf_sort,
    -vpro_round_ace(max_const_spp, 1L),
    -vpro_round_ace(max_cov_spp, 2L),
    spp_sci,
    all_spp,
    method = "radix"
  )

  ct_list <- list(
    Species = all_spp[spp_ord],
    ScientificName = spp_sci[spp_ord],
    EnglishName = spp_eng[spp_ord],
    Lifeform = spp_lf[spp_ord],
    StratumGroup = spp_stratum[spp_ord],
    DiagnosticUnit = mats$diag_unit[spp_ord],
    Diagnosis = mats$diag_str[spp_ord],
    BECDiagnosticUnit = mats$bec_unit[spp_ord],
    BECDiagnosis = mats$bec_str[spp_ord]
  )
  code_mat_ord <- mats$code_mat[spp_ord, , drop = FALSE]
  for (u_j in seq_len(n_u)) {
    ct_list[[ordered_units[[u_j]]]] <- as.character(code_mat_ord[, u_j])
  }
  crosstab_tbl <- tibble::as_tibble(ct_list)

  spp_idx <- mats$spp_idx
  lin_idx <- mats$lin_idx
  unit_species_tbl <- tibble::tibble(
    SiteUnit = as.character(agg_dt[["SiteUnit"]]),
    Species = as.character(agg_dt[["Species"]]),
    ScientificName = as.character(spp_sci[spp_idx]),
    EnglishName = as.character(spp_eng[spp_idx]),
    Lifeform = as.integer(spp_lf[spp_idx]),
    StratumGroup = as.character(spp_stratum[spp_idx]),
    n_plots = as.integer(agg_dt[["n_plots"]]),
    n_present = as.integer(agg_dt[["n_present"]]),
    presence = metrics$presence_raw,
    constancy = vpro_round_ace(metrics$constancy_raw, 1L),
    presence_class = metrics$pres_cls,
    presence_num = metrics$pres_num,
    mean_cover_unit = vpro_round_ace(metrics$mean_unit_raw, 2L),
    mean_cover_present = vpro_round_ace(metrics$mean_pres_raw, 2L),
    significance_class = metrics$sig_cls,
    significance_num = as.integer(metrics$sig_num),
    goldstream = vpro_round_ace(metrics$gold_vec, 2L),
    prominence = vpro_round_ace(metrics$prom_vec, 2L),
    cell_code = metrics$cell_code_vec,
    diagnostic_potential = vpro_round_ace(metrics$diag_pot_vec, 2L),
    diagnosis = as.character(mats$cell_v7_mat[lin_idx]),
    bec_diagnosis = as.character(mats$cell_bec_mat[lin_idx]),
    is_diagnostic_unit = as.logical(mats$cell_prim_mat[lin_idx])
  )
  us_ord <- order(
    match(unit_species_tbl$SiteUnit, ordered_units),
    .vpro_stratum_rank(unit_species_tbl$StratumGroup),
    ifelse(is.na(unit_species_tbl$Lifeform), 999L, unit_species_tbl$Lifeform),
    -unit_species_tbl$constancy,
    -unit_species_tbl$mean_cover_unit,
    unit_species_tbl$Species,
    method = "radix"
  )
  unit_species_tbl <- unit_species_tbl[us_ord, , drop = FALSE]

  dpot_sum_vec <- vapply(
    ordered_units,
    function(u) vpro_round_ace(sum(metrics$diag_pot_vec[agg_dt[["SiteUnit"]] == u]), 2L),
    numeric(1)
  )
  units_tbl <- tibble::tibble(
    SiteUnit = ordered_units,
    n_plots = unname(n_plots_map[ordered_units]),
    species_richness = as.integer(unname(colSums(mats$pnum_mat > 0L))),
    n_diagnostic = as.integer(unname(colSums(mats$cell_prim_mat))),
    n_constant = as.integer(unname(colSums(mats$pnum_mat == 5L))),
    diag_potential_sum = unname(dpot_sum_vec)
  )

  structure(
    list(
      unit_species = unit_species_tbl,
      crosstab = crosstab_tbl,
      units = units_tbl,
      average_type = average_type,
      hierarchy_breaks = breaks_applied
    ),
    class = "vpro_diagnostics"
  )
}

#' Compute BEC differential and diagnostic vegetation synthesis
#'
#' Aggregates plot-level vegetation across `SiteUnit`s (or `~` tilde
#' `BreakpointUnit`s when `hierarchy_breaks = TRUE`), applying VPro cover
#' precision and the `99%` per-layer cap on lumped taxa, then computes Presence
#' (`I..V` / `1..5`), Domin-Krajina Significance (`+`, `1..9`), Goldstream and
#' Prominence scores, classic VPro diagnostic classifications (`d`, `dd`, `cd`,
#' `c`, `ic`), and BEC refined differential tiers (`d1`, `d2`, `d3`, `dd1`,
#' `dd2`, `dd3`, `dd4`, `cd`, `c`, `ic`).
#'
#' @param ws A `vpro_workspace` handle created by [vpro_connect()].
#' @param lump Logical (`TRUE` uses active `ws$lump`), `FALSE`, a `*_Lump` table
#'   name, or a two-column `data.frame(SppCode, LumpCode)`.
#' @param exclude_modifiers Logical; if `TRUE` (default), excludes `.support`,
#'   `.poor`, and `.nudum` units.
#' @param min_constancy Numeric minimum species constancy percentage (`[0, 100]`)
#'   required in at least one unit to retain a species.
#' @param average_type Cover denominator for Domin-Krajina significance,
#'   Goldstream, and Prominence: `"unit"` (`sum(cover) / n_plots`, standard BEC
#'   `By n Plots`) or `"characteristic"` (`sum(cover) / n_present`).
#' @param hierarchy_breaks Logical; if `TRUE` and `ws$hierarchy` contains `~`
#'   breakpoint nodes, rolls plots up to their `BreakpointUnit`.
#' @param cover_precedence Stratum cover precedence: `"sublayer_sum"` (default,
#'   matching standard VPro diagnostics where `TotalA`/`TotalB` is used only
#'   when sublayers are `NA`) or `"strata_totals"` (matching `vpro_veg` where
#'   positive `TotalA`/`TotalB` overrides sublayers).
#' @return An S3 object of class `vpro_diagnostics` containing `$unit_species`
#'   (long tibble), `$crosstab` (wide species-by-unit tibble with
#'   `DiagnosticUnit`, `Diagnosis`, `BECDiagnosticUnit`, and `BECDiagnosis`), and
#'   `$units` (unit summary tibble).
#' @export
vpro_diagnostics <- function(
  ws,
  lump = TRUE,
  exclude_modifiers = TRUE,
  min_constancy = 0,
  average_type = c("unit", "characteristic"),
  hierarchy_breaks = FALSE,
  cover_precedence = c("sublayer_sum", "strata_totals")
) {
  vpro_assert_workspace(ws)
  .vpro_register_wave2b_s3()
  average_type <- match.arg(average_type)
  cover_precedence <- match.arg(cover_precedence)
  if (!is.numeric(min_constancy) || length(min_constancy) != 1L || is.na(min_constancy) || min_constancy < 0 || min_constancy > 100) {
    cli::cli_abort(
      "`min_constancy` must be a single number between 0 and 100.",
      class = c("vpro_error_diagnostics", "vpro_error")
    )
  }

  scoped <- .vpro_resolve_classified_plots(
    ws,
    exclude_modifiers = exclude_modifiers,
    hierarchy_breaks = hierarchy_breaks
  )
  su_df <- scoped$su
  ordered_units <- scoped$units
  if (length(ordered_units) == 0L || nrow(su_df) == 0L) {
    return(.vpro_empty_diagnostics_result(average_type = average_type, breaks_applied = scoped$breaks_applied))
  }

  su_dt <- unique(data.table::as.data.table(su_df), by = c("PlotNumber", "SiteUnit"))
  unit_counts_dt <- su_dt[, list(n_plots = .N), by = "SiteUnit"]
  n_plots_map <- stats::setNames(as.integer(unit_counts_dt[["n_plots"]]), unit_counts_dt[["SiteUnit"]])

  veg_ps <- .vpro_extract_plot_species_veg(
    ws,
    su_dt[["PlotNumber"]],
    lump = lump,
    cover_precedence = cover_precedence
  )
  if (nrow(veg_ps) == 0L) {
    return(.vpro_empty_diagnostics_result(ordered_units, n_plots_map, average_type, scoped$breaks_applied))
  }

  veg_dt <- merge(
    su_dt,
    data.table::as.data.table(veg_ps),
    by = "PlotNumber",
    all = FALSE,
    allow.cartesian = TRUE
  )
  agg_dt <- veg_dt[, list(n_present = .N, sum_cover = sum(get("Cover"))), by = c("SiteUnit", "Species")]
  data.table::set(agg_dt, j = "n_plots", value = unname(n_plots_map[agg_dt[["SiteUnit"]]]))

  if (min_constancy > 0) {
    data.table::set(agg_dt, j = "constancy_raw", value = pmin(agg_dt[["n_present"]] / agg_dt[["n_plots"]], 1.0) * 100.0)
    max_c_dt <- agg_dt[, list(max_c = max(get("constancy_raw"))), by = "Species"]
    keep_spp <- max_c_dt[["Species"]][max_c_dt[["max_c"]] >= min_constancy]
    agg_dt <- agg_dt[agg_dt[["Species"]] %in% keep_spp]
    if (nrow(agg_dt) == 0L) {
      return(.vpro_empty_diagnostics_result(ordered_units, n_plots_map, average_type, scoped$breaks_applied))
    }
  }

  presence_raw <- pmin(agg_dt[["n_present"]] / agg_dt[["n_plots"]], 1.0)
  constancy_raw <- presence_raw * 100.0
  mean_unit_raw <- agg_dt[["sum_cover"]] / agg_dt[["n_plots"]]
  mean_pres_raw <- agg_dt[["sum_cover"]] / agg_dt[["n_present"]]
  eff_cover <- if (identical(average_type, "unit")) mean_unit_raw else mean_pres_raw
  pres_cls <- vpro_presence_class(presence_raw)
  pres_num <- as.integer(vpro_presence_class(presence_raw, format = "numeric"))
  sig_cls <- vpro_significance_class(eff_cover)
  sig_num <- ifelse(sig_cls == "+", 0L, suppressWarnings(as.integer(sig_cls)))

  metrics <- list(
    presence_raw = presence_raw,
    constancy_raw = constancy_raw,
    mean_unit_raw = mean_unit_raw,
    mean_pres_raw = mean_pres_raw,
    pres_cls = pres_cls,
    pres_num = pres_num,
    sig_cls = sig_cls,
    sig_num = sig_num,
    gold_vec = vpro_goldstream_class(eff_cover, presence_raw, return_score = TRUE),
    prom_vec = vpro_prominence_class(eff_cover, presence_raw, return_score = TRUE),
    cell_code_vec = paste0(pres_num, " - ", sig_cls),
    diag_pot_vec = .vpro_calc_diagnostic_potential(constancy_raw, mean_unit_raw)$diagnostic_potential
  )

  all_spp <- sort(unique(agg_dt[["Species"]]), method = "radix")
  mats <- .vpro_classify_diagnostics_matrices(
    all_spp = all_spp,
    ordered_units = ordered_units,
    agg_dt = agg_dt,
    cell_code_vec = metrics$cell_code_vec,
    presence_raw = presence_raw,
    pres_num = pres_num,
    sig_num = sig_num,
    mean_unit_raw = mean_unit_raw
  )

  .vpro_assemble_diagnostics_tables(
    ws = ws,
    all_spp = all_spp,
    ordered_units = ordered_units,
    n_plots_map = n_plots_map,
    agg_dt = agg_dt,
    mats = mats,
    metrics = metrics,
    average_type = average_type,
    breaks_applied = scoped$breaks_applied
  )
}

#' Print a `vpro_diagnostics` synthesis result
#'
#' @param x A `vpro_diagnostics` object.
#' @param ... Unused; included for S3 method compatibility.
#' @return `x`, invisibly.
#' @export
print.vpro_diagnostics <- function(x, ...) {
  n_diag <- sum(!is.na(x$crosstab$Diagnosis) & nzchar(x$crosstab$Diagnosis))
  cli::cli_h3("vpro_diagnostics ({nrow(x$units)} unit{?s}, {nrow(x$crosstab)} species)")
  cli::cli_bullets(c(
    "*" = "Classified plots: {sum(x$units$n_plots)} (average_type: {.val {x$average_type}}, hierarchy_breaks: {x$hierarchy_breaks})",
    "*" = paste0("Diagnostic species (classic BEC classes): ", n_diag, "/", nrow(x$crosstab))
  ))
  invisible(x)
}

#' Summarize a `vpro_diagnostics` synthesis result
#'
#' @param object A `vpro_diagnostics` object.
#' @param ... Unused; included for S3 method compatibility.
#' @return A list containing `units` tibble, `n_species`, `n_diagnostic_v7`,
#'   `n_diagnostic_bec`, and `diagnosis_counts`.
#' @export
summary.vpro_diagnostics <- function(object, ...) {
  d_v7 <- object$crosstab$Diagnosis[!is.na(object$crosstab$Diagnosis) & nzchar(object$crosstab$Diagnosis)]
  d_bec <- object$crosstab$BECDiagnosis[!is.na(object$crosstab$BECDiagnosis) & nzchar(object$crosstab$BECDiagnosis)]
  tab <- table(d_v7)
  diag_counts <- if (length(tab) == 0L) {
    tibble::tibble(Diagnosis = character(), n = integer())
  } else {
    ord_t <- order(names(tab), method = "radix")
    tibble::tibble(Diagnosis = names(tab)[ord_t], n = as.integer(unname(tab))[ord_t])
  }
  list(
    units = object$units,
    n_species = nrow(object$crosstab),
    n_diagnostic_v7 = length(d_v7),
    n_diagnostic_bec = length(d_bec),
    diagnosis_counts = diag_counts
  )
}

#' Coerce `vpro_diagnostics` to a tibble
#'
#' @param x A `vpro_diagnostics` object.
#' @param table Component tibble to extract: `"unit_species"` (default),
#'   `"crosstab"`, or `"units"`.
#' @param ... Unused; included for S3 method compatibility.
#' @return A tibble.
#' @export
as_tibble.vpro_diagnostics <- function(x, table = c("unit_species", "crosstab", "units"), ...) {
  table <- match.arg(table)
  x[[table]]
}
