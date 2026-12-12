import { describe, expect, test, vi } from "vitest";

vi.mock("@/stores/config", () => ({
  __esModule: true,
  default: { beszelMetrics: true },
  withBase: (path: string) => path,
}));

import { beszelCharts, beszelFormat, containerCharts } from "./beszelCharts";
import type { BeszelHistory, BeszelPoint } from "./beszelHosts";

const t = (key: string, vars?: Record<string, unknown>) => (vars?.name ? `${key}(${vars.name})` : key);
const gib = 1024 ** 3;

const point = (t: number, extra: Partial<BeszelPoint> = {}): BeszelPoint => ({
  t,
  cpu: 10,
  memUsed: 2 * gib,
  memTotal: 8 * gib,
  memCache: 1 * gib,
  swapUsed: 0,
  swapTotal: 0,
  diskRead: 1,
  diskWrite: 2,
  netSent: 3,
  netRecv: 4,
  load: [0.5, 0.4, 0.3],
  disks: { "/": [10 * gib, 100 * gib], "/mnt/data": [1 * gib, 2 * gib] },
  diskIO: { "/mnt/data": [5, 6] },
  temps: { cpu: 40, nvme: 35 },
  ...extra,
});

const history = (extra: Partial<BeszelHistory> = {}): BeszelHistory => ({
  systemId: "abc",
  window: "1h",
  since: 0,
  until: 120_000,
  step: 60_000,
  points: [point(0), point(60_000)],
  containers: [
    { t: 0, c: { web: [1, 100, 10, 20], db: [5, 500, 1, 2] } },
    { t: 60_000, c: { web: [2, 100, 10, 20], db: [6, 500, 1, 2] } },
  ],
  ...extra,
});

describe("beszelCharts", () => {
  test("follows Beszel's page order and skips what the machine lacks", () => {
    const keys = beszelCharts(history(), t).map((c) => c.key);
    expect(keys).toEqual([
      "cpu",
      "docker-cpu",
      "memory",
      "docker-memory",
      "disk",
      "disk-io",
      "bandwidth",
      "docker-network",
      "load",
      "temps",
      "fs-usage:/mnt/data",
      "fs-io:/mnt/data",
    ]);
  });

  test("stacks memory under the total and leaves out an empty ARC", () => {
    const memory = beszelCharts(history(), t).find((c) => c.key === "memory")!;
    expect(memory.stacked).toBe(true);
    expect(memory.max).toBe(8 * gib);
    expect(memory.series.map((s) => s.key)).toEqual(["used", "cache"]);
  });

  test("puts the biggest container on top in Beszel's red and keeps its name for a link", () => {
    const cpu = beszelCharts(history(), t).find((c) => c.key === "docker-cpu")!;
    expect(cpu.series.map((s) => s.container)).toEqual(["web", "db"]);
    expect(cpu.series[1].values).toEqual([5, 6]);
    expect(cpu.series[1].color).toBe("hsl(0 62% 52%)");
    const net = beszelCharts(history(), t).find((c) => c.key === "docker-network")!;
    expect(net.series.find((s) => s.key === "web")!.values).toEqual([30, 30]);
    expect(net.series.find((s) => s.key === "web")!.extra?.[0]).toBe("↓20B/s ↑10B/s");
  });

  test("names an extra filesystem in its title", () => {
    const fs = beszelCharts(history(), t).find((c) => c.key === "fs-usage:/mnt/data")!;
    expect(fs.title).toBe("beszel.chart.fs-usage.title(/mnt/data)");
    expect(fs.max).toBe(2 * gib);
  });

  test("adds swap only when the machine has some", () => {
    const keys = beszelCharts(history({ points: [point(0, { swapTotal: gib, swapUsed: 1 })] }), t).map((c) => c.key);
    expect(keys).toContain("swap");
  });

  test("draws nothing from an empty window", () => {
    expect(beszelCharts(history({ points: [], containers: [] }), t)).toEqual([]);
  });
});

describe("containerCharts", () => {
  test("draws one container's cpu, memory and traffic", () => {
    const charts = containerCharts(history(), "web", t);
    expect(charts.map((c) => c.key)).toEqual(["container-cpu", "container-memory", "container-network"]);
    expect(charts[0].series[0].values).toEqual([1, 2]);
    expect(charts[1].series[0].values).toEqual([100, 100]);
    expect(charts[2].series.map((s) => s.values)).toEqual([
      [10, 10],
      [20, 20],
    ]);
  });

  test("draws nothing for a container Beszel never saw", () => {
    expect(containerCharts(history(), "ghost", t)).toEqual([]);
  });
});

describe("beszelFormat", () => {
  test("reads each unit", () => {
    expect(beszelFormat("pct").format(12.345)).toBe("12.35%");
    expect(beszelFormat("pct").tick(20)).toBe("20%");
    expect(beszelFormat("bytes").tick(2 * gib)).toBe("2G");
    expect(beszelFormat("temp").format(41.26)).toBe("41.3°C");
  });
});
