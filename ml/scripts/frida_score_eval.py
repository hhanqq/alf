"""FRIDA-Decisions eval: тип score — ординальная шкала связи вместо noul.

state = профиль компании; на пару — один score-вопрос с 4 уровнями:
0 none / 1 thematic / 2 indirect / 3 direct. Модель возвращает
матожидание и распределение по уровням.

  /opt/frida/venv/bin/python eval_score.py --model /opt/frida/model --q 20
"""
import argparse, json, time
from pathlib import Path

LEVELS = [
    "none — событие не касается компании: ни прямого факта, ни проверяемого условия",
    "thematic — есть только тематическая близость (та же отрасль вообще), без связи с конкретной компанией",
    "indirect — связь возможна через рынок или фактор, но прямого факта о компании нет",
    "direct — событие прямо затрагивает компанию: факт из профиля (отрасль, регион, продукт, контрагент, валюта, масштаб) связывает её с событием",
]
INSTR = ("Для роли {role} оцени силу связи события из новости с этой компанией. "
         "Новость: {news}")

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--model", default="/opt/frida/model")
    ap.add_argument("--q", type=int, default=20)
    ap.add_argument("--limit", type=int, default=0)
    ap.add_argument("--out", default="/opt/frida/frida-score.json")
    args = ap.parse_args()

    pairs = json.loads(Path("/opt/frida/frida-pairs.json").read_text(encoding="utf-8"))
    if args.limit:
        pairs = pairs[: args.limit]

    from transformers import pipeline
    t0 = time.time()
    decide = pipeline("decision", model=args.model, trust_remote_code=True,
                      dtype="float32", device=-1)
    print(f"model loaded in {time.time()-t0:.1f}s", flush=True)

    by_co = {}
    for p in pairs:
        by_co.setdefault(p["cid"], []).append(p)

    results = {}
    done = 0
    for cid, items in by_co.items():
        state = f"Профиль компании {cid}:\n{items[0]['profile'][:4000]}"
        for i in range(0, len(items), args.q):
            chunk = items[i : i + args.q]
            questions = {f"q{j}": {"type": "score", "instructions": INSTR.format(role=p["role"],
                                                                          news=p["news"][:2500]),
                                   "criteria": LEVELS}
                         for j, p in enumerate(chunk)}
            t1 = time.time()
            try:
                ans = decide({"state": state, "questions": questions})
            except Exception as e:
                print(f"{cid} chunk@{i}: ERROR {e}", flush=True)
                continue
            dt = time.time() - t1
            for j, p in enumerate(chunk):
                r = ans.get(f"q{j}") or {}
                results[p["key"]] = {"score": r.get("score"), "probs": r.get("probabilities"),
                                     "llm_link": p["llm_link"], "secs": round(dt, 2)}
            done += len(chunk)
            print(f"{done}/{len(pairs)} {cid} {dt:.1f}s", flush=True)
            Path(args.out).write_text(json.dumps(results, ensure_ascii=False), encoding="utf-8")

    print("saved", args.out, len(results))

if __name__ == "__main__":
    main()
