import type { GridSelectionRange } from '../datasheet/universalDatasheetGrid';
import { normalizeGridRange } from '../datasheet/universalDatasheetGrid';
import type { SUPlotTree } from './classificationExplorer';

export interface FlatSURow {
  id: string;
  plotNumber: string;
  siteUnit: string;
  presentInSu: boolean;
  inProjectEnv: boolean;
}

export interface FlatSUValidationResult {
  valid: boolean;
  rowErrors: Record<number, string>;
  summaryError: string;
}

export interface FlatSUSavePlan {
  removePlots: string[];
  clearPlots: string[];
  assignments: Array<{ siteUnit: string; plotNumbers: string[] }>;
  totalChangedPlots: number;
  ignoredNewBlankUnitRows: number;
}

export interface ParsedSUImportResult {
  rows: Array<{ plotNumber: string; siteUnit: string }>;
  headerDetected: boolean;
  skippedBlankRows: number;
  duplicatePlotNumbers: string[];
  sheetNames?: string[];
  selectedSheetIndex?: number;
}

let nextFlatSuRowSeq = 1;

export function createFlatSURow(plotNumber = '', siteUnit = '', presentInSu = false, inProjectEnv = false): FlatSURow {
  return {
    id: `flatsu::${nextFlatSuRowSeq++}`,
    plotNumber,
    siteUnit,
    presentInSu,
    inProjectEnv,
  };
}

export function buildFlatSURowsFromTree(tree: SUPlotTree | null, includeUnassignedProjectPlots = false): FlatSURow[] {
  if (!tree) return [];
  const rows: FlatSURow[] = [];
  const seen = new Set<string>();

  for (const unit of tree.units ?? []) {
    for (const p of unit.plots ?? []) {
      seen.add(p.plotNumber);
      rows.push({
        id: `su::${p.plotNumber}`,
        plotNumber: p.plotNumber,
        siteUnit: unit.siteUnit,
        presentInSu: true,
        inProjectEnv: p.inProjectEnv,
      });
    }
  }

  for (const p of tree.unassignedPlots ?? []) {
    if (seen.has(p.plotNumber)) continue;
    if (!p.presentInSu && !includeUnassignedProjectPlots) continue;
    seen.add(p.plotNumber);
    rows.push({
      id: `su::${p.plotNumber}`,
      plotNumber: p.plotNumber,
      siteUnit: '',
      presentInSu: p.presentInSu,
      inProjectEnv: p.inProjectEnv,
    });
  }

  for (const p of tree.orphanPlots ?? []) {
    if (seen.has(p.plotNumber)) continue;
    seen.add(p.plotNumber);
    rows.push({
      id: `su::${p.plotNumber}`,
      plotNumber: p.plotNumber,
      siteUnit: p.siteUnit ?? '',
      presentInSu: true,
      inProjectEnv: false,
    });
  }

  rows.sort((a, b) => {
    const cmp = a.plotNumber.toLowerCase().localeCompare(b.plotNumber.toLowerCase());
    return cmp !== 0 ? cmp : a.plotNumber.localeCompare(b.plotNumber);
  });
  return rows;
}

export function validateFlatSURows(rows: readonly FlatSURow[]): FlatSUValidationResult {
  const rowErrors: Record<number, string> = {};
  const seenPlots = new Map<string, number>();

  for (let i = 0; i < rows.length; i++) {
    const plot = rows[i].plotNumber;
    const trimmedPlot = plot.trim();
    const unit = rows[i].siteUnit;
    const trimmedUnit = unit.trim();

    if (!trimmedPlot && !trimmedUnit) continue;

    if (!trimmedPlot) {
      rowErrors[i] = `Row ${i + 1}: PlotNumber is required when a SiteUnit is entered.`;
      continue;
    }
    if (plot.includes('\u0000') || unit.includes('\u0000')) {
      rowErrors[i] = `Row ${i + 1}: contains an invalid NUL character.`;
      continue;
    }
    if (trimmedPlot.length > 7) {
      rowErrors[i] = `Row ${i + 1}: PlotNumber "${trimmedPlot}" exceeds the 7-character limit.`;
      continue;
    }
    if (trimmedUnit.length > 255) {
      rowErrors[i] = `Row ${i + 1}: SiteUnit exceeds the 255-character limit.`;
      continue;
    }
    const prevIdx = seenPlots.get(trimmedPlot);
    if (prevIdx !== undefined) {
      rowErrors[i] = `Row ${i + 1}: duplicate PlotNumber "${trimmedPlot}" (already on row ${prevIdx + 1}).`;
      continue;
    }
    seenPlots.set(trimmedPlot, i);
  }

  const firstError = Object.values(rowErrors)[0] ?? '';
  return {
    valid: firstError === '',
    rowErrors,
    summaryError: firstError,
  };
}

