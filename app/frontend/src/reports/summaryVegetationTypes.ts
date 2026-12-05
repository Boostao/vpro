import type {
  SummaryVegetationAppliedPreferences,
  SummaryVegetationGoldstreamMetadata,
  SummaryVegetationQualityFilterResult,
} from '../../bindings/github.com/boostao/vpro/app/internal/vegreport/models';
import { lifeformShape, lifeformCell, lifeformRowID, type LifeformTextCell } from './lifeformSummary';

export type SummaryVegetationOwner = {
  contextId: string;
  project: string;
  projectPath: string;
  su: string;
  suPath: string;
};
export type SummaryVegetationReferenceMode = { showCommon: boolean; useGuideNames: boolean };
export type SummaryVegetationReferenceMetadata = {
  masterRows: number;
  personalRows: number;
  descriptionRows: number;
  removedMasterRows: number;
  derivedRows: number;
  unionRows: number;
  showCommon: boolean;
  useGuideNames: boolean;
};
export type SummaryVegetationWitness = {
  stageRowId: string;
  conversionLayerId: string;
  membershipId: string;
  unit: string;
  layerMapId: string;
  referenceOrigins: { table: string; rowId: string }[];
  rawVegRowIds: string[];
  cover: { storage: 'real'; real: number; text: null; integer: null; blobHex: null };
};
export type SummaryVegetationUnit = {
  code: string;
  hierarchyHeader?: string | null;
  numPlots: number;
  membershipIds: string[];
  rawVegRowIds: string[];
};
export type SummaryVegetationField = { name: string; daoType: number; size: number };
export type SummaryVegetationOrder =
  LifeformTextCell | { storage: 'real'; text: null; integer: null; real: number; blobHex: null };
export type SummaryVegetationGroup =
  | LifeformTextCell
  | {
      storage: 'integer';
      text: null;
      integer: string;
      real: null;
      blobHex: null;
    };
export type SummaryVegetationRow = {
  layer: SummaryVegetationGroup;
  species: LifeformTextCell;
  order: SummaryVegetationOrder;
  commonName?: LifeformTextCell;
  rawSpecies?: LifeformTextCell;
  covers: LifeformTextCell[];
  witnesses: SummaryVegetationWitness[];
};
export type SummaryVegetationPreview = SummaryVegetationOwner & {
  average: number;
  display: number;
  showClass?: number;
  groupAndOrder?: number;
  groupField?: SummaryVegetationField;
  orderField?: SummaryVegetationField;
  source:
    | 'literal-normal-su-layer'
    | 'literal-normal-su-grouped'
    | 'literal-normal-su-effective-references'
    | 'literal-normal-su-constancy'
    | 'literal-normal-su-unanimous-common';
  ordering:
    | 'literal-null-first-layer-species'
    | 'literal-null-first-group-species'
    | 'literal-null-first-layer-species-common'
    | 'literal-null-first-numeric-lifeform-species-raw-code'
    | 'literal-null-first-group-species-unanimous-common';
  references?: SummaryVegetationReferenceMetadata;
  quality?: SummaryVegetationQualityFilterResult | null;
  unitScope?: string;
  unitField?: string;
  hierarchyHeaderEnabled?: boolean;
  combineVariants?: boolean;
  lumpTable?: string;
  valueLimit?: number;
  goldstream?: SummaryVegetationGoldstreamMetadata | null;
  appliedPreferences?: SummaryVegetationAppliedPreferences | null;
  memberships: { rowId: string; plotNumber: LifeformTextCell; siteUnit: LifeformTextCell }[];
  units: SummaryVegetationUnit[];
  columns: string[];
  rows: SummaryVegetationRow[];
};

export interface SummaryVegetationPort {
  preview(average: number, display: number): PromiseLike<unknown>;
  previewClass?(average: number, display: number, showClass: number): PromiseLike<unknown>;
  previewGrouped?(average: number, groupAndOrder: number): PromiseLike<unknown>;
  previewGroupedDisplay?(
    average: number,
    groupAndOrder: number,
    display: number,
    showClass: number
  ): PromiseLike<unknown>;
  previewConfigured?(requestJSON: string): PromiseLike<unknown>;
  previewWithPreferences?(): PromiseLike<unknown>;
  cancel(): void;
  validationYield?(): PromiseLike<void>;
}

export function rejectSummaryVegetation(): never {
  throw new Error('Summary Vegetation is incomplete, inconsistent or belongs to another context; no repairs applied.');
}

export function summaryVegetationIds(value: unknown, nonempty = false): value is string[] {
  return (
    Array.isArray(value) &&
    (!nonempty || value.length > 0) &&
    value.every(lifeformRowID) &&
    new Set(value).size === value.length
  );
}

