<template>
  <HomelabPage
    :title="$t('homelab.security.title')"
    :subtitle="$t('homelab.security.subtitle')"
    source="security"
    tool="crowdsec"
    :enabled="enabled"
    :loaded="loaded"
    :has-data="!!answer"
    :error="error ?? answer?.decisions.error"
    :stale="answer?.decisions.stale"
    :fetched-at="answer?.decisions.fetchedAt"
    @retry="refresh()"
  >
    <template v-if="answer">
      <!-- The headline numbers: what this LAPI blocks itself, what it takes from
           the community and lists, and what the engines raised. -->
      <div class="mb-8 grid grid-cols-2 gap-4 lg:grid-cols-4" data-security-counts>
        <div
          v-for="count in counts"
          :key="count.label"
          class="border-base-content/15 bg-base-200/40 flex flex-col gap-1 rounded-lg border p-4"
        >
          <span class="text-base-content/60 truncate text-xs">{{ count.label }}</span>
          <span class="font-mono text-2xl font-semibold tabular-nums">{{ count.value.toLocaleString() }}</span>
        </div>
      </div>

      <InlineNotice v-if="answer.stats?.error" type="warning" class="mb-6">
        {{ $t("homelab.security.stats-failed") }}
        <span class="text-base-content/60 block text-xs">{{ answer.stats.error }}</span>
      </InlineNotice>

      <template v-if="origins.length">
        <h3 class="text-base-content/60 mb-2 text-xs font-semibold tracking-wide uppercase">
          {{ $t("homelab.security.by-origin") }}
        </h3>
        <div
          class="border-base-content/15 bg-base-200/40 divide-base-content/10 mb-8 divide-y rounded-lg border"
          data-security-origins
        >
          <div v-for="o in origins" :key="o.origin" class="flex items-start gap-3 px-4 py-3" :data-origin="o.origin">
            <div class="min-w-0 flex-1">
              <p class="truncate font-mono text-sm font-semibold">{{ o.origin }}</p>
              <p class="text-base-content/50 truncate text-xs">
                <template v-for="(r, i) in o.reasons.slice(0, 3)" :key="r.reason">
                  <span v-if="i" class="text-base-content/30"> · </span>{{ r.reason }}
                  <span class="font-mono">{{ r.count.toLocaleString() }}</span>
                </template>
                <template v-if="o.reasons.length > 3"> · +{{ o.reasons.length - 3 }}</template>
              </p>
            </div>
            <span class="shrink-0 text-end">
              <span class="font-mono text-sm font-semibold tabular-nums">{{ o.count.toLocaleString() }}</span>
              <span class="text-base-content/40 block text-xs">{{ o.actions }}</span>
            </span>
          </div>
        </div>
      </template>

      <template v-if="machines.length">
        <h3 class="text-base-content/60 mb-2 text-xs font-semibold tracking-wide uppercase">
          {{ $t("homelab.security.machines") }}
        </h3>
        <div
          class="border-base-content/15 bg-base-200/40 divide-base-content/10 mb-8 divide-y rounded-lg border"
          data-security-machines
        >
          <div
            v-for="machine in machines"
            :id="`machine-${machine.name}`"
            :key="machine.name"
            class="flex scroll-mt-20 items-center gap-3 px-4 py-3"
            :class="{ 'bg-primary/5 ring-primary/50 ring-2 ring-inset': selectedMachine === machine.name }"
            :data-machine="machine.name"
          >
            <span class="size-2 shrink-0 rounded-full" :class="TONE_DOT[machine.silent ? 'warning' : 'ok']"></span>
            <span class="min-w-0 flex-1 truncate font-mono text-sm">{{ machine.name }}</span>
            <span class="text-base-content/60 shrink-0 text-xs tabular-nums">
              {{ $t("homelab.security.heartbeat") }}
              <RelativeTime :date="new Date(machine.lastAt)" narrow />
            </span>
            <RouterLink
              v-if="machine.logs"
              :to="machine.logs"
              class="btn btn-ghost btn-xs shrink-0"
              :title="$t('homelab.logs-at-time')"
            >
              <mdi:text-box-search-outline class="size-4" />
              <span class="max-sm:hidden">{{ $t("homelab.logs") }}</span>
            </RouterLink>
          </div>
        </div>
      </template>

      <div class="mb-2 flex flex-wrap items-center gap-3">
        <h3 class="text-base-content/60 flex-1 text-xs font-semibold tracking-wide uppercase">
          {{ $t("homelab.security.decisions", decisions.length) }}
        </h3>
        <label class="input input-sm w-full sm:w-64">
          <mdi:magnify class="size-4 opacity-50" />
          <input v-model="query" type="search" :placeholder="$t('homelab.security.filter')" data-decision-filter />
        </label>
      </div>
      <div
        v-if="filtered.length"
        class="border-base-content/15 bg-base-200/40 mb-8 overflow-x-auto rounded-lg border"
        data-decisions
      >
        <table class="table-sm table">
          <thead>
            <tr class="text-base-content/50 text-xs">
              <th>{{ $t("homelab.security.value") }}</th>
              <th>{{ $t("homelab.security.scenario") }}</th>
              <th class="max-sm:hidden">{{ $t("homelab.security.origin") }}</th>
              <th class="max-sm:hidden">{{ $t("homelab.security.action") }}</th>
              <th class="text-end">{{ $t("homelab.security.expires") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="d in filtered" :key="d.id">
              <td class="font-mono">
                {{ d.value }}
                <span v-if="d.scope.toLowerCase() !== 'ip'" class="text-base-content/40 text-xs">{{ d.scope }}</span>
              </td>
              <td class="max-w-72 truncate" :title="d.scenario">{{ d.scenario }}</td>
              <td class="text-base-content/60 max-sm:hidden">{{ d.origin }}</td>
              <td class="max-sm:hidden"><span class="status-pill status-pill-error">{{ d.type }}</span></td>
              <td class="text-end font-mono text-xs tabular-nums">{{ shortDuration(d.duration) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else class="text-base-content/60 mb-8 text-sm">
        {{ query ? $t("homelab.security.no-match") : $t("homelab.security.no-decisions") }}
      </p>

      <div class="grid gap-8 lg:grid-cols-2">
        <section v-if="scenarios.length">
          <h3 class="text-base-content/60 mb-2 text-xs font-semibold tracking-wide uppercase">
            {{ $t("homelab.security.alerts") }}
          </h3>
          <div
            class="border-base-content/15 bg-base-200/40 divide-base-content/10 divide-y rounded-lg border"
            data-security-alerts
          >
            <button
              v-for="s in scenarios"
              :key="`${s.kind}:${s.scenario}`"
              class="hover:bg-base-300/60 flex w-full items-center gap-3 px-4 py-2 text-start transition-colors"
              :title="$t('homelab.security.filter-scenario')"
              @click="query = s.scenario"
            >
              <span class="min-w-0 flex-1 truncate text-sm">{{ s.scenario }}</span>
              <span class="text-base-content/40 shrink-0 text-xs">{{ s.kind }}</span>
              <span class="w-14 shrink-0 text-end font-mono text-sm font-semibold tabular-nums">
                {{ s.count.toLocaleString() }}
              </span>
            </button>
          </div>
          <p class="text-base-content/40 mt-2 text-xs">{{ $t("homelab.security.alerts-note") }}</p>
        </section>

        <section v-if="appsec && appsec.requests">
          <h3 class="text-base-content/60 mb-2 text-xs font-semibold tracking-wide uppercase">
            {{ $t("homelab.security.appsec") }}
          </h3>
          <div
            class="border-base-content/15 bg-base-200/40 divide-base-content/10 divide-y rounded-lg border"
            data-security-appsec
          >
            <div class="flex items-baseline gap-3 px-4 py-2 text-sm">
              <span class="text-base-content/60 flex-1">{{ $t("homelab.security.appsec-blocked") }}</span>
              <span class="font-mono">
                <span class="font-semibold">{{ appsec.blocked.toLocaleString() }}</span>
                <span class="text-base-content/40"> / {{ appsec.requests.toLocaleString() }}</span>
              </span>
            </div>
            <div v-for="r in appsecRules" :key="`${r.rule}:${r.type}`" class="flex items-center gap-3 px-4 py-2">
              <span class="min-w-0 flex-1 truncate text-sm" :title="r.rule">{{ r.rule }}</span>
              <span class="status-pill shrink-0" :class="r.type === 'inband' ? 'status-pill-error' : 'status-pill-neutral'">
                {{ r.type === "inband" ? $t("homelab.security.inband") : $t("homelab.security.outofband") }}
              </span>
              <span class="w-14 shrink-0 text-end font-mono text-sm font-semibold tabular-nums">
                {{ r.count.toLocaleString() }}
              </span>
            </div>
          </div>
          <p class="text-base-content/40 mt-2 text-xs">{{ $t("homelab.security.appsec-note") }}</p>
        </section>
      </div>
    </template>
  </HomelabPage>
</template>

<script lang="ts" setup>
import HomelabPage from "@/components/homelab/HomelabPage.vue";
import {
  logsAround,
  queryString,
  TONE_DOT,
  useHomelabSource,
  useScrollToSelected,
  useToolContainer,
  type Security,
} from "@/composable/homelab/homelab";

// What internal/homelab calls a silent engine.
const HEARTBEAT_TIMEOUT_MS = 5 * 60_000;

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const enabled = !!config.homelab?.security;
const { data: answer, error, loaded, refresh } = useHomelabSource<Security>("/api/homelab/security");

const decisions = computed(() => answer.value?.decisions.data ?? []);
const stats = computed(() => answer.value?.stats?.data);

// The filter lives in the URL, so a shared link shows the same rows.
const query = computed({
  get: () => queryString(route.query.q) ?? "",
  set: (q: string) => router.replace({ query: { ...route.query, q: q || undefined } }),
});
const filtered = computed(() => {
  const q = query.value.trim().toLowerCase();
  if (!q) return decisions.value;
  return decisions.value.filter((d) =>
    [d.value, d.scenario, d.origin, d.scope, d.type].some((field) => field?.toLowerCase().includes(q)),
  );
});

const counts = computed(() => {
  const active = stats.value?.active ?? [];
  const sum = (match: (origin: string) => boolean) =>
    active.filter((a) => match(a.origin)).reduce((total, a) => total + a.count, 0);
  return [
    { label: t("homelab.security.count-local"), value: decisions.value.length },
    { label: t("homelab.security.count-capi"), value: sum((o) => o === "CAPI") },
    { label: t("homelab.security.count-lists"), value: sum((o) => o.startsWith("lists")) },
    { label: t("homelab.security.count-appsec"), value: stats.value?.appsec?.blocked ?? 0 },
  ];
});

// Every active decision by where it came from: this LAPI's own engines, an
// operator (cscli), the community blocklist (CAPI) and each subscribed list.
const origins = computed(() => {
  const byOrigin = new Map<string, { count: number; actions: Set<string>; reasons: Map<string, number> }>();
  for (const a of stats.value?.active ?? []) {
    let o = byOrigin.get(a.origin);
    if (!o) byOrigin.set(a.origin, (o = { count: 0, actions: new Set(), reasons: new Map() }));
    o.count += a.count;
    o.actions.add(a.action);
    o.reasons.set(a.reason, (o.reasons.get(a.reason) ?? 0) + a.count);
  }
  return [...byOrigin]
    .map(([origin, o]) => ({
      origin,
      count: o.count,
      actions: [...o.actions].join(", "),
      reasons: [...o.reasons].map(([reason, count]) => ({ reason, count })).sort((a, b) => b.count - a.count),
    }))
    .sort((a, b) => b.count - a.count);
});

const appsec = computed(() => stats.value?.appsec);
const appsecRules = computed(() => (appsec.value?.rules ?? []).slice(0, 20));

const scenarios = computed(() => [...(stats.value?.alerts ?? [])].sort((a, b) => b.count - a.count).slice(0, 20));

const toolContainer = useToolContainer();
const machines = computed(() =>
  (stats.value?.machines ?? []).map((m) => {
    const lastAt = new Date(m.lastAt).getTime();
    const silent = Date.now() - lastAt > HEARTBEAT_TIMEOUT_MS;
    // "localhost" is the engine next to the LAPI, on srvproxy.
    const container = toolContainer("crowdsec", m.name === "localhost" ? "srvproxy" : m.name);
    return { name: m.name, lastAt, silent, logs: container ? logsAround(container, silent ? lastAt : undefined) : undefined };
  }),
);
const selectedMachine = computed(() => queryString(route.query.machine));
useScrollToSelected(selectedMachine, stats, (name) => `machine-${name}`);

/** "3h59m30.123s" as "3h59m": the seconds only matter in the last minute. */
function shortDuration(value: string): string {
  const match = /^(?:(\d+)h)?(?:(\d+)m)?(?:([\d.]+)s)?$/.exec(value);
  if (!match) return value;
  const [, h, m, s] = match;
  if (h) return `${h}h${m ? `${m.padStart(2, "0")}m` : ""}`;
  if (m) return `${m}m`;
  return `${Math.floor(Number(s ?? 0))}s`;
}

watchEffect(() => setTitle(t("homelab.security.title")));
</script>
