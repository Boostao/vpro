library(DBI)
library(RSQLite)
library(mdbr)
library(data.table)

read_sql_statements <- function(path) {
  lines <- readLines(path, warn = FALSE)
  statements <- character()
  buffer <- character()
  in_block_comment <- FALSE

  for (line in lines) {
    trimmed <- trimws(line)

    if (in_block_comment) {
      if (grepl("\\*/", trimmed)) {
        in_block_comment <- FALSE
      }
      next
    }

    if (!nzchar(trimmed) || grepl("^--", trimmed)) {
      next
    }

    if (grepl("^/\\*", trimmed)) {
      if (!grepl("\\*/", trimmed)) {
        in_block_comment <- TRUE
      }
      next
    }

    buffer <- c(buffer, line)

    if (grepl(";\\s*$", trimmed)) {
      statements <- c(statements, paste(buffer, collapse = "\n"))
      buffer <- character()
    }
  }

  remainder <- trimws(paste(buffer, collapse = "\n"))
  if (nzchar(remainder)) {
    statements <- c(statements, remainder)
  }

  statements
}

load_csv_into_table <- function(con, table_name, data_path) {
  table_info <- DBI::dbGetQuery(
    con,
    sprintf('PRAGMA table_info("%s");', table_name)
  )

  text_fields <- table_info$name[grepl("CHAR|CLOB|TEXT", table_info$type, ignore.case = TRUE)]
  header <- names(
    utils::read.csv(
      data_path,
      nrows = 0,
      check.names = FALSE,
      stringsAsFactors = FALSE,
      na.strings = ""
    )
  )
  col_classes <- rep(NA_character_, length(header))
  names(col_classes) <- header
  col_classes[intersect(header, text_fields)] <- "character"

  df <- utils::read.csv(
    data_path,
    stringsAsFactors = FALSE,
    check.names = FALSE,
    colClasses = col_classes,
    na.strings = ""
  )

  datetime_fields <- table_info$name[grepl("DATETIME|TIMESTAMP", table_info$type, ignore.case = TRUE)]
  for (field in intersect(header, datetime_fields)) {
    df[[field]] <- mdbr:::.coerce_datetime(df[[field]]) |> as.character()
  }

  table_fields <- DBI::dbListFields(con, table_name)
  extra_fields <- setdiff(names(df), table_fields)

  if (length(extra_fields) > 0) {
    stop(
      sprintf(
        "CSV %s contains columns not present in table %s: %s",
        basename(data_path),
        table_name,
        paste(extra_fields, collapse = ", ")
      )
    )
  }

  missing_fields <- setdiff(table_fields, names(df))
  for (field in missing_fields) {
    df[[field]] <- NA
  }

  df <- df[, table_fields, drop = FALSE]
  DBI::dbAppendTable(con, table_name, df)
}

read_table_preserve_names <- function(con, table_name) {
  DBI::dbReadTable(con, table_name, check.names = FALSE)
}

normalize_text_for_compare <- function(x) {
  if (!inherits(x, "character")) {
    return(x)
  }

  vapply(
    x,
    function(value) {
      if (is.na(value)) {
        return(NA_character_)
      }

      value <- iconv(value, from = "", to = "UTF-8", sub = "byte")
      value <- gsub("\r\n", "\n", value, fixed = TRUE)
      gsub("\r", "\n", value, fixed = TRUE)
    },
    character(1),
    USE.NAMES = FALSE
  )
}

