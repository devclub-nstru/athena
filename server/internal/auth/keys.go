package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	backupKeyPEMType = "ATHENA BACKUP KEY"
	sessionTokenTyp  = "athena+jwt"
)

// BackupKeyPayload is the signed body inside an ATHENA BACKUP KEY PEM block.
type BackupKeyPayload struct {
	KeyID     string `json:"kid"`
	UserID    string `json:"uid"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt *int64 `json:"exp,omitempty"`
}

type backupKeyEnvelope struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

// SessionClaims is the signed payload inside the athena_session cookie.
type SessionClaims struct {
	Typ       string `json:"typ"`
	SessionID string `json:"sid"`
	UserID    string `json:"sub"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

// KeySigner loads Athena's Ed25519 private key and signs/verifies both backup
// PEM keys and session tokens.
type KeySigner struct {
	privateKey ed25519.PrivateKey
	publicKey  ed25519.PublicKey
}

// LoadKeySigner reads a PKCS#8 Ed25519 private key PEM file from disk.
func LoadKeySigner(path string) (*KeySigner, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read private key %q: %w", path, err)
	}

	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("no PEM block found in %q", path)
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse PKCS#8 private key: %w", err)
	}

	priv, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("private key must be Ed25519, got %T", parsed)
	}

	return &KeySigner{
		privateKey: priv,
		publicKey:  priv.Public().(ed25519.PublicKey),
	}, nil
}

// IssueBackupKey creates a signed ATHENA BACKUP KEY PEM, returning its key ID,
// SHA-256 fingerprint, and PEM-encoded bytes.
func (s *KeySigner) IssueBackupKey(userID string, expiresAt *time.Time) (keyID, fingerprint, pemStr string, err error) {
	keyID, err = randomHex(8)
	if err != nil {
		return "", "", "", fmt.Errorf("generate key id: %w", err)
	}

	payload := BackupKeyPayload{
		KeyID:    keyID,
		UserID:   userID,
		IssuedAt: time.Now().UTC().Unix(),
	}
	if expiresAt != nil {
		exp := expiresAt.UTC().Unix()
		payload.ExpiresAt = &exp
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", "", "", fmt.Errorf("marshal backup key payload: %w", err)
	}

	sig := ed25519.Sign(s.privateKey, payloadBytes)
	envBytes, err := json.Marshal(backupKeyEnvelope{
		Payload:   payloadBytes,
		Signature: sig,
	})
	if err != nil {
		return "", "", "", fmt.Errorf("marshal backup key envelope: %w", err)
	}

	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  backupKeyPEMType,
		Bytes: envBytes,
	})

	sum := sha256.Sum256(pemBytes)
	return keyID, hex.EncodeToString(sum[:]), string(pemBytes), nil
}

// VerifyBackupKey parses and verifies a signed ATHENA BACKUP KEY PEM block and
// returns its payload and SHA-256 fingerprint.
func (s *KeySigner) VerifyBackupKey(pemInput string) (*BackupKeyPayload, string, error) {
	trimmed := strings.TrimSpace(pemInput)
	block, _ := pem.Decode([]byte(trimmed))
	if block == nil || block.Type != backupKeyPEMType {
		return nil, "", errors.New("invalid backup key PEM format")
	}

	var env backupKeyEnvelope
	if err := json.Unmarshal(block.Bytes, &env); err != nil {
		return nil, "", errors.New("malformed backup key envelope")
	}
	if len(env.Payload) == 0 || len(env.Signature) != ed25519.SignatureSize {
		return nil, "", errors.New("malformed backup key signature")
	}
	if !ed25519.Verify(s.publicKey, env.Payload, env.Signature) {
		return nil, "", errors.New("backup key signature verification failed")
	}

	var payload BackupKeyPayload
	if err := json.Unmarshal(env.Payload, &payload); err != nil {
		return nil, "", errors.New("malformed backup key payload")
	}
	if payload.KeyID == "" || payload.UserID == "" {
		return nil, "", errors.New("backup key missing required claims")
	}
	if payload.ExpiresAt != nil && time.Now().UTC().Unix() >= *payload.ExpiresAt {
		return nil, "", errors.New("backup key has expired")
	}

	canonical := pem.EncodeToMemory(block)
	sum := sha256.Sum256(canonical)
	return &payload, hex.EncodeToString(sum[:]), nil
}

// SignSessionToken signs a compact Ed25519 session token for the cookie.
func (s *KeySigner) SignSessionToken(sessionID, userID string, expiresAt time.Time) (string, error) {
	now := time.Now().UTC().Unix()
	claims := SessionClaims{
		Typ:       sessionTokenTyp,
		SessionID: sessionID,
		UserID:    userID,
		IssuedAt:  now,
		ExpiresAt: expiresAt.UTC().Unix(),
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	sig := ed25519.Sign(s.privateKey, body)
	return base64.RawURLEncoding.EncodeToString(body) + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifySessionToken verifies the signature, type, and expiration of a session token.
func (s *KeySigner) VerifySessionToken(token string) (*SessionClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid session token format")
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid session token payload")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errors.New("invalid session token signature")
	}
	if !ed25519.Verify(s.publicKey, body, sig) {
		return nil, errors.New("session token signature mismatch")
	}

	var claims SessionClaims
	if err := json.Unmarshal(body, &claims); err != nil {
		return nil, errors.New("invalid session token claims")
	}
	if claims.Typ != sessionTokenTyp || claims.SessionID == "" || claims.UserID == "" {
		return nil, errors.New("invalid session token claims")
	}
	if time.Now().UTC().Unix() >= claims.ExpiresAt {
		return nil, errors.New("session token expired")
	}
	return &claims, nil
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
