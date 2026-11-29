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
from app.llm import Budget, LLMError, LLMUnavailable, Usage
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
COUNTERPARTIES = [{"ref": "counterparty:R1", "id": "R1", "okved_name": "Торговля топливом", "share": 0.35}]


def tool_api(log_steps: list, tool_calls: list | None = None, *, related=None, news=None):
    def handler(req: httpx.Request) -> httpx.Response:
        name = req.url.path.rsplit("/", 1)[-1]
        assert req.headers["Authorization"] == "Bearer tok"
        if name == "log_step":
            log_steps.append(json.loads(req.content))
            return httpx.Response(204)
        if tool_calls is not None:
            tool_calls.append((name, dict(req.url.params)))
        if name == "news_fulltext":  # как backend: полный текст с метаданными полноты
            return httpx.Response(200, json={**(news or NEWS), "content_scope": "full", "content_status": "available",
                                             "content_origin": "rss", "content_truncated": False})
        if name == "related_news":
            return httpx.Response(404) if related is None else httpx.Response(200, json=related)
        data = {"news": news or NEWS, "company_profile": PROFILE, "relevance": RELEVANCE, "analytics_corpus": CORPUS,
                "bank_forecasts": FORECASTS, "market_data": MARKET, "counterparties": COUNTERPARTIES}[name]
        return httpx.Response(200, json=data)
    return httpx.AsyncClient(transport=httpx.MockTransport(handler))


class FakeEmbedder:
    async def embed(self, texts):
        return np.asarray([[1.0, 0.0] if ("ставк" in t.lower() or "Обзор" in t) else [0.6, 0.8] for t in texts],
                          dtype=np.float32)


def claim_ids(user: str, text: str) -> list[int]:
    """Номера утверждений в промпте проверки, в тексте которых есть text."""
    return [int(line[1:line.index(" ")]) for line in user.splitlines() if line.startswith("#") and text in line]


def call_name(system: str, user: str) -> str:
    if system in (agent_mod.DRAFT_SYSTEM, agent_mod.DRAFT_SYSTEM_AC):
        return "fill" if "ДОПИШИ РАЗБОР" in user else "draft"
    return {agent_mod.PLAN_SYSTEM: "plan", agent_mod.SELECT_SYSTEM: "select",
            agent_mod.TRIAGE_SYSTEM: "triage",
            agent_mod.VERIFY_SYSTEM: "verify", agent_mod.VERIFY_SYSTEM_AC: "verify",
            agent_mod.CHAT_SYSTEM: "chat_data" if agent_mod.CHAT_DATA_READY in user else "chat"}[system]


class FakeLLM:
    configured = True

    def __init__(self):
        self.prompts = []
        self.calls = []  # (имя вызова, модель, user)
        # Подмена ответа вызова: имя → f(model, user) → dict ответа или исключение.
        self.hooks = {}

    def users(self, name: str) -> list[str]:
        return [u for n, _, u in self.calls if n == name]

    async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None, temperature=0.0):
        self.prompts.append((system[:30], user))
        name = call_name(system, user)
        self.calls.append((name, model, user))
        u = Usage(model, 1000, 200, 0.05)
        if name in self.hooks:
            out = self.hooks[name](model, user)
            if isinstance(out, Exception):
                out.usage = None
                raise out
            return out, u
        if system is agent_mod.PLAN_SYSTEM:
            return {"mechanism": "Ставка определяет стоимость кредитов компании.",
                    "steps": ["прочитать", "найти позицию банка"], "analytics_queries": ["прогноз ключевой ставки"],
                    "forecast_indicators": ["key_rate_eop", "bogus"], "market_indicators": ["key_rate"],
                    "counterparties": []}, u
        if system in (agent_mod.DRAFT_SYSTEM, agent_mod.DRAFT_SYSTEM_AC):
            return {"headline": "Ставка без изменений: долг не подешевеет",
                    "what_happened": [{"text": "ЦБ сохранил ставку 14%.", "kind": "fact", "sources": ["news:7"]},
                                      {"text": "Выдуманный факт.", "kind": "fact", "sources": ["news:999"]}],
                    "why_it_matters": [{"text": "У компании кредиты.", "kind": "model",
                                        "sources": ["feature:exposure.key_rate", "news:7"]},
                                       {"text": "Факт только с профилем.", "kind": "fact", "sources": ["feature:profile"]}],
                    "risks": [{"text": "Процентные расходы останутся высокими.", "kind": "model",
                               "sources": ["feature:exposure.key_rate", "news:7"]}],
                    "opportunities": [],
                    "actions": [{"text": "Проверить долг с плавающей ставкой.", "kind": "model",
                                 "sources": ["feature:products"], "product": "loan"}],
                    "bank_view": [{"text": "Банк ждёт 14% на конец года.", "kind": "alfa_analytics", "sources": ["forecast:1"]},
                                  {"text": "Банк ждёт снижения ставки весной.", "kind": "alfa_analytics", "sources": ["chunk:1"]}],
                    "limitations": []}, u
        if system is agent_mod.TRIAGE_SYSTEM:
            return {"decision": "act", "premise_status": "confirmed",
                    "reason": "ставка напрямую влияет на стоимость кредитов"}, u
        if system is agent_mod.SELECT_SYSTEM:
            # Раунд 1: обзор ставки подходит, но мало — уточнить поиск по стали; раунд 2: сталь не о событии.
            if "РАУНД 1" in user:
                assert "1. «Обзор ставки», 2026-09-11, с. 2, текст: Ожидаем ставку 14%" in user
                return {"keep": [1], "decision": "refine", "reason": "нужна ещё отраслевая аналитика",
                        "queries": ["цены на сталь"], "docs": ["steel", "unknown"], "words": ["сталь"]}, u
            assert "1. «Сталь 2021»" in user
            return {"keep": [], "decision": "none", "reason": "о стали 2021 года, не о ставке"}, u
        if system in (agent_mod.VERIFY_SYSTEM, agent_mod.VERIFY_SYSTEM_AC):
            return {"issues": [{"id": n, "problem": "в источнике 14%", "action": "remove"}
                               for n in claim_ids(user, "Банк ждёт снижения ставки весной")]}, u
        if system is agent_mod.CHAT_SYSTEM and agent_mod.CHAT_DATA_READY not in user:
            return {"need": {"forecast_indicators": ["key_rate_eop"], "market_indicators": ["key_rate"],
                             "analytics_query": ""}}, u
        if system is agent_mod.CHAT_SYSTEM:
            return {"claims": [{"text": "Ставка 14%.", "kind": "fact", "sources": ["market:key_rate"]},
                               {"text": "Прогноз 14%.", "kind": "alfa_analytics", "sources": ["forecast:1"]},
                               {"text": "Без ссылки.", "kind": "fact", "sources": ["news:1"]}],
                    "suggested_questions": ["Что с курсом?"]}, u
        raise AssertionError(system[:40])


