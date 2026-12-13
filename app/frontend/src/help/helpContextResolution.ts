const COLUMN_TO_HELP_ID: Record<string, string> = {
  plotnumber: 'site.plot_number',
  plot: 'site.plot_number',
  fieldnumber: 'site.field_number',
  projectid: 'site.field_number',
  date: 'site.date',
  startdate: 'site.date',
  sitesurveyor: 'site.date',
  vegsurveyor: 'site.date',
  soilsurveyor: 'site.date',
  zone: 'site.bgc_zone',
  subzone: 'site.bgc_zone',
  siteseries: 'site.bgc_zone',
  becsiteunit: 'site.bgc_zone',
  usersiteunit: 'site.bgc_zone',
  mapunit: 'site.bgc_zone',
  plotrepresenting: 'site.bgc_zone',
  representing: 'site.bgc_zone',
  transdistrib: 'site.bgc_zone',
  ecosection: 'site.ecosection',
  fsregiondistrict: 'site.ecosection',
  forestregiondistrict: 'site.ecosection',
  latitude: 'site.coordinates',
  longitude: 'site.coordinates',
  utmzone: 'site.coordinates',
  utmeasting: 'site.coordinates',
  utmnorthing: 'site.coordinates',
  locationaccuracy: 'site.coordinates',
  ntsmapsheet: 'site.coordinates',
  location: 'site.coordinates',
  elevation: 'site.elevation',
  slopegradient: 'site.elevation',
  aspect: 'site.elevation',
  exposure1: 'site.elevation',
  exposure2: 'site.elevation',
  mesoslopeposition: 'site.meso_slope',
  surfaceshape: 'site.meso_slope',
  surfacetopographytype: 'site.meso_slope',
  surfacetopographysize: 'site.meso_slope',
  moistureregime: 'site.moisture_regime',
  nutrientregime: 'site.nutrient_regime',
  substratedecwood: 'site.substrate_cover',
  substratebedrock: 'site.substrate_cover',
  substraterocks: 'site.substrate_cover',
  substratemineralsoil: 'site.substrate_cover',
  substrateorganicmatter: 'site.substrate_cover',
  substratewater: 'site.substrate_cover',
  structuralstage: 'site.successional_structural',
  successionalstatus: 'site.successional_structural',
  standage: 'site.successional_structural',
  sitedisturbance1: 'site.successional_structural',
  sitedisturbance2: 'site.successional_structural',
  sitedisturbance3: 'site.successional_structural',
  floodingregimedur: 'soil.rooting_seepage',
  floodingregimefreq: 'soil.rooting_seepage',
  realmclass: 'site.realm_class',
  snowcoverregime: 'site.realm_class',
  activelayerdepth: 'site.realm_class',
  humusform: 'humus.humus_form',
  humusformphase: 'humus.humus_form',
  humusformph: 'humus.humus_form',
  humusstructuredegree: 'humus.humus_form',
  humusstructurekind: 'humus.humus_form',
  mycelabundance: 'humus.humus_form',
  fecalabundance: 'humus.humus_form',
  consistence: 'humus.humus_form',
  character: 'humus.humus_form',
  fauna: 'humus.humus_form',
  humusthickness: 'humus.upper_lower_depth',
  vonpost: 'humus.von_post',
  pitdepthlimit: 'mineral.horizon',
  texture: 'mineral.texture_cf',
  colour: 'mineral.texture_cf',
  mineralformph: 'mineral.texture_cf',
  percentcoarsefragstotal: 'mineral.texture_cf',
  percentcoarsefragsgravel: 'mineral.texture_cf',
  percentcoarsefragscobbles: 'mineral.texture_cf',
  percentcoarsefragsstones: 'mineral.texture_cf',
  percentcoarsefragsshape: 'mineral.texture_cf',
  mineralstructureclass: 'mineral.texture_cf',
  mineralstructurekind: 'mineral.texture_cf',
  mottlesabundance: 'mineral.texture_cf',
  mottlessize: 'mineral.texture_cf',
  mottlescontrast: 'mineral.texture_cf',
  clayfilmsfreq: 'mineral.texture_cf',
  clayfilmthickness: 'mineral.texture_cf',
  effervescence: 'mineral.texture_cf',
  porosity: 'mineral.texture_cf',
  gravel: 'mineral.texture_cf',
  cobbles: 'mineral.texture_cf',
  stones: 'mineral.texture_cf',
  rootingdepth: 'soil.rooting_seepage',
  rootrestrictingtype: 'soil.rooting_seepage',
  rootrestrictingdepth: 'soil.rooting_seepage',
  rootzoneparticlesize: 'soil.rooting_seepage',
  rootsabundance: 'soil.rooting_seepage',
  rootssize: 'soil.rooting_seepage',
  seepagedepth: 'soil.rooting_seepage',
  soildrainage: 'soil.rooting_seepage',
  soilclassgroup: 'soil.rooting_seepage',
  soilclasssubgroup: 'soil.rooting_seepage',
  watersource: 'soil.rooting_seepage',
  hydrogeosystem: 'soil.rooting_seepage',
  hydrogeosubsystem: 'soil.rooting_seepage',
  sitemodifier1: 'site.bgc_zone',
  sitemodifier2: 'site.bgc_zone',
  gis_bgc: 'site.bgc_zone',
  bec_use: 'site.bgc_zone',
  species: 'veg.species',
  layer: 'veg.species',
  collected: 'veg.species',
  af: 'veg.species',
  dc: 'veg.species',
  ut: 'veg.species',
  vi: 'veg.species',
  pv: 'veg.species',
  pg: 'veg.species',
  ffa: 'veg.species',
  cultural1: 'veg.species',
  cultural2: 'veg.species',
  other1: 'veg.species',
  other2: 'veg.species',
  ll: 'veg.species',
  subplot: 'mensuration.tree_plot',
  measurementid: 'mensuration.tree_plot',
  mensurationid: 'mensuration.tree_plot',
  fiz: 'mensuration.tree_plot',
  treesurveyor: 'mensuration.tree_plot',
  cruiseplot: 'mensuration.tree_plot',
  cwdplot: 'mensuration.tree_plot',
  wildlifeplot: 'mensuration.tree_plot',
  informalplot: 'mensuration.tree_plot',
  siteindexplot: 'mensuration.tree_plot',
  baf: 'mensuration.tree_plot',
  dbhlimit: 'mensuration.tree_plot',
  plotsize: 'mensuration.tree_plot',
  seralstage: 'mensuration.tree_plot',
  standagevpro: 'mensuration.tree_plot',
  datasource: 'mensuration.tree_plot',
  treenum: 'mensuration.trees',
  treespp: 'mensuration.trees',
  dbh: 'mensuration.trees',
  dbhclass: 'mensuration.trees',
  totalhtcalc: 'mensuration.trees',
  heightclass: 'mensuration.trees',
  countage: 'mensuration.trees',
  countht: 'mensuration.trees',
  totalage: 'mensuration.trees',
  agenote: 'mensuration.trees',
  treeorigin: 'mensuration.trees',
  crownclass: 'mensuration.trees',
  ht2livecrown: 'mensuration.trees',
  livedead: 'mensuration.trees',
  treenotes: 'mensuration.trees',
  cuvolume: 'mensuration.trees',
  sph: 'mensuration.trees',
  basalarea: 'mensuration.trees',
  siteindexid: 'mensuration.trees',
  siteindex: 'mensuration.trees',
  siteindex24: 'mensuration.trees',
  si50: 'mensuration.trees',
  treehealth: 'mensuration.tree_damage_wildlife',
  conks: 'mensuration.tree_damage_wildlife',
  blindconks: 'mensuration.tree_damage_wildlife',
  scars: 'mensuration.tree_damage_wildlife',
  forkorcrook: 'mensuration.tree_damage_wildlife',
  frostcrack: 'mensuration.tree_damage_wildlife',
  mistletoe: 'mensuration.tree_damage_wildlife',
  rottenbranch: 'mensuration.tree_damage_wildlife',
  deadortop: 'mensuration.tree_damage_wildlife',
  deadorbrokentop: 'mensuration.tree_damage_wildlife',
  damagetype: 'mensuration.tree_damage_wildlife',
  damageseverity: 'mensuration.tree_damage_wildlife',
  appearance: 'mensuration.tree_damage_wildlife',
  crowncondition: 'mensuration.tree_damage_wildlife',
  barkretention: 'mensuration.tree_damage_wildlife',
  woodcondition: 'mensuration.tree_damage_wildlife',
  lichenloading: 'mensuration.tree_damage_wildlife',
  mossloading: 'mensuration.tree_damage_wildlife',
  wildlifeuse: 'mensuration.tree_damage_wildlife',
  plottype: 'sivi.plot_type',
};

