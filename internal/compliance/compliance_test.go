package compliance

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadStarterPoliciesAndEvaluateFixtures(t *testing.T) {
	t.Parallel()

	rules, err := LoadStarterPolicies()
	if err != nil {
		t.Fatalf("LoadStarterPolicies() error: %v", err)
	}
	if len(rules) != 10 {
		t.Fatalf("expected 10 starter rules, got %d", len(rules))
	}

	fixtures := []struct {
		vendor       string
		file         string
		expectedMinR int
	}{
		{vendor: "cisco_ios", file: "cisco_ios.cfg", expectedMinR: 8},
		{vendor: "arista_eos", file: "arista_eos.cfg", expectedMinR: 4},
		{vendor: "juniper_junos", file: "juniper_junos.cfg", expectedMinR: 2},
	}

	for _, tc := range fixtures {
		tc := tc
		t.Run(tc.vendor, func(t *testing.T) {
			t.Parallel()
			cfgBytes, err := os.ReadFile(filepath.Join("..", "..", "testdata", "configs", tc.file))
			if err != nil {
				t.Fatalf("read fixture %s: %v", tc.file, err)
			}

			for _, variant := range []struct {
				name string
				raw  string
			}{
				{name: "raw", raw: string(cfgBytes)},
				{name: "crlf", raw: strings.ReplaceAll(strings.ReplaceAll(string(cfgBytes), "\r\n", "\n"), "\n", "\r\n")},
			} {
				results, err := Evaluate(tc.vendor, variant.raw, rules)
				if err != nil {
					t.Fatalf("Evaluate(%s, %s) error: %v", tc.vendor, variant.name, err)
				}
				if len(results) < tc.expectedMinR {
					t.Fatalf("expected at least %d results for %s, got %d", tc.expectedMinR, tc.vendor, len(results))
				}
				if got := OverallStatus(results); got != StatusCompliant {
					t.Fatalf("expected %s (%s) to be compliant, got %s: %+v", tc.vendor, variant.name, got, results)
				}
			}
		})
	}
}

func TestPartialVTYBlockFailure(t *testing.T) {
	t.Parallel()

	rawConfig := strings.Join([]string{
		"!",                       // 1
		"hostname edge-rtr-01",    // 2
		"!",                       // 3
		"line vty 0 4",            // 4
		" login local",            // 5
		" transport input ssh",    // 6
		"line vty 5 15",           // 7
		" login local",            // 8
		" transport input telnet", // 9
		"!",                       // 10
		"end",                     // 11
	}, "\n")

	rules := []Rule{
		{
			RuleKey:      "ios-no-telnet-vty",
			Name:         "Disallow Telnet on VTY lines",
			Severity:     "critical",
			Vendors:      []string{"cisco_ios"},
			SectionRegex: `^line vty`,
			MatchType:    MatchTypeMustNotContain,
			Pattern:      `transport input.*telnet`,
			Enabled:      true,
		},
		{
			RuleKey:             "ios-ssh-only-vty",
			Name:                "Require SSH transport on VTY lines",
			Severity:            "high",
			Vendors:             []string{"cisco_ios"},
			SectionRegex:        `^line vty`,
			RequireSectionMatch: true,
			MatchType:           MatchTypeMustContain,
			Pattern:             `transport input ssh`,
			Enabled:             true,
		},
	}

	results, err := Evaluate("cisco_ios", rawConfig, rules)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if OverallStatus(results) != StatusNonCompliant {
		t.Fatalf("expected overall status non_compliant")
	}

	// Rule 0: must_not_contain cites line 9 inside "line vty 5 15".
	r0 := results[0]
	if r0.Passed {
		t.Fatalf("expected ios-no-telnet-vty to fail")
	}
	if len(r0.Citations) != 1 {
		t.Fatalf("expected 1 citation for ios-no-telnet-vty, got %+v", r0.Citations)
	}
	c0 := r0.Citations[0]
	if c0.SectionHeader != "line vty 5 15" || c0.LineNumber != 9 || c0.Excerpt != "transport input telnet" {
		t.Fatalf("unexpected citation for ios-no-telnet-vty: %+v", c0)
	}

	// Rule 1: must_contain fails on "line vty 5 15" (StartLine 7) while "line vty 0 4" passes.
	r1 := results[1]
	if r1.Passed {
		t.Fatalf("expected ios-ssh-only-vty to fail")
	}
	if len(r1.Citations) != 1 {
		t.Fatalf("expected 1 citation for ios-ssh-only-vty, got %+v", r1.Citations)
	}
	c1 := r1.Citations[0]
	if c1.SectionHeader != "line vty 5 15" || c1.LineNumber != 7 || c1.Excerpt != "line vty 5 15" {
		t.Fatalf("unexpected citation for ios-ssh-only-vty: %+v", c1)
	}
}

