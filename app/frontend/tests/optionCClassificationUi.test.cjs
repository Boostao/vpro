const assert = require('node:assert/strict');
const { test } = require('node:test');
const { readFileSync } = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ts = require('typescript');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const {
  loadTypeScript,
  serverComponent,
  srcPath,
  canonicalLocalSpecifier,
  noopNotificationsStub,
} = require('./svelteTestHelpers.cjs');

const plain = (value) => JSON.parse(JSON.stringify(value));
const read = (name) => readFileSync(srcPath(name), 'utf8');
const resource = (name) => JSON.parse(readFileSync(path.join(__dirname, '..', '..', 'resources', name), 'utf8'));

const quality = loadTypeScript('qualityEditor.ts', { './becEditor': loadTypeScript('becEditor.ts') });
const metadata = loadTypeScript('projectMetadataEditor.ts', {
  './qualityEditor': quality,
  '../../resources/project-metadata-standard.json': resource('project-metadata-standard.json'),
  '../../resources/project-metadata-template.json': resource('project-metadata-template.json'),
});
const profile = loadTypeScript('projectPlotProfileReview.ts', { './projectMetadataEditor': metadata });
const ruleEditor = loadTypeScript('projectProfileRuleEditor.ts', {
  './projectMetadataEditor': metadata,
  './projectPlotProfileReview': profile,
});

const cell = (storage, value) => ({
  storage,
  text: null,
  integer: null,
  real: null,
  blobHex: null,
  ...(storage === 'null' ? {} : { [storage === 'blob' ? 'blobHex' : storage]: value }),
});
const profileColumns = Array.from(profile.plotProfileFields, (name) => ({ name, declaredType: 'TEXT' }));
const profileRow = (id) => ({ rowId: id, cells: profileColumns.map(() => cell('null')) });
const sampleProfileReview = () => ({
  project: 'Sample',
  table: 'Sample_Profile',
  rules: { columns: profileColumns, rows: [profileRow('1')] },
  source: {
    source: { name: 'Sample', path: '/data/Sample.db' },
    table: 'Sample_Profile',
    available: true,
    writable: true,
    reason: '',
  },
  descriptions: { columns: [], rows: [] },
});

function makeWritableStore(initial) {
  let value = initial;
  const subs = new Set();
  return {
    subscribe(fn) {
      fn(value);
      subs.add(fn);
      return () => subs.delete(fn);
    },
    set(next) {
      value = next;
      for (const fn of subs) fn(value);
    },
  };
}

// ---------------------------------------------------------------------------
// 1. 6-Table Plot Profiling & Standalone Workspace Readiness
// ---------------------------------------------------------------------------

test('6-table profiling choices expose Env, Veg, Lump, Humus, Mineral, Admin and handle null/empty optional tables safely', () => {
  assert.deepEqual(plain(ruleEditor.profileTableChoices), ['Env', 'Veg', 'Lump', 'Humus', 'Mineral', 'Admin']);

  const validated = ruleEditor.validateProfileChoices({
    envFields: ['PlotNumber', 'Zone', 'MoistureRegime'],
    humusFields: ['Horizon', 'UpperDepth', 'LowerDepth', 'HumusFormpH'],
    mineralFields: ['Horizon', 'Texture', 'PercentCoarseFragsTotal'],
    adminFields: ['Plot', 'SitePlotQuality', 'UpdatedFromCards'],
    species: [cell('text', 'PSEUMEN')],
  });
  assert.deepEqual(plain(validated.humusFields), ['Horizon', 'UpperDepth', 'LowerDepth', 'HumusFormpH']);
  assert.deepEqual(plain(validated.mineralFields), ['Horizon', 'Texture', 'PercentCoarseFragsTotal']);
  assert.deepEqual(plain(validated.adminFields), ['Plot', 'SitePlotQuality', 'UpdatedFromCards']);

  // Null and empty optional tables must succeed cleanly
  const nullable = ruleEditor.validateProfileChoices({
    envFields: ['PlotNumber'],
    humusFields: null,
    mineralFields: [],
    adminFields: undefined,
    species: [],
  });
  assert.deepEqual(plain(nullable.humusFields), []);
  assert.deepEqual(plain(nullable.mineralFields), []);
  assert.deepEqual(plain(nullable.adminFields), []);

  // Duplicate or empty column names in optional tables must still be rejected
  assert.throws(
    () =>
      ruleEditor.validateProfileChoices({
        envFields: ['PlotNumber'],
        humusFields: ['Horizon', 'Horizon'],
        mineralFields: [],
        adminFields: [],
        species: [],
      }),
    /Complete selected-project/
  );
  assert.throws(
    () =>
      ruleEditor.validateProfileChoices({
        envFields: ['PlotNumber'],
        humusFields: [],
        mineralFields: [''],
        adminFields: [],
        species: [],
      }),
    /Complete selected-project/
  );

  // Rule options for Humus (incl. SoilHumus alias), Mineral (incl. SoilMineral alias), and Admin
  let draft = { review: profile.validateProjectPlotProfileReview(sampleProfileReview()), cells: {} };
  assert.deepEqual(plain(ruleEditor.profileRuleOptions(draft, '1', 'Table', validated)), [
    'Env',
    'Veg',
    'Lump',
    'Humus',
    'Mineral',
    'Admin',
  ]);

  for (const [tableInput, expectedFields] of [
    ['Humus', validated.humusFields],
    ['SoilHumus', validated.humusFields],
    ['Mineral', validated.mineralFields],
    ['SoilMineral', validated.mineralFields],
    ['Admin', validated.adminFields],
  ]) {
    const staged = ruleEditor.stageProfileRule(draft, '1', 'Table', tableInput, false);
    assert.deepEqual(plain(ruleEditor.profileRuleOptions(staged, '1', 'Field', validated)), plain(expectedFields));
    assert.deepEqual(plain(ruleEditor.profileRuleOptions(staged, '1', 'Operator', validated)), [
      '=',
      '>',
      '<',
      'Like',
      'Not Like',
    ]);
    assert.deepEqual(plain(ruleEditor.profileRuleOptions(staged, '1', 'Layer', validated)), []);

    // Setting a Veg-only Layer on Humus/Mineral/Admin must report a validation error
    const withLayer = ruleEditor.stageProfileRule(staged, '1', 'Layer', 'SumB', false);
    assert.ok(ruleEditor.profileRuleErrors(withLayer).length > 0, `${tableInput} must reject Layer`);
  }

  // Creation proposals expose the same 6-table options
  let creation = ruleEditor.beginProfileRuleCreation(profile.validateProjectPlotProfileReview(sampleProfileReview()));
  creation = ruleEditor.stageProfileRuleCreation(creation, 'Table', 'Mineral', false);
  assert.deepEqual(
    plain(ruleEditor.profileCreationOptions(creation, 'Field', validated)),
    plain(validated.mineralFields)
  );
});

