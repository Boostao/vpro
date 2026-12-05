import type {
  LongVegetationOptions,
  LongVegetationPreview,
  ProjectMetadataCell,
} from '../../bindings/github.com/boostao/vpro/app';
import type {
  LongVegetationDiagnostic,
  LongVegetationPlot,
  LongVegetationQualityOccurrence,
  LongVegetationQualityReference,
  LongVegetationQualitySelection,
  LongVegetationReport,
  LongVegetationRow,
  LongVegetationSettings,
  LongVegetationUnit,
} from '../../bindings/github.com/boostao/vpro/app/internal/vegreport/models';
import type { EnvironmentReportName } from '../../bindings/github.com/boostao/vpro/app/internal/vprocore/models';
import { completeCell, exactSigned64 } from '../admin/projectMetadataRestore';
import { reportTitleError } from './longEnvironmentReport';
import { wellFormedUTF16 } from '../entry/qualityEditor';
import { validateReportUnitNames } from './reportUnitNames';
import {
  identityCell,
  validateNoneUnitSelection,
  validateQualitySelection,
  validateSelectedUnitSelection,
} from './longVegetationSelectionValidation';

type ValidatedVegetationRow = Omit<LongVegetationRow, 'plots'> & { plots: LongVegetationPlot[] };
type ValidatedVegetationUnit = Omit<LongVegetationUnit, 'membershipIds' | 'rows' | 'nameCandidates'> & {
  membershipIds: string[];
  rows: ValidatedVegetationRow[];
  nameCandidates: EnvironmentReportName[];
};
export type ValidatedLongVegetationPreview = Omit<LongVegetationPreview, 'report'> & {
  report: Omit<LongVegetationReport, 'units' | 'diagnostics' | 'quality'> & {
    units: ValidatedVegetationUnit[];
    diagnostics: LongVegetationDiagnostic[];
    quality:
      | (Omit<
          LongVegetationQualitySelection,
          'thresholdRowIds' | 'occurrences' | 'excludedMembershipIds' | 'references'
        > & {
          thresholdRowIds: string[][];
          occurrences: LongVegetationQualityOccurrence[];
          excludedMembershipIds: string[];
          references: LongVegetationQualityReference[];
        })
      | null;
  };
};

export function validateSettings(settings: LongVegetationSettings, selectedUnitsEnabled = false): void {
  if ((settings?.unitFields !== undefined || settings?.unitGrouping === 'selected-fields') && !selectedUnitsEnabled) {
    throw new Error(
      'Selected report unit field selection is unavailable in this build; no source2 consumer was inferred.'
    );
  }
  if (
    !settings ||
    typeof settings.title !== 'string' ||
    reportTitleError(settings.title) ||
    !['layer', 'none', 'lifeform', 'strata'].includes(settings.grouping) ||
    (settings.unitGrouping !== undefined && !['all-plots', 'selected-fields'].includes(settings.unitGrouping)) ||
    !['all-plots', 'observations'].includes(settings.average) ||
    !['species', 'presence'].includes(settings.order) ||
    typeof settings.constantSpeciesList !== 'boolean' ||
    typeof settings.showEnglishName !== 'boolean' ||
    typeof settings.showSpeciesCode !== 'boolean' ||
    (settings.showEnglishName && settings.showSpeciesCode) ||
    (settings.selectedField !== undefined &&
      (typeof settings.selectedField !== 'string' ||
        !settings.selectedField ||
        !wellFormedUTF16(settings.selectedField) ||
        settings.selectedField.includes('\0') ||
        settings.showEnglishName ||
        settings.showSpeciesCode)) ||
    typeof settings.presenceGreaterThan !== 'number' ||
    !Number.isFinite(settings.presenceGreaterThan) ||
    typeof settings.meanCoverGreaterThan !== 'number' ||
    !Number.isFinite(settings.meanCoverGreaterThan)
  ) {
    throw new Error('Long Vegetation settings are incomplete or unsupported; no defaults were inferred.');
  }
  if (settings.unitGrouping === 'selected-fields') {
    if (
      !Array.isArray(settings.unitFields) ||
      !settings.unitFields.length ||
      settings.unitFields.some((name) => typeof name !== 'string' || !/^[A-Za-z0-9_]+$/.test(name)) ||
      new Set(settings.unitFields.map((name) => name.toLowerCase())).size !== settings.unitFields.length
    ) {
      throw new Error('Selected report units require explicit distinct ordered physical field identifiers.');
    }
  } else if (settings.unitFields !== undefined) {
    throw new Error('Ordinary report units invented selected physical fields.');
  }
  if (settings.quality !== null) {
    const quality = settings.quality;
    if (
      !quality ||
      [quality.site, quality.veg, quality.soil].some(
        (criterion) =>
          !criterion ||
          typeof criterion.minimum !== 'string' ||
          !wellFormedUTF16(criterion.minimum) ||
          criterion.minimum.includes('\0') ||
          typeof criterion.includeNull !== 'boolean'
      )
    ) {
      throw new Error('Long Vegetation plot-quality criteria are incomplete; no defaults were inferred.');
    }
  }
}

