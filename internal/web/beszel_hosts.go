package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/amir20/dozzle/internal/beszel"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog/log"
)

// How long one Beszel read may take. The hub sits on the LAN, but a 30 day
// history is a few hundred records.
const beszelTimeout = 10 * time.Second

// beszelRoutes mounts the machines page's routes when a Beszel hub backs the
// metrics. Reads are confined to the hosts the caller can see: a user with a
// container filter only hears about Beszel systems that feed a Dozzle host
// they see containers on, never about systems no Dozzle host maps to, and only
// about the containers they see there. The only writes are the Beszel
// account's own alert rules, closed to a user with a container filter.
func (h *handler) beszelRoutes(r chi.Router) {
	if h.config.Cloud.Beszel == nil {
		return
	}
	r.Route("/beszel", func(r chi.Router) {
		r.Get("/systems", h.beszelSystems)
		r.Get("/systems/{id}/history", h.beszelHistory)
		r.Get("/systems/{id}/inventory", h.beszelInventory)
		r.Get("/systems/{id}/alert-rules", h.beszelAlertRules)
		r.With(requireJSON).Put("/systems/{id}/alert-rules/{name}", h.beszelSetAlertRule)
		r.Delete("/systems/{id}/alert-rules/{name}", h.beszelDeleteAlertRule)
		r.Get("/alerts", h.beszelAlerts)
	})
}

// visibleSystems drops the systems a filtered caller may not see. visible is
// nil for a caller without a filter.
func visibleSystems(systems []beszel.System, visible map[string]bool) []beszel.System {
	if visible == nil {
		return systems
	}
	out := make([]beszel.System, 0, len(systems))
	for _, s := range systems {
		if s.HostID != "" && visible[s.HostID] {
			out = append(out, s)
		}
	}
	return out
}

// beszelVisible is the caller's visible hosts, or nil when they see them all.
func (h *handler) beszelVisible(r *http.Request) map[string]bool {
	if !h.restrictedUser(r) {
		return nil
	}
	return h.visibleHostIDs(r)
}

func (h *handler) beszelSystemsFor(ctx context.Context, r *http.Request) ([]beszel.System, error) {
	systems, err := h.config.Cloud.Beszel.Systems(ctx)
	if err != nil {
		return nil, err
	}
	return visibleSystems(systems, h.beszelVisible(r)), nil
}

func beszelFailed(w http.ResponseWriter, err error, what string) {
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusGatewayTimeout, "beszel timed out")
		return
	}
	log.Warn().Err(err).Msg("beszel " + what + " failed")
	writeError(w, http.StatusBadGateway, "beszel "+what+" failed")
}

func writeBeszel(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Error().Err(err).Msg("error encoding beszel answer")
	}
}

// beszelSystems lists the systems the caller may see, with their latest sample.
func (h *handler) beszelSystems(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), beszelTimeout)
	defer cancel()
	systems, err := h.beszelSystemsFor(ctx, r)
	if err != nil {
		beszelFailed(w, err, "systems")
		return
	}
	writeBeszel(w, map[string]any{"systems": systems})
}

// beszelSystem resolves the {id} in the path to a system the caller may see,
// and answers 404 itself when it is not one. keep is nil for a caller who
// sees every container, else it accepts the container names the caller sees
// on the Dozzle host the system feeds.
func (h *handler) beszelSystem(ctx context.Context, w http.ResponseWriter, r *http.Request, what string) (id string, keep func(string) bool, ok bool) {
	id = chi.URLParam(r, "id")
	host, ok, err := h.config.Cloud.Beszel.SystemHost(ctx, id)
	if err != nil {
		beszelFailed(w, err, what)
		return "", nil, false
	}
	if h.restrictedUser(r) && ok {
		ok = host != "" && h.visibleHostIDs(r)[host]
		if ok {
			keep = h.containerNamesOn(r, host)
		}
	}
	if !ok {
		writeError(w, http.StatusNotFound, "system not found")
		return "", nil, false
	}
	return id, keep, true
}

// containerNamesOn accepts the names of the containers the caller sees on one
// Dozzle host.
func (h *handler) containerNamesOn(r *http.Request, host string) func(string) bool {
	containers, _ := h.hostService.ListAllContainers(h.resolveLabels(r))
	names := map[string]bool{}
	for _, c := range containers {
		if c.Host == host {
			names[strings.TrimPrefix(c.Name, "/")] = true
		}
	}
	return func(name string) bool { return names[name] }
}

