"""Предварительная оценка: один платный batch, основания из своей новости и профиля."""

import asyncio
import copy
import json

import pytest

from app import assessment as assessment_mod
from app.agent import Agent, AgentError, AgentModels
from app.assessment import QuickAssessment
from app.llm import Budget, LLMUnavailable, Usage


def request(n=1):
    return {"run_id": 1, "company_id": "C1", "user_role": "cfo",
            "tools": {"base_url": "http://tools", "token": "test"},
            "profile": {"ref": "feature:profile", "company_id": "C1",
                        "text": "Оптовая торговля топливом; кредиты",
                        "features": {"products": ["loan"], "okved_name": "Торговля топливом",
                                     "exposures": [{"factor": "key_rate", "weight": 0.8,
                                                    "reasons": ["есть кредиты"]}]}},
            "items": [{"story_id": i, "news": {"ref": f"news:{i + 100}", "id": i + 100,
                       "title": f"ЦБ сохранил ставку 14%: сообщение {i}",
                       "summary": "Решение   принято на заседании.", "body": "Стоимость кредитов остаётся высокой.",
                       "enrichment": {"factors": ["key_rate"], "key_facts": ["Ставка 14%"]}},
                       "relevance": {"link": "direct", "score": 0.999, "components": {"semantic": 0.777},
                                     "reasons": ["У компании есть кредиты"],
                                     "matched": [{"factor": "key_rate", "title": "Стоимость долга",
                                                  "weight": 0.8, "ref": "feature:exposure.key_rate",
                                                  "reasons": ["есть кредиты"]}]}}
                      for i in range(1, n + 1)]}


def relation(item, feature="feature:products", feature_quote="Продукты банка: кредиты"):
    return {"text": "Ключевая ставка влияет на стоимость кредитования компании.", "kind": "model",
            "sources": [item["news"]["ref"], feature], "news_quote": item["news"]["title"],
            "feature_quote": feature_quote}


def unrelated(reason="Связь с деятельностью компании не установлена."):
    return {"story_id": 1, "tone": "unknown", "reason": reason,
            "relation_status": "unconfirmed", "relation_basis": [],
            "uncertainty": "relation_unconfirmed", "missing_conditions": [], "risks": [], "opportunities": []}


def result(item):
    return {"story_id": item["story_id"], "tone": "risk", "reason": "Ставка влияет на стоимость долга компании.",
            "relation_status": "confirmed", "relation_basis": [relation(item)],
            "uncertainty": "", "missing_conditions": [],
            "risks": [{"text": "Кредиты компании могут оставаться дорогими; условия её долга нужно уточнить.",
                       "kind": "model", "sources": [item["news"]["ref"], "feature:products"],
                       "news_quote": "Решение принято на заседании."}], "opportunities": []}


class FakeLLM:
    configured = True

    def __init__(self, raw=None, error=None):
        self.raw, self.error, self.calls = raw, error, []

    async def chat_json(self, model, system, user, max_tokens=800, **_kw):
        self.calls.append((model, system, json.loads(user), max_tokens))
        if self.error:
            raise self.error
        items = json.loads(user)["items"]
        return self.raw or {"results": [result(item) for item in items]}, Usage(model, 100, 50, 0.05)


class FakeTools:
    def __init__(self, access):
        self.steps = []
        self.http = self

    async def aclose(self):
        pass

    async def get(self, *args, **kwargs):
        pytest.fail("quick assessment must not fetch tools, bank analytics or embeddings")

    async def log_step(self, *args, **kwargs):
        self.steps.append(args)


@pytest.fixture
def setup(monkeypatch):
    tools = FakeTools({})
    monkeypatch.setattr(assessment_mod, "Tools", lambda _: tools)

    def create(raw=None, budget=None, error=None):
        llm = FakeLLM(raw, error)
        agent = Agent(llm, budget or Budget(100), None, AgentModels(["p"], ["draft"], ["v"], ["c"]))
        return QuickAssessment(agent), llm, agent.budget, tools

    return create