func TestParseSectionsBannerHandling(t *testing.T) {
	t.Parallel()

	rawConfig := strings.Join([]string{
		"hostname banner-test",           // 1
		"!",                              // 2
		"banner motd ^C",                 // 3
		"WARNING: Unauthorized access!",  // 4
		"!",                              // 5
		"line vty 0 4",                   // 6 (inside banner - NOT a real section)
		" transport input telnet",        // 7 (inside banner)
		"enable password insecure-decoy", // 8 (inside banner - NOT a real section)
		"^C",                             // 9
		"banner login # Single line #",   // 10
		"banner exec %",                  // 11
		"line con 0",                     // 12 (inside exec banner)
		"exec banner end %",              // 13
		"line vty 0 4",                   // 14
		" transport input ssh",           // 15
		"!",                              // 16
	}, "\n")

	sections := ParseSections(rawConfig)
	if len(sections) != 5 {
		t.Fatalf("expected 5 sections (hostname, 3 banners, 1 line vty), got %d: %+v", len(sections), sections)
	}

	// Verify banner motd ^C captured lines 3..9 as one single section.
	motd := sections[1]
	if motd.Header != "banner motd ^C" || motd.StartLine != 3 || motd.EndLine != 9 {
		t.Fatalf("unexpected motd banner section: %+v", motd)
	}
	if len(motd.Lines) != 7 {
		t.Fatalf("expected 7 lines in motd banner, got %d", len(motd.Lines))
	}

	// Verify single-line banner login # ... #
	login := sections[2]
	if login.Header != "banner login # Single line #" || login.StartLine != 10 || login.EndLine != 10 {
		t.Fatalf("unexpected single-line login banner: %+v", login)
	}

	// Verify multi-line banner exec % ... %
	execBanner := sections[3]
	if execBanner.Header != "banner exec %" || execBanner.StartLine != 11 || execBanner.EndLine != 13 {
		t.Fatalf("unexpected exec banner: %+v", execBanner)
	}

	// Verify real line vty 0 4 starts at line 14 and ends at line 15.
	vty := sections[4]
	if vty.Header != "line vty 0 4" || vty.StartLine != 14 || vty.EndLine != 15 {
		t.Fatalf("unexpected vty section: %+v", vty)
	}

	// Confirm section-aware rule targeting ^line vty and ^enable password does NOT match banner contents.
	rules := []Rule{
		{
			RuleKey:      "no-telnet-vty",
			Name:         "No telnet on VTY",
			Severity:     "critical",
			Vendors:      []string{"cisco_ios"},
			SectionRegex: `^line vty`,
			MatchType:    MatchTypeMustNotContain,
			Pattern:      `transport input.*telnet`,
			Enabled:      true,
		},
		{
			RuleKey:      "no-enable-pw-section",
			Name:         "No enable password section",
			Severity:     "critical",
			Vendors:      []string{"cisco_ios"},
			SectionRegex: `^enable password`,
			MatchType:    MatchTypeMustNotContain,
			Pattern:      `enable password`,
			Enabled:      true,
		},
	}

	results, err := Evaluate("cisco_ios", rawConfig, rules)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}
	if OverallStatus(results) != StatusCompliant {
		t.Fatalf("expected compliant when decoy text is inside banner, got %+v", results)
	}
}

