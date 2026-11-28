package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCompetitorSubscriptions(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	_, err := f.pool.Exec(ctx, `INSERT INTO competitor_subscriptions(user_id,name) SELECT id,'Газпром' FROM users;
 INSERT INTO news(source_id,url,title) VALUES
 ('rbc','https://example.org/1','Отчёт Газпрома'),('rbc','https://example.org/2','Газпромбанк растёт'),
 ('manual','urn:manual:1','Газпром'),('rbc','https://example.org/3','Другая компания'),
 ('rbc','https://example.org/4','У производителя новый контракт');
 INSERT INTO news_enrichment(news_id,model,entities) SELECT id,'real-model','[{"type":"company","name":"ГАЗПРОМ"}]'
 FROM news WHERE url='https://example.org/4';
 INSERT INTO news(source_id,url,title,fetched_at) VALUES('rbc','https://example.org/old','Газпром вчера',now()-interval '1 day')`)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err = f.pool.QueryRow(ctx, "SELECT count(*) FROM subscription_matches").Scan(&count); err != nil || count != 2 {
		t.Fatalf("matches=%d err=%v", count, err)
	}
}

type telegramTransport func(*http.Request) (*http.Response, error)

func (t telegramTransport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func signedTelegramData(chat int64, date time.Time) string {
	user := fmt.Sprintf(`{"id":%d}`, chat)
	timestamp := strconv.FormatInt(date.Unix(), 10)
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte("test-token"))
	sig := hmac.New(sha256.New, secret.Sum(nil))
	fmt.Fprintf(sig, "auth_date=%s\nuser=%s", timestamp, user)
	return url.Values{"user": {user}, "auth_date": {timestamp}, "hash": {hex.EncodeToString(sig.Sum(nil))}}.Encode()
}

