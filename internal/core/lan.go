package core

import "net"

// lanInterface keeps an interface's IPv4 addresses alongside it for the
// phone remote's address picker.
type lanInterface struct {
	net.Interface
	IPv4 []*net.IPNet
}

// routeIPv4 asks the kernel which source address it would use, without
// sending any data.
func routeIPv4() net.IP {
	c, err := net.Dial("udp4", "223.5.5.5:53")
	if err != nil {
		return nil
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.To4()
}

// localInterfaces lists active IPv4 interfaces for the phone remote's QR code.
func localInterfaces() []lanInterface {
	all, _ := net.Interfaces()
	var out []lanInterface
	for _, iface := range all {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		entry := lanInterface{Interface: iface}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
				entry.IPv4 = append(entry.IPv4, n)
			}
		}
		if len(entry.IPv4) > 0 {
			out = append(out, entry)
		}
	}
	return out
}
