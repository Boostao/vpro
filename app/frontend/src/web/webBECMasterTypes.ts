export interface BECMasterCodedOption {
  code: string;
  label: string;
}

export interface BECMasterProjectOption {
  projectId: string;
  title?: string;
  plotCount?: number;
}

export interface BECMasterPublicationOption {
  id: string;
  title: string;
}

export interface BECMasterFilterOptions {
  contextId: string;
  project: string;
  totalPlots: number;
  regions: BECMasterCodedOption[];
  projects: BECMasterProjectOption[];
  projectIds: string[];
  publications: BECMasterPublicationOption[];
  hasPublicationLinks: boolean;
  zones: string[];
  subzonesByZone: Record<string, string[]>;
  minYear: number;
  maxYear: number;
  successionalStatuses: BECMasterCodedOption[];
  structuralStages: BECMasterCodedOption[];
  sitePlotQualities: BECMasterCodedOption[];
  vegPlotQualities: BECMasterCodedOption[];
  soilPlotQualities: BECMasterCodedOption[];
  locationAccuracies: BECMasterCodedOption[];
}

export type BECMasterSelectMode = 'all' | 'region' | 'project' | 'bbox' | 'polygon';

export type BECMasterLonLat = [number, number];

export interface BECMasterFilterRequest {
  mode: BECMasterSelectMode;
  regions?: string[];
  projectIds?: string[];
  publicationIds?: string[];
  nwLat?: number;
  nwLon?: number;
  seLat?: number;
  seLon?: number;
  polygon?: BECMasterLonLat[];
  polygons?: BECMasterLonLat[][];
  zones?: string[];
  subzones?: string[];
  minYear?: number;
  maxYear?: number;
  successionalStatuses?: string[];
  structuralStages?: string[];
  inPublicationsOnly?: boolean;
  sitePlotQualities?: string[];
  vegPlotQualities?: string[];
  soilPlotQualities?: string[];
  locationAccuracy?: string;
}

export interface BECMasterMapPoint {
  plotNumber: string;
  lat: number;
  lon: number;
  zone: string;
  subZone: string;
  siteSeries: string;
  projectId: string;
  region: string;
}

export interface BECMasterFilterResult {
  contextId: string;
  project: string;
  totalPlots: number;
  matchedCount: number;
  plotNumbers: string[];
  points: BECMasterMapPoint[];
}

export type BECMasterDownloadFormat = 'vpro64' | 'csv' | 'gpkg' | 'rds' | 'turboveg' | 'kml';

export interface BECMasterDownloadFormatOption {
  id: BECMasterDownloadFormat;
  label: string;
  extension: string;
  description: string;
}

export const BECMASTER_DOWNLOAD_FORMATS: readonly BECMasterDownloadFormatOption[] = Object.freeze([
  Object.freeze({
    id: 'vpro64',
    label: 'VPro64 SQLite (.db)',
    extension: '.db',
    description: 'Ready-to-open VPro project database containing the selected plots and tables.',
  }),
  Object.freeze({
    id: 'csv',
    label: 'CSVs (.zip)',
    extension: '.zip',
    description: 'Zipped CSV files for Environment, Vegetation, Soil, Admin, and Metadata tables.',
  }),
  Object.freeze({
    id: 'gpkg',
    label: 'GeoPackage (.gpkg)',
    extension: '.gpkg',
    description: 'BC Albers spatial GeoPackage with plot points and ecological attributes for GIS.',
  }),
  Object.freeze({
    id: 'rds',
    label: 'R Bundle (.rds)',
    extension: '.rds',
    description: 'Native R data bundle for direct analysis with the vpro R package.',
  }),
  Object.freeze({
    id: 'turboveg',
    label: 'TurboVeg 3 (.zip)',
    extension: '.zip',
    description: 'TurboVeg 3 interchange export for phytosociological software.',
  }),
  Object.freeze({
    id: 'kml',
    label: 'Google Earth (.kml)',
    extension: '.kml',
    description: 'KML placemarks for viewing selected plots in Google Earth.',
  }),
]);

export interface BECMasterDownloadRequest {
  contextId: string;
  format: BECMasterDownloadFormat;
  plotNumbers?: string[];
  filter?: BECMasterFilterRequest;
  crs?: string;
  includeAttributeTables?: boolean;
  turbovegFormat?: string;
}

export interface BECMasterDownloadResponse {
  downloadUrl: string;
  filename: string;
  format: string;
  plotCount: number;
  bytes: number;
}

export interface BECMasterBoundingBox {
  nwLat: number;
  nwLon: number;
  seLat: number;
  seLon: number;
}

export interface BECMasterFilterState {
  mode: BECMasterSelectMode;
  regions: string[];
  projectIds: string[];
  publicationIds: string[];
  nwLat: string;
  nwLon: string;
  seLat: string;
  seLon: string;
  polygons: BECMasterLonLat[][];
  zones: string[];
  subzones: string[];
  minYear: string;
  maxYear: string;
  successionalStatuses: string[];
  structuralStages: string[];
  inPublicationsOnly: boolean;
  sitePlotQualities: string[];
  vegPlotQualities: string[];
  soilPlotQualities: string[];
  locationAccuracy: string;
}

export type WebExplorerTabId = 'map' | 'datasheet' | 'reports' | 'analysis';

export interface WebExplorerUrlState {
  tab?: WebExplorerTabId;
  dataset?: string;
  su?: string;
  hierarchy?: string;
  plot?: string;
  filter?: Partial<BECMasterFilterState>;
}

export class BECMasterHttpError extends Error {
  readonly status: number;
  readonly isBusy: boolean;

  constructor(message: string, status: number, isBusy = false) {
    super(message);
    this.name = 'BECMasterHttpError';
    this.status = status;
    this.isBusy = isBusy;
  }
}