test('ProjectPlotProfileReview renders cleanly in both embedded FS882 host mode and standalone workspace mode', () => {
  const activeState = makeWritableStore({
    contextId: 'ctx-prof',
    activeProject: 'Sample',
    projectPath: '/data/Sample.db',
    activeSU: 'Sample',
    plotProfile: {
      source: { name: 'Sample', path: '/data/Sample.db' },
      table: 'Sample_Profile',
      available: true,
      writable: true,
      reason: '',
    },
  });

  const Header = serverComponent(read('ProjectPlotProfileHeader.svelte'), 'ProjectPlotProfileHeader.svelte', {});
  const Review = serverComponent(read('ProjectPlotProfileReview.svelte'), 'ProjectPlotProfileReview.svelte', {
    '../shared/readRequests': {
      ReadRequests: class {
        cancelAll() {}
        track(p) {
          return p;
        }
      },
      formatError: (e) => String(e),
      trackIfCancellable: (_r, p) => p,
    },
    '../shared/state': { projectState: activeState },
    '../shell/PlotProfileSelectionSection.svelte': { default: () => '' },
    './ProjectPlotProfileHeader.svelte': { default: Header },
    './ProjectPlotProfilePreviewSection.svelte': { default: () => '' },
    './ProjectPlotProfileRulesSection.svelte': { default: () => '' },
    './projectProfileSpeciesPresence': { validateSpeciesPresencePreview: (x) => x },
    './projectProfileRuleEditor': ruleEditor,
    './projectPlotProfileReview': profile,
    '../../bindings/github.com/boostao/vpro/app': { ClassificationService: {} },
  });

  // 1. Embedded FS882 modal mode: Close button shown, embedded workspace attribute
  const embeddedHtml = render(Review, {
    props: {
      client: {},
      contextId: 'ctx-prof',
      allowRun: true,
      allowEditing: true,
      onclosed() {},
      onbusy() {},
      onblocked() {},
    },
  }).body;
  assert.match(embeddedHtml, /data-profile-workspace="embedded"/);
  assert.match(embeddedHtml, /Close profile review/);
  assert.match(embeddedHtml, /Run stored profile preview/);

  // 2. Standalone top-level workspace mode (no client, no onclosed/onbusy/onblocked required!)
  const standaloneHtml = render(Review, {
    props: {
      standalone: true,
      contextId: 'ctx-prof',
      activeSU: 'Sample',
      allowRun: true,
      allowEditing: true,
      allowCreation: true,
      allowDeletion: true,
    },
  }).body;
  assert.match(standaloneHtml, /data-profile-workspace="standalone"/);
  assert.match(standaloneHtml, /PLOT PROFILING/);
  assert.doesNotMatch(standaloneHtml, /Close profile review/);
  assert.match(standaloneHtml, /Run stored profile preview/);

  // 3. ProfileRuleInputs renders all 6 tables in the datalist
  const RuleInputs = serverComponent(read('ProfileRuleInputs.svelte'), 'ProfileRuleInputs.svelte', {});
  const draft = { review: profile.validateProjectPlotProfileReview(sampleProfileReview()), cells: {} };
  const inputHtml = render(RuleInputs, {
    props: {
      prefix: 'six-table',
      identityLabel: 'rule 1',
      fields: [
        {
          name: 'Table',
          cell: ruleEditor.profileRuleValue(draft, '1', 'Table'),
          options: ruleEditor.profileRuleOptions(draft, '1', 'Table', null),
        },
      ],
      onstage() {},
    },
  }).body;
  for (const tbl of ['Env', 'Veg', 'Lump', 'Humus', 'Mineral', 'Admin']) {
    assert.ok(inputHtml.includes(`value="${tbl}"`), `expected Table datalist to contain ${tbl}`);
  }
});

// ---------------------------------------------------------------------------
// 2. Attribute-Query Lumping (By Species Attribute) & Read-Only / Lock Guards
// ---------------------------------------------------------------------------

test('validateAttributeLumpDraft enforces 8-char LumpCode limit and operator rules, and port routes attribute RPCs', async () => {
  const rpcCalls = [];
  const makeProxy = (svc) =>
    new Proxy(
      {},
      {
        get: (_, method) => (...args) => {
          rpcCalls.push([`${svc}.${String(method)}`, ...args]);
          return Promise.resolve(null);
        },
      }
    );
  const lumpMod = loadTypeScript('lumpEditor.ts', {
    '../../bindings/github.com/boostao/vpro/app': {
      ClassificationService: makeProxy('ClassificationService'),
      ContextService: makeProxy('ContextService'),
      ImportExportService: makeProxy('ImportExportService'),
      PlotEntryService: makeProxy('PlotEntryService'),
    },
  });

  // Valid 8-char target code
  const okEq = plain(
    lumpMod.validateAttributeLumpDraft({
      field: 'Wetland_Ind',
      operator: '=',
      value: '1',
      targetLumpCode: ' wetobl1 ',
    })
  );
  assert.deepEqual(okEq, { valid: true, normalizedLumpCode: 'WETOBL1', normalizedValues: [], error: '' });

  const exactEight = lumpMod.validateAttributeLumpDraft({
    field: 'Wetland_Ind',
    operator: 'NOT_NULL',
    value: '',
    targetLumpCode: 'WETLAND8',
  });
  assert.equal(exactEight.valid, true);

  // Reject > 8 chars, empty code, missing value, empty IN list
  assert.equal(
    lumpMod.validateAttributeLumpDraft({
      field: 'Wetland_Ind',
      operator: '=',
      value: '1',
      targetLumpCode: 'TOOLONG99',
    }).valid,
    false
  );
  assert.equal(
    lumpMod.validateAttributeLumpDraft({
      field: 'Wetland_Ind',
      operator: '=',
      value: '1',
      targetLumpCode: '   ',
    }).valid,
    false
  );
  assert.equal(
    lumpMod.validateAttributeLumpDraft({
      field: 'Wetland_Ind',
      operator: '=',
      value: '',
      targetLumpCode: 'WETOBL',
    }).valid,
    false
  );
  assert.equal(
    lumpMod.validateAttributeLumpDraft({
      field: 'Est_ASMR',
      operator: 'IN',
      value: '5, 6, 5',
      values: ['4'],
      targetLumpCode: 'MOIST',
    }).valid,
    true
  );
  assert.deepEqual(
    plain(lumpMod.parseAttributeInValues('5, 6, 5', ['4'])),
    ['4', '5', '6']
  );

  // Verify defaultLumpEditorPort routes all 4 ClassificationService RPCs + GetEditLockStatus
  await lumpMod.defaultLumpEditorPort.listSpeciesAttributeFields('ctx-a');
  await lumpMod.defaultLumpEditorPort.listSpeciesAttributeValues('ctx-a', 'Wetland_Ind');
  await lumpMod.defaultLumpEditorPort.previewAttributeLump('ctx-a', {
    field: 'Wetland_Ind',
    operator: '=',
    value: '1',
    targetLumpCode: 'WETOBL',
  });
  await lumpMod.defaultLumpEditorPort.applyAttributeLump('ctx-a', 'Sample_Lump', {
    field: 'Wetland_Ind',
    operator: '=',
    value: '1',
    targetLumpCode: 'WETOBL',
  });
  await lumpMod.defaultLumpEditorPort.getEditLockStatus('ctx-a');

  assert.deepEqual(
    rpcCalls.map((c) => c[0]),
    [
      'ClassificationService.ListSpeciesAttributeFields',
      'ClassificationService.ListSpeciesAttributeValues',
      'ClassificationService.PreviewAttributeLump',
      'ClassificationService.ApplyAttributeLump',
      'ContextService.GetEditLockStatus',
    ]
  );
});

