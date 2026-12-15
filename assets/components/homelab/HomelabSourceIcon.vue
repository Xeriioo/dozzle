<template>
  <!-- One glyph per domain, the same in the nav, the tiles, the feed and its filters. -->
  <component :is="ICONS[source]" />
</template>

<script lang="ts" setup>
import type { Component } from "vue";
import type { FeedSource } from "@/composable/homelab/alertFeed";
import MdiServerNetwork from "~icons/mdi/server-network";
import MdiDocker from "~icons/mdi/docker";
import MdiHarddisk from "~icons/mdi/harddisk";
import MdiBackupRestore from "~icons/mdi/backup-restore";
import MdiShieldHalfFull from "~icons/mdi/shield-half-full";
import MdiBellOutline from "~icons/mdi/bell-outline";

defineProps<{ source: FeedSource }>();

const ICONS: Record<FeedSource, Component> = {
  machines: MdiServerNetwork,
  containers: MdiDocker,
  storage: MdiHarddisk,
  backups: MdiBackupRestore,
  security: MdiShieldHalfFull,
  notifications: MdiBellOutline,
};
</script>
