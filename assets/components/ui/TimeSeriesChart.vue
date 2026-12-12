<template>
  <div class="flex min-w-0 flex-col gap-2">
    <!-- dir="ltr": time runs left to right in every language, and the pointer math assumes it.
         touch-pan-y keeps a vertical swipe scrolling the page while a sideways drag scrubs. -->
    <div
      ref="box"
      dir="ltr"
      class="relative min-w-0 touch-pan-y"
      :style="{ height: `${height}px` }"
      role="img"
      :aria-label="label"
      @pointermove="onMove"
      @pointerleave="onLeave"
      @click="onClick"
    >
      <!-- Out of flow so the svg's intrinsic size never props its column open (see BarChart). -->
      <svg class="absolute inset-0 size-full overflow-visible" :viewBox="`0 0 ${width} ${height}`" aria-hidden="true">
        <defs>
          <linearGradient v-for="s in drawn" :id="`${uid}-${s.index}`" :key="s.key" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" :style="{ stopColor: s.color, stopOpacity: 0.5 }" />
            <stop offset="100%" :style="{ stopColor: s.color, stopOpacity: 0.05 }" />
          </linearGradient>
        </defs>

        <g class="text-base-content/10" stroke="currentColor" stroke-dasharray="3 3">
          <line v-for="tick in yTicks" :key="tick" :x1="plot.left" :x2="plot.right" :y1="y(tick)" :y2="y(tick)" />
        </g>
        <g class="fill-base-content/50 font-mono text-[10px]">
          <text
            v-for="tick in yTicks"
            :key="`y${tick}`"
            :x="plot.left - 6"
            :y="y(tick)"
            text-anchor="end"
            dominant-baseline="middle"
          >
            {{ (tickFormat ?? format)(tick) }}
          </text>
          <text v-for="tick in xTicks" :key="`x${tick}`" :x="x(tick)" :y="height - 3" text-anchor="middle">
            {{ axisTime(tick) }}
          </text>
        </g>

        <g v-for="s in drawn" :key="s.key" :data-series="s.key">
          <path
            v-if="kind === 'area' && s.area"
            :d="s.area"
            stroke="none"
            :style="{ fill: stacked ? s.color : `url(#${uid}-${s.index})`, fillOpacity: stacked ? 0.4 : 1 }"
          />
          <path
            v-if="s.line"
            :d="s.line"
            fill="none"
            stroke-width="1.5"
            stroke-linejoin="round"
            :style="{ stroke: s.color }"
          />
          <circle v-for="(dot, i) in s.dots" :key="i" :cx="dot[0]" :cy="dot[1]" r="2" :style="{ fill: s.color }" />
        </g>

        <template v-if="hover">
          <line
            class="text-base-content/30"
            stroke="currentColor"
            :x1="hover.x"
            :x2="hover.x"
            :y1="plot.top"
            :y2="plot.bottom"
          />
          <circle
            v-for="dot in hover.dots"
            :key="dot.key"
            :cx="hover.x"
            :cy="dot.y"
            r="3"
            class="stroke-base-100"
            stroke-width="1.5"
            :style="{ fill: dot.color }"
          />
        </template>
      </svg>

      <div
        v-if="hover && tooltip"
        class="border-base-content/10 bg-base-200 absolute top-0 z-20 w-max max-w-72 rounded-box border px-3 py-2 text-xs shadow-lg"
        :class="sync.pinned.value ? 'pointer-events-auto' : 'pointer-events-none'"
        :style="tooltip.style"
        data-tooltip
        @click.stop
      >
        <p class="text-base-content/60 mb-1.5 font-mono">{{ pointTime(hover.time) }}</p>
        <ul class="space-y-1">
          <li v-for="row in tooltip.rows" :key="row.key" class="flex items-center gap-2">
            <span class="size-2 shrink-0 rounded-sm" :style="{ background: row.color }"></span>
            <span class="min-w-0 flex-1 truncate">
              <slot name="label" :series="row.series">{{ row.label }}</slot>
            </span>
            <span class="shrink-0 font-mono font-semibold tabular-nums">{{ format(row.value) }}</span>
            <span v-if="row.extra" class="text-base-content/40 shrink-0 font-mono tabular-nums">{{ row.extra }}</span>
          </li>
          <li v-if="tooltip.more" class="text-base-content/40 font-mono">+{{ tooltip.more }}</li>
        </ul>
        <p
          v-if="tooltip.total !== undefined"
          class="border-base-content/10 mt-1.5 flex justify-between gap-4 border-t pt-1.5 font-mono"
        >
          <span class="text-base-content/60">{{ totalLabel }}</span>
          <span class="font-semibold tabular-nums">{{ format(tooltip.total) }}</span>
        </p>
      </div>
    </div>

    <ul v-if="legend && visible.length > 1" class="flex flex-wrap gap-x-4 gap-y-1 px-1 text-xs" data-legend>
      <li v-for="s in visible" :key="s.key" class="flex min-w-0 items-center gap-1.5">
        <span class="size-2 shrink-0 rounded-sm" :style="{ background: s.color }"></span>
        <span class="text-base-content/70 truncate"><slot name="label" :series="s">{{ s.label }}</slot></span>
      </li>
    </ul>
  </div>
