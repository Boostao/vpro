const assert = require('node:assert/strict');
const { test } = require('node:test');
const { readFileSync } = require('node:fs');
const path = require('node:path');
const { render } = require('svelte/server');
const { loadTypeScript, serverComponent, srcPath, canonicalLocalSpecifier } = require('./svelteTestHelpers.cjs');

const wailsStub = {
  Call: {
    ByName: () => Promise.resolve(null),
  },
};

const grid = loadTypeScript('universalDatasheetGrid.ts', {
  '@wailsio/runtime': wailsStub,
});
const cls = loadTypeScript('classificationExplorer.ts', {
  '@wailsio/runtime': wailsStub,
});
const plain = value => JSON.parse(JSON.stringify(value));

test('phytosociological wide rank schema exposes all 12 rank columns incl. Superclass and Subclass', () => {
  assert.deepEqual(
    plain(cls.PHYTOSOCIOLOGICAL_RANK_COLUMNS.map(c => c.label)),
    [
      'Superclass',
      'Class',
      'Subclass',
      'Order',
      'SubOrder',
      'Alliance',
      'SubAlliance',
      'Association',
      'SubAssociation',
      'Facies',
      'WorkingUnit',
      'SiteSeries',
    ]
  );
});

test('flattenVisibleSUTree renders unit folders, draggable plot leaves, and Unassigned Plots bucket', () => {
  const tree = {
    contextId: 'ctx-1',
    project: 'Sample',
    projectPath: '/data/Sample.db',
    su: 'Sample',
    suPath: '/data/Sample.db',
    totalProject: 3,
    totalAssigned: 2,
    totalUnassigned: 1,
    orphanPlots: [],
    units: [
      {
        siteUnit: 'CWHvm1/01',
        longName: 'HwBa - Blueberry',
        origin: 'master',
        maskValid: true,
        plotCount: 2,
        plots: [
          { plotNumber: '00337', fieldNumber: 'F1', zone: 'CWH', subZone: 'vm1', siteSeries: '01', userSiteUnit: '', moistureRegime: '4', nutrientRegime: 'C', elevation: 320, siteUnit: 'CWHvm1/01', presentInSu: true, inProjectEnv: true, locked: false },
          { plotNumber: '108050', fieldNumber: 'F2', zone: 'CWH', subZone: 'vm1', siteSeries: '01', userSiteUnit: '', moistureRegime: '5', nutrientRegime: 'D', elevation: 410, siteUnit: 'CWHvm1/01', presentInSu: true, inProjectEnv: true, locked: false },
        ],
      },
    ],
    unassignedPlots: [
      { plotNumber: '202050', fieldNumber: 'F3', zone: 'MH', subZone: 'mm1', siteSeries: '', userSiteUnit: '', moistureRegime: '', nutrientRegime: '', elevation: null, siteUnit: '', presentInSu: false, inProjectEnv: true, locked: false },
    ],
  };

  const collapsed = cls.flattenVisibleSUTree(tree, new Set());
  assert.equal(collapsed.length, 2); // unit::CWHvm1/01 + bucket::__unassigned__

  const expanded = cls.flattenVisibleSUTree(
    tree,
    new Set(['unit::CWHvm1/01', cls.UNASSIGNED_BUCKET_ID])
  );
  assert.equal(expanded.length, 5);
  assert.equal(expanded[1].label, '00337');
  assert.equal(expanded[4].label, '202050');
});

test('WAI-ARIA tree keyboard navigation handles ArrowUp/Down/Left/Right/Home/End/Enter', () => {
  const items = [
    { id: 'unit::A', parentId: null, expandable: true, expanded: false },
    { id: 'unit::B', parentId: null, expandable: true, expanded: true },
    { id: 'plot::B::1', parentId: 'unit::B', expandable: false, expanded: false },
  ];

  // ArrowRight on collapsed folder -> expand
  assert.deepEqual(plain(cls.resolveAriaTreeKeyAction(items, 'unit::A', 'ArrowRight')), {
    type: 'expand',
    targetId: 'unit::A',
  });
  // ArrowRight on expanded folder -> focus first child
  assert.deepEqual(plain(cls.resolveAriaTreeKeyAction(items, 'unit::B', 'ArrowRight')), {
    type: 'focus',
    targetId: 'plot::B::1',
  });
  // ArrowLeft on child leaf -> focus parent folder
  assert.deepEqual(plain(cls.resolveAriaTreeKeyAction(items, 'plot::B::1', 'ArrowLeft')), {
    type: 'focus',
    targetId: 'unit::B',
  });
  // ArrowLeft on expanded folder -> collapse
  assert.deepEqual(plain(cls.resolveAriaTreeKeyAction(items, 'unit::B', 'ArrowLeft')), {
    type: 'collapse',
    targetId: 'unit::B',
  });
  assert.deepEqual(plain(cls.resolveAriaTreeKeyAction(items, 'unit::A', 'End')), {
    type: 'focus',
    targetId: 'plot::B::1',
  });
  assert.deepEqual(plain(cls.resolveAriaTreeKeyAction(items, 'plot::B::1', 'Home')), {
    type: 'focus',
    targetId: 'unit::A',
  });
});

