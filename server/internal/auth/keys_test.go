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
	return newKeySignerFromKeys(priv, pub)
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

	tok, err := signer.SignSessionToken("sess-1", "user-1", "dev-1", exp)
	if err != nil {
		t.Fatalf("SignSessionToken() error = %v", err)
	}
	claims, err := signer.VerifySessionToken(tok)
	if err != nil {
		t.Fatalf("VerifySessionToken() error = %v", err)
	}
	if claims.SessionID != "sess-1" || claims.UserID != "user-1" || claims.DeviceID != "dev-1" {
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

func TestMultiKeyRotation(t *testing.T) {
	oldSigner := newTestSigner(t)
	newSigner := newTestSigner(t)

	exp := time.Now().UTC().Add(time.Hour)
	_, _, oldPEM, err := oldSigner.IssueBackupKey("user-1", &exp)
	if err != nil {
		t.Fatalf("IssueBackupKey(old) error = %v", err)
	}
	oldTok, err := oldSigner.SignSessionToken("sess-old", "user-1", "dev-1", exp)
	if err != nil {
		t.Fatalf("SignSessionToken(old) error = %v", err)
	}

	// Before adding old public key, newSigner rejects both.
	if _, _, err := newSigner.VerifyBackupKey(oldPEM); err == nil {
		t.Fatal("expected newSigner without old key to reject old PEM")
	}
	if _, err := newSigner.VerifySessionToken(oldTok); err == nil {
		t.Fatal("expected newSigner without old key to reject old session token")
	}

	// After trusting the old public key, both verify seamlessly.
	newSigner.addVerifyKey(oldSigner.privateKey.Public().(ed25519.PublicKey))
	if newSigner.TrustedKeyCount() != 2 {
		t.Fatalf("expected 2 trusted keys, got %d", newSigner.TrustedKeyCount())
	}
	if _, _, err := newSigner.VerifyBackupKey(oldPEM); err != nil {
		t.Fatalf("expected rotated signer to verify old PEM, got %v", err)
	}
	if _, err := newSigner.VerifySessionToken(oldTok); err != nil {
		t.Fatalf("expected rotated signer to verify old session token, got %v", err)
	}

	// New tokens are signed with the new active key ID.
	newTok, err := newSigner.SignSessionToken("sess-new", "user-1", "dev-1", exp)
	if err != nil {
		t.Fatalf("SignSessionToken(new) error = %v", err)
	}
	claims, err := newSigner.VerifySessionToken(newTok)
	if err != nil {
		t.Fatalf("VerifySessionToken(new) error = %v", err)
	}
	if claims.SignerKeyID != newSigner.ActiveKeyID() {
		t.Fatalf("expected signer kid %q, got %q", newSigner.ActiveKeyID(), claims.SignerKeyID)
	}
}
