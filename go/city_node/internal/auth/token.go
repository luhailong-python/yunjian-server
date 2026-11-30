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

// Claims 会话令牌载荷（纯标准库 HMAC-SHA256 签名，city_node 与 defense_node 共享验签）
type Claims struct {
	PlayerID string `json:"pid"`
	Account  string `json:"acc"`
	Nickname string `json:"nick"`
	Platform string `json:"plat"`
	AvatarID string `json:"av"`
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

func NormalizeAvatarID(avatarID string, seed byte) string {
	av := strings.TrimSpace(avatarID)
	switch av {
	case "avatar_01", "avatar_02", "avatar_03", "avatar_04",
		"avatar_05", "avatar_06", "avatar_07", "avatar_08":
		return av
	default:
		return fmt.Sprintf("avatar_%02d", (int(seed)%8)+1)
	}
}

func (m *TokenManager) Issue(account, nickname, platform string) (string, Claims, error) {
	return m.IssueWithAvatar(account, nickname, platform, "")
}

func (m *TokenManager) IssueWithAvatar(account, nickname, platform, avatarID string) (string, Claims, error) {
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
		AvatarID: NormalizeAvatarID(avatarID, sum[8]),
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
	if c.AvatarID == "" {
		c.AvatarID = "avatar_01"
	}
	return c, nil
}

// SignMessage 为跨服务内部回调（如 defense_node -> city_node 结算）生成 HMAC-SHA256 签名
func (m *TokenManager) SignMessage(message string) string {
	return m.sign(message)
}

// VerifyMessage 校验跨服务 HMAC-SHA256 签名
func (m *TokenManager) VerifyMessage(message, sig string) bool {
	expected := m.sign(message)
	return hmac.Equal([]byte(sig), []byte(expected))
}

func (m *TokenManager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
