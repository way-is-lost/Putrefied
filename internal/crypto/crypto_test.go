package crypto

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func TestLoadKEK(t *testing.T) {
	t.Parallel()

	rawKEK := bytes.Repeat([]byte{0xab}, KEKSize)
	hexKEK := hex.EncodeToString(rawKEK)

	t.Run("valid 64-hex string", func(t *testing.T) {
		t.Parallel()
		got, err := LoadKEK("  "+hexKEK+"\n", "")
		if err != nil {
			t.Fatalf("LoadKEK returned error: %v", err)
		}
		if !bytes.Equal(got, rawKEK) {
			t.Fatalf("KEK mismatch: got %x, want %x", got, rawKEK)
		}
	})

	t.Run("raw 32-byte file including trailing newline byte", func(t *testing.T) {
		t.Parallel()
		keyWithNewline := make([]byte, KEKSize)
		copy(keyWithNewline, rawKEK)
		keyWithNewline[KEKSize-1] = '\n'

		path := filepath.Join(t.TempDir(), "kek.bin")
		if err := os.WriteFile(path, keyWithNewline, 0o600); err != nil {
			t.Fatalf("write raw kek file: %v", err)
		}
		got, err := LoadKEK("", path)
		if err != nil {
			t.Fatalf("LoadKEK returned error: %v", err)
		}
		if !bytes.Equal(got, keyWithNewline) {
			t.Fatalf("KEK mismatch")
		}
	})

	t.Run("hex file with whitespace", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "kek.hex")
		if err := os.WriteFile(path, []byte(hexKEK+"\r\n"), 0o600); err != nil {
			t.Fatalf("write hex kek file: %v", err)
		}
		got, err := LoadKEK("", path)
		if err != nil {
			t.Fatalf("LoadKEK returned error: %v", err)
		}
		if !bytes.Equal(got, rawKEK) {
			t.Fatalf("KEK mismatch")
		}
	})

	t.Run("file takes precedence over hex string", func(t *testing.T) {
		t.Parallel()
		fileKey := bytes.Repeat([]byte{0x11}, KEKSize)
		path := filepath.Join(t.TempDir(), "kek.bin")
		if err := os.WriteFile(path, fileKey, 0o600); err != nil {
			t.Fatalf("write kek file: %v", err)
		}
		got, err := LoadKEK(hexKEK, path)
		if err != nil {
			t.Fatalf("LoadKEK returned error: %v", err)
		}
		if !bytes.Equal(got, fileKey) {
			t.Fatalf("expected file KEK to take precedence")
		}
	})

	t.Run("rejects missing and wrong lengths without leaking key", func(t *testing.T) {
		t.Parallel()
		shortHex := hex.EncodeToString(bytes.Repeat([]byte{0xcd}, KEKSize-1))
		longHex := hex.EncodeToString(bytes.Repeat([]byte{0xcd}, KEKSize+1))

		cases := []struct {
			name     string
			hex      string
			fileData []byte
			useFile  bool
			badPath  string
		}{
			{name: "empty", hex: ""},
			{name: "whitespace only", hex: "   \n"},
			{name: "invalid hex", hex: strings.Repeat("z", 64)},
			{name: "31-byte hex", hex: shortHex},
			{name: "33-byte hex", hex: longHex},
			{name: "31-byte raw file", fileData: bytes.Repeat([]byte{0x22}, KEKSize-1), useFile: true},
			{name: "33-byte raw file", fileData: bytes.Repeat([]byte{0x22}, KEKSize+1), useFile: true},
			{name: "missing file", badPath: filepath.Join(t.TempDir(), "does-not-exist")},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				path := tc.badPath
				if tc.useFile {
					path = filepath.Join(t.TempDir(), "bad.key")
					if err := os.WriteFile(path, tc.fileData, 0o600); err != nil {
						t.Fatalf("write bad kek file: %v", err)
					}
				}
				_, err := LoadKEK(tc.hex, path)
				if err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
				if tc.hex != "" && strings.Contains(err.Error(), tc.hex) {
					t.Fatalf("error leaked hex input")
				}
			})
		}
	})
}