def test_nine_news_one_paid_call_and_role_profile_grounding(setup):
    q, llm, budget, tools = setup()
    res = asyncio.run(q.assess(request(9)))
    assert len(llm.calls) == 1
    assert len(res["results"]) == 9
    assert all(r["tone"] == "risk" and r["model"] == "draft" and r["prompt_version"] == "impact-v3.1"
               for r in res["results"])
    assert all(r["relation_status"] == "confirmed" and len(r["relation_basis"]) == 1
               and r["uncertainty"] == "" and r["missing_conditions"] == [] for r in res["results"])
    assert budget.snapshot()["calls"] == 1 and budget.snapshot()["spent_rub"] == 0.05
    _, system, prompt, tokens = llm.calls[0]
    assert "финансовый директор" in prompt["role"]
    assert prompt["profile_sources"]["feature:products"] == "Продукты банка: кредиты"
    serialized = json.dumps(prompt, ensure_ascii=False)
    assert all(word not in serialized for word in ('"weight"', '"components"', '"score"', "0.999", "0.777", "вес 0,8"))
    assert tokens == 300 + 900 * 9 and "предварительную" in system
    assert any(step[0] == "llm" for step in tools.steps)
    assert any("время:" in step[2] for step in tools.steps if step[0] == "final")


@pytest.mark.parametrize("mutation", [
    lambda r: r.update(user_role="invented"),
    lambda r: r.update(user_role=3),
    lambda r: r.update(items=[]),
    lambda r: r.update(items=request(13)["items"]),
    lambda r: r["items"].append(copy.deepcopy(r["items"][0])),
    lambda r: r["profile"].update(company_id="OTHER"),
    lambda r: r["items"][0]["news"].update(ref="news:999"),
])
def test_invalid_requests_spend_nothing(setup, mutation):
    q, llm, budget, _ = setup()
    req = request()
    mutation(req)
    with pytest.raises(ValueError):
        asyncio.run(q.assess(req))
    assert llm.calls == [] and budget.snapshot()["calls"] == 0


def test_canonical_role_alias(setup):
    q, llm, _, _ = setup()
    req = request()
    req["user_role"] = "procurement"
    asyncio.run(q.assess(req))
    assert "руководитель закупок" in llm.calls[0][2]["role"]


@pytest.mark.parametrize("mutation", [
    lambda c: c.update(sources=["news:101"]),
    lambda c: c.update(sources=["feature:products"]),
    lambda c: c.update(sources=["news:101", "feature:absent"]),
    lambda c: c.update(sources=["news:101", "feature:products", "news:102"]),
    lambda c: c.update(sources=["news:102", "feature:products"]),
    lambda c: c.update(news_quote="ЦБ снизил ставку до 10%"),
    lambda c: c.update(kind="fact"),
    lambda c: c.update(text="a" * 801),
])
def test_unconfirmed_claims_are_unknown_not_colored(setup, mutation):
    row = result(request()["items"][0])
    mutation(row["risks"][0])
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["tone"] == "unknown" and got["risks"] == got["opportunities"] == []
    assert "подтвердить" in got["reason"]
    assert got["relation_status"] == "confirmed" and len(got["relation_basis"]) == 1
    assert got["uncertainty"] == "evidence_unavailable" and got["missing_conditions"] == []


def test_other_story_quote_rejected_even_with_own_ref(setup):
    req = request(2)
    rows = [result(item) for item in req["items"]]
    rows[0]["risks"][0]["news_quote"] = req["items"][1]["news"]["title"]
    q, _, _, _ = setup({"results": rows})
    got = asyncio.run(q.assess(req))["results"]
    assert got[0]["tone"] == "unknown" and got[1]["tone"] == "risk"


@pytest.mark.parametrize("ids", [[], [1], [1, 1], [1, 999], [1, 2, 3]])
def test_missing_duplicate_or_foreign_story_ids_make_only_those_stories_unknown(setup, ids):
    """Строка без сюжета, с повтором или чужим сюжетом никому не приписывается: unknown — только у события без
    однозначной строки, остальные оценки пачки остаются (раньше — 502 на все 12 событий)."""
    rows = [{**result(request()["items"][0]), "story_id": sid} for sid in ids]
    q, _, _, _ = setup({"results": rows})
    got = asyncio.run(q.assess(request(2)))["results"]
    assert [g["story_id"] for g in got] == [1, 2]
    assert got[0]["tone"] == ("risk" if ids.count(1) == 1 else "unknown")
    assert got[1]["tone"] == "unknown" and got[1]["model"] == "draft"  # строка 2 — чужие ссылки или её нет