function groupCell(cell: ProjectMetadataCell, grouping: string): boolean {
  if (grouping !== 'lifeform') return identityCell(cell);
  return (
    completeCell(cell) &&
    (cell.storage === 'null' ||
      (cell.storage === 'integer' &&
        typeof cell.integer === 'string' &&
        exactSigned64(cell.integer) &&
        BigInt(cell.integer) >= -32768n &&
        BigInt(cell.integer) <= 32767n))
  );
}

export function requireLongVegetationGrouping(
  settings: LongVegetationSettings,
  lifeformEnabled: boolean,
  strataEnabled = false,
  codeEnabled = false,
  selectedFieldEnabled = false,
  noneUnitsEnabled = false,
  selectedUnitsEnabled = false
): void {
  validateSettings(settings, selectedUnitsEnabled);
  if (settings.unitGrouping === 'all-plots' && !noneUnitsEnabled) {
    throw new Error(
      'Long Vegetation None report units are disabled in this build; retained LVUnitGroups=3 was not reset.'
    );
  }
  if (settings.grouping === 'lifeform' && !lifeformEnabled) {
    throw new Error('Long Vegetation Lifeform grouping is disabled in this build; retained LVGroupBy=3 was not reset.');
  }
  if (settings.grouping === 'strata' && !strataEnabled) {
    throw new Error('Long Vegetation Strata grouping is disabled in this build; retained LVGroupBy=2 was not reset.');
  }
  if (settings.showSpeciesCode && !codeEnabled) {
    throw new Error(
      'Long Vegetation species Code display is disabled in this build; retained LVShowEnglishName=2 was not reset.'
    );
  }
  if (settings.selectedField !== undefined && !selectedFieldEnabled) {
    throw new Error(
      'Long Vegetation selected field display is disabled in this build; retained LVShowEnglishName=4 was not reset.'
    );
  }
}

function selectedCell(cell: ProjectMetadataCell, kind: string | undefined): boolean {
  if (!completeCell(cell)) return false;
  if (cell.storage === 'null') return true;
  switch (kind) {
    case 'text':
      return cell.storage === 'text' && typeof cell.text === 'string' && !cell.text.includes('\0');
    case 'integer':
      return (
        cell.storage === 'integer' &&
        typeof cell.integer === 'string' &&
        exactSigned64(cell.integer) &&
        BigInt(cell.integer) >= -2147483648n &&
        BigInt(cell.integer) <= 2147483647n
      );
    case 'boolean':
      return cell.storage === 'integer' && (cell.integer === '-1' || cell.integer === '0');
    case 'real':
      return cell.storage === 'real' && typeof cell.real === 'number' && Number.isFinite(cell.real);
    default:
      return false;
  }
}

function finiteOrNull(value: number | null): boolean {
  return value === null || (typeof value === 'number' && Number.isFinite(value));
}

