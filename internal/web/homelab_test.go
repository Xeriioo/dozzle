package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amir20/dozzle/internal/auth"
	"github.com/amir20/dozzle/internal/homelab"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const homelabKey = "bouncer-key-never-shown"

// homelabFixture writes collector files describing a homelab with one of each
// problem, written `age` ago.
func homelabFixture(t *testing.T, age time.Duration) string {
	t.Helper()
	updated := time.Now().Add(-age).Unix()
	disks := fmt.Sprintf(`{"pools":[
{"name":"cache","fs":"btrfs","pct":92,"io_errors":0,"healthy":true,"tbw_pct":85,"devices":[{"device":"nvme1n1","healthy":true,"passed":true,"nvme":true,"wear":95}]},
{"name":"storage","fs":"btrfs","pct":71,"io_errors":0,"healthy":false,"devices":[{"device":"sdb","healthy":true,"passed":true},{"device":"sdc","healthy":false,"passed":true,"reallocated":8}]},
{"name":"flash","fs":"vfat","pct":5,"io_errors":0,"healthy":true,"devices":[{"device":"sda","healthy":true,"passed":null}]}
],"warnings":2,"updated":%d}`, updated)
	backups := fmt.Sprintf(`{"jobs":[
{"name":"appdata","tool":"Backrest (gdrive)","last":"il y a 19 h","ok":true,"versions":"11","error":""},
{"name":"boot","tool":"Backrest (gdrive)","last":"il y a 3 j","ok":false,"versions":"9","error":"dernière opération en erreur","error_ts":%d},
{"name":"mail","tool":"Backrest (srvmail)","last":"il y a 9 j","ok":false,"versions":"2","error":""}],
"failing":2,"btrbk":{"subvolumes":[{"pool":"cache","name":"appdata","last":"il y a 2 h","ts":%d}],"newest":"il y a 2 h","ok":true},"updated":%d}`,
		updated-3600, updated-7200, updated)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "disks.json"), []byte(disks), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "backups.json"), []byte(backups), 0o600))
	return dir
}

// crowdsecLAPI answers the decisions with the bouncer key, and the metrics with
// one machine that has gone quiet. down makes every answer a 500.
func crowdsecLAPI(t *testing.T, down *bool) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if *down {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		switch r.URL.Path {
		case "/v1/decisions":
			if r.Header.Get("X-Api-Key") != homelabKey {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(`[{"id":1,"origin":"crowdsec","scenario":"crowdsecurity/http-probing","scope":"Ip","type":"ban","value":"203.0.113.7","duration":"3h59m"}]`))
		case "/metrics":
			fmt.Fprintln(w, `cs_active_decisions{action="ban",origin="CAPI",reason="http:scan"} 14737`)
			fmt.Fprintln(w, `cs_alerts{kind="ip",reason="crowdsecurity/http-probing"} 861`)
			fmt.Fprintln(w, `cs_appsec_reqs_total{appsec_engine="a",source="172.18.0.5"} 900`)
			fmt.Fprintln(w, `cs_appsec_reqs_total{appsec_engine="a",source="172.18.0.6"} 100`)
			fmt.Fprintln(w, `cs_appsec_block_total{appsec_engine="a",source="172.18.0.5"} 40`)
			fmt.Fprintln(w, `cs_appsec_rule_hits{appsec_engine="a",rule_name="crowdsecurity/vpatch-env-access",source="172.18.0.5",type="inband"} 30`)
			fmt.Fprintln(w, `cs_appsec_rule_hits{appsec_engine="a",rule_name="crowdsecurity/vpatch-env-access",source="172.18.0.6",type="inband"} 5`)
			fmt.Fprintln(w, `cs_appsec_rule_hits{appsec_engine="a",rule_name="crowdsecurity/experimental-no-user-agent",source="172.18.0.5",type="outofband"} 44`)
			fmt.Fprintf(w, "cs_machines_last_heartbeat_timestamp{machine=\"localhost\"} %d\n", time.Now().Unix())
			fmt.Fprintf(w, "cs_machines_last_heartbeat_timestamp{machine=\"srvmail\"} %d\n", time.Now().Add(-time.Hour).Unix())
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func homelabRouter(t *testing.T, age time.Duration, down *bool) http.Handler {
	t.Helper()
	lapi := crowdsecLAPI(t, down)
	sources, err := homelab.New(homelab.Config{
		GlanceData:         homelabFixture(t, age),
		CrowdSecURL:        lapi.URL,
		CrowdSecKey:        homelabKey,
		CrowdSecMetricsURL: lapi.URL + "/metrics",
	})
	require.NoError(t, err)
	h := twoHostsHandler(&twoHosts{}, Config{Cloud: CloudHooks{Homelab: sources}})
	r := chi.NewRouter()
	h.homelabRoutes(r)
	return r
}

func homelabGet(t *testing.T, router http.Handler, user auth.User, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req.WithContext(auth.WithUser(req.Context(), user)))
	assert.NotContains(t, rr.Body.String(), homelabKey, "%s must never echo the bouncer key", path)
	return rr
}

func TestHomelabRoutesAreClosedToAFilteredUser(t *testing.T) {
	down := false
	router := homelabRouter(t, time.Minute, &down)
	for _, path := range []string{"/homelab/report", "/homelab/storage", "/homelab/backups", "/homelab/security"} {
		assert.Equal(t, http.StatusForbidden, homelabGet(t, router, devUser, path).Code, path)
		assert.Equal(t, http.StatusOK, homelabGet(t, router, admin, path).Code, path)
	}
}

func TestHomelabPagesAreHiddenFromAFilteredUser(t *testing.T) {
	sources, err := homelab.New(homelab.Config{GlanceData: t.TempDir()})
	require.NoError(t, err)
	h := twoHostsHandler(&twoHosts{}, Config{Cloud: CloudHooks{Homelab: sources}})
	page := func(user auth.User) map[string]any {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		h.executeTemplate(rr, req.WithContext(auth.WithUser(req.Context(), user)))
		body := strings.TrimSuffix(strings.TrimPrefix(rr.Body.String(), `<script type="application/json">`), "</script>")
		var cfg map[string]any
		require.NoError(t, json.Unmarshal([]byte(body), &cfg))
		return cfg
	}
	assert.Contains(t, page(admin), "homelab")
	assert.NotContains(t, page(devUser), "homelab")
}

func TestHomelabReportListsWhatIsNotFine(t *testing.T) {
	down := false
	router := homelabRouter(t, time.Minute, &down)
	rr := homelabGet(t, router, admin, "/homelab/report")
	require.Equal(t, http.StatusOK, rr.Code)
	var report homelab.Report
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &report))

	kinds := map[string]string{}
	for _, i := range report.Issues {
		kinds[i.Kind+" "+i.Subject] = i.Severity
	}
	assert.Equal(t, map[string]string{
		"pool-full cache":              "critical",
		"device-wear cache/nvme1n1":    "warning",
		"device-unhealthy storage/sdc": "critical",
		"backup-failed gdrive/boot":    "critical",
		"backup-late srvmail/mail":     "warning",
		"agent-silent srvmail":         "warning",
	}, kinds, "a pool whose own device is unhealthy is reported once, through the device")

	for i := 1; i < len(report.Issues); i++ {
		if report.Issues[i-1].Severity == "warning" {
			assert.NotEqual(t, "critical", report.Issues[i].Severity, "critical issues lead")
		}
	}

	assert.Equal(t, "critical", report.Domains["storage"].Status)
	assert.Equal(t, 3, report.Domains["storage"].Total)
	assert.Equal(t, 2, report.Domains["storage"].Bad, "cache and storage, each counted once")
	assert.Equal(t, "critical", report.Domains["backups"].Status)
	assert.Equal(t, 4, report.Domains["backups"].Total, "three jobs and one btrbk subvolume")
	assert.Equal(t, "warning", report.Domains["security"].Status)
	assert.Equal(t, 1, report.Domains["security"].Total)

	for _, i := range report.Issues {
		if i.Kind == "backup-failed" {
			assert.NotZero(t, i.Since, "a failure carries when it happened")
			assert.Equal(t, "dernière opération en erreur", i.Detail)
		}
		if i.Kind == "device-unhealthy" {
			assert.Equal(t, "8 reallocated sectors", i.Detail)
		}
	}
}

