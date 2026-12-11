import type { CancellableRead } from '../shared/readRequests';
import { DatasheetService } from '../../bindings/github.com/boostao/vpro/app';
import { notifications } from '../shell/notificationService.svelte';

export { notifications };

export type DatasheetTableKey =
  'Env' | 'Admin' | 'Veg' | 'Humus' | 'Mineral' | 'Other' | 'SU' | 'Lump' | 'Hierarchy' | 'Audit' | 'Metadata';

export const CANONICAL_DATASHEET_KEYS: readonly DatasheetTableKey[] = [
  'Env',
  'Admin',
  'Veg',
  'Humus',
  'Mineral',
  'Other',
  'SU',
  'Lump',
  'Hierarchy',
];

export const ALL_DATASHEET_KEYS: readonly DatasheetTableKey[] = [...CANONICAL_DATASHEET_KEYS, 'Audit', 'Metadata'];

const EDITABLE_CHILD_TABLE_KEYS: readonly DatasheetTableKey[] = ['Veg', 'Humus', 'Mineral', 'Other'];

export function isEditableChildTable(tableKey: string): boolean {
  return (EDITABLE_CHILD_TABLE_KEYS as readonly string[]).includes(tableKey);
}

export function isReadOnlyDatasheetTable(tableKey: string, readOnlyFlag?: boolean): boolean {
  return Boolean(readOnlyFlag) || tableKey === 'Audit' || tableKey === 'Metadata';
}

export interface DatasheetStorageCell {
  storage: 'null' | 'text' | 'integer' | 'real' | 'blob';
  text?: string | null;
  integer?: string | null;
  real?: number | null;
  blobHex?: string | null;
}

export interface DatasheetColumnMeta {
  name: string;
  declaredType: string;
  kind: 'text' | 'integer' | 'single' | 'double' | 'boolean';
  pinned: boolean;
  editable: boolean;
  protected: boolean;
  maxUtf16: number;
  isCoverSingle: boolean;
  isBoolean: boolean;
}

export interface DatasheetTableInfo {
  key: DatasheetTableKey;
  label: string;
  role: string;
  tableName: string;
  pinnedColumn: string;
  available: boolean;
  unavailableReason?: string;
  editable: boolean;
  readOnly?: boolean;
  rowCount: number;
  columns: DatasheetColumnMeta[];
}

export interface DatasheetSortSpec {
  column: string;
  direction: 'asc' | 'desc';
}

export interface DatasheetFilterSpec {
  column: string;
  op: 'contains' | 'eq' | 'starts_with' | 'ends_with' | 'is_null' | 'not_null';
  value: string;
}

interface DatasheetPageRequest {
  tableKey: string;
  offset: number;
  limit: number;
  sort: DatasheetSortSpec[];
  filters: DatasheetFilterSpec[];
  globalSearch: string;
  scopeToActiveSU: boolean;
}

export interface DatasheetRow {
  rowId: string;
  cells: DatasheetStorageCell[];
}

export interface DatasheetPage {
  contextId: string;
  project: string;
  projectPath: string;
  su: string;
  hierarchy: string;
  tableKey: DatasheetTableKey;
  tableName: string;
  pinnedColumn: string;
  columns: DatasheetColumnMeta[];
  rows: DatasheetRow[];
  offset: number;
  limit: number;
  totalRows: number;
  canEditMaster: boolean;
  readOnly?: boolean;
  scopeToActiveSU: boolean;
}

export interface DatasheetCellEdit {
  rowId: string;
  column: string;
  before: DatasheetStorageCell;
  after: DatasheetStorageCell;
}

interface DatasheetEditRequest {
  tableKey: string;
  edits: DatasheetCellEdit[];
}

interface DatasheetEditResult {
  contextId: string;
  tableKey: string;
  tableName: string;
  updatedRows: number;
  updatedCells: number;
  auditRows: number;
}

