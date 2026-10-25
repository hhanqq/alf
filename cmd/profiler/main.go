// Команда profiler строит профили компаний целевого сегмента и заводит демо-пользователей с паролем DEMO_PASSWORD.
// Идемпотентна: профиль пересчитывается, только если изменились признаки (по хэшу); эмбеддинг профиля считает ML по этому хэшу;
// хэш пароля — только если его нет или он не подходит к DEMO_PASSWORD.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"alf/internal/db"
	"alf/internal/importer"
	"alf/internal/profile"
)

// demoUsers — синтетические учётки для сквозного сценария: пять компаний разных отраслей (все CLIENT),
// у каждой четыре роли на выбор. Первая роль — роль по умолчанию при входе.
var demoUsers = []struct {
	login, name, company string
	roles                []string
}{
	{"infra", "Инфраструктурное строительство", "U_9250", []string{"ceo", "cfo", "chief_accountant", "procurement"}},
	{"autoparts", "Оптовая торговля автозапчастями", "U_2222", []string{"owner", "commercial", "procurement", "foreign_trade"}},
	{"food", "Оптовая торговля продуктами", "U_102920", []string{"ceo", "commercial", "logistics_head", "hr"}},
	{"fuel", "Оптовая торговля топливом", "U_26030", []string{"cfo", "treasurer", "procurement", "foreign_trade"}},
	{"freight", "Грузоперевозки", "U_3263", []string{"owner", "cfo", "logistics_head", "hr"}},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.Default()

	pool, err := db.Open(ctx)
	if err != nil {
		log.Error("open db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := run(ctx, pool, log); err != nil {
		log.Error("profiler failed", "err", err)
		os.Exit(1)
	}
}

// defaultDemoPassword — пароль демо-пользователей, если DEMO_PASSWORD не задан. Публикуется в README для жюри.
const defaultDemoPassword = "alfa-demo-2026"

func run(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	for _, u := range demoUsers {
		_, err := pool.Exec(ctx, `
			INSERT INTO users (login, display_name, role, roles, company_id) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (login) DO UPDATE SET display_name = EXCLUDED.display_name, role = EXCLUDED.role,
				roles = EXCLUDED.roles, company_id = EXCLUDED.company_id, disabled_at = NULL`,
			u.login, u.name, u.roles[0], u.roles, u.company)
		if err != nil {
			return err
		}
	}
	updated, err := setPasswords(ctx, pool, cmp.Or(os.Getenv("DEMO_PASSWORD"), defaultDemoPassword))
	if err != nil {
		return err
	}
	disabled, err := disableOthers(ctx, pool)
	if err != nil {
		return err
	}
	log.Info("demo users ready", "users", len(demoUsers), "passwords_updated", updated, "disabled", disabled)

	minRevenue, err := strconv.ParseFloat(cmp.Or(os.Getenv("PROFILE_MIN_REVENUE"), "0"), 64)
	if err != nil || minRevenue <= 0 {
		minRevenue = importer.LargeRevenue
	}
	rows, err := pool.Query(ctx, `
		SELECT id FROM companies WHERE revenue >= $1
		UNION SELECT company_id FROM users ORDER BY 1`, minRevenue)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	builder := profile.NewBuilder(pool)
	type changed struct {
		f    profile.Features
		text string
		hash string
	}
	var todo []changed
	for _, id := range ids {
		f, err := builder.Build(ctx, id)
		if err != nil {
			return err
		}
		hash := profile.Hash(f)
		var fresh bool
		err = pool.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM company_profiles WHERE company_id = $1 AND profile_hash = $2)`,
			id, hash).Scan(&fresh)
		if err != nil {
			return err
		}
		if !fresh {
			todo = append(todo, changed{f: f, text: profile.Text(f), hash: hash})
		}
	}
	log.Info("profiles built", "companies", len(ids), "changed", len(todo))
	if len(todo) == 0 {
		return nil
	}

	for _, c := range todo {
		features, err := json.Marshal(c.f)
		if err != nil {
			return err
		}
		_, err = pool.Exec(ctx, `
			INSERT INTO company_profiles (company_id, features, profile_text, profile_hash, updated_at)
			VALUES ($1, $2, $3, $4, now())
			ON CONFLICT (company_id) DO UPDATE SET features = EXCLUDED.features, profile_text = EXCLUDED.profile_text,
				profile_hash = EXCLUDED.profile_hash, updated_at = now()`,
			c.f.CompanyID, features, c.text, c.hash)
		if err != nil {
			return err
		}
	}
	log.Info("profiles saved", "count", len(todo))
	return nil
}

// disableOthers отключает прежние демо-учётки, которых нет в demoUsers: войти под ними нельзя, выданные cookie
// перестают действовать, а их запуски, разборы и отзывы остаются в базе.
func disableOthers(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	logins := make([]string, len(demoUsers))
	for i, u := range demoUsers {
		logins[i] = u.login
	}
	tag, err := pool.Exec(ctx, `UPDATE users SET password_hash = NULL, disabled_at = now() WHERE disabled_at IS NULL AND NOT login = ANY ($1)`, logins)
	return tag.RowsAffected(), err
}

// setPasswords ставит демо-пользователям хэш пароля, если его нет или он не подходит к password.
// Возвращает число обновлённых пользователей.
func setPasswords(ctx context.Context, pool *pgxpool.Pool, password string) (int, error) {
	updated := 0
	for _, u := range demoUsers {
		var hash *string
		if err := pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE login = $1`, u.login).Scan(&hash); err != nil {
			return updated, err
		}
		if hash != nil && bcrypt.CompareHashAndPassword([]byte(*hash), []byte(password)) == nil {
			continue
		}
		fresh, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return updated, err
		}
		if _, err := pool.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE login = $1`, u.login, string(fresh)); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}
