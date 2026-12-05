import {
  PlotEntryService,
  type ListItem,
  type SoilSuggestion,
  type SpeciesItem,
} from '../../bindings/github.com/boostao/vpro/app';
import { formatError, ReadRequests } from '../shared/readRequests';
import {
  getCachedContextValue,
  getCachedGlobalCatalogue,
  getCachedSpeciesLists,
  peekContextValue,
  peekGlobalCatalogue,
  peekSpeciesLists,
} from './entryReferenceCache';
import { speciesForms, type SpeciesDrafts, type SpeciesLists } from './fs882FormChildren';
import { newVegetationFields } from './fs882FormHelpers';
import { executeSpeciesReferencesLoad, executeSuggestionLoad } from './fs882FormLoadSave';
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

  let referenceRequest = 0;
  let speciesRequest = 0;
  let speciesReferenceRequest = 0;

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

  let showSpeciesModal = $state(false);
  let speciesSearchQuery = $state('');
  let speciesSearchResults = $state<SpeciesItem[]>([]);
  let searchingSpecies = $state(false);

  async function loadReferenceLists() {
    const cachedM = peekGlobalCatalogue<ListItem>('listItems:MoistureRegime');
    const cachedN = peekGlobalCatalogue<ListItem>('listItems:NutrientRegime');
    const cachedMS = peekGlobalCatalogue<ListItem>('listItems:MesoSlopePosition');
    const cachedSS = peekGlobalCatalogue<ListItem>('listItems:SurfaceShape');
    if (cachedM && cachedN && cachedMS && cachedSS) {
      moistureList = cachedM;
      nutrientList = cachedN;
      mesoSlopeList = cachedMS;
      surfaceShapeList = cachedSS;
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
      moistureList = m ?? [];
      nutrientList = n ?? [];
      mesoSlopeList = ms ?? [];
      surfaceShapeList = ss ?? [];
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
    for (const r of [referenceReads, speciesReads, speciesReferenceReads]) r.cancelAll();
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
