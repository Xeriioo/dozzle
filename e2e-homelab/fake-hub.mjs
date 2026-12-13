// A just-enough Beszel hub for the homelab smoke test: PocketBase-shaped JSON
// for the collections internal/beszel reads. Plain node, no dependencies.
// Samples are generated on request, relative to now, so the charts always have
// a fresh window to draw.
import http from "node:http";

const PORT = Number(process.env.HUB_PORT ?? 18090);
const HOST_NAME = process.env.SMOKE_HOST ?? "smoke-host";
const CONTAINER = process.env.SMOKE_CONTAINER ?? "smoke-web";
const EMAIL = "smoke@example.com";
const PASSWORD = "smoke-password";

const GB = 1 << 30;
const systems = [
  { id: "sysaaaaaaaaaaaa1", name: HOST_NAME, cpu: 22, mp: 40, dp: 55 },
  { id: "sysbbbbbbbbbbbb2", name: "other-machine", cpu: 7, mp: 25, dp: 70 },
];
const STEP = { "1m": 60, "10m": 600, "20m": 1200, "120m": 7200, "480m": 28800 };

const pbTime = (d) => new Date(d).toISOString().replace("T", " ");
const jwt = () => {
  const payload = Buffer.from(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + 3600 })).toString("base64url");
  return `e30.${payload}.sig`;
};
const wave = (t, base, amp, period = 900) => Math.max(0, base + amp * Math.sin(t / period));

function systemStats(t, s) {
  const k = s.id.endsWith("2") ? 2 : 1;
  return {
    cpu: wave(t, s.cpu, 10),
    cpum: wave(t, s.cpu + 15, 10),
    mem: [16 * GB, wave(t, 3 * GB * k, GB), GB, 0],
    memm: 8 * GB,
    b: [wave(t, 20000, 8000), wave(t, 50000, 20000)],
    dio: [wave(t, 100000, 50000), wave(t, 80000, 30000)],
    la: [wave(t, 0.8, 0.3), wave(t, 0.6, 0.2), 0.5],
    d: 100,
    du: s.dp,
    swap: [2 * GB, 0.25 * GB, 0, 0],
    t: { cpu: wave(t, 45, 4) },
  };
}

function containerStats(t) {
  return [
    { n: CONTAINER, c: wave(t, 12, 6), m: wave(t, 180, 20), b: [wave(t, 4000, 1500), wave(t, 9000, 3000)] },
    { n: "smoke-db", c: wave(t, 4, 2), m: wave(t, 320, 30), b: [wave(t, 1000, 400), wave(t, 2000, 600)] },
  ];
}

// The bits of a PocketBase filter the client sends that matter here.
function parseFilter(filter) {
  const pick = (re) => filter.match(re)?.[1];
  return {
    system: pick(/system='([A-Za-z0-9]+)'/),
    type: pick(/type='([^']+)'/),
    since: pick(/created>'([^']+)'/),
    until: pick(/created<='([^']+)'/),
  };
}

const parseTime = (s) => Date.parse(s.replace(" ", "T"));

function statRecords(collection, filter) {
  const { system, type = "1m", since, until } = parseFilter(filter);
  const step = (STEP[type] ?? 60) * 1000;
  const end = until ? parseTime(until) : Date.now();
  const start = since ? parseTime(since) : end - 3600_000;
  const out = [];
  for (const s of systems.filter((x) => !system || x.id === system)) {
    for (let at = Math.floor(end / step) * step, n = 0; at > start && n < 400; at -= step, n++) {
      out.push({
        system: s.id,
        type,
        created: pbTime(at),
        stats: collection === "system_stats" ? systemStats(at / 1000, s) : containerStats(at / 1000),
      });
    }
  }
  return out;
}

function items(collection, filter) {
  const { system } = parseFilter(filter);
  const now = pbTime(Date.now());
  const nowMs = Date.now();
  switch (collection) {
    case "systems":
      return systems.map((s) => ({
        id: s.id,
        name: s.name,
        status: "up",
        updated: now,
        info: { u: 86400 * 3, v: "0.18.0", cpu: s.cpu, mp: s.mp, dp: s.dp, la: [0.8, 0.6, 0.5], bb: 70000, dt: 45 },
      }));
    case "system_details":
      return systems.map((s) => ({
        system: s.id,
        hostname: s.name,
        os_name: "Debian GNU/Linux 12",
        kernel: "6.1.0",
        cpu: "Smoke CPU",
        cores: 4,
        threads: 8,
        arch: "x86_64",
        memory: 16 * GB,
      }));
    case "system_stats":
    case "container_stats":
      return statRecords(collection, filter);
    case "containers":
      if (system && system !== systems[0].id) return [];
      return [CONTAINER, "smoke-db"].map((name, i) => ({
        id: `ctr${i}`,
        name,
        image: "alpine:3",
        status: "running",
        health: 0,
        cpu: 5 + i,
        memory: 150 + i * 100,
        net: 1000,
        ports: "",
        updatable: false,
        updated: nowMs,
      }));
    case "alerts":
      // Firing rules (none) versus the account's rules on one system.
      return filter.includes("triggered=true") ? [] : [{ name: "CPU", value: 80, min: 10, triggered: false }];
    case "alerts_history":
      return [
        {
          id: "hist1",
          system: systems[0].id,
          alert_id: "alert1",
          name: "CPU",
          value: 91,
          created: pbTime(Date.now() - 3 * 3600_000),
          resolved: pbTime(Date.now() - 2 * 3600_000),
        },
      ];
    default:
      return null;
  }
}

const server = http.createServer((req, res) => {
  const url = new URL(req.url, "http://hub");
  const send = (status, body) => {
    res.writeHead(status, { "content-type": "application/json" });
    res.end(JSON.stringify(body));
  };
  if (url.pathname === "/api/health") return send(200, { code: 200 });

  if (req.method === "POST" && url.pathname === "/api/collections/users/auth-with-password") {
    let raw = "";
    req.on("data", (c) => (raw += c));
    req.on("end", () => {
      let body = {};
      try {
        body = JSON.parse(raw);
      } catch {}
      if (body.identity !== EMAIL || body.password !== PASSWORD) return send(400, { message: "Failed to authenticate." });
      send(200, { token: jwt() });
    });
    return;
  }

  const m = url.pathname.match(/^\/api\/collections\/([a-z_]+)\/records$/);
  if (req.method === "GET" && m) {
    if (!req.headers.authorization) return send(401, {});
    let list = items(m[1], url.searchParams.get("filter") ?? "");
    if (!list) return send(404, { message: "Missing collection." });
    const sort = url.searchParams.get("sort");
    if (sort === "-created") list = [...list].sort((a, b) => (a.created < b.created ? 1 : -1));
    else if (sort === "created") list = [...list].sort((a, b) => (a.created < b.created ? -1 : 1));
    return send(200, { page: 1, perPage: 500, items: list });
  }
  send(404, { message: "not found" });
});

server.listen(PORT, "127.0.0.1", () => console.log(`fake beszel hub on :${PORT}`));
