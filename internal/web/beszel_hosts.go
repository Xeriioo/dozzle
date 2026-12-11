package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/amir20/dozzle/internal/beszel"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog/log"
)

// How long one Beszel read may take. The hub sits on the LAN, but a 30 day
// history is a few hundred records.
const beszelTimeout = 10 * time.Second

// beszelRoutes mounts the hosts page's reads when a Beszel hub backs the
// metrics. All of them are read only, and all of them are confined to the
// hosts the caller can see: a user with a container filter only hears about
// Beszel systems that feed a Dozzle host they see containers on, and never
// about systems no Dozzle host maps to.
func (h *handler) beszelRoutes(r chi.Router) {
	if h.config.Cloud.Beszel == nil {
		return
	}
	r.Route("/beszel", func(r chi.Router) {
		r.Get("/systems", h.beszelSystems)
		r.Get("/systems/{id}/history", h.beszelHistory)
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

// beszelHistory is one system's history over 1h, 24h, 7d or 30d.
//
//	200: points returned (may be empty)
//	400: a window the page does not offer
//	404: no such system, or not one this caller may see
func (h *handler) beszelHistory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), beszelTimeout)
	defer cancel()

	id := chi.URLParam(r, "id")
	host, ok, err := h.config.Cloud.Beszel.SystemHost(ctx, id)
	if err != nil {
		beszelFailed(w, err, "history")
		return
	}
	if visible := h.beszelVisible(r); ok && visible != nil {
		ok = host != "" && visible[host]
	}
	if !ok {
		writeError(w, http.StatusNotFound, "system not found")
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
	writeBeszel(w, history)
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
