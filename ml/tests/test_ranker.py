"""/v1/rank целиком с поддельными эмбеддингами и LLM: статусы, дубли, пересчёт ленты, fallback."""

import asyncio
from datetime import datetime, timedelta, timezone

import numpy as np
import pytest

from app.classifier import Classifier, ClassifyFailed, ClassifyUnavailable, validate
from app.llm import Budget, LLMError, LLMUnavailable, Usage
from app.dedup import SYSTEM as DEDUP_SYSTEM
from app.dedup import DedupConfig, Deduper
from app.ranker import Ranker
from app.scoring import SemanticRange
from app.stories import StoryIndex


class FakeEmbedder:
    """Тексты про ставку — один вектор, про футбол — другой, остальное — третий."""

    def __init__(self):
        self.texts = []

    async def embed(self, texts):
        self.texts += texts
        out = []
        for t in texts:
            v = np.zeros(4, dtype=np.float32)
            t = t.lower()
            v[0 if "ставк" in t else 1 if "футбол" in t else 2] = 1
            out.append(v)
        return np.asarray(out)


class FakeLLM:
    configured = True

    def __init__(self, fail=False, no_facts=False):
        self.fail, self.no_facts, self.calls = fail, no_facts, 0

    async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None, temperature=0.0):
        self.calls += 1
        if self.fail:
            err = LLMError("down")
            err.usage = Usage(model, 10, 0, 0.01)
            raise err
        if system == DEDUP_SYSTEM:  # кандидат в дубли есть только у перепечаток в этих тестах
            return {"duplicate_of": 1}, Usage(model, 200, 5, 0.001)
        if "футбол" in user.lower():
            raw = {"relevant": False, "event_type": "other", "factors": [], "importance": 0}
        else:
            raw = {"relevant": True, "event_type": "monetary_policy", "factors": ["key_rate", "nonsense"],
                   "markets": ["finance", "nonsense"], "countries": ["КНР", "Россия"], "currencies": ["cny", "RUB"],
                   "importance": 0.9,
                   "entities": [{"name": "Банк России", "type": "regulator"}, {"name": "Банк России", "type": "x"}],
                   "key_facts": [] if self.no_facts else ["Ставка сохранена на уровне 14%."]}
        return raw, Usage(model, 500, 100, 0.01)


PROFILE = {"company_id": "C1", "hash": "h1", "text": "Компания с кредитами, чувствительна к ставке",
           "features": {"company_id": "C1", "exposures": [{"factor": "key_rate", "weight": 1, "reasons": ["кредиты"]}]}}


def make(llm, budget_rub=100):
    emb = FakeEmbedder()
    budget = Budget(budget_rub)
    clf = Classifier(llm, budget, "m1", "m2", geo=True)
    dedup = Deduper(StoryIndex(timedelta(hours=72)), llm, budget, ["m1"], DedupConfig())
    r = Ranker(emb, clf, dedup, SemanticRange(0.4, 0.6))
    return r, emb, budget


def news(i, title, age_h):
    t = datetime.now(timezone.utc) - timedelta(hours=age_h)
    return {"id": i, "title": title, "source": "demo", "trust": 1, "published_at": t.isoformat().replace("+00:00", "Z")}


def run(coro):
    return asyncio.run(coro)


