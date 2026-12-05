# PostgreSQL & Cloud HTTPS BECMaster Staging Submission Inspection -----------

.vpro_staging_inspect_cloud <- function(pg, sub_id) {
  resp <- vpro_cloud_request_auth(
    pg = pg,
    method = "GET",
    path = paste0("/api/cloud/v1/staging/submissions/", sub_id),
    action = "Inspect cloud staging submission",
    simplify_vector = FALSE
  )
  summary_tbl <- vpro_format_staging_queue_df(
    .vpro_cloud_staging_summary_list_to_df(if (is.list(resp$summary)) list(resp$summary) else list())
  )
  comp_parsed <- if (is.list(resp$complianceReport)) {
    resp$complianceReport
  } else if (is.character(resp$complianceReport) && nzchar(trimws(resp$complianceReport))) {
    tryCatch(jsonlite::fromJSON(resp$complianceReport, simplifyVector = TRUE), error = function(e) list())
  } else {
    list()
  }

  extr_chr <- function(rec, k) vpro_auth_scalar_chr(rec[[k]], NA_character_)
  extr_int <- function(rec, k) {
    v <- rec[[k]]
    if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) NA_integer_ else suppressWarnings(as.integer(v[[1L]]))
  }
  extr_num <- function(rec, k) {
    v <- rec[[k]]
    if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) NA_real_ else suppressWarnings(as.double(v[[1L]]))
  }
  json_chr_or_empty <- function(v) {
    if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) "" else as.character(v[[1L]])
  }

  sp_list <- if (is.list(resp$userSpeciesManifest) && is.list(resp$userSpeciesManifest$species)) {
    resp$userSpeciesManifest$species
  } else {
    list()
  }
  user_species_tbl <- if (length(sp_list) == 0L) {
    tibble::tibble(
      Code = character(),
      ScientificName = character(),
      LifeForm = integer(),
      EnglishName = character(),
      Report = numeric(),
      SppNumber = integer(),
      Codetype = character()
    )
  } else {
    tibble::tibble(
      Code = vapply(sp_list, extr_chr, character(1L), "code"),
      ScientificName = vapply(sp_list, extr_chr, character(1L), "scientificName"),
      LifeForm = vapply(sp_list, extr_int, integer(1L), "lifeForm"),
      EnglishName = vapply(sp_list, extr_chr, character(1L), "englishName"),
      Report = vapply(sp_list, extr_num, numeric(1L), "report"),
      SppNumber = vapply(sp_list, extr_int, integer(1L), "sppNumber"),
      Codetype = vapply(sp_list, extr_chr, character(1L), "codetype")
    )
  }

  diff_list <- if (is.list(resp$provisionalSpeciesDiffs)) resp$provisionalSpeciesDiffs else list()
  prov_diffs_tbl <- if (length(diff_list) == 0L) {
    tibble::tibble(
      Code = character(),
      ScientificName = character(),
      LifeForm = integer(),
      status = character(),
      official_code = character(),
      official_scientific = character()
    )
  } else {
    tibble::tibble(
      Code = vapply(diff_list, extr_chr, character(1L), "code"),
      ScientificName = vapply(diff_list, extr_chr, character(1L), "scientificName"),
      LifeForm = vapply(diff_list, extr_int, integer(1L), "lifeForm"),
      status = vapply(diff_list, extr_chr, character(1L), "status"),
      official_code = vapply(diff_list, extr_chr, character(1L), "officialCode"),
      official_scientific = vapply(diff_list, extr_chr, character(1L), "officialScientific")
    )
  }

  lump_list <- if (is.list(resp$lumpRows)) resp$lumpRows else list()
  lump_tbl <- if (length(lump_list) == 0L) {
    tibble::tibble(LumpCode = character(), SppCode = character(), Use = logical())
  } else {
    tibble::tibble(
      LumpCode = vapply(lump_list, function(r) json_chr_or_empty(r$lumpCode), character(1L)),
      SppCode = vapply(lump_list, function(r) json_chr_or_empty(r$sppCode), character(1L)),
      Use = vapply(lump_list, function(r) isTRUE(vpro_access_to_logical(r$use)), logical(1L))
    )
  }

  su_list <- if (is.list(resp$suRows)) resp$suRows else list()
  su_tbl <- if (length(su_list) == 0L) {
    tibble::tibble(PlotNumber = character(), SiteUnit = character())
  } else {
    tibble::tibble(
      PlotNumber = vapply(su_list, function(r) json_chr_or_empty(r$plotNumber), character(1L)),
      SiteUnit = vapply(su_list, extr_chr, character(1L), "siteUnit")
    )
  }

  list(
    summary = summary_tbl,
    compliance_report = comp_parsed,
    user_species = user_species_tbl,
    provisional_diffs = prov_diffs_tbl,
    lump = lump_tbl,
    su = su_tbl
  )
}

