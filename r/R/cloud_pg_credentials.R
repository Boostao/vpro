# PostgreSQL BECMaster Credential Resolution, Redaction & Test-DB Guards -----

vpro_live_pg_tests_enabled <- function() {
  keys <- c(
    "VPRO_RUN_LIVE_PG_TESTS",
    "VPRO_RUN_PG_TESTS",
    "VPRO_LIVE_PG_TEST",
    "VPRO_LIVE_PG"
  )
  vals <- tolower(trimws(vapply(keys, Sys.getenv, character(1L), unset = "")))
  any(vals %in% c("1", "true"))
}

vpro_is_disposable_pg_test_dbname <- function(dbname) {
  if (!is.character(dbname) || length(dbname) != 1L || is.na(dbname)) {
    return(FALSE)
  }
  db_lo <- tolower(trimws(dbname))
  if (!nzchar(db_lo)) {
    return(FALSE)
  }
  if (db_lo %in% c("becmaster", "postgres", "template0", "template1", "defaultdb")) {
    return(FALSE)
  }
  tokens <- unlist(strsplit(db_lo, "[_.-]+"), use.names = FALSE)
  tokens <- tokens[nzchar(tokens)]
  if (length(tokens) == 0L || any(tokens %in% c("prod", "production"))) {
    return(FALSE)
  }
  any(grepl(
    "^(?:pg)?(?:test|tests|testing|qa|tmp|temp|scratch|disposable|ephemeral)(?:db|[0-9]*)$",
    tokens
  ))
}

vpro_require_disposable_pg_test_db <- function(
  dbname,
  confirmed_db = Sys.getenv("VPRO_LIVE_PG_DESTRUCTIVE_DB", unset = ""),
  contrib_dbname = dbname
) {
  db_clean <- if (is.character(dbname) && length(dbname) == 1L && !is.na(dbname)) trimws(dbname) else ""
  contrib_clean <- if (is.character(contrib_dbname) && length(contrib_dbname) == 1L && !is.na(contrib_dbname)) trimws(contrib_dbname) else ""
  conf_clean <- if (is.character(confirmed_db) && length(confirmed_db) == 1L && !is.na(confirmed_db)) trimws(confirmed_db) else ""

  if (!identical(db_clean, contrib_clean)) {
    cli::cli_abort(
      c(
        "Refusing destructive PostgreSQL test execution: custodian ({.val {db_clean}}) and contributor ({.val {contrib_clean}}) database names differ.",
        "i" = "Point both roles at the same dedicated test/scratch database (e.g. {.val becmaster_test})."
      ),
      class = c("vpro_pg_destructive_db_refused", "vpro_error_cloud", "vpro_error")
    )
  }
  if (!vpro_is_disposable_pg_test_dbname(db_clean)) {
    cli::cli_abort(
      c(
        "Refusing destructive PostgreSQL test execution against non-test database {.val {db_clean}}.",
        "i" = "Target database must never be {.val becmaster} and must include an explicit test/scratch marker (e.g. {.val becmaster_test}, {.val becmaster_qa}, {.val becmaster_tmp}, or {.val becmaster_scratch})."
      ),
      class = c("vpro_pg_destructive_db_refused", "vpro_error_cloud", "vpro_error")
    )
  }
  if (!nzchar(conf_clean) || !identical(conf_clean, db_clean)) {
    cli::cli_abort(
      c(
        "Refusing destructive PostgreSQL test execution without matching {.envvar VPRO_LIVE_PG_DESTRUCTIVE_DB} confirmation.",
        "i" = "Set {.envvar VPRO_LIVE_PG_DESTRUCTIVE_DB} to {.val {db_clean}} to confirm the test database is disposable."
      ),
      class = c("vpro_pg_destructive_db_refused", "vpro_error_cloud", "vpro_error")
    )
  }
  invisible(TRUE)
}

