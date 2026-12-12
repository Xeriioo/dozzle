import { withBase } from "@/stores/config";

// What /api/beszel answers. Sizes are bytes, rates bytes per second, times
// milliseconds since the epoch, whatever the Beszel agent version wrote.

export type BeszelDisk = { name: string; used: number; total: number };
export type BeszelGPU = { name: string; usage: number; memUsed?: number; memTotal?: number; power?: number };

export type BeszelSnapshot = {
  t: number;
  cpu: number;
  memUsed: number;
  memTotal: number;
  memCache?: number;
  swapUsed: number;
  swapTotal: number;
  load: [number, number, number];
  disks: BeszelDisk[] | null;
  temps?: Record<string, number>;
  gpus?: BeszelGPU[];
};

export type BeszelSystem = {
  id: string;
  name: string;
  status: "up" | "down" | "paused" | "pending" | string;
  hostId?: string;
  updated?: number;
  uptime: number;
  agentVersion?: string;
  cpu: number;
  memPct: number;
  diskPct: number;
  gpuPct?: number;
  load: [number, number, number];
  bandwidth: number;
  temp?: number;
  details?: {
    hostname?: string;
    os?: string;
    kernel?: string;
    cpuModel?: string;
    cores?: number;
    threads?: number;
    arch?: string;
    memory?: number;
  };
  latest?: BeszelSnapshot;
};

export type BeszelPoint = {
  t: number;
  cpu: number;
  cpuMax?: number;
  memUsed: number;
  memTotal: number;
  memCache?: number;
  memArc?: number;
  swapUsed: number;
  swapTotal: number;
  diskRead: number;
  diskWrite: number;
  netSent: number;
  netRecv: number;
  load: [number, number, number];
  /** Used and total bytes per filesystem, the root as "/". */
  disks?: Record<string, [number, number]>;
  /** Read and write bytes per second per extra filesystem or pool. */
  diskIO?: Record<string, [number, number]>;
  temps?: Record<string, number>;
  gpus?: Record<string, BeszelGPU>;
};

/** Per container at one time: [cpu %, memory bytes, sent B/s, received B/s]. */
export type BeszelContainerPoint = { t: number; c: Record<string, [number, number, number, number]> };

export type BeszelHistory = {
  systemId: string;
  window: string;
  since: number;
  until: number;
  step: number;
  points: BeszelPoint[];
  containers?: BeszelContainerPoint[];
};

export type BeszelContainer = {
  id: string;
  name: string;
  image: string;
  status: string;
  /** 0 none, 1 starting, 2 healthy, 3 unhealthy. */
  health: number;
  cpu: number;
  memory: number;
  net: number;
  ports?: string;
  updatable?: boolean;
  updated: number;
};

export type BeszelPool = {
  id: string;
  name: string;
  kind: string;
  health?: string;
  size: number;
  alloc: number;
  free: number;
  raw?: boolean;
  scrub?: string;
  updated?: number;
};

export type BeszelInventory = { containers: BeszelContainer[]; pools: BeszelPool[] };

export type BeszelAlertRule = { name: string; value: number; min: number; triggered?: boolean };

export type BeszelAlert = {
  id: string;
  systemId: string;
  system?: string;
  hostId?: string;
  name: string;
  value: number;
  min?: number;
  triggered?: boolean;
  derived?: boolean;
  created?: number;
  resolved?: number;
};

export type BeszelAlerts = { active: BeszelAlert[]; history: BeszelAlert[] };

export const BESZEL_WINDOWS = ["1h", "12h", "24h", "7d", "30d"] as const;
export type BeszelWindow = (typeof BESZEL_WINDOWS)[number];

// How often the list and the alerts are read again while something shows them.
const REFRESH_MS = 30_000;

// One copy for every surface: the nav badge and the hosts page read the same
// answer, and nothing polls once the last of them is gone.
const systems = ref<BeszelSystem[]>([]);
const alerts = ref<BeszelAlerts>({ active: [], history: [] });
const loaded = ref(false);
const failed = ref(false);
let users = 0;
let timer: ReturnType<typeof setInterval> | undefined;
let inflight: Promise<void> | undefined;

async function read<T>(path: string): Promise<T> {
  const res = await fetch(withBase(path));
  if (!res.ok) throw new Error(`${path} answered ${res.status}`);
  return (await res.json()) as T;
}

function refresh(): Promise<void> {
  inflight ??= (async () => {
    try {
      const [list, fired] = await Promise.all([
        read<{ systems: BeszelSystem[] }>("/api/beszel/systems"),
        read<BeszelAlerts>("/api/beszel/alerts"),
      ]);
      systems.value = list.systems ?? [];
      alerts.value = { active: fired.active ?? [], history: fired.history ?? [] };
      failed.value = false;
    } catch {
      failed.value = true;
    } finally {
      loaded.value = true;
      inflight = undefined;
    }
  })();
  return inflight;
}

