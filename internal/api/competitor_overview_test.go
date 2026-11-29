package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCompetitorOverview(t *testing.T) {
	f := newFixture(t)
	cookie := sessionFor(f, "c1_cfo")
	const path = "/api/subscriptions/competitors/overview"
	read := func() string {
		t.Helper()
		status, raw := call(t, f.srv.Handler(), "GET", path, "", "", cookie)
		if status != 200 {
			t.Fatalf("%d: %s", status, raw)
		}
		return raw
	}
	if !strings.Contains(read(), `"companies":[]`) {
		t.Fatal("expected empty watchlist")
	}
	_, err := f.pool.Exec(t.Context(), `
INSERT INTO competitor_subscriptions(user_id,name,since) SELECT id,name,now()-interval '2 days' FROM users CROSS JOIN unnest(ARRAY['Сокол','Алмаз','Оникс']) name;
INSERT INTO key_news_subscriptions(user_id,since) SELECT id,now()-interval '2 days' FROM users;
INSERT INTO news(source_id,url,title,fetched_at) VALUES ('rbc','https://example.org/both','Сокол и Алмаз',now()-interval '2 hours'),('moex','https://example.org/entity','Открытие филиала',now()-interval '2 hours'),('rbc','https://example.org/key','Обзор рынка',now()-interval '2 hours');
INSERT INTO news_enrichment(news_id,relevant,importance,model,created_at,entities)
SELECT id,true,1,'real-model',now()-interval '2 hours',CASE WHEN title='Открытие филиала' OR title='Сокол и Алмаз' THEN '[{"type":"company","name":"СОКОЛ"}]'::jsonb ELSE '[]'::jsonb END FROM news;
INSERT INTO news(source_id,url,title,fetched_at,published_at) VALUES ('rbc','https://example.org/before','Сокол до подписки',now()-interval '3 days',now()-interval '3 days'),('rbc','https://example.org/old','Сокол в архиве',now(),now()-interval '8 days');`)
	if err != nil {
		t.Fatal(err)
	}
	raw := read()
	var got struct {
		Companies []struct {
			Name         string
			Publications int
			Sources      int
			Latest       []struct{ Title string }
		}
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Companies) != 3 {
		t.Fatal(raw)
	}
	first, second, third := got.Companies[0], got.Companies[1], got.Companies[2]
	if first.Name != "Сокол" || first.Publications != 2 || first.Sources != 2 || len(first.Latest) != 2 ||
		second.Name != "Алмаз" || second.Publications != 1 || third.Name != "Оникс" || third.Publications != 0 || len(third.Latest) != 0 || strings.Contains(raw, "Обзор рынка") {
		t.Fatal(raw)
	}

	// Freeze the reading session before more articles and entity matches arrive.
	user, err := f.srv.userByLogin(t.Context(), "c1_cfo", "")
	if err != nil {
		t.Fatal(err)
	}
	cutoff := time.Now().UTC().Add(-time.Hour)
	user.Mode, user.SavedAt = modeSaved, &cutoff
	response := httptest.NewRecorder()
	f.srv.setSession(response, user)
	saved := response.Result().Cookies()[0]
	_, err = f.pool.Exec(t.Context(), `
INSERT INTO news(source_id,url,title) SELECT 'rbc','https://example.org/new'||i,'Сокол — новая публикация '||i FROM generate_series(1,4) i;
UPDATE news_enrichment SET entities='[{"type":"company","name":"Алмаз"}]',created_at=now() WHERE news_id=(SELECT id FROM news WHERE url='https://example.org/key');
INSERT INTO users(login,display_name,role,company_id) VALUES ('another_user','Другой пользователь','cfo','C2');
INSERT INTO competitor_subscriptions(user_id,name) SELECT id,'Чужая подписка' FROM users WHERE login='another_user';`)
	if err != nil {
		t.Fatal(err)
	}
	savedCode, snapshot := call(t, f.srv.Handler(), "GET", path, "", "", saved)
	if savedCode != 200 || json.Unmarshal([]byte(snapshot), &got) != nil || len(got.Companies) != 3 ||
		got.Companies[0].Publications != 2 || got.Companies[1].Publications != 1 {
		t.Fatal(snapshot)
	}
	live := read()
	if err := json.Unmarshal([]byte(live), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Companies) != 3 || got.Companies[0].Publications != 6 || len(got.Companies[0].Latest) != 3 || got.Companies[1].Publications != 2 {
		t.Fatal(live)
	}
}

func TestCompetitorBriefPersonalMatches(t *testing.T) {
	f, cookie := homeFixture(t)
	_, err := f.pool.Exec(t.Context(), `
INSERT INTO competitor_subscriptions(user_id,name,since) SELECT id,name,now()-interval '7 days' FROM users CROSS JOIN unnest(ARRAY['priority','today','old','other company']) name WHERE login='c1_cfo';
INSERT INTO news_enrichment(news_id,model,entities) SELECT id,'real/test',jsonb_build_array(jsonb_build_object('name',title,'type','company')) FROM news WHERE id IN (101,105) ON CONFLICT(news_id) DO UPDATE SET model=excluded.model,entities=excluded.entities;
INSERT INTO news_enrichment(news_id,model,entities,created_at) VALUES(103,'real/test','[{"name":"old","type":"company"}]',now()+ interval '1 day') ON CONFLICT(news_id) DO UPDATE SET model=excluded.model,entities=excluded.entities,created_at=excluded.created_at;`)
	if err != nil {
		t.Fatal(err)
	}
	code, raw := call(t, f.srv.Handler(), "GET", "/api/subscriptions/competitors/overview", "", "", cookie)
	var got struct{ Companies []competitorCoverage }
	if code != 200 {
		t.Fatal(raw)
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Companies) != 4 {
		t.Fatal(raw)
	}
	for _, entry := range got.Companies {
		if len(entry.Latest) != 1 || entry.Latest[0].Title == "" || entry.Latest[0].NamedCompany != (entry.Name == "priority" || entry.Name == "other company") {
			t.Fatal(raw)
		}
		if entry.Name == "priority" {
			if len(entry.PersonalNewsIDs) != 1 || entry.PersonalNewsIDs[0] != 101 {
				t.Fatal(raw)
			}
		} else if len(entry.PersonalNewsIDs) != 0 {
			t.Fatal(raw)
		}
	}
}
