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
