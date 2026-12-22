package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
)

// Cipher performs AES-256-GCM encryption and decryption using a dedicated PEM key file.
type Cipher struct {
	aead cipher.AEAD
}

// LoadCipher reads a dedicated secrets PEM file and derives a 32-byte AES-256-GCM key.
func LoadCipher(pemPath string) (*Cipher, error) {
	raw, err := os.ReadFile(pemPath)
	if err != nil {
		return nil, fmt.Errorf("read secrets key %q: %w", pemPath, err)
	}
	block, _ := pem.Decode(raw)
	if block == nil || len(block.Bytes) == 0 {
		return nil, fmt.Errorf("no valid PEM block found in %q", pemPath)
	}
	return NewCipherFromBytes(block.Bytes)
}

// NewCipherFromBytes constructs an AES-256-GCM Cipher from arbitrary secret key material.
func NewCipherFromBytes(material []byte) (*Cipher, error) {
	if len(material) == 0 {
		return nil, errors.New("encryption key material must not be empty")
	}
	key := sha256.Sum256(material)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt encrypts plaintext and returns a base64-encoded nonce||ciphertext string.
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if c == nil {
		return "", errors.New("secrets cipher is not initialized")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decodes and decrypts a base64-encoded nonce||ciphertext string.
func (c *Cipher) Decrypt(encoded string) (string, error) {
	if c == nil {
		return "", errors.New("secrets cipher is not initialized")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	nonceSize := c.aead.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("ciphertext too short")
	}
	nonce, ct := raw[:nonceSize], raw[nonceSize:]
	plain, err := c.aead.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", errors.New("decryption failed")
	}
	return string(plain), nil
}
