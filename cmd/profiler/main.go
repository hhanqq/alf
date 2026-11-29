// Команда profiler строит профили компаний целевого сегмента и заводит демо-пользователей с паролем DEMO_PASSWORD.
// Идемпотентна: профиль пересчитывается, только если изменились признаки (по хэшу); эмбеддинг профиля считает ML по этому хэшу;
// хэш пароля — только если его нет или он не подходит к DEMO_PASSWORD.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"alf/internal/db"
	"alf/internal/demo"
	"alf/internal/importer"
	"alf/internal/profile"
)

// demoUsers — синтетические учётки для сквозного сценария: разные отрасли, продукты и роли.
// У топливного трейдера три роли, чтобы показать, как лента меняется от роли.
type demoUser struct {
	login, name, role, company string
}

var demoUsers = []demoUser{
	{"fuel-cfo", "Финансовый директор", "cfo", "U_26030"},
	{"fuel-treasurer", "Руководитель казначейства", "treasurer", "U_26030"},
	{"fuel-accountant", "Главный бухгалтер", "chief_accountant", "U_26030"},
	{"infra-ceo", "Генеральный директор", "ceo", "U_9250"},
	{"infra-cfo", "Финансовый директор", "cfo", "U_9250"},
	{"import-treasurer", "Руководитель казначейства", "treasurer", "U_1941"},
	{"import-owner", "Собственник", "owner", "U_1941"},
	{"grain-ceo", "Генеральный директор", "ceo", "U_34911"},
	{"logistics-cfo", "Финансовый директор", "cfo", "U_3263"},
	{"fashion-owner", "Собственник", "owner", "U_1595"},
	{"horeca-ceo", "Генеральный директор", "ceo", "U_212593"},
	{"realty-cfo", "Финансовый директор", "cfo", "U_99802"},
}

// groupLogin — демо-учётка с доступом ко всем пяти компаниям: компания выбирается внутри сессии, как роль.
const groupLogin = "holding"

func companyUsers() []demoUser {
	users := make([]demoUser, 0, len(demo.Companies)+1)
	for _, c := range demo.Companies {
		users = append(users, demoUser{login: c.Login, name: "", role: c.Roles[0], company: c.ID})
	}
	home := demo.Companies[0]
	return append(users, demoUser{login: groupLogin, name: "Группа компаний", role: home.Roles[0], company: home.ID})
}

// seedCompanyAccess открывает учётке группы все демо-компании. Роли в каждой — роли демо-компании (roles пусто).
// Существующие строки не меняются: доступ, выданный вручную, не перезаписывается.
func seedCompanyAccess(ctx context.Context, pool *pgxpool.Pool) error {
	for i, c := range demo.Companies {
		_, err := pool.Exec(ctx, `INSERT INTO user_companies (user_id, company_id, position)
			SELECT id, $2, $3 FROM users WHERE login = $1 ON CONFLICT DO NOTHING`, groupLogin, c.ID, i)
		if err != nil {
			return err
		}
	}
	return nil
}

