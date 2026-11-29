"""Дисковый учёт лимитов: рестарт, UTC-сутки и закрытие при ошибке хранения."""

import asyncio
import json
from datetime import datetime, timedelta, timezone

import pytest

from app import llm
from app.llm import Budget, BudgetStorageError, Usage


def snapshot(**changes):
    data = {"day": datetime.now(timezone.utc).date().isoformat(), "limit_rub": 999,
            "spent_rub": 12.25, "calls": 3, "tokens_in": 120, "tokens_out": 40,
            "by_model": {"model-a": 12.25}}
    return data | changes


def test_restore_same_day_and_persist_add_and_exhaust(tmp_path):
    path = tmp_path / "rank.json"
    path.write_text(json.dumps(snapshot()))
    budget = Budget(100, storage_path=path)

    assert budget.snapshot() == snapshot(limit_rub=100)
    budget.add(Usage("model-b", 7, 2, 0.123456))
    restored = Budget(100, storage_path=path)
    assert restored.spent_rub == pytest.approx(12.373456)
    assert restored.calls == 4 and restored.tokens_in == 127 and restored.tokens_out == 42
    assert restored.by_model == {"model-a": 12.25, "model-b": 0.123456}
    assert not restored.exhausted()
    restored.exhaust()
    assert Budget(100, storage_path=path).exhausted()
    assert json.loads(path.read_text())["spent_rub"] == 100


def test_previous_day_resets_all_counters_on_load(tmp_path):
    path = tmp_path / "insight.json"
    yesterday = (datetime.now(timezone.utc) - timedelta(days=1)).date().isoformat()
    path.write_text(json.dumps(snapshot(day=yesterday)))

    budget = Budget(350, storage_path=path)

    expected = snapshot(limit_rub=350, spent_rub=0, calls=0, tokens_in=0, tokens_out=0, by_model={})
    assert budget.snapshot() == expected
    assert json.loads(path.read_text()) == expected


def test_utc_rollover_in_running_process_is_persisted(tmp_path, monkeypatch):
    path = tmp_path / "rank.json"
    budget = Budget(100, storage_path=path)
    budget.add(Usage("model-a", 10, 5, 20))
    tomorrow = datetime.now(timezone.utc) + timedelta(days=1)

    class Tomorrow(datetime):
        @classmethod
        def now(cls, tz=None):
            assert tz == timezone.utc
            return tomorrow

    monkeypatch.setattr(llm, "datetime", Tomorrow)
    assert not budget.exhausted()
    saved = json.loads(path.read_text())
    assert saved["day"] == tomorrow.date().isoformat()
    assert saved["spent_rub"] == saved["calls"] == saved["tokens_in"] == saved["tokens_out"] == 0
    assert saved["by_model"] == {}


@pytest.mark.parametrize("content", [
    "broken", "null", "[]", "{}", json.dumps(snapshot(spent_rub=-1)),
    json.dumps(snapshot(spent_rub=float("nan"))), json.dumps(snapshot(calls=True)),
    json.dumps(snapshot(tokens_in=-1)), json.dumps(snapshot(by_model={"a": -2})),
    json.dumps(snapshot(day="2099-01-01")), json.dumps(snapshot(day="2026-99-99")),
])
def test_invalid_existing_snapshot_prevents_startup(tmp_path, content):
    path = tmp_path / "rank.json"
    path.write_text(content)

    with pytest.raises(BudgetStorageError, match="Budget storage unavailable"):
        Budget(100, storage_path=path)
    assert path.read_text() == content


def test_storage_io_error_prevents_startup(tmp_path):
    blocked = tmp_path / "not-a-directory"
    blocked.write_text("file")
    with pytest.raises(BudgetStorageError, match="Budget storage unavailable"):
        Budget(100, storage_path=blocked / "rank.json")


@pytest.mark.parametrize("operation", ["add", "exhaust"])
def test_atomic_write_error_keeps_previous_file_and_blocks_further_work(tmp_path, monkeypatch, operation):
    path = tmp_path / "rank.json"
    budget = Budget(100, storage_path=path)
    original = path.read_text()

    def fail_replace(*args):
        raise OSError("simulated disk failure")

    monkeypatch.setattr(llm.os, "replace", fail_replace)
    with pytest.raises(BudgetStorageError, match="simulated disk failure"):
        if operation == "add":
            budget.add(Usage("model-a", 10, 5, 1))
        else:
            budget.exhaust()
    assert budget.spent_rub >= budget.limit_rub
    assert path.read_text() == original
    assert list(tmp_path.iterdir()) == [path]  # no abandoned temporary snapshots
    for action in (budget.exhausted, budget.snapshot, budget.exhaust,
                   lambda: budget.add(Usage("model-a", 0, 0, 1))):
        with pytest.raises(BudgetStorageError):
            action()


