<template>
  <!-- One Beszel system, the same card shape as the home page's hosts: the
       machine's state rides on its icon as a dot, the meters below are the
       whole machine as Beszel measured it a minute ago. -->
  <router-link
    :to="{ name: '/hosts/[id]', params: { id: system.id } }"
    class="border-base-content/10 bg-base-100 hover:border-base-content/25 rounded-box flex flex-col gap-3 border p-4 transition-colors"
    data-beszel-card
  >
    <div class="flex min-w-0 items-center gap-2">
      <span class="bg-base-content/5 text-base-content/70 relative flex-none rounded-md p-1.5">
        <mdi:server class="size-4" />
        <span class="ring-base-100 absolute -end-0.5 -top-0.5 size-2 rounded-full ring-2" :class="dotClass"></span>
      </span>
      <span class="min-w-0 truncate text-lg font-semibold tracking-tight" :title="system.name">{{ system.name }}</span>
      <span v-if="system.status !== 'up'" class="status-pill shrink-0" :class="statusPill">
        {{ statusLabel }}
      </span>
      <span
        v-if="alertCount"
        class="bg-error/10 text-error ms-auto flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-xs"
        :title="$t('beszel.alerts-active', alertCount)"
      >
        <mdi:bell-ring-outline class="size-3.5" />
        <span class="font-mono">{{ alertCount }}</span>
      </span>
    </div>

    <!-- Plain facts, muted. Spaced rather than dotted, so a wrap never leaves a
         separator hanging at the end of a line. -->
    <div class="text-base-content/50 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs tabular-nums">
      <span v-if="system.details?.os" class="truncate">{{ system.details.os }}</span>
      <span v-if="uptime">
        {{ $t("label.uptime") }}
        <span class="text-base-content/80 font-mono [word-spacing:-0.4ch]">{{ uptime }}</span>
      </span>
      <span v-if="system.agentVersion">
        {{ $t("beszel.agent") }} <span class="text-base-content/80 font-mono">{{ system.agentVersion }}</span>
      </span>
    </div>

    <!-- A machine Beszel cannot reach has no current numbers: one line in the
         meters' slot rather than the last ones shown as if they were live. -->
    <div
      v-if="system.status !== 'up'"
      class="bg-base-content/5.5 text-base-content/50 flex items-center gap-2 rounded-lg px-3 py-2.5 text-xs"
    >
      <mdi:lan-disconnect class="size-3.5 shrink-0 opacity-60" />
      <span class="truncate">{{ $t("beszel.unreachable") }}</span>
    </div>

    <template v-else>
      <div class="grid grid-cols-2 gap-x-4 gap-y-3">
        <div
          v-for="meter in meters"
          :key="meter.key"
          class="@container flex min-w-0 flex-col gap-1.5"
          :title="meter.title ?? (meter.limit ? `${meter.value} / ${meter.limit}` : undefined)"
        >
          <div class="flex items-baseline justify-between gap-2 text-xs">
            <span class="text-base-content/60 truncate">{{ meter.label }}</span>
            <span class="shrink-0 font-mono tabular-nums">
              <span class="font-semibold">{{ meter.value }}</span>
              <!-- On a phone the limit would push the label out; the bar and
                   the title still say how full it is. -->
              <span v-if="meter.limit" class="text-base-content/40 hidden @[10rem]:inline"> / {{ meter.limit }}</span>
            </span>
          </div>
          <div class="bg-base-content/10 h-1.5 w-full overflow-hidden rounded-full">
            <div
              class="h-full rounded-full transition-[width] duration-500"
              :class="meter.percent > 90 ? 'bg-error' : meter.percent > 70 ? 'bg-warning' : 'bg-primary'"
              :style="{ width: `${Math.min(100, Math.max(0, meter.percent))}%` }"
            ></div>
          </div>
        </div>
      </div>

      <div
        class="border-base-content/10 text-base-content/50 flex flex-wrap items-center gap-x-3 gap-y-1 border-t pt-2.5 text-xs tabular-nums"
      >
        <span :title="loadTitle">
          {{ $t("label.load") }}
          <span class="font-mono" :class="loadClass">{{ system.load.map((v) => v.toFixed(2)).join(" ") }}</span>
        </span>
        <span v-if="hot" :title="hot.name">
          {{ $t("beszel.temp") }}
          <span class="font-mono" :class="tempClass">{{ hot.value.toFixed(0) }}°C</span>
        </span>
        <span>
          {{ $t("label.network") }} <span class="text-base-content/80 font-mono">{{ formatRate(system.bandwidth) }}</span>
        </span>
      </div>
    </template>
  </router-link>
