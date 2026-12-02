# Manifest-backed external oracle fixture resolver for R testthat suites -------
#
# Mirrors repo root `fixtures.manifest.yml`, `scripts/setup-fixtures.py`, and Go
# `app/internal/testfixtures`. Default `testthat::test_local()` and
# `R CMD check` runs MUST remain 100% hermetic (`CI == local`) and never read
# external archives unless `VPRO_RUN_ORACLE_TESTS=1` (or `true`) is opted in.

vpro_test_env_truthy <- function(var_name) {
  if (!is.character(var_name) || length(var_name) != 1L || is.na(var_name) || !nzchar(var_name)) {
    return(FALSE)
  }
  val <- tolower(trimws(Sys.getenv(var_name, unset = "")))
  val %in% c("1", "true")
}

vpro_test_oracle_enabled <- function() {
  vpro_test_env_truthy("VPRO_RUN_ORACLE_TESTS")
}

vpro_test_private_oracle_enabled <- function() {
  vpro_test_env_truthy("VPRO_RUN_PRIVATE_ORACLE_TESTS")
}

vpro_test_clean_path_sep <- function(p) {
  gsub("\\\\", "/", p)
}

vpro_test_strip_trailing_sep <- function(p) {
  p <- vpro_test_clean_path_sep(p)
  if (grepl("^(/|[A-Za-z]:/)$", p)) {
    return(p)
  }
  sub("/+$", "", p)
}

vpro_test_expand_tilde <- function(p, home = Sys.getenv("HOME", unset = "")) {
  if (!is.character(p) || length(p) != 1L || is.na(p) || !nzchar(p)) {
    return(p)
  }
  if (identical(p, "~")) {
    if (nzchar(home)) {
      return(vpro_test_strip_trailing_sep(home))
    }
    return(vpro_test_strip_trailing_sep(path.expand(p)))
  }
  if (startsWith(p, "~/") || startsWith(p, "~\\")) {
    rest <- substring(p, 3L)
    base_home <- if (nzchar(home)) {
      vpro_test_strip_trailing_sep(home)
    } else {
      vpro_test_strip_trailing_sep(path.expand("~"))
    }
    if (!nzchar(rest)) {
      return(base_home)
    }
    return(paste0(base_home, "/", vpro_test_clean_path_sep(rest)))
  }
  p
}

vpro_test_resolve_cache_dir <- function(
  os = Sys.info()[["sysname"]],
  env_dir = Sys.getenv("VPRO_FIXTURE_DIR", unset = ""),
  localappdata = Sys.getenv("LOCALAPPDATA", unset = ""),
  userprofile = Sys.getenv("USERPROFILE", unset = ""),
  xdg_cache = Sys.getenv("XDG_CACHE_HOME", unset = ""),
  home = Sys.getenv("HOME", unset = ""),
  subdir = "vpro-fixtures"
) {
  subdir <- trimws(as.character(subdir)[[1L]])
  if (!nzchar(subdir)) {
    subdir <- "vpro-fixtures"
  }

  os_low <- tolower(as.character(os)[[1L]])
  is_win <- grepl("windows|mingw", os_low)
  eff_home <- if (is_win && nzchar(trimws(userprofile))) trimws(userprofile) else trimws(home)

  env_dir_clean <- trimws(as.character(env_dir)[[1L]])
  if (nzchar(env_dir_clean)) {
    expanded <- vpro_test_expand_tilde(env_dir_clean, home = eff_home)
    return(vpro_test_strip_trailing_sep(expanded))
  }

  if (is_win) {
    lad <- trimws(as.character(localappdata)[[1L]])
    if (nzchar(lad)) {
      return(paste0(vpro_test_strip_trailing_sep(lad), "/", subdir))
    }
    if (!nzchar(eff_home)) {
      stop(
        "Neither LOCALAPPDATA nor USERPROFILE is set; cannot resolve Windows fixture cache dir (set VPRO_FIXTURE_DIR).",
        call. = FALSE
      )
    }
    return(paste0(vpro_test_strip_trailing_sep(eff_home), "/AppData/Local/", subdir))
  }

  if (identical(os_low, "darwin")) {
    if (!nzchar(eff_home)) {
      stop(
        "HOME is not set; cannot resolve macOS fixture cache dir (set VPRO_FIXTURE_DIR).",
        call. = FALSE
      )
    }
    return(paste0(vpro_test_strip_trailing_sep(eff_home), "/Library/Caches/", subdir))
  }

  xdg_clean <- trimws(as.character(xdg_cache)[[1L]])
  if (nzchar(xdg_clean) && startsWith(xdg_clean, "/")) {
    return(paste0(vpro_test_strip_trailing_sep(xdg_clean), "/", subdir))
  }
  if (!nzchar(eff_home)) {
    stop(
      "HOME is not set; cannot resolve fixture cache dir (set VPRO_FIXTURE_DIR).",
      call. = FALSE
    )
  }
  paste0(vpro_test_strip_trailing_sep(eff_home), "/.cache/", subdir)
}

