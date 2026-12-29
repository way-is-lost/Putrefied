package topology

import "testing"

const ios = `hostname r1
interface GigabitEthernet0/0
 ip address 10.0.0.1 255.255.255.0
 no shutdown
interface GigabitEthernet0/1
 ip address 10.9.9.1 255.255.255.0
 shutdown
interface GigabitEthernet0/2
 ip address 10.1.0.1 255.0.255.0
interface GigabitEthernet0/3
 ip address dhcp
line vty 0 4
`

func TestBuildJoinsVendorsBySubnetAndFindsConflicts(t *testing.T) {
	m := Build([]Device{
		{ID: "1", Name: "r1", Vendor: "cisco_ios", Config: ios},
		{ID: "2", Name: "sw1", Vendor: "arista_eos", Config: "interface Ethernet1\n   ip address 10.0.0.2/24\n"},
		{ID: "3", Name: "j1", Vendor: "juniper_junos", Config: "set interfaces ge-0/0/0 unit 0 family inet address 10.0.0.1/24\n"},
		{ID: "4", Name: "srl", Vendor: "nokia_srlinux", Config: "set / interface ethernet-1/1 subinterface 0 ipv4 address 10.9.9.2/24\n"},
	})
	if len(m.Nodes) != 4 || len(m.Subnets) != 2 {
		t.Fatalf("unexpected map: %+v", m)
	}
	if s := m.Subnets[0]; s.Network != "10.0.0.0/24" || len(s.Endpoints) != 3 || s.UsableHosts != 254 {
		t.Fatalf("unexpected subnet: %+v", s)
	}
	// The shut-down r1 interface must not appear as a neighbour of srl.
	if s := m.Subnets[1]; len(s.Endpoints) != 1 || s.Endpoints[0].Device != "srl" {
		t.Fatalf("shutdown interface joined: %+v", s)
	}
	if len(m.Conflicts) != 1 || m.Conflicts[0].Address != "10.0.0.1" || len(m.Conflicts[0].Endpoints) != 2 {
		t.Fatalf("unexpected conflicts: %+v", m.Conflicts)
	}
}

func TestUsableHosts(t *testing.T) {
	for bits, want := range map[int]uint64{24: 254, 30: 2, 31: 2, 32: 1} {
		if got := usableHosts(bits); got != want {
			t.Errorf("/%d: got %d want %d", bits, got, want)
		}
	}
}
