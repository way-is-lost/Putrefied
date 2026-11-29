package collector

import (
	"regexp"
	"strings"
)

const redactedPlaceholder = "[REDACTED]"

type iosBlockKind int

const (
	iosBlockNone iosBlockKind = iota
	iosBlockAAAServer
	iosBlockKeyChain
)

var (
	// IOS / EOS / FRR line patterns (RE2).
	reIOSEnableSecret       = regexp.MustCompile(`^(\s*enable\s+(?:secret|password))\s+\S.*$`)
	reIOSUsernameSecret     = regexp.MustCompile(`^(\s*username\s+\S+(?:\s+\S+)*?\s+(?:secret|password))\s+\S.*$`)
	reIOSSNMPCommunity      = regexp.MustCompile(`^(\s*snmp-server\s+community)\s+\S+(.*)$`)
	reIOSSNMPEnterpriseUser = regexp.MustCompile(`^\s*snmp-server\s+user\s+`)
	reIOSAAATopKey          = regexp.MustCompile(`^(\s*(?:tacacs-server|radius-server)(?:\s+.*?)?\s+key)\s+\S.*$`)
	reIOSKeyString          = regexp.MustCompile(`^(\s*key-string)\s+\S.*$`)
	reIOSKeyTyped           = regexp.MustCompile(`^(\s*key)\s+[0-9]\s+\S.*$`)
	reIOSKeyAny             = regexp.MustCompile(`^(\s*key)\s+\S.*$`)
	reIOSNeighborPassword   = regexp.MustCompile(`^(\s*neighbor\s+\S+\s+password)\s+\S.*$`)
	reIOSISAKMPKey          = regexp.MustCompile(`^(\s*crypto\s+isakmp\s+key)\s+(\S.*)$`)
	reIOSPreSharedKey       = regexp.MustCompile(`^(\s*pre-shared-key(?:\s+(?:local|remote))?)\s+\S.*$`)
	reIOSOSPFMD5Key         = regexp.MustCompile(`^(\s*ip\s+ospf\s+message-digest-key\s+\S+\s+md5)\s+\S.*$`)
	reIOSOSPFAuthKey        = regexp.MustCompile(`^(\s*ip\s+ospf\s+authentication-key)\s+\S.*$`)
	reIOSStandbyMD5KeyStr   = regexp.MustCompile(`^(\s*standby(?:\s+\d+)?\s+authentication\s+md5\s+key-string)\s+\S.*$`)
	reIOSStandbyMD5Chain    = regexp.MustCompile(`^\s*standby(?:\s+\d+)?\s+authentication\s+md5\s+key-chain\s+\S+`)
	reIOSStandbyText        = regexp.MustCompile(`^(\s*standby(?:\s+\d+)?\s+authentication\s+text)\s+\S.*$`)
	reIOSStandbyAuth        = regexp.MustCompile(`^(\s*standby(?:\s+\d+)?\s+authentication)\s+\S.*$`)
	reIOSBlockPassword      = regexp.MustCompile(`^(\s*(?:password|secret))\s+\S.*$`)

	// Juniper Junos flat `set ...` patterns (RE2).
	reJunosSNMPCommunity = regexp.MustCompile(`^(\s*set\s+snmp\s+community)\s+\S+(.*)$`)
	reJunosSecretAttr    = regexp.MustCompile(`^(\s*set\s+(?:.*\s)?(?:encrypted-password|authentication-key|authentication-password|privacy-key|privacy-password|secret|pre-shared-key|md5-key))\s+\S.*$`)

	// Nokia SR Linux patterns (RE2).
	reSRLinuxSecret = regexp.MustCompile(`^((?:.*\s)?(?:password|secret|key|community))\s+(\S.*)$`)
)

// RedactSecrets scrubs sensitive credential and key values from rawConfig for
// the given vendor using "[REDACTED]". It is strictly line-preserving: splitting
// the input and output on "\n" always yields the exact same number of lines at
// identical line indices so compliance citations and diff line numbers remain
// aligned.
func RedactSecrets(vendor, rawConfig string) string {
	lines := strings.Split(rawConfig, "\n")
	block := iosBlockNone

	for i, rawLine := range lines {
		hasCR := strings.HasSuffix(rawLine, "\r")
		line := strings.TrimSuffix(rawLine, "\r")

		switch vendor {
		case VendorCiscoIOS, VendorAristaEOS, VendorFRR:
			block = updateIOSBlock(line, block)
			line = redactIOSLikeLine(line, block)
		case VendorJuniperJunos:
			line = redactJunosLine(line)
		case VendorNokiaSRLinux:
			line = redactSRLinuxLine(line)
		}

		if hasCR {
			line += "\r"
		}
		lines[i] = line
	}

	return strings.Join(lines, "\n")
}

