package main

import (
	"bufio"
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"
)

var (
	activationCodePattern         = regexp.MustCompile(`Your TripMind verification code is: ([0-9]{6})`)
	recoveryLinkPattern           = regexp.MustCompile(`https?://[^\s<>"]+/reset-password\?token=[^\s<>"]+`)
	businessInvitationLinkPattern = regexp.MustCompile(`https?://[^\s<>"]+/business-invitations/activate\?token=[^\s<>"]+`)
)

type capturedEmail struct {
	Code                   string `json:"code,omitempty"`
	RecoveryLink           string `json:"recoveryLink,omitempty"`
	BusinessInvitationLink string `json:"businessInvitationLink,omitempty"`
	MessageCount           int    `json:"messageCount"`
	LastBody               string `json:"lastBody,omitempty"`
}

type smtpCapture struct {
	listener net.Listener
	done     chan struct{}
	workers  sync.WaitGroup

	mu       sync.Mutex
	latest   map[string]capturedEmail
	rejected map[string]bool
}

func startSMTPCapture() (*smtpCapture, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen smtp capture: %w", err)
	}
	s := &smtpCapture{
		listener: listener,
		done:     make(chan struct{}),
		latest:   make(map[string]capturedEmail),
		rejected: make(map[string]bool),
	}
	go s.accept()
	return s, nil
}

func (s *smtpCapture) Address() string {
	return s.listener.Addr().String()
}

func (s *smtpCapture) Latest(email string) capturedEmail {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latest[strings.ToLower(strings.TrimSpace(email))]
}

func (s *smtpCapture) RejectNext(email string, reject bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(email))
	if reject {
		s.rejected[key] = true
		return
	}
	delete(s.rejected, key)
}

func (s *smtpCapture) consumeRejection(email string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(email))
	if s.rejected[key] {
		delete(s.rejected, key)
		return true
	}
	return false
}

func (s *smtpCapture) Close() error {
	err := s.listener.Close()
	<-s.done
	s.workers.Wait()
	return err
}

func (s *smtpCapture) accept() {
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

func (s *smtpCapture) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	if _, err := fmt.Fprint(conn, "220 tripmind-journey ESMTP\r\n"); err != nil {
		return
	}
	var recipients []string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		trimmed := strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(trimmed)
		switch {
		case strings.HasPrefix(upper, "EHLO "), strings.HasPrefix(upper, "HELO "):
			_, _ = fmt.Fprint(conn, "250 tripmind-journey\r\n")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			recipients = nil
			_, _ = fmt.Fprint(conn, "250 OK\r\n")
		case strings.HasPrefix(upper, "RCPT TO:"):
			addr := strings.TrimSpace(strings.TrimPrefix(trimmed[len("RCPT TO:"):], " "))
			addr = strings.Trim(addr, "<>")
			if addr != "" && s.consumeRejection(addr) {
				_, _ = fmt.Fprint(conn, "550 5.1.1 Mailbox unavailable\r\n")
				continue
			}
			if addr != "" {
				recipients = append(recipients, strings.ToLower(addr))
			}
			_, _ = fmt.Fprint(conn, "250 OK\r\n")
		case upper == "DATA":
			_, _ = fmt.Fprint(conn, "354 End data with <CR><LF>.<CR><LF>\r\n")
			var body strings.Builder
			for {
				dataLine, dataErr := reader.ReadString('\n')
				if dataErr != nil {
					return
				}
				if dataLine == ".\r\n" || dataLine == ".\n" {
					break
				}
				if strings.HasPrefix(dataLine, "..") {
					dataLine = dataLine[1:]
				}
				body.WriteString(dataLine)
			}
			s.record(recipients, body.String())
			_, _ = fmt.Fprint(conn, "250 OK\r\n")
		case upper == "RSET":
			recipients = nil
			_, _ = fmt.Fprint(conn, "250 OK\r\n")
		case upper == "QUIT":
			_, _ = fmt.Fprint(conn, "221 Bye\r\n")
			return
		default:
			_, _ = fmt.Fprint(conn, "250 OK\r\n")
		}
	}
}

func (s *smtpCapture) record(recipients []string, body string) {
	codeMatch := activationCodePattern.FindStringSubmatch(body)
	linkMatch := recoveryLinkPattern.FindString(body)
	bizLinkMatch := businessInvitationLinkPattern.FindString(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, recipient := range recipients {
		key := strings.ToLower(strings.TrimSpace(recipient))
		entry := s.latest[key]
		entry.MessageCount++
		entry.LastBody = body
		if len(codeMatch) >= 2 {
			entry.Code = codeMatch[1]
		}
		if linkMatch != "" {
			entry.RecoveryLink = linkMatch
		}
		if bizLinkMatch != "" {
			entry.BusinessInvitationLink = bizLinkMatch
		}
		s.latest[key] = entry
	}
}
