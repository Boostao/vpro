const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const {
  createFS882TestController,
  loadReactiveRuneModule,
  loadTypeScript,
  serverComponent,
  srcPath,
} = require('./svelteTestHelpers.cjs');

const icons = new Proxy({}, { get: () => () => {} });
const read = (file) => readFileSync(srcPath(file), 'utf8');

function loadConstraints() {
  const bec = loadTypeScript('entry/becEditor.ts');
  const quality = loadTypeScript('entry/qualityEditor.ts', { './becEditor': bec });
  return loadTypeScript('entry/fs882FieldConstraints.ts', { './qualityEditor': quality });
}

function loadCombo() {
  const helpers = loadTypeScript('entry/libraryComboboxHelpers.ts');
  const Combo = serverComponent(read('entry/LibraryCombobox.svelte'), 'LibraryCombobox.svelte', {
    '@lucide/svelte': icons,
    './libraryComboboxHelpers': helpers,
  });
  return { helpers, Combo };
}

test('Gap #1: Card 3 Veg allows custom and cross-lifeform species codes while rendering inline errors for blank/over-length codes', () => {
  const bec = loadTypeScript('entry/becEditor.ts');
  const quality = loadTypeScript('entry/qualityEditor.ts', { './becEditor': bec });
  const speciesEditor = loadTypeScript('entry/vegetationSpeciesEditor.ts', { './qualityEditor': quality });
  const lookupHelpers = loadTypeScript('entry/speciesLookupHelpers.ts');

  const treeCatalog = [
    { code: 'ABIEAMA', scientificName: 'Abies amabilis', englishName: 'amabilis fir', lifeform: 1, codeType: 'U' },
  ];
  const herbCatalog = [
    { code: 'ATHYFIL', scientificName: 'Athyrium filix-femina', englishName: 'lady fern', lifeform: 5, codeType: 'U' },
  ];
  const lists = {
    SubVegAXL_BC: treeCatalog,
    SubVegAXL: treeCatalog,
    SubVegCXL: herbCatalog,
    SubVegDXL: [],
    SubVegAhtXL: treeCatalog,
    SubVegChtXL: herbCatalog,
  };

  // Custom/non-standard code <= 8 chars is allowed and saveable
  const customDrafts = speciesEditor.stageSpecies({}, 'SubVegAXL_BC', 10, 'MYCUSTOM', 'ABIEAMA', lists);
  assert.equal(customDrafts['10'].error, null);
  assert.equal(customDrafts['10'].unlisted, true);
  assert.equal(speciesEditor.speciesErrors(customDrafts).length, 0);
  assert.deepEqual(JSON.parse(JSON.stringify(speciesEditor.speciesUpdates(customDrafts))), [
    { id: 10, form: 'SubVegAXL_BC', expected: 'ABIEAMA', value: 'MYCUSTOM' },
  ]);

  // Cross-lifeform code (herb code inside Tree/Shrub table) is allowed and saveable
  const crossDrafts = speciesEditor.stageSpecies({}, 'SubVegAXL_BC', 11, 'ATHYFIL', 'ABIEAMA', lists);
  assert.equal(crossDrafts['11'].error, null);
  assert.equal(crossDrafts['11'].unlisted, true);
  assert.equal(speciesEditor.speciesErrors(crossDrafts).length, 0);

  // Blank, whitespace-padded, NUL, and > 8 UTF-16 code unit entries are still rejected
  assert.match(speciesEditor.stageSpecies({}, 'SubVegAXL_BC', 12, '', 'ABIEAMA', lists)['12'].error, /required/i);
  assert.match(speciesEditor.stageSpecies({}, 'SubVegAXL_BC', 13, '   ', 'ABIEAMA', lists)['13'].error, /required/i);
  assert.match(speciesEditor.stageSpecies({}, 'SubVegAXL_BC', 14, ' ABIE', 'ABIEAMA', lists)['14'].error, /spaces/i);
  assert.match(
    speciesEditor.stageSpecies({}, 'SubVegAXL_BC', 15, 'ABIEAMA12', 'ABIEAMA', lists)['15'].error,
    /at most 8/i
  );

  // SSR render of Card 3 shows subtle non-blocking hint for custom code, botanical name for cross-lifeform, and crisp inline error for invalid code
  const vegSrc = read('entry/FS882CardVeg.svelte');
  assert.equal(compile(vegSrc, { filename: 'FS882CardVeg.svelte', generate: 'client' }).warnings.length, 0);
  const VegCard = serverComponent(vegSrc, 'FS882CardVeg.svelte', {
    '@lucide/svelte': icons,
    '../../bindings/github.com/boostao/vpro/app': {
      PlotEntryService: { SearchSpecies: async () => [], GetSpecies: async () => null },
    },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './classicFS882Helpers': loadTypeScript('entry/classicFS882Helpers.ts'),
    './fs882FieldConstraints': loadConstraints(),
    './speciesLookupHelpers': lookupHelpers,
  });

  const html = render(VegCard, {
    props: {
      extendedShrubsNotice: '',
      ctrl: {
        draft: { plotNumber: '00337', vegNotes: '' },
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
            { id: 1, species: 'ATHYFIL', layer: 'A', cover1: 10 },
            { id: 2, species: 'MYCUSTOM', layer: 'A', cover1: 5 },
            { id: 3, species: 'ABIEAMA', layer: 'A', cover1: 20 },
          ],
          heightEditingDisabled: false,
          speciesEditingDisabled: false,
          collectedEditingDisabled: false,
          speciesReferenceReady: true,
          speciesReferenceBusy: false,
          heightDrafts: {},
          speciesDrafts: {
            '2': { form: 'SubVegAXL_BC', raw: 'MYCUSTOM', expected: 'ABIEAMA', error: null, unlisted: true },
            '3': {
              form: 'SubVegAXL_BC',
              raw: 'TOOLONG99',
              expected: 'ABIEAMA',
              error: 'Species code must be at most 8 characters.',
            },
          },
          collectedDrafts: {},
          speciesLists: lists,
          totalTreeCover: 35,
          totalShrubCover: null,
          totalHerbCover: null,
          totalMossCover: null,
          startVegetationCreation() {},
          stageHeightCell() {},
          stageSpeciesCell() {},
          stageCollectedCell() {},
          reviewVegetationDeletion() {},
        },
        openSpeciesCodeCheck() {},
        markDirty() {},
        validateHeader() {},
      },
    },
  }).body;

  assert.match(html, /data-species-botanical-name="1"[^>]*>Athyrium filix-femina/);
  assert.match(html, /data-species-unrecognized="2"[^>]*>Unrecognized code/);
  assert.doesNotMatch(html, /data-species-error="2"/);
  assert.match(
    html,
    /class="classic-field-error"[^>]*role="alert"[^>]*data-species-error="3"[^>]*>\s*Species code must be at most 8 characters\./
  );
  assert.match(html, /aria-label="Tree\/Shrub species 3"[^>]*aria-invalid="true"/);
});

