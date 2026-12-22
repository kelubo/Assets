// Package config 定义 Assets 各组件共享的配置结构。
package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config 全局配置，对应 configs/config.yaml。
type Config struct {
	Server ServerConfig `yaml:"server"`
	MySQL  MySQLConfig  `yaml:"mysql"`
	Auth   AuthConfig   `yaml:"auth"`
	SSO    SSOConfig    `yaml:"sso"`
	Mail   MailConfig   `yaml:"mail"`
	Job    JobConfig    `yaml:"job"`
}

// SSOConfig 门户单点登录参数。jwt_secret 与 PORTAL 的 auth.jwt_secret 必须一致。
// 留空则 SSO 桥接关闭，只保留本地账号登录。
type SSOConfig struct {
	JWTSecret  string `yaml:"jwt_secret"`
	CookieName string `yaml:"cookie_name"`
}

// Enabled 是否启用 SSO 桥接。
func (s SSOConfig) Enabled() bool { return strings.TrimSpace(s.JWTSecret) != "" }

// MailConfig 到期告警邮件发送参数（SMTP 隐式 TLS）。
type MailConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	From     string `yaml:"from"`
	Password string `yaml:"password"`
}

// Enabled 是否配置了可用的邮件发送。
func (m MailConfig) Enabled() bool {
	return m.Host != "" && m.From != "" && m.Password != ""
}

// JobConfig 定时任务参数。
type JobConfig struct {
	WarrantyCheckHour   int `yaml:"warranty_check_hour"`
	WarrantyCheckMinute int `yaml:"warranty_check_minute"`
}

// ServerConfig HTTP API 参数。前端由 Nginx 托管，/api 反向代理到该服务。
type ServerConfig struct {
	Listen string `yaml:"listen"`
}

// MySQLConfig 数据库连接参数。
type MySQLConfig struct {
	DSN             string `yaml:"dsn"`
	MaxOpenConns    int    `yaml:"max_open_conns"`
	MaxIdleConns    int    `yaml:"max_idle_conns"`
	ConnMaxLifetime int    `yaml:"conn_max_lifetime_minutes"`
}

// AuthConfig 登录验证配置。Provider 决定认证后端（local/ldap，预留 ldap）。
type AuthConfig struct {
	Provider        string     `yaml:"provider"`
	SessionTTLHours int        `yaml:"session_ttl_hours"`
	Users           []AuthUser `yaml:"users"`
	LDAP            LDAPConfig `yaml:"ldap"`
}

// AuthUser 本地账号。密码只保存 PBKDF2 哈希，不保存明文。
type AuthUser struct {
	Username     string `yaml:"username" json:"username"`
	PasswordHash string `yaml:"password_hash" json:"-"`
}

// LDAPConfig LDAP 认证参数占位。阶段 A 落地后填入并实现 LDAPProvider。
type LDAPConfig struct {
	Enabled    bool   `yaml:"enabled"`
	Host       string `yaml:"host"`
	Port       int    `yaml:"port"`
	BaseDN     string `yaml:"base_dn"`
	BindDN     string `yaml:"bind_dn"`
	BindPassword string `yaml:"bind_password"`
	UserFilter string `yaml:"user_filter"`
}

// Load 从指定路径加载 YAML 配置。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置 %s 失败: %w", path, err)
	}
	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("解析配置 %s 失败: %w", path, err)
	}
	if cfg.Server.Listen == "" {
		cfg.Server.Listen = "127.0.0.1:8085"
	}
	if cfg.Auth.Provider == "" {
		cfg.Auth.Provider = "local"
	}
	if cfg.SSO.CookieName == "" {
		cfg.SSO.CookieName = "portal_sso"
	}
	if cfg.Job.WarrantyCheckHour == 0 && cfg.Job.WarrantyCheckMinute == 0 {
		cfg.Job.WarrantyCheckHour = 8
		cfg.Job.WarrantyCheckMinute = 30
	}
	return cfg, nil
}
