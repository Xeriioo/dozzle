<template>
  <HomelabPage
    :title="$t('homelab.storage.title')"
    :subtitle="$t('homelab.storage.subtitle')"
    source="storage"
    tool="glance"
    :enabled="enabled"
    :loaded="loaded"
    :has-data="!!storage"
    :error="error ?? answer?.error"
    :stale="answer?.stale"
    :fetched-at="answer?.fetchedAt"
    :updated="storage?.updated ? storage.updated * 1000 : undefined"
    @retry="refresh()"
  >
    <template #actions>
      <RouterLink v-if="machine" :to="machineRoute(machine.id)" class="btn btn-sm border-base-content/20">
        <mdi:monitor-dashboard class="size-4" />
        {{ machine.name }}
      </RouterLink>
    </template>

    <EmptyState v-if="storage && !storage.pools.length" :title="$t('homelab.storage.empty')">
      <template #icon><mdi:harddisk class="size-5" /></template>
    </EmptyState>

    <div class="grid gap-4 xl:grid-cols-2">
      <article
        v-for="pool in storage?.pools ?? []"
        :id="`pool-${pool.name}`"
        :key="pool.name"
        class="border-base-content/15 bg-base-200/40 divide-base-content/10 scroll-mt-20 divide-y rounded-lg border"
        :class="{ 'ring-primary/50 ring-2': selected === pool.name }"
        :data-pool="pool.name"
      >
        <header class="flex flex-col gap-3 p-4">
          <div class="flex items-center gap-3">
            <span class="flex size-9 shrink-0 items-center justify-center rounded-full" :class="TONE_CIRCLE[poolTone(pool)]">
              <mdi:harddisk class="size-5" />
            </span>
            <div class="min-w-0 flex-1">
              <h3 class="truncate font-semibold">
                {{ pool.label || pool.name }}
                <span v-if="pool.label && pool.label !== pool.name" class="text-base-content/40 font-mono text-sm">
                  {{ pool.name }}
                </span>
              </h3>
              <p class="text-base-content/50 truncate font-mono text-xs">
                {{ pool.fs }} · {{ pool.mount }}
                <template v-if="pool.profile_data"> · {{ pool.profile_data }}/{{ pool.profile_meta }}</template>
              </p>
            </div>
            <span class="status-pill shrink-0" :class="TONE_PILL[poolTone(pool)]">
              {{ $t(`homelab.tone.${poolTone(pool)}`) }}
            </span>
          </div>

          <div v-if="pool.pct !== null" class="flex flex-col gap-1.5">
            <div class="flex items-baseline justify-between gap-2 text-sm">
              <span class="text-base-content/60">{{ $t("homelab.storage.used") }}</span>
              <span class="font-mono">
                <span class="font-semibold">{{ pool.used }}</span>
                <span class="text-base-content/40"> / {{ pool.size }} · {{ Math.round(pool.pct) }}%</span>
              </span>
            </div>
            <!-- Same track as UsageMeter, at the thresholds the report flags a pool on. -->
            <div class="bg-base-content/10 h-1.5 w-full overflow-hidden rounded-full">
              <div
                class="h-full rounded-full transition-[width] duration-500"
                :class="pool.pct > POOL_CRIT ? 'bg-error' : pool.pct > POOL_WARN ? 'bg-warning' : 'bg-primary'"
                :style="{ width: `${Math.min(pool.pct, 100)}%` }"
              ></div>
            </div>
          </div>

          <dl class="text-base-content/60 flex flex-wrap gap-x-5 gap-y-1 text-xs">
            <div>
              <dt class="inline">{{ $t("homelab.storage.io-errors") }}</dt>
              <dd class="ms-1 inline font-mono" :class="pool.io_errors ? 'text-error font-semibold' : 'text-base-content'">
                {{ pool.io_errors }}
              </dd>
            </div>
            <div v-if="pool.tbw_pct != null">
              <dt class="inline">{{ $t("homelab.storage.tbw") }}</dt>
              <dd class="ms-1 inline font-mono" :class="pool.tbw_pct >= 100 ? 'text-warning font-semibold' : 'text-base-content'">
                {{ Math.round(pool.tbw_pct) }}%
              </dd>
            </div>
            <div>
              <dt class="inline">{{ $t("homelab.storage.devices") }}</dt>
              <dd class="text-base-content ms-1 inline font-mono">{{ pool.count }}</dd>
            </div>
          </dl>

          <ul v-if="issuesOf(pool.name).length" class="flex flex-col gap-1" data-pool-issues>
            <li v-for="issue in issuesOf(pool.name)" :key="issue.id" class="flex items-center gap-2 text-sm">
              <span class="size-2 shrink-0 rounded-full" :class="TONE_DOT[issue.severity]"></span>
              <span>{{ $t(`homelab.issue.${issue.kind}`, issueParams(issue)) }}</span>
              <span v-if="issue.detail" class="text-base-content/50 truncate text-xs">{{ issue.detail }}</span>
            </li>
          </ul>
        </header>

        <div class="overflow-x-auto">
          <table class="table-sm table" data-devices>
            <thead>
              <tr class="text-base-content/50 text-xs">
                <th>{{ $t("homelab.storage.device") }}</th>
                <th class="max-sm:hidden">{{ $t("homelab.storage.model") }}</th>
                <th class="text-end">{{ $t("homelab.storage.temp") }}</th>
                <th class="text-end max-sm:hidden">{{ $t("homelab.storage.hours") }}</th>
                <th class="text-end">{{ $t("homelab.storage.wear") }}</th>
                <th class="text-end">{{ $t("homelab.storage.health") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="device in pool.devices" :key="device.device" :data-device="device.device">
                <td class="font-mono">{{ device.device }}</td>
                <td class="text-base-content/60 max-w-48 truncate max-sm:hidden" :title="device.model">
                  {{ device.model }}
                </td>
                <td class="text-end font-mono tabular-nums">
                  <span v-if="device.asleep" class="text-base-content/40">{{ $t("homelab.storage.asleep") }}</span>
                  <template v-else-if="device.temp != null">{{ device.temp }}°</template>
                  <span v-else class="text-base-content/40">–</span>
                </td>
                <td class="text-end font-mono tabular-nums max-sm:hidden">
                  {{ device.hours != null ? device.hours.toLocaleString() : "–" }}
                </td>
                <td class="text-end font-mono tabular-nums">
                  <span v-if="device.wear != null" :class="{ 'text-warning font-semibold': device.wear >= 90 }">
                    {{ device.wear }}%
                  </span>
                  <span v-else class="text-base-content/40">–</span>
                </td>
                <td class="text-end">
                  <span
                    class="status-pill"
                    :class="!device.smart ? 'status-pill-neutral' : device.healthy ? 'status-pill-success' : 'status-pill-error'"
                    :title="deviceDetail(device)"
                  >
                    {{
                      !device.smart
                        ? $t("homelab.storage.no-smart")
                        : device.healthy
                          ? $t("homelab.tone.ok")
                          : $t("homelab.tone.critical")
                    }}
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </article>
    </div>
  </HomelabPage>
</template>

<script lang="ts" setup>
import HomelabPage from "@/components/homelab/HomelabPage.vue";
import { machineRoute, useMachineFor } from "@/composable/hosts/beszelHosts";
import {
  issueParams,
  TONE_CIRCLE,
  TONE_DOT,
  TONE_PILL,
  useHomelabReport,
  useHomelabSource,
  type Device,
  type Pool,
  type SourceAnswer,
  type Storage,
  type Tone,
} from "@/composable/homelab/homelab";

// The thresholds internal/homelab flags a pool at, so the bar and the report agree.
const POOL_WARN = 85;
const POOL_CRIT = 90;

const { t } = useI18n();
const route = useRoute();
const enabled = !!config.homelab?.storage;
const { data: answer, error, loaded, refresh } = useHomelabSource<SourceAnswer<Storage>>("/api/homelab/storage");
const storage = computed(() => answer.value?.data);
const { report } = useHomelabReport();

const selected = computed(() => (typeof route.query.pool === "string" ? route.query.pool : undefined));

// The collector runs on the host Dozzle itself runs on.
const { hosts } = useHosts();
const localHost = computed(() => Object.values(hosts.value).find((h) => h.type === "local")?.id);
const machine = useMachineFor(localHost);

const issuesOf = (pool: string) =>
  report.value.issues.filter((i) => i.domain === "storage" && i.subject.split("/")[0] === pool);

function poolTone(pool: Pool): Tone {
  const issues = issuesOf(pool.name);
  if (issues.some((i) => i.severity === "critical")) return "critical";
  if (issues.length) return "warning";
  return pool.healthy ? "ok" : "critical";
}

function deviceDetail(device: Device): string {
  const parts: string[] = [];
  if (device.media_errors) parts.push(t("homelab.storage.media-errors", { n: device.media_errors }));
  if (device.reallocated) parts.push(t("homelab.storage.reallocated", { n: device.reallocated }));
  if (device.pending) parts.push(t("homelab.storage.pending", { n: device.pending }));
  if (device.crc) parts.push(t("homelab.storage.crc", { n: device.crc }));
  return parts.join(" · ");
}

useScrollToSelected(selected, storage, (name) => `pool-${name}`);

watchEffect(() => setTitle(t("homelab.storage.title")));
</script>
