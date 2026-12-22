// Package mail SMTP 邮件发送（隐式 TLS，465 端口，阿里企业邮）。
//
// 账号密码从配置文件读取，不写进代码（config.yaml 不入库）。
package mail

import (
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Sender 邮件发送器。
type Sender struct {
	Host     string
	Port     int
	From     string
	Password string
}

// New 创建发送器。
func New(host string, port int, from, password string) *Sender {
	return &Sender{Host: host, Port: port, From: from, Password: password}
}

// Enabled 是否配置了可用的邮件账号。
func (s *Sender) Enabled() bool {
	return s != nil && s.Host != "" && s.From != "" && s.Password != ""
}

// splitRecipients 拆分逗号分隔的收件人。
func splitRecipients(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// SendHTML 发送 HTML 正文邮件。
func (s *Sender) SendHTML(subject, htmlBody, toList string) error {
	if s.From == "" || s.Password == "" {
		return errors.New("邮件账号未配置（config.yaml mail.from / mail.password）")
	}
	recipients := splitRecipients(toList)
	if len(recipients) == 0 {
		return errors.New("收件人为空")
	}

	addr := net.JoinHostPort(s.Host, fmt.Sprintf("%d", s.Port))
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second}, "tcp", addr,
		&tls.Config{ServerName: s.Host})
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()

	if err := c.Auth(smtp.PlainAuth("", s.From, s.Password, s.Host)); err != nil {
		return fmt.Errorf("SMTP 认证失败: %w", err)
	}
	if err := c.Mail(s.From); err != nil {
		return err
	}
	for _, rcpt := range recipients {
		if err := c.Rcpt(rcpt); err != nil {
			return fmt.Errorf("收件人 %s 被拒: %w", rcpt, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}

	// 正文 base64 编码（RFC 2045 每 76 字符折行）
	encoded := base64.StdEncoding.EncodeToString([]byte(htmlBody))
	var body strings.Builder
	for i := 0; i < len(encoded); i += 76 {
		end := i + 76
		if end > len(encoded) {
			end = len(encoded)
		}
		body.WriteString(encoded[i:end])
		body.WriteString("\r\n")
	}

	msg := "From: " + s.From + "\r\n" +
		"To: " + strings.Join(recipients, ",") + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/html; charset=\"utf-8\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n" +
		"\r\n" +
		body.String()

	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
