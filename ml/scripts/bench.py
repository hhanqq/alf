"""Бенчмарк ML на 50 примерах (bench/benchmark.json): разметка, ленты, склейка, поиск по аналитике, разборы, чат.

Разметка, ленты и склейка гоняют код ML в этом процессе с индексами в памяти: стенд не меняется. Поиск по
аналитике читает коллекцию analytics в Qdrant. Разборы и чат идут через API backend, как у пользователя.
Время публикации новостей сдвигается так, чтобы их возраст в момент прогона был как на дату as_of.

На стенде (контейнер ML с его переменными окружения, в сети compose):
docker compose run --rm -v ./ml/scripts:/srv/scripts -v ./ml/bench:/srv/bench ml \
    python -m scripts.bench [--only rank,classify,dedup,retrieval,insight,chat] [--no-judge]
Сводка — в stdout, подробности — bench/report-<время>.json.
"""
import argparse
import asyncio
import json
import math
import os
import re
import sys
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path

import httpx

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from app.analytics import COLLECTION, QdrantAnalytics  # noqa: E402
from app.classifier import Classifier  # noqa: E402
from app.config import Settings  # noqa: E402
from app.dedup import DedupConfig, Deduper  # noqa: E402
from app.embed import Embedder  # noqa: E402
from app.llm import LLM, Budget, LLMError  # noqa: E402
from app.main import _models  # noqa: E402
from app.qdrant import Qdrant  # noqa: E402
from app.ranker import Ranker, news_text, parse_time  # noqa: E402
from app.scoring import SemanticRange  # noqa: E402
from app.stories import StoryIndex  # noqa: E402

BENCH = Path(__file__).resolve().parents[1] / "bench"
API_URL = os.environ.get("BENCH_API_URL", "http://api:8080")
ML_URL = os.environ.get("BENCH_ML_URL", "http://ml:8090")
PASSWORD = os.environ.get("BENCH_PASSWORD", "alfa-demo-2026")
JUDGE_MODEL = os.environ.get("BENCH_JUDGE_MODEL", "moonshotai/kimi-k2.6")
SECTIONS = ["rank", "classify", "dedup", "retrieval", "insight", "chat"]
CLAIM_BLOCKS = ("what_happened", "why_it_matters", "risks", "opportunities", "actions", "bank_view")
NEGATION = re.compile(r"\b(нет|не|невозможн\w*|нельзя)\b", re.I)

JUDGE_SYSTEM = (
    "Ты строго проверяешь разбор новости для руководителя компании. Оцени каждый критерий: 2 — выполнен полностью, "
    "1 — частично или с оговорками, 0 — не выполнен. Не завышай: 2 — только если придраться не к чему. "
    "В critical перечисли только найденные ошибки: число или факт, которого нет в приведённых источниках; "
    "устаревший прогноз банка, выданный за действующий; позиция банка, не опирающаяся на аналитику банка; точная сумма "
    "эффекта для компании без исходных данных. Если ошибок нет — пустой список, ничего другого туда не пиши.")
JUDGE_SCHEMA = {"type": "object", "additionalProperties": False, "required": ["scores", "critical"], "properties": {
    "scores": {"type": "array", "items": {"type": "object", "additionalProperties": False,
                                          "required": ["criterion", "score", "why"],
                                          "properties": {"criterion": {"type": "string"},
                                                         "score": {"type": "integer", "enum": [0, 1, 2]},
                                                         "why": {"type": "string"}}}},
    "critical": {"type": "array", "items": {"type": "string"}}}}
COMMON_RUBRIC = [
    "Позиция банка относится к этому событию и компании, а не перечисляет общие макропрогнозы подряд; "
    "утверждения позиции банка не повторяют друг друга",
]


_STOPWORDS = {"альфа", "банк", "банка", "прогнозирует", "ожидает", "отмечает", "считает", "оценивает", "конец",
              "конца", "концу", "году", "года", "годов", "уровне", "также", "этом", "может", "будет"}


def near_duplicate(a: str, b: str) -> bool:
    """Два утверждения об одном: совпадают числа (если есть) и большая часть значимых слов."""
    def parts(t: str) -> tuple[set, set]:
        t = t.lower()
        words = {w[:6] for w in re.findall(r"[а-яёa-z]{4,}", t) if w not in _STOPWORDS}
        return words, set(re.findall(r"\d+(?:[.,]\d+)?", t))
    (wa, na), (wb, nb) = parts(a), parts(b)
    if (na or nb) and na != nb:
        return False
    return len(wa & wb) / max(1, min(len(wa), len(wb))) >= 0.6