test('LumpEditorAttributesTab renders cleanly in Desktop, Edit-Locked, and Web Read-Only modes with zero emojis', () => {
  const attrSrc = read('classification/LumpEditorAttributesTab.svelte');
  assert.equal(/\p{Extended_Pictographic}/u.test(attrSrc), false, 'must contain zero emojis');

  const lumpMod = loadTypeScript('lumpEditor.ts', {
    '../../bindings/github.com/boostao/vpro/app': {
      ClassificationService: {},
      ContextService: {},
      ImportExportService: {},
      PlotEntryService: {},
    },
  });

  const baseProps = {
    contextId: 'ctx-1',
    busy: false,
    operationHeld: false,
    port: lumpMod.defaultLumpEditorPort,
    projectTables: [
      {
        name: 'Sample',
        tableName: 'Sample_Lump',
        databasePath: '/data/Sample.db',
        isActiveProject: true,
        metadataVersion: 'VP08',
        rowCount: 12,
        activeCount: 10,
        distinctLumpCodes: 4,
      },
    ],
    selectedTable: 'Sample_Lump',
    bumpGeneration: () => 1,
    isCurrent: () => true,
    onSetBusy() {},
    onError() {},
    onNotice() {},
    onTableActivated() {},
    onChanged() {},
    onRefreshTables: async () => {},
  };

  // Desktop unlocked
  const DesktopTab = serverComponent(attrSrc, 'classification/LumpEditorAttributesTab.svelte', {
    './lumpEditor': lumpMod,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    '../shell/notificationService.svelte': noopNotificationsStub,
  });
  const desktopHtml = render(DesktopTab, { props: { ...baseProps, editLocked: false } }).body;
  assert.match(desktopHtml, /data-lump-attributes-tab/);
  assert.match(desktopHtml, /Preview Matched Species/);
  assert.match(desktopHtml, /Apply to Lump Table/);
  assert.match(desktopHtml, /Sample_Lump \(12 rows\)/);
  assert.doesNotMatch(desktopHtml, /data-attr-lump-locked/);

  // Desktop edit-locked: lock banner shown and Apply button disabled
  const lockedHtml = render(DesktopTab, {
    props: { ...baseProps, editLocked: true, editLockReason: 'Sign in required to edit project.' },
  }).body;
  assert.match(lockedHtml, /data-attr-lump-locked/);
  assert.match(lockedHtml, /Sign in required to edit project\./);
  assert.match(lockedHtml, /data-apply-attribute-lump[^>]*disabled/);

  // Web Explorer read-only: Preview stays available, Apply to Lump Table is omitted
  const WebTab = serverComponent(attrSrc, 'classification/LumpEditorAttributesTab.svelte', {
    './lumpEditor': lumpMod,
    '../web/runtimeMode': { IS_WEB_READONLY: true },
    '../shell/notificationService.svelte': noopNotificationsStub,
  });
  const webHtml = render(WebTab, { props: { ...baseProps, editLocked: true } }).body;
  assert.match(webHtml, /Preview Matched Species/);
  assert.doesNotMatch(webHtml, /Apply to Lump Table/);
  assert.doesNotMatch(webHtml, /Overwrite existing mappings/);

  // LumpEditorHeader exposes the "By Species Attribute" tab
  const Header = serverComponent(read('classification/LumpEditorHeader.svelte'), 'classification/LumpEditorHeader.svelte');
  const headerHtml = render(Header, {
    props: {
      activeTab: 'attributes',
      busy: false,
      operationHeld: false,
      contextId: 'ctx-1',
      notice: '',
      onRefreshTables() {},
    },
  }).body;
  assert.match(headerHtml, /By Species Attribute/);
  assert.match(headerHtml, /aria-selected="true"[^>]*>[\s\S]*?By Species Attribute/);
});