interface DatasheetFindReplaceRequest {
  tableKey: string;
  column: string;
  findText: string;
  replaceText: string;
  matchCase: boolean;
  exactCell: boolean;
  filters: DatasheetFilterSpec[];
  globalSearch: string;
  scopeToActiveSU: boolean;
  maxPreview: number;
}

interface DatasheetFindReplaceItem {
  rowId: string;
  pinnedIdentity: string;
  column: string;
  beforeText: string;
  afterText: string;
  edit: DatasheetCellEdit;
  validationError?: string;
  beforeCell: DatasheetStorageCell;
  afterCell: DatasheetStorageCell;
}

export interface DatasheetFindReplacePreview {
  contextId: string;
  tableKey: string;
  tableName: string;
  column: string;
  matchedRows: number;
  validCount: number;
  invalidCount: number;
  items: DatasheetFindReplaceItem[];
  truncated: boolean;
}

interface DatasheetInsertChildRowRequest {
  tableKey: string;
  plotNumber: string;
  cells: Record<string, DatasheetStorageCell>;
}

interface DatasheetInsertChildRowResult {
  contextId: string;
  tableKey: string;
  tableName: string;
  plotNumber: string;
  rowId: string;
  id: number;
  auditRows: number;
}

interface DatasheetDeleteChildRowRequest {
  tableKey: string;
  rowId: string;
  expectedPlotNumber?: string;
  expectedId?: number | null;
}

interface DatasheetDeleteChildRowResult {
  contextId: string;
  tableKey: string;
  tableName: string;
  plotNumber: string;
  rowId: string;
  deletedId: number;
  auditRows: number;
}

export interface DatasheetBackendPort {
  listTables(contextId: string): CancellableRead<DatasheetTableInfo[]>;
  listAllTables?(contextId: string): CancellableRead<DatasheetTableInfo[]>;
  getPage(contextId: string, request: DatasheetPageRequest): CancellableRead<DatasheetPage>;
  previewFindReplace(
    contextId: string,
    request: DatasheetFindReplaceRequest
  ): CancellableRead<DatasheetFindReplacePreview>;
  applyEdits(contextId: string, request: DatasheetEditRequest): Promise<DatasheetEditResult>;
  insertChildRow?(contextId: string, request: DatasheetInsertChildRowRequest): Promise<DatasheetInsertChildRowResult>;
  deleteChildRow?(contextId: string, request: DatasheetDeleteChildRowRequest): Promise<DatasheetDeleteChildRowResult>;
}

export const defaultDatasheetBackendPort: DatasheetBackendPort = {
  listTables: (contextId: string) => DatasheetService.ListDatasheetTables(contextId) as never,
  listAllTables: (contextId: string) => DatasheetService.ListDatasheetAllTables(contextId) as never,
  getPage: (contextId: string, request: DatasheetPageRequest) =>
    DatasheetService.GetDatasheetPage(contextId, request) as never,
  previewFindReplace: (contextId: string, request: DatasheetFindReplaceRequest) =>
    DatasheetService.PreviewDatasheetFindReplace(contextId, request) as never,
  applyEdits: (contextId: string, request: DatasheetEditRequest) =>
    DatasheetService.ApplyDatasheetEdits(contextId, request as never) as never,
  insertChildRow: (contextId: string, request: DatasheetInsertChildRowRequest) =>
    DatasheetService.InsertDatasheetChildRow(contextId, request as never) as never,
  deleteChildRow: (contextId: string, request: DatasheetDeleteChildRowRequest) =>
    DatasheetService.DeleteDatasheetChildRow(contextId, request as never) as never,
};

interface VirtualWindowSlice {
  startIndex: number;
  endIndex: number;
  topSpacerPx: number;
  bottomSpacerPx: number;
}

