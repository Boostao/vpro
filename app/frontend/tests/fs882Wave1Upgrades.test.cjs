const assert = require('node:assert/strict');
const { existsSync, readFileSync } = require('node:fs');
const path = require('node:path');
const { test } = require('node:test');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const {
  loadReactiveRuneModule,
  loadTypeScript,
  serverComponent,
  srcPath,
} = require('./svelteTestHelpers.cjs');

const icons = new Proxy({}, { get: () => () => {} });
const read = (file) => readFileSync(srcPath(file), 'utf8');

test('LibraryCombobox helpers deduplicate, resolve case-insensitively, and filter by code or description', () => {
  const helpers = loadTypeScript('entry/libraryComboboxHelpers.ts');
  const opts = helpers.listItemsToLibraryOptions([
    { item: '0', itemDescription: 'Very xeric', itemOrder: 0 },
    { item: '4', itemDescription: 'Mesic', itemOrder: 40 },
    { item: '4', itemDescription: 'Mesic', itemOrder: 41 },
    { item: '', itemDescription: 'Blank skipped', itemOrder: 1 },
  ]);
  assert.deepEqual(
    opts.map((o) => o.code),
    ['0', '4']
  );
  assert.equal(helpers.resolveLibraryOption(opts, '4')?.description, 'Mesic');
  assert.equal(helpers.resolveLibraryOption(opts, 'x'), null);

  const rich = [
    { code: 'A', description: 'Very poor (oligotrophic)' },
    { code: 'D', description: 'Rich (permesotrophic)' },
    { code: 'E', description: 'Very rich (eutrophic)' },
  ];
  assert.equal(helpers.filterLibraryOptions(rich, 'd')[0].code, 'D');
  assert.equal(helpers.filterLibraryOptions(rich, 'permeso')[0].code, 'D');
  assert.equal(helpers.formatLibraryOptionTooltip(rich[1], 'D'), 'D — Rich (permesotrophic)');
  assert.match(helpers.formatLibraryOptionTooltip(null, 'CUSTOM'), /non-standard code/);
});

