// Geometry for a time series chart: the monotone curve, stacking, ticks and the
// nearest sample to a pointer. Pure, so the component stays about drawing.

export type Point = [x: number, y: number];

/** One series of a time series chart, sharing the chart's times. */
export type TimeSeries = {
  key: string;
  label: string;
  /** Any CSS color; drawn through style so var() works too. */
  color: string;
  /** One value per entry of the chart's times, null where there is no sample. */
  values: (number | null)[];
  /** A muted note after the value in the tooltip, per sample. */
  extra?: (string | undefined)[];
};

function sign(v: number) {
  return v < 0 ? -1 : 1;
}

// The tangents of a monotone cubic through the points (Fritsch-Carlson, the
// same rule d3's curveMonotoneX applies): the curve never overshoots a sample,
// so a flat stretch stays flat and a peak is never drawn higher than it was.
function tangents(points: Point[]): number[] {
  const n = points.length;
  const m = new Array<number>(n).fill(0);
  if (n < 3) return m;
  for (let i = 1; i < n - 1; i++) {
    const [x0, y0] = points[i - 1];
    const [x1, y1] = points[i];
    const [x2, y2] = points[i + 1];
    const h0 = x1 - x0;
    const h1 = x2 - x1;
    const s0 = h0 ? (y1 - y0) / h0 : 0;
    const s1 = h1 ? (y2 - y1) / h1 : 0;
    const p = h0 + h1 ? (s0 * h1 + s1 * h0) / (h0 + h1) : 0;
    m[i] = (sign(s0) + sign(s1)) * Math.min(Math.abs(s0), Math.abs(s1), 0.5 * Math.abs(p)) || 0;
  }
  const end = (a: Point, b: Point, t: number) => {
    const h = b[0] - a[0];
    return h ? (3 * (b[1] - a[1])) / h - t : t;
  };
  m[0] = end(points[0], points[1], m[1]) / 2;
  m[n - 1] = end(points[n - 2], points[n - 1], m[n - 2]) / 2;
  return m;
}

const f = (v: number) => Math.round(v * 100) / 100;

/** The curve through the points as path commands, without the leading move. */
function curve(points: Point[], reverse = false): string {
  const n = points.length;
  if (n < 2) return "";
  if (n === 2) {
    const [x, y] = reverse ? points[0] : points[1];
    return `L${f(x)},${f(y)}`;
  }
  const m = tangents(points);
  const parts: string[] = [];
  for (let k = 0; k < n - 1; k++) {
    const i = reverse ? n - 2 - k : k;
    const [x0, y0] = points[i];
    const [x1, y1] = points[i + 1];
    const dx = (x1 - x0) / 3;
    if (reverse) {
      parts.push(`C${f(x1 - dx)},${f(y1 - dx * m[i + 1])} ${f(x0 + dx)},${f(y0 + dx * m[i])} ${f(x0)},${f(y0)}`);
    } else {
      parts.push(`C${f(x0 + dx)},${f(y0 + dx * m[i])} ${f(x1 - dx)},${f(y1 - dx * m[i + 1])} ${f(x1)},${f(y1)}`);
    }
  }
  return parts.join("");
}

/** A smooth line through the points. */
export function linePath(points: Point[]): string {
  if (!points.length) return "";
  const [x, y] = points[0];
  return `M${f(x)},${f(y)}${curve(points)}`;
}

/** The band between a top and a bottom edge sharing the same x positions. */
export function areaPath(top: Point[], bottom: Point[]): string {
  if (top.length < 2) return "";
  const [x, y] = top[0];
  const [bx, by] = bottom.at(-1)!;
  return `M${f(x)},${f(y)}${curve(top)}L${f(bx)},${f(by)}${curve(bottom, true)}Z`;
}

/**
 * The runs of consecutive samples worth joining: a missing value breaks the
 * line, and so does a silence longer than maxGap (an agent that was down for
 * an hour is not a straight ramp between the two ends).
 */
