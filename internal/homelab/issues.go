package homelab

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Severities, worst first. A domain's status is the worst of its issues, "ok"
// when it has none, and "unknown" when its source could not be read at all.
const (
	SeverityCritical = "critical"
	SeverityWarning  = "warning"

	StatusOK      = "ok"
	StatusUnknown = "unknown"
)

// The thresholds mirror what Glance colours on the same data, so the console and
// the home page never disagree about the same pool.
const (
	poolWarnPct      = 85
	poolCritPct      = 90
	nvmeWearWarnPct  = 90
	tbwWarnPct       = 100
	heartbeatTimeout = 5 * time.Minute
)

// Issue is one thing that is not fine. Kind and Subject are enough for the page
// to word it and to link to where it comes from; Detail is the source's own text.
type Issue struct {
	ID       string   `json:"id"`
	Domain   string   `json:"domain"`
	Kind     string   `json:"kind"`
	Severity string   `json:"severity"`
	Subject  string   `json:"subject"`
	Value    *float64 `json:"value,omitempty"`
	Detail   string   `json:"detail,omitempty"`
	// Since is when it started, in milliseconds, when the source says.
	Since int64 `json:"since,omitempty"`
}

// Domain is one overview tile: how it is, how much was checked, and how fresh
// the answer is.
type Domain struct {
	Status string `json:"status"`
	// Total counts what the source lists (pools, jobs, bans); Bad how many of
	// them have an issue.
	Total int `json:"total"`
	Bad   int `json:"bad"`
	// FetchedAt is when the console read the source, in milliseconds.
	FetchedAt int64 `json:"fetchedAt,omitempty"`
	// Updated is when the source itself last wrote its data, in milliseconds.
	Updated int64  `json:"updated,omitempty"`
	Stale   bool   `json:"stale,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Report answers "is everything fine?" for the configured sources.
type Report struct {
	Domains map[string]Domain `json:"domains"`
	Issues  []Issue           `json:"issues"`
}

// Report reads every configured source through its cache and lists what is not
// fine. One unreadable source is an issue of its own, never a failed report.
func (s *Sources) Report(ctx context.Context, now time.Time) Report {
	r := Report{Domains: map[string]Domain{}, Issues: []Issue{}}
	if s == nil {
		return r
	}
	if s.Glance != nil {
		snap, err := s.Glance.Storage(ctx)
		r.add("storage", snapshotMeta(snap.FetchedAt, snap.Err, err), func() (int, int64, []Issue) {
			return len(snap.Value.Pools), snap.Value.Updated * 1000, storageIssues(snap.Value, now)
		})
		backups, err := s.Glance.Backups(ctx)
		r.add("backups", snapshotMeta(backups.FetchedAt, backups.Err, err), func() (int, int64, []Issue) {
			total := len(backups.Value.Jobs) + len(backups.Value.Btrbk.Subvolumes)
			return total, backups.Value.Updated * 1000, backupIssues(backups.Value, now)
		})
	}
	if s.CrowdSec != nil {
		decisions, err := s.CrowdSec.Decisions(ctx)
		m := snapshotMeta(decisions.FetchedAt, decisions.Err, err)
		var stats Snapshot[CrowdSecStats]
		if s.CrowdSec.HasStats() {
			// The metrics endpoint only adds detail. When it alone fails, the
			// tile keeps its status and the issue says what is missing.
			var statsErr error
			stats, statsErr = s.CrowdSec.Stats(ctx)
			if e := firstErr(statsErr, stats.Err); e != nil {
				r.Issues = append(r.Issues, sourceIssue("security", "metrics", e))
			}
		}
		r.add("security", m, func() (int, int64, []Issue) {
			return len(decisions.Value), 0, securityIssues(stats.Value, now)
		})
	}
	sort.SliceStable(r.Issues, func(a, b int) bool {
		return rank(r.Issues[a].Severity) < rank(r.Issues[b].Severity)
	})
	return r
}

type meta struct {
	fetchedAt time.Time
	stale     error
	failed    error
}

func snapshotMeta(fetchedAt time.Time, stale, failed error) meta {
	return meta{fetchedAt: fetchedAt, stale: stale, failed: failed}
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// add folds one source into the report. eval runs only when there is data.
func (r *Report) add(domain string, m meta, eval func() (int, int64, []Issue)) {
	if m.failed != nil {
		r.Domains[domain] = Domain{Status: StatusUnknown, Error: m.failed.Error()}
		r.Issues = append(r.Issues, sourceIssue(domain, "source", m.failed))
		return
	}
	total, updated, issues := eval()
	d := Domain{Status: StatusOK, Total: total, FetchedAt: m.fetchedAt.UnixMilli(), Updated: updated}
	if m.stale != nil {
		d.Stale = true
		d.Error = m.stale.Error()
		issues = append(issues, sourceIssue(domain, "source", m.stale))
	}
	bad := map[string]bool{}
	for _, i := range issues {
		if rank(i.Severity) < rank(d.Status) {
			d.Status = i.Severity
		}
		if i.Kind != "source-down" && i.Kind != "data-stale" {
			bad[itemOf(i)] = true
		}
	}
	d.Bad = len(bad)
	r.Domains[domain] = d
	r.Issues = append(r.Issues, issues...)
}

// itemOf is the listed thing an issue is about, so Bad counts against Total: a
// device issue ("storage/sdc") counts its pool once.
func itemOf(i Issue) string {
	if i.Domain == "storage" {
		pool, _, _ := strings.Cut(i.Subject, "/")
		return pool
	}
	return i.Subject
}

func rank(severity string) int {
	switch severity {
	case SeverityCritical:
		return 0
	case SeverityWarning:
		return 1
	case StatusUnknown:
		return 2
	default:
		return 3
	}
}

func issue(domain, kind, severity, subject string) Issue {
	return Issue{ID: domain + ":" + kind + ":" + subject, Domain: domain, Kind: kind, Severity: severity, Subject: subject}
}

func sourceIssue(domain, subject string, err error) Issue {
	i := issue(domain, "source-down", SeverityWarning, subject)
	i.Detail = err.Error()
	return i
}

func ptr(v float64) *float64 { return &v }

// staleIssue flags a collector file that stopped being written: its numbers
// then describe the past, however green they look.
func staleIssue(domain string, updated int64, now time.Time) []Issue {
	if updated <= 0 || now.Sub(time.Unix(updated, 0)) <= GlanceStaleAfter {
		return nil
	}
	i := issue(domain, "data-stale", SeverityWarning, "collector")
	i.Since = updated * 1000
	return []Issue{i}
}

func storageIssues(s Storage, now time.Time) []Issue {
	out := staleIssue("storage", s.Updated, now)
	for _, p := range s.Pools {
		switch {
		case p.IOErrors > 0:
			i := issue("storage", "pool-io-errors", SeverityCritical, p.Name)
			i.Value = ptr(float64(p.IOErrors))
			out = append(out, i)
		case !p.Healthy && !anyDeviceUnhealthy(p):
			out = append(out, issue("storage", "pool-unhealthy", SeverityCritical, p.Name))
		}
		if p.Pct != nil && *p.Pct > poolWarnPct {
			sev := SeverityWarning
			if *p.Pct > poolCritPct {
				sev = SeverityCritical
			}
			i := issue("storage", "pool-full", sev, p.Name)
			i.Value = ptr(*p.Pct)
			out = append(out, i)
		}
		if p.TBWPct != nil && *p.TBWPct >= tbwWarnPct {
			i := issue("storage", "pool-tbw", SeverityWarning, p.Name)
			i.Value = ptr(*p.TBWPct)
			out = append(out, i)
		}
		for _, d := range p.Devices {
			subject := p.Name + "/" + d.Device
			if !d.Healthy {
				i := issue("storage", "device-unhealthy", SeverityCritical, subject)
				i.Detail = deviceDetail(d)
				out = append(out, i)
			}
			if d.Wear != nil && *d.Wear >= nvmeWearWarnPct {
				i := issue("storage", "device-wear", SeverityWarning, subject)
				i.Value = ptr(*d.Wear)
				out = append(out, i)
			}
		}
	}
	return out
}

func anyDeviceUnhealthy(p Pool) bool {
	for _, d := range p.Devices {
		if !d.Healthy {
			return true
		}
	}
	return false
}

// deviceDetail names the SMART counters that made the collector call a device
// unhealthy, the same ones its own check reads.
func deviceDetail(d Device) string {
	switch {
	case d.Passed != nil && !*d.Passed:
		return "SMART self-assessment failed"
	case d.MediaErrors != nil && *d.MediaErrors > 0:
		return fmt.Sprintf("%.0f media errors", *d.MediaErrors)
	case d.Reallocated != nil && *d.Reallocated > 0:
		return fmt.Sprintf("%.0f reallocated sectors", *d.Reallocated)
	case d.Pending != nil && *d.Pending > 0:
		return fmt.Sprintf("%.0f pending sectors", *d.Pending)
	}
	return ""
}

func backupIssues(b Backups, now time.Time) []Issue {
	out := staleIssue("backups", b.Updated, now)
	for _, j := range b.Jobs {
		if j.Ok {
			continue
		}
		subject := j.Name
		if j.Repo != "" {
			subject = j.Repo + "/" + j.Name
		}
		var i Issue
		if j.Error != "" {
			i = issue("backups", "backup-failed", SeverityCritical, subject)
			i.Detail = j.Error
			i.Since = j.ErrorTS * 1000
		} else {
			i = issue("backups", "backup-late", SeverityWarning, subject)
		}
		if i.Since == 0 {
			i.Since = j.LastTS * 1000
		}
		out = append(out, i)
	}
	if !b.Btrbk.Ok && len(b.Btrbk.Subvolumes) > 0 {
		i := issue("backups", "snapshots-late", SeverityCritical, "btrbk")
		i.Detail = b.Btrbk.Newest
		var newest int64
		for _, s := range b.Btrbk.Subvolumes {
			newest = max(newest, s.TS)
		}
		i.Since = newest * 1000
		out = append(out, i)
	}
	return out
}

func securityIssues(stats CrowdSecStats, now time.Time) []Issue {
	var out []Issue
	for _, m := range stats.Machines {
		if m.LastAt.IsZero() || now.Sub(m.LastAt) <= heartbeatTimeout {
			continue
		}
		i := issue("security", "agent-silent", SeverityWarning, m.Name)
		i.Since = m.LastAt.UnixMilli()
		out = append(out, i)
	}
	return out
}