def test_rank_llm():
    r, emb, budget = make(FakeLLM())
    req = {"profiles": [PROFILE], "news": [
        news(1, "Банк России сохранил ключевую ставку на уровне 14%", 3),
        news(2, "ЦБ оставил ключевую ставку без изменений", 1),
        news(3, "Сборная выиграла матч по футболу", 1),
    ]}
    first, dup, football = run(r.rank(req))["results"]
    assert first["status"] == "ranked" and first["duplicate_of"] == 0
    e = first["enrichment"]
    assert e["factors"] == ["key_rate"]  # неизвестный фактор отброшен
    assert e["countries"] == ["КИТАЙ"] and e["currencies"] == ["CNY"]
    # Классы и разделы выводятся из рынка, а не пишутся моделью; неизвестный рынок отброшен.
    assert e["markets"] == ["finance"] and e["okved_divisions"] == [64, 65, 66] and e["okved_sections"] == ["K"]
    assert e["model"] == "m1" and e["prompt_version"] == "rank-v7.3"
    assert e["key_facts"] == ["Ставка сохранена на уровне 14%."]
    assert e["entities"] == [{"name": "Банк России", "type": "regulator"}]  # дубль сущности убран
    assert dup["status"] == "ranked" and dup["duplicate_of"] == 1
    assert football["status"] == "irrelevant" and football["matches"] == []
    roles = {m["user_role"] for m in first["matches"]}
    assert {"treasurer", "cfo"} <= roles
    for m in first["matches"]:
        assert 0 < m["score"] <= 1 and m["score"] == m["breakdown"]["score"]
        assert m["breakdown"]["matched"][0]["ref"] == "feature:exposure.key_rate"
    # разметка — по вызову на новость, плюс проверка перепечатки LLM
    assert budget.calls == 4 and budget.spent_rub == pytest.approx(0.031)

    # Профиль с тем же хэшем не эмбеддится повторно; пересчёт ленты не размечает и не ищет дубль.
    emb.texts = []
    again = news(2, "ЦБ оставил ключевую ставку без изменений", 1)
    again["enrichment"] = e
    (res,) = run(r.rank({"profiles": [PROFILE], "news": [again]}))["results"]
    assert PROFILE["text"] not in emb.texts
    assert res["status"] == "ranked" and res["duplicate_of"] == 0 and res["matches"]
    assert budget.calls == 4


def test_rank_unparsable_answer_fails_only_this_news():
    """Ответ модели не разобрать — ошибка этой новости (backend спишет попытку), разметки правилами нет."""
    llm = FakeLLM(fail=True)
    r, _, budget = make(llm)
    req = {"profiles": [PROFILE], "news": [news(1, "Банк России сохранил ключевую ставку на уровне 14%", 1)]}
    (res,) = run(r.rank(req))["results"]
    assert res["status"] == "failed" and res["error"] and "enrichment" not in res and res["matches"] == []
    assert llm.calls == 2  # основная и запасная модель
    assert budget.spent_rub == pytest.approx(0.02)  # деньги за неудачные попытки учтены


def test_rank_without_key_is_unavailable():
    """Без ключа LLM разметки нет: /v1/rank ответит 503, пачка вернётся в очередь без списания попытки."""
    llm = FakeLLM()
    llm.configured = False
    r, _, _ = make(llm)
    with pytest.raises(ClassifyUnavailable):
        run(r.rank({"profiles": [PROFILE], "news": [news(1, "Банк России сохранил ставку", 1)]}))
    assert llm.calls == 0 and issubclass(ClassifyUnavailable, LLMUnavailable)


def cached_rate_news():
    n = news(101, "Банк России сохранил ключевую ставку на уровне 14%", 1)
    n["enrichment"] = {
        "relevant": True, "event_type": "monetary_policy", "factors": ["key_rate"],
        "markets": [], "okved_sections": [], "okved_divisions": [], "countries": [],
        "currencies": [], "commodities": [], "importance": 0.9,
        "model": "m1", "prompt_version": "rank-v5",
    }
    return n


def test_rescore_keeps_all_ten_concrete_roles():
    """Готовая разметка не должна терять новые роли при пересчёте лент."""
    llm = FakeLLM(fail=True)
    r, _, budget = make(llm)
    n = cached_rate_news()

    (res,) = run(r.rank({"profiles": [PROFILE], "news": [n]}))["results"]

    roles = {m["user_role"] for m in res["matches"] if m["company_id"] == "C1"}
    assert {
        "owner", "ceo", "cfo", "chief_accountant", "treasurer", "commercial_director",
        "procurement_head", "logistics_head", "foreign_trade_head", "hr_director", "c_level", "other",
    } == roles
    assert res["status"] == "ranked" and res["duplicate_of"] == 0
    assert all(0 < m["score"] <= 1 and m["breakdown"]["matched"] for m in res["matches"])
    assert llm.calls == 0 and budget.spent_rub == 0


@pytest.mark.parametrize("requested", [
    ["owner", "ceo", "cfo", "chief_accountant", "treasurer", "commercial", "procurement",
     "logistics_head", "foreign_trade", "hr", "c_level", "other"],
    ["cfo", "commercial", "procurement", "logistics_head", "foreign_trade", "hr"],
])
def test_rank_returns_exact_requested_backend_role_codes(requested):
    llm = FakeLLM(fail=True)
    r, _, budget = make(llm)
    (res,) = run(r.rank({"profiles": [PROFILE], "news": [cached_rate_news()], "roles": requested}))["results"]

    assert [m["user_role"] for m in res["matches"]] == requested
    assert {m["company_id"] for m in res["matches"]} == {"C1"}
    assert llm.calls == 0 and budget.spent_rub == 0