</template>

<script lang="ts" setup generic="S extends TimeSeries">
import { useChartSync } from "@/composable/ui/chartSync";
import {
  areaPath,
  linePath,
  nearestIndex,
  seriesRuns,
  stackValues,
  timeTicks,
  valueTicks,
  type Point,
  type TimeSeries,
} from "@/composable/ui/timeSeries";
import { onClickOutside, onKeyStroke, useElementSize } from "@vueuse/core";
import { useId } from "vue";

type Row = { key: string; label: string; color: string; series: S; value: number; extra?: string };

const {
  times,
  series,
  domain,
  format,
  tickFormat,
  axisTime,
  pointTime,
  kind = "area",
  stacked = false,
  max,
  step = 0,
  height = 160,
  filter = "",
  legend = false,
  total = false,
  totalLabel = "Total",
  binary = false,
  maxRows = 12,
  label = "",
} = defineProps<{
  times: number[];
  series: S[];
  /** The window drawn, [from, to] in ms: the whole window, not just where samples are. */
  domain: [number, number];
  format: (v: number) => string;
  tickFormat?: (v: number) => string;
  axisTime: (t: number) => string;
  pointTime: (t: number) => string;
  kind?: "area" | "line";
  stacked?: boolean;
  /** A fixed ceiling (a memory total); otherwise the next round value above the data. */
  max?: number;
  /** The sampling step in ms. A silence past three steps breaks the line. */
  step?: number;
  height?: number;
  filter?: string;
  legend?: boolean;
  total?: boolean;
  totalLabel?: string;
  /** Step the value axis on powers of 1024. */
  binary?: boolean;
  maxRows?: number;
  label?: string;
}>();

defineSlots<{ label(props: { series: S }): unknown }>();

const uid = useId();
const box = useTemplateRef<HTMLElement>("box");
const { width: boxWidth } = useElementSize(box);
const width = computed(() => Math.max(1, Math.round(boxWidth.value)));
const sync = useChartSync();

const visible = computed(() => {
  const n = filter.trim().toLowerCase();
  return n ? series.filter((s) => s.label.toLowerCase().includes(n)) : series;
});

// The tops the lines follow: the stacked totals when stacked, the values otherwise.
const tops = computed(() =>
  stacked ? stackValues(visible.value.map((s) => s.values)) : visible.value.map((s) => s.values),
);

// A tick whose label reads the same as the one below it (fractions of a byte on
// an idle disk) says nothing, so only the first of each label is kept.
const yTicks = computed(() => {
  const label = tickFormat ?? format;
  return rawTicks.value.filter((t, i, all) => i === 0 || label(t) !== label(all[i - 1]));
});
const rawTicks = computed(() => {
  let top = 0;
  for (const row of tops.value) for (const v of row) if (v !== null && v > top) top = v;
  if (max !== undefined && max > 0) {
    // A round tick just under the ceiling would print over its label.
    const ticks = valueTicks(max, 4, binary).filter((t) => t === max || t <= max * 0.9);
    return ticks.at(-1) === max ? ticks : [...ticks, max];
  }
  return valueTicks(top, 4, binary);
});
const yTop = computed(() => yTicks.value.at(-1) || 1);

// Room on the left for the widest value label, at the 10px mono the axis uses.
const plot = computed(() => {
  const longest = Math.max(...yTicks.value.map((t) => (tickFormat ?? format)(t).length));
  const left = Math.ceil(longest * 6.2) + 10;
  return { left, right: Math.max(left + 1, width.value - 6), top: 8, bottom: height - 18 };
});

