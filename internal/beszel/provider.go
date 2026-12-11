package beszel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/amir20/dozzle/internal/cloud"
	"github.com/rs/zerolog/log"
)

const (
	mib = 1 << 20
	gib = 1 << 30
	// How long the system name to id map is trusted.
	systemsTTL = 5 * time.Minute
	// Containers kept per top list, as Cloud sends.
	topSize = 5
	// PocketBase's own datetime layout, which sorts as text.
	pbTime = "2006-01-02 15:04:05.000Z"
)

// tier is one of the record types Beszel keeps, finest first. Each is kept as
// long as records_deletion.go says, so the finest one that still reaches back
// to the start of a window is the one to read.
type tier struct {
	name string
	step time.Duration
	keep time.Duration
}

var tiers = []tier{
	{"1m", time.Minute, time.Hour},
	{"10m", 10 * time.Minute, 12 * time.Hour},
	{"20m", 20 * time.Minute, 24 * time.Hour},
	{"120m", 2 * time.Hour, 7 * 24 * time.Hour},
	{"480m", 8 * time.Hour, 30 * 24 * time.Hour},
}

func tierFor(age time.Duration) tier {
	for _, t := range tiers {
		if age <= t.keep {
			return t
		}
	}
	return tiers[len(tiers)-1]
}

var validID = regexp.MustCompile(`^[A-Za-z0-9]+$`)

// Provider answers the two metrics questions the panels ask, from Beszel.
type Provider struct {
	client *Client
	// Dozzle host name to Beszel system name. Empty maps every host to the
	// system of the same name.
	hosts map[string]string
	// Dozzle host id to host name, as the host service knows them now.
	hostNames func() map[string]string
	now       func() time.Time

	mu        sync.Mutex
	systemIDs map[string]string
	fetched   time.Time
}

// NewProvider wires a client to Dozzle's hosts.
func NewProvider(client *Client, hosts map[string]string, hostNames func() map[string]string) *Provider {
	return &Provider{client: client, hosts: hosts, hostNames: hostNames, now: time.Now}
}

// ParseHosts reads "dozzle-host=beszel-system,..." into a map.
func ParseHosts(raw string) (map[string]string, error) {
	out := map[string]string{}
	for _, pair := range strings.Split(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		host, system, ok := strings.Cut(pair, "=")
		host, system = strings.TrimSpace(host), strings.TrimSpace(system)
		if !ok || host == "" || system == "" {
			return nil, fmt.Errorf("beszel: hosts entry %q is not dozzle-host=beszel-system", pair)
		}
		out[host] = system
	}
	return out, nil
}

// systemName is the Beszel system a Dozzle host reads from, if any.
func (p *Provider) systemName(hostName string) (string, bool) {
	if len(p.hosts) == 0 {
		return hostName, hostName != ""
	}
	if s, ok := p.hosts[hostName]; ok {
		return s, true
	}
	for h, s := range p.hosts {
		if strings.EqualFold(h, hostName) {
			return s, true
		}
	}
	return "", false
}

// systemID resolves a Beszel system name (or id) to its id. The map is kept a
// few minutes, and asked again early when a name is missing from it.
func (p *Provider) systemID(ctx context.Context, name string) (string, bool, error) {
	lookup := func(ids map[string]string) (string, bool) {
		if id, ok := ids[name]; ok {
			return id, true
		}
		for n, id := range ids {
			if strings.EqualFold(n, name) || id == name {
				return id, true
			}
		}
		return "", false
	}

	p.mu.Lock()
	ids, age := p.systemIDs, p.now().Sub(p.fetched)
	p.mu.Unlock()
	if ids != nil {
		if id, ok := lookup(ids); ok && age < systemsTTL {
			return id, true, nil
		}
		// A name that is missing only asks again once a minute.
		if age < time.Minute {
			return "", false, nil
		}
	}

	fetched, err := p.client.systems(ctx)
	if err != nil {
		// A hub that is briefly away still answers from what it said last.
		if id, ok := lookup(ids); ok {
			return id, true, nil
		}
		return "", false, err
	}
	ids = fetched
	p.mu.Lock()
	p.systemIDs, p.fetched = ids, p.now()
	p.mu.Unlock()
	id, ok := lookup(ids)
	return id, ok, nil
}

// record is one stored sample: a 1m sample, or the average Beszel folded a
// longer type into.
type record struct {
	Created string          `json:"created"`
	Stats   json.RawMessage `json:"stats"`
}

func (r record) at() (time.Time, bool) {
	t, err := time.Parse(pbTime, r.Created)
	if err != nil {
		// Older PocketBase wrote no milliseconds.
		t, err = time.Parse("2006-01-02 15:04:05Z", r.Created)
	}
	return t, err == nil
}

