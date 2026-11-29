package main

import (
	"log/slog"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"alf/internal/dbtest"
	"alf/internal/demo"
)

func TestSetPasswords(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	for _, u := range demoUsers {
		_, err := pool.Exec(ctx, `INSERT INTO companies (id) VALUES ($1) ON CONFLICT DO NOTHING`, u.company)
		if err == nil {
			_, err = pool.Exec(ctx, `INSERT INTO users (login, display_name, role, company_id) VALUES ($1, $2, $3, $4)`,
				u.login, u.name, u.role, u.company)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	login := demoUsers[0].login
	hashOf := func() string {
		t.Helper()
		var h string
		if err := pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE login = $1`, login).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}

	if n, err := setPasswords(ctx, pool, "first"); err != nil || n != len(demoUsers) {
		t.Fatalf("first run: updated %d, err %v", n, err)
	}
	first := hashOf()
	if bcrypt.CompareHashAndPassword([]byte(first), []byte("first")) != nil {
		t.Error("hash does not match the password")
	}
	// Тот же пароль — хэши не пересчитываются; новый пароль — пересчитываются все.
	if n, err := setPasswords(ctx, pool, "first"); err != nil || n != 0 || hashOf() != first {
		t.Errorf("same password: updated %d, err %v", n, err)
	}
	if n, err := setPasswords(ctx, pool, "second"); err != nil || n != len(demoUsers) {
		t.Errorf("new password: updated %d, err %v", n, err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hashOf()), []byte("second")) != nil {
		t.Error("hash not updated to the new password")
	}
}

func TestCompanyUsersOnlyPreservesLegacyAccounts(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	t.Setenv("DEMO_PASSWORD", "company-password")
	for _, u := range append(append([]demoUser{}, demoUsers...), companyUsers()...) {
		if _, err := pool.Exec(ctx, `INSERT INTO companies(id) VALUES($1) ON CONFLICT DO NOTHING`, u.company); err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range demoUsers {
		_, err := pool.Exec(ctx, `INSERT INTO users(login,display_name,role,company_id,password_hash) VALUES($1,$2,$3,$4,'legacy-hash')`, u.login, u.name, u.role, u.company)
		if err != nil {
			t.Fatal(err)
		}
	}
	var legacyIDs []int64
	rows, err := pool.Query(ctx, `SELECT id FROM users ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		legacyIDs = append(legacyIDs, id)
	}
	rows.Close()
	for pass := range 2 {
		if err := runCompanyUsers(ctx, pool, slog.New(slog.DiscardHandler)); err != nil {
			t.Fatal(err)
		}
		if pass == 0 {
			if _, err := pool.Exec(ctx, `UPDATE users SET display_name='Представитель компании' WHERE login='infra'`); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i, u := range demoUsers {
		var id int64
		var name, role, company, hash string
		err := pool.QueryRow(ctx, `SELECT id,display_name,role,company_id,password_hash FROM users WHERE login=$1`, u.login).Scan(&id, &name, &role, &company, &hash)
		if err != nil || id != legacyIDs[i] || name != u.name || role != u.role || company != u.company || hash != "legacy-hash" {
			t.Fatalf("legacy %s changed: %v", u.login, err)
		}
	}
	var users, profiles, runs int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM company_profiles),(SELECT count(*) FROM agent_runs)`).Scan(&users, &profiles, &runs); err != nil || users != 20 || profiles != 5 || runs != 0 {
		t.Fatalf("users=%d profiles=%d runs=%d err=%v", users, profiles, runs, err)
	}
	for _, u := range companyUsers() {
		var hash, name string
		if err := pool.QueryRow(ctx, `SELECT password_hash,display_name FROM users WHERE login=$1 AND company_id=$2`, u.login, u.company).Scan(&hash, &name); err != nil || name != u.name || bcrypt.CompareHashAndPassword([]byte(hash), []byte("company-password")) != nil {
			t.Fatalf("company login %s not ready: %v", u.login, err)
		}
	}
	var viewerID, juryID int64
	var viewerHash, juryHash string
	var viewerCompanies int
	err = pool.QueryRow(ctx, `SELECT v.id, j.id, v.password_hash, j.password_hash,
		(SELECT count(*) FROM user_companies WHERE user_id=v.id)
		FROM users v CROSS JOIN users j WHERE v.login=$1 AND j.login=$2`, demo.PublicLogin, demo.BankLogin).
		Scan(&viewerID, &juryID, &viewerHash, &juryHash, &viewerCompanies)
	if err != nil {
		t.Fatal(err)
	}
	if viewerID == juryID || viewerCompanies != len(demo.Companies) {
		t.Fatalf("viewer=%d jury=%d viewer companies=%d", viewerID, juryID, viewerCompanies)
	}
	if bcrypt.CompareHashAndPassword([]byte(viewerHash), []byte("alphapublic")) != nil ||
		bcrypt.CompareHashAndPassword([]byte(juryHash), []byte("company-password")) != nil ||
		bcrypt.CompareHashAndPassword([]byte(juryHash), []byte("alphapublic")) == nil {
		t.Fatal("viewer and jury credentials must authenticate their respective accounts")
	}
	// Учётка группы видит все пять компаний; повторный запуск не дублирует доступ.
	var access int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_companies uc JOIN users u ON u.id = uc.user_id WHERE u.login = $1`, groupLogin).Scan(&access); err != nil || access != len(demo.Companies) {
		t.Fatalf("group access = %d, err %v", access, err)
	}
}

func TestCompanyUsersPreservesMainCompanyAliases(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	for _, c := range demo.Companies {
		if _, err := pool.Exec(ctx, `INSERT INTO companies(id) VALUES($1)`, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, alias := range []struct{ login, company, role string }{
		{"autoparts", "U_2222", "commercial_director"},
		{"freight", "U_3263", "logistics_head"},
	} {
		_, err := pool.Exec(ctx, `INSERT INTO users(login,display_name,role,roles,company_id,password_hash)
			VALUES($1,'Existing user',$2,ARRAY[$2],$3,'unchanged-main-hash')`, alias.login, alias.role, alias.company)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := runCompanyUsers(ctx, pool, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	var preserved, total int
	err := pool.QueryRow(ctx, `SELECT count(*), (SELECT count(*) FROM users) FROM users
		WHERE login IN ('autoparts','freight') AND display_name='Existing user'
		AND password_hash='unchanged-main-hash' AND disabled_at IS NULL AND roles=ARRAY[role]`).Scan(&preserved, &total)
	if err != nil || preserved != 2 || total != 10 { // 2 прежних входа + 5 входов компаний + holding + жюри и зрители
		t.Fatalf("main aliases preserved=%d users=%d err=%v", preserved, total, err)
	}
}

func TestBankUserOnlyIsIdempotentAndDoesNotResetLegacyAccess(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	t.Setenv("DEMO_PASSWORD", "bank-password")
	for _, c := range demo.Companies {
		if _, err := pool.Exec(ctx, `INSERT INTO companies(id) VALUES($1)`, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users(login,display_name,role,company_id,password_hash) VALUES('legacy','Человек','cfo',$1,'legacy-hash')`, demo.BankCompanyID); err != nil {
		t.Fatal(err)
	}
	var firstID int64
	var firstHash string
	for pass := range 2 {
		if err := seedBankUser(ctx, pool); err != nil {
			t.Fatal(err)
		}
		var id int64
		var hash string
		if err := pool.QueryRow(ctx, `SELECT id,password_hash FROM users WHERE login=$1`, demo.BankLogin).Scan(&id, &hash); err != nil {
			t.Fatal(err)
		}
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte("bank-password")) != nil {
			t.Fatal("bank password unavailable")
		}
		if pass == 0 {
			firstID, firstHash = id, hash
		} else if id != firstID || hash != firstHash {
			t.Fatal("re-seeding changed physical identity or password hash")
		}
	}
	var grants, legacyGrants, profiles, runs int
	var legacyHash string
	if err := pool.QueryRow(ctx, `SELECT
	 (SELECT count(*) FROM user_companies WHERE user_id=$1),
	 (SELECT count(*) FROM user_companies a JOIN users u ON u.id=a.user_id WHERE u.login='legacy'),
	 (SELECT count(*) FROM company_profiles), (SELECT count(*) FROM agent_runs),
	 (SELECT password_hash FROM users WHERE login='legacy')`, firstID).Scan(&grants, &legacyGrants, &profiles, &runs, &legacyHash); err != nil {
		t.Fatal(err)
	}
	if grants != 5 || legacyGrants != 0 || profiles != 0 || runs != 0 || legacyHash != "legacy-hash" {
		t.Fatalf("seed side effects grants=%d legacy=%d profiles=%d runs=%d hash=%s", grants, legacyGrants, profiles, runs, legacyHash)
	}
}
