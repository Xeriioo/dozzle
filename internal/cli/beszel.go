package cli

import (
	"context"
	"time"

	"github.com/amir20/dozzle/internal/beszel"
	"github.com/amir20/dozzle/internal/web"
	"github.com/rs/zerolog/log"
)

// withBeszel points the two metrics hooks at a Beszel hub when one is
// configured, and leaves every other cloud hook as it was.
func withBeszel(ctx context.Context, args Args, hostService web.HostService, hooks web.CloudHooks) web.CloudHooks {
	if args.BeszelURL == "" {
		return hooks
	}
	hosts, err := beszel.ParseHosts(args.BeszelHosts)
	if err != nil {
		log.Fatal().Err(err).Msg("invalid DOZZLE_BESZEL_HOSTS")
	}
	client, err := beszel.NewClient(args.BeszelURL, args.BeszelEmail, args.BeszelPassword)
	if err != nil {
		log.Fatal().Err(err).Msg("invalid Beszel settings")
	}

	provider := beszel.NewProvider(client, hosts, func() map[string]string {
		names := map[string]string{}
		for _, h := range hostService.Hosts() {
			names[h.ID] = h.Name
		}
		return names
	})
	hooks.GetContainerMetrics = provider.GetContainerMetrics
	hooks.GetHostMetrics = provider.GetHostMetrics
	hooks.BeszelMetrics = true
	hooks.Beszel = provider

	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := client.Login(ctx); err != nil {
			log.Warn().Err(err).Msg("could not sign in to Beszel, metrics history stays empty until it can")
			return
		}
		log.Info().Int("mappedHosts", len(hosts)).Msg("reading metrics history from Beszel")
	}()
	return hooks
}