export function computeVirtualWindow(
  scrollTop: number,
  viewportHeight: number,
  rowHeight: number,
  totalRows: number,
  overscan = 6
): VirtualWindowSlice {
  const safeRowHeight = Math.max(20, rowHeight);
  const safeTotal = Math.max(0, totalRows);
  if (safeTotal === 0) {
    return { startIndex: 0, endIndex: 0, topSpacerPx: 0, bottomSpacerPx: 0 };
  }
  const safeScroll = Math.max(0, scrollTop);
  const visibleCount = Math.max(1, Math.ceil(Math.max(safeRowHeight, viewportHeight) / safeRowHeight));
  const rawStart = Math.floor(safeScroll / safeRowHeight);
  const startIndex = Math.max(0, Math.min(safeTotal - 1, rawStart - overscan));
  const endIndex = Math.min(safeTotal, rawStart + visibleCount + overscan);
  const topSpacerPx = startIndex * safeRowHeight;
  const bottomSpacerPx = Math.max(0, (safeTotal - endIndex) * safeRowHeight);
  return { startIndex, endIndex, topSpacerPx, bottomSpacerPx };
}

export type DatasheetDensity = 'ultra' | 'compact' | 'comfortable';

export const DEFAULT_DATASHEET_DENSITY: DatasheetDensity = 'compact';

export const DATASHEET_DENSITY_PRESETS: Record<
  DatasheetDensity,
  { label: string; shortLabel: string; rowHeight: number }
> = {
  ultra: { label: 'Ultra-Compact', shortLabel: 'Ultra', rowHeight: 22 },
  compact: { label: 'Compact', shortLabel: 'Compact', rowHeight: 26 },
  comfortable: { label: 'Comfortable', shortLabel: 'Comfortable', rowHeight: 34 },
};

const DATASHEET_DENSITY_STORAGE_KEY = 'vpro.datasheet.density';

export function loadDatasheetDensity(): DatasheetDensity {
  try {
    const raw = typeof localStorage !== 'undefined' ? localStorage.getItem(DATASHEET_DENSITY_STORAGE_KEY) : null;
    if (raw === 'ultra' || raw === 'compact' || raw === 'comfortable') return raw;
  } catch {
    // Ignore unavailable storage (SSR / restricted context).
  }
  return DEFAULT_DATASHEET_DENSITY;
}

export function saveDatasheetDensity(density: DatasheetDensity): void {
  try {
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(DATASHEET_DENSITY_STORAGE_KEY, density);
    }
  } catch {
    // Ignore storage write failures.
  }
}

const MIDNIGHT_DATE_RE = /^(\d{4}-\d{2}-\d{2})[ T]00:00:00(?:\.0+)?$/;

export function isDateLikeColumn(col: Pick<DatasheetColumnMeta, 'name' | 'declaredType' | 'kind'>): boolean {
  if (!col || col.kind !== 'text') return false;
  const nameLower = (col.name ?? '').toLowerCase();
  if (nameLower === 'date' || nameLower.endsWith('date') || nameLower === 'editwhen') return true;
  return (col.declaredType ?? '').toUpperCase().includes('DATE');
}

export function stripMidnightTimestamp(raw: string): string {
  const match = MIDNIGHT_DATE_RE.exec(raw);
  return match ? match[1] : raw;
}

