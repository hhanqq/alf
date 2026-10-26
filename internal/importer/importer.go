// Package importer загружает CSV кейса в Postgres: компании, связи с физлицами, платежи.
//
// Строки разбираются и чистятся в Go и через COPY попадают во временные таблицы.
// Дальше SQL отбрасывает неоднозначные ID, схлопывает дубли платежей и заменяет данные целиком
// в одной транзакции. Повторный запуск на тех же файлах пропускается по контрольной сумме.
package importer

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

const (
	CompaniesFile   = "df_Uid_data_hack.csv"
	PersonLinksFile = "df_Fid_Uid_link_hack.csv"
	PaymentsFile    = "df_Uid_payment_hack.csv"
)

// LargeRevenue — порог крупного бизнеса из кейса, руб.
const LargeRevenue = 15e9

// Stats — итог импорта, сохраняется в import_runs.stats.
type Stats struct {
	Skipped bool `json:"skipped,omitzero"` // файлы не изменились с прошлого импорта

	Companies   FileStats `json:"companies"`
	PersonLinks FileStats `json:"person_links"`
	Payments    FileStats `json:"payments"`

	// ID, под которым в выгрузке несколько разных компаний. Такие строки не загружаем.
	AmbiguousCompanyIDs []string `json:"ambiguous_company_ids,omitzero"`

	CompaniesLoaded    int64 `json:"companies_loaded"`
	CompaniesDeleted   int64 `json:"companies_deleted"`
	PersonLinksLoaded  int64 `json:"person_links_loaded"`
	PersonLinksSkipped int64 `json:"person_links_skipped"` // ссылаются на неоднозначный ID
	PaymentsLoaded     int64 `json:"payments_loaded"`
	PaymentsMerged     int64 `json:"payments_merged"`  // повторы пары payer→beneficiary, суммированы
	PaymentsSkipped    int64 `json:"payments_skipped"` // ссылаются на неоднозначный ID
	SelfPayments       int64 `json:"self_payments"`
	LargeCompanies     int64 `json:"large_companies"` // выручка от 15 млрд руб. — целевой сегмент
}

// companyColumns — колонки companies, которые заполняет COPY. okved_section считается в SQL.
var companyColumns = []string{
	"id", "org_type", "ownership", "age_gradation", "eco_stage",
	"okved_code", "okved_name", "okved_division", "negative_mark",
	"workers_fns", "workers_spark", "client_type",
	"has_rko", "has_guarantee", "has_loan", "has_leasing", "has_deposit", "has_salary_project", "has_factoring",
	"fts_flag", "fts_countries", "revenue", "group_id", "city", "region",
}

var (
	ageGradations     = []string{"0-3", "4-7", "8-15", "16-25", "Более 25"}
	workersGradations = []string{"Менее 15", "16-100", "101-250", "Более 251"}
	clientTypes       = []string{"CLIENT", "CLOSE_CLIENT", "PROSPECT"}
)

// source описывает один входной файл: какие колонки CSV нужны и как строка превращается в строку COPY.
type source struct {
	file    string
	headers []string
	table   string
	columns []string
	row     func(f *csvFile) ([]any, error) // io.EOF в конце файла
}

var sources = []source{
	{
		file: CompaniesFile,
		headers: []string{
			"SYNTHETIC_U", "ORG_TYPE", "OKFS_NAME", "COMPANY_AGE_YEARS_GRADATION", "ECO_MARK_LABEL",
			"MAINOKVED_CODE", "MAINOKVED_NAME", "NEGATIVEMARK", "AMOUNT_WORKERS_FNS_GRADATION",
			"AMOUNT_WORKERS_SPARK_GRADATION", "CL_TYPE", "CL_PRODUCT_RKO_MARK", "CL_PRODUCT_GAR_MARK",
			"CL_PRODUCT_LOA_MARK", "CL_PRODUCT_LEA_MARK", "CL_PRODUCT_DEP_MARK", "CL_PRODUCT_ZPP_MARK",
			"FACTORING_MARK", "FTS_FLAG", "FTS_COUNTRY_NAME", "REVENUE_COMPANY", "GROUP_ID", "CITY", "REGION",
		},
		table:   "stg_companies",
		columns: companyColumns,
		row:     companyRow,
	},
	{
		file:    PersonLinksFile,
		headers: []string{"SYNTHETIC_F", "CITY_NAME", "RC_NAME", "SYNTHETIC_U"},
		table:   "stg_person_links",
		columns: []string{"person_id", "company_id", "city", "region"},
		row:     personLinkRow,
	},
	{
		file:    PaymentsFile,
		headers: []string{"BENEFICIARY", "PAYER", "PAY_AMT", "PAY_CNT"},
		table:   "stg_payments",
		columns: []string{"payer_id", "beneficiary_id", "amount", "cnt"},
		row:     paymentRow,
	},
}