const x = (t: number) => {
  const [from, to] = domain;
  const p = plot.value;
  return p.left + ((t - from) / Math.max(1, to - from)) * (p.right - p.left);
};
const y = (v: number) => {
  const p = plot.value;
  return p.bottom - (Math.min(v, yTop.value) / yTop.value) * (p.bottom - p.top);
};

const xTicks = computed(() => {
  const count = Math.max(2, Math.floor((plot.value.right - plot.value.left) / 90));
  // Clear of the edges, where a centered label would hang off the chart.
  const pad = ((domain[1] - domain[0]) * 20) / Math.max(1, plot.value.right - plot.value.left);
  return timeTicks(domain[0] + pad, domain[1] - pad, count);
});

const maxGap = computed(() => (step > 0 ? step * 3 : 0));

const drawn = computed(() =>
  visible.value.map((s, index) => {
    const top = tops.value[index];
    const below = stacked && index > 0 ? tops.value[index - 1] : undefined;
    const parts = seriesRuns(times, (i) => top[i] !== null && top[i] !== undefined, maxGap.value);
    const lines: string[] = [];
    const areas: string[] = [];
    const dots: Point[] = [];
    for (const run of parts) {
      const upper: Point[] = run.map((i) => [x(times[i]), y(top[i]!)]);
      if (upper.length === 1) {
        dots.push(upper[0]);
        continue;
      }
      lines.push(linePath(upper));
      const lower: Point[] = run.map((i) => [x(times[i]), y(below?.[i] ?? 0)]);
      areas.push(areaPath(upper, lower));
    }
    return { key: s.key, index, color: s.color, line: lines.join(""), area: areas.join(""), dots };
  }),
);

const hover = computed(() => {
  const time = sync.time.value;
  if (time === null || time < domain[0] || time > domain[1]) return undefined;
  const i = nearestIndex(times, time);
  if (i < 0) return undefined;
  if (maxGap.value > 0 && Math.abs(times[i] - time) > maxGap.value) return undefined;
  const dots = visible.value
    .map((s, k) => ({ key: s.key, color: s.color, top: tops.value[k][i] }))
    .filter((d): d is { key: string; color: string; top: number } => d.top !== null && d.top !== undefined)
    .map((d) => ({ key: d.key, color: d.color, y: y(d.top) }));
  return { index: i, time: times[i], x: x(times[i]), dots };
});

const tooltip = computed(() => {
  const h = hover.value;
  if (!h || sync.owner.value !== uid) return undefined;
  const rows: Row[] = [];
  for (const s of visible.value) {
    const value = s.values[h.index];
    if (value === null || value === undefined) continue;
    rows.push({ key: s.key, label: s.label, color: s.color, series: s, value, extra: s.extra?.[h.index] });
  }
  // A stack reads top down, biggest first, the way the eye meets it.
  if (stacked) rows.sort((a, b) => b.value - a.value);
  const shown = rows.slice(0, maxRows);
  const sum = total ? rows.reduce((acc, r) => acc + r.value, 0) : undefined;
  const right = h.x > width.value / 2;
  const style = right ? { right: `${width.value - h.x + 12}px` } : { left: `${h.x + 12}px` };
  return { rows: shown, more: rows.length - shown.length, total: sum, style };
});

function timeAt(event: MouseEvent) {
  const rect = box.value?.getBoundingClientRect();
  if (!rect) return null;
  const p = plot.value;
  const px = Math.min(p.right, Math.max(p.left, event.clientX - rect.left));
  return domain[0] + ((px - p.left) / Math.max(1, p.right - p.left)) * (domain[1] - domain[0]);
}

function onMove(event: PointerEvent) {
  if (sync.pinned.value) return;
  sync.time.value = timeAt(event);
  sync.owner.value = uid;
}

function release() {
  sync.pinned.value = false;
  sync.time.value = null;
  sync.owner.value = null;
}

function onLeave() {
  if (!sync.pinned.value && sync.owner.value === uid) release();
}

// A click holds the tooltip still so its links can be reached; a second click,
// a click elsewhere or Escape lets it go.
function onClick(event: MouseEvent) {
  if (sync.pinned.value && sync.owner.value === uid) {
    release();
    return;
  }
  sync.time.value = timeAt(event);
  sync.owner.value = uid;
  sync.pinned.value = true;
}
onClickOutside(box, () => {
  if (sync.pinned.value && sync.owner.value === uid) release();
});
onKeyStroke("Escape", () => {
  if (sync.pinned.value && sync.owner.value === uid) release();
});
</script>
