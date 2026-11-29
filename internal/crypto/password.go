package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argon2Memory  uint32 = 65536
	argon2Time    uint32 = 3
	argon2Threads uint8  = 2
	argon2KeyLen  uint32 = 32
	argon2SaltLen        = 16

	sessionTokenBytes = 32
)

// HashPassword hashes password using Argon2id (m=65536, t=3, p=2, keyLen=32,
// saltLen=16) and encodes the result in standard PHC string format.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argon2SaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}

	hash := argon2.IDKey([]byte(password), salt, argon2Time, argon2Memory, argon2Threads, argon2KeyLen)
	defer clear(hash)

	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argon2Memory,
		argon2Time,
		argon2Threads,
		b64Salt,
		b64Hash,
	), nil
}

// VerifyPassword verifies password against a PHC-formatted Argon2id hash using
// constant-time comparison.
func VerifyPassword(password, encodedHash string) (bool, error) {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errors.New("malformed argon2id hash")
	}

	vStr, ok := strings.CutPrefix(parts[2], "v=")
	if !ok {
		return false, errors.New("malformed argon2id version")
	}
	version, err := strconv.Atoi(vStr)
	if err != nil || version != argon2.Version {
		return false, errors.New("unsupported or malformed argon2id version")
	}

	memory, iterations, threads, err := parseArgon2Params(parts[3])
	if err != nil {
		return false, err
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errors.New("malformed argon2id salt")
	}

	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expectedHash) == 0 || len(expectedHash) > 128 {
		return false, errors.New("malformed argon2id digest")
	}

	keyLen := uint32(len(expectedHash)) //nolint:gosec // Bounded by len(expectedHash) <= 128 above.
	actualHash := argon2.IDKey([]byte(password), salt, iterations, memory, threads, keyLen)
	defer clear(actualHash)

	return subtle.ConstantTimeCompare(actualHash, expectedHash) == 1, nil
}

func parseArgon2Params(raw string) (memory uint32, iterations uint32, threads uint8, err error) {
	fields := strings.Split(raw, ",")
	if len(fields) != 3 {
		return 0, 0, 0, errors.New("malformed argon2id parameters")
	}

	mStr, ok := strings.CutPrefix(fields[0], "m=")
	if !ok {
		return 0, 0, 0, errors.New("malformed argon2id memory parameter")
	}
	tStr, ok := strings.CutPrefix(fields[1], "t=")
	if !ok {
		return 0, 0, 0, errors.New("malformed argon2id time parameter")
	}
	pStr, ok := strings.CutPrefix(fields[2], "p=")
	if !ok {
		return 0, 0, 0, errors.New("malformed argon2id parallelism parameter")
	}

	mVal, err := strconv.ParseUint(mStr, 10, 32)
	if err != nil || mVal == 0 {
		return 0, 0, 0, errors.New("invalid argon2id memory value")
	}
	tVal, err := strconv.ParseUint(tStr, 10, 32)
	if err != nil || tVal == 0 {
		return 0, 0, 0, errors.New("invalid argon2id time value")
	}
	pVal, err := strconv.ParseUint(pStr, 10, 8)
	if err != nil || pVal == 0 {
		return 0, 0, 0, errors.New("invalid argon2id parallelism value")
	}

	return uint32(mVal), uint32(tVal), uint8(pVal), nil
}

// GenerateSessionToken creates a random 32-byte base64url session token and its
// SHA-256 digest for server-side storage.
func GenerateSessionToken() (rawToken string, tokenHash []byte, err error) {
	buf := make([]byte, sessionTokenBytes)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", nil, fmt.Errorf("generate session token: %w", err)
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	clear(buf)
	return rawToken, HashSessionToken(rawToken), nil
}

// HashSessionToken returns the SHA-256 digest of a raw session token.
func HashSessionToken(rawToken string) []byte {
	sum := sha256.Sum256([]byte(rawToken))
	return sum[:]
}