harmonize_validation_tables <- function(test1, test2) {
  for (nm in names(test1)) {
    if (inherits(test2[[nm]], "blob") && inherits(test1[[nm]], "character")) {
      data.table::set(
        test2,
        j = nm,
        value = vapply(
          test2[[nm]],
          function(x) {
            if (is.null(x)) NA_character_ else rawToChar(x)
          },
          character(1)
        )
      )
    } else if (!inherits(test2[[nm]], class(test1[[nm]]))) {
      if (inherits(test1[[nm]], "POSIXct")) {
        data.table::set(test2, j = nm, value = mdbr:::.coerce_datetime(test2[[nm]]))
      } else {
        data.table::set(test2, j = nm, value = as(test2[[nm]], class(test1[[nm]])[1]))
      }
    }

    if (inherits(test1[[nm]], "character") && inherits(test2[[nm]], "character")) {
      data.table::set(test1, j = nm, value = normalize_text_for_compare(test1[[nm]]))
      data.table::set(test2, j = nm, value = normalize_text_for_compare(test2[[nm]]))
    }
  }

  list(test1 = test1, test2 = test2)
}

validation_tables_equal <- function(test1, test2) {
  isTRUE(all.equal(test1, test2, ignore.row.order = TRUE)) ||
    isTRUE(all.equal(test1, test2, tolerance = sqrt(.Machine$double.eps) * 100))
}

