"""Распознавание исчерпанного бюджета шлюза и шаблоны разбора без LLM."""

import asyncio
import re
from pathlib import Path

import httpx
import pytest

from app.llm import LLM, BudgetExceeded, LLMError
from app.templates import FACTOR_TEMPLATES
from app.taxonomy import FACTORS


def _llm(status: int, text: str) -> LLM:
    client = httpx.AsyncClient(transport=httpx.MockTransport(lambda r: httpx.Response(status, text=text)))
    return LLM("http://gw/v1", "key", client=client)


def test_budget_error_detected_narrowly():
    with pytest.raises(BudgetExceeded):
        asyncio.run(_llm(400, "Budget has been exceeded! Current cost: 500.1, Max budget: 500").chat_json("m", "s", "u"))
    with pytest.raises(BudgetExceeded):
        asyncio.run(_llm(400, "ExceededTokenBudget: Current spend for token: 500.2").chat_json("m", "s", "u"))
    # Слово budget в другой ошибке — не повод блокировать разборы до конца дня.
    with pytest.raises(LLMError) as e:
        asyncio.run(_llm(400, "invalid parameter: max_budget must be a number").chat_json("m", "s", "u"))
    assert not isinstance(e.value, BudgetExceeded)


GO_TEMPLATES = Path(__file__).resolve().parents[2] / "internal" / "mlstub" / "templates.go"
GO_FACTORS = {"KeyRate": "key_rate", "FX": "fx", "Inflation": "inflation", "ConsumerDemand": "consumer_demand",
              "Construction": "construction", "RealEstate": "real_estate", "OilFuel": "oil_fuel", "Metals": "metals",
              "AgroFood": "agro_food", "Energy": "energy", "Logistics": "logistics",
              "TradeSanctions": "trade_sanctions", "TaxRegulation": "tax_regulation", "LaborMarket": "labor_market",
              "BudgetGov": "budget_gov", "Finance": "finance"}


@pytest.mark.skipif(not GO_TEMPLATES.exists(), reason="нет исходников backend рядом")
def test_templates_match_go_stub():
    """app/templates.py — копия internal/mlstub/templates.go: тексты и продукты совпадают."""
    src = GO_TEMPLATES.read_text(encoding="utf-8").replace("\r\n", "\n").split("var factorIndicators")[0]
    go = {}
    for name, body in re.findall(r"taxonomy\.(\w+): \{(.*?)\n\t\},", src, re.S):
        go[GO_FACTORS[name]] = dict(re.findall(r"(\w+):\s+\"(.*?)\",", body))
    assert go == FACTOR_TEMPLATES
    assert set(FACTOR_TEMPLATES) <= set(FACTORS)


def test_risk_needs_event_and_company_refs():
    """ML-3: риск и возможность — механизм «факт события → признак компании»: нужны обе ссылки. Пустой блок
    допустим."""
    from app.claims import Sources, check_insight
    src = Sources()
    src.add("news:7", "ЦБ сохранил ставку 14%.")
    src.add("feature:exposure.key_rate", "Есть кредиты")
    raw = {"risks": [{"text": "Только признак.", "kind": "model", "sources": ["feature:exposure.key_rate"]},
                     {"text": "Только новость.", "kind": "model", "sources": ["news:7"]},
                     {"text": "Механизм.", "kind": "model", "sources": ["news:7", "feature:exposure.key_rate"]}],
           "opportunities": []}
    ins, dropped = check_insight(raw, src)
    assert [c["text"] for c in ins["risks"]] == ["Механизм."] and ins["opportunities"] == []
    assert any("признак компании" in d for d in dropped) and any("на событие" in d for d in dropped)