func TestRequireSectionMatchBehavior(t *testing.T) {
	t.Parallel()

	rawConfig := "hostname sw-01\n!\ninterface GigabitEthernet0/1\n no shutdown\n!\n"

	t.Run("require_section_match true fails when zero sections match", func(t *testing.T) {
		t.Parallel()
		rules := []Rule{{
			RuleKey:             "vty-required",
			Name:                "VTY required",
			Severity:            "high",
			Vendors:             []string{"cisco_ios"},
			SectionRegex:        `^line vty`,
			RequireSectionMatch: true,
			MatchType:           MatchTypeMustContain,
			Pattern:             `transport input ssh`,
			Enabled:             true,
		}}

		results, err := Evaluate("cisco_ios", rawConfig, rules)
		if err != nil {
			t.Fatalf("Evaluate() error: %v", err)
		}
		if results[0].Passed {
			t.Fatalf("expected rule to fail when require_section_match=true and 0 sections match")
		}
		if len(results[0].Citations) != 1 || results[0].Citations[0].LineNumber != 1 ||
			results[0].Citations[0].Reason != "no matching configuration section found" {
			t.Fatalf("unexpected citation: %+v", results[0].Citations)
		}
	})

	t.Run("require_section_match false passes when zero sections match", func(t *testing.T) {
		t.Parallel()
		rules := []Rule{{
			RuleKey:             "vty-optional",
			Name:                "VTY optional",
			Severity:            "high",
			Vendors:             []string{"cisco_ios"},
			SectionRegex:        `^line vty`,
			RequireSectionMatch: false,
			MatchType:           MatchTypeMustContain,
			Pattern:             `transport input ssh`,
			Enabled:             true,
		}}

		results, err := Evaluate("cisco_ios", rawConfig, rules)
		if err != nil {
			t.Fatalf("Evaluate() error: %v", err)
		}
		if !results[0].Passed || len(results[0].Citations) != 0 {
			t.Fatalf("expected rule to pass when require_section_match=false, got %+v", results[0])
		}
	})
}

func TestInvalidRegexAndValidationRejected(t *testing.T) {
	t.Parallel()

	invalidPatterns := []struct {
		name    string
		pattern string
	}{
		{name: "bad named group", pattern: `(?P<bad`},
		{name: "unclosed bracket", pattern: `[unclosed`},
		{name: "pcre lookahead", pattern: `(?=foo)bar`},
	}

	for _, tc := range invalidPatterns {
		tc := tc
		t.Run("CompileRule_"+tc.name, func(t *testing.T) {
			t.Parallel()
			r := Rule{
				RuleKey:   "bad-regex",
				Name:      "Bad Regex",
				Severity:  "high",
				Vendors:   []string{"cisco_ios"},
				MatchType: MatchTypeMustContain,
				Pattern:   tc.pattern,
				Enabled:   true,
			}
			if _, err := CompileRule(r); err == nil {
				t.Fatalf("expected CompileRule to reject pattern %q", tc.pattern)
			}

			tomlDoc := "[[rules]]\nrule_key = 'bad-regex'\nname = 'Bad Regex'\nseverity = 'high'\nvendors = ['cisco_ios']\nmatch_type = 'must_contain'\npattern = '" + tc.pattern + "'\nenabled = true\n"
			if _, err := ParseTOML([]byte(tomlDoc)); err == nil {
				t.Fatalf("expected ParseTOML to reject pattern %q", tc.pattern)
			}
		})
	}

	t.Run("invalid section_regex rejected", func(t *testing.T) {
		t.Parallel()
		r := Rule{
			RuleKey:      "bad-sec-regex",
			Name:         "Bad Section Regex",
			Severity:     "low",
			Vendors:      []string{"cisco_ios"},
			SectionRegex: `(?!vty)`,
			MatchType:    MatchTypeMustContain,
			Pattern:      `ssh`,
			Enabled:      true,
		}
		if _, err := CompileRule(r); err == nil {
			t.Fatalf("expected CompileRule to reject invalid section_regex")
		}
	})

	t.Run("metadata validation errors", func(t *testing.T) {
		t.Parallel()
		badRules := []Rule{
			{RuleKey: "", Name: "x", Severity: "low", Vendors: []string{"cisco_ios"}, MatchType: MatchTypeMustContain, Pattern: "a"},
			{RuleKey: "k", Name: "", Severity: "low", Vendors: []string{"cisco_ios"}, MatchType: MatchTypeMustContain, Pattern: "a"},
			{RuleKey: "k", Name: "x", Severity: "extreme", Vendors: []string{"cisco_ios"}, MatchType: MatchTypeMustContain, Pattern: "a"},
			{RuleKey: "k", Name: "x", Severity: "low", Vendors: []string{"cisco_ios"}, MatchType: "must_exist", Pattern: "a"},
			{RuleKey: "k", Name: "x", Severity: "low", Vendors: nil, MatchType: MatchTypeMustContain, Pattern: "a"},
			{RuleKey: "k", Name: "x", Severity: "low", Vendors: []string{"cisco_ios"}, MatchType: MatchTypeMustContain, Pattern: ""},
		}
		for i, r := range badRules {
			if _, err := CompileRule(r); err == nil {
				t.Fatalf("case %d: expected CompileRule error for %+v", i, r)
			}
		}
	})

	t.Run("unknown TOML keys and duplicate rule_key rejected", func(t *testing.T) {
		t.Parallel()
		unknownKeyTOML := `
[[rules]]
rule_key = 'r1'
name = 'Rule 1'
severity = 'low'
vendors = ['cisco_ios']
match_type = 'must_contain'
pattern = 'ssh'
typo_field = true
enabled = true
`
		if _, err := ParseTOML([]byte(unknownKeyTOML)); err == nil {
			t.Fatalf("expected ParseTOML to reject unknown key")
		}

		dupKeyTOML := `
[[rules]]
rule_key = 'dup'
name = 'Rule 1'
severity = 'low'
vendors = ['cisco_ios']
match_type = 'must_contain'
pattern = 'ssh'
enabled = true

[[rules]]
rule_key = 'dup'
name = 'Rule 2'
severity = 'low'
vendors = ['cisco_ios']
match_type = 'must_contain'
pattern = 'ntp'
enabled = true
`
		if _, err := ParseTOML([]byte(dupKeyTOML)); err == nil {
			t.Fatalf("expected ParseTOML to reject duplicate rule_key")
		}
	})
}

