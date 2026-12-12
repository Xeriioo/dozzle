import type { TimeSeries } from "@/composable/ui/timeSeries";
import { formatBytes, formatRate } from "@/utils/format";
import { beszelDiskName, type BeszelHistory, type BeszelPoint } from "./beszelHosts";

// The machine page's charts, in the order Beszel's own system page draws them,
// built from one history answer. Pure: the page only lays them out.

/** Beszel's chart palette, so the same metric wears the same color in both apps. */
export const BESZEL_COLORS = {
  1: "hsl(220 70% 50%)",
  2: "hsl(160 60% 45%)",
  3: "hsl(30 80% 55%)",
  4: "hsl(280 65% 60%)",
  5: "hsl(340 75% 55%)",
} as const;

export type BeszelUnit = "pct" | "bytes" | "rate" | "load" | "temp" | "watts";

/** A container series carries the container's name, for a link to its logs. */
export type BeszelSeries = TimeSeries & { container?: string };

export type BeszelChart = {
  key: string;
  title: string;
  description: string;
  times: number[];
  series: BeszelSeries[];
  unit: BeszelUnit;
  kind: "area" | "line";
  stacked?: boolean;
  max?: number;
  /** Many series: a filter box, a total in the tooltip, sorted rows. */
  many?: boolean;
  legend?: boolean;
  /** Spans both columns. */
  wide?: boolean;
};

type T = (key: string, values?: Record<string, unknown>) => string;

const pct = (v: number) => `${v < 10 && v % 1 ? v.toFixed(1) : v.toFixed(0)}%`;
const bytes = (v: number) => formatBytes(v, { short: true, decimals: 2 });

/** How a unit's values read in a tooltip, and on the axis where it differs. */
export function beszelFormat(unit: BeszelUnit): { format: (v: number) => string; tick: (v: number) => string } {
  switch (unit) {
    case "pct":
      return { format: (v) => `${v.toFixed(2)}%`, tick: pct };
    case "bytes":
      return { format: bytes, tick: (v) => formatBytes(v, { short: true, decimals: 1 }) };
    case "rate":
      return { format: formatRate, tick: formatRate };
    case "load":
      return { format: (v) => v.toFixed(2), tick: (v) => String(Number(v.toFixed(2))) };
    case "temp":
      return { format: (v) => `${v.toFixed(1)}°C`, tick: (v) => `${Number(v.toFixed(1))}°C` };
    case "watts":
      return { format: (v) => `${v.toFixed(1)}W`, tick: (v) => `${Number(v.toFixed(1))}W` };
  }
}

const series = (
  key: string,
  label: string,
  color: string,
  values: (number | null)[],
  extra?: (string | undefined)[],
): BeszelSeries => ({ key, label, color, values, extra });

// Every name a map took over the window, in the order they first showed up.
const namesOf = (points: BeszelPoint[], of: (p: BeszelPoint) => object | undefined) => [
  ...new Set(points.flatMap((p) => Object.keys(of(p) ?? {}))),
];

/** Beszel's many-series palette: hues spread evenly by rank, starting at `offset`. */
export const rankColor = (rank: number, count: number, offset = 0) =>
  `hsl(${(offset + (rank * 360) / Math.max(1, count)) % 360} 62% 52%)`;

// Names ranked by their total over the window, biggest first.
const ranked = (names: string[], values: (name: string) => (number | null | undefined)[]) => {
  const sum = new Map(names.map((n) => [n, values(n).reduce<number>((a, b) => a + (b ?? 0), 0)]));
  return [...names].sort((a, b) => sum.get(b)! - sum.get(a)! || a.localeCompare(b));
};

const some = (s: BeszelSeries) => s.values.some((v) => v !== null && v > 0);

