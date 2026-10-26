"""Оценки офлайн-судьи → отчёт бенчмарка.

Прогон бенчмарка с --judge offline пишет bench/judge-queue-<время>.jsonl: по строке на ответ разбора или чата —
новость, профиль и роль, ответ, тексты источников, критерии. Оценки ставит слепой разметчик по
labeling/rubric_judge.md и сохраняет JSON Lines {"item", "scores": [{"criterion", "score", "why"}], "critical"}.

python -m scripts.bench_judge report-<время>.json judged.jsonl [--by "offline:<кто судил>"]
python -m scripts.bench_judge requeue report-<время>.json   # пересобрать очередь с текущим видом источников

Скрипт дописывает оценки в кейсы отчёта (judge: score, critical, details), считает judge_score и critical по
разделам и по повторам и сохраняет отчёт на месте. Оценка кейса — сумма баллов / (2 × число критериев очереди).

Два «пройдено»: pass — проверки кодом (формальные, сразу после прогона), pass_final — проверки кодом, у судьи нет
критических ошибок и оценка не ниже JUDGE_PASS. Смысл (выдумки, старые прогнозы, честный отказ) — только в pass_final.
"""
import argparse
import json
import statistics
import sys
from pathlib import Path

BENCH = Path(__file__).resolve().parents[1] / "bench"
JUDGE_PASS = 0.7  # большинство критериев выполнено полностью, а не частично


def load_jsonl(path: Path) -> list[dict]:
    return [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines() if line.strip()]


def requeue(report_path: Path, bench_file: str) -> None:
    """Пересобирает очередь судьи из отчёта с текущим представлением источников (scripts/bench_tools.py) —
    без нового прогона системы: ответы берутся из очереди, источники — из снимков бенчмарка."""
    from scripts.bench_tools import CLAIM_BLOCKS, Snapshot
    report = json.loads(report_path.read_text(encoding="utf-8"))
    data = json.loads((BENCH / bench_file).read_text(encoding="utf-8"))
    ts = data["tool_snapshots"]
    shared = {**ts, "as_of": data["as_of"], "news_by_id": {str(n["id"]): n for n in data["news"]},
              "chunk_by_ref": {c["ref"]: c for c in ts["corpus"]},
              "forecast_by_ref": {f["ref"]: f for f in ts["forecasts"]}}
    qpath = BENCH / report["judge"]["queue"]
    queue = {q["item"]: q for q in load_jsonl(qpath)}
    chat_insight = {c["id"]: c.get("snapshot") or c["insight"] for c in data["chat"]}  # v3: готовый разбор кейса
    for run in report["runs"]:
        for name in ("insight", "chat"):
            for c in run["sections"].get(name, {}).get("cases", []):
                key = (c.get("judge") or {}).get("queued")
                if not key or key not in queue:
                    continue
                snap = Snapshot(ts["cases"][c["id"] if name == "insight" else chat_insight[c["id"]]], shared)
                ans = queue[key]["answer"]
                refs = sorted({r for b in (*CLAIM_BLOCKS, "claims") for cl in ans.get(b) or [] for r in cl["sources"]})
                src = {}
                for r in refs:
                    s = snap.resolve(r)
                    if s:
                        src[r] = {k: s[k] for k in ("kind", "title", "date", "text") if k in s}
                        src[r]["text"] = src[r]["text"][:12000]
                queue[key]["sources"] = src
    qpath.write_text("".join(json.dumps(q, ensure_ascii=False) + "\n" for q in queue.values()), encoding="utf-8")
    print(f"очередь пересобрана: {qpath.name}, {len(queue)} кейсов")


