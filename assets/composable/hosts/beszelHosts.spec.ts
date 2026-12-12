import { describe, expect, test, vi } from "vitest";

vi.mock("@/stores/config", () => ({
  __esModule: true,
  default: { beszelMetrics: true },
  withBase: (path: string) => path,
}));

import {
  beszelAlertLabel,
  beszelAlertUnit,
  beszelDiskName,
  beszelUptime,
  fullestDiskPct,
  hottestSensor,
  type BeszelSnapshot,
  type BeszelSystem,
} from "./beszelHosts";

describe("beszelHosts helpers", () => {
  test("uptime keeps the two largest units", () => {
    expect(beszelUptime(undefined)).toBeUndefined();
    expect(beszelUptime(0)).toBeUndefined();
    expect(beszelUptime(59 * 60)).toBe("59m");
    expect(beszelUptime(3 * 3600 + 120)).toBe("3h 2m");
    expect(beszelUptime(9 * 86400 + 5 * 3600 + 60)).toBe("9d 5h");
  });

  test("pool UUIDs are cut to their first block", () => {
    expect(beszelDiskName("3badd5dd-6166-45d5-80fe-70ce50a04264")).toBe("3badd5dd");
    expect(beszelDiskName("/")).toBe("/");
    expect(beszelDiskName("data")).toBe("data");
  });

  test("disk usage is the fullest filesystem, else the root", () => {
    const base = { diskPct: 46 } as BeszelSystem;
    expect(fullestDiskPct(base)).toBe(46);
    const latest = {
      disks: [
        { name: "/", used: 46, total: 100 },
        { name: "pool", used: 71, total: 100 },
        { name: "empty", used: 0, total: 0 },
      ],
    } as BeszelSnapshot;
    expect(fullestDiskPct({ ...base, latest })).toBe(71);
  });

  test("hottest sensor wins", () => {
    expect(hottestSensor(undefined)).toBeUndefined();
    expect(hottestSensor({ cpu: 51.5, nvme: 38, pch: 60 })).toEqual({ name: "pch", value: 60 });
  });

  test("alert names map to translations, unknown ones pass through", () => {
    const t = (key: string) => `t:${key}`;
    expect(beszelAlertLabel(t, "LoadAvg5")).toBe("t:beszel.alert-name.load5");
    expect(beszelAlertLabel(t, "Battery")).toBe("t:beszel.alert-name.battery");
    expect(beszelAlertLabel(t, "FanSpeed")).toBe("FanSpeed");
    expect(beszelAlertUnit("Temperature")).toBe("°C");
    expect(beszelAlertUnit("CPU")).toBe("%");
    expect(beszelAlertUnit("LoadAvg1")).toBe("");
  });
});