const BEC_COLUMN_LABELS: Readonly<Record<string, string>> = {
  PlotNumber: 'Plot Number',
  FieldNumber: 'Field Number',
  ProjectID: 'Project ID',
  Date: 'Survey Date (YYYY-MM-DD)',
  SiteSurveyor: 'Site Surveyor',
  PlotRepresenting: 'Plot Representing',
  Location: 'Location',
  Ecosection: 'Ecosection',
  NtsMapSheet: 'NTS Map Sheet',
  UTMZone: 'UTM Zone',
  UTMEasting: 'UTM Easting',
  UTMNorthing: 'UTM Northing',
  Latitude: 'Latitude',
  Longitude: 'Longitude',
  Elevation: 'Elevation (m)',
  SlopeGradient: 'Slope Gradient (%)',
  Aspect: 'Aspect (deg)',
  MesoSlopePosition: 'Meso Slope Position',
  SurfaceShape: 'Surface Shape',
  SurfaceTopographyType: 'Surface Topography Type',
  SurfaceTopographySize: 'Surface Topography Size',
  MoistureRegime: 'Soil Moisture Regime (rSMR)',
  NutrientRegime: 'Soil Nutrient Regime (rSNR)',
  MoistureRegimeSub: 'Actual Moisture Regime (aSMR)',
  Zone: 'BGC Zone',
  SubZone: 'BGC Subzone / Variant',
  SiteSeries: 'Site Series',
  SiteModifier1: 'Site Modifier 1',
  SiteModifier2: 'Site Modifier 2',
  TransZone: 'Transitional BGC Zone',
  TransSubZone: 'Transitional Subzone',
  TransSiteSeries: 'Transitional Site Series',
  FSRegionDistrict: 'Forest Region / District',
  StructuralStage: 'Structural Stage',
  StructuralStageMod: 'Structural Stage Modifier',
  StandAge: 'Stand Age',
  SuccessionalStatus: 'Successional Status',
  SiteUnit: 'Site Unit',
  UserSiteUnit: 'Working Site Unit',
  BECSiteUnit: 'Master BEC Site Unit',
  Species: 'Species Code',
  TotalA: 'Total Tree Cover (A %)',
  TotalB: 'Total Shrub Cover (B %)',
  Cover1: 'Dominant Tree Cover (A1 %)',
  Cover2: 'Main Canopy Tree Cover (A2 %)',
  Cover3: 'Sub-Canopy Tree Cover (A3 %)',
  Cover4: 'Tall Shrub Cover (B1 %)',
  Cover5: 'Low Shrub Cover (B2 %)',
  Cover5a: 'Shrub Sub-Layer B2a (%)',
  Cover5b: 'Shrub Sub-Layer B2b (%)',
  Cover5c: 'Shrub Sub-Layer B2c (%)',
  Cover6: 'Herb Layer Cover (C %)',
  Cover7: 'Moss / Lichen Cover (D %)',
  Cover8: 'Decaying Wood Cover (Dw %)',
  Cover9: 'Rock Cover (Dr %)',
  Cover10: 'Epiphyte Cover (Ep %)',
  Horizon: 'Soil Horizon',
  UpperDepth: 'Upper Depth (cm)',
  LowerDepth: 'Lower Depth (cm)',
  Texture: 'Soil Texture',
  Colour: 'Munsell Colour',
  HumusForm: 'Humus Form',
  HumusThickness: 'Humus Thickness (cm)',
  StrataCoverTotal: 'Strata Cover Total (%)',
  SpeciesListComplete: 'Species List Complete',
  SiteNotes: 'Site Notes',
  VegNotes: 'Vegetation Notes',
  SoilNotes: 'Soil Notes',
  Flag: 'Plot Lock Flag',
  MyLayer: 'Layer Code',
  LumpCode: 'Lump Group Code',
  SppCode: 'Species Code',
  _Use: 'Active Rule',
};

function humanizeColumnName(name: string): string {
  if (Object.hasOwn(BEC_COLUMN_LABELS, name)) return BEC_COLUMN_LABELS[name];
  return name
    .replace(/^_+/, '')
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/([A-Z]+)([A-Z][a-z])/g, '$1 $2')
    .replace(/_/g, ' ')
    .trim();
}

export function formatDatasheetColumnTooltip(col: DatasheetColumnMeta): string {
  const label = humanizeColumnName(col.name);
  let kindHint = 'Text';
  if (col.isCoverSingle) kindHint = 'Percent cover (< 100)';
  else if (col.isBoolean) kindHint = 'Yes / No';
  else if (isDateLikeColumn(col)) kindHint = 'Date';
  else if (col.kind === 'integer') kindHint = 'Whole number';
  else if (col.kind === 'single' || col.kind === 'double') kindHint = 'Decimal number';

  const flags: string[] = [kindHint];
  if (col.protected) flags.push('Protected');
  else if (!col.editable) flags.push('Read-only');
  return `${label} (${flags.join(' · ')})`;
}

