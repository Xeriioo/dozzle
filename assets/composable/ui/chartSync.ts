import type { InjectionKey, Ref } from "vue";

/**
 * The moment the pointer is on, shared by every chart under one provider, so
 * hovering one chart puts the crosshair on the same time in all of them.
 * owner is the chart under the pointer: only it shows the tooltip. pinned
 * keeps that tooltip open after a click, so the links in it can be reached.
 */
export type ChartSync = { time: Ref<number | null>; owner: Ref<string | null>; pinned: Ref<boolean> };

const KEY: InjectionKey<ChartSync> = Symbol("chart-sync");

function chartSyncState(): ChartSync {
  return { time: ref(null), owner: ref(null), pinned: ref(false) };
}

/** Called once by a page: the charts below it hover together. */
export function provideChartSync(): ChartSync {
  const sync = chartSyncState();
  provide(KEY, sync);
  return sync;
}

/** The page's shared hover, or one of the chart's own when nothing provides it. */
export function useChartSync(): ChartSync {
  return inject(KEY, null) ?? chartSyncState();
}
