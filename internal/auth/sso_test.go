package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

// 模拟 PORTAL 签发的 JWT，验证 Assets 侧能正确验签（两边结构/密钥对齐）。
func portalSign(secret, sub string, exp time.Time) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, _ := json.Marshal(map[string]any{"sub": sub, "iat": time.Now().Unix(), "exp": exp.Unix()})
	body := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestVerifySSOToken(t *testing.T) {
	const secret = "shared-secret-for-portal-and-assets-32b"

	token := portalSign(secret, "admin", time.Now().Add(time.Hour))
	user, err := VerifySSOToken(secret, token)
	if err != nil || user != "admin" {
		t.Fatalf("验签失败: user=%s err=%v", user, err)
	}

	if _, err := VerifySSOToken("wrong-secret", token); err == nil {
		t.Fatal("错误密钥应验签失败")
	}

	expired := portalSign(secret, "admin", time.Now().Add(-time.Hour))
	if _, err := VerifySSOToken(secret, expired); err == nil {
		t.Fatal("过期凭证应失败")
	}

	if _, err := VerifySSOToken(secret, "not-a-jwt"); err == nil {
		t.Fatal("格式错误应失败")
	}
}