func TestTOMLExportRoundTrip(t *testing.T) {
	t.Parallel()

	starter, err := LoadStarterPolicies()
	if err != nil {
		t.Fatalf("LoadStarterPolicies() error: %v", err)
	}
	// Include a disabled rule to confirm enabled=false survives export -> parse.
	starter[0].Enabled = false

	exported, err := ExportTOML(starter)
	if err != nil {
		t.Fatalf("ExportTOML() error: %v", err)
	}

	reparsed, err := ParseTOML(exported)
	if err != nil {
		t.Fatalf("ParseTOML(exported) error: %v", err)
	}

	if !reflect.DeepEqual(starter, reparsed) {
		t.Fatalf("TOML round-trip mismatch:\nwant: %+v\ngot:  %+v", starter, reparsed)
	}
}

func TestWholeFileCitationsAndFiltering(t *testing.T) {
	t.Parallel()

	rawConfig := strings.Join([]string{
		"hostname r1",                      // 1
		"snmp-server community public RO",  // 2
		"ip ssh version 2",                 // 3
		"snmp-server community private RW", // 4
	}, "\n")

	rules := []Rule{
		{
			RuleKey:   "no-default-snmp",
			Name:      "Disallow default SNMP",
			Severity:  "critical",
			Vendors:   []string{"cisco_ios"},
			MatchType: MatchTypeMustNotContain,
			Pattern:   `(?m)^snmp-server community (public|private)\b`,
			Enabled:   true,
		},
		{
			RuleKey:   "require-ntp",
			Name:      "Require NTP",
			Severity:  "low",
			Vendors:   []string{"CISCO_IOS"},
			MatchType: MatchTypeMustContain,
			Pattern:   `(?m)^ntp server\b`,
			Enabled:   true,
		},
		{
			RuleKey:   "disabled-rule",
			Name:      "Disabled",
			Severity:  "info",
			Vendors:   []string{"cisco_ios"},
			MatchType: MatchTypeMustContain,
			Pattern:   `not-present`,
			Enabled:   false,
		},
		{
			RuleKey:   "junos-only",
			Name:      "Junos Only",
			Severity:  "high",
			Vendors:   []string{"juniper_junos"},
			MatchType: MatchTypeMustContain,
			Pattern:   `set system services ssh`,
			Enabled:   true,
		},
	}

	results, err := Evaluate("cisco_ios", rawConfig, rules)
	if err != nil {
		t.Fatalf("Evaluate() error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 enabled cisco_ios results, got %d", len(results))
	}

	if results[0].Passed || len(results[0].Citations) != 2 {
		t.Fatalf("expected 2 citations for no-default-snmp, got %+v", results[0])
	}
	if results[0].Citations[0].LineNumber != 2 || results[0].Citations[0].Excerpt != "snmp-server community public RO" {
		t.Fatalf("unexpected first citation: %+v", results[0].Citations[0])
	}
	if results[0].Citations[1].LineNumber != 4 || results[0].Citations[1].Excerpt != "snmp-server community private RW" {
		t.Fatalf("unexpected second citation: %+v", results[0].Citations[1])
	}

	if results[1].Passed || len(results[1].Citations) != 1 || results[1].Citations[0].LineNumber != 1 {
		t.Fatalf("unexpected must_contain failure citation: %+v", results[1])
	}

	// Zero enabled rules -> compliant.
	emptyRes, err := Evaluate("frr", "router bgp 65001\n", rules)
	if err != nil {
		t.Fatalf("Evaluate(frr) error: %v", err)
	}
	if len(emptyRes) != 0 || OverallStatus(emptyRes) != StatusCompliant {
		t.Fatalf("expected 0 results and compliant status, got %+v", emptyRes)
	}
}

