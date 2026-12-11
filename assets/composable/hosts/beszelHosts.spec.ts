import { describe, expect, test, vi } from "vitest";

vi.mock("@/stores/config", () => ({
  __esModule: true,
  default: { beszelMetrics: true },
  withBase: (path: string) => path,
}));

import { beszelAlertLabel, beszelAlertUnit, beszelUptime, hottestSensor } from "./beszelHosts";

describe("beszelHosts helpers", () => {
  test("uptime keeps the two largest units", () => {
    expect(beszelUptime(undefined)).toBeUndefined();
    expect(beszelUptime(0)).toBeUndefined();
    expect(beszelUptime(59 * 60)).toBe("59m");
    expect(beszelUptime(3 * 3600 + 120)).toBe("3h 2m");
    expect(beszelUptime(9 * 86400 + 5 * 3600 + 60)).toBe("9d 5h");
  });

  test("hottest sensor wins", () => {
    expect(hottestSensor(undefined)).toBeUndefined();
    expect(hottestSensor({ cpu: 51.5, nvme: 38, pch: 60 })).toEqual({ name: "pch", value: 60 });
  });

  test("alert names map to translations, unknown ones pass through", () => {
    const t = (key: string) => `t:${key}`;
    expect(beszelAlertLabel(t, "LoadAvg5")).toBe("t:beszel.alert-name.load5");
    expect(beszelAlertLabel(t, "Battery")).toBe("Battery");
    expect(beszelAlertUnit("Temperature")).toBe("°C");
    expect(beszelAlertUnit("CPU")).toBe("%");
    expect(beszelAlertUnit("LoadAvg1")).toBe("");
  });
});
