<template>
  <!-- One Beszel system's history, drawn the way the metrics rail draws a
       host's: a label, a readout that follows the pointer, the window's
       average, and one pointer for the whole stack. -->
  <div data-beszel-charts>
    <p v-if="loading && !history" class="text-base-content/60 text-sm">{{ $t("beszel.loading") }}</p>
    <p v-else-if="failed" class="text-base-content/60 text-sm">{{ $t("beszel.history-failed") }}</p>
    <p v-else-if="!view" class="text-base-content/60 text-sm">{{ $t("beszel.history-empty") }}</p>

    <template v-else>
      <div class="grid gap-x-8 gap-y-6 lg:grid-cols-2" :class="{ 'opacity-60 transition-opacity': loading }">
        <section v-for="chart in charts" :key="chart.key" class="min-w-0" :data-chart="chart.key">
          <div class="mb-1 flex items-baseline justify-between gap-2">
            <span class="text-base-content/60 truncate text-xs font-semibold tracking-wide uppercase">
              {{ chart.label }}
            </span>
            <span class="shrink-0 truncate font-mono text-xs tabular-nums">
              <span class="font-semibold">{{ readout(chart).main }}</span>
              <span class="text-base-content/40">{{ readout(chart).aside }}</span>
            </span>
          </div>
          <p class="text-base-content/40 mb-1 truncate font-mono text-xs tabular-nums" data-summary>
            <span class="text-base-content/60 font-semibold">{{ chart.summary }}</span>
            <span v-if="chart.limit"> · {{ chart.limit }}</span>
          </p>
          <BarChart
            :key="`${window}-${chart.key}`"
            :chart-data="chart.data"
            :bar-class="chart.colorClass"
            :hover-index="hovered?.index ?? null"
            :max="chart.ceiling"
            class="h-20"
            @hover-value="(_: number, index: number, bars: number) => (hovered = { index, bars })"
            @hover-end="hovered = null"
          />
        </section>
      </div>

      <div dir="ltr" class="text-base-content/40 mt-4 flex justify-between font-mono text-xs tabular-nums" data-range>
        <span>{{ clock.format(new Date(view.from)) }}</span>
        <span>{{ clock.format(new Date(view.to)) }}</span>
      </div>
      <p class="text-base-content/40 mt-1 truncate font-mono text-xs tabular-nums" data-moment>
        <template v-if="hovered">{{ timeOf(hovered) }} · </template>
        {{ $t("cloud-rail.metrics-bucket", { duration: formatBucket(history?.step ?? 0) }) }}
      </p>
    </template>
  </div>
</template>

<script lang="ts" setup>
import { formatBucket, ioChart, levelChart, type Chart, type ChartContext } from "@/composable/cloud/metricCharts";
import { hoverSpan, spanMiddle, useMetricsClock, windowClock, type MetricsHover } from "@/composable/cloud/metricsTime";
import {
  beszelDiskName,
  fetchBeszelHistory,
  type BeszelHistory,
  type BeszelPoint,
  type BeszelWindow,
} from "@/composable/hosts/beszelHosts";
import { formatBytes } from "@/utils/format";

const { systemId, window } = defineProps<{ systemId: string; window: BeszelWindow }>();
const { t } = useI18n();

const history = ref<BeszelHistory>();
const loading = ref(false);
const failed = ref(false);

// Only the newest read may write: a quick run through the windows must not
// leave an older window's answer on screen.
let latest = 0;
async function load() {
  const request = ++latest;
  loading.value = true;
  failed.value = false;
  try {
    const answer = await fetchBeszelHistory(systemId, window);
    if (request !== latest) return;
    history.value = answer;
  } catch {
    if (request !== latest) return;
    failed.value = true;
    history.value = undefined;
  } finally {
    if (request === latest) loading.value = false;
  }
}
watch(() => [systemId, window], load, { immediate: true });

const hovered = ref<MetricsHover | null>(null);
watch(
  () => window,
  () => (hovered.value = null),
);

const view = computed(() => {
  const points = history.value?.points ?? [];
  // A young hub has a single 8h record for the 30d window: still a real sample.
  if (!points.length) return undefined;
  return { points, from: points[0].t, to: points.at(-1)!.t + (history.value?.step ?? 0) };
});

const pct = (v: number) => `${v.toFixed(1)}%`;
const bytes = (v: number) => formatBytes(v, { short: true, decimals: 1 });
const share = (used: number, total: number) => (total > 0 ? (used / total) * 100 : 0);
const hottest = (p: BeszelPoint) => Math.max(0, ...Object.values(p.temps ?? {}));
// The names a key ever took over the window, in the order they first showed up.
const namesOf = (points: BeszelPoint[], of: (p: BeszelPoint) => Record<string, unknown> | undefined) => [
  ...new Set(points.flatMap((p) => Object.keys(of(p) ?? {}))),
];

