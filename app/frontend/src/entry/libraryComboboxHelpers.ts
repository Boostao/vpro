import type { ListItem } from '../../bindings/github.com/boostao/vpro/app';

export interface LibraryOption {
  code: string;
  description?: string | null;
  meta?: string | null;
}

export function isNullPlaceholder(raw: string | null | undefined): boolean {
  return typeof raw === 'string' && raw.trim().toLowerCase() === 'null';
}

export function sanitizeListItems(items: readonly ListItem[] | null | undefined): ListItem[] {
  if (!Array.isArray(items) || items.length === 0) return [];
  const out: ListItem[] = [];
  for (const row of items) {
    const code = typeof row?.item === 'string' ? row.item : '';
    if (!code.trim() || isNullPlaceholder(code)) continue;
    const rawDesc = typeof row.itemDescription === 'string' ? row.itemDescription.trim() : '';
    const desc = isNullPlaceholder(rawDesc) ? '' : rawDesc;
    out.push({ ...row, itemDescription: desc });
  }
  return out;
}

export function listItemsToLibraryOptions(items: readonly ListItem[] | null | undefined): LibraryOption[] {
  if (!Array.isArray(items) || items.length === 0) return [];
  const seen = new Set<string>();
  const out: LibraryOption[] = [];
  for (const row of items) {
    const code = typeof row?.item === 'string' ? row.item : '';
    if (!code.trim() || isNullPlaceholder(code)) continue;
    const rawDesc = typeof row.itemDescription === 'string' ? row.itemDescription.trim() : '';
    const desc = isNullPlaceholder(rawDesc) ? '' : rawDesc;
    const dedupeKey = `${code}\u0000${desc}`;
    if (seen.has(dedupeKey)) continue;
    seen.add(dedupeKey);
    out.push({
      code,
      description: desc || null,
    });
  }
  return out;
}

export function resolveLibraryOption(
  options: readonly LibraryOption[],
  code: string | null | undefined
): LibraryOption | null {
  if (!code || options.length === 0) return null;
  const trimmed = code.trim();
  if (!trimmed) return null;
  for (const opt of options) {
    if (opt.code === trimmed) return opt;
  }
  const lower = trimmed.toLowerCase();
  for (const opt of options) {
    if (opt.code.toLowerCase() === lower) return opt;
  }
  return null;
}

export function filterLibraryOptions(options: readonly LibraryOption[], rawQuery: string, limit = 80): LibraryOption[] {
  if (options.length === 0) return [];
  const q = rawQuery.trim().toLowerCase();
  if (!q) return options.slice(0, limit);

  const exact: LibraryOption[] = [];
  const codePrefix: LibraryOption[] = [];
  const codeContains: LibraryOption[] = [];
  const descMatches: LibraryOption[] = [];

  for (const opt of options) {
    const cLower = opt.code.toLowerCase();
    const dLower = (opt.description ?? '').toLowerCase();
    const mLower = (opt.meta ?? '').toLowerCase();
    if (cLower === q) {
      exact.push(opt);
    } else if (cLower.startsWith(q)) {
      codePrefix.push(opt);
    } else if (cLower.includes(q)) {
      codeContains.push(opt);
    } else if (dLower.includes(q) || mLower.includes(q)) {
      descMatches.push(opt);
    }
  }

  return [...exact, ...codePrefix, ...codeContains, ...descMatches].slice(0, limit);
}

export function formatLibraryOptionTooltip(option: LibraryOption | null, rawValue: string): string {
  if (option) {
    return option.description ? `${option.code} — ${option.description}` : option.code;
  }
  if (rawValue.trim()) {
    return `${rawValue.trim()} (custom or non-standard code)`;
  }
  return '';
}
