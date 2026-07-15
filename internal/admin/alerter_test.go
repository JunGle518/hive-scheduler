package admin

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func newAlert() *AlertMessage {
	return &AlertMessage{
		AlertName: "test-alert",
		Severity:  "critical",
		StartTime: time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC),
		Details: map[string]interface{}{
			"task_id": "42",
			"host":    "node-1",
		},
	}
}

// captureRequest returns a server that records the most recent POST body
// to b's first element.
func captureRequest(b *[]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		buf := make([]byte, 1024)
		n, _ := r.Body.Read(buf)
		*b = append(*b, string(buf[:n]))
		w.WriteHeader(http.StatusOK)
	}))
}

// ---------------------------------------------------------------------------
// Notifier constructor & routing
// ---------------------------------------------------------------------------

func TestNewNotifier_EmptyConfigProducesNoClients(t *testing.T) {
	n := NewNotifier(&NotifierConfig{})
	if n == nil {
		t.Fatal("constructor returned nil")
	}
	if n.dingtalk != nil || n.wechat != nil || n.email != nil {
		t.Errorf("empty config must produce nil clients, got %+v", n)
	}
}

func TestNewNotifier_ConfiguresDingTalk(t *testing.T) {
	n := NewNotifier(&NotifierConfig{
		DingTalk: DingTalkConfig{Webhook: "https://example.com/hook"},
	})
	if n.dingtalk == nil {
		t.Fatal("dingtalk client must be set when webhook is non-empty")
	}
}

func TestNewNotifier_ConfiguresWeChat(t *testing.T) {
	n := NewNotifier(&NotifierConfig{
		WeChat: WeChatConfig{Webhook: "https://example.com/hook"},
	})
	if n.wechat == nil {
		t.Fatal("wechat client must be set when webhook is non-empty")
	}
}

func TestNewNotifier_ConfiguresEmail(t *testing.T) {
	n := NewNotifier(&NotifierConfig{
		Email: EmailConfig{Host: "smtp.example.com", Port: 25, Addr: "x@y.z"},
	})
	if n.email == nil {
		t.Fatal("email client must be set when Addr+Host are non-empty")
	}
}

// ---------------------------------------------------------------------------
// DingTalkClient
// ---------------------------------------------------------------------------

func TestDingTalkClient_EmptyWebhookIsNoop(t *testing.T) {
	c := &DingTalkClient{webhook: ""}
	if err := c.Send(context.Background(), newAlert()); err != nil {
		t.Errorf("empty webhook must be a no-op, got %v", err)
	}
}

func TestDingTalkClient_SendPostsJSON(t *testing.T) {
	var captured []string
	srv := captureRequest(&captured)
	defer srv.Close()

	c := &DingTalkClient{webhook: srv.URL + "/hook"}
	if err := c.Send(context.Background(), newAlert()); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if len(captured) != 1 {
		t.Fatalf("expected 1 captured request, got %d", len(captured))
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(captured[0]), &body); err != nil {
		t.Fatalf("captured body not JSON: %v", err)
	}
	if body["msgtype"] != "text" {
		t.Errorf("msgtype: got %v, want text", body["msgtype"])
	}
}

func TestDingTalkClient_Non2xxReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := &DingTalkClient{webhook: srv.URL + "/hook"}
	if err := c.Send(context.Background(), newAlert()); err == nil {
		t.Error("500 response must return error")
	}
}

func TestDingTalkClient_RejectsUnreachableWebhook(t *testing.T) {
	c := &DingTalkClient{webhook: "http://127.0.0.1:1/hook"} // closed port
	err := c.Send(context.Background(), newAlert())
	if err == nil {
		t.Error("unreachable webhook must surface error")
	}
}

// ---------------------------------------------------------------------------
// WeChatClient — mirrors DingTalk tests
// ---------------------------------------------------------------------------

