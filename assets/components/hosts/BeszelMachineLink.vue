<template>
  <!-- From a Dozzle host to the Beszel machine page behind it. Renders nothing
       without a hub, or when no system maps to the host. -->
  <router-link
    v-if="machine"
    :to="machineRoute(machine.id)"
    :class="nav ? 'icon-btn nav-btn' : 'btn btn-ghost btn-xs gap-1 font-normal'"
    :title="$t('beszel.open-machine', { name: machine.name })"
    :aria-label="$t('beszel.open-machine', { name: machine.name })"
    data-machine-link
    @click.stop
  >
    <mdi:monitor-dashboard class="size-4" />
    <span v-if="!nav" class="max-md:hidden">{{ $t("beszel.machine") }}</span>
  </router-link>
</template>

<script lang="ts" setup>
import { machineRoute, useMachineFor } from "@/composable/hosts/beszelHosts";

const { hostId, nav = false } = defineProps<{ hostId?: string; nav?: boolean }>();
const machine = useMachineFor(() => hostId);
</script>
