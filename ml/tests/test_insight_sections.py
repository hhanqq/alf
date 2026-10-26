"""Реальная готовность фактов до медленных инструментов; только локальные поддельные зависимости.

Можно запускать через pytest или стандартный unittest, без доступа к LLM и внешним API.
"""

import asyncio
import json
import unittest
from types import SimpleNamespace
from unittest.mock import patch

from app import agent as agent_mod
from app import main
from app.agent import Agent, AgentModels, published_news_section
from app.claims import MANUAL_NEWS_NOTE, Sources
from app.llm import Budget, Usage
from app.tools import ToolError


NEWS = {"id": 7, "ref": "news:7", "title": "Банк России сохранил ставку",
        "summary": "Ставка сохранена. Однако дальнейшие решения зависят от инфляции.",
        "body": "Ставка сохранена. Однако дальнейшие решения зависят от инфляции.",
        "source": "cbr-press", "enrichment": {"key_facts": ["Ставка снизится в следующем месяце."]}}
PROFILE = {"company_id": "C1", "text": "Оптовая компания", "features": {}}
REQ = {"run_id": 1, "company_id": "C1", "user_role": "cfo", "news_id": 7, "tools": {}}


class Harness:
    """Блокировка на настоящей async-границе, без задержек и сетевых вызовов."""

    configured = True

    def __init__(self, blocked="", news=None, fail_related=False):
        self.blocked, self.news, self.fail_related = blocked, news or NEWS, fail_related
        self.entered, self.release = asyncio.Event(), asyncio.Event()
        self.calls, self.llm_calls = [], []
        self.chunks = []
        self.budget = Budget(100)
        self.agent = Agent(self, self.budget, self, AgentModels(["p"], ["d"], ["v"], ["c"]))

    async def gate(self, name):
        self.calls.append(name)
        if name == self.blocked:
            self.entered.set()
            await self.release.wait()

    async def get(self, name, **params):
        await self.gate(name)
        if name == "related_news" and self.fail_related:
            raise ToolError("tool related_news: status 503")
        return {"news": self.news, "company_profile": PROFILE, "relevance": {}, "related_news": None}[name]

    async def log_step(self, *args, **kwargs):
        pass

    async def refresh(self, tools):
        await self.gate("refresh")

    def catalog(self):
        return []

    async def search(self, *args, **kwargs):
        await self.gate("search")
        return [], "keywords"

    async def chat_json(self, model, system, user, **kwargs):
        self.llm_calls.append(system)
        if system is agent_mod.PLAN_SYSTEM:
            await self.gate("plan")
            result = {"mechanism": "", "analytics_queries": ["ставка"]}
        elif system is agent_mod.DRAFT_SYSTEM:
            await self.gate("draft")
            result = {"headline": "Разбор ставки", "what_happened": [
                {"text": "Черновая формулировка.", "kind": "fact", "sources": ["news:7"]}],
                "why_it_matters": [{"text": "Проверить условия долга.", "kind": "model",
                                    "sources": ["feature:profile"]}],
                "actions": [{"text": "Сопоставить с бюджетом.", "kind": "model",
                             "sources": ["feature:profile"]}]}
        elif system is agent_mod.VERIFY_SYSTEM:
            await self.gate("verify")
            result = {"issues": [{"id": 0, "action": "rewrite", "text": "Ставка сохранена.",
                                   "problem": "уточнить по публикации"}]}
        else:
            raise AssertionError("Unexpected LLM call")
        return result, Usage(model, 10, 10, 0.01)


class PublishedSectionTests(unittest.TestCase):
    def section(self, news, *, registered=True):
        sources = Sources()
        if registered:
            sources.news(news)
        return published_news_section(news, sources)

    def test_only_complete_published_text_with_qualifier(self):
        section = self.section(NEWS)
        self.assertEqual(section, {"section": "what_happened", "claims": [
            {"text": NEWS["summary"], "kind": "fact", "sources": ["news:7"]}]})
        # Даже буквальное key_fact без соседней оговорки не сокращает исходный лид.
        news = {**NEWS, "enrichment": {"key_facts": ["Ставка сохранена."]}}
        self.assertEqual(self.section(news), section)
        self.assertIsNone(self.section(NEWS, registered=False))

    def test_length_selects_whole_candidate_without_truncation(self):
        for summary in (None, "", "   ", 13, "x" * 801):
            with self.subTest(summary=summary):
                # Sources принимает только нормальный текст; выбор кандидата отдельно не зависит от этого.
                sources = Sources()
                sources.news(NEWS)
                section = published_news_section({**NEWS, "summary": summary}, sources)
                self.assertEqual(section["claims"][0]["text"], NEWS["title"])
        news = {**NEWS, "summary": "x" * 801, "title": "y" * 801}
        self.assertIsNone(self.section(news))
        news = {**NEWS, "summary": "x" * 800}
        self.assertEqual(self.section(news)["claims"][0]["text"], news["summary"])

    def test_manual_provenance_and_legacy_warnings_are_skipped(self):
        variants = [{"is_manual": True}, {"source_id": "manual"}, {"source": "manual"},
                    {"enrichment": {"model": "manual-input"}}, {"url": "urn:manual-event:7"},
                    *({"provenance": p} for p in ("manual", "manual-input", "user_input", "unverified",
                                                  {"kind": "manual"}, {"type": "unverified"})),
                    *({field: MANUAL_NEWS_NOTE + " " + NEWS[field]} for field in ("title", "summary", "body"))]
        for variant in variants:
            with self.subTest(variant=variant):
                self.assertIsNone(self.section({**NEWS, **variant}))
        sources = Sources()
        sources.news(NEWS)
        sources.unverified.add("news:7")
        self.assertIsNone(published_news_section(NEWS, sources))

    def test_invalid_primary_id_or_ref_is_skipped(self):
        for variant in ({"id": True}, {"id": 0}, {"id": -7}, {"id": "7"}, {"id": None},
                        {"ref": "news:8"}, {"ref": "chunk:7"}, {"ref": ""}, {"ref": None}, {"ref": []}):
            with self.subTest(variant=variant):
                self.assertIsNone(published_news_section({**NEWS, **variant}, Sources()))