@pytest.mark.parametrize("roles", [["invented"], [], ["cfo", "cfo"], "cfo", None, ["cfo", 3]])
def test_rank_rejects_invalid_requested_roles_before_paid_or_embedding_work(roles):
    llm = FakeLLM()
    r, emb, budget = make(llm)
    with pytest.raises(ValueError, match="roles"):
        run(r.rank({"profiles": [PROFILE], "news": [news(1, "Банк России сохранил ставку", 1)], "roles": roles}))
    assert llm.calls == 0 and emb.texts == [] and budget.spent_rub == 0


def test_rank_route_rejects_unknown_roles_without_external_calls(monkeypatch):
    import httpx
    from app.main import app

    llm = FakeLLM()
    r, emb, budget = make(llm)
    monkeypatch.setattr(app.state, "c", {"ranker": r, "rank_budget": budget}, raising=False)

    async def request():
        async with httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://test") as client:
            return await client.post("/v1/rank", json={"profiles": [PROFILE], "news": [], "roles": ["invented"]})

    response = run(request())
    assert response.status_code == 400 and "roles" in response.json()["error"]
    assert llm.calls == 0 and emb.texts == []


@pytest.mark.parametrize(("role", "title", "topic"), [
    ("commercial_director", "коммерческий директор", "условия продажи"),
    ("procurement_head", "руководитель закупок", "условия закупок"),
    ("logistics_head", "руководитель логистики", "ограничения доставки"),
    ("foreign_trade_head", "руководитель ВЭД", "внешнеторговые правила"),
    ("hr_director", "HR-директор", "расходы на персонал"),
    ("commercial", "коммерческий директор", "условия продажи"),
    ("procurement", "руководитель закупок", "условия закупок"),
    ("foreign_trade", "руководитель ВЭД", "внешнеторговые правила"),
    ("hr", "HR-директор", "расходы на персонал"),
])
def test_analysis_context_keeps_concrete_role(role, title, topic):
    """В запросе разбора роль не подменяется общим «сотрудник компании»."""
    from app.agent import Agent, AgentModels
    from app.analytics import AnalyticsIndex

    agent = Agent(FakeLLM(fail=True), Budget(0), AnalyticsIndex(FakeEmbedder()), AgentModels([], [], [], []))
    context = agent._context({"ref": "news:101"}, PROFILE, {}, ["key_rate"], role)

    assert title in context and topic in context


def test_full_text_and_no_facts_fallback():
    llm = FakeLLM(no_facts=True)
    r, _, _ = make(llm)
    n = news(1, "Банк России сохранил ключевую ставку на уровне 14%", 1)
    n["summary"] = "Регулятор оставил ставку без изменений. Следующее заседание в декабре."
    n["body"] = "Начало. " + "Длинный текст. " * 1000 + "КОНЕЦ_ТЕКСТА"
    sent = []
    orig = llm.chat_json

    async def spy(model, system, user, **kw):
        sent.append(user)
        return await orig(model, system, user, **kw)

    llm.chat_json = spy
    (res,) = run(r.rank({"profiles": [PROFILE], "news": [n]}))["results"]
    assert len(sent) == 1 and "КОНЕЦ_ТЕКСТА" in sent[0]  # один вызов, новость целиком
    e = res["enrichment"]
    assert res["status"] == "ranked" and e["factors"] == ["key_rate"] and e["model"] == "m1"
    # Модель не выписала факты — фактов нет: копия лида выдавала бы себя за выписанные моделью.
    assert e["key_facts"] == []


def test_rank_budget_exhausted():
    """Лимит разметки исчерпан — пачка целиком откладывается до сброса лимита, а не размечается правилами."""
    llm = FakeLLM()
    r, _, budget = make(llm, budget_rub=0)
    req = {"profiles": [PROFILE], "news": [news(1, "Банк России сохранил ключевую ставку", 1),
                                           news(2, "Сборная выиграла матч по футболу", 1)]}
    with pytest.raises(ClassifyUnavailable):
        run(r.rank(req))
    assert llm.calls == 0


