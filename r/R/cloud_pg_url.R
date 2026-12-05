# PostgreSQL Dotenv, URL Parsing, Loopback & TLS Validation ------------------

.vpro_valid_sslmodes <- c(
  "disable",
  "allow",
  "prefer",
  "require",
  "verify-ca",
  "verify-full"
)

.vpro_genesis_audit_hash <- strrep("0", 64L)

vpro_parse_dotenv <- function(lines) {
  out <- stats::setNames(character(0L), character(0L))
  if (is.null(lines) || length(lines) == 0L) {
    return(out)
  }
  chr <- as.character(lines)
  chr <- chr[!is.na(chr)]
  if (length(chr) == 0L) {
    return(out)
  }
  raw_lines <- unlist(strsplit(chr, "\r?\n", perl = TRUE), use.names = FALSE)
  for (raw_line in raw_lines) {
    line <- trimws(raw_line)
    if (!nzchar(line) || startsWith(line, "#")) {
      next
    }
    line <- trimws(sub("^export[[:space:]]+", "", line))
    eq_pos <- regexpr("=", line, fixed = TRUE)[[1L]]
    if (eq_pos <= 1L) {
      next
    }
    key <- trimws(substr(line, 1L, eq_pos - 1L))
    val <- trimws(substring(line, eq_pos + 1L))
    n_val <- nchar(val)
    if (
      n_val >= 2L &&
        ((startsWith(val, '"') && endsWith(val, '"')) ||
          (startsWith(val, "'") && endsWith(val, "'")))
    ) {
      val <- substr(val, 2L, n_val - 1L)
    } else {
      hash_pos <- regexpr("[[:space:]]#", val)[[1L]]
      if (hash_pos > 0L) {
        val <- trimws(substr(val, 1L, hash_pos - 1L))
      }
    }
    if (nzchar(key)) {
      out[key] <- val
    }
  }
  out
}

vpro_urldecode_safe <- function(s) {
  if (is.null(s) || length(s) == 0L || is.na(s[[1L]]) || !nzchar(s[[1L]])) {
    return("")
  }
  str <- as.character(s[[1L]])
  if (!grepl("%", str, fixed = TRUE)) {
    return(str)
  }
  if (grepl("^(?:[^%]|%[0-9A-Fa-f]{2})*$", str, perl = TRUE)) {
    return(utils::URLdecode(str))
  }
  m <- gregexpr("(?:%[0-9A-Fa-f]{2})+", str, perl = TRUE)
  regmatches(str, m) <- lapply(regmatches(str, m), function(chunks) {
    vapply(chunks, utils::URLdecode, character(1L), USE.NAMES = FALSE)
  })
  str
}

vpro_split_char <- function(s, sep) {
  if (!nzchar(s)) {
    return("")
  }
  parts <- strsplit(s, sep, fixed = TRUE)[[1L]]
  if (endsWith(s, sep)) {
    parts <- c(parts, "")
  }
  parts
}