/** The charts for one window of one system. */
export function beszelCharts(history: BeszelHistory, t: T): BeszelChart[] {
  const points = history.points ?? [];
  const times = points.map((p) => p.t);
  const out: BeszelChart[] = [];
  const at = <V>(of: (p: BeszelPoint) => V | undefined | null) => points.map((p) => of(p) ?? null) as (V | null)[];
  const chart = (
    key: string,
    rest: Omit<BeszelChart, "key" | "title" | "description" | "times">,
    vars: Record<string, unknown> = {},
  ): BeszelChart => ({
    key,
    title: t(`beszel.chart.${key.replace(/:.*/, "")}.title`, vars),
    description: t(`beszel.chart.${key.replace(/:.*/, "")}.description`, vars),
    times,
    ...rest,
  });

  const docker = dockerCharts(history, t);

  if (points.length) {
    out.push(chart("cpu", { unit: "pct", kind: "area", series: [series("cpu", t("label.cpu"), BESZEL_COLORS[1], at((p) => p.cpu))] }));
  }
  if (docker.cpu) out.push(docker.cpu);

  if (points.length) {
    const memory = [
      series("used", t("beszel.series.used"), BESZEL_COLORS[2], at((p) => p.memUsed)),
      series("arc", t("beszel.series.arc"), "hsl(175 60% 45%)", at((p) => p.memArc)),
      series("cache", t("beszel.series.cache"), "hsl(160 60% 45% / 0.5)", at((p) => p.memCache)),
    ].filter((s, i) => i === 0 || some(s));
    const total = Math.max(0, ...points.map((p) => p.memTotal));
    out.push(
      chart("memory", { unit: "bytes", kind: "area", stacked: true, max: total || undefined, series: memory, legend: true }),
    );
  }
  if (docker.memory) out.push(docker.memory);

  const root = points.some((p) => p.disks?.["/"]);
  if (root) {
    const total = Math.max(0, ...points.map((p) => p.disks?.["/"]?.[1] ?? 0));
    out.push(
      chart("disk", {
        unit: "bytes",
        kind: "area",
        max: total || undefined,
        series: [series("used", t("beszel.series.used"), BESZEL_COLORS[4], at((p) => p.disks?.["/"]?.[0]))],
      }),
    );
  }
  if (points.length) {
    out.push(
      chart("disk-io", {
        unit: "rate",
        kind: "area",
        legend: true,
        series: [
          series("write", t("beszel.series.write"), BESZEL_COLORS[3], at((p) => p.diskWrite)),
          series("read", t("beszel.series.read"), BESZEL_COLORS[1], at((p) => p.diskRead)),
        ],
      }),
    );
    out.push(
      chart("bandwidth", {
        unit: "rate",
        kind: "area",
        legend: true,
        series: [
          series("sent", t("beszel.series.sent"), BESZEL_COLORS[5], at((p) => p.netSent)),
          series("recv", t("beszel.series.recv"), BESZEL_COLORS[2], at((p) => p.netRecv)),
        ],
      }),
    );
  }
  if (docker.network) out.push(docker.network);

  if (points.some((p) => p.swapTotal > 0)) {
    const total = Math.max(0, ...points.map((p) => p.swapTotal));
    out.push(
      chart("swap", {
        unit: "bytes",
        kind: "area",
        max: total,
        series: [series("used", t("beszel.series.used"), BESZEL_COLORS[2], at((p) => p.swapUsed))],
      }),
    );
  }
  if (points.length) {
    out.push(
      chart("load", {
        unit: "load",
        kind: "line",
        legend: true,
        series: [
          series("1", t("beszel.series.load", { n: 1 }), "hsl(271 81% 60%)", at((p) => p.load[0])),
          series("5", t("beszel.series.load", { n: 5 }), "hsl(217 91% 60%)", at((p) => p.load[1])),
          series("15", t("beszel.series.load", { n: 15 }), "hsl(25 95% 53%)", at((p) => p.load[2])),
        ],
      }),
    );
  }

  const sensors = namesOf(points, (p) => p.temps).sort();
  if (sensors.length) {
    out.push(
      chart("temps", {
        unit: "temp",
        kind: "line",
        legend: true,
        many: sensors.length > 4,
        wide: true,
        series: ranked(sensors, (name) => at((p) => p.temps?.[name])).map((name, rank, all) =>
          series(name, name, rankColor(rank, all.length), at((p) => p.temps?.[name])),
        ),
      }),
    );
  }

  const gpus = namesOf(points, (p) => p.gpus);
  if (gpus.length) {
    const gpu = (key: string, unit: BeszelUnit, of: (g: NonNullable<BeszelPoint["gpus"]>[string]) => number | undefined) => {
      const list = gpus.map((name, i) =>
        series(name, name, rankColor(i, gpus.length, 226), at((p) => (p.gpus?.[name] ? of(p.gpus[name]) : null))),
      );
      if (list.some(some)) out.push(chart(key, { unit, kind: "line", legend: true, series: list }));
    };
    gpu("gpu", "pct", (g) => g.usage);
    gpu("gpu-memory", "bytes", (g) => g.memUsed);
    gpu("gpu-power", "watts", (g) => g.power);
  }

  // Every other filesystem and pool: its usage, then its throughput.
  const extra = [
    ...new Set([
      ...namesOf(points, (p) => p.disks).filter((n) => n !== "/"),
      ...namesOf(points, (p) => p.diskIO),
    ]),
  ];
  for (const name of extra) {
    const vars = { name: beszelDiskName(name) };
    if (points.some((p) => p.disks?.[name])) {
      const total = Math.max(0, ...points.map((p) => p.disks?.[name]?.[1] ?? 0));
      out.push(
        chart(
          `fs-usage:${name}`,
          {
            unit: "bytes",
            kind: "area",
            max: total || undefined,
            series: [series("used", t("beszel.series.used"), BESZEL_COLORS[4], at((p) => p.disks?.[name]?.[0]))],
          },
          vars,
        ),
      );
    }
    if (points.some((p) => p.diskIO?.[name])) {
      out.push(
        chart(
          `fs-io:${name}`,
          {
            unit: "rate",
            kind: "area",
            legend: true,
            series: [
              series("write", t("beszel.series.write"), BESZEL_COLORS[3], at((p) => p.diskIO?.[name]?.[1])),
              series("read", t("beszel.series.read"), BESZEL_COLORS[1], at((p) => p.diskIO?.[name]?.[0])),
            ],
          },
          vars,
        ),
      );
    }
  }
  return out;
}

