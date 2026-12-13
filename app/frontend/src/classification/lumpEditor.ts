import {
  ClassificationService,
  ContextService,
  ImportExportService,
  PlotEntryService,
  type AttributeLumpApplyResult,
  type AttributeLumpPreview,
  type AttributeLumpRequest,
  type SpeciesAttributeFieldInfo,
  type SpeciesAttributeValueCount,
  type SpeciesItem,
} from '../../bindings/github.com/boostao/vpro/app';
import type { AttributeLumpMatch } from '../../bindings/github.com/boostao/vpro/app/internal/lumping/models';
import type { EditLockState } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';

export type {
  AttributeLumpApplyResult,
  AttributeLumpMatch,
  AttributeLumpPreview,
  AttributeLumpRequest,
  EditLockState,
  SpeciesAttributeFieldInfo,
  SpeciesAttributeValueCount,
  SpeciesItem,
};

export type LumpEditorTab = 'tables' | 'recipes' | 'attributes';
export type AttributeLumpOperator = '=' | '!=' | 'LIKE' | 'IN' | 'NOT_NULL';

export const MAX_ATTRIBUTE_LUMP_CODE_LENGTH = 8;

export const ATTRIBUTE_LUMP_OPERATORS: ReadonlyArray<{ value: AttributeLumpOperator; label: string }> = [
  { value: '=', label: 'Equals (=)' },
  { value: '!=', label: 'Not equal (!=)' },
  { value: 'LIKE', label: 'Matches pattern (LIKE)' },
  { value: 'IN', label: 'In list (IN)' },
  { value: 'NOT_NULL', label: 'Has any value (Not blank)' },
];

export interface LumpTableSummary {
  name: string;
  tableName: string;
  databasePath: string;
  isActiveProject: boolean;
  metadataVersion: string;
  rowCount: number;
  activeCount: number;
  distinctLumpCodes: number;
}

export interface LumpRow {
  lumpCode: string;
  sppCode: string;
  use: boolean;
  scientificName: string;
  englishName: string;
  lifeform?: number | null;
  sourceCatalog: string;
  lumpKnown: boolean;
  ruleOrigin?: string;
}

interface LumpRowInput {
  lumpCode: string;
  sppCode: string;
  use: boolean;
  allowUnlisted?: boolean;
}

interface LumpGroupImpact {
  lumpCode: string;
  sourceSpecies: string[];
  plotCount: number;
  rawObservations: number;
  foldedObservations: number;
  maxFoldedCover: number;
  cappedCells: number;
}

export interface LumpImpactPreview {
  tableName: string;
  databasePath: string;
  totalPlots: number;
  distinctRawSpecies: number;
  distinctFoldedSpecies: number;
  speciesFoldedCount: number;
  rawObservations: number;
  foldedObservations: number;
  mergedCells: number;
  cappedCells: number;
  coverCap: number;
  groups: LumpGroupImpact[];
}

export interface LumpSpec {
  preset?: string;
  collapseInfraspecific: boolean;
  collapseSeedlingAndDeadSuffixes: boolean;
  genusRollups?: string[];
  nonVascularLifeforms?: number[];
  baseLumpTable?: string;
  baseLumpDbPath?: string;
  customRules?: LumpRowInput[];
  scopeToProjectSpecies: boolean;
}

export interface LumpPresetInfo {
  id: string;
  title: string;
  description: string;
  spec: LumpSpec;
}

export interface LumpSpecPreview {
  effectiveSpec: LumpSpec;
  rows: LumpRow[];
  impact: LumpImpactPreview;
}

export interface LumpMaterializeResult {
  table: LumpTableSummary;
  rowsWritten: number;
  impact: LumpImpactPreview;
}

