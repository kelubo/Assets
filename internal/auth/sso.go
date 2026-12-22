package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// SSOClaims 是 PORTAL 签发的 SSO 凭证声明。
// 字段与 PORTAL internal/auth/jwt.go 的 Claims 完全一致，密钥共享、结构对齐。
type SSOClaims struct {
	Sub string `json:"sub"`
	Iat int64  `json:"iat"`
	Exp int64  `json:"exp"`
}

// VerifySSOToken 校验 PORTAL 签发的 HS256 JWT：验签 + 过期检查。
// 成功返回用户名（sub），失败返回明确错误。
func VerifySSOToken(secret, token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", fmt.Errorf("SSO 凭证格式错误")
	}
	body := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(parts[2])) {
		return "", fmt.Errorf("SSO 凭证签名不匹配")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("SSO 凭证 payload 解码失败: %w", err)
	}
	var claims SSOClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", fmt.Errorf("SSO 凭证 payload 解析失败: %w", err)
	}
	if claims.Sub == "" {
		return "", fmt.Errorf("SSO 凭证缺少 sub")
	}
	if time.Now().Unix() >= claims.Exp {
		return "", fmt.Errorf("SSO 凭证已过期")
	}
	return claims.Sub, nil
}
