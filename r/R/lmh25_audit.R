# LMH25 (2023) Pedological Audit Entrypoint & S3 Methods ---------------------

#' Audit plots against `LMH25 (2023)` pedological and edatopic consistency rules
#'
#' Evaluates `LMH25` (*Field Manual for Describing Terrestrial Ecosystems*, 2nd
#' Ed., 2023) soil, substrate, and edatopic rules calibrated to VPro Desktop:
#' 1. `substrate_sum`: populated 6-component surface substrates out of `[0, 100]`
#'    or not summing to `100%` (`abs(sum - 100) > 1.0`).
#' 2. `upland_depth_sign`: upland organic (`L`, `F`, `H`) horizons must measure
#'    upward from `0 cm` mineral contact (`UpperDepth > LowerDepth >= 0`).
#' 3. `downward_depth_sign`: wetland organic (`Of`, `Om`, `Oh`) and mineral (`A`,
#'    `B`, `C`, `R`, `W`) horizons must measure downward (`0 <= UpperDepth < LowerDepth`).
#' 4. `horizon_contiguity`: depth gaps or overlaps between consecutive horizons
#'    within the same plot and regime (plus lowest upland `L/F/H` not reaching
#'    `0 cm` when mineral horizons exist).
#' 5. `humus_thickness`: `_Admin.HumusThickness` differing by `> 2 cm` from
#'    `max(UpperDepth)` of upland `L/F/H` horizons when both are populated.
#' 6. `von_post`: `vonPost` decomposition scale (`1..10` overall; `Of` `1..4`,
#'    `Om` `5..6`, `Oh` `7..10`).
#' 7. `smr_snr_keys`: `LMH25` Keys `9.3 / 9.4 / 9.6` consistency (`MoistureRegime`
#'    outside `0..8`, `NutrientRegime` outside `A..F`, hydric/subhydric `rSMR >= 7`
#'    paired with rapid/well/xeric drainage or xeric `rSMR <= 1` with poor/very
#'    poor drainage, wetland `Of/Om/Oh >= 40 cm` with dry `rSMR <= 4`, and
#'    `>= 2`-class divergence from Key `9.4` / `9.6` site-soil inference).
#'
#' @keywords internal
.vpro_check_lmh25 <- function(ws, scope = c("su", "project")) {
  vpro_assert_workspace(ws)
  scope <- match.arg(scope)

  env <- vpro_env(ws, scope = scope, include_admin = TRUE)
  env[["PlotNumber"]] <- as.character(env[["PlotNumber"]])
  env <- env[!duplicated(env[["PlotNumber"]]), , drop = FALSE]

  soil <- vpro_soil(ws, scope = scope, type = "both")
  humus <- soil$humus
  mineral <- soil$mineral

  hum_by_plot <- if (nrow(humus) > 0L) split(humus, humus[["PlotNumber"]]) else list()
  min_by_plot <- if (nrow(mineral) > 0L) split(mineral, mineral[["PlotNumber"]]) else list()

  sub_cols <- c(
    "SubstrateDecWood",
    "SubstrateBedRock",
    "SubstrateRocks",
    "SubstrateMineralSoil",
    "SubstrateOrganicMatter",
    "SubstrateWater"
  )
  present_sub_cols <- intersect(sub_cols, names(env))
  acc <- .vpro_lmh25_acc_new()

  for (i in seq_len(nrow(env))) {
    erow <- env[i, , drop = FALSE]
    pnum <- erow[["PlotNumber"]][[1L]]

    .vpro_audit_lmh25_substrates(acc, pnum, erow, present_sub_cols)
    hum_res <- .vpro_audit_lmh25_humus(acc, pnum, erow, hum_by_plot[[pnum]])
    min_res <- .vpro_audit_lmh25_mineral(acc, pnum, min_by_plot[[pnum]])
    .vpro_audit_lmh25_contiguity(acc, pnum, hum_res$up_valid, hum_res$wet_valid, min_res$min_valid)
    .vpro_audit_lmh25_edatopic(acc, pnum, erow, hum_res, min_res)
  }

  issues_tbl <- .vpro_lmh25_acc_tibble(acc)
  summary_tbl <- if (nrow(issues_tbl) == 0L) {
    tibble::tibble(rule = character(), severity = character(), n_issues = integer(), n_plots = integer())
  } else {
    dt_s <- data.table::as.data.table(issues_tbl)
    agg_s <- dt_s[,
      list(
        n_issues = as.integer(length(get("PlotNumber"))),
        n_plots = as.integer(length(unique(get("PlotNumber"))))
      ),
      by = c("rule", "severity")
    ]
    data.table::setorderv(agg_s, c("rule", "severity"))
    tibble::as_tibble(agg_s)
  }

  structure(
    list(
      issues = issues_tbl,
      summary = summary_tbl,
      n_plots_checked = as.integer(nrow(env))
    ),
    class = "vpro_lmh25_audit"
  )
}

#' Print an `LMH25 (2023)` pedological audit summary
#'
#' @param x A `vpro_lmh25_audit` object (e.g., `$lmh25` from [vpro_validate()]).
#' @param ... Unused additional arguments.
#' @return `x`, invisibly.
#' @export
print.vpro_lmh25_audit <- function(x, ...) {
  n_err <- sum(x$issues[["severity"]] == "error")
  n_wrn <- sum(x$issues[["severity"]] == "warning")
  b1 <- sprintf("Plots checked: %d", x$n_plots_checked)
  b2 <- sprintf("Findings: %d (%d errors, %d warnings)", nrow(x$issues), n_err, n_wrn)
  cli::cli_h3("vpro_lmh25_audit (LMH25 2023)")
  cli::cli_bullets(c("*" = b1, "*" = b2))
  invisible(x)
}

#' Coerce a `vpro_lmh25_audit` result to its issues tibble
#'
#' @param x A `vpro_lmh25_audit` object (e.g., `$lmh25` from [vpro_validate()]).
#' @param ... Unused additional arguments.
#' @return The `$issues` tibble (`PlotNumber`, `rule`, `severity`, `detail`).
#' @export
as_tibble.vpro_lmh25_audit <- function(x, ...) {
  x$issues
}
