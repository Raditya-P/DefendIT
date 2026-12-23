package config

import (
	"fmt"
	"net/netip"
	"strings"
)

// Networks is a comma-separated list of CIDR prefixes; a bare address stands for itself alone.
type Networks []netip.Prefix

func (n *Networks) UnmarshalText(text []byte) error {
	var networks Networks
	for item := range strings.SplitSeq(string(text), ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if addr, err := netip.ParseAddr(item); err == nil {
			networks = append(networks, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			return fmt.Errorf("%q is neither an address nor a network such as 10.8.0.0/24", item)
		}
		networks = append(networks, prefix.Masked())
	}
	*n = networks
	return nil
}

func (n Networks) Contains(addr netip.Addr) bool {
	for _, prefix := range n {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
