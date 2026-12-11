# Cross-OS VPro Desktop Data & Config Directory Resolution -------------------

vpro_first_nonempty <- function(...) {
  vals <- list(...)
  for (v in vals) {
    if (is.character(v) && length(v) >= 1L && !is.na(v[[1L]]) && nzchar(v[[1L]])) {
      return(v[[1L]])
    }
  }
  ""
}

vpro_lexical_clean_path <- function(p, convert_backslash = (.Platform$OS.type == "windows")) {
  if (!is.character(p) || length(p) != 1L || is.na(p) || !nzchar(p)) {
    return(".")
  }
  s <- if (isTRUE(convert_backslash) || grepl("^([A-Za-z]:\\\\|\\\\\\\\)", p)) {
    gsub("\\\\", "/", p)
  } else {
    p
  }
  prefix <- ""
  rooted <- FALSE
  rest <- s
  if (grepl("^[A-Za-z]:(/|$)", s)) {
    prefix <- paste0(substr(s, 1L, 2L), "/")
    rooted <- TRUE
    rest <- substring(s, 4L)
  } else if (
    (isTRUE(convert_backslash) || grepl("^\\\\\\\\", p)) &&
      grepl("^//[^/]+/[^/]+", s)
  ) {
    m <- regexpr("^//[^/]+/[^/]+", s)
    prefix <- regmatches(s, m)
    rooted <- TRUE
    rest <- substring(s, nchar(prefix) + 1L)
  } else if (startsWith(s, "/")) {
    prefix <- "/"
    rooted <- TRUE
    rest <- sub("^/+", "", s)
  }

  raw_segs <- if (nzchar(rest)) strsplit(rest, "/", fixed = TRUE)[[1L]] else character()
  stk <- character()
  for (seg in raw_segs) {
    if (!nzchar(seg) || identical(seg, ".")) {
      next
    }
    if (identical(seg, "..")) {
      n_stk <- length(stk)
      if (n_stk > 0L && !identical(stk[[n_stk]], "..")) {
        stk <- stk[-n_stk]
      } else if (!rooted) {
        stk <- c(stk, "..")
      }
    } else {
      stk <- c(stk, seg)
    }
  }

  if (rooted) {
    if (identical(prefix, "/")) {
      return(paste0("/", paste(stk, collapse = "/")))
    }
    if (grepl("^[A-Za-z]:/$", prefix)) {
      return(paste0(prefix, paste(stk, collapse = "/")))
    }
    if (length(stk) == 0L) {
      return(prefix)
    }
    return(paste0(prefix, "/", paste(stk, collapse = "/")))
  }
  if (length(stk) == 0L) {
    return(".")
  }
  paste(stk, collapse = "/")
}

vpro_abs_path <- function(
  p,
  home = Sys.getenv("HOME", unset = ""),
  expand_tilde = TRUE,
  is_windows = (.Platform$OS.type == "windows")
) {
  if (isTRUE(expand_tilde)) {
    if (identical(p, "~")) {
      if (!nzchar(home)) {
        cli::cli_abort(
          "$HOME is not defined; cannot expand `~` in VPro directory path.",
          class = c("vpro_error_workspace", "vpro_error")
        )
      }
      p <- home
    } else if (startsWith(p, "~/") || (isTRUE(is_windows) && startsWith(p, "~\\"))) {
      if (!nzchar(home)) {
        cli::cli_abort(
          "$HOME is not defined; cannot expand `~` in VPro directory path.",
          class = c("vpro_error_workspace", "vpro_error")
        )
      }
      rest <- substring(p, 3L)
      base_home <- sub("[/\\\\]+$", "", home)
      p <- if (!nzchar(rest)) {
        home
      } else if (!nzchar(base_home)) {
        paste0("/", rest)
      } else {
        paste0(base_home, "/", rest)
      }
    }
  }
  is_abs <- grepl("^(/|[A-Za-z]:[/\\\\]|\\\\\\\\)", p)
  if (!is_abs) {
    wd <- sub("[/\\\\]+$", "", gsub("\\\\", "/", getwd()))
    p <- if (!nzchar(wd)) paste0("/", p) else paste0(wd, "/", p)
  }
  vpro_lexical_clean_path(p, convert_backslash = is_windows)
}