func TestHomelabReportFlagsACollectorThatStoppedWriting(t *testing.T) {
	down := false
	router := homelabRouter(t, 2*time.Hour, &down)
	var report homelab.Report
	require.NoError(t, json.Unmarshal(homelabGet(t, router, admin, "/homelab/report").Body.Bytes(), &report))
	stale := 0
	for _, i := range report.Issues {
		if i.Kind == "data-stale" {
			stale++
		}
	}
	assert.Equal(t, 2, stale, "disks.json and backups.json are both old")
}

func TestHomelabReportSurvivesASourceThatIsDown(t *testing.T) {
	down := true
	router := homelabRouter(t, time.Minute, &down)

	rr := homelabGet(t, router, admin, "/homelab/report")
	require.Equal(t, http.StatusOK, rr.Code, "one unreadable source is an issue, not a failed report")
	var report homelab.Report
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &report))
	assert.Equal(t, "unknown", report.Domains["security"].Status)
	assert.Equal(t, "critical", report.Domains["storage"].Status, "the other sources still answer")
	found := false
	for _, i := range report.Issues {
		if i.Kind == "source-down" && i.Domain == "security" && i.Subject == "source" {
			found = true
			assert.Contains(t, i.Detail, "HTTP 500")
		}
	}
	assert.True(t, found)

	rr = homelabGet(t, router, admin, "/homelab/security")
	assert.Equal(t, http.StatusBadGateway, rr.Code)
}

func TestHomelabSecurityAnswersDecisionsAndCounts(t *testing.T) {
	down := false
	router := homelabRouter(t, time.Minute, &down)
	rr := homelabGet(t, router, admin, "/homelab/security")
	require.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "no-store", rr.Header().Get("Cache-Control"))
	var answer struct {
		Decisions struct {
			Data      []homelab.Decision `json:"data"`
			FetchedAt int64              `json:"fetchedAt"`
		} `json:"decisions"`
		Stats struct {
			Data homelab.CrowdSecStats `json:"data"`
		} `json:"stats"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &answer))
	require.Len(t, answer.Decisions.Data, 1)
	assert.Equal(t, "203.0.113.7", answer.Decisions.Data[0].Value)
	assert.NotZero(t, answer.Decisions.FetchedAt)
	require.Len(t, answer.Stats.Data.Alerts, 1)
	assert.Equal(t, 861, answer.Stats.Data.Alerts[0].Count)
	assert.Len(t, answer.Stats.Data.Machines, 2)

	appsec := answer.Stats.Data.AppSec
	assert.Equal(t, 1000, appsec.Requests, "summed over the bouncers that ask")
	assert.Equal(t, 40, appsec.Blocked)
	assert.Equal(t, []homelab.AppSecRule{
		{Rule: "crowdsecurity/experimental-no-user-agent", Type: "outofband", Count: 44},
		{Rule: "crowdsecurity/vpatch-env-access", Type: "inband", Count: 35},
	}, appsec.Rules, "one row per rule and type, most hits first")
}
