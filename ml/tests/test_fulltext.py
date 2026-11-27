"""Full-text regressions at Agent/Tool API boundaries; no paid model calls."""
import asyncio
import json
import httpx
import pytest
from app import agent as mod
from app.agent import Agent, AgentError, AgentModels
from app.claims import MANUAL_NEWS_NOTE, Sources, unverified_news
from app.llm import Budget, Usage
from app.tools import Tools
from tests.test_agent import NEWS, PROFILE, REQ
from tests.test_collection import request as collection_request
from app.collection import CollectionAgent, SECTIONS, _sources, validate_request

TAIL = "Для действующих договоров новые тарифы не применяются до 31 декабря 2027 года."
FULL_NEWS = {**NEWS, "body": "Основной текст публикации. " * 350 + "\n" + TAIL,
             "content_scope": "full", "content_origin": "web", "content_status": "available",
             "content_reason": "", "content_truncated": False,
             "content_url": "https://publisher.example/article", "content_fetched_at": "2026-10-26T12:00:00Z"}
LEAD_NEWS = {**NEWS, "body": NEWS["summary"], "content_scope": "snippet", "content_origin": "rss",
             "content_status": "not_requested", "content_truncated": False}

class TailLLM:
    configured = True  # агент проверяет ключ LLM до первого вызова

    def __init__(self):
        self.prompts = {}

    async def chat_json(self, model, system, user, **kwargs):
        self.prompts[system] = user
        if system is mod.PLAN_SYSTEM:
            result = {"analytics_queries": ["тарифы"], "analytics_query": ""}
        elif system is mod.DRAFT_SYSTEM:
            result = {"headline": "Условия тарифов", "what_happened": [
                {"text": TAIL if TAIL in user else "Доступен только лид.", "kind": "fact", "sources": ["news:7"]}],
                "why_it_matters": [{"text": "Условия нужно сопоставить с договорами компании.", "kind": "model",
                                    "sources": ["news:7", "feature:profile"]}],
                "actions": [{"text": "Проверьте договоры компании.", "kind": "model", "sources": ["feature:profile"]}]}
        elif system is mod.VERIFY_SYSTEM:
            result = {"issues": [] if TAIL in user else [
                {"id": 0, "action": "remove", "problem": "нет условия в доказательствах"}]}
        elif system is mod.CHAT_SYSTEM:
            result = {"answer": (TAIL if TAIL in user else "Доступен только лид.") + " [news:7]",
                      "claims": [{"text": TAIL if TAIL in user else "Доступен только лид.",
                                  "kind": "fact", "sources": ["news:7"]}]}
        else:
            raise AssertionError(system)
        return result, Usage(model, 10, 10, 0.01)

class EmptyIndex:
    async def refresh(self, tools):
        pass
    def catalog(self):
        return []
    async def search(self, *args, **kwargs):
        return [], "keywords"

def harness(monkeypatch, *, full=FULL_NEWS, status=200, network_error=False):
    def handler(req):
        name = req.url.path.rsplit("/", 1)[-1]
        if name == "log_step":
            return httpx.Response(204)
        if name == "news_fulltext":
            if network_error:
                raise httpx.ReadTimeout("fulltext timeout", request=req)
            return httpx.Response(status, json=full)
        value = {"news": LEAD_NEWS, "company_profile": PROFILE, "relevance": {}, "related_news": None}.get(name)
        return httpx.Response(404) if value is None else httpx.Response(200, json=value)
    client = httpx.AsyncClient(transport=httpx.MockTransport(handler))
    monkeypatch.setattr(mod, "Tools", lambda access: Tools(access, client))
    llm, budget = TailLLM(), Budget(100)
    return Agent(llm, budget, EmptyIndex(), AgentModels(["p"], ["d"], ["v"], ["c"])), llm, budget

async def emit(_):
    pass

