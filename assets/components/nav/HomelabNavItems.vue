<template>
  <!-- The supervision pages, above the container tree with the machines. The
       overview carries the one count that matters: how many things need a look. -->
  <ul class="mb-2 shrink-0 space-y-px" data-homelab-nav>
    <NavItem :to="{ name: '/overview' }" :label="$t('homelab.overview.title')">
      <template #icon><mdi:view-dashboard-outline class="size-4 opacity-70" /></template>
      <template v-if="problems" #trailing>
        <span class="status-pill" :class="critical ? 'status-pill-error' : 'status-pill-warning'">
          {{ problems }}
        </span>
      </template>
    </NavItem>
    <NavItem :to="{ name: '/alerts' }" :label="$t('homelab.alerts.title')">
      <template #icon><mdi:bell-ring-outline class="size-4 opacity-70" /></template>
    </NavItem>
    <NavItem v-if="config.homelab?.storage" :to="{ name: '/storage' }" :label="$t('homelab.storage.title')">
      <template #icon><HomelabSourceIcon source="storage" class="size-4 opacity-70" /></template>
    </NavItem>
    <NavItem v-if="config.homelab?.backups" :to="{ name: '/backups' }" :label="$t('homelab.backups.title')">
      <template #icon><HomelabSourceIcon source="backups" class="size-4 opacity-70" /></template>
    </NavItem>
    <NavItem v-if="config.homelab?.security" :to="{ name: '/security' }" :label="$t('homelab.security.title')">
      <template #icon><HomelabSourceIcon source="security" class="size-4 opacity-70" /></template>
    </NavItem>
  </ul>
</template>

<script lang="ts" setup>
import HomelabSourceIcon from "@/components/homelab/HomelabSourceIcon.vue";
import { useHomelabReport } from "@/composable/homelab/homelab";

const { report } = useHomelabReport();
const problems = computed(() => report.value.issues.length);
const critical = computed(() => report.value.issues.some((i) => i.severity === "critical"));
</script>
