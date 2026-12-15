<template>
  <PageWithLinks>
    <section data-beszel-host>
      <router-link
        :to="{ name: '/hosts/' }"
        class="text-base-content/60 hover:text-base-content mb-3 inline-flex items-center gap-1 text-sm transition-colors"
      >
        <mdi:arrow-left class="size-4 rtl:-scale-x-100" /> {{ $t("beszel.title") }}
      </router-link>

      <p v-if="!loaded" class="text-base-content/60 text-sm">{{ $t("beszel.loading") }}</p>
      <EmptyState v-else-if="!system" :title="$t('beszel.not-found')" :hint="$t('beszel.not-found-hint')">
        <template #icon><mdi:server-off class="size-5" /></template>
      </EmptyState>

      <template v-else>
        <!-- What the machine is, in one band, with the window picker that
             drives every chart below it. -->
        <div class="border-base-content/15 bg-base-200/40 mb-4 rounded-lg border p-4" data-host-header>
          <div class="flex flex-wrap items-center gap-x-4 gap-y-3">
            <div class="flex min-w-0 flex-1 items-center gap-2">
              <span class="size-2.5 shrink-0 rounded-full" :class="dotClass"></span>
              <h2 class="min-w-0 text-2xl font-bold break-words">{{ system.name }}</h2>
              <span
                v-if="system.status !== 'up'"
                class="status-pill"
                :class="system.status === 'down' ? 'status-pill-error' : 'status-pill-neutral'"
              >
                {{ $t(`beszel.status.${system.status}`) }}
              </span>
            </div>
            <router-link
              v-if="dozzleHost"
              :to="{ name: '/host/[id]', params: { id: dozzleHost } }"
              class="btn btn-sm border-base-content/20 shrink-0"
              data-host-containers
            >
              <mdi:docker class="size-4" />
              {{ $t("beszel.view-containers") }}
            </router-link>
            <div role="tablist" class="tabs tabs-box tabs-sm shrink-0" data-windows>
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
          <ul class="text-base-content/70 mt-3 flex flex-wrap gap-x-5 gap-y-1.5 text-xs" data-facts>
            <li v-for="fact in facts" :key="fact.key" class="flex min-w-0 items-center gap-1.5" :title="fact.title">
              <component :is="fact.icon" class="size-3.5 shrink-0 opacity-60" />
              <span class="truncate">{{ fact.value }}</span>
            </li>
          </ul>
        </div>

        <!-- Active alerts on this machine, before the numbers they are about. -->
        <BeszelAlertList v-if="activeAlerts.length" :alerts="activeAlerts" class="mb-4" />

        <p v-if="historyLoading && !history" class="text-base-content/60 text-sm">{{ $t("beszel.loading") }}</p>
        <p v-else-if="historyFailed" class="text-base-content/60 text-sm">{{ $t("beszel.history-failed") }}</p>
        <p v-else-if="!charts.length" class="text-base-content/60 text-sm">{{ $t("beszel.history-empty") }}</p>
        <div
          v-else
          class="grid gap-4 lg:grid-cols-2"
          :class="{ 'opacity-60 transition-opacity': historyLoading }"
          data-beszel-charts
        >
          <BeszelChartCard
            v-for="chart in charts"
            :key="chart.key"
            :chart="chart"
            :domain="domain"
            :step="history?.step ?? 0"
            :axis-time="axisTime"
            :point-time="pointTime"
            :container-link="containerLink"
          />
        </div>

        <BeszelPoolsTable v-if="inventory?.pools.length" :pools="inventory.pools" class="mt-4" />
        <BeszelContainersTable
          v-if="inventory?.containers.length"
          :containers="inventory.containers"
          :container-link="containerLink"
          class="mt-4"
        />

        <div class="mt-4 grid items-start gap-4 lg:grid-cols-2">
          <section class="border-base-content/15 bg-base-200/40 min-w-0 rounded-lg border" data-host-alerts>
            <header class="border-base-content/10 border-b p-4">
              <h3 class="text-sm font-semibold">{{ $t("beszel.alerts-history") }}</h3>
            </header>
            <BeszelAlertList v-if="pastAlerts.length" :alerts="pastAlerts" flush />
            <p v-else class="text-base-content/60 p-4 text-sm">{{ $t("beszel.no-alerts") }}</p>
          </section>
          <BeszelAlertRules :system-id="system.id" :has-gpu="!!system.latest?.gpus?.length" />
        </div>
      </template>
    </section>
  </PageWithLinks>
</template>

<script lang="ts" setup>
import BeszelAlertList from "@/components/hosts/BeszelAlertList.vue";
import BeszelAlertRules from "@/components/hosts/BeszelAlertRules.vue";
import BeszelChartCard from "@/components/hosts/BeszelChartCard.vue";
import BeszelContainersTable from "@/components/hosts/BeszelContainersTable.vue";
import BeszelPoolsTable from "@/components/hosts/BeszelPoolsTable.vue";
import { useMetricsClock } from "@/composable/cloud/metricsTime";
import { beszelCharts } from "@/composable/hosts/beszelCharts";
import {
  BESZEL_WINDOWS,
  beszelUptime,
  fetchBeszelHistory,
  fetchBeszelInventory,
  useBeszelHosts,
  type BeszelHistory,
  type BeszelInventory,
  type BeszelWindow,
} from "@/composable/hosts/beszelHosts";
import { useBeszelContainerLinks } from "@/composable/hosts/beszelLinks";
import { provideChartSync } from "@/composable/ui/chartSync";
import { formatBytes } from "@/utils/format";
import type { Component } from "vue";
import MdiChip from "~icons/mdi/chip";
import MdiClockOutline from "~icons/mdi/clock-outline";
import MdiLinux from "~icons/mdi/linux";
import MdiMemory from "~icons/mdi/memory";
import MdiServer from "~icons/mdi/server";
import MdiTagOutline from "~icons/mdi/tag-outline";

