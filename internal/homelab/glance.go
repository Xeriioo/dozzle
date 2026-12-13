package homelab

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Glance reads the JSON files the Glance stack's collector writes every few
// minutes (disks.json, backups.json). The collector already does the privileged
// work (smartctl, btrfs, Backrest's oplog, btrbk's snapshot dirs), so this console
// reads its output instead of needing any of that access, or any credential.
//
// Field names follow the collector's files as they are, so a page and the
// Glance dashboard read the same document.
type Glance struct {
	base    string
	fetch   *fetcher
	storage *cache[Storage]
	backups *cache[Backups]
}

// GlanceStaleAfter is how old a collector file may be before the page says so.
// The collector writes every 10 minutes; three missed runs is a stuck collector.
const GlanceStaleAfter = 30 * time.Minute

func newGlance(base string, fetch *fetcher, ttl time.Duration) *Glance {
	g := &Glance{base: base, fetch: fetch}
	g.storage = newCache(ttl, g.loadStorage)
	g.backups = newCache(ttl, g.loadBackups)
	return g
}

// Storage is disks.json: one entry per pool, each with its devices' SMART data.
type Storage struct {
	Pools    []Pool `json:"pools"`
	Warnings int    `json:"warnings"`
	Updated  int64  `json:"updated"`
}

type Pool struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	FS          string   `json:"fs"`
	Mount       string   `json:"mount"`
	Used        string   `json:"used"`
	Size        string   `json:"size"`
	Pct         *float64 `json:"pct"`
	ProfileData string   `json:"profile_data"`
	ProfileMeta string   `json:"profile_meta"`
	IOErrors    int      `json:"io_errors"`
	Devices     []Device `json:"devices"`
	Count       int      `json:"count"`
	TBWRating   *float64 `json:"tbw_rating,omitempty"`
	TBWPct      *float64 `json:"tbw_pct,omitempty"`
	Healthy     bool     `json:"healthy"`
}

// Device is one disk. SATA disks carry reallocated/pending/crc, NVMe ones
// wear/tbw/media_errors; the rest is null when smartctl had nothing to say
// (a USB flash key, a sleeping spinner).
type Device struct {
	Device      string   `json:"device"`
	Model       string   `json:"model"`
	Temp        *float64 `json:"temp"`
	Asleep      bool     `json:"asleep"`
	Smart       bool     `json:"smart"`
	Healthy     bool     `json:"healthy"`
	Passed      *bool    `json:"passed"`
	Hours       *float64 `json:"hours"`
	NVMe        bool     `json:"nvme,omitempty"`
	Wear        *float64 `json:"wear,omitempty"`
	TBW         *float64 `json:"tbw,omitempty"`
	MediaErrors *float64 `json:"media_errors,omitempty"`
	Reallocated *float64 `json:"reallocated,omitempty"`
	Pending     *float64 `json:"pending,omitempty"`
	CRC         *float64 `json:"crc,omitempty"`
}

// Backups is backups.json: Backrest plans (read from its oplog by the collector)
// and btrbk snapshots per subvolume.
type Backups struct {
	Jobs    []BackupJob `json:"jobs"`
	Failing int         `json:"failing"`
	Btrbk   Btrbk       `json:"btrbk"`
	Updated int64       `json:"updated"`
}

type BackupJob struct {
	Name     string `json:"name"`
	Tool     string `json:"tool"`
	Last     string `json:"last"`
	Ok       bool   `json:"ok"`
	Versions string `json:"versions"`
	Error    string `json:"error"`
	// LastTS and ErrorTS are unix seconds. A collector that predates them only
	// writes Last ("il y a 19 h"); LastTS is then rebuilt from that string and
	// Approx says so.
	LastTS  int64 `json:"last_ts,omitempty"`
	ErrorTS int64 `json:"error_ts,omitempty"`
	Approx  bool  `json:"approx,omitempty"`
	// Repo is the Backrest repository, lifted out of Tool ("Backrest (gdrive)").
	Repo string `json:"repo"`
}

type Btrbk struct {
	Subvolumes []BtrbkSubvolume `json:"subvolumes"`
	Newest     string           `json:"newest"`
	Ok         bool             `json:"ok"`
}

type BtrbkSubvolume struct {
	Pool    string `json:"pool"`
	Name    string `json:"name"`
	Last    string `json:"last"`
	TS      int64  `json:"ts"`
	Replica string `json:"replica"`
}

// Storage returns disks.json, read at most once per ttl.
func (g *Glance) Storage(ctx context.Context) (Snapshot[Storage], error) {
	return g.storage.Get(ctx)
}

// Backups returns backups.json, read at most once per ttl.
func (g *Glance) Backups(ctx context.Context) (Snapshot[Backups], error) {
	return g.backups.Get(ctx)
}

func (g *Glance) loadStorage(ctx context.Context) (Storage, error) {
	var s Storage
	if err := g.readJSON(ctx, "disks.json", &s); err != nil {
		return s, err
	}
	if s.Pools == nil {
		s.Pools = []Pool{}
	}
	return s, nil
}

func (g *Glance) loadBackups(ctx context.Context) (Backups, error) {
	var b Backups
	if err := g.readJSON(ctx, "backups.json", &b); err != nil {
		return b, err
	}
	if b.Jobs == nil {
		b.Jobs = []BackupJob{}
	}
	if b.Btrbk.Subvolumes == nil {
		b.Btrbk.Subvolumes = []BtrbkSubvolume{}
	}
	// "il y a N h" is relative to when the file was written, not to now.
	written := time.Unix(b.Updated, 0)
	for i := range b.Jobs {
		j := &b.Jobs[i]
		j.Repo = repoOf(j.Tool)
		if j.LastTS == 0 {
			if age, ok := parseAgo(j.Last); ok && b.Updated > 0 {
				j.LastTS = written.Add(-age).Unix()
				j.Approx = true
			}
		}
	}
	return b, nil
}

func (g *Glance) readJSON(ctx context.Context, name string, into any) error {
	body, err := g.fetch.read(ctx, "glance collector", g.base, name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("glance collector: %s is not valid JSON", name)
	}
	return nil
}

var toolRepo = regexp.MustCompile(`\(([^)]+)\)\s*$`)

func repoOf(tool string) string {
	if m := toolRepo.FindStringSubmatch(tool); m != nil {
		return m[1]
	}
	return ""
}

var agoPattern = regexp.MustCompile(`^il y a (\d+) (min|h|j)$`)

// parseAgo reads the collector's French relative time ("il y a 19 h"). The
// result is a lower bound, rounded down to the unit, which is what Approx flags.
func parseAgo(s string) (time.Duration, bool) {
	m := agoPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	unit := map[string]time.Duration{"min": time.Minute, "h": time.Hour, "j": 24 * time.Hour}[m[2]]
	return time.Duration(n) * unit, true
}
