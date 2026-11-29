package compliance

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const (
	// MatchTypeMustContain requires the pattern to match.
	MatchTypeMustContain = "must_contain"
	// MatchTypeMustNotContain requires the pattern not to match.
	MatchTypeMustNotContain = "must_not_contain"

	// StatusCompliant indicates all evaluated rules passed.
	StatusCompliant = "compliant"
	// StatusNonCompliant indicates one or more evaluated rules failed.
	StatusNonCompliant = "non_compliant"
)

var validSeverities = map[string]struct{}{
	"critical": {},
	"high":     {},
	"medium":   {},
	"low":      {},
	"info":     {},
}

// Rule defines a compliance policy rule evaluated against device configurations.
type Rule struct {
	RuleKey             string   `toml:"rule_key" json:"rule_key"`
	Name                string   `toml:"name" json:"name"`
	Description         string   `toml:"description" json:"description"`
	Severity            string   `toml:"severity" json:"severity"`
	Vendors             []string `toml:"vendors" json:"vendors"`
	SectionRegex        string   `toml:"section_regex,omitempty" json:"section_regex,omitempty"`
	RequireSectionMatch bool     `toml:"require_section_match,omitempty" json:"require_section_match"`
	MatchType           string   `toml:"match_type" json:"match_type"`
	Pattern             string   `toml:"pattern" json:"pattern"`
	Enabled             bool     `toml:"enabled" json:"enabled"`
}

// CompiledRule holds a validated Rule and its compiled linear-time RE2 regular expressions.
type CompiledRule struct {
	Rule      Rule
	PatternRe *regexp.Regexp
	SectionRe *regexp.Regexp
}

// Citation identifies the section, 1-based line number, excerpt, and reason for a failure.
type Citation struct {
	SectionHeader string `json:"section_header,omitempty"`
	LineNumber    int    `json:"line_number,omitempty"`
	Excerpt       string `json:"excerpt,omitempty"`
	Reason        string `json:"reason"`
}

// EvalResult captures the evaluation result of a single enabled rule against a config.
type EvalResult struct {
	RuleKey   string     `json:"rule_key"`
	RuleName  string     `json:"rule_name"`
	Severity  string     `json:"severity"`
	Passed    bool       `json:"passed"`
	Citations []Citation `json:"citations"`
}

// CompileRule validates rule metadata and compiles its regular expressions using Go's RE2 engine.
func CompileRule(r Rule) (*CompiledRule, error) {
	if strings.TrimSpace(r.RuleKey) == "" {
		return nil, fmt.Errorf("rule_key must not be empty")
	}
	if strings.TrimSpace(r.Name) == "" {
		return nil, fmt.Errorf("rule %q: name must not be empty", r.RuleKey)
	}
	if _, ok := validSeverities[r.Severity]; !ok {
		return nil, fmt.Errorf("rule %q: invalid severity %q", r.RuleKey, r.Severity)
	}
	if r.MatchType != MatchTypeMustContain && r.MatchType != MatchTypeMustNotContain {
		return nil, fmt.Errorf("rule %q: invalid match_type %q", r.RuleKey, r.MatchType)
	}
	if len(r.Vendors) == 0 {
		return nil, fmt.Errorf("rule %q: vendors must not be empty", r.RuleKey)
	}
	for _, v := range r.Vendors {
		if strings.TrimSpace(v) == "" {
			return nil, fmt.Errorf("rule %q: vendors must not contain empty entries", r.RuleKey)
		}
	}
	if r.Pattern == "" {
		return nil, fmt.Errorf("rule %q: pattern must not be empty", r.RuleKey)
	}

	patternRe, err := regexp.Compile(r.Pattern)
	if err != nil {
		return nil, fmt.Errorf("rule %q: invalid pattern regex: %w", r.RuleKey, err)
	}

	var sectionRe *regexp.Regexp
	if r.SectionRegex != "" {
		sectionRe, err = regexp.Compile(r.SectionRegex)
		if err != nil {
			return nil, fmt.Errorf("rule %q: invalid section_regex: %w", r.RuleKey, err)
		}
	}

	return &CompiledRule{
		Rule:      r,
		PatternRe: patternRe,
		SectionRe: sectionRe,
	}, nil
}