vpro_read_config_data_dir <- function(config_dir) {
  if (
    is.null(config_dir) ||
      !is.character(config_dir) ||
      length(config_dir) != 1L ||
      is.na(config_dir) ||
      !nzchar(trimws(config_dir))
  ) {
    return("")
  }
  cfg_path <- file.path(config_dir, "config.yml")
  if (!file.exists(cfg_path) || dir.exists(cfg_path)) {
    return("")
  }
  parsed <- suppressWarnings(tryCatch(
    yaml::read_yaml(
      cfg_path,
      readLines.warn = FALSE,
      eval.expr = FALSE,
      handlers = list(expr = function(x) NULL)
    ),
    error = function(e) NULL
  ))
  if (!is.list(parsed)) {
    return("")
  }
  sys_cfg <- parsed[["System"]]
  if (!is.list(sys_cfg)) {
    return("")
  }
  val <- sys_cfg[["DataDir"]]
  if (!is.character(val) || length(val) != 1L || is.na(val)) {
    return("")
  }
  s <- trimws(val)
  if (!nzchar(s) || grepl("[\r\n]", s)) {
    return("")
  }
  s
}

vpro_resolve_data_dir <- function(
  os = Sys.info()[["sysname"]],
  opt = getOption("vpro.data_dir"),
  env_data = Sys.getenv("VPRO_DATA_DIR", unset = ""),
  localappdata = Sys.getenv("LOCALAPPDATA", unset = ""),
  userprofile = Sys.getenv("USERPROFILE", unset = ""),
  xdg_data = Sys.getenv("XDG_DATA_HOME", unset = ""),
  home = Sys.getenv("HOME", unset = ""),
  config_dir = NULL
) {
  os_low <- tolower(as.character(os))
  is_win <- grepl("windows|mingw", os_low)
  eff_home <- if (is_win) vpro_first_nonempty(userprofile, home) else home
  override <- vpro_first_nonempty(opt, env_data)
  if (nzchar(override)) {
    return(vpro_abs_path(override, home = eff_home, expand_tilde = TRUE, is_windows = is_win))
  }
  cfg_data_dir <- vpro_read_config_data_dir(config_dir)
  if (nzchar(cfg_data_dir)) {
    resolved_cfg <- tryCatch(
      vpro_abs_path(cfg_data_dir, home = eff_home, expand_tilde = TRUE, is_windows = is_win),
      error = function(e) ""
    )
    if (nzchar(resolved_cfg)) {
      return(resolved_cfg)
    }
  }
  if (is_win) {
    if (nzchar(localappdata)) {
      p <- paste0(sub("[/\\\\]+$", "", localappdata), "/vpro")
    } else {
      if (!nzchar(eff_home)) {
        cli::cli_abort(
          "%USERPROFILE% is not defined; cannot resolve Windows VPro data directory.",
          class = c("vpro_error_workspace", "vpro_error")
        )
      }
      p <- paste0(sub("[/\\\\]+$", "", eff_home), "/AppData/Local/vpro")
    }
  } else if (identical(os_low, "darwin")) {
    if (!nzchar(home)) {
      cli::cli_abort(
        "$HOME is not defined; cannot resolve macOS VPro data directory.",
        class = c("vpro_error_workspace", "vpro_error")
      )
    }
    base_home <- sub("/+$", "", home)
    p <- if (nzchar(base_home)) {
      paste0(base_home, "/Library/Application Support/vpro")
    } else {
      "/Library/Application Support/vpro"
    }
  } else {
    if (nzchar(xdg_data) && startsWith(xdg_data, "/")) {
      base_xdg <- sub("/+$", "", xdg_data)
      p <- if (nzchar(base_xdg)) paste0(base_xdg, "/vpro") else "/vpro"
    } else {
      if (!nzchar(home)) {
        cli::cli_abort(
          "$HOME is not defined; cannot resolve VPro data directory.",
          class = c("vpro_error_workspace", "vpro_error")
        )
      }
      base_home <- sub("/+$", "", home)
      p <- if (nzchar(base_home)) paste0(base_home, "/.local/share/vpro") else "/.local/share/vpro"
    }
  }
  vpro_abs_path(p, home = eff_home, expand_tilde = FALSE, is_windows = is_win)
}