func TestWrapAndUnwrapDEK(t *testing.T) {
	t.Parallel()

	kek := bytes.Repeat([]byte{0x01}, KEKSize)
	otherKEK := bytes.Repeat([]byte{0x02}, KEKSize)
	dek, err := GenerateDEK()
	if err != nil {
		t.Fatalf("GenerateDEK: %v", err)
	}
	if len(dek) != DEKSize {
		t.Fatalf("unexpected DEK length %d", len(dek))
	}

	wrapped, err := WrapDEK(kek, dek)
	if err != nil {
		t.Fatalf("WrapDEK: %v", err)
	}
	if len(wrapped) != NonceSize+DEKSize+16 {
		t.Fatalf("unexpected wrapped length %d", len(wrapped))
	}

	unwrapped, err := UnwrapDEK(kek, wrapped)
	if err != nil {
		t.Fatalf("UnwrapDEK: %v", err)
	}
	if !bytes.Equal(unwrapped, dek) {
		t.Fatalf("unwrapped DEK mismatch")
	}

	if _, err := UnwrapDEK(otherKEK, wrapped); err == nil {
		t.Fatalf("expected UnwrapDEK to fail with wrong KEK")
	}

	tampered := append([]byte(nil), wrapped...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := UnwrapDEK(kek, tampered); err == nil {
		t.Fatalf("expected UnwrapDEK to fail on tampered blob")
	}

	if _, err := WrapDEK([]byte("short"), dek); err == nil {
		t.Fatalf("expected WrapDEK to reject short KEK")
	}
	if _, err := WrapDEK(kek, []byte("short")); err == nil {
		t.Fatalf("expected WrapDEK to reject short DEK")
	}
	if _, err := UnwrapDEK(kek, wrapped[:NonceSize+15]); err == nil {
		t.Fatalf("expected UnwrapDEK to reject short blob")
	}
}

func TestKeyRingEncryptDecryptRotationAndAAD(t *testing.T) {
	t.Parallel()

	kek := bytes.Repeat([]byte{0x42}, KEKSize)
	dek1, err := GenerateDEK()
	if err != nil {
		t.Fatalf("GenerateDEK v1: %v", err)
	}
	wrapped1, err := WrapDEK(kek, dek1)
	if err != nil {
		t.Fatalf("WrapDEK v1: %v", err)
	}

	kr, err := NewKeyRing(kek, map[int][]byte{1: wrapped1}, 1)
	if err != nil {
		t.Fatalf("NewKeyRing: %v", err)
	}
	if kr.ActiveVersion() != 1 {
		t.Fatalf("ActiveVersion = %d, want 1", kr.ActiveVersion())
	}

	credID := uuid.New()
	deviceID := uuid.New()
	snapID := uuid.New()

	credAAD := CredentialAAD(credID, "password", 1)
	plaintext := []byte("super-secret-device-password")

	ver, blob, err := kr.Encrypt(credAAD, plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if ver != 1 {
		t.Fatalf("Encrypt keyVersion = %d, want 1", ver)
	}

	got, err := kr.Decrypt(ver, credAAD, blob)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("Decrypt mismatch: got %q, want %q", got, plaintext)
	}

	// Nonce uniqueness over 1000 encryptions.
	seenNonces := make(map[string]struct{}, 1000)
	for i := 0; i < 1000; i++ {
		_, b, err := kr.Encrypt(credAAD, plaintext)
		if err != nil {
			t.Fatalf("Encrypt[%d]: %v", i, err)
		}
		nonce := string(b[:NonceSize])
		if _, dup := seenNonces[nonce]; dup {
			t.Fatalf("duplicate nonce detected at iteration %d", i)
		}
		seenNonces[nonce] = struct{}{}
	}

	// AAD tamper rejection for CredentialAAD.
	badCredAADs := [][]byte{
		CredentialAAD(uuid.New(), "password", 1),
		CredentialAAD(credID, "enable_secret", 1),
		CredentialAAD(credID, "password", 2),
		nil,
	}
	for i, badAAD := range badCredAADs {
		if _, err := kr.Decrypt(ver, badAAD, blob); err == nil {
			t.Fatalf("expected CredentialAAD tamper #%d to fail", i)
		}
	}

	// SnapshotAAD round-trip and tamper rejection.
	snapAAD := SnapshotAAD(deviceID, snapID, CodecZstd, 1)
	snapVer, snapBlob, err := kr.Encrypt(snapAAD, []byte("hostname router-1\n"))
	if err != nil {
		t.Fatalf("Encrypt snapshot: %v", err)
	}
	if _, err := kr.Decrypt(snapVer, snapAAD, snapBlob); err != nil {
		t.Fatalf("Decrypt snapshot: %v", err)
	}
	badSnapAADs := [][]byte{
		SnapshotAAD(uuid.New(), snapID, CodecZstd, 1),
		SnapshotAAD(deviceID, uuid.New(), CodecZstd, 1),
		SnapshotAAD(deviceID, snapID, CodecGzip, 1),
		SnapshotAAD(deviceID, snapID, CodecZstd, 2),
	}
	for i, badAAD := range badSnapAADs {
		if _, err := kr.Decrypt(snapVer, badAAD, snapBlob); err == nil {
			t.Fatalf("expected SnapshotAAD tamper #%d to fail", i)
		}
	}

	// Ciphertext bit-flip rejection across nonce, ciphertext, and tag.
	for pos := range blob {
		flipped := append([]byte(nil), blob...)
		flipped[pos] ^= 0x01
		if _, err := kr.Decrypt(ver, credAAD, flipped); err == nil {
			t.Fatalf("expected bit flip at byte %d to fail decryption", pos)
		}
	}

	// Truncated blob rejection.
	if _, err := kr.Decrypt(ver, credAAD, blob[:NonceSize+15]); err == nil {
		t.Fatalf("expected truncated blob to fail")
	}

	// Key rotation: add v2 as active, new encrypts use v2 while v1 still decrypts.
	dek2, err := GenerateDEK()
	if err != nil {
		t.Fatalf("GenerateDEK v2: %v", err)
	}
	if err := kr.AddKey(2, dek2, true); err != nil {
		t.Fatalf("AddKey v2: %v", err)
	}
	if kr.ActiveVersion() != 2 {
		t.Fatalf("ActiveVersion = %d, want 2", kr.ActiveVersion())
	}

	v2AAD := CredentialAAD(credID, "password", 2)
	ver2, blob2, err := kr.Encrypt(v2AAD, []byte("rotated-secret"))
	if err != nil {
		t.Fatalf("Encrypt v2: %v", err)
	}
	if ver2 != 2 {
		t.Fatalf("Encrypt after rotation keyVersion = %d, want 2", ver2)
	}

	gotV1, err := kr.Decrypt(1, credAAD, blob)
	if err != nil || !bytes.Equal(gotV1, plaintext) {
		t.Fatalf("Decrypt historical v1 after rotation failed: got=%q err=%v", gotV1, err)
	}
	gotV2, err := kr.Decrypt(2, v2AAD, blob2)
	if err != nil || string(gotV2) != "rotated-secret" {
		t.Fatalf("Decrypt v2 failed: got=%q err=%v", gotV2, err)
	}

	// Add historical key without switching active version.
	dek3, err := GenerateDEK()
	if err != nil {
		t.Fatalf("GenerateDEK v3: %v", err)
	}
	if err := kr.AddKey(3, dek3, false); err != nil {
		t.Fatalf("AddKey v3: %v", err)
	}
	if kr.ActiveVersion() != 2 {
		t.Fatalf("ActiveVersion changed unexpectedly to %d", kr.ActiveVersion())
	}
}

func TestKeyRingConcurrentAccess(t *testing.T) {
	t.Parallel()

	kek := bytes.Repeat([]byte{0x99}, KEKSize)
	dek1, err := GenerateDEK()
	if err != nil {
		t.Fatalf("GenerateDEK: %v", err)
	}
	wrapped1, err := WrapDEK(kek, dek1)
	if err != nil {
		t.Fatalf("WrapDEK: %v", err)
	}
	kr, err := NewKeyRing(kek, map[int][]byte{1: wrapped1}, 1)
	if err != nil {
		t.Fatalf("NewKeyRing: %v", err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			aad := []byte("concurrent-aad")
			msg := []byte("concurrent-secret")
			for i := 0; i < 50; i++ {
				ver, blob, err := kr.Encrypt(aad, msg)
				if err != nil {
					t.Errorf("goroutine %d Encrypt: %v", id, err)
					return
				}
				out, err := kr.Decrypt(ver, aad, blob)
				if err != nil {
					t.Errorf("goroutine %d Decrypt: %v", id, err)
					return
				}
				if !bytes.Equal(out, msg) {
					t.Errorf("goroutine %d mismatch", id)
					return
				}
			}
		}(g)
	}

	dek2, err := GenerateDEK()
	if err != nil {
		t.Fatalf("GenerateDEK v2: %v", err)
	}
	if err := kr.AddKey(2, dek2, true); err != nil {
		t.Fatalf("AddKey v2: %v", err)
	}
	wg.Wait()
}

func TestCompressAndDecompress(t *testing.T) {
	t.Parallel()

	sample := bytes.Repeat([]byte("interface GigabitEthernet0/1\n description uplink\n"), 200)

	for _, codec := range []string{CodecZstd, CodecGzip, CodecNone} {
		t.Run("roundtrip_"+codec, func(t *testing.T) {
			t.Parallel()
			compressed, err := Compress(codec, sample)
			if err != nil {
				t.Fatalf("Compress(%s): %v", codec, err)
			}
			got, err := Decompress(codec, compressed, MaxDecompressedBytes)
			if err != nil {
				t.Fatalf("Decompress(%s): %v", codec, err)
			}
			if !bytes.Equal(got, sample) {
				t.Fatalf("Decompress(%s) mismatch", codec)
			}

			// Exact boundary limit should succeed.
			gotExact, err := Decompress(codec, compressed, int64(len(sample)))
			if err != nil {
				t.Fatalf("Decompress(%s) at exact limit: %v", codec, err)
			}
			if !bytes.Equal(gotExact, sample) {
				t.Fatalf("Decompress(%s) exact limit mismatch", codec)
			}

			// One byte below decompressed size must fail with ErrDecompressLimit.
			if _, err := Decompress(codec, compressed, int64(len(sample))-1); !errors.Is(err, ErrDecompressLimit) {
				t.Fatalf("Decompress(%s) over limit error = %v, want ErrDecompressLimit", codec, err)
			}
		})
	}

	t.Run("bomb payload exceeds small limit", func(t *testing.T) {
		t.Parallel()
		bombRaw := bytes.Repeat([]byte("A"), 256*1024)
		for _, codec := range []string{CodecZstd, CodecGzip} {
			compressed, err := Compress(codec, bombRaw)
			if err != nil {
				t.Fatalf("Compress(%s): %v", codec, err)
			}
			if _, err := Decompress(codec, compressed, 1024); !errors.Is(err, ErrDecompressLimit) {
				t.Fatalf("Decompress(%s) bomb error = %v, want ErrDecompressLimit", codec, err)
			}
		}
	})

	t.Run("unsupported codec and corrupt input", func(t *testing.T) {
		t.Parallel()
		if _, err := Compress("lz4", sample); !errors.Is(err, ErrUnsupportedCodec) {
			t.Fatalf("Compress unsupported error = %v, want ErrUnsupportedCodec", err)
		}
		if _, err := Decompress("lz4", sample, MaxDecompressedBytes); !errors.Is(err, ErrUnsupportedCodec) {
			t.Fatalf("Decompress unsupported error = %v, want ErrUnsupportedCodec", err)
		}
		if _, err := Decompress(CodecZstd, []byte("not-zstd"), MaxDecompressedBytes); err == nil {
			t.Fatalf("expected error for corrupt zstd payload")
		}
		if _, err := Decompress(CodecGzip, []byte("not-gzip"), MaxDecompressedBytes); err == nil {
			t.Fatalf("expected error for corrupt gzip payload")
		}
	})
}

func TestPasswordHashingAndSessionTokens(t *testing.T) {
	t.Parallel()

	hash1, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	hash2, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword second: %v", err)
	}
	if !strings.HasPrefix(hash1, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected PHC format: %q", hash1)
	}
	if hash1 == hash2 {
		t.Fatalf("expected unique salts for identical passwords")
	}

	ok, err := VerifyPassword("correct-horse-battery-staple", hash1)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword valid failed: ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("wrong-password", hash1)
	if err != nil || ok {
		t.Fatalf("VerifyPassword wrong password: ok=%v err=%v", ok, err)
	}

	malformed := []string{
		"",
		"$bcrypt$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=18$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=19extra$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=0,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=3$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$!!!$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$!!!",
	}
	for _, m := range malformed {
		if ok, err := VerifyPassword("pw", m); err == nil || ok {
			t.Fatalf("expected malformed hash %q to return error, got ok=%v err=%v", m, ok, err)
		}
	}

	tok1, sum1, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken: %v", err)
	}
	tok2, sum2, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken second: %v", err)
	}
	if tok1 == tok2 {
		t.Fatalf("expected unique session tokens")
	}
	rawBytes, err := base64.RawURLEncoding.DecodeString(tok1)
	if err != nil || len(rawBytes) != 32 {
		t.Fatalf("expected 32-byte base64url session token, got len=%d err=%v", len(rawBytes), err)
	}

	expectedSum := sha256.Sum256([]byte(tok1))
	if !bytes.Equal(sum1, expectedSum[:]) {
		t.Fatalf("tokenHash did not match SHA-256 of rawToken")
	}
	if !bytes.Equal(HashSessionToken(tok1), sum1) {
		t.Fatalf("HashSessionToken mismatch")
	}
	if bytes.Equal(HashSessionToken(tok2), sum1) || bytes.Equal(sum1, sum2) {
		t.Fatalf("distinct session tokens should produce distinct hashes")
	}
}