test('LumpEditorAttributesTab reactive client workflow previews, applies, and enforces read-only/edit-lock guard', async () => {
  const client = await import('svelte/internal/client');
  const lumpMod = loadTypeScript('lumpEditor.ts', {
    '../../bindings/github.com/boostao/vpro/app': {
      ClassificationService: {},
      ContextService: {},
      ImportExportService: {},
      PlotEntryService: {},
    },
  });

  let script = read('classification/LumpEditorAttributesTab.svelte').match(/<script lang="ts">([\s\S]*?)<\/script>/)[1];
  script = script.replace('onRefreshTables,', 'onRefreshTables, inspect,');
  script = script.replace(
    'onRefreshTables: () => Promise<void>;',
    'onRefreshTables: () => Promise<void>; inspect?: (v: any) => void;'
  );
  script += `\n$effect(() => inspect?.({
    setTargetCode(code) { targetLumpCode = code; },
    setOperator(op) { operator = op; },
    setValue(v) { selectedValue = v; },
    runPreview,
    runApply,
    getState: () => ({ fields, values, selectedField, selectedValue, preview, lastApplied, localError, canApply }),
  }));`;

  const compiled = compile(`<script lang="ts">${script}</script>`, { generate: 'client' });
  assert.equal(compiled.warnings.length, 0);

  function mountTab({ isWebReadOnly, editLocked }) {
    const modObj = { exports: {} };
    vm.runInNewContext(
      ts.transpileModule(compiled.js.code, {
        compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
      }).outputText,
      {
        module: modObj,
        exports: modObj.exports,
        structuredClone,
        queueMicrotask,
        require(name) {
          if (name === 'svelte') return { onMount: (fn) => fn(), onDestroy: () => {} };
          if (name === 'svelte/internal/client') return client;
          if (name === 'svelte/internal/init-operations') return {};
          if (name.startsWith('svelte/')) return require(name);
          const canon = canonicalLocalSpecifier(name);
          if (canon === './readRequests') return { formatError: (e) => String(e) };
          if (canon === './lumpEditor') return lumpMod;
          if (canon === './runtimeMode') return { IS_WEB_READONLY: isWebReadOnly };
          if (canon === './notificationService.svelte') return noopNotificationsStub;
          throw new Error(`Unexpected module ${name}`);
        },
      }
    );

    const calls = { preview: [], apply: [], refreshed: 0, notices: [] };
    let api;
    const dispose = client.effect_root(() => {
      modObj.exports.default(null, {
        contextId: 'ctx-attr',
        busy: false,
        operationHeld: false,
        editLocked,
        editLockReason: editLocked ? 'Sign in required' : '',
        projectTables: [
          {
            name: 'Sample',
            tableName: 'Sample_Lump',
            databasePath: '/data/Sample.db',
            isActiveProject: true,
            metadataVersion: 'VP08',
            rowCount: 4,
            activeCount: 4,
            distinctLumpCodes: 2,
          },
        ],
        selectedTable: 'Sample_Lump',
        bumpGeneration: () => 1,
        isCurrent: () => true,
        onSetBusy() {},
        onError() {},
        onNotice(m) {
          if (m) calls.notices.push(m);
        },
        onTableActivated() {},
        onChanged() {},
        onRefreshTables: async () => {
          calls.refreshed++;
        },
        port: {
          listSpeciesAttributeFields: async () => [
            {
              field: 'Wetland_Ind',
              originalName: 'Wetland_Ind',
              shortName: 'Wetland',
              label: 'Wetland Indicator',
              sourceTable: 'USysSppAttributes',
              distinctValues: 5,
              populatedCount: 410,
            },
          ],
          listSpeciesAttributeValues: async () => [
            { value: '1', speciesCount: 120 },
            { value: '2', speciesCount: 95 },
          ],
          previewAttributeLump: async (_cid, req) => {
            calls.preview.push(req);
            return {
              field: req.field,
              operator: req.operator,
              targetLumpCode: req.targetLumpCode,
              matchedCount: 2,
              matches: [
                {
                  sppCode: 'CARESIT',
                  targetLumpCode: req.targetLumpCode,
                  attributeValue: '1',
                  scientificName: 'Carex sitchensis',
                  englishName: 'Sitka sedge',
                  sourceCatalog: 'VLists',
                },
                {
                  sppCode: 'LYSIAFE',
                  targetLumpCode: req.targetLumpCode,
                  attributeValue: '1',
                  scientificName: 'Lysichiton americanus',
                  englishName: 'Skunk cabbage',
                  sourceCatalog: 'VLists',
                },
              ],
            };
          },
          applyAttributeLump: async (_cid, table, req) => {
            calls.apply.push({ table, req });
            return {
              tableName: table,
              targetLumpCode: req.targetLumpCode,
              matchedCount: 2,
              insertedCount: 2,
              updatedCount: 0,
              skippedCount: 0,
              auditRowId: 44,
            };
          },
        },
        inspect(v) {
          api = v;
        },
      });
    });
    return { api: () => api, calls, dispose };
  }

  // Unlocked desktop: load -> preview -> apply -> refresh
  const unlocked = mountTab({ isWebReadOnly: false, editLocked: false });
  try {
    client.flush();
    await new Promise((r) => setTimeout(r, 10));
    client.flush();
    assert.equal(unlocked.api().getState().selectedField, 'Wetland_Ind');
    assert.equal(unlocked.api().getState().selectedValue, '1');

    unlocked.api().setTargetCode('wetobl');
    client.flush();
    await unlocked.api().runPreview();
    client.flush();
    assert.equal(unlocked.calls.preview.length, 1);
    assert.equal(unlocked.calls.preview[0].targetLumpCode, 'WETOBL');
    assert.equal(unlocked.api().getState().preview.matchedCount, 2);

    assert.equal(unlocked.api().getState().canApply, true);
    await unlocked.api().runApply();
    client.flush();
    assert.equal(unlocked.calls.apply.length, 1);
    assert.equal(unlocked.calls.apply[0].table, 'Sample_Lump');
    assert.equal(unlocked.calls.refreshed, 1);
    assert.match(unlocked.calls.notices[0], /Applied WETOBL to Sample_Lump: 2 added/);
  } finally {
    unlocked.dispose();
  }

  // Edit-locked desktop: preview succeeds, apply is strictly blocked
  const locked = mountTab({ isWebReadOnly: false, editLocked: true });
  try {
    client.flush();
    await new Promise((r) => setTimeout(r, 10));
    client.flush();
    locked.api().setTargetCode('WETOBL');
    client.flush();
    await locked.api().runPreview();
    client.flush();
    assert.equal(locked.calls.preview.length, 1);
    assert.equal(locked.api().getState().canApply, false);
    await locked.api().runApply();
    assert.equal(locked.calls.apply.length, 0);
  } finally {
    locked.dispose();
  }

  // Web RO: preview succeeds, apply is strictly blocked
  const webRo = mountTab({ isWebReadOnly: true, editLocked: false });
  try {
    client.flush();
    await new Promise((r) => setTimeout(r, 10));
    client.flush();
    webRo.api().setTargetCode('WETOBL');
    client.flush();
    await webRo.api().runPreview();
    client.flush();
    assert.equal(webRo.calls.preview.length, 1);
    assert.equal(webRo.api().getState().canApply, false);
    await webRo.api().runApply();
    assert.equal(webRo.calls.apply.length, 0);
  } finally {
    webRo.dispose();
  }
});

