# Homelab fork: Dozzle + Beszel

Read this first when you work on branch `homelab`. This is a personal fork, never
sent upstream: Dozzle's contribution rules (all-locale translations, docs translations,
~1,000-line scope cap, changelog-first, `/verify`, PR and GitHub tone, no chart library)
do not apply here. Upstream `CLAUDE.md` stays useful for architecture and the design
system. Rules that do apply: no local builds (CI only), Conventional Commits, and a UI
that looks like the rest of Dozzle.

## Goal

One UI for a small homelab: Dozzle stays the log viewer, Beszel stays the metrics
collector, and this fork shows Beszel's data inside Dozzle, in Dozzle's visual
language, linked to the containers and hosts Dozzle already knows.

- **Machines page** (`/hosts`): one card or table row per Beszel system, with
  status, uptime, agent version, CPU/RAM/disk/swap, load, temperatures, GPU.
- **Machine page** (`/hosts/<systemId>`): Beszel's system page rebuilt in Vue.
  Charts for CPU, Docker CPU/memory/network per container, memory, disk usage and
  I/O, bandwidth, swap, load, temperatures, GPU, and each extra filesystem or
  pool, over 1h/12h/24h/7d/30d. Also the storage pools table, the containers
  table, alert history and the editor for the account's alert rules.
- **Alerts**: Beszel's active alerts and `alerts_history`, with a badge in the nav.
- **Metrics rail** on the host and container pages: fed by Beszel instead of
  Dozzle Cloud when a hub is configured.
- Container names everywhere link to that container's logs in Dozzle.

Not in scope, on purpose: SMART, network monitors and health checks, systemd services.

## Architecture

```
browser ── /api/beszel/* ──> internal/web/beszel_hosts.go ─┐
        ── /api/cloud/metrics hooks (rail) ─────────────────┤
                                                            v
                                  internal/beszel (Provider, Client)
                                                            │ PocketBase REST,
                                                            v one service account
                                                       Beszel hub
```

Backend, all new files unless marked:
- `internal/beszel/client.go`: PocketBase client (password auth, token refresh, list queries).
- `internal/beszel/provider.go`: maps Dozzle host names to Beszel systems, serves the
  rail's metrics hooks in Cloud's shape.
- `internal/beszel/hosts.go`, `machine.go`: systems, history per window (Beszel's
  record types 1m/10m/20m/120m/480m), inventory (containers, pools), alerts and rules.
- `internal/web/beszel_hosts.go`: authenticated read routes under `/api/beszel`
  (`/systems`, `/systems/{id}/history?window=`, `/systems/{id}/inventory`, `/alerts`,
  `/systems/{id}/alert-rules` GET/PUT/DELETE). A restricted user (per-user `filter`)
  only sees systems mapped to a host they can see, history and inventory are cut to
  their containers, and alert rules answer 403.
- `internal/cli/beszel.go`: wiring. Upstream touch points: `internal/cli/args.go`,
  `internal/cli/secrets.go`, `internal/cli/server.go`, `internal/web/routes.go`,
  `internal/web/index.go` (a few lines each).

Frontend:
- Pages `assets/pages/hosts/index.vue`, `assets/pages/hosts/[id].vue`.
- `assets/components/hosts/Beszel*.vue`, `assets/components/nav/BeszelNavItem.vue`.
- `assets/composable/hosts/beszel*.ts`: fetch, types, chart building, container links.
- `assets/components/ui/TimeSeriesChart.vue` + `assets/composable/ui/timeSeries.ts`,
  `chartSync.ts`: the Beszel-style chart (monotone curves, stacked areas, synced
  crosshair). Custom today; a chart library is allowed if it ever does the job better.
- Upstream touch points: `SideMenu.vue`, `layouts/default.vue`, the cloud rail
  (`cloudRail.ts`, `cloudConfig.ts`, `CloudRail.vue`, `RailHostMetrics.vue`),
  `ContainerActionsToolbar.vue`, `shell/Links.vue`, `stores/config.ts`,
  `typed-router.d.ts`, `locales/en.yml` and `fr.yml`.
