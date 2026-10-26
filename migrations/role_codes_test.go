package migrations_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"alf/internal/dbtest"
	"alf/migrations"
)

// 00021 переводит короткие коды ролей в длинные во всех таблицах; двойник с длинным кодом остаётся,
// короткая копия удаляется, запросы пользователей не теряются.
func TestRoleCodesUnified(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := t.Context()
	if err := migrations.Run(ctx, dsn, "down-to", "20"); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	_, err = conn.Exec(ctx, `
		INSERT INTO companies(id) VALUES ('C1');
		INSERT INTO users(login,display_name,company_id,role,roles)
			VALUES ('u','U','C1','hr',ARRAY['cfo','hr','hr_director','procurement']);
		INSERT INTO stories (id,title) OVERRIDING SYSTEM VALUE VALUES (1,'s'),(2,'t');
		INSERT INTO news (id,source_id,url,title,story_id) OVERRIDING SYSTEM VALUE VALUES (1,'demo','demo://1','n',1),(2,'demo','demo://2','m',2);
		INSERT INTO feed_items (company_id,user_role,story_id,news_id,score,score_breakdown) VALUES
			('C1','hr',1,1,0.5,'{}'), ('C1','hr_director',1,1,0.5,'{}'), ('C1','hr',2,2,0.4,'{}');
		INSERT INTO research_sessions (company_id,user_role,request_id,query) VALUES
			('C1','hr','r1','q'), ('C1','hr_director','r1','q')`)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.Run(ctx, dsn, "up"); err != nil {
		t.Fatal(err)
	}
	var role string
	var roles []string
	if err := conn.QueryRow(ctx, `SELECT role,roles FROM users WHERE login='u'`).Scan(&role, &roles); err != nil ||
		role != "hr_director" || !slices.Equal(roles, []string{"cfo", "hr_director", "procurement_head"}) {
		t.Fatalf("user: role=%s roles=%v err=%v", role, roles, err)
	}
	rows, err := conn.Query(ctx, `SELECT user_role || ':' || story_id FROM feed_items ORDER BY story_id`)
	if err != nil {
		t.Fatal(err)
	}
	feed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(feed, []string{"hr_director:1", "hr_director:2"}) {
		t.Errorf("feed = %v, err %v", feed, err)
	}
	rows, err = conn.Query(ctx, `SELECT user_role || ':' || request_id FROM research_sessions ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	research, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(research, []string{"hr_director:r1:hr", "hr_director:r1"}) {
		t.Errorf("research = %v, err %v", research, err)
	}
	if _, err := conn.Exec(ctx, `UPDATE users SET roles=ARRAY['hr'] WHERE login='u'`); err == nil {
		t.Error("short role code accepted after 00021")
	}
}
