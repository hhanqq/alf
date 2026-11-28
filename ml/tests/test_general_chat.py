"""Свободный чат компании через /v1/chat, без сети и платных моделей."""
import asyncio

import httpx
import pytest

from app import agent as agent_mod
from app.agent import Agent, AgentModels
from app.analytics import AnalyticsIndex
from app.llm import Budget, Usage
from app.main import app
from app.tools import Tools
from tests.test_agent import FakeEmbedder, MARKET, NEWS, PROFILE, REQ


REQUEST = {"general": True, "user_role": "cfo", "company_id": "C1", "tools": REQ["tools"],
           "question": "Что учесть в бюджете?", "history": [{"role": "user", "content": "Учти новый филиал"}]}


@pytest.fixture
def general(monkeypatch):
    data = {"company_profile": PROFILE, "general_news": [{**NEWS, "content_scope": "snippet"}],
            "market_data": MARKET}
    calls, prompts = [], []

    def tool(req):
        assert req.headers["Authorization"] == "Bearer tok"
        name = req.url.path.rsplit("/", 1)[-1]
        if name == "log_step":
            return httpx.Response(204)
        calls.append(name)
        if name == "market_data":
            assert req.url.params["days"] == "30"
        return httpx.Response(200, json=data[name])

    tools = Tools(REQ["tools"], httpx.AsyncClient(transport=httpx.MockTransport(tool)))
    monkeypatch.setattr(agent_mod, "Tools", lambda _: tools)

    class Model:
        configured = True

        async def chat_json(self, model, system, user, **kwargs):
            prompts.append((system, user))
            if len(prompts) == 1:
                raw = {"need": {"market_indicators": ["key_rate"]}}
            else:
                raw = {"claims": [{"text": "Ставка 14%.", "kind": "fact", "sources": ["market:key_rate"]},
                                  {"text": "ЦБ сохранил ставку.", "kind": "fact", "sources": ["news:7"]},
                                  {"text": "Нет подтверждения.", "kind": "fact", "sources": ["news:999"]}]}
            return raw, Usage(model, 20, 10, 0.01)

    budget = Budget(1)
    agent = Agent(Model(), budget, AnalyticsIndex(FakeEmbedder()), AgentModels([], [], [], ["fake"]))
    monkeypatch.setattr(app.state, "c", {"agent": agent}, raising=False)

    async def post(**fields):
        async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://ml") as client:
            return await client.post("/v1/chat", json={**REQUEST, **fields})

    return post, data, calls, prompts, budget


def test_general_chat_uses_company_feed_role_history_and_checked_sources(general):
    post, _, calls, prompts, budget = general
    response = asyncio.run(post())
    assert response.status_code == 200
    result = response.json()
    assert [c["sources"] for c in result["claims"]] == [["market:key_rate"], ["news:7"]]
    assert "Нет подтверждения" not in result["answer"] and result["limitations"]
    assert calls == ["company_profile", "general_news", "market_data"]
    system, user = prompts[0]
    for text in ("финансовый директор", PROFILE["text"], REQUEST["history"][0]["content"],
                 REQUEST["question"], NEWS["title"]):
        assert text in user
    assert "по разбору новости" not in system and "Разбор:" not in user
    assert budget.calls == 2


def test_general_chat_without_available_news(general):
    post, data, _, _, _ = general
    data["general_news"] = []
    data["market_data"] = {**MARKET, "points": []}
    response = asyncio.run(post())
    assert response.status_code == 200
    assert response.json()["claims"] == [] and response.json()["answer"] == agent_mod.NO_ANSWER


def test_general_chat_without_budget(general):
    post, _, _, prompts, budget = general
    budget.exhaust()
    response = asyncio.run(post())
    assert response.status_code == 200 and not prompts
    assert response.json()["unavailable_reason"] == "budget_exhausted"
    assert "лимит" in response.json()["answer"] and "сюжет" not in response.json()["answer"]


def test_general_chat_without_model(general, monkeypatch):
    post, _, _, prompts, _ = general
    monkeypatch.setattr(app.state.c["agent"].llm, "configured", False)
    result = asyncio.run(post()).json()
    assert result["unavailable_reason"] == "model_not_configured"
    assert not result.get("model") and result["claims"] == [] and not prompts


def test_general_chat_rejects_other_company_profile(general):
    post, data, calls, prompts, _ = general
    data["company_profile"] = {**PROFILE, "company_id": "another"}
    assert asyncio.run(post()).status_code == 502
    assert calls == ["company_profile"] and not prompts


@pytest.mark.parametrize("fields", [{"company_id": ""}, {"question": " "}, {"insight": {"headline": "x"}},
                                    {"analytics_doc_id": "bank-doc"}, {"news_id": 7}])
def test_general_chat_invalid_scope(general, fields):
    post, _, calls, prompts, _ = general
    assert asyncio.run(post(**fields)).status_code == 400
    assert not calls and not prompts