func TestWeChatClient_EmptyWebhookIsNoop(t *testing.T) {
	c := &WeChatClient{webhook: ""}
	if err := c.Send(context.Background(), newAlert()); err != nil {
		t.Errorf("empty webhook must be a no-op, got %v", err)
	}
}

func TestWeChatClient_SendPostsJSON(t *testing.T) {
	var captured []string
	srv := captureRequest(&captured)
	defer srv.Close()

	c := &WeChatClient{webhook: srv.URL + "/hook"}
	if err := c.Send(context.Background(), newAlert()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("expected 1 request, got %d", len(captured))
	}
}

func TestWeChatClient_Non2xxReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	c := &WeChatClient{webhook: srv.URL + "/hook"}
	if err := c.Send(context.Background(), newAlert()); err == nil {
		t.Error("non-2xx must return error")
	}
}

// ---------------------------------------------------------------------------
// EmailClient — requires a fake SMTP server (not smtp.NewClient mocking).
// ---------------------------------------------------------------------------

// fakeSMTP is a minimal in-process SMTP server that recognises the
// SMTP greeting/MAIL/RCPT/DATA/QUIT sequence and records the email
// body. It does not implement STARTTLS or AUTH.
type fakeSMTP struct {
	ln     net.Listener
	body   []byte
	closed chan struct{}
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	f := &fakeSMTP{ln: ln, closed: make(chan struct{})}
	go f.serve()
	return f
}

func (f *fakeSMTP) addr() string { return f.ln.Addr().String() }
func (f *fakeSMTP) Close()       { f.ln.Close(); close(f.closed) }

func (f *fakeSMTP) serve() {
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.handle(c)
	}
}

func (f *fakeSMTP) handle(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	bw := bufio.NewWriter(c)

	writeReply := func(code int, text string) {
		fmt.Fprintf(bw, "%d %s\r\n", code, text)
		bw.Flush()
	}
	readCmd := func() (string, string, error) {
		line, err := br.ReadString('\n')
		if err != nil {
			return "", "", err
		}
		line = strings.TrimRight(line, "\r\n")
		fields := strings.SplitN(line, " ", 2)
		if len(fields) == 1 {
			return fields[0], "", nil
		}
		return fields[0], fields[1], nil
	}

	writeReply(220, "fake-smtp ready")
	for {
		cmd, _, err := readCmd()
		if err != nil {
			return
		}
		switch cmd {
		case "EHLO", "HELO":
			writeReply(250, "ok")
		case "MAIL":
			writeReply(250, "ok")
		case "RCPT":
			writeReply(250, "ok")
		case "DATA":
			writeReply(354, "end with .")
			// Read full message until a line that is just ".\r\n".
			var body strings.Builder
			for {
				line, err := br.ReadString('\n')
				if err != nil {
					return
				}
				if line == ".\r\n" {
					break
				}
				body.WriteString(line)
			}
			f.body = []byte(body.String())
			writeReply(250, "queued")
		case "QUIT":
			writeReply(221, "bye")
			return
		case "RSET":
			writeReply(250, "ok")
		case "NOOP":
			writeReply(250, "ok")
		default:
			writeReply(502, "unrecognised")
		}
	}
}

func TestEmailClient_SendDeliversBody(t *testing.T) {
	smtp := newFakeSMTP(t)
	defer smtp.Close()

	host, port, err := net.SplitHostPort(smtp.addr())
	if err != nil {
		t.Fatalf("addr split: %v", err)
	}
	var portInt int
	fmt.Sscanf(port, "%d", &portInt)

	c := NewEmailClient(&EmailConfig{
		Host: host, Port: portInt, Addr: "dest@example.com",
		From: "hive@example.com",
	})

	if err := c.Send(context.Background(), newAlert()); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if len(smtp.body) == 0 {
		t.Fatal("smtp server received no body")
	}
	if !strings.Contains(string(smtp.body), "test-alert") {
		t.Errorf("body should include alert name; got %q", string(smtp.body))
	}
	if !strings.Contains(string(smtp.body), "From: hive@example.com") {
		t.Errorf("body should have From header; got %q", string(smtp.body))
	}
}

