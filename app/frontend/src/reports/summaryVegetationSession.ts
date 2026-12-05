import { evictMapEntriesByContext, registerContextDisposer } from '../shared/contextSessionRegistry';
import { formatError } from '../shared/readRequests';
import {
  summaryVegetationOptionError,
  type SummaryVegetationOwner,
  type SummaryVegetationPort,
  type SummaryVegetationPreview,
  type SummaryVegetationReferenceMode,
} from './summaryVegetationTypes';
import { validateSummaryVegetationAsync } from './summaryVegetationValidation';

export class SummaryVegetationSession {
  private average = 1;
  private display = 1;
  private showClass = 1;
  private groupAndOrder = 11;
  private error = '';
  private busy = false;
  private generation = 0;
  private preview: SummaryVegetationPreview | null = null;
  private listeners = new Set<() => void>();
  private owner: SummaryVegetationOwner;
  constructor(owner: SummaryVegetationOwner) {
    this.owner = Object.freeze({ ...owner });
  }
  subscribe(listener: () => void): () => void {
    this.listeners.add(listener);
    listener();
    return () => this.listeners.delete(listener);
  }
  private notify(): void {
    for (const listener of this.listeners) listener();
  }
  view() {
    return {
      average: this.average,
      display: this.display,
      showClass: this.showClass,
      groupAndOrder: this.groupAndOrder,
      error: this.error,
      busy: this.busy,
      draftError: summaryVegetationOptionError(this.average, this.display, this.showClass, this.groupAndOrder),
      preview: this.preview,
    };
  }
  edit(average: number, display: number, showClass = 0, groupAndOrder = 11): void {
    if (this.busy) throw new Error('Cancel the current Summary Vegetation read before changing its draft.');
    this.average = average;
    this.display = display;
    this.showClass = showClass;
    this.groupAndOrder = groupAndOrder;
    this.preview = null;
    this.error = '';
    this.generation++;
    this.notify();
  }
  cancel(port: SummaryVegetationPort): void {
    this.generation++;
    port.cancel();
    this.busy = false;
    this.notify();
  }
  private async validateResolvedPreview(
    value: unknown,
    port: SummaryVegetationPort,
    request: number,
    syncOptions: boolean
  ): Promise<void> {
    const raw = (value !== null && typeof value === 'object' ? value : {}) as Record<string, unknown>;
    const average = typeof raw.average === 'number' ? raw.average : this.average;
    const display = typeof raw.display === 'number' ? raw.display : this.display;
    const showClass = typeof raw.showClass === 'number' ? raw.showClass : this.showClass;
    const groupAndOrder = typeof raw.groupAndOrder === 'number' ? raw.groupAndOrder : this.groupAndOrder;
    const rawRef =
      raw.references && typeof raw.references === 'object' ? (raw.references as Record<string, unknown>) : null;
    const references: SummaryVegetationReferenceMode | undefined = rawRef
      ? { showCommon: Boolean(rawRef.showCommon), useGuideNames: Boolean(rawRef.useGuideNames) }
      : undefined;
    const constancy = typeof raw.constancy === 'boolean' ? raw.constancy : false;
    const unanimousCommon = typeof raw.unanimousCommon === 'boolean' ? raw.unanimousCommon : false;
    const optionError = summaryVegetationOptionError(average, display, showClass, groupAndOrder);
    if (optionError) throw new Error(optionError);
    const result = await validateSummaryVegetationAsync(
      value,
      this.owner,
      average,
      display,
      showClass,
      groupAndOrder,
      port,
      () => request === this.generation,
      references,
      constancy,
      unanimousCommon
    );
    if (request !== this.generation || result === null) return;
    if (syncOptions) {
      this.average = result.average;
      this.display = result.display;
      this.showClass = result.showClass ?? this.showClass;
      this.groupAndOrder = result.groupAndOrder ?? this.groupAndOrder;
    }
    this.preview = result;
  }
  async show(port: SummaryVegetationPort): Promise<void> {
    if (this.busy) throw new Error('Summary Vegetation preview is already running.');
    if (this.view().draftError) {
      this.error = this.view().draftError;
      this.notify();
      return;
    }
    const request = ++this.generation,
      average = this.average,
      display = this.display,
      showClass = this.showClass,
      groupAndOrder = this.groupAndOrder;
    this.busy = true;
    this.error = '';
    this.preview = null;
    this.notify();
    try {
      if (groupAndOrder === 11 && (display === 4 || display === 5) && !port.previewClass)
        throw new Error('Summary Vegetation class transport is unavailable.');
      if (groupAndOrder !== 11 && (display === 6 ? !port.previewGrouped : !port.previewGroupedDisplay))
        throw new Error('Summary Vegetation grouped transport is unavailable.');
      const value = await (groupAndOrder !== 11
        ? display === 6
          ? port.previewGrouped!(average, groupAndOrder)
          : port.previewGroupedDisplay!(average, groupAndOrder, display, display === 4 || display === 5 ? showClass : 0)
        : display === 4 || display === 5
          ? port.previewClass!(average, display, showClass)
          : port.preview(average, display));
      if (request !== this.generation) return;
      const result = await validateSummaryVegetationAsync(
        value,
        this.owner,
        average,
        display,
        showClass,
        groupAndOrder,
        port,
        () => request === this.generation
      );
      if (request !== this.generation || result === null) return;
      this.preview = result;
    } catch (cause) {
      if (request === this.generation)
        this.error = `Summary Vegetation unavailable; no data or settings saved: ${formatError(cause)}`;
    } finally {
      if (request === this.generation) {
        this.busy = false;
        this.notify();
      }
    }
  }
  async showConfigured(port: SummaryVegetationPort, requestJSON: string): Promise<void> {
    if (this.busy) throw new Error('Summary Vegetation preview is already running.');
    if (!port.previewConfigured) throw new Error('Summary Vegetation configured transport is unavailable.');
    const request = ++this.generation;
    this.busy = true;
    this.error = '';
    this.preview = null;
    this.notify();
    try {
      const value = await port.previewConfigured(requestJSON);
      if (request !== this.generation) return;
      await this.validateResolvedPreview(value, port, request, false);
    } catch (cause) {
      if (request === this.generation)
        this.error = `Summary Vegetation unavailable; no data or settings saved: ${formatError(cause)}`;
    } finally {
      if (request === this.generation) {
        this.busy = false;
        this.notify();
      }
    }
  }
  async showWithPreferences(port: SummaryVegetationPort): Promise<void> {
    if (this.busy) throw new Error('Summary Vegetation preview is already running.');
    if (!port.previewWithPreferences)
      throw new Error('Summary Vegetation preference preview transport is unavailable.');
    const request = ++this.generation;
    this.busy = true;
    this.error = '';
    this.preview = null;
    this.notify();
    try {
      const value = await port.previewWithPreferences();
      if (request !== this.generation) return;
      await this.validateResolvedPreview(value, port, request, true);
    } catch (cause) {
      if (request === this.generation)
        this.error = `Summary Vegetation unavailable; no data or settings saved: ${formatError(cause)}`;
    } finally {
      if (request === this.generation) {
        this.busy = false;
        this.notify();
      }
    }
  }
  async applyExternalPreview(value: unknown, port: SummaryVegetationPort): Promise<void> {
    const request = ++this.generation;
    port.cancel();
    this.busy = true;
    this.error = '';
    this.preview = null;
    this.notify();
    try {
      await this.validateResolvedPreview(value, port, request, false);
    } catch (cause) {
      if (request === this.generation)
        this.error = `Summary Vegetation unavailable; no data or settings saved: ${formatError(cause)}`;
    } finally {
      if (request === this.generation) {
        this.busy = false;
        this.notify();
      }
    }
  }
}

const sessions = new Map<string, SummaryVegetationSession>();
export function summaryVegetationSession(owner: SummaryVegetationOwner): SummaryVegetationSession {
  const key = JSON.stringify([owner.contextId, owner.project, owner.projectPath, owner.su, owner.suPath]);
  let session = sessions.get(key);
  if (!session) {
    session = new SummaryVegetationSession(owner);
    sessions.set(key, session);
  }
  return session;
}
registerContextDisposer((id) => {
  evictMapEntriesByContext(sessions, id, (k) => {
    try {
      return JSON.parse(k)[0] === id;
    } catch {
      return false;
    }
  });
});
