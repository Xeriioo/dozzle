package beszel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
)

// Windows the hosts page offers, and how far back each reaches.
var historyWindows = map[string]time.Duration{
	"1h":  time.Hour,
	"12h": 12 * time.Hour,
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
	"30d": 30 * 24 * time.Hour,
}

// ErrUnknownWindow is a history window the hosts page does not offer.
var ErrUnknownWindow = errors.New("beszel: unknown window")

// Most alert history entries one answer carries.
const historySize = 50

// System is one Beszel system as the hosts page draws it: where it stands
// now, plus the latest one minute sample when the hub has a recent one.
type System struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	HostID  string `json:"hostId,omitempty"`
	Updated int64  `json:"updated,omitempty"`

	Uptime       uint64     `json:"uptime"`
	AgentVersion string     `json:"agentVersion,omitempty"`
	CPU          float64    `json:"cpu"`
	MemPct       float64    `json:"memPct"`
	DiskPct      float64    `json:"diskPct"`
	GPUPct       float64    `json:"gpuPct,omitempty"`
	Load         [3]float64 `json:"load"`
	Bandwidth    float64    `json:"bandwidth"`
	Temp         float64    `json:"temp,omitempty"`

	Details *SystemDetails `json:"details,omitempty"`
	Latest  *Snapshot      `json:"latest,omitempty"`
}

// SystemDetails is what Beszel learns about a machine once per agent start.
type SystemDetails struct {
	Hostname string `json:"hostname,omitempty"`
	OS       string `json:"os,omitempty"`
	Kernel   string `json:"kernel,omitempty"`
	CPUModel string `json:"cpuModel,omitempty"`
	Cores    int    `json:"cores,omitempty"`
	Threads  int    `json:"threads,omitempty"`
	Arch     string `json:"arch,omitempty"`
	Memory   uint64 `json:"memory,omitempty"`
}

// Snapshot is one sample, every size in bytes and every rate in bytes per
// second whatever the agent version wrote.
type Snapshot struct {
	At        int64              `json:"t"`
	CPU       float64            `json:"cpu"`
	MemUsed   float64            `json:"memUsed"`
	MemTotal  float64            `json:"memTotal"`
	MemCache  float64            `json:"memCache,omitempty"`
	SwapUsed  float64            `json:"swapUsed"`
	SwapTotal float64            `json:"swapTotal"`
	Load      [3]float64         `json:"load"`
	Disks     []Disk             `json:"disks"`
	Temps     map[string]float64 `json:"temps,omitempty"`
	GPUs      []GPU              `json:"gpus,omitempty"`
}

// Disk is the root filesystem, an extra one, or a storage pool.
type Disk struct {
	Name  string  `json:"name"`
	Used  float64 `json:"used"`
	Total float64 `json:"total"`
}

// GPU is one graphics card: busy percent, memory in bytes, power in watts.
type GPU struct {
	Name     string  `json:"name"`
	Usage    float64 `json:"usage"`
	MemUsed  float64 `json:"memUsed,omitempty"`
	MemTotal float64 `json:"memTotal,omitempty"`
	Power    float64 `json:"power,omitempty"`
}

// HistoryPoint is one stored sample of a system, in the same units as
// Snapshot. Disks are keyed by name, used then total; DiskIO by the same
// names, read then written, for every filesystem or pool but the root one.
type HistoryPoint struct {
	At        int64                 `json:"t"`
	CPU       float64               `json:"cpu"`
	CPUMax    float64               `json:"cpuMax,omitempty"`
	MemUsed   float64               `json:"memUsed"`
	MemTotal  float64               `json:"memTotal"`
	MemCache  float64               `json:"memCache,omitempty"`
	MemArc    float64               `json:"memArc,omitempty"`
	SwapUsed  float64               `json:"swapUsed"`
	SwapTotal float64               `json:"swapTotal"`
	DiskRead  float64               `json:"diskRead"`
	DiskWrite float64               `json:"diskWrite"`
	NetSent   float64               `json:"netSent"`
	NetRecv   float64               `json:"netRecv"`
	Load      [3]float64            `json:"load"`
	Disks     map[string][2]float64 `json:"disks,omitempty"`
	DiskIO    map[string][2]float64 `json:"diskIO,omitempty"`
	Temps     map[string]float64    `json:"temps,omitempty"`
	GPUs      map[string]GPU        `json:"gpus,omitempty"`
}

