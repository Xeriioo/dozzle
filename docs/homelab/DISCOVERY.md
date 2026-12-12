# Dozzle fork + Beszel metrics: discovery (read-only)

Written before any code, kept as the map of both codebases. Line numbers point at
upstream `v11.6.2` and Beszel `v0.21.2`; they drift with every rebase, so treat
them as hints. What was built since is in [README.md](README.md).

Scope: amir20/dozzle `v11.6.2` (this repo), henrygd/beszel `v0.21.2` (a shallow clone, e.g. `/home/vscodeuser/work/beszel-src`). Shallow clones only. No build, install, test or docker. Paths relative to each clone root.

## 0. Key finding
Dozzle v11.6.2 already ships a "Cloud" host/container metrics feature. Decide reuse vs. new Beszel-backed pages first.
- Routes: `internal/web/routes.go:429-430` (`/cloud/hosts/{host}/containers/{id}/metrics`, `/metrics/hosts`).
- Handlers: `internal/web/cloud_metrics.go:32` (`cloudContainerMetrics`), `:120` (`cloudHostMetrics`).
- Host SSE: `internal/web/events.go:521-600`. Agent host metrics: `internal/container/hostmetrics_unix.go`.
- UI: `assets/components/cloud/rail/RailHostMetrics.vue`, `assets/composable/cloud/hostMetrics.ts`, `metricCharts.ts`.

## 1. Backend (Go)
- Router: chi. `routes.go:272` `cspHeaders` (non-dev); `:299` `Authorizer.AuthMiddleware` when provider != NONE.
- `/api` at `routes.go:308`; authenticated group `:310-312` (`r.Group` + `r.Use(auth.RequireAuthentication)`, impl. `internal/auth/users.go:360-367`). Authenticated routes from `:313`; `/cloud` group `:417`; actions gated by `EnableActions`, shell by `EnableShell`.
- Per-user scoping: `internal/web/access.go:40-46` `restrictedUser(r)`; `routes.go:544` `hostKey`.
- Env vars: `arg:"--flag,env:DOZZLE_*"` in `internal/cli/args.go` (e.g. `:26` `DOZZLE_HOSTNAME`). `internal/cli/valid_env.go:9-34` `ValidateEnvVars` reflects `env:` tags and warns on undeclared `DOZZLE_*`. `_FILE` suffix supported for secrets (`fileBackedEnvNames()`).
- Minimal insertion for `/api/metrics/*`: new route group inside the authenticated block after `routes.go:313`, next to `/cloud`. Guard with `restrictedUser` → 403 (pattern `cloud_metrics.go:120-150`). Proxy handler in new `internal/web/beszel_proxy.go` (`httputil.ReverseProxy` or thin client). Browser cookies/Dozzle tokens never forwarded to Beszel.

## 2. Frontend (Vue 3 / Vite / Pinia / DaisyUI)
Deps (`package.json:40-76`): vue ^3.5.47, vue-router ^5.6.1, pinia ^4.1.0, vue-i18n ^11.4.27, daisyui 5.8.3, tailwindcss 4.3.5, vite 8.4.2, @duckdb/duckdb-wasm. No chart library: charts are hand-made (`assets/components/ui/BarChart.vue`, `Histogram.vue`, `SQLChart.vue`, `MetricCard.vue`, `StatCard.vue`).
- Routing: file-based (`assets/modules/router.ts`, `setupLayouts`). New file under `assets/pages/` = new route, no router edit.
- Pages: `assets/pages/host/[id].vue` (30 lines, `meta.menu: host` at `:27-29`), `container/[id].vue` (157 lines, no tabs; `ContainerLog` with `show-title`), `settings/`, `cloud/`. Layouts: `assets/layouts/default.vue`, `splash.vue`.
- Nav: `assets/components/nav/SideMenu.vue` (carousel host/swarm/group/k8s, selected by `route.meta.menu`), `HostMenu.vue`, `NavItem.vue`, `NavGroup.vue`. Shell: `assets/components/shell/SideDrawer.vue`, `MobileTabBar.vue`.
- Settings registry: `assets/composable/app/settingsPages.ts:16` (`SettingsPageId`), `:59` `settingsPages(cfg)`, `:133` `guardSettingsRoutes`. Only needed for a new settings page.
- Stores: `assets/stores/*.ts` (Pinia). SSE: `assets/composable/logs/eventStreams.ts:38-68` (URL builders), `:253-305` (`new EventSource(withBase(...))`); typed events `assets/utils/events.ts:9`. Plain JSON fetch pattern: `assets/composable/cloud/*.ts`.
- Theme: `assets/main.css:7` `@plugin "daisyui"`, `:10` `@theme` (green/red/purple/blue/orange), `:97-112` daisyui theme (base-100/200/300, primary, ...).
- i18n: `locales/` 20 files (ar, da, de, en, es, fa, fr, hi, id, it, ja, ko, nl, pl, pt, ru, sl, tr, zh-tw, zh). `en.yml` is source of truth; top-level keys like `cloud:` (`en.yml:946`), `settings:` (`:543`). `CLAUDE.md`: all locales in the same commit.

