import {
  ClassificationService,
  PlotEntryService,
  type ListItem,
  type SoilSuggestion,
  type SpeciesItem,
} from '../../bindings/github.com/boostao/vpro/app';
import { formatError, ReadRequests } from '../shared/readRequests';
import type { BECSiteSeries, BECSubZone, BECZone } from './becEditor';
import {
  getCachedBECSiteSeries,
  getCachedBECSubZones,
  getCachedBECZones,
  getCachedContextValue,
  getCachedGlobalCatalogue,
  getCachedSpeciesLists,
  peekBECSiteSeries,
  peekBECSubZones,
  peekBECZones,
  peekContextValue,
  peekGlobalCatalogue,
  peekSpeciesLists,
} from './entryReferenceCache';
import { speciesForms, type SpeciesDrafts, type SpeciesLists } from './fs882FormChildren';
import { newVegetationFields } from './fs882FormHelpers';
import { executeSpeciesReferencesLoad, executeSuggestionLoad } from './fs882FormLoadSave';
import {
  isNullPlaceholder,
  listItemsToLibraryOptions,
  sanitizeListItems,
  type LibraryOption,
} from './libraryComboboxHelpers';
import type { FS882ChildWorkflowsDeps } from './fs882ChildWorkflowsApi';

export function createFS882ChildReferences(
  deps: FS882ChildWorkflowsDeps,
  bridge: {
    ordinarySoilUnavailable: string | null;
    childOperation: (op: () => Promise<void>) => Promise<boolean>;
    getSpeciesDrafts: () => SpeciesDrafts;
    setSpeciesDrafts: (d: SpeciesDrafts) => void;
  }
) {
  const { ordinarySoilUnavailable } = bridge;
  const referenceReads = new ReadRequests();
  const speciesReads = new ReadRequests();
  const speciesReferenceReads = new ReadRequests();
  const becReads = new ReadRequests();

  let referenceRequest = 0;
  let speciesRequest = 0;
  let speciesReferenceRequest = 0;
  let becRequest = 0;

  let soilSuggestions = $state.raw<SoilSuggestion[]>([]);
  let soilReferenceReady = $state(false);
  let soilReferenceBusy = $state(false);
  let soilReferenceError = $state<string | null>(null);

  let attributeSuggestions = $state.raw<SoilSuggestion[]>([]);
  let attributeReferenceReady = $state(false);
  let attributeReferenceBusy = $state(false);
  let attributeReferenceError = $state<string | null>(null);

  let speciesLists = $state.raw<SpeciesLists>({});
  let speciesReferenceReady = $state(false);
  let speciesReferenceBusy = $state(false);
  let speciesReferenceError = $state<string | null>(null);

  let moistureList = $state.raw<ListItem[]>([]);
  let nutrientList = $state.raw<ListItem[]>([]);
  let mesoSlopeList = $state.raw<ListItem[]>([]);
  let surfaceShapeList = $state.raw<ListItem[]>([]);
  let allLists = $state.raw<Record<string, ListItem[]>>({});
  let libraryOptionsCache = new Map<string, LibraryOption[]>();

  let becZoneOptions = $state.raw<LibraryOption[]>([]);
  let becSubZoneOptions = $state.raw<LibraryOption[]>([]);
  let becSiteSeriesOptions = $state.raw<LibraryOption[]>([]);
  let lastBecKey = '';

  let showSpeciesModal = $state(false);
  let speciesSearchQuery = $state('');
  let speciesSearchResults = $state<SpeciesItem[]>([]);
  let searchingSpecies = $state(false);

  function applyAllListsMap(map: Record<string, ListItem[]>) {
    const cleaned: Record<string, ListItem[]> = {};
    for (const [k, v] of Object.entries(map)) {
      cleaned[k] = sanitizeListItems(v);
    }
    allLists = cleaned;
    libraryOptionsCache = new Map();
    moistureList = cleaned.MoistureRegime ?? [];
    nutrientList = cleaned.NutrientRegime ?? [];
    mesoSlopeList = cleaned.MesoSlopePosition ?? [];
    surfaceShapeList = cleaned.SurfaceShape ?? [];
  }

  function getListOptions(listName: string): LibraryOption[] {
    const cached = libraryOptionsCache.get(listName);
    if (cached) return cached;
    const raw =
      allLists[listName] ??
      (listName === 'MoistureRegime'
        ? moistureList
        : listName === 'NutrientRegime'
          ? nutrientList
          : listName === 'MesoSlopePosition'
            ? mesoSlopeList
            : listName === 'SurfaceShape'
              ? surfaceShapeList
              : []);
    const converted = listItemsToLibraryOptions(raw);
    if (raw.length > 0) libraryOptionsCache.set(listName, converted);
    return converted;
  }

  function toZoneOptions(rows: readonly BECZone[]): LibraryOption[] {
    const out: LibraryOption[] = [];
    const seen = new Set<string>();
    for (const r of rows) {
      const code = r?.zone?.trim() ?? '';
      if (!code || isNullPlaceholder(code) || seen.has(code)) continue;
      seen.add(code);
      const rawDesc = r.description?.trim() ?? '';
      out.push({ code, description: rawDesc && !isNullPlaceholder(rawDesc) ? rawDesc : null });
    }
    return out;
  }

  function toSubZoneOptions(rows: readonly BECSubZone[]): LibraryOption[] {
    const out: LibraryOption[] = [];
    const seen = new Set<string>();
    for (const r of rows) {
      const code = r?.subZone?.trim() ?? '';
      if (!code || isNullPlaceholder(code) || seen.has(code)) continue;
      seen.add(code);
      const rawDesc = r.description?.trim() ?? '';
      out.push({ code, description: rawDesc && !isNullPlaceholder(rawDesc) ? rawDesc : null });
    }
    return out;
  }

  function toSiteSeriesOptions(rows: readonly BECSiteSeries[]): LibraryOption[] {
    const out: LibraryOption[] = [];
    const seen = new Set<string>();
    for (const r of rows) {
      if (r?.selectable === false) continue;
      const code = r?.siteSeries?.trim() ?? '';
      if (!code || isNullPlaceholder(code) || seen.has(code)) continue;
      seen.add(code);
      const rawDesc = r.description?.trim() ?? '';
      out.push({ code, description: rawDesc && !isNullPlaceholder(rawDesc) ? rawDesc : null });
    }
    return out;
  }

  async function ensureBecChoices(zone: string | null, subZone: string | null) {
    const normZone = zone?.trim() ? zone.trim() : null;
    const normSub = subZone?.trim() ? subZone.trim() : null;
    const key = `${normZone ?? ''}\u0000${normSub ?? ''}`;
    if (key === lastBecKey && becZoneOptions.length > 0) return;

    const listZonesFn = ClassificationService?.ListBECZones;
    const listSubZonesFn = ClassificationService?.ListBECSubZones;
    const listSeriesFn = ClassificationService?.ListBECSiteSeries;
    if (typeof listZonesFn !== 'function') return;

    const cachedZ = peekBECZones();
    const cachedSZ = peekBECSubZones(normZone);
    const cachedSS = peekBECSiteSeries(normZone, normSub);
    if (cachedZ && cachedSZ && cachedSS) {
      lastBecKey = key;
      becZoneOptions = toZoneOptions(cachedZ);
      becSubZoneOptions = toSubZoneOptions(cachedSZ);
      becSiteSeriesOptions = toSiteSeriesOptions(cachedSS);
      return;
    }

    becRequest += 1;
    const request = becRequest;
    becReads.cancelAll();
    try {
      const [zones, subZones, siteSeries] = await Promise.all([
        getCachedBECZones(() => becReads.track(listZonesFn()).then((r) => r ?? [])),
        typeof listSubZonesFn === 'function'
          ? getCachedBECSubZones(normZone, () => becReads.track(listSubZonesFn(normZone)).then((r) => r ?? []))
          : Promise.resolve<BECSubZone[]>([]),
        typeof listSeriesFn === 'function'
          ? getCachedBECSiteSeries(normZone, normSub, () =>
              becReads.track(listSeriesFn(normZone, normSub)).then((r) => r ?? [])
            )
          : Promise.resolve<BECSiteSeries[]>([]),
      ]);
      if (request !== becRequest) return;
      lastBecKey = key;
      becZoneOptions = toZoneOptions(zones ?? []);
      becSubZoneOptions = toSubZoneOptions(subZones ?? []);
      becSiteSeriesOptions = toSiteSeriesOptions(siteSeries ?? []);
    } catch {
      // Fall back silently to VLists Zone/SubZone and free-text entry
    }
  }

  async function loadReferenceLists() {
    if (typeof PlotEntryService?.GetAllLists === 'function') {
      const cachedAll = peekGlobalCatalogue<[string, ListItem[]]>('vlists:allLists');
      if (cachedAll) {
        applyAllListsMap(Object.fromEntries(cachedAll));
        return;
      }
      referenceRequest += 1;
      const request = referenceRequest;
      referenceReads.cancelAll();
      try {
        const entries = await getCachedGlobalCatalogue<[string, ListItem[]]>('vlists:allLists', async () => {
          const rawMap = await referenceReads.track(PlotEntryService.GetAllLists());
          if (!rawMap || typeof rawMap !== 'object') return [];
          return Object.entries(rawMap).map(([k, v]) => [k, Array.isArray(v) ? v : []] as [string, ListItem[]]);
        });
        if (request !== referenceRequest) return;
        applyAllListsMap(Object.fromEntries(entries ?? []));
        return;
      } catch (e) {
        if (request === referenceRequest) deps.setError(`Reference lists could not be loaded: ${formatError(e)}`);
        return;
      }
    }

    const cachedM = peekGlobalCatalogue<ListItem>('listItems:MoistureRegime');
    const cachedN = peekGlobalCatalogue<ListItem>('listItems:NutrientRegime');
    const cachedMS = peekGlobalCatalogue<ListItem>('listItems:MesoSlopePosition');
    const cachedSS = peekGlobalCatalogue<ListItem>('listItems:SurfaceShape');
    if (cachedM && cachedN && cachedMS && cachedSS) {
      applyAllListsMap({
        MoistureRegime: cachedM,
        NutrientRegime: cachedN,
        MesoSlopePosition: cachedMS,
        SurfaceShape: cachedSS,
      });
      return;
    }
    referenceRequest += 1;
    const request = referenceRequest;
    referenceReads.cancelAll();
    try {
      const [m, n, ms, ss] = await Promise.all([
        getCachedGlobalCatalogue<ListItem>(
          'listItems:MoistureRegime',
          () => referenceReads.track(PlotEntryService.GetListItems('MoistureRegime')) as Promise<ListItem[]>
        ),
        getCachedGlobalCatalogue<ListItem>(
          'listItems:NutrientRegime',
          () => referenceReads.track(PlotEntryService.GetListItems('NutrientRegime')) as Promise<ListItem[]>
        ),
        getCachedGlobalCatalogue<ListItem>(
          'listItems:MesoSlopePosition',
          () => referenceReads.track(PlotEntryService.GetListItems('MesoSlopePosition')) as Promise<ListItem[]>
        ),
        getCachedGlobalCatalogue<ListItem>(
          'listItems:SurfaceShape',
          () => referenceReads.track(PlotEntryService.GetListItems('SurfaceShape')) as Promise<ListItem[]>
        ),
      ]);
      if (request !== referenceRequest) return;
      applyAllListsMap({
        MoistureRegime: m ?? [],
        NutrientRegime: n ?? [],
        MesoSlopePosition: ms ?? [],
        SurfaceShape: ss ?? [],
      });
    } catch (e) {
      if (request === referenceRequest) deps.setError(`Reference lists could not be loaded: ${formatError(e)}`);
    }
  }

  async function searchSpecies() {
    speciesRequest += 1;
    const request = speciesRequest;
    speciesReads.cancelAll();
    if (!speciesSearchQuery.trim()) {
      speciesSearchResults = [];
      searchingSpecies = false;
      return;
    }
    searchingSpecies = true;
    try {
      const res = await speciesReads.track(PlotEntryService.SearchSpecies(speciesSearchQuery, 15));
      if (request !== speciesRequest) return;
      speciesSearchResults = res ?? [];
    } catch (e) {
      if (request === speciesRequest) deps.setError(`Species search failed: ${formatError(e)}`);
    } finally {
      if (request === speciesRequest) searchingSpecies = false;
    }
  }

  async function selectSpeciesToAdd(sp: SpeciesItem) {
    if (
      await bridge.childOperation(() =>
        deps.plotService.SaveVegRecord({
          ...newVegetationFields,
          id: 0,
          plotNumber: deps.getDraft().plotNumber,
          species: sp.code,
          layer: 'A',
          cover1: 0,
          totalA: 0,
        })
      )
    ) {
      showSpeciesModal = false;
      speciesSearchQuery = '';
      speciesSearchResults = [];
    }
  }

  function runSpeciesReferencesLoad(force: boolean) {
    return executeSpeciesReferencesLoad({
      enabled: true,
      busy: speciesReferenceBusy,
      forms: speciesForms,
      currentRequest: () => speciesReferenceRequest,
      fetchFormSpecies: (form) => speciesReferenceReads.track(deps.plotService.ListVegetationSpecies(form)),
      fetchSpeciesLists: () =>
        getCachedSpeciesLists(
          deps.contextId,
          (form) => speciesReferenceReads.track(deps.plotService.ListVegetationSpecies(form)),
          force
        ),
      getSpeciesDrafts: bridge.getSpeciesDrafts,
      setBusy: (b) => {
        speciesReferenceBusy = b;
      },
      setReady: (r) => {
        speciesReferenceReady = r;
      },
      setError: (e) => {
        speciesReferenceError = e;
      },
      setLists: (l) => {
        speciesLists = l;
      },
      setSpeciesDrafts: bridge.setSpeciesDrafts,
    });
  }

  function loadSpeciesReferences() {
    return runSpeciesReferencesLoad(speciesReferenceReady);
  }

  function ensureSpeciesReferencesLoaded() {
    if (speciesReferenceReady || speciesReferenceBusy) return Promise.resolve();
    const cached = peekSpeciesLists(deps.contextId);
    if (cached) {
      speciesLists = cached;
      speciesReferenceReady = true;
      speciesReferenceError = null;
      return Promise.resolve();
    }
    return runSpeciesReferencesLoad(false);
  }

  function runSoilSuggestionsLoad(force: boolean) {
    if (ordinarySoilUnavailable || soilReferenceBusy) return Promise.resolve();
    return executeSuggestionLoad({
      enabled: true,
      busy: soilReferenceBusy,
      missingMessage: 'Soil reference metadata was not returned.',
      unavailablePrefix: 'Soil reference suggestions unavailable',
      currentRequest: () => referenceRequest,
      fetchRows: () =>
        getCachedContextValue<SoilSuggestion[]>(
          deps.contextId,
          'soilSuggestions',
          async () => {
            const rows = await referenceReads.track(deps.plotService.ListSoilSuggestions());
            if (rows === null) throw new Error('Soil reference metadata was not returned.');
            return rows;
          },
          force
        ),
      setBusy: (b) => {
        soilReferenceBusy = b;
      },
      setReady: (r) => {
        soilReferenceReady = r;
      },
      setError: (e) => {
        soilReferenceError = e;
      },
      setSuggestions: (r) => {
        soilSuggestions = r;
      },
    });
  }

  function loadSoilSuggestions() {
    return runSoilSuggestionsLoad(soilReferenceReady);
  }

  function ensureSoilSuggestionsLoaded() {
    if (ordinarySoilUnavailable || soilReferenceReady || soilReferenceBusy) return Promise.resolve();
    const cached = peekContextValue<SoilSuggestion[]>(deps.contextId, 'soilSuggestions');
    if (cached) {
      soilSuggestions = cached;
      soilReferenceReady = true;
      soilReferenceError = null;
      return Promise.resolve();
    }
    return runSoilSuggestionsLoad(false);
  }

  function runAttributeSuggestionsLoad(force: boolean) {
    return executeSuggestionLoad({
      enabled: true,
      busy: attributeReferenceBusy,
      missingMessage: 'Vegetation attribute reference metadata was not returned.',
      unavailablePrefix: 'Vegetation attribute references unavailable',
      currentRequest: () => referenceRequest,
      fetchRows: () =>
        getCachedContextValue<SoilSuggestion[]>(
          deps.contextId,
          'attributeSuggestions',
          async () => {
            const rows = await referenceReads.track(deps.plotService.ListVegetationAttributeSuggestions());
            if (rows === null) throw new Error('Vegetation attribute reference metadata was not returned.');
            return rows;
          },
          force
        ),
      setBusy: (b) => {
        attributeReferenceBusy = b;
      },
      setReady: (r) => {
        attributeReferenceReady = r;
      },
      setError: (e) => {
        attributeReferenceError = e;
      },
      setSuggestions: (r) => {
        attributeSuggestions = r;
      },
    });
  }

  function loadAttributeSuggestions() {
    return runAttributeSuggestionsLoad(attributeReferenceReady);
  }

  function ensureAttributeSuggestionsLoaded() {
    if (attributeReferenceReady || attributeReferenceBusy) return Promise.resolve();
    const cached = peekContextValue<SoilSuggestion[]>(deps.contextId, 'attributeSuggestions');
    if (cached) {
      attributeSuggestions = cached;
      attributeReferenceReady = true;
      attributeReferenceError = null;
      return Promise.resolve();
    }
    return runAttributeSuggestionsLoad(false);
  }

  function resetForPlot() {
    showSpeciesModal = false;
    speciesSearchQuery = '';
    speciesSearchResults = [];
  }

  function disposeAll() {
    referenceRequest += 1;
    speciesRequest += 1;
    speciesReferenceRequest += 1;
    becRequest += 1;
    for (const r of [referenceReads, speciesReads, speciesReferenceReads, becReads]) r.cancelAll();
  }

  return {
    get lists() {
      return {
        moistureRegime: moistureList,
        nutrientRegime: nutrientList,
        mesoSlopePos: mesoSlopeList,
        surfaceShape: surfaceShapeList,
      };
    },
    get allLists() {
      return allLists;
    },
    get becZoneOptions() {
      return becZoneOptions.length > 0 ? becZoneOptions : getListOptions('Zone');
    },
    get becSubZoneOptions() {
      return becSubZoneOptions.length > 0 ? becSubZoneOptions : getListOptions('SubZone');
    },
    get becSiteSeriesOptions() {
      return becSiteSeriesOptions;
    },
    getListOptions,
    ensureBecChoices,
    get showSpeciesModal() {
      return showSpeciesModal;
    },
    set showSpeciesModal(v: boolean) {
      showSpeciesModal = v;
    },
    get speciesSearchQuery() {
      return speciesSearchQuery;
    },
    set speciesSearchQuery(v: string) {
      speciesSearchQuery = v;
    },
    get speciesSearchResults() {
      return speciesSearchResults;
    },
    get searchingSpecies() {
      return searchingSpecies;
    },
    get soilSuggestions() {
      return soilSuggestions;
    },
    get soilReferenceReady() {
      return soilReferenceReady;
    },
    set soilReferenceReady(v: boolean) {
      soilReferenceReady = v;
    },
    get soilReferenceBusy() {
      return soilReferenceBusy;
    },
    set soilReferenceBusy(v: boolean) {
      soilReferenceBusy = v;
    },
    get soilReferenceError() {
      return soilReferenceError;
    },
    get attributeSuggestions() {
      return attributeSuggestions;
    },
    get attributeReferenceReady() {
      return attributeReferenceReady;
    },
    get attributeReferenceBusy() {
      return attributeReferenceBusy;
    },
    set attributeReferenceBusy(v: boolean) {
      attributeReferenceBusy = v;
    },
    get attributeReferenceError() {
      return attributeReferenceError;
    },
    get speciesLists() {
      return speciesLists;
    },
    get speciesReferenceReady() {
      return speciesReferenceReady;
    },
    get speciesReferenceBusy() {
      return speciesReferenceBusy;
    },
    set speciesReferenceBusy(v: boolean) {
      speciesReferenceBusy = v;
    },
    get speciesReferenceError() {
      return speciesReferenceError;
    },
    loadReferenceLists,
    loadSpeciesReferences,
    ensureSpeciesReferencesLoaded,
    loadSoilSuggestions,
    ensureSoilSuggestionsLoaded,
    loadAttributeSuggestions,
    ensureAttributeSuggestionsLoaded,
    searchSpecies,
    selectSpeciesToAdd,
    resetForPlot,
    disposeAll,
  };
}

export type FS882ChildReferencesController = ReturnType<typeof createFS882ChildReferences>;