@pytest.fixture
def setup(monkeypatch):
    log_steps, tool_calls = [], []
    client = tool_api(log_steps, tool_calls)
    monkeypatch.setattr(agent_mod, "Tools", lambda access: Tools(access, client))
    monkeypatch.setattr(agent_mod, "SEARCH_CANDIDATES", 1)  # по одному кандидату на раунд — виден цикл
    llm = FakeLLM()
    budget = Budget(100)
    a = Agent(llm, budget, AnalyticsIndex(FakeEmbedder()), AgentModels(["p"], ["d"], ["v"], ["c"]))
    return a, llm, budget, log_steps, tool_calls


def run_insight(a, steps=None):
    async def emit(s):
        if steps is not None:
            steps.append(s)
    return asyncio.run(a.insight(REQ, emit))


REQ = {"run_id": 1, "company_id": "C1", "user_role": "cfo", "story_id": 1, "news_id": 7,
       "tools": {"base_url": "http://api/internal/tools", "token": "tok"}}


def test_index_keywords_until_built(setup, monkeypatch):
    from app import analytics
    monkeypatch.setattr(analytics, "WAIT_FOR_INDEX_S", 0.01)
    a, _, _, _, _ = setup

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
    a, llm, budget, log_steps, _ = setup
    steps = []
    ins = run_insight(a, steps)
    assert [c["text"] for c in ins["what_happened"]] == ["ЦБ сохранил ставку 14%."]  # news:999 отброшен
    # fact только со ссылкой на профиль — по сути вывод о компании: становится model, а не теряется.
    assert [(c["text"], c["kind"]) for c in ins["why_it_matters"]] == [("У компании кредиты.", "model"),
                                                                       ("Факт только с профилем.", "model")]
    assert ins["actions"][0]["product"] == "loan"
    # В позиции банка остался прогноз из его материала, выдуманные 10% удалены проверкой.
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
    # ML-6: длительность каждого этапа — backend считает по ней p50 и p95.
    assert all(isinstance(s.get("duration_ms"), int) and 0 <= s["duration_ms"] <= 3_600_000 for s in log_steps)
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
    # Проверка видит каждый источник один раз и целиком; у утверждения — его ссылки.
    verify_user = llm.users("verify")[0]
    assert verify_user.count("[chunk:1] ") == 1 and verify_user.count("[news:7] ") == 1
    assert "(bank_view, alfa_analytics; источники: chunk:1): Банк ждёт снижения ставки весной." in verify_user
    assert agent_mod.UNVERIFIED not in ins["limitations"]


def test_verify_sees_whole_source(setup, monkeypatch):
    """Факт из конца длинного фрагмента проверяющий видит, как и автор черновика (раньше — первые 1500 символов)."""
    a, llm, _, _, _ = setup
    tail = "Во втором полугодии 2027 года ожидаем 12,5%."
    long = "Ожидаем ставку 14% до конца года. " + "Подробности. " * 300 + tail
    monkeypatch.setitem(CORPUS["chunks"][0], "content", long)
    run_insight(a)
    assert tail in llm.users("verify")[0]


def _remove(user: str, *texts: str) -> dict:
    return {"issues": [{"id": n, "problem": "нет в источнике", "action": "remove"} for t in texts
                       for n in claim_ids(user, t)]}


def test_fill_empty_blocks(setup):
    """Проверка опустошила «что произошло»: модель дописывает только этот блок, дописанное проходит LLM-проверку,
    проверенные блоки не заменяются; модель дописывания — в model."""
    a, llm, budget, log_steps, _ = setup
    a.models.draft = ["d", "d2"]
    llm.hooks["verify"] = lambda m, u: _remove(u, "ЦБ сохранил ставку 14%.", "Банк ждёт снижения ставки весной", "повысил ставку")
    llm.hooks["fill"] = lambda m, u: LLMError("битый JSON") if m == "d" else {
        "what_happened": [{"text": "ЦБ неожиданно повысил ставку.", "kind": "fact", "sources": ["news:7"]},
                          {"text": "Решение ожидаемое.", "kind": "fact", "sources": ["news:7"]}],
        "why_it_matters": [{"text": "Лишнее.", "kind": "model", "sources": ["news:7"]}]}
    steps = []
    ins = run_insight(a, steps)
    assert ins["what_happened"] == [{"text": "Решение ожидаемое.", "kind": "fact", "sources": ["news:7"]}]
    assert [c["text"] for c in ins["why_it_matters"]] == ["У компании кредиты.", "Факт только с профилем."]
    assert ins["model"] == "d, d2"
    fill_user = llm.users("fill")[-1]
    assert "Отброшено проверкой — не повторяй:\n" in fill_user
    assert "- ЦБ сохранил ставку 14%. — нет в источнике" in fill_user
    assert "- what_happened: Выдуманный факт. — нет существующих ссылок (news:999)" in fill_user
    assert "Уже принятые утверждения — не дублируй:\n- У компании кредиты." in fill_user
    assert "Верни JSON только с полями: what_happened." in fill_user
    # Вторая проверка — только по дописанному.
    second = llm.users("verify")[1]
    assert "повысил ставку" in second and "Решение ожидаемое." in second and "У компании кредиты." not in second
    assert budget.calls == 7  # план, отбор ×2, черновик, проверка, дописывание (запасная модель), проверка
    progress = "\n".join(f"{s['title']}: {s['detail']}" for s in steps)
    assert "Сверил дописанные утверждения с источником: убрал 1" in progress
    assert "Дописал пустые разделы: что произошло" in progress
    assert any(s["title"] == "Самопроверка дописанных утверждений" for s in log_steps if s["kind"] == "llm")


def test_empty_actions_are_filled(setup):
    """Действия обязательны (insight-v6): проверка убрала все шаги — разбор дописывает блок и проверяет дописанное."""
    a, llm, budget, _, _ = setup
    llm.hooks["verify"] = lambda m, u: _remove(u, "Проверить долг с плавающей ставкой.")
    run_insight(a)
    assert llm.users("fill") and "actions" in llm.users("fill")[0] and budget.calls == 7  # + дописывание и его проверка


