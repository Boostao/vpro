# Hermetic tests for VPro account auth, 0600 session isolation, desktop fallback,
# 401 refresh retry, and vpro_master_connect() mode dispatch.

make_fake_jwt <- function(claims) {
  b64url <- function(txt) {
    s <- jsonlite::base64_enc(charToRaw(enc2utf8(txt)))
    s <- gsub("\\n", "", s)
    s <- chartr("+/", "-_", s)
    sub("=+$", "", s)
  }
  hdr <- b64url('{"alg":"EdDSA","typ":"JWT","kid":"test-kid-1"}')
  pld <- b64url(as.character(jsonlite::toJSON(claims, auto_unbox = TRUE)))
  paste(hdr, pld, "ZmFrZS1zaWduYXR1cmUtYnl0ZXM", sep = ".")
}

make_status_payload <- function(role = "contributor") {
  list(
    connected = TRUE,
    activeRoleMode = role,
    configSource = "vpro_account",
    latencyMs = 9L,
    serverVersion = "16.4",
    postgisVersion = "3.4.2",
    database = "becmaster",
    sslMode = "require",
    schemasBootstrapped = TRUE,
    canReadMaster = TRUE,
    canSubmitStaging = role %in% c("contributor", "custodian"),
    canMergeMaster = identical(role, "custodian"),
    canBootstrapSchema = identical(role, "custodian"),
    becmasterPlotCount = 42L,
    becmasterVegCount = 310L,
    pendingSubmissionCount = 2L,
    snapshotCount = 1L,
    latestSnapshotTag = "BECMaster_2026_11",
    activeStandardsRelease = "2026.1",
    activeBecVersion = "BECdb_v13_2026",
    activeTaxonomyVersion = "BCPlantTaxa_v19_2025",
    activeVListsSha256 = strrep("a", 64L),
    checkedAt = "2026-12-04T18:00:00Z"
  )
}

isolate_cloud_auth_env <- function(env = parent.frame()) {
  cfg <- withr::local_tempdir(.local_envir = env)
  dat <- withr::local_tempdir(.local_envir = env)
  withr::local_envvar(
    c(
      VPRO_CONFIG_DIR = cfg,
      VPRO_DATA_DIR = dat,
      VPRO_AUTH_ACCESS_TOKEN = "",
      VPRO_AUTH_SERVER_URL = "",
      VPRO_AUTH_BASE_URL = "",
      VPRO_PG_HOST = "",
      VPRO_PG_PORT = "",
      VPRO_PG_DBNAME = "",
      VPRO_PG_SSLMODE = "",
      VPRO_PG_USER = "",
      VPRO_PG_PASSWORD = "",
      VPRO_PG_URL = "",
      VPRO_PG_ADMIN_USER = "",
      VPRO_PG_ADMIN_PASSWORD = "",
      VPRO_PG_ADMIN_URL = ""
    ),
    .local_envir = env
  )
  withr::local_options(
    list(
      vpro.config_dir = NULL,
      vpro.data_dir = NULL,
      vpro.auth_server_url = NULL,
      vpro.cloud_http_fn = NULL
    ),
    .local_envir = env
  )
  list(config_dir = cfg, data_dir = dat)
}

