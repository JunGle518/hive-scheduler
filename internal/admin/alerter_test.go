package admin

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSplitRecipients(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"a@x.com", []string{"a@x.com"}},
		{"a@x.com, b@x.com", []string{"a@x.com", "b@x.com"}},
		{"a@x.com,, b@x.com ", []string{"a@x.com", "b@x.com"}},
		{"", nil},
		{"   ", nil},
	}
	for _, tc := range cases {
		got := splitRecipients(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("splitRecipients(%q): got %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("splitRecipients(%q)[%d]: got %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
}

func TestBuildEmailBody(t *testing.T) {
	body := string(buildEmailBody("hive@x.com", "ops@x.com", "[Hive] P0", "hello"))
	mustContain := []string{
		"From: hive@x.com",
		"To: ops@x.com",
		"Subject: [Hive] P0",
		"Content-Type: text/plain; charset=UTF-8",
		"hello",
	}
	for _, s := range mustContain {
		if !strings.Contains(body, s) {
			t.Errorf("body missing %q\n---body---\n%s", s, body)
		}
	}
}

func TestEmailClient_NotConfigured(t *testing.T) {
	c := &EmailClient{}
	err := c.Send(context.Background(), &AlertMessage{
		AlertName: "test",
		Severity:  "P0",
		StartTime: time.Now(),
	})
	if err == nil {
		t.Fatal("expected error when host is empty")
	}
	if !strings.Contains(err.Error(), "not configured") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestEmailClient_EmptyFrom(t *testing.T) {
	c := &EmailClient{host: "127.0.0.1", port: 25, addr: "x@y.com"}
	err := c.Send(context.Background(), &AlertMessage{AlertName: "x"})
	if err == nil {
		t.Fatal("expected error when from is empty")
	}
	if !strings.Contains(err.Error(), "from") {
		t.Errorf("expected from-related error, got %v", err)
	}
}

func TestEmailClient_EmptyRecipient(t *testing.T) {
	c := &EmailClient{host: "127.0.0.1", port: 25, from: "hive@x.com"}
	err := c.Send(context.Background(), &AlertMessage{AlertName: "x"})
	if err == nil {
		t.Fatal("expected error when recipient is empty")
	}
	if !strings.Contains(err.Error(), "recipient") {
		t.Errorf("expected recipient-related error, got %v", err)
	}
}

// fakeSMTP serves a minimal RFC 5321 SMTP conversation on a real TCP port.
// It accepts one connection, then drives a HELO/MAIL/RCPT/DATA/QUIT dialog
// and writes the captured client transcript to a channel for the test to
// assert against. Run with `go test -short` to skip.
type fakeSMTP struct {
	ln         net.Listener
	transcript chan string
	once       sync.Once
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	f := &fakeSMTP{
		ln:         ln,
		transcript: make(chan string, 1),
	}
	go f.serve()
	return f
}

func (f *fakeSMTP) Close() {
	f.once.Do(func() { _ = f.ln.Close() })
}

func (f *fakeSMTP) addr() string {
	return f.ln.Addr().String()
}

func (f *fakeSMTP) serve() {
	defer close(f.transcript)
	conn, err := f.ln.Accept()
	if err != nil {
		return
	}
	defer conn.Close()

	br := bufio.NewReader(conn)
	bw := bufio.NewWriter(conn)

	// 220 greeting
	_, _ = bw.WriteString("220 hive-test ready\r\n")
	_ = bw.Flush()

	var buf strings.Builder
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			break
		}
		buf.WriteString(line)
		cmd := strings.ToUpper(strings.TrimSpace(line))

		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			_, _ = fmt.Fprintf(bw, "250-hive-test\r\n250 OK\r\n")
		case strings.HasPrefix(cmd, "MAIL"):
			_, _ = fmt.Fprintf(bw, "250 MAIL ok\r\n")
		case strings.HasPrefix(cmd, "RCPT"):
			_, _ = fmt.Fprintf(bw, "250 RCPT ok\r\n")
		case strings.HasPrefix(cmd, "DATA"):
			_, _ = fmt.Fprintf(bw, "354 send data\r\n")
			_ = bw.Flush()
			// Read until "\r\n.\r\n".
			for {
				body, err := br.ReadString('\n')
				if err != nil {
					if err == io.EOF {
						break
					}
					return
				}
				buf.WriteString(body)
				if body == ".\r\n" || body == "\r\n.\r\n" {
					break
				}
			}
			_, _ = fmt.Fprintf(bw, "250 queued\r\n")
		case strings.HasPrefix(cmd, "QUIT"):
			_, _ = fmt.Fprintf(bw, "221 bye\r\n")
			_ = bw.Flush()
			f.transcript <- buf.String()
			return
		case cmd == "RSET":
			_, _ = fmt.Fprintf(bw, "250 OK\r\n")
		case cmd == "NOOP":
			_, _ = fmt.Fprintf(bw, "250 OK\r\n")
		default:
			_, _ = fmt.Fprintf(bw, "500 unrecognised\r\n")
		}
		_ = bw.Flush()
	}
	f.transcript <- buf.String()
}

func portFromAddr(addr string) int {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		panic(err)
	}
	var n int
	for _, c := range p {
		if c < '0' || c > '9' {
			panic("non-numeric port")
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// TestEmailClient_SendOK verifies the SMTP handshake against a fake server.
func TestEmailClient_SendOK(t *testing.T) {
	if testing.Short() {
		t.Skip("skip fake SMTP in -short mode")
	}
	f := newFakeSMTP(t)
	defer f.Close()

	c := &EmailClient{
		host: "127.0.0.1",
		port: portFromAddr(f.addr()),
		from: "hive@x.com",
		user: "hive@x.com",
		addr: "ops@x.com,oncall@x.com",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Send(ctx, &AlertMessage{
		AlertName: "TestAlert",
		Severity:  "P0",
		StartTime: time.Now(),
		Details:   map[string]interface{}{"k": "v"},
	}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	select {
	case tr := <-f.transcript:
		must := []string{
			"MAIL FROM:<hive@x.com>",
			"RCPT TO:<ops@x.com>",
			"RCPT TO:<oncall@x.com>",
			"Subject: [Hive Scheduler] P0 - TestAlert",
			"TestAlert",
			"Severity: P0",
		}
		for _, w := range must {
			if !strings.Contains(tr, w) {
				t.Errorf("transcript missing %q\n---transcript---\n%s", w, tr)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fake SMTP server did not complete")
	}
}

// TestEmailClient_DialFailure ensures a connection failure surfaces as an
// error (no silent success like the previous stub implementation).
func TestEmailClient_DialFailure(t *testing.T) {
	// Bind a listener then close it immediately to get a guaranteed-free port.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	c := &EmailClient{
		host: "127.0.0.1",
		port: portFromAddr(addr),
		from: "hive@x.com",
		addr: "ops@x.com",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = c.Send(ctx, &AlertMessage{AlertName: "x", Severity: "P0", StartTime: time.Now()})
	if err == nil {
		t.Fatal("expected error when SMTP server unreachable")
	}
}

// Compile-time check that we still depend on net/smtp through Send() — the
// whole point of this refactor is to exercise the real package.
var _ = smtp.NewClient