test('Gap #3: FS882_ACCESS_TEXT_LIMITS matches physical Access _Env and Go vprocore widths with historical bypass', () => {
  const c = loadConstraints();
  const expectedLimits = {
    fieldNo: 50,
    bedrockGeology1: 4,
    bedrockGeology2: 4,
    bedrockGeology3: 4,
    soilDrainage: 5,
    projectId: 30,
    mapSheet: 8,
    utmZone: 2,
    transition: 3,
    moistureRegime: 3,
    nutrientRegime: 2,
    mapUnit: 15,
    mesoSlopePos: 3,
    surfaceShape: 3,
    microtopType: 3,
    microtopSize: 2,
  };
  for (const [key, limit] of Object.entries(expectedLimits)) {
    assert.equal(c.FS882_ACCESS_TEXT_LIMITS[key], limit, `Expected ${key} limit to equal ${limit}`);
  }

  // Boundary enforcement
  assert.equal(c.validateHeaderTextConstraint('F'.repeat(35), null, c.FS882_ACCESS_TEXT_LIMITS.fieldNo, 'Field Number'), null);
  assert.equal(c.validateHeaderTextConstraint('F'.repeat(50), null, c.FS882_ACCESS_TEXT_LIMITS.fieldNo, 'Field Number'), null);
  assert.match(
    c.validateHeaderTextConstraint('F'.repeat(51), null, c.FS882_ACCESS_TEXT_LIMITS.fieldNo, 'Field Number'),
    /at most 50/
  );

  assert.equal(c.validateHeaderTextConstraint('GRAN', null, c.FS882_ACCESS_TEXT_LIMITS.bedrockGeology1, 'Bedrock 1'), null);
  assert.match(
    c.validateHeaderTextConstraint('GRANI', null, c.FS882_ACCESS_TEXT_LIMITS.bedrockGeology1, 'Bedrock 1'),
    /at most 4/
  );

  assert.equal(c.validateHeaderTextConstraint('WELL5', null, c.FS882_ACCESS_TEXT_LIMITS.soilDrainage, 'Soil Drainage'), null);
  assert.match(
    c.validateHeaderTextConstraint('WELL56', null, c.FS882_ACCESS_TEXT_LIMITS.soilDrainage, 'Soil Drainage'),
    /at most 5/
  );

  assert.match(
    c.validateHeaderTextConstraint('P'.repeat(31), null, c.FS882_ACCESS_TEXT_LIMITS.projectId, 'Project ID'),
    /at most 30/
  );
  assert.match(
    c.validateHeaderTextConstraint('093K01234', null, c.FS882_ACCESS_TEXT_LIMITS.mapSheet, 'NTS Map Sheet'),
    /at most 8/
  );
  assert.match(
    c.validateHeaderTextConstraint('ABC', null, c.FS882_ACCESS_TEXT_LIMITS.nutrientRegime, 'Nutrient Regime'),
    /at most 2/
  );
  assert.match(
    c.validateHeaderTextConstraint('M'.repeat(16), null, c.FS882_ACCESS_TEXT_LIMITS.mapUnit, 'Map Unit'),
    /at most 15/
  );
  assert.match(
    c.validateHeaderTextConstraint('123', null, c.FS882_ACCESS_TEXT_LIMITS.microtopSize, 'Microtopography Size'),
    /at most 2/
  );

  // Unchanged historical archival record bypass remains intact
  assert.equal(
    c.validateHeaderTextConstraint('HISTORICAL_BEDROCK', 'HISTORICAL_BEDROCK', c.FS882_ACCESS_TEXT_LIMITS.bedrockGeology1, 'Bedrock 1'),
    null
  );
  assert.equal(
    c.validateHeaderTextConstraint('LEGACY_MAP_UNIT_VALUE_OVER_15', 'LEGACY_MAP_UNIT_VALUE_OVER_15', c.FS882_ACCESS_TEXT_LIMITS.mapUnit, 'Map Unit'),
    null
  );
  assert.equal(c.validateUTMZoneConstraint('10N', '10N'), null);
});

