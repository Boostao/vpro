export type {
  BuildFieldCardInput,
  CollectedDraftsLike,
  CreationDraftLike,
  FieldCardCell,
  FieldCardFormKind,
  FieldCardHerbRow,
  FieldCardMineralHorizonRow,
  FieldCardMossRow,
  FieldCardOrganicHorizonRow,
  FieldCardSide,
  FieldCardTheme,
  FieldCardTreeShrubRow,
  FieldCardViewModel,
  HeightDraftsLike,
  SIVIParentOriginalLike,
  SoilDraftsLike,
  SpeciesDraftsLike,
  StagedParentCellDraftLike,
  TypedMetadataCellLike,
} from './fieldCardPreviewTypes';

import {
  buildMineralHorizons,
  buildOrganicHorizons,
  buildVegetationRows,
  extractParentOriginalMap,
  formatScalar,
  parseOptionalBoolean,
  parseOptionalNumber,
  resolveStagedParentDraft,
} from './fieldCardPreviewRows';
import type {
  BuildFieldCardInput,
  FieldCardCell,
  FieldCardFormKind,
  FieldCardViewModel,
} from './fieldCardPreviewTypes';

const COLUMN_ALIASES: Record<string, readonly string[]> = {
  PlotNumber: ['plotNumber', 'PlotNumber'],
  FieldNumber: ['fieldNo', 'FieldNumber'],
  Date: ['date', 'Date'],
  ProjectID: ['projectId', 'ProjectID'],
  StartDate: ['startDate', 'StartDate'],
  SiteSurveyor: ['surveyor', 'SiteSurveyor'],
  PlotType: ['plotType', 'PlotType'],
  PlotSize: ['plotSize', 'PlotSize'],
  SV_PolygonNumber: ['svPolygonNumber', 'SV_PolygonNumber'],
  Location: ['generalLocation', 'Location'],
  FSRegionDistrict: ['fsRegionDistrict', 'FSRegionDistrict'],
  Ecosection: ['ecosection', 'Ecosection'],
  NtsMapSheet: ['mapSheet', 'NtsMapSheet'],
  UTMZone: ['utmZone', 'UTMZone'],
  UTMEasting: ['easting', 'UTMEasting'],
  UTMNorthing: ['northing', 'UTMNorthing'],
  LocationAccuracy: ['accuracy', 'LocationAccuracy'],
  AirPhotoNum: ['airPhotoNum', 'AirPhotoNum'],
  XCoord: ['xCoord', 'XCoord'],
  YCoord: ['yCoord', 'YCoord'],
  Latitude: ['latitude', 'Latitude'],
  Longitude: ['longitude', 'Longitude'],
  ProvinceStateTerritory: ['provinceStateTerritory', 'ProvinceStateTerritory'],
  BECSiteUnit: ['becSiteUnit', 'BECSiteUnit'],
  UserSiteUnit: ['userSiteUnit', 'UserSiteUnit'],
  Zone: ['zone', 'Zone'],
  SubZone: ['subZone', 'SubZone'],
  SiteSeries: ['siteSeries', 'SiteSeries'],
  PlotRepresenting: ['plotRepresenting', 'PlotRepresenting'],
  RealmClass: ['realmClass', 'RealmClass'],
  TransDistrib: ['transition', 'TransDistrib'],
  MapUnit: ['mapUnit', 'MapUnit'],
  GIS_BGC: ['gisBgc', 'GIS_BGC'],
  GIS_BGC_VER: ['gisBgcVer', 'GIS_BGC_VER'],
  BEC_Use: ['becUse', 'BEC_Use'],
  SiteUnitLongName: ['siteUnitLongName', 'SiteUnitLongName'],
  MoistureRegime: ['moistureRegime', 'MoistureRegime'],
  NutrientRegime: ['nutrientRegime', 'NutrientRegime'],
  SuccessionalStatus: ['successional', 'SuccessionalStatus'],
  StructuralStage: ['structuralStage', 'StructuralStage'],
  StandAge: ['standAge', 'StandAge'],
  SV_StandAgeEstMeas: ['svStandAgeEstMeas', 'SV_StandAgeEstMeas'],
  SV_StandHeight: ['svStandHeight', 'SV_StandHeight'],
  SV_StandHeightEstMeas: ['svStandHeightEstMeas', 'SV_StandHeightEstMeas'],
  SV_CanopyComposition: ['svCanopyComposition', 'SV_CanopyComposition'],
  Elevation: ['elevation', 'Elevation'],
  SlopeGradient: ['slope', 'SlopeGradient'],
  Aspect: ['aspect', 'Aspect'],
  MesoSlopePosition: ['mesoSlopePos', 'MesoSlopePosition'],
  SurfaceShape: ['surfaceShape', 'SurfaceShape'],
  SurfaceTopographyType: ['microtopType', 'SurfaceTopographyType'],
  SurfaceTopographySize: ['microtopSize', 'SurfaceTopographySize'],
  Exposure1: ['exposure1', 'Exposure1'],
  Exposure2: ['exposure2', 'Exposure2'],
  SiteDisturbance1: ['siteDisturbance1', 'SiteDisturbance1'],
  SiteDisturbance2: ['siteDisturbance2', 'SiteDisturbance2'],
  SiteDisturbance3: ['siteDisturbance3', 'SiteDisturbance3'],
  SitePlotQuality: ['sitePlotQuality', 'SitePlotQuality'],
  VegPlotQuality: ['vegPlotQuality', 'VegPlotQuality'],
  SoilPlotQuality: ['soilPlotQuality', 'SoilPlotQuality'],
  SnowCoverregime: ['snowCoverRegime', 'SnowCoverregime'],
  ActiveLayerDepth: ['activeLayerDepth', 'ActiveLayerDepth'],
  SubstrateOrganicMatter: ['substrateOrganicMatter', 'SubstrateOrganicMatter'],
  SubstrateDecWood: ['substrateDecWood', 'SubstrateDecWood'],
  SubstrateBedRock: ['substrateBedRock', 'SubstrateBedRock'],
  SubstrateRocks: ['substrateRocks', 'SubstrateRocks'],
  SubstrateMineralSoil: ['substrateMineralSoil', 'SubstrateMineralSoil'],
  SubstrateWater: ['substrateWater', 'SubstrateWater'],
  TerrainTextureSurf: ['terrainTextureSurf', 'TerrainTextureSurf'],
  SurficialMaterialSurf: ['surficialMaterialSurf', 'SurficialMaterialSurf'],
  SurfaceExpSurf: ['surfaceExpSurf', 'SurfaceExpSurf'],
  GeoMorProSurf: ['geoMorProSurf', 'GeoMorProSurf'],
  TerrainTextureSubSurf: ['terrainTextureSubSurf', 'TerrainTextureSubSurf'],
  SurficialMaterialSubSurf: ['surficialMaterialSubSurf', 'SurficialMaterialSubSurf'],
  SurfaceExpSubSurf: ['surfaceExpSubSurf', 'SurfaceExpSubSurf'],
  GeoMorProSubSurf: ['geoMorProSubSurf', 'GeoMorProSubSurf'],
  BedrockGeology1: ['bedrockGeology1', 'BedrockGeology1'],
  BedrockGeology2: ['bedrockGeology2', 'BedrockGeology2'],
  BedrockGeology3: ['bedrockGeology3', 'BedrockGeology3'],
  CoarseFragLith1: ['coarseFragLith1', 'CoarseFragLith1'],
  CoarseFragLith2: ['coarseFragLith2', 'CoarseFragLith2'],
  CoarseFragLith3: ['coarseFragLith3', 'CoarseFragLith3'],
  MensPlotNumber: ['mensPlotNumber', 'MensPlotNumber'],
  SoilSurveyor: ['soilSurveyor', 'SoilSurveyor'],
  SoilClassSubGroup: ['soilClassSubGroup', 'SoilClassSubGroup'],
  SoilClassGroup: ['soilClassGroup', 'SoilClassGroup'],
  SV_AhorizonType: ['svAhorizonType', 'SV_AhorizonType'],
  SV_AhorizonDepth: ['svAhorizonDepth', 'SV_AhorizonDepth'],
  HumusForm: ['humusForm', 'HumusForm'],
  HumusFormPhase: ['humusFormPhase', 'HumusFormPhase'],
  HumusThickness: ['humusThickness', 'HumusThickness'],
  HydroGeoSystem: ['hydroGeoSystem', 'HydroGeoSystem'],
  HydroGeoSubSystem: ['hydroGeoSubSystem', 'HydroGeoSubSystem'],
  RootingDepth: ['rootingDepth', 'RootingDepth'],
  RootZoneParticleSize: ['rootZoneParticleSize', 'RootZoneParticleSize'],
  RootRestrictingType: ['rootRestrictingType', 'RootRestrictingType'],
  RootRestrictingDepth: ['rootRestrictingDepth', 'RootRestrictingDepth'],
  SV_RootZoneTexture: ['svRootZoneTexture', 'SV_RootZoneTexture'],
  SV_SoilDepth: ['svSoilDepth', 'SV_SoilDepth'],
  SV_PercentCoarseFrags: ['svPercentCoarseFrags', 'SV_PercentCoarseFrags'],
  WaterSource: ['waterSource', 'WaterSource'],
  SoilDrainage: ['soilDrainage', 'SoilDrainage'],
  SeepageDepth: ['seepageDepth', 'SeepageDepth'],
  FloodingRegimeFreq: ['floodingRegimeFreq', 'FloodingRegimeFreq'],
  FloodingRegimeDur: ['floodingRegimeDur', 'FloodingRegimeDur'],
  SV_GleyingMottlingCM: ['svGleyingMottlingCm', 'SV_GleyingMottlingCM'],
  SV_FloodPlain: ['svFloodPlain', 'SV_FloodPlain'],
  SV_WaterTableCM: ['svWaterTableCm', 'SV_WaterTableCM'],
  SiteNotes: ['fieldNotes', 'siteNotes', 'SiteNotes'],
  OfficeNotes: ['officeNotes', 'OfficeNotes'],
  SoilNotes: ['soilNotes', 'SoilNotes'],
  VegPlotNumber: ['vegPlotNumber', 'VegPlotNumber'],
  VegSurveyor: ['vegSurveyor', 'VegSurveyor'],
  SpeciesListComplete: ['speciesListComplete', 'SpeciesListComplete'],
  SV_FullCruiseCard: ['svFullCruiseCard', 'SV_FullCruiseCard'],
  StrataCoverTree: ['strataCoverTree', 'StrataCoverTree'],
  StrataCoverShrub: ['strataCoverShrub', 'StrataCoverShrub'],
  StrataCoverHerb: ['strataCoverHerb', 'StrataCoverHerb'],
  StrataCoverMoss: ['strataCoverMoss', 'StrataCoverMoss'],
  StrataCoverTotal: ['strataCoverTotal', 'StrataCoverTotal'],
  VegNotes: ['vegNotes', 'VegNotes'],
};

