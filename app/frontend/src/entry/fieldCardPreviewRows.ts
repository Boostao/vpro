import type {
  BuildFieldCardInput,
  FieldCardHerbRow,
  FieldCardMineralHorizonRow,
  FieldCardMossRow,
  FieldCardOrganicHorizonRow,
  FieldCardTreeShrubRow,
  SIVIParentOriginalLike,
  SoilDraftsLike,
  StagedParentCellDraftLike,
  TypedMetadataCellLike,
} from './fieldCardPreviewTypes';

function typedCellToUnknown(cell: TypedMetadataCellLike | undefined): unknown {
  if (!cell || cell.storage === 'null') return null;
  if (cell.storage === 'real') return cell.real ?? null;
  if (cell.storage === 'integer') return cell.integer ?? null;
  if (cell.storage === 'text') return cell.text ?? '';
  if (cell.storage === 'blob') return cell.blobHex ? `[BLOB ${cell.blobHex}]` : '[BLOB]';
  return null;
}

export function extractParentOriginalMap(original: SIVIParentOriginalLike | null | undefined): Map<string, unknown> {
  const result = new Map<string, unknown>();
  if (!original) return result;
  if (original.Plot !== undefined) result.set('plotnumber', original.Plot);
  const row = original.Rows?.[0];
  if (!row) return result;
  if (original.Bindings?.length) {
    for (const binding of original.Bindings) {
      const side = binding.Table === original.EnvTable ? row.Env : row.Admin;
      const cell = side?.cells?.[binding.Column];
      if (cell !== undefined) {
        result.set(binding.Binding.toLowerCase(), typedCellToUnknown(cell));
      }
    }
  }
  if (original.EnvColumns && row.Env?.cells) {
    original.EnvColumns.forEach((col, idx) => {
      const key = col.name.toLowerCase();
      if (!result.has(key)) result.set(key, typedCellToUnknown(row.Env.cells[idx]));
    });
  }
  if (original.AdminColumns && row.Admin?.cells) {
    original.AdminColumns.forEach((col, idx) => {
      const key = col.name.toLowerCase();
      if (!result.has(key)) result.set(key, typedCellToUnknown(row.Admin.cells[idx]));
    });
  }
  return result;
}

export function resolveStagedParentDraft(draft: StagedParentCellDraftLike | undefined): {
  hasOverride: boolean;
  value: unknown;
} {
  if (!draft) return { hasOverride: false, value: undefined };
  if (draft.nullValue === true) return { hasOverride: true, value: null };
  if (draft.input) {
    if (draft.input.kind === 'clear') return { hasOverride: true, value: null };
    if (draft.input.kind === 'original') return { hasOverride: false, value: undefined };
    if (draft.input.kind === 'boolean') return { hasOverride: true, value: draft.input.value ?? null };
    if (draft.input.kind === 'option') {
      return { hasOverride: true, value: draft.input.option == null ? null : String(draft.input.option) };
    }
    if (draft.input.kind === 'text') return { hasOverride: true, value: draft.input.raw ?? '' };
  }
  if (typeof draft.raw === 'string') return { hasOverride: true, value: draft.raw };
  if (draft.value !== undefined) return { hasOverride: true, value: typedCellToUnknown(draft.value) };
  return { hasOverride: false, value: undefined };
}

export function formatScalar(val: unknown): string {
  if (val === null || val === undefined || val === '') return '—';
  if (typeof val === 'boolean') return val ? 'Yes' : 'No';
  if (typeof val === 'number') {
    if (!Number.isFinite(val)) return String(val);
    return Number.isInteger(val) ? String(val) : String(Math.round(val * 1e6) / 1e6);
  }
  const str = String(val);
  return str.trim() === '' ? (str.length > 0 ? '(blank)' : '—') : str;
}

export function parseOptionalNumber(val: unknown): number | null {
  if (val === null || val === undefined || val === '') return null;
  if (typeof val === 'number') return Number.isFinite(val) ? val : null;
  const trimmed = String(val).trim();
  if (!trimmed) return null;
  const parsed = Number(trimmed);
  return Number.isFinite(parsed) ? parsed : null;
}

