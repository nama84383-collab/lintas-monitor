package main

import "net/netip"

// Exclude special-purpose networks that IsGlobalUnicast alone accepts.
var nonRouterRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

func validSNMPHost(host string, olt bool) bool {
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() {
		return false
	}
	if olt {
		return ip.IsPrivate()
	}
	for _, prefix := range nonRouterRanges {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}
