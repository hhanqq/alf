"""Судья Kimi для очереди офлайн-разметки (*.judge.jsonl из a0_cases/bench --judge offline).

Для каждого элемента очереди вызывает JUDGE_MODEL (BENCH_JUDGE_MODEL, по умолчанию
moonshotai/kimi-k2.6 — другое семейство, не DeepSeek) с JUDGE_SYSTEM/JUDGE_SCHEMA из bench.py
и тем же форматом user-промпта, что judge_case. Пишет judged JSON Lines
{"item", "scores", "critical"} — их понимает scripts/bench_judge.py и --merge.

  python -m scripts.judge_queue bench/a0/a0-triage2-on.judge.jsonl --out judged.jsonl
  python -m scripts.judge_queue queue.jsonl --merge a0-triage2-on.json   # оценки + pass_final в отчёт
"""
import argparse
import asyncio
import json
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from app.config import Settings  # noqa: E402
from app.llm import LLM  # noqa: E402
from scripts.bench import JUDGE_MODEL, JUDGE_SCHEMA, JUDGE_SYSTEM  # noqa: E402

JUDGE_PASS = 0.7


def user_prompt(q: dict) -> str:
    src = "\n".join(f"{r}: {(s or {}).get('title', '')}. {(s or {}).get('text', '')[:1500]}"
                    for r, s in (q.get("sources") or {}).items())
    return (f"НОВОСТЬ: {q['news']['title']}\n\nКОМПАНИЯ: {(q.get('company') or '')[:1500]}\n"
            f"РОЛЬ: {q.get('role')}\n\nОТВЕТ:\n{json.dumps(q.get('answer'), ensure_ascii=False)[:8000]}\n\n"
            f"ИСТОЧНИКИ:\n{src}\n\nКРИТЕРИИ:\n" + "\n".join(q.get("criteria") or []))


def score_of(j: dict, n_criteria: int) -> float:
    scores = [max(0, min(2, int(s.get("score", 0)))) for s in j.get("scores") or []][:n_criteria]
    return round(sum(scores) / (2 * n_criteria), 3) if n_criteria else 0.0


async def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("queue")
    ap.add_argument("--out", default="")
    ap.add_argument("--merge", default="", help="a0-отчёт: дописать оценки и pass_final")
    ap.add_argument("--limit", type=int, default=0)
    ap.add_argument("--concurrency", type=int, default=6)
    args = ap.parse_args()

    qpath = Path(args.queue)
    queue = {q["item"]: q for q in
             (json.loads(l) for l in qpath.read_text(encoding="utf-8").splitlines() if l.strip())}
    out_path = Path(args.out) if args.out else qpath.with_suffix(".judged.jsonl")
    judged = {}
    if out_path.exists():
        judged = {j["item"]: j for j in
                  (json.loads(l) for l in out_path.read_text(encoding="utf-8").splitlines() if l.strip())
                  if not j.get("error")}
    todo = [k for k in queue if k not in judged]
    if args.limit:
        todo = todo[: args.limit]
    print(f"в очереди: {len(queue)}, оценено: {len(judged)}, к оценке: {len(todo)}")

    if todo:
        s = Settings()
        llm = LLM(s.llm_base_url, s.llm_api_key, s.llm_timeout_s, args.concurrency)
        sem = asyncio.Semaphore(args.concurrency)
        done = 0

        async def one(key):
            q = queue[key]
            async with sem:
                try:
                    raw, _ = await llm.chat_json(JUDGE_MODEL, JUDGE_SYSTEM, user_prompt(q),
                                                 max_tokens=5000, retries=2, schema=JUDGE_SCHEMA)
                except Exception as e:  # один сорвавшийся кейс не должен ронять прогон
                    return key, {"item": key, "scores": [], "critical": [], "error": str(e)[:200]}
            return key, {"item": key, "scores": raw.get("scores") or [],
                         "critical": raw.get("critical") or []}

        with out_path.open("a", encoding="utf-8") as fh:
            for fut in asyncio.as_completed([one(k) for k in todo]):
                key, j = await fut
                if j.get("error"):
                    print(f"  ! {key}: {j['error']}")
                    continue
                judged[key] = j
                fh.write(json.dumps(j, ensure_ascii=False) + "\n")
                fh.flush()
                done += 1
                if done % 10 == 0:
                    print(f"  {done}/{len(todo)}")

    if args.merge:
        mpath = Path(args.merge)
        report = json.loads(mpath.read_text(encoding="utf-8"))
        n_pass = n_final = n_crit = 0
        scores = []
        for run in report["runs"]:
            key = (run.get("judge") or {}).get("queued")
            j = judged.get(key)
            if not j:
                continue
            n = len(queue[key]["criteria"])
            sc = score_of(j, n)
            scores.append(sc)
            run["judge"] = {"queued": key, "by": f"kimi:{JUDGE_MODEL}", "score": sc,
                            "critical": j.get("critical") or [], "details": j.get("scores"),
                            "criteria": n}
            run["pass_final"] = bool(run.get("pass")) and not j.get("critical") and sc >= JUDGE_PASS
            n_pass += bool(run.get("pass"))
            n_final += bool(run.get("pass_final"))
            n_crit += len(j.get("critical") or [])
        mpath.write_text(json.dumps(report, ensure_ascii=False, indent=1), encoding="utf-8")
        print(f"кейсов с оценкой: {len(scores)}, pass={n_pass}, pass_final={n_final}, "
              f"critical={n_crit}, judge_score={sum(scores) / len(scores):.3f}" if scores else "нет оценок")
    else:
        sc = [score_of(j, len(queue[j["item"]]["criteria"])) for j in judged.values()]
        if sc:
            print(f"оценено: {len(sc)}, judge_score={sum(sc) / len(sc):.3f}")


if __name__ == "__main__":
    asyncio.run(main())