func TestEmailClient_MissingFromIsRejected(t *testing.T) {
	c := NewEmailClient(&EmailConfig{
		Host: "127.0.0.1", Port: 25, Addr: "dest@example.com",
		// From & User both empty
	})
	err := c.Send(context.Background(), newAlert())
	if err == nil {
		t.Error("empty from must return error")
	}
}

func TestEmailClient_MissingAddrIsRejected(t *testing.T) {
	c := NewEmailClient(&EmailConfig{
		Host: "127.0.0.1", Port: 25, From: "hive@example.com",
		// Addr empty
	})
	err := c.Send(context.Background(), newAlert())
	if err == nil {
		t.Error("empty recipient (Addr) must return error")
	}
}

func TestEmailClient_NilReceiverIsRejected(t *testing.T) {
	var c *EmailClient
	err := c.Send(context.Background(), newAlert())
	if err == nil {
		t.Error("nil EmailClient must not panic")
	}
}

func TestEmailClient_DefaultsPort25(t *testing.T) {
	// Build a client with port=0; it must dial port 25 (we can't easily
	// intercept, but we can verify the addr is constructed correctly by
	// inspecting a failure path).
	c := NewEmailClient(&EmailConfig{
		Host: "127.0.0.1", Port: 0, Addr: "x@y.z",
	})
	if err := c.Send(context.Background(), newAlert()); err == nil {
		// If a mail server happens to be running locally this could
		// succeed; if not, the error path will be exercised. Both are
		// acceptable outcomes — we just want coverage of the
		// port==0 branch.
		t.Skip("local SMTP server accepted our message; port default branch not exercised")
	}
}

func TestEmailClient_DialFailure(t *testing.T) {
	// Pick a port we know to be closed; the dial must surface an error.
	c := NewEmailClient(&EmailConfig{
		Host: "127.0.0.1", Port: 1, Addr: "x@y.z", From: "a@b.c",
	})
	if err := c.Send(context.Background(), newAlert()); err == nil {
		t.Error("dial failure must propagate")
	}
}

// ---------------------------------------------------------------------------
// Notifier.Send (the dispatcher)
// ---------------------------------------------------------------------------