/** The Beszel systems and alerts, kept fresh while any caller is mounted. */
export function useBeszelHosts() {
  const enabled = !!config.beszelMetrics;
  if (enabled && getCurrentScope()) {
    if (users++ === 0) {
      void refresh();
      timer = setInterval(() => document.visibilityState === "visible" && void refresh(), REFRESH_MS);
    }
    onScopeDispose(() => {
      if (--users === 0 && timer) {
        clearInterval(timer);
        timer = undefined;
      }
    });
  }
  return { enabled, systems, alerts, loaded, failed, refresh };
}

/** Where a Beszel system's machine page lives. */
export const machineRoute = (id: string) => ({ name: "/hosts/[id]" as const, params: { id } });

/** The machine Beszel maps to a Dozzle host, if any. */
export function useMachineFor(hostId: MaybeRefOrGetter<string | undefined>) {
  const { systems } = useBeszelHosts();
  return computed(() => {
    const id = toValue(hostId);
    return id ? systems.value.find((s) => s.hostId === id) : undefined;
  });
}

const systemPath = (id: string) => `/api/beszel/systems/${encodeURIComponent(id)}`;

export async function fetchBeszelHistory(id: string, window: BeszelWindow): Promise<BeszelHistory> {
  return read<BeszelHistory>(`${systemPath(id)}/history?window=${window}`);
}

export async function fetchBeszelInventory(id: string): Promise<BeszelInventory> {
  const answer = await read<BeszelInventory>(`${systemPath(id)}/inventory`);
  return { containers: answer.containers ?? [], pools: answer.pools ?? [] };
}

export async function fetchBeszelAlertRules(id: string): Promise<BeszelAlertRule[]> {
  return (await read<{ rules: BeszelAlertRule[] | null }>(`${systemPath(id)}/alert-rules`)).rules ?? [];
}

/** Creates or replaces a rule; value is ignored for the rules without a threshold. */
export async function saveBeszelAlertRule(id: string, rule: BeszelAlertRule): Promise<void> {
  const res = await fetch(withBase(`${systemPath(id)}/alert-rules/${encodeURIComponent(rule.name)}`), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ value: rule.value, min: rule.min }),
  });
  if (!res.ok) throw new Error((await res.text()).trim() || `answered ${res.status}`);
}

export async function deleteBeszelAlertRule(id: string, name: string): Promise<void> {
  const res = await fetch(withBase(`${systemPath(id)}/alert-rules/${encodeURIComponent(name)}`), { method: "DELETE" });
  if (!res.ok) throw new Error((await res.text()).trim() || `answered ${res.status}`);
}

// Beszel names its alert rules by metric. The ones it ships with get a
// translated label; anything newer falls back to Beszel's own name.
const ALERT_LABELS: Record<string, string> = {
  Status: "beszel.alert-name.status",
  CPU: "beszel.alert-name.cpu",
  Memory: "beszel.alert-name.memory",
  Disk: "beszel.alert-name.disk",
  Temperature: "beszel.alert-name.temperature",
  Bandwidth: "beszel.alert-name.bandwidth",
  LoadAvg1: "beszel.alert-name.load1",
  LoadAvg5: "beszel.alert-name.load5",
  LoadAvg15: "beszel.alert-name.load15",
  GPU: "beszel.alert-name.gpu",
  Swap: "beszel.alert-name.swap",
  CPUIOWait: "beszel.alert-name.iowait",
  CPUSteal: "beszel.alert-name.steal",
  Battery: "beszel.alert-name.battery",
  ContainerHealth: "beszel.alert-name.container-health",
};

export function beszelAlertLabel(t: (key: string) => string, name: string): string {
  const key = ALERT_LABELS[name];
  return key ? t(key) : name;
}

// The unit an alert's threshold is in, as Beszel's own alert sheet says it.
export function beszelAlertUnit(name: string): string {
  if (name === "Temperature") return "°C";
  if (name === "Bandwidth") return " MB/s";
  if (name.startsWith("LoadAvg") || name === "Status" || name === "ContainerHealth") return "";
  return "%";
}

export function beszelUptime(secs?: number): string | undefined {
  if (!secs) return undefined;
  const d = Math.floor(secs / 86400);
  const h = Math.floor((secs % 86400) / 3600);
  const m = Math.floor((secs % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}

// A btrfs or ZFS pool is named by its UUID, which says nothing past the first
// block and pushes everything else off a card. Paths and labels stay whole.
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
export function beszelDiskName(name: string): string {
  return UUID.test(name) ? name.slice(0, 8) : name;
}

/**
 * The fullest filesystem's usage in percent, since that is the one that runs
 * out; the root disk's when Beszel sends no per-filesystem list. The card and
 * the table both show this, so the two views agree.
 */
export function fullestDiskPct(system: BeszelSystem): number | undefined {
  let best: number | undefined;
  for (const d of system.latest?.disks ?? []) {
    if (d.total > 0 && (best === undefined || d.used / d.total > best)) best = d.used / d.total;
  }
  return best === undefined ? system.diskPct : best * 100;
}

/** The hottest sensor, which is the one worth a look. */
export function hottestSensor(temps?: Record<string, number>): { name: string; value: number } | undefined {
  let best: { name: string; value: number } | undefined;
  for (const [name, value] of Object.entries(temps ?? {})) {
    if (!best || value > best.value) best = { name, value };
  }
  return best;
}
