<template>
  <!-- Beszel's alerts, read only: what fires now, or what fired lately. The
       severity rides on the icon; the panel stays neutral. -->
  <div
    class="divide-base-content/10 divide-y"
    :class="{ 'border-base-content/15 bg-base-200/40 rounded-lg border': !flush }"
    data-beszel-alerts
  >
    <component
      :is="(alert.systemId ? RouterLink : 'div') as Component"
      v-for="alert in alerts"
      :key="alert.id"
      :to="alert.systemId ? { name: '/hosts/[id]', params: { id: alert.systemId } } : undefined"
      class="flex items-center gap-3 px-4 py-3"
      :class="{ 'hover:bg-base-300/60 transition-colors': alert.systemId }"
    >
      <span
        class="flex size-8 shrink-0 items-center justify-center rounded-full"
        :class="resolved(alert) ? 'bg-base-content/5 text-base-content/50' : 'bg-error/10 text-error'"
      >
        <mdi:lan-disconnect v-if="alert.name === 'Status'" class="size-4" />
        <mdi:check v-else-if="resolved(alert)" class="size-4" />
        <mdi:bell-ring-outline v-else class="size-4" />
      </span>
      <div class="min-w-0 flex-1">
        <div class="flex min-w-0 items-center gap-2">
          <span class="truncate text-sm font-semibold">{{ label(alert.name) }}</span>
          <span class="text-base-content/40">·</span>
          <span class="truncate font-mono text-sm">{{ alert.system ?? alert.systemId }}</span>
        </div>
        <p class="text-base-content/50 truncate text-xs">
          <template v-if="alert.derived">{{ $t("beszel.alert-derived") }}</template>
          <template v-else-if="alert.name === 'Status'">{{ $t("beszel.alert-status-rule") }}</template>
          <template v-else>
            {{ $t("beszel.alert-threshold") }}
            <span class="text-base-content/80 font-mono">{{ threshold(alert) }}</span>
          </template>
        </p>
      </div>
      <span class="text-base-content/50 shrink-0 text-end text-xs tabular-nums">
        <template v-if="alert.resolved">
          {{ $t("beszel.alert-resolved") }} <RelativeTime :date="new Date(alert.resolved)" narrow />
        </template>
        <template v-else-if="alert.created && !alert.triggered && !alert.derived">
          <RelativeTime :date="new Date(alert.created)" narrow />
        </template>
        <span v-else class="status-pill status-pill-error">{{ $t("beszel.alert-firing") }}</span>
      </span>
    </component>
  </div>
</template>

<script lang="ts" setup>
import type { Component } from "vue";
import { RouterLink } from "vue-router";
import { beszelAlertLabel, beszelAlertUnit, type BeszelAlert } from "@/composable/hosts/beszelHosts";

// flush: rows only, for a list that sits inside a panel which already draws the border.
const { alerts, flush = false } = defineProps<{ alerts: BeszelAlert[]; flush?: boolean }>();

const { t } = useI18n();
const label = (name: string) => beszelAlertLabel(t, name);
const resolved = (alert: BeszelAlert) => !!alert.resolved;

// Beszel's own alert sheet: "above 80%", or "above 80% for 10 min" when the
// rule waits before it fires.
function threshold(alert: BeszelAlert) {
  const value = `> ${alert.value}${beszelAlertUnit(alert.name)}`;
  return alert.min ? `${value} · ${alert.min} min` : value;
}
</script>
