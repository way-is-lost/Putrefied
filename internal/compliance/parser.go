package compliance

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// IndexedLine represents a single configuration line with its 1-based line number
// from the untouched raw configuration text.
type IndexedLine struct {
	Number int
	Text   string
}

// Section represents a top-level configuration block (header plus indented child lines,
// or a banner block) in indentation-structured configs such as Cisco IOS, Arista EOS, and FRR.
type Section struct {
	Header    string
	StartLine int
	EndLine   int
	Lines     []IndexedLine
}

// RawBlock returns the section's lines joined with LF line endings.
func (s Section) RawBlock() string {
	if len(s.Lines) == 0 {
		return ""
	}
	parts := make([]string, len(s.Lines))
	for i, l := range s.Lines {
		parts[i] = l.Text
	}
	return strings.Join(parts, "\n")
}

// ParseSections parses indentation-structured configs (cisco_ios, arista_eos, frr) into
// top-level sections while preserving exact 1-based line numbers from rawConfig.
func ParseSections(rawConfig string) []Section {
	if rawConfig == "" {
		return nil
	}

	rawLines := strings.Split(rawConfig, "\n")
	var sections []Section
	var current *Section
	bannerDelim := ""

	closeCurrent := func() {
		if current != nil {
			sections = append(sections, *current)
			current = nil
		}
	}

	for idx, rawLine := range rawLines {
		lineNum := idx + 1
		line := strings.TrimSuffix(rawLine, "\r")

		if bannerDelim != "" {
			current.Lines = append(current.Lines, IndexedLine{Number: lineNum, Text: line})
			current.EndLine = lineNum
			if strings.Contains(line, bannerDelim) {
				bannerDelim = ""
				closeCurrent()
			}
			continue
		}

		// Empty/whitespace-only lines and top-level "!" comments close the current section.
		if strings.TrimSpace(line) == "" {
			closeCurrent()
			continue
		}
		if strings.HasPrefix(line, "!") {
			closeCurrent()
			continue
		}

		// Indented lines belong to the currently open section.
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if current != nil {
				current.Lines = append(current.Lines, IndexedLine{Number: lineNum, Text: line})
				current.EndLine = lineNum
			}
			continue
		}

		// Column-0 non-comment line starts a new section.
		closeCurrent()
		header := strings.TrimRight(line, " \t")
		current = &Section{
			Header:    header,
			StartLine: lineNum,
			EndLine:   lineNum,
			Lines:     []IndexedLine{{Number: lineNum, Text: line}},
		}

		if delim, closedOnSameLine, isBanner := parseBannerDirective(line); isBanner {
			if closedOnSameLine {
				closeCurrent()
			} else {
				bannerDelim = delim
			}
		}
	}

	closeCurrent()
	return sections
}

// parseBannerDirective detects `banner <type> <delim> ...` lines and extracts the delimiter
// and whether the closing delimiter appears on the same line.
func parseBannerDirective(line string) (delim string, closedOnSameLine bool, ok bool) {
	if !strings.HasPrefix(line, "banner") {
		return "", false, false
	}
	rest := line[len("banner"):]
	if rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
		return "", false, false
	}
	rest = strings.TrimLeft(rest, " \t")

	// Skip banner type token (e.g. motd, login, exec, incoming).
	typeEnd := strings.IndexAny(rest, " \t")
	if typeEnd <= 0 {
		return "", false, false
	}
	rest = strings.TrimLeft(rest[typeEnd:], " \t")
	if rest == "" {
		return "", false, false
	}

	// Common Cisco IOS / Arista EOS control-C delimiter written literally as "^C" (or "^X").
	if strings.HasPrefix(rest, "^") && len(rest) >= 2 {
		r, _ := utf8.DecodeRuneInString(rest[1:])
		if r != utf8.RuneError && !unicode.IsSpace(r) {
			delim = rest[:1+utf8.RuneLen(r)]
		}
	}
	if delim == "" {
		_, size := utf8.DecodeRuneInString(rest)
		if size <= 0 {
			return "", false, false
		}
		delim = rest[:size]
	}

	after := rest[len(delim):]
	return delim, strings.Contains(after, delim), true
}

func splitIndexedLines(rawConfig string) ([]IndexedLine, string) {
	if rawConfig == "" {
		return nil, ""
	}
	rawLines := strings.Split(rawConfig, "\n")
	indexed := make([]IndexedLine, len(rawLines))
	normLines := make([]string, len(rawLines))
	for i, rawLine := range rawLines {
		line := strings.TrimSuffix(rawLine, "\r")
		indexed[i] = IndexedLine{Number: i + 1, Text: line}
		normLines[i] = line
	}
	return indexed, strings.Join(normLines, "\n")
}
