"""Перенос тестов заглушки (scoring_test.go, enrich_test.go): fallback и формула должны вести себя как в Go."""

from datetime import datetime, timedelta, timezone

from app.scoring import ScoreInput, SemanticRange, score

E5 = SemanticRange(0.75, 0.90)  # шкала заглушки, на ней написаны исходные тесты
NOW = datetime.now(timezone.utc)


def fuel_trader() -> dict:
    return {
        "okved_code": "46.71.2", "okved_name": "Торговля оптовая моторным топливом", "okved_section": "G",
        "okved_division": 46, "fts_countries": ["ГРУЗИЯ", "ПОЛЬША"], "assumed_currencies": ["GEL", "EUR"],
        "recipient_sections": {"C": 0.6}, "sender_sections": {"H": 0.4},
        "exposures": [
            {"factor": "key_rate", "weight": 1, "reasons": ["есть кредиты"]},
            {"factor": "oil_fuel", "weight": 1, "reasons": ["торговля топливом"]},
            {"factor": "fx", "weight": 0.9, "reasons": ["ВЭД"]},
            {"factor": "tax_regulation", "weight": 0.3, "reasons": ["налоги"]},
        ],
    }


def test_relevant_above_irrelevant():
    f = fuel_trader()
    key_rate = ScoreInput({"factors": ["key_rate", "inflation"], "importance": 0.9}, 0.82, 1.2, NOW - timedelta(hours=2))
    gasoline = ScoreInput({"factors": ["oil_fuel", "trade_sanctions"], "okved_divisions": [46, 19],
                           "countries": ["ГРУЗИЯ"], "importance": 0.8}, 0.86, 1, NOW - timedelta(hours=3))
    wheat = ScoreInput({"factors": ["agro_food"], "okved_divisions": [1], "importance": 0.6}, 0.78, 1,
                       NOW - timedelta(hours=3))
    kr, ok_kr = score(key_rate, f, "treasurer", NOW, E5)
    gas, ok_gas = score(gasoline, f, "ceo", NOW, E5)
    _, ok_wheat = score(wheat, f, "ceo", NOW, E5)
    assert ok_kr and ok_gas and not ok_wheat
    # Внутри одной роли: у гендиректора топливного оптовика событие его рынка выше ставки. Между ролями баллы не
    # сравниваются — ролевые множители (m^1,5) поднимают ставку у казначея.
    kr_ceo, _ = score(key_rate, f, "ceo", NOW, E5)
    assert gas["score"] > kr_ceo["score"]
    assert gas["matched"][0]["factor"] == "oil_fuel"
    assert gas["matched"][0]["ref"] == "feature:exposure.oil_fuel"
    assert gas["reasons"]
    assert 0 < kr["score"] <= 1  # trust 1.2 не выводит скор за 1


def test_role_weights():
    inp = ScoreInput({"factors": ["key_rate"], "importance": 0.8}, 0.8, 0, NOW)
    treasurer, _ = score(inp, fuel_trader(), "treasurer", NOW, E5)
    accountant, _ = score(inp, fuel_trader(), "chief_accountant", NOW, E5)
    assert treasurer["score"] > accountant["score"]


def test_specialized_food_retail_does_not_match_drinks_or_tobacco_shops():
    food = ScoreInput({"markets": ["food"], "importance": 0.65}, E5.low, 1.0, NOW)
    for okved, own_market in (("47.25.1", "drinks"), ("47.26", "tobacco")):
        profile = {"okved_code": okved}
        breakdown, admitted = score(food, profile, "owner", NOW, E5)
        assert not admitted and breakdown["link"] == "none" and breakdown["components"]["sector"] == 0

        own_news = ScoreInput({"markets": [own_market], "importance": 0.65}, E5.low, 1.0, NOW)
        breakdown, admitted = score(own_news, profile, "owner", NOW, E5)
        assert admitted and breakdown["link"] == "direct" and breakdown["components"]["sector"] == 1

    for okved in ("47.11", "47.21", "47.22", "47.23", "47.24", "47.29.1"):
        breakdown, admitted = score(food, {"okved_code": okved}, "owner", NOW, E5)
        assert admitted and breakdown["link"] == "direct" and breakdown["components"]["sector"] == 1