// Run импортирует файлы из dataDir. Без force пропускает импорт, если файлы не менялись.
func Run(ctx context.Context, conn *pgx.Conn, dataDir string, force bool, log *slog.Logger) (Stats, error) {
	var stats Stats

	checksum, err := filesChecksum(dataDir, CompaniesFile, PersonLinksFile, PaymentsFile)
	if err != nil {
		return stats, err
	}

	if !force {
		var last string
		err := conn.QueryRow(ctx,
			`SELECT checksum FROM import_runs WHERE finished_at IS NOT NULL ORDER BY id DESC LIMIT 1`).Scan(&last)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return stats, fmt.Errorf("read last import: %w", err)
		}
		if last == checksum {
			log.Info("input files unchanged, import skipped", "checksum", checksum)
			stats.Skipped = true
			return stats, nil
		}
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return stats, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // после Commit — no-op

	_, err = tx.Exec(ctx, `
		CREATE TEMP TABLE stg_companies (LIKE companies INCLUDING DEFAULTS) ON COMMIT DROP;
		CREATE TEMP TABLE stg_person_links (person_id text, company_id text, city text, region text) ON COMMIT DROP;
		CREATE TEMP TABLE stg_payments (payer_id text, beneficiary_id text, amount numeric(20, 2), cnt integer) ON COMMIT DROP;`)
	if err != nil {
		return stats, fmt.Errorf("create staging tables: %w", err)
	}

	fileStats := []*FileStats{&stats.Companies, &stats.PersonLinks, &stats.Payments}
	for i, src := range sources {
		n, err := copyFile(ctx, tx, dataDir, src, fileStats[i])
		if err != nil {
			return stats, fmt.Errorf("%s: %w", src.file, err)
		}
		log.Info("file staged", "file", src.file, "rows", fileStats[i].Rows, "staged", n, "rejected", fileStats[i].Rejected)
	}

	if err := merge(ctx, tx, &stats); err != nil {
		return stats, err
	}

	statsJSON, err := json.Marshal(stats)
	if err != nil {
		return stats, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO import_runs (checksum, stats, finished_at) VALUES ($1, $2, now())`, checksum, statsJSON)
	if err != nil {
		return stats, fmt.Errorf("save import run: %w", err)
	}

	return stats, tx.Commit(ctx)
}

func copyFile(ctx context.Context, tx pgx.Tx, dataDir string, src source, stats *FileStats) (int64, error) {
	f, err := openData(dataDir, src.file)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	csvf, err := newCSVFile(bufio.NewReaderSize(f, 1<<20), stats, src.headers...)
	if err != nil {
		return 0, err
	}

	rows := pgx.CopyFromFunc(func() ([]any, error) {
		row, err := src.row(csvf)
		if err == io.EOF {
			return nil, nil
		}
		return row, err
	})
	return tx.CopyFrom(ctx, pgx.Identifier{src.table}, src.columns, rows)
}

// merge переносит данные из временных таблиц в основные.
func merge(ctx context.Context, tx pgx.Tx, stats *Stats) error {
	rows, err := tx.Query(ctx, `SELECT id FROM stg_companies GROUP BY id HAVING count(*) > 1 ORDER BY id`)
	if err != nil {
		return err
	}
	ambiguous, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("find ambiguous ids: %w", err)
	}
	stats.AmbiguousCompanyIDs = ambiguous

	setCols := make([]string, 0, len(companyColumns))
	for _, c := range slices.Concat(companyColumns[1:], []string{"okved_section"}) {
		setCols = append(setCols, c+" = EXCLUDED."+c)
	}

	queries := []struct {
		name string
		sql  string
		dst  *int64
	}{
		{"drop ambiguous companies", `DELETE FROM stg_companies WHERE id = ANY($1)`, nil},
		{"map okved sections", `
			UPDATE stg_companies s SET okved_section = o.code
			FROM okved_sections o
			WHERE s.okved_division BETWEEN o.division_from AND o.division_to`, nil},
		// Компании демо-пользователей, запусков агента, диалогов и доступа к компаниям не удаляем: на них ссылаются
		// users, agent_runs, conversations и user_companies.
		{"delete missing companies", `
			DELETE FROM companies c WHERE NOT EXISTS (SELECT 1 FROM stg_companies s WHERE s.id = c.id)
				AND NOT EXISTS (SELECT 1 FROM users u WHERE u.company_id = c.id)
				AND NOT EXISTS (SELECT 1 FROM agent_runs ar WHERE ar.company_id = c.id)
				AND NOT EXISTS (SELECT 1 FROM conversations cv WHERE cv.company_id = c.id)
				AND NOT EXISTS (SELECT 1 FROM user_companies uc WHERE uc.company_id = c.id)`,
			&stats.CompaniesDeleted},
		{"upsert companies", `
			INSERT INTO companies SELECT * FROM stg_companies
			ON CONFLICT (id) DO UPDATE SET ` + strings.Join(setCols, ", "),
			&stats.CompaniesLoaded},
		{"truncate links and payments", `TRUNCATE person_links, payments`, nil},
		{"insert person links", `
			INSERT INTO person_links (person_id, company_id, city, region)
			SELECT DISTINCT ON (person_id, company_id) person_id, company_id, city, region
			FROM stg_person_links
			WHERE company_id <> ALL($1)
			ORDER BY person_id, company_id`, &stats.PersonLinksLoaded},
		{"insert payments", `
			INSERT INTO payments (payer_id, beneficiary_id, amount, cnt)
			SELECT payer_id, beneficiary_id, sum(amount), sum(cnt)
			FROM stg_payments
			WHERE payer_id <> ALL($1) AND beneficiary_id <> ALL($1)
			GROUP BY payer_id, beneficiary_id`, &stats.PaymentsLoaded},
	}
	for _, q := range queries {
		var args []any
		if strings.Contains(q.sql, "$1") {
			args = []any{ambiguous}
		}
		tag, err := tx.Exec(ctx, q.sql, args...)
		if err != nil {
			return fmt.Errorf("%s: %w", q.name, err)
		}
		if q.dst != nil {
			*q.dst = tag.RowsAffected()
		}
	}

	var staged int64
	err = tx.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM stg_person_links WHERE company_id = ANY($1)),
			(SELECT count(*) FROM stg_payments WHERE payer_id = ANY($1) OR beneficiary_id = ANY($1)),
			(SELECT count(*) FROM stg_payments),
			(SELECT count(*) FROM payments WHERE is_self),
			(SELECT count(*) FROM companies WHERE revenue >= $2)`, ambiguous, LargeRevenue).
		Scan(&stats.PersonLinksSkipped, &stats.PaymentsSkipped, &staged, &stats.SelfPayments, &stats.LargeCompanies)
	if err != nil {
		return fmt.Errorf("collect stats: %w", err)
	}
	stats.PaymentsMerged = staged - stats.PaymentsSkipped - stats.PaymentsLoaded
	return nil
}