export function planFlatSUSaveOperations(
  originalSuRows: readonly FlatSURow[],
  draftRows: readonly FlatSURow[]
): FlatSUSavePlan {
  const origMap = new Map<string, string>();
  for (const r of originalSuRows) {
    if (!r.presentInSu) continue;
    const p = r.plotNumber.trim();
    if (p) origMap.set(p, r.siteUnit.trim());
  }

  const draftMap = new Map<string, string>();
  let ignoredNewBlankUnitRows = 0;
  for (const r of draftRows) {
    const p = r.plotNumber.trim();
    const u = r.siteUnit.trim();
    if (!p && !u) continue;
    if (!p) continue;
    draftMap.set(p, u);
  }

  const removePlots: string[] = [];
  const clearPlots: string[] = [];
  const byUnit = new Map<string, string[]>();

  for (const [plot, origUnit] of origMap.entries()) {
    if (!draftMap.has(plot)) {
      removePlots.push(plot);
      continue;
    }
    const nextUnit = draftMap.get(plot) ?? '';
    if (nextUnit === origUnit) continue;
    if (nextUnit === '') {
      clearPlots.push(plot);
    } else {
      const list = byUnit.get(nextUnit) ?? [];
      list.push(plot);
      byUnit.set(nextUnit, list);
    }
  }

  for (const [plot, nextUnit] of draftMap.entries()) {
    if (origMap.has(plot)) continue;
    if (nextUnit === '') {
      ignoredNewBlankUnitRows++;
      continue;
    }
    const list = byUnit.get(nextUnit) ?? [];
    list.push(plot);
    byUnit.set(nextUnit, list);
  }

  const assignments = Array.from(byUnit.entries())
    .sort((a, b) => a[0].localeCompare(b[0]))
    .map(([siteUnit, plotNumbers]) => ({ siteUnit, plotNumbers }));

  const assignedCount = assignments.reduce((acc, item) => acc + item.plotNumbers.length, 0);
  return {
    removePlots,
    clearPlots,
    assignments,
    totalChangedPlots: removePlots.length + clearPlots.length + assignedCount,
    ignoredNewBlankUnitRows,
  };
}

function escapeTSVCell(val: string): string {
  if (val.includes('\t') || val.includes('\n') || val.includes('\r') || val.includes('"')) {
    return `"${val.replaceAll('"', '""')}"`;
  }
  return val;
}

export function formatFlatSUTSV(rows: readonly FlatSURow[], range: GridSelectionRange): string {
  const norm = normalizeGridRange(range);
  const lines: string[] = [];
  for (let r = norm.startRow; r <= norm.endRow && r < rows.length; r++) {
    const row = rows[r];
    const cols: string[] = [];
    for (let c = norm.startCol; c <= norm.endCol && c <= 1; c++) {
      cols.push(escapeTSVCell(c === 0 ? row.plotNumber : row.siteUnit));
    }
    lines.push(cols.join('\t'));
  }
  return lines.join('\n');
}

function isLikelyPlotHeader(label: string): boolean {
  const norm = label
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]/g, '');
  return ['plotnumber', 'plot', 'plotno', 'plotid', 'plotnum'].includes(norm);
}

