"""Скоринг новости для компании и роли — объяснимые компоненты без обучения.

Порт internal/mlstub/scoring (Go) один в один, кроме нормировки semantic: у bge-m3 другой диапазон косинуса,
границы задаются конфигом. Разложение уходит в breakdown — из него строится блок «почему вам».
"""

import math
from dataclasses import dataclass
from datetime import datetime

from .markets import MARKETS, market_matches
from .taxonomy import FACTOR_TITLE, role_weight

# Веса компонент: казначею и финдиректору важнее макрофакторы, гендиректору и собственнику — своя отрасль.
DEFAULT_WEIGHTS = (0.40, 0.25, 0.15, 0.20)
ROLE_WEIGHTS = {
    "treasurer": (0.55, 0.10, 0.15, 0.20),
    "cfo": (0.45, 0.20, 0.15, 0.20),
    "chief_accountant": (0.60, 0.10, 0.10, 0.20),
    "ceo": (0.30, 0.35, 0.15, 0.20),
    "owner": (0.30, 0.35, 0.15, 0.20),
}

MIN_SCORE = 0.22  # порог попадания в ленту
RECENCY_HALF_LIFE_H = 48.0


@dataclass
class ScoreInput:
    enrichment: dict
    semantic: float  # косинус эмбеддингов новости и профиля
    trust: float
    published_at: datetime


@dataclass
class SemanticRange:
    """Косинус ниже low — 0, выше high — 1."""
    low: float
    high: float


def clamp(x: float) -> float:
    return max(0.0, min(1.0, x))


def rnd(x: float) -> float:
    return math.floor(x * 1000 + 0.5) / 1000


def position_weight(i: int) -> float:
    return 1.0 if i == 0 else 0.7 if i == 1 else 0.4


def score(inp: ScoreInput, f: dict, role: str, now: datetime, sem: SemanticRange) -> tuple[dict, bool]:
    """Возвращает breakdown и признак попадания в ленту (есть объяснимая причина и скор выше порога)."""
    e = inp.enrichment
    matched, reasons = [], []

    exposure = {x["factor"]: x for x in f.get("exposures") or []}
    factor_sum = 0.0
    for i, factor in enumerate(e.get("factors") or []):
        x = exposure.get(factor)
        if x is None:
            continue
        # Факторы упорядочены по значимости: главный первый, упомянутые вскользь весят меньше.
        w = x["weight"] * role_weight(role, factor) * position_weight(i)
        factor_sum += w
        matched.append({
            "factor": factor,
            "title": FACTOR_TITLE.get(factor, factor),
            "weight": rnd(w),
            "reasons": x.get("reasons") or [],
            "ref": "feature:exposure." + factor,
        })
    matched.sort(key=lambda m: -m["weight"])
    factor_score = min(1.0, factor_sum / 2)

    sector_score = 0.0
    sections = e.get("okved_sections") or []
    markets = e.get("markets")
    if markets is not None:
        # Разметка с рынками (rank-v5): совпадение по группе ОКВЭД компании, без широкого совпадения по разделу —
        # оно давало 0,7 рознице одежды за новость об «АвтоВАЗе» (оба в разделе G).
        own = market_matches(f.get("okved_code", ""), markets)
        if own:
            sector_score = 1.0
            reasons.append(f"событие на рынке «{MARKETS[own[0]][0]}»: ваш вид деятельности — {f.get('okved_name', '')}")
    elif f.get("okved_division") in (e.get("okved_divisions") or []):
        sector_score = 1.0
        reasons.append("событие касается вашей отрасли: " + f.get("okved_name", ""))
    elif f.get("okved_section") in sections:
        sector_score = 0.7
        reasons.append("событие касается вашего сектора: " + f.get("okved_section_name", ""))
    if sector_score == 0:
        recipient = f.get("recipient_sections") or {}
        sender = f.get("sender_sections") or {}
        group = f.get("group_sections") or []
        # У контрагентов известен только раздел. Раздел G (торговля) есть у платежей почти любого оптовика,
        # по нему рынки внутри торговли не различить: для разметки с рынками он не считается.
        for s in sections if markets is None else [s for s in sections if s != "G"]:
            share = recipient.get(s, 0)
            if share >= 0.15:
                sector_score = max(sector_score, 0.5)
                reasons.append(f"затрагивает отрасль получателей ваших платежей ({share * 100:.0f}% платежей)")
            share = sender.get(s, 0)
            if share >= 0.15:
                sector_score = max(sector_score, 0.5)
                reasons.append(f"затрагивает отрасль отправителей платежей вам ({share * 100:.0f}% поступлений)")
            if s in group:
                sector_score = max(sector_score, 0.3)
                reasons.append("затрагивает отрасль компаний вашей группы")

    geo_score = 0.0
    fts = f.get("fts_countries") or []
    for c in e.get("countries") or []:
        if c in fts:
            geo_score = 1.0
            reasons.append("касается страны, с которой вы торгуете: " + c)
            break
    if geo_score == 0:
        assumed = f.get("assumed_currencies") or []
        for c in e.get("currencies") or []:
            if c in assumed:
                geo_score = 0.8
                reasons.append("касается предполагаемой валюты расчётов: " + c)
                break

    semantic = clamp((inp.semantic - sem.low) / (sem.high - sem.low))

    wf, ws, wg, wsem = ROLE_WEIGHTS.get(role, DEFAULT_WEIGHTS)
    base = wf * factor_score + ws * sector_score + wg * geo_score + wsem * semantic
    importance = 0.6 + 0.4 * clamp(e.get("importance") or 0)
    trust = inp.trust or 1.0
    age_h = max(0.0, (now - inp.published_at).total_seconds() / 3600)
    recency = 0.5 + 0.5 * math.pow(0.5, age_h / RECENCY_HALF_LIFE_H)  # старые важные события не исчезают совсем

    # trust бывает до 1.2: без ограничения скор выйдет за 1, и backend отбросит строку.
    total = rnd(min(1.0, base * importance * trust * recency))
    breakdown = {
        "score": total,
        "components": {
            "factor": rnd(factor_score), "sector": rnd(sector_score), "geo": rnd(geo_score),
            "semantic": rnd(semantic), "importance": rnd(importance), "trust": rnd(trust), "recency": rnd(recency),
        },
        "matched": matched,
        "reasons": reasons,
    }
    explainable = factor_score > 0 or sector_score > 0 or geo_score > 0
    return breakdown, explainable and total >= MIN_SCORE