export function buildFieldCardViewModel(input: BuildFieldCardInput): FieldCardViewModel {
  const formKind: FieldCardFormKind = input.formKind ?? 'fs882';
  const committedMap = new Map<string, unknown>();
  const mergedMap = new Map<string, unknown>();
  const fieldDraftFlags = new Set<string>();

  for (const [k, v] of extractParentOriginalMap(input.siviParentOriginal)) {
    committedMap.set(k, v);
    mergedMap.set(k, v);
  }
  for (const [k, v] of extractParentOriginalMap(input.twoPageOriginal)) {
    committedMap.set(k, v);
    mergedMap.set(k, v);
  }
  if (input.committedHeader) {
    for (const [k, v] of Object.entries(input.committedHeader)) {
      committedMap.set(k.toLowerCase(), v);
      mergedMap.set(k.toLowerCase(), v);
    }
  }
  if (input.draftHeader) {
    for (const [k, v] of Object.entries(input.draftHeader)) {
      const lower = k.toLowerCase();
      const prev = committedMap.get(lower);
      mergedMap.set(lower, v);
      if (input.committedHeader && v !== prev && !(v == null && prev == null)) {
        fieldDraftFlags.add(lower);
      }
    }
  }

  for (const draftBag of [
    input.siviDirectDrafts,
    input.siviActionDrafts,
    input.siviSharedDrafts,
    input.twoPageDrafts,
  ]) {
    if (!draftBag) continue;
    for (const [col, cellDraft] of Object.entries(draftBag)) {
      const resolved = resolveStagedParentDraft(cellDraft);
      if (resolved.hasOverride) {
        const lower = col.toLowerCase();
        mergedMap.set(lower, resolved.value);
        fieldDraftFlags.add(lower);
      }
    }
  }

  if (input.siviProjectText) {
    mergedMap.set('projectid', input.siviProjectText);
    fieldDraftFlags.add('projectid');
  }
  if (input.twoPageProjectText) {
    mergedMap.set('projectid', input.twoPageProjectText);
    fieldDraftFlags.add('projectid');
  }
  if (input.snowCoverRegimeRaw !== undefined && input.snowCoverRegimeRaw !== null) {
    const val = input.snowCoverRegimeRaw === '' ? null : input.snowCoverRegimeRaw;
    const prev = committedMap.get('snowcoverregime') ?? null;
    mergedMap.set('snowcoverregime', val);
    if (val !== prev) fieldDraftFlags.add('snowcoverregime');
  }
  if (input.activeLayerDepthRaw !== undefined && input.activeLayerDepthRaw !== null) {
    const val = input.activeLayerDepthRaw === '' ? null : input.activeLayerDepthRaw;
    const prev = committedMap.get('activelayerdepth');
    mergedMap.set('activelayerdepth', val);
    if (String(val ?? '') !== String(prev ?? '')) fieldDraftFlags.add('activelayerdepth');
  }

  function rawCol(column: string): unknown {
    const aliases = COLUMN_ALIASES[column] ?? [column];
    for (const alias of aliases) {
      const lower = alias.toLowerCase();
      if (mergedMap.has(lower)) return mergedMap.get(lower);
    }
    return undefined;
  }

  function isColDraft(column: string): boolean {
    const aliases = COLUMN_ALIASES[column] ?? [column];
    return aliases.some((alias) => fieldDraftFlags.has(alias.toLowerCase()));
  }

  function cell(
    column: string,
    label: string,
    opts: { span?: number; mono?: boolean; checkbox?: boolean } = {}
  ): FieldCardCell {
    const raw = rawCol(column);
    const cb = opts.checkbox ? parseOptionalBoolean(raw) : undefined;
    let display = formatScalar(raw);
    if (column === 'SV_StandAgeEstMeas' || column === 'SV_StandHeightEstMeas') {
      if (raw === '1' || raw === 1) display = 'Est.';
      else if (raw === '2' || raw === 2) display = 'Meas.';
    }
    return {
      key: column,
      label,
      value: opts.checkbox ? (cb === true ? '\u2611 Yes' : cb === false ? '☐ No' : '☐ —') : display,
      span: opts.span,
      mono: opts.mono,
      checkbox: opts.checkbox ? cb : undefined,
      isDraft: isColDraft(column),
    };
  }

  // Substrate 6-cell strip & sum
  const substrateSpecs: readonly [string, string][] = [
    ['SubstrateOrganicMatter', 'Organic Matter'],
    ['SubstrateDecWood', 'Decaying Wood'],
    ['SubstrateBedRock', 'Bedrock'],
    ['SubstrateRocks', 'Rocks'],
    ['SubstrateMineralSoil', 'Mineral Soil'],
    ['SubstrateWater', 'Water'],
  ];
  let subSum = 0;
  let subCount = 0;
  const substrateCells: FieldCardCell[] = substrateSpecs.map(([col, label]) => {
    const raw = rawCol(col);
    const num = parseOptionalNumber(raw);
    if (num !== null) {
      subSum += num;
      subCount++;
    }
    return {
      key: col,
      label,
      value: num !== null ? `${formatScalar(num)}%` : formatScalar(raw),
      span: 2,
      mono: true,
      isDraft: isColDraft(col),
    };
  });
  const substrateTotal = subCount > 0 ? Math.round(subSum * 100) / 100 : null;
  const substrateTotalDisplay = substrateTotal !== null ? `${substrateTotal}% / 100%` : '— / 100%';

  // Coordinates string
  const lat = parseOptionalNumber(rawCol('Latitude'));
  const lon = parseOptionalNumber(rawCol('Longitude'));
  const utmZ = formatScalar(rawCol('UTMZone'));
  const utmE = formatScalar(rawCol('UTMEasting'));
  const utmN = formatScalar(rawCol('UTMNorthing'));
  const coordParts: string[] = [];
  if (lat !== null || lon !== null) {
    coordParts.push(`${lat !== null ? lat.toFixed(6) + '°' : '?'}, ${lon !== null ? lon.toFixed(6) + '°' : '?'}`);
  }
  if (utmZ !== '—' || utmE !== '—' || utmN !== '—') {
    coordParts.push(
      `NAD83 UTM ${utmZ !== '—' ? utmZ : '?'} ${utmE !== '—' ? utmE + 'E' : '?'} ${utmN !== '—' ? utmN + 'N' : '?'}`
    );
  }
  const formattedCoordinates = coordParts.length > 0 ? coordParts.join(' · ') : '—';

  // BEC Unit mask
  const zone = formatScalar(rawCol('Zone'));
  const subZone = formatScalar(rawCol('SubZone'));
  const siteSeries = formatScalar(rawCol('SiteSeries'));
  const becMaster = formatScalar(rawCol('BECSiteUnit'));
  const workingUnit = formatScalar(rawCol('UserSiteUnit'));
  const bgcPrefix = [zone !== '—' ? zone : '', subZone !== '—' ? subZone : ''].filter(Boolean).join(' ');
  const becUnitMask =
    bgcPrefix && siteSeries !== '—'
      ? `${bgcPrefix} / ${siteSeries}`
      : bgcPrefix || (becMaster !== '—' ? becMaster : workingUnit !== '—' ? workingUnit : 'Unclassified');

  const plotNumberRaw = formatScalar(rawCol('PlotNumber'));
  const plotNumber = plotNumberRaw === '—' ? '(New Plot)' : plotNumberRaw;

  const snowVal = rawCol('SnowCoverregime');
  const activeDepthVal = rawCol('ActiveLayerDepth');
  const extendedShrubs = Boolean(
    input.extendedShrubs ||
    (snowVal !== null && snowVal !== undefined && snowVal !== '') ||
    (activeDepthVal !== null && activeDepthVal !== undefined && activeDepthVal !== '')
  );

  const organicHorizons = buildOrganicHorizons(input.humusRows, input.soilDrafts);
  const mineralHorizons = buildMineralHorizons(input.mineralRows, input.soilDrafts);
  const { treeShrubRows, herbRows, mossRows, anyExtendedShrubData } = buildVegetationRows(input, extendedShrubs);

  const anyChildDraft =
    organicHorizons.some((r) => r.isDraft) ||
    mineralHorizons.some((r) => r.isDraft) ||
    treeShrubRows.some((r) => r.isDraft) ||
    herbRows.some((r) => r.isDraft) ||
    mossRows.some((r) => r.isDraft) ||
    Boolean(input.creationDraft);

  const isDirty = input.isDirty !== undefined ? input.isDirty : fieldDraftFlags.size > 0 || anyChildDraft;
  const isTwoPageOrSivi = formKind === 'two-page' || formKind === 'sivi';

  const identityCells: FieldCardCell[] = [
    cell('PlotNumber', 'Plot No.', { span: 3, mono: true }),
    cell('FieldNumber', 'Field No.', { span: 3, mono: true }),
    cell('Date', 'Date', { span: 3, mono: true }),
    cell('ProjectID', 'Project ID', { span: 3, mono: true }),
    cell('SiteSurveyor', 'Site Surveyor', { span: 4 }),
    cell('StartDate', 'Start Year', { span: 2, mono: true }),
    ...(isTwoPageOrSivi
      ? [
          cell('PlotType', 'Plot Type', { span: 2, mono: true }),
          cell('PlotSize', 'Plot Size', { span: 2, mono: true }),
          cell('SV_PolygonNumber', 'Polygon No.', { span: 2, mono: true }),
        ]
      : []),
  ];

  const locationCells: FieldCardCell[] = [
    cell('Location', 'General Location', { span: 12 }),
    cell('FSRegionDistrict', 'FS Region / District', { span: 4, mono: true }),
    cell('Ecosection', 'Ecosection', { span: 4, mono: true }),
    cell('NtsMapSheet', 'NTS Map Sheet', { span: 4, mono: true }),
    cell('Latitude', 'Latitude (DD)', { span: 3, mono: true }),
    cell('Longitude', 'Longitude (DD)', { span: 3, mono: true }),
    cell('UTMZone', 'UTM Zone', { span: 2, mono: true }),
    cell('UTMEasting', 'UTM Easting', { span: 2, mono: true }),
    cell('UTMNorthing', 'UTM Northing', { span: 2, mono: true }),
    cell('LocationAccuracy', 'Accuracy (m)', { span: 3, mono: true }),
    cell('AirPhotoNum', 'Air Photo', { span: 3, mono: true }),
    ...(isTwoPageOrSivi ? [cell('ProvinceStateTerritory', 'Prov / Terr', { span: 3, mono: true })] : []),
  ];

  const becEdatopicCells: FieldCardCell[] = [
    cell('Zone', 'BGC Zone', { span: 3, mono: true }),
    cell('SubZone', 'Subzone / Var', { span: 3, mono: true }),
    cell('SiteSeries', 'Site Series', { span: 3, mono: true }),
    cell('RealmClass', 'Realm / Class', { span: 3, mono: true }),
    cell('BECSiteUnit', 'BEC Master Unit', { span: 6, mono: true }),
    cell('UserSiteUnit', 'Working Unit', { span: 6, mono: true }),
    cell('MoistureRegime', 'Moisture Regime (rSMR)', { span: 4, mono: true }),
    cell('NutrientRegime', 'Nutrient Regime (SNR)', { span: 4, mono: true }),
    cell('TransDistrib', 'Trans. / Distrib.', { span: 4, mono: true }),
    cell('SuccessionalStatus', 'Successional Status', { span: 3, mono: true }),
    cell('StructuralStage', 'Structural Stage', { span: 3, mono: true }),
    cell('StandAge', 'Stand Age (yr)', { span: 3, mono: true }),
    cell('MapUnit', 'Map Unit', { span: 3, mono: true }),
    cell('PlotRepresenting', 'Plot Representing', { span: 12 }),
    ...(isTwoPageOrSivi
      ? [
          cell('SV_StandAgeEstMeas', 'Age Est/Meas', { span: 3 }),
          cell('SV_StandHeight', 'Stand Ht (m)', { span: 3, mono: true }),
          cell('GIS_BGC', 'GIS BGC', { span: 3, mono: true }),
          cell('BEC_Use', 'BEC Use', { span: 3, mono: true }),
          cell('SiteUnitLongName', 'Site Unit Name', { span: 6 }),
          cell('SV_CanopyComposition', 'Canopy Composition', { span: 6 }),
        ]
      : []),
  ];

  const topographyQualityCells: FieldCardCell[] = [
    cell('Elevation', 'Elevation (m)', { span: 2, mono: true }),
    cell('SlopeGradient', 'Slope (%)', { span: 2, mono: true }),
    cell('Aspect', 'Aspect (°)', { span: 2, mono: true }),
    cell('MesoSlopePosition', 'Meso Slope', { span: 2, mono: true }),
    cell('SurfaceShape', 'Surface Shape', { span: 2, mono: true }),
    cell('SurfaceTopographyType', 'Microtop. Type', { span: 1, mono: true }),
    cell('SurfaceTopographySize', 'Microtop. Size', { span: 1, mono: true }),
    cell('SiteDisturbance1', 'Disturb. 1', { span: 2, mono: true }),
    cell('SiteDisturbance2', 'Disturb. 2', { span: 2, mono: true }),
    cell('SiteDisturbance3', 'Disturb. 3', { span: 2, mono: true }),
    cell('Exposure1', 'Exposure 1', { span: 3, mono: true }),
    cell('Exposure2', 'Exposure 2', { span: 3, mono: true }),
    cell('SitePlotQuality', 'Site Quality', { span: 4, mono: true }),
    cell('VegPlotQuality', 'Veg Quality', { span: 4, mono: true }),
    cell('SoilPlotQuality', 'Soil Quality', { span: 4, mono: true }),
    ...(extendedShrubs
      ? [
          cell('SnowCoverregime', 'Snow Cover Regime', { span: 6, mono: true }),
          cell('ActiveLayerDepth', 'Active Layer Depth (cm)', { span: 6, mono: true }),
        ]
      : []),
  ];

  const surfaceTerrainCells: FieldCardCell[] = [
    cell('TerrainTextureSurf', 'Surface Texture', { span: 3, mono: true }),
    cell('SurficialMaterialSurf', 'Surficial Material', { span: 3, mono: true }),
    cell('SurfaceExpSurf', 'Surface Expression', { span: 3, mono: true }),
    cell('GeoMorProSurf', 'Geomorphic Process', { span: 3, mono: true }),
  ];

  const subsurfaceTerrainCells: FieldCardCell[] = [
    cell('TerrainTextureSubSurf', 'Subsurface Texture', { span: 3, mono: true }),
    cell('SurficialMaterialSubSurf', 'Subsurface Material', { span: 3, mono: true }),
    cell('SurfaceExpSubSurf', 'Subsurface Expression', { span: 3, mono: true }),
    cell('GeoMorProSubSurf', 'Subsurface Process', { span: 3, mono: true }),
  ];

  const geologyCells: FieldCardCell[] = [
    cell('BedrockGeology1', 'Bedrock 1', { span: 4, mono: true }),
    cell('BedrockGeology2', 'Bedrock 2', { span: 4, mono: true }),
    cell('BedrockGeology3', 'Bedrock 3', { span: 4, mono: true }),
    cell('CoarseFragLith1', 'Coarse Frag Lith 1', { span: 4, mono: true }),
    cell('CoarseFragLith2', 'Coarse Frag Lith 2', { span: 4, mono: true }),
    cell('CoarseFragLith3', 'Coarse Frag Lith 3', { span: 4, mono: true }),
  ];

  const soilSummaryCells: FieldCardCell[] = [
    cell('SoilSurveyor', 'Soil Surveyor', { span: 3 }),
    cell('MensPlotNumber', 'Mens Plot No.', { span: 3, mono: true }),
    cell('SoilClassSubGroup', 'Soil Subgroup', { span: 3, mono: true }),
    cell('SoilClassGroup', 'Soil Great Group', { span: 3, mono: true }),
    cell('HumusForm', 'Humus Form', { span: 4, mono: true }),
    cell('HumusFormPhase', 'Humus Phase', { span: 4, mono: true }),
    cell('HumusThickness', 'Humus Thick. (cm)', { span: 4, mono: true }),
    cell('HydroGeoSystem', 'Hydrogeo. System', { span: 3, mono: true }),
    cell('HydroGeoSubSystem', 'Hydrogeo. Subsys.', { span: 3, mono: true }),
    cell('WaterSource', 'Water Source', { span: 3, mono: true }),
    cell('SoilDrainage', 'Soil Drainage', { span: 3, mono: true }),
    cell('RootingDepth', 'Rooting Depth (cm)', { span: 3, mono: true }),
    cell('RootZoneParticleSize', 'Root Zone Particle', { span: 3, mono: true }),
    cell('RootRestrictingType', 'Restricting Type', { span: 3, mono: true }),
    cell('RootRestrictingDepth', 'Restricting Depth (cm)', { span: 3, mono: true }),
    cell('SeepageDepth', 'Seepage Depth (cm)', { span: 4, mono: true }),
    cell('FloodingRegimeFreq', 'Flooding Freq.', { span: 4, mono: true }),
    cell('FloodingRegimeDur', 'Flooding Dur.', { span: 4, mono: true }),
    ...(isTwoPageOrSivi
      ? [
          cell('SV_AhorizonType', 'A Horizon Type', { span: 3, mono: true }),
          cell('SV_AhorizonDepth', 'A Horizon Depth (cm)', { span: 3, mono: true }),
          cell('SV_SoilDepth', 'Soil Depth (cm)', { span: 3, mono: true }),
          cell('SV_PercentCoarseFrags', 'Coarse Frags (%)', { span: 3, mono: true }),
          cell('SV_GleyingMottlingCM', 'Gleying/Mottling (cm)', { span: 4, mono: true }),
          cell('SV_WaterTableCM', 'Water Table (cm)', { span: 4, mono: true }),
          cell('SV_FloodPlain', 'Flood Plain', { span: 4, checkbox: true }),
        ]
      : []),
  ];

  const vegSurveyCells: FieldCardCell[] = [
    cell('VegPlotNumber', 'Veg Plot No.', { span: 4, mono: true }),
    cell('VegSurveyor', 'Veg Surveyor', { span: 4 }),
    cell('SpeciesListComplete', 'Spp. List Complete', { span: 4, checkbox: true }),
    ...(formKind === 'two-page' ? [cell('SV_FullCruiseCard', 'Full Cruise Card', { span: 4, checkbox: true })] : []),
  ];

  const strataCoverCells: FieldCardCell[] = [
    cell('StrataCoverTree', 'Tree (A) %', { span: formKind === 'two-page' ? 2 : 3, mono: true }),
    cell('StrataCoverShrub', 'Shrub (B) %', { span: formKind === 'two-page' ? 2 : 3, mono: true }),
    cell('StrataCoverHerb', 'Herb (C) %', { span: formKind === 'two-page' ? 2 : 3, mono: true }),
    cell('StrataCoverMoss', 'Moss/Lichen (D) %', { span: formKind === 'two-page' ? 2 : 3, mono: true }),
    ...(formKind === 'two-page' ? [cell('StrataCoverTotal', 'Total %', { span: 4, mono: true })] : []),
  ];

  const formCode =
    formKind === 'sivi'
      ? 'FS 1333 / SIVI'
      : formKind === 'two-page'
        ? extendedShrubs
          ? 'FS 882 (2-Page · CHARS)'
          : 'FS 882 (2-Page)'
        : 'FS 882 (6×4)';

  const cardTitle =
    formKind === 'sivi' ? 'SITE VISIT FIELD CARD (SIVI / FS 1333)' : 'ECOSYSTEM FIELD FORM (LMH 25 / FS 882)';

  return {
    formKind,
    formCode,
    ministryHeader: 'B.C. Ministry of Forests — Research Branch · BEC Program',
    cardTitle,
    plotNumber,
    becUnitMask,
    formattedCoordinates,
    substrateTotal,
    substrateTotalDisplay,
    extendedShrubs,
    isDirty,
    front: {
      identityCells,
      locationCells,
      becEdatopicCells,
      topographyQualityCells,
      substrateCells,
      surfaceTerrainCells,
      subsurfaceTerrainCells,
      geologyCells,
      soilSummaryCells,
      organicHorizons,
      mineralHorizons,
      notes: {
        siteNotes: formatScalar(rawCol('SiteNotes')),
        officeNotes: formatScalar(rawCol('OfficeNotes')),
        soilNotes: formatScalar(rawCol('SoilNotes')),
      },
    },
    back: {
      vegSurveyCells,
      strataCoverCells,
      showExtendedShrubColumns: anyExtendedShrubData,
      treeShrubRows,
      herbRows,
      mossRows,
      vegNotes: formatScalar(rawCol('VegNotes')),
    },
  };
}