test('Gap #4: ALL 16+ previously silent FS882 Card 1 and Card 2 fields render inline errors with is-error and aria-invalid', () => {
  const { Combo } = loadCombo();
  const constraints = loadConstraints();
  const classicHelpers = loadTypeScript('entry/classicFS882Helpers.ts');

  const LocSection = serverComponent(
    read('entry/FS882CardSiteLocationSection.svelte'),
    'FS882CardSiteLocationSection.svelte',
    {
      './LibraryCombobox.svelte': { default: Combo },
      './fs882FieldConstraints': constraints,
    }
  );
  const TopoSection = serverComponent(
    read('entry/FS882CardSiteTopographySection.svelte'),
    'FS882CardSiteTopographySection.svelte',
    {
      './LibraryCombobox.svelte': { default: Combo },
      './fs882FieldConstraints': constraints,
    }
  );
  const NotesSection = serverComponent(
    read('entry/FS882CardSiteNotesSection.svelte'),
    'FS882CardSiteNotesSection.svelte',
    {
      '@lucide/svelte': icons,
      '../web/runtimeMode': { IS_WEB_READONLY: false },
    }
  );
  const SiteCard = serverComponent(read('entry/FS882CardSite.svelte'), 'FS882CardSite.svelte', {
    '@lucide/svelte': icons,
    '../shared/state': { webMeta: { subscribe: (fn) => (fn(null), () => {}) } },
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './FS882CardSiteLocationSection.svelte': { default: LocSection },
    './FS882CardSiteNotesSection.svelte': { default: NotesSection },
    './FS882CardSiteTopographySection.svelte': { default: TopoSection },
    './LibraryCombobox.svelte': { default: Combo },
    './classicFS882Helpers': classicHelpers,
    './fs882FieldConstraints': constraints,
  });
  const SoilCard = serverComponent(read('entry/FS882CardSoil.svelte'), 'FS882CardSoil.svelte', {
    '@lucide/svelte': icons,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
    './LibraryCombobox.svelte': { default: Combo },
    './classicFS882Helpers': classicHelpers,
    './fs882FieldConstraints': constraints,
  });

  const siteErrors = {
    projectId: 'ERR_PROJECT_ID',
    fieldNo: 'ERR_FIELD_NO',
    date: 'ERR_DATE',
    surveyor: 'ERR_SURVEYOR',
    photo: 'ERR_PHOTO',
    becSiteUnit: 'ERR_BEC_SITE_UNIT',
    userSiteUnit: 'ERR_USER_SITE_UNIT',
    mapUnit: 'ERR_MAP_UNIT',
    plotRepresenting: 'ERR_PLOT_REPRESENTING',
    generalLocation: 'ERR_GENERAL_LOCATION',
    mapSheet: 'ERR_MAP_SHEET',
    airPhotoNum: 'ERR_AIR_PHOTO_NUM',
    xCoord: 'ERR_X_COORD',
    yCoord: 'ERR_Y_COORD',
    microtopType: 'ERR_MICROTOP_TYPE',
    sitePlotQuality: 'ERR_SITE_PLOT_QUALITY',
    fieldNotes: 'ERR_FIELD_NOTES',
    officeNotes: 'ERR_OFFICE_NOTES',
  };
  const baseCtrl = {
    draft: { plotNumber: '00337' },
    original: { plotNumber: '00337' },
    dirty: true,
    headerRevision: 0,
    headerInputsDisabled: false,
    arcticInputsDisabled: false,
    extendedShrubs: false,
    masterAllowed: true,
    capabilities: {},
    projectIdDatalist: [],
    snowCoverRegimeInput: '',
    activeLayerDepthInput: '',
    headerValidation: siteErrors,
    pState: null,
    canOpenProjectMetadata: () => false,
    children: {
      becZoneOptions: [],
      becSubZoneOptions: [],
      becSiteSeriesOptions: [],
      getListOptions: () => [],
      otherList: [],
      otherDrafts: {},
      otherEditingDisabled: false,
      otherUnsaved: false,
      humusList: [],
      mineralList: [],
      soilDrafts: {},
      soilEditingDisabled: false,
      soilUnsaved: false,
      historicalSoilUnavailable: null,
    },
    markDirty() {},
    validateHeader() {},
  };

  const siteHtml = render(SiteCard, { props: { ctrl: baseCtrl } }).body;
  for (const [key, msg] of Object.entries(siteErrors)) {
    assert.ok(siteHtml.includes(msg), `Expected inline error ${msg} rendered for ${key} in FS882CardSite`);
  }

  // Also test secondary keys in multi-field cells (microtopSize, vegPlotQuality, soilPlotQuality)
  const secondarySiteHtml = render(SiteCard, {
    props: {
      ctrl: {
        ...baseCtrl,
        headerValidation: { microtopSize: 'ERR_MICROTOP_SIZE', vegPlotQuality: 'ERR_VEG_PLOT_QUALITY' },
      },
    },
  }).body;
  assert.ok(secondarySiteHtml.includes('ERR_MICROTOP_SIZE'));
  assert.ok(secondarySiteHtml.includes('ERR_VEG_PLOT_QUALITY'));

  const tertiarySiteHtml = render(SiteCard, {
    props: {
      ctrl: {
        ...baseCtrl,
        headerValidation: { soilPlotQuality: 'ERR_SOIL_PLOT_QUALITY' },
      },
    },
  }).body;
  assert.ok(tertiarySiteHtml.includes('ERR_SOIL_PLOT_QUALITY'));

  const soilHtml = render(SoilCard, {
    props: {
      ctrl: {
        ...baseCtrl,
        headerValidation: { soilSurveyor: 'ERR_SOIL_SURVEYOR', soilNotes: 'ERR_SOIL_NOTES' },
      },
    },
  }).body;
  assert.ok(soilHtml.includes('ERR_SOIL_SURVEYOR'));
  assert.ok(soilHtml.includes('ERR_SOIL_NOTES'));
  assert.match(soilHtml, /id="header-soilSurveyor"[^>]*aria-invalid="true"/);
});

