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
	"assets/internal/mail"
	"assets/internal/store"
	"assets/internal/warranty"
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

// yesno 布尔转中文文案（日志用）。
func yesno(b bool) string {
	if b {
		return "已配置"
	}
	return "未配置，将跳过发送"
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

	// 硬件维保（保外）到期每日邮件告警。未配置邮件时 job 自行跳过。
	sender := mail.New(cfg.Mail.Host, cfg.Mail.Port, cfg.Mail.From, cfg.Mail.Password)
	wj := warranty.New(st, sender, cfg.Job.WarrantyCheckHour, cfg.Job.WarrantyCheckMinute)
	go wj.Start()
	log.Printf("维保到期告警已启动（每日 %02d:%02d；邮件%s）",
		cfg.Job.WarrantyCheckHour, cfg.Job.WarrantyCheckMinute, yesno(sender.Enabled()))

	log.Printf("Assets 启动完成")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Printf("收到退出信号，正在关闭")
}
