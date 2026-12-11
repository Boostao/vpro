const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const path = require('node:path');
const { test } = require('node:test');
const { render } = require('svelte/server');
const { loadTypeScript, serverComponent, presentationHelpers, srcPath } = require('./svelteTestHelpers.cjs');
const numeric = loadTypeScript('numericEditor.ts');
const quality = loadTypeScript('qualityEditor.ts', { './becEditor': loadTypeScript('becEditor.ts') });
const editor = loadTypeScript('soilChildEditor.ts', { './numericEditor': numeric, './qualityEditor': quality });
const height = loadTypeScript('heightEditor.ts', { './numericEditor': numeric });
const json = value => JSON.parse(JSON.stringify(value));

test('Soil descriptors cover all30 source controls and preserve intentional suggestion differences', () => {
  const { paper } = presentationHelpers();
  for (const [kind, count] of [['Humus', 12], ['Mineral', 18]]) {
    const controls = paper.paperChild(`Soil${kind}XL`).controls;
    assert.equal(editor.soilFields[kind].length, count);
    for (const field of editor.soilFields[kind]) {
      const source = controls.find(control => control.column === field.column);
      assert.ok(source, `${kind}.${field.column}`);
      assert.equal(source.locked, false);
      assert.equal(source.enabled, true);
      assert.equal(editor.soilField(kind, field.column.toUpperCase()).key, field.key);
      if (field.group) assert.equal(source.type, 'ComboBox');
      if (field.key.startsWith('roots')) {
        assert.equal(source.type, 'TextBox');
        assert.equal(field.group, undefined);
      }
    }
  }
  assert.equal(editor.soilField('Humus', 'FecalAbundance').group, 'MycelAbundance');
  assert.equal(editor.soilField('Humus', 'ID'), undefined);
  assert.equal(editor.soilField('Mineral', 'Flag'), undefined);
});

test('All physical text and numeric bounds retain malformed raw input and omit unchanged historical values', () => {
  for (const kind of ['Humus', 'Mineral']) {
    for (const field of editor.soilFields[kind]) {
      const stored = null;
      const valid = field.kind === 'text' ? 'x'.repeat(field.maximum)
        : field.kind === 'memo' ? " raw'\n🌲 "
        : field.column === 'vonPost' || field.column === 'ASP' ? '5'
        : field.column.endsWith('FormpH') ? '5.5'
        : '10';
      let drafts = editor.stageSoil({}, kind, 0, field, valid, stored);
      assert.equal(editor.soilErrors(drafts).length, 0, `${kind}.${field.column}`);
      const domainInvalid = field.column === 'vonPost' ? ['0', '11', '15', '-1']
        : field.column === 'ASP' ? ['0', '9', '99', '-1']
        : field.column.startsWith('PercentCoarseFrags') && field.kind === 'integer' ? ['-1', '101', '150']
        : field.column.endsWith('FormpH') ? ['-0.1', '14.1', '20']
        : field.column.endsWith('Depth') ? ['-0.1', '-5']
        : [];
      for (const raw of field.kind === 'text' || field.kind === 'memo'
        ? [...(field.maximum ? ['x'.repeat(field.maximum + 1), 'x'.repeat(field.maximum - 1) + '🌲'] : []), '\ud800', '\udfff']
        : ['1bad', '1e999', ...(field.kind === 'integer' ? ['32768', '-32769', '1.5'] : ['4e38', '-4e38']), ...domainInvalid]) {
        drafts = editor.stageSoil({}, kind, 0, field, raw, stored);
        assert.equal(editor.soilCell(drafts, kind, 0, field.key).raw, raw);
        assert.equal(editor.soilDirty(drafts), true);
        assert.throws(() => editor.soilUpdates(drafts), undefined, `${kind}.${field.column}=${raw}`);
      }
      const historical = field.kind === 'text' ? 'h'.repeat(field.maximum + 1)
        : field.kind === 'memo' ? "historical\nmemo" : field.kind === 'integer' ? 32768 : 4e38;
      drafts = editor.stageSoil({}, kind, 0, field, String(historical), historical);
      assert.equal(editor.soilDirty(drafts), false);
      assert.deepEqual(json(editor.soilUpdates(drafts)), []);
    }
  }
});

test('Cross-table identical IDs, original NULL expectations, independent errors and raw corrections survive remount', () => {
  const h = editor.soilField('Humus', 'Horizon'), m = editor.soilField('Mineral', 'ASP');
  let drafts = editor.stageSoil({}, 'Humus', -9, h, 'toolongvalue', null);
  drafts = editor.stageSoil(drafts, 'Mineral', -9, m, '1.5', null);
  drafts = editor.stageSoil(json(drafts), 'Humus', -9, h, " Raw' ", 'not original');
  assert.equal(editor.soilErrors(drafts).length, 1);
  assert.throws(() => editor.soilUpdates(drafts));
  drafts = editor.stageSoil(drafts, 'Mineral', -9, m, '8', 1);
  assert.deepEqual(json(editor.soilUpdates(drafts)), [
    { kind: 'Humus', id: -9, text: { horizon: { expected: null, value: " Raw' " } }, numbers: {} },
    { kind: 'Mineral', id: -9, text: {}, numbers: { asp: { expected: null, value: 8 } } },
  ]);
  drafts = editor.stageSoil(drafts, 'Mineral', -9, m, '', 1);
  assert.equal(editor.soilCell(drafts, 'Mineral', -9, m.key).expected, null);
  assert.equal(editor.soilUpdates(drafts).length, 1);
  for (const id of [1.5, 2147483648, -2147483649]) assert.throws(() => editor.stageSoil({}, 'Humus', id, h, '', null), /signed32/);
});