- Locales: only `en` and `fr` carry the `beszel:` keys. Other locales fall back to
  English. That is fine for this fork.

## Configuration

| Variable | Meaning |
| --- | --- |
| `DOZZLE_BESZEL_URL` | Hub URL, e.g. `http://192.168.1.98:8097`. Unset: every Beszel feature is off. |
| `DOZZLE_BESZEL_EMAIL` | Service account Dozzle signs in as. |
| `DOZZLE_BESZEL_PASSWORD` / `DOZZLE_BESZEL_PASSWORD_FILE` | Its password. Use the `_FILE` form. |
| `DOZZLE_BESZEL_HOSTS` | `dozzleHost=beszelSystem,...`. Empty matches by name. |
| `DOZZLE_HOMELAB_GLANCE_DATA` | Glance collector output (`disks.json`, `backups.json`): a mounted directory or an http(s) URL. Unset: no storage or backups page. |
| `DOZZLE_HOMELAB_CROWDSEC_URL` | CrowdSec Local API, e.g. `http://10.10.0.3:8180`. Unset: no security page. |
| `DOZZLE_HOMELAB_CROWDSEC_KEY` / `_FILE` | A bouncer key (read-only by design). Use the `_FILE` form. |
| `DOZZLE_HOMELAB_CROWDSEC_METRICS_URL` | The LAPI's Prometheus endpoint, e.g. `http://10.10.0.3:6060/metrics`: alert counts per scenario and engine heartbeats. |
| `DOZZLE_HOMELAB_LINKS` | `tool=https://url,...` (`backrest`, `glance`, `crowdsec`, `vlogs`): the "open in" link of each page. |

`internal/homelab/` reads every source through one HTTP client (10 s timeout, 8 MB
cap) and keeps each answer 45 s, with one shared read in flight and the last good
answer kept (flagged stale) when a refresh fails.

## Beszel service account (live homelab)

- Hub: `http://192.168.1.98:8097` (Beszel 0.21.x on Unraid).
- User `dozzle@xyz.bzh`, role `readonly`, linked to systems `srvproxy`, `srvmail`,
  `Serveur-LE-BRIS`. These names equal the Dozzle host names, so
  `DOZZLE_BESZEL_HOSTS` stays empty.
