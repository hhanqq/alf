"""A0/A1 (ML_JURY_FINAL_PLAN): прогон отдельных insight-кейсов v4-dev с записью
четырёх состояний — черновик после код-проверки, решения проверяющей модели
(apply_review), ответ после дозаполнения и финальный фильтрованный разбор.

  python -m scripts.a0_cases --cases C01,C02,C05,C06,V4I09,V4I10 \
      --file benchmark-v4.json --slice v4-dev --out bench/a0/a0-base.json

Судья — offline: решения складываются в judge_queue и пишутся рядом с результатом
(*.judge.jsonl), LLM-вызовов судьи нет. СтNavигация по шагам — в events каждого кейса.
"""
import argparse
import asyncio
import copy
import json
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

import app.agent as agent_mod  # noqa: E402
from scripts.bench import BENCH, Bench, PRICE  # noqa: E402
from scripts.bench_v4 import development_slice  # noqa: E402

STATES = []  # события проверок текущего кейса: check_insight / apply_review


def _wrap():
    orig_check = agent_mod.check_insight
    orig_review = agent_mod.apply_review
    orig_verify = agent_mod.Agent._verify

    def check_insight(raw, sources):
        ins, dropped = orig_check(raw, sources)
        STATES.append({"stage": "check_insight", "dropped": list(dropped),
                       "abstain_reason": raw.get("abstain_reason") if isinstance(raw, dict) else None,
                       "ins": copy.deepcopy(ins)})
        return ins, dropped

    async def verify_spy(self, run, ins, what="каждое утверждение", title="Самопроверка"):
        # Для A1-replay: точный набор доказательств и вход проверяющей модели.
        if not any(s.get("stage") == "verify_io" for s in STATES):
            src = run.sources
            STATES.append({"stage": "verify_io",
                           "sources": {"text": dict(src.text), "unverified": sorted(src.unverified),
                                       "stale": dict(src.stale), "limited": dict(src.limited),
                                       "related": sorted(src.related)},
                           "ins": copy.deepcopy(ins)})
        return await orig_verify(self, run, ins, what, title)

    def apply_review(insight, claims, sources, raw):
        review = orig_review(insight, claims, sources, raw)
        STATES.append({"stage": "apply_review",
                       "rejected": [{"text": i.original.get("text"), "reason": i.reason}
                                    for i in review.rejected],
                       "rewritten": [{"text": i.original.get("text"), "reason": i.reason,
                                      "replacement": (i.replacement or {}).get("text")}
                                     for i in review.rewritten],
                       "has_issues": review.has_issues,
                       "abstain": getattr(review, "abstain", None)})
        return review

    agent_mod.check_insight = check_insight
    agent_mod.apply_review = apply_review
    agent_mod.Agent._verify = verify_spy
    return orig_check, orig_review


async def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--file", default="benchmark-v4.json")
    ap.add_argument("--slice", default="v4-dev")
    ap.add_argument("--cases", required=True, help="id через запятую")
    ap.add_argument("--out", required=True)
    ap.add_argument("--max-rub", type=float, default=60.0)
    ap.add_argument("--parallel", type=int, default=1)
    args = ap.parse_args()

    wanted = args.cases.split(",")
    data = json.loads((BENCH / args.file).read_text(encoding="utf-8"))
    data = development_slice(data, args.slice)
    bench = Bench(data, "offline", args.max_rub, limit=0, fresh=False,
                  parallel=args.parallel, llm_concurrency=4)
    _wrap()

    cases = {c["id"]: c for c in bench.cases("insight") if c["id"] in wanted}
    missing = [i for i in wanted if i not in cases]
    if missing:
        raise SystemExit(f"кейсов нет в срезе: {missing}")

    out = {"file": args.file, "slice": args.slice, "as_of": data["as_of"],
           "started": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "runs": []}
    for cid in wanted:
        case = cases[cid]
        del STATES[:]
        t0 = time.monotonic()
        row = await bench.guarded(lambda c: bench.run_insight(c, 0), case, PRICE["insight_p90"])
        row["seconds"] = round(time.monotonic() - t0, 1)
        row["states"] = list(STATES)
        # Фактический набор доказательств: публикация, профиль и снятые инструменты кейса.
        snap = bench.snapshot(cid)
        news = snap.case.get("news") or {}
        prof = snap.case.get("profile") or {}
        row["evidence"] = {
            "news": {"id": news.get("id"), "title": news.get("title"),
                     "text": ". ".join(x for x in (news.get("summary"), news.get("body")) if x)[:12000],
                     "published_at": news.get("published_at")},
            "profile": {"company_id": prof.get("company_id"), "text": (prof.get("text") or "")[:4000]},
            "role": snap.case.get("role"),
        }
        out["runs"].append(row)
        print(f"{cid}: status={row.get('status')} pass={row.get('pass')} "
              f"actions={len((row.get('insight') or {}).get('actions') or [])} "
              f"limitations={len((row.get('insight') or {}).get('limitations') or [])} "
              f"cost={row.get('cost_rub')}")

    out["spent_rub"] = round(bench.spent(), 3)
    path = Path(args.out)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(out, ensure_ascii=False, indent=1), encoding="utf-8")
    if bench.judge_queue:
        jq = path.with_suffix(".judge.jsonl")
        jq.write_text("".join(json.dumps(x, ensure_ascii=False) + "\n" for x in bench.judge_queue),
                      encoding="utf-8")
    print(f"→ {path} (расход {out['spent_rub']} ₽)")


if __name__ == "__main__":
    asyncio.run(main())
