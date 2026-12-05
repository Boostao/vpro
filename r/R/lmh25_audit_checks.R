# LMH25 (2023) Pedological Audit Domain Checks -------------------------------

.vpro_lmh25_acc_new <- function() {
  acc <- new.env(parent = emptyenv())
  acc$n <- 0L
  acc$plot <- list()
  acc$rule <- list()
  acc$sev <- list()
  acc$det <- list()
  acc
}

.vpro_lmh25_acc_add <- function(acc, p, rule, sev, detail) {
  k <- acc$n + 1L
  acc$n <- k
  acc$plot[[k]] <- as.character(p)
  acc$rule[[k]] <- as.character(rule)
  acc$sev[[k]] <- as.character(sev)
  acc$det[[k]] <- as.character(detail)
  invisible(NULL)
}

.vpro_lmh25_acc_tibble <- function(acc) {
  if (acc$n == 0L) {
    return(tibble::tibble(
      PlotNumber = character(),
      rule = character(),
      severity = character(),
      detail = character()
    ))
  }
  tibble::tibble(
    PlotNumber = as.character(unlist(acc$plot, use.names = FALSE)),
    rule = as.character(unlist(acc$rule, use.names = FALSE)),
    severity = as.character(unlist(acc$sev, use.names = FALSE)),
    detail = as.character(unlist(acc$det, use.names = FALSE))
  )
}

.vpro_audit_lmh25_substrates <- function(acc, pnum, erow, present_sub_cols) {
  if (length(present_sub_cols) == 0L) {
    return(invisible(NULL))
  }
  sub_vals <- vapply(present_sub_cols, function(sc) suppressWarnings(as.double(erow[[sc]][[1L]])), numeric(1))
  pop <- !is.na(sub_vals) & is.finite(sub_vals)
  if (!any(pop)) {
    return(invisible(NULL))
  }
  for (sc_nm in present_sub_cols[pop]) {
    v <- sub_vals[[sc_nm]]
    if (v < 0 || v > 100) {
      .vpro_lmh25_acc_add(
        acc,
        pnum,
        "substrate_sum",
        "error",
        sprintf("%s (%.2f%%) must be between 0%% and 100%%.", sc_nm, v)
      )
    }
  }
  s_tot <- sum(sub_vals[pop])
  if (abs(s_tot - 100.0) > 1.0) {
    .vpro_lmh25_acc_add(
      acc,
      pnum,
      "substrate_sum",
      "warning",
      sprintf("Surface substrates sum to %.2f%% across %d populated field(s); LMH25 requires 100%%.", vpro_round_ace(s_tot, 2L), sum(pop))
    )
  }
  invisible(NULL)
}

