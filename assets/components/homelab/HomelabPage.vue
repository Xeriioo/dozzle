<template>
  <!-- The frame every supervision page shares, so loading, failure and stale data
       look the same everywhere and the header and footer never move between states. -->
  <PageWithLinks>
    <section :data-homelab-page="source">
      <div class="mb-6 flex flex-wrap items-end gap-3">
        <div class="min-w-0 flex-1">
          <h2 class="text-2xl font-bold">{{ title }}</h2>
          <p class="text-base-content/60">{{ subtitle }}</p>
        </div>
        <div class="flex shrink-0 flex-wrap items-center gap-2">
          <slot name="actions" />
          <a
            v-if="link"
            :href="link"
            target="_blank"
            rel="noopener noreferrer"
            class="btn btn-sm border-base-content/20"
            data-open-tool
          >
            {{ $t("homelab.open-in", { tool: toolName }) }}
            <mdi:open-in-new class="size-3.5 opacity-40" />
          </a>
        </div>
      </div>

      <EmptyState v-if="!enabled" :title="$t('homelab.not-configured')" :hint="$t('homelab.not-configured-hint')">
        <template #icon><HomelabSourceIcon :source="source" class="size-5" /></template>
      </EmptyState>
      <p v-else-if="!loaded" class="text-base-content/60 text-sm">{{ $t("homelab.loading") }}</p>
      <EmptyState v-else-if="error && !hasData" :title="$t('homelab.failed', { tool: toolName })" :hint="error">
        <template #icon><mdi:lan-disconnect class="size-5" /></template>
        <template #actions>
          <button class="btn btn-sm" @click="$emit('retry')">{{ $t("homelab.retry") }}</button>
        </template>
      </EmptyState>
      <template v-else>
        <InlineNotice v-if="error || stale" type="warning" class="mb-6" data-homelab-stale>
          {{ $t("homelab.stale", { tool: toolName }) }}
          <span v-if="error" class="text-base-content/60 block text-xs">{{ error }}</span>
        </InlineNotice>
        <slot />
      </template>

      <p
        v-if="enabled && loaded && (fetchedAt || updated)"
        class="text-base-content/40 mt-8 flex flex-wrap gap-x-3 text-xs"
        data-homelab-source
      >
        <span>{{ $t("homelab.source-line", { tool: toolName }) }}</span>
        <span v-if="updated">
          {{ $t("homelab.written") }} <RelativeTime :date="new Date(updated)" narrow />
        </span>
        <span v-if="fetchedAt">
          {{ $t("homelab.read") }} <RelativeTime :date="new Date(fetchedAt)" narrow />
        </span>
      </p>
    </section>
  </PageWithLinks>
</template>

<script lang="ts" setup>
import HomelabSourceIcon from "@/components/homelab/HomelabSourceIcon.vue";
import type { FeedSource } from "@/composable/homelab/alertFeed";
import { toolLink } from "@/composable/homelab/homelab";

const { tool } = defineProps<{
  title: string;
  subtitle: string;
  source: FeedSource;
  /** The tool behind the page: its name in the copy and its key in DOZZLE_HOMELAB_LINKS. */
  tool: string;
  enabled: boolean;
  loaded: boolean;
  hasData: boolean;
  error?: string;
  stale?: boolean;
  /** When Dozzle last read the source, ms. */
  fetchedAt?: number;
  /** When the source last wrote its data, ms. */
  updated?: number;
}>();
defineEmits<{ retry: [] }>();

const TOOL_NAMES: Record<string, string> = {
  glance: "Glance",
  backrest: "Backrest",
  crowdsec: "CrowdSec",
  beszel: "Beszel",
  dozzle: "Dozzle",
};
const toolName = computed(() => TOOL_NAMES[tool] ?? tool);
const link = computed(() => toolLink(tool));
</script>