export function validateVegetationRows(
  unit: LongVegetationUnit,
  settings: LongVegetationSettings,
  selectedFieldType: string | undefined
): asserts unit is LongVegetationUnit & {
  rows: ValidatedVegetationRow[];
  nameCandidates: EnvironmentReportName[];
} {
  validateReportUnitNames(unit, unit.code.storage === 'null');
  if (!Array.isArray(unit.rows)) throw new Error('Long Vegetation unit rows are incomplete.');
  let columns: string[] | undefined;
  for (const row of unit.rows) {
    if (
      !row ||
      !groupCell(row.layer, settings.grouping) ||
      !identityCell(row.species) ||
      (settings.selectedField !== undefined
        ? ![row.englishName, row.matchedName].every((cell) => selectedCell(cell, selectedFieldType))
        : ![row.englishName, row.matchedName].every(identityCell)) ||
      !finiteOrNull(row.presence) ||
      !finiteOrNull(row.meanCover) ||
      (row.presence === null) !== (row.meanCover === null) ||
      !Array.isArray(row.plots) ||
      (!settings.showEnglishName &&
        !settings.showSpeciesCode &&
        settings.selectedField === undefined &&
        (row.englishName.storage !== 'null' || row.matchedName.storage !== 'null'))
    ) {
      throw new Error('Long Vegetation row lost typed grouping/identity, names or finite statistics.');
    }
    const plots = new Set<string>();
    for (const plot of row.plots) {
      if (
        !plot ||
        typeof plot.plotNumber !== 'string' ||
        !wellFormedUTF16(plot.plotNumber) ||
        plots.has(plot.plotNumber) ||
        !finiteOrNull(plot.cover) ||
        (row.presence === null && plot.cover !== null)
      ) {
        throw new Error('Long Vegetation pivot is incomplete, repeated or invents an absent observation.');
      }
      plots.add(plot.plotNumber);
    }
    const names = row.plots.map((plot) => plot.plotNumber);
    if (columns && (columns.length !== names.length || columns.some((name, index) => name !== names[index]))) {
      throw new Error('Long Vegetation pivot columns differ within the same unit.');
    }
    columns = names;
  }
}

export function validateLongVegetationOptions(
  value: LongVegetationOptions,
  contextId: string,
  project: string,
  projectPath: string,
  su: string,
  suPath: string,
  selectedUnitsEnabled = false
): LongVegetationOptions {
  if (
    !value ||
    !contextId ||
    !project ||
    !projectPath ||
    !su ||
    su === 'None' ||
    !suPath ||
    value.contextId !== contextId ||
    value.project !== project ||
    value.projectPath !== projectPath ||
    value.su !== su ||
    value.suPath !== suPath
  ) {
    throw new Error('Long Vegetation options belong to a different or incomplete selected-SU context.');
  }
  validateSettings(value.settings, selectedUnitsEnabled);
  return value;
}

export function validateLongVegetationPreview(
  value: LongVegetationPreview,
  contextId: string,
  project: string,
  projectPath: string,
  su: string,
  suPath: string,
  selectedUnitsEnabled = false
): ValidatedLongVegetationPreview {
  assertLongVegetationPreview(value, contextId, project, projectPath, su, suPath, selectedUnitsEnabled);
  return value;
}

