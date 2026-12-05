package administration

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// Secrets protects installation-specific credentials. Only the host supplies
// the key. The database and client never receive the key.
type Secrets struct {
	aead cipher.AEAD
}

var (
	errSecretKey     = errors.New("administration requires an installation encryption key")
	errInvalidSecret = errors.New("administration could not verify encrypted settings")
	errLegacySecret  = errors.New("administration settings require explicit legacy encryption")
)

// NewSecrets accepts a base64-encoded random 32-byte key. An empty key
// permits installations with no stored credentials.
func NewSecrets(key string) (*Secrets, error) {
	if key == "" {
		return nil, nil
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(key)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("administration key must be 32 bytes in standard base64")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Secrets{aead: aead}, nil
}

const secretPrefix = "gomnium:v1:"

// Bind ciphertext to its purpose, its record and the destination where
// it will be used. JSON encodes boundaries between arbitrary strings.
func binding(parts ...string) []byte {
	raw, _ := json.Marshal(parts)
	return raw
}

func (s *Secrets) seal(value string, aad []byte) (string, error) {
	if value == "" {
		return "", nil
	}
	if s == nil || s.aead == nil {
		return "", errSecretKey
	}
	raw := s.aead.Seal(nil, nil, []byte(value), aad)
	return secretPrefix + base64.StdEncoding.EncodeToString(raw), nil
}

func (s *Secrets) open(value string, aad []byte) (string, error) {
	if value == "" {
		return "", nil
	}
	encoded, ok := strings.CutPrefix(value, secretPrefix)
	if !ok {
		if strings.HasPrefix(value, "gomnium:") {
			return "", errInvalidSecret
		}
		return "", errLegacySecret
	}
	if s == nil || s.aead == nil {
		return "", errSecretKey
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return "", errInvalidSecret
	}
	plain, err := s.aead.Open(nil, nil, raw, aad)
	if err != nil {
		return "", errInvalidSecret
	}
	return string(plain), nil
}
