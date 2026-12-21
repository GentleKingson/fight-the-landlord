package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidIdentity = errors.New("identity expired or invalid")

// GuestIdentity contains verification material, never the bearer credential.
type GuestIdentity struct {
	ID           string    `json:"id"`
	Name         string    `json:"name,omitempty"`
	LegacyExpiry time.Time `json:"legacy_expiry,omitzero"`
	DeviceID     string    `json:"-"`
	Temporary    bool      `json:"temporary,omitempty"`
	TokenHash    string    `json:"token_hash"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func newIdentity(name string, ttl time.Duration) (*GuestIdentity, string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, "", err
	}
	token := hex.EncodeToString(secret)
	hash := sha256.Sum256([]byte(token))
	identity := &GuestIdentity{ID: uuid.NewString(), Name: name, TokenHash: hex.EncodeToString(hash[:]), ExpiresAt: time.Now().Add(ttl)}
	identity.DeviceID = identity.ID
	return identity, token, nil
}

func validCredentials(id, token string) bool {
	_, err := uuid.Parse(id)
	return err == nil && len(token) == 64
}

func verifyIdentity(data []byte, id, token string) (*GuestIdentity, error) {
	var identity GuestIdentity
	if err := json.Unmarshal(data, &identity); err != nil {
		return nil, err
	}
	hash := sha256.Sum256([]byte(token))
	expected, err := hex.DecodeString(identity.TokenHash)
	if err != nil || subtle.ConstantTimeCompare(expected, hash[:]) != 1 || uuid.Validate(identity.ID) != nil || !time.Now().Before(identity.ExpiresAt) {
		return nil, ErrInvalidIdentity
	}
	identity.DeviceID = id
	return &identity, nil
}