test_that("auth server URL resolution enforces precedence and rejects non-HTTPS remote URLs", {
  isolate_cloud_auth_env()

  expect_identical(vpro:::vpro_resolve_auth_server_url(NULL), "https://vpro.devl.boostao.ca")

  withr::with_envvar(c(VPRO_AUTH_SERVER_URL = "https://env.example.gov.bc.ca/"), {
    expect_identical(vpro:::vpro_resolve_auth_server_url(NULL), "https://env.example.gov.bc.ca")
    withr::with_options(list(vpro.auth_server_url = "https://opt.example.gov.bc.ca/"), {
      expect_identical(vpro:::vpro_resolve_auth_server_url(NULL), "https://opt.example.gov.bc.ca")
      expect_identical(
        vpro:::vpro_resolve_auth_server_url("https://arg.example.gov.bc.ca/"),
        "https://arg.example.gov.bc.ca"
      )
    })
  })

  # Loopback HTTP permitted for local dev/testing
  expect_identical(vpro:::vpro_resolve_auth_server_url("http://localhost:8081/"), "http://localhost:8081")
  expect_identical(vpro:::vpro_resolve_auth_server_url("http://127.0.0.1:8081"), "http://127.0.0.1:8081")
  expect_identical(vpro:::vpro_resolve_auth_server_url("http://[::1]:8081"), "http://[::1]:8081")

  # Remote HTTP and spoofed loopback domains must be rejected
  for (bad_url in c(
    "http://vpro.devl.boostao.ca",
    "http://192.168.1.5:8081",
    "http://localhost.evil.example",
    "http://127.0.0.1.evil.example",
    "ftp://vpro.devl.boostao.ca",
    "https://user:pass@vpro.devl.boostao.ca",
    "https://vpro.devl.boostao.ca/?token=secret"
  )) {
    expect_error(
      vpro:::vpro_validate_auth_server_url(bad_url),
      class = "vpro_error_cloud",
      info = bad_url
    )
  }
})

test_that("vpro_login saves 0600 r_auth_session.json separately from Desktop, redacts secrets, and vpro_logout cleans up", {
  dirs <- isolate_cloud_auth_env()
  future_exp <- format(Sys.time() + 3600, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC")
  future_off <- format(Sys.time() + 14 * 86400, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC")
  tok_access <- make_fake_jwt(list(sub = "u-1", email = "ecologist@gov.bc.ca", role = "contributor", exp = as.numeric(Sys.time()) + 3600))
  tok_refresh <- "rfr-secret-token-99887766"
  secret_pw <- "SuperSecretPass!2026"

  calls <- list()
  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      calls[[length(calls) + 1L]] <<- req
      body_obj <- jsonlite::fromJSON(rawToChar(req$body_raw), simplifyVector = TRUE)
      if (endsWith(req$url, "/api/auth/login")) {
        expect_identical(req$method, "POST")
        expect_identical(body_obj$email, "ecologist@gov.bc.ca")
        expect_identical(body_obj$password, secret_pw)
        expect_true(nzchar(body_obj$machineId))
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            accessToken = tok_access,
            refreshToken = tok_refresh,
            expiresAt = future_exp,
            offlineExpiresAt = future_off,
            publicKey = "dGVzdC1wdWJrZXk=",
            kid = "kid-1",
            user = list(
              id = "u-1",
              email = "ecologist@gov.bc.ca",
              displayName = "Alex Ecolog",
              role = "contributor"
            )
          )
        ))
      }
      if (endsWith(req$url, "/api/auth/logout")) {
        expect_identical(body_obj$refreshToken, tok_refresh)
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(ok = TRUE)
        ))
      }
      list(status = 404L, headers = character(), body = list(error = "not found", code = "not_found"))
    }
  ))

  # Write a sentinel Desktop auth_session.json to verify R never modifies it
  desktop_path <- file.path(dirs$config_dir, "auth_session.json")
  desktop_sentinel <- '{"version":1,"signedIn":true,"accessToken":"desktop-tok","refreshToken":"desktop-rfr"}\n'
  writeLines(desktop_sentinel, desktop_path)
  desktop_before <- readBin(desktop_path, "raw", file.info(desktop_path)$size)

  st <- vpro_login(
    email = "Ecologist@gov.bc.ca",
    password = secret_pw,
    server = "https://vpro.devl.boostao.ca"
  )
  expect_s3_class(st, "vpro_auth_status")
  expect_true(isTRUE(st$signed_in))
  expect_identical(st$email, "ecologist@gov.bc.ca")
  expect_identical(st$display_name, "Alex Ecolog")
  expect_identical(st$role, "contributor")
  expect_identical(st$source, "r_session")
  expect_identical(st$server, "https://vpro.devl.boostao.ca")

  # Redaction: returned object and print() output never expose tokens or password
  printed <- paste(capture.output(print(st), type = "message"), collapse = "\n")
  dumped <- paste(capture.output(str(st)), collapse = "\n")
  for (sec in c(tok_access, tok_refresh, secret_pw)) {
    expect_false(grepl(sec, printed, fixed = TRUE))
    expect_false(grepl(sec, dumped, fixed = TRUE))
  }

  # File saved separately at r_auth_session.json with 0600 mode on Unix
  r_sess_path <- file.path(dirs$config_dir, "r_auth_session.json")
  expect_true(file.exists(r_sess_path))
  if (.Platform$OS.type == "unix") {
    mode_oct <- as.character(file.info(r_sess_path)$mode)
    expect_identical(mode_oct, "600")
  }

  # Desktop session file is completely untouched
  desktop_after <- readBin(desktop_path, "raw", file.info(desktop_path)$size)
  expect_identical(desktop_after, desktop_before)

  # vpro_auth_status() reports r_session (never falls back to Desktop)
  st2 <- vpro_auth_status()
  expect_true(isTRUE(st2$signed_in))
  expect_identical(st2$source, "r_session")
  expect_identical(st2$email, "ecologist@gov.bc.ca")

  # vpro_logout() revokes R refresh token and deletes r_auth_session.json, leaving Desktop untouched
  out <- vpro_logout()
  expect_true(isTRUE(out$signed_out))
  expect_true(isTRUE(out$revoked))
  expect_true(isTRUE(out$session_removed))
  expect_false(file.exists(r_sess_path))
  expect_identical(readBin(desktop_path, "raw", file.info(desktop_path)$size), desktop_before)
})

