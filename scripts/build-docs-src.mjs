#!/usr/bin/env node
/**
 * Single-source help & documentation compiler (Option 1).
 *
 * Source of truth: `docs-src/*.json`
 *   - docs-src/lmh25_fields.json
 *   - docs-src/guides.json
 *   - docs-src/tours.json
 *   - docs-src/shortcuts.json
 *   - docs-src/whats_new.json
 *   - docs-src/data_use_agreement.json
 *
 * `whatsNew` Release Notes Condenser Rules (see CONTRIBUTING.md §6–7):
 *   1. Edit `docs-src/whats_new.json` (newest release at index 0) BEFORE tagging `vX.Y.Z`.
 *   2. Condense commits/PRs into 4–7 workflow-themed bullets led by user outcomes.
 *   3. Use plain CBC-level language focused on feature shape; avoid libraries, SQL locks,
 *      internal `__VPRO_*` tables, contract codes, and millisecond micro-benchmarks.
 *   4. Run `node scripts/build-docs-src.mjs` to compile `app/resources/help_bundle.json`.
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
export const defaultRepoRoot = path.resolve(__dirname, '..');

const EMOJI_RE = /\p{Extended_Pictographic}/u;
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

function readJson(filePath) {
  let raw;
  try {
    raw = fs.readFileSync(filePath, 'utf8');
  } catch (err) {
    throw new Error(`docs-src read failed for ${filePath}: ${err.message}`);
  }
  try {
    return JSON.parse(raw);
  } catch (err) {
    throw new Error(`docs-src invalid JSON in ${filePath}: ${err.message}`);
  }
}

function assert(condition, message) {
  if (!condition) {
    throw new Error(`docs-src validation failed: ${message}`);
  }
}

export function assertNoEmoji(value, contextPath) {
  if (typeof value === 'string') {
    assert(!EMOJI_RE.test(value), `emoji not allowed at ${contextPath}`);
    return;
  }
  if (Array.isArray(value)) {
    value.forEach((item, idx) => assertNoEmoji(item, `${contextPath}[${idx}]`));
    return;
  }
  if (value && typeof value === 'object') {
    for (const [k, v] of Object.entries(value)) {
      assertNoEmoji(v, `${contextPath}.${k}`);
    }
  }
}

export function compileHelpBundle({ repoRoot = defaultRepoRoot } = {}) {
  const docsSrcDir = path.join(repoRoot, 'docs-src');

  const provenance = readJson(path.join(repoRoot, 'app', 'resources', 'standards-2026-provenance.json'));
  const lmh25Doc = readJson(path.join(docsSrcDir, 'lmh25_fields.json'));
  const guides = readJson(path.join(docsSrcDir, 'guides.json'));
  const tours = readJson(path.join(docsSrcDir, 'tours.json'));
  const shortcuts = readJson(path.join(docsSrcDir, 'shortcuts.json'));
  const whatsNew = readJson(path.join(docsSrcDir, 'whats_new.json'));
  const dataUseAgreement = readJson(path.join(docsSrcDir, 'data_use_agreement.json'));

  const fields = lmh25Doc?.fields;
  const decisionKeys = lmh25Doc?.decisionKeys;

  assert(Array.isArray(fields) && fields.length >= 15, `expected >= 15 LMH25 fields, got ${fields?.length}`);
  assert(Array.isArray(decisionKeys) && decisionKeys.length === 3, `expected 3 decisionKeys, got ${decisionKeys?.length}`);
  assert(Array.isArray(guides) && guides.length >= 6, `expected >= 6 guides, got ${guides?.length}`);
  assert(Array.isArray(tours) && tours.length >= 4, `expected >= 4 tours, got ${tours?.length}`);
  assert(Array.isArray(shortcuts) && shortcuts.length >= 7, `expected >= 7 shortcuts, got ${shortcuts?.length}`);
  assert(Array.isArray(whatsNew) && whatsNew.length >= 1, 'whats_new.json must contain at least 1 entry');

  const guideMap = new Map();
  const guideSectionIds = new Map();
  guides.forEach((guide, gIdx) => {
    assert(guide && typeof guide === 'object', `guides[${gIdx}] must be an object`);
    assert(typeof guide.id === 'string' && guide.id.trim().length > 0, `guides[${gIdx}].id is required`);
    assert(!guideMap.has(guide.id), `duplicate guide id "${guide.id}"`);
    guideMap.set(guide.id, guide);

    const secIds = new Set();
    assert(Array.isArray(guide.sections) && guide.sections.length > 0, `guide "${guide.id}" must have sections`);
    guide.sections.forEach((sec, sIdx) => {
      assert(sec && typeof sec === 'object', `guide "${guide.id}" section[${sIdx}] must be an object`);
      assert(
        typeof sec.id === 'string' && /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(sec.id),
        `guide "${guide.id}" section[${sIdx}].id must be non-empty kebab-case, got "${sec.id}"`
      );
      assert(!secIds.has(sec.id), `duplicate section id "${sec.id}" in guide "${guide.id}"`);
      secIds.add(sec.id);
    });
    guideSectionIds.set(guide.id, secIds);
  });

  const tourMap = new Map();
  tours.forEach((tour, tIdx) => {
    assert(tour && typeof tour === 'object', `tours[${tIdx}] must be an object`);
    assert(typeof tour.id === 'string' && tour.id.trim().length > 0, `tours[${tIdx}].id is required`);
    assert(!tourMap.has(tour.id), `duplicate tour id "${tour.id}"`);
    assert(Array.isArray(tour.steps) && tour.steps.length > 0, `tour "${tour.id}" must have steps`);
    tourMap.set(tour.id, tour);
  });

  guides.forEach((guide) => {
    guide.sections.forEach((sec, sIdx) => {
      if (sec.tourTarget !== undefined) {
        assert(
          sec.tourTarget && typeof sec.tourTarget === 'object',
          `guide "${guide.id}" section "${sec.id}" (index ${sIdx}) tourTarget must be an object`
        );
        const targetTour = tourMap.get(sec.tourTarget.tourId);
        assert(
          targetTour,
          `guide "${guide.id}" section "${sec.id}" tourTarget references unknown tourId "${sec.tourTarget.tourId}"`
        );
        assert(
          Number.isInteger(sec.tourTarget.stepIndex) &&
            sec.tourTarget.stepIndex >= 0 &&
            sec.tourTarget.stepIndex < targetTour.steps.length,
          `guide "${guide.id}" section "${sec.id}" tourTarget.stepIndex ${sec.tourTarget.stepIndex} out of bounds for tour "${targetTour.id}"`
        );
      }
    });
  });

  tours.forEach((tour) => {
    tour.steps.forEach((step, sIdx) => {
      assert(step && typeof step === 'object', `tour "${tour.id}" step[${sIdx}] must be an object`);
      if (step.guideTarget !== undefined) {
        assert(
          step.guideTarget && typeof step.guideTarget === 'object',
          `tour "${tour.id}" step[${sIdx}].guideTarget must be an object`
        );
        assert(
          guideMap.has(step.guideTarget.guideId),
          `tour "${tour.id}" step[${sIdx}] guideTarget references unknown guideId "${step.guideTarget.guideId}"`
        );
        if (step.guideTarget.sectionId !== undefined) {
          assert(
            typeof step.guideTarget.sectionId === 'string' &&
              guideSectionIds.get(step.guideTarget.guideId).has(step.guideTarget.sectionId),
            `tour "${tour.id}" step[${sIdx}] guideTarget references unknown sectionId "${step.guideTarget.sectionId}" in guide "${step.guideTarget.guideId}"`
          );
        }
      }
    });
  });

  whatsNew.forEach((entry, idx) => {
    assert(entry && typeof entry === 'object', `whatsNew[${idx}] must be an object`);
    assert(typeof entry.version === 'string' && entry.version.trim().length > 0, `whatsNew[${idx}].version is required`);
    assert(typeof entry.date === 'string' && DATE_RE.test(entry.date), `whatsNew[${idx}].date must match YYYY-MM-DD`);
    assert(entry.channel === 'stable' || entry.channel === 'preview', `whatsNew[${idx}].channel must be 'stable' or 'preview'`);
    assert(
      Array.isArray(entry.highlights) &&
        entry.highlights.length > 0 &&
        entry.highlights.every((h) => typeof h === 'string' && h.trim().length > 0),
      `whatsNew[${idx}].highlights must be a non-empty array of strings`
    );
  });

  assert(
    dataUseAgreement &&
      typeof dataUseAgreement === 'object' &&
      Array.isArray(dataUseAgreement.clauses) &&
      dataUseAgreement.clauses.length === 9,
    `data_use_agreement.json must contain 9 clauses, got ${dataUseAgreement?.clauses?.length}`
  );

  const bundle = {
    schemaVersion: 1,
    productName: 'VPro',
    fullName: 'VENUS — Vegetation and Environment NexUS — Professional',
    organization: 'B.C. Ministry of Forests, Research Branch — Biogeoclimatic Ecosystem Classification (BEC) Program',
    lmh25Edition: 'LMH25 (2023)',
    provenance,
    fields,
    decisionKeys,
    guides,
    tours,
    shortcuts,
    whatsNew,
    dataUseAgreement,
  };

  assertNoEmoji(bundle, 'help_bundle');

  return {
    bundle,
    json: JSON.stringify(bundle, null, 2) + '\n',
    counts: {
      fields: fields.length,
      decisionKeys: decisionKeys.length,
      guides: guides.length,
      tours: tours.length,
    },
  };
}

export function buildDocsSrc({
  repoRoot = defaultRepoRoot,
  outBundlePath = path.join(repoRoot, 'app', 'resources', 'help_bundle.json'),
} = {}) {
  const result = compileHelpBundle({ repoRoot });
  fs.writeFileSync(outBundlePath, result.json, 'utf8');
  return result;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const { counts } = buildDocsSrc();
  console.log(
    `Compiled docs-src/ (${counts.fields} LMH25 fields, ${counts.decisionKeys} keys, ${counts.guides} guides, ${counts.tours} tours) -> app/resources/help_bundle.json`
  );
}
