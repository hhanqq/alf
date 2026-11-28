"""Independent bank-material discussion, with no real LLM or news prerequisites."""
import asyncio

import httpx
import pytest

from app import agent as agent_mod
from app.agent import Agent, AgentError, AgentModels
from app.analytics import AnalyticsIndex
from app.llm import Budget, Usage
from app.tools import Tools
from tests.test_agent import FakeEmbedder, PROFILE, CORPUS, REQ


def material_agent(monkeypatch, doc=None):
    calls, prompts = [], []
    chunks = [dict(c) for c in CORPUS["chunks"]]
    chunks[0].update(origin="digest", kind="thesis")
    if doc:
        chunks[0].update(doc)

    def handler(req):
        name = req.url.path.rsplit("/", 1)[-1]
        calls.append(name)
        if name == "log_step":
            return httpx.Response(204)
        assert name in ("company_profile", "analytics_corpus"), "news/planner data must not be requested"
        return httpx.Response(200, json=PROFILE if name == "company_profile" else {"chunks": chunks})

    client = httpx.AsyncClient(transport=httpx.MockTransport(handler))
    monkeypatch.setattr(agent_mod, "Tools", lambda access: Tools(access, client))

    class LLM:
        configured = True

        async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None, temperature=0.0):
            prompts.append((system, user))
            return {"answer": "Датированная позиция банка требует сверки с кредитами компании.",
                    "claims": [{"text": "Ожидаем ставку 14%.", "kind": "alfa_analytics", "sources": ["chunk:1"]},
                               {"text": "Чужой материал.", "kind": "alfa_analytics", "sources": ["chunk:2"]},
                               {"text": "Нет новости.", "kind": "fact", "sources": ["news:7"]},
                               {"text": "Проверить кредиты.", "kind": "model", "sources": ["feature:products"]}],
                    "suggested_questions": ["Какие данные проверить?"]}, Usage(model, 100, 20, 0.01)

    return Agent(LLM(), Budget(100), AnalyticsIndex(FakeEmbedder()),
                 AgentModels(["p"], ["d"], ["v"], ["c"])), calls, prompts


def test_bank_material_chat_selected_only_without_news_or_insight(monkeypatch):
    agent, calls, prompts = material_agent(monkeypatch)
    # Even an incidental supplied insight/news must not seed this opt-in discussion.
    response = asyncio.run(agent.chat({**REQ, "analytics_doc_id": "keyrate", "news_id": 0,
                                       "insight": {"headline": "FAKE INSIGHT"}, "question": "Влияние на кредиты?"}))
    assert {r for c in response["claims"] for r in c["sources"]} == {"chunk:1", "feature:products"}
    assert len(prompts) == 1
    assert response["model"] == "c"
    system, user = prompts[0]
    assert "2026-09-11" in user and "chunk:1" in user and "с. 2" in user
    assert "Пересказ команды" in user and "не прямая цитата" in user
    assert "FAKE INSIGHT" not in user and "Сталь 2021" not in user
    assert "cfo" in user and PROFILE["text"] in user
    assert "analytics_corpus" in calls and "news" not in calls and "related_news" not in calls
    assert "не требуй сначала создать разбор" in system


def test_bank_material_chat_historical_date_explicit(monkeypatch):
    agent, _, prompts = material_agent(monkeypatch, {"stale": True, "published_on": "2021-09-11"})
    response = asyncio.run(agent.chat({**REQ, "analytics_doc_id": "keyrate", "news_id": 0, "question": "Что это значит?"}))
    assert "2021-09-11" in prompts[0][1] and "МАТЕРИАЛ УСТАРЕЛ" in prompts[0][1]
    assert "2021-09-11" in response["answer"] and "историческая позиция" in response["answer"]


@pytest.mark.parametrize("doc_id", ["missing", "", 1, None])
def test_bank_material_chat_unknown_or_invalid_doc_never_generates(monkeypatch, doc_id):
    agent, _, prompts = material_agent(monkeypatch)
    with pytest.raises(AgentError):
        asyncio.run(agent.chat({**REQ, "analytics_doc_id": doc_id, "question": "Влияние?"}))
    assert not prompts


def test_bank_material_chat_missing_passage_content_never_generates(monkeypatch):
    agent, _, prompts = material_agent(monkeypatch, {"content": " "})
    with pytest.raises(AgentError):
        asyncio.run(agent.chat({**REQ, "analytics_doc_id": "keyrate", "question": "Влияние?"}))
    assert not prompts


def test_bank_material_chat_preserves_ocr_origin_for_thesis_shape(monkeypatch):
    agent, _, prompts = material_agent(monkeypatch, {"origin": "ocr", "kind": "thesis"})
    asyncio.run(agent.chat({**REQ, "analytics_doc_id": "keyrate", "question": "Влияние?"}))
    assert "Извлечённый фрагмент документа банка" in prompts[0][1]
    assert "Пересказ команды по материалу банка" not in prompts[0][1]