def test_fill_failure_keeps_verified(setup):
    a, llm, _, _, _ = setup
    llm.hooks["verify"] = lambda m, u: _remove(u, "ЦБ сохранил ставку 14%.")
    llm.hooks["fill"] = lambda m, u: LLMError("битый JSON")
    steps = []
    ins = run_insight(a, steps)
    assert ins["what_happened"] == [] and len(ins["why_it_matters"]) == 2 and ins["model"] == "d"
    assert any(s["title"] == "Не удалось дописать пустые разделы" for s in steps)


def test_verify_skipped_noted(setup):
    a, llm, _, _, _ = setup
    llm.hooks["verify"] = lambda m, u: LLMError("битый JSON")
    ins = run_insight(a)
    assert agent_mod.UNVERIFIED in ins["limitations"]
    assert any(c["text"] == "Банк ждёт 14% на конец года." for c in ins["bank_view"])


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
    """Лимит исчерпан — разбор по шаблонам из тех же данных, без единого вызова LLM."""
    a, llm, budget, _, _ = setup
    budget.exhaust()
    steps = []
    ins = run_insight(a, steps)
    assert llm.calls == []
    assert ins["model"] == agent_mod.TEMPLATE_MODEL and ins["prompt_version"] == agent_mod.TEMPLATE_VERSION
    assert ins["headline"] == "Что это значит для вас: ключевая ставка и стоимость долга"
    assert ins["what_happened"] == [
        {"text": "Ставка 14%.", "kind": "fact", "sources": ["news:7"]},
        {"text": "Ключевая ставка Банка России на 24 октября 2026 — 14%; на 24 сентября 2026 — 14% "
                 "(данные Банка России).", "kind": "fact", "sources": ["market:key_rate"]}]
    assert ins["why_it_matters"] == [{"text": "Ключевая ставка: есть кредиты.", "kind": "model",
                                      "sources": ["feature:exposure.key_rate", "news:7"]}]
    assert ins["actions"][0]["product"] == "loan" and ins["risks"] and ins["opportunities"]
    # Без модели условия компании не проверены: риск и возможность — только условные (ML-3, раздел 6).
    assert ins["risks"][0]["text"].startswith("Если у вас есть долг с плавающей ставкой")
    assert all(c["text"].startswith("Если ") for c in ins["risks"] + ins["opportunities"])
    assert set(agent_mod.FACTOR_CONDITIONS) == set(agent_mod.FACTOR_TEMPLATES)
    # Позиция банка — только прогноз по показателю события, один раз, с датой документа из корпуса.
    assert ins["bank_view"] == [{"text": "Прогноз Альфа-Банка в обзоре «Обзор ставки» от 11 сентября 2026: "
                                         "ключевая ставка на конец года, 2026 — 14%.",
                                 "kind": "alfa_analytics", "sources": ["forecast:1"]}]
    assert any("без языковой модели (исчерпан дневной лимит на разборы)" in x for x in ins["limitations"])
    assert ins["confidence"] <= agent_mod.TEMPLATE_CONFIDENCE
    progress = "\n".join(f"{s['title']}: {s['detail']}" for s in steps)
    assert "Составил план по факторам события" in progress
    assert "Без языковой модели фрагменты аналитики не подбираю" in progress and "Отобрал" not in progress
    assert "Собрал разбор по шаблонам: Исчерпан дневной лимит на разборы; 7 утверждений" in progress


def test_insight_without_key(setup):
    a, llm, _, _, _ = setup
    llm.configured = False
    ins = run_insight(a)
    assert llm.calls == [] and ins["model"] == agent_mod.TEMPLATE_MODEL
    assert any("(не задан ключ LLM)" in x for x in ins["limitations"])


def test_insight_llm_down(setup):
    """Шлюз не отвечает на плане — следующие шаги не ждут таймаутов: сразу разбор по шаблонам."""
    a, llm, _, _, _ = setup
    llm.hooks["plan"] = lambda m, u: LLMUnavailable("p: ReadTimeout")
    ins = run_insight(a)
    assert [n for n, _, _ in llm.calls] == ["plan"]
    assert ins["model"] == agent_mod.TEMPLATE_MODEL
    assert any("(языковая модель не отвечает)" in x for x in ins["limitations"])


def test_insight_draft_unparsable(setup):
    """Модели ответили, но черновик не разобрать — тоже шаблон, а не ошибка."""
    a, llm, _, _, _ = setup
    llm.hooks["draft"] = lambda m, u: LLMError("в ответе нет JSON-объекта")
    ins = run_insight(a)
    assert ins["model"] == agent_mod.TEMPLATE_MODEL
    assert any("(модель не вернула ответ)" in x for x in ins["limitations"])


CHAT_REQ = {**REQ, "question": "Какой прогноз ставки?", "history": []}


def test_chat(setup):
    a, llm, _, log_steps, _ = setup
    req = {**CHAT_REQ, "insight": {
        "headline": "x", "what_happened": [{"text": "ЦБ сохранил ставку.", "kind": "fact", "sources": ["news:7"]}],
        "bank_view": [{"text": "Банк ждёт 12%.", "kind": "alfa_analytics", "sources": ["chunk:1"]}]}}

    resp = asyncio.run(a.chat(req))
    # Ответ собран из прошедших проверку утверждений, по порядку.
    assert resp["answer"] == "Ставка 14%. Прогноз 14%."
    assert [c["sources"] for c in resp["claims"]] == [["market:key_rate"], ["forecast:1"]]
    assert resp["suggested_questions"] == ["Что с курсом?"]
    # «12%» — прежний вывод разбора, а не текст фрагмента: под ссылкой chunk:1 теперь настоящий текст.
    chat_user = llm.users("chat")[0]
    assert "[chunk:1] «Обзор ставки», 2026-09-11, с. 2: Ожидаем ставку 14% до конца года." in chat_user
    assert "[chunk:1] Банк ждёт 12%" not in chat_user
    check = next(s for s in log_steps if s["title"] == "Проверка источников ответа")["detail"]
    assert "Без ссылки. — нет подходящего источника" in check


