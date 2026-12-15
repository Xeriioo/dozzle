<template>
  <PageWithLinks>
    <section data-homelab-page="alerts">
      <div class="mb-6 flex flex-wrap items-end gap-3">
        <div class="min-w-0 flex-1">
          <h2 class="text-2xl font-bold">{{ $t("homelab.alerts.title") }}</h2>
          <p class="text-base-content/60">{{ $t("homelab.alerts.subtitle") }}</p>
        </div>
        <div class="join shrink-0" data-alert-state>
          <RouterLink
            v-for="option in STATES"
            :key="option"
            :to="{ query: { ...route.query, state: option === 'active' ? undefined : option } }"
            class="btn btn-sm join-item border-base-content/20"
            :class="{ 'btn-active': state === option }"
            :aria-pressed="state === option"
          >
            {{ $t(`homelab.alerts.state-${option}`) }}
          </RouterLink>
        </div>
      </div>

      <!-- One chip per source, with its count: a filter and a summary at once. -->
      <div class="mb-4 flex flex-wrap gap-2" data-alert-sources>
        <RouterLink
          v-for="s in sourceChips"
          :key="s.source"
          :to="{ query: { ...route.query, source: s.source === source ? undefined : s.source } }"
          class="btn btn-sm border-base-content/20 gap-1.5"
          :class="{ 'btn-active': s.source === source }"
          :aria-pressed="s.source === source"
          :data-source="s.source"
        >
          <HomelabSourceIcon :source="s.source" class="size-4 opacity-70" />
          {{ $t(`homelab.source.${s.source}`) }}
          <span class="font-mono text-xs opacity-60">{{ s.count }}</span>
        </RouterLink>
      </div>

      <InlineNotice v-if="reportFailed" type="warning" class="mb-4">{{ $t("homelab.alerts.report-failed") }}</InlineNotice>

      <p v-if="!loaded" class="text-base-content/60 text-sm">{{ $t("homelab.loading") }}</p>
      <EmptyState
        v-else-if="!shown.length"
        :title="state === 'active' ? $t('homelab.alerts.all-clear') : $t('homelab.alerts.empty')"
        :hint="source ? $t('homelab.alerts.filtered-hint') : undefined"
      >
        <template #icon><mdi:check class="size-5" /></template>
        <template v-if="source" #actions>
          <RouterLink :to="{ query: { ...route.query, source: undefined } }" class="btn btn-sm">
            {{ $t("homelab.alerts.clear-filter") }}
          </RouterLink>
        </template>
      </EmptyState>
      <HomelabFeedList v-else :items="shown" />

      <p class="text-base-content/40 mt-4 text-xs">{{ $t("homelab.alerts.note") }}</p>
    </section>
  </PageWithLinks>
</template>

<script lang="ts" setup>
import HomelabFeedList from "@/components/homelab/HomelabFeedList.vue";
import HomelabSourceIcon from "@/components/homelab/HomelabSourceIcon.vue";
import { FEED_SOURCES, useAlertFeed, type FeedSource } from "@/composable/homelab/alertFeed";

const STATES = ["active", "all"] as const;

const { t } = useI18n();
const route = useRoute();
const { items, loaded, reportFailed } = useAlertFeed();

const state = computed(() => (route.query.state === "all" ? "all" : "active"));
const source = computed(() =>
  FEED_SOURCES.includes(route.query.source as FeedSource) ? (route.query.source as FeedSource) : undefined,
);

const inState = computed(() => (state.value === "all" ? items.value : items.value.filter((i) => i.active)));
const shown = computed(() => (source.value ? inState.value.filter((i) => i.source === source.value) : inState.value));
const sourceChips = computed(() =>
  FEED_SOURCES.map((s) => ({ source: s, count: inState.value.filter((i) => i.source === s).length })).filter(
    (s) => s.count || s.source === source.value,
  ),
);

watchEffect(() => setTitle(t("homelab.alerts.title")));
</script>
