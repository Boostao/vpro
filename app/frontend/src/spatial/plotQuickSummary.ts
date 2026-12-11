import type { PlotBundle, VegRecord } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import type { WorkbenchPlotPoint } from './geospatialPlotsAndAoi';

export type VegetationStratumKey = 'tree' | 'shrub' | 'herb' | 'moss';

export interface PlotQuickVegEntry {
  species: string;
  coverValue: number | null;
  coverDisplay: string;
  layerDetail?: string;
}

export interface PlotQuickVegStratum {
  key: VegetationStratumKey;
  code: 'A' | 'B' | 'C' | 'D';
  label: string;
  totalCover: number | null;
  entries: PlotQuickVegEntry[];
}

export interface PlotQuickSummary {
  plotNumber: string;
  fieldBgc: string;
  siteSeries: string;
  siteUnit: string;
  moistureRegime: string;
  nutrientRegime: string;
  elevation: number | null;
  slope: number | null;
  aspect: number | null;
  date: string;
  surveyor: string;
  generalLocation: string;
  notes: string;
  speciesCount: number;
  vegAvailable: boolean;
  vegUnavailableReason: string;
  strata: PlotQuickVegStratum[];
}

const MAX_COMBINED_COVER = 99;

function cleanText(value: string | null | undefined): string {
  return typeof value === 'string' ? value.trim() : '';
}

function formatPlotSummaryDate(raw: string | null | undefined): string {
  const trimmed = cleanText(raw);
  if (!trimmed) return '';
  // Strip trailing SQL/Access midnight timestamps such as "2000-09-19 00:00:00" or ISO midnight.
  const isoMatch = trimmed.match(/^(\d{4}-\d{2}-\d{2})(?:[ T]00:00:00(?:\.0+)?Z?)?$/);
  if (isoMatch) return isoMatch[1];
  return trimmed;
}

export function formatQuickCover(value: number | null | undefined): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '—';
  if (value <= 0) return '+';
  if (value < 0.1) return '+';
  if (value < 1) return `${Number(value.toFixed(2))}%`;
  if (Number.isInteger(value)) return `${value}%`;
  return `${Number(value.toFixed(1))}%`;
}

function validNum(value: number | null | undefined): number | null {
  return typeof value === 'number' && Number.isFinite(value) ? value : null;
}

function capSum(values: Array<number | null | undefined>): number | null {
  let hasAny = false;
  let total = 0;
  for (const val of values) {
    if (typeof val === 'number' && Number.isFinite(val)) {
      hasAny = true;
      total += val;
    }
  }
  if (!hasAny) return null;
  return Math.min(MAX_COMBINED_COVER, Math.round(total * 100) / 100);
}

function combineCoverValues(existing: number | null, added: number | null): number | null {
  if (existing === null) return added;
  if (added === null) return existing;
  return Math.min(MAX_COMBINED_COVER, Math.round((existing + added) * 100) / 100);
}

function normalizeLayerTag(raw: string | null | undefined): string {
  return cleanText(raw).toUpperCase();
}

function layerMatchesStratum(layer: string, key: VegetationStratumKey): boolean {
  if (!layer) return false;
  switch (key) {
    case 'tree':
      return (
        layer === 'A' ||
        layer === 'A1' ||
        layer === 'A2' ||
        layer === 'A3' ||
        layer === '1' ||
        layer === '2' ||
        layer === '3'
      );
    case 'shrub':
      return (
        layer === 'B' ||
        layer === 'B1' ||
        layer === 'B2' ||
        layer === '4' ||
        layer === '5' ||
        layer === '5A' ||
        layer === '5B' ||
        layer === '5C'
      );
    case 'herb':
      return layer === 'C' || layer === '6';
    case 'moss':
      return layer === 'D' || layer === '7' || layer === '8' || layer === '9' || layer === '10';
  }
}

interface RawStratumAccumulator {
  species: string;
  coverValue: number | null;
  details: string[];
}

function addToBucket(
  bucket: Map<string, RawStratumAccumulator>,
  species: string,
  coverValue: number | null,
  detailParts: string[]
): void {
  const key = species.toUpperCase();
  const prev = bucket.get(key);
  if (!prev) {
    bucket.set(key, {
      species,
      coverValue,
      details: detailParts.filter(Boolean),
    });
    return;
  }
  prev.coverValue = combineCoverValues(prev.coverValue, coverValue);
  for (const part of detailParts) {
    if (part && !prev.details.includes(part)) prev.details.push(part);
  }
}

