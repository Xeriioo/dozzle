package cli

import (
	"testing"

	"github.com/amir20/dozzle/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithHomelabLeavesHooksAloneWhenNothingIsSet(t *testing.T) {
	hooks := withHomelab(Args{}, web.CloudHooks{BeszelMetrics: true})
	assert.Nil(t, hooks.Homelab)
	assert.True(t, hooks.BeszelMetrics)
}

func TestHomelabSourcesFromArgs(t *testing.T) {
	sources, err := homelabSources(Args{
		HomelabGlanceData:      "/homelab/glance",
		HomelabCrowdsecURL:     "http://10.10.0.3:8180",
		HomelabCrowdsecKey:     "key",
		HomelabCrowdsecMetrics: "http://10.10.0.3:6060/metrics",
		HomelabLinks:           "backrest=https://backrest.lan",
	})
	require.NoError(t, err)
	require.NotNil(t, sources)
	assert.NotNil(t, sources.Glance)
	assert.NotNil(t, sources.CrowdSec)
	assert.True(t, sources.CrowdSec.HasStats())
	assert.Equal(t, map[string]string{"backrest": "https://backrest.lan"}, sources.Links)

	hooks := withHomelab(Args{HomelabGlanceData: "/homelab/glance"}, web.CloudHooks{})
	assert.NotNil(t, hooks.Homelab)
}

func TestHomelabSourcesRejectsBadSettings(t *testing.T) {
	_, err := homelabSources(Args{HomelabCrowdsecURL: "http://lapi:8080"})
	require.EqualError(t, err, "crowdsec needs a bouncer key")

	_, err = homelabSources(Args{HomelabGlanceData: "/x", HomelabLinks: "glance=javascript:alert(1)"})
	require.Error(t, err)
}

func TestHomelabCrowdsecKeyReadsFromAFile(t *testing.T) {
	path := secretFile(t, "bouncer-key\n")

	args := Args{}
	require.NoError(t, applyFileBackedSecrets(&args, envFrom(map[string]string{
		"DOZZLE_HOMELAB_CROWDSEC_KEY_FILE": path,
	})))
	assert.Equal(t, "bouncer-key", args.HomelabCrowdsecKey)
}