def test_in_memory_budget_needs_no_storage(monkeypatch):
    def no_disk(*args, **kwargs):
        pytest.fail("in-memory budget attempted disk I/O")

    monkeypatch.setattr(llm.tempfile, "NamedTemporaryFile", no_disk)
    budget = Budget(100)
    budget.add(Usage("model-a", 10, 5, 1))
    assert budget.snapshot()["spent_rub"] == 1
    budget.exhaust()
    assert budget.exhausted()


def test_failed_accounting_stops_classifier_before_fallback_model(tmp_path, monkeypatch):
    from app.classifier import Classifier

    class FakeLLM:
        configured = True
        calls = 0

        async def chat_json(self, model, *args, **kwargs):
            self.calls += 1
            return {}, Usage(model, 10, 5, 1)

    budget = Budget(100, storage_path=tmp_path / "rank.json")
    gateway = FakeLLM()
    classifier = Classifier(gateway, budget, "primary", "fallback")

    def fail_replace(*args):
        raise OSError("simulated disk failure")

    monkeypatch.setattr(llm.os, "replace", fail_replace)
    with pytest.raises(BudgetStorageError):
        asyncio.run(classifier._call({"id": 1}, "system", "prompt", {}, 10))
    assert gateway.calls == 1
    with pytest.raises(BudgetStorageError):
        asyncio.run(classifier._call({"id": 2}, "system", "prompt", {}, 10))
    assert gateway.calls == 1


def test_settings_and_build_use_separate_budget_files(tmp_path, monkeypatch):
    from app import main
    from app.config import Settings

    monkeypatch.setenv("ML_BUDGET_DIR", str(tmp_path))
    monkeypatch.setenv("QDRANT_URL", "")
    monkeypatch.delenv("RANK_DAILY_BUDGET_RUB", raising=False)
    monkeypatch.delenv("INSIGHT_DAILY_BUDGET_RUB", raising=False)
    monkeypatch.setattr(main, "LLM", lambda *args: object())
    monkeypatch.setattr(main, "Embedder", lambda *args: object())
    context = main.build(Settings())
    context["rank_budget"].add(Usage("rank-model", 2, 1, 3))
    context["insight_budget"].add(Usage("insight-model", 4, 2, 5))

    assert json.loads((tmp_path / "rank.json").read_text())["spent_rub"] == 3
    assert json.loads((tmp_path / "insight.json").read_text())["spent_rub"] == 5
    assert context["rank_budget"].limit_rub == 100
    assert context["insight_budget"].limit_rub == 350


@pytest.mark.parametrize("first_response", ["valid", "invalid_json", "truncated"])
def test_rank_budget_limits_batch_retries_and_fallback(tmp_path, first_response):
    import httpx
    from app.classifier import Classifier, ClassifyUnavailable

    async def go():
        calls = []

        async def gateway(request):
            calls.append(json.loads(request.content)["model"])
            await asyncio.sleep(0)
            content = "unparseable" if first_response == "invalid_json" else '{"relevant": true}'
            reason = "length" if first_response == "truncated" else "stop"
            return httpx.Response(200, json={"usage": {"cost": 1, "prompt_tokens": 1, "completion_tokens": 1},
                                             "choices": [{"message": {"content": content}, "finish_reason": reason}]})

        budget = Budget(1, storage_path=tmp_path / "rank.json")
        async with httpx.AsyncClient(transport=httpx.MockTransport(gateway)) as client:
            endpoint = llm.LLM("http://gateway", "test", concurrency=1, client=client)
            classifier = Classifier(endpoint, budget, "primary", "fallback")
            results = await asyncio.gather(*(classifier.classify({"id": n, "title": "ЦБ"})
                                             for n in range(32)), return_exceptions=True)
        assert calls == ["primary"]
        assert sum(isinstance(result, dict) for result in results) == int(first_response == "valid")
        assert all(isinstance(result, (dict, ClassifyUnavailable)) for result in results)
        restored = Budget(1, storage_path=budget.storage_path)
        assert restored.exhausted() and restored.snapshot()["spent_rub"] == 1

    asyncio.run(go())