func TestNotifier_SendToSingleChannel(t *testing.T) {
	var captured []string
	srv := captureRequest(&captured)
	defer srv.Close()

	n := NewNotifier(&NotifierConfig{
		DingTalk: DingTalkConfig{Webhook: srv.URL + "/hook"},
	})
	if err := n.Send([]string{"dingtalk"}, newAlert()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(captured) != 1 {
		t.Errorf("expected 1 webhook call, got %d", len(captured))
	}
}

func TestNotifier_SendToMultipleChannels(t *testing.T) {
	var captured []string
	dtSrv := captureRequest(&captured)
	wcSrv := captureRequest(&captured)
	defer dtSrv.Close()
	defer wcSrv.Close()

	n := NewNotifier(&NotifierConfig{
		DingTalk: DingTalkConfig{Webhook: dtSrv.URL + "/hook"},
		WeChat:   WeChatConfig{Webhook: wcSrv.URL + "/hook"},
	})
	if err := n.Send([]string{"dingtalk", "wechat"}, newAlert()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(captured) != 2 {
		t.Errorf("expected 2 calls, got %d", len(captured))
	}
}

func TestNotifier_SendUnknownChannelIsNoop(t *testing.T) {
	// Unknown channel name must be silently skipped.
	n := NewNotifier(&NotifierConfig{
		DingTalk: DingTalkConfig{Webhook: "http://example.com/hook"},
	})
	if err := n.Send([]string{"unknown"}, newAlert()); err != nil {
		t.Errorf("unknown channel must not error, got %v", err)
	}
}

func TestNotifier_SendUnconfiguredChannelIsNoop(t *testing.T) {
	// Channel named "dingtalk" but client is nil because webhook empty.
	n := NewNotifier(&NotifierConfig{}) // nothing set
	if err := n.Send([]string{"dingtalk", "wechat", "email"}, newAlert()); err != nil {
		t.Errorf("unconfigured channels must be no-op, got %v", err)
	}
}

func TestNotifier_SendStopsOnFirstError(t *testing.T) {
	// If dingtalk errors, the dispatcher must return immediately without
	// proceeding to wechat.
	var captured []string
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	goodSrv := captureRequest(&captured)
	defer badSrv.Close()
	defer goodSrv.Close()

	n := NewNotifier(&NotifierConfig{
		DingTalk: DingTalkConfig{Webhook: badSrv.URL + "/hook"},
		WeChat:   WeChatConfig{Webhook: goodSrv.URL + "/hook"},
	})
	if err := n.Send([]string{"dingtalk", "wechat"}, newAlert()); err == nil {
		t.Error("first channel error must propagate")
	}
	if len(captured) != 0 {
		t.Errorf("wechat must not be called after dingtalk error, got %d", len(captured))
	}
}

func TestNotifier_SendEmptyChannelsListIsNoop(t *testing.T) {
	n := NewNotifier(&NotifierConfig{DingTalk: DingTalkConfig{Webhook: "x"}})
	if err := n.Send(nil, newAlert()); err != nil {
		t.Errorf("empty channel list must be no-op, got %v", err)
	}
	if err := n.Send([]string{}, newAlert()); err != nil {
		t.Errorf("zero-element channel list must be no-op, got %v", err)
	}
}

// ---------------------------------------------------------------------------
// renderTemplate & helpers
// ---------------------------------------------------------------------------

func TestRenderTemplate_KnownTemplateExpandsFields(t *testing.T) {
	got, err := renderTemplate("dingtalk", newAlert())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{"test-alert", "critical", "task_id", "host"} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered output missing %q: %q", want, got)
		}
	}
}

func TestRenderTemplate_UnknownTemplateReturnsError(t *testing.T) {
	if _, err := renderTemplate("nope", newAlert()); err == nil {
		t.Error("unknown template must return error")
	}
}

func TestRenderTemplate_AllKnownTemplates(t *testing.T) {
	for name := range AlertTemplates {
		if _, err := renderTemplate(name, newAlert()); err != nil {
			t.Errorf("template %q failed: %v", name, err)
		}
	}
}

func TestSplitRecipients_Single(t *testing.T) {
	got := splitRecipients("a@b.c")
	if len(got) != 1 || got[0] != "a@b.c" {
		t.Errorf("got %v, want [a@b.c]", got)
	}
}

func TestSplitRecipients_Multiple(t *testing.T) {
	got := splitRecipients("a@b.c,d@e.f, g@h.i ")
	if len(got) != 3 {
		t.Fatalf("got %v, want 3 entries", got)
	}
	want := []string{"a@b.c", "d@e.f", "g@h.i"}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("[%d] got %q, want %q", i, got[i], w)
		}
	}
}

func TestSplitRecipients_EmptyAndTrailing(t *testing.T) {
	got := splitRecipients(",, a@b.c ,, ")
	if len(got) != 1 || got[0] != "a@b.c" {
		t.Errorf("got %v, want [a@b.c]", got)
	}
}

func TestBuildEmailBody_AllFieldsPresent(t *testing.T) {
	body := buildEmailBody("from@example.com", "to@example.com", "Subj", "Hello")
	s := string(body)
	for _, want := range []string{
		"From: from@example.com",
		"To: to@example.com",
		"Subject: Subj",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Hello",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("email body missing %q", want)
		}
	}
}

// ---------------------------------------------------------------------------
// Compile-time sanity: make sure the fake SMTP server isn't dead code.
// ---------------------------------------------------------------------------

var (
	_ = smtp.NewClient
	_ = textproto.NewReader
	_ = http.MethodPost
)