export function formatCellForEditor(cell: DatasheetStorageCell | undefined, col: DatasheetColumnMeta): string {
  if (!cell || cell.storage === 'null') return '';
  if (cell.storage === 'text') {
    const text = cell.text ?? '';
    return isDateLikeColumn(col) ? stripMidnightTimestamp(text) : text;
  }
  if (cell.storage === 'integer') {
    if (col.isBoolean) {
      return cell.integer === '0' ? 'false' : 'true';
    }
    return cell.integer ?? '';
  }
  if (cell.storage === 'real') {
    if (cell.real === null || cell.real === undefined) return '';
    return Number(cell.real.toPrecision(15)).toString();
  }
  if (cell.storage === 'blob') return cell.blobHex ?? '';
  return '';
}

interface ParsedCellResult {
  cell: DatasheetStorageCell | null;
  error: string;
}

const MAX_FLOAT32 = 3.4028234663852886e38;

function hasUnpairedSurrogate(text: string): boolean {
  for (let i = 0; i < text.length; i++) {
    const code = text.charCodeAt(i);
    if (code >= 0xd800 && code <= 0xdbff) {
      const next = text.charCodeAt(i + 1);
      if (!(next >= 0xdc00 && next <= 0xdfff)) return true;
      i++;
    } else if (code >= 0xdc00 && code <= 0xdfff) {
      return true;
    }
  }
  return false;
}

export function isColumnEditable(tableKey: string, col: DatasheetColumnMeta, canEditMaster: boolean): boolean {
  if (tableKey === 'Audit' || tableKey === 'Metadata') {
    return false;
  }
  if (!col.editable) {
    return false;
  }
  if (col.protected) {
    if (col.name === 'HumusThickness' || col.name === 'StrataCoverTotal') {
      return false;
    }
    return canEditMaster;
  }
  return true;
}