export function parseOptionalBoolean(val: unknown): boolean | null {
  if (val === true || val === -1 || val === '-1') return true;
  if (val === false || val === 0 || val === '0') return false;
  if (typeof val === 'string') {
    const lower = val.trim().toLowerCase();
    if (lower === 'true' || lower === 'yes') return true;
    if (lower === 'false' || lower === 'no') return false;
  }
  return null;
}

function lookupRecordField(row: Record<string, unknown>, candidates: readonly string[]): unknown {
  for (const key of candidates) {
    if (key in row && row[key] !== undefined) return row[key];
  }
  const lowerMap = new Map(Object.entries(row).map(([k, v]) => [k.toLowerCase(), v]));
  for (const key of candidates) {
    const found = lowerMap.get(key.toLowerCase());
    if (found !== undefined) return found;
  }
  return undefined;
}

function formatDepthRange(upper: number | null, lower: number | null, upperRaw: string, lowerRaw: string): string {
  const up = upper !== null ? formatScalar(upper) : upperRaw !== '—' ? upperRaw : '';
  const low = lower !== null ? formatScalar(lower) : lowerRaw !== '—' ? lowerRaw : '';
  if (!up && !low) return '—';
  return `${up || '?'}–${low || '?'} cm`;
}

// Organic Horizons (LMH25: upland L/F/H UpperDepth >= LowerDepth sorted UpperDepth DESC; wetland Of/Om/Oh UpperDepth < LowerDepth sorted UpperDepth ASC; NULL last)
export function buildOrganicHorizons(
  humusRows: readonly Record<string, unknown>[] | undefined,
  soilDrafts: SoilDraftsLike | undefined
): FieldCardOrganicHorizonRow[] {
  const organicUnsorted: FieldCardOrganicHorizonRow[] = (humusRows ?? []).map((row, idx) => {
    const idNum = lookupRecordField(row, ['id', 'ID']);
    const idKey = idNum !== undefined && idNum !== null ? String(idNum) : `h-${idx}`;
    const staged = idNum !== undefined ? soilDrafts?.[`Humus/${idNum}`]?.cells : undefined;
    const isDraft = Boolean(staged && Object.values(staged).some((c) => c.error !== null || c.value !== c.expected));

    const getH = (key: string, cols: readonly string[]) => {
      if (staged && key in staged) return staged[key].raw === '' ? null : (staged[key].value ?? staged[key].raw);
      return lookupRecordField(row, cols);
    };
    const upRawVal = getH('upperDepth', ['upperDepth', 'UpperDepth']);
    const lowRawVal = getH('lowerDepth', ['lowerDepth', 'LowerDepth']);
    const upNum = parseOptionalNumber(upRawVal);
    const lowNum = parseOptionalNumber(lowRawVal);
    const deg = formatScalar(getH('humusStructureDegree', ['humusStructureDegree', 'HumusStructureDegree']));
    const kind = formatScalar(getH('humusStructureKind', ['humusStructureKind', 'HumusStructureKind']));
    const mycel = formatScalar(getH('mycelAbundance', ['mycelAbundance', 'MycelAbundance']));
    const fecal = formatScalar(getH('fecalAbundance', ['fecalAbundance', 'FecalAbundance']));
    const rAb = formatScalar(getH('rootsAbundance', ['rootsAbundance', 'RootsAbundance']));
    const rSz = formatScalar(getH('rootsSize', ['rootsSize', 'RootsSize']));

    return {
      id: idKey,
      horizon: formatScalar(getH('horizon', ['horizon', 'Horizon'])),
      upperDepth: upNum,
      lowerDepth: lowNum,
      depthRange: formatDepthRange(upNum, lowNum, formatScalar(upRawVal), formatScalar(lowRawVal)),
      fabricStructure: [deg !== '—' ? deg : '', kind !== '—' ? kind : ''].filter(Boolean).join(' ') || '—',
      mycelFecal:
        [mycel !== '—' ? `M:${mycel}` : '', fecal !== '—' ? `F:${fecal}` : ''].filter(Boolean).join(' ') || '—',
      roots: [rAb !== '—' ? rAb : '', rSz !== '—' ? rSz : ''].filter(Boolean).join('/') || '—',
      vonPost: formatScalar(getH('vonPost', ['vonPost', 'VonPost'])),
      ph: formatScalar(getH('ph', ['ph', 'HumusFormpH', 'humusformph'])),
      comment: formatScalar(getH('comment', ['comment', 'Comment'])),
      isDraft,
    };
  });

  return organicUnsorted.slice().sort((a, b) => {
    if (a.upperDepth === null && b.upperDepth === null) return 0;
    if (a.upperDepth === null) return 1;
    if (b.upperDepth === null) return -1;
    const aWetland = a.lowerDepth !== null && a.upperDepth < a.lowerDepth;
    const bWetland = b.lowerDepth !== null && b.upperDepth < b.lowerDepth;
    if (aWetland !== bWetland) return aWetland ? 1 : -1;
    if (aWetland && bWetland) return a.upperDepth - b.upperDepth;
    return b.upperDepth - a.upperDepth;
  });
}

