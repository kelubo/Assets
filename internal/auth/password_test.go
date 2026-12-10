package auth

import (
	"testing"
)

func TestHashPasswordAndVerify(t *testing.T) {
	hash, err := HashPassword("Admin@123456")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if hash == "Admin@123456" {
		t.Fatal("哈希结果不能等于明文")
	}
	if !VerifyPassword(hash, "Admin@123456") {
		t.Fatal("正确密码应校验通过")
	}
	if VerifyPassword(hash, "wrong") {
		t.Fatal("错误密码不应校验通过")
	}
	if VerifyPassword("not-a-hash", "Admin@123456") {
		t.Fatal("非法哈希格式应返回 false")
	}
}

func TestLocalProviderVerify(t *testing.T) {
	hash, _ := HashPassword("secret-pass")
	p, err := NewLocalProvider([]struct{ Username, PasswordHash string }{
		{Username: "admin", PasswordHash: hash},
		{Username: "  ", PasswordHash: hash},
		{Username: "nopass", PasswordHash: ""},
	})
	if err != nil {
		t.Fatalf("NewLocalProvider() error = %v", err)
	}
	if p.UserCount() != 1 {
		t.Fatalf("有效用户数 = %d, want 1", p.UserCount())
	}
	if ok, _ := p.Verify("admin", "secret-pass"); !ok {
		t.Fatal("正确账号密码应通过")
	}
	if ok, _ := p.Verify("admin", "wrong"); ok {
		t.Fatal("错误密码不应通过")
	}
	if ok, _ := p.Verify("nobody", "secret-pass"); ok {
		t.Fatal("不存在的用户不应通过")
	}
}

func TestSessionLifecycle(t *testing.T) {
	m := NewManager(&LDAPProvider{}, true, 1)
	token, _, err := m.StartSession("admin")
	if err != nil {
		t.Fatalf("StartSession() error = %v", err)
	}
	if username, _, ok := m.Validate(token); !ok || username != "admin" {
		t.Fatalf("Validate() 失败")
	}
	m.Logout(token)
	if _, _, ok := m.Validate(token); ok {
		t.Fatal("注销后令牌应失效")
	}
}
