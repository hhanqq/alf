"""Сведение разметки бенчмарка v2: два независимых прохода (A и B) → согласие (каппа Коэна) и метки кейсов.

Правила сведения (labeling/README.md):
- rank, retrieval — оценки 0/1/2: совпали → agreed, иначе pending; κ взвешенная квадратичная;
- dedup — same: совпало → agreed, иначе pending; κ обычная;
- classify — relevant совпал и (для деловых) пересекаются допустимые главные факторы и типы события → agreed
  (main_any и event_types — объединение, factors_must и countries — пересечение); κ по relevant и по главному
  фактору (первый в main_any);
- retrieval: цитата — первая из A и B, которая дословно есть во фрагменте; нет такой — pending.
Из agreed случайно выбирается доля на аудит людьми (audit: true): метка остаётся agreed, но её проверяют.

Как библиотека: kappa(), merge_*(). Как скрипт — печатает κ по файлам меток:
python -m scripts.bench_labels kappa <section> labels_a.jsonl labels_b.jsonl
"""
import json
import random
import sys
from collections import Counter
from pathlib import Path


def load_jsonl(path) -> list[dict]:
    return [json.loads(x) for x in Path(path).read_text(encoding="utf-8").splitlines() if x.strip()]


def kappa(a: list, b: list, weights: str | None = None, labels: list | None = None) -> float | None:
    """Каппа Коэна для двух разметчиков; weights="quadratic" — для порядковой шкалы (labels по порядку)."""
    if not a or len(a) != len(b):
        return None
    labels = labels or sorted(set(a) | set(b), key=str)
    k = len(labels)
    if k < 2:
        return 1.0
    idx = {x: i for i, x in enumerate(labels)}
    n = len(a)
    obs = [[0.0] * k for _ in range(k)]
    for x, y in zip(a, b):
        obs[idx[x]][idx[y]] += 1 / n
    pa = [sum(obs[i][j] for j in range(k)) for i in range(k)]
    pb = [sum(obs[i][j] for i in range(k)) for j in range(k)]

    def w(i, j):
        if weights == "quadratic":
            return (i - j) ** 2 / (k - 1) ** 2
        return 0.0 if i == j else 1.0

    do = sum(w(i, j) * obs[i][j] for i in range(k) for j in range(k))
    de = sum(w(i, j) * pa[i] * pb[j] for i in range(k) for j in range(k))
    return round(1 - do / de, 3) if de else 1.0


def pair(a_rows: list[dict], b_rows: list[dict]) -> list[tuple[dict, dict]]:
    """Пары меток A и B по item; элементы без ответа одного из проходов — в конце отчёта kappa_report."""
    bm = {r["item"]: r for r in b_rows}
    return [(r, bm[r["item"]]) for r in a_rows if r["item"] in bm]


