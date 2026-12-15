import type { RouteLocationRaw } from "vue-router";
import { withBase } from "@/stores/config";
import type { Container } from "@/models/Container";
import { rangeAround, timeRangeRoute } from "@/composable/logs/timeRange";

// What /api/homelab answers (homelab fork). Times are milliseconds since the
// epoch unless a field says seconds, which is how the Glance collector writes.

export type Severity = "critical" | "warning";
export type DomainName = "storage" | "backups" | "security";

export type HomelabIssue = {
  id: string;
  domain: DomainName;
  kind: string;
  severity: Severity;
  subject: string;
  value?: number;
  detail?: string;
  since?: number;
};

export type HomelabDomain = {
  status: Severity | "ok" | "unknown";
  total: number;
  bad: number;
  fetchedAt?: number;
  updated?: number;
  stale?: boolean;
  error?: string;
};

export type HomelabReport = { domains: Partial<Record<DomainName, HomelabDomain>>; issues: HomelabIssue[] };

/** One source's data and how fresh it is; stale keeps the previous answer. */
export type SourceAnswer<T> = { data: T; fetchedAt: number; stale?: boolean; error?: string };

export type Device = {
  device: string;
  model: string;
  temp: number | null;
  asleep: boolean;
  smart: boolean;
  healthy: boolean;
  passed: boolean | null;
  hours: number | null;
  nvme?: boolean;
  wear?: number | null;
  tbw?: number | null;
  media_errors?: number | null;
  reallocated?: number | null;
  pending?: number | null;
  crc?: number | null;
};

export type Pool = {
  name: string;
  label: string;
  fs: string;
  mount: string;
  used: string;
  size: string;
  pct: number | null;
  profile_data: string;
  profile_meta: string;
  io_errors: number;
  devices: Device[];
  count: number;
  tbw_rating?: number | null;
  tbw_pct?: number | null;
  healthy: boolean;
};

/** Seconds, as the collector writes it. */
export type Storage = { pools: Pool[]; warnings: number; updated: number };

export type BackupJob = {
  name: string;
  tool: string;
  last: string;
  ok: boolean;
  versions: string;
  error: string;
  /** Seconds. */
  last_ts?: number;
  error_ts?: number;
  /** last_ts was rebuilt from "il y a N h", so it is only good to the unit. */
  approx?: boolean;
  repo: string;
};

export type BtrbkSubvolume = { pool: string; name: string; last: string; ts: number; replica: string };
export type Backups = {
  jobs: BackupJob[];
  failing: number;
  btrbk: { subvolumes: BtrbkSubvolume[]; newest: string; ok: boolean };
  updated: number;
};

export type Decision = {
  id: number;
  origin: string;
  scenario: string;
  scope: string;
  type: string;
  value: string;
  duration: string;
  expiresAt: string;
};

export type CrowdSecStats = {
  active: { origin: string; action: string; reason: string; count: number }[] | null;
  alerts: { kind: string; scenario: string; count: number }[] | null;
  machines: { name: string; lastAt: string }[] | null;
  /** Counters since the LAPI container started. */
  appsec?: { requests: number; blocked: number; rules: { rule: string; type: string; count: number }[] | null };
};

export type Security = { decisions: SourceAnswer<Decision[]>; stats?: SourceAnswer<CrowdSecStats> };

export const homelabEnabled = () => !!config.homelab;

// How often a page reads its source again while it is on screen. The server
// caches every source for 45 s, so reading faster would only return the same.
const REFRESH_MS = 30_000;

async function read<T>(path: string): Promise<T> {
  const res = await fetch(withBase(path));
  if (!res.ok) throw new Error((await res.text()).trim() || `${path} answered ${res.status}`);
  return (await res.json()) as T;
}

/**
 * A source read while the caller is mounted, refreshed every 30 s while the tab
 * is visible. A failed refresh keeps the last answer and sets `error`, so a page
 * says its numbers are old rather than going blank.
 */