func TestTelegramSubscriptionFlow(t *testing.T) {
	f := newFixture(t)
	f.srv.cfg.Telegram = TelegramConfig{Token: "test-token", Username: "example_bot", MiniAppURL: "https://example.org/telegram.html", WebhookSecret: "test-secret"}
	cookie := sessionFor(f, "c1_cfo")
	request := func(method, path, body string, want int) string {
		t.Helper()
		status, result := call(t, f.srv.Handler(), method, path, "", body, cookie)
		if status != want {
			t.Fatalf("%s %s: %d %s", method, path, status, result)
		}
		return result
	}
	request("PUT", "/api/subscriptions/competitor", `{"name":"Газпром"}`, 200)
	request("PUT", "/api/subscriptions/competitor", `{"name":"ГАЗПРОМ"}`, 200)
	link := request("POST", "/api/subscriptions/telegram", "", 200)
	var issued struct{ URL string }
	if err := json.Unmarshal([]byte(link), &issued); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(issued.URL)
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"message":{"chat":{"id":99,"type":"private"},"from":{"id":99},"text":"/start %s"}}`, u.Query().Get("start"))
	request("POST", "/api/telegram/webhook", body, 403)
	status, result, _ := modeRequest(t, f, "POST", "/api/telegram/webhook", body, nil, map[string]string{"X-Telegram-Bot-Api-Secret-Token": "test-secret"})
	if status != 200 || !strings.Contains(result, "Telegram подключён") {
		t.Fatal(status, result)
	}
	_, err = f.pool.Exec(t.Context(), `INSERT INTO news(source_id,url,title) VALUES('rbc','https://example.org/report','Отчёт Газпрома')`)
	if err != nil {
		t.Fatal(err)
	}
	feed := request("GET", "/api/subscriptions/feed", "", 200)
	if !strings.Contains(feed, "Отчёт Газпрома") {
		t.Fatal(feed)
	}
	mini := func(data string, want int) string {
		payload, _ := json.Marshal(map[string]string{"initData": data})
		return request("POST", "/api/telegram/feed", string(payload), want)
	}
	signed := signedTelegramData(99, time.Now())
	if got := mini(signed, 200); got != feed {
		t.Fatal(got)
	}
	mini(signedTelegramData(100, time.Now()), 403)
	mini(signedTelegramData(99, time.Now().Add(-2*time.Hour)), 401)
	mini(signed+"&user=other", 401)
	attempts := 0
	client := &http.Client{Transport: telegramTransport(func(r *http.Request) (*http.Response, error) {
		attempts++
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(raw, []byte("Отчёт Газпрома")) || !bytes.Contains(raw, []byte("telegram.html?article=")) || !bytes.Contains(raw, []byte(`"chat_id":99`)) {
			t.Fatal(string(raw))
		}
		code, reply := 200, `{"ok":true}`
		if attempts == 1 {
			code, reply = 429, `{"ok":false,"parameters":{"retry_after":90}}`
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}
	if _, err = f.srv.deliverTelegram(t.Context(), client); err == nil {
		t.Fatal("expected retry")
	}
	if sent, err := f.srv.deliverTelegram(t.Context(), client); err != nil || sent {
		t.Fatal(sent, err)
	}
	_, err = f.pool.Exec(t.Context(), "UPDATE telegram_deliveries SET retry_at=now(); UPDATE telegram_accounts SET available_at=now()")
	if err != nil {
		t.Fatal(err)
	}
	if sent, err := f.srv.deliverTelegram(t.Context(), client); err != nil || !sent {
		t.Fatal(sent, err)
	}
	if sent, err := f.srv.deliverTelegram(t.Context(), client); err != nil || sent || attempts != 2 {
		t.Fatal(sent, err, attempts)
	}
	request("DELETE", "/api/subscriptions/competitor", `{"name":"газпром"}`, 200)
	if got := mini(signed, 200); strings.TrimSpace(got) != "[]" {
		t.Fatal(got)
	}
	if _, err := f.pool.Exec(t.Context(), "UPDATE users SET disabled_at=now() WHERE login='c1_cfo'"); err != nil {
		t.Fatal(err)
	}
	mini(signed, 403)
	if _, err := f.pool.Exec(t.Context(), "UPDATE users SET disabled_at=NULL WHERE login='c1_cfo'"); err != nil {
		t.Fatal(err)
	}
	request("DELETE", "/api/subscriptions/telegram", "", 200)
	mini(signed, 403)
}

func TestKeyNewsSubscription(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := sessionFor(f, "c1_cfo")
	enable := func(method string) {
		t.Helper()
		status, body := call(t, f.srv.Handler(), method, "/api/subscriptions/key-news", "", "", cookie)
		if status != 200 {
			t.Fatalf("%d %s", status, body)
		}
	}
	_, err := f.pool.Exec(ctx, `INSERT INTO news(source_id,url,title) VALUES('rbc','https://example.org/old','До подписки');
 INSERT INTO news_enrichment(news_id,relevant,importance,model) SELECT id,true,1,'real-model' FROM news;`)
	if err != nil {
		t.Fatal(err)
	}
	enable("PUT")
	_, err = f.pool.Exec(ctx, `INSERT INTO competitor_subscriptions(user_id,name) SELECT id,'Газпром' FROM users;
 INSERT INTO news(source_id,url,title) VALUES
 ('rbc','https://example.org/both','Газпром'),('rbc','https://example.org/key','Ставка'),
 ('rbc','https://example.org/low','Отраслевая'),('rbc','https://example.org/skip','Фильтр'),
 ('rbc','https://example.org/stub','Тестовая'),('web','https://example.org/web','Веб-поиск');
 INSERT INTO news_enrichment(news_id,relevant,importance,model)
 SELECT id,title<>'Фильтр',case when title='Отраслевая' then 0.79 else 0.8 end,
 case when title='Тестовая' then 'rules-stub' else 'real-model' end FROM news WHERE title<>'До подписки';`)
	if err != nil {
		t.Fatal(err)
	}
	count := func(want int) {
		t.Helper()
		var n int
		err := f.pool.QueryRow(ctx, "SELECT count(*) FROM subscription_matches").Scan(&n)
		if err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	count(2)
	enable("PUT")
	count(2)
	enable("DELETE")
	count(1)
}
