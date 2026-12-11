package beszel

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func hostsHub(t *testing.T, now time.Time) (*fakeHub, *Provider) {
	hub, srv := newFakeHub(t)
	hub.raw["systems"] = []map[string]any{
		{"id": "sysA", "name": "Serveur-LE-BRIS", "status": "up", "updated": now.UTC().Format(pbTime),
			"info": map[string]any{"u": 3600, "v": "0.21.2", "cpu": 12.5, "mp": 40, "dp": 55, "la": []float64{1, 0.5, 0.25}, "bb": 2048, "dt": 48}},
		{"id": "sysB", "name": "nas", "status": "down", "updated": now.UTC().Format(pbTime), "info": map[string]any{}},
	}
	hub.raw["system_details"] = []map[string]any{
		{"system": "sysA", "hostname": "tower", "os_name": "Slackware", "kernel": "6.18", "cpu": "Ryzen", "cores": 8, "threads": 16, "arch": "amd64", "memory": 32 * gib},
	}
	p := testProvider(t, srv, nil, now)
	return hub, p
}

func TestSystemsMapsHostsDetailsAndLatestSample(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	hub, p := hostsHub(t, now)
	hub.add("system_stats", "sysA", "1m", now.Add(-time.Minute), map[string]any{
		"cpu": 20.0,
		"mem": []float64{16 * gib, 4 * gib, 2 * gib, 0},
		"s":   2.0, "su": 0.5, // legacy swap in GB
		"d": 100.0, "du": 25.0,
		"la":  []float64{2, 1, 0.5},
		"t":   map[string]float64{"cpu": 51},
		"efs": map[string]any{"data": map[string]any{"d": 1000.0, "du": 400.0}},
		"z": map[string]any{
			"b:1": map[string]any{"n": "cache", "d": 500.0, "du": 100.0},
			"b:2": map[string]any{"n": "/etc/hostname", "hu": true, "d": 10.0, "du": 1.0},
		},
		"g": map[string]any{"0": map[string]any{"n": "Arc", "u": 33.0, "mu": 512.0, "mt": 2048.0, "p": 9.0}},
	})

	systems, err := p.Systems(context.Background())
	require.NoError(t, err)
	require.Len(t, systems, 2)

	a := systems[0]
	assert.Equal(t, "sysA", a.ID)
	assert.Equal(t, "h1", a.HostID, "a system feeds the Dozzle host of the same name")
	assert.Equal(t, uint64(3600), a.Uptime)
	assert.Equal(t, "0.21.2", a.AgentVersion)
	assert.Equal(t, [3]float64{1, 0.5, 0.25}, a.Load)
	require.NotNil(t, a.Details)
	assert.Equal(t, "Ryzen", a.Details.CPUModel)
	require.NotNil(t, a.Latest)
	assert.InDelta(t, 4*gib, a.Latest.MemUsed, 1)
	assert.InDelta(t, 16*gib, a.Latest.MemTotal, 1)
	assert.InDelta(t, 0.5*gib, a.Latest.SwapUsed, 1)
	assert.InDelta(t, 2*gib, a.Latest.SwapTotal, 1)
	assert.Equal(t, []Disk{
		{Name: "/", Used: 25 * gib, Total: 100 * gib},
		{Name: "cache", Used: 100 * gib, Total: 500 * gib},
		{Name: "data", Used: 400 * gib, Total: 1000 * gib},
	}, a.Latest.Disks, "a pool whose usage another chart shows is left out")
	require.Len(t, a.Latest.GPUs, 1)
	assert.InDelta(t, 512*mib, a.Latest.GPUs[0].MemUsed, 1)

	b := systems[1]
	assert.Equal(t, "down", b.Status)
	assert.Empty(t, b.HostID, "no Dozzle host is called nas")
	assert.Nil(t, b.Latest)
	assert.Nil(t, b.Details)
}