// records reads a system's records of one type that fall in (since, until].
func (p *Provider) records(ctx context.Context, collection, systemID string, t tier, since, until time.Time) ([]record, error) {
	if !validID.MatchString(systemID) {
		return nil, fmt.Errorf("beszel: unexpected system id %q", systemID)
	}
	filter := fmt.Sprintf("system='%s' && type='%s' && created>'%s' && created<='%s'",
		systemID, t.name, since.UTC().Format(pbTime), until.UTC().Format(pbTime))
	var out []record
	err := p.client.list(ctx, collection, filter, "created,stats", "created", func(raw json.RawMessage) error {
		var r record
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		out = append(out, r)
		return nil
	})
	return out, err
}

// grid is where the bars go: a fixed width, aligned to the clock so every host
// in one answer lands on the same timestamps, and never finer than the type
// read, which would leave every other bar empty.
type grid struct {
	start time.Time
	width time.Duration
	since time.Time
	until time.Time
}

func newGrid(since, until time.Time, step time.Duration, buckets int32) grid {
	if buckets < 1 {
		buckets = 1
	}
	width := until.Sub(since) / time.Duration(buckets)
	if width < step {
		width = step
	}
	width = width.Round(time.Second)
	if width <= 0 {
		width = time.Second
	}
	return grid{start: since.Truncate(width), width: width, since: since, until: until}
}

// slot is the bucket a sample belongs in, or -1 outside the window.
func (g grid) slot(t time.Time) int {
	if !t.After(g.since) || t.After(g.until) {
		return -1
	}
	return int(t.Sub(g.start) / g.width)
}

func (g grid) ts(slot int) int64 {
	return g.start.Add(time.Duration(slot) * g.width).UnixMilli()
}

// acc averages what fell into one bucket and keeps its peaks.
type acc struct {
	n                   float64
	cpu, cpuMax         float64
	mem, memMax         float64
	rx, tx, read, write float64
	hasNet, hasDisk     bool
}

func (a *acc) add(cpu, cpuPeak, mem, memPeak float64) {
	a.n++
	a.cpu += cpu
	a.cpuMax = math.Max(a.cpuMax, math.Max(cpu, cpuPeak))
	a.mem += mem
	a.memMax = math.Max(a.memMax, math.Max(mem, memPeak))
}

func ptr[T any](v T) *T { return &v }

// systemStats is the subset of Beszel's system.Stats the panels draw.
type systemStats struct {
	CPU       float64    `json:"cpu"`
	CPUMax    float64    `json:"cpum"`
	MemUsedGB float64    `json:"mu"`
	MemMaxGB  float64    `json:"mm"`
	MemBytes  [4]float64 `json:"mem"`
	MemMax    float64    `json:"memm"`
	NetSentMB float64    `json:"ns"`
	NetRecvMB float64    `json:"nr"`
	Bandwidth [2]float64 `json:"b"`
	DiskIO    [2]float64 `json:"dio"`
	DiskRead  float64    `json:"dr"`
	DiskWrite float64    `json:"dw"`
}

func (s systemStats) memUsed() float64 {
	if s.MemBytes[1] > 0 {
		return s.MemBytes[1]
	}
	return s.MemUsedGB * gib
}

func (s systemStats) memPeak() float64 {
	if s.MemMax > 0 {
		return s.MemMax
	}
	return s.MemMaxGB * gib
}

// Bytes per second, sent then received. Agents before 0.18.3 sent MB/s.
func (s systemStats) net() (float64, float64, bool) {
	if s.Bandwidth != [2]float64{} {
		return s.Bandwidth[0], s.Bandwidth[1], true
	}
	if s.NetSentMB != 0 || s.NetRecvMB != 0 {
		return s.NetSentMB * mib, s.NetRecvMB * mib, true
	}
	return 0, 0, false
}

// Bytes per second, read then written. Agents before 0.13.0 sent MB/s.
func (s systemStats) disk() (float64, float64, bool) {
	if s.DiskIO != [2]float64{} {
		return s.DiskIO[0], s.DiskIO[1], true
	}
	if s.DiskRead != 0 || s.DiskWrite != 0 {
		return s.DiskRead * mib, s.DiskWrite * mib, true
	}
	return 0, 0, false
}

// containerStats is Beszel's container.Stats: one entry per container in a
// container_stats record.
type containerStats struct {
	Name      string     `json:"n"`
	CPU       float64    `json:"c"`
	MemMB     float64    `json:"m"`
	NetSentMB float64    `json:"ns"`
	NetRecvMB float64    `json:"nr"`
	Bandwidth [2]float64 `json:"b"`
}

