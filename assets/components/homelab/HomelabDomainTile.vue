<template>
  <!-- One domain on the overview: its state, its headline number, and the way
       into its page. The whole tile is the link. -->
  <RouterLink
    :to="to"
    class="border-base-content/15 bg-base-200/40 hover:bg-base-300/60 flex flex-col gap-3 rounded-lg border p-4 transition-colors"
    :data-domain-tile="source"
    :data-tone="tone"
  >
    <div class="flex items-center gap-3">
      <span class="flex size-9 shrink-0 items-center justify-center rounded-full" :class="TONE_CIRCLE[tone]">
        <HomelabSourceIcon :source="source" class="size-5" />
      </span>
      <span class="min-w-0 flex-1 truncate font-semibold">{{ title }}</span>
      <span class="status-pill shrink-0" :class="TONE_PILL[tone]">{{ $t(`homelab.tone.${tone}`) }}</span>
    </div>
    <div class="flex items-baseline gap-2">
      <span v-if="value !== undefined" class="font-mono text-2xl font-semibold tabular-nums">{{ value }}</span>
      <span class="text-base-content/60 truncate text-sm">{{ caption }}</span>
    </div>
    <p class="text-base-content/50 min-h-4 truncate text-xs">
      <slot />
    </p>
  </RouterLink>
</template>

<script lang="ts" setup>
import type { RouteLocationRaw } from "vue-router";
import HomelabSourceIcon from "@/components/homelab/HomelabSourceIcon.vue";
import type { FeedSource } from "@/composable/homelab/alertFeed";
import { TONE_CIRCLE, TONE_PILL, type Tone } from "@/composable/homelab/homelab";

defineProps<{
  to: RouteLocationRaw;
  source: FeedSource;
  title: string;
  tone: Tone;
  value?: string | number;
  caption: string;
}>();
</script>
