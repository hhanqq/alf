"""Агент разбора и чат с поддельными Tool API и LLM: шаги, проверка источников кодом, LLM-проверка, журнал."""

import asyncio
import json

import httpx
import numpy as np
import pytest

from app import agent as agent_mod
from app.agent import Agent, AgentError, AgentModels
from app.analytics import AnalyticsIndex
from app.llm import Budget, Usage
from app.tools import Tools

NEWS = {"ref": "news:7", "id": 7, "title": "Банк России сохранил ключевую ставку 14%", "summary": "Решение ожидаемое.",
        "body": "Совет директоров сохранил ставку 14%.", "source": "cbr-press",
        "enrichment": {"factors": ["key_rate"], "key_facts": ["Ставка 14%."]}}
PROFILE = {"ref": "feature:profile", "company_id": "C1", "text": "Оптовая торговля топливом, кредиты",
           "features": {"okved_code": "46.71", "okved_name": "Торговля топливом", "products": ["loan"],
                        "fts_countries": [], "assumed_currencies": [],
                        "exposures": [{"factor": "key_rate", "weight": 0.8, "reasons": ["есть кредиты"]}]}}
RELEVANCE = {"score": 0.4, "components": {}, "reasons": [],
             "matched": [{"factor": "key_rate", "title": "ключевая ставка", "weight": 0.8, "reasons": ["есть кредиты"],
                          "ref": "feature:exposure.key_rate"}]}
CORPUS = {"version": "v1", "chunks": [
    {"ref": "chunk:1", "doc_id": "keyrate", "doc_title": "Обзор ставки", "doc_factors": ["key_rate"],
     "published_on": "2026-09-11", "stale": False, "page": 2, "kind": "text", "content": "Ожидаем ставку 14% до конца года."},
    {"ref": "chunk:2", "doc_id": "steel", "doc_title": "Сталь 2021", "doc_factors": ["metals"],
     "published_on": "2021-04-15", "stale": True, "page": 1, "kind": "text", "content": "Цены на сталь растут."}]}
FORECASTS = [{"ref": "forecast:1", "indicator": "key_rate_eop", "period": "2026", "value": 14, "unit": "pct",
              "doc_id": "keyrate", "doc_title": "Обзор ставки", "page": 3}]
MARKET = {"ref": "market:key_rate", "indicator": "key_rate",
          "points": [{"date": "2026-09-24", "value": 14}, {"date": "2026-10-24", "value": 14}]}


def tool_api(log_steps: list):
    def handler(req: httpx.Request) -> httpx.Response:
        name = req.url.path.rsplit("/", 1)[-1]
        assert req.headers["Authorization"] == "Bearer tok"
        if name == "log_step":
            log_steps.append(json.loads(req.content))
            return httpx.Response(204)
        data = {"news": NEWS, "company_profile": PROFILE, "relevance": RELEVANCE, "analytics_corpus": CORPUS,
                "bank_forecasts": FORECASTS, "market_data": MARKET, "counterparties": []}[name]
        return httpx.Response(200, json=data)
    return httpx.AsyncClient(transport=httpx.MockTransport(handler))


class FakeEmbedder:
    async def embed(self, texts):
        return np.asarray([[1.0, 0.0] if ("ставк" in t.lower() or "Обзор" in t) else [0.6, 0.8] for t in texts],
                          dtype=np.float32)


class FakeLLM:
    configured = True

    def __init__(self):
        self.prompts = []

    async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None):
        self.prompts.append((system[:30], user))
        u = Usage(model, 1000, 200, 0.05)
        if system is agent_mod.PLAN_SYSTEM:
            return {"steps": ["прочитать", "найти позицию банка"], "analytics_queries": ["прогноз ключевой ставки"],
                    "forecast_indicators": ["key_rate_eop", "bogus"], "market_indicators": ["key_rate"],
                    "counterparties": []}, u
        if system is agent_mod.DRAFT_SYSTEM:
            return {"headline": "Ставка без изменений: долг не подешевеет",
                    "what_happened": [{"text": "ЦБ сохранил ставку 14%.", "kind": "fact", "sources": ["news:7"]},
                                      {"text": "Выдуманный факт.", "kind": "fact", "sources": ["news:999"]}],
                    "why_it_matters": [{"text": "У компании кредиты.", "kind": "model",
                                        "sources": ["feature:exposure.key_rate", "news:7"]},
                                       {"text": "Факт только с профилем.", "kind": "fact", "sources": ["feature:profile"]}],
                    "risks": [{"text": "Процентные расходы останутся высокими.", "kind": "model",
                               "sources": ["feature:exposure.key_rate"]}],
                    "opportunities": [],
                    "actions": [{"text": "Проверить долг с плавающей ставкой.", "kind": "model",
                                 "sources": ["feature:products"], "product": "loan"}],
                    "bank_view": [{"text": "Банк ждёт 14% на конец года.", "kind": "model", "sources": ["forecast:1"]},
                                  {"text": "Банк ждёт 10%.", "kind": "alfa_analytics", "sources": ["chunk:1"]}],
                    "limitations": []}, u
        if system is agent_mod.VERIFY_SYSTEM:
            n = next(int(line[1:line.index(" ")]) for line in user.splitlines() if "Банк ждёт 10%" in line)
            return {"issues": [{"id": n, "problem": "в источнике 14%", "action": "remove"}]}, u
        if system is agent_mod.CHAT_PLAN_SYSTEM:
            return {"forecast_indicators": ["key_rate_eop"], "market_indicators": ["key_rate"], "analytics_query": ""}, u
        if system is agent_mod.CHAT_SYSTEM:
            return {"answer": "Ставка 14%, банк ждёт 14% на конец года.",
                    "claims": [{"text": "Ставка 14%.", "kind": "fact", "sources": ["market:key_rate"]},
                               {"text": "Прогноз 14%.", "kind": "alfa_analytics", "sources": ["forecast:1"]},
                               {"text": "Без ссылки.", "kind": "fact", "sources": ["news:1"]}],
                    "suggested_questions": ["Что с курсом?"]}, u
        raise AssertionError(system[:40])


