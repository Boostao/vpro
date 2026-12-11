const assert = require('node:assert/strict');
const { existsSync, readFileSync } = require('node:fs');
const path = require('node:path');
const { test } = require('node:test');
const vm = require('node:vm');
const ts = require('typescript');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const { componentFunctions } = require('./svelteTestHelpers.cjs');

const FE_ROOT = path.resolve(__dirname, '..');
const SRC_ROOT = path.join(FE_ROOT, 'src');

function readSrc(relPath) {
  return readFileSync(path.join(SRC_ROOT, relPath), 'utf8');
}

function compileSvelte(relPath, generate = 'client') {
  const compiled = compile(readSrc(relPath), {
    filename: path.join(SRC_ROOT, relPath),
    generate,
    dev: false,
  });
  assert.equal(
    compiled.warnings.length,
    0,
    `${relPath} (${generate}) compiled with warnings: ${compiled.warnings.map((w) => w.message).join('; ')}`
  );
  return compiled;
}

function loadTopBarServer() {
  const compiled = compileSvelte('web/WebExplorerTopBar.svelte', 'server');
  const cjs = ts.transpileModule(compiled.js.code, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      esModuleInterop: true,
    },
  }).outputText;

  const iconStub = new Proxy(
    {},
    {
      get(_target, prop) {
        if (prop === '__esModule') return true;
        return () => '';
      },
    }
  );
  const mod = { exports: {} };
  const ctx = {
    Object,
    Array,
    Number,
    String,
    Boolean,
    console,
    module: mod,
    exports: mod.exports,
    require(specifier) {
      if (specifier === '@lucide/svelte') return iconStub;
      if (specifier.startsWith('svelte')) return require(specifier);
      throw new Error(`Unexpected require("${specifier}")`);
    },
  };
  ctx.globalThis = ctx;
  vm.runInNewContext(cjs, ctx, { filename: 'web/WebExplorerTopBar.svelte' });
  return mod.exports.default;
}

function makeKeyEvent(overrides = {}) {
  return {
    key: '',
    code: '',
    altKey: false,
    ctrlKey: false,
    metaKey: false,
    shiftKey: false,
    defaultPrevented: false,
    target: { tagName: 'BODY', isContentEditable: false },
    preventDefault() {
      this.defaultPrevented = true;
    },
    ...overrides,
  };
}

test('WebExplorerTopBar renders Feedback trigger and Alt+1..4 tab shortcut titles cleanly with zero emojis', () => {
  const emojiRe = /\p{Extended_Pictographic}/u;
  assert.equal(emojiRe.test(readSrc('web/WebExplorerTopBar.svelte')), false);
  assert.equal(emojiRe.test(readSrc('web/WebBECMasterExplorer.svelte')), false);

  compileSvelte('web/WebExplorerTopBar.svelte', 'client');
  compileSvelte('web/WebExplorerTopBar.svelte', 'server');
  compileSvelte('web/WebBECMasterExplorer.svelte', 'client');
  compileSvelte('web/WebBECMasterExplorer.svelte', 'server');

  const TopBar = loadTopBarServer();
  const html = render(TopBar, {
    props: {
      activeTab: 'map',
      snapshotId: 'becmaster-2026-11',
      snapshotDate: '2026-11-25',
      snapshotTotalPlots: 71567,
      redacted: true,
      redactionNotice: '10 km protection',
      externalLinks: [],
      authEnabled: false,
      isAuthSignedIn: false,
      isAuthCustodian: false,
      authDisplayName: '',
      authRoleShortLabel: '',
      usersDrawerOpen: false,
      onOpenAuthModal: () => {},
      onOpenFeedback: () => {},
      showContextSelectors: false,
      ctxState: null,
      switchingContext: false,
      onSwitchContext: () => {},
    },
  }).body;

  assert.match(html, /data-web-feedback-button/);
  assert.match(html, />Feedback<\/span>/);
  assert.match(html, /title="Map &amp; Filter \(Alt\+1\)"/);
  assert.match(html, /title="Datasheet \(Alt\+2\)"/);
  assert.match(html, /title="Reports \(Alt\+3\)"/);
  assert.match(html, /title="Analysis \(Alt\+4\)"/);
  assert.equal(emojiRe.test(html), false);

  const explorerSrc = readSrc('web/WebBECMasterExplorer.svelte');
  assert.ok(explorerSrc.includes("import('../shared/FeedbackModal.svelte')"));
  assert.match(explorerSrc, /<svelte:window\s+onkeydown=\{handleExplorerKeydown\}\s*\/>/);
  assert.equal(existsSync(path.join(SRC_ROOT, 'shared', 'FeedbackModal.svelte')), true);
});

