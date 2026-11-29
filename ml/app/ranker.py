"""/v1/rank: LLM-разметка, дубли сюжетов и ранжирование пачки новостей для всех компаний и ролей."""

import asyncio
import json
import logging
import re
from datetime import datetime, timezone

import numpy as np

from .classifier import ClassifyFailed, Classifier
from .embed import Embedder
from .llm import LLMUnavailable
from .priority import PRIORITY_VERSION, feed_priority, priority_reasons
from .scoring import ScoreInput, SemanticRange, score
from .vectors import ProfileVectors
from .dedup import Deduper
from .learned import extract as learned_extract
from .taxonomy import ROLES, ROLE_ALIASES, canonical_role

log = logging.getLogger(__name__)


def parse_time(s: str) -> datetime:
    t = datetime.fromisoformat(s.replace("Z", "+00:00"))
    return t if t.tzinfo else t.replace(tzinfo=timezone.utc)


def news_text(n: dict) -> str:
    """Текст новости для эмбеддинга: исходные заголовок и лид для дублей и semantic."""
    return ". ".join(x for x in (n.get("title"), n.get("summary")) if x)


def requested_roles(req: dict) -> list[str]:
    if "roles" not in req:
        return ROLES
    roles = req["roles"]
    known = set(ROLES) | set(ROLE_ALIASES)
    if (not isinstance(roles, list) or not roles or len(roles) > len(known)
            or any(not isinstance(role, str) or role not in known for role in roles)):
        raise ValueError("roles must be a nonempty list of known backend role codes")
    if len(set(roles)) != len(roles):
        raise ValueError("roles must contain unique codes")
    return roles


_TEMPLATE_MARKER = re.compile(r"stub|mock|demo|fallback|prefilter|(^|[/:_-])rules([/:_-]|$)", re.I)


def template_enrichment(enrichment: dict) -> bool:
    return any(_TEMPLATE_MARKER.search(str(enrichment.get(key) or ""))
               for key in ("model", "prompt_version"))


