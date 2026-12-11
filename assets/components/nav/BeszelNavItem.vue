<template>
  <!-- The way into the Beszel hosts page, above the container tree. The count
       is what fires right now, and only shows when something does. -->
  <ul class="mb-2 shrink-0 space-y-px" data-beszel-nav>
    <NavItem :to="{ name: '/hosts/' }" :label="$t('beszel.nav')">
      <template #icon><mdi:server-network class="size-4 opacity-70" /></template>
      <template v-if="alerts.active.length" #trailing>
        <span class="status-pill status-pill-error" :title="$t('beszel.alerts-active', alerts.active.length)">
          {{ alerts.active.length }}
        </span>
      </template>
    </NavItem>
  </ul>
</template>

<script lang="ts" setup>
import { useBeszelHosts } from "@/composable/hosts/beszelHosts";

const { alerts } = useBeszelHosts();
</script>