test('WebBECMasterExplorer keyboard shortcuts support Alt+1..4 tab switching, / search focus, and prioritized Esc closing', async () => {
  const focused = [];
  const selected = [];
  const drawModes = [];

  const searchMapInput = {
    disabled: false,
    focus() {
      focused.push('map-search');
    },
    select() {
      selected.push('map-search');
    },
  };
  const searchDatasheetInput = {
    disabled: false,
    focus() {
      focused.push('datasheet-search');
    },
    select() {
      selected.push('datasheet-search');
    },
  };

  const fakeRoot = {
    querySelector(sel) {
      if (sel.includes('data-web-filter-sidebar')) return searchMapInput;
      if (sel.includes('data-web-datasheet-view')) return searchDatasheetInput;
      return null;
    },
  };

  const host = componentFunctions(
    'web/WebBECMasterExplorer.svelte',
    ['isEditableShortcutTarget', 'focusVisibleExplorerSearch', 'handleExplorerKeydown'],
    {
      WEB_TAB_SHORTCUTS: { '1': 'map', '2': 'datasheet', '3': 'reports', '4': 'analysis' },
      activeTab: 'map',
      sidebarCollapsed: true,
      feedbackModalOpen: false,
      authModalOpen: false,
      usersDrawerOpen: false,
      activePlotNumber: null,
      activeDrawMode: 'idle',
      explorerRootEl: fakeRoot,
      queueMicrotask,
      mapCanvasRef: {
        setDrawMode(mode) {
          drawModes.push(mode);
        },
      },
    }
  );

  // 1. Alt+1..Alt+4 switches tabs cleanly
  for (const [digit, expected] of [
    ['2', 'datasheet'],
    ['3', 'reports'],
    ['4', 'analysis'],
    ['1', 'map'],
  ]) {
    const ev = makeKeyEvent({ key: digit, code: `Digit${digit}`, altKey: true });
    host.actions.handleExplorerKeydown(ev);
    assert.equal(ev.defaultPrevented, true);
    assert.equal(host.activeTab, expected);
  }

  // Ctrl+Alt+2 (e.g. AltGr) must NOT hijack tab switching
  const altGrEv = makeKeyEvent({ key: '2', code: 'Digit2', altKey: true, ctrlKey: true });
  host.actions.handleExplorerKeydown(altGrEv);
  assert.equal(altGrEv.defaultPrevented, false);
  assert.equal(host.activeTab, 'map');

  // 2. `/` expands collapsed filter sidebar on Map tab and focuses filter search
  const slashMapEv = makeKeyEvent({ key: '/' });
  host.actions.handleExplorerKeydown(slashMapEv);
  assert.equal(slashMapEv.defaultPrevented, true);
  assert.equal(host.sidebarCollapsed, false);
  await new Promise((resolve) => queueMicrotask(resolve));
  assert.deepEqual(focused, ['map-search']);
  assert.deepEqual(selected, ['map-search']);

  // `/` on Datasheet tab focuses datasheet search
  host.activeTab = 'datasheet';
  const slashDsEv = makeKeyEvent({ key: '/' });
  host.actions.handleExplorerKeydown(slashDsEv);
  assert.equal(slashDsEv.defaultPrevented, true);
  assert.deepEqual(focused, ['map-search', 'datasheet-search']);

  // `/` inside text input / textarea / select / contentEditable is ignored
  for (const target of [
    { tagName: 'INPUT', isContentEditable: false },
    { tagName: 'TEXTAREA', isContentEditable: false },
    { tagName: 'SELECT', isContentEditable: false },
    { tagName: 'DIV', isContentEditable: true },
  ]) {
    const ev = makeKeyEvent({ key: '/', target });
    host.actions.handleExplorerKeydown(ev);
    assert.equal(ev.defaultPrevented, false);
  }

  // 3. Escape closes open overlays one layer at a time in top-most priority order
  host.feedbackModalOpen = true;
  host.authModalOpen = true;
  host.usersDrawerOpen = true;
  host.activePlotNumber = '00337';
  host.activeDrawMode = 'polygon';

  // While feedbackModalOpen is true, Alt+2 is blocked
  const blockedTabEv = makeKeyEvent({ key: '2', code: 'Digit2', altKey: true });
  host.actions.handleExplorerKeydown(blockedTabEv);
  assert.equal(host.activeTab, 'datasheet');
  assert.equal(blockedTabEv.defaultPrevented, false);

  const esc1 = makeKeyEvent({ key: 'Escape' });
  host.actions.handleExplorerKeydown(esc1);
  assert.equal(esc1.defaultPrevented, true);
  assert.equal(host.feedbackModalOpen, false);
  assert.equal(host.authModalOpen, true);

  const esc2 = makeKeyEvent({ key: 'Escape' });
  host.actions.handleExplorerKeydown(esc2);
  assert.equal(host.authModalOpen, false);
  assert.equal(host.usersDrawerOpen, true);

  const esc3 = makeKeyEvent({ key: 'Escape' });
  host.actions.handleExplorerKeydown(esc3);
  assert.equal(host.usersDrawerOpen, false);
  assert.equal(host.activePlotNumber, '00337');

  const esc4 = makeKeyEvent({ key: 'Escape' });
  host.actions.handleExplorerKeydown(esc4);
  assert.equal(host.activePlotNumber, null);
  assert.equal(host.activeDrawMode, 'polygon');

  const esc5 = makeKeyEvent({ key: 'Escape' });
  host.actions.handleExplorerKeydown(esc5);
  assert.equal(host.activeDrawMode, 'idle');
  assert.deepEqual(drawModes, ['idle']);

  // Already-handled Escape (e.g. ModalDialogTrap capture listener) does not double-close
  host.usersDrawerOpen = true;
  const handledEsc = makeKeyEvent({ key: 'Escape', defaultPrevented: true });
  host.actions.handleExplorerKeydown(handledEsc);
  assert.equal(host.usersDrawerOpen, true);
});
