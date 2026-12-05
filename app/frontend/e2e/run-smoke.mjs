import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const frontendDir = path.resolve(__dirname, '..');
const appDir = path.resolve(frontendDir, '..');
const resourcesDir = path.join(appDir, 'resources');
const distWebDir = path.join(frontendDir, 'dist-web');
const exeSuffix = process.platform === 'win32' ? '.exe' : '';

function allocateLoopbackPort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.unref();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const addr = server.address();
      if (!addr || typeof addr === 'string') {
        server.close(() => reject(new Error('Failed to allocate loopback port')));
        return;
      }
      const { port } = addr;
      server.close((err) => {
        if (err) reject(err);
        else resolve(port);
      });
    });
  });
}

function runChecked(command, args, opts = {}) {
  const res = spawnSync(command, args, {
    stdio: 'inherit',
    ...opts,
  });
  if (res.error) {
    throw res.error;
  }
  if (res.status !== 0) {
    throw new Error(`Command failed (${res.status}): ${command} ${args.join(' ')}`);
  }
}

async function waitForHealth(url, serverProc, getLogs, timeoutMs = 30_000) {
  const deadline = Date.now() + timeoutMs;
  let lastErr = '';
  while (Date.now() < deadline) {
    if (serverProc.exitCode !== null) {
      throw new Error(
        `vpro-web exited prematurely with code ${serverProc.exitCode}.\n--- vpro-web logs ---\n${getLogs()}`
      );
    }
    try {
      const resp = await fetch(url, { signal: AbortSignal.timeout(1500) });
      if (resp.ok) {
        return;
      }
      lastErr = `HTTP ${resp.status}`;
    } catch (err) {
      lastErr = err instanceof Error ? err.message : String(err);
    }
    await new Promise((r) => setTimeout(r, 200));
  }
  throw new Error(`Timed out waiting for ${url} (${lastErr}).\n--- vpro-web logs ---\n${getLogs()}`);
}

async function stopProcess(child) {
  if (!child || child.exitCode !== null) return;
  child.kill('SIGTERM');
  const exited = await Promise.race([
    new Promise((resolve) => child.once('exit', () => resolve(true))),
    new Promise((resolve) => setTimeout(() => resolve(false), 5000)),
  ]);
  if (!exited && child.exitCode === null) {
    child.kill('SIGKILL');
    await new Promise((resolve) => child.once('exit', resolve));
  }
}

