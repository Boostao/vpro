# HTTPS Cloud Sync Client (/api/auth/* and /api/cloud/v1/*) -------------------

vpro_require_curl <- function() {
  if (!requireNamespace("curl", quietly = TRUE)) {
    cli::cli_abort(
      c(
        "The {.pkg curl} package is required to connect to VPro cloud services.",
        "i" = "Install it with {.code install.packages(\"curl\")}."
      ),
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  invisible(TRUE)
}

vpro_cloud_user_agent <- function() {
  ver <- tryCatch(as.character(utils::packageVersion("vpro")), error = function(e) "2.0.0")
  paste0("vpro-r/", ver)
}

vpro_cloud_normalize_headers <- function(hdrs) {
  if (is.null(hdrs) || length(hdrs) == 0L) {
    return(stats::setNames(character(0L), character(0L)))
  }
  if (is.list(hdrs)) {
    nms <- names(hdrs)
    if (is.null(nms)) {
      return(stats::setNames(character(0L), character(0L)))
    }
    vals <- vapply(
      hdrs,
      function(v) {
        if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) "" else trimws(as.character(v[[1L]]))
      },
      character(1L),
      USE.NAMES = FALSE
    )
    out <- stats::setNames(vals, tolower(trimws(nms)))
  } else {
    nms <- names(hdrs)
    if (is.null(nms)) {
      return(stats::setNames(character(0L), character(0L)))
    }
    out <- stats::setNames(trimws(as.character(hdrs)), tolower(trimws(nms)))
  }
  keep <- nzchar(names(out))
  out <- out[keep]
  if (length(out) > 1L) {
    out <- out[!duplicated(names(out), fromLast = TRUE)]
  }
  out
}

vpro_cloud_header_val <- function(headers, name) {
  if (is.null(headers) || length(headers) == 0L) {
    return(NA_character_)
  }
  key <- tolower(trimws(as.character(name[[1L]])))
  if (!(key %in% names(headers))) {
    return(NA_character_)
  }
  v <- trimws(as.character(headers[[key]]))
  if (is.na(v) || !nzchar(v)) NA_character_ else v
}

vpro_cloud_header_int <- function(headers, name) {
  v <- vpro_cloud_header_val(headers, name)
  if (is.na(v)) {
    return(NA_integer_)
  }
  num <- suppressWarnings(as.double(v))
  if (is.na(num) || !is.finite(num)) {
    return(NA_integer_)
  }
  if (abs(num) <= .Machine$integer.max) as.integer(num) else num
}

vpro_cloud_build_url <- function(base_url, path = "", query = NULL) {
  u <- paste0(sub("/+$", "", base_url), path)
  if (is.null(query) || length(query) == 0L) {
    return(u)
  }
  nms <- names(query)
  parts <- character(0L)
  for (i in seq_along(query)) {
    k <- nms[[i]]
    v <- query[[i]]
    if (is.null(k) || !nzchar(k) || is.null(v) || length(v) == 0L || is.na(v[[1L]])) {
      next
    }
    vs <- trimws(as.character(v[[1L]]))
    if (!nzchar(vs)) {
      next
    }
    parts <- c(
      parts,
      paste0(
        utils::URLencode(k, reserved = TRUE),
        "=",
        utils::URLencode(vs, reserved = TRUE)
      )
    )
  }
  if (length(parts) == 0L) u else paste0(u, "?", paste(parts, collapse = "&"))
}

vpro_cloud_parse_error_body <- function(raw_body) {
  if (is.null(raw_body) || length(raw_body) == 0L) {
    return(list(error = "", code = ""))
  }
  txt <- if (is.raw(raw_body)) {
    tryCatch(rawToChar(raw_body), error = function(e) "")
  } else {
    paste(as.character(raw_body), collapse = "\n")
  }
  txt <- trimws(txt)
  if (!nzchar(txt)) {
    return(list(error = "", code = ""))
  }
  parsed <- tryCatch(jsonlite::fromJSON(txt, simplifyVector = TRUE), error = function(e) NULL)
  if (is.list(parsed)) {
    err_msg <- vpro_auth_scalar_chr(parsed$error, "")
    err_code <- vpro_auth_scalar_chr(parsed$code, "")
    if (nzchar(err_msg) || nzchar(err_code)) {
      return(list(error = err_msg, code = err_code))
    }
  }
  snippet <- if (nchar(txt) > 300L) paste0(substr(txt, 1L, 300L), "...") else txt
  list(error = snippet, code = "")
}

vpro_cloud_abort_http <- function(status, raw_body, action = "VPro cloud request", secrets = character()) {
  st_int <- suppressWarnings(as.integer(status[[1L]]))
  if (is.na(st_int)) {
    st_int <- 0L
  }
  parsed <- vpro_cloud_parse_error_body(raw_body)
  code_str <- tolower(trimws(parsed$code))
  msg_clean <- vpro_redact_auth_secrets(parsed$error, secrets = secrets)
  if (!nzchar(msg_clean)) {
    msg_clean <- paste0("Server returned HTTP ", st_int, ".")
  }

  headline <- if (nzchar(code_str)) {
    paste0(action, " failed [", code_str, ", HTTP ", st_int, "]: ", msg_clean)
  } else {
    paste0(action, " failed (HTTP ", st_int, "): ", msg_clean)
  }

  extra_hint <- switch(
    code_str,
    unauthorized = "Sign in again with vpro_login() or verify your VPRO_AUTH_ACCESS_TOKEN.",
    account_disabled = "This VPro account has been disabled. Contact a BEC program administrator.",
    forbidden = "Your VPro account role does not permit this operation.",
    redaction_metadata_missing = "The server cannot verify rare-plant conservation metadata and refused to return plot coordinates.",
    conflict = "Re-run vpro_staging_diff() to refresh the merge preview before retrying.",
    ""
  )

  msg_vec <- if (nzchar(extra_hint)) {
    c(.vpro_cli_escape(headline), "i" = .vpro_cli_escape(extra_hint))
  } else {
    .vpro_cli_escape(headline)
  }

  cls <- c(
    if (nzchar(code_str)) paste0("vpro_cloud_code_", code_str),
    paste0("vpro_cloud_http_", st_int),
    "vpro_error_cloud",
    "vpro_error"
  )
  cli::cli_abort(
    msg_vec,
    class = cls,
    http_status = st_int,
    api_code = code_str
  )
}

vpro_cloud_perform_curl <- function(req, secrets = character()) {
  vpro_require_curl()

  h <- curl::new_handle()
  timeout_s <- max(1L, as.integer(ceiling(if (is.null(req$timeout)) 60 else req$timeout)))
  curl::handle_setopt(
    h,
    customrequest = toupper(as.character(req$method[[1L]])),
    timeout = timeout_s,
    connecttimeout = min(15L, timeout_s),
    followlocation = FALSE,
    useragent = vpro_cloud_user_agent()
  )

  hdr_list <- as.list(req$headers)
  if (length(hdr_list) > 0L) {
    curl::handle_setheaders(h, .list = hdr_list)
  }

  if (!is.null(req$multipart) && length(req$multipart) > 0L) {
    form_parts <- list()
    mp_names <- names(req$multipart)
    for (i in seq_along(req$multipart)) {
      part <- req$multipart[[i]]
      nm <- mp_names[[i]]
      if (is.list(part) && !is.null(part$path)) {
        form_parts[[nm]] <- curl::form_file(
          path = part$path,
          type = part$type,
          name = part$filename
        )
      } else if (is.list(part) && !is.null(part$value)) {
        form_parts[[nm]] <- curl::form_data(
          value = part$value,
          type = part$type
        )
      } else {
        form_parts[[nm]] <- curl::form_data(as.character(part[[1L]]))
      }
    }
    curl::handle_setform(h, .list = form_parts)
  } else if (!is.null(req$body_raw)) {
    curl::handle_setopt(
      h,
      postfields = req$body_raw,
      postfieldsize = length(req$body_raw)
    )
  }

  res <- tryCatch(
    {
      if (!is.null(req$dest_file)) {
        curl::curl_fetch_disk(req$url, path = req$dest_file, handle = h)
      } else {
        curl::curl_fetch_memory(req$url, handle = h)
      }
    },
    error = function(e) {
      if (!is.null(req$dest_file) && file.exists(req$dest_file)) {
        unlink(req$dest_file, force = TRUE)
      }
      clean_msg <- vpro_redact_auth_secrets(conditionMessage(e), secrets = secrets)
      cli::cli_abort(
        .vpro_cli_escape(paste0("Network request to VPro cloud server failed: ", clean_msg)),
        class = c("vpro_error_cloud", "vpro_error"),
        parent = NA
      )
    }
  )

  parsed_hdrs <- tryCatch(
    vpro_cloud_normalize_headers(curl::parse_headers_list(res$headers)),
    error = function(e) stats::setNames(character(0L), character(0L))
  )

  body_out <- raw(0L)
  dest_out <- req$dest_file
  if (!is.null(req$dest_file)) {
    if (res$status_code >= 400L && file.exists(req$dest_file)) {
      sz <- min(65536, as.double(file.info(req$dest_file)$size))
      if (!is.na(sz) && sz > 0) {
        body_out <- readBin(req$dest_file, what = "raw", n = as.integer(sz))
      }
      unlink(req$dest_file, force = TRUE)
      dest_out <- NULL
    } else if (identical(as.integer(res$status_code), 304L) && file.exists(req$dest_file)) {
      unlink(req$dest_file, force = TRUE)
      dest_out <- NULL
    }
  } else if (is.raw(res$content)) {
    body_out <- res$content
  }

  list(
    status = as.integer(res$status_code),
    headers = parsed_hdrs,
    body = body_out,
    dest_file = dest_out
  )
}

vpro_cloud_dispatch_http <- function(req, secrets = character()) {
  hook <- getOption("vpro.cloud_http_fn", NULL)
  if (is.function(hook)) {
    raw_resp <- tryCatch(
      do.call(hook, list(req)),
      error = function(e) {
        clean_msg <- vpro_redact_auth_secrets(conditionMessage(e), secrets = secrets)
        cli::cli_abort(
          .vpro_cli_escape(paste0("VPro cloud request failed: ", clean_msg)),
          class = c("vpro_error_cloud", "vpro_error"),
          parent = NA
        )
      }
    )
    if (!is.list(raw_resp) || is.null(raw_resp$status)) {
      cli::cli_abort(
        "Mock HTTP transport hook must return a list containing {.field status}.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    body_raw <- if (is.null(raw_resp$body)) {
      raw(0L)
    } else if (is.raw(raw_resp$body)) {
      raw_resp$body
    } else if (is.character(raw_resp$body)) {
      charToRaw(enc2utf8(paste(raw_resp$body, collapse = "\n")))
    } else {
      charToRaw(enc2utf8(as.character(jsonlite::toJSON(raw_resp$body, auto_unbox = TRUE, null = "null", digits = NA))))
    }
    return(list(
      status = as.integer(raw_resp$status[[1L]]),
      headers = vpro_cloud_normalize_headers(raw_resp$headers),
      body = body_raw,
      dest_file = if (!is.null(raw_resp$dest_file)) raw_resp$dest_file else req$dest_file
    ))
  }
  vpro_cloud_perform_curl(req, secrets = secrets)
}

vpro_cloud_http_json <- function(
  method,
  url,
  body = NULL,
  query = NULL,
  headers = character(),
  bearer_token = NULL,
  timeout = 30,
  accept_status = c(200L, 201L),
  action = "VPro cloud request",
  secrets = character(),
  simplify_vector = TRUE
) {
  full_url <- vpro_cloud_build_url(url, "", query = query)
  req_headers <- c(Accept = "application/json")
  if (length(headers) > 0L) {
    for (nm in names(headers)) {
      req_headers[[nm]] <- as.character(headers[[nm]])
    }
  }
  all_secrets <- secrets
  if (!is.null(bearer_token) && nzchar(bearer_token)) {
    req_headers[["Authorization"]] <- paste0("Bearer ", bearer_token)
    all_secrets <- c(all_secrets, bearer_token)
  }

  body_raw <- NULL
  if (!is.null(body)) {
    json_str <- if (is.character(body) && length(body) == 1L && inherits(body, "json")) {
      as.character(body)
    } else {
      as.character(jsonlite::toJSON(body, auto_unbox = TRUE, null = "null", na = "null", digits = NA))
    }
    body_raw <- charToRaw(enc2utf8(json_str))
    req_headers[["Content-Type"]] <- "application/json"
  }

  req <- list(
    method = toupper(method),
    url = full_url,
    headers = req_headers,
    body_raw = body_raw,
    multipart = NULL,
    dest_file = NULL,
    timeout = timeout
  )
  resp <- vpro_cloud_dispatch_http(req, secrets = all_secrets)

  if (identical(resp$status, 304L) && (304L %in% accept_status)) {
    return(list(.not_modified = TRUE, .status = 304L, .headers = resp$headers))
  }
  if (!(resp$status %in% as.integer(accept_status))) {
    vpro_cloud_abort_http(resp$status, resp$body, action = action, secrets = all_secrets)
  }

  if (length(resp$body) == 0L) {
    return(list())
  }
  txt <- rawToChar(resp$body)
  if (!nzchar(trimws(txt))) {
    return(list())
  }
  tryCatch(
    jsonlite::fromJSON(txt, simplifyVector = simplify_vector),
    error = function(e) {
      cli::cli_abort(
        .vpro_cli_escape(paste0(action, " returned invalid JSON: ", conditionMessage(e))),
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
  )
}

vpro_cloud_request_auth <- function(
  pg,
  method,
  path,
  body = NULL,
  query = NULL,
  headers = character(),
  multipart = NULL,
  dest_file = NULL,
  accept_status = c(200L, 201L),
  timeout = NULL,
  action = "VPro cloud request",
  simplify_vector = TRUE,
  parse_json = is.null(dest_file)
) {
  vpro_assert_pg_conn(pg)
  server_url <- pg$server
  config_dir <- if (!is.null(pg$config_dir) && nzchar(pg$config_dir)) pg$config_dir else vpro_config_dir()
  eff_timeout <- if (!is.null(timeout)) {
    as.numeric(timeout)
  } else if (!is.null(pg$timeout) && is.finite(pg$timeout)) {
    as.numeric(pg$timeout)
  } else {
    60
  }

  full_url <- vpro_cloud_build_url(server_url, path, query = query)
  body_raw <- NULL
  base_headers <- character()
  if (isTRUE(parse_json)) {
    base_headers[["Accept"]] <- "application/json"
  }
  if (length(headers) > 0L) {
    for (nm in names(headers)) {
      base_headers[[nm]] <- as.character(headers[[nm]])
    }
  }
  if (!is.null(body) && is.null(multipart)) {
    json_str <- if (is.character(body) && length(body) == 1L && inherits(body, "json")) {
      as.character(body)
    } else {
      as.character(jsonlite::toJSON(body, auto_unbox = TRUE, null = "null", na = "null", digits = NA))
    }
    body_raw <- charToRaw(enc2utf8(json_str))
    base_headers[["Content-Type"]] <- "application/json"
  }

  send_once <- function(auth_info) {
    req_hdrs <- base_headers
    req_hdrs[["Authorization"]] <- paste0("Bearer ", auth_info$token)
    req <- list(
      method = toupper(method),
      url = full_url,
      headers = req_hdrs,
      body_raw = body_raw,
      multipart = multipart,
      dest_file = dest_file,
      timeout = eff_timeout
    )
    vpro_cloud_dispatch_http(req, secrets = c(auth_info$token))
  }

  auth_info <- vpro_auth_resolve_bearer(
    server = server_url,
    config_dir = config_dir,
    force_refresh = FALSE,
    timeout = min(30, eff_timeout)
  )
  resp <- send_once(auth_info)
  secrets_seen <- c(auth_info$token)

  if (identical(resp$status, 401L) && isTRUE(auth_info$can_refresh)) {
    auth_info <- vpro_auth_resolve_bearer(
      server = server_url,
      config_dir = config_dir,
      force_refresh = TRUE,
      timeout = min(30, eff_timeout)
    )
    secrets_seen <- c(secrets_seen, auth_info$token)
    resp <- send_once(auth_info)
  }

  if (identical(resp$status, 304L) && (304L %in% as.integer(accept_status))) {
    return(list(.not_modified = TRUE, status = 304L, headers = resp$headers, dest_file = NULL))
  }
  if (!(resp$status %in% as.integer(accept_status))) {
    vpro_cloud_abort_http(resp$status, resp$body, action = action, secrets = secrets_seen)
  }

  if (!isTRUE(parse_json)) {
    return(resp)
  }

  if (length(resp$body) == 0L) {
    return(list())
  }
  txt <- rawToChar(resp$body)
  if (!nzchar(trimws(txt))) {
    return(list())
  }
  parsed <- tryCatch(
    jsonlite::fromJSON(txt, simplifyVector = simplify_vector),
    error = function(e) {
      cli::cli_abort(
        .vpro_cli_escape(paste0(action, " returned invalid JSON: ", conditionMessage(e))),
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
  )
  parsed
}

# Streaming Gzip & SHA-256 Verification Helpers -------------------------------

vpro_gzip_file_to <- function(src_path, dest_gz_path) {
  in_con <- file(src_path, open = "rb")
  on.exit(close(in_con), add = TRUE)
  out_con <- gzfile(dest_gz_path, open = "wb")
  on.exit(close(out_con), add = TRUE)
  chunk_n <- 1048576L
  repeat {
    buf <- readBin(in_con, what = "raw", n = chunk_n)
    if (length(buf) == 0L) {
      break
    }
    writeBin(buf, out_con)
  }
  invisible(dest_gz_path)
}

vpro_gunzip_file_to <- function(src_gz_path, dest_path) {
  if (!file.exists(src_gz_path) || is.na(file.info(src_gz_path)$size) || file.info(src_gz_path)$size < 2) {
    cli::cli_abort(
      "Downloaded archive file is empty or unreadable.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  hdr_con <- file(src_gz_path, open = "rb")
  magic <- tryCatch(readBin(hdr_con, what = "raw", n = 2L), finally = close(hdr_con))
  is_gzip <- length(magic) == 2L && identical(magic, as.raw(c(0x1f, 0x8b)))
  if (!is_gzip) {
    cli::cli_abort(
      "Downloaded cloud database archive is not a valid gzip stream.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  tryCatch(
    {
      in_con <- NULL
      out_con <- NULL
      tryCatch(
        {
          in_con <- gzfile(src_gz_path, open = "rb")
          out_con <- file(dest_path, open = "wb")
          chunk_n <- 1048576L
          repeat {
            buf <- readBin(in_con, what = "raw", n = chunk_n)
            if (length(buf) == 0L) {
              break
            }
            writeBin(buf, out_con)
          }
        },
        finally = {
          if (!is.null(out_con)) {
            tryCatch(close(out_con), error = function(e) NULL)
          }
          if (!is.null(in_con)) {
            tryCatch(close(in_con), error = function(e) NULL)
          }
        }
      )
    },
    error = function(e) {
      unlink(dest_path, force = TRUE)
      cli::cli_abort(
        .vpro_cli_escape(paste0("Failed to decompress downloaded database archive: ", conditionMessage(e))),
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
  )
  invisible(dest_path)
}

vpro_verify_file_sha256 <- function(path, expected_sha256, label = "downloaded file") {
  actual <- tolower(trimws(unname(as.character(vpro_sha256_file(path)))))
  if (!is.null(expected_sha256) && length(expected_sha256) == 1L && !is.na(expected_sha256) && nzchar(trimws(expected_sha256))) {
    exp_norm <- tolower(trimws(as.character(expected_sha256)))
    if (!vpro_same_hash(actual, exp_norm)) {
      cli::cli_abort(
        "Checksum mismatch for {label} (expected {.val {exp_norm}}, got {.val {actual}}).",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
  }
  actual
}

# Shared Cloud Subset Filter & Tabular JSON Decoders --------------------------

vpro_cloud_validate_bbox <- function(bbox) {
  if (is.null(bbox)) {
    return(NULL)
  }
  if (
    inherits(bbox, "bbox") ||
      (is.numeric(bbox) && !is.null(names(bbox)) && all(c("xmin", "ymin", "xmax", "ymax") %in% names(bbox)))
  ) {
    bbox_clean <- as.double(c(bbox[["xmin"]], bbox[["ymin"]], bbox[["xmax"]], bbox[["ymax"]]))
  } else if (is.numeric(bbox) && length(bbox) == 4L) {
    bbox_clean <- as.double(bbox)
  } else {
    cli::cli_abort(
      "{.arg bbox} must be a numeric vector of length 4 {.code c(min_lon, min_lat, max_lon, max_lat)} or an {.cls sf} {.cls bbox} object.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (anyNA(bbox_clean) || any(!is.finite(bbox_clean))) {
    cli::cli_abort(
      "{.arg bbox} coordinates must be finite numbers.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (bbox_clean[[1L]] > bbox_clean[[3L]] || bbox_clean[[2L]] > bbox_clean[[4L]]) {
    cli::cli_abort(
      "{.arg bbox} requires {.code min_lon <= max_lon} and {.code min_lat <= max_lat}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  bbox_clean
}

vpro_cloud_subset_filter <- function(
  zones = NULL,
  subzones = NULL,
  project_ids = NULL,
  plots = NULL,
  bbox = NULL,
  limit = NULL,
  allow_full = FALSE
) {
  allow_full <- vpro_pg_validate_flag(allow_full, "allow_full")
  limit_int <- vpro_pg_validate_limit(limit, allow_null = TRUE)

  zones_clean <- vpro_pg_clean_tokens(zones, "zones")
  subzones_clean <- vpro_pg_clean_tokens(subzones, "subzones")
  project_ids_clean <- vpro_pg_clean_tokens(project_ids, "project_ids")
  plots_clean <- vpro_pg_clean_tokens(plots, "plots")
  bbox_clean <- vpro_cloud_validate_bbox(bbox)

  has_filter <- length(zones_clean) > 0L ||
    length(subzones_clean) > 0L ||
    length(project_ids_clean) > 0L ||
    length(plots_clean) > 0L ||
    !is.null(bbox_clean)

  if (!has_filter && is.null(limit_int) && !isTRUE(allow_full)) {
    cli::cli_abort(
      c(
        "At least one subset filter is required before querying {.code BECMaster}.",
        "i" = "Supply {.arg zones}, {.arg subzones}, {.arg project_ids}, {.arg plots}, {.arg bbox}, a positive {.arg limit}, or set {.code allow_full = TRUE}."
      ),
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  filt <- stats::setNames(list(), character(0L))
  if (length(zones_clean) > 0L) filt$zones <- I(zones_clean)
  if (length(subzones_clean) > 0L) filt$subzones <- I(subzones_clean)
  if (length(project_ids_clean) > 0L) filt$projectIds <- I(project_ids_clean)
  if (length(plots_clean) > 0L) filt$plotNumbers <- I(plots_clean)
  if (!is.null(bbox_clean)) filt$bbox <- I(bbox_clean)
  if (!is.null(limit_int)) filt$limit <- as.integer(limit_int)
  if (isTRUE(allow_full)) filt$allowFullCheckout <- TRUE
  filt
}

vpro_cloud_empty_col_for_type <- function(col_name, type_hint) {
  if (tolower(col_name) %in% c("plotnumber", "plot")) {
    return(character(0L))
  }
  th <- tolower(trimws(ifelse(is.na(type_hint), "", as.character(type_hint))))
  if (th %in% c("bool", "boolean")) {
    return(logical(0L))
  }
  if (th %in% c("int", "int2", "int4", "integer", "smallint")) {
    return(integer(0L))
  }
  if (th %in% c("int8", "bigint", "float", "float4", "float8", "double", "double precision", "real", "numeric")) {
    return(numeric(0L))
  }
  character(0L)
}

vpro_cloud_decode_col <- function(col_vals, col_name, type_hint = NA_character_) {
  n <- length(col_vals)
  if (n == 0L) {
    return(vpro_cloud_empty_col_for_type(col_name, type_hint))
  }
  force_char <- tolower(col_name) %in% c("plotnumber", "plot")
  th <- tolower(trimws(ifelse(is.na(type_hint), "", as.character(type_hint))))

  is_missing <- vapply(col_vals, function(v) is.null(v) || length(v) == 0L || is.na(v[[1L]]), logical(1L))
  if (all(is_missing)) {
    if (force_char || th %in% c("", "text", "varchar", "char", "uuid", "timestamp", "timestamptz", "string")) {
      return(rep(NA_character_, n))
    }
    if (th %in% c("bool", "boolean")) {
      return(rep(NA, n))
    }
    if (th %in% c("int", "int2", "int4", "integer", "smallint")) {
      return(rep(NA_integer_, n))
    }
    return(rep(NA_real_, n))
  }

  first_non <- col_vals[[which(!is_missing)[[1L]]]][[1L]]
  want_char <- force_char ||
    th %in% c("text", "varchar", "char", "uuid", "timestamp", "timestamptz", "string") ||
    (!nzchar(th) && is.character(first_non))
  if (want_char) {
    out <- rep(NA_character_, n)
    out[!is_missing] <- vapply(col_vals[!is_missing], function(v) as.character(v[[1L]]), character(1L))
    return(out)
  }

  if (th %in% c("bool", "boolean") || (!nzchar(th) && is.logical(first_non))) {
    out <- rep(NA, n)
    raw_non <- lapply(col_vals[!is_missing], `[[`, 1L)
    if (all(vapply(raw_non, is.logical, logical(1L)))) {
      out[!is_missing] <- unlist(raw_non, use.names = FALSE)
    } else {
      out[!is_missing] <- vpro_access_to_logical(vapply(raw_non, as.character, character(1L)))
    }
    return(out)
  }

  if (th %in% c("int", "int2", "int4", "integer", "smallint")) {
    out <- rep(NA_integer_, n)
    out[!is_missing] <- vapply(col_vals[!is_missing], function(v) suppressWarnings(as.integer(v[[1L]])), integer(1L))
    return(out)
  }

  if (th %in% c("int8", "bigint", "float", "float4", "float8", "double", "double precision", "real", "numeric") || is.numeric(first_non)) {
    out <- rep(NA_real_, n)
    out[!is_missing] <- vapply(col_vals[!is_missing], function(v) suppressWarnings(as.double(v[[1L]])), numeric(1L))
    if (th %in% c("int8", "bigint") && all(is.na(out) | (abs(out) <= .Machine$integer.max & out == trunc(out)))) {
      return(as.integer(out))
    }
    return(out)
  }

  out <- rep(NA_character_, n)
  out[!is_missing] <- vapply(col_vals[!is_missing], function(v) as.character(v[[1L]]), character(1L))
  out
}

vpro_cloud_rows_to_df <- function(columns, rows, types = NULL) {
  cols <- if (is.null(columns)) character(0L) else as.character(unlist(columns, use.names = FALSE))
  if (length(cols) == 0L) {
    return(data.frame(stringsAsFactors = FALSE))
  }
  types_vec <- if (!is.null(types) && length(types) >= length(cols)) {
    as.character(unlist(types, use.names = FALSE))[seq_along(cols)]
  } else {
    rep(NA_character_, length(cols))
  }
  row_list <- if (is.null(rows) || length(rows) == 0L) list() else rows

  out_cols <- vector("list", length(cols))
  names(out_cols) <- cols
  for (j in seq_along(cols)) {
    col_vals <- if (length(row_list) == 0L) {
      list()
    } else {
      lapply(row_list, function(r) if (is.list(r) && length(r) >= j) r[[j]] else if (!is.list(r) && length(r) >= j) r[[j]] else NULL)
    }
    out_cols[[j]] <- vpro_cloud_decode_col(col_vals, cols[[j]], types_vec[[j]])
  }
  as.data.frame(out_cols, stringsAsFactors = FALSE, check.names = FALSE)
}
