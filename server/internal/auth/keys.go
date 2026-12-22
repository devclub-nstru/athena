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
	KeyID       string `json:"kid"`
	SignerKeyID string `json:"skid,omitempty"`
	UserID      string `json:"uid"`
	IssuedAt    int64  `json:"iat"`
	ExpiresAt   *int64 `json:"exp,omitempty"`
}

type backupKeyEnvelope struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

// SessionClaims is the signed payload inside the athena_session cookie.
type SessionClaims struct {
	Typ         string `json:"typ"`
	SignerKeyID string `json:"skid,omitempty"`
	SessionID   string `json:"sid"`
	UserID      string `json:"sub"`
	DeviceID    string `json:"did"`
	IssuedAt    int64  `json:"iat"`
	ExpiresAt   int64  `json:"exp"`
}

// KeySigner holds Athena's active Ed25519 signing key plus any retiring public
// keys accepted for verification during zero-downtime key rotation.
type KeySigner struct {
	activeKID  string
	privateKey ed25519.PrivateKey
	verifyKeys map[string]ed25519.PublicKey
	verifyList []ed25519.PublicKey
}

// LoadKeySigner reads the active PKCS#8 Ed25519 private key and optional
// previous public (or private) key PEM files for seamless key rotation.
func LoadKeySigner(privateKeyPath string, previousKeyPaths ...string) (*KeySigner, error) {
	priv, err := loadEd25519PrivateKey(privateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read private key %q: %w", privateKeyPath, err)
	}

	activePub := priv.Public().(ed25519.PublicKey)
	s := newKeySignerFromKeys(priv, activePub)

	for _, p := range previousKeyPaths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		pub, err := loadEd25519PublicOrPrivateKey(p)
		if err != nil {
			return nil, fmt.Errorf("load previous auth key %q: %w", p, err)
		}
		s.addVerifyKey(pub)
	}

	return s, nil
}

func newKeySignerFromKeys(priv ed25519.PrivateKey, pub ed25519.PublicKey) *KeySigner {
	kid := computeSignerKeyID(pub)
	return &KeySigner{
		activeKID:  kid,
		privateKey: priv,
		verifyKeys: map[string]ed25519.PublicKey{kid: pub},
		verifyList: []ed25519.PublicKey{pub},
	}
}

func (s *KeySigner) addVerifyKey(pub ed25519.PublicKey) {
	kid := computeSignerKeyID(pub)
	if _, exists := s.verifyKeys[kid]; exists {
		return
	}
	s.verifyKeys[kid] = pub
	s.verifyList = append(s.verifyList, pub)
}

// ActiveKeyID returns the short deterministic ID of the current signing key.
func (s *KeySigner) ActiveKeyID() string {
	return s.activeKID
}

// TrustedKeyCount returns how many keys (active + retiring) are trusted for verification.
func (s *KeySigner) TrustedKeyCount() int {
	return len(s.verifyList)
}

// IssueBackupKey creates a signed ATHENA BACKUP KEY PEM using the active signing key.
func (s *KeySigner) IssueBackupKey(userID string, expiresAt *time.Time) (keyID, fingerprint, pemStr string, err error) {
	keyID, err = randomHex(8)
	if err != nil {
		return "", "", "", fmt.Errorf("generate key id: %w", err)
	}

	payload := BackupKeyPayload{
		KeyID:       keyID,
		SignerKeyID: s.activeKID,
		UserID:      userID,
		IssuedAt:    time.Now().UTC().Unix(),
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

// VerifyBackupKey parses and verifies a signed ATHENA BACKUP KEY PEM block
// against the active and retiring trusted keys.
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

	var payload BackupKeyPayload
	if err := json.Unmarshal(env.Payload, &payload); err != nil {
		return nil, "", errors.New("malformed backup key payload")
	}
	if !s.verifySignature(payload.SignerKeyID, env.Payload, env.Signature) {
		return nil, "", errors.New("backup key signature verification failed")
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

// SignSessionToken signs a compact Ed25519 session token bound to deviceID.
func (s *KeySigner) SignSessionToken(sessionID, userID, deviceID string, expiresAt time.Time) (string, error) {
	now := time.Now().UTC().Unix()
	claims := SessionClaims{
		Typ:         sessionTokenTyp,
		SignerKeyID: s.activeKID,
		SessionID:   sessionID,
		UserID:      userID,
		DeviceID:    deviceID,
		IssuedAt:    now,
		ExpiresAt:   expiresAt.UTC().Unix(),
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	sig := ed25519.Sign(s.privateKey, body)
	return base64.RawURLEncoding.EncodeToString(body) + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifySessionToken verifies a session token against active and retiring trusted keys.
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

	var claims SessionClaims
	if err := json.Unmarshal(body, &claims); err != nil {
		return nil, errors.New("invalid session token claims")
	}
	if !s.verifySignature(claims.SignerKeyID, body, sig) {
		return nil, errors.New("session token signature mismatch")
	}
	if claims.Typ != sessionTokenTyp || claims.SessionID == "" || claims.UserID == "" {
		return nil, errors.New("invalid session token claims")
	}
	if time.Now().UTC().Unix() >= claims.ExpiresAt {
		return nil, errors.New("session token expired")
	}
	return &claims, nil
}

func (s *KeySigner) verifySignature(signerKID string, msg, sig []byte) bool {
	if signerKID != "" {
		pub, ok := s.verifyKeys[signerKID]
		if !ok {
			return false
		}
		return ed25519.Verify(pub, msg, sig)
	}
	// Legacy tokens/keys without skid: try all trusted public keys.
	for _, pub := range s.verifyList {
		if ed25519.Verify(pub, msg, sig) {
			return true
		}
	}
	return false
}

func loadEd25519PrivateKey(path string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("no PEM block found")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse PKCS#8 private key: %w", err)
	}
	priv, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("private key must be Ed25519, got %T", parsed)
	}
	return priv, nil
}

func loadEd25519PublicOrPrivateKey(path string) (ed25519.PublicKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("no PEM block found")
	}
	if pubParsed, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		if pub, ok := pubParsed.(ed25519.PublicKey); ok {
			return pub, nil
		}
		return nil, fmt.Errorf("public key must be Ed25519, got %T", pubParsed)
	}
	if privParsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if priv, ok := privParsed.(ed25519.PrivateKey); ok {
			return priv.Public().(ed25519.PublicKey), nil
		}
		return nil, fmt.Errorf("private key must be Ed25519, got %T", privParsed)
	}
	return nil, errors.New("unsupported PEM key format; expected PKIX Ed25519 public key or PKCS#8 Ed25519 private key")
}

func computeSignerKeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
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
