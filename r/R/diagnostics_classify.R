# BEC Diagnostic Synthesis: Diagnostic Potential & Matrix Classification -----

.vpro_calc_diagnostic_potential <- function(
  constancy,
  mean_cover,
  min_constancy = 50,
  dominant = 7,
  minor = 1,
  min_diff = 0.1
) {
  const_exp <- 0.5
  cover_exp <- 0.333
  max_pot <- 10.0

  d_pot <- ifelse(
    constancy >= min_constancy & min_constancy < 100,
    4.0 * ((constancy - min_constancy) / (100.0 - min_constancy))^const_exp,
    ifelse(constancy >= min_constancy & constancy >= 100, 4.0, 0.0)
  )
  dd_pot <- ifelse(
    constancy >= min_constancy & mean_cover >= dominant & dominant < 100,
    4.0 * ((mean_cover - dominant) / (100.0 - dominant))^cover_exp,
    0.0
  )
  cov_wt <- ifelse(
    mean_cover >= minor,
    1.0,
    ifelse(mean_cover <= 0, 0.0, sqrt(pmax(mean_cover, 0.0) / minor))
  )
  d_pot_adj <- d_pot * cov_wt
  bonus <- ifelse(
    d_pot_adj > 0 & mean_cover >= dominant,
    2.0 * (d_pot_adj / 4.0)^2,
    0.0
  )
  diag_pot <- pmin(d_pot_adj + dd_pot + bonus, max_pot)
  diag_pot[diag_pot <= min_diff] <- 0.0
  list(
    d_potential = d_pot,
    dd_potential = dd_pot,
    diagnostic_potential = diag_pot
  )
}

.vpro_bec_refined_classify <- function(units, presence_vec, presence_num_vec, sig_num_vec) {
  k <- length(units)
  if (k == 0L || all(presence_num_vec == 0L)) {
    return(list(
      primary_unit = NA_character_,
      primary_diagnosis = NA_character_,
      cell_diagnosis = rep(NA_character_, k)
    ))
  }

  cell_diag <- rep(NA_character_, k)
  for (i in seq_len(k)) {
    if (presence_num_vec[[i]] == 0L) {
      next
    }
    p_self <- presence_vec[[i]]
    pn_self <- presence_num_vec[[i]]
    sn_self <- sig_num_vec[[i]]

    other_p <- if (k > 1L) max(presence_vec[-i], 0) else 0
    other_sn <- if (k > 1L) max(sig_num_vec[-i], 0L) else 0L

    d_diff <- p_self - other_p
    sig_diff <- sn_self - other_sn
    count_pres_near <- sum(presence_num_vec[presence_num_vec > 0L] > (pn_self - 2L))
    count_sig_near <- sum(sig_num_vec[presence_num_vec > 0L] > (sn_self - 2L))

    codes <- character()

    # BEC Diagnostic10.xla refined differential tiers (d1 >= 0.80, d2 >= 0.60, d3 >= 0.40 at presence >= 0.60)
    if (p_self >= 0.60 && d_diff >= 0.80) {
      codes <- c(codes, "d1")
    } else if (p_self >= 0.60 && d_diff >= 0.60) {
      codes <- c(codes, "d2")
    } else if ((p_self >= 0.60 && d_diff >= 0.40) || (pn_self >= 3L && count_pres_near == 1L && d_diff >= 0.40)) {
      codes <- c(codes, "d3")
    }

    # BEC Diagnostic10.xla dominant differential tiers (dd1 >= 5, dd2 == 4, dd3 == 3, dd4 == 2 classes above others)
    has_d <- length(codes) > 0L
    dd_eligible <- sn_self >= 5L && (p_self >= 0.60 || (!has_d && count_sig_near == 1L))
    if (dd_eligible) {
      if (sig_diff >= 5L) {
        codes <- c(codes, "dd1")
      } else if (sig_diff >= 4L) {
        codes <- c(codes, "dd2")
      } else if (sig_diff >= 3L) {
        codes <- c(codes, "dd3")
      } else if (sig_diff >= 2L) {
        codes <- c(codes, "dd4")
      }
    }

    # Constant dominant (cd), Constant (c), and Important companion (ic)
    if (pn_self == 5L && sn_self >= 5L) {
      codes <- c(codes, "cd")
    } else if (pn_self == 5L && sn_self < 5L) {
      codes <- c(codes, "c")
    } else if (length(codes) == 0L && pn_self >= 2L && count_pres_near == 1L) {
      codes <- c(codes, "ic")
    }

    if (length(codes) > 0L) {
      cell_diag[[i]] <- paste(codes, collapse = ", ")
    }
  }

  # Select primary BEC diagnostic unit prioritizing strongest differential/constant tier
  tier_score <- function(diag_str) {
    if (is.na(diag_str) || !nzchar(diag_str)) {
      return(0L)
    }
    parts <- trimws(strsplit(diag_str, ",", fixed = TRUE)[[1L]])
    weights <- c(
      "d1" = 100L,
      "d2" = 90L,
      "d3" = 80L,
      "dd1" = 70L,
      "dd2" = 60L,
      "dd3" = 50L,
      "dd4" = 40L,
      "cd" = 20L,
      "c" = 10L,
      "ic" = 5L
    )
    sum(unname(weights[parts]), na.rm = TRUE)
  }
  scores <- vapply(cell_diag, tier_score, integer(1))
  if (all(scores == 0L)) {
    return(list(
      primary_unit = NA_character_,
      primary_diagnosis = NA_character_,
      cell_diagnosis = cell_diag
    ))
  }
  best_ord <- order(-scores, -presence_vec, -sig_num_vec, seq_len(k))
  best_i <- best_ord[[1L]]
  list(
    primary_unit = units[[best_i]],
    primary_diagnosis = cell_diag[[best_i]],
    cell_diagnosis = cell_diag
  )
}

