import asyncio

import numpy as np

from app import research


ITEMS = [{"id": 1, "story_id": 10, "title": "Банк России сохранил ключевую ставку"},
         {"id": 2, "story_id": 10, "title": "Ставка осталась без изменений"},
         {"id": 3, "story_id": 20, "title": "Стоимость перевозок выросла"}]


def test_semantic_match_requires_choice_and_deduplicates_story():
    result = research.select_matches(ITEMS, [0.99, 0.98, 0.7], 3)
    assert result["ambiguous"] is True
    assert [m["story_id"] for m in result["matches"]] == [10, 20]


def test_same_title_in_different_stories_is_ambiguous():
    items = [dict(ITEMS[0]), {**ITEMS[0], "id": 4, "story_id": 30}]
    assert research.select_matches(items, [1, 1], 3, exact=True)["ambiguous"] is True


def test_exact_title_does_not_wait_for_embedding(monkeypatch):
    class FakeTools:
        def __init__(self, access):
            pass

        async def get(self, name):
            assert name == "news_corpus"
            return {"items": ITEMS}

        async def log_step(self, *args, **kwargs):
            pass

    class NoEmbed:
        async def embed(self, texts):
            raise AssertionError("Exact title should not require model warmup")

    monkeypatch.setattr(research, "Tools", FakeTools)
    result = asyncio.run(research.NewsResearch(NoEmbed(), None).search(
        {"query": ITEMS[0]["title"], "limit": 3, "tools": {}}))
    assert result["ambiguous"] is False
    assert result["matches"] == [{"news_id": 1, "story_id": 10, "score": 1.0}]


def test_invalid_scores_are_not_candidates():
    assert research.select_matches(ITEMS, [np.nan, np.inf, 0.1], 3)["matches"] == []


def test_semantic_search_reuses_rank_vectors_and_keeps_choice(monkeypatch):
    class FakeTools:
        calls = 0

        def __init__(self, access):
            pass

        async def get(self, name):
            assert name == "news_corpus"
            FakeTools.calls += 1
            return {"items": ITEMS}

        async def log_step(self, *args, **kwargs):
            pass

    class StoredNews:
        async def vectors(self, ids):
            return {1: np.array([1, 0], dtype=np.float32),
                    3: np.array([0, 1], dtype=np.float32)}

    class Embed:
        calls = []

        async def embed(self, texts):
            self.calls.append(texts)
            return np.array([[1, 0] for _ in texts], dtype=np.float32)

    monkeypatch.setattr(research, "Tools", FakeTools)

    async def run():
        embed = Embed()
        service = research.NewsResearch(embed, StoredNews())
        req = {"query": "Решение регулятора по кредитной ставке", "tools": {}}
        first = await service.search(req)
        second = await service.search(req)
        return first, second, embed.calls

    first, second, calls = asyncio.run(run())
    assert first == second and first["ambiguous"] is True
    assert len(first["matches"]) == 1 and first["matches"][0]["story_id"] == 10
    assert FakeTools.calls == 1
    assert len(calls) == 3  # missing publication once, query twice; existing rank vectors reused
    assert calls[0] == [ITEMS[1]["title"]]  # тот же формат, что у ранкера при пустом лиде
