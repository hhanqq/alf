"""Связь события с компанией до роли (ML-2, разделы 7.1, 7.2 и 8 спецификации) и веса новых ролей (ML-1)."""

import re
from datetime import datetime, timezone
from pathlib import Path

import pytest

from app import scoring
from app.scoring import FTS_WEIGHT, GENERIC_WEIGHT, ROLE_WEIGHTS, ScoreInput, SemanticRange, score
from app.taxonomy import ROLE_FACTOR_WEIGHT, ROLES

SEM = SemanticRange(0.45, 0.60)
MID = 0.525  # условия раздела 8: близость — середина диапазона
NOW = datetime(2026, 10, 26, tzinfo=timezone.utc)
GO = Path(__file__).resolve().parents[2]
GO_FACTORS = {"KeyRate": "key_rate", "FX": "fx", "Inflation": "inflation", "ConsumerDemand": "consumer_demand",
              "Construction": "construction", "RealEstate": "real_estate", "OilFuel": "oil_fuel", "Metals": "metals",
              "AgroFood": "agro_food", "Energy": "energy", "Logistics": "logistics",
              "TradeSanctions": "trade_sanctions", "TaxRegulation": "tax_regulation", "LaborMarket": "labor_market",
              "BudgetGov": "budget_gov", "Finance": "finance"}


def exposure(factor, weight, *parts):
    return {"factor": factor, "weight": weight, "reasons": [r for _, r in parts], "basis": [b for b, _ in parts]}


GENERIC_TAX = ("generic", "налоги и регулирование касаются любой компании")
FTS_TAX = ("fts", "внешнеторговая связь по данным ФТС: возможны таможенные требования")


def software() -> dict:
    """Учебный профиль раздела 8: разработка ПО без продуктов и ФТС."""
    return {"okved_code": "62.01", "okved_name": "Разработка компьютерного программного обеспечения",
            "okved_section": "J", "okved_division": 62,
            "exposures": [exposure("tax_regulation", 0.3, GENERIC_TAX),
                          exposure("inflation", 0.2, ("generic", "инфляция влияет на издержки любой компании"))]}


def auto_parts() -> dict:
    return {"okved_code": "45.31.1", "okved_name": "Торговля оптовая автомобильными деталями", "okved_section": "G",
            "okved_division": 45, "exposures": [exposure("tax_regulation", 0.3, GENERIC_TAX)]}


def builder_with_fts() -> dict:
    """Как U_9250: стройка, кредиты, страны ФТС — налоговый фактор складывается из ФТС и общей причины."""
    return {"okved_code": "42.99", "okved_name": "Строительство прочих инженерных сооружений", "okved_section": "F",
            "okved_division": 42, "fts_countries": ["КИТАЙ", "ГЕРМАНИЯ"], "assumed_currencies": ["CNY", "EUR"],
            "group_sections": ["C"], "recipient_sections": {"C": 0.4},
            "exposures": [
                exposure("construction", 1.0, ("okved", "основной вид деятельности: строительство")),
                exposure("key_rate", 1.0, ("product", "есть отметка о кредитных продуктах")),
                exposure("fx", 0.9, ("fts", "страны внешней торговли по ФТС: КИТАЙ, ГЕРМАНИЯ")),
                exposure("trade_sanctions", 0.7, ("fts", "внешнеторговая связь по данным ФТС: КИТАЙ, ГЕРМАНИЯ")),
                exposure("logistics", 0.3, ("fts", "внешнеторговая связь по данным ФТС; маршрут не указан")),
                exposure("tax_regulation", 0.6, FTS_TAX, GENERIC_TAX)]}


def carrier() -> dict:
    return {"okved_code": "49.41.2", "okved_name": "Перевозка грузов автотранспортом", "okved_section": "H",
            "okved_division": 49,
            "exposures": [exposure("logistics", 1.0, ("okved", "основной вид деятельности: перевозки"))]}


def event(factors, markets=(), countries=(), currencies=(), event_type="other", importance=1.0) -> dict:
    return {"factors": list(factors), "markets": list(markets), "countries": list(countries),
            "currencies": list(currencies), "event_type": event_type, "importance": importance}


def run(e, f, role):
    return score(ScoreInput(e, MID, 1.0, NOW), f, role, NOW, SEM)


def test_section_8_narrow_tax_change():
    """Налоговое изменение рынка автомобилей: ПО у главбуха — нет связи и ниже порога (было 0,370),
    автозапчасти у гендиректора — прямая связь и в ленте."""
    narrow = event(["tax_regulation"], markets=["auto"])
    b, ok = run(narrow, software(), "chief_accountant")
    assert b["link"] == "none" and not ok and "link_basis" not in b
    b, ok = run(narrow, auto_parts(), "ceo")
    assert b["link"] == "direct" and ok