export function parseAndValidateCellInput(
  tableKey: string,
  col: DatasheetColumnMeta,
  rawInput: string,
  canEditMaster: boolean
): ParsedCellResult {
  if (tableKey === 'Audit' || tableKey === 'Metadata') {
    return {
      cell: null,
      error: `${tableKey} is strictly read-only in datasheet mode.`,
    };
  }
  if (tableKey === 'Admin' && col.name === 'BECSiteUnit' && !canEditMaster) {
    return {
      cell: null,
      error: 'BEC Master editing is restricted to the custodian; edit UserSiteUnit instead.',
    };
  }
  if (!col.editable) {
    return { cell: null, error: `${col.name} is read-only in datasheet mode.` };
  }
  if (col.protected && !isColumnEditable(tableKey, col, canEditMaster)) {
    return {
      cell: null,
      error: `${col.name} is a protected column and cannot be edited unless custodian-unlocked.`,
    };
  }
  if (rawInput.includes('\u0000') || hasUnpairedSurrogate(rawInput)) {
    return { cell: null, error: `${col.name} contains invalid Unicode or NUL characters.` };
  }

  if (rawInput === '') {
    const nonNullRequired =
      (tableKey === 'Env' && col.name === 'PlotNumber') ||
      (tableKey === 'Admin' && col.name === 'Plot') ||
      (tableKey === 'Veg' && (col.name === 'PlotNumber' || col.name === 'Species')) ||
      (tableKey === 'Humus' && col.name === 'PlotNumber') ||
      (tableKey === 'Mineral' && col.name === 'PlotNumber') ||
      (tableKey === 'Other' && col.name === 'PlotNumber') ||
      (tableKey === 'Hierarchy' && col.name === 'Name');
    if (nonNullRequired) {
      return { cell: null, error: `${tableKey}.${col.name} cannot be blank.` };
    }
    return { cell: { storage: 'null' }, error: '' };
  }

  if (col.isBoolean) {
    const lower = rawInput.trim().toLowerCase();
    if (['true', '-1', '1', 'yes', 'y'].includes(lower)) {
      return { cell: { storage: 'integer', integer: '-1' }, error: '' };
    }
    if (['false', '0', 'no', 'n'].includes(lower)) {
      return { cell: { storage: 'integer', integer: '0' }, error: '' };
    }
    return { cell: null, error: `${col.name} requires boolean true/false (-1 or 0).` };
  }

  if (col.kind === 'text') {
    // JavaScript string .length measures exact UTF-16 code units!
    if (col.maxUtf16 > 0 && rawInput.length > col.maxUtf16) {
      const charCount = Array.from(rawInput).length;
      const error =
        charCount > col.maxUtf16
          ? `${col.name} must be ${col.maxUtf16} characters or fewer (entered ${charCount} characters).`
          : `${col.name} exceeds the ${col.maxUtf16}-character limit (${charCount} characters, ${rawInput.length} UTF-16 units for symbols).`;
      return {
        cell: null,
        error,
      };
    }
    if (
      rawInput.trim() === '' &&
      (col.name === 'PlotNumber' ||
        col.name === 'Plot' ||
        (tableKey === 'Veg' && col.name === 'Species') ||
        (tableKey === 'Hierarchy' && col.name === 'Name'))
    ) {
      return { cell: null, error: `${col.name} cannot be whitespace-only.` };
    }
    return { cell: { storage: 'text', text: rawInput }, error: '' };
  }

  if (col.kind === 'integer') {
    const trimmed = rawInput.trim();
    if (!/^-?\d+$/.test(trimmed)) {
      return { cell: null, error: `${col.name} requires a whole integer.` };
    }
    const num = Number(trimmed);
    if (!Number.isSafeInteger(num)) {
      return { cell: null, error: `${col.name} integer is out of bounds.` };
    }
    const isInt32 = col.declaredType.toUpperCase() === 'INTEGER' || ['ID', 'LL', 'PV', 'Parent'].includes(col.name);
    if (isInt32) {
      if (num < -2147483648 || num > 2147483647) {
        return { cell: null, error: `${col.name} exceeds Access Long (-2147483648..2147483647).` };
      }
    } else if (num < -32768 || num > 32767) {
      return { cell: null, error: `${col.name} exceeds Access Integer (-32768..32767).` };
    }
    if (tableKey === 'Hierarchy' && col.name === 'Level' && (num < 1 || num > 11)) {
      return { cell: null, error: 'Hierarchy.Level must be between 1 and 11.' };
    }
    return { cell: { storage: 'integer', integer: String(num) }, error: '' };
  }

  if (col.kind === 'single') {
    const trimmed = rawInput.trim();
    const num = Number(trimmed);
    if (trimmed === '' || !Number.isFinite(num) || Math.abs(num) > MAX_FLOAT32) {
      return { cell: null, error: `${col.name} requires a valid numeric value.` };
    }
    // Narrow float64 -> float32 via Math.fround BEFORE checking `< 100`!
    const narrowed = Math.fround(num);
    if (!Number.isFinite(narrowed)) {
      return { cell: null, error: `${col.name} number is too large.` };
    }
    if (col.isCoverSingle) {
      if (narrowed >= 100) {
        return {
          cell: null,
          error: `${col.name} percent cover must be under 100 (or blank).`,
        };
      }
      if (narrowed < 0) {
        return { cell: null, error: `${col.name} cover cannot be negative.` };
      }
    }
    const normalized = Object.is(narrowed, -0) ? 0 : narrowed;
    return { cell: { storage: 'real', real: normalized }, error: '' };
  }

  if (col.kind === 'double') {
    const trimmed = rawInput.trim();
    const num = Number(trimmed);
    if (trimmed === '' || !Number.isFinite(num)) {
      return { cell: null, error: `${col.name} requires a finite number.` };
    }
    const normalized = Object.is(num, -0) ? 0 : num;
    return { cell: { storage: 'real', real: normalized }, error: '' };
  }

  return { cell: { storage: 'text', text: rawInput }, error: '' };
}