def test_recency():
    inp = ScoreInput({"factors": ["oil_fuel"], "importance": 0.8}, 0.8, 1, NOW)
    fresh, _ = score(inp, fuel_trader(), "cfo", NOW, E5)
    inp.published_at = NOW - timedelta(hours=96)
    old, _ = score(inp, fuel_trader(), "cfo", NOW, E5)
    assert old["score"] < fresh["score"]


def test_payment_reasons():
    f = fuel_trader()
    f["fts_countries"] = []
    inp = ScoreInput({"okved_sections": ["C", "H"], "currencies": ["EUR"], "importance": 0.8}, 0.8, 1, NOW)
    b, _ = score(inp, f, "ceo", NOW, E5)
    assert b["reasons"] == [
        "затрагивает отрасль получателей ваших платежей (60% платежей)",
        "затрагивает отрасль отправителей платежей вам (40% поступлений)",
        "в публикации упомянута EUR. По странам ФТС возможны расчёты в этой валюте. Проверьте валюту и сторону ближайшего платежа",
    ]
    # Контрагенты и валюта стран ФТС — только условная связь, с названным условием (ML-2).
    assert b["link"] == "conditional"
    assert any("EUR" in u for u in b["unknowns"]) and len(b["unknowns"]) == 3


def test_profile_vectors_not_recomputed():
    """Профиль с тем же hash берётся из хранилища — как из Qdrant после рестарта; новый hash считается."""
    import asyncio
    from datetime import timedelta

    import numpy as np

    from app.dedup import DedupConfig, Deduper
    from app.ranker import Ranker
    from app.stories import StoryIndex
    from app.vectors import ProfileVectors

    class Emb:
        def __init__(self):
            self.texts = []

        async def embed(self, texts):
            self.texts += texts
            return np.ones((len(texts), 2), dtype=np.float32)

    store = ProfileVectors()
    profiles = [{"company_id": "C1", "hash": "h1", "text": "профиль", "features": {}}]
    for _ in range(2):  # два «процесса» с общим хранилищем
        emb = Emb()
        r = Ranker(emb, None, Deduper(StoryIndex(timedelta(hours=72)), None, None, [], DedupConfig()), None, store)
        asyncio.run(r._profiles(profiles))
        if _ == 0:
            assert emb.texts == ["профиль"]
    assert emb.texts == []
    emb = Emb()
    r = Ranker(emb, None, Deduper(StoryIndex(timedelta(hours=72)), None, None, [], DedupConfig()), None, store)
    asyncio.run(r._profiles([{**profiles[0], "hash": "h2", "text": "новый профиль"}]))
    assert emb.texts == ["новый профиль"]


def test_cb_decision_reaches_every_role_and_signal_is_conditional():
    """Решение ЦБ по ставке — событие для всей компании: в ленте у любой роли, у компании без кредитов связь условная.
    Сигнал ЦБ без решения — условная связь «решение ещё не принято» (рубрика связей, правило 1)."""
    no_credit = {**fuel_trader(), "exposures": [{"factor": "oil_fuel", "weight": 1, "reasons": ["торговля топливом"]}]}
    decision = ScoreInput({"factors": ["key_rate"], "event_type": "monetary_policy", "importance": 0.9}, 0.5, 1,
                          NOW - timedelta(hours=2))
    for role in ("ceo", "owner", "hr_director"):
        b, ok = score(decision, no_credit, role, NOW, E5)
        assert ok and b["link"] == "conditional" and b["unknowns"], (role, b)
    b, ok = score(decision, fuel_trader(), "ceo", NOW, E5)
    assert ok and b["link"] == "direct"
    signal = ScoreInput({"factors": ["key_rate"], "event_type": "monetary_policy", "importance": 0.5}, 0.5, 1,
                        NOW - timedelta(hours=2))
    b, _ = score(signal, fuel_trader(), "cfo", NOW, E5)
    assert b["link"] == "conditional" and any("не принято" in u for u in b["unknowns"])
