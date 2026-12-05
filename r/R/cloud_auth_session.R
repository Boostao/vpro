# VPro Account Auth Session Store, URL Validation & JWT Helpers --------------

.vpro_auth_s3_state <- new.env(parent = emptyenv())
.vpro_auth_runtime <- new.env(parent = emptyenv())
.vpro_auth_runtime$in_refresh <- FALSE

.vpro_default_auth_server_url <- "https://vpro.devl.boostao.ca"
.vpro_r_auth_session_file <- "r_auth_session.json"
.vpro_desktop_auth_session_file <- "auth_session.json"
.vpro_r_machine_id_file <- "r_machine_id"

.vpro_register_auth_s3 <- function() {
  .vpro_register_s3_methods(
    .vpro_auth_s3_state,
    list(
      c("base", "print", "vpro_auth_status")
    )
  )
}

# Secret Redaction & URL Validation -------------------------------------------

vpro_redact_auth_secrets <- function(msg, secrets = character()) {
  if (is.null(msg)) {
    return("")
  }
  out <- vpro_redact_pg_secrets(msg, secrets = secrets)
  if (length(out) == 0L) {
    return(character(0L))
  }
  ok <- !is.na(out) & nzchar(out)
  if (!any(ok)) {
    return(out)
  }
  sub_out <- out[ok]
  sub_out <- gsub(
    "(?i)(bearer[[:space:]]+)([^[:space:]\"',;]+)",
    "\\1<redacted>",
    sub_out,
    perl = TRUE
  )
  sub_out <- gsub(
    "\\beyJ[A-Za-z0-9_-]{6,}\\.[A-Za-z0-9_-]{6,}\\.[A-Za-z0-9_-]{6,}\\b",
    "<redacted-jwt>",
    sub_out,
    perl = TRUE
  )
  sub_out <- gsub(
    "(?i)(\"?(?:access_token|accessToken|refresh_token|refreshToken|id_token|idToken|client_secret|clientSecret|password|new_password|newPassword|reset_code|resetCode|authorization)\"?[[:space:]]*[:=][[:space:]]*)([^[:space:]\"',;&}]+|\"[^\"]*\"|'[^']*')",
    "\\1<redacted>",
    sub_out,
    perl = TRUE
  )
  out[ok] <- sub_out
  out
}

vpro_parse_http_url_parts <- function(raw_url) {
  if (!is.character(raw_url) || length(raw_url) != 1L || is.na(raw_url)) {
    return(NULL)
  }
  u <- trimws(raw_url)
  if (!nzchar(u) || grepl("[[:space:]?#]", u)) {
    return(NULL)
  }
  m <- regexec("^(https?)://([^/]+)(/.*)?$", u, ignore.case = TRUE, perl = TRUE)
  parts <- regmatches(u, m)[[1L]]
  if (length(parts) < 3L) {
    return(NULL)
  }
  scheme <- tolower(parts[[2L]])
  authority <- parts[[3L]]
  path <- if (length(parts) >= 4L && nzchar(parts[[4L]])) sub("/+$", "", parts[[4L]]) else ""

  if (!nzchar(authority) || grepl("@", authority, fixed = TRUE)) {
    return(NULL)
  }

  host <- ""
  port <- NA_integer_
  if (startsWith(authority, "[")) {
    close_b <- regexpr("]", authority, fixed = TRUE)[[1L]]
    if (close_b <= 2L) {
      return(NULL)
    }
    host <- tolower(substr(authority, 1L, close_b))
    rest <- substring(authority, close_b + 1L)
    if (nzchar(rest)) {
      if (!grepl("^:[0-9]+$", rest)) {
        return(NULL)
      }
      port <- suppressWarnings(as.integer(substring(rest, 2L)))
    }
  } else {
    colon_pos <- regexpr(":", authority, fixed = TRUE)[[1L]]
    if (colon_pos > 0L) {
      host <- tolower(substr(authority, 1L, colon_pos - 1L))
      port_s <- substring(authority, colon_pos + 1L)
      if (!grepl("^[0-9]+$", port_s)) {
        return(NULL)
      }
      port <- suppressWarnings(as.integer(port_s))
    } else {
      host <- tolower(authority)
    }
  }
  if (!nzchar(host)) {
    return(NULL)
  }
  if (!is.na(port) && (port < 1L || port > 65535L)) {
    return(NULL)
  }
  norm_authority <- if (is.na(port)) host else paste0(host, ":", port)
  list(
    scheme = scheme,
    host = host,
    port = if (is.na(port)) if (identical(scheme, "https")) 443L else 80L else port,
    path = path,
    normalized = paste0(scheme, "://", norm_authority, path)
  )
}

