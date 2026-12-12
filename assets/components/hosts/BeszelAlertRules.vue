<template>
  <!-- The Beszel account's alert rules on this machine, as Beszel's own alert
       sheet sets them: a switch per metric, a threshold and how long it must
       hold. Hidden for a user the server refuses (a container filter). -->
  <section v-if="!forbidden" class="border-base-content/15 bg-base-200/40 min-w-0 rounded-lg border" data-alert-rules>
    <header class="border-base-content/10 border-b p-4">
      <h3 class="text-sm font-semibold">{{ $t("beszel.rules.title") }}</h3>
      <p class="text-base-content/60 text-xs">{{ $t("beszel.rules.description") }}</p>
    </header>
    <p v-if="loading" class="text-base-content/60 p-4 text-sm">{{ $t("beszel.loading") }}</p>
    <p v-else-if="failed" class="text-base-content/60 p-4 text-sm">{{ $t("beszel.rules.failed") }}</p>
    <ul v-else class="divide-base-content/10 divide-y">
      <li v-for="kind in kinds" :key="kind.name" class="p-4" :data-rule="kind.name">
        <label class="flex items-center gap-3">
          <input
            type="checkbox"
            class="toggle toggle-sm toggle-primary"
            :checked="!!rules[kind.name]"
            :disabled="busy[kind.name]"
            @change="toggle(kind, $event.target as HTMLInputElement)"
          />
          <span class="min-w-0 flex-1">
            <span class="block text-sm font-medium">{{ beszelAlertLabel(t, kind.name) }}</span>
            <span class="text-base-content/60 block text-xs">{{ describe(kind) }}</span>
          </span>
          <span v-if="rules[kind.name]?.triggered" class="status-pill status-pill-error">
            {{ $t("beszel.alert-firing") }}
          </span>
        </label>
        <div v-if="rules[kind.name] && kind.max" class="mt-3 grid gap-3 ps-12 sm:grid-cols-2">
          <label class="flex flex-col gap-1 text-xs">
            <span class="text-base-content/60">
              {{ kind.below ? $t("beszel.rules.below") : $t("beszel.rules.above") }}
              <span class="text-base-content font-mono font-semibold">{{ draft[kind.name].value }}{{ kind.unit }}</span>
            </span>
            <input
              v-model.number="draft[kind.name].value"
              type="range"
              class="range range-xs"
              :min="kind.step"
              :max="kind.max"
              :step="kind.step"
              :disabled="busy[kind.name]"
              @change="save(kind)"
            />
          </label>
          <label class="flex flex-col gap-1 text-xs">
            <span class="text-base-content/60">
              {{ $t("beszel.rules.for") }}
              <span class="text-base-content font-mono font-semibold">{{ draft[kind.name].min }} min</span>
            </span>
            <input
              v-model.number="draft[kind.name].min"
              type="range"
              class="range range-xs"
              min="1"
              max="60"
              :disabled="busy[kind.name]"
              @change="save(kind)"
            />
          </label>
        </div>
        <p v-if="errors[kind.name]" class="text-error mt-2 ps-12 text-xs">{{ errors[kind.name] }}</p>
      </li>
    </ul>
  </section>
</template>

<script lang="ts" setup>
import {
  beszelAlertLabel,
  deleteBeszelAlertRule,
  fetchBeszelAlertRules,
  saveBeszelAlertRule,
  type BeszelAlertRule,
} from "@/composable/hosts/beszelHosts";

const { systemId, hasGpu = false } = defineProps<{ systemId: string; hasGpu?: boolean }>();
const { t } = useI18n();

// What Beszel's alert sheet offers, with its ranges. No max: the rule has no
// threshold, it fires on a change of state.
type Kind = { name: string; unit?: string; max?: number; step?: number; start?: number; below?: boolean };
const ALL: Kind[] = [
  { name: "Status" },
  { name: "CPU", unit: "%", max: 100, step: 1, start: 80 },
  { name: "Memory", unit: "%", max: 100, step: 1, start: 80 },
  { name: "Disk", unit: "%", max: 100, step: 1, start: 80 },
  { name: "Bandwidth", unit: " MB/s", max: 250, step: 1, start: 50 },
  { name: "Temperature", unit: "°C", max: 150, step: 1, start: 80 },
  { name: "LoadAvg1", max: 100, step: 0.1, start: 10 },
  { name: "LoadAvg5", max: 100, step: 0.1, start: 10 },
  { name: "LoadAvg15", max: 100, step: 0.1, start: 10 },
  { name: "CPUIOWait", unit: "%", max: 100, step: 1, start: 20 },
  { name: "CPUSteal", unit: "%", max: 100, step: 1, start: 20 },
  { name: "GPU", unit: "%", max: 100, step: 1, start: 80 },
  { name: "Battery", unit: "%", max: 100, step: 1, start: 20, below: true },
  { name: "ContainerHealth" },
];

const rules = ref<Record<string, BeszelAlertRule>>({});
const draft = reactive<Record<string, { value: number; min: number }>>({});
const busy = reactive<Record<string, boolean>>({});
const errors = reactive<Record<string, string>>({});
const loading = ref(true);
const failed = ref(false);
const forbidden = ref(false);

// GPU and battery only where they mean something, or where a rule already exists.
const kinds = computed(() =>
  ALL.filter((k) => (k.name === "GPU" ? hasGpu : k.name === "Battery" ? false : true) || rules.value[k.name]),
);

async function load() {
  loading.value = true;
  failed.value = false;
  try {
    const list = await fetchBeszelAlertRules(systemId);
    rules.value = Object.fromEntries(list.map((r) => [r.name, r]));
    for (const k of ALL) {
      const r = rules.value[k.name];
      draft[k.name] = { value: r?.value || k.start || 0, min: r?.min || 1 };
    }
  } catch (e) {
    if (e instanceof Error && e.message.includes("403")) forbidden.value = true;
    else failed.value = true;
  } finally {
    loading.value = false;
  }
}
watch(() => systemId, load, { immediate: true });

async function change(kind: Kind, work: () => Promise<void>) {
  busy[kind.name] = true;
  errors[kind.name] = "";
  try {
    await work();
  } catch (e) {
    errors[kind.name] = t("beszel.rules.save-failed", { reason: e instanceof Error ? e.message : String(e) });
  } finally {
    busy[kind.name] = false;
  }
}

function save(kind: Kind) {
  const rule = { name: kind.name, value: kind.max ? draft[kind.name].value : 0, min: draft[kind.name].min };
  return change(kind, async () => {
    await saveBeszelAlertRule(systemId, rule);
    rules.value = { ...rules.value, [kind.name]: { ...rules.value[kind.name], ...rule } };
  });
}

async function toggle(kind: Kind, input: HTMLInputElement) {
  if (input.checked) await save(kind);
  else
    await change(kind, async () => {
      await deleteBeszelAlertRule(systemId, kind.name);
      const rest = { ...rules.value };
      delete rest[kind.name];
      rules.value = rest;
    });
  // A refused change leaves the switch where the hub has it.
  input.checked = !!rules.value[kind.name];
}

function describe(kind: Kind) {
  if (kind.name === "Status") return t("beszel.rules.status-hint");
  if (kind.name === "ContainerHealth") return t("beszel.rules.health-hint");
  const rule = rules.value[kind.name];
  if (!rule) return t("beszel.rules.off");
  const value = `${rule.value}${kind.unit ?? ""}`;
  return t(kind.below ? "beszel.rules.summary-below" : "beszel.rules.summary", { value, min: rule.min });
}
</script>
