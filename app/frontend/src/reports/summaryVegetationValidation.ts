import { lifeformText, lifeformShape, lifeformCell, lifeformRowID, type LifeformTextCell } from './lifeformSummary';
import {
  rejectSummaryVegetation as reject,
  summaryCompareCell as compareCell,
  summaryCompareGroup as compareGroup,
  summaryGroupCell,
  summaryLiteralCompare as literalCompare,
  summaryOrderCell,
  summaryVegetationClassText,
  summaryVegetationIds as ids,
  summaryVegetationOptionError,
  summaryVegetationReferenceGroupingAvailable,
  summaryVegetationUnanimousCommonAvailable,
  type SummaryVegetationOwner,
  type SummaryVegetationPort,
  type SummaryVegetationPreview,
  type SummaryVegetationReferenceMetadata,
  type SummaryVegetationReferenceMode,
  type SummaryVegetationRow,
  type SummaryVegetationUnit,
  type SummaryVegetationWitness,
} from './summaryVegetationTypes';

function* summaryVegetationValidation(
  value: unknown,
  owner: SummaryVegetationOwner,
  average: number,
  display: number,
  showClass = 0,
  groupAndOrder = 11,
  references?: SummaryVegetationReferenceMode,
  constancy = false,
  unanimousCommon = false
): Generator<void, SummaryVegetationPreview> {
  const classMode = display === 4 || display === 5;
  const grouped = groupAndOrder !== 11;
  const common = !!references && (references.showCommon || references.useGuideNames);
  const source = constancy
    ? 'literal-normal-su-constancy'
    : unanimousCommon
      ? 'literal-normal-su-unanimous-common'
      : references
        ? 'literal-normal-su-effective-references'
        : grouped
          ? 'literal-normal-su-grouped'
          : 'literal-normal-su-layer';
  const ordering = constancy
    ? 'literal-null-first-numeric-lifeform-species-raw-code'
    : unanimousCommon
      ? 'literal-null-first-group-species-unanimous-common'
      : common
        ? 'literal-null-first-layer-species-common'
        : grouped
          ? 'literal-null-first-group-species'
          : 'literal-null-first-layer-species';
  if (
    typeof constancy !== 'boolean' ||
    typeof unanimousCommon !== 'boolean' ||
    (constancy && unanimousCommon) ||
    (unanimousCommon && !summaryVegetationUnanimousCommonAvailable(groupAndOrder, display, common))
  )
    reject();
  if (
    references &&
    ((!unanimousCommon && !summaryVegetationReferenceGroupingAvailable(groupAndOrder, common)) ||
      !lifeformShape(references, ['showCommon', 'useGuideNames']) ||
      typeof references.showCommon !== 'boolean' ||
      typeof references.useGuideNames !== 'boolean')
  )
    reject();
  if (constancy && (groupAndOrder !== 13 || display !== 1 || !references || common)) reject();
  const optionalPreviewKeys = [
    'quality',
    'unitScope',
    'unitField',
    'hierarchyHeaderEnabled',
    'combineVariants',
    'lumpTable',
    'valueLimit',
    'goldstream',
    'appliedPreferences',
  ].filter((key) => value !== null && typeof value === 'object' && Object.hasOwn(value, key));
  const rawUnitScope =
    value && typeof value === 'object' && typeof (value as Record<string, unknown>).unitScope === 'string'
      ? ((value as Record<string, unknown>).unitScope as string)
      : 'su';
  const suAllowed =
    rawUnitScope === 'hierarchy' || rawUnitScope === 'none' || rawUnitScope === 'field'
      ? true
      : owner.su !== '' && owner.su !== 'None' && owner.su !== 'USysSuTableDynamic';
  if (
    summaryVegetationOptionError(average, display, showClass, groupAndOrder) ||
    !Object.values(owner).every(lifeformText) ||
    owner.contextId === '' ||
    owner.project === '' ||
    owner.projectPath === '' ||
    owner.suPath === '' ||
    !suAllowed ||
    !lifeformShape(value, [
      'contextId',
      'project',
      'projectPath',
      'su',
      'suPath',
      'average',
      'display',
      'source',
      'ordering',
      'memberships',
      'units',
      'columns',
      'rows',
      ...(classMode ? ['showClass'] : []),
      ...(grouped ? ['groupAndOrder', 'groupField', 'orderField'] : []),
      ...(references ? ['references'] : []),
      ...optionalPreviewKeys,
    ]) ||
    Object.entries(owner).some(([key, item]) => value[key] !== item) ||
    value.average !== average ||
    value.display !== display ||
    (classMode && value.showClass !== showClass) ||
    value.source !== source ||
    value.ordering !== ordering ||
    !Array.isArray(value.memberships) ||
    !Array.isArray(value.units) ||
    !Array.isArray(value.columns) ||
    !Array.isArray(value.rows)
  )
    reject();
  let referenceMetadata: SummaryVegetationReferenceMetadata | undefined;
  if (references) {
    const raw = value.references;
    if (
      !lifeformShape(raw, [
        'masterRows',
        'personalRows',
        'descriptionRows',
        'removedMasterRows',
        'derivedRows',
        'unionRows',
        'showCommon',
        'useGuideNames',
      ])
    )
      reject();
    const { masterRows, personalRows, descriptionRows, removedMasterRows, derivedRows, unionRows } = raw;
    const count = (item: unknown): item is number =>
      typeof item === 'number' && Number.isSafeInteger(item) && item >= 0;
    if (
      !count(masterRows) ||
      !count(personalRows) ||
      !count(descriptionRows) ||
      !count(removedMasterRows) ||
      !count(derivedRows) ||
      !count(unionRows) ||
      removedMasterRows > masterRows ||
      derivedRows > descriptionRows ||
      unionRows > masterRows - removedMasterRows + personalRows + derivedRows ||
      raw.showCommon !== common ||
      raw.useGuideNames !== references.useGuideNames
    )
      reject();
    referenceMetadata = {
      masterRows,
      personalRows,
      descriptionRows,
      removedMasterRows,
      derivedRows,
      unionRows,
      showCommon: common,
      useGuideNames: references.useGuideNames,
    };
  }
  const groupField = constancy
    ? { name: 'Lifeform', daoType: 4, size: 4 }
    : grouped
      ? {
          name: groupAndOrder === 12 ? 'Layer' : groupAndOrder === 13 ? 'LifeForm' : 'Group',
          daoType: groupAndOrder === 14 ? 9 : 10,
          size: groupAndOrder === 12 ? 1 : groupAndOrder === 13 ? 3 : 0,
        }
      : undefined;
  const orderField = grouped
    ? { name: 'Order', daoType: display === 6 ? 7 : 10, size: display === 6 ? 8 : 0 }
    : undefined;
  if (grouped) {
    const observedGroup = value.groupField,
      observedOrder = value.orderField;
    if (
      value.groupAndOrder !== groupAndOrder ||
      !lifeformShape(observedGroup, ['name', 'daoType', 'size']) ||
      !lifeformShape(observedOrder, ['name', 'daoType', 'size']) ||
      Object.entries(groupField!).some(([key, field]) => observedGroup[key] !== field) ||
      Object.entries(orderField!).some(([key, field]) => observedOrder[key] !== field)
    )
      reject();
  }
  const memberships: SummaryVegetationPreview['memberships'] = [],
    memberMap = new Map<string, SummaryVegetationPreview['memberships'][number]>();
  for (const item of value.memberships) {
    yield;
    if (
      !lifeformShape(item, ['rowId', 'plotNumber', 'siteUnit']) ||
      !lifeformRowID(item.rowId) ||
      memberMap.has(item.rowId) ||
      !lifeformCell(item.plotNumber) ||
      !lifeformCell(item.siteUnit)
    )
      reject();
    const member = { rowId: item.rowId, plotNumber: { ...item.plotNumber }, siteUnit: { ...item.siteUnit } };
    memberships.push(member);
    memberMap.set(member.rowId, member);
  }
  const units: SummaryVegetationUnit[] = [],
    unitMap = new Map<string, SummaryVegetationUnit>();
  for (const item of value.units) {
    yield;
    const unitKeys = [
      'code',
      'numPlots',
      'membershipIds',
      'rawVegRowIds',
      ...(item && typeof item === 'object' && Object.hasOwn(item, 'hierarchyHeader') ? ['hierarchyHeader'] : []),
    ];
    if (
      !lifeformShape(item, unitKeys) ||
      !lifeformText(item.code) ||
      (Object.hasOwn(item, 'hierarchyHeader') &&
        item.hierarchyHeader !== null &&
        typeof item.hierarchyHeader !== 'string') ||
      unitMap.has(item.code) ||
      typeof item.numPlots !== 'number' ||
      !Number.isInteger(item.numPlots) ||
      item.numPlots < 1 ||
      item.numPlots > 2147483647 ||
      !ids(item.membershipIds, true) ||
      !ids(item.rawVegRowIds, true)
    )
      reject();
    const membershipIds = item.membershipIds as string[];
    const rawVegRowIds = item.rawVegRowIds as string[];
    const members =
      rawUnitScope === 'su'
        ? memberships.filter((member) => member.siteUnit.text === item.code)
        : memberships.filter((member) => membershipIds.includes(member.rowId));
    if (
      members.length !== membershipIds.length ||
      members.some((member) => !membershipIds.includes(member.rowId)) ||
      members.filter((member) => member.plotNumber.storage === 'text').length !== item.numPlots
    )
      reject();
    const unit: SummaryVegetationUnit = {
      code: item.code,
      ...(Object.hasOwn(item, 'hierarchyHeader') ? { hierarchyHeader: item.hierarchyHeader as string | null } : {}),
      numPlots: item.numPlots,
      membershipIds: [...membershipIds],
      rawVegRowIds: [...rawVegRowIds],
    };
    units.push(unit);
    unitMap.set(unit.code, unit);
  }
  if (units.some((unit, i) => i > 0 && literalCompare(units[i - 1].code, unit.code) >= 0)) reject();
  const columns: string[] = [];
  for (const code of value.columns) {
    yield;
    if (
      !lifeformText(code) ||
      !unitMap.has(code) ||
      columns.includes(code) ||
      (columns.length > 0 && literalCompare(columns[columns.length - 1], code) >= 0)
    )
      reject();
    columns.push(code);
  }
  const rows: SummaryVegetationRow[] = [],
    stages = new Map<string, string>(),
    groups = new Set<string>();
  for (const item of value.rows) {
    yield;
    if (
      !lifeformShape(item, [
        'layer',
        'species',
        'order',
        'covers',
        'witnesses',
        ...(common ? ['commonName'] : []),
        ...(constancy ? ['rawSpecies'] : []),
      ]) ||
      !summaryGroupCell(item.layer, constancy, groupAndOrder === 12 ? 1 : 3) ||
      (groupAndOrder === 14 && item.layer.storage !== 'null') ||
      !lifeformCell(item.species, 255) ||
      !summaryOrderCell(item.order, grouped && display === 6) ||
      !Array.isArray(item.covers) ||
      item.covers.length !== columns.length ||
      !Array.isArray(item.witnesses) ||
      item.witnesses.length === 0 ||
      ((display === 2 || display === 6 || classMode) && item.order.storage === 'null')
    )
      reject();
    let commonName: LifeformTextCell | undefined;
    if (common) {
      if (!lifeformCell(item.commonName, 255) || (unanimousCommon && item.commonName.text === '')) reject();
      commonName = { ...item.commonName };
    }
    let rawSpecies: LifeformTextCell | undefined;
    if (constancy) {
      if (!lifeformCell(item.rawSpecies, 8)) reject();
      rawSpecies = { ...item.rawSpecies };
    }
    const key = JSON.stringify([
      item.layer.storage,
      constancy ? item.layer.integer : item.layer.text,
      item.species.storage,
      item.species.text,
      ...(commonName && !unanimousCommon ? [commonName.storage, commonName.text] : []),
      ...(rawSpecies ? [rawSpecies.storage, rawSpecies.text] : []),
    ]);
    if (groups.has(key)) reject();
    groups.add(key);
    const covers: LifeformTextCell[] = [];
    for (const cell of item.covers) {
      yield;
      if (
        !lifeformCell(cell) ||
        (cell.text !== null &&
          (classMode
            ? !summaryVegetationClassText(cell.text, display, showClass)
            : display === 6
              ? !/^\d+\.\d{2}$/.test(cell.text)
              : display === 1
                ? !/^\d+\.\d{2} - \d+\.\d{2}$/.test(cell.text)
                : display === 2
                  ? !/^(I|II|III|IV|V) - (\+|[1-9])$/.test(cell.text)
                  : !/^(I|II|III|IV|V|) - \d+\.\d{2}$/.test(cell.text)))
      )
        reject();
      covers.push({ ...cell });
    }
    const witnesses: SummaryVegetationWitness[] = [],
      occurrenceKeys = new Set<string>();
    for (const witness of item.witnesses) {
      yield;
      if (
        !lifeformShape(witness, [
          'stageRowId',
          'conversionLayerId',
          'membershipId',
          'unit',
          'layerMapId',
          'referenceOrigins',
          'rawVegRowIds',
          'cover',
        ]) ||
        !lifeformRowID(witness.stageRowId) ||
        typeof witness.conversionLayerId !== 'string' ||
        (grouped ? witness.conversionLayerId !== '' : !lifeformRowID(witness.conversionLayerId)) ||
        !lifeformRowID(witness.membershipId) ||
        !lifeformText(witness.unit) ||
        !columns.includes(witness.unit) ||
        typeof witness.layerMapId !== 'string' ||
        (witness.layerMapId !== '' && !lifeformRowID(witness.layerMapId)) ||
        !Array.isArray(witness.referenceOrigins) ||
        !ids(witness.rawVegRowIds, true) ||
        !lifeformShape(witness.cover, ['storage', 'text', 'integer', 'real', 'blobHex']) ||
        witness.cover.storage !== 'real' ||
        witness.cover.text !== null ||
        witness.cover.integer !== null ||
        witness.cover.blobHex !== null ||
        typeof witness.cover.real !== 'number' ||
        !Number.isFinite(witness.cover.real) ||
        Math.fround(witness.cover.real) !== witness.cover.real
      )
        reject();
      const member = memberMap.get(witness.membershipId),
        unit = unitMap.get(witness.unit);
      if (
        !member ||
        (rawUnitScope === 'su'
          ? member.siteUnit.text !== witness.unit
          : !unit?.membershipIds.includes(witness.membershipId)) ||
        member.plotNumber.text === null ||
        !unit ||
        witness.rawVegRowIds.some((id) => !unit.rawVegRowIds.includes(id))
      )
        reject();
      const origins: SummaryVegetationWitness['referenceOrigins'] = [],
        originKeys = new Set<string>();
      for (const origin of witness.referenceOrigins) {
        yield;
        if (
          !lifeformShape(origin, ['table', 'rowId']) ||
          !lifeformRowID(origin.rowId) ||
          (origin.table !== 'USysAllSpecs' &&
            origin.table !== 'USysUserSpp' &&
            (!references || origin.table !== 'USysSppAttributeDescription'))
        )
          reject();
        const key = JSON.stringify([origin.table, origin.rowId]);
        if (originKeys.has(key)) reject();
        originKeys.add(key);
        origins.push({ table: origin.table, rowId: origin.rowId });
      }
      const stageKey = JSON.stringify([
        member.plotNumber.text,
        witness.conversionLayerId,
        witness.layerMapId,
        witness.cover.real,
        witness.rawVegRowIds,
      ]);
      if (stages.has(witness.stageRowId) && stages.get(witness.stageRowId) !== stageKey) reject();
      stages.set(witness.stageRowId, stageKey);
      const occurrence = JSON.stringify([witness.stageRowId, witness.membershipId, [...originKeys].sort()]);
      if (occurrenceKeys.has(occurrence)) reject();
      occurrenceKeys.add(occurrence);
      witnesses.push({
        stageRowId: witness.stageRowId,
        conversionLayerId: witness.conversionLayerId,
        membershipId: witness.membershipId,
        unit: witness.unit,
        layerMapId: witness.layerMapId,
        referenceOrigins: origins,
        rawVegRowIds: [...witness.rawVegRowIds],
        cover: { storage: 'real', text: null, integer: null, blobHex: null, real: witness.cover.real },
      });
    }
    for (let i = 0; i < covers.length; i++) {
      if (covers[i].text !== null && !witnesses.some((witness) => witness.unit === columns[i])) reject();
    }
    const orders = covers
      .flatMap((cell) =>
        cell.text === null ? [] : [display === 1 || display === 3 ? cell.text.split(' - ')[0] : cell.text]
      )
      .filter((text) => text !== '');
    if (grouped && display === 6) {
      if (orders.length === 0 || item.order.real !== Math.max(...orders.map(Number))) reject();
    } else {
      orders.sort(literalCompare);
      if (item.order.text !== (orders.length ? orders[orders.length - 1] : null)) reject();
    }
    const row: SummaryVegetationRow = {
      layer: { ...item.layer },
      species: { ...item.species },
      ...(commonName ? { commonName } : {}),
      ...(rawSpecies ? { rawSpecies } : {}),
      order: { ...item.order },
      covers,
      witnesses,
    };
    if (rows.length) {
      const prior = rows[rows.length - 1];
      if (
        (compareGroup(prior.layer, row.layer, constancy) ||
          compareCell(prior.species, row.species) ||
          (common && !unanimousCommon ? compareCell(prior.commonName!, row.commonName!) : 0) ||
          (constancy ? compareCell(prior.rawSpecies!, row.rawSpecies!) : 0)) >= 0
      )
        reject();
    }
    rows.push(row);
  }
  const result: SummaryVegetationPreview = {
    ...owner,
    average,
    display,
    source,
    ordering,
    ...(referenceMetadata ? { references: referenceMetadata } : {}),
    ...(grouped ? { groupAndOrder, groupField, orderField } : {}),
    ...(classMode ? { showClass } : {}),
    ...(Object.hasOwn(value, 'quality') ? { quality: value.quality as SummaryVegetationPreview['quality'] } : {}),
    ...(Object.hasOwn(value, 'unitScope') ? { unitScope: value.unitScope as string } : {}),
    ...(Object.hasOwn(value, 'unitField') ? { unitField: value.unitField as string } : {}),
    ...(Object.hasOwn(value, 'hierarchyHeaderEnabled')
      ? { hierarchyHeaderEnabled: value.hierarchyHeaderEnabled as boolean }
      : {}),
    ...(Object.hasOwn(value, 'combineVariants') ? { combineVariants: value.combineVariants as boolean } : {}),
    ...(Object.hasOwn(value, 'lumpTable') ? { lumpTable: value.lumpTable as string } : {}),
    ...(Object.hasOwn(value, 'valueLimit') ? { valueLimit: value.valueLimit as number } : {}),
    ...(Object.hasOwn(value, 'goldstream')
      ? { goldstream: value.goldstream as SummaryVegetationPreview['goldstream'] }
      : {}),
    ...(Object.hasOwn(value, 'appliedPreferences')
      ? { appliedPreferences: value.appliedPreferences as SummaryVegetationPreview['appliedPreferences'] }
      : {}),
    memberships,
    units,
    columns,
    rows,
  };
  const pending: object[] = [result];
  while (pending.length) {
    yield;
    const current = pending.pop()!;
    for (const child of Object.values(current)) {
      if (child !== null && typeof child === 'object') pending.push(child);
    }
    Object.freeze(current);
  }
  return result;
}