const charts = computed<Chart[]>(() => {
  if (!view.value || !history.value) return [];
  const points = view.value.points;
  const windowLabel = t(`beszel.window-${window}`);
  const ctx: ChartContext = { t, bucket: history.value.step, windowLabel };
  const last = points.at(-1)!;
  const out: (Chart | undefined)[] = [];

  out.push(
    levelChart(
      points,
      ctx,
      "cpu",
      t("label.cpu"),
      "text-primary",
      pct,
      (p) => p.cpu,
      (p) => p.cpuMax,
      // Already a share: drawn against 100, with no limit to repeat.
      { of: (p) => ({ percent: p.cpu, peakPercent: p.cpuMax }), label: "" },
    ),
  );
  out.push(
    levelChart(
      points,
      ctx,
      "memory",
      t("beszel.memory"),
      "text-secondary",
      bytes,
      (p) => p.memUsed,
      () => undefined,
      { of: (p) => ({ percent: share(p.memUsed, p.memTotal) }), label: bytes(last.memTotal) },
    ),
  );
  if (points.some((p) => p.swapTotal > 0)) {
    out.push(
      levelChart(
        points,
        ctx,
        "swap",
        t("beszel.swap"),
        "text-accent",
        bytes,
        (p) => p.swapUsed,
        () => undefined,
        { of: (p) => ({ percent: share(p.swapUsed, p.swapTotal) }), label: bytes(last.swapTotal) },
      ),
    );
  }
  // Every filesystem Beszel watches, the root first as the server sends it.
  for (const name of namesOf(points, (p) => p.disks)) {
    const total = Math.max(0, ...points.map((p) => p.disks?.[name]?.[1] ?? 0));
    out.push(
      levelChart(
        points,
        ctx,
        `disk-${name}`,
        `${t("label.disk")} ${beszelDiskName(name)}`,
        "text-warning",
        bytes,
        (p) => p.disks?.[name]?.[0] ?? 0,
        () => undefined,
        { of: (p) => ({ percent: share(p.disks?.[name]?.[0] ?? 0, p.disks?.[name]?.[1] ?? total) }), label: bytes(total) },
      ),
    );
  }
  out.push(
    ioChart(
      points,
      ctx,
      "disk-io",
      t("label.disk-io"),
      "text-base-content/60",
      (p) => p.diskRead,
      (p) => p.diskWrite,
      ["W ", "R "],
    ),
  );
  out.push(
    ioChart(
      points,
      ctx,
      "network",
      t("label.network"),
      "text-info",
      (p) => p.netRecv,
      (p) => p.netSent,
      ["↑", "↓"],
    ),
  );
  out.push(
    levelChart(
      points,
      ctx,
      "load",
      t("beszel.load-1m"),
      "text-base-content/60",
      (v) => v.toFixed(2),
      (p) => p.load[0],
      () => undefined,
    ),
  );
  if (points.some((p) => p.temps && Object.keys(p.temps).length)) {
    out.push(
      levelChart(
        points,
        ctx,
        "temp",
        t("beszel.temp-hottest"),
        "text-error",
        (v) => `${v.toFixed(0)}°C`,
        hottest,
        () => undefined,
        // Against 100°C, so a steady 50 reads as half way rather than a full wall.
        { of: (p) => ({ percent: Math.min(100, hottest(p)) }), label: "" },
      ),
    );
  }
  for (const name of namesOf(points, (p) => p.gpus)) {
    out.push(
      levelChart(
        points,
        ctx,
        `gpu-${name}`,
        `${t("beszel.gpu")} ${points.find((p) => p.gpus?.[name])?.gpus?.[name]?.name || name}`,
        "text-success",
        pct,
        (p) => p.gpus?.[name]?.usage ?? 0,
        () => undefined,
        { of: (p) => ({ percent: p.gpus?.[name]?.usage ?? 0 }), label: "" },
      ),
    );
  }
  return out.filter((c): c is Chart => c !== undefined);
});

const readout = (chart: Chart) =>
  hovered.value && view.value ? chart.at(hoverSpan(view.value.points.length, hovered.value)) : chart.rest;

const clock = useMetricsClock(() => windowClock(window));
function timeOf(hover: MetricsHover) {
  const points = view.value?.points ?? [];
  const ts = points[spanMiddle(hoverSpan(points.length, hover))]?.t;
  return ts === undefined ? "" : clock.value.format(new Date(ts));
}
</script>