@pytest.mark.parametrize("mode", ["insight", "chat"])
def test_article_end_after_6000_chars_is_used_for_planning_draft_and_response(monkeypatch, mode):
    assert FULL_NEWS["body"].index(TAIL) > 6000
    agent, llm, _ = harness(monkeypatch)
    if mode == "insight":
        result = asyncio.run(agent.insight(REQ, emit))
        assert any(TAIL == claim["text"] for claim in result["what_happened"])
        stages = (mod.PLAN_SYSTEM, mod.DRAFT_SYSTEM, mod.VERIFY_SYSTEM)
    else:
        result = asyncio.run(agent.chat({**REQ, "question": "Какое исключение есть для действующих договоров?"}))
        assert TAIL in result["answer"]
        stages = (mod.CHAT_SYSTEM,)  # чат отвечает одним вызовом (короткий путь ML-6)
    assert all(TAIL in llm.prompts[stage] for stage in stages)

def test_sources_never_silently_drop_end_of_article():
    sources = Sources()
    sources.news(FULL_NEWS)
    assert TAIL in sources.prompt_block()

@pytest.mark.parametrize("status,network_error", [(400, False), (503, False), (200, True)])
def test_fulltext_errors_are_not_replaced_with_cached_lead(monkeypatch, status, network_error):
    agent, _, budget = harness(monkeypatch, status=status, network_error=network_error)
    with pytest.raises(AgentError, match="news_fulltext"):
        asyncio.run(agent.chat({**REQ, "question": "Что известно?"}))
    assert budget.calls == 0

def test_unsupported_backend_is_explicit_even_when_cached_body_is_nonempty(monkeypatch):
    agent, _, _ = harness(monkeypatch, status=404)
    result = asyncio.run(agent.insight(REQ, emit))
    assert any("не поддерживает" in limitation.lower() for limitation in result["limitations"])

def test_user_origin_is_unverified_even_with_full_scope():
    news = {**FULL_NEWS, "content_origin": "user"}
    assert unverified_news(news)
    sources = Sources()
    sources.news(news)
    assert "news:7" in sources.unverified and MANUAL_NEWS_NOTE in sources.prompt_block()

@pytest.mark.parametrize("scope,status,truncated", [
    ("snippet", "available", False), ("partial", "available", False), ("unknown", "available", False),
    ("full", "restricted", False), ("full", "unavailable", False), ("full", "available", True)])
def test_collection_partial_news_remains_usable_with_explicit_source_limitation(scope, status, truncated):
    req = collection_request()
    for source in req["sources"].values():
        if source.get("kind") == "news":
            source.update(content_scope="full", content_origin="web", content_status="available", content_truncated=False)
    req["sources"]["news:8"].update(content_scope=scope, content_status=status, content_truncated=truncated)
    assert validate_request(req) == "cfo"
    result = CollectionAgent._finish({section: [] for section in (*SECTIONS, "limitations")},
                                     _sources(req), req["sources"], "fake", 0)
    assert any("Спрос на топливо" in note for note in result["limitations"])

@pytest.mark.parametrize("mode", ["insight", "chat"])
@pytest.mark.parametrize("status,reason", [("restricted", "HTTP 403"), ("restricted", "robots.txt"),
                                           ("unavailable", "timeout")])
def test_restricted_or_unavailable_original_uses_actual_partial_text_with_reason(monkeypatch, mode, status, reason):
    partial = {**LEAD_NEWS, "body": "Полученная часть оригинальной публикации.",
               "content_scope": "partial", "content_status": status, "content_reason": reason}
    agent, llm, budget = harness(monkeypatch, full=partial)
    if mode == "insight":
        result = asyncio.run(agent.insight(REQ, emit))
        text = " ".join(result["limitations"])
        stage = mod.PLAN_SYSTEM
    else:
        result = asyncio.run(agent.chat({**REQ, "question": "Что известно?"}))
        text = result["answer"]
        stage = mod.CHAT_SYSTEM
    assert reason in text
    assert "не поддерживает" not in text and "Лента отдала" not in text
    assert partial["body"] in llm.prompts[stage]
    assert budget.calls > 0


def test_oversized_article_fails_explicitly_before_spending_budget(monkeypatch):
    full = {**FULL_NEWS, "body": "я" * 130_000}
    agent, _, budget = harness(monkeypatch, full=full)
    with pytest.raises(AgentError, match="контекста.*UTF-8"):
        asyncio.run(agent.chat({**REQ, "question": "Что в статье?"}))
    assert budget.calls == 0


