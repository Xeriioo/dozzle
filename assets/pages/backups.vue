<template>
  <HomelabPage
    :title="$t('homelab.backups.title')"
    :subtitle="$t('homelab.backups.subtitle')"
    source="backups"
    tool="backrest"
    :enabled="enabled"
    :loaded="loaded"
    :has-data="!!backups"
    :error="error ?? answer?.error"
    :stale="answer?.stale"
    :fetched-at="answer?.fetchedAt"
    :updated="backups?.updated ? backups.updated * 1000 : undefined"
    @retry="refresh()"
  >
    <template #actions>
      <div class="join" data-backup-filter>
        <RouterLink
          v-for="option in FILTERS"
          :key="option"
          :to="{ query: { ...route.query, status: option === 'all' ? undefined : option } }"
          class="btn btn-sm join-item border-base-content/20"
          :class="{ 'btn-active': filter === option }"
          :aria-pressed="filter === option"
        >
          {{ $t(`homelab.backups.filter-${option}`) }}
        </RouterLink>
      </div>
    </template>

    <template v-if="backups">
      <EmptyState v-if="!groups.length" :title="$t('homelab.backups.none-failing')">
        <template #icon><mdi:check class="size-5" /></template>
      </EmptyState>

      <section v-for="group in groups" :key="group.repo" class="mb-8" :data-repo="group.repo">
        <h3 class="text-base-content/60 mb-2 text-xs font-semibold tracking-wide uppercase">
          {{ group.tool }}
        </h3>
        <div class="border-base-content/15 bg-base-200/40 divide-base-content/10 divide-y rounded-lg border">
          <div
            v-for="job in group.jobs"
            :id="`job-${jobKey(job)}`"
            :key="jobKey(job)"
            class="flex scroll-mt-20 items-center gap-3 px-4 py-3"
            :class="{ 'bg-primary/5 ring-primary/50 ring-2 ring-inset': selected === jobKey(job) }"
            :data-job="jobKey(job)"
          >
            <span
              class="flex size-8 shrink-0 items-center justify-center rounded-full"
              :class="TONE_CIRCLE[job.ok ? 'ok' : job.error ? 'critical' : 'warning']"
            >
              <mdi:check v-if="job.ok" class="size-4" />
              <mdi:alert-circle-outline v-else class="size-4" />
            </span>
            <div class="min-w-0 flex-1">
              <p class="truncate text-sm font-semibold">
                <span v-if="job.name === UNASSOCIATED" class="text-base-content/70 italic">
                  {{ $t("homelab.backups.unassociated") }}
                </span>
                <span v-else class="font-mono">{{ job.name }}</span>
              </p>
              <p v-if="job.error" class="text-error truncate text-xs" :title="job.error">{{ job.error }}</p>
              <p v-else class="text-base-content/50 truncate text-xs">
                {{ $t("homelab.backups.versions", { n: job.versions }) }}
              </p>
            </div>
            <span class="text-base-content/60 shrink-0 text-end text-xs tabular-nums">
              <RelativeTime v-if="job.last_ts && !job.approx" :date="new Date(job.last_ts * 1000)" narrow />
              <template v-else>{{ job.last }}</template>
            </span>
            <RouterLink
              v-if="logsFor(job)"
              :to="logsFor(job)!"
              class="btn btn-ghost btn-xs shrink-0"
              :title="$t('homelab.logs-at-time')"
              data-job-logs
            >
              <mdi:text-box-search-outline class="size-4" />
              <span class="max-sm:hidden">{{ $t("homelab.logs") }}</span>
            </RouterLink>
          </div>
        </div>
      </section>

      <section v-if="backups.btrbk.subvolumes?.length" class="mb-8" data-btrbk>
        <h3 class="text-base-content/60 mb-2 flex items-center gap-2 text-xs font-semibold tracking-wide uppercase">
          {{ $t("homelab.backups.btrbk") }}
          <span class="status-pill" :class="backups.btrbk.ok ? 'status-pill-success' : 'status-pill-error'">
            {{ backups.btrbk.ok ? $t("homelab.tone.ok") : $t("homelab.tone.critical") }}
          </span>
        </h3>
        <div class="border-base-content/15 bg-base-200/40 overflow-x-auto rounded-lg border">
          <table class="table-sm table">
            <thead>
              <tr class="text-base-content/50 text-xs">
                <th>{{ $t("homelab.backups.subvolume") }}</th>
                <th>{{ $t("homelab.backups.pool") }}</th>
                <th class="text-end">{{ $t("homelab.backups.snapshot") }}</th>
                <th class="text-end">{{ $t("homelab.backups.replica") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="sub in backups.btrbk.subvolumes" :key="`${sub.pool}/${sub.name}`">
                <td class="font-mono">{{ sub.name }}</td>
                <td>
                  <RouterLink :to="{ name: '/storage', query: { pool: sub.pool } }" class="link link-hover font-mono">
                    {{ sub.pool }}
                  </RouterLink>
                </td>
                <td class="text-end text-xs tabular-nums">
                  <RelativeTime v-if="sub.ts" :date="new Date(sub.ts * 1000)" narrow />
                  <template v-else>{{ sub.last }}</template>
                </td>
                <td class="text-base-content/60 text-end text-xs">{{ sub.replica || "–" }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
  </HomelabPage>
</template>

<script lang="ts" setup>
import HomelabPage from "@/components/homelab/HomelabPage.vue";
import {
  jobKey,
  logsAround,
  queryString,
  TONE_CIRCLE,
  useHomelabSource,
  useScrollToSelected,
  useToolContainer,
  type BackupJob,
  type Backups,
  type SourceAnswer,
} from "@/composable/homelab/homelab";

// Backrest's name for snapshots no plan claims, one per host it backs up.
const UNASSOCIATED = "_unassociated_";
const FILTERS = ["all", "failing"] as const;

const { t } = useI18n();
const route = useRoute();
const enabled = !!config.homelab?.backups;
const { data: answer, error, loaded, refresh } = useHomelabSource<SourceAnswer<Backups>>("/api/homelab/backups");
const backups = computed(() => answer.value?.data);
const selected = computed(() => queryString(route.query.job));
const filter = computed(() => (route.query.status === "failing" ? "failing" : "all"));

// One section per Backrest repository, in the collector's order.
const groups = computed(() => {
  const out: { repo: string; tool: string; jobs: BackupJob[] }[] = [];
  for (const job of backups.value?.jobs ?? []) {
    if (filter.value === "failing" && job.ok) continue;
    let group = out.find((g) => g.repo === job.repo);
    if (!group) out.push((group = { repo: job.repo, tool: job.tool, jobs: [] }));
    group.jobs.push(job);
  }
  return out;
});

// Backrest's own log around the run that failed, or its latest run.
const toolContainer = useToolContainer();
function logsFor(job: BackupJob) {
  const container = toolContainer("backrest", job.repo);
  if (!container) return undefined;
  const at = job.error_ts || job.last_ts;
  return logsAround(container, at ? at * 1000 : undefined);
}

useScrollToSelected(selected, backups, (key) => `job-${key}`);
watchEffect(() => setTitle(t("homelab.backups.title")));
</script>