def main() -> None:
    if len(sys.argv) > 2 and sys.argv[1] == "requeue":
        rp = Path(sys.argv[2]) if Path(sys.argv[2]).exists() else BENCH / sys.argv[2]
        requeue(rp, sys.argv[3] if len(sys.argv) > 3 else "benchmark-v2.json")
        return
    ap = argparse.ArgumentParser()
    ap.add_argument("report")
    ap.add_argument("judged", nargs="+", help="файлы оценок JSON Lines")
    ap.add_argument("--by", default="offline:ai-subagent", help="кто судил — пишется в отчёт")
    args = ap.parse_args()
    rp = Path(args.report) if Path(args.report).exists() else BENCH / args.report
    report = json.loads(rp.read_text(encoding="utf-8"))
    queue = {q["item"]: q for q in load_jsonl(BENCH / report["judge"]["queue"])}
    judged = {}
    for f in args.judged:
        p = Path(f) if Path(f).exists() else BENCH / f
        for j in load_jsonl(p):
            judged[j["item"]] = j

    missing, used = [], 0
    for run in report["runs"]:
        for name in ("insight", "chat"):
            sec = run["sections"].get(name)
            if not sec:
                continue
            for c in sec["cases"]:
                key = (c.get("judge") or {}).get("queued")
                if not key:
                    continue
                j = judged.get(key)
                if not j:
                    missing.append(key)
                    continue
                n = len(queue[key]["criteria"])
                scores = [max(0, min(2, int(s.get("score", 0)))) for s in j.get("scores") or []][:n]
                c["judge"] = {"queued": key, "by": args.by, "score": round(sum(scores) / (2 * n), 3) if n else 0.0,
                              "critical": j.get("critical") or [], "details": j.get("scores"), "criteria": n,
                              "scored": len(scores)}
                c["pass_final"] = bool(c.get("pass")) and not c["judge"]["critical"] and \
                    c["judge"]["score"] >= JUDGE_PASS
                used += 1
            ok = [c for c in sec["cases"] if "score" in (c.get("judge") or {})]
            if ok:
                sec["summary"]["judge_score"] = round(statistics.mean(c["judge"]["score"] for c in ok), 3)
                sec["summary"]["critical"] = sum(len(c["judge"]["critical"]) for c in ok)
                sec["summary"]["judged"] = len(ok)
                # Кейс без ответа (ошибка, бюджет) — не пройден и в итоговой строке.
                sec["summary"]["pass_final"] = round(statistics.mean(bool(c.get("pass_final"))
                                                                     for c in sec["cases"]), 3)
    for name in ("insight", "chat"):
        vals = [r["sections"][name]["summary"].get("judge_score") for r in report["runs"] if name in r["sections"]]
        vals = [v for v in vals if v is not None]
        crit = [r["sections"][name]["summary"].get("critical") for r in report["runs"] if name in r["sections"]]
        crit = [v for v in crit if v is not None]
        if vals and name in report.get("summary", {}):
            report["summary"][name]["judge_score"] = {
                "mean": round(statistics.mean(vals), 3), "min": min(vals), "max": max(vals),
                "sd": round(statistics.pstdev(vals), 3) if len(vals) > 1 else 0.0}
            report["summary"][name]["critical"] = {"mean": round(statistics.mean(crit), 2), "min": min(crit),
                                                   "max": max(crit)}
            fin = [r["sections"][name]["summary"].get("pass_final") for r in report["runs"] if name in r["sections"]]
            fin = [v for v in fin if v is not None]
            if fin:
                report["summary"][name]["pass_final"] = {"mean": round(statistics.mean(fin), 3), "min": min(fin),
                                                         "max": max(fin)}
    # Группы согласованности ролей (v3, ML-4): оценка группы — критерии S1–S3 по всем ответам группы сразу.
    for run in report["runs"]:
        sec = run["sections"].get("insight") or {}
        groups = sec.get("groups") or []
        for g in groups:
            key = (g.get("judge") or {}).get("queued")
            j = judged.get(key) if key else None
            if key and not j:
                missing.append(key)
            if not j:
                continue
            n = len(queue[key]["criteria"])
            scores = [max(0, min(2, int(x.get("score", 0)))) for x in j.get("scores") or []][:n]
            g["judge"] = {"queued": key, "by": args.by, "score": round(sum(scores) / (2 * n), 3) if n else 0.0,
                          "critical": j.get("critical") or [], "details": j.get("scores")}
            used += 1
        ok = [g for g in groups if "score" in (g.get("judge") or {})]
        if ok and "consistency" in sec.get("summary", {}):
            sec["summary"]["consistency"]["judge_score"] = round(statistics.mean(g["judge"]["score"] for g in ok), 3)
    report["judge"].update({"by": args.by, "judged": used, "missing": missing})
    rp.write_text(json.dumps(report, ensure_ascii=False, indent=1, default=str), encoding="utf-8")
    print(f"оценки: {used} кейсов, без оценки: {len(missing)}; отчёт обновлён: {rp.name}")
    for name in ("insight", "chat"):
        s = report.get("summary", {}).get(name, {})
        if "judge_score" in s:
            print(f"  {name}: judge_score {s['judge_score']}, critical {s['critical']}, "
                  f"pass_final {s.get('pass_final')}")


if __name__ == "__main__":
    main()
