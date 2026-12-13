package homelab

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const disksJSON = `{"pools":[{"name":"cache","label":"cache","fs":"btrfs","mount":"/mnt/cache","used":"107.0 GB","size":"232.9 GB","pct":46,
"profile_data":"single","profile_meta":"dup","io_errors":0,"devices":[{"device":"nvme1n1","model":"Samsung SSD 980 250GB","temp":40,
"asleep":false,"smart":true,"healthy":true,"passed":true,"hours":26243,"nvme":true,"wear":72,"tbw":126.9,"media_errors":0}],"count":1,
"tbw_rating":150,"tbw_pct":85,"healthy":true},{"name":"flash","label":"clé USB","fs":"vfat","mount":"/mnt/flash","used":"3.2 GB",
"size":"59.7 GB","pct":5,"profile_data":"","profile_meta":"","io_errors":0,"devices":[{"device":"sda","model":"","temp":null,"asleep":false,
"smart":true,"healthy":true,"passed":null,"hours":null,"reallocated":null,"pending":null,"crc":null}],"count":1,"healthy":true}],
"warnings":0,"updated":1797184607,"updated_str":"18:56:47"}`

const backupsJSON = `{"jobs":[{"name":"appdata","tool":"Backrest (gdrive)","last":"il y a 19 h","ok":true,"versions":"11","source":"","target":"","duration":"","error":""},
{"name":"boot","tool":"Backrest (gdrive)","last":"il y a 3 j","ok":false,"versions":"9","error":"dernière opération en erreur","last_ts":1797000000,"error_ts":1797100000},
{"name":"new","tool":"Backrest (srvmail)","last":"jamais","ok":false,"versions":"0","error":"en retard"}],
"failing":2,"btrbk":{"subvolumes":[{"pool":"cache","name":"appdata","last":"il y a 2 h","ts":1797174300,"replica":"il y a 18 h"}],"newest":"il y a 2 h","ok":true},
"updated":1797184607,"updated_str":"18:56:47"}`

func glanceDir(t *testing.T) string {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "disks.json"), []byte(disksJSON), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "backups.json"), []byte(backupsJSON), 0o600))
	return dir
}

func TestGlanceReadsTheCollectorFilesFromADirectory(t *testing.T) {
	g := newGlance(glanceDir(t), newFetcher(time.Second), time.Minute)

	storage, err := g.Storage(t.Context())
	require.NoError(t, err)
	require.Len(t, storage.Value.Pools, 2)
	cache := storage.Value.Pools[0]
	assert.Equal(t, "cache", cache.Name)
	assert.InDelta(t, 46, *cache.Pct, 0)
	assert.InDelta(t, 85, *cache.TBWPct, 0)
	assert.InDelta(t, 72, *cache.Devices[0].Wear, 0)
	flash := storage.Value.Pools[1].Devices[0]
	assert.Nil(t, flash.Temp)
	assert.Nil(t, flash.Passed)

	backups, err := g.Backups(t.Context())
	require.NoError(t, err)
	jobs := backups.Value.Jobs
	require.Len(t, jobs, 3)
	assert.Equal(t, "gdrive", jobs[0].Repo)
	// Rebuilt from "il y a 19 h", relative to when the file was written.
	assert.Equal(t, int64(1797184607-19*3600), jobs[0].LastTS)
	assert.True(t, jobs[0].Approx)
	// A collector that writes timestamps is taken at its word.
	assert.Equal(t, int64(1797000000), jobs[1].LastTS)
	assert.False(t, jobs[1].Approx)
	assert.Equal(t, int64(0), jobs[2].LastTS)
	assert.True(t, backups.Value.Btrbk.Ok)
}

func TestGlanceReadsOverHTTP(t *testing.T) {
	srv := httptest.NewServer(http.StripPrefix("/assets/data", http.FileServer(http.Dir(glanceDir(t)))))
	defer srv.Close()
	g := newGlance(srv.URL+"/assets/data/", newFetcher(time.Second), time.Minute)

	storage, err := g.Storage(t.Context())
	require.NoError(t, err)
	assert.Len(t, storage.Value.Pools, 2)
}

func TestGlanceSaysWhichFileIsMissingOrBroken(t *testing.T) {
	dir := t.TempDir()
	g := newGlance(dir, newFetcher(time.Second), time.Minute)
	_, err := g.Storage(t.Context())
	require.EqualError(t, err, "glance collector: disks.json not found")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "backups.json"), []byte("{"), 0o600))
	_, err = g.Backups(t.Context())
	require.EqualError(t, err, "glance collector: backups.json is not valid JSON")
}

func TestParseAgo(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"il y a 5 min": 5 * time.Minute,
		"il y a 19 h":  19 * time.Hour,
		"il y a 4 j":   96 * time.Hour,
	} {
		got, ok := parseAgo(in)
		assert.True(t, ok, in)
		assert.Equal(t, want, got, in)
	}
	_, ok := parseAgo("jamais")
	assert.False(t, ok)
}

const decisionsJSON = `[{"duration":"31s","id":1,"origin":"crowdsec","scenario":"crowdsecurity/http-probing","scope":"Ip","type":"captcha","value":"192.0.2.1"},
{"duration":"3h59m12.5s","id":2,"origin":"cscli","scenario":"manual","scope":"Ip","type":"ban","value":"192.0.2.2"}]`