test('LibraryCombobox.svelte compiles cleanly, shows only short code when closed, and emits zero hidden menu DOM', () => {
  const src = read('entry/LibraryCombobox.svelte');
  assert.equal(compile(src, { filename: 'LibraryCombobox.svelte', generate: 'client' }).warnings.length, 0);
  assert.equal(/\p{Extended_Pictographic}/u.test(src), false);
  const helpers = loadTypeScript('entry/libraryComboboxHelpers.ts');
  const Combo = serverComponent(src, 'LibraryCombobox.svelte', {
    '@lucide/svelte': icons,
    './libraryComboboxHelpers': helpers,
  });

  const options = [
    { code: 'D', description: 'Rich (permesotrophic)' },
    { code: '3', description: 'SM; submesic' },
  ];
  const html = render(Combo, {
    props: {
      id: 'header-nutrientRegime',
      value: 'D',
      options,
      showUnmatchedHint: true,
      onValueChange() {},
    },
  }).body;

  assert.match(html, /value="D"/);
  assert.doesNotMatch(html, /value="D - Rich/);
  assert.match(html, /title="D — Rich \(permesotrophic\)"/);
  assert.doesNotMatch(html, /<li\b|<option\b/, 'closed combobox must not mount dropdown options in DOM');
  assert.doesNotMatch(html, /lib-combo-unmatched/);

  const customHtml = render(Combo, {
    props: {
      id: 'header-transitional',
      value: 'CUSTOM',
      options,
      showUnmatchedHint: true,
      onValueChange() {},
    },
  }).body;
  assert.match(customHtml, /value="CUSTOM"/);
  assert.match(customHtml, /lib-combo-unmatched/);
  assert.match(customHtml, /title="CUSTOM \(custom or non-standard code\)"/);
});

test('fs882FieldConstraints enforces Access UTM 6/7 digits, UTF-16 caps, unchanged-history bypass, and clean display formats', () => {
  const c = loadTypeScript('entry/fs882FieldConstraints.ts');

  // UTM Easting (6 digits) & Northing (7 digits)
  assert.deepEqual(c.validateUTMEastingConstraint('416900', null), { value: 416900, error: null });
  assert.deepEqual(c.validateUTMEastingConstraint('416900.5', null), { value: 416900.5, error: null });
  assert.match(c.validateUTMEastingConstraint('35000', null).error, /6 digits/);
  assert.match(c.validateUTMEastingConstraint('1234567', null).error, /6 digits/);
  assert.deepEqual(c.validateUTMEastingConstraint('35000', 35000), { value: 35000, error: null }, 'unchanged historical Easting is preserved');

  assert.deepEqual(c.validateUTMNorthingConstraint('6028975', null), { value: 6028975, error: null });
  assert.match(c.validateUTMNorthingConstraint('65000', null).error, /7 digits/);
  assert.match(c.validateUTMNorthingConstraint('12345678', null).error, /7 digits/);
  assert.deepEqual(c.validateUTMNorthingConstraint('65000', 65000), { value: 65000, error: null }, 'unchanged historical Northing is preserved');

  // UTM Zone (Access Text(2): 1..60 numeric)
  assert.equal(c.validateUTMZoneConstraint('9', null), null);
  assert.equal(c.validateUTMZoneConstraint('10', null), null);
  assert.equal(c.validateUTMZoneConstraint('09', null), null);
  assert.match(c.validateUTMZoneConstraint('10N', null), /at most 2/);
  assert.match(c.validateUTMZoneConstraint('61', null), /1–60/);
  assert.equal(c.validateUTMZoneConstraint('10N', '10N'), null, 'unchanged historical Zone is preserved');
  assert.equal(c.validateUTMZoneConstraint('99', '99'), null, 'unchanged historical Zone is preserved');

  // UTF-16 bounds (signature: value, original, maxLen, label)
  assert.equal(c.validateHeaderTextConstraint('Ah1', null, 8, 'Horizon'), null);
  assert.match(c.validateHeaderTextConstraint('123456789', null, 8, 'Horizon'), /at most 8/);
  assert.match(c.validateHeaderTextConstraint('ABIEAMA12', null, 8, 'Species'), /at most 8/);
  assert.match(c.validateHeaderTextConstraint('SILTX', null, 4, 'Texture'), /at most 4/);
  assert.match(c.validateHeaderTextConstraint('10YR 4/3 moistX', null, 14, 'Colour'), /at most 14/);
  assert.equal(c.validateHeaderTextConstraint('LEGACY', 'LEGACY', 4, 'Texture'), null);

  // Clean Date & Lat/Lon display formatting (#18c)
  assert.equal(c.formatDateForDisplay('2000-09-19 00:00:00'), '2000-09-19');
  assert.equal(c.formatDateForDisplay('2000-09-19T00:00:00.000'), '2000-09-19');
  assert.equal(c.formatDateForDisplay('2000-09-19 14:30:00'), '2000-09-19 14:30:00');
  assert.equal(c.formatDateForDisplay(null), '');

  assert.equal(c.formatCoordForDisplay(54.40173370178224), '54.401734');
  assert.equal(c.formatCoordForDisplay(-130.2800111452008), '-130.280011');
  assert.equal(c.formatCoordForDisplay(57), '57');
  assert.equal(c.formatCoordForDisplay(null), '');
});

test('speciesLookupHelpers and FS882CardVeg resolve USysAllSpecs botanical names without per-cell datalists', () => {
  const helpers = loadTypeScript('entry/speciesLookupHelpers.ts');
  const catalog = [
    { code: 'ABIEAMA', scientificName: 'Abies amabilis', englishName: 'amabilis fir', lifeform: 1 },
    { code: 'TSUGHET', scientificName: 'Tsuga heterophylla', englishName: 'western hemlock', lifeform: 1 },
  ];
  const lookupMap = helpers.buildSpeciesLookupMap({ SubVegAXL_BC: catalog });
  const hit = helpers.resolveSpeciesDisplay(lookupMap, 'abieama');
  assert.equal(hit.recognized, true);
  assert.equal(hit.botanicalName, 'Abies amabilis');
  const miss = helpers.resolveSpeciesDisplay(lookupMap, 'UNKN99');
  assert.equal(miss.recognized, false);
  assert.equal(helpers.filterSpeciesEntries(catalog, [], 'hemlock')[0].code, 'TSUGHET');

  const vegSrc = read('entry/FS882CardVeg.svelte');
  assert.equal(compile(vegSrc, { filename: 'FS882CardVeg.svelte', generate: 'client' }).warnings.length, 0);
  assert.doesNotMatch(vegSrc, /<datalist\b/, 'Card 3 must use a single hoisted popup, never per-cell datalists');

  const VegCard = serverComponent(vegSrc, 'FS882CardVeg.svelte', {
    '@lucide/svelte': icons,
    '../../bindings/github.com/boostao/vpro/app': {
      PlotEntryService: { SearchSpecies: async () => [], GetSpecies: async () => null },
    },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './classicFS882Helpers': loadTypeScript('entry/classicFS882Helpers.ts'),
    './fs882FieldConstraints': loadTypeScript('entry/fs882FieldConstraints.ts', {
      './qualityEditor': loadTypeScript('entry/qualityEditor.ts', { './becEditor': loadTypeScript('entry/becEditor.ts') }),
    }),
    './speciesLookupHelpers': helpers,
  });

  const html = render(VegCard, {
    props: {
      extendedShrubsNotice: '',
      ctrl: {
        draft: { plotNumber: '00337', strataCoverTree: 45, strataCoverShrub: 20, strataCoverHerb: 15, strataCoverMoss: 30, vegNotes: '' },
        original: { plotNumber: '00337' },
        dirty: false,
        headerRevision: 0,
        headerInputsDisabled: false,
        headerValidation: {},
        capabilities: {},
        extendedShrubs: false,
        vegetationMode: 'cover',
        childParentDisabled: false,
        childUnsaved: false,
        children: {
          vegList: [
            { id: 1, species: 'ABIEAMA', layer: 'A', cover1: 25 },
            { id: 2, species: 'MYCUSTOM', layer: 'C', cover6: 5 },
          ],
          heightEditingDisabled: false,
          speciesEditingDisabled: false,
          collectedEditingDisabled: false,
          speciesReferenceReady: true,
          speciesReferenceBusy: false,
          heightDrafts: {},
          speciesDrafts: {},
          collectedDrafts: {},
          speciesLists: { SubVegAXL_BC: catalog, SubVegCXL: [], SubVegDXL: [] },
          startVegetationCreation() {},
          stageHeightCell() {},
          stageSpeciesCell() {},
          stageCollectedCell() {},
          reviewVegetationDeletion() {},
          openSpeciesCodeCheck() {},
        },
        markDirty() {},
        validateHeader() {},
      },
    },
  }).body;

  assert.match(html, /data-species-botanical-name[^>]*>Abies amabilis/);
  assert.match(html, /data-species-unrecognized[^>]*>Unrecognized code/);
  assert.doesNotMatch(html, /<datalist\b/);
});

test('Card 1 consolidates into 2 major chunks with bottom office block and Card 1/2 wire LibraryCombobox across coded fields', () => {
  const siteSrc = read('entry/FS882CardSite.svelte');
  const locSrc = read('entry/FS882CardSiteLocationSection.svelte');
  const topoSrc = read('entry/FS882CardSiteTopographySection.svelte');
  const notesSrc = read('entry/FS882CardSiteNotesSection.svelte');
  const soilSrc = read('entry/FS882CardSoil.svelte');

  for (const [name, src] of [
    ['FS882CardSite.svelte', siteSrc],
    ['FS882CardSiteLocationSection.svelte', locSrc],
    ['FS882CardSiteTopographySection.svelte', topoSrc],
    ['FS882CardSiteNotesSection.svelte', notesSrc],
    ['FS882CardSoil.svelte', soilSrc],
  ]) {
    assert.equal(compile(src, { filename: name, generate: 'client' }).warnings.length, 0, `${name} had warnings`);
  }

  // Paper chunk consolidation (#11)
  assert.match(siteSrc, /data-classic-site-chunk="1"/);
  assert.match(siteSrc, /data-classic-site-chunk="2"/);
  assert.match(siteSrc, /data-classic-office-section/);
  const chunk2Idx = siteSrc.indexOf('data-classic-site-chunk="2"');
  const officeIdx = siteSrc.indexOf('data-classic-office-section');
  assert.ok(officeIdx > chunk2Idx, 'Office fields section must sit below Paper Chunk 2');
  const officeSlice = siteSrc.slice(officeIdx);
  assert.match(officeSlice, /classic-enteredBy/);
  assert.match(officeSlice, /UpdatedFromCards/);
  assert.match(officeSlice, /classic-officeNotes/);

  // Coded fields backed by LibraryCombobox (#12, #13)
  assert.match(locSrc, /<LibraryCombobox[\s\S]*?dataColumn="FSRegionDistrict"/);
  assert.match(locSrc, /<LibraryCombobox[\s\S]*?dataColumn="Ecosection"/);
  assert.match(siteSrc, /<LibraryCombobox[\s\S]*?dataColumn="Zone"/);
  assert.match(siteSrc, /<LibraryCombobox[\s\S]*?dataColumn="SubZone"/);
  assert.match(siteSrc, /<LibraryCombobox[\s\S]*?dataColumn="SiteSeries"/);
  assert.match(siteSrc, /<LibraryCombobox[\s\S]*?dataColumn="TransDistrib"/);
  assert.match(siteSrc, /<LibraryCombobox[\s\S]*?dataColumn="MoistureRegime"/);
  assert.match(siteSrc, /<LibraryCombobox[\s\S]*?dataColumn="NutrientRegime"/);
  assert.match(siteSrc, /<LibraryCombobox[\s\S]*?dataColumn="RealmClass"/);
  assert.match(topoSrc, /<LibraryCombobox[\s\S]*?dataColumn="MesoSlopePosition"/);
  assert.match(topoSrc, /<LibraryCombobox[\s\S]*?dataColumn="SurfaceShape"/);
  assert.match(topoSrc, /<LibraryCombobox[\s\S]*?dataColumn="StructuralStage"/);
  assert.match(topoSrc, /<LibraryCombobox[\s\S]*?dataColumn="SuccessionalStatus"/);
  assert.match(topoSrc, /<LibraryCombobox[\s\S]*?dataColumn="Exposure1"/);
  assert.match(topoSrc, /<LibraryCombobox[\s\S]*?dataColumn="SiteDisturbance1"/);

  assert.match(soilSrc, /<LibraryCombobox[\s\S]*?dataColumn="SoilClassSubGroup"/);
  assert.match(soilSrc, /<LibraryCombobox[\s\S]*?dataColumn="SoilClassGroup"/);
  assert.match(soilSrc, /<LibraryCombobox[\s\S]*?dataColumn="SoilDrainage"/);
  assert.match(soilSrc, /<LibraryCombobox[\s\S]*?dataColumn="HumusForm"/);
  assert.match(soilSrc, /col:\s*'BedrockGeology1'/);
  assert.match(soilSrc, /col:\s*'CoarseFragLith1'/);
  assert.match(soilSrc, /<LibraryCombobox[\s\S]*?dataColumn=\{field\.col\}/);
});

test('FS882 defaults Side-by-Side to Site + Veg, fixes record-bar bleed-through, adds Go to Map, Saved badge, and keyboard shortcuts', async () => {
  const formSrc = read('entry/FS882Form.svelte');
  const barSrc = read('entry/FS882AccessRecordBar.svelte');
  const toolbarSrc = read('entry/FS882Toolbar.svelte');

  // Scroll bleed-through fix (#18a)
  assert.match(formSrc, /fs882-container[^\n"]*overflow-hidden/);
  assert.match(formSrc, /fs882-tabs shrink-0/);
  assert.match(barSrc, /classic-record-bar shrink-0 relative/);
  assert.doesNotMatch(barSrc, /classic-record-bar[^\n"]*sticky top-0/);

  // Go to Map button (#25) and Saved badge (#17)
  const Bar = serverComponent(barSrc, 'FS882AccessRecordBar.svelte', { '@lucide/svelte': icons });
  const barHtml = render(Bar, {
    props: {
      currentIndex: 1,
      totalCount: 10,
      currentPlotNumber: '00337',
      onFirst() {},
      onPrev() {},
      onNext() {},
      onLast() {},
      onJumpToRecord() {},
      onNewPlot() {},
      onSearchPlot() {},
      onGoToMap() {},
    },
  }).body;
  assert.match(barHtml, /data-go-to-map-btn/);
  assert.match(barHtml, /Go to Map/);

  const Toolbar = serverComponent(toolbarSrc, 'FS882Toolbar.svelte', {
    '@lucide/svelte': icons,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });
  const toolbarHtml = render(Toolbar, {
    props: {
      ctrl: {
        siviStandalone: false,
        standaloneTwoPage: false,
        twoPageOpen: false,
        environmentSUOpen: false,
        externalSUOpen: false,
        profileReviewOpen: false,
        metadataOpen: false,
        codeCheckOpen: false,
        busy: false,
        headerWorkflowBusy: false,
        authEditLocked: false,
        capabilitiesReady: true,
        dirty: false,
        mensurationDirty: false,
        nonParentChildUnsaved: false,
        draft: { plotNumber: '00337', locked: false },
        original: { plotNumber: '00337', locked: false },
        headerValidation: {},
        sivi: { parentOpen: false, anyParentUnsaved: false, sourceBarrier: false },
        managePlotOpen: false,
        getCloseState: () => ({ canSave: true }),
      },
      savedNotice: 'Plot 00337 saved.',
      onToggleLock() {},
      onUndo() {},
      onSave() {},
    },
  }).body;
  assert.match(toolbarHtml, /data-fs882-saved-badge/);
  assert.match(toolbarHtml, /Saved/);

  // Controller default splitRightCard = 'veg' (#16) + keyboard shortcuts + Card 4 Ctrl+S
  const runtime = require('svelte/internal/client');
  const mod = loadReactiveRuneModule('entry/fs882FormController.svelte.ts', {
    './paperLayout': {
      paperPage: () => ({ sections: [], controls: [] }),
      paperChild: () => ({ sections: [], controls: [] }),
      accessCaption: (s) => s ?? '',
    },
    './twoPageEntrySession': {
      TwoPageEntrySession: class {},
      twoPageEntryForms: ['FS882-8x6XL', 'FS882-8x6XL-CHARS'],
    },
  });

  const events = [];
  let mensSaveCalls = 0;
  let focusedSelector = null;
  let ctrl;
  const dispose = runtime.effect_root(() => {
    ctrl = mod.createFS882Controller({
      contextId: 'ctx-1',
      getEntryForm: () => 'fs882',
      getPlotNumber: () => '00337',
      getNeighborPlots: () => [],
      getProjectState: () => ({
        contextId: 'ctx-1',
        activeProject: 'Sample',
        projectPath: 'Sample.db',
        activeSU: 'None',
        suPath: '',
      }),
      setSuccess: () => {},
      onStepPrevPlot: () => events.push('prev'),
      onStepNextPlot: () => events.push('next'),
      onSwitchClassicCard: (card) => events.push(`card:${card}`),
    });
  });
  try {
    assert.equal(ctrl.splitLeftCard, 'site');
    assert.equal(ctrl.splitRightCard, 'veg');

    ctrl.container = {
      querySelector(selector) {
        return {
          focus() {
            focusedSelector = selector;
          },
          select() {
            events.push(`select:${selector}`);
          },
        };
      },
    };

    const makeKey = (key, mods = {}) => ({
      key,
      altKey: false,
      ctrlKey: false,
      metaKey: false,
      shiftKey: false,
      defaultPrevented: false,
      target: { tagName: 'DIV' },
      preventDefault() {
        this.defaultPrevented = true;
      },
      ...mods,
    });

    ctrl.sourceEnter(makeKey('ArrowLeft', { altKey: true }));
    ctrl.sourceEnter(makeKey('ArrowRight', { altKey: true }));
    ctrl.sourceEnter(makeKey('PageUp', { ctrlKey: true }));
    ctrl.sourceEnter(makeKey('PageDown', { ctrlKey: true }));
    ctrl.sourceEnter(makeKey('1', { altKey: true }));
    ctrl.sourceEnter(makeKey('3', { altKey: true }));
    ctrl.sourceEnter(makeKey('4', { altKey: true }));
    ctrl.sourceEnter(makeKey('f', { ctrlKey: true }));
    assert.equal(focusedSelector, '[data-record-search-input]');
    ctrl.sourceEnter(makeKey('g', { ctrlKey: true }));
    assert.equal(focusedSelector, '[data-record-index-input]');

    assert.deepEqual(events, [
      'prev',
      'next',
      'prev',
      'next',
      'card:site',
      'card:veg',
      'card:mensuration',
      'select:[data-record-search-input]',
      'select:[data-record-index-input]',
    ]);

    // Ctrl+S triggers Card 4 mensuration save when mensurationDirty is true
    ctrl.capabilitiesReady = true;
    ctrl.registerMensurationSave(async () => {
      mensSaveCalls++;
      return true;
    });
    ctrl.mensurationDirty = true;
    const saveEv = makeKey('s', { ctrlKey: true });
    ctrl.sourceEnter(saveEv);
    assert.equal(saveEv.defaultPrevented, true);
    assert.equal(mensSaveCalls, 1);
  } finally {
    dispose();
  }
});

test('LMH25ReviewDrawer compiles cleanly and renders single-plot findings plus batch project review', () => {
  const src = read('diagnostics/LMH25ReviewDrawer.svelte');
  assert.equal(compile(src, { filename: 'LMH25ReviewDrawer.svelte', generate: 'client' }).warnings.length, 0);
  assert.equal(/\p{Extended_Pictographic}/u.test(src), false);
  const diag = loadTypeScript('diagnostics/lmh25Diagnostics.ts');
  const Drawer = serverComponent(src, 'LMH25ReviewDrawer.svelte', {
    './lmh25Diagnostics': diag,
  });

  const flaggedDiag = diag.normalizeDiagnosticsWire({
    plotNumber: '00337',
    derivedHumusThickness: 12,
    headerHumusThickness: 8,
    humusThicknessDiff: -4,
    substratePopulated: 3,
    substrateSum: 90,
    substrateValid: false,
    isOrganicSoilOrder: false,
    keyedSmr: '5',
    keyedSmrClass: 5,
    fieldSmr: '3',
    fieldSmrClass: 3,
    smrDivergence: 2,
    smrDivergent: true,
    smrTrace: [{ key: '9.4', step: 'Slope', condition: 'Lower', outcome: '5' }],
    keyedSnr: 'C',
    keyedSnrClass: 2,
    fieldSnr: 'C',
    fieldSnrClass: 2,
    snrDivergence: 0,
    snrDivergent: false,
    snrTrace: [],
    issues: [
      {
        code: 'SUBSTRATE_SUM_NOT_100',
        severity: 'warning',
        category: 'substrate',
        message: 'Substrate sums to 90%',
        lmh25Ref: 'LMH25 p. 40',
      },
    ],
  });
  const cleanDiag = diag.normalizeDiagnosticsWire({
    plotNumber: '00338',
    derivedHumusThickness: 5,
    headerHumusThickness: 5,
    humusThicknessDiff: 0,
    substratePopulated: 2,
    substrateSum: 100,
    substrateValid: true,
    isOrganicSoilOrder: false,
    keyedSmr: '4',
    keyedSmrClass: 4,
    fieldSmr: '4',
    fieldSmrClass: 4,
    smrDivergence: 0,
    smrDivergent: false,
    smrTrace: [],
    keyedSnr: 'C',
    keyedSnrClass: 2,
    fieldSnr: 'C',
    fieldSnrClass: 2,
    snrDivergence: 0,
    snrDivergent: false,
    snrTrace: [],
    issues: [],
  });

  const html = render(Drawer, {
    props: {
      diagnostics: flaggedDiag,
      batchEntries: [
        { plotNumber: '00337', result: flaggedDiag, error: null },
        { plotNumber: '00338', result: cleanDiag, error: null },
      ],
      batchTotal: 2,
      batchRunning: false,
    },
  }).body;

  assert.match(html, /data-lmh25-review-drawer/);
  assert.match(html, /Substrate sums to 90%/);
  assert.match(html, /Project Plot Review \(2 \/ 2 checked\)/);
  assert.match(html, /Verified: 1/);
  assert.match(html, /Warnings \/ Divergent: 1/);
});

test('SIVI FS1333 panels support dedicated Field Card layout and Compact Table toggle with zero warnings', () => {
  const readSrc = read('entry/SIVIParentReadPanel.svelte');
  const sharedSrc = read('entry/SIVIParentSharedFields.svelte');
  assert.equal(compile(readSrc, { filename: 'SIVIParentReadPanel.svelte', generate: 'client' }).warnings.length, 0);
  assert.equal(compile(sharedSrc, { filename: 'SIVIParentSharedFields.svelte', generate: 'client' }).warnings.length, 0);

  const helpers = require('./siviParentTestHelpers.cjs');
  const DirectField = serverComponent(read('entry/SIVIParentDirectField.svelte'), 'SIVIParentDirectField.svelte', {
    './projectMetadataEditor': helpers.metadata,
  });
  const ActionField = serverComponent(read('entry/SIVIParentActionField.svelte'), 'SIVIParentActionField.svelte', {
    './projectMetadataEditor': helpers.metadata,
  });
  const ReadPanel = serverComponent(readSrc, 'SIVIParentReadPanel.svelte', {
    '../../resources/fs1333-sivi-layout.json': { default: helpers.source },
    './projectMetadataEditor': helpers.metadata,
    './siviParentTransport': helpers.transport,
    './siviParentWriteSession': helpers.writeSession,
    './siviParentEditor': helpers.editor,
    './SIVIParentDirectField.svelte': { default: DirectField },
    './SIVIParentActionField.svelte': { default: ActionField },
    './siviProjectAssignmentSession': helpers.assignmentSession,
    './SIVIProjectAssignmentField.svelte': { default: helpers.assignmentField },
  });

  const cardHtml = render(ReadPanel, {
    props: {
      view: { original: helpers.original(), busy: false, error: null },
      reloadDisabled: false,
      onreload() {},
      oncancel() {},
    },
  }).body;
  assert.match(cardHtml, /data-sivi-layout="card"/);
  assert.match(cardHtml, /FS1333 Site Visit Card/);
  assert.match(cardHtml, /data-sivi-view-mode="card"/);
  assert.match(cardHtml, /data-sivi-view-mode="table"/);
  assert.doesNotMatch(cardHtml, /data-sivi-parent-table/);
  assert.doesNotMatch(cardHtml, /<(?:input|textarea|select)\b/);

  const tableHtml = render(ReadPanel, {
    props: {
      view: { original: helpers.original(), busy: false, error: null },
      reloadDisabled: false,
      initialViewMode: 'table',
      onreload() {},
      oncancel() {},
    },
  }).body;
  assert.match(tableHtml, /data-sivi-layout="table"/);
  assert.match(tableHtml, /data-sivi-parent-table/);
  assert.equal((tableHtml.match(/data-sivi-parent-field=/g) || []).length, 77);
  assert.doesNotMatch(tableHtml, /<(?:input|textarea|select)\b/);
});

test('Dead entry modules regionCodeEditor, siteCodeEditor, and substrateEditor are removed', () => {
  const entryDir = path.resolve(__dirname, '..', 'src', 'entry');
  for (const dead of ['regionCodeEditor.ts', 'siteCodeEditor.ts', 'substrateEditor.ts']) {
    assert.equal(existsSync(path.join(entryDir, dead)), false, `${dead} must be deleted`);
  }
});