Touch set (as planned; the real one is in the README):
- Upstream (minimal): `internal/cli/args.go` (env fields), `internal/web/routes.go` (1 route group), `assets/components/nav/SideMenu.vue` + `HostMenu.vue` (nav entry), `locales/*.yml` (20 files).
- New: `internal/web/beszel_proxy.go` (+ test), optional `internal/beszel/` client, `assets/pages/metrics/...` (file routes), `assets/composable/metrics/*.ts`, `assets/stores/beszel.ts`, `assets/components/metrics/*.vue`.

## 3. Beszel 0.21.2 hub (PocketBase)
PocketBase pinned in `go.mod` (v0.42.2 per earlier read; re-check). Schema: `internal/migrations/0_collections_snapshot_0_20_0.go` + later migrations; rules: `internal/hub/collections.go:17-140`.

Collections:
- `systems`: name, host, status (up|down|paused|pending), port, info (json), v, updated; `users` relation (`types.d.ts:27-35`).
- `system_stats`: system (relation, cascade), stats (json, maxSize 2000000), type (select 1m,10m,20m,120m,480m), created; index (system,type,created).
- `container_stats`: same shape, but `stats` is an **array** of container stats per record (`types.d.ts:297-301`), written at `internal/hub/systems/system.go:299`.
- `containers`: current per-container state (name, image, cpu, memory, net, health, status, system). Used by `internal/site/src/components/containers-table/containers-table.tsx:72-74`.
- Others: alerts, alerts_history, systemd_services, network_monitor_stats, zfs_pools, smart_devices, users (auth), superusers, user_settings, quiet_hours, universal_tokens.

Stats JSON (`system_stats.stats`, `internal/entities/system/system.go` ~L23-64): `cpu` %, `mp` mem %, `mem` [total, used, buff/cache, zfs arc] bytes, `dp` disk %, `du`/`d` disk GB, `dio` [read, write] bytes, `b` [sent, recv] bytes (`ns`/`nr` deprecated MB), `la` load, `t` temps, `g` GPU, `f` fans, `bats`, `z` zfs, `swap`. Info JSON (`systems.info`): `h` hostname, `cpu`, `mp`, `dp`, `b`, `bb`, `la`, `u` uptime, `v` agent version.

Container stats (`internal/entities/container/container.go:187-189`): `n` name, `c` cpu %, `m` memory MB, `ns`/`nr` deprecated, `b` [sent, recv], `u` update available. Health/status/id/image not stored in this JSON.

Type to query (`internal/records/records.go` aggregation; retention `internal/records/records_deletion.go:70-74`):
- 1m kept 1 h, 10m 12 h, 20m 24 h, 120m 7 d, 480m 30 d.
- Official UI mapping `internal/site/src/lib/utils.ts:129-185` (`chartTimeData`): 1h→1m, 12h→10m, 24h→20m, 1w→120m, 30d→480m.
- Dozzle uses the same mapping, 12h included (`internal/beszel/hosts.go`).

