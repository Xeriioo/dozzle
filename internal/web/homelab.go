package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/amir20/dozzle/internal/homelab"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog/log"
)

// How long a supervision read may take. Sources answer from a cache; only a
// cold one waits on the network.
const homelabTimeout = 12 * time.Second

// homelabRoutes mounts the supervision pages' reads. Everything here is host
// or homelab wide (pools, backups, bans), so a caller with a container filter
// gets 403 rather than a confined view. Nothing here writes.
func (h *handler) homelabRoutes(r chi.Router) {
	sources := h.config.Cloud.Homelab
	if sources == nil {
		return
	}
	r.Route("/homelab", func(r chi.Router) {
		r.Use(h.refuseRestricted)
		r.Get("/report", h.homelabReport)
		if sources.Glance != nil {
			r.Get("/storage", h.homelabStorage)
			r.Get("/backups", h.homelabBackups)
		}
		if sources.CrowdSec != nil {
			r.Get("/security", h.homelabSecurity)
		}
	})
}

func (h *handler) refuseRestricted(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.restrictedUser(r) {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sourceAnswer is one source's data plus how fresh it is. Stale carries the
// last refresh's error while Data is the answer before it.
type sourceAnswer struct {
	Data      any    `json:"data"`
	FetchedAt int64  `json:"fetchedAt"`
	Stale     bool   `json:"stale,omitempty"`
	Error     string `json:"error,omitempty"`
}

func answerOf[T any](snap homelab.Snapshot[T]) sourceAnswer {
	a := sourceAnswer{Data: snap.Value, FetchedAt: snap.FetchedAt.UnixMilli()}
	if snap.Err != nil {
		a.Stale = true
		a.Error = snap.Err.Error()
	}
	return a
}

func homelabFailed(w http.ResponseWriter, err error, what string) {
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusGatewayTimeout, what+" timed out")
		return
	}
	log.Warn().Err(err).Msg(what + " failed")
	// The message names the source and the status, never a credential.
	writeError(w, http.StatusBadGateway, err.Error())
}

// homelabReport is the overview: one status per configured source and the
// list of what is not fine. A source that cannot be read is an issue in the
// report, so this answers 200 whenever the server is up.
func (h *handler) homelabReport(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), homelabTimeout)
	defer cancel()
	writeBeszel(w, h.config.Cloud.Homelab.Report(ctx, time.Now()))
}

func (h *handler) homelabStorage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), homelabTimeout)
	defer cancel()
	snap, err := h.config.Cloud.Homelab.Glance.Storage(ctx)
	if err != nil {
		homelabFailed(w, err, "storage")
		return
	}
	writeBeszel(w, answerOf(snap))
}

func (h *handler) homelabBackups(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), homelabTimeout)
	defer cancel()
	snap, err := h.config.Cloud.Homelab.Glance.Backups(ctx)
	if err != nil {
		homelabFailed(w, err, "backups")
		return
	}
	writeBeszel(w, answerOf(snap))
}

// homelabSecurity is the local CrowdSec decisions, and the counts from the
// metrics endpoint when one is configured. The counts failing alone does not
// fail the page: they come back empty with their own error.
func (h *handler) homelabSecurity(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), homelabTimeout)
	defer cancel()
	cs := h.config.Cloud.Homelab.CrowdSec
	decisions, err := cs.Decisions(ctx)
	if err != nil {
		homelabFailed(w, err, "security")
		return
	}
	answer := map[string]any{"decisions": answerOf(decisions)}
	if cs.HasStats() {
		stats, err := cs.Stats(ctx)
		if err != nil {
			answer["stats"] = sourceAnswer{Data: homelab.CrowdSecStats{}, Error: err.Error(), Stale: true}
		} else {
			answer["stats"] = answerOf(stats)
		}
	}
	writeBeszel(w, answer)
}