def test_chat_insight_sources(setup):
    """Ссылки разбора загружаются заново, даже если планировщик чата инструменты не выбрал;
    ненайденные — не источник."""
    a, llm, _, log_steps, tool_calls = setup
    claim = lambda ref: {"text": "Вывод разбора.", "kind": "model", "sources": [ref]}  # noqa: E731
    req = {**CHAT_REQ, "insight": {"headline": "x", "why_it_matters": [
        claim("forecast:1"), claim("market:key_rate"), claim("counterparty:R1"), claim("chunk:1"), claim("chunk:404")]}}
    # Свободный текст модели (старый формат) не показывается: все утверждения отброшены — честный отказ.
    llm.hooks["chat"] = lambda m, u: {"answer": "Банк гарантирует снижение ставки.", "claims": [
        {"text": "Фрагмент удалён.", "kind": "alfa_analytics", "sources": ["chunk:404"]}]}
    resp = asyncio.run(a.chat(req))
    chat_user = llm.users("chat")[0]
    assert "[forecast:1] Прогноз Альфа-Банка: ключевая ставка на конец года, 2026 — 14% («Обзор ставки», 2026-09-11" \
        in chat_user
    assert "[market:key_rate] Ключевая ставка Банка России на 2026-10-24 — 14%" in chat_user
    assert "[counterparty:R1] R1 — " in chat_user and "[chunk:1] «Обзор ставки»" in chat_user
    assert "chunk:404" not in chat_user and "Вывод разбора." not in chat_user.split("<sources>")[1]
    assert resp["claims"] == [] and resp["answer"] == agent_mod.NO_ANSWER
    assert ("bank_forecasts", {}) in tool_calls  # все прогнозы одним вызовом
    loaded = next(s for s in log_steps if s["title"] == "Источники разбора для ответа")["detail"]
    assert loaded == "загружено 4 из 5; не найдены: chunk:404"


def test_chat_verify(setup):
    a, llm, _, _, _ = setup
    a.chat_verify = True
    llm.hooks["verify"] = lambda m, u: _remove(u, "Прогноз 14%.")
    resp = asyncio.run(a.chat({**CHAT_REQ, "insight": {}}))
    assert [c["sources"] for c in resp["claims"]] == [["market:key_rate"]] and resp["answer"] == "Ставка 14%."
    assert "Прогноз 14%." in llm.users("verify")[0]


def test_chat_without_llm(setup):
    a, llm, budget, _, _ = setup
    llm.configured = False
    resp = asyncio.run(a.chat({**CHAT_REQ, "insight": {}}))
    assert resp == {"answer": "Ответить на вопрос сейчас не получится: не задан ключ LLM. "
                              "Разбор сюжета с источниками по-прежнему доступен.",
                    "claims": [], "suggested_questions": [], "prompt_version": agent_mod.CHAT_PROMPT_VERSION}
    llm.configured = True
    budget.exhaust()
    resp = asyncio.run(a.chat({**CHAT_REQ, "insight": {}}))
    assert "исчерпан дневной лимит на разборы" in resp["answer"] and llm.calls == []


def test_chat_llm_down(setup):
    """Шлюз не отвечает — ошибка (backend покажет «Повторить вопрос»), без ожидания второго вызова."""
    a, llm, _, _, _ = setup
    llm.hooks["chat"] = lambda m, u: LLMUnavailable("p: ReadTimeout")
    with pytest.raises(AgentError):
        asyncio.run(a.chat({**CHAT_REQ, "insight": {}}))
    assert [n for n, _, _ in llm.calls] == ["chat"]


RELATED = {"ref": "news:8", "id": 8, "title": "Компании обсуждают кредиты", "summary": "Условия обсуждаются.",
           "body": "Компании обсуждают кредиты. Размер ставки в этой публикации не указан.",
           "source": "Публичное издание"}


class ContextLLM(FakeLLM):
    async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None, temperature=0.0):
        raw, usage = await super().chat_json(model, system, user, max_tokens, retries, schema)
        if system is agent_mod.DRAFT_SYSTEM:
            raw["what_happened"] += [
                {"text": "Компании обсуждают кредиты.", "kind": "fact", "sources": ["news:8"]},
                {"text": "Эта публикация подтверждает решение по ставке.", "kind": "fact", "sources": ["news:8"]}]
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
    a, _, _, log_steps, _ = setup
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
    assert "Эта публикация подтверждает решение по ставке." not in texts
    assert RELATED_NEWS_NOTE in insight["limitations"]
    assert response["claims"][0]["sources"] == ["news:8"]
    for prompt in (agent_mod.DRAFT_SYSTEM, agent_mod.CHAT_SYSTEM):
        user = next(u for s, u in llm.prompts if s == prompt[:30])
        assert "[news:8]" in user and "Размер ставки в этой публикации не указан." in user
        assert RELATED_NEWS_NOTE in user
        assert "[news:999]" not in user
        assert user.count("Дополнительная публикация по теме.") == 1


def test_company_claim_cannot_be_attributed_to_bank():
    sources = Sources()
    sources.chunk(CORPUS["chunks"][0])
    sources.profile({"features": {"products": ["loan"]}})
    claim = {"text": "Если ставка плавающая, процентные расходы могут измениться.",
             "kind": "alfa_analytics", "sources": ["chunk:1", "feature:products"]}
    assert check_claim(claim, sources, "bank_view") is None
    assert check_claim({**claim, "kind": "model", "sources": ["chunk:1"]}, sources, "bank_view") is None
    assert check_claim({**claim, "kind": "model"}, sources, "why_it_matters") is not None


def test_bank_view_doc_title_checked_against_cited_sources(monkeypatch):
    """H-BV1/BANK_TITLE_CHECK: название документа в bank_view обязано быть в цитированных источниках —
    иначе модель приписывает банку обзор, которого нет (chunk:640 «золото» выдавался за обзор потребления)."""
    sources = Sources()
    sources.chunk(CORPUS["chunks"][0])  # «Обзор ставки», с. 2
    good = {"text": "В обзоре «Обзор ставки» от 11 сентября 2026 банк ждёт ставку 14%.",
            "kind": "alfa_analytics", "sources": ["chunk:1"]}
    fake = {"text": "В обзоре «Инфляция 25–31 августа» от 2 сентября 2026 банк ждёт ставку 14%.",
            "kind": "alfa_analytics", "sources": ["chunk:1"]}
    # без флага — как раньше: обе ссылки существуют, проверка названия не работает
    assert check_claim(good, sources, "bank_view") is not None
    assert check_claim(fake, sources, "bank_view") is not None
    monkeypatch.setattr("app.claims.BANK_TITLE_CHECK", True)
    assert check_claim(good, sources, "bank_view") is not None
    assert check_claim(fake, sources, "bank_view") is None