test_that("vpro_login redacts password on HTTP failure and rejects missing credentials non-interactively", {
  isolate_cloud_auth_env()
  bad_pw <- "NeverLeakThisPassword#99"
  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      list(
        status = 401L,
        headers = c("content-type" = "application/json"),
        body = list(
          error = paste0("Invalid credentials for password=", bad_pw),
          code = "invalid_credentials"
        )
      )
    }
  ))

  err <- expect_error(
    vpro_login(email = "u@gov.bc.ca", password = bad_pw),
    class = "vpro_cloud_code_invalid_credentials"
  )
  full_msg <- paste(c(conditionMessage(err), format(err)), collapse = "\n")
  expect_false(grepl(bad_pw, full_msg, fixed = TRUE))

  if (!interactive()) {
    expect_error(vpro_login(), class = "vpro_error_cloud")
    expect_error(vpro_login(email = "u@gov.bc.ca"), class = "vpro_error_cloud")
  }
})

test_that("read-only Desktop auth_session.json fallback never refreshes or mutates Desktop tokens", {
  dirs <- isolate_cloud_auth_env()
  desktop_path <- file.path(dirs$config_dir, "auth_session.json")

  # Case 1: Unexpired Desktop accessToken when r_auth_session.json is absent
  future_exp <- format(Sys.time() + 1800, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC")
  desk_obj <- list(
    version = 1L,
    signedIn = TRUE,
    identityProvider = "vpro_account",
    authServerUrl = "https://vpro.devl.boostao.ca",
    userId = "u-desk",
    email = "desk@gov.bc.ca",
    displayName = "Desktop User",
    role = "contributor",
    tokenExpiresAt = future_exp,
    accessToken = make_fake_jwt(list(sub = "u-desk", email = "desk@gov.bc.ca", role = "contributor")),
    refreshToken = "DESKTOP-DO-NOT-TOUCH-REFRESH"
  )
  writeLines(as.character(jsonlite::toJSON(desk_obj, auto_unbox = TRUE)), desktop_path)
  desk_bytes_before <- readBin(desktop_path, "raw", file.info(desktop_path)$size)

  st <- vpro_auth_status()
  expect_true(isTRUE(st$signed_in))
  expect_identical(st$source, "desktop_readonly")
  expect_identical(st$email, "desk@gov.bc.ca")
  expect_identical(st$role, "contributor")

  # On 401 from /api/cloud/v1/status, R must NOT call /api/auth/refresh or touch Desktop's file
  refresh_called <- FALSE
  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      if (grepl("/api/auth/refresh", req$url, fixed = TRUE)) {
        refresh_called <<- TRUE
      }
      list(
        status = 401L,
        headers = c("content-type" = "application/json"),
        body = list(error = "token expired", code = "unauthorized")
      )
    }
  ))
  expect_error(
    vpro_master_connect(mode = "cloud", config_dir = dirs$config_dir),
    class = "vpro_cloud_http_401"
  )
  expect_false(refresh_called)
  expect_identical(readBin(desktop_path, "raw", file.info(desktop_path)$size), desk_bytes_before)

  # Case 2: Expired Desktop accessToken -> status is source = "none", never uses refreshToken
  desk_obj$tokenExpiresAt <- format(Sys.time() - 600, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC")
  writeLines(as.character(jsonlite::toJSON(desk_obj, auto_unbox = TRUE)), desktop_path)
  st_exp <- vpro_auth_status()
  expect_false(isTRUE(st_exp$signed_in))
  expect_identical(st_exp$source, "none")

  # Case 3: Non-vpro_account Desktop identityProvider ("oidc", "dev_evaluation") is rejected
  for (bad_idp in c("oidc", "dev_evaluation")) {
    desk_obj$tokenExpiresAt <- future_exp
    desk_obj$identityProvider <- bad_idp
    writeLines(as.character(jsonlite::toJSON(desk_obj, auto_unbox = TRUE)), desktop_path)
    st_idp <- vpro_auth_status()
    expect_false(isTRUE(st_idp$signed_in), info = bad_idp)
    expect_identical(st_idp$source, "none", info = bad_idp)
  }
})

