// Package mail contains email senders for the Identity context.
package mail

import (
	"crypto/tls"
	"fmt"
	"log"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Sender is what the application layer needs from a mailer.
type Sender interface {
	Send(to, subject, textBody string) error
}

// Log prints the email to the log (development, when no SMTP host is set).
type Log struct{}

func (Log) Send(to, subject, body string) error {
	log.Printf("[mail] to=%s subject=%q\n%s", to, subject, body)
	return nil
}

// SMTP sends through STARTTLS (587 etc.) or implicit TLS (465).
type SMTP struct{ Host, Port, User, Pass, From string }

func (m SMTP) Send(to, subject, body string) error {
	addr := net.JoinHostPort(m.Host, m.Port)
	d := &net.Dialer{Timeout: 10 * time.Second}
	cfg := &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	var err error
	if m.Port == "465" {
		conn, err = tls.DialWithDialer(d, "tcp", addr, cfg)
	} else {
		conn, err = d.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if m.Port != "465" {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(cfg); err != nil {
				return err
			}
		}
	}
	if m.User != "" {
		if err := c.Auth(smtp.PlainAuth("", m.User, m.Pass, m.Host)); err != nil {
			return err
		}
	}
	from := m.From
	if from == "" {
		from = m.User
	}
	if err := c.Mail(bareAddr(from)); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	clean := func(s string) string { return strings.NewReplacer("\r", "", "\n", "").Replace(s) }
	msg := "From: " + clean(from) + "\r\nTo: " + clean(to) + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", clean(subject)) +
		"\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
		strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	if _, err := fmt.Fprint(w, msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// bareAddr: "Name <a@b.c>" -> "a@b.c".
func bareAddr(s string) string {
	if i := strings.LastIndex(s, "<"); i >= 0 {
		if j := strings.Index(s[i:], ">"); j > 0 {
			return s[i+1 : i+j]
		}
	}
	return strings.TrimSpace(s)
}

// FromEnv builds the SMTP sender when a host is configured, else the log sender.
func FromEnv(env func(key, def string) string) Sender {
	if h := env("SMTP_HOST", ""); h != "" {
		return SMTP{Host: h, Port: env("SMTP_PORT", "587"), User: env("SMTP_USER", ""), Pass: env("SMTP_PASS", ""),
			From: env("MAIL_FROM", env("SMTP_USER", ""))}
	}
	return Log{}
}
