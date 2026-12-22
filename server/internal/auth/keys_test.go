package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"
)

func newTestSigner(t *testing.T) *KeySigner {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return &KeySigner{privateKey: priv, publicKey: pub}
}

func TestBackupKeySignAndVerify(t *testing.T) {
	signer := newTestSigner(t)
	other := newTestSigner(t)

	exp := time.Now().UTC().Add(time.Hour)
	keyID, fp, pemStr, err := signer.IssueBackupKey("user-123", &exp)
	if err != nil {
		t.Fatalf("IssueBackupKey() error = %v", err)
	}

	payload, gotFP, err := signer.VerifyBackupKey(pemStr)
	if err != nil {
		t.Fatalf("VerifyBackupKey() error = %v", err)
	}
	if payload.KeyID != keyID || payload.UserID != "user-123" || gotFP != fp {
		t.Fatalf("unexpected payload/fingerprint: got (%+v, %q), want (kid=%q, fp=%q)", payload, gotFP, keyID, fp)
	}

	// Wrong signer must fail verification.
	if _, _, err := other.VerifyBackupKey(pemStr); err == nil {
		t.Fatal("expected verification failure with different private key")
	}

	// Expired key must fail verification.
	past := time.Now().UTC().Add(-time.Minute)
	_, _, expiredPEM, err := signer.IssueBackupKey("user-123", &past)
	if err != nil {
		t.Fatalf("IssueBackupKey(expired) error = %v", err)
	}
	if _, _, err := signer.VerifyBackupKey(expiredPEM); err == nil {
		t.Fatal("expected expiration error for expired backup key")
	}
}

func TestSessionTokenSignAndVerify(t *testing.T) {
	signer := newTestSigner(t)
	exp := time.Now().UTC().Add(time.Hour)

	tok, err := signer.SignSessionToken("sess-1", "user-1", exp)
	if err != nil {
		t.Fatalf("SignSessionToken() error = %v", err)
	}
	claims, err := signer.VerifySessionToken(tok)
	if err != nil {
		t.Fatalf("VerifySessionToken() error = %v", err)
	}
	if claims.SessionID != "sess-1" || claims.UserID != "user-1" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// Tampered token must fail (flip a byte in the payload portion).
	parts := strings.SplitN(tok, ".", 2)
	first := "A"
	if strings.HasPrefix(parts[1], "A") {
		first = "B"
	}
	tampered := parts[0] + "." + first + parts[1][1:]
	if _, err := signer.VerifySessionToken(tampered); err == nil {
		t.Fatal("expected error for tampered session token")
	}
}
