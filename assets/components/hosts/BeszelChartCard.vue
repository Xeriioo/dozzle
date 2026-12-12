<template>
  <section
    class="border-base-content/15 bg-base-200/40 flex min-w-0 flex-col rounded-lg border p-4"
    :class="{ 'lg:col-span-2': chart.wide }"
    :data-chart="chart.key"
  >
    <header class="mb-3 flex items-start gap-3">
      <div class="min-w-0 flex-1">
        <h3 class="truncate text-sm font-semibold" :title="chart.title">{{ chart.title }}</h3>
        <p v-if="chart.description" class="text-base-content/60 truncate text-xs" :title="chart.description">{{ chart.description }}</p>
      </div>
      <label v-if="chart.many" class="input input-xs border-base-content/20 w-24 shrink-0 sm:w-36">
        <mdi:magnify class="size-3.5 opacity-60" />
        <input v-model="filter" type="search" :placeholder="$t('beszel.filter')" data-chart-filter />
      </label>
    </header>
    <TimeSeriesChart
      :times="chart.times"
      :series="chart.series"
      :domain="domain"
      :format="units.format"
      :tick-format="units.tick"
      :axis-time="axisTime"
      :point-time="pointTime"
      :kind="chart.kind"
      :stacked="chart.stacked"
      :max="chart.max"
      :step="step"
      :filter="filter"
      :legend="chart.legend"
      :total="chart.many"
      :total-label="$t('beszel.total')"
      :binary="chart.unit === 'bytes' || chart.unit === 'rate'"
      :label="chart.title"
      :height="chart.wide ? 200 : 170"
    >
      <template #label="{ series }">
        <router-link
          v-if="series.container && containerLink?.(series.container)"
          :to="containerLink(series.container)!"
          class="hover:text-primary underline-offset-2 hover:underline"
          data-container-link
        >
          {{ series.label }}
        </router-link>
        <template v-else>{{ series.label }}</template>
      </template>
    </TimeSeriesChart>
  </section>
</template>

<script lang="ts" setup>
import TimeSeriesChart from "@/components/ui/TimeSeriesChart.vue";
import { beszelFormat, type BeszelChart } from "@/composable/hosts/beszelCharts";
import type { RouteLocationRaw } from "vue-router";

const { chart } = defineProps<{
  chart: BeszelChart;
  domain: [number, number];
  step: number;
  axisTime: (t: number) => string;
  pointTime: (t: number) => string;
  /** Where a container's name leads: its logs in Dozzle, when Dozzle knows it. */
  containerLink?: (name: string) => RouteLocationRaw | undefined;
}>();

const filter = ref("");
const units = computed(() => beszelFormat(chart.unit));
</script>