func companyRow(f *csvFile) ([]any, error) {
	for {
		r, err := f.next()
		if err != nil {
			return nil, err
		}
		id := r.raw("SYNTHETIC_U")
		if !validID(id, "U_") {
			f.stats.Rejected++
			continue
		}
		return []any{
			id,
			r.text("ORG_TYPE"),
			r.text("OKFS_NAME"),
			r.enum("COMPANY_AGE_YEARS_GRADATION", ageGradations...),
			r.text("ECO_MARK_LABEL"),
			r.text("MAINOKVED_CODE"),
			r.text("MAINOKVED_NAME"),
			r.okvedDivision("MAINOKVED_CODE"),
			r.flag("NEGATIVEMARK"),
			r.enum("AMOUNT_WORKERS_FNS_GRADATION", workersGradations...),
			r.enum("AMOUNT_WORKERS_SPARK_GRADATION", workersGradations...),
			r.enum("CL_TYPE", clientTypes...),
			r.flag("CL_PRODUCT_RKO_MARK"),
			r.flag("CL_PRODUCT_GAR_MARK"),
			r.flag("CL_PRODUCT_LOA_MARK"),
			r.flag("CL_PRODUCT_LEA_MARK"),
			r.flag("CL_PRODUCT_DEP_MARK"),
			r.flag("CL_PRODUCT_ZPP_MARK"),
			r.flag("FACTORING_MARK"),
			r.flag("FTS_FLAG"),
			r.list("FTS_COUNTRY_NAME"),
			r.revenue("REVENUE_COMPANY"),
			r.text("GROUP_ID"),
			r.text("CITY"),
			r.text("REGION"),
		}, nil
	}
}