def test_cancelled_budget_waiter_never_dispatches_and_sent_request_is_accounted():
    async def go():
        started, finish = asyncio.Event(), asyncio.Event()
        calls = []

        class Gateway:
            async def chat_json(self, model, *args, **kwargs):
                calls.append(model)
                if model == "rank":
                    started.set()
                    await finish.wait()
                return {}, Usage(model, 1, 1, 1)

        gateway, rank, insight = Gateway(), Budget(1), Budget(1)
        sent = asyncio.create_task(rank.chat_json(gateway, "rank", "", ""))
        await started.wait()
        waiter = asyncio.create_task(rank.chat_json(gateway, "cancelled", "", ""))
        await asyncio.sleep(0)
        waiter.cancel()
        with pytest.raises(asyncio.CancelledError):
            await waiter
        sent.cancel()
        # Пока rank ожидает ответ, другой бюджет независимо обслуживает свой запрос.
        await asyncio.wait_for(insight.chat_json(gateway, "insight", "", ""), timeout=2)
        pending = asyncio.create_task(rank.chat_json(gateway, "late", "", ""))
        finish.set()
        with pytest.raises(asyncio.CancelledError):
            await sent
        with pytest.raises(llm.LocalBudgetExceeded):
            await pending
        assert calls == ["rank", "insight"]
        assert rank.spent_rub == insight.spent_rub == 1

    asyncio.run(go())


def test_paid_retry_accumulates_usage_once_per_gateway_response():
    import httpx

    async def go():
        contents = iter([("broken", 0.25), ('{"ok": true}', 0.75)])

        def gateway(request):
            message, cost = next(contents)
            return httpx.Response(200, json={"usage": {"cost": cost, "prompt_tokens": 3, "completion_tokens": 2},
                                             "choices": [{"message": {"content": message}}]})

        budget = Budget(1)
        async with httpx.AsyncClient(transport=httpx.MockTransport(gateway)) as client:
            endpoint = llm.LLM("http://gateway", "test", client=client)
            raw, usage = await budget.chat_json(endpoint, "m", "", "", retries=1)
        assert raw == {"ok": True}
        assert usage == Usage("m", 6, 4, 1)
        assert budget.calls == 2 and budget.spent_rub == 1 and budget.exhausted()

    asyncio.run(go())


@pytest.mark.parametrize(("limit", "concurrency", "expected_peak"), [(20, 3, 3), (1, 8, 1)])
def test_budget_reserves_only_pending_attempts(limit, concurrency, expected_peak):
    import httpx

    async def go():
        active = peak = 0
        async def handler(request):
            nonlocal active, peak
            active += 1
            peak = max(peak, active)
            await asyncio.sleep(0.01)
            active -= 1
            return httpx.Response(200, json={"usage": {"cost": 1}, "choices": [{"message": {"content": "{}"}}]})

        async with httpx.AsyncClient(transport=httpx.MockTransport(handler)) as client:
            gateway = llm.LLM("http://gateway", "test", concurrency=concurrency, client=client)
            budget = Budget(limit)
            results = await asyncio.gather(*(budget.chat_json(gateway, "m", "", "") for _ in range(8)),
                                           return_exceptions=True)
        assert peak == expected_peak
        assert sum(isinstance(r, tuple) for r in results) == min(limit, 8)
        assert budget.spent_rub == min(limit, 8)

    asyncio.run(go())


def test_cancel_while_waiting_for_shared_transport_slot():
    import httpx

    async def go():
        started, finish = asyncio.Event(), asyncio.Event()
        calls = []
        async def handler(request):
            calls.append(json.loads(request.content)["model"])
            started.set()
            await finish.wait()
            return httpx.Response(200, json={"usage": {"cost": 1}, "choices": [{"message": {"content": "{}"}}]})
        async with httpx.AsyncClient(transport=httpx.MockTransport(handler)) as client:
            gateway = llm.LLM("http://gateway", "test", concurrency=1, client=client)
            first, second = Budget(10), Budget(10)
            active = asyncio.create_task(first.chat_json(gateway, "active", "", ""))
            await started.wait()
            queued = asyncio.create_task(second.chat_json(gateway, "cancelled", "", ""))
            await asyncio.sleep(0)
            queued.cancel()
            finish.set()
            await active
            with pytest.raises(asyncio.CancelledError):
                await queued
            assert calls == ["active"] and second.spent_rub == 0

    asyncio.run(go())


def test_queued_attempt_uses_price_seen_while_waiting_for_transport():
    import httpx

    async def go():
        calls = 0
        both_started = asyncio.Event()

        async def handler(request):
            nonlocal calls
            calls += 1
            if calls == 2:
                both_started.set()
            await both_started.wait()
            await asyncio.sleep(0)
            return httpx.Response(200, json={"usage": {"cost": 2}, "choices": [{"message": {"content": "{}"}}]})

        async with httpx.AsyncClient(transport=httpx.MockTransport(handler)) as client:
            gateway = llm.LLM("http://gateway", "test", concurrency=2, client=client)
            budget = Budget(6)
            results = await asyncio.wait_for(asyncio.gather(*(
                budget.chat_json(gateway, "m", "", "") for _ in range(6)), return_exceptions=True), 2)
        assert calls == 3 and budget.spent_rub == 6
        assert sum(isinstance(result, llm.LocalBudgetExceeded) for result in results) == 3

    asyncio.run(go())