// History is a system's samples over one window, oldest first, with the
// containers Beszel sampled at the same times.
type History struct {
	SystemID   string           `json:"systemId"`
	Window     string           `json:"window"`
	Since      int64            `json:"since"`
	Until      int64            `json:"until"`
	Step       int64            `json:"step"`
	Points     []HistoryPoint   `json:"points"`
	Containers []ContainerPoint `json:"containers"`
}

// Alert is a Beszel alert rule, or one time it fired.
type Alert struct {
	ID        string  `json:"id"`
	SystemID  string  `json:"systemId"`
	System    string  `json:"system,omitempty"`
	HostID    string  `json:"hostId,omitempty"`
	Name      string  `json:"name"`
	Value     float64 `json:"value"`
	Min       float64 `json:"min,omitempty"`
	Triggered bool    `json:"triggered,omitempty"`
	// Derived marks an entry read from the system status rather than from a
	// rule the account owns.
	Derived  bool  `json:"derived,omitempty"`
	Created  int64 `json:"created,omitempty"`
	Resolved int64 `json:"resolved,omitempty"`
}

// Alerts is the rules that are firing now and the ones that fired lately.
type Alerts struct {
	Active  []Alert `json:"active"`
	History []Alert `json:"history"`
}

// fullStats is everything in a system_stats record the hosts page draws.
type fullStats struct {
	systemStats
	MemGB       float64              `json:"m"`
	MemBuffGB   float64              `json:"mb"`
	MemArcGB    float64              `json:"mz"`
	SwapGB      float64              `json:"s"`
	SwapUsedGB  float64              `json:"su"`
	SwapBytes   [2]float64           `json:"swap"`
	DiskTotalGB float64              `json:"d"`
	DiskUsedGB  float64              `json:"du"`
	Load        [3]float64           `json:"la"`
	Temps       map[string]float64   `json:"t"`
	ExtraFs     map[string]fsStats   `json:"efs"`
	GPUs        map[string]gpuStats  `json:"g"`
	Pools       map[string]poolStats `json:"z"`
}

type fsStats struct {
	TotalGB    float64 `json:"d"`
	UsedGB     float64 `json:"du"`
	ReadBytes  float64 `json:"rb"`
	WriteBytes float64 `json:"wb"`
	ReadMB     float64 `json:"r"`
	WriteMB    float64 `json:"w"`
}

// Bytes per second, read then written. Agents before 0.13.0 sent MB/s.
func (f fsStats) io() [2]float64 {
	if f.ReadBytes != 0 || f.WriteBytes != 0 {
		return [2]float64{f.ReadBytes, f.WriteBytes}
	}
	return [2]float64{f.ReadMB * mib, f.WriteMB * mib}
}

type gpuStats struct {
	Name     string  `json:"n"`
	Usage    float64 `json:"u"`
	MemUsed  float64 `json:"mu"` // MB
	MemTotal float64 `json:"mt"` // MB
	Power    float64 `json:"p"`
}

type poolStats struct {
	Name       string  `json:"n"`
	HideUsage  bool    `json:"hu"`
	HideIO     bool    `json:"hi"`
	TotalGB    float64 `json:"d"`
	UsedGB     float64 `json:"du"`
	ReadBytes  float64 `json:"rb"`
	WriteBytes float64 `json:"wb"`
}

func (p poolStats) name(key string) string {
	if p.Name != "" {
		return p.Name
	}
	return key
}

func (s fullStats) memTotal() float64 {
	if s.MemBytes[0] > 0 {
		return s.MemBytes[0]
	}
	return s.MemGB * gib
}

func (s fullStats) memCache() float64 {
	if s.MemBytes[0] > 0 {
		return s.MemBytes[2]
	}
	return s.MemBuffGB * gib
}

func (s fullStats) swap() (used, total float64) {
	if s.SwapBytes[0] > 0 {
		return s.SwapBytes[1], s.SwapBytes[0]
	}
	return s.SwapUsedGB * gib, s.SwapGB * gib
}

// disks lists the root filesystem first, then extra filesystems and pools by
// name. A pool whose usage an extra filesystem already shows is left out, as
// Beszel does.
func (s fullStats) disks() []Disk {
	var out []Disk
	if s.DiskTotalGB > 0 {
		out = append(out, Disk{Name: "/", Used: s.DiskUsedGB * gib, Total: s.DiskTotalGB * gib})
	}
	var extra []Disk
	for name, fs := range s.ExtraFs {
		extra = append(extra, Disk{Name: name, Used: fs.UsedGB * gib, Total: fs.TotalGB * gib})
	}
	for key, pool := range s.Pools {
		if pool.HideUsage || pool.TotalGB <= 0 {
			continue
		}
		extra = append(extra, Disk{Name: pool.name(key), Used: pool.UsedGB * gib, Total: pool.TotalGB * gib})
	}
	sort.Slice(extra, func(i, j int) bool { return extra[i].Name < extra[j].Name })
	return append(out, extra...)
}

