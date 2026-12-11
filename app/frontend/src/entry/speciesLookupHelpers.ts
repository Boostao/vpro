import type { SpeciesItem, VegetationSpeciesOption } from '../../bindings/github.com/boostao/vpro/app';
import type { SpeciesLists } from './vegetationSpeciesEditor';

export interface SpeciesLookupEntry {
  code: string;
  scientificName: string;
  englishName: string;
  lifeform: number | null;
  codeType: string | null;
}

export interface ResolvedSpeciesDisplay {
  code: string;
  botanicalName: string;
  englishName: string;
  recognized: boolean;
}

export function speciesKey(code: string | null | undefined): string {
  return (code ?? '').trim().toUpperCase();
}

export function buildSpeciesLookupMap(
  lists: SpeciesLists,
  remoteResolved: Record<string, SpeciesItem | null> = {}
): Map<string, SpeciesLookupEntry> {
  const map = new Map<string, SpeciesLookupEntry>();
  for (const rows of Object.values(lists)) {
    if (!Array.isArray(rows)) continue;
    for (const row of rows) {
      const code = row?.code?.trim();
      if (!code) continue;
      const key = code.toUpperCase();
      if (map.has(key)) continue;
      map.set(key, {
        code,
        scientificName: row.scientificName?.trim() ?? '',
        englishName: row.englishName?.trim() ?? '',
        lifeform: row.lifeform ?? null,
        codeType: row.codeType ?? null,
      });
    }
  }
  for (const [k, item] of Object.entries(remoteResolved)) {
    if (!item || !item.code) continue;
    const key = k.toUpperCase();
    if (!map.has(key)) {
      map.set(key, {
        code: item.code.trim(),
        scientificName: item.scientificName?.trim() ?? '',
        englishName: item.englishName?.trim() ?? '',
        lifeform: item.lifeform ?? null,
        codeType: null,
      });
    }
  }
  return map;
}

export function resolveSpeciesDisplay(
  index: ReadonlyMap<string, SpeciesLookupEntry>,
  rawCode: string | null | undefined
): ResolvedSpeciesDisplay {
  const code = (rawCode ?? '').trim();
  if (!code) {
    return { code: '', botanicalName: '', englishName: '', recognized: false };
  }
  const hit = index.get(code.toUpperCase());
  if (!hit) {
    return { code, botanicalName: '', englishName: '', recognized: false };
  }
  return {
    code: hit.code,
    botanicalName: hit.scientificName || hit.englishName || '',
    englishName: hit.englishName,
    recognized: true,
  };
}

export function filterSpeciesEntries(
  formRows: readonly VegetationSpeciesOption[] | undefined,
  remoteMatches: readonly SpeciesItem[],
  rawQuery: string,
  limit = 40
): SpeciesLookupEntry[] {
  const q = rawQuery.trim().toLowerCase();
  const seen = new Set<string>();
  const combined: SpeciesLookupEntry[] = [];

  for (const row of formRows ?? []) {
    const code = row?.code?.trim();
    if (!code) continue;
    const key = code.toUpperCase();
    if (seen.has(key)) continue;
    seen.add(key);
    combined.push({
      code,
      scientificName: row.scientificName?.trim() ?? '',
      englishName: row.englishName?.trim() ?? '',
      lifeform: row.lifeform ?? null,
      codeType: row.codeType ?? null,
    });
  }
  for (const row of remoteMatches) {
    const code = row?.code?.trim();
    if (!code) continue;
    const key = code.toUpperCase();
    if (seen.has(key)) continue;
    seen.add(key);
    combined.push({
      code,
      scientificName: row.scientificName?.trim() ?? '',
      englishName: row.englishName?.trim() ?? '',
      lifeform: row.lifeform ?? null,
      codeType: null,
    });
  }

  if (!q) return combined.slice(0, limit);

  const exact: SpeciesLookupEntry[] = [];
  const codePrefix: SpeciesLookupEntry[] = [];
  const namePrefix: SpeciesLookupEntry[] = [];
  const contains: SpeciesLookupEntry[] = [];

  for (const item of combined) {
    const c = item.code.toLowerCase();
    const s = item.scientificName.toLowerCase();
    const e = item.englishName.toLowerCase();
    if (c === q) exact.push(item);
    else if (c.startsWith(q)) codePrefix.push(item);
    else if (s.startsWith(q) || e.startsWith(q)) namePrefix.push(item);
    else if (c.includes(q) || s.includes(q) || e.includes(q)) contains.push(item);
  }

  return [...exact, ...codePrefix, ...namePrefix, ...contains].slice(0, limit);
}