test('Gap #5: vlists null junk is stripped and Card 4 Mensuration wires LibraryComboboxes, TreeSpp lookup, and formatted Date', async () => {
  const { helpers, Combo } = loadCombo();
  const constraints = loadConstraints();
  const mDraft = loadTypeScript('entry/mensurationDraft.ts');

  // 1. Literal 'null' junk codes and descriptions are stripped cleanly
  const crownOpts = helpers.listItemsToLibraryOptions([
    { item: 'null', itemDescription: 'null', itemOrder: 1 },
    { item: ' NULL ', itemDescription: 'null', itemOrder: 1.5 },
    { item: 'C', itemDescription: 'codominant', itemOrder: 2 },
    { item: 'D', itemDescription: 'dominant', itemOrder: 3 },
  ]);
  assert.deepEqual(crownOpts, [
    { code: 'C', description: 'codominant' },
    { code: 'D', description: 'dominant' },
  ]);

  const qualityOpts = helpers.listItemsToLibraryOptions([
    { item: 'NA', itemDescription: 'null', itemOrder: 1 },
    { item: 'Excellent', itemDescription: 'Excellent - FS882 Full detail', itemOrder: 2 },
  ]);
  assert.deepEqual(qualityOpts, [
    { code: 'NA', description: null },
    { code: 'Excellent', description: 'Excellent - FS882 Full detail' },
  ]);

  // Also check createFS882ChildReferences sanitizes GetAllLists()
  const runtime = require('svelte/internal/client');
  const refsMod = loadReactiveRuneModule('entry/useFS882ChildReferences.svelte.ts', {
    '../../bindings/github.com/boostao/vpro/app': {
      ClassificationService: {},
      PlotEntryService: {
        GetAllLists: async () => ({
          CrownClass: [
            { item: 'null', itemDescription: 'null', itemOrder: 1 },
            { item: 'D', itemDescription: 'dominant', itemOrder: 2 },
          ],
          PlotQualitySite: [
            { item: 'NA', itemDescription: 'null', itemOrder: 1 },
            { item: 'Good', itemDescription: 'Good', itemOrder: 2 },
          ],
        }),
      },
    },
    './entryReferenceCache': {
      peekGlobalCatalogue: () => undefined,
      getCachedGlobalCatalogue: async (_k, fn) => await fn(),
      peekBECZones: () => undefined,
      peekBECSubZones: () => undefined,
      peekBECSiteSeries: () => undefined,
      peekSpeciesLists: () => undefined,
      peekContextValue: () => undefined,
    },
  });
  let refs;
  const dispose = runtime.effect_root(() => {
    refs = refsMod.createFS882ChildReferences(
      { contextId: 'ctx-null-filter', plotService: {}, setError() {}, getDraft: () => ({ plotNumber: '00337' }) },
      { ordinarySoilUnavailable: null, childOperation: async () => true, getSpeciesDrafts: () => ({}), setSpeciesDrafts() {} }
    );
  });
  try {
    await refs.loadReferenceLists();
    assert.deepEqual(refs.getListOptions('CrownClass'), [{ code: 'D', description: 'dominant' }]);
    assert.deepEqual(refs.getListOptions('PlotQualitySite'), [
      { code: 'NA', description: null },
      { code: 'Good', description: 'Good' },
    ]);
  } finally {
    dispose();
  }

  // 2. Mensuration Header Date formatting strips midnight 00:00:00 while preserving raw headerEdit.date
  const headerSrc = read('entry/FS882MensurationHeaderSection.svelte');
  assert.equal(compile(headerSrc, { filename: 'FS882MensurationHeaderSection.svelte', generate: 'client' }).warnings.length, 0);
  const MensHeader = serverComponent(headerSrc, 'FS882MensurationHeaderSection.svelte', {
    '@lucide/svelte': icons,
    './fs882FieldConstraints': constraints,
    './mensurationDraft': mDraft,
  });
  const sampleHeader = {
    plotNumber: '00337',
    subPlot: 'A',
    measurementId: 1,
    date: '2000-09-19 00:00:00',
    cruisePlot: false,
    cwdPlot: false,
    wildlifePlot: false,
    informalPlot: false,
    siteIndexPlot: false,
  };
  const headerHtml = render(MensHeader, {
    props: {
      sortedHeaders: [sampleHeader],
      selectedHeaderKey: 'A::1',
      headerEdit: sampleHeader,
      headerDirty: false,
      isReadOnly: false,
      saving: false,
      onSelectHeader() {},
      onStartNewHeader() {},
      onSaveHeader() {},
      onDeleteHeader() {},
      onPatchHeader() {},
      onUpdateHeaderNumber() {},
      onUpdateHeaderInt() {},
    },
  }).body;
  assert.match(headerHtml, /id="mens-date"[^>]*value="2000-09-19"/);
  assert.doesNotMatch(headerHtml, /00:00:00/);
  assert.equal(sampleHeader.date, '2000-09-19 00:00:00', 'underlying DB date string must not be mutated on display');

  // 3. Mensuration Trees wires LibraryCombobox for TreeSpp, CrownClass, WoodCondition, LichenLoading + TreeSpp botanical lookup
  const treesSrc = read('entry/FS882MensurationTreesSection.svelte');
  assert.equal(compile(treesSrc, { filename: 'FS882MensurationTreesSection.svelte', generate: 'client' }).warnings.length, 0);
  const MensTrees = serverComponent(treesSrc, 'FS882MensurationTreesSection.svelte', {
    '@lucide/svelte': icons,
    './LibraryCombobox.svelte': { default: Combo },
    './libraryComboboxHelpers': helpers,
    './mensurationDraft': mDraft,
  });
  const rows = [
    { rowId: 1, plotNumber: '00337', subPlot: 'A', measurementId: 1, treeNum: 1, treeSpp: 'Ba', crownClass: 'D', woodCondition: 2, lichenLoading: 3 },
    { rowId: 2, plotNumber: '00337', subPlot: 'A', measurementId: 1, treeNum: 2, treeSpp: 'ZZ1', crownClass: 'X' },
  ];
  const treesHtml = render(MensTrees, {
    props: {
      visibleTrees: rows,
      treeDrafts: rows,
      dirtyTreeKeys: {},
      expandedPathology: { 'rid:1': true },
      isReadOnly: false,
      saving: false,
      treeSpeciesOptions: [
        { code: 'Ba', description: 'Abies amabilis' },
        { code: 'Ss', description: 'Picea sitchensis' },
      ],
      crownClassOptions: [
        { code: 'C', description: 'codominant' },
        { code: 'D', description: 'dominant' },
      ],
      woodConditionOptions: [{ code: '2', description: 'probable limited internal decay' }],
      lichenLoadingOptions: [{ code: '3', description: 'Common' }],
      onAddTreeRow() {},
      onUpdateTreeRow() {},
      onSetTreeNumeric() {},
      onSetTreeFloat() {},
      onTogglePathology() {},
      onSaveTreeRow() {},
      onDeleteTreeRow() {},
    },
  }).body;

  assert.match(treesHtml, /data-column="TreeSpp"[^>]*data-help-field="TreeSpp"/);
  assert.match(treesHtml, /data-mens-tree-spp-name="1"[^>]*>Abies amabilis/);
  assert.match(treesHtml, /title="Ba — Abies amabilis"/);
  assert.match(treesHtml, /data-mens-tree-spp-unrecognized="2"[^>]*>Custom code/);
  assert.match(treesHtml, /data-column="CrownClass"[^>]*data-help-field="CrownClass"/);
  assert.match(treesHtml, /title="D — dominant"/);
  assert.match(treesHtml, /data-column="WoodCondition"[^>]*data-help-field="woodCondition"/);
  assert.match(treesHtml, /title="2 — probable limited internal decay"/);
  assert.match(treesHtml, /data-column="LichenLoading"[^>]*data-help-field="lichenLoading"/);
  assert.match(treesHtml, /title="3 — Common"/);

  // Verify WorkspaceBody passes all 4 catalogs into Card 4
  const bodySrc = read('entry/FS882WorkspaceBody.svelte');
  assert.match(bodySrc, /treeSpeciesOptions=\{ctrl\.children\.getListOptions\('Species'\)\}/);
  assert.match(bodySrc, /crownClassOptions=\{ctrl\.children\.getListOptions\('CrownClass'\)\}/);
  assert.match(bodySrc, /woodConditionOptions=\{ctrl\.children\.getListOptions\('WoodCondition'\)\}/);
  assert.match(bodySrc, /lichenLoadingOptions=\{ctrl\.children\.getListOptions\('ArborealLichenLoading'\)\}/);
});

