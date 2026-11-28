"""FRIDA-Decisions eval v2: state = профиль компании, questions = новости.

Ориентация B показала лучшее разделение none/non-none на пробе.
state кодируется заново на каждый запрос (v1 без state-cache); вопросов
на запрос --q, state общий для всех вопросов чанка (одна компания).

  /opt/frida/venv/bin/python eval.py --model /opt/frida/model --q 20
"""
import argparse, json, time
from pathlib import Path

INSTR = ("Для роли {role} связана ли эта новость с описанной компанией? "
         "Связь доказана, если факт из профиля (отрасль, регион, продукт, "
         "контрагент, валюта, масштаб) делает событие значимым для компании "
         "в этой роли. Новость: {news}")

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--model", default="/opt/frida/model")
    ap.add_argument("--q", type=int, default=20)
    ap.add_argument("--limit", type=int, default=0)
    ap.add_argument("--out", default="/opt/frida/frida-verdicts-b.json")
    args = ap.parse_args()

    pairs = json.loads(Path("/opt/frida/frida-pairs.json").read_text(encoding="utf-8"))
    if args.limit:
        pairs = pairs[: args.limit]

    from transformers import pipeline
    t0 = time.time()
    decide = pipeline("decision", model=args.model, trust_remote_code=True,
                      dtype="float32", device=-1)
    print(f"model loaded in {time.time()-t0:.1f}s", flush=True)

    # группируем по компании: state = профиль (+название), вопросы = новости с ролью
    by_co = {}
    for p in pairs:
        by_co.setdefault(p["cid"], []).append(p)

    results = {}
    done = 0
    for cid, items in by_co.items():
        prof = items[0]["profile"][:4000]
        state = f"Профиль компании {cid}:\n{prof}"
        for i in range(0, len(items), args.q):
            chunk = items[i : i + args.q]
            questions = {f"q{j}": {"type": "noul",
                                  "instructions": INSTR.format(role=p["role"],
                                                               news=p["news"][:3000])}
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
                results[p["key"]] = {"p_true": r.get("noul"), "llm_link": p["llm_link"],
                                     "secs": round(dt, 2), "n_questions": len(chunk)}
            done += len(chunk)
            print(f"{done}/{len(pairs)} {cid} q={len(chunk)} {dt:.1f}s", flush=True)
            Path(args.out).write_text(json.dumps(results, ensure_ascii=False), encoding="utf-8")

    print("saved", args.out, len(results))

if __name__ == "__main__":
    main()