function finalizeBucket(bucket: Map<string, RawStratumAccumulator>): PlotQuickVegEntry[] {
  return [...bucket.values()]
    .sort((a, b) => {
      const av = a.coverValue ?? -1;
      const bv = b.coverValue ?? -1;
      if (bv !== av) return bv - av;
      return a.species.localeCompare(b.species);
    })
    .map((item) => ({
      species: item.species,
      coverValue: item.coverValue,
      coverDisplay: item.coverValue === null ? '+' : formatQuickCover(item.coverValue),
      ...(item.details.length > 0 ? { layerDetail: item.details.join(' ') } : {}),
    }));
}

function groupVegetationByStratum(
  records: readonly VegRecord[] | null | undefined,
  stratumTotals?: {
    tree?: number | null;
    shrub?: number | null;
    herb?: number | null;
    moss?: number | null;
  }
): { strata: PlotQuickVegStratum[]; speciesCount: number } {
  const treeMap = new Map<string, RawStratumAccumulator>();
  const shrubMap = new Map<string, RawStratumAccumulator>();
  const herbMap = new Map<string, RawStratumAccumulator>();
  const mossMap = new Map<string, RawStratumAccumulator>();
  const uniqueSpecies = new Set<string>();

  for (const rec of records ?? []) {
    const species = cleanText(rec?.species);
    if (!species) continue;
    uniqueSpecies.add(species.toUpperCase());
    const layer = normalizeLayerTag(rec.layer);

    // Tree (A): totalA preferred, else capped sum of Cover1..Cover3 (without mutating raw rows)
    const c1 = validNum(rec.cover1);
    const c2 = validNum(rec.cover2);
    const c3 = validNum(rec.cover3);
    const totalA = validNum(rec.totalA);
    const hasTreeValues = totalA !== null || c1 !== null || c2 !== null || c3 !== null;
    if (hasTreeValues || layerMatchesStratum(layer, 'tree')) {
      const treeCover = totalA !== null ? Math.min(MAX_COMBINED_COVER, totalA) : capSum([c1, c2, c3]);
      const parts: string[] = [];
      if (c1 !== null) parts.push(`A1:${formatQuickCover(c1)}`);
      if (c2 !== null) parts.push(`A2:${formatQuickCover(c2)}`);
      if (c3 !== null) parts.push(`A3:${formatQuickCover(c3)}`);
      addToBucket(treeMap, species, treeCover, parts);
    }

    // Shrub (B): totalB preferred, else capped sum of Cover4, Cover5, Cover5a..5c
    const c4 = validNum(rec.cover4);
    const c5 = validNum(rec.cover5);
    const c5a = validNum(rec.cover5a);
    const c5b = validNum(rec.cover5b);
    const c5c = validNum(rec.cover5c);
    const totalB = validNum(rec.totalB);
    const hasShrubValues =
      totalB !== null || c4 !== null || c5 !== null || c5a !== null || c5b !== null || c5c !== null;
    if (hasShrubValues || layerMatchesStratum(layer, 'shrub')) {
      const shrubCover = totalB !== null ? Math.min(MAX_COMBINED_COVER, totalB) : capSum([c4, c5, c5a, c5b, c5c]);
      const parts: string[] = [];
      if (c4 !== null) parts.push(`B1:${formatQuickCover(c4)}`);
      if (c5 !== null) parts.push(`B2:${formatQuickCover(c5)}`);
      if (c5a !== null) parts.push(`5a:${formatQuickCover(c5a)}`);
      if (c5b !== null) parts.push(`5b:${formatQuickCover(c5b)}`);
      if (c5c !== null) parts.push(`5c:${formatQuickCover(c5c)}`);
      addToBucket(shrubMap, species, shrubCover, parts);
    }

    // Herb (C): Cover6
    const c6 = validNum(rec.cover6);
    if (c6 !== null || layerMatchesStratum(layer, 'herb')) {
      addToBucket(herbMap, species, c6, []);
    }

    // Moss / Lichen (D): Cover7 (plus Cover8..10 epiphytes/substrate moss if present)
    const c7 = validNum(rec.cover7);
    const c8 = validNum(rec.cover8);
    const c9 = validNum(rec.cover9);
    const c10 = validNum(rec.cover10);
    const hasMossValues = c7 !== null || c8 !== null || c9 !== null || c10 !== null;
    if (hasMossValues || layerMatchesStratum(layer, 'moss')) {
      const mossCover = c7 !== null ? Math.min(MAX_COMBINED_COVER, c7) : capSum([c8, c9, c10]);
      const parts: string[] = [];
      if (c8 !== null) parts.push(`Ep8:${formatQuickCover(c8)}`);
      if (c9 !== null) parts.push(`Ep9:${formatQuickCover(c9)}`);
      if (c10 !== null) parts.push(`Ep10:${formatQuickCover(c10)}`);
      addToBucket(mossMap, species, mossCover, parts);
    }
  }

  const strata: PlotQuickVegStratum[] = [
    {
      key: 'tree',
      code: 'A',
      label: 'Tree',
      totalCover: validNum(stratumTotals?.tree),
      entries: finalizeBucket(treeMap),
    },
    {
      key: 'shrub',
      code: 'B',
      label: 'Shrub',
      totalCover: validNum(stratumTotals?.shrub),
      entries: finalizeBucket(shrubMap),
    },
    {
      key: 'herb',
      code: 'C',
      label: 'Herb',
      totalCover: validNum(stratumTotals?.herb),
      entries: finalizeBucket(herbMap),
    },
    {
      key: 'moss',
      code: 'D',
      label: 'Moss / Lichen',
      totalCover: validNum(stratumTotals?.moss),
      entries: finalizeBucket(mossMap),
    },
  ];

  return { strata, speciesCount: uniqueSpecies.size };
}