def test_validate_irrelevant_drops_factors():
    e = validate({"relevant": False, "factors": ["fx"], "key_facts": ["x"], "importance": 5, "event_type": "?"}, "m")
    assert e["factors"] == [] and e["key_facts"] == [] and e["importance"] == 1.0 and e["event_type"] == "other"
    for k in ("okved_sections", "okved_divisions", "countries", "currencies", "commodities", "entities"):
        assert e[k] == []
    assert e["impact"] == ""


def test_impact_before_relevant():
    from app.classifier import SCHEMA, SYSTEM
    # Модель сначала называет механизм влияния, потом решает relevant: порядок в схеме и в промпте.
    assert list(SCHEMA["properties"])[:2] == ["impact", "relevant"] and SCHEMA["required"][:2] == ["impact", "relevant"]
    assert SYSTEM.index("- impact:") < SYSTEM.index("- relevant")
    e = validate({"impact": "  экономических последствий в тексте нет ", "relevant": False}, "m")
    assert e["impact"] == "экономических последствий в тексте нет" and not e["relevant"]


class DedupLLM:
    configured = True

    def __init__(self, answer=None, fail=False):
        self.answer, self.fail, self.prompts = answer, fail, []

    async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None, temperature=0.0):
        self.prompts.append(user)
        if self.fail:
            raise LLMError("down")
        return {"duplicate_of": self.answer}, Usage(model, 300, 5, 0.004)


def vec(cos):
    """Единичный вектор с заданным косинусом к оси x."""
    return np.asarray([cos, (1 - cos ** 2) ** 0.5, 0, 0], dtype=np.float32)


def run_dedup(llm, cos, budget_rub=100):
    budget = Budget(budget_rub)
    d = Deduper(StoryIndex(timedelta(hours=72)), llm, budget, ["g"], DedupConfig())
    now = datetime.now(timezone.utc)

    async def go():
        await d.assign({"id": 1}, now - timedelta(hours=1), vec(1.0), "ЦБ сохранил ставку 14%", True)
        return await d.assign({"id": 2}, now, vec(cos), "Банк России оставил ставку 14%", True)

    return asyncio.run(go()), d, budget


def test_dedup_high_cosine_still_checked_by_llm():
    # «Курс на 23 октября» и «на 24 октября» — косинус 0,948, но это разные события: решает LLM.
    llm = DedupLLM(answer=0)
    root, d, _ = run_dedup(llm, 0.95)
    assert root == 0 and len(llm.prompts) == 1 and d.stats.llm_calls == 1


def test_dedup_llm_receives_full_body_of_each_article():
    llm = DedupLLM(answer=0)
    dedup = Deduper(StoryIndex(timedelta(hours=72)), llm, Budget(100), ["g"], DedupConfig())
    now = datetime.now(timezone.utc)
    previous_body = "А" * 2400 + "Первый эмитент" + "Б" * 2400
    new_body = "В" * 2400 + "Второй эмитент" + "Г" * 2400

    async def assign():
        await dedup.assign({"id": 1, "body": previous_body}, now - timedelta(hours=1),
                           vec(1.0), "Регистрация облигаций", False)
        return await dedup.assign({"id": 2, "body": new_body}, now,
                                  vec(1.0), "Регистрация облигаций", True)

    assert run(assign()) == 0
    assert len(llm.prompts) == 1
    assert new_body in llm.prompts[0] and previous_body in llm.prompts[0]


def test_dedup_llm_decides_in_band():
    llm = DedupLLM(answer=1)
    root, d, budget = run_dedup(llm, 0.80)
    assert root == 1 and d.stats.llm_duplicates == 1 and budget.spent_rub == pytest.approx(0.004)
    assert "Банк России оставил ставку 14%" in llm.prompts[0] and "1. ЦБ сохранил ставку 14%" in llm.prompts[0]
    root, _, _ = run_dedup(DedupLLM(answer=0), 0.88)  # «другое событие» — даже при высоком косинусе
    assert root == 0
    root, _, _ = run_dedup(DedupLLM(answer=7), 0.80)  # номер вне списка — не дубль
    assert root == 0


def test_dedup_fallback_threshold():
    assert run_dedup(DedupLLM(fail=True), 0.85)[0] == 1  # LLM упала: порог 0,82
    assert run_dedup(DedupLLM(fail=True), 0.80)[0] == 0
    llm = DedupLLM(answer=1)
    root, d, _ = run_dedup(llm, 0.80, budget_rub=0)  # лимит исчерпан — LLM не зовём
    assert root == 0 and llm.prompts == [] and d.stats.fallback == 1
    assert run_dedup(DedupLLM(answer=1), 0.60)[0] == 0  # ниже 0,70 — не кандидат, LLM не нужна


