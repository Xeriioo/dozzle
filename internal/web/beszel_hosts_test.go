package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/amir20/dozzle/internal/auth"
	"github.com/amir20/dozzle/internal/beszel"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVisibleSystems(t *testing.T) {
	systems := []beszel.System{
		{ID: "a", HostID: "h1"},
		{ID: "b", HostID: "h2"},
		{ID: "c"}, // no Dozzle host maps to it
	}

	assert.Equal(t, systems, visibleSystems(systems, nil), "a caller without a filter sees every system")

	got := visibleSystems(systems, map[string]bool{"h2": true})
	assert.Equal(t, []beszel.System{{ID: "b", HostID: "h2"}}, got)

	assert.Empty(t, visibleSystems(systems, map[string]bool{}), "a filtered caller with no hosts sees nothing")
}

// beszelHub answers just enough of a Beszel hub for the routes: a system per
// twoHosts host, one container sample, and the alert writes.
type beszelHub struct {
	mu     sync.Mutex
	writes []string
}

func (b *beszelHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	created := time.Now().Add(-time.Minute).UTC().Format("2006-01-02 15:04:05.000Z")
	items := []map[string]any{}
	switch {
	case r.URL.Path == "/api/collections/users/auth-with-password":
		_ = json.NewEncoder(w).Encode(map[string]string{"token": "token"})
		return
	case r.URL.Path == "/api/beszel/user-alerts":
		body, _ := io.ReadAll(r.Body)
		b.mu.Lock()
		b.writes = append(b.writes, r.Method+" "+string(body))
		b.mu.Unlock()
		return
	case strings.HasSuffix(r.URL.Path, "/systems/records"):
		items = append(items, map[string]any{"id": "devsys", "name": "dev-box"}, map[string]any{"id": "prodsys", "name": "prod-box"})
	case strings.HasSuffix(r.URL.Path, "/container_stats/records"):
		items = append(items, map[string]any{"created": created, "stats": []map[string]any{{"n": "dev", "c": 1.0}, {"n": "prod", "c": 2.0}}})
	case strings.HasSuffix(r.URL.Path, "/containers/records"):
		items = append(items, map[string]any{"id": "dev123", "name": "dev"}, map[string]any{"id": "prod456", "name": "prod"})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
}

func beszelRouter(t *testing.T) (*beszelHub, http.Handler) {
	hub := &beszelHub{}
	srv := httptest.NewServer(hub)
	t.Cleanup(srv.Close)
	client, err := beszel.NewClient(srv.URL, "dozzle@example.com", "password")
	require.NoError(t, err)
	hosts := &twoHosts{}
	provider := beszel.NewProvider(client, nil, func() map[string]string {
		names := map[string]string{}
		for _, host := range hosts.Hosts() {
			names[host.ID] = host.Name
		}
		return names
	})
	h := twoHostsHandler(hosts, Config{Cloud: CloudHooks{Beszel: provider}})
	r := chi.NewRouter()
	h.beszelRoutes(r)
	return hub, r
}

func beszelCall(router http.Handler, user auth.User, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req.WithContext(auth.WithUser(req.Context(), user)))
	return rr
}

func TestBeszelRoutesConfineAFilteredUser(t *testing.T) {
	hub, router := beszelRouter(t)

	rr := beszelCall(router, devUser, http.MethodGet, "/beszel/systems/prodsys/history?window=1h", "")
	assert.Equal(t, http.StatusNotFound, rr.Code, "a host the user sees nothing on does not exist for them")

	rr = beszelCall(router, devUser, http.MethodGet, "/beszel/systems/devsys/history?window=1h", "")
	require.Equal(t, http.StatusOK, rr.Code)
	var history beszel.History
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &history))
	require.Len(t, history.Containers, 1)
	names := []string{}
	for name := range history.Containers[0].Containers {
		names = append(names, name)
	}
	sort.Strings(names)
	assert.Equal(t, []string{"dev"}, names, "only the containers they see")

	rr = beszelCall(router, devUser, http.MethodGet, "/beszel/systems/devsys/inventory", "")
	require.Equal(t, http.StatusOK, rr.Code)
	var inv beszel.Inventory
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &inv))
	require.Len(t, inv.Containers, 1)
	assert.Equal(t, "dev", inv.Containers[0].Name)

	rr = beszelCall(router, admin, http.MethodGet, "/beszel/systems/devsys/inventory", "")
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &inv))
	assert.Len(t, inv.Containers, 2, "a user without a filter sees every container")

	assert.Equal(t, http.StatusForbidden, beszelCall(router, devUser, http.MethodGet, "/beszel/systems/devsys/alert-rules", "").Code)
	assert.Equal(t, http.StatusForbidden, beszelCall(router, devUser, http.MethodPut, "/beszel/systems/devsys/alert-rules/CPU", `{"value":80,"min":10}`).Code)
	assert.Equal(t, http.StatusForbidden, beszelCall(router, devUser, http.MethodDelete, "/beszel/systems/devsys/alert-rules/CPU", "").Code)
	assert.Empty(t, hub.writes)
}

func TestBeszelAlertRuleWrites(t *testing.T) {
	hub, router := beszelRouter(t)

	assert.Equal(t, http.StatusNoContent, beszelCall(router, admin, http.MethodPut, "/beszel/systems/prodsys/alert-rules/CPU", `{"value":80,"min":10}`).Code)
	assert.Equal(t, http.StatusNoContent, beszelCall(router, admin, http.MethodDelete, "/beszel/systems/prodsys/alert-rules/CPU", "").Code)
	assert.Equal(t, http.StatusBadRequest, beszelCall(router, admin, http.MethodPut, "/beszel/systems/prodsys/alert-rules/CPU", `{"value":500,"min":10}`).Code)
	assert.Equal(t, http.StatusBadRequest, beszelCall(router, admin, http.MethodPut, "/beszel/systems/prodsys/alert-rules/Nope", `{"value":5,"min":10}`).Code)
	assert.Equal(t, http.StatusNotFound, beszelCall(router, admin, http.MethodPut, "/beszel/systems/other/alert-rules/CPU", `{"value":80,"min":10}`).Code)
	assert.Equal(t, []string{
		`POST {"min":10,"name":"CPU","overwrite":true,"systems":["prodsys"],"value":80}`,
		`DELETE {"name":"CPU","systems":["prodsys"]}`,
	}, hub.writes)
}
