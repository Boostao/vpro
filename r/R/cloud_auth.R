# VPro Account Authentication & Independent R Session Store -------------------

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

vpro_build_auth_status_obj <- function(
  signed_in,
  email = NA_character_,
  display_name = NA_character_,
  role = NA_character_,
  user_id = NA_character_,
  server = NA_character_,
  expires_at = NA_character_,
  offline_expires_at = NA_character_,
  source = c("none", "env", "r_session", "desktop_readonly"),
  token_expired = NA
) {
  .vpro_register_auth_s3()
  source <- match.arg(source)
  structure(
    list(
      signed_in = isTRUE(signed_in),
      email = vpro_auth_scalar_chr(email, NA_character_),
      display_name = vpro_auth_scalar_chr(display_name, NA_character_),
      role = vpro_auth_scalar_chr(role, NA_character_),
      user_id = vpro_auth_scalar_chr(user_id, NA_character_),
      server = vpro_auth_scalar_chr(server, NA_character_),
      expires_at = vpro_auth_scalar_chr(expires_at, NA_character_),
      offline_expires_at = vpro_auth_scalar_chr(offline_expires_at, NA_character_),
      source = source,
      token_expired = as.logical(token_expired)
    ),
    class = "vpro_auth_status"
  )
}

vpro_persist_r_auth_response <- function(resp_json, server_url, machine_id, config_dir = vpro_config_dir(), existing = NULL) {
  user_obj <- if (is.list(resp_json$user)) resp_json$user else list()
  now_iso <- format(Sys.time(), "%Y-%m-%dT%H:%M:%SZ", tz = "UTC")
  signed_in_at <- if (is.list(existing)) {
    vpro_auth_scalar_chr(existing$signedInAt, now_iso)
  } else {
    now_iso
  }

  record <- list(
    version = 1L,
    serverUrl = server_url,
    machineId = machine_id,
    userId = vpro_auth_scalar_chr(user_obj$id, if (is.list(existing)) vpro_auth_scalar_chr(existing$userId, "") else ""),
    email = vpro_auth_scalar_chr(user_obj$email, if (is.list(existing)) vpro_auth_scalar_chr(existing$email, "") else ""),
    displayName = vpro_auth_scalar_chr(user_obj$displayName, if (is.list(existing)) vpro_auth_scalar_chr(existing$displayName, "") else ""),
    role = tolower(vpro_auth_scalar_chr(user_obj$role, if (is.list(existing)) vpro_auth_scalar_chr(existing$role, "viewer") else "viewer")),
    signedInAt = signed_in_at,
    lastRefreshAt = now_iso,
    expiresAt = vpro_auth_scalar_chr(resp_json$expiresAt, ""),
    offlineExpiresAt = vpro_auth_scalar_chr(resp_json$offlineExpiresAt, ""),
    publicKey = vpro_auth_scalar_chr(resp_json$publicKey, ""),
    kid = vpro_auth_scalar_chr(resp_json$kid, ""),
    accessToken = vpro_auth_scalar_chr(resp_json$accessToken, ""),
    refreshToken = vpro_auth_scalar_chr(resp_json$refreshToken, "")
  )

  sess_path <- vpro_auth_session_path(config_dir = config_dir, filename = .vpro_r_auth_session_file)
  json_txt <- as.character(jsonlite::toJSON(record, auto_unbox = TRUE, pretty = TRUE, null = "null"))
  vpro_write_file_atomic_0600(sess_path, paste0(json_txt, "\n"))
  record
}