func personLinkRow(f *csvFile) ([]any, error) {
	for {
		r, err := f.next()
		if err != nil {
			return nil, err
		}
		personID, companyID := r.raw("SYNTHETIC_F"), r.raw("SYNTHETIC_U")
		if !validID(personID, "F_") || !validID(companyID, "U_") {
			f.stats.Rejected++
			continue
		}
		return []any{personID, companyID, r.text("CITY_NAME"), r.text("RC_NAME")}, nil
	}
}

func paymentRow(f *csvFile) ([]any, error) {
	for {
		r, err := f.next()
		if err != nil {
			return nil, err
		}
		payer, beneficiary := r.raw("PAYER"), r.raw("BENEFICIARY")
		amount, amountOK := parseNumber(r.raw("PAY_AMT"))
		cnt, cntOK := parseNumber(r.raw("PAY_CNT"))
		if !validID(payer, "U_") || !validID(beneficiary, "U_") ||
			!amountOK || amount == nil || *amount < 0 ||
			!cntOK || cnt == nil || *cnt < 0 || *cnt > 1<<31-1 {
			f.stats.Rejected++
			continue
		}
		return []any{payer, beneficiary, *amount, int32(*cnt)}, nil
	}
}

// openData открывает файл данных; если его нет, читает сжатый name.gz — так данные лежат в репозитории.
func openData(dir, name string) (io.ReadCloser, error) {
	f, err := os.Open(filepath.Join(dir, name))
	if !errors.Is(err, fs.ErrNotExist) {
		return f, err
	}
	gzf, err := os.Open(filepath.Join(dir, name+".gz"))
	if err != nil {
		return nil, fmt.Errorf("%s: neither the file nor %s.gz found in %s", name, name, dir)
	}
	zr, err := gzip.NewReader(gzf)
	if err != nil {
		gzf.Close()
		return nil, fmt.Errorf("%s.gz: %w", name, err)
	}
	return gzipFile{Reader: zr, file: gzf}, nil
}

type gzipFile struct {
	*gzip.Reader
	file *os.File
}

func (g gzipFile) Close() error {
	return errors.Join(g.Reader.Close(), g.file.Close())
}

// filesChecksum — sha256 по именам и распакованному содержимому файлов:
// сжатый и обычный файл с одинаковыми данными дают одну сумму.
func filesChecksum(dir string, names ...string) (string, error) {
	h := sha256.New()
	for _, name := range names {
		f, err := openData(dir, name)
		if err != nil {
			return "", err
		}
		h.Write([]byte(name))
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return "", fmt.Errorf("checksum %s: %w", name, err)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
