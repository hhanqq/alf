"""Ключ порядка в ленте для уже допущенной публикации."""

import struct

PRIORITY_VERSION = "role-accent-v1"
ROLE_BONUS = 0.15
ROLE_RULES = {
    "chief_accountant": ({"tax_regulation"}, {"tax", "regulation"}),
    "treasurer": ({"key_rate", "fx", "finance"}, {"monetary_policy", "fx", "markets"}),
    "cfo": ({"key_rate", "fx", "tax_regulation", "inflation", "finance"}, {"monetary_policy", "fx", "tax", "markets"}),
    "hr_director": ({"labor_market"}, {"labor"}),
    "logistics_head": ({"logistics"}, set()),
    "foreign_trade_head": ({"trade_sanctions", "fx"}, {"trade", "tariffs"}),
    "commercial_director": ({"consumer_demand"}, {"demand"}),
    "procurement_head": ({"logistics", "trade_sanctions"}, {"commodity_prices"}),
}


def priority_reasons(role: str, enrichment: dict) -> list[str]:
    factors, types = ROLE_RULES.get(role, ((), ()))
    first = (enrichment.get("factors") or [None])[0]
    event_type = enrichment.get("event_type")
    reasons = []
    if first in factors:
        reasons.append(f"role_primary_factor:{first}")
    if event_type in types:
        reasons.append(f"role_event_type:{event_type}")
    return reasons


def feed_priority(score: float, reasons: list[str], bonus: float = ROLE_BONUS) -> float:
    # Старый ORDER BY складывает score из типа PostgreSQL real с бонусом в double precision.
    stored_score = struct.unpack("=f", struct.pack("=f", score))[0]
    return stored_score + bonus if reasons else stored_score