func (c containerStats) net() (float64, float64, bool) {
	if c.Bandwidth != [2]float64{} {
		return c.Bandwidth[0], c.Bandwidth[1], true
	}
	if c.NetSentMB != 0 || c.NetRecvMB != 0 {
		return c.NetSentMB * mib, c.NetRecvMB * mib, true
	}
	return 0, 0, false
}

// window is the span a request covers and the record type that covers it.
func (p *Provider) window(sinceNs, untilNs int64) (time.Time, time.Time, tier) {
	since, until := time.Unix(0, sinceNs), time.Unix(0, untilNs)
	if !until.After(since) {
		until = since.Add(time.Minute)
	}
	return since, until, tierFor(p.now().Sub(since))
}

// GetContainerMetrics is cloud's GetContainerMetrics, read from Beszel. The
// handler has already confined the request to a container the caller may see.
func (p *Provider) GetContainerMetrics(ctx context.Context, containerName, hostID string, sinceNs, untilNs int64, buckets int32) (*cloud.MetricResult, error) {
	since, until, t := p.window(sinceNs, untilNs)
	g := newGrid(since, until, t.step, buckets)
	empty := &cloud.MetricResult{Points: []cloud.MetricPoint{}, Bucket: g.width.Milliseconds()}

	systemName, ok := p.systemName(p.hostNames()[hostID])
	if !ok {
		return empty, nil
	}
	systemID, ok, err := p.systemID(ctx, systemName)
	if err != nil || !ok {
		return empty, err
	}
	records, err := p.records(ctx, "container_stats", systemID, t, since, until)
	if err != nil {
		return nil, err
	}

	name := strings.TrimPrefix(containerName, "/")
	filled := map[int]*acc{}
	for _, r := range records {
		at, ok := r.at()
		slot := g.slot(at)
		if !ok || slot < 0 {
			continue
		}
		var all []containerStats
		if err := json.Unmarshal(r.Stats, &all); err != nil {
			continue
		}
		for _, c := range all {
			if c.Name != name {
				continue
			}
			a := filled[slot]
			if a == nil {
				a = &acc{}
				filled[slot] = a
			}
			a.add(c.CPU, 0, c.MemMB*mib, 0)
			if tx, rx, ok := c.net(); ok {
				a.tx += tx
				a.rx += rx
				a.hasNet = true
			}
			break
		}
	}

	result := empty
	for _, slot := range sortedSlots(filled) {
		a := filled[slot]
		point := cloud.MetricPoint{
			TS:             g.ts(slot),
			CPU:            a.cpu / a.n,
			MemoryUsage:    int64(a.mem / a.n),
			CPUMax:         ptr(a.cpuMax),
			MemoryUsageMax: ptr(int64(a.memMax)),
		}
		// Beszel keeps no disk I/O per container, so that chart stays hidden.
		if a.hasNet {
			point.NetworkRx = ptr(a.rx / a.n)
			point.NetworkTx = ptr(a.tx / a.n)
		}
		result.Points = append(result.Points, point)
	}
	return result, nil
}

// GetHostMetrics is cloud's GetHostMetrics, read from Beszel: the whole host as
// Beszel measures it, for every Dozzle host that maps to a Beszel system. The
// handler drops the top lists and the hosts a filtered reader may not see.
func (p *Provider) GetHostMetrics(ctx context.Context, q cloud.HostMetricsQuery) (*cloud.HostMetricResult, error) {
	since, until, t := p.window(q.SinceNs, q.UntilNs)
	g := newGrid(since, until, t.step, q.Buckets)
	result := &cloud.HostMetricResult{Hosts: []cloud.HostMetrics{}, Bucket: g.width.Milliseconds()}

	type target struct{ hostID, system string }
	var targets []target
	for id, name := range p.hostNames() {
		if system, ok := p.systemName(name); ok {
			targets = append(targets, target{id, system})
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].hostID < targets[j].hostID })

	hosts := make([]*cloud.HostMetrics, len(targets))
	errs := make([]error, len(targets))
	var wg sync.WaitGroup
	for i, tg := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hosts[i], errs[i] = p.hostMetrics(ctx, tg.hostID, tg.system, t, g, q)
		}()
	}
	wg.Wait()

	var failed []error
	for i, h := range hosts {
		if errs[i] != nil {
			failed = append(failed, errs[i])
			continue
		}
		if h != nil {
			result.Hosts = append(result.Hosts, *h)
		}
	}
	if len(failed) > 0 {
		if len(result.Hosts) == 0 {
			return nil, errors.Join(failed...)
		}
		log.Warn().Err(errors.Join(failed...)).Msg("beszel: some hosts failed")
	}
	return result, nil
}

