package collector

import (
	"regexp"
	"strings"
	"testing"
)

func TestHashNormalizedStabilityAndSensitivity(t *testing.T) {
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)

	tests := []struct {
		name    string
		vendor  string
		cfgA    string
		cfgB    string
		changed string
	}{
		{
			name:   "cisco_ios volatile headers and CRLF",
			vendor: VendorCiscoIOS,
			cfgA: strings.Join([]string{
				"Building configuration...",
				"",
				"Current configuration : 1420 bytes",
				"! Last configuration change at 01:02:03 UTC Mon Jan 1 2026 by admin",
				"! NVRAM config last updated at 01:02:05 UTC Mon Jan 1 2026 by admin",
				"! No configuration change since last restart",
				"!Time: 2026-01-01T01:02:03Z",
				"hostname core-rtr-01",
				"ntp clock-period 36028800",
				"interface GigabitEthernet0/0",
				" ip address 10.0.0.1 255.255.255.0",
				"!",
			}, "\n"),
			cfgB: strings.Join([]string{
				"Building configuration...   ",
				"",
				"Current configuration : 9999 bytes\t",
				"! Last configuration change at 23:59:59 UTC Tue Feb 2 2026 by ops",
				"! NVRAM config last updated at 23:59:59 UTC Tue Feb 2 2026 by ops",
				"! No configuration change since last restart",
				"!Time: 2026-02-02T23:59:59Z",
				"hostname core-rtr-01   ",
				"ntp clock-period 36029999",
				"interface GigabitEthernet0/0\t ",
				" ip address 10.0.0.1 255.255.255.0  ",
				"!",
				"",
				"",
			}, "\r\n"),
			changed: strings.Join([]string{
				"Building configuration...",
				"hostname core-rtr-01",
				"interface GigabitEthernet0/0",
				" ip address 10.0.0.2 255.255.255.0",
				"!",
			}, "\n"),
		},
		{
			name:   "arista_eos volatile headers",
			vendor: VendorAristaEOS,
			cfgA: strings.Join([]string{
				"! Command: show running-config",
				"! device: leaf-sw-01 (vEOS-lab, EOS-4.30.1F)",
				"! Time: Mon Jan  1 00:00:00 2026",
				"hostname leaf-sw-01",
				"interface Ethernet1",
				"   no switchport",
			}, "\n"),
			cfgB: strings.Join([]string{
				"! Command: show running-config",
				"! device: leaf-sw-01 (vEOS-lab, EOS-4.31.0F)",
				"! Time: Fri Mar  6 12:34:56 2026",
				"hostname leaf-sw-01  ",
				"interface Ethernet1\t",
				"   no switchport",
				"",
			}, "\r\n"),
			changed: strings.Join([]string{
				"! Command: show running-config",
				"hostname leaf-sw-02",
				"interface Ethernet1",
				"   no switchport",
			}, "\n"),
		},
		{
			name:   "juniper_junos volatile headers",
			vendor: VendorJuniperJunos,
			cfgA: strings.Join([]string{
				"## Last changed: 2026-01-01 00:00:00 UTC",
				"# Last commit: 2026-01-01 00:00:00 UTC by root",
				"set system host-name edge-fw-01",
				"set interfaces ge-0/0/0 unit 0 family inet address 10.0.0.1/24",
			}, "\n"),
			cfgB: strings.Join([]string{
				"## Last changed: 2026-05-05 11:22:33 UTC",
				"# Last commit: 2026-05-05 11:22:33 UTC by netops",
				"set system host-name edge-fw-01  ",
				"set interfaces ge-0/0/0 unit 0 family inet address 10.0.0.1/24",
				"",
			}, "\r"),
			changed: strings.Join([]string{
				"# Last commit: 2026-05-05 11:22:33 UTC by netops",
				"set system host-name edge-fw-01",
				"set interfaces ge-0/0/0 unit 0 family inet address 10.0.0.2/24",
			}, "\n"),
		},
		{
			name:   "nokia_srlinux volatile headers",
			vendor: VendorNokiaSRLinux,
			cfgA: strings.Join([]string{
				"# Time: 2026-01-01T00:00:00Z",
				"# Last commit: 2026-01-01T00:00:00Z",
				"Building configuration...",
				"Current configuration: 512 bytes",
				"set / system name host-name srl-01",
			}, "\n"),
			cfgB: strings.Join([]string{
				"# Time: 2026-06-06T06:06:06Z",
				"# Last commit: 2026-06-06T06:06:06Z",
				"Current configuration: 900 bytes",
				"set / system name host-name srl-01   ",
				"",
			}, "\r\n"),
			changed: "set / system name host-name srl-02\n",
		},
		{
			name:   "frr volatile headers",
			vendor: VendorFRR,
			cfgA: strings.Join([]string{
				"Building configuration...",
				"",
				"Current configuration:",
				"! Last configuration change at 00:00:00",
				"! Time: 2026-01-01T00:00:00Z",
				"frr version 9.1",
				"hostname frr-rtr-01",
			}, "\n"),
			cfgB: strings.Join([]string{
				"Building configuration...",
				"",
				"Current configuration:",
				"! Last configuration change at 12:00:00",
				"! Time: 2026-07-07T12:00:00Z",
				"frr version 9.1\t",
				"hostname frr-rtr-01",
				"",
			}, "\r\n"),
			changed: "frr version 9.1\nhostname frr-rtr-02\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hashA := HashNormalized(tc.vendor, tc.cfgA)
			hashB := HashNormalized(tc.vendor, tc.cfgB)
			hashChanged := HashNormalized(tc.vendor, tc.changed)

			if !hex64.MatchString(hashA) {
				t.Fatalf("expected 64-char lowercase hex hash, got %q", hashA)
			}
			if hashA != hashB {
				t.Fatalf("expected identical normalized hash despite volatile/whitespace diffs:\nA=%s\nB=%s\nnormA:\n%s\nnormB:\n%s",
					hashA, hashB, Normalize(tc.vendor, tc.cfgA), Normalize(tc.vendor, tc.cfgB))
			}
			if hashA == hashChanged {
				t.Fatalf("expected hash to change when meaningful config changed, both=%s", hashA)
			}
		})
	}
}

