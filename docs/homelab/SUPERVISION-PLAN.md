# Unified supervision plan

Goal: the `homelab` fork becomes the single place to supervise the homelab. It
observes, it never acts. Komodo, GitLab, Backrest, CrowdSec and the other tools stay
where they are for any action; the console only links out to them. Dozzle actions and
shell stay disabled in prod.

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
| CrowdSec | active decisions (bans), recent alerts | LAPI srvproxy `10.10.0.3:8180`, read-only credentials |

Out of scope: any write action, Gatus, Komodo state, GitLab, replacing Glance (Glance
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
- Read-only pages for backups, disks and pools, and CrowdSec.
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

## Rules

- No builds on the Unraid host; CI only. The devcontainer runs on that host.
- Upstream Dozzle contribution rules do not apply (see `README.md`).
- Every phase: CI green, screenshot loop against the source tools, then an MR in
  `homelab/stacks` pinned by digest, merged and deployed by the lead.