vpro_resolve_pg_credentials <- function(
  role = c("contributor", "custodian"),
  host = NULL,
  port = NULL,
  dbname = NULL,
  user = NULL,
  password = NULL,
  sslmode = NULL,
  url = NULL,
  config_dir = vpro_config_dir()
) {
  role <- match.arg(role)

  env_file_exists <- FALSE
  file_vals <- stats::setNames(character(0L), character(0L))
  if (!is.null(config_dir) && length(config_dir) == 1L && !is.na(config_dir) && nzchar(trimws(config_dir))) {
    env_path <- file.path(normalizePath(config_dir, winslash = "/", mustWork = FALSE), "becmaster.env")
    if (file.exists(env_path) && !dir.exists(env_path)) {
      raw_lines <- tryCatch(readLines(env_path, warn = FALSE, encoding = "UTF-8"), error = function(e) NULL)
      if (!is.null(raw_lines)) {
        env_file_exists <- TRUE
        file_vals <- vpro_parse_dotenv(raw_lines)
      }
    }
  }

  resolve_key <- function(arg_val, env_key, trim_value = TRUE) {
    if (!is.null(arg_val) && length(arg_val) >= 1L && !is.na(arg_val[[1L]])) {
      raw_s <- as.character(arg_val[[1L]])
      if (nzchar(trimws(raw_s))) {
        return(list(val = if (trim_value) trimws(raw_s) else raw_s, tier = 1L))
      }
    }
    env_s <- Sys.getenv(env_key, unset = "")
    if (nzchar(trimws(env_s))) {
      return(list(val = if (trim_value) trimws(env_s) else trimws(env_s), tier = 2L))
    }
    if (env_key %in% names(file_vals)) {
      file_s <- file_vals[[env_key]]
      if (!is.na(file_s) && nzchar(trimws(file_s))) {
        return(list(val = if (trim_value) trimws(file_s) else file_s, tier = 3L))
      }
    }
    list(val = "", tier = 4L)
  }

  is_custodian <- identical(role, "custodian")
  user_key <- if (is_custodian) "VPRO_PG_ADMIN_USER" else "VPRO_PG_USER"
  pass_key <- if (is_custodian) "VPRO_PG_ADMIN_PASSWORD" else "VPRO_PG_PASSWORD"
  url_key <- if (is_custodian) "VPRO_PG_ADMIN_URL" else "VPRO_PG_URL"

  r_host <- resolve_key(host, "VPRO_PG_HOST", trim_value = TRUE)
  r_port <- resolve_key(port, "VPRO_PG_PORT", trim_value = TRUE)
  r_db <- resolve_key(dbname, "VPRO_PG_DBNAME", trim_value = TRUE)
  r_ssl <- resolve_key(sslmode, "VPRO_PG_SSLMODE", trim_value = TRUE)
  r_user <- resolve_key(user, user_key, trim_value = TRUE)
  r_pass <- resolve_key(password, pass_key, trim_value = FALSE)
  r_url <- resolve_key(url, url_key, trim_value = TRUE)

  resolved_host <- r_host$val
  resolved_port <- if (nzchar(r_port$val)) vpro_validate_pg_port(r_port$val) else 5432L
  resolved_db <- if (nzchar(r_db$val)) r_db$val else "becmaster"
  resolved_ssl <- if (nzchar(r_ssl$val)) r_ssl$val else "require"
  resolved_user <- r_user$val
  resolved_pass <- r_pass$val
  resolved_url <- r_url$val

  # Explicit scalar host/user arguments override environment/file URLs
  if (nzchar(resolved_url) && r_url$tier > 1L && (r_host$tier == 1L || r_user$tier == 1L)) {
    resolved_url <- ""
    r_url$tier <- 4L
  }

  extra_url_hosts <- character(0L)
  if (nzchar(resolved_url)) {
    parsed_u <- vpro_parse_pg_url_impl(resolved_url)
    url_eff_tier <- if (r_url$tier == 1L) 1.5 else as.numeric(r_url$tier)

    if (r_host$tier >= url_eff_tier) {
      if (nzchar(parsed_u$host)) {
        resolved_host <- parsed_u$host
      }
      extra_url_hosts <- parsed_u$extra_hosts
    }
    if (parsed_u$explicit_port && r_port$tier >= url_eff_tier) {
      resolved_port <- parsed_u$port
    }
    if (nzchar(parsed_u$dbname) && r_db$tier >= url_eff_tier) {
      resolved_db <- parsed_u$dbname
    }
    if (nzchar(parsed_u$user) && r_user$tier >= url_eff_tier) {
      resolved_user <- parsed_u$user
    }
    if (nzchar(parsed_u$password) && r_pass$tier >= url_eff_tier) {
      resolved_pass <- parsed_u$password
    }
    if (nzchar(parsed_u$sslmode) && r_ssl$tier >= url_eff_tier) {
      resolved_ssl <- parsed_u$sslmode
    }
  }

  resolved_port <- vpro_validate_pg_port(resolved_port)
  resolved_ssl <- vpro_validate_pg_sslmode(resolved_ssl)
  vpro_require_pg_tls(resolved_host, resolved_ssl)
  for (eh in extra_url_hosts) {
    vpro_require_pg_tls(eh, resolved_ssl)
  }

  tiers_used <- c(r_host$tier, r_port$tier, r_db$tier, r_ssl$tier, r_user$tier, r_pass$tier, r_url$tier)
  min_tier <- min(tiers_used)
  configured <- nzchar(resolved_url) || (nzchar(resolved_host) && nzchar(resolved_user))

  source_lbl <- if (!configured && min_tier == 4L) {
    "unconfigured"
  } else if (min_tier == 1L) {
    "args"
  } else if (min_tier == 2L) {
    "env"
  } else if (min_tier == 3L) {
    "becmaster.env"
  } else {
    "unconfigured"
  }

  list(
    source = source_lbl,
    env_file_exists = env_file_exists,
    role = role,
    host = resolved_host,
    port = resolved_port,
    dbname = resolved_db,
    sslmode = resolved_ssl,
    user = resolved_user,
    password = resolved_pass,
    url = resolved_url
  )
}

