import asyncio
from types import SimpleNamespace

import pytest

from app.agent import Agent
from app.claims import Sources
from app.product_match import PRODUCT_REVIEW

FACT = "По действующему рублёвому кредиту в российском банке плавающая ставка привязана к ключевой."
NEWS = "Центральный банк сохранил ключевую ставку."


@pytest.mark.parametrize("fact,news,match_id,expected", [
    (FACT, NEWS, "rate-option", True),
    ("У компании есть рублёвый кредит.", NEWS, "rate-option", False),
    ("По рублёвому кредиту действует фиксированная ставка.", NEWS, "rate-option", False),
    ("Неизвестно, действует ли плавающая ставка по рублёвому кредиту.", NEWS, "rate-option", False),
    (FACT, "Открылась выставка искусства.", "rate-option", False),
    (FACT, NEWS, "https://example.org", False),
])
def test_paid_match_uses_verified_claim_and_its_own_sources(fact, news, match_id, expected):
    evidence = Sources()
    ref = "feature:clarification.12"
    evidence.add(ref, fact)
    evidence.add("news:7", news)
    claim = {"kind":"model", "text":"Расходы по конкретному кредиту чувствительны к ставке.",
             "sources":[ref, "news:7"]}
    insight = {k: [] for k in ("what_happened", "why_it_matters", "risks", "opportunities", "actions", "bank_view")}
    insight["why_it_matters"] = [claim]
    async def quiet(*args, **kwargs): pass
    async def verify(run, models, system, user, tokens, title, schema):
        assert PRODUCT_REVIEW in system and "paid_matches" in schema["required"]
        return {"issues":[], "paid_matches":[{"claim_id":0, "product_id":match_id,
            "event":{"ref":"news:7","quote":news}, "company":[{"ref":ref,"quote":fact}]}]}, None
    agent = SimpleNamespace(action_check=False, models=SimpleNamespace(verify=["v"]), _llm=verify)
    run = SimpleNamespace(sources=evidence, say=quiet, log=quiet)
    asyncio.run(Agent._verify(agent, run, insight, product_rules={"rate-option":"Плавающая ставка"},
                              role="cfo",news_ref="news:7"))
    assert bool(claim.get("paid_solution")) == expected
    if expected:
        assert claim["paid_solution"]["company"] == [{"ref":ref,"quote":fact}]


def test_collection_offer_is_bound_to_an_accepted_conclusion_from_the_selection():
    from app.collection import CollectionAgent, SECTIONS
    ref = "feature:clarification.12"
    evidence = Sources()
    evidence.add(ref, FACT)
    evidence.add("news:7", NEWS)
    claim = {"kind":"model", "text":"Компания хочет ограничить рост расходов по кредиту.",
             "sources":["news:7",ref]}
    req = {"product_rules":{"rate-option":"Плавающая ставка"}, "user_role":"cfo", "items":[],
           "profile":{"text":FACT}, "sources":{ref:{"story_id":1},"news:7":{"story_id":1}}}
    async def quiet(*args): pass
    async def verify(run, models, system, user, tokens, title):
        assert PRODUCT_REVIEW in system
        return {"verdicts":[{"id":0,"supported":True}],
                "paid_matches":[{"claim_id":0,"product_id":"rate-option","event":{"ref":"news:7","quote":NEWS},
                                 "company":[{"ref":ref,"quote":FACT}]}]}, None
    service = CollectionAgent(SimpleNamespace(_llm=verify, models=SimpleNamespace(verify=["v"])))
    draft = {k: [] for k in (*SECTIONS, "limitations")}
    draft["summary"] = [claim]
    result, removed = asyncio.run(service._verify(SimpleNamespace(sources=evidence,log=quiet),draft,req))
    assert removed == 0 and result["summary"][0]["paid_solution"]["product_id"] == "rate-option"
