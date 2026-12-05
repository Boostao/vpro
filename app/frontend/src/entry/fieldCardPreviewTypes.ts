export type FieldCardFormKind = 'fs882' | 'two-page' | 'sivi';
export type FieldCardSide = 'front' | 'back' | 'both';
export type FieldCardTheme = 'bw' | 'classic';

export interface FieldCardCell {
  key: string;
  label: string;
  value: string;
  span?: number;
  mono?: boolean;
  checkbox?: boolean | null;
  isDraft?: boolean;
}

export interface FieldCardOrganicHorizonRow {
  id: string;
  horizon: string;
  upperDepth: number | null;
  lowerDepth: number | null;
  depthRange: string;
  fabricStructure: string;
  mycelFecal: string;
  roots: string;
  vonPost: string;
  ph: string;
  comment: string;
  isDraft: boolean;
}

export interface FieldCardMineralHorizonRow {
  id: string;
  horizon: string;
  upperDepth: number | null;
  lowerDepth: number | null;
  depthRange: string;
  texture: string;
  colour: string;
  coarseFrags: string;
  roots: string;
  structure: string;
  ph: string;
  comments: string;
  isDraft: boolean;
}

export interface FieldCardTreeShrubRow {
  id: string;
  species: string;
  collected: string;
  cover1: string;
  height1: string;
  cover2: string;
  height2: string;
  cover3: string;
  height3: string;
  totalA: string;
  cover4: string;
  height4: string;
  cover5: string;
  height5: string;
  cover5a: string;
  cover5b: string;
  cover5c: string;
  totalB: string;
  isDraft: boolean;
}

export interface FieldCardHerbRow {
  id: string;
  species: string;
  collected: string;
  cover6: string;
  height6: string;
  isDraft: boolean;
}

export interface FieldCardMossRow {
  id: string;
  species: string;
  collected: string;
  cover7: string;
  cover8: string;
  cover9: string;
  isDraft: boolean;
}

export interface TypedMetadataCellLike {
  storage: string;
  text?: string | null;
  integer?: string | null;
  real?: number | null;
  blobHex?: string | null;
}

export interface SIVIParentOriginalLike {
  Plot?: string;
  Project?: string;
  EnvTable?: string;
  EnvColumns?: readonly { name: string }[];
  AdminColumns?: readonly { name: string }[];
  Bindings?: readonly { ControlID: string; Binding: string; Table: string; Column: number }[];
  Rows?: readonly {
    Env: { rowId: string; cells: readonly TypedMetadataCellLike[] };
    Admin: { rowId: string; cells: readonly TypedMetadataCellLike[] };
  }[];
}

export interface StagedParentCellDraftLike {
  input?: { kind: string; raw?: string; value?: boolean; option?: number | null };
  value?: TypedMetadataCellLike;
  raw?: string;
  nullValue?: boolean;
  error?: string | null;
}

export interface SoilDraftsLike {
  [identity: string]: {
    kind: 'Humus' | 'Mineral';
    id: number;
    cells: Record<
      string,
      { raw: string; expected: string | number | null; value: string | number | null; error: string | null }
    >;
  };
}

export interface HeightDraftsLike {
  [rowId: string]: Record<
    string,
    { raw: string; expected: number | null; value: number | null; error: string | null } | undefined
  >;
}

export interface SpeciesDraftsLike {
  [rowId: string]: { form?: string; raw: string; expected?: string | null; error?: string | null };
}

export interface CollectedDraftsLike {
  [rowId: string]: { value: string | null; expected?: string | null; form?: string };
}

export interface CreationDraftLike {
  form: string;
  species: string;
  cells: Record<string, { raw?: string; value?: number | null; error?: string | null } | undefined>;
}

export interface BuildFieldCardInput {
  formKind?: FieldCardFormKind;
  committedHeader?: Record<string, unknown> | null;
  draftHeader?: Record<string, unknown> | null;
  siviParentOriginal?: SIVIParentOriginalLike | null;
  siviSharedDrafts?: Record<string, StagedParentCellDraftLike | undefined>;
  siviDirectDrafts?: Record<string, StagedParentCellDraftLike | undefined>;
  siviActionDrafts?: Record<string, StagedParentCellDraftLike | undefined>;
  siviProjectText?: string | null;
  twoPageOriginal?: SIVIParentOriginalLike | null;
  twoPageDrafts?: Record<string, StagedParentCellDraftLike | undefined>;
  twoPageProjectText?: string | null;
  humusRows?: readonly Record<string, unknown>[];
  mineralRows?: readonly Record<string, unknown>[];
  soilDrafts?: SoilDraftsLike;
  vegRows?: readonly Record<string, unknown>[];
  heightDrafts?: HeightDraftsLike;
  speciesDrafts?: SpeciesDraftsLike;
  collectedDrafts?: CollectedDraftsLike;
  creationDraft?: CreationDraftLike | null;
  extendedShrubs?: boolean;
  snowCoverRegimeRaw?: string | null;
  activeLayerDepthRaw?: string | null;
  isDirty?: boolean;
}

export interface FieldCardViewModel {
  formKind: FieldCardFormKind;
  formCode: string;
  ministryHeader: string;
  cardTitle: string;
  plotNumber: string;
  becUnitMask: string;
  formattedCoordinates: string;
  substrateTotal: number | null;
  substrateTotalDisplay: string;
  extendedShrubs: boolean;
  isDirty: boolean;
  front: {
    identityCells: FieldCardCell[];
    locationCells: FieldCardCell[];
    becEdatopicCells: FieldCardCell[];
    topographyQualityCells: FieldCardCell[];
    substrateCells: FieldCardCell[];
    surfaceTerrainCells: FieldCardCell[];
    subsurfaceTerrainCells: FieldCardCell[];
    geologyCells: FieldCardCell[];
    soilSummaryCells: FieldCardCell[];
    organicHorizons: FieldCardOrganicHorizonRow[];
    mineralHorizons: FieldCardMineralHorizonRow[];
    notes: {
      siteNotes: string;
      officeNotes: string;
      soilNotes: string;
    };
  };
  back: {
    vegSurveyCells: FieldCardCell[];
    strataCoverCells: FieldCardCell[];
    showExtendedShrubColumns: boolean;
    treeShrubRows: FieldCardTreeShrubRow[];
    herbRows: FieldCardHerbRow[];
    mossRows: FieldCardMossRow[];
    vegNotes: string;
  };
}
