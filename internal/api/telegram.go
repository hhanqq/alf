package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type TelegramConfig struct {
	Token, Username, WebhookSecret, MiniAppURL string
}

func (c TelegramConfig) enabled() bool {
	u, err := url.Parse(c.MiniAppURL)
	return c.Token != "" && c.Username != "" && c.WebhookSecret != "" && err == nil && u.Scheme == "https" && u.Host != ""
}
func (c TelegramConfig) keyboard(id int64) map[string]any {
	u, _ := url.Parse(c.MiniAppURL)
	if id != 0 {
		q := u.Query()
		q.Set("article", strconv.FormatInt(id, 10))
		u.RawQuery = q.Encode()
	}
	button := map[string]any{"text": "Открыть новости", "web_app": map[string]string{"url": u.String()}}
	return map[string]any{"inline_keyboard": [][]any{{button}}}
}

func (s *Server) telegramWebhook(w http.ResponseWriter, r *http.Request) {
	cfg := s.cfg.Telegram
	if !cfg.enabled() || !hmac.Equal([]byte(cfg.WebhookSecret), []byte(r.Header.Get("X-Telegram-Bot-Api-Secret-Token"))) {
		httpError(w, 403, "Доступ запрещён")
		return
	}
	var update struct {
		Message struct {
			Text string
			Chat struct {
				ID   int64
				Type string
			}
			From struct{ ID int64 }
		}
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&update) != nil {
		httpError(w, 400, "Некорректное сообщение")
		return
	}
	m := update.Message
	if m.Chat.Type != "private" || m.Chat.ID <= 0 || m.Chat.ID != m.From.ID {
		w.WriteHeader(204)
		return
	}
	fields := strings.Fields(m.Text)
	if len(fields) != 2 || fields[0] != "/start" {
		w.WriteHeader(204)
		return
	}
	hash := sha256.Sum256([]byte(fields[1]))
	res, err := s.db.Exec(r.Context(), `UPDATE telegram_accounts SET chat_id=$1,linked_at=now(),available_at=now(),link_hash=NULL,link_expires=NULL
 WHERE link_hash=$2 AND link_expires>now()`, m.Chat.ID, hash[:])
	var pgErr *pgconn.PgError
	reply := "Ссылка истекла или уже использована. Новую ссылку можно получить в настройках подписок."
	switch {
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		reply = "Этот Telegram уже подключён к другому кабинету."
	case err != nil:
		s.serverError(w, r, err)
		return
	case res.RowsAffected() > 0:
		reply = "Telegram подключён. Здесь будут появляться новости по вашим подпискам."
	}
	writeJSON(w, map[string]any{"method": "sendMessage", "chat_id": m.Chat.ID, "text": reply, "reply_markup": cfg.keyboard(0)})
}

func telegramUser(raw, token string, now time.Time) (int64, bool) {
	values, err := url.ParseQuery(raw)
	if err != nil || token == "" {
		return 0, false
	}
	hash, err := hex.DecodeString(values.Get("hash"))
	if err != nil {
		return 0, false
	}
	var fields []string
	for key, vs := range values {
		if len(vs) != 1 {
			return 0, false
		}
		if key != "hash" {
			fields = append(fields, key+"="+vs[0])
		}
	}
	sort.Strings(fields)
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(token))
	mac := hmac.New(sha256.New, secret.Sum(nil))
	mac.Write([]byte(strings.Join(fields, "\n")))
	if !hmac.Equal(hash, mac.Sum(nil)) {
		return 0, false
	}
	date, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if err != nil || date > now.Unix()+30 || date < now.Add(-time.Hour).Unix() {
		return 0, false
	}
	var user struct{ ID int64 }
	if json.Unmarshal([]byte(values.Get("user")), &user) != nil || user.ID <= 0 {
		return 0, false
	}
	return user.ID, true
}

func (s *Server) telegramFeed(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InitData        string
		Before, Article int64
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req) != nil {
		httpError(w, 400, "Некорректный запрос")
		return
	}
	chat, ok := telegramUser(req.InitData, s.cfg.Telegram.Token, time.Now())
	if !ok || !s.cfg.Telegram.enabled() {
		httpError(w, 401, "Откройте приложение заново из сообщения бота")
		return
	}
	var userID int64
	err := s.db.QueryRow(r.Context(), "SELECT a.user_id FROM telegram_accounts a JOIN users u ON u.id=a.user_id WHERE a.chat_id=$1 AND u.disabled_at IS NULL", chat).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpError(w, 403, "Подключите Telegram в настройках подписок")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	articles, err := s.subscriptionArticles(r.Context(), userID, req.Before, req.Article, nil)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, articles)
}

