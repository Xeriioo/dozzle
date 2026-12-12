<template>
  <!-- Every container Beszel sees on the machine, as its All Containers table
       lists them: sortable, filterable, each name leading to its logs. -->
  <section class="border-base-content/15 bg-base-200/40 min-w-0 rounded-lg border" data-beszel-containers>
    <header class="flex flex-wrap items-center gap-3 p-4">
      <div class="min-w-0 flex-1">
        <h3 class="text-sm font-semibold">{{ $t("beszel.containers.title") }}</h3>
        <p class="text-base-content/60 text-xs">{{ $t("beszel.containers.description", { count: containers.length }) }}</p>
      </div>
      <label class="input input-sm border-base-content/20 w-56 shrink-0">
        <mdi:magnify class="size-4 opacity-60" />
        <input v-model="filter" type="search" :placeholder="$t('beszel.filter')" data-containers-filter />
      </label>
    </header>
    <div class="border-base-content/10 overflow-x-auto border-t">
      <table class="table-sm table min-w-[52rem]">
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
          <tr v-for="c in rows" :key="c.id" class="hover:bg-base-300/50" :data-container="c.name">
            <td class="max-w-56 truncate font-medium">
              <router-link
                v-if="containerLink(c.name)"
                :to="containerLink(c.name)!"
                class="hover:text-primary underline-offset-2 hover:underline"
                :title="c.name"
              >
                {{ c.name }}
              </router-link>
              <span v-else :title="c.name">{{ c.name }}</span>
            </td>
            <td class="text-end font-mono tabular-nums">{{ c.cpu.toFixed(2) }}%</td>
            <td class="text-end font-mono tabular-nums">{{ bytes(c.memory) }}</td>
            <td class="text-end font-mono tabular-nums">{{ formatRate(c.net) }}</td>
            <td>
              <span v-if="c.health" class="status-pill" :class="healthClass(c.health)">
                {{ $t(`beszel.containers.health-${c.health}`) }}
              </span>
              <span v-else class="text-base-content/40">·</span>
            </td>
            <td class="max-w-64 truncate font-mono text-xs" :title="c.image">
              {{ c.image }}
              <mdi:arrow-up-circle
                v-if="c.updatable"
                class="text-info ms-1 inline size-3.5"
                :title="$t('beszel.containers.updatable')"
              />
            </td>
            <td class="text-base-content/70 truncate">{{ c.status }}</td>
            <td class="text-base-content/60 truncate">
              <RelativeTime v-if="c.updated" :date="new Date(c.updated)" narrow />
            </td>
          </tr>
          <tr v-if="!rows.length">
            <td :colspan="columns.length" class="text-base-content/60 py-6 text-center">
              {{ containers.length ? $t("label.no-matches") : $t("beszel.containers.empty") }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<script lang="ts" setup>
import RelativeTime from "@/components/ui/RelativeTime.vue";
import type { BeszelContainer } from "@/composable/hosts/beszelHosts";
import { formatBytes, formatRate } from "@/utils/format";
import type { RouteLocationRaw } from "vue-router";

type Key = "name" | "cpu" | "memory" | "net" | "health" | "image" | "status" | "updated";

const { containers } = defineProps<{
  containers: BeszelContainer[];
  containerLink: (name: string) => RouteLocationRaw | undefined;
}>();
const { t } = useI18n();

const filter = ref("");
const sort = reactive<{ key: Key; desc: boolean }>({ key: "cpu", desc: true });

const columns = computed(() => [
  { key: "name" as const, label: t("label.name"), class: "" },
  { key: "cpu" as const, label: t("label.cpu"), class: "text-end" },
  { key: "memory" as const, label: t("beszel.memory"), class: "text-end" },
  { key: "net" as const, label: t("label.network"), class: "text-end" },
  { key: "health" as const, label: t("beszel.containers.health"), class: "" },
  { key: "image" as const, label: t("beszel.containers.image"), class: "" },
  { key: "status" as const, label: t("label.status"), class: "" },
  { key: "updated" as const, label: t("beszel.containers.updated"), class: "" },
]);

function sortBy(key: Key) {
  if (sort.key === key) sort.desc = !sort.desc;
  else {
    sort.key = key;
    // Numbers read biggest first, names from A.
    sort.desc = !["name", "image", "status"].includes(key);
  }
}

const rows = computed(() => {
  const needle = filter.value.trim().toLowerCase();
  const list = needle
    ? containers.filter((c) => c.name.toLowerCase().includes(needle) || c.image.toLowerCase().includes(needle))
    : [...containers];
  const dir = sort.desc ? -1 : 1;
  return list.sort((a, b) => {
    const x = a[sort.key];
    const y = b[sort.key];
    const order = typeof x === "number" && typeof y === "number" ? x - y : String(x).localeCompare(String(y));
    return order * dir || a.name.localeCompare(b.name);
  });
});

const bytes = (v: number) => formatBytes(v, { short: true, decimals: 1 });
const healthClass = (h: number) =>
  h === 2 ? "status-pill-success" : h === 3 ? "status-pill-error" : "status-pill-warning";
</script>