test_that("401 triggers single-flight refresh retry on r_auth_session.json and atomically persists rotated token (0600)", {
  dirs <- isolate_cloud_auth_env()
  r_sess_path <- file.path(dirs$config_dir, "r_auth_session.json")

  tok_old <- make_fake_jwt(list(sub = "u-2", email = "c@gov.bc.ca", role = "contributor"))
  tok_new <- make_fake_jwt(list(sub = "u-2", email = "c@gov.bc.ca", role = "custodian"))
  rfr_old <- "refresh-v1-single-use"
  rfr_new <- "refresh-v2-rotated"

  sess_init <- list(
    version = 1L,
    serverUrl = "https://vpro.devl.boostao.ca",
    machineId = "r-machine-fixed",
    userId = "u-2",
    email = "c@gov.bc.ca",
    displayName = "Custodian Two",
    role = "contributor",
    expiresAt = format(Sys.time() + 1800, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC"),
    offlineExpiresAt = format(Sys.time() + 86400, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC"),
    accessToken = tok_old,
    refreshToken = rfr_old
  )
  vpro:::vpro_write_file_atomic_0600(
    r_sess_path,
    paste0(as.character(jsonlite::toJSON(sess_init, auto_unbox = TRUE)), "\n")
  )

  status_attempts <- 0L
  refresh_attempts <- 0L
  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      if (endsWith(req$url, "/api/cloud/v1/status")) {
        status_attempts <<- status_attempts + 1L
        auth_hdr <- unname(req$headers[["Authorization"]])
        if (identical(auth_hdr, paste0("Bearer ", tok_old))) {
          return(list(
            status = 401L,
            headers = c("content-type" = "application/json"),
            body = list(error = "access token expired", code = "unauthorized")
          ))
        }
        expect_identical(auth_hdr, paste0("Bearer ", tok_new))
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = make_status_payload("custodian")
        ))
      }
      if (endsWith(req$url, "/api/auth/refresh")) {
        refresh_attempts <<- refresh_attempts + 1L
        body_obj <- jsonlite::fromJSON(rawToChar(req$body_raw), simplifyVector = TRUE)
        expect_identical(body_obj$refreshToken, rfr_old)
        expect_identical(body_obj$machineId, "r-machine-fixed")
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            accessToken = tok_new,
            refreshToken = rfr_new,
            expiresAt = format(Sys.time() + 3600, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC"),
            offlineExpiresAt = format(Sys.time() + 14 * 86400, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC"),
            publicKey = "pk",
            kid = "k2",
            user = list(id = "u-2", email = "c@gov.bc.ca", displayName = "Custodian Two", role = "custodian")
          )
        ))
      }
      list(status = 404L, headers = character(), body = list(error = "nope", code = "not_found"))
    }
  ))

  pg <- vpro_master_connect(mode = "auto", config_dir = dirs$config_dir)
  expect_s3_class(pg, "vpro_pg_conn")
  expect_identical(pg$transport, "cloud")
  expect_true(isTRUE(pg$is_cloud))
  expect_identical(pg$role, "custodian")
  expect_identical(status_attempts, 2L)
  expect_identical(refresh_attempts, 1L)

  # Persisted file was atomically rotated and kept at 0600
  saved_after <- jsonlite::fromJSON(r_sess_path, simplifyVector = TRUE)
  expect_identical(saved_after$accessToken, tok_new)
  expect_identical(saved_after$refreshToken, rfr_new)
  expect_identical(saved_after$role, "custodian")
  if (.Platform$OS.type == "unix") {
    expect_identical(as.character(file.info(r_sess_path)$mode), "600")
  }

  # print() and disconnect() work cleanly on cloud handle
  pr_out <- paste(capture.output(print(pg), type = "message"), collapse = "\n")
  expect_match(pr_out, "cloud", fixed = TRUE)
  expect_false(grepl(tok_new, pr_out, fixed = TRUE))
  expect_false(grepl(rfr_new, pr_out, fixed = TRUE))

  expect_true(isTRUE(vpro_master_disconnect(pg)))
  expect_false(isTRUE(vpro_master_disconnect(pg)))
  expect_error(vpro_master_status(pg), class = "vpro_error_cloud")
})