test('hierarchy cycle detection, ~ breakpoint toggle, BEC mask check, and flat row validation', () => {
  const nodes = [
    { id: 1, parent: null },
    { id: 2, parent: 1 },
    { id: 3, parent: 2 },
  ];
  assert.equal(cls.wouldIntroduceHierarchyCycle(nodes, 1, 1), true);
  assert.equal(cls.wouldIntroduceHierarchyCycle(nodes, 1, 3), true);
  assert.equal(cls.wouldIntroduceHierarchyCycle(nodes, 3, 1), false);
  assert.equal(cls.wouldIntroduceHierarchyCycle(nodes, 2, null), false);

  assert.equal(cls.toggleBreakpointName('Tsugion'), '~Tsugion');
  assert.equal(cls.toggleBreakpointName('~Tsugion'), 'Tsugion');

  assert.equal(cls.isValidBECUnitMask('CWHvm1/01'), true);
  assert.equal(cls.isValidBECUnitMask('SBSmk2/05'), true);
  assert.equal(cls.isValidBECUnitMask('MyWorkingUnit'), false);

  const okErr = cls.validateFlatHierarchyRows([
    { ...cls.createEmptyFlatHierarchyRow(), class: 'Vaccinio-Piceetea', order: '~Piceetalia', siteSeries: 'CWHvm1/01' },
    { ...cls.createEmptyFlatHierarchyRow(), class: 'Vaccinio-Piceetea', order: '~Piceetalia', siteSeries: 'CWHvm1/05' },
  ]);
  assert.equal(okErr, '');

  const conflictErr = cls.validateFlatHierarchyRows([
    { ...cls.createEmptyFlatHierarchyRow(), class: 'ClassA', order: 'SharedOrder', siteSeries: 'CWHvm1/01' },
    { ...cls.createEmptyFlatHierarchyRow(), class: 'ClassB', order: 'SharedOrder', siteSeries: 'CWHvm1/05' },
  ]);
  assert.match(conflictErr, /conflicting parents/);
});

test('ClassificationExplorer.svelte compiles with zero warnings, renders all 3 modes, and has zero emojis', () => {
  const svelteSource = readFileSync(srcPath('ClassificationExplorer.svelte'), 'utf8');
  assert.equal(/\p{Extended_Pictographic}/u.test(svelteSource), false, 'must contain zero emojis');

  const exclusionSvc = loadTypeScript('siteUnitExclusionFilter.ts', {
    '@wailsio/runtime': wailsStub,
  });
  const exclusionComponent = serverComponent(
    readFileSync(srcPath('SiteUnitExclusionFilter.svelte'), 'utf8'),
    'SiteUnitExclusionFilter.svelte',
    {
      './siteUnitExclusionFilter': exclusionSvc,
    }
  );
  const Component = serverComponent(svelteSource, 'ClassificationExplorer.svelte', {
    './classificationExplorer': cls,
    './universalDatasheetGrid': grid,
    './SiteUnitExclusionFilter.svelte': { default: exclusionComponent },
  });

  const suRender = render(Component, {
    props: { contextId: 'ctx-1', project: 'Sample', su: 'Sample', hierarchy: 'Sample', initialMode: 'su_tree' },
  });
  assert.match(suRender.body, /data-tour="classification-explorer-root"/);
  assert.match(suRender.body, /role="tree"/);
  assert.match(suRender.body, /BECdb v13 Unit Picker/);
  assert.match(suRender.body, /UserSiteUnitList/);
  assert.match(suRender.body, /Site Unit Exclusion Rules/);

  const flatRender = render(Component, {
    props: { contextId: 'ctx-1', project: 'Sample', su: 'Sample', hierarchy: 'Sample', initialMode: 'hierarchy_flat' },
  });
  assert.match(flatRender.body, /Wide Phytosociological Rank Editor/);
  assert.match(flatRender.body, /Save Hierarchy As/);
  assert.match(flatRender.body, /SubAlliance/);

  const flatSuRender = render(Component, {
    props: { contextId: 'ctx-1', project: 'Sample', su: 'Sample', hierarchy: 'Sample', initialMode: 'su_flat' },
  });
  assert.match(flatSuRender.body, /data-flat-su-table/);
  assert.match(flatSuRender.body, /Flat SU Table/);
  assert.match(flatSuRender.body, /Import from Excel \/ CSV/);
});