Official UI query (`internal/site/src/components/routes/system/chart-data.ts:54-72`): `getFullList({ filter: "system={:id} && created > {:created} && type={:type}", fields: "created,stats", sort: "created" })`. Systems list: `internal/site/src/lib/systemsManager.ts:80` (`sort "+name"`).

Access rules (`internal/hub/collections.go`):
- `systemsMemberRule`: `@request.auth.id != "" && users.id ?= @request.auth.id`. **Admin role does not bypass.** `SHARE_ALL_SYSTEMS=true` opens it to any authenticated user.
- `systemScopedReadRule` (`system.users.id ?= @request.auth.id`): LIST only, on containers, container_stats, system_stats, systemd_services, network_monitor_stats. No view rule, so view by id is denied to non-superusers. Use list + filter.
- `users` (auth): `verified=true`; list/view `id = @request.auth.id`. Roles user/admin/readonly (snapshot ~L867-875). Default role `internal/users/users.go:54-56`.

Service account:
- Auth: `users` collection, password identity `email` (`collections.go`). Standard PocketBase: `POST /api/collections/users/auth-with-password`, refresh `POST /api/collections/users/auth-refresh`. **Token lifetime: not verified** (PocketBase module not cloned, no explicit setting in repo).
- Superusers bypass rules: do not use. (`internal/hub/api_test.go:113-116`, `:245-252`.)
- Rate limit `*:auth` 10 req/60 s per IP (`internal/migrations/1792483200_enable_request_limits.go`).
- Beszel README API section is commented out: PocketBase API is internal, pin the version.
- Setup: a `users` record, linked in `systems.users` per system; password stored as a `_FILE` secret.

## 4. Naming: Beszel systems vs Dozzle hosts and containers
- Dozzle host: `DOZZLE_HOSTNAME` (`args.go:26`), `Container.Host` (`internal/container/types.go:27`). Expected: Serveur-LE-BRIS, srvproxy, srvmail.
- Beszel system: `systems.name`, user-set in UI. With `SYNC_SYSTEM_NAMES=true` it is overwritten by agent hostname on connect (`internal/hub/systems/system.go:322`). Matching by name is fragile; prefer an explicit config map (Dozzle host → Beszel system id), or match `info.h`.
- Container: Dozzle `Container.Name` (`types.go:19`, may have leading `/`, stripped at `internal/container/removed_records.go:44`) vs Beszel `container_stats.stats[].n` (`container.go:187`). Match is probable, **not verified**: the Beszel agent source is absent from the clone.
- Dozzle host IDs (`hostKey`, `routes.go:544`) are not Beszel system ids.

## 5. Beszel data.db from this devcontainer
- `/mnt/cache/appdata/beszel/data` is not mounted in the devcontainer.
- On the host with the mount: `sqlite3 -readonly <db> "select name from systems;"` (names only).

## 6. Rebase risks
- Overlap with existing Cloud metrics (section 0): duplicate routes/pages conflict later.
- Keep the diff in new files; shared touch points (`routes.go`, `args.go`, `SideMenu.vue`, `locales/*`) conflict on each upstream release. Locales: 20 files per change.
- CLAUDE.md scope: ~1,000-line diff, one feature per PR.
- Beszel PocketBase schema/rules are internal: an upgrade can rename collections, `type` values or rules. Re-test the service account after each upgrade.
- Rule coupling: `SHARE_ALL_SYSTEMS` silently widens what Dozzle sees.
- Restricted users: every `/api/beszel/*` route must honor `restrictedUser`, or filtered users see host data.
- Undeclared `DOZZLE_*` vars only warn (`valid_env.go`): declare every new env in `args.go`.
- Size: `system_stats` 1m rows are ~1 h only; long windows must use `480m`/`120m`.

## Unknowns at discovery time
- PocketBase token lifetime and refresh behaviour.
- Beszel agent container naming (agent source absent). Since checked live: names match Dozzle's.
- Whether `SYNC_SYSTEM_NAMES` is set on the real hub.