def test_fts_does_not_link_foreign_market_tax():
    """Сбой «а» правила Go: у компании со странами ФТС налоговый фактор не общий, ×3 главбуха проходил на узком
    налоге чужого рынка (U_9250: 0,64). Признак ФТС не связывает компанию с налогом на автомобили."""
    b, ok = run(event(["tax_regulation"], markets=["auto"]), builder_with_fts(), "chief_accountant")
    assert b["link"] == "none" and not ok


def test_nationwide_tax_keeps_role_multiplier():
    """Сбой «в»: общероссийский налог у главбуха компании без ФТС остаётся в ленте с множителем роли,
    а у любой другой роли — как существенное событие для всей компании."""
    nationwide = event(["tax_regulation"], event_type="tax")
    accountant, ok_a = run(nationwide, software(), "chief_accountant")
    ceo, ok_c = run(nationwide, software(), "ceo")
    assert ok_a and ok_c and accountant["link"] == ceo["link"] == "direct"
    assert accountant["score"] > ceo["score"] >= scoring.MIN_SCORE
    assert "событие касается всех компаний: налоги и регулирование" in accountant["link_basis"]
    minor, ok_m = run(event(["tax_regulation"], event_type="tax", importance=0.3), software(), "ceo")
    assert minor["link"] == "direct" and not ok_m  # несущественное — по обычному порогу


def test_foreign_tax_has_no_link():
    """Сбой «б»: налоги страны не из списка ФТС — общий фактор связи не даёт."""
    b, ok = run(event(["tax_regulation"], countries=["ТУРЦИЯ"], event_type="tax"), software(), "chief_accountant")
    assert b["link"] == "none" and not ok


def test_fts_country_is_direct():
    b, ok = run(event(["trade_sanctions"], countries=["КИТАЙ"], event_type="trade"), builder_with_fts(),
                "foreign_trade_head")
    assert b["link"] == "direct" and ok
    assert "страна внешней торговли по ФТС: КИТАЙ" in b["link_basis"]
    assert b["components"]["geo"] == 1.0


def test_fts_currency_is_conditional_with_named_condition():
    b, ok = run(event(["fx"], currencies=["EUR"], event_type="fx"), builder_with_fts(), "treasurer")
    assert b["link"] == "conditional" and ok
    assert any("если расчёты идут в EUR" in u for u in b["unknowns"])
    assert not any("с которой вы торгуете" in r or "предполагаемой валюты" in r for r in b["reasons"])


def test_domestic_trade_channel_is_conditional():
    """Перевозки внутри страны у компании, о которой известны только страны ФТС: связь условная."""
    b, _ = run(event(["logistics"], markets=["logistics"], event_type="industry"), builder_with_fts(), "logistics_head")
    assert b["link"] == "conditional" and b["unknowns"]


def test_other_country_event_has_no_fts_link():
    """Судоходство в стране не из списка ФТС: признак ФТС не считается."""
    b, ok = run(event(["trade_sanctions", "logistics"], countries=["ЙЕМЕН"], event_type="trade"),
                builder_with_fts(), "foreign_trade_head")
    assert b["link"] == "none" and not ok


def test_partial_section_counterparties_do_not_link_market_event():
    """Контрагенты и группа известны по разделу: «обрабатывающая промышленность» не связывает стройку с рынком
    автомобилей. На разметке без рынков совпадение раздела остаётся условной связью."""
    b, _ = run(event(["tax_regulation"], markets=["auto"]), builder_with_fts(), "ceo")
    assert b["link"] == "none"
    legacy = {"factors": ["consumer_demand"], "okved_sections": ["C"], "importance": 0.8}
    b, _ = run(legacy, builder_with_fts(), "ceo")
    assert b["link"] == "conditional" and any("получателями платежей" in u for u in b["unknowns"])


def test_activity_input_fuel_for_carrier():
    """Топливо — ресурс основной деятельности перевозчика (рубрика разметки, activity_input)."""
    b, ok = run(event(["oil_fuel"], markets=["fuel"], event_type="commodity_prices"), carrier(), "logistics_head")
    assert b["link"] == "direct" and ok
    assert b["matched"][0]["ref"] == "feature:okved"
    b, _ = run(event(["oil_fuel"], markets=["fuel"]), software(), "ceo")
    assert b["link"] == "none"


def test_role_multiplier_only_on_linked_factors():
    """Роль не вытягивает событие без связи: ×2 HR-директора на рынке труда работает только при основании."""
    labor = event(["labor_market"], event_type="labor")
    staff = {**software(), "exposures": [exposure("labor_market", 0.3, ("staff", "численность по ФНС: 101-250"))]}
    hr, ok = run(labor, staff, "hr_director")
    ceo, _ = run(labor, staff, "ceo")
    assert ok and hr["score"] > ceo["score"]
    b, ok = run(labor, software(), "hr_director")
    assert b["link"] == "none" and not ok