def test_manual_flag_makes_news_unverified():
    sources = Sources()
    sources.news({**NEWS, "is_manual": True, "url": "https://example.org/statement"})
    assert sources.unverified == {"news:7"}
    claim = check_claim({"text": "Ставка 14%.", "kind": "fact", "sources": ["news:7"]}, sources, "what_happened")
    assert claim["kind"] == "model"
    assert sources.text["news:7"].startswith(MANUAL_NEWS_NOTE)
    assert "ссылка сама по себе" in sources.text["news:7"]


@pytest.mark.parametrize("field", ["title", "summary", "body"])
def test_manual_words_without_flag_stay_published(field):
    """Фраза о ручном вводе в тексте настоящей статьи не делает её непроверенной: признак — только флаг ToolNews."""
    sources = Sources()
    sources.news({**NEWS, field: MANUAL_NEWS_NOTE + " " + NEWS[field]})
    assert sources.unverified == set()
    claim = check_claim({"text": "Ставка 14%.", "kind": "fact", "sources": ["news:7"]}, sources, "what_happened")
    assert claim["kind"] == "fact"


def test_manual_context_reaches_llm(setup, monkeypatch):
    a, llm, _, log_steps, _ = setup
    manual = {**NEWS, "is_manual": True, "body": MANUAL_NEWS_NOTE + " " + NEWS["body"]}  # как отдаёт backend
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
    a, _, _, _, _ = setup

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


@pytest.mark.parametrize("role", ["invented", "", None, 3])
def test_unknown_role_is_rejected_not_other(setup, role):
    """ML-1: неизвестная роль — ошибка запроса, а не разбор для «other»; прежние короткие коды принимаются."""
    a, *_ = setup
    req = {**REQ, "user_role": role}
    with pytest.raises(ValueError):
        asyncio.run(a.insight(req, lambda s: asyncio.sleep(0)))
    with pytest.raises(ValueError):
        asyncio.run(a.chat({**req, "question": "?", "history": [], "insight": {}}))
    assert agent_mod.request_role({"user_role": "procurement"}) == "procurement"
    assert agent_mod.request_role({"user_role": "hr_director"}) == "hr_director"


def test_company_layer_shared_between_roles(setup):
    """ML-4: план и материалы — один раз на новость и компанию. Вторая роль не планирует и не отбирает заново,
    только пишет свой разбор и проверяет его; факты и материалы банка те же."""
    a, llm, *_ = setup
    first = run_insight(a)
    n_first = len(llm.calls)
    steps = []

    async def emit(s):
        steps.append(s)
    second = asyncio.run(a.insight({**REQ, "user_role": "ceo"}, emit))
    names = [n for n, _, _ in llm.calls[n_first:]]
    assert "plan" not in names and len(names) < n_first
    assert any(s["title"] == "Взял план и материалы, собранные для вашей компании" for s in steps)
    assert first["what_happened"] == second["what_happened"] and first["bank_view"] == second["bank_view"]
    # План — для компании, без роли пользователя.
    plan_user = llm.users("plan")[0]
    assert "Роль пользователя" not in plan_user and "руководители компании разных ролей" in plan_user


def test_chat_history_keeps_early_user_conditions(setup):
    """ML-7: допущение из третьей реплики учитывается в восьмой — ранние вопросы пользователя в промпте дословно,
    последние реплики целиком; ответы ассистента из ранней части не нужны."""
    a, llm, *_ = setup
    history = []
    for i in range(1, 8):
        user = "Допустим, курс юаня будет 15 рублей до конца года." if i == 3 else f"Вопрос {i}?"
        history += [{"role": "user", "content": user}, {"role": "assistant", "content": f"Ответ {i}."}]
    asyncio.run(a.chat({**CHAT_REQ, "insight": {}, "history": history, "question": "А что с маржой?"}))
    chat_user = llm.users("chat")[0]
    assert "Ранее пользователь писал (дословно):\n- Вопрос 1?\n- Вопрос 2?\n- Допустим, курс юаня будет 15 рублей" \
        in chat_user
    assert "Ответ 1." not in chat_user and "assistant: Ответ 7." in chat_user
    assert "пока пользователь их не отменил" in agent_mod.CHAT_SYSTEM


def test_chat_keeps_long_user_conditions_and_their_order(setup):
    a, llm, *_ = setup
    first = "Подробности. " * 180 + "Первое условие: курс 91 рубль."
    latest = "Уточнение. " * 210 + "Новое условие: вместо прежнего курса берём 95 рублей."
    history = [{"role": "user", "content": first}, {"role": "user", "content": latest}]
    llm.hooks["chat"] = lambda m, u: {"claims": [
        {"text": "Если исходить из вашего допущения о курсе 95, импорт подорожает.", "kind": "model",
         "sources": ["feature:profile"]}]}
    response = asyncio.run(a.chat({**CHAT_REQ, "insight": {}, "history": history, "question": "А что с маржой?"}))
    user = llm.users("chat")[0]
    assert user.index(first) < user.index(latest)
    assert "курсе 95" in response["answer"]


def test_chat_history_budget_prioritizes_user_and_does_not_keep_older_replaced_condition():
    messages = [{"role": "user", "content": "Курс 91."},
                {"role": "assistant", "content": "Длинный ответ." * 30},
                {"role": "user", "content": "Курс 95 вместо 91."}]
    budget = 76
    history, conditions = agent_mod.chat_history(messages, budget)
    assert len(history.encode("utf-8")) <= budget
    assert "Курс 95 вместо 91." in history
    assert "Длинный ответ." not in history and "Курс 91." not in history
    assert conditions == ["Курс 95 вместо 91."]
    messages[-1]["content"] = "Очень длинное новое условие." * 50
    history, conditions = agent_mod.chat_history(messages, budget)
    assert "Курс 91." not in history and conditions == []


def test_chat_number_check_uses_only_history_in_final_prompt(setup):
    a, llm, *_ = setup
    history = [{"role": "user", "content": "Длинный вопрос. " * 20_000 + "Допустим, курс 97854."}]
    llm.hooks["chat"] = lambda m, u: {"claims": [
        {"text": "Если исходить из вашего допущения о курсе 97854, импорт подорожает.", "kind": "model",
         "sources": ["feature:profile"]}]}
    response = asyncio.run(a.chat({**CHAT_REQ, "insight": {}, "history": history, "question": "А что с маржой?"}))
    user = llm.users("chat")[0]
    assert len((agent_mod.CHAT_SYSTEM + user).encode("utf-8")) <= agent_mod.MAX_LLM_CONTEXT_BYTES
    assert "97854" not in user and response["claims"] == []


