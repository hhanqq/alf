"""Лабораторный прогон /v1/assess без Qdrant: QuickAssessment не использует
векторный индекс, поэтому Agent собирается с index=None.

  python -m scripts.assess_lab --file benchmark-v3.json [--retry] [--limit N]
"""
import argparse
import asyncio
import json
import time
from collections import Counter
from pathlib import Path

from app.agent import Agent, AgentModels
from app.assessment import MAX_ITEMS as ASSESS_MAX_ITEMS, QuickAssessment
from app.config import Settings
from app.llm import LLM, Budget
from scripts.bench import BENCH, Bench, _models
from scripts.bench_tools import ToolServer


async def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--file", default="benchmark-v3.json")
    ap.add_argument("--retry", action="store_true")
    ap.add_argument("--limit", type=int, default=0)
    ap.add_argument("--max-rub", type=float, default=10.0)
    ap.add_argument("--out", default="")
    args = ap.parse_args()

    s = Settings()
    data = json.loads((BENCH / args.file).read_text(encoding="utf-8"))
    bench = Bench(data, judge="none", max_rub=args.max_rub)
    bench._tools = ToolServer()

    llm = LLM(s.llm_base_url, s.llm_api_key, s.llm_timeout_s, 8)
    budget = Budget(args.max_rub)
    agent = Agent(llm, budget, None,
                  AgentModels(_models(s.plan_models), _models(s.draft_models),
                              _models(s.verify_models), _models(s.chat_models)),
                  chat_verify=s.chat_verify, action_check=s.action_check)
    qa = QuickAssessment(agent, assess_retry=args.retry or s.assess_retry)

    groups: dict[tuple, list] = {}
    cases = bench.cases("impact")
    if args.limit:
        cases = cases[:args.limit]
    for case in cases:
        if not case.get("snapshot"):
            continue
        snap = bench.snapshot(case["snapshot"])
        groups.setdefault((case["company_id"], snap.case["role"]), []).append((case, snap))

    rows = []
    t0 = time.monotonic()
    for (cid, role), items in groups.items():
        for k in range(0, len(items), ASSESS_MAX_ITEMS):
            part = items[k:k + ASSESS_MAX_ITEMS]
            rels = {case["id"]: bench.live_relevance(snap) for case, snap in part}
            req = {"run_id": 1, "company_id": cid, "user_role": role,
                   "profile": part[0][1].company_profile(),
                   "tools": bench._tools.access(f"assesslab-{cid}-{role}-{k}", part[0][1]),
                   "items": [{"story_id": case["news_id"], "news": snap.news(),
                              "relevance": rels[case["id"]]}
                             for case, snap in part]}
            try:
                res = await qa.assess(req)
            except Exception as e:
                for case, _ in part:
                    rows.append({"id": case["id"], "status": "error", "error": str(e)[:200],
                                 "expected": case.get("tone"), "pass": False})
                continue
            by_story = {r["story_id"]: r for r in res.get("results") or []}
            for case, _ in part:
                r = by_story.get(case["news_id"]) or {}
                got = r.get("tone")
                rows.append({"id": case["id"], "status": "ok" if r else "missing",
                             "expected": case.get("tone"), "got": got,
                             "reason": (r.get("reason") or "")[:200],
                             "risks": len(r.get("risks") or []),
                             "opportunities": len(r.get("opportunities") or []),
                             "pass": got == case.get("tone")})

    ok = [r for r in rows if r["status"] == "ok"]
    summary = {
        "n": len(rows), "ok": len(ok),
        "accuracy": round(sum(r["pass"] for r in ok) / len(ok), 3) if ok else None,
        "unknown_share": round(sum(r.get("got") == "unknown" for r in ok) / len(ok), 3) if ok else None,
        "by_expected": {t: round(sum(r["pass"] for r in ok if r["expected"] == t)
                                 / max(1, sum(1 for r in ok if r["expected"] == t)), 3)
                        for t in sorted({r["expected"] for r in ok})},
        "statuses": dict(Counter(r["status"] for r in rows)),
        "seconds": round(time.monotonic() - t0, 1),
        "cost_rub": round(budget.spent_rub, 3),
        "retry": args.retry or s.assess_retry,
        "file": args.file,
    }
    out = Path(args.out) if args.out else BENCH / "lab" / f"assess-{'retry' if summary['retry'] else 'base'}-{int(time.time())}.json"
    out.write_text(json.dumps({"summary": summary, "rows": rows}, ensure_ascii=False, indent=1),
                   encoding="utf-8")
    print(json.dumps(summary, ensure_ascii=False, indent=1))
    print("отчёт:", out)


if __name__ == "__main__":
    asyncio.run(main())