#' Inspect a staging submission's compliance report and provisional species
#'
#' Retrieves full header metadata, parsed `compliance_report`, packaged personal
#' species (`user_species_manifest`), `<Project>_Lump` mappings, and `*_SU`
#' assignments for `submission_id`, comparing each personal species against
#' `standards.usys_all_specs` (`"matches_official"` on `UPPER("Code")`,
#' `"matches_synonym"` on `UPPER("OldCode")`, or `"new_provisional"`).
#'
#' @param pg A `vpro_pg_conn` handle from [vpro_master_connect()].
#' @param submission_id Staging submission ID string.
#' @return A list with `summary` (1-row `vpro_staging_queue` tibble),
#'   `compliance_report` (parsed list), `user_species` (tibble),
#'   `provisional_diffs` (tibble), `lump` (tibble), and `su` (tibble).
#' @export
vpro_staging_inspect <- function(pg, submission_id) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  sub_id <- vpro_validate_uuid_arg(submission_id, "submission_id")
  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_staging_inspect_cloud(pg, sub_id))
  }

  sql <- paste0(
    "SELECT sub.*, ",
    "  s_raw.compliance_report::text AS compliance_report_raw, ",
    "  s_raw.user_species_manifest::text AS user_species_manifest_raw, ",
    "  s_raw.lump_rows::text AS lump_rows_raw, ",
    "  s_raw.su_rows::text AS su_rows_raw ",
    "FROM (",
    .vpro_staging_summary_select_sql,
    " WHERE submission_id = $1::uuid) AS sub ",
    "INNER JOIN staging.submissions AS s_raw ON s_raw.submission_id::text = sub.submission_id"
  )
  df <- vpro_pg_query(pg, sql, params = list(sub_id), action = "inspect staging submission")
  if (nrow(df) == 0L) {
    cli::cli_abort(
      "Staging submission {.val {sub_id}} was not found.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  summary_tbl <- vpro_format_staging_queue_df(df[1L, , drop = FALSE])

  parse_json_safe <- function(raw_txt, simplify_vec = FALSE) {
    if (is.null(raw_txt) || length(raw_txt) == 0L || is.na(raw_txt[[1L]]) || !nzchar(trimws(raw_txt[[1L]]))) {
      return(NULL)
    }
    jsonlite::fromJSON(as.character(raw_txt[[1L]]), simplifyVector = simplify_vec)
  }

  comp_parsed <- parse_json_safe(df$compliance_report_raw[[1L]], simplify_vec = TRUE)
  if (is.null(comp_parsed)) {
    comp_parsed <- list()
  }

  manifest_parsed <- parse_json_safe(df$user_species_manifest_raw[[1L]], simplify_vec = FALSE)
  sp_list <- if (is.list(manifest_parsed) && is.list(manifest_parsed$species)) {
    manifest_parsed$species
  } else {
    list()
  }

  if (length(sp_list) == 0L) {
    user_species_tbl <- tibble::tibble(
      Code = character(),
      ScientificName = character(),
      LifeForm = integer(),
      EnglishName = character(),
      Report = numeric(),
      SppNumber = integer(),
      Codetype = character()
    )
  } else {
    extr_chr <- function(rec, k) {
      v <- rec[[k]]
      if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) NA_character_ else as.character(v[[1L]])
    }
    extr_int <- function(rec, k) {
      v <- rec[[k]]
      if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) NA_integer_ else suppressWarnings(as.integer(v[[1L]]))
    }
    extr_num <- function(rec, k) {
      v <- rec[[k]]
      if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) NA_real_ else suppressWarnings(as.double(v[[1L]]))
    }
    user_species_tbl <- tibble::tibble(
      Code = vapply(sp_list, extr_chr, character(1L), "code"),
      ScientificName = vapply(sp_list, extr_chr, character(1L), "scientificName"),
      LifeForm = vapply(sp_list, extr_int, integer(1L), "lifeForm"),
      EnglishName = vapply(sp_list, extr_chr, character(1L), "englishName"),
      Report = vapply(sp_list, extr_num, numeric(1L), "report"),
      SppNumber = vapply(sp_list, extr_int, integer(1L), "sppNumber"),
      Codetype = vapply(sp_list, extr_chr, character(1L), "codetype")
    )
  }

  # Compare personal species against standards.usys_all_specs
  if (nrow(user_species_tbl) == 0L) {
    prov_diffs_tbl <- tibble::tibble(
      Code = character(),
      ScientificName = character(),
      LifeForm = integer(),
      status = character(),
      official_code = character(),
      official_scientific = character()
    )
  } else {
    codes_up <- unique(toupper(trimws(user_species_tbl$Code[!is.na(user_species_tbl$Code) & nzchar(trimws(user_species_tbl$Code))])))
    std_df <- if (length(codes_up) > 0L) {
      tryCatch(
        vpro_pg_query(
          pg,
          paste(
            'SELECT UPPER(TRIM(COALESCE("Code", \'\'))) AS code_up,',
            '       UPPER(TRIM(COALESCE("OldCode", \'\'))) AS old_up,',
            '       COALESCE("Code", \'\') AS official_code,',
            '       COALESCE("ScientificName", \'\') AS official_scientific,',
            '       LOWER(TRIM(COALESCE("Codetype", \'\'))) AS codetype_low,',
            "       row_seq",
            "FROM standards.usys_all_specs",
            'WHERE UPPER("Code") = ANY($1::text[]) OR UPPER("OldCode") = ANY($1::text[])',
            "ORDER BY CASE WHEN LOWER(TRIM(COALESCE(\"Codetype\", ''))) = 's' THEN 1 ELSE 0 END, row_seq"
          ),
          params = list(vpro_pg_text_array(codes_up)),
          action = "compare provisional species against standards.usys_all_specs"
        ),
        error = function(e) data.frame()
      )
    } else {
      data.frame()
    }

    st_vec <- rep("new_provisional", nrow(user_species_tbl))
    off_c <- rep(NA_character_, nrow(user_species_tbl))
    off_s <- rep(NA_character_, nrow(user_species_tbl))

    if (nrow(std_df) > 0L) {
      for (i in seq_len(nrow(user_species_tbl))) {
        cu <- toupper(trimws(ifelse(is.na(user_species_tbl$Code[[i]]), "", user_species_tbl$Code[[i]])))
        if (!nzchar(cu)) {
          next
        }
        m_off <- which(std_df$code_up == cu & nzchar(std_df$official_code))
        if (length(m_off) >= 1L) {
          st_vec[[i]] <- "matches_official"
          off_c[[i]] <- as.character(std_df$official_code[[m_off[[1L]]]])
          off_s[[i]] <- as.character(std_df$official_scientific[[m_off[[1L]]]])
        } else {
          m_syn <- which(std_df$old_up == cu & nzchar(std_df$official_code))
          if (length(m_syn) >= 1L) {
            st_vec[[i]] <- "matches_synonym"
            off_c[[i]] <- as.character(std_df$official_code[[m_syn[[1L]]]])
            off_s[[i]] <- as.character(std_df$official_scientific[[m_syn[[1L]]]])
          }
        }
      }
    }

    prov_diffs_tbl <- tibble::tibble(
      Code = user_species_tbl$Code,
      ScientificName = user_species_tbl$ScientificName,
      LifeForm = user_species_tbl$LifeForm,
      status = st_vec,
      official_code = off_c,
      official_scientific = off_s
    )
  }

  json_chr_or_empty <- function(v) {
    if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) "" else as.character(v[[1L]])
  }

  lump_parsed <- parse_json_safe(df$lump_rows_raw[[1L]], simplify_vec = FALSE)
  if (!is.list(lump_parsed) || length(lump_parsed) == 0L) {
    lump_tbl <- tibble::tibble(LumpCode = character(), SppCode = character(), Use = logical())
  } else {
    lump_tbl <- tibble::tibble(
      LumpCode = vapply(lump_parsed, function(r) json_chr_or_empty(r$lumpCode), character(1L)),
      SppCode = vapply(lump_parsed, function(r) json_chr_or_empty(r$sppCode), character(1L)),
      Use = vapply(lump_parsed, function(r) isTRUE(vpro_access_to_logical(r$use)), logical(1L))
    )
  }

  su_parsed <- parse_json_safe(df$su_rows_raw[[1L]], simplify_vec = FALSE)
  if (!is.list(su_parsed) || length(su_parsed) == 0L) {
    su_tbl <- tibble::tibble(PlotNumber = character(), SiteUnit = character())
  } else {
    su_tbl <- tibble::tibble(
      PlotNumber = vapply(su_parsed, function(r) json_chr_or_empty(r$plotNumber), character(1L)),
      SiteUnit = vapply(
        su_parsed,
        function(r) {
          if (is.null(r$siteUnit) || length(r$siteUnit) == 0L || is.na(r$siteUnit[[1L]])) {
            NA_character_
          } else {
            as.character(r$siteUnit[[1L]])
          }
        },
        character(1L)
      )
    )
  }

  list(
    summary = summary_tbl,
    compliance_report = comp_parsed,
    user_species = user_species_tbl,
    provisional_diffs = prov_diffs_tbl,
    lump = lump_tbl,
    su = su_tbl
  )
}