vpro_test_find_manifest <- function(manifest_path = NULL) {
  if (!is.null(manifest_path)) {
    mp <- trimws(as.character(manifest_path)[[1L]])
    if (!nzchar(mp)) {
      stop("manifest_path must be a non-empty file path when provided.", call. = FALSE)
    }
    if (!file.exists(mp) || dir.exists(mp)) {
      stop(sprintf("Fixture manifest not found at: %s", mp), call. = FALSE)
    }
    return(normalizePath(mp, winslash = "/", mustWork = TRUE))
  }

  env_mp <- trimws(Sys.getenv("VPRO_FIXTURES_MANIFEST", unset = ""))
  if (nzchar(env_mp)) {
    if (!file.exists(env_mp) || dir.exists(env_mp)) {
      stop(sprintf("VPRO_FIXTURES_MANIFEST does not exist: %s", env_mp), call. = FALSE)
    }
    return(normalizePath(env_mp, winslash = "/", mustWork = TRUE))
  }

  roots <- unique(c(
    tryCatch(testthat::test_path(), error = function(e) ""),
    tryCatch(getwd(), error = function(e) "")
  ))
  roots <- roots[nzchar(roots) & dir.exists(roots)]

  for (start_dir in roots) {
    cur <- normalizePath(start_dir, winslash = "/", mustWork = FALSE)
    repeat {
      cand <- file.path(cur, "fixtures.manifest.yml")
      if (file.exists(cand) && !dir.exists(cand)) {
        return(normalizePath(cand, winslash = "/", mustWork = TRUE))
      }
      parent <- dirname(cur)
      if (identical(parent, cur) || !nzchar(parent)) {
        break
      }
      cur <- parent
    }
  }

  stop(
    "Could not locate fixtures.manifest.yml (set VPRO_FIXTURES_MANIFEST or run tests inside the Boostao/vpro repository).",
    call. = FALSE
  )
}

vpro_test_resolve_fixture <- function(
  key,
  manifest_path = NULL,
  local_file = NULL,
  cache_dir = NULL
) {
  if (!is.character(key) || length(key) != 1L || is.na(key) || !nzchar(trimws(key))) {
    stop("Fixture key must be a single non-empty character string.", call. = FALSE)
  }
  key <- trimws(key)

  mf_path <- vpro_test_find_manifest(manifest_path)
  mf <- tryCatch(
    yaml::read_yaml(mf_path),
    error = function(e) {
      stop(sprintf("Failed to parse fixture manifest %s: %s", mf_path, conditionMessage(e)), call. = FALSE)
    }
  )
  if (!is.list(mf) || !is.list(mf$fixtures)) {
    stop(sprintf("Invalid fixture manifest %s: missing top-level 'fixtures' mapping.", mf_path), call. = FALSE)
  }

  entry <- mf$fixtures[[key]]
  if (is.null(entry) || !is.list(entry)) {
    stop(sprintf("Unknown fixture key '%s' in %s.", key, mf_path), call. = FALSE)
  }

  subdir <- if (
    !is.null(mf$default_cache_subdir) &&
      length(mf$default_cache_subdir) >= 1L &&
      !is.na(mf$default_cache_subdir[[1L]]) &&
      nzchar(trimws(as.character(mf$default_cache_subdir[[1L]])))
  ) {
    trimws(as.character(mf$default_cache_subdir[[1L]]))
  } else {
    "vpro-fixtures"
  }

  eff_cache_dir <- if (!is.null(cache_dir) && length(cache_dir) >= 1L && nzchar(trimws(as.character(cache_dir)[[1L]]))) {
    vpro_test_strip_trailing_sep(vpro_test_expand_tilde(trimws(as.character(cache_dir)[[1L]])))
  } else {
    vpro_test_resolve_cache_dir(subdir = subdir)
  }

  if (!is.null(local_file)) {
    eff_local_file <- trimws(as.character(local_file)[[1L]])
  } else {
    env_local <- trimws(Sys.getenv("VPRO_FIXTURES_FILE", unset = ""))
    eff_local_file <- if (nzchar(env_local)) env_local else file.path(dirname(mf_path), "fixtures.local.yml")
  }

  overrides <- list()
  if (nzchar(eff_local_file) && file.exists(eff_local_file) && !dir.exists(eff_local_file)) {
    parsed_ov <- tryCatch(
      yaml::read_yaml(eff_local_file),
      error = function(e) {
        stop(
          sprintf("Failed to parse fixture overrides file %s: %s", eff_local_file, conditionMessage(e)),
          call. = FALSE
        )
      }
    )
    if (!is.null(parsed_ov)) {
      if (!is.list(parsed_ov)) {
        stop(
          sprintf("Invalid fixture overrides file %s: expected a flat key: path YAML map.", eff_local_file),
          call. = FALSE
        )
      }
      overrides <- parsed_ov
    }
  }

  tier <- if (!is.null(entry$tier) && length(entry$tier) >= 1L && !is.na(entry$tier[[1L]])) {
    tolower(trimws(as.character(entry$tier[[1L]])))
  } else {
    "public"
  }
  kind <- if (!is.null(entry$kind) && length(entry$kind) >= 1L && !is.na(entry$kind[[1L]])) {
    tolower(trimws(as.character(entry$kind[[1L]])))
  } else {
    "file"
  }

  raw_ov <- overrides[[key]]
  overridden <- !is.null(raw_ov) &&
    length(raw_ov) >= 1L &&
    !is.na(raw_ov[[1L]]) &&
    nzchar(trimws(as.character(raw_ov[[1L]])))

  if (overridden) {
    cand <- vpro_test_expand_tilde(trimws(as.character(raw_ov[[1L]])))
    cand_norm <- vpro_test_clean_path_sep(cand)
    is_abs <- grepl("^(/|[A-Za-z]:/|//)", cand_norm)
    if (!is_abs) {
      cand <- file.path(dirname(eff_local_file), cand)
    }
  } else {
    rel_path <- if (!is.null(entry$rel_path) && length(entry$rel_path) >= 1L && !is.na(entry$rel_path[[1L]])) {
      trimws(as.character(entry$rel_path[[1L]]))
    } else {
      ""
    }
    if (!nzchar(rel_path)) {
      stop(sprintf("Fixture key '%s' in %s is missing 'rel_path'.", key, mf_path), call. = FALSE)
    }
    rel_clean <- sub("^[/\\\\]+", "", vpro_test_clean_path_sep(rel_path))
    cand <- paste0(vpro_test_strip_trailing_sep(eff_cache_dir), "/", rel_clean)
  }

  exists <- if (identical(kind, "dir")) {
    dir.exists(cand)
  } else {
    file.exists(cand) && !dir.exists(cand)
  }

  resolved_path <- if (exists) {
    normalizePath(cand, winslash = "/", mustWork = TRUE)
  } else {
    normalizePath(cand, winslash = "/", mustWork = FALSE)
  }

  source_tag <- if (overridden) {
    "override"
  } else if (exists) {
    "cache"
  } else {
    "missing"
  }

  list(
    key = key,
    path = resolved_path,
    tier = tier,
    kind = kind,
    source = source_tag,
    exists = exists,
    overridden = overridden,
    manifest_path = mf_path,
    local_file = if (nzchar(eff_local_file)) eff_local_file else NA_character_,
    entry = entry
  )
}