export function validateSummaryVegetation(
  value: unknown,
  owner: SummaryVegetationOwner,
  average: number,
  display: number,
  showClass = 0,
  groupAndOrder = 11
): SummaryVegetationPreview {
  const validation = summaryVegetationValidation(value, owner, average, display, showClass, groupAndOrder);
  let step = validation.next();
  while (!step.done) step = validation.next();
  return step.value;
}

export async function validateSummaryVegetationAsync(
  value: unknown,
  owner: SummaryVegetationOwner,
  average: number,
  display: number,
  showClass: number,
  groupAndOrder: number,
  port: SummaryVegetationPort,
  current: () => boolean,
  references?: SummaryVegetationReferenceMode,
  constancy = false,
  unanimousCommon = false
): Promise<SummaryVegetationPreview | null> {
  const validation = summaryVegetationValidation(
    value,
    owner,
    average,
    display,
    showClass,
    groupAndOrder,
    references,
    constancy,
    unanimousCommon
  );
  let count = 0;
  for (;;) {
    if (!current()) return null;
    if (count++ % 256 === 0) {
      await (port.validationYield?.() ?? new Promise<void>((resolve) => setTimeout(resolve, 0)));
      if (!current()) return null;
    }
    const step = validation.next();
    if (step.done) return step.value;
  }
}
