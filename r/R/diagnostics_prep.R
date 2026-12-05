# BEC Diagnostic Synthesis: Shared S3 Registration & Vegetation Prep ---------

.vpro_s3_state <- new.env(parent = emptyenv())

.vpro_register_wave2b_s3 <- function() {
  if (isTRUE(.vpro_s3_state$registered)) {
    return(invisible(NULL))
  }
  pkg_env <- topenv()
  reg_one <- function(gen_pkg, gen_name, cls) {
    fn_name <- paste0(gen_name, ".", cls)
    if (!exists(fn_name, envir = pkg_env, mode = "function", inherits = FALSE)) {
      return(invisible(NULL))
    }
    gen_env <- asNamespace(gen_pkg)
    s3_tbl <- gen_env[[".__S3MethodsTable__."]]
    if (is.environment(s3_tbl) && !exists(fn_name, envir = s3_tbl, inherits = FALSE)) {
      base::registerS3method(gen_name, cls, get(fn_name, envir = pkg_env), envir = gen_env)
    }
    invisible(NULL)
  }

  reg_one("base", "print", "vpro_diagnostics")
  reg_one("base", "summary", "vpro_diagnostics")
  reg_one("tibble", "as_tibble", "vpro_diagnostics")

  reg_one("base", "print", "vpro_pairwise")
  reg_one("tibble", "as_tibble", "vpro_pairwise")

  reg_one("base", "print", "vpro_outliers")
  reg_one("tibble", "as_tibble", "vpro_outliers")

  reg_one("base", "print", "vpro_profile_rule")
  reg_one("base", "print", "vpro_profile_result")
  reg_one("tibble", "as_tibble", "vpro_profile_result")

  reg_one("base", "print", "vpro_summary_veg")
  reg_one("tibble", "as_tibble", "vpro_summary_veg")

  reg_one("base", "print", "vpro_summary_env")
  reg_one("tibble", "as_tibble", "vpro_summary_env")

  .vpro_s3_state$registered <- TRUE
  invisible(NULL)
}

.vpro_lifeform_catalog <- function(code) {
  lf <- suppressWarnings(as.integer(code))
  n <- length(lf)
  lf_name <- rep("Unclassified", n)
  stratum <- rep("Unclassified", n)

  map_name <- c(
    "1" = "Conifer Tree",
    "2" = "Deciduous Tree",
    "3" = "Evergreen Shrub",
    "4" = "Deciduous Shrub",
    "5" = "Fern",
    "6" = "Graminoid",
    "7" = "Forb",
    "8" = "Parasitic",
    "9" = "Moss",
    "10" = "Liverwort",
    "11" = "Lichen",
    "12" = "Dwarf Woody Plant",
    "13" = "Macro Algae"
  )
  map_stratum <- c(
    "1" = "Tree",
    "2" = "Tree",
    "3" = "Shrub",
    "4" = "Shrub",
    "5" = "Herb",
    "6" = "Herb",
    "7" = "Herb",
    "8" = "Herb",
    "9" = "Moss",
    "10" = "Moss",
    "11" = "Moss",
    "12" = "Shrub",
    "13" = "Moss"
  )

  ok <- !is.na(lf)
  if (any(ok)) {
    keys <- as.character(lf[ok])
    known <- keys %in% names(map_name)
    if (any(known)) {
      lf_name[ok][known] <- unname(map_name[keys[known]])
      stratum[ok][known] <- unname(map_stratum[keys[known]])
    }
    if (any(!known)) {
      lf_name[ok][!known] <- paste0("Lifeform ", keys[!known])
    }
  }
  list(lifeform_name = lf_name, stratum_group = stratum)
}

.vpro_stratum_rank <- function(stratum) {
  ranks <- c("Tree" = 1L, "Shrub" = 2L, "Herb" = 3L, "Moss" = 4L, "Unclassified" = 5L)
  out <- unname(ranks[as.character(stratum)])
  out[is.na(out)] <- 5L
  out
}

.vpro_order_units <- function(units) {
  u <- unique(as.character(units[!is.na(units) & nzchar(trimws(units))]))
  if (length(u) <= 1L) {
    return(u)
  }
  u[order(tolower(u), u, method = "radix")]
}

