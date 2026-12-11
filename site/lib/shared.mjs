import { repository } from '../src/downloads.mjs';

export const repoURL = `https://github.com/${repository}`;
export const feedbackChooseURL = `${repoURL}/issues/new/choose`;
export const webExplorerURL = 'https://vpro.devl.boostao.ca';

export const REQUIRED_FONTS = Object.freeze([
  'BCSans-Regular.woff2',
  'BCSans-Italic.woff2',
  'BCSans-Bold.woff2',
  'BCSans-BoldItalic.woff2',
  'ibm-plex-mono-latin-400-normal.woff2',
  'ibm-plex-mono-latin-500-normal.woff2',
  'ibm-plex-mono-latin-600-normal.woff2',
]);

export function escapeHtml(value) {
  return String(value ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

export const ICONS = Object.freeze({
  crest: '<svg class="icon-lg" viewBox="160 120 704 784" fill="none" aria-hidden="true" focusable="false" data-vpro-crest="topbar"><path d="M512 162L216 286V512C216 681 342 827 512 864C682 827 808 681 808 512V286Z" fill="#1E5128" stroke="#FCBA19" stroke-width="32" stroke-linejoin="round"/><path d="M488 614H536L542 754Q512 764 482 754Z" fill="#FCBA19"/><path d="M512 454L698 654Q512 618 326 654Z" fill="#FFFFFF"/><path d="M512 344L656 518Q512 488 368 518Z" fill="#FFFFFF"/><path d="M512 244L614 396Q512 372 410 396Z" fill="#FFFFFF"/></svg>',
  download: '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>',
  shield: '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><polyline points="9 12 11 14 15 10"/></svg>',
  windows: '<svg class="icon-lg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false"><path d="M3 5.3l7.4-1v7.1H3V5.3zm8.4-1.1L21 3v8.4h-9.6V4.2zM3 12.6h7.4v7.1l-7.4-1v-6.1zm8.4 0H21V21l-9.6-1.3v-7.1z"/></svg>',
  apple: '<svg class="icon-lg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false"><path d="M18.71 19.5c-.83 1.24-1.71 2.45-3.05 2.47-1.34.03-1.77-.79-3.29-.79-1.53 0-2 .77-3.27.82-1.31.05-2.3-1.32-3.14-2.53C4.25 17 2.94 12.45 4.7 9.39c.87-1.52 2.43-2.48 4.12-2.51 1.28-.02 2.5.87 3.29.87.78 0 2.26-1.07 3.81-.91.65.03 2.47.26 3.64 1.98-.09.06-2.17 1.28-2.15 3.81.03 3.02 2.65 4.03 2.68 4.04-.03.07-.42 1.44-1.38 2.83zM13 3.5c.73-.83 1.94-1.46 2.94-1.5.13 1.17-.34 2.35-1.04 3.19-.69.85-1.83 1.51-2.95 1.42-.15-1.15.41-2.35 1.05-3.11z"/></svg>',
  linux: '<svg class="icon-lg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false"><path fill-rule="evenodd" clip-rule="evenodd" d="M12 2.2C14.9 2.2 16 4.6 15.8 7.5C15.7 8.4 16.4 9.2 17.5 11.4C18.8 14 19.5 16.3 18.3 17.1C17.4 17.6 16.7 16.6 16.2 15.5C16.2 17.8 15 19.5 13.3 19.8L16.4 20.6C17 20.8 16.8 21.8 15.8 21.8L12.6 21.4L12 20.1L11.4 21.4L8.2 21.8C7.2 21.8 7 20.8 7.6 20.6L10.7 19.8C9 19.5 7.8 17.8 7.8 15.5C7.3 16.6 6.6 17.6 5.7 17.1C4.5 16.3 5.2 14 6.5 11.4C7.6 9.2 8.3 8.4 8.2 7.5C8 4.6 9.1 2.2 12 2.2ZM12 10.4C10 10.4 9 12.6 9 15.1C9 17.5 10.3 19.1 12 19.1C13.7 19.1 15 17.5 15 15.1C15 12.6 14 10.4 12 10.4ZM10.3 4.6A0.85 0.85 0 1 0 10.3 6.3A0.85 0.85 0 1 0 10.3 4.6ZM13.7 4.6A0.85 0.85 0 1 0 13.7 6.3A0.85 0.85 0 1 0 13.7 4.6ZM10.6 7L13.4 7L12 8.7Z"/></svg>',
  search: '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>',
  book: '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/></svg>',
  globe: '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>',
  github: '<svg class="icon" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false"><path fill-rule="evenodd" clip-rule="evenodd" d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844c.85.004 1.705.115 2.504.337 1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.019 10.019 0 0 0 22 12.017C22 6.484 17.522 2 12 2z"/></svg>',
  feedback: '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/><line x1="12" y1="8" x2="12" y2="14"/><line x1="9" y1="11" x2="15" y2="11"/></svg>',
});

export function deriveStandardsSummary(provenance) {
  const summary = {
    becVersion: 'BECdb v13 (2026)',
    taxonomyVersion: 'BCPlantTaxonomy v19 (2026)',
    lmh25Edition: 'LMH25 (2023)',
    becSha256: '',
    taxonomySha256: '',
    vlistsSha256: '',
  };
  for (const src of provenance?.sources || []) {
    if (String(src.version || '').startsWith('BECdb_v13')) {
      summary.becSha256 = src.extractedSha256 || '';
    } else if (String(src.version || '').startsWith('BCPlantTaxa_v19')) {
      summary.taxonomySha256 = src.extractedSha256 || '';
    }
  }
  for (const artifact of provenance?.artifacts || []) {
    if (artifact.path === 'resources/database-family/VLists.db') {
      summary.vlistsSha256 = artifact.sha256 || '';
    }
  }
  return summary;
}