.vpro_empty_diagnostics_result <- function(
  ordered_units = character(),
  n_plots_map = integer(),
  average_type = "unit",
  breaks_applied = FALSE
) {
  empty_unit_spp <- tibble::tibble(
    SiteUnit = character(),
    Species = character(),
    ScientificName = character(),
    EnglishName = character(),
    Lifeform = integer(),
    StratumGroup = character(),
    n_plots = integer(),
    n_present = integer(),
    presence = numeric(),
    constancy = numeric(),
    presence_class = character(),
    presence_num = integer(),
    mean_cover_unit = numeric(),
    mean_cover_present = numeric(),
    significance_class = character(),
    significance_num = integer(),
    goldstream = numeric(),
    prominence = numeric(),
    cell_code = character(),
    diagnostic_potential = numeric(),
    diagnosis = character(),
    bec_diagnosis = character(),
    is_diagnostic_unit = logical()
  )
  ct <- tibble::tibble(
    Species = character(),
    ScientificName = character(),
    EnglishName = character(),
    Lifeform = integer(),
    StratumGroup = character(),
    DiagnosticUnit = character(),
    Diagnosis = character(),
    BECDiagnosticUnit = character(),
    BECDiagnosis = character()
  )
  for (u in ordered_units) {
    ct[[u]] <- character()
  }
  units_tbl <- if (length(ordered_units) == 0L) {
    tibble::tibble(
      SiteUnit = character(),
      n_plots = integer(),
      species_richness = integer(),
      n_diagnostic = integer(),
      n_constant = integer(),
      diag_potential_sum = numeric()
    )
  } else {
    tibble::tibble(
      SiteUnit = ordered_units,
      n_plots = unname(n_plots_map[ordered_units]),
      species_richness = rep(0L, length(ordered_units)),
      n_diagnostic = rep(0L, length(ordered_units)),
      n_constant = rep(0L, length(ordered_units)),
      diag_potential_sum = rep(0.0, length(ordered_units))
    )
  }
  structure(
    list(
      unit_species = empty_unit_spp,
      crosstab = ct,
      units = units_tbl,
      average_type = average_type,
      hierarchy_breaks = breaks_applied
    ),
    class = "vpro_diagnostics"
  )
}

