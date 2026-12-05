# PostgreSQL & Cloud HTTPS BECMaster Connection Lifecycle --------------------

.vpro_pg_s3_state <- new.env(parent = emptyenv())

.vpro_register_pg_s3 <- function() {
  .vpro_register_s3_methods(
    .vpro_pg_s3_state,
    list(
      c("base", "print", "vpro_pg_conn"),
      c("base", "print", "vpro_pg_status"),
      c("tibble", "as_tibble", "vpro_pg_status")
    )
  )
}

.vpro_master_connect_cloud <- function(
  role,
  role_explicit,
  config_dir,
  bootstrap,
  server,
  timeout
) {
  .vpro_register_pg_s3()
  cfg_norm <- vpro_abs_path(config_dir)
  auth_info <- vpro_auth_resolve_bearer(
    server = server,
    config_dir = cfg_norm,
    force_refresh = FALSE,
    timeout = timeout
  )
  parsed_url <- vpro_parse_http_url_parts(auth_info$server)
  state_env <- new.env(parent = emptyenv())
  state_env$connected <- TRUE

  init_role <- if (isTRUE(role_explicit)) {
    role
  } else if (!is.na(auth_info$role) && nzchar(auth_info$role)) {
    auth_info$role
  } else {
    "viewer"
  }

  con_obj <- structure(
    list(
      conn = NULL,
      transport = "cloud",
      is_cloud = TRUE,
      server = auth_info$server,
      role = init_role,
      account_role = init_role,
      email = auth_info$email,
      display_name = auth_info$display_name,
      auth_source = auth_info$source,
      config_dir = cfg_norm,
      timeout = as.numeric(timeout),
      host = if (!is.null(parsed_url)) parsed_url$host else auth_info$server,
      port = if (!is.null(parsed_url)) as.integer(parsed_url$port) else 443L,
      dbname = "becmaster",
      user = if (!is.na(auth_info$email) && nzchar(auth_info$email)) auth_info$email else "vpro_account",
      sslmode = if (startsWith(auth_info$server, "https://")) "https" else "http-loopback",
      config_source = "vpro_account",
      connected_at = format(Sys.time(), "%Y-%m-%dT%H:%M:%SZ", tz = "UTC"),
      status = NULL,
      .cloud_state = state_env
    ),
    class = "vpro_pg_conn"
  )

  st <- vpro_master_status(con_obj)
  live_role <- tolower(vpro_auth_scalar_chr(st$role, init_role))
  if (isTRUE(role_explicit)) {
    if (identical(role, "custodian") && !identical(live_role, "custodian")) {
      cli::cli_abort(
        "Your VPro account role is {.val {live_role}}, not {.val custodian}.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    if (identical(role, "contributor") && identical(live_role, "viewer")) {
      cli::cli_abort(
        "Your VPro account role is {.val viewer} (read-only) and cannot connect as {.val contributor}.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    effective_role <- role
  } else {
    effective_role <- live_role
  }

  con_obj$role <- effective_role
  con_obj$account_role <- live_role
  if (!is.na(st$dbname) && nzchar(st$dbname)) {
    con_obj$dbname <- st$dbname
  }
  if (!is.na(st$config_source) && nzchar(st$config_source)) {
    con_obj$config_source <- st$config_source
  }
  con_obj$status <- st

  if (isTRUE(bootstrap)) {
    if (!identical(con_obj$role, "custodian")) {
      cli::cli_abort(
        "{.arg bootstrap = TRUE} requires {.code role = \"custodian\"} (active account role: {.val {con_obj$role}}).",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    vpro_master_bootstrap(con_obj)
    con_obj$status <- vpro_master_status(con_obj)
  }

  con_obj
}

#' Connect to the provincial `BECMaster` cloud service
#'
#' Connects either through your VPro cloud account over HTTPS (`mode = "cloud"`,
#' requiring no direct PostgreSQL driver or `becmaster.env` setup) or directly
#' to PostgreSQL (`mode = "pg"`).
#'
#' With the default `mode = "auto"`, `vpro_master_connect()` uses VPro cloud
#' account transport whenever `server` is specified, `VPRO_AUTH_ACCESS_TOKEN`
#' is set, a saved R session (`r_auth_session.json` from [vpro_login()]) exists,
#' or an unexpired read-only VPro Desktop access token is available (unless
#' explicit direct PostgreSQL connection arguments such as `host`, `user`, or
#' `url` are supplied). Otherwise it falls back to direct PostgreSQL using
#' explicit arguments, `VPRO_PG_*` environment variables, or
#' `file.path(config_dir, "becmaster.env")`.
#'
#' Passwords, tokens, and connection URLs are never stored on the returned
#' `vpro_pg_conn` handle and are redacted from all error messages.
#'
#' @param role Connection role tier: `"contributor"`, `"custodian"`, or
#'   `"viewer"` (cloud mode only). In cloud mode when omitted, adopts the live
#'   role assigned to your VPro account.
#' @param host Optional direct PostgreSQL hostname override.
#' @param port Optional direct PostgreSQL TCP port override (`1..65535`;
#'   default `5432L`).
#' @param dbname Optional direct PostgreSQL database name override (default
#'   `"becmaster"`).
#' @param user Optional direct PostgreSQL role/username override.
#' @param password Optional direct PostgreSQL password override (never retained
#'   on the handle).
#' @param sslmode Optional direct PostgreSQL TLS mode (`"disable"`, `"allow"`,
#'   `"prefer"`, `"require"`, `"verify-ca"`, or `"verify-full"`; default
#'   `"require"`).
#' @param url Optional direct `postgres://` or `postgresql://` connection URI.
#' @param config_dir Directory inspected for saved sessions and `becmaster.env`
#'   (defaults to [vpro_config_dir()]).
#' @param bootstrap If `TRUE` (requires `role = "custodian"`), runs idempotent
#'   [vpro_master_bootstrap()] immediately after connecting and refreshes
#'   `status`.
#' @param mode Connection transport: `"auto"` (default), `"cloud"` (VPro
#'   account HTTPS gateway), or `"pg"` (direct PostgreSQL via `RPostgres`).
#' @param server Optional VPro cloud server base URL (implies cloud mode when
#'   `mode = "auto"`).
#' @param timeout Request timeout in seconds for cloud mode (default `30`).
#' @return An S3 object of class `vpro_pg_conn`.
#' @seealso [vpro_login()], [vpro_auth_status()], [vpro_master_status()],
#'   [vpro_master_disconnect()]
#' @export
vpro_master_connect <- function(
  role = c("contributor", "custodian", "viewer"),
  host = NULL,
  port = NULL,
  dbname = NULL,
  user = NULL,
  password = NULL,
  sslmode = NULL,
  url = NULL,
  config_dir = vpro_config_dir(),
  bootstrap = FALSE,
  mode = c("auto", "cloud", "pg"),
  server = NULL,
  timeout = 30
) {
  role_explicit <- !missing(role)
  role <- match.arg(role)
  mode <- match.arg(mode)

  if (!is.logical(bootstrap) || length(bootstrap) != 1L || is.na(bootstrap)) {
    cli::cli_abort(
      "{.arg bootstrap} must be {.code TRUE} or {.code FALSE}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (!is.numeric(timeout) || length(timeout) != 1L || is.na(timeout) || !is.finite(timeout) || timeout <= 0) {
    cli::cli_abort(
      "{.arg timeout} must be a single positive number of seconds.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  has_pg_args <- !is.null(host) ||
    !is.null(port) ||
    !is.null(dbname) ||
    !is.null(user) ||
    !is.null(password) ||
    !is.null(sslmode) ||
    !is.null(url)

  if (identical(mode, "pg") && !is.null(server)) {
    cli::cli_abort(
      "Cannot specify {.arg server} when {.code mode = \"pg\"}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (identical(mode, "cloud") && has_pg_args) {
    cli::cli_abort(
      "Direct PostgreSQL parameters cannot be combined with {.code mode = \"cloud\"}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  resolved_mode <- if (identical(mode, "cloud")) {
    "cloud"
  } else if (identical(mode, "pg")) {
    "pg"
  } else if (!is.null(server)) {
    "cloud"
  } else if (has_pg_args) {
    "pg"
  } else if (vpro_auth_has_session(server = NULL, config_dir = config_dir)) {
    "cloud"
  } else {
    "pg"
  }

  if (identical(resolved_mode, "cloud")) {
    if (isTRUE(bootstrap) && role_explicit && !identical(role, "custodian")) {
      cli::cli_abort(
        "{.arg bootstrap = TRUE} requires {.code role = \"custodian\"}.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    return(.vpro_master_connect_cloud(
      role = role,
      role_explicit = role_explicit,
      config_dir = config_dir,
      bootstrap = bootstrap,
      server = server,
      timeout = timeout
    ))
  }

  if (identical(role, "viewer")) {
    cli::cli_abort(
      "Direct PostgreSQL connections support {.val contributor} or {.val custodian} roles only.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (isTRUE(bootstrap) && !identical(role, "custodian")) {
    cli::cli_abort(
      "{.arg bootstrap = TRUE} requires {.code role = \"custodian\"}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  rlang::check_installed("RPostgres", reason = "to connect to the PostgreSQL BECMaster service.")
  .vpro_register_pg_s3()

  creds <- vpro_resolve_pg_credentials(
    role = role,
    host = host,
    port = port,
    dbname = dbname,
    user = user,
    password = password,
    sslmode = sslmode,
    url = url,
    config_dir = config_dir
  )

  if (!nzchar(creds$host) || !nzchar(creds$user)) {
    if (identical(role, "custodian")) {
      cli::cli_abort(
        c(
          "PostgreSQL custodian credentials are not configured.",
          "i" = "Sign in with {.fn vpro_login} for VPro cloud mode, or set {.envvar VPRO_PG_HOST}, {.envvar VPRO_PG_ADMIN_USER}, and {.envvar VPRO_PG_ADMIN_PASSWORD} (or configure {.file becmaster.env} in {.fn vpro_config_dir})."
        ),
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    cli::cli_abort(
      c(
        "PostgreSQL contributor credentials are not configured.",
        "i" = "Sign in with {.fn vpro_login} for VPro cloud mode, or set {.envvar VPRO_PG_HOST}, {.envvar VPRO_PG_USER}, and {.envvar VPRO_PG_PASSWORD} (or configure {.file becmaster.env} in {.fn vpro_config_dir})."
      ),
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  vpro_require_pg_tls(creds$host, creds$sslmode)
  dial_host <- vpro_libpq_host(creds$host)

  raw_conn <- vpro_pg_exec_safe(
    function() {
      DBI::dbConnect(
        RPostgres::Postgres(),
        host = dial_host,
        port = as.integer(creds$port),
        dbname = creds$dbname,
        user = creds$user,
        password = creds$password,
        sslmode = creds$sslmode,
        bigint = "integer",
        connect_timeout = 15L
      )
    },
    secrets = c(creds$password, creds$url),
    action = "PostgreSQL connection"
  )

  ok <- FALSE
  on.exit(
    if (!ok && isTRUE(tryCatch(DBI::dbIsValid(raw_conn), error = function(e) FALSE))) {
      tryCatch(DBI::dbDisconnect(raw_conn), error = function(e) NULL)
    },
    add = TRUE
  )

  con_obj <- structure(
    list(
      conn = raw_conn,
      transport = "pg",
      is_cloud = FALSE,
      server = NA_character_,
      role = creds$role,
      host = creds$host,
      port = as.integer(creds$port),
      dbname = creds$dbname,
      user = creds$user,
      sslmode = creds$sslmode,
      config_source = creds$source,
      connected_at = format(Sys.time(), "%Y-%m-%dT%H:%M:%SZ", tz = "UTC"),
      status = NULL
    ),
    class = "vpro_pg_conn"
  )

  if (isTRUE(bootstrap)) {
    vpro_master_bootstrap(con_obj)
  }
  con_obj$status <- vpro_master_status(con_obj)

  ok <- TRUE
  con_obj
}

#' Disconnect a `BECMaster` cloud or PostgreSQL connection
#'
#' Cleanly closes an active `vpro_pg_conn` handle (both VPro cloud account and
#' direct PostgreSQL transports). Safe to call inside `on.exit()` even if the
#' connection has already been closed.
#'
#' @param pg A `vpro_pg_conn` connection object (or `NULL`).
#' @return `invisible(TRUE)` when an active connection was closed, or
#'   `invisible(FALSE)` when `pg` was already disconnected.
#' @export
vpro_master_disconnect <- function(pg) {
  if (is.null(pg)) {
    return(invisible(FALSE))
  }
  if (!inherits(pg, "vpro_pg_conn") || !is.list(pg)) {
    cli::cli_abort(
      "{.arg pg} must be a {.cls vpro_pg_conn} connection created by {.fn vpro_master_connect}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (vpro_is_cloud_conn(pg)) {
    if (is.environment(pg$.cloud_state) && isTRUE(pg$.cloud_state$connected)) {
      pg$.cloud_state$connected <- FALSE
      return(invisible(TRUE))
    }
    return(invisible(FALSE))
  }
  if (is.null(pg$conn)) {
    cli::cli_abort(
      "{.arg pg} must be a {.cls vpro_pg_conn} connection created by {.fn vpro_master_connect}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  valid <- tryCatch(DBI::dbIsValid(pg$conn), error = function(e) FALSE)
  if (!isTRUE(valid)) {
    return(invisible(FALSE))
  }
  tryCatch(DBI::dbDisconnect(pg$conn), error = function(e) NULL)
  invisible(TRUE)
}

#' @export
print.vpro_pg_conn <- function(x, ...) {
  is_cloud <- vpro_is_cloud_conn(x)
  valid <- if (is_cloud) {
    is.environment(x$.cloud_state) && isTRUE(x$.cloud_state$connected)
  } else {
    !is.null(x$conn) && isTRUE(tryCatch(DBI::dbIsValid(x$conn), error = function(e) FALSE))
  }
  state_lbl <- if (valid) "valid" else "disconnected"
  safe_role <- vpro_redact_auth_secrets(as.character(x$role))

  st <- x$status
  if (is.null(st) && valid) {
    st <- tryCatch(vpro_master_status(x), error = function(e) NULL)
  }

  plots_lbl <- if (is.list(st) && !is.null(st$becmaster_plots)) as.character(st$becmaster_plots) else "0"
  veg_lbl <- if (is.list(st) && !is.null(st$becmaster_veg)) as.character(st$becmaster_veg) else "0"
  pending_lbl <- if (is.list(st) && !is.null(st$pending_submissions)) as.character(st$pending_submissions) else "0"

  std_lbl <- if (is.list(st) && !is.null(st$standards_release) && !is.na(st$standards_release) && nzchar(st$standards_release)) {
    paste0(st$standards_release, " (BEC ", st$bec_version, " / Taxonomy ", st$taxonomy_version, ")")
  } else {
    "<none>"
  }

  if (is_cloud) {
    safe_srv <- vpro_redact_auth_secrets(as.character(x$server))
    safe_acct <- vpro_redact_auth_secrets(as.character(if (!is.na(x$email) && nzchar(x$email)) x$email else x$user))
    safe_src <- vpro_redact_auth_secrets(as.character(if (!is.null(x$auth_source)) x$auth_source else "vpro_account"))
    cli::cli_h3(.vpro_cli_escape(paste0("vpro_pg_conn [", state_lbl, "] (", safe_role, ", cloud)")))
    cli::cli_bullets(c(
      "*" = .vpro_cli_escape(paste0("Cloud server: ", safe_srv, " (account: ", safe_acct, ", source: ", safe_src, ")")),
      "*" = .vpro_cli_escape(paste0("BECMaster: ", plots_lbl, " plots, ", veg_lbl, " veg rows")),
      "*" = .vpro_cli_escape(paste0("Active standards: ", std_lbl)),
      "*" = .vpro_cli_escape(paste0("Pending staging submissions: ", pending_lbl))
    ))
    return(invisible(x))
  }

  safe_host <- vpro_redact_pg_secrets(as.character(x$host))
  safe_db <- vpro_redact_pg_secrets(as.character(x$dbname))
  safe_user <- vpro_redact_pg_secrets(as.character(x$user))
  safe_ssl <- vpro_redact_pg_secrets(as.character(x$sslmode))
  safe_port <- as.integer(x$port)

  cli::cli_h3(.vpro_cli_escape(paste0("vpro_pg_conn [", state_lbl, "] (", safe_role, ")")))
  cli::cli_bullets(c(
    "*" = paste0(
      .vpro_cli_escape(paste0("Endpoint: ", safe_host, ":", safe_port, "/", safe_db, " (user: ")),
      "{.val ",
      .vpro_cli_escape(safe_user),
      "}, TLS sslmode: {.val ",
      .vpro_cli_escape(safe_ssl),
      "})"
    ),
    "*" = .vpro_cli_escape(paste0("BECMaster: ", plots_lbl, " plots, ", veg_lbl, " veg rows")),
    "*" = .vpro_cli_escape(paste0("Active standards: ", std_lbl)),
    "*" = .vpro_cli_escape(paste0("Pending staging submissions: ", pending_lbl))
  ))
  invisible(x)
}