type HelpContextualDomain = 'site' | 'humus' | 'mineral' | 'veg' | 'sivi' | 'treeplot' | 'trees';

function mapColumnToHelpId(column: string | null | undefined, domain?: HelpContextualDomain): string | null {
  if (!column) return null;
  const normalized = column.trim().toLowerCase();
  if (!normalized) return null;

  if (normalized === 'plotnumber' || normalized === 'plot') {
    return 'site.plot_number';
  }
  if (normalized === 'horizon') {
    return domain === 'mineral' ? 'mineral.horizon' : 'humus.horizon';
  }
  if (normalized === 'upperdepth' || normalized === 'lowerdepth') {
    return domain === 'mineral' ? 'mineral.horizon' : 'humus.upper_lower_depth';
  }
  if (domain === 'treeplot') {
    return 'mensuration.tree_plot';
  }
  if (domain === 'trees') {
    if (normalized in COLUMN_TO_HELP_ID) {
      return COLUMN_TO_HELP_ID[normalized];
    }
    return 'mensuration.trees';
  }
  if (normalized === 'heightclass') {
    return 'mensuration.trees';
  }
  if (
    normalized.startsWith('cover') ||
    normalized.startsWith('height') ||
    normalized === 'totala' ||
    normalized === 'totalb'
  ) {
    return 'veg.covers';
  }
  if (normalized.startsWith('substrate')) {
    return 'site.substrate_cover';
  }
  if (normalized in COLUMN_TO_HELP_ID) {
    return COLUMN_TO_HELP_ID[normalized];
  }
  if (domain === 'sivi') {
    return 'sivi.plot_type';
  }
  return null;
}

