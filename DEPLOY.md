# Деплой на сервере финала

Два независимых compose-проекта на одном хосте: **prod** (замороженная версия, показ жюри) и **dev** (рабочая ветка `ml` для экспериментов).

## Раскладка на сервере

```
/opt/alf-prod/   # код на main@01c80d7 (или финальный SHA), .env, docker-compose.yml
/opt/alf-dev/    # код на ветке ml, .env.dev, docker-compose.yml + docker-compose.dev.yml
```

Репозиторий приватный: код попадает на сервер через `git clone` с deploy-ключом или через `rsync`/`git archive` с машины разработчика.

## Секреты (.env, не коммитятся)

Обязательные переменные (шаблон — `.env.example`):

| Переменная | Назначение |
|---|---|
| `POSTGRES_PASSWORD` | пароль PostgreSQL (лучше сгенерировать `openssl rand -hex 16`) |
| `APP_SECRET` | подпись сессий и токенов Tool API (`openssl rand -hex 32`) |
| `DEMO_PASSWORD` | пароль демо-пользователей (default `alfa-demo-2026`) |
| `LLM_API_KEY` | ключ LLM-шлюза организаторов |
| `LLM_BASE_URL` | `https://alfahack-gateway26.ru/v1` |
| `SEARXNG_SECRET` | секрет внутреннего поиска |
| `API_PORT` | prod: 8080, dev: 8081 |

## Prod (эталон / показ)

```bash
cd /opt/alf-prod
git checkout <SHA>            # для старта: 01c80d7b1ee78e218d2647920fb61dea54c70da5
cp .env.example .env           # заполнить секреты
docker compose up -d --build
docker compose ps              # все сервисы healthy
docker compose logs -f api     # проверка API
```

Миграции, импорт кейса, профили и аналитика применяются автоматически сервисами `migrate → importer → profiler → analytics`. Коллектор новостей стартует в фоне (`restart: unless-stopped`).

Проверка: открыть `http://<server>:8080` — должен показаться вход, после логина демо-пользователем доступна лента.

## Dev (эксперименты)

```bash
cd /opt/alf-dev
git checkout ml
cp .env.example .env.dev       # заполнить: API_PORT=8081, LLM_*, секреты
docker compose -p alf-dev --env-file .env.dev \
  -f docker-compose.yml -f docker-compose.dev.yml up -d --build
```

Отличия dev-окружения (`docker-compose.dev.yml`):

- API на порту **8081** (prod остаётся на 8080);
- код `ml/app`, `ml/scripts`, `ml/bench`, `ml/tests` смонтирован с хоста — правки применяются через `uvicorn --reload` без пересборки;
- bench-скрипты доступны в контейнере: `docker compose exec ml python /srv/scripts/bench.py --file benchmark-v4.json --slice v4-dev --only contracts`.

Отключить живой сборщик в dev (экономия запросов): `docker compose -p alf-dev ... up -d --scale collector=0`.

## Обновление prod на финальный SHA

```bash
cd /opt/alf-prod
git fetch && git checkout <final-sha>
docker compose build && docker compose up -d
```

Перед переключением: прогнать `bench --only contracts` и ключевой сценарий на dev, затем повторить на prod-кандидате.

## Эксплуатация

- **Логи**: `docker compose logs -f <svc>`; ключевые — `api`, `pipeline`, `ml`, `collector`.
- **Пересчёт ленты без LLM**: `docker compose run --rm pipeline /app/pipeline -rescore-only -rescore 168h`.
- **Статистика ML**: `docker compose exec api curl -s http://ml:8090/stats`.
- **Бюджеты LLM**: `RANK_DAILY_BUDGET_RUB`, `INSIGHT_DAILY_BUDGET_RUB` в `.env`; при исчерпании — `budget_stop` в отчётах.
- **Кэш разборов**: готовые insight кэшируются в Go по (сюжет, компания, роль, hash профиля) — повторные открытия карточки бесплатны.
- **Volumes**: `pgdata`, `qdrant`, `mlbudgets`, `hfcache` — данные переживают `down/up`; `down -v` СТИРАЕТ всё.
- **Первый старт TEI**: скачивает ~2.3 ГБ bge-m3, healthcheck ждёт до 30 мин — это норма.

## Проверки после деплоя

```bash
docker compose ps                                  # все healthy
docker compose exec api wget -qO- http://ml:8090/health
curl -s http://localhost:8080/api/health           # или открыть в браузере
docker compose exec ml python /srv/scripts/bench.py --file benchmark-v3.json --only contracts   # dev
```