// Evaluate runs all enabled rules targeting vendor against rawConfig in a pure, stateless pass.
func Evaluate(vendor, rawConfig string, rules []Rule) ([]EvalResult, error) {
	var compiled []*CompiledRule
	for _, r := range rules {
		if !r.Enabled || !targetsVendor(r.Vendors, vendor) {
			continue
		}
		cr, err := CompileRule(r)
		if err != nil {
			return nil, err
		}
		compiled = append(compiled, cr)
	}
	return EvaluateCompiled(vendor, rawConfig, compiled), nil
}

// EvaluateCompiled runs pre-compiled rules targeting vendor against rawConfig.
func EvaluateCompiled(vendor, rawConfig string, compiled []*CompiledRule) []EvalResult {
	indexedLines, normalizedText := splitIndexedLines(rawConfig)
	var sections []Section
	sectionsParsed := false
	getSections := func() []Section {
		if !sectionsParsed {
			sections = ParseSections(rawConfig)
			sectionsParsed = true
		}
		return sections
	}

	results := make([]EvalResult, 0, len(compiled))
	isJunos := strings.EqualFold(strings.TrimSpace(vendor), "juniper_junos")

	for _, cr := range compiled {
		if !cr.Rule.Enabled || !targetsVendor(cr.Rule.Vendors, vendor) {
			continue
		}

		res := EvalResult{
			RuleKey:   cr.Rule.RuleKey,
			RuleName:  cr.Rule.Name,
			Severity:  cr.Rule.Severity,
			Passed:    true,
			Citations: []Citation{},
		}

		if cr.SectionRe == nil {
			evalWholeFile(cr, indexedLines, normalizedText, &res)
		} else if isJunos {
			evalJunosLineFilter(cr, indexedLines, &res)
		} else {
			evalSectionAware(cr, getSections(), &res)
		}

		res.Passed = len(res.Citations) == 0
		results = append(results, res)
	}

	return results
}

// OverallStatus returns "compliant" if every evaluation result passed (including when empty),
// or "non_compliant" if any rule failed.
func OverallStatus(results []EvalResult) string {
	for _, r := range results {
		if !r.Passed {
			return StatusNonCompliant
		}
	}
	return StatusCompliant
}

func targetsVendor(vendors []string, vendor string) bool {
	target := strings.TrimSpace(vendor)
	for _, v := range vendors {
		if strings.EqualFold(strings.TrimSpace(v), target) {
			return true
		}
	}
	return false
}

func evalWholeFile(cr *CompiledRule, lines []IndexedLine, normalizedText string, res *EvalResult) {
	if cr.Rule.MatchType == MatchTypeMustContain {
		if !cr.PatternRe.MatchString(normalizedText) {
			res.Citations = append(res.Citations, Citation{
				LineNumber: 1,
				Reason:     "required pattern not found",
			})
		}
		return
	}

	// must_not_contain: cite every matching 1-based line number and trimmed excerpt.
	locs := cr.PatternRe.FindAllStringIndex(normalizedText, -1)
	if len(locs) == 0 {
		return
	}
	res.Citations = citationsFromTextMatches(lines, normalizedText, locs, "", "forbidden pattern matched")
}

