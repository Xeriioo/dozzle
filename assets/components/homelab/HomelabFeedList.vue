<template>
  <!-- The unified feed: one row per thing that fires, whoever raised it. The row
       leads to where the problem lives; the logs button to what the tool that saw
       it wrote at that time. Severity rides on the icon, the panel stays neutral. -->
  <div class="border-base-content/15 bg-base-200/40 divide-base-content/10 divide-y rounded-lg border" data-homelab-feed>
    <div
      v-for="item in items"
      :key="item.id"
      class="hover:bg-base-300/60 relative flex items-center gap-3 px-4 py-3 transition-colors"
      :data-feed-item="item.id"
    >
      <span class="flex size-8 shrink-0 items-center justify-center rounded-full" :class="TONE_CIRCLE[item.severity]">
        <mdi:check v-if="item.severity === 'resolved'" class="size-4" />
        <HomelabSourceIcon v-else :source="item.source" class="size-4" />
      </span>
      <div class="min-w-0 flex-1">
        <RouterLink :to="item.to" class="flex min-w-0 items-center gap-2 after:absolute after:inset-0">
          <span class="truncate text-sm font-semibold">{{ item.title }}</span>
          <span class="text-base-content/40">·</span>
          <span class="truncate font-mono text-sm">{{ item.subject }}</span>
        </RouterLink>
        <p class="text-base-content/50 truncate text-xs">
          {{ $t(`homelab.source.${item.source}`) }}
          <template v-if="item.detail">
            <span class="text-base-content/30"> · </span>
            <span class="text-base-content/70">{{ item.detail }}</span>
          </template>
        </p>
      </div>
      <span class="text-base-content/50 shrink-0 text-end text-xs tabular-nums max-sm:hidden">
        <RelativeTime v-if="item.at" :date="new Date(item.at)" narrow />
      </span>
      <RouterLink
        v-if="item.logs"
        :to="item.logs"
        class="btn btn-ghost btn-xs relative z-10 shrink-0"
        :title="$t('homelab.logs-at-time')"
        data-feed-logs
      >
        <mdi:text-box-search-outline class="size-4" />
        <span class="max-sm:hidden">{{ $t("homelab.logs") }}</span>
      </RouterLink>
    </div>
  </div>
</template>

<script lang="ts" setup>
import HomelabSourceIcon from "@/components/homelab/HomelabSourceIcon.vue";
import type { FeedItem } from "@/composable/homelab/alertFeed";
import { TONE_CIRCLE } from "@/composable/homelab/homelab";

defineProps<{ items: FeedItem[] }>();
</script>
