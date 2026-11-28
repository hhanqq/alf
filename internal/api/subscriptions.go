package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

func (s *Server) subscriptionSettings(w http.ResponseWriter, r *http.Request, u User) {
	var names, suggestions []string
	var linked, keyNews bool
	var email string
	err := s.db.QueryRow(r.Context(), `SELECT ARRAY(SELECT name FROM competitor_subscriptions WHERE user_id=$1 ORDER BY name_key),
 EXISTS(SELECT 1 FROM telegram_accounts WHERE user_id=$1 AND chat_id IS NOT NULL),
 EXISTS(SELECT 1 FROM key_news_subscriptions WHERE user_id=$1),
 coalesce((SELECT address FROM subscription_emails WHERE user_id=$1),''),
 ARRAY(SELECT min(entity->>'name') FROM (
     SELECT e.entities FROM subscription_enrichment e JOIN subscription_news n ON n.id=e.news_id
     WHERE n.published_at BETWEEN coalesce($2::timestamptz, now()) - interval '168 hours' AND coalesce($2::timestamptz, now())
       AND ($2::timestamptz IS NULL OR greatest(n.fetched_at,n.published_at,e.created_at)<=$2)
     ORDER BY n.published_at DESC, e.news_id DESC LIMIT 500
 ) recent CROSS JOIN LATERAL jsonb_array_elements(recent.entities) entity
 WHERE entity->>'type'='company' AND length(trim(entity->>'name')) BETWEEN 2 AND 100
 GROUP BY lower(entity->>'name') ORDER BY count(*) DESC,lower(entity->>'name') LIMIT 40)`, u.ID, u.SavedAt).Scan(&names, &linked, &keyNews, &email, &suggestions)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, map[string]any{"email": email, "email_available": s.cfg.Email.enabled(), "names": names, "suggestions": suggestions, "key_news": keyNews, "linked": linked, "available": s.cfg.Telegram.enabled()})
}

func (s *Server) changeKeyNews(w http.ResponseWriter, r *http.Request, u User) {
	query := "INSERT INTO key_news_subscriptions(user_id) VALUES ($1) ON CONFLICT DO NOTHING"
	if r.Method == http.MethodDelete {
		query = "DELETE FROM key_news_subscriptions WHERE user_id=$1"
	}
	if _, err := s.db.Exec(r.Context(), query, u.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.subscriptionSettings(w, r, u)
}

func (s *Server) changeCompetitor(w http.ResponseWriter, r *http.Request, u User) {
	var input struct{ Name string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input) != nil {
		httpError(w, 400, "Укажите компанию или ключевую фразу")
		return
	}
	name := strings.Join(strings.Fields(input.Name), " ")
	if utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 100 || strings.IndexFunc(name, unicode.IsLetter) < 0 {
		httpError(w, 400, "Введите от 2 до 100 символов, включая хотя бы одну букву")
		return
	}
	var err error
	if r.Method == http.MethodDelete {
		_, err = s.db.Exec(r.Context(), `DELETE FROM competitor_subscriptions WHERE user_id=$1 AND name_key=lower($2)`, u.ID, name)
	} else {
		_, err = s.db.Exec(r.Context(), `INSERT INTO competitor_subscriptions(user_id,name) VALUES ($1,$2) ON CONFLICT DO NOTHING`, u.ID, name)
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.subscriptionSettings(w, r, u)
}

func (s *Server) changeSubscriptionEmail(w http.ResponseWriter, r *http.Request, u User) {
	var err error
	if r.Method == http.MethodDelete {
		_, err = s.db.Exec(r.Context(), "DELETE FROM subscription_emails WHERE user_id=$1", u.ID)
	} else {
		var input struct {
			Email string `json:"email"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input) != nil {
			httpError(w, 400, "Укажите адрес электронной почты")
			return
		}
		address := strings.TrimSpace(input.Email)
		parsed, parseErr := mail.ParseAddress(address)
		if parseErr != nil || parsed.Address != address || len(address) > 254 || strings.ContainsAny(address, "\r\n") {
			httpError(w, 400, "Проверьте адрес электронной почты")
			return
		}
		_, err = s.db.Exec(r.Context(), `INSERT INTO subscription_emails(user_id,address) VALUES ($1,$2)
			ON CONFLICT(user_id) DO UPDATE SET address=excluded.address, since=now()
			WHERE subscription_emails.address<>excluded.address`, u.ID, address)
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.subscriptionSettings(w, r, u)
}

func (s *Server) telegramLink(w http.ResponseWriter, r *http.Request, u User) {
	if r.Method == http.MethodDelete {
		_, err := s.db.Exec(r.Context(), "DELETE FROM telegram_accounts WHERE user_id=$1", u.ID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		s.subscriptionSettings(w, r, u)
		return
	}
	if !s.cfg.Telegram.enabled() {
		httpError(w, 503, "Telegram ещё не подключён")
		return
	}
	token := rand.Text()
	hash := sha256.Sum256([]byte(token))
	_, err := s.db.Exec(r.Context(), `INSERT INTO telegram_accounts(user_id,link_hash,link_expires) VALUES ($1,$2,now()+interval '10 minutes')
 ON CONFLICT(user_id) DO UPDATE SET link_hash=excluded.link_hash,link_expires=excluded.link_expires`, u.ID, hash[:])
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]string{"url": "https://t.me/" + s.cfg.Telegram.Username + "?start=" + token})
}

type subscriptionArticle struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	Source    string    `json:"source"`
	URL       string    `json:"url"`
	Published time.Time `json:"published"`
}

func (s *Server) subscriptionArticles(ctx context.Context, userID, before, focus int64, cutoff *time.Time) ([]subscriptionArticle, error) {
	rows, err := s.db.Query(ctx, `SELECT n.id,n.title,coalesce(n.summary,''),src.name,`+publicationURLSQL+`,coalesce(n.published_at,n.fetched_at)
 FROM subscription_matches m JOIN news n ON n.id=m.news_id JOIN sources src ON src.id=n.source_id
 WHERE m.user_id=$1 AND ($2::bigint=0 OR n.id<$2) AND ($3::bigint=0 OR n.id=$3)
 AND ($4::timestamptz IS NULL OR greatest(n.fetched_at,n.published_at)<=$4)
 ORDER BY n.id DESC LIMIT 30`, userID, before, focus, cutoff)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[subscriptionArticle])
}

func (s *Server) subscriptionFeed(w http.ResponseWriter, r *http.Request, u User) {
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		cursor, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || cursor < 0 {
			httpError(w, 400, "Некорректная позиция ленты")
			return
		}
		before = cursor
	}
	items, err := s.subscriptionArticles(r.Context(), u.ID, before, 0, u.SavedAt)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, items)
}