.vpro_apply_hierarchy_breaks <- function(ws, su_df) {
  if (nrow(su_df) == 0L || is.null(ws$hierarchy)) {
    return(list(su = su_df, applied = FALSE))
  }
  hier <- vpro_hierarchy(ws, as = "both")
  if (nrow(hier$nodes) == 0L || !any(hier$nodes$IsBreakpoint, na.rm = TRUE)) {
    return(list(su = su_df, applied = FALSE))
  }

  # Map every hierarchy node (leaf or interior) to its lowest `~` breakpoint ancestor
  nodes <- hier$nodes
  id_chr <- as.character(nodes$ID)
  par_chr <- ifelse(is.na(nodes$Parent), NA_character_, as.character(nodes$Parent))
  idx_by_id <- stats::setNames(seq_along(id_chr), id_chr)

  node_brk <- rep(NA_character_, nrow(nodes))
  for (i in seq_len(nrow(nodes))) {
    chain <- integer()
    cur <- i
    seen <- integer()
    while (!is.na(cur) && !(cur %in% seen)) {
      chain <- c(cur, chain)
      seen <- c(seen, cur)
      p_id <- par_chr[[cur]]
      if (is.na(p_id) || !(p_id %in% names(idx_by_id))) {
        break
      }
      nxt <- idx_by_id[[p_id]]
      if (identical(nxt, cur)) {
        break
      }
      cur <- nxt
    }
    brk <- NA_character_
    for (ci in chain) {
      if (isTRUE(nodes$IsBreakpoint[[ci]])) {
        brk <- nodes$CleanName[[ci]]
      }
    }
    node_brk[[i]] <- brk
  }

  # Match exact CleanName, raw Name, and whitespace-normalized names
  norm_key <- function(x) tolower(trimws(as.character(x)))
  compact_key <- function(x) tolower(gsub("[[:space:]]+", "", as.character(x)))

  brk_by_clean <- stats::setNames(node_brk, norm_key(nodes$CleanName))
  brk_by_raw <- stats::setNames(node_brk, norm_key(nodes$Name))
  brk_by_compact <- stats::setNames(node_brk, compact_key(nodes$CleanName))

  su_keys <- norm_key(su_df$SiteUnit)
  mapped <- unname(brk_by_clean[su_keys])
  miss <- is.na(mapped)
  if (any(miss)) {
    mapped[miss] <- unname(brk_by_raw[su_keys[miss]])
  }
  miss2 <- is.na(mapped)
  if (any(miss2)) {
    mapped[miss2] <- unname(brk_by_compact[compact_key(su_df$SiteUnit[miss2])])
  }

  keep <- !is.na(mapped) & nzchar(mapped)
  rolled <- tibble::tibble(
    PlotNumber = as.character(su_df$PlotNumber[keep]),
    SiteUnit = as.character(mapped[keep])
  )
  rolled <- rolled[!duplicated(paste0(rolled$PlotNumber, "\r", rolled$SiteUnit)), , drop = FALSE]
  list(su = rolled, applied = TRUE)
}

.vpro_resolve_classified_plots <- function(
  ws,
  exclude_modifiers = TRUE,
  hierarchy_breaks = FALSE
) {
  env_df <- vpro_env(ws, scope = "project", include_admin = TRUE, exclude_modifiers = FALSE)
  if (nrow(env_df) == 0L) {
    return(list(
      su = tibble::tibble(PlotNumber = character(), SiteUnit = character()),
      env = env_df,
      units = character(),
      breaks_applied = FALSE
    ))
  }

  if (!is.null(ws$su)) {
    su_raw <- vpro_site_units(ws, exclude_modifiers = FALSE)
    su_raw <- su_raw[su_raw$PlotNumber %in% env_df$PlotNumber, , drop = FALSE]
  } else if ("UserSiteUnit" %in% names(env_df)) {
    usu <- trimws(ifelse(is.na(env_df$UserSiteUnit), "", as.character(env_df$UserSiteUnit)))
    ok <- nzchar(usu)
    su_raw <- tibble::tibble(
      PlotNumber = as.character(env_df$PlotNumber[ok]),
      SiteUnit = usu[ok]
    )
  } else {
    su_raw <- tibble::tibble(PlotNumber = character(), SiteUnit = character())
  }

  if (nrow(su_raw) > 0L) {
    su_raw$SiteUnit <- trimws(as.character(su_raw$SiteUnit))
    su_raw <- su_raw[!is.na(su_raw$SiteUnit) & nzchar(su_raw$SiteUnit), , drop = FALSE]
  }
  if (isTRUE(exclude_modifiers) && nrow(su_raw) > 0L) {
    su_raw <- su_raw[!vpro_is_modifier_unit(su_raw$SiteUnit), , drop = FALSE]
  }

  breaks_applied <- FALSE
  if (isTRUE(hierarchy_breaks) && nrow(su_raw) > 0L) {
    hb <- .vpro_apply_hierarchy_breaks(ws, su_raw)
    su_raw <- hb$su
    breaks_applied <- hb$applied
  }

  units <- .vpro_order_units(su_raw$SiteUnit)
  env_sub <- env_df[match(su_raw$PlotNumber, env_df$PlotNumber), , drop = FALSE]
  if (nrow(env_sub) > 0L) {
    env_sub$SiteUnit <- su_raw$SiteUnit
  }

  list(
    su = su_raw,
    env = tibble::as_tibble(env_sub),
    units = units,
    breaks_applied = breaks_applied
  )
}

