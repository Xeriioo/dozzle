package homelab

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CrowdSec reads the Local API as a bouncer, which is read-only by design: a
// bouncer key can list decisions and nothing else (machines can push alerts and
// delete decisions, so this console never holds one). What a bouncer cannot see,
// alerts per scenario and whether each engine is still reporting, comes from the
// LAPI's Prometheus endpoint, which needs no credential.
type CrowdSec struct {
	lapi      string
	key       string
	metrics   string
	fetch     *fetcher
	decisions *cache[[]Decision]
	stats     *cache[CrowdSecStats]
	now       func() time.Time
}

func newCrowdSec(lapi, key, metrics string, fetch *fetcher, ttl time.Duration) *CrowdSec {
	c := &CrowdSec{lapi: strings.TrimRight(lapi, "/"), key: key, metrics: metrics, fetch: fetch, now: time.Now}
	c.decisions = newCache(ttl, c.loadDecisions)
	c.stats = newCache(ttl, c.loadStats)
	return c
}

// Decision is one active local decision: a ban or captcha the engines here took,
// or one added by hand with cscli. Community blocklists (CAPI, lists) run to tens
// of thousands of IPs and are counted, not listed.
type Decision struct {
	ID       int64  `json:"id"`
	Origin   string `json:"origin"`
	Scenario string `json:"scenario"`
	Scope    string `json:"scope"`
	Type     string `json:"type"`
	Value    string `json:"value"`
	// Duration is what the LAPI reports: the time left, as a Go duration.
	Duration string `json:"duration"`
	// ExpiresAt is Duration resolved against the time it was read. The LAPI does
	// not hand a bouncer the decision's start time.
	ExpiresAt time.Time `json:"expiresAt"`
}

// CrowdSecStats is what the Prometheus endpoint adds to the decision list.
type CrowdSecStats struct {
	// Active decisions by origin (crowdsec, cscli, CAPI, lists) and action.
	Active []DecisionCount `json:"active"`
	// Alerts stored in the LAPI database, per scenario.
	Alerts []AlertCount `json:"alerts"`
	// Each log processor's last heartbeat: a machine that stops reporting is an
	// engine that stopped reading its logs.
	Machines []MachineHeartbeat `json:"machines"`
	// The AppSec component's counters, summed over engines and bouncers.
	// Prometheus counters: totals since the LAPI container last started.
	AppSec AppSecStats `json:"appsec"`
}

type AppSecStats struct {
	Requests int          `json:"requests"`
	Blocked  int          `json:"blocked"`
	Rules    []AppSecRule `json:"rules"`
}

// AppSecRule is one rule's hits: a virtual patch, or a CRS rule once those run.
// Type is inband (the request was judged before it went through) or outofband.
type AppSecRule struct {
	Rule  string `json:"rule"`
	Type  string `json:"type"`
	Count int    `json:"count"`
}

type DecisionCount struct {
	Origin string `json:"origin"`
	Action string `json:"action"`
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

type AlertCount struct {
	Kind     string `json:"kind"`
	Scenario string `json:"scenario"`
	Count    int    `json:"count"`
}

type MachineHeartbeat struct {
	Name   string    `json:"name"`
	LastAt time.Time `json:"lastAt"`
}

// Decisions lists the active local decisions, read at most once per ttl.
func (c *CrowdSec) Decisions(ctx context.Context) (Snapshot[[]Decision], error) {
	return c.decisions.Get(ctx)
}

// Stats reads the counts from the metrics endpoint. Nil when none is configured.
func (c *CrowdSec) Stats(ctx context.Context) (Snapshot[CrowdSecStats], error) {
	if c.metrics == "" {
		return Snapshot[CrowdSecStats]{}, nil
	}
	return c.stats.Get(ctx)
}

// HasStats reports whether a metrics endpoint is configured.
func (c *CrowdSec) HasStats() bool { return c.metrics != "" }

func (c *CrowdSec) loadDecisions(ctx context.Context) ([]Decision, error) {
	q := url.Values{"origins": {"crowdsec,cscli"}}
	body, err := c.fetch.get(ctx, "crowdsec LAPI", c.lapi+"/v1/decisions?"+q.Encode(), http.Header{"X-Api-Key": {c.key}})
	if err != nil {
		return nil, err
	}
	// No decisions is a literal `null`, not `[]`.
	var out []Decision
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("crowdsec LAPI: decisions are not valid JSON")
	}
	now := c.now()
	for i := range out {
		if d, err := time.ParseDuration(out[i].Duration); err == nil {
			out[i].ExpiresAt = now.Add(d).Truncate(time.Second)
		}
	}
	// Longest-lived first: the bans that will still be there tomorrow lead.
	sort.SliceStable(out, func(a, b int) bool { return out[a].ExpiresAt.After(out[b].ExpiresAt) })
	if out == nil {
		out = []Decision{}
	}
	return out, nil
}