.vpro_audit_lmh25_humus <- function(acc, pnum, erow, h_df) {
  up_valid <- list()
  wet_valid <- list()
  upland_tot <- 0.0
  upland_h <- 0.0
  has_peaty <- FALSE
  peat_tot <- 0.0
  peat_u40 <- 0.0
  peat_of_u40 <- 0.0
  peat_om_u40 <- 0.0

  if (!is.null(h_df) && nrow(h_df) > 0L) {
    for (r in seq_len(nrow(h_df))) {
      hz_raw <- h_df[["Horizon"]][[r]]
      hz_chr <- ifelse(is.na(hz_raw), "", as.character(hz_raw))
      hz <- toupper(trimws(hz_chr))
      hz_base <- toupper(trimws(sub("^[0-9IVXivx ]+", "", trimws(hz_chr))))
      h_kind <- vpro_classify_humus_lmh25(hz_base)

      if ("vonPost" %in% names(h_df)) {
        vp <- suppressWarnings(as.double(h_df[["vonPost"]][[r]]))
        if (!is.na(vp) && is.finite(vp)) {
          if (vp < 1 || vp > 10) {
            .vpro_lmh25_acc_add(acc, pnum, "von_post", "error", sprintf("Horizon %s has vonPost = %g outside valid 1..10 scale.", hz, vp))
          } else if (startsWith(hz_base, "OF") && (vp < 1 || vp > 4)) {
            .vpro_lmh25_acc_add(acc, pnum, "von_post", "warning", sprintf("Fibric horizon %s has vonPost = %g (LMH25 Table 2.23 expects 1..4).", hz, vp))
          } else if (startsWith(hz_base, "OM") && (vp < 5 || vp > 6)) {
            .vpro_lmh25_acc_add(acc, pnum, "von_post", "warning", sprintf("Mesic peat horizon %s has vonPost = %g (LMH25 Table 2.23 expects 5..6).", hz, vp))
          } else if (startsWith(hz_base, "OH") && (vp < 7 || vp > 10)) {
            .vpro_lmh25_acc_add(acc, pnum, "von_post", "warning", sprintf("Humic peat horizon %s has vonPost = %g (LMH25 Table 2.23 expects 7..10).", hz, vp))
          }
        }
      }

      up_d <- suppressWarnings(as.double(h_df[["UpperDepth"]][[r]]))
      lo_d <- suppressWarnings(as.double(h_df[["LowerDepth"]][[r]]))
      if (is.na(up_d) || is.na(lo_d) || !is.finite(up_d) || !is.finite(lo_d)) {
        next
      }

      if (identical(h_kind, "upland")) {
        if (up_d <= lo_d || lo_d < 0 || up_d < 0) {
          .vpro_lmh25_acc_add(
            acc,
            pnum,
            "upland_depth_sign",
            "error",
            sprintf("Upland horizon %s (%.1f to %.1f cm) must have UpperDepth > LowerDepth >= 0.", hz, up_d, lo_d)
          )
        } else {
          up_valid[[length(up_valid) + 1L]] <- list(hz = hz, up = up_d, lo = lo_d)
          thick <- up_d - lo_d
          upland_tot <- upland_tot + thick
          if (startsWith(hz_base, "H")) upland_h <- upland_h + thick
        }
      } else if (identical(h_kind, "wetland")) {
        if (up_d < 0 || lo_d < 0 || up_d >= lo_d) {
          .vpro_lmh25_acc_add(
            acc,
            pnum,
            "downward_depth_sign",
            "error",
            sprintf("Wetland organic horizon %s (%.1f to %.1f cm) must have 0 <= UpperDepth < LowerDepth.", hz, up_d, lo_d)
          )
        } else {
          has_peaty <- TRUE
          wet_valid[[length(wet_valid) + 1L]] <- list(hz = hz, up = up_d, lo = lo_d)
          peat_tot <- peat_tot + (lo_d - up_d)
          t_s <- max(0.0, up_d)
          t_e <- min(40.0, lo_d)
          if (t_e > t_s) {
            sp <- t_e - t_s
            peat_u40 <- peat_u40 + sp
            if (startsWith(hz_base, "OF")) peat_of_u40 <- peat_of_u40 + sp
            if (startsWith(hz_base, "OM")) peat_om_u40 <- peat_om_u40 + sp
          }
        }
      }
    }
  }

  if (length(up_valid) > 0L && "HumusThickness" %in% names(erow)) {
    hdr_ht <- suppressWarnings(as.double(erow[["HumusThickness"]][[1L]]))
    if (!is.na(hdr_ht) && is.finite(hdr_ht)) {
      max_up <- max(vapply(up_valid, `[[`, numeric(1), "up"))
      min_lo <- min(vapply(up_valid, `[[`, numeric(1), "lo"))
      derived_ht <- vpro_round_ace(max_up - min_lo, 2L)
      diff_ht <- vpro_round_ace(hdr_ht - derived_ht, 2L)
      if (abs(diff_ht) > 2.0) {
        .vpro_lmh25_acc_add(
          acc,
          pnum,
          "humus_thickness",
          "warning",
          sprintf("Header HumusThickness (%.1f cm) differs from upland L/F/H horizon span (%.1f cm) by %+.1f cm.", hdr_ht, derived_ht, diff_ht)
        )
      }
    }
  }

  list(
    up_valid = up_valid,
    wet_valid = wet_valid,
    upland_tot = upland_tot,
    upland_h = upland_h,
    has_peaty = has_peaty,
    peat_tot = peat_tot,
    peat_u40 = peat_u40,
    peat_of_u40 = peat_of_u40,
    peat_om_u40 = peat_om_u40
  )
}

