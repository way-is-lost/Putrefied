package crypto

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

// KEKSize is the exact required byte length for an AES-256 key-encryption key.
const KEKSize = 32

// LoadKEK loads a 32-byte key-encryption key from filePath (if non-empty) or
// from hexOrRaw as a 64-character hex string.
//
// When filePath is provided, the file may contain either exact 32 raw bytes or
// a whitespace-trimmed 64-character hex string. Any missing input or length
// mismatch returns a descriptive error without exposing key material.
func LoadKEK(hexOrRaw string, filePath string) ([]byte, error) {
	if filePath != "" {
		raw, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("read KEK file %q: %w", filePath, err)
		}
		if len(raw) == KEKSize {
			kek := make([]byte, KEKSize)
			copy(kek, raw)
			clear(raw)
			return kek, nil
		}
		kek, err := decodeHexKEK(string(raw), "KEK file")
		clear(raw)
		return kek, err
	}

	return decodeHexKEK(hexOrRaw, "KEK")
}

func decodeHexKEK(raw string, source string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%s is missing: expected 32-byte (64-hex-char) key", source)
	}
	decoded, err := hex.DecodeString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%s must be valid hex: %w", source, err)
	}
	if len(decoded) != KEKSize {
		clear(decoded)
		return nil, fmt.Errorf("%s has invalid length: got %d bytes, want %d bytes", source, len(decoded), KEKSize)
	}
	return decoded, nil
}