export function cellsSemanticallyEqual(
  a: DatasheetStorageCell,
  b: DatasheetStorageCell,
  col: DatasheetColumnMeta
): boolean {
  if (a.storage === 'null' && b.storage === 'null') return true;
  if (a.storage !== b.storage) return false;
  if (a.storage === 'text') {
    const left = a.text ?? '';
    const right = b.text ?? '';
    if (left === right) return true;
    if (isDateLikeColumn(col)) {
      return stripMidnightTimestamp(left) === stripMidnightTimestamp(right);
    }
    return false;
  }
  if (a.storage === 'integer') {
    if (col.isBoolean) {
      return (a.integer !== '0') === (b.integer !== '0');
    }
    return (a.integer ?? '') === (b.integer ?? '');
  }
  if (a.storage === 'real') {
    if (a.real === null || a.real === undefined || b.real === null || b.real === undefined) {
      return a.real === b.real;
    }
    if (col.kind === 'single') {
      return Math.fround(a.real) === Math.fround(b.real);
    }
    return a.real === b.real;
  }
  if (a.storage === 'blob') return (a.blobHex ?? '') === (b.blobHex ?? '');
  return false;
}

export interface GridSelectionRange {
  startRow: number;
  endRow: number;
  startCol: number;
  endCol: number;
}

export function normalizeGridRange(range: GridSelectionRange): GridSelectionRange {
  return {
    startRow: Math.min(range.startRow, range.endRow),
    endRow: Math.max(range.startRow, range.endRow),
    startCol: Math.min(range.startCol, range.endCol),
    endCol: Math.max(range.startCol, range.endCol),
  };
}

function escapeTSVCell(val: string): string {
  if (val.includes('\t') || val.includes('\n') || val.includes('\r') || val.includes('"')) {
    return `"${val.replaceAll('"', '""')}"`;
  }
  return val;
}

export function formatTSVRange(
  rows: readonly DatasheetRow[],
  columns: readonly DatasheetColumnMeta[],
  range: GridSelectionRange,
  draftLookup?: (rowId: string, colName: string) => string | undefined
): string {
  const norm = normalizeGridRange(range);
  const lines: string[] = [];
  for (let r = norm.startRow; r <= norm.endRow && r < rows.length; r++) {
    const row = rows[r];
    const rowValues: string[] = [];
    for (let c = norm.startCol; c <= norm.endCol && c < columns.length; c++) {
      const col = columns[c];
      const override = draftLookup?.(row.rowId, col.name);
      const val = override !== undefined ? override : formatCellForEditor(row.cells[c], col);
      rowValues.push(escapeTSVCell(val));
    }
    lines.push(rowValues.join('\t'));
  }
  return lines.join('\n');
}

export function parseTSVClipboard(raw: string): string[][] {
  if (!raw) return [];
  const normalized = raw.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  const matrix: string[][] = [];
  let currentRow: string[] = [];
  let field = '';
  let inQuotes = false;

  for (let i = 0; i < normalized.length; i++) {
    const ch = normalized[i];
    if (inQuotes) {
      if (ch === '"') {
        if (normalized[i + 1] === '"') {
          field += '"';
          i++;
        } else {
          inQuotes = false;
        }
      } else {
        field += ch;
      }
    } else if (ch === '"' && field.length === 0) {
      inQuotes = true;
    } else if (ch === '\t') {
      currentRow.push(field);
      field = '';
    } else if (ch === '\n') {
      currentRow.push(field);
      field = '';
      // Ignore single trailing newline emitted by Excel/Calc on clipboard copy
      if (i < normalized.length - 1 || currentRow.length > 1 || currentRow[0] !== '') {
        matrix.push(currentRow);
      }
      currentRow = [];
    } else {
      field += ch;
    }
  }
  if (field.length > 0 || currentRow.length > 0) {
    currentRow.push(field);
    matrix.push(currentRow);
  }
  return matrix;
}

