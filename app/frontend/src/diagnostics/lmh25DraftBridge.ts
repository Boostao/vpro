export interface LivePlotDiagnosticsSnapshot {
  header: Record<string, unknown>;
  humus: Record<string, unknown>[];
  mineral: Record<string, unknown>[];
}

type ProviderFn = () => LivePlotDiagnosticsSnapshot;

const providers = new Map<string, ProviderFn>();

function bridgeKey(contextId: string, plotNumber: string): string {
  return `${contextId}\u0000${plotNumber}`;
}

/**
 * Registers a lazy snapshot provider for an open FS882 plot so on-demand
 * "Review Plot" can evaluate the latest unsaved draft without cloning or
 * serializing on every keystroke.
 */
export function registerLivePlotDiagnosticsProvider(
  contextId: string,
  plotNumber: string,
  provider: ProviderFn
): () => void {
  if (!contextId || !plotNumber) return () => {};
  const key = bridgeKey(contextId, plotNumber);
  providers.set(key, provider);
  return () => {
    if (providers.get(key) === provider) {
      providers.delete(key);
    }
  };
}

export function readLivePlotDiagnosticsSnapshot(
  contextId: string,
  plotNumber: string
): LivePlotDiagnosticsSnapshot | null {
  if (!contextId || !plotNumber) return null;
  const fn = providers.get(bridgeKey(contextId, plotNumber));
  return fn ? fn() : null;
}
