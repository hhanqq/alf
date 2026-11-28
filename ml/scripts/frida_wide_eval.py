"""FRIDA wide-coverage: один атомарный вопрос (sector) по ПОЛНОМУ пулу кейсов.

state = профиль компании; вопросы = новости из case.pool (все, не только топ-10).
Результат — p_sector для каждой пары; анализ: поднимает ли bonus
релевантные новости ниже топ-10 (grades в frida-pairs-full.json).

  /opt/frida/venv/bin/python eval_wide.py --model /opt/frida/model --q 20
"""
import argparse, json, time
from pathlib import Path

INSTR = ("Для роли {role}: событие из новости относится к виду деятельности "
         "или продукту компании? Новость: {news}")

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--model", default="/opt/frida/model")
    ap.add_argument("--q", type=int, default=20)
    ap.add_argument("--out", default="/opt/frida/frida-wide.json")
    args = ap.parse_args()

    pairs = json.loads(Path("/opt/frida/frida-pairs-full.json").read_text(encoding="utf-8"))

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
    total = len(pairs)
    for cid, items in by_co.items():
        state = f"Профиль компании {cid}:\n{items[0]['profile'][:4000]}"
        for i in range(0, len(items), args.q):
            chunk = items[i : i + args.q]
            questions = {f"q{j}": {"type": "noul",
                                  "instructions": INSTR.format(role=p["role"],
                                                               news=p["news"][:2500])}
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
                results[p["key"]] = {"sector": r.get("noul"), "grade": p["grade"],
                                     "llm_link": p["llm_link"]}
            done += len(chunk)
            print(f"{done}/{total} {cid} {dt:.1f}s", flush=True)
            Path(args.out).write_text(json.dumps(results, ensure_ascii=False), encoding="utf-8")

    print("saved", args.out, len(results))

if __name__ == "__main__":
    main()