func TestSystemHost(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	_, p := hostsHub(t, now)
	_, err := p.Systems(context.Background())
	require.NoError(t, err)

	host, ok, err := p.SystemHost(context.Background(), "sysA")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "h1", host)

	host, ok, err = p.SystemHost(context.Background(), "sysB")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Empty(t, host)

	_, ok, err = p.SystemHost(context.Background(), "x' || '1'='1")
	require.NoError(t, err)
	assert.False(t, ok, "an id that is not one is never sent to the hub")
}

func TestHistory(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	hub, p := hostsHub(t, now)
	hub.add("system_stats", "sysA", "120m", now.Add(-48*time.Hour), map[string]any{
		"cpu": 30.0, "cpum": 80.0, "mu": 3.0, "m": 8.0, "ns": 1.0, "nr": 2.0, "dr": 0.5, "dw": 0.25,
		"d": 100.0, "du": 50.0, "t": map[string]float64{"nvme": 40},
	})
	hub.add("system_stats", "sysA", "1m", now.Add(-time.Minute), map[string]any{"cpu": 99.0})

	h, err := p.History(context.Background(), "sysA", "7d")
	require.NoError(t, err)
	assert.Equal(t, int64(2*time.Hour/time.Millisecond), h.Step)
	require.Len(t, h.Points, 1, "a week reads the two hour records only")
	pt := h.Points[0]
	assert.Equal(t, 30.0, pt.CPU)
	assert.Equal(t, 80.0, pt.CPUMax)
	assert.InDelta(t, 3*gib, pt.MemUsed, 1)
	assert.InDelta(t, 8*gib, pt.MemTotal, 1)
	assert.InDelta(t, 1*mib, pt.NetSent, 1)
	assert.InDelta(t, 2*mib, pt.NetRecv, 1)
	assert.InDelta(t, 0.5*mib, pt.DiskRead, 1)
	assert.Equal(t, [2]float64{50 * gib, 100 * gib}, pt.Disks["/"])
	assert.Equal(t, 40.0, pt.Temps["nvme"])

	_, err = p.History(context.Background(), "sysA", "2w")
	assert.ErrorIs(t, err, ErrUnknownWindow)
}

func TestAlerts(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	hub, p := hostsHub(t, now)
	hub.raw["alerts"] = []map[string]any{
		{"id": "al1", "system": "sysA", "name": "CPU", "value": 80, "min": 10, "triggered": true, "updated": now.UTC().Format(pbTime)},
		{"id": "al2", "system": "hidden", "name": "CPU", "value": 80, "triggered": true},
	}
	hub.raw["alerts_history"] = []map[string]any{
		{"id": "ah1", "system": "sysA", "alert_id": "al1", "name": "CPU", "value": 91.5, "created": now.Add(-time.Hour).UTC().Format(pbTime), "resolved": ""},
	}

	systems, err := p.Systems(context.Background())
	require.NoError(t, err)
	alerts, err := p.Alerts(context.Background(), systems)
	require.NoError(t, err)

	require.Len(t, alerts.Active, 2)
	assert.Equal(t, "al1", alerts.Active[0].ID)
	assert.Equal(t, "Serveur-LE-BRIS", alerts.Active[0].System)
	assert.Equal(t, "h1", alerts.Active[0].HostID)
	assert.True(t, alerts.Active[1].Derived, "a down system reads as a status alert")
	assert.Equal(t, "sysB", alerts.Active[1].SystemID)

	require.Len(t, alerts.History, 1)
	assert.Equal(t, 91.5, alerts.History[0].Value)
	assert.Zero(t, alerts.History[0].Resolved)

	// A caller who sees only one system hears nothing about the others.
	alerts, err = p.Alerts(context.Background(), systems[:1])
	require.NoError(t, err)
	require.Len(t, alerts.Active, 1)
	assert.Equal(t, "al1", alerts.Active[0].ID)
}