function isLikelySiteUnitHeader(label: string): boolean {
  const norm = label
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]/g, '');
  return ['siteunit', 'su', 'unit', 'siteseries', 'siteunitcode', 'becunit', 'becsiteunit'].includes(norm);
}

export function applyFlatSUPaste(
  rows: readonly FlatSURow[],
  anchorRow: number,
  anchorCol: number,
  rawMatrix: readonly string[][],
  envPlotSet?: ReadonlySet<string>
): {
  nextRows: FlatSURow[];
  appliedCells: number;
  appendedRows: number;
  endRow: number;
  endCol: number;
} {
  let matrix = rawMatrix.map((r) => [...r]);
  if (matrix.length === 0) {
    return {
      nextRows: rows.map((r) => ({ ...r })),
      appliedCells: 0,
      appendedRows: 0,
      endRow: anchorRow,
      endCol: anchorCol,
    };
  }

  // If pasting 2+ rows starting at col 0 with a PlotNumber / SiteUnit header row, skip the header cleanly.
  if (
    anchorCol === 0 &&
    matrix.length > 1 &&
    matrix[0].length >= 2 &&
    isLikelyPlotHeader(matrix[0][0] ?? '') &&
    isLikelySiteUnitHeader(matrix[0][1] ?? '')
  ) {
    matrix = matrix.slice(1);
  }

  const nextRows = rows.map((r) => ({ ...r }));
  let appliedCells = 0;
  let appendedRows = 0;
  let maxCol = anchorCol;

  for (let rOff = 0; rOff < matrix.length; rOff++) {
    const targetRow = anchorRow + rOff;
    while (nextRows.length <= targetRow) {
      nextRows.push(createFlatSURow('', '', false, false));
      appendedRows++;
    }
    const row = nextRows[targetRow];
    const srcCols = matrix[rOff];
    for (let cOff = 0; cOff < srcCols.length && anchorCol + cOff <= 1; cOff++) {
      const targetCol = anchorCol + cOff;
      const val = (srcCols[cOff] ?? '').trim();
      if (targetCol === 0) {
        row.plotNumber = val;
        if (envPlotSet) row.inProjectEnv = envPlotSet.has(val);
      } else {
        row.siteUnit = val;
      }
      appliedCells++;
      if (targetCol > maxCol) maxCol = targetCol;
    }
  }

  return {
    nextRows,
    appliedCells,
    appendedRows,
    endRow: Math.min(nextRows.length - 1, anchorRow + matrix.length - 1),
    endCol: Math.min(1, maxCol),
  };
}

export function applyFlatSUCut(
  rows: readonly FlatSURow[],
  range: GridSelectionRange
): { tsv: string; nextRows: FlatSURow[]; clearedCells: number } {
  const norm = normalizeGridRange(range);
  const tsv = formatFlatSUTSV(rows, norm);
  const nextRows = rows.map((r) => ({ ...r }));
  let clearedCells = 0;

  for (let r = norm.startRow; r <= norm.endRow && r < nextRows.length; r++) {
    for (let c = norm.startCol; c <= norm.endCol && c <= 1; c++) {
      if (c === 0) {
        if (nextRows[r].plotNumber !== '') clearedCells++;
        nextRows[r].plotNumber = '';
      } else {
        if (nextRows[r].siteUnit !== '') clearedCells++;
        nextRows[r].siteUnit = '';
      }
    }
  }

  // Drop rows that became completely blank across both columns when cutting full rows
  const filtered =
    norm.startCol === 0 && norm.endCol >= 1
      ? nextRows.filter(
          (row, idx) => idx < norm.startRow || idx > norm.endRow || row.plotNumber !== '' || row.siteUnit !== ''
        )
      : nextRows;

  return { tsv, nextRows: filtered, clearedCells };
}

