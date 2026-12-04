//go:build integration && livecontract

package accountintegration

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
)

var liveContractCode = regexp.MustCompile(`Your TripMind verification code is: ([0-9]{6})`)

type liveContractSMTP struct {
	listener        net.Listener
	capture         string
	recoveryCapture string
	done            chan struct{}
	mu              sync.Mutex
	rejectRecipient string
	workers         sync.WaitGroup
}

func newLiveContractSMTP(t *testing.T, capture string) *liveContractSMTP {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for test-owned SMTP: %v", err)
	}
	server := &liveContractSMTP{listener: listener, capture: capture, done: make(chan struct{})}
	go server.accept()
	t.Cleanup(func() {
		_ = listener.Close()
		<-server.done
		server.workers.Wait()
	})
	return server
}

func (s *liveContractSMTP) Address() string { return s.listener.Addr().String() }

func (s *liveContractSMTP) RejectRecipient(recipient string) {
	s.mu.Lock()
	s.rejectRecipient = recipient
	s.mu.Unlock()
}

func (s *liveContractSMTP) CaptureRecoveryAt(path string) {
	s.mu.Lock()
	s.recoveryCapture = path
	s.mu.Unlock()
}

func (s *liveContractSMTP) accept() {
	defer close(s.done)
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.workers.Add(1)
		go func() {
			defer s.workers.Done()
			s.handle(conn)
		}()
	}
}

func (s *liveContractSMTP) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	if _, err := fmt.Fprint(conn, "220 tripmind-test ESMTP\r\n"); err != nil {
		return
	}
	recipient := ""
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		switch {
		case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
			_, _ = fmt.Fprint(conn, "250 tripmind-test\r\n")
		case strings.HasPrefix(line, "MAIL FROM:"):
			_, _ = fmt.Fprint(conn, "250 sender accepted\r\n")
		case strings.HasPrefix(line, "RCPT TO:"):
			recipient = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "RCPT TO:")), "<>\r\n")
			_, _ = fmt.Fprint(conn, "250 recipient accepted\r\n")
		case strings.HasPrefix(line, "DATA"):
			_, _ = fmt.Fprint(conn, "354 send message\r\n")
			var body strings.Builder
			for {
				messageLine, readErr := reader.ReadString('\n')
				if readErr != nil {
					return
				}
				if messageLine == ".\r\n" {
					break
				}
				if strings.HasPrefix(messageLine, "..") {
					messageLine = messageLine[1:]
				}
				body.WriteString(messageLine)
			}
			s.mu.Lock()
			reject := s.rejectRecipient == recipient
			if reject {
				s.rejectRecipient = ""
			}
			recoveryCapture := s.recoveryCapture
			s.mu.Unlock()
			if reject {
				_, _ = fmt.Fprint(conn, "451 synthetic delivery failure\r\n")
				continue
			}
			message := body.String()
			match := liveContractCode.FindStringSubmatch(message)
			if !strings.HasSuffix(recipient, "@example.test") {
				_, _ = fmt.Fprint(conn, "451 test message was not capturable\r\n")
				continue
			}
			capturePath := s.capture
			var captureBody []byte
			if len(match) != 2 {
				if recoveryCapture == "" || !strings.Contains(message, "http://127.0.0.1:5173/reset-password?token=") {
					_, _ = fmt.Fprint(conn, "451 test message was not capturable\r\n")
					continue
				}
				capturePath, captureBody = recoveryCapture, []byte(message)
			} else {
				captureBody = []byte(match[1] + "\n")
			}
			if err := os.WriteFile(capturePath, captureBody, 0o600); err != nil {
				_, _ = fmt.Fprint(conn, "451 test capture failed\r\n")
				continue
			}
			_, _ = fmt.Fprint(conn, "250 test message captured\r\n")
		case strings.HasPrefix(line, "QUIT"):
			_, _ = fmt.Fprint(conn, "221 closing connection\r\n")
			return
		case strings.HasPrefix(line, "RSET"):
			recipient = ""
			_, _ = fmt.Fprint(conn, "250 reset\r\n")
		default:
			_, _ = fmt.Fprint(conn, "500 unsupported test SMTP command\r\n")
			return
		}
	}
}