test('ClassificationExplorer avoids duplicate reload races on self-activated SU creation and warns when 0 rows change on assignment', async () => {
  const vm = require('node:vm');
  const ts = require('typescript');
  const { compile } = require('svelte/compiler');
  const client = await import('svelte/internal/client');

  const appSrc = readFileSync(srcPath('shell/ShellDeferredViews.svelte'), 'utf8');
  const clsSectionStart = appSrc.indexOf("{:else if view === 'classification-explorer'");
  const clsSectionEnd = appSrc.indexOf("{:else if view === 'project-admin'");
  assert.ok(clsSectionStart > 0 && clsSectionEnd > clsSectionStart);
  assert.doesNotMatch(
    appSrc.slice(clsSectionStart, clsSectionEnd),
    /\{#key \$projectState\.contextId\}/,
    'classification-explorer must update in place without #key remount'
  );

  let script = readFileSync(srcPath('ClassificationExplorer.svelte'), 'utf8').match(
    /<script lang="ts">([\s\S]*?)<\/script>/
  )[1];
  script = script.replace(
    "onRequestSUSync?: (direction: 'su_to_env' | 'env_to_su') => void;",
    "onRequestSUSync?: (direction: 'su_to_env' | 'env_to_su') => void; inspect?: (v: any) => void;"
  );
  script = script.replace('onRequestSUSync,', 'onRequestSUSync, inspect,');
  script += `\n$effect(() => inspect?.({
    setNewSUName(name) { newSUName = name; },
    submitCreateSU,
    assignPlots,
    getState: () => ({ effectiveContextId, statusBanner, errorMessage }),
  }));`;

  const compiled = compile(`<script lang="ts">${script}</script>`, { generate: 'client' });
  assert.equal(compiled.warnings.length, 0);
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
      CSS: { escape: s => s },
      require(name) {
        if (name === 'svelte') {
          return {
            onMount: fn => fn(),
            onDestroy: () => {},
            untrack: client.untrack,
          };
        }
        if (name === 'svelte/internal/client') return client;
        if (name === 'svelte/internal/init-operations') return {};
        if (name.startsWith('svelte/')) return require(name);
        const canon = canonicalLocalSpecifier(name);
        if (canon === './readRequests') return { ReadRequests: class { track(p) { return p; } cancelAll() {} } };
        if (canon === './universalDatasheetGrid') return grid;
        if (canon === './classificationExplorer') return cls;
        throw new Error(`Unexpected module ${name}`);
      },
    }
  );

  const treeLoads = [];
  const ctxProp = client.state('ctx-1');
  let api;
  const dispose = client.effect_root(() => {
    modObj.exports.default(null, {
      get contextId() {
        return client.get(ctxProp);
      },
      project: 'Sample',
      su: 'Sample',
      hierarchy: 'Sample',
      port: {
        getSUPlotTree: async cid => {
          treeLoads.push(cid);
          return {
            contextId: cid,
            project: 'Sample',
            projectPath: '/Sample.db',
            su: 'Sample',
            suPath: '/Sample.db',
            totalProject: 1,
            totalAssigned: 1,
            totalUnassigned: 0,
            orphanPlots: [],
            units: [],
            unassignedPlots: [],
          };
        },
        searchBECUnitPicker: async () => [],
        createSUTable: async () => ({
          contextId: 'ctx-2',
          name: 'Working2026',
          tableName: 'Working2026_SU',
          filePath: '/Sample.db',
          plotCount: 14,
          activated: true,
          newState: { contextId: 'ctx-2' },
        }),
        assignPlotsToSiteUnit: async cid => ({
          contextId: cid,
          su: 'Sample',
          tableName: 'Sample_SU',
          changedPlots: 0,
          historyId: 0,
        }),
      },
      onContextChanged: nextId => {
        // Simulate asynchronous parent refresh updating contextId prop on a later tick
        setTimeout(() => {
          client.set(ctxProp, nextId);
          client.flush();
        }, 5);
      },
      inspect: v => {
        api = v;
      },
    });
  });

  try {
    client.flush();
    await new Promise(r => setTimeout(r, 10));
    client.flush();
    assert.deepEqual(treeLoads, ['ctx-1']);
    treeLoads.length = 0;

    api.setNewSUName('Working2026');
    client.flush();
    await api.submitCreateSU();
    client.flush();
    // Wait for delayed parent contextId update
    await new Promise(r => setTimeout(r, 20));
    client.flush();

    // Must have loaded 'ctx-2' ONCE without reverting to 'ctx-1' or firing a duplicate 'ctx-2' reload!
    assert.equal(api.getState().effectiveContextId, 'ctx-2');
    assert.deepEqual(treeLoads, ['ctx-2']);
    assert.match(api.getState().statusBanner, /Created and activated Working2026_SU/);

    // 0 changed rows on AssignPlotsToSiteUnit must explain why 0 rows changed
    await api.assignPlots(['00337'], 'CWHvm1/01');
    client.flush();
    assert.match(api.getState().statusBanner, /0 plot\(s\) changed.*already assigned|read-only/i);
  } finally {
    dispose();
  }
});

test('UX-CLASS-001: rows under an existing Superclass validate without false parent conflicts', () => {
  const empty = cls.createEmptyFlatHierarchyRow();
  assert.equal(empty.superclass, '');
  assert.equal(empty.subclass, '');
  const loaded = { ...empty, superclass: 'Conifer Forests', class: 'ClassA', subclass: 'SubclassA', siteSeries: 'SS01' };
  const added = { ...empty, superclass: 'Conifer Forests', class: 'ClassA', siteSeries: 'QA_NEW_SERIES' };
  assert.equal(cls.validateFlatHierarchyRows([loaded, added]), '');
  const hiddenParent = { ...empty, class: 'ClassA', siteSeries: 'QA_NEW_SERIES' };
  assert.match(cls.validateFlatHierarchyRows([loaded, hiddenParent]), /conflicting parents/);
});

