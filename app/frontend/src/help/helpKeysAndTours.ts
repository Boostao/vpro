import type { HelpDecisionKey } from './helpTypes';

interface DecisionKeyHistoryItem {
  step: number;
  prompt: string;
  choice: 'yes' | 'no';
  outcome: string;
}

export interface DecisionKeyEvalState {
  keyId: string;
  currentStep: number;
  completed: boolean;
  conclusion: string | null;
  history: DecisionKeyHistoryItem[];
}

export function isDichotomousDecisionKey(key: HelpDecisionKey | null | undefined): boolean {
  if (!key || !Array.isArray(key.steps) || key.steps.length === 0) return false;
  return key.steps.some((step) => Boolean(step.yes || step.no));
}

export function createDecisionKeyState(key: HelpDecisionKey): DecisionKeyEvalState {
  const firstStep = key.steps[0]?.step ?? 1;
  return {
    keyId: key.id,
    currentStep: firstStep,
    completed: false,
    conclusion: null,
    history: [],
  };
}

export function answerDecisionKeyStep(
  key: HelpDecisionKey,
  state: DecisionKeyEvalState,
  choice: 'yes' | 'no'
): DecisionKeyEvalState {
  if (state.completed) return state;
  const stepObj = key.steps.find((s) => s.step === state.currentStep);
  if (!stepObj) return state;
  const outcome = (choice === 'yes' ? stepObj.yes : stepObj.no) ?? '';
  const nextHistory: DecisionKeyHistoryItem[] = [
    ...state.history,
    {
      step: stepObj.step,
      prompt: stepObj.prompt,
      choice,
      outcome,
    },
  ];
  const gotoMatch = outcome.match(/^Go to Step\s+(\d+)/i);
  if (gotoMatch) {
    const nextStepNum = Number.parseInt(gotoMatch[1], 10);
    if (key.steps.some((s) => s.step === nextStepNum)) {
      return {
        keyId: key.id,
        currentStep: nextStepNum,
        completed: false,
        conclusion: null,
        history: nextHistory,
      };
    }
  }
  return {
    keyId: key.id,
    currentStep: stepObj.step,
    completed: true,
    conclusion: outcome || 'Completed',
    history: nextHistory,
  };
}

interface CoverPatchRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

interface CoverComparisonBlock {
  percent: number;
  label: string;
  areaM2: string;
  equivalentSquare: string;
  patches: CoverPatchRect[];
}

function generateDeterministicPatches(percent: number): CoverPatchRect[] {
  // 100 x 100 coordinate frame = 100 m2 (10 m x 10 m plot; 10,000 SVG units^2 total).
  // Every plate uses pairwise-disjoint rectangles whose exact union area equals percent * 100.
  switch (percent) {
    case 0.1:
      return [{ x: 48.4, y: 48.4, w: 3.2, h: 3.125 }];
    case 1:
      return [
        { x: 14, y: 18, w: 4, h: 4 },
        { x: 68, y: 20, w: 4, h: 3 },
        { x: 38, y: 44, w: 5, h: 4 },
        { x: 74, y: 62, w: 4.5, h: 4 },
        { x: 20, y: 72, w: 4, h: 4 },
        { x: 52, y: 80, w: 4.5, h: 4 },
      ];
    case 5:
      return [
        { x: 10, y: 12, w: 10, h: 10 },
        { x: 58, y: 14, w: 9, h: 9 },
        { x: 34, y: 38, w: 11, h: 10 },
        { x: 72, y: 52, w: 9, h: 9 },
        { x: 16, y: 68, w: 9, h: 8 },
        { x: 50, y: 76, w: 8, h: 7 },
      ];
    case 10:
      return [
        { x: 8, y: 8, w: 13, h: 13 },
        { x: 46, y: 10, w: 12, h: 11 },
        { x: 76, y: 16, w: 12, h: 11 },
        { x: 24, y: 38, w: 14, h: 13 },
        { x: 62, y: 44, w: 13, h: 12 },
        { x: 12, y: 68, w: 11, h: 11 },
        { x: 48, y: 74, w: 12, h: 9 },
      ];
    case 25:
      return [
        { x: 6, y: 6, w: 22, h: 20 },
        { x: 42, y: 8, w: 18, h: 16 },
        { x: 70, y: 12, w: 20, h: 18 },
        { x: 16, y: 36, w: 24, h: 20 },
        { x: 54, y: 42, w: 22, h: 18 },
        { x: 8, y: 68, w: 20, h: 16 },
        { x: 46, y: 70, w: 18, h: 12 },
      ];
    case 50:
      return [
        { x: 4, y: 4, w: 30, h: 28 },
        { x: 42, y: 6, w: 24, h: 24 },
        { x: 72, y: 8, w: 23, h: 28 },
        { x: 8, y: 38, w: 28, h: 26 },
        { x: 44, y: 38, w: 28, h: 25 },
        { x: 6, y: 69, w: 34, h: 21 },
        { x: 48, y: 68, w: 38, h: 21 },
      ];
    case 75:
      return [
        { x: 2, y: 2, w: 45, h: 42 },
        { x: 52, y: 2, w: 46, h: 36 },
        { x: 2, y: 48, w: 40, h: 48 },
        { x: 49, y: 42, w: 48, h: 28 },
        { x: 49, y: 74, w: 46, h: 15 },
      ];
    default:
      return [];
  }
}