export interface LumpEditorPort {
  discoverLumpTables(contextID: string, externalPaths: string[]): Promise<LumpTableSummary[]>;
  createLumpTable(contextID: string, name: string): Promise<LumpTableSummary>;
  saveAsLumpTable(
    contextID: string,
    sourceTable: string,
    sourceDBPath: string,
    targetName: string
  ): Promise<LumpTableSummary>;
  deleteLumpTable(contextID: string, name: string): Promise<void>;
  getLumpTableRows(contextID: string, tableName: string, dbPath: string): Promise<LumpRow[]>;
  upsertLumpRow(contextID: string, tableName: string, input: LumpRowInput): Promise<LumpRow>;
  updateLumpRow(contextID: string, tableName: string, existingSppCode: string, input: LumpRowInput): Promise<LumpRow>;
  deleteLumpRow(contextID: string, tableName: string, sppCode: string): Promise<void>;
  toggleLumpRow(contextID: string, tableName: string, sppCode: string, use: boolean): Promise<LumpRow>;
  setAllLumpRowsUse(contextID: string, tableName: string, use: boolean): Promise<number>;
  previewLumpImpact(contextID: string, tableName: string, dbPath: string): Promise<LumpImpactPreview>;
  listLumpPresets(): Promise<LumpPresetInfo[]>;
  previewLumpSpec(contextID: string, spec: LumpSpec): Promise<LumpSpecPreview>;
  materializeLumpSpec(
    contextID: string,
    targetName: string,
    spec: LumpSpec,
    replaceExisting: boolean
  ): Promise<LumpMaterializeResult>;
  searchSpecies?: (query: string, limit: number) => Promise<SpeciesItem[]>;
  listSpeciesAttributeFields?: (contextID: string) => Promise<SpeciesAttributeFieldInfo[] | null>;
  listSpeciesAttributeValues?: (contextID: string, fieldName: string) => Promise<SpeciesAttributeValueCount[] | null>;
  previewAttributeLump?: (contextID: string, req: AttributeLumpRequest) => Promise<AttributeLumpPreview>;
  applyAttributeLump?: (
    contextID: string,
    lumpTable: string,
    req: AttributeLumpRequest
  ) => Promise<AttributeLumpApplyResult>;
  getEditLockStatus?: (contextID: string) => Promise<EditLockState | null>;
}

export const defaultLumpEditorPort: LumpEditorPort = {
  discoverLumpTables: (contextID, externalPaths) =>
    ImportExportService.DiscoverLumpTables(contextID, externalPaths) as never,
  createLumpTable: (contextID, name) => ImportExportService.CreateLumpTable(contextID, name) as never,
  saveAsLumpTable: (contextID, sourceTable, sourceDBPath, targetName) =>
    ImportExportService.SaveAsLumpTable(contextID, sourceTable, sourceDBPath, targetName) as never,
  deleteLumpTable: (contextID, name) => ImportExportService.DeleteLumpTable(contextID, name) as never,
  getLumpTableRows: (contextID, tableName, dbPath) =>
    ImportExportService.GetLumpTableRows(contextID, tableName, dbPath) as never,
  upsertLumpRow: (contextID, tableName, input) =>
    ImportExportService.UpsertLumpRow(contextID, tableName, input) as never,
  updateLumpRow: (contextID, tableName, existingSppCode, input) =>
    ImportExportService.UpdateLumpRow(contextID, tableName, existingSppCode, input) as never,
  deleteLumpRow: (contextID, tableName, sppCode) =>
    ImportExportService.DeleteLumpRow(contextID, tableName, sppCode) as never,
  toggleLumpRow: (contextID, tableName, sppCode, use) =>
    ImportExportService.ToggleLumpRow(contextID, tableName, sppCode, use) as never,
  setAllLumpRowsUse: (contextID, tableName, use) =>
    ImportExportService.SetAllLumpRowsUse(contextID, tableName, use) as never,
  previewLumpImpact: (contextID, tableName, dbPath) =>
    ImportExportService.PreviewLumpImpact(contextID, tableName, dbPath) as never,
  listLumpPresets: () => ImportExportService.ListLumpPresets() as never,
  previewLumpSpec: (contextID, spec) => ImportExportService.PreviewLumpSpec(contextID, spec) as never,
  materializeLumpSpec: (contextID, targetName, spec, replaceExisting) =>
    ImportExportService.MaterializeLumpSpec(contextID, targetName, spec, replaceExisting) as never,
  searchSpecies: (query, limit) => PlotEntryService.SearchSpecies(query, limit) as never,
  listSpeciesAttributeFields: (contextID) => ClassificationService.ListSpeciesAttributeFields(contextID) as never,
  listSpeciesAttributeValues: (contextID, fieldName) =>
    ClassificationService.ListSpeciesAttributeValues(contextID, fieldName) as never,
  previewAttributeLump: (contextID, req) => ClassificationService.PreviewAttributeLump(contextID, req) as never,
  applyAttributeLump: (contextID, lumpTable, req) =>
    ClassificationService.ApplyAttributeLump(contextID, lumpTable, req) as never,
  getEditLockStatus: (contextID) =>
    typeof ContextService?.GetEditLockStatus === 'function'
      ? (ContextService.GetEditLockStatus(contextID) as never)
      : Promise.resolve(null),
};