vpro_resolve_config_dir <- function(
  os = Sys.info()[["sysname"]],
  opt = getOption("vpro.config_dir"),
  env_cfg = Sys.getenv("VPRO_CONFIG_DIR", unset = ""),
  appdata = Sys.getenv("APPDATA", unset = ""),
  userprofile = Sys.getenv("USERPROFILE", unset = ""),
  xdg_cfg = Sys.getenv("XDG_CONFIG_HOME", unset = ""),
  home = Sys.getenv("HOME", unset = "")
) {
  os_low <- tolower(as.character(os))
  is_win <- grepl("windows|mingw", os_low)
  eff_home <- if (is_win) vpro_first_nonempty(userprofile, home) else home
  override <- vpro_first_nonempty(opt, env_cfg)
  if (nzchar(override)) {
    return(vpro_abs_path(override, home = eff_home, expand_tilde = TRUE, is_windows = is_win))
  }
  if (is_win) {
    if (!nzchar(appdata)) {
      cli::cli_abort(
        "%APPDATA% is not defined; cannot resolve Windows VPro configuration directory.",
        class = c("vpro_error_workspace", "vpro_error")
      )
    }
    p <- paste0(sub("[/\\\\]+$", "", appdata), "/vpro")
  } else if (identical(os_low, "darwin")) {
    if (!nzchar(home)) {
      cli::cli_abort(
        "$HOME is not defined; cannot resolve macOS VPro configuration directory.",
        class = c("vpro_error_workspace", "vpro_error")
      )
    }
    base_home <- sub("/+$", "", home)
    p <- if (nzchar(base_home)) {
      paste0(base_home, "/Library/Application Support/vpro")
    } else {
      "/Library/Application Support/vpro"
    }
  } else {
    if (nzchar(xdg_cfg) && startsWith(xdg_cfg, "/")) {
      base_xdg <- sub("/+$", "", xdg_cfg)
      p <- if (nzchar(base_xdg)) paste0(base_xdg, "/vpro") else "/vpro"
    } else {
      if (!nzchar(home)) {
        cli::cli_abort(
          "$HOME is not defined; cannot resolve VPro configuration directory.",
          class = c("vpro_error_workspace", "vpro_error")
        )
      }
      base_home <- sub("/+$", "", home)
      p <- if (nzchar(base_home)) paste0(base_home, "/.config/vpro") else "/.config/vpro"
    }
  }
  vpro_abs_path(p, home = eff_home, expand_tilde = FALSE, is_windows = is_win)
}

#' Locate the `VPro` desktop user data directory
#'
#' Resolves VPro Desktop's user data folder in the same order across Windows,
#' macOS, and Linux:
#' 1. `getOption("vpro.data_dir")` (when non-empty)
#' 2. `VPRO_DATA_DIR` environment variable (when non-empty)
#' 3. `System.DataDir` configured in `file.path(vpro_config_dir(), "config.yml")`
#'    (when present and valid)
#' 4. Platform default (`%LOCALAPPDATA%/vpro` on Windows,
#'    `~/Library/Application Support/vpro` on macOS, or
#'    `$XDG_DATA_HOME/vpro` / `~/.local/share/vpro` on Linux).
#'
#' @return Normalized path string (`/` separators).
#' @export
vpro_data_dir <- function() {
  vpro_resolve_data_dir(
    config_dir = tryCatch(vpro_config_dir(), error = function(e) NULL)
  )
}

#' Locate the `VPro` desktop user configuration directory
#'
#' Matches VPro Desktop's user configuration directory byte-for-byte across
#' Windows (`%APPDATA%/vpro`), macOS (`~/Library/Application Support/vpro`), and
#' Linux (`$XDG_CONFIG_HOME/vpro` or `~/.config/vpro`), honoring
#' `getOption("vpro.config_dir")` and `VPRO_CONFIG_DIR` overrides first.
#'
#' @return Normalized path string (`/` separators).
#' @export
vpro_config_dir <- function() {
  vpro_resolve_config_dir()
}
