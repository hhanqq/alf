package importer

import (
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"alf/internal/dbtest"
)

func TestRun(t *testing.T) {
	conn := dbtest.Conn(t)
	ctx := t.Context()
	log := slog.New(slog.DiscardHandler)

	stats, err := Run(ctx, conn, "testdata", false, log)
	if err != nil {
		t.Fatal(err)
	}

	checkFile := func(name string, got FileStats, rows, rejected int, nulled ...string) {
		t.Helper()
		if got.Rows != rows || got.Rejected != rejected {
			t.Errorf("%s: rows=%d rejected=%d, want %d/%d", name, got.Rows, got.Rejected, rows, rejected)
		}
		if keys := slices.Sorted(maps.Keys(got.Nulled)); !slices.Equal(keys, nulled) {
			t.Errorf("%s: nulled columns %v, want %v", name, keys, nulled)
		}
	}
	checkFile("companies", stats.Companies, 7, 2,
		"AMOUNT_WORKERS_FNS_GRADATION", "NEGATIVEMARK", "REVENUE_COMPANY")
	// Заполнитель 1000 — у U_4 и у одной из строк неоднозначного U_2; невалидное «abc» у U_3 считается отдельно.
	if stats.Companies.RevenuePlaceholders != 2 || stats.Companies.Nulled["REVENUE_COMPANY"] != 1 {
		t.Errorf("revenue placeholders = %d, nulled = %d", stats.Companies.RevenuePlaceholders, stats.Companies.Nulled["REVENUE_COMPANY"])
	}
	checkFile("person links", stats.PersonLinks, 4, 0)
	checkFile("payments", stats.Payments, 5, 1)

	want := Stats{
		Companies:           stats.Companies,
		PersonLinks:         stats.PersonLinks,
		Payments:            stats.Payments,
		AmbiguousCompanyIDs: []string{"U_2"},
		CompaniesLoaded:     3,
		PersonLinksLoaded:   3,
		PersonLinksSkipped:  1,
		PaymentsLoaded:      2,
		PaymentsMerged:      1,
		PaymentsSkipped:     1,
		SelfPayments:        1,
		LargeCompanies:      1,
	}
	if fmt.Sprint(stats) != fmt.Sprint(want) {
		t.Errorf("stats:\n got %+v\nwant %+v", stats, want)
	}

	var (
		section   string
		division  int16
		loan      bool
		countries []string
	)
	err = conn.QueryRow(ctx,
		`SELECT okved_section, okved_division, has_loan, fts_countries FROM companies WHERE id = 'U_1'`).
		Scan(&section, &division, &loan, &countries)
	if err != nil {
		t.Fatal(err)
	}
	if section != "G" || division != 46 || !loan || !slices.Equal(countries, []string{"КИТАЙ", "ТУРЦИЯ"}) {
		t.Errorf("U_1: section=%s division=%d loan=%v countries=%v", section, division, loan, countries)
	}

	var negative, revenue, workers any
	err = conn.QueryRow(ctx,
		`SELECT negative_mark, revenue, workers_fns FROM companies WHERE id = 'U_3'`).Scan(&negative, &revenue, &workers)
	if err != nil {
		t.Fatal(err)
	}
	if negative != nil || revenue != nil || workers != nil {
		t.Errorf("U_3 invalid values must be NULL: %v %v %v", negative, revenue, workers)
	}
	var placeholder *float64
	if err := conn.QueryRow(ctx, `SELECT revenue::float8 FROM companies WHERE id = 'U_4'`).Scan(&placeholder); err != nil || placeholder != nil {
		t.Errorf("U_4 revenue placeholder 1000 must be NULL: %v, err %v", placeholder, err)
	}

	var city string
	err = conn.QueryRow(ctx, `SELECT city FROM person_links WHERE person_id = 'F_1' AND company_id = 'U_3'`).Scan(&city)
	if err != nil || city != `Мск "Юг"` {
		t.Errorf("person link city = %q, err %v", city, err)
	}

	var amount float64
	var cnt int
	err = conn.QueryRow(ctx,
		`SELECT amount, cnt FROM payments WHERE payer_id = 'U_1' AND beneficiary_id = 'U_3'`).Scan(&amount, &cnt)
	if err != nil || amount != 1500.5 || cnt != 3 {
		t.Errorf("merged payment = %v/%d, err %v", amount, cnt, err)
	}

	// Те же файлы — импорт пропускается; с force — выполняется заново и даёт тот же результат.
	again, err := Run(ctx, conn, "testdata", false, log)
	if err != nil || !again.Skipped {
		t.Errorf("second run: skipped=%v err=%v", again.Skipped, err)
	}
	// Компании, которых нет в выгрузке, удаляются, кроме тех, на которые ссылаются пользователи и запуски агента.
	_, err = conn.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('U_GONE'), ('U_USER'), ('U_RUN');
		INSERT INTO users (login, display_name, role, company_id) VALUES ('u', 'U', 'cfo', 'U_USER');
		INSERT INTO agent_runs (company_id, kind) VALUES ('U_RUN', 'chat');`)
	if err != nil {
		t.Fatal(err)
	}
	forced, err := Run(ctx, conn, "testdata", true, log)
	if err != nil || forced.CompaniesLoaded != 3 || forced.PaymentsLoaded != 2 || forced.CompaniesDeleted != 1 {
		t.Errorf("forced run: %+v err=%v", forced, err)
	}
	var left []string
	rows, err := conn.Query(ctx, `SELECT id FROM companies WHERE id LIKE 'U\_%' ESCAPE '\' AND id NOT IN ('U_1', 'U_3', 'U_4') ORDER BY id`)
	if err == nil {
		left, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if err != nil || !slices.Equal(left, []string{"U_RUN", "U_USER"}) {
		t.Errorf("companies after forced run = %v, err %v", left, err)
	}
}
