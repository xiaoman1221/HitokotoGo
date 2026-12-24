package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

const apiKeyPrefix = "hkg_"

// GenerateAPIKey creates a new personal API key and returns the plaintext key
// (shown once), its SHA-256 hash (stored) and a short display prefix.
func GenerateAPIKey() (plain, hash, prefix string, err error) {
	buffer := make([]byte, 32)
	if _, err = rand.Read(buffer); err != nil {
		return "", "", "", fmt.Errorf("生成 API Key 失败: %w", err)
	}
	plain = apiKeyPrefix + base64.RawURLEncoding.EncodeToString(buffer)
	hash = HashAPIKey(plain)
	prefix = plain[:min(len(plain), 12)]
	return plain, hash, prefix, nil
}

func HashAPIKey(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// LooksLikeAPIKey reports whether a credential uses the HitokotoGo key format.
func LooksLikeAPIKey(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), apiKeyPrefix)
}
