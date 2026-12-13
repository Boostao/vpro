const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const { componentFunctions, loadTypeScript, serverComponent, srcPath } = require('./svelteTestHelpers.cjs');

const EMOJI_RE = /\p{Extended_Pictographic}/u;

const SAMPLE_SCAN = {
  folderPath: '/field/haida-photos',
  project: 'Haida',
  recursive: false,
  totalFilesScanned: 4,
  matched: [
    {
      sourcePath: '/field/haida-photos/00337-1.jpg',
      relativePath: '00337-1.jpg',
      fileName: '00337-1.jpg',
      plotNumber: '00337',
      sequenceLabel: '1',
      matchKind: 'exact',
      mime: 'image/jpeg',
      width: 1600,
      height: 1200,
      fileSize: 245760,
      sha256: '1'.repeat(64),
    },
    {
      sourcePath: '/field/haida-photos/00337-2.jpg',
      relativePath: '00337-2.jpg',
      fileName: '00337-2.jpg',
      plotNumber: '00337',
      sequenceLabel: '2',
      matchKind: 'case_insensitive',
      mime: 'image/jpeg',
      width: 1200,
      height: 900,
      fileSize: 184320,
      sha256: '2'.repeat(64),
    },
  ],
  alreadyImported: [
    {
      sourcePath: '/field/haida-photos/00042-1.jpg',
      relativePath: '00042-1.jpg',
      fileName: '00042-1.jpg',
      plotNumber: '00042',
      sequenceLabel: '1',
      matchKind: 'exact',
      mime: 'image/jpeg',
      width: 800,
      height: 600,
      fileSize: 98304,
      sha256: '3'.repeat(64),
      duplicateReason: 'same image already linked to plot 00042',
    },
  ],
  unmatched: [
    {
      sourcePath: '/field/haida-photos/DSC_9999.jpg',
      relativePath: 'DSC_9999.jpg',
      fileName: 'DSC_9999.jpg',
      parsedPlotHint: 'DSC',
      reason: 'plot "DSC" does not exist in Haida_Env',
    },
  ],
};

test('Option C bulk photo Svelte components compile cleanly with 0 warnings and zero emojis', () => {
  const files = [
    'pictures/PictureManager.svelte',
    'pictures/PicturePanel.svelte',
    'pictures/BulkPhotoImportModal.svelte',
    'pictures/BulkPhotoPreviewTables.svelte',
    'pictures/BulkPhotoSummaryBanner.svelte',
  ];
  for (const rel of files) {
    const file = srcPath(rel);
    const src = readFileSync(file, 'utf8');
    assert.equal(EMOJI_RE.test(src), false, `${rel} must contain zero emojis`);
    for (const target of ['client', 'server']) {
      const compiled = compile(src, { filename: file, generate: target });
      assert.deepEqual(compiled.warnings, [], `${rel} (${target}) emitted Svelte compiler warnings`);
    }
  }
});