vpro_is_loopback_http_host <- function(host) {
  h <- tolower(trimws(as.character(host[[1L]])))
  h %in% c("localhost", "127.0.0.1", "[::1]")
}

vpro_validate_auth_server_url <- function(raw_url) {
  parsed <- vpro_parse_http_url_parts(raw_url)
  if (is.null(parsed)) {
    cli::cli_abort(
      "Server URL must be a valid HTTPS address (for example {.val https://vpro.devl.boostao.ca}).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (identical(parsed$scheme, "http") && !vpro_is_loopback_http_host(parsed$host)) {
    cli::cli_abort(
      c(
        "Refusing insecure HTTP connection to non-local server {.val {parsed$host}}.",
        "i" = "Use an {.code https://} server URL. Plain {.code http://} is only permitted for {.val localhost} or {.val 127.0.0.1}."
      ),
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  parsed$normalized
}

vpro_resolve_auth_server_url <- function(server = NULL) {
  if (!is.null(server)) {
    if (!is.character(server) || length(server) != 1L || is.na(server) || !nzchar(trimws(server))) {
      cli::cli_abort(
        "{.arg server} must be {.code NULL} or a single non-empty URL string.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    return(vpro_validate_auth_server_url(server))
  }
  opt_val <- getOption("vpro.auth_server_url")
  if (is.character(opt_val) && length(opt_val) >= 1L && !is.na(opt_val[[1L]]) && nzchar(trimws(opt_val[[1L]]))) {
    return(vpro_validate_auth_server_url(opt_val[[1L]]))
  }
  env_srv <- trimws(Sys.getenv("VPRO_AUTH_SERVER_URL", unset = ""))
  if (nzchar(env_srv)) {
    return(vpro_validate_auth_server_url(env_srv))
  }
  env_base <- trimws(Sys.getenv("VPRO_AUTH_BASE_URL", unset = ""))
  if (nzchar(env_base) && !(tolower(env_base) %in% c("off", "none", "disabled"))) {
    return(vpro_validate_auth_server_url(env_base))
  }
  .vpro_default_auth_server_url
}

vpro_auth_urls_match <- function(a, b) {
  pa <- vpro_parse_http_url_parts(a)
  pb <- vpro_parse_http_url_parts(b)
  !is.null(pa) && !is.null(pb) && identical(pa$normalized, pb$normalized)
}

# Atomic 0600 File Helpers & Machine ID ---------------------------------------

vpro_auth_session_path <- function(config_dir = vpro_config_dir(), filename = .vpro_r_auth_session_file) {
  cfg <- vpro_abs_path(config_dir)
  file.path(cfg, filename)
}

vpro_write_file_atomic_0600 <- function(path, text) {
  dir_path <- dirname(path)
  if (!dir.exists(dir_path)) {
    dir.create(dir_path, recursive = TRUE, showWarnings = FALSE, mode = "0700")
  }
  tmp_path <- tempfile(pattern = ".vpro-auth-", tmpdir = dir_path, fileext = ".tmp")
  committed <- FALSE
  on.exit(
    if (!committed && file.exists(tmp_path)) {
      unlink(tmp_path, force = TRUE)
    },
    add = TRUE
  )

  if (!file.create(tmp_path)) {
    cli::cli_abort(
      "Could not create temporary session file in {.path {dir_path}}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  suppressWarnings(Sys.chmod(tmp_path, mode = "0600"))
  writeBin(charToRaw(enc2utf8(as.character(text[[1L]]))), tmp_path)
  suppressWarnings(Sys.chmod(tmp_path, mode = "0600"))

  moved <- file.rename(tmp_path, path)
  if (!isTRUE(moved)) {
    if (file.exists(path)) {
      unlink(path, force = TRUE)
    }
    moved <- file.rename(tmp_path, path)
    if (!isTRUE(moved)) {
      if (!file.copy(tmp_path, path, overwrite = TRUE)) {
        cli::cli_abort(
          "Could not save VPro session file to {.path {path}}.",
          class = c("vpro_error_cloud", "vpro_error")
        )
      }
      unlink(tmp_path, force = TRUE)
    }
  }
  suppressWarnings(Sys.chmod(path, mode = "0600"))
  committed <- TRUE
  invisible(path)
}

vpro_r_machine_id <- function(config_dir = vpro_config_dir()) {
  id_path <- vpro_auth_session_path(config_dir = config_dir, filename = .vpro_r_machine_id_file)
  if (file.exists(id_path) && !dir.exists(id_path)) {
    lines <- tryCatch(readLines(id_path, warn = FALSE, encoding = "UTF-8"), error = function(e) character())
    if (length(lines) >= 1L && nzchar(trimws(lines[[1L]]))) {
      return(trimws(lines[[1L]]))
    }
  }
  mid <- paste0("r-", vpro_uuid_v4())
  tryCatch(vpro_write_file_atomic_0600(id_path, paste0(mid, "\n")), error = function(e) NULL)
  mid
}

vpro_r_device_label <- function() {
  os_nm <- tryCatch(as.character(Sys.info()[["sysname"]]), error = function(e) "UnknownOS")
  r_ver <- paste0(R.version$major, ".", R.version$minor)
  paste0("VPro R (", os_nm, " / R ", r_ver, ")")
}

# JWT & Timestamp Inspection (Display/Expiry Only — Server Always Verifies) ---

vpro_parse_iso8601_utc <- function(ts_str) {
  if (is.null(ts_str) || length(ts_str) == 0L || is.na(ts_str[[1L]])) {
    return(as.POSIXct(NA_real_, origin = "1970-01-01", tz = "UTC"))
  }
  s <- trimws(as.character(ts_str[[1L]]))
  if (!nzchar(s)) {
    return(as.POSIXct(NA_real_, origin = "1970-01-01", tz = "UTC"))
  }
  s_clean <- sub("\\.[0-9]+(?=Z|[+-][0-9]{2}:?[0-9]{2}$)", "", s, perl = TRUE)
  s_clean <- sub("([+-][0-9]{2}):([0-9]{2})$", "\\1\\2", s_clean, perl = TRUE)
  fmts <- c("%Y-%m-%dT%H:%M:%SZ", "%Y-%m-%dT%H:%M:%S%z", "%Y-%m-%d %H:%M:%S")
  for (fmt in fmts) {
    parsed <- suppressWarnings(as.POSIXct(strptime(s_clean, format = fmt, tz = "UTC"), tz = "UTC"))
    if (!is.na(parsed)) {
      return(parsed)
    }
  }
  as.POSIXct(NA_real_, origin = "1970-01-01", tz = "UTC")
}

vpro_base64url_decode_text <- function(s) {
  if (!is.character(s) || length(s) != 1L || is.na(s) || !nzchar(s)) {
    return(NULL)
  }
  b64 <- chartr("-_", "+/", s)
  rem <- nchar(b64, type = "bytes") %% 4L
  if (rem == 2L) {
    b64 <- paste0(b64, "==")
  } else if (rem == 3L) {
    b64 <- paste0(b64, "=")
  } else if (rem == 1L) {
    return(NULL)
  }
  raw_bytes <- tryCatch(jsonlite::base64_dec(b64), error = function(e) NULL)
  if (is.null(raw_bytes) || length(raw_bytes) == 0L) {
    return(NULL)
  }
  tryCatch(rawToChar(raw_bytes), error = function(e) NULL)
}

vpro_decode_jwt_claims_unverified <- function(token) {
  if (!is.character(token) || length(token) != 1L || is.na(token) || !nzchar(trimws(token))) {
    return(list())
  }
  parts <- strsplit(trimws(token), ".", fixed = TRUE)[[1L]]
  if (length(parts) != 3L) {
    return(list())
  }
  payload_txt <- vpro_base64url_decode_text(parts[[2L]])
  if (is.null(payload_txt) || !nzchar(payload_txt)) {
    return(list())
  }
  claims <- tryCatch(jsonlite::fromJSON(payload_txt, simplifyVector = TRUE), error = function(e) list())
  if (!is.list(claims)) list() else claims
}

vpro_auth_expiry_from_jwt <- function(token) {
  claims <- vpro_decode_jwt_claims_unverified(token)
  exp_num <- suppressWarnings(as.numeric(claims$exp))
  if (length(exp_num) == 1L && !is.na(exp_num) && is.finite(exp_num) && exp_num > 0) {
    return(as.POSIXct(exp_num, origin = "1970-01-01", tz = "UTC"))
  }
  as.POSIXct(NA_real_, origin = "1970-01-01", tz = "UTC")
}

vpro_auth_token_is_expired <- function(expires_at_str, token = NULL, skew_sec = 0, now = Sys.time()) {
  exp_ts <- vpro_parse_iso8601_utc(expires_at_str)
  if (is.na(exp_ts) && !is.null(token)) {
    exp_ts <- vpro_auth_expiry_from_jwt(token)
  }
  if (is.na(exp_ts)) {
    return(NA)
  }
  as.numeric(difftime(exp_ts, now, units = "secs")) <= as.numeric(skew_sec)
}

# Reading Persisted R & Read-Only Desktop Sessions ----------------------------

vpro_auth_scalar_chr <- function(x, default = NA_character_) {
  if (is.null(x) || length(x) == 0L || is.na(x[[1L]])) {
    return(default)
  }
  s <- trimws(as.character(x[[1L]]))
  if (nzchar(s)) s else default
}

vpro_read_json_file_safe <- function(path) {
  if (!file.exists(path) || dir.exists(path)) {
    return(NULL)
  }
  tryCatch(
    {
      raw_txt <- paste(readLines(path, warn = FALSE, encoding = "UTF-8"), collapse = "\n")
      if (!nzchar(trimws(raw_txt))) {
        return(NULL)
      }
      obj <- jsonlite::fromJSON(raw_txt, simplifyVector = TRUE)
      if (is.list(obj)) obj else NULL
    },
    error = function(e) NULL
  )
}

vpro_read_r_auth_session <- function(config_dir = vpro_config_dir()) {
  path <- vpro_auth_session_path(config_dir = config_dir, filename = .vpro_r_auth_session_file)
  obj <- vpro_read_json_file_safe(path)
  if (is.null(obj)) {
    return(NULL)
  }
  access_tok <- vpro_auth_scalar_chr(obj$accessToken, "")
  refresh_tok <- vpro_auth_scalar_chr(obj$refreshToken, "")
  if (!nzchar(access_tok) && !nzchar(refresh_tok)) {
    return(NULL)
  }
  obj
}

# Strictly READ-ONLY inspection of VPro Desktop's auth_session.json.
# Never reads or uses Desktop's refreshToken; never writes or mutates auth_session.json.
vpro_read_desktop_readonly_session <- function(config_dir = vpro_config_dir(), now = Sys.time()) {
  path <- vpro_auth_session_path(config_dir = config_dir, filename = .vpro_desktop_auth_session_file)
  obj <- vpro_read_json_file_safe(path)
  if (is.null(obj)) {
    return(NULL)
  }
  if (!isTRUE(obj$signedIn) || isTRUE(obj$isDevEvaluation)) {
    return(NULL)
  }
  idp <- tolower(vpro_auth_scalar_chr(obj$identityProvider, ""))
  if (nzchar(idp) && !identical(idp, "vpro_account")) {
    return(NULL)
  }
  access_tok <- vpro_auth_scalar_chr(obj$accessToken, "")
  if (!nzchar(access_tok)) {
    return(NULL)
  }
  exp_str <- vpro_auth_scalar_chr(obj$tokenExpiresAt, NA_character_)
  expired <- vpro_auth_token_is_expired(exp_str, token = access_tok, skew_sec = 15, now = now)
  if (is.na(expired) || isTRUE(expired)) {
    return(NULL)
  }
  srv_raw <- vpro_auth_scalar_chr(obj$authServerUrl, NA_character_)
  srv_valid <- if (!is.na(srv_raw)) {
    tryCatch(vpro_validate_auth_server_url(srv_raw), error = function(e) NA_character_)
  } else {
    NA_character_
  }
  list(
    accessToken = access_tok,
    expiresAt = exp_str,
    serverUrl = srv_valid,
    email = vpro_auth_scalar_chr(obj$email, NA_character_),
    displayName = vpro_auth_scalar_chr(obj$displayName, NA_character_),
    role = vpro_auth_scalar_chr(obj$role, NA_character_),
    userId = vpro_auth_scalar_chr(obj$userId, NA_character_)
  )
}