def test_dedup_sees_same_batch_neighbour():
    """Перепечатка в той же пачке склеивается: дубли проверяются по порядку после разметки."""
    r, _, _ = make(FakeLLM())
    req = {"profiles": [PROFILE], "news": [news(1, "Банк России сохранил ключевую ставку", 2),
                                           news(2, "ЦБ сохранил ставку", 1)]}
    first, second = run(r.rank(req))["results"]
    assert first["duplicate_of"] == 0 and second["duplicate_of"] == 1
    assert first["dedup_checked"] and second["dedup_checked"]  # ответ ML окончательный для backend


# --- рынки вместо кодов ОКВЭД

CLIENT_GROUPS = ["17.21", "27.12", "27.90", "33.12", "35.11", "41.20", "42.11", "42.12", "42.21", "42.99", "45.11",
                 "45.19", "45.20", "45.31", "46.21", "46.31", "46.32", "46.33", "46.34", "46.35", "46.38", "46.43",
                 "46.46", "46.49", "46.51", "46.52", "46.69", "46.71", "46.72", "46.73", "46.74", "46.75", "46.90",
                 "47.30", "47.71", "49.4", "49.41", "52.29", "56.10", "62.01", "64.20", "64.91", "64.99", "68.20",
                 "68.3", "71.12", "73.11", "80.20"]  # все группы ОКВЭД 115 клиентов кейса


def test_markets_cover_clients():
    from app.markets import MARKETS, market_matches
    missing = [g for g in CLIENT_GROUPS if not market_matches(g, list(MARKETS))]
    assert missing == []


def test_market_matches_by_group_not_class():
    from app.markets import market_matches
    assert market_matches("46.71.2", ["fuel"]) == ["fuel"]
    assert market_matches("46.21", ["fuel"]) == []  # оптовик зерна — не рынок топлива, хотя тоже класс 46
    assert market_matches("46.21", ["grain", "food"]) == ["grain"]
    assert market_matches("47.71", ["auto"]) == []  # «АвтоВАЗ» не задевает розницу одежды


def test_sector_by_markets():
    from app.scoring import SemanticRange, ScoreInput, score
    now = datetime.now(timezone.utc)
    f = {"okved_code": "46.71.2", "okved_name": "Торговля оптовая моторным топливом", "okved_division": 46,
         "okved_section": "G", "exposures": [], "recipient_sections": {"G": 0.6}}
    sem = SemanticRange(0.45, 0.6)

    def sector(e):
        return score(ScoreInput({"factors": [], "importance": 0.5, **e}, 0.0, 1.0, now), f, "ceo", now, sem)[0]

    fuel = sector({"markets": ["fuel"], "okved_sections": ["B", "C", "D", "G", "H"]})
    assert fuel["components"]["sector"] == 1 and "рынке «нефть, газ, уголь и моторное топливо»" in fuel["reasons"][0]
    # Новость о другом рынке торговли: ни совпадения по разделу G, ни по контрагентам из G.
    other = sector({"markets": ["auto"], "okved_sections": ["C", "G"], "okved_divisions": [29, 45]})
    assert other["components"]["sector"] == 0
    # Старая разметка без рынков — прежнее правило по классу.
    old = sector({"okved_divisions": [46], "okved_sections": ["G"]})
    assert old["components"]["sector"] == 1


def test_llm_unavailable_returns_503():
    from app.classifier import Classifier
    from app.llm import LLMUnavailable

    class DownLLM:
        configured = True

        async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None, temperature=0.0):
            raise LLMUnavailable("HTTP 503")

    c = Classifier(DownLLM(), Budget(100), "m1", "m2")
    with pytest.raises(LLMUnavailable):  # /v1/rank ответит 503, пачка вернётся в очередь
        run(c.classify(news(1, "Банк России сохранил ставку", 1)))

    class BadJSON:
        configured = True

        async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None, temperature=0.0):
            raise LLMError("bad json")

    with pytest.raises(ClassifyFailed):  # ответ не разобрать — ошибка этой новости, а не 503
        run(Classifier(BadJSON(), Budget(100), "m1", "m2").classify(news(1, "Банк России сохранил ставку", 1)))


