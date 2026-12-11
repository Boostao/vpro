import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const frontendDir = path.resolve(__dirname, '..');
const distDir = path.join(frontendDir, 'dist');

const MIME_TYPES = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.webp': 'image/webp',
  '.ico': 'image/x-icon',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.ttf': 'font/ttf',
  '.wasm': 'application/wasm',
  '.pbf': 'application/x-protobuf',
  '.txt': 'text/plain; charset=utf-8',
};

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

function resolveStaticPath(rootDir, pathname) {
  const decoded = decodeURIComponent(pathname.split('?')[0] || '/');
  const relative = decoded.replace(/^\/+/, '');
  const candidate = path.resolve(rootDir, relative || 'index.html');
  const normalizedRoot = path.resolve(rootDir);
  if (candidate !== normalizedRoot && !candidate.startsWith(normalizedRoot + path.sep)) {
    return null;
  }
  return candidate;
}

function startStaticServer(rootDir) {
  return new Promise((resolve, reject) => {
    const server = http.createServer((req, res) => {
      try {
        const method = (req.method || 'GET').toUpperCase();
        const rawUrl = req.url || '/';
        if (rawUrl === '/healthz') {
          res.writeHead(200, { 'Content-Type': 'text/plain; charset=utf-8' });
          res.end('ok');
          return;
        }
        if (method !== 'GET' && method !== 'HEAD') {
          res.writeHead(405, { 'Content-Type': 'text/plain; charset=utf-8' });
          res.end('Method Not Allowed');
          return;
        }

        let filePath = resolveStaticPath(rootDir, rawUrl);
        if (!filePath) {
          res.writeHead(403, { 'Content-Type': 'text/plain; charset=utf-8' });
          res.end('Forbidden');
          return;
        }

        if (fs.existsSync(filePath) && fs.statSync(filePath).isDirectory()) {
          filePath = path.join(filePath, 'index.html');
        }

        if (!fs.existsSync(filePath) || !fs.statSync(filePath).isFile()) {
          // SPA fallback for navigation routes; return 404 for explicit asset extensions.
          const ext = path.extname(filePath).toLowerCase();
          if (ext && ext !== '.html') {
            res.writeHead(404, { 'Content-Type': 'text/plain; charset=utf-8' });
            res.end('Not Found');
            return;
          }
          filePath = path.join(rootDir, 'index.html');
        }

        const ext = path.extname(filePath).toLowerCase();
        const contentType = MIME_TYPES[ext] || 'application/octet-stream';
        const data = fs.readFileSync(filePath);
        res.writeHead(200, {
          'Content-Type': contentType,
          'Cache-Control': 'no-cache',
        });
        if (method === 'HEAD') {
          res.end();
        } else {
          res.end(data);
        }
      } catch (err) {
        res.writeHead(500, { 'Content-Type': 'text/plain; charset=utf-8' });
        res.end(err instanceof Error ? err.message : String(err));
      }
    });

    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const addr = server.address();
      if (!addr || typeof addr === 'string') {
        server.close(() => reject(new Error('Failed to bind desktop E2E HTTP server')));
        return;
      }
      resolve({ server, port: addr.port });
    });
  });
}

function closeServer(server) {
  if (!server) return Promise.resolve();
  return new Promise((resolve) => {
    server.close(() => resolve());
    if (typeof server.closeAllConnections === 'function') {
      server.closeAllConnections();
    }
  });
}

async function main() {
  const passthroughArgs = process.argv.slice(2);
  const skipBuild =
    process.env.VPRO_E2E_SKIP_DESKTOP_BUILD === '1' && fs.existsSync(path.join(distDir, 'index.html'));

  if (!skipBuild) {
    console.log('[e2e-desktop] Building Desktop frontend bundle (npm run build)...');
    runChecked(process.platform === 'win32' ? 'npm.cmd' : 'npm', ['run', 'build'], {
      cwd: frontendDir,
      env: process.env,
    });
  } else {
    console.log('[e2e-desktop] Reusing existing Desktop dist/ bundle (VPRO_E2E_SKIP_DESKTOP_BUILD=1).');
  }

  if (!fs.existsSync(path.join(distDir, 'index.html'))) {
    throw new Error(`Desktop dist/index.html not found at ${distDir}`);
  }

  let server = null;
  let pwChild = null;
  const cleanup = async () => {
    if (pwChild && pwChild.exitCode === null) {
      pwChild.kill('SIGTERM');
    }
    pwChild = null;
    await closeServer(server);
    server = null;
  };

  const handleSignal = (sig) => {
    void cleanup().finally(() => process.exit(sig === 'SIGINT' ? 130 : 143));
  };
  process.once('SIGINT', handleSignal);
  process.once('SIGTERM', handleSignal);

  try {
    const started = await startStaticServer(distDir);
    server = started.server;
    const baseUrl = `http://127.0.0.1:${started.port}`;
    console.log(`[e2e-desktop] Serving Desktop dist/ at ${baseUrl}. Launching Playwright Chromium E2E suite...`);

    const playwrightBin = path.join(
      frontendDir,
      'node_modules',
      '.bin',
      process.platform === 'win32' ? 'playwright.cmd' : 'playwright'
    );

    const pwExitCode = await new Promise((resolve, reject) => {
      const child = spawn(
        playwrightBin,
        ['test', '--config', 'e2e/playwright.config.mjs', ...passthroughArgs],
        {
          cwd: frontendDir,
          env: {
            ...process.env,
            VPRO_E2E_MODE: 'desktop',
            VPRO_E2E_BASE_URL: baseUrl,
          },
          stdio: 'inherit',
        }
      );
      pwChild = child;
      child.on('error', reject);
      child.on('close', (code) => {
        pwChild = null;
        resolve(code ?? 1);
      });
    });

    if (pwExitCode !== 0) {
      process.exitCode = pwExitCode;
    }
  } finally {
    process.off('SIGINT', handleSignal);
    process.off('SIGTERM', handleSignal);
    await cleanup();
  }
}

main().catch((err) => {
  console.error(`[e2e-desktop] Fatal error: ${err instanceof Error ? err.message : String(err)}`);
  process.exit(1);
});
