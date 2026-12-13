import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const frontendDir = path.resolve(__dirname, '..');
const bindingsDir = path.join(frontendDir, 'bindings', 'github.com', 'boostao', 'vpro', 'app');
const siviLayoutPath = path.resolve(frontendDir, '..', 'resources', 'fs1333-sivi-layout.json');
const helpBundlePath = path.resolve(frontendDir, '..', 'resources', 'help_bundle.json');

const SCREENSHOT_DIR = (process.env.VPRO_E2E_SCREENSHOT_DIR || '').trim();
const OPTC_SHOT_DIR = (process.env.VPRO_OPTC_SHOT_DIR || '').trim();

/**
 * Dynamically extracts Wails v3 numeric RPC IDs -> "Service.Method" from the generated
 * TypeScript bindings so the Desktop E2E mock stays strictly in sync with Go bindings.
 */
function loadWailsRpcIdMap() {
  const indexText = fs.readFileSync(path.join(bindingsDir, 'index.ts'), 'utf8');
  const serviceImportRe = /import \* as (\w+) from "\.\/(\w+)\.js";/g;
  const methodRe =
    /export function (\w+)\([^)]*\):\s*\$CancellablePromise<[\s\S]*?>\s*\{\s*return \$Call\.ByID\((\d+)/g;

  const idToName = {};
  let svcMatch;
  while ((svcMatch = serviceImportRe.exec(indexText)) !== null) {
    const [, serviceName, moduleStem] = svcMatch;
    const svcFile = path.join(bindingsDir, `${moduleStem}.ts`);
    if (!fs.existsSync(svcFile)) continue;
    const src = fs.readFileSync(svcFile, 'utf8');
    let fnMatch;
    while ((fnMatch = methodRe.exec(src)) !== null) {
      const [, methodName, rawId] = fnMatch;
      idToName[rawId] = `${serviceName}.${methodName}`;
    }
  }
  if (Object.keys(idToName).length < 50) {
    throw new Error(`Expected >= 50 Wails RPC bindings in ${bindingsDir}, found ${Object.keys(idToName).length}`);
  }
  return idToName;
}

function loadSiviBoundFields() {
  const layout = JSON.parse(fs.readFileSync(siviLayoutPath, 'utf8'));
  return layout.forms[0].fields
    .filter((f) => Boolean(f.binding))
    .map((f) => ({ controlId: f.controlId, binding: f.binding }));
}

const RPC_ID_MAP = loadWailsRpcIdMap();
const SIVI_BOUND_FIELDS = loadSiviBoundFields();
const HELP_BUNDLE = JSON.parse(fs.readFileSync(helpBundlePath, 'utf8'));

function isLoopbackUrl(rawUrl) {
  try {
    const parsed = new URL(rawUrl);
    return (
      parsed.protocol === 'data:' ||
      parsed.protocol === 'blob:' ||
      parsed.hostname === '127.0.0.1' ||
      parsed.hostname === 'localhost' ||
      parsed.hostname === '[::1]'
    );
  } catch {
    return true;
  }
}

async function maybeCaptureScreenshot(page, filename) {
  if (!SCREENSHOT_DIR) return;
  fs.mkdirSync(SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({
    path: path.join(SCREENSHOT_DIR, filename),
    fullPage: false,
  });
}

async function maybeCaptureOptcScreenshot(page, filename) {
  if (!OPTC_SHOT_DIR) return;
  fs.mkdirSync(OPTC_SHOT_DIR, { recursive: true });
  const closeBtns = page.locator('[data-notification-toast-host] .vpro-toast-close');
  while ((await closeBtns.count()) > 0) {
    await closeBtns.first().click();
  }
  await page.screenshot({
    path: path.join(OPTC_SHOT_DIR, filename),
    fullPage: false,
  });
}

function attachRuntimeWatchers(page) {
  const pageErrors = [];
  const consoleErrors = [];
  const localHttpErrors = [];

  page.on('pageerror', (err) => {
    pageErrors.push(err instanceof Error ? `${err.name}: ${err.message} | ${err.stack}` : String(err));
  });

  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      consoleErrors.push(msg.text());
    }
  });

  page.on('response', (resp) => {
    const url = resp.url();
    if (!isLoopbackUrl(url)) return;
    const status = resp.status();
    if (status >= 400 && !url.includes('/wails/runtime')) {
      localHttpErrors.push(`${status} ${resp.request().method()} ${url}`);
    }
  });

  return {
    async assertClean(contextLabel) {
      const unhandled = await page.evaluate(() => window.__VPRO_E2E_MOCK__?.unhandledCalls ?? []);
      expect(pageErrors, `Uncaught pageerror(s) during ${contextLabel}`).toEqual([]);
      expect(localHttpErrors, `Unexpected local HTTP error(s) during ${contextLabel}`).toEqual([]);
      expect(consoleErrors, `Unexpected console.error(s) during ${contextLabel}`).toEqual([]);
      expect(unhandled, `Unhandled Wails RPC call(s) during ${contextLabel}`).toEqual([]);
    },
  };
}

/**
 * Installs a stateful Wails v3 RPC mock via page.addInitScript so the real compiled
 * Desktop Svelte 5 bundle runs end-to-end inside Chromium with realistic Sample + SIBEC fixtures.
 */
