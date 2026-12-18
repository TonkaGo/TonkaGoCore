package mail

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRenderRFC822ASCII(t *testing.T) {
	raw := string(renderRFC822(Message{
		From: "from@example.com", To: []string{"to@example.com"},
		Subject: "Hello", HTMLBody: "<p>Hallo</p>",
	}))
	for _, want := range []string{
		"From: from@example.com",
		"To: to@example.com",
		"Subject: Hello",
		"Content-Type: text/html",
	} {
		if !contains(raw, want) {
			t.Fatalf("header %q missing in %q", want, raw)
		}
	}
}

func TestSMTPHonorsContextDuringGreeting(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		buffer := make([]byte, 1)
		_, _ = conn.Read(buffer)
	}()
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	err = NewSender().Send(ctx, Config{Host: host, Port: port}, Message{From: "a@example.test", To: []string{"b@example.test"}})
	if err == nil {
		t.Fatal("SMTP greeting did not stop on cancellation")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("SMTP connection did not close")
	}
}

func TestEncodeHeaderWord(t *testing.T) {
	if got := encodeHeaderWord("plain"); got != "plain" {
		t.Fatalf("ascii = %q", got)
	}
	if got := encodeHeaderWord("Grüße"); got != "=?utf-8?B?R3LDvMOfZQ==?=" {
		t.Fatalf("utf8 = %q", got)
	}
}

func TestSMTPDeliveryOutcome(t *testing.T) {
	for _, tt := range []struct {
		name        string
		reply       string
		quitReply   string
		wantError   bool
		wantUnknown bool
	}{
		{name: "accepted", reply: "250 accepted", quitReply: "221 bye"},
		{name: "accepted but quit disconnected", reply: "250 accepted"},
		{name: "explicitly rejected", reply: "550 rejected", wantError: true},
		{name: "acknowledgement lost", wantError: true, wantUnknown: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = listener.Close() }()
			done := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					done <- err
					return
				}
				defer func() { _ = conn.Close() }()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				reader := bufio.NewReader(conn)
				write := func(line string) error {
					_, err := fmt.Fprintf(conn, "%s\r\n", line)
					return err
				}
				if err := write("220 localhost"); err != nil {
					done <- err
					return
				}
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						done <- err
						return
					}
					switch {
					case strings.HasPrefix(line, "EHLO "):
						err = write("250 localhost")
					case strings.HasPrefix(line, "MAIL "), strings.HasPrefix(line, "RCPT "):
						err = write("250 ok")
					case strings.HasPrefix(line, "DATA"):
						if err = write("354 continue"); err != nil {
							done <- err
							return
						}
						for {
							line, err = reader.ReadString('\n')
							if err != nil || line == ".\r\n" {
								break
							}
						}
						if err != nil {
							done <- err
							return
						}
						if tt.reply == "" {
							done <- nil
							return
						}
						err = write(tt.reply)
						if tt.wantError {
							done <- err
							return
						}
					case strings.HasPrefix(line, "QUIT"):
						if tt.quitReply != "" {
							err = write(tt.quitReply)
						}
						done <- err
						return
					default:
						done <- fmt.Errorf("unexpected SMTP command %q", line)
						return
					}
					if err != nil {
						done <- err
						return
					}
				}
			}()
			host, portText, err := net.SplitHostPort(listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.Atoi(portText)
			if err != nil {
				t.Fatal(err)
			}
			err = NewSender().Send(context.Background(), Config{Host: host, Port: port}, Message{
				From: "sender@example.test", To: []string{"recipient@example.test"}, HTMLBody: "<p>Test</p>",
			})
			if (err != nil) != tt.wantError {
				t.Fatalf("Send error = %v, wantError %v", err, tt.wantError)
			}
			var unknown *DeliveryUnknown
			if errors.As(err, &unknown) != tt.wantUnknown {
				t.Fatalf("Send error = %v, wantUnknown %v", err, tt.wantUnknown)
			}
			if err := <-done; err != nil {
				t.Fatalf("fake SMTP: %v", err)
			}
		})
	}
}

func contains(haystack, needle string) bool {
	return len(needle) > 0 && len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func TestRenderRFC822Attachments(t *testing.T) {
	raw := string(renderRFC822(Message{
		From: "a@example.com", To: []string{"b@example.com"}, Subject: "Hi", HTMLBody: "<p>x</p>",
		Attachments: []Attachment{{Filename: "Lebens\"lauf\r\n.pdf", ContentType: "application/pdf", Data: []byte("%PDF-1")}},
	}))
	for _, want := range []string{"multipart/mixed; boundary=\"tonkago-", "Content-Disposition: attachment; filename=\"Lebenslauf.pdf\"", "JVBERi0x"} {
		if !strings.Contains(raw, want) {
			t.Errorf("message misses %q:\n%s", want, raw)
		}
	}
}

func TestRenderRFC822DeliveryHeaders(t *testing.T) {
	raw := string(renderRFC822(Message{
		From: "News <news@example.com>", To: []string{"to@example.com"}, Subject: "Hi", HTMLBody: "x",
		ListUnsubscribe: "https://example.com/u?token=a",
	}))
	for _, want := range []string{
		"\r\nDate: ", "@example.com>\r\n", "\r\nMessage-ID: <",
		"\r\nList-Unsubscribe: <https://example.com/u?token=a>\r\n",
		"\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("header %q missing in %q", want, raw)
		}
	}
	for _, target := range []string{"", "mailto:a@example.com", "/u", "https://example.com/>\r\nBcc: x@example.com"} {
		raw := string(renderRFC822(Message{From: "a@example.com", To: []string{"b@example.com"}, ListUnsubscribe: target}))
		if strings.Contains(raw, "List-Unsubscribe") || strings.Contains(raw, "Bcc") {
			t.Errorf("target %q reached the header: %q", target, raw)
		}
	}
}
