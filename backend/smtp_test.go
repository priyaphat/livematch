package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSMTPDeliveryDeadline(t *testing.T) {
	for _, tc := range []struct {
		name     string
		greeting bool
		accept   bool
	}{
		{name: "stalled greeting"},
		{name: "stalled delivery acknowledgement", greeting: true},
		{name: "accepted delivery without QUIT", greeting: true, accept: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				if tc.greeting {
					fmt.Fprint(conn, "220 test SMTP\r\n")
				}
				scanner := bufio.NewScanner(conn)
				for scanner.Scan() {
					line := scanner.Text()
					switch {
					case strings.HasPrefix(line, "EHLO "), strings.HasPrefix(line, "MAIL FROM:"), strings.HasPrefix(line, "RCPT TO:"):
						fmt.Fprint(conn, "250 OK\r\n")
					case line == "DATA":
						fmt.Fprint(conn, "354 Start mail input\r\n")
					case line == "." && tc.accept:
						fmt.Fprint(conn, "250 Accepted\r\n")
					}
				}
			}()
			ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
			defer cancel()
			err = sendSMTPMessage(ctx, listener.Addr().String(), "localhost", false, nil, "from@example.invalid", "to@example.invalid", []byte("Subject: Test\r\n\r\nBody\r\n"))
			if tc.accept && err != nil {
				t.Fatalf("accepted message: %v", err)
			}
			if !tc.accept && (err == nil || ctx.Err() == nil && !strings.Contains(err.Error(), "timeout")) {
				t.Fatalf("expected a deadline error, got %v", err)
			}
		})
	}
}
