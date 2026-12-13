package cli

import (
	"github.com/amir20/dozzle/internal/homelab"
	"github.com/amir20/dozzle/internal/web"
	"github.com/rs/zerolog/log"
)

// withHomelab hands the supervision pages their sources when any is configured,
// and leaves the hooks as they were otherwise.
func withHomelab(args Args, hooks web.CloudHooks) web.CloudHooks {
	sources, err := homelabSources(args)
	if err != nil {
		log.Fatal().Err(err).Msg("invalid DOZZLE_HOMELAB_* settings")
	}
	if sources == nil {
		return hooks
	}
	hooks.Homelab = sources
	log.Info().
		Bool("glance", sources.Glance != nil).
		Bool("crowdsec", sources.CrowdSec != nil).
		Strs("links", sources.LinkNames()).
		Msg("supervision pages enabled")
	return hooks
}

func homelabSources(args Args) (*homelab.Sources, error) {
	links, err := homelab.ParseLinks(args.HomelabLinks)
	if err != nil {
		return nil, err
	}
	return homelab.New(homelab.Config{
		GlanceData:         args.HomelabGlanceData,
		CrowdSecURL:        args.HomelabCrowdsecURL,
		CrowdSecKey:        args.HomelabCrowdsecKey,
		CrowdSecMetricsURL: args.HomelabCrowdsecMetrics,
		Links:              links,
	})
}
