package migrations_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"alf/internal/dbtest"
	"alf/migrations"
)

// Exercise the actual main-16 upgrade boundary, including existing role arrays,
// legacy aliases, a downgrade and the assessment migration on the same database.
func TestMainRoleAndAssessmentUpgrade(t *testing.T) {
	dsn := dbtest.DSN(t)
	ctx := t.Context()
	if err := migrations.Run(ctx, dsn, "down-to", "16"); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	_, err = conn.Exec(ctx, `INSERT INTO companies(id) VALUES('role-upgrade');
		INSERT INTO users(login,display_name,company_id,role,roles)
		VALUES('canonical','Canonical','role-upgrade','commercial',ARRAY['commercial','procurement','c_level','other'])`)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.Run(ctx, dsn, "up-to", "17"); err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(ctx, `INSERT INTO users(login,display_name,company_id,role,roles)
		VALUES('aliases','Aliases','role-upgrade','commercial_director',
		ARRAY['commercial_director','procurement_head','foreign_trade_head','hr_director','c_level','other'])`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `UPDATE users SET roles=ARRAY['unknown_role'] WHERE login='aliases'`); err == nil {
		t.Fatal("unknown role accepted")
	}
	if err := migrations.Run(ctx, dsn, "down"); err != nil {
		t.Fatal(err)
	}
	var role string
	var roles []string
	if err := conn.QueryRow(ctx, `SELECT role,roles FROM users WHERE login='aliases'`).Scan(&role, &roles); err != nil {
		t.Fatal(err)
	}
	if role != "commercial" || !slices.Equal(roles, []string{"commercial", "procurement", "foreign_trade", "hr", "c_level", "other"}) {
		t.Fatalf("downgrade context: role=%s roles=%v", role, roles)
	}
	if err := migrations.Run(ctx, dsn, "up"); err != nil {
		t.Fatal(err)
	}
	var assessmentTable, runRoleColumn bool
	if err := conn.QueryRow(ctx, `SELECT to_regclass('impact_assessments') IS NOT NULL,
		EXISTS(SELECT 1 FROM information_schema.columns WHERE table_name='agent_runs' AND column_name='user_role')`).Scan(&assessmentTable, &runRoleColumn); err != nil || !assessmentTable || !runRoleColumn {
		t.Fatalf("assessment schema=%t run role=%t err=%v", assessmentTable, runRoleColumn, err)
	}
	// 00021 переводит короткие коды в длинные, порядок ролей сохраняется.
	if err := conn.QueryRow(ctx, `SELECT role,roles FROM users WHERE login='canonical'`).Scan(&role, &roles); err != nil || role != "commercial_director" ||
		!slices.Equal(roles, []string{"commercial_director", "procurement_head", "c_level", "other"}) {
		t.Fatalf("role codes not unified: role=%s roles=%v err=%v", role, roles, err)
	}
}
