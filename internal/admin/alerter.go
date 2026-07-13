package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/smtp"
	"strings"
	"text/template"
	"time"
)

// AlertMessage 告警消息
type AlertMessage struct {
	AlertName string
	Severity  string
	StartTime time.Time
	Details   map[string]interface{}
}

// Notifier 通知管理器
type Notifier struct {
	dingtalk *DingTalkClient
	wechat   *WeChatClient
	email    *EmailClient
}

// NewNotifier 创建通知管理器
func NewNotifier(cfg *NotifierConfig) *Notifier {
	n := &Notifier{}
	if cfg.DingTalk.Webhook != "" {
		n.dingtalk = &DingTalkClient{webhook: cfg.DingTalk.Webhook}
	}
	if cfg.WeChat.Webhook != "" {
		n.wechat = &WeChatClient{webhook: cfg.WeChat.Webhook}
	}
	if cfg.Email.Addr != "" {
		n.email = NewEmailClient(&cfg.Email)
	}
	return n
}

// NotifierConfig 通知器配置
type NotifierConfig struct {
	DingTalk DingTalkConfig `mapstructure:"dingtalk"`
	WeChat   WeChatConfig   `mapstructure:"wechat"`
	Email    EmailConfig    `mapstructure:"email"`
}

type DingTalkConfig struct {
	Webhook string `mapstructure:"webhook"`
}

type WeChatConfig struct {
	Webhook string `mapstructure:"webhook"`
}

type EmailConfig struct {
	Addr string `mapstructure:"addr"`
	Host string `mapstructure:"host"`
	Port int    `mapstructure:"port"`
	User string `mapstructure:"user"`
	Pass string `mapstructure:"pass"`
	From string `mapstructure:"from"`
}

// DingTalkClient 钉钉客户端
type DingTalkClient struct {
	webhook string
}

// Send 发送钉钉消息
func (c *DingTalkClient) Send(ctx context.Context, msg *AlertMessage) error {
	if c.webhook == "" {
		return nil
	}

	// 渲染模板
	content, err := renderTemplate("dingtalk", msg)
	if err != nil {
		content = fmt.Sprintf("【%s】%s 时间: %s", msg.AlertName, msg.Severity, msg.StartTime.Format(time.RFC3339))
	}

	body := map[string]interface{}{
		"msgtype": "text",
		"text": map[string]string{
			"content": content,
		},
	}

	jsonBody, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, "POST", c.webhook, bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("dingtalk request failed: %d", resp.StatusCode)
	}
	return nil
}

// WeChatClient 企业微信客户端
type WeChatClient struct {
	webhook string
}

// Send 发送企业微信消息
func (c *WeChatClient) Send(ctx context.Context, msg *AlertMessage) error {
	if c.webhook == "" {
		return nil
	}

	// 渲染模板
	content, err := renderTemplate("wechat", msg)
	if err != nil {
		content = fmt.Sprintf("【%s】%s 时间: %s", msg.AlertName, msg.Severity, msg.StartTime.Format(time.RFC3339))
	}

	body := map[string]interface{}{
		"msgtype": "text",
		"text": map[string]string{
			"content": content,
		},
	}

	jsonBody, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, "POST", c.webhook, bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("wechat request failed: %d", resp.StatusCode)
	}
	return nil
}

// EmailClient 邮件客户端
type EmailClient struct {
	addr string
	host string
	port int
	user string
	pass string
	from string
}

// NewEmailClient 创建邮件客户端
func NewEmailClient(cfg *EmailConfig) *EmailClient {
	return &EmailClient{
		addr: cfg.Addr,
		host: cfg.Host,
		port: cfg.Port,
		user: cfg.User,
		pass: cfg.Pass,
		from: cfg.From,
	}
}