func evalSectionAware(cr *CompiledRule, sections []Section, res *EvalResult) {
	var matching []Section
	for _, sec := range sections {
		if cr.SectionRe.MatchString(sec.Header) {
			matching = append(matching, sec)
		}
	}

	if len(matching) == 0 {
		if cr.Rule.RequireSectionMatch {
			res.Citations = append(res.Citations, Citation{
				LineNumber: 1,
				Reason:     "no matching configuration section found",
			})
		}
		return
	}

	for _, sec := range matching {
		block := sec.RawBlock()
		if cr.Rule.MatchType == MatchTypeMustContain {
			if !cr.PatternRe.MatchString(block) {
				res.Citations = append(res.Citations, Citation{
					SectionHeader: sec.Header,
					LineNumber:    sec.StartLine,
					Excerpt:       sec.Header,
					Reason:        "missing required configuration in section",
				})
			}
			continue
		}

		// must_not_contain inside each matching section.
		locs := cr.PatternRe.FindAllStringIndex(block, -1)
		if len(locs) == 0 {
			continue
		}
		secCitations := citationsFromTextMatches(sec.Lines, block, locs, sec.Header, "forbidden pattern matched in section")
		res.Citations = append(res.Citations, secCitations...)
	}
}

func evalJunosLineFilter(cr *CompiledRule, lines []IndexedLine, res *EvalResult) {
	var matching []IndexedLine
	for _, l := range lines {
		if cr.SectionRe.MatchString(l.Text) {
			matching = append(matching, l)
		}
	}

	if len(matching) == 0 {
		if cr.Rule.RequireSectionMatch {
			res.Citations = append(res.Citations, Citation{
				LineNumber: 1,
				Reason:     "no matching configuration section found",
			})
		}
		return
	}

	if cr.Rule.MatchType == MatchTypeMustContain {
		parts := make([]string, len(matching))
		for i, l := range matching {
			parts[i] = l.Text
		}
		if !cr.PatternRe.MatchString(strings.Join(parts, "\n")) {
			first := matching[0]
			res.Citations = append(res.Citations, Citation{
				SectionHeader: strings.TrimSpace(first.Text),
				LineNumber:    first.Number,
				Excerpt:       strings.TrimSpace(first.Text),
				Reason:        "missing required configuration in section",
			})
		}
		return
	}

	for _, l := range matching {
		if cr.PatternRe.MatchString(l.Text) {
			trimmed := strings.TrimSpace(l.Text)
			res.Citations = append(res.Citations, Citation{
				SectionHeader: trimmed,
				LineNumber:    l.Number,
				Excerpt:       trimmed,
				Reason:        "forbidden pattern matched in section",
			})
		}
	}
}

func citationsFromTextMatches(lines []IndexedLine, text string, locs [][]int, sectionHeader, reason string) []Citation {
	if len(lines) == 0 || len(locs) == 0 {
		return nil
	}

	// Build byte start offsets for each line in text (joined by "\n").
	starts := make([]int, len(lines))
	offset := 0
	for i, l := range lines {
		starts[i] = offset
		offset += len(l.Text) + 1 // +1 for "\n"
	}

	seen := make(map[int]struct{})
	var citations []Citation

	for _, loc := range locs {
		start, end := loc[0], loc[1]
		// If a regex matched starting on a newline boundary and extends further, advance past '\n'.
		if end > start && start < len(text) && text[start] == '\n' {
			start++
		}
		if end > start && end-1 < len(text) && text[end-1] == '\n' {
			end--
		}

		startIdx := lineIndexAtOffset(starts, start)
		endIdx := startIdx
		if end > start {
			endIdx = lineIndexAtOffset(starts, end-1)
		}

		for i := startIdx; i <= endIdx; i++ {
			line := lines[i]
			if _, ok := seen[line.Number]; ok {
				continue
			}
			seen[line.Number] = struct{}{}
			citations = append(citations, Citation{
				SectionHeader: sectionHeader,
				LineNumber:    line.Number,
				Excerpt:       strings.TrimSpace(line.Text),
				Reason:        reason,
			})
		}
	}

	return citations
}

func lineIndexAtOffset(starts []int, offset int) int {
	idx := sort.Search(len(starts), func(i int) bool {
		return starts[i] > offset
	}) - 1
	if idx < 0 {
		return 0
	}
	if idx >= len(starts) {
		return len(starts) - 1
	}
	return idx
}