def test_context_overflow_has_a_distinct_chat_status_and_insight_event(monkeypatch):
    from app.main import app

    full = {**FULL_NEWS, "body": "я" * 130_000}
    agent, _, budget = harness(monkeypatch, full=full)
    monkeypatch.setattr(app.state, "c", {"agent": agent}, raising=False)

    async def run():
        async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://ml") as client:
            chat = await client.post("/v1/chat", json={**REQ, "question": "Что в статье?"})
            insight = await client.post("/v1/insight", json=REQ)
            return chat, insight

    chat, insight = asyncio.run(run())
    assert chat.status_code == 413 and chat.json()["code"] == "context_exceeded"
    assert insight.status_code == 200 and "event: error" in insight.text and '"code": "context_exceeded"' in insight.text
    assert "event: insight" not in insight.text and budget.calls == 0


def test_oversized_insight_stream_has_terminal_capacity_code(monkeypatch):
    from app.main import app
    full = {**FULL_NEWS, "body": "я" * 61_000}
    agent, _, budget = harness(monkeypatch, full=full)
    monkeypatch.setattr(app.state, "c", {"agent": agent}, raising=False)

    async def request():
        async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://test") as client:
            return await client.post("/v1/insight", json=REQ)

    response = asyncio.run(request())
    assert response.status_code == 200
    events = response.text.strip().split("\n\n")
    event, data = events[-1].splitlines()
    assert event == "event: error"
    assert json.loads(data.removeprefix("data: "))["code"] == "context_exceeded"
    assert all(not e.startswith("event: insight") for e in events)
    assert budget.calls == 0


def test_fulltext_loading_keeps_real_published_section_ready_before_slow_fetch(monkeypatch):
    async def go():
        agent, _, _ = harness(monkeypatch)
        entered, release = asyncio.Event(), asyncio.Event()
        sections = []
        actual = Tools.get

        async def delayed(self, name, **kwargs):
            if name == "news_fulltext":
                entered.set()
                await release.wait()
            return await actual(self, name, **kwargs)

        monkeypatch.setattr(Tools, "get", delayed)

        async def section(data):
            sections.append(data)

        task = asyncio.create_task(agent.insight(REQ, emit, on_section=section))
        try:
            await asyncio.wait_for(entered.wait(), 1)
            assert sections[0]["claims"][0]["text"] == LEAD_NEWS["summary"]
            assert not task.done()
            release.set()
            result = await asyncio.wait_for(task, 1)
            assert result["what_happened"][0]["text"] == TAIL
        finally:
            if not task.done():
                task.cancel()
                await asyncio.gather(task, return_exceptions=True)
    asyncio.run(go())

@pytest.mark.parametrize("reason,explanation", [
    ("source_unavailable", "источник"), ("unsafe_url", "адрес"),
    ("source_fetch_not_configured", "не настроена"), ("user_unverified", "пользовател"),
    ("article_not_identified", "выделить"), ("excerpt_marker", "сокращён"),
    ("access_restricted", "огранич"), ("text_limit", "размер"),
    ("text_or_response_limit", "размер"), ("unsupported_content_type", "формат")])
def test_backend_reason_codes_have_readable_explanations(monkeypatch, reason, explanation):
    partial = {**LEAD_NEWS, "content_status": "unavailable", "content_reason": reason}
    if reason == "user_unverified":
        partial["content_origin"] = "user"
    agent, _, _ = harness(monkeypatch, full=partial)
    result = asyncio.run(agent.chat({**REQ, "question": "Что известно?"}))
    assert reason not in result["answer"]
    assert explanation in result["answer"].lower()


def test_verification_context_limit_is_not_misreported_as_model_outage(monkeypatch):
    agent, _, budget = harness(monkeypatch)
    run = mod.Run(mod.Tools(REQ["tools"]), emit)
    run.sources.add("news:7", "X" * 250_000)
    insight = {block: [] for block in mod.BLOCKS}
    insight["what_happened"] = [{"text": "Сообщение источника.", "kind": "fact", "sources": ["news:7"]}]
    with pytest.raises(AgentError, match="контекст"):
        asyncio.run(agent._verify(run, insight))
    assert budget.calls == 0
