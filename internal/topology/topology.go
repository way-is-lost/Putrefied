// Package topology derives a Layer 3 network map from collected device configurations.
package topology

import (
	"math/bits"
	"net/netip"
	"sort"
	"strings"

	"putrefied/internal/collector"
)

// Interface is one IPv4 address configured on a device interface.
type Interface struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	Network  string `json:"network"`
	Shutdown bool   `json:"shutdown"`

	prefix netip.Prefix
}

// Device is the topology input for one device: its identity and latest configuration.
type Device struct {
	ID     string
	Name   string
	Vendor string
	Config string
}

// Node is a device on the network map.
type Node struct {
	DeviceID   string      `json:"device_id"`
	Name       string      `json:"name"`
	Vendor     string      `json:"vendor"`
	Interfaces []Interface `json:"interfaces"`
}

// Endpoint is a device interface attached to a subnet or involved in a conflict.
type Endpoint struct {
	DeviceID  string `json:"device_id"`
	Device    string `json:"device"`
	Interface string `json:"interface"`
	Address   string `json:"address"`
}

// Subnet is an IPv4 network and the interfaces attached to it.
type Subnet struct {
	Network     string     `json:"network"`
	UsableHosts uint64     `json:"usable_hosts"`
	Endpoints   []Endpoint `json:"endpoints"`
}

// Conflict is one IPv4 address configured on more than one device.
type Conflict struct {
	Address   string     `json:"address"`
	Endpoints []Endpoint `json:"endpoints"`
}

// Map is the complete derived topology.
type Map struct {
	Nodes     []Node     `json:"nodes"`
	Subnets   []Subnet   `json:"subnets"`
	Conflicts []Conflict `json:"conflicts"`
}

// Build parses every device configuration and joins devices that share a subnet.
// Interfaces that are administratively shut down are listed but never joined.
func Build(devices []Device) Map {
	out := Map{Nodes: []Node{}, Subnets: []Subnet{}, Conflicts: []Conflict{}}
	bySubnet := map[netip.Prefix][]Endpoint{}
	byAddress := map[netip.Addr][]Endpoint{}

	for _, d := range devices {
		ifaces := ParseInterfaces(d.Vendor, d.Config)
		out.Nodes = append(out.Nodes, Node{DeviceID: d.ID, Name: d.Name, Vendor: d.Vendor, Interfaces: ifaces})
		for _, i := range ifaces {
			if i.Shutdown {
				continue
			}
			ep := Endpoint{DeviceID: d.ID, Device: d.Name, Interface: i.Name, Address: i.Address}
			bySubnet[i.prefix.Masked()] = append(bySubnet[i.prefix.Masked()], ep)
			byAddress[i.prefix.Addr()] = append(byAddress[i.prefix.Addr()], ep)
		}
	}

	for network, eps := range bySubnet {
		out.Subnets = append(out.Subnets, Subnet{Network: network.String(), UsableHosts: usableHosts(network.Bits()), Endpoints: eps})
	}
	for addr, eps := range byAddress {
		if spansDevices(eps) {
			out.Conflicts = append(out.Conflicts, Conflict{Address: addr.String(), Endpoints: eps})
		}
	}
	sort.Slice(out.Nodes, func(i, j int) bool { return out.Nodes[i].Name < out.Nodes[j].Name })
	sort.Slice(out.Subnets, func(i, j int) bool { return out.Subnets[i].Network < out.Subnets[j].Network })
	sort.Slice(out.Conflicts, func(i, j int) bool { return out.Conflicts[i].Address < out.Conflicts[j].Address })
	return out
}

// ParseInterfaces extracts IPv4 interface addresses from a vendor configuration.
func ParseInterfaces(vendor, config string) []Interface {
	out := []Interface{}
	add := func(name, cidr string) {
		p, err := netip.ParsePrefix(cidr)
		if err != nil || !p.Addr().Is4() {
			return
		}
		out = append(out, Interface{Name: name, Address: p.String(), Network: p.Masked().String(), prefix: p})
	}
	lines := strings.Split(strings.ReplaceAll(config, "\r\n", "\n"), "\n")

	switch vendor {
	case collector.VendorJuniperJunos:
		// set interfaces ge-0/0/0 unit 0 family inet address 10.0.0.1/24
		for _, line := range lines {
			f := strings.Fields(line)
			if len(f) >= 9 && f[0] == "set" && f[1] == "interfaces" && f[3] == "unit" &&
				f[5] == "family" && f[6] == "inet" && f[7] == "address" {
				add(f[2]+"."+f[4], f[8])
			}
		}
	case collector.VendorNokiaSRLinux:
		// set / interface ethernet-1/1 subinterface 0 ipv4 address 10.0.0.1/30
		for _, line := range lines {
			f := strings.Fields(line)
			if len(f) >= 9 && f[0] == "set" && f[2] == "interface" && f[4] == "subinterface" &&
				f[6] == "ipv4" && f[7] == "address" {
				add(f[3]+"."+f[5], f[8])
			}
		}
	default:
		// Cisco IOS, Arista EOS and FRR use indented blocks under "interface <name>".
		current, blockStart := "", 0
		for _, line := range lines {
			f := strings.Fields(line)
			if len(f) == 0 {
				continue
			}
			if line[0] != ' ' && line[0] != '\t' {
				current, blockStart = "", len(out)
				if f[0] == "interface" && len(f) > 1 {
					current = strings.Join(f[1:], "")
				}
				continue
			}
			if current == "" {
				continue
			}
			switch {
			case len(f) == 1 && f[0] == "shutdown":
				for i := blockStart; i < len(out); i++ {
					out[i].Shutdown = true
				}
			case len(f) >= 3 && f[0] == "ip" && f[1] == "address" && strings.Contains(f[2], "/"):
				add(current, f[2])
			case len(f) >= 4 && f[0] == "ip" && f[1] == "address":
				if n, ok := maskBits(f[3]); ok {
					if a, err := netip.ParseAddr(f[2]); err == nil {
						add(current, netip.PrefixFrom(a, n).String())
					}
				}
			}
		}
	}
	return out
}

func maskBits(mask string) (int, bool) {
	a, err := netip.ParseAddr(mask)
	if err != nil || !a.Is4() {
		return 0, false
	}
	b := a.As4()
	v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	n := bits.LeadingZeros32(^v)
	// Reject non-contiguous masks such as 255.0.255.0.
	return n, bits.OnesCount32(v) == n
}

func usableHosts(prefixLen int) uint64 {
	switch prefixLen {
	case 32:
		return 1
	case 31: // RFC 3021 point-to-point links use both addresses.
		return 2
	default:
		return uint64(1)<<(32-prefixLen) - 2
	}
}

func spansDevices(eps []Endpoint) bool {
	for _, e := range eps {
		if e.DeviceID != eps[0].DeviceID {
			return true
		}
	}
	return false
}
