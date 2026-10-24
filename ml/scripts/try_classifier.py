"""Прогон LLM-классификатора на демо-новостях и неделовых примерах: разметка, время, стоимость.

LLM_API_KEY=... python scripts/try_classifier.py [../seed/demo_news.json]
"""
import asyncio, json, os, sys, time
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
from app.classifier import Classifier
from app.config import Settings
from app.llm import LLM, Budget

EXTRA = [
    {"id": -1, "source": "rbc", "title": "«Спартак» обыграл ЦСКА в дерби и вышел на второе место",
     "summary": "Победный мяч забил полузащитник на 87-й минуте."},
    {"id": -2, "source": "interfax", "title": "В Подмосковье сгорел частный дом, пострадавших нет", "summary": ""},
    {"id": -3, "source": "rbc", "title": "Певица отменила концерты в Москве из-за болезни", "summary": ""},
    {"id": -4, "source": "interfax", "title": "Минфин предложил повысить НДС для импортных товаров из Китая до 22%",
     "summary": "Мера затронет импортёров электроники и бытовой техники с 2027 года."},
]

async def main():
    s = Settings()
    path = sys.argv[1] if len(sys.argv) > 1 else "../seed/demo_news.json"
    items = json.load(open(path, encoding="utf-8"))
    news = [{"id": i, **n} for i, n in enumerate(items, 1)] + EXTRA
    budget = Budget(100)
    clf = Classifier(LLM(s.llm_base_url, s.llm_api_key, s.llm_timeout_s, s.llm_concurrency), budget,
                     s.classify_model, s.classify_fallback_model, s.classify_body_chars)
    t = time.time()
    res = await asyncio.gather(*(clf.classify(n) for n in news))
    for n, e in zip(news, res):
        print(f"\n[{n['id']}] {n['title']}")
        print(f"  relevant={e['relevant']} type={e['event_type']} imp={e['importance']} model={e['model']}")
        print(f"  factors={e['factors']} sections={e['okved_sections']} divisions={e['okved_divisions']}")
        print(f"  countries={e['countries']} currencies={e['currencies']} commodities={e['commodities']}")
        print(f"  facts={e['key_facts']}")
    print(f"\n{len(news)} news in {time.time() - t:.1f}s; budget: {budget.snapshot()}")

if __name__ == "__main__":
    asyncio.run(main())