def test_old_profile_without_basis_is_subject():
    """Профиль старого формата (без basis) считается предметным, как в Go."""
    f = {"okved_code": "46.71", "exposures": [{"factor": "oil_fuel", "weight": 1, "reasons": ["топливо"]}]}
    b, _ = run(event(["oil_fuel"]), f, "cfo")
    assert b["link"] == "direct"


def test_all_roles_have_weights():
    concrete = [r for r in ROLES if r not in ("c_level", "other")]
    assert set(concrete) <= set(ROLE_WEIGHTS) and set(concrete) <= set(ROLE_FACTOR_WEIGHT)


@pytest.mark.skipif(not (GO / "internal" / "profile" / "profile.go").exists(), reason="нет исходников backend рядом")
def test_fts_and_generic_weights_match_profile_go():
    """Вклад ФТС и общих причин — как в internal/profile/profile.go: по ним скоринг делит вес фактора."""
    src = (GO / "internal" / "profile" / "profile.go").read_text(encoding="utf-8")
    found = {"fts": {}, "generic": {}}
    for name, w, basis in re.findall(r"add\(taxonomy\.(\w+), ([\d.]+), Basis(FTS|Generic),", src):
        found[basis.lower()][GO_FACTORS[name]] = float(w)
    assert found["fts"] == FTS_WEIGHT and found["generic"] == GENERIC_WEIGHT


@pytest.mark.skipif(not (GO / "internal" / "taxonomy" / "taxonomy.go").exists(), reason="нет исходников backend рядом")
def test_role_weights_match_go():
    """Множители ролей (internal/taxonomy) и веса компонент (internal/mlstub/scoring) — как в Go."""
    src = (GO / "internal" / "taxonomy" / "taxonomy.go").read_text(encoding="utf-8")
    body = src.split("var RoleFactorWeight")[1].split("\n}\n")[0]
    go = {}
    for role, inner in re.findall(r'"(\w+)":\s*\{(.*?)\}', body, re.S):
        go[role] = {GO_FACTORS[k]: float(v) for k, v in re.findall(r"(\w+): ([\d.]+)", inner)}
    assert go == ROLE_FACTOR_WEIGHT
    src = (GO / "internal" / "mlstub" / "scoring" / "scoring.go").read_text(encoding="utf-8")
    go_w = {r: tuple(float(x) for x in ws) for r, *ws in re.findall(
        r'"(\w+)":\s*\{factor: ([\d.]+), sector: ([\d.]+), geo: ([\d.]+), semantic: ([\d.]+)\}', src)}
    assert go_w == ROLE_WEIGHTS


def test_upcoming_change_keeps_window_open():
    """Учёт времени (раздел 7.1): изменение с датой вступления в силу не затухает по дате публикации, пока окно
    подготовки открыто; старый материал — затухает."""
    from datetime import timedelta
    tax = {**event(["tax_regulation"], event_type="tax"), "importance": 0.5}
    old = ScoreInput(tax, MID, 1.0, NOW - timedelta(days=10))
    plain, _ = score(old, software(), "chief_accountant", NOW, SEM)
    upcoming = ScoreInput({**tax, "effective_date": (NOW + timedelta(days=20)).date().isoformat()}, MID, 1.0,
                          NOW - timedelta(days=10))
    b, ok = score(upcoming, software(), "chief_accountant", NOW, SEM)
    assert plain["components"]["recency"] < 0.55 and b["components"]["recency"] == 0.9 and ok
    assert any("вступает в силу" in r for r in b["reasons"])
    past = ScoreInput({**tax, "effective_date": (NOW - timedelta(days=30)).date().isoformat()}, MID, 1.0,
                      NOW - timedelta(days=40))
    b, _ = score(past, software(), "chief_accountant", NOW, SEM)
    assert b["components"]["recency"] < 0.55  # окно закрыто давно — обычное затухание


def test_classifier_effective_date():
    from app.classifier import validate
    base = {"relevant": True, "event_type": "tax", "factors": ["tax_regulation"], "markets": [], "importance": 0.8}
    assert validate({**base, "effective_date": "2027-01-01"}, "m")["effective_date"] == "2027-01-01"
    assert validate({**base, "effective_date": "2027-02-30"}, "m")["effective_date"] == ""
    assert validate({**base, "effective_date": "с 1 января"}, "m")["effective_date"] == ""
    assert validate({**base, "relevant": False, "effective_date": "2027-01-01"}, "m")["effective_date"] == ""
