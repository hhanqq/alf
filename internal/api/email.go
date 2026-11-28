package api

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type EmailConfig struct {
	Host, Port, From, Username, Password string
}

func (c EmailConfig) enabled() bool {
	sender, err := mail.ParseAddress(c.From)
	return err == nil && sender.Address == c.From && c.Host != "" && (c.Username == "") == (c.Password == "")
}

type newsEmail struct {
	UserID, NewsID                  int64
	To, Title, Summary, Source, URL string
}

func (m newsEmail) message(from string) ([]byte, error) {
	_, domain, ok := strings.Cut(from, "@")
	if !ok {
		return nil, errors.New("missing sender domain")
	}
	title := strings.Join(strings.Fields(m.Title), " ")
	// A repeated delivery has the same Message-ID, including after an ambiguous SMTP response.
	key := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s", m.UserID, m.NewsID, m.To)))
	var message strings.Builder
	fmt.Fprintf(&message, "From: %s\r\nTo: %s\r\nDate: %s\r\nMessage-ID: <%x@%s>\r\nSubject: %s\r\n", (&mail.Address{Name: "Подписки на новости", Address: from}).String(), (&mail.Address{Address: m.To}).String(), time.Now().UTC().Format(time.RFC1123Z), key[:16], domain, mime.QEncoding.Encode("UTF-8", title))
	message.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	body := quotedprintable.NewWriter(&message)
	link, err := url.Parse(m.URL)
	text := title + "\n" + m.Source + "\n\n" + m.Summary
	if err == nil && (link.Scheme == "https" || link.Scheme == "http") && link.Host != "" {
		text += "\n\n" + link.String()
	}
	text += "\n\nУправление рассылкой — в разделе «Подписки на новости» вашего кабинета."
	if _, err = body.Write([]byte(text)); err != nil {
		return nil, err
	}
	if err = body.Close(); err != nil {
		return nil, err
	}
	return []byte(message.String()), nil
}

func (c EmailConfig) send(ctx context.Context, m newsEmail) error {
	data, err := m.message(c.From)
	if err != nil {
		return err
	}
	port := cmp.Or(c.Port, "587")
	dialer := net.Dialer{Timeout: 8 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(c.Host, port))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		return err
	}
	cfg := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}
	if port == "465" {
		conn = tls.Client(conn, cfg)
	}
	client, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if port != "465" {
		if err = client.StartTLS(cfg); err != nil {
			return err
		}
	}
	if c.Username != "" {
		if err = client.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
			return err
		}
	}
	if err = client.Mail(c.From); err != nil {
		return err
	}
	if err = client.Rcpt(m.To); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err = writer.Write(data); err != nil {
		return err
	}
	// DATA acknowledgement is the relay's acceptance. A later QUIT failure must not resend.
	return writer.Close()
}

func (s *Server) RunEmail(ctx context.Context) {
	if !s.cfg.Email.enabled() {
		return
	}
	for ctx.Err() == nil {
		sent, err := s.deliverEmail(ctx, s.cfg.Email.send)
		delay := 15 * time.Second
		if err != nil && ctx.Err() == nil {
			// SMTP errors can echo the recipient or login; keep them out of application logs.
			s.log.Warn("email delivery failed", "error_type", fmt.Sprintf("%T", err))
		} else if sent {
			delay = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (s *Server) deliverEmail(ctx context.Context, send func(context.Context, newsEmail) error) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var m newsEmail
	err = tx.QueryRow(ctx, `SELECT a.user_id,n.id,a.address,n.title,coalesce(n.summary,''),src.name,`+publicationURLSQL+`
		FROM subscription_emails a JOIN users u ON u.id=a.user_id AND u.disabled_at IS NULL
		JOIN subscription_matches m ON m.user_id=a.user_id
		JOIN news n ON n.id=m.news_id AND n.fetched_at>=a.since JOIN sources src ON src.id=n.source_id
		LEFT JOIN email_deliveries d ON d.user_id=a.user_id AND d.news_id=n.id
		WHERE d.news_id IS NULL OR d.retry_at<=now()
		ORDER BY n.id,a.user_id LIMIT 1 FOR UPDATE OF a SKIP LOCKED`).Scan(&m.UserID, &m.NewsID, &m.To, &m.Title, &m.Summary, &m.Source, &m.URL)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	claimed, err := tx.Exec(ctx, `INSERT INTO email_deliveries(user_id,news_id) VALUES($1,$2)
		ON CONFLICT(user_id,news_id) DO UPDATE SET attempts=email_deliveries.attempts+1,retry_at=NULL
		WHERE email_deliveries.retry_at<=now()`, m.UserID, m.NewsID)
	if err != nil || claimed.RowsAffected() == 0 {
		return false, err
	}
	sendErr := send(ctx, m)
	if sendErr != nil {
		_, err = tx.Exec(ctx, `UPDATE email_deliveries SET retry_at=now()+interval '1 minute'*least(360,power(2,least(attempts-1,9))::int)
			WHERE user_id=$1 AND news_id=$2`, m.UserID, m.NewsID)
		if err != nil {
			return false, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return sendErr == nil, sendErr
}