function defaultHelpTopicForView(view: string, entryForm: 'fs882' | 'sivi' | 'fs882-twopage' = 'fs882'): string {
  if ((view === 'fs882' || view === 'fs882-twopage') && entryForm === 'sivi') return 'sivi.plot_type';
  switch (view) {
    case 'fs882':
    case 'fs882-twopage':
      return 'site.moisture_regime';
    case 'datasheet':
      return 'veg.covers';
    case 'geospatial-map':
    case 'plot-locations':
    case 'google-earth-review':
      return 'site.coordinates';
    case 'diagnostic-synthesis':
    case 'classification-explorer':
    case 'plot-profiling':
    case 'hierarchy':
    case 'subzone-matrix':
    case 'sus-with-plots':
      return 'site.bgc_zone';
    case 'lump-editor':
    case 'long-vegetation':
    case 'summary-vegetation':
    case 'lifeform-summary':
      return 'veg.species';
    case 'r-sidecar':
    case 'long-environment':
    case 'summary-environment':
      return 'site.moisture_regime';
    default:
      return 'site.plot_number';
  }
}

interface HelpInspectableElement {
  parentElement?: HelpInspectableElement | null;
  getAttribute?(name: string): string | null;
  closest?(selector: string): HelpInspectableElement | null;
}

const CONTEXTUAL_FIELD_ATTRIBUTES = [
  ['data-help-field', 'inferred'],
  ['data-mens-field', 'treeplot'],
  ['data-two-page-entry-field', 'site'],
  ['data-two-page-common-field', 'site'],
  ['data-two-page-field', 'site'],
  ['data-sivi-shared-field', 'sivi'],
  ['data-sivi-parent-field', 'sivi'],
  ['data-chars-field', 'sivi'],
] as const;

function inferContextualDomain(
  origin: HelpInspectableElement | null | undefined,
  entryForm: 'fs882' | 'sivi' | 'fs882-twopage',
  fallbackDomain: HelpContextualDomain
): HelpContextualDomain {
  const twoPageSoil = origin?.closest?.('[data-two-page-soil-panel]')?.getAttribute?.('data-two-page-soil-panel') ?? '';
  if (twoPageSoil === 'SoilMineralXL') return 'mineral';
  if (twoPageSoil === 'SoilHumusXL') return 'humus';

  const sourceForm = origin?.closest?.('[data-source-form]')?.getAttribute?.('data-source-form') ?? '';
  if (sourceForm === 'SoilMineralXL') return 'mineral';
  if (sourceForm === 'SoilHumusXL') return 'humus';
  if (sourceForm.startsWith('SubVeg') || sourceForm.startsWith('USysVeg')) return 'veg';

  const dsTable = origin?.closest?.('[data-datasheet-table]')?.getAttribute?.('data-datasheet-table') ?? '';
  if (dsTable === 'Mineral') return 'mineral';
  if (dsTable === 'Humus') return 'humus';
  if (dsTable === 'Veg') return 'veg';
  if (dsTable === 'TreePlot') return 'treeplot';
  if (dsTable === 'Trees') return 'trees';

  if (origin?.closest?.('[data-mensuration-trees-section]')) return 'trees';
  if (origin?.closest?.('[data-mensuration-header-section]')) return 'treeplot';
  const classicCard = origin?.closest?.('[data-classic-card]')?.getAttribute?.('data-classic-card') ?? '';
  if (classicCard === 'mensuration') return 'treeplot';

  if (fallbackDomain === 'site' && entryForm === 'sivi') return 'sivi';
  return fallbackDomain;
}