.vpro_audit_lmh25_mineral <- function(acc, pnum, m_df) {
  min_valid <- list()
  ah_depth <- 0.0
  ae_depth <- 0.0
  b_dark <- FALSE
  b_light <- FALSE
  has_gley <- FALSE
  min_gley_depth <- -1.0
  lithic_depth <- -1.0
  max_min_lower <- 0.0
  weighted_cf <- 0.0
  cf_weight <- 0.0
  dom_tex <- ""
  max_tex_thick <- 0.0
  has_turbation <- FALSE
  has_saline <- FALSE

  if (!is.null(m_df) && nrow(m_df) > 0L) {
    for (r in seq_len(nrow(m_df))) {
      mz_raw <- ifelse(is.na(m_df[["Horizon"]][[r]]), "", trimws(as.character(m_df[["Horizon"]][[r]])))
      mz <- toupper(mz_raw)
      mz_stripped <- trimws(sub("^[0-9IVXivx ]+", "", mz_raw))
      mz_base <- toupper(mz_stripped)
      mz_low <- tolower(mz_stripped)
      up_d <- suppressWarnings(as.double(m_df[["UpperDepth"]][[r]]))
      lo_d <- suppressWarnings(as.double(m_df[["LowerDepth"]][[r]]))

      if (grepl("g", mz_low, fixed = TRUE) || startsWith(mz_base, "W")) {
        has_gley <- TRUE
        if (!is.na(up_d) && is.finite(up_d) && (min_gley_depth < 0 || up_d < min_gley_depth)) {
          min_gley_depth <- up_d
        }
      }
      if (grepl("u", mz_low, fixed = TRUE) || (startsWith(mz_base, "A") && grepl("b", mz_low, fixed = TRUE))) {
        has_turbation <- TRUE
      }
      if (grepl("sa", mz_low, fixed = TRUE) || (startsWith(mz_base, "B") && grepl("n", mz_low, fixed = TRUE))) {
        has_saline <- TRUE
      }
      if ("MineralFormpH" %in% names(m_df)) {
        mph <- suppressWarnings(as.double(m_df[["MineralFormpH"]][[r]]))
        if (!is.na(mph) && is.finite(mph) && mph > 8.2) has_saline <- TRUE
      }
      if (startsWith(mz_base, "R") && !is.na(up_d) && is.finite(up_d)) {
        if (lithic_depth < 0 || up_d < lithic_depth) lithic_depth <- up_d
      }
      if (startsWith(mz_base, "B") && "Colour" %in% names(m_df)) {
        mval <- vpro_parse_munsell_value(m_df[["Colour"]][[r]])
        if (!is.na(mval)) {
          if (mval <= 3.0) b_dark <- TRUE
          if (mval >= 7.0) b_light <- TRUE
        }
      }

      if (is.na(up_d) || is.na(lo_d) || !is.finite(up_d) || !is.finite(lo_d)) {
        next
      }
      if (up_d < 0 || lo_d < 0 || up_d >= lo_d) {
        .vpro_lmh25_acc_add(
          acc,
          pnum,
          "downward_depth_sign",
          "error",
          sprintf("Mineral horizon %s (%.1f to %.1f cm) must have 0 <= UpperDepth < LowerDepth.", mz, up_d, lo_d)
        )
        next
      }

      min_valid[[length(min_valid) + 1L]] <- list(hz = mz, up = up_d, lo = lo_d)
      thick <- lo_d - up_d
      if (lo_d > max_min_lower) max_min_lower <- lo_d
      if (startsWith(mz_base, "AH") || startsWith(mz_base, "AP")) ah_depth <- ah_depth + thick
      if (startsWith(mz_base, "AE")) ae_depth <- ae_depth + thick

      if ("PercentCoarseFragsTotal" %in% names(m_df) && up_d < 100) {
        cf_val <- suppressWarnings(as.double(m_df[["PercentCoarseFragsTotal"]][[r]]))
        if (!is.na(cf_val) && is.finite(cf_val)) {
          weighted_cf <- weighted_cf + cf_val * thick
          cf_weight <- cf_weight + thick
        }
      }
      if ("Texture" %in% names(m_df)) {
        tx <- toupper(trimws(ifelse(is.na(m_df[["Texture"]][[r]]), "", as.character(m_df[["Texture"]][[r]]))))
        if (nzchar(tx) && thick > max_tex_thick) {
          max_tex_thick <- thick
          dom_tex <- tx
        }
      }
    }
  }

  list(
    min_valid = min_valid,
    ah_depth = ah_depth,
    ae_depth = ae_depth,
    b_dark = b_dark,
    b_light = b_light,
    has_gley = has_gley,
    min_gley_depth = min_gley_depth,
    lithic_depth = lithic_depth,
    max_min_lower = max_min_lower,
    weighted_cf = weighted_cf,
    cf_weight = cf_weight,
    dom_tex = dom_tex,
    has_turbation = has_turbation,
    has_saline = has_saline
  )
}

