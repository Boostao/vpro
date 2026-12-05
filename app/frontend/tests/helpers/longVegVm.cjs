function attachLongVegTitleStatsVm(context) {
  context.latestReq = context.latestReq ?? 0;
  if (!context.holds) {
    context.holds = {
      get busy() { return Boolean(context.busy); },
      get operationHeld() { return Boolean(context.operationHeld); },
      get workbookBarrier() { return Boolean(context.workbookBarrier); },
      get preferenceBarrier() { return Boolean(context.preferenceBarrier); },
      get unitBarrier() { return Boolean(context.unitBarrier); },
      get unitMutationHeld() { return Boolean(context.unitMutationHeld); },
      get titleBarrier() { return Boolean(context.titleBarrier); },
      get statisticsBarrier() { return Boolean(context.statisticsBarrier); },
      get peerPreferenceBarriers() {
        return Boolean(
          context.peerPreferenceBarriers ||
            context.switchBarrier ||
            context.thresholdBarrier ||
            context.groupBarrier ||
            context.qualityNullBarrier ||
            context.qualityMinimumBarrier ||
            context.namingBarrier ||
            context.selectedFieldBarrier ||
            context.enforcementBarrier
        );
      },
      get peerMutationHeld() { return Boolean(context.peerMutationHeld); },
      get acknowledgePeerHeld() { return Boolean(context.acknowledgePeerHeld); },
    };
  }
  if (!context.cb) {
    context.cb = {
      get reads() { return context.reads; },
      onBeginRead() {
        context.actions?.cancel?.();
        context.busy = true;
        context.reportBusy?.();
        return context.generation;
      },
      onEndRead(req) {
        if (req === context.generation) {
          context.busy = false;
          context.reportBusy?.();
        }
      },
      onCancelParent() {
        context.actions?.cancel?.();
        return context.generation;
      },
      onSyncPreferenceToast() {},
      onSyncStatisticsToast() {},
      onError(title, msg) {
        context.error = msg;
        context.notifications?.error?.(title, msg, { category: 'reports', source: 'Long Vegetation' });
      },
    };
  }
}

module.exports = {
  attachLongVegTitleStatsVm,
};