function assertLongVegetationPreview(
  value: LongVegetationPreview,
  contextId: string,
  project: string,
  projectPath: string,
  su: string,
  suPath: string,
  selectedUnitsEnabled: boolean
): asserts value is ValidatedLongVegetationPreview {
  const report = value?.report;
  if (
    report?.sourceKind !== undefined ||
    report?.projectUnits !== undefined ||
    report?.excludedProjectUnitIndexes !== undefined ||
    report?.units?.some((unit) => unit?.projectUnitIndexes !== undefined)
  ) {
    throw new Error(
      'Whole-project report provenance is unavailable in this selected-list consumer; no physical SU identities were inferred.'
    );
  }
  if (
    !value ||
    !contextId ||
    !project ||
    !projectPath ||
    !su ||
    su === 'None' ||
    !suPath ||
    value.contextId !== contextId ||
    value.projectPath !== projectPath ||
    value.suPath !== suPath ||
    !report ||
    report.project !== project ||
    report.su !== su ||
    !Array.isArray(report.units) ||
    !Array.isArray(report.diagnostics)
  ) {
    throw new Error('Long Vegetation preview belongs to a different or incomplete selected-SU context.');
  }
  validateSettings(value.settings, selectedUnitsEnabled);
  if (report.selectedUnits !== undefined && !selectedUnitsEnabled) {
    throw new Error('Selected report unit derivation is unavailable in this build; no source2 consumer was inferred.');
  }
  if (report.title !== value.settings.title)
    throw new Error('Long Vegetation title differs from the settings used to calculate it.');
  if (
    value.settings.selectedField !== undefined
      ? !['text', 'integer', 'boolean', 'real'].includes(report.selectedFieldType ?? '')
      : report.selectedFieldType !== undefined
  ) {
    throw new Error('Long Vegetation selected field lost its explicit typed scalar provenance.');
  }
  const qualified = validateQualitySelection(value),
    qualityEnforced = value.settings.quality !== null;
  const noneCounts = validateNoneUnitSelection(value),
    noneUnits = value.settings.unitGrouping === 'all-plots';
  const selected = validateSelectedUnitSelection(value),
    selectedUnits = value.settings.unitGrouping === 'selected-fields';
  if (noneUnits && report.units.length > 1)
    throw new Error('None report units must retain only the literal All plots unit.');
  const units = new Set<string>(),
    memberships = new Set<string>();
  for (const unit of report.units) {
    if (
      !unit ||
      !identityCell(unit.code) ||
      !Number.isSafeInteger(unit.numPlots) ||
      unit.numPlots <= 0 ||
      !Array.isArray(unit.membershipIds) ||
      !unit.membershipIds.length ||
      (!qualityEnforced && !noneUnits && !selectedUnits && unit.membershipIds.length < unit.numPlots) ||
      !Array.isArray(unit.rows)
    ) {
      throw new Error('Long Vegetation unit lost typed identity or physical membership denominator.');
    }
    const identity = JSON.stringify([unit.code.storage, unit.code.text]);
    if (
      units.has(identity) ||
      (!qualityEnforced &&
        !noneUnits &&
        !selectedUnits &&
        unit.code.storage === 'text' &&
        unit.numPlots !== unit.membershipIds.length)
    ) {
      throw new Error('Long Vegetation unit is repeated or its named-unit denominator differs.');
    }
    units.add(identity);
    const unitMembers = new Set<string>();
    for (const id of unit.membershipIds) {
      if (!exactSigned64(id) || unitMembers.has(id) || (!selectedUnits && memberships.has(id)))
        throw new Error('Long Vegetation physical membership identity is missing or repeated.');
      unitMembers.add(id);
      memberships.add(id);
    }
    if (selectedUnits) {
      const derived = selected.units.get(identity);
      if (
        !derived ||
        unit.numPlots !== derived.count ||
        unitMembers.size !== derived.members.size ||
        unit.membershipIds.some((id) => !derived.members.has(id))
      ) {
        throw new Error(
          'Selected unit denominator differs from complete derived joins or unique original membership IDs.'
        );
      }
    } else if (noneUnits) {
      if (
        unit.code.storage !== 'text' ||
        unit.code.text !== 'All plots' ||
        unit.membershipIds.length !== noneCounts.size ||
        unit.membershipIds.some((id) => !noneCounts.has(id)) ||
        unit.numPlots !== report.noneUnits!.length
      ) {
        throw new Error('None unit denominator differs from its derived joins or original physical membership IDs.');
      }
    } else if (qualityEnforced) {
      let denominator = 0;
      for (const id of unit.membershipIds) {
        const source = qualified.get(id);
        if (!source || source.unit !== identity)
          throw new Error('Qualified unit changed or omitted a physical membership identity.');
        denominator += source.count;
      }
      if (denominator !== unit.numPlots)
        throw new Error('Qualified denominator differs from its physical reference occurrences.');
    }
    validateVegetationRows(unit, value.settings, report.selectedFieldType);
  }
  const qualityDiagnostics = new Set<string>();
  const noneDiagnostics = new Set<string>();
  const selectedDiagnostics = new Set<string>();
  const selectedExclusions = new Set<string>();
  for (const diagnostic of report.diagnostics) {
    if (
      !diagnostic ||
      ![
        'physical_membership_multiplicity',
        'missing_master_species',
        'master_species_multiplicity',
        'missing_layer_label',
        'layer_label_multiplicity',
        'excluded_unit_without_vegetation',
        'constant_list_name_fanout',
        'unit_name_missing',
        'unit_name_conflicting',
        'unit_name_unsupported_storage',
        'quality_reference_multiplicity',
        'none_unit_join_multiplicity',
        'selected_unit_join_multiplicity',
      ].includes(diagnostic.code) ||
      typeof diagnostic.identity !== 'string' ||
      !wellFormedUTF16(diagnostic.identity) ||
      !Number.isSafeInteger(diagnostic.count) ||
      diagnostic.count < 0 ||
      (diagnostic.count === 0 && diagnostic.code !== 'unit_name_missing')
    ) {
      throw new Error('Long Vegetation diagnostic lost its source identity or multiplicity count.');
    }
    if (
      diagnostic.code === 'quality_reference_multiplicity' &&
      (!qualityEnforced ||
        diagnostic.count <= 1 ||
        qualified.get(diagnostic.identity)?.count !== diagnostic.count ||
        qualityDiagnostics.has(diagnostic.identity))
    ) {
      throw new Error('Quality multiplicity diagnostic differs from original reference occurrences.');
    }
    if (diagnostic.code === 'quality_reference_multiplicity') qualityDiagnostics.add(diagnostic.identity);
    if (diagnostic.code === 'none_unit_join_multiplicity') {
      if (
        !noneUnits ||
        diagnostic.count <= 1 ||
        noneCounts.get(diagnostic.identity) !== diagnostic.count ||
        noneDiagnostics.has(diagnostic.identity)
      ) {
        throw new Error('None join multiplicity diagnostic differs from its derived occurrences.');
      }
      noneDiagnostics.add(diagnostic.identity);
    }
    if (diagnostic.code === 'selected_unit_join_multiplicity') {
      if (
        !selectedUnits ||
        diagnostic.count <= 1 ||
        selected.counts.get(diagnostic.identity) !== diagnostic.count ||
        selectedDiagnostics.has(diagnostic.identity)
      ) {
        throw new Error('Selected unit multiplicity diagnostic differs from its complete derived joins.');
      }
      selectedDiagnostics.add(diagnostic.identity);
    }
    if (selectedUnits && diagnostic.code === 'excluded_unit_without_vegetation') {
      const key =
        diagnostic.identity === 'null:'
          ? '["null",null]'
          : diagnostic.identity.startsWith('text:')
            ? JSON.stringify(['text', diagnostic.identity.slice(5)])
            : '';
      const entry = selected.units.get(key);
      if (
        !entry ||
        units.has(key) ||
        diagnostic.count !== entry.members.size ||
        selectedExclusions.has(key) ||
        (key === '["null",null]' && entry.count > 0)
      ) {
        throw new Error('Selected unit exclusion differs from complete derived unit evidence.');
      }
      selectedExclusions.add(key);
    }
  }
  for (const [id, source] of qualified) {
    if (source.count > 1 && !qualityDiagnostics.has(id)) {
      throw new Error('Qualified reference fanout lost its multiplicity diagnostic.');
    }
  }
  for (const [id, count] of noneCounts) {
    if (count > 1 && !noneDiagnostics.has(id))
      throw new Error('None join fanout lost its explicit multiplicity diagnostic.');
  }
  for (const [id, count] of selected.counts) {
    if (count > 1 && !selectedDiagnostics.has(id))
      throw new Error('Selected unit fanout lost its explicit multiplicity diagnostic.');
  }
  for (const key of selected.units.keys()) {
    if (!units.has(key) && !selectedExclusions.has(key))
      throw new Error('Selected report omitted a derived unit without source exclusion evidence.');
  }
}
