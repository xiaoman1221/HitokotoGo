package auth

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	"HitokotoGo/internal/config"

	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	UserID uint `json:"uid"`
	jwt.RegisteredClaims
}

type Tokens struct {
	mu     sync.RWMutex
	secret []byte
	issuer string
	ttl    time.Duration
	now    func() time.Time
}

func NewTokens(cfg config.JWT) *Tokens {
	return &Tokens{secret: cfg.Secret, issuer: cfg.Issuer, ttl: cfg.TTL, now: time.Now}
}

// SetTTL updates the lifetime used for newly issued tokens.
func (t *Tokens) SetTTL(ttl time.Duration) {
	if ttl <= 0 {
		return
	}
	t.mu.Lock()
	t.ttl = ttl
	t.mu.Unlock()
}

func (t *Tokens) Issue(userID uint) (string, time.Time, error) {
	now := t.now().UTC()
	t.mu.RLock()
	ttl := t.ttl
	t.mu.RUnlock()
	expires := now.Add(ttl)
	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    t.issuer,
			Subject:   strconv.FormatUint(uint64(userID), 10),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(t.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("签发 JWT 失败: %w", err)
	}
	return signed, expires, nil
}

func (t *Tokens) Parse(raw string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims,
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, fmt.Errorf("不支持的签名算法: %s", token.Method.Alg())
			}
			return t.secret, nil
		},
		jwt.WithIssuer(t.issuer),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(t.now),
	)
	if err != nil || !token.Valid || claims.UserID == 0 {
		return nil, fmt.Errorf("无效的访问令牌")
	}
	return claims, nil
}
