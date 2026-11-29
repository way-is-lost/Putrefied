package diff

import (
	"strings"
	"testing"
)

func TestComputeIdenticalAndCRLF(t *testing.T) {
	a := "hostname rtr-01\ninterface Lo0\n ip address 1.1.1.1 255.255.255.255\n"
	b := "hostname rtr-01\r\ninterface Lo0\r\n ip address 1.1.1.1 255.255.255.255\r\n"

	res := Compute("snap-1", "snap-2", a, b)
	if res.Stats.Added != 0 || res.Stats.Removed != 0 {
		t.Fatalf("expected 0 added and 0 removed, got %+v", res.Stats)
	}
	if res.Unified != "" {
		t.Fatalf("expected empty unified diff for identical configs, got:\n%s", res.Unified)
	}
}

func TestComputeSingleAndMultiLineEdits(t *testing.T) {
	tests := []struct {
		name        string
		oldText     string
		newText     string
		wantAdded   int
		wantRemoved int
		wantContain []string
	}{
		{
			name:        "single-line addition",
			oldText:     "hostname rtr-01\ninterface Lo0\n",
			newText:     "hostname rtr-01\ninterface Lo0\n description loopback\n",
			wantAdded:   1,
			wantRemoved: 0,
			wantContain: []string{
				"--- old.cfg",
				"+++ new.cfg",
				"+ description loopback",
			},
		},
		{
			name:        "single-line deletion",
			oldText:     "hostname rtr-01\nno ip domain-lookup\ninterface Lo0\n",
			newText:     "hostname rtr-01\ninterface Lo0\n",
			wantAdded:   0,
			wantRemoved: 1,
			wantContain: []string{
				"-no ip domain-lookup",
			},
		},
		{
			name: "multi-line replacement across hunks",
			oldText: strings.Join([]string{
				"hostname rtr-01",
				"line 2",
				"line 3",
				"line 4",
				"line 5",
				"line 6",
				"line 7",
				"line 8",
				"line 9",
				"interface Gi0/0",
				" ip address 10.0.0.1 255.255.255.0",
				" shutdown",
				"",
			}, "\n"),
			newText: strings.Join([]string{
				"hostname rtr-02",
				"banner motd ^C",
				"line 2",
				"line 3",
				"line 4",
				"line 5",
				"line 6",
				"line 7",
				"line 8",
				"line 9",
				"interface Gi0/0",
				" ip address 10.0.0.2 255.255.255.0",
				" no shutdown",
				" description wan",
				"",
			}, "\n"),
			wantAdded:   5,
			wantRemoved: 3,
			wantContain: []string{
				"--- old.cfg",
				"+++ new.cfg",
				"@@ ",
				"-hostname rtr-01",
				"+hostname rtr-02",
				"+banner motd ^C",
				"- ip address 10.0.0.1 255.255.255.0",
				"- shutdown",
				"+ ip address 10.0.0.2 255.255.255.0",
				"+ no shutdown",
				"+ description wan",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := Compute("old.cfg", "new.cfg", tc.oldText, tc.newText)
			if res.Stats.Added != tc.wantAdded || res.Stats.Removed != tc.wantRemoved {
				t.Fatalf("stats = %+v, want Added=%d Removed=%d\nunified:\n%s",
					res.Stats, tc.wantAdded, tc.wantRemoved, res.Unified)
			}
			for _, sub := range tc.wantContain {
				if !strings.Contains(res.Unified, sub) {
					t.Errorf("unified diff missing %q:\n%s", sub, res.Unified)
				}
			}
		})
	}
}
