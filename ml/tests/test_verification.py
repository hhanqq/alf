from app.claims import BLOCKS, Sources, all_claims
from app.verification import apply_review, review_prompt


def test_review_tracks_rewrites_and_rejections_with_reasons():
    sources = Sources()
    sources.add("news:7", "В статье указаны условия действующих договоров.")
    section = "what_happened"
    insight = {block: [] for block in BLOCKS}
    original = [{"text": text, "kind": "fact", "sources": ["news:7"]}
                for text in ("Условия описаны.", "Действуют для всех.", "Условия меняются завтра.")]
    insight[section] = original.copy()
    claims = all_claims(insight)
    prompt = review_prompt(claims, sources)
    assert prompt.count("[news:7] В статье указаны") == 1

    result = apply_review(insight, claims, sources, {"issues": [
        {"id": 1, "problem": "область действия", "action": "rewrite", "text": "Указаны условия действующих договоров."},
        {"id": 2, "problem": "дата отсутствует", "action": "remove"},
    ]})
    assert result.has_issues and result.accepted == original[:1]
    assert [(i.claim_id, i.reason) for i in result.rewritten] == [(1, "область действия")]
    assert [(i.claim_id, i.reason) for i in result.rejected] == [(2, "дата отсутствует")]
    assert insight[section] == [original[0], result.rewritten[0].replacement]


def test_rewrite_with_numbers_missing_from_sources_is_rejected():
    """Переписанное утверждение проверяется теми же правилами чисел, что и черновик:
    иначе проверяющая модель может «вписать» выдуманную цифру через rewrite."""
    sources = Sources()
    sources.add("news:7", "Компания сообщила о выручке 12 млрд рублей за квартал.")
    insight = {block: [] for block in BLOCKS}
    insight["what_happened"] = [{"text": "Выручка выросла.", "kind": "fact", "sources": ["news:7"]}]
    claims = all_claims(insight)

    result = apply_review(insight, claims, sources, {"issues": [
        {"id": 0, "problem": "уточнить", "action": "rewrite",
         "text": "Выручка выросла до 50 млрд рублей."},
    ]})
    assert not result.rewritten and len(result.rejected) == 1
    assert insight["what_happened"] == []

    fresh = {block: [] for block in BLOCKS}
    fresh["what_happened"] = [{"text": "Выручка выросла.", "kind": "fact", "sources": ["news:7"]}]
    result = apply_review(fresh, all_claims(fresh), sources, {"issues": [
        {"id": 0, "problem": "уточнить", "action": "rewrite",
         "text": "Выручка составила 12 млрд рублей."},
    ]})
    assert len(result.rewritten) == 1