@pytest.fixture
def setup(monkeypatch):
    log_steps = []
    client = tool_api(log_steps)
    monkeypatch.setattr(agent_mod, "Tools", lambda access: Tools(access, client))
    llm = FakeLLM()
    budget = Budget(100)
    a = Agent(llm, budget, AnalyticsIndex(FakeEmbedder()), AgentModels(["p"], ["d"], ["v"], ["c"]))
    return a, llm, budget, log_steps


REQ = {"run_id": 1, "company_id": "C1", "user_role": "cfo", "story_id": 1, "news_id": 7,
       "tools": {"base_url": "http://api/internal/tools", "token": "tok"}}


def test_index_keywords_until_built(setup, monkeypatch):
    from app import analytics
    monkeypatch.setattr(analytics, "WAIT_FOR_INDEX_S", 0.01)
    a, _, _, _ = setup

    class Slow(FakeEmbedder):
        async def embed(self, texts):
            await asyncio.sleep(0.5)
            return await super().embed(texts)

    async def go():
        idx = AnalyticsIndex(Slow())
        tools = agent_mod.Tools(REQ["tools"])
        first, mode1 = await idx.search(tools, ["прогноз ключевой ставки"], ["key_rate"])
        await idx.build
        second, mode2 = await idx.search(tools, ["прогноз ключевой ставки"], ["key_rate"])
        return first, mode1, second, mode2

    first, mode1, second, mode2 = asyncio.run(go())
    assert mode1 == "keywords" and first and first[0]["ref"] == "chunk:1"
    assert mode2 == "vector" and second[0]["ref"] == "chunk:1"


def test_insight(setup):
    a, llm, budget, log_steps = setup
    steps = []

    async def emit(s):
        steps.append(s)

    ins = asyncio.run(a.insight(REQ, emit))
    assert [c["text"] for c in ins["what_happened"]] == ["ЦБ сохранил ставку 14%."]  # news:999 отброшен
    # fact только со ссылкой на профиль — по сути вывод о компании: становится model, а не теряется.
    assert [(c["text"], c["kind"]) for c in ins["why_it_matters"]] == [("У компании кредиты.", "model"),
                                                                       ("Факт только с профилем.", "model")]
    assert ins["actions"][0]["product"] == "loan"
    # bank_view: model принудительно стал alfa_analytics (ссылка forecast:), выдуманные 10% удалены проверкой.
    assert ins["bank_view"] == [{"text": "Банк ждёт 14% на конец года.", "kind": "alfa_analytics",
                                 "sources": ["forecast:1"]}]
    assert ins["model"] == "d" and ins["prompt_version"] == "insight-v1" and 0 < ins["confidence"] <= 0.95
    kinds = [s["kind"] for s in steps]
    assert kinds[0] == "tool" and {"plan", "search", "llm", "check"} <= set(kinds)
    assert [s["seq"] for s in steps] == list(range(1, len(steps) + 1))
    assert all(s["kind"] != "tool" for s in log_steps)  # инструменты журналирует backend
    assert any(s.get("cost_rub") for s in log_steps)
    assert budget.calls == 3  # план, черновик, проверка
    draft_user = next(u for s, u in llm.prompts if s == agent_mod.DRAFT_SYSTEM[:30])
    assert "[chunk:1]" in draft_user and "[forecast:1]" in draft_user and "[market:key_rate]" in draft_user


def test_insight_budget_exhausted(setup):
    a, _, budget, _ = setup
    budget.exhaust()

    async def emit(s):
        pass

    with pytest.raises(AgentError):
        asyncio.run(a.insight(REQ, emit))


def test_chat(setup):
    a, _, _, _ = setup
    req = {**REQ, "question": "Какой прогноз ставки?", "history": [],
           "insight": {"headline": "x", "what_happened": [{"text": "ЦБ сохранил ставку.", "kind": "fact",
                                                           "sources": ["news:7"]}]}}
    resp = asyncio.run(a.chat(req))
    assert resp["answer"].startswith("Ставка 14%")
    assert [c["sources"] for c in resp["claims"]] == [["market:key_rate"], ["forecast:1"]]
    assert resp["suggested_questions"] == ["Что с курсом?"]
