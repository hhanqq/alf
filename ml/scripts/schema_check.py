"""Соблюдает ли модель схему разметки: сырые значения вне словарей (до правки кодом), цена, время.

python -m scripts.schema_check <rounds> <model> [model ...]   (в контейнере ML, бенчмарк в /srv/bench)
"""
import asyncio
import json
import sys
import time

from app.classifier import SCHEMA, SYSTEM, user_prompt
from app.config import Settings
from app.llm import LLM, LLMError
from app.markets import MARKETS
from app.taxonomy import ENTITY_TYPES, EVENT_TYPES, FACTORS


def violations(raw: dict) -> list[str]:
    bad = []
    if raw.get("event_type") not in EVENT_TYPES:
        bad.append(f"event_type={raw.get('event_type')}")
    bad += [f"factor={f}" for f in raw.get("factors") or [] if f not in FACTORS]
    bad += [f"market={m}" for m in raw.get("markets") or [] if m not in MARKETS]
    bad += [f"entity_type={x.get('type')}" for x in raw.get("entities") or [] if isinstance(x, dict)
            and x.get("type") not in ENTITY_TYPES]
    missing = [k for k in SCHEMA["required"] if k not in raw]
    bad += [f"missing={k}" for k in missing]
    return bad


async def main(rounds: int, models: list[str]) -> None:
    s = Settings()
    data = json.load(open("/srv/bench/benchmark.json", encoding="utf-8"))
    news = data["news"]
    llm = LLM(s.llm_base_url, s.llm_api_key, 120, 8)
    for model in models:
        calls = errors = bad_calls = 0
        cost, lat, examples = 0.0, [], []
        for _ in range(rounds):
            async def one(n):
                t = time.monotonic()
                try:
                    raw, u = await llm.chat_json(model, SYSTEM, user_prompt(n), max_tokens=900, schema=SCHEMA)
                    return raw, u, time.monotonic() - t, None
                except LLMError as e:
                    return None, e.usage, time.monotonic() - t, str(e)
            for raw, u, dt, err in await asyncio.gather(*(one(n) for n in news)):
                calls += 1
                lat.append(dt)
                cost += (u.cost_rub if u else 0)
                if err:
                    errors += 1
                    examples.append(err[:120])
                    continue
                v = violations(raw)
                if v:
                    bad_calls += 1
                    examples += v
        lat.sort()
        print(json.dumps({"model": model, "calls": calls, "errors": errors, "calls_with_violations": bad_calls,
                          "cost_rub_per_news": round(cost / max(1, calls), 4),
                          "latency_p50_s": round(lat[len(lat) // 2], 1), "examples": examples[:12]},
                         ensure_ascii=False), flush=True)


asyncio.run(main(int(sys.argv[1]), sys.argv[2:]))