resolve_fixture_path <- function(key, manifest_path = NULL, local_file = NULL, cache_dir = NULL) {
  if (!is.character(key) || length(key) != 1L || is.na(key) || !nzchar(trimws(key))) {
    stop("Fixture key must be a single non-empty character string.", call. = FALSE)
  }
  key <- trimws(key)

  find_manifest <- function(mp) {
    if (!is.null(mp) && nzchar(trimws(as.character(mp)[[1L]]))) {
      cand <- trimws(as.character(mp)[[1L]])
      if (!file.exists(cand) || dir.exists(cand)) {
        stop(sprintf("Fixture manifest not found at: %s", cand), call. = FALSE)
      }
      return(normalizePath(cand, winslash = "/", mustWork = TRUE))
    }
    env_mp <- trimws(Sys.getenv("VPRO_FIXTURES_MANIFEST", unset = ""))
    if (nzchar(env_mp)) {
      if (!file.exists(env_mp) || dir.exists(env_mp)) {
        stop(sprintf("VPRO_FIXTURES_MANIFEST does not exist: %s", env_mp), call. = FALSE)
      }
      return(normalizePath(env_mp, winslash = "/", mustWork = TRUE))
    }
    cur <- normalizePath(getwd(), winslash = "/", mustWork = FALSE)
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
    stop(
      "Could not locate fixtures.manifest.yml (set VPRO_FIXTURES_MANIFEST or run from within Boostao/vpro).",
      call. = FALSE
    )
  }

  default_cache_dir <- function(subdir = "vpro-fixtures") {
    env_dir <- trimws(Sys.getenv("VPRO_FIXTURE_DIR", unset = ""))
    if (nzchar(env_dir)) {
      return(sub("[/\\\\]+$", "", gsub("\\\\", "/", path.expand(env_dir))))
    }
    os_low <- tolower(Sys.info()[["sysname"]])
    if (grepl("windows|mingw", os_low)) {
      lad <- trimws(Sys.getenv("LOCALAPPDATA", unset = ""))
      if (nzchar(lad)) {
        return(paste0(sub("[/\\\\]+$", "", gsub("\\\\", "/", lad)), "/", subdir))
      }
      up <- trimws(Sys.getenv("USERPROFILE", unset = ""))
      if (nzchar(up)) {
        return(paste0(sub("[/\\\\]+$", "", gsub("\\\\", "/", up)), "/AppData/Local/", subdir))
      }
      stop("Set VPRO_FIXTURE_DIR or LOCALAPPDATA to resolve Windows fixture cache.", call. = FALSE)
    }
    if (identical(os_low, "darwin")) {
      home <- trimws(Sys.getenv("HOME", unset = ""))
      if (!nzchar(home)) {
        stop("HOME is not set; set VPRO_FIXTURE_DIR to resolve macOS fixture cache.", call. = FALSE)
      }
      return(paste0(sub("/+$", "", home), "/Library/Caches/", subdir))
    }
    xdg <- trimws(Sys.getenv("XDG_CACHE_HOME", unset = ""))
    if (nzchar(xdg) && startsWith(xdg, "/")) {
      return(paste0(sub("/+$", "", xdg), "/", subdir))
    }
    home <- trimws(Sys.getenv("HOME", unset = ""))
    if (!nzchar(home)) {
      stop("HOME is not set; set VPRO_FIXTURE_DIR to resolve fixture cache.", call. = FALSE)
    }
    paste0(sub("/+$", "", home), "/.cache/", subdir)
  }

  mf_path <- find_manifest(manifest_path)
  mf <- yaml::read_yaml(mf_path)
  if (!is.list(mf) || !is.list(mf$fixtures) || !is.list(mf$fixtures[[key]])) {
    stop(sprintf("Unknown fixture key '%s' in %s.", key, mf_path), call. = FALSE)
  }
  entry <- mf$fixtures[[key]]

  subdir <- if (!is.null(mf$default_cache_subdir) && nzchar(trimws(as.character(mf$default_cache_subdir)[[1L]]))) {
    trimws(as.character(mf$default_cache_subdir)[[1L]])
  } else {
    "vpro-fixtures"
  }
  eff_cache <- if (!is.null(cache_dir) && nzchar(trimws(as.character(cache_dir)[[1L]]))) {
    sub("[/\\\\]+$", "", gsub("\\\\", "/", path.expand(trimws(as.character(cache_dir)[[1L]]))))
  } else {
    default_cache_dir(subdir)
  }

  eff_local <- if (!is.null(local_file)) {
    trimws(as.character(local_file)[[1L]])
  } else {
    env_loc <- trimws(Sys.getenv("VPRO_FIXTURES_FILE", unset = ""))
    if (nzchar(env_loc)) env_loc else file.path(dirname(mf_path), "fixtures.local.yml")
  }

  overrides <- list()
  if (nzchar(eff_local) && file.exists(eff_local) && !dir.exists(eff_local)) {
    parsed_ov <- yaml::read_yaml(eff_local)
    if (is.list(parsed_ov)) {
      overrides <- parsed_ov
    }
  }

  raw_ov <- overrides[[key]]
  if (!is.null(raw_ov) && length(raw_ov) >= 1L && !is.na(raw_ov[[1L]]) && nzchar(trimws(as.character(raw_ov[[1L]])))) {
    cand <- path.expand(trimws(as.character(raw_ov[[1L]])))
    if (!grepl("^(/|[A-Za-z]:[/\\\\]|\\\\\\\\)", cand)) {
      cand <- file.path(dirname(eff_local), cand)
    }
  } else {
    rel_path <- trimws(as.character(entry$rel_path)[[1L]])
    cand <- paste0(eff_cache, "/", sub("^[/\\\\]+", "", gsub("\\\\", "/", rel_path)))
  }

  kind <- if (!is.null(entry$kind) && nzchar(trimws(as.character(entry$kind)[[1L]]))) {
    tolower(trimws(as.character(entry$kind)[[1L]]))
  } else {
    "file"
  }
  exists <- if (identical(kind, "dir")) dir.exists(cand) else (file.exists(cand) && !dir.exists(cand))
  if (!exists) {
    stop(
      sprintf(
        "Required validation fixture '%s' not found at %s (provision via `python3 scripts/setup-fixtures.py fetch` or `link`).",
        key,
        cand
      ),
      call. = FALSE
    )
  }
  normalizePath(cand, winslash = "/", mustWork = TRUE)
}

outputdir <- file.path(getwd(), "inst", "data", "pics")
dir.create(outputdir, recursive = TRUE, showWarnings = FALSE)
source("data-raw/pics/init.R")

outputdir <- file.path(getwd(), "inst", "data")
dir.create(outputdir, recursive = TRUE, showWarnings = FALSE)
source("data-raw/messages/init.R")
source("data-raw/lists/init.R")
source("data-raw/metadata/init.R")
source("data-raw/vpro/init.R")
source("data-raw/user/init.R")

outputdir <- file.path(getwd(), "inst", "data", "projects")
dir.create(outputdir, recursive = TRUE, showWarnings = FALSE)
source("data-raw/projects/init.R")
