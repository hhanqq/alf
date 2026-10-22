-- Данные кейса: компании, связи с физлицами, платежи. Заполняет importer.

-- +goose Up
CREATE TABLE okved_sections (
    code          char(1)  PRIMARY KEY,
    name          text     NOT NULL,
    division_from smallint NOT NULL,
    division_to   smallint NOT NULL
);

INSERT INTO okved_sections (code, name, division_from, division_to) VALUES
    ('A', 'Сельское, лесное хозяйство, охота, рыболовство и рыбоводство', 1, 3),
    ('B', 'Добыча полезных ископаемых', 5, 9),
    ('C', 'Обрабатывающие производства', 10, 33),
    ('D', 'Обеспечение электрической энергией, газом и паром; кондиционирование воздуха', 35, 35),
    ('E', 'Водоснабжение; водоотведение, сбор и утилизация отходов', 36, 39),
    ('F', 'Строительство', 41, 43),
    ('G', 'Торговля оптовая и розничная; ремонт автотранспортных средств', 45, 47),
    ('H', 'Транспортировка и хранение', 49, 53),
    ('I', 'Деятельность гостиниц и предприятий общественного питания', 55, 56),
    ('J', 'Деятельность в области информации и связи', 58, 63),
    ('K', 'Деятельность финансовая и страховая', 64, 66),
    ('L', 'Деятельность по операциям с недвижимым имуществом', 68, 68),
    ('M', 'Деятельность профессиональная, научная и техническая', 69, 75),
    ('N', 'Деятельность административная и сопутствующие услуги', 77, 82),
    ('O', 'Государственное управление и обеспечение военной безопасности', 84, 84),
    ('P', 'Образование', 85, 85),
    ('Q', 'Деятельность в области здравоохранения и социальных услуг', 86, 88),
    ('R', 'Деятельность в области культуры, спорта, досуга и развлечений', 90, 93),
    ('S', 'Предоставление прочих видов услуг', 94, 96),
    ('T', 'Деятельность домашних хозяйств как работодателей', 97, 98),
    ('U', 'Деятельность экстерриториальных организаций', 99, 99);

CREATE TABLE companies (
    id                 text PRIMARY KEY,           -- SYNTHETIC_U
    org_type           text,
    ownership          text,                       -- OKFS_NAME
    age_gradation      text,                       -- COMPANY_AGE_YEARS_GRADATION
    eco_stage          text,                       -- ECO_MARK_LABEL
    okved_code         text,
    okved_name         text,
    okved_division     smallint,                   -- первые две цифры ОКВЭД
    okved_section      char(1) REFERENCES okved_sections (code),
    negative_mark      boolean,
    workers_fns        text,                       -- AMOUNT_WORKERS_FNS_GRADATION
    workers_spark      text,                       -- AMOUNT_WORKERS_SPARK_GRADATION
    client_type        text,                       -- CLIENT / CLOSE_CLIENT / PROSPECT
    has_rko            boolean,
    has_guarantee      boolean,
    has_loan           boolean,
    has_leasing        boolean,
    has_deposit        boolean,
    has_salary_project boolean,
    has_factoring      boolean,
    fts_flag           boolean,
    fts_countries      text[] NOT NULL DEFAULT '{}',
    revenue            numeric(20, 2),             -- годовая выручка, руб.
    group_id           text,
    city               text,
    region             text
);

CREATE INDEX companies_group_id_idx ON companies (group_id);
CREATE INDEX companies_okved_section_idx ON companies (okved_section);
CREATE INDEX companies_revenue_idx ON companies (revenue DESC NULLS LAST);
CREATE INDEX companies_fts_countries_idx ON companies USING gin (fts_countries);

-- Связь физлицо → компания. Город и регион на связи: у одного физлица они различаются между строками.
-- Компании без FK: часть связей ссылается на компании, которых нет в выгрузке.
CREATE TABLE person_links (
    person_id  text NOT NULL,                      -- SYNTHETIC_F
    company_id text NOT NULL,                      -- SYNTHETIC_U
    city       text,
    region     text,
    PRIMARY KEY (person_id, company_id)
);

CREATE INDEX person_links_company_id_idx ON person_links (company_id);

-- Агрегированные платежи. Без FK по той же причине. Платежи самой себе — внутренние переводы,
-- для анализа контрагентов их исключаем через is_self.
CREATE TABLE payments (
    payer_id       text           NOT NULL,
    beneficiary_id text           NOT NULL,
    amount         numeric(20, 2) NOT NULL,
    cnt            integer        NOT NULL,
    is_self        boolean GENERATED ALWAYS AS (payer_id = beneficiary_id) STORED,
    PRIMARY KEY (payer_id, beneficiary_id)
);

CREATE INDEX payments_beneficiary_id_idx ON payments (beneficiary_id);

CREATE TABLE import_runs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    started_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    checksum    text NOT NULL,                     -- sha256 входных файлов
    stats       jsonb NOT NULL DEFAULT '{}'
);

-- +goose Down
DROP TABLE import_runs;
DROP TABLE payments;
DROP TABLE person_links;
DROP TABLE companies;
DROP TABLE okved_sections;
