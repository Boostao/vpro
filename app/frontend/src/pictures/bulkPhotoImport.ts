import {
  LifecycleService,
  PictureService,
  type BulkPhotoImportRequest,
  type BulkPhotoImportResult,
  type BulkPhotoScanRequest,
  type BulkPhotoScanResult,
  type BulkPhotoUndoResult,
} from '../../bindings/github.com/boostao/vpro/app';
import type {
  BulkPhotoCandidate,
  BulkPhotoImportError,
  BulkPhotoImportedItem,
  BulkPhotoUnmatched,
} from '../../bindings/github.com/boostao/vpro/app/internal/pictures/models';
import { IS_WEB_READONLY } from '../web/runtimeMode';

export interface NormalizedBulkPhotoScan {
  folderPath: string;
  project: string;
  recursive: boolean;
  totalFilesScanned: number;
  matched: BulkPhotoCandidate[];
  alreadyImported: BulkPhotoCandidate[];
  unmatched: BulkPhotoUnmatched[];
}

export interface NormalizedBulkPhotoImportResult {
  batchId: string;
  undoGroupId: string;
  project: string;
  importedCount: number;
  skippedCount: number;
  imported: BulkPhotoImportedItem[];
  errors: BulkPhotoImportError[];
}

export interface BulkPhotoImportPort {
  chooseDirectory(title: string, initialDir: string): Promise<string>;
  scanFolder(contextId: string, req: BulkPhotoScanRequest): Promise<BulkPhotoScanResult | null>;
  importPhotos(contextId: string, req: BulkPhotoImportRequest): Promise<BulkPhotoImportResult | null>;
  undoImport(contextId: string, batchId: string): Promise<BulkPhotoUndoResult | null>;
}

const WEB_READONLY_BULK_ERROR = 'Bulk photo folder import is only available in the VPro desktop app.';

export const defaultBulkPhotoImportPort: BulkPhotoImportPort = {
  async chooseDirectory(title: string, initialDir: string): Promise<string> {
    if (IS_WEB_READONLY) {
      throw new Error(WEB_READONLY_BULK_ERROR);
    }
    const chosen = await LifecycleService.ChooseDirectory(title, initialDir);
    return typeof chosen === 'string' ? chosen.trim() : '';
  },
  async scanFolder(contextId: string, req: BulkPhotoScanRequest): Promise<BulkPhotoScanResult | null> {
    if (IS_WEB_READONLY) {
      throw new Error(WEB_READONLY_BULK_ERROR);
    }
    return PictureService.ScanBulkPhotoFolder(contextId, req);
  },
  async importPhotos(contextId: string, req: BulkPhotoImportRequest): Promise<BulkPhotoImportResult | null> {
    if (IS_WEB_READONLY) {
      throw new Error(WEB_READONLY_BULK_ERROR);
    }
    return PictureService.ImportBulkPhotos(contextId, req);
  },
  async undoImport(contextId: string, batchId: string): Promise<BulkPhotoUndoResult | null> {
    if (IS_WEB_READONLY) {
      throw new Error(WEB_READONLY_BULK_ERROR);
    }
    return PictureService.UndoBulkPhotoImport(contextId, batchId);
  },
};

export function candidateSelectionKey(
  candidate: Pick<BulkPhotoCandidate, 'sourcePath' | 'relativePath' | 'plotNumber' | 'fileName'>
): string {
  return candidate.sourcePath || candidate.relativePath || `${candidate.plotNumber}:${candidate.fileName}`;
}

export function normalizeBulkPhotoScan(raw: BulkPhotoScanResult | null | undefined): NormalizedBulkPhotoScan | null {
  if (!raw || typeof raw !== 'object') return null;
  return {
    folderPath: typeof raw.folderPath === 'string' ? raw.folderPath : '',
    project: typeof raw.project === 'string' ? raw.project : '',
    recursive: Boolean(raw.recursive),
    totalFilesScanned: Number.isFinite(raw.totalFilesScanned) ? Number(raw.totalFilesScanned) : 0,
    matched: Array.isArray(raw.matched) ? raw.matched : [],
    alreadyImported: Array.isArray(raw.alreadyImported) ? raw.alreadyImported : [],
    unmatched: Array.isArray(raw.unmatched) ? raw.unmatched : [],
  };
}

export function normalizeBulkPhotoImportResult(
  raw: BulkPhotoImportResult | null | undefined
): NormalizedBulkPhotoImportResult | null {
  if (!raw || typeof raw !== 'object') return null;
  const imported = Array.isArray(raw.imported) ? raw.imported : [];
  const errors = Array.isArray(raw.errors) ? raw.errors : [];
  return {
    batchId: typeof raw.batchId === 'string' ? raw.batchId : '',
    undoGroupId: typeof raw.undoGroupId === 'string' ? raw.undoGroupId : '',
    project: typeof raw.project === 'string' ? raw.project : '',
    importedCount: Number.isFinite(raw.importedCount) ? Number(raw.importedCount) : imported.length,
    skippedCount: Number.isFinite(raw.skippedCount) ? Number(raw.skippedCount) : 0,
    imported,
    errors,
  };
}

export function collectImportedPlotNumbers(result: NormalizedBulkPhotoImportResult | null | undefined): string[] {
  if (!result || !Array.isArray(result.imported)) return [];
  const seen = new Set<string>();
  const plots: string[] = [];
  for (const item of result.imported) {
    if (typeof item.plotNumber === 'string' && item.plotNumber.length > 0 && !seen.has(item.plotNumber)) {
      seen.add(item.plotNumber);
      plots.push(item.plotNumber);
    }
  }
  return plots;
}

export function selectConfirmedCandidates(
  matched: readonly BulkPhotoCandidate[],
  selectedKeys: ReadonlySet<string>
): BulkPhotoCandidate[] {
  const chosen: BulkPhotoCandidate[] = [];
  for (const candidate of matched) {
    if (selectedKeys.has(candidateSelectionKey(candidate))) {
      chosen.push({ ...candidate });
    }
  }
  return chosen;
}

export function formatPhotoSlot(candidate: Pick<BulkPhotoCandidate, 'sequenceLabel'>): string {
  const label = typeof candidate.sequenceLabel === 'string' ? candidate.sequenceLabel.trim() : '';
  return label ? `#${label}` : 'Primary';
}

export function formatPhotoMatchKind(matchKind: string): string {
  return matchKind === 'case_insensitive' ? 'Case-insensitive' : 'Exact';
}

export function formatPhotoFileSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}