def test_overflow_drops_related_article_before_chat_but_keeps_primary_article(setup, monkeypatch):
    a, llm, _, log_steps, _ = setup
    client = tool_api(log_steps, related=[{**RELATED, "body": "я" * agent_mod.MAX_NEWS_CONTEXT_BYTES}])
    monkeypatch.setattr(agent_mod, "Tools", lambda access: Tools(access, client))
    llm.hooks["chat"] = lambda m, u: {"claims": [
        {"text": "Компании обсуждают кредиты.", "kind": "fact", "sources": ["news:8"]}]}
    response = asyncio.run(a.chat({**CHAT_REQ, "insight": {}, "question": "Что пишут по теме?"}))
    user = llm.users("chat")[0]
    assert "[news:7]" in user and "[news:8]" not in user
    assert response["claims"] == []
    assert any(s["title"] == "Связанные публикации не вошли в контекст" for s in log_steps)


def test_chat_recomputes_history_budget_after_loading_additional_sources(setup, monkeypatch):
    a, llm, *_ = setup
    history = [{"role": "user", "content": "Детали. " * 260 + "Допустим, курс 97854."}]
    llm.hooks["chat"] = lambda m, u: {"need": {"analytics_query": "Уточнить данные"}}
    llm.hooks["chat_data"] = lambda m, u: {"claims": [
        {"text": "Если исходить из вашего допущения о курсе 97854, импорт подорожает.", "kind": "model",
         "sources": ["feature:profile"]}]}

    async def chat_data(run, need, skip=None, *, market_days):
        first = llm.users("chat")[0]
        spare = agent_mod.MAX_LLM_CONTEXT_BYTES - len((agent_mod.CHAT_SYSTEM + first).encode("utf-8"))
        run.sources.add("chunk:116", "X" * (spare + 200))
        return ["chunk:116"]

    monkeypatch.setattr(a, "_chat_data", chat_data)
    response = asyncio.run(a.chat({**CHAT_REQ, "insight": {}, "history": history, "question": "А что с маржой?"}))
    assert "97854" in llm.users("chat")[0]
    second = llm.users("chat_data")[0]
    assert "[chunk:116]" in second and "97854" not in second
    assert response["claims"] == []


def test_next_chat_prompt_keeps_long_user_condition(setup):
    agent, llm, *_ = setup
    condition = "Учитывай только платежи в юанях."
    question = "я" * (4000 - len(condition)) + condition
    history = [{"role": "user", "content": question}, {"role": "assistant", "content": "Принято."}]
    asyncio.run(agent.chat({**CHAT_REQ, "history": history, "question": "Что с маржой?"}))
    assert question in llm.users("chat")[0]


def test_chat_numbers_come_from_sources_or_user(setup):
    """ML-7: число ответа — из его источников или из слов пользователя; выдуманное отбрасывается."""
    a, llm, _, log_steps, _ = setup
    llm.hooks["chat"] = lambda m, u: {"need": {"market_indicators": ["key_rate"]}}
    llm.hooks["chat_data"] = lambda m, u: {"claims": [
        {"text": "Ставка 14% по данным ЦБ.", "kind": "fact", "sources": ["market:key_rate"]},
        {"text": "Ставка снизится до 11% к марту.", "kind": "fact", "sources": ["market:key_rate"]},
        {"text": "Если исходить из вашего допущения о курсе 95, импорт подорожает.", "kind": "model",
         "sources": ["feature:profile"]}]}
    resp = asyncio.run(a.chat({**CHAT_REQ, "insight": {}, "question": "Допустим, курс будет 95. Что тогда?"}))
    assert [c["text"] for c in resp["claims"]] == [
        "Ставка 14% по данным ЦБ.", "Если исходить из вашего допущения о курсе 95, импорт подорожает."]
    check = next(s for s in log_steps if s["title"] == "Проверка источников ответа")["detail"]
    assert "в источниках нет: 11" in check


def test_numbers_normalized():
    from app.claims import numbers
    assert numbers("14,00% и 81,10 ₽ на 2026-09-11") == {"14%", "81.1 ₽", "2026-09-11"}


def test_chat_short_path(setup):
    """ML-6: ответ есть в разборе и его источниках — один вызов модели, без поиска новых данных."""
    a, llm, _, log_steps, tool_calls = setup
    req = {**CHAT_REQ, "question": "Коротко: что проверить в первую очередь?", "insight": {
        "headline": "x", "what_happened": [{"text": "ЦБ сохранил ставку.", "kind": "fact", "sources": ["news:7"]}]}}
    llm.hooks["chat"] = lambda m, u: {"claims": [
        {"text": "Проверьте долг с плавающей ставкой.", "kind": "model", "sources": ["news:7", "feature:profile"]}]}
    resp = asyncio.run(a.chat(req))
    assert [n for n, _, _ in llm.calls] == ["chat"]
    assert resp["answer"] == "Проверьте долг с плавающей ставкой."
    assert not any(name in ("market_data", "bank_forecasts") for name, _ in tool_calls)
    data = next(s for s in log_steps if s["title"] == "Данные для ответа")["detail"]
    assert data.startswith("короткий путь")


def test_profile_source_has_no_scoring_weight():
    """Вес фактора — служебное число скоринга: в источнике его нет, иначе модель пишет «вес 0,9» в ответе."""
    sources = Sources()
    sources.profile({"text": "", "features": {"exposures": [
        {"factor": "fx", "weight": 0.9, "reasons": ["внешняя торговля по данным ФТС"]}]}})
    text = sources.text["feature:exposure.fx"]
    assert "0,9" not in text and "вес" not in text and "ФТС" in text


def _minimal_draft(**extra):
    out = {"headline": "Событие не касается компании",
           "what_happened": [{"text": "ЦБ сохранил ставку 14%.", "kind": "fact", "sources": ["news:7"]}],
           "why_it_matters": [{"text": "У компании кредиты.", "kind": "model",
                               "sources": ["feature:exposure.key_rate", "news:7"]}],
           "risks": [], "opportunities": [], "actions": [], "bank_view": [], "limitations": []}
    out.update(extra)
    return out