// diskIO is the throughput of every extra filesystem and of every pool whose
// I/O no extra filesystem already shows, keyed like disks.
func (s fullStats) diskIO() map[string][2]float64 {
	out := map[string][2]float64{}
	for name, fs := range s.ExtraFs {
		out[name] = fs.io()
	}
	for key, pool := range s.Pools {
		if !pool.HideIO {
			out[pool.name(key)] = [2]float64{pool.ReadBytes, pool.WriteBytes}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s fullStats) memArc() float64 {
	if s.MemBytes[0] > 0 {
		return s.MemBytes[3]
	}
	return s.MemArcGB * gib
}

func (s fullStats) gpus() []GPU {
	var out []GPU
	for id, g := range s.GPUs {
		name := g.Name
		if name == "" {
			name = id
		}
		out = append(out, GPU{Name: name, Usage: g.Usage, MemUsed: g.MemUsed * mib, MemTotal: g.MemTotal * mib, Power: g.Power})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s fullStats) snapshot(at time.Time) *Snapshot {
	swapUsed, swapTotal := s.swap()
	return &Snapshot{
		At:        at.UnixMilli(),
		CPU:       s.CPU,
		MemUsed:   s.memUsed(),
		MemTotal:  s.memTotal(),
		MemCache:  s.memCache(),
		SwapUsed:  swapUsed,
		SwapTotal: swapTotal,
		Load:      s.Load,
		Disks:     s.disks(),
		Temps:     s.Temps,
		GPUs:      s.gpus(),
	}
}

func (s fullStats) point(at time.Time) HistoryPoint {
	swapUsed, swapTotal := s.swap()
	sent, recv, _ := s.net()
	read, write, _ := s.disk()
	p := HistoryPoint{
		At:        at.UnixMilli(),
		CPU:       s.CPU,
		CPUMax:    s.CPUMax,
		MemUsed:   s.memUsed(),
		MemTotal:  s.memTotal(),
		MemCache:  s.memCache(),
		MemArc:    s.memArc(),
		SwapUsed:  swapUsed,
		SwapTotal: swapTotal,
		DiskRead:  read,
		DiskWrite: write,
		NetSent:   sent,
		NetRecv:   recv,
		Load:      s.Load,
		DiskIO:    s.diskIO(),
		Temps:     s.Temps,
	}
	if disks := s.disks(); len(disks) > 0 {
		p.Disks = make(map[string][2]float64, len(disks))
		for _, d := range disks {
			p.Disks[d.Name] = [2]float64{d.Used, d.Total}
		}
	}
	if gpus := s.gpus(); len(gpus) > 0 {
		p.GPUs = make(map[string]GPU, len(gpus))
		for _, g := range gpus {
			p.GPUs[g.Name] = g
		}
	}
	return p
}

// pbDate reads PocketBase's datetime, empty for none.
func pbDate(s string) int64 {
	if s == "" {
		return 0
	}
	t, ok := record{Created: s}.at()
	if !ok {
		return 0
	}
	return t.UnixMilli()
}

// hostFor is the Dozzle host a Beszel system feeds, if one does. Hosts are
// tried in id order so the answer is stable when two map to one system.
func (p *Provider) hostFor(hosts map[string]string, systemName string) string {
	ids := make([]string, 0, len(hosts))
	for id := range hosts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if s, ok := p.systemName(hosts[id]); ok && strings.EqualFold(s, systemName) {
			return id
		}
	}
	return ""
}

type systemRecord struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Updated string `json:"updated"`
	Info    struct {
		Uptime       uint64     `json:"u"`
		AgentVersion string     `json:"v"`
		CPU          float64    `json:"cpu"`
		MemPct       float64    `json:"mp"`
		DiskPct      float64    `json:"dp"`
		GPUPct       float64    `json:"g"`
		Load         [3]float64 `json:"la"`
		Bandwidth    float64    `json:"bb"`
		Temp         float64    `json:"dt"`
	} `json:"info"`
}

// Systems is every system the Beszel account may read, by name, each with the
// Dozzle host it feeds and its latest sample.
//
// PocketBase reads a token it no longer accepts as a guest, and a guest sees no
// systems, so an empty answer is asked again once with a fresh sign in.
func (p *Provider) Systems(ctx context.Context) ([]System, error) {
	out, err := p.readSystems(ctx)
	if err != nil || len(out) > 0 {
		return out, err
	}
	if ids, err := p.client.systems(ctx); err != nil || len(ids) == 0 {
		return out, err
	}
	return p.readSystems(ctx)
}

func (p *Provider) readSystems(ctx context.Context) ([]System, error) {
	var (
		systems []systemRecord
		details = map[string]*SystemDetails{}
		latest  = map[string]*Snapshot{}
	)
	since := p.now().Add(-10 * time.Minute).UTC().Format(pbTime)

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		return p.client.list(gctx, "systems", "", "id,name,status,updated,info", "name", func(raw json.RawMessage) error {
			var s systemRecord
			if err := json.Unmarshal(raw, &s); err != nil {
				return err
			}
			if s.ID != "" {
				systems = append(systems, s)
			}
			return nil
		})
	})
	g.Go(func() error {
		err := p.client.list(gctx, "system_details", "", "system,hostname,os_name,kernel,cpu,cores,threads,arch,memory", "", func(raw json.RawMessage) error {
			var d struct {
				System   string `json:"system"`
				Hostname string `json:"hostname"`
				OS       string `json:"os_name"`
				Kernel   string `json:"kernel"`
				CPU      string `json:"cpu"`
				Cores    int    `json:"cores"`
				Threads  int    `json:"threads"`
				Arch     string `json:"arch"`
				Memory   uint64 `json:"memory"`
			}
			if err := json.Unmarshal(raw, &d); err != nil {
				return err
			}
			details[d.System] = &SystemDetails{
				Hostname: d.Hostname, OS: d.OS, Kernel: d.Kernel, CPUModel: d.CPU,
				Cores: d.Cores, Threads: d.Threads, Arch: d.Arch, Memory: d.Memory,
			}
			return nil
		})
		// Hubs before 0.15 keep no details. The page does without them.
		if err != nil && !errors.Is(err, ErrUnauthorized) {
			return nil
		}
		return err
	})
	g.Go(func() error {
		filter := fmt.Sprintf("type='1m' && created>'%s'", since)
		return p.client.list(gctx, "system_stats", filter, "system,created,stats", "-created", func(raw json.RawMessage) error {
			var r struct {
				record
				System string `json:"system"`
			}
			if err := json.Unmarshal(raw, &r); err != nil {
				return err
			}
			if _, seen := latest[r.System]; seen {
				return nil
			}
			at, ok := r.at()
			var s fullStats
			if !ok || json.Unmarshal(r.Stats, &s) != nil {
				return nil
			}
			latest[r.System] = s.snapshot(at)
			return nil
		})
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}

	hosts := p.hostNames()
	ids := make(map[string]string, len(systems))
	out := make([]System, 0, len(systems))
	for _, s := range systems {
		ids[s.Name] = s.ID
		out = append(out, System{
			ID:           s.ID,
			Name:         s.Name,
			Status:       s.Status,
			HostID:       p.hostFor(hosts, s.Name),
			Updated:      pbDate(s.Updated),
			Uptime:       s.Info.Uptime,
			AgentVersion: s.Info.AgentVersion,
			CPU:          s.Info.CPU,
			MemPct:       s.Info.MemPct,
			DiskPct:      s.Info.DiskPct,
			GPUPct:       s.Info.GPUPct,
			Load:         s.Info.Load,
			Bandwidth:    s.Info.Bandwidth,
			Temp:         s.Info.Temp,
			Details:      details[s.ID],
			Latest:       latest[s.ID],
		})
	}
	if len(ids) > 0 {
		p.mu.Lock()
		p.systemIDs, p.fetched = ids, p.now()
		p.mu.Unlock()
	}
	return out, nil
}