function parseDelimitedMatrix(rawText: string, delimiter: string): string[][] {
  const text = rawText
    .replace(/^\uFEFF/, '')
    .replace(/\r\n/g, '\n')
    .replace(/\r/g, '\n');
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let inQuotes = false;

  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (inQuotes) {
      if (ch === '"') {
        if (text[i + 1] === '"') {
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
    } else if (ch === delimiter) {
      row.push(field);
      field = '';
    } else if (ch === '\n') {
      row.push(field);
      field = '';
      if (row.some((c) => c.trim() !== '')) rows.push(row);
      row = [];
    } else {
      field += ch;
    }
  }
  if (field.length > 0 || row.length > 0) {
    row.push(field);
    if (row.some((c) => c.trim() !== '')) rows.push(row);
  }
  return rows;
}

function extractSURowsFromMatrix(matrix: readonly string[][]): ParsedSUImportResult {
  if (matrix.length === 0) {
    return { rows: [], headerDetected: false, skippedBlankRows: 0, duplicatePlotNumbers: [] };
  }

  let plotCol = 0;
  let unitCol = 1;
  let startRow = 0;
  let headerDetected = false;

  const firstRow = matrix[0] ?? [];
  const detectedPlotIdx = firstRow.findIndex((c) => isLikelyPlotHeader(c ?? ''));
  const detectedUnitIdx = firstRow.findIndex((c, idx) => idx !== detectedPlotIdx && isLikelySiteUnitHeader(c ?? ''));

  if (detectedPlotIdx >= 0 && detectedUnitIdx >= 0) {
    plotCol = detectedPlotIdx;
    unitCol = detectedUnitIdx;
    startRow = 1;
    headerDetected = true;
  } else if (detectedPlotIdx >= 0 && firstRow.length >= 2) {
    plotCol = detectedPlotIdx;
    unitCol = detectedPlotIdx === 0 ? 1 : 0;
    startRow = 1;
    headerDetected = true;
  }

  const byPlot = new Map<string, string>();
  const duplicatePlotNumbers: string[] = [];
  let skippedBlankRows = 0;

  for (let i = startRow; i < matrix.length; i++) {
    const r = matrix[i];
    const plotNumber = String(r[plotCol] ?? '').trim();
    const siteUnit = String(r[unitCol] ?? '').trim();
    if (!plotNumber && !siteUnit) {
      skippedBlankRows++;
      continue;
    }
    if (!plotNumber) {
      skippedBlankRows++;
      continue;
    }
    if (byPlot.has(plotNumber)) {
      duplicatePlotNumbers.push(plotNumber);
    }
    byPlot.set(plotNumber, siteUnit);
  }

  const rows = Array.from(byPlot.entries()).map(([plotNumber, siteUnit]) => ({ plotNumber, siteUnit }));
  return { rows, headerDetected, skippedBlankRows, duplicatePlotNumbers };
}

export function parseDelimitedSURows(rawText: string): ParsedSUImportResult {
  const cleaned = rawText.replace(/^\uFEFF/, '');
  const firstLine = cleaned.split(/\r?\n/).find((l) => l.trim().length > 0) ?? '';
  let delimiter = ',';
  if (firstLine.includes('\t')) delimiter = '\t';
  else if (!firstLine.includes(',') && firstLine.includes(';')) delimiter = ';';
  const matrix = parseDelimitedMatrix(cleaned, delimiter);
  return extractSURowsFromMatrix(matrix);
}

// === Pure Zero-Dependency OOXML (.xlsx) Reader ===

function unescapeXml(text: string): string {
  return text
    .replace(/&#x([0-9a-fA-F]+);/g, (_, hex) => String.fromCodePoint(parseInt(hex, 16)))
    .replace(/&#(\d+);/g, (_, dec) => String.fromCodePoint(parseInt(dec, 10)))
    .replaceAll('&lt;', '<')
    .replaceAll('&gt;', '>')
    .replaceAll('&quot;', '"')
    .replaceAll('&apos;', "'")
    .replaceAll('&amp;', '&');
}

function decodeColLetters(cellRef: string): number {
  const match = /^([A-Za-z]+)/.exec(cellRef);
  if (!match) return -1;
  const letters = match[1].toUpperCase();
  let col = 0;
  for (let i = 0; i < letters.length; i++) {
    col = col * 26 + (letters.charCodeAt(i) - 64);
  }
  return col - 1;
}

async function inflateRawBytes(compressed: Uint8Array): Promise<Uint8Array> {
  if (typeof DecompressionStream === 'undefined') {
    throw new Error('This environment does not support compressed .xlsx streams. Save as .csv or .tsv and import.');
  }
  const stream = new DecompressionStream('deflate-raw');
  const writer = stream.writable.getWriter();
  const writePromise = writer.write(new Uint8Array(compressed)).then(() => writer.close());
  const chunks: Uint8Array[] = [];
  const reader = stream.readable.getReader();
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    if (value) chunks.push(value);
  }
  await writePromise;
  const totalLen = chunks.reduce((sum, c) => sum + c.byteLength, 0);
  const out = new Uint8Array(totalLen);
  let offset = 0;
  for (const chunk of chunks) {
    out.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return out;
}

async function readZipEntries(buffer: ArrayBuffer): Promise<Map<string, Uint8Array>> {
  const bytes = new Uint8Array(buffer);
  const view = new DataView(buffer);
  if (bytes.length < 22) throw new Error('Invalid .xlsx file: archive is too short.');

  // Locate End of Central Directory (signature 0x06054b50)
  const minOffset = Math.max(0, bytes.length - 65557);
  let eocdOffset = -1;
  for (let i = bytes.length - 22; i >= minOffset; i--) {
    if (view.getUint32(i, true) === 0x06054b50) {
      eocdOffset = i;
      break;
    }
  }
  if (eocdOffset < 0) {
    throw new Error('Invalid .xlsx file: could not locate ZIP directory.');
  }

  const entryCount = view.getUint16(eocdOffset + 10, true);
  const cdOffset = view.getUint32(eocdOffset + 16, true);
  const decoder = new TextDecoder('utf-8');
  const entries = new Map<string, Uint8Array>();

  let pos = cdOffset;
  for (let idx = 0; idx < entryCount && pos + 46 <= bytes.length; idx++) {
    if (view.getUint32(pos, true) !== 0x02014b50) break;
    const method = view.getUint16(pos + 10, true);
    const compressedSize = view.getUint32(pos + 20, true);
    const nameLen = view.getUint16(pos + 28, true);
    const extraLen = view.getUint16(pos + 30, true);
    const commentLen = view.getUint16(pos + 32, true);
    const localHeaderOffset = view.getUint32(pos + 42, true);
    const name = decoder.decode(bytes.subarray(pos + 46, pos + 46 + nameLen));
    pos += 46 + nameLen + extraLen + commentLen;

    if (name.endsWith('/')) continue;
    if (localHeaderOffset + 30 > bytes.length || view.getUint32(localHeaderOffset, true) !== 0x04034b50) {
      continue;
    }
    const localNameLen = view.getUint16(localHeaderOffset + 26, true);
    const localExtraLen = view.getUint16(localHeaderOffset + 28, true);
    const dataStart = localHeaderOffset + 30 + localNameLen + localExtraLen;
    const slice = bytes.subarray(dataStart, dataStart + compressedSize);

    if (method === 0) {
      entries.set(name, slice);
    } else if (method === 8) {
      entries.set(name, await inflateRawBytes(slice));
    }
  }

  return entries;
}

function parseSharedStringsXml(xml: string): string[] {
  const out: string[] = [];
  const siRe = /<si\b[^>]*>([\s\S]*?)<\/si>/g;
  const tRe = /<t\b[^>]*>([\s\S]*?)<\/t>/g;
  let m: RegExpExecArray | null;
  while ((m = siRe.exec(xml)) !== null) {
    const body = m[1];
    let combined = '';
    tRe.lastIndex = 0;
    let tm: RegExpExecArray | null;
    while ((tm = tRe.exec(body)) !== null) {
      combined += unescapeXml(tm[1]);
    }
    out.push(combined);
  }
  return out;
}

function parseZeroPadFormatsFromStylesXml(xml: string): Map<number, number> {
  // Maps style index (xf index) -> zero-pad digit width for pure zero-pad formats like "00000"
  const numFmtWidth = new Map<number, number>();
  const numFmtRe = /<numFmt\b[^>]*numFmtId="(\d+)"[^>]*formatCode="([^"]+)"[^>]*\/?>/g;
  let m: RegExpExecArray | null;
  while ((m = numFmtRe.exec(xml)) !== null) {
    const id = Number(m[1]);
    const code = unescapeXml(m[2]).split(';')[0].trim();
    if (/^0+$/.test(code) && code.length >= 2 && code.length <= 7) {
      numFmtWidth.set(id, code.length);
    }
  }
  const xfWidth = new Map<number, number>();
  const cellXfsMatch = /<cellXfs\b[^>]*>([\s\S]*?)<\/cellXfs>/.exec(xml);
  if (!cellXfsMatch) return xfWidth;
  const xfRe = /<xf\b([^>]*)\/?>/g;
  let xfIdx = 0;
  while ((m = xfRe.exec(cellXfsMatch[1])) !== null) {
    const fmtIdMatch = /numFmtId="(\d+)"/.exec(m[1]);
    if (fmtIdMatch) {
      const w = numFmtWidth.get(Number(fmtIdMatch[1]));
      if (w) xfWidth.set(xfIdx, w);
    }
    xfIdx++;
  }
  return xfWidth;
}

function resolveWorkbookSheets(workbookXml: string, relsXml: string): Array<{ name: string; targetPath: string }> {
  const relTargets = new Map<string, string>();
  const relRe = /<Relationship\b([^>]*)\/?>/g;
  let m: RegExpExecArray | null;
  while ((m = relRe.exec(relsXml)) !== null) {
    const attrs = m[1];
    const id = /\bId="([^"]+)"/.exec(attrs)?.[1];
    const target = /\bTarget="([^"]+)"/.exec(attrs)?.[1];
    if (id && target) {
      const clean = target.startsWith('/') ? target.slice(1) : target.startsWith('xl/') ? target : `xl/${target}`;
      relTargets.set(id, clean);
    }
  }

  const sheets: Array<{ name: string; targetPath: string }> = [];
  const sheetRe = /<sheet\b([^>]*)\/?>/g;
  while ((m = sheetRe.exec(workbookXml)) !== null) {
    const attrs = m[1];
    const name = unescapeXml(/\bname="([^"]+)"/.exec(attrs)?.[1] ?? `Sheet${sheets.length + 1}`);
    const rid = /\b(?:r:)?id="([^"]+)"/.exec(attrs)?.[1];
    const targetPath = (rid && relTargets.get(rid)) || `xl/worksheets/sheet${sheets.length + 1}.xml`;
    sheets.push({ name, targetPath });
  }
  return sheets;
}