.vpro_audit_lmh25_contiguity <- function(acc, pnum, up_valid, wet_valid, min_valid) {
  if (length(up_valid) >= 2L) {
    ord_u <- order(-vapply(up_valid, `[[`, numeric(1), "up"))
    up_sorted <- up_valid[ord_u]
    for (k_ix in seq_len(length(up_sorted) - 1L)) {
      cur <- up_sorted[[k_ix]]
      nxt <- up_sorted[[k_ix + 1L]]
      diff_d <- cur$lo - nxt$up
      if (abs(diff_d) > 0.01) {
        kind_str <- if (diff_d > 0) "gap" else "overlap"
        .vpro_lmh25_acc_add(
          acc,
          pnum,
          "horizon_contiguity",
          "warning",
          sprintf("Upland humus contiguity %s between %s (LowerDepth %.1f cm) and %s (UpperDepth %.1f cm).", kind_str, cur$hz, cur$lo, nxt$hz, nxt$up)
        )
      }
    }
  }
  if (length(up_valid) >= 1L && length(min_valid) >= 1L) {
    min_lo_u <- min(vapply(up_valid, `[[`, numeric(1), "lo"))
    if (min_lo_u > 0.01) {
      .vpro_lmh25_acc_add(
        acc,
        pnum,
        "horizon_contiguity",
        "warning",
        sprintf("Lowest upland L/F/H horizon ends at %.1f cm instead of 0 cm mineral contact.", min_lo_u)
      )
    }
  }
  if (length(wet_valid) >= 2L) {
    ord_w <- order(vapply(wet_valid, `[[`, numeric(1), "up"))
    wet_sorted <- wet_valid[ord_w]
    for (k_ix in seq_len(length(wet_sorted) - 1L)) {
      cur <- wet_sorted[[k_ix]]
      nxt <- wet_sorted[[k_ix + 1L]]
      diff_d <- nxt$up - cur$lo
      if (abs(diff_d) > 0.01) {
        kind_str <- if (diff_d > 0) "gap" else "overlap"
        .vpro_lmh25_acc_add(
          acc,
          pnum,
          "horizon_contiguity",
          "warning",
          sprintf("Wetland organic contiguity %s between %s (LowerDepth %.1f cm) and %s (UpperDepth %.1f cm).", kind_str, cur$hz, cur$lo, nxt$hz, nxt$up)
        )
      }
    }
  }
  if (length(min_valid) >= 2L) {
    ord_m <- order(vapply(min_valid, `[[`, numeric(1), "up"))
    min_sorted <- min_valid[ord_m]
    for (k_ix in seq_len(length(min_sorted) - 1L)) {
      cur <- min_sorted[[k_ix]]
      nxt <- min_sorted[[k_ix + 1L]]
      diff_d <- nxt$up - cur$lo
      if (abs(diff_d) > 0.01) {
        kind_str <- if (diff_d > 0) "gap" else "overlap"
        .vpro_lmh25_acc_add(
          acc,
          pnum,
          "horizon_contiguity",
          "warning",
          sprintf("Mineral horizon contiguity %s between %s (LowerDepth %.1f cm) and %s (UpperDepth %.1f cm).", kind_str, cur$hz, cur$lo, nxt$hz, nxt$up)
        )
      }
    }
  }
  invisible(NULL)
}