// Mineral Horizons (LMH25: downward from 0 cm, UpperDepth ASC, NULL last)
export function buildMineralHorizons(
  mineralRows: readonly Record<string, unknown>[] | undefined,
  soilDrafts: SoilDraftsLike | undefined
): FieldCardMineralHorizonRow[] {
  const mineralUnsorted: FieldCardMineralHorizonRow[] = (mineralRows ?? []).map((row, idx) => {
    const idNum = lookupRecordField(row, ['id', 'ID']);
    const idKey = idNum !== undefined && idNum !== null ? String(idNum) : `m-${idx}`;
    const staged = idNum !== undefined ? soilDrafts?.[`Mineral/${idNum}`]?.cells : undefined;
    const isDraft = Boolean(staged && Object.values(staged).some((c) => c.error !== null || c.value !== c.expected));

    const getM = (key: string, cols: readonly string[]) => {
      if (staged && key in staged) return staged[key].raw === '' ? null : (staged[key].value ?? staged[key].raw);
      return lookupRecordField(row, cols);
    };
    const upRawVal = getM('upperDepth', ['upperDepth', 'UpperDepth']);
    const lowRawVal = getM('lowerDepth', ['lowerDepth', 'LowerDepth']);
    const upNum = parseOptionalNumber(upRawVal);
    const lowNum = parseOptionalNumber(lowRawVal);
    const limit = formatScalar(getM('pitDepthLimit', ['pitDepthLimit', 'PitDepthLimit']));
    const baseRange = formatDepthRange(upNum, lowNum, formatScalar(upRawVal), formatScalar(lowRawVal));
    const g = formatScalar(getM('percentCoarseFragsGravel', ['percentCoarseFragsGravel', 'PercentCoarseFragsGravel']));
    const c = formatScalar(
      getM('percentCoarseFragsCobbles', ['percentCoarseFragsCobbles', 'PercentCoarseFragsCobbles'])
    );
    const s = formatScalar(getM('percentCoarseFragsStones', ['percentCoarseFragsStones', 'PercentCoarseFragsStones']));
    const tot = formatScalar(getM('percentCoarseFragsTotal', ['percentCoarseFragsTotal', 'PercentCoarseFragsTotal']));
    const shp = formatScalar(getM('percentCoarseFragsShape', ['percentCoarseFragsShape', 'PercentCoarseFragsShape']));
    const rAb = formatScalar(getM('rootsAbundance', ['rootsAbundance', 'RootsAbundance']));
    const rSz = formatScalar(getM('rootsSize', ['rootsSize', 'RootsSize']));
    const sCls = formatScalar(getM('mineralStructureClass', ['mineralStructureClass', 'MineralStructureClass']));
    const sKnd = formatScalar(getM('mineralStructureKind', ['mineralStructureKind', 'MineralStructureKind']));

    const cfParts = [
      g !== '—' ? `G:${g}` : '',
      c !== '—' ? `C:${c}` : '',
      s !== '—' ? `S:${s}` : '',
      tot !== '—' ? `T:${tot}%` : '',
      shp !== '—' ? shp : '',
    ].filter(Boolean);

    return {
      id: idKey,
      horizon: formatScalar(getM('horizon', ['horizon', 'Horizon'])),
      upperDepth: upNum,
      lowerDepth: lowNum,
      depthRange: limit !== '—' ? `${baseRange} (${limit})` : baseRange,
      texture: formatScalar(getM('texture', ['texture', 'Texture'])),
      colour: formatScalar(getM('colour', ['colour', 'Colour'])),
      coarseFrags: cfParts.join(' ') || '—',
      roots: [rAb !== '—' ? rAb : '', rSz !== '—' ? rSz : ''].filter(Boolean).join('/') || '—',
      structure: [sCls !== '—' ? sCls : '', sKnd !== '—' ? sKnd : ''].filter(Boolean).join(' ') || '—',
      ph: formatScalar(getM('mineralFormpH', ['mineralFormpH', 'MineralFormpH'])),
      comments: formatScalar(getM('comments', ['comments', 'Comments'])),
      isDraft,
    };
  });

  return mineralUnsorted.slice().sort((a, b) => {
    if (a.upperDepth === null && b.upperDepth === null) return 0;
    if (a.upperDepth === null) return 1;
    if (b.upperDepth === null) return -1;
    return a.upperDepth - b.upperDepth;
  });
}