def test_story_candidates_within_window_both_ways():
    """Окно сюжета — в обе стороны от публикации, как проверка |Δ| ≤ 72 ч в backend: pipeline берёт свежие новости
    первыми, и более ранняя перепечатка приходит позже; новость через неделю — уже другой сюжет."""
    idx = StoryIndex(timedelta(hours=72))
    now = datetime.now(timezone.utc)
    v = np.array([1, 0, 0, 0], dtype=np.float32)
    run(idx.add(1, 1, now - timedelta(hours=1), v, "свежая"))
    run(idx.add(2, 2, now - timedelta(hours=40), v, "ранняя"))
    got = run(idx.candidates(3, now - timedelta(hours=100), v, 0.5, 3))
    assert [c.id for c in got] == [2]  # 60 ч позже — в окне; 99 ч позже — нет


@pytest.mark.parametrize("marker", ["rules-fallback", "rules-stub", "mock", "demo", "prefilter", "provider/legacy-mocked-model", "provider/prefilter-v1"])
def test_rescore_rejects_legacy_template_enrichment_before_external_work(marker):
    llm = FakeLLM()
    ranker, embedder, budget = make(llm)
    item = cached_rate_news()
    item["enrichment"]["model"] = marker
    with pytest.raises(LLMUnavailable, match="Сохранённая разметка"):
        run(ranker.rank({"profiles": [PROFILE], "news": [item]}))
    assert llm.calls == 0 and embedder.texts == [] and budget.calls == 0


def test_rescore_rejects_legacy_prompt_version_with_real_model_name():
    ranker, embedder, budget = make(FakeLLM())
    item = cached_rate_news()
    item["enrichment"].update(model="provider/real-model", prompt_version="rules-v1:llm_error")
    with pytest.raises(LLMUnavailable, match="Сохранённая разметка"):
        run(ranker.rank({"profiles": [PROFILE], "news": [item]}))
    assert embedder.texts == [] and budget.calls == 0


class LinkLLM:
    configured = True

    def __init__(self, link="direct"):
        self.link, self.calls = link, 0

    async def chat_json(self, model, system, user, max_tokens=800, retries=2, schema=None, temperature=0.0):
        self.calls += 1
        return {"link": self.link, "company_fact": "факт", "news_fact": "факт", "channel": "цена"}, \
            Usage(model, 10, 0, 0.001)


def test_rank_link_check_bonus_and_cache():
    """Link-check (LINK_CHECK=1): direct поднимает priority, вердикт кэшируется по (news, company, role)."""
    from app.linkcheck import LINK_BONUS, LinkChecker

    r, _, _ = make(FakeLLM())
    llm = LinkLLM("direct")
    r.linkcheck = LinkChecker(llm, "lm")
    req = {"profiles": [PROFILE], "news": [news(1, "Банк России сохранил ключевую ставку на уровне 14%", 1)]}
    (res,) = run(r.rank(req))["results"]
    assert res["matches"] and all(m.get("link_check") == "direct" for m in res["matches"])
    for m in res["matches"]:
        # priority = feed_priority(score, reasons) + LINK_BONUS["direct"]
        assert m["priority"] > m["score"] or m["priority"] > m["score"] + LINK_BONUS["direct"] - 0.16
    n_calls = llm.calls
    assert n_calls == len(res["matches"])  # по одной проверке на (новость, компания, роль)

    # Повторный пересчёт ленты: вердикты из кэша, LLM не зовём.
    again = news(1, "Банк России сохранил ключевую ставку на уровне 14%", 1)
    again["enrichment"] = res["enrichment"]
    run(r.rank({"profiles": [PROFILE], "news": [again]}))
    assert llm.calls == n_calls


def test_rank_link_check_none_has_no_bonus():
    from app.linkcheck import LinkChecker

    r, _, _ = make(FakeLLM())
    r.linkcheck = LinkChecker(LinkLLM("none"), "lm")
    (res,) = run(r.rank({"profiles": [PROFILE],
                         "news": [news(1, "Банк России сохранил ключевую ставку на уровне 14%", 1)]}))["results"]
    assert all(m.get("link_check") == "none" for m in res["matches"])
    from app.priority import feed_priority
    m = res["matches"][0]
    assert m["priority"] == feed_priority(m["score"], m["priority_reasons"])