export function useHomelabSource<T>(path: string) {
  const data = shallowRef<T>();
  const error = ref<string>();
  const loaded = ref(false);
  let inflight: Promise<void> | undefined;

  function refresh() {
    inflight ??= (async () => {
      try {
        data.value = await read<T>(path);
        error.value = undefined;
      } catch (e) {
        error.value = e instanceof Error ? e.message : String(e);
      } finally {
        loaded.value = true;
        inflight = undefined;
      }
    })();
    return inflight;
  }

  void refresh();
  useIntervalFn(() => document.visibilityState === "visible" && void refresh(), REFRESH_MS);
  return { data, error, loaded, refresh };
}

// One report for every surface: the nav badge, the overview and the alerts
// page read the same answer, and nothing polls once the last of them is gone.
const report = shallowRef<HomelabReport>({ domains: {}, issues: [] });
const reportLoaded = ref(false);
const reportFailed = ref(false);
let reportUsers = 0;
let reportTimer: ReturnType<typeof setInterval> | undefined;
let reportInflight: Promise<void> | undefined;

function refreshReport(): Promise<void> {
  reportInflight ??= (async () => {
    try {
      const answer = await read<HomelabReport>("/api/homelab/report");
      report.value = { domains: answer.domains ?? {}, issues: answer.issues ?? [] };
      reportFailed.value = false;
    } catch {
      reportFailed.value = true;
    } finally {
      reportLoaded.value = true;
      reportInflight = undefined;
    }
  })();
  return reportInflight;
}

/** The issue report, kept fresh while any caller is mounted. */
export function useHomelabReport() {
  const enabled = homelabEnabled();
  if (enabled && getCurrentScope()) {
    if (reportUsers++ === 0) {
      void refreshReport();
      reportTimer = setInterval(() => document.visibilityState === "visible" && void refreshReport(), REFRESH_MS);
    }
    onScopeDispose(() => {
      if (--reportUsers === 0 && reportTimer) {
        clearInterval(reportTimer);
        reportTimer = undefined;
      }
    });
  }
  return { enabled, report, loaded: reportLoaded, failed: reportFailed, refresh: refreshReport };
}

// The pools and backup jobs the command palette lists, read when it opens and
// at most once a minute: the palette needs names, not live numbers.
const entities = shallowRef<{ pools: string[]; jobs: { key: string; name: string; repo: string }[] }>({
  pools: [],
  jobs: [],
});
let entitiesReadAt = 0;

export function useHomelabEntities() {
  const h = config.homelab;
  if (h && Date.now() - entitiesReadAt > 60_000) {
    entitiesReadAt = Date.now();
    void Promise.allSettled([
      h.storage ? read<SourceAnswer<Storage>>("/api/homelab/storage") : undefined,
      h.backups ? read<SourceAnswer<Backups>>("/api/homelab/backups") : undefined,
    ]).then(([storage, backups]) => {
      entities.value = {
        pools: storage.status === "fulfilled" ? (storage.value?.data.pools ?? []).map((p) => p.name) : [],
        jobs:
          backups.status === "fulfilled"
            ? (backups.value?.data.jobs ?? []).map((j) => ({ key: jobKey(j), name: j.name, repo: j.repo }))
            : [],
      };
    });
  }
  return entities;
}

export const DOMAIN_ROUTES: Record<DomainName, "/storage" | "/backups" | "/security"> = {
  storage: "/storage",
  backups: "/backups",
  security: "/security",
};

/**
 * Where an issue leads: its page, with the thing it is about picked out, so the
 * row that raised it is the first thing on screen.
 */
export function issueRoute(issue: HomelabIssue): RouteLocationRaw {
  const name = DOMAIN_ROUTES[issue.domain];
  switch (issue.kind) {
    case "pool-full":
    case "pool-io-errors":
    case "pool-unhealthy":
    case "pool-tbw":
    case "device-unhealthy":
    case "device-wear":
      return { name, query: { pool: issue.subject.split("/")[0] } };
    case "backup-failed":
    case "backup-late":
      return { name, query: { job: issue.subject } };
    case "agent-silent":
      return { name, query: { machine: issue.subject } };
    default:
      return { name };
  }
}