func TestJunosLineLevelSectionFilterAndFRR(t *testing.T) {
	t.Parallel()

	junosCfg := strings.Join([]string{
		"set system host-name junos-1",                // 1
		"set system services ssh protocol-version v2", // 2
		"set system services telnet",                  // 3
	}, "\n")

	junosRules := []Rule{
		{
			RuleKey:             "junos-services-no-telnet",
			Name:                "No telnet in system services",
			Severity:            "critical",
			Vendors:             []string{"juniper_junos"},
			SectionRegex:        `^set system services\b`,
			RequireSectionMatch: true,
			MatchType:           MatchTypeMustNotContain,
			Pattern:             `\btelnet\b`,
			Enabled:             true,
		},
		{
			RuleKey:             "junos-services-ssh",
			Name:                "SSH in system services",
			Severity:            "high",
			Vendors:             []string{"juniper_junos"},
			SectionRegex:        `^set system services\b`,
			RequireSectionMatch: true,
			MatchType:           MatchTypeMustContain,
			Pattern:             `\bssh\b`,
			Enabled:             true,
		},
	}

	res, err := Evaluate("juniper_junos", junosCfg, junosRules)
	if err != nil {
		t.Fatalf("Evaluate(juniper_junos) error: %v", err)
	}
	if res[0].Passed || len(res[0].Citations) != 1 || res[0].Citations[0].LineNumber != 3 {
		t.Fatalf("expected line 3 citation for junos telnet, got %+v", res[0])
	}
	if !res[1].Passed {
		t.Fatalf("expected junos ssh rule to pass, got %+v", res[1])
	}

	frrCfg := strings.Join([]string{
		"frr version 8.5",              // 1
		"!",                            // 2
		"router bgp 65001",             // 3
		" bgp router-id 10.255.0.10",   // 4
		" no bgp ebgp-requires-policy", // 5
		"!",                            // 6
		"line vty",                     // 7
		"!",                            // 8
		"end",                          // 9
	}, "\n")

	frrRules := []Rule{{
		RuleKey:             "frr-ebgp-policy",
		Name:                "Require ebgp policy",
		Severity:            "high",
		Vendors:             []string{"frr"},
		SectionRegex:        `^router bgp`,
		RequireSectionMatch: true,
		MatchType:           MatchTypeMustNotContain,
		Pattern:             `no bgp ebgp-requires-policy`,
		Enabled:             true,
	}}

	frrRes, err := Evaluate("frr", frrCfg, frrRules)
	if err != nil {
		t.Fatalf("Evaluate(frr) error: %v", err)
	}
	if frrRes[0].Passed || len(frrRes[0].Citations) != 1 || frrRes[0].Citations[0].LineNumber != 5 || frrRes[0].Citations[0].SectionHeader != "router bgp 65001" {
		t.Fatalf("expected frr bgp citation on line 5, got %+v", frrRes[0])
	}
}
