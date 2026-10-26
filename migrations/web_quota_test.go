package migrations_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"alf/internal/dbtest"
	"alf/migrations"
)

// Откат квот веб-поиска: незавершённый резерв становится ошибкой, отказы по квоте удаляются,
// прежнее ограничение статусов снова действует.
func TestWebRequestQuotaDowngrade(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	_, err = conn.Exec(ctx, `INSERT INTO companies(id) VALUES('quota');
		INSERT INTO agent_runs(id,company_id,kind) OVERRIDING SYSTEM VALUE VALUES(1,'quota','research');
		INSERT INTO web_requests(run_id,kind,query,status) VALUES(1,'search','a','pending'),(1,'search','b','quota'),(1,'search','c','ok')`)
	if err != nil {
		t.Fatal(err)
	}
	// Откат до 00018: сначала снимаются более поздние миграции, затем 00019.
	if err := migrations.Run(ctx, dsn, "down-to", "18"); err != nil {
		t.Fatal(err)
	}
	var statuses string
	if err := conn.QueryRow(ctx, `SELECT string_agg(status,',' ORDER BY id) FROM web_requests`).Scan(&statuses); err != nil || statuses != "error,ok" {
		t.Fatalf("after downgrade: %s, err %v", statuses, err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO web_requests(run_id,kind,query,status) VALUES(1,'search','d','pending')`); err == nil {
		t.Fatal("pending accepted after downgrade")
	}
	if err := migrations.Run(ctx, dsn, "up"); err != nil {
		t.Fatal(err)
	}
}