function parseWorksheetXmlToMatrix(
  sheetXml: string,
  sharedStrings: readonly string[],
  xfZeroPadWidth: ReadonlyMap<number, number>
): string[][] {
  const matrix: string[][] = [];
  const rowRe = /<row\b[^>]*>([\s\S]*?)<\/row>/g;
  const cellRe = /<c\b([^>]*)>([\s\S]*?)<\/c>/g;
  let rm: RegExpExecArray | null;

  while ((rm = rowRe.exec(sheetXml)) !== null) {
    const rowBody = rm[1];
    const rowValues: string[] = [];
    let fallbackCol = 0;
    cellRe.lastIndex = 0;
    let cm: RegExpExecArray | null;

    while ((cm = cellRe.exec(rowBody)) !== null) {
      const attrs = cm[1];
      const cellBody = cm[2];
      const ref = /\br="([A-Za-z]+\d+)"/.exec(attrs)?.[1];
      const colIdx = ref ? decodeColLetters(ref) : fallbackCol;
      if (colIdx < 0) continue;
      fallbackCol = colIdx + 1;

      const cellType = /\bt="([^"]+)"/.exec(attrs)?.[1] ?? '';
      const styleIdxRaw = /\bs="(\d+)"/.exec(attrs)?.[1];
      let val = '';

      if (cellType === 's') {
        const idxStr = /<v\b[^>]*>([\s\S]*?)<\/v>/.exec(cellBody)?.[1]?.trim() ?? '';
        const idx = Number(idxStr);
        val = Number.isInteger(idx) && idx >= 0 && idx < sharedStrings.length ? sharedStrings[idx] : '';
      } else if (cellType === 'inlineStr') {
        const tRe = /<t\b[^>]*>([\s\S]*?)<\/t>/g;
        let tm: RegExpExecArray | null;
        while ((tm = tRe.exec(cellBody)) !== null) {
          val += unescapeXml(tm[1]);
        }
      } else if (cellType === 'str') {
        val = unescapeXml(/<v\b[^>]*>([\s\S]*?)<\/v>/.exec(cellBody)?.[1] ?? '');
      } else if (cellType === 'b') {
        const rawB = /<v\b[^>]*>([\s\S]*?)<\/v>/.exec(cellBody)?.[1]?.trim() ?? '';
        val = rawB === '1' ? 'TRUE' : 'FALSE';
      } else {
        const rawV = /<v\b[^>]*>([\s\S]*?)<\/v>/.exec(cellBody)?.[1]?.trim() ?? '';
        if (rawV !== '') {
          // Preserve integer formatting & restore zero-padded Excel number formats (e.g. 00000 -> "00337")
          const padWidth = styleIdxRaw !== undefined ? xfZeroPadWidth.get(Number(styleIdxRaw)) : undefined;
          if (padWidth && /^\d+$/.test(rawV)) {
            val = rawV.padStart(padWidth, '0');
          } else {
            val = rawV;
          }
        }
      }

      while (rowValues.length <= colIdx) rowValues.push('');
      rowValues[colIdx] = val;
    }

    if (rowValues.some((c) => c.trim() !== '')) {
      matrix.push(rowValues);
    }
  }
  return matrix;
}

