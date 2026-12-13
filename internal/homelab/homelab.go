// Package homelab reads the homelab's other tools (the Glance collector's disk
// and backup files, CrowdSec's Local API) for the read-only supervision pages.
//
// Every source shares one HTTP client and keeps its answer for a short TTL, so
// the console costs each tool one request per TTL whatever the number of open
// tabs. Nothing here writes to a source: credentials are read-only by
// construction (a CrowdSec bouncer key), or there is no credential at all.
package homelab

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

// DefaultTTL is how long an answer is reused. The collector writes every
// 10 minutes and a CrowdSec ban lasts hours, so 45 s keeps the pages current
// without turning page views into load on the sources.
const DefaultTTL = 45 * time.Second

// Config is what the server's flags hand over. An empty field turns its source off.
type Config struct {
	// GlanceData is the collector's output: a mounted directory or an http(s)
	// URL to the folder holding disks.json and backups.json.
	GlanceData string
	// CrowdSecURL is the Local API (http://10.10.0.3:8180) and CrowdSecKey a
	// bouncer key for it.
	CrowdSecURL string
	CrowdSecKey string
	// CrowdSecMetricsURL is the LAPI's Prometheus endpoint (http://host:6060/metrics).
	CrowdSecMetricsURL string
	// Links maps a tool to its own UI, for the "open in" link on each page.
	Links map[string]string
	TTL   time.Duration
}

// Sources is the configured set. A nil field is a source that is not set up,
// and its page is not mounted.
type Sources struct {
	Glance   *Glance
	CrowdSec *CrowdSec
	Links    map[string]string
}

// New builds the sources Config names. It returns nil when none is configured,
// so the caller can treat "no homelab" as one nil check.
func New(cfg Config) (*Sources, error) {
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	fetch := newFetcher(10 * time.Second)
	s := &Sources{Links: cfg.Links}
	if s.Links == nil {
		s.Links = map[string]string{}
	}

	if cfg.GlanceData != "" {
		if strings.Contains(cfg.GlanceData, "://") && !isHTTP(cfg.GlanceData) {
			return nil, fmt.Errorf("glance data must be a directory or an http(s) URL")
		}
		s.Glance = newGlance(cfg.GlanceData, fetch, ttl)
	}

	if cfg.CrowdSecURL != "" {
		if !isHTTP(cfg.CrowdSecURL) {
			return nil, fmt.Errorf("crowdsec URL must be http(s)")
		}
		if cfg.CrowdSecKey == "" {
			return nil, fmt.Errorf("crowdsec needs a bouncer key")
		}
		if cfg.CrowdSecMetricsURL != "" && !isHTTP(cfg.CrowdSecMetricsURL) {
			return nil, fmt.Errorf("crowdsec metrics URL must be http(s)")
		}
		s.CrowdSec = newCrowdSec(cfg.CrowdSecURL, cfg.CrowdSecKey, cfg.CrowdSecMetricsURL, fetch, ttl)
	} else if cfg.CrowdSecKey != "" || cfg.CrowdSecMetricsURL != "" {
		return nil, fmt.Errorf("crowdsec settings given without the LAPI URL")
	}

	if s.Glance == nil && s.CrowdSec == nil {
		return nil, nil
	}
	return s, nil
}

// Features names the pages this instance can show, for the page config.
func (s *Sources) Features() map[string]any {
	if s == nil {
		return nil
	}
	return map[string]any{
		"storage":  s.Glance != nil,
		"backups":  s.Glance != nil,
		"security": s.CrowdSec != nil,
		"links":    s.Links,
	}
}

// ParseLinks reads `name=url,name2=url2`. Only http(s) URLs pass: a link is
// rendered as an href, and a javascript: one would run in the page.
func ParseLinks(raw string) (map[string]string, error) {
	links := map[string]string{}
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, target, ok := strings.Cut(part, "=")
		name, target = strings.TrimSpace(name), strings.TrimSpace(target)
		if !ok || name == "" || target == "" {
			return nil, fmt.Errorf("link %q is not name=url", part)
		}
		u, err := url.Parse(target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("link %q must be an http(s) URL", name)
		}
		if u.User != nil {
			return nil, fmt.Errorf("link %q must not carry credentials", name)
		}
		links[strings.ToLower(name)] = u.String()
	}
	return links, nil
}

// LinkNames lists the configured links, sorted, for logs.
func (s *Sources) LinkNames() []string {
	names := make([]string, 0, len(s.Links))
	for n := range s.Links {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
