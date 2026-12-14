package mail

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestMailpitSendsToLocalSMTP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	result := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			result <- "accept"
			return
		}
		defer func() { _ = conn.Close() }()
		reader := bufio.NewReader(conn)
		_, _ = fmt.Fprint(conn, "220 localhost ESMTP\r\n")
		var content strings.Builder
		data := false
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				result <- "disconnected"
				return
			}
			if data {
				if line == ".\r\n" {
					data = false
					_, _ = fmt.Fprint(conn, "250 queued\r\n")
				} else {
					content.WriteString(line)
				}
				continue
			}
			switch {
			case strings.HasPrefix(line, "EHLO"):
				_, _ = fmt.Fprint(conn, "250 localhost\r\n")
			case strings.HasPrefix(line, "MAIL FROM:"):
				_, _ = fmt.Fprint(conn, "250 ok\r\n")
			case strings.HasPrefix(line, "RCPT TO:"):
				if !strings.Contains(line, "member@example.test") {
					result <- "wrong recipient"
					return
				}
				_, _ = fmt.Fprint(conn, "250 ok\r\n")
			case strings.HasPrefix(line, "DATA"):
				data = true
				_, _ = fmt.Fprint(conn, "354 continue\r\n")
			case strings.HasPrefix(line, "QUIT"):
				_, _ = fmt.Fprint(conn, "221 bye\r\n")
				result <- content.String()
				return
			default:
				result <- "unexpected command"
				return
			}
		}
	}()
	transport := Mailpit{Address: listener.Addr().String(), From: "TripMind <sender@example.test>"}
	sender := Delivery{send: transport.send}
	if err := sender.SendActivation(t.Context(), "member@example.test", "012345"); err != nil {
		t.Fatal("local SMTP delivery failed")
	}
	if message := <-result; !strings.Contains(message, "012345") || !strings.Contains(message, "sender@example.test") {
		t.Fatal("incorrect SMTP message")
	}
}

func TestMailpitRejectsInvalidAndCanceledDelivery(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	transport := Mailpit{Address: listener.Addr().String(), From: "sender@example.test"}
	sender := Delivery{send: transport.send}
	for _, tc := range []struct{ recipient, code string }{{"member@example.test\r\nBcc: other@example.test", "012345"}, {"member@example.test", "012345\r\nInjected: yes"}} {
		if err := sender.SendActivation(t.Context(), tc.recipient, tc.code); err == nil || strings.Contains(err.Error(), tc.code) {
			t.Fatal("invalid delivery accepted or error leaked code")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := sender.SendActivation(ctx, "member@example.test", "012345"); err == nil {
		t.Fatal("canceled delivery accepted")
	}
	if err := listener.(*net.TCPListener).SetDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	conn, err := listener.Accept()
	if err == nil {
		_ = conn.Close()
		t.Fatal("invalid or canceled request connected")
	}
}

func TestMailpitSendsPasswordRecoveryLink(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	result := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			result <- "accept failed"
			return
		}
		defer func() { _ = conn.Close() }()
		reader := bufio.NewReader(conn)
		_, _ = fmt.Fprint(conn, "220 localhost ESMTP\r\n")
		var message strings.Builder
		inData := false
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				result <- "disconnected"
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					_, _ = fmt.Fprint(conn, "250 queued\r\n")
				} else {
					message.WriteString(line)
				}
				continue
			}
			switch {
			case strings.HasPrefix(line, "EHLO"):
				_, _ = fmt.Fprint(conn, "250 localhost\r\n")
			case strings.HasPrefix(line, "MAIL FROM:"), strings.HasPrefix(line, "RCPT TO:"):
				_, _ = fmt.Fprint(conn, "250 ok\r\n")
			case strings.HasPrefix(line, "DATA"):
				inData = true
				_, _ = fmt.Fprint(conn, "354 continue\r\n")
			case strings.HasPrefix(line, "QUIT"):
				_, _ = fmt.Fprint(conn, "221 bye\r\n")
				result <- message.String()
				return
			default:
				result <- "unexpected SMTP command"
				return
			}
		}
	}()
	link := "https://tripmind.example/reset-password?token=synthetic-token"
	transport := Mailpit{Address: listener.Addr().String(), From: "TripMind <sender@example.test>"}
	sender := Delivery{send: transport.send}
	if err := sender.SendPasswordRecovery(t.Context(), "member@example.test", link); err != nil {
		t.Fatal("local SMTP delivery failed")
	}
	message := <-result
	if !strings.Contains(message, "Reset your TripMind password") || !strings.Contains(message, link) || !strings.Contains(message, "member@example.test") {
		t.Fatalf("incorrect recovery email: %q", message)
	}
}