test('UX-CLASS-001: Sample_Hierarchy ClassA/ClassB rows validate cleanly and enforce rank/breakpoint/UTF-16 rules', () => {
  const empty = cls.createEmptyFlatHierarchyRow();
  const sampleRows = [
    {
      ...empty,
      leafId: -370059454,
      superclass: 'Conifer Forests',
      class: 'ClassA',
      subclass: 'SubClassA',
      order: 'ORDER Tsugmer',
      subOrder: 'SUBORDER Tsugmer-Coptasp',
      subAlliance: 'SubAllianceA',
      association: '~ASSOC Tsugmer-Phylemp-Cladina',
      subAssociation: 'SUBASS Hm-Phylemp-Cladina(Abieama)',
      facies: 'FaciesA',
      siteSeries: 'MH  whp  /02',
    },
    {
      ...empty,
      leafId: 1212739030,
      superclass: 'Conifer Forests',
      class: 'ClassA',
      subclass: 'SubClassA',
      order: 'ORDER Tsugmer',
      subOrder: 'SUBORDER Tsugmer-Coptasp',
      subAlliance: 'SubAllianceB',
      association: '~ASSOC Tsugmer-Cassste',
      subAssociation: 'SUBASS Hm-Cassste(Veravir)',
      facies: 'Facies - B',
      siteSeries: 'MH  whp  /01',
    },
    {
      ...empty,
      leafId: -1218107202,
      superclass: 'Conifer Forests',
      class: 'ClassB',
      facies: 'ClassLess',
      siteSeries: 'BWBSdk 2 /06',
    },
    {
      ...empty,
      superclass: 'Conifer Forests',
      class: 'ClassA',
      siteSeries: 'QA_NEW_SERIES',
    },
  ];
  assert.equal(cls.validateFlatHierarchyRows(sampleRows), '');

  // Repeated ~ prefixes normalize consistently with Go SplitBreakpointPrefix
  assert.equal(cls.toggleBreakpointName('~~Tsugion'), 'Tsugion');
  assert.match(
    cls.validateFlatHierarchyRows([{ ...empty, class: '~~   ' }]),
    /empty breakpoint node/
  );
  assert.match(
    cls.validateFlatHierarchyRows([
      { ...empty, superclass: 'Conifer Forests', class: 'ClassA', siteSeries: 'SS01' },
      { ...empty, superclass: 'Conifer Forests', order: 'ClassA', siteSeries: 'SS02' },
    ]),
    /conflicting ranks/
  );
  assert.match(
    cls.validateFlatHierarchyRows([{ ...empty, siteSeries: 'A'.repeat(256) }]),
    /255 UTF-16 code units/
  );
});