const LUMP_NAME_PATTERN = /^[A-Za-z][A-Za-z0-9_]{0,30}$/;
const RESERVED_LUMP_NAMES = new Set(['none', 'combinedspp', 'attribute']);

function hasWellFormedUnicode(value: string): boolean {
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i);
    if (code === 0) return false;
    if (code >= 0xd800 && code <= 0xdbff) {
      if (i + 1 >= value.length) return false;
      const low = value.charCodeAt(i + 1);
      if (low < 0xdc00 || low > 0xdfff) return false;
      i++;
    } else if (code >= 0xdc00 && code <= 0xdfff) {
      return false;
    }
  }
  return true;
}

export function validateLumpBaseName(raw: string): { valid: boolean; normalized: string; error: string } {
  if (typeof raw !== 'string' || !hasWellFormedUnicode(raw)) {
    return { valid: false, normalized: '', error: 'Enter a valid lump table name.' };
  }
  let trimmed = raw.trim();
  if (trimmed.toLowerCase().endsWith('_lump')) {
    trimmed = trimmed.slice(0, -5);
  }
  if (!trimmed) {
    return { valid: false, normalized: '', error: 'Lump table name is required.' };
  }
  if (!LUMP_NAME_PATTERN.test(trimmed)) {
    return {
      valid: false,
      normalized: trimmed,
      error:
        'Lump table name must start with a letter and contain only letters, digits, or underscores (max 31 chars).',
    };
  }
  const lower = trimmed.toLowerCase();
  if (RESERVED_LUMP_NAMES.has(lower) || lower.startsWith('usys')) {
    return { valid: false, normalized: trimmed, error: `Lump table name "${trimmed}" is reserved by VPro.` };
  }
  return { valid: true, normalized: trimmed, error: '' };
}

export function validateLumpRowDraft(
  lumpCode: string,
  sppCode: string
): {
  valid: boolean;
  lumpCode: string;
  sppCode: string;
  error: string;
} {
  if (
    typeof lumpCode !== 'string' ||
    typeof sppCode !== 'string' ||
    !hasWellFormedUnicode(lumpCode) ||
    !hasWellFormedUnicode(sppCode)
  ) {
    return { valid: false, lumpCode: '', sppCode: '', error: 'Species and lump codes must contain valid Unicode.' };
  }
  const cleanLump = lumpCode.trim().toUpperCase();
  const cleanSpp = sppCode.trim().toUpperCase();
  if (!cleanLump) {
    return { valid: false, lumpCode: cleanLump, sppCode: cleanSpp, error: 'Target LumpCode is required.' };
  }
  if (!cleanSpp) {
    return { valid: false, lumpCode: cleanLump, sppCode: cleanSpp, error: 'Source SppCode is required.' };
  }
  // JavaScript string .length measures UTF-16 code units directly
  if (cleanLump.length > 50) {
    return { valid: false, lumpCode: cleanLump, sppCode: cleanSpp, error: 'LumpCode must be at most 50 characters.' };
  }
  if (cleanSpp.length > 8) {
    return { valid: false, lumpCode: cleanLump, sppCode: cleanSpp, error: 'SppCode must be at most 8 characters.' };
  }
  if (cleanLump === cleanSpp) {
    return {
      valid: false,
      lumpCode: cleanLump,
      sppCode: cleanSpp,
      error: 'LumpCode and SppCode must not be identical.',
    };
  }
  return { valid: true, lumpCode: cleanLump, sppCode: cleanSpp, error: '' };
}

export function parseGenusRollupTokens(raw: string): string[] {
  if (!raw || typeof raw !== 'string') return [];
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of raw.split(/[,;\n]+/)) {
    const token = part.trim().toUpperCase();
    if (token && !seen.has(token)) {
      seen.add(token);
      out.push(token);
    }
  }
  return out;
}

