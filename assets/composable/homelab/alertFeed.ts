import type { RouteLocationRaw } from "vue-router";
import { withBase } from "@/stores/config";
import type { NotificationRule } from "@/types/notifications";
import { beszelAlertLabel, machineRoute, useBeszelHosts } from "@/composable/hosts/beszelHosts";
import {
  issueParams,
  issueRoute,
  logsAround,
  useHomelabReport,
  useToolContainer,
  type HomelabIssue,
} from "@/composable/homelab/homelab";

// One list for everything that fires, whoever raised it: the homelab report,
// Beszel's alerts, containers Docker calls unhealthy, and the Dozzle rules that
// matched lately. Each row leads where the problem lives, and to the logs of
// the tool that saw it when there is one.

export const FEED_SOURCES = ["machines", "containers", "storage", "backups", "security", "notifications"] as const;
export type FeedSource = (typeof FEED_SOURCES)[number];
export type FeedSeverity = "critical" | "warning" | "info" | "resolved";

export type FeedItem = {
  id: string;
  source: FeedSource;
  severity: FeedSeverity;
  title: string;
  subject: string;
  detail?: string;
  /** Milliseconds: when it started, or when it ended for a resolved row. */
  at?: number;
  to: RouteLocationRaw;
  logs?: RouteLocationRaw;
  active: boolean;
};

const SEVERITY_ORDER: Record<FeedSeverity, number> = { critical: 0, warning: 1, info: 2, resolved: 3 };

/** How long a Dozzle rule that matched still counts as news. */
const NOTIFICATION_ACTIVE_MS = 60 * 60_000;
const HISTORY_MS = 7 * 24 * 60 * 60_000;

// The Dozzle rules, read once per mount: they carry only a last match time,
// so polling them would not tell the feed more than the page load did. A user
// without the notifications role gets a 403 and simply no rows.
const rules = shallowRef<NotificationRule[]>([]);
async function readRules() {
  try {
    const res = await fetch(withBase("/api/notifications/rules"));
    if (res.ok) rules.value = (await res.json()) ?? [];
  } catch {
    // the feed shows what the other sources say
  }
}

/** Which host to look on for a tool's logs, from what an issue is about. */
function toolOf(issue: HomelabIssue): { tool: string; host?: string } | undefined {
  switch (issue.domain) {
    case "backups":
      // A Backrest repo is named after the host it runs on, or after a remote
      // (gdrive) that the local Backrest writes to.
      return issue.kind === "snapshots-late" ? undefined : { tool: "backrest", host: issue.subject.split("/")[0] };
    case "storage":
      return { tool: "glance-collector" };
    case "security":
      return { tool: "crowdsec", host: issue.kind === "agent-silent" ? issue.subject : "srvproxy" };
  }
}

export function useAlertFeed() {
  const { t } = useI18n();
  const { report, loaded: reportLoaded, failed: reportFailed, enabled: homelabOn } = useHomelabReport();
  const { systems, alerts, loaded: beszelLoaded, enabled: beszelOn } = useBeszelHosts();
  const { visibleContainers } = storeToRefs(useContainerStore());
  const toolContainer = useToolContainer();
  void readRules();

  const items = computed<FeedItem[]>(() => {
    const out: FeedItem[] = [];
    const now = Date.now();

    for (const issue of report.value.issues) {
      const where = toolOf(issue);
      const container = where && toolContainer(where.tool, where.host);
      out.push({
        id: `homelab:${issue.id}`,
        source: issue.domain,
        severity: issue.severity,
        title: t(`homelab.issue.${issue.kind}`, issueParams(issue)),
        subject: issue.subject,
        detail: issue.detail,
        at: issue.since || undefined,
        to: issueRoute(issue),
        logs: container ? logsAround(container, issue.since || undefined) : undefined,
        active: true,
      });
    }

    const systemName = (id: string) => systems.value.find((s) => s.id === id)?.name ?? id;
    for (const system of systems.value) {
      if (system.status !== "down") continue;
      out.push({
        id: `machines:down:${system.id}`,
        source: "machines",
        severity: "critical",
        title: t("homelab.feed.machine-down"),
        subject: system.name,
        at: system.updated,
        to: machineRoute(system.id),
        active: true,
      });
    }
    for (const alert of alerts.value.active) {
      // A down machine already has its own row.
      if (alert.name === "Status" && systems.value.find((s) => s.id === alert.systemId)?.status === "down") continue;
      out.push({
        id: `machines:${alert.id}`,
        source: "machines",
        severity: alert.name === "Status" ? "critical" : "warning",
        title: beszelAlertLabel(t, alert.name),
        subject: alert.system ?? systemName(alert.systemId),
        at: alert.created,
        to: machineRoute(alert.systemId),
        active: true,
      });
    }
    for (const alert of alerts.value.history) {
      if (!alert.resolved || now - alert.resolved > HISTORY_MS) continue;
      out.push({
        id: `machines:history:${alert.id}`,
        source: "machines",
        severity: "resolved",
        title: beszelAlertLabel(t, alert.name),
        subject: alert.system ?? systemName(alert.systemId),
        at: alert.resolved,
        to: machineRoute(alert.systemId),
        active: false,
      });
    }

    for (const c of visibleContainers.value) {
      const bad = c.health === "unhealthy" ? "unhealthy" : c.state === "restarting" || c.state === "dead" ? c.state : "";
      if (!bad) continue;
      const to = { name: "/container/[id]" as const, params: { id: c.id } };
      out.push({
        id: `containers:${c.host}:${c.id}`,
        source: "containers",
        severity: bad === "unhealthy" ? "warning" : "critical",
        title: t(`homelab.feed.container-${bad}`),
        subject: c.name,
        at: c.startedAt?.getTime(),
        to,
        logs: to,
        active: true,
      });
    }

    for (const rule of rules.value) {
      if (!rule.lastTriggeredAt) continue;
      const at = new Date(rule.lastTriggeredAt).getTime();
      if (!(now - at <= HISTORY_MS)) continue;
      const active = now - at <= NOTIFICATION_ACTIVE_MS;
      out.push({
        id: `notifications:${rule.id}`,
        source: "notifications",
        severity: active ? "info" : "resolved",
        title: t("homelab.feed.rule-matched", { count: rule.triggeredContainers }, rule.triggeredContainers),
        subject: rule.name,
        at,
        to: { name: "/notifications", query: { highlight: rule.id } },
        active,
      });
    }

    return out.sort(
      (a, b) =>
        Number(b.active) - Number(a.active) ||
        SEVERITY_ORDER[a.severity] - SEVERITY_ORDER[b.severity] ||
        (b.at ?? 0) - (a.at ?? 0),
    );
  });

  const active = computed(() => items.value.filter((i) => i.active));
  const loaded = computed(() => (!homelabOn || reportLoaded.value) && (!beszelOn || beszelLoaded.value));

  return { items, active, loaded, reportFailed };
}