vpro_auth_refresh_r_session <- function(sess, server_url = NULL, config_dir = vpro_config_dir(), timeout = 30) {
  refresh_tok <- vpro_auth_scalar_chr(sess$refreshToken, "")
  if (!nzchar(refresh_tok)) {
    cli::cli_abort(
      "Your VPro R session has expired and cannot be renewed automatically. Sign in again with {.fn vpro_login}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  target_srv <- if (!is.null(server_url) && nzchar(server_url)) {
    vpro_validate_auth_server_url(server_url)
  } else {
    vpro_validate_auth_server_url(vpro_auth_scalar_chr(sess$serverUrl, vpro_resolve_auth_server_url(NULL)))
  }
  machine_id <- vpro_auth_scalar_chr(sess$machineId, vpro_r_machine_id(config_dir = config_dir))

  if (isTRUE(.vpro_auth_runtime$in_refresh)) {
    cli::cli_abort(
      "A VPro session token refresh is already in progress.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  .vpro_auth_runtime$in_refresh <- TRUE
  on.exit(.vpro_auth_runtime$in_refresh <- FALSE, add = TRUE)

  resp <- vpro_cloud_http_json(
    method = "POST",
    url = paste0(target_srv, "/api/auth/refresh"),
    body = list(
      refreshToken = refresh_tok,
      machineId = machine_id
    ),
    bearer_token = NULL,
    timeout = timeout,
    secrets = c(refresh_tok, vpro_auth_scalar_chr(sess$accessToken, ""))
  )
  new_access <- vpro_auth_scalar_chr(resp$accessToken, "")
  if (!nzchar(new_access)) {
    cli::cli_abort(
      "VPro account server returned an incomplete token refresh response. Sign in again with {.fn vpro_login}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  vpro_persist_r_auth_response(
    resp_json = resp,
    server_url = target_srv,
    machine_id = machine_id,
    config_dir = config_dir,
    existing = sess
  )
}

vpro_auth_resolve_bearer <- function(
  server = NULL,
  config_dir = vpro_config_dir(),
  force_refresh = FALSE,
  timeout = 30
) {
  env_tok <- trimws(Sys.getenv("VPRO_AUTH_ACCESS_TOKEN", unset = ""))
  if (nzchar(env_tok)) {
    if (isTRUE(force_refresh)) {
      cli::cli_abort(
        "The access token in {.envvar VPRO_AUTH_ACCESS_TOKEN} was rejected by the server (HTTP 401) and cannot be refreshed automatically.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    srv_url <- vpro_resolve_auth_server_url(server)
    claims <- vpro_decode_jwt_claims_unverified(env_tok)
    return(list(
      token = env_tok,
      source = "env",
      server = srv_url,
      email = vpro_auth_scalar_chr(claims$email, NA_character_),
      display_name = vpro_auth_scalar_chr(claims$name, NA_character_),
      role = tolower(vpro_auth_scalar_chr(claims$role, NA_character_)),
      can_refresh = FALSE
    ))
  }

  r_sess_path <- vpro_auth_session_path(config_dir = config_dir, filename = .vpro_r_auth_session_file)
  r_sess_exists <- file.exists(r_sess_path) && !dir.exists(r_sess_path)
  r_sess <- if (r_sess_exists) vpro_read_r_auth_session(config_dir = config_dir) else NULL
  if (!is.null(r_sess)) {
    sess_srv <- vpro_validate_auth_server_url(vpro_auth_scalar_chr(r_sess$serverUrl, vpro_resolve_auth_server_url(NULL)))
    if (!is.null(server)) {
      req_srv <- vpro_resolve_auth_server_url(server)
      if (!vpro_auth_urls_match(sess_srv, req_srv)) {
        cli::cli_abort(
          c(
            "Your saved VPro R session is signed in to {.val {sess_srv}}, not {.val {req_srv}}.",
            "i" = "Run {.code vpro_login(server = \"{req_srv}\")} to sign in to the requested server."
          ),
          class = c("vpro_error_cloud", "vpro_error")
        )
      }
      sess_srv <- req_srv
    }

    access_tok <- vpro_auth_scalar_chr(r_sess$accessToken, "")
    needs_refresh <- isTRUE(force_refresh) ||
      !nzchar(access_tok) ||
      isTRUE(vpro_auth_token_is_expired(r_sess$expiresAt, token = access_tok, skew_sec = 60))

    if (needs_refresh) {
      r_sess <- vpro_auth_refresh_r_session(
        sess = r_sess,
        server_url = sess_srv,
        config_dir = config_dir,
        timeout = timeout
      )
      access_tok <- vpro_auth_scalar_chr(r_sess$accessToken, "")
    }

    return(list(
      token = access_tok,
      source = "r_session",
      server = sess_srv,
      email = vpro_auth_scalar_chr(r_sess$email, NA_character_),
      display_name = vpro_auth_scalar_chr(r_sess$displayName, NA_character_),
      role = tolower(vpro_auth_scalar_chr(r_sess$role, NA_character_)),
      can_refresh = nzchar(vpro_auth_scalar_chr(r_sess$refreshToken, ""))
    ))
  }

  desk_sess <- if (!r_sess_exists) vpro_read_desktop_readonly_session(config_dir = config_dir) else NULL
  if (!is.null(desk_sess)) {
    if (isTRUE(force_refresh)) {
      cli::cli_abort(
        c(
          "Your VPro Desktop session token was rejected or has expired.",
          "i" = "R never refreshes VPro Desktop's own session file. Sign in directly with {.fn vpro_login}."
        ),
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    desk_srv <- if (!is.na(desk_sess$serverUrl)) desk_sess$serverUrl else vpro_resolve_auth_server_url(NULL)
    if (!is.null(server)) {
      req_srv <- vpro_resolve_auth_server_url(server)
      if (!vpro_auth_urls_match(desk_srv, req_srv)) {
        cli::cli_abort(
          c(
            "VPro Desktop is signed in to {.val {desk_srv}}, not {.val {req_srv}}.",
            "i" = "Run {.code vpro_login(server = \"{req_srv}\")} to sign in to the requested server."
          ),
          class = c("vpro_error_cloud", "vpro_error")
        )
      }
      desk_srv <- req_srv
    }
    return(list(
      token = desk_sess$accessToken,
      source = "desktop_readonly",
      server = desk_srv,
      email = desk_sess$email,
      display_name = desk_sess$displayName,
      role = tolower(vpro_auth_scalar_chr(desk_sess$role, NA_character_)),
      can_refresh = FALSE
    ))
  }

  cli::cli_abort(
    c(
      "No active VPro cloud account session was found.",
      "i" = "Sign in with {.fn vpro_login} or set {.envvar VPRO_AUTH_ACCESS_TOKEN}."
    ),
    class = c("vpro_error_cloud", "vpro_error")
  )
}

vpro_auth_has_session <- function(server = NULL, config_dir = vpro_config_dir()) {
  st <- tryCatch(
    vpro_auth_status_impl(server = server, config_dir = config_dir),
    error = function(e) NULL
  )
  !is.null(st) && isTRUE(st$signed_in) && !identical(st$source, "none")
}

vpro_auth_status_impl <- function(server = NULL, config_dir = vpro_config_dir()) {
  explicit_server <- !is.null(server)
  resolved_server <- vpro_resolve_auth_server_url(server)

  env_tok <- trimws(Sys.getenv("VPRO_AUTH_ACCESS_TOKEN", unset = ""))
  if (nzchar(env_tok)) {
    claims <- vpro_decode_jwt_claims_unverified(env_tok)
    exp_ts <- vpro_auth_expiry_from_jwt(env_tok)
    exp_str <- if (!is.na(exp_ts)) format(exp_ts, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC") else NA_character_
    expired <- vpro_auth_token_is_expired(exp_str, token = env_tok, skew_sec = 0)
    return(vpro_build_auth_status_obj(
      signed_in = TRUE,
      email = vpro_auth_scalar_chr(claims$email, NA_character_),
      display_name = vpro_auth_scalar_chr(claims$name, NA_character_),
      role = tolower(vpro_auth_scalar_chr(claims$role, NA_character_)),
      user_id = vpro_auth_scalar_chr(claims$sub, NA_character_),
      server = resolved_server,
      expires_at = exp_str,
      source = "env",
      token_expired = expired
    ))
  }

  r_sess_path <- vpro_auth_session_path(config_dir = config_dir, filename = .vpro_r_auth_session_file)
  r_sess_exists <- file.exists(r_sess_path) && !dir.exists(r_sess_path)
  r_sess <- if (r_sess_exists) vpro_read_r_auth_session(config_dir = config_dir) else NULL
  if (!is.null(r_sess)) {
    sess_srv <- tryCatch(
      vpro_validate_auth_server_url(vpro_auth_scalar_chr(r_sess$serverUrl, resolved_server)),
      error = function(e) NA_character_
    )
    srv_ok <- !explicit_server || (!is.na(sess_srv) && vpro_auth_urls_match(sess_srv, resolved_server))
    if (!srv_ok) {
      return(vpro_build_auth_status_obj(
        signed_in = FALSE,
        server = resolved_server,
        source = "none",
        token_expired = NA
      ))
    }
    access_tok <- vpro_auth_scalar_chr(r_sess$accessToken, "")
    refresh_tok <- vpro_auth_scalar_chr(r_sess$refreshToken, "")
    exp_str <- vpro_auth_scalar_chr(r_sess$expiresAt, NA_character_)
    expired <- vpro_auth_token_is_expired(exp_str, token = access_tok, skew_sec = 0)
    usable <- nzchar(refresh_tok) || (nzchar(access_tok) && !isTRUE(expired))
    return(vpro_build_auth_status_obj(
      signed_in = usable,
      email = vpro_auth_scalar_chr(r_sess$email, NA_character_),
      display_name = vpro_auth_scalar_chr(r_sess$displayName, NA_character_),
      role = tolower(vpro_auth_scalar_chr(r_sess$role, NA_character_)),
      user_id = vpro_auth_scalar_chr(r_sess$userId, NA_character_),
      server = if (!is.na(sess_srv)) sess_srv else resolved_server,
      expires_at = exp_str,
      offline_expires_at = vpro_auth_scalar_chr(r_sess$offlineExpiresAt, NA_character_),
      source = if (usable) "r_session" else "none",
      token_expired = expired
    ))
  }

  # Read-only Desktop fallback is ONLY used when r_auth_session.json is absent.
  if (!r_sess_exists) {
    desk_sess <- vpro_read_desktop_readonly_session(config_dir = config_dir)
    if (!is.null(desk_sess)) {
      desk_srv <- if (!is.na(desk_sess$serverUrl)) desk_sess$serverUrl else resolved_server
      srv_ok <- !explicit_server || vpro_auth_urls_match(desk_srv, resolved_server)
      if (srv_ok) {
        return(vpro_build_auth_status_obj(
          signed_in = TRUE,
          email = desk_sess$email,
          display_name = desk_sess$displayName,
          role = tolower(vpro_auth_scalar_chr(desk_sess$role, NA_character_)),
          user_id = desk_sess$userId,
          server = desk_srv,
          expires_at = desk_sess$expiresAt,
          source = "desktop_readonly",
          token_expired = FALSE
        ))
      }
    }
  }

  vpro_build_auth_status_obj(
    signed_in = FALSE,
    server = resolved_server,
    source = "none",
    token_expired = NA
  )
}

vpro_prompt_login_credentials <- function(email, password) {
  if (is.null(email)) {
    if (!interactive()) {
      cli::cli_abort(
        "Provide {.arg email} and {.arg password} when calling {.fn vpro_login} in a non-interactive R session.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    email <- readline("VPro account email: ")
  }
  if (!is.character(email) || length(email) != 1L || is.na(email) || !nzchar(trimws(email))) {
    cli::cli_abort(
      "{.arg email} must be a single non-empty email address.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  if (is.null(password)) {
    if (!interactive()) {
      cli::cli_abort(
        "Provide {.arg password} when calling {.fn vpro_login} in a non-interactive R session.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    if (requireNamespace("askpass", quietly = TRUE)) {
      password <- askpass::askpass("VPro account password: ")
    } else {
      cli::cli_inform("Install {.pkg askpass} to hide password input at the console.")
      password <- readline("VPro account password: ")
    }
  }
  if (!is.character(password) || length(password) != 1L || is.na(password) || !nzchar(password)) {
    cli::cli_abort(
      "{.arg password} must be a single non-empty string.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  list(email = tolower(trimws(email)), password = password)
}

# Exported VPro Account Auth API ----------------------------------------------

#' Sign in to a VPro cloud account
#'
#' Authenticates with the VPro account server and stores a private R session
#' file (`r_auth_session.json`, owner-only permissions) in [vpro_config_dir()],
#' strictly separate from VPro Desktop's own session file so token renewal
#' never conflicts between R and VPro Desktop.
#'
#' When called interactively without `email` or `password`, prompts for them
#' (using the optional `askpass` package for masked password entry when
#' installed). The server URL is resolved in order from `server`,
#' `getOption("vpro.auth_server_url")`, `VPRO_AUTH_SERVER_URL`, or the default
#' `"https://vpro.devl.boostao.ca"`. Non-HTTPS addresses are rejected except
#' `http://localhost` and `http://127.0.0.1` for local testing.
#'
#' @param email Account email address. Prompted interactively when `NULL`.
#' @param password Account password (never saved or printed). Prompted
#'   interactively when `NULL`.
#' @param server Optional VPro server base URL override.
#' @param timeout Request timeout in seconds (default `30`).
#' @return A redacted `vpro_auth_status` object describing the signed-in
#'   account (never contains access tokens, refresh tokens, or passwords).
#' @seealso [vpro_auth_status()], [vpro_logout()], [vpro_master_connect()]
#' @export
vpro_login <- function(email = NULL, password = NULL, server = NULL, timeout = 30) {
  if (!is.numeric(timeout) || length(timeout) != 1L || is.na(timeout) || !is.finite(timeout) || timeout <= 0) {
    cli::cli_abort(
      "{.arg timeout} must be a single positive number of seconds.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  server_url <- vpro_resolve_auth_server_url(server)
  creds <- vpro_prompt_login_credentials(email, password)
  config_dir <- vpro_config_dir()
  machine_id <- vpro_r_machine_id(config_dir = config_dir)

  resp <- vpro_cloud_http_json(
    method = "POST",
    url = paste0(server_url, "/api/auth/login"),
    body = list(
      email = creds$email,
      password = creds$password,
      machineId = machine_id,
      deviceLabel = vpro_r_device_label()
    ),
    bearer_token = NULL,
    timeout = timeout,
    secrets = c(creds$password)
  )

  access_tok <- vpro_auth_scalar_chr(resp$accessToken, "")
  if (!nzchar(access_tok)) {
    cli::cli_abort(
      "VPro account server returned a sign-in response without an access token.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  saved <- vpro_persist_r_auth_response(
    resp_json = resp,
    server_url = server_url,
    machine_id = machine_id,
    config_dir = config_dir
  )

  vpro_build_auth_status_obj(
    signed_in = TRUE,
    email = saved$email,
    display_name = saved$displayName,
    role = saved$role,
    user_id = saved$userId,
    server = saved$serverUrl,
    expires_at = saved$expiresAt,
    offline_expires_at = saved$offlineExpiresAt,
    source = "r_session",
    token_expired = FALSE
  )
}

#' Sign out of the saved VPro R cloud session
#'
#' Revokes the saved R session token on the VPro account server (best-effort)
#' and removes `r_auth_session.json` from [vpro_config_dir()]. Never modifies
#' VPro Desktop's own session file.
#'
#' @param server Optional VPro server base URL override used when revoking the
#'   token. Defaults to the server stored in the saved R session.
#' @param revoke Logical; if `TRUE` (default), asks the server to revoke the
#'   refresh token before removing the local R session file.
#' @return Invisibly returns a list with `signed_out`, `revoked`,
#'   `session_removed`, and `server`.
#' @seealso [vpro_login()], [vpro_auth_status()]
#' @export
vpro_logout <- function(server = NULL, revoke = TRUE) {
  revoke <- vpro_pg_validate_flag(revoke, "revoke")
  config_dir <- vpro_config_dir()
  sess_path <- vpro_auth_session_path(config_dir = config_dir, filename = .vpro_r_auth_session_file)
  sess <- vpro_read_r_auth_session(config_dir = config_dir)

  target_srv <- if (!is.null(server)) {
    vpro_resolve_auth_server_url(server)
  } else if (!is.null(sess)) {
    tryCatch(
      vpro_validate_auth_server_url(vpro_auth_scalar_chr(sess$serverUrl, vpro_resolve_auth_server_url(NULL))),
      error = function(e) vpro_resolve_auth_server_url(NULL)
    )
  } else {
    vpro_resolve_auth_server_url(NULL)
  }

  revoked_ok <- FALSE
  if (isTRUE(revoke) && !is.null(sess)) {
    refresh_tok <- vpro_auth_scalar_chr(sess$refreshToken, "")
    if (nzchar(refresh_tok)) {
      revoked_ok <- isTRUE(tryCatch(
        {
          vpro_cloud_http_json(
            method = "POST",
            url = paste0(target_srv, "/api/auth/logout"),
            body = list(refreshToken = refresh_tok),
            bearer_token = NULL,
            timeout = 5,
            secrets = c(refresh_tok, vpro_auth_scalar_chr(sess$accessToken, ""))
          )
          TRUE
        },
        error = function(e) FALSE
      ))
    }
  }

  removed <- FALSE
  if (file.exists(sess_path)) {
    unlink(sess_path, force = TRUE)
    removed <- !file.exists(sess_path)
  }

  invisible(list(
    signed_out = TRUE,
    revoked = revoked_ok,
    session_removed = removed,
    server = target_srv
  ))
}

#' Inspect the current VPro cloud account sign-in status
#'
#' Checks active cloud authentication without opening network connections or
#' printing tokens. Resolves credentials in order:
#' 1. `VPRO_AUTH_ACCESS_TOKEN` environment variable (`source = "env"`).
#' 2. Saved R session in `r_auth_session.json` (`source = "r_session"`).
#' 3. Unexpired read-only VPro Desktop access token from `auth_session.json`
#'    (`source = "desktop_readonly"`), without reading or renewing Desktop's
#'    refresh token.
#' 4. Not signed in (`source = "none"`).
#'
#' @param server Optional VPro server base URL to match against saved sessions.
#' @return An S3 object of class `vpro_auth_status` containing `signed_in`,
#'   `email`, `display_name`, `role`, `user_id`, `server`, `expires_at`,
#'   `offline_expires_at`, `source`, and `token_expired`.
#' @seealso [vpro_login()], [vpro_logout()], [vpro_master_connect()]
#' @export
vpro_auth_status <- function(server = NULL) {
  vpro_auth_status_impl(server = server, config_dir = vpro_config_dir())
}

#' Print a `vpro_auth_status` account summary
#'
#' @param x A `vpro_auth_status` object returned by [vpro_login()] or
#'   [vpro_auth_status()].
#' @param ... Unused additional arguments.
#' @return `x`, invisibly.
#' @export
print.vpro_auth_status <- function(x, ...) {
  state_lbl <- if (isTRUE(x$signed_in)) "signed in" else "signed out"
  role_lbl <- if (!is.na(x$role) && nzchar(x$role)) x$role else "none"
  email_lbl <- if (!is.na(x$email) && nzchar(x$email)) x$email else "<none>"
  name_lbl <- if (!is.na(x$display_name) && nzchar(x$display_name)) paste0(x$display_name, " <", email_lbl, ">") else email_lbl
  srv_lbl <- if (!is.na(x$server) && nzchar(x$server)) x$server else "<unset>"
  exp_lbl <- if (!is.na(x$expires_at) && nzchar(x$expires_at)) x$expires_at else "<unknown>"

  cli::cli_h3(.vpro_cli_escape(paste0("vpro_auth_status [", state_lbl, "] (", role_lbl, ")")))
  cli::cli_bullets(c(
    "*" = .vpro_cli_escape(paste0("Account: ", name_lbl)),
    "*" = .vpro_cli_escape(paste0("Server: ", srv_lbl)),
    "*" = .vpro_cli_escape(paste0("Source: ", x$source, " | Expires: ", exp_lbl))
  ))
  invisible(x)
}
