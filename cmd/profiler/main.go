// Команда profiler строит профили компаний целевого сегмента и заводит демо-пользователей.
// Идемпотентна: профиль пересчитывается, только если изменились признаки или нет эмбеддинга.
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

	"alf/internal/db"
	"alf/internal/embed"
	"alf/internal/importer"
	"alf/internal/profile"
)

// demoUsers — синтетические учётки для сквозного сценария: разные отрасли, продукты и роли.
// У топливного трейдера три роли, чтобы показать, как лента меняется от роли.
var demoUsers = []struct {
	login, name, role, company string
}{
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

func run(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	for _, u := range demoUsers {
		_, err := pool.Exec(ctx, `
			INSERT INTO users (login, display_name, role, company_id) VALUES ($1, $2, $3, $4)
			ON CONFLICT (login) DO UPDATE SET display_name = EXCLUDED.display_name, role = EXCLUDED.role, company_id = EXCLUDED.company_id`,
			u.login, u.name, u.role, u.company)
		if err != nil {
			return err
		}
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
			SELECT 1 FROM company_profiles WHERE company_id = $1 AND profile_hash = $2 AND embedding IS NOT NULL)`,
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

	texts := make([]string, len(todo))
	for i, c := range todo {
		texts[i] = c.text
	}
	emb := embed.New(cmp.Or(os.Getenv("EMBEDDINGS_URL"), "http://localhost:8081"))
	vecs, err := emb.Query(ctx, texts...)
	if err != nil {
		return err
	}

	for i, c := range todo {
		features, err := json.Marshal(c.f)
		if err != nil {
			return err
		}
		_, err = pool.Exec(ctx, `
			INSERT INTO company_profiles (company_id, features, profile_text, profile_hash, embedding, updated_at)
			VALUES ($1, $2, $3, $4, $5, now())
			ON CONFLICT (company_id) DO UPDATE SET features = EXCLUDED.features, profile_text = EXCLUDED.profile_text,
				profile_hash = EXCLUDED.profile_hash, embedding = EXCLUDED.embedding, updated_at = now()`,
			c.f.CompanyID, features, c.text, c.hash, vecs[i])
		if err != nil {
			return err
		}
	}
	log.Info("profiles saved", "count", len(todo))
	return nil
}
