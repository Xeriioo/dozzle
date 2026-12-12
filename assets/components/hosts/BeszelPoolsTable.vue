<template>
  <!-- The ZFS and Btrfs pools Beszel watches: health, size and scrub, the
       storage summary of its system page. -->
  <section class="border-base-content/15 bg-base-200/40 min-w-0 rounded-lg border" data-beszel-pools>
    <header class="p-4">
      <h3 class="text-sm font-semibold">{{ $t("beszel.pools.title") }}</h3>
      <p class="text-base-content/60 text-xs">{{ $t("beszel.pools.description") }}</p>
    </header>
    <div class="border-base-content/10 overflow-x-auto border-t">
      <table class="table-sm table min-w-[40rem]">
        <thead>
          <tr class="text-base-content/60">
            <th>{{ $t("label.name") }}</th>
            <th>{{ $t("beszel.pools.kind") }}</th>
            <th>{{ $t("beszel.pools.health") }}</th>
            <th class="w-1/4">{{ $t("beszel.pools.used") }}</th>
            <th class="text-end">{{ $t("beszel.pools.size") }}</th>
            <th>{{ $t("beszel.pools.scrub") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="pool in pools" :key="pool.id" :data-pool="pool.name">
            <td class="max-w-48 truncate font-mono" :title="pool.name">{{ beszelDiskName(pool.name) }}</td>
            <td>
              {{ pool.kind }}
              <span v-if="pool.raw" class="text-base-content/40 text-xs">· {{ $t("beszel.pools.raw") }}</span>
            </td>
            <td>
              <span v-if="pool.health" class="status-pill" :class="healthy(pool) ? 'status-pill-success' : 'status-pill-warning'">
                {{ pool.health }}
              </span>
            </td>
            <td>
              <div class="flex items-center gap-2">
                <div class="bg-base-content/10 h-1.5 flex-1 overflow-hidden rounded-full">
                  <div class="h-full rounded-full" :class="fill(share(pool))" :style="{ width: `${share(pool)}%` }"></div>
                </div>
                <span class="w-10 text-end font-mono text-xs tabular-nums">{{ share(pool).toFixed(0) }}%</span>
              </div>
            </td>
            <td class="text-end font-mono text-xs tabular-nums">
              <span class="font-semibold">{{ bytes(pool.alloc) }}</span>
              <span class="text-base-content/40"> / {{ bytes(pool.size) }}</span>
            </td>
            <td class="text-base-content/70 truncate text-xs">{{ pool.scrub || "·" }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<script lang="ts" setup>
import { beszelDiskName, type BeszelPool } from "@/composable/hosts/beszelHosts";
import { formatBytes } from "@/utils/format";

defineProps<{ pools: BeszelPool[] }>();

const bytes = (v: number) => formatBytes(v, { short: true, decimals: 1 });
const share = (p: BeszelPool) => (p.size > 0 ? Math.min(100, (p.alloc / p.size) * 100) : 0);
// The UsageMeter thresholds: warning past 70%, error past 90%.
const fill = (pct: number) => (pct > 90 ? "bg-error" : pct > 70 ? "bg-warning" : "bg-primary");
const healthy = (p: BeszelPool) => ["ONLINE", "OK", "HEALTHY"].includes((p.health ?? "").toUpperCase());
</script>
