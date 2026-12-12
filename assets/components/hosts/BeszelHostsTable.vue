<template>
  <!-- Beszel's table view of the systems: one row each, sortable, with the
       same usage bars as its dashboard. -->
  <div class="border-base-content/15 bg-base-200/40 overflow-x-auto rounded-lg border" data-beszel-table>
    <table class="table-sm table min-w-[56rem]">
      <thead>
        <tr class="text-base-content/60">
          <th v-for="col in columns" :key="col.key" :class="col.class">
            <button
              class="hover:text-base-content inline-flex items-center gap-1 transition-colors"
              :aria-sort="sort.key === col.key ? (sort.desc ? 'descending' : 'ascending') : undefined"
              @click="sortBy(col.key)"
            >
              {{ col.label }}
              <mdi:arrow-down v-if="sort.key === col.key && sort.desc" class="size-3" />
              <mdi:arrow-up v-else-if="sort.key === col.key" class="size-3" />
            </button>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in rows" :key="s.id" class="hover:bg-base-300/50" :data-system="s.name">
          <td class="max-w-64">
            <div class="flex min-w-0 items-center gap-2">
              <span class="size-2 shrink-0 rounded-full" :class="dot(s.status)"></span>
              <router-link
                :to="machineRoute(s.id)"
                class="hover:text-primary truncate font-medium underline-offset-2 hover:underline"
              >
                {{ s.name }}
              </router-link>
              <span v-if="alertCounts[s.id]" class="status-pill status-pill-error shrink-0">
                {{ alertCounts[s.id] }}
              </span>
            </div>
          </td>
          <template v-if="s.status === 'up'">
            <td v-for="key in meters" :key="key">
              <div v-if="value(s, key) !== undefined" class="flex items-center gap-2">
                <div class="bg-base-content/10 h-1.5 w-16 shrink-0 overflow-hidden rounded-full">
                  <div class="h-full rounded-full" :class="fill(value(s, key)!)" :style="{ width: `${width(s, key)}%` }"></div>
                </div>
                <span class="font-mono text-xs tabular-nums">{{ value(s, key)!.toFixed(1) }}%</span>
              </div>
              <span v-else class="text-base-content/40">·</span>
            </td>
            <td class="font-mono text-xs tabular-nums">{{ s.load.map((v) => v.toFixed(2)).join(" ") }}</td>
            <td class="font-mono text-xs tabular-nums">{{ formatRate(s.bandwidth) }}</td>
            <td class="font-mono text-xs tabular-nums">
              <template v-if="s.temp">{{ s.temp.toFixed(0) }}°C</template>
              <span v-else class="text-base-content/40">·</span>
            </td>
          </template>
          <td v-else :colspan="meters.length + 3" class="text-base-content/60">
            {{ $t(`beszel.status.${s.status}`) }}
          </td>
          <td class="text-base-content/60 font-mono text-xs">{{ s.agentVersion }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script lang="ts" setup>
import { fullestDiskPct, machineRoute, type BeszelSystem } from "@/composable/hosts/beszelHosts";
import { formatRate } from "@/utils/format";

const { systems, alertCounts } = defineProps<{ systems: BeszelSystem[]; alertCounts: Record<string, number> }>();
const { t } = useI18n();

type Key = "name" | "cpu" | "memPct" | "diskPct" | "gpuPct" | "load" | "bandwidth" | "temp" | "agentVersion";
type Meter = "cpu" | "memPct" | "diskPct" | "gpuPct";

// The GPU column only when a machine has one, as Beszel hides it.
const meters = computed<Meter[]>(() =>
  systems.some((s) => s.gpuPct !== undefined) ? ["cpu", "memPct", "diskPct", "gpuPct"] : ["cpu", "memPct", "diskPct"],
);
const columns = computed(() => {
  const label: Record<Meter, string> = {
    cpu: t("label.cpu"),
    memPct: t("beszel.memory"),
    diskPct: t("label.disk"),
    gpuPct: t("beszel.alert-name.gpu"),
  };
  return [
    { key: "name" as Key, label: t("label.name"), class: "" },
    ...meters.value.map((key) => ({ key: key as Key, label: label[key], class: "" })),
    { key: "load" as Key, label: t("label.load"), class: "" },
    { key: "bandwidth" as Key, label: t("label.network"), class: "" },
    { key: "temp" as Key, label: t("beszel.temp"), class: "" },
    { key: "agentVersion" as Key, label: t("beszel.agent"), class: "" },
  ];
});

const sort = reactive<{ key: Key; desc: boolean }>({ key: "name", desc: false });
function sortBy(key: Key) {
  if (sort.key === key) sort.desc = !sort.desc;
  else {
    sort.key = key;
    sort.desc = !["name", "agentVersion"].includes(key);
  }
}

const sortValue = (s: BeszelSystem, key: Key): number | string => {
  if (key === "load") return s.load[0];
  // A machine that is not up has no usage: it sorts last whichever way.
  const v = key === "diskPct" ? fullestDiskPct(s) : s[key];
  return v ?? "";
};
const rows = computed(() => {
  const dir = sort.desc ? -1 : 1;
  return [...systems].sort((a, b) => {
    const x = sortValue(a, sort.key);
    const y = sortValue(b, sort.key);
    const order = typeof x === "number" && typeof y === "number" ? x - y : String(x).localeCompare(String(y));
    return order * dir || a.name.localeCompare(b.name);
  });
});

// Disk is the fullest filesystem, as on the cards.
const value = (s: BeszelSystem, key: Meter) => (key === "diskPct" ? fullestDiskPct(s) : s[key]);
const width = (s: BeszelSystem, key: Meter) => Math.min(100, Math.max(0, value(s, key) ?? 0));
// The UsageMeter thresholds: warning past 70%, error past 90%.
const fill = (pct: number) => (pct > 90 ? "bg-error" : pct > 70 ? "bg-warning" : "bg-primary");
const dot = (status: string) =>
  status === "up" ? "bg-success" : status === "down" ? "bg-error" : "bg-base-content/30";
</script>