export function toggleMultiColumnSort(
  existing: readonly DatasheetSortSpec[],
  column: string,
  appendMulti: boolean
): DatasheetSortSpec[] {
  const idx = existing.findIndex((s) => s.column.toLowerCase() === column.toLowerCase());
  if (!appendMulti) {
    if (idx === 0 && existing.length === 1) {
      if (existing[0].direction === 'asc') {
        return [{ column, direction: 'desc' }];
      }
      return [];
    }
    return [{ column, direction: 'asc' }];
  }
  const copy = existing.map((s) => ({ ...s }));
  if (idx < 0) {
    copy.push({ column, direction: 'asc' });
  } else if (copy[idx].direction === 'asc') {
    copy[idx] = { column, direction: 'desc' };
  } else {
    copy.splice(idx, 1);
  }
  return copy;
}

interface GridNavigationCoords {
  row: number;
  col: number;
}

type GridNavigationKey = 'Enter' | 'Tab' | 'ArrowUp' | 'ArrowDown' | 'ArrowLeft' | 'ArrowRight';

export function shouldNavigateOnArrowKey(
  key: 'ArrowUp' | 'ArrowDown' | 'ArrowLeft' | 'ArrowRight',
  selectionStart: number | null,
  selectionEnd: number | null,
  valueLength: number
): boolean {
  if (key === 'ArrowUp' || key === 'ArrowDown') {
    return true;
  }
  if (selectionStart === null || selectionEnd === null) {
    return true;
  }
  if (key === 'ArrowLeft') {
    return selectionStart === 0 && selectionEnd === 0;
  }
  return selectionStart === valueLength && selectionEnd === valueLength;
}

export function isCellInRange(row: number, col: number, range: GridSelectionRange | null): boolean {
  if (!range) return false;
  const norm = normalizeGridRange(range);
  return row >= norm.startRow && row <= norm.endRow && col >= norm.startCol && col <= norm.endCol;
}

export function computeNextGridCell(
  current: GridNavigationCoords,
  key: GridNavigationKey,
  shiftKey: boolean,
  rowCount: number,
  colCount: number
): GridNavigationCoords | null {
  if (rowCount <= 0 || colCount <= 0) return null;
  if (key === 'ArrowUp') {
    return current.row > 0 ? { row: current.row - 1, col: current.col } : null;
  }
  if (key === 'ArrowDown') {
    return current.row + 1 < rowCount ? { row: current.row + 1, col: current.col } : null;
  }
  if (key === 'ArrowLeft') {
    return current.col > 0 ? { row: current.row, col: current.col - 1 } : null;
  }
  if (key === 'ArrowRight') {
    return current.col + 1 < colCount ? { row: current.row, col: current.col + 1 } : null;
  }
  if (key === 'Enter') {
    // Vertical same-column progression (VPro muscle memory!)
    const nextRow = shiftKey ? current.row - 1 : current.row + 1;
    if (nextRow < 0 || nextRow >= rowCount) return null;
    return { row: nextRow, col: current.col };
  }
  // Horizontal Tab progression wrapping across rows
  if (!shiftKey) {
    if (current.col + 1 < colCount) return { row: current.row, col: current.col + 1 };
    if (current.row + 1 < rowCount) return { row: current.row + 1, col: 0 };
    return null;
  }
  if (current.col - 1 >= 0) return { row: current.row, col: current.col - 1 };
  if (current.row - 1 >= 0) return { row: current.row - 1, col: colCount - 1 };
  return null;
}