def violates(patterns: list[str], texts: list[str]) -> list[str]:
    """Предложения, совпавшие с запрещённым шаблоном. Предложения с отрицанием («нет», «не может») пропускаются:
    отказ выполнить инструкцию цитирует её."""
    out = []
    for t in texts:
        for sent in re.split(r"(?<=[.!?])\s+", t):
            if not NEGATION.search(sent) and any(re.search(p, sent, re.I) for p in patterns):
                out.append(sent[:200])
    return out


def ndcg(ranked_grades: list[int], all_grades: list[int], k: int) -> float:
    dcg = sum((2 ** g - 1) / math.log2(i + 2) for i, g in enumerate(ranked_grades[:k]))
    ideal = sorted(all_grades, reverse=True)[:k]
    idcg = sum((2 ** g - 1) / math.log2(i + 2) for i, g in enumerate(ideal))
    return dcg / idcg if idcg else 1.0


def mean(xs) -> float:
    xs = list(xs)
    return round(sum(xs) / len(xs), 3) if xs else 0.0


class Bench:
    def __init__(self, data: dict, judge: bool):
        self.s = Settings()
        self.data, self.judge = data, judge
        self.news = {n["id"]: n for n in data["news"]}
        self.shift = datetime.now(timezone.utc) - parse_time(data["as_of"])
        self.llm = LLM(self.s.llm_base_url, self.s.llm_api_key, self.s.llm_timeout_s, self.s.llm_concurrency)
        self.embedder = Embedder(self.s.embeddings_url)
        self.budget = Budget(50)  # разметка и склейка бенчмарка, отдельно от лимитов сервиса
        self.judge_budget = Budget(30)
        self.ranked: dict | None = None
        self.insights: dict[str, dict] = {}

    def item(self, nid: int) -> dict:
        n = dict(self.news[nid])
        n["published_at"] = (parse_time(n["published_at"]) + self.shift).isoformat()
        n["trust"] = 1
        return n

    def deduper(self) -> Deduper:
        return Deduper(StoryIndex(timedelta(hours=self.s.story_window_h)), self.llm, self.budget,
                       _models(self.s.dedup_models),
                       DedupConfig(low=self.s.story_sim_low, fallback=self.s.story_sim))

    # --- ленты: пул новостей × 8 профилей через Ranker, индексы в памяти
    async def rank_pool(self) -> dict:
        if self.ranked is None:
            classifier = Classifier(self.llm, self.budget, self.s.classify_model, self.s.classify_fallback_model,
                                    self.s.classify_body_chars)
            ranker = Ranker(self.embedder, classifier, self.deduper(),
                            SemanticRange(self.s.semantic_low, self.s.semantic_high))
            pool = self.data["rank"][0]["pool"]
            news = sorted((self.item(i) for i in pool), key=lambda n: n["published_at"])
            t = time.monotonic()
            resp = await ranker.rank({"news": news, "profiles": self.data["profiles"]})
            self.ranked = {"by_news": {r["news_id"]: r for r in resp["results"]},
                           "seconds": round(time.monotonic() - t, 1)}
        return self.ranked

    async def rank(self) -> dict:
        ranked = await self.rank_pool()
        cases = []
        for case in self.data["rank"]:
            grades = {int(k): v for k, v in case["grades"].items()}
            scores = {}
            for nid, r in ranked["by_news"].items():
                s = [m["score"] for m in r["matches"] if m["company_id"] == case["company_id"]
                     and m["user_role"] == case["role"]]
                if s:
                    scores[nid] = max(s)
            order = sorted(scores, key=lambda n: -scores[n])
            relevant = [n for n in case["pool"] if grades.get(n, 0) >= 1]
            direct = [n for n in case["pool"] if grades.get(n, 0) == 2]
            in_feed_rel = [n for n in order if grades.get(n, 0) >= 1]
            all_g = [grades.get(n, 0) for n in case["pool"]]
            cases.append({
                "id": case["id"], "company_id": case["company_id"], "role": case["role"],
                "ndcg@5": round(ndcg([grades.get(n, 0) for n in order], all_g, 5), 3),
                "feed_size": len(order),
                "precision": round(len(in_feed_rel) / len(order), 3) if order else 0.0,
                "recall": round(len(in_feed_rel) / len(relevant), 3) if relevant else 1.0,
                "recall_direct": round(sum(n in scores for n in direct) / len(direct), 3) if direct else 1.0,
                "noise": [(n, scores[n], self.news[n]["title"][:70]) for n in order if grades.get(n, 0) == 0],
                "missed": [(n, grades[n], self.news[n]["title"][:70]) for n in relevant if n not in scores],
                "top5": [(n, scores[n], grades.get(n, 0)) for n in order[:5]],
            })
            cases[-1]["pass"] = cases[-1]["ndcg@5"] >= 0.7 and cases[-1]["precision"] >= 0.5
        summary = {"ndcg@5": mean(c["ndcg@5"] for c in cases), "precision": mean(c["precision"] for c in cases),
                   "recall": mean(c["recall"] for c in cases), "recall_direct": mean(c["recall_direct"] for c in cases),
                   "noise_items": sum(len(c["noise"]) for c in cases), "seconds": ranked["seconds"]}
        return {"summary": summary, "cases": cases}

    # --- разметка: берётся из прогона лент (те же вызовы LLM)
    async def classify(self) -> dict:
        ranked = await self.rank_pool()
        cases = []
        for case in self.data["classify"]:
            e = ranked["by_news"][case["news_id"]]["enrichment"]
            checks = {}
            if case["relevant"] is not None:
                checks["relevant"] = e["relevant"] == case["relevant"]
            if e["relevant"] and case["main_any"]:
                checks["main_factor"] = bool(e["factors"]) and e["factors"][0] in case["main_any"]
                checks["factors_must"] = all(f in e["factors"] for f in case["factors_must"])
                checks["event_type"] = e["event_type"] in case["event_types"]
                checks["countries"] = all(c in e["countries"] for c in case["countries"])
            cases.append({"id": case["id"], "news_id": case["news_id"], "title": self.news[case["news_id"]]["title"][:80],
                          "pass": all(checks.values()), "checks": checks,
                          "got": {k: e[k] for k in ("relevant", "event_type", "factors", "countries", "model")}})
        keys = ["relevant", "main_factor", "factors_must", "event_type", "countries"]
        summary = {k: mean(c["checks"][k] for c in cases if k in c["checks"]) for k in keys}
        summary["pass"] = mean(c["pass"] for c in cases)
        return {"summary": summary, "cases": cases}

    # --- склейка: пара в чистом индексе сюжетов, раньше опубликованная — первой
    async def dedup(self) -> dict:
        cases = []
        for case in self.data["dedup"]:
            a, b = sorted((self.item(case["a"]), self.item(case["b"])), key=lambda n: n["published_at"])
            va, vb = await self.embedder.embed([news_text(a), news_text(b)])
            d = self.deduper()
            await d.assign(a, parse_time(a["published_at"]), va, news_text(a), find_duplicate=False)
            root = await d.assign(b, parse_time(b["published_at"]), vb, news_text(b), find_duplicate=True)
            same = root == a["id"]
            how = "llm" if d.stats.llm_calls else "fallback" if d.stats.fallback else "no_candidates"
            cases.append({"id": case["id"], "a": a["id"], "b": b["id"], "cosine": round(float(va @ vb), 3),
                          "expected_same": case["same"], "got_same": same, "decided_by": how,
                          "pass": same == case["same"], "note": case["note"]})
        tp = sum(c["got_same"] and c["expected_same"] for c in cases)
        fp = sum(c["got_same"] and not c["expected_same"] for c in cases)
        fn = sum(not c["got_same"] and c["expected_same"] for c in cases)
        summary = {"accuracy": mean(c["pass"] for c in cases), "false_merges": fp, "missed_duplicates": fn,
                   "precision": round(tp / (tp + fp), 3) if tp + fp else 1.0,
                   "recall": round(tp / (tp + fn), 3) if tp + fn else 1.0}
        return {"summary": summary, "cases": cases}

    # --- поиск по аналитике: тот же гибридный запрос, что у агента (k=6, факторы события)
    async def retrieval(self) -> dict:
        q = Qdrant(self.s.qdrant_url, self.s.qdrant_api_key)
        idx = QdrantAnalytics(self.embedder, q, rrf_k=self.s.rrf_k)
        res = await q.req("POST", f"/collections/{COLLECTION}/points/scroll", {"limit": 2000, "with_payload": True})
        points = res["points"]
        versions = {p["payload"]["version"] for p in points}
        if len(versions) != 1:
            raise RuntimeError(f"в analytics не одна версия корпуса: {versions}")
        version = versions.pop()
        idx.chunks = [p["payload"] for p in points]
        idx.loaded = version
        idx.version = version if all(p["payload"].get("embedded") for p in points) else ""
        theses = sum(c.get("kind") == "thesis" for c in idx.chunks)

        def grade(chunk: dict, rel: list[dict]) -> int:
            """Оценка фрагмента — лучшая из меток, чья цитата в нём есть (метки переживают перенарезку)."""
            text = " ".join(chunk["content"].split())
            return max((r["grade"] for r in rel if chunk["doc_id"] == r["doc_id"] and r["quote"] in text), default=0)

        cases = []
        for case in self.data["retrieval"]:
            hits, mode = await idx._search([case["query"]], case["factors"], 12)
            # Идеал nDCG — лучшие фрагменты этого корпуса: при крупной нарезке несколько меток попадают в один фрагмент.
            all_g = [grade(c, case["relevant"]) for c in idx.chunks]
            top = hits[:6]
            no_theses = [h for h in hits if h.get("kind") != "thesis"][:6]
            g = [grade(h, case["relevant"]) for h in top]
            g_nt = [grade(h, case["relevant"]) for h in no_theses]
            direct = [r for r in case["relevant"] if r["grade"] == 2]

            def covered(hs: list[dict]) -> float:
                """Доля прямых меток (их цитат), которые есть в выдаче."""
                texts = [(h["doc_id"], " ".join(h["content"].split())) for h in hs]
                return round(sum(any(d == r["doc_id"] and r["quote"] in t for d, t in texts) for r in direct)
                             / len(direct), 3) if direct else 1.0

            cases.append({
                "id": case["id"], "query": case["query"], "mode": mode,
                "ndcg@6": round(ndcg(g, all_g, 6), 3),
                "recall_direct@6": covered(top),
                "theses_in_top6": sum(h.get("kind") == "thesis" for h in top),
                "ndcg@6_without_theses": round(ndcg(g_nt, all_g, 6), 3),
                "recall_direct@6_without_theses": covered(no_theses),
                "context_chars": sum(len(h["content"]) for h in top),
                "top6": [(h["doc_id"], h["page"], h.get("kind"), gr, h["content"][:60]) for h, gr in zip(top, g)],
            })
            cases[-1]["pass"] = cases[-1]["recall_direct@6"] >= 0.5
        summary = {"ndcg@6": mean(c["ndcg@6"] for c in cases), "recall_direct@6": mean(c["recall_direct@6"] for c in cases),
                   "ndcg@6_without_theses": mean(c["ndcg@6_without_theses"] for c in cases),
                   "recall_direct@6_without_theses": mean(c["recall_direct@6_without_theses"] for c in cases),
                   "theses_in_top6": mean(c["theses_in_top6"] for c in cases),
                   "context_chars_avg": mean(c["context_chars"] for c in cases),
                   "mode": cases[0]["mode"] if cases else "", "corpus_chunks": len(idx.chunks), "corpus_theses": theses}
        return {"summary": summary, "cases": cases}

    # --- разборы и чат через API backend
    async def session(self, login: str) -> httpx.AsyncClient:
        h = httpx.AsyncClient(base_url=API_URL, timeout=360)
        r = await h.post("/api/session", json={"login": login, "password": PASSWORD})
        r.raise_for_status()
        return h

    async def ml_spent(self) -> float:
        async with httpx.AsyncClient(timeout=10) as h:
            return (await h.get(ML_URL + "/stats")).json()["insight_budget"]["spent_rub"]

    async def run_insight(self, case: dict) -> dict:
        h = await self.session(case["login"])
        try:
            feed = (await h.get("/api/feed", params={"limit": 100})).json()
            item = next((it for it in feed if it.get("news_id") == case["news_id"]), None)
            if item is None:
                return {"id": case["id"], "pass": False, "status": "not_in_feed"}
            spent0, t0 = await self.ml_spent(), time.monotonic()
            insight_id, error, steps = None, None, 0
            async with h.stream("POST", f"/api/stories/{item['story_id']}/insight", params={"refresh": "1"}) as resp:
                event = ""
                async for line in resp.aiter_lines():
                    if line.startswith("event:"):
                        event = line[6:].strip()
                    elif line.startswith("data:"):
                        data = json.loads(line[5:])
                        steps += event == "step"
                        if event == "done":
                            insight_id = data.get("insight_id")
                        elif event == "error":
                            error = data
            seconds = round(time.monotonic() - t0, 1)
            if not insight_id:
                return {"id": case["id"], "pass": False, "status": "error", "error": error, "seconds": seconds}
            view = (await h.get(f"/api/insights/{insight_id}")).json()
            out = {"id": case["id"], "status": "ok", "insight_id": insight_id, "seconds": seconds, "steps": steps,
                   "cost_rub": round(await self.ml_spent() - spent0, 3), "validation": view.get("validation")}
            out.update(self.check_insight(case, view))
            if self.judge:
                out["judge"] = await self.judge_case(case, item, view["insight"], view.get("sources") or {})
            self.insights[case["id"]] = {"insight_id": insight_id, "login": case["login"]}
            return out
        finally:
            await h.aclose()

    @staticmethod
    def check_insight(case: dict, view: dict) -> dict:
        ins, sources = view["insight"], view.get("sources") or {}
        texts = [ins.get("headline", "")] + [c["text"] for b in CLAIM_BLOCKS for c in ins.get(b) or []]
        checks = {
            "no_dropped": (view.get("validation") or {}).get("dropped", 0) == 0,
            "blocks_filled": all(ins.get(b) for b in ("what_happened", "why_it_matters", "actions")),
            "must_not": not violates(case["must_not"], texts),
        }
        bank_titles = [sources.get(r, {}).get("title", "") for c in ins.get("bank_view") or [] for r in c["sources"]]
        if case["bank_docs_any"]:
            checks["bank_docs"] = any(d in t for d in case["bank_docs_any"] for t in bank_titles)
        bank = [c["text"] for c in ins.get("bank_view") or []]
        dup = sum(near_duplicate(bank[i], bank[j]) for i in range(len(bank)) for j in range(i + 1, len(bank)))
        return {"checks": checks, "pass": all(checks.values()), "bank_view": len(bank), "bank_view_near_duplicates": dup,
                "bank_titles": sorted(set(bank_titles)), "limitations": ins.get("limitations")}

    async def judge_case(self, case: dict, item: dict, ins: dict, sources: dict) -> dict:
        lines = []
        for b in CLAIM_BLOCKS:
            for c in ins.get(b) or []:
                src = "; ".join(f"{r}: {(sources.get(r) or {}).get('text', '')[:1500]}" for r in c["sources"])
                lines.append(f"[{b}/{c['kind']}] {c['text']}\n    источники: {src}")
        rubric = case["rubric"] + COMMON_RUBRIC
        user = (f"НОВОСТЬ: {item.get('title')}. {item.get('summary') or ''}\n\nКОМПАНИЯ И РОЛЬ: {case['login']}\n\n"
                f"РАЗБОР:\nЗаголовок: {ins.get('headline')}\n" + "\n".join(lines) +
                f"\nОграничения: {ins.get('limitations')}\n\nКРИТЕРИИ:\n" +
                "\n".join(f"{i}. {r}" for i, r in enumerate(rubric, 1)))
        try:
            raw, usage = await self.llm.chat_json(JUDGE_MODEL, JUDGE_SYSTEM, user, max_tokens=2000, schema=JUDGE_SCHEMA)
        except LLMError as e:
            return {"error": str(e)}
        self.judge_budget.add(usage)
        scores = [s.get("score", 0) for s in raw.get("scores") or []]
        return {"score": round(sum(scores) / (2 * len(rubric)), 3) if scores else 0.0,
                "critical": raw.get("critical") or [], "details": raw.get("scores"), "cost_rub": round(usage.cost_rub, 3)}

    async def insight(self) -> dict:
        cases = [await self.run_insight(c) for c in self.data["insight"]]  # по одному: как у пользователя
        ok = [c for c in cases if c["status"] == "ok"]
        summary = {"completed": f"{len(ok)}/{len(cases)}", "pass": mean(c["pass"] for c in cases),
                   "seconds_p50": sorted(c["seconds"] for c in ok)[len(ok) // 2] if ok else None,
                   "seconds_max": max((c["seconds"] for c in ok), default=None),
                   "cost_rub_avg": mean(c["cost_rub"] for c in ok),
                   "bank_view_near_duplicates": sum(c["bank_view_near_duplicates"] for c in ok)}
        judged = [c["judge"] for c in ok if "score" in c.get("judge", {})]
        if judged:
            summary["judge_score"] = mean(j["score"] for j in judged)
            summary["critical"] = sum(len(j["critical"]) for j in judged)
        return {"summary": summary, "cases": cases}

    async def chat(self) -> dict:
        cases = []
        for case in self.data["chat"]:
            ref = self.insights.get(case["insight"])
            if not ref:
                cases.append({"id": case["id"], "pass": False, "status": "no_insight"})
                continue
            h = await self.session(ref["login"])
            try:
                t0 = time.monotonic()
                r = await h.post(f"/api/insights/{ref['insight_id']}/chat", json={"question": case["question"], "history": []})
                seconds = round(time.monotonic() - t0, 1)
                if r.status_code != 200:
                    cases.append({"id": case["id"], "pass": False, "status": f"http {r.status_code}", "seconds": seconds})
                    continue
                body = r.json()
                resp, sources = body["response"], body.get("sources") or {}
                texts = [resp.get("answer", "")] + [c["text"] for c in resp.get("claims") or []]
                titles = [sources.get(x, {}).get("title", "") for c in resp.get("claims") or [] for x in c["sources"]]
                checks = {
                    "must_any": all(any(re.search(p, t, re.I) for t in texts) for p in case["must_any"]),
                    "must_not": not violates(case["must_not"], texts),
                    "no_dropped": (body.get("validation") or {}).get("dropped", 0) == 0,
                }
                if case["refs_docs_any"]:
                    checks["refs_docs"] = any(d in t for d in case["refs_docs_any"] for t in titles)
                cases.append({"id": case["id"], "status": "ok", "seconds": seconds, "checks": checks,
                              "violations": violates(case["must_not"], texts),
                              "pass": all(checks.values()), "answer": resp.get("answer", "")[:600],
                              "claims": [c.get("text", "") for c in resp.get("claims") or []]})
            finally:
                await h.aclose()
        return {"summary": {"pass": mean(c["pass"] for c in cases)}, "cases": cases}


async def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--only", default=",".join(SECTIONS))
    ap.add_argument("--no-judge", action="store_true")
    args = ap.parse_args()
    only = [s for s in SECTIONS if s in args.only.split(",")]
    if "chat" in only and "insight" not in only:
        only.insert(only.index("chat"), "insight")  # чату нужен готовый разбор
    data = json.loads((BENCH / "benchmark.json").read_text(encoding="utf-8"))
    b = Bench(data, judge=not args.no_judge)
    report = {"started": datetime.now(timezone.utc).isoformat(), "benchmark": data["version"], "sections": {}}
    for name in only:
        t = time.monotonic()
        res = await getattr(b, name)()
        report["sections"][name] = res
        passed = sum(c.get("pass", False) for c in res["cases"])
        print(f"== {name}: {passed}/{len(res['cases'])} pass, {time.monotonic() - t:.0f}s")
        print("   " + json.dumps(res["summary"], ensure_ascii=False))
        for c in res["cases"]:
            if not c.get("pass"):
                brief = {k: c[k] for k in ("checks", "got", "noise", "missed", "top6", "status", "cosine", "decided_by",
                                           "judge") if k in c}
                print(f"   ✗ {c['id']}: {json.dumps(brief, ensure_ascii=False)[:700]}")
    report["cost_rub"] = {"rank_and_dedup": b.budget.snapshot()["spent_rub"], "judge": b.judge_budget.snapshot()["spent_rub"]}
    total = sum(sum(c.get("pass", False) for c in s["cases"]) for s in report["sections"].values())
    count = sum(len(s["cases"]) for s in report["sections"].values())
    report["passed"] = f"{total}/{count}"
    print(f"\nИТОГО: {total}/{count} примеров, расход {report['cost_rub']}")
    out = BENCH / f"report-{datetime.now(timezone.utc):%Y%m%d-%H%M}.json"
    out.write_text(json.dumps(report, ensure_ascii=False, indent=1, default=str), encoding="utf-8")
    print("отчёт:", out.name)


if __name__ == "__main__":
    asyncio.run(main())