def test_bad_row_format_makes_only_its_story_unknown(setup):
    req = request(2)
    rows = [result(item) for item in req["items"]]
    rows[1]["tone"] = "opportunity"  # знак не совпадает с выводами
    q, _, _, _ = setup({"results": rows})
    got = asyncio.run(q.assess(req))["results"]
    # Строка с неверным знаком — unknown только у своего события, с объяснением в reason.
    assert got[0]["tone"] == "risk" and got[1]["tone"] == "unknown" and got[1]["reason"].strip()


def test_results_not_a_list_is_service_error(setup):
    q, _, _, _ = setup({"results": "нет"})
    with pytest.raises(AgentError, match="формат"):
        asyncio.run(q.assess(request()))


@pytest.mark.parametrize("guard", ["none", "manual", "empty_profile"])
def test_insufficient_basis_unknown_without_paid_call(setup, guard):
    q, llm, _, _ = setup()
    req = request()
    if guard == "none":
        req["items"][0]["relevance"]["link"] = "none"
    elif guard == "manual":
        req["items"][0]["news"]["enrichment"]["model"] = "manual-input"
    else:
        req["profile"].update(text="", features={})
    got = asyncio.run(q.assess(req))["results"][0]
    assert got["tone"] == "unknown" and got["risks"] == got["opportunities"] == []
    assert got["reason"] and got["prompt_version"] == "impact-v3.1" and not llm.calls
    assert got["relation_status"] == "unconfirmed" and got["relation_basis"] == []
    assert got["uncertainty"] == ("relation_unconfirmed" if guard == "none" else "evidence_unavailable")
    assert got["missing_conditions"] == []


def test_model_can_refuse_to_force_influence(setup):
    row = {**result(request()["items"][0]), "tone": "unknown", "reason": "Условия кредита компании неизвестны.",
           "uncertainty": "conditions_unknown", "missing_conditions": ["Тип ставки кредита"],
           "risks": [], "opportunities": []}
    q, llm, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["tone"] == "unknown" and got["reason"] == row["reason"] and len(llm.calls) == 1


def test_shared_insight_budget_blocks_before_llm(setup):
    q, llm, _, _ = setup(budget=Budget(0))
    with pytest.raises(AgentError, match="дневной лимит"):
        asyncio.run(q.assess(request()))
    assert llm.calls == []


def test_upstream_error_never_becomes_unknown(setup):
    q, llm, _, _ = setup(error=LLMUnavailable("offline"))
    with pytest.raises(AgentError, match="не отвечает"):
        asyncio.run(q.assess(request()))
    assert len(llm.calls) == 1


@pytest.mark.parametrize("case", ["parent_market", "unknown_fx_sign"])
def test_prompt_preserves_specificity_and_refuses_unsupported_mixed_scenarios(setup, case):
    """Проверяет переданные LLM ограничения и данные; смысл живого ответа требует отдельного benchmark."""
    req = request()
    req["profile"] = {
        "ref": "feature:profile", "company_id": "C1",
        "text": "Оптовая торговля рыбой и морепродуктами",
        "features": {"okved_code": "46.38.1", "okved_name": "Торговля оптовая рыбой, ракообразными и моллюсками",
                     "fts_countries": ["ПЕРУ", "ЧИЛИ", "ДАНИЯ"],
                     "exposures": [{"factor": "agro_food", "weight": 1.0,
                                    "reasons": ["Рынок продовольствия"]},
                                   {"factor": "fx", "weight": 0.8,
                                    "reasons": ["Страны внешней торговли известны, валюты не подтверждены"]}]}}
    item = req["items"][0]
    if case == "parent_market":
        item["news"].update(title="Импорт цитрусовых вырос", summary="Предложение мандаринов увеличилось.", body="",
                            enrichment={"factors": ["agro_food"], "impact": "Рост предложения цитрусовых"})
        item["relevance"].update(matched=[{"factor": "agro_food", "ref": "feature:exposure.agro_food",
                                          "reasons": ["Рынок продовольствия"]}])
        reason = "Связь рынка цитрусовых с торговлей рыбой и морепродуктами не подтверждена."
    else:
        item["news"].update(title="Рубль укрепился к доллару", summary="Курс доллара снизился.", body="",
                            enrichment={"factors": ["fx"], "currencies": ["USD"]})
        item["relevance"].update(link="conditional", unknowns=["Неизвестны направление торговли и валюты расчётов"])
        reason = "Направление торговли и валюты расчётов неизвестны; знак влияния определить нельзя."
    q, llm, _, _ = setup({"results": [unrelated(reason)]})
    got = asyncio.run(q.assess(req))["results"][0]
    assert got["tone"] == "unknown" and got["risks"] == got["opportunities"] == []
    assert len(llm.calls) == 1
    _, system, prompt, _ = llm.calls[0]
    assert "не расширяй" in system.lower() and "Близкий родительский рынок" in system
    assert "feature:exposure.*" in system and "не\nзаменяют конкретного основания" in system
    assert "Если неизвестное условие может перевернуть знак влияния" in system
    assert "mixed не означает незнание знака" in system
    assert "Классифицируй uncertainty явно" in system
    assert "новость об укреплении\nвалюты не обосновывает риск её ослабления" in system
    assert "46.38.1" in prompt["profile_sources"]["feature:okved"]
    assert prompt["items"][0]["news"]["title"] == item["news"]["title"]
    if case == "unknown_fx_sign":
        assert prompt["items"][0]["relevance"]["unknowns"] == item["relevance"]["unknowns"]