</template>

<script lang="ts" setup>
import { beszelDiskName, beszelUptime, hottestSensor, type BeszelSystem } from "@/composable/hosts/beszelHosts";
import { formatBytes, formatRate } from "@/utils/format";

const { system, alertCount = 0 } = defineProps<{ system: BeszelSystem; alertCount?: number }>();
const { t } = useI18n();

const bytes = (v: number) => formatBytes(v, { short: true, decimals: 1 });
const pct = (v: number) => `${v.toFixed(1)}%`;

const dotClass = computed(() =>
  system.status === "up" ? "bg-success" : system.status === "down" ? "bg-error" : "bg-base-content/30",
);
const statusPill = computed(() => (system.status === "down" ? "status-pill-error" : "status-pill-neutral"));
const statusLabel = computed(() => t(`beszel.status.${system.status}`));

const uptime = computed(() => (system.status === "up" ? beszelUptime(system.uptime) : undefined));

const threads = computed(() => system.details?.threads || system.details?.cores || 1);
const loadTitle = computed(
  () => `1m ${system.load[0].toFixed(2)} · 5m ${system.load[1].toFixed(2)} · 15m ${system.load[2].toFixed(2)}`,
);
// A load only means something against the threads it runs on.
const loadClass = computed(() => {
  const perThread = system.load[0] / threads.value;
  return perThread > 2 ? "text-error" : perThread > 1 ? "text-warning" : "text-base-content/80";
});

const hot = computed(() => hottestSensor(system.latest?.temps));
const tempClass = computed(() =>
  (hot.value?.value ?? 0) > 85 ? "text-error" : (hot.value?.value ?? 0) > 70 ? "text-warning" : "text-base-content/80",
);

type Meter = { key: string; label: string; percent: number; value: string; limit?: string; title?: string };
const meters = computed<Meter[]>(() => {
  const latest = system.latest;
  const out: Meter[] = [{ key: "cpu", label: t("label.cpu"), percent: system.cpu, value: pct(system.cpu) }];
  if (latest?.memTotal) {
    out.push({
      key: "mem",
      label: t("beszel.memory"),
      percent: (latest.memUsed / latest.memTotal) * 100,
      value: bytes(latest.memUsed),
      limit: bytes(latest.memTotal),
    });
  } else {
    out.push({ key: "mem", label: t("beszel.memory"), percent: system.memPct, value: pct(system.memPct) });
  }
  // The fullest filesystem, since that is the one that runs out; the rest are on
  // the host's own page.
  const disks = latest?.disks ?? [];
  const fullest = [...disks].sort((a, b) => b.used / b.total - a.used / a.total)[0];
  if (fullest?.total) {
    out.push({
      key: "disk",
      // The card is too narrow for a name next to the numbers; the title lists them all.
      label: t("label.disk"),
      percent: (fullest.used / fullest.total) * 100,
      value: bytes(fullest.used),
      limit: bytes(fullest.total),
      title: disks.map((d) => `${beszelDiskName(d.name)} ${bytes(d.used)} / ${bytes(d.total)}`).join("\n"),
    });
  } else {
    out.push({ key: "disk", label: t("label.disk"), percent: system.diskPct, value: pct(system.diskPct) });
  }
  if (latest?.swapTotal) {
    out.push({
      key: "swap",
      label: t("beszel.swap"),
      percent: (latest.swapUsed / latest.swapTotal) * 100,
      value: bytes(latest.swapUsed),
      limit: bytes(latest.swapTotal),
    });
  }
  for (const gpu of latest?.gpus ?? []) {
    out.push({ key: `gpu-${gpu.name}`, label: gpu.name, percent: gpu.usage, value: pct(gpu.usage) });
  }
  return out;
});
</script>
