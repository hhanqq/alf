"""Агент разбора и чат с поддельными Tool API и LLM: шаги, проверка источников кодом, LLM-проверка, журнал."""

import asyncio
import json

import httpx
import numpy as np
import pytest

from app import agent as agent_mod
from app.agent import Agent, AgentError, AgentModels
from app.analytics import AnalyticsIndex
from app.claims import MANUAL_NEWS_NOTE, RELATED_NEWS_NOTE, Sources, check_claim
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


def tool_api(log_steps: list, *, related=None, news=None):
    def handler(req: httpx.Request) -> httpx.Response:
        name = req.url.path.rsplit("/", 1)[-1]
        assert req.headers["Authorization"] == "Bearer tok"
        if name == "log_step":
            log_steps.append(json.loads(req.content))
            return httpx.Response(204)
        if name == "news_fulltext":
            return httpx.Response(404)
        if name == "related_news":
            return httpx.Response(404) if related is None else httpx.Response(200, json=related)
        data = {"news": news or NEWS, "company_profile": PROFILE, "relevance": RELEVANCE, "analytics_corpus": CORPUS,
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
            return {"mechanism": "Ставка определяет стоимость кредитов компании.",
                    "steps": ["прочитать", "найти позицию банка"], "analytics_queries": ["прогноз ключевой ставки"],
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
        if system is agent_mod.SELECT_SYSTEM:
            # Раунд 1: обзор ставки подходит, но мало — уточнить поиск по стали; раунд 2: сталь не о событии.
            if "РАУНД 1" in user:
                assert "1. «Обзор ставки», 2026-09-11, с. 2, текст: Ожидаем ставку 14%" in user
                return {"keep": [1], "decision": "refine", "reason": "нужна ещё отраслевая аналитика",
                        "queries": ["цены на сталь"], "docs": ["steel", "unknown"], "words": ["сталь"]}, u
            assert "1. «Сталь 2021»" in user
            return {"keep": [], "decision": "none", "reason": "о стали 2021 года, не о ставке"}, u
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


def test_insight(setup, monkeypatch):
    monkeypatch.setattr(agent_mod, "SEARCH_CANDIDATES", 1)  # по одному кандидату на раунд — виден цикл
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
    assert ins["model"] == "d" and ins["prompt_version"] == agent_mod.PROMPT_VERSION and 0 < ins["confidence"] <= 0.95
    kinds = [s["kind"] for s in steps]
    assert kinds[0] == "tool" and {"plan", "search", "check"} <= set(kinds)
    assert [s["seq"] for s in steps] == list(range(1, len(steps) + 1))
    # Прогресс для пользователя — действия и результат, без моделей, токенов, скора и кодов показателей.
    progress = "\n".join(f"{s['title']}: {s['detail']}" for s in steps)
    assert "токен" not in progress and "скор" not in progress and "key_rate" not in progress
    # Перед долгими операциями — текущая операция: фронт показывает заголовок последнего шага.
    titles = [s["title"] for s in steps]
    assert titles.index("Пишу разбор") < titles.index("Написал разбор")         < titles.index("Сверяю каждое утверждение с источником") < titles.index("Сверил каждое утверждение с источником")
    assert titles.index("Составляю план") < titles.index("Составил план")         < titles.index("Ищу позицию Альфа-Банка в его аналитике")
    assert "Почему это важно для вас: чувствительность к факторам: ключевая ставка" in progress
    assert "Составил план: соберу позицию Альфа-Банка из его аналитики, " \
           "прогнозы банка (ключевая ставка на конец года), данные ЦБ (ключевая ставка Банка России)" in progress
    assert "Уточняю поиск: нужна ещё отраслевая аналитика" in progress
    assert "Отобрал в аналитике Альфа-Банка 1 фрагмент по теме события: «Обзор ставки» от 11 сентября 2026" \
        in progress
    # Цикл поиска в журнале: раунд 2 — с фильтрами от модели (неизвестный документ отброшен), отбор с причиной.
    search_log = [s for s in log_steps if s["kind"] == "search"]
    assert [s["title"] for s in search_log] == [
        "Поиск в аналитике Альфа-Банка, раунд 1", "Отбор фрагментов, раунд 1",
        "Поиск в аналитике Альфа-Банка, раунд 2", "Отбор фрагментов, раунд 2"]
    assert "запросы: цены на сталь; документы: steel; обязательные слова: сталь" in search_log[2]["detail"]
    assert search_log[3]["detail"].endswith("решение: в аналитике банка этого нет — о стали 2021 года, не о ставке")
    assert "Взял прогнозы Альфа-Банка: ключевая ставка на конец года — 14% (2026)" in progress
    assert "ключевая ставка Банка России — 14% (без изменений за месяц)" in progress
    assert "Написал разбор: 7 утверждений со ссылками на источники; без подтверждённого источника убрал 1" in progress
    assert "Сверил каждое утверждение с источником: убрал 1" in progress
    # Подробности — в журнале: план с кодами показателей, модель, токены и стоимость.
    assert all(s["kind"] != "tool" for s in log_steps)  # инструменты журналирует backend
    assert any(s.get("cost_rub") for s in log_steps)
    assert any("key_rate_eop" in s.get("detail", "") for s in log_steps if s["kind"] == "plan")
    assert budget.calls == 5  # план, отбор ×2, черновик, проверка
    draft_user = next(u for s, u in llm.prompts if s == agent_mod.DRAFT_SYSTEM[:30])
    assert "[chunk:2]" not in draft_user  # отбор отклонил
    assert "[chunk:1]" in draft_user and "[forecast:1]" in draft_user and "[market:key_rate]" in draft_user
    # Прогноз — с названием показателя и датой документа из корпуса (backend отдаёт только название документа).
    assert "[forecast:1] Прогноз Альфа-Банка: ключевая ставка на конец года, 2026 — 14% («Обзор ставки», 2026-09-11" \
        in draft_user
    assert "МЕХАНИЗМ ВЛИЯНИЯ (гипотеза планировщика, проверь по источникам): Ставка определяет стоимость кредитов" \
        in draft_user
    # Планировщик видит каталог аналитики банка (новые сверху, устаревшие помечены) и товары из разметки.
    plan_user = next(u for s, u in llm.prompts if s == agent_mod.PLAN_SYSTEM[:30])
    assert "КОРПУС — документы аналитики Альфа-Банка, новые сверху:\n" \
           "- «Обзор ставки», 2026-09-11; темы: ключевая ставка и стоимость долга\n" \
           "- «Сталь 2021», 2021-04-15; темы: металлы — УСТАРЕЛ" in plan_user
    assert "товары и сырьё: —" in plan_user and "- Ставка 14%." in plan_user
    plan_log = next(s for s in log_steps if s["kind"] == "plan")
    assert plan_log["detail"].startswith("механизм: Ставка определяет стоимость кредитов компании.")


def test_progress_texts():
    assert agent_mod.plural(1, "фрагмент", "фрагмента", "фрагментов") == "1 фрагмент"
    assert agent_mod.plural(3, "фрагмент", "фрагмента", "фрагментов") == "3 фрагмента"
    assert agent_mod.plural(12, "фрагмент", "фрагмента", "фрагментов") == "12 фрагментов"
    assert agent_mod.plural(21, "фрагмент", "фрагмента", "фрагментов") == "21 фрагмент"
    assert agent_mod.human_date("2026-08-05") == "5 августа 2026"
    assert agent_mod.countries("КИТАЙ, ЮЖНАЯ КОРЕЯ, ОАЭ, ГВИНЕЯ-БИСАУ") == "Китай, Южная Корея, ОАЭ, Гвинея-Бисау"
    assert agent_mod.plain("bank_view пуст: нет alfa_analytics") == "оценка банка пуст: нет аналитика банка"
    assert agent_mod.short_title("Ключевая ставка ЦБ РФ: ставка без изменения") == "Ключевая ставка ЦБ РФ"
    f = {"features": {"okved_name": "Торговля оптовая топливом", "fts_countries": ["КИТАЙ", "ТУРЦИЯ"],
                      "products": ["loan", "deposit"]}}
    assert agent_mod.profile_brief(f) == \
        "Торговля оптовая топливом; внешняя торговля: Китай, Турция; продукты банка: кредиты, депозиты"
    fx = [{"ref": "market:cny_rub", "indicator": "cny_rub",
           "points": [{"date": "2026-09-24", "value": 11.4}, {"date": "2026-10-24", "value": 11.23}]}]
    assert agent_mod.markets_brief(fx) == "официальный курс юаня — 11,23 ₽ (-1,5% за месяц)"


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
    assert resp["model"] == "c"
    assert [c["sources"] for c in resp["claims"]] == [["market:key_rate"], ["forecast:1"]]
    assert resp["suggested_questions"] == ["Что с курсом?"]


RELATED = {"ref": "news:8", "id": 8, "title": "Компании обсуждают кредиты", "summary": "Условия обсуждаются.",
           "body": "Компании обсуждают кредиты. Размер ставки в этой публикации не указан.",
           "source": "Публичное издание"}


class ContextLLM(FakeLLM):
    async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None):
        raw, usage = await super().chat_json(model, system, user, max_tokens, retries, schema)
        if system is agent_mod.DRAFT_SYSTEM:
            raw["what_happened"] += [
                {"text": "Компании обсуждают кредиты.", "kind": "fact", "sources": ["news:8"]},
                {"text": "Эта публикация подтверждает ставку 14%.", "kind": "fact", "sources": ["news:8"]}]
        if system is agent_mod.VERIFY_SYSTEM:
            # Сама тематическая близость не доказательство: проверяющий видит реальный текст каждого источника.
            assert "Размер ставки в этой публикации не указан." in user
            n = next(int(line[1:line.index(" ")]) for line in user.splitlines()
                     if "Эта публикация подтверждает" in line)
            raw["issues"].append({"id": n, "problem": "в источнике размер ставки не указан", "action": "remove"})
        if system is agent_mod.CHAT_SYSTEM:
            raw["claims"] = [{"text": "Компании обсуждают кредиты.", "kind": "fact", "sources": ["news:8"]}]
        return raw, usage


def test_related_context_insight_and_chat(setup, monkeypatch):
    a, _, _, log_steps = setup
    llm = ContextLLM()
    a.llm = llm
    client = tool_api(log_steps, related=[RELATED, RELATED, {**RELATED, "ref": "news:999"}, NEWS])
    monkeypatch.setattr(agent_mod, "Tools", lambda access: Tools(access, client))

    async def go():
        async def emit(_):
            pass
        insight = await a.insight(REQ, emit)
        response = await a.chat({**REQ, "insight": insight, "question": "Что пишут по теме?"})
        return insight, response

    insight, response = asyncio.run(go())
    texts = [c["text"] for c in insight["what_happened"]]
    assert "Компании обсуждают кредиты." in texts
    assert "Эта публикация подтверждает ставку 14%." not in texts
    assert RELATED_NEWS_NOTE in insight["limitations"]
    assert response["claims"][0]["sources"] == ["news:8"]
    for prompt in (agent_mod.DRAFT_SYSTEM, agent_mod.CHAT_SYSTEM):
        user = next(u for s, u in llm.prompts if s == prompt[:30])
        assert "[news:8]" in user and "Размер ставки в этой публикации не указан." in user
        assert RELATED_NEWS_NOTE in user
        assert "[news:999]" not in user
        assert user.count("Дополнительная публикация по теме.") == 1


@pytest.mark.parametrize("field", ["title", "summary", "body"])
def test_manual_warning_without_flag_is_unverified(field):
    sources = Sources()
    sources.news({**NEWS, field: MANUAL_NEWS_NOTE + " " + NEWS[field], "url": "https://example.org/statement"})
    assert sources.unverified == {"news:7"}
    claim = check_claim({"text": "Ставка 14%.", "kind": "fact", "sources": ["news:7"]}, sources, "what_happened")
    assert claim["kind"] == "model"
    assert sources.text["news:7"].startswith(MANUAL_NEWS_NOTE)
    assert "ссылка сама по себе" in sources.text["news:7"]


def test_manual_context_reaches_llm(setup, monkeypatch):
    a, llm, _, log_steps = setup
    manual = {**NEWS, "body": MANUAL_NEWS_NOTE + " " + NEWS["body"]}
    client = tool_api(log_steps, news=manual)
    monkeypatch.setattr(agent_mod, "Tools", lambda access: Tools(access, client))

    async def go():
        async def emit(_):
            pass
        insight = await a.insight(REQ, emit)
        await a.chat({**REQ, "insight": insight, "question": "Что следует из моего описания?"})
        return insight

    insight = asyncio.run(go())
    assert MANUAL_NEWS_NOTE in insight["limitations"]
    assert all(c["kind"] == "model" for c in insight["what_happened"])
    plan = next(u for s, u in llm.prompts if s == agent_mod.PLAN_SYSTEM[:30])
    draft = next(u for s, u in llm.prompts if s == agent_mod.DRAFT_SYSTEM[:30])
    assert MANUAL_NEWS_NOTE in plan and MANUAL_NEWS_NOTE in draft
    assert "Если исходить из вашего описания" in draft
    chat = next(u for s, u in llm.prompts if s == agent_mod.CHAT_SYSTEM[:30])
    assert MANUAL_NEWS_NOTE in chat and "Если исходить из вашего описания" in chat


def test_related_tool_failure_is_not_silenced(setup, monkeypatch):
    a, _, _, _ = setup

    async def get(self, name, **params):
        if name == "news_fulltext":
            return None
        if name == "related_news":
            raise agent_mod.ToolError("tool related_news: status 403")
        return {"news": NEWS, "company_profile": PROFILE, "relevance": RELEVANCE}[name]

    monkeypatch.setattr(Tools, "get", get)

    async def emit(_):
        pass

    with pytest.raises(AgentError, match="related_news.*403"):
        asyncio.run(a.insight(REQ, emit))
