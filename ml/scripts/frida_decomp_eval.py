"""FRIDA-Decisions eval: декомпозиция link-check на атомарные noul-вопросы.

state = профиль компании; на каждую пару (новость, роль) — 3 вопроса:
  sector  — событие относится к сфере деятельности компании;
  geo     — событие локализовано в регионе/стране присутствия компании;
  mechanism — событие создаёт проверяемый эффект (цена/поставка/ставка/правило/логистика).

Комбинация вероятностей — офлайн, в анализе.

  /opt/frida/venv/bin/python eval_decomp.py --model /opt/frida/model --q 18
"""
import argparse, json, time
from pathlib import Path

QS = {
    "sector": "Для роли {role}: событие из новости относится к виду деятельности или продукту компании? Новость: {news}",
    "geo": "Для роли {role}: событие из новости локализовано в регионе или стране, где работает компания? Новость: {news}",
    "mechanism": "Для роли {role}: новость создаёт для компании проверяемый эффект — цена, поставка, ставка, правило, логистика, а не просто тематическую близость? Новость: {news}",
}

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--model", default="/opt/frida/model")
    ap.add_argument("--q", type=int, default=18, help="вопросов на запрос (3 на пару)")
    ap.add_argument("--limit", type=int, default=0)
    ap.add_argument("--out", default="/opt/frida/frida-decomp.json")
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
        # плоский список (pair_idx, qname) чанками по args.q вопросов
        flat = [(pi, qn) for pi in range(len(items)) for qn in QS]
        for i in range(0, len(flat), args.q):
            chunk = flat[i : i + args.q]
            questions = {}
            for j, (pi, qn) in enumerate(chunk):
                p = items[pi]
                questions[f"q{j}"] = {"type": "noul",
                                      "instructions": QS[qn].format(role=p["role"],
                                                                    news=p["news"][:2500])}
            t1 = time.time()
            try:
                ans = decide({"state": state, "questions": questions})
            except Exception as e:
                print(f"{cid} chunk@{i}: ERROR {e}", flush=True)
                continue
            dt = time.time() - t1
            for j, (pi, qn) in enumerate(chunk):
                r = ans.get(f"q{j}") or {}
                key = items[pi]["key"]
                results.setdefault(key, {"llm_link": items[pi]["llm_link"]})
                results[key][qn] = r.get("noul")
            done += len(chunk)
            print(f"{done}/{len(flat)} {cid} {dt:.1f}s", flush=True)
            Path(args.out).write_text(json.dumps(results, ensure_ascii=False), encoding="utf-8")

    print("saved", args.out, len(results))

if __name__ == "__main__":
    main()