// RunTelegram delivers at most one message per second. A locked account serializes
// delivery with other workers and with disconnects. A failed send is retried later.
func (s *Server) RunTelegram(ctx context.Context) {
	if !s.cfg.Telegram.enabled() {
		return
	}
	client := &http.Client{Timeout: 10 * time.Second}
	for ctx.Err() == nil {
		sent, err := s.deliverTelegram(ctx, client)
		delay := time.Second
		if !sent || err != nil {
			delay = 15 * time.Second
		}
		if err != nil && ctx.Err() == nil {
			s.log.Warn("telegram delivery", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (s *Server) deliverTelegram(ctx context.Context, client *http.Client) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var user, chat, id int64
	var title, summary, source string
	err = tx.QueryRow(ctx, `SELECT a.user_id,a.chat_id,n.id,n.title,coalesce(n.summary,''),src.name FROM telegram_accounts a
 JOIN users u ON u.id=a.user_id AND u.disabled_at IS NULL
 JOIN subscription_matches m ON m.user_id=a.user_id JOIN news n ON n.id=m.news_id AND n.fetched_at>=a.linked_at
 JOIN sources src ON src.id=n.source_id
 LEFT JOIN telegram_deliveries d ON d.user_id=a.user_id AND d.news_id=n.id
 WHERE a.chat_id IS NOT NULL AND a.available_at<=now() AND (d.user_id IS NULL OR d.retry_at<=now())
 ORDER BY n.id,a.user_id LIMIT 1 FOR UPDATE OF a SKIP LOCKED`).Scan(&user, &chat, &id, &title, &summary, &source)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Recheck ownership of this send if another transaction finished during candidate selection.
	claim, err := tx.Exec(ctx, `INSERT INTO telegram_deliveries(user_id,news_id) VALUES($1,$2)
 ON CONFLICT(user_id,news_id) DO UPDATE SET retry_at=NULL WHERE telegram_deliveries.retry_at<=now()`, user, id)
	if err != nil {
		return false, err
	}
	if claim.RowsAffected() == 0 {
		return false, nil
	}
	message := []rune(strings.TrimSpace(source + "\n" + title + "\n\n" + summary))
	payload := map[string]any{"chat_id": chat, "text": string(message[:min(2000, len(message))]), "reply_markup": s.cfg.Telegram.keyboard(id)}
	data, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+s.cfg.Telegram.Token+"/sendMessage", bytes.NewReader(data))
	if err != nil {
		return false, errors.New("invalid telegram request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	var retry *time.Time
	var sendErr error
	if err != nil {
		sendErr = errors.New("telegram transport error")
	} else {
		defer resp.Body.Close()
		var answer struct {
			OK         bool
			Parameters struct {
				RetryAfter int `json:"retry_after"`
			}
		}
		decodeErr := json.NewDecoder(resp.Body).Decode(&answer)
		if resp.StatusCode != 200 || decodeErr != nil || !answer.OK {
			sendErr = fmt.Errorf("telegram rejected message (HTTP %d)", resp.StatusCode)
			next := time.Now().Add(time.Duration(max(60, answer.Parameters.RetryAfter)) * time.Second)
			retry = &next
			if resp.StatusCode == http.StatusTooManyRequests {
				if _, err := tx.Exec(ctx, "UPDATE telegram_accounts SET available_at=$2 WHERE user_id=$1", user, next); err != nil {
					return false, err
				}
			}
			if resp.StatusCode == 403 {
				_, err = tx.Exec(ctx, "UPDATE telegram_accounts SET chat_id=NULL,linked_at=NULL WHERE user_id=$1", user)
				if err != nil {
					return false, err
				}
			}
		}
	}
	if sendErr != nil && retry == nil {
		next := time.Now().Add(time.Minute)
		retry = &next
	}
	_, err = tx.Exec(ctx, `UPDATE telegram_deliveries SET retry_at=$3 WHERE user_id=$1 AND news_id=$2`, user, id, retry)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, sendErr
}