class Ranker:
    def __init__(self, embedder: Embedder, classifier: Classifier, dedup: Deduper, semantic: SemanticRange,
                 profile_vectors: ProfileVectors | None = None, linkcheck=None, judgecheck=None, learned=None,
                 link_gate: bool = False):
        self.embedder, self.classifier, self.dedup, self.semantic = embedder, classifier, dedup, semantic
        self.profile_vectors = profile_vectors or ProfileVectors()
        self.linkcheck = linkcheck  # LinkChecker | None: LLM-проверка связи для топ-кандидатов ленты
        self.judgecheck = judgecheck  # JudgeChecker | None: судья релевантности роли 0/1/2
        self.learned = learned  # LearnedRanker | None: catboost admission+порядок вместо формулы
        self.link_gate = link_gate  # LINK_GATE: вердикт link-check none удаляет матч из ленты
        self.profiles: dict[str, tuple[np.ndarray, dict]] = {}  # hash → (вектор, features)
        self.texts: dict[str, str] = {}  # company_id → текст профиля (для link-check)
        self.lock = asyncio.Lock()

    async def _profiles(self, profiles: list[dict]) -> dict[str, tuple[np.ndarray, dict]]:
        """Векторы профилей: из памяти, затем из хранилища по hash; считаются только новые и изменившиеся."""
        todo = [p for p in profiles if p["hash"] not in self.profiles]
        if todo:
            stored = await self.profile_vectors.get([p["hash"] for p in todo])
            missing = [p for p in todo if p["hash"] not in stored]
            if missing:
                vecs = await self.embedder.embed([p.get("text") or "" for p in missing])
                new = {p["hash"]: (p["company_id"], v) for p, v in zip(missing, vecs)}
                await self.profile_vectors.put(new)
                stored.update({h: v for h, (_, v) in new.items()})
            for p in todo:
                f = p.get("features") or {}
                if isinstance(f, str):
                    f = json.loads(f)
                self.profiles[p["hash"]] = (stored[p["hash"]], f)
                self.texts[p["company_id"]] = p.get("text") or ""
        return {p["company_id"]: self.profiles[p["hash"]] for p in profiles}

    async def _news_vectors(self, news: list[dict]) -> list[np.ndarray]:
        """Векторы «заголовок. лид»: уже известные новости (пересчёт ленты, повтор пачки) — из индекса сюжетов."""
        stored = await self.dedup.stories.vectors([n["id"] for n in news])
        missing = [n for n in news if n["id"] not in stored]
        if missing:
            stored.update({n["id"]: v for n, v in zip(missing, await self.embedder.embed([news_text(n) for n in missing]))})
        return [stored[n["id"]] for n in news]

    async def rank(self, req: dict) -> dict:
        roles = requested_roles(req)  # validate before embeddings, deduplication or paid classification
        news = req.get("news") or []
        if not news:
            return {"results": []}
        # Cached classification may be reused only when it came from a real model.
        # Legacy rules/stub records require an explicit real reclassification, never a silent success.
        for item in news:
            cached = item.get("enrichment")
            if cached and template_enrichment(cached):
                raise LLMUnavailable("Сохранённая разметка выполнена заглушкой; требуется реальная разметка")
        # Сначала эмбеддинги — дёшево и локально. Если сервер эмбеддингов лежит, отдаём ошибку до трат на LLM:
        # backend вернёт пачку в очередь без списания попытки.
        profiles = await self._profiles(req.get("profiles") or [])
        vecs = await self._news_vectors(news)

        todo = [i for i, n in enumerate(news) if not n.get("enrichment")]
        # Неразборчивый ответ по одной новости — её ошибка (status failed), а не всей пачки. Недоступность
        # разметки (шлюз, ключ, лимит) пробрасывается: /v1/rank ответит 503, пачка вернётся в очередь.
        enriched = await asyncio.gather(*(self._classify(news[i]) for i in todo))
        enrichment = {i: e for i, e in zip(todo, enriched)}

        now = datetime.now(timezone.utc)
        results = []
        link_cands = []  # кандидаты для link-check: топ-N по (компания, роль) после цикла
        pending = []  # learned-режим: (res, company_id, role, reasons, breakdown, admitted, x)
        # Дубли — по очереди: новость пачки должна видеть уже обработанных соседей по этой же пачке.
        async with self.lock:  # индекс сюжетов общий: пачки не должны перемешиваться
            for i, n in enumerate(news):
                published = parse_time(n["published_at"])
                res = {"news_id": n["id"], "status": "ranked", "duplicate_of": 0, "matches": []}
                if n.get("enrichment"):
                    # Пересчёт ленты: сюжет уже известен backend, дубль не ищем, но новость попадает в индекс.
                    e = n["enrichment"]
                    await self.dedup.assign(n, published, vecs[i], news_text(n), find_duplicate=False)
                else:
                    e = enrichment[i]
                    if isinstance(e, ClassifyFailed):
                        res["status"], res["error"] = "failed", str(e)
                        results.append(res)
                        continue
                    if not e["relevant"]:
                        res["status"] = "irrelevant"
                        res["enrichment"] = e
                        results.append(res)
                        continue
                    res["duplicate_of"] = await self.dedup.assign(n, published, vecs[i], news_text(n), find_duplicate=True)
                    res["dedup_checked"] = True  # ответ «не дубль» окончательный: backend не склеит по заголовку
                res["enrichment"] = e
                inp = ScoreInput(e, 0.0, float(n.get("trust") or 1), published)
                reasons_by_role = {role: priority_reasons(role, e) for role in roles}
                for company_id, (pvec, features) in profiles.items():
                    inp.semantic = float(np.dot(vecs[i], pvec))
                    for role in roles:
                        if self.learned is not None:
                            role_c = canonical_role(role)
                            x, b, admitted = learned_extract(
                                e, inp.semantic, inp.trust, published, features, role_c,
                                now, self.learned.sem, self.learned.roles)
                            pending.append((res, n, company_id, role, reasons_by_role[role], b, admitted, x))
                            continue
                        b, ok = score(inp, features, canonical_role(role), now, self.semantic)
                        if ok:
                            reasons = reasons_by_role[role]
                            match = {"company_id": company_id, "user_role": role,
                                     "score": b["score"], "breakdown": b,
                                     "priority": feed_priority(b["score"], reasons),
                                     "priority_version": PRIORITY_VERSION, "priority_reasons": reasons}
                            res["matches"].append(match)
                            if self.linkcheck is not None:
                                link_cands.append({"match": match, "news": n,
                                                   "profile": self.texts.get(company_id, ""),
                                                   "role": canonical_role(role)})
                results.append(res)
        if self.learned is not None and pending:
            # Один batch-predict на все пары пачки; при сбое — откат на формулу (admitted из extract).
            try:
                ps = self.learned.predict_many([p[7] for p in pending])
            except Exception as exc:
                log.warning("learned-ranker predict failed, fallback to formula: %s", exc)
                ps = None
            for idx, (res, n, company_id, role, reasons, b, admitted, x) in enumerate(pending):
                p = ps[idx] if ps is not None else None
                ok = (p >= self.learned.min_p) if p is not None else admitted
                if not ok:
                    continue
                score_v = p if p is not None else b["score"]
                match = {"company_id": company_id, "user_role": role,
                         "score": round(score_v, 4), "learned_score": round(p, 4) if p is not None else None,
                         "breakdown": b,
                         "priority": feed_priority(score_v, reasons),
                         "priority_version": PRIORITY_VERSION, "priority_reasons": reasons}
                res["matches"].append(match)
                if self.linkcheck is not None or self.judgecheck is not None:
                    link_cands.append({"match": match, "news": n,
                                       "profile": self.texts.get(company_id, ""),
                                       "role": canonical_role(role)})
        if self.linkcheck is not None and link_cands:
            try:
                n_checked = await self.linkcheck.apply(link_cands, gate=self.link_gate)
                log.info("link-check: %d кандидатов, проверок за запрос: %d", len(link_cands), n_checked)
            except Exception as e:  # link-check не должен ронять ранжирование
                log.warning("link-check skipped: %s", e)
        if self.judgecheck is not None and link_cands:
            try:
                n_checked = await self.judgecheck.apply(link_cands)
                log.info("judge-check: %d кандидатов, проверок за запрос: %d", len(link_cands), n_checked)
            except Exception as e:  # judge-check не должен ронять ранжирование
                log.warning("judge-check skipped: %s", e)
        if self.link_gate:
            for res in results:
                res["matches"] = [m for m in res["matches"] if not m.get("_link_gate_drop")]
        return {"results": results}

    async def _classify(self, n: dict) -> dict | ClassifyFailed:
        try:
            return await self.classifier.classify(n)
        except ClassifyFailed as e:
            return e

    async def stats(self) -> dict:
        return {"profiles_cached": len(self.profiles), "stories_indexed": await self.dedup.stories.size(),
                "dedup": self.dedup.snapshot()}
