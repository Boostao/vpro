import {
  EnvironmentReportService,
  type HTMLReportResult,
  type SUsWithPlotsExportRequest,
  type SUsWithPlotsReport,
  type SUsWithPlotsRequest,
} from '../../bindings/github.com/boostao/vpro/app';
import type { SUsWithPlotsRow } from '../../bindings/github.com/boostao/vpro/app/internal/envreport/models';
import { IS_WEB_READONLY } from '../web/runtimeMode';
import type { QuickExportSummary } from './compactReport';
import {
  loadInitialQuickDraft,
  persistQuickDraft,
  runQuickHTMLDisplay,
  runQuickSpreadsheetExport,
} from './compactReportRunners';

export type SUsWithPlotsScopeMode = 'auto' | 'su' | 'zone-subzone' | 'all-plots';

export interface SUsWithPlotsDraft extends Record<string, unknown> {
  title: string;
  scopeMode: SUsWithPlotsScopeMode;
  excludeModifiers: boolean;
  exclusionPatternsText: string;
  includeUnassigned: boolean;
  onlyProjectPlots: boolean;
}

export interface NormalizedSUsWithPlotsRow {
  siteUnit: string;
  unitName: string;
  nameSource: string;
  plotCount: number;
  plotNumbers: string[];
  plotList: string;
}

export interface NormalizedSUsWithPlotsReport {
  contextId: string;
  title: string;
  project: string;
  su: string;
  scopeLabel: string;
  fallbackNotice: string;
  totalUnits: number;
  totalAssignedPlots: number;
  totalProjectPlots: number;
  unassignedCount: number;
  unassignedPlots: string[];
  excludedUnitCount: number;
  excludedPlotCount: number;
  appliedExclusions: string[];
  rows: NormalizedSUsWithPlotsRow[];
}

const SUS_WITH_PLOTS_PREF_KEY = 'sus_with_plots';
const DEFAULT_SUS_WITH_PLOTS_TITLE = 'Table of Site Units with Plots';

export const DEFAULT_SUS_WITH_PLOTS_DRAFT: SUsWithPlotsDraft = {
  title: DEFAULT_SUS_WITH_PLOTS_TITLE,
  scopeMode: 'auto',
  excludeModifiers: false,
  exclusionPatternsText: '',
  includeUnassigned: false,
  onlyProjectPlots: true,
};

export function loadInitialSUsWithPlotsDraft(): SUsWithPlotsDraft {
  const loaded = loadInitialQuickDraft(SUS_WITH_PLOTS_PREF_KEY, DEFAULT_SUS_WITH_PLOTS_DRAFT);
  const mode = loaded.scopeMode;
  const validScope: SUsWithPlotsScopeMode =
    mode === 'auto' || mode === 'su' || mode === 'zone-subzone' || mode === 'all-plots' ? mode : 'auto';
  return {
    title: typeof loaded.title === 'string' ? loaded.title : DEFAULT_SUS_WITH_PLOTS_TITLE,
    scopeMode: validScope,
    excludeModifiers: Boolean(loaded.excludeModifiers),
    exclusionPatternsText: typeof loaded.exclusionPatternsText === 'string' ? loaded.exclusionPatternsText : '',
    includeUnassigned: Boolean(loaded.includeUnassigned),
    onlyProjectPlots: typeof loaded.onlyProjectPlots === 'boolean' ? loaded.onlyProjectPlots : true,
  };
}

export function saveSUsWithPlotsDraft(draft: SUsWithPlotsDraft): void {
  persistQuickDraft(SUS_WITH_PLOTS_PREF_KEY, draft);
}

export function parseExclusionPatterns(raw: string): string[] {
  if (!raw) return [];
  const seen = new Set<string>();
  const patterns: string[] = [];
  for (const part of raw.split(/[,\n;]+/)) {
    const trimmed = part.trim();
    if (!trimmed) continue;
    const key = trimmed.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    patterns.push(trimmed);
  }
  return patterns;
}

export function buildSUsWithPlotsRequest(draft: SUsWithPlotsDraft): SUsWithPlotsRequest {
  const exclusionPatterns = parseExclusionPatterns(draft.exclusionPatternsText);
  return {
    title: draft.title.trim() || DEFAULT_SUS_WITH_PLOTS_TITLE,
    scopeMode: draft.scopeMode || 'auto',
    excludeModifiers: Boolean(draft.excludeModifiers),
    ...(exclusionPatterns.length > 0 ? { exclusionPatterns } : {}),
    includeUnassigned: Boolean(draft.includeUnassigned),
    onlyProjectPlots: Boolean(draft.onlyProjectPlots),
  };
}

function buildSUsWithPlotsExportRequest(draft: SUsWithPlotsDraft): SUsWithPlotsExportRequest {
  const webReadOnly = typeof IS_WEB_READONLY !== 'undefined' && IS_WEB_READONLY;
  return {
    ...buildSUsWithPlotsRequest(draft),
    openInSpreadsheet: !webReadOnly,
    destinationPath: webReadOnly ? '' : undefined,
  };
}

