"""Сквозная проверка /v1/rank по HTTP: демо-новости × несколько профилей, затем повтор как пересчёт ленты.

python scripts/smoke_rank.py [http://localhost:8090]
"""
import json
import sys
from datetime import datetime, timedelta, timezone
from pathlib import Path

import httpx

sys.path.insert(0, str(Path(__file__).resolve().parent))
from calibrate_embeddings import PROFILES  # noqa: E402

FEATURES = {
    "fuel": {"okved_code": "46.71.2", "okved_name": "Торговля оптовая моторным топливом", "okved_section": "G",
             "okved_section_name": "Торговля оптовая и розничная", "okved_division": 46,
             "fts_countries": ["ГРУЗИЯ", "ПОЛЬША"], "assumed_currencies": ["GEL", "EUR"],
             "recipient_sections": {"C": 0.6}, "sender_sections": {"G": 0.5},
             "exposures": [{"factor": "oil_fuel", "weight": 1, "reasons": ["ОКВЭД 46.71.2"]},
                           {"factor": "key_rate", "weight": 0.8, "reasons": ["кредиты"]},
                           {"factor": "fx", "weight": 0.9, "reasons": ["ВЭД: ГРУЗИЯ, ПОЛЬША"]},
                           {"factor": "trade_sanctions", "weight": 0.7, "reasons": ["ВЭД"]},
                           {"factor": "tax_regulation", "weight": 0.3, "reasons": ["база"]}]},
    "grain": {"okved_code": "46.21.1", "okved_name": "Торговля оптовая зерном", "okved_section": "G",
              "okved_section_name": "Торговля оптовая и розничная", "okved_division": 46,
              "fts_countries": ["ЕГИПЕТ", "ТУРЦИЯ"], "assumed_currencies": ["USD", "TRY"],
              "recipient_sections": {"A": 0.7}, "sender_sections": {},
              "exposures": [{"factor": "agro_food", "weight": 1, "reasons": ["ОКВЭД 46.21.1"]},
                            {"factor": "fx", "weight": 0.9, "reasons": ["ВЭД"]},
                            {"factor": "trade_sanctions", "weight": 0.7, "reasons": ["ВЭД"]},
                            {"factor": "key_rate", "weight": 0.8, "reasons": ["кредиты"]}]},
    "horeca": {"okved_code": "56.10", "okved_name": "Деятельность ресторанов", "okved_section": "I",
               "okved_section_name": "Гостиницы и общепит", "okved_division": 56,
               "exposures": [{"factor": "consumer_demand", "weight": 1, "reasons": ["ОКВЭД 56.10"]},
                             {"factor": "labor_market", "weight": 0.4, "reasons": ["зарплатный проект"]},
                             {"factor": "inflation", "weight": 0.2, "reasons": ["база"]}]},
}


def main() -> None:
    url = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8090"
    root = Path(__file__).resolve().parents[2]
    demo = json.loads((root / "seed" / "demo_news.json").read_text(encoding="utf-8"))
    now = datetime.now(timezone.utc)
    news = [{"id": 1000 + i, "title": n["title"], "summary": n["summary"], "body": n["body"], "source": "demo",
             "trust": 1, "published_at": (now - timedelta(hours=n["hours_ago"])).isoformat().replace("+00:00", "Z")}
            for i, n in enumerate(demo)]
    # Перепечатка первой новости другим изданием — должна склеиться в сюжет.
    news.append({**news[0], "id": 2000, "title": "ЦБ оставил ключевую ставку без изменений — 14%",
                 "summary": "Совет директоров Банка России сохранил ставку, сославшись на устойчивую инфляцию."})
    profiles = [{"company_id": k, "hash": k + "-v1", "text": PROFILES[k], "features": {"company_id": k, **f}}
                for k, f in FEATURES.items()]

    with httpx.Client(timeout=300) as h:
        r = h.post(url + "/v1/rank", json={"news": news, "profiles": profiles})
        r.raise_for_status()
        results = r.json()["results"]
        assert len(results) == len(news), "по результату на каждую новость"
        for n, res in zip(news, results):
            e = res["enrichment"]
            top = sorted(res["matches"], key=lambda m: -m["score"])[:3]
            print(f"{res['status']:11s} dup={res['duplicate_of'] or '-':<5} {n['title'][:60]:60s} "
                  f"factors={e['factors']} top={[(m['company_id'], m['user_role'], m['score']) for m in top]}")
        dup = results[-1]
        assert dup["duplicate_of"] == news[0]["id"], f"перепечатка не склеилась: {dup['duplicate_of']}"

        # Пересчёт ленты: та же новость с готовой разметкой — без LLM, без поиска дубля.
        again = [{**news[0], "enrichment": results[0]["enrichment"]}]
        r = h.post(url + "/v1/rank", json={"news": again, "profiles": profiles})
        res = r.json()["results"][0]
        assert res["status"] == "ranked" and res["duplicate_of"] == 0 and res["matches"]
        print("rescore ok;", h.get(url + "/stats").json())


if __name__ == "__main__":
    main()