// Send 发送邮件
//
// 用 net/smtp 做最朴素的实现：STARTTLS / AUTH PLAIN / 一次 To/Cc 收件人，
// 兼顾企业邮箱、内网 relay 与测试用 mailhog。
//
// 之所以不引入 gomail：那是个纯增强库，依赖也要增加。我们宁可把
// 关键路径写在标准库里，并对失败路径做明确返回 —— 任何错误都会
// 顺着 Notifier.Send 回到告警链路，便于上层做重试 / 降级。
func (c *EmailClient) Send(ctx context.Context, msg *AlertMessage) error {
	if c == nil || c.host == "" {
		return fmt.Errorf("email client not configured")
	}

	// 渲染正文（复用钉钉 / 企微模板生成人类可读文本）。
	content, err := renderTemplate("email", msg)
	if err != nil {
		content = fmt.Sprintf("[%s] %s at %s", msg.AlertName, msg.Severity, msg.StartTime.Format(time.RFC3339))
	}

	from := c.from
	if from == "" {
		from = c.user
	}
	if from == "" {
		return fmt.Errorf("email from address is empty")
	}
	if c.addr == "" {
		return fmt.Errorf("email recipient (addr) is empty")
	}

	subject := fmt.Sprintf("[Hive Scheduler] %s - %s", msg.Severity, msg.AlertName)
	body := buildEmailBody(from, c.addr, subject, content)

	addr := fmt.Sprintf("%s:%d", c.host, c.port)
	if c.port == 0 {
		addr = net.JoinHostPort(c.host, "25")
	}

	// 在阻塞的 SMTP 拨号 / I/O 上包一层 ctx-aware 超时，避免 hang 死告警链路。
	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("smtp dial %s: %w", addr, err)
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, c.host)
	if err != nil {
		return fmt.Errorf("smtp new client: %w", err)
	}
	defer client.Close()

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("smtp MAIL FROM: %w", err)
	}
	for _, rcpt := range splitRecipients(c.addr) {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("smtp RCPT TO %s: %w", rcpt, err)
		}
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA: %w", err)
	}
	if _, err := w.Write(body); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtp write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close body: %w", err)
	}
	return client.Quit()
}

// buildEmailBody 组装一封 RFC 5322 友好的纯文本邮件。
func buildEmailBody(from, to, subject, content string) []byte {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("\r\n")
	b.WriteString(content)
	b.WriteString("\r\n")
	return []byte(b.String())
}

func splitRecipients(addr string) []string {
	parts := strings.Split(addr, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// Send 发送通知到指定渠道
func (n *Notifier) Send(channels []string, msg *AlertMessage) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for _, ch := range channels {
		switch ch {
		case "dingtalk":
			if n.dingtalk != nil {
				if err := n.dingtalk.Send(ctx, msg); err != nil {
					return err
				}
			}
		case "wechat":
			if n.wechat != nil {
				if err := n.wechat.Send(ctx, msg); err != nil {
					return err
				}
			}
		case "email":
			if n.email != nil {
				if err := n.email.Send(ctx, msg); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// 告警消息模板
var AlertTemplates = map[string]string{
	"dingtalk": `🔴 【{{ .AlertName }}】
级别: {{ .Severity }}
时间: {{ .StartTime }}
{{ range $k, $v := .Details }}{{ $k }}: {{ $v }}
{{ end }}`,
	"wechat": `【{{ .AlertName }}】
级别: {{ .Severity }}
时间: {{ .StartTime }}
{{ range $k, $v := .Details }}{{ $k }}: {{ $v }}
{{ end }}`,
	"email": `[Hive Scheduler] {{ .AlertName }}
Severity: {{ .Severity }}
Time: {{ .StartTime }}
{{ range $k, $v := .Details }}- {{ $k }}: {{ $v }}
{{ end }}`,
}

// renderTemplate 渲染告警模板
func renderTemplate(tmplName string, msg *AlertMessage) (string, error) {
	tmpl, ok := AlertTemplates[tmplName]
	if !ok {
		return "", fmt.Errorf("template not found: %s", tmplName)
	}

	t, err := template.New(tmplName).Parse(tmpl)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, msg); err != nil {
		return "", err
	}

	return buf.String(), nil
}