def kappa_report(section: str, a_rows: list[dict], b_rows: list[dict]) -> dict:
    pr = pair(a_rows, b_rows)
    out = {"n": len(pr), "missing_a": len({r["item"] for r in b_rows} - {r["item"] for r in a_rows}),
           "missing_b": len({r["item"] for r in a_rows} - {r["item"] for r in b_rows})}
    if section in ("rank", "retrieval"):
        ga, gb = [int(x["grade"]) for x, _ in pr], [int(y["grade"]) for _, y in pr]
        out["kappa_w"] = kappa(ga, gb, "quadratic", [0, 1, 2])
        out["kappa"] = kappa(ga, gb, None, [0, 1, 2])
        out["agree"] = round(sum(x == y for x, y in zip(ga, gb)) / len(pr), 3) if pr else None
        out["dist_a"], out["dist_b"] = dict(Counter(ga)), dict(Counter(gb))
    elif section == "dedup":
        sa, sb = [bool(x["same"]) for x, _ in pr], [bool(y["same"]) for _, y in pr]
        out["kappa"] = kappa(sa, sb, None, [False, True])
        out["agree"] = round(sum(x == y for x, y in zip(sa, sb)) / len(pr), 3) if pr else None
        out["type_agree"] = round(sum(x["type"] == y["type"] for x, y in pr) / len(pr), 3) if pr else None
    elif section == "link":
        la, lb = [x["link"] for x, _ in pr], [y["link"] for _, y in pr]
        out["kappa_link"] = kappa(la, lb, None, LINKS)
        out["agree_link"] = round(sum(x == y for x, y in zip(la, lb)) / len(pr), 3) if pr else None
        # Связь «есть / нет» — главное для ленты: direct и conditional вместе.
        out["kappa_linked"] = kappa([x != "none" for x in la], [y != "none" for y in lb], None, [False, True])
        both = [(x, y) for x, y in pr if x["link"] != "none" and y["link"] != "none"]
        out["kappa_tone"] = kappa([x["tone"] for x, _ in both], [y["tone"] for _, y in both], None, TONES)
        out["agree_tone"] = round(sum(x["tone"] == y["tone"] for x, y in both) / len(both), 3) if both else None
        out["kappa_company_wide"] = kappa([bool(x.get("company_wide")) for x, _ in pr],
                                          [bool(y.get("company_wide")) for _, y in pr], None, [False, True])
        ga, gb = [], []
        for x, y in pr:
            for role in sorted(set(x.get("grades") or {}) & set(y.get("grades") or {})):
                ga.append(int(x["grades"][role]))
                gb.append(int(y["grades"][role]))
        out["kappa_w_grades"] = kappa(ga, gb, "quadratic", [0, 1, 2])
        out["agree_grades"] = round(sum(x == y for x, y in zip(ga, gb)) / len(ga), 3) if ga else None
        out["dist_link_a"], out["dist_link_b"] = dict(Counter(la)), dict(Counter(lb))
    elif section == "classify":
        ra, rb = [bool(x["relevant"]) for x, _ in pr], [bool(y["relevant"]) for _, y in pr]
        out["kappa_relevant"] = kappa(ra, rb, None, [False, True])
        both = [(x, y) for x, y in pr if x["relevant"] and y["relevant"] and x["main_any"] and y["main_any"]]
        out["kappa_main"] = kappa([x["main_any"][0] for x, _ in both], [y["main_any"][0] for _, y in both])
        out["main_overlap"] = round(sum(bool(set(x["main_any"]) & set(y["main_any"])) for x, y in both)
                                    / len(both), 3) if both else None
        out["event_overlap"] = round(sum(bool(set(x["event_types"]) & set(y["event_types"])) for x, y in both)
                                     / len(both), 3) if both else None
        out["agree_relevant"] = round(sum(x == y for x, y in zip(ra, rb)) / len(pr), 3) if pr else None
    return out


def norm(t: str) -> str:
    return " ".join(t.split())


def merge_grade(a: dict, b: dict) -> dict:
    if int(a["grade"]) == int(b["grade"]):
        return {"status": "agreed", "grade": int(a["grade"]), "why": a.get("why", "")}
    return {"status": "pending", "a": int(a["grade"]), "b": int(b["grade"]), "why_a": a.get("why", ""),
            "why_b": b.get("why", "")}


def merge_retrieval(a: dict, b: dict, content: str) -> dict:
    m = merge_grade(a, b)
    text = norm(content)
    quotes = [norm(q) for q in (a.get("quote") or "", b.get("quote") or "") if norm(q)]
    good = [q for q in quotes if q in text]
    if m["status"] == "agreed" and m["grade"] > 0:
        if good:
            m["quote"] = good[0]
        else:
            m = {"status": "pending", "a": int(a["grade"]), "b": int(b["grade"]), "why_a": a.get("why", ""),
                 "why_b": b.get("why", ""), "problem": "цитата не найдена во фрагменте"}
    if m["status"] == "pending":
        m["quotes"] = good
    return m


