package config

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNetworks_UnmarshalText_TakesNetworksAndSingleAddresses(t *testing.T) {
	var networks Networks
	require.NoError(t, networks.UnmarshalText([]byte(" 10.8.0.7/24, 172.17.0.1 ,,fd00::/8")))

	for address, want := range map[string]bool{
		"10.8.0.200": true, "10.8.1.1": false,
		"172.17.0.1": true, "172.17.0.2": false,
		"fd12::1": true, "fe80::1": false,
	} {
		assert.Equal(t, want, networks.Contains(netip.MustParseAddr(address)), address)
	}
}

func TestNetworks_UnmarshalText_NamesWhatItCannotRead(t *testing.T) {
	var networks Networks
	assert.ErrorContains(t, networks.UnmarshalText([]byte("10.0.0.0/8,intranet")), `"intranet"`)
	require.NoError(t, networks.UnmarshalText(nil))
	assert.Empty(t, networks)
}
