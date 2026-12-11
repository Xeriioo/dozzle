/**
 * @vitest-environment jsdom
 */
import { describe, expect, test, vi } from "vitest";
import { computed, nextTick, ref } from "vue";

vi.mock("@/stores/config", () => ({
  __esModule: true,
  default: { cloudUrl: "https://cloud.example", hosts: [], beszelMetrics: true },
}));
vi.mock("@/stores/settings", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/stores/settings")>()),
  collapseRail: ref(false),
}));
vi.mock("@/composable/ui/media", () => ({ isMobile: ref(false) }));
vi.mock("@/composable/cloud/cloudSurface", () => ({ useCloudSurface: () => ({ linked: computed(() => false) }) }));
vi.mock("@/composable/cloud/cloudScope", () => ({ useCloudScope: () => ({ containers: computed(() => []) }) }));
vi.stubGlobal("trackUsage", vi.fn());

import { useCloudRail } from "./cloudRail";

describe("cloudRail with Beszel metrics", () => {
  test("an unlinked instance offers the metrics panel and nothing else", async () => {
    const rail = useCloudRail();
    expect(rail.available.value).toBe(false);
    expect(rail.metricsOnly.value).toBe(true);
    expect(rail.shown.value).toBe(true);

    rail.openCloud(true);
    await nextTick();
    expect(rail.panel.value).toBe("metrics");
    rail.closeRail();
  });
});
