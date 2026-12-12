import type { ProjectState } from '../../bindings/github.com/boostao/vpro/app';
import { HelpService } from '../../bindings/github.com/boostao/vpro/app';

export type HelpDrawerTab = 'inspector' | 'keys' | 'guides';
export type HelpMenuAction = 'guide' | 'tours' | 'shortcuts' | 'whats-new' | 'reset-sample' | 'about';

interface HelpCodeOption {
  code: string;
  label: string;
}

interface HelpFieldTopic {
  id: string;
  code: string;
  section: string;
  title: string;
  column: string;
  unit: string;
  lmh25Page: number;
  keyRef?: string;
  summary: string;
  rules: string[];
  codes: HelpCodeOption[];
}

interface HelpDecisionStep {
  step: number;
  prompt: string;
  yes?: string;
  no?: string;
}

export interface HelpDecisionKey {
  id: string;
  code: string;
  title: string;
  lmh25Page: number;
  steps: HelpDecisionStep[];
}

export interface HelpTourTarget {
  tourId: string;
  stepIndex: number;
  label?: string;
}

export interface HelpGuideTarget {
  guideId: string;
  sectionId?: string;
  label?: string;
}

export interface HelpGuideSection {
  id?: string;
  heading: string;
  body: string;
  tourTarget?: HelpTourTarget;
}

export interface HelpGuide {
  id: string;
  slug: string;
  category: string;
  title: string;
  summary: string;
  sections: HelpGuideSection[];
}

export interface HelpTourStep {
  target: string;
  fallbackTarget?: string;
  view: string;
  title: string;
  body: string;
  guideTarget?: HelpGuideTarget;
}

export interface HelpTour {
  id: string;
  title: string;
  duration: string;
  description: string;
  category?: 'core' | 'task' | string;
  views?: string[];
  steps: HelpTourStep[];
}

export interface HelpShortcut {
  keys: string;
  scope: string;
  action: string;
}

interface HelpWhatsNewEntry {
  version: string;
  date: string;
  channel: string;
  highlights: string[];
}

export interface HelpDataUseAgreement {
  title: string;
  authority: string;
  sourceUrl: string;
  citation: string;
  clauses: string[];
}

interface StandardsSourceStamp {
  archiveName: string;
  archiveSha256: string;
  extractedName: string;
  extractedSha256: string;
  version: string;
}

interface StandardsArtifactStamp {
  path: string;
  sha256: string;
  counts: Record<string, number>;
}

interface HelpLibraryStamps {
  schemaVersion: number;
  generator: string;
  becVersion: string;
  becArchiveSha256: string;
  becExtractedSha256: string;
  taxonomyVersion: string;
  taxonomyArchiveSha256: string;
  taxonomyExtractedSha256: string;
  lmh25Edition: string;
  lmh25Pdf2023Sha256: string;
  sources: StandardsSourceStamp[];
  artifacts: StandardsArtifactStamp[];
}

export type BuildMode = 'dev' | 'alpha' | 'release' | string;

export interface AboutInfo {
  productName: string;
  fullName: string;
  organization: string;
  appVersion: string;
  buildMode: BuildMode;
  gitCommit: string;
  buildDate: string;
  isPrerelease: boolean;
  unsignedNotice: boolean;
  schemaVersion: string;
  releaseChannel: string;
  configPath: string;
  dataDir: string;
  libraryStamps: HelpLibraryStamps;
}

export function formatShortCommit(sha?: string | null): string {
  const trimmed = (sha ?? '').trim();
  if (!trimmed) return '';
  if (/^[0-9a-f]{8,40}$/i.test(trimmed)) {
    return trimmed.slice(0, 7);
  }
  return trimmed;
}

export interface HelpBundle {
  schemaVersion: number;
  productName: string;
  fullName: string;
  organization: string;
  lmh25Edition: string;
  libraryStamps: HelpLibraryStamps;
  fields: HelpFieldTopic[];
  decisionKeys: HelpDecisionKey[];
  guides: HelpGuide[];
  tours: HelpTour[];
  shortcuts: HelpShortcut[];
  whatsNew: HelpWhatsNewEntry[];
  dataUseAgreement: HelpDataUseAgreement;
}

export interface HelpLookupResult {
  requestedId: string;
  resolvedId: string;
  matchKind: string;
  field?: HelpFieldTopic;
  decisionKey?: HelpDecisionKey;
  relatedGuides: HelpGuide[];
}

export interface HelpSearchHit {
  kind: 'field' | 'key' | 'guide' | 'shortcut' | 'tour' | string;
  id: string;
  code?: string;
  title: string;
  section?: string;
  sectionId?: string;
  stepIndex?: number;
  snippet: string;
  lmh25Page?: number;
  score: number;
}

export interface WhatsNewStatus {
  latestVersion: string;
  lastSeenVersion: string;
  hasUnread: boolean;
  unreadCount: number;
  entries: HelpWhatsNewEntry[];
}

export interface HelpBackendPort {
  getHelpBundle(): Promise<HelpBundle>;
  lookupHelpTopic(helpId: string): Promise<HelpLookupResult>;
  searchHelp(query: string): Promise<HelpSearchHit[]>;
  getWhatsNewStatus(): Promise<WhatsNewStatus>;
  acknowledgeWhatsNew(version: string): Promise<WhatsNewStatus>;
  getAboutInfo(): Promise<AboutInfo>;
  resetWorkspaceToSample(contextId: string): Promise<ProjectState>;
}

export const defaultHelpPort: HelpBackendPort = {
  getHelpBundle() {
    return HelpService.GetHelpBundle() as never;
  },
  lookupHelpTopic(helpId: string) {
    return HelpService.LookupHelpTopic(helpId) as never;
  },
  searchHelp(query: string) {
    return HelpService.SearchHelp(query) as never;
  },
  getWhatsNewStatus() {
    return HelpService.GetWhatsNewStatus() as never;
  },
  acknowledgeWhatsNew(version: string) {
    return HelpService.AcknowledgeWhatsNew(version) as never;
  },
  getAboutInfo() {
    return HelpService.GetAboutInfo() as never;
  },
  resetWorkspaceToSample(contextId: string) {
    return HelpService.ResetWorkspaceToSample(contextId) as never;
  },
};

/**
 * Normalizes `<optgroup label>` text so it never contains raw Pango markup
 * metacharacters (`&`, `<`, `>`). WebKitGTK 6.0 builds popup menu group headers
 * via `g_strdup_printf("<b>%s</b>", label)` without escaping, causing GTK4's
 * `GtkCellRendererText` to emit a markup parse warning and drop the header text.
 * Avoiding those characters directly keeps labels identical across WebKitGTK,
 * WebView2, and WKWebView without leaking literal `&amp;` entities.
 */
export function formatOptgroupLabel(label: string): string {
  return label
    .replace(/\s*&\s*/g, ' and ')
    .replace(/[<>]/g, '')
    .replace(/\s{2,}/g, ' ')
    .trim();
}