export const COVER_COMPARISON_BLOCKS: readonly CoverComparisonBlock[] = [
  {
    percent: 0.1,
    label: '0.1%',
    areaM2: '0.1 m² / 100 m²',
    equivalentSquare: '0.32 m × 0.32 m',
    patches: generateDeterministicPatches(0.1),
  },
  {
    percent: 1,
    label: '1%',
    areaM2: '1 m² / 100 m²',
    equivalentSquare: '1.00 m × 1.00 m',
    patches: generateDeterministicPatches(1),
  },
  {
    percent: 5,
    label: '5%',
    areaM2: '5 m² / 100 m²',
    equivalentSquare: '2.24 m × 2.24 m',
    patches: generateDeterministicPatches(5),
  },
  {
    percent: 10,
    label: '10%',
    areaM2: '10 m² / 100 m²',
    equivalentSquare: '3.16 m × 3.16 m',
    patches: generateDeterministicPatches(10),
  },
  {
    percent: 25,
    label: '25%',
    areaM2: '25 m² / 100 m²',
    equivalentSquare: '5.00 m × 5.00 m (1 quadrant)',
    patches: generateDeterministicPatches(25),
  },
  {
    percent: 50,
    label: '50%',
    areaM2: '50 m² / 100 m²',
    equivalentSquare: '7.07 m × 7.07 m (half plot)',
    patches: generateDeterministicPatches(50),
  },
  {
    percent: 75,
    label: '75%',
    areaM2: '75 m² / 100 m²',
    equivalentSquare: '8.66 m × 8.66 m (3 quadrants)',
    patches: generateDeterministicPatches(75),
  },
];

const TOUR_VIEW_LABELS: Record<string, string> = {
  home: 'Home',
  plots: 'Plots',
  fs882: 'FS882 Plot Entry',
  'fs882-twopage': 'Two-Page Entry',
  datasheet: 'Datasheet',
  'classification-explorer': 'SU & Hierarchy Explorer',
  'plot-profiling': 'Plot Profiling',
  'geospatial-map': '3D Map',
  'diagnostic-synthesis': 'BEC Diagnostics',
  'r-sidecar': 'R Companion',
  'interchange-hub': 'Interchange Hub',
  'project-admin': 'Project Admin',
  'lump-editor': 'Combine Species',
  'cloud-sync': 'Cloud Sync',
  pictures: 'Plot Pictures',
  'picture-manager': 'Plot Pictures',
  'long-veg': 'Long Vegetation Report',
  'long-vegetation': 'Long Vegetation Report',
  'summary-veg': 'Summary Vegetation Report',
  'summary-vegetation': 'Summary Vegetation Report',
  'long-environment': 'Long Environment Report',
  'summary-environment': 'Summary Environment Report',
  'lifeform-summary': 'Lifeform Summary Report',
  'subzone-matrix': 'Subzone Matrix Report',
  'sus-with-plots': 'Table of SUs with Plots',
  hierarchy: 'Hierarchy Table',
  'table-csv': 'Table CSV Archive',
  'user-log': 'User Log',
  'plot-locations': 'Plot Locations',
  'google-earth-review': 'Google Earth (KML)',
  'plot-label-preview': 'Plot Label PDF',
};

