package collector

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

var ciscoCurrentConfigRe = regexp.MustCompile(`^Current configuration\s*:\s*\d+\s+bytes$`)

// Normalize returns an in-memory canonical representation of rawConfig for the
// given vendor by normalizing line endings, trimming trailing whitespace per
// line, stripping vendor-specific volatile lines, and dropping trailing empty
// lines. The normalized output is intended solely for hashing/deduplication
// and is never persisted to the database.
func Normalize(vendor, rawConfig string) string {
	s := strings.ReplaceAll(rawConfig, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if isVolatileLine(vendor, line) {
			continue
		}
		out = append(out, line)
	}

	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}

	return strings.Join(out, "\n")
}

// HashNormalized computes the 64-character lowercase hex SHA-256 digest of
// Normalize(vendor, rawConfig).
func HashNormalized(vendor, rawConfig string) string {
	sum := sha256.Sum256([]byte(Normalize(vendor, rawConfig)))
	return hex.EncodeToString(sum[:])
}

func isVolatileLine(vendor, line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}

	switch vendor {
	case VendorCiscoIOS:
		return strings.HasPrefix(trimmed, "! Last configuration change") ||
			strings.HasPrefix(trimmed, "! NVRAM config last updated") ||
			strings.HasPrefix(trimmed, "! No configuration change since last restart") ||
			strings.HasPrefix(trimmed, "ntp clock-period") ||
			ciscoCurrentConfigRe.MatchString(trimmed) ||
			strings.HasPrefix(trimmed, "Building configuration...") ||
			strings.HasPrefix(trimmed, "!Time:")
	case VendorAristaEOS:
		return strings.HasPrefix(trimmed, "! Time:") ||
			strings.HasPrefix(trimmed, "! Command: show running-config") ||
			strings.HasPrefix(trimmed, "! device:")
	case VendorJuniperJunos:
		return strings.HasPrefix(trimmed, "# Last commit:") ||
			strings.HasPrefix(trimmed, "## Last changed:")
	case VendorNokiaSRLinux, VendorFRR:
		return strings.HasPrefix(trimmed, "Building configuration...") ||
			strings.HasPrefix(trimmed, "Current configuration:") ||
			strings.HasPrefix(trimmed, "! Last configuration change") ||
			strings.HasPrefix(trimmed, "# Last commit:") ||
			strings.HasPrefix(trimmed, "! Time:") ||
			strings.HasPrefix(trimmed, "!Time:") ||
			strings.HasPrefix(trimmed, "# Time:") ||
			strings.HasPrefix(trimmed, "#Time:")
	default:
		return false
	}
}
