package web

import (
	"testing"

	"github.com/amir20/dozzle/internal/beszel"
	"github.com/stretchr/testify/assert"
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
