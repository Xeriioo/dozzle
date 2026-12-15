# Unified supervision plan

Goal: the `homelab` fork becomes the single place to supervise the homelab. It
observes and does not act, with one user-approved exception (2026-12-15): ban and unban
through CrowdSec, see phase 3. Komodo, GitLab, Backrest and the other tools stay where
they are for any action; the console only links out to them. Dozzle actions and shell
stay disabled in prod. Detection and correlation stay outside the fork (CrowdSec,
VictoriaLogs, vmalert + Alertmanager -> ntfy); the fork displays their results.

UI: keep the current interface. Dozzle's design system, the Beszel-style
`TimeSeriesChart`, the Machines pages. New pages reuse those parts, no new look.

## Sources (all read-only)

| Source | What it gives | Where |
| --- | --- | --- |
| Beszel hub | host and container metrics, alert rules and history | done (`internal/beszel`) |
| Dozzle | live logs, container state and events | upstream |
| VictoriaLogs | log history and search across the 3 hosts, including removed containers | stack `unraid/victorialogs`, fed by Vector |
| Backups | Backrest plans (last run, failures), btrbk snapshots | Backrest API, Glance collector data |
| Disks and pools | btrfs pool fill and profile, SMART, NVMe wear | Glance collector JSON (`disks.json`) |
| CrowdSec | active decisions by origin, top IPs and scenarios, AppSec/CRS hits, alerts | LAPI srvproxy `10.10.0.3:8180` (NetBird only), see auth split below |

CrowdSec LAPI auth, checked against `pkg/models/localapi_swagger.yaml` (crowdsec
master, 2026-12-15): a bouncer API key (`APIKeyAuthorizer`) reaches only
`GET /v1/decisions` and `GET /v1/decisions/stream`. Everything under `/v1/alerts`
(GET, POST, DELETE) and `DELETE /v1/decisions[/{id}]` need machine auth
(`JWTAuthorizer`, watcher login on `POST /v1/watchers/login`). So:

- Decisions (active bans, origin, scenario, duration): bouncer key.
- Alerts, AppSec/CRS hits, per-scenario history: machine credentials, either the
  `supervision` machine used read-only (only `GET /v1/alerts*`) before phase 3, or
  aggregates from CrowdSec Prometheus metrics / VictoriaLogs instead of the LAPI.

CrowdSec source facts: `/home/vscodeuser/crowdsec-audit-2026-12-15.md`. The CrowdSec
config on srvproxy is being tuned by another agent (stream mode, CRS out-of-band, key
rotation): do not touch srvproxy from this project.

Out of scope: any write action other than phase 3, Gatus, Komodo state, GitLab, replacing Glance (Glance
stays the home page with links and news).

## Phases

### Phase 0: foundation

- Auto-rebase CI on new Dozzle releases, like the Komodo fork: detect a new upstream
  tag, rebase `homelab` on it in a branch, run Go and JS tests, build the image, open a
  PR on the fork. Never force-push `homelab` automatically.
- E2E smoke test (Playwright in CI) against a fake Beszel hub: the Machines list, a
  machine page and the container rail render with data. Runs in the image workflow and
  in the rebase PR.
- A small adapter layer `internal/homelab/` (one file per source, shared HTTP client,
  30-60 s cache, `_FILE` secrets) that phases 1 and 2 plug into.
- Leftover polish: legend on the rail network chart, hide the always-empty
  per-container disk I/O chart, the mobile Cloud button that should open metrics.

Done when: a simulated new upstream tag opens a green PR, and the E2E smoke test runs
in CI.

### Phase 1: overview and unified alerts

- Overview page: one status per domain (machines, containers, backups, disks and
  pools, security), each item links to its detail.
- Read-only pages for backups, disks and pools, and CrowdSec: active decisions by
  origin first (bouncer key); alerts, top scenarios and AppSec/CRS hits once machine
  credentials or a metrics/VictoriaLogs source exist (see the auth split above).
- Unified alert feed: Beszel alerts, Dozzle notifications, failed backups, disk
  thresholds and CrowdSec, one list with filters. Beszel rules stay editable (already
  done).

Done when: "is everything fine?" is answered from one page, verified with screenshots
against the source tools.

### Phase 2: log history and correlation

- Log search over VictoriaLogs across hosts and time, opened from a container, a host
  or a chart.
- Events (restart, crash, OOM, alert) drawn as markers on the charts.
- Click a point on a chart: open the logs around that time.

Done when: an incident can be explained without leaving the console, verified on a
real restart.

### Phase 3: CrowdSec actions (the only write exception)

Starts after the read-only CrowdSec views have shipped.

- Ban one IP, with a mandatory duration. No permanent ban, no range or CIDR ban. In the
  LAPI a manual ban is a `POST /v1/alerts` carrying one decision (what `cscli decisions
  add` does), so it needs the machine JWT.
- Unban: `DELETE /v1/decisions/{decision_id}` (machine JWT).
- Nothing else writes; detection and correlation stay in CrowdSec and VictoriaLogs.

Guardrails:
- A dedicated LAPI machine account `supervision`, separate from the read-only bouncer
  key and revocable on its own. Creating it on srvproxy needs the homelab lead or the
  user: ask, never create it from this project.
- Actions only for the Pocket ID admin group; everyone else gets the read views.
- Confirmation dialog and CSRF protection on both actions.
- Every action logged to stdout (who, what, when, decision id) so it reaches
  VictoriaLogs.
- The central CrowdSec allowlist `homelab` already prevents banning the user's own IPs.

Done when: a test IP is banned for a short duration and unbanned from the console by an
admin, a non-admin cannot do either, and both actions show up in VictoriaLogs.

## Rules

- No builds on the Unraid host; CI only. The devcontainer runs on that host.
- Upstream Dozzle contribution rules do not apply (see `README.md`).
- Every phase: CI green, screenshot loop against the source tools, then an MR in
  `homelab/stacks` pinned by digest, merged and deployed by the lead.