test_that("VPRO_AUTH_ACCESS_TOKEN and vpro_master_connect mode = auto/cloud/pg dispatch cleanly", {
  dirs <- isolate_cloud_auth_env()
  env_jwt <- make_fake_jwt(list(
    sub = "u-ci",
    email = "ci-bot@gov.bc.ca",
    name = "CI Bot",
    role = "viewer",
    exp = as.numeric(Sys.time()) + 3600
  ))

  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      expect_identical(unname(req$headers[["Authorization"]]), paste0("Bearer ", env_jwt))
      list(
        status = 200L,
        headers = c("content-type" = "application/json"),
        body = make_status_payload("viewer")
      )
    }
  ))

  withr::with_envvar(c(VPRO_AUTH_ACCESS_TOKEN = env_jwt), {
    st <- vpro_auth_status()
    expect_true(isTRUE(st$signed_in))
    expect_identical(st$source, "env")
    expect_identical(st$email, "ci-bot@gov.bc.ca")
    expect_identical(st$role, "viewer")

    # mode = "auto" picks cloud transport and adopts live server role ("viewer")
    pg <- vpro_master_connect(config_dir = dirs$config_dir)
    expect_identical(pg$transport, "cloud")
    expect_identical(pg$role, "viewer")
    expect_identical(pg$auth_source, "env")

    # Requesting higher role than account owns fails clearly
    expect_error(
      vpro_master_connect(role = "custodian", mode = "cloud", config_dir = dirs$config_dir),
      "not.*custodian"
    )
    expect_error(
      vpro_master_connect(role = "contributor", mode = "cloud", config_dir = dirs$config_dir),
      "viewer"
    )

    # Incompatible mode/argument combinations fail cleanly
    expect_error(
      vpro_master_connect(mode = "pg", server = "https://vpro.devl.boostao.ca", config_dir = dirs$config_dir),
      class = "vpro_error_cloud"
    )
    expect_error(
      vpro_master_connect(mode = "cloud", host = "127.0.0.1", config_dir = dirs$config_dir),
      class = "vpro_error_cloud"
    )
    expect_error(
      vpro_master_connect(role = "viewer", mode = "pg", config_dir = dirs$config_dir),
      class = "vpro_error_cloud"
    )

    # Explicit PG args with mode = "auto" fall through to PG (never hijacked by cloud token)
    expect_error(
      vpro_master_connect(
        role = "contributor",
        host = "remote-pg.example.gov.bc.ca",
        user = "u",
        password = "p",
        sslmode = "disable",
        config_dir = dirs$config_dir
      ),
      class = "vpro_pg_tls_required"
    )
  })
})