.vpro_audit_lmh25_edatopic <- function(acc, pnum, erow, hum_res, min_res) {
  raw_smr <- if ("MoistureRegime" %in% names(erow) && !is.na(erow[["MoistureRegime"]][[1L]])) {
    trimws(as.character(erow[["MoistureRegime"]][[1L]]))
  } else {
    ""
  }
  raw_snr <- if ("NutrientRegime" %in% names(erow) && !is.na(erow[["NutrientRegime"]][[1L]])) {
    trimws(as.character(erow[["NutrientRegime"]][[1L]]))
  } else {
    ""
  }
  raw_drn <- if ("SoilDrainage" %in% names(erow) && !is.na(erow[["SoilDrainage"]][[1L]])) {
    tolower(trimws(as.character(erow[["SoilDrainage"]][[1L]])))
  } else {
    ""
  }

  smr_int <- vpro_parse_smr_int(raw_smr)
  snr_int <- vpro_parse_snr_int(raw_snr)

  if (nzchar(raw_smr) && (is.na(smr_int) || !grepl("^[0-8]([+-]|[-/][0-8])?$", raw_smr))) {
    if (is.na(smr_int) || suppressWarnings(!is.na(as.numeric(raw_smr)) && (as.numeric(raw_smr) < 0 || as.numeric(raw_smr) > 8))) {
      .vpro_lmh25_acc_add(
        acc,
        pnum,
        "smr_snr_keys",
        "error",
        sprintf("MoistureRegime '%s' is outside valid LMH25 rSMR classes 0..8.", raw_smr)
      )
      smr_int <- NA_integer_
    }
  }
  if (nzchar(raw_snr) && (is.na(snr_int) || !grepl("^[A-Fa-f]([+-]|[-/][A-Fa-f])?$", raw_snr))) {
    if (is.na(snr_int) || !grepl("^[A-Fa-f]", raw_snr)) {
      .vpro_lmh25_acc_add(
        acc,
        pnum,
        "smr_snr_keys",
        "error",
        sprintf("NutrientRegime '%s' is outside valid LMH25 rSNR classes A..F.", raw_snr)
      )
      snr_int <- NA_integer_
    }
  }

  if (!is.na(smr_int)) {
    if (smr_int >= 7L && raw_drn %in% c("1", "2", "x", "vr", "r", "w", "very rapidly", "rapidly", "well")) {
      .vpro_lmh25_acc_add(
        acc,
        pnum,
        "smr_snr_keys",
        "warning",
        sprintf("Subhydric/hydric MoistureRegime (%s) conflicts with xeric/rapid/well SoilDrainage ('%s').", raw_smr, raw_drn)
      )
    } else if (smr_int <= 1L && raw_drn %in% c("5", "6", "p", "v", "vp", "aq", "pa", "poorly", "very poorly")) {
      .vpro_lmh25_acc_add(
        acc,
        pnum,
        "smr_snr_keys",
        "warning",
        sprintf("Very xeric/xeric MoistureRegime (%s) conflicts with poor/very poor SoilDrainage ('%s').", raw_smr, raw_drn)
      )
    }
    if (hum_res$peat_tot >= 40.0 && smr_int <= 4L) {
      .vpro_lmh25_acc_add(
        acc,
        pnum,
        "smr_snr_keys",
        "warning",
        sprintf("Wetland Of/Om/Oh peat thickness is %.1f cm (>= 40 cm) but MoistureRegime is '%s' (<= 4).", hum_res$peat_tot, raw_smr)
      )
    }
  }

  keyed <- vpro_infer_lmh25_keys(
    erow,
    hum_res$has_peaty,
    hum_res$peat_tot,
    hum_res$peat_u40,
    hum_res$peat_of_u40,
    hum_res$peat_om_u40,
    hum_res$upland_tot,
    hum_res$upland_h,
    min_res$ah_depth,
    min_res$ae_depth,
    min_res$b_dark,
    min_res$b_light,
    min_res$has_gley,
    min_res$min_gley_depth,
    min_res$lithic_depth,
    min_res$max_min_lower,
    min_res$weighted_cf,
    min_res$cf_weight,
    min_res$dom_tex,
    min_res$has_turbation,
    min_res$has_saline
  )
  if (!is.na(smr_int) && !is.na(keyed$smr_class) && abs(smr_int - keyed$smr_class) >= 2L) {
    .vpro_lmh25_acc_add(
      acc,
      pnum,
      "smr_snr_keys",
      "warning",
      sprintf("Field MoistureRegime ('%s') diverges by %d classes from LMH25 Key 9.4 inference ('%s').", raw_smr, abs(smr_int - keyed$smr_class), keyed$smr_label)
    )
  }
  if (!is.na(snr_int) && !is.na(keyed$snr_class) && abs(snr_int - keyed$snr_class) >= 2L) {
    .vpro_lmh25_acc_add(
      acc,
      pnum,
      "smr_snr_keys",
      "warning",
      sprintf("Field NutrientRegime ('%s') diverges by %d classes from LMH25 Key 9.6 inference ('%s').", raw_snr, abs(snr_int - keyed$snr_class), keyed$snr_label)
    )
  }
  invisible(NULL)
}
