package beszel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"golang.org/x/sync/errgroup"
)

// ContainerPoint is every container Beszel sampled at one time, by name: CPU
// percent, memory in bytes, then sent and received in bytes per second.
type ContainerPoint struct {
	At         int64                 `json:"t"`
	Containers map[string][4]float64 `json:"c"`
}

func containerPoints(records []record) []ContainerPoint {
	out := make([]ContainerPoint, 0, len(records))
	for _, r := range records {
		at, ok := r.at()
		if !ok {
			continue
		}
		var all []containerStats
		if err := json.Unmarshal(r.Stats, &all); err != nil {
			continue
		}
		p := ContainerPoint{At: at.UnixMilli(), Containers: make(map[string][4]float64, len(all))}
		for _, c := range all {
			sent, recv, _ := c.net()
			p.Containers[c.Name] = [4]float64{c.CPU, c.MemMB * mib, sent, recv}
		}
		out = append(out, p)
	}
	return out
}

// KeepContainers drops every container series keep refuses.
func (h *History) KeepContainers(keep func(name string) bool) {
	for _, p := range h.Containers {
		for name := range p.Containers {
			if !keep(name) {
				delete(p.Containers, name)
			}
		}
	}
}

// Container is one row of Beszel's containers table for a system. Memory is
// in bytes and the network in bytes per second.
type Container struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Image     string  `json:"image"`
	Status    string  `json:"status"`
	Health    int     `json:"health"`
	CPU       float64 `json:"cpu"`
	Memory    float64 `json:"memory"`
	Net       float64 `json:"net"`
	Ports     string  `json:"ports,omitempty"`
	Updatable bool    `json:"updatable,omitempty"`
	Updated   int64   `json:"updated"`
}

// Pool is one storage pool as Beszel's storage pools table lists it, sizes
// in bytes.
type Pool struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Health  string `json:"health,omitempty"`
	Size    uint64 `json:"size"`
	Alloc   uint64 `json:"alloc"`
	Free    uint64 `json:"free"`
	Raw     bool   `json:"raw,omitempty"`
	Scrub   string `json:"scrub,omitempty"`
	Updated int64  `json:"updated,omitempty"`
}

// Inventory is what runs on a system now: its containers and its pools.
type Inventory struct {
	Containers []Container `json:"containers"`
	Pools      []Pool      `json:"pools"`
}

// KeepContainers drops every container keep refuses.
func (inv *Inventory) KeepContainers(keep func(name string) bool) {
	kept := inv.Containers[:0]
	for _, c := range inv.Containers {
		if keep(c.Name) {
			kept = append(kept, c)
		}
	}
	inv.Containers = kept
}

// Inventory reads a system's containers and storage pools. Hubs that predate
// either collection answer without it.
func (p *Provider) Inventory(ctx context.Context, systemID string) (*Inventory, error) {
	if !validID.MatchString(systemID) {
		return nil, fmt.Errorf("beszel: unexpected system id %q", systemID)
	}
	out := &Inventory{Containers: []Container{}, Pools: []Pool{}}
	filter := fmt.Sprintf("system='%s'", systemID)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		return optional(p.client.list(gctx, "containers", filter, "id,name,image,status,health,cpu,memory,net,ports,updatable,updated", "name", func(raw json.RawMessage) error {
			var c Container
			if err := json.Unmarshal(raw, &c); err != nil {
				return err
			}
			c.Memory *= mib
			out.Containers = append(out.Containers, c)
			return nil
		}))
	})
	g.Go(func() error {
		return optional(p.client.list(gctx, "zfs_pools", filter, "id,name,display_name,health,size,alloc,free,raw,scrub,updated", "name", func(raw json.RawMessage) error {
			var r struct {
				Pool
				Key     string `json:"name"`
				Display string `json:"display_name"`
				Scrub   *struct {
					State    string `json:"state"`
					Progress string `json:"progress"`
				} `json:"scrub"`
				Updated string `json:"updated"`
			}
			if err := json.Unmarshal(raw, &r); err != nil {
				return err
			}
			pool := r.Pool
			pool.Name, pool.Kind = r.Display, "ZFS"
			if pool.Name == "" {
				pool.Name = r.Key
			}
			if len(r.Key) > 2 && r.Key[:2] == "b:" {
				pool.Kind = "Btrfs"
			}
			if r.Scrub != nil && r.Scrub.State != "" {
				pool.Scrub = r.Scrub.State
				if r.Scrub.Progress != "" {
					pool.Scrub += " (" + r.Scrub.Progress + ")"
				}
			}
			pool.Updated = pbDate(r.Updated)
			out.Pools = append(out.Pools, pool)
			return nil
		}))
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

// optional turns a collection the hub does not have into an empty answer.
func optional(err error) error {
	if errors.Is(err, errNotFound) {
		return nil
	}
	return err
}

// Alert names Dozzle lets a user set on a system, with the largest threshold
// each takes. Status and ContainerHealth have no threshold.
var alertMax = map[string]float64{
	"Status": 0, "ContainerHealth": 0,
	"CPU": 100, "CPUIOWait": 100, "CPUSteal": 100, "Memory": 100, "Disk": 100, "GPU": 100, "Battery": 100,
	"Bandwidth": 5 * 1024, "Temperature": 200,
	"LoadAvg1": 100, "LoadAvg5": 100, "LoadAvg15": 100,
}

// ErrBadRule is an alert rule Dozzle does not set: an unknown name, or a
// threshold or duration out of range.
var ErrBadRule = errors.New("beszel: bad alert rule")

// AlertRule is one of the account's alert rules on a system.
type AlertRule struct {
	Name      string  `json:"name"`
	Value     float64 `json:"value"`
	Min       float64 `json:"min"`
	Triggered bool    `json:"triggered,omitempty"`
}

// AlertRules is every rule the account set on a system, by name.
func (p *Provider) AlertRules(ctx context.Context, systemID string) ([]AlertRule, error) {
	if !validID.MatchString(systemID) {
		return nil, fmt.Errorf("beszel: unexpected system id %q", systemID)
	}
	out := []AlertRule{}
	err := p.client.list(ctx, "alerts", fmt.Sprintf("system='%s'", systemID), "name,value,min,triggered", "name", func(raw json.RawMessage) error {
		var a AlertRule
		if err := json.Unmarshal(raw, &a); err != nil {
			return err
		}
		if _, ok := alertMax[a.Name]; ok {
			out = append(out, a)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, err
}

// SetAlertRule creates or replaces the account's rule of that name on a
// system, through the hub's own user-alerts endpoint so the hub checks the
// account may see the system. min is how many minutes the condition must hold.
func (p *Provider) SetAlertRule(ctx context.Context, systemID, name string, value, min float64) error {
	limit, ok := alertMax[name]
	switch {
	case !validID.MatchString(systemID), !ok,
		min < 1 || min > 60 || min != float64(int(min)),
		limit > 0 && (value <= 0 || value > limit):
		return ErrBadRule
	}
	if limit == 0 {
		value = 0
	}
	return p.client.send(ctx, "POST", "/api/beszel/user-alerts", map[string]any{
		"name": name, "value": value, "min": int(min), "systems": []string{systemID}, "overwrite": true,
	})
}

// DeleteAlertRule removes the account's rule of that name on a system.
func (p *Provider) DeleteAlertRule(ctx context.Context, systemID, name string) error {
	if _, ok := alertMax[name]; !ok || !validID.MatchString(systemID) {
		return ErrBadRule
	}
	return p.client.send(ctx, "DELETE", "/api/beszel/user-alerts", map[string]any{
		"name": name, "systems": []string{systemID},
	})
}