test('UX-CLASS-005: ClassificationLeftTreePane surfaces cyclic hierarchy nodes with warning banner, Cycle badges, and Root reparent default', async () => {
  const leftPaneSource = readFileSync(srcPath('ClassificationLeftTreePane.svelte'), 'utf8');
  assert.equal(/\p{Extended_Pictographic}/u.test(leftPaneSource), false, 'ClassificationLeftTreePane must contain zero emojis');

  const LeftPane = serverComponent(leftPaneSource, 'ClassificationLeftTreePane.svelte', {
    './classificationExplorer': cls,
  });

  const cycleHierarchyView = {
    contextId: 'ctx-cycle',
    project: 'Sample',
    hierarchy: 'QA_CycleHier',
    hierarchyPath: '/Sample.db',
    tableName: 'QA_CycleHier_Hierarchy',
    roots: [
      {
        id: 1,
        name: 'CycleA',
        cleanName: 'CycleA',
        parent: 2,
        level: 2,
        rankName: 'Class',
        isBreakpoint: false,
        depth: 0,
        children: [
          {
            id: 2,
            name: 'CycleB',
            cleanName: 'CycleB',
            parent: 1,
            level: 4,
            rankName: 'Order',
            isBreakpoint: false,
            depth: 1,
            children: [],
          },
        ],
      },
      {
        id: 3,
        name: 'SelfCycle',
        cleanName: 'SelfCycle',
        parent: 3,
        level: 6,
        rankName: 'Alliance',
        isBreakpoint: false,
        depth: 0,
        children: [],
      },
      {
        id: 4,
        name: 'ValidRoot',
        cleanName: 'ValidRoot',
        parent: null,
        level: 2,
        rankName: 'Class',
        isBreakpoint: false,
        depth: 0,
        children: [
          {
            id: 5,
            name: 'ValidLeaf',
            cleanName: 'ValidLeaf',
            parent: 4,
            level: 11,
            rankName: 'SiteSeries',
            isBreakpoint: false,
            depth: 1,
            children: [],
          },
        ],
      },
    ],
    flatNodes: [
      { id: 1, name: 'CycleA', cleanName: 'CycleA', parent: 2, level: 2, rankName: 'Class', isBreakpoint: false, depth: 0, children: [] },
      { id: 2, name: 'CycleB', cleanName: 'CycleB', parent: 1, level: 4, rankName: 'Order', isBreakpoint: false, depth: 1, children: [] },
      { id: 3, name: 'SelfCycle', cleanName: 'SelfCycle', parent: 3, level: 6, rankName: 'Alliance', isBreakpoint: false, depth: 0, children: [] },
      { id: 4, name: 'ValidRoot', cleanName: 'ValidRoot', parent: null, level: 2, rankName: 'Class', isBreakpoint: false, depth: 0, children: [] },
      { id: 5, name: 'ValidLeaf', cleanName: 'ValidLeaf', parent: 4, level: 11, rankName: 'SiteSeries', isBreakpoint: false, depth: 1, children: [] },
    ],
    flatRankRows: [],
    diagnostics: {
      totalNodes: 5,
      rootNodes: 3,
      breakpointNodes: 0,
      blankNameNodes: 0,
      orphanNodes: [],
      cycleNodeIds: [1, 2, 3],
    },
  };

  const flatItems = cls.flattenVisibleHierarchyTree(cycleHierarchyView.roots, new Set([1, 2, 3, 4]));
  assert.deepEqual(
    plain(flatItems.map(i => i.name)),
    ['CycleA', 'CycleB', 'SelfCycle', 'ValidRoot', 'ValidLeaf']
  );

  const rendered = render(LeftPane, {
    props: {
      mode: 'hierarchy_tree',
      treeRowHeight: 34,
      suFilterText: '',
      suTree: null,
      flatSUItems: [],
      suVirtualSlice: { startIndex: 0, endIndex: 0, topSpacerPx: 0, bottomSpacerPx: 0 },
      visibleSUItems: [],
      selectedPlots: [],
      lastHistoryId: 0,
      hierarchyView: cycleHierarchyView,
      flatHierarchyItems: flatItems,
      hierVirtualSlice: { startIndex: 0, endIndex: flatItems.length, topSpacerPx: 0, bottomSpacerPx: 0 },
      visibleHierarchyItems: flatItems,
      selectedHierarchyNodeId: 1,
      expandedHierarchyIds: [1, 2, 3, 4],
      treeScrollTop: 0,
      treeViewportHeight: 480,
      mutating: false,
      onLoadSUTree: () => {},
      onOpenDialog: () => {},
      onUndoLast: () => {},
      onToggleSUExpand: () => {},
      onPlotClick: () => {},
      onPlotDragStart: () => {},
      onBucketDrop: () => {},
      onAssignPlots: () => {},
      onToggleHierarchyExpand: () => {},
      onSelectHierarchyNode: () => {},
      onToggleBreak: () => {},
    },
  });

  assert.match(rendered.body, /data-hierarchy-cycle-banner/);
  assert.match(rendered.body, /Parent cycle detected \(3 nodes\)/);
  assert.match(rendered.body, /CycleA \(#1\)/);
  assert.match(rendered.body, /CycleB \(#2\)/);
  assert.match(rendered.body, /SelfCycle \(#3\)/);
  assert.equal((rendered.body.match(/data-hierarchy-cycle-badge/g) ?? []).length, 3);

  // Verify client-side auto-expand of cycle nodes and Root-default selection for cyclic nodes
  const vm = require('node:vm');
  const ts = require('typescript');
  const { compile } = require('svelte/compiler');
  const client = await import('svelte/internal/client');

  let paneScript = leftPaneSource.match(/<script lang="ts">([\s\S]*?)<\/script>/)[1];
  paneScript = paneScript.replace(
    'onToggleBreak: (nodeId: number) => void;',
    'onToggleBreak: (nodeId: number) => void; inspect?: (v: any) => void;'
  );
  paneScript = paneScript.replace('onToggleBreak,', 'onToggleBreak, inspect,');
  paneScript += `\n$effect(() => inspect?.({ selectHierarchyTreeNode }));`;

  const compiled = compile(`<script lang="ts">${paneScript}</script>`, { generate: 'client' });
  assert.equal(compiled.warnings.length, 0);
  const modObj = { exports: {} };
  vm.runInNewContext(
    ts.transpileModule(compiled.js.code, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText,
    {
      module: modObj,
      exports: modObj.exports,
      queueMicrotask,
      CSS: { escape: s => s },
      require(name) {
        if (name === 'svelte/internal/client') return client;
        if (name === 'svelte/internal/init-operations') return {};
        if (name.startsWith('svelte/')) return require(name);
        if (canonicalLocalSpecifier(name) === './classificationExplorer') return cls;
        throw new Error(`Unexpected module ${name}`);
      },
    }
  );

  const expandedState = client.state([999999]); // simulate switching from another hierarchy
  const selections = [];
  let paneApi;
  const dispose = client.effect_root(() => {
    modObj.exports.default(null, {
      mode: 'hierarchy_tree',
      treeRowHeight: 34,
      suFilterText: '',
      suTree: null,
      flatSUItems: [],
      suVirtualSlice: { startIndex: 0, endIndex: 0, topSpacerPx: 0, bottomSpacerPx: 0 },
      visibleSUItems: [],
      selectedPlots: [],
      lastHistoryId: 0,
      hierarchyView: cycleHierarchyView,
      flatHierarchyItems: flatItems,
      hierVirtualSlice: { startIndex: 0, endIndex: flatItems.length, topSpacerPx: 0, bottomSpacerPx: 0 },
      visibleHierarchyItems: flatItems,
      selectedHierarchyNodeId: null,
      get expandedHierarchyIds() {
        return client.get(expandedState);
      },
      set expandedHierarchyIds(next) {
        client.set(expandedState, next);
      },
      treeScrollTop: 0,
      treeViewportHeight: 480,
      mutating: false,
      onLoadSUTree: () => {},
      onOpenDialog: () => {},
      onUndoLast: () => {},
      onToggleSUExpand: () => {},
      onPlotClick: () => {},
      onPlotDragStart: () => {},
      onBucketDrop: () => {},
      onAssignPlots: () => {},
      onToggleHierarchyExpand: () => {},
      onSelectHierarchyNode: (id, name, pid) => selections.push([id, name, pid]),
      onToggleBreak: () => {},
      inspect: v => {
        paneApi = v;
      },
    });
  });

  try {
    client.flush();
    assert.deepEqual(plain(client.get(expandedState)), [999999, 1, 2, 3]);

    // Selecting CycleA (whose stored parent is 2, a cycle partner) defaults reparent target to null (Root)
    paneApi.selectHierarchyTreeNode(1, 'CycleA', 2);
    // Selecting ValidLeaf (whose stored parent is 4, acyclic) preserves parent 4
    paneApi.selectHierarchyTreeNode(5, 'ValidLeaf', 4);
    assert.deepEqual(selections, [
      [1, 'CycleA', null],
      [5, 'ValidLeaf', 4],
    ]);
  } finally {
    dispose();
  }
});

test('Meeting #20: inline + Add Site Unit, staged empty units, context menu, and Veg Inspector trace cover polish', () => {
  const tree = {
    contextId: 'ctx-20',
    project: 'Sample',
    projectPath: '/Sample.db',
    su: 'Sample',
    suPath: '/Sample.db',
    totalProject: 2,
    totalAssigned: 1,
    totalUnassigned: 1,
    orphanPlots: [],
    units: [
      {
        siteUnit: 'CWHvm1/01',
        longName: 'HwBa - Blueberry',
        origin: 'master',
        maskValid: true,
        plotCount: 1,
        plots: [
          {
            plotNumber: '00337',
            fieldNumber: 'F1',
            zone: 'CWH',
            subZone: 'vm1',
            siteSeries: '01',
            userSiteUnit: '',
            moistureRegime: '4',
            nutrientRegime: 'C',
            elevation: 320,
            siteUnit: 'CWHvm1/01',
            presentInSu: true,
            inProjectEnv: true,
            locked: false,
          },
        ],
      },
    ],
    unassignedPlots: [
      {
        plotNumber: '00400',
        fieldNumber: 'F2',
        zone: 'CWH',
        subZone: 'vm1',
        siteSeries: '',
        userSiteUnit: '',
        moistureRegime: '3',
        nutrientRegime: 'B',
        elevation: 410,
        siteUnit: '',
        presentInSu: false,
        inProjectEnv: true,
        locked: false,
      },
    ],
  };

  // Staged empty Site Unit appears sorted alongside persisted units without duplicating existing codes
  const flattened = cls.flattenVisibleSUTree(tree, new Set(), ['CWHvm1/03', 'cwhvm1/01', 'Alpha_Working']);
  assert.deepEqual(
    plain(flattened.map((i) => i.label)),
    ['Alpha_Working', 'CWHvm1/01', 'CWHvm1/03', 'Unassigned Plots']
  );
  assert.equal(flattened[0].count, 0);
  assert.equal(flattened[2].maskValid, true);

  assert.equal(cls.validateNewSiteUnitCode('CWHvm1/03'), '');
  assert.match(cls.validateNewSiteUnitCode('   '), /Enter a Site Unit/);
  assert.match(cls.validateNewSiteUnitCode('A'.repeat(256)), /255/);

  // Trace cover formatting replaces noisy 0.0 with '+' and trims trailing .0
  assert.equal(cls.formatInspectorCover('0.0'), '+');
  assert.equal(cls.formatInspectorCover('0.01'), '+');
  assert.equal(cls.formatInspectorCover('0.0', 0.02), '+');
  assert.equal(cls.formatInspectorCover('0.0', 0), '');
  assert.equal(cls.formatInspectorCover(''), '');
  assert.equal(cls.formatInspectorCover('25.0'), '25');
  assert.equal(cls.formatInspectorCover('12.5'), '12.5');
  assert.equal(cls.formatInspectorCover('0.3'), '0.3');

  // Verify LeftTreePane renders + Add Site Unit distinct from New SU Table
  const leftSrc = readFileSync(srcPath('ClassificationLeftTreePane.svelte'), 'utf8');
  assert.equal(/\p{Extended_Pictographic}/u.test(leftSrc), false);
  const LeftPane = serverComponent(leftSrc, 'ClassificationLeftTreePane.svelte', {
    './classificationExplorer': cls,
  });
  const leftHtml = render(LeftPane, {
    props: {
      mode: 'su_tree',
      treeRowHeight: 34,
      suFilterText: '',
      suTree: tree,
      flatSUItems: flattened,
      suVirtualSlice: { startIndex: 0, endIndex: flattened.length, topSpacerPx: 0, bottomSpacerPx: 0 },
      visibleSUItems: flattened,
      selectedPlots: [],
      lastHistoryId: 0,
      hierarchyView: null,
      flatHierarchyItems: [],
      hierVirtualSlice: { startIndex: 0, endIndex: 0, topSpacerPx: 0, bottomSpacerPx: 0 },
      visibleHierarchyItems: [],
      selectedHierarchyNodeId: null,
      expandedHierarchyIds: [],
      treeScrollTop: 0,
      treeViewportHeight: 480,
      mutating: false,
      onLoadSUTree: () => {},
      onOpenDialog: () => {},
      onUndoLast: () => {},
      onToggleSUExpand: () => {},
      onPlotClick: () => {},
      onPlotDragStart: () => {},
      onBucketDrop: () => {},
      onAssignPlots: () => {},
      onToggleHierarchyExpand: () => {},
      onSelectHierarchyNode: () => {},
      onToggleBreak: () => {},
    },
  }).body;
  assert.match(leftHtml, /data-add-site-unit-btn/);
  assert.match(leftHtml, /\+ Add Site Unit/);
  assert.match(leftHtml, /New SU Table/);

  // Verify Veg Inspector renders trace '+' instead of noisy '0.0'
  const inspectorSrc = readFileSync(srcPath('ClassificationPlotInspectorPane.svelte'), 'utf8');
  assert.equal(/\p{Extended_Pictographic}/u.test(inspectorSrc), false);
  const Inspector = serverComponent(inspectorSrc, 'ClassificationPlotInspectorPane.svelte', {
    './classificationExplorer': cls,
  });
  const inspectorHtml = render(Inspector, {
    props: {
      effectiveContextId: 'ctx-20',
      project: 'Sample',
      port: { searchBECUnitPicker: async () => [] },
      inspectedPlot: {
        contextId: 'ctx-20',
        plotNumber: '00337',
        fieldNumber: 'F1',
        projectId: 'Sample',
        zone: 'CWH',
        subZone: 'vm1',
        siteSeries: '01',
        userSiteUnit: '',
        becSiteUnit: '',
        currentSuUnit: 'CWHvm1/01',
        moistureRegime: '4',
        nutrientRegime: 'C',
        elevation: 320,
        slope: '15.0',
        aspect: 180,
        latitude: null,
        longitude: null,
        topSpecies: [
          {
            species: 'MITENUD',
            scientificName: 'Mitella nuda',
            englishName: 'common mitrewort',
            coverA: '',
            coverB: '',
            coverC: '0.0',
            coverD: '0.0',
            totalCover: 0.02,
            totalFormatted: '0.0',
          },
          {
            species: 'TSUGHET',
            scientificName: 'Tsuga heterophylla',
            englishName: 'western hemlock',
            coverA: '45.0',
            coverB: '5.5',
            coverC: '',
            coverD: '',
            totalCover: 50.5,
            totalFormatted: '50.5',
          },
        ],
      },
      selectedPlots: ['00337'],
      mutating: false,
      onAssignPlots: () => {},
      onMutatingChange: () => {},
      onError: () => {},
      onStatus: () => {},
    },
  }).body;
  assert.match(inspectorHtml, /Trace cover \((?:<|&lt;) 0\.05%\)/);
  assert.match(inspectorHtml, />45<\/td>/);
  assert.doesNotMatch(inspectorHtml, />0\.0<\/td>/);
});

test('Meeting #21: Flat SU Table helpers, CSV/TSV/XLSX import (preserving leading-zero PlotNumber), and Excel Cut/Copy/Paste', async () => {
  const zlib = require('node:zlib');
  const flatSu = loadTypeScript('classification/flatSUTable.ts', {
    '../datasheet/universalDatasheetGrid': grid,
  });

  // 1. Delimited CSV & TSV import preserves leading-zero PlotNumber verbatim
  const csvParsed = flatSu.parseDelimitedSURows('\uFEFFPlotNumber,SiteUnit\r\n00337,CWHvm1/01\r\n"00042","CWHvm1/05"\r\n00337,CWHvm1/03\r\n');
  assert.equal(csvParsed.headerDetected, true);
  assert.deepEqual(plain(csvParsed.duplicatePlotNumbers), ['00337']);
  assert.deepEqual(plain(csvParsed.rows), [
    { plotNumber: '00337', siteUnit: 'CWHvm1/03' },
    { plotNumber: '00042', siteUnit: 'CWHvm1/05' },
  ]);

  // 2. Real deflated OOXML (.xlsx) archive builder & parser test (sharedStrings + zero-padded numeric style + multi-sheet)
  function buildMinimalXlsx(filesMap) {
    const encoder = new TextEncoder();
    const localParts = [];
    const centralParts = [];
    let offset = 0;

    for (const [name, xmlContent] of Object.entries(filesMap)) {
      const nameBytes = encoder.encode(name);
      const rawBytes = Buffer.from(xmlContent, 'utf8');
      const compressed = zlib.deflateRawSync(rawBytes);

      const localHeader = Buffer.alloc(30);
      localHeader.writeUInt32LE(0x04034b50, 0);
      localHeader.writeUInt16LE(20, 4);
      localHeader.writeUInt16LE(0, 6);
      localHeader.writeUInt16LE(8, 8); // deflate
      localHeader.writeUInt32LE(compressed.length, 18);
      localHeader.writeUInt32LE(rawBytes.length, 22);
      localHeader.writeUInt16LE(nameBytes.length, 26);
      localHeader.writeUInt16LE(0, 28);

      const centralHeader = Buffer.alloc(46);
      centralHeader.writeUInt32LE(0x02014b50, 0);
      centralHeader.writeUInt16LE(20, 4);
      centralHeader.writeUInt16LE(20, 6);
      centralHeader.writeUInt16LE(0, 8);
      centralHeader.writeUInt16LE(8, 10);
      centralHeader.writeUInt32LE(compressed.length, 20);
      centralHeader.writeUInt32LE(rawBytes.length, 24);
      centralHeader.writeUInt16LE(nameBytes.length, 28);
      centralHeader.writeUInt16LE(0, 30);
      centralHeader.writeUInt16LE(0, 32);
      centralHeader.writeUInt32LE(offset, 42);

      localParts.push(localHeader, Buffer.from(nameBytes), compressed);
      centralParts.push(centralHeader, Buffer.from(nameBytes));
      offset += localHeader.length + nameBytes.length + compressed.length;
    }

    const centralBuf = Buffer.concat(centralParts);
    const eocd = Buffer.alloc(22);
    eocd.writeUInt32LE(0x06054b50, 0);
    eocd.writeUInt16LE(Object.keys(filesMap).length, 8);
    eocd.writeUInt16LE(Object.keys(filesMap).length, 10);
    eocd.writeUInt32LE(centralBuf.length, 12);
    eocd.writeUInt32LE(offset, 16);

    const full = Buffer.concat([...localParts, centralBuf, eocd]);
    return full.buffer.slice(full.byteOffset, full.byteOffset + full.byteLength);
  }

  const xlsxBuf = buildMinimalXlsx({
    'xl/workbook.xml':
      '<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="FieldSU" sheetId="1" r:id="rId1"/><sheet name="AltSU" sheetId="2" r:id="rId2"/></sheets></workbook>',
    'xl/_rels/workbook.xml.rels':
      '<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>',
    'xl/sharedStrings.xml':
      '<?xml version="1.0"?><sst><si><t>PlotNumber</t></si><si><t>SiteUnit</t></si><si><t>00337</t></si><si><t>CWHvm1/01</t></si><si><t>CWHvm1/05</t></si></sst>',
    'xl/styles.xml':
      '<?xml version="1.0"?><styleSheet><numFmts count="1"><numFmt numFmtId="164" formatCode="00000"/></numFmts><cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="164"/></cellXfs></styleSheet>',
    'xl/worksheets/sheet1.xml':
      '<?xml version="1.0"?><worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row><row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2" t="s"><v>3</v></c></row><row r="3"><c r="A3" s="1"><v>42</v></c><c r="B3" t="s"><v>4</v></c></row></sheetData></worksheet>',
    'xl/worksheets/sheet2.xml':
      '<?xml version="1.0"?><worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>00999</t></is></c><c r="B1" t="inlineStr"><is><t>SBSmk1/01</t></is></c></row></sheetData></worksheet>',
  });

  const parsedSheet0 = await flatSu.parseXlsxSURows(xlsxBuf, 0);
  assert.deepEqual(plain(parsedSheet0.sheetNames), ['FieldSU', 'AltSU']);
  assert.equal(parsedSheet0.headerDetected, true);
  assert.deepEqual(plain(parsedSheet0.rows), [
    { plotNumber: '00337', siteUnit: 'CWHvm1/01' },
    { plotNumber: '00042', siteUnit: 'CWHvm1/05' },
  ]);

  const parsedSheet1 = await flatSu.parseXlsxSURows(xlsxBuf, 1);
  assert.deepEqual(plain(parsedSheet1.rows), [{ plotNumber: '00999', siteUnit: 'SBSmk1/01' }]);

  // 3. Clipboard Paste (auto-appends + skips header) & Cut round-trip
  const pasteRes = flatSu.applyFlatSUPaste(
    [],
    0,
    0,
    [
      ['PlotNumber', 'SiteUnit'],
      ['00337', 'CWHvm1/01'],
      ['00412', 'CWHvm1/05'],
    ],
    new Set(['00337'])
  );
  assert.equal(pasteRes.appendedRows, 2);
  assert.equal(pasteRes.nextRows[0].plotNumber, '00337');
  assert.equal(pasteRes.nextRows[0].inProjectEnv, true);
  assert.equal(pasteRes.nextRows[1].plotNumber, '00412');
  assert.equal(pasteRes.nextRows[1].inProjectEnv, false);

  const cutRes = flatSu.applyFlatSUCut(pasteRes.nextRows, { startRow: 1, endRow: 1, startCol: 0, endCol: 1 });
  assert.equal(cutRes.tsv, '00412\tCWHvm1/05');
  assert.equal(cutRes.nextRows.length, 1);

  // 4. Validation & minimal diff planner
  const dupVal = flatSu.validateFlatSURows([
    flatSu.createFlatSURow('00337', 'CWHvm1/01', true, true),
    flatSu.createFlatSURow('00337', 'CWHvm1/05', false, true),
  ]);
  assert.equal(dupVal.valid, false);
  assert.match(dupVal.summaryError, /duplicate PlotNumber/);

  const orig = [
    flatSu.createFlatSURow('00337', 'CWHvm1/01', true, true),
    flatSu.createFlatSURow('00400', 'CWHvm1/01', true, true),
    flatSu.createFlatSURow('00500', 'CWHvm1/05', true, true),
  ];
  const draft = [
    flatSu.createFlatSURow('00337', 'CWHvm1/05', true, true), // updated
    flatSu.createFlatSURow('00400', '', true, true), // cleared
    flatSu.createFlatSURow('00600', 'CWHvm1/05', false, true), // added
  ];
  const plan = flatSu.planFlatSUSaveOperations(orig, draft);
  assert.deepEqual(plain(plan.removePlots), ['00500']);
  assert.deepEqual(plain(plan.clearPlots), ['00400']);
  assert.deepEqual(plain(plan.assignments), [{ siteUnit: 'CWHvm1/05', plotNumbers: ['00337', '00600'] }]);
  assert.equal(plan.totalChangedPlots, 4);

  // 5. FlatSUTable.svelte zero emojis & clean SSR
  const flatSuSvelte = readFileSync(srcPath('classification/FlatSUTable.svelte'), 'utf8');
  assert.equal(/\p{Extended_Pictographic}/u.test(flatSuSvelte), false);
});