def test_supported_mixed_keeps_two_consequences_of_the_same_event(setup):
    req = request()
    req["profile"]["text"] = "Кредит и депозит с плавающими ставками, привязанными к ключевой ставке"
    req["profile"]["features"]["products"] = ["loan", "deposit"]
    req["items"][0]["news"].update(title="ЦБ снизил ставку", summary="ЦБ снизил ставку на один процентный пункт.")
    row = {"story_id": 1, "tone": "mixed", "reason": "Снизятся расходы на кредит и доход по депозиту.",
           "relation_status": "confirmed", "relation_basis": [relation(req["items"][0], "feature:profile",
                                                                        req["profile"]["text"])],
           "uncertainty": "", "missing_conditions": [],
           "risks": [{"text": "Доход по депозиту с плавающей ставкой может сократиться.", "kind": "model",
                      "sources": ["news:101", "feature:profile"], "news_quote": "ЦБ снизил ставку"}],
           "opportunities": [{"text": "Расходы по кредиту с плавающей ставкой могут снизиться.", "kind": "model",
                              "sources": ["news:101", "feature:profile"], "news_quote": "ЦБ снизил ставку"}]}
    q, llm, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(req))["results"][0]
    assert got["tone"] == "mixed" and len(got["risks"]) == len(got["opportunities"]) == 1
    assert len(llm.calls) == 1


def test_broad_profile_inclusion_preserves_exact_scope_and_unknown_is_a_data_gap(setup):
    req = request()
    exact = "Торговля оптовая прочими пищевыми продуктами, включая рыбу, ракообразных и моллюсков"
    req["profile"]["text"] = exact
    req["profile"]["features"] = {
        "okved_code": "46.38", "okved_name": exact,
        "exposures": [{"factor": "agro_food", "weight": 1.0, "reasons": ["Рынок продовольствия"]}]}
    req["items"][0]["news"].update(title="Импорт цитрусовых вырос", summary="Предложение мандаринов увеличилось.")
    reason = "Ассортимент компании не указан; влияние на закупки или продажи цитрусовых не подтверждено."
    q, llm, _, _ = setup({"results": [unrelated(reason)]})
    got = asyncio.run(q.assess(req))["results"][0]
    assert got["tone"] == "unknown" and got["reason"] == reason
    assert got["risks"] == got["opportunities"] == [] and got["prompt_version"] == "impact-v3.1"
    assert len(llm.calls) == 1
    _, system, prompt, _ = llm.calls[0]
    assert prompt["profile_sources"]["feature:profile"] == exact
    assert exact in prompt["profile_sources"]["feature:okved"]
    assert "«включая X» не означает «только X»" in system
    assert "другие пищевые продукты тоже входят в его\nобъём" in system
    assert "Отсутствие подтверждения предметной связи не означает подтверждённого отсутствия связи" in system
    assert "не превращай нехватку данных в отрицательный факт" in system
    assert "только рыбой" not in got["reason"] and "не торгует" not in got["reason"]