func main() {
	companyOnly := flag.Bool("company-users-only", false, "создать только пять входов компаний и их профили без изменения старых учёток")
	bankOnly := flag.Bool("bank-user-only", false, "создать единый демовход и доступ к пяти компаниям без пересчёта профилей и ML")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.Default()

	pool, err := db.Open(ctx)
	if err != nil {
		log.Error("open db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	var runErr error
	if *bankOnly {
		runErr = seedBankUser(ctx, pool)
	} else if *companyOnly {
		runErr = runCompanyUsers(ctx, pool, log)
	} else {
		runErr = run(ctx, pool, log)
	}
	if runErr != nil {
		log.Error("profiler failed", "err", runErr)
		os.Exit(1)
	}
}

// defaultDemoPassword — пароль демо-пользователей, если DEMO_PASSWORD не задан. Публикуется в README для жюри.
const defaultDemoPassword = "alfa-demo-2026"

func run(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	users := append(append([]demoUser{}, demoUsers...), companyUsers()...)
	if err := seedUsers(ctx, pool, users); err != nil {
		return err
	}
	if err := seedCompanyAccess(ctx, pool); err != nil {
		return err
	}
	if err := clearCompanyPlaceholders(ctx, pool); err != nil {
		return err
	}
	updated, err := setUserPasswords(ctx, pool, cmp.Or(os.Getenv("DEMO_PASSWORD"), defaultDemoPassword), users)
	if err != nil {
		return err
	}
	log.Info("demo users ready", "users", len(users), "passwords_updated", updated)
	if err := seedDemoAccounts(ctx, pool); err != nil {
		return err
	}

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
	rows.Close()
	return buildProfiles(ctx, pool, log, ids)
}

// runCompanyUsers is the narrow deployment path: no legacy password reset, news
// classification, rescoring or paid ML call. Only these five profiles are built.
func runCompanyUsers(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	users := companyUsers()
	if err := seedUsers(ctx, pool, users); err != nil {
		return err
	}
	if err := seedCompanyAccess(ctx, pool); err != nil {
		return err
	}
	if err := clearCompanyPlaceholders(ctx, pool); err != nil {
		return err
	}
	updated, err := setUserPasswords(ctx, pool, cmp.Or(os.Getenv("DEMO_PASSWORD"), defaultDemoPassword), users)
	if err != nil {
		return err
	}
	log.Info("company users ready", "users", len(users), "passwords_updated", updated)
	if err := seedDemoAccounts(ctx, pool); err != nil {
		return err
	}
	ids := make([]string, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.company)
	}
	return buildProfiles(ctx, pool, log, ids)
}

// Only remove the synthetic label used by the first company-login implementation.
// Existing personal names, legacy aliases and all identity fields stay intact.
func clearCompanyPlaceholders(ctx context.Context, pool *pgxpool.Pool) error {
	for _, c := range demo.Companies {
		if _, err := pool.Exec(ctx, `UPDATE users SET display_name='' WHERE login=$1 AND company_id=$2 AND display_name='Представитель компании'`, c.Login, c.ID); err != nil {
			return err
		}
	}
	return nil
}

func seedUsers(ctx context.Context, pool *pgxpool.Pool, users []demoUser) error {
	for _, u := range users {
		_, err := pool.Exec(ctx, `INSERT INTO users (login, display_name, role, company_id) VALUES ($1, $2, $3, $4) ON CONFLICT (login) DO NOTHING`, u.login, u.name, u.role, u.company)
		if err != nil {
			return err
		}
		var company string
		if err := pool.QueryRow(ctx, `SELECT company_id FROM users WHERE login=$1`, u.login).Scan(&company); err != nil {
			return err
		}
		if company != u.company {
			return fmt.Errorf("login %s already belongs to another company", u.login)
		}
	}
	return nil
}

func buildProfiles(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger, ids []string) error {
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

// setPasswords ставит демо-пользователям хэш пароля, если его нет или он не подходит к password.
// Возвращает число обновлённых пользователей.
func setPasswords(ctx context.Context, pool *pgxpool.Pool, password string) (int, error) {
	return setUserPasswords(ctx, pool, password, demoUsers)
}

func setUserPasswords(ctx context.Context, pool *pgxpool.Pool, password string, users []demoUser) (int, error) {
	updated := 0
	for _, u := range users {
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

func seedDemoAccounts(ctx context.Context, pool *pgxpool.Pool) error {
	if err := seedBankUser(ctx, pool); err != nil {
		return err
	}
	return seedMultiCompanyUser(ctx, pool, demo.PublicLogin, "Участник показа", demo.PublicLogin)
}

func seedBankUser(ctx context.Context, pool *pgxpool.Pool) error {
	return seedMultiCompanyUser(ctx, pool, demo.BankLogin, "Эксперт из Альфа-банка", cmp.Or(os.Getenv("DEMO_PASSWORD"), defaultDemoPassword))
}

func seedMultiCompanyUser(ctx context.Context, pool *pgxpool.Pool, login, name, password string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	_, err = tx.Exec(ctx, `INSERT INTO users(login,display_name,role,company_id)
		VALUES($1,$2,'ceo',$3) ON CONFLICT(login) DO NOTHING`, login, name, demo.BankCompanyID)
	if err != nil {
		return err
	}
	var id int64
	var company string
	var hash *string
	if err := tx.QueryRow(ctx, `SELECT id,company_id,password_hash FROM users WHERE login=$1 FOR UPDATE`, login).Scan(&id, &company, &hash); err != nil {
		return err
	}
	if company != demo.BankCompanyID {
		return fmt.Errorf("demo login %s already belongs to another company", login)
	}
	for _, c := range demo.Companies {
		_, err := tx.Exec(ctx, `INSERT INTO user_companies(user_id,company_id,roles) VALUES($1,$2,$3)
			ON CONFLICT(user_id,company_id) DO UPDATE SET roles=excluded.roles`, id, c.ID, c.Roles)
		if err != nil {
			return err
		}
	}
	if hash == nil || bcrypt.CompareHashAndPassword([]byte(*hash), []byte(password)) != nil {
		fresh, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash=$1 WHERE id=$2`, string(fresh), id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