def test_action_check_draft_abstain_survives_fill(setup):
    """A1: черновик вернул пустой actions с abstain_reason — _fill не восстанавливает шаги,
    причина попадает в limitations (по ней засчитывается обоснованное воздержание)."""
    a, llm, _, _, _ = setup
    a.action_check = True
    llm.hooks["draft"] = lambda m, u: _minimal_draft(
        limitations=["Нет данных о маршрутах через регион."],
        abstain_reason="в профиле нет операций в регионе события")
    llm.hooks["verify"] = lambda m, u: {"issues": []}
    ins = run_insight(a)
    assert ins["actions"] == []
    assert ins["prompt_version"] == agent_mod.PROMPT_VERSION + "-ac3"
    assert any("Полезных шагов" in lim and "регионе события" in lim for lim in ins["limitations"])
    assert "fill" not in [n for n, _, _ in llm.calls]


def test_action_check_verify_abstain_after_removing_last_action(setup):
    """A1: проверяющий вернул remove-вердикт по последнему действию (предпосылка опровергнута) —
    код выводит воздержание из вердиктов, _fill не дописывает шаги."""
    a, llm, _, _, _ = setup
    a.action_check = True

    def verify(model, user):
        ids = claim_ids(user, "Проверить долг с плавающей ставкой.")
        assert ids, "действие черновика должно попасть в проверку"
        return {"issues": [],
                "action_verdicts": [{"id": n, "channel": "feature:exposure.key_rate",
                                     "premise": "есть кредит с плавающей ставкой",
                                     "status": "refuted", "verdict": "remove",
                                     "reason": "в профиле подтверждена фиксированная ставка"}
                                    for n in ids]}

    llm.hooks["verify"] = verify
    ins = run_insight(a)
    assert ins["actions"] == []
    assert any("фиксированная ставка" in lim for lim in ins["limitations"])
    assert "fill" not in [n for n, _, _ in llm.calls]
    # Проверяющий видел факты профиля, даже если черновик на них не ссылался.
    assert "ФАКТЫ ПРОФИЛЯ КОМПАНИИ" in llm.users("verify")[0]


def test_action_check_incomplete_verdicts_fall_back_to_fill(setup):
    """A1: вердикт есть не по всем действиям — воздержание не выводится, _fill работает."""
    a, llm, _, _, _ = setup
    a.action_check = True
    extra = {"text": "Сравнить график платежей.", "kind": "model",
             "sources": ["feature:exposure.key_rate", "news:7"], "product": "loan"}

    def draft(model, user):
        base = _minimal_draft(actions=[{"text": "Проверить долг с плавающей ставкой.", "kind": "model",
                                         "sources": ["feature:products"], "product": "loan"}, extra])
        return base

    def verify(model, user):
        ids = claim_ids(user, "Проверить долг с плавающей ставкой.")
        return {"issues": [],
                "action_verdicts": [{"id": ids[0], "status": "refuted", "verdict": "remove",
                                     "reason": "предпосылка опровергнута"}]}

    llm.hooks["draft"] = draft
    llm.hooks["verify"] = verify
    ins = run_insight(a)
    # Второе действие без вердикта осталось — воздержания нет, блок не пуст.
    assert [c["text"] for c in ins["actions"]] == ["Сравнить график платежей."]


def test_action_check_check_verdict_rewrites_action(setup):
    """A1: вердикт check заменяет шаг конкретной проверкой — действие сохраняется."""
    a, llm, _, _, _ = setup
    a.action_check = True

    def verify(model, user):
        ids = claim_ids(user, "Проверить долг с плавающей ставкой.")
        return {"issues": [],
                "action_verdicts": [{"id": ids[0], "status": "unknown", "verdict": "check",
                                     "reason": "предпосылка неизвестна",
                                     "text": "Проверьте, есть ли кредит с плавающей ставкой, если он есть."}]}

    llm.hooks["verify"] = verify
    ins = run_insight(a)
    assert len(ins["actions"]) == 1 and "плавающей ставкой" in ins["actions"][0]["text"]


def test_action_check_empty_actions_without_abstain_still_filled(setup):
    """A1: actions опустели без решения о воздержании (шаг отброшен кодом) — _fill дозаполняет,
    как и раньше: обоснованное воздержание и потерянный шаг различаются."""
    a, llm, _, _, _ = setup
    a.action_check = True
    bad_action = {"text": "Проверить долг.", "kind": "model", "sources": ["news:999"]}
    llm.hocks = llm.hooks
    llm.hooks["draft"] = lambda m, u: _minimal_draft(
        actions=[bad_action],
        limitations=["Шаг без подтверждённого источника."])
    llm.hooks["verify"] = lambda m, u: {"issues": []}
    llm.hooks["fill"] = lambda m, u: {"actions": [
        {"text": "Сравните ставку по кредитам.", "kind": "model",
         "sources": ["feature:exposure.key_rate", "news:7"], "product": "loan"}]}
    ins = run_insight(a)
    assert [c["text"] for c in ins["actions"]] == ["Сравните ставку по кредитам."]


def test_action_check_off_keeps_mandatory_actions(setup):
    """Без флага контракт прежний: пустой actions без abstain_reason дописывается _fill,
    abstain_reason игнорируется."""
    a, llm, _, _, _ = setup
    llm.hooks["draft"] = lambda m, u: _minimal_draft(abstain_reason="что угодно")
    llm.hooks["verify"] = lambda m, u: {"issues": []}
    llm.hooks["fill"] = lambda m, u: {"actions": [
        {"text": "Сравните ставку по кредитам.", "kind": "model",
         "sources": ["feature:exposure.key_rate", "news:7"], "product": "loan"}]}
    ins = run_insight(a)
    assert ins["actions"] and ins["prompt_version"] == agent_mod.PROMPT_VERSION


def test_action_check_contradictory_verdict_is_invalid(setup):
    """A1: status=refuted + verdict=keep — противоречие, вердикт невалиден: шаг остаётся,
    воздержание не выводится."""
    a, llm, _, _, _ = setup
    a.action_check = True

    def verify(model, user):
        ids = claim_ids(user, "Проверить долг с плавающей ставкой.")
        return {"issues": [],
                "action_verdicts": [{"id": ids[0], "status": "refuted", "verdict": "keep",
                                     "reason": "противоречивый ответ модели"}]}

    llm.hooks["verify"] = verify
    ins = run_insight(a)
    assert len(ins["actions"]) == 1


