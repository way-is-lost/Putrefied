package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/google/uuid"
)

const (
	// NonceSize is the AES-256-GCM nonce length in bytes.
	NonceSize = 12
	// DEKSize is the AES-256 data-encryption key length in bytes.
	DEKSize = 32

	gcmTagSize = 16
)

var dekWrapAAD = []byte("putrefied:v1:dek")

// GenerateDEK generates a cryptographically random 32-byte data-encryption key.
func GenerateDEK() ([]byte, error) {
	dek := make([]byte, DEKSize)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, fmt.Errorf("generate DEK: %w", err)
	}
	return dek, nil
}

// WrapDEK encrypts a 32-byte DEK with a 32-byte KEK using AES-256-GCM.
// The returned blob is formatted as nonce || ciphertext || tag.
func WrapDEK(kek, dek []byte) ([]byte, error) {
	if len(kek) != KEKSize {
		return nil, fmt.Errorf("invalid KEK length: got %d bytes, want %d", len(kek), KEKSize)
	}
	if len(dek) != DEKSize {
		return nil, fmt.Errorf("invalid DEK length: got %d bytes, want %d", len(dek), DEKSize)
	}
	aead, err := newAESGCM(kek)
	if err != nil {
		return nil, fmt.Errorf("wrap DEK: %w", err)
	}
	return sealWithAEAD(aead, dekWrapAAD, dek)
}

// UnwrapDEK decrypts a wrapped DEK blob produced by WrapDEK.
func UnwrapDEK(kek, wrapped []byte) ([]byte, error) {
	if len(kek) != KEKSize {
		return nil, fmt.Errorf("invalid KEK length: got %d bytes, want %d", len(kek), KEKSize)
	}
	aead, err := newAESGCM(kek)
	if err != nil {
		return nil, fmt.Errorf("unwrap DEK: %w", err)
	}
	dek, err := openWithAEAD(aead, dekWrapAAD, wrapped)
	if err != nil {
		return nil, fmt.Errorf("unwrap DEK: %w", err)
	}
	if len(dek) != DEKSize {
		clear(dek)
		return nil, fmt.Errorf("unwrapped DEK has invalid length: got %d bytes, want %d", len(dek), DEKSize)
	}
	return dek, nil
}

// KeyRing manages versioned AES-256-GCM data-encryption keys for concurrent
// encryption under an active key version and decryption across historical versions.
type KeyRing struct {
	mu            sync.RWMutex
	keys          map[int]cipher.AEAD
	activeVersion int
}

// NewKeyRing unwraps wrappedKeys using kek and initializes a thread-safe KeyRing
// with activeVersion as the active encryption key version.
func NewKeyRing(kek []byte, wrappedKeys map[int][]byte, activeVersion int) (*KeyRing, error) {
	if len(kek) != KEKSize {
		return nil, fmt.Errorf("invalid KEK length: got %d bytes, want %d", len(kek), KEKSize)
	}

	keys := make(map[int]cipher.AEAD, len(wrappedKeys))
	for version, wrapped := range wrappedKeys {
		if version <= 0 {
			return nil, fmt.Errorf("invalid key version %d: must be positive", version)
		}
		dek, err := UnwrapDEK(kek, wrapped)
		if err != nil {
			return nil, fmt.Errorf("key version %d: %w", version, err)
		}
		aead, err := newAESGCM(dek)
		clear(dek)
		if err != nil {
			return nil, fmt.Errorf("key version %d: %w", version, err)
		}
		keys[version] = aead
	}

	if len(keys) > 0 || activeVersion != 0 {
		if _, ok := keys[activeVersion]; !ok {
			return nil, fmt.Errorf("active key version %d not present in wrapped keys", activeVersion)
		}
	}

	return &KeyRing{
		keys:          keys,
		activeVersion: activeVersion,
	}, nil
}

