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
        <div class="mb-6 flex flex-wrap items-start gap-x-4 gap-y-3">
          <div class="min-w-0 flex-1">
            <div class="flex min-w-0 items-center gap-2">
              <span class="size-2.5 shrink-0 rounded-full" :class="dotClass"></span>
              <h2 class="truncate text-2xl font-bold">{{ system.name }}</h2>
              <span v-if="system.status !== 'up'" class="status-pill" :class="system.status === 'down' ? 'status-pill-error' : 'status-pill-neutral'">
                {{ $t(`beszel.status.${system.status}`) }}
              </span>
            </div>
            <p class="text-base-content/60">
              <template v-if="system.details?.os">{{ system.details.os }}</template>
              <template v-if="system.details?.os && uptime"> · </template>
              <template v-if="uptime">{{ $t("label.uptime") }} {{ uptime }}</template>
            </p>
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
        </div>

        <!-- Active alerts on this machine, before the numbers they are about. -->
        <BeszelAlertList v-if="activeAlerts.length" :alerts="activeAlerts" class="mb-6" />

        <div class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]">
          <div class="min-w-0">
            <div class="mb-4 flex items-center gap-3">
              <h3 class="text-base-content/60 text-xs font-semibold tracking-wide uppercase">
                {{ $t("beszel.history") }}
              </h3>
              <div role="tablist" class="tabs tabs-box tabs-xs ms-auto shrink-0" data-windows>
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
            <BeszelHostCharts :system-id="system.id" :window="window" />
          </div>

          <!-- What the machine is: read-only facts, label left, value right.
               Below the charts on a phone, where nine rows would push the
               history off the first screen. -->
          <aside>
            <div
              class="border-base-content/15 bg-base-200/40 divide-base-content/10 divide-y rounded-lg border text-sm"
              data-facts
            >
              <div v-for="fact in facts" :key="fact.label" class="flex items-baseline justify-between gap-3 px-4 py-2">
                <span class="text-base-content/60 max-w-1/2 shrink-0 truncate" :title="fact.label">{{ fact.label }}</span>
                <span class="min-w-0 truncate text-end font-mono text-xs" :title="fact.value">{{ fact.value }}</span>
              </div>
            </div>
          </aside>
        </div>
      </template>
    </section>
  </PageWithLinks>
</template>

<script lang="ts" setup>
import BeszelAlertList from "@/components/hosts/BeszelAlertList.vue";
import BeszelHostCharts from "@/components/hosts/BeszelHostCharts.vue";
import {
  BESZEL_WINDOWS,
  beszelDiskName,
  beszelUptime,
  hottestSensor,
  useBeszelHosts,
  type BeszelWindow,
} from "@/composable/hosts/beszelHosts";
import { formatBytes } from "@/utils/format";

const route = useRoute("/hosts/[id]");
const { t } = useI18n();
const { systems, alerts, loaded } = useBeszelHosts();
const { hosts } = useHosts();

const system = computed(() => systems.value.find((s) => s.id === route.params.id));
const window = ref<BeszelWindow>("1h");

const dotClass = computed(() =>
  system.value?.status === "up" ? "bg-success" : system.value?.status === "down" ? "bg-error" : "bg-base-content/30",
);
const uptime = computed(() => (system.value?.status === "up" ? beszelUptime(system.value.uptime) : undefined));
// The link only when Dozzle knows the host the system maps to.
const dozzleHost = computed(() => {
  const id = system.value?.hostId;
  return id && hosts.value[id] ? id : undefined;
});
const activeAlerts = computed(() => alerts.value.active.filter((a) => a.systemId === route.params.id));

const bytes = (v: number) => formatBytes(v, { short: true, decimals: 1 });
const facts = computed(() => {
  const s = system.value;
  if (!s) return [];
  const d = s.details ?? {};
  const latest = s.latest;
  const hot = hottestSensor(latest?.temps);
  const rows: { label: string; value: string }[] = [
    { label: t("beszel.hostname"), value: d.hostname ?? "" },
    { label: t("beszel.cpu-model"), value: d.cpuModel ?? "" },
    { label: t("beszel.cores"), value: d.cores ? `${d.cores} / ${d.threads ?? d.cores}` : "" },
    { label: t("beszel.memory"), value: d.memory ? bytes(d.memory) : latest?.memTotal ? bytes(latest.memTotal) : "" },
    { label: t("beszel.kernel"), value: d.kernel ?? "" },
    { label: t("beszel.arch"), value: d.arch ?? "" },
    { label: t("beszel.agent"), value: s.agentVersion ?? "" },
    { label: t("label.load"), value: s.status === "up" ? s.load.map((v) => v.toFixed(2)).join(" ") : "" },
    { label: t("beszel.temp"), value: hot ? `${hot.value.toFixed(0)}°C · ${hot.name}` : "" },
  ];
  for (const disk of latest?.disks ?? []) {
    rows.push({
      label: `${t("label.disk")} ${beszelDiskName(disk.name)}`,
      value: `${bytes(disk.used)} / ${bytes(disk.total)}`,
    });
  }
  for (const gpu of latest?.gpus ?? []) {
    rows.push({ label: gpu.name, value: `${gpu.usage.toFixed(0)}%` });
  }
  return rows.filter((r) => r.value);
});

watchEffect(() => setTitle(system.value?.name ?? t("beszel.title")));
</script>