@pytest.mark.parametrize("mutation", [
    lambda r: r.pop("relation_status"),
    lambda r: r.update(relation_status="unchecked"),
    lambda r: r.pop("relation_basis"),
    lambda r: r.update(relation_basis=[]),
    lambda r: r.update(relation_basis=[r["relation_basis"][0]] * 2),
    lambda r: r.update(relation_basis={}),
    lambda r: r.update(relation_basis=[None]),
    lambda r: r["relation_basis"][0].update(text=""),
    lambda r: r["relation_basis"][0].update(kind="fact"),
    lambda r: r["relation_basis"][0].update(news_quote="Выдуманная новость"),
    lambda r: r["relation_basis"][0].update(feature_quote="У компании договор с ЦБ"),
    lambda r: r["relation_basis"][0].update(feature_quote="  "),
    lambda r: r["relation_basis"][0].pop("feature_quote"),
    lambda r: r["relation_basis"][0].update(feature_quote="Торговля топливом"),
    lambda r: r["relation_basis"][0].update(sources=["news:101"]),
    lambda r: r["relation_basis"][0].update(sources=["feature:products"]),
    lambda r: r["relation_basis"][0].update(sources=["news:102", "feature:products"]),
    lambda r: r["relation_basis"][0].update(sources=["news:101", "feature:absent"]),
    lambda r: r["relation_basis"][0].update(sources=["news:101", "feature:products", "news:102"]),
    lambda r: r["relation_basis"][0].update(sources=["news:101", "feature:products", "feature:products"]),
])
def test_invalid_relation_never_becomes_confirmed_even_with_valid_consequences(setup, mutation):
    row = result(request()["items"][0])
    mutation(row)
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["tone"] == "unknown" and got["relation_status"] == "unconfirmed"
    assert got["uncertainty"] == "evidence_unavailable"
    assert got["relation_basis"] == got["risks"] == got["opportunities"] == got["missing_conditions"] == []


def test_relation_quote_from_other_story_rejected_without_contaminating_batch(setup):
    req = request(2)
    rows = [result(item) for item in req["items"]]
    rows[0]["relation_basis"][0]["news_quote"] = req["items"][1]["news"]["title"]
    q, llm, _, _ = setup({"results": rows})
    got = asyncio.run(q.assess(req))["results"]
    assert got[0]["relation_status"] == "unconfirmed" and got[0]["uncertainty"] == "evidence_unavailable"
    assert got[1]["relation_status"] == "confirmed" and got[1]["tone"] == "risk"
    assert len(llm.calls) == 1


def test_legacy_json_with_valid_claims_is_not_promoted_to_v3_relation(setup):
    row = result(request()["items"][0])
    for field in ("relation_status", "relation_basis", "uncertainty", "missing_conditions"):
        del row[field]
    row["prompt_version"] = "impact-v2"
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["relation_status"] == "unconfirmed" and got["uncertainty"] == "evidence_unavailable"
    assert got["tone"] == "unknown" and got["relation_basis"] == []


@pytest.mark.parametrize("uncertainty", ["relation_unconfirmed", "evidence_unavailable"])
def test_unconfirmed_relation_preserves_explicit_uncertainty_without_reason_heuristics(setup, uncertainty):
    row = unrelated("Условия кредита неизвестны; риск возможен; связь подтверждена.")
    row["uncertainty"] = uncertainty
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["relation_status"] == "unconfirmed" and got["uncertainty"] == uncertainty
    assert got["reason"] == row["reason"]


@pytest.mark.parametrize("mutation", [
    lambda r: r.update(uncertainty="relation_unconfirmed"),
    lambda r: r.update(uncertainty=""),
    lambda r: r.pop("uncertainty"),
    lambda r: r.update(missing_conditions=[]),
    lambda r: r.update(missing_conditions=[" "]),
    lambda r: r.update(missing_conditions=[None]),
    lambda r: r.update(missing_conditions=["a", "b", "c", "d"]),
    lambda r: r.update(missing_conditions="Тип ставки"),
    lambda r: r.pop("missing_conditions"),
    lambda r: r.update(risks=[result(request()["items"][0])["risks"][0]]),
])
def test_invalid_unknown_conditions_preserve_only_verified_relation(setup, mutation):
    row = {**result(request()["items"][0]), "tone": "unknown", "uncertainty": "conditions_unknown",
           "missing_conditions": ["Тип ставки"], "risks": [], "opportunities": []}
    mutation(row)
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["tone"] == "unknown" and got["relation_status"] == "confirmed"
    assert got["uncertainty"] == "evidence_unavailable" and len(got["relation_basis"]) == 1
    assert got["missing_conditions"] == got["risks"] == got["opportunities"] == []