export async function parseXlsxSURows(buffer: ArrayBuffer, requestedSheetIndex = 0): Promise<ParsedSUImportResult> {
  const entries = await readZipEntries(buffer);
  const decoder = new TextDecoder('utf-8');

  const workbookBytes = entries.get('xl/workbook.xml');
  const relsBytes = entries.get('xl/_rels/workbook.xml.rels');
  const sharedBytes = entries.get('xl/sharedStrings.xml');
  const stylesBytes = entries.get('xl/styles.xml');

  const sharedStrings = sharedBytes ? parseSharedStringsXml(decoder.decode(sharedBytes)) : [];
  const xfZeroPadWidth = stylesBytes
    ? parseZeroPadFormatsFromStylesXml(decoder.decode(stylesBytes))
    : new Map<number, number>();

  let sheets: Array<{ name: string; targetPath: string }> = [];
  if (workbookBytes) {
    sheets = resolveWorkbookSheets(decoder.decode(workbookBytes), relsBytes ? decoder.decode(relsBytes) : '');
  }
  if (sheets.length === 0) {
    const fallbackSheet = Array.from(entries.keys())
      .filter((k) => /^xl\/worksheets\/sheet\d+\.xml$/i.test(k))
      .sort()[0];
    if (fallbackSheet) {
      sheets = [{ name: 'Sheet1', targetPath: fallbackSheet }];
    }
  }
  if (sheets.length === 0) {
    throw new Error('No worksheets were found inside the selected Excel (.xlsx) workbook.');
  }

  const safeIdx = Math.max(0, Math.min(requestedSheetIndex, sheets.length - 1));
  const target = sheets[safeIdx];
  const sheetBytes = entries.get(target.targetPath) ?? entries.get(`xl/worksheets/sheet${safeIdx + 1}.xml`);
  if (!sheetBytes) {
    throw new Error(`Worksheet "${target.name}" could not be read from the Excel file.`);
  }

  const matrix = parseWorksheetXmlToMatrix(decoder.decode(sheetBytes), sharedStrings, xfZeroPadWidth);
  const extracted = extractSURowsFromMatrix(matrix);
  return {
    ...extracted,
    sheetNames: sheets.map((s) => s.name),
    selectedSheetIndex: safeIdx,
  };
}