function resolveAttributesOnNode(
  node: HelpInspectableElement,
  origin: HelpInspectableElement,
  entryForm: 'fs882' | 'sivi' | 'fs882-twopage'
): string | null {
  if (typeof node.getAttribute !== 'function') return null;

  const soilCol = node.getAttribute('data-soil-column');
  if (soilCol) {
    const soilDomain = inferContextualDomain(origin, entryForm, 'humus') === 'mineral' ? 'mineral' : 'humus';
    const mapped = mapColumnToHelpId(soilCol, soilDomain);
    if (mapped) return mapped;
  }

  for (const [attr, domain] of CONTEXTUAL_FIELD_ATTRIBUTES) {
    const col = node.getAttribute(attr);
    if (col) {
      const resolvedDomain = domain === 'inferred' ? inferContextualDomain(origin, entryForm, 'site') : domain;
      const mapped = mapColumnToHelpId(col, resolvedDomain);
      if (mapped) return mapped;
    }
  }

  const colAttr = node.getAttribute('data-column');
  if (colAttr) {
    const colDomain = inferContextualDomain(origin, entryForm, 'site');
    const mapped = mapColumnToHelpId(colAttr, colDomain);
    if (mapped) return mapped;
  }

  const directId = node.getAttribute('data-help-id')?.trim();
  if (directId) {
    return directId;
  }

  return null;
}

export function resolveContextualHelpTarget(
  activeElement: HelpInspectableElement | null | undefined,
  view: string,
  entryForm: 'fs882' | 'sivi' | 'fs882-twopage' = 'fs882'
): string {
  if (activeElement) {
    // Walk from the focused control upward so closer field/column attributes always beat outer container data-help-id wrappers.
    let current: HelpInspectableElement | null | undefined = activeElement;
    let walkedParentChain = false;
    while (current) {
      const resolved = resolveAttributesOnNode(current, activeElement, entryForm);
      if (resolved) return resolved;
      if (current.parentElement !== undefined) {
        walkedParentChain = true;
      }
      current = current.parentElement ?? null;
    }

    // Fallback for lightweight closest()-only test doubles without parentElement chains:
    // evaluate field-specific attributes before container-level [data-help-id].
    if (!walkedParentChain && typeof activeElement.closest === 'function') {
      const soilColHolder = activeElement.closest('[data-soil-column]');
      const soilCol = soilColHolder?.getAttribute?.('data-soil-column');
      if (soilCol) {
        const soilDomain = inferContextualDomain(activeElement, entryForm, 'humus') === 'mineral' ? 'mineral' : 'humus';
        const mapped = mapColumnToHelpId(soilCol, soilDomain);
        if (mapped) return mapped;
      }

      for (const [attr, domain] of CONTEXTUAL_FIELD_ATTRIBUTES) {
        const holder = activeElement.closest(`[${attr}]`);
        const col = holder?.getAttribute?.(attr);
        if (col) {
          const resolvedDomain =
            domain === 'inferred' ? inferContextualDomain(activeElement, entryForm, 'site') : domain;
          const mapped = mapColumnToHelpId(col, resolvedDomain);
          if (mapped) return mapped;
        }
      }

      const colHolder = activeElement.closest('[data-column]');
      const colAttr = colHolder?.getAttribute?.('data-column');
      if (colAttr) {
        const colDomain = inferContextualDomain(activeElement, entryForm, 'site');
        const mapped = mapColumnToHelpId(colAttr, colDomain);
        if (mapped) return mapped;
      }

      const directHolder = activeElement.closest('[data-help-id]');
      const directId = directHolder?.getAttribute?.('data-help-id')?.trim();
      if (directId) {
        return directId;
      }
    }
  }

  return defaultHelpTopicForView(view, entryForm);
}

function isEditableTarget(
  target:
    { tagName?: string; isContentEditable?: boolean; getAttribute?: (name: string) => string | null } | null | undefined
): boolean {
  if (!target) return false;
  if (target.isContentEditable) return true;
  const tag = (target.tagName ?? '').toUpperCase();
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true;
  const role = target.getAttribute?.('role');
  return role === 'textbox' || role === 'combobox' || role === 'searchbox';
}

export function classifyGlobalHelpShortcut(
  event: {
    key: string;
    ctrlKey?: boolean;
    metaKey?: boolean;
    altKey?: boolean;
    shiftKey?: boolean;
    defaultPrevented?: boolean;
  },
  activeElement:
    { tagName?: string; isContentEditable?: boolean; getAttribute?: (name: string) => string | null } | null | undefined
): 'f1' | 'shortcuts' | null {
  if (event.defaultPrevented) return null;
  if (event.key === 'F1') {
    return 'f1';
  }
  if ((event.ctrlKey || event.metaKey) && !event.altKey && (event.key === '/' || event.key === '?')) {
    return 'shortcuts';
  }
  if (event.key === '?' && !event.ctrlKey && !event.metaKey && !event.altKey) {
    if (!isEditableTarget(activeElement)) {
      return 'shortcuts';
    }
  }
  return null;
}
