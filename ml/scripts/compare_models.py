"""Сравнение моделей на разметке: путает ли модель словари (сырой ответ до исправлений), стоимость, токены, время.

LLM_API_KEY=... python scripts/compare_models.py [rounds] [model ...]
"""
import asyncio, json, os, sys, time
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
from app.classifier import SCHEMA, SYSTEM, user_prompt, validate
from app.config import Settings
from app.llm import LLM, LLMError
from app.taxonomy import EVENT_TYPES, FACTORS
from try_classifier import EXTRA

async def run(llm, model, news, schema):
    out = []
    async def one(n):
        t = time.time()
        try:
            raw, u = await llm.chat_json(model, SYSTEM, user_prompt(n), max_tokens=700, schema=schema)
        except LLMError as e:
            return n, None, e.usage, time.time() - t, str(e)
        return n, raw, u, time.time() - t, None
    return await asyncio.gather(*(one(n) for n in news))

async def main():
    s = Settings()
    rounds = int(sys.argv[1]) if len(sys.argv) > 1 else 2
    models = sys.argv[2:] or ["google/gemma-4-26b-a4b-it", "deepseek/deepseek-v4.1-flash"]
    demo = json.load(open(os.path.join(os.path.dirname(__file__), "../../seed/demo_news.json"), encoding="utf-8"))
    news = [{"id": n["id"], "source": "demo", **{k: n[k] for k in ("title", "summary", "body")}} for n in demo] + EXTRA
    llm = LLM(s.llm_base_url, s.llm_api_key, 120, 8)
    summary = {}
    for model in models:
        for schema_on in (True, False):
            tag = f"{model} schema={'on' if schema_on else 'off'}"
            st = dict(calls=0, errors=0, bad_factor=0, bad_event=0, cost=0.0, tin=0, tout=0, lat=[], examples=[])
            factors_by_news = {}
            for _ in range(rounds):
                for n, raw, u, lat, err in await run(llm, model, news, SCHEMA if schema_on else None):
                    st["calls"] += 1
                    if u:
                        st["cost"] += u.cost_rub; st["tin"] += u.tokens_in; st["tout"] += u.tokens_out
                    st["lat"].append(lat)
                    if raw is None:
                        st["errors"] += 1; st["examples"].append(f"{n['id']}: ERROR {err[:80]}"); continue
                    bf = [f for f in raw.get("factors") or [] if f not in FACTORS]
                    if bf: st["bad_factor"] += 1; st["examples"].append(f"{n['id']}: factors {raw.get('factors')}")
                    if raw.get("event_type") not in EVENT_TYPES:
                        st["bad_event"] += 1; st["examples"].append(f"{n['id']}: event_type {raw.get('event_type')}")
                    factors_by_news.setdefault(n["id"], []).append(validate(raw, model)["factors"][:2])
            st["lat"] = sorted(st["lat"])
            summary[tag] = st
            print(f"\n== {tag}: calls={st['calls']} errors={st['errors']} bad_factors={st['bad_factor']} bad_event={st['bad_event']}")
            print(f"   cost={st['cost']:.4f} RUB ({st['cost']/st['calls']:.4f}/news) tokens in={st['tin']//st['calls']} out={st['tout']//st['calls']} per news; "
                  f"latency p50={st['lat'][len(st['lat'])//2]:.1f}s max={st['lat'][-1]:.1f}s")
            for ex in st["examples"][:8]: print("   ", ex)
            for nid, fs in factors_by_news.items(): print(f"   {str(nid):28s} {fs}")

if __name__ == "__main__":
    asyncio.run(main())