@pytest.mark.parametrize(("text", "supported"), [
    ("На 30.10.2026 ставка была 10,50%.", True),
    ("На 31.10.2026 ставка была 10,5%.", False),
    ("На 30 октября ставка была 10,5%.", True),
    ("На 31 октября ставка была 10,5%.", False),
    ("Ставка составляет 30%.", False),
    ("Ставка составляет 0,5%.", False),
    ("Ставка составляет 5%.", False),
    ("Компания получила 10,5 ₽.", False),
    ("Проверить в 1–2 этапа.", True),
])
def test_numeric_evidence_keeps_dates_and_units(text, supported):
    from app.claims import Sources, check_insight

    sources = Sources()
    sources.add("news:1", "Ставка на 2026-10-30 составила 10,5%.")
    insight, _ = check_insight({"what_happened": [
        {"kind": "fact", "sources": ["news:1"], "text": text}]}, sources)
    assert bool(insight["what_happened"]) == supported


def test_chat_recovers_numeric_ref_only_from_matching_quantity():
    from app.claims import Sources, refs_with_numbers, unsupported_numbers

    sources = Sources()
    sources.add("news:1", "Дата: 2026-10-30.")
    sources.add("news:2", "Было 30 рублей.")
    sources.add("news:3", "Ставка — 30 процентов.")
    missing = unsupported_numbers("Ставка — 30%.", ["news:1"], sources)
    assert refs_with_numbers(missing, sources, ["news:1"]) == ["news:3"]


@pytest.mark.parametrize(("claim", "supported"), [
    ("Ставка выросла с 10% до 10,5% (+0,5 п.п.).", True),
    ("Ставка выросла с 10% до 10,5% (+5%).", True),
    ("Ставка выросла с 10% до 10,5% (+0,5%).", False),
    ("Ставка выросла с 10% до 11% (+1 п.п.).", False),
    ("Разница ставок: 10,5% − 10% = 0,5 п.п.", True),
    ("Разница ставок: 10,5% − 10% = 10%.", False),
    ("Доля платежей: 25 млн ₽ / 100 млн ₽ × 100 = 25%.", True),
    ("Доля платежей: 25 млрд ₽ / 100 млн ₽ × 100 = 25%.", False),
    ("Доля платежей: 25 млн ₽ / 100 млн ₽ = 25%.", True),
    ("Доля платежей: 25 млн ₽ / 0 млн ₽ = 0%.", False),
    ("Ставка выросла на 0,5 п.п.", True),
    ("Рост составил 5%.", True),
    ("Ставка составляет 5%.", False),
    ("Ставка снизилась на 0,5 п.п.", False),
    ("Ставка составляет 30%.", False),
])
def test_claim_calculation_uses_cited_operands(claim, supported):
    from app.claims import Sources, check_insight
    sources = Sources()
    sources.add("news:1", "Ставка на 2026-10-30 изменилась с 10% до 10,5%. Объём платежей 100 млн ₽, из них 25 млн ₽ одному получателю.")
    raw = {"what_happened": [{"kind": "model", "sources": ["news:1"], "text": claim}]}
    checked, _ = check_insight(raw, sources)
    assert bool(checked["what_happened"]) == supported


def test_market_series_supplies_calculated_points_to_chat():
    from app.claims import Sources, unsupported_numbers
    src = Sources()
    src.market({"indicator": "key_rate", "ref": "market:key_rate",
                "points": [{"date": "2026-10-01", "value": 10}, {"date": "2026-11-01", "value": 10.5}]})
    assert not unsupported_numbers("Ставка выросла на 0,5 п.п.", ["market:key_rate"], src)
    assert unsupported_numbers("Ставка выросла на 0,5%.", ["market:key_rate"], src)


def test_market_decline_has_direction_and_compares_the_same_series():
    from app.claims import Sources, unsupported_numbers
    src = Sources()
    for indicator, start, finish, correct, wrong in [
        ("usd_rub", 100, 90, "Курс снизился на 10%.", "Курс вырос на 10%."),
        ("key_rate", 16, 15, "Ставка снизилась на 1 п.п.", "Ставка выросла на 1 п.п."),
    ]:
        ref = "market:" + indicator
        src.market({"indicator": indicator, "ref": ref,
                    "points": [{"date": "2026-10-01", "value": start}, {"date": "2026-11-01", "value": finish}]})
        assert not unsupported_numbers(correct, [ref], src)
        assert unsupported_numbers(wrong, [ref], src)


def test_computed_percent_supports_rounding_but_cannot_mix_two_reported_changes():
    from app.claims import Sources, unsupported_numbers
    src = Sources()
    src.add("news:1", "В январе выручка выросла с 96 до 101 млн ₽; в июне — с 140 до 130 млн ₽.")
    refs = ["news:1"]
    assert not unsupported_numbers("Выручка выросла с 96 до 101 млн ₽ (≈+5,2%).", refs, src)
    assert unsupported_numbers("Выручка упала с 96 до 101 млн ₽ (≈+5,2%).", refs, src)
    assert unsupported_numbers("Выручка выросла с 96 до 130 млн ₽ (≈+35,4%).", refs, src)
    assert unsupported_numbers("Выручка выросла с 96 до 101 млн ₽ (≈+5,3%).", refs, src)


def test_approximate_money_difference_rounds_in_displayed_units():
    from app.claims import Sources, unsupported_numbers
    src = Sources()
    src.add("news:1", "Выручка 25,36 млн руб., расходы 10 млн руб.")
    assert not unsupported_numbers("25,36 млн руб. − 10 млн руб. ≈ 15,4 млн руб.", ["news:1"], src)
    assert unsupported_numbers("25,36 млн руб. − 10 млн руб. ≈ 15,3 млн руб.", ["news:1"], src)


def test_confirmed_contract_condition_reaches_draft_and_verifier(setup):
    agent, llm, _, _, _ = setup
    fact = {"ref": "feature:clarification.9", "topic": "key_rate", "subject": "Кредит на оборот",
            "statement": "Ставка фиксирована до погашения.", "confirmed_on": "2026-11-29", "valid_until": ""}

    async def emit(_):
        pass

    asyncio.run(agent.insight({**REQ, "confirmed_facts": [fact]}, emit))
    for stage in ("draft", "verify"):
        prompts = [user for name, _, user in llm.calls if name == stage]
        assert prompts and any(fact["ref"] in user and fact["statement"] in user for user in prompts)
    assert agent_mod.layer_key({}, {"confirmed_facts": [fact]}, "") != agent_mod.layer_key({}, {}, "")
