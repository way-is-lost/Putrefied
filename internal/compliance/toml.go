package compliance

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

//go:embed seeds/starter_policies.toml
var starterPoliciesTOML []byte

// PolicyFile represents the top-level TOML structure for compliance policy import/export.
type PolicyFile struct {
	Rules []Rule `toml:"rules"`
}

// ParseTOML parses a TOML policy document and validates/compiles every rule via CompileRule.
func ParseTOML(data []byte) ([]Rule, error) {
	var pf PolicyFile
	md, err := toml.Decode(string(data), &pf)
	if err != nil {
		return nil, fmt.Errorf("decode compliance TOML: %w", err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("decode compliance TOML: unknown keys: %s", strings.Join(keys, ", "))
	}

	seenKeys := make(map[string]struct{}, len(pf.Rules))
	for _, r := range pf.Rules {
		if _, exists := seenKeys[r.RuleKey]; exists {
			return nil, fmt.Errorf("duplicate rule_key %q", r.RuleKey)
		}
		seenKeys[r.RuleKey] = struct{}{}

		if _, err := CompileRule(r); err != nil {
			return nil, err
		}
	}

	if pf.Rules == nil {
		return []Rule{}, nil
	}
	return pf.Rules, nil
}

// ExportTOML serializes compliance rules into TOML PolicyFile format.
func ExportTOML(rules []Rule) ([]byte, error) {
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(PolicyFile{Rules: rules}); err != nil {
		return nil, fmt.Errorf("encode compliance TOML: %w", err)
	}
	return buf.Bytes(), nil
}

// LoadStarterPolicies parses and validates the embedded starter compliance policies.
func LoadStarterPolicies() ([]Rule, error) {
	return ParseTOML(starterPoliciesTOML)
}
