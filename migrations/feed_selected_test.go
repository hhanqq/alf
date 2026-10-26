package migrations_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"alf/internal/dbtest"
	"alf/migrations"
)

// 00020 помечает selected существующие строки, открытые пользователем: ручное событие, выбор сессии
// исследования и строку без балла с причиной выбора. Строки ML остаются невыбранными.
func TestFeedSelectedBackfill(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := t.Context()
	if err := migrations.Run(ctx, dsn, "down-to", "19"); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	_, err = conn.Exec(ctx, `INSERT INTO companies(id) VALUES('C1');
		INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE VALUES (1,'ручное'),(2,'сессия'),(3,'веб'),(4,'ml');
		INSERT INTO news(id,source_id,url,title,story_id) OVERRIDING SYSTEM VALUE VALUES
			(1,'manual','urn:1','ручное',1),(2,'demo','demo://2','сессия',2),(3,'web','https://e.test/3','веб',3),(4,'demo','demo://4','ml',4);
		INSERT INTO manual_events(story_id,news_id,company_id,user_role,request_id) VALUES(1,1,'C1','cfo','r1');
		INSERT INTO research_sessions(company_id,user_role,request_id,query,selected_story_id) VALUES('C1','cfo','r2','q',2);
		INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES
			('C1','cfo',1,1,0,'{}'),('C1','cfo',2,2,0.6,'{}'),
			('C1','cfo',3,3,0,'{"reasons":["Найдено веб-поиском по запросу пользователя. Значимость для компании ещё не оценена."]}'),
			('C1','cfo',4,4,0,'{"reasons":["другое"]}'),('C1','ceo',1,1,0.5,'{}')`)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.Run(ctx, dsn, "up"); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := conn.QueryRow(ctx, `SELECT string_agg(user_role || ':' || story_id || ':' || selected, ',' ORDER BY user_role, story_id) FROM feed_items`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "ceo:1:false,cfo:1:true,cfo:2:true,cfo:3:true,cfo:4:false"; got != want {
		t.Fatalf("selected = %s, want %s", got, want)
	}
}