export function seriesRuns(times: number[], defined: (i: number) => boolean, maxGap: number): number[][] {
  const out: number[][] = [];
  let run: number[] = [];
  for (let i = 0; i < times.length; i++) {
    if (!defined(i)) {
      if (run.length) out.push(run);
      run = [];
      continue;
    }
    if (run.length && maxGap > 0 && times[i] - times[run.at(-1)!] > maxGap) {
      out.push(run);
      run = [];
    }
    run.push(i);
  }
  if (run.length) out.push(run);
  return out;
}

/** Running totals: row k of the answer is the top of series k once stacked. */
export function stackValues(values: (number | null)[][]): (number | null)[][] {
  const out: (number | null)[][] = [];
  let below: number[] = [];
  for (const row of values) {
    const top = row.map((v, i) => (v === null ? null : (below[i] ?? 0) + v));
    below = row.map((v, i) => (below[i] ?? 0) + (v ?? 0));
    out.push(top);
  }
  return out;
}

/** A round step that cuts span into about count pieces: 1, 2 or 5 times a power of ten. */
export function niceStep(span: number, count: number): number {
  if (!(span > 0) || count < 1) return 1;
  const raw = span / count;
  const power = Math.pow(10, Math.floor(Math.log10(raw)));
  const error = raw / power;
  const factor = error >= 7.07 ? 10 : error >= 3.16 ? 5 : error >= 1.41 ? 2 : 1;
  return factor * power;
}

/**
 * Value ticks from zero to a round ceiling at or above max. Bytes step on
 * powers of 1024 so the labels read 256M, 512M rather than 268M, 537M.
 */
export function valueTicks(max: number, count = 4, binary = false): number[] {
  const top = max > 0 ? max : 1;
  let step: number;
  if (binary && top >= 1024) {
    const unit = Math.pow(1024, Math.floor(Math.log(top) / Math.log(1024)));
    step = niceStep(top / unit, count) * unit;
  } else {
    step = niceStep(top, count);
  }
  const ticks: number[] = [];
  const last = Math.ceil(top / step - 1e-9);
  // toPrecision drops the float noise (0.6000000000000001) before it reaches a label.
  for (let i = 0; i <= last; i++) ticks.push(Number((i * step).toPrecision(12)));
  return ticks;
}

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
const STEPS = [
  MINUTE,
  2 * MINUTE,
  5 * MINUTE,
  10 * MINUTE,
  15 * MINUTE,
  30 * MINUTE,
  HOUR,
  2 * HOUR,
  3 * HOUR,
  6 * HOUR,
  12 * HOUR,
  DAY,
  2 * DAY,
  7 * DAY,
];

/**
 * Time ticks on round local times (whole minutes, hours, midnights) inside
 * [from, to], about count of them.
 */
export function timeTicks(from: number, to: number, count: number): number[] {
  if (!(to > from) || count < 1) return [];
  const step = STEPS.find((s) => (to - from) / s <= count) ?? STEPS.at(-1)!;
  // Align on local time, so a 6h step lands on 00:00, 06:00 rather than UTC's.
  const offset = -new Date(from).getTimezoneOffset() * MINUTE;
  const ticks: number[] = [];
  for (let t = Math.ceil((from + offset) / step) * step - offset; t <= to; t += step) ticks.push(t);
  return ticks;
}

/** The index of the sample nearest to t in sorted times, -1 when there is none. */
export function nearestIndex(times: number[], t: number): number {
  if (!times.length) return -1;
  let lo = 0;
  let hi = times.length - 1;
  while (hi - lo > 1) {
    const mid = (lo + hi) >> 1;
    if (times[mid] < t) lo = mid;
    else hi = mid;
  }
  return Math.abs(times[lo] - t) <= Math.abs(times[hi] - t) ? lo : hi;
}

/**
 * A steady color for a name, so the same container keeps its color across
 * the CPU, memory and network charts and from one visit to the next.
 */
export function colorFor(name: string): string {
  let hash = 0;
  for (let i = 0; i < name.length; i++) hash = (hash * 31 + name.charCodeAt(i)) | 0;
  const hue = Math.abs(hash) % 360;
  return `hsl(${hue} 65% 55%)`;
}