// SystemHost is the Dozzle host a system id feeds, and whether the account
// may read that system at all.
func (p *Provider) SystemHost(ctx context.Context, systemID string) (string, bool, error) {
	if !validID.MatchString(systemID) {
		return "", false, nil
	}
	_, ok, err := p.systemID(ctx, systemID)
	if err != nil || !ok {
		return "", false, err
	}
	p.mu.Lock()
	var name string
	for n, id := range p.systemIDs {
		if id == systemID {
			name = n
			break
		}
	}
	p.mu.Unlock()
	if name == "" {
		return "", false, nil
	}
	return p.hostFor(p.hostNames(), name), true, nil
}

// History is one system's samples over a window the hosts page offers, from
// the finest record type that still reaches back that far.
func (p *Provider) History(ctx context.Context, systemID, window string) (*History, error) {
	span, ok := historyWindows[window]
	if !ok {
		return nil, ErrUnknownWindow
	}
	until := p.now()
	since := until.Add(-span)
	t := tierFor(span)
	var records, containers []record
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		records, err = p.records(gctx, "system_stats", systemID, t, since, until)
		return err
	})
	g.Go(func() (err error) {
		containers, err = p.records(gctx, "container_stats", systemID, t, since, until)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	out := &History{
		SystemID: systemID, Window: window,
		Since: since.UnixMilli(), Until: until.UnixMilli(), Step: t.step.Milliseconds(),
		Points:     make([]HistoryPoint, 0, len(records)),
		Containers: containerPoints(containers),
	}
	for _, r := range records {
		at, ok := r.at()
		if !ok {
			continue
		}
		var s fullStats
		if err := json.Unmarshal(r.Stats, &s); err != nil {
			continue
		}
		out.Points = append(out.Points, s.point(at))
	}
	return out, nil
}

type alertRecord struct {
	ID        string  `json:"id"`
	System    string  `json:"system"`
	AlertID   string  `json:"alert_id"`
	Name      string  `json:"name"`
	Value     float64 `json:"value"`
	Min       float64 `json:"min"`
	Triggered bool    `json:"triggered"`
	Created   string  `json:"created"`
	Updated   string  `json:"updated"`
	Resolved  string  `json:"resolved"`
}

var errEnough = errors.New("enough")

// Alerts is the account's alert rules that are firing, a down system for every
// system Beszel reports down, and the last few times a rule fired.
//
// Beszel keeps alerts per user, so these are the rules the account Dozzle
// signs in with owns, not the ones other Beszel users set up.
func (p *Provider) Alerts(ctx context.Context, systems []System) (*Alerts, error) {
	names := make(map[string]System, len(systems))
	for _, s := range systems {
		names[s.ID] = s
	}
	out := &Alerts{Active: []Alert{}, History: []Alert{}}
	var active, history []alertRecord

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		return p.client.list(gctx, "alerts", "triggered=true", "id,system,name,value,min,triggered,updated", "-updated", func(raw json.RawMessage) error {
			var a alertRecord
			if err := json.Unmarshal(raw, &a); err != nil {
				return err
			}
			active = append(active, a)
			return nil
		})
	})
	g.Go(func() error {
		since := p.now().Add(-30 * 24 * time.Hour).UTC().Format(pbTime)
		err := p.client.list(gctx, "alerts_history", fmt.Sprintf("created>'%s'", since), "id,system,alert_id,name,value,created,resolved", "-created", func(raw json.RawMessage) error {
			var a alertRecord
			if err := json.Unmarshal(raw, &a); err != nil {
				return err
			}
			history = append(history, a)
			if len(history) >= historySize {
				return errEnough
			}
			return nil
		})
		if errors.Is(err, errEnough) {
			return nil
		}
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}

	convert := func(a alertRecord) (Alert, bool) {
		s, ok := names[a.System]
		if !ok {
			return Alert{}, false
		}
		return Alert{
			ID: a.ID, SystemID: a.System, System: s.Name, HostID: s.HostID,
			Name: a.Name, Value: a.Value, Min: a.Min, Triggered: a.Triggered,
			Created: pbDate(a.Created), Resolved: pbDate(a.Resolved),
		}, true
	}
	statusAlert := map[string]bool{}
	for _, a := range active {
		if alert, ok := convert(a); ok {
			alert.Created = pbDate(a.Updated)
			out.Active = append(out.Active, alert)
			if a.Name == "Status" {
				statusAlert[a.System] = true
			}
		}
	}
	for _, s := range systems {
		if s.Status == "down" && !statusAlert[s.ID] {
			out.Active = append(out.Active, Alert{
				ID: "status-" + s.ID, SystemID: s.ID, System: s.Name, HostID: s.HostID,
				Name: "Status", Triggered: true, Derived: true, Created: s.Updated,
			})
		}
	}
	for _, a := range history {
		if alert, ok := convert(a); ok {
			out.History = append(out.History, alert)
		}
	}
	return out, nil
}