const metricsText = `# HELP cs_active_decisions Number of active decisions.
# TYPE cs_active_decisions gauge
cs_active_decisions{action="ban",origin="CAPI",reason="http:scan"} 14737
cs_active_decisions{action="captcha",origin="crowdsec",reason="crowdsecurity/http-probing"} 8
cs_alerts{kind="crowdsec",reason="crowdsecurity/http-probing"} 861
cs_alerts{kind="waf",reason="crowdsecurity/vpatch-env-access"} 283
cs_alerts{kind="cscli",reason="a \"quoted\" reason"} 1
cs_machines_last_heartbeat_timestamp{machine="srvmail"} 1.797184727987007e+09
cs_lapi_bouncer_requests_total{bouncer="x",method="GET",route="/v1/decisions"} 1
go_goroutines 42
`

func TestCrowdSecReadsDecisionsWithTheBouncerKey(t *testing.T) {
	var gotKey, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/decisions":
			gotKey, gotQuery = r.Header.Get("X-Api-Key"), r.URL.RawQuery
			_, _ = w.Write([]byte(decisionsJSON))
		case "/metrics":
			_, _ = w.Write([]byte(metricsText))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := newCrowdSec(srv.URL+"/", "bouncer-key", srv.URL+"/metrics", newFetcher(time.Second), time.Minute)
	c.now = func() time.Time { return time.Unix(1_000_000, 0) }

	d, err := c.Decisions(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "bouncer-key", gotKey)
	assert.Equal(t, "origins=crowdsec%2Ccscli", gotQuery)
	require.Len(t, d.Value, 2)
	// Longest-lived first.
	assert.Equal(t, int64(2), d.Value[0].ID)
	assert.Equal(t, time.Unix(1_000_000+4*3600-48, 0), d.Value[0].ExpiresAt)

	stats, err := c.Stats(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []DecisionCount{
		{Origin: "CAPI", Action: "ban", Reason: "http:scan", Count: 14737},
		{Origin: "crowdsec", Action: "captcha", Reason: "crowdsecurity/http-probing", Count: 8},
	}, stats.Value.Active)
	require.Len(t, stats.Value.Alerts, 3)
	assert.Equal(t, AlertCount{Kind: "crowdsec", Scenario: "crowdsecurity/http-probing", Count: 861}, stats.Value.Alerts[0])
	assert.Equal(t, `a "quoted" reason`, stats.Value.Alerts[2].Scenario)
	assert.Equal(t, []MachineHeartbeat{{Name: "srvmail", LastAt: time.Unix(1797184727, 0)}}, stats.Value.Machines)
}

func TestCrowdSecErrorsNeverCarryTheKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "forbidden secret-key-123", http.StatusForbidden)
	}))
	defer srv.Close()

	c := newCrowdSec(srv.URL, "secret-key-123", "", newFetcher(time.Second), time.Minute)
	_, err := c.Decisions(t.Context())
	require.EqualError(t, err, "crowdsec LAPI answered HTTP 403")
	assert.NotContains(t, err.Error(), "secret-key-123")

	stats, err := c.Stats(t.Context())
	require.NoError(t, err)
	assert.False(t, c.HasStats())
	assert.Nil(t, stats.Value.Alerts)
}

func TestCrowdSecNoDecisionsIsAnEmptyList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("null"))
	}))
	defer srv.Close()

	c := newCrowdSec(srv.URL, "k", "", newFetcher(time.Second), time.Minute)
	d, err := c.Decisions(t.Context())
	require.NoError(t, err)
	assert.NotNil(t, d.Value)
	assert.Empty(t, d.Value)
}

func TestFetcherRefusesAnOversizedAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", maxBody+1)))
	}))
	defer srv.Close()

	_, err := newFetcher(5*time.Second).get(t.Context(), "big", srv.URL, nil)
	require.ErrorContains(t, err, "answer larger than")
}

func TestNewBuildsOnlyWhatIsConfigured(t *testing.T) {
	s, err := New(Config{})
	require.NoError(t, err)
	assert.Nil(t, s)
	assert.Nil(t, s.Features())

	s, err = New(Config{GlanceData: "/data/glance"})
	require.NoError(t, err)
	assert.NotNil(t, s.Glance)
	assert.Nil(t, s.CrowdSec)
	assert.Equal(t, map[string]any{"storage": true, "backups": true, "security": false, "links": map[string]string{}}, s.Features())

	_, err = New(Config{CrowdSecURL: "http://lapi:8080"})
	require.EqualError(t, err, "crowdsec needs a bouncer key")
	_, err = New(Config{CrowdSecKey: "k"})
	require.EqualError(t, err, "crowdsec settings given without the LAPI URL")
	_, err = New(Config{CrowdSecURL: "lapi:8080", CrowdSecKey: "k"})
	require.EqualError(t, err, "crowdsec URL must be http(s)")
	_, err = New(Config{GlanceData: "ftp://x/data"})
	require.Error(t, err)
}

func TestParseLinks(t *testing.T) {
	links, err := ParseLinks(" Backrest=https://backrest.lan , glance=http://192.168.1.98:3852 ")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"backrest": "https://backrest.lan", "glance": "http://192.168.1.98:3852"}, links)

	empty, err := ParseLinks("")
	require.NoError(t, err)
	assert.Empty(t, empty)

	for _, bad := range []string{"backrest", "x=javascript:alert(1)", "x=https://user:pw@host", "=https://a"} {
		_, err := ParseLinks(bad)
		assert.Error(t, err, bad)
	}
}
