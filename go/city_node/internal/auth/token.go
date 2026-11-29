package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Claims 会话令牌载荷（纯标准库 HMAC-SHA256 签名，后续可平滑对接上游 login gRPC）
type Claims struct {
	PlayerID string `json:"pid"`
	Account  string `json:"acc"`
	Nickname string `json:"nick"`
	Platform string `json:"plat"`
	ExpUnix  int64  `json:"exp"`
}

type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	if secret == "" {
		secret = "yunjian-dev-secret-change-in-prod"
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &TokenManager{secret: []byte(secret), ttl: ttl}
}

func (m *TokenManager) Issue(account, nickname, platform string) (string, Claims, error) {
	acc := strings.TrimSpace(account)
	if acc == "" {
		return "", Claims{}, errors.New("account is required")
	}
	nick := strings.TrimSpace(nickname)
	if nick == "" {
		nick = acc
	}
	sum := sha256.Sum256([]byte("yunjian:" + strings.ToLower(acc)))
	pid := fmt.Sprintf("p_%x", sum[:8])
	claims := Claims{
		PlayerID: pid,
		Account:  acc,
		Nickname: nick,
		Platform: platform,
		ExpUnix:  time.Now().Add(m.ttl).Unix(),
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", Claims{}, err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	sig := m.sign(payload)
	return payload + "." + sig, claims, nil
}

func (m *TokenManager) Verify(token string) (Claims, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 {
		return Claims{}, errors.New("malformed token")
	}
	expected := m.sign(parts[0])
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return Claims{}, errors.New("invalid token signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, err
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil {
		return Claims{}, err
	}
	if time.Now().Unix() > c.ExpUnix {
		return Claims{}, errors.New("token expired")
	}
	if c.PlayerID == "" {
		return Claims{}, errors.New("missing player id")
	}
	return c, nil
}

func (m *TokenManager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
