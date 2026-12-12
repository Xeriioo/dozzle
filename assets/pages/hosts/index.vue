<template>
  <PageWithLinks>
    <section data-beszel-hosts>
      <div class="mb-6 flex flex-wrap items-end gap-3">
        <div class="min-w-0 flex-1">
          <h2 class="text-2xl font-bold">{{ $t("beszel.title") }}</h2>
          <p class="text-base-content/60">{{ $t("beszel.subtitle") }}</p>
        </div>
        <div v-if="enabled && systems.length" class="join shrink-0" data-view-toggle>
          <button
            v-for="option in VIEWS"
            :key="option.value"
            class="btn btn-sm join-item border-base-content/20"
            :class="{ 'btn-active': view === option.value }"
            :aria-pressed="view === option.value"
            :title="$t(option.label)"
            @click="view = option.value"
          >
            <component :is="option.icon" class="size-4" />
            <span class="max-sm:hidden">{{ $t(option.label) }}</span>
          </button>
        </div>
      </div>

      <EmptyState v-if="!enabled" :title="$t('beszel.disabled')" :hint="$t('beszel.disabled-hint')">
        <template #icon><mdi:server-off class="size-5" /></template>
      </EmptyState>

      <template v-else>
        <InlineNotice v-if="failed && systems.length" type="warning" class="mb-6">
          {{ $t("beszel.failed-stale") }}
        </InlineNotice>

        <!-- What fires now leads the page: it is the reason to open it. -->
        <template v-if="alerts.active.length">
          <h3 class="text-base-content/60 mb-2 text-xs font-semibold tracking-wide uppercase">
            {{ $t("beszel.alerts-active", alerts.active.length) }}
          </h3>
          <BeszelAlertList :alerts="alerts.active" class="mb-8" />
        </template>

        <p v-if="!loaded" class="text-base-content/60 text-sm">{{ $t("beszel.loading") }}</p>
        <EmptyState v-else-if="failed && !systems.length" :title="$t('beszel.failed')" :hint="$t('beszel.failed-hint')">
          <template #icon><mdi:lan-disconnect class="size-5" /></template>
          <template #actions>
            <button class="btn btn-sm" @click="refresh()">{{ $t("beszel.retry") }}</button>
          </template>
        </EmptyState>
        <EmptyState v-else-if="!systems.length" :title="$t('beszel.empty')" :hint="$t('beszel.empty-hint')">
          <template #icon><mdi:server-network class="size-5" /></template>
        </EmptyState>

        <BeszelHostsTable v-else-if="view === 'table'" :systems="systems" :alert-counts="alertCounts" />
        <div v-else class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3" data-beszel-grid>
          <BeszelHostCard
            v-for="system in systems"
            :key="system.id"
            :system="system"
            :alert-count="alertCounts[system.id] ?? 0"
          />
        </div>

        <template v-if="loaded && systems.length">
          <h3 class="text-base-content/60 mt-10 mb-2 text-xs font-semibold tracking-wide uppercase">
            {{ $t("beszel.alerts-history") }}
          </h3>
          <BeszelAlertList v-if="alerts.history.length" :alerts="alerts.history" />
          <p v-else class="text-base-content/60 text-sm">{{ $t("beszel.no-alerts") }}</p>
          <p class="text-base-content/40 mt-2 text-xs">{{ $t("beszel.alerts-ownership-note") }}</p>
        </template>
      </template>
    </section>
  </PageWithLinks>
</template>

<script lang="ts" setup>
import BeszelAlertList from "@/components/hosts/BeszelAlertList.vue";
import BeszelHostCard from "@/components/hosts/BeszelHostCard.vue";
import BeszelHostsTable from "@/components/hosts/BeszelHostsTable.vue";
import { useBeszelHosts } from "@/composable/hosts/beszelHosts";
import MdiTable from "~icons/mdi/table";
import MdiViewGrid from "~icons/mdi/view-grid-outline";

const { t } = useI18n();
const { enabled, systems, alerts, loaded, failed, refresh } = useBeszelHosts();

// Cards or Beszel's table, remembered per browser.
const VIEWS = [
  { value: "grid", label: "beszel.view-grid", icon: MdiViewGrid },
  { value: "table", label: "beszel.view-table", icon: MdiTable },
] as const;
const view = useStorage<"grid" | "table">("DOZZLE_BESZEL_VIEW", "grid");

const alertCounts = computed(() => {
  const counts: Record<string, number> = {};
  for (const alert of alerts.value.active) counts[alert.systemId] = (counts[alert.systemId] ?? 0) + 1;
  return counts;
});

watchEffect(() => setTitle(t("beszel.title")));
</script>
