package output

import "net"

// NetworkInterface is an IPv4 interface suitable for Art-Net output.
type NetworkInterface struct {
	Name      string `json:"name"`
	IP        string `json:"ip"`
	Broadcast string `json:"broadcast"`
}

// ListNetworkInterfaces returns up, non-loopback IPv4 interfaces together with
// their directed broadcast addresses, plus the limited broadcast address.
func ListNetworkInterfaces() []NetworkInterface {
	var out []NetworkInterface
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, ifc := range ifaces {
			if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := ifc.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ipn, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				ip4 := ipn.IP.To4()
				if ip4 == nil || len(ipn.Mask) != net.IPv4len {
					continue
				}
				bc := make(net.IP, net.IPv4len)
				for i := range ip4 {
					bc[i] = ip4[i] | ^ipn.Mask[i]
				}
				out = append(out, NetworkInterface{Name: ifc.Name, IP: ip4.String(), Broadcast: bc.String()})
			}
		}
	}
	return append(out, NetworkInterface{Name: "Limited broadcast", IP: "", Broadcast: "255.255.255.255"})
}