const route = useRoute("/hosts/[id]");
const { t } = useI18n();
const { systems, alerts, loaded } = useBeszelHosts();
const { hosts } = useHosts();
provideChartSync();

const system = computed(() => systems.value.find((s) => s.id === route.params.id));
// The window lives in the URL, so a shared or reloaded link shows the same span.
const router = useRouter();
const window = computed<BeszelWindow>({
  get: () =>
    (BESZEL_WINDOWS as readonly string[]).includes(route.query.window as string)
      ? (route.query.window as BeszelWindow)
      : "1h",
  set: (value) => router.replace({ query: { ...route.query, window: value === "1h" ? undefined : value } }),
});

const dotClass = computed(() =>
  system.value?.status === "up" ? "bg-success" : system.value?.status === "down" ? "bg-error" : "bg-base-content/30",
);
// The link only when Dozzle knows the host the system maps to.
const dozzleHost = computed(() => {
  const id = system.value?.hostId;
  return id && hosts.value[id] ? id : undefined;
});
const containerLink = useBeszelContainerLinks(() => system.value?.hostId);
const activeAlerts = computed(() => alerts.value.active.filter((a) => a.systemId === route.params.id));
const pastAlerts = computed(() => alerts.value.history.filter((a) => a.systemId === route.params.id));

// The window's history. Only the newest read may write: a quick run through
// the windows must not leave an older window's answer on screen.
const history = ref<BeszelHistory>();
const historyLoading = ref(false);
const historyFailed = ref(false);
let latest = 0;
async function loadHistory() {
  const id = route.params.id;
  const request = ++latest;
  historyLoading.value = true;
  historyFailed.value = false;
  try {
    const answer = await fetchBeszelHistory(id, window.value);
    if (request === latest) history.value = answer;
  } catch {
    if (request !== latest) return;
    historyFailed.value = true;
    history.value = undefined;
  } finally {
    if (request === latest) historyLoading.value = false;
  }
}
watch([() => route.params.id, window], loadHistory, { immediate: true });

const inventory = ref<BeszelInventory>();
async function loadInventory() {
  try {
    inventory.value = await fetchBeszelInventory(route.params.id);
  } catch {
    inventory.value = undefined;
  }
}
watch(() => route.params.id, loadInventory, { immediate: true });
// Beszel refreshes its container list every minute; so does the table.
useIntervalFn(() => {
  if (document.visibilityState === "visible") void loadInventory();
}, 60_000);

const charts = computed(() => (history.value ? beszelCharts(history.value, t) : []));
const domain = computed<[number, number]>(() => {
  const h = history.value;
  if (h?.since && h.until) return [h.since, h.until];
  const points = h?.points ?? [];
  return [points[0]?.t ?? 0, points.at(-1)?.t ?? 1];
});

// Clock times up to a day, dates past that, as Beszel's axis reads.
const long = computed(() => window.value === "7d" || window.value === "30d");
const axisClock = useMetricsClock(() =>
  long.value ? { month: "short", day: "numeric" } : { hour: "numeric", minute: "2-digit" },
);
const pointClock = useMetricsClock(() =>
  window.value === "1h"
    ? { hour: "2-digit", minute: "2-digit" }
    : { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" },
);
const axisTime = (ts: number) => axisClock.value.format(new Date(ts));
const pointTime = (ts: number) => pointClock.value.format(new Date(ts));

const bytes = (v: number) => formatBytes(v, { short: true, decimals: 1 });
const facts = computed(() => {
  const s = system.value;
  if (!s) return [];
  const d = s.details ?? {};
  const uptime = s.status === "up" ? beszelUptime(s.uptime) : undefined;
  const memory = d.memory || s.latest?.memTotal;
  const cores = d.cores ? `${d.cores}c / ${d.threads ?? d.cores}t` : "";
  const rows: { key: string; icon: Component; value?: string; title: string }[] = [
    { key: "hostname", icon: MdiServer, value: d.hostname, title: t("beszel.hostname") },
    { key: "uptime", icon: MdiClockOutline, value: uptime, title: t("label.uptime") },
    { key: "os", icon: MdiLinux, value: [d.os, d.kernel].filter(Boolean).join(" · "), title: t("beszel.kernel") },
    { key: "cpu", icon: MdiChip, value: [d.cpuModel, cores].filter(Boolean).join(" · "), title: t("beszel.cpu-model") },
    { key: "memory", icon: MdiMemory, value: memory ? bytes(memory) : undefined, title: t("beszel.memory") },
    { key: "agent", icon: MdiTagOutline, value: s.agentVersion && `Beszel ${s.agentVersion}`, title: t("beszel.agent") },
  ];
  return rows.filter((r) => r.value);
});

watchEffect(() => setTitle(system.value?.name ?? t("beszel.title")));
</script>
