# VP08 Text, Cover & Numeric Bounds Checking ---------------------------------

.vpro_bounds_acc_new <- function() {
  acc <- new.env(parent = emptyenv())
  acc$n <- 0L
  acc$tbl <- list()
  acc$plot <- list()
  acc$field <- list()
  acc$val <- list()
  acc$rule <- list()
  acc
}

.vpro_bounds_acc_add <- function(acc, tbl, plot, fld, val, rule) {
  k <- acc$n + 1L
  acc$n <- k
  acc$tbl[[k]] <- as.character(tbl)
  acc$plot[[k]] <- as.character(plot)
  acc$field[[k]] <- as.character(fld)
  acc$val[[k]] <- as.character(val)
  acc$rule[[k]] <- as.character(rule)
  invisible(NULL)
}

.vpro_bounds_acc_tibble <- function(acc) {
  if (acc$n == 0L) {
    return(tibble::tibble(
      table = character(),
      PlotNumber = character(),
      field = character(),
      value = character(),
      rule = character()
    ))
  }
  tibble::tibble(
    table = as.character(unlist(acc$tbl, use.names = FALSE)),
    PlotNumber = as.character(unlist(acc$plot, use.names = FALSE)),
    field = as.character(unlist(acc$field, use.names = FALSE)),
    value = as.character(unlist(acc$val, use.names = FALSE)),
    rule = as.character(unlist(acc$rule, use.names = FALSE))
  )
}

.vpro_su_filter_bounds <- function(df, su_plots, use_su, pcol = "PlotNumber") {
  if (!use_su || nrow(df) == 0L) {
    return(df)
  }
  p <- as.character(df[[pcol]])
  df[!is.na(p) & (p %in% su_plots), , drop = FALSE]
}

.vpro_check_vp08_text_bounds <- function(acc, dbc, project, su_plots, use_su) {
  text_rules <- list(
    Env = list(
      plot_col = "PlotNumber",
      limits = c(
        PlotNumber = 7L,
        FieldNumber = 50L,
        ProjectID = 30L,
        Zone = 4L,
        SubZone = 8L,
        SiteSeries = 5L,
        Ecosection = 3L,
        NtsMapSheet = 8L
      )
    ),
    Admin = list(plot_col = "Plot", limits = c(Plot = 7L, PlotType = 10L)),
    Veg = list(
      plot_col = "PlotNumber",
      limits = c(
        PlotNumber = 7L,
        Species = 8L,
        Layer = 2L,
        Collected = 1L
      )
    ),
    Humus = list(plot_col = "PlotNumber", limits = c(PlotNumber = 7L, Horizon = 8L)),
    Mineral = list(
      plot_col = "PlotNumber",
      limits = c(
        PlotNumber = 7L,
        Horizon = 8L,
        Texture = 4L,
        Colour = 14L
      )
    )
  )

  for (sfx in names(text_rules)) {
    phys_tbl <- paste0(project, "_", sfx)
    if (!DBI::dbExistsTable(dbc, phys_tbl)) {
      next
    }
    flds <- DBI::dbListFields(dbc, phys_tbl)
    spec <- text_rules[[sfx]]
    pcol <- spec$plot_col
    check_cols <- names(spec$limits)[names(spec$limits) %in% flds]
    if (!(pcol %in% flds) || length(check_cols) == 0L) {
      next
    }

    sel_parts <- c(
      paste0('CAST(', vpro_quote_ident(pcol), ' AS TEXT) AS "__plot__"'),
      vapply(
        check_cols,
        function(cc) paste0('CAST(', vpro_quote_ident(cc), ' AS TEXT) AS ', vpro_quote_ident(cc)),
        character(1)
      )
    )
    df <- DBI::dbGetQuery(dbc, paste0("SELECT ", paste(sel_parts, collapse = ", "), " FROM ", vpro_quote_ident(phys_tbl)))
    df <- .vpro_su_filter_bounds(df, su_plots, use_su, "__plot__")
    if (nrow(df) == 0L) {
      next
    }
    pvec <- ifelse(is.na(df[["__plot__"]]), "", as.character(df[["__plot__"]]))

    for (cc in check_cols) {
      lim <- spec$limits[[cc]]
      raw_v <- df[[cc]]
      nn <- !is.na(raw_v)
      if (!any(nn)) {
        next
      }
      u16 <- vpro_utf16_len(as.character(raw_v[nn]))
      bad <- is.na(u16) | (u16 > lim)
      if (any(bad)) {
        bad_idx <- which(nn)[bad]
        bad_u16 <- u16[bad]
        for (k in seq_along(bad_idx)) {
          bi <- bad_idx[[k]]
          .vpro_bounds_acc_add(
            acc,
            sfx,
            pvec[[bi]],
            cc,
            raw_v[[bi]],
            if (is.na(bad_u16[[k]])) "Invalid or unsupported text characters" else sprintf("Exceeds %d-character limit", lim)
          )
        }
      }
    }
  }
  invisible(NULL)
}