function normalizePlotList(raw: readonly string[] | null | undefined): string[] {
  if (!Array.isArray(raw)) return [];
  const plots: string[] = [];
  for (const item of raw) {
    if (typeof item === 'string' && item.length > 0) {
      plots.push(item);
    }
  }
  return plots;
}

function normalizeRow(raw: SUsWithPlotsRow): NormalizedSUsWithPlotsRow {
  const plotNumbers = normalizePlotList(raw.plotNumbers);
  const plotList = typeof raw.plotList === 'string' ? raw.plotList : plotNumbers.join(', ');
  return {
    siteUnit: typeof raw.siteUnit === 'string' ? raw.siteUnit : '',
    unitName: typeof raw.unitName === 'string' ? raw.unitName : '',
    nameSource: typeof raw.nameSource === 'string' ? raw.nameSource : '',
    plotCount: Number.isFinite(raw.plotCount) ? Number(raw.plotCount) : plotNumbers.length,
    plotNumbers,
    plotList,
  };
}

export function normalizeSUsWithPlotsReport(
  raw: SUsWithPlotsReport | null | undefined
): NormalizedSUsWithPlotsReport | null {
  if (!raw || typeof raw !== 'object') return null;
  const rows = Array.isArray(raw.rows) ? raw.rows.map(normalizeRow) : [];
  const unassignedPlots = normalizePlotList(raw.unassignedPlots);
  const appliedExclusions = Array.isArray(raw.appliedExclusions)
    ? raw.appliedExclusions.filter((item): item is string => typeof item === 'string' && item.length > 0)
    : [];
  return {
    contextId: typeof raw.contextId === 'string' ? raw.contextId : '',
    title: typeof raw.title === 'string' && raw.title ? raw.title : DEFAULT_SUS_WITH_PLOTS_TITLE,
    project: typeof raw.project === 'string' ? raw.project : '',
    su: typeof raw.su === 'string' ? raw.su : '',
    scopeLabel: typeof raw.scopeLabel === 'string' ? raw.scopeLabel : '',
    fallbackNotice: typeof raw.fallbackNotice === 'string' ? raw.fallbackNotice : '',
    totalUnits: Number.isFinite(raw.totalUnits) ? Number(raw.totalUnits) : rows.length,
    totalAssignedPlots: Number.isFinite(raw.totalAssignedPlots) ? Number(raw.totalAssignedPlots) : 0,
    totalProjectPlots: Number.isFinite(raw.totalProjectPlots) ? Number(raw.totalProjectPlots) : 0,
    unassignedCount: Number.isFinite(raw.unassignedCount) ? Number(raw.unassignedCount) : unassignedPlots.length,
    unassignedPlots,
    excludedUnitCount: Number.isFinite(raw.excludedUnitCount) ? Number(raw.excludedUnitCount) : 0,
    excludedPlotCount: Number.isFinite(raw.excludedPlotCount) ? Number(raw.excludedPlotCount) : 0,
    appliedExclusions,
    rows,
  };
}

export function filterSUsWithPlotsRows(
  rows: readonly NormalizedSUsWithPlotsRow[],
  query: string
): NormalizedSUsWithPlotsRow[] {
  const needle = query.trim().toLowerCase();
  if (!needle) return [...rows];
  return rows.filter(
    (row) =>
      row.siteUnit.toLowerCase().includes(needle) ||
      row.unitName.toLowerCase().includes(needle) ||
      row.plotList.toLowerCase().includes(needle) ||
      row.plotNumbers.some((plot) => plot.toLowerCase().includes(needle))
  );
}

export function formatUnitNameSource(source: string): string {
  if (source === 'master') return 'BEC master';
  if (source === 'user') return 'User list';
  return '';
}

export async function exportSUsWithPlotsSpreadsheet(
  contextId: string,
  draft: SUsWithPlotsDraft,
  project: string
): Promise<{ summary: QuickExportSummary | null; error: string }> {
  const req = buildSUsWithPlotsExportRequest(draft);
  return runQuickSpreadsheetExport({
    source: 'Table of Site Units with Plots',
    project,
    kind: 'env',
    invoke: () => EnvironmentReportService.ExportSUsWithPlotsWorkbook(contextId, req),
  });
}

export async function renderSUsWithPlotsHTMLReport(
  contextId: string,
  draft: SUsWithPlotsDraft,
  project: string
): Promise<{ report: HTMLReportResult | null; error: string }> {
  const req = buildSUsWithPlotsRequest(draft);
  return runQuickHTMLDisplay({
    source: 'Table of Site Units with Plots',
    project,
    invoke: () => EnvironmentReportService.RenderSUsWithPlotsHTML(contextId, req),
  });
}
