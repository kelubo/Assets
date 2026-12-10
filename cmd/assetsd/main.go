// assetsd 是固定资产管理系统的后端进程：加载配置、连接 MySQL、启动 HTTP API。
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"assets/internal/api"
	"assets/internal/auth"
	"assets/internal/config"
	"assets/internal/store"
)

// printPasswordHash 从标准输入读取明文密码，输出可写入配置的哈希。
func printPasswordHash(in io.Reader, out io.Writer) error {
	data, err := io.ReadAll(io.LimitReader(in, 4096))
	if err != nil {
		return err
	}
	password := strings.TrimRight(string(data), "\r\n")
	if password == "" {
		return fmt.Errorf("密码不能为空")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, hash)
	return err
}

// buildManager 依据配置构造认证管理器。provider 仅 local/ldap 两种，未知值报错。
func buildManager(cfg config.AuthConfig) (*auth.Manager, error) {
	var provider auth.Provider
	switch strings.ToLower(cfg.Provider) {
	case "local":
		users := make([]struct{ Username, PasswordHash string }, 0, len(cfg.Users))
		for _, u := range cfg.Users {
			users = append(users, struct{ Username, PasswordHash string }{u.Username, u.PasswordHash})
		}
		p, err := auth.NewLocalProvider(users)
		if err != nil {
			return nil, err
		}
		provider = p
	case "ldap":
		provider = &auth.LDAPProvider{}
	default:
		return nil, fmt.Errorf("未知认证后端: %s（仅支持 local/ldap）", cfg.Provider)
	}
	enabled := provider.Name() == "local" && len(cfg.Users) > 0
	return auth.NewManager(provider, enabled, cfg.SessionTTLHours), nil
}

func main() {
	configPath := flag.String("config", "configs/config.yaml", "配置文件路径")
	hashPassword := flag.Bool("hash-password", false, "从标准输入读取明文密码并输出哈希后退出")
	flag.Parse()

	if *hashPassword {
		if err := printPasswordHash(os.Stdin, os.Stdout); err != nil {
			log.Fatalf("生成密码哈希失败: %v", err)
		}
		return
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	st, err := store.Open(cfg.MySQL)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	defer st.Close()

	mgr, err := buildManager(cfg.Auth)
	if err != nil {
		log.Fatalf("初始化认证失败: %v", err)
	}
	srv, err := api.Start(cfg, st, mgr)
	if err != nil {
		log.Fatalf("启动 HTTP API 失败: %v", err)
	}
	defer srv.Stop()

	log.Printf("Assets 启动完成")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Printf("收到退出信号，正在关闭")
}