test('PictureManager exposes opt-in bulk folder button on Desktop and hides/blocks bulk import in Web Explorer read-only mode', async () => {
  const quality = loadTypeScript('entry/qualityEditor.ts', { './becEditor': loadTypeScript('entry/becEditor.ts') });
  const lookup = loadTypeScript('shared/scopedPlotLookup.ts', { './qualityEditor': quality });

  function renderManager(webReadOnly) {
    const priorDefine = globalThis.__VPRO_WEB_READONLY__;
    globalThis.__VPRO_WEB_READONLY__ = webReadOnly;
    try {
      const bulkMod = loadTypeScript('pictures/bulkPhotoImport.ts', {
        '../../bindings/github.com/boostao/vpro/app': { LifecycleService: {}, PictureService: {} },
        '../web/runtimeMode': { IS_WEB_READONLY: webReadOnly },
      });
      const Comp = serverComponent(
        readFileSync(srcPath('pictures/PictureManager.svelte'), 'utf8'),
        'pictures/PictureManager.svelte',
        {
          '../web/runtimeMode': { IS_WEB_READONLY: webReadOnly },
          './bulkPhotoImport': bulkMod,
          './PicturePanel.svelte': { default: () => {} },
          './scopedPlotLookup': lookup,
          './pictureMetadataSessions': { pictureMetadataSession: () => undefined },
          './pictureCreationSessions': { pictureCreationSession: () => undefined },
          './PictureCreationPanel.svelte': { default: () => {} },
          './pictureLifecycleSessions': { pictureLifecycleSession: () => undefined },
          './PictureLifecyclePanel.svelte': { default: () => {} },
        }
      );
      return render(Comp, {
        props: { contextId: 'ctx-pic', project: 'Haida', initialPlot: '00337', onBusyChange: () => {} },
      }).body;
    } finally {
      if (priorDefine === undefined) {
        delete globalThis.__VPRO_WEB_READONLY__;
      } else {
        globalThis.__VPRO_WEB_READONLY__ = priorDefine;
      }
    }
  }

  // Desktop renders opt-in Import Folder button and keeps existing plot selector untouched
  const desktopHtml = renderManager(false);
  assert.match(desktopHtml, /data-bulk-photo-open/);
  assert.match(desktopHtml, /Import Folder \(Plot-1\.jpg\)/);
  assert.match(desktopHtml, /id="picture-manager-plot"/);

  // Web Explorer completely hides Import Folder button and library settings
  const webHtml = renderManager(true);
  assert.doesNotMatch(webHtml, /data-bulk-photo-open/);
  assert.doesNotMatch(webHtml, /Import Folder \(Plot-1\.jpg\)/);
  assert.doesNotMatch(webHtml, /data-picture-manager-options/);

  // Defense-in-depth: defaultBulkPhotoImportPort rejects all 4 calls in Web read-only mode without touching RPCs
  let rpcCount = 0;
  const webPortMod = loadTypeScript('pictures/bulkPhotoImport.ts', {
    '../../bindings/github.com/boostao/vpro/app': {
      LifecycleService: { ChooseDirectory: async () => (++rpcCount, '/tmp') },
      PictureService: {
        ScanBulkPhotoFolder: async () => (++rpcCount, SAMPLE_SCAN),
        ImportBulkPhotos: async () => (++rpcCount, null),
        UndoBulkPhotoImport: async () => (++rpcCount, null),
      },
    },
    '../web/runtimeMode': { IS_WEB_READONLY: true },
  });
  await assert.rejects(() => webPortMod.defaultBulkPhotoImportPort.chooseDirectory('Select', ''), /desktop app/i);
  await assert.rejects(
    () => webPortMod.defaultBulkPhotoImportPort.scanFolder('ctx-w', { folderPath: '/tmp' }),
    /desktop app/i
  );
  await assert.rejects(
    () => webPortMod.defaultBulkPhotoImportPort.importPhotos('ctx-w', { folderPath: '/tmp', confirmed: [] }),
    /desktop app/i
  );
  await assert.rejects(() => webPortMod.defaultBulkPhotoImportPort.undoImport('ctx-w', 'batch-1'), /desktop app/i);
  assert.equal(rpcCount, 0, 'Web read-only guard must block bulk photo calls before any RPC');

  // BulkPhotoImportModal renders nothing in Web Explorer even when open=true
  const ModalWeb = serverComponent(
    readFileSync(srcPath('pictures/BulkPhotoImportModal.svelte'), 'utf8'),
    'pictures/BulkPhotoImportModal.svelte',
    { '../web/runtimeMode': { IS_WEB_READONLY: true }, './bulkPhotoImport': webPortMod }
  );
  const webModalHtml = render(ModalWeb, {
    props: {
      open: true,
      contextId: 'ctx-w',
      project: 'Haida',
      initialScan: SAMPLE_SCAN,
      onImported: () => {},
      onClose: () => {},
    },
  }).body;
  assert.doesNotMatch(webModalHtml, /data-bulk-photo-modal/);
});