def merge_dedup(a: dict, b: dict) -> dict:
    if bool(a["same"]) == bool(b["same"]):
        return {"status": "agreed", "same": bool(a["same"]), "type": a["type"] if a["type"] == b["type"] else
                f"{a['type']}|{b['type']}", "why": a.get("why", "")}
    return {"status": "pending", "a": {"same": a["same"], "type": a["type"], "why": a.get("why", "")},
            "b": {"same": b["same"], "type": b["type"], "why": b.get("why", "")}}


LINKS = ["direct", "conditional", "none"]
TONES = ["risk", "opportunity", "mixed", "unknown"]


def merge_link(a: dict, b: dict) -> dict:
    """Метка «компания × новость» (rubric_link.md): каждое поле сводится отдельно — связь, направление,
    «важно всей компании» и оценка каждой роли. Совпало — agreed, иначе pending с обеими метками."""
    def field(x, y) -> dict:
        return {"status": "agreed", "value": x} if x == y else {"status": "pending", "a": x, "b": y}

    out = {"link": field(a["link"], b["link"]),
           "company_wide": field(bool(a.get("company_wide")), bool(b.get("company_wide"))),
           "basis": list(dict.fromkeys([*(a.get("basis") or []), *(b.get("basis") or [])])),
           "unknown": [u for u in dict.fromkeys([a.get("unknown") or "", b.get("unknown") or ""]) if u],
           "why_a": a.get("why", ""), "why_b": b.get("why", ""), "grades": {}}
    # Направление — только при связи у обоих; без связи направление не оценивается.
    if a["link"] != "none" and b["link"] != "none":
        out["tone"] = field(a["tone"], b["tone"])
    elif a["link"] == "none" and b["link"] == "none":
        out["tone"] = {"status": "agreed", "value": "unknown"}
    else:
        out["tone"] = {"status": "pending", "a": a["tone"] if a["link"] != "none" else "unknown",
                       "b": b["tone"] if b["link"] != "none" else "unknown"}
    ga, gb = a.get("grades") or {}, b.get("grades") or {}
    for role in sorted(set(ga) | set(gb)):
        out["grades"][role] = field(int(ga.get(role, 0)), int(gb.get(role, 0)))
    fields = [out["link"], out["company_wide"], out["tone"], *out["grades"].values()]
    out["status"] = "agreed" if all(f["status"] == "agreed" for f in fields) else "pending"
    return out


def merge_classify(a: dict, b: dict) -> dict:
    fields = ("relevant", "main_any", "factors_must", "event_types", "countries", "why")
    if bool(a["relevant"]) != bool(b["relevant"]):
        return {"status": "pending", "a": {k: a.get(k) for k in fields}, "b": {k: b.get(k) for k in fields}}
    if not a["relevant"]:
        return {"status": "agreed", "relevant": False, "main_any": [], "factors_must": [], "event_types": [],
                "countries": [], "why": a.get("why", "")}
    if not (set(a["main_any"]) & set(b["main_any"])) or not (set(a["event_types"]) & set(b["event_types"])):
        return {"status": "pending", "a": {k: a.get(k) for k in fields}, "b": {k: b.get(k) for k in fields}}
    main = list(dict.fromkeys([*a["main_any"], *b["main_any"]]))
    return {"status": "agreed", "relevant": True, "main_any": main,
            "factors_must": [f for f in a["factors_must"] if f in b["factors_must"]],
            "event_types": list(dict.fromkeys([*a["event_types"], *b["event_types"]])),
            "countries": [c for c in a["countries"] if c in b["countries"]], "why": a.get("why", "")}


def audit(keys: list[str], share: float, seed: int) -> set[str]:
    """Случайная доля согласованных меток на проверку людьми."""
    keys = sorted(keys)
    return set(random.Random(seed).sample(keys, round(len(keys) * share))) if keys else set()


if __name__ == "__main__":
    if len(sys.argv) == 5 and sys.argv[1] == "kappa":
        print(json.dumps(kappa_report(sys.argv[2], load_jsonl(sys.argv[3]), load_jsonl(sys.argv[4])),
                         ensure_ascii=False, indent=1))
    else:
        print(__doc__)