.vpro_collect_secret_candidates <- function(val) {
  if (is.null(val) || length(val) == 0L) {
    return(character(0L))
  }
  cand <- character(0L)
  for (item in as.character(val)) {
    if (is.na(item)) {
      next
    }
    for (v in unique(c(item, trimws(item)))) {
      if (nchar(v) < 1L) {
        next
      }
      cand <- c(
        cand,
        v,
        utils::URLencode(v, reserved = TRUE),
        utils::URLencode(v, reserved = FALSE)
      )
      if (grepl("^postgres(?:ql)?://", v, ignore.case = TRUE, perl = TRUE)) {
        pw <- tryCatch(vpro_parse_pg_url_impl(v)$password, error = function(e) "")
        if (nchar(pw) >= 1L) {
          cand <- c(
            cand,
            pw,
            utils::URLencode(pw, reserved = TRUE),
            utils::URLencode(pw, reserved = FALSE)
          )
        }
      }
    }
  }
  cand
}

vpro_redact_pg_secrets <- function(msg, secrets = character(), redact_ip = FALSE) {
  if (is.null(msg)) {
    return("")
  }
  out <- as.character(msg)
  if (length(out) == 0L) {
    return(character(0L))
  }
  ok <- !is.na(out) & nzchar(out)
  if (!any(ok)) {
    return(out)
  }

  cand <- .vpro_collect_secret_candidates(secrets)
  cand <- unique(cand[nzchar(cand) & nchar(cand) >= 1L])
  if (length(cand) > 1L) {
    cand <- cand[order(nchar(cand), decreasing = TRUE)]
  }

  sub_out <- out[ok]
  # Scrub exact secret values first so quoted passwords never leave unredacted suffixes
  for (s in cand) {
    sub_out <- gsub(s, "<redacted>", sub_out, fixed = TRUE)
  }
  sub_out <- gsub(
    "(?i)postgres(?:ql)?://[^[:space:]\"']+",
    "postgres://<redacted>",
    sub_out,
    perl = TRUE
  )
  sub_out <- gsub(
    "(?i)((?:VPRO_PG_(?:ADMIN_)?PASSWORD|PGPASSWORD|password)\\s*=\\s*)([^[:space:]\"']+|'[^']*'|\"[^\"]*\")",
    "\\1<redacted>",
    sub_out,
    perl = TRUE
  )
  if (isTRUE(redact_ip)) {
    sub_out <- gsub("\\b\\d{1,3}(?:\\.\\d{1,3}){3}\\b", "<redacted-ip>", sub_out, perl = TRUE)
  }
  out[ok] <- sub_out
  out
}

#' Check offline availability of PostgreSQL `BECMaster` credentials
#'
#' Performs a completely offline inspection of process environment variables
#' (`VPRO_PG_*`) and `file.path(config_dir, "becmaster.env")` without opening
#' network sockets or requiring `RPostgres` to be installed. Never throws on
#' missing or malformed configuration files.
#'
#' @param role Target PostgreSQL role tier (`"contributor"` or `"custodian"`).
#' @param config_dir Directory containing `becmaster.env` (defaults to
#'   [vpro_config_dir()]).
#' @return `TRUE` when a connection URL or (`host` and `user`) are configured
#'   for `role`, otherwise `FALSE`.
#' @export
vpro_has_pg_credentials <- function(
  role = c("contributor", "custodian"),
  config_dir = vpro_config_dir()
) {
  role <- match.arg(role)
  creds <- tryCatch(
    vpro_resolve_pg_credentials(role = role, config_dir = config_dir),
    error = function(e) NULL
  )
  if (is.null(creds)) {
    return(FALSE)
  }
  isTRUE(nzchar(creds$url) || (nzchar(creds$host) && nzchar(creds$user)))
}