async function main() {
  const passthroughArgs = process.argv.slice(2);
  const skipWebBuild =
    process.env.VPRO_E2E_SKIP_WEB_BUILD === '1' && fs.existsSync(path.join(distWebDir, 'index.html'));

  if (!skipWebBuild) {
    console.log('[e2e-smoke] Building read-only web frontend bundle (npm run build:web)...');
    runChecked(process.platform === 'win32' ? 'npm.cmd' : 'npm', ['run', 'build:web'], {
      cwd: frontendDir,
      env: process.env,
    });
  } else {
    console.log('[e2e-smoke] Reusing existing dist-web bundle (VPRO_E2E_SKIP_WEB_BUILD=1).');
  }

  const tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'vpro-e2e-smoke-'));
  let serverProc = null;
  const serverLogs = [];

  const cleanup = async () => {
    await stopProcess(serverProc);
    serverProc = null;
    try {
      fs.rmSync(tmpRoot, { recursive: true, force: true });
    } catch {
      // Best-effort temp cleanup.
    }
  };

  const handleSignal = (sig) => {
    void cleanup().finally(() => process.exit(sig === 'SIGINT' ? 130 : 143));
  };
  process.once('SIGINT', handleSignal);
  process.once('SIGTERM', handleSignal);

  try {
    const binDir = path.join(tmpRoot, 'bin');
    const snapshotDir = path.join(tmpRoot, 'snapshot');
    const exportsDir = path.join(tmpRoot, 'exports');
    const pmtilesDir = path.join(tmpRoot, 'pmtiles');
    fs.mkdirSync(binDir, { recursive: true });
    fs.mkdirSync(exportsDir, { recursive: true });
    fs.mkdirSync(pmtilesDir, { recursive: true });

    const goEnv = {
      ...process.env,
      CGO_ENABLED: '1',
      GOTOOLCHAIN: process.env.GOTOOLCHAIN || 'go1.27.4+auto',
    };

    const snapshotBin =
      process.env.VPRO_E2E_SNAPSHOT_BIN || path.join(binDir, `vpro-snapshot${exeSuffix}`);
    const webBin = process.env.VPRO_E2E_WEB_BIN || path.join(binDir, `vpro-web${exeSuffix}`);

    if (!process.env.VPRO_E2E_SNAPSHOT_BIN) {
      console.log('[e2e-smoke] Building hermetic vpro-snapshot (-tags vpro_headless)...');
      runChecked('go', ['build', '-tags', 'vpro_headless', '-o', snapshotBin, './cmd/vpro-snapshot'], {
        cwd: appDir,
        env: goEnv,
      });
    }
    if (!process.env.VPRO_E2E_WEB_BIN) {
      console.log('[e2e-smoke] Building hermetic vpro-web (-tags vpro_headless)...');
      runChecked('go', ['build', '-tags', 'vpro_headless', '-o', webBin, './cmd/vpro-web'], {
        cwd: appDir,
        env: goEnv,
      });
    }

    const sampleDb = path.join(resourcesDir, 'Sample.db');
    const supportDir = path.join(resourcesDir, 'database-family');
    const vlistsDb = path.join(supportDir, 'VLists.db');

    console.log('[e2e-smoke] Building and verifying hermetic Sample.db read-only snapshot...');
    runChecked(
      snapshotBin,
      [
        'build',
        '--source',
        sampleDb,
        '--vlists',
        vlistsDb,
        '--support-dir',
        supportDir,
        '--out',
        snapshotDir,
        '--snapshot-id',
        'smoke-sample',
        '--redact=false',
        '--confirm-unredacted',
        '--force',
      ],
      { cwd: appDir, stdio: ['ignore', 'ignore', 'inherit'] }
    );
    runChecked(snapshotBin, ['verify', '--bundle', snapshotDir], {
      cwd: appDir,
      stdio: ['ignore', 'ignore', 'inherit'],
    });

    const publicPort = await allocateLoopbackPort();
    const internalPort = await allocateLoopbackPort();
    const baseUrl = `http://127.0.0.1:${publicPort}`;

    console.log(`[e2e-smoke] Starting local vpro-web at ${baseUrl}...`);
    serverProc = spawn(webBin, [], {
      cwd: tmpRoot,
      env: {
        ...process.env,
        VPRO_WEB_ENV: 'dev',
        VPRO_WEB_DATA_DIR: snapshotDir,
        VPRO_WEB_STATIC_DIR: distWebDir,
        VPRO_WEB_EXPORT_DIR: exportsDir,
        VPRO_WEB_PMTILES_DIR: pmtilesDir,
        VPRO_WEB_LISTEN_ADDR: `127.0.0.1:${publicPort}`,
        VPRO_WEB_INTERNAL_ADDR: `127.0.0.1:${internalPort}`,
        VPRO_RSCRIPT_PATH: 'none',
        VPRO_QUARTO_PATH: 'none',
      },
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    serverProc.stdout.on('data', (chunk) => serverLogs.push(chunk.toString('utf8')));
    serverProc.stderr.on('data', (chunk) => serverLogs.push(chunk.toString('utf8')));

    await waitForHealth(`${baseUrl}/healthz`, serverProc, () => serverLogs.join(''));
    console.log('[e2e-smoke] vpro-web /healthz OK. Launching Playwright Chromium smoke suite...');

    const playwrightBin = path.join(
      frontendDir,
      'node_modules',
      '.bin',
      process.platform === 'win32' ? 'playwright.cmd' : 'playwright'
    );

    const pwRes = spawnSync(
      playwrightBin,
      ['test', '--config', 'e2e/playwright.config.mjs', ...passthroughArgs],
      {
        cwd: frontendDir,
        env: {
          ...process.env,
          VPRO_E2E_BASE_URL: baseUrl,
        },
        stdio: 'inherit',
      }
    );

    if (pwRes.error) {
      throw pwRes.error;
    }
    if (pwRes.status !== 0) {
      console.error('--- vpro-web logs ---');
      console.error(serverLogs.join(''));
      process.exitCode = pwRes.status ?? 1;
    }
  } finally {
    process.off('SIGINT', handleSignal);
    process.off('SIGTERM', handleSignal);
    await cleanup();
  }
}

main().catch((err) => {
  console.error(`[e2e-smoke] Fatal error: ${err instanceof Error ? err.message : String(err)}`);
  process.exit(1);
});