func TestNormalizePreservesInternalBlankLinesAndDropsTrailing(t *testing.T) {
	in := "hostname r1  \r\n\r\ninterface Lo0\t\r\n ip address 1.1.1.1 255.255.255.255\r\n\r\n\r\n"
	got := Normalize(VendorCiscoIOS, in)
	want := "hostname r1\n\ninterface Lo0\n ip address 1.1.1.1 255.255.255.255"
	if got != want {
		t.Fatalf("Normalize() = %q, want %q", got, want)
	}
}

func TestRedactSecretsLinePreservationAndScrubbing(t *testing.T) {
	tests := []struct {
		name         string
		vendor       string
		input        string
		wantLines    []string
		forbidden    []string
		mustPreserve []string
	}{
		{
			name:   "cisco_ios all secret categories and preserved lines",
			vendor: VendorCiscoIOS,
			input: strings.Join([]string{
				"hostname core-01",
				"service password-encryption",
				"enable secret 5 $1$mERr$hx5rVt7rPNoS4wqbXKX7m0",
				"enable password 7 01100F175804",
				"username admin privilege 15 secret 9 $9$superSecretHash",
				"username readonly privilege 1 password 7 0822455D0A16",
				"username sshonly privilege 15",
				"snmp-server community PublicComm RO 10",
				"snmp-server community PrivateComm RW SNMP_ACL",
				"snmp-server user netops opsgrp v3 auth sha AuthSecret99 priv aes 128 PrivSecret88 access 20",
				"tacacs-server key 7 02050D480809",
				"radius-server host 10.1.1.1 auth-port 1812 acct-port 1813 key 0 RadSecret1",
				"tacacs server TAC1",
				" address ipv4 10.2.2.2",
				" key 7 030752180500",
				"key chain OSPF_KEYS",
				" key 1",
				"  key-string 7 045802150C2E",
				"crypto isakmp key IkeSecretKey1 address 192.0.2.1",
				"crypto isakmp key 6 AesIkeSecret2 address 192.0.2.2",
				"crypto ikev2 keyring KR1",
				" peer P1",
				"  pre-shared-key local MyLocalPSK",
				"  pre-shared-key MySharedPSK",
				"interface GigabitEthernet0/1",
				" ip address 10.10.10.1 255.255.255.0",
				" ip ospf message-digest-key 1 md5 7 05080F1C2243",
				" standby 1 authentication md5 key-string 7 060506324F41",
				" standby 2 authentication text HsrpPlainSecret",
				" standby 3 authentication md5 key-chain OSPF_KEYS",
				"router bgp 65001",
				" neighbor 10.20.20.2 remote-as 65002",
				" neighbor 10.20.20.2 password 7 070C285F4D06",
				"ip access-list standard SNMP_ACL",
				" permit 10.0.0.0 0.255.255.255",
				"line vty 0 4",
				" password 7 0822455D0A1655",
				" transport input ssh",
				" login local",
			}, "\n"),
			forbidden: []string{
				"$1$mERr$hx5rVt7rPNoS4wqbXKX7m0",
				"01100F175804",
				"$9$superSecretHash",
				"0822455D0A16",
				"PublicComm",
				"PrivateComm",
				"AuthSecret99",
				"PrivSecret88",
				"02050D480809",
				"RadSecret1",
				"030752180500",
				"045802150C2E",
				"IkeSecretKey1",
				"AesIkeSecret2",
				"MyLocalPSK",
				"MySharedPSK",
				"05080F1C2243",
				"060506324F41",
				"HsrpPlainSecret",
				"070C285F4D06",
				"0822455D0A1655",
			},
			mustPreserve: []string{
				"hostname core-01",
				"service password-encryption",
				"enable secret [REDACTED]",
				"enable password [REDACTED]",
				"username admin privilege 15 secret [REDACTED]",
				"username readonly privilege 1 password [REDACTED]",
				"username sshonly privilege 15",
				"snmp-server community [REDACTED] RO 10",
				"snmp-server community [REDACTED] RW SNMP_ACL",
				"snmp-server user netops opsgrp v3 auth sha [REDACTED] priv aes 128 [REDACTED] access 20",
				"tacacs-server key [REDACTED]",
				"radius-server host 10.1.1.1 auth-port 1812 acct-port 1813 key [REDACTED]",
				" key [REDACTED]",
				" key 1",
				"  key-string [REDACTED]",
				"crypto isakmp key [REDACTED] address 192.0.2.1",
				"crypto isakmp key [REDACTED] address 192.0.2.2",
				"  pre-shared-key local [REDACTED]",
				"  pre-shared-key [REDACTED]",
				" ip address 10.10.10.1 255.255.255.0",
				" ip ospf message-digest-key 1 md5 [REDACTED]",
				" standby 1 authentication md5 key-string [REDACTED]",
				" standby 2 authentication text [REDACTED]",
				" standby 3 authentication md5 key-chain OSPF_KEYS",
				" neighbor 10.20.20.2 remote-as 65002",
				" neighbor 10.20.20.2 password [REDACTED]",
				" permit 10.0.0.0 0.255.255.255",
				" password [REDACTED]",
				" transport input ssh",
				" login local",
			},
		},
		{
			name:   "arista_eos secrets and CRLF line preservation",
			vendor: VendorAristaEOS,
			input: strings.Join([]string{
				"hostname leaf-01",
				"enable secret sha512 $6$salt$eosEnableHash",
				"username admin privilege 15 role network-admin secret sha512 $6$salt$eosUserHash",
				"snmp-server community EosSecretComm ro",
				"tacacs-server host 10.0.0.5 key 7 02050D480809",
				"router bgp 65100",
				"   neighbor 10.1.0.2 password 7 094F471A1A0A",
				"interface Ethernet1",
				"   description uplink",
				"",
			}, "\r\n"),
			forbidden: []string{
				"$6$salt$eosEnableHash",
				"$6$salt$eosUserHash",
				"EosSecretComm",
				"02050D480809",
				"094F471A1A0A",
			},
			mustPreserve: []string{
				"hostname leaf-01",
				"enable secret [REDACTED]",
				"username admin privilege 15 role network-admin secret [REDACTED]",
				"snmp-server community [REDACTED] ro",
				"tacacs-server host 10.0.0.5 key [REDACTED]",
				"   neighbor 10.1.0.2 password [REDACTED]",
				"   description uplink",
			},
		},
		{
			name:   "juniper_junos flat set secrets",
			vendor: VendorJuniperJunos,
			input: strings.Join([]string{
				"set system host-name mx-01",
				`set system root-authentication encrypted-password "$6$saltsalt$RootHash"`,
				`set system login user netops authentication encrypted-password "$6$saltsalt$UserHash"`,
				"set system login user netops class super-user",
				`set system radius-server 10.0.0.10 secret "$9$RadSecret"`,
				"set snmp community JunosCommRO authorization read-only",
				"set snmp community JunosCommRW authorization read-write",
				"set policy-options community INTERNAL_BGP members 65000:100",
				`set protocols bgp group EBGP neighbor 10.0.0.2 authentication-key "$9$BgpKey"`,
				`set protocols ldp interface ge-0/0/0.0 md5-key "$9$LdpMd5"`,
				`set security ike policy IKE-POL pre-shared-key ascii-text "$9$IkePsk"`,
				"set interfaces ge-0/0/0 unit 0 family inet address 10.0.0.1/24",
			}, "\n"),
			forbidden: []string{
				"$6$saltsalt$RootHash",
				"$6$saltsalt$UserHash",
				"$9$RadSecret",
				"JunosCommRO",
				"JunosCommRW",
				"$9$BgpKey",
				"$9$LdpMd5",
				"$9$IkePsk",
			},
			mustPreserve: []string{
				"set system host-name mx-01",
				"set system root-authentication encrypted-password [REDACTED]",
				"set system login user netops authentication encrypted-password [REDACTED]",
				"set system login user netops class super-user",
				"set system radius-server 10.0.0.10 secret [REDACTED]",
				"set snmp community [REDACTED] authorization read-only",
				"set snmp community [REDACTED] authorization read-write",
				"set policy-options community INTERNAL_BGP members 65000:100",
				"set protocols bgp group EBGP neighbor 10.0.0.2 authentication-key [REDACTED]",
				"set protocols ldp interface ge-0/0/0.0 md5-key [REDACTED]",
				"set security ike policy IKE-POL pre-shared-key [REDACTED]",
				"set interfaces ge-0/0/0 unit 0 family inet address 10.0.0.1/24",
			},
		},
		{
			name:   "nokia_srlinux secrets and block structure",
			vendor: VendorNokiaSRLinux,
			input: strings.Join([]string{
				`set / system name host-name srl-leaf-01`,
				`set / system aaa authentication admin-user password "AdminSrlSecret"`,
				`set / system aaa server-group tacacs server 10.0.0.1 tacacs secret "TacacsSrlSecret"`,
				`set / network-instance default protocols bgp group EBGP authentication key "BgpSrlKey"`,
				`set / system snmp community "SrlSnmpComm"`,
				`system {`,
				`    aaa {`,
				`        password "BlockSrlPassword"`,
				`        key-chain MY_CHAIN`,
				`    }`,
				`}`,
			}, "\n"),
			forbidden: []string{
				"AdminSrlSecret",
				"TacacsSrlSecret",
				"BgpSrlKey",
				"SrlSnmpComm",
				"BlockSrlPassword",
			},
			mustPreserve: []string{
				`set / system name host-name srl-leaf-01`,
				`set / system aaa authentication admin-user password [REDACTED]`,
				`set / system aaa server-group tacacs server 10.0.0.1 tacacs secret [REDACTED]`,
				`set / network-instance default protocols bgp group EBGP authentication key [REDACTED]`,
				`set / system snmp community [REDACTED]`,
				`        password [REDACTED]`,
				`        key-chain MY_CHAIN`,
			},
		},
		{
			name:   "frr secrets",
			vendor: VendorFRR,
			input: strings.Join([]string{
				"frr version 9.1",
				"hostname frr-01",
				"password zebraPlainPassword",
				"enable password zebraEnablePassword",
				"key chain FRR_KEYS",
				" key 1",
				"  key-string FrrKeyStringSecret",
				"interface eth0",
				" ip ospf message-digest-key 1 md5 FrrOspfMd5Secret",
				"router bgp 65200",
				" neighbor 10.3.3.2 remote-as 65201",
				" neighbor 10.3.3.2 password FrrBgpSecret",
				"line vty",
			}, "\n"),
			forbidden: []string{
				"zebraPlainPassword",
				"zebraEnablePassword",
				"FrrKeyStringSecret",
				"FrrOspfMd5Secret",
				"FrrBgpSecret",
			},
			mustPreserve: []string{
				"frr version 9.1",
				"hostname frr-01",
				"password [REDACTED]",
				"enable password [REDACTED]",
				" key 1",
				"  key-string [REDACTED]",
				" ip ospf message-digest-key 1 md5 [REDACTED]",
				" neighbor 10.3.3.2 remote-as 65201",
				" neighbor 10.3.3.2 password [REDACTED]",
				"line vty",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := RedactSecrets(tc.vendor, tc.input)

			inLines := strings.Split(tc.input, "\n")
			outLines := strings.Split(out, "\n")
			if len(inLines) != len(outLines) {
				t.Fatalf("line count mismatch: in=%d out=%d", len(inLines), len(outLines))
			}

			for _, secret := range tc.forbidden {
				if strings.Contains(out, secret) {
					t.Errorf("secret %q leaked in redacted output:\n%s", secret, out)
				}
			}

			for _, expected := range tc.mustPreserve {
				if !strings.Contains(out, expected) {
					t.Errorf("expected line/fragment %q missing from redacted output:\n%s", expected, out)
				}
			}
		})
	}
}
