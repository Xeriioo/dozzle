package beszel

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/amir20/dozzle/internal/cloud"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testEmail    = "dozzle@example.com"
	testPassword = "s3cret-password"
)

// fakeHub is just enough of a Beszel hub: one user, a few systems, and stats
// records the test hands it per collection.
type fakeHub struct {
	t        *testing.T
	systems  map[string]string // name to id
	records  map[string][]map[string]any
	raw      map[string][]map[string]any // whole items returned as is
	logins   atomic.Int32
	tokens   atomic.Int32
	mu       sync.Mutex
	filters  []string
	reject   bool // refuse every sign in
	guestFor int  // answer this many systems lists as a guest
	writes   []string
}

func newFakeHub(t *testing.T) (*fakeHub, *httptest.Server) {
	hub := &fakeHub{t: t, systems: map[string]string{}, records: map[string][]map[string]any{}, raw: map[string][]map[string]any{}}
	srv := httptest.NewServer(hub)
	t.Cleanup(srv.Close)
	return hub, srv
}

func jwt(exp time.Time) string {
	payload, _ := json.Marshal(map[string]any{"exp": exp.Unix()})
	return "e30." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

func (h *fakeHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/collections/users/auth-with-password":
		h.logins.Add(1)
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if h.reject || body["identity"] != testEmail || body["password"] != testPassword {
			w.WriteHeader(http.StatusBadRequest)
			// PocketBase never echoes the password, but make sure an echo
			// would not end up in an error either.
			_, _ = fmt.Fprintf(w, `{"message":"Failed to authenticate.","data":%q}`, body["password"])
			return
		}
		n := h.tokens.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]string{"token": fmt.Sprintf("%s-%d", jwt(time.Now().Add(time.Hour)), n)})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/collections/"):
		collection := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/collections/"), "/records")
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		filter := r.URL.Query().Get("filter")
		h.mu.Lock()
		h.filters = append(h.filters, collection+": "+filter)
		guest := collection == "systems" && h.guestFor > 0
		if guest {
			h.guestFor--
		}
		h.mu.Unlock()

		items := []map[string]any{}
		if raw, ok := h.raw[collection]; ok && !guest {
			items = append(items, raw...)
		} else if collection == "systems" && !guest {
			for name, id := range h.systems {
				items = append(items, map[string]any{"id": id, "name": name})
			}
		}
		for _, rec := range h.records[collection] {
			bySystem := !strings.Contains(filter, "system=") || strings.Contains(filter, fmt.Sprintf("system='%s'", rec["system"]))
			if bySystem && strings.Contains(filter, fmt.Sprintf("type='%s'", rec["type"])) {
				items = append(items, map[string]any{"system": rec["system"], "created": rec["created"], "stats": rec["stats"]})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
	case r.URL.Path == "/api/beszel/user-alerts":
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		h.writes = append(h.writes, r.Method+" "+string(body))
		h.mu.Unlock()
		_, _ = w.Write([]byte(`{"success":true}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (h *fakeHub) add(collection, system, typ string, at time.Time, stats any) {
	h.records[collection] = append(h.records[collection], map[string]any{
		"system": system, "type": typ, "created": at.UTC().Format(pbTime), "stats": stats,
	})
}

func testProvider(t *testing.T, srv *httptest.Server, hosts map[string]string, now time.Time) *Provider {
	client, err := NewClient(srv.URL, testEmail, testPassword)
	require.NoError(t, err)
	p := NewProvider(client, hosts, func() map[string]string {
		return map[string]string{"h1": "Serveur-LE-BRIS", "h2": "srvproxy", "h3": "elsewhere"}
	})
	p.now = func() time.Time { return now }
	return p
}

func TestParseHosts(t *testing.T) {
	hosts, err := ParseHosts(" Serveur-LE-BRIS=unraid, srvproxy=srvproxy ,")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"Serveur-LE-BRIS": "unraid", "srvproxy": "srvproxy"}, hosts)

	_, err = ParseHosts("nohost")
	assert.Error(t, err)
	_, err = ParseHosts("a=")
	assert.Error(t, err)
}

func TestTierFor(t *testing.T) {
	assert.Equal(t, "1m", tierFor(30*time.Minute).name)
	assert.Equal(t, "1m", tierFor(time.Hour).name)
	assert.Equal(t, "10m", tierFor(6*time.Hour).name)
	assert.Equal(t, "20m", tierFor(24*time.Hour).name)
	assert.Equal(t, "120m", tierFor(7*24*time.Hour).name)
	assert.Equal(t, "480m", tierFor(60*24*time.Hour).name)
}

func TestHostMetrics(t *testing.T) {
	hub, srv := newFakeHub(t)
	hub.systems = map[string]string{"unraid": "sys1", "srvproxy": "sys2"}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)

	hub.add("system_stats", "sys1", "1m", since.Add(30*time.Second), map[string]any{
		"cpu": 10, "cpum": 30, "mem": []float64{16 << 30, 4 << 30, 0, 0}, "memm": 5 << 30,
		"b": []float64{100, 200}, "dio": []float64{5, 6},
	})
	hub.add("system_stats", "sys1", "1m", since.Add(45*time.Second), map[string]any{
		"cpu": 20, "mem": []float64{16 << 30, 2 << 30, 0, 0},
		"b": []float64{300, 400}, "dio": []float64{7, 8},
	})
	// An older agent: GB and MB/s fields only.
	hub.add("system_stats", "sys1", "1m", since.Add(90*time.Second), map[string]any{
		"cpu": 5, "mu": 2, "mm": 3, "ns": 1, "nr": 2, "dr": 1, "dw": 3,
	})
	// Outside the window, and of another type: both ignored.
	hub.add("system_stats", "sys1", "1m", since.Add(-time.Minute), map[string]any{"cpu": 99})
	hub.add("system_stats", "sys1", "10m", since.Add(10*time.Minute), map[string]any{"cpu": 99})

	hub.add("container_stats", "sys1", "1m", since.Add(30*time.Second), []map[string]any{
		{"n": "web", "c": 10, "m": 100}, {"n": "db", "c": 50, "m": 10},
	})
	hub.add("container_stats", "sys1", "1m", since.Add(90*time.Second), []map[string]any{
		{"n": "web", "c": 20, "m": 100}, {"n": "db", "c": 40, "m": 10}, {"n": "cache", "c": 1, "m": 1},
	})
	hub.add("system_stats", "sys2", "1m", since.Add(30*time.Second), map[string]any{"cpu": 1})

	p := testProvider(t, srv, map[string]string{"Serveur-LE-BRIS": "unraid", "srvproxy": "srvproxy"}, now)
	result, err := p.GetHostMetrics(context.Background(), cloud.HostMetricsQuery{
		SinceNs: since.UnixNano(), UntilNs: now.UnixNano(), Buckets: 60, Top: "cpu",
	})
	require.NoError(t, err)
	assert.Equal(t, time.Minute.Milliseconds(), result.Bucket)
	require.Len(t, result.Hosts, 2, "the unmapped host is left out")

	host := result.Hosts[0]
	assert.Equal(t, "h1", host.HostID)
	require.Len(t, host.Points, 2)

	first := host.Points[0]
	assert.Equal(t, since.UnixMilli(), first.TS)
	assert.InDelta(t, 15, first.CPU, 1e-9)
	assert.InDelta(t, 30, *first.CPUMax, 1e-9)
	assert.Equal(t, int64(3<<30), first.MemoryUsage)
	assert.Equal(t, int64(5<<30), *first.MemoryUsageMax)
	assert.InDelta(t, 200, *first.NetworkTx, 1e-9)
	assert.InDelta(t, 300, *first.NetworkRx, 1e-9)
	assert.InDelta(t, 6, *first.DiskRead, 1e-9)
	assert.InDelta(t, 7, *first.DiskWrite, 1e-9)

	legacy := host.Points[1]
	assert.Equal(t, since.Add(time.Minute).UnixMilli(), legacy.TS)
	assert.Equal(t, int64(2<<30), legacy.MemoryUsage)
	assert.Equal(t, int64(3<<30), *legacy.MemoryUsageMax)
	assert.InDelta(t, 1<<20, *legacy.NetworkTx, 1e-9)
	assert.InDelta(t, 2<<20, *legacy.NetworkRx, 1e-9)
	assert.InDelta(t, 1<<20, *legacy.DiskRead, 1e-9)
	assert.InDelta(t, 3<<20, *legacy.DiskWrite, 1e-9)

	assert.Equal(t, int32(3), host.Containers, "counted from the newest record")
	require.NotNil(t, host.Top)
	require.Len(t, host.Top.CPU, 3)
	assert.Equal(t, cloud.HostTopContainer{Name: "db", Avg: 45, Peak: 50}, host.Top.CPU[0])
	assert.Equal(t, "web", host.Top.CPU[1].Name)
	assert.NotNil(t, host.Top.Memory)
	assert.Empty(t, host.Top.Disk)

	assert.Equal(t, "h2", result.Hosts[1].HostID)
	assert.Len(t, result.Hosts[1].Points, 1)

	for _, f := range hub.filters {
		if strings.HasPrefix(f, "system_stats") {
			assert.Contains(t, f, "type='1m'")
			assert.Contains(t, f, "created>'2026-12-11 11:00:00.000Z'")
			assert.Contains(t, f, "created<='2026-12-11 12:00:00.000Z'")
		}
	}
	assert.Equal(t, int32(1), hub.logins.Load(), "one sign in shared by every host")
}

func TestHostMetricsPicksCoarserTypeForLongWindows(t *testing.T) {
	hub, srv := newFakeHub(t)
	hub.systems = map[string]string{"unraid": "sys1"}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	since := now.Add(-7 * 24 * time.Hour)
	hub.add("system_stats", "sys1", "120m", since.Add(3*time.Hour), map[string]any{"cpu": 12})

	p := testProvider(t, srv, map[string]string{"Serveur-LE-BRIS": "unraid"}, now)
	result, err := p.GetHostMetrics(context.Background(), cloud.HostMetricsQuery{
		SinceNs: since.UnixNano(), UntilNs: now.UnixNano(), Buckets: 120,
	})
	require.NoError(t, err)
	assert.Equal(t, (2 * time.Hour).Milliseconds(), result.Bucket, "never finer than the type read")
	require.Len(t, result.Hosts, 1)
	require.Len(t, result.Hosts[0].Points, 1)
	assert.InDelta(t, 12, result.Hosts[0].Points[0].CPU, 1e-9)
}

func TestHostMetricsTopOnlySkipsSystemStats(t *testing.T) {
	hub, srv := newFakeHub(t)
	hub.systems = map[string]string{"unraid": "sys1"}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	p := testProvider(t, srv, map[string]string{"Serveur-LE-BRIS": "unraid"}, now)
	_, err := p.GetHostMetrics(context.Background(), cloud.HostMetricsQuery{
		SinceNs: now.Add(-time.Hour).UnixNano(), UntilNs: now.UnixNano(), Buckets: 60, Top: "memory", TopOnly: true,
	})
	require.NoError(t, err)
	for _, f := range hub.filters {
		assert.False(t, strings.HasPrefix(f, "system_stats"), f)
	}
}

func TestContainerMetrics(t *testing.T) {
	hub, srv := newFakeHub(t)
	hub.systems = map[string]string{"unraid": "sys1"}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	hub.add("container_stats", "sys1", "1m", since.Add(30*time.Second), []map[string]any{
		{"n": "web", "c": 10, "m": 100, "b": []float64{1, 2}}, {"n": "db", "c": 50, "m": 10},
	})
	hub.add("container_stats", "sys1", "1m", since.Add(40*time.Second), []map[string]any{
		{"n": "web", "c": 30, "m": 300, "b": []float64{3, 4}},
	})

	p := testProvider(t, srv, map[string]string{"Serveur-LE-BRIS": "unraid"}, now)
	result, err := p.GetContainerMetrics(context.Background(), "/web", "h1", since.UnixNano(), now.UnixNano(), 60)
	require.NoError(t, err)
	require.Len(t, result.Points, 1)
	point := result.Points[0]
	assert.InDelta(t, 20, point.CPU, 1e-9)
	assert.InDelta(t, 30, *point.CPUMax, 1e-9)
	assert.Equal(t, int64(200<<20), point.MemoryUsage)
	assert.Equal(t, int64(300<<20), *point.MemoryUsageMax)
	assert.InDelta(t, 2, *point.NetworkTx, 1e-9)
	assert.InDelta(t, 3, *point.NetworkRx, 1e-9)
	assert.Nil(t, point.DiskRead, "Beszel keeps no disk I/O per container")

	// A host with no Beszel system reads as nothing recorded, without asking.
	before := len(hub.filters)
	empty, err := p.GetContainerMetrics(context.Background(), "web", "h3", since.UnixNano(), now.UnixNano(), 60)
	require.NoError(t, err)
	assert.Empty(t, empty.Points)
	assert.NotNil(t, empty.Points)
	assert.Len(t, hub.filters, before)
}

func TestIdentityMappingWhenNoHostsGiven(t *testing.T) {
	hub, srv := newFakeHub(t)
	hub.systems = map[string]string{"srvproxy": "sys2"}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	hub.add("system_stats", "sys2", "1m", now.Add(-time.Minute), map[string]any{"cpu": 3})

	p := testProvider(t, srv, nil, now)
	result, err := p.GetHostMetrics(context.Background(), cloud.HostMetricsQuery{
		SinceNs: now.Add(-time.Hour).UnixNano(), UntilNs: now.UnixNano(), Buckets: 60,
	})
	require.NoError(t, err)
	require.Len(t, result.Hosts, 1)
	assert.Equal(t, "h2", result.Hosts[0].HostID)
}

func TestClientSharesOneSignIn(t *testing.T) {
	hub, srv := newFakeHub(t)
	hub.systems = map[string]string{"unraid": "sys1"}
	client, err := NewClient(srv.URL, testEmail, testPassword)
	require.NoError(t, err)

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := client.systems(context.Background())
			assert.NoError(t, err)
		}()
	}
	wg.Wait()
	assert.Equal(t, int32(1), hub.logins.Load())
}

func TestClientSignsInAgainWhenTreatedAsGuest(t *testing.T) {
	hub, srv := newFakeHub(t)
	hub.systems = map[string]string{"unraid": "sys1"}
	hub.guestFor = 1
	client, err := NewClient(srv.URL, testEmail, testPassword)
	require.NoError(t, err)

	systems, err := client.systems(context.Background())
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"unraid": "sys1"}, systems)
	assert.Equal(t, int32(2), hub.logins.Load())
}

func TestClientErrorsNeverCarryThePassword(t *testing.T) {
	hub, srv := newFakeHub(t)
	hub.reject = true
	client, err := NewClient(srv.URL, testEmail, testPassword)
	require.NoError(t, err)

	err = client.Login(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrUnauthorized)
	assert.NotContains(t, err.Error(), testPassword)
	assert.NotContains(t, err.Error(), testEmail)
}

func TestNewClientValidates(t *testing.T) {
	_, err := NewClient("ftp://hub", testEmail, testPassword)
	assert.Error(t, err)
	_, err = NewClient("http://hub:8090/", "", testPassword)
	assert.Error(t, err)
	c, err := NewClient("http://hub:8090/", testEmail, testPassword)
	require.NoError(t, err)
	assert.Equal(t, "http://hub:8090", c.base)
}

func TestTokenExpiry(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	exp := time.Unix(2_000_000, 0)
	assert.Equal(t, exp, tokenExpiry(jwt(exp), now))
	assert.Equal(t, now.Add(fallbackLifetime), tokenExpiry("not-a-jwt", now))
}
