package main

import (
	"crypto/tls"
	"fmt"
	"log"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

// Mailer mengirim email teks polos.
type Mailer interface {
	Send(to, subject, textBody string) error
}

// LogMailer mencetak email ke log (dev, saat SMTP_HOST kosong).
type LogMailer struct{}

func (LogMailer) Send(to, subject, body string) error {
	log.Printf("[mail] to=%s subject=%q\n%s", to, subject, body)
	return nil
}

// SMTPMailer: STARTTLS (587 dll.) atau TLS implisit (465).
type SMTPMailer struct{ Host, Port, User, Pass, From string }

func (m SMTPMailer) Send(to, subject, body string) error {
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

// bareAddr: "Nama <a@b.c>" -> "a@b.c".
func bareAddr(s string) string {
	if i := strings.LastIndex(s, "<"); i >= 0 {
		if j := strings.Index(s[i:], ">"); j > 0 {
			return s[i+1 : i+j]
		}
	}
	return strings.TrimSpace(s)
}

var (
	mailerMu sync.RWMutex
	mailerV  Mailer
)

func getMailer() Mailer {
	mailerMu.RLock()
	m := mailerV
	mailerMu.RUnlock()
	if m != nil {
		return m
	}
	mailerMu.Lock()
	defer mailerMu.Unlock()
	if mailerV == nil {
		if h := env("SMTP_HOST", ""); h != "" {
			mailerV = SMTPMailer{Host: h, Port: env("SMTP_PORT", "587"), User: env("SMTP_USER", ""), Pass: env("SMTP_PASS", ""), From: env("MAIL_FROM", env("SMTP_USER", ""))}
		} else {
			mailerV = LogMailer{}
		}
	}
	return mailerV
}

// setMailer dipakai tes.
func setMailer(m Mailer) { mailerMu.Lock(); mailerV = m; mailerMu.Unlock() }

func baseURL() string { return strings.TrimRight(env("APP_BASE_URL", "http://localhost:8080"), "/") }

// sendAsync mengirim email di goroutine agar request tidak terblokir.
func sendAsync(to, subject, body string) {
	m := getMailer()
	go func() {
		if err := m.Send(to, subject, body); err != nil {
			log.Printf("kirim email ke %s gagal: %v", to, err)
		}
	}()
}

func sendVerificationMail(to, name, token string) {
	sendAsync(to, "Verifikasi email Kept", fmt.Sprintf(
		"Halo %s,\n\nKlik tautan berikut untuk memverifikasi email Anda (berlaku 24 jam):\n\n%s/?verify=%s\n\nAbaikan email ini jika Anda tidak mendaftar.\n",
		name, baseURL(), token))
}

func sendResetMail(to, token string) {
	sendAsync(to, "Reset password Kept", fmt.Sprintf(
		"Kami menerima permintaan reset password. Klik tautan berikut (berlaku 1 jam):\n\n%s/?reset=%s\n\nAbaikan email ini jika bukan Anda yang meminta.\n",
		baseURL(), token))
}