// beszelHistory is one system's history over 1h, 12h, 24h, 7d or 30d, with
// the containers the caller may see.
//
//	200: points returned (may be empty)
//	400: a window the page does not offer
//	404: no such system, or not one this caller may see
func (h *handler) beszelHistory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), beszelTimeout)
	defer cancel()

	id, keep, ok := h.beszelSystem(ctx, w, r, "history")
	if !ok {
		return
	}

	window := r.URL.Query().Get("window")
	if window == "" {
		window = "1h"
	}
	history, err := h.config.Cloud.Beszel.History(ctx, id, window)
	if errors.Is(err, beszel.ErrUnknownWindow) {
		writeError(w, http.StatusBadRequest, "unknown window")
		return
	}
	if err != nil {
		beszelFailed(w, err, "history")
		return
	}
	if keep != nil {
		history.KeepContainers(keep)
	}
	writeBeszel(w, history)
}

// beszelInventory is a system's containers and storage pools, the containers
// confined to the ones the caller may see.
func (h *handler) beszelInventory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), beszelTimeout)
	defer cancel()
	id, keep, ok := h.beszelSystem(ctx, w, r, "inventory")
	if !ok {
		return
	}
	inv, err := h.config.Cloud.Beszel.Inventory(ctx, id)
	if err != nil {
		beszelFailed(w, err, "inventory")
		return
	}
	if keep != nil {
		inv.KeepContainers(keep)
	}
	writeBeszel(w, inv)
}

// beszelAlertRules lists the rules the Beszel account holds on a system.
// Rules are host wide, so a caller with a container filter gets none.
func (h *handler) beszelAlertRules(w http.ResponseWriter, r *http.Request) {
	if h.restrictedUser(r) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), beszelTimeout)
	defer cancel()
	id, _, ok := h.beszelSystem(ctx, w, r, "alert rules")
	if !ok {
		return
	}
	rules, err := h.config.Cloud.Beszel.AlertRules(ctx, id)
	if err != nil {
		beszelFailed(w, err, "alert rules")
		return
	}
	writeBeszel(w, map[string]any{"rules": rules})
}

// beszelSetAlertRule creates or replaces one rule, and beszelDeleteAlertRule
// removes it. Both change the hub, so neither is open to a caller with a
// container filter.
//
//	204: done
//	400: an unknown rule, or a threshold or duration out of range
//	403: a filtered caller
//	404: no such system, or not one this caller may see
func (h *handler) beszelSetAlertRule(w http.ResponseWriter, r *http.Request) {
	h.beszelChangeAlertRule(w, r, func(ctx context.Context, id, name string) error {
		var body struct {
			Value float64 `json:"value"`
			Min   float64 `json:"min"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&body); err != nil {
			return beszel.ErrBadRule
		}
		return h.config.Cloud.Beszel.SetAlertRule(ctx, id, name, body.Value, body.Min)
	})
}

func (h *handler) beszelDeleteAlertRule(w http.ResponseWriter, r *http.Request) {
	h.beszelChangeAlertRule(w, r, func(ctx context.Context, id, name string) error {
		return h.config.Cloud.Beszel.DeleteAlertRule(ctx, id, name)
	})
}

func (h *handler) beszelChangeAlertRule(w http.ResponseWriter, r *http.Request, change func(ctx context.Context, id, name string) error) {
	if h.restrictedUser(r) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), beszelTimeout)
	defer cancel()
	id, _, ok := h.beszelSystem(ctx, w, r, "alert rule")
	if !ok {
		return
	}
	err := change(ctx, id, chi.URLParam(r, "name"))
	switch {
	case errors.Is(err, beszel.ErrBadRule):
		writeError(w, http.StatusBadRequest, "bad alert rule")
	case errors.Is(err, beszel.ErrUnauthorized):
		log.Warn().Err(err).Msg("beszel refused an alert rule change")
		writeError(w, http.StatusBadGateway, "beszel refused the change")
	case err != nil:
		beszelFailed(w, err, "alert rule")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// beszelAlerts is what is firing on the systems the caller may see, and what
// fired lately.
func (h *handler) beszelAlerts(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), beszelTimeout)
	defer cancel()
	systems, err := h.beszelSystemsFor(ctx, r)
	if err != nil {
		beszelFailed(w, err, "alerts")
		return
	}
	alerts, err := h.config.Cloud.Beszel.Alerts(ctx, systems)
	if err != nil {
		beszelFailed(w, err, "alerts")
		return
	}
	writeBeszel(w, alerts)
}