@pytest.mark.parametrize("mutation", [
    lambda r: r.update(uncertainty="conditions_unknown"),
    lambda r: r.update(missing_conditions=["Тип ставки"]),
    lambda r: r.update(tone="mixed"),
    lambda r: r.update(tone="invalid"),
    lambda r: r.update(risks=[]),
    lambda r: r.pop("risks"),
    lambda r: r.update(opportunities=None),
])
def test_invalid_directional_contract_preserves_verified_relation(setup, mutation):
    row = result(request()["items"][0])
    mutation(row)
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["tone"] == "unknown" and got["relation_status"] == "confirmed"
    assert got["uncertainty"] == "evidence_unavailable" and len(got["relation_basis"]) == 1
    assert got["missing_conditions"] == got["risks"] == got["opportunities"] == []


def test_verified_relation_and_conditions_are_preserved_without_reason_parsing(setup):
    row = {**result(request()["items"][0]), "tone": "unknown", "uncertainty": "conditions_unknown",
           "reason": "Связь отсутствует в тексте этого пояснения.",
           "missing_conditions": ["  Тип ставки кредита  ", "Срок пересмотра"], "risks": [], "opportunities": []}
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["relation_status"] == "confirmed" and got["uncertainty"] == "conditions_unknown"
    assert got["missing_conditions"] == ["Тип ставки кредита", "Срок пересмотра"]
    assert got["reason"] == row["reason"]


def test_relation_feature_quote_can_use_one_of_multiple_cited_features(setup):
    row = result(request()["items"][0])
    row["relation_basis"][0]["sources"].append("feature:profile")
    row["relation_basis"][0]["feature_quote"] = "Оптовая   торговля топливом; кредиты"
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["relation_status"] == "confirmed"
    assert got["relation_basis"][0]["feature_quote"] == "Оптовая торговля топливом; кредиты"


@pytest.mark.parametrize("profile_text,headline,channel", [
    ("Оптовая торговля топливом", "Оптовые цены топлива выросли", "Рост цен топлива повышает стоимость закупки для продавца топлива."),
    ("Производство стальных труб", "Спрос на стальные трубы вырос", "Рост спроса на трубы затрагивает сбыт производителя труб."),
    ("Кредит с плавающей ставкой", "ЦБ повысил ставку", "Повышение ставки увеличивает стоимость долга с плавающей ставкой."),
    ("Экспортёр рыбной продукции", "Введена обязательная маркировка экспортной рыбной продукции",
     "Требование маркировки затрагивает регуляторную обязанность экспортёра рыбной продукции."),
])
def test_market_channel_does_not_require_company_name_or_direct_contract(setup, profile_text, headline, channel):
    """Контракт пропускает рыночный канал; это не проверка смысла ответа реальной модели."""
    req = request()
    req["profile"]["text"] = profile_text
    item = req["items"][0]
    item["news"].update(title=headline, summary="", body="")
    row = {**result(item), "tone": "unknown", "uncertainty": "conditions_unknown",
           "missing_conditions": ["Объём затронутой операции"], "risks": []}
    row["relation_basis"] = [{**relation(item, "feature:profile", profile_text), "text": channel}]
    q, llm, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(req))["results"][0]
    assert got["relation_status"] == "confirmed" and got["uncertainty"] == "conditions_unknown"
    assert got["relation_basis"][0]["text"] == channel
    system = llm.calls[0][1]
    assert "Не требуй прямой контракт для рыночного канала" in system
    assert "Совпадение страны само по себе не подтверждает" in system


@pytest.mark.parametrize("mutation", [
    lambda r: r.update(relation_basis=[relation(request()["items"][0])]),
    lambda r: r.update(tone="risk"),
    lambda r: r.update(uncertainty="conditions_unknown"),
    lambda r: r.update(missing_conditions=["Валюта"]),
    lambda r: r.update(risks=[result(request()["items"][0])["risks"][0]]),
    lambda r: r.pop("relation_basis"),
    lambda r: r.pop("missing_conditions"),
])
def test_malformed_unconfirmed_contract_never_recovers_relation_or_sign(setup, mutation):
    row = unrelated()
    mutation(row)
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["relation_status"] == "unconfirmed" and got["tone"] == "unknown"
    assert got["uncertainty"] == "evidence_unavailable"
    assert got["relation_basis"] == got["missing_conditions"] == got["risks"] == got["opportunities"] == []


