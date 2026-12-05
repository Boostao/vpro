import { registerContextDisposer } from '../shared/contextSessionRegistry';
import { formatError } from '../shared/readRequests';
import type { VegetationWorkbookOutcome } from '../../bindings/github.com/boostao/vpro/app';
import { workbookText } from './lifeformWorkbook';
import { summaryVegetationUnanimousCommonAvailable, type SummaryVegetationOwner } from './summaryVegetation';
import { PublicationSession } from '../shared/publicationSession';
import { validateEnvironmentWorkbookOutcome } from './environmentWorkbook';
import {
  optionsValue,
  sameSummaryWorkbookOptions,
  summaryWorkbookScopeOptions,
  validateSummaryVegetationWorkbookReview,
  type SummaryVegetationWorkbookOptions,
  type SummaryWorkbookCalculation,
  type ValidatedSummaryVegetationWorkbookReview,
} from './summaryVegetationWorkbookValidation';

type SummaryVegetationWorkbookExportRequest = {
  options: SummaryVegetationWorkbookOptions;
  approvalHash: string;
  destination: string;
  createdAt?: string;
};

interface SummaryWorkbookRead extends PromiseLike<unknown> {
  cancel?(): void;
}

interface SummaryWorkbookPort {
  review(contextId: string, options: SummaryVegetationWorkbookOptions): SummaryWorkbookRead;
  reviewFromPreferences?(contextId: string): SummaryWorkbookRead;
  validationYield(): PromiseLike<void>;
}

const ownerKey = (owner: SummaryVegetationOwner) =>
  JSON.stringify([owner.contextId, owner.project, owner.projectPath, owner.su, owner.suPath]);