func (c *CrowdSec) loadStats(ctx context.Context) (CrowdSecStats, error) {
	body, err := c.fetch.get(ctx, "crowdsec metrics", c.metrics, nil)
	if err != nil {
		return CrowdSecStats{}, err
	}
	return parseCrowdSecMetrics(body), nil
}

// parseCrowdSecMetrics picks the three gauges this console shows out of the
// Prometheus text format. Everything else on the endpoint is skipped.
func parseCrowdSecMetrics(body []byte) CrowdSecStats {
	stats := CrowdSecStats{
		Active: []DecisionCount{}, Alerts: []AlertCount{}, Machines: []MachineHeartbeat{},
		AppSec: AppSecStats{Rules: []AppSecRule{}},
	}
	rules := map[[2]string]int{}
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	for scanner.Scan() {
		name, labels, value, ok := parseSample(scanner.Text())
		if !ok {
			continue
		}
		switch name {
		case "cs_active_decisions":
			stats.Active = append(stats.Active, DecisionCount{
				Origin: labels["origin"], Action: labels["action"], Reason: labels["reason"], Count: int(value),
			})
		case "cs_alerts":
			stats.Alerts = append(stats.Alerts, AlertCount{Kind: labels["kind"], Scenario: labels["reason"], Count: int(value)})
		case "cs_machines_last_heartbeat_timestamp":
			sec, frac := math.Modf(value)
			stats.Machines = append(stats.Machines, MachineHeartbeat{
				Name: labels["machine"], LastAt: time.Unix(int64(sec), int64(frac*1e9)).Truncate(time.Second),
			})
		case "cs_appsec_reqs_total":
			stats.AppSec.Requests += int(value)
		case "cs_appsec_block_total":
			stats.AppSec.Blocked += int(value)
		case "cs_appsec_rule_hits":
			rules[[2]string{labels["rule_name"], labels["type"]}] += int(value)
		}
	}
	for key, count := range rules {
		stats.AppSec.Rules = append(stats.AppSec.Rules, AppSecRule{Rule: key[0], Type: key[1], Count: count})
	}
	sort.Slice(stats.AppSec.Rules, func(a, b int) bool {
		ra, rb := stats.AppSec.Rules[a], stats.AppSec.Rules[b]
		if ra.Count != rb.Count {
			return ra.Count > rb.Count
		}
		return ra.Rule+ra.Type < rb.Rule+rb.Type
	})
	sort.SliceStable(stats.Alerts, func(a, b int) bool { return stats.Alerts[a].Count > stats.Alerts[b].Count })
	sort.SliceStable(stats.Active, func(a, b int) bool { return stats.Active[a].Count > stats.Active[b].Count })
	sort.SliceStable(stats.Machines, func(a, b int) bool { return stats.Machines[a].Name < stats.Machines[b].Name })
	return stats
}

// parseSample reads one `name{k="v",...} value [timestamp]` line.
func parseSample(line string) (string, map[string]string, float64, bool) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' {
		return "", nil, 0, false
	}
	labels := map[string]string{}
	name, rest := line, ""
	if i := strings.IndexByte(line, '{'); i >= 0 {
		name = line[:i]
		end, ok := parseLabels(line[i+1:], labels)
		if !ok {
			return "", nil, 0, false
		}
		rest = line[i+1+end:]
	} else if i := strings.IndexByte(line, ' '); i >= 0 {
		name, rest = line[:i], line[i:]
	} else {
		return "", nil, 0, false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", nil, 0, false
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return "", nil, 0, false
	}
	return name, labels, value, true
}

// parseLabels fills labels from `k="v",k2="v2"}` and returns the index just past
// the closing brace.
func parseLabels(s string, labels map[string]string) (int, bool) {
	i := 0
	for i < len(s) {
		switch s[i] {
		case '}':
			return i + 1, true
		case ',', ' ':
			i++
			continue
		}
		eq := strings.IndexByte(s[i:], '=')
		if eq < 0 || i+eq+1 >= len(s) || s[i+eq+1] != '"' {
			return 0, false
		}
		key := s[i : i+eq]
		i += eq + 2
		var b strings.Builder
		for ; i < len(s) && s[i] != '"'; i++ {
			if s[i] == '\\' && i+1 < len(s) {
				i++
				switch s[i] {
				case 'n':
					b.WriteByte('\n')
				default:
					b.WriteByte(s[i])
				}
				continue
			}
			b.WriteByte(s[i])
		}
		if i >= len(s) {
			return 0, false
		}
		labels[key] = b.String()
		i++ // closing quote
	}
	return 0, false
}