vpro_test_require_oracle_fixture <- function(
  key,
  extra_opt_in_env = NULL,
  manifest_path = NULL,
  local_file = NULL,
  cache_dir = NULL
) {
  # Gate BEFORE looking for fixtures.manifest.yml so built tarball R CMD check
  # (where fixtures.manifest.yml sits outside the package tarball) skips cleanly.
  oracle_on <- vpro_test_oracle_enabled()
  extra_on <- !is.null(extra_opt_in_env) &&
    length(extra_opt_in_env) > 0L &&
    any(vapply(extra_opt_in_env, vpro_test_env_truthy, logical(1L)))

  if (!oracle_on && !extra_on) {
    opt_in_hint <- if (!is.null(extra_opt_in_env) && length(extra_opt_in_env) > 0L) {
      paste(c("VPRO_RUN_ORACLE_TESTS=1", paste0(extra_opt_in_env, "=true")), collapse = " or ")
    } else {
      "VPRO_RUN_ORACLE_TESTS=1"
    }
    testthat::skip(sprintf(
      "Oracle fixture test '%s' skipped (set %s to run manifest-backed real-archive tests).",
      key,
      opt_in_hint
    ))
  }

  res <- vpro_test_resolve_fixture(
    key = key,
    manifest_path = manifest_path,
    local_file = local_file,
    cache_dir = cache_dir
  )

  if (isTRUE(res$exists)) {
    return(res$path)
  }

  if (identical(res$tier, "private") && !isTRUE(res$overridden) && !vpro_test_private_oracle_enabled()) {
    testthat::skip(sprintf(
      "Private oracle fixture '%s' is not linked in fixtures.local.yml (link via `python3 scripts/setup-fixtures.py link %s=<path>` or set VPRO_RUN_PRIVATE_ORACLE_TESTS=1 to require it).",
      key,
      key
    ))
  }

  if (isTRUE(res$overridden)) {
    stop(
      sprintf(
        "Required oracle fixture '%s' override path does not exist (expected %s): %s (check %s).",
        key,
        res$kind,
        res$path,
        res$local_file
      ),
      call. = FALSE
    )
  }

  if (identical(res$tier, "private")) {
    stop(
      sprintf(
        "Required private oracle fixture '%s' is missing at %s (link via `python3 scripts/setup-fixtures.py link %s=<path>`).",
        key,
        res$path,
        key
      ),
      call. = FALSE
    )
  }

  stop(
    sprintf(
      "Required oracle fixture '%s' (%s) is missing at %s (run `python3 scripts/setup-fixtures.py fetch` or `status`).",
      key,
      res$tier,
      res$path
    ),
    call. = FALSE
  )
}