/**
 * One container's own history, for the container page's metrics rail: its CPU,
 * memory and traffic, drawn like the machine page draws the machine.
 */
export function containerCharts(history: BeszelHistory, name: string, t: T): BeszelChart[] {
  const records = (history.containers ?? []).filter((r) => r.c?.[name]);
  if (!records.length) return [];
  const times = records.map((r) => r.t);
  const at = (i: number) => records.map((r) => r.c[name][i]);
  const chart = (key: string, title: string, rest: Omit<BeszelChart, "key" | "title" | "description" | "times">) => ({
    key,
    title,
    description: "",
    times,
    ...rest,
  });
  return [
    chart("container-cpu", t("label.cpu"), {
      unit: "pct",
      kind: "area",
      series: [series("cpu", t("label.cpu"), BESZEL_COLORS[1], at(0))],
    }),
    chart("container-memory", t("beszel.memory"), {
      unit: "bytes",
      kind: "area",
      series: [series("used", t("beszel.series.used"), BESZEL_COLORS[2], at(1))],
    }),
    chart("container-network", t("label.network"), {
      unit: "rate",
      kind: "area",
      legend: true,
      series: [
        series("sent", t("beszel.series.sent"), BESZEL_COLORS[5], at(2)),
        series("recv", t("beszel.series.recv"), BESZEL_COLORS[2], at(3)),
      ],
    }),
  ];
}

/**
 * The three per-container charts, ranked and colored per chart as Beszel does.
 */
export function dockerCharts(
  history: BeszelHistory,
  t: T,
): { cpu?: BeszelChart; memory?: BeszelChart; network?: BeszelChart } {
  const records = history.containers ?? [];
  if (!records.length) return {};
  const times = records.map((r) => r.t);
  const names = [...new Set(records.flatMap((r) => Object.keys(r.c ?? {})))];
  if (!names.length) return {};

  const build = (
    key: string,
    unit: BeszelUnit,
    value: (v: [number, number, number, number]) => number,
    extra?: boolean,
  ): BeszelChart => {
    const valuesOf = (name: string) => records.map((r) => (r.c?.[name] ? value(r.c[name]) : null));
    // Beszel's coloring: hue by rank over the window, red for the biggest, which
    // sits on top of the stack.
    const order = ranked(names, valuesOf);
    const list: BeszelSeries[] = order.map((name, rank) => {
      const notes = extra
        ? records.map((r) => {
            const v = r.c?.[name];
            return v ? `↓${formatRate(v[3])} ↑${formatRate(v[2])}` : undefined;
          })
        : undefined;
      return { ...series(name, name, rankColor(rank, order.length), valuesOf(name), notes), container: name };
    });
    list.reverse();
    return {
      key,
      title: t(`beszel.chart.${key}.title`),
      description: t(`beszel.chart.${key}.description`),
      times,
      unit,
      kind: "area",
      stacked: true,
      many: true,
      series: list,
    };
  };
  return {
    cpu: build("docker-cpu", "pct", (v) => v[0]),
    memory: build("docker-memory", "bytes", (v) => v[1]),
    network: build("docker-network", "rate", (v) => v[2] + v[3], true),
  };
}