export function buildPlotQuickSummary(
  bundle: PlotBundle | null | undefined,
  fallbackPlot?: WorkbenchPlotPoint | null
): PlotQuickSummary | null {
  const header = bundle?.header ?? null;
  const plotNumber = cleanText(header?.plotNumber) || cleanText(fallbackPlot?.plotNumber);
  if (!plotNumber) return null;

  const zone = cleanText(header?.zone) || cleanText(fallbackPlot?.zone);
  const subZone = cleanText(header?.subZone) || cleanText(fallbackPlot?.subZone);
  const fieldBgc = `${zone}${subZone}` || cleanText(fallbackPlot?.fieldBgc);
  const siteSeries = cleanText(header?.siteSeries) || cleanText(header?.becSiteUnit);
  const siteUnit = cleanText(fallbackPlot?.siteUnit) || cleanText(header?.userSiteUnit) || siteSeries;

  const veg = bundle?.vegetation ?? null;
  const vegAvailable = veg ? veg.available !== false : true;
  const vegUnavailableReason = vegAvailable ? '' : cleanText(veg?.reason) || 'Vegetation records are unavailable.';

  const grouped = groupVegetationByStratum(veg?.records, {
    tree: header?.strataCoverTree,
    shrub: header?.strataCoverShrub,
    herb: header?.strataCoverHerb,
    moss: header?.strataCoverMoss,
  });

  const noteParts = [cleanText(header?.fieldNotes), cleanText(header?.vegNotes)].filter(Boolean);
  const fallbackNote = noteParts.length === 0 ? cleanText(header?.officeNotes) : '';
  const notes = noteParts.length > 0 ? noteParts.join(' | ') : fallbackNote;

  return {
    plotNumber,
    fieldBgc,
    siteSeries,
    siteUnit,
    moistureRegime: cleanText(header?.moistureRegime),
    nutrientRegime: cleanText(header?.nutrientRegime),
    elevation: validNum(header?.elevation) ?? validNum(fallbackPlot?.elevation),
    slope: validNum(header?.slope) ?? validNum(fallbackPlot?.slope),
    aspect: validNum(header?.aspect) ?? validNum(fallbackPlot?.aspect),
    date: formatPlotSummaryDate(header?.date),
    surveyor: cleanText(header?.surveyor) || cleanText(header?.vegSurveyor) || cleanText(header?.soilSurveyor),
    generalLocation: cleanText(header?.generalLocation),
    notes,
    speciesCount: grouped.speciesCount,
    vegAvailable,
    vegUnavailableReason,
    strata: grouped.strata,
  };
}