vpro_validate_url_port_token <- function(port_tok) {
  if (!grepl("^[0-9]+$", port_tok)) {
    cli::cli_abort(
      "Invalid port in PostgreSQL URL (must be an integer in 1..65535).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  port_num <- suppressWarnings(as.integer(port_tok))
  if (is.na(port_num) || port_num < 1L || port_num > 65535L) {
    cli::cli_abort(
      "Invalid port in PostgreSQL URL (must be an integer in 1..65535).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  port_num
}

vpro_parse_pg_url_impl <- function(raw_url) {
  if (!is.character(raw_url) || length(raw_url) != 1L || is.na(raw_url) || !nzchar(trimws(raw_url))) {
    cli::cli_abort(
      "PostgreSQL connection URL must be a non-empty character string.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  u <- trimws(raw_url)
  if (!grepl("^postgres(?:ql)?://", u, ignore.case = TRUE, perl = TRUE)) {
    cli::cli_abort(
      "Invalid PostgreSQL URL scheme (expected {.code postgres://} or {.code postgresql://}).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  rest <- sub("^postgres(?:ql)?://", "", u, ignore.case = TRUE, perl = TRUE)

  q_pos <- regexpr("?", rest, fixed = TRUE)[[1L]]
  if (q_pos > 0L) {
    auth_path <- substr(rest, 1L, q_pos - 1L)
    query_str <- substring(rest, q_pos + 1L)
  } else {
    auth_path <- rest
    query_str <- ""
  }

  slash_pos <- regexpr("/", auth_path, fixed = TRUE)[[1L]]
  if (slash_pos > 0L) {
    authority <- substr(auth_path, 1L, slash_pos - 1L)
    path_str <- substring(auth_path, slash_pos + 1L)
  } else {
    authority <- auth_path
    path_str <- ""
  }

  at_locs <- gregexpr("@", authority, fixed = TRUE)[[1L]]
  if (at_locs[[1L]] > 0L) {
    last_at <- at_locs[[length(at_locs)]]
    userinfo <- substr(authority, 1L, last_at - 1L)
    hostport <- substring(authority, last_at + 1L)
    colon_pos <- regexpr(":", userinfo, fixed = TRUE)[[1L]]
    if (colon_pos > 0L) {
      user <- vpro_urldecode_safe(substr(userinfo, 1L, colon_pos - 1L))
      password <- vpro_urldecode_safe(substring(userinfo, colon_pos + 1L))
    } else {
      user <- vpro_urldecode_safe(userinfo)
      password <- ""
    }
  } else {
    hostport <- authority
    user <- ""
    password <- ""
  }

  port_str <- ""
  if (nzchar(hostport)) {
    hp_parts <- vpro_split_char(hostport, ",")
    item_hosts <- character(length(hp_parts))
    item_ports <- character(length(hp_parts))
    for (idx in seq_along(hp_parts)) {
      hp_item <- hp_parts[[idx]]
      if (!nzchar(hp_item)) {
        item_hosts[[idx]] <- ""
        item_ports[[idx]] <- ""
      } else if (startsWith(hp_item, "[")) {
        close_br <- regexpr("]", hp_item, fixed = TRUE)[[1L]]
        if (close_br <= 1L) {
          cli::cli_abort(
            "Malformed bracketed IPv6 host in PostgreSQL URL.",
            class = c("vpro_error_cloud", "vpro_error")
          )
        }
        item_hosts[[idx]] <- vpro_urldecode_safe(substr(hp_item, 2L, close_br - 1L))
        after_br <- substring(hp_item, close_br + 1L)
        if (startsWith(after_br, ":") && nchar(after_br) > 1L) {
          item_ports[[idx]] <- substring(after_br, 2L)
        } else if (nzchar(after_br)) {
          cli::cli_abort(
            "Malformed port specification in PostgreSQL URL.",
            class = c("vpro_error_cloud", "vpro_error")
          )
        }
      } else {
        if (grepl("[\\[\\]]", hp_item)) {
          cli::cli_abort(
            "Malformed bracketed IPv6 host in PostgreSQL URL.",
            class = c("vpro_error_cloud", "vpro_error")
          )
        }
        colons <- gregexpr(":", hp_item, fixed = TRUE)[[1L]]
        if (colons[[1L]] > 0L) {
          if (length(colons) > 1L) {
            cli::cli_abort(
              "Malformed IPv6 host in PostgreSQL URL (enclose IPv6 literals in [...] brackets).",
              class = c("vpro_error_cloud", "vpro_error")
            )
          }
          colon_pos <- colons[[1L]]
          item_hosts[[idx]] <- vpro_urldecode_safe(substr(hp_item, 1L, colon_pos - 1L))
          item_ports[[idx]] <- substring(hp_item, colon_pos + 1L)
        } else {
          item_hosts[[idx]] <- vpro_urldecode_safe(hp_item)
        }
      }
      if (nzchar(item_ports[[idx]])) {
        vpro_validate_url_port_token(item_ports[[idx]])
      }
    }
    host <- paste(item_hosts, collapse = ",")
    non_empty_ports <- item_ports[nzchar(item_ports)]
    if (length(non_empty_ports) > 0L) {
      port_str <- non_empty_ports[[1L]]
    }
  } else {
    host <- ""
  }
  authority_host <- host
  extra_hosts <- if (nzchar(authority_host)) authority_host else character(0L)

  dbname <- if (nzchar(path_str)) vpro_urldecode_safe(path_str) else ""
  sslmode <- ""

  if (nzchar(query_str)) {
    pairs <- strsplit(query_str, "&", fixed = TRUE)[[1L]]
    for (pair in pairs) {
      if (!nzchar(pair)) {
        next
      }
      eq <- regexpr("=", pair, fixed = TRUE)[[1L]]
      if (eq > 0L) {
        qk <- tolower(trimws(vpro_urldecode_safe(substr(pair, 1L, eq - 1L))))
        qv <- vpro_urldecode_safe(gsub("+", " ", substring(pair, eq + 1L), fixed = TRUE))
      } else {
        qk <- tolower(trimws(vpro_urldecode_safe(pair)))
        qv <- ""
      }
      if (identical(qk, "sslmode") && nzchar(qv)) {
        sslmode <- trimws(qv)
      } else if (identical(qk, "host") && nzchar(trimws(qv))) {
        host <- trimws(qv)
        extra_hosts <- c(extra_hosts, host)
      } else if (identical(qk, "hostaddr") && nzchar(trimws(qv))) {
        if (!nzchar(host)) {
          host <- trimws(qv)
        }
        extra_hosts <- c(extra_hosts, trimws(qv))
      } else if (identical(qk, "port") && !nzchar(port_str) && nzchar(qv)) {
        port_str <- trimws(qv)
      } else if (qk %in% c("dbname", "database") && !nzchar(dbname) && nzchar(qv)) {
        dbname <- trimws(qv)
      } else if (identical(qk, "user") && !nzchar(user) && nzchar(qv)) {
        user <- qv
      } else if (identical(qk, "password") && !nzchar(password) && nzchar(qv)) {
        password <- qv
      }
    }
  }

  explicit_port <- nzchar(port_str)
  if (explicit_port) {
    port_tokens <- vpro_split_char(port_str, ",")
    parsed_ports <- integer(0L)
    for (pt in port_tokens) {
      pt_trim <- trimws(pt)
      if (!nzchar(pt_trim)) {
        cli::cli_abort(
          "Invalid port in PostgreSQL URL (must be an integer in 1..65535).",
          class = c("vpro_error_cloud", "vpro_error")
        )
      }
      parsed_ports <- c(parsed_ports, vpro_validate_url_port_token(pt_trim))
    }
    port_num <- parsed_ports[[1L]]
  } else {
    port_num <- 5432L
  }

  list(
    host = host,
    port = port_num,
    dbname = dbname,
    user = user,
    password = password,
    sslmode = sslmode,
    explicit_port = explicit_port,
    extra_hosts = unique(extra_hosts[nzchar(extra_hosts)])
  )
}

vpro_parse_pg_url <- function(raw_url) {
  parsed <- vpro_parse_pg_url_impl(raw_url)
  list(
    host = parsed$host,
    port = parsed$port,
    dbname = parsed$dbname,
    user = parsed$user,
    password = parsed$password,
    sslmode = parsed$sslmode
  )
}

vpro_validate_pg_port <- function(port_val, label = "port") {
  if (is.numeric(port_val) && length(port_val) == 1L && !is.na(port_val)) {
    if (!is.finite(port_val) || port_val != trunc(port_val) || port_val < 1 || port_val > 65535) {
      cli::cli_abort(
        "Invalid PostgreSQL {label} (must be an integer between 1 and 65535).",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    return(as.integer(port_val))
  }
  s <- trimws(as.character(port_val[[1L]]))
  if (!grepl("^[0-9]+$", s)) {
    cli::cli_abort(
      "Invalid PostgreSQL {label} (must be an integer between 1 and 65535).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  iv <- suppressWarnings(as.integer(s))
  if (is.na(iv) || iv < 1L || iv > 65535L) {
    cli::cli_abort(
      "Invalid PostgreSQL {label} (must be an integer between 1 and 65535).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  iv
}

vpro_validate_pg_sslmode <- function(sslmode) {
  s <- trimws(as.character(sslmode[[1L]]))
  if (!(s %in% .vpro_valid_sslmodes)) {
    cli::cli_abort(
      "Invalid PostgreSQL {.arg sslmode} {.val {s}} (expected one of {.or {.val {.vpro_valid_sslmodes}}}).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  s
}

vpro_parse_ipv4_octets <- function(s) {
  if (!is.character(s) || length(s) != 1L || is.na(s) || !nzchar(s)) {
    return(NULL)
  }
  parts <- vpro_split_char(s, ".")
  if (length(parts) != 4L || !all(grepl("^(?:0|[1-9][0-9]{0,2})$", parts))) {
    return(NULL)
  }
  vals <- suppressWarnings(as.integer(parts))
  if (anyNA(vals) || any(vals < 0L | vals > 255L)) {
    return(NULL)
  }
  vals
}

vpro_parse_ipv6_words <- function(s) {
  if (!is.character(s) || length(s) != 1L || is.na(s) || !nzchar(s)) {
    return(NULL)
  }
  if (!grepl(":", s, fixed = TRUE) || grepl(":::", s, fixed = TRUE)) {
    return(NULL)
  }

  work <- s
  if (grepl(".", work, fixed = TRUE)) {
    colons <- gregexpr(":", work, fixed = TRUE)[[1L]]
    last_colon <- colons[[length(colons)]]
    prefix <- substr(work, 1L, last_colon)
    if (identical(prefix, ":")) {
      return(NULL)
    }
    v4 <- vpro_parse_ipv4_octets(substring(work, last_colon + 1L))
    if (is.null(v4)) {
      return(NULL)
    }
    hi16 <- sprintf("%x", v4[[1L]] * 256L + v4[[2L]])
    lo16 <- sprintf("%x", v4[[3L]] * 256L + v4[[4L]])
    work <- paste0(prefix, hi16, ":", lo16)
  }

  dbl_pos <- gregexpr("::", work, fixed = TRUE)[[1L]]
  has_dbl <- dbl_pos[[1L]] > 0L
  if (has_dbl && length(dbl_pos) > 1L) {
    return(NULL)
  }

  if (has_dbl) {
    idx <- dbl_pos[[1L]]
    left_s <- substr(work, 1L, idx - 1L)
    right_s <- substring(work, idx + 2L)
    if (startsWith(left_s, ":") || endsWith(right_s, ":")) {
      return(NULL)
    }
    left_g <- if (nzchar(left_s)) vpro_split_char(left_s, ":") else character(0L)
    right_g <- if (nzchar(right_s)) vpro_split_char(right_s, ":") else character(0L)
    n_g <- length(left_g) + length(right_g)
    if (n_g > 7L) {
      return(NULL)
    }
    all_g <- c(left_g, right_g)
    if (length(all_g) > 0L && !all(grepl("^[0-9A-Fa-f]{1,4}$", all_g))) {
      return(NULL)
    }
    left_w <- if (length(left_g) > 0L) strtoi(left_g, 16L) else integer(0L)
    right_w <- if (length(right_g) > 0L) strtoi(right_g, 16L) else integer(0L)
    return(c(left_w, rep(0L, 8L - n_g), right_w))
  }

  if (startsWith(work, ":") || endsWith(work, ":")) {
    return(NULL)
  }
  groups <- vpro_split_char(work, ":")
  if (length(groups) != 8L || !all(grepl("^[0-9A-Fa-f]{1,4}$", groups))) {
    return(NULL)
  }
  strtoi(groups, 16L)
}

vpro_is_ipv6_loopback_words <- function(v6) {
  !is.null(v6) &&
    ((all(v6[1:7] == 0L) && v6[[8L]] == 1L) ||
      (all(v6[1:5] == 0L) && v6[[6L]] == 65535L && (v6[[7L]] %/% 256L) == 127L))
}

vpro_is_single_loopback_pg_host <- function(raw_comp) {
  h <- trimws(raw_comp)
  if (!nzchar(h)) {
    return(FALSE)
  }
  if (startsWith(h, "/")) {
    return(TRUE)
  }
  if (identical(tolower(h), "localhost")) {
    return(TRUE)
  }
  if (startsWith(h, "[") || endsWith(h, "]")) {
    if (!startsWith(h, "[") || !endsWith(h, "]") || nchar(h) <= 2L) {
      return(FALSE)
    }
    inner <- substr(h, 2L, nchar(h) - 1L)
    return(vpro_is_ipv6_loopback_words(vpro_parse_ipv6_words(inner)))
  }
  v4 <- vpro_parse_ipv4_octets(h)
  if (!is.null(v4)) {
    return(v4[[1L]] == 127L)
  }
  vpro_is_ipv6_loopback_words(vpro_parse_ipv6_words(h))
}

# Loopback hosts (and Unix-domain socket directories) may use any sslmode for local development.
# Multi-host comma-separated libpq strings require EVERY host component to be loopback/Unix-socket.
vpro_is_loopback_pg_host <- function(host) {
  if (is.null(host) || length(host) == 0L) {
    return(TRUE)
  }
  if (anyNA(host)) {
    return(FALSE)
  }
  chr <- as.character(host)
  for (elem in chr) {
    trimmed <- trimws(elem)
    if (!nzchar(trimmed)) {
      next
    }
    comps <- vpro_split_char(trimmed, ",")
    for (comp in comps) {
      if (!vpro_is_single_loopback_pg_host(comp)) {
        return(FALSE)
      }
    }
  }
  TRUE
}

vpro_libpq_host <- function(host) {
  h <- trimws(as.character(host[[1L]]))
  if (!nzchar(h)) {
    return(h)
  }
  comps <- vpro_split_char(h, ",")
  norm <- vapply(
    comps,
    function(comp) {
      c_trim <- trimws(comp)
      if (startsWith(c_trim, "[") && endsWith(c_trim, "]") && nchar(c_trim) > 2L) {
        inner <- substr(c_trim, 2L, nchar(c_trim) - 1L)
        if (!is.null(vpro_parse_ipv6_words(inner))) {
          return(inner)
        }
      }
      c_trim
    },
    character(1L),
    USE.NAMES = FALSE
  )
  paste(norm, collapse = ",")
}

# Mirrors Go cloudsync.requireTLSForRemoteHost: disable/allow/prefer can send credentials and plot
# data in plaintext, so they are refused for any non-loopback host before a connection is opened.
vpro_require_pg_tls <- function(host, sslmode) {
  mode <- vpro_validate_pg_sslmode(sslmode)
  if (vpro_is_loopback_pg_host(host)) {
    return(invisible(TRUE))
  }
  if (mode %in% c("disable", "allow", "prefer")) {
    cli::cli_abort(
      c(
        "TLS is required for remote PostgreSQL hosts.",
        "i" = "Set {.arg sslmode} (or {.envvar VPRO_PG_SSLMODE}) to {.val require}, {.val verify-ca} or {.val verify-full}; {.val disable}, {.val allow} and {.val prefer} are only permitted for localhost."
      ),
      class = c("vpro_pg_tls_required", "vpro_error_cloud", "vpro_error")
    )
  }
  invisible(TRUE)
}