func updateIOSBlock(line string, current iosBlockKind) iosBlockKind {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "!") {
		return current
	}
	// Indented line stays within the active block.
	if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') {
		return current
	}
	switch {
	case strings.HasPrefix(trimmed, "tacacs server "),
		strings.HasPrefix(trimmed, "radius server "),
		strings.HasPrefix(trimmed, "tacacs-server "),
		strings.HasPrefix(trimmed, "radius-server "):
		return iosBlockAAAServer
	case strings.HasPrefix(trimmed, "key chain "):
		return iosBlockKeyChain
	default:
		return iosBlockNone
	}
}

func redactIOSLikeLine(line string, block iosBlockKind) string {
	switch {
	case reIOSEnableSecret.MatchString(line):
		return reIOSEnableSecret.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSUsernameSecret.MatchString(line):
		return reIOSUsernameSecret.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSSNMPCommunity.MatchString(line):
		return reIOSSNMPCommunity.ReplaceAllString(line, "${1} "+redactedPlaceholder+"${2}")
	case reIOSSNMPEnterpriseUser.MatchString(line):
		return redactSNMPUserLine(line)
	case reIOSAAATopKey.MatchString(line):
		return reIOSAAATopKey.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSKeyString.MatchString(line):
		return reIOSKeyString.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSKeyTyped.MatchString(line):
		return reIOSKeyTyped.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case block == iosBlockAAAServer && reIOSKeyAny.MatchString(line):
		return reIOSKeyAny.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSNeighborPassword.MatchString(line):
		return reIOSNeighborPassword.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSISAKMPKey.MatchString(line):
		return redactISAKMPKeyLine(line)
	case reIOSPreSharedKey.MatchString(line):
		return reIOSPreSharedKey.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSOSPFMD5Key.MatchString(line):
		return reIOSOSPFMD5Key.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSOSPFAuthKey.MatchString(line):
		return reIOSOSPFAuthKey.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSStandbyMD5KeyStr.MatchString(line):
		return reIOSStandbyMD5KeyStr.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSStandbyMD5Chain.MatchString(line):
		return line
	case reIOSStandbyText.MatchString(line):
		return reIOSStandbyText.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSStandbyAuth.MatchString(line):
		return reIOSStandbyAuth.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	case reIOSBlockPassword.MatchString(line):
		return reIOSBlockPassword.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	default:
		return line
	}
}

func redactSNMPUserLine(line string) string {
	wsLen := len(line) - len(strings.TrimLeft(line, " \t"))
	prefix := line[:wsLen]
	fields := strings.Fields(line[wsLen:])

	for i := 0; i < len(fields); i++ {
		switch fields[i] {
		case "auth":
			if i+1 < len(fields) {
				i++ // hash algorithm (md5, sha, sha256, etc.)
				if i+1 < len(fields) && fields[i+1] == "localizedkey" {
					i++
				}
				if i+1 < len(fields) {
					fields[i+1] = redactedPlaceholder
					i++
				}
			}
		case "priv":
			if i+1 < len(fields) {
				i++ // cipher (des, 3des, aes, aes128, etc.)
				if fields[i] == "aes" && i+1 < len(fields) &&
					(fields[i+1] == "128" || fields[i+1] == "192" || fields[i+1] == "256") {
					i++
				}
				if i+1 < len(fields) && fields[i+1] == "localizedkey" {
					i++
				}
				if i+1 < len(fields) {
					fields[i+1] = redactedPlaceholder
					i++
				}
			}
		}
	}

	return prefix + strings.Join(fields, " ")
}

func redactISAKMPKeyLine(line string) string {
	m := reIOSISAKMPKey.FindStringSubmatch(line)
	if len(m) != 3 {
		return line
	}
	head := m[1]
	rest := m[2]

	// Consume optional encryption-type prefix ("0" or "6") if followed by a key
	// token rather than an address/hostname keyword.
	fields := strings.Fields(rest)
	if len(fields) >= 2 && (fields[0] == "0" || fields[0] == "6") &&
		fields[1] != "address" && fields[1] != "hostname" && fields[1] != "no-xauth" {
		idx := strings.Index(rest, fields[1])
		afterKey := rest[idx+len(fields[1]):]
		return head + " " + redactedPlaceholder + afterKey
	}

	afterKey := rest[len(fields[0]):]
	return head + " " + redactedPlaceholder + afterKey
}

func redactJunosLine(line string) string {
	if reJunosSNMPCommunity.MatchString(line) {
		return reJunosSNMPCommunity.ReplaceAllString(line, "${1} "+redactedPlaceholder+"${2}")
	}
	if reJunosSecretAttr.MatchString(line) {
		return reJunosSecretAttr.ReplaceAllString(line, "${1} "+redactedPlaceholder)
	}
	return line
}

func redactSRLinuxLine(line string) string {
	m := reSRLinuxSecret.FindStringSubmatch(line)
	if len(m) != 3 {
		return line
	}
	val := strings.TrimSpace(m[2])
	if val == "{" || strings.HasPrefix(val, "{") {
		return line
	}
	return m[1] + " " + redactedPlaceholder
}
