package auth

import "net"

// lanIPv4 returns the IPv4 address the default route would source from, or
// nil when there is none usable (aria.fm-xzbk.2).
//
// Connecting a UDP socket sends no packets — connect() on a datagram socket
// only fixes the peer — but it makes the kernel pick the local address it
// would use for that destination, which is the address on the default-route
// interface. That is the one a phone on the same Wi-Fi can reach, and it
// sidesteps enumerating interfaces and guessing among Docker bridges,
// libvirt networks and tailnets. The destination is TEST-NET-1 (RFC 5737):
// reserved for documentation, never routable, never sent to.
//
// The address must be RFC 1918: that is exactly the set the aria.fm bounce
// page agrees to navigate back to. A VPN or hotspot whose default route
// answers with a public (non-192.168/172.16/10) address would be refused
// there, so advertising it would hand every phone a dead link.
func lanIPv4() net.IP {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return nil
	}
	defer c.Close()
	ua, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok {
		return nil
	}
	ip := ua.IP.To4()
	if ip == nil || !ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return nil
	}
	return ip
}

// candidateIPv4s enumerates the private IPv4 addresses on interfaces that
// are up and running: the fallback when lanIPv4 has no default route to
// consult (aria.fm-xzbk.2). Bridges and virtual networks pass the filter,
// which is why the default-route answer is preferred and this list is only
// consulted when it is empty.
func candidateIPv4s() []net.IP {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, ifc := range ifs {
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ip := acceptLANIPv4(ifc.Flags, a); ip != nil {
				out = append(out, ip)
			}
		}
	}
	return out
}

// acceptLANIPv4 is candidateIPv4s's filter, split out so it can be tested
// against hand-built addresses: the interface must be up, running and not
// loopback; the address must be an IPv4 in RFC 1918 space and not
// link-local. RFC 1918 is exactly the set the aria.fm bounce page agrees to
// navigate to, so anything else advertised here would be refused there.
func acceptLANIPv4(flags net.Flags, addr net.Addr) net.IP {
	if flags&net.FlagUp == 0 || flags&net.FlagRunning == 0 || flags&net.FlagLoopback != 0 {
		return nil
	}
	var ip net.IP
	switch a := addr.(type) {
	case *net.IPNet:
		ip = a.IP
	case *net.IPAddr:
		ip = a.IP
	default:
		return nil
	}
	ip = ip.To4()
	if ip == nil || !ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return nil
	}
	return ip
}

// pickLANIPv4 is the address PhoneLink advertises when the caller passes
// none: the default route's, else the first enumerated candidate, else nil.
// A variable so tests can simulate a host with no LAN without unplugging it.
var pickLANIPv4 = func() net.IP {
	if ip := lanIPv4(); ip != nil {
		return ip
	}
	if c := candidateIPv4s(); len(c) > 0 {
		return c[0]
	}
	return nil
}