// ActiveVersion returns the key version currently used for Encrypt calls.
func (kr *KeyRing) ActiveVersion() int {
	kr.mu.RLock()
	defer kr.mu.RUnlock()
	return kr.activeVersion
}

// AddKey registers a plaintext DEK under version and optionally makes it active.
func (kr *KeyRing) AddKey(version int, dek []byte, makeActive bool) error {
	if version <= 0 {
		return fmt.Errorf("invalid key version %d: must be positive", version)
	}
	if len(dek) != DEKSize {
		return fmt.Errorf("invalid DEK length: got %d bytes, want %d", len(dek), DEKSize)
	}
	aead, err := newAESGCM(dek)
	if err != nil {
		return fmt.Errorf("add key version %d: %w", version, err)
	}

	kr.mu.Lock()
	defer kr.mu.Unlock()
	if _, exists := kr.keys[version]; exists {
		return fmt.Errorf("key version %d already exists", version)
	}
	kr.keys[version] = aead
	if makeActive {
		kr.activeVersion = version
	}
	return nil
}

// Encrypt seals plaintext using the active DEK and a fresh 12-byte random nonce.
// The returned blob is formatted as nonce || ciphertext || tag.
func (kr *KeyRing) Encrypt(aad []byte, plaintext []byte) (keyVersion int, blob []byte, err error) {
	kr.mu.RLock()
	version := kr.activeVersion
	aead, ok := kr.keys[version]
	kr.mu.RUnlock()

	if !ok {
		return 0, nil, errors.New("no active key configured in key ring")
	}

	blob, err = sealWithAEAD(aead, aad, plaintext)
	if err != nil {
		return 0, nil, err
	}
	return version, blob, nil
}

// EncryptWithVersion seals plaintext under a specific keyVersion and a fresh 12-byte random nonce.
func (kr *KeyRing) EncryptWithVersion(keyVersion int, aad []byte, plaintext []byte) ([]byte, error) {
	kr.mu.RLock()
	aead, ok := kr.keys[keyVersion]
	kr.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("unknown key version %d", keyVersion)
	}
	return sealWithAEAD(aead, aad, plaintext)
}

// Decrypt opens blob using the DEK for keyVersion and verifies aad.
func (kr *KeyRing) Decrypt(keyVersion int, aad []byte, blob []byte) ([]byte, error) {
	kr.mu.RLock()
	aead, ok := kr.keys[keyVersion]
	kr.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("unknown key version %d", keyVersion)
	}
	return openWithAEAD(aead, aad, blob)
}

// CredentialAAD constructs context-bound AAD for an encrypted credential field.
func CredentialAAD(credID uuid.UUID, field string, keyVersion int) []byte {
	return fmt.Appendf(nil, "putrefied:v1:cred:%s:%s:kv%d", credID, field, keyVersion)
}

// SnapshotAAD constructs context-bound AAD for an encrypted config snapshot payload.
func SnapshotAAD(deviceID, snapID uuid.UUID, codec string, keyVersion int) []byte {
	return fmt.Appendf(nil, "putrefied:v1:snap:%s:%s:%s:kv%d", deviceID, snapID, codec, keyVersion)
}

func newAESGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func sealWithAEAD(aead cipher.AEAD, aad, plaintext []byte) ([]byte, error) {
	blob := make([]byte, NonceSize, NonceSize+len(plaintext)+aead.Overhead())
	if _, err := io.ReadFull(rand.Reader, blob[:NonceSize]); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	return aead.Seal(blob, blob[:NonceSize], plaintext, aad), nil
}

func openWithAEAD(aead cipher.AEAD, aad, blob []byte) ([]byte, error) {
	if len(blob) < NonceSize+gcmTagSize {
		return nil, fmt.Errorf("ciphertext blob too short: got %d bytes, want at least %d", len(blob), NonceSize+gcmTagSize)
	}
	nonce := blob[:NonceSize]
	ciphertext := blob[NonceSize:]
	plaintext, err := aead.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("decrypt failed: %w", err)
	}
	return plaintext, nil
}
