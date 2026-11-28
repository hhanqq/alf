"""Holdout-срез ноября (эксперимент F): выгрузка кандидатов из прод-БД для разметки.

Прод-БД (контейнер alf-postgres-1, БД alf, user alf):
  news(id,title,summary,body,published_at,story_id,status,content_*)
  news_enrichment(news_id, relevant, event_type, okved_*, entities, countries,
                  currencies, commodities, factors, key_facts, importance, markets, impact)
  stories, company_profiles, user_companies

Состояние на 28.11: news 2640 шт (20.10–28.11), после 01.11 — 2511,
  distinct story_id в ноябре — 1527 (сюжетов много: нужна выборка).
  news_enrichment покрывает все 2640. company_profiles — 115.

План пайплайна (по образцу bench_build_v3/b2):
1. Выгрузить x_news.json (news + enrichment join) и x_profiles.json
   (company_profiles → формат bench_profiles.convert) в work-папку.
2. Выбрать срез: N сюжетов ноября (критерий — свежесть + разнообразие
   факторов; ~48-60 событий как в постановке) → пул пар (новость × компания × роль)
   по 12-14 профилям стенда.
3. Прогнать dev-стенд: classify + score → frozen-снимок (cosine, enrichment,
   breakdowns) — аналог rank-v7.2-geo.json.
4. Два LLM-прохода разметки grade 0/1/2 по rubric_link/v4 → labels_{a,b}.jsonl
   → bench_labels.merge_grade → agreement.json → аудит.
5. Собрать benchmark-holdout.json (development_slice-аналог) и прогнать
   rank_lab/judge15_lab на нём — честная проверка JUDGE_CHECK/LINK_CHECK.

Запуск выгрузки (на сервере, только чтение):
  docker exec alf-postgres-1 psql -U alf -d alf -At -c "<SELECT>" > x_news.json
"""
import json
import subprocess

import sys
from pathlib import Path

OUT = Path(__file__).resolve().parents[2] / "bench" / "holdout-work"
HOLDOUT_FROM = "2026-11-01"

NEWS_SQL = """
select json_agg(row_to_json(t)) from (
  select n.id, n.title, n.summary, n.body, n.published_at, n.story_id,
         n.site, e.relevant, e.event_type, e.okved_sections, e.okved_divisions,
         e.entities, e.countries, e.currencies, e.commodities, e.factors,
         e.key_facts, e.importance, e.markets, e.impact
  from news n left join news_enrichment e on e.news_id = n.id
  where n.published_at >= '{since}' and n.story_id is not null
  order by n.published_at
) t
"""

PROFILES_SQL = """
select json_agg(row_to_json(t)) from company_profiles t
"""


def dump(sql: str, out: Path) -> None:
    r = subprocess.run(
        ["ssh", "jury", f"docker exec alf-postgres-1 psql -U alf -d alf -At -c \"{sql}\""],
        capture_output=True, text=True, timeout=300)
    if r.returncode != 0:
        raise SystemExit(f"psql failed: {r.stderr[:500]}")
    out.write_text(r.stdout, encoding="utf-8")
    print(f"{out}: {out.stat().st_size} bytes")


def main() -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    dump(NEWS_SQL.format(since=HOLDOUT_FROM), OUT / "x_news.json")
    dump(PROFILES_SQL, OUT / "x_profiles.json")
    print("далее: выборка сюжетов → build скрипт по образцу bench_build_v3")


if __name__ == "__main__":
    main()