// Vegetation rows (A/B, C, D) merging heightDrafts, speciesDrafts, collectedDrafts, creationDraft
export function buildVegetationRows(
  input: Pick<BuildFieldCardInput, 'vegRows' | 'heightDrafts' | 'speciesDrafts' | 'collectedDrafts' | 'creationDraft'>,
  initialExtendedShrubs: boolean
): {
  treeShrubRows: FieldCardTreeShrubRow[];
  herbRows: FieldCardHerbRow[];
  mossRows: FieldCardMossRow[];
  anyExtendedShrubData: boolean;
} {
  const treeShrubRows: FieldCardTreeShrubRow[] = [];
  const herbRows: FieldCardHerbRow[] = [];
  const mossRows: FieldCardMossRow[] = [];
  let anyExtendedShrubData = initialExtendedShrubs;

  for (const [idx, row] of (input.vegRows ?? []).entries()) {
    const idVal = lookupRecordField(row, ['id', 'ID', 'rowId']);
    const rowKey = idVal !== undefined && idVal !== null ? String(idVal) : `v-${idx}`;
    const htRow = input.heightDrafts?.[rowKey];
    const spDraft = input.speciesDrafts?.[rowKey];
    const colDraft = input.collectedDrafts?.[rowKey];

    const hasHtDraft = Boolean(
      htRow && Object.values(htRow).some((c) => c && (c.error !== null || c.value !== c.expected))
    );
    const hasSpDraft = Boolean(spDraft && (spDraft.error != null || spDraft.raw !== spDraft.expected));
    const hasColDraft = Boolean(colDraft && colDraft.value !== colDraft.expected);
    const rowIsDraft = hasHtDraft || hasSpDraft || hasColDraft;

    const species = spDraft ? formatScalar(spDraft.raw) : formatScalar(lookupRecordField(row, ['species', 'Species']));
    const collected =
      colDraft !== undefined
        ? formatScalar(colDraft.value)
        : formatScalar(lookupRecordField(row, ['collected', 'Collected']));

    const getVNum = (field: string, cols: readonly string[]): unknown => {
      const staged = htRow?.[field];
      if (staged !== undefined) return staged.raw === '' ? null : (staged.value ?? staged.raw);
      return lookupRecordField(row, cols);
    };

    const c1 = getVNum('cover1', ['cover1', 'Cover1']);
    const h1 = getVNum('height1', ['height1', 'Height1']);
    const c2 = getVNum('cover2', ['cover2', 'Cover2']);
    const h2 = getVNum('height2', ['height2', 'Height2']);
    const c3 = getVNum('cover3', ['cover3', 'Cover3']);
    const h3 = getVNum('height3', ['height3', 'Height3']);
    const totA = getVNum('totalA', ['totalA', 'TotalA']);
    const c4 = getVNum('cover4', ['cover4', 'Cover4']);
    const h4 = getVNum('height4', ['height4', 'Height4']);
    const c5 = getVNum('cover5', ['cover5', 'Cover5']);
    const h5 = getVNum('height5', ['height5', 'Height5']);
    const c5a = getVNum('cover5a', ['cover5a', 'Cover5a']);
    const c5b = getVNum('cover5b', ['cover5b', 'Cover5b']);
    const c5c = getVNum('cover5c', ['cover5c', 'Cover5c']);
    const totB = getVNum('totalB', ['totalB', 'TotalB']);
    const c6 = getVNum('cover6', ['cover6', 'Cover6']);
    const h6 = getVNum('height6', ['height6', 'Height6']);
    const c7 = getVNum('cover7', ['cover7', 'Cover7']);
    const c8 = getVNum('cover8', ['cover8', 'Cover8']);
    const c9 = getVNum('cover9', ['cover9', 'Cover9']);

    if (c5a != null || c5b != null || c5c != null) anyExtendedShrubData = true;

    const inAB = [c1, h1, c2, h2, c3, h3, totA, c4, h4, c5, h5, c5a, c5b, c5c, totB].some((v) => v != null && v !== '');
    const inC = (c6 != null && c6 !== '') || (h6 != null && h6 !== '');
    const inD = [c7, c8, c9].some((v) => v != null && v !== '');

    if (inAB) {
      treeShrubRows.push({
        id: rowKey,
        species,
        collected,
        cover1: formatScalar(c1),
        height1: formatScalar(h1),
        cover2: formatScalar(c2),
        height2: formatScalar(h2),
        cover3: formatScalar(c3),
        height3: formatScalar(h3),
        totalA: formatScalar(totA),
        cover4: formatScalar(c4),
        height4: formatScalar(h4),
        cover5: formatScalar(c5),
        height5: formatScalar(h5),
        cover5a: formatScalar(c5a),
        cover5b: formatScalar(c5b),
        cover5c: formatScalar(c5c),
        totalB: formatScalar(totB),
        isDraft: rowIsDraft,
      });
    }
    if (inC) {
      herbRows.push({
        id: rowKey,
        species,
        collected,
        cover6: formatScalar(c6),
        height6: formatScalar(h6),
        isDraft: rowIsDraft,
      });
    }
    if (inD) {
      mossRows.push({
        id: rowKey,
        species,
        collected,
        cover7: formatScalar(c7),
        cover8: formatScalar(c8),
        cover9: formatScalar(c9),
        isDraft: rowIsDraft,
      });
    }
  }

  if (input.creationDraft) {
    const cd = input.creationDraft;
    const getCD = (col: string) => {
      const entry = Object.entries(cd.cells).find(([k]) => k.toLowerCase() === col.toLowerCase())?.[1];
      return formatScalar(entry?.raw || entry?.value);
    };
    const sp = formatScalar(cd.species);
    if (cd.form.includes('SubVegA')) {
      if (getCD('Cover5a') !== '—' || getCD('Cover5b') !== '—' || getCD('Cover5c') !== '—') anyExtendedShrubData = true;
      treeShrubRows.push({
        id: 'new',
        species: sp,
        collected: getCD('Collected'),
        cover1: getCD('Cover1'),
        height1: getCD('Height1'),
        cover2: getCD('Cover2'),
        height2: getCD('Height2'),
        cover3: getCD('Cover3'),
        height3: getCD('Height3'),
        totalA: getCD('TotalA'),
        cover4: getCD('Cover4'),
        height4: getCD('Height4'),
        cover5: getCD('Cover5'),
        height5: getCD('Height5'),
        cover5a: getCD('Cover5a'),
        cover5b: getCD('Cover5b'),
        cover5c: getCD('Cover5c'),
        totalB: getCD('TotalB'),
        isDraft: true,
      });
    } else if (cd.form.includes('SubVegC')) {
      herbRows.push({
        id: 'new',
        species: sp,
        collected: getCD('Collected'),
        cover6: getCD('Cover6'),
        height6: getCD('Height6'),
        isDraft: true,
      });
    } else if (cd.form.includes('SubVegD')) {
      mossRows.push({
        id: 'new',
        species: sp,
        collected: getCD('Collected'),
        cover7: getCD('Cover7'),
        cover8: getCD('Cover8'),
        cover9: getCD('Cover9'),
        isDraft: true,
      });
    }
  }

  return { treeShrubRows, herbRows, mossRows, anyExtendedShrubData };
}