export class SummaryVegetationWorkbookSession {
  private publication = new PublicationSession<VegetationWorkbookOutcome>('Summary inspection workbook');
  private listeners = new Set<() => void>();
  private generation = 0;
  private read: SummaryWorkbookRead | null = null;
  private state = {
    title: '',
    includeEnv: false,
    includeAncillary: false,
    createSummary: false,
    includeReferences: false,
    showCommon: false,
    useGuideNames: false,
    destination: '',
    draftError: '',
    error: '',
    reviewing: false,
    review: null as ValidatedSummaryVegetationWorkbookReview | null,
  };
  constructor(private readonly owner: SummaryVegetationOwner) {
    this.owner = Object.freeze(structuredClone(owner));
    this.publication.subscribe(() => {
      if (this.publication.view().busy) this.state.review = null;
      this.notify();
    });
  }
  view() {
    return { ...this.state, publication: this.publication.view() };
  }
  held(): boolean {
    const publication = this.publication.view();
    return this.state.reviewing || !!this.state.draftError || publication.busy || publication.blocked;
  }
  subscribe(listener: () => void): () => void {
    this.listeners.add(listener);
    listener();
    return () => this.listeners.delete(listener);
  }
  private notify() {
    for (const listener of this.listeners) listener();
  }
  private editable(): boolean {
    const publication = this.publication.view();
    return !this.state.reviewing && !publication.busy && !publication.blocked;
  }
  options(calculation: SummaryWorkbookCalculation): SummaryVegetationWorkbookOptions {
    const unanimousCommon =
      !calculation.constancy &&
      this.state.includeReferences &&
      summaryVegetationUnanimousCommonAvailable(
        calculation.groupAndOrder ?? 11,
        calculation.display,
        this.state.showCommon || this.state.useGuideNames
      );
    return optionsValue({
      average: calculation.average,
      display: calculation.display,
      showClass: calculation.showClass,
      ...(calculation.groupAndOrder !== undefined ? { groupAndOrder: calculation.groupAndOrder } : {}),
      ...(calculation.constancy !== undefined ? { constancy: calculation.constancy } : {}),
      ...(unanimousCommon ? { unanimousCommon: true } : {}),
      ...summaryWorkbookScopeOptions(calculation),
      title: this.state.title,
      includeEnv: this.state.includeEnv,
      ...(this.state.includeAncillary ? { ancillary: { createSummary: this.state.createSummary } } : {}),
      ...(calculation.constancy
        ? { references: { showCommon: false, useGuideNames: false } }
        : this.state.includeReferences
          ? {
              references: {
                showCommon: this.state.showCommon,
                useGuideNames: this.state.useGuideNames,
              },
            }
          : {}),
    });
  }
  syncPresentation(patch: {
    title?: string;
    includeEnv?: boolean;
    includeAncillary?: boolean;
    createSummary?: boolean;
    includeReferences?: boolean;
    showCommon?: boolean;
    useGuideNames?: boolean;
  }): void {
    if (!this.editable()) throw new Error('Wait for review or acknowledge the workbook publication before editing.');
    if (patch.title !== undefined) this.state.title = patch.title;
    if (patch.includeEnv !== undefined) this.state.includeEnv = patch.includeEnv;
    if (patch.includeAncillary !== undefined) {
      this.state.includeAncillary = patch.includeAncillary;
      if (!patch.includeAncillary) this.state.createSummary = false;
    }
    if (patch.createSummary !== undefined) {
      this.state.createSummary = patch.createSummary;
      if (patch.createSummary) this.state.includeAncillary = true;
    }
    if (patch.includeReferences !== undefined) this.state.includeReferences = patch.includeReferences;
    if (patch.showCommon !== undefined) this.state.showCommon = patch.showCommon;
    if (patch.useGuideNames !== undefined) {
      this.state.useGuideNames = patch.useGuideNames;
      if (patch.useGuideNames) this.state.showCommon = true;
    }
    if (this.state.showCommon || this.state.useGuideNames) this.state.includeReferences = true;
    this.state.review = null;
    this.state.error = '';
    this.validateDraft();
    this.notify();
  }
  edit(field: 'title' | 'destination', raw: string): void {
    if (!this.editable()) throw new Error('Wait for review or acknowledge the workbook publication before editing.');
    this.state[field] = raw;
    this.state.error = '';
    if (field === 'title') this.state.review = null;
    this.validateDraft();
    this.notify();
  }
  includeEnvironment(include: boolean): void {
    if (!this.editable()) throw new Error('Wait for review or acknowledge the workbook publication before editing.');
    this.state.includeEnv = include;
    this.state.review = null;
    this.state.error = '';
    this.notify();
  }
  includeAncillary(include: boolean): void {
    if (!this.editable()) throw new Error('Wait for review or acknowledge the workbook publication before editing.');
    this.state.includeAncillary = include;
    this.state.review = null;
    this.state.error = '';
    this.notify();
  }
  includeSummary(include: boolean): void {
    if (!this.editable()) throw new Error('Wait for review or acknowledge the workbook publication before editing.');
    if (!this.state.includeAncillary) throw new Error('Select source worksheets before selecting ReportSummary.');
    this.state.createSummary = include;
    this.state.review = null;
    this.state.error = '';
    this.notify();
  }
  selectReferences(field: 'include' | 'common' | 'guide', selected: boolean): void {
    if (!this.editable()) throw new Error('Wait for review or acknowledge the workbook publication before editing.');
    if (field !== 'include' && !this.state.includeReferences)
      throw new Error('Select effective source references before selecting common or guide names.');
    if (field === 'include') this.state.includeReferences = selected;
    else if (field === 'guide') {
      this.state.useGuideNames = selected;
      if (selected) this.state.showCommon = true;
    } else {
      if (!selected && this.state.useGuideNames)
        throw new Error('Guide names require common-name output; clear guide names first.');
      this.state.showCommon = selected;
    }
    this.state.review = null;
    this.state.error = '';
    this.notify();
  }
  private validateDraft() {
    this.state.draftError = !workbookText(this.state.title)
      ? 'Title requires valid literal workbook text of at most 32767 UTF-16 units.'
      : !workbookText(this.state.destination) ||
          (this.state.destination !== '' && !/\.xlsx$/i.test(this.state.destination))
        ? 'Destination requires an explicit literal .xlsx path; no trimming or replacement.'
        : '';
  }
  undoDraft(): void {
    if (!this.editable()) throw new Error('Wait for review or acknowledge the workbook publication before Undo.');
    Object.assign(this.state, {
      title: '',
      includeEnv: false,
      includeAncillary: false,
      createSummary: false,
      includeReferences: false,
      showCommon: false,
      useGuideNames: false,
      destination: '',
      draftError: '',
      error: '',
      review: null,
    });
    this.notify();
  }
  cancel(): void {
    if (!this.state.reviewing) return;
    this.generation++;
    this.read?.cancel?.();
    this.state.review = null;
    this.state.error = 'Workbook review cancelled; waiting for the prior read/validation to settle.';
    this.notify();
  }
  async review(calculation: SummaryWorkbookCalculation, port: SummaryWorkbookPort): Promise<boolean> {
    if (this.held()) throw new Error('Resolve workbook validation or wait for the prior operation before review.');
    const options = this.options(calculation),
      generation = ++this.generation;
    this.state.reviewing = true;
    this.state.review = null;
    this.state.error = '';
    this.notify();
    try {
      this.read = port.review(this.owner.contextId, options);
      const value = await this.read;
      if (generation !== this.generation) return false;
      const result = await validateSummaryVegetationWorkbookReview(
        value,
        this.owner,
        options,
        port.validationYield,
        () => generation === this.generation
      );
      if (generation !== this.generation || result === null) return false;
      this.state.review = result;
      return true;
    } catch (cause) {
      if (generation === this.generation)
        this.state.error = `Workbook review unavailable; no file published: ${formatError(cause)}`;
      return false;
    } finally {
      this.read = null;
      this.state.reviewing = false;
      this.notify();
    }
  }
  async reviewFromPreferences(port: SummaryWorkbookPort): Promise<ValidatedSummaryVegetationWorkbookReview | null> {
    if (this.held()) throw new Error('Resolve workbook validation or wait for the prior operation before review.');
    if (!port.reviewFromPreferences)
      throw new Error('Summary Vegetation workbook preference review transport is unavailable.');
    const generation = ++this.generation;
    this.state.reviewing = true;
    this.state.review = null;
    this.state.error = '';
    this.notify();
    try {
      this.read = port.reviewFromPreferences(this.owner.contextId);
      const value = await this.read;
      if (generation !== this.generation) return null;
      const rawOptions =
        value !== null && typeof value === 'object' ? (value as { options?: unknown }).options : undefined;
      const options = optionsValue(rawOptions);
      const result = await validateSummaryVegetationWorkbookReview(
        value,
        this.owner,
        options,
        port.validationYield,
        () => generation === this.generation
      );
      if (generation !== this.generation || result === null) return null;
      this.state.title = result.options.title;
      this.state.includeEnv = result.options.includeEnv;
      this.state.includeAncillary = !!result.options.ancillary;
      this.state.createSummary = !!result.options.ancillary?.createSummary;
      this.state.includeReferences = !!result.options.references;
      this.state.showCommon = !!result.options.references?.showCommon;
      this.state.useGuideNames = !!result.options.references?.useGuideNames;
      this.validateDraft();
      this.state.review = result;
      return result;
    } catch (cause) {
      if (generation === this.generation)
        this.state.error = `Workbook review unavailable; no file published: ${formatError(cause)}`;
      return null;
    } finally {
      this.read = null;
      this.state.reviewing = false;
      this.notify();
    }
  }
  async publish(
    calculation: SummaryWorkbookCalculation,
    port: (request: SummaryVegetationWorkbookExportRequest) => PromiseLike<VegetationWorkbookOutcome | null>
  ): Promise<void> {
    if (this.held())
      throw new Error('Resolve workbook validation or acknowledge the prior outcome before publication.');
    const review = this.state.review,
      options = this.options(calculation);
    if (!review || !sameSummaryWorkbookOptions(review.options, options))
      throw new Error('Review the current explicit workbook options before publication.');
    if (!this.state.destination) throw new Error('Choose an explicit literal .xlsx destination before publication.');
    await this.publication.publish(
      {
        options,
        approvalHash: review.approvalHash,
        destination: this.state.destination,
        ...(review.ancillary ? { createdAt: review.ancillary.createdAt } : {}),
      },
      this.state.destination,
      port,
      (value) => validateEnvironmentWorkbookOutcome(value, this.state.destination, review.workbookSHA256)
    );
  }
  acknowledge(): void {
    this.publication.acknowledge();
  }
}

const sessions = new Map<string, { key: string; session: SummaryVegetationWorkbookSession }>();
export function summaryVegetationWorkbookSession(owner: SummaryVegetationOwner): SummaryVegetationWorkbookSession {
  const key = ownerKey(owner),
    existing = sessions.get(owner.contextId);
  if (existing) {
    if (existing.key !== key)
      throw new Error('Summary inspection workbook draft/receipt belongs to different owned paths.');
    return existing.session;
  }
  const session = new SummaryVegetationWorkbookSession(owner);
  sessions.set(owner.contextId, { key, session });
  return session;
}
registerContextDisposer((id) => {
  sessions.delete(id);
});