def test_valid_evidence_unavailable_preserves_verified_relation(setup):
    row = {**result(request()["items"][0]), "tone": "unknown", "uncertainty": "evidence_unavailable",
           "risks": []}
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["relation_status"] == "confirmed" and got["uncertainty"] == "evidence_unavailable"
    assert got["missing_conditions"] == [] and got["relation_basis"][0] == row["relation_basis"][0]


def test_relation_news_quote_cannot_be_sourced_only_from_enrichment(setup):
    row = result(request()["items"][0])
    row["relation_basis"][0]["news_quote"] = "Ставка 14%"
    q, _, _, _ = setup({"results": [row]})
    got = asyncio.run(q.assess(request()))["results"][0]
    assert got["relation_status"] == "unconfirmed" and got["uncertainty"] == "evidence_unavailable"


def test_mixed_guarded_and_eligible_items_still_use_one_batch_and_keep_input_order(setup):
    req = request(3)
    req["items"][0]["relevance"]["link"] = "none"
    req["items"][2]["news"]["is_manual"] = True
    q, llm, budget, _ = setup()
    got = asyncio.run(q.assess(req))["results"]
    assert [r["story_id"] for r in got] == [1, 2, 3]
    assert [r["relation_status"] for r in got] == ["unconfirmed", "confirmed", "unconfirmed"]
    assert [r["uncertainty"] for r in got] == ["relation_unconfirmed", "", "evidence_unavailable"]
    assert [item["story_id"] for item in llm.calls[0][2]["items"]] == [2]
    assert len(llm.calls) == budget.snapshot()["calls"] == 1


def test_maximum_batch_has_bounded_v3_output_headroom(setup):
    q, llm, budget, _ = setup()
    got = asyncio.run(q.assess(request(12)))["results"]
    assert len(got) == 12 and len(llm.calls) == budget.snapshot()["calls"] == 1
    assert llm.calls[0][3] == 11100
    assert budget.snapshot()["spent_rub"] == 0.05


@pytest.mark.parametrize("fragments", [
    ("Условия применимости определяют САМУ СВЯЗЬ", "relation_status=unconfirmed",
     "Не маскируй отсутствие связи под confirmed+conditions_unknown"),
    ("ОКВЭД 42.99 из Иркутской области", "строительстве метро в Москве",
     "не подтверждает её участие в этом локальном проекте"),
    ("Новость об АЭС в Узбекистане", "без участия/специализации/допусков",
     "а не confirmed с условием «есть ли допуски к атомному строительству»"),
    ("специальном экспортном режиме не применяется ко всем компаниям той же отрасли",
     "неизвестном товаре не применяется ко всему ассортименту широкого ОКВЭД"),
    ("Условия последствий определяют знак", "УЖЕ ПОДТВЕРЖДЁННОЙ операции",
     "uncertainty=conditions_unknown и 1–3 условия"),
    ("Рыночное изменение цены товара, которым компания подтверждённо торгует",
     "без прямого договора с участником новости", "Общая норма, уже применимая"),
    ("feature:exposure.key_rate сама по себе не доказывает существующий кредит/лизинг",
     "Не утверждай «удорожает обслуживание кредита/лизинга»",
     "при подтверждённом канале, но неизвестных условиях изменения платежей предпочитай confirmed+unknown"),
    ("Сумма долга влияет на масштаб эффекта, но сама по себе не меняет его знак",
     "не меняя платежи по текущему договору",
     "не переноси вывод о новом финансировании на обслуживание существующего кредита/лизинга"),
])
def test_prompt_distinguishes_applicability_from_consequence_conditions(fragments):
    """Проверяет только инструкции модели; фикстуры не доказывают качество живой классификации."""
    prompt = assessment_mod.normalized(assessment_mod.SYSTEM)
    assert all(fragment in prompt for fragment in fragments)
    assert assessment_mod.PROMPT_VERSION == "impact-v3.1"