export function formatTourViewLabel(view: string | null | undefined): string {
  const key = (view ?? '').trim();
  if (!key) return 'Workspace';
  if (key in TOUR_VIEW_LABELS) return TOUR_VIEW_LABELS[key];
  return key
    .split(/[-_\s]+/)
    .filter(Boolean)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join(' ');
}

export interface TourBoxRect {
  top: number;
  left: number;
  width: number;
  height: number;
}

export function computeTourDialogLayout(
  viewportWidth: number,
  viewportHeight: number,
  targetRect: TourBoxRect | null,
  overlaps: (a: TourBoxRect, b: TourBoxRect, pad?: number) => boolean
): { placement: string; style: string } {
  const margin = viewportWidth < 640 ? 12 : 20;
  const cardHeightEst = 270;
  if (viewportWidth < 640) {
    const targetBottom = targetRect ? targetRect.top + targetRect.height : 0;
    const topFlip =
      !!targetRect && targetRect.top > viewportHeight * 0.45 && targetBottom > viewportHeight - cardHeightEst;
    return {
      placement: topFlip ? 'mobile-top' : 'mobile-bottom',
      style: topFlip
        ? `top:${margin}px;bottom:auto;left:${margin}px;right:${margin}px;width:auto;max-width:calc(100vw - ${margin * 2}px);`
        : `bottom:${margin}px;top:auto;left:${margin}px;right:${margin}px;width:auto;max-width:calc(100vw - ${margin * 2}px);`,
    };
  }

  const cardW = Math.min(448, Math.max(280, viewportWidth - margin * 2));
  const candidates: Array<{ name: string; box: TourBoxRect; style: string }> = [
    {
      name: 'bottom-right',
      box: {
        top: viewportHeight - margin - cardHeightEst,
        left: viewportWidth - margin - cardW,
        width: cardW,
        height: cardHeightEst,
      },
      style: `right:${margin}px;bottom:${margin}px;left:auto;top:auto;width:${cardW}px;max-width:calc(100vw - ${margin * 2}px);`,
    },
    {
      name: 'top-right',
      box: { top: margin + 56, left: viewportWidth - margin - cardW, width: cardW, height: cardHeightEst },
      style: `right:${margin}px;top:${margin + 56}px;left:auto;bottom:auto;width:${cardW}px;max-width:calc(100vw - ${margin * 2}px);`,
    },
    {
      name: 'bottom-left',
      box: { top: viewportHeight - margin - cardHeightEst, left: margin, width: cardW, height: cardHeightEst },
      style: `left:${margin}px;bottom:${margin}px;right:auto;top:auto;width:${cardW}px;max-width:calc(100vw - ${margin * 2}px);`,
    },
    {
      name: 'top-left',
      box: { top: margin + 56, left: margin, width: cardW, height: cardHeightEst },
      style: `left:${margin}px;top:${margin + 56}px;right:auto;bottom:auto;width:${cardW}px;max-width:calc(100vw - ${margin * 2}px);`,
    },
  ];

  if (targetRect) {
    const clear = candidates.find((c) => !overlaps(c.box, targetRect));
    if (clear) {
      return { placement: clear.name, style: clear.style };
    }
  }
  return { placement: candidates[0].name, style: candidates[0].style };
}