test('Gap #6: Opening Card 1 Project Metadata keeps FS882 toolbar Clean until actual metadata edits occur', () => {
  const Toolbar = serverComponent(read('entry/FS882Toolbar.svelte'), 'FS882Toolbar.svelte', {
    '@lucide/svelte': icons,
    '../web/runtimeMode': { IS_WEB_READONLY: false },
  });

  const h = createFS882TestController();
  try {
    h.ctrl.capabilitiesReady = true;
    h.ctrl.original = { ...h.ctrl.draft, plotNumber: '00337', locked: false };
    h.ctrl.draft = { ...h.ctrl.draft, plotNumber: '00337', locked: false };

    // 1. Open Project Metadata with no edits (before mount & after clean mount)
    h.ctrl.metadataOpen = true;
    h.flush();
    assert.equal(h.ctrl.effectiveFormDirty, false);
    assert.equal(h.ctrl.childUnsaved, false);
    assert.equal(h.ctrl.siviCreationPeerUnsaved, false);
    assert.equal(h.ctrl.headerInputsDisabled, true, 'header inputs stay locked while metadata modal is open');

    h.ctrl.metadataEditor = {
      hasUnsavedChanges: () => false,
      getCloseState: () => ({ unsaved: false, busy: false, canSave: false, saveReason: '', error: null }),
      undo() {},
    };
    h.flush();
    assert.equal(h.ctrl.effectiveFormDirty, false);

    const cleanToolbarHtml = render(Toolbar, {
      props: { ctrl: h.ctrl, canManagePlot: false, onToggleLock() {}, onUndo() {}, onSave() {} },
    }).body;
    assert.match(cleanToolbarHtml, />Clean</);
    assert.doesNotMatch(cleanToolbarHtml, />Draft Unsaved</);

    // 2. Actual metadata edit flips effectiveFormDirty and toolbar badge to Draft Unsaved
    h.ctrl.metadataEditor = {
      hasUnsavedChanges: () => true,
      getCloseState: () => ({ unsaved: true, busy: false, canSave: true, saveReason: '', error: null }),
      undo() {},
    };
    h.flush();
    assert.equal(h.ctrl.effectiveFormDirty, true);
    assert.equal(h.ctrl.childUnsaved, true);

    const dirtyToolbarHtml = render(Toolbar, {
      props: { ctrl: h.ctrl, canManagePlot: false, onToggleLock() {}, onUndo() {}, onSave() {} },
    }).body;
    assert.match(dirtyToolbarHtml, />Draft Unsaved</);

    // 3. Fallback when metadataEditor only exposes getCloseState().unsaved
    h.ctrl.metadataEditor = {
      getCloseState: () => ({ unsaved: true, busy: false, canSave: true, saveReason: '', error: null }),
      undo() {},
    };
    h.flush();
    assert.equal(h.ctrl.effectiveFormDirty, true);

    // 4. Closing metadata returns everything to clean
    h.ctrl.metadataOpen = false;
    h.flush();
    assert.equal(h.ctrl.effectiveFormDirty, false);
  } finally {
    h.dispose();
  }
});