export function parseAttributeInValues(raw: string, selected: readonly string[] = []): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  const add = (item: string) => {
    const trimmed = item.trim();
    if (!trimmed) return;
    const key = trimmed.toUpperCase();
    if (!seen.has(key)) {
      seen.add(key);
      out.push(trimmed);
    }
  };
  for (const item of selected) {
    if (typeof item === 'string') add(item);
  }
  if (typeof raw === 'string' && raw.trim()) {
    for (const part of raw.split(/[,;\n]+/)) add(part);
  }
  return out;
}

export function validateAttributeLumpDraft(params: {
  field: string;
  operator: AttributeLumpOperator;
  value: string;
  values?: readonly string[];
  targetLumpCode: string;
}): {
  valid: boolean;
  normalizedLumpCode: string;
  normalizedValues: string[];
  error: string;
} {
  const field = typeof params.field === 'string' ? params.field.trim() : '';
  if (!field) {
    return { valid: false, normalizedLumpCode: '', normalizedValues: [], error: 'Select a species attribute field.' };
  }
  if (typeof params.targetLumpCode !== 'string' || !hasWellFormedUnicode(params.targetLumpCode)) {
    return {
      valid: false,
      normalizedLumpCode: '',
      normalizedValues: [],
      error: 'Target LumpCode must contain valid characters.',
    };
  }
  const cleanLump = params.targetLumpCode.trim().toUpperCase();
  if (!cleanLump) {
    return {
      valid: false,
      normalizedLumpCode: '',
      normalizedValues: [],
      error: 'Enter a target LumpCode (1 to 8 characters).',
    };
  }
  if (cleanLump.length > MAX_ATTRIBUTE_LUMP_CODE_LENGTH) {
    return {
      valid: false,
      normalizedLumpCode: cleanLump,
      normalizedValues: [],
      error: `Target LumpCode must be at most ${MAX_ATTRIBUTE_LUMP_CODE_LENGTH} characters.`,
    };
  }
  const op = params.operator;
  const rawValue = typeof params.value === 'string' ? params.value.trim() : '';
  if (op === '=' || op === '!=') {
    if (!rawValue) {
      return {
        valid: false,
        normalizedLumpCode: cleanLump,
        normalizedValues: [],
        error: 'Choose or enter an attribute value to match.',
      };
    }
    return { valid: true, normalizedLumpCode: cleanLump, normalizedValues: [], error: '' };
  }
  if (op === 'LIKE') {
    if (!rawValue) {
      return {
        valid: false,
        normalizedLumpCode: cleanLump,
        normalizedValues: [],
        error: 'Enter a text pattern (use * or ? as wildcards).',
      };
    }
    return { valid: true, normalizedLumpCode: cleanLump, normalizedValues: [], error: '' };
  }
  if (op === 'IN') {
    const normalizedValues = parseAttributeInValues(rawValue, params.values ?? []);
    if (normalizedValues.length === 0) {
      return {
        valid: false,
        normalizedLumpCode: cleanLump,
        normalizedValues: [],
        error: 'Select or enter at least one attribute value.',
      };
    }
    return { valid: true, normalizedLumpCode: cleanLump, normalizedValues, error: '' };
  }
  if (op === 'NOT_NULL') {
    return { valid: true, normalizedLumpCode: cleanLump, normalizedValues: [], error: '' };
  }
  return { valid: false, normalizedLumpCode: cleanLump, normalizedValues: [], error: 'Choose a valid operator.' };
}

export function groupLumpRowsByCode(
  rows: LumpRow[]
): Array<{ lumpCode: string; activeCount: number; rows: LumpRow[] }> {
  const map = new Map<string, LumpRow[]>();
  for (const row of rows) {
    const key = row.lumpCode || '(UNASSIGNED)';
    const bucket = map.get(key);
    if (bucket) {
      bucket.push(row);
    } else {
      map.set(key, [row]);
    }
  }
  return Array.from(map.entries())
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([lumpCode, items]) => ({
      lumpCode,
      activeCount: items.filter((r) => r.use).length,
      rows: items.slice().sort((a, b) => a.sppCode.localeCompare(b.sppCode)),
    }));
}