.vpro_check_vp08_cover_bounds <- function(acc, dbc, project, su_plots, use_su) {
  cover_specs <- list(
    Veg = list(
      plot_col = "PlotNumber",
      cols = c(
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
    ),
    Env = list(
      plot_col = "PlotNumber",
      cols = c("StrataCoverTree", "StrataCoverShrub", "StrataCoverHerb", "StrataCoverMoss")
    ),
    Admin = list(plot_col = "Plot", cols = c("StrataCoverTotal"))
  )

  for (sfx in names(cover_specs)) {
    phys_tbl <- paste0(project, "_", sfx)
    if (!DBI::dbExistsTable(dbc, phys_tbl)) {
      next
    }
    flds <- DBI::dbListFields(dbc, phys_tbl)
    spec <- cover_specs[[sfx]]
    pcol <- spec$plot_col
    check_cols <- intersect(spec$cols, flds)
    if (!(pcol %in% flds) || length(check_cols) == 0L) {
      next
    }

    sel_parts <- c(
      paste0('CAST(', vpro_quote_ident(pcol), ' AS TEXT) AS "__plot__"'),
      vapply(
        check_cols,
        function(cc) {
          paste0('CAST(', vpro_quote_ident(cc), ' AS TEXT) AS ', vpro_quote_ident(paste0("__txt_", cc)), ', ', vpro_quote_ident(cc), ' AS ', vpro_quote_ident(cc))
        },
        character(1)
      )
    )
    df <- DBI::dbGetQuery(dbc, paste0("SELECT ", paste(sel_parts, collapse = ", "), " FROM ", vpro_quote_ident(phys_tbl)))
    df <- .vpro_su_filter_bounds(df, su_plots, use_su, "__plot__")
    if (nrow(df) == 0L) {
      next
    }
    pvec <- ifelse(is.na(df[["__plot__"]]), "", as.character(df[["__plot__"]]))

    for (cc in check_cols) {
      raw_v <- df[[cc]]
      nn <- !is.na(raw_v) & !(is.character(raw_v) & !nzchar(trimws(as.character(raw_v))))
      if (!any(nn)) {
        next
      }
      num_v <- suppressWarnings(as.double(raw_v[nn]))
      f32_v <- vpro_narrow_float32(num_v)
      bad <- is.na(f32_v) | !is.finite(f32_v) | f32_v < 0 | f32_v >= 100
      if (any(bad)) {
        bad_idx <- which(nn)[bad]
        txt_col <- paste0("__txt_", cc)
        for (bi in bad_idx) {
          .vpro_bounds_acc_add(acc, sfx, pvec[[bi]], cc, df[[txt_col]][[bi]], "Cover must be >= 0 and under 100%")
        }
      }
    }
  }
  invisible(NULL)
}

.vpro_check_vp08_numeric_bounds <- function(acc, dbc, project, su_plots, use_su) {
  env_tbl <- paste0(project, "_Env")
  if (DBI::dbExistsTable(dbc, env_tbl)) {
    eflds <- DBI::dbListFields(dbc, env_tbl)
    num_want <- intersect(c("Latitude", "Longitude", "Aspect", "SlopeGradient"), eflds)
    if ("PlotNumber" %in% eflds && length(num_want) > 0L) {
      sel <- c('CAST("PlotNumber" AS TEXT) AS "__plot__"', vpro_quote_ident(num_want))
      edf <- DBI::dbGetQuery(dbc, paste0("SELECT ", paste(sel, collapse = ", "), " FROM ", vpro_quote_ident(env_tbl)))
      edf <- .vpro_su_filter_bounds(edf, su_plots, use_su, "__plot__")
      if (nrow(edf) > 0L) {
        pvec <- ifelse(is.na(edf[["__plot__"]]), "", as.character(edf[["__plot__"]]))
        if ("Latitude" %in% num_want) {
          lat <- suppressWarnings(as.double(edf[["Latitude"]]))
          bad <- !is.na(edf[["Latitude"]]) & (is.na(lat) | lat < -90 | lat > 90)
          for (bi in which(bad)) {
            .vpro_bounds_acc_add(acc, "Env", pvec[[bi]], "Latitude", edf[["Latitude"]][[bi]], "Latitude must be between -90 and 90")
          }
        }
        if ("Longitude" %in% num_want) {
          lon <- suppressWarnings(as.double(edf[["Longitude"]]))
          bad <- !is.na(edf[["Longitude"]]) & (is.na(lon) | lon < -180 | lon > 180)
          for (bi in which(bad)) {
            .vpro_bounds_acc_add(acc, "Env", pvec[[bi]], "Longitude", edf[["Longitude"]][[bi]], "Longitude must be between -180 and 180")
          }
        }
        if ("Aspect" %in% num_want) {
          asp <- suppressWarnings(as.double(edf[["Aspect"]]))
          bad <- !is.na(edf[["Aspect"]]) & (is.na(asp) | asp != floor(asp) | (asp != 999 & (asp < 0 | asp > 359)))
          for (bi in which(bad)) {
            .vpro_bounds_acc_add(acc, "Env", pvec[[bi]], "Aspect", edf[["Aspect"]][[bi]], "Aspect must be 0..359 or 999 (level)")
          }
        }
        if ("SlopeGradient" %in% num_want) {
          slp <- suppressWarnings(as.double(edf[["SlopeGradient"]]))
          bad <- !is.na(edf[["SlopeGradient"]]) & (is.na(slp) | slp < 0)
          for (bi in which(bad)) {
            .vpro_bounds_acc_add(acc, "Env", pvec[[bi]], "SlopeGradient", edf[["SlopeGradient"]][[bi]], "SlopeGradient must be >= 0")
          }
        }
      }
    }
  }

  adm_tbl <- paste0(project, "_Admin")
  if (DBI::dbExistsTable(dbc, adm_tbl)) {
    aflds <- DBI::dbListFields(dbc, adm_tbl)
    if (all(c("Plot", "StartDate") %in% aflds)) {
      adf <- DBI::dbGetQuery(
        dbc,
        paste0('SELECT CAST("Plot" AS TEXT) AS "__plot__", typeof("StartDate") AS "__sd_t__", "StartDate" FROM ', vpro_quote_ident(adm_tbl), ' WHERE "StartDate" IS NOT NULL')
      )
      adf <- .vpro_su_filter_bounds(adf, su_plots, use_su, "__plot__")
      if (nrow(adf) > 0L) {
        pvec <- ifelse(is.na(adf[["__plot__"]]), "", as.character(adf[["__plot__"]]))
        sd_num <- suppressWarnings(as.double(adf[["StartDate"]]))
        bad <- adf[["__sd_t__"]] != "integer" | is.na(sd_num) | sd_num < 1900 | sd_num > 2500
        for (bi in which(bad)) {
          .vpro_bounds_acc_add(acc, "Admin", pvec[[bi]], "StartDate", adf[["StartDate"]][[bi]], "StartDate must be between 1900 and 2500")
        }
      }
    }
  }
  invisible(NULL)
}

.vpro_check_vp08_bounds <- function(dbc, project, su_plots, use_su) {
  acc <- .vpro_bounds_acc_new()
  .vpro_check_vp08_text_bounds(acc, dbc, project, su_plots, use_su)
  .vpro_check_vp08_cover_bounds(acc, dbc, project, su_plots, use_su)
  .vpro_check_vp08_numeric_bounds(acc, dbc, project, su_plots, use_su)
  .vpro_bounds_acc_tibble(acc)
}
