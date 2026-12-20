package auth

import (
	"strings"
	"testing"
	"time"

	"HitokotoGo/internal/config"
)

func TestTokensIssueParseAndExpire(t *testing.T) {
	now := time.Date(2026, time.December, 20, 12, 0, 0, 0, time.UTC)
	tokens := NewTokens(config.JWT{Secret: []byte("0123456789abcdef0123456789abcdef"), Issuer: "test", TTL: time.Hour})
	tokens.now = func() time.Time { return now }

	raw, expires, err := tokens.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if !expires.Equal(now.Add(time.Hour)) {
		t.Fatalf("expires = %s", expires)
	}
	claims, err := tokens.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != 42 {
		t.Fatalf("user id = %d", claims.UserID)
	}

	tokens.now = func() time.Time { return now.Add(2 * time.Hour) }
	if _, err := tokens.Parse(raw); err == nil {
		t.Fatal("过期令牌应被拒绝")
	}
}

func TestTokensRejectInvalidSignature(t *testing.T) {
	tokens := NewTokens(config.JWT{Secret: []byte("0123456789abcdef0123456789abcdef"), Issuer: "test", TTL: time.Hour})
	raw, _, err := tokens.Issue(7)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || parts[2] == "" {
		t.Fatalf("unexpected JWT format: %q", raw)
	}
	replacement := "A"
	if parts[2][0] == 'A' {
		replacement = "B"
	}
	parts[2] = replacement + parts[2][1:]
	tampered := strings.Join(parts, ".")
	if _, err := tokens.Parse(tampered); err == nil {
		t.Fatal("签名被修改的令牌应被拒绝")
	}
}