.vpro_classify_diagnostics_matrices <- function(
  all_spp,
  ordered_units,
  agg_dt,
  cell_code_vec,
  presence_raw,
  pres_num,
  sig_num,
  mean_unit_raw
) {
  spp_idx <- match(agg_dt[["Species"]], all_spp)
  unit_idx <- match(agg_dt[["SiteUnit"]], ordered_units)
  n_spp <- length(all_spp)
  n_u <- length(ordered_units)

  code_mat <- matrix(NA_character_, nrow = n_spp, ncol = n_u, dimnames = list(all_spp, ordered_units))
  pres_mat <- matrix(0.0, nrow = n_spp, ncol = n_u)
  pnum_mat <- matrix(0L, nrow = n_spp, ncol = n_u)
  snum_mat <- matrix(0L, nrow = n_spp, ncol = n_u)
  mcov_mat <- matrix(0.0, nrow = n_spp, ncol = n_u)

  lin_idx <- cbind(spp_idx, unit_idx)
  code_mat[lin_idx] <- cell_code_vec
  pres_mat[lin_idx] <- presence_raw
  pnum_mat[lin_idx] <- pres_num
  snum_mat[lin_idx] <- sig_num
  mcov_mat[lin_idx] <- mean_unit_raw

  diag_unit <- rep(NA_character_, n_spp)
  diag_str <- rep(NA_character_, n_spp)
  bec_unit <- rep(NA_character_, n_spp)
  bec_str <- rep(NA_character_, n_spp)

  cell_v7_mat <- matrix(NA_character_, nrow = n_spp, ncol = n_u)
  cell_bec_mat <- matrix(NA_character_, nrow = n_spp, ncol = n_u)
  cell_prim_mat <- matrix(FALSE, nrow = n_spp, ncol = n_u)

  for (s_i in seq_len(n_spp)) {
    uc <- stats::setNames(code_mat[s_i, ], ordered_units)
    v7 <- vpro_classify_diagnostic_codes(uc)
    diag_unit[[s_i]] <- v7$unit
    diag_str[[s_i]] <- v7$diagnosis

    for (u_j in seq_len(n_u)) {
      if (pnum_mat[s_i, u_j] == 0L) {
        next
      }
      if (!is.na(v7$unit) && identical(ordered_units[[u_j]], v7$unit)) {
        cell_prim_mat[s_i, u_j] <- TRUE
        cell_v7_mat[s_i, u_j] <- v7$diagnosis
      } else if (pnum_mat[s_i, u_j] == 5L) {
        cell_v7_mat[s_i, u_j] <- if (snum_mat[s_i, u_j] >= 5L) "cd" else "c"
      }
    }

    bec_res <- .vpro_bec_refined_classify(
      ordered_units,
      pres_mat[s_i, ],
      pnum_mat[s_i, ],
      snum_mat[s_i, ]
    )
    bec_unit[[s_i]] <- bec_res$primary_unit
    bec_str[[s_i]] <- bec_res$primary_diagnosis
    cell_bec_mat[s_i, ] <- bec_res$cell_diagnosis
  }

  list(
    spp_idx = spp_idx,
    lin_idx = lin_idx,
    code_mat = code_mat,
    pres_mat = pres_mat,
    pnum_mat = pnum_mat,
    mcov_mat = mcov_mat,
    diag_unit = diag_unit,
    diag_str = diag_str,
    bec_unit = bec_unit,
    bec_str = bec_str,
    cell_v7_mat = cell_v7_mat,
    cell_bec_mat = cell_bec_mat,
    cell_prim_mat = cell_prim_mat
  )
}