// ---------------------------------------------------------------------------
// 3. Hierarchy Bulk & Merge Operations (including Negative AutoNumber IDs)
// ---------------------------------------------------------------------------

test('Hierarchy helpers accept negative Access Random AutoNumber IDs and validate Save Under Break & Merge drafts', async () => {
  const rpcCalls = [];
  const makeProxy = (svc) =>
    new Proxy(
      {},
      {
        get: (_, method) => (...args) => {
          rpcCalls.push([`${svc}.${String(method)}`, ...args]);
          return Promise.resolve(null);
        },
      }
    );
  const cls = loadTypeScript('classificationExplorer.ts', {
    '../../bindings/github.com/boostao/vpro/app': {
      ClassificationService: makeProxy('ClassificationService'),
      ContextService: makeProxy('ContextService'),
    },
  });

  // Negative Access Random AutoNumber node IDs are valid; 0/null/undefined/float are NOT
  assert.equal(cls.isValidHierarchyNodeId(-768677056), true);
  assert.equal(cls.isValidHierarchyNodeId(-1316663489), true);
  assert.equal(cls.isValidHierarchyNodeId(-1), true);
  assert.equal(cls.isValidHierarchyNodeId(42), true);
  assert.equal(cls.isValidHierarchyNodeId(0), false);
  assert.equal(cls.isValidHierarchyNodeId(null), false);
  assert.equal(cls.isValidHierarchyNodeId(undefined), false);
  assert.equal(cls.isValidHierarchyNodeId(NaN), false);
  assert.equal(cls.isValidHierarchyNodeId(1.5), false);

  // SaveHierarchyUnderNode validation with negative node IDs
  assert.equal(
    cls.validateSaveHierarchyUnderNodeDraft({
      rootNodeId: -768677056,
      newName: 'CoastSubtree',
      destination: 'project',
      filePath: '',
    }),
    ''
  );
  assert.equal(
    cls.validateSaveHierarchyUnderNodeDraft({
      rootNodeId: -1316663489,
      newName: 'CoastSubtree',
      destination: 'new_file',
      filePath: '/exports/CoastSubtree.db',
    }),
    ''
  );
  assert.match(
    cls.validateSaveHierarchyUnderNodeDraft({
      rootNodeId: 0,
      newName: 'CoastSubtree',
      destination: 'project',
      filePath: '',
    }),
    /Select a hierarchy node/
  );
  assert.match(
    cls.validateSaveHierarchyUnderNodeDraft({
      rootNodeId: -768677056,
      newName: 'CoastSubtree',
      destination: 'new_file',
      filePath: '  ',
    }),
    /\.db file path/
  );

  // MergeHierarchyTables validation
  assert.equal(
    cls.validateMergeHierarchyDraft({
      targetHierarchy: 'Sample',
      sourceHierarchy: 'Regional',
      sourceDbPath: '',
      mode: 'skip_existing',
    }),
    ''
  );
  assert.equal(
    cls.validateMergeHierarchyDraft({
      targetHierarchy: 'Sample',
      sourceHierarchy: 'Sample_Hierarchy',
      sourceDbPath: '/external/Other.db',
      mode: 'overwrite_existing',
    }),
    ''
  );
  assert.match(
    cls.validateMergeHierarchyDraft({
      targetHierarchy: 'Sample',
      sourceHierarchy: 'Sample_Hierarchy',
      sourceDbPath: '',
      mode: 'skip_existing',
    }),
    /cannot be the same table/
  );

  // Summaries
  assert.match(
    cls.formatHierarchyBulkBreakSummary({
      contextId: 'ctx',
      hierarchy: 'Sample',
      tableName: 'Sample_Hierarchy',
      parentNodeId: -768677056,
      setBreak: true,
      recursive: true,
      affectedRows: 6,
      unchangedRows: 2,
      updatedIds: [-1316663489],
    }),
    /Set '~' breaks on 6 descendant node\(s\) \(2 unchanged\)/
  );
  assert.match(
    cls.formatHierarchyMergeSummary({
      contextId: 'ctx',
      targetHierarchy: 'Sample',
      targetTable: 'Sample_Hierarchy',
      sourceTable: 'Coast_Hierarchy',
      mode: 'skip_existing',
      addedCount: 4,
      overwrittenCount: 0,
      skippedCount: 1,
      conflicts: [
        {
          sourceId: -1316663489,
          sourceName: 'Tsugion',
          targetId: -768677056,
          targetName: '~Tsugion',
          resolution: 'skipped',
          reason: 'existing target node',
        },
      ],
    }),
    /Merged Coast_Hierarchy into Sample_Hierarchy: 4 added, 0 overwritten, 1 skipped, 1 conflict\(s\)/
  );

  // Default port wiring
  await cls.defaultClassificationBackendPort.setHierarchyBreaksOnChildren('ctx-h', {
    parentNodeId: -768677056,
    setBreak: true,
    recursive: false,
  });
  await cls.defaultClassificationBackendPort.saveHierarchyUnderNode('ctx-h', {
    rootNodeId: -1316663489,
    newName: 'Subtree',
    destination: 'project',
  });
  await cls.defaultClassificationBackendPort.mergeHierarchyTables('ctx-h', {
    sourceHierarchy: 'Regional',
    mode: 'skip_existing',
  });
  await cls.defaultClassificationBackendPort.chooseAttachableHierarchyFile('ctx-h');
  await cls.defaultClassificationBackendPort.getEditLockStatus('ctx-h');

  assert.deepEqual(
    rpcCalls.map((c) => c[0]),
    [
      'ClassificationService.SetHierarchyBreaksOnChildren',
      'ClassificationService.SaveHierarchyUnderNode',
      'ClassificationService.MergeHierarchyTables',
      'ContextService.ChooseAttachableFile',
      'ContextService.GetEditLockStatus',
    ]
  );
});

