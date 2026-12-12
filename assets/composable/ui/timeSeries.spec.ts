import { describe, expect, it } from "vitest";
import {
  areaPath,
  colorFor,
  linePath,
  nearestIndex,
  niceStep,
  seriesRuns,
  stackValues,
  timeTicks,
  valueTicks,
  type Point,
} from "./timeSeries";

// The y of the cubic segment from p0 to p3 with controls p1, p2 at parameter s.
const bezierY = (y0: number, y1: number, y2: number, y3: number, s: number) =>
  (1 - s) ** 3 * y0 + 3 * (1 - s) ** 2 * s * y1 + 3 * (1 - s) * s ** 2 * y2 + s ** 3 * y3;

describe("linePath", () => {
  it("draws nothing for no points and a straight line for two", () => {
    expect(linePath([])).toBe("");
    expect(linePath([[0, 10], [10, 20]])).toBe("M0,10L10,20");
  });

  it("never overshoots a flat run next to a step", () => {
    const points: Point[] = [
      [0, 50],
      [10, 50],
      [20, 10],
      [30, 10],
    ];
    const path = linePath(points);
    const segments = [...path.matchAll(/C([\d.-]+),([\d.-]+) ([\d.-]+),([\d.-]+) ([\d.-]+),([\d.-]+)/g)];
    expect(segments).toHaveLength(3);
    let y0 = 50;
    for (const seg of segments) {
      const [c1, c2, end] = [Number(seg[2]), Number(seg[4]), Number(seg[6])];
      for (let s = 0; s <= 1; s += 0.1) {
        const y = bezierY(y0, c1, c2, end, s);
        expect(y).toBeGreaterThanOrEqual(10 - 1e-6);
        expect(y).toBeLessThanOrEqual(50 + 1e-6);
      }
      y0 = end;
    }
    // The flat stretches stay flat.
    expect(segments[0][2]).toBe("50");
    expect(segments[2][4]).toBe("10");
  });
});

describe("areaPath", () => {
  it("closes the band back along the bottom edge", () => {
    const path = areaPath(
      [
        [0, 10],
        [10, 5],
        [20, 8],
      ],
      [
        [0, 30],
        [10, 30],
        [20, 30],
      ],
    );
    expect(path.startsWith("M0,10C")).toBe(true);
    expect(path).toContain("L20,30C");
    expect(path.endsWith("0,30Z")).toBe(true);
  });

  it("needs two points", () => {
    expect(areaPath([[0, 1]], [[0, 2]])).toBe("");
  });
});

describe("seriesRuns", () => {
  it("breaks on a missing value and on a long silence", () => {
    const times = [0, 10, 20, 30, 100, 110];
    const values = [1, 2, null, 4, 5, 6];
    expect(seriesRuns(times, (i) => values[i] !== null, 25)).toEqual([[0, 1], [3], [4, 5]]);
  });
});

describe("stackValues", () => {
  it("adds each series on top of the ones before it", () => {
    expect(
      stackValues([
        [1, 2, null],
        [3, null, 1],
      ]),
    ).toEqual([
      [1, 2, null],
      [4, null, 1],
    ]);
  });
});

describe("ticks", () => {
  it("picks round steps", () => {
    expect(niceStep(100, 4)).toBe(20);
    expect(niceStep(7, 4)).toBe(2);
    expect(valueTicks(87)).toEqual([0, 20, 40, 60, 80, 100]);
    expect(valueTicks(0)).toEqual([0, 0.2, 0.4, 0.6, 0.8, 1]);
  });

  it("steps bytes on binary units", () => {
    const gib = 1024 ** 3;
    expect(valueTicks(15.2 * gib, 4, true)).toEqual([0, 5 * gib, 10 * gib, 15 * gib, 20 * gib]);
  });

  it("puts time ticks on round local times", () => {
    const from = Date.UTC(2026, 0, 1, 10, 7);
    const ticks = timeTicks(from, from + 3_600_000, 6);
    expect(ticks.length).toBeGreaterThanOrEqual(4);
    for (const t of ticks) expect(t % 600_000).toBe(0);
    expect(ticks[0]).toBeGreaterThanOrEqual(from);
  });
});

describe("nearestIndex", () => {
  it("finds the closest sample", () => {
    expect(nearestIndex([], 5)).toBe(-1);
    expect(nearestIndex([0, 10, 20], 14)).toBe(1);
    expect(nearestIndex([0, 10, 20], 16)).toBe(2);
    expect(nearestIndex([0, 10, 20], -5)).toBe(0);
  });
});

describe("colorFor", () => {
  it("is steady for a name", () => {
    expect(colorFor("traefik")).toBe(colorFor("traefik"));
    expect(colorFor("traefik")).toMatch(/^hsl\(\d+ 65% 55%\)$/);
  });
});