func (p *Provider) hostMetrics(ctx context.Context, hostID, systemName string, t tier, g grid, q cloud.HostMetricsQuery) (*cloud.HostMetrics, error) {
	systemID, ok, err := p.systemID(ctx, systemName)
	if err != nil || !ok {
		return nil, err
	}
	host := &cloud.HostMetrics{
		HostID: hostID,
		Points: []cloud.HostMetricPoint{},
		Top: &cloud.HostTop{
			CPU:     []cloud.HostTopContainer{},
			Memory:  []cloud.HostTopContainer{},
			Network: []cloud.HostTopContainer{},
			Disk:    []cloud.HostTopContainer{},
		},
	}

	if !q.TopOnly {
		records, err := p.records(ctx, "system_stats", systemID, t, g.since, g.until)
		if err != nil {
			return nil, err
		}
		host.Points = hostPoints(records, g)
	}

	if q.Top != "" || !q.TopOnly {
		records, err := p.records(ctx, "container_stats", systemID, t, g.since, g.until)
		if err != nil {
			return nil, err
		}
		count, top := containerTops(records, g, q.Top)
		host.Containers = count
		switch q.Top {
		case "cpu":
			host.Top.CPU = top
		case "memory":
			host.Top.Memory = top
		case "network":
			host.Top.Network = top
		}
	}
	return host, nil
}

func hostPoints(records []record, g grid) []cloud.HostMetricPoint {
	buckets := map[int]*acc{}
	for _, r := range records {
		at, ok := r.at()
		slot := g.slot(at)
		if !ok || slot < 0 {
			continue
		}
		var s systemStats
		if err := json.Unmarshal(r.Stats, &s); err != nil {
			continue
		}
		a := buckets[slot]
		if a == nil {
			a = &acc{}
			buckets[slot] = a
		}
		a.add(s.CPU, s.CPUMax, s.memUsed(), s.memPeak())
		if tx, rx, ok := s.net(); ok {
			a.tx += tx
			a.rx += rx
			a.hasNet = true
		}
		if read, write, ok := s.disk(); ok {
			a.read += read
			a.write += write
			a.hasDisk = true
		}
	}

	points := make([]cloud.HostMetricPoint, 0, len(buckets))
	for _, slot := range sortedSlots(buckets) {
		a := buckets[slot]
		point := cloud.HostMetricPoint{
			TS:             g.ts(slot),
			CPU:            a.cpu / a.n,
			MemoryUsage:    int64(a.mem / a.n),
			CPUMax:         ptr(a.cpuMax),
			MemoryUsageMax: ptr(int64(a.memMax)),
		}
		if a.hasNet {
			point.NetworkRx = ptr(a.rx / a.n)
			point.NetworkTx = ptr(a.tx / a.n)
		}
		if a.hasDisk {
			point.DiskRead = ptr(a.read / a.n)
			point.DiskWrite = ptr(a.write / a.n)
		}
		points = append(points, point)
	}
	return points
}

// containerTops counts the containers in the newest record and ranks the
// heaviest over the window by one metric. Beszel keeps no disk I/O per
// container, so that list is always empty.
func containerTops(records []record, g grid, metric string) (int32, []cloud.HostTopContainer) {
	type sum struct{ total, peak, n float64 }
	sums := map[string]*sum{}
	var count int32
	for _, r := range records {
		at, ok := r.at()
		if !ok || g.slot(at) < 0 {
			continue
		}
		var all []containerStats
		if err := json.Unmarshal(r.Stats, &all); err != nil {
			continue
		}
		// Sorted by created, so the last one read is the newest.
		count = int32(len(all))
		for _, c := range all {
			var v float64
			switch metric {
			case "cpu":
				v = c.CPU
			case "memory":
				v = c.MemMB * mib
			case "network":
				tx, rx, _ := c.net()
				v = tx + rx
			default:
				continue
			}
			s := sums[c.Name]
			if s == nil {
				s = &sum{}
				sums[c.Name] = s
			}
			s.total += v
			s.n++
			s.peak = math.Max(s.peak, v)
		}
	}

	top := make([]cloud.HostTopContainer, 0, len(sums))
	for name, s := range sums {
		top = append(top, cloud.HostTopContainer{Name: name, Avg: s.total / s.n, Peak: s.peak})
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].Avg != top[j].Avg {
			return top[i].Avg > top[j].Avg
		}
		return top[i].Name < top[j].Name
	})
	if len(top) > topSize {
		top = top[:topSize]
	}
	return count, top
}

func sortedSlots(m map[int]*acc) []int {
	slots := make([]int, 0, len(m))
	for s := range m {
		slots = append(slots, s)
	}
	sort.Ints(slots)
	return slots
}