/** Translation params for `homelab.issue.<kind>`. */
export function issueParams(issue: HomelabIssue) {
  return { subject: issue.subject, value: issue.value === undefined ? "" : Math.round(issue.value) };
}

/** A job's key in the URL and in the report: repo/name, or the bare name. */
export const jobKey = (job: Pick<BackupJob, "repo" | "name">) => (job.repo ? `${job.repo}/${job.name}` : job.name);

/**
 * The container that writes a tool's logs, for "logs at that time". Tools are
 * found by name; `hostHint` picks the copy on a host whose name contains it
 * (srvmail's Backrest rather than Unraid's), and the local host otherwise,
 * where the Glance collector and the main Backrest run.
 */
export function useToolContainer() {
  const store = useContainerStore();
  const { visibleContainers } = storeToRefs(store);
  const { hosts } = useHosts();
  return (tool: string, hostHint?: string): Container | undefined => {
    const candidates = visibleContainers.value.filter((c) => c.name === tool || c.name.startsWith(`${tool}-`));
    if (!candidates.length) return undefined;
    const hostName = (c: Container) => hosts.value[c.host]?.name?.toLowerCase() ?? "";
    const hint = hostHint?.toLowerCase();
    const onHint = hint ? candidates.find((c) => hostName(c).includes(hint)) : undefined;
    if (onHint) return onHint;
    if (hint && hosts.value && Object.values(hosts.value).some((h) => h.name.toLowerCase().includes(hint))) {
      // The hinted host exists but runs no such tool: no guess.
      return undefined;
    }
    return candidates.find((c) => hosts.value[c.host]?.type === "local") ?? candidates[0];
  };
}

/**
 * The log page of a container around a moment: from ten minutes before to ten
 * after, or the live page when there is no moment.
 */
export function logsAround(container: Container, at?: number): RouteLocationRaw {
  return timeRangeRoute(container.id, at ? rangeAround(new Date(at), 20 * 60_000) : { kind: "live" });
}

/**
 * How a state looks, the same on every homelab surface: a tinted circle behind
 * the icon, a status pill, a dot. The surface around them stays neutral.
 */
export type Tone = "ok" | "warning" | "critical" | "unknown" | "info" | "resolved";
export const TONE_CIRCLE: Record<Tone, string> = {
  ok: "bg-success/10 text-success",
  warning: "bg-warning/10 text-warning",
  critical: "bg-error/10 text-error",
  info: "bg-info/10 text-info",
  unknown: "bg-base-content/5 text-base-content/50",
  resolved: "bg-base-content/5 text-base-content/50",
};
export const TONE_PILL: Record<Tone, string> = {
  ok: "status-pill-success",
  warning: "status-pill-warning",
  critical: "status-pill-error",
  info: "status-pill-primary",
  unknown: "status-pill-neutral",
  resolved: "status-pill-neutral",
};
export const TONE_DOT: Record<Tone, string> = {
  ok: "bg-success",
  warning: "bg-warning",
  critical: "bg-error",
  info: "bg-info",
  unknown: "bg-base-content/30",
  resolved: "bg-base-content/30",
};

/**
 * Brings the row a link picked out (`?pool=`, `?job=`) on screen once its data
 * is drawn, once per pick: a refresh must not yank the page back to it.
 */
export function useScrollToSelected(
  selected: Ref<string | undefined>,
  data: Ref<unknown>,
  elementId: (key: string) => string,
) {
  let done: string | undefined;
  watch(
    [selected, data],
    async ([key]) => {
      if (!key || !data.value || done === key) return;
      done = key;
      await nextTick();
      document.getElementById(elementId(key))?.scrollIntoView({ block: "start", behavior: "smooth" });
    },
    { immediate: true },
  );
}

/** A query value as a plain string, whatever the router handed over. */
export const queryString = (value: unknown): string | undefined => (typeof value === "string" && value ? value : undefined);

/** A tool's own UI from DOZZLE_HOMELAB_LINKS, if one is configured. */
export const toolLink = (name: string): string | undefined => config.homelab?.links?.[name.toLowerCase()];