class SectionReadinessTests(unittest.IsolatedAsyncioTestCase):
    async def test_arrives_before_blocked_tools_search_llm_and_final_verification(self):
        for blocked in ("related_news", "refresh", "plan", "search", "verify"):
            with self.subTest(blocked=blocked):
                h = Harness(blocked)
                sections, steps = [], []

                async def on_section(section):
                    # Primary data are read and both primary sources already registered before callback.
                    self.assertEqual(set(h.calls), {"news", "company_profile", "relevance"})
                    self.assertEqual(h.budget.calls, 0)
                    sections.append(section)

                async def emit(step):
                    steps.append(step)

                def registered_section(news, sources):
                    self.assertIn("news:7", sources.text)
                    self.assertIn("feature:profile", sources.text)
                    return published_news_section(news, sources)

                with (patch.object(agent_mod, "Tools", return_value=h),
                      patch.object(agent_mod, "published_news_section", side_effect=registered_section)):
                    task = asyncio.create_task(h.agent.insight(REQ, emit, on_section=on_section))
                    try:
                        await asyncio.wait_for(h.entered.wait(), 1)
                        self.assertEqual(len(sections), 1)
                        self.assertFalse(task.done())
                        self.assertEqual(sections[0]["claims"][0]["text"], NEWS["summary"])
                        h.release.set()
                        final = await asyncio.wait_for(task, 1)
                    finally:
                        if not task.done():
                            task.cancel()
                            await asyncio.gather(task, return_exceptions=True)
                # Итог прошёл существующую _verify; ранняя выдержка не подменила его.
                self.assertEqual(final["what_happened"][0]["text"], "Ставка сохранена.")
                self.assertEqual(h.budget.calls, 3)
                self.assertEqual([s["seq"] for s in steps], list(range(1, len(steps) + 1)))

    async def test_legacy_two_argument_call_keeps_result_and_budget(self):
        h = Harness()

        async def emit(step):
            pass

        with patch.object(agent_mod, "Tools", return_value=h):
            final = await h.agent.insight(REQ, emit)
        self.assertEqual(final["what_happened"][0]["text"], "Ставка сохранена.")
        self.assertEqual(h.budget.calls, 3)

    async def test_manual_input_never_calls_section_callback(self):
        h = Harness(news={**NEWS, "is_manual": True})
        sections = []

        async def callback(section):
            sections.append(section)

        with patch.object(agent_mod, "Tools", return_value=h):
            final = await h.agent.insight(REQ, callback, on_section=callback)
        self.assertFalse(any("section" in item for item in sections))
        self.assertTrue(all(c["kind"] == "model" for c in final["what_happened"]))

    async def request(self, h):
        async def body():
            return REQ
        return await main.insight(SimpleNamespace(
            app=SimpleNamespace(state=SimpleNamespace(c={"agent": h.agent})), json=body))

    async def test_sse_section_is_yielded_while_related_lookup_waits(self):
        h = Harness("related_news")
        with patch.object(agent_mod, "Tools", return_value=h):
            response = await self.request(h)
            stream = response.body_iterator
            try:
                first = await asyncio.wait_for(anext(stream), 1)
                await asyncio.wait_for(h.entered.wait(), 1)
                self.assertTrue(first.startswith(b"event: section\n"))
                section = json.loads(first.decode().split("data: ", 1)[1])
                self.assertEqual(section["claims"][0]["text"], NEWS["summary"])
                self.assertEqual(h.llm_calls, [])
                h.release.set()
                rest = [part async for part in stream]
            finally:
                await stream.aclose()
        self.assertTrue(any(part.startswith(b"event: step\n") for part in rest))
        self.assertTrue(rest[-1].startswith(b"event: insight\n"))
        self.assertFalse(any(part.startswith(b"event: error\n") for part in rest))

    async def test_sse_keeps_source_facts_before_terminal_tool_error(self):
        h = Harness(fail_related=True)
        with patch.object(agent_mod, "Tools", return_value=h):
            response = await self.request(h)
            parts = [part async for part in response.body_iterator]
        self.assertEqual([part.split(b"\n", 1)[0] for part in parts], [b"event: section", b"event: error"])
        self.assertIn(b"503", parts[-1])
        self.assertEqual(h.budget.calls, 0)


if __name__ == "__main__":
    unittest.main()