test('BulkPhotoImportModal renders matched candidates, unmatched reasons, and executes 2-step scan -> selective import', async () => {
  const bulkMod = loadTypeScript('pictures/bulkPhotoImport.ts', {
    '../../bindings/github.com/boostao/vpro/app': { LifecycleService: {}, PictureService: {} },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });

  // 1. SSR preview modal renders leading-zero PlotNumber, slot index, checkboxes, already-linked, and unmatched reasons
  const ModalDesktop = serverComponent(
    readFileSync(srcPath('pictures/BulkPhotoImportModal.svelte'), 'utf8'),
    'pictures/BulkPhotoImportModal.svelte',
    {
      '../web/runtimeMode': { IS_WEB_READONLY: false },
      './bulkPhotoImport': bulkMod,
    }
  );
  const modalHtml = render(ModalDesktop, {
    props: {
      open: true,
      contextId: 'ctx-bulk',
      project: 'Haida',
      initialScan: SAMPLE_SCAN,
      onImported: () => {},
      onClose: () => {},
    },
  }).body;

  assert.match(modalHtml, /data-bulk-photo-modal/);
  assert.match(modalHtml, /data-bulk-photo-choose-folder/);
  assert.match(modalHtml, /data-bulk-photo-recursive/);
  assert.match(modalHtml, /data-bulk-photo-matched-table/);
  assert.match(modalHtml, /data-bulk-candidate-plot="00337"/);
  assert.match(modalHtml, /00337-1\.jpg/);
  assert.match(modalHtml, /#1/);
  assert.match(modalHtml, /#2/);
  assert.match(modalHtml, /Case-insensitive/);
  assert.match(modalHtml, /data-bulk-photo-already-imported/);
  assert.match(modalHtml, /same image already linked to plot 00042/);
  assert.match(modalHtml, /data-bulk-photo-unmatched-table/);
  assert.match(modalHtml, /DSC_9999\.jpg/);
  assert.match(modalHtml, /does not exist in Haida_Env/);
  assert.match(modalHtml, /Import 2 Selected Photos/);

  // 2. Step 1 (ChooseDirectory cancel vs selection + recursive toggle -> ScanBulkPhotoFolder)
  //    and Step 2 (toggle candidate checkbox -> ImportBulkPhotos with ONLY selected candidates)
  const portCalls = [];
  const importedEvents = [];
  let chooseCalls = 0;
  const mockPort = {
    chooseDirectory: async (title, initialDir) => {
      chooseCalls += 1;
      portCalls.push(['choose', title, initialDir]);
      return chooseCalls === 1 ? '' : '/field/haida-photos';
    },
    scanFolder: async (cid, req) => {
      portCalls.push(['scan', cid, req]);
      return { ...SAMPLE_SCAN, recursive: Boolean(req.recursive) };
    },
    importPhotos: async (cid, req) => {
      portCalls.push(['import', cid, req]);
      return {
        batchId: 'batch-42',
        undoGroupId: 'undo-42',
        project: 'Haida',
        importedCount: req.confirmed.length,
        skippedCount: 0,
        imported: req.confirmed.map((c, idx) => ({
          id: 100 + idx,
          plotNumber: c.plotNumber,
          picDir: 'Default',
          picName: c.fileName,
          sha256: c.sha256,
          width: c.width,
          height: c.height,
        })),
        errors: [],
      };
    },
    undoImport: async () => null,
  };

  const modalCtx = componentFunctions(
    'pictures/BulkPhotoImportModal.svelte',
    ['applyScan', 'toggleCandidate', 'setAllCandidates', 'chooseFolder', 'scanFolder', 'handleRecursiveChange', 'confirmImport'],
    {
      IS_WEB_READONLY: false,
      contextId: 'ctx-bulk',
      project: 'Haida',
      initialDir: '/default/pics',
      folderPath: '',
      recursive: false,
      scan: null,
      selectedKeys: new Set(),
      picking: false,
      scanning: false,
      importing: false,
      busy: false,
      errorMessage: '',
      scanGen: 0,
      port: mockPort,
      candidateSelectionKey: bulkMod.candidateSelectionKey,
      normalizeBulkPhotoScan: bulkMod.normalizeBulkPhotoScan,
      normalizeBulkPhotoImportResult: bulkMod.normalizeBulkPhotoImportResult,
      selectConfirmedCandidates: bulkMod.selectConfirmedCandidates,
      formatError: (e) => String(e),
      notifications: { error() {}, success() {} },
      onImported: (res) => importedEvents.push(res),
    }
  );

  // Cancel native folder picker -> no error, no scan called
  await modalCtx.actions.chooseFolder();
  assert.equal(modalCtx.folderPath, '');
  assert.equal(modalCtx.errorMessage, '');
  assert.equal(portCalls.length, 1);

  // Choose folder -> automatically scans with recursive=false and selects both matched items
  await modalCtx.actions.chooseFolder();
  assert.equal(modalCtx.folderPath, '/field/haida-photos');
  assert.equal(modalCtx.scan.matched.length, 2);
  assert.equal(modalCtx.selectedKeys.size, 2);
  assert.deepEqual(JSON.parse(JSON.stringify(portCalls[2])), [
    'scan',
    'ctx-bulk',
    { folderPath: '/field/haida-photos', recursive: false },
  ]);

  // Toggle "Include subfolders" -> automatically rescans with recursive=true
  modalCtx.actions.handleRecursiveChange(true);
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(JSON.parse(JSON.stringify(portCalls[3])), [
    'scan',
    'ctx-bulk',
    { folderPath: '/field/haida-photos', recursive: true },
  ]);

  // Deselect second candidate -> confirm imports ONLY first candidate
  modalCtx.actions.toggleCandidate('/field/haida-photos/00337-2.jpg', false);
  assert.equal(modalCtx.selectedKeys.size, 1);
  await modalCtx.actions.confirmImport();
  assert.equal(importedEvents.length, 1);
  assert.equal(importedEvents[0].batchId, 'batch-42');
  assert.equal(importedEvents[0].importedCount, 1);
  assert.equal(portCalls[4][0], 'import');
  assert.equal(portCalls[4][2].confirmed.length, 1);
  assert.equal(portCalls[4][2].confirmed[0].fileName, '00337-1.jpg');
  assert.equal(portCalls[4][2].confirmed[0].plotNumber, '00337');
});

test('PictureManager Step 3 summary banner + Undo Import refreshes photo gallery on import and undo', async () => {
  const bulkMod = loadTypeScript('pictures/bulkPhotoImport.ts', {
    '../../bindings/github.com/boostao/vpro/app': { LifecycleService: {}, PictureService: {} },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });

  const sampleResult = bulkMod.normalizeBulkPhotoImportResult({
    batchId: 'batch-99',
    undoGroupId: 'undo-99',
    project: 'Haida',
    importedCount: 2,
    skippedCount: 1,
    imported: [
      { id: 1, plotNumber: '00337', picDir: 'Default', picName: '00337-1.jpg', sha256: 'a'.repeat(64), width: 100, height: 100 },
      { id: 2, plotNumber: '00042', picDir: 'Default', picName: '00042-1.jpg', sha256: 'b'.repeat(64), width: 100, height: 100 },
    ],
    errors: [],
  });

  // SSR summary banner renders imported count, skipped count, leading-zero plot chips, and Undo Import button
  const Banner = serverComponent(
    readFileSync(srcPath('pictures/BulkPhotoSummaryBanner.svelte'), 'utf8'),
    'pictures/BulkPhotoSummaryBanner.svelte',
    { './bulkPhotoImport': bulkMod }
  );
  const bannerHtml = render(Banner, {
    props: {
      result: sampleResult,
      project: 'Haida',
      onSelectPlot: () => {},
      onUndo: () => {},
      onDismiss: () => {},
    },
  }).body;
  assert.match(bannerHtml, /data-bulk-photo-summary-banner/);
  assert.match(bannerHtml, /Imported 2 photos into Haida/);
  assert.match(bannerHtml, /\(1 skipped\)/);
  assert.match(bannerHtml, /data-bulk-imported-plot="00337"/);
  assert.match(bannerHtml, /data-bulk-imported-plot="00042"/);
  assert.match(bannerHtml, /data-bulk-photo-undo/);
  assert.match(bannerHtml, /Undo Import/);

  // PictureManager handleBulkImported and undoLastBulkImport increment galleryRefreshNonce and invoke UndoBulkPhotoImport
  const undoCalls = [];
  const toasts = [];
  const mgr = componentFunctions('pictures/PictureManager.svelte', ['handleBulkImported', 'undoLastBulkImport'], {
    IS_WEB_READONLY: false,
    contextId: 'ctx-pic',
    project: 'Haida',
    selected: '00337',
    busy: false,
    metadataBlocked: false,
    creationBlocked: false,
    lifecycleBlocked: false,
    bulkModalOpen: true,
    bulkBusy: false,
    undoBusy: false,
    galleryRefreshNonce: 0,
    lastBulkImport: null,
    defaultBulkPhotoImportPort: {
      undoImport: async (cid, batchId) => {
        undoCalls.push([cid, batchId]);
        return { batchId, undoGroupId: 'undo-99', removedCount: 2 };
      },
    },
    formatError: (e) => String(e),
    notifications: {
      success: (title, msg) => toasts.push(['success', title, msg]),
      error: (title, msg) => toasts.push(['error', title, msg]),
    },
  });

  mgr.actions.handleBulkImported(sampleResult);
  assert.equal(mgr.bulkModalOpen, false);
  assert.equal(mgr.lastBulkImport.batchId, 'batch-99');
  assert.equal(mgr.galleryRefreshNonce, 1, 'gallery must refresh on bulk import');
  assert.equal(toasts[0][0], 'success');
  assert.match(toasts[0][2], /Imported 2 photos into Haida/);

  await mgr.actions.undoLastBulkImport();
  assert.deepEqual(undoCalls, [['ctx-pic', 'batch-99']]);
  assert.equal(mgr.lastBulkImport, null, 'summary banner clears after Undo Import');
  assert.equal(mgr.galleryRefreshNonce, 2, 'gallery must refresh after Undo Import');
  assert.equal(mgr.undoBusy, false);
  assert.equal(toasts[1][0], 'success');
  assert.match(toasts[1][2], /Removed 2 imported photos from Haida/);
});
