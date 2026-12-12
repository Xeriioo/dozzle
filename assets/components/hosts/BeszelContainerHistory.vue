<template>
  <!--
    The container's history as Beszel recorded it on its machine, drawn like the
    machine page draws it. Beszel knows containers by name, so a redeployed
    container keeps one history across its ids.
  -->
  <div class="h-full [scrollbar-gutter:stable] overflow-y-auto p-4" data-beszel-container-history>
    <div class="mb-4 flex items-center gap-2">
      <span class="truncate font-mono text-sm font-semibold">{{ container.name }}</span>
      <BeszelMachineLink :host-id="container.host" />
      <div role="tablist" class="tabs tabs-box tabs-xs ms-auto shrink-0">
        <button
          v-for="option in BESZEL_WINDOWS"
          :key="option"
          role="tab"
          class="tab"
          :class="{ 'tab-active': window === option }"
          @click="window = option"
        >
          {{ $t(`beszel.window-${option}`) }}
        </button>
      </div>
    </div>

    <p v-if="loading && !history" class="text-base-content/60 text-sm">{{ $t("beszel.loading") }}</p>
    <p v-else-if="failed" class="text-base-content/60 text-sm">{{ $t("beszel.history-failed") }}</p>
    <p v-else-if="!charts.length" class="text-base-content/60 text-sm">{{ $t("beszel.container-history-empty") }}</p>
    <div v-else class="flex flex-col gap-4" :class="{ 'opacity-60 transition-opacity': loading }">
      <BeszelChartCard
        v-for="chart in charts"
        :key="chart.key"
        :chart="chart"
        :domain="domain"
        :step="history?.step ?? 0"
        :axis-time="axisTime"
        :point-time="pointTime"
      />
    </div>
  </div>
</template>

<script lang="ts" setup>
import BeszelChartCard from "@/components/hosts/BeszelChartCard.vue";
import BeszelMachineLink from "@/components/hosts/BeszelMachineLink.vue";
import { useMetricsClock } from "@/composable/cloud/metricsTime";
import { containerCharts } from "@/composable/hosts/beszelCharts";
import {
  BESZEL_WINDOWS,
  fetchBeszelHistory,
  type BeszelHistory,
  type BeszelSystem,
  type BeszelWindow,
} from "@/composable/hosts/beszelHosts";
import { provideChartSync } from "@/composable/ui/chartSync";
import type { Container } from "@/models/Container";

const { container, machine } = defineProps<{ container: Container; machine: BeszelSystem }>();
const { t } = useI18n();
provideChartSync();

// A day, as the Cloud rail opens on: the live chart already covers the last minutes.
const window = ref<BeszelWindow>("24h");
const history = ref<BeszelHistory>();
const loading = ref(false);
const failed = ref(false);
let latest = 0;
async function load() {
  const request = ++latest;
  loading.value = true;
  failed.value = false;
  try {
    const answer = await fetchBeszelHistory(machine.id, window.value);
    if (request === latest) history.value = answer;
  } catch {
    if (request !== latest) return;
    failed.value = true;
    history.value = undefined;
  } finally {
    if (request === latest) loading.value = false;
  }
}
watch([() => machine.id, window], load, { immediate: true });

const charts = computed(() => (history.value ? containerCharts(history.value, container.name, t) : []));
const domain = computed<[number, number]>(() => {
  const h = history.value;
  if (h?.since && h.until) return [h.since, h.until];
  const times = charts.value[0]?.times ?? [];
  return [times[0] ?? 0, times.at(-1) ?? 1];
});

const long = computed(() => window.value === "7d" || window.value === "30d");
const axisClock = useMetricsClock(() =>
  long.value ? { month: "short", day: "numeric" } : { hour: "2-digit", minute: "2-digit" },
);
const pointClock = useMetricsClock(() =>
  window.value === "1h"
    ? { hour: "2-digit", minute: "2-digit" }
    : { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" },
);
const axisTime = (ts: number) => axisClock.value.format(new Date(ts));
const pointTime = (ts: number) => pointClock.value.format(new Date(ts));
</script>