async function installDesktopWailsMock(page) {
  await page.addInitScript(
    ({ rpcIdMap, siviBoundFields, helpBundle }) => {
      const nativeFetch = window.fetch.bind(window);

      window._wails = window._wails || {
        environment: {
          OS: 'linux',
          Arch: 'amd64',
          Debug: false,
        },
        flags: {},
      };

      const copiedTexts = [];
      const openedUrls = [];
      const rpcCalls = [];
      const unhandledCalls = [];

      // Deterministic clipboard capture so FeedbackModal offline copy works cleanly in headless Chromium.
      try {
        const clipboardShim = {
          writeText: async (text) => {
            copiedTexts.push(String(text));
          },
          readText: async () => copiedTexts[copiedTexts.length - 1] ?? '',
        };
        Object.defineProperty(navigator, 'clipboard', {
          configurable: true,
          value: clipboardShim,
        });
      } catch {
        // Fallback if browser forbids redefining navigator.clipboard.
      }

      const FULL_HEADER_CAPABILITIES = {
        plotNumber: true,
        projectId: true,
        fieldNo: true,
        date: true,
        surveyor: true,
        enteredBy: true,
        updatedFromCards: true,
        officeNotes: true,
        zone: true,
        subZone: true,
        siteSeries: true,
        transition: true,
        moistureRegime: true,
        nutrientRegime: true,
        becSiteUnit: true,
        userSiteUnit: true,
        realmClass: true,
        mapUnit: true,
        plotRepresenting: true,
        generalLocation: true,
        fsRegionDistrict: true,
        ecosection: true,
        mapSheet: true,
        latitude: true,
        longitude: true,
        utmZone: true,
        utmEasting: true,
        utmNorthing: true,
        elevation: true,
        slope: true,
        aspect: true,
        mesoSlopePos: true,
        surfaceShape: true,
        structuralStage: true,
        successional: true,
        microtopType: true,
        microtopSize: true,
        exposure1: true,
        exposure2: true,
        siteDisturbance1: true,
        siteDisturbance2: true,
        siteDisturbance3: true,
        sitePlotQuality: true,
        vegPlotQuality: true,
        soilPlotQuality: true,
        substrateDecWood: true,
        substrateBedRock: true,
        substrateRocks: true,
        substrateMinSoil: true,
        substrateOrgMatter: true,
        substrateWater: true,
        siteNotes: true,
        vegSurveyor: true,
        speciesListComplete: true,
        strataCoverTree: true,
        strataCoverShrub: true,
        strataCoverHerb: true,
        strataCoverMoss: true,
        vegNotes: true,
        soilSurveyor: true,
        soilClassSubGroup: true,
        soilClassGroup: true,
        soilDrainage: true,
        humusForm: true,
        humusFormPhase: true,
        humusThickness: true,
        rootRestrictingType: true,
        rootRestrictingDepth: true,
        rootingDepth: true,
        rootZoneParticleSize: true,
        seepageDepth: true,
        waterSource: true,
        floodingRegimeFreq: true,
        floodingRegimeDur: true,
        coarseFragLith: true,
        terrainTextureSurf: true,
        surficialMaterialSurf: true,
        surfaceExpSurf: true,
        geoMorProSurf: true,
        soilNotes: true,
        snowCoverRegime: true,
        activeLayerDepth: true,
        locked: true,
      };

      const CHILD_CAPABILITIES = {
        Veg: {
          species: true,
          collected: true,
          cover1: true,
          height1: true,
          cover2: true,
          height2: true,
          cover3: true,
          height3: true,
          totalA: true,
          cover4: true,
          height4: true,
          cover5: true,
          height5: true,
          cover5a: true,
          cover5b: true,
          cover5c: true,
          totalB: true,
          cover6: true,
          height6: true,
          cover7: true,
          height7: true,
          cover8: true,
          cover9: true,
          cover10: true,
        },
        Humus: {
          horizon: true,
          upperDepth: true,
          lowerDepth: true,
          vonPost: true,
          humusStructureDegree: true,
          humusStructureKind: true,
          mycelAbundance: true,
          fecalAbundance: true,
          rootsAbundance: true,
          rootsSize: true,
          ph: true,
          comment: true,
        },
        Mineral: {
          horizon: true,
          upperDepth: true,
          lowerDepth: true,
          colour: true,
          texture: true,
          percentGravel: true,
          percentCobbles: true,
          percentStones: true,
          totalCoarseFrag: true,
          rootsAbundance: true,
          rootsSize: true,
          mineralStructureClass: true,
          mineralStructureKind: true,
          ph: true,
          comment: true,
        },
        Other: {
          dataName: true,
          dataItem: true,
          userItem1: true,
          userItem2: true,
          userItem3: true,
          userFlag: true,
        },
      };

      function makeHeader(overrides) {
        return {
          plotNumber: '0002801',
          projectId: 'SAMPLE-2026',
          fieldNo: 'F-01',
          date: '2026-07-14',
          surveyor: 'W. MacKenzie',
          enteredBy: 'B. Ecolog',
          updatedFromCards: true,
          officeNotes: 'Verified against LMH25 2023 card scan.',
          photo: null,
          zone: 'CWH',
          subZone: 'vm1',
          siteSeries: '01',
          transition: null,
          moistureRegime: '4',
          nutrientRegime: 'C',
          becSiteUnit: 'CWHvm1/01',
          userSiteUnit: 'CWHvm1/01',
          realmClass: 'TF',
          mapUnit: 'HW-01',
          plotRepresenting: 'Zonal western hemlock - amabilis fir forest',
          generalLocation: 'Seymour River Valley, North Vancouver',
          fsRegionDistrict: 'DSC',
          ecosection: 'SPR',
          mapSheet: '092G036',
          latitude: 49.4125,
          longitude: -122.9875,
          utmZone: '10',
          utmEasting: 500910,
          utmNorthing: 5473240,
          elevation: 420,
          slope: 18,
          aspect: 215,
          mesoSlopePos: 'MD',
          surfaceShape: 'S',
          structuralStage: '6',
          successional: 'MC',
          microtopType: '3',
          microtopSize: '2',
          exposure1: null,
          exposure2: null,
          siteDisturbance1: null,
          siteDisturbance2: null,
          siteDisturbance3: null,
          sitePlotQuality: 'Good',
          vegPlotQuality: 'Good',
          soilPlotQuality: 'Good',
          substrateDecWood: 12,
          substrateBedRock: 0,
          substrateRocks: 5,
          substrateMinSoil: 3,
          substrateOrgMatter: 80,
          substrateWater: 0,
          siteNotes: 'Cool maritime slope with deep humimor forest floor.',
          vegSurveyor: 'W. MacKenzie',
          speciesListComplete: true,
          strataCoverTree: 68,
          strataCoverShrub: 42,
          strataCoverHerb: 26,
          strataCoverMoss: 74,
          vegNotes: 'Strong Tsuga heterophylla canopy with Vaccinium alaskaense shrub layer.',
          soilSurveyor: 'W. MacKenzie',
          soilClassSubGroup: 'O',
          soilClassGroup: 'HFP',
          soilDrainage: 'MW',
          humusForm: 'HR',
          humusFormPhase: null,
          humusThickness: 9,
          rootRestrictingType: null,
          rootRestrictingDepth: null,
          rootingDepth: 65,
          rootZoneParticleSize: 'SL',
          seepageDepth: null,
          waterSource: 'P',
          floodingRegimeFreq: null,
          floodingRegimeDur: null,
          coarseFragLith: null,
          terrainTextureSurf: 's',
          surficialMaterialSurf: 'M',
          surfaceExpSurf: 'b',
          geoMorProSurf: null,
          soilNotes: 'Well-drained Orthic Humo-Ferric Podzol.',
          snowCoverRegime: null,
          activeLayerDepth: null,
          locked: false,
          rowVersion: 1,
          ...overrides,
        };
      }

      const SPECIES_CATALOG = [
        {
          code: 'TSUGHET',
          scientificName: 'Tsuga heterophylla',
          englishName: 'Western Hemlock',
          lifeform: 1,
          codeType: 'S',
        },
        {
          code: 'THUJPLI',
          scientificName: 'Thuja plicata',
          englishName: 'Western Redcedar',
          lifeform: 1,
          codeType: 'S',
        },
        {
          code: 'ABIEAMA',
          scientificName: 'Abies amabilis',
          englishName: 'Amabilis Fir',
          lifeform: 1,
          codeType: 'S',
        },
        {
          code: 'PSEUMEN',
          scientificName: 'Pseudotsuga menziesii',
          englishName: 'Douglas-fir',
          lifeform: 1,
          codeType: 'S',
        },
        {
          code: 'VACCALA',
          scientificName: 'Vaccinium alaskaense',
          englishName: 'Alaskan Blueberry',
          lifeform: 4,
          codeType: 'S',
        },
        {
          code: 'GAULSHA',
          scientificName: 'Gaultheria shallon',
          englishName: 'Salal',
          lifeform: 4,
          codeType: 'S',
        },
        {
          code: 'POLYMUN',
          scientificName: 'Polystichum munitum',
          englishName: 'Sword Fern',
          lifeform: 7,
          codeType: 'S',
        },
        {
          code: 'HYLOCOM',
          scientificName: 'Hylocomium splendens',
          englishName: 'Step Moss',
          lifeform: 9,
          codeType: 'S',
        },
      ];

      const VLISTS = {
        MoistureRegime: [
          { item: '0', itemDescription: 'Very Xeric' },
          { item: '1', itemDescription: 'Xeric' },
          { item: '2', itemDescription: 'Subxeric' },
          { item: '3', itemDescription: 'Submesic' },
          { item: '4', itemDescription: 'Mesic' },
          { item: '5', itemDescription: 'Subhygric' },
          { item: '6', itemDescription: 'Hygric' },
          { item: '7', itemDescription: 'Subhydric' },
        ],
        NutrientRegime: [
          { item: 'A', itemDescription: 'Very Poor' },
          { item: 'B', itemDescription: 'Poor' },
          { item: 'C', itemDescription: 'Medium' },
          { item: 'D', itemDescription: 'Rich' },
          { item: 'E', itemDescription: 'Very Rich' },
        ],
        MesoSlopePosition: [
          { item: 'CR', itemDescription: 'Crest' },
          { item: 'UP', itemDescription: 'Upper Slope' },
          { item: 'MD', itemDescription: 'Middle Slope' },
          { item: 'LW', itemDescription: 'Lower Slope' },
          { item: 'LV', itemDescription: 'Level' },
        ],
        SurfaceShape: [
          { item: 'C', itemDescription: 'Concave' },
          { item: 'S', itemDescription: 'Straight' },
          { item: 'V', itemDescription: 'Convex' },
        ],
        TransDistrib: [
          { item: 'T', itemDescription: 'Transitional' },
          { item: 'M', itemDescription: 'Modal' },
        ],
        RealmClass: [
          { item: 'TF', itemDescription: 'Terrestrial Forest' },
          { item: 'Wf', itemDescription: 'Wetland Fen' },
        ],
        SnowCoverRegime: [
          { item: 'M', itemDescription: 'Moderate snowpack' },
          { item: 'D', itemDescription: 'Deep snowpack' },
        ],
        HumusForm: [
          { item: 'HR', itemDescription: 'Hemimor' },
          { item: 'MR', itemDescription: 'Mormoder' },
          { item: 'ML', itemDescription: 'Mull' },
        ],
        SoilDrainage: [
          { item: 'W', itemDescription: 'Well drained' },
          { item: 'MW', itemDescription: 'Moderately well drained' },
          { item: 'I', itemDescription: 'Imperfectly drained' },
        ],
      };

      const BEC_ZONES = [
        { code: 'CWH', name: 'Coastal Western Hemlock' },
        { code: 'IDF', name: 'Interior Douglas-fir' },
        { code: 'ICH', name: 'Interior Cedar - Hemlock' },
      ];
      const BEC_SUBZONES = {
        CWH: [
          { code: 'vm1', name: 'Submontane Very Wet Maritime' },
          { code: 'dm', name: 'Dry Maritime' },
        ],
        IDF: [{ code: 'dk3', name: 'Fraser Dry Cool' }],
        ICH: [{ code: 'mw2', name: 'Columbia-Shuswap Moist Warm' }],
      };
      const BEC_SITESERIES = {
        'CWH::vm1': [
          { code: '01', name: 'HwBa - Blueberry' },
          { code: '03', name: 'HwCw - Salal' },
          { code: '05', name: 'BaCw - Foamflower' },
        ],
        'CWH::dm': [{ code: '01', name: 'Hw - Flat Moss' }],
      };

      const samplePlots = {
        '0002801': {
          header: makeHeader({
            plotNumber: '0002801',
            fieldNo: 'F-01',
            date: '2026-07-14',
            zone: 'CWH',
            subZone: 'vm1',
            siteSeries: '01',
            moistureRegime: '4',
            nutrientRegime: 'C',
            becSiteUnit: 'CWHvm1/01',
            userSiteUnit: 'CWHvm1/01',
          }),
          veg: [
            {
              id: 101,
              plotNumber: '0002801',
              species: 'TSUGHET',
              collected: null,
              cover1: 40,
              height1: 32,
              cover2: 20,
              height2: 18,
              cover3: 8,
              height3: 11,
              totalA: 68,
              cover4: null,
              height4: null,
              cover5: 5,
              height5: 2.1,
              cover5a: null,
              cover5b: null,
              cover5c: null,
              totalB: 5,
              cover6: null,
              height6: null,
              cover7: null,
              height7: null,
              cover8: null,
              cover9: null,
              cover10: null,
            },
            {
              id: 102,
              plotNumber: '0002801',
              species: 'VACCALA',
              collected: null,
              cover1: null,
              height1: null,
              cover2: null,
              height2: null,
              cover3: null,
              height3: null,
              totalA: null,
              cover4: 28,
              height4: 1.8,
              cover5: 12,
              height5: 0.9,
              cover5a: null,
              cover5b: null,
              cover5c: null,
              totalB: 40,
              cover6: null,
              height6: null,
              cover7: null,
              height7: null,
              cover8: null,
              cover9: null,
              cover10: null,
            },
            {
              id: 103,
              plotNumber: '0002801',
              species: 'POLYMUN',
              collected: null,
              cover1: null,
              height1: null,
              cover2: null,
              height2: null,
              cover3: null,
              height3: null,
              totalA: null,
              cover4: null,
              height4: null,
              cover5: null,
              height5: null,
              cover5a: null,
              cover5b: null,
              cover5c: null,
              totalB: null,
              cover6: 22,
              height6: 0.7,
              cover7: null,
              height7: null,
              cover8: null,
              cover9: null,
              cover10: null,
            },
            {
              id: 104,
              plotNumber: '0002801',
              species: 'HYLOCOM',
              collected: null,
              cover1: null,
              height1: null,
              cover2: null,
              height2: null,
              cover3: null,
              height3: null,
              totalA: null,
              cover4: null,
              height4: null,
              cover5: null,
              height5: null,
              cover5a: null,
              cover5b: null,
              cover5c: null,
              totalB: null,
              cover6: null,
              height6: null,
              cover7: 65,
              height7: null,
              cover8: null,
              cover9: null,
              cover10: null,
            },
          ],
          humus: [
            {
              id: 201,
              plotNumber: '0002801',
              horizon: 'LFH',
              upperDepth: 9,
              lowerDepth: 0,
              vonPost: null,
              humusStructureDegree: 'W',
              humusStructureKind: 'GR',
              mycelAbundance: 'C',
              fecalAbundance: 'F',
              rootsAbundance: 'A',
              rootsSize: 'F',
              ph: 4.3,
              comment: 'Fibrous mor forest floor',
            },
          ],
          mineral: [
            {
              id: 301,
              plotNumber: '0002801',
              horizon: 'Bf',
              upperDepth: 0,
              lowerDepth: 48,
              colour: '7.5YR 4/4',
              texture: 'SL',
              percentGravel: 18,
              percentCobbles: 6,
              percentStones: 2,
              totalCoarseFrag: 26,
              rootsAbundance: 'P',
              rootsSize: 'M',
              mineralStructureClass: 'M',
              mineralStructureKind: 'SBK',
              ph: 5.1,
              comment: 'Reddish-brown sandy loam',
            },
          ],
          other: [],
          mensuration: {
            plotNumber: '0002801',
            hasTables: true,
            hasTreePlot: true,
            hasTrees: true,
            readOnly: false,
            treePlots: [
              {
                plotNumber: '0002801',
                subPlot: 'A',
                measurementId: 1,
                mensurationId: 'M-001',
                zone: 'CWH',
                subZone: 'vm1',
                fiz: 'C',
                treeSurveyor: 'W. MacKenzie',
                date: '2026-07-14',
                cruisePlot: false,
                cwdPlot: false,
                wildlifePlot: false,
                informalPlot: false,
                siteIndexPlot: true,
                baf: 6,
                dbhLimit: 7.5,
                standAge: 145,
                plotSize: 0.04,
                seralStage: 'M',
                fsRegionDistrict: 'DSC',
                location: 'Seymour River Valley',
                becSiteUnit: 'CWHvm1/01',
                standAgeVPro: 145,
                siteSeries: '01',
                comment: 'Representative mature CWHvm1 mensuration subplot.',
                dataSource: 'Field',
              },
            ],
            trees: [
              {
                rowId: 401,
                plotNumber: '0002801',
                subPlot: 'A',
                measurementId: 1,
                treeNum: 1,
                treeSpp: 'Hw',
                dbh: 52.4,
                dbhClass: null,
                totalHtCalc: 34.8,
                heightClass: null,
                countAge: 138,
                countHt: 1.3,
                totalAge: 145,
                ageNote: null,
                treeHealth: 1,
                treeOrigin: 'N',
                conks: null,
                blindConks: null,
                scars: null,
                forkOrCrook: null,
                frostCrack: null,
                mistletoe: null,
                rottenBranch: null,
                deadOrBrokenTop: null,
                damageType: null,
                damageSeverity: null,
                crownClass: 'D',
                ht2LiveCrown: 16.5,
                appearance: null,
                crownCondition: null,
                barkRetention: null,
                woodCondition: null,
                lichenLoading: null,
                mossLoading: null,
                wildLifeUse: null,
                treeNotes: 'Dominant site tree',
                liveDead: 'L',
                cuVolume: null,
                sph: null,
                basalArea: null,
                siteIndexId: null,
                siteIndex: 28.5,
                siteIndex24: null,
                si50: 28.5,
              },
              {
                rowId: 402,
                plotNumber: '0002801',
                subPlot: 'A',
                measurementId: 1,
                treeNum: 2,
                treeSpp: 'Cw',
                dbh: 64.1,
                dbhClass: null,
                totalHtCalc: 35.6,
                heightClass: null,
                countAge: 150,
                countHt: 1.3,
                totalAge: 158,
                ageNote: null,
                treeHealth: 1,
                treeOrigin: 'N',
                conks: null,
                blindConks: null,
                scars: null,
                forkOrCrook: null,
                frostCrack: null,
                mistletoe: null,
                rottenBranch: null,
                deadOrBrokenTop: null,
                damageType: null,
                damageSeverity: null,
                crownClass: 'C',
                ht2LiveCrown: 14.0,
                appearance: null,
                crownCondition: null,
                barkRetention: null,
                woodCondition: null,
                lichenLoading: null,
                mossLoading: null,
                wildLifeUse: null,
                treeNotes: null,
                liveDead: 'L',
                cuVolume: null,
                sph: null,
                basalArea: null,
                siteIndexId: null,
                siteIndex: 27.1,
                siteIndex24: null,
                si50: 27.1,
              },
            ],
          },
        },
        '0002802': {
          header: makeHeader({
            plotNumber: '0002802',
            fieldNo: 'F-02',
            date: '2026-07-15',
            zone: 'CWH',
            subZone: 'vm1',
            siteSeries: '05',
            moistureRegime: '5',
            nutrientRegime: 'D',
            becSiteUnit: 'CWHvm1/05',
            userSiteUnit: 'CWHvm1/05',
            elevation: 390,
            generalLocation: 'Lynn Creek Lower Bench',
          }),
          veg: [
            {
              id: 105,
              plotNumber: '0002802',
              species: 'THUJPLI',
              collected: null,
              cover1: 45,
              height1: 38,
              cover2: 15,
              height2: 20,
              cover3: null,
              height3: null,
              totalA: 60,
              cover4: null,
              height4: null,
              cover5: null,
              height5: null,
              cover5a: null,
              cover5b: null,
              cover5c: null,
              totalB: null,
              cover6: null,
              height6: null,
              cover7: null,
              height7: null,
              cover8: null,
              cover9: null,
              cover10: null,
            },
          ],
          humus: [],
          mineral: [],
          other: [],
          mensuration: {
            plotNumber: '0002802',
            hasTables: true,
            hasTreePlot: true,
            hasTrees: true,
            readOnly: false,
            treePlots: [],
            trees: [],
          },
        },
        '0002803': {
          header: makeHeader({
            plotNumber: '0002803',
            fieldNo: 'F-03',
            date: '2026-07-16',
            zone: 'CWH',
            subZone: 'vm1',
            siteSeries: '03',
            moistureRegime: '3',
            nutrientRegime: 'B',
            becSiteUnit: 'CWHvm1/03',
            userSiteUnit: 'CWHvm1/03',
            elevation: 485,
            generalLocation: 'Mount Fromme Ridge',
          }),
          veg: [],
          humus: [],
          mineral: [],
          other: [],
          mensuration: {
            plotNumber: '0002803',
            hasTables: true,
            hasTreePlot: true,
            hasTrees: true,
            readOnly: false,
            treePlots: [],
            trees: [],
          },
        },
      };

      const sibecPlots = {
        '0009101': {
          header: makeHeader({
            plotNumber: '0009101',
            projectId: 'SIBEC-2026',
            fieldNo: 'SB-01',
            date: '2026-08-02',
            zone: 'IDF',
            subZone: 'dk3',
            siteSeries: '01',
            moistureRegime: '3',
            nutrientRegime: 'C',
            becSiteUnit: 'IDFdk3/01',
            userSiteUnit: 'IDFdk3/01',
            elevation: 980,
            generalLocation: 'Williams Lake Bench',
          }),
          veg: [],
          humus: [],
          mineral: [],
          other: [],
          mensuration: {
            plotNumber: '0009101',
            hasTables: true,
            hasTreePlot: true,
            hasTrees: true,
            readOnly: false,
            treePlots: [],
            trees: [],
          },
        },
        '0009102': {
          header: makeHeader({
            plotNumber: '0009102',
            projectId: 'SIBEC-2026',
            fieldNo: 'SB-02',
            date: '2026-08-03',
            zone: 'IDF',
            subZone: 'dk3',
            siteSeries: '05',
            moistureRegime: '5',
            nutrientRegime: 'D',
            becSiteUnit: 'IDFdk3/05',
            userSiteUnit: 'IDFdk3/05',
            elevation: 940,
            generalLocation: 'Chilcotin Fringe',
          }),
          veg: [],
          humus: [],
          mineral: [],
          other: [],
          mensuration: {
            plotNumber: '0009102',
            hasTables: true,
            hasTreePlot: true,
            hasTrees: true,
            readOnly: false,
            treePlots: [],
            trees: [],
          },
        },
      };

      const projectStores = {
        Sample: samplePlots,
        SIBEC: sibecPlots,
      };

      // Stateful Site Unit assignments keyed by SU table name -> { [plotNumber]: siteUnit | null }
      const suAssignments = {
        Sample: {
          '0002801': 'CWHvm1/01',
          '0002802': 'CWHvm1/05',
        },
        SIBEC_Units: {
          '0009101': 'IDFdk3/01',
          '0009102': 'IDFdk3/05',
        },
      };

      const state = {
        contextCounter: 1,
        contextId: 'ctx-e2e-1',
        activeProject: 'Sample',
        projectPath: '/synthetic/vpro/projects/Sample.db',
        activeSU: 'Sample',
        suPath: '/synthetic/vpro/projects/Sample.db',
        activeHierarchy: 'Sample',
        hierarchyPath: '/synthetic/vpro/projects/Sample.db',
        historySeq: 1,
        hierarchies: [
          {
            name: 'Sample',
            file: 'Sample.db',
            path: '/synthetic/vpro/projects/Sample.db',
            compatible: true,
          },
          {
            name: 'Regional_2026',
            file: 'Regional_2026.db',
            path: '/synthetic/vpro/projects/Regional_2026.db',
            compatible: true,
          },
        ],
        hierarchyNodes: [
          {
            id: -1316663489,
            name: '~CWHvm1',
            cleanName: 'CWHvm1',
            parent: null,
            level: 7,
            rankName: 'SubAlliance',
            depth: 1,
            isBreakpoint: true,
          },
          {
            id: -1316663488,
            name: 'CWHvm1/01',
            cleanName: 'CWHvm1/01',
            parent: -1316663489,
            level: 11,
            rankName: 'SiteSeries',
            depth: 2,
            isBreakpoint: false,
          },
          {
            id: -1316663487,
            name: 'CWHvm1/05',
            cleanName: 'CWHvm1/05',
            parent: -1316663489,
            level: 11,
            rankName: 'SiteSeries',
            depth: 2,
            isBreakpoint: false,
          },
        ],
        lumpRows: [
          {
            lumpCode: 'ABIESPP',
            sppCode: 'ABIEAMA',
            use: true,
            scientificName: 'Abies amabilis',
            englishName: 'Amabilis Fir',
            lifeform: 1,
            sourceCatalog: 'BCPlantTaxonomy v19',
            lumpKnown: true,
          },
          {
            lumpCode: 'VACCSPP',
            sppCode: 'VACCALA',
            use: true,
            scientificName: 'Vaccinium alaskaense',
            englishName: 'Alaskan Blueberry',
            lifeform: 4,
            sourceCatalog: 'BCPlantTaxonomy v19',
            lumpKnown: true,
          },
        ],
        userSettings: {
          dataDir: '',
          rscriptPath: '',
          defaultDataDir: '/home/ecologist/.local/share/vpro',
          effectiveDataDir: '/home/ecologist/.local/share/vpro',
          detectedRscriptPath: '/usr/bin/Rscript',
          dataDirOverrideActive: false,
          rscriptOverrideActive: false,
          restartRequired: false,
        },
      };

      function buildProjectState() {
        const plots = Object.values(projectStores[state.activeProject] ?? {});
        return {
          contextId: state.contextId,
          activeProject: state.activeProject,
          projectPath: state.projectPath,
          activeSU: state.activeSU,
          suPath: state.suPath,
          activeHierarchy: state.activeHierarchy,
          hierarchyPath: state.hierarchyPath,
          plotCount: plots.length,
          projects: [
            {
              name: 'Sample',
              file: 'Sample.db',
              path: '/synthetic/vpro/projects/Sample.db',
              version: 'VP08',
              compatible: true,
            },
            {
              name: 'SIBEC',
              file: 'SIBEC.db',
              path: '/synthetic/vpro/projects/SIBEC.db',
              version: 'VP08',
              compatible: true,
            },
          ],
          sus: [
            {
              name: 'Sample',
              path: '/synthetic/vpro/projects/Sample.db',
              kind: 'project',
              compatible: true,
            },
            {
              name: 'SIBEC_Units',
              path: '/synthetic/vpro/projects/SIBEC.db',
              kind: 'project',
              compatible: true,
            },
          ],
          hierarchies: structuredClone(state.hierarchies),
          plotProfile: {
            source: {
              name: state.activeProject,
              path: state.projectPath,
            },
            table: `${state.activeProject}_Profile`,
            available: true,
            writable: true,
            reason: '',
          },
        };
      }

      function activePlotStore() {
        return projectStores[state.activeProject] ?? samplePlots;
      }

      function listPlotSummaries() {
        return Object.values(activePlotStore()).map((entry) => ({
          plotNumber: entry.header.plotNumber,
          fieldNumber: entry.header.fieldNo ?? '',
          zone: entry.header.zone ?? '',
          subZone: entry.header.subZone ?? '',
          siteSeries: entry.header.siteSeries ?? '',
          userSiteUnit: entry.header.userSiteUnit ?? '',
          becSiteUnit: entry.header.becSiteUnit ?? '',
          moistureRegime: entry.header.moistureRegime ?? '',
          nutrientRegime: entry.header.nutrientRegime ?? '',
          elevation: entry.header.elevation ?? null,
          latitude: entry.header.latitude ?? null,
          longitude: entry.header.longitude ?? null,
          locked: Boolean(entry.header.locked),
        }));
      }

      function makeCell(storage = 'null', value = null) {
        return {
          storage,
          text: storage === 'text' ? String(value) : null,
          integer: storage === 'integer' ? String(value) : null,
          real: storage === 'real' ? Number(value) : null,
          blobHex: storage === 'blob' ? String(value) : null,
        };
      }

      function buildSiviOriginal(ctxId, plotNumber) {
        const entry = activePlotStore()[plotNumber] ?? Object.values(activePlotStore())[0];
        const hdr = entry.header;
        const proj = state.activeProject;
        const review = {
          ContextID: ctxId,
          Project: proj,
          Plot: hdr.plotNumber,
          Form: 'frmSIVIsite',
          Query: 'USysEnv',
          Membership: 'literal-binary-inner-pairs',
          EnvTable: `${proj}_Env`,
          AdminTable: `${proj}_Admin`,
          EnvColumns: [],
          AdminColumns: [{ name: 'Plot', declaredType: 'TEXT' }],
          Bindings: [],
          Rows: [
            {
              Env: { rowId: '1', cells: [] },
              Admin: { rowId: '1', cells: [makeCell('text', hdr.plotNumber)] },
            },
          ],
        };
        const valueByBinding = {
          PlotNumber: makeCell('text', hdr.plotNumber),
          Plot: makeCell('text', hdr.plotNumber),
          ProjectID: makeCell('text', hdr.projectId ?? `${proj.toUpperCase()}-2026`),
          FieldNumber: makeCell('text', hdr.fieldNo ?? ''),
          Date: makeCell('text', hdr.date ?? '2026-07-14'),
          SiteSurveyor: makeCell('text', hdr.surveyor ?? 'W. MacKenzie'),
          Zone: makeCell('text', hdr.zone ?? 'CWH'),
          SubZone: makeCell('text', hdr.subZone ?? 'vm1'),
          SiteSeries: makeCell('text', hdr.siteSeries ?? '01'),
          MoistureRegime: makeCell('text', hdr.moistureRegime ?? '4'),
          NutrientRegime: makeCell('text', hdr.nutrientRegime ?? 'C'),
          Location: makeCell('text', hdr.generalLocation ?? ''),
          PlotRepresenting: makeCell('text', hdr.plotRepresenting ?? ''),
          SiteNotes: makeCell('text', hdr.siteNotes ?? ''),
          VegNotes: makeCell('text', hdr.vegNotes ?? ''),
          PlotType: makeCell('text', 'SIVI'),
          StrataCoverTotal: makeCell('real', 88),
        };
        for (const field of siviBoundFields) {
          const owner = ['Plot', 'PlotType', 'StrataCoverTotal'].includes(field.binding) ? 'Admin' : 'Env';
          const columns = review[`${owner}Columns`];
          review.Bindings.push({
            ControlID: field.controlId,
            Binding: field.binding,
            Table: `${proj}_${owner}`,
            Column: columns.length,
            Implicit: false,
          });
          columns.push({ name: field.binding, declaredType: 'TEXT' });
          review.Rows[0][owner].cells.push(valueByBinding[field.binding] ?? makeCell('null'));
        }
        review.Bindings.push({
          ControlID: '',
          Binding: 'SpeciesListComplete',
          Table: `${proj}_Env`,
          Column: review.EnvColumns.length,
          Implicit: true,
        });
        review.EnvColumns.push({ name: 'SpeciesListComplete', declaredType: 'BOOLEAN' });
        review.Rows[0].Env.cells.push(makeCell('integer', '-1'));
        return review;
      }

      function buildSUTree(ctxId, filterText = '') {
        const plots = activePlotStore();
        const suMap = suAssignments[state.activeSU] ?? {};
        const q = String(filterText || '')
          .trim()
          .toLowerCase();
        const unitBuckets = new Map();
        const unassignedPlots = [];
        let totalAssigned = 0;

        for (const entry of Object.values(plots)) {
          const h = entry.header;
          const assignedUnit = suMap[h.plotNumber] ?? '';
          const leaf = {
            plotNumber: h.plotNumber,
            fieldNumber: h.fieldNo ?? '',
            zone: h.zone ?? '',
            subZone: h.subZone ?? '',
            siteSeries: h.siteSeries ?? '',
            userSiteUnit: h.userSiteUnit ?? '',
            moistureRegime: h.moistureRegime ?? '',
            nutrientRegime: h.nutrientRegime ?? '',
            elevation: h.elevation ?? null,
            siteUnit: assignedUnit,
            presentInSu: Object.prototype.hasOwnProperty.call(suMap, h.plotNumber),
            inProjectEnv: true,
            locked: Boolean(h.locked),
          };
          if (q && !leaf.plotNumber.toLowerCase().includes(q) && !assignedUnit.toLowerCase().includes(q)) {
            continue;
          }
          if (assignedUnit) {
            totalAssigned++;
            let bucket = unitBuckets.get(assignedUnit);
            if (!bucket) {
              bucket = {
                siteUnit: assignedUnit,
                longName: assignedUnit === 'CWHvm1/01' ? 'HwBa - Blueberry' : 'Working Site Unit',
                origin: 'su',
                maskValid: /^[A-Z]{2,4}[a-z0-9]{1,5}\/[0-9A-Za-z._-]+$/.test(assignedUnit),
                plotCount: 0,
                plots: [],
              };
              unitBuckets.set(assignedUnit, bucket);
            }
            bucket.plots.push(leaf);
            bucket.plotCount = bucket.plots.length;
          } else {
            unassignedPlots.push(leaf);
          }
        }

        // Also include orphan SU rows (plotNumbers in SU not present in project _Env)
        const orphanPlots = [];
        for (const [pNum, unitCode] of Object.entries(suMap)) {
          if (plots[pNum]) continue;
          const leaf = {
            plotNumber: pNum,
            fieldNumber: '',
            zone: '',
            subZone: '',
            siteSeries: '',
            userSiteUnit: '',
            moistureRegime: '',
            nutrientRegime: '',
            elevation: null,
            siteUnit: unitCode || '',
            presentInSu: true,
            inProjectEnv: false,
            locked: false,
          };
          if (unitCode) {
            totalAssigned++;
            let bucket = unitBuckets.get(unitCode);
            if (!bucket) {
              bucket = {
                siteUnit: unitCode,
                longName: 'Working Site Unit',
                origin: 'su',
                maskValid: /^[A-Z]{2,4}[a-z0-9]{1,5}\/[0-9A-Za-z._-]+$/.test(unitCode),
                plotCount: 0,
                plots: [],
              };
              unitBuckets.set(unitCode, bucket);
            }
            bucket.plots.push(leaf);
            bucket.plotCount = bucket.plots.length;
          }
          orphanPlots.push(leaf);
        }

        const units = Array.from(unitBuckets.values()).sort((a, b) => a.siteUnit.localeCompare(b.siteUnit));
        return {
          contextId: ctxId,
          project: state.activeProject,
          projectPath: state.projectPath,
          su: state.activeSU,
          suPath: state.suPath,
          units,
          unassignedPlots,
          orphanPlots,
          totalProject: Object.keys(plots).length,
          totalAssigned,
          totalUnassigned: unassignedPlots.length,
        };
      }

      const ENV_DATASHEET_COLUMNS = [
        {
          name: 'PlotNumber',
          declaredType: 'TEXT',
          kind: 'text',
          pinned: true,
          editable: false,
          protected: true,
          maxUtf16: 7,
          isCoverSingle: false,
          isBoolean: false,
        },
        {
          name: 'ProjectID',
          declaredType: 'TEXT',
          kind: 'text',
          pinned: false,
          editable: true,
          protected: false,
          maxUtf16: 50,
          isCoverSingle: false,
          isBoolean: false,
        },
        {
          name: 'Date',
          declaredType: 'DATETIME',
          kind: 'text',
          pinned: false,
          editable: true,
          protected: false,
          maxUtf16: 25,
          isCoverSingle: false,
          isBoolean: false,
        },
        {
          name: 'Zone',
          declaredType: 'TEXT',
          kind: 'text',
          pinned: false,
          editable: true,
          protected: false,
          maxUtf16: 4,
          isCoverSingle: false,
          isBoolean: false,
        },
        {
          name: 'SubZone',
          declaredType: 'TEXT',
          kind: 'text',
          pinned: false,
          editable: true,
          protected: false,
          maxUtf16: 8,
          isCoverSingle: false,
          isBoolean: false,
        },
        {
          name: 'SiteSeries',
          declaredType: 'TEXT',
          kind: 'text',
          pinned: false,
          editable: true,
          protected: false,
          maxUtf16: 5,
          isCoverSingle: false,
          isBoolean: false,
        },
        {
          name: 'MoistureRegime',
          declaredType: 'TEXT',
          kind: 'text',
          pinned: false,
          editable: true,
          protected: false,
          maxUtf16: 5,
          isCoverSingle: false,
          isBoolean: false,
        },
        {
          name: 'NutrientRegime',
          declaredType: 'TEXT',
          kind: 'text',
          pinned: false,
          editable: true,
          protected: false,
          maxUtf16: 5,
          isCoverSingle: false,
          isBoolean: false,
        },
        {
          name: 'UserSiteUnit',
          declaredType: 'TEXT',
          kind: 'text',
          pinned: false,
          editable: true,
          protected: false,
          maxUtf16: 100,
          isCoverSingle: false,
          isBoolean: false,
        },
      ];

      function buildDatasheetPage(ctxId, req) {
        const tableKey = req?.tableKey || 'Env';
        const plots = Object.values(activePlotStore());
        const rows = plots.map((entry, idx) => {
          const h = entry.header;
          // Store midnight timestamp in raw Date cell to verify DatasheetVirtualTable renders clean YYYY-MM-DD.
          const rawDate = h.date ? (h.date.includes(' ') ? h.date : `${h.date} 00:00:00`) : '';
          return {
            rowId: String(idx + 1),
            cells: [
              makeCell('text', h.plotNumber),
              makeCell('text', h.projectId ?? ''),
              rawDate ? makeCell('text', rawDate) : makeCell('null'),
              makeCell('text', h.zone ?? ''),
              makeCell('text', h.subZone ?? ''),
              makeCell('text', h.siteSeries ?? ''),
              makeCell('text', h.moistureRegime ?? ''),
              makeCell('text', h.nutrientRegime ?? ''),
              makeCell('text', h.userSiteUnit ?? ''),
            ],
          };
        });
        return {
          contextId: ctxId,
          project: state.activeProject,
          projectPath: state.projectPath,
          su: state.activeSU,
          hierarchy: state.activeHierarchy,
          tableKey,
          tableName: `${state.activeProject}_${tableKey}`,
          pinnedColumn: 'PlotNumber',
          columns: ENV_DATASHEET_COLUMNS,
          rows,
          offset: req?.offset ?? 0,
          limit: req?.limit ?? 250,
          totalRows: rows.length,
          canEditMaster: true,
          readOnly: tableKey === 'Audit' || tableKey === 'Metadata',
          scopeToActiveSU: Boolean(req?.scopeToActiveSU),
        };
      }

      const LIBRARY_STAMPS = {
        schemaVersion: 1,
        generator: 'vpro-e2e-synthetic',
        becVersion: 'BECdb v13 (2026)',
        becArchiveSha256: 'e2e0000000000000',
        becExtractedSha256: 'e2e0000000000001',
        taxonomyVersion: 'BCPlantTaxonomy v19 (2026)',
        taxonomyArchiveSha256: 'e2e0000000000002',
        taxonomyExtractedSha256: 'e2e0000000000003',
        lmh25Edition: 'LMH25 (2023)',
        lmh25Pdf2023Sha256: 'e2e0000000000004',
        sources: [],
        artifacts: [],
      };

      function handleRpc(methodName, args) {
        rpcCalls.push({ methodName, args });

        switch (methodName) {
          // --- LifecycleService ---
          case 'LifecycleService.GetPendingCloseRequest':
            return '';
          case 'LifecycleService.GetStartupState':
            return {
              ready: true,
              appVersion: '2.1.0-alpha.1',
              buildMode: 'alpha',
              gitCommit: 'd13c82cd9efa254330f0763d76fac',
              releaseChannel: 'stable',
              dataDir: '/home/ecologist/.local/share/vpro',
              configPath: '/home/ecologist/.config/vpro/config.yml',
              failure: null,
            };
          case 'LifecycleService.GetUserSettings':
            return { ...state.userSettings };
          case 'LifecycleService.DetectRscriptPath':
            return state.userSettings.detectedRscriptPath;
          case 'LifecycleService.TestRscriptPath': {
            const candidate = String(args[0] || state.userSettings.detectedRscriptPath || '/usr/bin/Rscript');
            return {
              ok: true,
              resolvedPath: candidate,
              version: 'Rscript (R) version 4.4.2 (2026-02-01)',
              message: 'Rscript verified successfully.',
            };
          }
          case 'LifecycleService.SaveUserSettings': {
            const [nextDataDir, nextRscript] = args;
            const trimmedDir = String(nextDataDir || '').trim();
            const trimmedR = String(nextRscript || '').trim();
            const restartRequired = trimmedDir !== '' && trimmedDir !== state.userSettings.defaultDataDir;
            state.userSettings = {
              ...state.userSettings,
              dataDir: trimmedDir,
              rscriptPath: trimmedR,
              restartRequired,
            };
            return { ...state.userSettings };
          }
          case 'LifecycleService.ChooseDirectory': {
            const title = String(args?.[0] ?? '');
            if (/photo/i.test(title)) {
              return '/synthetic/field-photos/2026-cwh';
            }
            return '';
          }

          // --- HelpService ---
          case 'HelpService.GetWhatsNewStatus':
            return {
              hasUnread: false,
              unreadCount: 0,
              latestVersion: '2.1.0-alpha.1',
              lastSeenVersion: '2.1.0-alpha.1',
              entries: [
                {
                  version: '2.1.0-alpha.1',
                  date: '2026-12-11',
                  channel: 'alpha',
                  highlights: [
                    'FS882 Classic Form opens directly on Record 1 with two-chunk paper layout and short-code comboboxes.',
                    'Top-level SU / Hierarchy tab adds inline Site Unit creation, context menu, and Excel-compatible Flat SU Table.',
                    'Work Space panel, User Settings (Ctrl+,), and Direct-to-GitHub Feedback stay accessible from the header.',
                  ],
                },
              ],
            };
          case 'HelpService.GetAboutInfo':
            return {
              productName: 'VPro',
              fullName: 'VENUS — Vegetation and Environment NexUS — Professional',
              organization: 'B.C. Ministry of Forests — BEC Program',
              appVersion: '2.1.0-alpha.1',
              buildMode: 'alpha',
              gitCommit: 'd13c82cd9efa254330f0763d76fac',
              buildDate: '2026-12-11',
              os: 'linux',
              arch: 'amd64',
              isPrerelease: true,
              unsignedNotice: false,
              schemaVersion: 'VP08',
              releaseChannel: 'stable',
              configPath: '/home/ecologist/.config/vpro/config.yml',
              dataDir: '/home/ecologist/.local/share/vpro',
              libraryStamps: LIBRARY_STAMPS,
            };
          case 'HelpService.GetHelpBundle':
            return {
              ...helpBundle,
              libraryStamps: LIBRARY_STAMPS,
            };
          case 'HelpService.LookupHelpTopic': {
            const reqId = String(args?.[0] ?? '').trim();
            const field =
              helpBundle.fields.find((f) => f.id === reqId || f.code === reqId) ?? helpBundle.fields[0] ?? null;
            const decisionKey =
              (field?.keyRef ? helpBundle.decisionKeys.find((k) => k.id === field.keyRef) : null) ??
              helpBundle.decisionKeys[0] ??
              null;
            return {
              requestedId: reqId,
              resolvedId: field?.id ?? reqId,
              matchKind: 'exact',
              field,
              decisionKey,
              relatedGuides: helpBundle.guides.slice(0, 2),
            };
          }
          case 'HelpService.SearchHelp': {
            const q = String(args?.[0] ?? '')
              .trim()
              .toLowerCase();
            if (!q) return [];
            const hits = [];
            for (const f of helpBundle.fields || []) {
              const hay = [
                f.id,
                f.code,
                f.title,
                f.section,
                f.column,
                f.unit,
                f.summary,
                ...(f.rules || []),
                ...((f.codes || []).map((c) => `${c.code} ${c.label}`)),
              ]
                .filter(Boolean)
                .join(' ')
                .toLowerCase();
              if (hay.includes(q)) {
                hits.push({
                  kind: 'field',
                  id: f.id,
                  code: f.code,
                  title: f.title,
                  section: f.section,
                  lmh25Page: f.lmh25Page,
                  snippet: f.summary,
                  score: 400,
                });
              }
            }
            for (const g of helpBundle.guides) {
              for (const sec of g.sections || []) {
                if (`${g.title} ${sec.heading} ${sec.body}`.toLowerCase().includes(q)) {
                  hits.push({
                    kind: 'guide',
                    id: g.id,
                    title: g.title,
                    section: `${g.category} · ${sec.heading}`,
                    sectionId: sec.id,
                    snippet: sec.body,
                    score: 300,
                  });
                  break;
                }
              }
            }
            for (const tr of helpBundle.tours) {
              for (let idx = 0; idx < (tr.steps || []).length; idx++) {
                const st = tr.steps[idx];
                if (`${tr.title} ${st.title} ${st.body}`.toLowerCase().includes(q)) {
                  hits.push({
                    kind: 'tour',
                    id: tr.id,
                    code: tr.duration,
                    title: tr.title,
                    section: 'Interactive Walkthroughs',
                    stepIndex: idx,
                    snippet: st.body,
                    score: 220,
                  });
                  break;
                }
              }
            }
            return hits;
          }
          case 'HelpService.MarkWhatsNewSeen':
            return null;

          // --- ContextService ---
          case 'ContextService.GetState':
            return buildProjectState();
          case 'ContextService.ListProjectMetadataPresets':
            return [
              {
                id: 'lmh25-2023-fs882',
                label: 'LMH25 (2023) Standard FS882',
                standard: 'LMH25',
                datum: 'NAD83',
                coordFormat: 'DD',
                notes: 'Default BC BEC LMH25 preset',
              },
            ];
          case 'ContextService.DeriveProjectMetadataFromPlots':
            return {
              projectId: state.activeProject,
              totalPlotsInScope: listPlotSummaries().length,
              startDate: '2026-07-14',
              endDate: '2026-07-14',
              becZoneSummary: 'CWH',
              proposedChanges: [],
            };
          case 'ContextService.GetAuthSession':
            return {
              signedIn: true,
              userId: 'wmackenzie',
              displayName: 'Will MacKenzie',
              role: 'custodian',
              orgName: 'BC BEC Program',
            };
          case 'ContextService.GetEditLockStatus':
            return {
              locked: false,
              signedIn: true,
              userId: 'wmackenzie',
              displayName: 'Will MacKenzie',
              role: 'custodian',
              canEditCurrentProject: true,
              reason: '',
            };
          case 'ContextService.SwitchContext': {
            const [, selection] = args;
            state.contextCounter += 1;
            state.contextId = `ctx-e2e-${state.contextCounter}`;
            if (selection?.project) {
              state.activeProject = selection.project;
              state.projectPath = selection.projectPath || `/synthetic/vpro/projects/${selection.project}.db`;
            }
            if (selection?.su !== undefined) {
              state.activeSU = selection.su || 'None';
              state.suPath = selection.suPath || '';
            }
            if (selection?.hierarchy !== undefined) {
              state.activeHierarchy = selection.hierarchy || 'None';
              state.hierarchyPath = selection.hierarchyPath || '';
            }
            return buildProjectState();
          }
          case 'ContextService.ListPlots': {
            const [offset = 0, limit = 25] = args;
            const all = listPlotSummaries();
            return {
              plots: all.slice(offset, offset + limit),
              total: all.length,
              offset,
              limit,
            };
          }
          case 'ContextService.ListPlotCatalog': {
            const all = listPlotSummaries();
            return {
              plots: all,
              total: all.length,
              truncated: false,
            };
          }
          case 'ContextService.ListCreatedSIVIPlots':
            return [];
          case 'ContextService.GetHierarchyNodes':
            return [
              { id: 1, name: '~CWHvm1', parent: null, level: 7, tag: '', flag: false },
              { id: 2, name: 'CWHvm1/01', parent: 1, level: 11, tag: '', flag: false },
              { id: 3, name: 'CWHvm1/05', parent: 1, level: 11, tag: '', flag: false },
            ];
          case 'ContextService.GetPlotBundle': {
            const [, plotNumber] = args;
            const entry = activePlotStore()[plotNumber];
            if (!entry) {
              throw new Error(`Plot ${plotNumber} not found in ${state.activeProject}`);
            }
            return {
              header: structuredClone(entry.header),
              headerCapabilities: { ...FULL_HEADER_CAPABILITIES },
              canEditMasterBEC: true,
              childCapabilities: structuredClone(CHILD_CAPABILITIES),
              vegetation: {
                available: true,
                reason: '',
                records: structuredClone(entry.veg),
              },
              humus: structuredClone(entry.humus),
              mineral: structuredClone(entry.mineral),
              other: structuredClone(entry.other),
            };
          }
          case 'ContextService.UpdatePlot': {
            const [, header] = args;
            const store = activePlotStore();
            const existing = store[header.plotNumber];
            if (!existing) throw new Error(`Plot ${header.plotNumber} does not exist`);
            const nextVersion = (existing.header.rowVersion ?? 1) + 1;
            existing.header = { ...structuredClone(header), rowVersion: nextVersion };
            return structuredClone(existing.header);
          }
          case 'ContextService.LookupScopedPlot': {
            const [ctxId, req] = args;
            const q = String(req?.plotNumber ?? '').trim();
            const found = listPlotSummaries().find((p) => p.plotNumber === q) ?? null;
            return {
              contextId: ctxId,
              plotNumber: q,
              found: Boolean(found),
              plot: found,
            };
          }
          case 'ContextService.GetVegetationReadAvailability': {
            const [, plotNumber] = args;
            return {
              available: true,
              reason: '',
              records: structuredClone(activePlotStore()[plotNumber]?.veg ?? []),
            };
          }
          case 'ContextService.ListVegetationSpecies':
            return structuredClone(SPECIES_CATALOG);
          case 'ContextService.ListVegetationAttributeSuggestions':
            return [];
          case 'ContextService.ListSoilSuggestions':
            return [];
          case 'ContextService.ListHumusRecords': {
            const [, plotNumber] = args;
            return structuredClone(activePlotStore()[plotNumber]?.humus ?? []);
          }
          case 'ContextService.ListMineralRecords': {
            const [, plotNumber] = args;
            return structuredClone(activePlotStore()[plotNumber]?.mineral ?? []);
          }
          case 'ContextService.ListOtherRecords': {
            const [, plotNumber] = args;
            return structuredClone(activePlotStore()[plotNumber]?.other ?? []);
          }
          case 'ContextService.GetChildCapabilities':
            return structuredClone(CHILD_CAPABILITIES);
          case 'ContextService.ListWorkingUnitChoices':
            return ['CWHvm1/01', 'CWHvm1/03', 'CWHvm1/05', 'IDFdk3/01'];
          case 'ContextService.GetSIVIProjectIDChoices': {
            const [ctxId] = args;
            const proj = state.activeProject;
            const pid = `${proj.toUpperCase()}-2026`;
            return {
              ContextID: ctxId,
              Project: proj,
              SourceOption: 1,
              Source: 'Env',
              Alias: 'project',
              Table: `${proj}_Metadata`,
              Choices: {
                columns: [
                  { name: 'ProjectID', declaredType: 'TEXT' },
                  { name: 'ProjectTitle', declaredType: 'TEXT' },
                ],
                rows: [
                  {
                    rowId: '1',
                    cells: [makeCell('text', pid), makeCell('text', `${proj} BEC Classification Survey`)],
                  },
                ],
              },
            };
          }
          case 'ContextService.GetSIVIParentOriginal': {
            const [ctxId, plotNumber] = args;
            return buildSiviOriginal(ctxId, plotNumber);
          }
          case 'ContextService.GetSIVIParentJoinReview': {
            const [ctxId, plotNumber] = args;
            return {
              ContextID: ctxId,
              Project: state.activeProject,
              Plot: plotNumber,
              Scope: 'DAO-General1033-ASCII-alphanumeric-TEXT7',
              Verified: true,
              EnvRowIDs: ['1'],
              AdminRowIDs: ['1'],
              Diagnostic: 'Literal TEXT7 1:1 Env/Admin match verified.',
            };
          }
          case 'ContextService.ReviewProjectMetadata': {
            const [, plotNumber] = args;
            const entry = activePlotStore()[plotNumber] ?? Object.values(activePlotStore())[0];
            const pid = entry.header.projectId || `${state.activeProject.toUpperCase()}-2026`;
            return {
              project: state.activeProject,
              plotNumber: entry.header.plotNumber,
              projectId: pid,
              projectRecords: {
                columns: [
                  { name: 'ID', declaredType: 'INTEGER' },
                  { name: 'ProjectID', declaredType: 'TEXT' },
                  { name: 'ProjectTitle', declaredType: 'TEXT' },
                  { name: 'CoordinatingAgency', declaredType: 'TEXT' },
                  { name: 'ProponentFunder', declaredType: 'TEXT' },
                  { name: 'Notes', declaredType: 'TEXT' },
                ],
                rows: [
                  {
                    rowId: '1',
                    cells: [
                      makeCell('integer', '1'),
                      makeCell('text', pid),
                      makeCell('text', `${state.activeProject} Regional BEC Survey`),
                      makeCell('text', 'B.C. Ministry of Forests — Research Branch'),
                      makeCell('text', 'BEC Program'),
                      makeCell('text', 'Clean synthetic metadata row for Desktop E2E.'),
                    ],
                  },
                ],
              },
              masterTemplates: {
                columns: [],
                rows: [],
              },
            };
          }
          case 'ContextService.ListProjectMetadataFields':
            return [
              {
                name: 'ProjectTitle',
                kind: 'text',
                maximum: 255,
                limitToList: false,
                referenceList: '',
                referenceColumn: '',
                options: [],
              },
              {
                name: 'CoordinatingAgency',
                kind: 'text',
                maximum: 255,
                limitToList: false,
                referenceList: '',
                referenceColumn: '',
                options: [],
              },
              {
                name: 'ProponentFunder',
                kind: 'text',
                maximum: 255,
                limitToList: false,
                referenceList: '',
                referenceColumn: '',
                options: [],
              },
              {
                name: 'Notes',
                kind: 'text',
                maximum: 0,
                limitToList: false,
                referenceList: '',
                referenceColumn: '',
                options: [],
              },
            ];
          case 'ContextService.GetAuditTrail':
            return [];
          case 'ContextService.ListPlotPictures':
            return [];
          case 'ContextService.ListProjectPlotProfile':
            return { contextId: state.contextId, rules: [], availableFields: [] };

          // --- PlotEntryService ---
          case 'PlotEntryService.GetAllLists':
            return structuredClone(VLISTS);
          case 'PlotEntryService.GetList': {
            const [listName] = args;
            return structuredClone(VLISTS[listName] ?? []);
          }
          case 'PlotEntryService.GetSpecies': {
            const [code] = args;
            const upper = String(code || '').toUpperCase();
            return SPECIES_CATALOG.find((s) => s.code.toUpperCase() === upper) ?? null;
          }
          case 'PlotEntryService.SearchSpecies': {
            const [query, limit = 25] = args;
            const q = String(query || '')
              .trim()
              .toLowerCase();
            return SPECIES_CATALOG.filter(
              (s) =>
                s.code.toLowerCase().includes(q) ||
                s.scientificName.toLowerCase().includes(q) ||
                s.englishName.toLowerCase().includes(q)
            ).slice(0, limit);
          }
          case 'PlotEntryService.GetPlotMensuration': {
            const [, plotNumber] = args;
            const entry = activePlotStore()[plotNumber];
            return structuredClone(
              entry?.mensuration ?? {
                plotNumber,
                hasTables: true,
                hasTreePlot: true,
                hasTrees: true,
                treePlots: [],
                trees: [],
                readOnly: false,
              }
            );
          }
          case 'PlotEntryService.EvaluatePlotDiagnostics': {
            const [header] = args;
            const plotNumber = String(header?.plotNumber ?? '0002801');
            const fieldSmr = String(header?.moistureRegime ?? '4');
            const fieldSnr = String(header?.nutrientRegime ?? 'C');
            return {
              plotNumber,
              derivedHumusThickness: 9.0,
              headerHumusThickness: header?.humusThickness ?? 9.0,
              humusThicknessDiff: 0,
              substratePopulated: 6,
              substrateSum: 100,
              substrateValid: true,
              isOrganicSoilOrder: false,
              keyedSmr: '4 (Mesic)',
              keyedSmrClass: 4,
              fieldSmr,
              fieldSmrClass: Number.isFinite(Number(fieldSmr)) ? Number(fieldSmr) : null,
              smrDivergence: 0,
              smrDivergent: false,
              smrTrace: [
                {
                  key: 'rSMR',
                  step: '1',
                  condition: 'Middle slope, well drained sandy loam',
                  outcome: '4 (Mesic)',
                },
              ],
              keyedSnr: 'C (Medium)',
              keyedSnrClass: 3,
              fieldSnr,
              fieldSnrClass: 3,
              snrDivergence: 0,
              snrDivergent: false,
              snrTrace: [
                {
                  key: 'rSNR',
                  step: '1',
                  condition: 'Hemimor humus, Orthic Humo-Ferric Podzol',
                  outcome: 'C (Medium)',
                },
              ],
              issues: [],
            };
          }
          case 'PlotEntryService.EvaluateStoredPlotDiagnostics': {
            const [, plotNumber] = args;
            return handleRpc('PlotEntryService.EvaluatePlotDiagnostics', [
              activePlotStore()[plotNumber]?.header ?? { plotNumber },
            ]);
          }

          // --- ClassificationService ---
          case 'ClassificationService.ListBECZones':
            return structuredClone(BEC_ZONES);
          case 'ClassificationService.ListBECSubZones': {
            const [zone] = args;
            return structuredClone(BEC_SUBZONES[String(zone || '').toUpperCase()] ?? []);
          }
          case 'ClassificationService.ListBECSiteSeries': {
            const [zone, subZone] = args;
            return structuredClone(BEC_SITESERIES[`${String(zone || '').toUpperCase()}::${subZone || ''}`] ?? []);
          }
          case 'ClassificationService.GetSUPlotTree': {
            const [ctxId, filterText] = args;
            return buildSUTree(ctxId, filterText);
          }
          case 'ClassificationService.GetPlotInspectorSummary': {
            const [ctxId, plotNumber] = args;
            const entry = activePlotStore()[plotNumber] ?? Object.values(activePlotStore())[0];
            const h = entry.header;
            const suMap = suAssignments[state.activeSU] ?? {};
            return {
              contextId: ctxId,
              plotNumber: h.plotNumber,
              fieldNumber: h.fieldNo ?? '',
              projectId: h.projectId ?? '',
              zone: h.zone ?? '',
              subZone: h.subZone ?? '',
              siteSeries: h.siteSeries ?? '',
              userSiteUnit: h.userSiteUnit ?? '',
              becSiteUnit: h.becSiteUnit ?? '',
              currentSuUnit: suMap[h.plotNumber] ?? '',
              moistureRegime: h.moistureRegime ?? '',
              nutrientRegime: h.nutrientRegime ?? '',
              elevation: h.elevation ?? null,
              slope: h.slope != null ? String(h.slope) : '',
              aspect: h.aspect ?? null,
              latitude: h.latitude ?? null,
              longitude: h.longitude ?? null,
              topSpecies: [
                {
                  species: 'TSUGHET',
                  scientificName: 'Tsuga heterophylla',
                  englishName: 'Western Hemlock',
                  coverA: '68',
                  coverB: '5',
                  coverC: '',
                  coverD: '',
                  totalCover: 73,
                  totalFormatted: '73%',
                },
              ],
            };
          }
          case 'ClassificationService.AssignPlotsToSiteUnit': {
            const [ctxId, req] = args;
            if (!suAssignments[state.activeSU]) suAssignments[state.activeSU] = {};
            const map = suAssignments[state.activeSU];
            const plotNums = Array.isArray(req?.plotNumbers) ? req.plotNumbers : [];
            const targetUnit = req?.targetSiteUnit ?? null;
            const removeWhenUnassigned = Boolean(req?.removeFromSuWhenUnassigned);
            for (const p of plotNums) {
              if (targetUnit === null || targetUnit === '') {
                if (removeWhenUnassigned) delete map[p];
                else map[p] = '';
              } else {
                map[p] = targetUnit;
              }
            }
            state.historySeq += 1;
            return {
              contextId: ctxId,
              su: state.activeSU,
              tableName: `${state.activeSU}_SU`,
              changedPlots: plotNums.length,
              historyId: state.historySeq,
            };
          }
          case 'ClassificationService.GetHierarchyExplorer': {
            const [ctxId] = args;
            const byId = new Map();
            const flatNodes = state.hierarchyNodes.map((n) => {
              const clone = { ...n, children: [] };
              byId.set(clone.id, clone);
              return clone;
            });
            const roots = [];
            for (const node of flatNodes) {
              if (node.parent !== null && byId.has(node.parent)) {
                byId.get(node.parent).children.push(node);
              } else {
                roots.push(node);
              }
            }
            const breakpointNodes = flatNodes.filter((n) => n.isBreakpoint).length;
            return {
              contextId: ctxId,
              project: state.activeProject,
              hierarchy: state.activeHierarchy,
              hierarchyPath: state.hierarchyPath,
              tableName: `${state.activeHierarchy}_Hierarchy`,
              roots,
              flatNodes,
              flatRankRows: [],
              diagnostics: {
                totalNodes: flatNodes.length,
                rootNodes: roots.length,
                breakpointNodes,
                blankNameNodes: 0,
                cycleNodeIds: [],
                orphanNodes: [],
              },
            };
          }
          case 'ClassificationService.SetHierarchyBreaksOnChildren': {
            const [ctxId, req] = args;
            const parentId = Number(req?.parentNodeId ?? 0);
            const setBreak = Boolean(req?.setBreak);
            const recursive = Boolean(req?.recursive);
            const updatedIds = [];
            let unchangedRows = 0;
            const targets = new Set();
            const collectChildren = (pid) => {
              for (const n of state.hierarchyNodes) {
                const match = pid === 0 ? n.parent === null : n.parent === pid;
                if (match && !targets.has(n.id)) {
                  targets.add(n.id);
                  if (recursive) collectChildren(n.id);
                }
              }
            };
            collectChildren(parentId);
            for (const n of state.hierarchyNodes) {
              if (!targets.has(n.id)) continue;
              const base = n.cleanName || n.name.replace(/^~+/, '');
              const nextName = setBreak ? `~${base}` : base;
              if (n.name !== nextName || n.isBreakpoint !== setBreak) {
                n.name = nextName;
                n.cleanName = base;
                n.isBreakpoint = setBreak;
                updatedIds.push(n.id);
              } else {
                unchangedRows += 1;
              }
            }
            state.historySeq += 1;
            return {
              contextId: ctxId,
              hierarchy: state.activeHierarchy,
              tableName: `${state.activeHierarchy}_Hierarchy`,
              parentNodeId: parentId,
              setBreak,
              recursive,
              affectedRows: updatedIds.length,
              unchangedRows,
              updatedIds,
              historyId: state.historySeq,
              auditRowId: 800 + state.historySeq,
            };
          }
          case 'ClassificationService.SaveHierarchyUnderNode': {
            const [ctxId, req] = args;
            const cleanName = String(req?.newName || 'Subtree').replace(/_Hierarchy$/i, '');
            const tableName = `${cleanName}_Hierarchy`;
            const activate = Boolean(req?.activate);
            const entry = {
              name: cleanName,
              file: `${state.activeProject}.db`,
              path: state.projectPath,
              compatible: true,
            };
            if (!state.hierarchies.some((h) => h.name === cleanName)) {
              state.hierarchies.push(entry);
            }
            if (activate) {
              state.activeHierarchy = cleanName;
              state.hierarchyPath = state.projectPath;
            }
            state.historySeq += 1;
            return {
              contextId: ctxId,
              name: cleanName,
              tableName,
              filePath: state.projectPath,
              sourceTable: `${state.activeHierarchy}_Hierarchy`,
              rootNodeId: Number(req?.rootNodeId ?? 0),
              newRootId: 1,
              nodeCount: state.hierarchyNodes.length,
              activated: activate,
              newState: activate ? buildProjectState() : null,
              historyId: state.historySeq,
              auditRowId: 810 + state.historySeq,
            };
          }
          case 'ClassificationService.MergeHierarchyTables': {
            const [ctxId, req] = args;
            const sourceName = String(req?.sourceHierarchy || 'Regional_2026');
            const sourceTable = sourceName.endsWith('_Hierarchy') ? sourceName : `${sourceName}_Hierarchy`;
            const mode = String(req?.mode || 'skip_existing');
            const addedId = -768677056;
            if (!state.hierarchyNodes.some((n) => n.id === addedId)) {
              state.hierarchyNodes.push({
                id: addedId,
                name: 'CWHvm1/03',
                cleanName: 'CWHvm1/03',
                parent: -1316663489,
                level: 11,
                rankName: 'SiteSeries',
                depth: 2,
                isBreakpoint: false,
              });
            }
            state.historySeq += 1;
            return {
              contextId: ctxId,
              targetHierarchy: state.activeHierarchy,
              targetTable: `${state.activeHierarchy}_Hierarchy`,
              sourceTable,
              mode,
              addedCount: 1,
              overwrittenCount: mode === 'overwrite_existing' ? 1 : 0,
              skippedCount: mode === 'overwrite_existing' ? 0 : 1,
              conflicts: [
                {
                  sourceId: -768677055,
                  sourceName: 'CWHvm1/01',
                  targetId: -1316663488,
                  targetName: 'CWHvm1/01',
                  resolution: mode === 'overwrite_existing' ? 'overwritten' : 'skipped',
                  reason: 'Same parent + unit name already exists in target hierarchy',
                },
              ],
              historyId: state.historySeq,
              auditRowId: 820 + state.historySeq,
            };
          }
          case 'ClassificationService.ReviewProjectPlotProfile': {
            const cols = [
              { name: 'Order', declaredType: 'INTEGER' },
              { name: 'Table', declaredType: 'TEXT' },
              { name: 'Field', declaredType: 'TEXT' },
              { name: 'Operator', declaredType: 'TEXT' },
              { name: 'Layer', declaredType: 'TEXT' },
              { name: 'Species', declaredType: 'TEXT' },
              { name: 'Criteria', declaredType: 'TEXT' },
              { name: 'Operation', declaredType: 'TEXT' },
              { name: 'PlotCount', declaredType: 'INTEGER' },
            ];
            const makeRuleRow = (rowId, order, tbl, field, op, layer, spp, crit, operation) => ({
              rowId,
              cells: [
                makeCell('integer', String(order)),
                makeCell('text', tbl),
                makeCell('text', field),
                makeCell('text', op),
                layer ? makeCell('text', layer) : makeCell('null'),
                spp ? makeCell('text', spp) : makeCell('null'),
                makeCell('text', crit),
                makeCell('text', operation),
                makeCell('null'),
              ],
            });
            return {
              project: state.activeProject,
              table: `${state.activeProject}_Profile`,
              rules: {
                columns: cols,
                rows: [
                  makeRuleRow('1', 1, 'Env', 'Zone', '=', null, null, 'CWH', 'Add plots'),
                  makeRuleRow('2', 2, 'Humus', 'Horizon', 'Like', null, null, 'LFH*', 'Common plots'),
                  makeRuleRow('3', 3, 'Admin', 'SitePlotQuality', '=', null, null, 'Good', 'Common plots'),
                ],
              },
              descriptions: { columns: [], rows: [] },
              source: buildProjectState().plotProfile,
            };
          }
          case 'ClassificationService.ListProjectPlotProfileChoices':
            return {
              envFields: ['Zone', 'SubZone', 'SiteSeries', 'Elevation', 'MoistureRegime', 'NutrientRegime'],
              humusFields: ['Horizon', 'UpperDepth', 'LowerDepth', 'VonPost', 'HumusFormpH'],
              mineralFields: ['Horizon', 'UpperDepth', 'LowerDepth', 'Texture', 'Colour', 'PercentCoarseFragsTotal'],
              adminFields: ['PlotQuality', 'SitePlotQuality', 'VegPlotQuality', 'SoilPlotQuality', 'EnteredBy'],
              species: [makeCell('text', 'TSUGHET'), makeCell('text', 'THUJPLI'), makeCell('text', 'VACCALA')],
            };
          case 'ClassificationService.ListProjectPlotProfileLumpTables':
            return [
              { role: 'Project', table: `${state.activeProject}_Lump`, location: `Project:${state.activeProject}_Lump`, rowCount: state.lumpRows.length },
              { role: 'None', table: 'None', location: 'None', rowCount: 0 },
            ];
          case 'ClassificationService.RunProjectPlotProfile': {
            const [, req] = args;
            const rows = req?.originalRules?.rows ?? [];
            const steps = rows.map((row, idx) => ({
              rowId: row.rowId,
              order: idx + 1,
              operation: idx === 0 ? 'Add plots' : 'Common plots',
              plotCount: idx === 0 ? 3 : 2,
              remaining: idx === 0 ? 3 : 2,
            }));
            return {
              project: state.activeProject,
              table: `${state.activeProject}_Profile`,
              su: state.activeSU,
              totalPlots: Object.keys(activePlotStore()).length,
              plotNumbers: ['0002801', '0002802'],
              steps,
            };
          }
          case 'ClassificationService.ListSpeciesAttributeFields':
            return [
              {
                field: 'Wetland_Ind',
                originalName: 'Wetland_Ind',
                shortName: 'Wetland_Ind',
                label: 'Wetland Indicator',
                sourceTable: 'USysSppAttributes',
                distinctValues: 5,
                populatedCount: 412,
              },
              {
                field: 'WeedStatus',
                originalName: 'WeedStatus',
                shortName: 'WeedStatus',
                label: 'Weed Status',
                sourceTable: 'USysSppAttributes',
                distinctValues: 4,
                populatedCount: 186,
              },
              {
                field: 'RedBlueList',
                originalName: 'RedBlueList',
                shortName: 'RedBlueList',
                label: 'Red / Blue Conservation List',
                sourceTable: 'USysSppAttributes',
                distinctValues: 3,
                populatedCount: 642,
              },
            ];
          case 'ClassificationService.ListSpeciesAttributeValues': {
            const [, fieldName] = args;
            if (fieldName === 'Wetland_Ind') {
              return [
                { value: '1', speciesCount: 124 },
                { value: '2', speciesCount: 98 },
                { value: '3', speciesCount: 190 },
              ];
            }
            return [{ value: 'Exotic', speciesCount: 92 }];
          }
          case 'ClassificationService.PreviewAttributeLump': {
            const [, req] = args;
            const target = String(req?.targetLumpCode || 'AQUATICS').trim().toUpperCase();
            return {
              field: req?.field || 'Wetland_Ind',
              operator: req?.operator || '=',
              targetLumpCode: target,
              matchedCount: 3,
              matches: [
                {
                  sppCode: 'LYSIAME',
                  targetLumpCode: target,
                  attributeValue: String(req?.value || '1'),
                  scientificName: 'Lysichiton americanus',
                  englishName: 'Skunk Cabbage',
                  lifeform: 7,
                  sourceCatalog: 'BCPlantTaxonomy v19',
                },
                {
                  sppCode: 'CARESIT',
                  targetLumpCode: target,
                  attributeValue: String(req?.value || '1'),
                  scientificName: 'Carex sitchensis',
                  englishName: 'Sitka Sedge',
                  lifeform: 6,
                  sourceCatalog: 'BCPlantTaxonomy v19',
                },
                {
                  sppCode: 'MENYTRI',
                  targetLumpCode: target,
                  attributeValue: String(req?.value || '1'),
                  scientificName: 'Menyanthes trifoliata',
                  englishName: 'Buckbean',
                  lifeform: 7,
                  sourceCatalog: 'BCPlantTaxonomy v19',
                },
              ],
            };
          }
          case 'ClassificationService.ApplyAttributeLump': {
            const [, tableName, req] = args;
            const target = String(req?.targetLumpCode || 'AQUATICS').trim().toUpperCase();
            const newEntries = [
              { sppCode: 'LYSIAME', scientificName: 'Lysichiton americanus', englishName: 'Skunk Cabbage', lifeform: 7 },
              { sppCode: 'CARESIT', scientificName: 'Carex sitchensis', englishName: 'Sitka Sedge', lifeform: 6 },
              { sppCode: 'MENYTRI', scientificName: 'Menyanthes trifoliata', englishName: 'Buckbean', lifeform: 7 },
            ];
            let inserted = 0;
            for (const entry of newEntries) {
              if (!state.lumpRows.some((r) => r.sppCode === entry.sppCode)) {
                state.lumpRows.push({
                  lumpCode: target,
                  sppCode: entry.sppCode,
                  use: true,
                  scientificName: entry.scientificName,
                  englishName: entry.englishName,
                  lifeform: entry.lifeform,
                  sourceCatalog: 'BCPlantTaxonomy v19',
                  lumpKnown: true,
                });
                inserted += 1;
              }
            }
            return {
              tableName: tableName || `${state.activeProject}_Lump`,
              targetLumpCode: target,
              matchedCount: newEntries.length,
              insertedCount: inserted,
              updatedCount: 0,
              skippedCount: newEntries.length - inserted,
              auditRowId: 901,
            };
          }
          case 'ClassificationService.ListUserSiteUnitList':
            return [];
          case 'ClassificationService.SearchBECUnits':
          case 'ClassificationService.SearchBECUnitPicker':
            return [
              {
                siteSeries: 'CWHvm1/01',
                longName: 'HwBa - Blueberry',
                scientificName: 'Tsuga heterophylla - Abies amabilis',
                zone: 'CWH',
                subZone: 'vm1',
                source: 'becdb_v13',
                maskValid: true,
              },
              {
                siteSeries: 'CWHvm1/03',
                longName: 'HwCw - Salal',
                scientificName: 'Tsuga heterophylla - Thuja plicata',
                zone: 'CWH',
                subZone: 'vm1',
                source: 'becdb_v13',
                maskValid: true,
              },
              {
                siteSeries: 'CWHvm1/05',
                longName: 'BaCw - Foamflower',
                scientificName: 'Abies amabilis - Thuja plicata',
                zone: 'CWH',
                subZone: 'vm1',
                source: 'becdb_v13',
                maskValid: true,
              },
            ];

          // --- VegetationReportService ---
          case 'VegetationReportService.GetSummaryVegetationPreferences':
            return {
              contextId: args?.[0] ?? state.contextId,
              values: { groupBy: 1, average: 1, display: 1, showClass: 10 },
            };
          case 'VegetationReportService.GetSummaryVegetationPresentationPreferences':
            return {
              contextId: args?.[0] ?? state.contextId,
              values: { constancy: false, showCommon: false, includeEnv: false },
            };
          case 'VegetationReportService.RenderSummaryVegetationHTMLReport':
            return {
              title: 'Summary Vegetation Report',
              project: state.activeProject,
              scopeLabel: `SU: ${state.activeSU}`,
              unitCount: 2,
              plotCount: 3,
              tableCount: 1,
              html: '<!doctype html><html><body><h1>Summary Vegetation Report</h1><p>TSUGHET — Western Hemlock</p></body></html>',
              suggestedFilename: `${state.activeProject}-summary-veg.html`,
              notice: '',
            };
          case 'VegetationReportService.PreviewSiteUnitExclusions': {
            const [ctxId, req] = args;
            const tree = buildSUTree(ctxId, '');
            const retainedUnits = tree.units.map((u) => ({ siteUnit: u.siteUnit, plotCount: u.plotCount }));
            return {
              contextId: ctxId,
              project: state.activeProject,
              su: state.activeSU,
              hierarchy: state.activeHierarchy,
              exclusions: {
                appliedRules: req?.rules ?? [],
                totalPlotsBefore: tree.totalAssigned,
                retainedPlots: tree.totalAssigned,
                excludedPlots: 0,
                retainedUnits,
                excludedUnits: [],
              },
            };
          }

          // --- EnvironmentReportService ---
          case 'EnvironmentReportService.GetSpreadsheetAppPreference':
            return { programPath: '', autoOpenExports: true };
          case 'EnvironmentReportService.BuildSUsWithPlotsReport': {
            const [ctxId, req] = args;
            const title = req?.title || 'Table of Site Units with Plots';
            return {
              contextId: ctxId,
              title,
              project: state.activeProject,
              su: state.activeSU,
              scopeLabel: `Site Unit Table: ${state.activeSU}_SU`,
              fallbackNotice: '',
              totalUnits: 2,
              totalAssignedPlots: 3,
              totalProjectPlots: 4,
              unassignedCount: req?.includeUnassigned ? 1 : 0,
              unassignedPlots: req?.includeUnassigned ? ['0002803'] : [],
              excludedUnitCount: 0,
              excludedPlotCount: 0,
              appliedExclusions: [],
              rows: [
                {
                  siteUnit: 'CWHvm1/01',
                  unitName: 'HwBa - Blueberry',
                  nameSource: 'master',
                  plotCount: 2,
                  plotNumbers: ['00337', '0002801'],
                  plotList: '00337, 0002801',
                },
                {
                  siteUnit: 'CWHvm1/05',
                  unitName: 'BaCw - Foamflower',
                  nameSource: 'master',
                  plotCount: 1,
                  plotNumbers: ['0002802'],
                  plotList: '0002802',
                },
              ],
            };
          }
          case 'EnvironmentReportService.RenderSUsWithPlotsHTML': {
            const [, req] = args;
            const title = req?.title || 'Table of Site Units with Plots';
            return {
              title,
              project: state.activeProject,
              scopeLabel: `Site Unit Table: ${state.activeSU}_SU`,
              unitCount: 2,
              plotCount: 3,
              tableCount: 1,
              html: `<!doctype html><html><body><h1>${title}</h1><table><tr><td>CWHvm1/01</td><td>HwBa - Blueberry</td><td>00337, 0002801</td></tr></table></body></html>`,
              suggestedFilename: `${state.activeProject}-sus-with-plots.html`,
              notice: '',
            };
          }
          case 'EnvironmentReportService.ExportSUsWithPlotsWorkbook': {
            const [, req] = args;
            return {
              title: req?.title || 'Table of Site Units with Plots',
              project: state.activeProject,
              scopeLabel: `Site Unit Table: ${state.activeSU}_SU`,
              unitCount: 2,
              plotCount: 3,
              path: `/synthetic/exports/${state.activeProject}-sus-with-plots.xlsx`,
              sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
              bytes: 18432,
              preferencesSaved: true,
              openedInSpreadsheet: false,
            };
          }

          // --- ImportExportService (Lump Editor) ---
          case 'ImportExportService.DiscoverLumpTables':
            return [
              {
                name: `${state.activeProject}_Lump`,
                tableName: `${state.activeProject}_Lump`,
                databasePath: state.projectPath,
                isActiveProject: true,
                metadataVersion: 'VP08',
                rowCount: state.lumpRows.length,
                activeCount: state.lumpRows.filter((r) => r.use).length,
                distinctLumpCodes: new Set(state.lumpRows.map((r) => r.lumpCode)).size,
              },
            ];
          case 'ImportExportService.ListLumpPresets':
            return [
              {
                id: 'BEC_Provincial_Correlation_2026',
                title: 'BEC Provincial Correlation (2026)',
                description: 'Standard BC BEC correlation lumping preset',
                spec: {
                  preset: 'BEC_Provincial_Correlation_2026',
                  collapseInfraspecific: true,
                  collapseSeedlingAndDeadSuffixes: true,
                  scopeToProjectSpecies: true,
                },
              },
            ];
          case 'ImportExportService.GetLumpTableRows':
            return structuredClone(state.lumpRows);
          case 'ImportExportService.PreviewLumpImpact':
            return {
              tableName: `${state.activeProject}_Lump`,
              databasePath: state.projectPath,
              totalPlots: Object.keys(activePlotStore()).length,
              distinctRawSpecies: 8,
              distinctFoldedSpecies: 6,
              speciesFoldedCount: 2,
              rawObservations: 14,
              foldedObservations: 12,
              mergedCells: 2,
              cappedCells: 0,
              coverCap: 99,
              groups: [],
            };

          // --- PictureService (Bulk Photo Folder Importer) ---
          case 'PictureService.GetMetadata': {
            const [ctxId, plotNumber] = args;
            const importedForPlot = (state.bulkImportedPhotos ?? []).filter(
              (item) => item.plotNumber === String(plotNumber ?? '')
            );
            return {
              contextId: ctxId,
              project: state.activeProject,
              plotNumber: String(plotNumber ?? ''),
              records: {
                columns: [
                  { name: 'ID', declaredType: 'INTEGER' },
                  { name: 'PicDir', declaredType: 'TEXT' },
                  { name: 'PicName', declaredType: 'TEXT' },
                  { name: 'PlotNumber', declaredType: 'TEXT' },
                  { name: 'PicComment', declaredType: 'TEXT' },
                ],
                rows: importedForPlot.map((item) => ({
                  rowId: String(item.id),
                  cells: [
                    makeCell('integer', String(item.id)),
                    makeCell('text', item.picDir),
                    makeCell('text', item.picName),
                    makeCell('text', item.plotNumber),
                    makeCell('text', 'Bulk imported from field folder'),
                  ],
                })),
              },
            };
          }
          case 'PictureService.GetPictureOptions':
            return {
              pictureLibraryPath: '/synthetic/vpro/pics/VPics.db',
              childDirectory: '/synthetic/vpro/pics/images',
              managerDirectory: '/synthetic/vpro/pics/images',
              effectiveLibraryPath: '/synthetic/vpro/pics/VPics.db',
              effectiveChildDirectory: '/synthetic/vpro/pics/images',
              effectiveManagerDirectory: '/synthetic/vpro/pics/images',
              defaultLibraryPath: '/synthetic/vpro/pics/VPics.db',
              defaultImagesDirectory: '/synthetic/vpro/pics/images',
              envOverride: false,
            };
          case 'PictureService.ScanBulkPhotoFolder': {
            const [, req] = args;
            const folderPath = req?.folderPath || '/synthetic/field-photos/2026-cwh';
            return {
              folderPath,
              project: state.activeProject,
              recursive: Boolean(req?.recursive),
              totalFilesScanned: 4,
              matched: [
                {
                  sourcePath: `${folderPath}/00337-1.jpg`,
                  relativePath: '00337-1.jpg',
                  fileName: '00337-1.jpg',
                  folderPath,
                  plotNumber: '00337',
                  sequenceLabel: '1',
                  matchKind: 'exact',
                  mime: 'image/jpeg',
                  width: 4032,
                  height: 3024,
                  fileSize: 1845200,
                  sha256: 'aa11bb22cc33dd44',
                },
                {
                  sourcePath: `${folderPath}/0002801-1.jpg`,
                  relativePath: '0002801-1.jpg',
                  fileName: '0002801-1.jpg',
                  folderPath,
                  plotNumber: '0002801',
                  sequenceLabel: '1',
                  matchKind: 'exact',
                  mime: 'image/jpeg',
                  width: 4032,
                  height: 3024,
                  fileSize: 1620400,
                  sha256: 'ee55ff6677889900',
                },
              ],
              alreadyImported: [
                {
                  sourcePath: `${folderPath}/0002802-1.jpg`,
                  relativePath: '0002802-1.jpg',
                  fileName: '0002802-1.jpg',
                  folderPath,
                  plotNumber: '0002802',
                  sequenceLabel: '1',
                  matchKind: 'exact',
                  mime: 'image/jpeg',
                  width: 4032,
                  height: 3024,
                  fileSize: 1510000,
                  sha256: '1122334455667788',
                  duplicateReason: 'Identical SHA-256 already linked to plot 0002802',
                },
              ],
              unmatched: [
                {
                  sourcePath: `${folderPath}/camp_lunch.jpg`,
                  relativePath: 'camp_lunch.jpg',
                  fileName: 'camp_lunch.jpg',
                  parsedPlotHint: 'camp_lunch',
                  reason: 'Filename does not match any PlotNumber in Sample',
                },
              ],
            };
          }
          case 'PictureService.ImportBulkPhotos': {
            const [, req] = args;
            const confirmed = Array.isArray(req?.confirmed) ? req.confirmed : [];
            const imported = confirmed.map((c, idx) => ({
              id: 700 + idx,
              plotNumber: c.plotNumber,
              picDir: req?.folderPath || '/synthetic/field-photos/2026-cwh',
              picName: c.fileName,
              sha256: c.sha256,
              width: c.width,
              height: c.height,
            }));
            state.bulkImportedPhotos = imported;
            return {
              batchId: 'batch-optc-001',
              undoGroupId: 'undo-optc-001',
              project: state.activeProject,
              importedCount: confirmed.length,
              skippedCount: 0,
              imported,
              errors: [],
            };
          }
          case 'PictureService.UndoBulkPhotoImport': {
            const [, batchId] = args;
            const removedCount = Array.isArray(state.bulkImportedPhotos) ? state.bulkImportedPhotos.length : 2;
            state.bulkImportedPhotos = [];
            return {
              batchId: String(batchId || 'batch-optc-001'),
              undoGroupId: 'undo-optc-001',
              removedCount,
            };
          }

          // --- DatasheetService ---
          case 'DatasheetService.ListDatasheetAllTables': {
            const count = Object.keys(activePlotStore()).length;
            const keys = [
              'Env',
              'Admin',
              'Veg',
              'Humus',
              'Mineral',
              'Other',
              'SU',
              'Lump',
              'Hierarchy',
              'Audit',
              'Metadata',
            ];
            return keys.map((key) => ({
              key,
              label: key,
              role: key,
              tableName: `${state.activeProject}_${key}`,
              pinnedColumn: 'PlotNumber',
              available: true,
              editable: key !== 'Audit' && key !== 'Metadata',
              readOnly: key === 'Audit' || key === 'Metadata',
              rowCount: key === 'Env' || key === 'Admin' ? count : key === 'Veg' ? 5 : 2,
              columns: ENV_DATASHEET_COLUMNS,
            }));
          }
          case 'DatasheetService.GetDatasheetPage': {
            const [ctxId, req] = args;
            return buildDatasheetPage(ctxId, req);
          }

          default:
            unhandledCalls.push({ methodName, args });
            return null;
        }
      }

      window.__VPRO_E2E_MOCK__ = {
        copiedTexts,
        openedUrls,
        rpcCalls,
        unhandledCalls,
        getState: () => structuredClone(state),
      };

      window.fetch = async (input, init) => {
        const url = typeof input === 'string' ? input : input instanceof Request ? input.url : String(input);
        let pathname = '';
        try {
          pathname = new URL(url, window.location.origin).pathname;
        } catch {
          pathname = url;
        }

        if (pathname === '/wails/custom.js') {
          return new Response(null, { status: 204 });
        }

        if (pathname === '/wails/runtime') {
          const payload = init?.body ? JSON.parse(String(init.body)) : {};
          const { object, method, args } = payload;

          // Wails v3 objectNames: Call=0, Clipboard=1, Application=2, Events=3, ContextMenu=4,
          // Dialog=5, Window=6, Screens=7, System=8, Browser=9, CancelCall=10
          if (object === 0) {
            const rpcName =
              args?.methodName ||
              (args?.methodID !== undefined ? rpcIdMap[String(args.methodID)] : undefined) ||
              `UNKNOWN_ID_${args?.methodID}`;
            try {
              const result = handleRpc(rpcName, Array.isArray(args?.args) ? args.args : []);
              return new Response(JSON.stringify(result === undefined ? null : result), {
                status: 200,
                headers: { 'Content-Type': 'application/json' },
              });
            } catch (err) {
              return new Response(err instanceof Error ? err.message : String(err), {
                status: 422,
                headers: { 'Content-Type': 'text/plain; charset=utf-8' },
              });
            }
          }

          if (object === 9) {
            // Browser.OpenURL
            if (args?.url) openedUrls.push(String(args.url));
            return new Response('null', { status: 200, headers: { 'Content-Type': 'application/json' } });
          }

          if (object === 1) {
            // Clipboard
            if (method === 0 && args?.text !== undefined) copiedTexts.push(String(args.text));
            return new Response(JSON.stringify(copiedTexts[copiedTexts.length - 1] ?? ''), {
              status: 200,
              headers: { 'Content-Type': 'application/json' },
            });
          }

          // CancelCall (10), Events (3), Window (6), System (8), etc.
          return new Response('null', {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          });
        }

        return nativeFetch(input, init);
      };
    },
    { rpcIdMap: RPC_ID_MAP, siviBoundFields: SIVI_BOUND_FIELDS, helpBundle: HELP_BUNDLE }
  );
}