.vpro_extract_plot_species_veg <- function(
  ws,
  plot_numbers,
  lump = TRUE,
  resolve_synonyms = FALSE,
  cover_precedence = c("sublayer_sum", "strata_totals")
) {
  cover_precedence <- match.arg(cover_precedence)
  empty <- tibble::tibble(
    PlotNumber = character(),
    Species = character(),
    Cover = numeric()
  )
  plot_numbers <- unique(as.character(plot_numbers[!is.na(plot_numbers) & nzchar(plot_numbers)]))
  if (length(plot_numbers) == 0L) {
    return(empty)
  }

  dbc <- vpro_sqlite_ro(ws$project_path)
  on.exit(DBI::dbDisconnect(dbc), add = TRUE)

  veg_tbl <- paste0(ws$project, "_Veg")
  veg_fields <- DBI::dbListFields(dbc, veg_tbl)
  all_layer_cols <- c(
    "Cover1",
    "Cover2",
    "Cover3",
    "TotalA",
    "Cover4",
    "Cover5",
    "Cover5a",
    "Cover5b",
    "Cover5c",
    "TotalB",
    "Cover6",
    "Cover7",
    "Cover8",
    "Cover9",
    "Cover10"
  )
  present_cols <- intersect(all_layer_cols, veg_fields)
  if (length(present_cols) == 0L) {
    return(empty)
  }

  sel_cols <- paste(
    c(
      'CAST("PlotNumber" AS TEXT) AS "PlotNumber"',
      'UPPER(TRIM(CAST("Species" AS TEXT))) AS "Species"',
      vapply(
        present_cols,
        function(col) paste0("CAST(", vpro_quote_ident(col), " AS REAL) AS ", vpro_quote_ident(col)),
        character(1)
      )
    ),
    collapse = ", "
  )

  raw_df <- vpro_query_scoped_plots(
    dbc,
    vpro_quote_ident(veg_tbl),
    plot_numbers,
    select_cols = sel_cols,
    where_extra = '"Species" IS NOT NULL AND TRIM(CAST("Species" AS TEXT)) <> \'\''
  )
  if (nrow(raw_df) == 0L) {
    return(empty)
  }

  dt <- data.table::as.data.table(raw_df)
  data.table::set(dt, j = "PlotNumber", value = as.character(dt[["PlotNumber"]]))
  data.table::set(dt, j = "Species", value = toupper(trimws(as.character(dt[["Species"]]))))

  for (cc in present_cols) {
    v <- vpro_narrow_float32(as.numeric(dt[[cc]]))
    v[!is.na(v) & v < 0] <- NA_real_
    data.table::set(dt, j = cc, value = v)
  }

  # Stratum A/B cover precedence (matching Go diagnostics/synthesis_compute.go):
  # - "sublayer_sum" (MakeDiagnosticData default): use Cover1..3 when any sublayer is populated, else TotalA
  # - "strata_totals" (BuildStrataTable): TotalA when populated (>0 emits uncapped; 0 suppresses A),
  #   otherwise sum Cover1..3 with nulls as zero and cap fallback sum at 99% into Stratum A.
  sub_a <- intersect(c("Cover1", "Cover2", "Cover3"), present_cols)
  sub_b <- intersect(c("Cover4", "Cover5", "Cover5a", "Cover5b", "Cover5c"), present_cols)
  active_cols <- present_cols

  if (identical(cover_precedence, "sublayer_sum")) {
    if ("TotalA" %in% present_cols && length(sub_a) > 0L) {
      has_sub_a <- rowSums(!is.na(as.matrix(dt[, sub_a, with = FALSE]))) > 0L
      ta <- dt[["TotalA"]]
      ta[has_sub_a] <- NA_real_
      data.table::set(dt, j = "TotalA", value = ta)
    }
    if ("TotalB" %in% present_cols && length(sub_b) > 0L) {
      has_sub_b <- rowSums(!is.na(as.matrix(dt[, sub_b, with = FALSE]))) > 0L
      tb <- dt[["TotalB"]]
      tb[has_sub_b] <- NA_real_
      data.table::set(dt, j = "TotalB", value = tb)
    }
  } else {
    sum_sub_cap99 <- function(cols) {
      if (length(cols) == 0L) return(rep(NA_real_, nrow(dt)))
      mat <- as.matrix(dt[, cols, with = FALSE])
      mat[is.na(mat)] <- 0.0
      s <- pmin(rowSums(mat), 99.0)
      ifelse(s > 0, s, NA_real_)
    }
    fb_a <- sum_sub_cap99(sub_a)
    ta <- if ("TotalA" %in% present_cols) dt[["TotalA"]] else rep(NA_real_, nrow(dt))
    eff_ta <- ifelse(!is.na(ta), ifelse(ta > 0, ta, NA_real_), fb_a)
    data.table::set(dt, j = "TotalA", value = eff_ta)

    fb_b <- sum_sub_cap99(sub_b)
    tb <- if ("TotalB" %in% present_cols) dt[["TotalB"]] else rep(NA_real_, nrow(dt))
    eff_tb <- ifelse(!is.na(tb), ifelse(tb > 0, tb, NA_real_), fb_b)
    data.table::set(dt, j = "TotalB", value = eff_tb)

    active_cols <- unique(c(setdiff(present_cols, c(sub_a, sub_b)), "TotalA", "TotalB"))
  }

  # Resolve optional species lump mapping & synonyms
  lump_tbl <- vpro_lump_map(ws, lump = lump)
  syn_map <- if (isTRUE(resolve_synonyms)) vpro_synonym_map(ws) else character()
  lmap <- .vpro_expand_lump_map(lump_tbl, syn_map)

  was_mapped <- rep(FALSE, nrow(dt))
  if (length(lmap) > 0L) {
    m1 <- lmap[dt[["Species"]]]
    hit1 <- !is.na(m1) & m1 != dt[["Species"]]
    if (any(hit1)) {
      spp_new <- dt[["Species"]]
      spp_new[hit1] <- unname(m1[hit1])
      data.table::set(dt, j = "Species", value = spp_new)
      was_mapped[hit1] <- TRUE
    }
  }
  if (length(syn_map) > 0L) {
    ms <- syn_map[dt[["Species"]]]
    hits <- !is.na(ms) & ms != dt[["Species"]]
    if (any(hits)) {
      spp_new <- dt[["Species"]]
      spp_new[hits] <- unname(ms[hits])
      data.table::set(dt, j = "Species", value = spp_new)
    }
  }
  if (length(lmap) > 0L) {
    m2 <- lmap[dt[["Species"]]]
    hit2 <- !is.na(m2) & m2 != dt[["Species"]]
    if (any(hit2)) {
      spp_new <- dt[["Species"]]
      spp_new[hit2] <- unname(m2[hit2])
      data.table::set(dt, j = "Species", value = spp_new)
      was_mapped[hit2] <- TRUE
    }
  }

  # Unpivot populated layer observations and fold per (PlotNumber, Layer, Species)
  # applying the 99% cap to lumped (AnyMapped) or multi-row folded (N > 1L) cells (ENG-R-007)
  layer_parts <- lapply(seq_along(active_cols), function(idx) {
    cc <- active_cols[[idx]]
    vals <- dt[[cc]]
    ok <- !is.na(vals) & vals >= 0
    if (!any(ok)) {
      return(NULL)
    }
    data.table::data.table(
      PlotNumber = dt[["PlotNumber"]][ok],
      LayerID = rep(idx, sum(ok)),
      Species = dt[["Species"]][ok],
      Cover = vals[ok],
      Mapped = was_mapped[ok]
    )
  })
  long_dt <- data.table::rbindlist(Filter(Negate(is.null), layer_parts))
  if (nrow(long_dt) == 0L) {
    return(empty)
  }

  folded <- long_dt[,
    list(
      Cover = sum(get("Cover")),
      N = .N,
      AnyMapped = any(get("Mapped"))
    ),
    by = c("PlotNumber", "LayerID", "Species")
  ]

  cov_vec <- folded[["Cover"]]
  cap_mask <- (folded[["AnyMapped"]] | folded[["N"]] > 1L) & cov_vec > 99.0
  if (any(cap_mask)) {
    cov_vec[cap_mask] <- 99.0
    data.table::set(folded, j = "Cover", value = cov_vec)
  }

  plot_spp <- folded[, list(Cover = sum(get("Cover"))), by = c("PlotNumber", "Species")]
  data.table::setorderv(plot_spp, c("PlotNumber", "Species"))
  tibble::as_tibble(plot_spp)
}