test('Actual source renderer keeps one labelled draft control per soil binding, multiline memo and duplicated suggestions', () => {
  const { paper, presentation } = presentationHelpers();
  const SourceChild = serverComponent(readFileSync(srcPath('SourceChild.svelte'), 'utf8'), 'SourceChild.svelte', {
    './paperLayout': paper, './formPresentation': presentation, './heightEditor': height, './soilChildEditor': editor
  });
  for (const kind of ['Humus', 'Mineral']) {
    const fields = editor.soilFields[kind];
    const values = Object.fromEntries(fields.map(field => [field.column.toLowerCase(), null]));
    const html = render(SourceChild, { props: {
      name: `Soil${kind}XL`, rows: [{ id: 0, values }], disabled: false, onsoilstage() {},
      soilSuggestions: [
        { listName: 'MycelAbundance', item: 'fixture', itemDescription: null },
        { listName: 'MycelAbundance', item: 'fixture', itemDescription: '' }
      ]
    } }).body;
    assert.equal((html.match(/data-column=/g) || []).length, fields.length);
    assert.equal((html.match(/<textarea/g) || []).length, 1);
    for (const field of fields) {
      assert.match(html, new RegExp(`aria-label="[^"]+, row 0"[^>]*data-column="${field.column}"`));
    }
    if (kind === 'Humus') {
      // Suggestions are hoisted to one shared <datalist> per list group (preserving duplicates without per-cell explosion)
      assert.equal((html.match(/value="fixture"/g) || []).length, 2);
      const multiRowHtml = render(SourceChild, { props: {
        name: 'SoilHumusXL', rows: [{ id: 0, values }, { id: 1, values }, { id: 2, values }], disabled: false, onsoilstage() {},
        soilSuggestions: [
          { listName: 'MycelAbundance', item: 'fixture', itemDescription: null },
          { listName: 'MycelAbundance', item: 'fixture', itemDescription: '' }
        ]
      } }).body;
      assert.equal((multiRowHtml.match(/value="fixture"/g) || []).length, 2);
    }
  }
});

test('Root soil sessions participate in every shared lifecycle and disable instant-save/hidden alternate actions', () => {
  const { createFS882TestController } = require('./svelteTestHelpers.cjs');
  const form =
    readFileSync(srcPath('useFS882ChildWorkflows.svelte.ts'), 'utf8') + '\n' +
    readFileSync(srcPath('fs882FormController.svelte.ts'), 'utf8') + '\n' +
    readFileSync(srcPath('FS882SoilTab.svelte'), 'utf8') + '\n' +
    readFileSync(srcPath('fs882FormChildren.ts'), 'utf8') + '\n' +
    readFileSync(srcPath('fs882FormLoadSave.ts'), 'utf8');
  const h = createFS882TestController();
  try {
    h.ctrl.capabilitiesReady = true;
    h.ctrl.original = { ...h.ctrl.draft, locked: false };
    h.ctrl.cw.soilDrafts = editor.stageSoil({}, 'Humus', 1, 'Horizon', 'L', null, { horizon: [], texture: [], drainage: [] });
    h.flush();
    assert.equal(h.ctrl.cw.soilUnsaved, true);
    assert.equal(h.ctrl.siviCreationPeerUnsaved, true);
  } finally {
    h.dispose();
  }
  assert.match(form, /i\.soilInvalidCount > 0/);
  assert.match(form, /\[\(\) => soilUnsaved,\s*\(\) => saveSoilDrafts\(\)\]/);
  assert.match(form, /\[\(\) => soilUnsaved,\s*\(\) => void cancelSoilDrafts\(\)\]/);
  assert.match(form, /Save or Cancel soil drafts before changing the plot lock/);
  assert.match(form, /UpdateSoilRecords[\s\S]*?clearOnCommit: \(\) => \{\s*soilDrafts = \{\}/);
  assert.match(form, /committed = true;[\s\S]*?params\.clearOnCommit\(\)/);
  assert.match(form, /Soil save failed; drafts retained/);
  assert.match(form, /Soil changes committed, but refresh failed/);
  const soilSection = readFileSync(srcPath('FS882SoilHorizonSection.svelte'), 'utf8');
  assert.match(form, /loadSpeciesReferences\(\)[\s\S]*?loadSoilSuggestions\(\)/);
  assert.match(form, /<FS882SoilHorizonSection/);
  assert.match(soilSection, /onsoilstage=\{stageSoilCell\}/);
  assert.match(soilSection, /deleteDisabled=\{soilUnsaved\}/);
});