async function bootDesktopShell(page) {
  await installDesktopWailsMock(page);
  await page.goto('/', { waitUntil: 'domcontentloaded' });
  await expect(page.locator('header.topbar [data-brand-home]')).toBeVisible();
  await expect(page.locator('header.topbar .topbar-context')).toContainText('Sample');
}

async function openFormsMenuItem(page, navItem) {
  const formsSummary = page.locator('details[data-nav-group="Forms"] > summary');
  await formsSummary.click();
  const item = page.locator(`details[data-nav-group="Forms"] [data-nav-item="${navItem}"]`);
  await expect(item).toBeVisible();
  await expect(item).toBeEnabled();
  await item.click();
}

test.describe('VPro 2.0 Desktop Shell E2E (Chromium)', () => {
  test('1. Header, Work Space, Top-Level SU / Hierarchy Tab, Navigation History & View Preservation on Context Switch', async ({
    page,
  }) => {
    const watcher = attachRuntimeWatchers(page);
    await bootDesktopShell(page);

    // Work Space toggle sits directly beside Forms on the same top navigation row.
    const workSpaceBtn = page.locator('[data-workspace-toggle]');
    const formsSummary = page.locator('details[data-nav-group="Forms"] > summary');
    const suTopTab = page.locator('[data-nav-top="SU / Hierarchy"]');
    const authPill = page.locator('header.topbar [data-ws-auth-card]');
    const homeLogo = page.locator('header.topbar [data-brand-home]');
    const backBtn = page.locator('[data-nav-history-back]');
    const forwardBtn = page.locator('[data-nav-history-forward]');

    await expect(workSpaceBtn).toBeVisible();
    await expect(workSpaceBtn).toContainText('Work Space');
    await expect(formsSummary).toBeVisible();
    await expect(suTopTab).toBeVisible();
    await expect(authPill).toBeVisible();
    await expect(authPill).toContainText('Will MacKenzie');
    await expect(homeLogo).toBeVisible();
    await expect(backBtn).toBeDisabled();
    await expect(forwardBtn).toBeDisabled();

    // Verify geometric adjacency: Work Space toggle immediately precedes Forms in top nav.
    const wsBox = await workSpaceBtn.boundingBox();
    const formsBox = await formsSummary.boundingBox();
    expect(wsBox).not.toBeNull();
    expect(formsBox).not.toBeNull();
    expect(wsBox.x + wsBox.width).toBeLessThanOrEqual(formsBox.x + 24);
    expect(Math.abs(wsBox.y - formsBox.y)).toBeLessThan(10);

    // Sign-in pill sits in top header, NOT inside the Work Space sidebar; Work Space toggle collapses & re-expands.
    await expect(page.locator('#project-context')).toBeVisible();
    await expect(page.locator('#project-context [data-ws-auth-card]')).toHaveCount(0);
    await workSpaceBtn.click();
    await expect(page.locator('#project-context')).toBeHidden();
    await workSpaceBtn.click();
    await expect(page.locator('#project-context')).toBeVisible();

    // Navigate to top-level SU / Hierarchy tab and verify Back/Forward history + Alt+[ / Alt+].
    await suTopTab.click();
    await expect(page.getByRole('heading', { name: /Classification Explorer/i })).toBeVisible();
    await expect(suTopTab).toHaveAttribute('aria-current', 'page');
    await expect(backBtn).toBeEnabled();

    // Go back with Alt+[ -> Workspace Home, then Forward with Alt+] -> SU / Hierarchy.
    await page.keyboard.press('Alt+[');
    await expect(page.locator('[data-nav-top="SU / Hierarchy"]')).not.toHaveAttribute('aria-current', 'page');
    await expect(forwardBtn).toBeEnabled();

    await page.keyboard.press('Alt+]');
    await expect(page.getByRole('heading', { name: /Classification Explorer/i })).toBeVisible();

    // Switching active SU and active Project inside Work Space MUST keep user on Classification Explorer!
    if (!(await page.locator('#project-context').isVisible())) {
      await workSpaceBtn.click();
    }
    await page.locator('#active-su').selectOption('1'); // SIBEC_Units
    await expect(page.getByRole('heading', { name: /Classification Explorer/i })).toBeVisible();
    await expect(page.locator('.vpro-cls-header')).toContainText('SU: SIBEC_Units');

    await page.locator('#active-project').selectOption('1'); // SIBEC
    await expect(page.getByRole('heading', { name: /Classification Explorer/i })).toBeVisible();
    await expect(page.locator('header.topbar .topbar-context')).toContainText('SIBEC');
    await expect(page.locator('.vpro-cls-header')).toContainText('Project: SIBEC');

    // Clickable VPro Home logo returns cleanly to Workspace Home.
    await homeLogo.click();
    await expect(page.locator('[data-nav-top="SU / Hierarchy"]')).not.toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('heading', { name: /Classification Explorer/i })).toHaveCount(0);

    await watcher.assertClean('Test 1: Header, Work Space, SU/Hierarchy, History & Context Switch');
  });

  test('2. FS882 Classic Form Record 1 Default, Paper Layout, LibraryCombobox, USysAllSpecs, On-Demand Review & Shortcuts', async ({
    page,
  }) => {
    const watcher = attachRuntimeWatchers(page);
    await bootDesktopShell(page);

    // Open FS882 Classic Form from Forms menu — must open directly on Record 1 ('0002801'), never PLOT: (New).
    await openFormsMenuItem(page, 'fs882');
    const siteCard = page.locator('[data-classic-card="site"]');
    await expect(siteCard).toBeVisible();
    await expect(page.locator('#classic-plotNumber')).toHaveValue('0002801');
    await expect(siteCard).toContainText('PLOT: 0002801');
    await expect(siteCard).not.toContainText('PLOT: (New)');
    await expect(page.locator('[data-record-index-input]')).toHaveValue('1');

    // Verify 2 major paper chunks + bottom office section on Card 1.
    await expect(page.locator('[data-classic-site-chunk="1"]')).toBeVisible();
    await expect(page.locator('[data-classic-site-chunk="2"]')).toBeVisible();
    await expect(page.locator('[data-classic-office-section]')).toBeVisible();

    // LibraryCombobox: closed input displays ONLY short code ('4'), opening shows 'code — description',
    // and non-standard free text is permitted without blocking save.
    const smrInput = page.locator('#classic-moistureRegime');
    await expect(smrInput).toHaveValue('4');
    await page.locator('[data-combo-toggle="classic-moistureRegime-listbox"]').dispatchEvent('mousedown');
    const smrListbox = page.locator('#classic-moistureRegime-listbox');
    await expect(smrListbox).toBeVisible();
    await expect(smrListbox).toContainText('4');
    await expect(smrListbox).toContainText('— Mesic');
    await page.keyboard.press('Escape');
    await expect(smrListbox).toBeHidden();

    // Enter non-standard custom code ('4x') and confirm partial/custom save via Ctrl+S shows Saved badge.
    await smrInput.fill('4x');
    await expect(smrListbox).toContainText(/No standard code matches "4x"/i);
    await page.keyboard.press('Escape');

    // On-demand Review Plot runs without blocking partial saves.
    const reviewBtn = page.locator('[data-lmh25-review-plot]');
    await expect(reviewBtn).toBeVisible();
    await reviewBtn.click();
    await expect(page.locator('[data-lmh25-status-badge]')).toBeVisible();
    await expect(page.locator('[data-smr-badge]')).toContainText('4 (Mesic)');

    // Save cleanly via Ctrl+S and verify Saved badge appears.
    await page.keyboard.press('Control+s');
    await expect(page.locator('[data-fs882-saved-badge]')).toBeVisible();
    await expect(page.locator('[data-fs882-saved-badge]')).toContainText('Saved');

    // Capture visual verification screenshot #1: FS882 Classic (Header + Record 1 + 2 chunks + short-code comboboxes + Review Plot).
    await smrInput.fill('4');
    await page.keyboard.press('Escape');
    await page.keyboard.press('Control+s');
    await expect(page.locator('[data-fs882-saved-badge]')).toBeVisible();
    await maybeCaptureScreenshot(page, 'fs882_classic.png');

    // Side-by-Side layout defaults to Card 1: Site + Card 3: Vegetation.
    await page.locator('[data-layout-mode="side-by-side"]').click();
    await expect(page.locator('[data-split-left-select]')).toHaveValue('site');
    await expect(page.locator('[data-classic-card="site"]')).toBeVisible();
    await expect(page.locator('[data-classic-card="veg"]')).toBeVisible();

    // Card 3 displays inline USysAllSpecs species combobox + read-only botanical name.
    const vegCard = page.locator('[data-classic-card="veg"]');
    await expect(vegCard.locator('[data-species-botanical-name="101"]')).toHaveText('Tsuga heterophylla');
    await vegCard.locator('[data-species-cell="101"] [data-species-combo-toggle]').dispatchEvent('mousedown');
    const speciesPopup = page.locator('[data-veg-species-popup]');
    await expect(speciesPopup).toBeVisible();
    await expect(speciesPopup).toContainText('TSUGHET');
    await expect(speciesPopup).toContainText('Tsuga heterophylla');
    await page.keyboard.press('Escape');

    // Keyboard shortcuts: Alt+1..Alt+4 switch cards cleanly (including Card 4 Mensuration).
    await page.keyboard.press('Alt+4');
    await expect(page.locator('[data-fs882-card-tab="mensuration"]')).toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('combobox', { name: 'Tree species row 1' })).toHaveValue('Hw');
    await expect(page.getByRole('textbox', { name: 'DBH row 1' })).toHaveValue('52.4');

    await page.keyboard.press('Alt+2');
    await expect(page.locator('[data-fs882-card-tab="soils"]')).toHaveAttribute('aria-current', 'page');

    await page.keyboard.press('Alt+3');
    await expect(page.locator('[data-fs882-card-tab="veg"]')).toHaveAttribute('aria-current', 'page');

    await page.keyboard.press('Alt+1');
    await expect(page.locator('[data-fs882-card-tab="site"]')).toHaveAttribute('aria-current', 'page');

    // Ctrl+F focuses record search, Ctrl+G focuses record jump, Alt+ArrowRight steps to Record 2 ('0002802').
    await page.keyboard.press('Control+f');
    await expect(page.locator('[data-record-search-input]')).toBeFocused();

    await page.keyboard.press('Control+g');
    await expect(page.locator('[data-record-index-input]')).toBeFocused();

    await page.keyboard.press('Alt+ArrowRight');
    await expect(page.locator('#classic-plotNumber')).toHaveValue('0002802');
    await expect(page.locator('[data-record-index-input]')).toHaveValue('2');

    await watcher.assertClean('Test 2: FS882 Classic Form, Comboboxes, USysAllSpecs, Review & Shortcuts');
  });

  test('3. Project Metadata Unblock (Zero False Draft Unsaved Trap) & SIVI Field Card Form Toggle', async ({
    page,
  }) => {
    const watcher = attachRuntimeWatchers(page);
    await bootDesktopShell(page);

    // Open Project Metadata directly from Forms menu without needing a clean-plot lock first.
    await openFormsMenuItem(page, 'metadata');
    const metadataHost = page.locator('[data-standalone-metadata-host]');
    const metadataEditor = page.locator('[data-metadata-editor]');
    await expect(metadataHost).toBeVisible();
    await expect(metadataEditor).toBeVisible();
    await expect(metadataEditor).toContainText('SAMPLE-2026');
    await expect(metadataEditor).toContainText('Sample Regional BEC Survey');

    // Close cleanly with zero false Draft Unsaved trap or modal block.
    const closeMetadataBtn = metadataEditor.getByRole('button', { name: /^Close$/i });
    await expect(closeMetadataBtn).toBeEnabled();
    await closeMetadataBtn.click();
    await expect(metadataHost).toHaveCount(0);
    await expect(page.locator('[role="alert"]')).toHaveCount(0);

    // Open SIVI Field Card Form from Forms menu and toggle Field Card / Compact Table.
    await openFormsMenuItem(page, 'sivi');
    const siviPanel = page.locator('[data-sivi-parent-panel]');
    await expect(siviPanel).toBeVisible();
    await expect(siviPanel).toHaveAttribute('data-sivi-layout', 'card');
    await expect(siviPanel).toContainText('PLOT 0002801');

    const tableToggle = siviPanel.locator('[data-sivi-view-mode="table"]');
    const cardToggle = siviPanel.locator('[data-sivi-view-mode="card"]');
    await tableToggle.click();
    await expect(siviPanel).toHaveAttribute('data-sivi-layout', 'table');
    await expect(tableToggle).toHaveAttribute('aria-pressed', 'true');

    await cardToggle.click();
    await expect(siviPanel).toHaveAttribute('data-sivi-layout', 'card');
    await expect(cardToggle).toHaveAttribute('aria-pressed', 'true');

    await watcher.assertClean('Test 3: Project Metadata Unblock & SIVI Field Card Form');
  });

  test('4. SU / Hierarchy Tree (+ Add Site Unit & Context Menu), Flat SU Table (TSV Paste) & Compact Universal Datasheet', async ({
    page,
  }) => {
    const watcher = attachRuntimeWatchers(page);
    await bootDesktopShell(page);

    // Navigate to top-level SU / Hierarchy tab.
    await page.locator('[data-nav-top="SU / Hierarchy"]').click();
    await expect(page.getByRole('heading', { name: /Classification Explorer/i })).toBeVisible();

    // Inline + Add Site Unit creates a working folder directly in the tree.
    await page.locator('[data-add-site-unit-btn]').click();
    const inlineForm = page.locator('[data-inline-site-unit-form]');
    await expect(inlineForm).toBeVisible();
    await inlineForm.locator('input[type="text"]').fill('CWHvm1/03');
    await inlineForm.getByRole('button', { name: /Add Unit/i }).click();
    await expect(inlineForm).toHaveCount(0);
    await expect(page.locator('[role="tree"]')).toContainText('CWHvm1/03');

    // Right-click on a Site Unit folder opens the context menu.
    const unitFolder = page.locator('[data-tree-item-id="unit::CWHvm1/01"]');
    await expect(unitFolder).toBeVisible();
    await unitFolder.click({ button: 'right' });
    const ctxMenu = page.locator('[data-su-context-menu]');
    await expect(ctxMenu).toBeVisible();
    await expect(ctxMenu).toContainText(/Add New Site Unit/i);
    await page.keyboard.press('Escape');
    await expect(ctxMenu).toHaveCount(0);

    // Switch to Flat SU Table (2-column grid), paste TSV rows, and save cleanly.
    await page.getByRole('tab', { name: /Flat SU Table/i }).click();
    const flatPane = page.locator('[data-flat-su-table]');
    await expect(flatPane).toBeVisible();
    const firstPlotCell = flatPane.locator('input[data-flatsu-row="0"][data-flatsu-col="0"]');
    await expect(firstPlotCell).toHaveValue('0002801');

    // Paste a 2-column TSV payload updating Plot 0002801 and adding Plot 0002803.
    await firstPlotCell.click();
    await firstPlotCell.evaluate((el) => {
      const dt = new DataTransfer();
      dt.setData('text/plain', '0002801\tCWHvm1/01\n0002802\tCWHvm1/05\n0002803\tCWHvm1/03');
      el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
    });
    const saveFlatBtn = flatPane.locator('[data-flatsu-save-btn]');
    await expect(saveFlatBtn).toBeEnabled();
    await saveFlatBtn.click();
    await expect(page.locator('.vpro-cls-status')).toContainText(/Saved/i);
    await expect(flatPane.locator('input[data-flatsu-row="2"][data-flatsu-col="0"]')).toHaveValue('0002803');
    await expect(flatPane.locator('input[data-flatsu-row="2"][data-flatsu-col="1"]')).toHaveValue('CWHvm1/03');

    // Capture visual verification screenshot #2: SU / Hierarchy top-level tab + Flat SU Table.
    await maybeCaptureScreenshot(page, 'su_flat_and_tree.png');

    // Navigate to Universal Datasheet Grid: verify Compact/Ultra-Compact density switcher & clean YYYY-MM-DD dates.
    await openFormsMenuItem(page, 'datasheet');
    const dsRoot = page.locator('[data-tour="datasheet-grid-root"]');
    await expect(dsRoot).toBeVisible();
    const densitySwitcher = dsRoot.locator('[data-datasheet-density-switcher]');
    await expect(densitySwitcher).toBeVisible();

    const viewport = dsRoot.locator('[data-datasheet-density]');
    await expect(viewport).toHaveAttribute('data-datasheet-density', 'compact');

    // Verify raw '2026-07-14 00:00:00' renders cleanly as '2026-07-14' with zero midnight timestamp.
    const dateCell = dsRoot.locator('input[data-grid-row="0"][data-grid-col="2"]');
    await expect(dateCell).toHaveValue('2026-07-14');

    // Switch to Ultra density and confirm data-datasheet-density updates.
    await densitySwitcher.getByRole('button', { name: /Ultra/i }).click();
    await expect(viewport).toHaveAttribute('data-datasheet-density', 'ultra');

    await watcher.assertClean('Test 4: SU Tree, Flat SU Table TSV Paste & Compact Universal Datasheet');
  });

  test('5. User Settings Modal (Ctrl+,), Direct-to-GitHub Feedback Modal (Sanitized Diagnostics) & Command Palette (Ctrl+K)', async ({
    page,
  }) => {
    const watcher = attachRuntimeWatchers(page);
    await bootDesktopShell(page);

    // 1. Ctrl+, opens User Settings Modal (Data Dir + R Path + Test R Path).
    await page.keyboard.press('Control+,');
    const settingsModal = page.locator('[data-user-settings-modal]');
    await expect(settingsModal).toBeVisible();
    await expect(settingsModal.locator('[data-settings-datadir-input]')).toBeVisible();
    await expect(settingsModal.locator('[data-settings-rscript-input]')).toBeVisible();
    await expect(settingsModal.locator('[data-settings-detected-rscript]')).toContainText('/usr/bin/Rscript');

    await settingsModal.locator('[data-settings-test-r]').click();
    const rTestResult = settingsModal.locator('[data-settings-r-test-result="ok"]');
    await expect(rTestResult).toBeVisible();
    await expect(rTestResult).toContainText('Rscript (R) version 4.4.2');
    await settingsModal.locator('[data-settings-close]').click();
    await expect(settingsModal).toHaveCount(0);

    // 2. Command Palette (Ctrl+K): 1 clean FS882 item per plot (ZERO '[2-Page]'), plus Settings + Feedback.
    await page.keyboard.press('Control+k');
    const palette = page.locator('[data-command-palette]');
    await expect(palette).toBeVisible();
    const paletteInput = palette.locator('[data-command-palette-input]');

    await paletteInput.fill('0002801');
    const matchingPlotItems = palette.locator('[role="option"]', { hasText: '0002801' });
    await expect(matchingPlotItems).toHaveCount(1);
    await expect(palette).not.toContainText('[2-Page]');

    await paletteInput.fill('Settings');
    await expect(palette.locator('[role="option"]', { hasText: /Settings \/ Preferences/i })).toBeVisible();

    await paletteInput.fill('Feedback');
    await expect(palette.locator('[role="option"]', { hasText: /Send Feedback \/ Report Issue/i })).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(palette).toHaveCount(0);

    // 3. Header Feedback button opens FeedbackModal with sanitized diagnostics (os/arch, active view, zero PII/paths),
    // Bug/Improvement toggle, and offline copy.
    await page.locator('[data-desktop-feedback-button]').click();
    const feedbackModal = page.locator('[data-feedback-modal]');
    await expect(feedbackModal).toBeVisible();

    // Expand Sanitized Diagnostics Preview and verify os/arch + active view + zero PlotNumbers or file paths.
    const diagDetails = feedbackModal.locator('[data-feedback-diagnostics]');
    await diagDetails.locator('summary').click();
    await expect(diagDetails).toContainText(/linux/i);
    await expect(diagDetails).toContainText(/amd64/i);
    await expect(diagDetails).toContainText('Workspace Home');
    await expect(diagDetails).not.toContainText('0002801');
    await expect(diagDetails).not.toContainText('/home/ecologist');
    await expect(diagDetails).not.toContainText('Sample.db');

    // Toggle Bug <-> Improvement mode.
    const featureBtn = feedbackModal.locator('[data-feedback-mode="feature"]');
    const bugBtn = feedbackModal.locator('[data-feedback-mode="bug"]');
    await featureBtn.click();
    await expect(featureBtn).toHaveAttribute('aria-pressed', 'true');
    await expect(feedbackModal.locator('[data-feedback-persona-select]')).toBeVisible();
    await bugBtn.click();
    await expect(bugBtn).toHaveAttribute('aria-pressed', 'true');

    // Offline copy produces sanitized markdown report without PII/PlotNumbers/file paths.
    await feedbackModal.locator('[data-feedback-title-input]').fill('Verify sanitized desktop diagnostics');
    await feedbackModal
      .locator('[data-feedback-description-input]')
      .fill('Checking clean offline copy from Desktop Shell.');
    await feedbackModal.locator('[data-feedback-copy-report-btn]').click();
    await expect(feedbackModal.locator('[data-feedback-action-status]')).toContainText(/Copied sanitized report/i);

    const copiedReport = await page.evaluate(() => {
      const list = window.__VPRO_E2E_MOCK__?.copiedTexts ?? [];
      return list[list.length - 1] ?? '';
    });
    expect(copiedReport).toContain('linux');
    expect(copiedReport).toContain('amd64');
    expect(copiedReport).not.toContain('0002801');
    expect(copiedReport).not.toContain('/home/ecologist');

    // Capture visual verification screenshot #3: Direct-to-GitHub Feedback modal over desktop shell.
    await maybeCaptureScreenshot(page, 'feedback_and_settings.png');

    await feedbackModal.locator('[data-feedback-close]').click();
    await expect(feedbackModal).toHaveCount(0);

    await watcher.assertClean('Test 5: User Settings, Feedback Modal & Command Palette');
  });

  test('6. Help Drawer Section Deep-Linking, Search Jump, Show-Me-in-VPro & Screen-Aware Task Micro-Tours', async ({
    page,
  }) => {
    const watcher = attachRuntimeWatchers(page);
    await bootDesktopShell(page);

    // Navigate to FS882 first so screen-aware tour recommendation matches fs882
    await openFormsMenuItem(page, 'fs882');
    await expect(page.locator('[data-tour="fs882-form-root"]')).toBeVisible();

    // Open Help -> F1 LMH25 Guide, switch to User Guides, verify 7 guides & search section deep-linking
    await page.locator('details[data-nav-group="Help"] > summary').click();
    await page.locator('details[data-nav-group="Help"] button', { hasText: /F1 LMH25 Guide/i }).click();
    const drawer = page.locator('[data-help-drawer]');
    await expect(drawer).toBeVisible();
    await drawer.locator('[data-help-tab="guides"]').click();
    await expect(drawer.locator('[data-help-guides-panel]')).toBeVisible();

    // Search for "Golden Rules" and verify section-level deep link jumps directly to section
    const searchInput = drawer.locator('[data-help-search-input]');
    await searchInput.fill('Golden Rules');
    const guideHit = drawer.locator('[data-help-search-hit="migrating-from-vpro64"]').first();
    await expect(guideHit).toBeVisible();
    await guideHit.click();

    await expect(drawer.locator('[data-help-active-guide="migrating-from-vpro64"]')).toBeVisible();
    await expect(drawer.locator('[data-help-guide-toc]')).toBeVisible();
    const goldenSec = drawer.locator('[data-guide-section="three-golden-rules"]');
    await expect(goldenSec).toBeVisible();
    await expect(goldenSec).toContainText(/Master/i);

    await maybeCaptureScreenshot(page, 'help_guides_deeplink.png');

    // Click "Show me in VPro" from the guide section -> closes HelpDrawer and opens Tour at target step
    const showInVproBtn = goldenSec.locator('[data-help-show-in-vpro]');
    await expect(showInVproBtn).toBeVisible();
    await showInVproBtn.click();
    await expect(drawer).toHaveCount(0);

    const activeTour = page.locator('[data-onboarding-tour-active]');
    await expect(activeTour).toBeVisible();
    await expect(activeTour.locator('[data-tour-read-guide]')).toBeVisible();

    await maybeCaptureScreenshot(page, 'tour_micro_spotlight.png');

    // Click "Read Guide" from the active tour step -> returns straight to linked guide section
    await activeTour.locator('[data-tour-read-guide]').click();
    await expect(drawer).toBeVisible();
    await expect(drawer.locator('[data-help-guides-panel]')).toBeVisible();
    await drawer.locator('[data-help-drawer-close]').click();
    await expect(drawer).toHaveCount(0);

    // Navigate back to FS882 and open Tours catalog -> verify "Recommended for FS882 Plot Entry" & 8 Modules
    await openFormsMenuItem(page, 'fs882');
    await expect(page.locator('[data-tour="fs882-form-root"]')).toBeVisible();

    await page.locator('details[data-nav-group="Help"] > summary').click();
    await page.getByRole('menuitem', { name: 'Tours', exact: true }).click();
    const catalog = page.locator('[data-onboarding-tour-catalog]');
    await expect(catalog).toBeVisible();
    await expect(catalog).toContainText('8 Modules');
    const recommended = catalog.locator('[data-tour-recommended]');
    await expect(recommended).toBeVisible();
    await expect(recommended).toContainText(/FS882/i);

    await maybeCaptureScreenshot(page, 'tours_recommended_catalog.png');

    await catalog.getByRole('button', { name: /Close Guided Tours/i }).click();
    await expect(catalog).toHaveCount(0);

    await watcher.assertClean('Test 6: Bidirectional Guide<->Tour Deep-Linking & Micro-Tours');
  });

  test('7. Option C Parity & 50 F1 Field Cards (6-Table Profiling, Attribute Lumping, Hierarchy Bulk/Merge, Summary Veg, SUs with Plots, Bulk Photos & F1 Cards)', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    const watcher = attachRuntimeWatchers(page);
    await bootDesktopShell(page);

    // 7a. Open top-level Plot Profiling from main nav and verify all 6 tables + field choices populate cleanly.
    const profilingTopTab = page.locator('[data-nav-top="Plot Profiling"]');
    await expect(profilingTopTab).toBeVisible();
    await profilingTopTab.click();
    const profWorkspace = page.locator('[data-profile-workspace="standalone"]');
    await expect(profWorkspace).toBeVisible();
    await expect(profilingTopTab).toHaveAttribute('aria-current', 'page');

    const tableChoices = await page.locator('#profile-1-Table-choices option').evaluateAll((opts) =>
      opts.map((o) => o.value)
    );
    expect(tableChoices).toEqual(['Env', 'Veg', 'Lump', 'Humus', 'Mineral', 'Admin']);

    // Verify per-table field choices across all 6 tables via Review new profile rule proposal.
    await profWorkspace.getByRole('button', { name: /Review new profile rule/i }).click();
    const nullTableCheckbox = profWorkspace.getByLabel('NULL Table, new proposal');
    await nullTableCheckbox.uncheck();
    const newTableInput = page.locator('#new-profile-rule-Table');
    const getNewFieldChoices = () =>
      page.locator('#new-profile-rule-Field-choices option').evaluateAll((opts) => opts.map((o) => o.value));

    await newTableInput.fill('Env');
    expect(await getNewFieldChoices()).toContain('Elevation');
    await newTableInput.fill('Veg');
    expect(await getNewFieldChoices()).toEqual(['Species']);
    await newTableInput.fill('Lump');
    expect(await getNewFieldChoices()).toEqual(['LumpCode']);
    await newTableInput.fill('Humus');
    expect(await getNewFieldChoices()).toContain('VonPost');
    await newTableInput.fill('Mineral');
    expect(await getNewFieldChoices()).toContain('Texture');
    await newTableInput.fill('Admin');
    expect(await getNewFieldChoices()).toContain('PlotQuality');

    await profWorkspace.getByRole('button', { name: /Undo profile drafts/i }).click();
    await profWorkspace.getByRole('button', { name: /Reload profile review/i }).click();
    await profWorkspace.getByRole('button', { name: /Run stored profile preview/i }).click();
    await expect(profWorkspace).toContainText('0002801');
    await maybeCaptureOptcScreenshot(page, '01_plot_profiling_6tables.png');

    // 7b. Open Combine Species -> By Species Attribute -> Wetland_Ind -> preview -> Aquatics -> Apply to Lump Table.
    await page.locator('details[data-nav-group="Project Management"] > summary').click();
    await page.locator('details[data-nav-group="Project Management"] [data-nav-item="lump-editor"]').click();
    await expect(page.locator('[data-lump-editor]')).toBeVisible();

    await page.getByRole('tab', { name: 'By Species Attribute' }).click();
    const attrTab = page.locator('[data-lump-attributes-tab]');
    await expect(attrTab).toBeVisible();
    await attrTab.getByLabel('Species attribute field').selectOption('Wetland_Ind');
    await attrTab.getByLabel('Target LumpCode').fill('Aquatics');
    await attrTab.getByRole('button', { name: /Preview Matched Species/i }).click();

    const attrPreview = attrTab.locator('[data-attr-lump-preview]');
    await expect(attrPreview).toBeVisible();
    await expect(attrPreview).toContainText('LYSIAME');
    await expect(attrPreview).toContainText('AQUATICS');

    await attrTab.locator('[data-apply-attribute-lump]').click();
    const appliedNotice = attrTab.locator('[data-attr-lump-applied]');
    await expect(appliedNotice).toBeVisible();
    await expect(appliedNotice).toContainText('AQUATICS');
    await expect(appliedNotice).toContainText('Sample_Lump');
    await maybeCaptureOptcScreenshot(page, '02_lump_species_attributes.png');

    // 7c. Open SU / Hierarchy -> Hierarchy view with real negative Access Random AutoNumber node ID (-1316663489)
    //     and exercise Set/Clear Breaks on All Children, Save Hierarchy Under Break, and Merge Hierarchy.
    await page.locator('[data-nav-top="SU / Hierarchy"]').click();
    await expect(page.locator('[data-tour="classification-explorer-root"]')).toBeVisible();
    await page.getByRole('tab', { name: /Hierarchy Tree/i }).click();

    const negRootNode = page.locator('[role="treeitem"]', { hasText: '~CWHvm1' }).first();
    await expect(negRootNode).toBeVisible();
    await negRootNode.click();
    await expect(page.locator('.vpro-cls-card h3', { hasText: 'Selected Node #-1316663489' })).toBeVisible();

    // Set & Clear Breaks on All Children under negative node ID -1316663489
    await page.locator('[data-set-children-breaks]').click();
    await expect(page.locator('.vpro-cls-status')).toContainText(/2/i);
    await expect(page.locator('[role="tree"]')).toContainText('~CWHvm1/01');

    await page.locator('[data-clear-children-breaks]').click();
    await expect(page.locator('.vpro-cls-status')).toContainText(/2/i);

    // Save Hierarchy Under Break using negative rootNodeId -1316663489
    await page.locator('[data-save-hierarchy-under-break]').click();
    const saveUnderDialog = page.locator('[data-save-hierarchy-under-dialog]');
    await expect(saveUnderDialog).toBeVisible();
    await expect(saveUnderDialog).toContainText('-1316663489');
    await saveUnderDialog.getByLabel('New subtree hierarchy name').fill('CWHvm1_Subtree');
    await saveUnderDialog.getByLabel('Activate saved hierarchy').uncheck();
    await saveUnderDialog.locator('[data-confirm-save-under-node]').click();
    await expect(saveUnderDialog).toHaveCount(0);
    await expect(page.locator('.vpro-cls-status')).toContainText('CWHvm1_Subtree_Hierarchy');

    // Merge Hierarchy using availableHierarchies populated from shell ProjectState
    await page.locator('[data-open-merge-hierarchy]').click();
    const mergeDialog = page.locator('[data-merge-hierarchy-dialog]');
    await expect(mergeDialog).toBeVisible();
    const sourceSelect = mergeDialog.getByLabel('Source hierarchy selection');
    await expect(sourceSelect).toContainText('Regional_2026');
    await sourceSelect.selectOption('0');
    await mergeDialog.locator('[data-confirm-merge-hierarchy]').click();
    const mergeSummary = mergeDialog.locator('[data-hierarchy-merge-summary]');
    await expect(mergeSummary).toBeVisible();
    await expect(mergeSummary).toContainText('Regional_2026_Hierarchy');
    await expect(mergeSummary).toContainText('1 added');
    await expect(mergeSummary).toContainText('CWHvm1/01');
    await maybeCaptureOptcScreenshot(page, '03_hierarchy_bulk_merge.png');
    await mergeDialog.getByRole('button', { name: /^Close$/i }).click();

    // 7d. Open Summary Vegetation report -> verify Show: Class | Value and Use Constancy Format quick options.
    await page.locator('details[data-nav-group="Reports"] > summary').click();
    await page.locator('details[data-nav-group="Reports"] [data-nav-item="summary-vegetation"]').click();
    await expect(page.locator('[data-summary-veg-quick-options]')).toBeVisible();

    const displaySelect = page.locator('[data-quick-sv-display]');
    const showClassSelect = page.locator('[data-quick-sv-show-class]');
    const constancyCheck = page.locator('[data-quick-sv-constancy]');
    await expect(showClassSelect).toBeDisabled();
    await displaySelect.selectOption('d4'); // Prominence Class
    await expect(showClassSelect).toBeEnabled();
    await expect(showClassSelect).toContainText('Class');
    await expect(showClassSelect).toContainText('Value');
    await showClassSelect.selectOption('20');
    await expect(showClassSelect).toHaveValue('20');

    await constancyCheck.check();
    await expect(page.locator('[data-quick-sv-group]')).toHaveValue('g3');
    await expect(displaySelect).toHaveValue('d1');
    await expect(page.locator('[data-quick-sv-common]')).toBeDisabled();

    // 7e. Open Table of SUs with Plots from Reports menu -> verify literal leading-zero '00337', HTML preview & .xlsx export.
    await page.locator('details[data-nav-group="Reports"] > summary').click();
    await page.locator('details[data-nav-group="Reports"] [data-nav-item="sus-with-plots"]').click();
    const susReport = page.locator('[data-sus-with-plots-report]');
    await expect(susReport).toBeVisible();
    await expect(susReport.locator('[data-sus-plot-number="00337"]')).toHaveText('00337');

    await susReport.locator('[data-compact-export-spreadsheet]').click();
    await expect(susReport).toContainText(/Sample-sus-with-plots\.xlsx/i);
    const exportedCalls = await page.evaluate(() =>
      (window.__VPRO_E2E_MOCK__?.rpcCalls ?? []).filter(
        (c) => c.methodName === 'EnvironmentReportService.ExportSUsWithPlotsWorkbook'
      ).length
    );
    expect(exportedCalls).toBe(1);
    await maybeCaptureOptcScreenshot(page, '04_sus_with_plots_report.png');

    await susReport.locator('[data-compact-display-report]').click();
    const htmlModal = page.locator('[data-html-report-modal]');
    await expect(htmlModal).toBeVisible();
    const srcdoc = await htmlModal.locator('[data-html-report-iframe]').getAttribute('srcdoc');
    expect(srcdoc).toContain('00337');
    expect(srcdoc).toContain('Table of Site Units with Plots');
    await htmlModal.locator('[data-html-report-close]').click();
    await expect(htmlModal).toHaveCount(0);

    // 7f. Open Pictures -> Import Folder (Plot-1.jpg) -> verify preview modal with matched & unmatched -> import -> summary banner + Undo Import.
    await openFormsMenuItem(page, 'picture-manager');
    await expect(page.locator('[data-picture-manager]')).toBeVisible();
    await page.locator('[data-bulk-photo-open]').click();
    const bulkModal = page.locator('[data-bulk-photo-modal]');
    await expect(bulkModal).toBeVisible();

    await bulkModal.locator('[data-bulk-photo-choose-folder]').click();
    await expect(bulkModal.locator('[data-bulk-photo-matched-table]')).toBeVisible();
    await expect(bulkModal.locator('[data-bulk-candidate-plot="00337"]')).toHaveText('00337');
    await expect(bulkModal.locator('[data-bulk-photo-unmatched-table]')).toContainText('camp_lunch.jpg');
    await maybeCaptureOptcScreenshot(page, '05_bulk_photo_folder_import.png');

    await bulkModal.locator('[data-bulk-photo-confirm]').click();
    await expect(bulkModal).toHaveCount(0);
    const summaryBanner = page.locator('[data-bulk-photo-summary-banner]');
    await expect(summaryBanner).toBeVisible();
    await expect(summaryBanner).toContainText('Imported 2 photos into Sample');
    await expect(summaryBanner.locator('[data-bulk-imported-plot="00337"]')).toHaveText('00337');

    await summaryBanner.locator('[data-bulk-photo-undo]').click();
    await expect(summaryBanner).toHaveCount(0);
    const undoCalls = await page.evaluate(() =>
      (window.__VPRO_E2E_MOCK__?.rpcCalls ?? []).filter(
        (c) => c.methodName === 'PictureService.UndoBulkPhotoImport'
      ).length
    );
    expect(undoCalls).toBe(1);

    // 7g. Open F1 Help Drawer -> verify 50 LMH25/VP08 field cards are loaded and searchable (AuditStrength & Humus).
    await page.keyboard.press('F1');
    const drawer = page.locator('[data-help-drawer]');
    await expect(drawer).toBeVisible();
    const fieldOptionCount = await drawer.locator('#help-field-selector option').count();
    expect(fieldOptionCount).toBe(50);

    const helpSearch = drawer.locator('[data-help-search-input]');
    await helpSearch.fill('AuditStrength');
    const auditHit = drawer.locator('[data-help-search-hit="audit.change_history"]').first();
    await expect(auditHit).toBeVisible();
    await auditHit.click();
    await expect(drawer.locator('[data-help-active-field="audit.change_history"]')).toBeVisible();
    await expect(drawer.locator('[data-help-active-field="audit.change_history"]')).toContainText('AUDIT 1');
    await maybeCaptureOptcScreenshot(page, '06_f1_50_field_cards.png');

    await helpSearch.fill('Humus');
    await expect(drawer.locator('[data-help-search-hit="humus.horizon"]').first()).toBeVisible();
    await drawer.locator('[data-help-drawer-close]').click();
    await expect(drawer).toHaveCount(0);

    await watcher.assertClean('Test 7: Option C Parity & 50 F1 Field Cards');
  });
});