- The `readonly` role can still create, edit and delete its **own** alert rules
  (Beszel's `/api/beszel/user-alerts`), which is all the rules editor needs.
  Alert rules belong to a Beszel user: the page shows the service account's
  rules, not the admin's.
- The password lives only in `/mnt/cache/appdata/dozzle/secrets/beszel_password`
  on Unraid (root only). Never print it, never copy it into the repo or a log.

## Supervision sources (live homelab)

- CrowdSec: bouncer `dozzle-console` on the srvproxy LAPI, key in
  `/mnt/cache/appdata/dozzle/secrets/crowdsec_bouncer_key` (root only). A bouncer
  can only read decisions; a machine account could write, so none is used.
- Backrest has a single admin user and no read-only role, so the console holds no
  Backrest credential: backups come from the Glance collector, which reads
  Backrest's oplog read-only.

## Build and CI

- No local builds. The devcontainer and Unraid are a small, critical production
  host: no `go build`/`go test` of the module, no `bun install`/`bun run build`,
  no `docker build`. Light checks only (`gofmt`, `yq`, `playwright-cli`).
- `.github/workflows/homelab-checks.yml` (reusable) holds the fork's checks: Go tests of
  the touched packages, typecheck + vitest, and the E2E smoke test. The image and rebase
  workflows both call it.
- `.github/workflows/homelab-image.yml` runs on every push to `homelab` on remote
  `fork` (Xeriioo/dozzle): the checks, then builds `ghcr.io/xeriioo/dozzle:beszel`.
  A new push cancels the running one. The upstream version is read from the branch's
  history, so a rebase needs no workflow edit.
- `.github/workflows/homelab-rebase.yml`, daily and by hand (input `force_tag`, e.g.
  to check a tag by hand): when upstream has a release newer than the one `homelab` sits
  on, it replays the fork's commits (without `.github`, which stays as on `homelab`)
  onto it in `rebase/<tag>`, runs the checks, and opens a PR into `homelab` (a draft when
  the checks fail). On conflicts it opens an issue listing the files and pushes nothing.
  It never pushes to `homelab`; merging is up to a human. If Actions may not open PRs,
  it opens an issue with the compare link instead (enable "Allow GitHub Actions to create
  pull requests" or add a `HOMELAB_PAT` secret to have it open the PR itself).
- `e2e-homelab/`: the Playwright smoke test (Chromium only), apart from upstream's `e2e/`.
  It runs the built binary next to `e2e-homelab/fake-hub.mjs` (a fake Beszel hub with the
  PocketBase shapes `internal/beszel` reads, two systems) and a real `smoke-web` container.
  It checks the Machines list (2 systems), a machine page with drawn charts, the container
  metrics rail, and the journey Machines, machine, container logs, and back. When the
  Beszel provider reads a new field, add it to `fake-hub.mjs`.
- Watching CI: check once, then fixed waits (`sleep 240` in the background), at most
  about eight checks per run. No tight polling loops.
- The image reuses upstream's agent certs from `amir20/dozzle:${UPSTREAM_VERSION}`,
  so it talks to stock agents of that release (the version comes from the branch's tags).

## Visual test loop

Never touch the prod `dozzle` container. Use a throwaway one on Unraid, on the
same network as prod's docker proxy (check with `docker network ls`):

```sh
ssh root@192.168.1.98 'docker rm -f dozzle-beszel-test; docker pull ghcr.io/xeriioo/dozzle:beszel && \
  docker run -d --name dozzle-beszel-test --network dozzle_dozzle-internal -p 127.0.0.1:18099:8080 \
  -e DOCKER_HOST=tcp://dozzle-docker-proxy:2375 -e DOZZLE_HOSTNAME=Serveur-LE-BRIS \
  -e DOZZLE_REMOTE_AGENT=10.10.0.3:7007,10.10.0.182:7007 -e DOZZLE_NO_ANALYTICS=true \
  -e DOZZLE_DISABLE_SETUP_WIZARD=true \
  -e DOZZLE_BESZEL_URL=http://192.168.1.98:8097 -e DOZZLE_BESZEL_EMAIL=dozzle@xyz.bzh \
  -e DOZZLE_BESZEL_PASSWORD_FILE=/run/beszel_password \
  -v /mnt/cache/appdata/dozzle/secrets/beszel_password:/run/beszel_password:ro \
  --memory 256m ghcr.io/xeriioo/dozzle:beszel'
ssh -fN -L 18099:127.0.0.1:18099 root@192.168.1.98   # then open http://127.0.0.1:18099
```

Port 8099 is taken on Unraid, hence 18099. Drive it with `playwright-cli`
(desktop 1440x900, phone 390x844, dark and light), and compare with Beszel's own
system page for the same window. Screenshots go to `.homelab-shots/` at the repo
root, which is excluded through `.git/info/exclude`, never committed. At the end:
`ssh root@192.168.1.98 docker rm -f dozzle-beszel-test` and kill the tunnel.

## Commits

- Conventional Commits in English (`feat(hosts): ...`, `fix(beszel): ...`), the
  body says why. No AI trailer or mention, no em or en dashes.
- One commit per verified step; push `homelab` to `fork`. Never push to upstream.
- Do not edit `homelab/stacks` (the deployment repo) from here.

## Rebasing on upstream

Keep new code in new files. The conflict-prone files are the upstream touch
points listed above. After a rebase, re-test the service account: Beszel's PocketBase schema is internal and can change
between releases. Background and line-level map: [DISCOVERY.md](DISCOVERY.md).