test('Hierarchy UI panels and dialogs support negative node IDs, Save Under Break, Merge Hierarchy, and edit-lock guards', () => {
  const cls = loadTypeScript('classificationExplorer.ts', {
    '@wailsio/runtime': { Call: { ByName: () => Promise.resolve(null) } },
  });

  const negRootNode = {
    id: -768677056,
    name: '~Tsugion',
    cleanName: 'Tsugion',
    parent: null,
    level: 6,
    rankName: 'Alliance',
    isBreakpoint: true,
    depth: 1,
    children: [
      {
        id: -1316663489,
        name: 'CWHvm1/01',
        cleanName: 'CWHvm1/01',
        parent: -768677056,
        level: 11,
        rankName: 'SiteSeries',
        isBreakpoint: false,
        depth: 2,
        children: [],
      },
    ],
  };
  const hierarchyView = {
    contextId: 'ctx-neg',
    project: 'Sample',
    hierarchy: 'Sample',
    hierarchyPath: '/data/Sample.db',
    tableName: 'Sample_Hierarchy',
    roots: [negRootNode],
    flatNodes: [negRootNode, negRootNode.children[0]],
    flatRankRows: [],
    diagnostics: {
      totalNodes: 2,
      rootNodes: 1,
      breakpointNodes: 1,
      blankNameNodes: 0,
      orphanNodes: [],
      cycleNodeIds: [],
    },
  };

  // 1. ClassificationHierarchyNodePanel with negative selected node ID
  const NodePanel = serverComponent(
    read('classification/ClassificationHierarchyNodePanel.svelte'),
    'classification/ClassificationHierarchyNodePanel.svelte',
    {
      './classificationExplorer': cls,
      '../web/runtimeMode': { IS_WEB_READONLY: false },
    }
  );
  const panelHtml = render(NodePanel, {
    props: {
      effectiveContextId: 'ctx-neg',
      port: cls.defaultClassificationBackendPort,
      hierarchyView,
      selectedHierarchyNodeId: -768677056,
      selectedHierarchyNode: negRootNode,
      expandedHierarchyIds: [-768677056],
      renameDraft: '~Tsugion',
      reparentTargetId: '',
      mutating: false,
      editLocked: false,
      onMutatingChange() {},
      onError() {},
      onStatus() {},
      onClearSelection() {},
      onReloadHierarchy: async () => {},
      onOpenSaveUnderBreak() {},
    },
  }).body;
  assert.match(panelHtml, /Selected Node #-768677056/);
  assert.match(panelHtml, /Set Breaks on All Children/);
  assert.match(panelHtml, /Clear Breaks on All Children/);
  assert.match(panelHtml, /Save Hierarchy Under Break\.\.\./);
  assert.doesNotMatch(panelHtml, /data-set-children-breaks[^>]*disabled/);
  assert.doesNotMatch(panelHtml, /data-save-hierarchy-under-break[^>]*disabled/);

  // Edit-locked disables bulk break and save-under-break buttons
  const lockedPanelHtml = render(NodePanel, {
    props: {
      effectiveContextId: 'ctx-neg',
      port: cls.defaultClassificationBackendPort,
      hierarchyView,
      selectedHierarchyNodeId: -768677056,
      selectedHierarchyNode: negRootNode,
      expandedHierarchyIds: [-768677056],
      renameDraft: '~Tsugion',
      reparentTargetId: '',
      mutating: false,
      editLocked: true,
      editLockReason: 'Sign in required to edit hierarchy.',
      onMutatingChange() {},
      onError() {},
      onStatus() {},
      onClearSelection() {},
      onReloadHierarchy: async () => {},
      onOpenSaveUnderBreak() {},
    },
  }).body;
  assert.match(lockedPanelHtml, /data-hierarchy-edit-lock/);
  assert.match(lockedPanelHtml, /data-set-children-breaks[^>]*disabled/);
  assert.match(lockedPanelHtml, /data-save-hierarchy-under-break[^>]*disabled/);

  // 2. ClassificationLeftTreePane toolbar enables Save Under Break for negative ID, disables for null/0
  const LeftTree = serverComponent(
    read('classification/ClassificationLeftTreePane.svelte'),
    'classification/ClassificationLeftTreePane.svelte',
    {
      './classificationExplorer': cls,
      '../web/runtimeMode': { IS_WEB_READONLY: false },
    }
  );
  const treeBaseProps = {
    mode: 'hierarchy_tree',
    treeRowHeight: 34,
    suFilterText: '',
    suTree: null,
    flatSUItems: [],
    suVirtualSlice: { startIndex: 0, endIndex: 0, topSpacerPx: 0, bottomSpacerPx: 0 },
    visibleSUItems: [],
    selectedPlots: [],
    lastHistoryId: 0,
    hierarchyView,
    flatHierarchyItems: cls.flattenVisibleHierarchyTree(hierarchyView.roots, new Set([-768677056])),
    hierVirtualSlice: { startIndex: 0, endIndex: 2, topSpacerPx: 0, bottomSpacerPx: 0 },
    visibleHierarchyItems: cls.flattenVisibleHierarchyTree(hierarchyView.roots, new Set([-768677056])),
    expandedHierarchyIds: [-768677056],
    treeScrollTop: 0,
    treeViewportHeight: 400,
    mutating: false,
    editLocked: false,
    onLoadSUTree() {},
    onOpenDialog() {},
    onUndoLast() {},
    onToggleSUExpand() {},
    onPlotClick() {},
    onPlotDragStart() {},
    onBucketDrop() {},
    onAssignPlots() {},
    onToggleHierarchyExpand() {},
    onSelectHierarchyNode() {},
    onToggleBreak() {},
  };
  const negTreeHtml = render(LeftTree, {
    props: { ...treeBaseProps, selectedHierarchyNodeId: -1316663489 },
  }).body;
  assert.match(negTreeHtml, /data-open-save-under-break/);
  assert.doesNotMatch(negTreeHtml, /data-open-save-under-break[^>]*disabled/);
  assert.match(negTreeHtml, /data-open-merge-hierarchy/);

  const zeroTreeHtml = render(LeftTree, {
    props: { ...treeBaseProps, selectedHierarchyNodeId: 0 },
  }).body;
  assert.match(zeroTreeHtml, /data-open-save-under-break[^>]*disabled/);

  // 3. ClassificationDialogs renders Save Hierarchy Under Break & Merge Hierarchy dialogs cleanly
  const Dialogs = serverComponent(
    read('classification/ClassificationDialogs.svelte'),
    'classification/ClassificationDialogs.svelte',
    {
      './classificationExplorer': cls,
    }
  );
  const dialogBase = {
    effectiveContextId: 'ctx-neg',
    activeHierarchy: 'Sample',
    selectedHierarchyNode: negRootNode,
    availableHierarchies: [
      { name: 'Sample', file: 'Sample.db', version: 'VP08', compatible: true, path: '/data/Sample.db' },
      { name: 'Coastal2026', file: 'Coastal.db', version: 'VP08', compatible: true, path: '/data/Coastal.db' },
    ],
    editLocked: false,
    port: cls.defaultClassificationBackendPort,
    mutating: false,
    newSUName: '',
    newSUDestination: 'project',
    newSUFilePath: '',
    populateAllPlots: true,
    seedFromUserSU: false,
    onClose() {},
    onSubmitCreateSU() {},
    onMutatingChange() {},
    onError() {},
    onStatus() {},
    onActivated() {},
    onReloadSU: async () => {},
    onReloadHierarchy: async () => {},
  };

  const saveUnderHtml = render(Dialogs, {
    props: { ...dialogBase, activeDialog: 'save_hierarchy_under_node' },
  }).body;
  assert.match(saveUnderHtml, /data-save-hierarchy-under-dialog/);
  assert.match(saveUnderHtml, /-768677056/);
  assert.match(saveUnderHtml, /~Tsugion/);
  assert.match(saveUnderHtml, /Save Subtree/);

  const mergeHtml = render(Dialogs, {
    props: { ...dialogBase, activeDialog: 'merge_hierarchy' },
  }).body;
  assert.match(mergeHtml, /data-merge-hierarchy-dialog/);
  assert.match(mergeHtml, /Coastal2026 \(Coastal\.db\)/);
  assert.match(mergeHtml, /Skip conflicting nodes/);
  assert.match(mergeHtml, /Overwrite conflicting nodes/);
  assert.match(mergeHtml, /Merge into Active Hierarchy/);
});

test('Reactive hierarchy bulk break, save under break (negative IDs), and merge conflict flow refresh hierarchy & history state', async () => {
  const client = await import('svelte/internal/client');
  const cls = loadTypeScript('classificationExplorer.ts', {
    '@wailsio/runtime': { Call: { ByName: () => Promise.resolve(null) } },
  });

  // Mount ClassificationDialogs script to drive submitSaveHierarchyUnderNode & submitMergeHierarchy
  let dlgScript = read('classification/ClassificationDialogs.svelte').match(/<script lang="ts">([\s\S]*?)<\/script>/)[1];
  dlgScript = dlgScript.replace(
    'onHierarchyMutated?: (historyId?: number) => void;',
    'onHierarchyMutated?: (historyId?: number) => void; inspect?: (v: any) => void;'
  );
  dlgScript = dlgScript.replace('onHierarchyMutated,', 'onHierarchyMutated, inspect,');
  dlgScript += `\n$effect(() => inspect?.({
    setSaveUnder(name, dest, filePath, activate) {
      saveUnderName = name;
      saveUnderDestination = dest;
      saveUnderFilePath = filePath;
      saveUnderActivate = activate;
    },
    setMerge(sourceName, dbPath, mode) {
      mergeSourceChoice = '__custom__';
      mergeSourceCustom = sourceName;
      mergeSourceDbPath = dbPath;
      mergeMode = mode;
    },
    submitSaveHierarchyUnderNode,
    submitMergeHierarchy,
    getMergeResult: () => mergeResult,
  }));`;

  const compiledDlg = compile(`<script lang="ts">${dlgScript}</script>`, { generate: 'client' });
  assert.equal(compiledDlg.warnings.length, 0);

  const dlgMod = { exports: {} };
  vm.runInNewContext(
    ts.transpileModule(compiledDlg.js.code, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText,
    {
      module: dlgMod,
      exports: dlgMod.exports,
      structuredClone,
      queueMicrotask,
      require(name) {
        if (name === 'svelte') return { onMount: (fn) => fn(), onDestroy: () => {} };
        if (name === 'svelte/internal/client') return client;
        if (name === 'svelte/internal/init-operations') return {};
        if (name.startsWith('svelte/')) return require(name);
        const canon = canonicalLocalSpecifier(name);
        if (canon === './readRequests') return { formatError: (e) => String(e) };
        if (canon === './state') return { projectState: makeWritableStore(null) };
        if (canon === './classificationExplorer') return cls;
        throw new Error(`Unexpected module ${name}`);
      },
    }
  );

  const recorded = { saveUnder: [], merge: [], mutatedHistoryIds: [], reloaded: 0, activated: [], statuses: [], errors: [] };
  let dlgApi;
  const disposeDlg = client.effect_root(() => {
    dlgMod.exports.default(null, {
      activeDialog: 'save_hierarchy_under_node',
      effectiveContextId: 'ctx-neg',
      activeHierarchy: 'Sample',
      selectedHierarchyNode: {
        id: -1316663489,
        name: '~Tsugion',
        cleanName: 'Tsugion',
        parent: null,
        level: 6,
        rankName: 'Alliance',
        isBreakpoint: true,
        depth: 1,
        children: [],
      },
      availableHierarchies: [],
      editLocked: false,
      mutating: false,
      newSUName: '',
      newSUDestination: 'project',
      newSUFilePath: '',
      populateAllPlots: true,
      seedFromUserSU: false,
      onClose() {},
      onSubmitCreateSU() {},
      onMutatingChange() {},
      onError(m) {
        if (m) recorded.errors.push(m);
      },
      onStatus(m) {
        if (m) recorded.statuses.push(m);
      },
      onActivated(cid, st) {
        recorded.activated.push({ cid, st });
      },
      onReloadSU: async () => {},
      onReloadHierarchy: async () => {
        recorded.reloaded++;
      },
      onHierarchyMutated(hid) {
        recorded.mutatedHistoryIds.push(hid);
      },
      port: {
        saveHierarchyUnderNode: async (_cid, req) => {
          recorded.saveUnder.push(req);
          return {
            contextId: 'ctx-neg-2',
            name: req.newName,
            tableName: `${req.newName}_Hierarchy`,
            filePath: req.filePath || '/data/Sample.db',
            sourceTable: 'Sample_Hierarchy',
            rootNodeId: req.rootNodeId,
            newRootId: 1,
            nodeCount: 7,
            activated: Boolean(req.activate),
            newState: { contextId: 'ctx-neg-2' },
            historyId: 101,
          };
        },
        mergeHierarchyTables: async (_cid, req) => {
          recorded.merge.push(req);
          return {
            contextId: 'ctx-neg',
            targetHierarchy: 'Sample',
            targetTable: 'Sample_Hierarchy',
            sourceTable: `${req.sourceHierarchy}_Hierarchy`,
            mode: req.mode,
            addedCount: 3,
            overwrittenCount: 1,
            skippedCount: 0,
            conflicts: [
              {
                sourceId: -987654321,
                sourceName: 'CWHvm1/01',
                targetId: -1316663489,
                targetName: 'CWHvm1/01',
                resolution: 'overwritten',
                reason: 'matched existing target node',
              },
            ],
            historyId: 102,
          };
        },
      },
      inspect(v) {
        dlgApi = v;
      },
    });
  });

  try {
    client.flush();
    // 1. Save Hierarchy Under Break with negative Access Random AutoNumber rootNodeId (-1316663489) to external .db file
    dlgApi.setSaveUnder('CoastBranch', 'new_file', '/exports/CoastBranch.db', true);
    client.flush();
    await dlgApi.submitSaveHierarchyUnderNode();
    client.flush();

    assert.equal(recorded.saveUnder.length, 1);
    assert.equal(recorded.saveUnder[0].rootNodeId, -1316663489);
    assert.equal(recorded.saveUnder[0].destination, 'new_file');
    assert.equal(recorded.saveUnder[0].filePath, '/exports/CoastBranch.db');
    assert.equal(recorded.activated.length, 1);
    assert.equal(recorded.activated[0].cid, 'ctx-neg-2');
    assert.equal(recorded.reloaded, 1);
    assert.equal(recorded.mutatedHistoryIds[0], 101);
    assert.match(recorded.statuses[0], /Saved 7 node\(s\) under "~Tsugion" as CoastBranch_Hierarchy/);

    // 2. Merge Hierarchy with overwrite_existing conflict summary
    dlgApi.setMerge('Coastal2026', '/data/Coastal.db', 'overwrite_existing');
    client.flush();
    await dlgApi.submitMergeHierarchy();
    client.flush();

    assert.equal(recorded.merge.length, 1);
    assert.equal(recorded.merge[0].sourceHierarchy, 'Coastal2026');
    assert.equal(recorded.merge[0].sourceDbPath, '/data/Coastal.db');
    assert.equal(recorded.merge[0].mode, 'overwrite_existing');
    assert.equal(dlgApi.getMergeResult().conflicts.length, 1);
    assert.equal(dlgApi.getMergeResult().conflicts[0].sourceId, -987654321);
    assert.equal(recorded.reloaded, 2);
    assert.equal(recorded.mutatedHistoryIds[1], 102);
    assert.match(recorded.statuses[1], /3 added, 1 overwritten, 0 skipped, 1 conflict\(s\)/);
  } finally {
    disposeDlg();
  }

  // 3. Mount ClassificationHierarchyNodePanel script to verify SetHierarchyBreaksOnChildren on negative node ID
  let nodeScript = read('classification/ClassificationHierarchyNodePanel.svelte').match(
    /<script lang="ts">([\s\S]*?)<\/script>/
  )[1];
  nodeScript = nodeScript.replace(
    'onHierarchyMutated?: (historyId?: number) => void;',
    'onHierarchyMutated?: (historyId?: number) => void; inspect?: (v: any) => void;'
  );
  nodeScript = nodeScript.replace('onHierarchyMutated,', 'onHierarchyMutated, inspect,');
  nodeScript += `\n$effect(() => inspect?.({
    setRecursive(v) { bulkBreakRecursive = v; },
    submitSetChildrenBreaks,
  }));`;
  const compiledNode = compile(`<script lang="ts">${nodeScript}</script>`, { generate: 'client' });
  assert.equal(compiledNode.warnings.length, 0);

  const nodeMod = { exports: {} };
  vm.runInNewContext(
    ts.transpileModule(compiledNode.js.code, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText,
    {
      module: nodeMod,
      exports: nodeMod.exports,
      structuredClone,
      queueMicrotask,
      require(name) {
        if (name === 'svelte') return { onMount: (fn) => fn(), onDestroy: () => {} };
        if (name === 'svelte/internal/client') return client;
        if (name === 'svelte/internal/init-operations') return {};
        if (name.startsWith('svelte/')) return require(name);
        const canon = canonicalLocalSpecifier(name);
        if (canon === './readRequests') return { formatError: (e) => String(e) };
        if (canon === './runtimeMode') return { IS_WEB_READONLY: false };
        if (canon === './classificationExplorer') return cls;
        throw new Error(`Unexpected module ${name}`);
      },
    }
  );

  const breakCalls = [];
  let breakReloads = 0;
  let breakHistoryId = 0;
  let nodeApi;
  const disposeNode = client.effect_root(() => {
    nodeMod.exports.default(null, {
      effectiveContextId: 'ctx-neg',
      port: {
        setHierarchyBreaksOnChildren: async (_cid, req) => {
          breakCalls.push(req);
          return {
            contextId: 'ctx-neg',
            hierarchy: 'Sample',
            tableName: 'Sample_Hierarchy',
            parentNodeId: req.parentNodeId,
            setBreak: req.setBreak,
            recursive: Boolean(req.recursive),
            affectedRows: 4,
            unchangedRows: 1,
            updatedIds: [-1316663489],
            historyId: 205,
          };
        },
      },
      hierarchyView: { tableName: 'Sample_Hierarchy', flatNodes: [], roots: [] },
      selectedHierarchyNodeId: -768677056,
      selectedHierarchyNode: { id: -768677056, name: 'Tsugion', rankName: 'Alliance', level: 6, parent: null, isBreakpoint: false, cleanName: 'Tsugion', depth: 1, children: [] },
      expandedHierarchyIds: [],
      renameDraft: 'Tsugion',
      reparentTargetId: '',
      mutating: false,
      editLocked: false,
      onMutatingChange() {},
      onError() {},
      onStatus() {},
      onClearSelection() {},
      onReloadHierarchy: async () => {
        breakReloads++;
      },
      onHierarchyMutated(hid) {
        breakHistoryId = hid;
      },
      inspect(v) {
        nodeApi = v;
      },
    });
  });

  try {
    client.flush();
    nodeApi.setRecursive(true);
    client.flush();
    await nodeApi.submitSetChildrenBreaks(-768677056, true);
    client.flush();
    assert.equal(breakCalls.length, 1);
    assert.equal(breakCalls[0].parentNodeId, -768677056);
    assert.equal(breakCalls[0].setBreak, true);
    assert.equal(breakCalls[0].recursive, true);
    assert.equal(breakReloads, 1);
    assert.equal(breakHistoryId, 205);
  } finally {
    disposeNode();
  }
});
