package main

import (
	"testing"

	"golang.org/x/crypto/bcrypt"

	"alf/internal/dbtest"
)

func TestSetPasswords(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	for _, u := range demoUsers {
		_, err := pool.Exec(ctx, `INSERT INTO companies (id) VALUES ($1) ON CONFLICT DO NOTHING`, u.company)
		if err == nil {
			_, err = pool.Exec(ctx, `INSERT INTO users (login, display_name, role, roles, company_id) VALUES ($1, $2, $3, $4, $5)`,
				u.login, u.name, u.roles[0], u.roles, u.company)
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
