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
