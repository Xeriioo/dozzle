<template>
  <PageWithLinks>
    <section data-homelab-page="overview">
      <div class="mb-6 flex flex-wrap items-end gap-3">
        <div class="min-w-0 flex-1">
          <h2 class="text-2xl font-bold">{{ $t("homelab.overview.title") }}</h2>
          <p class="text-base-content/60" data-overview-verdict>
            <template v-if="!loaded">{{ $t("homelab.loading") }}</template>
            <template v-else-if="!active.length">{{ $t("homelab.overview.all-fine") }}</template>
            <template v-else>{{ $t("homelab.overview.needs-attention", active.length) }}</template>
          </p>
        </div>
      </div>

      <div class="mb-8 grid gap-4 sm:grid-cols-2 xl:grid-cols-5" data-overview-tiles>
        <HomelabDomainTile
          v-for="tile in tiles"
          :key="tile.source"
          :to="tile.to"
          :source="tile.source"
          :title="$t(`homelab.source.${tile.source}`)"
          :tone="tile.tone"
          :value="tile.value"
          :caption="tile.caption"
        >
          {{ tile.note }}
        </HomelabDomainTile>
      </div>

      <div class="mb-2 flex items-center gap-3">
        <h3 class="text-base-content/60 flex-1 text-xs font-semibold tracking-wide uppercase">
          {{ $t("homelab.overview.attention") }}
        </h3>
        <RouterLink :to="{ name: '/alerts' }" class="link link-hover text-base-content/60 text-xs">
          {{ $t("homelab.overview.all-alerts") }}
        </RouterLink>
      </div>
      <p v-if="!loaded" class="text-base-content/60 text-sm">{{ $t("homelab.loading") }}</p>
      <div
        v-else-if="!active.length"
        class="border-base-content/15 bg-base-200/40 flex items-center gap-3 rounded-lg border px-4 py-3"
      >
        <span class="flex size-8 shrink-0 items-center justify-center rounded-full" :class="TONE_CIRCLE.ok">
          <mdi:check class="size-4" />
        </span>
        <span class="text-sm">{{ $t("homelab.overview.nothing") }}</span>
      </div>
      <template v-else>
        <HomelabFeedList :items="active.slice(0, MAX_ROWS)" />
        <RouterLink
          v-if="active.length > MAX_ROWS"
          :to="{ name: '/alerts' }"
          class="link link-hover text-base-content/60 mt-2 block text-xs"
        >
          {{ $t("homelab.overview.more", { n: active.length - MAX_ROWS }) }}
        </RouterLink>
      </template>
    </section>
  </PageWithLinks>
</template>

<script lang="ts" setup>
import type { RouteLocationRaw } from "vue-router";
import HomelabDomainTile from "@/components/homelab/HomelabDomainTile.vue";
import HomelabFeedList from "@/components/homelab/HomelabFeedList.vue";
import { useAlertFeed, type FeedSource } from "@/composable/homelab/alertFeed";
import { useBeszelHosts } from "@/composable/hosts/beszelHosts";
import { DOMAIN_ROUTES, TONE_CIRCLE, useHomelabReport, type DomainName, type Tone } from "@/composable/homelab/homelab";

const MAX_ROWS = 8;

type Tile = { source: FeedSource; to: RouteLocationRaw; tone: Tone; value?: string; caption: string; note?: string };

const { t } = useI18n();
const { active, loaded } = useAlertFeed();
const { report } = useHomelabReport();
const { enabled: beszelOn, systems, alerts, loaded: beszelLoaded, failed: beszelFailed } = useBeszelHosts();
const { visibleContainers } = storeToRefs(useContainerStore());

const DOMAIN_CAPTIONS: Record<DomainName, string> = {
  storage: "homelab.overview.pools",
  backups: "homelab.overview.backups",
  security: "homelab.overview.decisions",
};

function domainTile(name: DomainName): Tile | undefined {
  const domain = report.value.domains[name];
  if (!config.homelab?.[name]) return undefined;
  if (!domain) return { source: name, to: { name: DOMAIN_ROUTES[name] }, tone: "unknown", caption: t("homelab.loading") };
  const tone: Tone = domain.status === "ok" ? "ok" : domain.status;
  const bad = name === "security" ? 0 : domain.bad;
  return {
    source: name,
    // A problem leads to what is wrong; a healthy domain to its page.
    to: bad ? { name: "/alerts", query: { source: name } } : { name: DOMAIN_ROUTES[name] },
    tone,
    value: domain.status === "unknown" ? "–" : bad ? `${bad}/${domain.total}` : `${domain.total}`,
    caption: t(bad ? "homelab.overview.need-attention" : DOMAIN_CAPTIONS[name], domain.total),
    note: domain.error
      ? t("homelab.overview.source-down")
      : domain.stale
        ? t("homelab.overview.stale")
        : undefined,
  };
}

const tiles = computed<Tile[]>(() => {
  const out: Tile[] = [];

  if (beszelOn) {
    const down = systems.value.filter((s) => s.status === "down").length;
    const firing = alerts.value.active.length;
    out.push({
      source: "machines",
      to: { name: "/hosts/" },
      tone: !beszelLoaded.value ? "unknown" : beszelFailed.value ? "unknown" : down ? "critical" : firing ? "warning" : "ok",
      value: beszelLoaded.value ? `${systems.value.length - down}/${systems.value.length}` : "–",
      caption: t("homelab.overview.machines-up"),
      note: firing ? t("homelab.overview.alerts-firing", firing) : undefined,
    });
  }

  const containers = visibleContainers.value;
  const running = containers.filter((c) => c.state === "running").length;
  const unhealthy = containers.filter((c) => c.health === "unhealthy").length;
  const broken = containers.filter((c) => c.state === "restarting" || c.state === "dead").length;
  out.push({
    source: "containers",
    to: unhealthy || broken ? { name: "/alerts", query: { source: "containers" } } : { name: "/" },
    tone: broken ? "critical" : unhealthy ? "warning" : "ok",
    value: `${running}`,
    caption: t("homelab.overview.running", { total: containers.length }),
    note:
      unhealthy || broken ? t("homelab.overview.containers-bad", unhealthy + broken) : undefined,
  });

  for (const name of ["storage", "backups", "security"] as const) {
    const tile = domainTile(name);
    if (tile) out.push(tile);
  }
  return out;
});

watchEffect(() => setTitle(t("homelab.overview.title")));
</script>