export function summaryLiteralCompare(a: string, b: string): number {
  const left = [...a],
    right = [...b];
  for (let i = 0; i < Math.min(left.length, right.length); i++) {
    const difference = left[i].codePointAt(0)! - right[i].codePointAt(0)!;
    if (difference !== 0) return difference;
  }
  return left.length - right.length;
}

export function summaryCompareCell(a: { text: string | null }, b: { text: string | null }): number {
  if (a.text === null || b.text === null) return a.text === null ? (b.text === null ? 0 : -1) : 1;
  return summaryLiteralCompare(a.text, b.text);
}

export function summaryGroupCell(value: unknown, constancy: boolean, limit: number): value is SummaryVegetationGroup {
  if (!constancy) return lifeformCell(value, limit);
  if (!lifeformShape(value, ['storage', 'text', 'integer', 'real', 'blobHex'])) return false;
  if (value.storage === 'null') return lifeformCell(value);
  return (
    value.storage === 'integer' &&
    value.text === null &&
    value.real === null &&
    value.blobHex === null &&
    typeof value.integer === 'string' &&
    /^(?:0|-?[1-9]\d*)$/.test(value.integer) &&
    Number(value.integer) >= -2147483648 &&
    Number(value.integer) <= 2147483647
  );
}

export function summaryCompareGroup(a: SummaryVegetationGroup, b: SummaryVegetationGroup, constancy: boolean): number {
  if (!constancy) return summaryCompareCell(a, b);
  if (a.integer === null || b.integer === null) return a.integer === null ? (b.integer === null ? 0 : -1) : 1;
  return Number(a.integer) - Number(b.integer);
}

export function summaryOrderCell(value: unknown, grouped: boolean): value is SummaryVegetationOrder {
  if (!grouped) return lifeformCell(value);
  return (
    lifeformShape(value, ['storage', 'text', 'integer', 'real', 'blobHex']) &&
    value.storage === 'real' &&
    value.text === null &&
    value.integer === null &&
    value.blobHex === null &&
    typeof value.real === 'number' &&
    Number.isFinite(value.real)
  );
}

export function summaryVegetationReferenceGroupingAvailable(groupAndOrder: number, common: boolean): boolean {
  return groupAndOrder === 11 || groupAndOrder === 12 || (!common && (groupAndOrder === 13 || groupAndOrder === 14));
}

export function summaryVegetationUnanimousCommonAvailable(
  groupAndOrder: number,
  display: number,
  common: boolean
): boolean {
  return (groupAndOrder === 13 || groupAndOrder === 14) && display === 6 && common;
}

export function summaryVegetationOptionError(
  average: unknown,
  display: unknown,
  showClass: unknown = 0,
  groupAndOrder: unknown = 11
): string {
  if (groupAndOrder !== 11 && groupAndOrder !== 12 && groupAndOrder !== 13 && groupAndOrder !== 14)
    return 'Choose a supported Group by option; no settings were saved.';
  if (groupAndOrder !== 11 && groupAndOrder !== 14 && display === 2)
    return 'Strata and Lifeform Presence Class and Significance Class have an original criteria type mismatch; choose another Display Values option. No settings were saved.';
  if ((average !== 1 && average !== 2) || typeof display !== 'number' || ![1, 2, 3, 4, 5, 6].includes(display))
    return 'Choose a supported Calculate and Display Values option; no settings were saved.';
  if (display === 4 || display === 5) {
    if (showClass !== 1 && showClass !== 10 && showClass !== 20)
      return 'Choose a supported Calculate and Display Values option and Show Class or Value; no settings were saved.';
  } else if (showClass !== 0 && showClass !== 1 && showClass !== 10 && showClass !== 20) {
    return 'Choose a supported Show Class or Value option; no settings were saved.';
  }
  return '';
}

export function summaryVegetationClassText(text: string, display: number, showClass: number): boolean {
  if (showClass !== 20) return display === 4 ? /^[1-5]$/.test(text) : /^[0-6]$/.test(text);
  if (!/^-?(?:0|[1-9]\d*)(?:\.\d*[1-9])?(?:E[+-]\d{2})?$/.test(text)) return false;
  const unsigned = text.replace(/^-/, ''),
    [mantissa, exponentText] = unsigned.split('E');
  const digits = mantissa.replace('.', '').replace(/^0+|0+$/g, '').length;
  if (digits > 7) return false;
  if (exponentText !== undefined) {
    const exponent = Number(exponentText);
    if (!/^[1-9](?:\.\d*[1-9])?$/.test(mantissa) || (exponent <= 6 && digits - 1 - exponent <= 7)) return false;
  } else if (mantissa.split('.')[0].length > 7 || (mantissa.split('.')[1]?.length ?? 0) > 7) return false;
  const value = Number(text);
  return Number.isFinite(value) && Math.abs(value) <= 3.4028235e38 && (value === 0 || Math.abs(value) >= 1.401298e-45);
}
