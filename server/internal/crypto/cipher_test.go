package crypto

import (
	"testing"
)

func TestCipherEncryptDecrypt(t *testing.T) {
	c, err := NewCipherFromBytes([]byte("super-secret-material"))
	if err != nil {
		t.Fatalf("NewCipherFromBytes() error = %v", err)
	}

	ct1, err := c.Encrypt("postgres://pass")
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	ct2, err := c.Encrypt("postgres://pass")
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	if ct1 == ct2 {
		t.Fatal("expected unique random nonces to produce distinct ciphertexts")
	}

	plain, err := c.Decrypt(ct1)
	if err != nil {
		t.Fatalf("Decrypt() error = %v", err)
	}
	if plain != "postgres://pass" {
		t.Fatalf("Decrypt() = %q, want %q", plain, "postgres://pass")
	}

	// Wrong key must fail.
	other, _ := NewCipherFromBytes([]byte("different-material"))
	if _, err := other.Decrypt(ct1); err == nil {
		t.Fatal("expected decryption failure with different key")
	}
}
